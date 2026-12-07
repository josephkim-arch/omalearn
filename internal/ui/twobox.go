package ui

// The two-box step card shared by lessons and review: a heavy question box
// that never changes while a step is open, and under it a light answer box
// that holds everything the learner does and everything that comes back.

import (
	"fmt"
	"image/color"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
)

// airy: from 24 rows up there is a blank row between the two boxes and
// between the task and its note, and the answer box gets blank rows where
// there is room (see fitCard). It depends only on the terminal height, so the
// answer box never moves between states.
func airy(h int) bool { return h >= 24 }

// markRow marks a row from a section as the live input line: an accent bar
// in the box's left padding cell.
func markRow(l string) string { return "\x01" + l }

// midAlt is one rendering of the choices (or the type line); keep is the
// rows [from, to) that must stay in view.
type midAlt struct {
	rows []string
	keep [2]int
}

type cardIn struct {
	title      string // question box
	body       []string
	task, note []string
	aTitle     string                // answer box
	aMid       bool                  // centre aTitle in the top border
	aLabel     func(room int) string // the top border's right label, at most room cells
	col        color.Color
	mids       []midAlt // richest first; shorter ones only once done
	flex       func(h int) []string
	flexMin    int
	flexNeed   int // rows of flex that come before blank rows
	flexWant   int
	flexMore   func() string // the divider's label once flex is drawn
	fb         []string      // feedback; rows after pinned scroll
	pinned     int
	hint, ans  []string
	hw         int  // strip rows this step has already used
	sepHW      int  // and the blank rows that set them apart
	help       int  // strip and blank rows a one-line try and the hint take
	hold       bool // a command runs: the reserved rows go on top, where the feedback was
	done       bool
	cutTask    bool // graded: the task and note may shrink for the explanation
	chip, say  string
	chipInFB   bool // chip is already rendered inside fb
	cue        func(room int) string
	more       func(room int) string
	button     string
}

type cardFit struct {
	rows                         []string
	bodyOff, bodyMax, bodyVis    int
	stripOff, stripMax, stripVis int
	strip                        int // content rows shown in the strip
	sep                          int // blank rows between its blocks and the button
	btn                          int // the button's row
	qH, qEnd                     int // question box height; first answer-box row
	taskEnd                      int // row just after the task
	at                           [3]int
}

