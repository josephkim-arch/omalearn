package ui

// Regression tests for the uiverify findings (MUST 1-6, NITs) and the
// owners' asks. Each drives the App through Update/View like a learner.

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"omalearn/internal/arcade"
	"omalearn/internal/lesson"
	"omalearn/internal/progress"
	"omalearn/internal/sandbox"
	"omalearn/internal/theme"
)

var ctrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}

// quits reports whether cmd is tea.Quit (only run on cmds that can't sleep).
func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func plain(s string) string { return xansi.Strip(s) }

// squash collapses whitespace and panel borders so wrapped text can be
// searched for.
func squash(s string) string {
	s = strings.NewReplacer("│", " ", "╭", " ", "╮", " ", "╰", " ", "╯", " ", "─", " ").Replace(plain(s))
	return strings.Join(strings.Fields(s), " ")
}

// ── MUST 6: ctrl+c cancels a running practice command ─────────────

func TestCtrlCCancelsRunningCommand(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	if cmd := a.update(ctrlC); !quits(cmd) {
		t.Fatal("idle ctrl+c on home must quit")
	}
	openDo(t, a)
	v := a.ls
	typeText(a, "tail -f photos/a.jpg")
	a.Update(key("enter"))
	if !v.busy || !v.running {
		t.Fatal("command not running")
	}
	if cmd := a.update(ctrlC); quits(cmd) {
		t.Fatal("ctrl+c while a command runs quit the app instead of cancelling it")
	}
	// the killed command comes back like a signal exit
	a.Update(runDoneMsg{res: sandbox.Result{Command: "tail -f photos/a.jpg", Code: 130}})
	if v.busy || v.running {
		t.Fatal("still busy after the cancelled run returned")
	}
	if a.st.Stat("wrong") != 0 || v.missed[v.step] {
		t.Error("a cancelled command counted as a wrong try")
	}
	if f := plain(a.render()); !strings.Contains(f, "^C") {
		t.Error("no ^C shown for the cancelled command")
	}
	// idle again: ctrl+c quits from the lesson
	if cmd := a.update(ctrlC); !quits(cmd) {
		t.Fatal("idle ctrl+c in a lesson must quit")
	}
}

// The cancel really stops the sandboxed command (needs bwrap): the run
// returns at once with ^C, and the next command runs.
func TestCancelStopsSandbox(t *testing.T) {
	if !sandbox.Available() {
		t.Skip("no bwrap")
	}
	a := newApp(t, 100, 30, nil)
	openDo(t, a)
	v := a.ls
	done := make(chan tea.Msg, 4)
	run := func(line string) {
		t.Helper()
		typeText(a, line)
		cmd := v.keyDo(a, key("enter"))
		batch, ok := cmd().(tea.BatchMsg)
		if !ok {
			t.Fatal("run is not a batch")
		}
		for _, c := range batch {
			if c != nil {
				go func() { done <- c() }()
			}
		}
	}
	waitRun := func() runDoneMsg {
		t.Helper()
		for {
			select {
			case m := <-done:
				if r, ok := m.(runDoneMsg); ok {
					return r
				}
			case <-time.After(5 * time.Second):
				t.Fatal("command did not return")
			}
		}
	}
	start := time.Now()
	run("sleep 8")
	time.Sleep(300 * time.Millisecond)
	if cmd := a.update(ctrlC); quits(cmd) {
		t.Fatal("ctrl+c quit")
	}
	r := waitRun()
	if d := time.Since(start); d > 3*time.Second || r.res.Code != 130 || r.res.TimedOut {
		t.Fatalf("cancel: %v, %+v", d, r.res)
	}
	a.Update(r)
	if !strings.Contains(plain(a.render()), "^C") || a.st.Stat("wrong") != 0 {
		t.Fatal("cancelled run not shown as ^C, or counted as wrong")
	}
	run("echo again")
	if r := waitRun(); strings.TrimSpace(r.res.Output) != "again" {
		t.Fatalf("next command: %+v", r.res)
	}
}

// ── MUST 2: read/explore explain is shown before moving on ────────

// stepWhere finds a step of kind (not a lesson's last) where ok holds.
func stepWhere(t *testing.T, kind string, ok func(*lesson.Step) bool) (*lesson.Lesson, int, bool) {
	for _, tr := range curriculum(t).Tracks {
		for _, l := range tr.Lessons {
			for i := 0; i+1 < len(l.Steps); i++ {
				if l.Steps[i].Kind == kind && ok(&l.Steps[i]) {
					return l, i, true
				}
			}
		}
	}
	return nil, 0, false
}

