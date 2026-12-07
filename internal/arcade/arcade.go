// Package arcade holds original terminal mini-games that teach the command line.
//
// Every game is a self-contained sub-model: the host calls Init once, forwards
// every message to Update (each game ignores messages that are not its own,
// including other instances' ticks), runs the returned command, and renders
// View(w, h) until Done. Games need no WindowSizeMsg: the size is whatever
// View gets. Each game opens on a rules screen (Start begins a 3-2-1 countdown,
// Back or esc leaves), supports a pause overlay during play (esc pauses with
// Resume, Restart and Quit), and ends on a results screen (Play again or Back
// to arcade). Quitting mid-round sets Result.Quit with the score earned so far.
// A game ticks only during the countdown, unpaused play and the results count-up.
package arcade

import (
	"image/color"
	"math/rand/v2"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// Info describes a game for menus.
type Info struct{ ID, Title, Blurb, Icon string }

var games = []Info{
	{"sprint", "Command Sprint", "Type real commands against a 60 second clock.", ""},
	{"blitz", "Man Page Blitz", "Read the description, name the command. Fast.", ""},
	{"pipeline", "Pipeline Puzzle", "Put the stages of a real pipeline in order.", ""},
	{"rogue", "Runaway Processes", "Signal the CPU hogs before the machine melts.", ""},
}

// Games lists the arcade in menu order.
func Games() []Info { return slices.Clone(games) }

// Result is a game's outcome. Quit is true when the player left with esc
// before the game finished on its own; Score is still what they had earned.
type Result struct {
	Game    string
	Score   int
	Summary string
	Quit    bool
}

// Game is one mini-game session.
type Game interface {
	Init() tea.Cmd
	Update(msg tea.Msg) tea.Cmd
	View(w, h int) string
	Done() bool
	Result() Result
	SetPalette(p theme.Palette)
}

// New starts a game by ID. cmds is the curriculum's cheat-sheet entries (may be
// nil: every game has a built-in fallback), best is the player's previous best
// score, seed makes the session reproducible. Unknown IDs return nil.
func New(id string, p theme.Palette, cmds []*lesson.Cmd, best int, seed int64) Game {
	var info Info
	for _, g := range games {
		if g.ID == id {
			info = g
		}
	}
	if info.ID == "" {
		return nil
	}
	c := newCore(info, p, best, seed)
	switch id {
	case "sprint":
		c.makeGame = func(c *core) hooks { return newSprint(c, cmds) }
	case "blitz":
		c.makeGame = func(c *core) hooks { return newBlitz(c, cmds) }
	case "pipeline":
		c.makeGame = func(c *core) hooks { return newPipeline(c) }
	case "rogue":
		c.makeGame = func(c *core) hooks { return newRogue(c) }
	}
	c.g = c.makeGame(c)
	return c
}

// hooks is what each game plugs into the shared core.
type hooks interface {
	tickOf(msg tea.Msg) (tok uint64, t time.Time, ok bool)
	newTick(tok uint64, t time.Time) tea.Msg
	rules() []string                   // ready-screen instructions
	start()                            // play begins
	step(dt time.Duration)             // advance the simulation during play
	key(k tea.KeyPressMsg)             // a key during play (esc is handled by core)
	busy() bool                        // play needs 30 fps (false: slow 10 fps tick)
	status() string                    // header right side during play
	body(w, h int) []string            // play area
	footer(w int) string               // key hints during play
	finish() Result                    // result so far (Game is filled by core)
	takeaway() string                  // one-line lesson for the results screen
	verdict() (title string, bad bool) // results headline, e.g. "TIME!" or "THERMAL SHUTDOWN"
}

type phase int

const (
	phReady phase = iota
	phCount
	phPlay
	phResults
	phDone
)

const (
	fast      = 33 * time.Millisecond
	slow      = 100 * time.Millisecond
	maxDT     = 250 * time.Millisecond
	countStep = 600 * time.Millisecond
	countDur  = 3*countStep + 450*time.Millisecond
	celebrate = 3 * time.Second
	countUp   = 900 * time.Millisecond
	enterLock = 600 * time.Millisecond
)

var tokSeq atomic.Uint64

type core struct {
	info     Info
	s        sty
	best     int
	rng      *rand.Rand
	makeGame func(*core) hooks
	g        hooks

	tok     uint64
	ph      phase
	paused  bool
	clock   time.Duration // game time, advanced only by this game's ticks
	phaseAt time.Duration
	last    time.Time
	ticking bool

	readySel   int
	pauseSel   int
	resultsSel int

	res     Result
	newBest bool
	shown   int // results count-up

	banner      string
	bannerCol   color.Color
	bannerUntil time.Duration

	onSound   func(string)
	onFinish  func(Result)
	lastCount int
}

// SetSound attaches an optional audio cue callback to a running Game.
// Cues: "count", "start", "hit", "miss", "over", "complete", "newbest",
// "hint", "toggle", "tick", "back".
func SetSound(g Game, fn func(string)) {
	if c, ok := g.(*core); ok {
		c.onSound = fn
	}
}

// SetOnFinish attaches an optional callback invoked with the completed round's
// Result when the player chooses "Play again" on the results screen (before
// the game resets in place without setting Done). Leaving to the arcade menu
// still finishes via Done() and Result().
func SetOnFinish(g Game, fn func(Result)) {
	if c, ok := g.(*core); ok {
		c.onFinish = fn
	}
}

func (c *core) play(cue string) {
	if c.onSound != nil {
		c.onSound(cue)
	}
}

func newCore(info Info, p theme.Palette, best int, seed int64) *core {
	return &core{
		info: info, s: newSty(p), best: best,
		rng: rand.New(rand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15)),
		tok: tokSeq.Add(1),
	}
}

