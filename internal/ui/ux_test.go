package ui

// The lesson screen redesign (one card per step, the Briefing, the Guide,
// the feedback strip and the honest enter): its guarantees, driven like a
// learner through Update and View.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
	"github.com/josephkim-arch/omalearn/v2/internal/sandbox"
	"github.com/josephkim-arch/omalearn/v2/internal/sound"
)

// hasButton: the card's button reads "<key> label".
func hasButton(a *App, k, label string) bool {
	return strings.Contains(plain(a.render()), " "+k+"  "+label)
}

// openStep opens lesson l on step i, ready (sandbox prepared, output in).
func openStep(a *App, l *lesson.Lesson, i int) {
	a.openLesson(l)
	a.ls.enter(a, i)
	a.Update(prepDoneMsg{step: i})
	a.Update(exploreDoneMsg{step: i, out: strings.Repeat("some output line\n", 40)})
}

// pickQuiz presses the digit of the right (or a wrong, not yet picked)
// choice.
func pickQuiz(a *App, right bool) {
	st := a.ls.cur()
	for d, oi := range a.ls.order {
		if (oi == st.Correct) == right && !a.ls.isQuizWrong(d) {
			a.Update(key(fmt.Sprint(d + 1)))
			return
		}
	}
}

// answerType types text into a type step and checks it.
func answerType(a *App, text string) {
	a.ls.input.SetValue(text)
	a.Update(key("enter"))
}

// promptWords: the first words of the step's task are on screen.
func promptWords(a *App) bool {
	nospace := func(s string) string { return strings.Join(strings.Fields(s), "") }
	words := strings.Fields(plainInline(firstLine(a.ls.cur().Prompt)))
	return strings.Contains(nospace(squash(a.render())), nospace(strings.Join(words[:min(3, len(words))], " ")))
}

// buttonRow is the card's button row, plain.
func buttonRow(a *App) string {
	rows := strings.Split(plain(a.render()), "\n")
	r := a.ls.cardRect
	y := r[1] + a.ls.cardBtn
	if r[3] < 3 || y < 0 || y >= len(rows) {
		return ""
	}
	return xansi.Cut(rows[y], r[0], r[0]+r[2])
}

// inputRow is the screen row of the step's input line (its prompt, then
// what's typed or the placeholder; -1: not in view). frame is plain.
func inputRow(a *App, frame string) int {
	want := strings.TrimSpace(plain(a.ls.input.View()))
	for y, row := range strings.Split(frame, "\n") {
		for _, seg := range strings.Split(row, "│") {
			seg = strings.TrimSpace(strings.TrimPrefix(seg, "▌"))
			if seg == want || a.ls.cur().Kind == "type" && strings.HasPrefix(seg, want) {
				return y
			}
		}
	}
	return -1
}

// Every step of every lesson, in each state, at small and boundary sizes:
// exactly w×h with no line wider, the task, the input line and the button
// in view, and "esc home" in the footer.
func TestLessonSweep(t *testing.T) {
	// sizes either side of every layout break: width 80/84/110/180/200, height 22/24/29/30/34
	sizes := [][3]int{{60, 18, 1}, {79, 18, 1}, {80, 24, 1}, {83, 24, 1}, {84, 24, 1},
		{109, 18, 1}, {110, 18, 1}, {120, 28, 1}, {120, 29, 1}, {120, 30, 1}, {120, 40, 1},
		{80, 21, 1}, {80, 23, 1}, {110, 29, 1}, {110, 30, 1}, {100, 33, 1}, {100, 34, 1},
		{180, 50, 1}, {60, 18, 0}, {120, 40, 0}, {200, 60, 0}} // 0: mascot and effects off
	if testing.Short() {
		sizes = sizes[:3]
	}
	for _, sz := range sizes {
		w, h, oma := sz[0], sz[1], sz[2] == 1
		for _, tr := range curriculum(t).Tracks {
			for _, l := range tr.Lessons {
				a := newApp(t, w, h, func(st *progress.State) {
					st.Settings.Mascot, st.Settings.Effects = oma, oma
				})
				a.openLesson(l)
				check := func(i int, state string) {
					t.Helper()
					name := fmt.Sprintf("%dx%d oma=%v %s step %d %s", w, h, oma, l.ID, i+1, state)
					frame := a.render()
					checkFrame(t, name, frame, w, h, false)
					f := plain(frame)
					if !promptWords(a) && l.Steps[i].Kind != "read" {
						t.Errorf("%s: task not in view:\n%s", name, f)
					}
					if b := buttonRow(a); !strings.Contains(b, "enter  ") {
						t.Errorf("%s: no button on the button row %q:\n%s", name, b, f)
					}
					if k := l.Steps[i].Kind; (k == "do" || k == "type") && inputRow(a, f) < 0 {
						t.Errorf("%s: input line %q not in view:\n%s", name, plain(a.ls.input.View()), f)
					}
					// a long note (stacked achievements with effects off) may
					// hold the whole footer for its 2.5 s, as on every screen
					if !strings.HasSuffix(footKeys(a), "esc home") && !(a.noteActive() && footKeys(a) == strings.TrimSpace(a.note)) {
						t.Errorf("%s: footer %q", name, footerOf(a))
					}
				}
				for i := range l.Steps {
					a.ls.enter(a, i)
					a.Update(prepDoneMsg{step: i})
					a.Update(exploreDoneMsg{step: i, out: strings.Repeat("some output line\n", 40)})
					check(i, "open")
					st := a.ls.cur()
					switch st.Kind {
					case "quiz":
						pickQuiz(a, false)
						pickQuiz(a, false)
						check(i, "wrong twice")
					case "type":
						answerType(a, "nope")
						check(i, "wrong")
					case "do":
						a.Update(runDoneMsg{res: sandbox.Result{Command: st.Answer, Code: 1}})
						check(i, "wrong")
					}
					a.ls.showHint, a.ls.showAnswer = true, true
					check(i, "hint+answer")
					a.ls.solve(a)
					check(i, "solved")
				}
			}
		}
	}
}

// 1. The question stays in view after solving every quiz and type step.
func TestQuestionStaysAfterSolve(t *testing.T) {
	for _, sz := range [][2]int{{60, 18}, {80, 24}} {
		for _, tr := range curriculum(t).Tracks {
			for _, l := range tr.Lessons {
				a := newApp(t, sz[0], sz[1], nil)
				for i, st := range l.Steps {
					if st.Kind != "quiz" && st.Kind != "type" {
						continue
					}
					openStep(a, l, i)
					if st.Kind == "quiz" {
						pickQuiz(a, true)
					} else {
						answerType(a, st.Answer)
					}
					if !a.ls.solved {
						t.Fatalf("%s step %d: not solved by its answer", l.ID, i+1)
					}
					if !stepVisible(a) {
						t.Errorf("%dx%d %s step %d (%s): question gone after solving:\n%s", sz[0], sz[1], l.ID, i+1, st.Kind, plain(a.render()))
					}
				}
			}
		}
	}
}

// footKeys is the footer's key hints, without the note at its right.
func footKeys(a *App) string {
	return strings.TrimSpace(regexp.MustCompile(`\s{2,}`).Split(strings.TrimSpace(footerOf(a)), 2)[0])
}

// 2. "esc home" stays in the lesson footer at 60×18 in every state, and
// the Guide keeps "esc back".
func TestEscHomeAt60x18(t *testing.T) {
	var a *App
	want := func(name, suffix string) {
		t.Helper()
		if f := footKeys(a); !strings.HasSuffix(f, suffix) {
			t.Errorf("%s: footer %q", name, footerOf(a))
		}
	}
	for _, kind := range []string{"do", "type", "quiz", "explore"} {
		a = newApp(t, 60, 18, nil)
		l, i := findStepWith(t, kind, func(s *lesson.Step) bool { return s.Hint != "" || (kind != "do" && kind != "type") })
		openStep(a, l, i)
		want(kind, "esc home")
		a.Update(key("alt+g"))
		want(kind+" Guide", "esc back")
		a.Update(key("alt+g"))
		switch kind {
		case "do":
			typeText(a, "ls")
			a.Update(key("enter"))
			want("do running", "esc home")
			a.Update(runDoneMsg{res: sandbox.Result{Command: "ls", Code: 2}})
			want("do wrong", "esc home")
			a.Update(key("alt+h"))
			want("do hint", "esc home")
		case "type":
			answerType(a, "nope")
			want("type wrong", "esc home")
		case "quiz":
			pickQuiz(a, false)
			want("quiz wrong", "esc home")
		}
		a.ls.solve(a)
		want(kind+" solved", "esc home")
	}
}

// 3. No hint cue on steps without a hint: quizzes and hintless type steps
// offer the answer instead, and nothing auto-reveals.
func TestNoHintCueWithoutHint(t *testing.T) {
	noHint := func(s *lesson.Step) bool { return strings.TrimSpace(s.Hint) == "" }
	tested := 0
	for _, kind := range []string{"quiz", "type"} {
		l, i, ok := stepWhere(t, kind, noHint)
		if !ok {
			continue
		}
		tested++
		for _, sz := range [][2]int{{60, 18}, {120, 40}} {
			a := newApp(t, sz[0], sz[1], nil)
			openStep(a, l, i)
			for k := range 2 {
				if kind == "quiz" {
					pickQuiz(a, false)
				} else {
					answerType(a, fmt.Sprintf("nope%d", k+1))
				}
			}
			f := plain(a.render())
			if a.ls.showHint || strings.Contains(f, "hint") || strings.Contains(f, "Hint") || strings.Contains(footerOf(a), "alt+h") {
				t.Errorf("%dx%d %s %s step %d (no hint) offers one:\n%s", sz[0], sz[1], kind, l.ID, i+1, f)
			}
			if !strings.Contains(squash(f), "alt+a shows the answer") {
				t.Errorf("%dx%d %s: no answer cue after two misses:\n%s", sz[0], sz[1], kind, f)
			}
		}
	}
	if tested < 2 {
		t.Fatalf("found %d hintless quiz/type steps, want 2", tested)
	}
	// a type step with a hint: the cue offers it, and the second miss shows it
	l, i := findStepWith(t, "type", func(s *lesson.Step) bool { return !noHint(s) })
	a := newApp(t, 80, 24, nil)
	openStep(a, l, i)
	answerType(a, "nope")
	if f := squash(a.render()); !strings.Contains(f, "alt+h shows a hint") || !strings.Contains(f, `Not quite: "nope"`) {
		t.Errorf("type wrong cue:\n%s", plain(a.render()))
	}
	// Identical resubmission keeps feedback visible without double-counting a miss.
	answerType(a, "nope")
	if a.ls.tries != 1 || a.ls.showHint {
		t.Errorf("identical resubmission double-counted: tries=%d showHint=%v", a.ls.tries, a.ls.showHint)
	}
	answerType(a, "wrong2")
	if !a.ls.showHint || !strings.Contains(plain(a.render()), "Hint") {
		t.Errorf("second distinct miss did not show the hint:\n%s", plain(a.render()))
	}
}

// 4. The button says what enter does, in every state.
func TestButtonMatchesEnter(t *testing.T) {
	a := newApp(t, 80, 24, nil)
	step := func(name string, k, label string, then func()) {
		t.Helper()
		if !hasButton(a, k, label) {
			t.Fatalf("%s: want button %q %q:\n%s", name, k, label, plain(a.render()))
		}
		then()
	}
	// Opening a fresh lesson lands directly on step 1 (no Briefing gate) with its inline concept note.
	l := a.cur.Lesson("basics-01-navigate")
	a.openLesson(l)
	a.Update(prepDoneMsg{step: 0})
	if a.ls.step != 0 {
		t.Fatalf("fresh lesson did not open on step 1: step=%d", a.ls.step)
	}
	if !strings.Contains(plain(a.render()), "/home/learner") {
		t.Errorf("step 1 inline concept note missing:\n%s", plain(a.render()))
	}
	// quiz: Check picks the highlighted row, then Continue
	ql, qi := findStep(t, "quiz")
	openStep(a, ql, qi)
	for d, oi := range a.ls.order {
		if oi == ql.Steps[qi].Correct {
			a.ls.quizSel = d
		}
	}
	step("quiz", "enter", "Check", func() { a.Update(key("enter")) })
	step("quiz solved", "enter", "Continue", func() {
		if !a.ls.solved {
			t.Fatal("quiz: Check did not pick")
		}
		a.Update(key("enter"))
		if a.ls.step != qi+1 {
			t.Fatal("quiz: Continue did not continue")
		}
	})
	// type: Check, then Continue
	tl, ti := findStep(t, "type")
	openStep(a, tl, ti)
	step("type", "enter", "Check", func() { answerType(a, tl.Steps[ti].Answer) })
	step("type solved", "enter", "Continue", func() {
		a.Update(key("enter"))
		if a.ls.step != ti+1 {
			t.Fatal("type: Continue did not continue")
		}
	})
	// explore: running (enter waits), then explanation shows beside output and one Continue advances
	el, ei, _ := stepWhere(t, "explore", func(s *lesson.Step) bool { return strings.TrimSpace(s.Explain) != "" })
	a.openLesson(el)
	a.ls.enter(a, ei)
	a.Update(prepDoneMsg{step: ei})
	if !a.ls.busy || !strings.Contains(plain(a.render()), " running │") {
		t.Fatalf("explore while running:\n%s", plain(a.render()))
	}
	a.Update(key("enter"))
	if a.ls.solved {
		t.Fatal("enter acted while the button said running")
	}
	a.Update(exploreDoneMsg{step: ei, out: "out"})
	step("explore", "enter", "Continue", func() {
		a.Update(key("enter"))
		if a.ls.step != ei+1 || !a.st.StepDone(el.ID, ei) {
			t.Fatal("explore: Continue did not complete and advance")
		}
	})
	// do: Run, Stop while running, Continue on an empty line, Run with text
	openDo(t, a)
	di := a.ls.step
	step("do", "enter", "Run", func() {
		typeText(a, "ls")
		a.Update(key("enter"))
	})
	step("do running", "ctrl+c", "Stop", func() {
		a.update(ctrlC)
		a.Update(runDoneMsg{res: sandbox.Result{Command: "ls", Code: 130}})
	})
	a.ls.solve(a)
	step("do solved", "enter", "Continue", func() {
		f := plain(a.render())
		if strings.Contains(buttonRow(a), "(empty line)") {
			t.Errorf("solved do: unexpected (empty line) in button row: %q", buttonRow(a))
		}
		if !strings.Contains(f, "enter continues · or type another command") {
			t.Errorf("solved do: missing enter continues placeholder:\n%s", f)
		}
	})
	typeText(a, "pwd")
	step("do solved with text", "enter", "Run", func() {
		a.Update(key("enter"))
		if !a.ls.running || a.ls.step != di {
			t.Fatal("solved do with text: enter did not run it")
		}
		a.Update(runDoneMsg{res: sandbox.Result{Command: "pwd", Output: "/home/learner\n"}})
	})
	step("do solved again", "enter", "Continue", func() {
		a.Update(key("enter"))
		if a.ls.step != di+1 {
			t.Fatal("solved do: enter on an empty line did not continue")
		}
	})
	// daily: Back home
	b := newApp(t, 80, 24, func(st *progress.State) { st.CompleteStep(ql.ID, qi, len(ql.Steps), 0, "") })
	b.Update(key("d"))
	b.Update(prepDoneMsg{step: b.ls.step})
	if !strings.Contains(plain(b.render()), "Daily challenge · 1 step") || strings.Contains(plain(b.render()), "bonus xp") || !strings.Contains(plain(b.render()), "Daily challenge ›") {
		t.Fatalf("daily opening:\n%s", plain(b.render()))
	}
	pickQuiz(b, true)
	if !hasButton(b, "enter", "Back home") {
		t.Fatalf("daily solved:\n%s", plain(b.render()))
	}
	settle(t, b) // the daily banner takes the first key
	b.Update(key("enter"))
	if b.scr != scrHome {
		t.Fatal("daily: Back home did not go home")
	}
	// a finished lesson reopens directly on step 1 (no Briefing gate)
	c := newApp(t, 80, 24, func(st *progress.State) {
		for i := range l.Steps {
			st.CompleteStep(l.ID, i, len(l.Steps), 0, "")
		}
	})
	c.openLesson(l)
	c.Update(prepDoneMsg{step: 0})
	if c.ls.step != 0 {
		t.Fatalf("replay did not land on step 1: step=%d", c.ls.step)
	}
}

