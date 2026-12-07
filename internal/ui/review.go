package ui

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
	"github.com/josephkim-arch/omalearn/v2/internal/sound"
)

const (
	reviewBatch         = 20
	reviewPracticeLimit = 10
)

type reviewView struct {
	ids   []string
	initN int // initial card count at session start (locks rail segment width)
	i     int
	right int

	l  *lesson.Lesson
	si int

	input    textinput.Model
	order    []int
	sel      int
	answered bool
	correct  bool
	done     bool

	ahead       bool            // practice-ahead mode: never mutates Leitner boxes
	missedFirst map[string]bool // card IDs missed on first pass this session
	retried     map[string]bool // card IDs already re-queued once this session
	softMiss    map[string]bool // card IDs that already used their near-miss retry this session
	retrying    bool            // current type card is on its near-miss soft retry
	wasNear     bool            // current card was answered right on its 2nd near-miss try
	missed      int             // distinct cards missed this session
	missedOrder []string        // distinct card IDs missed this session, in order
	prevBox     int             // Leitner box before grading current card
	nextBox     int             // Leitner box after grading current card
	wasRetry    bool            // current card is a same-session retry of a missed card
	lastTyped   string          // last submitted answer on a type card (for diagnostics)

	explainOff    int      // scroll offset into current card's explanation
	explainMax    int      // max scroll offset for current card's explanation
	explainVis    int      // visible rows of explanation window
	explainCardID string   // cache key: card ID
	explainW      int      // cache key: rendered width
	explainSrc    string   // cache key: raw explanation markdown
	explainLines  []string // cached rendered explanation lines (without rule prefix)

	btnSel int // arrow-selectable button cursor on Empty / Done screens

	rng         *rand.Rand // injectable PRNG for shuffling cards & quiz choices
	combo, best int        // consecutive right answers this session
	mood        mascot.Mood
	say         string
	qH          int
	reachKey    string // what reachH was measured for
	reachH      int    // how tall the card can get (see reach)
	box         [4]int // last drawn box: x, y, w, h (for celebration masking and edge sweep)
}

func newReviewView(a *App) *reviewView {
	seed := uint64(a.fx.nextSeed())
	v := &reviewView{
		input:       a.sty.input("❯ "),
		mood:        mascot.Wave,
		say:         mascot.Line("review", a.fx.nextSeed()),
		missedFirst: map[string]bool{},
		retried:     map[string]bool{},
		softMiss:    map[string]bool{},
		rng:         rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)),
	}
	v.input.Placeholder = "type the command…"
	ids := a.dueCards()
	if len(ids) > reviewBatch {
		ids = ids[:reviewBatch]
	}
	v.rand().Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	v.ids = ids
	v.initN = len(ids)
	v.layout(a)
	v.load(a)
	a.react()
	return v
}

func (v *reviewView) rand() *rand.Rand {
	if v.rng == nil {
		v.rng = rand.New(rand.NewPCG(1, 0x9e3779b97f4a7c15))
	}
	return v.rng
}

func (v *reviewView) clearExplainCache() {
	v.explainCardID = ""
	v.explainW = 0
	v.explainSrc = ""
	v.explainLines = nil
}

func (v *reviewView) renderExplain(a *App, cardID string, w int, src string) []string {
	w = max(1, w)
	if strings.TrimSpace(src) == "" {
		return nil
	}
	if v.explainCardID == cardID && v.explainW == w && v.explainSrc == src && v.explainLines != nil {
		return v.explainLines
	}
	out := a.prose(w, src, "explain")
	v.explainCardID = cardID
	v.explainW = w
	v.explainSrc = src
	v.explainLines = out
	return out
}

func (v *reviewView) cardDims(a *App) (w int, sideMascot bool) {
	bodyH := max(0, a.h-2)
	_, y0, cw, _ := stage(a.w, a.h)
	sideMascot = a.st.Settings.Mascot && a.w >= 112 && bodyH-y0 >= 20
	return cw, sideMascot
}

func (v *reviewView) layout(a *App) {
	w, _ := v.cardDims(a)
	iw := w - 4
	pw := lipgloss.Width(v.input.Prompt)
	v.input.SetWidth(max(1, iw-pw-3))
}

func (v *reviewView) restyle(a *App) {
	val, ph := v.input.Value(), v.input.Placeholder
	v.input = a.sty.input("❯ ")
	v.input.Placeholder = ph
	v.input.SetValue(val)
	v.clearExplainCache()
	v.layout(a)
	v.focus()
}

