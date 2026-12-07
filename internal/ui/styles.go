package ui

import (
	"image/color"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
	gstyles "charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

type styles struct {
	pal theme.Palette // the theme as loaded (mascot, eggs, games, intro)
	// rpal is pal with every hue (accent, red..magenta, orange) pulled to
	// theme.MinColor on the background: for text the UI paints itself
	// (banners, the logo) through fx.
	rpal                                            theme.Palette
	accent, muted, subtle, rail, fg, sel, panelBg   color.Color
	red, green, yellow, orange, blue, cyan, magenta color.Color
	text, faint, bold, title, key, keyDesc          lipgloss.Style
	ok, bad, warn, info, code, badge, selRow        lipgloss.Style
	pill, hot                                       lipgloss.Style
	proseC                                          *proseCache
}

type proseCache struct {
	screenW int
	m       map[string][]string
}

// ink is the text colour for a surface: the foreground, unless the
// background stands out more against it (themes that select in their
// foreground colour).
func ink(p theme.Palette, surface string) string {
	if theme.Contrast(p.Background, surface) > theme.Contrast(p.Foreground, surface) {
		return p.Background
	}
	return p.Foreground
}

// readableOn pulls hex toward the surface's ink until it reaches
// theme.MinColor on that surface.
func readableOn(p theme.Palette, surface, hex string) string {
	return theme.Palette{Background: surface, Foreground: ink(p, surface)}.Readable(hex, theme.MinColor)
}

// readablePalette is p with every hue readable (theme.MinColor) on the
// background. Muted, selection and the backgrounds stay as they are.
func readablePalette(p theme.Palette) theme.Palette {
	r := func(h string) string { return p.Readable(h, theme.MinColor) }
	p.Accent, p.Red, p.Yellow, p.Orange = r(p.Accent), r(p.Red), r(p.Yellow), r(p.Orange)
	p.Green, p.Cyan, p.Blue, p.Magenta = r(p.Green), r(p.Cyan), r(p.Blue), r(p.Magenta)
	p.DimForeground = r(p.DimForeground)
	return p
}

// newStyles builds every UI style from the palette. Text colours are the
// theme's hues pulled to theme.MinColor (3:1) on the surface they sit on;
// secondary text is Subtle (theme.MinSubtle). Borders and bars keep the raw
// Muted/Selection (decoration).
func newStyles(p theme.Palette) styles {
	c := lipgloss.Color
	rp := readablePalette(p)
	s := styles{pal: p, rpal: rp,
		accent: c(rp.Accent), muted: c(p.Muted), subtle: c(p.Subtle()), rail: mascot.BorderColor(p), fg: c(p.Foreground),
		sel: c(p.Selection), panelBg: c(p.LightBg),
		red: c(rp.Red), green: c(rp.Green), yellow: c(rp.Yellow), orange: c(rp.Orange), blue: c(rp.Blue), cyan: c(rp.Cyan), magenta: c(rp.Magenta),
		proseC: &proseCache{m: map[string][]string{}},
	}
	n := lipgloss.NewStyle
	s.text = n().Foreground(s.fg)
	// faint is readable secondary text (Muted is below 3:1 on most themes);
	// muted stays for borders and other decoration.
	s.faint = n().Foreground(s.subtle)
	s.bold = n().Foreground(s.fg).Bold(true)
	s.title = n().Foreground(s.accent).Bold(true)
	s.key = n().Foreground(s.accent).Bold(true)
	s.keyDesc = n().Foreground(s.subtle)
	s.ok = n().Foreground(s.green).Bold(true)
	s.bad = n().Foreground(s.red).Bold(true)
	s.warn = n().Foreground(s.yellow)
	s.info = n().Foreground(s.blue)
	s.code = n().Foreground(c(readableOn(p, p.LightBg, rp.Accent))).Background(s.panelBg)
	// the badge is the background colour on the accent: the same ratio as
	// accent on background, so >= MinColor too
	s.badge = n().Foreground(c(p.Background)).Background(s.accent).Bold(true).Padding(0, 1)
	s.selRow = n().Foreground(c(readableOn(p, p.Selection, ink(p, p.Selection)))).Background(s.sel)
	s.pill = n().Foreground(c(readableOn(p, p.LightBg, ink(p, p.LightBg)))).Background(s.panelBg).Padding(0, 1)
	s.hot = n().Foreground(s.orange).Bold(true)
	return s
}

func (s styles) input(prompt string) textinput.Model {
	ti := textinput.New()
	ti.Prompt = prompt
	st := textinput.DefaultStyles(s.pal.Dark)
	st.Focused.Prompt = s.title
	st.Focused.Text = s.text
	st.Focused.Placeholder = s.faint
	st.Blurred.Prompt = s.faint
	st.Blurred.Text = s.faint
	st.Blurred.Placeholder = s.faint
	st.Cursor.Color = s.accent
	ti.SetStyles(st)
	return ti
}

func ptr[T any](v T) *T { return &v }

// markdown builds a glamour renderer tinted with the palette; every colour
// in it is readable on the surface it is drawn on (see readableMD).
func (s styles) markdown(width int) *glamour.TermRenderer {
	var cfg ansi.StyleConfig
	if s.pal.Dark {
		cfg = gstyles.DarkStyleConfig
	} else {
		cfg = gstyles.LightStyleConfig
	}
	p := s.pal
	rp := s.rpal
	cfg.Document.BlockPrefix, cfg.Document.BlockSuffix = "", ""
	cfg.Document.Margin = ptr(uint(0))
	cfg.Document.Color = ptr(p.Foreground)
	cfg.Heading.Color = ptr(rp.Accent)
	cfg.H1.Color, cfg.H1.BackgroundColor = ptr(p.Background), ptr(rp.Accent)
	cfg.H2.Color = ptr(rp.Accent)
	cfg.H3.Color = ptr(rp.Blue)
	cfg.Code.Color, cfg.Code.BackgroundColor = ptr(rp.Accent), ptr(p.LightBg)
	cfg.Code.Prefix, cfg.Code.Suffix = "", ""
	cfg.CodeBlock.Margin = ptr(uint(0))
	cfg.CodeBlock.Color = ptr(p.Foreground)
	cfg.Link.Color, cfg.LinkText.Color = ptr(rp.Blue), ptr(rp.Blue)
	cfg.Strong.Color = ptr(p.Foreground)
	// emphasis is italic body text, never dimmer than the text around it
	cfg.Emph.Color = ptr(p.Foreground)
	cfg.BlockQuote.Color = ptr(p.Foreground)
	cfg.Item.Color = ptr(p.Foreground)
	cfg.Enumeration.Color = ptr(rp.Accent)
	cfg.HorizontalRule.Color = ptr(p.Muted)
	if cfg.CodeBlock.Chroma != nil {
		ch := *cfg.CodeBlock.Chroma
		ch.Text.Color = ptr(p.Foreground)
		ch.Comment.Color = ptr(p.Subtle())
		ch.Keyword.Color = ptr(rp.Magenta)
		ch.NameBuiltin.Color = ptr(rp.Accent)
		ch.NameFunction.Color = ptr(rp.Blue)
		ch.LiteralString.Color = ptr(rp.Green)
		ch.LiteralNumber.Color = ptr(rp.Orange)
		ch.Operator.Color = ptr(rp.Cyan)
		ch.Punctuation.Color = ptr(p.Subtle())
		ch.Background.BackgroundColor = ptr(p.LightBg)
		cfg.CodeBlock.Chroma = &ch
	}
	readableMD(reflect.ValueOf(&cfg).Elem(), p, p.Background)
	r, err := glamour.NewTermRenderer(glamour.WithStyles(cfg), glamour.WithWordWrap(width),
		glamour.WithChromaFormatter("terminal16m")) // truecolor: the palette's exact colours
	if err != nil {
		r, _ = glamour.NewTermRenderer(glamour.WithStandardStyle("notty"), glamour.WithWordWrap(width))
	}
	return r
}

var primitiveType = reflect.TypeOf(ansi.StylePrimitive{})

// readableMD walks a glamour style config and makes every text colour
// readable (theme.MinColor) on the surface it is drawn on: its own
// background colour if it sets one, else the enclosing one (code blocks:
// the chroma background). Colours glamour's base styles set that aren't
// "#rrggbb" (256-colour indexes) become the surface's ink; such backgrounds
// are dropped.
func readableMD(v reflect.Value, p theme.Palette, surface string) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			readableMD(v.Elem(), p, surface)
		}
		return
	case reflect.Struct:
	default:
		return
	}
	if v.Type() == primitiveType {
		sp := v.Addr().Interface().(*ansi.StylePrimitive)
		if sp.BackgroundColor != nil {
			if !strings.HasPrefix(*sp.BackgroundColor, "#") {
				sp.BackgroundColor = nil
			} else {
				surface = *sp.BackgroundColor
			}
		}
		if sp.Color != nil {
			sp.Color = ptr(readableOn(p, surface, *sp.Color))
		}
		return
	}
	if ch, ok := v.Addr().Interface().(*ansi.Chroma); ok && ch.Background.BackgroundColor != nil {
		readableMD(reflect.ValueOf(&ch.Background).Elem(), p, surface)
		if ch.Background.BackgroundColor != nil {
			surface = *ch.Background.BackgroundColor
		}
	}
	// embedded/nested styles first take the enclosing primitive's background
	for i := 0; i < v.NumField(); i++ {
		if f := v.Field(i); f.Type() == primitiveType {
			if bg := f.Addr().Interface().(*ansi.StylePrimitive).BackgroundColor; bg != nil && strings.HasPrefix(*bg, "#") {
				surface = *bg
			}
		}
	}
	for i := 0; i < v.NumField(); i++ {
		if f := v.Field(i); f.CanSet() {
			readableMD(f, p, surface)
		}
	}
}

