package fx

import (
	"image/color"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
	"unsafe"

	"github.com/charmbracelet/x/ansi"
)

// Cell is one terminal cell. R == 0 is empty (rendered as a space).
// nil Fg = terminal default, nil Bg = transparent.
type Cell struct {
	R      rune
	Fg, Bg color.Color
	Bold   bool
}

// Canvas is a W×H grid of cells, row-major.
type Canvas struct {
	W, H  int
	Cells []Cell
	hint  int // last rendered size, to size the next buffer
}

// wideCont marks the right half of a double-width rune.
const wideCont rune = -1

// NewCanvas returns an empty canvas (negative sizes are treated as 0).
func NewCanvas(w, h int) *Canvas {
	w, h = max(w, 0), max(h, 0)
	return &Canvas{W: w, H: h, Cells: make([]Cell, w*h)}
}

// Resize reallocates if the size changed, clearing the canvas.
func (c *Canvas) Resize(w, h int) {
	w, h = max(w, 0), max(h, 0)
	if w == c.W && h == c.H {
		c.Clear()
		return
	}
	c.W, c.H = w, h
	if cap(c.Cells) >= w*h {
		c.Cells = c.Cells[:w*h]
		c.Clear()
	} else {
		c.Cells = make([]Cell, w*h)
	}
}

// Clear empties every cell.
func (c *Canvas) Clear() { clear(c.Cells) }

// ClearRect zeroes every cell in [x, x+w) × [y, y+h), clipped to [0, c.W) × [0, c.H).
func (c *Canvas) ClearRect(x, y, w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	x0, y0 := max(x, 0), max(y, 0)
	x1, y1 := min(x+w, c.W), min(y+h, c.H)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	for yy := y0; yy < y1; yy++ {
		clear(c.Cells[yy*c.W+x0 : yy*c.W+x1])
	}
}

func (c *Canvas) in(x, y int) bool { return x >= 0 && y >= 0 && x < c.W && y < c.H }

// At returns the cell at (x,y), or the zero cell when out of bounds.
func (c *Canvas) At(x, y int) Cell {
	if !c.in(x, y) {
		return Cell{}
	}
	return c.Cells[y*c.W+x]
}

// Set writes a rune and foreground, keeping the cell's background.
func (c *Canvas) Set(x, y int, r rune, fg color.Color) {
	if !c.in(x, y) {
		return
	}
	cl := &c.Cells[y*c.W+x]
	cl.R, cl.Fg, cl.Bold = r, fg, false
	c.fixWidth(x, y)
}

// SetBold is Set with bold on.
func (c *Canvas) SetBold(x, y int, r rune, fg color.Color) {
	c.Set(x, y, r, fg)
	if c.in(x, y) {
		c.Cells[y*c.W+x].Bold = true
	}
}

// SetBg sets only the background of a cell.
func (c *Canvas) SetBg(x, y int, bg color.Color) {
	if c.in(x, y) {
		c.Cells[y*c.W+x].Bg = bg
	}
}

// SetCell replaces a cell.
func (c *Canvas) SetCell(x, y int, cell Cell) {
	if !c.in(x, y) {
		return
	}
	c.Cells[y*c.W+x] = cell
	c.fixWidth(x, y)
}

// fixWidth sanitises the rune at (x,y): control and zero-width runes become
// spaces, wide runes claim the next cell (or become a space at the edge).
func (c *Canvas) fixWidth(x, y int) {
	cl := &c.Cells[y*c.W+x]
	switch runeWidth(cl.R) {
	case 1:
	case 2:
		if x+1 < c.W {
			n := &c.Cells[y*c.W+x+1]
			n.R, n.Fg, n.Bold = wideCont, nil, false
			n.Bg = cl.Bg
		} else {
			cl.R = ' '
		}
	default:
		if cl.R != 0 {
			cl.R = ' '
		}
	}
}

// Text writes plain text at (x,y), clipped to the canvas. Spaces are written.
func (c *Canvas) Text(x, y int, s string, fg color.Color) {
	c.text(x, y, s, fg, false, false)
}

// TextBold writes bold text.
func (c *Canvas) TextBold(x, y int, s string, fg color.Color) {
	c.text(x, y, s, fg, true, false)
}