func TestExplainShownBeforeNext(t *testing.T) {
	hasExplain := func(s *lesson.Step) bool { return strings.TrimSpace(s.Explain) != "" }
	tested := 0
	for _, kind := range []string{"read", "explore"} {
		l, i, ok := stepWhere(t, kind, hasExplain)
		if !ok {
			continue
		}
		tested++
		a := newApp(t, 100, 30, nil)
		a.openLesson(l)
		a.ls.enter(a, i)
		a.Update(prepDoneMsg{step: i})
		a.Update(exploreDoneMsg{step: i, out: "out"})
		a.Update(key("enter"))
		if a.ls.step != i || !a.ls.solved {
			t.Fatalf("%s %s step %d: first enter moved on (step %d) instead of showing the explanation", kind, l.ID, i+1, a.ls.step)
		}
		words := strings.Fields(firstLine(l.Steps[i].Explain))
		want := strings.Join(words[:min(3, len(words))], " ")
		if f := squash(a.render()); !strings.Contains(f, want) {
			t.Errorf("%s %s step %d: explanation %q not on screen", kind, l.ID, i+1, want)
		}
		a.Update(key("enter"))
		if a.ls.step != i+1 {
			t.Fatalf("%s: second enter did not continue", kind)
		}
	}
	if tested == 0 {
		t.Fatal("no read/explore step with an explanation")
	}
	// no explanation: one enter continues
	if l, i, ok := stepWhere(t, "read", func(s *lesson.Step) bool { return !hasExplain(s) }); ok {
		a := newApp(t, 100, 30, nil)
		a.openLesson(l)
		a.ls.enter(a, i)
		a.Update(prepDoneMsg{step: i})
		if a.ls.atIntro && !a.ls.stepInView() {
			a.Update(key("enter")) // scrolls from the intro to the step (#27)
		}
		a.Update(key("enter"))
		if a.ls.step != i+1 {
			t.Fatalf("read step without explain should continue on one enter (step %d)", a.ls.step)
		}
	}
}

// ── MUST 3: effects off shows achievements next to the xp note ────

func TestEffectsOffAchievementNote(t *testing.T) {
	a := newApp(t, 100, 30, func(st *progress.State) { st.Settings.Effects = false })
	l, i := findStep(t, "quiz")
	a.openLesson(l)
	a.ls.enter(a, i)
	a.Update(prepDoneMsg{step: i})
	before := a.st.UnlockedCount()
	for d, oi := range a.ls.order {
		if oi == l.Steps[i].Correct {
			a.Update(key(fmt.Sprint(d + 1)))
		}
	}
	if a.st.UnlockedCount() == before {
		t.Fatal("expected the first step to unlock an achievement")
	}
	var title string
	for _, ach := range progress.Achievements {
		if a.st.Unlocked(ach.ID) {
			title = ach.Title
			break
		}
	}
	foot := plain(strings.Split(a.render(), "\n")[29])
	if !strings.Contains(foot, fmt.Sprintf("+%d xp", progress.XPQuiz)) {
		t.Errorf("xp note missing: %q", foot)
	}
	if !strings.Contains(foot, "achievement: "+title) {
		t.Errorf("achievement %q not shown: %q", title, foot)
	}
}

// ── MUST 5: a resize keeps the current step in view ───────────────

func TestResizeKeepsStepInView(t *testing.T) {
	cur := curriculum(t)
	n := 0
	for _, tr := range cur.Tracks[:2] {
		for _, l := range tr.Lessons[:2] {
			for i := 1; i < len(l.Steps); i++ {
				a := newApp(t, 120, 40, nil)
				a.openLesson(l)
				a.ls.enter(a, i)
				a.Update(prepDoneMsg{step: i})
				want := fmt.Sprintf("STEP %d/%d", i+1, len(l.Steps))
				for _, sz := range [][2]int{{80, 24}, {60, 18}, {120, 40}, {60, 18}} {
					a.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
					if f := plain(a.render()); !strings.Contains(f, want) {
						t.Errorf("%s step %d at %dx%d: step heading scrolled out of view", l.ID, i+1, sz[0], sz[1])
						n++
					}
				}
				if n > 5 {
					t.FailNow()
				}
			}
		}
	}
}

// ── MUST 1: every glyph readable on every installed theme ─────────

// latte is catppuccin-latte inline, so the contrast test fails on any host.
const latte = `mode = "light"
accent = "#1e66f5"
selection = "#ccd0da"
muted = "#acb0be"
background = "#eff1f5"
dark_background = "#e3e4e8"
lighter_background = "#dce0e8"
foreground = "#4c4f69"
dark_foreground = "#9ca0b0"
red = "#d20f39"
yellow = "#df8e1d"
orange = "#d84e2b"
green = "#40a02b"
cyan = "#179299"
blue = "#1e66f5"
magenta = "#ea76cb"
`

// themeFiles lists every installed Omarchy theme plus the inline latte.
func themeFiles(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, g := range []string{
		"/usr/share/omarchy/themes/*/colors.toml",
		filepath.Join(realHome, ".config/omarchy/themes/*/colors.toml"),
		filepath.Join(realHome, ".local/share/omarchy/themes/*/colors.toml"),
	} {
		m, _ := filepath.Glob(g)
		for _, f := range m {
			out[filepath.Base(filepath.Dir(f))] = f
		}
	}
	f := filepath.Join(t.TempDir(), "inline-latte", "colors.toml")
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(latte), 0o644); err != nil {
		t.Fatal(err)
	}
	out["inline-latte"] = f
	return out
}