func (c *core) Init() tea.Cmd { return nil }

func (c *core) Done() bool { return c.ph == phDone }

func (c *core) SetPalette(p theme.Palette) { c.s = newSty(p) }

func (c *core) Result() Result {
	if c.ph < phResults {
		r := c.g.finish()
		r.Game = c.info.ID
		return r
	}
	return c.res
}

func (c *core) since() time.Duration { return c.clock - c.phaseAt }

func (c *core) setPhase(p phase) { c.ph, c.phaseAt = p, c.clock }

// flash shows a transient one-line message.
func (c *core) flash(text string, col color.Color, d time.Duration) {
	c.banner, c.bannerCol, c.bannerUntil = text, col, c.clock+d
	switch col {
	case c.s.red, c.s.orange:
		c.play("miss")
	case c.s.green, c.s.accent, c.s.cyan:
		c.play("hit")
	}
}

func (c *core) bannerOn() bool { return c.banner != "" && c.clock < c.bannerUntil }

// end moves to the results screen.
func (c *core) end() {
	if c.ph >= phResults {
		return
	}
	c.paused = false
	c.resultsSel = 0
	c.res = c.g.finish()
	c.res.Game = c.info.ID
	c.newBest = c.res.Score > c.best && c.res.Score > 0
	c.setPhase(phResults)
	_, bad := c.g.verdict()
	switch {
	case c.newBest:
		c.play("newbest")
	case bad:
		c.play("over")
	default:
		c.play("complete")
	}
}

func (c *core) quit() {
	c.paused = false
	if c.ph < phResults {
		c.res = c.g.finish()
		c.res.Game = c.info.ID
		c.res.Quit = true
	}
	c.ph = phDone
}

// restart resets the session for a fresh round, entering the 3-2-1 countdown.
func (c *core) restart() {
	c.tok = tokSeq.Add(1)
	c.ticking = false
	c.paused = false
	c.readySel = 0
	c.pauseSel = 0
	c.resultsSel = 0
	c.clock = 0
	c.phaseAt = 0
	c.last = time.Time{}
	c.res = Result{}
	c.newBest = false
	c.shown = 0
	c.banner = ""
	c.bannerUntil = 0
	c.g = c.makeGame(c)
	c.setPhase(phCount)
	c.lastCount = 1
	c.play("count")
}

// idler is implemented by games whose play can pause the tick entirely
// while nothing moves on screen (no clock shown, no animation).
type idler interface{ idle() bool }

func (c *core) wantTick() bool {
	if c.paused {
		return false
	}
	switch c.ph {
	case phCount:
		return true
	case phPlay:
		if i, ok := c.g.(idler); ok && i.idle() && !c.bannerOn() {
			return false
		}
		return true
	case phResults: // score count-up; a new best also sparkles for a while
		return c.since() < countUp || (c.newBest && c.since() < celebrate)
	}
	return false
}

