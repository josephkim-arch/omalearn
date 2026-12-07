package mascot

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// emojiProne lists runes with the Unicode Emoji property that some terminals
// draw as wide colour emoji. None may appear in art.
func emojiProne(r rune) bool {
	switch r {
	case 0x25AA, 0x25AB, 0x25B6, 0x25C0, 0x2B05, 0x2B06, 0x2B07, 0x2B1B, 0x2B1C, 0x2B50, 0x2B55,
		0x2665, 0x2666, 0x2660, 0x2663, 0x2728, 0x2733, 0x2734, 0x2744, 0x2747, 0x2764, 0x203C, 0x2049:
		return true
	}
	return (r >= 0x25FB && r <= 0x25FE) || (r >= 0x2600 && r <= 0x26FF) || r >= 0x1F000
}

func checkGlyphs(t *testing.T, where, s string) {
	t.Helper()
	for _, r := range ansi.Strip(s) {
		if r == '\n' {
			continue
		}
		if emojiProne(r) || ansi.StringWidth(string(r)) != 1 {
			t.Errorf("%s: rune %q (U+%04X) is not a safe 1-cell glyph", where, r, r)
		}
	}
}

func TestArtShape(t *testing.T) {
	p := theme.Fallback
	for _, m := range append(Moods, Mood(99), Mood(-3)) {
		for f := -5; f < 9; f++ {
			art := Art(m, f)
			if len(art) != Height() {
				t.Fatalf("%v/%d: %d lines, want %d", m, f, len(art), Height())
			}
			for i, l := range art {
				if w := ansi.StringWidth(l); w != Width() {
					t.Errorf("%v/%d line %d: width %d, want %d: %q", m, f, i, w, Width(), l)
				}
				checkGlyphs(t, fmt.Sprintf("%v/%d", m, f), l)
			}
			r := strings.Split(Render(m, f, p), "\n")
			if len(r) != Height() {
				t.Fatalf("render %v/%d: %d lines", m, f, len(r))
			}
			for i, l := range r {
				if w := ansi.StringWidth(l); w != Width() {
					t.Errorf("render %v/%d line %d: width %d", m, f, i, w)
				}
			}
		}
	}
	if Width() != 28 || Height() != 14 {
		t.Fatalf("art size %dx%d out of spec", Width(), Height())
	}
}

func TestFramesAnimate(t *testing.T) {
	for _, m := range Moods {
		n := Frames(m)
		if n < 2 || n > 4 {
			t.Errorf("%v: %d frames, want 2-4", m, n)
		}
		seen := map[string]bool{}
		for f := 0; f < n; f++ {
			seen[strings.Join(Art(m, f), "\n")] = true
		}
		if len(seen) < 2 {
			t.Errorf("%v: frames don't differ", m)
		}
	}
}

func TestHomeFrames(t *testing.T) {
	n := HomeFrames()
	if n < 5 {
		t.Fatalf("HomeFrames() = %d, want at least 5 subtle poses", n)
	}
	baseBot := Art(Wave, 0)[Height()-1]
	pals := installedPalettes(t)
	seen := map[string]bool{}
	for f := -1; f <= n; f++ {
		art := HomeArt(f)
		if len(art) != Height() {
			t.Fatalf("home pose %d: %d lines, want %d", f, len(art), Height())
		}
		if art[Height()-1] != baseBot {
			t.Errorf("home pose %d: bottom row shifted off crewneck anchor", f)
		}
		for i, l := range art {
			if w := ansi.StringWidth(l); w != Width() {
				t.Errorf("home pose %d line %d: width %d, want %d", f, i, w, Width())
			}
			checkGlyphs(t, fmt.Sprintf("home/%d", f), l)
		}
		r := HomeRender(f, theme.Fallback)
		if f >= 0 && f < n {
			seen[r] = true
		}
		for _, p := range pals {
			bg := lipglossColor(p.Background)
			s := HomeFace(f, p)
			if got, w := ansi.Strip(s), HomeFacePlain(f); got != w || ansi.StringWidth(got) != 5 {
				t.Fatalf("home face %d: %q, want %q (5 cells)", f, got, w)
			}
			checkGlyphs(t, fmt.Sprintf("homeface/%d", f), s)
			for _, c := range parseSGR(s) {
				if c.bg != nil {
					t.Errorf("%s home face %d: paints a background", p.Name, f)
				}
				if c.fg == nil || contrastRatio(c.fg, bg) < floor(p) {
					t.Errorf("%s home face %d %q: low contrast", p.Name, f, c.r)
				}
			}
		}
	}
	if len(seen) != n {
		t.Errorf("home poses: %d distinct renders, want %d", len(seen), n)
	}
}