var sgrRe = regexp.MustCompile("\x1b\\[([0-9;:]*)m")

func hexColor(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// lowContrast scans a composed frame and returns glyphs whose colour falls
// under 3:1 on their background (or under the theme's own fg-on-bg, if that
// is lower), plus any colour it can't resolve (indexed or faint colours
// depend on the terminal, not the theme).
func lowContrast(frame string, p theme.Palette) []string {
	var bad []string
	for y, line := range strings.Split(frame, "\n") {
		fg, bg := p.Foreground, p.Background
		faint, rev := false, false
		unresolved := ""
		rest := line
		for len(rest) > 0 {
			loc := sgrRe.FindStringSubmatchIndex(rest)
			text := rest
			if loc != nil {
				text = rest[:loc[0]]
			}
			for _, r := range xansi.Strip(text) {
				if r == ' ' || r == ' ' || (r >= 0x2500 && r <= 0x259f) {
					continue // box drawing and blocks: borders, bars, big letters
				}
				f, b := fg, bg
				if rev {
					f, b = b, f
				}
				floor := min(3.0, theme.Contrast(p.Foreground, b)-0.01)
				switch c := theme.Contrast(f, b); {
				case unresolved != "":
					bad = append(bad, fmt.Sprintf("row %d %q unresolved colour %s", y, string(r), unresolved))
				case faint:
					bad = append(bad, fmt.Sprintf("row %d %q faint attribute", y, string(r)))
				case c < floor:
					bad = append(bad, fmt.Sprintf("row %d %q %s on %s = %.2f", y, string(r), f, b, c))
				}
			}
			if loc == nil {
				break
			}
			params := strings.Split(strings.ReplaceAll(rest[loc[2]:loc[3]], ":", ";"), ";")
			rest = rest[loc[1]:]
			for i := 0; i < len(params); i++ {
				switch v := params[i]; v {
				case "", "0":
					fg, bg, faint, rev, unresolved = p.Foreground, p.Background, false, false, ""
				case "1", "3", "4", "9", "23", "24", "29", "5", "25":
				case "2":
					faint = true
				case "22":
					faint = false
				case "7":
					rev = true
				case "27":
					rev = false
				case "39":
					fg = p.Foreground
				case "49":
					bg = p.Background
				case "38", "48", "58":
					if i+4 < len(params) && params[i+1] == "2" {
						var rgb [3]int
						for k := range rgb {
							rgb[k], _ = strconv.Atoi(params[i+2+k])
						}
						h := fmt.Sprintf("#%02x%02x%02x", rgb[0], rgb[1], rgb[2])
						switch v {
						case "38":
							fg = h
						case "48":
							bg = h
						}
						i += 4
					} else if i+2 < len(params) && params[i+1] == "5" {
						if v != "58" {
							unresolved = v + ";5;" + params[i+2]
						}
						i += 2
					}
				default:
					unresolved = v // 30-37, 90-97, 40-47, 100-107: terminal palette
				}
			}
		}
	}
	return bad
}

// contrastTour visits every screen in its steady state (plus a banner and a
// toast at rest) and reports low-contrast glyphs.
func contrastTour(t *testing.T, name string, w, h int) {
	p := theme.Load()
	a := newApp(t, w, h, func(st *progress.State) {
		st.XP = 520
		st.Streak, st.Best, st.LastActive = 4, 9, time.Now().Format("2006-01-02")
		st.RecordGame("sprint", 150)
	})
	seen := 0
	check := func(screen string) {
		t.Helper()
		if bad := lowContrast(a.View().Content, p); len(bad) > 0 && seen < 12 {
			seen++
			t.Errorf("%s %dx%d %s: %d low-contrast glyphs, e.g. %v", name, w, h, screen, len(bad), bad[:min(4, len(bad))])
		}
	}
	settle(t, a)
	check("home")
	a.focusL = true
	check("home lessons")
	for _, kind := range []string{"read", "do", "type", "quiz", "explore"} {
		l, i := findStepWith(t, kind, func(s *lesson.Step) bool { return s.Hint != "" || (kind != "do" && kind != "type") })
		a.openLesson(l)
		a.ls.enter(a, i)
		a.Update(prepDoneMsg{step: i})
		a.Update(exploreDoneMsg{step: i, out: "total 0\ndrwxr-xr-x 2 learner learner 40 Dec  1 10:00 photos"})
		settle(t, a)
		check("lesson " + kind)
		a.ls.showHint, a.ls.showAnswer = true, true
		a.ls.refresh(a)
		check("lesson " + kind + " hint+answer")
		if kind == "quiz" {
			a.ls.quizPicked = (a.ls.quizSel + 1) % len(a.ls.order)
			a.ls.refresh(a)
			check("lesson quiz picked")
		}
		if kind == "do" {
			a.Update(runDoneMsg{res: sandbox.Result{Command: "ls -la", Output: "file\n", Code: 1}})
			a.Update(runDoneMsg{res: sandbox.Result{Command: "sleep 20", Output: "", Code: 124, TimedOut: true}})
			check("lesson do output")
		}
		a.ls.solve(a)
		settle(t, a)
		check("lesson " + kind + " solved")
	}
	// lesson intros and steps with emphasis, code spans and code blocks
	for _, id := range []string{"basics-03-help", "text-03-search", "git-01-first-repo"} {
		if l := a.cur.Lesson(id); l != nil {
			a.openLesson(l)
			for i := range l.Steps {
				a.ls.enter(a, i)
				a.Update(prepDoneMsg{step: i})
				a.Update(exploreDoneMsg{step: i, out: "ok"})
				a.ls.showHint, a.ls.showAnswer = true, true
				a.ls.refresh(a)
				a.ls.content.GotoTop()
				settle(t, a)
				check(fmt.Sprintf("%s step %d", id, i+1))
			}
		}
	}
	a.ls.step = len(a.ls.l.Steps) - 1
	a.ls.next(a)
	a.fx.banners = nil
	settle(t, a)
	check("done")
	a.held = &heldCeleb{lesson: "A Lesson", track: "A Track", level: 7}
	a.flushHeld()
	a.fx.items = nil
	a.achieve(progress.Achievements[:1])
	a.toast("EASTER EGG", "\U000F0AAF", "easter egg found (1/30)", "+5 xp", a.sty.magenta)
	a.advance(time.Second)
	a.fx.items = nil
	check("done banner+toast")
	settle(t, a)
	a.openReview()
	check("review empty")
	for _, kind := range []string{"quiz", "type"} {
		l, i := findStep(t, kind)
		a.st.Cards[lesson.CardID(l, i)] = &progress.Card{Box: 1, Due: "2000-01-01"}
	}
	a.openReview()
	check("review card")
	a.rv.grade(a, false)
	a.fx.items = nil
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
	a.openTrophies()
	check("trophies")
	a.tv.focus = 1
	check("trophies stats")
	a.openOptions()
	check("options")
}

func TestFrameContrastAllThemes(t *testing.T) {
	for name, f := range themeFiles(t) {
		t.Run(name, func(t *testing.T) {
			t.Setenv("OMALEARN_THEME", f)
			contrastTour(t, name, 120, 40)
		})
	}
}

// secondary text keeps its higher minimum
func TestSubtleAllThemes(t *testing.T) {
	for name, f := range themeFiles(t) {
		t.Setenv("OMALEARN_THEME", f)
		p := theme.Load()
		s := newStyles(p)
		if c := theme.Contrast(hexColor(s.subtle), p.Background); c < theme.MinSubtle-0.01 {
			t.Errorf("%s: subtle text %.2f", name, c)
		}
	}
}

// small and band sizes (plain-text banners, the home logo band) on a few themes
func TestFrameContrastSmall(t *testing.T) {
	files := themeFiles(t)
	for _, name := range []string{"inline-latte", "tokyo-night", "gruvbox-light"} {
		f, ok := files[name]
		if !ok {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("OMALEARN_THEME", f)
			contrastTour(t, name, 60, 18)
			contrastTour(t, name, 80, 34)
		})
	}
}

