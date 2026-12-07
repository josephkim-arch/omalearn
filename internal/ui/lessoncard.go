package ui

// The lesson screen's layout: a centred stage holding the progress rail and
// the step's two boxes (twobox.go), plus the Guide in the same stage
// rectangle. Everything is drawn from state at view time.

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
)

const (
	stageW      = 80 // the lesson card's widest (76 columns of text)
	stageH      = 28 // the card's tallest, borders and the shell's key row included
	stageAnchor = 24 // rail + a typical card: the block centred on tall terminals
	shellCap    = 12 // scrollback grows with output up to this, then scrolls
	shellKeep   = 4  // rows of the newest output that come before blank rows
	outRest     = 3  // explore output rows while it runs or when short
	outCap      = 12 // explore output grows to this, then scrolls
)

// shellRest is the practice shell's scrollback rows before there is output.
// Three hold a failed command, its error and its exit code, so at 24 rows the
// input line stays put through a wrong try and its hint.
func shellRest(h int) int {
	switch {
	case h >= 30:
		return 5
	case airy(h):
		return 3
	}
	return 2
}

// Feedback states of the current step (the strip under the answer area).
const (
	fbNone    = iota
	fbWrong   // a wrong try (red)
	fbNeutral // a practice command ran fine (or explored) without finishing the task
	fbTimeout // a practice command was stopped after the time limit
)

// cardW is the lesson card's width on a w-wide screen (also the Guide,
// Done and Review card width).
func cardW(w int) int {
	if w >= 80 {
		return min(stageW, w-4)
	}
	return max(w-2, 0)
}

// stage is the lesson stage on a w×h screen: the card's left column x, the
// body row y0 of the progress rail (the card's top border is the row under
// it), the card's width cw and its height cap maxH. It depends only on the
// terminal size, so the task never moves between steps or as the card grows.
func stage(w, h int) (x, y0, cw, maxH int) {
	bh := h - 2 // rows between the header and the footer
	cw = cardW(w)
	x = (w - cw) / 2
	y0 = max(0, min((bh-stageAnchor)/2, bh-1-stageH))
	maxH = max(0, min(stageH, bh-1-y0))
	return
}

// reach is how tall the current step's card can get, so the footer goes under
// that and stays put while the step is open. now is its height at this moment.
// Quiz and type cards are measured with their longest feedback, the hint and
// the answer open, and solved. An explore card only grows when its output
// lands, so the footer settles then. A practice card can always grow to maxH,
// so it doesn't ask.
func (v *lessonView) reach(a *App, w, maxH, now int, chip string) int {
	st := v.cur()
	key := [5]int{v.step, w, maxH, a.h}
	if v.exploring {
		key[4] = 1
	}
	if key != v.reachKey {
		v.reachKey, v.reachH = key, 0
		try := func(set func(c *lessonView)) {
			c := *v // drawn and dropped
			c.welcome, c.busy, c.fb = "", false, fbNone
			set(&c)
			v.reachH = max(v.reachH, len(c.stepCard(a, w, maxH, chip)))
		}
		wrong := func(diag string) {
			try(func(c *lessonView) {
				c.solved, c.fb, c.fbDiag, c.tries, c.showHint, c.showAnswer = false, fbWrong, diag, 2, true, true
			})
		}
		switch {
		case v.exploring:
		case st.Kind == "quiz" && len(st.Why) == len(st.Choices):
			for i, why := range st.Why {
				if i != st.Correct {
					wrong(why)
				}
			}
		case st.Kind == "quiz":
			wrong("")
		case st.Kind == "type":
			wrong(diagnoseTypeMiss(st.Answer, "not "+st.Answer))
		}
		if !v.exploring {
			try(func(c *lessonView) { c.solved, c.dailyWon = true, c.daily >= 0 })
		}
	}
	v.reachH = max(v.reachH, now)
	return v.reachH
}

// stepLabel is the progress label of step i of n ("3 of 7").
func stepLabel(i, n int) string { return fmt.Sprintf("%d of %d", i+1, n) }

var (
	kindBadge = map[string]string{"read": "READ", "quiz": "QUIZ", "type": "TYPE", "explore": "EXPLORE", "do": "PRACTICE"}
	// answerTitle and answerTag head the answer box.
	answerTitle = map[string]string{"read": "Continue", "quiz": "Pick the right answer", "type": "Write the command", "do": "PRACTICE SHELL"}
	answerTag   = map[string]string{"type": "checked, not run", "explore": "ran for you · read-only"}
	kindName    = map[string]string{"read": "read", "quiz": "quiz", "type": "type", "explore": "explore", "do": "practice"}
)

const spinner = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"

func (a *App) spin() string { return string([]rune(spinner)[a.frame%10]) }

// lines splits a block into lines ("" is none).
func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// cutLines keeps n lines of a block, the last ending in "…" when cut, while
// preserving ANSI styling on the kept prefix.
func (s styles) cutLines(ls []string, n, w int) []string {
	if n <= 0 {
		return nil
	}
	if len(ls) <= n {
		return ls
	}
	out := append([]string(nil), ls[:n]...)
	l := strings.TrimRight(xansi.Strip(out[n-1]), " ")
	cut := xansi.Truncate(l, max(0, w-1), "")
	if lipgloss.Width(l) > w-1 {
		if i := strings.LastIndexByte(cut, ' '); i >= (w-1)/2 {
			cut = cut[:i]
		}
	}
	k := lipgloss.Width(strings.TrimRight(cut, " ,;:-–—·("))
	out[n-1] = xansi.Truncate(out[n-1], k, "\x1b[m") + s.text.Render("…")
	return out
}

func clampAdd(off, d, mx int) int { return min(max(off+d, 0), max(mx, 0)) }

// md renders markdown at width w, cached per view (restyle and width
// changes clear the cache).
func (v *lessonView) md(a *App, w int, src string) string {
	w = max(1, w)
	if v.mdc == nil {
		v.mdc = map[string]string{}
	}
	k := strconv.Itoa(w) + "\x00" + src
	if out, ok := v.mdc[k]; ok {
		return out
	}
	out := a.sty.md(a.renderer(w), src)
	if len(v.mdc) > 256 {
		clear(v.mdc)
	}
	v.mdc[k] = out
	return out
}

// dhhFrame is DHH's animation frame (thinking while a command runs).
func (v *lessonView) dhhFrame(a *App) int {
	if v.running && a.effectsOn() {
		return a.frame/3 + 1
	}
	return a.mascotFrame()
}

// ── the step card ───────────────────────────────────────────────