func (v *reviewView) resetSession(ids []string, ahead bool) {
	v.ids = ids
	v.initN = len(ids)
	v.i = 0
	v.right = 0
	v.answered = false
	v.correct = false
	v.done = false
	v.ahead = ahead
	v.missedFirst = map[string]bool{}
	v.retried = map[string]bool{}
	v.softMiss = map[string]bool{}
	v.retrying = false
	v.wasNear = false
	v.missed = 0
	v.missedOrder = nil
	v.prevBox = 0
	v.nextBox = 0
	v.wasRetry = false
	v.lastTyped = ""
	v.explainOff = 0
	v.explainMax = 0
	v.explainVis = 0
	v.clearExplainCache()
	v.btnSel = 0
	v.combo = 0
	v.best = 0
}

func (v *reviewView) load(a *App) {
	a.fx.dropSweeps()
	v.explainOff = 0
	v.explainMax = 0
	v.explainVis = 0
	v.retrying = false
	v.wasNear = false
	v.lastTyped = ""
	v.clearExplainCache()
	if v.i >= len(v.ids) {
		v.done = true
		v.btnSel = 0
		v.input.Blur()
		if len(v.ids) > 0 {
			a.playCue(sound.CueComplete)
			v.mood, v.say = mascot.Cheer, fmt.Sprintf("%d of %d right. %s", v.right, len(v.ids), mascot.Line("review", a.fx.nextSeed()))
			a.react()
		}
		return
	}
	if v.i == 0 && len(v.retried) == 0 {
		v.initN = len(v.ids)
	}
	v.mood = mascot.Idle
	v.say = mascot.Line("review", a.fx.nextSeed())
	id := v.ids[v.i]
	v.l, v.si, _ = a.cur.Step(id)
	v.answered, v.correct, v.sel = false, false, 0
	v.wasRetry = v.missedFirst[id]
	v.prevBox, _, _ = a.st.CardInfo(id)
	v.nextBox = v.prevBox
	v.input.SetValue("")
	st := v.step()
	v.order = v.rand().Perm(len(st.Choices))
}

func (v *reviewView) step() *lesson.Step { return &v.l.Steps[v.si] }

func (v *reviewView) focus() tea.Cmd {
	if !v.done && !v.answered && len(v.ids) > 0 && v.step().Kind == "type" {
		return v.input.Focus()
	}
	v.input.Blur()
	return nil
}

func (v *reviewView) grade(a *App, ok bool) {
	if v.missedFirst == nil {
		v.missedFirst = map[string]bool{}
	}
	if v.retried == nil {
		v.retried = map[string]bool{}
	}
	v.wasNear = v.retrying && ok
	v.answered, v.correct = true, ok
	v.retrying = false
	v.explainOff = 0
	v.explainMax = 0
	v.explainVis = 0
	id := v.ids[v.i]
	v.prevBox, _, _ = a.st.CardInfo(id)
	v.nextBox = v.prevBox

	switch {
	case v.ahead:
		// Practice-ahead grades locally without mutating Leitner boxes.
	case v.wasRetry:
		// Same-session retry does not double-mutate Leitner box or miss count.
	default:
		a.st.Review(id, ok)
		v.nextBox, _, _ = a.st.CardInfo(id)
		a.record(progress.Event{Kind: "review", Right: ok})
		if !ok && !v.retried[id] {
			v.missedFirst[id] = true
			v.retried[id] = true
			v.ids = append(v.ids, id)
		}
	}

	if ok {
		v.right++
		v.combo++
		v.best = max(v.best, v.combo)
		a.playCombo(v.combo)
		v.mood, v.say = mascot.Happy, mascot.Line("correct", a.fx.nextSeed())
		if v.combo >= 3 && (v.combo == 3 || v.combo%5 == 0) {
			v.mood, v.say = mascot.Wow, fmt.Sprintf("%d in a row! %s", v.combo, v.say)
		}
		a.flare()
		if a.w >= minW && a.h >= minH {
			_ = v.view(a)
		}
		b := v.box
		if b[2] == 0 {
			sx, y0, cw, maxH := stage(a.w, a.h)
			b = [4]int{sx, 2 + y0, cw, maxH}
		}
		a.celebrate("review", "", "", b[0], b[1], b[2], b[3])
	} else {
		if !slices.Contains(v.missedOrder, id) {
			v.missedOrder = append(v.missedOrder, id)
			v.missed = len(v.missedOrder)
		}
		v.combo = 0
		a.playCue(sound.CueWrong)
		v.mood, v.say = mascot.Oops, mascot.Line("miss", a.fx.nextSeed())
	}
	a.react()
	if !v.ahead {
		a.save()
	}
}