// Footer notes: one Update's notes show together (achievements last); a
// later note replaces plain notes but never drops an unseen achievement.
func TestNoteQueue(t *testing.T) {
	a := newApp(t, 60, 18, func(st *progress.State) { st.Settings.Effects = false })
	a.seq++
	a.achieve(progress.Achievements[:3])
	a.flash("+10 xp")
	if !strings.HasPrefix(a.note, "+10 xp · achievement: ") {
		t.Fatalf("note %q", a.note)
	}
	if lipglossWidth(a.note) > 56 || a.noteShown == len(a.notes) {
		t.Fatalf("three achievements should not all fit in a 60-column footer: %q", a.note)
	}
	a.seq++
	a.flash("sandbox reset")
	if a.note != "sandbox reset · achievement: "+progress.Achievements[0].Title || len(a.notes) != 4 {
		t.Fatalf("achievements dropped by a later note: %q (%d queued)", a.note, len(a.notes))
	}
	var seen []string
	for i := 0; len(a.notes) > 0 && i < 10; i++ {
		seen = append(seen, a.note)
		a.Update(noteExpire{a.noteGen})
	}
	all := strings.Join(seen, " | ")
	for _, ach := range progress.Achievements[:3] {
		if !strings.Contains(all, "achievement: "+ach.Title) {
			t.Errorf("%s never shown: %s", ach.Title, all)
		}
	}
	if a.note != "" {
		t.Errorf("note left after the queue drained: %q", a.note)
	}
}

func lipglossWidth(s string) int { return xansi.StringWidth(s) }

// ── NITs ──────────────────────────────────────────────────────────