func (c *core) interval() time.Duration {
	if c.ph == phPlay && !c.g.busy() && !c.bannerOn() {
		return slow
	}
	return fast
}

// next keeps exactly one tick chain alive while the game needs it.
func (c *core) next() tea.Cmd {
	if c.ticking || !c.wantTick() {
		return nil
	}
	c.ticking = true
	tok, g := c.tok, c.g
	return tea.Tick(c.interval(), func(t time.Time) tea.Msg { return g.newTick(tok, t) })
}

func (c *core) Update(msg tea.Msg) tea.Cmd {
	if tok, t, ok := c.g.tickOf(msg); ok {
		if tok != c.tok {
			return nil
		}
		c.ticking = false
		if c.paused || c.ph == phDone {
			return nil
		}
		var dt time.Duration
		if !c.last.IsZero() {
			dt = min(max(t.Sub(c.last), 0), maxDT)
		}
		c.last = t
		c.clock += dt
		switch c.ph {
		case phCount:
			step := int(c.since()/countStep) + 1
			if step > c.lastCount {
				c.lastCount = step
				if step <= 3 {
					c.play("count")
				} else {
					c.play("start")
				}
			}
			if c.since() >= countDur {
				c.setPhase(phPlay)
				c.g.start()
			}
		case phPlay:
			c.g.step(dt)
		case phResults:
			c.shown = c.res.Score
			if d := c.since(); d < countUp {
				f := float64(d) / float64(countUp)
				c.shown = int(float64(c.res.Score) * (1 - (1-f)*(1-f)))
			}
		}
		return c.next()
	}
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	key := k.String()
	switch c.ph {
	case phReady:
		switch key {
		case "esc":
			c.play("back")
			c.quit()
			return nil
		case "left", "up", "shift+tab", "h", "k", "right", "down", "tab", "l", "j":
			c.readySel = (c.readySel + 1) % 2
			c.play("tick")
		case "enter", "space":
			if c.readySel == 1 {
				c.play("back")
				c.quit()
				return nil
			}
			c.last = time.Time{}
			c.setPhase(phCount)
			c.lastCount = 1
			c.play("count")
		}
	case phCount:
		switch key {
		case "esc":
			c.play("back")
			c.quit()
			return nil
		case "enter":
			if c.since() < 3*countStep {
				c.phaseAt = c.clock - 3*countStep // skip to GO
				c.lastCount = 4
				c.play("start")
			}
		}
	case phPlay:
		if c.paused {
			switch key {
			case "esc":
				c.paused = false
				c.last = time.Time{}
				c.play("toggle")
			case "left", "up", "shift+tab", "h", "k":
				c.pauseSel = (c.pauseSel + 2) % 3
				c.play("tick")
				return nil
			case "right", "down", "tab", "l", "j":
				c.pauseSel = (c.pauseSel + 1) % 3
				c.play("tick")
				return nil
			case "enter", "space":
				switch c.pauseSel {
				case 0:
					c.paused = false
					c.last = time.Time{}
					c.play("toggle")
				case 1:
					c.restart()
				case 2:
					c.play("back")
					c.quit()
					return nil
				}
			default:
				return nil
			}
		} else {
			if key == "esc" {
				c.paused = true
				c.pauseSel = 0
				c.play("toggle")
				return nil
			}
			c.g.key(k)
		}
	case phResults:
		if c.since() < enterLock {
			break
		}
		switch key {
		case "esc":
			c.play("back")
			c.ph = phDone
			return nil
		case "left", "up", "shift+tab", "right", "down", "tab":
			c.resultsSel = (c.resultsSel + 1) % 2
			c.play("tick")
		case "enter", "space":
			if c.resultsSel == 0 {
				res := c.res
				if !res.Quit && res.Score > c.best {
					c.best = res.Score
				}
				if c.onFinish != nil {
					c.onFinish(res)
				}
				c.restart()
			} else {
				c.play("back")
				c.ph = phDone
				return nil
			}
		}
	case phDone:
		return nil
	}
	if !c.ticking {
		c.last = time.Time{}
	}
	return c.next()
}

