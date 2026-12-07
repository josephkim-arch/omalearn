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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
)

const (
	Home       = "/home/learner"
	runTimeout = 10 * time.Second
	maxOutput  = 64 << 10
)

// Persisted between commands: cwd, exported vars, and anything in ~/.bashrc.
const wrapper = `cd "$(cat /run/omalearn/cwd 2>/dev/null || echo ~)" 2>/dev/null || cd ~
__oma_cols="$COLUMNS" __oma_manw="$MANWIDTH" __oma_lines="$LINES"
[ -f /run/omalearn/env ] && . /run/omalearn/env 2>/dev/null
export COLUMNS="$__oma_cols" MANWIDTH="$__oma_manw" LINES="$__oma_lines"
unset __oma_cols __oma_manw __oma_lines
shopt -s expand_aliases
[ -f ~/.bashrc ] && . ~/.bashrc 2>/dev/null
eval "$1"
__oma_rc=$?
if [ -n "$OMALEARN_PERSIST" ]; then
  export -p | grep -v -E '^declare -x (OMALEARN_PERSIST|SHLVL|_|COLUMNS|MANWIDTH|LINES)=' > /run/omalearn/env
  printf '%s' "$PWD" > /run/omalearn/cwd
fi
exit $__oma_rc
`

var rootLocks sync.Map // filepath.Clean(Box.Root) -> *sync.Mutex

func lockForRoot(root string) *sync.Mutex {
	key := filepath.Clean(root)
	if v, ok := rootLocks.Load(key); ok {
		return v.(*sync.Mutex)
	}
	mu := &sync.Mutex{}
	actual, _ := rootLocks.LoadOrStore(key, mu)
	return actual.(*sync.Mutex)
}

type Box struct {
	Root string       // host dir holding home/ and state/
	cols atomic.Int32 // terminal columns for COLUMNS/MANWIDTH (default 76 when <= 0)
}

func (b *Box) lock() *sync.Mutex { return lockForRoot(b.Root) }

// SetCols sets the terminal column width used for COLUMNS/MANWIDTH.
// Safe to call concurrently with Run/Setup/Reset without holding the root lock.
func (b *Box) SetCols(n int) { b.cols.Store(int32(n)) }

