package ui

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/sandbox"
	"github.com/josephkim-arch/omalearn/v2/internal/sound"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

func keyCode(code rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: code} }

func seedShellHist(a *App, cmds ...string) {
	a.shellHist = append([]string(nil), cmds...)
	if a.ls != nil {
		a.ls.histIdx = len(a.shellHist)
		a.ls.histDraft = ""
	}
}

func TestHistSearch(t *testing.T) {
	hist := []string{"ls -la", "mkdir notes", "ls notes", "echo hi", "ls notes"}
	cases := []struct {
		name string
		hist []string
		q    string
		from int
		skip string
		want int
	}{
		{"newest first", hist, "ls", 4, "", 4},
		{"skip matches identical", hist, "ls", 3, "ls notes", 0},
		{"bound restricts search", hist, "ls", 1, "", 0},
		{"from clamped past len", hist, "echo", 99, "", 3},
		{"from negative", hist, "ls", -1, "", -1},
		{"empty hist", nil, "ls", 0, "", -1},
		{"empty query", hist, "", 4, "", -1},
		{"no match", hist, "git", 4, "", -1},
		{"case sensitive miss", hist, "LS", 4, "", -1},
		{"case sensitive hit", []string{"Echo hi", "echo hi"}, "Echo", 1, "", 0},
		{"skip leaves none", []string{"ls notes", "echo hi", "ls notes"}, "ls", 1, "ls notes", -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := histSearch(tc.hist, tc.q, tc.from, tc.skip); got != tc.want {
				t.Fatalf("histSearch(%v, %q, %d, %q) = %d, want %d", tc.hist, tc.q, tc.from, tc.skip, got, tc.want)
			}
		})
	}
}

func TestCtrlRRefineCycleFail(t *testing.T) {
	a := newCompleteApp(t, 80, 24)
	openLessonDo(t, a, "basics-02-files")
	seedShellHist(a, "ls -la", "mkdir notes", "ls notes", "echo hi")

	typeText(a, "dra")
	a.sfx.ResetRecorded()
	a.Update(key("ctrl+r"))
	if !a.ls.rs {
		t.Fatal("ctrl+r did not open reverse search")
	}
	if a.ls.rsQuery != "" || a.ls.rsFail || a.ls.input.Value() != "dra" {
		t.Fatalf("initial search state: q=%q fail=%v val=%q", a.ls.rsQuery, a.ls.rsFail, a.ls.input.Value())
	}
	if !slices.Contains(a.sfx.Recorded(), sound.CueTick) {
		t.Fatalf("opening ctrl+r did not play CueTick: %v", a.sfx.Recorded())
	}

	// ctrl+r on empty query is a no-op.
	a.Update(key("ctrl+r"))
	if a.ls.rsFail || a.ls.input.Value() != "dra" || a.ls.rsIdx != len(a.shellHist) {
		t.Fatalf("ctrl+r on empty query changed state: fail=%v val=%q idx=%d", a.ls.rsFail, a.ls.input.Value(), a.ls.rsIdx)
	}

	// Refining "ls" finds newest match ("ls notes", idx 2) without skipping current match.
	typeText(a, "ls")
	if a.ls.rsQuery != "ls" || a.ls.rsIdx != 2 || a.ls.rsFail || a.ls.input.Value() != "ls notes" {
		t.Fatalf("after typing ls: q=%q idx=%d fail=%v val=%q", a.ls.rsQuery, a.ls.rsIdx, a.ls.rsFail, a.ls.input.Value())
	}

	// ctrl+r cycles to older match ("ls -la", idx 0).
	a.Update(key("ctrl+r"))
	if a.ls.rsIdx != 0 || a.ls.rsFail || a.ls.input.Value() != "ls -la" {
		t.Fatalf("after second ctrl+r: idx=%d fail=%v val=%q", a.ls.rsIdx, a.ls.rsFail, a.ls.input.Value())
	}

	// ctrl+r past oldest marks failed and leaves matched line intact.
	a.Update(key("ctrl+r"))
	if !a.ls.rsFail || a.ls.input.Value() != "ls -la" || a.ls.rsIdx != 0 {
		t.Fatalf("after failing ctrl+r: fail=%v val=%q idx=%d", a.ls.rsFail, a.ls.input.Value(), a.ls.rsIdx)
	}

	// Backspace shortens query to "l" and re-searches from newest ("ls notes", idx 2).
	a.Update(keyCode(tea.KeyBackspace))
	if a.ls.rsQuery != "l" || a.ls.rsFail || a.ls.rsIdx != 2 || a.ls.input.Value() != "ls notes" {
		t.Fatalf("after 1st backspace: q=%q fail=%v idx=%d val=%q", a.ls.rsQuery, a.ls.rsFail, a.ls.rsIdx, a.ls.input.Value())
	}

	// Backspace to empty restores draft and clears fail.
	a.Update(keyCode(tea.KeyBackspace))
	if a.ls.rsQuery != "" || a.ls.rsFail || a.ls.rsIdx != len(a.shellHist) || a.ls.input.Value() != "dra" {
		t.Fatalf("after 2nd backspace: q=%q fail=%v idx=%d val=%q", a.ls.rsQuery, a.ls.rsFail, a.ls.rsIdx, a.ls.input.Value())
	}

	// History cap at 200 entries.
	a.shellHist = nil
	for i := 0; i < 225; i++ {
		a.addShellHist(fmt.Sprintf("cmd-%03d", i))
	}
	if len(a.shellHist) != shellHistCap {
		t.Fatalf("shellHist cap: len=%d, want %d", len(a.shellHist), shellHistCap)
	}
	if a.shellHist[0] != "cmd-025" || a.shellHist[len(a.shellHist)-1] != "cmd-224" {
		t.Fatalf("shellHist cap kept [%q .. %q], want [cmd-025 .. cmd-224]", a.shellHist[0], a.shellHist[len(a.shellHist)-1])
	}
}

