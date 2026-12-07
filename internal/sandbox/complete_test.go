package sandbox

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
)

func TestCompleteLineSymlinkEscape(t *testing.T) {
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

	// Symlinks escaping sandbox must never list host files, even via quotes or '='.
	for _, cmd := range []string{
		"ls hh/",
		"ls ~/hh/",
		"ls /home/learner/hh/",
		`cat "hh/`,
		`cat 'hh/`,
		"grep --file=hh/",
		"ls root/",
		`cat "root/`,
		"grep --file=root/",
		"ls parent/",
		"ls tmpdir/",
	} {
		res := b.CompleteLine(cmd, nil)
		if res.Total != 0 || len(res.Lines) != 0 || res.Cmd {
			t.Fatalf("CompleteLine(%q) = %+v, want empty non-cmd completion", cmd, res)
		}
	}

	// Symlink within sandbox home still completes normally (including quoted and '=').
	if res := b.CompleteLine("ls local/", nil); !reflect.DeepEqual(res.Lines, []string{"ls local/plan.md"}) || !reflect.DeepEqual(res.Names, []string{"plan.md"}) {
		t.Fatalf("CompleteLine(ls local/) = %+v", res)
	}
	if res := b.CompleteLine(`cat "local/p`, nil); !reflect.DeepEqual(res.Lines, []string{`cat "local/plan.md"`}) {
		t.Fatalf("CompleteLine(cat \"local/p) = %+v", res)
	}
	if res := b.CompleteLine("grep --file=local/p", nil); !reflect.DeepEqual(res.Lines, []string{"grep --file=local/plan.md"}) {
		t.Fatalf("CompleteLine(grep --file=local/p) = %+v", res)
	}

	// Symlink into sandbox ro-bind (/etc) still completes.
	resEtc := b.CompleteLine("cat etclink/os-r", nil)
	if !slices.Contains(resEtc.Lines, "cat etclink/os-release") {
		t.Fatalf("CompleteLine(cat etclink/os-r) = %+v, want cat etclink/os-release", resEtc)
	}
}

