package ui

// The App-level animation layer: one ~30 fps ticker that runs only while
// something on screen animates (celebrations, toasts, the home logo shimmer,
// mascot reactions, the combo flame), composited over the rendered screen.
// With Settings.Effects off nothing here animates: celebrations are skipped
// and achievements show as a footer note.

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"omalearn/internal/fx"
	"omalearn/internal/progress"
)

const (
	frameDur   = 33 * time.Millisecond
	maxFrameDT = 100 * time.Millisecond

	toastDur   = 3.0  // seconds each achievement toast stays
	toastSlide = 0.25 // slide in/out
	bannerDur  = 2.4  // big celebration banner
	bannerIn   = 0.3
	shimmerDur = 1.6 // home logo shimmer after arriving
	reactDur   = 2.0 // mascot animates after an event
	comboDur   = 1.2 // combo flame flicker after the combo grows
)

// animTick is the App ticker's message; at drives dt.
type animTick struct{ at time.Time }

// noteExpire clears the footer note (one-shot, not a ticker).
type noteExpire struct{ gen int }

type fxItem struct {
	e          fx.Effect
	x, y, w, h int  // region on screen
	full       bool // follows the screen size
	cv         *fx.Canvas
}

type banner struct {
	kind  string
	text  string // big text, e.g. "LESSON COMPLETE"
	sub   string // plain line under it
	t     float64
	dur   float64
	block bool // a key press dismisses it (and is consumed)
}

type toastCard struct {
	head, icon, title, desc string
	col                     color.Color
	t                       float64
}

type fxLayer struct {
	ticking bool
	last    time.Time
	clock   float64 // seconds of animation time (advances only while ticking)
	seed    int64

	items   []*fxItem
	banners []*banner
	toasts  []*toastCard
	cv      *fx.Canvas

	shimmerAt  float64 // clock when the home shimmer started; <0 = settled
	moodUntil  float64 // mascot reaction animates until
	comboUntil float64 // combo flame flickers until
}

func newFxLayer() fxLayer {
	return fxLayer{seed: time.Now().UnixNano(), shimmerAt: -1, cv: fx.NewCanvas(0, 0)}
}

func (f *fxLayer) nextSeed() int64 { f.seed++; return f.seed }

func (a *App) effectsOn() bool { return a.st.Settings.Effects }

// animating reports whether anything needs frames right now.
func (a *App) animating() bool {
	f := &a.fx
	if len(f.items) > 0 || len(f.banners) > 0 || (len(f.toasts) > 0 && a.scr != scrGame) {
		return true
	}
	if !a.effectsOn() {
		return false
	}
	if f.shimmerAt >= 0 && f.clock-f.shimmerAt < shimmerDur && a.scr == scrHome {
		return true
	}
	return f.clock < f.moodUntil || f.clock < f.comboUntil
}

// kick starts the ticker if something animates and no tick is in flight.
// Exactly one tick chain is alive at a time.
func (a *App) kick() tea.Cmd {
	if a.fx.ticking || a.scr == scrIntro || !a.animating() {
		return nil
	}
	a.fx.ticking = true
	return tea.Tick(frameDur, func(t time.Time) tea.Msg { return animTick{at: t} })
}

// onTick advances every animation by the time since the last frame.
func (a *App) onTick(t time.Time) {
	f := &a.fx
	f.ticking = false
	dt := frameDur
	if !f.last.IsZero() {
		dt = min(max(t.Sub(f.last), 0), maxFrameDT)
	}
	f.last = t
	a.advance(dt)
	if !a.animating() {
		f.last = time.Time{} // next chain starts fresh
	}
}

// advance steps all animations by dt (the tick handler; tests call it directly).
func (a *App) advance(dt time.Duration) {
	f := &a.fx
	s := dt.Seconds()
	f.clock += s
	k := 0
	for _, it := range f.items {
		it.e.Step(dt)
		if !it.e.Done() {
			f.items[k] = it
			k++
		}
	}
	clear(f.items[k:])
	f.items = f.items[:k]
	if len(f.banners) > 0 {
		b := f.banners[0]
		b.t += s
		if b.t >= b.dur {
			f.banners = f.banners[1:]
		}
	}
	if len(f.toasts) > 0 && a.scr != scrGame { // toasts wait for the game to end
		t := f.toasts[0]
		t.t += s
		if t.t >= toastDur {
			f.toasts = f.toasts[1:]
		}
	}
}

