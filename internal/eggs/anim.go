package eggs

import (
	"image/color"
	"math"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"omalearn/internal/mascot"
	"omalearn/internal/theme"
)

const frameDur = 33 * time.Millisecond

// tickMsg drives one animation; id keeps stale ticks of an earlier
// animation from speeding up a newer one.
type tickMsg struct{ id uint64 }

var nextID atomic.Uint64

// clock is the shared Anim lifecycle: ~30 fps ticks until dur has elapsed or
// a key is pressed. Time advances by exactly one frame per tick, so a frame
// is a pure function of elapsed time and the view size.
type clock struct {
	id   uint64
	t    time.Duration
	dur  time.Duration
	done bool
}

func newClock(d time.Duration) clock { return clock{id: nextID.Add(1), dur: d} }

func (c *clock) tick() tea.Cmd {
	id := c.id
	return tea.Tick(frameDur, func(time.Time) tea.Msg { return tickMsg{id} })
}

func (c *clock) Init() tea.Cmd {
	if c.done {
		return nil
	}
	return c.tick()
}

func (c *clock) Update(msg tea.Msg) tea.Cmd {
	if c.done {
		return nil
	}
	switch m := msg.(type) {
	case tickMsg:
		if m.id != c.id {
			return nil
		}
		c.t += frameDur
		if c.t >= c.dur {
			c.done = true
			return nil
		}
		return c.tick()
	case tea.KeyPressMsg:
		c.done = true
	}
	return nil
}

func (c *clock) Done() bool            { return c.done }
func (c *clock) clockID() uint64       { return c.id }
func (c *clock) secs() float64         { return c.t.Seconds() }
func (c *clock) length() float64       { return c.dur.Seconds() }
func (c *clock) frame(fps float64) int { return int(c.t.Seconds() * fps) }

// anim is a generic Anim whose frame is drawn by a closure.
type anim struct {
	clock
	draw func(g *grid, t float64)
}

func newAnim(d time.Duration, draw func(g *grid, t float64)) *anim {
	return &anim{clock: newClock(d), draw: draw}
}

func (a *anim) View(w, h int) string {
	g := newGrid(w, h)
	if g.w > 0 && g.h > 0 {
		a.draw(g, a.secs())
	}
	return g.String()
}

// ---- grid ----

type cell struct {
	r      rune
	fg, bg color.Color
	bold   bool
}

// grid is a w×h cell canvas that renders to exactly h lines of exactly w cells.
type grid struct {
	w, h int
	c    []cell
}

func newGrid(w, h int) *grid {
	w, h = max(w, 0), max(h, 0)
	g := &grid{w: w, h: h, c: make([]cell, w*h)}
	for i := range g.c {
		g.c[i].r = ' '
	}
	return g
}

func (g *grid) in(x, y int) bool { return x >= 0 && y >= 0 && x < g.w && y < g.h }

func (g *grid) set(x, y int, r rune, fg color.Color) { g.setB(x, y, r, fg, false) }

func (g *grid) setB(x, y int, r rune, fg color.Color, bold bool) {
	if !g.in(x, y) {
		return
	}
	c := &g.c[y*g.w+x]
	c.r, c.fg, c.bold = r, fg, bold
}

func (g *grid) bg(x, y int, bg color.Color) {
	if g.in(x, y) {
		g.c[y*g.w+x].bg = bg
	}
}

func (g *grid) get(x, y int) rune {
	if !g.in(x, y) {
		return 0
	}
	return g.c[y*g.w+x].r
}

// cellSafe makes every rune of s exactly one cell wide: zero-width runes
// (combining marks, joiners) are dropped, wide ones become '?', controls
// spaces. Use it before wrapping or laying out text cell by cell.
func cellSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if r >= 0x7f && ansi.StringWidth(string(r)) == 0 {
			return -1
		}
		return safeRune(r)
	}, s)
}

// safeRune replaces runes that are not exactly one cell wide.
func safeRune(r rune) rune {
	if r < 0x20 || r == 0x7f {
		return ' '
	}
	if r < 0x7f {
		return r
	}
	if ansi.StringWidth(string(r)) != 1 {
		return '?'
	}
	return r
}

