// Package intro is omalearn's animated opening sequence: a fake boot log, a
// starfield warp, then the logo decoding out of falling rain.
package intro

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/fx"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// Options configure the sequence.
type Options struct {
	Short    bool             // returning user: ~1.5s version (no boot log, no warp)
	Version  string           // shown bottom-right, e.g. "2.0.0"
	Name     string           // $USER, may be ""
	Greeting string           // optional extra line, e.g. "Lv 4 · 7-day streak"
	Tracks   int              // track count for the boot log; 0 = unnamed
	Seed     int64            // randomness; 0 = time-based
	OnAudio  func(cue string) // optional callback for beat-synced intro audio
}

const (
	frame    = 33 * time.Millisecond
	maxDT    = 100 * time.Millisecond
	subtitle = "Learn Omarchy & the Linux CLI — with DHH"
	cps      = 60.0 // typewriter speed
)

// timeline (seconds)
type timeline struct {
	bootEnd, warpEnd      float64
	rainAt                float64
	decodeAt, decodeDur   float64
	shimmerAt, shimmerDur float64
	subAt, greetAt, final float64
}

func newTimeline(short bool) timeline {
	if short {
		return timeline{
			rainAt: 0, decodeAt: 0.05, decodeDur: 0.6,
			shimmerAt: 0.55, shimmerDur: 0.55,
			subAt: 0.45, greetAt: 0.95, final: 1.15,
		}
	}
	tl := timeline{
		bootEnd: 1.45, warpEnd: 2.8, rainAt: 2.8,
		decodeAt: 2.85, decodeDur: 1.1,
		shimmerAt: 3.85, shimmerDur: 0.75,
		subAt: 3.9,
	}
	tl.greetAt = tl.subAt + float64(utf8.RuneCountInString(subtitle))/cps + 0.05
	tl.final = tl.greetAt + 0.35
	return tl
}

type tickMsg struct {
	gen int
	at  time.Time
}

type bootLine struct {
	at    float64
	kind  int // 0 kernel, 1 ok, 2 starting, 3 warn
	stamp string
	text  string
}

// Model is the intro sub-model. Drive it with Init/Update; render with View.
type Model struct {
	p    theme.Palette
	c    fx.Colors
	o    Options
	tl   timeline
	seed int64

	t     float64
	done  bool
	gen   int
	last  time.Time
	frame int64

	w, h  int
	cv    *fx.Canvas
	rain  *fx.MatrixRain
	warp  *fx.Starfield
	rainT float64 // rain time already simulated
	boot  []bootLine
	logo  []string // plain BigText rows (nil = plain-text layout)

	// beat-synced audio triggers
	audBoot     bool
	audBootLine int
	audGlitch   bool
	audWarp     bool
	audDecode   bool
	audReveal   bool
	audSubChars int
}

// New builds the intro for a palette.
func New(p theme.Palette, o Options) *Model {
	seed := o.Seed
	if seed == 0 {
		seed = time.Now().UnixNano()
	}
	m := &Model{o: o, tl: newTimeline(o.Short), seed: seed}
	m.SetPalette(p)
	m.boot = bootLog(o, p.Name, seed)
	return m
}

// SetPalette re-themes the intro live.
func (m *Model) SetPalette(p theme.Palette) {
	m.p, m.c = p, fx.PaletteColors(p)
	if m.rain != nil {
		m.rain.SetPalette(p)
	}
	if m.warp != nil {
		m.warp.SetPalette(p)
	}
}

func (m *Model) tick() tea.Cmd {
	g := m.gen
	return tea.Tick(frame, func(at time.Time) tea.Msg { return tickMsg{gen: g, at: at} })
}

// Init starts the animation clock (returns nil once Done).
func (m *Model) Init() tea.Cmd {
	if m.done {
		return nil
	}
	m.gen++ // supersede any earlier tick chain
	m.last = time.Time{}
	if !m.o.Short && !m.audBoot {
		m.audBoot = true
		m.emitAudio("intro_boot")
	}
	return m.tick()
}

func (m *Model) emitAudio(cue string) {
	if m.o.OnAudio != nil {
		m.o.OnAudio(cue)
	}
}