// NIT 1: in a wide lesson a toast covers the lesson panel, not the terminal.
func TestToastOverLessonPanel(t *testing.T) {
	a := newApp(t, 120, 40, nil)
	openDo(t, a)
	settle(t, a)
	before := strings.Split(plain(a.View().Content), "\n")
	a.toast("ACHIEVEMENT", "*", "Toast Title Here", "a description", a.sty.yellow)
	a.advance(time.Second)
	after := strings.Split(plain(a.View().Content), "\n")
	lw := a.ls.lw
	found := false
	for y := range after {
		if strings.Contains(after[y], "Toast Title Here") {
			found = true
		}
		if xansi.Cut(after[y], lw, 120) != xansi.Cut(before[y], lw, 120) {
			t.Fatalf("row %d: toast drawn over the terminal panel:\n%s", y, after[y])
		}
	}
	if !found {
		t.Fatal("toast not drawn")
	}
}

// NIT 2: the lesson footer offers only what the step's state allows.
func TestLessonFooterFollowsState(t *testing.T) {
	a := newApp(t, 200, 40, nil)
	foot := func() string { return plain(strings.Split(a.render(), "\n")[39]) }
	openDo(t, a)
	if f := foot(); !strings.Contains(f, "enter run") || !strings.Contains(f, "alt+a answer") {
		t.Fatalf("do footer: %q", f)
	}
	a.ls.solve(a)
	if f := foot(); !strings.Contains(f, "enter continue") || strings.Contains(f, "enter run") || strings.Contains(f, "answer") || strings.Contains(f, "hint") {
		t.Errorf("solved do footer: %q", f)
	}
	l, i := findStep(t, "quiz")
	a.openLesson(l)
	a.ls.enter(a, i)
	a.ls.solve(a)
	if f := foot(); !strings.Contains(f, "enter continue") || strings.Contains(f, "pick") {
		t.Errorf("solved quiz footer: %q", f)
	}
	l, i = findStep(t, "explore")
	a.openLesson(l)
	a.ls.enter(a, i)
	a.Update(exploreDoneMsg{step: i, out: "x"})
	if f := foot(); strings.Contains(f, "alt+h") || strings.Contains(f, "alt+a") {
		t.Errorf("explore footer offers a hint/answer it hasn't: %q", f)
	}
}

// NIT 3: one key-hint separator on every screen and at every width.
func TestOneKeySeparator(t *testing.T) {
	for _, w := range []int{60, 100, 200} {
		a := newApp(t, w, 30, nil)
		foots := func(name string) {
			t.Helper()
			f := plain(strings.Split(a.render(), "\n")[29])
			if strings.Contains(f, "•") {
				t.Errorf("%d cols %s: footer %q", w, name, f)
			}
		}
		foots("home")
		openDo(t, a)
		foots("lesson")
		a.flash("+10 xp")
		foots("lesson with note")
		a.openReview()
		foots("review")
		a.openArcade()
		foots("arcade")
		a.openTrophies()
		foots("trophies")
		a.openOptions()
		foots("options")
	}
}

// NIT 4: a wrong quiz pick gets a line that fits a quiz (no spelling,
// error messages or hints it doesn't have).
func TestQuizWrongLine(t *testing.T) {
	l, i := findStep(t, "quiz")
	for seed := int64(0); seed < 200; seed++ {
		line := strings.ToLower(wrongLine(&l.Steps[i], seed))
		for _, bad := range []string{"spell", "space", "error", "hint", "terminal"} {
			if strings.Contains(line, bad) {
				t.Fatalf("quiz wrong line %q", line)
			}
		}
	}
	a := newApp(t, 120, 40, nil)
	a.openLesson(l)
	a.ls.enter(a, i)
	for d, oi := range a.ls.order {
		if oi != l.Steps[i].Correct {
			a.Update(key(fmt.Sprint(d + 1)))
			break
		}
	}
	if a.ls.say == "" || strings.Contains(strings.ToLower(a.ls.say), "spell") {
		t.Errorf("quiz wrong pick said %q", a.ls.say)
	}
}

// NIT 5: a wrong review answer uses the review "miss" lines (the answer is
// shown; no hints or retries there).
func TestReviewMissLine(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	l, i := findStep(t, "quiz")
	for k := 0; k < 40; k++ {
		a.st.Cards[lesson.CardID(l, i)] = &progress.Card{Box: 1, Due: "2000-01-01"}
		a.openReview()
		a.rv.grade(a, false)
		low := strings.ToLower(a.rv.say)
		if strings.Contains(low, "hint") || strings.Contains(low, "try again") || strings.Contains(low, "error") {
			t.Fatalf("review miss said %q", a.rv.say)
		}
	}
}

// NIT 6: egg output already in the scrollback follows a live theme switch.
func TestEggFollowsTheme(t *testing.T) {
	dark, light := themes["dark"], themes["light"]
	t.Setenv("OMALEARN_THEME", dark)
	a := newApp(t, 100, 30, nil)
	openDo(t, a)
	typeText(a, "fortune")
	a.Update(key("enter"))
	darkHex := strings.TrimPrefix(readablePalette(theme.Load()).Yellow, "#")
	sgr := func(h string) string {
		r, _ := strconv.ParseUint(h[0:2], 16, 8)
		g, _ := strconv.ParseUint(h[2:4], 16, 8)
		b, _ := strconv.ParseUint(h[4:6], 16, 8)
		return fmt.Sprintf("%d;%d;%d", r, g, b)
	}
	if !strings.Contains(a.View().Content, sgr(darkHex)) {
		t.Skip("fortune card has no yellow in this version")
	}
	t.Setenv("OMALEARN_THEME", light)
	a.restyle()
	if strings.Contains(a.View().Content, sgr(darkHex)) {
		t.Error("egg output kept the old theme's colours after a theme switch")
	}
}

