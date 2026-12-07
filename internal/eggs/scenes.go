package eggs

import (
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// scene draws DHH with a speech bubble, centred in the grid.
func scene(g *grid, m mascot.Mood, frame int, text string, p theme.Palette, dx int) {
	sceneL(g, m, frame, text, text, p, dx, -1)
}

// sceneL is scene with the layout computed from a different (usually the
// longest) text, so DHH stays put while the bubble's text changes. reveal >= 0
// shows only that many non-space runes of text (typewriter).
func sceneL(g *grid, m mascot.Mood, frame int, text, layout string, p theme.Palette, dx, reveal int) {
	mw, mh := mascot.Width(), mascot.Height()
	if text == "" {
		g.mascot((g.w-mw)/2+dx, (g.h-mh)/2, m, frame, p)
		return
	}
	ls := mascot.BubbleLines(layout, min(g.w-mw-1, 44))
	bw, bh := ansi.StringWidth(ls[0]), len(ls)
	sh := max(mh, bh+1)
	x := min(max(0, (g.w-mw-1-bw)/2)+dx, max(0, g.w-mw-1-bw))
	y := (g.h - sh) / 2
	if g.h < sh {
		y = min(0, g.h-mh) // keep the face visible when short
		if g.h >= 3 {
			y = max(y, -1)
		}
	}
	g.mascot(x, y, m, frame, p)
	g.bubble(x+mw+1, y+1, text, layout, min(g.w-mw-1, 44), p, reveal)
}

// sayAnim: DHH says msg (typewriter, 40 runes/s), animating his mood.
func sayAnim(m mascot.Mood, msg string, d time.Duration, p theme.Palette) *anim {
	return newAnim(d, func(g *grid, t float64) {
		sceneL(g, m, int(t*4), msg, msg, p, 0, int(t*40))
	})
}

// bubbleEnvelope returns a synthetic layout string whose bubble at maxW
// encloses every candidate in both width and height, so changing text inside
// an animation never makes the bubble border jump even when one candidate
// wraps taller while another is wider.
func bubbleEnvelope(maxW int, cands ...string) string {
	bw, bh := 1, 1
	for _, s := range cands {
		ls := mascot.BubbleLines(s, maxW)
		bw = max(bw, ansi.StringWidth(ls[0])-5)
		bh = max(bh, len(ls)-2)
	}
	lines := make([]string, bh)
	lines[0] = strings.Repeat("x", bw)
	if bh > 1 {
		lines[bh-1] = "x"
	}
	return strings.Join(lines, "\n")
}

// panicAnim: rm -rf intercepted. DHH panics in a flashing red frame, then relaxes.
func panicAnim(cmd string, p theme.Palette, seed int64) *anim {
	cries := []string{"NO NO NO NO", "Hands off the wheel!", "Not on my watch!", "ABORT ABORT"}
	return newAnim(3800*time.Millisecond, func(g *grid, t float64) {
		if t < 2.4 {
			flash := int(t*6)%2 == 0
			bc := col(p.Red)
			if !flash {
				bc = col(p.Orange)
			}
			if g.h >= 7 {
				g.box(0, 0, g.w, g.h, bc)
				label := " rm -rf detected "
				if flash {
					label = " !! rm -rf detected !! "
				}
				g.text(max(1, (g.w-len(label))/2), 0, ansi.Truncate(label, max(0, g.w-2), ""), col(p.Foreground), true)
			}
			jit := 0
			if int(t*20)%2 == 0 {
				jit = 1
			}
			cry := cries[(int(t*1.6)+int(seed&3))%len(cries)]
			layout := bubbleEnvelope(min(g.w-mascot.Width()-1, 44), cries...)
			sceneL(g, mascot.Oops, int(t*8), cry, layout, p, jit, -1)
			return
		}
		scene(g, mascot.Happy, int(t*3), "Phew. Caught the slide. Nothing was deleted.", p, 0)
	})
}

// reportAnim: sudo. DHH files an incident report... to /dev/null.
func reportAnim(p theme.Palette, seed int64) *anim {
	return newAnim(3400*time.Millisecond, func(g *grid, t float64) {
		bar := strings.Repeat("█", 16)
		done := "Report filed to /dev/null.\nZero bureaucracy here."
		layout := bubbleEnvelope(min(g.w-mascot.Width()-1, 44),
			done,
			"Filing incident report\n"+bar,
			"Filing incident report.\n"+bar,
			"Filing incident report..\n"+bar,
			"Filing incident report...\n"+bar,
		)
		if t < 2.1 {
			frac := math.Min(1, t/1.8)
			n := 16
			fill := int(frac * float64(n))
			curBar := strings.Repeat("█", fill) + strings.Repeat("░", n-fill)
			dots := strings.Repeat(".", int(t*3)%4) + strings.Repeat(" ", 3-int(t*3)%4)
			sceneL(g, mascot.Think, int(t*3), "Filing incident report"+dots+"\n"+curBar, layout, p, 0, -1)
			return
		}
		sceneL(g, mascot.Happy, int(t*3), done, layout, p, 0, -1)
	})
}

// danceAnim: DHH dances across the panel with floating notes.
func danceAnim(p theme.Palette, seed int64) *anim {
	moods := []mascot.Mood{mascot.Cheer, mascot.Wave, mascot.Happy, mascot.Cheer}
	notes := []rune{'♪', '♫'}
	return newAnim(4200*time.Millisecond, func(g *grid, t float64) {
		mw, mh := mascot.Width(), mascot.Height()
		span := float64(max(0, g.w-mw))
		x := int(span/2 + span/2*math.Sin(t*1.7))
		y := g.h - mh
		if int(t*4)%2 == 0 && g.h > mh {
			y-- // hop on the beat
		}
		beat := int(t * 2)
		// notes rise from where DHH was, drifting sideways
		cols := rainbow(p)
		for k := 0; k < 14; k++ {
			born := float64(k) * 0.3
			a := t - born
			if a < 0 || a > 1.6 {
				continue
			}
			bx := span/2 + span/2*math.Sin(born*1.7) + float64(mw)/2
			nx := int(bx + math.Sin(a*4+float64(k))*2 + float64(k%3-1)*a*3)
			ny := g.h - mh - int(a*float64(max(g.h, 4))/1.6) + 1
			g.setB(nx, ny, notes[k%2], cols[(k*3+int(seed&7))%len(cols)], true)
		}
		g.mascot(x, y, moods[beat%len(moods)], int(t*6), p)
	})
}

// zzzAnim: DHH naps; z's drift up and grow.
func zzzAnim(p theme.Palette) *anim {
	return newAnim(4*time.Second, func(g *grid, t float64) {
		mw, mh := mascot.Width(), mascot.Height()
		x, y := (g.w-mw)/2, g.h-mh
		g.mascot(x, y, mascot.Sleep, int(t*1.5), p)
		for k := 0; k < 8; k++ {
			a := t - float64(k)*0.55
			if a < 0 || a > 2.2 {
				continue
			}
			zx := x + mw + int(a*3) + int(math.Sin(a*3)*1.5)
			zy := y - 1 - int(a*2.2)
			if y < 2 { // no room above DHH: drift up from his side instead
				zy = y + 2 - int(a*1.4)
			}
			r := 'z'
			if a > 1.1 {
				r = 'Z'
			}
			c := blend(col(p.Blue), col(p.Background), math.Max(0, a-1.4)/1.4)
			g.setB(zx, zy, r, c, a > 1.1)
		}
	})
}

// rainbowAnim: text cycling through the spectrum, with sparkles around it.
func rainbowAnim(msg string, p theme.Palette) *anim {
	cols := textRainbow(p)
	msg = cellSafe(msg)
	return newAnim(3200*time.Millisecond, func(g *grid, t float64) {
		ls := wrapPlain(msg, max(1, g.w-4))
		if len(ls) > g.h {
			ls = ls[:g.h]
		}
		y0 := (g.h - len(ls)) / 2
		minX, maxX := g.w, 0
		for j, l := range ls {
			rs := []rune(l)
			x0 := (g.w - len(rs)) / 2
			minX, maxX = min(minX, x0), max(maxX, x0+len(rs))
			for i, r := range rs {
				c := cols[((i/2+j-int(t*10))%len(cols)+len(cols))%len(cols)]
				g.setB(x0+i, y0+j, safeRune(r), c, true)
			}
		}
		// sparkles twinkle around the text
		for k := 0; k < 10; k++ {
			life := math.Mod(t*1.3+float64(k)*0.37, 1)
			born := int(t*1.3 + float64(k)*0.37)
			r := newRnd(int64(born), uint64(k)+9)
			x := minX - 2 + r.n(maxX-minX+4)
			y := y0 - 1 + r.n(len(ls)+2)
			if y >= y0 && y < y0+len(ls) && x >= minX && x < maxX {
				continue
			}
			gl := []rune{'·', '+', '✦', '+', '·'}[min(4, int(life*5))]
			g.setB(x, y, gl, cols[(k+born)%len(cols)], life > 0.3 && life < 0.7)
		}
	})
}
