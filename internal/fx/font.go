package fx

import (
	"strings"
	"unicode"
)

// Block font: each glyph is a 5-row bitmap of full blocks; a double-line
// drop shadow (╗ ║ ╝ ╚ ═ ╔) is derived from the bitmap, giving 6 rows.
var glyphBits = map[rune][]string{
	'A': {
		".####.",
		"##..##",
		"######",
		"##..##",
		"##..##"},
	'B': {
		"#####.",
		"##..##",
		"#####.",
		"##..##",
		"#####."},
	'C': {
		".#####",
		"##....",
		"##....",
		"##....",
		".#####"},
	'D': {
		"#####.",
		"##..##",
		"##..##",
		"##..##",
		"#####."},
	'E': {
		"######",
		"##....",
		"#####.",
		"##....",
		"######"},
	'F': {
		"######",
		"##....",
		"#####.",
		"##....",
		"##...."},
	'G': {
		".######",
		"##.....",
		"##..###",
		"##...##",
		".#####."},
	'H': {
		"##..##",
		"##..##",
		"######",
		"##..##",
		"##..##"},
	'I': {
		"##",
		"##",
		"##",
		"##",
		"##"},
	'J': {
		"....##",
		"....##",
		"....##",
		"##..##",
		".####."},
	'K': {
		"##..##",
		"##.##.",
		"####..",
		"##.##.",
		"##..##"},
	'L': {
		"##....",
		"##....",
		"##....",
		"##....",
		"######"},
	'M': {
		"###....###",
		"####..####",
		"##.####.##",
		"##..##..##",
		"##......##"},
	'N': {
		"###...##",
		"####..##",
		"##.##.##",
		"##..####",
		"##...###"},
	'O': {
		".######.",
		"##....##",
		"##....##",
		"##....##",
		".######."},
	'P': {
		"######.",
		"##...##",
		"######.",
		"##.....",
		"##....."},
	'Q': {
		".######.",
		"##....##",
		"##....##",
		"##...##.",
		".####.##"},
	'R': {
		"######.",
		"##...##",
		"######.",
		"##..##.",
		"##...##"},
	'S': {
		".######",
		"##.....",
		".#####.",
		".....##",
		"######."},
	'T': {
		"########",
		"...##...",
		"...##...",
		"...##...",
		"...##..."},
	'U': {
		"##....##",
		"##....##",
		"##....##",
		"##....##",
		".######."},
	'V': {
		"##....##",
		"##....##",
		"##....##",
		".##..##.",
		"..####.."},
	'W': {
		"##......##",
		"##......##",
		"##..##..##",
		"##.####.##",
		".###..###."},
	'X': {
		"##....##",
		".##..##.",
		"..####..",
		".##..##.",
		"##....##"},
	'Y': {
		"##....##",
		".##..##.",
		"..####..",
		"...##...",
		"...##..."},
	'Z': {
		"#######",
		"....##.",
		"...##..",
		"..##...",
		"#######"},
	'0': {
		".#####.",
		"##..###",
		"##.#.##",
		"###..##",
		".#####."},
	'1': {
		".##",
		"###",
		".##",
		".##",
		".##"},
	'2': {
		"######.",
		".....##",
		".#####.",
		"##.....",
		"#######"},
	'3': {
		"######.",
		".....##",
		".#####.",
		".....##",
		"######."},
	'4': {
		"##...##",
		"##...##",
		"#######",
		".....##",
		".....##"},
	'5': {
		"#######",
		"##.....",
		"######.",
		".....##",
		"######."},
	'6': {
		".#####.",
		"##.....",
		"######.",
		"##...##",
		".#####."},
	'7': {
		"#######",
		"....##.",
		"...##..",
		"..##...",
		"..##..."},
	'8': {
		".#####.",
		"##...##",
		".#####.",
		"##...##",
		".#####."},
	'9': {
		".#####.",
		"##...##",
		".######",
		".....##",
		".#####."},
	' ': {
		"...",
		"...",
		"...",
		"...",
		"..."},
	'.': {
		"..",
		"..",
		"..",
		"..",
		"##"},
	'!': {
		"##",
		"##",
		"##",
		"..",
		"##"},
	'?': {
		"######.",
		".....##",
		"..####.",
		".......",
		"..##..."},
	'-': {
		".....",
		".....",
		"#####",
		".....",
		"....."},
	'+': {
		"......",
		"..##..",
		"######",
		"..##..",
		"......"},
	':': {
		"..",
		"##",
		"..",
		"##",
		".."},
	';': {
		"..",
		"##",
		"..",
		"##",
		"#."},
	'/': {
		"....##",
		"...##.",
		"..##..",
		".##...",
		"##...."},
}

// BigRows is the height of BigText output.
const BigRows = 6

var (
	glyphs  = buildGlyphs(1)
	glyphs2 = buildGlyphs(2)
)

func buildGlyphs(k int) map[rune][]string {
	m := make(map[rune][]string, len(glyphBits))
	for r, bits := range glyphBits {
		m[r] = shadow(scaleBits(bits, k))
	}
	return m
}

func scaleBits(bits []string, k int) []string {
	if k <= 1 {
		return bits
	}
	var out []string
	for _, row := range bits {
		var b strings.Builder
		for i := 0; i < len(row); i++ {
			b.WriteString(strings.Repeat(string(row[i]), k))
		}
		for j := 0; j < k; j++ {
			out = append(out, b.String())
		}
	}
	return out
}