func (c *Canvas) text(x, y int, s string, fg color.Color, bold, transparent bool) {
	if y < 0 || y >= c.H {
		return
	}
	for _, r := range s {
		if x >= c.W {
			return
		}
		w := runeWidth(r)
		if w == 0 {
			continue
		}
		if !(transparent && r == ' ') && x >= 0 {
			c.Set(x, y, r, fg)
			c.Cells[y*c.W+x].Bold = bold
		}
		x += w
	}
}

// Lines writes a plain multi-line block; spaces are transparent.
func (c *Canvas) Lines(x, y int, lines []string, fg color.Color) {
	for i, l := range lines {
		c.text(x, y+i, l, fg, false, true)
	}
}

// Fill sets the background of every cell in a rect (nil clears it).
func (c *Canvas) Fill(x, y, w, h int, bg color.Color) {
	for yy := max(y, 0); yy < min(y+h, c.H); yy++ {
		for xx := max(x, 0); xx < min(x+w, c.W); xx++ {
			c.Cells[yy*c.W+xx].Bg = bg
		}
	}
}

// FadeToward blends every set colour toward col by t (t=1: fully col).
// Used to dim an effect layer before drawing foreground content over it.
func (c *Canvas) FadeToward(col color.Color, t float64) {
	if t <= 0 {
		return
	}
	k := toRGBA(col)
	for i := range c.Cells {
		cl := &c.Cells[i]
		if cl.Fg != nil {
			cl.Fg = lerpRGBA(toRGBA(cl.Fg), k, t)
		}
		if cl.Bg != nil {
			cl.Bg = lerpRGBA(toRGBA(cl.Bg), k, t)
		}
	}
}

// Draw composites src onto c at (x,y); empty src cells are transparent.
func (c *Canvas) Draw(src *Canvas, x, y int) {
	for sy := 0; sy < src.H; sy++ {
		for sx := 0; sx < src.W; sx++ {
			s := src.Cells[sy*src.W+sx]
			if s.R == 0 && s.Bg == nil {
				continue
			}
			if s.R == wideCont {
				continue
			}
			dx, dy := x+sx, y+sy
			if !c.in(dx, dy) {
				continue
			}
			if s.Bg == nil {
				s.Bg = c.Cells[dy*c.W+dx].Bg
			}
			c.SetCell(dx, dy, s)
		}
	}
}

// Empty reports whether nothing is drawn on the canvas.
func (c *Canvas) Empty() bool {
	for _, cl := range c.Cells {
		if cl.R != 0 || cl.Bg != nil {
			return false
		}
	}
	return true
}

var wideCache sync.Map // rune -> int

func runeWidth(r rune) int {
	switch {
	case r == 0:
		return 0
	case r < 0x20 || r == 0x7f:
		return -1 // control: replace
	case r < 0x300:
		return 1
	case r >= 0x2500 && r <= 0x259f, r >= 0x2800 && r <= 0x28ff:
		return 1
	}
	if v, ok := wideCache.Load(r); ok {
		return v.(int)
	}
	w := ansi.StringWidth(string(r))
	wideCache.Store(r, w)
	return w
}

// style key: bit 24 set = colour present.
type sgr struct {
	fg, bg uint32
	bold   bool
}

func key(c color.Color) uint32 {
	if c == nil {
		return 0
	}
	v := toRGBA(c)
	return 1<<24 | uint32(v.R)<<16 | uint32(v.G)<<8 | uint32(v.B)
}

func appendColor(b []byte, k uint32, base int) []byte {
	if k == 0 {
		return strconv.AppendInt(b, int64(base+1), 10) // 39 / 49
	}
	b = strconv.AppendInt(b, int64(base), 10)
	b = append(b, ";2;"...)
	b = strconv.AppendUint(b, uint64(k>>16&0xff), 10)
	b = append(b, ';')
	b = strconv.AppendUint(b, uint64(k>>8&0xff), 10)
	b = append(b, ';')
	return strconv.AppendUint(b, uint64(k&0xff), 10)
}

