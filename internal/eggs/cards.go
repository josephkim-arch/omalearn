package eggs

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

func fg(hex string, bold bool, s string) string { return fgc(col(hex), bold, s) }

func fgc(c color.Color, bold bool, s string) string {
	st := lipgloss.NewStyle().Foreground(c)
	if bold {
		st = st.Bold(true)
	}
	return st.Render(s)
}

// styledLines colours each plain line (truncated to w) with colour(i).
func styledLines(ls []string, w int, colour func(i int) color.Color) string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = fgc(colour(i), false, ansi.Truncate(l, max(w, 1), ""))
	}
	return strings.Join(out, "\n")
}

// wrapPlain word-wraps (hard-wrapping long words) to w cells.
func wrapPlain(s string, w int) []string {
	return strings.Split(ansi.Wrap(s, max(w, 1), ""), "\n")
}

// fortuneCard is a fortune-cookie slip: a dashed frame with the tip inside.
func fortuneCard(tip string, w int, p theme.Palette) string {
	cw := min(max(w, 20), 56)
	inner := cw - 4
	border := lipgloss.NewStyle().Foreground(ink(p, p.Yellow))
	title := " fortune cookie "
	top := "╭" + title + strings.Repeat("┄", max(0, cw-2-ansi.StringWidth(title))) + "╮"
	foot := " lucky numbers: 0 22 127 "
	if ansi.StringWidth(foot) > cw-2 {
		foot = ""
	}
	bot := "╰" + strings.Repeat("┄", max(0, cw-2-ansi.StringWidth(foot))) + foot + "╯"
	var out []string
	out = append(out, border.Render(ansi.Truncate(top, cw, "")))
	body := append([]string{""}, wrapPlain(tip, inner)...)
	body = append(body, "")
	for _, l := range body {
		pad := inner - ansi.StringWidth(l)
		out = append(out, border.Render("┆")+" "+fg(p.Foreground, false, l)+strings.Repeat(" ", max(0, pad))+" "+border.Render("┆"))
	}
	bl := []rune(bot)
	if len(foot) > 0 {
		// the numbers are secondary text inside the yellow frame
		k := len(bl) - 1 - len([]rune(foot))
		out = append(out, border.Render(string(bl[:k]))+fgc(soft(p), false, foot)+border.Render("╯"))
	} else {
		out = append(out, border.Render(bot))
	}
	return strings.Join(out, "\n")
}

// fetchCard is a fastfetch-style card with DHH as the logo.
func fetchCard(info [][2]string, w int, p theme.Palette) string {
	keyW := 9
	key := ink(p, p.Accent)
	head := fgc(key, true, "learner") + fg(p.Foreground, false, "@") + fgc(key, true, "omalearn")
	rows := []string{head, fgc(faint(p), false, strings.Repeat("─", 16))}
	for _, kv := range info {
		rows = append(rows, fgc(key, true, padRight(kv[0], keyW))+fg(p.Foreground, false, kv[1]))
	}
	var sw strings.Builder
	for _, c := range rainbow(p) {
		sw.WriteString(lipgloss.NewStyle().Foreground(c).Render("███"))
	}
	rows = append(rows, "", sw.String())

	logoW := mascot.Width() + 2
	var logo []string
	if w >= logoW+30 {
		logo = strings.Split(mascot.Render(mascot.Happy, 0, p), "\n")
	}
	n := len(rows)
	if len(logo) > n {
		n = len(logo)
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		r := ""
		if i < len(rows) {
			r = rows[i]
		}
		left := ""
		if logo != nil {
			left = strings.Repeat(" ", logoW)
			if i < len(logo) {
				left = logo[i] + "  "
			}
		}
		out[i] = ansi.Truncate(left+r, max(w, 1), "…")
	}
	return strings.Join(out, "\n")
}

// rainbowText colours text diagonally through the palette spectrum. Runes
// are made one cell wide BEFORE wrapping, so lines stay within w.
func rainbowText(s string, w int, p theme.Palette) string {
	cols := textRainbow(p)
	ls := wrapPlain(cellSafe(s), w)
	out := make([]string, len(ls))
	for y, l := range ls {
		var b strings.Builder
		x := 0
		for _, r := range l {
			b.WriteString(lipgloss.NewStyle().Foreground(cols[(x/2+y)%len(cols)]).Bold(true).Render(string(r)))
			x++
		}
		out[y] = b.String()
	}
	return strings.Join(out, "\n")
}