func TestCtrlRAcceptEdit(t *testing.T) {
	acceptKeys := []struct {
		name string
		msg  tea.KeyPressMsg
	}{
		{"right", key("right")},
		{"tab", key("tab")},
		{"esc", key("esc")},
		{"end", keyCode(tea.KeyEnd)},
		{"ctrl+e", key("ctrl+e")},
		{"ctrl+j", key("ctrl+j")},
	}
	for _, tc := range acceptKeys {
		t.Run(tc.name, func(t *testing.T) {
			a := newCompleteApp(t, 80, 24)
			openLessonDo(t, a, "basics-02-files")
			seedShellHist(a, "ls -la", "mkdir notes", "ls notes", "echo hi")

			a.Update(key("ctrl+r"))
			typeText(a, "ls")
			if a.ls.input.Value() != "ls notes" || a.ls.rsIdx != 2 {
				t.Fatalf("expected match 'ls notes' at idx 2, got %q at %d", a.ls.input.Value(), a.ls.rsIdx)
			}

			entriesBefore := len(a.ls.entries)
			a.Update(tc.msg)
			if a.scr != scrLesson {
				t.Fatalf("%s left lesson screen (scr=%d)", tc.name, a.scr)
			}
			if a.ls.rs {
				t.Fatalf("%s did not close reverse search", tc.name)
			}
			if a.ls.input.Value() != "ls notes" {
				t.Fatalf("%s value = %q, want %q", tc.name, a.ls.input.Value(), "ls notes")
			}
			if got, want := a.ls.input.Position(), len([]rune("ls notes")); got != want {
				t.Fatalf("%s cursor = %d, want %d", tc.name, got, want)
			}
			if a.ls.running || len(a.ls.entries) != entriesBefore {
				t.Fatalf("%s unexpectedly ran a command", tc.name)
			}
			if len(a.ls.comps) != 0 {
				t.Fatalf("%s unexpectedly triggered completions: %v", tc.name, a.ls.comps)
			}

			// Up moves to the entry before the matched entry ("mkdir notes", idx 1).
			a.Update(key("up"))
			if got := a.ls.input.Value(); got != "mkdir notes" {
				t.Fatalf("after %s + Up: val = %q, want %q", tc.name, got, "mkdir notes")
			}
		})
	}
}

func TestCtrlRCancelRestoresDraft(t *testing.T) {
	for _, cancelKey := range []string{"ctrl+g", "ctrl+c"} {
		t.Run(cancelKey, func(t *testing.T) {
			a := newCompleteApp(t, 80, 24)
			openLessonDo(t, a, "basics-02-files")
			seedShellHist(a, "ls -la", "mkdir notes", "ls notes", "echo hi")

			typeText(a, "draft")
			a.ls.input.SetCursor(2) // "dr|aft"
			if a.ls.input.Position() != 2 {
				t.Fatalf("setup cursor = %d, want 2", a.ls.input.Position())
			}

			a.Update(key("ctrl+r"))
			typeText(a, "ls")
			if a.ls.input.Value() != "ls notes" {
				t.Fatalf("expected match 'ls notes', got %q", a.ls.input.Value())
			}

			a.sfx.ResetRecorded()
			_, cmd := a.Update(key(cancelKey))
			if cmd != nil {
				if _, isQuit := cmd().(tea.QuitMsg); isQuit {
					t.Fatalf("%s quit the app instead of cancelling reverse search", cancelKey)
				}
			}
			if a.scr != scrLesson {
				t.Fatalf("%s left lesson screen (scr=%d)", cancelKey, a.scr)
			}
			if a.ls.rs {
				t.Fatalf("%s did not close reverse search", cancelKey)
			}
			if got := a.ls.input.Value(); got != "draft" {
				t.Fatalf("%s restored value = %q, want %q", cancelKey, got, "draft")
			}
			if got := a.ls.input.Position(); got != 2 {
				t.Fatalf("%s restored cursor = %d, want 2", cancelKey, got)
			}
			if !slices.Contains(a.sfx.Recorded(), sound.CueTick) {
				t.Fatalf("%s did not play CueTick: %v", cancelKey, a.sfx.Recorded())
			}

			// After cancel, a subsequent ctrl+c quits normally.
			if cancelKey == "ctrl+c" {
				_, quitCmd := a.Update(key("ctrl+c"))
				if quitCmd == nil {
					t.Fatal("second ctrl+c after cancel returned nil cmd, want tea.Quit")
				}
				if _, isQuit := quitCmd().(tea.QuitMsg); !isQuit {
					t.Fatalf("second ctrl+c after cancel did not quit")
				}
			}
		})
	}
}

func TestCtrlREnterRuns(t *testing.T) {
	a := newCompleteApp(t, 80, 24)
	openLessonDo(t, a, "basics-02-files")
	seedShellHist(a, "ls -la", "mkdir notes", "echo hi")

	// Matching newest entry ("echo hi") and pressing Enter runs it without duplicating history.
	a.Update(key("ctrl+r"))
	typeText(a, "echo")
	if a.ls.input.Value() != "echo hi" {
		t.Fatalf("expected 'echo hi', got %q", a.ls.input.Value())
	}
	a.Update(key("enter"))
	if a.ls.rs {
		t.Fatal("enter did not close reverse search")
	}
	if !a.ls.running {
		t.Fatal("enter did not start running the matched command")
	}
	if n := len(a.ls.entries); n == 0 || a.ls.entries[n-1].cmd != "echo hi" {
		t.Fatalf("last entry = %+v, want cmd 'echo hi'", a.ls.entries)
	}
	if len(a.shellHist) != 3 {
		t.Fatalf("consecutive duplicate appended to shellHist: %v", a.shellHist)
	}

	// Finish run, then verify an egg entry in history still takes the egg path.
	a.Update(runDoneMsg{v: a.ls, res: sandbox.Result{Command: "echo hi", Output: "hi\n"}})
	a.addShellHist("sl")
	a.ls.histIdx = len(a.shellHist)
	a.Update(key("ctrl+r"))
	typeText(a, "sl")
	if a.ls.input.Value() != "sl" {
		t.Fatalf("expected egg match 'sl', got %q", a.ls.input.Value())
	}
	a.Update(key("enter"))
	if a.ls.rs {
		t.Fatal("enter on egg match left rs open")
	}
	if a.ls.egg == nil {
		t.Fatal("enter on matched 'sl' did not trigger the sl easter egg")
	}
}

