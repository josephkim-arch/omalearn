package sandbox

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
)

func openBox(t *testing.T) *Box {
	t.Helper()
	if !Available() {
		t.Skip("no bwrap")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	b, err := Open("test")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRun(t *testing.T) {
	b := openBox(t)
	if r := b.Run("echo hi; exit 3"); strings.TrimSpace(r.Output) != "hi" || r.Code != 3 || r.TimedOut {
		t.Fatalf("Run: %+v", r)
	}
	b.Run("mkdir -p d && cd d && export X=1")
	if r := b.Run("pwd; echo $X"); r.Output != "/home/learner/d\n1\n" || r.Cwd != "d" {
		t.Fatalf("cwd and exports must persist: %+v", r)
	}
}

// RunContext stops the command at once when cancelled (ctrl+c), reports
// 130, and the box keeps working.
func TestRunContextCancel(t *testing.T) {
	b := openBox(t)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	start := time.Now()
	r := b.RunContext(ctx, "echo started; sleep 8; echo never")
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("cancel took %v", d)
	}
	if r.Code != 130 || r.TimedOut || strings.Contains(r.Output, "never") {
		t.Fatalf("cancelled run: %+v", r)
	}
	if r := b.Run("echo ok"); strings.TrimSpace(r.Output) != "ok" || r.Code != 0 {
		t.Fatalf("next run after a cancel: %+v", r)
	}
	// a command that ends before the cancel keeps its result
	ctx2, cancel2 := context.WithCancel(context.Background())
	r = b.RunContext(ctx2, "exit 4")
	cancel2()
	if r.Code != 4 {
		t.Fatalf("finished run changed by a later cancel: %+v", r)
	}
}

// RunLive shows complete output lines while the command still runs (a
// follow command prints its first lines at once), and the final result is
// the same as RunContext's.
func TestRunLive(t *testing.T) {
	b := openBox(t)
	ctx, cancel := context.WithCancel(context.Background())
	var live Live
	done := make(chan Result, 1)
	go func() { done <- b.RunLive(ctx, "printf 'one\\ntwo\\npart'; sleep 8", &live) }()
	deadline := time.Now().Add(3 * time.Second)
	for live.Lines() != "one\ntwo\n" {
		if time.Now().After(deadline) {
			t.Fatalf("live lines %q", live.Lines())
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	r := <-done
	if r.Code != 130 || r.Output != "one\ntwo\npart" {
		t.Fatalf("result %+v", r)
	}
}

// testBox creates a lightweight filesystem-backed Box without requiring bwrap.
func testBox(t *testing.T) *Box {
	t.Helper()
	b := &Box{Root: t.TempDir()}
	for _, d := range []string{b.HomeDir(), b.stateDir()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

func boolPtr(v bool) *bool { return &v }

func setBoxCwd(t *testing.T, b *Box, rel string) {
	t.Helper()
	p := Home
	if rel != "" {
		p = Home + "/" + rel
	}
	if err := os.WriteFile(filepath.Join(b.stateDir(), "cwd"), []byte(p), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeBoxFile(t *testing.T, b *Box, rel, content string, mode os.FileMode) {
	t.Helper()
	p := filepath.Join(b.HomeDir(), rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

func mkdirBox(t *testing.T, b *Box, rel string, mode os.FileMode) {
	t.Helper()
	p := filepath.Join(b.HomeDir(), rel)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

func TestFileModeAlternatives(t *testing.T) {
	cases := []struct {
		name string
		perm os.FileMode
		spec string
		want bool
	}{
		{"single exact", 0o744, "744", true},
		{"single leading zero", 0o755, "0755", true},
		{"single mismatch", 0o644, "744", false},
		{"pipe match first", 0o755, "755|744|750|700", true},
		{"pipe match middle", 0o744, "755|744|750|700", true},
		{"pipe match last", 0o700, "755|744|750|700", true},
		{"pipe leading zeros", 0o750, "0755|0750", true},
		{"pipe mismatch", 0o644, "755|744|750|700", false},
		{"zero mode", 0o000, "000", true},
		{"zero mode pipe", 0o000, "600|000", true},
		{"empty spec", 0o644, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := testBox(t)
			writeBoxFile(t, b, "run.sh", "#!/bin/sh\n", tc.perm)
			ch := lesson.Check{Type: "file_mode", Path: "run.sh", Mode: tc.spec}
			if got := b.Check(ch, nil); got != tc.want {
				t.Fatalf("Check(perm=%03o, spec=%q) = %v, want %v", tc.perm, tc.spec, got, tc.want)
			}
		})
	}
}

func TestDiagnoseAllChecks(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(t *testing.T, b *Box)
		checks []lesson.Check
		last   *Result
		wantOK bool
		want   string
	}{
		{
			name:   "empty checks fails silently",
			checks: nil,
			wantOK: false,
			want:   "",
		},
		{
			name: "all checks pass",
			setup: func(t *testing.T, b *Box) {
				setBoxCwd(t, b, "work")
				writeBoxFile(t, b, "work/ok.txt", "hello\n", 0o644)
			},
			checks: []lesson.Check{
				{Type: "cwd", Path: "work"},
				{Type: "path_exists", Path: "work/ok.txt", Dir: boolPtr(false)},
				{Type: "file_mode", Path: "work/ok.txt", Mode: "644|640"},
				{Type: "file_contains", Path: "work/ok.txt", Text: "hello"},
				{Type: "output_contains", Text: "done"},
				{Type: "command_regex", Pattern: `^echo`},
			},
			last:   &Result{Command: "echo done", Output: "done\n"},
			wantOK: true,
			want:   "",
		},
		{
			name:   "cwd from home to subdir",
			checks: []lesson.Check{{Type: "cwd", Path: "projects/site/css"}},
			want:   "Still in ~ — not where this step ends.",
		},
		{
			name:   "cwd from subdir to home",
			setup:  func(t *testing.T, b *Box) { setBoxCwd(t, b, "notes") },
			checks: []lesson.Check{{Type: "cwd", Path: ""}},
			want:   "Still in ~/notes — not where this step ends.",
		},
		{
			name:   "path_exists missing dir",
			checks: []lesson.Check{{Type: "path_exists", Path: "work/2026", Dir: boolPtr(true)}},
			want:   "Directory 'work/2026' doesn't exist yet.",
		},
		{
			name:   "path_exists missing file explicit",
			checks: []lesson.Check{{Type: "path_exists", Path: "ideas.txt", Dir: boolPtr(false)}},
			want:   "File 'ideas.txt' doesn't exist yet.",
		},
		{
			name:   "path_exists missing file dir nil",
			checks: []lesson.Check{{Type: "path_exists", Path: "draft.txt"}},
			want:   "File 'draft.txt' doesn't exist yet.",
		},
		{
			name:   "path_exists file instead of dir",
			setup:  func(t *testing.T, b *Box) { writeBoxFile(t, b, "reports", "oops", 0o644) },
			checks: []lesson.Check{{Type: "path_exists", Path: "reports", Dir: boolPtr(true)}},
			want:   "'reports' exists, but it's a file — expected a directory.",
		},
		{
			name:   "path_exists dir instead of file",
			setup:  func(t *testing.T, b *Box) { mkdirBox(t, b, "ideas.txt", 0o755) },
			checks: []lesson.Check{{Type: "path_exists", Path: "ideas.txt", Dir: boolPtr(false)}},
			want:   "'ideas.txt' exists, but it's a directory — expected a file.",
		},
		{
			name:   "path_absent still present",
			setup:  func(t *testing.T, b *Box) { writeBoxFile(t, b, "old.txt", "x", 0o644) },
			checks: []lesson.Check{{Type: "path_absent", Path: "old.txt"}},
			want:   "'old.txt' still exists — remove or move it.",
		},
		{
			name:   "file_mode missing",
			checks: []lesson.Check{{Type: "file_mode", Path: "backup.sh", Mode: "744"}},
			want:   "'backup.sh' doesn't exist yet.",
		},
		{
			name:   "file_mode wrong permissions",
			setup:  func(t *testing.T, b *Box) { writeBoxFile(t, b, "backup.sh", "#!/bin/sh\n", 0o755) },
			checks: []lesson.Check{{Type: "file_mode", Path: "backup.sh", Mode: "744"}},
			want:   "'backup.sh' is currently rwxr-xr-x (755) — permissions don't match yet.",
		},
		{
			name:   "file_mode wrong permissions with pipe spec",
			setup:  func(t *testing.T, b *Box) { writeBoxFile(t, b, "script.sh", "#!/bin/sh\n", 0o644) },
			checks: []lesson.Check{{Type: "file_mode", Path: "script.sh", Mode: "755|744|750|700"}},
			want:   "'script.sh' is currently rw-r--r-- (644) — permissions don't match yet.",
		},
		{
			name:   "file_contains missing",
			checks: []lesson.Check{{Type: "file_contains", Path: "out.txt", Text: "secret-val"}},
			want:   "File 'out.txt' doesn't exist yet.",
		},
		{
			name:   "file_contains empty",
			setup:  func(t *testing.T, b *Box) { writeBoxFile(t, b, "out.txt", "", 0o644) },
			checks: []lesson.Check{{Type: "file_contains", Path: "out.txt", Text: "secret-val"}},
			want:   "File 'out.txt' exists, but it's empty.",
		},
		{
			name:   "file_contains wrong contents",
			setup:  func(t *testing.T, b *Box) { writeBoxFile(t, b, "out.txt", "something else\n", 0o644) },
			checks: []lesson.Check{{Type: "file_contains", Path: "out.txt", Text: "secret-val"}},
			want:   "'out.txt' doesn't have the expected contents yet.",
		},
		{
			name:   "file_regex missing",
			checks: []lesson.Check{{Type: "file_regex", Path: "cfg.ini", Pattern: `^port=80$`}},
			want:   "File 'cfg.ini' doesn't exist yet.",
		},
		{
			name:   "file_regex empty",
			setup:  func(t *testing.T, b *Box) { writeBoxFile(t, b, "cfg.ini", "", 0o644) },
			checks: []lesson.Check{{Type: "file_regex", Path: "cfg.ini", Pattern: `^port=80$`}},
			want:   "File 'cfg.ini' exists, but it's empty.",
		},
		{
			name:   "file_regex wrong contents",
			setup:  func(t *testing.T, b *Box) { writeBoxFile(t, b, "cfg.ini", "port=99\n", 0o644) },
			checks: []lesson.Check{{Type: "file_regex", Path: "cfg.ini", Pattern: `^port=80$`}},
			want:   "'cfg.ini' doesn't have the expected contents yet.",
		},
		{
			name:   "output_not_contains",
			checks: []lesson.Check{{Type: "output_not_contains", Text: "DEBUG"}},
			last:   &Result{Command: "cat app.log", Output: "DEBUG init\nINFO ok\n"},
			want:   "Output still includes lines that should be filtered out.",
		},
		{
			name:   "output_not_regex",
			checks: []lesson.Check{{Type: "output_not_regex", Pattern: `^#`}},
			last:   &Result{Command: "cat conf", Output: "# comment\nkey=val\n"},
			want:   "Output still includes lines that should be filtered out.",
		},
		{
			name:   "output_contains empty output",
			checks: []lesson.Check{{Type: "output_contains", Text: "hello"}},
			last:   &Result{Command: "true", Output: "   \n"},
			want:   "Command produced no output — check that you printed the result.",
		},
		{
			name:   "output_contains nil last",
			checks: []lesson.Check{{Type: "output_contains", Text: "hello"}},
			last:   nil,
			want:   "Command produced no output — check that you printed the result.",
		},
		{
			name:   "output_contains mismatch",
			checks: []lesson.Check{{Type: "output_contains", Text: "hello"}},
			last:   &Result{Command: "echo bye", Output: "bye\n"},
			want:   "Output didn't match yet — check your command, arguments, or flags.",
		},
		{
			name:   "output_regex expects silence without custom msg",
			checks: []lesson.Check{{Type: "output_regex", Pattern: "^$"}},
			last:   &Result{Command: "ls /nope > /dev/null", Output: "ls: cannot access '/nope'\n"},
			want:   "Output didn't match yet — check your command, arguments, or flags.",
		},
		{
			name:   "output_regex empty output",
			checks: []lesson.Check{{Type: "output_regex", Pattern: `\d+`}},
			last:   &Result{Command: "true", Output: ""},
			want:   "Command produced no output — check that you printed the result.",
		},
		{
			name:   "output_regex mismatch",
			checks: []lesson.Check{{Type: "output_regex", Pattern: `\d+`}},
			last:   &Result{Command: "echo abc", Output: "abc\n"},
			want:   "Output didn't match yet — check your command, arguments, or flags.",
		},
		{
			name: "command_regex only failed check when non-command checks passed",
			setup: func(t *testing.T, b *Box) {
				writeBoxFile(t, b, "notes.txt", "ok", 0o640)
			},
			checks: []lesson.Check{
				{Type: "file_mode", Path: "notes.txt", Mode: "640"},
				{Type: "command_regex", Pattern: `chmod 0?640 `},
			},
			last: &Result{Command: "chmod u=rw,g=r,o= notes.txt", Output: ""},
			want: "Result looks right, but this step asks for a specific command or flag — re-read the prompt.",
		},
		{
			name: "command_regex alone without other checks",
			checks: []lesson.Check{
				{Type: "command_regex", Pattern: `^ls -la`},
			},
			last: &Result{Command: "ls", Output: "a\n"},
			want: "Command didn't use the tool or syntax asked for — re-read the prompt.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := testBox(t)
			if tc.setup != nil {
				tc.setup(t, b)
			}
			step := &lesson.Step{Kind: "do", Checks: tc.checks}
			ok, msg := b.Diagnose(step, tc.last)
			if ok != tc.wantOK || msg != tc.want {
				t.Fatalf("Diagnose() = (%v, %q), want (%v, %q)", ok, msg, tc.wantOK, tc.want)
			}
			if pass := b.Passes(step, tc.last); pass != tc.wantOK {
				t.Fatalf("Passes() = %v, want %v", pass, tc.wantOK)
			}
		})
	}
}

func TestDiagnosePriority(t *testing.T) {
	b := testBox(t)
	writeBoxFile(t, b, "extra.txt", "remove me", 0o644)
	writeBoxFile(t, b, "script.sh", "", 0o644)

	// Priority order: cwd(1) < path_exists(2) < path_absent(3) < file_mode(4) <
	// file_contains/regex(5) < output_not_*(6) < output_*(7) < command_regex(8).
	allFailed := []lesson.Check{
		{Type: "command_regex", Pattern: `^exact-cmd`},
		{Type: "output_contains", Text: "expected"},
		{Type: "output_not_contains", Text: "bad"},
		{Type: "file_contains", Path: "script.sh", Text: "echo"},
		{Type: "file_mode", Path: "script.sh", Mode: "755"},
		{Type: "path_absent", Path: "extra.txt"},
		{Type: "path_exists", Path: "missing.txt", Dir: boolPtr(false)},
		{Type: "cwd", Path: "sub"},
	}
	last := &Result{Command: "wrong", Output: "bad output"}

	expectedMsgs := []string{
		"Still in ~ — not where this step ends.",
		"File 'missing.txt' doesn't exist yet.",
		"'extra.txt' still exists — remove or move it.",
		"'script.sh' is currently rw-r--r-- (644) — permissions don't match yet.",
		"File 'script.sh' exists, but it's empty.",
		"Output still includes lines that should be filtered out.",
		"Output didn't match yet — check your command, arguments, or flags.",
		"Command didn't use the tool or syntax asked for — re-read the prompt.",
	}
	// Drop the highest-priority check one at a time from the end of allFailed.
	for i, want := range expectedMsgs {
		checks := allFailed[:len(allFailed)-i]
		ok, msg := b.Diagnose(&lesson.Step{Checks: checks}, last)
		if ok || msg != want {
			t.Fatalf("round %d: got (%v, %q), want (false, %q)", i, ok, msg, want)
		}
	}
}

func TestDiagnoseGitSanitization(t *testing.T) {
	cases := []struct {
		name  string
		check lesson.Check
		setup func(t *testing.T, b *Box)
		want  string
	}{
		{
			name:  "HEAD branch check",
			check: lesson.Check{Type: "file_contains", Path: "app/.git/HEAD", Text: "refs/heads/feature"},
			setup: func(t *testing.T, b *Box) { writeBoxFile(t, b, "app/.git/HEAD", "ref: refs/heads/main\n", 0o644) },
			want:  "Not on the expected branch yet.",
		},
		{
			name:  "MERGE_HEAD path_exists expects active conflict",
			check: lesson.Check{Type: "path_exists", Path: "app/.git/MERGE_HEAD"},
			want:  "Expected an active merge conflict in this repo — trigger the conflict without resolving it yet.",
		},
		{
			name:  "MERGE_HEAD path_absent expects resolved merge",
			check: lesson.Check{Type: "path_absent", Path: "app/.git/MERGE_HEAD"},
			setup: func(t *testing.T, b *Box) { writeBoxFile(t, b, "app/.git/MERGE_HEAD", "deadbeef\n", 0o644) },
			want:  "Merge isn't finished yet — resolve the conflict and commit.",
		},
		{
			name:  "bare repo HEAD path_exists does not claim wrong branch",
			check: lesson.Check{Type: "path_exists", Path: "server/proj.git/HEAD"},
			want:  "Repository metadata isn't in place yet — check your git command.",
		},
		{
			name:  "index staged check",
			check: lesson.Check{Type: "file_contains", Path: "notes/.git/index", Text: "todo.md"},
			want:  "Changes aren't staged yet.",
		},
		{
			name:  "hook sentinel never leaked",
			check: lesson.Check{Type: "path_exists", Path: "server/proj.git/omalearn-docs-ok"},
			want:  "Git repository state doesn't match the task yet.",
		},
		{
			name:  "git config internal path",
			check: lesson.Check{Type: "file_regex", Path: "proj/.git/config", Pattern: `origin`},
			want:  "Git repository state doesn't match the task yet.",
		},
		{
			name:  "git dir path_exists",
			check: lesson.Check{Type: "path_exists", Path: "notes/.git", Dir: boolPtr(true)},
			want:  "Git repository state doesn't match the task yet.",
		},
		{
			name:  "git logs HEAD is repo state not branch",
			check: lesson.Check{Type: "file_contains", Path: "notes/.git/logs/HEAD", Text: "commit"},
			want:  "Git repository state doesn't match the task yet.",
		},
		{
			name:  "user .gitconfig is not internal",
			check: lesson.Check{Type: "file_regex", Path: ".gitconfig", Pattern: `name`},
			want:  "File '.gitconfig' doesn't exist yet.",
		},
		{
			name:  "user .gitignore is not internal",
			check: lesson.Check{Type: "file_regex", Path: "recipes/.gitignore", Pattern: `debug\.log`},
			want:  "File 'recipes/.gitignore' doesn't exist yet.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := testBox(t)
			if tc.setup != nil {
				tc.setup(t, b)
			}
			ok, msg := b.Diagnose(&lesson.Step{Checks: []lesson.Check{tc.check}}, &Result{})
			if ok || msg != tc.want {
				t.Fatalf("got (%v, %q), want (false, %q)", ok, msg, tc.want)
			}
			if strings.Contains(tc.check.Path, ".git/") || strings.HasSuffix(tc.check.Path, "/.git") {
				for _, leak := range []string{".git", "omalearn-docs-ok", "MERGE_HEAD", "HEAD", "index"} {
					if strings.Contains(msg, leak) {
						t.Errorf("sanitized message %q leaked %q", msg, leak)
					}
				}
			}
		})
	}
}

func TestDiagnoseNoSpoilerInvariant(t *testing.T) {
	const (
		secretAnswer  = "SUPER_SECRET_ANSWER_CMD"
		secretPattern = "UNIQUE_REGEX_PATTERN_XYZ"
		secretText    = "UNIQUE_EXPECTED_TEXT_ABC"
		secretMode    = "751"
	)
	b := testBox(t)
	writeBoxFile(t, b, "f.txt", "wrong content", 0o600)
	writeBoxFile(t, b, "present.txt", "here", 0o644)

	checks := []lesson.Check{
		{Type: "cwd", Path: "other"},
		{Type: "path_exists", Path: "nope.txt", Dir: boolPtr(false)},
		{Type: "path_absent", Path: "present.txt"},
		{Type: "file_mode", Path: "f.txt", Mode: secretMode},
		{Type: "file_contains", Path: "f.txt", Text: secretText},
		{Type: "file_regex", Path: "f.txt", Pattern: secretPattern},
		{Type: "output_not_contains", Text: secretText},
		{Type: "output_not_regex", Pattern: secretPattern},
		{Type: "output_contains", Text: secretText},
		{Type: "output_regex", Pattern: secretPattern},
		{Type: "command_regex", Pattern: secretPattern},
	}
	last := &Result{Command: "something-else", Output: secretText + " " + secretPattern}

	for _, ch := range checks {
		step := &lesson.Step{
			Kind:   "do",
			Answer: secretAnswer,
			Checks: []lesson.Check{ch},
		}
		// Ensure output_contains/output_regex fail rather than accidentally matching.
		r := last
		if ch.Type == "output_contains" || ch.Type == "output_regex" {
			r = &Result{Command: "something-else", Output: "unrelated output"}
		}
		ok, msg := b.Diagnose(step, r)
		if ok || msg == "" {
			t.Fatalf("%s: expected failed non-empty diagnostic, got (%v, %q)", ch.Type, ok, msg)
		}
		for _, secret := range []string{secretAnswer, secretPattern, secretText, secretMode} {
			if strings.Contains(msg, secret) {
				t.Errorf("%s: diagnostic %q leaked %q", ch.Type, msg, secret)
			}
		}
	}
}

func TestDiagnoseNoSpoilers(t *testing.T) {
	cur, err := lesson.Load(os.DirFS("../.."), "lessons")
	if err != nil {
		t.Fatalf("Load real curriculum: %v", err)
	}
	doCount := 0
	neutral := &Result{Code: 0}
	for _, tr := range cur.Tracks {
		for _, l := range tr.Lessons {
			for i := range l.Steps {
				st := &l.Steps[i]
				if st.Kind != "do" {
					continue
				}
				doCount++
				b := testBox(t)
				ok, msg := b.Diagnose(st, neutral)
				if !ok {
					if msg == "" {
						t.Errorf("%s step %d: failed Diagnose returned empty message", l.ID, i+1)
					}
					if len(st.Answer) >= 4 && strings.Contains(msg, st.Answer) {
						t.Errorf("%s step %d: diagnostic %q leaked answer %q", l.ID, i+1, msg, st.Answer)
					}
					if strings.Contains(msg, ".git/") || strings.Contains(msg, "/.git'") || strings.HasSuffix(msg, "/.git") {
						t.Errorf("%s step %d: diagnostic %q leaked internal .git path", l.ID, i+1, msg)
					}
					for _, ch := range st.Checks {
						if len(ch.Text) >= 4 && strings.Contains(msg, ch.Text) {
							t.Errorf("%s step %d (%s): diagnostic %q leaked check Text %q", l.ID, i+1, ch.Type, msg, ch.Text)
						}
						if len(ch.Pattern) >= 4 && strings.Contains(msg, ch.Pattern) {
							t.Errorf("%s step %d (%s): diagnostic %q leaked check Pattern %q", l.ID, i+1, ch.Type, msg, ch.Pattern)
						}
						if ch.Type == "cwd" && ch.Path != "" && strings.Contains(msg, ch.Path) {
							t.Errorf("%s step %d (cwd): diagnostic %q leaked target path %q", l.ID, i+1, msg, ch.Path)
						}
					}
				}
				// Independently verify every cwd check in the curriculum never names its target.
				for _, ch := range st.Checks {
					if ch.Type != "cwd" {
						continue
					}
					cb := testBox(t)
					if ch.Path == "" {
						setBoxCwd(t, cb, "elsewhere")
					}
					cok, cmsg := cb.Diagnose(&lesson.Step{Kind: "do", Checks: []lesson.Check{ch}}, neutral)
					if cok {
						t.Errorf("%s step %d: cwd check %q unexpectedly passed", l.ID, i+1, ch.Path)
					}
					if ch.Path != "" && strings.Contains(cmsg, ch.Path) {
						t.Errorf("%s step %d: cwd diagnostic %q leaked target %q", l.ID, i+1, cmsg, ch.Path)
					}
					if strings.Contains(cmsg, "move to") {
						t.Errorf("%s step %d: cwd diagnostic %q named destination", l.ID, i+1, cmsg)
					}
				}
			}
		}
	}
	if doCount == 0 {
		t.Fatal("expected do steps in real curriculum")
	}
	t.Logf("verified %d do steps across real curriculum", doCount)
}

func TestDiagnoseCheckMsgAndGitTypes(t *testing.T) {
	// Verify Check.Msg decodes from TOML and overrides default diagnostics.
	fsys := fstest.MapFS{
		"lessons/tracks.toml": {Data: []byte(`[[track]]
id = "t"
title = "T"
icon = "x"
blurb = "b"
level = "beginner"
`)},
		"lessons/t/01-msg.toml": {Data: []byte(`id = "t-01"
title = "Custom Msg"

[[step]]
kind = "do"
prompt = "Silence output"
answer = "true"
[[step.check]]
type = "output_regex"
pattern = "^$"
msg = "Command still produced output — silence both streams."

[[step]]
kind = "do"
prompt = "Make bare repo"
answer = "git init --bare server/proj.git"
[[step.check]]
type = "path_exists"
path = "server/proj.git/HEAD"
msg = "No bare repo at server/proj.git yet — initialize it without a working tree."
`)},
	}
	cur, err := lesson.Load(fsys, "lessons")
	if err != nil {
		t.Fatalf("Load with check.msg: %v", err)
	}
	l := cur.Lesson("t-01")
	b := testBox(t)

	ok, msg := b.Diagnose(&l.Steps[0], &Result{Command: "echo hi", Output: "hi\n"})
	if ok || msg != "Command still produced output — silence both streams." {
		t.Fatalf("custom msg on output_regex: got (%v, %q)", ok, msg)
	}
	ok, msg = b.Diagnose(&l.Steps[1], &Result{})
	if ok || msg != "No bare repo at server/proj.git yet — initialize it without a working tree." {
		t.Fatalf("custom msg on git path_exists: got (%v, %q)", ok, msg)
	}

	// Custom Msg also overrides cwd.
	ok, msg = b.Diagnose(&lesson.Step{
		Kind:   "do",
		Checks: []lesson.Check{{Type: "cwd", Path: "secret-dir", Msg: "Change into the target folder first."}},
	}, &Result{})
	if ok || msg != "Change into the target folder first." {
		t.Fatalf("custom msg on cwd: got (%v, %q)", ok, msg)
	}

	// MERGE_HEAD path_exists vs path_absent must give opposite, accurate diagnostics.
	okExists, msgExists := b.Diagnose(&lesson.Step{
		Kind:   "do",
		Checks: []lesson.Check{{Type: "path_exists", Path: "app/.git/MERGE_HEAD"}},
	}, &Result{})
	if okExists || strings.Contains(msgExists, "isn't finished") || !strings.Contains(msgExists, "conflict") {
		t.Fatalf("MERGE_HEAD path_exists: got (%v, %q)", okExists, msgExists)
	}

	writeBoxFile(t, b, "app/.git/MERGE_HEAD", "deadbeef\n", 0o644)
	okAbsent, msgAbsent := b.Diagnose(&lesson.Step{
		Kind:   "do",
		Checks: []lesson.Check{{Type: "path_absent", Path: "app/.git/MERGE_HEAD"}},
	}, &Result{})
	if okAbsent || !strings.Contains(msgAbsent, "isn't finished") {
		t.Fatalf("MERGE_HEAD path_absent: got (%v, %q)", okAbsent, msgAbsent)
	}
	if msgExists == msgAbsent {
		t.Fatalf("MERGE_HEAD path_exists and path_absent returned identical message %q", msgExists)
	}

	// Bare repo HEAD path_exists vs repo branch file_contains.
	okBare, msgBare := b.Diagnose(&lesson.Step{
		Kind:   "do",
		Checks: []lesson.Check{{Type: "path_exists", Path: "server/proj.git/HEAD"}},
	}, &Result{})
	if okBare || strings.Contains(msgBare, "branch") || msgBare != "Repository metadata isn't in place yet — check your git command." {
		t.Fatalf("bare HEAD path_exists: got (%v, %q)", okBare, msgBare)
	}
	okBranch, msgBranch := b.Diagnose(&lesson.Step{
		Kind:   "do",
		Checks: []lesson.Check{{Type: "file_contains", Path: "app/.git/HEAD", Text: "refs/heads/feature"}},
	}, &Result{})
	if okBranch || msgBranch != "Not on the expected branch yet." {
		t.Fatalf("branch HEAD file_contains: got (%v, %q)", okBranch, msgBranch)
	}

	// cwd diagnostic never leaks target path.
	setBoxCwd(t, b, "alpha")
	okCwd, msgCwd := b.Diagnose(&lesson.Step{
		Kind:   "do",
		Checks: []lesson.Check{{Type: "cwd", Path: "projects/secret-dest"}},
	}, &Result{})
	if okCwd || msgCwd != "Still in ~/alpha — not where this step ends." || strings.Contains(msgCwd, "secret-dest") {
		t.Fatalf("cwd diagnostic: got (%v, %q)", okCwd, msgCwd)
	}
}

func TestBoxColsEnv(t *testing.T) {
	b := openBox(t)

	// Default Cols (0) -> COLUMNS=76, MANWIDTH=74, LINES=24, NO_COLOR=1, SYSTEMD_COLORS=0.
	r := b.Run(`printf '%s %s %s %s %s %s' "$COLUMNS" "$MANWIDTH" "$LINES" "$NO_COLOR" "$SYSTEMD_COLORS" "$GIT_PAGER"`)
	if r.Code != 0 || r.Output != "76 74 24 1 0 cat" {
		t.Fatalf("default env: code=%d out=%q", r.Code, r.Output)
	}

	// Custom Cols=60 -> COLUMNS=60, MANWIDTH=58.
	b.SetCols(60)
	r = b.Run(`printf '%s %s' "$COLUMNS" "$MANWIDTH"`)
	if r.Code != 0 || r.Output != "60 58" {
		t.Fatalf("Cols=60 env: code=%d out=%q", r.Code, r.Output)
	}

	// Wide Cols=100 -> COLUMNS=100, MANWIDTH capped at 74.
	b.SetCols(100)
	r = b.Run(`printf '%s %s' "$COLUMNS" "$MANWIDTH"`)
	if r.Code != 0 || r.Output != "100 74" {
		t.Fatalf("Cols=100 env: code=%d out=%q", r.Code, r.Output)
	}

	// Narrow Cols=30 -> COLUMNS=30, MANWIDTH floored at 40.
	b.SetCols(30)
	r = b.Run(`printf '%s %s' "$COLUMNS" "$MANWIDTH"`)
	if r.Code != 0 || r.Output != "30 40" {
		t.Fatalf("Cols=30 env: code=%d out=%q", r.Code, r.Output)
	}

	// Stale COLUMNS/MANWIDTH in persisted state/env must not override Box.Cols.
	if err := os.WriteFile(filepath.Join(b.stateDir(), "env"), []byte("declare -x COLUMNS=\"100\"\ndeclare -x MANWIDTH=\"90\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b.SetCols(68)
	r = b.Run(`printf '%s %s' "$COLUMNS" "$MANWIDTH"`)
	if r.Code != 0 || r.Output != "68 66" {
		t.Fatalf("stale env override: code=%d out=%q", r.Code, r.Output)
	}

	// Explore also passes COLUMNS, MANWIDTH, LINES, GIT_PAGER.
	out, err := Explore(`printf '%s %s %s %s %s %s' "$COLUMNS" "$MANWIDTH" "$LINES" "$NO_COLOR" "$SYSTEMD_COLORS" "$GIT_PAGER"`, 60)
	if err != nil || out != "60 58 24 1 0 cat" {
		t.Fatalf("Explore env: err=%v out=%q", err, out)
	}

	// Concurrent exec/Reset/Set/Get on one Box must serialize cleanly without races or deadlocks.
	b.SetCols(76)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			if id%2 == 0 {
				b.Set("k", "v")
				_ = b.Get("k")
				_ = b.Run("echo ok")
			} else {
				_ = b.Reset()
				_ = b.Setup("true")
			}
		}(i)
	}
	wg.Wait()
}

func TestCompleteSandboxed(t *testing.T) {
	b := testBox(t)
	writeBoxFile(t, b, "hello.txt", "hi\n", 0o644)
	writeBoxFile(t, b, ".hidden", "shh\n", 0o644)
	writeBoxFile(t, b, "notes/plan.md", "plan\n", 0o644)

	// /home/learner/ completes sandbox home files, preserving the /home/learner/ prefix.
	got := b.Complete("ls /home/learner/")
	want := []string{"ls /home/learner/hello.txt", "ls /home/learner/notes/"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Complete(/home/learner/) = %v, want %v", got, want)
	}

	// Nested /home/learner/notes/ completes sandbox subdirectories.
	got = b.Complete("cat /home/learner/notes/p")
	want = []string{"cat /home/learner/notes/plan.md"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Complete(/home/learner/notes/p) = %v, want %v", got, want)
	}

	// /home/ returns ONLY learner/ and NEVER leaks host users!
	got = b.Complete("ls /home/")
	want = []string{"ls /home/learner/"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Complete(/home/) = %v, want %v", got, want)
	}
	if hostUser := os.Getenv("USER"); hostUser != "" && hostUser != "learner" {
		if leak := b.Complete("ls /home/" + hostUser + "/"); len(leak) != 0 {
			t.Fatalf("Complete(/home/%s/) leaked host files: %v", hostUser, leak)
		}
		if hostEnts, err := os.ReadDir("/home"); err == nil {
			for _, e := range hostEnts {
				if e.Name() == "learner" {
					continue
				}
				for _, item := range got {
					if strings.Contains(item, e.Name()) {
						t.Fatalf("Complete(/home/) leaked host user %q in %v", e.Name(), got)
					}
				}
			}
		}
	}

	// "/" returns only sandbox-exposed top-level dirs + home/.
	got = b.Complete("ls /")
	want = []string{"ls /bin/", "ls /etc/", "ls /home/", "ls /lib/", "ls /lib64/", "ls /sbin/", "ls /usr/"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Complete(/) = %v, want %v", got, want)
	}

	// Read-only bound paths like /etc still complete.
	got = b.Complete("cat /etc/os-r")
	foundOSRelease := false
	for _, item := range got {
		if item == "cat /etc/os-release" {
			foundOSRelease = true
		}
	}
	if !foundOSRelease {
		t.Fatalf("Complete(/etc/os-r) = %v, want cat /etc/os-release", got)
	}

	// Paths outside sandbox binds return nil.
	for _, outside := range []string{"ls /tmp/", "ls /root/", "ls /var/", "ls /proc/"} {
		if got := b.Complete(outside); len(got) != 0 {
			t.Fatalf("Complete(%q) = %v, want nil", outside, got)
		}
	}

	// Path traversal cannot escape into host filesystem.
	if got := b.Complete("ls ~/../"); !reflect.DeepEqual(got, []string{"ls ~/../learner/"}) {
		t.Fatalf("Complete(~/../) = %v, want [ls ~/../learner/]", got)
	}
	if got := b.Complete("ls /etc/../home/"); !reflect.DeepEqual(got, []string{"ls /etc/../home/learner/"}) {
		t.Fatalf("Complete(/etc/../home/) = %v, want [ls /etc/../home/learner/]", got)
	}

	// Relative completion from home, subdir, and read-only /etc cwd.
	if got := b.Complete("cat h"); !reflect.DeepEqual(got, []string{"cat hello.txt"}) {
		t.Fatalf("relative home Complete = %v", got)
	}
	setBoxCwd(t, b, "notes")
	if got := b.Complete("cat p"); !reflect.DeepEqual(got, []string{"cat plan.md"}) {
		t.Fatalf("relative subdir Complete = %v", got)
	}
	if err := os.WriteFile(filepath.Join(b.stateDir(), "cwd"), []byte("/etc"), 0o644); err != nil {
		t.Fatal(err)
	}
	got = b.Complete("cat os-r")
	foundOSRelease = false
	for _, item := range got {
		if item == "cat os-release" {
			foundOSRelease = true
		}
	}
	if !foundOSRelease {
		t.Fatalf("relative /etc Complete(cat os-r) = %v, want cat os-release", got)
	}
}

func TestCompleteSymlinkEscape(t *testing.T) {
	b := testBox(t)
	writeBoxFile(t, b, "notes/plan.md", "plan\n", 0o644)

	symlinks := map[string]string{
		"hh":      "/home",
		"root":    "/",
		"parent":  "..",
		"tmpdir":  "/tmp",
		"local":   "notes",
		"etclink": "/etc",
	}
	for name, target := range symlinks {
		if err := os.Symlink(target, filepath.Join(b.HomeDir(), name)); err != nil {
			t.Fatalf("symlink %s -> %s: %v", name, target, err)
		}
	}

	// Symlinks pointing outside sandbox home and ro-binds must never list host files.
	for _, cmd := range []string{
		"ls hh/",
		"ls ~/hh/",
		"ls /home/learner/hh/",
		"ls root/",
		"ls ~/root/",
		"ls /home/learner/root/",
		"ls parent/",
		"ls tmpdir/",
	} {
		if got := b.Complete(cmd); got != nil {
			t.Fatalf("Complete(%q) = %v, want nil", cmd, got)
		}
	}
	if hostUser := os.Getenv("USER"); hostUser != "" && hostUser != "learner" {
		if got := b.Complete("ls hh/" + hostUser + "/"); got != nil {
			t.Fatalf("Complete(ls hh/%s/) = %v, want nil", hostUser, got)
		}
	}

	// Symlink within sandbox home still completes normally.
	if got := b.Complete("ls local/"); !reflect.DeepEqual(got, []string{"ls local/plan.md"}) {
		t.Fatalf("Complete(ls local/) = %v, want [ls local/plan.md]", got)
	}

	// Symlink into sandbox ro-bind (/etc) and host ro-bind symlink (/bin -> /usr/bin) still work.
	gotEtc := b.Complete("cat etclink/os-r")
	found := false
	for _, item := range gotEtc {
		if item == "cat etclink/os-release" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Complete(cat etclink/os-r) = %v, want cat etclink/os-release", gotEtc)
	}
	if gotBin := b.Complete("ls /bin/"); len(gotBin) == 0 {
		t.Fatalf("Complete(ls /bin/) returned empty; /bin ro-bind symlink should still complete")
	}
}

func TestBoxColsRace(t *testing.T) {
	b := openBox(t)
	if got := b.Cols(); got != 76 {
		t.Fatalf("default Cols() = %d, want 76", got)
	}
	b.SetCols(0)
	if got := b.Cols(); got != 76 {
		t.Fatalf("SetCols(0) -> Cols() = %d, want 76", got)
	}
	b.SetCols(-12)
	if got := b.Cols(); got != 76 {
		t.Fatalf("SetCols(-12) -> Cols() = %d, want 76", got)
	}
	b.SetCols(64)
	if got := b.Cols(); got != 64 {
		t.Fatalf("SetCols(64) -> Cols() = %d, want 64", got)
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
				b.SetCols(50 + (i % 40))
			}
		}
	}()
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				if c := b.Cols(); c <= 0 {
					t.Errorf("Cols() returned non-positive %d", c)
					return
				}
			}
		}
	}()

	for i := 0; i < 6; i++ {
		r := b.Run(`printf '%s' "$COLUMNS"`)
		if r.Code != 0 || strings.TrimSpace(r.Output) == "" {
			close(stop)
			wg.Wait()
			t.Fatalf("run %d failed: %+v", i, r)
		}
	}
	close(stop)
	wg.Wait()
}

func TestTwoBoxesSameRootSerialize(t *testing.T) {
	if !Available() {
		t.Skip("no bwrap")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	b1, err := Open("shared-root")
	if err != nil {
		t.Fatal(err)
	}
	b2, err := Open("shared-root")
	if err != nil {
		t.Fatal(err)
	}
	if b1 == b2 || b1.Root != b2.Root {
		t.Fatalf("expected distinct Box instances with same Root: %p vs %p (%q vs %q)", b1, b2, b1.Root, b2.Root)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 32)
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 6; i++ {
			r := b1.Run("sleep 0.03; echo ok")
			if r.Code != 0 || strings.TrimSpace(r.Output) != "ok" {
				errs <- os.ErrInvalid
				t.Errorf("b1.Run iter %d failed during concurrent b2.Reset: %+v", i, r)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 6; i++ {
			if err := b2.Reset(); err != nil {
				errs <- err
				t.Errorf("b2.Reset iter %d failed: %v", i, err)
				return
			}
			b2.Set("k", "v")
			_ = b2.Get("k")
		}
	}()
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent two-Box failure: %v", err)
	}

	// SetupContext cancels promptly and leaves the box usable.
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	start := time.Now()
	r := b1.SetupContext(ctx, "sleep 8; echo never")
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("SetupContext cancel took %v", d)
	}
	if r.Code != 130 || r.TimedOut || strings.Contains(r.Output, "never") {
		t.Fatalf("SetupContext cancelled result: %+v", r)
	}
	if r := b2.Run("echo ready"); r.Code != 0 || strings.TrimSpace(r.Output) != "ready" {
		t.Fatalf("box unusable after SetupContext cancel: %+v", r)
	}
}
