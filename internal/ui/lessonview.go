package ui

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"omalearn/internal/eggs"
	"omalearn/internal/lesson"
	"omalearn/internal/mascot"
	"omalearn/internal/progress"
	"omalearn/internal/sandbox"
	"omalearn/internal/theme"
)

// sleepAfter is how long the lesson mascot waits for input before dozing off.
const sleepAfter = 60 * time.Second

type termEntry struct {
	prompt, cmd, out string
	code             int
	timedOut, pass   bool
	running          bool // echoed at once; the output follows when the run ends
	cancelled        bool // stopped with ctrl+c
	note             string
	egg              string                              // easter egg text (plain)
	render           func(w int, p theme.Palette) string // easter egg styled text, drawn per width in the current palette
}

type lessonView struct {
	l     *lesson.Lesson
	step  int
	box   *sandbox.Box
	err   string
	daily int // the daily challenge step, or -1 for a normal lesson

	input   textinput.Model
	content viewport.Model
	term    viewport.Model

	entries []termEntry
	hist    []string
	histIdx int
	comps   []string
	last    *sandbox.Result

	showHint, showAnswer, solved bool
	gained, tries, lessonXP      int
	bonus                        int // combo bonus XP for the current step
	feedback                     string
	quizSel, quizPicked          int
	exploreOut                   string
	order                        []int // shuffled quiz choice order

	// Per step index, for this session (survive alt+r and stepping away):
	missed   map[int]bool // a wrong try, hint or answer: not first-try
	hinted   map[int]bool // hint event recorded
	answered map[int]bool // answer event recorded
	helped   bool         // a hint or answer was revealed this session (not Perfect)
	best     int          // best combo reached in this lesson view
	finished bool         // the lesson was finished in this session
	dailyXP  int          // daily challenge XP earned in this view

	busy      bool
	running   bool               // a practice command is running (mascot thinks)
	stop      context.CancelFunc // cancels the running command
	live      *sandbox.Live      // its output so far, shown while it runs
	atIntro   bool               // opened on a read/explore step 1 with the intro in view
	promptEnd int                // content line after the current step's prompt
	cancelled bool               // ctrl+c was pressed while it ran
	busyLabel string

	egg     eggs.Anim  // easter egg animation playing in the terminal panel
	eggOut  *termEntry // its static output, printed when it ends
	eggNote *termEntry // a Run egg's text, printed after the command's output

	mood       mascot.Mood
	say        string
	lastInput  time.Time
	sleepArmed bool

	wide               bool
	lw, rw, lh, rh, mh int // panel sizes; mh = mascot rows in the lesson panel
	stepLine           int // content line of the current step's heading
}

type prepDoneMsg struct {
	step int
	errs []string
}
type runDoneMsg struct {
	v   *lessonView // the view that started the run (nil in tests: any)
	res sandbox.Result
}
type exploreDoneMsg struct {
	step int
	out  string
}

// sleepCheck fires once, sleepAfter after the last input, for one lesson view.
type sleepCheck struct{ v *lessonView }

// newLessonView opens a lesson. daily >= 0 opens it on that step as the
// daily challenge (one step, then back home); -1 resumes the lesson.
func newLessonView(a *App, l *lesson.Lesson, daily int) (*lessonView, tea.Cmd) {
	v := &lessonView{l: l, quizPicked: -1, daily: daily, mood: mascot.Wave, lastInput: time.Now(),
		missed: map[int]bool{}, hinted: map[int]bool{}, answered: map[int]bool{}}
	box, err := sandbox.Open(l.ID)
	if err != nil {
		v.err = err.Error()
	}
	v.box = box
	v.input = a.sty.input("$ ")
	v.content = viewport.New()
	v.term = viewport.New()
	v.layout(a)
	start := 0
	if daily >= 0 && daily < len(l.Steps) {
		start = daily
		v.say = "Daily challenge: one step for bonus XP. You've got this."
	} else {
		v.daily = -1
		if a.st.Finished[l.ID] == "" {
			for i := range l.Steps {
				if !a.st.StepDone(l.ID, i) {
					start = i
					break
				}
			}
		}
		a.st.LastLesson = l.ID
		v.say = mascot.Line("welcome", a.fx.nextSeed())
		if a.st.Count(l.ID) > 0 {
			v.say = fmt.Sprintf("Welcome back. On to step %d of %d.", start+1, len(l.Steps))
			if a.st.Finished[l.ID] != "" {
				v.say = "Back for another round? Every step still counts for review."
			}
		}
	}
	a.record(progress.Event{Kind: "lesson_start", Lesson: l.ID, Track: l.Track.ID})
	a.react()
	return v, tea.Batch(v.enter(a, start), v.armSleep(a))
}

func (v *lessonView) cur() *lesson.Step { return &v.l.Steps[v.step] }

func (v *lessonView) layout(a *App) {
	bodyH := a.h - 2
	v.wide = a.w >= 110
	if v.wide {
		v.lw = a.w * 11 / 20
		v.rw = a.w - v.lw
		v.lh, v.rh = bodyH, bodyH
	} else {
		v.lw, v.rw = a.w, a.w
		v.lh = bodyH * 11 / 20
		v.rh = bodyH - v.lh
	}
	v.mh = 0
	if a.st.Settings.Mascot && v.lh-2-mascot.Height() >= 10 && v.lw-4 >= mascot.Width()+1+24 {
		v.mh = mascot.Height()
	}
	v.content.SetWidth(v.lw - 4)
	v.content.SetHeight(max(1, v.lh-2-v.mh))
	v.term.SetWidth(v.rw - 4)
	v.term.SetHeight(max(1, v.rh-4))
	v.input.SetWidth(max(10, v.rw-6-lipgloss.Width(v.input.Prompt)))
	v.refresh(a)
}

func (v *lessonView) restyle(a *App) {
	p, val := v.input.Prompt, v.input.Value()
	focused := v.input.Focused()
	v.input = a.sty.input(p)
	v.input.SetValue(val)
	if focused {
		v.input.Focus()
	}
	v.layout(a)
}

func (v *lessonView) promptStr() string {
	if v.box == nil {
		return "$ "
	}
	return v.box.PromptPath() + " $ "
}

