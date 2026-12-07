package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/sound"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

func newCompleteApp(t *testing.T, w, h int) *App {
	t.Helper()
	a := newAudioApp(t, "off")
	a.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return a
}

func openLessonDo(t *testing.T, a *App, lessonID string) {
	t.Helper()
	l := curriculum(t).Lesson(lessonID)
	if l == nil {
		t.Fatalf("lesson %q not found", lessonID)
	}
	step := -1
	for i := range l.Steps {
		if l.Steps[i].Kind == "do" {
			step = i
			break
		}
	}
	if step < 0 {
		t.Fatalf("lesson %q has no do step", lessonID)
	}
	a.openLesson(l)
	a.ls.enter(a, step)
	a.Update(prepDoneMsg{step: step})
	if a.ls.busy {
		t.Fatalf("still busy after prepDoneMsg on %s step %d", lessonID, step)
	}
}

func TestTabCompletesCommand(t *testing.T) {
	a := newCompleteApp(t, 80, 24)
	openLessonDo(t, a, "basics-02-files")

	// Unique command prefix completes with a trailing space and plays CueTick.
	a.sfx.ResetRecorded()
	typeText(a, "mkdi")
	a.Update(key("tab"))
	if got := a.ls.input.Value(); got != "mkdir " {
		t.Fatalf("mkdi + Tab = %q, want %q", got, "mkdir ")
	}
	if len(a.ls.comps) != 0 {
		t.Fatalf("single completion should clear comps, got %v", a.ls.comps)
	}
	if !slices.Contains(a.sfx.Recorded(), sound.CueTick) {
		t.Fatalf("expected CueTick on single command completion, got %v", a.sfx.Recorded())
	}

	// Command position after a pipe also completes with a trailing space.
	a.ls.input.SetValue("ls | mkdi")
	a.ls.input.CursorEnd()
	a.sfx.ResetRecorded()
	a.Update(key("tab"))
	if got := a.ls.input.Value(); got != "ls | mkdir " {
		t.Fatalf("ls | mkdi + Tab = %q, want %q", got, "ls | mkdir ")
	}
	if !slices.Contains(a.sfx.Recorded(), sound.CueTick) {
		t.Fatalf("expected CueTick on piped command completion, got %v", a.sfx.Recorded())
	}

	// Path completions in the sandbox home: escaped spaces, quotes, '=', and dir without space.
	home := a.ls.box.HomeDir()
	if err := os.WriteFile(filepath.Join(home, "hello.txt"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "my file.txt"), []byte("sp\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}

	pathCases := []struct {
		in   string
		want string
	}{
		{"cat my", `cat my\ file.txt `},
		{`cat "my`, `cat "my file.txt" `},
		{"grep --file=he", "grep --file=hello.txt "},
		{"cd no", "cd notes/"},
	}
	for _, tc := range pathCases {
		a.ls.input.SetValue(tc.in)
		a.ls.input.CursorEnd()
		a.Update(key("tab"))
		if got := a.ls.input.Value(); got != tc.want {
			t.Errorf("%q + Tab = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestTabListsAndKeepsCard(t *testing.T) {
	sizes := [][2]int{{60, 18}, {80, 24}}
	for _, sz := range sizes {
		w, h := sz[0], sz[1]
		a := newCompleteApp(t, w, h)
		openLessonDo(t, a, "basics-02-files")
		settle(t, a)

		beforeFrame := a.View().Content
		checkFrame(t, "before-tab", beforeFrame, w, h, true)
		beforeRect := a.ls.cardRect

		// 1. Empty line Tab offers lesson heads only and keeps cardRect unchanged.
		a.sfx.ResetRecorded()
		a.Update(key("tab"))
		wantHeads := []string{"touch", "mkdir", "cp", "mv", "rm", "rmdir"}
		if !reflect.DeepEqual(a.ls.comps, wantHeads) {
			t.Fatalf("%dx%d empty Tab comps = %v, want %v", w, h, a.ls.comps, wantHeads)
		}
		if !slices.Contains(a.sfx.Recorded(), sound.CueTick) {
			t.Fatalf("%dx%d empty Tab did not play CueTick", w, h)
		}
		frame := a.View().Content
		checkFrame(t, "empty-tab", frame, w, h, true)
		if a.ls.cardRect != beforeRect {
			t.Fatalf("%dx%d empty Tab moved cardRect: %v -> %v", w, h, beforeRect, a.ls.cardRect)
		}

		// 2. Multi-match command prefix ranks lesson head ("mkdir") first and keeps cardRect.
		a.ls.input.SetValue("mk")
		a.ls.input.CursorEnd()
		a.sfx.ResetRecorded()
		a.Update(key("tab"))
		if len(a.ls.comps) < 2 || a.ls.comps[0] != "mkdir" {
			t.Fatalf("%dx%d 'mk' Tab comps = %v, want >=2 with mkdir first", w, h, a.ls.comps)
		}
		if !slices.Contains(a.sfx.Recorded(), sound.CueTick) {
			t.Fatalf("%dx%d 'mk' Tab did not play CueTick", w, h)
		}
		frame = a.View().Content
		checkFrame(t, "mk-tab", frame, w, h, true)
		if a.ls.cardRect != beforeRect {
			t.Fatalf("%dx%d 'mk' Tab moved cardRect: %v -> %v", w, h, beforeRect, a.ls.cardRect)
		}
		if !strings.Contains(plain(frame), "mkdir") {
			t.Fatalf("%dx%d 'mk' Tab frame does not show mkdir", w, h)
		}

		// 3. >64 matches ("p") caps at 64 + "+N more" and never floods or moves the card.
		a.ls.input.SetValue("p")
		a.ls.input.CursorEnd()
		a.Update(key("tab"))
		if len(a.ls.comps) != 65 {
			t.Fatalf("%dx%d 'p' Tab len(comps) = %d, want 65 (64 + '+N more')", w, h, len(a.ls.comps))
		}
		last := a.ls.comps[len(a.ls.comps)-1]
		if !strings.HasPrefix(last, "+") || !strings.HasSuffix(last, " more") {
			t.Fatalf("%dx%d 'p' Tab last comp = %q, want '+N more'", w, h, last)
		}
		if got := a.ls.input.Value(); got != "p" {
			t.Fatalf("%dx%d 'p' Tab input = %q, want %q", w, h, got, "p")
		}
		frame = a.View().Content
		checkFrame(t, "p-tab-capped", frame, w, h, true)
		if a.ls.cardRect != beforeRect {
			t.Fatalf("%dx%d 'p' Tab moved cardRect: %v -> %v", w, h, beforeRect, a.ls.cardRect)
		}

		// 4. Zero matches clears comps without playing CueTick.
		a.ls.input.SetValue("zzzznotacmd")
		a.ls.input.CursorEnd()
		a.sfx.ResetRecorded()
		a.Update(key("tab"))
		if len(a.ls.comps) != 0 {
			t.Fatalf("%dx%d 0-match Tab left comps = %v", w, h, a.ls.comps)
		}
		if slices.Contains(a.sfx.Recorded(), sound.CueTick) {
			t.Fatalf("%dx%d 0-match Tab unexpectedly played CueTick", w, h)
		}
		frame = a.View().Content
		checkFrame(t, "zero-match-tab", frame, w, h, true)
		if a.ls.cardRect != beforeRect {
			t.Fatalf("%dx%d 0-match Tab moved cardRect: %v -> %v", w, h, beforeRect, a.ls.cardRect)
		}
	}
}

func TestTabNoopWhileBusy(t *testing.T) {
	a := newCompleteApp(t, 80, 24)
	l := curriculum(t).Lesson("basics-02-files")
	if l == nil {
		t.Fatal("basics-02-files not found")
	}
	step := -1
	for i := range l.Steps {
		if l.Steps[i].Kind == "do" {
			step = i
			break
		}
	}
	if step < 0 {
		t.Fatal("no do step in basics-02-files")
	}

	// Prepping: busy == true before prepDoneMsg arrives.
	a.openLesson(l)
	a.ls.enter(a, step)
	if !a.ls.busy {
		t.Fatal("expected busy=true while prepping")
	}
	a.ls.input.SetValue("mkdi")
	a.ls.input.CursorEnd()
	a.sfx.ResetRecorded()
	a.Update(key("tab"))
	a.ls.tabComplete(a)
	if got := a.ls.input.Value(); got != "mkdi" {
		t.Fatalf("Tab while prepping mutated input to %q", got)
	}
	if len(a.ls.comps) != 0 {
		t.Fatalf("Tab while prepping set comps = %v", a.ls.comps)
	}
	if slices.Contains(a.sfx.Recorded(), sound.CueTick) {
		t.Fatalf("Tab while prepping played CueTick")
	}

	// Running a command: busy == true, running == true.
	a.Update(prepDoneMsg{step: step})
	a.ls.busy, a.ls.running = true, true
	a.ls.input.SetValue("mk")
	a.ls.input.CursorEnd()
	a.sfx.ResetRecorded()
	a.Update(key("tab"))
	a.ls.tabComplete(a)
	if got := a.ls.input.Value(); got != "mk" {
		t.Fatalf("Tab while running mutated input to %q", got)
	}
	if len(a.ls.comps) != 0 {
		t.Fatalf("Tab while running set comps = %v", a.ls.comps)
	}
	if slices.Contains(a.sfx.Recorded(), sound.CueTick) {
		t.Fatalf("Tab while running played CueTick")
	}
}

func TestLessonCmdHeadsCache(t *testing.T) {
	l := &lesson.Lesson{
		ID: "cache-test",
		Cmds: []lesson.Cmd{
			{Name: "git status"},
			{Name: "git add"},
			{Name: "ls -la"},
			{Name: ""},
		},
	}
	got1 := lessonCmdHeads(l)
	got2 := lessonCmdHeads(l)
	want := []string{"git", "ls"}
	if !reflect.DeepEqual(got1, want) || !reflect.DeepEqual(got2, want) {
		t.Fatalf("lessonCmdHeads = %v / %v, want %v", got1, got2, want)
	}
	if lessonCmdHeads(nil) != nil {
		t.Fatalf("lessonCmdHeads(nil) != nil")
	}
}

// Round 5 (§2.2): Typing additional characters live-refilters v.comps (clearing
// when <= 1 remains or prefix breaks), and the completion row fits whole item
// names (never cutting mid-name) with right-aligned "+K more" (>= 2 spaces).
func TestTabLiveRefilterAndWholeNameRow(t *testing.T) {
	a := newCompleteApp(t, 80, 24)
	openLessonDo(t, a, "basics-02-files")
	home := a.ls.box.HomeDir()
	for _, d := range []string{"projects/site/css", "projects/site/img"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "projects/site/index.html"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Path completion live refilter + backspace expansion + clear on <= 1 match.
	a.ls.input.SetValue("ls projects/site/")
	a.ls.input.CursorEnd()
	a.Update(key("tab"))
	if want := []string{"css/", "img/", "index.html"}; !reflect.DeepEqual(a.ls.comps, want) {
		t.Fatalf("path Tab comps = %v, want %v", a.ls.comps, want)
	}
	// Typing 'i' refilters live to 2 matches ("img/", "index.html").
	a.Update(key("i"))
	if want := []string{"img/", "index.html"}; !reflect.DeepEqual(a.ls.comps, want) {
		t.Fatalf("after typing 'i' comps = %v, want %v", a.ls.comps, want)
	}
	// Backspace back to "ls projects/site/" restores all 3 matches.
	a.Update(keyCode(tea.KeyBackspace))
	if want := []string{"css/", "img/", "index.html"}; !reflect.DeepEqual(a.ls.comps, want) {
		t.Fatalf("after backspace comps = %v, want %v", a.ls.comps, want)
	}
	// Typing 'c' narrows to 1 match ("css/") -> clears row cleanly.
	a.Update(key("c"))
	if len(a.ls.comps) != 0 {
		t.Fatalf("after typing 'c' (1 match) comps not cleared: %v", a.ls.comps)
	}
	// Backspacing past the listed prefix clears comps.
	a.ls.input.SetValue("ls projects/site/")
	a.ls.input.CursorEnd()
	a.Update(key("tab"))
	a.Update(keyCode(tea.KeyBackspace)) // removes '/' -> breaks compPrefix
	if len(a.ls.comps) != 0 {
		t.Fatalf("backspacing past compPrefix left comps: %v", a.ls.comps)
	}

	// 2. Empty-word lesson-head Tab live refilters within lesson heads.
	a.ls.input.SetValue("")
	a.Update(key("tab"))
	a.Update(key("m"))
	if want := []string{"mkdir", "mv"}; !reflect.DeepEqual(a.ls.comps, want) {
		t.Fatalf("empty Tab + 'm' comps = %v, want %v", a.ls.comps, want)
	}
	a.Update(key("k")) // only "mkdir" left -> clears
	if len(a.ls.comps) != 0 {
		t.Fatalf("empty Tab + 'mk' (1 match) did not clear comps: %v", a.ls.comps)
	}

	// 3. Multi-match command Tab ("p") renders whole names only (no mid-name cuts)
	//    with right-aligned "+K more" and >= 2 spaces gap, passing contrast on dark & light.
	for _, tn := range []string{"dark", "light"} {
		if path, ok := themes[tn]; ok {
			if _, err := os.Stat(path); err == nil {
				t.Setenv("OMALEARN_THEME", path)
			}
		}
		for _, sz := range [][2]int{{60, 18}, {80, 24}, {120, 36}} {
			w, h := sz[0], sz[1]
			b := newCompleteApp(t, w, h)
			openLessonDo(t, b, "basics-01-navigate")
			settle(t, b)
			b.ls.input.SetValue("p")
			b.ls.input.CursorEnd()
			b.Update(key("tab"))
			if len(b.ls.comps) < 2 {
				t.Fatalf("%s %dx%d 'p' Tab returned %v", tn, w, h, b.ls.comps)
			}
			iw := cardW(w) - 4
			styled := b.ls.renderCompsRow(b, iw)
			pl := xansi.Strip(styled)
			if xansi.StringWidth(pl) != iw {
				t.Errorf("%s %dx%d comps row width = %d, want %d (%q)", tn, w, h, xansi.StringWidth(pl), iw, pl)
			}
			if strings.Contains(pl, "…") {
				t.Errorf("%s %dx%d comps row cut an item mid-name: %q", tn, w, h, pl)
			}
			if !strings.HasSuffix(pl, " more") {
				t.Errorf("%s %dx%d comps row missing right-aligned '+K more': %q", tn, w, h, pl)
			}
			plusIdx := strings.LastIndex(pl, "+")
			if plusIdx < 2 || !strings.HasSuffix(pl[:plusIdx], "  ") {
				t.Errorf("%s %dx%d comps row lacks >= 2 spaces before '+K more': %q", tn, w, h, pl)
			}
			// Every displayed candidate must be an exact intact member of b.ls.comps.
			shownItems := strings.Split(strings.TrimRight(pl[:plusIdx], " "), "  ")
			for _, it := range shownItems {
				if !slices.Contains(b.ls.comps, it) {
					t.Errorf("%s %dx%d displayed item %q is not an intact candidate in comps", tn, w, h, it)
				}
			}
			// Displayed +K must equal hidden visible items + capped extra.
			kStr := strings.TrimSuffix(strings.TrimPrefix(pl[plusIdx:], "+"), " more")
			kVal, err := strconv.Atoi(kStr)
			if err != nil {
				t.Fatalf("%s %dx%d bad '+K more' tag in %q: %v", tn, w, h, pl, err)
			}
			lastComp := b.ls.comps[len(b.ls.comps)-1]
			extra, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(lastComp, "+"), " more"))
			wantK := extra + (len(b.ls.comps) - 1 - len(shownItems))
			if kVal != wantK {
				t.Errorf("%s %dx%d '+%d more', want '+%d more' (shown=%d extra=%d)", tn, w, h, kVal, wantK, len(shownItems), extra)
			}
			frame := b.View().Content
			checkFrame(t, "comps-row", frame, w, h, true)
			if bad := lowContrast(frame, theme.Load()); len(bad) > 0 {
				t.Errorf("%s %dx%d comps row low contrast: %v", tn, w, h, bad[0])
			}
		}
	}
}