func TestCmdPosition(t *testing.T) {
	b := testBox(t)
	writeBoxFile(t, b, "hello.txt", "hi\n", 0o644)
	writeBoxFile(t, b, "script.sh", "#!/bin/sh\n", 0o755)

	cmdCases := []struct {
		line     string
		wantWord string
		wantOff  int
	}{
		{"", "", 0},
		{"   ", "", 3},
		{"mk", "mk", 0},
		{"ls | gr", "gr", 5},
		{"ls | ", "", 5},
		{"ls |& gr", "gr", 6},
		{"a && mk", "mk", 5},
		{"a || mk", "mk", 5},
		{"a; mk", "mk", 3},
		{"a;mk", "mk", 2},
		{"a & mk", "mk", 4},
		{"sudo pac", "pac", 5},
		{"sudo -u root pac", "pac", 13},
		{"sudo -i -u root pac", "pac", 16},
		{"sudo -- pac", "pac", 8},
		{"env FOO=1 mk", "mk", 10},
		{"env -i FOO=1 mk", "mk", 13},
		{"env -C /tmp mk", "mk", 12},
		{"env -u PATH mk", "mk", 12},
		{"FOO=1 mk", "mk", 6},
		{`FOO="a b" mk`, "mk", 10},
		{"command mk", "mk", 8},
		{"command -v mk", "mk", 11},
		{"exec mk", "mk", 5},
		{"nohup mk", "mk", 6},
		{"time mk", "mk", 5},
		{"time -p mk", "mk", 8},
		{"builtin ec", "ec", 8},
		{"! mk", "mk", 2},
		{"echo $(da", "da", 7},
		{"echo `da", "da", 6},
		{"(mk", "mk", 1},
		{"echo $(ls | gr", "gr", 12},
		{"diff <(gr", "gr", 7},
		{"> out.txt mk", "mk", 10},
	}
	for _, tc := range cmdCases {
		sc := scanLine(tc.line)
		if !sc.cmdPos || sc.word != tc.wantWord || sc.wordStart != tc.wantOff {
			t.Errorf("scanLine(%q) = {cmdPos:%v word:%q off:%d}, want {cmdPos:true word:%q off:%d}",
				tc.line, sc.cmdPos, sc.word, sc.wordStart, tc.wantWord, tc.wantOff)
		}
		res := b.CompleteLine(tc.line, []string{"mkdir", "grep", "pacman", "date", "echo"})
		if !res.Cmd {
			t.Errorf("CompleteLine(%q).Cmd = false, want true", tc.line)
		}
	}

	nonCmdCases := []string{
		`echo "mk`,
		`echo 'mk`,
		`"mk`,
		`'mk`,
		"ls mk",
		"./sc",
		"/usr/bin/mk",
		"~/bin/mk",
		"-h",
		"--help",
		"$PA",
		".hid",
		"grep --file=he",
		"FOO=he",
		"sudo -u ro",
		"env -C /t",
		"ls &> he",
		"ls >&2 mk",
		"ls 2>&1 mk",
		"ls <&0 mk",
		"echo $(ls) mk",
		"echo `ls` mk",
		"(ls) mk",
		"> he",
		`echo "a | mk`,
		`echo 'a; mk`,
		`echo a\; mk`,
	}
	for _, line := range nonCmdCases {
		sc := scanLine(line)
		if sc.cmdPos {
			t.Errorf("scanLine(%q).cmdPos = true (word=%q), want false", line, sc.word)
		}
		res := b.CompleteLine(line, []string{"mkdir", "grep"})
		if res.Cmd {
			t.Errorf("CompleteLine(%q).Cmd = true, want false", line)
		}
	}

	// Verify actual replacement lines in command positions.
	if res := b.CompleteLine("echo $(dat", nil); !slices.Contains(res.Lines, "echo $(date") {
		t.Fatalf("CompleteLine(echo $(dat) = %+v, want echo $(date", res)
	}
	if res := b.CompleteLine("a;mkdi", nil); !reflect.DeepEqual(res.Lines, []string{"a;mkdir"}) {
		t.Fatalf("CompleteLine(a;mkdi) = %+v, want [a;mkdir]", res)
	}
	if res := b.CompleteLine("sudo -u root mkdi", nil); !reflect.DeepEqual(res.Lines, []string{"sudo -u root mkdir"}) {
		t.Fatalf("CompleteLine(sudo -u root mkdi) = %+v, want [sudo -u root mkdir]", res)
	}
	if res := b.CompleteLine("./sc", nil); !reflect.DeepEqual(res.Lines, []string{"./script.sh"}) {
		t.Fatalf("CompleteLine(./sc) = %+v, want [./script.sh]", res)
	}
}

func TestCmdSourcesRanked(t *testing.T) {
	b := testBox(t)

	// Tier 1 (lesson heads) must rank ahead of Tier 3 (PATH), even when alphabetically later,
	// and never duplicate across tiers.
	res := b.CompleteLine("mk", []string{"mktemp", "mkdir", "mktemp"})
	if !res.Cmd {
		t.Fatalf("expected Cmd=true, got %+v", res)
	}
	if len(res.Names) < 3 {
		t.Fatalf("expected >=3 mk* commands, got %v", res.Names)
	}
	if res.Names[0] != "mktemp" || res.Names[1] != "mkdir" {
		t.Fatalf("lesson heads must rank first in order: got %v", res.Names[:min(5, len(res.Names))])
	}
	seen := map[string]bool{}
	for _, n := range res.Names {
		if seen[n] {
			t.Fatalf("duplicate command %q in %v", n, res.Names)
		}
		seen[n] = true
	}

	// Tier 1 (lesson head) > Tier 2 (builtins/keywords) > Tier 3 (PATH).
	resEx := b.CompleteLine("ex", []string{"expr"})
	if len(resEx.Names) < 4 {
		t.Fatalf("expected >=4 ex* commands, got %v", resEx.Names)
	}
	if resEx.Names[0] != "expr" {
		t.Fatalf("lesson head 'expr' should be first, got %v", resEx.Names)
	}
	// Next should be bash builtins exec, exit, export before other PATH binaries.
	wantBuiltins := []string{"exec", "exit", "export"}
	if !reflect.DeepEqual(resEx.Names[1:4], wantBuiltins) {
		t.Fatalf("builtins should rank right after lesson heads: got %v, want %v at [1:4]", resEx.Names, wantBuiltins)
	}
	// Builtins rank before PATH even without lesson heads.
	resNoLesson := b.CompleteLine("ex", nil)
	if len(resNoLesson.Names) < 4 || !reflect.DeepEqual(resNoLesson.Names[:3], wantBuiltins) {
		t.Fatalf("without lesson heads, builtins should rank first: got %v", resNoLesson.Names)
	}
}