// enter moves to step i and prepares the sandbox and any explore output.
func (v *lessonView) enter(a *App, i int) tea.Cmd {
	v.step = i
	v.showHint, v.showAnswer, v.solved = false, false, false
	v.gained, v.bonus, v.tries, v.feedback = 0, 0, 0, ""
	v.quizSel, v.quizPicked, v.exploreOut = 0, -1, ""
	v.comps = nil
	v.input.SetValue("")
	s := v.cur()
	var cmds []tea.Cmd
	switch s.Kind {
	case "do":
		v.input.Prompt = v.promptStr()
		cmds = append(cmds, v.input.Focus())
	case "type":
		v.input.Prompt = "❯ "
		cmds = append(cmds, v.input.Focus())
	default:
		v.input.Blur()
	}
	if s.Kind == "quiz" {
		v.order = make([]int, len(s.Choices))
		for k := range v.order {
			v.order[k] = k
		}
	}
	v.layout(a)
	if v.box != nil && v.needsSandbox(i) {
		v.busy, v.busyLabel = true, "preparing sandbox"
		cmds = append(cmds, prepCmd(v.box, v.l, i), spinCmd())
	}
	if s.Kind == "explore" {
		v.busy, v.busyLabel = true, "running"
		cmds = append(cmds, exploreCmd(i, s.Command, v.rw-4), spinCmd())
	}
	// A lesson that starts with reading opens on its intro, and the first
	// enter scrolls to the step if it isn't in view yet; any other step
	// opens with the task in view.
	v.atIntro = i == 0 && (s.Kind == "read" || s.Kind == "explore")
	if v.atIntro {
		v.content.GotoTop()
	} else {
		v.reveal()
	}
	return tea.Batch(cmds...)
}

// reveal scrolls the lesson panel to the current step: everything from its
// heading down when that fits, else the heading at the top.
func (v *lessonView) reveal() { v.content.SetYOffset(v.revealAt()) }

func (v *lessonView) revealAt() int {
	c := v.content
	if c.TotalLineCount()-v.stepLine <= c.Height() {
		return max(0, c.TotalLineCount()-c.Height())
	}
	return v.stepLine
}

// stepInView: the step's heading and whole prompt are on screen, or the
// panel is scrolled to the step (or past its heading).
func (v *lessonView) stepInView() bool {
	c := v.content
	return c.YOffset() <= v.stepLine && c.YOffset()+c.Height() >= v.promptEnd || c.YOffset() >= v.revealAt()
}

// scrollMark tells, in the Lesson panel title, that there's more to scroll.
func (v *lessonView) scrollMark() string {
	c := v.content
	up, down := c.YOffset() > 0, c.YOffset()+c.Height() < c.TotalLineCount()
	switch {
	case up && down:
		return "  ↑↓ more"
	case down:
		return "  ↓ more"
	case up:
		return "  ↑ more"
	}
	return ""
}

// resized re-lays out after a terminal resize and keeps the step in view
// (the old offset would show other lines at the new size), unless the
// learner is still at the top of a lesson that starts with reading.
func (v *lessonView) resized(a *App) {
	v.layout(a)
	if !v.atIntro || v.content.YOffset() > 0 {
		v.reveal()
	}
}

func (v *lessonView) needsSandbox(i int) bool {
	for j := 0; j <= i; j++ {
		if v.l.Steps[j].Kind == "do" {
			return true
		}
	}
	return false
}

func prepCmd(b *sandbox.Box, l *lesson.Lesson, i int) tea.Cmd {
	return func() tea.Msg {
		var errs []string
		applied, err := strconv.Atoi(b.Get("applied"))
		if err != nil {
			applied = -1
		}
		// Going back (or reopening a finished lesson): rebuild from scratch.
		if applied >= i {
			if err := b.Reset(); err != nil {
				errs = append(errs, err.Error())
			}
			applied = -1
		}
		setup := func(j int) {
			key := fmt.Sprintf("setup-%d", j)
			if b.Get(key) != "" {
				return
			}
			for _, c := range l.Steps[j].Setup {
				if r := b.Setup(c); r.Code != 0 {
					errs = append(errs, fmt.Sprintf("setup %q: %s", c, strings.TrimSpace(r.Output)))
				}
			}
			b.Set(key, "1")
		}
		// Fast-forward: replay earlier do steps so this one starts from the right state.
		for j := applied + 1; j < i; j++ {
			if l.Steps[j].Kind != "do" {
				continue
			}
			setup(j)
			b.Run(l.Steps[j].Answer)
		}
		if i-1 > applied {
			b.Set("applied", strconv.Itoa(i-1))
		}
		if l.Steps[i].Kind == "do" {
			setup(i)
		}
		return prepDoneMsg{step: i, errs: errs}
	}
}

func runCmd(v *lessonView, ctx context.Context, b *sandbox.Box, c string, live *sandbox.Live) tea.Cmd {
	return func() tea.Msg { return runDoneMsg{v: v, res: b.RunLive(ctx, c, live)} }
}

// pollLive shows the running command's output so far (on the spinner tick),
// so tail -f prints its lines at once as in a real shell.
func (v *lessonView) pollLive(a *App) {
	if !v.running || v.live == nil || len(v.entries) == 0 {
		return
	}
	e := &v.entries[len(v.entries)-1]
	if out := v.live.Lines(); e.running && e.out != out {
		e.out = out
		v.renderTerm(a)
	}
}

func exploreCmd(i int, c string, cols int) tea.Cmd {
	return func() tea.Msg {
		out, err := sandbox.Explore(c, cols)
		if strings.TrimSpace(out) == "" {
			out = "(no output)"
		}
		if err != nil {
			out = strings.TrimRight(out, "\n") + "\n\n[" + err.Error() + "]"
		}
		return exploreDoneMsg{step: i, out: out}
	}
}

var interactive = regexp.MustCompile(`^(sudo\s+)?(vim?|nvim|nano|micro|helix|hx|htop|btop|top|less|more|ssh|python3?|bash|sh|fish|zsh)$`)

func xpFor(kind string) int {
	switch kind {
	case "do":
		return progress.XPDo
	case "type":
		return progress.XPType
	case "quiz":
		return progress.XPQuiz
	case "explore":
		return progress.XPExplore
	}
	return progress.XPRead
}

// graded steps can be got wrong; only they count towards the combo.
func graded(kind string) bool { return kind == "do" || kind == "type" || kind == "quiz" }

