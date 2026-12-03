package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"omalearn/internal/lesson"
	"omalearn/internal/mascot"
	"omalearn/internal/sandbox"
)

// Round 2: #uiverify-2 items 27-32 and #fun-3's quiz pool.

// footerOf is the footer line of a frame, plain.
func footerOf(a *App) string {
	rows := strings.Split(a.render(), "\n")
	return plain(rows[len(rows)-1])
}

// stepVisible: the current step's heading and the first words of its task
// are on screen.
func stepVisible(a *App) bool {
	v := a.ls
	nospace := func(s string) string { return strings.Join(strings.Fields(s), "") }
	f := nospace(squash(a.render()))
	words := strings.Fields(plainInline(firstLine(v.cur().Prompt)))
	want := nospace(strings.Join(words[:min(3, len(words))], " "))
	return strings.Contains(f, "STEP1/") && strings.Contains(f, want)
}

// #27: a lesson opens with step 1 in view when it is a task; when it is
// reading, the first enter scrolls to it instead of completing it unseen.
func TestFirstStepInView(t *testing.T) {
	n := 0
	for _, sz := range [][2]int{{60, 18}, {80, 24}, {100, 30}} {
		for _, tr := range curriculum(t).Tracks {
			for _, l := range tr.Lessons {
				a := newApp(t, sz[0], sz[1], nil)
				a.openLesson(l)
				switch l.Steps[0].Kind {
				case "do", "type", "quiz":
					if !stepVisible(a) {
						t.Errorf("%dx%d %s: step 1 (%s) not in view on open:\n%s", sz[0], sz[1], l.ID, l.Steps[0].Kind, plain(a.render()))
					}
				default:
					a.Update(prepDoneMsg{step: 0})
					a.Update(exploreDoneMsg{step: 0, out: "out"})
					if stepVisible(a) {
						continue
					}
					n++
					a.Update(key("enter"))
					if a.ls.solved || !stepVisible(a) {
						t.Errorf("%dx%d %s: first enter on the intro solved %v / step in view %v", sz[0], sz[1], l.ID, a.ls.solved, stepVisible(a))
					}
					a.Update(key("enter"))
					if !a.ls.solved && a.ls.step == 0 {
						t.Errorf("%dx%d %s: second enter did nothing", sz[0], sz[1], l.ID)
					}
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no reading lesson with step 1 below the fold")
	}
	// At 120x40 basics-01's step 1 is on screen under the intro: one enter
	// completes it (no extra scroll), and the footer never says "to step 1".
	a := newApp(t, 120, 40, nil)
	a.openLesson(curriculum(t).Lesson("basics-01-navigate"))
	if strings.Contains(footerOf(a), "to step 1") {
		t.Errorf("footer %q though step 1 is in view", footerOf(a))
	}
	a.Update(key("enter"))
	if !a.ls.solved && a.ls.step == 0 {
		t.Error("120x40: first enter only scrolled though step 1 was in view")
	}
}

// #27: the Lesson panel says there's more to scroll, and the footer keeps
// pgup/dn (ahead of esc and alt+←→) when it scrolls.
func TestLessonScrollMarker(t *testing.T) {
	l := curriculum(t).Lesson("basics-01-navigate")
	for _, sz := range [][2]int{{60, 18}, {80, 24}} {
		a := newApp(t, sz[0], sz[1], nil)
		a.openLesson(l)
		top := plain(strings.Split(a.render(), "\n")[1])
		if !strings.Contains(top, "Lesson  ↓ more") {
			t.Errorf("%dx%d: no scroll marker on the intro: %q", sz[0], sz[1], top)
		}
		if f := footerOf(a); !strings.Contains(f, "pgup/dn scroll") {
			t.Errorf("%dx%d: footer without pgup/dn: %q", sz[0], sz[1], f)
		}
		if f := footerOf(a); !strings.HasPrefix(strings.TrimSpace(f), "enter to step 1") {
			t.Errorf("%dx%d: intro footer %q", sz[0], sz[1], f)
		}
		a.Update(key("enter"))
		if top := plain(strings.Split(a.render(), "\n")[1]); !strings.Contains(top, "↑") {
			t.Errorf("%dx%d: no ↑ after scrolling to the step: %q", sz[0], sz[1], top)
		}
	}
	a := newApp(t, 200, 60, nil)
	a.openLesson(l)
	if top := plain(strings.Split(a.render(), "\n")[1]); strings.Contains(top, "more") {
		t.Errorf("marker though everything fits: %q", top)
	}
	if f := footerOf(a); strings.Contains(f, "pgup/dn") {
		t.Errorf("pgup/dn offered though nothing scrolls: %q", f)
	}
}

// #28: the cheat sheet's usage line wraps inside Details instead of being cut.
func TestCheatUsageWraps(t *testing.T) {
	for _, sz := range [][2]int{{120, 40}, {80, 24}} {
		a := newApp(t, sz[0], sz[1], nil)
		a.Update(key("/"))
		v := a.cs
		lw := min(max(a.w*9/20, 40), 70)
		for i := range v.res {
			v.sel = i
			c := v.all[v.res[i]]
			var det []string
			for _, row := range strings.Split(a.render(), "\n") {
				det = append(det, xansi.Strip(xansi.Cut(row, lw+1, a.w-1)))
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
	a.celebrate("level", "LEVEL 2", "")
	if len(a.fx.banners) == 0 {
		t.Fatal("no banner")
	}
	a.Update(key("f"))
	if len(a.fx.banners) != 0 || a.ls.input.Value() != "f" {
		t.Errorf("banners %d, input %q", len(a.fx.banners), a.ls.input.Value())
	}
	// enter only dismisses (it would run the command)
	a.celebrate("level", "LEVEL 3", "")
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
