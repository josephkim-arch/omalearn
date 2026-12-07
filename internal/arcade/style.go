package arcade

import (
	"fmt"
	"image/color"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

type sty struct {
	fg, dim, muted, subtle, rail, accent, bg, sel, panel color.Color
	red, green, yellow, orange, cyan, blue, magenta      color.Color
	ink                                                  color.Color   // text on the selection highlight
	onSel                                                theme.Palette // Readable() against the selection
}

// Minimum contrast ratios (WCAG formula): colours against the background,
// text on the selection highlight.
const (
	minColor = theme.MinColor
	minSel   = 3.0
)

func newSty(p theme.Palette) sty {
	c := lipgloss.Color
	// Some palettes pick colours that vanish on their own background: pull
	// those toward the foreground until they are readable. Muted stays as
	// it is for rules and borders; text uses subtle.
	rd := func(hex string) color.Color { return c(p.Readable(hex, minColor)) }
	fg, bg := c(p.Foreground), c(p.Background)
	s := sty{
		fg: fg, dim: c(p.Readable(p.DimForeground, theme.MinSubtle)),
		muted: c(p.Muted), subtle: c(p.Subtle()), rail: blend(fg, bg, 0.55), accent: rd(p.Accent),
		bg: bg, sel: c(p.Selection), panel: c(p.LightBg),
		red: rd(p.Red), green: rd(p.Green), yellow: rd(p.Yellow), orange: rd(p.Orange),
		cyan: rd(p.Cyan), blue: rd(p.Blue), magenta: rd(p.Magenta),
	}
	// Text on the selection highlight: the foreground, unless the background
	// stands out more against it (castle-on-a-lake selects in its foreground
	// colour). onSel pulls other colours toward that ink.
	ink := p.Foreground
	if theme.Contrast(p.Background, p.Selection) > theme.Contrast(p.Foreground, p.Selection) {
		ink = p.Background
	}
	s.ink = c(ink)
	s.onSel = theme.Palette{Background: p.Selection, Foreground: ink}
	return s
}

// selCol is col made readable (minSel) on the selection highlight.
func (s sty) selCol(col color.Color) color.Color {
	return lipgloss.Color(s.onSel.Readable(hexOf(col), minSel))
}

func hexOf(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

func (s sty) c(col color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(col) }
func (s sty) b(col color.Color) lipgloss.Style { return s.c(col).Bold(true) }

// on renders text with the background colour, readable on light and dark themes.
func (s sty) on(bg color.Color) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(s.bg).Background(bg).Bold(true)
}

// button renders a selectable button pill, active (accent badge) or inactive
// (ink on selection surface, guaranteed readable on light and dark themes).
func (s sty) button(label string, active bool) string {
	if active {
		return s.on(s.accent).Render(" ▸ " + label + " ")
	}
	return lipgloss.NewStyle().Foreground(s.ink).Background(s.sel).Render(" " + label + " ")
}

// buttonRow lays out selectable buttons horizontally when they fit in w,
// falling back to stacked rows on very narrow terminals.
func (s sty) buttonRow(w int, labels []string, sel int) []string {
	btns := make([]string, len(labels))
	for i, l := range labels {
		btns[i] = s.button(l, i == sel)
	}
	for _, sep := range []string{"  ", " "} {
		if row := strings.Join(btns, sep); lipgloss.Width(row) <= w {
			return []string{row}
		}
	}
	return btns
}

// keysFit renders key hints joined by " · ", dropping middle hints as needed
// so the last pair (usually esc) survives.
func (s sty) keysFit(w int, pairs ...string) string {
	for {
		if k := s.keysSep(" · ", pairs...); lipgloss.Width(k) <= w || len(pairs) <= 2 {
			return k
		}
		pairs = append(pairs[:len(pairs)-4:len(pairs)-4], pairs[len(pairs)-2:]...)
	}
}

func (s sty) keysSep(sep string, pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, s.b(s.accent).Render(pairs[i])+" "+s.c(s.subtle).Render(pairs[i+1]))
	}
	return strings.Join(parts, s.c(s.subtle).Render(sep))
}

// bar is a thin gauge of width w that reads without colour: "━" filled in col,
// "─" in s.rail for the remainder.
func (s sty) bar(w int, frac float64, col color.Color) string {
	if w <= 0 {
		return ""
	}
	frac = min(max(frac, 0), 1)
	n := int(frac*float64(w) + 0.5)
	return s.c(col).Render(strings.Repeat("━", n)) + s.c(s.rail).Render(strings.Repeat("─", w-n))
}