// shadow renders a 5-row bitmap into 6 rows: █ for fill plus a box-drawing
// drop shadow one column right / one row down.
func shadow(bits []string) []string {
	h, w := len(bits), len(bits[0])
	H, W := h+1, w+1
	fill := func(x, y int) bool {
		return x >= 0 && y >= 0 && y < h && x < w && bits[y][x] == '#'
	}
	sh := make([][]bool, H)
	for y := range sh {
		sh[y] = make([]bool, W)
		for x := range sh[y] {
			sh[y][x] = !fill(x, y) && (fill(x-1, y) || fill(x, y-1) || fill(x-1, y-1))
		}
	}
	// A shadow cell under a fill runs horizontally, one right of a fill runs
	// vertically; a diagonal-only cell is a corner and joins both ways.
	hcap := func(x, y int) bool {
		return x >= 0 && y >= 0 && y < H && x < W && sh[y][x] && (fill(x, y-1) || !fill(x-1, y))
	}
	vcap := func(x, y int) bool {
		return x >= 0 && y >= 0 && y < H && x < W && sh[y][x] && (fill(x-1, y) || !fill(x, y-1))
	}
	const (
		up = 1 << iota
		down
		left
		right
	)
	box := map[int]rune{
		up | down: '║', left | right: '═', up: '║', down: '║', left: '═', right: '═',
		down | right: '╔', down | left: '╗', up | right: '╚', up | left: '╝',
		up | down | right: '╠', up | down | left: '╣', left | right | down: '╦', left | right | up: '╩',
		up | down | left | right: '╬',
	}
	// pass 1: connections between compatible neighbouring shadow cells
	d := make([][]int, H)
	for y := 0; y < H; y++ {
		d[y] = make([]int, W)
		for x := 0; x < W; x++ {
			if !sh[y][x] {
				continue
			}
			if vcap(x, y) && vcap(x, y-1) {
				d[y][x] |= up
			}
			if vcap(x, y) && vcap(x, y+1) {
				d[y][x] |= down
			}
			if hcap(x, y) && hcap(x-1, y) {
				d[y][x] |= left
			}
			if hcap(x, y) && hcap(x+1, y) {
				d[y][x] |= right
			}
		}
	}
	// pass 2: break T-junctions into corners (cut the edge on both ends)
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			switch d[y][x] {
			case up | down | left, up | down | left | right:
				d[y][x] &^= down
				if y+1 < H {
					d[y+1][x] &^= up
				}
			case up | down | right:
				d[y][x] &^= up
				if y > 0 {
					d[y-1][x] &^= down
				}
			case left | right | down:
				d[y][x] &^= right
				if x+1 < W {
					d[y][x+1] &^= left
				}
			case left | right | up:
				d[y][x] &^= left
				if x > 0 {
					d[y][x-1] &^= right
				}
			}
		}
	}
	// pass 3: open line ends bend into the adjacent fill
	out := make([]string, H)
	for y := 0; y < H; y++ {
		var b strings.Builder
		for x := 0; x < W; x++ {
			if fill(x, y) {
				b.WriteRune('█')
				continue
			}
			if !sh[y][x] {
				b.WriteByte(' ')
				continue
			}
			c := d[y][x]
			switch c {
			case right: // left end of a horizontal run
				if fill(x, y+1) && fill(x-1, y) {
					c |= down
				} else if fill(x, y-1) {
					c |= up
				}
			case left: // right end
				if fill(x+1, y) {
					c |= right
				} else if fill(x, y+1) {
					c |= down
				} else if fill(x, y-1) {
					c |= up
				}
			case down: // top end of a vertical run
				if fill(x, y-1) && fill(x+1, y) {
					c |= right
				} else if fill(x-1, y) {
					c |= left
				} else if fill(x+1, y) {
					c |= right
				}
			case up: // bottom end
				if fill(x, y+1) {
					c |= down
				} else if fill(x-1, y) {
					c |= left
				} else if fill(x+1, y) {
					c |= right
				}
			case 0:
				switch {
				case fill(x-1, y) && fill(x, y+1):
					c = down | left
				case fill(x, y-1) && fill(x+1, y):
					c = up | right
				case fill(x-1, y):
					c = up | down
				default:
					c = left | right
				}
			}
			r, ok := box[c]
			if !ok {
				r = '═'
			}
			b.WriteRune(r)
		}
		out[y] = b.String()
	}
	return out
}

// BigText renders s in the 6-row block font (case-insensitive).
// Unknown runes are skipped. Returns BigRows plain lines of equal width.
func BigText(s string) []string { return BigTextScale(s, 1) }

// BigWidth is the cell width of BigText(s).
func BigWidth(s string) int { return BigWidthScale(s, 1) }

func glyphSet(scale int) map[rune][]string {
	if scale >= 2 {
		return glyphs2
	}
	return glyphs
}

// BigTextScale renders at 1× (6 rows) or 2× (11 rows: doubled strokes, same
// thin shadow) for very large screens.
func BigTextScale(s string, scale int) []string {
	g := glyphSet(scale)
	n := len(g['A'])
	rows := make([]strings.Builder, n)
	for _, r := range strings.ToUpper(s) {
		gl, ok := g[unicode.ToUpper(r)]
		if !ok {
			continue
		}
		for i := range rows {
			rows[i].WriteString(gl[i])
		}
	}
	out := make([]string, n)
	for i := range rows {
		out[i] = rows[i].String()
	}
	return out
}

// BigWidthScale is the cell width of BigTextScale(s, scale).
func BigWidthScale(s string, scale int) int {
	g := glyphSet(scale)
	n := 0
	for _, r := range strings.ToUpper(s) {
		if gl, ok := g[unicode.ToUpper(r)]; ok {
			n += len([]rune(gl[0]))
		}
	}
	return n
}
