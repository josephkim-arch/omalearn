package ui

// The App-level animation layer: one ~30 fps ticker that runs only while
// something on screen animates (celebrations, toasts, the home logo shimmer,
// mascot reactions, the combo flame), composited over the rendered screen.
// With Settings.Effects off nothing here animates: celebrations are skipped.

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/fx"
)

const (
	frameDur   = 33 * time.Millisecond
	maxFrameDT = 100 * time.Millisecond

	toastDur   = 3.0  // seconds each toast stays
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
	sweep      bool // draws onto base frame's "─" cells only (after panel masking)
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
	keep    [][4]int // screen rectangles celebrations never draw inside
	head    [4]int   // and the docked header and footer (dock.go)
	foot    [4]int
	cv      *fx.Canvas

	shimmerAt  float64 // clock when the home shimmer started; <0 = settled
	moodUntil  float64 // mascot reaction animates until
	comboUntil float64 // combo flame flickers until
}

func newFxLayer() fxLayer {
	return fxLayer{seed: time.Now().UnixNano(), shimmerAt: -1, cv: fx.NewCanvas(0, 0)}
}

func (f *fxLayer) nextSeed() int64 { f.seed++; return f.seed }

func (f *fxLayer) setKeep(rects ...[4]int) {
	f.keep = f.keep[:0]
	for _, r := range rects {
		if r[2] > 0 && r[3] > 0 {
			f.keep = append(f.keep, r)
		}
	}
}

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

// dropSweeps removes any active bottom-border sweep overlays (e.g., on step or
// review-card transitions so a finished card's sweep never paints the next card).
func (f *fxLayer) dropSweeps() {
	k := 0
	for _, it := range f.items {
		if !it.sweep {
			f.items[k] = it
			k++
		}
	}
	clear(f.items[k:])
	f.items = f.items[:k]
}

// clearFx drops every overlay (Effects switched off, screen change to a game).
func (a *App) clearFx() {
	a.fx.items, a.fx.banners = nil, nil
	a.fx.keep = a.fx.keep[:0]
	if !a.effectsOn() {
		a.fx.toasts = nil
	}
}

// hasFreeZone reports whether any free margin around rect r inside the playable
// screen area [0, w) × [1, h-1) is at least 4 columns wide and 3 rows tall.
func hasFreeZone(w, h int, r [4]int) bool {
	bodyH := h - 2
	if bodyH < 3 || w < 4 {
		return false
	}
	if r[0] >= 4 {
		return true
	}
	if w-(r[0]+r[2]) >= 4 {
		return true
	}
	if r[1]-1 >= 3 {
		return true
	}
	if (h-1)-(r[1]+r[3]) >= 3 {
		return true
	}
	return false
}

// canvasRowEmpty reports whether row y of c has no non-empty cells.
func canvasRowEmpty(c *fx.Canvas, y int) bool {
	if y < 0 || y >= c.H {
		return true
	}
	row := c.Cells[y*c.W : (y+1)*c.W]
	for _, cl := range row {
		if cl.R != 0 || cl.Bg != nil {
			return false
		}
	}
	return true
}

// ── celebrations ────────────────────────────────────────────────

