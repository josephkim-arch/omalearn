// Package mascot draws Oma, omalearn's mascot: a small boxy terminal
// creature with a screen for a face, an antenna with a status LED and two
// tiny feet. All art is plain box/block drawing; colours come from the palette.
package mascot

import (
	"image/color"
	"math"
	"strings"

	"charm.land/lipgloss/v2"

	"omalearn/internal/theme"
)

type Mood int

const (
	Idle Mood = iota
	Happy
	Cheer
	Think
	Oops
	Sleep
	Wow
	Wave
)

// Moods lists every mood, for tests and previews.
var Moods = []Mood{Idle, Happy, Cheer, Think, Oops, Sleep, Wow, Wave}

func (m Mood) String() string {
	switch m {
	case Happy:
		return "happy"
	case Cheer:
		return "cheer"
	case Think:
		return "think"
	case Oops:
		return "oops"
	case Sleep:
		return "sleep"
	case Wow:
		return "wow"
	case Wave:
		return "wave"
	}
	return "idle"
}

const (
	artW = 13
	artH = 5
)

// Width is the fixed width of every Art frame, in cells.
func Width() int { return artW }

// Height is the fixed height of every Art frame, in lines.
func Height() int { return artH }

// Layout (columns 0-12): body spans columns 2-10, the screen interior 3-9 on
// row 2, the antenna LED sits at column 6 on row 0, legs at 4 and 8.
//
//	      ●
//	  ╭───┴───╮
//	  │ ◕ ‿ ◕ │
//	  ╰─┬───┬─╯
//	   ▀▀   ▀▀

const (
	top    = "  ╭───┴───╮  "
	bottom = "  ╰─┬───┬─╯  "
	feet   = "   ▀▀   ▀▀   "
	hop    = "    ╹   ╹    "
)

// frame builds one 5-line frame: antenna row, face (7 cells between the
// borders), and per-side decorations for rows 1-3 (2 cells each).
func frame(ant, face string, l, r [3]string, foot string) []string {
	pad := func(s string) string {
		for n := len([]rune(s)); n < 2; n++ {
			s += " "
		}
		return s
	}
	rows := []string{top, "  │" + face + "│  ", bottom}
	out := []string{ant}
	for i, row := range rows {
		rr := []rune(row)
		lr, rgt := []rune(pad(l[i])), []rune(pad(r[i]))
		copy(rr[0:2], lr)
		copy(rr[11:13], rgt)
		out = append(out, string(rr))
	}
	return append(out, foot)
}

var none = [3]string{}

// antenna rows
const (
	antUp    = "      ●      "
	antLeanR = "      ╱●     "
	antLeanL = "     ●╲      "
)