var praise = []string{"Nice.", "Correct.", "Exactly.", "Spot on.", "Well done.", "That's it."}

// ── mascot ──────────────────────────────────────────────────────

// setMood changes the lesson mascot's mood and line (ev is a mascot.Line
// event; "" keeps the bubble empty) and animates it for a moment.
func (v *lessonView) setMood(a *App, m mascot.Mood, ev string) {
	v.mood, v.say = m, ""
	if ev != "" {
		v.say = mascot.Line(ev, a.fx.nextSeed())
	}
	a.react()
}

// armSleep starts the one-shot idle timer if none is pending.
func (v *lessonView) armSleep(a *App) tea.Cmd {
	if v.sleepArmed || !a.st.Settings.Mascot || v.mood == mascot.Sleep {
		return nil
	}
	v.sleepArmed = true
	d := max(sleepAfter-time.Since(v.lastInput), time.Second)
	return tea.Tick(d, func(time.Time) tea.Msg { return sleepCheck{v} })
}

// onSleepCheck dozes off after sleepAfter without input, else re-arms for
// the remainder.
func (v *lessonView) onSleepCheck(a *App) tea.Cmd {
	v.sleepArmed = false
	if a.scr != scrLesson {
		return nil // the next key in the lesson re-arms it
	}
	if v.busy || v.egg != nil || time.Since(v.lastInput) < sleepAfter {
		return v.armSleep(a)
	}
	v.mood, v.say = mascot.Sleep, mascot.Line("idle", a.fx.nextSeed())
	return nil
}

// touch notes user input: wakes the mascot and keeps the idle timer armed.
func (v *lessonView) touch(a *App) tea.Cmd {
	v.lastInput = time.Now()
	if v.mood == mascot.Sleep {
		v.mood, v.say = mascot.Idle, ""
		a.react()
	}
	return v.armSleep(a)
}

// mascotStrip is the mascot with its bubble, exactly h lines of at most w cells.
func (v *lessonView) mascotStrip(a *App, w, h int) string {
	frame := a.mascotFrame()
	if v.running && a.effectsOn() {
		frame = a.frame/3 + 1
	}
	return bottomAlign(a.sayFit(v.mood, frame, v.say, w, h), h)
}

// ── solving ─────────────────────────────────────────────────────

func (v *lessonView) trackID() string {
	if v.l.Track == nil {
		return ""
	}
	return v.l.Track.ID
}

// miss marks the current step as not first-try and breaks the combo.
func (v *lessonView) miss(a *App) {
	v.missed[v.step] = true
	a.combo = 0
}

// wrong records a wrong attempt.
func (v *lessonView) wrong(a *App) {
	v.miss(a)
	a.record(progress.Event{Kind: "wrong", Lesson: v.l.ID, Track: v.trackID()})
	v.setMood(a, mascot.Oops, "")
	v.say = wrongLine(v.cur(), a.fx.nextSeed())
}

// wrongLine is a mascot line for a wrong try that only claims what this step
// offers: error messages come only from commands (do), spelling only
// matters when typing, and a hint only when the step has one.
func wrongLine(st *lesson.Step, seed int64) string {
	if st.Kind == "quiz" {
		return mascot.Line("quiz", seed) // its own pool: a pick can be redone
	}
	for i := int64(0); i < 64; i++ {
		l := mascot.Line("wrong", seed+i)
		low := strings.ToLower(l)
		has := func(w ...string) bool {
			for _, x := range w {
				if strings.Contains(low, x) {
					return true
				}
			}
			return false
		}
		switch {
		case st.Kind != "do" && has("error"),
			strings.TrimSpace(st.Hint) == "" && has("hint"):
			continue
		}
		return l
	}
	return ""
}

func (v *lessonView) solve(a *App) {
	if v.solved {
		return
	}
	v.solved = true
	s := v.cur()
	id := v.l.ID
	wasDone := a.st.StepDone(id, v.step)
	wasFinished := a.st.Finished[id] != ""
	card := ""
	if s.IsCard() {
		card = lesson.CardID(v.l, v.step)
	}
	// A replayed step (the daily challenge) must not move "continue".
	if !wasDone {
		v.gained = a.st.CompleteStep(id, v.step, len(v.l.Steps), xpFor(s.Kind), card)
	}
	v.lessonXP += v.gained
	if s.Kind == "do" && v.box != nil {
		if cur, err := strconv.Atoi(v.box.Get("applied")); err != nil || cur < v.step {
			v.box.Set("applied", strconv.Itoa(v.step))
		}
	}
	first := graded(s.Kind) && !v.missed[v.step]
	mood, ev := mascot.Happy, "correct"
	if !wasDone {
		// Only fresh completions count: stats, combo and bonus can't be farmed
		// by replaying finished lessons.
		if first {
			a.combo++
			v.best = max(v.best, a.combo)
			if v.bonus = progress.ComboBonus(a.combo); v.bonus > 0 {
				a.st.AddXP(v.bonus)
				v.lessonXP += v.bonus
			}
			a.flare()
			if a.combo >= 3 && (a.combo == 3 || a.combo%5 == 0) {
				mood = mascot.Wow
			}
		}
		a.record(progress.Event{Kind: "step", Lesson: id, Track: v.trackID(), StepKind: s.Kind, FirstTry: first, Combo: a.combo})
		if graded(s.Kind) {
			x, y, w, h := v.rightRegion()
			a.celebrate("step", "", "", x, y, w, h)
		}
	}
	if !wasFinished && a.st.Finished[id] != "" {
		a.record(progress.Event{Kind: "lesson", Lesson: id, Track: v.trackID(), Perfect: !v.helped})
		h := &heldCeleb{lesson: v.l.Title}
		if t := v.l.Track; t != nil && a.st.TrackComplete(lessonIDs(t)) {
			a.record(progress.Event{Kind: "track", Track: t.ID})
			h.track = t.Title
		}
		a.held = h
		v.finished = true
		mood, ev = mascot.Cheer, "lesson"
	}
	if v.daily == v.step && !a.st.DailyDone() {
		v.dailyXP = a.st.CompleteDaily()
		a.record(progress.Event{Kind: "daily"})
		mood = mascot.Cheer
		if a.effectsOn() {
			a.celebrate("daily", "DAILY DONE", fmt.Sprintf("+%d xp · see you tomorrow", v.dailyXP))
		}
	}
	if graded(s.Kind) || ev == "lesson" {
		v.setMood(a, mood, ev)
		if mood == mascot.Wow {
			v.say = fmt.Sprintf("x%d combo! %s", a.combo, v.say)
		}
	}
	a.save()
	switch note := v.xpNote(); {
	case v.dailyXP > 0 && !a.effectsOn():
		a.flash(fmt.Sprintf("daily challenge done · +%d xp", v.dailyXP+v.gained+v.bonus))
	case note != "":
		a.flash(note)
	}
	v.refresh(a)
	v.content.GotoBottom()
}