// md renders markdown. Inline code spans are glued (see glue) while glamour
// wraps, so "tail -f" never breaks inside.
func (s styles) md(r *glamour.TermRenderer, src string) string {
	out, err := r.Render(glueCodeSpans(src))
	if err != nil {
		return src
	}
	return unglue.Replace(strings.Trim(out, "\n"))
}

var orderedListRe = regexp.MustCompile(`^\d+\. `)

// isBlockMD reports whether src needs full block markdown rendering (glamour)
// rather than inline line-by-line rendering.
func isBlockMD(src string) bool {
	trimmed := strings.TrimSpace(src)
	if strings.Contains(trimmed, "\n\n") {
		return true
	}
	for _, l := range strings.Split(trimmed, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") ||
			strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") ||
			strings.HasPrefix(t, "> ") || strings.HasPrefix(t, "#") ||
			orderedListRe.MatchString(t) || strings.Contains(t, "](") {
			return true
		}
	}
	return false
}

// prose renders a step's task, note, or explanation: inline markdown through
// s.inline in the tag's base style (so the task can be bold and code spans hug
// their text), anything with blocks through glamour. Cached per style & screen width.
func (a *App) prose(w int, src, tag string) []string {
	w = max(1, w)
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return nil
	}
	if a.sty.proseC == nil {
		a.sty.proseC = &proseCache{m: map[string][]string{}}
	}
	pc := a.sty.proseC
	if pc.screenW != a.w {
		clear(pc.m)
		pc.screenW = a.w
	}
	key := tag + "\x00" + strconv.Itoa(w) + "\x00" + src
	if out, ok := pc.m[key]; ok {
		return out
	}
	var out []string
	if isBlockMD(trimmed) || (tag == "explain" && strings.Contains(trimmed, "\n")) {
		out = lines(a.sty.md(a.renderer(w), src))
	} else {
		base := a.sty.text
		switch tag {
		case "task":
			base = a.sty.bold
		case "explain":
			base = a.sty.text
		}
		for _, l := range strings.Split(trimmed, "\n") {
			if l == "" {
				out = append(out, "")
				continue
			}
			out = append(out, lines(a.sty.inline(l, base, w))...)
		}
	}
	if len(pc.m) > 256 {
		clear(pc.m)
	}
	pc.m[key] = out
	return out
}

