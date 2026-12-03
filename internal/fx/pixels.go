package fx

import (
	"image/color"
	"math"
)

// HalfBuf is a pixel buffer at 1×2 sub-cell resolution, drawn with ▀/▄ so
// each cell shows two vertically stacked pixels. Each pixel has a colour and
// an intensity a in [0,1]; Draw fades colours toward bg by intensity.
type HalfBuf struct {
	W, H int // in pixels (H = 2 × canvas rows)
	col  []color.RGBA
	a    []float32
}

func NewHalfBuf(cols, rows int) *HalfBuf {
	b := &HalfBuf{}
	b.Resize(cols, rows)
	return b
}

// Resize to cols×(2·rows) pixels and clear.
func (b *HalfBuf) Resize(cols, rows int) {
	b.W, b.H = max(cols, 0), max(rows, 0)*2
	n := b.W * b.H
	if cap(b.a) >= n {
		b.a, b.col = b.a[:n], b.col[:n]
		b.Clear()
		return
	}
	b.a, b.col = make([]float32, n), make([]color.RGBA, n)
}

func (b *HalfBuf) Clear() { clear(b.a) }

// Plot sets pixel (x,y) if a exceeds its current intensity.
func (b *HalfBuf) Plot(x, y int, col color.RGBA, a float64) {
	if x < 0 || y < 0 || x >= b.W || y >= b.H || a <= 0 {
		return
	}
	i := y*b.W + x
	if float32(a) > b.a[i] {
		b.a[i], b.col[i] = float32(min(a, 1)), col
	}
}

// Line plots a line from (x0,y0) to (x1,y1) with intensity fading a0→a1.
func (b *HalfBuf) Line(x0, y0, x1, y1 float64, col color.RGBA, a0, a1 float64) {
	n := int(math.Max(math.Abs(x1-x0), math.Abs(y1-y0))) + 1
	if n > 4*(b.W+b.H) {
		n = 4 * (b.W + b.H)
	}
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(max(n, 1))
		b.Plot(int(math.Floor(x0+(x1-x0)*t)), int(math.Floor(y0+(y1-y0)*t)), col, a0+(a1-a0)*t)
	}
}

// Draw renders lit pixels onto c (top-left at cell 0,0); unlit halves stay
// transparent. bg is the colour intensities fade toward.
func (b *HalfBuf) Draw(c *Canvas, bg color.RGBA) {
	const eps = 0.02
	for y := 0; y < c.H && 2*y+1 < b.H; y++ {
		for x := 0; x < c.W && x < b.W; x++ {
			ti, bi := 2*y*b.W+x, (2*y+1)*b.W+x
			ta, ba := b.a[ti], b.a[bi]
			if ta < eps && ba < eps {
				continue
			}
			cl := &c.Cells[y*c.W+x]
			switch {
			case ta >= eps && ba >= eps:
				cl.R = '▀'
				cl.Fg = lerpRGBA(bg, b.col[ti], float64(ta))
				cl.Bg = lerpRGBA(bg, b.col[bi], float64(ba))
			case ta >= eps:
				cl.R = '▀'
				cl.Fg = lerpRGBA(bg, b.col[ti], float64(ta))
			default:
				cl.R = '▄'
				cl.Fg = lerpRGBA(bg, b.col[bi], float64(ba))
			}
			cl.Bold = false
		}
	}
}

// DotBuf is a braille pixel buffer: 2×4 dots per cell. A cell takes the
// colour of its brightest dot; dots below the threshold are off.
type DotBuf struct {
	W, H int // in dots
	col  []color.RGBA
	a    []float32
}

func NewDotBuf(cols, rows int) *DotBuf {
	b := &DotBuf{}
	b.Resize(cols, rows)
	return b
}

func (b *DotBuf) Resize(cols, rows int) {
	b.W, b.H = max(cols, 0)*2, max(rows, 0)*4
	n := b.W * b.H
	if cap(b.a) >= n {
		b.a, b.col = b.a[:n], b.col[:n]
		b.Clear()
		return
	}
	b.a, b.col = make([]float32, n), make([]color.RGBA, n)
}

func (b *DotBuf) Clear() { clear(b.a) }

func (b *DotBuf) Plot(x, y int, col color.RGBA, a float64) {
	if x < 0 || y < 0 || x >= b.W || y >= b.H || a <= 0 {
		return
	}
	i := y*b.W + x
	if float32(a) > b.a[i] {
		b.a[i], b.col[i] = float32(min(a, 1)), col
	}
}

func (b *DotBuf) Line(x0, y0, x1, y1 float64, col color.RGBA, a0, a1 float64) {
	n := int(math.Max(math.Abs(x1-x0), math.Abs(y1-y0))) + 1
	if n > 4*(b.W+b.H) {
		n = 4 * (b.W + b.H)
	}
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(max(n, 1))
		b.Plot(int(math.Floor(x0+(x1-x0)*t)), int(math.Floor(y0+(y1-y0)*t)), col, a0+(a1-a0)*t)
	}
}

var brailleBit = [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// Draw renders lit dots onto c as braille glyphs (foreground only).
func (b *DotBuf) Draw(c *Canvas, bg color.RGBA) {
	const eps = 0.04
	for cy := 0; cy < c.H && cy*4+3 < b.H; cy++ {
		for cx := 0; cx < c.W && cx*2+1 < b.W; cx++ {
			var bits rune
			var best float32
			var bc color.RGBA
			for dy := 0; dy < 4; dy++ {
				row := (cy*4 + dy) * b.W
				for dx := 0; dx < 2; dx++ {
					i := row + cx*2 + dx
					if a := b.a[i]; a >= eps {
						bits |= brailleBit[dy][dx]
						if a > best {
							best, bc = a, b.col[i]
						}
					}
				}
			}
			if bits == 0 {
				continue
			}
			cl := &c.Cells[cy*c.W+cx]
			cl.R = 0x2800 + bits
			// several lit dots read brighter than one
			cl.Fg = lerpRGBA(bg, bc, math.Min(1, float64(best)*1.1))
			cl.Bold = false
		}
	}
}