// button is the on-card call to action: exactly what enter does now.
func (v *lessonView) button(a *App) string {
	s := a.sty
	st := v.cur()
	switch {
	case v.egg != nil:
		return s.button("any key", "Skip")
	case v.running:
		return s.button("ctrl+c", "Stop")
	case v.busy:
		return s.title.Render(a.spin()) + " " + s.faint.Render(v.busyLabel)
	case v.rs:
		if v.rsHasMatch(a) {
			return s.button("enter", "Run")
		}
		return s.button("enter", "Cancel")
	case st.Kind == "do" && (!v.solved || strings.TrimSpace(v.input.Value()) != ""):
		return s.button("enter", "Run") // even when solved: a typed line runs
	}
	next := "Continue"
	if v.daily >= 0 {
		next = "Back home"
	}
	switch st.Kind {
	case "quiz", "type":
		if !v.solved {
			return s.button("enter", "Check")
		}
	case "read":
		if !v.solved && strings.TrimSpace(st.Explain) != "" {
			return s.button("enter", "Got it")
		}
	}
	return s.button("enter", next)
}

// helpCues are progressively shorter labels for the next help a stuck learner
// can ask for: the hint while there is one to show, then the answer on graded
// steps.
func (v *lessonView) helpCues() []string {
	st := v.cur()
	switch {
	case v.solved:
		return nil
	case strings.TrimSpace(st.Hint) != "" && !v.showHint:
		return []string{"alt+h shows a hint", "alt+h hint"}
	case graded(st.Kind) && !v.showAnswer:
		if st.Kind == "quiz" {
			return []string{"alt+a shows the answer", "alt+a answer"}
		}
		return []string{
			"alt+a shows the answer (counts as a miss)",
			"alt+a shows the answer",
			"alt+a answer",
		}
	}
	return nil
}

// stripFor is the feedback strip under the answer area (with how many of its
// rows are pinned), whether DHH's chip was placed inside it, and a cue
// callback sized to the button row's actual remaining width.
func (v *lessonView) stripFor(a *App, iw int, chip string) (strip []string, pinned int, chipUsed bool, cue func(int) string) {
	s := a.sty
	st := v.cur()
	rule := func(c color.Color) string { return lipgloss.NewStyle().Foreground(c).Render("▌") + " " }
	line := func(r string, hs lipgloss.Style, text string) {
		ind := ""
		if chip != "" && len(strip) == 0 {
			ind = strings.Repeat(" ", lipgloss.Width(chip)+1)
			chipUsed = true
		}
		w := max(1, iw-lipgloss.Width(r)-len(ind))
		for i, l := range lines(wrap(text, w)) {
			pre := ind
			if i == 0 && ind != "" {
				pre = chip + " "
			}
			strip = append(strip, r+pre+hs.Render(l))
		}
	}
	welcomeCue := func(room int) string {
		if v.welcome == "" || v.busy {
			return ""
		}
		cand := s.key.Render("shift+enter") + " " + s.faint.Render("start fresh")
		if lipgloss.Width(cand) <= room {
			return cand
		}
		return ""
	}
	switch {
	case v.solved:
		msg := praise[(v.step+len(v.l.ID))%len(praise)]
		switch st.Kind {
		case "explore":
			msg = "Got it."
		case "read":
			msg = "Done."
		}
		line(rule(s.green), s.ok, "✓ "+msg)
		if v.dailyWon {
			line(rule(s.green), s.title, "󰃭 Daily challenge done")
		}
		pinned = len(strip)
		if strings.TrimSpace(st.Explain) != "" {
			for _, l := range a.prose(iw-2, st.Explain, "explain") {
				strip = append(strip, rule(s.green)+l)
			}
		}
		return strip, pinned, chipUsed, nil
	case st.Kind == "explore" && !v.busy && strings.TrimSpace(st.Explain) != "":
		if v.welcome != "" {
			line("", s.faint, v.welcome)
		}
		pinned = len(strip)
		for _, l := range a.prose(iw-2, st.Explain, "explain") {
			strip = append(strip, rule(s.cyan)+l)
		}
		return strip, pinned, chipUsed, welcomeCue
	case v.fb == fbTimeout:
		line(rule(s.yellow), s.warn, "Stopped after 10 s: endless or interactive commands can't run here.")
	case v.fb == fbWrong:
		if st.Kind == "quiz" && v.fbDiag != "" {
			r := rule(s.red)
			chipW := 0
			if chip != "" && len(strip) == 0 {
				chipW = lipgloss.Width(chip) + 1
				chipUsed = true
			}
			const markW = 2 // "✗ "
			w := max(1, iw-lipgloss.Width(r)-chipW-markW)
			wl := lines(wrap(v.fbDiag, w))
			if len(wl) == 0 {
				wl = []string{""}
			}
			const pickAgain = " Pick again."
			if last := wl[len(wl)-1]; lipgloss.Width(last)+lipgloss.Width(pickAgain) <= w {
				wl[len(wl)-1] = last + pickAgain
			}
			hang := strings.Repeat(" ", chipW+markW)
			for i, l := range wl {
				if i == 0 {
					pre := ""
					if chipW > 0 {
						pre = chip + " "
					}
					strip = append(strip, r+pre+s.bad.Render("✗ ")+s.text.Render(l))
				} else {
					strip = append(strip, r+hang+s.text.Render(l))
				}
			}
		} else {
			msg := "✗ Not that one. Pick again."
			switch st.Kind {
			case "type":
				if v.fbDiag != "" {
					msg = "✗ " + v.fbDiag
				} else {
					msg = "✗ Not quite — edit it and try again."
				}
			case "do":
				if v.fbDiag != "" {
					msg = "✗ " + v.fbDiag
				} else {
					msg = fmt.Sprintf("✗ Command failed (exit %d). Check the output above and try again.", v.fbCode)
				}
			}
			line(rule(s.red), s.bad, msg)
		}
	case v.fb == fbNeutral:
		msg := v.fbDiag
		if msg == "" {
			msg = "Ran fine; the task isn't done yet."
		}
		line(rule(s.cyan), s.text, "\U000F0336 "+msg)
	case v.welcome != "":
		line("", s.faint, v.welcome)
	}
	pinned = len(strip)
	var help []string
	if v.fb != fbNone && (st.Kind != "quiz" || v.tries >= 2) {
		help = v.helpCues()
	}
	switch {
	case len(help) > 0:
		cue = func(room int) string { return fitCue(s, room, help...) }
	case v.welcome != "" && !v.busy:
		cue = welcomeCue
	case len(strip) > 0 || v.busy:
	case st.Kind == "quiz":
		n := len(st.Choices)
		cue = func(room int) string {
			return fitCue(s, room,
				fmt.Sprintf("Press 1-%d, or ↑↓ then enter", n),
				fmt.Sprintf("1-%d or ↑↓ + enter", n),
				fmt.Sprintf("1-%d or ↑↓", n),
			)
		}
	}
	return strip, pinned, chipUsed, cue
}