// xpNote is "+10 xp", "+10 xp · combo +3" or "".
func (v *lessonView) xpNote() string {
	n := ""
	if v.gained > 0 {
		n = fmt.Sprintf("+%d xp", v.gained)
	}
	if v.bonus > 0 {
		n += fmt.Sprintf(" · combo +%d", v.bonus)
	}
	return strings.TrimPrefix(n, " · ")
}

// rightRegion is where the step sparkle plays: the top-right part of the
// right (terminal/quiz) panel, so most of the output stays readable.
func (v *lessonView) rightRegion() (x, y, w, h int) {
	x, y = 0, 1+v.lh
	if v.wide {
		x, y = v.lw, 1
	}
	w, h = min(v.rw, 36), min(v.rh, 12)
	return x + v.rw - w, y, w, h
}

func (v *lessonView) next(a *App) tea.Cmd {
	if v.daily >= 0 {
		return v.leave(a)
	}
	if v.step+1 < len(v.l.Steps) {
		v.mood, v.say = mascot.Idle, ""
		return v.enter(a, v.step+1)
	}
	a.scr = scrDone
	v.input.Blur()
	v.mood, v.say = mascot.Cheer, mascot.Line("lesson", a.fx.nextSeed())
	a.react()
	a.flushHeld()
	return nil
}

func (v *lessonView) leave(a *App) tea.Cmd {
	if v.running {
		v.cancel() // don't leave it running unseen
	}
	// Whatever is in flight (run, sandbox prep, explore) is dropped with the
	// view; not busy any more, so the spinner stops on the next screen.
	v.busy, v.running = false, false
	a.save()
	a.enterHome()
	return nil
}

// ── update ──────────────────────────────────────────────────────

func (v *lessonView) update(a *App, msg tea.Msg) tea.Cmd {
	var eggCmd tea.Cmd
	if v.egg != nil {
		if _, isKey := msg.(tea.KeyPressMsg); !isKey {
			eggCmd = v.egg.Update(msg)
			v.endEgg(a)
		}
	}
	return tea.Batch(eggCmd, v.handle(a, msg))
}

func (v *lessonView) handle(a *App, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case prepDoneMsg:
		if msg.step == v.step {
			v.busy = false
			if len(msg.errs) > 0 {
				v.entries = append(v.entries, termEntry{note: "lesson setup failed: " + strings.Join(msg.errs, "; ")})
			}
			if v.cur().Kind == "do" {
				v.input.Prompt = v.promptStr()
			}
			v.layout(a)
		}
		return nil
	case runDoneMsg:
		if msg.v != nil && msg.v != v {
			return nil // a run from a lesson view that was left
		}
		v.busy, v.running, v.live = false, false, nil
		if v.stop != nil {
			v.stop()
			v.stop = nil
		}
		r := msg.res
		v.last = &r
		// a command that finished before the kill landed keeps its result
		cancelled := v.cancelled && r.Code != 0 && !r.TimedOut
		v.cancelled = false
		e := termEntry{prompt: v.input.Prompt, cmd: r.Command, out: r.Output, code: r.Code, timedOut: r.TimedOut, cancelled: cancelled}
		s := v.cur()
		pass := s.Kind == "do" && !v.solved && !cancelled && v.box.Passes(s, &r)
		e.pass = pass
		if n := len(v.entries); n > 0 && v.entries[n-1].running {
			e.prompt = v.entries[n-1].prompt
			v.entries[n-1] = e
		} else {
			v.entries = append(v.entries, e)
		}
		if v.eggNote != nil {
			v.entries = append(v.entries, *v.eggNote)
			v.eggNote = nil
		}
		switch {
		case cancelled:
			if v.mood == mascot.Think {
				v.mood = mascot.Idle
			}
		case pass:
			v.solve(a)
		case s.Kind == "do" && !v.solved && (r.Code != 0 || r.TimedOut):
			v.wrong(a)
		case v.mood == mascot.Think:
			v.mood = mascot.Idle
		}
		v.input.Prompt = v.promptStr()
		v.layout(a)
		return nil
	case exploreDoneMsg:
		if msg.step == v.step {
			v.busy = false
			v.exploreOut = msg.out
			v.layout(a)
			v.term.GotoTop()
		}
		return nil
	case tea.PasteMsg:
		if v.input.Focused() && v.egg == nil {
			var cmd tea.Cmd
			v.input, cmd = v.input.Update(msg)
			return cmd
		}
		return nil
	case tea.KeyPressMsg:
		return tea.Batch(v.touch(a), v.key(a, msg))
	}
	return nil
}

