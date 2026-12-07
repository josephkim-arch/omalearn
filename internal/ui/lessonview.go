package ui

import (
	"context"
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/eggs"
	"github.com/josephkim-arch/omalearn/v2/internal/fx"
	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
	"github.com/josephkim-arch/omalearn/v2/internal/sandbox"
	"github.com/josephkim-arch/omalearn/v2/internal/sound"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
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

	input textinput.Model

	entries    []termEntry
	histIdx    int
	histDraft  string // line typed before Up; Down past the newest restores it
	comps      []string
	compPrefix string   // input value when comps was populated (live refilter anchor)
	compAll    []string // full candidate list for empty-word command completion
	compEmpty  bool     // true when comps came from an empty-word lesson-heads Tab

	rs          bool // reverse-i-search open (do steps only)
	rsQuery     string
	rsLastQuery string // last non-empty search query, recalled on empty ctrl+r
	rsIdx       int    // index in a.shellHist of shown match; len(a.shellHist) = none yet
	rsMatched   string // command line of the active match (empty if nothing ever matched)
	rsFail      bool   // no (older) match
	rsDraft     string // input value when search opened
	rsDraftAt   int    // cursor position when search opened

	showHint, showAnswer, solved bool
	tries                        int
	stalls                       int // exit-0 failed attempts on current do step (no miss)
	lastTypeMiss                 string
	quizSel                      int
	quizWrong                    map[int]bool // every wrong pick this visit
	quizLastWrong                int          // display index of most recent wrong pick (-1: none)
	exploreOut                   string
	order                        []int // shuffled quiz choice order
	quizSeed                     uint64

	// Per step index, for this session (survive alt+r and stepping away):
	missed   map[int]bool // a wrong try, hint or answer: not first-try
	hinted   map[int]bool // hint event recorded
	answered map[int]bool // answer event recorded
	helped   bool         // a hint or answer was revealed this session (not Perfect)
	best     int          // best combo reached in this lesson view
	finished bool         // the lesson was finished in this session
	dailyWon bool         // daily challenge completed in this view

	busy       bool
	running    bool               // a practice command is running (mascot thinks)
	stop       context.CancelFunc // cancels the running command
	live       *sandbox.Live      // its output so far, shown while it runs
	cancelled  bool               // ctrl+c was pressed while it ran
	busyLabel  string
	prepping   bool               // the sandbox is being prepared for this step
	prepCancel context.CancelFunc // cancels in-flight sandbox prep
	exploring  bool               // the explore command is running

	// View states over the steps (never step indexes: progress is keyed by
	// step): the Guide over anything.
	guide               int // the Guide's tab + 1 (0: closed)
	guideSel            int // the Steps tab's cursor (-1 = Start from beginning)
	guideQ              textinput.Model
	guideFind           bool     // Guide › Commands search field focused
	guideHits           []cmdHit // ranked hits for guideQ (non-empty query)
	guideHitSel         int      // selected hit index in guideHits
	doneSel             int      // the Done screen's button cursor
	freshSandbox        bool
	confirmRestart      bool
	confirmRestartUntil time.Time
	welcome             string
	fb                  int    // fbNone, fbWrong, fbNeutral, fbTimeout
	fbCode              int    // the failed command's exit code
	fbDiag              string // check-aware or error-class diagnostic message
	fbHW, sepHW         int    // high-water marks of strip rows and the blank rows between them this step

	// Scrolling: offsets, and the limits and visible rows at the last render
	// (lessoncard.go); a page is the visible rows less one.
	bodyOff, bodyMax, bodyVis    int // read text
	stripOff, stripMax, stripVis int // scrollable strip (explanation, hint or answer)
	guideOff, guideMax, guideVis int
	outOff, outMax, outVis       int // explore output, from the top
	shellUp, shellMax, shellVis  int // practice shell, rows up from the bottom

	shell     []string // practice shell scrollback, wrapped to shellW
	out       []string // explore output, wrapped to outW
	shellW    int
	outW      int
	stepEntry int               // index in entries where this step's output started
	stepRows  int               // rendered shell lines produced by entries >= stepEntry
	lastRows  int               // the newest of those entries' lines
	shellHW   int               // high-water mark of stepRows this step (<= shellCap)
	mdc       map[string]string // rendered markdown by width and source
	mdW       int               // screen width mdc was rendered for

	egg     eggs.Anim  // easter egg animation playing in the terminal panel
	eggOut  *termEntry // its static output, printed when it ends
	eggNote *termEntry // a Run egg's text, printed after the command's output

	mood       mascot.Mood
	say        string
	lastInput  time.Time
	sleepArmed bool

	footY    int    // screen row of the footer
	reachKey [5]int // what reachH was measured for
	reachH   int    // how tall the step's card can get (see reach)
	railY    int    // screen row of the progress rail (and Guide top border)
	cardRect [4]int // the card (or Guide) at the last render: x, y, w, h
	doneRect [4]int // the Done card at the last render: x, y, w, h
	// cardRect is both boxes and the gap between them. cardRows are its rows
	// (from the question box's top border) of the answer box's first content
	// row, just after the choices or type line, and just after the output or
	// shell; cardTask is the row just after the task, cardQEnd the answer
	// box's top border.
	cardRows [3]int
	cardQEnd int
	cardTask int
	cardBtn  int // the button's row
	qH       int // question box height at the last render
}

type prepDoneMsg struct {
	v    *lessonView // the view that started prep (nil in tests: any)
	step int
	errs []string
}
type runDoneMsg struct {
	v   *lessonView // the view that started the run (nil in tests: any)
	res sandbox.Result
}
type exploreDoneMsg struct {
	v    *lessonView // the view that started explore (nil in tests: any)
	step int
	out  string
}

// sleepCheck fires once, sleepAfter after the last input, for one lesson view.
type sleepCheck struct{ v *lessonView }

// newLessonView opens a lesson. daily >= 0 opens it on that step as the
// daily challenge (one step, then back home); -1 resumes the lesson unless
// fresh is true, in which case it starts at step 1 with a clean sandbox.
func newLessonView(a *App, l *lesson.Lesson, daily int, fresh bool) (*lessonView, tea.Cmd) {
	return newLessonViewAt(a, l, daily, -1, fresh)
}

func newLessonViewAt(a *App, l *lesson.Lesson, daily, startStep int, fresh bool) (*lessonView, tea.Cmd) {
	v := &lessonView{l: l, daily: daily, mood: mascot.Wave, lastInput: time.Now(),
		quizSeed: uint64(a.fx.nextSeed()), quizLastWrong: -1,
		missed: map[int]bool{}, hinted: map[int]bool{}, answered: map[int]bool{}}
	sandboxID := l.ID
	if daily >= 0 && daily < len(l.Steps) {
		sandboxID = "daily-" + l.ID
	}
	box, err := sandbox.Open(sandboxID)
	if err != nil {
		v.err = err.Error()
	}
	v.box = box
	v.input = a.sty.input("$ ")
	v.guideQ = a.sty.input("❯ ")
	v.syncGuidePlaceholder(a)
	v.guideQ.Blur()
	start := 0
	if daily >= 0 && daily < len(l.Steps) {
		start = daily
		fresh = false
	} else {
		v.daily = -1
		if startStep >= 0 && startStep < len(l.Steps) {
			start = startStep
		} else if fresh {
			v.freshSandbox = true
		} else if a.st.Finished[l.ID] == "" {
			for i := range l.Steps {
				if !a.st.StepDone(l.ID, i) {
					start = i
					break
				}
			}
		}
		a.st.LastLesson = l.ID
	}
	a.record(progress.Event{Kind: "lesson_start", Lesson: l.ID, Track: l.Track.ID})
	// enter clears the greeting and the view states, so they come after it;
	// lessons open directly on an interactive step (no Briefing wall).
	cmd := v.enter(a, start)
	v.mood = mascot.Wave
	switch {
	case v.daily >= 0:
		v.say = "Daily challenge: one sharp step. Let's go."
	case start == 0:
		v.say = mascot.Line("welcome", a.fx.nextSeed())
		switch {
		case fresh && a.st.Finished[l.ID] == "" && a.st.Count(l.ID) > 0:
			v.say = "Starting from step 1 — clean sandbox, your progress stays safe."
		case a.st.Finished[l.ID] != "":
			v.say = "Back for another lap? Every rep sharpens the reflexes."
		}
	default:
		v.say = fmt.Sprintf("Welcome back. Picking up at step %d of %d — let's roll.", start+1, len(l.Steps))
		v.welcome = fmt.Sprintf("Welcome back — step %d of %d.", start+1, len(l.Steps))
	}
	a.react()
	return v, tea.Batch(cmd, v.armSleep(a))
}

