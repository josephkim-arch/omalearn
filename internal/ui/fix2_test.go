package ui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/sandbox"
)

// Round 2: #uiverify-2 items 27-32 and #fun-3's quiz pool.

// footerOf is the footer line of a frame, plain.
func footerOf(a *App) string {
	return plain(lines(normalize(a.render(), a.w, a.h))[a.fx.foot[1]])
}

// headerOf is the header line of a frame, plain.
func headerOf(a *App) string {
	return plain(lines(normalize(a.render(), a.w, a.h))[a.fx.head[1]])
}

// stepVisible: the current step's progress label ("3 of 7") and the first
// words of its task are on screen.
func stepVisible(a *App) bool {
	v := a.ls
	nospace := func(s string) string { return strings.Join(strings.Fields(s), "") }
	f := nospace(squash(a.render()))
	words := strings.Fields(plainInline(firstLine(v.cur().Prompt)))
	want := nospace(strings.Join(words[:min(3, len(words))], " "))
	return strings.Contains(f, nospace(stepLabel(v.step, len(v.l.Steps)))) && strings.Contains(f, want)
}

// #27, redesigned: every built-in lesson has zero passive read steps and opens
// straight on step 1 (no forced Briefing gate), visible at every size. Explore
// steps show their explanation immediately and advance in one Enter.
func TestFirstStepInView(t *testing.T) {
	for _, tr := range curriculum(t).Tracks {
		for _, l := range tr.Lessons {
			for i, st := range l.Steps {
				if st.Kind == "read" {
					t.Errorf("%s step %d is a passive read step; built-in lessons must be active", l.ID, i+1)
				}
			}
		}
	}
	for _, sz := range [][2]int{{60, 18}, {80, 24}, {100, 30}} {
		for _, tr := range curriculum(t).Tracks {
			for _, l := range tr.Lessons {
				a := newApp(t, sz[0], sz[1], nil)
				a.openLesson(l)
				a.Update(prepDoneMsg{step: 0})
				a.Update(exploreDoneMsg{step: 0, out: "out"})
				if a.ls.step != 0 || a.ls.solved || !stepVisible(a) {
					t.Errorf("%dx%d %s: open lesson: step %d solved %v, step 1 (%s) in view %v:\n%s",
						sz[0], sz[1], l.ID, a.ls.step, a.ls.solved, l.Steps[0].Kind, stepVisible(a), plain(a.render()))
					continue
				}
				if l.Steps[0].Kind == "explore" {
					a.Update(key("enter"))
					if a.ls.step == 0 && len(l.Steps) > 1 {
						t.Errorf("%dx%d %s: enter on explore step 1 did not advance", sz[0], sz[1], l.ID)
					}
				}
			}
		}
	}
}

// #27: text that doesn't fit says so and scrolls cleanly; nothing when it fits.
// Enter never scrolls: it does what the button says.
func TestLessonScrollMarker(t *testing.T) {
	more := regexp.MustCompile(`↓ (\d+) more lines`)
	l := curriculum(t).Lesson("sedawk-04-surgery")
	if l == nil {
		t.Fatal("missing sedawk-04-surgery")
	}
	// Guide Briefing tab overflows at 60×18 and scrolls cleanly.
	a0 := newApp(t, 60, 18, nil)
	a0.openLesson(l)
	a0.Update(prepDoneMsg{step: 0})
	a0.Update(key("alt+g"))
	f0 := plain(a0.render())
	m := more.FindStringSubmatch(f0)
	if m == nil || !strings.Contains(footerOf(a0), "↑↓ scroll") {
		t.Fatalf("60x18: Guide Briefing overflow not marked:\n%s", f0)
	}
	n, _ := strconv.Atoi(m[1])
	a0.Update(key("down"))
	if a0.ls.guideOff != 1 || !strings.Contains(plain(a0.render()), fmt.Sprintf("↓ %d more lines", n-1)) {
		t.Errorf("60x18: down did not scroll Guide one line (offset %d)", a0.ls.guideOff)
	}
	for range 20 {
		a0.Update(key("pgdown"))
	}
	if f := plain(a0.render()); more.MatchString(f) || !strings.Contains(f, fmt.Sprintf("↑ %d more lines", n)) {
		t.Errorf("60x18: pgdn did not reach the end of Guide:\n%s", f)
	}
	// Long explore output marks overflow, scrolls with down, and enter still advances.
	el, ei := findStep(t, "explore")
	for _, sz := range [][2]int{{60, 18}, {80, 24}} {
		a := newApp(t, sz[0], sz[1], nil)
		a.openLesson(el)
		a.ls.enter(a, ei)
		a.Update(prepDoneMsg{step: ei})
		a.Update(exploreDoneMsg{step: ei, out: strings.Repeat("line\n", 40)})
		if f := plain(a.render()); !more.MatchString(f) || !strings.Contains(footerOf(a), "↑↓ scroll output") {
			t.Fatalf("%dx%d: explore output overflow not marked:\n%s", sz[0], sz[1], f)
		}
		a.Update(key("down"))
		if a.ls.outOff != 1 {
			t.Errorf("%dx%d: down did not scroll explore output (offset %d)", sz[0], sz[1], a.ls.outOff)
		}
		a.Update(key("enter"))
		if a.ls.step == ei && a.scr == scrLesson {
			t.Errorf("%dx%d: enter scrolled instead of advancing", sz[0], sz[1])
		}
	}
	a := newApp(t, 200, 60, nil)
	a.openLesson(el)
	a.ls.enter(a, ei)
	a.Update(prepDoneMsg{step: ei})
	a.Update(exploreDoneMsg{step: ei, out: "short"})
	if f := plain(a.render()); strings.Contains(f, "more lines") || strings.Contains(footerOf(a), "scroll") {
		t.Errorf("200x60: scroll offered though everything fits:\n%s", f)
	}
}