// meter is a chunky gauge with eighth-block resolution.
func (s sty) meter(w int, frac float64, col color.Color) string {
	if w <= 0 {
		return ""
	}
	frac = min(max(frac, 0), 1)
	eighths := int(frac*float64(w*8) + 0.5)
	full, part := eighths/8, eighths%8
	b := strings.Repeat("█", full)
	rest := w - full
	if part > 0 && rest > 0 {
		b += string([]rune("▏▎▍▌▋▊▉")[part-1])
		rest--
	}
	return s.c(col).Render(b) + s.c(s.sel).Render(strings.Repeat("░", rest))
}

func itoa(n int) string { return strconv.Itoa(n) }

func blend(a, b color.Color, t float64) color.Color {
	t = min(max(t, 0), 1)
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	l := func(x, y uint32) uint8 { return uint8((float64(x>>8)*(1-t) + float64(y>>8)*t) + 0.5) }
	return color.RGBA{l(ar, br), l(ag, bg), l(ab, bb), 255}
}

// frame clamps lines to exactly h lines of exactly w cells.
func frame(lines []string, w, h int) string {
	out := make([]string, h)
	for i := range out {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		out[i] = padTo(l, w)
	}
	return strings.Join(out, "\n")
}

func padTo(l string, w int) string {
	if lipgloss.Width(l) > w {
		l = ansi.Truncate(l, w, "")
	}
	return l + strings.Repeat(" ", max(0, w-lipgloss.Width(l)))
}

// fitLines returns exactly h lines (truncating or padding with blanks).
func fitLines(lines []string, h int) []string {
	if h <= 0 {
		return nil
	}
	if len(lines) > h {
		return lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return lines
}

// spread puts left and right on one line of width w.
func spread(left, right string, w int) string {
	lw, rw := lipgloss.Width(left), lipgloss.Width(right)
	if lw+rw > w {
		if rw >= w {
			return ansi.Truncate(right, w, "")
		}
		left = ansi.Truncate(left, w-rw, "")
		lw = lipgloss.Width(left)
	}
	return left + strings.Repeat(" ", max(0, w-lw-rw)) + right
}

// centerBlock centres a block vertically in w×h and horizontally as one
// column (narrower lines are centred within the widest).
func centerBlock(block []string, w, h int) []string {
	if h <= 0 {
		return nil
	}
	bw := 0
	for _, l := range block {
		bw = max(bw, lipgloss.Width(l))
	}
	left := max(0, (w-bw)/2)
	pad := strings.Repeat(" ", left)
	top := max(0, (h-len(block))/2)
	out := make([]string, 0, h)
	for range top {
		out = append(out, "")
	}
	for _, l := range block {
		if len(out) == h {
			break
		}
		lp := pad
		if lw := lipgloss.Width(l); lw < bw {
			lp += strings.Repeat(" ", (bw-lw)/2)
		}
		out = append(out, lp+l)
	}
	return fitLines(out, h)
}

func wrapLines(s string, w int) []string {
	if w < 4 {
		w = 4
	}
	return strings.Split(ansi.Wrap(s, w, ""), "\n")
}

func gradientRows(rows []string, a, b color.Color) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		t := 0.0
		if len(rows) > 1 {
			t = float64(i) / float64(len(rows)-1)
		}
		out[i] = lipgloss.NewStyle().Foreground(blend(a, b, t)).Bold(true).Render(r)
	}
	return out
}

// sparkle twinkles stars in the blank margins of a centred block.
func sparkle(lines []string, w int, t time.Duration, s sty, seed uint64) {
	cols := []color.Color{s.yellow, s.magenta, s.cyan, s.orange, s.green, s.accent}
	glyphs := []rune("✦✧⋆·+✶")
	frame := uint64(t / (90 * time.Millisecond))
	fade := 1 - float64(t)/float64(celebrate)
	for i, l := range lines {
		lead := len(l) - len(strings.TrimLeft(l, " "))
		lw := lipgloss.Width(l)
		if strings.TrimSpace(ansi.Strip(l)) == "" {
			lead, lw = w, w
		}
		r := rand.New(rand.NewPCG(seed+uint64(i)*7919, frame/3+uint64(i)))
		seg := func(n int) string {
			var b strings.Builder
			for x := 0; x < n; x++ {
				if r.Float64() < 0.07*fade {
					b.WriteString(s.c(cols[r.IntN(len(cols))]).Render(string(glyphs[r.IntN(len(glyphs))])))
				} else {
					b.WriteByte(' ')
				}
			}
			return b.String()
		}
		if lead >= w {
			lines[i] = seg(w)
			continue
		}
		lines[i] = seg(lead) + l[lead:] + seg(max(0, w-lw))
	}
}