func (v *lessonView) cur() *lesson.Step { return &v.l.Steps[v.step] }

// layout sizes the input and the scrollback for the current state and
// screen, and re-wraps the shell and output.
func (v *lessonView) layout(a *App) {
	st := v.cur()
	cw := cardW(a.w)
	v.shellW, v.outW = max(1, cw-4), max(1, cw-4)
	if v.box != nil && a.w > 0 && v.shellW > 0 {
		v.box.SetCols(v.shellW)
	}
	pw := lipgloss.Width(v.input.Prompt)
	if st.Kind == "type" {
		v.input.SetWidth(max(1, cw-4-pw-3))
	} else {
		v.input.SetWidth(max(1, v.shellW-pw-1))
	}
	gpw := lipgloss.Width(v.guideQ.Prompt)
	v.guideQ.SetWidth(max(4, v.shellW-gpw-18))
	if a.w != v.mdW {
		v.mdc, v.mdW, v.fbHW, v.sepHW = nil, a.w, 0, 0
	}
	v.renderTerm(a)
}

func (v *lessonView) restyle(a *App) {
	p, val, ph := v.input.Prompt, v.input.Value(), v.input.Placeholder
	focused := v.input.Focused()
	v.input = a.sty.input(p)
	v.input.SetValue(val)
	v.input.Placeholder = ph
	if focused {
		v.input.Focus()
	}
	gqVal := v.guideQ.Value()
	v.guideQ = a.sty.input("❯ ")
	v.guideQ.SetValue(gqVal)
	v.syncGuidePlaceholder(a)
	if v.guideFind {
		v.guideQ.Focus()
	} else {
		v.guideQ.Blur()
	}
	v.mdc = nil
	v.layout(a)
}

func (v *lessonView) syncInputPlaceholder() {
	if v.cur().Kind != "do" {
		return
	}
	if v.solved && v.input.Value() == "" {
		if v.daily >= 0 {
			v.input.Placeholder = "enter goes home · or type another command"
		} else {
			v.input.Placeholder = "enter continues · or type another command"
		}
		return
	}
	v.input.Placeholder = "type a command…"
}

func (v *lessonView) syncGuidePlaceholder(a *App) {
	total := len(getCmdIndex(a.cur).all)
	if v.guideFind {
		if total > 0 {
			v.guideQ.Placeholder = fmt.Sprintf("search all %d commands…", total)
		} else {
			v.guideQ.Placeholder = "search commands…"
		}
		return
	}
	if total > 0 {
		v.guideQ.Placeholder = fmt.Sprintf("/ search all %d commands", total)
	} else {
		v.guideQ.Placeholder = "/ search commands"
	}
}

func (v *lessonView) promptStr() string {
	if v.box == nil {
		return "$ "
	}
	return v.box.PromptPath() + " $ "
}

// wantsInput: the step takes typing (the practice shell; a type step until
// it is solved).
func (v *lessonView) wantsInput() bool {
	k := v.cur().Kind
	return k == "do" || k == "type" && !v.solved
}

// enter moves to step i and prepares the sandbox and any explore output. It
// closes the Guide and clears DHH's line.
func (v *lessonView) enter(a *App, i int) tea.Cmd {
	a.fx.dropSweeps()
	v.cancelPrep()
	v.step = i
	v.guide, v.welcome, v.confirmRestart = 0, "", false
	v.guideFind = false
	v.guideQ.Blur()
	v.guideQ.SetValue("")
	v.guideHits = nil
	v.guideHitSel = 0
	v.showHint, v.showAnswer, v.solved = false, false, false
	v.tries, v.stalls, v.lastTypeMiss = 0, 0, ""
	v.fb, v.fbCode, v.fbDiag, v.fbHW, v.sepHW = fbNone, 0, "", 0, 0
	v.quizSel, v.quizWrong, v.quizLastWrong, v.exploreOut = 0, map[int]bool{}, -1, ""
	v.bodyOff, v.stripOff, v.outOff, v.shellUp = 0, 0, 0, 0
	v.stepEntry, v.shellHW = len(v.entries), 0
	v.mood, v.say = mascot.Idle, ""
	v.clearComps()
	v.resetRS()
	v.histIdx = len(a.shellHist)
	v.histDraft = ""
	v.input.SetValue("")
	v.input.Placeholder = ""
	s := v.cur()
	var cmds []tea.Cmd
	switch s.Kind {
	case "do":
		v.input.Prompt = v.promptStr()
		v.syncInputPlaceholder()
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
		rng := rand.New(rand.NewPCG(v.quizSeed, uint64(v.step)+1))
		rng.Shuffle(len(v.order), func(x, y int) { v.order[x], v.order[y] = v.order[y], v.order[x] })
	}
	v.layout(a)
	v.busy, v.prepping, v.exploring = false, false, false
	a.stopSpin()
	if v.box != nil && v.needsSandbox(i) {
		force := v.freshSandbox
		v.freshSandbox = false
		ctx, cancel := context.WithCancel(context.Background())
		v.prepCancel = cancel
		v.busy, v.busyLabel, v.prepping = true, "preparing sandbox", true
		cmds = append(cmds, prepCmdContext(ctx, v, v.box, v.l, i, force), a.startSpin())
	}
	if s.Kind == "explore" {
		v.busy, v.busyLabel, v.exploring = true, "running", true
		cmds = append(cmds, exploreCmd(v, i, s.Command, v.outW), a.startSpin())
	}
	return tea.Batch(cmds...)
}

// openGuide opens the Guide on Briefing. The input waits, keeping its text.
func (v *lessonView) openGuide(a *App) {
	a.playCue(sound.CueOpen)
	v.resetRS()
	v.guide, v.guideOff, v.guideSel = 1, 0, v.step
	v.blurGuideFind(a)
	v.confirmRestart = false
	v.input.Blur()
	v.layout(a)
}

// openGuideSearch opens the Guide directly on the Commands tab with the search
// field focused, preserving the step's input while the Guide is open.
func (v *lessonView) openGuideSearch(a *App) tea.Cmd {
	v.resetRS()
	if v.guide == 0 {
		a.playCue(sound.CueOpen)
		v.guideSel = v.step
		v.confirmRestart = false
		v.input.Blur()
	} else if v.guide != 2 || !v.guideFind {
		a.playCue(sound.CueTick)
	}
	v.guide = 2 // Commands tab
	v.guideFind = true
	v.syncGuidePlaceholder(a)
	cmd := v.guideQ.Focus()
	v.refreshGuideHits(a)
	v.layout(a)
	return cmd
}

func (v *lessonView) blurGuideFind(a *App) {
	v.guideFind = false
	v.guideQ.Blur()
	v.syncGuidePlaceholder(a)
}