func (v *reviewView) startPracticeAhead(a *App) tea.Cmd {
	ids := a.st.PracticeAhead(a.validCard, reviewPracticeLimit)
	ahead := true
	if len(ids) == 0 {
		ids = a.dueCards()
		if len(ids) == 0 {
			return nil
		}
		if len(ids) > reviewBatch {
			ids = ids[:reviewBatch]
		}
		ahead = false
	}
	v.rand().Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	v.resetSession(ids, ahead)
	a.playCue(sound.CueOpen)
	v.mood, v.say = mascot.Wave, mascot.Line("review", a.fx.nextSeed())
	v.layout(a)
	v.load(a)
	a.react()
	return v.focus()
}

func (v *reviewView) startNextBatch(a *App) tea.Cmd {
	ids := a.dueCards()
	if len(ids) == 0 {
		return v.leave(a)
	}
	if len(ids) > reviewBatch {
		ids = ids[:reviewBatch]
	}
	v.rand().Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	v.resetSession(ids, false)
	a.playCue(sound.CueOpen)
	v.mood, v.say = mascot.Wave, mascot.Line("review", a.fx.nextSeed())
	v.layout(a)
	v.load(a)
	a.react()
	return v.focus()
}

func (v *reviewView) leave(a *App) tea.Cmd {
	a.playCue(sound.CueBack)
	a.save()
	a.enterHome()
	return nil
}

func (v *reviewView) update(a *App, msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		if p, isPaste := msg.(tea.PasteMsg); isPaste && v.input.Focused() {
			var cmd tea.Cmd
			v.input, cmd = v.input.Update(p)
			return cmd
		}
		return nil
	}
	ks := k.String()
	if ks == "esc" {
		return v.leave(a)
	}
	if len(v.ids) == 0 {
		sum := a.st.DeckSummary(a.validCard)
		switch ks {
		case "q":
			return v.leave(a)
		case "left", "h", "up", "k", "shift+tab", "right", "l", "down", "j", "tab":
			v.btnSel = 1 - v.btnSel
			a.playCue(sound.CueTick)
		case "enter", "space":
			if v.btnSel == 1 {
				return v.leave(a)
			}
			if sum.Total > 0 {
				return v.startPracticeAhead(a)
			}
			a.playCue(sound.CueOpen)
			a.syncToNext()
			a.focusL = len(a.cur.Tracks) > 0 && len(a.curTrack().Lessons) > 0
			return a.openTracks()
		}
		return nil
	}
	if v.done {
		hasNext := len(a.dueCards()) > 0
		switch ks {
		case "q":
			return v.leave(a)
		case "left", "h", "up", "k", "shift+tab", "right", "l", "down", "j", "tab":
			if hasNext {
				v.btnSel = 1 - v.btnSel
				a.playCue(sound.CueTick)
			}
		case "enter", "space":
			if hasNext && v.btnSel == 0 {
				return v.startNextBatch(a)
			}
			return v.leave(a)
		}
		return nil
	}
	st := v.step()
	if v.answered {
		page := max(1, v.explainVis-1)
		switch ks {
		case "up", "k":
			v.explainOff = clampAdd(v.explainOff, -1, v.explainMax)
		case "down", "j":
			v.explainOff = clampAdd(v.explainOff, 1, v.explainMax)
		case "pgup":
			v.explainOff = clampAdd(v.explainOff, -page, v.explainMax)
		case "pgdown":
			v.explainOff = clampAdd(v.explainOff, page, v.explainMax)
		case "enter", "space", "right", "l":
			if v.i+1 < len(v.ids) {
				a.playCue(sound.CueTick)
			}
			v.i++
			v.load(a)
			return v.focus()
		}
		return nil
	}
	if st.Kind == "type" {
		if ks == "enter" {
			in := strings.TrimSpace(v.input.Value())
			if in != "" {
				if v.retrying && in == v.lastTyped {
					return nil
				}
				id := v.ids[v.i]
				ok := st.Accepts(in)
				if !ok && !v.softMiss[id] && nearMiss(st.Answer, in, curriculumWords(a.cur)) {
					if v.softMiss == nil {
						v.softMiss = map[string]bool{}
					}
					v.softMiss[id] = true
					v.retrying = true
					v.lastTyped = in
					v.input.CursorEnd()
					v.mood = mascot.Think
					v.say = mascot.Line("near", a.fx.nextSeed())
					a.playCue(sound.CueTick)
					return nil
				}
				v.lastTyped = in
				v.grade(a, ok)
				v.input.Blur()
			}
			return nil
		}
		if ks == "alt+a" || ks == "f2" {
			v.lastTyped = ""
			v.grade(a, false)
			v.input.Blur()
			return nil
		}
		var cmd tea.Cmd
		v.input, cmd = v.input.Update(k)
		return cmd
	}
	n := len(st.Choices)
	if n == 0 {
		return nil
	}
	switch ks {
	case "up", "k":
		v.sel = (v.sel + n - 1) % n
		a.playCue(sound.CueTick)
	case "down", "j":
		v.sel = (v.sel + 1) % n
		a.playCue(sound.CueTick)
	case "enter", "space":
		v.grade(a, v.order[v.sel] == st.Correct)
	default:
		if d, err := strconv.Atoi(ks); err == nil && d >= 1 && d <= n {
			v.sel = d - 1
			v.grade(a, v.order[v.sel] == st.Correct)
		}
	}
	return nil
}