// --- block font ------------------------------------------------------------

var font = map[rune][]string{
	'0': {"###", "#.#", "#.#", "#.#", "###"},
	'1': {".#.", "##.", ".#.", ".#.", "###"},
	'2': {"###", "..#", "###", "#..", "###"},
	'3': {"###", "..#", ".##", "..#", "###"},
	'4': {"#.#", "#.#", "###", "..#", "..#"},
	'5': {"###", "#..", "###", "..#", "###"},
	'6': {"###", "#..", "###", "#.#", "###"},
	'7': {"###", "..#", "..#", ".#.", ".#."},
	'8': {"###", "#.#", "###", "#.#", "###"},
	'9': {"###", "#.#", "###", "..#", "###"},
	'A': {".##.", "#..#", "####", "#..#", "#..#"},
	'B': {"###.", "#..#", "###.", "#..#", "###."},
	'C': {".###", "#...", "#...", "#...", ".###"},
	'D': {"###.", "#..#", "#..#", "#..#", "###."},
	'E': {"####", "#...", "###.", "#...", "####"},
	'F': {"####", "#...", "###.", "#...", "#..."},
	'G': {".###", "#...", "#.##", "#..#", ".###"},
	'H': {"#..#", "#..#", "####", "#..#", "#..#"},
	'I': {"###", ".#.", ".#.", ".#.", "###"},
	'K': {"#..#", "#.#.", "##..", "#.#.", "#..#"},
	'L': {"#...", "#...", "#...", "#...", "####"},
	'M': {"#...#", "##.##", "#.#.#", "#...#", "#...#"},
	'N': {"#..#", "##.#", "#.##", "#..#", "#..#"},
	'O': {".##.", "#..#", "#..#", "#..#", ".##."},
	'P': {"###.", "#..#", "###.", "#...", "#..."},
	'R': {"###.", "#..#", "###.", "#.#.", "#..#"},
	'S': {".###", "#...", ".##.", "...#", "###."},
	'T': {"###", ".#.", ".#.", ".#.", ".#."},
	'U': {"#..#", "#..#", "#..#", "#..#", ".##."},
	'W': {"#...#", "#...#", "#.#.#", "##.##", "#...#"},
	'Y': {"#.#", "#.#", ".#.", ".#.", ".#."},
	'Z': {"####", "...#", ".##.", "#...", "####"},
	'!': {"#", "#", "#", ".", "#"},
	' ': {"..", "..", "..", "..", ".."},
}

// bigText renders s in a 5-row block font, two cells per pixel. Unknown
// runes are skipped.
func bigText(s string) []string {
	rows := make([]string, 5)
	first := true
	for _, r := range s {
		g, ok := font[r]
		if !ok {
			continue
		}
		for i := range rows {
			if !first {
				rows[i] += " "
			}
			rows[i] += strings.NewReplacer("#", "██", ".", "  ").Replace(g[i])
		}
		first = false
	}
	return rows
}

func bigWidth(s string) int {
	n, first := 0, true
	for _, r := range s {
		g, ok := font[r]
		if !ok {
			continue
		}
		if !first {
			n++
		}
		n += 2 * len(g[0])
		first = false
	}
	return n
}

// settleNear is settle, but bottom follows content after at most gap blank
// lines when there is room, so the eye doesn't travel on tall terminals.
func settleNear(content, bottom []string, h, gap int) []string {
	group := len(content) + gap + len(bottom)
	if h <= 0 || group >= h {
		return settle(content, bottom, h)
	}
	out := make([]string, 0, h)
	for range (h - group) / 3 {
		out = append(out, "")
	}
	out = append(out, content...)
	for range gap {
		out = append(out, "")
	}
	out = append(out, bottom...)
	return fitLines(out, h)
}

// settle lays out an h-line area: content sits a third of the way down the
// free space, bottom is pinned to the last lines. Content is cut first.
func settle(content, bottom []string, h int) []string {
	if h <= 0 {
		return nil
	}
	if len(bottom) > h {
		bottom = bottom[len(bottom)-h:]
	}
	room := h - len(bottom)
	if len(content) > room {
		content = content[:room]
	}
	out := make([]string, 0, h)
	for range (room - len(content)) / 3 {
		out = append(out, "")
	}
	out = append(out, content...)
	for len(out) < room {
		out = append(out, "")
	}
	return append(out, bottom...)
}