// Cols returns the configured terminal column width, defaulting to 76 when <= 0.
func (b *Box) Cols() int {
	if c := int(b.cols.Load()); c > 0 {
		return c
	}
	return 76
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
	mu := b.lock()
	mu.Lock()
	defer mu.Unlock()
	if err := b.initDirs(); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *Box) initDirs() error {
	for _, d := range []string{b.HomeDir(), b.stateDir()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	// Present the learner as "learner" instead of the host user.
	uid, gid := os.Getuid(), os.Getgid()
	_ = os.WriteFile(filepath.Join(b.stateDir(), "passwd"), []byte(fmt.Sprintf(
		"root:x:0:0::/root:/usr/bin/bash\nlearner:x:%d:%d:Learner:%s:/usr/bin/bash\nnobody:x:65534:65534::/:/usr/bin/nologin\n", uid, gid, Home)), 0o644)
	_ = os.WriteFile(filepath.Join(b.stateDir(), "group"), []byte(fmt.Sprintf(
		"root:x:0:\nwheel:x:998:learner\nlearner:x:%d:\nnobody:x:65534:\n", gid)), 0o644)
	return nil
}

func (b *Box) HomeDir() string  { return filepath.Join(b.Root, "home") }
func (b *Box) stateDir() string { return filepath.Join(b.Root, "state") }

// Reset wipes the sandbox back to an empty home.
func (b *Box) Reset() error {
	mu := b.lock()
	mu.Lock()
	defer mu.Unlock()
	if err := os.RemoveAll(b.Root); err != nil {
		return err
	}
	return b.initDirs()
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
	return b.SetupContext(context.Background(), cmd)
}

// SetupContext is Setup, stopped early when ctx is cancelled.
func (b *Box) SetupContext(ctx context.Context, cmd string) Result {
	mu := b.lock()
	mu.Lock()
	defer mu.Unlock()
	if err := ctx.Err(); err != nil {
		r := Result{Command: cmd, Cwd: b.Cwd()}
		if errors.Is(err, context.Canceled) {
			r.Code = 130
		} else {
			r.TimedOut, r.Code = true, 124
		}
		return r
	}
	saved, _ := os.ReadFile(filepath.Join(b.stateDir(), "cwd"))
	_ = os.WriteFile(filepath.Join(b.stateDir(), "cwd"), []byte(Home), 0o644)
	r := b.execLocked(ctx, cmd, false, nil)
	if saved != nil {
		_ = os.WriteFile(filepath.Join(b.stateDir(), "cwd"), saved, 0o644)
	} else {
		_ = os.Remove(filepath.Join(b.stateDir(), "cwd"))
	}
	return r
}

func boxWidths(cols int) (int, int) {
	if cols <= 0 {
		cols = 76
	}
	manw := cols - 2
	if manw > 74 {
		manw = 74
	}
	if manw < 40 {
		manw = 40
	}
	return cols, manw
}

func (b *Box) exec(parent context.Context, cmd string, persist bool, live *Live) Result {
	mu := b.lock()
	mu.Lock()
	defer mu.Unlock()
	return b.execLocked(parent, cmd, persist, live)
}

func (b *Box) execLocked(parent context.Context, cmd string, persist bool, live *Live) Result {
	if err := parent.Err(); err != nil {
		r := Result{Command: cmd, Cwd: b.Cwd()}
		if errors.Is(err, context.Canceled) {
			r.Code = 130
		} else {
			r.TimedOut, r.Code = true, 124
		}
		return r
	}
	ctx, cancel := context.WithTimeout(parent, runTimeout)
	defer cancel()
	cols, manw := boxWidths(b.Cols())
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
		"--setenv", "NO_COLOR", "1", "--setenv", "SYSTEMD_COLORS", "0",
		"--setenv", "LANG", "C.UTF-8", "--setenv", "SHELL", "/usr/bin/bash",
		"--setenv", "COLUMNS", strconv.Itoa(cols), "--setenv", "MANWIDTH", strconv.Itoa(manw),
		"--setenv", "LINES", "24",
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
	cols, manw := boxWidths(cols)
	c := exec.CommandContext(ctx, "bash", "-c", cmd)
	c.Env = append(os.Environ(),
		"NO_COLOR=1",
		"SYSTEMD_COLORS=0",
		"PAGER=cat",
		"SYSTEMD_PAGER=cat",
		"GIT_PAGER=cat",
		"LINES=24",
		fmt.Sprintf("COLUMNS=%d", cols),
		fmt.Sprintf("MANWIDTH=%d", manw),
	)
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
		return err == nil && matchMode(st.Mode().Perm(), ch.Mode)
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

func matchMode(perm os.FileMode, spec string) bool {
	got := fmt.Sprintf("%o", perm)
	for _, opt := range strings.Split(spec, "|") {
		want := strings.TrimSpace(opt)
		if want == "" {
			continue
		}
		want = strings.TrimLeft(want, "0")
		if want == "" {
			want = "0"
		}
		if got == want {
			return true
		}
	}
	return false
}

// Passes reports whether all checks pass.
func (b *Box) Passes(s *lesson.Step, last *Result) bool {
	ok, _ := b.Diagnose(s, last)
	return ok
}

// Diagnose evaluates every check for s. If all pass, it returns (true, "").
// Otherwise it returns (false, msg) for the highest-priority failed check.
// Messages never leak expected patterns, texts, modes, answers, or raw
// internal .git paths.
func (b *Box) Diagnose(s *lesson.Step, last *Result) (ok bool, msg string) {
	if s == nil || len(s.Checks) == 0 {
		return false, ""
	}
	var (
		failed          bool
		hasNonCmd       bool
		allNonCmdPassed = true
		bestPri         = 100
		bestCh          lesson.Check
	)
	for _, ch := range s.Checks {
		if ch.Type != "command_regex" {
			hasNonCmd = true
		}
		if b.Check(ch, last) {
			continue
		}
		failed = true
		if ch.Type != "command_regex" {
			allNonCmdPassed = false
		}
		if p := checkPriority(ch.Type); p < bestPri {
			bestPri = p
			bestCh = ch
		}
	}
	if !failed {
		return true, ""
	}
	return false, b.diagnoseCheck(bestCh, last, hasNonCmd && allNonCmdPassed)
}

func checkPriority(typ string) int {
	switch typ {
	case "cwd":
		return 1
	case "path_exists":
		return 2
	case "path_absent":
		return 3
	case "file_mode":
		return 4
	case "file_contains", "file_regex":
		return 5
	case "output_not_contains", "output_not_regex":
		return 6
	case "output_contains", "output_regex":
		return 7
	case "command_regex":
		return 8
	default:
		return 9
	}
}

func gitPathDiag(checkType, p string) (string, bool) {
	clean := filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(p, "~/"), "~"))
	if !strings.Contains(clean, ".git/") && clean != ".git" && !strings.HasSuffix(clean, "/.git") {
		return "", false
	}
	switch {
	case strings.HasSuffix(clean, "/MERGE_HEAD") || clean == "MERGE_HEAD":
		switch checkType {
		case "path_exists":
			return "Expected an active merge conflict in this repo — trigger the conflict without resolving it yet.", true
		case "path_absent":
			return "Merge isn't finished yet — resolve the conflict and commit.", true
		default:
			return "Git merge state doesn't match the task yet.", true
		}
	case strings.HasSuffix(clean, "/HEAD") && !strings.Contains(clean, "/logs/"):
		if (checkType == "file_contains" || checkType == "file_regex") &&
			(strings.HasSuffix(clean, "/.git/HEAD") || clean == ".git/HEAD") {
			return "Not on the expected branch yet.", true
		}
		if checkType == "path_exists" {
			return "Repository metadata isn't in place yet — check your git command.", true
		}
		return "Git repository state doesn't match the task yet.", true
	case strings.Contains(clean, "index"):
		if checkType == "path_absent" {
			return "Git repository state doesn't match the task yet.", true
		}
		return "Changes aren't staged yet.", true
	default:
		return "Git repository state doesn't match the task yet.", true
	}
}