func (v *reviewView) feedbackLine(maxW int) string {
	switch {
	case v.ahead:
		if v.correct {
			if v.wasNear {
				return "✓ Correct on 2nd try · practice only"
			}
			return "✓ Correct · practice only"
		}
		return "✗ Not quite · practice only"
	case v.wasRetry:
		if v.correct {
			if v.wasNear {
				return "✓ Correct on 2nd try · scheduled for tomorrow"
			}
			return "✓ Got it on retry · scheduled for tomorrow"
		}
		return "✗ Missed again · back tomorrow"
	case v.correct:
		days := progress.IntervalDays(v.nextBox)
		when := fmt.Sprintf("in %d days", days)
		if days <= 1 {
			when = "tomorrow"
		}
		head := "✓ Correct"
		if v.wasNear {
			head = "✓ Correct on 2nd try"
		}
		return fmt.Sprintf("%s · Box %d → %d · next review %s", head, v.prevBox, v.nextBox, when)
	default:
		long := "✗ Not quite · back to Box 1 (re-queued this session)"
		if maxW > 0 && lipgloss.Width(long) > maxW {
			return "✗ Not quite · back to Box 1 · re-queued"
		}
		return long
	}
}

func (v *reviewView) boxMetaLabel(a *App) string {
	s := a.sty
	b := v.prevBox
	if v.answered && !v.ahead && !v.wasRetry {
		b = v.nextBox
	}
	days := progress.IntervalDays(b)
	interval := fmt.Sprintf("%dd", days)
	if days <= 0 {
		interval = "due"
	}
	switch {
	case v.ahead:
		return s.info.Render(fmt.Sprintf("Practice · Box %d/6 · %s", b, interval))
	case v.wasRetry:
		return s.warn.Render(fmt.Sprintf("Retry · Box %d/6 · %s", b, interval))
	default:
		return s.faint.Render(fmt.Sprintf("Box %d/6 · %s", b, interval))
	}
}

func reviewButtonPair(s styles, labels []string, sel int) string {
	btns := make([]string, len(labels))
	for i, lbl := range labels {
		if i == sel {
			btns[i] = s.badge.Render("▸ " + lbl)
		} else {
			btns[i] = s.pill.Render(lbl)
		}
	}
	return strings.Join(btns, "  ")
}

// humanDays formats a future day offset into a concise human-readable interval.
func humanDays(n int) string {
	switch {
	case n <= 1:
		return "tomorrow"
	case n < 14:
		return fmt.Sprintf("in %d days", n)
	case n < 60:
		return fmt.Sprintf("in %d weeks", n/7)
	case n < 730:
		return fmt.Sprintf("in %d months", n/30)
	default:
		return fmt.Sprintf("in %d years", n/365)
	}
}

// rail renders the above-card review progress bar and right-aligned card counter
// (prefixed with the active combo tag when it fits) in exactly w cells.
// Segment width is locked from session capacity 2*initN so re-queuing a missed
// card appends a segment without shrinking or re-segmenting existing ones.
func (v *reviewView) rail(a *App, w int) string {
	s := a.sty
	n := len(v.ids)
	if w <= 0 || n <= 0 {
		return ""
	}
	initN := v.initN
	if initN <= 0 {
		initN = n
	}
	capN := max(2*initN, n)
	maxCounterW := len(fmt.Sprintf("card %d of %d", capN, capN))
	barCapW := max(0, w-maxCounterW-1)
	seg := 0
	if barCapW > 0 {
		seg = min(14, (barCapW+1)/capN-1)
	}

	right := s.faint.Render(fmt.Sprintf("card %d of %d", v.i+1, n))
	var bar string
	if seg >= 1 {
		var b strings.Builder
		for i := 0; i < n; i++ {
			if i > 0 {
				b.WriteByte(' ')
			}
			switch {
			case i == v.i:
				b.WriteString(lipgloss.NewStyle().Foreground(s.accent).Bold(true).Render(strings.Repeat("━", seg)))
			case i < v.i:
				b.WriteString(lipgloss.NewStyle().Foreground(s.green).Render(strings.Repeat("━", seg)))
			default:
				b.WriteString(lipgloss.NewStyle().Foreground(s.rail).Render(strings.Repeat("─", seg)))
			}
		}
		bar = b.String()
		if tag := a.comboTag(v.combo); tag != "" {
			cand := tag + s.faint.Render(" · ") + right
			if lipgloss.Width(bar)+1+lipgloss.Width(cand) <= w {
				right = cand
			}
		}
	} else {
		if tag := a.comboTag(v.combo); tag != "" {
			cand := tag + s.faint.Render(" · ") + right
			if lipgloss.Width(cand)+8+2 <= w {
				right = cand
			}
		}
		meterW := max(0, w-lipgloss.Width(right)-1)
		if meterW > 0 {
			done := v.i
			if v.answered {
				done++
			}
			bar = s.meter(meterW, float64(done)/float64(n), s.accent)
		}
	}
	lw := lipgloss.Width(right)
	gap := w - lipgloss.Width(bar) - lw
	return exact(bar+strings.Repeat(" ", max(1, gap))+right, w)
}