func TestCtrlRPasteGoesToQuery(t *testing.T) {
	a := newCompleteApp(t, 80, 24)
	openLessonDo(t, a, "basics-02-files")
	seedShellHist(a, "ls -la", "mkdir notes", "echo hi")

	typeText(a, "dra")
	a.Update(key("ctrl+r"))
	// Multiline paste takes only the first line into rsQuery.
	a.Update(tea.PasteMsg{Content: "mkdir\necho hi"})
	if a.ls.rsQuery != "mkdir" {
		t.Fatalf("rsQuery = %q, want %q", a.ls.rsQuery, "mkdir")
	}
	if a.ls.rsFail || a.ls.input.Value() != "mkdir notes" {
		t.Fatalf("paste match failed: fail=%v val=%q", a.ls.rsFail, a.ls.input.Value())
	}

	// Non-matching paste updates rsQuery and sets rsFail without appending into input.
	a.Update(tea.PasteMsg{Content: "zzz\nignored"})
	if a.ls.rsQuery != "mkdirzzz" || !a.ls.rsFail {
		t.Fatalf("after non-matching paste: q=%q fail=%v", a.ls.rsQuery, a.ls.rsFail)
	}
	if a.ls.input.Value() != "mkdir notes" {
		t.Fatalf("paste leaked into input: %q", a.ls.input.Value())
	}
}

func TestCtrlRLayoutStable(t *testing.T) {
	sizes := [][2]int{{60, 18}, {80, 24}, {120, 36}}
	themeList := []string{"dark", "light"}

	for _, tn := range themeList {
		if path, ok := themes[tn]; ok {
			if _, err := os.Stat(path); err == nil {
				t.Setenv("OMALEARN_THEME", path)
			}
		}
		for _, sz := range sizes {
			w, h := sz[0], sz[1]
			t.Run(fmt.Sprintf("%s/%dx%d", tn, w, h), func(t *testing.T) {
				a := newCompleteApp(t, w, h)
				openLessonDo(t, a, "basics-02-files")
				seedShellHist(a, "ls -la", "mkdir notes", "ls notes", "echo hi")
				settle(t, a)

				// Fresh empty-shell hint includes ctrl+r.
				baseFrame := a.View().Content
				checkFrame(t, "base", baseFrame, w, h, true)
				if !strings.Contains(xansi.Strip(baseFrame), "ctrl+r") {
					t.Errorf("%dx%d fresh shell hint missing ctrl+r", w, h)
				}
				baseRect := a.ls.cardRect
				baseShellVis := a.ls.shellVis

				checkRS := func(label string, wantSub string) {
					t.Helper()
					frame := a.View().Content
					checkFrame(t, label, frame, w, h, true)
					if bad := lowContrast(frame, theme.Load()); len(bad) > 0 {
						t.Errorf("%s low contrast: %v", label, bad[0])
					}
					if a.ls.cardRect != baseRect {
						t.Errorf("%s moved cardRect: %v -> %v", label, baseRect, a.ls.cardRect)
					}
					if a.ls.shellVis != baseShellVis {
						t.Errorf("%s changed shellVis: %d -> %d", label, baseShellVis, a.ls.shellVis)
					}
					fl := strings.Split(xansi.Strip(frame), "\n")
					foot := fl[a.fx.foot[1]]
					if !strings.Contains(foot, "ctrl+g") {
						t.Errorf("%s footer missing ctrl+g: %q", label, foot)
					}
					if strings.Contains(foot, "tab") {
						t.Errorf("%s footer unexpectedly contains tab: %q", label, foot)
					}
					if wantSub != "" && !strings.Contains(xansi.Strip(frame), wantSub) {
						t.Errorf("%s frame missing %q", label, wantSub)
					}
				}

				promptTag := "(reverse-i-search)"
				failedTag := "(failed reverse-i-search)"

				// 1. Empty query
				a.Update(key("ctrl+r"))
				checkRS("empty", promptTag)

				// 2. Match
				typeText(a, "ls")
				checkRS("match", "ls notes")

				// 3. Failed
				typeText(a, "zzz")
				checkRS("failed", failedTag)
				a.Update(key("ctrl+g"))

				// 4. Comps shown before ctrl+r
				a.Update(key("tab"))
				if len(a.ls.comps) == 0 {
					t.Fatalf("setup Tab did not populate comps")
				}
				a.View()
				a.Update(key("ctrl+r"))
				if len(a.ls.comps) != 0 {
					t.Errorf("ctrl+r did not clear comps: %v", a.ls.comps)
				}
				checkRS("comps-before", promptTag)
				a.Update(key("ctrl+g"))

				// Guide › Keys includes ctrl+r.
				a.Update(key("alt+g"))
				a.Update(key("4"))
				// Scroll to bottom of Guide › Keys to ensure ctrl+r is present even at 60x18.
				a.Update(key("pgdown"))
				guideFrame := xansi.Strip(a.View().Content)
				if !strings.Contains(guideFrame, "ctrl+r") {
					t.Errorf("Guide › Keys missing ctrl+r at %dx%d", w, h)
				}
			})
		}
	}
}