var frames = map[Mood][][]string{
	Idle: {
		frame(antUp, " ◕ ‿ ◕ ", none, none, feet),
		frame(antLeanR, " ◕ ‿ ◕ ", none, none, feet),
		frame(antUp, " ◕ ‿ ◕ ", none, none, feet),
		frame(antUp, " ─ ‿ ─ ", none, none, feet),
	},
	Happy: {
		frame(antUp, " ^ ‿ ^ ", none, none, feet),
		frame(antLeanL, " ^ ◡ ^ ", none, none, hop),
		frame(antUp, " ^ ‿ ^ ", none, none, feet),
		frame(antLeanR, " ^ ◡ ^ ", none, none, hop),
	},
	Cheer: {
		frame(" ✦    ●    + ", " ^ ▽ ^ ", [3]string{" ╲", "", ""}, [3]string{"╱ ", "", ""}, hop),
		frame(" ·    ●   ✦  ", " ^ ◡ ^ ", [3]string{"", "─╴", ""}, [3]string{"", "╶─", ""}, feet),
		frame("  +   ●     ✦", " ^ ▽ ^ ", [3]string{" ╲", "", ""}, [3]string{"╱ ", "", ""}, hop),
		frame("✦     ●   ·  ", " ^ ◡ ^ ", [3]string{"*", "─╴", ""}, [3]string{"", "╶─", " *"}, feet),
	},
	Think: {
		frame("      ●  ·   ", " ◔ _ ◔ ", none, none, feet),
		frame("      ●  · ° ", " ◔ _ ◔ ", none, none, feet),
		frame("      ●  · °?", " ◔ _ ◔ ", none, none, feet),
		frame("      ●  · °?", " ─ _ ─ ", none, none, feet),
	},
	Oops: {
		frame(antUp, " > ~ < ", none, [3]string{"'", "", ""}, feet),
		frame(antLeanL, " > ~ < ", none, [3]string{"", "'", ""}, feet),
		frame(antUp, " > ~ < ", none, [3]string{"", "", ","}, feet),
		frame(antLeanR, " ◉ ~ ◉ ", none, none, feet),
	},
	Sleep: {
		frame("      ●      ", " ─ ‿ ─ ", none, [3]string{"z", "", ""}, feet),
		frame("      ●   Z  ", " ─ ‿ ─ ", none, [3]string{"z", "", ""}, feet),
		frame("      ●   Z z", " ─ o ─ ", none, [3]string{"", "", ""}, feet),
	},
	Wow: {
		frame("      ●  !   ", " ◉ o ◉ ", none, none, feet),
		frame("      ●   ! ", " ◎ O ◎ ", none, none, hop),
		frame("      ●  !   ", " ◉ O ◉ ", none, none, feet),
	},
	Wave: {
		frame(antUp, " ◕ ‿ ◕ ", none, [3]string{"╱)", "", ""}, feet),
		frame(antLeanR, " ◕ ◡ ◕ ", none, [3]string{"│", "", ""}, feet),
		frame(antUp, " ◕ ‿ ◕ ", none, [3]string{"╱)", "", ""}, feet),
		frame(antLeanL, " ◕ ◡ ◕ ", none, [3]string{"╲", "", ""}, feet),
	},
}

func init() {
	// Normalise every row to exactly artW runes (pads or trims short/long rows).
	for m, fs := range frames {
		for i, f := range fs {
			for j, row := range f {
				r := []rune(row)
				if len(r) > artW {
					r = r[:artW]
				}
				for len(r) < artW {
					r = append(r, ' ')
				}
				fs[i][j] = string(r)
			}
		}
		frames[m] = fs
	}
}

func get(m Mood, f int) []string {
	fs, ok := frames[m]
	if !ok {
		fs = frames[Idle]
	}
	f %= len(fs)
	if f < 0 {
		f += len(fs)
	}
	return fs[f]
}

// Frames returns how many distinct frames a mood has.
func Frames(m Mood) int {
	if fs, ok := frames[m]; ok {
		return len(fs)
	}
	return len(frames[Idle])
}

// Art returns a plain frame: exactly Height() lines of exactly Width() cells.
// Any frame number is valid (it wraps); unknown moods draw Idle.
func Art(m Mood, frame int) []string {
	return append([]string(nil), get(m, frame)...)
}

// Glyph is one coloured cell of the mascot. Nil Bg = transparent.
type Glyph struct {
	R      rune
	Fg, Bg color.Color
	Bold   bool
}

func faceColor(m Mood, p theme.Palette) string {
	switch m {
	case Happy, Cheer:
		return p.Green
	case Oops:
		return p.Red
	case Think:
		return p.Yellow
	case Wow:
		return p.Cyan
	}
	return p.Foreground
}

// ledColor is the antenna LED's colour: the mood's hue, readable on the
// background; dimmed (Subtle) while asleep.
func ledColor(m Mood, p theme.Palette) string {
	switch m {
	case Happy, Cheer:
		return ink(p, p.Green)
	case Oops:
		return ink(p, p.Red)
	case Sleep:
		return p.Subtle()
	case Wow, Think:
		return ink(p, p.Yellow)
	}
	return ink(p, p.Magenta)
}

// ink is a palette hue pulled to theme.MinColor against the background:
// Oma's small marks (LED, sparks, z's, tears) are single cells and vanish
// below that on several Omarchy themes.
func ink(p theme.Palette, hex string) string { return p.Readable(hex, theme.MinColor) }

func isBox(r rune) bool { return r >= 0x2500 && r <= 0x259F }