// 5. A practice command that runs fine (or explores with an unrelated failing
// command) gets a check-aware / diagnosed neutral note: no wrong try, no combo
// break. A failing attempt at the step's command IS a wrong try.
func TestNeutralNoteKeepsCombo(t *testing.T) {
	for _, w := range []int{60, 120} {
		a := newApp(t, w, 24, nil)
		openDo(t, a)
		a.combo = 4
		typeText(a, "true")
		a.Update(key("enter"))
		a.Update(runDoneMsg{res: sandbox.Result{Command: "true"}})
		rf := plain(a.render())
		if f := squash(rf); !strings.Contains(f, "Command produced no output") {
			t.Errorf("%d cols: no check-aware neutral note:\n%s", w, rf)
		}
		if !strings.Contains(rf, "\U000F0336 ") || strings.Contains(rf, "▌ • ") {
			t.Errorf("%d cols: diagnostic strip missing semantic lightbulb lead:\n%s", w, rf)
		}
		if a.combo != 4 || a.ls.missed[a.ls.step] || a.st.Stat("wrong") != 0 {
			t.Errorf("%d cols: exit 0 counted as wrong (combo %d)", w, a.combo)
		}
		// Exploratory non-zero command (unrelated to task answer `pwd`): forgiven!
		a.Update(runDoneMsg{res: sandbox.Result{Command: "ls nope", Output: "ls: cannot access 'nope': No such file or directory\n", Code: 2}})
		if f := squash(a.render()); !strings.Contains(f, "No such file or directory") {
			t.Errorf("%d cols: exploratory error not diagnosed:\n%s", w, plain(a.render()))
		}
		if a.combo != 4 || a.ls.missed[a.ls.step] || a.st.Stat("wrong") != 0 {
			t.Errorf("%d cols: exploratory command broke combo (combo %d, wrong %d)", w, a.combo, a.st.Stat("wrong"))
		}
		// Attempted command failing (matches task answer head `pwd`): wrong try!
		a.Update(runDoneMsg{res: sandbox.Result{Command: "pwd --bad", Output: "pwd: unrecognized option '--bad'\n", Code: 1}})
		if f := squash(a.render()); !strings.Contains(f, "Invalid option") || a.combo != 0 || a.st.Stat("wrong") != 1 {
			t.Errorf("%d cols: attempted wrong try (combo %d, wrong %d):\n%s", w, a.combo, a.st.Stat("wrong"), plain(a.render()))
		}
	}
}

// 6. ctrl+c with the Guide open stops the running command; alt+g or esc
// closes the Guide and gives the shell its focus and typed text back.
func TestGuideCtrlCAndRestore(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	openDo(t, a)
	v := a.ls
	typeText(a, "sleep 9")
	a.Update(key("enter"))
	if !v.running {
		t.Fatal("not running")
	}
	a.Update(key("alt+g"))
	if v.guide == 0 || !strings.Contains(plain(a.render()), "Guide") {
		t.Fatal("alt+g did not open the Guide while running")
	}
	if f := footKeys(a); !strings.HasPrefix(f, "ctrl+c stop") || !strings.HasSuffix(f, "esc back") {
		t.Errorf("Guide footer while running: %q", f)
	}
	if cmd := a.update(ctrlC); quits(cmd) || !v.cancelled {
		t.Fatal("ctrl+c in the Guide did not cancel the command")
	}
	a.Update(runDoneMsg{res: sandbox.Result{Command: "sleep 9", Code: 130}})
	if v.running || v.guide == 0 {
		t.Fatalf("after the cancel: running %v guide %d", v.running, v.guide)
	}
	a.Update(key("alt+g"))
	if v.guide != 0 || !v.input.Focused() {
		t.Fatal("alt+g did not close the Guide")
	}
	for _, closeKey := range []string{"alt+g", "esc", "f6"} {
		typeText(a, "ls -la")
		a.Update(key("alt+g"))
		if v.input.Focused() {
			t.Fatal("the input keeps focus under the Guide")
		}
		typeText(a, "xyz") // goes to the Guide, not the shell
		a.Update(key(closeKey))
		if v.guide != 0 || !v.input.Focused() || v.input.Value() != "ls -la" {
			t.Fatalf("%s: guide %d focused %v input %q", closeKey, v.guide, v.input.Focused(), v.input.Value())
		}
		v.input.SetValue("")
	}
	if a.scr != scrLesson {
		t.Fatal("esc in the Guide left the lesson")
	}
}

// The Guide: tabs by tab/shift+tab/←→/digits, opens on Briefing on demand,
// a Steps tab that jumps (none in a daily challenge).
func TestGuideTabs(t *testing.T) {
	a := newApp(t, 80, 24, nil)
	l := a.cur.Lesson("basics-01-navigate")
	a.openLesson(l)
	a.Update(prepDoneMsg{step: 0})
	a.Update(key("alt+g"))
	if a.ls.guideTab() != "Briefing" || !strings.Contains(plain(a.render()), "esc back to step 1") {
		t.Errorf("from a step the Guide opens on %s", a.ls.guideTab())
	}
	for _, k := range []string{"tab", "right", "shift+tab", "left", "3"} {
		before := a.ls.guide
		a.Update(key(k))
		if a.ls.guide == before {
			t.Errorf("%s did not switch tabs", k)
		}
	}
	if a.ls.guideTab() != "Steps" {
		t.Fatalf("3 → %s", a.ls.guideTab())
	}
	a.Update(key("down"))
	a.Update(key("down"))
	a.Update(key("enter"))
	if a.ls.guide != 0 || a.ls.step != 2 {
		t.Fatalf("Steps enter: guide %d step %d", a.ls.guide, a.ls.step+1)
	}
	for _, tab := range []string{"1", "2", "3", "4"} {
		a.Update(key("alt+g"))
		a.Update(key(tab))
		checkFrame(t, "guide tab "+tab, a.render(), 80, 24, false)
		a.Update(key("esc"))
	}
	// alt+p on step 1 stays on step 1.
	a.ls.enter(a, 0)
	a.Update(prepDoneMsg{step: 0})
	a.Update(key("alt+p"))
	if a.ls.step != 0 {
		t.Fatalf("alt+p on step 1: step=%d, want 0", a.ls.step)
	}
	// daily: no Steps tab
	ql, qi := findStep(t, "quiz")
	b := newApp(t, 80, 24, func(st *progress.State) { st.CompleteStep(ql.ID, qi, len(ql.Steps), 5, "") })
	b.Update(key("d"))
	b.Update(key("alt+g"))
	for range 5 {
		if b.ls.guideTab() == "Steps" {
			t.Fatal("daily Guide has a Steps tab")
		}
		b.Update(key("tab"))
	}
	b.Update(key("4"))
	if b.ls.guide > 3 {
		t.Error("digit 4 opened a tab a daily Guide doesn't have")
	}
	b.Update(key("3"))
	if f := plain(b.render()); b.ls.guideTab() != "Keys" || strings.Contains(f, "alt+n") || strings.Contains(f, "alt+p") {
		t.Errorf("daily Guide Keys lists step keys that do nothing:\n%s", f)
	}
}

// alt+←→ are word motion while typing, not step jumps.
func TestAltArrowsTypeInShell(t *testing.T) {
	a := newApp(t, 80, 24, nil)
	openDo(t, a)
	i := a.ls.step
	typeText(a, "echo one two")
	a.Update(key("alt+left"))
	if a.ls.step != i || a.ls.input.Value() != "echo one two" || a.ls.input.Position() != len("echo one ") {
		t.Errorf("alt+left: step %d value %q pos %d", a.ls.step, a.ls.input.Value(), a.ls.input.Position())
	}
	a.Update(key("alt+n"))
	if a.ls.step != i+1 {
		t.Error("alt+n did not move on")
	}
}

// The Briefing and the Guide keep the frame contract at every size.
func TestBriefingGuideDimensions(t *testing.T) {
	for _, sz := range append(sizes, [2]int{110, 18}, [2]int{79, 18}) {
		a := newApp(t, sz[0], sz[1], nil)
		a.openLesson(a.cur.Lesson("hyprland-04-config"))
		checkFrame(t, fmt.Sprintf("%dx%d briefing", sz[0], sz[1]), a.render(), sz[0], sz[1], false)
		for _, tab := range []string{"1", "2", "3", "4"} {
			a.Update(key("alt+g"))
			a.Update(key(tab))
			a.Update(key("pgdown"))
			checkFrame(t, fmt.Sprintf("%dx%d guide %s", sz[0], sz[1], tab), a.render(), sz[0], sz[1], false)
			a.Update(key("esc"))
		}
		a.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
	}
}

// pgdn and pgup page by the scrolled zone's visible rows less one: every
// line of a long explanation comes into view at 60×18.
func TestPageReachesEveryLine(t *testing.T) {
	// No real step overflows any more, so stretch one's explanation.
	l, i := findStep(t, "do")
	old := l.Steps[i].Explain
	l.Steps[i].Explain = strings.Repeat("One more sentence about this command and what it prints. ", 12)
	t.Cleanup(func() { l.Steps[i].Explain = old })
	a := newApp(t, 60, 18, nil)
	openStep(a, a.cur.Lesson(l.ID), i)
	v := a.ls
	v.l.Steps[i].Explain = l.Steps[i].Explain
	v.solve(a)
	a.render()
	if v.stripMax < 2 || v.stripVis < 1 {
		t.Fatalf("long explanation does not scroll: max=%d vis=%d\n%s", v.stripMax, v.stripVis, plain(a.render()))
	}
	var want []string
	for _, x := range a.prose(cardW(60)-6, v.cur().Explain, "explain") {
		if x = strings.TrimSpace(plain(x)); x != "" {
			want = append(want, x)
		}
	}
	for _, dir := range []string{"pgdown", "pgup"} {
		seen := plain(a.render())
		for range v.stripMax + 2 {
			prev := v.stripOff
			a.Update(key(dir))
			if d := v.stripOff - prev; d > v.stripVis || -d > v.stripVis {
				t.Fatalf("%s moved %d rows past a %d-row window", dir, d, v.stripVis)
			}
			seen += plain(a.render())
		}
		for _, x := range want {
			if !strings.Contains(seen, x) {
				t.Errorf("%s never shows %q", dir, x)
			}
		}
	}
	if v.stripOff != 0 {
		t.Errorf("pgup did not return to the top (offset %d)", v.stripOff)
	}
}

// A daily challenge's practice step: once solved, an empty line goes home
// and a typed line runs, and the button says which.
func TestDailyDoButton(t *testing.T) {
	dl, di := findStep(t, "do")
	a := newApp(t, 80, 24, func(st *progress.State) { st.CompleteStep(dl.ID, di, len(dl.Steps), 5, "") })
	a.Update(key("d"))
	a.Update(prepDoneMsg{step: a.ls.step})
	if a.ls.daily < 0 || a.ls.cur().Kind != "do" {
		t.Fatalf("daily opened on %s (daily %d)", a.ls.cur().Kind, a.ls.daily)
	}
	a.ls.solve(a)
	settle(t, a) // the daily banner takes the first key
	if !hasButton(a, "enter", "Back home") || strings.Contains(buttonRow(a), "(empty line)") {
		t.Fatalf("daily solved, empty line: %q", buttonRow(a))
	}
	if !strings.Contains(plain(a.render()), "enter goes home · or type another command") {
		t.Fatalf("daily solved: missing enter goes home placeholder:\n%s", plain(a.render()))
	}
	typeText(a, "ls")
	if !hasButton(a, "enter", "Run") || strings.Contains(plain(a.render()), "Back home") {
		t.Fatalf("daily solved, typed line: %q", buttonRow(a))
	}
	a.Update(key("enter"))
	if !a.ls.running || a.scr != scrLesson {
		t.Fatal("daily solved: enter on a typed line did not run it")
	}
	a.Update(runDoneMsg{res: sandbox.Result{Command: "ls"}})
	if !hasButton(a, "enter", "Back home") {
		t.Fatalf("daily after the run: %q", buttonRow(a))
	}
	a.Update(key("enter"))
	if a.scr != scrHome {
		t.Fatal("daily: Back home did not go home")
	}
}

// A wrong quiz pick is crossed out for good: the cursor moves on to a
// choice still in play, a crossed-out row can't be picked (or penalised)
// again, and every cross stays after the solve.
func TestQuizWrongPicks(t *testing.T) {
	l, i, ok := stepWhere(t, "quiz", func(s *lesson.Step) bool { return len(s.Choices) >= 3 })
	if !ok {
		t.Fatal("no quiz with 3+ choices")
	}
	a := newApp(t, 100, 34, nil)
	openStep(a, l, i)
	v := a.ls
	st := v.cur()
	n := len(st.Choices)
	right := 0
	for d, oi := range v.order {
		if oi == st.Correct {
			right = d
		}
	}
	w := (right + 1) % n // a wrong row
	a.Update(key(strconv.Itoa(w + 1)))
	if v.quizSel == w || v.isQuizWrong(v.quizSel) || v.tries != 1 {
		t.Fatalf("after a wrong pick the cursor is on row %d (picked %d, tries %d)", v.quizSel+1, w+1, v.tries)
	}
	f := plain(a.render())
	if !strings.Contains(f, fmt.Sprintf("›  %d  ", v.quizSel+1)) || strings.Count(f, "✗  ") != 1 {
		t.Fatalf("after a wrong pick: no cursor on row %d or no cross:\n%s", v.quizSel+1, f)
	}
	// Re-pressing the crossed-out digit is ignored, and up/down skip crossed-out rows.
	a.Update(key(strconv.Itoa(w + 1)))
	for range n + 1 {
		a.Update(key("up"))
		if v.quizSel == w {
			t.Fatalf("up landed on crossed-out row %d", w+1)
		}
	}
	for range n + 1 {
		a.Update(key("down"))
		if v.quizSel == w {
			t.Fatalf("down landed on crossed-out row %d", w+1)
		}
	}
	// Even if quizSel were placed on a crossed-out row, enter stays a no-op.
	v.quizSel = w
	if f := plain(a.render()); !strings.Contains(f, "›  ✗  ") {
		t.Fatalf("cursor on a crossed-out row: not drawn:\n%s", f)
	}
	a.Update(key("enter"))
	if v.tries != 1 || a.st.Stat("wrong") != 1 || v.solved {
		t.Fatalf("a crossed-out row was picked again: tries %d, wrong %d", v.tries, a.st.Stat("wrong"))
	}

	// enter pressed blindly walks the live choices: each miss counted once
	b := newApp(t, 100, 34, nil)
	openStep(b, l, i)
	v = b.ls
	for d, oi := range v.order {
		if oi != st.Correct {
			v.quizSel = d
			break
		}
	}
	for range n {
		if v.solved {
			break
		}
		b.Update(key("enter"))
	}
	if !v.solved || v.tries != len(v.quizWrong) || b.st.Stat("wrong") != v.tries || v.tries > n-1 {
		t.Fatalf("blind enter: solved %v, tries %d, crossed %d, wrong %d", v.solved, v.tries, len(v.quizWrong), b.st.Stat("wrong"))
	}
	if f := plain(b.render()); strings.Count(f, "✗") != v.tries || !strings.Contains(f, "✓") {
		t.Errorf("solved: want %d crosses kept:\n%s", v.tries, f)
	}
}