func TestBubble(t *testing.T) {
	p := theme.Fallback
	cases := []struct {
		text string
		maxW int
	}{
		{"hello", 40},
		{"", 40},
		{"a much longer sentence that certainly needs to wrap over several lines of text", 24},
		{"Supercalifragilisticexpialidocious-unbreakable-word-here", 12},
		{"line one\nline two\n\nline four", 30},
		{"tiny", 1},
		{"tiny", -10},
		{"\x1b[31mred\x1b[0m and\ttabs\x07 bell", 30},
		{"日本語のテキストも折り返す", 14},
	}
	for _, c := range cases {
		plain := BubbleLines(c.text, c.maxW)
		styled := strings.Split(Bubble(c.text, c.maxW, p), "\n")
		if len(plain) != len(styled) || len(plain) < 3 {
			t.Fatalf("%q: plain %d lines, styled %d", c.text, len(plain), len(styled))
		}
		w0 := ansi.StringWidth(plain[0])
		limit := max(c.maxW, 6)
		for i := range plain {
			if w := ansi.StringWidth(plain[i]); w != w0 || w > limit {
				t.Errorf("%q maxW=%d line %d: width %d (first %d, limit %d): %q", c.text, c.maxW, i, w, w0, limit, plain[i])
			}
			if w := ansi.StringWidth(styled[i]); w != w0 {
				t.Errorf("%q styled line %d: width %d, want %d", c.text, i, w, w0)
			}
			if strings.ContainsAny(ansi.Strip(styled[i]), "\x1b\x07\t") {
				t.Errorf("control chars leaked: %q", styled[i])
			}
		}
		if !strings.HasPrefix(plain[1], "◂") {
			t.Errorf("tail missing: %q", plain[1])
		}
	}
	if got := BubbleLines("hello world", 40); len(got) != 3 {
		t.Errorf("short text should be one row: %q", got)
	}
}