func TestCtrlRNoTick(t *testing.T) {
	a := newCompleteApp(t, 80, 24)
	openLessonDo(t, a, "basics-02-files")
	seedShellHist(a, "ls -la", "mkdir notes", "ls notes")
	settle(t, a)

	assertIdle := func(stage string) {
		t.Helper()
		if a.busy() || a.kick() != nil {
			t.Fatalf("app ticks while %s (busy=%v, ticking=%v)", stage, a.busy(), a.fx.ticking)
		}
	}

	assertIdle("before ctrl+r")
	a.Update(key("ctrl+r"))
	assertIdle("search open")
	typeText(a, "ls")
	assertIdle("search matched")
	a.Update(key("ctrl+r"))
	assertIdle("search cycled")
	a.Update(key("ctrl+r"))
	assertIdle("search failed")
	a.Update(key("ctrl+g"))
	assertIdle("search cancelled")
}

func TestCtrlRResets(t *testing.T) {
	a := newCompleteApp(t, 80, 24)
	l := curriculum(t).Lesson("basics-02-files")
	doIdx := -1
	for i := range l.Steps {
		if l.Steps[i].Kind == "do" {
			doIdx = i
			break
		}
	}
	if doIdx < 0 || doIdx+1 >= len(l.Steps) {
		t.Fatalf("basics-02-files lacks a do step with a following step")
	}
	a.openLesson(l)
	a.ls.enter(a, doIdx)
	a.Update(prepDoneMsg{step: doIdx})
	seedShellHist(a, "ls -la", "mkdir notes")

	// 1. alt+g resets search and opens Guide keeping current line.
	a.Update(key("ctrl+r"))
	typeText(a, "mkdir")
	a.Update(key("alt+g"))
	if a.ls.rs {
		t.Fatal("alt+g did not reset rs")
	}
	if a.ls.guide == 0 {
		t.Fatal("alt+g while rs did not open Guide")
	}
	if a.ls.input.Value() != "mkdir notes" {
		t.Fatalf("alt+g did not keep matched line, got %q", a.ls.input.Value())
	}
	a.Update(key("esc")) // close Guide

	// 2. alt+n resets search and moves to next step.
	a.Update(key("ctrl+r"))
	typeText(a, "ls")
	a.Update(key("alt+n"))
	if a.ls.rs {
		t.Fatal("alt+n did not reset rs")
	}
	if a.ls.step != doIdx+1 {
		t.Fatalf("alt+n did not advance step: got %d, want %d", a.ls.step, doIdx+1)
	}

	// 3. leave resets search.
	a.ls.enter(a, doIdx)
	a.Update(prepDoneMsg{step: doIdx})
	a.Update(key("ctrl+r"))
	typeText(a, "ls")
	a.ls.leave(a)
	if a.ls.rs {
		t.Fatal("leave() did not reset rs")
	}

	// 4. Solved step button flips from Continue to Run when a match is shown, and back on cancel.
	a.openLesson(l)
	a.ls.enter(a, doIdx)
	a.Update(prepDoneMsg{step: doIdx})
	a.ls.solve(a)
	settle(t, a)
	if got := xansi.Strip(a.ls.button(a)); !strings.Contains(got, "Continue") {
		t.Fatalf("solved empty button = %q, want Continue", got)
	}
	a.Update(key("ctrl+r"))
	if got := xansi.Strip(a.ls.button(a)); !strings.Contains(got, "Cancel") {
		t.Fatalf("solved empty rs button = %q, want Cancel", got)
	}
	typeText(a, "ls")
	if got := xansi.Strip(a.ls.button(a)); !strings.Contains(got, "Run") {
		t.Fatalf("solved matched button = %q, want Run", got)
	}
	a.Update(key("ctrl+g"))
	if got := xansi.Strip(a.ls.button(a)); !strings.Contains(got, "Continue") {
		t.Fatalf("after cancel button = %q, want Continue", got)
	}

	// 5. ctrl+r does not open on non-do steps or while busy.
	a.openLesson(l)
	a.ls.enter(a, doIdx)
	if !a.ls.busy {
		t.Fatal("expected busy=true before prepDoneMsg")
	}
	a.Update(key("ctrl+r"))
	if a.ls.rs {
		t.Fatal("ctrl+r opened reverse search while busy")
	}

	ql, qi := findStep(t, "quiz")
	a.openLesson(ql)
	a.ls.enter(a, qi)
	a.Update(prepDoneMsg{step: qi})
	a.Update(key("ctrl+r"))
	if a.ls.rs {
		t.Fatal("ctrl+r opened reverse search on a quiz step")
	}

	// 6. Any other key (e.g. left) closes search keeping the match and acts normally.
	openLessonDo(t, a, "basics-02-files")
	seedShellHist(a, "ls -la", "mkdir notes")
	a.Update(key("ctrl+r"))
	typeText(a, "mkdir")
	a.Update(key("left"))
	if a.ls.rs {
		t.Fatal("left did not close reverse search")
	}
	if a.ls.input.Value() != "mkdir notes" {
		t.Fatalf("left lost matched line: %q", a.ls.input.Value())
	}
	if got, want := a.ls.input.Position(), len([]rune("mkdir notes"))-1; got != want {
		t.Fatalf("left cursor = %d, want %d", got, want)
	}
}