// A toast hides nothing that matters on a lesson: not the header, progress
// rail, question, input line or button.
func TestToastKeepsCardClear(t *testing.T) {
	cases := []struct {
		kind   string
		w, h   int
		solved bool
	}{
		{"do", 80, 24, false}, {"do", 80, 24, true}, {"do", 60, 18, false},
		{"type", 80, 24, false}, {"explore", 120, 36, false}, {"quiz", 120, 36, false},
		{"quiz", 80, 24, false}, {"do", 120, 36, false},
		{"quiz", 180, 50, false}, {"do", 175, 40, false}, {"do", 174, 40, false}, {"do", 120, 30, false},
	}
	for _, c := range cases {
		name := fmt.Sprintf("%s %dx%d solved=%v", c.kind, c.w, c.h, c.solved)
		a := newApp(t, c.w, c.h, nil)
		l, i := findStep(t, c.kind)
		if c.kind == "do" {
			l, i = a.cur.Lesson("git-01-first-repo"), 0
		}
		openStep(a, l, i)
		if c.solved {
			a.ls.solve(a)
		}
		settle(t, a)
		beforeF := plain(a.View().Content)
		before := strings.Split(beforeF, "\n")
		a.toast("EASTER EGG", "*", "Toast Title Here", "a description long enough to wrap onto a second line", a.sty.yellow)
		a.advance(time.Second)
		after := strings.Split(plain(a.View().Content), "\n")
		if !strings.Contains(strings.Join(after, "\n"), "Toast Title Here") {
			t.Errorf("%s: toast not drawn", name)
			continue
		}
		r := a.ls.cardRect
		keep := map[int]string{a.fx.head[1]: "header", a.fx.foot[1]: "footer", a.ls.railY: "progress rail", r[1] + a.ls.cardBtn: "button row"}
		if y := inputRow(a, beforeF); y >= 0 && (c.kind == "do" || c.kind == "type") {
			keep[y] = "input line"
		}
		iw := r[2] - 4
		qs := 0
		for _, q := range a.prose(iw, a.ls.cur().Prompt, "task") {
			q = strings.TrimSpace(plain(q))
			for y := 2; y < len(before) && q != ""; y++ {
				if strings.Contains(before[y], q) {
					keep[y] = "question"
					qs++
					break
				}
			}
		}
		if qs == 0 {
			t.Errorf("%s: no question row found:\n%s", name, beforeF)
		}
		for y, what := range keep {
			if y < 0 || y >= len(after) {
				continue
			}
			bRow, aRow := before[y], after[y]
			if y != 0 {
				// Compare card columns only: a right-margin toast shares rows with the rail & question.
				bRow = xansi.Cut(bRow, r[0], r[0]+r[2])
				aRow = xansi.Cut(aRow, r[0], r[0]+r[2])
			}
			if aRow != bRow {
				t.Errorf("%s: toast covers the %s (row %d):\n%s", name, what, y, strings.Join(after, "\n"))
			}
		}
	}
}

// While the sandbox is prepared (or the explore command runs) the footer
// lists only the keys that work then.
func TestBusyFooter(t *testing.T) {
	want := "alt+g guide · esc home"
	for _, kind := range []string{"do", "explore"} {
		a := newApp(t, 120, 30, nil)
		l, i := findStep(t, kind)
		a.openLesson(l)
		a.ls.enter(a, i)
		if !a.ls.busy {
			t.Fatalf("%s: not busy on entering", kind)
		}
		if f := footKeys(a); f != want {
			t.Errorf("%s busy footer: %q, want %q", kind, f, want)
		}
	}
}

// fgs is the foreground of each visible glyph of one line drawn alone ("":
// the terminal's default).
func fgs(line string) []string {
	var out []string
	fg := ""
	for rest := line; rest != ""; {
		loc := sgrRe.FindStringSubmatchIndex(rest)
		text := rest
		if loc != nil {
			text = rest[:loc[0]]
		}
		for _, r := range text {
			if r != ' ' {
				out = append(out, fg)
			}
		}
		if loc == nil {
			break
		}
		ps := strings.Split(rest[loc[2]:loc[3]], ";")
		rest = rest[loc[1]:]
		for k := 0; k < len(ps); k++ {
			switch ps[k] {
			case "", "0", "39":
				fg = ""
			case "38":
				if k+4 < len(ps) && ps[k+1] == "2" {
					var c [3]int
					for j := range c {
						c[j], _ = strconv.Atoi(ps[k+2+j])
					}
					fg = fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2])
					k += 4
				}
			case "48", "58":
				k += 4
			}
		}
	}
	return out
}

// Wrapped inline markdown keeps its style on every line (each line is drawn
// on its own inside a box), a code span broken across lines too.
func TestInlineWrapKeepsStyle(t *testing.T) {
	a := newApp(t, 80, 24, nil)
	s := a.sty
	green := hexColor(s.ok.GetForeground())
	out := s.inline("the right answer is a fairly long choice that wraps over several lines here", s.ok, 30)
	ls := lines(out)
	if len(ls) < 3 {
		t.Fatalf("did not wrap: %q", out)
	}
	for k, l := range ls {
		for _, fg := range fgs(l) {
			if fg != green {
				t.Fatalf("line %d %q: glyph in %q, want %s", k+1, xansi.Strip(l), fg, green)
			}
		}
	}
	out = s.inline("run `aaaaaaaaaa bbbbbbbbbb cccccccccc dddddddddd` then stop", s.ok, 30)
	ls = lines(out)
	if len(ls) < 2 {
		t.Fatalf("did not wrap: %q", out)
	}
	for k, l := range ls {
		for _, fg := range fgs(l) {
			if fg == "" {
				t.Fatalf("code line %d %q lost its style", k+1, xansi.Strip(l))
			}
		}
	}
}

// Opus 5.5 Compact At-a-Glance Stage guarantees: fixed top across steps and
// growth, 80-col width cap, rail aligned above card, natural compact height,
// capped growth with scroll, and per-step shell sizing.
func TestStageCompact(t *testing.T) {
	for _, sz := range [][2]int{{120, 36}, {180, 50}} {
		w, h := sz[0], sz[1]
		_, _, _, maxH := stage(w, h)
		// (a)(b)(d) Across all steps of a lesson, width == 80, top row constant,
		// rail sits at cardRect.y-1 with non-space cells within [x+1, x+cw-1).
		a := newApp(t, w, h, nil)
		l := a.cur.Lesson("basics-01-navigate")
		a.openLesson(l)
		wantY := -1
		for i := range l.Steps {
			a.ls.enter(a, i)
			a.Update(prepDoneMsg{step: i})
			a.Update(exploreDoneMsg{step: i, out: "line 1\nline 2\n"})
			frame := plain(a.View().Content)
			rows := strings.Split(frame, "\n")
			r := a.ls.cardRect
			if r[2] != stageW {
				t.Fatalf("%dx%d step %d: cardRect.w = %d, want %d", w, h, i+1, r[2], stageW)
			}
			if wantY < 0 {
				wantY = r[1]
			} else if r[1] != wantY {
				t.Fatalf("%dx%d step %d: cardRect.y = %d, want constant %d", w, h, i+1, r[1], wantY)
			}
			railRow := r[1] - 1
			if a.ls.railY != railRow {
				t.Fatalf("%dx%d step %d: railY = %d, want %d", w, h, i+1, a.ls.railY, railRow)
			}
			line := rows[railRow]
			leftPad := xansi.Cut(line, 0, r[0]+1)
			rightPad := xansi.Cut(line, r[0]+r[2]-1, w)
			if strings.TrimSpace(leftPad) != "" || strings.TrimSpace(rightPad) != "" {
				t.Errorf("%dx%d step %d: rail leaks outside [%d,%d): %q", w, h, i+1, r[0]+1, r[0]+r[2]-1, line)
			}
			if strings.TrimSpace(xansi.Cut(line, r[0]+1, r[0]+r[2]-1)) == "" {
				t.Errorf("%dx%d step %d: empty rail row", w, h, i+1)
			}
		}

		// (a)(c) Every kind fits width == 80; fresh do and quiz are <= 20 rows.
		for _, kind := range []string{"do", "quiz", "type", "explore"} {
			b := newApp(t, w, h, nil)
			kl, ki := findStep(t, kind)
			openStep(b, kl, ki)
			b.render()
			r := b.ls.cardRect
			if r[2] != stageW {
				t.Errorf("%dx%d %s: cardRect.w = %d, want %d", w, h, kind, r[2], stageW)
			}
			if (kind == "do" || kind == "quiz") && r[3] > 20 {
				t.Errorf("%dx%d fresh %s: card height = %d, want <= 20", w, h, kind, r[3])
			}
		}
		// The fresh basics-01-navigate do card is 20 rows at 120×36 (5 rows of
		// scrollback and padding) and stays 12 at 60×18.
		if w == 120 && h == 36 {
			f1 := newApp(t, 120, 36, nil)
			openStep(f1, f1.cur.Lesson("basics-01-navigate"), 0)
			pf := plain(f1.render())
			if f1.ls.cardRect[3] != 20 {
				t.Errorf("120x36 fresh do card height = %d, want 20:\n%s", f1.ls.cardRect[3], pf)
			}
			f60 := newApp(t, 60, 18, nil)
			openStep(f60, f60.cur.Lesson("basics-01-navigate"), 0)
			pf60 := plain(f60.render())
			if f60.ls.cardRect[3] != 12 {
				t.Errorf("60x18 fresh do card height = %d, want 12:\n%s", f60.ls.cardRect[3], pf60)
			}
		}

		// (e) After 30 runs with output: cardRect.h <= maxH, shellMax > 0,
		// shift+↑↓ scroll in footer, and cardRect.y unchanged.
		c := newApp(t, w, h, nil)
		dl := c.cur.Lesson("basics-01-navigate")
		openStep(c, dl, 0)
		c.render()
		freshY := c.ls.cardRect[1]
		for k := range 30 {
			c.Update(runDoneMsg{res: sandbox.Result{Command: fmt.Sprintf("echo %d", k), Output: "line a\nline b\n"}})
		}
		c.render()
		r := c.ls.cardRect
		if r[3] > maxH {
			t.Errorf("%dx%d after 30 runs: card height %d > maxH %d", w, h, r[3], maxH)
		}
		if c.ls.shellMax <= 0 {
			t.Errorf("%dx%d after 30 runs: shellMax = %d, want > 0", w, h, c.ls.shellMax)
		}
		if !strings.Contains(footerOf(c), "shift+↑↓ scroll") {
			t.Errorf("%dx%d with scrollback: footer missing shift+↑↓ scroll: %q", w, h, footerOf(c))
		}
		if r[1] != freshY {
			t.Errorf("%dx%d after 30 runs: card top moved from %d to %d", w, h, freshY, r[1])
		}

		// (f) Entering step 1 (a second do step) after step 0 had 30 runs opens
		// at the same compact height as a fresh step 1 (sized by stepRows, not
		// total scrollback).
		c.ls.enter(c, 1)
		c.Update(prepDoneMsg{step: 1})
		c.render()
		afterOutH := c.ls.cardRect[3]

		d := newApp(t, w, h, nil)
		openStep(d, dl, 1)
		d.render()
		freshStep1H := d.ls.cardRect[3]
		if afterOutH != freshStep1H {
			t.Errorf("%dx%d step 2 after step 1 output: height %d != fresh step 2 height %d", w, h, afterOutH, freshStep1H)
		}
	}

	// Guide uses the exact stage rectangle and keeps fixed height across all tabs.
	g := newApp(t, 120, 36, nil)
	openDo(t, g)
	g.render()
	stageX, railY := g.ls.cardRect[0], g.ls.railY
	g.Update(key("alt+g"))
	g.render()
	wantRect := g.ls.cardRect
	if wantRect[0] != stageX || wantRect[1] != railY || wantRect[2] != stageW {
		t.Fatalf("Guide rect %v, want x=%d y=%d w=%d", wantRect, stageX, railY, stageW)
	}
	for _, tab := range []string{"1", "2", "3", "4"} {
		g.Update(key(tab))
		g.render()
		if g.ls.cardRect != wantRect {
			t.Errorf("Guide tab %s rect %v != %v", tab, g.ls.cardRect, wantRect)
		}
	}

	// Arrow continuation (`→`) works on solved quiz and explore, and Done
	// respects ↑↓ aliases, back button labels, and returning to Cheat sheet.
	a := newApp(t, 100, 30, nil)
	ql, qi := findStep(t, "quiz")
	openStep(a, ql, qi)
	a.Update(key("right")) // unsolved quiz: must not advance
	if a.ls.step != qi {
		t.Fatal("right arrow advanced an unsolved quiz")
	}
	pickQuiz(a, true)
	if !strings.Contains(footerOf(a), "→ continue") {
		t.Errorf("solved quiz footer missing → continue: %q", footerOf(a))
	}
	a.Update(key("right"))
	if a.ls.step != qi+1 {
		t.Fatalf("right arrow did not advance solved quiz (step %d)", a.ls.step)
	}
	el, ei := findStep(t, "explore")
	openStep(a, el, ei)
	if !strings.Contains(footerOf(a), "→ continue") {
		t.Errorf("explore footer missing → continue: %q", footerOf(a))
	}
	a.Update(key("right"))
	if a.ls.step != ei+1 {
		t.Fatalf("right arrow did not advance explore (step %d)", a.ls.step)
	}

	// Done screen back labels + ↑↓ navigation + returning to Cheat sheet + crumb format.
	a.openLessonFrom(a.cur.Tracks[0].Lessons[0], false, scrTracks)
	a.ls.step = len(a.ls.l.Steps) - 1
	a.ls.next(a)
	doneFrame := plain(a.render())
	if !strings.Contains(doneFrame, "Tracks") {
		t.Errorf("Done opened from Tracks missing 'Tracks' button:\n%s", doneFrame)
	}
	wantDoneCrumb := a.ls.l.Track.Icon + " " + a.ls.l.Track.Title + " › " + a.ls.l.Title
	if row0 := headerOf(a); !strings.Contains(row0, wantDoneCrumb) {
		t.Errorf("Done header crumb = %q, want %q", row0, wantDoneCrumb)
	}
	a.openCheats()
	a.openLessonFrom(a.cur.Tracks[0].Lessons[0], false, scrCheats)
	a.ls.step = len(a.ls.l.Steps) - 1
	a.ls.next(a)
	if !strings.Contains(plain(a.render()), "Cheat sheet") {
		t.Errorf("Done opened from Cheat sheet missing 'Cheat sheet' button:\n%s", plain(a.render()))
	}
	a.Update(key("down"))
	if a.ls.doneSel != 1 {
		t.Errorf("down on Done did not move selection (sel=%d)", a.ls.doneSel)
	}
	a.Update(key("up"))
	if a.ls.doneSel != 0 {
		t.Errorf("up on Done did not move selection back (sel=%d)", a.ls.doneSel)
	}
	a.Update(key("esc"))
	if a.scr != scrCheats {
		t.Fatalf("esc from Done (lessonBack=scrCheats): scr=%v, want scrCheats", a.scr)
	}

	// Solved step at tight 60×18 drops reference note before shrinking strip
	// so short explanations fit whole without scrolling.
	tight := newApp(t, 60, 18, nil)
	tl, ti, ok := stepWhere(t, "do", func(s *lesson.Step) bool {
		return strings.TrimSpace(s.Note) != "" && len(s.Explain) > 40 && len(s.Explain) < 150
	})
	if ok {
		openStep(tight, tl, ti)
		tight.ls.solve(tight)
		tight.render()
		if tight.ls.stripMax != 0 {
			t.Errorf("60x18 solved %s step %d: stripMax=%d, want 0 (note should drop before strip shrinks):\n%s",
				tl.ID, ti+1, tight.ls.stripMax, plain(tight.render()))
		}
	}

	// Easter egg animation sets shellHW=shellCap (14 rows for anim at h>=22),
	// holds height after ending, and ctrl+l resets shellHW to 0.
	ea := newApp(t, 120, 36, nil)
	openDo(t, ea)
	ea.render()
	baseH := ea.ls.cardRect[3]
	typeText(ea, "sl")
	ea.Update(key("enter"))
	if ea.ls.egg == nil || ea.ls.shellHW != shellCap {
		t.Fatalf("sl egg: egg=%v shellHW=%d, want non-nil and %d", ea.ls.egg, ea.ls.shellHW, shellCap)
	}
	ea.render()
	eggH := ea.ls.cardRect[3]
	if eggH <= baseH {
		t.Errorf("sl egg did not expand card: eggH=%d baseH=%d", eggH, baseH)
	}
	ea.Update(key("x")) // end egg
	ea.render()
	if ea.ls.cardRect[3] != eggH {
		t.Errorf("card shrank after egg ended: %d != %d", ea.ls.cardRect[3], eggH)
	}
	ea.Update(tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl})
	ea.render()
	if ea.ls.shellHW != 0 || ea.ls.cardRect[3] != baseH {
		t.Errorf("ctrl+l did not reset compact height: shellHW=%d h=%d want 0, %d", ea.ls.shellHW, ea.ls.cardRect[3], baseH)
	}

	// Deterministic quiz shuffle: stable across resize, and actually shuffles
	// across distinct lesson sessions rather than staying fixed identity.
	sawShuffled := false
	for trial := range 16 {
		qa := newApp(t, 100, 30, nil)
		qa.fx.seed = int64(1000 + trial*97)
		openStep(qa, ql, qi)
		ord1 := append([]int(nil), qa.ls.order...)
		qa.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		if !slices.Equal(ord1, qa.ls.order) {
			t.Fatalf("quiz choice order changed across resize: %v -> %v", ord1, qa.ls.order)
		}
		for k, v := range ord1 {
			if k != v {
				sawShuffled = true
			}
		}
	}
	if !sawShuffled {
		t.Fatal("quiz choices were never shuffled across 16 seeds")
	}

	// Two failed attempts on a do step with a hint auto-reveal the hint, and
	// SFX cues fire for fbNeutral, alt+r reset, stepTo, Guide tabs/Steps jump.
	sa := New(curriculum(t), func() *progress.State {
		t.Setenv("XDG_STATE_HOME", t.TempDir())
		t.Setenv("XDG_CACHE_HOME", t.TempDir())
		return progress.Load()
	}(), Config{Version: "test", Intro: "off", RecordAudio: true})
	t.Cleanup(sa.Close)
	sa.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	openDo(t, sa)
	sa.sfx.ResetRecorded()
	sa.Update(runDoneMsg{res: sandbox.Result{Command: "true"}}) // fbNeutral -> CueTick
	if !slices.Contains(sa.sfx.Recorded(), sound.CueTick) {
		t.Errorf("fbNeutral missing CueTick: %v", sa.sfx.Recorded())
	}
	ans := sa.ls.cur().Answer
	sa.Update(runDoneMsg{res: sandbox.Result{Command: ans + " --bad", Output: "invalid option", Code: 1}})
	if sa.ls.showHint {
		t.Fatal("hint auto-revealed on first do attempt")
	}
	sa.Update(runDoneMsg{res: sandbox.Result{Command: ans + " --bad2", Output: "invalid option", Code: 1}})
	if !sa.ls.showHint {
		t.Fatal("hint did not auto-reveal on second do attempt")
	}
	sa.sfx.ResetRecorded()
	sa.Update(key("alt+r"))
	sa.Update(prepDoneMsg{step: sa.ls.step})
	if !slices.Contains(sa.sfx.Recorded(), sound.CueToggle) {
		t.Errorf("alt+r reset missing CueToggle: %v", sa.sfx.Recorded())
	}
	sa.sfx.ResetRecorded()
	sa.Update(key("alt+n"))
	sa.Update(prepDoneMsg{step: sa.ls.step})
	if !slices.Contains(sa.sfx.Recorded(), sound.CueTick) {
		t.Errorf("stepTo missing CueTick: %v", sa.sfx.Recorded())
	}
	sa.Update(key("alt+g"))
	sa.sfx.ResetRecorded()
	sa.Update(key("tab"))  // tab switch -> CueTick
	sa.Update(key("3"))    // Steps tab -> CueTick
	sa.Update(key("down")) // Steps cursor -> CueTick
	if !slices.Contains(sa.sfx.Recorded(), sound.CueTick) {
		t.Errorf("Guide nav missing CueTick: %v", sa.sfx.Recorded())
	}
	sa.sfx.ResetRecorded()
	sa.Update(key("enter")) // Jump to step -> CueOpen
	if !slices.Contains(sa.sfx.Recorded(), sound.CueOpen) {
		t.Errorf("Guide Steps jump missing CueOpen: %v", sa.sfx.Recorded())
	}

	// Daily challenge: isolated sandbox ("daily-"+id), grades due card, plays CueTrophy.
	dl, di := findStep(t, "quiz")
	card := lesson.CardID(dl, di)
	da := New(curriculum(t), func() *progress.State {
		t.Setenv("XDG_STATE_HOME", t.TempDir())
		t.Setenv("XDG_CACHE_HOME", t.TempDir())
		st := progress.Load()
		st.CompleteStep(dl.ID, di, len(dl.Steps), 0, card)
		st.Cards[card] = &progress.Card{Box: 1, Due: "2000-01-01"}
		return st
	}(), Config{Version: "test", Intro: "off", RecordAudio: true})
	t.Cleanup(da.Close)
	da.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	da.Update(key("d"))
	da.Update(prepDoneMsg{step: da.ls.step})
	if da.ls.box == nil || !strings.HasSuffix(da.ls.box.Root, "/daily-"+dl.ID) {
		t.Fatalf("daily sandbox root = %q, want suffix /daily-%s", da.ls.box.Root, dl.ID)
	}
	da.sfx.ResetRecorded()
	pickQuiz(da, true)
	if !slices.Contains(da.sfx.Recorded(), sound.CueTrophy) {
		t.Errorf("daily challenge win missing CueTrophy: %v", da.sfx.Recorded())
	}
	if da.st.Cards[card].Box != 2 || slices.Contains(da.st.Due(), card) {
		t.Errorf("daily challenge did not grade due review card: %+v", da.st.Cards[card])
	}
}