func (c *core) View(w, h int) string {
	w, h = max(w, 1), max(h, 1)
	// below the supported minimum (20x6), lay out at 20x6 and crop
	vw, vh := max(w, 20), max(h, 6)
	var lines []string
	switch c.ph {
	case phReady:
		lines = c.readyView(vw, vh)
	case phCount:
		lines = c.countView(vw, vh)
	case phPlay:
		lines = c.playView(vw, vh)
	default:
		lines = c.resultsView(vw, vh)
	}
	return frame(lines, w, h)
}

func (c *core) header(w int, right string) string {
	s := c.s
	left := s.b(s.accent).Render("  "+c.info.Icon+" "+c.info.Title) + "  "
	return spread(left, right+" ", w)
}

func (c *core) playView(w, h int) []string {
	if c.paused {
		return c.pauseView(w, h)
	}
	out := []string{c.header(w, c.g.status())}
	out = append(out, fitLines(c.g.body(w, max(0, h-2)), h-2)...)
	return append(out, " "+c.g.footer(w-1))
}

func (c *core) pauseView(w, h int) []string {
	s := c.s
	bodyH := max(0, h-2)
	labels := []string{"Resume", "Restart", "Quit"}
	note := "clock frozen"
	noteCol := s.subtle
	if c.pauseSel == 2 {
		note = "score won't be kept"
		noteCol = s.orange
	}
	var block []string
	if bodyH >= 5 && w >= 36 {
		btns := s.buttonRow(w-6, labels, c.pauseSel)
		innerW := 34
		for _, b := range btns {
			innerW = max(innerW, lipgloss.Width(b)+2)
		}
		innerW = min(innerW, w-4)
		bs := s.c(s.accent)
		title := " Paused "
		rightD := max(0, innerW-1-len(title))
		block = append(block, bs.Render("╭─")+s.b(s.accent).Render(title)+bs.Render(strings.Repeat("─", rightD)+"╮"))
		row := func(content string) string {
			cw := lipgloss.Width(content)
			if cw > innerW {
				content = padTo(content, innerW)
				cw = innerW
			}
			lpad := (innerW - cw) / 2
			rpad := innerW - cw - lpad
			return bs.Render("│") + strings.Repeat(" ", lpad) + content + strings.Repeat(" ", rpad) + bs.Render("│")
		}
		if bodyH >= len(btns)+4 {
			block = append(block, row(""))
		}
		for _, b := range btns {
			block = append(block, row(b))
		}
		if bodyH >= len(btns)+4 {
			block = append(block, row(""))
		}
		lbl := " " + trunc(note, max(0, innerW-4)) + " "
		leftD := innerW - 1 - lipgloss.Width(lbl)
		if leftD >= 1 {
			block = append(block, bs.Render("╰"+strings.Repeat("─", leftD))+s.c(noteCol).Render(lbl)+bs.Render("─╯"))
		} else {
			block = append(block, bs.Render("╰"+strings.Repeat("─", innerW)+"╯"))
		}
	} else {
		block = append(block, s.b(s.accent).Render("Paused"))
		block = append(block, s.buttonRow(w-2, labels, c.pauseSel)...)
	}
	body := centerBlock(squeeze(block, bodyH, min(len(block), bodyH)), w, bodyH)
	out := append([]string{c.header(w, c.g.status())}, body...)
	return append(out, " "+s.keysFit(w-1, "←→", "select", "enter", "confirm", "esc", "resume"))
}

func (c *core) readyView(w, h int) []string {
	s := c.s
	bodyH := max(0, h-2)
	var block []string
	title := []string{s.b(s.accent).Render(c.info.Icon + "  " + strings.ToUpper(c.info.Title))}
	if up := strings.ToUpper(c.info.Title); bigWidth(up) <= w-2 && h >= 20 {
		title = gradientRows(bigText(up), s.accent, s.magenta)
	}
	block = append(block, title...)
	block = append(block, "", s.c(s.dim).Render(c.info.Blurb), "")
	iw := min(w-4, 72)
	for _, r := range c.g.rules() {
		for i, l := range wrapLines(r, iw-2) {
			b := "  "
			if i == 0 {
				b = s.c(s.subtle).Render("• ")
			}
			block = append(block, padTo(b+s.c(s.fg).Render(l), iw))
		}
	}
	block = append(block, "")
	if c.best > 0 {
		block = append(block, s.c(s.yellow).Render(" best "+itoa(c.best)), "")
	}
	btns := s.buttonRow(w-2, []string{"Start", "Back"}, c.readySel)
	block = append(block, btns...)
	keep := len(btns)
	if len(block) > bodyH && len(title) > 1 {
		block[0] = s.b(s.accent).Render(c.info.Icon + "  " + strings.ToUpper(c.info.Title))
		block = slices.Delete(block, 1, len(title))
	}
	body := centerBlock(squeeze(block, bodyH, keep), w, bodyH)
	out := append([]string{c.header(w, "")}, body...)
	return append(out, " "+s.keysFit(w-1, "←→", "select", "enter", "confirm", "esc", "back"))
}

