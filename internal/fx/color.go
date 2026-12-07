// Package fx is a small terminal effects library: a cell canvas rendered to
// ANSI, palette-driven particle/field effects and block-letter text art.
// It has no bubbletea dependency; callers drive time via Effect.Step.
package fx

import (
	"image/color"
	"math"
	"strings"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// Hex parses "#rrggbb" or "#rgb" into a colour. Invalid input yields nil.
func Hex(s string) color.Color {
	c, ok := parseHex(s)
	if !ok {
		return nil
	}
	return c
}

func parseHex(s string) (color.RGBA, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	h := func(b byte) (uint8, bool) {
		switch {
		case b >= '0' && b <= '9':
			return b - '0', true
		case b >= 'a' && b <= 'f':
			return b - 'a' + 10, true
		case b >= 'A' && b <= 'F':
			return b - 'A' + 10, true
		}
		return 0, false
	}
	var v [6]uint8
	switch len(s) {
	case 6:
		for i := 0; i < 6; i++ {
			d, ok := h(s[i])
			if !ok {
				return color.RGBA{}, false
			}
			v[i] = d
		}
		return color.RGBA{v[0]<<4 | v[1], v[2]<<4 | v[3], v[4]<<4 | v[5], 255}, true
	case 3:
		for i := 0; i < 3; i++ {
			d, ok := h(s[i])
			if !ok {
				return color.RGBA{}, false
			}
			v[i] = d<<4 | d
		}
		return color.RGBA{v[0], v[1], v[2], 255}, true
	}
	return color.RGBA{}, false
}

func toRGBA(c color.Color) color.RGBA {
	if c == nil {
		return color.RGBA{}
	}
	if v, ok := c.(color.RGBA); ok {
		return v
	}
	r, g, b, _ := c.RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}
}

func lerpRGBA(a, b color.RGBA, t float64) color.RGBA {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	l := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 255}
}

// Blend mixes a toward b by t in [0,1]. A nil side yields the other.
func Blend(a, b color.Color, t float64) color.Color {
	switch {
	case a == nil && b == nil:
		return nil
	case a == nil:
		return b
	case b == nil:
		return a
	}
	return lerpRGBA(toRGBA(a), toRGBA(b), t)
}

// Ramp samples a multi-stop gradient at t in [0,1].
func Ramp(stops []color.Color, t float64) color.Color {
	switch len(stops) {
	case 0:
		return nil
	case 1:
		return stops[0]
	}
	t = clamp01(t) * float64(len(stops)-1)
	i := int(t)
	if i >= len(stops)-1 {
		return stops[len(stops)-1]
	}
	return Blend(stops[i], stops[i+1], t-float64(i))
}

// Cycle samples a cyclic gradient (last stop wraps to first) at any t; period 1.
func Cycle(stops []color.Color, t float64) color.Color {
	n := len(stops)
	if n == 0 {
		return nil
	}
	t = t - math.Floor(t)
	t *= float64(n)
	i := int(t) % n
	return Blend(stops[i], stops[(i+1)%n], t-math.Floor(t))
}

func clamp01(t float64) float64 {
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t
}

// Colors is a palette parsed into RGBA values, handy for effects.
type Colors struct {
	Bg, Fg, Dim, Muted, Sel, Accent                 color.RGBA
	Red, Orange, Yellow, Green, Cyan, Blue, Magenta color.RGBA
	Dark                                            bool
}

// PaletteColors parses a theme palette, falling back per key to theme.Fallback.
func PaletteColors(p theme.Palette) Colors {
	f := theme.Fallback
	g := func(v, fb string) color.RGBA {
		if c, ok := parseHex(v); ok {
			return c
		}
		c, _ := parseHex(fb)
		return c
	}
	return Colors{
		Bg: g(p.Background, f.Background), Fg: g(p.Foreground, f.Foreground),
		Dim: g(p.DimForeground, f.DimForeground), Muted: g(p.Muted, f.Muted),
		Sel: g(p.Selection, f.Selection), Accent: g(p.Accent, f.Accent),
		Red: g(p.Red, f.Red), Orange: g(p.Orange, f.Orange), Yellow: g(p.Yellow, f.Yellow),
		Green: g(p.Green, f.Green), Cyan: g(p.Cyan, f.Cyan), Blue: g(p.Blue, f.Blue),
		Magenta: g(p.Magenta, f.Magenta),
		Dark:    p.Dark,
	}
}

// Brights returns the vivid palette colours, for particles.
func (c Colors) Brights() []color.RGBA {
	return []color.RGBA{c.Accent, c.Magenta, c.Blue, c.Cyan, c.Green, c.Yellow, c.Orange, c.Red}
}

// Rainbow returns red→magenta in spectral order.
func (c Colors) Rainbow() []color.Color {
	return []color.Color{c.Red, c.Orange, c.Yellow, c.Green, c.Cyan, c.Blue, c.Magenta}
}

// Fade blends col toward the background by 1-a (a=1 full colour, a=0 invisible).
func (c Colors) Fade(col color.RGBA, a float64) color.RGBA {
	return lerpRGBA(c.Bg, col, a)
}