func TestUpKeepsDraft(t *testing.T) {
	a := newCompleteApp(t, 80, 24)
	openLessonDo(t, a, "basics-02-files")
	seedShellHist(a, "ls -la", "mkdir notes")

	// Type draft, Up into history, Down past newest restores draft.
	typeText(a, "cp foo")
	a.Update(key("up"))
	if got := a.ls.input.Value(); got != "mkdir notes" {
		t.Fatalf("1st Up = %q, want %q", got, "mkdir notes")
	}
	a.Update(key("up"))
	if got := a.ls.input.Value(); got != "ls -la" {
		t.Fatalf("2nd Up = %q, want %q", got, "ls -la")
	}
	a.Update(key("down"))
	if got := a.ls.input.Value(); got != "mkdir notes" {
		t.Fatalf("1st Down = %q, want %q", got, "mkdir notes")
	}
	a.Update(key("down"))
	if got := a.ls.input.Value(); got != "cp foo" {
		t.Fatalf("2nd Down = %q, want restored draft %q", got, "cp foo")
	}

	// Pressing Down while already at the live prompt must not wipe typed input.
	typeText(a, " bar")
	a.Update(key("down"))
	if got := a.ls.input.Value(); got != "cp foo bar" {
		t.Fatalf("Down at live prompt mutated input to %q, want %q", got, "cp foo bar")
	}

	// Session history carries across lessons so a fresh lesson has entries to find.
	openLessonDo(t, a, "basics-01-navigate")
	a.Update(key("up"))
	if got := a.ls.input.Value(); got != "mkdir notes" {
		t.Fatalf("cross-lesson Up = %q, want %q", got, "mkdir notes")
	}
}

func TestTypingClearsComps(t *testing.T) {
	a := newCompleteApp(t, 80, 24)
	openLessonDo(t, a, "basics-02-files")
	seedShellHist(a, "ls -la")

	fillComps := func(t *testing.T) {
		t.Helper()
		a.ls.input.SetValue("")
		a.Update(key("tab"))
		if len(a.ls.comps) == 0 {
			t.Fatal("Tab did not populate comps")
		}
	}

	cases := []struct {
		name string
		act  func()
	}{
		{"typing rune", func() { a.Update(key("x")) }},
		{"backspace", func() { a.Update(keyCode(tea.KeyBackspace)) }},
		{"paste", func() { a.Update(tea.PasteMsg{Content: "ls"}) }},
		{"up", func() { a.Update(key("up")) }},
		{"down", func() { a.Update(key("down")) }},
		{"ctrl+w", func() { a.Update(key("ctrl+w")) }},
		{"ctrl+u", func() { a.Update(key("ctrl+u")) }},
		{"ctrl+r", func() { a.Update(key("ctrl+r")); a.Update(key("ctrl+g")) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fillComps(t)
			tc.act()
			if len(a.ls.comps) != 0 {
				t.Fatalf("%s left stale comps: %v", tc.name, a.ls.comps)
			}
		})
	}
}

func TestCompsDisplayPreservesMoreAndSpaces(t *testing.T) {
	a := newCompleteApp(t, 80, 24)
	openLessonDo(t, a, "basics-02-files")
	settle(t, a)

	a.ls.comps = []string{"my file.txt", "notes/", "+12 more"}
	frame := xansi.Strip(a.View().Content)
	checkFrame(t, "comps-spaces-more", a.View().Content, 80, 24, true)
	for _, want := range []string{"my file.txt", "notes/", "+12 more"} {
		if !strings.Contains(frame, want) {
			t.Errorf("frame missing intact completion %q:\n%s", want, frame)
		}
	}

	// Narrow width truncates cleanly without breaking frame width.
	a.Update(tea.WindowSizeMsg{Width: 60, Height: 18})
	a.ls.comps = []string{"very long spaced file name one.txt", "another long spaced file name.txt", "+24 more"}
	checkFrame(t, "comps-narrow", a.View().Content, 60, 18, true)
}