// Update handles the intro's own ticks and key presses (any key skips to
// the final frame and finishes). Other messages are ignored.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tickMsg:
		if msg.gen != m.gen || m.done {
			return nil
		}
		dt := frame
		if !m.last.IsZero() {
			dt = min(max(msg.at.Sub(m.last), 0), maxDT)
		}
		m.last = msg.at
		m.Advance(dt)
		if m.done {
			return nil
		}
		return m.tick()
	case tea.KeyPressMsg:
		m.Skip()
	}
	return nil
}

// Skip jumps to the final frame and marks the intro Done.
func (m *Model) Skip() {
	if !m.done {
		if m.t < m.tl.final {
			m.emitAudio("intro_skip")
		} else {
			m.emitAudio("intro_confirm")
		}
	}
	if m.t < m.tl.final+0.3 {
		m.t = m.tl.final + 0.3 // past the hint fade-in
	}
	m.stepRain()
	m.done = true
}

// Ready reports whether the intro animation has reached the "press any key" prompt.
func (m *Model) Ready() bool { return m.done || m.t >= m.tl.final }

// Done reports whether the user has dismissed the intro with a key press.
func (m *Model) Done() bool { return m.done }

// Elapsed is the animation clock.
func (m *Model) Elapsed() time.Duration { return time.Duration(m.t * float64(time.Second)) }

// Advance moves the animation clock forward (the tick handler calls this;
// tests use it to drive frames deterministically).
func (m *Model) Advance(dt time.Duration) {
	if m.done {
		return
	}
	if dt > maxDT {
		dt = maxDT
	}
	m.t += dt.Seconds()
	m.frame++
	if m.warp != nil && m.t < m.tl.warpEnd && m.t >= m.tl.bootEnd {
		u := (m.t - m.tl.bootEnd) / (m.tl.warpEnd - m.tl.bootEnd)
		m.warp.Speed = 0.25 + u*u*u*5.5
		m.warp.Step(dt)
	}
	m.stepRain()
	m.stepAudio()
}

// stepAudio fires beat-synced chiptune audio cues as the intro crosses each
// visual phase (boot ticks, pre-warp glitch, hyperspace warp, rain decode,
// logo shimmer reveal, and slogan typewriter blips).
func (m *Model) stepAudio() {
	if m.o.OnAudio == nil {
		return
	}
	tl := m.tl
	if !m.o.Short {
		if !m.audBoot {
			m.audBoot = true
			m.emitAudio("intro_boot")
		}
		if m.t < tl.bootEnd-0.20 {
			vis := 0
			for _, l := range m.boot {
				if l.at <= m.t {
					vis++
				}
			}
			if vis >= m.audBootLine+3 {
				m.audBootLine = vis
				m.emitAudio("intro_tick")
			}
		}
		if !m.audGlitch && m.t >= tl.bootEnd-0.20 {
			m.audGlitch = true
			m.emitAudio("intro_glitch")
		}
		if !m.audWarp && m.t >= tl.bootEnd {
			m.audWarp = true
			m.emitAudio("intro_warp")
		}
		if !m.audDecode && m.t >= tl.decodeAt {
			m.audDecode = true
			m.emitAudio("intro_decode")
		}
		if !m.audReveal && m.t >= tl.shimmerAt {
			m.audReveal = true
			m.emitAudio("intro_reveal")
		}
	} else {
		if !m.audReveal && m.t >= tl.decodeAt {
			m.audReveal = true
			m.emitAudio("intro_short")
		}
	}
	if m.t >= tl.subAt {
		total := utf8.RuneCountInString(subtitle)
		n := min(total, int((m.t-tl.subAt)*cps))
		if n >= m.audSubChars+4 {
			m.audSubChars = n
			m.emitAudio("intro_type")
		}
	}
}

// stepRain keeps the rain simulation in sync with the clock (pre-warmed a
// little so it is already falling when it appears).
func (m *Model) stepRain() {
	if m.rain == nil {
		return
	}
	const prewarm = 0.35
	target := m.t - (m.tl.rainAt - prewarm)
	for m.rainT+0.0001 < target {
		d := math.Min(0.05, target-m.rainT)
		m.rain.Step(time.Duration(d * float64(time.Second)))
		m.rainT += d
	}
}

