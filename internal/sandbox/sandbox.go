// Package sandbox runs learner commands inside bubblewrap and evaluates checks.
package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"omalearn/internal/lesson"
)

const (
	Home       = "/home/learner"
	runTimeout = 10 * time.Second
	maxOutput  = 64 << 10
)

// Persisted between commands: cwd, exported vars, and anything in ~/.bashrc.
const wrapper = `cd "$(cat /run/omalearn/cwd 2>/dev/null || echo ~)" 2>/dev/null || cd ~
[ -f /run/omalearn/env ] && . /run/omalearn/env 2>/dev/null
shopt -s expand_aliases
[ -f ~/.bashrc ] && . ~/.bashrc 2>/dev/null
eval "$1"
__oma_rc=$?
if [ -n "$OMALEARN_PERSIST" ]; then
  export -p | grep -v -E '^declare -x (OMALEARN_PERSIST|SHLVL|_)=' > /run/omalearn/env
  printf '%s' "$PWD" > /run/omalearn/cwd
fi
exit $__oma_rc
`

type Box struct {
	Root string // host dir holding home/ and state/
}

type Result struct {
	Command  string
	Output   string
	Code     int
	TimedOut bool
	Cwd      string // relative to home, "" = home
}

func CacheDir() string {
	if d := os.Getenv("XDG_CACHE_HOME"); d != "" {
		return filepath.Join(d, "omalearn")
	}
	return filepath.Join(os.Getenv("HOME"), ".cache/omalearn")
}

// Available reports whether bwrap is installed.
func Available() bool { _, err := exec.LookPath("bwrap"); return err == nil }