// #28: the cheat sheet's usage line wraps inside Details instead of being cut.
func TestCheatUsageWraps(t *testing.T) {
	for _, sz := range [][2]int{{120, 40}, {80, 24}} {
		a := newApp(t, sz[0], sz[1], nil)
		a.Update(key("/"))
		v := a.cs
		x, _, bw, bh := cheatBox(sz[0], sz[1])
		_, lw, _, _, _ := cheatSplit(bw, bh)
		lw++ // the gutter
		for i := range v.res {
			v.sel = i
			c := v.all[v.res[i]]
			var det []string
			for _, row := range strings.Split(a.render(), "\n") {
				det = append(det, xansi.Strip(xansi.Cut(row, x+lw+1, x+bw-1)))
			}
			got := strings.Join(strings.Fields(strings.Join(det, "")), "")
			if want := strings.Join(strings.Fields(c.Usage), ""); !strings.Contains(got, want) {
				t.Errorf("%dx%d %s: usage %q cut", sz[0], sz[1], c.Name, c.Usage)
			}
		}
	}
}

// #30: while a command runs the footer offers what works then: ctrl+c
// stops it; esc leaves and stops it too.
func TestRunningFooter(t *testing.T) {
	a := newApp(t, 200, 40, nil)
	openDo(t, a)
	v := a.ls
	typeText(a, "sleep 9")
	v.keyDo(a, key("enter"))
	f := footerOf(a)
	if !strings.HasPrefix(strings.TrimSpace(f), "ctrl+c stop") {
		t.Errorf("running footer %q", f)
	}
	for _, bad := range []string{"enter run", "alt+r", "alt+←→", "alt+a"} {
		if strings.Contains(f, bad) {
			t.Errorf("running footer offers %q: %q", bad, f)
		}
	}
	a.Update(key("esc"))
	if a.scr != scrHome || !v.cancelled {
		t.Errorf("esc while running: screen %v, cancelled %v", a.scr, v.cancelled)
	}
	if a.update(spinTick{}) != nil {
		t.Error("the spinner keeps ticking on home after leaving a run")
	}
	// its late result is dropped, not shown in another lesson
	openDo(t, a)
	n := len(a.ls.entries)
	a.Update(runDoneMsg{v: v, res: sandbox.Result{Command: "sleep 9", Code: 130}})
	if len(a.ls.entries) != n {
		t.Error("a run from a left lesson view landed in the new one")
	}
}

// #31: a follow command shows its output while it runs (needs bwrap).
func TestRunningOutputStreams(t *testing.T) {
	if !sandbox.Available() {
		t.Skip("no bwrap")
	}
	a := newApp(t, 100, 30, nil)
	openDo(t, a)
	typeText(a, "echo $((6*7))xyz; sleep 8")
	batch, ok := a.ls.keyDo(a, key("enter"))().(tea.BatchMsg)
	if !ok {
		t.Fatal("run is not a batch")
	}
	done := make(chan tea.Msg, 4)
	for _, c := range batch {
		if c != nil {
			go func() { done <- c() }()
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(plain(a.render()), "42xyz") {
		if time.Now().After(deadline) {
			t.Fatalf("no live output while running:\n%s", plain(a.render()))
		}
		time.Sleep(50 * time.Millisecond)
		a.Update(spinTick{})
	}
	if !a.ls.running {
		t.Fatal("finished before the check")
	}
	a.update(ctrlC)
	for m := range done {
		if r, ok := m.(runDoneMsg); ok {
			a.Update(r)
			break
		}
	}
	if f := plain(a.render()); strings.Count(f, "42xyz") != 1 || !strings.Contains(f, "^C") {
		t.Errorf("after ctrl+c:\n%s", f)
	}
}

// #32a: below the full width the home footer keeps ↑↓/enter ahead of extras.
func TestHomeFooterKeepsMove(t *testing.T) {
	for _, w := range []int{60, 80, 100} {
		a := newApp(t, w, 30, nil)
		if f := footerOf(a); !strings.Contains(f, "↑↓ move") || !strings.Contains(f, "enter open") {
			t.Errorf("%d cols: home footer %q", w, f)
		}
	}
}

// #32b: a printable key that dismisses a banner still types into the shell.
func TestBannerKeyTypes(t *testing.T) {
	a := newApp(t, 120, 40, nil)
	openDo(t, a)
	a.celebrate("daily", "DAILY DONE", "")
	if len(a.fx.banners) == 0 {
		t.Fatal("no banner")
	}
	a.Update(key("f"))
	if len(a.fx.banners) != 0 || a.ls.input.Value() != "f" {
		t.Errorf("banners %d, input %q", len(a.fx.banners), a.ls.input.Value())
	}
	// enter only dismisses (it would run the command)
	a.celebrate("daily", "DAILY DONE", "")
	a.Update(key("enter"))
	if a.ls.running || len(a.ls.entries) != 0 {
		t.Error("enter on a banner ran the command")
	}
}

// #fun-3 ask: a wrong lesson-quiz pick uses the "quiz" pool.
func TestQuizWrongUsesQuizPool(t *testing.T) {
	l, i := findStep(t, "quiz")
	for seed := int64(0); seed < 50; seed++ {
		if got, want := wrongLine(&l.Steps[i], seed), mascot.Line("quiz", seed); got != want {
			t.Fatalf("seed %d: %q, want the quiz pool's %q", seed, got, want)
		}
	}
}

var _ = lipgloss.Width
var _ *lesson.Lesson