// text writes s starting at (x, y); spaces are drawn (opaque).
func (g *grid) text(x, y int, s string, fg color.Color, bold bool) {
	for _, r := range s {
		g.setB(x, y, safeRune(r), fg, bold)
		x++
	}
}

// lines draws a plain block; spaces are transparent.
func (g *grid) lines(x, y int, ls []string, fg color.Color, bold bool) {
	for j, l := range ls {
		i := 0
		for _, r := range l {
			if r != ' ' {
				g.setB(x+i, y+j, r, fg, bold)
			}
			i++
		}
	}
}

// mascot draws Oma with its top-left corner at (x, y); blank cells stay transparent.
func (g *grid) mascot(x, y int, m mascot.Mood, frame int, p theme.Palette) {
	for j, row := range mascot.Glyphs(m, frame, p) {
		for i, c := range row {
			if c.R == ' ' && c.Bg == nil {
				continue
			}
			if g.in(x+i, y+j) {
				g.c[(y+j)*g.w+x+i] = cell{r: c.R, fg: c.Fg, bg: c.Bg, bold: c.Bold}
			}
		}
	}
}

// box draws a rounded frame and clears its interior.
func (g *grid) box(x, y, w, h int, fg color.Color) {
	if w < 2 || h < 2 {
		return
	}
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			r := ' '
			switch {
			case j == y && i == x:
				r = '╭'
			case j == y && i == x+w-1:
				r = '╮'
			case j == y+h-1 && i == x:
				r = '╰'
			case j == y+h-1 && i == x+w-1:
				r = '╯'
			case j == y || j == y+h-1:
				r = '─'
			case i == x || i == x+w-1:
				r = '│'
			}
			g.set(i, j, r, fg)
			if g.in(i, j) {
				g.c[j*g.w+i].bg = nil
			}
		}
	}
}

// bubble draws a mascot speech bubble with its tail at (x, y+1). Only the
// first reveal non-space runes of the text show (reveal < 0: all), so a
// typewriter effect keeps the bubble's final size and line breaks. The frame
// is sized for layout when that is at least as big as text's own bubble, so
// a changing text ("Filing report.", "Filing report..") doesn't make the
// border jump.
func (g *grid) bubble(x, y int, text, layout string, maxW int, p theme.Palette, reveal int) (w, h int) {
	ls := mascot.BubbleLines(text, maxW)
	if layout != text {
		lb := mascot.BubbleLines(layout, maxW)
		if len(lb) >= len(ls) && len([]rune(lb[0])) >= len([]rune(ls[0])) {
			ls = refill(lb, ls)
		}
	}
	border, fg, tail := mascot.BorderColor(p), col(p.Foreground), mascot.TailColor(p)
	shown := 0
	for j, l := range ls {
		rs := []rune(l)
		for i, r := range rs {
			inText := j > 0 && j < len(ls)-1 && i >= 3 && i < len(rs)-2
			switch {
			case inText:
				if r != ' ' {
					shown++
					if reveal >= 0 && shown > reveal {
						r = ' '
					}
				}
				g.set(x+i, y+j, r, fg)
			case r == '◂':
				g.setB(x+i, y+j, r, tail, true)
			default:
				g.set(x+i, y+j, r, border)
			}
		}
	}
	return ansi.StringWidth(ls[0]), len(ls)
}

// refill puts the text rows of bubble small into the frame of the bigger
// bubble big. Rows are "T│ text │" (T = tail or space): the text sits
// between rune 3 and the last 2.
func refill(big, small []string) []string {
	out := append([]string(nil), big...)
	for j := 1; j < len(out)-1; j++ {
		rb := []rune(out[j])
		for i := 3; i < len(rb)-2; i++ {
			rb[i] = ' '
		}
		if j < len(small)-1 {
			rs := []rune(small[j])
			copy(rb[3:len(rb)-2], rs[3:len(rs)-2])
		}
		out[j] = string(rb)
	}
	return out
}

func isBoxRune(r rune) bool { return r >= 0x2500 && r <= 0x257F }

