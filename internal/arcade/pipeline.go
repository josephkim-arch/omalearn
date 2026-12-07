package arcade

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const pipeRounds = 5

type pipeTick struct {
	tok uint64
	t   time.Time
}

type pipeline struct {
	c      *core
	order  []int // puzzle indices for this session
	ri     int   // round
	p      *puzzle
	tiles  []int  // stage index at each slot
	locked []bool // slots fixed by hints
	cur    int
	grab   bool

	started   time.Duration // when this round began
	hints     int           // this round
	wrongs    int           // this round
	worth     int           // what this round is still worth, before a speed bonus
	hintEach  int           // a hint's price: hinting through from the deal costs it all
	solved    bool
	took      time.Duration
	gain      int
	mark      []int // after a wrong submit: +1 right slot, -1 wrong slot
	markUntil time.Duration

	score, done, totalHints, totalWrong int
	totalTime                           time.Duration
}

func newPipeline(c *core) *pipeline {
	g := &pipeline{c: c}
	g.order = c.rng.Perm(len(puzzles))[:pipeRounds]
	return g
}

func (g *pipeline) tickOf(msg tea.Msg) (uint64, time.Time, bool) {
	t, ok := msg.(pipeTick)
	return t.tok, t.t, ok
}
func (g *pipeline) newTick(tok uint64, t time.Time) tea.Msg { return pipeTick{tok, t} }

func (g *pipeline) rules() []string {
	return []string{
		"Each round gives a goal in plain English and the stages of a real pipeline, shuffled. Put them in order.",
		"↑↓ picks a tile and explains what it does. space lifts it so ↑↓ moves it; a number swaps it into that slot.",
		"The stage that reads the file goes first. enter checks your order; each miss costs more than the last. h locks one tile in place for a share of the round: hint them all and it's worth nothing.",
		fmt.Sprintf("%d rounds. A clean solve (no miss, no hint) earns a speed bonus: the faster, the bigger.", pipeRounds),
	}
}

func (g *pipeline) start() { g.load() }

func (g *pipeline) load() {
	g.p = &puzzles[g.order[g.ri]]
	n := len(g.p.stages)
	g.tiles = g.deal()
	g.locked = make([]bool, n)
	g.cur, g.grab, g.solved = 0, false, false
	g.hints, g.wrongs, g.mark = 0, 0, nil
	g.started = g.c.clock
	g.worth = 250 + 40*n
	h := g.hintsToSolve()
	g.hintEach = ((g.worth+h-1)/h + 9) / 10 * 10
}

// deal shuffles the tiles so that as few as possible sit where any accepted
// order has them (none, for most puzzles). Then the first check's marks tell
// a player who hasn't moved anything nothing at all.
func (g *pipeline) deal() []int {
	var best [][]int
	low := len(g.p.stages)
	for _, t := range perms(len(g.p.stages)) {
		in := 0
		for _, a := range g.answers() {
			in = max(in, g.matches(t, a))
		}
		switch {
		case in < low:
			best, low = [][]int{t}, in
		case in == low:
			best = append(best, t)
		}
	}
	return slices.Clone(best[g.c.rng.IntN(len(best))])
}

// perms lists every ordering of 0..n-1.
func perms(n int) [][]int {
	if n == 0 {
		return [][]int{{}}
	}
	var out [][]int
	for _, p := range perms(n - 1) {
		for i := 0; i <= len(p); i++ {
			out = append(out, slices.Insert(slices.Clone(p), i, n-1))
		}
	}
	return out
}

// hintsToSolve is how many hints would finish the round from here.
func (g *pipeline) hintsToSolve() int {
	tiles, locked := slices.Clone(g.tiles), slices.Clone(g.locked)
	n := 0
	for hintStep(g.answers(), tiles, locked) >= 0 {
		n++
	}
	return max(1, n)
}

func identity(n int) []int {
	o := make([]int, n)
	for i := range o {
		o[i] = i
	}
	return o
}

func (g *pipeline) answers() [][]int {
	return append([][]int{identity(len(g.p.stages))}, g.p.alts...)
}

func (g *pipeline) accepted(t []int) bool {
	for _, a := range g.answers() {
		if slices.Equal(a, t) {
			return true
		}
	}
	return false
}

func (g *pipeline) matches(t, a []int) int {
	n := 0
	for i := range t {
		if t[i] == a[i] {
			n++
		}
	}
	return n
}

// nearest is the accepted order closest to the current arrangement that
// agrees with every locked slot.
func (g *pipeline) nearest() []int { return nearestOf(g.answers(), g.tiles, g.locked) }