// refreshGuideHits recomputes ranked command matches for guideQ, keeping this
// lesson's commands first unless another lesson holds a stronger exact,
// first-word, prefix, or whole-word command-name match (e.g. "ps" -> "ps aux").
func (v *lessonView) refreshGuideHits(a *App) {
	q := strings.TrimSpace(v.guideQ.Value())
	if q == "" {
		v.guideHits = nil
		v.guideHitSel = 0
		v.guideOff = 0
		return
	}
	raw := getCmdIndex(a.cur).search(q, v.l)
	if len(raw) > 0 && (raw[0].inHere || raw[0].tier > tierNameWord) {
		here := make([]cmdHit, 0, len(raw))
		other := make([]cmdHit, 0, len(raw))
		for _, h := range raw {
			if h.inHere {
				here = append(here, h)
			} else {
				other = append(other, h)
			}
		}
		if v.l != nil && len(here) > 1 {
			order := make(map[*lesson.Cmd]int, len(v.l.Cmds))
			for i := range v.l.Cmds {
				order[&v.l.Cmds[i]] = i
			}
			slices.SortStableFunc(here, func(x, y cmdHit) int {
				if tx, ty := min(x.tier, tierUsageEx), min(y.tier, tierUsageEx); tx != ty {
					return tx - ty
				}
				return order[x.cmd] - order[y.cmd]
			})
		}
		v.guideHits = append(here, other...)
	} else {
		v.guideHits = raw
	}
	v.guideHitSel = 0
	v.guideOff = 0
}

func (v *lessonView) closeGuide(a *App) tea.Cmd {
	a.playCue(sound.CueBack)
	v.guide = 0
	v.blurGuideFind(a)
	v.guideQ.SetValue("")
	v.guideHits = nil
	v.guideHitSel = 0
	v.guideOff = 0
	v.layout(a)
	if v.wantsInput() {
		return v.input.Focus()
	}
	return nil
}

// resized re-lays out after a terminal resize (offsets are clamped when
// drawn; the question is pinned, so the step stays in view).
func (v *lessonView) resized(a *App) { v.layout(a) }

func (v *lessonView) needsSandbox(i int) bool {
	for j := 0; j <= i; j++ {
		if v.l.Steps[j].Kind == "do" {
			return true
		}
	}
	return false
}

// lessonSig returns a deterministic signature of a lesson's step kinds,
// setups, and answers so cached sandboxes reset when steps change.
func lessonSig(l *lesson.Lesson) string {
	h := sha256.New()
	for _, st := range l.Steps {
		h.Write([]byte(st.Kind))
		h.Write([]byte{0})
		h.Write([]byte(st.Answer))
		h.Write([]byte{0})
		for _, c := range st.Setup {
			h.Write([]byte(c))
			h.Write([]byte{1})
		}
		h.Write([]byte{2})
	}
	return fmt.Sprintf("%x", h.Sum(nil)[:8])
}

func (v *lessonView) cancelPrep() {
	if v.prepCancel != nil {
		v.prepCancel()
		v.prepCancel = nil
	}
}

func prepCmd(v *lessonView, b *sandbox.Box, l *lesson.Lesson, i int, forceReset bool) tea.Cmd {
	return prepCmdContext(context.Background(), v, b, l, i, forceReset)
}

