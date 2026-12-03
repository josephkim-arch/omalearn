package mascot

import (
	"image/color"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"omalearn/internal/theme"
)

// Clean strips ANSI sequences and control characters (tabs become spaces).
func Clean(s string) string {
	s = ansi.Strip(s)
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
}

// wrapText wraps text to at most w cells per line (words first, then hard).
func wrapText(text string, w int) []string {
	w = max(1, w)
	var out []string
	for _, para := range strings.Split(Clean(text), "\n") {
		para = strings.TrimRight(para, " ")
		if para == "" {
			out = append(out, "")
			continue
		}
		out = append(out, strings.Split(ansi.Wrap(para, w, ""), "\n")...)
	}
	for len(out) > 1 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		out = []string{""}
	}
	for i, l := range out {
		out[i] = ansi.Truncate(strings.TrimRight(l, " "), w, "")
	}
	return out
}

// BubbleLines returns the plain bubble: a rounded box around the wrapped
// text, with a tail ("◂") in column 0 on the first text row pointing left at
// the speaker. Every line has the same width, at most max(maxW, 6).
func BubbleLines(text string, maxW int) []string { return bubble(text, maxW, false, nil) }

// Bubble renders BubbleLines styled: muted border, accent tail, foreground text.
func Bubble(text string, maxW int, p theme.Palette) string {
	return strings.Join(bubble(text, maxW, false, &p), "\n")
}

// tailCol is the column of the downward tail in a stacked bubble: right
// above the antenna LED of art drawn at the same x.
const tailCol = 6

// bubble builds a speech bubble, plain (p == nil) or styled. side: tail "◂"
// in column 0 of the first text row (width <= max(maxW, 6)). down: no tail
// column, a "▾" in the bottom border at tailCol (width <= max(maxW, 9)).
func bubble(text string, maxW int, down bool, p *theme.Palette) []string {
	lead := 1 // tail column
	if down {
		lead = 0
	}
	inner := max(1, maxW-lead-4) // [tail] border space ... space border
	lines := wrapText(text, inner)
	tw := 0
	for _, l := range lines {
		tw = max(tw, ansi.StringWidth(l))
	}
	tw = max(tw, 1)
	if down {
		tw = max(tw, tailCol-1) // bottom border must reach the tail
	}
	border, tail, fg := id, id, id
	if p != nil {
		border = render(lipgloss.NewStyle().Foreground(BorderColor(*p)))
		tail = render(lipgloss.NewStyle().Foreground(TailColor(*p)).Bold(true))
		fg = render(lipgloss.NewStyle().Foreground(lipgloss.Color(p.Foreground)))
	}
	pre := ""
	if !down {
		pre = " "
	}
	out := []string{pre + border("╭"+strings.Repeat("─", tw+2)+"╮")}
	for i, l := range lines {
		t := pre
		if !down && i == 0 {
			t = tail("◂")
		}
		out = append(out, t+border("│")+" "+fg(l)+strings.Repeat(" ", tw-ansi.StringWidth(l))+" "+border("│"))
	}
	if down {
		rest := tw + 2 - tailCol // cells after the tail, before "╯"
		return append(out, border("╰"+strings.Repeat("─", tailCol-1))+tail("▾")+border(strings.Repeat("─", rest)+"╯"))
	}
	return append(out, " "+border("╰"+strings.Repeat("─", tw+2)+"╯"))
}

func id(s string) string { return s }

// BorderColor is the speech bubble's frame colour: halfway between foreground
// and background, so it stays visible where Muted fades out (several Omarchy
// themes put Muted below 1.5:1 contrast).
func BorderColor(p theme.Palette) color.Color {
	return mix(lipgloss.Color(p.Foreground), lipgloss.Color(p.Background), 0.55)
}

// TailColor is the speech bubble tail's colour: the accent, pulled to
// theme.MinColor against the background (a few themes' accents are fainter).
func TailColor(p theme.Palette) color.Color {
	return lipgloss.Color(p.Readable(p.Accent, theme.MinColor))
}

func render(st lipgloss.Style) func(string) string {
	return func(s string) string {
		if s == "" {
			return s
		}
		return st.Render(s)
	}
}

// minSide is the narrowest bubble worth drawing beside the mascot; with less
// room Say stacks the bubble above it.
const minSide = 18

// Say draws the mascot with a speech bubble to its right, the tail pointing
// at its face. When maxW leaves less than 18 cells beside the mascot, the
// bubble goes above it instead, its tail pointing down at the antenna. All
// lines have equal width, at most max(maxW, Width()).
func Say(m Mood, frame int, text string, maxW int, p theme.Palette) string {
	return strings.Join(say(strings.Split(Render(m, frame, p), "\n"), text, maxW, &p), "\n")
}

// SayPlain is Say without colour (for plain-text contexts); trailing spaces
// are trimmed.
func SayPlain(m Mood, frame int, text string, maxW int) string {
	out := say(Art(m, frame), text, maxW, nil)
	for i := range out {
		out[i] = strings.TrimRight(out[i], " ")
	}
	return strings.Join(out, "\n")
}

func say(art []string, text string, maxW int, p *theme.Palette) []string {
	if maxW-artW-1 < minSide {
		bub := bubble(text, max(maxW, artW), true, p)
		w := max(artW, ansi.StringWidth(bub[0]))
		var out []string
		for _, l := range append(bub, art...) {
			out = append(out, l+strings.Repeat(" ", w-ansi.StringWidth(l)))
		}
		return out
	}
	bub := bubble(text, maxW-artW-1, false, p)
	bw := ansi.StringWidth(bub[0])
	h := max(artH, len(bub)+1)
	out := make([]string, h)
	for y := range h {
		a := strings.Repeat(" ", artW)
		if y < len(art) {
			a = art[y]
		}
		b := strings.Repeat(" ", bw)
		if y >= 1 && y-1 < len(bub) {
			b = bub[y-1]
		}
		out[y] = a + " " + b
	}
	return out
}