// NIT 7: a quit round or a token score is recorded without a NEW BEST
// banner, and the toast doesn't say "+0 xp".
func TestArcadeTokenScoreNoBanner(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	a.Update(key("a"))
	a.av.launch(a)
	a.av.game = &fakeGame{res: arcade.Result{Game: "sprint", Score: 9, Summary: "9 wpm"}}
	a.Update(key("x"))
	if a.st.BestScore("sprint") != 9 {
		t.Fatal("finished round not recorded")
	}
	if len(a.fx.banners) != 0 {
		t.Errorf("token score celebrated: %+v", a.fx.banners[0])
	}
	if len(a.fx.toasts) != 1 || strings.Contains(a.fx.toasts[0].title, "xp") || a.fx.toasts[0].head == "NEW BEST" {
		t.Errorf("toast: %+v", a.fx.toasts)
	}
}

// #verify-arcade-4 18a: esc after a scoring move earns nothing: no xp, no
// best, no play, no banner; the toast says the score wasn't kept.
func TestArcadeQuitEarnsNothing(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	a.Update(key("a"))
	xp, games := a.st.XP, a.st.Stat("games")
	for _, g := range []string{"sprint", "blitz", "pipeline", "rogue"} {
		a.av.launch(a)
		score := progress.GameGoals[g] // a goal-reaching score: worth xp and a banner if kept
		a.av.game = &fakeGame{res: arcade.Result{Game: g, Score: score, Summary: "quit", Quit: true}}
		a.fx.toasts, a.fx.banners = nil, nil
		a.Update(key("x"))
		if a.st.XP != xp || a.st.BestScore(g) != 0 || a.st.Stat("games") != games {
			t.Fatalf("%s quit kept: xp %d->%d best %d games %d", g, xp, a.st.XP, a.st.BestScore(g), a.st.Stat("games"))
		}
		if len(a.fx.banners) != 0 || len(a.fx.toasts) != 1 || !strings.Contains(a.fx.toasts[0].title, "not kept") {
			t.Errorf("%s: banners %d toasts %+v", g, len(a.fx.banners), a.fx.toasts)
		}
	}
	// the toast is whole at 60x18 with a 5-digit score
	s := newApp(t, 60, 18, nil)
	s.Update(key("a"))
	s.av.launch(s)
	s.av.game = &fakeGame{res: arcade.Result{Game: "rogue", Score: 13000, Summary: "quit", Quit: true}}
	s.Update(key("x"))
	at := time.Now()
	for range 30 {
		at = at.Add(frameDur)
		s.Update(animTick{at: at})
	}
	if f := squash(xansi.Strip(s.View().Content)); !strings.Contains(f, "quit · 13000 not kept") || !strings.Contains(f, "score and xp.") {
		t.Errorf("60x18 toast cut:\n%s", f)
	}
	// the same score from a finished round pays
	a.av.launch(a)
	a.av.game = &fakeGame{res: arcade.Result{Game: "sprint", Score: progress.GameGoals["sprint"], Summary: "done"}}
	a.Update(key("x"))
	if a.st.XP <= xp {
		t.Error("finished round earned nothing")
	}
}

// NIT 8: quiz choices render inline markdown (no literal backticks).
func TestQuizChoicesMarkdown(t *testing.T) {
	l, i := findStepWith(t, "quiz", func(s *lesson.Step) bool { return strings.Contains(strings.Join(s.Choices, ""), "`") })
	a := newApp(t, 120, 40, nil)
	a.openLesson(l)
	a.ls.enter(a, i)
	if f := plain(a.ls.rightPanel(a)); strings.Contains(f, "`") {
		t.Errorf("literal backticks in quiz choices:\n%s", f)
	}
	a.st.Cards[lesson.CardID(l, i)] = &progress.Card{Box: 1, Due: "2000-01-01"}
	a.openReview()
	for a.rv.l != l || a.rv.si != i {
		a.rv.i++
		a.rv.load(a)
	}
	if f := plain(a.render()); strings.Contains(f, "`") {
		t.Errorf("literal backticks in review choices")
	}
}

// NIT 9: the done-steps list keeps what's inside code spans.
func TestDoneListKeepsCode(t *testing.T) {
	if got, want := firstLine("Why quote the pattern in `find photos -name '*.jpg'`?"), "Why quote the pattern in find photos -name '*.jpg'?"; got != want {
		t.Errorf("firstLine = %q, want %q", got, want)
	}
	if got := firstLine("Run **ls** on *one* dir, keep snake_case and 2*3"); got != "Run ls on one dir, keep snake_case and 2*3" {
		t.Errorf("firstLine = %q", got)
	}
}