func (m *Model) ensure(w, h int) {
	if m.cv == nil {
		m.cv = fx.NewCanvas(w, h)
	}
	if w == m.w && h == m.h && m.rain != nil {
		return
	}
	m.w, m.h = w, h
	m.cv.Resize(w, h)
	if m.rain == nil {
		m.rain = fx.NewRain(w, h, m.p, m.seed)
		m.rain.Density = 0.55
		m.warp = fx.NewWarp(w, h, m.p, m.seed+1)
		m.stepRain()
	} else {
		m.rain.Resize(w, h)
		m.warp.Resize(w, h)
	}
	m.logo = nil
	switch {
	case w >= fx.BigWidthScale("OMALEARN", 2)+8 && h >= 30:
		m.logo = fx.BigTextScale("OMALEARN", 2)
	case w >= fx.BigWidth("OMALEARN")+2 && h >= 12:
		m.logo = fx.BigText("OMALEARN")
	case w >= fx.BigWidth("LEARN")+2 && h >= 17:
		top := fx.BigText("OMA")
		bot := fx.BigText("LEARN")
		pad := (fx.BigWidth("LEARN") - fx.BigWidth("OMA")) / 2
		for i := range top {
			top[i] = strings.Repeat(" ", pad) + top[i]
		}
		m.logo = append(top, bot...)
	}
}

// View renders a full-screen frame: exactly h lines of exactly w cells.
func (m *Model) View(w, h int) string {
	w, h = max(w, 1), max(h, 1)
	m.ensure(w, h)
	m.cv.Clear()
	switch {
	case !m.o.Short && m.t < m.tl.bootEnd:
		m.drawBoot()
	case !m.o.Short && m.t < m.tl.warpEnd:
		m.drawWarp()
	default:
		m.drawLogo()
	}
	return m.cv.String()
}

// ---------------------------------------------------------------------------
// boot phase

func bootLog(o Options, themeName string, seed int64) []bootLine {
	ver := o.Version
	if ver == "" {
		ver = "dev"
	}
	tracks := "Loaded lesson tracks."
	if o.Tracks > 0 {
		tracks = fmt.Sprintf("Loaded %d tracks.", o.Tracks)
	}
	if themeName == "" || themeName == "." {
		themeName = "default"
	}
	user := o.Name
	if user == "" {
		user = "learner"
	}
	k := func(s string) bootLine { return bootLine{kind: 0, text: s} }
	ok := func(s string) bootLine { return bootLine{kind: 1, text: s} }
	st := func(s string) bootLine { return bootLine{kind: 2, text: s} }
	lines := []bootLine{
		k("omalearn " + ver + ": booting learner session"),
		k("Command line: quiet splash curiosity=max"),
		k("Detected 1 learner on /dev/tty1 (" + user + ")"),
		k("Memory: plenty, mostly free, ready for new commands"),
		k("Probing terminal: truecolor, unicode, block glyphs OK"),
		k("Random: seeded from the cosmic background hum"),
		ok("Mounted /home/learner sandbox."),
		ok("Created directory /home/learner/practice."),
		ok("Started Bubblewrap isolation layer."),
		st("Starting omalearn tutor daemon..."),
		ok("Started omalearn tutor daemon."),
		ok("Listening on /dev/keyboard."),
		ok(tracks),
		ok("Started Leitner review scheduler."),
		ok("Mounted /usr/share/man wisdom."),
		ok("Started Pipe Fitter (stdin -> stdout)."),
		ok("Reached target Muscle Memory."),
		ok("Reached target Hyprland Workspaces."),
		ok("Started Tab Completion Sharpener."),
		{kind: 3, text: "Coffee level low, continuing anyway."},
		ok("Created slice Pipes and Redirects."),
		ok("Started progress tracker."),
		ok("Started Streak Keeper."),
		st("Starting Hint Dispenser..."),
		ok("Started Hint Dispenser (rationed)."),
		ok("Finished Polishing prompts."),
		st("Starting palette sync from Omarchy theme..."),
		ok("Applied theme " + themeName + "."),
		ok("Reached target Curiosity."),
		ok("Reached target Ready to Learn."),
	}
	span := 1.2
	stamp := 0.0
	for i := range lines {
		u := float64(i) / float64(len(lines)-1)
		jit := (hash(seed, i) - 0.5) * 0.02
		lines[i].at = math.Max(0, 0.04+span*(0.35*u+0.65*u*u)+jit)
		stamp += 0.0007 + hash(seed, i+99)*0.004
		if i == 0 {
			stamp = 0
		}
		lines[i].stamp = fmt.Sprintf("[%5d.%06d]", int(stamp), int((stamp-math.Floor(stamp))*1e6))
	}
	return lines
}