func nearestOf(answers [][]int, tiles []int, locked []bool) []int {
	best, bn := identity(len(tiles)), -1
	for _, a := range answers {
		ok, n := true, 0
		for i := range tiles {
			if locked[i] && tiles[i] != a[i] {
				ok = false
			}
			if tiles[i] == a[i] {
				n++
			}
		}
		if ok && n > bn {
			best, bn = a, n
		}
	}
	return best
}

// hintStep swaps the right tile into the first slot that differs from the
// nearest accepted order and locks it. It returns that slot, or -1 when the
// order is already accepted.
func hintStep(answers [][]int, tiles []int, locked []bool) int {
	a := nearestOf(answers, tiles, locked)
	for i := range tiles {
		if tiles[i] == a[i] {
			continue
		}
		j := slices.Index(tiles, a[i])
		locked[j] = false
		tiles[i], tiles[j] = tiles[j], tiles[i]
		locked[i] = true
		return i
	}
	return -1
}

func (g *pipeline) step(time.Duration) {}

func (g *pipeline) busy() bool { return g.c.clock < g.markUntil }

// idle: a solved round waits for enter with nothing moving.
func (g *pipeline) idle() bool { return g.solved }

func (g *pipeline) swap(i, j int) bool {
	if i == j || i < 0 || j < 0 || i >= len(g.tiles) || j >= len(g.tiles) || g.locked[i] || g.locked[j] {
		return false
	}
	g.tiles[i], g.tiles[j] = g.tiles[j], g.tiles[i]
	g.mark = nil
	return true
}

func (g *pipeline) move(d int) {
	n := len(g.tiles)
	if g.grab {
		if !g.swap(g.cur, g.cur+d) {
			g.c.flash("that slot is locked", g.c.s.subtle, 600*time.Millisecond)
			return
		}
	}
	g.cur = (g.cur + d + n) % n
}

func (g *pipeline) key(k tea.KeyPressMsg) {
	s := g.c.s
	key := k.String()
	if g.solved {
		if key == "enter" || key == "space" {
			g.ri++
			if g.ri >= len(g.order) {
				g.c.end()
				return
			}
			g.load()
		}
		return
	}
	switch key {
	case "up", "k":
		g.move(-1)
	case "down", "j":
		g.move(1)
	case "shift+up", "K":
		g.grab = true
		g.move(-1)
		g.grab = false
	case "shift+down", "J":
		g.grab = true
		g.move(1)
		g.grab = false
	case "space":
		if g.locked[g.cur] {
			g.c.flash("hinted tiles stay put", s.subtle, 600*time.Millisecond)
		} else {
			g.grab = !g.grab
			g.c.play("toggle")
		}
	case "h", "?":
		g.hint()
	case "enter":
		if g.grab {
			g.grab = false
			g.c.play("toggle")
			return
		}
		g.submit()
	default:
		if d, err := strconv.Atoi(key); err == nil && d >= 1 && d <= len(g.tiles) {
			if g.swap(g.cur, d-1) {
				g.cur = d - 1
			} else if g.cur != d-1 {
				g.c.flash("that slot is locked", s.subtle, 600*time.Millisecond)
			}
		}
	}
}

func (g *pipeline) hint() {
	i := hintStep(g.answers(), g.tiles, g.locked)
	if i < 0 {
		g.c.flash("already in order: press enter", g.c.s.green, 1500*time.Millisecond)
		return
	}
	g.cur, g.grab, g.mark = i, false, nil
	g.hints++
	g.c.play("hint")
	g.c.flash(fmt.Sprintf("hint: slot %d locked", i+1)+g.charge(g.hintEach), g.c.s.yellow, 1500*time.Millisecond)
}

// A round is worth 250 plus 40 a tile. A clean solve (no miss, no hint)
// adds a speed bonus: 750 within 8 s, 10 less a second after that. Each hint
// costs an equal share of the round, sized so that hinting through from the
// deal leaves nothing; the k-th miss of a round costs 200*k. So neither
// hinting through nor guessing pays.
func (g *pipeline) roundPoints() int {
	if g.clean() {
		return g.worth + speedBonus(g.took)
	}
	return g.worth
}

// charge takes up to cost from what the round is worth and says what it
// took, and what that leaves.
func (g *pipeline) charge(cost int) string {
	took := min(cost, g.worth)
	g.worth -= took
	switch {
	case g.hints+g.wrongs == 1:
		return fmt.Sprintf("  -%d, no speed bonus", took)
	case took == 0:
		return ", round now worth 0"
	}
	return fmt.Sprintf("  -%d, round now worth %d", took, g.worth)
}