func (v *reviewView) missedCardLabel(a *App, id string, w int) string {
	l, si, ok := a.cur.Step(id)
	if !ok || w <= 0 {
		return ""
	}
	s := a.sty
	st := &l.Steps[si]
	if st.Kind == "type" && strings.TrimSpace(st.Answer) != "" {
		ans := strings.TrimSpace(st.Answer)
		suffix := " · " + l.Title
		if lipgloss.Width(ans)+lipgloss.Width(suffix) <= w {
			return s.text.Render(ans) + s.faint.Render(suffix)
		}
		if lipgloss.Width(ans)+2 <= w {
			if rem := w - lipgloss.Width(ans) - 3; rem >= 5 {
				return s.text.Render(ans) + s.faint.Render(" · "+fitText(l.Title, rem))
			}
			return s.text.Render(ans)
		}
		return s.text.Render(xansi.Truncate(ans, w, "…"))
	}
	prompt := plainInline(firstLine(st.Prompt))
	if prompt != "" && lipgloss.Width(l.Title)+3+10 <= w {
		rem := w - lipgloss.Width(l.Title) - 3
		return s.text.Render(l.Title) + s.faint.Render(" · "+fitText(prompt, rem))
	}
	return s.text.Render(fitText(l.Title, w))
}

func (v *reviewView) view(a *App) string {
	s := a.sty
	x, y0, cw, maxCardH := stage(a.w, a.h)
	w, sideMascot := v.cardDims(a)
	v.layout(a)
	iw := max(1, w-4)
	cardY := 1 + y0 // without a rail the box takes its row
	reach := 0

	crumb := "󰑓 review"
	if v.ahead {
		crumb = "󰑓 practice ahead"
	}
	var keys []string
	var boxLines []string

	switch {
	case len(v.ids) == 0:
		sum := a.st.DeckSummary(a.validCard)
		var rows []boxRow
		if sum.Total > 0 {
			rows = append(rows, boxRow{text: s.bold.Render("All caught up — nothing due right now.")})
			nextStr := fmt.Sprintf("%s in deck", plural(sum.Total, "card"))
			if sum.NextCount == 1 && sum.NextDays > 0 {
				nextStr += fmt.Sprintf(" · next due %s", humanDays(sum.NextDays))
			} else if sum.NextCount > 1 && sum.NextDays > 0 {
				nextStr += fmt.Sprintf(" · next %d due %s", sum.NextCount, humanDays(sum.NextDays))
			}
			rows = append(rows, boxRow{}, boxRow{text: s.info.Render(nextStr)}, boxRow{})
			for _, ln := range lines(wrap("Practice ahead drills your soonest cards without changing their schedule.", iw)) {
				rows = append(rows, boxRow{text: s.faint.Render(ln)})
			}
		} else {
			rows = append(rows, boxRow{text: s.bold.Render("Nothing to review right now.")}, boxRow{})
			for _, ln := range lines(wrap("Quiz and type steps you complete become review cards. Each one comes back after 1, 3, 7, 14, 30 and 60 days while you keep getting it right, and resets to tomorrow when you miss it.", iw)) {
				rows = append(rows, boxRow{text: s.faint.Render(ln)})
			}
		}
		if !sideMascot && a.st.Settings.Mascot && strings.TrimSpace(v.say) != "" {
			chip := mascot.Face(v.mood, a.mascotFrame(), s.pal)
			tail := lipgloss.NewStyle().Foreground(mascot.TailColor(s.pal)).Bold(true).Render("◂")
			say := fitSay(mascot.Clean(v.say), max(1, iw-9))
			sayLine := chip + " " + tail + " " + s.faint.Render(say)
			if say != "" {
				rows = append(rows, boxRow{}, boxRow{text: sayLine})
			}
		}
		lbls := []string{"Open Learn", "Back to home"}
		if sum.Total > 0 {
			lbls[0] = "Practice ahead"
		}
		sel := max(0, min(v.btnSel, 1))
		btnRow := reviewButtonPair(s, lbls, sel)
		rows = append(rows, boxRow{}, boxRow{text: btnRow})
		if len(rows)+2 > maxCardH {
			rows = compactBoxRows(rows, max(1, maxCardH-2), 1)
		}
		boxLines = s.box(w, s.title.Render("󰑓 Review"), s.faint.Render(plural(sum.Total, "card")), rows, "", s.accent)
		keys = []string{"←→", "choose", "enter", "select", "esc", "home"}

	case v.done:
		due := len(a.dueCards())
		head := "✓  Review done"
		if v.ahead {
			head = "✓  Practice ahead done"
		}
		rows := []boxRow{
			{text: s.ok.Render(head)},
			{},
			{text: s.text.Render(fmt.Sprintf("%d of %d right", v.right, len(v.ids))) + "   " + s.meter(min(20, max(6, iw-20)), float64(v.right)/float64(len(v.ids)), s.green)},
		}
		if v.best >= 3 {
			rows = append(rows, boxRow{text: s.hot.Render(fmt.Sprintf("󰈸 best run x%d", v.best))})
		}
		rows = append(rows, boxRow{}, boxRow{text: s.faint.Render(plural(due, "card") + " still due")})
		if v.missed > 0 && len(v.missedOrder) > 0 {
			reserve := 2
			if !sideMascot && a.st.Settings.Mascot && strings.TrimSpace(v.say) != "" {
				reserve += 2
			}
			avail := maxCardH - 2 - len(rows) - reserve
			if avail < 2 {
				avail += 2 // blank rows above can be dropped by compactBoxRows
			}
			if avail >= 2 {
				hdr := "Missed — review tomorrow:"
				if v.ahead {
					hdr = "Missed this session:"
				}
				showN := min(len(v.missedOrder), min(4, max(1, avail-1)))
				overflow := len(v.missedOrder) - showN
				if overflow > 0 && showN > 1 && avail-1 < showN+1 {
					showN--
					overflow = len(v.missedOrder) - showN
				}
				rows = append(rows, boxRow{}, boxRow{text: s.faint.Render(hdr)})
				for _, cid := range v.missedOrder[:showN] {
					if lbl := v.missedCardLabel(a, cid, max(1, iw-2)); lbl != "" {
						rows = append(rows, boxRow{text: s.bad.Render("•") + " " + lbl})
					}
				}
				if overflow > 0 {
					rows = append(rows, boxRow{text: s.faint.Render(fmt.Sprintf("  +%d more", overflow))})
				}
			}
		}
		if !sideMascot && a.st.Settings.Mascot && strings.TrimSpace(v.say) != "" {
			chip := mascot.Face(v.mood, a.mascotFrame(), s.pal)
			tail := lipgloss.NewStyle().Foreground(mascot.TailColor(s.pal)).Bold(true).Render("◂")
			say := fitSay(mascot.Clean(v.say), max(1, iw-9))
			sayLine := chip + " " + tail + " " + s.faint.Render(say)
			if say != "" {
				rows = append(rows, boxRow{}, boxRow{text: sayLine})
			}
		}
		if due > 0 {
			sel := max(0, min(v.btnSel, 1))
			rows = append(rows, boxRow{}, boxRow{text: reviewButtonPair(s, []string{"Review next batch", "Back to home"}, sel)})
			keys = []string{"←→", "choose", "enter", "select", "esc", "home"}
		} else {
			rows = append(rows, boxRow{}, boxRow{text: s.badge.Render("▸ Back to home")})
			keys = []string{"enter", "select", "esc", "home"}
		}
		if len(rows)+2 > maxCardH {
			rows = compactBoxRows(rows, max(1, maxCardH-2), 1)
		}
		boxLines = s.box(w, s.title.Render("󰑓 Review"), "", rows, "", s.accent)

	default:
		boxLines, keys = v.card(a, w, maxCardH, sideMascot)
		cardY++
		reach = v.reach(a, w, maxCardH, len(boxLines), sideMascot)
	}

	rows := make([]string, a.h)
	for i := range rows {
		rows[i] = strings.Repeat(" ", a.w)
	}

	mx := 0
	if sideMascot {
		sw := mascot.Width()
		mx = max(0, (a.w-(sw+2+cw))/2)
		x = mx + sw + 2
		pcol := a.portraitColumn(v.mood, a.mascotFrame(), v.say, 6)
		splice(rows, pcol, mx, 1+y0, a.w, a.w)
	}

	if !v.done && len(v.ids) > 0 {
		splice(rows, []string{v.rail(a, cw-2)}, x+1, 1+y0, a.w, a.w)
	}

	splice(rows, boxLines, x, cardY, a.w, a.w)

	v.box = [4]int{x, cardY, cw, len(boxLines)}
	if sideMascot {
		a.fx.setKeep(v.box, [4]int{mx, 1 + y0, mascot.Width(), 6 + mascot.Height()})
	} else {
		a.fx.setKeep(v.box)
	}

	return a.docked(rows, x, cw, y0, cardY+max(reach, len(boxLines)), s.faint.Render(crumb), keys...)
}

