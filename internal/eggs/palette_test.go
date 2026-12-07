package eggs

import (
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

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

// need is the contrast text must reach on bg: MinColor, or what the theme's
// own foreground reaches there if that is less.
func need(p theme.Palette, bg color.Color) float64 {
	return min(theme.MinColor, contrast(col(p.Foreground), bg)) - 0.005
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

// Everything that spells something in an egg's styled output (letters and
// digits: card text, footers, keys, labels, bubble text, the face) must be
// readable on every installed theme. Muted footers and raw accents weren't.
func TestRenderContrastAllThemes(t *testing.T) {
	for _, p := range installedPalettes(t) {
		for _, id := range All() {
			for _, line := range samples[id][:1] {
				e, _ := Match(line, p, 3)
				if e.Render == nil {
					continue
				}
				for _, w := range []int{40, 76} {
					for _, c := range parseSGR(e.Render(w, p)) {
						if !unicode.IsLetter(c.r) && !unicode.IsDigit(c.r) {
							continue
						}
						fg, bg := c.fg, c.bg
						if fg == nil {
							fg = col(p.Foreground)
						}
						if bg == nil {
							bg = col(p.Background)
						}
						if cr := contrast(fg, bg); cr < need(p, bg) {
							t.Errorf("%s %s @%d: %q contrast %.2f", p.Name, id, w, c.r, cr)
							break
						}
					}
				}
			}
		}
	}
}

// Badge-style cells (drawn on their own background: the sl boiler's lamp and
// label, DHH's face) and speech-bubble tails must be readable in every
// animation on every installed theme.
func TestAnimContrastAllThemes(t *testing.T) {
	for _, p := range installedPalettes(t) {
		pbg := col(p.Background)
		for _, id := range All() {
			e, _ := Match(samples[id][0], p, 5)
			a, ok := e.Anim.(*anim)
			if !ok {
				continue
			}
			seen := map[[2]int]int{}
			for _, sz := range [][2]int{{76, 8}, {56, 6}} {
				bad := 0
				for tk := 0; float64(tk)*frameDur.Seconds() < a.length(); tk += 3 {
					g := newGrid(sz[0], sz[1])
					a.draw(g, float64(tk)*frameDur.Seconds())
					for _, c := range g.c {
						switch {
						case c.r == ' ' || c.r == '▀' || c.r == '▄' || c.r == '█':
						case c.bg != nil:
							if cr := contrast(c.fg, c.bg); cr < need(p, c.bg) && bad < 3 {
								bad++
								t.Errorf("%s %s @%dx%d t=%d: %q on its background, contrast %.2f", p.Name, id, sz[0], sz[1], tk, c.r, cr)
							}
						case c.r == '◂':
							if cr := contrast(c.fg, pbg); cr < need(p, pbg) && bad < 3 {
								bad++
								t.Errorf("%s %s @%dx%d: bubble tail contrast %.2f", p.Name, id, sz[0], sz[1], cr)
							}
						}
					}
					// banners: text an animation puts on the screen's own
					// background for the learner to read
					if text := banners[id]; text != "" {
						for y := 0; y < g.h; y++ {
							row := make([]rune, g.w)
							for x := range row {
								row[x] = g.c[y*g.w+x].r
							}
							i := strings.Index(string(row), text)
							if i < 0 {
								continue
							}
							seen[sz]++
							x0 := len([]rune(string(row)[:i]))
							for x := x0; x < x0+len([]rune(text)); x++ {
								c := g.c[y*g.w+x]
								cbg := pbg
								if c.bg != nil {
									cbg = c.bg
								}
								if cr := contrast(c.fg, cbg); c.r != ' ' && cr < need(p, cbg) && bad < 3 {
									bad++
									t.Errorf("%s %s @%dx%d t=%d: %q in %q contrast %.2f", p.Name, id, sz[0], sz[1], tk, c.r, text, cr)
								}
							}
						}
					}
				}
			}
			for _, sz := range [][2]int{{76, 8}, {56, 6}} {
				if banners[id] != "" && seen[sz] == 0 {
					t.Errorf("%s %s @%dx%d: %q never shown", p.Name, id, sz[0], sz[1], banners[id])
				}
			}
		}
	}
}

// banners lists, per egg, text its animation shows on the plain screen.
var banners = map[string]string{"hack": "ACCESS GRANTED"}

const gruvboxLight = `mode = "light"
accent = "#2f7a86"
selection = "#d5c4a1"
muted = "#a89984"
background = "#fbf1c7"
dark_background = "#f2e5bc"
lighter_background = "#fdf6d8"
foreground = "#3c3836"
dark_foreground = "#7c6f64"
red = "#9d0006"
yellow = "#a8690f"
orange = "#af3a03"
green = "#686309"
cyan = "#3b7550"
blue = "#076678"
magenta = "#8f3f71"
`

// Render draws in the palette it is given (so egg output already in the
// scrollback follows a live theme switch); Styled is Render with the
// palette Match got.
func TestRenderFollowsPalette(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gruvbox-light")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "colors.toml"), []byte(gruvboxLight), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OMALEARN_THEME", filepath.Join(dir, "colors.toml"))
	a, b := theme.Fallback, theme.Load()
	if b.Background != "#fbf1c7" {
		t.Fatalf("light fixture didn't load: %+v", b)
	}
	aCols := map[color.Color]bool{}
	for _, h := range []string{a.Foreground, a.Accent, a.Yellow, a.Muted, a.Subtle(), a.Red, a.Green, a.Cyan, a.Blue, a.Magenta, a.Orange} {
		r, g, bl, _ := col(h).RGBA()
		aCols[color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), 255}] = true
	}
	n := 0
	for _, id := range All() {
		e, _ := Match(samples[id][0], a, 1)
		if (e.Styled == nil) != (e.Render == nil) {
			t.Errorf("%s: Styled set %v, Render set %v", id, e.Styled != nil, e.Render != nil)
		}
		if e.Render == nil {
			continue
		}
		n++
		if e.Styled(60) != e.Render(60, a) {
			t.Errorf("%s: Styled differs from Render with the Match palette", id)
		}
		out := e.Render(60, b)
		if out == e.Render(60, a) {
			t.Errorf("%s: Render ignores its palette", id)
		}
		if id == "fetch" && !strings.Contains(ansi.Strip(out), b.Name) {
			t.Errorf("fetch: Render(b) doesn't name b's theme %q", b.Name)
		}
		for _, c := range parseSGR(out) {
			if c.fg != nil && aCols[c.fg] {
				t.Errorf("%s: Render(b) still uses the Match palette's %v for %q", id, c.fg, c.r)
				break
			}
		}
		if lipgloss.Width(out) > 60 {
			t.Errorf("%s: Render(60) is %d wide", id, lipgloss.Width(out))
		}
	}
	if n < 5 {
		t.Errorf("only %d eggs have Render", n)
	}
}