// Every prompt, note, and explanation that takes the inline path renders
// cleanly without raw markdown markers (** or ` or ]( ) or glamour's NBSP
// padding around code spans.
func TestProseInlineClean(t *testing.T) {
	a := newApp(t, 120, 36, nil)
	checked := 0
	for _, tr := range curriculum(t).Tracks {
		for _, l := range tr.Lessons {
			for i, st := range l.Steps {
				for _, tc := range []struct {
					tag, src string
				}{
					{"task", st.Prompt},
					{"note", st.Note},
					{"explain", st.Explain},
				} {
					trimmed := strings.TrimSpace(tc.src)
					if trimmed == "" || isBlockMD(trimmed) || (tc.tag == "explain" && strings.Contains(trimmed, "\n")) {
						continue
					}
					checked++
					out := plain(strings.Join(a.prose(76, tc.src, tc.tag), "\n"))
					for _, bad := range []string{"**", "`", "](", "\u00a0"} {
						if strings.Contains(out, bad) {
							t.Errorf("%s step %d %s: raw markdown/NBSP %q in prose output:\n%s", l.ID, i+1, tc.tag, bad, out)
						}
					}
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("no inline prose steps checked")
	}
}

// Table tests for isAttempt, diagnoseShellError, and diagnoseTypeMiss.
func TestDiagnoseHelpers(t *testing.T) {
	attemptCases := []struct {
		cmd, ans string
		want     bool
	}{
		{"pwd --bad", "pwd", true},
		{"ls nope", "pwd", false},
		{"sudo grep foo bar", "grep -rn foo .", true},
		{"FOO=1 command ls -z", "ls -la", true},
		{"cat file | grep miss", "grep foo file", true},
		{"cd ~/notes && git bogus", "cd ~/notes && git init", true},
		{"cat notes.txt", "git status", false},
		{"jq '.[] | select(.x)' bad.json", "jq -r '.[].class' clients.json", true},
		{"/usr/bin/mkdir -z foo", "mkdir -p foo/bar", true},
		{"false", "pwd", false},
	}
	for _, tc := range attemptCases {
		if got := isAttempt(tc.cmd, tc.ans); got != tc.want {
			t.Errorf("isAttempt(%q, %q) = %v, want %v", tc.cmd, tc.ans, got, tc.want)
		}
	}

	cmds := []lesson.Cmd{
		{Name: "grep"},
		{Name: "mkdir"},
		{Name: "git status"},
	}
	shellCases := []struct {
		name     string
		cmd, out string
		code     int
		wantSub  string
	}{
		{"typo suggestion", "grpe foo", "bash: line 1: grpe: command not found\n", 127, "Command 'grpe' not found — did you mean 'grep'?"},
		{"git typo", "gti status", "bash: line 1: gti: command not found\n", 127, "Command 'gti' not found — did you mean 'git'?"},
		{"unknown cmd", "foobarxyz", "bash: line 1: foobarxyz: command not found\n", 127, "Command 'foobarxyz' not found — check the spelling."},
		{"127 no such file", "./missing.sh", "bash: ./missing.sh: No such file or directory\n", 127, "No such file or directory — check the path with ls."},
		{"no such file", "cat nope.txt", "cat: nope.txt: No such file or directory\n", 1, "No such file or directory — check the path with ls."},
		{"permission denied", "./script.sh", "bash: ./script.sh: Permission denied\n", 126, "Permission denied — check file permissions or use ./ for scripts."},
		{"invalid option", "ls -Z", "ls: invalid option -- 'Z'\n", 2, "Invalid option — run 'ls --help' to check the flags."},
		{"unrecognized option", "grep --bogus a b", "grep: unrecognized option '--bogus'\n", 2, "Invalid option — run 'grep --help' to check the flags."},
		{"missing dest operand", "cp a", "cp: missing destination file operand after 'a'\n", 1, "Missing argument — check what path or value the command expects."},
		{"missing file operand", "mkdir", "mkdir: missing operand\n", 1, "Missing argument — check what path or value the command expects."},
		{"generic exit", "false", "", 1, "Command failed (exit 1). Check the output above and try again."},
	}
	for _, tc := range shellCases {
		if got := diagnoseShellError(tc.cmd, tc.out, tc.code, cmds); !strings.Contains(got, tc.wantSub) {
			t.Errorf("%s: diagnoseShellError = %q, want substring %q", tc.name, got, tc.wantSub)
		}
	}

	typeCases := []struct {
		exp, got, want string
	}{
		{"hyprctl activeworkspace", "hyprctl workspace", "Right command (hyprctl) — check the flags or arguments."},
		{"hyprctl activeworkspace", "hyprct activeworkspace", "Close — check the command spelling."},
		{"pacman -Qo /usr/bin/ls", "nope", `Not quite: "nope" isn't it. Edit it and try again.`},
		{"ls -la", "cd ..", `Not quite: "cd .." isn't it. Edit it and try again.`},
	}
	for _, tc := range typeCases {
		if got := diagnoseTypeMiss(tc.exp, tc.got); got != tc.want {
			t.Errorf("diagnoseTypeMiss(%q, %q) = %q, want %q", tc.exp, tc.got, got, tc.want)
		}
	}
}

// B2: prepDoneMsg and exploreDoneMsg carry view identity; stale messages from
// a left lesson view are dropped without touching the new view's state.
func TestStalePrepIgnored(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	lA := a.cur.Lesson("basics-01-navigate")
	lB := a.cur.Lesson("basics-02-files")
	a.openLesson(lA)
	vA := a.ls
	a.Update(key("esc"))

	a.openLesson(lB)
	vB := a.ls
	if !vB.prepping || !vB.busy {
		t.Fatalf("lesson B should be prepping on open: prepping=%v busy=%v", vB.prepping, vB.busy)
	}
	// Stale prepDoneMsg from vA on the same step index must be ignored.
	a.Update(prepDoneMsg{v: vA, step: 0, errs: []string{"boom from A"}})
	if !vB.prepping || !vB.busy || len(vB.entries) != 0 {
		t.Fatalf("stale prepDoneMsg mutated lesson B: prepping=%v busy=%v entries=%d", vB.prepping, vB.busy, len(vB.entries))
	}
	// Matching prepDoneMsg for vB clears prepping and busy.
	a.Update(prepDoneMsg{v: vB, step: 0})
	if vB.prepping || vB.busy {
		t.Fatalf("matching prepDoneMsg did not finish lesson B: prepping=%v busy=%v", vB.prepping, vB.busy)
	}

	// Same guard for exploreDoneMsg.
	el, ei := findStep(t, "explore")
	a.openLesson(el)
	a.ls.enter(a, ei)
	oldExp := a.ls
	a.Update(key("esc"))

	a.openLesson(el)
	a.ls.enter(a, ei)
	newExp := a.ls
	a.Update(prepDoneMsg{v: newExp, step: ei})
	if !newExp.exploring || !newExp.busy {
		t.Fatalf("explore should still be busy waiting for its output")
	}
	a.Update(exploreDoneMsg{v: oldExp, step: ei, out: "stale output from old view"})
	if !newExp.exploring || !newExp.busy || newExp.exploreOut != "" {
		t.Fatalf("stale exploreDoneMsg landed in new view: exploring=%v busy=%v out=%q", newExp.exploring, newExp.busy, newExp.exploreOut)
	}
	a.Update(exploreDoneMsg{v: newExp, step: ei, out: "fresh output"})
	if newExp.exploring || newExp.busy || newExp.exploreOut != "fresh output" {
		t.Fatalf("matching exploreDoneMsg did not apply: exploring=%v busy=%v out=%q", newExp.exploring, newExp.busy, newExp.exploreOut)
	}
}

// B9: at most one spinner tick chain is alive across prep+explore and startRun,
// and stale-generation spinTicks are dropped.
func TestSingleSpinChain(t *testing.T) {
	// Find an explore step preceded by a do step so enter() triggers BOTH prep and explore.
	var bothL *lesson.Lesson
	bothI := -1
	for _, tr := range curriculum(t).Tracks {
		for _, l := range tr.Lessons {
			hasDo := false
			for i, st := range l.Steps {
				if st.Kind == "do" {
					hasDo = true
				}
				if st.Kind == "explore" && hasDo {
					bothL, bothI = l, i
					break
				}
			}
			if bothL != nil {
				break
			}
		}
		if bothL != nil {
			break
		}
	}
	if bothL == nil {
		t.Fatal("no explore step preceded by a do step found in curriculum")
	}
	a := newApp(t, 100, 30, nil)
	a.openLesson(bothL)
	cmd := a.ls.enter(a, bothI)
	if !a.ls.prepping || !a.ls.exploring || !a.spinning {
		t.Fatalf("expected prepping+exploring+spinning: prep=%v exp=%v spin=%v", a.ls.prepping, a.ls.exploring, a.spinning)
	}
	// tea.Batch filters nil cmds: prepCmd + exploreCmd + ONE spinCmd = 3 (not 4).
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 3 {
		t.Fatalf("enter() on prep+explore produced %d batched cmds (ok=%v), want 3 (prep, explore, 1 spin)", len(batch), ok)
	}
	gen := a.spinGen
	if extra := a.startSpin(); extra != nil || a.spinGen != gen {
		t.Fatalf("startSpin while already spinning returned %v (gen %d -> %d), want nil", extra, gen, a.spinGen)
	}
	// Stale generation tick is dropped without bumping frame.
	f0 := a.frame
	if stale := a.update(spinTick{gen: gen + 99}); stale != nil || a.frame != f0 {
		t.Fatalf("stale spinTick was not dropped: cmd=%v frame=%d->%d", stale, f0, a.frame)
	}
	// Current generation tick advances frame and continues spinning while busy.
	if next := a.update(spinTick{gen: gen}); next == nil || a.frame != f0+1 {
		t.Fatalf("active spinTick did not continue: cmd=%v frame=%d->%d", next, f0, a.frame)
	}
	// Prep finishes first; explore is still running, so spinner stays alive.
	a.Update(prepDoneMsg{v: a.ls, step: bothI})
	if !a.ls.busy || !a.spinning {
		t.Fatalf("spinner stopped before explore finished: busy=%v spinning=%v", a.ls.busy, a.spinning)
	}
	// Explore finishes; spinner stops and old gen ticks are rejected.
	a.Update(exploreDoneMsg{v: a.ls, step: bothI, out: "ok"})
	if a.ls.busy || a.spinning {
		t.Fatalf("spinner still active after busy cleared: busy=%v spinning=%v", a.ls.busy, a.spinning)
	}
	if after := a.update(spinTick{gen: gen}); after != nil {
		t.Fatal("old generation spinTick kept ticking after busy ended")
	}

	// startRun also keeps at most one spin chain alive.
	openDo(t, a)
	typeText(a, "sleep 5")
	a.Update(key("enter"))
	runGen := a.spinGen
	if !a.spinning || a.startSpin() != nil {
		t.Fatal("startRun did not guard single spin chain")
	}
	a.Update(runDoneMsg{v: a.ls, res: sandbox.Result{Command: "sleep 5", Code: 0}})
	if a.spinning || a.update(spinTick{gen: runGen}) != nil {
		t.Fatal("runDoneMsg did not stop spinner chain")
	}
}

// B1 sandbox half: prepCmd resets cached sandboxes when the lesson signature
// changes (or on pre-signature 0.2.0 sandboxes) and preserves them on match.
func TestSandboxResetsOnLessonChange(t *testing.T) {
	if !sandbox.Available() {
		t.Skip("no bwrap")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	box, err := sandbox.Open("sig-test")
	if err != nil {
		t.Fatalf("sandbox.Open: %v", err)
	}
	l1 := &lesson.Lesson{
		ID: "sig-test",
		Steps: []lesson.Step{
			{Kind: "do", Setup: []string{"touch a.txt"}, Answer: "touch b.txt"},
			{Kind: "do", Setup: []string{"touch c.txt"}, Answer: "touch d.txt"},
			{Kind: "do", Setup: []string{"touch e.txt"}, Answer: "ls"},
		},
	}
	msg := prepCmd(nil, box, l1, 1, false)()
	pm, ok := msg.(prepDoneMsg)
	if !ok || len(pm.errs) != 0 {
		t.Fatalf("initial prep failed: %#v", msg)
	}
	if got := box.Get("sig"); got != lessonSig(l1) {
		t.Fatalf("sig = %q, want %q", got, lessonSig(l1))
	}
	// Plant a sentinel file; advancing to step 2 with the same lesson signature preserves it.
	sentinel := filepath.Join(box.HomeDir(), "sentinel.txt")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	prepCmd(nil, box, l1, 2, false)()
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("matching sig reset sandbox unexpectedly: %v", err)
	}

	// Changing a step's answer changes the signature and resets the sandbox.
	l2 := &lesson.Lesson{
		ID: "sig-test",
		Steps: []lesson.Step{
			{Kind: "do", Setup: []string{"touch a.txt"}, Answer: "touch changed.txt"},
			{Kind: "do", Setup: []string{"touch c.txt"}, Answer: "touch d.txt"},
			{Kind: "do", Setup: []string{"touch e.txt"}, Answer: "ls"},
		},
	}
	box.Set("applied", "0") // would not trigger applied >= i for step 1
	prepCmd(nil, box, l2, 1, false)()
	if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatalf("mismatched sig did not reset sandbox (sentinel stat err = %v)", err)
	}
	if got := box.Get("sig"); got != lessonSig(l2) {
		t.Fatalf("sig after reset = %q, want %q", got, lessonSig(l2))
	}

	// Pre-signature 0.2.0 cached sandbox (empty sig, applied >= 0) also resets.
	if err := os.WriteFile(sentinel, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	box.Set("sig", "")
	box.Set("applied", "0")
	prepCmd(nil, box, l2, 1, false)()
	if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatalf("pre-sig cached sandbox did not reset (sentinel stat err = %v)", err)
	}
	if got := box.Get("sig"); got != lessonSig(l2) {
		t.Fatalf("sig after pre-sig reset = %q, want %q", got, lessonSig(l2))
	}
}

// B3: lesson footer and Guide › Keys name the actual return screen (home,
// tracks, or cheat sheet) in idle, busy, and running states.
func TestLessonFooterNamesReturnScreen(t *testing.T) {
	l := curriculum(t).Lesson("basics-01-navigate")
	cases := []struct {
		back screen
		want string
	}{
		{scrHome, "esc home"},
		{scrTracks, "esc tracks"},
		{scrCheats, "esc cheat sheet"},
	}
	for _, tc := range cases {
		a := newApp(t, 100, 30, nil)
		if tc.back == scrCheats {
			a.openCheats()
		}
		a.openLessonFrom(l, false, tc.back)
		// Busy (prepping)
		if f := footKeys(a); !strings.HasSuffix(f, tc.want) {
			t.Errorf("back=%v busy footer %q does not end with %q", tc.back, f, tc.want)
		}
		// Ready
		a.Update(prepDoneMsg{step: 0})
		if f := footKeys(a); !strings.HasSuffix(f, tc.want) {
			t.Errorf("back=%v ready footer %q does not end with %q", tc.back, f, tc.want)
		}
		// Running
		typeText(a, "sleep 5")
		a.Update(key("enter"))
		if f := footKeys(a); !strings.HasSuffix(f, tc.want) {
			t.Errorf("back=%v running footer %q does not end with %q", tc.back, f, tc.want)
		}
		a.Update(runDoneMsg{v: a.ls, res: sandbox.Result{Command: "sleep 5", Code: 0}})
		// Guide › Keys names the same destination
		a.Update(key("alt+g"))
		a.Update(key("4"))
		wantGuide := "close the guide; else " + strings.TrimPrefix(tc.want, "esc ")
		if f := plain(a.render()); !strings.Contains(f, wantGuide) {
			t.Errorf("back=%v Guide Keys missing %q:\n%s", tc.back, wantGuide, f)
		}
	}
}

// B5a: a timeout on an unrelated command stays neutral (no miss, keeps combo,
// plays CueTick); a timeout on an attempt at the step's command IS a miss.
func TestTimeoutOnUnrelatedCommandIsNeutral(t *testing.T) {
	a := New(curriculum(t), func() *progress.State {
		t.Setenv("XDG_STATE_HOME", t.TempDir())
		t.Setenv("XDG_CACHE_HOME", t.TempDir())
		return progress.Load()
	}(), Config{Version: "test", Intro: "off", RecordAudio: true})
	t.Cleanup(a.Close)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	openDo(t, a)
	a.combo = 4
	a.sfx.ResetRecorded()

	// Unrelated command timeout (e.g., sleep 99 on a pwd step).
	a.Update(runDoneMsg{res: sandbox.Result{Command: "sleep 99", Code: 124, TimedOut: true}})
	if a.combo != 4 || a.ls.missed[a.ls.step] || a.st.Stat("wrong") != 0 {
		t.Fatalf("unrelated timeout penalized learner: combo=%d missed=%v wrong=%d", a.combo, a.ls.missed[a.ls.step], a.st.Stat("wrong"))
	}
	if a.ls.fb != fbTimeout || !slices.Contains(a.sfx.Recorded(), sound.CueTick) || slices.Contains(a.sfx.Recorded(), sound.CueWrong) {
		t.Fatalf("unrelated timeout feedback/sfx wrong: fb=%d cues=%v", a.ls.fb, a.sfx.Recorded())
	}

	// Attempt timeout (matches step answer head) breaks combo and records a miss.
	ans := a.ls.cur().Answer
	a.sfx.ResetRecorded()
	a.Update(runDoneMsg{res: sandbox.Result{Command: ans + " --hang", Code: 124, TimedOut: true}})
	if a.combo != 0 || !a.ls.missed[a.ls.step] || a.st.Stat("wrong") != 1 {
		t.Fatalf("attempt timeout did not mark miss: combo=%d missed=%v wrong=%d", a.combo, a.ls.missed[a.ls.step], a.st.Stat("wrong"))
	}
	if a.ls.fb != fbTimeout || !slices.Contains(a.sfx.Recorded(), sound.CueWrong) {
		t.Fatalf("attempt timeout feedback/sfx wrong: fb=%d cues=%v", a.ls.fb, a.sfx.Recorded())
	}
}

// B5b: two exit-0 failed attempts matching the answer auto-open the hint
// without breaking combo or marking missed; unrelated commands don't count.
func TestStallAutoHint(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	l, i := findStepWith(t, "do", func(s *lesson.Step) bool { return strings.TrimSpace(s.Hint) != "" })
	openStep(a, l, i)
	a.combo = 5
	ans := a.ls.cur().Answer

	// Unrelated exit-0 runs must not increment stalls or open the hint.
	a.Update(runDoneMsg{res: sandbox.Result{Command: "true", Code: 0}})
	a.Update(runDoneMsg{res: sandbox.Result{Command: "true", Code: 0}})
	if a.ls.stalls != 0 || a.ls.showHint {
		t.Fatalf("unrelated exit-0 incremented stalls=%d showHint=%v", a.ls.stalls, a.ls.showHint)
	}

	// First exit-0 failed attempt: stalls=1, hint still closed, combo intact.
	a.Update(runDoneMsg{res: sandbox.Result{Command: ans + " # try 1", Code: 0}})
	if a.ls.stalls != 1 || a.ls.showHint || a.combo != 5 || a.ls.missed[i] {
		t.Fatalf("first stall: stalls=%d showHint=%v combo=%d missed=%v", a.ls.stalls, a.ls.showHint, a.combo, a.ls.missed[i])
	}

	// Second exit-0 failed attempt: stalls=2, hint auto-opens, combo & missed stay clean!
	a.Update(runDoneMsg{res: sandbox.Result{Command: ans + " # try 2", Code: 0}})
	if a.ls.stalls != 2 || !a.ls.showHint || a.combo != 5 || a.ls.missed[i] || a.st.Stat("wrong") != 0 {
		t.Fatalf("second stall: stalls=%d showHint=%v combo=%d missed=%v wrong=%d",
			a.ls.stalls, a.ls.showHint, a.combo, a.ls.missed[i], a.st.Stat("wrong"))
	}

	// Solving resets stalls to 0.
	a.ls.solve(a)
	if a.ls.stalls != 0 {
		t.Fatalf("solve did not reset stalls: %d", a.ls.stalls)
	}
}

// B4h: closestCmd uses Optimal String Alignment (transposition = 1) with
// anagram > equal-length > lesson-order tie-breaking.
func TestClosestCmdTranspositions(t *testing.T) {
	// Adversarial ordering where non-anagram distance-1 peers appear first.
	adversarial := []lesson.Cmd{
		{Name: "ss"},
		{Name: "df"},
		{Name: "du"},
		{Name: "ps"},
		{Name: "wc"},
		{Name: "rm"},
		{Name: "mv"},
		{Name: "cd"},
		{Name: "cp"},
		{Name: "ls"},
		{Name: "cat"},
		{Name: "cut"},
	}
	want := map[string]string{
		"sl":  "ls",
		"dc":  "cd",
		"pc":  "cp",
		"vm":  "mv",
		"mr":  "rm",
		"cta": "cat",
	}
	for typo, exp := range want {
		if got := closestCmd(typo, adversarial); got != exp {
			t.Errorf("closestCmd(%q, adversarial) = %q, want %q", typo, got, exp)
		}
	}
	// Also test against the full curriculum command pool.
	var all []lesson.Cmd
	for _, c := range curriculum(t).AllCmds() {
		all = append(all, *c)
	}
	for typo, exp := range want {
		if got := closestCmd(typo, all); got != exp {
			t.Errorf("closestCmd(%q, all 174 cmds) = %q, want %q", typo, got, exp)
		}
	}
	// Reversed mv/rm order still resolves both transpositions via anagram tie-break.
	mvFirst := []lesson.Cmd{{Name: "mv"}, {Name: "rm"}}
	if got := closestCmd("mr", mvFirst); got != "rm" {
		t.Errorf("closestCmd(\"mr\", [mv, rm]) = %q, want \"rm\"", got)
	}
	if got := closestCmd("vm", mvFirst); got != "mv" {
		t.Errorf("closestCmd(\"vm\", [mv, rm]) = %q, want \"mv\"", got)
	}
	// Equal-length beats unequal-length when neither is an anagram.
	eqTie := []lesson.Cmd{{Name: "cat"}, {Name: "cd"}}
	if got := closestCmd("cx", eqTie); got != "cd" {
		t.Errorf("equal-length tie-break: closestCmd(\"cx\", [cat, cd]) = %q, want \"cd\"", got)
	}
	// Unrelated 2-letter input must not suggest a 2-letter command at distance 2.
	if got := closestCmd("xy", []lesson.Cmd{{Name: "ls"}, {Name: "cd"}}); got != "" {
		t.Errorf("closestCmd(\"xy\", [ls, cd]) = %q, want empty", got)
	}
}

// B4e: type steps detect missing sudo and unnecessary sudo without leaking sudo
// when the command itself is wrong.
func TestTypeMissWithoutSudo(t *testing.T) {
	cases := []struct {
		exp, got, want string
	}{
		{"sudo pacman -S htop", "pacman -S htop", "This command needs root privileges — try with sudo."},
		{"sudo systemctl restart nginx", "systemctl start nginx", "This command needs root privileges — try with sudo."},
		{"pacman -Qo /usr/bin/ls", "sudo pacman -Qo /usr/bin/ls", "No sudo needed for this command."},
		{"yay -S visual-studio-code-bin", "sudo yay -S visual-studio-code-bin", "No sudo needed for this command."},
		{"sudo pacman -S htop", "sudo pacman -R htop", "Right command (pacman) — check the flags or arguments."},
		{"sudo pacman -S htop", "apt install htop", `Not quite: "apt install htop" isn't it. Edit it and try again.`},
		{"ls -la", "sl -la", "Close — check the command spelling."},
	}
	for _, tc := range cases {
		if got := diagnoseTypeMiss(tc.exp, tc.got); got != tc.want {
			t.Errorf("diagnoseTypeMiss(%q, %q) = %q, want %q", tc.exp, tc.got, got, tc.want)
		}
	}
}

// B4f, B4g & B5c: exit-1 diagnostics (grep/diff/cmp/test), ./ script rule
// (extensions + files in sandbox cwd), and explore-head forgiveness in isAttempt.
func TestDiagnoseExit1AndDotSlash(t *testing.T) {
	cmds := []lesson.Cmd{{Name: "grep"}, {Name: "diff"}, {Name: "chmod"}}
	cases := []struct {
		name     string
		cmd, out string
		code     int
		want     string
	}{
		{"grep no match", "grep foo file.txt", "", 1, "No matching lines found (grep exits 1 when nothing matches)."},
		{"egrep no match", "egrep 'a|b' file.txt", "", 1, "No matching lines found (grep exits 1 when nothing matches)."},
		{"fgrep no match", "fgrep foo file.txt", "", 1, "No matching lines found (grep exits 1 when nothing matches)."},
		{"piped grep no match", "cat file.txt | grep foo", "", 1, "No matching lines found (grep exits 1 when nothing matches)."},
		{"diff differs", "diff a.txt b.txt", "1c1\n< a\n---\n> b\n", 1, "Files differ (exit 1) — check what the step asks for."},
		{"cmp differs", "cmp a.bin b.bin", "a.bin b.bin differ: byte 1, line 1\n", 1, "Files differ (exit 1) — check what the step asks for."},
		{"test false", "test -f nope.txt", "", 1, "Condition evaluated false (exit 1)."},
		{"bracket false", "[ -d nope ]", "", 1, "Condition evaluated false (exit 1)."},
		{"sh script 127", "hello.sh", "bash: line 1: hello.sh: command not found\n", 127, "To run a local script, prefix it with ./ (e.g. ./script.sh)."},
		{"py script 127", "tool.py", "bash: line 1: tool.py: command not found\n", 127, "To run a local script, prefix it with ./ (e.g. ./script.sh)."},
	}
	for _, tc := range cases {
		if got := diagnoseShellError(tc.cmd, tc.out, tc.code, cmds); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}

	// Extensionless local file in box cwd triggers the ./ script rule.
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	box, err := sandbox.Open("dotslash-test")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(box.HomeDir(), "mytool"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := diagnoseShellErrorIn(box, "mytool", "bash: line 1: mytool: command not found\n", 127, cmds)
	want := "To run a local script, prefix it with ./ (e.g. ./script.sh)."
	if got != want {
		t.Errorf("local extensionless script: got %q, want %q", got, want)
	}

	// B5c: isAttempt ignores explore heads when answer has non-explore heads,
	// but still treats them as attempts when answer is purely explore heads.
	attemptCases := []struct {
		cmd, ans string
		want     bool
	}{
		{"cat missing.txt", "cat log.txt | grep ERROR", false},
		{"ls nope", "ls | wc -l", false},
		{"cd ~/nope", "cd ~/notes && git init", false},
		{"echo hi", "echo hi | tr a-z A-Z", false},
		{"ls -z", "ls -la", true},
		{"cat missing.txt", "cat notes.txt", true},
		{"cd ~/nope", "cd ~/notes", true},
		{"cat file | grep miss", "cat file | grep foo", true},
	}
	for _, tc := range attemptCases {
		if got := isAttempt(tc.cmd, tc.ans); got != tc.want {
			t.Errorf("isAttempt(%q, %q) = %v, want %v", tc.cmd, tc.ans, got, tc.want)
		}
	}
}

// B10: shift+enter on step > 0 with empty input requires a second confirmation
// press within the footer-note window and disarms on any other key or expiry.
func TestRestartNeedsConfirm(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	l := a.cur.Lesson("basics-01-navigate")
	openStep(a, l, 2)

	// First press arms confirmation and shows footer note without restarting.
	a.Update(key("shift+enter"))
	if a.ls.step != 2 || !a.ls.confirmRestart {
		t.Fatalf("first shift+enter: step=%d confirmRestart=%v, want 2 true", a.ls.step, a.ls.confirmRestart)
	}
	if f := footerOf(a); !strings.Contains(f, "Press shift+enter again to restart lesson") {
		t.Fatalf("missing confirm footer note: %q", f)
	}

	// Any other key disarms confirmation.
	a.Update(key("a"))
	if a.ls.confirmRestart {
		t.Fatal("other key did not disarm confirmRestart")
	}
	a.ls.input.SetValue("")
	a.Update(key("shift+enter"))
	if a.ls.step != 2 || !a.ls.confirmRestart {
		t.Fatalf("re-arm after disarm: step=%d confirmRestart=%v, want 2 true", a.ls.step, a.ls.confirmRestart)
	}

	// Expired window disarms instead of restarting.
	a.ls.confirmRestartUntil = time.Now().Add(-time.Second)
	a.Update(key("shift+enter"))
	if a.ls.step != 2 || !a.ls.confirmRestart {
		t.Fatalf("expired shift+enter restarted instead of re-arming: step=%d confirmRestart=%v", a.ls.step, a.ls.confirmRestart)
	}

	// Second press within window restarts to step 0.
	a.Update(key("shift+enter"))
	if a.ls.step != 0 || a.ls.confirmRestart {
		t.Fatalf("second shift+enter did not restart: step=%d confirmRestart=%v", a.ls.step, a.ls.confirmRestart)
	}
}

// B8: leaving a lesson via esc clears a.held on every return path (Tracks,
// Cheats, Home) so no stale LESSON COMPLETE banner leaks onto Home later.
func TestNoHeldAfterLeave(t *testing.T) {
	for _, back := range []screen{scrTracks, scrCheats, scrHome} {
		a := New(curriculum(t), func() *progress.State {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			t.Setenv("XDG_CACHE_HOME", t.TempDir())
			st := progress.Load()
			l := curriculum(t).Lesson("basics-01-navigate")
			for i := 0; i < len(l.Steps)-1; i++ {
				st.CompleteStep(l.ID, i, len(l.Steps), 0, "")
			}
			return st
		}(), Config{Version: "test", Intro: "off", RecordAudio: true})
		t.Cleanup(a.Close)
		a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
		if back == scrCheats {
			a.openCheats()
		}
		l := a.cur.Lesson("basics-01-navigate")
		a.openLessonFrom(l, false, back)
		a.ls.enter(a, len(l.Steps)-1)
		a.Update(prepDoneMsg{step: len(l.Steps) - 1})
		a.ls.solve(a)
		if a.held == nil {
			t.Fatalf("back=%v: solving last step did not set a.held", back)
		}
		a.sfx.ResetRecorded()
		a.Update(key("esc"))
		if a.held != nil {
			t.Fatalf("back=%v: a.held still set after leave: %+v", back, a.held)
		}
		// Later visiting Review -> Home must not fire a stale lesson banner.
		a.fx.banners = nil
		a.openReview()
		a.sfx.ResetRecorded()
		a.enterHome()
		if len(a.fx.banners) != 0 || slices.Contains(a.sfx.Recorded(), sound.CueComplete) {
			t.Fatalf("back=%v: stale celebration leaked onto Home: banners=%d cues=%v", back, len(a.fx.banners), a.sfx.Recorded())
		}
	}
}

// D6 & B15: box.Cols tracks shellW, unsolved explore shows pgup/dn more when
// explanation overflows, solved type accepts ->/l/space/j/k, alt+r is do-only,
// interactive catches sudo vim/nano, commonPrefix slices runes, and SFX fires
// on Continue and ctrl+c cancel.
func TestLessonB15AndColsPlumbing(t *testing.T) {
	// D6: layout sets box.Cols = shellW and updates on resize.
	a := New(curriculum(t), func() *progress.State {
		t.Setenv("XDG_STATE_HOME", t.TempDir())
		t.Setenv("XDG_CACHE_HOME", t.TempDir())
		return progress.Load()
	}(), Config{Version: "test", Intro: "off", RecordAudio: true})
	t.Cleanup(a.Close)
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	openDo(t, a)
	if a.ls.box.Cols() != a.ls.shellW || a.ls.box.Cols() != 76 {
		t.Fatalf("100x30 box.Cols() = %d (shellW=%d), want 76", a.ls.box.Cols(), a.ls.shellW)
	}
	a.Update(tea.WindowSizeMsg{Width: 60, Height: 18})
	if a.ls.box.Cols() != a.ls.shellW || a.ls.box.Cols() != 54 {
		t.Fatalf("60x18 box.Cols() = %d (shellW=%d), want 54", a.ls.box.Cols(), a.ls.shellW)
	}
	a.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	// SFX on ctrl+c cancel (runDoneMsg after cancel) and Continue (next).
	typeText(a, "sleep 5")
	a.Update(key("enter"))
	a.sfx.ResetRecorded()
	a.update(ctrlC)
	a.Update(runDoneMsg{v: a.ls, res: sandbox.Result{Command: "sleep 5", Code: 130}})
	if !slices.Contains(a.sfx.Recorded(), sound.CueBack) {
		t.Errorf("ctrl+c cancel missing CueBack: %v", a.sfx.Recorded())
	}
	a.ls.solve(a)
	a.sfx.ResetRecorded()
	a.Update(key("enter")) // Continue to next step
	if !slices.Contains(a.sfx.Recorded(), sound.CueTick) {
		t.Errorf("Continue to next step missing CueTick: %v", a.sfx.Recorded())
	}

	// Solved type step accepts ->, l, space to advance and j/k to scroll strip.
	tl, ti := findStep(t, "type")
	for _, adv := range []string{"right", "l", "space"} {
		openStep(a, tl, ti)
		answerType(a, tl.Steps[ti].Answer)
		if !strings.Contains(footerOf(a), "→ continue") {
			t.Errorf("solved type footer missing → continue: %q", footerOf(a))
		}
		a.Update(key("j"))
		a.Update(key("k"))
		a.Update(key(adv))
		if a.ls.step != ti+1 {
			t.Errorf("solved type %q did not advance (step=%d, want %d)", adv, a.ls.step, ti+1)
		}
	}

	// Unsolved explore with overflowing explanation emits pgup/dn more in footer.
	el, ei := findStep(t, "explore")
	longExpLesson := *el
	longExpLesson.Steps = append([]lesson.Step(nil), el.Steps...)
	longExpLesson.Steps[ei].Explain = strings.Repeat("Detailed explanation sentence that overflows a compact card. ", 12)
	b := newApp(t, 60, 18, nil)
	openStep(b, &longExpLesson, ei)
	b.render()
	if b.ls.stripMax <= 0 {
		t.Fatalf("expected unsolved explore stripMax > 0 at 60x18, got %d", b.ls.stripMax)
	}
	if !strings.Contains(footerOf(b), "pgup/dn more") {
		t.Errorf("unsolved explore with stripMax=%d missing pgup/dn more: %q", b.ls.stripMax, footerOf(b))
	}

	// alt+r is a no-op on non-do steps (quiz, type, explore).
	for _, kind := range []string{"quiz", "type", "explore"} {
		kl, ki := findStep(t, kind)
		openStep(a, kl, ki)
		a.sfx.ResetRecorded()
		a.Update(key("alt+r"))
		if slices.Contains(a.sfx.Recorded(), sound.CueToggle) {
			t.Errorf("alt+r fired on %s step", kind)
		}
	}

	// isInteractiveCmd matches sudo vim/nano/etc. without blocking non-interactive args.
	for _, yes := range []string{"vim", "sudo vim", "sudo vim /etc/hosts", "sudo nano foo", "top", "sudo bash", "cd /tmp && sudo htop"} {
		if !isInteractiveCmd(yes) {
			t.Errorf("isInteractiveCmd(%q) = false, want true", yes)
		}
	}
	for _, no := range []string{"top -b -n 1", "bash greet.sh World", "sudo pacman -S htop", "echo vim"} {
		if isInteractiveCmd(no) {
			t.Errorf("isInteractiveCmd(%q) = true, want false", no)
		}
	}

	// commonPrefix slices UTF-8 runes cleanly.
	got := commonPrefix([]string{"café1", "cafè2"})
	if got != "caf" || !utf8.ValidString(got) {
		t.Errorf("commonPrefix UTF-8 = %q (valid=%v), want \"caf\"", got, utf8.ValidString(got))
	}
	if got := commonPrefix([]string{"日本語a", "日本語b"}); got != "日本語" {
		t.Errorf("commonPrefix CJK = %q, want \"日本語\"", got)
	}
}

// Guide › Commands search across all 174 commands: heavy tab underline, "❯ "
// prompt, alt+/ & f7 direct entry, "/" focus, "dir" promoting this lesson's
// pwd/ls/cd first then mkdir, h/3 staying in query while searching, 3-esc
// ladder restoring step input, constant cardRect, dark/light contrast, exact
// w×h frames, and idle no-tick.
func TestGuideCommandSearch(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	l := a.cur.Lesson("basics-01-navigate")
	openStep(a, l, 0)
	v := a.ls
	typeText(a, "ls -la")
	a.render()
	stepRect := v.cardRect

	// f7 opens Guide directly on Commands with search focused and step input blurred.
	a.Update(key("f7"))
	if v.guide != 2 || v.guideTab() != "Commands" || !v.guideFind || !v.guideQ.Focused() || v.input.Focused() {
		t.Fatalf("f7: guide=%d tab=%s find=%v gqFoc=%v inFoc=%v", v.guide, v.guideTab(), v.guideFind, v.guideQ.Focused(), v.input.Focused())
	}
	emptyFrame := plain(a.render())
	guideRect := v.cardRect
	if strings.Contains(emptyFrame, "▸ Commands") || !strings.Contains(emptyFrame, "esc closes search") ||
		!strings.Contains(emptyFrame, "❯ search all 174 commands…") || strings.Contains(emptyFrame, "/ searches all 174 commands") {
		t.Errorf("Commands empty focused view unexpected:\n%s", emptyFrame)
	}
	// Heavy "━" underline sits on the divider immediately beneath the active "Commands" badge.
	emptyRows := strings.Split(emptyFrame, "\n")
	divRow := xansi.Cut(emptyRows[guideRect[1]+2], guideRect[0], guideRect[0]+guideRect[2])
	if !strings.Contains(divRow, "━━━━━━━━━━") {
		t.Errorf("Guide divider missing 10-cell heavy underline under Commands: %q", divRow)
	}
	if f := footKeys(a); f != "enter done · esc close" {
		t.Errorf("Guide finding (empty) footer = %q", f)
	}
	// Two escs from empty focused field: blur -> close Guide with step input intact.
	a.Update(key("esc"))
	if v.guide != 2 || v.guideFind || v.guideQ.Focused() {
		t.Fatalf("esc #1 from empty focused did not blur: guide=%d find=%v", v.guide, v.guideFind)
	}
	if blurred := plain(a.render()); !strings.Contains(blurred, "❯ / search all 174 commands") || !strings.Contains(blurred, "esc back to step 1") {
		t.Errorf("Commands blurred empty view unexpected:\n%s", blurred)
	}
	if f := footKeys(a); !strings.HasPrefix(f, "tab section · / search") || !strings.HasSuffix(f, "esc back") {
		t.Errorf("Commands browsing footer = %q", f)
	}
	a.Update(key("esc"))
	if v.guide != 0 || !v.input.Focused() || v.input.Value() != "ls -la" {
		t.Fatalf("esc #2 did not restore step: guide=%d foc=%v val=%q", v.guide, v.input.Focused(), v.input.Value())
	}
	a.render()
	if v.cardRect != stepRect {
		t.Fatalf("cardRect changed after closing Guide: %v != %v", v.cardRect, stepRect)
	}

	// Open Guide via alt+g, switch to Commands, press "/" to focus, type "dir":
	// pwd, ls, cd (this lesson) appear first, followed by mkdir (other lessons).
	a.Update(key("alt+g"))
	a.Update(key("2"))
	a.Update(key("/"))
	if v.guideTab() != "Commands" || !v.guideFind || !v.guideQ.Focused() {
		t.Fatalf("/ did not focus Commands search: tab=%s find=%v", v.guideTab(), v.guideFind)
	}
	typeText(a, "dir")
	if len(v.guideHits) < 4 {
		t.Fatalf("search \"dir\" returned only %d hits", len(v.guideHits))
	}
	gotFirst3 := []string{v.guideHits[0].cmd.Name, v.guideHits[1].cmd.Name, v.guideHits[2].cmd.Name}
	for i := range 3 {
		if !v.guideHits[i].inHere {
			t.Fatalf("dir hit %d (%s) not in this lesson; first 3 = %v", i, gotFirst3[i], gotFirst3)
		}
	}
	wantOrder := []string{"pwd", "ls", "cd"}
	if !slices.Equal(gotFirst3, wantOrder) {
		t.Errorf("dir first 3 hits = %v, want natural lesson order %v", gotFirst3, wantOrder)
	}
	if v.guideHits[3].inHere || v.guideHits[3].cmd.Name != "mkdir" {
		t.Errorf("dir hit 3 = %q (inHere=%v), want mkdir (other lesson)", v.guideHits[3].cmd.Name, v.guideHits[3].inHere)
	}
	dirFrame := plain(a.render())
	if v.cardRect != guideRect {
		t.Fatalf("cardRect changed on dir search: %v != %v", v.cardRect, guideRect)
	}
	if !strings.Contains(dirFrame, "matches · 3 here") || !strings.Contains(dirFrame, "this lesson") || !strings.Contains(dirFrame, "esc clears search") {
		t.Errorf("dir search frame missing expected craft elements:\n%s", dirFrame)
	}
	if f := footKeys(a); f != "↑↓ select · enter done · esc clear" {
		t.Errorf("Guide searching footer = %q", f)
	}
	// Typing "h" and "3" while searching edits the query and does NOT switch tabs!
	a.Update(key("h"))
	a.Update(key("3"))
	if v.guideTab() != "Commands" || !v.guideFind || v.guideQ.Value() != "dirh3" {
		t.Fatalf("h/3 while searching broke search state: tab=%s find=%v q=%q", v.guideTab(), v.guideFind, v.guideQ.Value())
	}
	// Zero-hit view shows "No commands match" + Try chips and keeps rect height constant.
	zeroFrame := plain(a.render())
	if v.cardRect != guideRect {
		t.Fatalf("cardRect changed on zero-hit: %v != %v", v.cardRect, guideRect)
	}
	if !strings.Contains(zeroFrame, "No commands match") || !strings.Contains(zeroFrame, "Try:") || !strings.Contains(zeroFrame, "0 matches") {
		t.Errorf("zero-hit frame unexpected:\n%s", zeroFrame)
	}
	if f := footKeys(a); f != "enter done · esc clear" || strings.Contains(f, "↑↓") {
		t.Errorf("Guide zero-hit footer = %q, want 'enter done · esc clear' without ↑↓", f)
	}
	// 3-esc ladder: (1) clear query -> (2) blur -> (3) close Guide & restore input.
	a.Update(key("esc"))
	if v.guide != 2 || v.guideQ.Value() != "" || !v.guideFind {
		t.Fatalf("esc #1: guide=%d q=%q find=%v", v.guide, v.guideQ.Value(), v.guideFind)
	}
	a.Update(key("esc"))
	if v.guide != 2 || v.guideFind {
		t.Fatalf("esc #2: guide=%d find=%v", v.guide, v.guideFind)
	}
	a.Update(key("esc"))
	if v.guide != 0 || !v.input.Focused() || v.input.Value() != "ls -la" {
		t.Fatalf("esc #3: guide=%d foc=%v input=%q", v.guide, v.input.Focused(), v.input.Value())
	}
	a.render()
	if v.cardRect != stepRect {
		t.Fatalf("cardRect after 3 escs = %v, want %v", v.cardRect, stepRect)
	}

	// alt+/ opens Commands search, typing "ps" ranks ps aux first with in <icon> Track › Lesson,
	// arrow navigation + enter blur + / and ctrl+f refocus + paste routing + tab preserves query until closeGuide.
	a.Update(key("alt+/"))
	if v.guide != 2 || !v.guideFind {
		t.Fatalf("alt+/ did not open Commands search: guide=%d find=%v", v.guide, v.guideFind)
	}
	typeText(a, "ps")
	if len(v.guideHits) == 0 || !strings.HasPrefix(strings.ToLower(v.guideHits[0].cmd.Name), "ps") {
		t.Fatalf("search \"ps\" first hit = %+v, want ps*", v.guideHits)
	}
	psFrame := plain(a.render())
	if !strings.Contains(psFrame, "ps aux") || !strings.Contains(psFrame, "matches") || !strings.Contains(psFrame, "in ") {
		t.Errorf("Guide search \"ps\" frame missing details:\n%s", psFrame)
	}
	a.Update(key("down"))
	if v.guideHitSel != 1 {
		t.Fatalf("down did not advance guideHitSel: %d", v.guideHitSel)
	}
	a.Update(key("enter"))
	if v.guideFind || v.guideQ.Focused() || v.guideQ.Value() != "ps" || len(v.guideHits) == 0 {
		t.Fatalf("enter did not blur keeping results: find=%v q=%q hits=%d", v.guideFind, v.guideQ.Value(), len(v.guideHits))
	}
	a.Update(key("up"))
	if v.guideHitSel != 0 {
		t.Fatalf("blurred up did not move guideHitSel back to 0: %d", v.guideHitSel)
	}
	a.Update(key("/"))
	if !v.guideFind || !v.guideQ.Focused() {
		t.Fatal("/ did not refocus guideQ")
	}
	a.Update(key("enter"))
	a.Update(key("ctrl+f"))
	if !v.guideFind || !v.guideQ.Focused() {
		t.Fatal("ctrl+f did not refocus guideQ")
	}
	a.Update(key("esc")) // clear "ps"
	a.Update(tea.PasteMsg{Content: "ls"})
	if v.guideQ.Value() != "ls" || len(v.guideHits) == 0 || !v.guideHits[0].inHere || v.guideHits[0].cmd.Name != "ls" {
		t.Fatalf("PasteMsg 'ls' did not put ls #1: q=%q hits=%+v", v.guideQ.Value(), v.guideHits)
	}
	// tab switches section blurring search while keeping query until Guide closes.
	a.Update(key("tab"))
	if v.guideFind || v.guideTab() != "Steps" || v.guideQ.Value() != "ls" {
		t.Fatalf("tab while finding: find=%v tab=%s q=%q", v.guideFind, v.guideTab(), v.guideQ.Value())
	}
	a.Update(key("tab"))
	if keysFrame := plain(a.render()); v.guideTab() != "Keys" || !strings.Contains(keysFrame, "alt+/  f7") {
		t.Errorf("Guide Keys missing alt+/ f7:\n%s", keysFrame)
	}
	// Closing Guide resets search state cleanly.
	a.Update(key("alt+g"))
	if v.guide != 0 || v.guideQ.Value() != "" || len(v.guideHits) != 0 {
		t.Fatalf("closeGuide did not reset guideQ: guide=%d q=%q hits=%d", v.guide, v.guideQ.Value(), len(v.guideHits))
	}

	// Render at 60×18, 80×24, 120×36 on dark & light themes: exact frames,
	// contrast clean, constant cardRect across idle/searching/zero-hit, and idle does NOT tick.
	themePaths := []struct{ name, path string }{{"dark", themes["dark"]}, {"light", themes["light"]}}
	for _, th := range themePaths {
		if _, err := os.Stat(th.path); err != nil {
			continue
		}
		t.Setenv("OMALEARN_THEME", th.path)
		for _, sz := range [][2]int{{60, 18}, {80, 24}, {120, 36}} {
			w, h := sz[0], sz[1]
			b := newApp(t, w, h, nil)
			openStep(b, b.cur.Lesson("basics-01-navigate"), 0)
			settle(t, b)
			b.Update(key("alt+/"))
			b.render()
			wantR := b.ls.cardRect
			for _, q := range []string{"", "dir", "ps", "xyzzy999"} {
				b.ls.guideQ.SetValue(q)
				b.ls.refreshGuideHits(b)
				frame := b.View().Content
				label := fmt.Sprintf("%s/%dx%d q=%q", th.name, w, h, q)
				checkFrame(t, label, frame, w, h, true)
				if b.ls.cardRect != wantR {
					t.Errorf("%s: cardRect changed %v != %v", label, b.ls.cardRect, wantR)
				}
				if q == "dir" && w == 60 {
					pf := plain(frame)
					if !strings.Contains(pf, "· 3 here") || !strings.Contains(pf, "●") {
						t.Errorf("%s: 60×18 dir missing compact count/dot tag:\n%s", label, pf)
					}
				}
				if bad := lowContrast(frame, b.sty.pal); len(bad) > 0 {
					t.Errorf("%s: low contrast: %v", label, bad[:min(4, len(bad))])
				}
			}
			settle(t, b)
			if b.busy() || b.kick() != nil {
				t.Errorf("%s/%dx%d: Guide search ticks while idle", th.name, w, h)
			}
		}
	}
}

// Wave B2-A: Step-solved confetti bursts along rail/top border and outer
// margins so Explain and enter Continue stay 100% readable immediately on solve.
func TestStepConfettiDoesNotObscureExplain(t *testing.T) {
	for _, sz := range [][2]int{{60, 18}, {80, 24}, {100, 30}, {120, 36}} {
		w, h := sz[0], sz[1]
		for _, kind := range []string{"do", "quiz"} {
			a := newApp(t, w, h, func(st *progress.State) { st.Settings.Effects = true })
			l, i := findStepWith(t, kind, func(s *lesson.Step) bool { return strings.TrimSpace(s.Explain) != "" })
			openStep(a, l, i)
			settle(t, a)
			a.render() // populate cardRect before solve

			a.ls.solve(a)
			if len(a.fx.items) == 0 {
				t.Fatalf("%dx%d %s: solve did not start step celebration", w, h, kind)
			}
			// Check at 0.25s and 0.50s mid-celebration: card interior (rows
			// [cardRect.y+1, cardRect.y+cardRect.h-2], cols [x, x+w)) must be
			// 100% untouched, keeping Explain and Continue completely readable.
			sawSparkle := false
			for _, dt := range []time.Duration{250 * time.Millisecond, 250 * time.Millisecond} {
				a.advance(dt)
				rawPlain := plain(normalize(a.render(), w, h))
				r := a.ls.cardRect
				rawLines := strings.Split(rawPlain, "\n")
				composed := a.View().Content
				checkFrame(t, fmt.Sprintf("%dx%d %s confetti", w, h, kind), composed, w, h, true)
				compPlain := plain(composed)
				if compPlain != rawPlain {
					sawSparkle = true
				}
				compLines := strings.Split(compPlain, "\n")
				for y := r[1] + 1; y < r[1]+r[3]-1 && y < len(rawLines) && y < len(compLines); y++ {
					gotSeg := xansi.Cut(compLines[y], r[0], r[0]+r[2])
					wantSeg := xansi.Cut(rawLines[y], r[0], r[0]+r[2])
					if gotSeg != wantSeg {
						t.Errorf("%dx%d %s: confetti obscured card interior row %d:\nwant: %q\ngot:  %q", w, h, kind, y, wantSeg, gotSeg)
						break
					}
				}
				// Verify first words of Explain and Continue button remain readable.
				expWords := strings.Fields(firstLine(a.ls.cur().Explain))
				wantExp := strings.Join(expWords[:min(3, len(expWords))], " ")
				if !strings.Contains(squash(compPlain), wantExp) {
					t.Errorf("%dx%d %s: explanation %q obscured during celebration:\n%s", w, h, kind, wantExp, compPlain)
				}
				if !strings.Contains(compPlain, "enter  Continue") {
					t.Errorf("%dx%d %s: Continue button obscured during celebration:\n%s", w, h, kind, compPlain)
				}
			}
			if !sawSparkle {
				t.Errorf("%dx%d %s: no visible step celebration sparkles drawn outside card interior", w, h, kind)
			}
			settle(t, a)
		}
	}
}

type styledCell struct {
	r                  rune
	fg, bg             string
	bold, italic, strk bool
	rev                bool
}

// styledCells resolves the visible runes and active SGR styles for columns
// [x0, x1) of a styled line, ignoring redundant zero-width SGR sequences.
func styledCells(line string, x0, x1 int) []styledCell {
	var out []styledCell
	fg, bg := "", ""
	bold, italic, strk, rev := false, false, false, false
	col := 0
	rest := line
	for len(rest) > 0 && col < x1 {
		loc := sgrRe.FindStringSubmatchIndex(rest)
		text := rest
		if loc != nil {
			text = rest[:loc[0]]
		}
		for _, r := range xansi.Strip(text) {
			rw := xansi.StringWidth(string(r))
			if rw <= 0 {
				continue
			}
			if col >= x0 && col < x1 {
				out = append(out, styledCell{r: r, fg: fg, bg: bg, bold: bold, italic: italic, strk: strk, rev: rev})
			}
			col += rw
			if col >= x1 {
				break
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
				fg, bg, bold, italic, strk, rev = "", "", false, false, false, false
			case "1":
				bold = true
			case "22":
				bold = false
			case "3":
				italic = true
			case "23":
				italic = false
			case "9":
				strk = true
			case "29":
				strk = false
			case "7":
				rev = true
			case "27":
				rev = false
			case "39":
				fg = ""
			case "49":
				bg = ""
			case "38", "48", "58":
				if i+4 < len(params) && params[i+1] == "2" {
					var rgb [3]int
					for k := range rgb {
						rgb[k], _ = strconv.Atoi(params[i+2+k])
					}
					h := fmt.Sprintf("#%02x%02x%02x", rgb[0], rgb[1], rgb[2])
					if v == "38" {
						fg = h
					} else if v == "48" {
						bg = h
					}
					i += 4
				} else if i+2 < len(params) && params[i+1] == "5" {
					i += 2
				}
			}
		}
	}
	return out
}

// Round 3 (§3.4): Step celebration masks the card panel, header, and footer
// completely; the bottom-border comet sweep only substitutes "─" -> "━".
func TestStepCelebrationKeepsCardText(t *testing.T) {
	for _, sz := range [][2]int{{120, 36}, {80, 24}, {60, 18}} {
		w, h := sz[0], sz[1]
		for _, kind := range []string{"do", "quiz"} {
			a := newApp(t, w, h, func(st *progress.State) { st.Settings.Effects = true })
			l, i := findStepWith(t, kind, func(s *lesson.Step) bool { return strings.TrimSpace(s.Explain) != "" })
			openStep(a, l, i)
			settle(t, a)
			a.render()

			a.ls.solve(a)
			hasSweep := false
			for _, it := range a.fx.items {
				if it.sweep {
					hasSweep = true
				}
			}
			if !hasSweep {
				t.Fatalf("%dx%d %s: solve did not spawn EdgeSweep item", w, h, kind)
			}

			sawHeavySweep := false
			for step := 1; step <= 14; step++ {
				a.advance(100 * time.Millisecond)
				comp := a.View().Content
				checkFrame(t, fmt.Sprintf("%dx%d %s t=%.1fs", w, h, kind, float64(step)/10), comp, w, h, true)

				saved := a.fx.items
				a.fx.items = nil
				base := a.View().Content
				a.fx.items = saved

				compLines := strings.Split(comp, "\n")
				baseLines := strings.Split(base, "\n")
				if c := chromeTouched(a, comp, base); c != "" {
					t.Errorf("%dx%d %s t=%.1fs: %s changed during celebration", w, h, kind, float64(step)/10, c)
				}
				r := a.ls.cardRect
				for y := r[1]; y < r[1]+r[3]-1; y++ {
					gotCells := styledCells(compLines[y], r[0], r[0]+r[2])
					wantCells := styledCells(baseLines[y], r[0], r[0]+r[2])
					if !slices.Equal(gotCells, wantCells) {
						t.Errorf("%dx%d %s t=%.1fs row %d: card row modified:\nwant: %q\ngot:  %q",
							w, h, kind, float64(step)/10, y,
							plain(xansi.Cut(baseLines[y], r[0], r[0]+r[2])),
							plain(xansi.Cut(compLines[y], r[0], r[0]+r[2])))
						break
					}
				}
				botY := r[1] + r[3] - 1
				gotBot := []rune(plain(xansi.Cut(compLines[botY], r[0], r[0]+r[2])))
				wantBot := []rune(plain(xansi.Cut(baseLines[botY], r[0], r[0]+r[2])))
				if len(gotBot) != len(wantBot) {
					t.Errorf("%dx%d %s t=%.1fs: bottom border len %d != %d", w, h, kind, float64(step)/10, len(gotBot), len(wantBot))
					continue
				}
				for j := range gotBot {
					if gotBot[j] == wantBot[j] {
						continue
					}
					if wantBot[j] == '─' && gotBot[j] == '━' {
						sawHeavySweep = true
						continue
					}
					t.Errorf("%dx%d %s t=%.1fs col %d: bottom border rune %q -> %q (only ─ -> ━ allowed)",
						w, h, kind, float64(step)/10, j, wantBot[j], gotBot[j])
					break
				}
			}
			if !sawHeavySweep {
				t.Errorf("%dx%d %s: bottom-border EdgeSweep never drew '━'", w, h, kind)
			}
			settle(t, a)
		}
	}
}

// Round 3 (§3.4): Done screen fireworks stay masked off doneRect, header, and
// footer after the banner ends (t in 2.4..4s); the Done banner leaves no
// blanked seam above/below on 120×36 and 80×24; 60×18 skips fireworks cleanly.
func TestDoneFireworksMasked(t *testing.T) {
	// 120×36: banner at t=1s preserves box border above/below; fireworks at 2.6..3.8s stay masked.
	a := newApp(t, 120, 36, func(st *progress.State) { st.Settings.Effects = true })
	l := a.cur.Tracks[0].Lessons[0]
	a.openLesson(l)
	a.ls.step = len(l.Steps) - 1
	a.ls.next(a)
	a.celebrate("lesson", "LESSON COMPLETE", l.Title)
	if len(a.fx.items) == 0 || len(a.fx.banners) != 1 {
		t.Fatalf("120×36 Done celebrate: items=%d banners=%d", len(a.fx.items), len(a.fx.banners))
	}

	a.advance(time.Second)
	comp1 := a.View().Content
	checkFrame(t, "120×36 done t=1s", comp1, 120, 36, true)
	rows1 := strings.Split(plain(comp1), "\n")
	dr := a.ls.doneRect
	bTop, bBot := -1, -1
	for y := dr[1] + 1; y < dr[1]+dr[3]-1; y++ {
		seg := xansi.Cut(rows1[y], dr[0], dr[0]+dr[2])
		isTee := strings.HasPrefix(seg, "├") && strings.HasSuffix(seg, "┤")
		if bTop < 0 && ((strings.HasPrefix(seg, "╭") && strings.HasSuffix(seg, "╮")) || isTee) {
			bTop = y
		} else if (strings.HasPrefix(seg, "╰") && strings.HasSuffix(seg, "╯")) || isTee {
			bBot = y
		}
	}
	if bTop < 0 || bBot < 0 {
		t.Fatalf("120×36 t=1s: banner borders not found inside doneRect %v:\n%s", dr, strings.Join(rows1, "\n"))
	}
	above := xansi.Cut(rows1[bTop-1], dr[0], dr[0]+dr[2])
	below := xansi.Cut(rows1[bBot+1], dr[0], dr[0]+dr[2])
	if !((strings.HasPrefix(above, "╭") && strings.HasSuffix(above, "╮")) || (strings.HasPrefix(above, "│") && strings.HasSuffix(above, "│"))) {
		t.Errorf("120×36 t=1s: row above banner lost box border: %q", above)
	}
	if !((strings.HasPrefix(below, "╰") && strings.HasSuffix(below, "╯")) || (strings.HasPrefix(below, "│") && strings.HasSuffix(below, "│"))) {
		t.Errorf("120×36 t=1s: row below banner lost box border: %q", below)
	}

	// Advance into (2.4s, 4.0s): banner ended, fireworks still running, doneRect/header/footer untouched.
	a.advance(1600 * time.Millisecond) // t = 2.6s
	if len(a.fx.banners) != 0 {
		t.Fatalf("120×36 t=2.6s: banner still active")
	}
	if len(a.fx.items) == 0 {
		t.Fatalf("120×36 t=2.6s: fireworks already finished")
	}
	for step := 0; step < 5; step++ { // 2.6s, 2.9s, 3.2s, 3.5s, 3.8s
		if step > 0 {
			a.advance(300 * time.Millisecond)
		}
		comp := a.View().Content
		checkFrame(t, fmt.Sprintf("120×36 done fw step %d", step), comp, 120, 36, true)

		saved := a.fx.items
		a.fx.items = nil
		base := a.View().Content
		a.fx.items = saved

		compLines := strings.Split(comp, "\n")
		baseLines := strings.Split(base, "\n")
		if c := chromeTouched(a, comp, base); c != "" {
			t.Errorf("120×36 fw step %d: %s touched by fireworks", step, c)
		}
		dr = a.ls.doneRect
		for y := dr[1]; y < dr[1]+dr[3]; y++ {
			gotCells := styledCells(compLines[y], dr[0], dr[0]+dr[2])
			wantCells := styledCells(baseLines[y], dr[0], dr[0]+dr[2])
			if !slices.Equal(gotCells, wantCells) {
				t.Errorf("120×36 fw step %d row %d: firework touched doneRect:\nwant: %q\ngot:  %q",
					step, y,
					plain(xansi.Cut(baseLines[y], dr[0], dr[0]+dr[2])),
					plain(xansi.Cut(compLines[y], dr[0], dr[0]+dr[2])))
				break
			}
		}
	}
	settle(t, a)

	// 80×24 at t=1s: no row strictly inside doneRect outside banner rows is blank on the box columns.
	b := newApp(t, 80, 24, func(st *progress.State) { st.Settings.Effects = true })
	b.openLesson(l)
	b.ls.step = len(l.Steps) - 1
	b.ls.next(b)
	b.celebrate("lesson", "LESSON COMPLETE", l.Title)
	b.advance(time.Second)
	comp80 := b.View().Content
	checkFrame(t, "80×24 done t=1s", comp80, 80, 24, true)
	rows80 := strings.Split(plain(comp80), "\n")
	dr80 := b.ls.doneRect
	for y := dr80[1]; y < dr80[1]+dr80[3]; y++ {
		seg := xansi.Cut(rows80[y], dr80[0], dr80[0]+dr80[2])
		if strings.TrimSpace(seg) == "" {
			t.Errorf("80×24 t=1s row %d: blank seam inside doneRect %v:\n%s", y, dr80, strings.Join(rows80, "\n"))
		}
	}

	// 60×18: no free zone >= 4 cols × 3 rows -> banner only, zero firework items.
	c := newApp(t, 60, 18, func(st *progress.State) { st.Settings.Effects = true })
	c.openLesson(l)
	c.ls.step = len(l.Steps) - 1
	c.ls.next(c)
	c.celebrate("lesson", "LESSON COMPLETE", l.Title)
	if len(c.fx.banners) != 1 || len(c.fx.items) != 0 {
		t.Errorf("60×18 Done celebrate: items=%d banners=%d, want 0 items and 1 banner", len(c.fx.items), len(c.fx.banners))
	}
}

// Round 5 (§1b): Live runDoneMsg solve path on a do step measures the grown
// solved card before placing the EdgeSweep, so sweep.y == cardRect.y+cardRect.h-1
// and heavy "━" appears on that bottom border row within 0.3 s.
func TestStepSweepLivePath(t *testing.T) {
	l := curriculum(t).Lesson("basics-01-navigate")
	if l == nil {
		t.Fatal("basics-01-navigate not found")
	}
	for _, sz := range [][2]int{{120, 36}, {80, 24}, {60, 18}} {
		w, h := sz[0], sz[1]
		t.Run(fmt.Sprintf("%dx%d", w, h), func(t *testing.T) {
			a := newApp(t, w, h, func(st *progress.State) { st.Settings.Effects = true })
			openStep(a, l, 0)
			settle(t, a)
			_ = a.View().Content

			typeText(a, "pwd")
			a.Update(key("enter"))
			a.Update(runDoneMsg{v: a.ls, res: sandbox.Result{Command: "pwd", Output: "/home/learner\n", Code: 0}})
			if !a.ls.solved {
				t.Fatalf("%dx%d: passing runDoneMsg did not solve step 0", w, h)
			}
			_ = a.View().Content
			r := a.ls.cardRect
			wantY := r[1] + r[3] - 1

			var sweepItem *fxItem
			for _, it := range a.fx.items {
				if it.sweep {
					sweepItem = it
					break
				}
			}
			if sweepItem == nil {
				t.Fatalf("%dx%d: live runDoneMsg solve did not spawn sweep item", w, h)
			}
			if sweepItem.y != wantY {
				t.Fatalf("%dx%d: sweep y = %d, want solved bottom border %d (cardRect=%v)", w, h, sweepItem.y, wantY, r)
			}

			sawHeavy := false
			for step := 1; step <= 6; step++ { // 50ms..300ms
				a.advance(50 * time.Millisecond)
				frame := a.View().Content
				checkFrame(t, fmt.Sprintf("live-sweep-%dx%d-%dms", w, h, step*50), frame, w, h, true)
				rows := strings.Split(plain(frame), "\n")
				bot := xansi.Cut(rows[wantY], r[0], r[0]+r[2])
				if strings.Contains(bot, "━") {
					sawHeavy = true
					break
				}
			}
			if !sawHeavy {
				t.Errorf("%dx%d: no heavy '━' appeared on solved bottom border row %d within 0.3s", w, h, wantY)
			}
			settle(t, a)
		})
	}
}

// Round 5 (§1d #1): On Done at 120×36, the DHH speech bubble is held while the
// celebration banner is active (never peeking above the banner), and appears
// cleanly once the banner ends without shifting doneRect.
func TestDoneBannerTees(t *testing.T) {
	a := newApp(t, 120, 36, func(st *progress.State) {
		st.Settings.Effects = true
		st.Settings.Mascot = true
	})
	l := a.cur.Tracks[0].Lessons[0]
	a.openLesson(l)
	a.ls.step = len(l.Steps) - 1
	a.ls.next(a)
	a.ls.say = "Shipped it clean — on to the next one."
	a.celebrate("lesson", "LESSON COMPLETE", l.Title)
	if len(a.fx.banners) != 1 {
		t.Fatalf("expected 1 active banner, got %d", len(a.fx.banners))
	}

	a.advance(time.Second)
	comp := a.View().Content
	checkFrame(t, "done-banner-1s", comp, 120, 36, true)
	rows := strings.Split(plain(comp), "\n")
	dr := a.ls.doneRect
	bTop, bBot := -1, -1
	usesTees := false
	for y := dr[1] + 1; y < dr[1]+dr[3]-1; y++ {
		seg := xansi.Cut(rows[y], dr[0], dr[0]+dr[2])
		isTee := strings.HasPrefix(seg, "├") && strings.HasSuffix(seg, "┤")
		if bTop < 0 && ((strings.HasPrefix(seg, "╭") && strings.HasSuffix(seg, "╮")) || isTee) {
			bTop = y
			usesTees = isTee
		} else if (strings.HasPrefix(seg, "╰") && strings.HasSuffix(seg, "╯")) || isTee {
			bBot = y
		}
	}
	if bTop < 0 || bBot <= bTop {
		t.Fatalf("banner borders not found inside doneRect %v:\n%s", dr, strings.Join(rows, "\n"))
	}
	// No speech bubble border/tail peeking anywhere inside doneRect outside the banner.
	for y := dr[1] + 1; y < dr[1]+dr[3]-1; y++ {
		if y >= bTop && y <= bBot && !usesTees {
			continue
		}
		seg := xansi.Cut(rows[y], dr[0]+1, dr[0]+dr[2]-1)
		if strings.ContainsAny(seg, "╭╮╰╯◂") {
			t.Errorf("row %d: speech bubble or inner corner peeking during banner: %q", y, seg)
		}
	}
	if strings.Contains(plain(comp), "Shipped it clean") {
		t.Errorf("done bubble text visible while banner is still active")
	}

	// Once the banner ends, the bubble appears and doneRect stays put.
	a.advance(1600 * time.Millisecond)
	if len(a.fx.banners) != 0 {
		t.Fatalf("banner still active at t=2.6s")
	}
	after := a.View().Content
	checkFrame(t, "done-after-banner", after, 120, 36, true)
	if a.ls.doneRect != dr {
		t.Errorf("doneRect shifted when bubble appeared: %v -> %v", dr, a.ls.doneRect)
	}
	afterPlain := plain(after)
	if !strings.Contains(afterPlain, "Shipped it clean") || !strings.Contains(afterPlain, "◂") {
		t.Errorf("done bubble did not appear after banner ended:\n%s", afterPlain)
	}
}