func TestBubbleFixed(t *testing.T) {
	p := theme.Fallback
	cases := []struct {
		name     string
		text     string
		w        int
		maxLines int
	}{
		{"short-28", "hi", 28, 4},
		{"empty-28", "", 28, 3},
		{"fits-3", "Old cards, sharper reflexes. Let's run through them.", 28, 4},
		{"trunc-words", "Glad you're here. A computer should be malleable, not rented from Big Tech.", 28, 2},
		{"trunc-comma", "No bloat, no ceremony, just you, the smallest Lego blocks, and a fast shell.", 28, 2},
		{"trunc-dash", "Welcome in — sharp knives, clean sandbox — break things and own the machine.", 28, 2},
		{"trunc-1line", "Change directory. No argument or ~ goes home, .. goes up a level.", 28, 1},
		{"min-width", "hello world again", 6, 2},
		{"below-min", "tiny", 2, 0},
		{"odd-width", "A fairly long line of chat that wraps cleanly across rows.", 25, 3},
		{"unbreakable", "Supercalifragilisticexpialidocious-unbreakable-word-here", 16, 1},
		{"ansi-ctrl", "\x1b[31mred\x1b[0m and\ttabs\x07 bell with extra words to overflow the fixed bubble", 20, 2},
	}
	for _, tc := range cases {
		rows := BubbleFixed(tc.text, tc.w, tc.maxLines, p)
		wantW := max(tc.w, 6)
		wantMax := max(tc.maxLines, 1)
		if len(rows) < 3 || len(rows) > wantMax+2 {
			t.Fatalf("%s: got %d rows, want 3..%d", tc.name, len(rows), wantMax+2)
		}
		for i, r := range rows {
			if gotW := ansi.StringWidth(r); gotW != wantW {
				t.Errorf("%s row %d: width %d, want %d: %q", tc.name, i, gotW, wantW, ansi.Strip(r))
			}
			plain := ansi.Strip(r)
			if strings.ContainsAny(plain, "\x1b\x07\t") {
				t.Errorf("%s row %d: control char leaked: %q", tc.name, i, plain)
			}
		}
		top := ansi.Strip(rows[0])
		if !strings.HasPrefix(top, "╭") || !strings.HasSuffix(top, "╮") {
			t.Errorf("%s top border malformed: %q", tc.name, top)
		}
		bot := ansi.Strip(rows[len(rows)-1])
		if !strings.HasPrefix(bot, "╰") || !strings.HasSuffix(bot, "╯") {
			t.Errorf("%s bottom border malformed: %q", tc.name, bot)
		}
		// Tail '▾' must sit at display column wantW/2.
		tailIdx := strings.IndexRune(bot, '▾')
		if tailIdx < 0 {
			t.Fatalf("%s bottom border missing ▾: %q", tc.name, bot)
		}
		if col := ansi.StringWidth(bot[:tailIdx]); col != wantW/2 {
			t.Errorf("%s tail col = %d, want %d in %q", tc.name, col, wantW/2, bot)
		}
		// Never produce space-before-ellipsis or punctuation-before-ellipsis.
		for i := 1; i < len(rows)-1; i++ {
			inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(ansi.Strip(rows[i]), "│"), "│"))
			for _, bad := range []string{" …", ",…", ";…", ":…", "-…", "–…", "—…", "·…", "(…"} {
				if strings.Contains(inner, bad) {
					t.Errorf("%s row %d has dirty ellipsis %q: %q", tc.name, i, bad, inner)
				}
			}
		}
	}

	// Verify word-boundary truncation specifically (never mid-word).
	trunc := BubbleFixed("alpha beta gamma delta epsilon zeta eta theta", 20, 2, p)
	if len(trunc) != 4 {
		t.Fatalf("trunc rows = %d, want 4", len(trunc))
	}
	last := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(ansi.Strip(trunc[2]), "│"), "│"))
	if !strings.HasSuffix(last, "…") {
		t.Fatalf("expected ellipsis on truncated last line, got %q", last)
	}
	wordBefore := strings.TrimSuffix(last, "…")
	// Every word in wordBefore must be a complete word from the input.
	for _, wd := range strings.Fields(wordBefore) {
		if !slices.Contains(strings.Fields("alpha beta gamma delta epsilon zeta eta theta"), wd) {
			t.Errorf("mid-word truncation produced %q in %q", wd, last)
		}
	}

	// Check BubbleFixed tail contrast across all installed palettes.
	for _, pal := range installedPalettes(t) {
		rows := BubbleFixed("Sharp knives, clean sandbox.", 28, 4, pal)
		n := 0
		for _, c := range parseSGR(rows[len(rows)-1]) {
			if c.r == '▾' {
				n++
				if cr := contrastRatio(c.fg, lipglossColor(pal.Background)); cr < floor(pal) {
					t.Errorf("%s: BubbleFixed tail contrast %.2f", pal.Name, cr)
				}
			}
		}
		if n != 1 {
			t.Errorf("%s: BubbleFixed has %d tails, want 1", pal.Name, n)
		}
	}
}