// choiceState selects how a numbered quiz choice row is styled.
type choiceState int

const (
	choiceIdle choiceState = iota
	choiceSel
	choiceRight
	choiceWrong
	choiceWrongSel
)

// choiceRow renders one numbered quiz choice (idx is 0-based), wrapped to tw
// cells and hanging-indented so continuation lines align under the choice text.
func choiceRow(s styles, idx int, text string, st choiceState, tw int) string {
	var row string
	switch st {
	case choiceRight:
		row = "    " + s.ok.Render("✓") + "  " + s.inline(text, s.ok, tw)
	case choiceWrongSel:
		row = " " + s.bad.Render("›") + "  " + s.bad.Render("✗") + "  " + s.inline(text, s.faint.Strikethrough(true), tw)
	case choiceWrong:
		row = "    " + s.bad.Render("✗") + "  " + s.inline(text, s.faint.Strikethrough(true), tw)
	case choiceSel:
		row = " " + s.title.Render("›") + " " + s.badge.Render(strconv.Itoa(idx+1)) + " " + s.inline(text, s.bold, tw)
	default:
		row = "    " + s.faint.Render(strconv.Itoa(idx+1)) + "  " + s.inline(text, s.text, tw)
	}
	return indentRest(row, 7)
}

// ── wrapping ────────────────────────────────────────────────────