func TestLessonQuizWhyShownAndFollowsShuffle(t *testing.T) {
	// 1. Synthetic quiz with unique sentinel whys across 50 seeds.
	synth := &lesson.Lesson{
		ID:      "synth-why",
		Title:   "Synthetic Why",
		Level:   "Beginner",
		Summary: "Test quiz why shuffle.",
		Track:   &lesson.Track{ID: "synth", Title: "Synth", Icon: "󰆍"},
		Steps: []lesson.Step{
			{
				Kind:    "quiz",
				Prompt:  "Which option is right?",
				Choices: []string{"right option", "wrong alpha", "wrong beta", "wrong gamma"},
				Correct: 0,
				Why:     []string{"", "SENTINEL_ALPHA_WHY", "SENTINEL_BETA_WHY", "SENTINEL_GAMMA_WHY"},
				Explain: "SENTINEL_EXPLAIN_TEXT",
			},
			{
				Kind:    "quiz",
				Prompt:  "Quiz without why?",
				Choices: []string{"yes", "no"},
				Correct: 0,
				Explain: "Done.",
			},
		},
	}

	a := newCompleteApp(t, 80, 24)
	a.openLesson(synth)
	for seed := uint64(1); seed <= 50; seed++ {
		a.ls.quizSeed = seed
		a.ls.enter(a, 0)
		for row, orig := range a.ls.order {
			if orig == synth.Steps[0].Correct {
				continue
			}
			a.Update(key(strconv.Itoa(row + 1)))
			frame := xansi.Strip(a.View().Content)
			checkFrame(t, fmt.Sprintf("seed-%d-row-%d", seed, row), a.View().Content, 80, 24, true)
			want := synth.Steps[0].Why[orig]
			if !strings.Contains(frame, want) {
				t.Fatalf("seed %d display row %d (orig %d): frame missing %q:\n%s", seed, row, orig, want, frame)
			}
			if strings.Contains(frame, "Not that one") {
				t.Fatalf("seed %d display row %d: showed generic fallback instead of why", seed, row)
			}
			for oi, other := range synth.Steps[0].Why {
				if oi != orig && other != "" && strings.Contains(frame, other) {
					t.Fatalf("seed %d display row %d (orig %d): leaked wrong why %q", seed, row, orig, other)
				}
			}
		}
		// Solving replaces why with Explain.
		for row, orig := range a.ls.order {
			if orig == synth.Steps[0].Correct {
				a.Update(key(strconv.Itoa(row + 1)))
				break
			}
		}
		frame := xansi.Strip(a.View().Content)
		if !strings.Contains(frame, "SENTINEL_EXPLAIN_TEXT") {
			t.Fatalf("seed %d: solved frame missing explain", seed)
		}
	}

	// Quiz without Why still shows the generic fallback.
	a.ls.enter(a, 1)
	for row, orig := range a.ls.order {
		if orig != synth.Steps[1].Correct {
			a.Update(key(strconv.Itoa(row + 1)))
			break
		}
	}
	if frame := xansi.Strip(a.View().Content); !strings.Contains(frame, "Not that one. Pick again.") {
		t.Fatalf("quiz without why missing fallback:\n%s", frame)
	}

	// 2. Real curriculum quiz (basics-03-help step 4 / index 3, the Ctrl+R quiz) at 60x18 and 80x24.
	realLesson := curriculum(t).Lesson("basics-03-help")
	if realLesson == nil {
		t.Fatal("basics-03-help not found")
	}
	qStep := -1
	for i := range realLesson.Steps {
		if realLesson.Steps[i].Kind == "quiz" && len(realLesson.Steps[i].Why) > 0 {
			qStep = i
		}
	}
	if qStep < 0 {
		t.Fatal("no quiz with why in basics-03-help")
	}
	st := &realLesson.Steps[qStep]
	for _, sz := range [][2]int{{60, 18}, {80, 24}} {
		a := newCompleteApp(t, sz[0], sz[1])
		a.openLesson(realLesson)
		a.ls.enter(a, qStep)
		a.Update(prepDoneMsg{step: qStep})
		for row, orig := range a.ls.order {
			if orig == st.Correct {
				continue
			}
			a.Update(key(strconv.Itoa(row + 1)))
			frame := a.View().Content
			checkFrame(t, fmt.Sprintf("real-%dx%d-row-%d", sz[0], sz[1], row), frame, sz[0], sz[1], true)
			// Flatten whitespace because the why may wrap across 2 rows at 60 cols.
			flat := strings.Join(strings.Fields(xansi.Strip(frame)), " ")
			// Strip leading rule "▌ " / chip if wrapped between words by checking first & last words or full words.
			wantWords := strings.Fields(st.Why[orig])
			for _, w := range wantWords {
				if !strings.Contains(flat, w) {
					t.Fatalf("%dx%d real quiz row %d (orig %d): missing word %q from why %q:\n%s",
						sz[0], sz[1], row, orig, w, st.Why[orig], xansi.Strip(frame))
				}
			}
		}
	}
}