// NIT 10: the done screen's combo is this session's, not the all-time stat.
func TestDoneComboIsSession(t *testing.T) {
	a := newApp(t, 100, 30, func(st *progress.State) { st.Stats = map[string]int{"best_combo": 9} })
	l := a.cur.Tracks[0].Lessons[0]
	a.openLesson(l)
	a.ls.step = len(l.Steps) - 1
	a.ls.next(a)
	if f := plain(a.render()); strings.Contains(f, "x9") {
		t.Error("done screen shows the all-time best combo as this session's")
	}
}

// NIT 11: the lesson banner over the done box covers it edge to edge: no
// double border, no text fragments beside it.
func TestBannerCoversDoneBox(t *testing.T) {
	for _, sz := range [][2]int{{120, 40}, {70, 20}, {100, 30}} {
		a := newApp(t, sz[0], sz[1], nil)
		l := a.cur.Tracks[0].Lessons[0]
		a.openLesson(l)
		a.ls.step = len(l.Steps) - 1
		a.ls.next(a)
		a.celebrate("lesson", "LESSON COMPLETE", l.Title)
		a.fx.items = nil
		a.advance(time.Second)
		a.fx.items = nil
		for y, row := range strings.Split(plain(a.View().Content), "\n") {
			if strings.Contains(row, "││") {
				t.Errorf("%dx%d row %d: double border: %q", sz[0], sz[1], y, row)
			}
			tr := strings.TrimSpace(row)
			if strings.HasPrefix(tr, "│") && strings.Contains(row, "LESSON") {
				continue
			}
			if i := strings.Index(row, "│"); i > 0 && strings.TrimSpace(row[:i]) != "" && y > 0 && y < sz[1]-1 {
				t.Errorf("%dx%d row %d: text beside the box: %q", sz[0], sz[1], y, row)
			}
		}
	}
}

// NIT 13: on narrow screens track and lesson titles get the room.
func TestHomeNarrowTitles(t *testing.T) {
	for _, sz := range [][2]int{{60, 18}, {80, 24}} {
		a := newApp(t, sz[0], sz[1], nil)
		a.focusL = true
		f := plain(a.render())
		l := a.curTrack().Lessons[0]
		words := strings.Fields(l.Title)
		if !strings.Contains(f, strings.Join(words[:min(3, len(words))], " ")) {
			t.Errorf("%dx%d: lesson title %q cut short:\n%s", sz[0], sz[1], l.Title, f)
		}
		if sz[0] == 80 {
			cut := 0
			for _, tr := range a.cur.Tracks {
				if !strings.Contains(f, tr.Title) {
					cut++
				}
			}
			if cut > 2 {
				t.Errorf("80x24: %d track titles cut", cut)
			}
		}
	}
}

// NIT 14: wrapping never splits a flag from its command or a word at a hyphen.
func TestWrapKeepsFlags(t *testing.T) {
	got := wrap("use tail -f to follow (-r) and read-only files", 12)
	for _, l := range strings.Split(got, "\n") {
		if strings.HasSuffix(l, "-") || strings.HasPrefix(l, "-f") || strings.HasPrefix(l, "r)") {
			t.Errorf("bad break in %q", got)
		}
	}
	if !strings.Contains(got, "tail -f") || !strings.Contains(got, "(-r)") {
		t.Errorf("wrap = %q", got)
	}
	a := newApp(t, 100, 30, nil)
	out := plain(a.sty.md(a.renderer(24), "Press keys and then use `tail -f server.log` and `ls -la` to see more of it."))
	if !strings.Contains(out, "tail -f server.log") || !strings.Contains(out, "ls -la") {
		t.Errorf("markdown split a code span:\n%s", out)
	}
}

// NIT 15: reopening a started lesson greets with where you are, not idle talk.
func TestResumeGreeting(t *testing.T) {
	l, _ := findStep(t, "do")
	a := newApp(t, 120, 40, func(st *progress.State) { st.Done[l.ID] = []bool{true, true} })
	a.openLesson(l)
	if !strings.Contains(a.ls.say, "Welcome back") || !strings.Contains(a.ls.say, "step 3") {
		t.Errorf("resume line %q", a.ls.say)
	}
}

// NIT 16: the first-run greeting isn't cut at 80x24.
func TestFirstRunGreetingFits(t *testing.T) {
	a := newApp(t, 80, 24, nil)
	a.greet = "Hi, I'm Oma. I live in this terminal. The rent is very reasonable."
	// Words only: Oma's art sits beside the bubble's wrapped lines.
	var words []string
	for _, w := range strings.Fields(squash(a.render())) {
		if strings.ContainsFunc(w, unicode.IsLetter) {
			words = append(words, w)
		}
	}
	if f := strings.Join(words, " "); !strings.Contains(f, "The rent is very reasonable.") {
		t.Errorf("greeting cut:\n%s", plain(a.render()))
	}
}