func TestSay(t *testing.T) {
	p := theme.Fallback
	for _, maxW := range []int{-1, 10, 28, 46, 47, 60, 80} {
		for _, text := range []string{"hi", "a fairly long line of chat that will wrap a few times in narrow bubbles"} {
			out := strings.Split(Say(Wave, 1, text, maxW, p), "\n")
			if len(out) < Height() {
				t.Fatalf("Say too short: %d", len(out))
			}
			w0 := ansi.StringWidth(out[0])
			for i, l := range out {
				if w := ansi.StringWidth(l); w != w0 {
					t.Errorf("Say maxW=%d line %d width %d want %d", maxW, i, w, w0)
				}
			}
			if w0 > max(maxW, Width()) {
				t.Errorf("Say maxW=%d: width %d", maxW, w0)
			}
			stacked := strings.HasPrefix(ansi.Strip(out[0]), "╭")
			if stacked != (maxW-Width()-1 < minSide) {
				t.Errorf("Say maxW=%d: stacked=%v", maxW, stacked)
			}
			if stacked && !strings.Contains(ansi.Strip(out[len(out)-Height()-1]), "▾") {
				t.Errorf("Say maxW=%d: stacked bubble has no tail: %q", maxW, ansi.Strip(out[len(out)-Height()-1]))
			}
			for _, l := range strings.Split(SayPlain(Wave, 1, text, maxW), "\n") {
				if ansi.StringWidth(l) > max(maxW, Width()) {
					t.Errorf("SayPlain too wide: %q", l)
				}
			}
		}
	}
}

func TestLinesAndTips(t *testing.T) {
	for _, ev := range Events {
		l := lines[ev]
		if len(l) < 6 || len(l) > 12 {
			t.Errorf("event %q has %d lines, want 6-12", ev, len(l))
		}
		seen := map[string]bool{}
		for _, s := range l {
			if seen[s] {
				t.Errorf("duplicate line %q", s)
			}
			seen[s] = true
			checkGlyphs(t, ev, s)
		}
	}
	if len(lines) != len(Events) {
		t.Errorf("lines map has %d events, Events lists %d", len(lines), len(Events))
	}
	for _, seed := range []int64{-9223372036854775808, -7, 0, 3, 1 << 40} {
		for _, ev := range append(Events, "nonsense", "") {
			if Line(ev, seed) == "" {
				t.Errorf("empty line for %q/%d", ev, seed)
			}
		}
		if Tip(seed) == "" {
			t.Errorf("empty tip for %d", seed)
		}
	}
	if len(Tips) < 40 {
		t.Errorf("only %d tips", len(Tips))
	}
	// home's "Tip of the day" panel shows at most 3 wrapped lines and cuts
	// the rest with "…"; in an 80-column window it is 40 cells wide. A cut
	// tip loses its point, so every tip must fit.
	for _, tip := range Tips {
		if n := len(strings.Split(ansi.Wrap(tip, 40, ""), "\n")); n > 3 {
			t.Errorf("tip wraps to %d lines at 40 cells: %q", n, tip)
		}
	}
	seen := map[string]bool{}
	for _, tip := range Tips {
		if seen[tip] {
			t.Errorf("duplicate tip %q", tip)
		}
		seen[tip] = true
		checkGlyphs(t, "tip", tip)
	}
}

// Weak light palettes (pale accents, Muted near the background) must still
// leave DHH's face and the bubble frame readable.
func TestLightPalettes(t *testing.T) {
	pals := []theme.Palette{
		{Name: "gruvbox-light", Accent: "#2f7a86", Muted: "#a89984", Background: "#fbf1c7", LightBg: "#fdf6d8",
			Foreground: "#3c3836", DimForeground: "#7c6f64", Red: "#9d0006", Yellow: "#a8690f", Orange: "#af3a03",
			Green: "#686309", Cyan: "#3b7550", Blue: "#076678", Magenta: "#8f3f71"},
		{Name: "pale", Accent: "#56949f", Muted: "#cecacd", Background: "#faf4ed", LightBg: "#fffaf3",
			Foreground: "#575279", DimForeground: "#797593", Red: "#b4637a", Yellow: "#ea9d34", Orange: "#d7827e",
			Green: "#7fa36b", Cyan: "#56949f", Blue: "#286983", Magenta: "#907aa9"},
	}
	for _, p := range pals {
		for _, m := range Moods {
			for f := 0; f < Frames(m); f++ {
				for _, row := range Glyphs(m, f, p) {
					for _, c := range row {
						if c.R != ' ' && !isBox(c.R) && c.Bg == nil {
							if cr := contrastRatio(c.Fg, lipglossColor(p.Background)); cr < 2.5 {
								t.Errorf("%s %v/%d: mark %q contrast %.2f", p.Name, m, f, c.R, cr)
							}
						}
					}
				}
			}
		}
		if cr := contrastRatio(BorderColor(p), lipglossColor(p.Background)); cr < 1.8 {
			t.Errorf("%s: bubble border contrast %.2f", p.Name, cr)
		}
	}
}