// Text with zero-width, combining, wide and emoji runes keeps every line of
// the rainbow eggs within the width (it used to grow a '?' per mark after
// wrapping: 111 cells at w=56).
func TestRainbowHostileText(t *testing.T) {
	p := theme.Fallback
	for _, msg := range []string{
		strings.Repeat("é", 120), strings.Repeat("a‍", 90), strings.Repeat("日本", 40),
		strings.Repeat("\U0001F600 ", 30), "́́́", strings.Repeat("x⃝⃝", 60),
	} {
		for _, cmd := range []string{"rainbow ", "lolcat "} {
			e, ok := Match(cmd+msg, p, 1)
			if !ok {
				t.Fatalf("no egg for %q", cmd)
			}
			for _, w := range []int{20, 40, 56, 76} {
				out := e.Render(w, p)
				for i, l := range strings.Split(out, "\n") {
					if lw := ansi.StringWidth(l); lw > w {
						t.Errorf("%s%q @%d line %d: width %d", cmd, msg[:min(len(msg), 12)], w, i, lw)
					}
				}
				checkRunes(t, cmd+"render", out)
				if strings.Contains(ansi.Strip(out), "?") && !strings.ContainsAny(msg, "日\U0001F600") {
					t.Errorf("%s%q: zero-width runes became '?'", cmd, msg[:min(len(msg), 12)])
				}
			}
			e.Anim.Init()
			c := e.Anim.(clocked)
			for i := 1; i <= 30; i++ {
				e.Anim.Update(tickMsg{id: c.clockID()})
				if i%10 != 0 {
					continue
				}
				v := e.Anim.View(56, 6)
				checkView(t, cmd+"anim", i, v, 56, 6)
				if strings.Contains(ansi.Strip(v), "?") && !strings.ContainsAny(msg, "日\U0001F600") {
					t.Errorf("%s%q anim tick %d: zero-width runes became '?'", cmd, msg[:min(len(msg), 12)], i)
				}
			}
		}
	}
}

// The sudo report's bubble keeps one size while its dots animate and when
// it switches to the final line (its right border used to jump between 24,
// 25 and 26 cells); rm -rf's changing cries keep one bubble too.
func TestBubbleSteady(t *testing.T) {
	p := theme.Fallback
	border := mascot.BorderColor(p)
	for _, tc := range []struct {
		line string
		upTo float64 // seconds the bubble must hold still for
	}{{"sudo ls", 99}, {"rm -rf ~", 2.35}} {
		e, _ := Match(tc.line, p, 1)
		a := e.Anim.(*anim)
		for _, sz := range [][2]int{{56, 6}, {76, 8}, {50, 36}, {46, 15}} {
			width := -1
			for tk := 0; float64(tk)*frameDur.Seconds() < min(a.length(), tc.upTo); tk++ {
				g := newGrid(sz[0], sz[1])
				a.draw(g, float64(tk)*frameDur.Seconds())
				l, r := g.w, -1 // DHH shakes in rm -rf, so measure, don't locate
				for i, c := range g.c {
					if c.fg == border && c.r != ' ' {
						l, r = min(l, i%g.w), max(r, i%g.w)
					}
				}
				if r < 0 {
					t.Fatalf("%s @%dx%d tick %d: no bubble", tc.line, sz[0], sz[1], tk)
				}
				if width == -1 {
					width = r - l
				}
				if r-l != width {
					t.Errorf("%s @%dx%d tick %d: bubble width %d, was %d", tc.line, sz[0], sz[1], tk, r-l, width)
					break
				}
			}
		}
	}
}