// While text is wrapped, a hyphen ("(-r)", "read-only") and the space before
// a flag ("tail -f") are swapped for these placeholders, which no wrapper
// breaks at, then restored.
const (
	glueHyphen = "\u2011" // non-breaking hyphen
	glueSpace  = "\ue000" // private use: not a space to the wrappers
)

var unglue = strings.NewReplacer(glueHyphen, "-", glueSpace, " ")

// glue protects s's hyphens and flag spaces from line breaks.
func glue(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, " -", glueSpace+"-"), "-", glueHyphen)
}

// glueCode makes a code span one unbreakable word.
func glueCode(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "-", glueHyphen), " ", glueSpace)
}

// glueCodeSpans glues the inline code spans of markdown (not code blocks).
func glueCodeSpans(src string) string {
	lines := strings.Split(src, "\n")
	fenced := false
	for i, l := range lines {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced || !strings.Contains(l, "`") {
			continue
		}
		var b strings.Builder
		for _, sp := range codeSplit(l) {
			if sp.code {
				b.WriteString(sp.delim + glueCode(sp.text) + sp.delim)
			} else {
				b.WriteString(sp.text)
			}
		}
		lines[i] = b.String()
	}
	return strings.Join(lines, "\n")
}

// wrap word-wraps plain or styled text to width, never at a hyphen or
// before a flag.
// wrapAt is wrap that may also break after any of the breaks characters
// (e.g. "|" between the alternatives of a usage line).
func wrapAt(s string, w int, breaks string) string {
	if w <= 0 {
		return s
	}
	return unglue.Replace(xansi.Wrap(glue(s), w, breaks))
}

// codeLines renders each line as a code span.
func (s styles) codeLines(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = s.code.Render(" " + l + " ")
	}
	return strings.Join(lines, "\n")
}

func wrap(s string, w int) string { return wrapAt(s, w, "") }

// ── inline markdown (quiz choices, one-line summaries) ──────────

type mdSpan struct {
	text         string
	delim        string // a code span's backticks
	code, strong bool
	em           bool
}

// codeSplit splits a line into text and `code` spans (unmatched backticks
// stay text).
func codeSplit(src string) []mdSpan {
	var out []mdSpan
	for len(src) > 0 {
		i := strings.IndexByte(src, '`')
		if i < 0 {
			out = append(out, mdSpan{text: src})
			break
		}
		n := i
		for n < len(src) && src[n] == '`' {
			n++
		}
		delim := src[i:n]
		j := strings.Index(src[n:], delim)
		if j < 0 {
			out = append(out, mdSpan{text: src})
			break
		}
		if i > 0 {
			out = append(out, mdSpan{text: src[:i]})
		}
		code := src[n : n+j]
		if len(code) > 1 && code[0] == ' ' && code[len(code)-1] == ' ' && strings.TrimSpace(code) != "" {
			code = code[1 : len(code)-1]
		}
		out = append(out, mdSpan{text: code, delim: delim, code: true})
		src = src[n+j+len(delim):]
	}
	return out
}