func lipglossColor(hex string) color.Color {
	var r, g, b uint8
	fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b)
	return color.RGBA{r, g, b, 255}
}

func contrastRatio(a, b color.Color) float64 {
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

// generatedLegacy is what Omarchy generates for a theme that ships only
// alacritty.toml (milkmatcha-light): pale ANSI colours, no named hues.
const generatedLegacy = `accent = "#7a92a5"
selection = "#e0d9c8"
background = "#f4f1e8"
foreground = "#5c6a53"
color1 = "#c65f5f"
color2 = "#7a9461"
color3 = "#d4a574"
color4 = "#7a92a5"
color5 = "#a17a8f"
color6 = "#6fa695"
color8 = "#d6ccb9"
`

// paleNamed and dimNamed set every hue by name (Load keeps named colours as
// they are), all below 3:1 on their background, so the contrast tests meet
// themes that need every ink() pull even where no Omarchy theme is installed.
const paleNamed = `mode = "light"
background = "#fbf7f0"
foreground = "#3a3530"
accent = "#b8cce0"
muted = "#d8d0c4"
red = "#f0b0b0"
yellow = "#f2e4a0"
orange = "#f5c89a"
green = "#b5e0b0"
cyan = "#a8dfe0"
blue = "#b0c8f0"
magenta = "#e0b8e8"
`

const dimNamed = `mode = "dark"
background = "#101010"
foreground = "#d0d0d0"
accent = "#30406a"
muted = "#303030"
red = "#6a2020"
yellow = "#5a5020"
orange = "#6a3a10"
green = "#205a20"
cyan = "#1a5050"
blue = "#20307a"
magenta = "#5a206a"
`

// installedPalettes loads every Omarchy theme on this machine, the generated
// legacy one, paleNamed, dimNamed and Fallback.
func installedPalettes(t *testing.T) []theme.Palette {
	t.Helper()
	home, _ := os.UserHomeDir()
	var files []string
	for _, g := range []string{"/usr/share/omarchy/themes/*/colors.toml", filepath.Join(home, ".config/omarchy/themes/*/colors.toml"),
		filepath.Join(home, ".local/share/omarchy/themes/*/colors.toml"), filepath.Join(home, ".local/state/omarchy/current/theme/colors.toml")} {
		m, _ := filepath.Glob(g)
		files = append(files, m...)
	}
	tmp := t.TempDir()
	for name, body := range map[string]string{"generated-legacy": generatedLegacy, "pale-named": paleNamed, "dim-named": dimNamed} {
		dir := filepath.Join(tmp, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "colors.toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, filepath.Join(dir, "colors.toml"))
	}
	pals := []theme.Palette{theme.Fallback}
	for _, f := range files {
		t.Setenv("OMALEARN_THEME", f)
		pals = append(pals, theme.Load())
	}
	return pals
}

// floor is the contrast a palette can promise for small marks: MinColor, or
// what its own foreground reaches if that is less.
func floor(p theme.Palette) float64 {
	return min(theme.MinColor, theme.Contrast(p.Foreground, p.Background)) - 0.005
}

// Every mark around DHH (sparks, z's, tears, ?!, thought dots, waving
// hand) is a single cell and must reach floor(p) on every installed theme;
// the face must stay legible on its screen. Only the body (box drawing in
// the theme's accent) is the theme's own colour.
func TestGlyphContrastAllThemes(t *testing.T) {
	for _, p := range installedPalettes(t) {
		bg := lipglossColor(p.Background)
		for _, m := range Moods {
			for f := 0; f < Frames(m); f++ {
				for y, row := range Glyphs(m, f, p) {
					for x, c := range row {
						if c.R == ' ' && c.Bg == nil {
							continue
						}
						switch {
						case isBox(c.R):
						case c.Bg != nil: // text on a painted surface
							if c.R != ' ' {
								if cr := contrastRatio(c.Fg, c.Bg); cr < min(faceContrast, contrastRatio(lipglossColor(p.Foreground), c.Bg))-0.01 {
									t.Errorf("%s %v/%d face %q: contrast %.2f", p.Name, m, f, c.R, cr)
								}
							}
						default:
							if cr := contrastRatio(c.Fg, bg); cr < floor(p) {
								t.Errorf("%s %v/%d (%d,%d) %q: contrast %.2f", p.Name, m, f, x, y, c.R, cr)
							}
						}
					}
				}
			}
		}
	}
}

// sgrCell is one printed rune of a styled string with its colours (nil =
// the terminal default).
type sgrCell struct {
	r      rune
	fg, bg color.Color
}

// parseSGR splits lipgloss output into cells, following 38;2 / 48;2 / 39 /
// 49 / 0 SGR parameters.
func parseSGR(s string) []sgrCell {
	var out []sgrCell
	var fg, bg color.Color
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				ps := strings.Split(s[i+2:j], ";")
				for k := 0; k < len(ps); k++ {
					switch ps[k] {
					case "", "0":
						fg, bg = nil, nil
					case "39":
						fg = nil
					case "49":
						bg = nil
					case "38", "48":
						if k+4 < len(ps) && ps[k+1] == "2" {
							var v [3]uint8
							for n := range v {
								x, _ := strconv.Atoi(ps[k+2+n])
								v[n] = uint8(x)
							}
							c := color.RGBA{v[0], v[1], v[2], 255}
							if ps[k] == "38" {
								fg = c
							} else {
								bg = c
							}
							k += 4
						}
					}
				}
			}
			i = j + 1
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		out = append(out, sgrCell{r, fg, bg})
		i += n
	}
	return out
}