// fitCue is the first of the cues that fits in room cells, faint ("" if none).
func fitCue(s styles, room int, cues ...string) string {
	for _, c := range cues {
		if lipgloss.Width(c) <= room {
			return s.faint.Render(c)
		}
	}
	return ""
}

// noteBlock renders the step's optional just-in-time concept note right under
// the task prompt, so reference facts sit where the learner uses them.
func (v *lessonView) noteBlock(a *App, w int) []string {
	st := v.cur()
	if strings.TrimSpace(st.Note) == "" {
		return nil
	}
	s := a.sty
	r := lipgloss.NewStyle().Foreground(s.cyan).Render("▎") + " "
	bw := max(1, w-2)
	var out []string
	for _, l := range a.prose(bw, st.Note, "note") {
		out = append(out, r+l)
	}
	return out
}

// helpBlocks are the revealed hint and answer in the answer box's strip, only
// for steps that have them.
func (v *lessonView) helpBlocks(a *App, w int) (hint, ans []string) {
	s := a.sty
	st := v.cur()
	block := func(col color.Color, label string, body []string) []string {
		r := lipgloss.NewStyle().Foreground(col).Render("▎") + " "
		var out []string
		for i, l := range body {
			lab := strings.Repeat(" ", 7)
			if i == 0 {
				lab = lipgloss.NewStyle().Foreground(col).Bold(true).Render(fmt.Sprintf("%-7s", label))
			}
			out = append(out, r+lab+l)
		}
		return out
	}
	bw := max(1, w-9)
	if v.showHint && strings.TrimSpace(st.Hint) != "" && st.Kind != "read" && st.Kind != "explore" {
		hint = block(s.yellow, "Hint", lines(v.md(a, bw, st.Hint)))
	}
	if v.showAnswer && graded(st.Kind) {
		var body []string
		if st.Kind == "quiz" {
			body = lines(s.inline(st.Choices[st.Correct], s.text, bw))
		} else if st.Answer != "" {
			body = lines(s.codeLines(wrap(st.Answer, max(1, bw-2))))
		}
		if len(body) > 0 {
			ans = block(s.blue, "Answer", body)
		}
	}
	return hint, ans
}

// helpMax is the strip rows, blank ones included, that one line of feedback
// and the hint take once both are open.
func (v *lessonView) helpMax(a *App, w int) int {
	st := v.cur()
	switch {
	case !graded(st.Kind):
		return 0
	case strings.TrimSpace(st.Hint) == "":
		return 2
	}
	return 3 + len(lines(v.md(a, max(1, w-9), st.Hint)))
}

// choiceRows are the quiz's numbered choices (only the right one when
// onlyRight), with the rows of the selected one.
func (v *lessonView) choiceRows(a *App, iw int, onlyRight bool) (rows []string, from, to int) {
	s := a.sty
	st := v.cur()
	tw := max(1, iw-7)
	for i, oi := range v.order {
		if onlyRight && oi != st.Correct {
			continue
		}
		c := st.Choices[oi]
		var ls []string
		switch {
		case v.solved && oi == st.Correct:
			ls = lines(choiceRow(s, i, c, choiceRight, tw))
		case v.isQuizWrong(i) && i == v.quizSel && !v.solved:
			ls = lines(choiceRow(s, i, c, choiceWrongSel, tw))
		case v.isQuizWrong(i):
			if i == v.quizLastWrong {
				ls = lines(choiceRow(s, i, c, choiceWrong, tw))
			} else {
				ls = lines(indentRest("    "+s.faint.Render("✗")+"  "+s.inline(c, s.faint.Strikethrough(true), tw), 7))
			}
		case i == v.quizSel && !v.solved:
			ls = lines(choiceRow(s, i, c, choiceSel, tw))
		default:
			ls = lines(choiceRow(s, i, c, choiceIdle, tw))
		}
		if (onlyRight && oi == st.Correct) || (!onlyRight && i == v.quizSel) {
			from, to = len(rows), len(rows)+len(ls)
		}
		rows = append(rows, ls...)
	}
	return rows, from, to
}

// outputRows is the explore step's command output in h rows.
func (v *lessonView) outputRows(h int) []string {
	v.outMax, v.outVis = max(0, len(v.out)-h), h
	v.outOff = min(max(v.outOff, 0), v.outMax)
	return v.out[v.outOff:min(len(v.out), v.outOff+h)]
}

// shellRows is the practice shell's last n scrollback rows (scrolled up by
// shellUp), bottom-aligned so the fresh placeholder sits right above the rule
// and nothing jumps on the first run.
func (v *lessonView) shellRows(n int) []string {
	total := len(v.shell)
	if n <= 0 {
		v.shellMax, v.shellVis = max(0, total), 0
		v.shellUp = min(max(v.shellUp, 0), v.shellMax)
		return nil
	}
	v.shellMax, v.shellVis = max(0, total-n), n
	v.shellUp = min(max(v.shellUp, 0), v.shellMax)
	end := total - v.shellUp
	out := append([]string(nil), v.shell[max(0, end-n):end]...)
	for len(out) < n {
		out = append([]string{""}, out...)
	}
	return out
}

// shellSection is the practice shell in h rows: scrollback, completions and
// the input line. An easter egg animation takes the whole section while it
// plays.
func (v *lessonView) shellSection(a *App, iw int) func(h int) []string {
	return func(h int) []string {
		if h <= 0 {
			return nil
		}
		if v.egg != nil {
			return lines(padLines(v.egg.View(iw, h), h))
		}
		comp := ""
		if !v.rs && len(v.comps) > 0 {
			comp = v.renderCompsRow(a, iw)
		}
		n := h - 1
		if comp != "" {
			if n >= 1 {
				n--
			} else {
				comp = ""
			}
		}
		rows := v.shellRows(n)
		if comp != "" {
			rows = append(rows, comp)
		}
		in := v.inputRow(a, iw)
		switch {
		case v.running && v.input.Value() == "":
			in = "" // as in a real terminal: no prompt until the command ends
		case !v.busy:
			in = markRow(in)
		}
		return append(rows, in)
	}
}