// skipBanner dismisses the active blocking banner; true if one was showing.
func (a *App) skipBanner() bool {
	f := &a.fx
	if len(f.banners) == 0 || !f.banners[0].block {
		return false
	}
	f.banners = f.banners[1:]
	return true
}

// clearFx drops every overlay (Effects switched off, screen change to a game).
func (a *App) clearFx() {
	a.fx.items, a.fx.banners = nil, nil
	if !a.effectsOn() {
		a.fx.toasts = nil
	}
}

// ── celebrations ────────────────────────────────────────────────

// celebrate plays a celebration: "step"/"review" (a small sparkle over the
// region r = x, y, w, h), or a full-screen one with a banner: "lesson",
// "levelup", "track", "newbest", "daily". text is the big banner text, sub
// the line under it. No-op with effects off.
func (a *App) celebrate(kind, text, sub string, r ...int) {
	if !a.effectsOn() || a.w < minW || a.h < minH {
		return
	}
	f := &a.fx
	p := a.sty.pal
	w, h := a.w, a.h
	full := func(e fx.Effect) { f.items = append(f.items, &fxItem{e: e, w: w, h: h, full: true}) }
	switch kind {
	case "step", "review":
		x, y, rw, rh := w/2, 0, w/2, h
		if len(r) == 4 {
			x, y, rw, rh = r[0], r[1], r[2], r[3]
		}
		rw, rh = max(rw, 8), max(rh, 4)
		cf := fx.NewConfettiBurst(rw, rh, p, f.nextSeed(), rw/2, rh/3)
		cf.Total = 1.4
		f.items = append(f.items, &fxItem{e: cf, x: x, y: y, w: rw, h: rh})
		return
	case "lesson":
		full(fx.NewFireworkShow(w, h, p, f.nextSeed()))
	case "track":
		fw := fx.NewFireworkShow(w, h, p, f.nextSeed())
		fw.Total = 6
		full(fw)
		fw2 := fx.NewFireworkShow(w, h, p, f.nextSeed())
		fw2.Total = 5
		full(fw2)
	case "newbest":
		full(fx.NewConfettiBurst(w, h, p, f.nextSeed(), w/2, h-2))
	default: // levelup, daily
		full(fx.NewConfettiBurst(w, h, p, f.nextSeed(), w/2, h/3))
	}
	// One banner at a time; a second one (a level-up right after a new best
	// or the daily challenge) waits its turn, replacing any already waiting.
	b := &banner{kind: kind, text: text, sub: sub, dur: bannerDur, block: true}
	if len(f.banners) == 0 {
		f.banners = []*banner{b}
	} else {
		f.banners = append(f.banners[:1], b)
	}
}

// ── toasts ──────────────────────────────────────────────────────

// achieve shows newly unlocked achievements (toasts, or a footer note with
// effects off).
func (a *App) achieve(list []progress.Achievement) {
	for _, ach := range list {
		if !a.effectsOn() {
			a.addNote(footNote{text: "achievement: " + ach.Title, ach: true})
			continue
		}
		a.toast("ACHIEVEMENT", ach.Icon, ach.Title, ach.Desc, a.sty.yellow)
	}
}

func (a *App) toast(head, icon, title, desc string, col color.Color) {
	if !a.effectsOn() {
		a.flash(strings.TrimSpace(icon + " " + title))
		return
	}
	a.fx.toasts = append(a.fx.toasts, &toastCard{head: head, icon: icon, title: title, desc: desc, col: col})
}

// ── footer notes ────────────────────────────────────────────────

// footNote is one short message for the right of the footer.
type footNote struct {
	text string
	ach  bool // an achievement (effects off): never dropped unseen
}

const (
	noteDur   = 2500 * time.Millisecond // a note's time on screen
	noteExtra = 1000 * time.Millisecond // per extra note shown beside it
)