func (v *lessonView) key(a *App, k tea.KeyPressMsg) tea.Cmd {
	if v.egg != nil {
		cmd := v.egg.Update(k)
		v.endEgg(a)
		return cmd
	}
	if a.scr == scrDone {
		switch k.String() {
		case "enter", "space", "n":
			if nl := a.followingLesson(v.l); nl != nil {
				return a.openLesson(nl)
			}
			return v.leave(a)
		case "r":
			return a.openReview()
		case "esc", "q", "h":
			return v.leave(a)
		}
		return nil
	}
	s := v.cur()
	switch k.String() {
	case "esc":
		return v.leave(a)
	case "alt+h", "f1":
		v.showHint = !v.showHint
		if v.showHint && !v.hinted[v.step] && s.Hint != "" && !v.solved {
			v.hinted[v.step], v.helped = true, true
			v.miss(a)
			a.record(progress.Event{Kind: "hint", Lesson: v.l.ID, Track: v.trackID()})
			v.setMood(a, mascot.Think, "hint")
		}
		v.refresh(a)
		v.content.GotoBottom()
		return nil
	case "alt+a", "f2":
		if !v.showAnswer && !v.answered[v.step] && !v.solved {
			v.answered[v.step], v.helped = true, true
			v.miss(a)
			a.record(progress.Event{Kind: "answer", Lesson: v.l.ID, Track: v.trackID()})
			v.setMood(a, mascot.Idle, "answer")
		}
		v.showAnswer = true
		v.refresh(a)
		v.content.GotoBottom()
		return nil
	case "alt+r", "f5":
		if v.box != nil && !v.busy {
			if err := v.box.Reset(); err != nil {
				a.flash("reset failed: " + err.Error())
				return nil
			}
			v.entries, v.last = nil, nil
			a.flash("sandbox reset")
			return v.enter(a, v.step)
		}
		return nil
	case "alt+right", "alt+n", "f3":
		if !v.busy && v.daily < 0 && v.step+1 < len(v.l.Steps) {
			return v.enter(a, v.step+1)
		}
		return nil
	case "alt+left", "alt+p", "f4":
		if !v.busy && v.daily < 0 && v.step > 0 {
			return v.enter(a, v.step-1)
		}
		return nil
	case "pgup":
		v.content.PageUp()
		return nil
	case "pgdown":
		v.content.PageDown()
		return nil
	case "alt+up", "shift+up":
		v.term.ScrollUp(3)
		return nil
	case "alt+down", "shift+down":
		v.term.ScrollDown(3)
		return nil
	}
	if v.busy {
		return nil
	}
	switch s.Kind {
	case "do":
		return v.keyDo(a, k)
	case "type":
		return v.keyType(a, k)
	case "quiz":
		return v.keyQuiz(a, k)
	default: // read, explore
		switch k.String() {
		case "enter", "space":
			// On the intro, the first enter scrolls to the step. Then enter
			// completes the step and shows its explanation; the next one
			// moves on (at once when there is nothing to show).
			if v.atIntro {
				v.atIntro = false
				if !v.solved && !v.stepInView() {
					v.reveal()
					return nil
				}
			}
			if !v.solved {
				v.solve(a)
				if strings.TrimSpace(s.Explain) != "" {
					return nil
				}
			}
			return v.next(a)
		case "up", "k":
			v.term.ScrollUp(1)
		case "down", "j":
			v.term.ScrollDown(1)
		}
	}
	return nil
}

// ── easter eggs (see the #fun hosting recipe) ───────────────────

// playEgg handles a practice-shell line that matched an easter egg.
func (v *lessonView) playEgg(a *App, line string, e eggs.Egg) tea.Cmd {
	total := len(eggs.All())
	if a.st.FoundEgg(e.ID) {
		a.toast("EASTER EGG", "\U000F0AAF", fmt.Sprintf("easter egg found (%d/%d)", a.st.EggCount(), total),
			fmt.Sprintf("+%d xp · %s", progress.XPEgg, e.ID), a.sty.magenta)
	}
	a.record(progress.Event{Kind: "egg", Egg: e.ID, Total: total})
	a.save()
	v.setMood(a, mascot.Wow, "egg")
	out := termEntry{egg: e.Text, render: e.Render}
	if e.Run {
		v.eggNote = &out
		return v.startRun(a, line)
	}
	out.prompt, out.cmd = v.input.Prompt, line
	if e.Anim != nil && a.effectsOn() {
		v.egg, v.eggOut = e.Anim, &out
		return e.Anim.Init()
	}
	v.entries = append(v.entries, out)
	v.layout(a)
	return nil
}

// endEgg drops a finished egg animation and prints its static output.
func (v *lessonView) endEgg(a *App) {
	if v.egg == nil || !v.egg.Done() {
		return
	}
	v.egg = nil
	if v.eggOut != nil {
		v.entries = append(v.entries, *v.eggOut)
		v.eggOut = nil
	}
	v.layout(a)
}

func (v *lessonView) keyDo(a *App, k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "enter":
		line := strings.TrimSpace(v.input.Value())
		if line == "" {
			if v.solved {
				return v.next(a)
			}
			return nil
		}
		v.input.SetValue("")
		v.comps = nil
		if len(v.hist) == 0 || v.hist[len(v.hist)-1] != line {
			v.hist = append(v.hist, line)
		}
		v.histIdx = len(v.hist)
		if v.box != nil {
			if e, ok := eggs.Match(line, a.sty.pal, time.Now().UnixNano()); ok {
				return v.playEgg(a, line, e)
			}
		}
		switch first := strings.Fields(line)[0]; {
		case line == "clear":
			v.entries = nil
			v.layout(a)
			return nil
		case line == "exit":
			v.entries = append(v.entries, termEntry{prompt: v.input.Prompt, cmd: line, note: "this shell stays open; press esc to leave the lesson"})
			v.layout(a)
			return nil
		case interactive.MatchString(first) && len(strings.Fields(line)) == 1,
			first == "vim" || first == "vi" || first == "nvim" || first == "nano" || first == "htop" || first == "btop":
			v.entries = append(v.entries, termEntry{prompt: v.input.Prompt, cmd: line, note: "interactive programs can't run in the practice shell; try them in a real terminal"})
			v.layout(a)
			return nil
		}
		if v.box == nil {
			return nil
		}
		v.mood, v.say = mascot.Think, ""
		return v.startRun(a, line)
	case "tab":
		if v.box == nil {
			return nil
		}
		opts := v.box.Complete(v.input.Value())
		switch len(opts) {
		case 0:
		case 1:
			val := opts[0]
			if !strings.HasSuffix(val, "/") {
				val += " "
			}
			v.input.SetValue(val)
			v.input.CursorEnd()
			v.comps = nil
		default:
			v.input.SetValue(commonPrefix(opts))
			v.input.CursorEnd()
			v.comps = opts
		}
		v.layout(a)
		return nil
	case "up":
		if v.histIdx > 0 {
			v.histIdx--
			v.input.SetValue(v.hist[v.histIdx])
			v.input.CursorEnd()
		}
		return nil
	case "down":
		if v.histIdx < len(v.hist)-1 {
			v.histIdx++
			v.input.SetValue(v.hist[v.histIdx])
		} else {
			v.histIdx = len(v.hist)
			v.input.SetValue("")
		}
		v.input.CursorEnd()
		return nil
	case "ctrl+l":
		v.entries = nil
		v.layout(a)
		return nil
	}
	var cmd tea.Cmd
	v.input, cmd = v.input.Update(k)
	return cmd
}