func (b *Box) diagnoseCheck(ch lesson.Check, last *Result, onlyCmdFailed bool) string {
	if ch.Msg != "" {
		return ch.Msg
	}
	switch ch.Type {
	case "cwd":
		return "Still in " + b.PromptPath() + " — not where this step ends."
	case "path_exists":
		if msg, ok := gitPathDiag(ch.Type, ch.Path); ok {
			return msg
		}
		st, err := os.Lstat(b.resolve(ch.Path))
		if err != nil {
			if ch.Dir != nil && *ch.Dir {
				return fmt.Sprintf("Directory '%s' doesn't exist yet.", ch.Path)
			}
			return fmt.Sprintf("File '%s' doesn't exist yet.", ch.Path)
		}
		if ch.Dir != nil && *ch.Dir && !st.IsDir() {
			return fmt.Sprintf("'%s' exists, but it's a file — expected a directory.", ch.Path)
		}
		if ch.Dir != nil && !*ch.Dir && st.IsDir() {
			return fmt.Sprintf("'%s' exists, but it's a directory — expected a file.", ch.Path)
		}
		return fmt.Sprintf("File '%s' doesn't exist yet.", ch.Path)
	case "path_absent":
		if msg, ok := gitPathDiag(ch.Type, ch.Path); ok {
			return msg
		}
		return fmt.Sprintf("'%s' still exists — remove or move it.", ch.Path)
	case "file_mode":
		if msg, ok := gitPathDiag(ch.Type, ch.Path); ok {
			return msg
		}
		st, err := os.Lstat(b.resolve(ch.Path))
		if err != nil {
			return fmt.Sprintf("'%s' doesn't exist yet.", ch.Path)
		}
		perm := st.Mode().Perm()
		permStr := strings.TrimPrefix(perm.String(), "-")
		octal := fmt.Sprintf("%03o", perm)
		return fmt.Sprintf("'%s' is currently %s (%s) — permissions don't match yet.", ch.Path, permStr, octal)
	case "file_contains", "file_regex":
		if msg, ok := gitPathDiag(ch.Type, ch.Path); ok {
			return msg
		}
		p := b.resolve(ch.Path)
		data, err := os.ReadFile(p)
		if err != nil {
			if st, serr := os.Stat(p); serr == nil && st.IsDir() {
				return fmt.Sprintf("'%s' exists, but it's a directory — expected a file.", ch.Path)
			}
			return fmt.Sprintf("File '%s' doesn't exist yet.", ch.Path)
		}
		if len(data) == 0 {
			return fmt.Sprintf("File '%s' exists, but it's empty.", ch.Path)
		}
		return fmt.Sprintf("'%s' doesn't have the expected contents yet.", ch.Path)
	case "output_not_contains", "output_not_regex":
		return "Output still includes lines that should be filtered out."
	case "output_contains", "output_regex":
		if last == nil || strings.TrimSpace(last.Output) == "" {
			return "Command produced no output — check that you printed the result."
		}
		return "Output didn't match yet — check your command, arguments, or flags."
	case "command_regex":
		if onlyCmdFailed {
			return "Result looks right, but this step asks for a specific command or flag — re-read the prompt."
		}
		return "Command didn't use the tool or syntax asked for — re-read the prompt."
	}
	return "Task requirements aren't met yet."
}

// Get reads a small per-lesson state value.
func (b *Box) Get(key string) string {
	mu := b.lock()
	mu.Lock()
	defer mu.Unlock()
	v, _ := os.ReadFile(filepath.Join(b.stateDir(), "k-"+key))
	return string(v)
}

// Set stores a small per-lesson state value.
func (b *Box) Set(key, val string) {
	mu := b.lock()
	mu.Lock()
	defer mu.Unlock()
	_ = os.WriteFile(filepath.Join(b.stateDir(), "k-"+key), []byte(val), 0o644)
}
