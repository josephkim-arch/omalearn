package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"omalearn/internal/arcade"
	"omalearn/internal/lesson"
	"omalearn/internal/progress"
	"omalearn/internal/sandbox"
	"omalearn/internal/theme"
)

// Tests never touch the real progress file or sandboxes, and never execute
// returned commands (tea.Tick sleeps, prepCmd runs bwrap): they drive the
// model with synthetic messages instead.

// realHome is $HOME before TestMain points it at a temp dir (for theme files).
var realHome = os.Getenv("HOME")

// Missing theme files are skipped (the fallback palette is dark).
var themes = map[string]string{
	"dark":   "/usr/share/omarchy/themes/tokyo-night/colors.toml",
	"light":  "/usr/share/omarchy/themes/catppuccin-latte/colors.toml",
	"light2": realHome + "/.config/omarchy/themes/gruvbox-light/colors.toml",
}

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "omalearn-ui-test-")
	if err != nil {
		panic(err)
	}
	// HOME too: progress.Load falls back to $HOME/.local/state/lil.
	os.Setenv("HOME", filepath.Join(tmp, "home"))
	os.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	os.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
	os.Setenv("OMALEARN_THEME", themes["dark"])
	code := m.Run()
	os.RemoveAll(tmp)
	os.Exit(code)
}

var curr *lesson.Curriculum

func curriculum(t *testing.T) *lesson.Curriculum {
	t.Helper()
	if curr == nil {
		c, err := lesson.Load(os.DirFS("../.."), "lessons")
		if err != nil {
			t.Fatal(err)
		}
		curr = c
	}
	return curr
}

// newApp builds an App on a fresh progress file, sized w×h, intro skipped.
func newApp(t *testing.T, w, h int, prep func(st *progress.State)) *App {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir()) // sandboxes and the saved daily pick
	st := progress.Load()
	if prep != nil {
		prep(st)
	}
	a := New(curriculum(t), st, Config{Version: "test", Intro: "off"})
	a.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return a
}