// renderCompsRow renders the single-row Tab completion list by fitting whole
// candidate names joined by two spaces (never cutting a name mid-token) and
// right-aligning "+K more" in s.faint with >= 2 spaces whenever items overflow.
func (v *lessonView) renderCompsRow(a *App, iw int) string {
	if len(v.comps) == 0 || iw <= 0 {
		return ""
	}
	s := a.sty
	items := v.comps
	extra := 0
	if last := items[len(items)-1]; strings.HasPrefix(last, "+") && strings.HasSuffix(last, " more") {
		if n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(last, "+"), " more")); err == nil && n > 0 {
			extra = n
			items = items[:len(items)-1]
		}
	}
	heads := lessonCmdHeads(v.l)
	styleItem := func(name string) string {
		switch {
		case strings.HasSuffix(name, "/"):
			return s.info.Render(name)
		case slices.Contains(heads, name):
			return s.bold.Render(name)
		default:
			return s.text.Render(name)
		}
	}
	if extra == 0 {
		totalW := 0
		for i, item := range items {
			if i > 0 {
				totalW += 2
			}
			totalW += lipgloss.Width(item)
		}
		if totalW <= iw {
			parts := make([]string, len(items))
			for i, item := range items {
				parts[i] = styleItem(item)
			}
			return strings.Join(parts, "  ")
		}
	}
	shown, curW := 0, 0
	for i, item := range items {
		nextW := curW + lipgloss.Width(item)
		if i > 0 {
			nextW += 2
		}
		hidden := extra + len(items) - (i + 1)
		if hidden == 0 {
			if nextW <= iw {
				shown = i + 1
				curW = nextW
			}
			break
		}
		tagW := len(fmt.Sprintf("+%d more", hidden))
		if nextW+2+tagW <= iw {
			shown = i + 1
			curW = nextW
		} else {
			break
		}
	}
	hidden := extra + len(items) - shown
	if hidden <= 0 {
		parts := make([]string, shown)
		for i, item := range items[:shown] {
			parts[i] = styleItem(item)
		}
		return strings.Join(parts, "  ")
	}
	if shown == 0 {
		if len(items) == 1 && extra == 0 {
			return xansi.Truncate(styleItem(items[0]), iw, "…")
		}
		tag := s.faint.Render(fmt.Sprintf("+%d more", hidden))
		if tw := lipgloss.Width(tag); tw <= iw {
			return strings.Repeat(" ", iw-tw) + tag
		}
		return xansi.Truncate(tag, iw, "…")
	}
	parts := make([]string, shown)
	for i, item := range items[:shown] {
		parts[i] = styleItem(item)
	}
	left := strings.Join(parts, "  ")
	tag := s.faint.Render(fmt.Sprintf("+%d more", hidden))
	gap := iw - lipgloss.Width(left) - lipgloss.Width(tag)
	return left + strings.Repeat(" ", max(2, gap)) + tag
}

// shellWant is the practice shell's rows (scrollback and input) for the
// output this step has produced, and need the part of them that comes before
// blank rows: the last command and its output, or their end. Completions
// borrow a scrollback row, so the input never moves on tab.
func (v *lessonView) shellWant(h int) (need, want int) {
	if v.egg != nil {
		return shellCap + 1, shellCap + 1 // an easter egg animation gets the full shell height
	}
	keep := shellCap
	if airy(h) {
		keep = shellKeep
	}
	return min(max(v.lastRows, 2), keep) + 1, min(max(v.stepRows, shellRest(h), v.shellHW), shellCap) + 1
}

// shellKeys is the practice shell's key row in w cells, right above the footer
// on every practice step. It stays the same whatever the shell is doing; only an
// easter egg animation and a reverse search, whose own keys are in the footer,
// blank it.
func (v *lessonView) shellKeys(a *App, w int) string {
	if v.egg != nil || v.rs {
		return ""
	}
	return " " + a.sty.keysFit(w-2, "tab", "complete", "↑↓", "history", "ctrl+r", "search", "ctrl+l", "clear")
}

// answerCol is the answer box's border: neutral until there is news. Every
// colour has words or a glyph saying the same thing inside the box.
func (v *lessonView) answerCol(s styles) color.Color {
	switch {
	case v.solved:
		return s.green
	case v.running || v.exploring:
		return s.accent
	case v.fb == fbWrong:
		return s.red
	case v.fb == fbNeutral:
		return s.cyan
	case v.fb == fbTimeout:
		return s.yellow
	}
	return s.subtle
}