func hash(seed int64, i int) float64 {
	x := uint64(seed)*0x9E3779B97F4A7C15 + uint64(i)*0xBF58476D1CE4E5B9
	x ^= x >> 31
	x *= 0x94D049BB133111EB
	x ^= x >> 29
	return float64(x>>11) / float64(1<<53)
}

func (m *Model) drawBoot() {
	c, w, h := m.cv, m.w, m.h
	var vis []bootLine
	for _, l := range m.boot {
		if l.at <= m.t {
			vis = append(vis, l)
		}
	}
	rows := max(h-2, 1)
	if len(vis) > rows {
		vis = vis[len(vis)-rows:]
	}
	glitch := 0.0
	if g := m.tl.bootEnd - m.t; g < 0.2 {
		glitch = (0.2 - g) / 0.2 * 0.7
	}
	gl := func(s string, i int) string {
		if glitch == 0 {
			return s
		}
		return fx.Glitch(s, glitch, m.seed+int64(i)+m.frame*31)
	}
	for i, l := range vis {
		y := i
		x := 1
		if w < 40 {
			x = 0
		}
		switch l.kind {
		case 0:
			c.Text(x, y, gl(l.stamp, i), m.c.Muted)
			c.Text(x+len(l.stamp)+1, y, gl(l.text, i+7), m.c.Dim)
		case 1, 3:
			tag, col := "  OK  ", m.c.Green
			if l.kind == 3 {
				tag, col = " WARN ", m.c.Yellow
			}
			c.Text(x, y, "[", m.c.Fg)
			c.TextBold(x+1, y, gl(tag, i), col)
			c.Text(x+7, y, "]", m.c.Fg)
			c.Text(x+9, y, gl(l.text, i+7), m.c.Fg)
		case 2:
			c.Text(x+9, y, gl(l.text, i+7), m.c.Dim)
		}
	}
	// progress bar on the last row
	frac := math.Min(1, m.t/(m.tl.bootEnd-0.12))
	frac = 1 - math.Pow(1-frac, 1.6)
	label := " booting omalearn "
	pct := fmt.Sprintf(" %3d%% ", int(frac*100+0.5))
	bw := w - len(label) - len(pct) - 4
	y := h - 1
	x := 1
	if bw < 6 {
		label = ""
		bw = w - len(pct) - 2
		x = 0
	}
	c.Text(x, y, label, m.c.Muted)
	x += len(label)
	c.Text(x, y, "▕", m.c.Muted)
	bar(c, x+1, y, bw, frac, m.c.Accent, m.c.Magenta, m.c.Sel)
	c.Text(x+1+bw, y, "▏", m.c.Muted)
	c.TextBold(x+2+bw, y, pct, m.c.Fg)
}

var eighths = []rune(" ▏▎▍▌▋▊▉█")

// bar draws a sub-cell precise gradient bar.
func bar(c *fx.Canvas, x, y, w int, frac float64, from, to, track color.Color) {
	if w <= 0 {
		return
	}
	full := frac * float64(w)
	for i := 0; i < w; i++ {
		col := fx.Blend(from, to, float64(i)/float64(max(w-1, 1)))
		v := full - float64(i)
		switch {
		case v >= 1:
			c.Set(x+i, y, '█', col)
		case v > 0:
			c.Set(x+i, y, eighths[int(v*8)], col)
		default:
			c.Set(x+i, y, '─', track)
		}
	}
}

// ---------------------------------------------------------------------------
// warp phase

