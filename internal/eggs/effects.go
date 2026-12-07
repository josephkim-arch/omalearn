package eggs

import (
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// ---- sl: DHH rides a little steam train across the panel ----

var loco = []string{
	"     ▐▌        ╭────╮",
	"  ▗▄▄██▄▄▄▄▄▄▄▄┤ ▒▒ │",
	" ▐█ ○ omalearn █    │",
	"◢▄█▄▄▄▄▄▄▄▄▄▄▄▄█▄▄▄▄┤",
	"  (┼)(┼)   (┼)  (┼)  ",
}

var flatcar = []string{
	"═▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄",
	"   (┼)     (┼)  ",
}

func trainAnim(p theme.Palette, seed int64) *anim {
	const dur = 4.8
	locoW := 0
	for _, l := range loco {
		locoW = max(locoW, len([]rune(l)))
	}
	trainW := locoW + len([]rune(flatcar[0]))
	// The boiler is the accent, readable on the background; the label and
	// lamp sit on it badge-style, so they need contrast against the boiler.
	body, cab, glass, wheel, smoke := ink(p, p.Accent), col(p.Magenta), col(p.Cyan), col(p.Subtle()), faint(p)
	label := col(p.Background)
	lamp := col(p.Yellow)
	if contrast(lamp, body) < theme.MinColor {
		lamp = label
	}
	return newAnim(time.Duration(dur*float64(time.Second)), func(g *grid, t float64) {
		base := g.h - 1 // wheel row
		if g.h >= 8 {
			base = g.h - 2
			for x := 0; x < g.w; x++ {
				r := '─'
				if x%4 == 0 {
					r = '┴'
				}
				g.set(x, g.h-1, r, faint(p))
			}
		}
		travel := float64(g.w + trainW + 6)
		pos := func(tt float64) float64 { return float64(g.w) + 1 - travel*tt/dur }
		x0 := int(math.Round(pos(t)))
		spin := '┼'
		if int(t*10)%2 == 1 {
			spin = '╳'
		}
		// smoke: puffs leave the chimney and hang in the air, rising and fading
		for k := 0; ; k++ {
			te := float64(k) * 0.14
			if te > t {
				break
			}
			a := t - te
			if a > 1.4 {
				continue
			}
			px := int(math.Round(pos(te))) + 5 + int(a*3)
			py := base - 5 - int(a*3.2)
			glyphs := []rune{'●', 'O', 'o', '°', '·'}
			r := glyphs[min(len(glyphs)-1, int(a/1.4*float64(len(glyphs))))]
			g.set(px, py, r, blend(smoke, col(p.Background), a/1.8))
			if a > 0.4 {
				g.set(px+1, py, '·', blend(smoke, col(p.Background), a/1.6))
			}
		}
		// locomotive
		ly := base - len(loco) + 1
		for j, l := range loco {
			i := 0
			for _, r := range l {
				x, y := x0+i, ly+j
				i++
				if j == 2 && i-1 >= 3 && i-1 <= 14 {
					g.bg(x, y, body) // solid boiler behind lamp and label
				}
				if r == ' ' {
					continue
				}
				switch {
				case j == len(loco)-1:
					if r == '┼' {
						r = spin
					}
					g.set(x, y, r, wheel)
				case r == '○':
					g.setB(x, y, r, lamp, true)
					g.bg(x, y, body)
				case r == '▒':
					g.set(x, y, r, glass)
				case isBoxRune(r):
					g.set(x, y, r, cab)
				case r >= 'a' && r <= 'z':
					g.setB(x, y, r, label, true)
					g.bg(x, y, body)
				default:
					g.set(x, y, r, body)
				}
			}
		}
		// flatcar with DHH waving from it
		fx := x0 + locoW
		g.mascot(fx+2, base-1-mascot.Height(), mascot.Wave, int(t*4), p)
		for j, l := range flatcar {
			i := 0
			for _, r := range l {
				x, y := fx+i, base-1+j
				i++
				switch {
				case r == ' ':
				case r == '┼':
					g.set(x, y, spin, wheel)
				case j == 1:
					g.set(x, y, r, wheel)
				case r == '═':
					g.set(x, y, r, cab)
				default:
					g.set(x, y, r, body)
				}
			}
		}
	})
}

// ---- matrix: digital rain from ASCII and symbols ----

const rainGlyphs = "01<>{}[]/\\|=+-*:;$#%&~^?!abcdefxz"

func matrixAnim(p theme.Palette, seed int64) *anim {
	green, bright, bgc := col(p.Green), col(p.Foreground), col(p.Background)
	const dur, fadeAt = 4.2, 3.3
	return newAnim(time.Duration(dur*float64(time.Second)), func(g *grid, t float64) {
		fade := math.Max(0, (t-fadeAt)/(dur-fadeAt-0.1)) // 0..1 over the last ~0.8 s
		if fade >= 1 {
			return
		}
		for x := 0; x < g.w; x++ {
			r := newRnd(seed, uint64(x)*7919)
			if r.f() < 0.45 {
				continue
			}
			for drop := 0; drop < 2; drop++ {
				speed := r.rng(7, 22)
				trail := 3 + r.n(9)
				period := float64(g.h + trail + r.n(g.h+4))
				start := r.rng(0, period)
				if drop == 1 {
					start += period / 2
				}
				head := int(math.Mod(start+speed*t, period)) - trail/2
				// stop spawning near the end so the screen drains
				if t > fadeAt && float64(head)-speed*(t-fadeAt) < 0 {
					continue
				}
				for k := 0; k <= trail; k++ {
					y := head - k
					if y < 0 || y >= g.h {
						continue
					}
					gl := rune(rainGlyphs[hash(x, y, int(t*7)+x*3)%uint64(len(rainGlyphs))])
					switch {
					case k == 0:
						g.setB(x, y, gl, blend(bright, bgc, fade), true)
					default:
						g.set(x, y, gl, blend(green, bgc, math.Max(fade, float64(k)/float64(trail+2))))
					}
				}
			}
		}
	})
}

// ---- party: confetti bursts and a cheering DHH ----

var confettiGlyphs = []rune{'■', '▬', '●', '◆', '▲', '~', '*', '+', '✦', '╱', '╲', '▴'}

func partyAnim(p theme.Palette, seed int64) *anim {
	cols := rainbow(p)
	return newAnim(3600*time.Millisecond, func(g *grid, t float64) {
		mw, mh := mascot.Width(), mascot.Height()
		defer func() {
			if g.h >= mh {
				g.mascot((g.w-mw)/2, g.h-mh, mascot.Cheer, int(t*6), p)
			}
		}()
		W, H := float64(g.w), float64(g.h)
		n := min(220, max(50, g.w*g.h/5))
		grav := 2.4 * H
		for i := 0; i < n; i++ {
			r := newRnd(seed, uint64(i)+1)
			var ox, t0, ang float64
			switch i % 3 {
			case 0:
				ox, t0, ang = W/2, 0, r.rng(-math.Pi*0.8, -math.Pi*0.2)
			case 1:
				ox, t0, ang = 0, 0.5, r.rng(-math.Pi*0.45, -math.Pi*0.2)
			default:
				ox, t0, ang = W-1, 0.5, r.rng(-math.Pi*0.8, -math.Pi*0.55)
			}
			a := t - t0 - r.rng(0, 0.15)
			if a < 0 {
				continue
			}
			v := math.Sqrt(2*grav*H) * r.rng(0.6, 1.05)
			vx := math.Cos(ang) * v * (W / H) * 0.55
			vy := math.Sin(ang) * v
			k := 1.6 // horizontal drag
			x := ox + vx*(1-math.Exp(-k*a))/k + math.Sin(a*5+float64(i))*1.2*a
			vyNow := vy + grav*a
			var y float64
			if vyNow < grav*0.35 { // flutter: cap the falling speed
				y = H + vy*a + 0.5*grav*a*a
			} else {
				ta := (grav*0.35 - vy) / grav
				y = H + vy*ta + 0.5*grav*ta*ta + grav*0.35*(a-ta)
			}
			gl := confettiGlyphs[(i+int(a*9))%len(confettiGlyphs)]
			g.setB(int(x), int(y), gl, cols[i%len(cols)], true)
		}
	})
}

// ---- fireworks: shells rise and burst ----

func fireworksAnim(p theme.Palette, seed int64) *anim {
	cols := rainbow(p)
	bgc := col(p.Background)
	const shells, gap, rise, life = 6, 0.5, 0.7, 1.5
	return newAnim(time.Duration((float64(shells-1)*gap+rise+life)*float64(time.Second)), func(g *grid, t float64) {
		W, H := float64(g.w), float64(g.h)
		for s := 0; s < shells; s++ {
			r := newRnd(seed, uint64(s)*104729+3)
			t0 := float64(s) * gap
			cx := r.rng(0.12, 0.88) * W
			cy := r.rng(0.2, 0.45) * H
			c := cols[(s*2+int(seed&7))%len(cols)]
			R := math.Max(1.5, math.Min(W/7, H/2.4)*r.rng(0.85, 1.1)) // radius in rows; x is doubled
			a := t - t0
			switch {
			case a < 0:
			case a < rise:
				f := a / rise
				y := H - (H-cy)*(1-(1-f)*(1-f))
				x := cx + math.Sin(f*7+float64(s))*0.6
				g.setB(int(x), int(y), '╿', col(p.Yellow), true)
				g.set(int(x), int(y)+1, '·', blend(col(p.Yellow), bgc, 0.5))
			case a < rise+life:
				e := a - rise
				f := e / life
				if e < 0.12 {
					g.setB(int(cx), int(cy), '✦', col(p.Foreground), true)
				}
				n := min(28, 10+int(R*3))
				d := R * (1 - math.Exp(-3.2*e))
				drop := 0.18 * H * e * e
				for j := 0; j < n; j++ {
					ang := 2 * math.Pi * (float64(j) + r.rng(-0.2, 0.2)) / float64(n)
					x := cx + math.Cos(ang)*d*2
					y := cy + math.Sin(ang)*d + drop
					if f < 0.45 && R >= 3 { // short trail behind each spark
						g.set(int(cx+math.Cos(ang)*d*1.4), int(cy+math.Sin(ang)*d*0.7+drop), '·', blend(c, bgc, 0.45+f))
					}
					gl := []rune{'✦', '*', '+', '·'}[min(3, int(f*4))]
					if (j+int(e*14))%5 == 0 && f > 0.5 {
						continue // twinkle out
					}
					g.setB(int(x), int(y), gl, blend(c, bgc, math.Max(0, f-0.4)*1.3), f < 0.5)
				}
			}
		}
	})
}

// ---- hack: a very cinematic, very fake hacking session ----

var hackLines = []string{
	"$ ssh root@127.0.0.1 -p 31337   # it's you. you're hacking you.",
	"for node in mainframe.nodes(): node.reticulate(splines=True)",
	"decrypt --cipher=rot26 --twice payload.bin",
	"[ok] firewall politely asked to look away",
	"tracing route: 10.0.0.1 -> 10.0.0.2 -> your living room",
	"sudo make install confidence",
	"while true; do echo 'hacking'; done | grep -c dramatic",
	"compiling hacker voice ............................ done",
	"chmod 777 /etc/plot    # plot holes now world-writable",
	"bypass(proxy=proxy(proxy(proxy())))",
	"git push --force-of-will origin main",
	"0x1F 0x8B 0x08 0x00 0xDE 0xAD 0xBE 0xEF 0xCA 0xFE",
	"[warn] too many green characters, adding more",
	"cat /dev/urandom | enhance | enhance | enhance",
	"nmap --pretend 192.168.0.0/16",
	"injecting packets: ######################## 100%",
	"rerouting power from the coffee machine to the CPU",
	"echo 'I am in' >> ~/.diary",
}

func hackAnim(p theme.Palette, seed int64) *anim {
	green, dim, bgc := col(p.Green), faint(p), col(p.Background)
	stages := []string{"Bypassing firewall", "Rerouting the kernel", "Brute-forcing politely", "Downloading the internet"}
	return newAnim(4800*time.Millisecond, func(g *grid, t float64) {
		// background: code typed at hacker speed, scrolling up
		n := int(t * 260)
		var done []string
		cur := ""
		start := int(seed&0xff) % len(hackLines)
		for k := 0; n > 0; k++ {
			l := hackLines[(start+k)%len(hackLines)]
			if n >= len(l) {
				done = append(done, l)
				n -= len(l)
			} else {
				cur = l[:n]
				n = 0
			}
		}
		shown := append(done, cur)
		if len(shown) > g.h {
			shown = shown[len(shown)-g.h:]
		}
		for j, l := range shown {
			c := blend(green, bgc, 0.45)
			if j == len(shown)-1 {
				c = green
			}
			g.text(0, j, ansi.Truncate(l, g.w, ""), c, false)
		}
		if j := len(shown) - 1; int(t*4)%2 == 0 {
			g.setB(min(g.w-1, len([]rune(shown[j]))), j, '█', green, false)
		}
		// overlay
		bw := min(g.w, 34)
		bx := (g.w - bw) / 2
		if t < 3.6 {
			if g.h < 3 {
				return
			}
			stage := stages[min(len(stages)-1, int(t/0.9))]
			frac := math.Min(1, t/3.4)
			by := (g.h - 3) / 2
			if g.h >= 5 {
				by = (g.h - 5) / 2
				g.box(bx, by, bw, 5, green)
				g.text(bx+2, by+1, ansi.Truncate(stage+"...", bw-4, ""), col(p.Foreground), true)
				by += 3
			} else {
				g.box(bx, by, bw, 3, green)
				by++
			}
			barW := max(1, bw-10)
			fill := int(frac * float64(barW))
			g.text(bx+2, by, strings.Repeat("█", fill), green, false)
			g.text(bx+2+fill, by, strings.Repeat("░", barW-fill), dim, false)
			g.text(bx+3+barW, by, padLeft(itoa(int(frac*100))+"%", 4), col(p.Foreground), true)
			return
		}
		msg := "ACCESS GRANTED"
		on := int(t*5)%2 == 0
		c := ink(p, p.Green)
		if !on {
			c = ink(p, p.Yellow)
		}
		bh := min(5, g.h)
		by := (g.h - bh) / 2
		g.box(bx, by, bw, bh, c)
		g.text(bx+max(1, (bw-len(msg))/2), by+bh/2, ansi.Truncate(msg, max(0, bw-2), ""), c, true)
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func padLeft(s string, n int) string {
	for len(s) < n {
		s = " " + s
	}
	return s
}

// ---- aquarium ----

var fishRight = []string{"><>", "><((°>", "><(((°>", "><>"}
var fishLeft = []string{"<><", "<°))><", "<°)))><", "<><"}

func aquariumAnim(p theme.Palette, seed int64) *anim {
	cols := rainbow(p)
	water, weed, sand := col(p.Cyan), col(p.Green), col(p.Yellow)
	return newAnim(4800*time.Millisecond, func(g *grid, t float64) {
		W, H := g.w, g.h
		// surface
		for x := 0; x < W; x++ {
			r := '~'
			if (x+int(t*5))%5 == 0 {
				r = '^'
			} else if (x+int(t*5))%3 == 0 {
				r = '-'
			}
			g.set(x, 0, r, water)
		}
		floor := H
		if H >= 6 {
			floor = H - 1
			for x := 0; x < W; x++ {
				r := '▁'
				if hash(x, int(seed))%5 == 0 {
					r = '▂'
				}
				g.set(x, floor, r, blend(sand, col(p.Background), 0.3))
			}
		}
		// seaweed
		rw := newRnd(seed, 11)
		for k := 0; k < max(1, W/12); k++ {
			x := rw.n(W)
			hgt := 1 + rw.n(max(1, min(5, H/3)))
			for j := 0; j < hgt; j++ {
				r := '('
				if (j+int(t*3)+k)%2 == 0 {
					r = ')'
				}
				g.set(x, floor-1-j, r, weed)
			}
		}
		// bubbles
		for k := 0; k < max(2, W/10); k++ {
			r := newRnd(seed, uint64(k)+500)
			bx := r.n(W)
			span := float64(max(1, floor-1))
			y := floor - 1 - int(math.Mod(r.rng(0, span)+t*r.rng(2, 5), span))
			gl := 'o'
			if y < floor/2 {
				gl = 'O'
			}
			if y <= 1 {
				gl = '°'
			}
			x := bx + int(math.Sin(t*3+float64(k))*0.8)
			if g.get(x, y) == ' ' {
				g.set(x, y, gl, blend(water, col(p.Background), 0.35))
			}
		}
		// fish
		nf := min(8, max(2, H/2))
		for k := 0; k < nf; k++ {
			r := newRnd(seed, uint64(k)+77)
			right := r.f() < 0.5
			art := fishRight[r.n(len(fishRight))]
			if !right {
				art = fishLeft[r.n(len(fishLeft))]
			}
			aw := len([]rune(art))
			lane := 1
			if floor-2 > 1 { // spread fish over distinct lanes
				lane = 1 + (k*(floor-2)/nf+r.n(2))%(floor-2)
			}
			speed := r.rng(4, 13)
			span := float64(W + aw + 4)
			off := r.rng(0, span)
			x := int(math.Mod(off+speed*t, span)) - aw - 2
			if !right {
				x = W - 1 - x - aw
			}
			y := lane + int(math.Round(math.Sin(t*1.5+float64(k))*0.5))
			c := cols[(k*2+int(seed&7))%len(cols)]
			g.text(x, y, art, c, true)
			for i, ch := range []rune(art) { // keep cells off-screen untouched
				if ch == '°' {
					g.setB(x+i, y, ch, col(p.Foreground), true)
				}
			}
		}
	})
}