// stepCard is the current step's two boxes, w wide and at most maxH tall.
func (v *lessonView) stepCard(a *App, w, maxH int, chip string) []string {
	s := a.sty
	st := v.cur()
	iw := w - 4
	v.outVis, v.shellVis = 0, 0
	if iw < 1 {
		return nil
	}
	btn := v.button(a)
	fb, pinned, chipUsed, cue := v.stripFor(a, iw, chip)
	aTitle := ""
	if t := answerTitle[st.Kind]; t != "" {
		aTitle = s.bold.Render(t)
	}
	c := cardIn{
		title: s.badge.Render(kindBadge[st.Kind]), aTitle: aTitle,
		col: v.answerCol(s), fb: fb, pinned: pinned, chip: chip, chipInFB: chipUsed, cue: cue, button: btn,
		hold: v.running, done: v.solved || st.Kind == "explore", cutTask: v.solved && st.Kind != "explore",
		aLabel: func(int) string {
			if answerTag[st.Kind] == "" {
				return ""
			}
			return s.faint.Render(answerTag[st.Kind])
		},
	}
	if a.st.Settings.Mascot {
		c.say = v.say
	}
	c.task, c.note = a.prose(iw, st.Prompt, "task"), v.noteBlock(a, iw)
	c.hint, c.ans = v.helpBlocks(a, iw)
	if v.solved {
		c.hint, c.ans = nil, nil // the explanation says it now
	} else {
		c.hw, c.sepHW = v.fbHW, v.sepHW
		c.help = v.helpMax(a, iw)
	}
	busy := ""
	if v.busy {
		busy = s.title.Render(a.spin()) + " " + s.faint.Render(v.busyLabel)
	}
	switch st.Kind {
	case "read":
		c.body, c.task, c.note = c.task, nil, nil
		if v.solved && strings.TrimSpace(st.Explain) != "" {
			c.aTitle = s.bold.Render("Takeaway")
		}
		c.more = func(room int) string {
			if v.bodyMax > 0 {
				return fitCue(s, room, "↑↓ scrolls the rest", "↑↓ scroll")
			}
			return ""
		}
	case "quiz":
		rows, from, to := v.choiceRows(a, iw, false)
		c.mids = []midAlt{{rows, [2]int{from, to}}}
		if v.solved {
			r, f, t := v.choiceRows(a, iw, true)
			c.mids = append(c.mids, midAlt{r, [2]int{f, t}})
		}
	case "type":
		in := v.input.View()
		if v.solved {
			in = exact(in, max(0, iw-2)) + " " + s.ok.Render("✓")
		} else {
			in = markRow(in)
		}
		c.mids = []midAlt{{[]string{in}, [2]int{0, 1}}}
	case "explore":
		c.aTitle = s.bold.Render("$ " + st.Command)
		c.flex, c.flexMin, c.flexWant = v.outputRows, 3, min(max(len(v.out), outRest), outCap)
		if len(v.out) <= outCap { // longer output scrolls anyway
			c.flexNeed = c.flexWant
		}
		c.flexMore = func() string { return s.moreLabel(v.outOff, v.outMax-v.outOff, " more lines") }
		if busy != "" {
			c.aLabel = func(int) string { return busy }
		}
		c.more = func(room int) string {
			if v.outMax > 0 && !v.solved {
				return fitCue(s, room, "↑↓ scrolls the output", "↑↓ scroll")
			}
			return ""
		}
	case "do":
		c.flex, c.flexMin, c.aMid = v.shellSection(a, iw), 2, true
		c.flexNeed, c.flexWant = v.shellWant(a.h)
		c.aLabel = func(room int) string {
			switch {
			case busy != "":
				if lipgloss.Width(busy) > room { // "preparing sandbox" at 60 columns
					first, _, _ := strings.Cut(v.busyLabel, " ")
					return s.title.Render(a.spin()) + " " + s.faint.Render(first)
				}
				return busy
			case v.egg == nil && v.shellMax > v.shellUp:
				up := fmt.Sprintf("↑ %d more", v.shellMax-v.shellUp)
				return fitCue(s, room, up+" · shift+↑", up)
			}
			return ""
		}
	}
	f := s.fitCard(c, w, maxH, airy(a.h), v.bodyOff, v.stripOff)
	v.bodyOff, v.bodyMax, v.bodyVis = f.bodyOff, f.bodyMax, f.bodyVis
	v.stripOff, v.stripMax, v.stripVis = f.stripOff, f.stripMax, f.stripVis
	v.cardRows, v.cardQEnd, v.cardTask, v.cardBtn, v.qH = f.at, f.qEnd, f.taskEnd, f.btn, f.qH
	if !v.solved {
		v.fbHW, v.sepHW = max(v.fbHW, f.strip), max(v.sepHW, f.sep)
	}
	return f.rows
}

// ── the Guide ───────────────────────────────────────────────────

// briefLines is the lesson's briefing for the Guide › Briefing tab: title,
// summary, intro, the commands it uses and its mix of steps.
func (v *lessonView) briefLines(a *App, iw int) []string {
	s := a.sty
	l := v.l
	var b []string
	b = append(b, s.bold.Render(l.Title)+"  "+s.pill.Render(l.Level))
	b = append(b, lines(s.faint.Render(wrap(l.Summary, iw)))...)
	if strings.TrimSpace(l.Intro) != "" {
		b = append(b, "")
		b = append(b, lines(v.md(a, iw, l.Intro))...)
	}
	if v.err != "" {
		b = append(b, "")
		b = append(b, lines(s.bad.Render(wrap("sandbox unavailable: "+v.err, iw)))...)
	}
	b = append(b, "")
	lab := s.faint.Bold(true)
	if len(l.Cmds) > 0 {
		var names []string
		for _, c := range l.Cmds {
			names = append(names, c.Name)
		}
		for i, row := range lines(wrap(strings.Join(names, " · "), max(1, iw-12))) {
			head := strings.Repeat(" ", 12)
			if i == 0 {
				head = lab.Render(fmt.Sprintf("%-12s", "YOU'LL USE"))
			}
			b = append(b, head+s.bold.Render(row))
		}
	}
	counts := map[string]int{}
	var order []string
	for _, st := range l.Steps {
		k := kindName[st.Kind]
		if counts[k] == 0 {
			order = append(order, k)
		}
		counts[k]++
	}
	var mix []string
	for _, k := range order {
		mix = append(mix, fmt.Sprintf("%d %s", counts[k], k))
	}
	for i, row := range lines(wrap(strings.Join(mix, " · "), max(1, iw-12))) {
		head := strings.Repeat(" ", 12)
		if i == 0 {
			head = lab.Render(fmt.Sprintf("%-12s", fmt.Sprintf("%d STEPS", len(l.Steps))))
		}
		b = append(b, head+s.text.Render(row))
	}
	return b
}

// guideTabs are the Guide's sections; a daily challenge can't jump between
// steps, so it has no Steps tab.
func (v *lessonView) guideTabs() []string {
	if v.daily >= 0 {
		return []string{"Briefing", "Commands", "Keys"}
	}
	return []string{"Briefing", "Commands", "Steps", "Keys"}
}

func (v *lessonView) guideTab() string {
	tabs := v.guideTabs()
	return tabs[min(max(v.guide-1, 0), len(tabs)-1)]
}

var guideKeys = [][2]string{
	{"enter", "the button on the card"},
	{"shift+enter", "start lesson from the beginning"},
	{"alt+h  f1", "hint (on steps that have one)"},
	{"alt+a  f2", "answer (counts as a miss)"},
	{"alt+n  f3", "next step"},
	{"alt+p  f4", "previous step"},
	{"→", "continue (solved quiz/type, explore)"},
	{"alt+r  f5", "reset the practice sandbox"},
	{"alt+g  f6", "this guide"},
	{"alt+/  f7", "search all commands"},
	{"1-4  ↑↓", "pick a quiz answer"},
	{"↑↓  pgup/pgdn", "scroll text and explanations"},
	{"shift+↑↓", "scroll the shell or the output"},
	{"tab", "complete (practice shell)"},
	{"ctrl+r", "reverse-search shell history"},
	{"ctrl+c", "stop command or search; else quit"},
	{"esc", "close the guide; else home"},
}

// fitGuideName truncates a command name to at most w cells cleanly (never leaving a
// trailing space or punctuation before "…") and right-pads to exact width w.
func fitGuideName(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s + strings.Repeat(" ", w-lipgloss.Width(s))
	}
	cut := strings.TrimRight(xansi.Truncate(s, max(0, w-1), ""), " ,;:-–—·(")
	out := cut + "…"
	return out + strings.Repeat(" ", max(0, w-lipgloss.Width(out)))
}