func TestCmdNamesSandboxOnly(t *testing.T) {
	fakeDir := t.TempDir()
	fakeName := "omalearn-fake-host-only-cmd"
	fakePath := filepath.Join(fakeDir, fakeName)
	if err := os.WriteFile(fakePath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fakeDir+":"+os.Getenv("PATH"))

	cmds := Commands()
	if len(cmds) == 0 {
		t.Fatal("Commands() returned empty list")
	}
	if !sort.StringsAreSorted(cmds) {
		t.Fatal("Commands() must be sorted")
	}
	if slices.Contains(cmds, fakeName) {
		t.Fatalf("Commands() leaked host PATH binary %q", fakeName)
	}
	if !slices.Contains(cmds, "ls") || !slices.Contains(cmds, "mkdir") {
		t.Fatalf("Commands() missing core sandbox binaries")
	}
	// Subdirectories and punctuation names (like '[') must not appear.
	for _, bad := range []string{"[", "core_perl", "vendor_perl", "site_perl"} {
		if slices.Contains(cmds, bad) {
			t.Fatalf("Commands() should not contain %q", bad)
		}
	}

	b := testBox(t)
	if res := b.CompleteLine("omalearn-fake", nil); res.Total != 0 {
		t.Fatalf("CompleteLine offered host-only PATH binary: %+v", res)
	}
	// Even if passed in lessonCmds, a host-only binary outside sandbox PATH must be filtered out.
	if res := b.CompleteLine("omalearn-fake", []string{fakeName}); res.Total != 0 {
		t.Fatalf("CompleteLine offered host-only lessonCmd: %+v", res)
	}

	// Mutating the slice returned by Commands() must not corrupt the cached list.
	cmds[0] = "MUTATED_SENTINEL"
	if slices.Contains(Commands(), "MUTATED_SENTINEL") {
		t.Fatal("Commands() returned mutable alias to internal cache")
	}
}

func TestCmdEmptyWord(t *testing.T) {
	b := testBox(t)
	heads := []string{"pwd", "ls", "cd", "globs", "--help", "> / >>"}

	for _, line := range []string{"", "   ", "ls | ", "a && ", "sudo ", "FOO=1 "} {
		res := b.CompleteLine(line, heads)
		if !res.Cmd {
			t.Fatalf("CompleteLine(%q).Cmd = false, want true", line)
		}
		wantNames := []string{"pwd", "ls", "cd"}
		if !reflect.DeepEqual(res.Names, wantNames) || res.Total != 3 {
			t.Fatalf("CompleteLine(%q) = Names:%v Total:%d, want %v (3)", line, res.Names, res.Total, wantNames)
		}
		wantLines := []string{line + "pwd", line + "ls", line + "cd"}
		if !reflect.DeepEqual(res.Lines, wantLines) {
			t.Fatalf("CompleteLine(%q).Lines = %v, want %v", line, res.Lines, wantLines)
		}
		if res.Common != line {
			t.Fatalf("CompleteLine(%q).Common = %q, want %q", line, res.Common, line)
		}
	}

	// Empty word with no lesson heads returns nothing (never dumps /usr/bin).
	if res := b.CompleteLine("", nil); res.Total != 0 || len(res.Lines) != 0 || !res.Cmd {
		t.Fatalf("CompleteLine(\"\", nil) = %+v, want empty Cmd completion", res)
	}
}