func wordChar(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b >= 0x80
}

// inlineSpans parses one paragraph of inline markdown: `code` verbatim,
// **strong**, *em* and _em_ (underscores only at word edges, so snake_case
// stays). Markers without a partner are plain text ("*.jpg").
func inlineSpans(src string) []mdSpan {
	var out []mdSpan
	strong, em := false, false
	for _, part := range codeSplit(src) {
		if part.code {
			out = append(out, mdSpan{text: part.text, code: true, strong: strong, em: em})
			continue
		}
		t := part.text
		var cur strings.Builder
		flush := func() {
			if cur.Len() > 0 {
				out = append(out, mdSpan{text: cur.String(), strong: strong, em: em})
				cur.Reset()
			}
		}
		for i := 0; i < len(t); {
			c := t[i]
			if c != '*' && c != '_' {
				cur.WriteByte(c)
				i++
				continue
			}
			n := 1
			if c == '*' && i+1 < len(t) && t[i+1] == '*' {
				n = 2
			}
			d := t[i : i+n]
			on := em
			if n == 2 {
				on = strong
			}
			var ok bool
			if on { // closing: after a non-space
				ok = i > 0 && t[i-1] != ' ' && (c == '*' || i+n >= len(t) || !wordChar(t[i+n]))
			} else { // opening: before a non-space, with a closer ahead
				ok = i+n < len(t) && t[i+n] != ' ' && (c == '*' || i == 0 || !wordChar(t[i-1]))
				if ok {
					j := strings.Index(t[i+n:], d)
					ok = j > 0 && t[i+n+j-1] != ' '
				}
			}
			if !ok {
				cur.WriteString(d)
				i += n
				continue
			}
			flush()
			if n == 2 {
				strong = !strong
			} else {
				em = !em
			}
			i += n
		}
		flush()
	}
	return out
}

// plainInline is inline markdown as plain text (markers dropped, code kept).
func plainInline(src string) string {
	var b strings.Builder
	for _, sp := range inlineSpans(src) {
		b.WriteString(sp.text)
	}
	return b.String()
}

// inline renders inline markdown wrapped to w (0 = no wrap): text in base,
// code spans in the code style (keeping base's bold/strikethrough).
func (s styles) inline(src string, base lipgloss.Style, w int) string {
	var b strings.Builder
	for _, sp := range inlineSpans(src) {
		st, txt := base, glue(sp.text)
		if sp.code {
			st, txt = s.code.Inherit(base), glueCode(sp.text)
		}
		if sp.strong {
			st = st.Bold(true)
		}
		if sp.em {
			st = st.Italic(true)
		}
		b.WriteString(st.Render(txt))
	}
	out := b.String()
	if w > 0 {
		out = carrySGR(xansi.Wrap(out, w, ""))
	}
	return unglue.Replace(out)
}

var sgrSeq = regexp.MustCompile("\x1b\\[([0-9;:]*)m")

// carrySGR makes every line of wrapped styled text stand alone: a style
// still open at a line's end is closed there and opened again at the very
// start of the next line (before any indent added later is fine: that
// stays unstyled), so lines drawn one by one keep their style.
func carrySGR(s string) string {
	ls := strings.Split(s, "\n")
	open := ""
	for i, l := range ls {
		cur := open
		for _, m := range sgrSeq.FindAllStringSubmatch(l, -1) {
			switch p := m[1]; {
			case p == "" || p == "0":
				cur = ""
			case strings.HasPrefix(p, "0;"):
				cur = m[0]
			default:
				cur += m[0]
			}
		}
		if cur != "" {
			l += "\x1b[m"
		}
		ls[i], open = open+l, cur
	}
	return strings.Join(ls, "\n")
}