// startRun echoes the command line at once and runs it in the sandbox; the
// output fills the entry in when the run ends (runDoneMsg).
func (v *lessonView) startRun(a *App, line string) tea.Cmd {
	ctx, stop := context.WithCancel(context.Background())
	v.busy, v.running, v.cancelled, v.busyLabel, v.stop = true, true, false, "running", stop
	v.live = &sandbox.Live{}
	v.entries = append(v.entries, termEntry{prompt: v.input.Prompt, cmd: line, running: true})
	v.renderTerm(a)
	a.record(progress.Event{Kind: "command"})
	return tea.Batch(runCmd(v, ctx, v.box, line, v.live), spinCmd())
}

// cancel stops the running practice command (ctrl+c, as in a real shell);
// its result comes back as a runDoneMsg with code 130.
func (v *lessonView) cancel() {
	v.cancelled, v.busyLabel = true, "stopping"
	if v.stop != nil {
		v.stop()
	}
}

func commonPrefix(ss []string) string {
	p := ss[0]
	for _, s := range ss[1:] {
		for !strings.HasPrefix(s, p) {
			p = p[:len(p)-1]
		}
	}
	return p
}

func (v *lessonView) keyType(a *App, k tea.KeyPressMsg) tea.Cmd {
	if k.String() == "enter" {
		if v.solved {
			return v.next(a)
		}
		in := strings.TrimSpace(v.input.Value())
		if in == "" {
			return nil
		}
		if v.cur().Accepts(in) {
			v.feedback = ""
			v.solve(a)
		} else {
			v.tries++
			v.feedback = in
			if v.tries >= 2 {
				v.showHint = true
			}
			v.wrong(a)
			v.refresh(a)
		}
		return nil
	}
	var cmd tea.Cmd
	v.input, cmd = v.input.Update(k)
	return cmd
}

func (v *lessonView) keyQuiz(a *App, k tea.KeyPressMsg) tea.Cmd {
	s := v.cur()
	n := len(s.Choices)
	pick := func(i int) {
		v.quizSel = i
		if v.order[i] == s.Correct {
			v.quizPicked = -1
			v.solve(a)
		} else {
			v.quizPicked = i
			v.tries++
			if v.tries >= 2 {
				v.showHint = true
			}
			v.wrong(a)
			v.refresh(a)
		}
	}
	switch key := k.String(); key {
	case "up", "k":
		v.quizSel = (v.quizSel + n - 1) % n
	case "down", "j":
		v.quizSel = (v.quizSel + 1) % n
	case "enter", "space":
		if v.solved {
			return v.next(a)
		}
		pick(v.quizSel)
	default:
		if d, err := strconv.Atoi(key); err == nil && d >= 1 && d <= n && !v.solved {
			pick(d - 1)
		}
	}
	return nil
}

// ── rendering ───────────────────────────────────────────────────

// firstLine is the first line of markdown as plain text.
func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return plainInline(s)
}

var kindLabel = map[string]string{"do": "PRACTICE", "type": "TYPE IT", "quiz": "QUIZ", "explore": "EXPLORE", "read": "READ"}

func (v *lessonView) refresh(a *App) {
	s := a.sty
	iw := v.lw - 4
	r := a.renderer(iw)
	var b []string
	b = append(b, s.title.Render(v.l.Title)+"  "+s.pill.Render(v.l.Level), s.faint.Render(v.l.Summary), "")
	if strings.TrimSpace(v.l.Intro) != "" {
		b = append(b, s.md(r, v.l.Intro), "")
	}
	if v.err != "" {
		b = append(b, s.bad.Render("sandbox unavailable: "+v.err), "")
	}
	if v.step > 0 {
		b = append(b, s.faint.Render(strings.Repeat("─", iw)))
		for j := 0; j < v.step; j++ {
			mark := s.faint.Render("·")
			if a.st.StepDone(v.l.ID, j) {
				mark = s.ok.Render("✓")
			}
			b = append(b, mark+" "+s.faint.Render(fit(firstLine(v.l.Steps[j].Prompt), iw-2)))
		}
		b = append(b, "")
	}
	st := v.cur()
	label := fmt.Sprintf(" STEP %d/%d · %s ", v.step+1, len(v.l.Steps), kindLabel[st.Kind])
	if v.daily >= 0 {
		label = " DAILY CHALLENGE ·" + label
	}
	v.stepLine = strings.Count(strings.Join(b, "\n"), "\n") + 1
	b = append(b, s.badge.Padding(0).Render(label), "", s.md(r, st.Prompt))
	v.promptEnd = strings.Count(strings.Join(b, "\n"), "\n") + 1
	if v.showHint && st.Hint != "" {
		b = append(b, "", s.warn.Bold(true).Render("󰌵 Hint"), s.md(r, st.Hint))
	}
	if v.showAnswer {
		ans := st.Answer
		if st.Kind == "quiz" {
			ans = plainInline(st.Choices[st.Correct])
		} else if st.Kind == "explore" {
			ans = st.Command
		}
		if ans != "" {
			b = append(b, "", s.info.Bold(true).Render("󰘦 Answer"), s.code.Render(" "+ans+" "))
		}
	}
	if v.solved {
		msg := praise[(v.step+len(v.l.ID))%len(praise)]
		if !graded(st.Kind) {
			msg = "Done."
		}
		if n := v.xpNote(); n != "" {
			msg += "  " + n
		}
		b = append(b, "", s.ok.Render("✓ "+msg))
		if v.dailyXP > 0 {
			b = append(b, s.title.Render(fmt.Sprintf("󰃭 daily challenge done  +%d xp", v.dailyXP)))
		}
		if st.Explain != "" {
			b = append(b, s.md(r, st.Explain))
		}
		next := "continue"
		if v.daily >= 0 {
			next = "back home"
		}
		b = append(b, "", s.keys("enter", next))
	} else {
		hint := map[string]string{
			"do":      "Use the terminal. Checks run after every command.",
			"type":    "Type the command. It is checked, not run.",
			"quiz":    "Pick an answer: ↑↓ and enter, or 1–9.",
			"explore": "Read the real output from your system.",
			"read":    "",
		}[st.Kind]
		if hint != "" {
			b = append(b, "", s.faint.Render(hint))
		}
		if st.Kind == "read" || st.Kind == "explore" {
			b = append(b, "", s.keys("enter", "continue"))
		}
	}
	v.content.SetContent(strings.Join(b, "\n"))
	v.renderTerm(a)
}