func (m *Model) drawWarp() {
	m.warp.Draw(m.cv)
	// fade in at the start
	if in := (m.t - m.tl.bootEnd) / 0.25; in < 1 {
		m.cv.FadeToward(m.c.Bg, 1-in)
	}
	// hyperspace flash just before the jump
	k := 1 - math.Abs(m.t-(m.tl.warpEnd-0.08))/0.18
	if k > 0 {
		m.cv.Fill(0, 0, m.w, m.h, fx.Blend(m.c.Bg, m.c.Accent, k*0.45))
	}
}

// ---------------------------------------------------------------------------
// logo phase

func (m *Model) drawLogo() {
	c, w, h := m.cv, m.w, m.h
	t := m.t
	tl := m.tl

	// rain backdrop, dimming as the logo settles
	m.rain.Draw(c)
	in := math.Min(1, (t-tl.rainAt)/0.2)
	dim := 0.0
	if t > tl.decodeAt {
		dim = math.Min(1, (t-tl.decodeAt)/(tl.final-tl.decodeAt))
	}
	c.FadeToward(m.c.Bg, 1-in*(1-0.78*dim))

	// layout: logo, gap, subtitle, gap, greeting, hint
	var logo []string
	lw, lh := 0, 0
	if m.logo != nil {
		logo = m.logo
		lw = utf8.RuneCountInString(logo[0])
		for _, l := range logo {
			lw = max(lw, utf8.RuneCountInString(l))
		}
		lh = len(logo)
	} else {
		word := "O M A L E A R N"
		if w < len(word)+2 {
			word = "OMALEARN"
		}
		logo, lw, lh = []string{word}, len(word), 1
	}
	sub := subtitle
	for _, s := range []string{"Learn Omarchy & Linux CLI — DHH", "Learn Omarchy with DHH"} {
		if utf8.RuneCountInString(sub) > w-2 {
			sub = s
		}
	}
	greet := m.greeting()
	rows := []int{lh, 1, 1, 1, 1, 1, 1} // logo gap sub gap greet gap hint
	if total(rows) > h {
		rows = []int{lh, 1, 1, 0, 1, 0, 1}
	}
	if total(rows) > h {
		rows = []int{lh, 0, 1, 0, 1, 0, 1}
	}
	top := max(0, (h-total(rows))*2/5)
	ly := top
	sy := ly + rows[0] + rows[1]
	gy := sy + rows[2] + rows[3]
	hy := gy + rows[4] + rows[5]
	lx := (w - lw) / 2

	// clear a soft halo behind the text so rain does not fight the letters
	m.halo(lx-3, ly-1, lw+6, hy-ly+2, math.Min(1, 0.3+dim*1.5))

	// logo
	P := (t - tl.decodeAt) / tl.decodeDur
	sh := -1.0
	if t >= tl.shimmerAt && t < tl.shimmerAt+tl.shimmerDur {
		sh = (t - tl.shimmerAt) / tl.shimmerDur
	}
	grad := fx.GradientFunc(lw, lh, m.c.Accent, m.c.Magenta)
	hi := m.c.Fg
	for j, l := range logo {
		i := 0
		for _, r := range l {
			x, y := lx+i, ly+j
			if r != ' ' {
				m.logoCell(x, y, i, j, r, lw, lh, P, sh, grad, hi)
			}
			i++
		}
	}

	// subtitle (typewriter with cursor)
	if t >= tl.subAt {
		subLen := utf8.RuneCountInString(sub)
		n := int((t - tl.subAt) * cps)
		s := fx.Typewriter(sub, n)
		x := (w - subLen) / 2
		c.Text(x, sy, s, m.c.Dim)
		if n < subLen || math.Mod(t, 0.9) < 0.45 {
			if t < tl.final+0.6 { // cursor blinks briefly, then hides
				c.Set(x+utf8.RuneCountInString(s), sy, '▌', m.c.Accent)
			}
		}
	}

	// greeting
	if t >= tl.greetAt && greet != nil {
		k := math.Min(1, (t-tl.greetAt)/0.35)
		gw := 0
		for _, g := range greet {
			gw += utf8.RuneCountInString(g.s)
		}
		x := max(0, (w-gw)/2)
		for _, g := range greet {
			col := fx.Blend(m.c.Bg, g.col, k)
			if g.bold {
				c.TextBold(x, gy, g.s, col)
			} else {
				c.Text(x, gy, g.s, col)
			}
			x += utf8.RuneCountInString(g.s)
		}
	}

	// press any key
	if t >= tl.final {
		k := math.Min(1, (t-tl.final)/0.3)
		pulse := 0.5 + 0.5*math.Sin((t-tl.final)*2*math.Pi/1.6-math.Pi/2)
		col := fx.Blend(m.c.Muted, m.c.Accent, pulse)
		hint := "press any key"
		c.Text((w-len(hint))/2, hy, hint, fx.Blend(m.c.Bg, col, k))
	}

	// version, bottom-right
	if m.o.Version != "" && h >= 8 && t >= tl.greetAt {
		v := "v" + strings.TrimPrefix(m.o.Version, "v")
		if hy < h-1 || (w+13)/2+2 < w-len(v)-1 {
			c.Text(w-len(v)-1, h-1, v, m.c.Muted)
		}
	}
}