func key(s string) tea.KeyPressMsg {
	named := map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab,
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight, "pgdown": tea.KeyPgDown}
	if r, ok := named[s]; ok {
		return tea.KeyPressMsg{Code: r}
	}
	if s == "space" {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	if rest, ok := strings.CutPrefix(s, "alt+"); ok {
		return tea.KeyPressMsg{Code: []rune(rest)[0], Mod: tea.ModAlt}
	}
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

func typeText(a *App, s string) {
	for _, r := range s {
		a.Update(key(string(r)))
	}
}

func TestKeyHelper(t *testing.T) {
	for _, k := range []string{"enter", "esc", "a", "alt+h", "space", "1", "pgdown"} {
		if got := key(k).String(); got != k {
			t.Errorf("key(%q).String() = %q", k, got)
		}
	}
}

// settle runs the fx ticker with synthetic frames until it stops.
func settle(t *testing.T, a *App) {
	t.Helper()
	at := time.Now()
	for i := 0; a.fx.ticking || a.animating(); i++ {
		if i > 3000 {
			t.Fatalf("animation never settled (items %d, banners %d, toasts %d)", len(a.fx.items), len(a.fx.banners), len(a.fx.toasts))
		}
		at = at.Add(frameDur)
		a.Update(animTick{at: at})
	}
}

// checkFrame asserts the dimension contract on a raw frame.
func checkFrame(t *testing.T, name, frame string, w, h int, exactW bool) {
	t.Helper()
	lines := strings.Split(frame, "\n")
	if len(lines) != h {
		t.Errorf("%s: %d lines, want %d", name, len(lines), h)
	}
	for i, l := range lines {
		lw := xansi.StringWidth(l)
		if lw > w || (exactW && lw != w) {
			t.Errorf("%s: line %d is %d cells wide, want %s%d: %q", name, i, lw, map[bool]string{true: "", false: "<= "}[exactW], w, xansi.Strip(l))
			return
		}
	}
}

// findStep returns the first step of a kind (optionally in a lesson whose
// last step is that kind).
func findStep(t *testing.T, kind string) (*lesson.Lesson, int) {
	t.Helper()
	return findStepWith(t, kind, func(*lesson.Step) bool { return true })
}

func findStepWith(t *testing.T, kind string, ok func(*lesson.Step) bool) (*lesson.Lesson, int) {
	t.Helper()
	for _, tr := range curriculum(t).Tracks {
		for _, l := range tr.Lessons {
			for i := range l.Steps {
				if l.Steps[i].Kind == kind && ok(&l.Steps[i]) {
					return l, i
				}
			}
		}
	}
	t.Fatalf("no %s step", kind)
	return nil, 0
}

var sizes = [][2]int{{60, 18}, {80, 24}, {100, 30}, {120, 40}, {200, 60}}

// screens drives the app into every screen and state and checks each frame.
func TestDimensions(t *testing.T) {
	for tn, path := range themes {
		if _, err := os.Stat(path); err != nil {
			t.Logf("skip %s theme: %v", tn, err)
			continue
		}
		t.Setenv("OMALEARN_THEME", path)
		for _, sz := range sizes {
			w, h := sz[0], sz[1]
			t.Run(fmt.Sprintf("%s/%dx%d", tn, w, h), func(t *testing.T) {
				for _, mascotOn := range []bool{true, false} {
					screenTour(t, w, h, mascotOn)
				}
			})
		}
	}
}

func screenTour(t *testing.T, w, h int, mascotOn bool) {
	a := newApp(t, w, h, func(st *progress.State) {
		st.Settings.Mascot = mascotOn
		st.XP = 520
		st.Streak, st.Best, st.LastActive = 4, 9, time.Now().Format("2006-01-02")
	})
	if a.theme() == "" {
		t.Fatal("no theme")
	}
	check := func(name string) {
		t.Helper()
		label := fmt.Sprintf("%s mascot=%v", name, mascotOn)
		checkFrame(t, label, a.render(), w, h, false)
		frame := a.View().Content
		checkFrame(t, label+" (composed)", frame, w, h, true)
		// shrinking below the minimum (and back) never breaks a screen
		for _, sz := range [][2]int{{20, 6}, {59, 17}} {
			a.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			checkFrame(t, fmt.Sprintf("%s at %dx%d", label, sz[0], sz[1]), a.View().Content, sz[0], sz[1], true)
		}
		a.Update(tea.WindowSizeMsg{Width: w, Height: h})
		dump(t, fmt.Sprintf("%dx%d-%s-%s", w, h, map[bool]string{true: "mascot", false: "nomascot"}[mascotOn], name), frame)
	}
	check("home")
	a.focusL = true
	check("home lessons")
	a.track = len(a.cur.Tracks) - 1
	check("home last track")

	// every step kind, plus the done screen
	for _, kind := range []string{"read", "do", "type", "quiz", "explore"} {
		l, i := findStep(t, kind)
		a.openLesson(l)
		a.ls.enter(a, i)
		a.Update(prepDoneMsg{step: i})
		a.Update(exploreDoneMsg{step: i, out: strings.Repeat("output line that is fairly long to wrap\n", 40)})
		check("lesson " + kind)
		a.ls.showHint, a.ls.showAnswer = true, true
		a.ls.refresh(a)
		check("lesson " + kind + " hint+answer")
		if kind == "do" {
			for k := 0; k < 30; k++ {
				a.Update(runDoneMsg{res: sandbox.Result{Command: "ls -la", Output: strings.Repeat("x", w*2) + "\nfile\n", Code: 1}})
			}
			check("lesson do with output")
			typeText(a, "sl")
			a.Update(key("enter"))
			if a.ls.egg == nil {
				t.Fatalf("sl egg did not start")
			}
			check("lesson egg anim")
			a.Update(key("x"))
			check("lesson after egg")
		}
		a.ls.solve(a)
		check("lesson " + kind + " solved")
	}
	a.ls.step = len(a.ls.l.Steps) - 1
	a.ls.next(a)
	check("done")
	a.held = &heldCeleb{lesson: "A Lesson", track: "A Track", level: 7}
	a.flushHeld()
	check("done with banner")
	a.achieve(progress.Achievements[:3])
	check("done with banner+toast")
	settle(t, a)

	// review: empty, cards, answered, done
	a.openReview()
	check("review empty")
	for _, kind := range []string{"quiz", "type"} {
		l, i := findStep(t, kind)
		a.st.Cards[lesson.CardID(l, i)] = &progress.Card{Box: 1, Due: "2000-01-01"}
	}
	a.openReview()
	check("review card")
	a.rv.grade(a, true)
	check("review answered")
	a.rv.i = len(a.rv.ids)
	a.rv.load(a)
	check("review done")

	a.Update(key("esc"))
	a.cs = newCheatView(a)
	a.scr = scrCheats
	check("cheats")

	a.openArcade()
	check("arcade")
	a.st.RecordGame("sprint", 150)
	a.av.sel = 2
	check("arcade with score")
	a.av.launch(a)
	check("game")
	a.av.game = &fakeGame{res: arcade.Result{Game: "sprint", Score: 999, Summary: "fast"}}
	a.Update(key("x"))
	check("arcade after new best")
	settle(t, a)

	a.openTrophies()
	check("trophies")
	a.tv.focus = 1
	check("trophies stats")
	a.Update(key("pgdown"))
	check("trophies stats scrolled")

	a.openOptions()
	check("options")

	a.in = nil
	a.playIntro(false, scrOptions)
	check("intro")
}

func (a *App) theme() string { return a.sty.pal.Background }

// dump writes a plain-text frame to $OMALEARN_UIDUMP/<theme>/<name>.txt
// when set: go test ./internal/ui -run TestDimensions with
// OMALEARN_UIDUMP=/some/dir to eyeball every screen at every size.
func dump(t *testing.T, name, frame string) {
	dir := os.Getenv("OMALEARN_UIDUMP")
	if dir == "" {
		return
	}
	dir = filepath.Join(dir, filepath.Base(filepath.Dir(os.Getenv("OMALEARN_THEME"))))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name = strings.NewReplacer(" ", "_", "+", "-", "/", "-").Replace(name)
	if err := os.WriteFile(filepath.Join(dir, name+".txt"), []byte(xansi.Strip(frame)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

type fakeGame struct {
	res  arcade.Result
	done bool
}

func (g *fakeGame) Init() tea.Cmd { return nil }
func (g *fakeGame) Update(msg tea.Msg) tea.Cmd {
	if _, ok := msg.(tea.KeyPressMsg); ok {
		g.done = true
	}
	return nil
}
func (g *fakeGame) View(w, h int) string {
	return strings.TrimSuffix(strings.Repeat(strings.Repeat("#", w)+"\n", h), "\n")
}
func (g *fakeGame) Done() bool               { return g.done }
func (g *fakeGame) Result() arcade.Result    { return g.res }
func (g *fakeGame) SetPalette(theme.Palette) {}

// Below 60x18 every screen shows the resize note, still exactly w×h.
func TestTooSmall(t *testing.T) {
	a := newApp(t, 40, 10, nil)
	checkFrame(t, "small", a.View().Content, 40, 10, true)
	if !strings.Contains(xansi.Strip(a.View().Content), "at least 60") {
		t.Error("no resize hint")
	}
}

// An idle screen schedules nothing: no fx tick, no spinner, no egg.
func TestIdleDoesNotTick(t *testing.T) {
	a := newApp(t, 80, 24, nil)
	settle(t, a)
	if a.busy() || a.kick() != nil {
		t.Fatal("home ticks while idle")
	}
	l, i := findStep(t, "quiz")
	a.openLesson(l)
	a.ls.enter(a, i)
	a.Update(prepDoneMsg{step: i})
	settle(t, a)
	if a.busy() || a.kick() != nil {
		t.Fatal("lesson ticks while idle")
	}
	a.openTrophies()
	settle(t, a)
	if a.busy() || a.kick() != nil {
		t.Fatal("trophies tick while idle")
	}
}

// Celebrations and toasts play, then stop the ticker.
func TestCelebrationLifecycle(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	settle(t, a)
	a.celebrate("lesson", "LESSON COMPLETE", "Files")
	a.celebrate("step", "", "", 50, 1, 50, 20)
	a.achieve(progress.Achievements[:2])
	if c := a.kick(); c == nil || !a.fx.ticking {
		t.Fatal("celebration did not start the ticker")
	}
	a.advance(time.Second) // past the banner wipe and the toast slide-in
	frame := a.View().Content
	checkFrame(t, "celebrating", frame, 100, 30, true)
	if !strings.Contains(xansi.Strip(frame), "█") {
		t.Error("banner big text not drawn")
	}
	if !strings.Contains(xansi.Strip(frame), progress.Achievements[0].Title) {
		t.Error("toast not drawn")
	}
	settle(t, a)
	if len(a.fx.items)+len(a.fx.banners)+len(a.fx.toasts) != 0 || a.fx.ticking || a.kick() != nil {
		t.Fatal("fx did not end")
	}
	// a key dismisses a blocking banner and is consumed
	a.celebrate("levelup", "LEVEL 3", "Prompt Apprentice")
	a.Update(key("t"))
	if len(a.fx.banners) != 0 || a.scr != scrHome {
		t.Fatalf("banner not dismissed by key (scr %d)", a.scr)
	}
}

// Effects off: no overlays, no ticks; achievements become a footer note.
func TestEffectsOff(t *testing.T) {
	a := newApp(t, 80, 24, func(st *progress.State) { st.Settings.Effects = false })
	a.celebrate("lesson", "LESSON COMPLETE", "")
	a.achieve(progress.Achievements[:1])
	if len(a.fx.items)+len(a.fx.banners)+len(a.fx.toasts) != 0 {
		t.Fatal("overlays with effects off")
	}
	if a.kick() != nil || a.animating() || a.shimmerT() >= 0 {
		t.Fatal("animating with effects off")
	}
	if !strings.Contains(a.note, progress.Achievements[0].Title) {
		t.Fatalf("achievement note missing: %q", a.note)
	}
	// turning effects off in Options drops queued overlays
	b := newApp(t, 80, 24, nil)
	b.achieve(progress.Achievements[:3])
	b.openOptions()
	b.ov.sel = 1
	b.Update(key("right"))
	if b.st.Settings.Effects || len(b.fx.toasts) != 0 || b.animating() {
		t.Fatal("Options effects off left overlays running")
	}
}

func openDo(t *testing.T, a *App) {
	t.Helper()
	l, i := findStep(t, "do")
	a.openLesson(l)
	a.ls.enter(a, i)
	a.Update(prepDoneMsg{step: i})
	if a.ls.busy {
		t.Fatal("still busy after prep")
	}
}

// Eggs: animation hosted in the terminal panel, keys go to it, static
// output printed afterwards; Run eggs also run the command.
func TestEggHosting(t *testing.T) {
	a := newApp(t, 80, 24, nil)
	openDo(t, a)
	typeText(a, "sl")
	a.Update(key("enter"))
	v := a.ls
	if v.egg == nil || !a.busy() {
		t.Fatal("sl animation not playing")
	}
	if a.st.EggCount() != 1 || a.st.Stat("eggs") != 1 {
		t.Fatalf("egg not recorded: %d", a.st.EggCount())
	}
	if len(a.fx.toasts) == 0 {
		t.Error("no egg toast")
	}
	n := len(v.entries)
	a.Update(key("q"))
	if v.egg != nil {
		t.Fatal("key did not end the animation")
	}
	if v.input.Value() != "" {
		t.Fatal("key reached the input while the egg played")
	}
	if len(v.entries) != n+1 || v.entries[n].cmd != "sl" {
		t.Fatal("egg output not printed after the animation")
	}

	// Run egg: runs the command, note printed after its output
	typeText(a, "whoami")
	n = len(v.entries)
	a.Update(key("enter"))
	if !v.busy || v.eggNote == nil {
		t.Fatal("whoami egg did not run the command")
	}
	if len(v.entries) != n+1 || v.entries[n].cmd != "whoami" || !v.entries[n].running {
		t.Fatal("the running command is not echoed at once")
	}
	a.Update(runDoneMsg{res: sandbox.Result{Command: "whoami", Output: "learner\n"}})
	if len(v.entries) != n+2 || v.entries[n].out != "learner\n" || (v.entries[n+1].egg == "" && v.entries[n+1].render == nil) {
		t.Fatalf("Run egg output wrong: %+v", v.entries[n:])
	}

	// type steps never match eggs
	l, i := findStep(t, "type")
	a.openLesson(l)
	a.ls.enter(a, i)
	a.Update(prepDoneMsg{step: i})
	typeText(a, "sl")
	a.Update(key("enter"))
	if a.ls.egg != nil || a.st.EggCount() != 2 {
		t.Fatal("egg matched on a type step")
	}

	// effects off: no animation, output printed at once
	b := newApp(t, 80, 24, func(st *progress.State) { st.Settings.Effects = false })
	openDo(t, b)
	typeText(b, "sl")
	b.Update(key("enter"))
	if b.ls.egg != nil || len(b.ls.entries) != 1 {
		t.Fatal("effects off should print the egg without animating")
	}
}

// Combo, events and the held lesson celebration.
func TestStepEventsAndCombo(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	l, i := findStep(t, "quiz")
	a.openLesson(l)
	solveQuiz := func(right bool) {
		v := a.ls
		v.enter(a, i)
		a.Update(prepDoneMsg{step: i})
		st := v.cur()
		pick := st.Correct
		if !right {
			pick = (st.Correct + 1) % len(st.Choices)
		}
		for d, oi := range v.order {
			if oi == pick {
				a.Update(key(fmt.Sprint(d + 1)))
			}
		}
	}
	a.combo = 4
	solveQuiz(false)
	if a.combo != 0 || a.st.Stat("wrong") != 1 {
		t.Fatalf("wrong answer: combo %d wrong %d", a.combo, a.st.Stat("wrong"))
	}
	// re-entering the step (alt+r, alt+←→) doesn't make it first-try again
	solveQuiz(true)
	if a.combo != 0 || a.st.Stat("steps") != 1 || a.st.Stat("firsttry") != 0 {
		t.Fatalf("second try counted as first try: combo %d firsttry %d", a.combo, a.st.Stat("firsttry"))
	}
	// a fresh session: first try
	a.st.Done[l.ID][i] = false
	a.openLesson(l)
	a.combo = 4
	xp := a.st.XP
	solveQuiz(true)
	if a.combo != 5 || a.st.Stat("steps") != 2 || a.st.Stat("firsttry") != 1 {
		t.Fatalf("first-try solve: combo %d steps %d firsttry %d", a.combo, a.st.Stat("steps"), a.st.Stat("firsttry"))
	}
	if got, want := a.st.XP-xp, progress.XPQuiz+progress.ComboBonus(5); got != want {
		t.Fatalf("xp %d, want %d", got, want)
	}
	// replay: no stats, no combo, no xp
	solveQuiz(true)
	if a.combo != 5 || a.st.Stat("steps") != 2 {
		t.Fatal("replayed step counted")
	}
	// hint breaks the combo and marks the lesson as helped
	hl, hi := findStepWith(t, "type", func(s *lesson.Step) bool { return s.Hint != "" })
	a.openLesson(hl)
	a.ls.enter(a, hi)
	a.Update(key("alt+h"))
	if a.combo != 0 || !a.ls.helped || a.st.Stat("hints") != 1 {
		t.Fatal("hint not recorded")
	}
	a.Update(key("alt+h")) // hide
	a.ls.enter(a, hi)
	a.Update(key("alt+h")) // show again: not a second hint event
	if a.st.Stat("hints") != 1 {
		t.Fatalf("hint counted %d times", a.st.Stat("hints"))
	}
}

func TestLessonFinish(t *testing.T) {
	var l *lesson.Lesson
	for _, tr := range curriculum(t).Tracks {
		for _, x := range tr.Lessons {
			if k := x.Steps[len(x.Steps)-1].Kind; l == nil && (k == "read" || k == "explore") {
				l = x
			}
		}
	}
	if l == nil {
		t.Skip("no lesson ending in a read/explore step")
	}
	a := newApp(t, 100, 30, func(st *progress.State) {
		st.Done[l.ID] = make([]bool, len(l.Steps))
		for i := range len(l.Steps) - 1 {
			st.Done[l.ID][i] = true
		}
		st.XP = 95 // the lesson bonus crosses level 2
	})
	settle(t, a)
	last := len(l.Steps) - 1
	a.openLesson(l)
	a.ls.enter(a, last)
	a.Update(prepDoneMsg{step: last})
	a.Update(exploreDoneMsg{step: last, out: "ok"})
	a.Update(key("enter"))
	if a.st.Finished[l.ID] == "" || a.st.Stat("lessons") != 1 {
		t.Fatal("lesson not finished/recorded")
	}
	if strings.TrimSpace(l.Steps[last].Explain) != "" {
		// the first enter shows the explanation, the second continues
		if a.scr != scrLesson || !a.ls.solved {
			t.Fatalf("screen %d: explanation skipped", a.scr)
		}
		a.Update(key("enter"))
	}
	if a.scr != scrDone {
		t.Fatalf("screen %d, want done", a.scr)
	}
	if len(a.fx.banners) != 1 || a.fx.banners[0].kind != "lesson" || !strings.Contains(a.fx.banners[0].sub, "level 2") {
		t.Fatalf("lesson banner with level-up missing: %+v", a.fx.banners)
	}
	if !a.st.Unlocked("first_lesson") {
		t.Error("first_lesson not unlocked")
	}
	settle(t, a)
	a.Update(key("esc"))
	if a.scr != scrHome {
		t.Fatal("esc did not go home")
	}
}

func TestDaily(t *testing.T) {
	l, i := findStep(t, "quiz")
	a := newApp(t, 80, 24, func(st *progress.State) {
		st.CompleteStep(l.ID, i, len(l.Steps), 5, "")
		st.LastLesson = "basics-01-files"
	})
	dl, di, ok := a.dailyStep()
	if !ok || dl != l || di != i {
		t.Fatalf("daily step = %v %d, want %s %d", dl, di, l.ID, i)
	}
	xp := a.st.XP
	a.Update(key("d"))
	if a.ls == nil || a.ls.daily != i || a.scr != scrLesson {
		t.Fatal("daily did not open")
	}
	a.Update(prepDoneMsg{step: i})
	for d, oi := range a.ls.order {
		if oi == l.Steps[i].Correct {
			a.Update(key(fmt.Sprint(d + 1)))
		}
	}
	if !a.st.DailyDone() || a.st.XP-xp != progress.XPDaily {
		t.Fatalf("daily not completed: done %v xp +%d", a.st.DailyDone(), a.st.XP-xp)
	}
	if a.st.LastLesson != "basics-01-files" {
		t.Errorf("daily moved continue to %s", a.st.LastLesson)
	}
	settle(t, a)
	a.Update(key("enter"))
	if a.scr != scrHome {
		t.Fatalf("daily did not return home (screen %d)", a.scr)
	}
	a.Update(key("d"))
	if a.scr != scrHome || !strings.Contains(a.note, "done") {
		t.Fatal("second daily should only show a note")
	}
}

func TestArcadeRecord(t *testing.T) {
	a := newApp(t, 100, 30, func(st *progress.State) { st.RecordGame("blitz", 100) })
	a.Update(key("a"))
	if a.scr != scrArcade {
		t.Fatal("a did not open the arcade")
	}
	a.av.launch(a)
	if a.scr != scrGame {
		t.Fatal("game did not start")
	}
	a.av.game = &fakeGame{res: arcade.Result{Game: "blitz", Score: 9000, Summary: "20 right"}}
	a.celebrate("levelup", "LEVEL 9", "")
	a.Update(key("x")) // goes to the game, not the banner
	if a.scr != scrArcade || a.st.BestScore("blitz") != 9000 || a.st.Stat("games") != 1 || a.st.Scores["blitz"].Plays != 2 {
		t.Fatalf("game not recorded: scr %d best %d", a.scr, a.st.BestScore("blitz"))
	}
	if !a.st.Unlocked("game_blitz") {
		t.Error("goal achievement not unlocked")
	}
	if n := len(a.fx.banners); n != 2 || a.fx.banners[1].text != "NEW BEST" {
		t.Errorf("want the new-best banner queued after the level banner, got %d banners", n)
	}
}

func TestOptionsPersist(t *testing.T) {
	a := newApp(t, 80, 24, nil)
	a.Update(key("o"))
	a.Update(key("right")) // intro full -> short
	a.Update(key("down"))
	a.Update(key("down"))
	a.Update(key("space")) // mascot off
	st := progress.Load()
	if st.Settings.Intro != "short" || st.Settings.Mascot || !st.Settings.Effects {
		t.Fatalf("settings not saved: %+v", st.Settings)
	}
}

func TestIntroPlan(t *testing.T) {
	cases := []struct {
		flag, setting string
		first         bool
		play, short   bool
	}{
		{"", "full", false, true, false},
		{"", "short", false, true, true},
		{"", "off", false, false, false},
		{"", "off", true, true, false},
		{"", "short", true, true, false},
		{"full", "off", false, true, false},
		{"off", "full", true, false, false},
	}
	for _, c := range cases {
		play, short := IntroPlan(c.flag, c.setting, c.first)
		if play != c.play || short != c.short {
			t.Errorf("IntroPlan(%q, %q, %v) = %v %v, want %v %v", c.flag, c.setting, c.first, play, short, c.play, c.short)
		}
	}
	// first run plays the intro, then home
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a := New(curriculum(t), progress.Load(), Config{Version: "x"})
	if a.scr != scrIntro || a.in == nil {
		t.Fatal("first run should play the intro")
	}
	a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	a.Update(key("x"))
	if a.scr != scrHome {
		t.Fatalf("intro skip did not reach home (screen %d)", a.scr)
	}
}