// flash shows a short note at the right of the footer (one-shot timers
// clear it; no ticker).
func (a *App) flash(s string) { a.addNote(footNote{text: s}) }

// addNote queues a footer note. Notes posted during one Update show
// together ("+10 xp · achievement: Hello, World"), achievements last. A
// note from a later Update replaces the plain notes still queued or on
// screen, but achievements stay queued until they have been on screen for
// a second.
func (a *App) addNote(n footNote) {
	if len(a.notes) == 0 || a.noteSeq != a.seq {
		var keep []footNote
		for i, q := range a.notes {
			if q.ach && (i >= a.noteShown || time.Since(a.noteAt) < time.Second) {
				keep = append(keep, q)
			}
		}
		a.notes, a.noteSeq = append([]footNote{n}, keep...), a.seq
	} else if n.ach {
		a.notes = append(a.notes, n)
	} else {
		i := 0
		for i < len(a.notes) && !a.notes[i].ach {
			i++
		}
		a.notes = append(a.notes[:i], append([]footNote{n}, a.notes[i:]...)...)
	}
	a.showNote()
}

// showNote puts the head of the queue on screen: as many notes as fit in
// the footer, joined, for noteDur plus noteExtra per extra note.
func (a *App) showNote() {
	if len(a.notes) == 0 {
		a.note, a.noteShown = "", 0
		return
	}
	room := a.w - 4
	text, k := a.notes[0].text, 1
	for ; k < len(a.notes); k++ {
		t := text + " · " + a.notes[k].text
		if a.w > 0 && lipgloss.Width(t) > room {
			break
		}
		text = t
	}
	d := noteDur + time.Duration(k-1)*noteExtra
	a.note, a.noteShown, a.noteAt, a.noteUntil = text, k, time.Now(), time.Now().Add(d)
	a.noteGen++
	g := a.noteGen
	a.pending = append(a.pending, tea.Tick(d+100*time.Millisecond, func(time.Time) tea.Msg { return noteExpire{g} }))
}

// noteDone drops the notes that were on screen and shows the next ones.
func (a *App) noteDone() {
	a.notes = a.notes[min(a.noteShown, len(a.notes)):]
	a.showNote()
}

// ── compositing ─────────────────────────────────────────────────

// compose draws the overlays over a finished frame (exactly a.h lines of
// a.w cells) and returns a frame of the same size.
func (a *App) compose(frame string) string {
	f := &a.fx
	w, h := a.w, a.h
	if w < minW || h < minH || a.scr == scrIntro || a.scr == scrGame {
		return frame
	}
	if len(f.items) > 0 || len(f.banners) > 0 {
		f.cv.Resize(w, h)
		for _, it := range f.items {
			if it.full && (it.w != w || it.h != h) {
				it.w, it.h = w, h
				it.e.Resize(w, h)
			}
			if it.full {
				it.e.Draw(f.cv)
				continue
			}
			if it.cv == nil {
				it.cv = fx.NewCanvas(it.w, it.h)
			}
			it.cv.Resize(it.w, it.h)
			it.e.Draw(it.cv)
			f.cv.Draw(it.cv, it.x, it.y)
		}
		if len(f.banners) > 0 {
			a.drawBanner(f.cv, f.banners[0])
		}
		frame = fx.Overlay(frame, f.cv)
	}
	if len(f.toasts) > 0 {
		frame = a.drawToast(frame, f.toasts[0])
	}
	return frame
}

// bannerRows lays text out as big letters if they fit in w×h, word per row
// when needed; nil means plain text.
func bannerRows(text string, w, h int) []string {
	if text == "" {
		return nil
	}
	if fx.BigWidth(text)+8 <= w && fx.BigRows+6 <= h {
		return fx.BigText(text)
	}
	words := strings.Fields(text)
	if len(words) < 2 || len(words)*fx.BigRows+6 > h {
		return nil
	}
	var rows []string
	widest := 0
	for _, wd := range words {
		widest = max(widest, fx.BigWidth(wd))
	}
	if widest+8 > w {
		return nil
	}
	for _, wd := range words {
		pad := (widest - fx.BigWidth(wd)) / 2
		for _, r := range fx.BigText(wd) {
			rows = append(rows, strings.Repeat(" ", pad)+r)
		}
	}
	return rows
}