// celebrate plays a celebration: "step"/"review" (bottom-border edge sweep and
// outer confetti outside the region r = x, y, w, h), or a full-screen one with
// a banner: "lesson", "track", "newbest", "daily". text is the big banner text,
// sub the line under it. No-op with effects off.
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
		// Bottom-border comet sweep across the card's bottom edge, plus
		// confetti bursts strictly in free screen space outside the card.
		cx, cy, cw, ch := 0, 2, w, h-3
		if len(r) == 4 {
			cx, cy, cw, ch = r[0], r[1], r[2], r[3]
		}
		if cw > 2 && cy+ch-1 >= 1 && cy+ch-1 < h-1 {
			es := fx.NewEdgeSweep(cw, a.sty.accent, a.sty.green).WithRail(a.sty.green)
			f.items = append(f.items, &fxItem{e: es, x: cx, y: cy + ch - 1, w: cw, h: 1, sweep: true})
		}
		bodyH := h - 2
		oy := min(max(0, cy+ch/2-1), max(0, bodyH-1))
		if leftW := cx; leftW >= 4 && bodyH >= 3 {
			cf := fx.NewConfettiBurst(leftW, bodyH, p, f.nextSeed(), leftW-1, oy)
			cf.Total = 1.0
			f.items = append(f.items, &fxItem{e: cf, x: 0, y: 1, w: leftW, h: bodyH})
		}
		if rightX := cx + cw; w-rightX >= 4 && bodyH >= 3 {
			rightW := w - rightX
			cf := fx.NewConfettiBurst(rightW, bodyH, p, f.nextSeed(), 0, oy)
			cf.Total = 1.0
			f.items = append(f.items, &fxItem{e: cf, x: rightX, y: 1, w: rightW, h: bodyH})
		}
		if botY := cy + ch + 1; botY >= 1 && (h-1)-botY >= 3 {
			bx := max(0, cx)
			bw := min(w, cx+cw) - bx
			bh := (h - 1) - botY
			if bw >= 4 {
				cf := fx.NewConfettiBurst(bw, bh, p, f.nextSeed(), bw/2, 0)
				cf.Total = 1.0
				f.items = append(f.items, &fxItem{e: cf, x: bx, y: botY, w: bw, h: bh})
			}
		}
		return
	case "lesson":
		spawnFW := true
		if a.scr == scrDone && a.ls != nil {
			if a.ls.doneRect[2] == 0 {
				a.ls.doneView(a)
			}
			if a.ls.doneRect[2] > 0 && !hasFreeZone(w, h, a.ls.doneRect) {
				spawnFW = false
			}
		}
		if spawnFW {
			full(fx.NewFireworkShow(w, h, p, f.nextSeed()))
		}
	case "track":
		spawnFW := true
		if a.scr == scrDone && a.ls != nil {
			if a.ls.doneRect[2] == 0 {
				a.ls.doneView(a)
			}
			if a.ls.doneRect[2] > 0 && !hasFreeZone(w, h, a.ls.doneRect) {
				spawnFW = false
			}
		}
		if spawnFW {
			fw := fx.NewFireworkShow(w, h, p, f.nextSeed())
			fw.Total = 6
			full(fw)
			fw2 := fx.NewFireworkShow(w, h, p, f.nextSeed())
			fw2.Total = 5
			full(fw2)
		}
	case "newbest":
		full(fx.NewConfettiBurst(w, h, p, f.nextSeed(), w/2, h-2))
	default: // daily
		full(fx.NewConfettiBurst(w, h, p, f.nextSeed(), w/2, h/3))
	}
	// One banner at a time; a second one waits its turn, replacing any already waiting.
	b := &banner{kind: kind, text: text, sub: sub, dur: bannerDur, block: true}
	if len(f.banners) == 0 {
		f.banners = []*banner{b}
	} else {
		f.banners = append(f.banners[:1], b)
	}
}

// ── toasts ──────────────────────────────────────────────────────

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
}

const (
	noteDur   = 2500 * time.Millisecond // a note's time on screen
	noteExtra = 1000 * time.Millisecond // per extra note shown beside it
)

// flash shows a short note at the right of the footer (one-shot timers
// clear it; no ticker).
func (a *App) flash(s string) { a.addNote(footNote{text: s}) }