// The bubble tail points at DHH in the accent colour; on themes whose accent
// is faint (ristretto-light-brokkoli71: 2.29:1) it must still show.
func TestBubbleTailContrast(t *testing.T) {
	for _, p := range installedPalettes(t) {
		for _, s := range []string{Bubble("hi there", 30, p), Say(Wave, 0, "hi there", 24, p), Say(Wave, 0, "hi there", 60, p)} {
			n := 0
			for _, c := range parseSGR(s) {
				if c.r == '◂' || c.r == '▾' {
					n++
					if cr := contrastRatio(c.fg, lipglossColor(p.Background)); cr < floor(p) {
						t.Errorf("%s: tail %q contrast %.2f", p.Name, c.r, cr)
					}
				}
			}
			if n != 1 {
				t.Errorf("%s: %d tails in %q", p.Name, n, ansi.Strip(s))
			}
		}
	}
}

// Face is a 5-cell chip of the art's own face row, readable on the plain
// background on every installed theme (it sits in text rows).
func TestFace(t *testing.T) {
	want := map[Mood]string{Idle: "[◕‿◕]", Happy: "[^‿^]", Oops: "[>~<]", Think: "[◔_◔]"}
	for m, w := range want {
		if got := FacePlain(m, 0); got != w {
			t.Errorf("%v: face %q, want %q", m, got, w)
		}
	}
	for _, p := range installedPalettes(t) {
		bg := lipglossColor(p.Background)
		for _, m := range append(Moods, Mood(99)) {
			for f := -1; f < Frames(m)+1; f++ {
				s := Face(m, f, p)
				if got, w := ansi.Strip(s), FacePlain(m, f); got != w || ansi.StringWidth(got) != 5 {
					t.Fatalf("%v/%d: %q, want %q (5 cells)", m, f, got, w)
				}
				checkGlyphs(t, fmt.Sprintf("face %v/%d", m, f), s)
				for _, c := range parseSGR(s) {
					if c.bg != nil {
						t.Errorf("%s %v/%d: chip paints a background", p.Name, m, f)
					}
					if c.fg == nil {
						t.Errorf("%s %v/%d %q: no colour", p.Name, m, f, c.r)
					} else if cr := contrastRatio(c.fg, bg); cr < floor(p) {
						t.Errorf("%s %v/%d %q: contrast %.2f", p.Name, m, f, c.r, cr)
					}
				}
			}
		}
	}
}