// panel draws a rounded box with an inline title, sized exactly w×h.
func (s styles) panel(title, body string, w, h int, focused bool) string {
	if w < 4 || h < 2 {
		return ""
	}
	bc := s.subtle
	if focused {
		bc = s.accent
	}
	b := lipgloss.NewStyle().Foreground(bc)
	iw := w - 4
	var top string
	if title != "" {
		t := " " + xansi.Truncate(title, iw-2, "…") + " "
		ts := s.faint.Bold(true)
		if focused {
			ts = s.title
		}
		top = b.Render("╭─") + ts.Render(t) + b.Render(strings.Repeat("─", max(0, w-3-lipgloss.Width(t)))+"╮")
	} else {
		top = b.Render("╭" + strings.Repeat("─", w-2) + "╮")
	}
	lines := strings.Split(body, "\n")
	ih := h - 2
	out := []string{top}
	for i := 0; i < ih; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		l = xansi.Truncate(l, iw, "…")
		pad := iw - lipgloss.Width(l)
		out = append(out, b.Render("│")+" "+l+strings.Repeat(" ", max(0, pad))+" "+b.Render("│"))
	}
	out = append(out, b.Render("╰"+strings.Repeat("─", w-2)+"╯"))
	return strings.Join(out, "\n")
}

// keySep separates key hints everywhere, at every width.
const keySep = " · "

// keys renders a footer of key hints: "enter run · esc home".
func (s styles) keys(pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, s.key.Render(pairs[i])+" "+s.keyDesc.Render(pairs[i+1]))
	}
	return strings.Join(parts, s.faint.Render(keySep))
}

// keysFit is keys() of as many leading pairs as fit in w cells.
func (s styles) keysFit(w int, pairs ...string) string {
	for n := len(pairs) &^ 1; n >= 2; n -= 2 {
		if k := s.keys(pairs[:n]...); lipgloss.Width(k) <= w {
			return k
		}
	}
	return ""
}

// keysFitKeepLast is keysFit that never drops the last pair ("esc home"):
// when space runs out, pairs go from just before it.
func (s styles) keysFitKeepLast(w int, pairs ...string) string {
	n := len(pairs) &^ 1
	if n < 2 {
		return ""
	}
	last := pairs[n-2 : n]
	for k := n - 2; k >= 0; k -= 2 {
		p := append(append([]string{}, pairs[:k]...), last...)
		if out := s.keys(p...); lipgloss.Width(out) <= w {
			return out
		}
	}
	return ""
}

// button is an on-card call to action: "<enter> Continue".
func (s styles) button(key, label string) string {
	return s.badge.Render(key) + " " + s.bold.Render(label)
}

// meter is a progress bar that reads without colour: "━" filled in col,
// "─" in s.rail for the rest (stays visible where Muted fades out).
func (s styles) meter(w int, frac float64, col color.Color) string {
	if w <= 0 {
		return ""
	}
	n := max(0, min(w, int(frac*float64(w)+0.5)))
	if frac > 0 && n == 0 {
		n = 1
	}
	if frac < 1 && n == w && w > 1 {
		n = w - 1
	}
	fill := lipgloss.NewStyle().Foreground(col).Render(strings.Repeat("━", n))
	rest := lipgloss.NewStyle().Foreground(s.rail).Render(strings.Repeat("─", w-n))
	return fill + rest
}

// segBar is a progress bar of n segments in at most w cells: done steps a
// green "━", the current one (cur; -1 for none) a bold accent "━", the rest
// a rail "─" (matching meter).
func (s styles) segBar(w, n, cur int, done func(int) bool) string {
	if n <= 0 || w <= 0 {
		return ""
	}
	seg, gap := min(14, (w+1)/n-1), " "
	if seg < 1 {
		seg, gap = 1, ""
	}
	var b strings.Builder
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(gap)
		}
		switch {
		case i == cur:
			b.WriteString(lipgloss.NewStyle().Foreground(s.accent).Bold(true).Render(strings.Repeat("━", seg)))
		case done(i):
			b.WriteString(lipgloss.NewStyle().Foreground(s.green).Render(strings.Repeat("━", seg)))
		default:
			b.WriteString(lipgloss.NewStyle().Foreground(s.rail).Render(strings.Repeat("─", seg)))
		}
	}
	return xansi.Truncate(b.String(), w, "")
}

// boxSet is one line weight of box-drawing characters. Heavy means "the
// question" and nothing else; every other panel is light.
type boxSet struct{ tl, tr, bl, br, h, v, ml, mr string }