// card is the current card's two boxes, w wide and at most maxH tall, and its
// footer keys.
func (v *reviewView) card(a *App, w, maxH int, sideMascot bool) (rows, keys []string) {
	s := a.sty
	iw := max(1, w-4)
	st := v.step()
	kindTag := "QUIZ"
	if st.Kind == "type" {
		kindTag = "TYPE"
	}
	badge := s.badge.Render(kindTag)
	crumbW := w - 7 - lipgloss.Width(badge)
	icon := v.l.Track.Icon + "  "
	c := cardIn{
		title:  badge + " " + s.faint.Render(icon+fitText(v.l.Track.Title+" › "+v.l.Title, max(1, crumbW-lipgloss.Width(icon)))),
		task:   a.prose(iw, st.Prompt, "task"),
		aTitle: s.bold.Render(answerTitle[st.Kind]),
		aLabel: func(int) string { return v.boxMetaLabel(a) },
		col:    s.subtle, done: v.answered, cutTask: v.answered,
	}
	if !sideMascot && a.st.Settings.Mascot {
		c.chip = mascot.Face(v.mood, a.mascotFrame(), s.pal)
	}
	switch {
	case v.answered && v.correct:
		c.col = s.green
	case v.answered:
		c.col = s.red
	case v.retrying:
		c.col = s.cyan
	}
	if st.Kind == "type" {
		in := v.input.View()
		mark := func(g string) string { return exact(in, max(0, iw-2)) + " " + g }
		switch {
		case v.answered && v.correct:
			in = mark(s.ok.Render("✓"))
		case v.answered:
			in = mark(s.bad.Render("✗"))
		case v.retrying:
			in = markRow(mark(lipgloss.NewStyle().Foreground(s.cyan).Render("\U000F0336")))
		default:
			in = markRow(in)
		}
		c.mids = []midAlt{{[]string{in}, [2]int{0, 1}}}
	} else {
		c.mids = []midAlt{v.choiceRows(a, iw, 0)}
		if v.answered {
			c.mids = append(c.mids, v.choiceRows(a, iw, 1), v.choiceRows(a, iw, 2))
		}
	}
	c.fb, c.pinned = v.feedback(a, iw, c.chip)
	c.chipInFB = len(c.fb) > 0 && c.chip != ""
	switch {
	case v.answered && v.i+1 >= len(v.ids):
		c.button, keys = s.button("enter", "Finish"), []string{"enter", "finish"}
	case v.answered:
		c.button, keys = s.button("enter", "Next card"), []string{"enter", "next card"}
	case st.Kind == "type":
		c.button = s.button("enter", "Check")
		c.cue = func(room int) string { return fitCue(s, room, "alt+a shows the answer", "alt+a answer") }
		keys = []string{"enter", "check", "alt+a", "show answer", "esc", "home"}
	default:
		n := len(st.Choices)
		c.button = s.button("enter", "Check")
		c.cue = func(room int) string {
			return fitCue(s, room, fmt.Sprintf("Press 1-%d, or ↑↓ then enter", n), fmt.Sprintf("1-%d or ↑↓", n))
		}
		keys = []string{fmt.Sprintf("↑↓/1-%d", n), "choose", "enter", "check", "esc", "home"}
	}
	f := s.fitCard(c, w, maxH, airy(a.h), 0, v.explainOff)
	v.explainOff, v.explainMax, v.explainVis = f.stripOff, f.stripMax, f.stripVis
	v.qH = f.qH
	if v.answered {
		if v.explainMax > 0 {
			keys = append(keys, "pgup/dn", "more")
		}
		keys = append(keys, "esc", "home")
	}
	return f.rows, keys
}