func (a *App) drawBanner(c *fx.Canvas, b *banner) {
	pc := fx.PaletteColors(a.sty.rpal)
	rows := bannerRows(b.text, c.W, c.H-4)
	if rows == nil {
		rows = []string{spaced(b.text)}
	}
	bw := 0
	for _, r := range rows {
		bw = max(bw, xansi.StringWidth(r))
	}
	if b.sub != "" {
		bw = max(bw, xansi.StringWidth(b.sub))
	}
	bw = min(bw, c.W-6)
	if a.scr == scrDone {
		// as wide as the done box under it, so their borders coincide
		bw = max(bw, doneBoxW(c.W)-6)
	}
	ih := len(rows)
	if b.sub != "" {
		ih += 2
	}
	pw, ph := bw+6, ih+2
	px, py := (c.W-pw)/2, (c.H-ph)/2
	// vertical wipe-in
	in := min(1, b.t/bannerIn)
	show := int(float64(ph)*in + 0.999)
	top := py + (ph-show)/2
	// a blank margin keeps the screen's text from touching the border
	c.Fill(px-1, top-1, pw+2, show+2, pc.Bg)
	c.Fill(px, top, pw, show, pc.Bg)
	if show < ph {
		return
	}
	edge := fx.Blend(pc.Accent, pc.Magenta, 0.3)
	for x := px; x < px+pw; x++ {
		c.Set(x, py, '─', edge)
		c.Set(x, py+ph-1, '─', edge)
	}
	for y := py; y < py+ph; y++ {
		c.Set(px, y, '│', edge)
		c.Set(px+pw-1, y, '│', edge)
	}
	c.Set(px, py, '╭', edge)
	c.Set(px+pw-1, py, '╮', edge)
	c.Set(px, py+ph-1, '╰', edge)
	c.Set(px+pw-1, py+ph-1, '╯', edge)

	u := min(1, (b.t-bannerIn)/1.0)
	var base fx.ColorFunc
	rw := bw
	switch b.kind {
	case "lesson", "track", "daily":
		base = fx.RainbowFunc(rw, len(rows), a.sty.rpal, b.t*0.6)
	default:
		base = fx.GradientFunc(rw, len(rows), pc.Accent, pc.Magenta)
	}
	paint := fx.ShimmerFunc(rw, len(rows), base, pc.Fg, max(0, u))
	tx := px + 3
	for j, r := range rows {
		r = xansi.Truncate(r, bw, "")
		x0 := tx + (bw-xansi.StringWidth(r))/2
		i := 0
		for _, ch := range r {
			if ch != ' ' {
				c.SetBold(x0+i, py+1+j, ch, paint(x0+i-tx, j))
			}
			i++
		}
	}
	if b.sub != "" {
		s := xansi.Truncate(b.sub, bw, "…")
		c.TextBold(tx+(bw-xansi.StringWidth(s))/2, py+1+len(rows)+1, s, pc.Fg)
	}
}

// spaced letter-spaces a short plain banner: "LEVEL 5" -> "L E V E L   5".
func spaced(s string) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func toastWidth(w int) int { return min(46, max(30, w*2/5)) }

// toastBlock renders an achievement card.
func (a *App) toastBlock(t *toastCard, tw int) []string {
	s := a.sty
	iw := tw - 4
	head := " " + t.head + " "
	b := lipgloss.NewStyle().Foreground(t.col)
	top := b.Render("╭─") + lipgloss.NewStyle().Foreground(t.col).Bold(true).Render(head) +
		b.Render(strings.Repeat("─", max(0, tw-3-xansi.StringWidth(head)))+"╮")
	body := []string{
		lipgloss.NewStyle().Foreground(t.col).Render(t.icon) + " " + s.bold.Render(xansi.Truncate(t.title, iw-2, "…")),
	}
	if t.desc != "" {
		for i, l := range strings.Split(wrap(t.desc, iw), "\n") {
			if i == 2 {
				break
			}
			body = append(body, s.faint.Render(l))
		}
	}
	out := []string{top}
	for _, l := range body {
		out = append(out, b.Render("│")+" "+exact(l, iw)+" "+b.Render("│"))
	}
	out = append(out, b.Render("╰"+strings.Repeat("─", tw-2)+"╯"))
	return out
}