var (
	lightBox = boxSet{"╭", "╮", "╰", "╯", "─", "│", "├", "┤"}
	heavyBox = boxSet{"┏", "┓", "┗", "┛", "━", "┃", "┣", "┫"}
)

// edge is one horizontal light edge (see edgeH).
func edge(b lipgloss.Style, w int, l, r, title, label string) string {
	return edgeH(b, w, "─", l, r, title, label)
}

// edgeH is one horizontal edge of a box exactly w wide, drawn with h: corners l and r, a
// title after the left corner and a label before the right one (the label
// goes first when they don't both fit).
func edgeH(b lipgloss.Style, w int, h, l, r, title, label string) string {
	if w < 2 {
		return ""
	}
	pad := func(t string) string {
		if t == "" {
			return ""
		}
		return " " + t + " "
	}
	t, lb := pad(title), pad(label)
	fill := w - 4 - lipgloss.Width(t) - lipgloss.Width(lb)
	if fill < 0 && lb != "" {
		lb = ""
		fill = w - 4 - lipgloss.Width(t)
	}
	if fill < 0 {
		t = xansi.Truncate(t, max(0, w-4), "…")
		fill = w - 4 - lipgloss.Width(t)
	}
	if fill < 0 { // narrower than the corners
		return b.Render(l + strings.Repeat(h, max(0, w-2)) + r)
	}
	lead, tail := h, h
	if t == "" {
		lead = ""
		fill++
	}
	if lb == "" {
		tail = ""
		fill++
	}
	return b.Render(l+lead) + t + b.Render(strings.Repeat(h, fill)) + lb + b.Render(tail+r)
}

// midRoom is the widest label edgeMid can draw beside title: what is right of
// the centred title, less a line cell, the label's two spaces, a line cell and
// the corner.
func midRoom(w int, title string) int {
	tw := lipgloss.Width(title) + 2
	return w - tw - (w-tw)/2 - 5
}

// edgeMid is a light box's top edge with its title centred. The label never
// moves the title: one wider than midRoom is left out.
func edgeMid(b lipgloss.Style, w int, title, label string) string {
	tw := lipgloss.Width(title) + 2
	left := (w - tw) / 2
	if left < 2 {
		return edge(b, w, "╭", "╮", title, "")
	}
	right := w - tw - left - 1
	lb, tail := "", "╮"
	if label != "" && lipgloss.Width(label) <= midRoom(w, title) {
		lb, tail = " "+label+" ", "─╮"
		right -= lipgloss.Width(lb) + 1
	}
	return b.Render("╭"+strings.Repeat("─", left-1)) + " " + title + " " + b.Render(strings.Repeat("─", right)) + lb + b.Render(tail)
}

// boxRow is a line inside a box: text between "│ " and " │", or a divider
// ("├───┤", text is its right label). mark, if set, draws in the left padding
// cell (e.g. a 1-cell cursor bar) without taking inner width. under, on a
// divider row, highlights box-relative columns [under[0], under[1]) with a
// bold accent "━" (active tab underline).
type boxRow struct {
	text  string
	div   bool
	mark  string
	under [2]int
}

// box draws rows in a rounded box exactly w wide, the title in its top
// border and label at the top right; bottom is the bottom border's label.
func (s styles) box(w int, title, label string, rows []boxRow, bottom string, col color.Color) []string {
	return s.boxIn(lightBox, w, title, label, rows, bottom, col)
}

// boxIn is box drawn with the line weight bs.
func (s styles) boxIn(bs boxSet, w int, title, label string, rows []boxRow, bottom string, col color.Color) []string {
	if w < 4 {
		return nil
	}
	b := lipgloss.NewStyle().Foreground(col)
	iw := w - 4
	out := []string{edgeH(b, w, bs.h, bs.tl, bs.tr, title, label)}
	for _, r := range rows {
		if r.div {
			line := edgeH(b, w, bs.h, bs.ml, bs.mr, "", r.text)
			if r.under[1] > r.under[0] {
				u0 := max(1, min(w-1, r.under[0]))
				u1 := max(u0, min(w-1, r.under[1]))
				if u1 > u0 {
					bar := lipgloss.NewStyle().Foreground(s.accent).Bold(true).Render(strings.Repeat("━", u1-u0))
					line = xansi.Cut(line, 0, u0) + bar + xansi.Cut(line, u1, w)
				}
			}
			out = append(out, line)
			continue
		}
		lead := " "
		if r.mark != "" {
			lead = exact(r.mark, 1)
		}
		out = append(out, b.Render(bs.v)+lead+exact(xansi.Truncate(r.text, iw, "…"), iw)+" "+b.Render(bs.v))
	}
	return append(out, edgeH(b, w, bs.h, bs.bl, bs.br, "", bottom))
}