// reach is how tall the current card can get (graded right, or wrong with its
// longest feedback), so the footer under it stays put. now is its height at
// this moment.
func (v *reviewView) reach(a *App, w, maxH, now int, sideMascot bool) int {
	st := v.step()
	if key := fmt.Sprint(v.ids[v.i], w, maxH, a.h); key != v.reachKey {
		v.reachKey, v.reachH = key, 0
		try := func(correct bool, sel int) {
			c := *v // drawn and dropped
			c.answered, c.correct, c.sel = true, correct, sel
			c.lastTyped = st.Answer + " x"
			if !v.answered {
				c.nextBox = c.prevBox
			}
			rows, _ := c.card(a, w, maxH, sideMascot)
			v.reachH = max(v.reachH, len(rows))
		}
		try(true, v.sel)
		for i := range max(1, len(v.order)) {
			if st.Kind != "quiz" || v.order[i] != st.Correct {
				try(false, i)
			}
		}
	}
	v.reachH = max(v.reachH, now)
	return v.reachH
}

// choiceRows renders the quiz choices: mode 0 all, 1 the right one and the
// pick, 2 only the right one.
func (v *reviewView) choiceRows(a *App, iw, mode int) midAlt {
	s, st := a.sty, v.step()
	var m midAlt
	for i, oi := range v.order {
		if mode == 1 && oi != st.Correct && i != v.sel || mode == 2 && oi != st.Correct {
			continue
		}
		cs := choiceIdle
		switch {
		case v.answered && oi == st.Correct:
			cs = choiceRight
		case v.answered && i == v.sel:
			cs = choiceWrong
		case !v.answered && i == v.sel:
			cs = choiceSel
		}
		ls := lines(choiceRow(s, i, st.Choices[oi], cs, max(1, iw-7)))
		if cs == choiceSel || cs == choiceRight {
			m.keep = [2]int{len(m.rows), len(m.rows) + len(ls)}
		}
		m.rows = append(m.rows, ls...)
	}
	return m
}