func (v *lessonView) renderTerm(a *App) {
	s := a.sty
	w := v.rw - 4
	st := v.cur()
	switch st.Kind {
	case "explore":
		v.term.SetHeight(max(1, v.rh-2))
		v.term.SetContent(s.text.Render(wrap(v.exploreOut, w)))
	case "do":
		h := v.rh - 4
		if len(v.comps) > 1 {
			h--
		}
		v.term.SetHeight(max(1, h))
		var lines []string
		if len(v.entries) == 0 {
			lines = append(lines,
				s.faint.Render("# Private practice shell. Only this lesson's"),
				s.faint.Render("# sandbox home is writable; your system is safe."),
				s.faint.Render("# tab completes · ↑↓ history · ctrl+l clears"), "")
		}
		for _, e := range v.entries {
			if e.cmd != "" {
				lines = append(lines, s.title.Render(e.prompt)+s.bold.Render(e.cmd))
			}
			if out := strings.TrimRight(e.out, "\n"); out != "" {
				lines = append(lines, s.text.Render(wrap(out, w)))
			}
			switch {
			case e.cancelled:
				lines = append(lines, s.faint.Render("^C"))
			case e.timedOut:
				lines = append(lines, s.warn.Render(" stopped after 10s"))
			case e.code != 0 && e.cmd != "":
				lines = append(lines, s.faint.Render(fmt.Sprintf("exit %d", e.code)))
			}
			if e.note != "" {
				lines = append(lines, s.warn.Render(wrap(e.note, w)))
			}
			switch {
			case e.render != nil:
				lines = append(lines, e.render(w, s.pal))
			case strings.TrimSpace(e.egg) != "":
				lines = append(lines, s.info.Render(wrap(strings.TrimRight(e.egg, "\n"), w)))
			}
			if e.pass {
				lines = append(lines, s.ok.Render("✓ check passed"))
			}
		}
		v.term.SetContent(strings.Join(lines, "\n"))
		v.term.GotoBottom()
	}
}