// Round 5 (§2.1): Ctrl+R visual & readline upgrades — recall last query,
// enter-with-no-match cancels cleanly (never runs draft or advances solved step),
// windowed long match with Reverse(true) active span, empty history right-aligned
// "no history yet", progressive prefix shortening, exact footer, and fresh tip.
func TestCtrlRReadlineAndVisualCraft(t *testing.T) {
	// 1. Recall last non-empty query on empty ctrl+r, and enter with no match cancels cleanly.
	a := newCompleteApp(t, 80, 24)
	openLessonDo(t, a, "basics-01-navigate")
	seedShellHist(a, "ls", "ls projects", "ls projects/site")

	typeText(a, "dra")
	a.Update(key("ctrl+r"))
	if got := xansi.Strip(a.ls.button(a)); !strings.Contains(got, "Cancel") {
		t.Fatalf("rs with no match button = %q, want Cancel", got)
	}
	// Enter with no match cancels cleanly and restores draft without running.
	entriesBefore := len(a.ls.entries)
	a.Update(key("enter"))
	if a.ls.rs || a.ls.running || len(a.ls.entries) != entriesBefore || a.ls.input.Value() != "dra" {
		t.Fatalf("enter with no match: rs=%v running=%v entries=%d val=%q", a.ls.rs, a.ls.running, len(a.ls.entries), a.ls.input.Value())
	}

	// Query that never matched ("zq"): button says Cancel, enter restores draft and does NOT run.
	a.Update(key("ctrl+r"))
	typeText(a, "zq")
	if !a.ls.rsFail || a.ls.rsHasMatch(a) {
		t.Fatalf("zq state: fail=%v hasMatch=%v", a.ls.rsFail, a.ls.rsHasMatch(a))
	}
	if got := xansi.Strip(a.ls.button(a)); !strings.Contains(got, "Cancel") {
		t.Fatalf("rs failed-never-matched button = %q, want Cancel", got)
	}
	a.Update(key("enter"))
	if a.ls.rs || a.ls.running || a.ls.input.Value() != "dra" {
		t.Fatalf("enter on never-matched zq did not cancel cleanly: rs=%v run=%v val=%q", a.ls.rs, a.ls.running, a.ls.input.Value())
	}

	// Solved step + ctrl+r with no match + enter must NOT advance to next step.
	a.ls.input.SetValue("")
	a.ls.solve(a)
	stepBefore := a.ls.step
	a.Update(key("ctrl+r"))
	a.Update(key("enter"))
	if a.ls.rs || a.ls.step != stepBefore {
		t.Fatalf("enter on solved empty rs advanced step: rs=%v step=%d (want %d)", a.ls.rs, a.ls.step, stepBefore)
	}

	// Recall last non-empty query: search "site", cancel, then ctrl+r ctrl+r reuses "site".
	a.Update(key("ctrl+r"))
	typeText(a, "site")
	if a.ls.rsMatched != "ls projects/site" {
		t.Fatalf("site match = %q, want 'ls projects/site'", a.ls.rsMatched)
	}
	a.Update(key("ctrl+g"))
	a.Update(key("ctrl+r"))
	a.Update(key("ctrl+r"))
	if a.ls.rsQuery != "site" || a.ls.rsMatched != "ls projects/site" || a.ls.rsFail {
		t.Fatalf("ctrl+r recall failed: q=%q matched=%q fail=%v", a.ls.rsQuery, a.ls.rsMatched, a.ls.rsFail)
	}
	a.Update(key("ctrl+g"))

	// 2. Empty history shows right-aligned "no history yet".
	b := newCompleteApp(t, 80, 24)
	openLessonDo(t, b, "basics-01-navigate")
	b.shellHist = nil
	b.Update(key("ctrl+r"))
	emptyRow := xansi.Strip(b.ls.inputRow(b, 72))
	if !strings.HasPrefix(emptyRow, "(reverse-i-search)`': ") || !strings.HasSuffix(emptyRow, "no history yet") || xansi.StringWidth(emptyRow) != 72 {
		t.Fatalf("empty history row (w=72) = %q (len=%d)", emptyRow, xansi.StringWidth(emptyRow))
	}
	checkFrame(t, "rs-empty-hist-80", b.View().Content, 80, 24, true)
	if bad := lowContrast(b.View().Content, theme.Load()); len(bad) > 0 {
		t.Errorf("rs-empty-hist low contrast: %v", bad[0])
	}

	// 3. Exact footer and shell key row at 80×24 and 60×18.
	wantFoot := "ctrl+r older · enter run · esc edit · ctrl+g cancel"
	for _, sz := range [][2]int{{80, 24}, {60, 18}} {
		c := newCompleteApp(t, sz[0], sz[1])
		openLessonDo(t, c, "basics-01-navigate")
		fresh := strings.Split(xansi.Strip(c.View().Content), "\n")
		if got := strings.TrimSpace(fresh[c.fx.foot[1]-1]); got != shellKeysRow {
			t.Errorf("%dx%d row above the footer = %q, want %q", sz[0], sz[1], got, shellKeysRow)
		}
		seedShellHist(c, "ls", "ls projects", "ls projects/site")
		c.Update(key("ctrl+r"))
		typeText(c, "site")
		frame := c.View().Content
		checkFrame(t, fmt.Sprintf("rs-foot-%dx%d", sz[0], sz[1]), frame, sz[0], sz[1], true)
		fl := strings.Split(xansi.Strip(frame), "\n")
		if got := strings.TrimSpace(fl[c.fx.foot[1]]); got != wantFoot {
			t.Errorf("%dx%d rs footer = %q, want %q", sz[0], sz[1], got, wantFoot)
		}
		// Exact match line + Reverse(true) span on "site".
		styled := c.ls.inputRow(c, cardW(sz[0])-4)
		if plainRow := xansi.Strip(styled); plainRow != "(reverse-i-search)`site': ls projects/site" {
			t.Errorf("%dx%d rs row = %q", sz[0], sz[1], plainRow)
		}
		cells := styledCells(styled, 0, cardW(sz[0])-4)
		revRun := ""
		for _, cl := range cells {
			if cl.rev {
				revRun += string(cl.r)
			}
		}
		if revRun != "site" {
			t.Errorf("%dx%d reversed span = %q, want %q", sz[0], sz[1], revRun, "site")
		}
	}

	// 4. Long match windowing at 60×18 (iw=54) keeps <= 8 cells before hit with "…" on both cut ends,
	//    and progressive prefix shortening handles long queries cleanly on dark & light themes.
	longCmd := "cat ~/projects/site/css/main.css | grep -n color"
	for _, tn := range []string{"dark", "light"} {
		if path, ok := themes[tn]; ok {
			if _, err := os.Stat(path); err == nil {
				t.Setenv("OMALEARN_THEME", path)
			}
		}
		d := newCompleteApp(t, 60, 18)
		openLessonDo(t, d, "basics-01-navigate")
		seedShellHist(d, longCmd)
		d.Update(key("ctrl+r"))
		typeText(d, "main")
		styled := d.ls.inputRow(d, 54)
		plainRow := xansi.Strip(styled)
		wantRow := "(reverse-i-search)`main': …ite/css/main.css | grep -n…"
		if plainRow != wantRow {
			t.Errorf("%s 60×18 windowed row = %q, want %q", tn, plainRow, wantRow)
		}
		if xansi.StringWidth(styled) > 54 {
			t.Errorf("%s windowed row width %d > 54", tn, xansi.StringWidth(styled))
		}
		checkFrame(t, tn+"-rs-windowed", d.View().Content, 60, 18, true)
		if bad := lowContrast(d.View().Content, theme.Load()); len(bad) > 0 {
			t.Errorf("%s windowed rs low contrast: %v", tn, bad[0])
		}
		// Failed prefix uses s.warn and shortens to (failed) for long queries.
		typeText(d, "xxxxxxxxxxxxxxxxxxxx")
		failStyled := d.ls.inputRow(d, 54)
		failPlain := xansi.Strip(failStyled)
		if !strings.HasPrefix(failPlain, "(failed)`") {
			t.Errorf("%s long failed query did not shorten prefix to (failed): %q", tn, failPlain)
		}
		if xansi.StringWidth(failStyled) > 54 {
			t.Errorf("%s long failed row width %d > 54", tn, xansi.StringWidth(failStyled))
		}
		checkFrame(t, tn+"-rs-long-fail", d.View().Content, 60, 18, true)
		if bad := lowContrast(d.View().Content, theme.Load()); len(bad) > 0 {
			t.Errorf("%s long failed rs low contrast: %v", tn, bad[0])
		}
	}
}