// Lines may only promise what the host offers at that moment. Review (the
// "miss" pool) has no hint key, no retry and no command error; alt+a on a do
// step makes no review card, so "answer" can't promise one.
func TestLinesFitTheirEvent(t *testing.T) {
	// internal/ui asks for "miss" (review) and "quiz" (lesson quiz): without
	// their own pools Line would quietly fall back to idle chatter
	for _, ev := range []string{"miss", "quiz"} {
		if !slices.Contains(Events, ev) || len(lines[ev]) == 0 {
			t.Fatalf("no %q event with its own lines", ev)
		}
		for seed := int64(0); seed < 20; seed++ {
			if l := Line(ev, seed); !slices.Contains(lines[ev], l) {
				t.Errorf("Line(%s, %d) = %q, not a %s line", ev, seed, l, ev)
			}
		}
	}
	forbid := map[string][]string{
		"miss":   {"hint", "try again", "try once more", "error", "keypress", "spelling"},
		"answer": {"review"},
		"idle":   {"alt+h", "hint"},
		// a quiz pick: nothing typed or run, often no hint, not review
		"quiz": {"hint", "spell", "space", "terminal", "typ", "error", "command", "review", "tomorrow", "answer"},
	}
	for ev, words := range forbid {
		for _, l := range lines[ev] {
			for _, w := range words {
				if strings.Contains(strings.ToLower(l), w) {
					t.Errorf("%s line %q mentions %q", ev, l, w)
				}
			}
		}
	}
}

func tipWith(t *testing.T, sub string) string {
	t.Helper()
	for _, tip := range Tips {
		if strings.Contains(tip, sub) {
			return tip
		}
	}
	t.Fatalf("no tip mentions %q", sub)
	return ""
}

func run(name string, args ...string) (string, bool) {
	if _, err := exec.LookPath(name); err != nil {
		return "", false
	}
	out, err := exec.Command(name, args...).Output()
	return string(out), err == nil
}

// Tips whose truth depends on this machine are re-checked against it
// (read-only commands; each check skips when its tool is missing).
func TestTipFacts(t *testing.T) {
	// bash runs the edited line when the editor command exits. Omarchy's
	// launcher starts window editors detached, so that can be at once.
	tip := tipWith(t, "ctrl+x ctrl+e")
	if b, err := os.ReadFile("/usr/bin/omarchy-launch-editor"); err == nil && strings.Contains(string(b), "setsid") {
		if l := strings.ToLower(tip); strings.Contains(l, "close") || strings.Contains(l, "save") || !strings.Contains(l, "exits") {
			t.Errorf("window editors return at once; tip must tie running to the editor exiting: %q", tip)
		}
	}
	// man -k is apropos: page names and their short descriptions only.
	if out, ok := run("man", "-P", "cat", "man"); ok && strings.Contains(out, "short manual") {
		if tip := tipWith(t, "man -k"); !strings.Contains(tip, "one-line") || !strings.Contains(tip, "names") {
			t.Errorf("man -k searches names and short descriptions: %q", tip)
		}
	}
	// pacman -Qe includes what Omarchy installed explicitly.
	if out, ok := run("pacman", "-Qeq"); ok {
		base, _ := os.ReadFile("/usr/share/omarchy/install/omarchy-base.packages")
		mine := map[string]bool{}
		for _, p := range strings.Fields(out) {
			mine[p] = true
		}
		for _, p := range strings.Fields(string(base)) {
			if mine[p] {
				if tip := tipWith(t, "pacman -Qe"); !strings.Contains(tip, "Omarchy") {
					t.Errorf("pacman -Qe lists Omarchy's %s too: %q", p, tip)
				}
				break
			}
		}
	}
	// omarchy theme list prints display names; omarchy-theme-set reads $1 only.
	if out, ok := run("omarchy", "theme", "list"); ok && strings.Contains(out, " ") {
		if tip := tipWith(t, "omarchy theme set"); !strings.Contains(tip, `"`) {
			t.Errorf("theme names have spaces, so the tip must quote one: %q", tip)
		}
	}
}
