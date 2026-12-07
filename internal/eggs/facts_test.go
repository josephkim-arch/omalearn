package eggs

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

func text(t *testing.T, line string, seed int64) string {
	t.Helper()
	e, ok := Match(line, theme.Fallback, seed)
	if !ok {
		t.Fatalf("no egg for %q", line)
	}
	return e.Text
}

// The rm -rf text explains the flags the learner typed, and only those.
func TestRmTextFollowsFlags(t *testing.T) {
	for _, tc := range []struct {
		line      string
		want, not []string
	}{
		{"rm -r ~", []string{"rm -r ~ means", "(-r)", "asking only about write-protected files"}, []string{"-f", "never"}},
		{"rm -R ~/*", []string{"(-R)", "write-protected", "home directory"}, []string{"-f"}},
		{"rm -rf ~", []string{"(-r)", "never asking (-f)"}, nil},
		{"rm -fr /*", []string{"(-r)", "never asking (-f)", "every file on the system"}, nil},
		{"rm -r -f ~/", []string{"(-r)", "never asking (-f)"}, nil},
		{"rm -rfi /*", []string{"asking before every file (-i)"}, []string{"never"}},
		{"rm -rif /*", []string{"never asking (-f)"}, []string{"every file (-i)"}},
		{"rm -rI ~", []string{"asking once before it starts (-I)"}, nil},
		{"rm --recursive --force $HOME", []string{"(--recursive)", "never asking (--force)", "home directory"}, nil},
		{"rm -rf --no-preserve-root /", []string{"--no-preserve-root switches off"}, []string{"refuses a bare / by default"}},
		{"sudo rm -rf /", []string{"sudo rm -rf / means: remove / ", "refuses a bare / by default (--preserve-root)"}, nil},
		{"RM -RF /", []string{"(-R)", "never asking (-f)"}, nil},
		// long options by unique prefix, as rm takes them (coreutils 9)
		{"rm -r --forc ~", []string{"never asking (--forc)"}, []string{"write-protected"}},
		{"rm -r --f ~", []string{"never asking (--f)"}, []string{"write-protected"}},
		{"rm --rec -f ~", []string{"(--rec)", "never asking (-f)"}, nil},
		{"rm -r --interactive ~", []string{"asking before every file (--interactive)"}, nil},
		{"rm -rf --interactive=once ~", []string{"asking once before it starts (--interactive=once)"}, []string{"never"}},
		{"rm -ri --interactive=never /*", []string{"never asking (--interactive=never)"}, []string{"every file ("}},
		{"rm -rf --inter=al ~", []string{"asking before every file (--inter=al)"}, nil},
		{"rm -rI --interactive=no ~", []string{"never asking (--interactive=no)"}, nil},
		{"rm -rf --no-preserve-root --preserve-root /", []string{"refuses a bare / by default"}, []string{"switches off"}},
		{"rm -rf -- /", []string{"(-r)", "never asking (-f)"}, nil},
		// root is never asked about write-protected files; -i still asks
		{"sudo rm -r /*", []string{"as root, so without asking even about write-protected files"}, []string{"asking only"}},
		{"sudo rm -ri /", []string{"asking before every file (-i)"}, []string{"as root"}},
	} {
		txt := text(t, tc.line, 0)
		for _, w := range tc.want {
			if !strings.Contains(txt, w) {
				t.Errorf("%q: missing %q in %q", tc.line, w, txt)
			}
		}
		for _, w := range tc.not {
			if strings.Contains(txt, w) {
				t.Errorf("%q: mentions %q: %q", tc.line, w, txt)
			}
		}
	}
}

// Lines rm refuses to run (a long option it rejects or can't resolve, or
// --help/--version, which print and exit) delete nothing, so no rm -rf egg:
// the sandbox runs them and shows rm's own message.
func TestRmRefusedLinesRun(t *testing.T) {
	for _, l := range []string{"rm -r --v ~", "rm -rf --ver /", "rm -rf --no-pres /", "rm -rf --no-preserve-root=yes /",
		"rm -rf --help /", "rm -r --version ~", "rm -r --interactive= ~", "rm -r --interactive=x ~", "rm -r --force=yes ~",
		"rm -r --bogus ~", "rm --preserve-root=x -r /"} {
		if e, ok := Match(l, theme.Fallback, 1); ok {
			t.Errorf("%q matched %s", l, e.ID)
		}
	}
	for opt, want := range map[string][2]string{
		"--f": {"force", ""}, "--forc": {"force", ""}, "--i": {"interactive", "always"}, "--inter=n": {"interactive", "never"},
		"--interactive=none": {"interactive", "never"}, "--interactive=y": {"interactive", "always"}, "--interactive=o": {"interactive", "once"},
		"--verb": {"verbose", ""}, "--vers": {"version", ""}, "--p": {"preserve-root", ""}, "--preserve-root=a": {"preserve-root", ""},
		"--no-preserve-root": {"no-preserve-root", ""}, "--d": {"dir", ""}, "--o": {"one-file-system", ""}, "--r": {"recursive", ""},
	} {
		if name, when, ok := rmLong(opt); !ok || name != want[0] || when != want[1] {
			t.Errorf("rmLong(%q) = %q, %q, %v; want %q, %q", opt, name, when, ok, want[0], want[1])
		}
	}
}