func Open(lessonID string) (*Box, error) {
	b := &Box{Root: filepath.Join(CacheDir(), "sandbox", lessonID)}
	for _, d := range []string{b.HomeDir(), b.stateDir()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	// Present the learner as "learner" instead of the host user.
	uid, gid := os.Getuid(), os.Getgid()
	_ = os.WriteFile(filepath.Join(b.stateDir(), "passwd"), []byte(fmt.Sprintf(
		"root:x:0:0::/root:/usr/bin/bash\nlearner:x:%d:%d:Learner:%s:/usr/bin/bash\nnobody:x:65534:65534::/:/usr/bin/nologin\n", uid, gid, Home)), 0o644)
	_ = os.WriteFile(filepath.Join(b.stateDir(), "group"), []byte(fmt.Sprintf(
		"root:x:0:\nwheel:x:998:learner\nlearner:x:%d:\nnobody:x:65534:\n", gid)), 0o644)
	return b, nil
}

func (b *Box) HomeDir() string  { return filepath.Join(b.Root, "home") }
func (b *Box) stateDir() string { return filepath.Join(b.Root, "state") }

// Reset wipes the sandbox back to an empty home.
func (b *Box) Reset() error {
	if err := os.RemoveAll(b.Root); err != nil {
		return err
	}
	_, err := Open(filepath.Base(b.Root))
	return err
}

// Cwd returns the shell's directory relative to home ("" = home, "/abs" if outside).
func (b *Box) Cwd() string {
	raw, err := os.ReadFile(filepath.Join(b.stateDir(), "cwd"))
	if err != nil {
		return ""
	}
	return relHome(string(raw))
}

func relHome(p string) string {
	p = filepath.Clean(p)
	if p == Home {
		return ""
	}
	if strings.HasPrefix(p, Home+"/") {
		return strings.TrimPrefix(p, Home+"/")
	}
	return p
}

// PromptPath renders the cwd like bash does (~, ~/x, /abs).
func (b *Box) PromptPath() string {
	c := b.Cwd()
	switch {
	case c == "":
		return "~"
	case strings.HasPrefix(c, "/"):
		return c
	}
	return "~/" + c
}

// Run executes a learner command; cwd and exported vars persist.
func (b *Box) Run(cmd string) Result { return b.RunContext(context.Background(), cmd) }

// RunContext is Run, stopped early when ctx is cancelled (ctrl+c in the
// practice shell): the sandbox is torn down as on a timeout, and the result
// has Code 130 (what a shell reports after ctrl+c), TimedOut false. A
// command that finished before the cancel keeps its own result.
func (b *Box) RunContext(ctx context.Context, cmd string) Result {
	return b.exec(ctx, cmd, true, nil)
}

// RunLive is RunContext that also writes the output to live as it comes, so
// a follow command (tail -f) can be shown while it runs.
func (b *Box) RunLive(ctx context.Context, cmd string, live *Live) Result {
	return b.exec(ctx, cmd, true, live)
}

// Live holds the output of a running command so far. Safe for one writer
// (the command) and any number of readers.
type Live struct {
	mu  sync.Mutex
	buf capBuf
}

func (l *Live) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

// Lines returns the complete lines written so far (ANSI stripped, as in
// Result.Output); a partial last line waits for its newline.
func (l *Live) Lines() string {
	l.mu.Lock()
	s := l.buf.String()
	l.mu.Unlock()
	return stripANSI(s[:strings.LastIndexByte(s, '\n')+1])
}

// Setup runs a lesson setup command from home without touching shell state.
func (b *Box) Setup(cmd string) Result {
	saved, _ := os.ReadFile(filepath.Join(b.stateDir(), "cwd"))
	_ = os.WriteFile(filepath.Join(b.stateDir(), "cwd"), []byte(Home), 0o644)
	r := b.exec(context.Background(), cmd, false, nil)
	if saved != nil {
		_ = os.WriteFile(filepath.Join(b.stateDir(), "cwd"), saved, 0o644)
	} else {
		_ = os.Remove(filepath.Join(b.stateDir(), "cwd"))
	}
	return r
}

func (b *Box) exec(parent context.Context, cmd string, persist bool, live *Live) Result {
	ctx, cancel := context.WithTimeout(parent, runTimeout)
	defer cancel()
	args := []string{
		"--unshare-all", "--die-with-parent", "--new-session",
		"--ro-bind", "/usr", "/usr",
		"--symlink", "usr/bin", "/bin", "--symlink", "usr/bin", "/sbin",
		"--symlink", "usr/lib", "/lib", "--symlink", "usr/lib", "/lib64",
		"--ro-bind", "/etc", "/etc",
		"--ro-bind", filepath.Join(b.stateDir(), "passwd"), "/etc/passwd",
		"--ro-bind", filepath.Join(b.stateDir(), "group"), "/etc/group",
		"--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp",
		"--bind", b.HomeDir(), Home,
		"--bind", b.stateDir(), "/run/omalearn",
		"--hostname", "omalearn", "--chdir", Home,
		"--clearenv",
		"--setenv", "HOME", Home, "--setenv", "USER", "learner", "--setenv", "LOGNAME", "learner",
		"--setenv", "PATH", "/usr/local/bin:/usr/bin",
		"--setenv", "TERM", "xterm-256color", "--setenv", "PAGER", "cat", "--setenv", "MANPAGER", "cat",
		"--setenv", "SYSTEMD_PAGER", "cat", "--setenv", "GIT_PAGER", "cat",
		"--setenv", "LANG", "C.UTF-8", "--setenv", "SHELL", "/usr/bin/bash",
		"--setenv", "COLUMNS", "100", "--setenv", "MANWIDTH", "90",
	}
	if persist {
		args = append(args, "--setenv", "OMALEARN_PERSIST", "1")
	}
	args = append(args, "/usr/bin/bash", "--norc", "--noprofile", "-c", wrapper, "omalearn", cmd)
	c := exec.CommandContext(ctx, "bwrap", args...)
	if live == nil {
		live = &Live{}
	}
	c.Stdout, c.Stderr = live, live
	err := c.Run()
	r := Result{Command: cmd, Output: stripANSI(live.buf.String()), Cwd: b.Cwd()}
	if err != nil && errors.Is(parent.Err(), context.Canceled) {
		r.Code = 130
	} else if ctx.Err() == context.DeadlineExceeded {
		r.TimedOut, r.Code = true, 124
	} else if ee, ok := err.(*exec.ExitError); ok {
		r.Code = ee.ExitCode()
	} else if err != nil {
		r.Code, r.Output = 127, err.Error()
	}
	return r
}

type capBuf struct{ bytes.Buffer }

func (c *capBuf) Write(p []byte) (int, error) {
	if room := maxOutput - c.Len(); room > 0 {
		if len(p) > room {
			c.Buffer.Write(p[:room])
			c.Buffer.WriteString("\n… output truncated")
		} else {
			c.Buffer.Write(p)
		}
	}
	return len(p), nil
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x08.|\r`)

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

// Explore runs a read-only lesson command on the host.
func Explore(cmd string, cols int) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "bash", "-c", cmd)
	c.Env = append(os.Environ(), "NO_COLOR=1", "SYSTEMD_COLORS=0", "PAGER=cat", "SYSTEMD_PAGER=cat", fmt.Sprintf("COLUMNS=%d", cols))
	var out capBuf
	c.Stdout, c.Stderr = &out, &out
	err := c.Run()
	if ctx.Err() == context.DeadlineExceeded {
		err = fmt.Errorf("timed out after 5s")
	}
	return stripANSI(out.String()), err
}

func (b *Box) resolve(p string) string {
	p = strings.TrimPrefix(strings.TrimPrefix(p, "~/"), "~")
	return filepath.Join(b.HomeDir(), filepath.Clean("/"+p))
}

// Check evaluates one check against the sandbox and the last result.
func (b *Box) Check(ch lesson.Check, last *Result) bool {
	out, cmdline := "", ""
	if last != nil {
		out, cmdline = last.Output, last.Command
	}
	switch ch.Type {
	case "path_exists":
		st, err := os.Lstat(b.resolve(ch.Path))
		if err != nil {
			return false
		}
		return ch.Dir == nil || *ch.Dir == st.IsDir()
	case "path_absent":
		_, err := os.Lstat(b.resolve(ch.Path))
		return os.IsNotExist(err)
	case "file_contains":
		data, err := os.ReadFile(b.resolve(ch.Path))
		return err == nil && strings.Contains(string(data), ch.Text)
	case "file_regex":
		data, err := os.ReadFile(b.resolve(ch.Path))
		re, rerr := regexp.Compile(ch.Pattern)
		return err == nil && rerr == nil && re.Match(data)
	case "file_mode":
		st, err := os.Lstat(b.resolve(ch.Path))
		return err == nil && fmt.Sprintf("%o", st.Mode().Perm()) == strings.TrimLeft(ch.Mode, "0")
	case "output_contains":
		return last != nil && strings.Contains(out, ch.Text)
	case "output_regex":
		re, err := regexp.Compile(ch.Pattern)
		return last != nil && err == nil && re.MatchString(out)
	case "output_not_contains":
		return last != nil && !strings.Contains(out, ch.Text)
	case "output_not_regex":
		re, err := regexp.Compile(ch.Pattern)
		return last != nil && err == nil && !re.MatchString(out)
	case "command_regex":
		re, err := regexp.Compile(ch.Pattern)
		return last != nil && err == nil && re.MatchString(lesson.NormalizeCmd(cmdline))
	case "cwd":
		want := strings.Trim(strings.TrimPrefix(ch.Path, "~"), "/")
		return b.Cwd() == want
	}
	return false
}

// Passes reports whether all checks pass.
func (b *Box) Passes(s *lesson.Step, last *Result) bool {
	for _, ch := range s.Checks {
		if !b.Check(ch, last) {
			return false
		}
	}
	return len(s.Checks) > 0
}

// Complete returns tab completions for the last word of line.
func (b *Box) Complete(line string) []string {
	i := strings.LastIndexAny(line, " \t|;&<>") + 1
	word := line[i:]
	dir, base := filepath.Split(word)
	hostDir := filepath.Join(b.HomeDir(), b.Cwd())
	switch {
	case strings.HasPrefix(dir, "~/"):
		hostDir = filepath.Join(b.HomeDir(), dir[2:])
	case strings.HasPrefix(dir, "/"):
		hostDir = dir
	case dir != "":
		hostDir = filepath.Join(hostDir, dir)
	}
	ents, err := os.ReadDir(hostDir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		n := e.Name()
		if !strings.HasPrefix(n, base) || (strings.HasPrefix(n, ".") && !strings.HasPrefix(base, ".")) {
			continue
		}
		if e.IsDir() {
			n += "/"
		}
		out = append(out, line[:i]+dir+n)
	}
	sort.Strings(out)
	return out
}

// Get reads a small per-lesson state value.
func (b *Box) Get(key string) string {
	v, _ := os.ReadFile(filepath.Join(b.stateDir(), "k-"+key))
	return string(v)
}

// Set stores a small per-lesson state value.
func (b *Box) Set(key, val string) {
	_ = os.WriteFile(filepath.Join(b.stateDir(), "k-"+key), []byte(val), 0o644)
}