// appendSGR emits the minimal escape turning style cur into next.
func appendSGR(b []byte, cur, next sgr) []byte {
	b = append(b, "\x1b["...)
	sep := false
	add := func() {
		if sep {
			b = append(b, ';')
		}
		sep = true
	}
	if cur.bold != next.bold {
		add()
		if next.bold {
			b = append(b, '1')
		} else {
			b = append(b, "22"...)
		}
	}
	if cur.fg != next.fg {
		add()
		b = appendColor(b, next.fg, 38)
	}
	if cur.bg != next.bg {
		add()
		b = appendColor(b, next.bg, 48)
	}
	return append(b, 'm')
}

// String renders exactly H lines of exactly W cells, runs of identical style
// coalesced into one SGR sequence; every non-default line ends with a reset.
func (c *Canvas) String() string {
	if c.H == 0 {
		return ""
	}
	b := make([]byte, 0, max(c.hint+c.hint/8, c.W*c.H*4+c.H*8))
	for y := 0; y < c.H; y++ {
		if y > 0 {
			b = append(b, '\n')
		}
		b = c.appendRow(b, y)
	}
	c.hint = len(b)
	return unsafe.String(unsafe.SliceData(b), len(b))
}

// Row renders a single line.
func (c *Canvas) Row(y int) string {
	if y < 0 || y >= c.H {
		return ""
	}
	return string(c.appendRow(nil, y))
}

func (c *Canvas) appendRow(b []byte, y int) []byte {
	var cur sgr
	row := c.Cells[y*c.W : (y+1)*c.W]
	for x := 0; x < len(row); x++ {
		cl := row[x]
		r := cl.R
		switch {
		case r == 0:
			r = ' '
		case r == wideCont:
			r = ' ' // orphaned right half
		case r >= 0x300 && runeWidth(r) == 2:
			if x+1 < len(row) && row[x+1].R == wideCont {
				x++ // emit wide rune, skip its continuation
			} else {
				r = ' '
			}
		}
		next := sgr{fg: key(cl.Fg), bg: key(cl.Bg), bold: cl.Bold}
		if r == ' ' && next.bg == cur.bg {
			// invisible glyph: keep whatever fg/bold is active
			next.fg, next.bold = cur.fg, cur.bold
		}
		if next != cur {
			if next == (sgr{}) {
				b = append(b, "\x1b[0m"...)
			} else {
				b = appendSGR(b, cur, next)
			}
			cur = next
		}
		b = utf8.AppendRune(b, r)
	}
	if cur != (sgr{}) {
		b = append(b, "\x1b[0m"...)
	}
	return b
}

// Overlay composites the non-empty cells of c over a pre-rendered styled
// frame (e.g. a full UI View) and returns the result. base lines are padded
// or clipped to c.W; the result has exactly c.H lines. Untouched spans keep
// their original styling. Use for bursts (confetti, fireworks) over a screen.
func Overlay(base string, c *Canvas) string {
	lines := strings.Split(base, "\n")
	out := make([]string, c.H)
	for y := 0; y < c.H; y++ {
		l := ""
		if y < len(lines) {
			l = lines[y]
		}
		lw := ansi.StringWidth(l)
		if lw > c.W {
			l = ansi.Truncate(l, c.W, "")
			lw = ansi.StringWidth(l)
		}
		if lw < c.W {
			l += strings.Repeat(" ", c.W-lw)
		}
		row := c.Cells[y*c.W : (y+1)*c.W]
		var b []byte
		x := 0
		for x < c.W {
			if row[x].R == 0 && row[x].Bg == nil {
				s := x
				for x < c.W && row[x].R == 0 && row[x].Bg == nil {
					x++
				}
				b = append(b, ansi.Cut(l, s, x)...)
				b = append(b, "\x1b[0m"...)
				continue
			}
			s := x
			for x < c.W && !(row[x].R == 0 && row[x].Bg == nil) {
				x++
			}
			// render the run through a temporary one-row canvas
			// (a wide rune cut at the run edge degrades to a space)
			seg := Canvas{W: x - s, H: 1, Cells: row[s:x]}
			b = append(b, "\x1b[0m"...)
			b = seg.appendRow(b, 0)
		}
		out[y] = string(b)
	}
	return strings.Join(out, "\n")
}