// guideCommands renders the Commands tab: a pinned search field (row 0) and
// crisp rail rule (row 1), plus either this lesson's commands (empty query) or
// ranked cross-curriculum hits with aligned columns and in-place expansion.
func (v *lessonView) guideCommands(a *App, iw int) (pinned, rows []string, from, to int) {
	s := a.sty
	v.syncGuidePlaceholder(a)
	q := strings.TrimSpace(v.guideQ.Value())
	wide := iw >= 70

	hereN := 0
	for _, h := range v.guideHits {
		if h.inHere {
			hereN++
		}
	}

	var right string
	switch {
	case q == "":
		right = s.faint.Render(fmt.Sprintf("this lesson · %d", len(v.l.Cmds)))
	case len(v.guideHits) == 0:
		right = s.bad.Render("0 matches")
	case wide:
		m := "matches"
		if len(v.guideHits) == 1 {
			m = "match"
		}
		if hereN > 0 {
			right = s.title.Render(fmt.Sprintf("%d %s · %d here", len(v.guideHits), m, hereN))
		} else {
			right = s.title.Render(fmt.Sprintf("%d %s", len(v.guideHits), m))
		}
	default:
		if hereN > 0 {
			right = s.title.Render(fmt.Sprintf("%d · %d here", len(v.guideHits), hereN))
		} else {
			right = s.title.Render(fmt.Sprintf("%d", len(v.guideHits)))
		}
	}
	rw := lipgloss.Width(right)
	pw := lipgloss.Width(v.guideQ.Prompt)
	v.guideQ.SetWidth(max(4, iw-pw-rw-2))
	left := v.guideQ.View()
	if maxLeft := max(1, iw-rw-1); lipgloss.Width(left) > maxLeft {
		left = xansi.Truncate(left, maxLeft, "")
	}
	gap := max(1, iw-lipgloss.Width(left)-rw)
	row0 := left + strings.Repeat(" ", gap) + right
	row1 := lipgloss.NewStyle().Foreground(s.rail).Render(strings.Repeat("─", iw))
	pinned = []string{row0, row1}

	if q == "" {
		if len(v.l.Cmds) == 0 {
			return pinned, []string{s.faint.Render("This lesson has no command list.")}, 0, 0
		}
		for i, c := range v.l.Cmds {
			if i > 0 {
				rows = append(rows, "")
			}
			head := s.title.Render(c.Name)
			usage := c.Usage != "" && c.Usage != c.Name
			if usage && lipgloss.Width(c.Name)+4+lipgloss.Width(c.Usage) <= iw {
				rows = append(rows, head+"  "+s.code.Render(" "+c.Usage+" "))
			} else {
				rows = append(rows, head)
				if usage {
					rows = append(rows, lines(indentRest("    "+s.codeLines(wrapAt(c.Usage, max(1, iw-6), "|")), 4))...)
				}
			}
			rows = append(rows, lines(indentRest("    "+s.faint.Render(wrap(c.Desc, max(1, iw-4))), 4))...)
			if c.Example != "" {
				rows = append(rows, "    "+s.faint.Render("$ ")+s.text.Render(c.Example))
			}
		}
		return pinned, rows, 0, 0
	}

	if len(v.guideHits) == 0 {
		chips := []string{"delete", "service", "theme", "git", "grep"}
		tryLine := s.faint.Render("Try: ")
		for i, ch := range chips {
			part := s.code.Render(" " + ch + " ")
			if i > 0 {
				part = " " + part
			}
			if lipgloss.Width(tryLine)+lipgloss.Width(part) > iw {
				break
			}
			tryLine += part
		}
		rows = append(rows,
			"",
			s.bold.Render(fmt.Sprintf("No commands match %q", xansi.Truncate(q, max(6, iw-22), "…"))),
			"",
			tryLine,
		)
		return pinned, rows, 0, 0
	}

	sel := min(max(v.guideHitSel, 0), len(v.guideHits)-1)
	nameW := 10
	if wide {
		nameW = 12
	}
	tagW := 0
	if hereN > 0 {
		if wide {
			tagW = len("this lesson")
		} else {
			tagW = 1
		}
	}
	descW := iw - 2 - nameW - 2
	if tagW > 0 {
		descW -= 2 + tagW
	}
	hereTag := ""
	if wide {
		hereTag = s.faint.Render("this lesson")
	} else {
		hereTag = lipgloss.NewStyle().Foreground(s.accent).Render("●")
	}

	for i, h := range v.guideHits {
		c := h.cmd
		tag := ""
		if h.inHere {
			tag = hereTag
		}
		if i != sel {
			row := "  " + s.bold.Render(fitGuideName(c.Name, nameW))
			if descW > 0 {
				desc := gist(c.Desc, descW)
				if tag != "" {
					row += "  " + exact(s.faint.Render(desc), descW) + "  " + tag
				} else {
					row += "  " + s.faint.Render(desc)
				}
			} else if tag != "" {
				g := max(1, iw-lipgloss.Width(row)-lipgloss.Width(tag))
				row += strings.Repeat(" ", g) + tag
			}
			rows = append(rows, row)
			continue
		}

		from = len(rows)
		maxName := iw - 2
		if tag != "" {
			maxName = max(1, iw-2-lipgloss.Width(tag)-2)
		}
		selName := c.Name
		if lipgloss.Width(selName) > maxName {
			selName = strings.TrimRight(xansi.Truncate(selName, max(0, maxName-1), ""), " ,;:-–—·(") + "…"
		}
		head := s.title.Render("›") + " " + s.title.Render(selName)
		if tag != "" {
			g := max(1, iw-lipgloss.Width(head)-lipgloss.Width(tag))
			head += strings.Repeat(" ", g) + tag
		}
		rows = append(rows, head)

		const ind = "     "
		dw := max(1, iw-len(ind))
		if c.Usage != "" && c.Usage != c.Name {
			for _, ul := range lines(s.codeLines(wrapAt(c.Usage, max(1, dw-2), "|"))) {
				rows = append(rows, ind+ul)
			}
		}
		if !wide {
			rows = append(rows, ind+s.text.Render(fitText(c.Desc, dw)))
		} else {
			dl := lines(wrap(c.Desc, dw))
			if len(dl) > 2 {
				rest := strings.Join(dl[1:], " ")
				dl = []string{dl[0], fitText(rest, dw)}
			}
			for _, l := range dl {
				rows = append(rows, ind+s.text.Render(l))
			}
		}
		if c.Example != "" {
			ex := c.Example
			if exMax := max(1, dw-2); lipgloss.Width(ex) > exMax {
				ex = strings.TrimRight(xansi.Truncate(ex, max(0, exMax-1), ""), " ,;:-–—·(") + "…"
			}
			rows = append(rows, ind+s.faint.Render("$ ")+s.text.Render(ex))
		}
		if !h.inHere && c.Lesson != nil {
			taught := c.Lesson.Title
			if c.Lesson.Track != nil {
				taught = c.Lesson.Track.Icon + " " + c.Lesson.Track.Title + " › " + taught
			}
			rows = append(rows, ind+s.faint.Render(fitText("in "+taught, dw)))
		}
		to = len(rows)
	}
	return pinned, rows, from, to
}