func (s styles) fitCard(c cardIn, w, maxH int, air bool, bodyOff, stripOff int) cardFit {
	var f cardFit
	iw := w - 4
	if iw < 1 || maxH < 7 {
		return f
	}
	gap := 0
	if air {
		gap = 1
	}
	task, note, fb, hint, ans := c.task, c.note, c.fb, c.hint, c.ans
	var mid midAlt
	alt := 0
	if len(c.mids) > 0 {
		mid = c.mids[0]
	}
	hasDiv := len(mid.rows) > 0 || c.flex != nil
	div := 0
	if hasDiv {
		div = 1
	}
	bodyH, midH, flexH := len(c.body), len(mid.rows), 0
	if c.flex != nil {
		flexH = c.flexMin
	}
	btnW := lipgloss.Width(c.button)
	hidden, tuck, pad := 0, 0, 0 // scrolled-away strip rows; button shares the last strip row
	blank := 0                   // blank rows handed out in 4.
	strip := func() []string { return append(append(append([]string(nil), fb...), hint...), ans...) }
	needChip := func() bool { return c.chip != "" && (!c.chipInFB || len(fb) == 0) }
	qRows := func() int {
		n := bodyH + len(task) + len(note)
		if air && len(task) > 0 && len(note) > 0 {
			n++
		}
		return n
	}
	over := func() int {
		return 2 + qRows() + gap + 2 + midH + flexH + div + len(strip()) - hidden + pad + blank + 1 - tuck - maxH
	}
	canTuck := func() bool {
		st := strip()
		if len(st) == 0 {
			return false
		}
		rw := btnW
		if needChip() {
			rw += lipgloss.Width(c.chip) + 2
		}
		return lipgloss.Width(st[len(st)-1])+2+rw <= iw
	}
	// A note too long to leave room for one strip row is cut: decided from the
	// step and the screen alone, so it can't come and go.
	if o := 2 + qRows() + gap + 2 + midH + flexH + 2 - maxH; o > 0 {
		note = s.cutLines(note, len(note)-o, iw)
	}
	// 1. From the bottom up: nothing above the strip moves.
	if over() > 0 && div > 0 && (len(strip()) > 0 || c.flex == nil) {
		div = 0
	}
	if over() > 0 && canTuck() {
		tuck = 1
	}
	col := c.col
	if !c.done { // one voice: the newest help replaces older words
		dropped := false
		if over() > 0 && len(ans) > 0 && len(hint) > 0 {
			hint, tuck, dropped = nil, 0, true
		}
		if over() > 0 && len(ans)+len(hint) > 0 && len(fb) > 0 {
			fb, tuck, dropped = nil, 0, true
			col = s.subtle // feedback words are gone; don't leave a status-coloured border alone
		}
		if dropped && div == 0 && hasDiv && over() < 0 {
			div = 1
		}
		if over() > 0 && tuck == 0 && canTuck() {
			tuck = 1
		}
	}
	if p := max(0, c.hw-len(strip())); p > 0 && over() < 0 {
		pad = min(p, -over())
	}
	// 2. Once answered, the answer area and the task make room for the
	// explanation.
	for c.done && over() > 0 && alt+1 < len(c.mids) {
		alt++
		mid, midH = c.mids[alt], len(c.mids[alt].rows)
	}
	if c.cutTask && over() > 0 && len(task) > 2 {
		task = s.cutLines(task, 2, iw)
	}
	if c.cutTask && over() > 0 {
		note = nil
	}
	// 3. Last resorts. Before the answer the whole strip scrolls; after it,
	// the result stays pinned.
	pinned := 0
	if c.done {
		pinned = min(c.pinned, len(fb))
	}
	rest := len(strip()) - pinned
	scroll := func(floor int) {
		if over() > 0 && tuck > 0 && rest > floor {
			tuck = 0
		}
		if o := over(); o > 0 && rest-hidden > floor {
			hidden = min(rest-floor, hidden+o)
		}
	}
	shrink := func(cur *int, floor int) {
		if o := over(); o > 0 && *cur > floor {
			*cur = max(floor, *cur-o)
		}
	}
	scroll(2)
	shrink(&bodyH, 3)
	shrink(&midH, min(len(mid.rows), mid.keep[1]-mid.keep[0]))
	if !c.cutTask { // unsolved: help scrolls before the question changes
		scroll(1)
	}
	if o := over(); o > 0 && len(task) > 1 {
		task = s.cutLines(task, max(1, len(task)-o), iw)
	}
	scroll(1)
	shrink(&midH, 1)
	shrink(&bodyH, 1)
	shrink(&flexH, 1)
	scroll(0)
	// 4. What is left over: the newest output, then a blank row between the
	// feedback, the hint, the answer and the button, then the rest of the
	// shell, then padding. Blank rows only ever use spare rows, so they are
	// the first to go.
	grow := func(want int) {
		if c.flex != nil {
			flexH = max(flexH, min(want, flexH-over()))
		}
	}
	spare := func(want int) int {
		if !air || tuck+hidden > 0 || hasDiv && div == 0 {
			return 0
		}
		return max(0, min(want, -over()))
	}
	need := min(c.flexNeed, c.flexWant)
	if !air && !c.done && c.flex != nil && div > 0 && len(strip())+pad > 0 && flexH-over() < need {
		div = 0 // on a short screen the newest output beats the divider
	}
	grow(need)
	var cuts []int // strip rows that start a new block
	if len(fb) > 0 && len(hint)+len(ans) > 0 {
		cuts = append(cuts, len(fb))
	}
	if len(hint) > 0 && len(ans) > 0 {
		cuts = append(cuts, len(fb)+len(hint))
	}
	blank = spare(max(1+len(cuts), c.sepHW))
	f.sep = blank
	cuts = cuts[:min(len(cuts), max(0, blank-1))] // the button's row comes first
	grow(c.flexWant)
	// Padding above the strip must not go when the hint opens, or the rows on
	// screen would move up: it needs a row beyond what the help can still take.
	padFlex, padTop := 0, 0
	later := max(0, c.help-len(strip())-pad-f.sep)
	if c.aMid && -over() > later {
		padFlex = spare(1)
		blank += padFlex
	}
	if len(strip())+pad > 0 && -over() > later {
		padTop = spare(1)
		blank += padTop
	}
	padBot := spare(1)
	blank += padBot

	f.strip = len(strip())
	// question box
	f.bodyMax, f.bodyVis = max(0, len(c.body)-bodyH), bodyH
	f.bodyOff = min(max(bodyOff, 0), f.bodyMax)
	var q []boxRow
	for _, l := range c.body[f.bodyOff : f.bodyOff+bodyH] {
		q = append(q, boxRow{text: l})
	}
	for _, l := range task {
		q = append(q, boxRow{text: l})
	}
	f.taskEnd = 1 + len(q)
	if air && len(task) > 0 && len(note) > 0 {
		q = append(q, boxRow{})
	}
	for _, l := range note {
		q = append(q, boxRow{text: l})
	}
	f.rows = s.boxIn(heavyBox, w, c.title, "", q, s.moreLabel(f.bodyOff, f.bodyMax-f.bodyOff, " more lines"), s.fg)
	f.qH = len(f.rows)
	if gap > 0 {
		f.rows = append(f.rows, strings.Repeat(" ", w))
	}
	f.qEnd = len(f.rows)

	// answer box
	var rows []boxRow
	add := func(ls ...string) {
		for _, l := range ls {
			if strings.HasPrefix(l, "\x01") {
				rows = append(rows, boxRow{text: l[1:], mark: lipgloss.NewStyle().Foreground(s.accent).Render("▌")})
				continue
			}
			rows = append(rows, boxRow{text: l})
		}
	}
	f.at[0] = f.qEnd + 1
	mStart := 0
	if midH < len(mid.rows) {
		if mid.keep[1] > midH {
			mStart = mid.keep[1] - midH
		}
		mStart = min(max(min(mStart, mid.keep[0]), 0), len(mid.rows)-midH)
	}
	add(mid.rows[mStart : mStart+midH]...)
	f.at[1] = f.qEnd + 1 + len(rows)
	if c.flex != nil && flexH > 0 {
		add(lines(padLines(strings.Join(c.flex(flexH), "\n"), flexH))...)
	}
	f.at[2] = f.qEnd + 1 + len(rows)
	add(make([]string, padFlex)...)
	label := ""
	if c.flexMore != nil {
		label = c.flexMore()
	}
	if midH < len(mid.rows) {
		switch {
		case mStart > 0 && mStart+midH < len(mid.rows):
			label = s.faint.Render("↑↓ more choices")
		case mStart > 0:
			label = s.faint.Render("↑ more choices")
		default:
			label = s.faint.Render("↓ more choices")
		}
	}
	bottom := ""
	if div > 0 {
		rows = append(rows, boxRow{div: true, text: label})
	} else {
		bottom = label
	}
	st := strip()
	if rest > 0 {
		f.stripVis = rest - hidden
		f.stripMax = hidden
		f.stripOff = min(max(stripOff, 0), f.stripMax)
		from := pinned + f.stripOff
		st = append(append([]string(nil), st[:pinned]...), st[from:from+f.stripVis]...)
		if f.stripMax > 0 {
			var more string
			switch below := f.stripMax - f.stripOff; {
			case below > 0:
				more = s.faint.Render(fmt.Sprintf("↓ %d more · pgdn", below))
			default:
				more = s.faint.Render(fmt.Sprintf("↑ %d more · pgup", f.stripOff))
			}
			if bottom == "" {
				bottom = more
			} else if both := bottom + s.faint.Render(" · ") + more; lipgloss.Width(both) <= w-6 {
				bottom = both
			}
		}
	}
	for i := len(cuts) - 1; i >= 0; i-- {
		st = slices.Insert(st, cuts[i], "")
	}
	below, above := pad+f.sep-len(cuts), padTop
	if c.hold {
		low := min(below, f.sep, 1) // the button keeps its blank row
		below, above = low, above+below-low
	}
	st = append(make([]string, above), st...)
	st = append(st, make([]string, below)...)
	left := ""
	if tuck > 0 {
		left = st[len(st)-1]
		st = st[:len(st)-1]
	}
	add(st...)
	right := c.button
	if tuck > 0 {
		if needChip() {
			right = c.chip + "  " + right
		}
	} else {
		room := iw - btnW - 1
		chip := ""
		if needChip() {
			chip = c.chip + " "
			room -= lipgloss.Width(chip)
		}
		if c.cue != nil {
			left = c.cue(room)
		}
		if left == "" && c.more != nil {
			left = c.more(room)
		}
		if left == "" && chip != "" && c.say != "" && room >= 16 {
			if t := fitSay(mascot.Clean(c.say), room-2); t != "" {
				left = lipgloss.NewStyle().Foreground(mascot.TailColor(s.pal)).Bold(true).Render("◂") + " " + s.faint.Render(t)
			}
		}
		if lipgloss.Width(left) > room {
			left = xansi.Truncate(left, max(0, room), "…")
		}
		left = chip + left
	}
	rw := lipgloss.Width(right)
	f.btn = f.qEnd + 1 + len(rows)
	rows = append(rows, boxRow{text: left + strings.Repeat(" ", max(1, iw-lipgloss.Width(left)-rw)) + right})
	rows = append(rows, make([]boxRow, padBot)...)
	al := ""
	if c.aLabel != nil {
		room := w - 8 - lipgloss.Width(c.aTitle)
		if c.aMid {
			room = midRoom(w, c.aTitle)
		}
		al = c.aLabel(room)
	}
	ab := s.box(w, c.aTitle, al, rows, bottom, col)
	if c.aMid {
		ab[0] = edgeMid(lipgloss.NewStyle().Foreground(col), w, c.aTitle, al)
	}
	f.rows = append(f.rows, ab...)
	return f
}

// moreLabel is the "↑ n · ↓ m more lines" label of a scrolled section ("" when
// it all shows).
func (s styles) moreLabel(up, down int, unit string) string {
	switch {
	case up > 0 && down > 0:
		return s.faint.Render(fmt.Sprintf("↑ %d · ↓ %d%s", up, down, unit))
	case down > 0:
		return s.faint.Render(fmt.Sprintf("↓ %d%s", down, unit))
	case up > 0:
		return s.faint.Render(fmt.Sprintf("↑ %d%s", up, unit))
	}
	return ""
}