func prepCmdContext(ctx context.Context, v *lessonView, b *sandbox.Box, l *lesson.Lesson, i int, forceReset bool) tea.Cmd {
	return func() tea.Msg {
		if ctx.Err() != nil {
			return prepDoneMsg{v: v, step: i}
		}
		var errs []string
		sig := lessonSig(l)
		applied, err := strconv.Atoi(b.Get("applied"))
		if err != nil {
			applied = -1
		}
		storedSig := b.Get("sig")
		sigMismatch := (storedSig != "" && storedSig != sig) || (storedSig == "" && (applied >= 0 || b.Get("setup-0") != ""))
		// Going back, starting fresh, reopening a finished lesson, or cached
		// sandbox from another lesson revision: rebuild from scratch.
		if forceReset || applied >= i || sigMismatch {
			if ctx.Err() != nil {
				return prepDoneMsg{v: v, step: i}
			}
			if err := b.Reset(); err != nil {
				errs = append(errs, err.Error())
			}
			applied = -1
		}
		if ctx.Err() != nil {
			return prepDoneMsg{v: v, step: i}
		}
		if b.Get("sig") != sig {
			b.Set("sig", sig)
		}
		setup := func(j int) bool {
			if ctx.Err() != nil {
				return false
			}
			key := fmt.Sprintf("setup-%d", j)
			if b.Get(key) != "" {
				return true
			}
			for _, c := range l.Steps[j].Setup {
				if ctx.Err() != nil {
					return false
				}
				if r := b.SetupContext(ctx, c); r.Code != 0 {
					if ctx.Err() != nil {
						return false
					}
					errs = append(errs, fmt.Sprintf("setup %q: %s", c, strings.TrimSpace(r.Output)))
				}
			}
			if ctx.Err() != nil {
				return false
			}
			b.Set(key, "1")
			return true
		}
		// Fast-forward: replay earlier do steps so this one starts from the right state.
		for j := applied + 1; j < i; j++ {
			if ctx.Err() != nil {
				return prepDoneMsg{v: v, step: i}
			}
			if l.Steps[j].Kind != "do" {
				continue
			}
			if !setup(j) {
				return prepDoneMsg{v: v, step: i}
			}
			b.RunContext(ctx, l.Steps[j].Answer)
			if ctx.Err() != nil {
				return prepDoneMsg{v: v, step: i}
			}
			b.Set("applied", strconv.Itoa(j))
		}
		if ctx.Err() != nil {
			return prepDoneMsg{v: v, step: i}
		}
		if i-1 > applied {
			b.Set("applied", strconv.Itoa(i-1))
		}
		if l.Steps[i].Kind == "do" {
			if !setup(i) {
				return prepDoneMsg{v: v, step: i}
			}
		}
		return prepDoneMsg{v: v, step: i, errs: errs}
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

func exploreCmd(v *lessonView, i int, c string, cols int) tea.Cmd {
	return func() tea.Msg {
		out, err := sandbox.Explore(c, cols)
		if strings.TrimSpace(out) == "" {
			out = "(no output)"
		}
		if err != nil {
			out = strings.TrimRight(out, "\n") + "\n\n[" + err.Error() + "]"
		}
		return exploreDoneMsg{v: v, step: i, out: out}
	}
}

var (
	interactive    = regexp.MustCompile(`^(sudo\s+)?(vim?|nvim|nano|micro|helix|hx|htop|btop|top|less|more|ssh|python3?|bash|sh|fish|zsh)$`)
	interactiveTUI = regexp.MustCompile(`^(sudo\s+)?(vim?|nvim|nano|micro|helix|hx|htop|btop)(\s|$)`)
)

func isInteractiveCmd(line string) bool {
	line = strings.TrimSpace(line)
	if interactive.MatchString(line) || interactiveTUI.MatchString(line) {
		return true
	}
	for _, seg := range splitShellSegments(line) {
		if interactive.MatchString(seg) || interactiveTUI.MatchString(seg) {
			return true
		}
	}
	return false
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

// ── solving ─────────────────────────────────────────────────────

func (v *lessonView) trackID() string {
	if v.l.Track == nil {
		return ""
	}
	return v.l.Track.ID
}

// autoRevealHint reveals the current step's hint after repeated misses/stalls
// and marks the step as hinted so toggling the hint off and back on never
// falsely charges a miss.
func (v *lessonView) autoRevealHint() {
	if strings.TrimSpace(v.cur().Hint) == "" {
		return
	}
	v.showHint = true
	if v.hinted == nil {
		v.hinted = map[int]bool{}
	}
	v.hinted[v.step] = true
}

// miss marks the current step as not first-try and breaks the combo.
func (v *lessonView) miss(a *App) {
	v.missed[v.step] = true
	a.combo = 0
}

// wrong records a wrong attempt.
func (v *lessonView) wrong(a *App) {
	v.miss(a)
	a.playCue(sound.CueWrong)
	v.fb, v.stripOff = fbWrong, 0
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
	v.stalls = 0
	v.fb, v.fbDiag, v.fbHW, v.sepHW, v.lastTypeMiss, v.quizLastWrong, v.stripOff = fbNone, "", 0, 0, "", -1, 0
	s := v.cur()
	switch s.Kind {
	case "type":
		v.input.Blur() // the answer stays in its box, ticked
	case "do":
		v.syncInputPlaceholder()
	}
	id := v.l.ID
	wasDone := a.st.StepDone(id, v.step)
	wasFinished := a.st.Finished[id] != ""
	card := ""
	if s.IsCard() {
		card = lesson.CardID(v.l, v.step)
	}
	// A replayed step (the daily challenge) must not move "continue".
	if !wasDone {
		a.st.CompleteStep(id, v.step, len(v.l.Steps), 0, card)
	}
	// If this daily challenge step is also a due review card, grade it so
	// Review won't ask the exact same card again today.
	if v.daily == v.step && card != "" && slices.Contains(a.st.Due(), card) {
		a.st.Review(card, !v.missed[v.step])
	}
	if s.Kind == "do" && v.box != nil {
		if cur, err := strconv.Atoi(v.box.Get("applied")); err != nil || cur < v.step {
			v.box.Set("applied", strconv.Itoa(v.step))
		}
	}
	first := graded(s.Kind) && !v.missed[v.step]
	mood, ev := mascot.Happy, "correct"
	dailyWin := v.daily == v.step && !a.st.DailyDone()
	if dailyWin {
		v.dailyWon = true
	}
	if !wasDone {
		// Only fresh completions count toward streaks and combos.
		if first {
			a.combo++
			v.best = max(v.best, a.combo)
			a.flare()
			if a.combo >= 3 && (a.combo == 3 || a.combo%5 == 0) {
				mood = mascot.Wow
			}
		}
		a.record(progress.Event{Kind: "step", Lesson: id, Track: v.trackID(), StepKind: s.Kind, FirstTry: first, Combo: a.combo})
		if graded(s.Kind) {
			x, y, w, h := v.celebrateRect(a)
			a.celebrate("step", "", "", x, y, w, h)
		}
	}
	if !dailyWin {
		if graded(s.Kind) {
			a.playCombo(a.combo)
		} else {
			a.playCue(sound.CueOpen)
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
	if dailyWin {
		a.st.CompleteDaily()
		a.record(progress.Event{Kind: "daily"})
		a.playCue(sound.CueTrophy)
		mood = mascot.Cheer
		if a.effectsOn() {
			a.celebrate("daily", "DAILY DONE", "see you tomorrow")
		} else {
			a.flash("daily challenge done")
		}
	}
	if graded(s.Kind) || ev == "lesson" {
		v.setMood(a, mood, ev)
		if mood == mascot.Wow {
			v.say = fmt.Sprintf("x%d combo! %s", a.combo, v.say)
		}
	}
	a.save()
}

func (v *lessonView) next(a *App) tea.Cmd {
	if v.daily >= 0 {
		return v.leave(a)
	}
	if v.step+1 < len(v.l.Steps) {
		a.playCue(sound.CueTick)
		v.mood, v.say = mascot.Idle, ""
		return v.enter(a, v.step+1)
	}
	a.fx.dropSweeps()
	v.resetRS()
	a.scr = scrDone
	v.doneSel = 0
	v.input.Blur()
	v.mood, v.say = mascot.Cheer, mascot.Line("lesson", a.fx.nextSeed())
	a.react()
	a.flushHeld()
	return nil
}

// restartFresh resets the sandbox and restarts this lesson at step 1.
func (v *lessonView) restartFresh(a *App) tea.Cmd {
	if v.daily >= 0 || v.busy {
		return nil
	}
	a.playCue(sound.CueOpen)
	v.freshSandbox = true
	v.entries, v.stepEntry, v.shellHW = nil, 0, 0
	cmd := v.enter(a, 0)
	v.mood = mascot.Wave
	v.say = "Starting from step 1 — clean sandbox, your progress stays safe."
	a.react()
	a.flash("started from step 1")
	return cmd
}

func (v *lessonView) backLabel(a *App) string {
	switch a.lessonBack {
	case scrTracks:
		return "Tracks"
	case scrCheats:
		return "Cheat sheet"
	default:
		return "Home"
	}
}

func (v *lessonView) doneActions(a *App) []string {
	back := v.backLabel(a)
	if a.followingLesson(v.l) != nil {
		return []string{"Next lesson", "Review", back}
	}
	return []string{back, "Review"}
}

func (v *lessonView) leave(a *App) tea.Cmd {
	a.playCue(sound.CueBack)
	if v.running {
		v.cancel() // don't leave it running unseen
	}
	v.cancelPrep()
	a.fx.dropSweeps()
	// Whatever is in flight (run, sandbox prep, explore) is dropped with the
	// view; not busy any more, so the spinner stops on the next screen.
	v.busy, v.running, v.prepping, v.exploring = false, false, false, false
	v.confirmRestart = false
	v.resetRS()
	a.stopSpin()
	a.held = nil // never leak an unshown lesson/track banner onto another screen
	a.fx.setKeep()
	a.save()
	switch a.lessonBack {
	case scrTracks:
		a.openTracks()
		return nil
	case scrCheats:
		if a.cs != nil {
			a.scr = scrCheats
			return a.cs.input.Focus()
		}
	}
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
		if msg.v != nil && msg.v != v {
			return nil // prep from a lesson view that was left
		}
		if msg.step == v.step {
			v.cancelPrep()
			// an explore step stays busy until its output is in too
			v.prepping, v.busy, v.busyLabel = false, v.exploring, "running"
			if !v.busy {
				a.stopSpin()
			}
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
		a.stopSpin()
		if v.stop != nil {
			v.stop()
			v.stop = nil
		}
		r := msg.res
		// a command that finished before the kill landed keeps its result
		cancelled := v.cancelled && r.Code != 0 && !r.TimedOut
		v.cancelled = false
		e := termEntry{prompt: v.input.Prompt, cmd: r.Command, out: r.Output, code: r.Code, timedOut: r.TimedOut, cancelled: cancelled}
		s := v.cur()
		pass, diag := false, ""
		if s.Kind == "do" && !v.solved && !cancelled && v.box != nil {
			pass, diag = v.box.Diagnose(s, &r)
		}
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
		v.shellUp = 0
		v.input.Prompt = v.promptStr()
		v.renderTerm(a)
		switch {
		case cancelled:
			a.playCue(sound.CueBack)
			if v.mood == mascot.Think {
				v.mood = mascot.Idle
			}
		case pass:
			v.solve(a)
		case s.Kind == "do" && !v.solved && r.TimedOut:
			v.fbCode = r.Code
			v.fbDiag = ""
			if isAttempt(r.Command, s.Answer) {
				v.tries++
				if v.tries >= 2 {
					v.autoRevealHint()
				}
				v.wrong(a)
			} else {
				a.playCue(sound.CueTick)
				if v.mood == mascot.Think {
					v.mood = mascot.Idle
				}
			}
			v.fb = fbTimeout
		case s.Kind == "do" && !v.solved && r.Code != 0:
			errDiag := diagnoseShellErrorIn(v.box, r.Command, r.Output, r.Code, v.l.Cmds)
			if isAttempt(r.Command, s.Answer) {
				v.tries++
				if v.tries >= 2 {
					v.autoRevealHint()
				}
				v.fbCode = r.Code
				v.fbDiag = errDiag
				v.wrong(a)
			} else {
				// Exploratory command failed: diagnose without breaking combo or recording a miss.
				v.fb = fbNeutral
				v.fbCode = r.Code
				v.fbDiag = errDiag
				a.playCue(sound.CueTick)
				if v.mood == mascot.Think {
					v.mood = mascot.Idle
				}
			}
		case s.Kind == "do" && !v.solved:
			// it ran, but the checks fail: check-aware neutral note, no combo break
			if isAttempt(r.Command, s.Answer) {
				v.stalls++
				if v.stalls >= 2 {
					v.autoRevealHint()
				}
			}
			v.fb = fbNeutral
			v.fbDiag = diag
			a.playCue(sound.CueTick)
			if v.mood == mascot.Think {
				v.mood = mascot.Idle
			}
		case v.mood == mascot.Think:
			v.mood = mascot.Idle
		}
		v.input.Prompt = v.promptStr()
		v.layout(a)
		return nil
	case exploreDoneMsg:
		if msg.v != nil && msg.v != v {
			return nil // explore output from a lesson view that was left
		}
		if msg.step == v.step {
			v.exploring, v.busy, v.busyLabel = false, v.prepping, "preparing sandbox"
			if !v.busy {
				a.stopSpin()
			}
			v.exploreOut, v.outOff = msg.out, 0
			v.layout(a)
		}
		return nil
	case tea.PasteMsg:
		if v.guide > 0 {
			if v.guideTab() == "Commands" && v.guideFind {
				prev := v.guideQ.Value()
				var cmd tea.Cmd
				v.guideQ, cmd = v.guideQ.Update(msg)
				if v.guideQ.Value() != prev {
					v.refreshGuideHits(a)
				}
				return cmd
			}
			return nil
		}
		if v.rs && v.egg == nil && !v.busy {
			v.rsPaste(a, msg.Content)
			return nil
		}
		if v.input.Focused() && v.egg == nil {
			v.clearComps()
			var cmd tea.Cmd
			v.input, cmd = v.input.Update(msg)
			v.syncInputPlaceholder()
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
		acts := v.doneActions(a)
		n := len(acts)
		v.doneSel = max(0, min(v.doneSel, n-1))
		switch k.String() {
		case "left", "h", "up", "k", "shift+tab":
			v.doneSel = (v.doneSel + n - 1) % n
			a.playCue(sound.CueTick)
		case "right", "l", "down", "j", "tab":
			v.doneSel = (v.doneSel + 1) % n
			a.playCue(sound.CueTick)
		case "enter", "space":
			switch acts[v.doneSel] {
			case "Next lesson":
				if nl := a.followingLesson(v.l); nl != nil {
					a.playCue(sound.CueOpen)
					return a.openLessonFrom(nl, false, a.lessonBack)
				}
				return v.leave(a)
			case "Review":
				a.playCue(sound.CueOpen)
				return a.openReview()
			default:
				return v.leave(a)
			}
		case "n":
			if nl := a.followingLesson(v.l); nl != nil {
				a.playCue(sound.CueOpen)
				return a.openLessonFrom(nl, false, a.lessonBack)
			}
			return v.leave(a)
		case "r":
			a.playCue(sound.CueOpen)
			return a.openReview()
		case "esc", "q":
			return v.leave(a)
		}
		return nil
	}
	v.welcome = "" // the resume note stays until the first key
	ks := k.String()
	isRestartChord := ks == "shift+enter" || ks == "alt+enter"
	if !isRestartChord {
		v.confirmRestart = false
	}
	if v.rs {
		if consumed, cmd := v.rsKey(a, k); consumed {
			return cmd
		}
	}
	// The Guide opens and closes even while a command runs (ctrl+c still
	// stops it: the App handles that first).
	if ks == "alt+g" || ks == "f6" {
		if v.guide > 0 {
			return v.closeGuide(a)
		}
		v.openGuide(a)
		return nil
	}
	if ks == "alt+/" || ks == "f7" {
		return v.openGuideSearch(a)
	}
	if v.guide > 0 {
		return v.guideKey(a, k)
	}
	if ks == "esc" {
		return v.leave(a)
	}
	if isRestartChord && !v.busy && v.daily < 0 && v.step > 0 && strings.TrimSpace(v.input.Value()) == "" {
		if v.confirmRestart && time.Now().Before(v.confirmRestartUntil) {
			v.confirmRestart = false
			return v.restartFresh(a)
		}
		v.confirmRestart = true
		a.flash("Press shift+enter again to restart lesson")
		v.confirmRestartUntil = a.noteUntil
		a.playCue(sound.CueTick)
		return nil
	}
	v.confirmRestart = false
	s := v.cur()
	switch ks {
	case "alt+h", "f1":
		if strings.TrimSpace(s.Hint) == "" || s.Kind == "read" || s.Kind == "explore" {
			return nil
		}
		v.showHint, v.stripOff = !v.showHint, 0
		if v.showHint {
			a.playCue(sound.CueHint)
		}
		if v.showHint && !v.hinted[v.step] && !v.solved {
			v.hinted[v.step], v.helped = true, true
			v.miss(a)
			a.record(progress.Event{Kind: "hint", Lesson: v.l.ID, Track: v.trackID()})
			v.setMood(a, mascot.Think, "hint")
		}
		return nil
	case "alt+a", "f2":
		if !graded(s.Kind) {
			return nil
		}
		if !v.showAnswer && !v.answered[v.step] && !v.solved {
			v.answered[v.step], v.helped = true, true
			v.miss(a)
			a.record(progress.Event{Kind: "answer", Lesson: v.l.ID, Track: v.trackID()})
			v.setMood(a, mascot.Idle, "answer")
		}
		if !v.showAnswer {
			a.playCue(sound.CueHint)
			v.fb, v.fbDiag, v.lastTypeMiss = fbNone, "", "" // the answer replaces the wrong try's note
		}
		v.showAnswer, v.stripOff = true, 0
		return nil
	case "alt+r", "f5":
		if s.Kind == "do" && v.box != nil && !v.busy {
			if err := v.box.Reset(); err != nil {
				a.flash("reset failed: " + err.Error())
				return nil
			}
			a.playCue(sound.CueToggle)
			v.entries, v.stepEntry, v.shellHW = nil, 0, 0
			a.flash("sandbox reset")
			return v.enter(a, v.step)
		}
		return nil
	case "alt+right", "alt+left":
		// word motion in the practice shell and the type box
		if v.input.Focused() {
			break
		}
		if ks == "alt+right" {
			return v.stepTo(a, v.step+1)
		}
		return v.stepTo(a, v.step-1)
	case "alt+n", "f3":
		return v.stepTo(a, v.step+1)
	case "alt+p", "f4":
		return v.stepTo(a, v.step-1)
	case "pgup":
		v.page(a, -1)
		return nil
	case "pgdown":
		v.page(a, 1)
		return nil
	case "alt+up", "shift+up":
		v.scrollOut(a, -3)
		return nil
	case "alt+down", "shift+down":
		v.scrollOut(a, 3)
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
	}
	// read, explore
	switch ks {
	case "enter", "space":
		// Explore already shows its explanation beside the live output, so one
		// enter marks it done and advances immediately.
		if !v.solved {
			v.solve(a)
			if s.Kind == "read" && strings.TrimSpace(s.Explain) != "" {
				return nil
			}
		}
		return v.next(a)
	case "right", "l":
		if s.Kind == "explore" || v.solved || strings.TrimSpace(s.Explain) == "" {
			if !v.solved {
				v.solve(a)
			}
			return v.next(a)
		}
	case "up", "k":
		switch s.Kind {
		case "explore":
			v.scrollOut(a, -1)
		case "read":
			v.measure(a)
			if v.bodyMax > 0 {
				v.bodyOff = clampAdd(v.bodyOff, -1, v.bodyMax)
			} else {
				v.scroll(a, -1)
			}
		default:
			v.scroll(a, -1)
		}
	case "down", "j":
		switch s.Kind {
		case "explore":
			v.scrollOut(a, 1)
		case "read":
			v.measure(a)
			if v.bodyMax > 0 {
				v.bodyOff = clampAdd(v.bodyOff, 1, v.bodyMax)
			} else {
				v.scroll(a, 1)
			}
		default:
			v.scroll(a, 1)
		}
	}
	return nil
}

// stepTo goes to step i (alt+n / alt+p): not in a daily challenge or while busy.
func (v *lessonView) stepTo(a *App, i int) tea.Cmd {
	switch {
	case v.daily >= 0, v.busy, i < 0, i >= len(v.l.Steps):
	default:
		a.playCue(sound.CueTick)
		return v.enter(a, i)
	}
	return nil
}

// pageOf is a page of a zone showing vis rows: one row less, so pages
// overlap by a row and every line comes into view.
func pageOf(vis int) int { return max(1, vis-1) }

// zone is what scrolling moves, measured now: the explanation first, then
// the read text, the output or the shell. off is its offset, mx its limit,
// vis its visible rows; dir is -1 when the offset counts up from the bottom
// (the shell). off is nil when nothing scrolls.
func (v *lessonView) zone(a *App) (off *int, mx, vis, dir int) {
	v.measure(a)
	switch k := v.cur().Kind; {
	case v.stripMax > 0:
		return &v.stripOff, v.stripMax, v.stripVis, 1
	case v.bodyMax > 0:
		return &v.bodyOff, v.bodyMax, v.bodyVis, 1
	case k == "explore":
		return &v.outOff, v.outMax, v.outVis, 1
	case k == "do":
		return &v.shellUp, v.shellMax, v.shellVis, -1
	}
	return nil, 0, 0, 0
}

// scroll moves what overflows (see zone) by d rows.
func (v *lessonView) scroll(a *App, d int) {
	if off, mx, _, dir := v.zone(a); off != nil {
		*off = clampAdd(*off, d*dir, mx)
	}
}

// page moves it by d pages (pgup/pgdn).
func (v *lessonView) page(a *App, d int) {
	if off, mx, vis, dir := v.zone(a); off != nil {
		*off = clampAdd(*off, d*dir*pageOf(vis), mx)
	}
}

// scrollOut scrolls the explore output or the practice shell.
func (v *lessonView) scrollOut(a *App, d int) {
	v.measure(a)
	switch v.cur().Kind {
	case "explore":
		v.outOff = clampAdd(v.outOff, d, v.outMax)
	case "do":
		v.shellUp = clampAdd(v.shellUp, -d, v.shellMax)
	}
}

// guideKey handles keys while the Guide is open: tabs, scrolling, Commands
// search, and on the Steps tab a cursor and enter to jump there.
func (v *lessonView) guideKey(a *App, k tea.KeyPressMsg) tea.Cmd {
	ks := k.String()
	tabs := v.guideTabs()
	n := len(tabs)
	tab := v.guideTab()
	switchTab := func(next int) {
		v.blurGuideFind(a)
		if next != v.guide && n > 1 {
			a.playCue(sound.CueTick)
		}
		v.guide, v.guideOff = next, 0
		if v.guideTab() == "Commands" && strings.TrimSpace(v.guideQ.Value()) != "" && len(v.guideHits) == 0 {
			v.refreshGuideHits(a)
		}
	}
	// tab / shift+tab work in every Guide state (including while typing in Commands search).
	switch ks {
	case "tab":
		switchTab(v.guide%n + 1)
		return nil
	case "shift+tab":
		switchTab((v.guide+n-2)%n + 1)
		return nil
	}
	hasQuery := strings.TrimSpace(v.guideQ.Value()) != ""
	moveHit := func(d int) {
		if len(v.guideHits) == 0 {
			return
		}
		nextSel := min(max(v.guideHitSel+d, 0), len(v.guideHits)-1)
		if nextSel != v.guideHitSel {
			v.guideHitSel = nextSel
			a.playCue(sound.CueTick)
		}
	}
	if tab == "Commands" && v.guideFind {
		switch ks {
		case "esc":
			if v.guideQ.Value() != "" {
				v.guideQ.SetValue("")
				v.refreshGuideHits(a)
				a.playCue(sound.CueTick)
				return nil
			}
			v.blurGuideFind(a)
			a.playCue(sound.CueTick)
			return nil
		case "enter":
			v.blurGuideFind(a)
			a.playCue(sound.CueTick)
			return nil
		case "up", "ctrl+p":
			if hasQuery {
				moveHit(-1)
			} else {
				v.measure(a)
				v.guideOff = clampAdd(v.guideOff, -1, v.guideMax)
			}
			return nil
		case "down", "ctrl+n":
			if hasQuery {
				moveHit(1)
			} else {
				v.measure(a)
				v.guideOff = clampAdd(v.guideOff, 1, v.guideMax)
			}
			return nil
		case "pgup", "pgdown":
			v.measure(a)
			if hasQuery {
				step := max(1, v.guideVis-5)
				if ks == "pgup" {
					step = -step
				}
				moveHit(step)
			} else {
				d := pageOf(v.guideVis)
				if ks == "pgup" {
					d = -d
				}
				v.guideOff = clampAdd(v.guideOff, d, v.guideMax)
			}
			return nil
		default:
			prev := v.guideQ.Value()
			var cmd tea.Cmd
			v.guideQ, cmd = v.guideQ.Update(k)
			if v.guideQ.Value() != prev {
				v.refreshGuideHits(a)
			}
			return cmd
		}
	}
	steps := tab == "Steps"
	cmdsTab := tab == "Commands"
	switch ks {
	case "esc":
		if cmdsTab && v.guideQ.Value() != "" {
			v.guideQ.SetValue("")
			v.refreshGuideHits(a)
			a.playCue(sound.CueTick)
			return nil
		}
		return v.closeGuide(a)
	case "/", "ctrl+f":
		if cmdsTab {
			v.guideFind = true
			v.syncGuidePlaceholder(a)
			a.playCue(sound.CueTick)
			return v.guideQ.Focus()
		}
	case "right", "l":
		switchTab(v.guide%n + 1)
	case "left", "h":
		switchTab((v.guide+n-2)%n + 1)
	case "up", "k", "down", "j":
		d := 1
		if ks == "up" || ks == "k" {
			d = -1
		}
		if steps {
			minSel := 0
			if v.daily < 0 {
				minSel = -1
			}
			nextSel := min(max(v.guideSel+d, minSel), len(v.l.Steps)-1)
			if nextSel != v.guideSel {
				v.guideSel = nextSel
				a.playCue(sound.CueTick)
			}
			return nil
		}
		if cmdsTab && hasQuery {
			moveHit(d)
			return nil
		}
		v.measure(a)
		v.guideOff = clampAdd(v.guideOff, d, v.guideMax)
	case "pgup", "pgdown":
		v.measure(a)
		if cmdsTab && hasQuery {
			step := max(1, v.guideVis-5)
			if ks == "pgup" {
				step = -step
			}
			moveHit(step)
			return nil
		}
		d := pageOf(v.guideVis)
		if ks == "pgup" {
			d = -d
		}
		v.guideOff = clampAdd(v.guideOff, d, v.guideMax)
	case "enter":
		if !steps || v.busy || v.daily >= 0 {
			return nil
		}
		if v.guideSel < 0 {
			return v.restartFresh(a)
		}
		if v.guideSel == v.step {
			return v.closeGuide(a)
		}
		a.playCue(sound.CueOpen)
		return v.enter(a, v.guideSel)
	default:
		if d, err := strconv.Atoi(ks); err == nil && d >= 1 && d <= n {
			switchTab(d)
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
			e.ID, a.sty.magenta)
	}
	a.record(progress.Event{Kind: "egg", Egg: e.ID, Total: total})
	a.save()
	a.playCue(sound.CueEgg)
	v.setMood(a, mascot.Wow, "egg")
	out := termEntry{egg: e.Text, render: e.Render}
	if e.Run {
		v.eggNote = &out
		return v.startRun(a, line)
	}
	out.prompt, out.cmd = v.input.Prompt, line
	if e.Anim != nil && a.effectsOn() {
		v.egg, v.eggOut = e.Anim, &out
		v.shellHW = shellCap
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
		v.syncInputPlaceholder()
		v.clearComps()
		a.addShellHist(line)
		v.histIdx = len(a.shellHist)
		v.histDraft = ""
		if v.box != nil {
			if e, ok := eggs.Match(line, a.sty.pal, time.Now().UnixNano()); ok {
				return v.playEgg(a, line, e)
			}
		}
		switch {
		case line == "clear":
			v.entries, v.stepEntry, v.shellHW = nil, 0, 0
			v.layout(a)
			return nil
		case line == "exit":
			v.entries = append(v.entries, termEntry{prompt: v.input.Prompt, cmd: line, note: "this shell stays open; press esc to leave the lesson"})
			v.layout(a)
			return nil
		case isInteractiveCmd(line):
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
		return v.tabComplete(a)
	case "ctrl+r":
		v.openRS(a)
		return nil
	case "up":
		v.clearComps()
		if len(a.shellHist) == 0 {
			return nil
		}
		if v.histIdx > len(a.shellHist) {
			v.histIdx = len(a.shellHist)
		}
		if v.histIdx == len(a.shellHist) {
			v.histDraft = v.input.Value()
		}
		if v.histIdx > 0 {
			v.histIdx--
			v.input.SetValue(a.shellHist[v.histIdx])
			v.input.CursorEnd()
			v.syncInputPlaceholder()
		}
		return nil
	case "down":
		v.clearComps()
		if v.histIdx >= len(a.shellHist) {
			v.histIdx = len(a.shellHist)
			return nil
		}
		if v.histIdx < len(a.shellHist)-1 {
			v.histIdx++
			v.input.SetValue(a.shellHist[v.histIdx])
		} else {
			v.histIdx = len(a.shellHist)
			v.input.SetValue(v.histDraft)
		}
		v.input.CursorEnd()
		v.syncInputPlaceholder()
		return nil
	case "ctrl+l":
		v.clearComps()
		v.entries, v.stepEntry, v.shellHW = nil, 0, 0
		v.layout(a)
		return nil
	}
	prev := v.input.Value()
	var cmd tea.Cmd
	v.input, cmd = v.input.Update(k)
	v.syncInputPlaceholder()
	v.refilterComps(a, prev)
	return cmd
}

// startRun echoes the command line at once and runs it in the sandbox; the
// output fills the entry in when the run ends (runDoneMsg).
func (v *lessonView) startRun(a *App, line string) tea.Cmd {
	ctx, stop := context.WithCancel(context.Background())
	v.busy, v.running, v.cancelled, v.busyLabel, v.stop = true, true, false, "running", stop
	v.fb, v.fbDiag, v.shellUp, v.stripOff = fbNone, "", 0, 0
	v.live = &sandbox.Live{}
	v.entries = append(v.entries, termEntry{prompt: v.input.Prompt, cmd: line, running: true})
	v.renderTerm(a)
	a.record(progress.Event{Kind: "command"})
	return tea.Batch(runCmd(v, ctx, v.box, line, v.live), a.startSpin())
}

// cancel stops the running practice command (ctrl+c, as in a real shell);
// its result comes back as a runDoneMsg with code 130.
func (v *lessonView) cancel() {
	v.cancelled, v.busyLabel = true, "stopping"
	if v.stop != nil {
		v.stop()
	}
}

func (v *lessonView) keyType(a *App, k tea.KeyPressMsg) tea.Cmd {
	if v.solved {
		switch k.String() {
		case "enter", "space", "right", "l":
			return v.next(a)
		case "up", "k":
			v.scroll(a, -1)
		case "down", "j":
			v.scroll(a, 1)
		}
		return nil
	}
	if k.String() == "enter" {
		in := strings.TrimSpace(v.input.Value())
		if in == "" {
			return nil
		}
		if v.cur().Accepts(in) {
			v.fbDiag, v.lastTypeMiss = "", ""
			v.solve(a)
		} else {
			if v.fb == fbWrong && in == v.lastTypeMiss {
				return nil
			}
			v.lastTypeMiss = in
			v.tries++
			v.fbDiag = diagnoseTypeMiss(v.cur().Answer, in)
			// the hint shows itself on the second miss, if the step has one
			if v.tries >= 2 {
				v.autoRevealHint()
			}
			v.wrong(a)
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
		if v.isQuizWrong(i) {
			return // already crossed out: no second miss
		}
		v.quizSel = i
		if v.order[i] == s.Correct {
			v.solve(a)
			return
		}
		v.quizWrong[i] = true
		v.quizLastWrong = i
		// the cursor moves on to the next choice still in play
		for d := 1; d < n; d++ {
			if j := (i + d) % n; !v.isQuizWrong(j) {
				v.quizSel = j
				break
			}
		}
		v.tries++
		if v.tries >= 2 {
			v.autoRevealHint()
		}
		v.fbDiag = ""
		if len(s.Why) == len(s.Choices) {
			if orig := v.order[i]; orig >= 0 && orig < len(s.Why) && s.Why[orig] != "" {
				v.fbDiag = s.Why[orig]
			}
		}
		v.wrong(a)
	}
	move := func(dir int) {
		if n <= 0 {
			return
		}
		next := v.quizSel
		for d := 1; d <= n; d++ {
			j := ((v.quizSel+dir*d)%n + n) % n
			if !v.isQuizWrong(j) {
				next = j
				break
			}
		}
		if next != v.quizSel {
			v.quizSel = next
			a.playCue(sound.CueTick)
		}
	}
	switch key := k.String(); key {
	case "up", "k":
		if v.solved {
			v.scroll(a, -1)
			return nil
		}
		move(-1)
	case "down", "j":
		if v.solved {
			v.scroll(a, 1)
			return nil
		}
		move(1)
	case "enter", "space":
		if v.solved {
			return v.next(a)
		}
		pick(v.quizSel)
	case "right", "l":
		if v.solved {
			return v.next(a)
		}
	default:
		if d, err := strconv.Atoi(key); err == nil && d >= 1 && d <= n && !v.solved {
			pick(d - 1)
		}
	}
	return nil
}

// isQuizWrong: choice row i was picked and crossed out.
func (v *lessonView) isQuizWrong(i int) bool { return v.quizWrong[i] }

// ── rendering ───────────────────────────────────────────────────

// firstLine is the first line of markdown as plain text.
func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return plainInline(s)
}

// refresh re-renders the practice shell and the explore output (the cards
// are drawn from state at view time).
func (v *lessonView) refresh(a *App) { v.renderTerm(a) }

// renderTerm wraps the practice shell's scrollback (or the explore output)
// to the current width, styled in the current palette.
func (v *lessonView) renderTerm(a *App) {
	s := a.sty
	st := v.cur()
	switch st.Kind {
	case "explore":
		v.out = nil
		for _, l := range lines(wrap(strings.TrimRight(v.exploreOut, "\n"), v.outW)) {
			v.out = append(v.out, s.text.Render(l))
		}
	case "do":
		w := v.shellW
		var out []string
		add := func(block string) { out = append(out, lines(block)...) }
		if len(v.entries) == 0 && v.err != "" {
			add(s.bad.Render(wrap("sandbox unavailable: "+v.err, w)))
		}
		stepRows, lastRows := 0, 0
		for i, e := range v.entries {
			before := len(out)
			if e.cmd != "" {
				add(wrap(s.faint.Render(e.prompt)+s.bold.Render(e.cmd), w))
			}
			if o := strings.TrimRight(e.out, "\n"); o != "" {
				for _, l := range lines(wrap(o, w)) {
					out = append(out, s.text.Render(l))
				}
			}
			switch {
			case e.cancelled:
				add(s.faint.Render("^C"))
			case e.timedOut:
				add(s.warn.Render(" stopped after 10s"))
			case e.code != 0 && e.cmd != "":
				add(s.faint.Render(fmt.Sprintf("exit %d", e.code)))
			}
			if e.note != "" {
				add(s.warn.Render(wrap(e.note, w)))
			}
			switch {
			case e.render != nil:
				add(e.render(w, s.pal))
			case strings.TrimSpace(e.egg) != "":
				add(s.info.Render(wrap(strings.TrimRight(e.egg, "\n"), w)))
			}
			if e.pass {
				add(s.ok.Render("✓ check passed"))
			}
			if i >= v.stepEntry {
				lastRows = len(out) - before
				stepRows += lastRows
			}
		}
		v.shell = out
		v.stepRows, v.lastRows = stepRows, lastRows
		v.shellHW = min(max(v.shellHW, v.stepRows), shellCap)
	}
}

func indentRest(s string, n int) string {
	return strings.ReplaceAll(s, "\n", "\n"+strings.Repeat(" ", n))
}

func (v *lessonView) view(a *App) string {
	s := a.sty
	t := v.l.Track
	crumb := s.bold.Render(v.l.Title)
	if t != nil {
		crumb = s.faint.Render(t.Icon+" "+t.Title+" › ") + crumb
	}
	if v.daily >= 0 {
		crumb = s.faint.Render("󰃭 Daily challenge › ") + s.bold.Render(v.l.Title)
	}
	if v.guide > 0 {
		crumb += s.faint.Render(" › Guide")
	}
	rows := v.stageView(a)
	x, y0, cw, _ := stage(a.w, a.h)
	return a.docked(rows, x, cw, y0, v.footY, crumb, v.keyPairs(a)...)
}

// keyPairs is the footer's key help for the current state: secondary keys
// only (the card's button says what enter does), "esc" always last.
func (v *lessonView) keyPairs(a *App) []string {
	if v.egg != nil {
		return []string{"any key", "skip"}
	}
	if v.guide > 0 {
		var p []string
		if v.running {
			p = append(p, "ctrl+c", "stop")
		}
		tab := v.guideTab()
		if tab == "Commands" && v.guideFind {
			if len(v.guideHits) > 0 {
				p = append(p, "↑↓", "select")
			} else if strings.TrimSpace(v.guideQ.Value()) == "" && v.guideMax > 0 {
				p = append(p, "↑↓", "scroll")
			}
			p = append(p, "enter", "done")
			if v.guideQ.Value() != "" {
				return append(p, "esc", "clear")
			}
			return append(p, "esc", "close")
		}
		p = append(p, "tab", "section")
		if tab == "Commands" {
			p = append(p, "/", "search")
		}
		switch {
		case tab == "Steps":
			p = append(p, "↑↓", "move")
			if !v.busy {
				p = append(p, "enter", "go to step")
			}
		case tab == "Commands" && strings.TrimSpace(v.guideQ.Value()) != "":
			if len(v.guideHits) > 0 {
				p = append(p, "↑↓", "select")
			}
			return append(p, "esc", "clear")
		case v.guideMax > 0:
			p = append(p, "↑↓", "scroll")
		}
		return append(p, "esc", "back")
	}
	if v.rs {
		if v.rsHasMatch(a) {
			return []string{"ctrl+r", "older", "enter", "run", "esc", "edit", "ctrl+g", "cancel"}
		}
		return []string{"enter", "cancel", "esc", "edit", "ctrl+g", "cancel"}
	}
	back := strings.ToLower(v.backLabel(a))
	st := v.cur()
	if v.running {
		return []string{"ctrl+c", "stop", "alt+g", "guide", "esc", back}
	}
	if v.busy { // preparing the sandbox or running the explore command
		return []string{"alt+g", "guide", "esc", back}
	}
	var p []string
	switch {
	case st.Kind == "quiz" && !v.solved:
		p = append(p, "↑↓", "move")
	case st.Kind == "explore" && v.outMax > 0:
		p = append(p, "↑↓", "scroll output")
	case st.Kind == "read" && v.bodyMax > 0:
		p = append(p, "↑↓", "scroll")
	}
	if st.Kind == "explore" || ((st.Kind == "quiz" || st.Kind == "type") && v.solved) || (st.Kind == "read" && (v.solved || strings.TrimSpace(st.Explain) == "")) {
		p = append(p, "→", "continue")
	}
	if !v.solved {
		switch {
		case strings.TrimSpace(st.Hint) != "" && !v.showHint && st.Kind != "read" && st.Kind != "explore":
			p = append(p, "alt+h", "hint")
		case graded(st.Kind) && !v.showAnswer:
			p = append(p, "alt+a", "answer")
		}
	}
	if v.stripMax > 0 {
		p = append(p, "pgup/dn", "more")
	}
	if st.Kind == "do" && v.shellMax > 0 {
		p = append(p, "shift+↑↓", "scroll")
	}
	p = append(p, "alt+g", "guide")
	if st.Kind == "do" && !v.solved && len(v.entries) > 0 {
		p = append(p, "alt+r", "reset")
	}
	if v.welcome != "" && v.daily < 0 && v.step > 0 {
		p = append(p, "shift+enter", "start fresh")
	}
	return append(p, "esc", back)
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
	done, total := a.courseProgress()
	frac := 0.0
	if total > 0 {
		frac = float64(done) / float64(total)
	}
	nl := a.followingLesson(v.l)
	head := s.ok.Render("✓  Lesson complete")
	if v.finished && !v.helped {
		head += s.faint.Render("  ·  ") + s.title.Render("󰄬 clean run")
	}
	streak := s.faint.Render("󰈸 no streak")
	if n := a.st.CurrentStreak(); n > 0 {
		streak = s.warn.Render(fmt.Sprintf("󰈸 %d-day streak", n))
	}
	trackLine := ""
	if v.l.Track != nil {
		td := a.trackDone(v.l.Track)
		trackLine = s.faint.Render(fmt.Sprintf("%s %s · %d/%d", v.l.Track.Icon, v.l.Track.Title, td, len(v.l.Track.Lessons)))
	}
	w := cardW(a.w)
	iw := w - 4
	lines := []string{
		head,
		"",
		s.bold.Render(v.l.Title),
		s.faint.Render(fitText(v.l.Summary, max(1, iw))),
		"",
		trackLine + "    " + streak,
		s.faint.Render(fmt.Sprintf("course %d/%d  ", done, total)) + s.meter(20, frac, s.accent),
	}
	if v.best >= 3 {
		lines = append(lines, s.hot.Render(fmt.Sprintf("󰈸 best combo x%d", v.best)))
	}
	lines = append(lines, "")
	if nl != nil {
		lines = append(lines, s.faint.Render("up next  ")+s.text.Render(nl.Track.Icon+"  "+nl.Title))
	}
	acts := v.doneActions(a)
	sel := max(0, min(v.doneSel, len(acts)-1))
	btns := make([]string, len(acts))
	for i, lbl := range acts {
		if i == sel {
			btns[i] = s.badge.Render("▸ " + lbl)
		} else {
			btns[i] = s.pill.Render(lbl)
		}
	}
	lines = append(lines, "", strings.Join(btns, "  "))
	bodyH := a.h - 2
	for i, l := range lines {
		lines[i] = lipgloss.PlaceHorizontal(iw, lipgloss.Center, exact(l, min(lipgloss.Width(l), iw)))
	}
	if a.st.Settings.Mascot && bodyH >= len(lines)+2+mascot.Height()+1 {
		sayText := v.say
		if len(a.fx.banners) > 0 {
			sayText = ""
		}
		say := strings.Split(a.sayFit(v.mood, a.mascotFrame(), sayText, iw, mascot.Height()+3), "\n")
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
	// Tall enough for the stacked banner, which keeps off the header and footer.
	if pad := 2*fx.BigRows + 2 - len(lines); pad > 0 && a.h >= 22 {
		lines = append(append(make([]string, pad/2), lines...), make([]string, pad-pad/2)...)
	}
	boxH := min(len(lines)+2, bodyH)
	box := s.panel("", strings.Join(lines, "\n"), w, boxH, true)
	crumb := s.bold.Render(v.l.Title)
	if t := v.l.Track; t != nil {
		crumb = s.faint.Render(t.Icon+" "+t.Title+" › ") + crumb
	}
	f, x, y := a.centred(strings.Split(box, "\n"), [4]int{0, 0, w, boxH}, crumb, "←→", "choose", "enter", "select", "esc", strings.ToLower(v.backLabel(a)))
	v.doneRect = [4]int{x, y, w, boxH}
	a.fx.setKeep(v.doneRect)
	return f
}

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