const missCost = 200

func speedBonus(took time.Duration) int {
	return max(0, 750-10*max(0, int(took/time.Second)-8))
}

func (g *pipeline) clean() bool { return g.hints == 0 && g.wrongs == 0 }

func (g *pipeline) submit() {
	s := g.c.s
	if g.accepted(g.tiles) {
		g.solved = true
		g.took = g.c.clock - g.started
		g.gain = g.roundPoints()
		g.score += g.gain
		g.done++
		g.totalHints += g.hints
		g.totalWrong += g.wrongs
		g.totalTime += g.took
		g.c.flash(fmt.Sprintf("+%d", g.gain), s.green, 1200*time.Millisecond)
		return
	}
	g.wrongs++
	a := g.nearest()
	g.mark = make([]int, len(g.tiles))
	right := 0
	for i := range g.tiles {
		if g.tiles[i] == a[i] {
			g.mark[i] = 1
			right++
		} else {
			g.mark[i] = -1
		}
	}
	g.markUntil = g.c.clock + 1500*time.Millisecond
	msg := fmt.Sprintf("not yet: %d of %d in place", right, len(g.tiles))
	if g.tiles[0] != 0 {
		msg = "read the file first"
	}
	g.c.flash(msg+g.charge(missCost*g.wrongs), s.red, 1800*time.Millisecond)
}

func (g *pipeline) finish() Result {
	sum := fmt.Sprintf("%d of %d solved · %d hint", g.done, pipeRounds, g.totalHints)
	if g.totalHints != 1 {
		sum += "s"
	}
	if g.done > 0 {
		sum += fmt.Sprintf(" · %ds per pipeline", int(g.totalTime/time.Second)/g.done)
	}
	return Result{Score: g.score, Summary: sum}
}

func (g *pipeline) takeaway() string {
	return "To rank anything, sort | uniq -c | sort -rn: uniq only merges adjacent lines, so sort first."
}

func (g *pipeline) verdict() (string, bool) {
	if g.done == pipeRounds {
		return "ALL PIPES CONNECTED", false
	}
	return "PIPES CLOSED", false
}

func (g *pipeline) status() string {
	s := g.c.s
	el := g.c.clock - g.started
	if g.solved {
		el = g.took
	}
	r := s.c(s.subtle).Render(fmt.Sprintf("round %d/%d  ", min(g.ri+1, pipeRounds), pipeRounds)) +
		s.c(s.fg).Render(fmt.Sprintf("%d:%02d", int(el/time.Minute), int(el/time.Second)%60))
	return r + s.c(s.subtle).Render("   score ") + s.b(s.fg).Render(itoa(g.score))
}

func (g *pipeline) footer(w int) string {
	s := g.c.s
	if g.solved {
		next := "next round"
		if g.ri+1 >= len(g.order) {
			next = "finish"
		}
		return s.keysFit(w, "enter", next, "esc", "pause")
	}
	if g.grab {
		return s.keysFit(w, "↑↓", "move tile", "space/enter", "drop", "h", "hint", "esc", "pause")
	}
	slots := fmt.Sprintf("1-%d", max(1, len(g.tiles)))
	return s.keysFit(w, "↑↓", "select", "space", "lift", "enter", "check", "h", "hint", slots, "swap to slot", "esc", "pause")
}