// Glyphs returns a frame as coloured cells (Height() rows × Width() cols).
func Glyphs(m Mood, frame int, p theme.Palette) [][]Glyph {
	c := lipgloss.Color
	body, face, led := c(p.Accent), c(faceColor(m, p)), c(ledColor(m, p))
	screen := c(p.LightBg)
	switch m {
	case Idle, Wave:
	case Sleep: // dimmed, but still readable on the screen (Muted often isn't)
		face = mix(face, screen, 0.4)
	default: // keep the mood's hue, borrow contrast from the foreground
		face = mix(face, c(p.Foreground), 0.3)
	}
	face = legible(face, screen, c(p.Foreground))
	sparks := []color.Color{c(ink(p, p.Yellow)), c(ink(p, p.Magenta)), c(ink(p, p.Cyan))}
	zs, tears, marks, dim := c(ink(p, p.Blue)), c(ink(p, p.Cyan)), c(ink(p, p.Yellow)), c(p.Subtle())
	var out [][]Glyph
	for y, row := range get(m, frame) {
		var g []Glyph
		for x, r := range []rune(row) {
			cell := Glyph{R: r}
			switch {
			case y == 2 && x >= 3 && x <= 9:
				cell.Fg, cell.Bg, cell.Bold = face, screen, true
			case r == '●':
				cell.Fg, cell.Bold = led, true
			case isBox(r):
				cell.Fg = body
			case r == 'z' || r == 'Z':
				cell.Fg = zs
			case r == '\'' || r == ',':
				cell.Fg, cell.Bold = tears, true
			case r == '?' || r == '!':
				cell.Fg, cell.Bold = marks, true
			case r == '·' || r == '°' || r == ')': // thought dots, waving hand
				cell.Fg = dim
			case r != ' ':
				cell.Fg, cell.Bold = sparks[(x+y+frame%3+3)%len(sparks)], true
			}
			g = append(g, cell)
		}
		out = append(out, g)
	}
	return out
}

// renderGlyphs styles a row of cells, merging runs with equal style.
func renderGlyphs(row []Glyph) string {
	var b strings.Builder
	var run []rune
	var cur Glyph
	flush := func() {
		if len(run) == 0 {
			return
		}
		st := lipgloss.NewStyle()
		if cur.Fg != nil {
			st = st.Foreground(cur.Fg)
		}
		if cur.Bg != nil {
			st = st.Background(cur.Bg)
		}
		if cur.Bold {
			st = st.Bold(true)
		}
		if cur.Fg == nil && cur.Bg == nil && !cur.Bold {
			b.WriteString(string(run))
		} else {
			b.WriteString(st.Render(string(run)))
		}
		run = run[:0]
	}
	for _, g := range row {
		if g.Fg != cur.Fg || g.Bg != cur.Bg || g.Bold != cur.Bold {
			flush()
			cur = g
			cur.R = 0
		}
		run = append(run, g.R)
	}
	flush()
	return b.String()
}

// Render returns the frame styled with the palette, Height() lines joined by "\n".
func Render(m Mood, frame int, p theme.Palette) string {
	var lines []string
	for _, row := range Glyphs(m, frame, p) {
		lines = append(lines, renderGlyphs(row))
	}
	return strings.Join(lines, "\n")
}

// legible pulls the face colour toward fg (10% steps) until it has
// faceContrast against the screen, or as much as fg itself has.
func legible(face, screen, fg color.Color) color.Color {
	c := face
	for i := 1; i <= 10 && contrast(c, screen) < faceContrast; i++ {
		c = mix(face, fg, float64(i)/10)
	}
	return c
}

// faceContrast is the least contrast of Oma's face against its screen.
const faceContrast = 3.0

// contrast is the WCAG contrast ratio of two colours.
func contrast(a, b color.Color) float64 {
	l := func(c color.Color) float64 {
		r, g, bl, _ := c.RGBA()
		f := func(v uint32) float64 {
			x := float64(v) / 65535
			if x <= 0.03928 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*f(r) + 0.7152*f(g) + 0.0722*f(bl)
	}
	la, lb := l(a), l(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

// mix blends a toward b by t (0..1).
func mix(a, b color.Color, t float64) color.Color {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	l := func(x, y uint32) uint8 { return uint8((float64(x)*(1-t) + float64(y)*t) / 257) }
	return color.RGBA{l(ar, br), l(ag, bg), l(ab, bb), 255}
}