// guideBody is a Guide tab's optional pinned rows and scrollable body rows
// (with [from, to) marking the cursor item when a tab has a cursor).
func (v *lessonView) guideBody(a *App, iw int, tab string) (pinned, rows []string, from, to int) {
	s := a.sty
	switch tab {
	case "Briefing":
		return nil, v.briefLines(a, iw), 0, 0
	case "Commands":
		return v.guideCommands(a, iw)
	case "Steps":
		if v.daily < 0 {
			cur := " "
			ts := s.text
			if v.guideSel < 0 {
				cur, ts = s.title.Render("›"), s.bold
				from, to = len(rows), len(rows)+1
			}
			pre := cur + " " + s.info.Render("↺") + " " + s.faint.Render(" 0") + "  " + s.faint.Render(fmt.Sprintf("%-8s", "RESTART")) + "  "
			tw := max(1, iw-lipgloss.Width(pre))
			rows = append(rows, pre+ts.Render(fitText("Start from step 1 (fresh sandbox)", tw)))
		}
		for i, st := range v.l.Steps {
			mark := s.faint.Render("·")
			switch {
			case i == v.step:
				mark = s.title.Render("▸")
			case a.st.StepDone(v.l.ID, i):
				mark = s.ok.Render("✓")
			}
			cur := " "
			ts := s.text
			if i == v.guideSel {
				cur, ts = s.title.Render("›"), s.bold
			}
			pre := cur + " " + mark + " " + s.faint.Render(fmt.Sprintf("%2d", i+1)) + "  " + s.faint.Render(fmt.Sprintf("%-8s", kindBadge[st.Kind])) + "  "
			here := ""
			if i == v.step {
				here = s.faint.Render("  ← you are here")
			}
			tw := max(1, iw-lipgloss.Width(pre)-lipgloss.Width(here))
			if i == v.guideSel {
				from, to = len(rows), len(rows)+1
			}
			rows = append(rows, pre+exact(ts.Render(fitText(firstLine(st.Prompt), tw)), tw)+here)
		}
		note := "enter jumps to the highlighted step."
		if v.busy {
			note = "enter jumps to the highlighted step once the sandbox is ready."
		}
		rows = append(rows, "")
		return nil, append(rows, lines(s.faint.Render(wrap(note, iw)))...), from, to
	}
	for _, k := range guideKeys {
		if v.daily >= 0 && (strings.HasPrefix(k[0], "alt+n") || strings.HasPrefix(k[0], "alt+p") || strings.HasPrefix(k[0], "shift+enter")) {
			continue // a daily challenge is one step
		}
		desc := k[1]
		if k[0] == "esc" {
			desc = "close the guide; else " + strings.ToLower(v.backLabel(a))
		}
		rows = append(rows, s.key.Render(fmt.Sprintf("%-15s", k[0]))+s.text.Render(desc))
	}
	return nil, rows, 0, 0
}

// guideView is the Guide: a fixed-height card occupying the stage rectangle
// (rail row + capped card height), so switching tabs never resizes it.
func (v *lessonView) guideView(a *App, rows []string, x, y0, cw, gh int) {
	s := a.sty
	v.guideVis = 0
	iw := cw - 4
	if gh < 5 || iw < 1 {
		v.cardRect = [4]int{}
		a.fx.setKeep()
		return
	}
	tabs := v.guideTabs()
	tab := v.guideTab()
	col := 2 // box-relative column after "│ "
	var under [2]int
	var tr []string
	for i, t := range tabs {
		var seg string
		if i == v.guide-1 {
			seg = s.badge.Render(t)
			under = [2]int{col, col + lipgloss.Width(seg)}
		} else {
			seg = s.faint.Render(" " + t + " ")
		}
		tr = append(tr, seg)
		col += lipgloss.Width(seg) + 1
	}
	pinned, body, from, to := v.guideBody(a, iw, tab)
	bodyH := gh - 4
	listH := max(0, bodyH-len(pinned))
	v.guideMax, v.guideVis = max(0, len(body)-listH), listH
	if to > from {
		if from < v.guideOff {
			v.guideOff = from
		}
		if to > v.guideOff+listH {
			v.guideOff = to - listH
		}
	}
	v.guideOff = min(max(v.guideOff, 0), v.guideMax)
	boxRows := []boxRow{{text: strings.Join(tr, " ")}, {div: true, under: under}}
	for _, l := range pinned {
		boxRows = append(boxRows, boxRow{text: l})
	}
	vis := body[v.guideOff:min(len(body), v.guideOff+listH)]
	for _, l := range lines(padLines(strings.Join(vis, "\n"), listH)) {
		boxRows = append(boxRows, boxRow{text: l})
	}
	bottom := ""
	unit := " more lines"
	if tab == "Commands" && strings.TrimSpace(v.guideQ.Value()) != "" {
		unit = " more"
	}
	switch below := len(body) - v.guideOff - listH; {
	case below > 0 && v.guideOff > 0:
		bottom = s.faint.Render(fmt.Sprintf("↑ %d · ↓ %d%s", v.guideOff, below, unit))
	case below > 0:
		bottom = s.faint.Render(fmt.Sprintf("↓ %d%s", below, unit))
	case v.guideOff > 0:
		bottom = s.faint.Render(fmt.Sprintf("↑ %d%s", v.guideOff, unit))
	}
	back := "esc back to step " + strconv.Itoa(v.step+1)
	if v.daily >= 0 {
		back = "esc back to the challenge"
	}
	if tab == "Commands" {
		switch {
		case v.guideQ.Value() != "":
			back = "esc clears search"
		case v.guideFind:
			back = "esc closes search"
		}
	}
	box := s.box(cw, s.title.Render("Guide"), s.faint.Render(back), boxRows, bottom, s.accent)
	v.cardRect = [4]int{x, 1 + y0, cw, len(box)}
	a.fx.setKeep(v.cardRect)
	for i, l := range box {
		rows[1+y0+i] = strings.Repeat(" ", x) + l
	}
}