// addNote queues a footer note. Notes posted during one Update show together;
// a note from a later Update replaces earlier ones.
func (a *App) addNote(n footNote) {
	if len(a.notes) == 0 || a.noteSeq != a.seq {
		a.notes, a.noteSeq = []footNote{n}, a.seq
	} else {
		a.notes = append(a.notes, n)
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
	if w := a.fx.foot[2]; w > 0 {
		room = min(room, w-2)
	}
	text, k := a.notes[0].text, 1
	for ; k < len(a.notes); k++ {
		t := text + " · " + a.notes[k].text
		if a.w > 0 && lipgloss.Width(t) > room {
			break
		}
		text = t
	}
	d := noteDur + time.Duration(k-1)*noteExtra
	a.note, a.noteShown, a.noteUntil = text, k, time.Now().Add(d)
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
	defer func() { f.keep = f.keep[:0] }()
	w, h := a.w, a.h
	if w < minW || h < minH || a.scr == scrIntro || a.scr == scrGame {
		return frame
	}
	if len(f.items) > 0 || len(f.banners) > 0 {
		f.cv.Resize(w, h)
		hasSweep := false
		// 1. Draw all non-sweep items.
		for _, it := range f.items {
			if it.sweep {
				hasSweep = true
				continue
			}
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
		// 2. Mask content panels (on card screens) with a 1-cell side+bottom halo
		// (not above r[1] so the progress rail stays clean), and on every screen
		// the docked header and footer.
		if a.scr == scrLesson || a.scr == scrDone || a.scr == scrReview {
			for _, r := range f.keep {
				f.cv.ClearRect(r[0]-1, r[1], r[2]+2, r[3]+1)
			}
		}
		for _, r := range [][4]int{f.head, f.foot} {
			f.cv.ClearRect(r[0]-2, r[1], r[2]+4, r[3])
		}
		// 3. Draw sweep items onto f.cv ONLY where the base frame's plain glyph is "─".
		origLines := strings.Split(frame, "\n")
		if hasSweep {
			for _, it := range f.items {
				if !it.sweep {
					continue
				}
				matched := false
				for _, r := range f.keep {
					if r[0] == it.x && r[2] == it.w && r[1]+r[3]-1 == it.y {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
				if it.cv == nil {
					it.cv = fx.NewCanvas(it.w, it.h)
				}
				it.cv.Resize(it.w, it.h)
				it.e.Draw(it.cv)
				for sy := 0; sy < it.cv.H; sy++ {
					dy := it.y + sy
					if dy <= 0 || dy >= h-1 || dy >= len(origLines) {
						continue
					}
					baseRow := origLines[dy]
					for sx := 0; sx < it.cv.W; sx++ {
						cl := it.cv.At(sx, sy)
						if cl.R == 0 && cl.Bg == nil {
							continue
						}
						dx := it.x + sx
						if dx < 0 || dx >= w {
							continue
						}
						if xansi.Strip(xansi.Cut(baseRow, dx, dx+1)) == "─" {
							f.cv.SetCell(dx, dy, cl)
						}
					}
				}
			}
		}
		// 4. Draw banner and composite over frame, keeping untouched rows byte-identical.
		if len(f.banners) > 0 {
			a.drawBanner(f.cv, f.banners[0])
		}
		over := strings.Split(fx.Overlay(frame, f.cv), "\n")
		for y := 0; y < h && y < len(origLines) && y < len(over); y++ {
			if canvasRowEmpty(f.cv, y) {
				over[y] = origLines[y]
			}
		}
		frame = strings.Join(over, "\n")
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
	onDone := a.scr == scrDone && a.ls != nil && a.ls.doneRect[2] > 0
	maxW, maxH := c.W, c.H-4
	if onDone { // no taller than the box: the header and footer are right there
		maxW, maxH = a.ls.doneRect[2], min(maxH, a.ls.doneRect[3]+2)
	}
	rows := bannerRows(b.text, maxW, maxH)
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
	bw = min(bw, maxW-6)
	ih := len(rows)
	if b.sub != "" {
		ih += 2
	}
	pw, ph := bw+6, ih+2
	px, py := (c.W-pw)/2, (c.H-ph)/2
	if onDone {
		// Align horizontally to the Done box and center vertically on it
		// (without clipping banner rows to doneRect when the banner overhangs).
		dr := a.ls.doneRect
		px, pw = dr[0], dr[2]
		bw = max(0, pw-6)
		py = dr[1] + (dr[3]-ph)/2
		py = max(1, min(py, max(1, c.H-1-ph)))
	} else if a.scr == scrDone {
		bw = max(bw, cardW(c.W)-6)
		pw = bw + 6
		px = (c.W - pw) / 2
	}
	// vertical wipe-in
	in := min(1, b.t/bannerIn)
	show := int(float64(ph)*in + 0.999)
	top := py + (ph-show)/2
	if onDone || a.scr == scrDone {
		// Skip the blank margin on Done so the Done box border above and below
		// the banner never vanishes.
		c.ClearRect(px, top, pw, show)
		c.Fill(px, top, pw, show, pc.Bg)
	} else {
		// a blank margin keeps the screen's text from touching the border
		c.ClearRect(px-1, top-1, pw+2, show+2)
		c.Fill(px-1, top-1, pw+2, show+2, pc.Bg)
		c.Fill(px, top, pw, show, pc.Bg)
	}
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
	tl, tr, bl, br := '╭', '╮', '╰', '╯'
	if onDone {
		dr := a.ls.doneRect
		if pw == dr[2] && px == dr[0] {
			if py > dr[1] && py < dr[1]+dr[3]-1 {
				tl, tr = '├', '┤'
			}
			if py+ph-1 > dr[1] && py+ph-1 < dr[1]+dr[3]-1 {
				bl, br = '├', '┤'
			}
		}
	}
	c.Set(px, py, tl, edge)
	c.Set(px+pw-1, py, tr, edge)
	c.Set(px, py+ph-1, bl, edge)
	c.Set(px+pw-1, py+ph-1, br, edge)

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
		s := fitText(b.sub, bw)
		c.TextBold(tx+(bw-xansi.StringWidth(s))/2, py+1+len(rows)+1, s, pc.Fg)
	}
}

// spaced letter-spaces a short plain banner: "DAILY DONE" -> "D A I L Y   D O N E".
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

// toastBlock renders a toast card.
func (a *App) toastBlock(t *toastCard, tw int) []string {
	s := a.sty
	iw := tw - 4
	head := " " + t.head + " "
	b := lipgloss.NewStyle().Foreground(t.col)
	top := b.Render("╭─") + lipgloss.NewStyle().Foreground(t.col).Bold(true).Render(head) +
		b.Render(strings.Repeat("─", max(0, tw-3-xansi.StringWidth(head)))+"╮")
	body := []string{
		lipgloss.NewStyle().Foreground(t.col).Render(t.icon) + " " + s.bold.Render(fitText(t.title, iw-2)),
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
	lesson := a.scr == scrLesson && a.ls != nil
	right := w
	tw := min(toastWidth(w), right-2)
	if tw < 20 {
		return frame
	}
	block := a.toastBlock(t, tw)
	// at the right of the header, above it where there is room, else under it;
	// on a lesson where it hides nothing that matters
	x, y, clip := right-tw-1, 1, right
	if h := a.fx.head; h[2] > 0 {
		x, y = min(x, h[0]+h[2]-tw), h[1]+1
		if h[1] >= len(block) {
			y = h[1] - len(block)
		}
	}
	if lesson {
		x, y, clip = a.ls.toastPos(a, tw, len(block))
	}
	off := 0.0 // 0 = in place, 1 = fully off-screen right
	switch {
	case t.t < toastSlide:
		u := t.t / toastSlide
		off = (1 - u) * (1 - u)
	case t.t > toastDur-toastSlide:
		u := (t.t - (toastDur - toastSlide)) / toastSlide
		off = u * u
	}
	x += int(off*float64(clip-x) + 0.5)
	lines := strings.Split(frame, "\n")
	splice(lines, block, x, y, w, clip)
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