func (a *App) drawToast(frame string, t *toastCard) string {
	w := a.w
	// The toast's right edge: the screen's, or in a wide lesson the lesson
	// panel's, so it never hides the command just run and its output.
	right := w
	if a.scr == scrLesson && a.ls != nil && a.ls.wide {
		right = a.ls.lw
	}
	tw := min(toastWidth(w), right-2)
	if tw < 20 {
		return frame
	}
	block := a.toastBlock(t, tw)
	off := 0.0 // 0 = in place, 1 = fully off-screen right
	switch {
	case t.t < toastSlide:
		u := t.t / toastSlide
		off = (1 - u) * (1 - u)
	case t.t > toastDur-toastSlide:
		u := (t.t - (toastDur - toastSlide)) / toastSlide
		off = u * u
	}
	x := right - tw - 1 + int(off*float64(tw+1)+0.5)
	lines := strings.Split(frame, "\n")
	splice(lines, block, x, 1, w, right)
	return strings.Join(lines, "\n")
}

// splice draws a styled block over exactly-w-wide styled lines at (x,y),
// clipping it at column clip (<= w). Every touched line stays exactly w
// cells.
func splice(lines, block []string, x, y, w, clip int) {
	if x >= clip || x < 0 {
		return
	}
	for i, bl := range block {
		yy := y + i
		if yy < 0 || yy >= len(lines) {
			continue
		}
		bw := xansi.StringWidth(bl)
		vis := min(bw, clip-x)
		if vis <= 0 {
			continue
		}
		seg := bl
		if vis < bw {
			seg = xansi.Cut(bl, 0, vis)
		}
		base := lines[yy]
		left := exact(xansi.Cut(base, 0, x), x)
		right := ""
		if x+vis < w {
			right = exact(xansi.Cut(base, x+vis, w), w-x-vis)
		}
		lines[yy] = left + "\x1b[0m" + exact(seg, vis) + "\x1b[0m" + right
	}
}

// ── small helpers used by screens ───────────────────────────────

// shimmerT is the home logo shimmer phase in [0,1), or -1 when settled.
func (a *App) shimmerT() float64 {
	f := &a.fx
	if !a.effectsOn() || f.shimmerAt < 0 {
		return -1
	}
	u := (f.clock - f.shimmerAt) / shimmerDur
	if u >= 1 || u < 0 {
		return -1
	}
	return u
}

// startShimmer replays the home logo shimmer.
func (a *App) startShimmer() {
	if a.effectsOn() {
		a.fx.shimmerAt = a.fx.clock
		a.react()
	}
}

// react makes the mascot animate for a moment.
func (a *App) react() {
	if a.effectsOn() {
		a.fx.moodUntil = a.fx.clock + reactDur
	}
}

// mascotFrame is the mascot's animation frame (0 when at rest).
func (a *App) mascotFrame() int {
	if !a.effectsOn() || a.fx.clock >= a.fx.moodUntil {
		return 0
	}
	return int(a.fx.clock*5) + 1
}

// flare makes the combo flame flicker for a moment.
func (a *App) flare() {
	if a.effectsOn() {
		a.fx.comboUntil = a.fx.clock + comboDur
	}
}

// comboHot is true while the combo flame flickers.
func (a *App) comboHot() bool { return a.effectsOn() && a.fx.clock < a.fx.comboUntil }

func (a *App) comboFlicker() color.Color {
	if !a.comboHot() {
		return a.sty.orange
	}
	cols := []color.Color{a.sty.red, a.sty.orange, a.sty.yellow, a.sty.orange}
	return cols[int(a.fx.clock*12)%len(cols)]
}

// comboTag renders "󰈸 x5 COMBO" for combos of 3 or more.
func (a *App) comboTag(n int) string {
	if n < 3 {
		return ""
	}
	return lipgloss.NewStyle().Foreground(a.comboFlicker()).Bold(true).Render(fmt.Sprintf("󰈸 x%d COMBO", n))
}