// Round 5 (§2.3): Wrong quiz why renders red ✗ + readable s.text body, appends
// " Pick again." only when it fits without adding a row, preserves strip
// high-water mark v.fbHW so the card never jumps upward, and styles only the
// latest wrong choice's ✗ in bold s.bad (older wrong choices in s.faint).
func TestQuizWhyHighWaterAndLatestCross(t *testing.T) {
	synth := &lesson.Lesson{
		ID:      "synth-why-hw",
		Title:   "Quiz Craft",
		Level:   "beginner",
		Summary: "Quiz why craft test.",
		Track:   &lesson.Track{ID: "synth", Title: "Synth", Icon: "󰆍"},
		Steps: []lesson.Step{
			{
				Kind:    "quiz",
				Prompt:  "Where does `cd ../../notes` take you?",
				Choices: []string{"/home/learner/notes", "/notes", "/home/notes", "/home/learner/projects/notes"},
				Correct: 0,
				Why: []string{
					"",
					"/notes is absolute from root; ../../notes climbs two levels from site.", // wraps to 2 rows at 60×18 & 80×24
					"Three ..s too far.", // short 1-row why: fits " Pick again."
					"Only one .. up.",
				},
				Explain: "Two .. steps climb to /home/learner.",
			},
		},
	}

	for _, tn := range []string{"dark", "light"} {
		if path, ok := themes[tn]; ok {
			if _, err := os.Stat(path); err == nil {
				t.Setenv("OMALEARN_THEME", path)
			}
		}
		for _, sz := range [][2]int{{60, 18}, {80, 24}} {
			w, h := sz[0], sz[1]
			t.Run(fmt.Sprintf("%s/%dx%d", tn, w, h), func(t *testing.T) {
				a := newCompleteApp(t, w, h)
				a.openLesson(synth)
				settle(t, a)

				findDisp := func(orig int) int {
					for r, oi := range a.ls.order {
						if oi == orig {
							return r
						}
					}
					t.Fatalf("orig %d not in order %v", orig, a.ls.order)
					return -1
				}
				longDisp := findDisp(1)
				shortDisp := findDisp(2)
				rightDisp := findDisp(0)

				// 1. Pick long 2-row distractor first.
				a.Update(key(strconv.Itoa(longDisp + 1)))
				f1 := a.View().Content
				checkFrame(t, "pick-long", f1, w, h, true)
				if bad := lowContrast(f1, a.sty.pal); len(bad) > 0 {
					t.Errorf("pick-long low contrast: %v", bad[0])
				}
				rect1 := a.ls.cardRect
				if a.ls.fbHW < 2 {
					t.Fatalf("expected 2-row why to set fbHW >= 2, got %d", a.ls.fbHW)
				}
				// Verify body prose is s.text (foreground), NOT red s.bad, while ✗ is red s.bad.
				redHex := hexColor(a.sty.red)
				fgHex := hexColor(a.sty.fg)
				faintHex := hexColor(a.sty.subtle)
				for _, line := range strings.Split(f1, "\n") {
					if strings.Contains(xansi.Strip(line), "/notes is absolute") {
						cells := styledCells(line, 0, w)
						sawRedCross, sawFgBody := false, false
						for i, cl := range cells {
							if cl.r == '✗' && cl.fg == redHex && cl.bold {
								sawRedCross = true
							}
							if cl.r == 'a' && i > 0 && cells[i-1].r == ' ' && cl.fg == fgHex {
								sawFgBody = true
							}
						}
						if !sawRedCross || !sawFgBody {
							t.Errorf("why strip styling wrong (redCross=%v fgBody=%v) in %q", sawRedCross, sawFgBody, xansi.Strip(line))
						}
					}
				}

				// 2. Pick short 1-row distractor next: card bottom must NOT jump up,
				//    " Pick again." is appended, latest ✗ is bold red, older ✗ is faint.
				a.Update(key(strconv.Itoa(shortDisp + 1)))
				f2 := a.View().Content
				checkFrame(t, "pick-short", f2, w, h, true)
				if bad := lowContrast(f2, a.sty.pal); len(bad) > 0 {
					t.Errorf("pick-short low contrast: %v", bad[0])
				}
				rect2 := a.ls.cardRect
				if rect2[1]+rect2[3] < rect1[1]+rect1[3] {
					t.Errorf("card bottom jumped up on shorter why: %v -> %v", rect1, rect2)
				}
				if !strings.Contains(xansi.Strip(f2), "Three ..s too far. Pick again.") {
					t.Errorf("short why missing ' Pick again.':\n%s", xansi.Strip(f2))
				}

				// Inspect crossed choice rows: shortDisp's choice ("/home/notes") has bold red ✗;
				// longDisp's choice ("/notes") has faint ✗.
				sawLatestBoldRed, sawOlderFaint := false, false
				for _, line := range strings.Split(f2, "\n") {
					pl := xansi.Strip(line)
					if strings.Contains(pl, "✗  /home/notes") {
						for _, cl := range styledCells(line, 0, w) {
							if cl.r == '✗' && cl.fg == redHex && cl.bold {
								sawLatestBoldRed = true
							}
						}
					}
					if strings.Contains(pl, "✗  /notes") {
						for _, cl := range styledCells(line, 0, w) {
							if cl.r == '✗' && cl.fg == faintHex && !cl.bold {
								sawOlderFaint = true
							}
						}
					}
				}
				if !sawLatestBoldRed || !sawOlderFaint {
					t.Errorf("choice cross styling wrong: latestBoldRed=%v olderFaint=%v\n%s",
						sawLatestBoldRed, sawOlderFaint, xansi.Strip(f2))
				}

				// 3. Solving resets fbHW and quizLastWrong.
				a.Update(key(strconv.Itoa(rightDisp + 1)))
				if a.ls.fbHW != 0 || a.ls.quizLastWrong != -1 {
					t.Errorf("solve did not reset fbHW (%d) / quizLastWrong (%d)", a.ls.fbHW, a.ls.quizLastWrong)
				}
			})
		}
	}
}