func total(r []int) int {
	n := 0
	for _, v := range r {
		n += v
	}
	return n
}

// halo fades rain inside a rect (and softly around it) toward the background.
func (m *Model) halo(x, y, w, h int, s float64) {
	c := m.cv
	for yy := y - 1; yy < y+h+1; yy++ {
		for xx := x - 3; xx < x+w+3; xx++ {
			if xx < 0 || yy < 0 || xx >= c.W || yy >= c.H {
				continue
			}
			dx := max(x-xx, xx-(x+w-1), 0)
			dy := max(y-yy, yy-(y+h-1), 0)
			cl := c.At(xx, yy)
			if dx == 0 && dy == 0 && s >= 0.98 { // inside: clear completely
				c.SetCell(xx, yy, fx.Cell{Bg: cl.Bg})
				continue
			}
			k := s * (1 - 0.22*float64(dx) - 0.3*float64(dy))
			if k <= 0 {
				continue
			}
			if cl.Fg != nil {
				cl.Fg = fx.Blend(cl.Fg, m.c.Bg, k)
				c.SetCell(xx, yy, cl)
			}
		}
	}
}

func (m *Model) logoCell(x, y, i, j int, r rune, lw, lh int, P, sh float64, grad fx.ColorFunc, hi color.Color) {
	c := m.cv
	// reveal threshold: left→right sweep with jitter, independent of frame
	th := 0.62*float64(i)/float64(max(lw-1, 1)) + 0.3*hash(m.seed^0x10, i*131+j*7)
	const arrive = 0.28
	switch {
	case P < th-arrive:
		return // not yet: rain shows through
	case P < th:
		// condensing out of the rain: flickering noise, brightening
		k := (P - (th - arrive)) / arrive
		g := fx.NoiseGlyph(m.seed+m.frame/2, i*97+j*13)
		col := fx.Blend(m.c.Green, m.c.Fg, k*0.6)
		c.Set(x, y, g, fx.Blend(m.c.Bg, col, 0.35+0.65*k))
		return
	}
	col := grad(i, j)
	if d := P - th; d < 0.1 { // lock-in flash
		col = fx.Blend(col, m.c.Fg, 1-d/0.1)
	}
	if sh >= 0 {
		col = fx.Blend(col, hi, 0.85*fx.ShimmerAmount(i, j, lw, lh, sh))
	}
	c.SetBold(x, y, r, col)
}

type span struct {
	s    string
	col  color.Color
	bold bool
}

func (m *Model) greeting() []span {
	hello := "hello"
	if m.o.Short {
		hello = "welcome back"
	}
	var out []span
	if m.o.Name != "" {
		out = []span{{hello + ", ", m.c.Fg, false}, {m.o.Name, m.c.Accent, true}}
	} else {
		out = []span{{hello + "!", m.c.Fg, false}}
	}
	if m.o.Greeting != "" {
		ext := []span{{"  ·  ", m.c.Muted, false}, {m.o.Greeting, m.c.Dim, false}}
		n := 0
		for _, s := range append(out, ext...) {
			n += utf8.RuneCountInString(s.s)
		}
		if m.w == 0 || n <= m.w-2 {
			out = append(out, ext...)
		}
	}
	return out
}