// squeeze shortens a block to h lines: blank spacer lines go first, then
// lines just above the last keep lines (which always survive).
func squeeze(block []string, h, keep int) []string {
	for i := len(block) - 1; len(block) > h && i > 0; i-- {
		if block[i] == "" && i < len(block)-keep {
			block = slices.Delete(block, i, i+1)
		}
	}
	if len(block) > h {
		keep = min(keep, h)
		block = append(block[:h-keep:h-keep], block[len(block)-keep:]...)
	}
	return block
}

func (c *core) countView(w, h int) []string {
	s := c.s
	n := int(c.since() / countStep)
	var label string
	var col = s.accent
	switch n {
	case 0:
		label, col = "3", s.red
	case 1:
		label, col = "2", s.yellow
	case 2:
		label, col = "1", s.green
	default:
		label, col = "GO", s.accent
	}
	// pulse: bright at the start of each beat, easing toward muted
	f := float64(c.since()%countStep) / float64(countStep)
	col = blend(col, s.bg, f*0.55)
	var block []string
	if h >= 12 && w >= 30 {
		for _, l := range bigText(label) {
			block = append(block, s.b(col).Render(l))
		}
	} else {
		block = append(block, s.b(col).Render(label))
	}
	block = append(block, "", s.c(s.subtle).Render(c.info.Icon+"  "+c.info.Title))
	body := centerBlock(block, w, h-2)
	return append(append([]string{c.header(w, "")}, body...), " "+s.keysFit(w-1, "enter", "skip", "esc", "quit"))
}

func (c *core) resultsView(w, h int) []string {
	s := c.s
	head, bad := c.g.verdict()
	hc := s.accent
	if bad {
		hc = s.red
	}
	var block []string
	block = append(block, s.b(hc).Render(head), "")
	score := itoa(c.shown)
	if c.ph == phDone || c.since() >= celebrate {
		score = itoa(c.res.Score)
	}
	scoreAt := len(block)
	block = append(block, gradientRows(bigText(score), s.accent, s.magenta)...)
	block = append(block, s.c(s.subtle).Render("points"))
	bigEnd := len(block)
	block = append(block, "", s.c(s.fg).Render(c.res.Summary))
	switch {
	case c.newBest:
		cols := []color.Color{s.yellow, s.orange, s.magenta, s.cyan, s.green}
		i := int(c.since()/(120*time.Millisecond)) % len(cols)
		nb := s.b(cols[i]).Render(" NEW BEST ")
		if c.best > 0 {
			nb += s.c(s.subtle).Render("  was " + itoa(c.best))
		}
		block = append(block, nb)
	case c.best > 0:
		block = append(block, s.c(s.subtle).Render("best "+itoa(c.best)))
	}
	block = append(block, "")
	iw := min(w-4, 70)
	for _, l := range wrapLines(c.g.takeaway(), iw) {
		block = append(block, s.c(s.cyan).Render(l))
	}
	btns := s.buttonRow(w-2, []string{"Play again", "Back to arcade"}, c.resultsSel)
	block = append(block, "")
	block = append(block, btns...)
	keep := len(btns)
	if bigWidth(score) > w-4 || len(block) > h-1 {
		small := s.b(s.accent).Render(score) + s.c(s.subtle).Render(" points")
		block = slices.Concat(block[:scoreAt], []string{small}, block[bigEnd:])
	}
	if len(block)+1 <= h-1 {
		block = append(block, s.keysFit(w-2, "←→", "select", "enter", "confirm", "esc", "arcade"))
		keep++
	}
	body := centerBlock(squeeze(block, h-1, keep), w, h-1)
	if c.newBest && c.since() < celebrate {
		sparkle(body, w, c.since(), c.s, c.tok)
	}
	return append([]string{c.header(w, "")}, body...)
}
