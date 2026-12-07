package fx

import (
	"image/color"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// ColorFunc colours a cell of a w×h block.
type ColorFunc func(x, y int) color.Color

// blockSize returns the cell width (widest line) and height of a plain block.
func blockSize(lines []string) (int, int) {
	w := 0
	for _, l := range lines {
		w = max(w, utf8.RuneCountInString(l))
	}
	return w, len(lines)
}

// Paint draws a plain block at (x,y), colouring each non-space rune with f
// (block-local coordinates). Spaces are transparent.
func (c *Canvas) Paint(x, y int, lines []string, f ColorFunc, bold bool) {
	for j, l := range lines {
		i := 0
		for _, r := range l {
			if r != ' ' {
				c.Set(x+i, y+j, r, f(i, j))
				if bold && c.in(x+i, y+j) {
					c.Cells[(y+j)*c.W+x+i].Bold = true
				}
			}
			i++
		}
	}
}

func paintString(lines []string, f ColorFunc) string {
	w, h := blockSize(lines)
	if h == 0 {
		return ""
	}
	c := NewCanvas(w, h)
	c.Paint(0, 0, lines, f, false)
	out := make([]string, h)
	for y := range out {
		// keep each line's own length (no padding beyond its content)
		n := utf8.RuneCountInString(lines[y])
		row := Canvas{W: n, H: 1, Cells: c.Cells[y*w : y*w+n]}
		out[y] = string(row.appendRow(nil, 0))
	}
	return strings.Join(out, "\n")
}

// GradientFunc is a diagonal gradient from→to across a w×h block.
func GradientFunc(w, h int, from, to color.Color) ColorFunc {
	span := float64(max(w+2*h-3, 1))
	a, b := toRGBA(from), toRGBA(to)
	return func(x, y int) color.Color { return lerpRGBA(a, b, float64(x+2*y)/span) }
}

// Gradient colours a plain block with a diagonal from→to gradient.
func Gradient(lines []string, from, to color.Color) string {
	w, h := blockSize(lines)
	return paintString(lines, GradientFunc(w, h, from, to))
}

// RainbowFunc cycles the spectral palette colours diagonally; phase animates.
func RainbowFunc(w, h int, p theme.Palette, phase float64) ColorFunc {
	stops := PaletteColors(p).Rainbow()
	span := float64(max(w, 12))
	return func(x, y int) color.Color { return Cycle(stops, float64(x+y)/span-phase) }
}

// Rainbow colours a plain block with cycling palette colours.
func Rainbow(lines []string, p theme.Palette, phase float64) string {
	w, h := blockSize(lines)
	return paintString(lines, RainbowFunc(w, h, p, phase))
}

// ShimmerAmount is the band intensity in [0,1] at (x,y) of a w×h block for a
// slanted highlight sweeping left→right as t goes 0→1.
func ShimmerAmount(x, y, w, h int, t float64) float64 {
	bw := math.Max(4, float64(w)/7)
	u := float64(x + y)
	c := -bw + t*(float64(w+h)+2*bw)
	d := math.Abs(u-c) / bw
	if d >= 1 {
		return 0
	}
	s := 1 - d
	return s * s * (3 - 2*s)
}

// ShimmerFunc layers a moving hi band over base colours.
func ShimmerFunc(w, h int, base ColorFunc, hi color.Color, t float64) ColorFunc {
	return func(x, y int) color.Color {
		return Blend(base(x, y), hi, ShimmerAmount(x, y, w, h, t))
	}
}

// Shimmer colours a block base with a bright band sweeping left→right, t in [0,1).
func Shimmer(lines []string, base, hi color.Color, t float64) string {
	w, h := blockSize(lines)
	return paintString(lines, ShimmerFunc(w, h, func(int, int) color.Color { return base }, hi, t))
}

// NoiseGlyphs are width-1 runes used for scrambled text.
var NoiseGlyphs = []rune("!#$%&*+-/0123456789:;<=>?@ABCDEFGHJKLMNPQRSTUVWXYZ[]^_{|}~abdefghkmnpqrstuwxyz▓▒░╱╲╳┼┤├┬┴")

// hash01 is a deterministic pseudo-random value in [0,1) for (a,b).
func hash01(a, b int64) float64 {
	x := uint64(a)*0x9E3779B97F4A7C15 ^ uint64(b)*0xC2B2AE3D27D4EB4F
	x ^= x >> 31
	x *= 0xBF58476D1CE4E5B9
	x ^= x >> 29
	x *= 0x94D049BB133111EB
	x ^= x >> 32
	return float64(x>>11) / float64(1<<53)
}

// NoiseGlyph picks a scramble glyph deterministically from (seed, i).
func NoiseGlyph(seed int64, i int) rune {
	return NoiseGlyphs[int(hash01(seed, int64(i)+7)*float64(len(NoiseGlyphs)))]
}

// RevealAt is the progress at which rune i of n becomes final: roughly
// left→right with jitter, independent of any per-frame seed.
func RevealAt(i, n int) float64 {
	if n <= 1 {
		return 0
	}
	return 0.7*float64(i)/float64(n-1) + 0.3*hash01(int64(i), 0x5eed)
}

// Decode is a "decrypt" reveal of target at progress in [0,1]: revealed runes
// are final, the rest are noise glyphs chosen by seed (vary it per frame for
// flicker). Spaces and newlines are preserved; progress >= 1 returns target.
func Decode(target string, progress float64, seed int64) string {
	if progress >= 1 {
		return target
	}
	n := utf8.RuneCountInString(target)
	var b strings.Builder
	b.Grow(len(target) + n*2)
	i := 0
	for _, r := range target {
		if r == ' ' || r == '\n' || progress >= RevealAt(i, n) || runeWidth(r) != 1 {
			b.WriteRune(r)
		} else {
			b.WriteRune(NoiseGlyph(seed, i))
		}
		i++
	}
	return b.String()
}

// Typewriter returns the first n runes of s.
func Typewriter(s string, n int) string {
	if n <= 0 {
		return ""
	}
	i := 0
	for j := range s {
		if i == n {
			return s[:j]
		}
		i++
	}
	return s
}

// Glitch corrupts roughly amount (0..1) of the non-space runes of s.
func Glitch(s string, amount float64, seed int64) string {
	if amount <= 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	i := 0
	for _, r := range s {
		if r != ' ' && r != '\n' && runeWidth(r) == 1 && hash01(seed, int64(i)) < amount {
			b.WriteRune(NoiseGlyph(seed^0x9e37, i))
		} else {
			b.WriteRune(r)
		}
		i++
	}
	return b.String()
}