// feedback is the strip under the answer: the near-miss nudge while retrying;
// once graded the result, the diagnosis and the answer (pinned), then the
// explanation (scrolls).
func (v *reviewView) feedback(a *App, iw int, chip string) (out []string, pinned int) {
	s, st := a.sty, v.step()
	pre, ind := "", ""
	if chip != "" {
		pre, ind = chip+" ", strings.Repeat(" ", lipgloss.Width(chip)+1)
	}
	if !v.answered {
		if st.Kind != "type" || !v.retrying {
			return nil, 0
		}
		cy := lipgloss.NewStyle().Foreground(s.cyan)
		head := cy.Render("▌") + " " + pre + cy.Render("\U000F0336") + " "
		msg := fitText("Close — check spelling and try once more.", max(1, iw-lipgloss.Width(head)))
		return []string{head + s.text.Render(msg)}, 1
	}
	col, hs := s.red, s.bad
	if v.correct {
		col, hs = s.green, s.ok
	}
	rule := lipgloss.NewStyle().Foreground(col).Render("▌") + " "
	fbW := max(1, iw-2-len(ind))
	for i, ln := range lines(wrap(v.feedbackLine(fbW), fbW)) {
		p := ind
		if i == 0 {
			p = pre
		}
		out = append(out, rule+p+hs.Render(ln))
	}
	if st.Kind == "quiz" && !v.correct && v.sel >= 0 && v.sel < len(v.order) {
		if orig := v.order[v.sel]; len(st.Why) == len(st.Choices) && orig >= 0 && orig < len(st.Why) {
			for _, wl := range lines(wrap(strings.TrimSpace(st.Why[orig]), max(1, fbW-2))) {
				out = append(out, rule+ind+"  "+s.text.Render(wl))
			}
		}
	}
	if st.Kind == "type" && !v.correct {
		if v.lastTyped != "" {
			if diag := diagnoseTypeMiss(st.Answer, v.lastTyped); diag != "" && !strings.HasPrefix(diag, "Not quite:") {
				for _, dl := range lines(wrap(diag, max(1, iw-2))) {
					out = append(out, rule+s.warn.Render(dl))
				}
			}
		}
		out = append(out, rule+s.faint.Render("Answer: ")+s.code.Render(" "+xansi.Truncate(st.Answer, max(1, iw-12), "…")+" "))
	}
	pinned = len(out)
	for _, el := range v.renderExplain(a, v.ids[v.i], max(1, iw-2), st.Explain) {
		out = append(out, rule+el)
	}
	return out, pinned
}

// compactBoxRows drops blank spacer rows while keeping the last keepTail rows.
func compactBoxRows(rows []boxRow, capN, keepTail int) []boxRow {
	if len(rows) <= capN {
		return rows
	}
	keepTail = min(keepTail, len(rows))
	head := rows[:len(rows)-keepTail]
	tail := rows[len(rows)-keepTail:]
	var filtered []boxRow
	for _, r := range head {
		if r.text == "" && !r.div {
			continue
		}
		filtered = append(filtered, r)
	}
	allow := max(0, capN-len(tail))
	if len(filtered) > allow {
		filtered = filtered[:allow]
	}
	return append(filtered, tail...)
}