func (v *lessonView) rightPanel(a *App) string {
	s := a.sty
	st := v.cur()
	w, h := v.rw, v.rh
	iw := w - 4
	spin := ""
	if v.busy {
		spin = " " + string([]rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")[a.frame%10]) + " " + v.busyLabel
	}
	switch st.Kind {
	case "do":
		if v.egg != nil {
			return s.panel("Terminal · sandbox", v.egg.View(iw, h-2), w, h, true)
		}
		body := padLines(v.term.View(), v.term.Height())
		if len(v.comps) > 1 {
			var names []string
			for _, c := range v.comps {
				names = append(names, c[strings.LastIndexAny(strings.TrimSuffix(c, "/"), " /")+1:])
			}
			body += "\n" + s.faint.Render(fit(strings.Join(names, "  "), iw))
		}
		body += "\n" + s.faint.Render(strings.Repeat("─", iw)) + "\n" + v.input.View()
		return s.panel("Terminal · sandbox"+spin, body, w, h, true)
	case "type":
		lines := []string{s.faint.Render("Type the command you would run:"), "", v.input.View(), ""}
		switch {
		case v.solved:
			lines = append(lines, s.ok.Render("✓ correct"))
		case v.feedback != "":
			lines = append(lines, s.bad.Render("✗ not quite: ")+s.faint.Render(v.feedback))
			if v.tries >= 2 {
				lines = append(lines, s.faint.Render("hint shown on the left · alt+a reveals the answer"))
			}
		}
		return s.panel("Command", strings.Join(lines, "\n"), w, h, true)
	case "quiz":
		var lines []string
		for i, oi := range v.order {
			c := st.Choices[oi]
			num := fmt.Sprintf(" %d ", i+1)
			var row string
			switch {
			case v.solved && oi == st.Correct:
				row = s.ok.Render(" ✓ ") + " " + s.inline(c, s.ok, iw-6)
			case i == v.quizPicked:
				row = s.bad.Render(" ✗ ") + " " + s.inline(c, s.faint.Strikethrough(true), iw-6)
			case i == v.quizSel && !v.solved:
				row = s.badge.Padding(0).Render(num) + " " + s.inline(c, s.bold, iw-6)
			default:
				row = s.faint.Render(num) + " " + s.inline(c, s.text, iw-6)
			}
			lines = append(lines, indentRest(row, 5))
			if len(st.Choices)*2 <= h-2 {
				lines = append(lines, "")
			}
		}
		return s.panel("Quiz", strings.Join(lines, "\n"), w, h, true)
	case "explore":
		return s.panel("$ "+st.Command+spin, v.term.View(), w, h, true)
	}
	// read: show the lesson's cheat sheet
	var lines []string
	for _, c := range v.l.Cmds {
		head := s.title.Render(c.Name)
		if c.Usage != "" && c.Usage != c.Name {
			head += "  " + s.code.Render(" "+c.Usage+" ")
		}
		lines = append(lines, head)
		lines = append(lines, s.faint.Render(wrap(c.Desc, iw)))
		if c.Example != "" {
			lines = append(lines, s.faint.Render("$ ")+s.text.Render(c.Example))
		}
		lines = append(lines, "")
	}
	if len(lines) == 0 {
		lines = []string{s.faint.Render("Press enter to continue.")}
	}
	return s.panel("Cheat sheet", strings.Join(lines, "\n"), w, h, false)
}

func indentRest(s string, n int) string {
	return strings.ReplaceAll(s, "\n", "\n"+strings.Repeat(" ", n))
}

func (v *lessonView) dots(a *App) string {
	s := a.sty
	var b strings.Builder
	for i := range v.l.Steps {
		switch {
		case i == v.step:
			b.WriteString(s.title.Render("◉"))
		case a.st.StepDone(v.l.ID, i):
			b.WriteString(s.ok.Render("●"))
		default:
			b.WriteString(s.faint.Render("○"))
		}
	}
	return b.String() + s.faint.Render(fmt.Sprintf("  %d/%d", v.step+1, len(v.l.Steps)))
}

func (v *lessonView) view(a *App) string {
	s := a.sty
	body := padLines(v.content.View(), v.lh-2-v.mh)
	if v.mh > 0 {
		body += "\n" + v.mascotStrip(a, v.lw-4, v.mh)
	}
	left := s.panel("Lesson"+v.scrollMark(), body, v.lw, v.lh, false)
	right := v.rightPanel(a)
	var main string
	if v.wide {
		main = lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	} else {
		main = left + "\n" + right
	}
	t := v.l.Track
	crumb := s.faint.Render(t.Icon+"  "+t.Title+"  › ") + s.bold.Render(v.l.Title)
	if v.daily >= 0 {
		crumb = s.faint.Render("󰃭 daily challenge  › ") + s.bold.Render(v.l.Title)
	}
	right2 := v.dots(a)
	if tag := a.comboTag(a.combo); tag != "" {
		right2 = tag + "  " + right2
	}
	return a.header(crumb, right2) + "\n" + main + "\n" + a.footerKeys(v.keyPairs()...)
}

// keyPairs is the footer's key help for the step's current state.
func (v *lessonView) keyPairs() []string {
	if v.egg != nil {
		return []string{"any key", "skip"}
	}
	st := v.cur()
	scroll := v.content.TotalLineCount() > v.content.Height()
	var p []string
	if v.running {
		p = []string{"ctrl+c", "stop"}
		if strings.TrimSpace(st.Hint) != "" && !v.solved {
			p = append(p, "alt+h", "hint")
		}
		if scroll {
			p = append(p, "pgup/dn", "scroll")
		}
		return append(p, "esc", "home")
	}
	switch {
	case st.Kind == "do" && !v.solved:
		p = []string{"enter", "run"}
	case st.Kind == "type" && !v.solved:
		p = []string{"enter", "check"}
	case st.Kind == "quiz" && !v.solved:
		p = []string{"↑↓/1-9", "choose", "enter", "pick"}
	case v.daily >= 0:
		p = []string{"enter", "back home"}
	case v.atIntro && !v.solved && !v.stepInView():
		p = []string{"enter", "to step 1"}
	default:
		p = []string{"enter", "continue"}
	}
	if !v.solved && strings.TrimSpace(st.Hint) != "" {
		p = append(p, "alt+h", "hint")
	}
	if !v.solved && graded(st.Kind) {
		p = append(p, "alt+a", "answer")
	}
	// Scrolling comes before esc: on a small screen the intro is above the
	// fold and the title only says "↑ more".
	if scroll {
		p = append(p, "pgup/dn", "scroll")
	}
	p = append(p, "esc", "home")
	if st.Kind == "do" {
		p = append(p, "alt+r", "reset")
	}
	if v.daily < 0 {
		p = append(p, "alt+←→", "step")
	}
	return p
}

func (a *App) followingLesson(l *lesson.Lesson) *lesson.Lesson {
	found := false
	for _, t := range a.cur.Tracks {
		for _, x := range t.Lessons {
			if found {
				return x
			}
			found = x == l
		}
	}
	return nil
}

func (v *lessonView) doneView(a *App) string {
	s := a.sty
	lvl, frac := a.st.Level()
	nl := a.followingLesson(v.l)
	head := s.ok.Render("✓  Lesson complete")
	if v.finished && !v.helped {
		head += s.faint.Render("  ·  ") + s.title.Render("󰄬 perfect")
	}
	streak := s.faint.Render("󰈸 no streak")
	if n := a.st.CurrentStreak(); n > 0 {
		streak = s.warn.Render(fmt.Sprintf("󰈸 %d-day streak", n))
	}
	lines := []string{
		head,
		"",
		s.bold.Render(v.l.Title),
		s.faint.Render(v.l.Summary),
		"",
		s.title.Render(fmt.Sprintf("+%d xp", v.lessonXP)) + s.faint.Render(" this session") + "    " + streak,
		s.faint.Render(fmt.Sprintf("level %d · %s  ", lvl, progress.Rank(lvl))) + s.bar(20, frac, s.accent),
	}
	if v.best >= 3 {
		lines = append(lines, s.hot.Render(fmt.Sprintf("󰈸 best combo x%d", v.best)))
	}
	lines = append(lines, "")
	if nl != nil {
		lines = append(lines, s.faint.Render("up next  ")+s.text.Render(nl.Track.Icon+"  "+nl.Title))
	}
	lines = append(lines, "", s.keys("enter", "next lesson", "r", "review", "esc", "home"))
	bodyH := a.h - 2
	w := doneBoxW(a.w)
	iw := w - 4
	for i, l := range lines {
		lines[i] = lipgloss.PlaceHorizontal(iw, lipgloss.Center, exact(l, min(lipgloss.Width(l), iw)))
	}
	if a.st.Settings.Mascot && bodyH >= len(lines)+2+mascot.Height()+1 {
		say := strings.Split(a.sayFit(v.mood, a.mascotFrame(), v.say, iw, mascot.Height()+3), "\n")
		sw := 0
		for _, l := range say {
			sw = max(sw, lipgloss.Width(l))
		}
		pad := strings.Repeat(" ", max(0, (iw-sw)/2))
		for i, l := range say {
			say[i] = pad + l
		}
		if bodyH >= len(lines)+len(say)+3 {
			lines = append(append(say, ""), lines...)
		}
	}
	box := s.panel("", strings.Join(lines, "\n"), w, min(len(lines)+2, bodyH), true)
	body := lipgloss.Place(a.w, bodyH, lipgloss.Center, lipgloss.Center, box)
	return a.header(s.faint.Render(v.l.Track.Icon+"  "+v.l.Track.Title), "") + "\n" + body + "\n" + a.footer("")
}

// doneBoxW is the width of the lesson-complete box on a w-wide screen.
func doneBoxW(w int) int { return min(w-4, 72) }

// padLines returns exactly n lines of s (cut or padded with empty lines).
func padLines(s string, n int) string {
	if n <= 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	for len(lines) < n {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// bottomAlign pads a block with empty lines on top to exactly n lines
// (keeping the last n when it is taller).
func bottomAlign(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	for len(lines) < n {
		lines = append([]string{""}, lines...)
	}
	return strings.Join(lines, "\n")
}