// NIT 17: a card whose step no longer exists isn't "due".
func TestStaleCardNotDue(t *testing.T) {
	a := newApp(t, 100, 30, func(st *progress.State) {
		st.Cards["basics-01-navigate#99"] = &progress.Card{Box: 1, Due: "2000-01-01"}
	})
	if f := plain(a.render()); strings.Contains(f, "due") {
		t.Errorf("stale card shown as due:\n%s", strings.Split(f, "\n")[0])
	}
	l, i := findStep(t, "quiz")
	a.st.Cards[lesson.CardID(l, i)] = &progress.Card{Box: 1, Due: "2000-01-01"}
	a.openReview()
	a.rv.i = len(a.rv.ids)
	a.rv.load(a)
	if f := plain(a.render()); !strings.Contains(f, "1 card still due") {
		t.Errorf("review done: %s", squash(f))
	}
}

// NIT 18: the Options panel title has its icon.
func TestOptionsTitleIcon(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	a.openOptions()
	if f := plain(a.render()); strings.Contains(f, "─  Options") || !strings.Contains(f, " Options ") {
		t.Errorf("options title: %q", strings.Split(f, "\n")[strings.Index(f, "Options")/101])
	}
}

type pingMsg struct{}

type countingGame struct {
	fakeGame
	msgs int
}

func (g *countingGame) Update(msg tea.Msg) tea.Cmd {
	if _, ok := msg.(pingMsg); ok {
		g.msgs++
	}
	return g.fakeGame.Update(msg)
}

// NIT 19/20: below the minimum size a game pauses (its messages wait) and
// keys don't act on the hidden screen.
func TestTooSmallPausesAndIgnoresKeys(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	a.Update(key("a"))
	a.av.launch(a)
	g := &countingGame{}
	a.av.game = g
	a.Update(pingMsg{})
	a.Update(tea.WindowSizeMsg{Width: 50, Height: 15})
	a.Update(pingMsg{})
	a.Update(key("x"))
	if g.msgs != 1 || g.done {
		t.Fatalf("game ran while too small: msgs %d done %v", g.msgs, g.done)
	}
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if g.msgs != 2 {
		t.Fatalf("held message not replayed: %d", g.msgs)
	}
	b := newApp(t, 50, 15, nil)
	b.Update(key("a"))
	if b.scr != scrHome {
		t.Fatal("a key acted on the hidden home screen")
	}
	if !quits(b.update(ctrlC)) {
		t.Fatal("ctrl+c must still quit while too small")
	}
}

// NIT 21: the daily challenge stays put while steps get done during the day.
func TestDailyStaysPut(t *testing.T) {
	complete := func(st *progress.State) {
		for _, tr := range curriculum(t).Tracks {
			for _, l := range tr.Lessons {
				for i := range l.Steps {
					st.CompleteStep(l.ID, i, len(l.Steps), 1, "")
				}
			}
		}
	}
	all := newApp(t, 80, 24, complete)
	gl, gi, _ := all.dailyStep() // the pick once everything is done
	var fl *lesson.Lesson
	fi := -1
	for _, tr := range curriculum(t).Tracks {
		for _, l := range tr.Lessons {
			for i := range l.Steps {
				if k := l.Steps[i].Kind; fi < 0 && (k == "quiz" || k == "do") && (l != gl || i != gi) {
					fl, fi = l, i
				}
			}
		}
	}
	a := newApp(t, 80, 24, func(st *progress.State) { st.CompleteStep(fl.ID, fi, len(fl.Steps), 1, "") })
	if l, i, _ := a.dailyStep(); l != fl || i != fi {
		t.Fatalf("daily %s %d, want %s %d", l.ID, i, fl.ID, fi)
	}
	complete(a.st)
	if l, i, _ := a.dailyStep(); l != fl || i != fi {
		t.Errorf("daily moved to %s step %d after more steps were done", l.ID, i+1)
	}
	// and across a restart the same day (same cache dir)
	b := New(curriculum(t), a.st, Config{Version: "test", Intro: "off"})
	b.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if l, i, _ := b.dailyStep(); l != fl || i != fi {
		t.Errorf("daily moved to %s step %d after a restart", l.ID, i+1)
	}
}

// NIT 23: a broken streak isn't "no streak yet"; its best lives on Trophies.
func TestBrokenStreakText(t *testing.T) {
	a := newApp(t, 120, 40, func(st *progress.State) { st.Best, st.Streak, st.LastActive = 9, 3, "2001-01-01" })
	if f := plain(a.render()); strings.Contains(f, "no streak yet") {
		t.Errorf("home streak text: %s", squash(f))
	}
	a.openTrophies()
	if f := squash(a.render()); !strings.Contains(f, "best 9") {
		t.Errorf("trophies streak text: %s", f)
	}
}

// NIT 24: the resize note wraps instead of being cut.
func TestTooSmallNoteWraps(t *testing.T) {
	a := newApp(t, 20, 6, nil)
	if f := squash(a.View().Content); !strings.Contains(f, "(now 20×6)") {
		t.Errorf("resize note cut: %q", f)
	}
}