func (g *grid) String() string {
	var b strings.Builder
	var run []rune
	var cur cell
	flush := func() {
		if len(run) == 0 {
			return
		}
		if cur.fg == nil && cur.bg == nil && !cur.bold {
			b.WriteString(string(run))
		} else {
			st := lipgloss.NewStyle()
			if cur.fg != nil {
				st = st.Foreground(cur.fg)
			}
			if cur.bg != nil {
				st = st.Background(cur.bg)
			}
			if cur.bold {
				st = st.Bold(true)
			}
			b.WriteString(st.Render(string(run)))
		}
		run = run[:0]
	}
	for y := 0; y < g.h; y++ {
		if y > 0 {
			b.WriteByte('\n')
		}
		cur = cell{}
		for x := 0; x < g.w; x++ {
			c := g.c[y*g.w+x]
			if c.r == ' ' && c.bg == nil {
				c.fg, c.bold = nil, false
			}
			if c.fg != cur.fg || c.bg != cur.bg || c.bold != cur.bold {
				flush()
				cur = c
			}
			run = append(run, c.r)
		}
		flush()
	}
	return b.String()
}

// ---- colour helpers ----

func col(hex string) color.Color { return lipgloss.Color(hex) }

func blend(a, b color.Color, t float64) color.Color {
	t = math.Max(0, math.Min(1, t))
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	l := func(x, y uint32) uint8 { return uint8((float64(x)*(1-t) + float64(y)*t) / 257) }
	return color.RGBA{l(ar, br), l(ag, bg), l(ab, bb), 255}
}

// rainbow returns the palette's spectrum colours that read well on its
// background (>= 2.5:1); light themes often have pale yellows and cyans.
func rainbow(p theme.Palette) []color.Color {
	all := []color.Color{col(p.Red), col(p.Orange), col(p.Yellow), col(p.Green), col(p.Cyan), col(p.Blue), col(p.Magenta)}
	bg := col(p.Background)
	var out []color.Color
	for _, c := range all {
		if contrast(c, bg) >= 2.5 {
			out = append(out, c)
		}
	}
	if len(out) < 3 {
		return all
	}
	return out
}

// contrast is the WCAG contrast ratio of two colours (1..21).
func contrast(a, b color.Color) float64 {
	l := func(c color.Color) float64 {
		r, g, bl, _ := c.RGBA()
		f := func(v uint32) float64 {
			x := float64(v) / 65535
			if x <= 0.03928 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*f(r) + 0.7152*f(g) + 0.0722*f(bl)
	}
	la, lb := l(a), l(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

// ink is a palette colour pulled to theme.MinColor against the background,
// for text and small marks that must be read.
func ink(p theme.Palette, hex string) color.Color { return col(p.Readable(hex, theme.MinColor)) }

// textRainbow is the spectrum for rainbow TEXT: every hue, each readable.
func textRainbow(p theme.Palette) []color.Color {
	var out []color.Color
	for _, h := range []string{p.Red, p.Orange, p.Yellow, p.Green, p.Cyan, p.Blue, p.Magenta} {
		out = append(out, ink(p, h))
	}
	return out
}

// faint is for decorative lines that must still show (rails, empty bars):
// Muted drops below 1.5:1 on some themes.
func faint(p theme.Palette) color.Color {
	return blend(col(p.Foreground), col(p.Background), 0.6)
}

// soft is the colour for secondary text (theme.Palette.Subtle).
func soft(p theme.Palette) color.Color { return col(p.Subtle()) }

// rnd is a tiny deterministic PRNG (splitmix64) so frames are reproducible.
type rnd struct{ s uint64 }

func newRnd(seed int64, salt uint64) *rnd { return &rnd{s: uint64(seed)*0x9E3779B97F4A7C15 ^ salt} }

func (r *rnd) u64() uint64 {
	r.s += 0x9E3779B97F4A7C15
	z := r.s
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func (r *rnd) f() float64               { return float64(r.u64()>>11) / (1 << 53) }
func (r *rnd) n(n int) int              { return int(r.u64() % uint64(max(n, 1))) }
func (r *rnd) rng(a, b float64) float64 { return a + (b-a)*r.f() }

// hash mixes integers into a stable pseudo-random value.
func hash(vals ...int) uint64 {
	h := uint64(1469598103934665603)
	for _, v := range vals {
		h ^= uint64(v)
		h *= 1099511628211
		h ^= h >> 29
	}
	return h
}