// ── the stage ───────────────────────────────────────────────────

// rail is the segmented step bar and right-aligned label (prefixed with the
// active combo tag), drawn directly above the card in exactly w cells.
func (v *lessonView) rail(a *App, w int) string {
	s := a.sty
	n := len(v.l.Steps)
	label := stepLabel(v.step, n)
	if v.daily >= 0 {
		label = "Daily challenge · 1 step"
	}
	right := s.faint.Render(label)
	if tag := a.comboTag(a.combo); tag != "" {
		cand := tag + s.faint.Render(" · ") + right
		minBar := 0
		if v.daily < 0 {
			minBar = n + 2
		}
		if lipgloss.Width(cand)+minBar <= w {
			right = cand
		}
	}
	lw := lipgloss.Width(right)
	bar := ""
	if v.daily < 0 {
		bar = s.segBar(w-lw-1, n, v.step, func(i int) bool { return a.st.StepDone(v.l.ID, i) })
	}
	gap := w - lipgloss.Width(bar) - lw
	return exact(bar+strings.Repeat(" ", max(1, gap))+right, w)
}

// stageView is the lesson screen, a.h rows, less its header and footer: either
// the Guide, or the progress rail, one step card and the shell's keys. It sets
// footY.
func (v *lessonView) stageView(a *App) []string {
	rows := make([]string, max(0, a.h))
	x, y0, cw, maxH := stage(a.w, a.h)
	v.railY, v.footY = 1+y0, 2+y0+maxH
	if a.h < 7 || cw < 8 {
		v.cardRect = [4]int{}
		a.fx.setKeep()
		return rows
	}
	if v.guide > 0 {
		v.guideView(a, rows, x, y0, cw, 1+maxH)
		return rows
	}
	rows[v.railY] = strings.Repeat(" ", x+1) + v.rail(a, cw-2)
	chip := ""
	if a.st.Settings.Mascot {
		chip = mascot.Face(v.mood, v.dhhFrame(a), a.sty.pal)
	}
	pad := strings.Repeat(" ", x)
	var keysRow [4]int
	if v.cur().Kind == "do" { // reserved in every state, so the card never jumps
		maxH--
		rows[v.footY-1] = pad + v.shellKeys(a, cw)
		keysRow = [4]int{x, v.footY - 1, cw, 1}
	}
	card := v.stepCard(a, cw, maxH, chip)
	if v.cur().Kind != "do" {
		v.footY = 2 + y0 + v.reach(a, cw, maxH, len(card), chip)
	}
	v.cardRect = [4]int{x, 2 + y0, cw, len(card)}
	a.fx.setKeep(v.cardRect, keysRow)
	for i, l := range card {
		rows[2+y0+i] = pad + l
	}
	return rows
}

// measure renders the stage, refreshing the scroll limits keys clamp to.
func (v *lessonView) measure(a *App) {
	v.stageView(a)
}

// celebrateRect is the card rectangle passed to the step-solved celebration
// (bottom-border comet sweep + outer-margin confetti). Re-measures first so
// the rectangle reflects the solved card's exact bottom border.
func (v *lessonView) celebrateRect(a *App) (x, y, w, h int) {
	if a.w >= minW && a.h >= minH {
		v.measure(a)
	}
	x, y, w, h = v.cardRect[0], v.cardRect[1], v.cardRect[2], v.cardRect[3]
	if w == 0 {
		sx, y0, cw, maxH := stage(a.w, a.h)
		return sx, 2 + y0, cw, maxH
	}
	return x, y, w, h
}

// toastPos places a tw×th toast on the lesson screen (x, y) and the column
// it is clipped at (it slides in from there). It prefers the right margin on
// wide screens, then under the card, under the footer, above the header, and
// only falls back inside the card when none of those fit, keeping off the
// question, input line and button row.
func (v *lessonView) toastPos(a *App, tw, th int) (x, y, clip int) {
	clip, x = a.w, a.w-tw-1
	foot := v.footY // the first row of key hints
	if v.guide == 0 && v.cur().Kind == "do" {
		foot--
	}
	// at is y moved into the first zone [lo, hi) of screen rows the toast
	// fits in, kept between the header and the footer.
	at := func(y int, zones ...[2]int) int {
		for _, z := range zones {
			if z[1]-z[0] >= th {
				y = min(max(y, z[0]), z[1]-th)
				break
			}
		}
		return min(max(y, 1), max(1, foot-th))
	}
	cx, cw := v.cardRect[0], v.cardRect[2] // the Guide sets cardRect to its own box too
	if v.guide > 0 {
		// the Guide spans rows railY .. railY+gh-1; its text starts 3 rows in
		if x >= cx+cw+1 {
			return x, v.railY, clip
		}
		gTop, gBot := v.railY, v.railY+v.cardRect[3]-1
		return x, at(max(gTop+3, min(gBot-th, (a.h-th)/2)), [2]int{gTop + 3, gBot}), clip
	}
	if v.cardRect[3] == 0 {
		return x, max(1, v.railY), clip
	}
	top, bottom := v.cardRect[1], v.cardRect[1]+v.cardRect[3]-1
	if x >= cx+cw+1 { // 1. wide screens: in the right margin, level with the rail
		return x, v.railY, clip
	}
	if foot-(bottom+1) >= th { // 2. under the card, above the key hints
		return x, foot - th, clip
	}
	if a.h-(v.footY+1) >= th { // 3. under the footer
		return x, v.footY + 1, clip
	}
	if v.railY-1 >= th { // 4. above the header
		return x, v.railY - 1 - th, clip
	}
	// 5. inside the card: between head and answer line, under it, below question
	// and above answer line, or anywhere above the button
	btn := top + v.cardBtn
	lo, hi := top+v.cardRows[0], btn
	qLo := top + v.cardTask
	switch v.cur().Kind {
	case "type":
		lo = top + v.cardRows[1]
		qLo = lo
	case "do":
		hi = top + v.cardRows[2] - 1
	}
	return x, at(min(a.h-1-th-2, top+4), [2]int{lo, hi}, [2]int{hi + 1, btn}, [2]int{qLo, hi}, [2]int{lo, btn}), clip
}