func (g *pipeline) body(w, h int) []string {
	if g.p == nil {
		return nil
	}
	s := g.c.s
	iw := min(w-4, 96)
	pad := strings.Repeat(" ", max(0, (w-iw)/2))
	n := len(g.tiles)

	// bottom: message, what the selected tile does, the pipeline so far
	var bottom []string
	addB := func(l ...string) {
		for _, x := range l {
			bottom = append(bottom, pad+x)
		}
	}
	outLines := strings.Split(strings.TrimRight(g.p.out, "\n"), "\n")
	if g.solved {
		how := "solved"
		if g.clean() {
			how = "clean solve"
		}
		addB(s.b(s.green).Render(fmt.Sprintf("✓ %s in %ds  +%d", how, int(g.took/time.Second), g.gain)) +
			s.c(s.subtle).Render("   it prints:"))
		for _, l := range outLines[:min(len(outLines), 4)] {
			addB(s.c(s.muted).Render("  │ ") + s.c(s.fg).Render(trunc(l, iw-4)))
		}
	} else {
		if g.c.bannerOn() {
			addB(s.b(g.c.bannerCol).Render(trunc(g.c.banner, iw)))
		} else {
			addB("")
		}
		st := g.p.stages[g.tiles[g.cur]]
		for i, l := range wrapLines(st.does, iw-4) {
			lead := "  "
			if i == 0 {
				lead = s.b(s.accent).Render("▸ ")
			}
			addB(lead + s.c(s.fg).Render(l))
		}
		parts := make([]string, n)
		for i, si := range g.tiles {
			parts[i] = g.p.stages[si].cmd
		}
		addB(s.c(s.subtle).Render("$ ") + s.c(s.dim).Render(trunc(strings.Join(parts, " | "), iw-2)))
	}

	goal := wrapLines(g.p.goal, iw-7)
	// optional extras, added in priority order while they fit
	gapGoal, ns, nw, roomy := 0, 1, 0, false
	need := func() int {
		r := 0
		if roomy {
			r = n - 1
		}
		return len(goal) + gapGoal + ns + nw + 1 + n + r + len(bottom) + 1
	}
	for _, more := range []func(){
		func() { gapGoal = 1 },
		func() { nw = 1 },
		func() { ns = 2 },
		func() { nw = min(3, len(outLines)) },
		func() { ns = 3 },
		func() { roomy = true },
	} {
		save := [4]int{gapGoal, ns, nw, 0}
		saveR := roomy
		more()
		if need() > h {
			gapGoal, ns, nw, roomy = save[0], save[1], save[2], saveR
		}
	}

	var top []string
	add := func(l ...string) {
		for _, x := range l {
			top = append(top, pad+x)
		}
	}
	for i, l := range goal {
		lead := "      "
		if i == 0 {
			lead = s.on(s.accent).Render(" GOAL ")
		}
		add(lead + " " + s.b(s.fg).Render(l))
	}
	if gapGoal > 0 {
		add("")
	}
	// a sample of the input, and what the finished pipeline prints
	sample := strings.Split(strings.TrimRight(fixtures[g.p.file], "\n"), "\n")
	lw := max(len(g.p.file), 4)
	label := func(i int, name string, col color.Color) string {
		if i > 0 {
			name = ""
		}
		return s.b(col).Render(fmt.Sprintf("%*s", lw, name)) + s.c(s.muted).Render(" │ ")
	}
	for i := 0; i < ns && i < len(sample); i++ {
		add(label(i, g.p.file, s.cyan) + s.c(s.dim).Render(trunc(sample[i], iw-lw-3)))
	}
	for i := 0; i < nw; i++ {
		more := ""
		if i == nw-1 && nw < len(outLines) {
			more = fmt.Sprintf("  (+%d more)", len(outLines)-nw)
		}
		l := trunc(outLines[i], iw-lw-3-len(more))
		add(label(i, "want", s.green) + s.c(s.fg).Render(l) + s.c(s.subtle).Render(more))
	}
	add("")

	// tiles
	tw := 0
	for _, st := range g.p.stages {
		tw = max(tw, lipgloss.Width(st.cmd))
	}
	tw = min(tw+4, iw-10)
	marked := g.mark != nil && g.c.clock < g.markUntil
	for i, si := range g.tiles {
		st := g.p.stages[si]
		bg, fg := s.panel, s.fg
		icon := "  "
		switch {
		case g.solved:
			bg, fg = s.green, s.bg
		case marked && g.mark[i] > 0:
			bg, fg = s.green, s.bg
			icon = s.b(s.green).Render("✓ ")
		case marked:
			bg, fg = s.red, s.bg
			icon = s.b(s.red).Render("✗ ")
		case i == g.cur && g.grab:
			bg, fg = s.yellow, s.bg
			icon = s.b(s.yellow).Render("⇅ ")
		case i == g.cur:
			bg, fg = s.accent, s.bg
		}
		if g.locked[i] && !g.solved && !marked {
			icon = s.b(s.green).Render("\uf023 ")
		}
		num := s.c(s.subtle).Render(fmt.Sprintf(" %d ", i+1))
		if i == g.cur && !g.solved {
			num = s.b(s.accent).Render(" ▸ ")
		}
		tile := lipgloss.NewStyle().Foreground(fg).Background(bg).Render(" " + padTo(trunc(st.cmd, tw-2), tw-2) + " ")
		add(num + icon + tile)
		if roomy && i < n-1 {
			add(s.c(s.muted).Render("     " + strings.Repeat(" ", tw/2) + "│"))
		}
	}
	return settleNear(top, bottom, h, 1)
}

func trunc(s string, w int) string {
	if w <= 1 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}
