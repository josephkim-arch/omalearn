package fx

import (
	"image/color"
	"math"
	"math/rand/v2"
	"time"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// Effect is a stateful animation advanced by Step and drawn onto a canvas.
// Draw only paints lit cells: callers usually Clear the canvas first, then
// draw the effect, then any foreground content.
type Effect interface {
	Step(dt time.Duration)
	Draw(c *Canvas)
	Done() bool // finite effects (confetti, fireworks) end; ambient ones never do
	Resize(w, h int)
}

// secs converts dt to seconds, clamped to [0, 0.1] so a stalled frame never
// makes the simulation explode.
func secs(dt time.Duration) float64 {
	s := dt.Seconds()
	if s < 0 {
		return 0
	}
	return math.Min(s, 0.1)
}

func newRand(seed int64) *rand.Rand {
	return rand.New(rand.NewPCG(uint64(seed), uint64(seed)^0x6a09e667f3bcc908))
}

// rf returns a uniform float in [a,b).
func rf(r *rand.Rand, a, b float64) float64 { return a + r.Float64()*(b-a) }

func ri(r *rand.Rand, n int) int {
	if n <= 0 {
		return 0
	}
	return r.IntN(n)
}

// ---------------------------------------------------------------------------
// Matrix rain

// rainGlyphs: ASCII, symbols and box drawing only (no katakana).
var rainGlyphs = []rune("0123456789ABCDEFXZ$#%&*+=<>/\\|{}[]()~^:;!?@abcdefkxz╎╏┆┇┊┋│┃╱╲╳┼")

type drop struct {
	y, speed, length float64
	col              color.RGBA
}

// MatrixRain is falling columns of flickering glyphs. Heads are bright
// (foreground), trails fade into the palette background.
type MatrixRain struct {
	w, h    int
	c       Colors
	r       *rand.Rand
	glyph   []rune
	drops   [][]drop // per column
	light   []float32
	tint    []color.RGBA
	head    []bool
	Density float64 // 0..1, drops per column; default 0.7
	clock   float64
}

// NewMatrixRain is the contract constructor.
func NewMatrixRain(w, h int, p theme.Palette, seed int64) Effect { return NewRain(w, h, p, seed) }

// NewRain returns the concrete rain so callers can query lit cells.
func NewRain(w, h int, p theme.Palette, seed int64) *MatrixRain {
	m := &MatrixRain{c: PaletteColors(p), r: newRand(seed), Density: 0.7}
	m.Resize(w, h)
	return m
}

func (m *MatrixRain) SetPalette(p theme.Palette) { m.c = PaletteColors(p) }

func (m *MatrixRain) Resize(w, h int) {
	w, h = max(w, 0), max(h, 0)
	if w == m.w && h == m.h && m.glyph != nil {
		return
	}
	m.w, m.h = w, h
	m.glyph = make([]rune, w*h)
	for i := range m.glyph {
		m.glyph[i] = rainGlyphs[ri(m.r, len(rainGlyphs))]
	}
	m.light = make([]float32, w*h)
	m.tint = make([]color.RGBA, w*h)
	m.head = make([]bool, w*h)
	m.drops = make([][]drop, w)
	for x := range m.drops {
		// start above the screen so the rain pours in
		m.drops[x] = []drop{m.newDrop(-rf(m.r, 0, float64(h)*1.2))}
	}
}

func (m *MatrixRain) newDrop(y float64) drop {
	col := m.c.Green
	switch k := m.r.Float64(); {
	case k < 0.12:
		col = m.c.Cyan
	case k < 0.18:
		col = m.c.Accent
	}
	h := float64(max(m.h, 4))
	return drop{y: y, speed: rf(m.r, 0.45, 1.3) * math.Max(h, 12) / 1.1, length: rf(m.r, 0.25, 0.8) * h, col: col}
}

func (m *MatrixRain) Step(dt time.Duration) {
	s := secs(dt)
	m.clock += s
	h := float64(m.h)
	for x := range m.drops {
		ds := m.drops[x]
		for i := range ds {
			ds[i].y += ds[i].speed * s
		}
		// recycle drops whose tail left the screen
		k := 0
		for _, d := range ds {
			if d.y-d.length < h {
				ds[k] = d
				k++
			}
		}
		ds = ds[:k]
		if len(ds) == 0 {
			ds = append(ds, m.newDrop(-rf(m.r, 0, h*0.6)*(1.2-m.Density)))
		} else if len(ds) < 3 && m.r.Float64() < s*m.Density*1.2 {
			top := ds[len(ds)-1]
			if top.y-top.length > 2 {
				ds = append(ds, m.newDrop(-rf(m.r, 0, 3)))
			}
		}
		m.drops[x] = ds
	}
	// glyph flicker
	n := int(float64(len(m.glyph))*s*1.5) + 1
	for i := 0; i < n && len(m.glyph) > 0; i++ {
		m.glyph[ri(m.r, len(m.glyph))] = rainGlyphs[ri(m.r, len(rainGlyphs))]
	}
	m.light2()
}

// light2 recomputes per-cell intensity from the drops.
func (m *MatrixRain) light2() {
	clear(m.light)
	clear(m.head)
	for x, ds := range m.drops {
		for _, d := range ds {
			hy := int(math.Floor(d.y))
			for y := max(0, int(d.y-d.length)); y <= hy && y < m.h; y++ {
				t := (d.y - float64(y)) / d.length
				a := float32(math.Pow(1-math.Min(t, 1), 1.6))
				i := y*m.w + x
				if a > m.light[i] {
					m.light[i], m.tint[i] = a, d.col
				}
				if y == hy {
					m.head[i] = true
				}
			}
		}
	}
}

// Lit returns the light level (0..1) at a cell and its trail colour.
func (m *MatrixRain) Lit(x, y int) (float64, color.RGBA) {
	if x < 0 || y < 0 || x >= m.w || y >= m.h {
		return 0, color.RGBA{}
	}
	i := y*m.w + x
	return float64(m.light[i]), m.tint[i]
}

// Glyph returns the current rain glyph at a cell.
func (m *MatrixRain) Glyph(x, y int) rune {
	if x < 0 || y < 0 || x >= m.w || y >= m.h {
		return ' '
	}
	return m.glyph[y*m.w+x]
}

func (m *MatrixRain) Draw(c *Canvas) {
	if m.light == nil {
		return
	}
	for y := 0; y < min(c.H, m.h); y++ {
		for x := 0; x < min(c.W, m.w); x++ {
			i := y*m.w + x
			a := float64(m.light[i])
			if a < 0.04 {
				continue
			}
			cl := &c.Cells[y*c.W+x]
			cl.R = m.glyph[i]
			if m.head[i] {
				cl.Fg = lerpRGBA(m.tint[i], m.c.Fg, 0.75)
				cl.Bold = true
			} else {
				cl.Fg = m.c.Fade(m.tint[i], 0.15+0.85*a)
				cl.Bold = false
			}
		}
	}
}

func (m *MatrixRain) Done() bool { return false }

// ---------------------------------------------------------------------------
// Starfield

type star struct {
	x, y, z float64
	col     color.RGBA
}

// Starfield is a 3D fly-through drawn with braille dots; at high Speed the
// stars stretch into warp streaks.
type Starfield struct {
	w, h  int
	c     Colors
	r     *rand.Rand
	stars []star
	buf   *DotBuf
	Speed float64 // depth units per second; ~0.15 drift, 2+ warp
}

// NewStarfield is the contract constructor.
func NewStarfield(w, h int, p theme.Palette, seed int64) Effect { return NewWarp(w, h, p, seed) }

// NewWarp returns the concrete starfield (Speed is adjustable).
func NewWarp(w, h int, p theme.Palette, seed int64) *Starfield {
	s := &Starfield{c: PaletteColors(p), r: newRand(seed), buf: NewDotBuf(0, 0), Speed: 0.18}
	s.Resize(w, h)
	return s
}

func (s *Starfield) SetPalette(p theme.Palette) {
	s.c = PaletteColors(p)
	for i := range s.stars {
		s.stars[i].col = s.starColor()
	}
}

func (s *Starfield) starColor() color.RGBA {
	cs := []color.RGBA{s.c.Fg, s.c.Fg, s.c.Fg, s.c.Cyan, s.c.Blue, s.c.Magenta, s.c.Accent}
	return cs[ri(s.r, len(cs))]
}

func (s *Starfield) Resize(w, h int) {
	w, h = max(w, 0), max(h, 0)
	if w == s.w && h == s.h && s.stars != nil {
		return
	}
	s.w, s.h = w, h
	s.buf.Resize(w, h)
	n := min(max(w*h/5, 40), 1200)
	for len(s.stars) < n {
		st := star{col: s.starColor()}
		s.spawn(&st, true)
		s.stars = append(s.stars, st)
	}
	s.stars = s.stars[:n]
}

func (s *Starfield) spawn(st *star, anyDepth bool) {
	asp := float64(max(s.h*2, 1)) / float64(max(s.w, 1)) // dot-space aspect
	st.x = rf(s.r, -1, 1)
	st.y = rf(s.r, -1, 1) * math.Max(asp, 0.3)
	st.z = 1
	if anyDepth {
		st.z = rf(s.r, 0.05, 1)
	}
}

func (s *Starfield) Step(dt time.Duration) {
	d := secs(dt) * s.Speed
	for i := range s.stars {
		st := &s.stars[i]
		st.z -= d
		if st.z <= 0.03 {
			s.spawn(st, false)
			continue
		}
		if _, _, ok := s.proj(st.x, st.y, st.z); !ok {
			s.spawn(st, false)
		}
	}
}

func (s *Starfield) proj(x, y, z float64) (float64, float64, bool) {
	dw, dh := float64(s.buf.W), float64(s.buf.H)
	f := dw / 2
	px, py := dw/2+x/z*f, dh/2+y/z*f
	return px, py, px >= -2 && py >= -2 && px < dw+2 && py < dh+2
}

func (s *Starfield) Draw(c *Canvas) {
	if s.w == 0 || s.h == 0 {
		return
	}
	s.buf.Clear()
	streak := math.Min(s.Speed*0.12, 0.6)
	for _, st := range s.stars {
		a := math.Min(1, math.Pow(1-st.z, 1.3)*1.25+0.08)
		x1, y1, _ := s.proj(st.x, st.y, st.z)
		if streak > 0.01 {
			x0, y0, _ := s.proj(st.x, st.y, st.z+streak*st.z)
			s.buf.Line(x0, y0, x1, y1, st.col, a*0.15, a)
		} else {
			s.buf.Plot(int(x1), int(y1), st.col, a)
		}
		if st.z < 0.18 { // near: chunkier head
			s.buf.Plot(int(x1)+1, int(y1), st.col, a)
			s.buf.Plot(int(x1), int(y1)+1, st.col, a)
			s.buf.Plot(int(x1)+1, int(y1)+1, st.col, a)
		}
	}
	s.buf.Draw(c, s.c.Bg)
}

func (s *Starfield) Done() bool { return false }

// ---------------------------------------------------------------------------
// Plasma

// Plasma is a slow interference field. Default mode draws shade glyphs
// (░▒▓) tinted with palette colours — subtle enough for a backdrop. Smooth
// mode paints full colour with half blocks at double vertical resolution.
type Plasma struct {
	w, h      int
	c         Colors
	t         float64
	Smooth    bool
	Intensity float64 // 0..1 colour strength vs background; default 0.55
	stops     []color.Color
}

// NewPlasma is the contract constructor.
func NewPlasma(w, h int, p theme.Palette) Effect { return NewPlasmaField(w, h, p) }

func NewPlasmaField(w, h int, p theme.Palette) *Plasma {
	pl := &Plasma{Intensity: 0.55}
	pl.SetPalette(p)
	pl.Resize(w, h)
	return pl
}

func (pl *Plasma) SetPalette(p theme.Palette) {
	pl.c = PaletteColors(p)
	pl.stops = []color.Color{pl.c.Accent, pl.c.Magenta, pl.c.Blue, pl.c.Cyan, pl.c.Green, pl.c.Blue}
}

func (pl *Plasma) Resize(w, h int)       { pl.w, pl.h = max(w, 0), max(h, 0) }
func (pl *Plasma) Step(dt time.Duration) { pl.t += secs(dt) }
func (pl *Plasma) Done() bool            { return false }

// field returns (hue, density) in [0,1] at sub-cell coordinate (x, y2) where y2 is in half-rows.
func (pl *Plasma) field(x, y2 float64) (float64, float64) {
	t := pl.t
	cx, cy := float64(pl.w)/2+math.Sin(t*0.31)*float64(pl.w)/4, float64(pl.h)+math.Cos(t*0.23)*float64(pl.h)/2
	dx, dy := (x-cx)/6, (y2-cy)/6
	v := math.Sin(x/9+t*0.9) +
		math.Sin((y2/7)+t*0.6) +
		math.Sin((x+y2)/13+t*0.45) +
		math.Sin(math.Sqrt(dx*dx+dy*dy)-t*1.1)
	hue := (v + 4) / 8
	d := 0.5 + 0.5*math.Sin(v*math.Pi*0.75+t*0.8)
	return hue, d
}

var shades = []rune{' ', '░', '▒', '▓'}

func (pl *Plasma) Draw(c *Canvas) {
	k := clamp01(pl.Intensity)
	for y := 0; y < min(c.H, pl.h); y++ {
		for x := 0; x < min(c.W, pl.w); x++ {
			cl := &c.Cells[y*c.W+x]
			if pl.Smooth {
				h1, _ := pl.field(float64(x), float64(2*y))
				h2, _ := pl.field(float64(x), float64(2*y+1))
				cl.R = '▀'
				cl.Fg = pl.c.Fade(toRGBA(Cycle(pl.stops, h1+pl.t*0.04)), k)
				cl.Bg = pl.c.Fade(toRGBA(Cycle(pl.stops, h2+pl.t*0.04)), k)
				cl.Bold = false
				continue
			}
			hue, d := pl.field(float64(x), float64(2*y)+0.5)
			g := shades[min(len(shades)-1, int(d*float64(len(shades))))]
			if g == ' ' {
				continue
			}
			cl.R = g
			cl.Fg = pl.c.Fade(toRGBA(Cycle(pl.stops, hue+pl.t*0.04)), k*(0.55+0.45*d))
			cl.Bold = false
		}
	}
}

// ---------------------------------------------------------------------------
// Confetti

type paper struct {
	x, y, vx, vy float64 // cells; y in cell rows
	spin, rate   float64
	phase        float64
	life         float64
	kind         int
	col          color.RGBA
}

// Confetti is a one-shot burst of fluttering paper from an origin, with
// gravity and drag; pieces move at quarter-cell resolution. ~2.5 s.
type Confetti struct {
	w, h  int
	c     Colors
	r     *rand.Rand
	ps    []paper
	t     float64
	Total float64 // lifetime in seconds
}

// NewConfetti bursts from (ox,oy) in cells.
func NewConfetti(w, h int, p theme.Palette, seed int64, ox, oy int) Effect {
	return NewConfettiBurst(w, h, p, seed, ox, oy)
}

func NewConfettiBurst(w, h int, p theme.Palette, seed int64, ox, oy int) *Confetti {
	cf := &Confetti{c: PaletteColors(p), r: newRand(seed), Total: 2.5}
	cf.w, cf.h = max(w, 0), max(h, 0)
	n := min(max(w*h/10, 50), 180)
	br := cf.c.Brights()
	reach := math.Max(float64(h), 10)
	for i := 0; i < n; i++ {
		ang := rf(cf.r, -math.Pi*0.92, -math.Pi*0.08)
		sp := rf(cf.r, 0.35, 1.0) * reach * 1.6
		cf.ps = append(cf.ps, paper{
			x: float64(ox) + 0.5, y: float64(oy) + 0.5,
			vx: math.Cos(ang) * sp * 1.5, vy: math.Sin(ang) * sp * 1.25,
			rate:  rf(cf.r, 4, 11),
			phase: rf(cf.r, 0, 2*math.Pi),
			spin:  rf(cf.r, 0, 1),
			life:  rf(cf.r, 1.7, 2.5),
			kind:  ri(cf.r, 3),
			col:   br[ri(cf.r, len(br))],
		})
	}
	return cf
}

func (cf *Confetti) SetPalette(p theme.Palette) { cf.c = PaletteColors(p) }
func (cf *Confetti) Resize(w, h int)            { cf.w, cf.h = max(w, 0), max(h, 0) }
func (cf *Confetti) Done() bool                 { return cf.t >= cf.Total }

func (cf *Confetti) Step(dt time.Duration) {
	s := secs(dt)
	cf.t += s
	g := math.Max(float64(cf.h), 10) * 1.3
	drag := math.Exp(-1.8 * s)
	for i := range cf.ps {
		p := &cf.ps[i]
		p.vx *= drag
		p.vy = p.vy*drag + g*s
		term := math.Max(float64(cf.h), 10) * 0.35 // flutter: low terminal velocity
		if p.vy > term {
			p.vy = term
		}
		p.spin += p.rate * s
		p.x += (p.vx + math.Sin(cf.t*3+p.phase)*2.5) * s
		p.y += p.vy * s
	}
}

var (
	quads  = [2][2]rune{{'▘', '▝'}, {'▖', '▗'}} // [row][col]
	ribbon = []rune{'─', '╲', '│', '╱'}
)

func (cf *Confetti) Draw(c *Canvas) {
	for _, p := range cf.ps {
		if cf.t > p.life || p.x < 0 || p.y < 0 {
			continue
		}
		x, y := int(p.x), int(p.y)
		if !c.in(x, y) {
			continue
		}
		a := 1.0
		if rem := p.life - cf.t; rem < 0.7 {
			a = rem / 0.7
		}
		var r rune
		face := math.Sin(p.spin * math.Pi * 2) // tumbling: thin when edge-on
		switch p.kind {
		case 0: // flake at quarter-cell position
			qx, qy := int((p.x-float64(x))*2), int((p.y-float64(y))*2)
			if math.Abs(face) < 0.35 {
				r = quads[qy][qx]
			} else if qy == 0 {
				r = '▀'
			} else {
				r = '▄'
			}
		case 1: // ribbon
			r = ribbon[int(p.spin*4)%4]
		default: // chip
			if math.Abs(face) < 0.4 {
				r = '━'
			} else {
				r = '■'
			}
		}
		col := p.col
		if face < -0.5 { // back side catches less light
			col = lerpRGBA(col, cf.c.Bg, 0.3)
		}
		c.Set(x, y, r, cf.c.Fade(col, a))
	}
}

// ---------------------------------------------------------------------------
// Fireworks

type spark struct {
	x, y, vx, vy    float64 // braille dots
	px, py          float64 // previous position, for streaks
	age, life       float64
	col             color.RGBA
	rocket, glitter bool
	shell           int
	id              int64
}

type shell struct {
	at       float64
	x, apex  float64
	col, alt color.RGBA
	launched bool
}

// Fireworks launches several shells that burst into gravity-bound sparks,
// rendered with braille dots. ~4 s.
type Fireworks struct {
	w, h   int
	c      Colors
	r      *rand.Rand
	t      float64
	shells []shell
	sparks []spark
	buf    *DotBuf
	Total  float64
	nextID int64
}

func NewFireworks(w, h int, p theme.Palette, seed int64) Effect {
	return NewFireworkShow(w, h, p, seed)
}

func NewFireworkShow(w, h int, p theme.Palette, seed int64) *Fireworks {
	f := &Fireworks{c: PaletteColors(p), r: newRand(seed), buf: NewDotBuf(0, 0), Total: 4}
	f.Resize(w, h)
	n := min(max(w/16, 3), 8)
	br := f.c.Brights()
	for i := 0; i < n; i++ {
		f.shells = append(f.shells, shell{
			at:   float64(i)*1.5/float64(n) + rf(f.r, 0, 0.2),
			x:    rf(f.r, 0.12, 0.88),
			apex: rf(f.r, 0.12, 0.42),
			col:  br[ri(f.r, len(br))],
			alt:  br[ri(f.r, len(br))],
		})
	}
	return f
}

func (f *Fireworks) SetPalette(p theme.Palette) { f.c = PaletteColors(p) }

func (f *Fireworks) Resize(w, h int) {
	f.w, f.h = max(w, 0), max(h, 0)
	f.buf.Resize(f.w, f.h)
}

func (f *Fireworks) Done() bool { return f.t >= f.Total }

func (f *Fireworks) Step(dt time.Duration) {
	s := secs(dt)
	f.t += s
	dw, dh := float64(f.buf.W), float64(f.buf.H)
	g := math.Max(dh, 24) * 0.55
	for i := range f.shells {
		sh := &f.shells[i]
		if sh.launched || f.t < sh.at || f.t > f.Total-2.2 {
			continue
		}
		sh.launched = true
		x := sh.x * dw
		rise := dh * (1 - sh.apex)
		// v0 so that the rocket stops at the apex under gravity 2g
		v0 := math.Sqrt(2 * 2 * g * rise)
		f.nextID++
		f.sparks = append(f.sparks, spark{x: x, y: dh, px: x, py: dh, vx: rf(f.r, -3, 3), vy: -v0,
			life: v0 / (2 * g), col: sh.col, rocket: true, shell: i, id: f.nextID})
	}
	drag := math.Exp(-1.6 * s)
	k := 0
	var born []spark
	for _, sp := range f.sparks {
		sp.px, sp.py = sp.x, sp.y
		sp.age += s
		if sp.rocket {
			sp.vy += 2 * g * s
			sp.x += sp.vx * s
			sp.y += sp.vy * s
			// exhaust
			if f.r.Float64() < 0.8 {
				born = append(born, spark{x: sp.x, y: sp.y + 1, px: sp.x, py: sp.y + 1,
					vx: rf(f.r, -4, 4), vy: rf(f.r, 2, 10), life: rf(f.r, 0.15, 0.4), col: f.c.Yellow})
			}
			if sp.age >= sp.life {
				born = f.burst(born, sp)
				continue
			}
		} else {
			sp.vx *= drag
			sp.vy = sp.vy*drag + g*s
			sp.x += sp.vx * s
			sp.y += sp.vy * s
		}
		if sp.age < sp.life && sp.y < dh+4 {
			f.sparks[k] = sp
			k++
		}
	}
	for i := range born {
		f.nextID++
		born[i].id = f.nextID
	}
	f.sparks = append(f.sparks[:k], born...)
}

func (f *Fireworks) burst(out []spark, r spark) []spark {
	sh := f.shells[r.shell]
	dh := float64(f.buf.H)
	n := min(max(int(dh*1.4), 36), 110)
	pow := math.Max(dh, 24) * rf(f.r, 0.75, 1.05)
	ring := f.r.Float64() < 0.35
	for i := 0; i < n; i++ {
		a := float64(i)/float64(n)*2*math.Pi + rf(f.r, -0.05, 0.05)
		v := pow
		if !ring {
			v *= math.Pow(f.r.Float64(), 0.35)
		}
		col := sh.col
		if i%3 == 0 {
			col = sh.alt
		}
		out = append(out, spark{x: r.x, y: r.y, px: r.x, py: r.y,
			vx: math.Cos(a) * v, vy: math.Sin(a) * v,
			life: rf(f.r, 1.0, 1.7), col: col, glitter: f.r.Float64() < 0.3})
	}
	return out
}

func (f *Fireworks) Draw(c *Canvas) {
	f.buf.Clear()
	fade := clamp01((f.Total - f.t) / 0.7) // everything dims out before Done
	for _, sp := range f.sparks {
		age := sp.age / sp.life
		a := math.Pow(1-math.Min(age, 1), 1.2)
		if sp.rocket {
			a = 1
		}
		if sp.glitter && age > 0.55 && hash01(sp.id, int64(sp.age*24)) < 0.5 {
			continue // crackle
		}
		a *= fade
		col := sp.col
		if age < 0.12 && !sp.rocket { // white-hot at birth: lean to foreground
			col = lerpRGBA(col, f.c.Fg, 0.6*(1-age/0.12))
		}
		f.buf.Line(sp.px-(sp.x-sp.px)*1.5, sp.py-(sp.y-sp.py)*1.5, sp.x, sp.y, col, a*0.25, a)
	}
	f.buf.Draw(c, f.c.Bg)
}

// ---------------------------------------------------------------------------
// Fire

// Fire is a heat-diffusion flame rising from the bottom row, drawn with half
// blocks. Heat (0..1) sets flame height; it eases toward HeatTarget.
type Fire struct {
	w, h       int
	c          Colors
	r          *rand.Rand
	buf        *HalfBuf
	heat       []float32
	acc        float64
	Heat       float64
	HeatTarget float64
	stops      []color.Color
	clock      float64
}

func NewFire(w, h int, p theme.Palette, seed int64) Effect { return NewFlames(w, h, p, seed) }

func NewFlames(w, h int, p theme.Palette, seed int64) *Fire {
	f := &Fire{r: newRand(seed), buf: NewHalfBuf(0, 0), Heat: 0.8, HeatTarget: 0.8}
	f.SetPalette(p)
	f.Resize(w, h)
	return f
}

func (f *Fire) SetPalette(p theme.Palette) {
	f.c = PaletteColors(p)
	hot := f.c.Yellow
	if f.c.Dark {
		hot = lerpRGBA(f.c.Yellow, f.c.Fg, 0.55)
	}
	f.stops = []color.Color{f.c.Red, f.c.Red, f.c.Orange, f.c.Yellow, hot}
}

// SetHeat sets the target flame intensity (e.g. from a streak length).
func (f *Fire) SetHeat(v float64) { f.HeatTarget = clamp01(v) }

func (f *Fire) Resize(w, h int) {
	w, h = max(w, 0), max(h, 0)
	if w == f.w && h == f.h && f.heat != nil {
		return
	}
	f.w, f.h = w, h
	f.buf.Resize(w, h)
	f.heat = make([]float32, w*h*2)
}

func (f *Fire) Done() bool { return false }

func (f *Fire) Step(dt time.Duration) {
	f.acc += secs(dt)
	f.Heat += (f.HeatTarget - f.Heat) * math.Min(1, secs(dt)*3)
	const tick = 1.0 / 30
	for f.acc >= tick {
		f.acc -= tick
		f.tick()
	}
}

func (f *Fire) tick() {
	W, H := f.w, f.h*2
	if W == 0 || H == 0 {
		return
	}
	f.clock += 1.0 / 30
	t := f.clock
	for x := 0; x < W; x++ {
		// coherent hot spots along the base make distinct tongues
		fx := float64(x)
		n := 0.5*math.Sin(fx*0.31+t*2.3) + 0.35*math.Sin(fx*0.11-t*1.3+1) + 0.3*(f.r.Float64()-0.5)
		v := f.Heat * clamp01(0.62+0.5*n)
		f.heat[(H-1)*W+x] = float32(v)
	}
	// skewed random decay: heat 1 reaches roughly the top at full Heat
	base := 1.0 / (float64(H) * 0.62)
	for y := 0; y < H-1; y++ {
		for x := 0; x < W; x++ {
			sx := x + ri(f.r, 3) - 1
			if sx < 0 {
				sx = 0
			} else if sx >= W {
				sx = W - 1
			}
			// blur of the pixels below (shifted by a random gust) then cool
			l, r := max(sx-1, 0), min(sx+1, W-1)
			y2 := min(y+2, H-1)
			v := (float64(f.heat[(y+1)*W+l]) + float64(f.heat[(y+1)*W+sx]) +
				float64(f.heat[(y+1)*W+r]) + float64(f.heat[y2*W+sx])) / 4
			q := f.r.Float64()
			v -= q * q * 3 * base
			if v < 0 {
				v = 0
			}
			f.heat[y*W+x] = float32(v)
		}
	}
}

func (f *Fire) Draw(c *Canvas) {
	f.buf.Clear()
	W := f.w
	for y := 0; y < f.h*2; y++ {
		for x := 0; x < W; x++ {
			v := float64(f.heat[y*W+x])
			if v < 0.03 {
				continue
			}
			col := toRGBA(Ramp(f.stops, v))
			a := clamp01(v / 0.45)
			f.buf.Plot(x, y, col, a*a*(3-2*a))
		}
	}
	f.buf.Draw(c, f.c.Bg)
}

// ---------------------------------------------------------------------------
// EdgeSweep

// EdgeSweep is a horizontal comet sweeping across a box's bottom border (row 0,
// interior columns 1..w-2; corners 0 and w-1 are never drawn).
type EdgeSweep struct {
	w           int
	head, trail color.Color
	rail        color.Color
	t           float64
	Total       float64 // lifetime in seconds; default 0.9
}

// NewEdgeSweep returns a 0.9 s bottom-border sweep of width w.
func NewEdgeSweep(w int, head, trail color.Color) *EdgeSweep {
	return &EdgeSweep{w: max(w, 0), head: head, trail: trail, Total: 0.9}
}

// WithRail sets the resting border colour the trailing edge fades toward
// during the second half of the sweep (t > 0.45).
func (e *EdgeSweep) WithRail(rail color.Color) *EdgeSweep {
	e.rail = rail
	return e
}

func (e *EdgeSweep) Resize(w, h int)       { e.w = max(w, 0) }
func (e *EdgeSweep) Step(dt time.Duration) { e.t += secs(dt) }
func (e *EdgeSweep) Done() bool            { return e.t >= e.Total }

func (e *EdgeSweep) Draw(c *Canvas) {
	if c.H <= 0 || c.W <= 0 || e.w <= 2 || e.t <= 0 || e.t >= e.Total {
		return
	}
	span := float64(e.w + 12)
	p := (e.t / 0.45) * span
	trailCol := e.trail
	if e.rail != nil && e.t > 0.45 {
		trailCol = Blend(e.trail, e.rail, clamp01((e.t-0.45)/0.45))
	}
	limit := min(e.w-1, c.W)
	for x := 1; x < limit; x++ {
		d := p - float64(x)
		switch {
		case d >= 0 && d < 12:
			c.SetBold(x, 0, '━', Blend(e.head, e.trail, d/12))
		case d >= 12 && d < span:
			c.Set(x, 0, '─', trailCol)
		}
	}
}