func TestCmdCapAndPrefix(t *testing.T) {
	b := testBox(t)

	// Command completion with >64 matches on /usr/bin ("p" has hundreds of binaries).
	res := b.CompleteLine("p", nil)
	if !res.Cmd {
		t.Fatalf("expected Cmd=true, got %+v", res)
	}
	if res.Total <= maxCompletions {
		t.Fatalf("expected >%d commands starting with 'p', got %d", maxCompletions, res.Total)
	}
	if len(res.Lines) != maxCompletions || len(res.Names) != maxCompletions {
		t.Fatalf("expected capped len=%d, got lines=%d names=%d", maxCompletions, len(res.Lines), len(res.Names))
	}
	if res.Common != "p" {
		t.Fatalf("Common = %q, want %q", res.Common, "p")
	}

	// Common prefix must be computed across ALL matches BEFORE capping at 64:
	// 65 files starting with "aaa-" plus 1 file "aab-00" -> capped slice only sees
	// "aaa-*", so naive prefix on Lines[:64] would wrongly return "cat aaa-".
	for i := 0; i < 65; i++ {
		writeBoxFile(t, b, fmt.Sprintf("aaa-%02d.txt", i), "x\n", 0o644)
	}
	writeBoxFile(t, b, "aab-00.txt", "x\n", 0o644)

	pres := b.CompleteLine("cat aa", nil)
	if pres.Cmd {
		t.Fatalf("expected Cmd=false for path completion")
	}
	if pres.Total != 66 {
		t.Fatalf("Total = %d, want 66", pres.Total)
	}
	if len(pres.Lines) != maxCompletions || len(pres.Names) != maxCompletions {
		t.Fatalf("expected capped len=%d, got lines=%d names=%d", maxCompletions, len(pres.Lines), len(pres.Names))
	}
	if pres.Common != "cat aa" {
		t.Fatalf("Common = %q, want %q (must include uncapped 66th entry aab-00.txt)", pres.Common, "cat aa")
	}
	// Verify that Lines[:64] alone would indeed have had a longer prefix "cat aaa-".
	if gotCapped := commonPrefixStrings(pres.Lines); gotCapped != "cat aaa-" {
		t.Fatalf("test setup sanity check failed: commonPrefix(Lines[:64]) = %q, want %q", gotCapped, "cat aaa-")
	}
}