// "X isn't installed here" must be true: the sandbox shares /usr with this
// machine, so after `pacman -S cowsay` the egg's wording changes (the egg
// itself still plays, wherever it is run).
func TestInstalledWording(t *testing.T) {
	orig := installed
	defer func() { installed = orig }()
	cases := map[string]string{"emacs": "emacs", "cowsay hi": "cowsay", "cowthink hm": "cowthink", "sl": "sl", "lolcat hi": "lolcat"}
	for _, have := range []bool{false, true} {
		installed = func(string) bool { return have }
		for line, prog := range cases {
			for seed := int64(0); seed < 4; seed++ {
				e, ok := Match(line, theme.Fallback, seed)
				if !ok {
					t.Fatalf("%q no longer matches with installed=%v", line, have)
				}
				shown := e.Text
				if e.Render != nil { // what the host prints after the animation
					shown = ansi.Strip(e.Render(60, theme.Fallback))
				}
				claims := strings.Contains(shown, prog+" isn't installed")
				if strings.Contains(e.Text, prog+" isn't installed") != claims {
					t.Errorf("%q: Text and Render disagree about %s", line, prog)
				}
				if claims == have && (claims || line != "sl" || seed%2 == 0) {
					t.Errorf("installed=%v: %q says %q", have, line, e.Text)
				}
			}
		}
	}
	// the real answer asks onPath about the sandbox's PATH, whatever this
	// process's PATH is: hide everything from it, and offer a decoy
	decoys := t.TempDir()
	if err := os.WriteFile(filepath.Join(decoys, "omalearn-decoy"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", decoys)
	progs := []string{"emacs", "cowsay", "sl", "lolcat", "omalearn-decoy"}
	if es, err := os.ReadDir(sandboxPATH[len(sandboxPATH)-1]); err == nil && len(es) > 0 {
		progs = append(progs, es[0].Name(), es[len(es)-1].Name())
	}
	for _, prog := range progs {
		if orig(prog) != onPath(prog, sandboxPATH) {
			t.Errorf("installed(%q) = %v, but onPath(sandboxPATH) says otherwise", prog, orig(prog))
		}
	}
}

// installed looks where the practice shell looks: the sandbox's own PATH,
// not this test's (cron, env -i and CI run with other PATHs), and only an
// executable file counts.
func TestInstalledLooksInSandboxPATH(t *testing.T) {
	files, _ := filepath.Glob("../sandbox/*.go")
	var path string
	for _, f := range files {
		b, _ := os.ReadFile(f)
		if m := regexp.MustCompile(`"--setenv", "PATH", "([^"]*)"`).FindSubmatch(b); m != nil {
			path = string(m[1])
		}
	}
	if path == "" {
		t.Fatal(`internal/sandbox no longer has "--setenv", "PATH", "...": update this test and sandboxPATH`)
	}
	if got := strings.Join(sandboxPATH, ":"); got != path {
		t.Errorf("sandboxPATH %s, but the sandbox runs with PATH=%s", got, path)
	}
	a, b := t.TempDir(), t.TempDir()
	for name, mode := range map[string]os.FileMode{"tool": 0o755, "owner-only": 0o700, "data": 0o644} {
		if err := os.WriteFile(filepath.Join(b, name), []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(a, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(b, "tool"), filepath.Join(a, "link")); err != nil {
		t.Fatal(err)
	}
	dirs := []string{filepath.Join(a, "missing"), a, b}
	for name, want := range map[string]bool{"tool": true, "owner-only": true, "link": true, "data": false, "dir": false, "nothing": false} {
		if got := onPath(name, dirs); got != want {
			t.Errorf("onPath(%q) = %v, want %v", name, got, want)
		}
	}
	if onPath("tool", []string{a}) || onPath("tool", nil) {
		t.Error("onPath found a file outside the dirs it was given")
	}
}

// Facts the static eggs state, checked against this machine where they
// depend on it.
func TestEggFacts(t *testing.T) {
	// fork bomb: ulimit -u is one process limit; systemd's TasksMax for the
	// user slice is another, and can be the lower one.
	fork := text(t, ":(){ :|:& };:", 0)
	if strings.Contains(fork, "shows yours") {
		if out, err := exec.Command("bash", "-c", "ulimit -u").Output(); err == nil {
			u, _ := strconv.Atoi(strings.TrimSpace(string(out)))
			sl, _ := exec.Command("systemctl", "show", "user-"+strconv.Itoa(os.Getuid())+".slice", "-p", "TasksMax", "--value").Output()
			if tm, err := strconv.Atoi(strings.TrimSpace(string(sl))); err == nil && tm < u {
				t.Errorf("TasksMax %d < ulimit -u %d, but the fork bomb text calls ulimit -u the limit: %q", tm, u, fork)
			}
		}
	}
	if !strings.Contains(fork, "ulimit -u shows one of them") {
		t.Errorf("fork bomb text: %q", fork)
	}
	// sudo: the binary is in the sandbox (read-only /usr); it just can't
	// elevate there.
	sudo := text(t, "sudo ls", 0)
	if _, err := os.Stat("/usr/bin/sudo"); err == nil && strings.Contains(sudo, "no sudo") {
		t.Errorf("/usr/bin/sudo exists in the sandbox, but the egg says %q", sudo)
	}
	// vim: :q refuses to quit with unsaved changes (E37), so a joke that
	// promises a way out must give :q!.
	for seed := int64(0); seed < 3; seed++ {
		v := text(t, "vim", seed)
		if strings.Contains(v, ":q") && !strings.Contains(v, ":q!") && !strings.Contains(v, ":wq") {
			t.Errorf("vim joke gives :q without :q!: %q", v)
		}
		if strings.Contains(v, "never be stuck") && !strings.Contains(v, ":q!") {
			t.Errorf("vim joke promises a way out without :q!: %q", v)
		}
	}
}