// fitText fits prose in w cells: the longest run of whole sentences that
// fits, if it fills at least 60% of w; else cut at the last space,
// trailing ",;:-–—·(" trimmed, plus "…". A sentence ends at . ! ? followed
// by a space or the end, after a letter, digit, ) " or ' — so "..", "(* ?"
// and "e.g." never count.
var abbrevEnd = regexp.MustCompile(`(?i)(\be\.g|\bi\.e|\betc|\bvs)$`)

func fitText(s string, w int) string {
	s = strings.Join(strings.Fields(s), " ")
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	best := ""
	for i := 1; i < len(s); i++ {
		if c := s[i]; (c != '.' && c != '!' && c != '?') || (i+1 < len(s) && s[i+1] != ' ') {
			continue
		}
		p, _ := utf8.DecodeLastRuneInString(s[:i])
		if !(unicode.IsLetter(p) || unicode.IsDigit(p) || strings.ContainsRune(`)"'`, p)) || abbrevEnd.MatchString(s[:i]) {
			continue
		}
		if lipgloss.Width(s[:i+1]) > w {
			break
		}
		best = s[:i+1]
	}
	if best != "" && lipgloss.Width(best)*10 >= w*6 {
		return best
	}
	cut := xansi.Truncate(s, w-1, "")
	if i := strings.LastIndexByte(cut, ' '); i >= (w-1)/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:-–—·(") + "…"
}

// fitSay is DHH's line in w cells: all of it, else its leading whole
// sentences, else nothing. He never trails off.
func fitSay(say string, w int) string {
	say = strings.Join(strings.Fields(say), " ")
	if lipgloss.Width(say) <= w {
		return say
	}
	best := ""
	for i := 1; i+1 < len(say); i++ {
		if strings.IndexByte(".!?", say[i]) >= 0 && say[i+1] == ' ' && !abbrevEnd.MatchString(say[:i]) {
			if lipgloss.Width(say[:i+1]) > w {
				break
			}
			best = say[:i+1]
		}
	}
	return best
}

// gist is a command description for a list row: all of it, else its leading
// whole statements (up to a "." or ";"), else fitText with its "…".
func gist(desc string, w int) string {
	desc = strings.Join(strings.Fields(desc), " ")
	if lipgloss.Width(desc) <= w {
		return desc
	}
	best := ""
	for i := 8; i+1 < len(desc); i++ {
		if (desc[i] != '.' && desc[i] != ';') || desc[i+1] != ' ' || abbrevEnd.MatchString(desc[:i]) ||
			strings.Count(desc[:i], "(") != strings.Count(desc[:i], ")") {
			continue
		}
		if lipgloss.Width(desc[:i]) > w {
			break
		}
		best = desc[:i]
	}
	if best != "" {
		return best
	}
	return fitText(desc, w)
}

func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = xansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}

// exact pads or truncates a (styled) line to exactly w cells.
func exact(s string, w int) string {
	if w <= 0 {
		return ""
	}
	sw := xansi.StringWidth(s)
	if sw > w {
		s = xansi.Truncate(s, w, "")
		sw = xansi.StringWidth(s)
	}
	return s + strings.Repeat(" ", max(0, w-sw))
}

// normalize makes a frame exactly h lines of exactly w cells.
func normalize(s string, w, h int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	for i, l := range lines {
		lines[i] = exact(l, w)
	}
	return strings.Join(lines, "\n")
}

// clip keeps at most n lines of a block.
func clip(s string, n int) string {
	if n <= 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}