func TestCompleteEscapes(t *testing.T) {
	b := testBox(t)
	writeBoxFile(t, b, "hello.txt", "hi\n", 0o644)
	writeBoxFile(t, b, "my file.txt", "space\n", 0o644)
	writeBoxFile(t, b, "my dir/hello world.txt", "nested\n", 0o644)
	writeBoxFile(t, b, "amp&file.txt", "amp\n", 0o644)
	writeBoxFile(t, b, "it's.txt", "apos\n", 0o644)
	writeBoxFile(t, b, "notes/plan.md", "plan\n", 0o644)

	// Unquoted filename with space gets backslash-escaped.
	if res := b.CompleteLine("cat my\\ f", nil); !reflect.DeepEqual(res.Lines, []string{`cat my\ file.txt`}) || !reflect.DeepEqual(res.Names, []string{"my file.txt"}) {
		t.Fatalf("cat my\\ f = %+v", res)
	}
	// Unquoted multiple matches with spaces share escaped common prefix `cat my\ `.
	if res := b.CompleteLine("cat my", nil); !reflect.DeepEqual(res.Lines, []string{`cat my\ dir/`, `cat my\ file.txt`}) || res.Common != `cat my\ ` {
		t.Fatalf("cat my = %+v", res)
	}
	// Completing inside an escaped directory containing a space.
	if res := b.CompleteLine(`cat my\ dir/h`, nil); !reflect.DeepEqual(res.Lines, []string{`cat my\ dir/hello\ world.txt`}) {
		t.Fatalf("cat my\\ dir/h = %+v", res)
	}
	// Special shell metacharacters get backslash-escaped when unquoted.
	if res := b.CompleteLine("cat amp", nil); !reflect.DeepEqual(res.Lines, []string{`cat amp\&file.txt`}) {
		t.Fatalf("cat amp = %+v", res)
	}
	if res := b.CompleteLine("cat it", nil); !reflect.DeepEqual(res.Lines, []string{`cat it\'s.txt`}) {
		t.Fatalf("cat it = %+v", res)
	}

	// Path word after '=' (e.g. grep --file=he, --file=my, --file="my).
	if res := b.CompleteLine("grep --file=he", nil); !reflect.DeepEqual(res.Lines, []string{"grep --file=hello.txt"}) {
		t.Fatalf("grep --file=he = %+v", res)
	}
	if res := b.CompleteLine(`grep --file=my\ f`, nil); !reflect.DeepEqual(res.Lines, []string{`grep --file=my\ file.txt`}) {
		t.Fatalf("grep --file=my\\ f = %+v", res)
	}
	if res := b.CompleteLine(`grep --file="he`, nil); !reflect.DeepEqual(res.Lines, []string{`grep --file="hello.txt"`}) {
		t.Fatalf(`grep --file="he = %+v`, res)
	}
	if res := b.CompleteLine(`grep --file="my f`, nil); !reflect.DeepEqual(res.Lines, []string{`grep --file="my file.txt"`}) {
		t.Fatalf(`grep --file="my f = %+v`, res)
	}

	// Quoted paths preserve quotes and do NOT backslash-escape spaces.
	if res := b.CompleteLine(`cat "he`, nil); !reflect.DeepEqual(res.Lines, []string{`cat "hello.txt"`}) {
		t.Fatalf(`cat "he = %+v`, res)
	}
	if res := b.CompleteLine(`cat "my f`, nil); !reflect.DeepEqual(res.Lines, []string{`cat "my file.txt"`}) {
		t.Fatalf(`cat "my f = %+v`, res)
	}
	if res := b.CompleteLine(`cat 'my f`, nil); !reflect.DeepEqual(res.Lines, []string{`cat 'my file.txt'`}) {
		t.Fatalf(`cat 'my f = %+v`, res)
	}
	// Quoted directory stays open (no closing quote) so learner can continue typing inside it.
	if res := b.CompleteLine(`cd "no`, nil); !reflect.DeepEqual(res.Lines, []string{`cd "notes/`}) {
		t.Fatalf(`cd "no = %+v`, res)
	}
	// Multiple matches inside quotes keep Common unclosed.
	if res := b.CompleteLine(`cat "my`, nil); res.Common != `cat "my ` || res.Total != 2 {
		t.Fatalf(`cat "my = %+v, want Common='cat "my ' Total=2`, res)
	}
	// Single-quoted filename with apostrophe uses bash '\'' escaping.
	if res := b.CompleteLine(`cat 'it`, nil); !reflect.DeepEqual(res.Lines, []string{`cat 'it'\''s.txt'`}) {
		t.Fatalf(`cat 'it = %+v`, res)
	}
	// Already-closed quote does not append a duplicate quote.
	if res := b.CompleteLine(`cat "hello.txt"`, nil); res.Total != 0 {
		t.Fatalf(`cat "hello.txt" = %+v, want empty`, res)
	}

	// Split-escape common prefix must not leave a dangling trailing backslash.
	writeBoxFile(t, b, "split a.txt", "1\n", 0o644)
	writeBoxFile(t, b, "split!b.txt", "2\n", 0o644)
	if res := b.CompleteLine("cat split", nil); res.Common != "cat split" {
		t.Fatalf("cat split Common = %q, want %q (no dangling backslash)", res.Common, "cat split")
	}

	// Rune-safe common prefix with multi-byte UTF-8 filenames.
	writeBoxFile(t, b, "café1.txt", "1\n", 0o644)
	writeBoxFile(t, b, "cafè2.txt", "2\n", 0o644)
	if res := b.CompleteLine("cat caf", nil); res.Common != "cat caf" || res.Total != 2 {
		t.Fatalf("UTF-8 common prefix = %+v, want Common='cat caf' Total=2", res)
	}

	// Complete() (direct path branch) also benefits from R8 escaping, '=', and quotes.
	if got := b.Complete("grep --file=he"); !reflect.DeepEqual(got, []string{"grep --file=hello.txt"}) {
		t.Fatalf("Complete(grep --file=he) = %v", got)
	}
	if got := b.Complete(`cat "he`); !reflect.DeepEqual(got, []string{`cat "hello.txt"`}) {
		t.Fatalf(`Complete(cat "he) = %v`, got)
	}

	// Nil Box must never panic.
	var nilBox *Box
	if res := nilBox.CompleteLine("cat he", nil); res.Total != 0 {
		t.Fatalf("nil Box path CompleteLine = %+v, want empty", res)
	}
	if res := nilBox.CompleteLine("mkdi", nil); !reflect.DeepEqual(res.Lines, []string{"mkdir"}) {
		t.Fatalf("nil Box cmd CompleteLine = %+v, want [mkdir]", res)
	}
}

func TestLessonHeadsValid(t *testing.T) {
	cur, err := lesson.Load(os.DirFS("../.."), "lessons")
	if err != nil {
		t.Fatalf("Load curriculum: %v", err)
	}
	b := testBox(t)

	// Explicitly verify non-command tokens are rejected.
	junk := []string{"> / >>", "$( )", "--help", "./script", ".gitignore", "globs", "shebang", "|", "&&", "||", ";", "&", "$?", "<", "2> / 2>&1", "&> /dev/null", "history expansion"}
	if res := b.CompleteLine("", junk); res.Total != 0 {
		t.Fatalf("CompleteLine(\"\", junk) = %+v, want 0 valid commands", res)
	}

	totalValid := 0
	for _, tr := range cur.Tracks {
		for _, l := range tr.Lessons {
			var heads []string
			for _, c := range l.Cmds {
				if f := strings.Fields(c.Name); len(f) > 0 {
					heads = append(heads, f[0])
				}
			}
			res := b.CompleteLine("", heads)
			seen := map[string]bool{}
			for _, name := range res.Names {
				if !isValidCmdToken(name) {
					t.Errorf("%s: invalid command token %q offered", l.ID, name)
				}
				if !isKnownCommand(name) {
					t.Errorf("%s: unknown command %q offered", l.ID, name)
				}
				if seen[name] {
					t.Errorf("%s: duplicate lesson head %q", l.ID, name)
				}
				seen[name] = true
				totalValid++
			}
			// Also verify passing raw c.Name values never leaks an invalid token.
			var rawNames []string
			for _, c := range l.Cmds {
				rawNames = append(rawNames, c.Name)
			}
			rawRes := b.CompleteLine("", rawNames)
			for _, name := range rawRes.Names {
				if !isValidCmdToken(name) || !isKnownCommand(name) {
					t.Errorf("%s: raw cmd name leaked invalid token %q", l.ID, name)
				}
			}
		}
	}
	if totalValid == 0 {
		t.Fatal("expected valid lesson heads across curriculum")
	}
}

func TestBuiltinsMatchLocalBash(t *testing.T) {
	out, err := exec.Command("bash", "-c", "compgen -b; compgen -k").Output()
	if err != nil {
		t.Skipf("bash compgen unavailable: %v", err)
	}
	wantSet := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		w := strings.TrimSpace(line)
		if isValidCmdToken(w) {
			wantSet[w] = true
		}
	}
	var want []string
	for w := range wantSet {
		want = append(want, w)
	}
	sort.Strings(want)
	if !reflect.DeepEqual(shellBuiltins, want) {
		t.Fatalf("static shellBuiltins does not match local bash compgen:\ngot:  %v\nwant: %v", shellBuiltins, want)
	}
}
