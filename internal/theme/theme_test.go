package theme

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

// writeTheme writes a colors.toml into <tmp>/<name>/ and points Load at it.
func writeTheme(t *testing.T, name, body string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "colors.toml")
	if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OMALEARN_THEME", f)
	return f
}

// colours returns a palette's colour fields by TOML key.
func colours(p Palette) map[string]string {
	return map[string]string{
		"accent": p.Accent, "selection": p.Selection, "muted": p.Muted, "background": p.Background,
		"dark_background": p.DarkBackground, "lighter_background": p.LightBg, "foreground": p.Foreground,
		"dark_foreground": p.DimForeground, "red": p.Red, "yellow": p.Yellow, "orange": p.Orange,
		"green": p.Green, "cyan": p.Cyan, "blue": p.Blue, "magenta": p.Magenta,
	}
}

var hues = []string{"red", "yellow", "orange", "green", "cyan", "blue", "magenta", "accent"}

func TestMissingOrBrokenFileIsFallback(t *testing.T) {
	t.Setenv("OMALEARN_THEME", filepath.Join(t.TempDir(), "nope", "colors.toml"))
	if p := Load(); !reflect.DeepEqual(p, Fallback) {
		t.Errorf("missing file: got %+v", p)
	}
	writeTheme(t, "broken", "this is = = not toml")
	if p := Load(); !reflect.DeepEqual(p, Fallback) {
		t.Errorf("broken file: got %+v", p)
	}
}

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

// A theme that sets every key gets exactly its own colours back.
func TestCompleteThemeUnchanged(t *testing.T) {
	f := writeTheme(t, "gruvbox-light", gruvboxLight)
	var want map[string]string
	if _, err := toml.DecodeFile(f, &want); err != nil {
		t.Fatal(err)
	}
	p := Load()
	for k, v := range colours(p) {
		if v != want[k] {
			t.Errorf("%s = %q, want %q", k, v, want[k])
		}
	}
	if p.Dark || p.Mode != "light" || p.Name != "gruvbox-light" {
		t.Errorf("Dark=%v Mode=%q Name=%q", p.Dark, p.Mode, p.Name)
	}
}

// A light theme without orange (and other optional keys) must not inherit
// Tokyo Night's colours, and what's derived must be readable.
func TestMissingKeysDerivedFromOwnColours(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"light-sparse", "mode = \"light\"\nbackground = \"#e4dac2\"\nforeground = \"#1c262b\"\naccent = \"#4a606c\"\nred = \"#4f585c\"\nyellow = \"#6c6046\"\n"},
		{"dark-sparse", "mode = \"dark\"\nbackground = \"#0b0c10\"\nforeground = \"#e0e0e0\"\nred = \"#ff5555\"\nyellow = \"#f1fa8c\"\n"},
		{"bare-light", "background = \"#ffffff\"\nforeground = \"#000000\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeTheme(t, tc.name, tc.body)
			p := Load()
			fb := colours(Fallback)
			for k, v := range colours(p) {
				if _, ok := normHex(v); !ok {
					t.Errorf("%s = %q is not a colour", k, v)
				}
				if v == fb[k] && !strings.Contains(tc.body, k+" =") {
					t.Errorf("%s inherited the fallback %s", k, v)
				}
			}
			for _, k := range hues {
				if c := Contrast(colours(p)[k], p.Background); c < MinColor && !strings.Contains(tc.body, k+" =") {
					t.Errorf("derived %s %s: contrast %.2f", k, colours(p)[k], c)
				}
			}
			if c := Contrast(p.Subtle(), p.Background); c < MinSubtle {
				t.Errorf("Subtle %s: contrast %.2f", p.Subtle(), c)
			}
		})
	}
	writeTheme(t, "x", "mode = \"light\"\nbackground = \"#e4dac2\"\nforeground = \"#1c262b\"\nred = \"#4f585c\"\nyellow = \"#6c6046\"\n")
	if p := Load(); p.Orange != p.readableHue(Mix(p.Red, p.Yellow, 0.5), MinColor) {
		t.Errorf("orange %s is not red/yellow's midpoint", p.Orange)
	}
}

// Themes written with ANSI colorN keys (and no mode) are understood. ANSI
// colours stand in for missing named hues, so they are made readable like any
// other derived colour; already readable ones come back unchanged.
func TestANSIKeysAndModeFromBackground(t *testing.T) {
	writeTheme(t, "ansi", `accent = "#85b34c"
foreground = "#22211d"
background = "#fdf6ee"
selection_background = "#85b34c"
color1 = "#df2b0d"
color2 = "#29472a"
color3 = "#e6d690"
color4 = "#5e8e28"
color5 = "#28473f"
color6 = "#3d6b52"
color8 = "#a09080"
`)
	p := Load()
	if p.Dark {
		t.Error("light background without mode should load as light")
	}
	want := map[string]string{"red": "#df2b0d", "green": "#29472a", "blue": "#5e8e28",
		"magenta": "#28473f", "cyan": "#3d6b52", "muted": "#a09080", "selection": "#85b34c"}
	got := colours(p)
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %s, want %s", k, got[k], v)
		}
	}
	// color3 is 1.4:1 on this background: yellow must be pulled to MinColor
	if p.Yellow != p.readableHue("#e6d690", MinColor) || p.Yellow == "#e6d690" || Contrast(p.Yellow, p.Background) < MinColor {
		t.Errorf("yellow from a pale color3 = %s (contrast %.2f)", p.Yellow, Contrast(p.Yellow, p.Background))
	}
	writeTheme(t, "dark-nomode", "background = \"#101010\"\nforeground = \"#eeeeee\"\n")
	if !Load().Dark {
		t.Error("dark background without mode should load as dark")
	}
	// mode decides (case-insensitively) only when the colours can't
	writeTheme(t, "caps", "mode = \"Light\"\nred = \"#aa0000\"\n")
	if p := Load(); p.Dark || Contrast(p.Foreground, p.Background) < 7 {
		t.Errorf(`mode = "Light" without colours: Dark=%v fg %s on bg %s`, p.Dark, p.Foreground, p.Background)
	}
	writeTheme(t, "caps-dark", "mode = \"DARK\"\nforeground = \"#1a1a1a\"\nbackground = \"#1a1a1a\"\n")
	if !Load().Dark {
		t.Error(`mode = "DARK" with equal fg/bg should load as dark`)
	}
}

// generatedLegacy is what omarchy-theme-colors-from-alacritty writes for a
// theme that ships only alacritty.toml (here milkmatcha-light, installed in
// ~/.config/omarchy/themes): no mode and no named hues, only ANSI colours,
// several of them pale on the light background.
const generatedLegacy = `accent = "#7a92a5"
selection = "#e0d9c8"

background = "#f4f1e8"
foreground = "#5c6a53"

color0 = "#f4f1e8"
color1 = "#c65f5f"
color2 = "#7a9461"
color3 = "#d4a574"
color4 = "#7a92a5"
color5 = "#a17a8f"
color6 = "#6fa695"
color7 = "#5c6a53"
color8 = "#d6ccb9"
color9 = "#d67b7b"
color10 = "#8fac70"
color11 = "#e6bb8a"
color12 = "#92aec4"
color13 = "#b892a5"
color14 = "#82c2ae"
color15 = "#6b5642"
`

// When such a theme is the active one, every hue must still be readable
// (yellow 1.97, cyan 2.46, blue 2.87 and green 2.98 used to come through raw).
func TestGeneratedLegacyTheme(t *testing.T) {
	writeTheme(t, "milkmatcha-light", generatedLegacy)
	p := Load()
	if p.Dark {
		t.Error("generated light theme loads as dark")
	}
	cs := colours(p)
	for _, k := range []string{"red", "yellow", "orange", "green", "cyan", "blue", "magenta", "dark_foreground"} {
		if c := Contrast(cs[k], p.Background); c < MinColor {
			t.Errorf("%s %s: contrast %.2f", k, cs[k], c)
		}
	}
	if p.Accent != "#7a92a5" || p.Selection != "#e0d9c8" || p.Muted != "#d6ccb9" {
		t.Errorf("set keys changed: accent %s selection %s muted %s", p.Accent, p.Selection, p.Muted)
	}
	if p.Red != "#c65f5f" { // 3.6:1 already: unchanged
		t.Errorf("readable color1 changed: %s", p.Red)
	}
	// pulled hues keep their hue and saturation: the rainbow's yellow
	// (color3 #d4a574, 1.97:1) used to turn khaki (#988864) next to green
	for k, ansi := range map[string]string{"yellow": "#d4a574", "green": "#7a9461", "blue": "#7a92a5", "cyan": "#6fa695"} {
		if dh, ds := hueShift(ansi, cs[k]); dh > 3 || ds > 0.05 {
			t.Errorf("%s %s from %s: hue moved %.1f°, saturation %.2f", k, cs[k], ansi, dh, ds)
		}
	}
}

// hueShift is how far b's hue (degrees) and saturation are from a's.
func hueShift(a, b string) (dh, ds float64) {
	ha, sa, _ := hsl(a)
	hb, sb, _ := hsl(b)
	dh = math.Abs(ha - hb)
	return min(dh, 360-dh), math.Abs(sa - sb)
}

// readableHue reaches the contrast asked for by lightness alone wherever a
// lightness can, keeps hue and saturation, and moves no further than needed.
func TestReadableHue(t *testing.T) {
	n := 0
	for _, bg := range []string{"#ffffff", "#fbf1c7", "#f4f1e8", "#d0d0d0", "#808080", "#3a3a3a", "#1a1b26", "#000000"} {
		for _, fg := range []string{"#000000", "#3c3836", "#c0caf5", "#ffffff"} {
			p := Palette{Background: bg, Foreground: fg}
			for h := 0.0; h < 360; h += 15 {
				for _, s := range []float64{0.2, 0.5, 0.9} {
					for _, l := range []float64{0.1, 0.3, 0.5, 0.7, 0.9} {
						c := fromHSL(h, s, l)
						for _, m := range []float64{MinColor, MinSubtle} {
							got := p.readableHue(c, m)
							switch {
							case Contrast(c, bg) >= m:
								if got != c {
									t.Errorf("%s on %s: readable already, changed to %s", c, bg, got)
								}
							case got == p.Readable(c, m) && Contrast(got, bg) < m:
								// unreachable: Readable's answer (Foreground)
							case Contrast(got, bg) < m:
								t.Errorf("%s on %s/%s: %s has contrast %.2f < %.1f", c, bg, fg, got, Contrast(got, bg), m)
							default:
								n++
								r, _ := rgb(got)
								if chroma := max(r[0], r[1], r[2]) - min(r[0], r[1], r[2]); chroma >= 24 {
									if dh, _ := hueShift(c, got); dh > 4 {
										t.Errorf("%s on %s: %s moved hue %.1f°", c, bg, got, dh)
									}
								}
								// one step less would not have been enough
								_, _, lg := hsl(got)
								if back := fromHSL(h, s, (lg+l)/2); math.Abs(lg-l) > 0.02 && Contrast(back, bg) >= m {
									t.Errorf("%s on %s: %s went further than needed (%s reaches %.1f too)", c, bg, got, back, m)
								}
							}
						}
					}
				}
			}
		}
	}
	if n < 1000 {
		t.Errorf("only %d colours needed pulling", n)
	}
}

// A missing orange comes from bright_orange (made readable, still orange),
// and a missing hue takes the first ANSI alias that is readable as it is.
func TestBrightOrangeAndAliasOrder(t *testing.T) {
	writeTheme(t, "bright", `background = "#fdf6ee"
foreground = "#22211d"
red = "#a02020"
yellow = "#806000"
bright_orange = "#f8c890"
color4 = "#c8d8f0"
bright_blue = "#2050a0"
color12 = "#103070"
color2 = "#c0e0c0"
color10 = "#d0f0d0"
`)
	p := Load()
	if c := Contrast(p.Orange, p.Background); c < MinColor {
		t.Errorf("orange %s from a pale bright_orange: contrast %.2f", p.Orange, c)
	}
	if dh, ds := hueShift("#f8c890", p.Orange); dh > 3 || ds > 0.05 {
		t.Errorf("orange %s from bright_orange #f8c890: hue moved %.1f°, saturation %.2f", p.Orange, dh, ds)
	}
	if p.Blue != "#2050a0" {
		t.Errorf("blue = %s, want bright_blue #2050a0 (color4 is pale, bright_blue the first readable)", p.Blue)
	}
	if p.Green != p.readableHue("#c0e0c0", MinColor) {
		t.Errorf("green = %s, want color2 made readable (no alias is)", p.Green)
	}
}

// A theme whose mode contradicts its colours (1-the-backwater, generated by
// Aether: mode = "light" on a near-black background) follows the colours.
func TestModeContradictsColours(t *testing.T) {
	writeTheme(t, "backwater", "mode = \"light\"\nbackground = \"#0a0608\"\nforeground = \"#DACEAC\"\n")
	if p := Load(); !p.Dark || p.Mode != "light" {
		t.Errorf("dark colours with mode light: Dark=%v Mode=%q", p.Dark, p.Mode)
	}
	writeTheme(t, "pale", "mode = \"dark\"\nbackground = \"#fbf1c7\"\nforeground = \"#3c3836\"\n")
	if Load().Dark {
		t.Error("light colours with mode dark loaded as dark")
	}
	// castle-on-a-lake and its light twin (their mode, background, foreground)
	for body, dark := range map[string]bool{
		"mode = \"dark\"\nbackground = \"#060606\"\nforeground = \"#f0d4e4\"\n":  true,
		"mode = \"light\"\nbackground = \"#d6e5e2\"\nforeground = \"#1c1a27\"\n": false,
	} {
		writeTheme(t, "castle", body)
		if p := Load(); p.Dark != dark {
			t.Errorf("%q: Dark=%v", body, p.Dark)
		}
	}
}

// A theme that sets only one of background and foreground gets a readable
// partner for it, whatever its mode says; with neither, mode decides.
func TestOneOfBackgroundForeground(t *testing.T) {
	for _, tc := range []struct {
		body string
		dark bool
	}{
		{"background = \"#202020\"\n", true},
		{"background = \"#f0f0f0\"\n", false},
		{"background = \"#777777\"\n", false},
		{"foreground = \"#dddddd\"\n", true},
		{"foreground = \"#222222\"\n", false},
		{"mode = \"light\"\nbackground = \"#101010\"\n", true},
		{"mode = \"dark\"\nbackground = \"#fafafa\"\n", false},
		{"mode = \"dark\"\nforeground = \"#222222\"\n", false},
		{"mode = \"light\"\nforeground = \"#eeeeee\"\n", true},
		{"background = \"#1a1b26\"\n", true},
		{"foreground = \"#c0caf5\"\n", true},
		{"mode = \"light\"\n", false},
		{"mode = \"dark\"\n", true},
		{"", true},
	} {
		f := writeTheme(t, "partial", tc.body)
		var raw map[string]any
		if _, err := toml.DecodeFile(f, &raw); err != nil {
			t.Fatal(err)
		}
		p := Load()
		if p.Dark != tc.dark {
			t.Errorf("%q: Dark=%v", tc.body, p.Dark)
		}
		if c := Contrast(p.Foreground, p.Background); c < MinColor {
			t.Errorf("%q: fg %s on bg %s: contrast %.2f", tc.body, p.Foreground, p.Background, c)
		}
		checkPalette(t, "partial "+strings.ReplaceAll(tc.body, "\n", " "), raw, p)
	}
}

// A derived accent is readable even when the theme's own blue is not.
func TestDerivedAccentReadable(t *testing.T) {
	writeTheme(t, "dim-blue", "background = \"#101010\"\nforeground = \"#e0e0e0\"\nblue = \"#202060\"\n")
	p := Load()
	if p.Blue != "#202060" {
		t.Errorf("set blue changed: %s", p.Blue)
	}
	if c := Contrast(p.Accent, p.Background); c < MinColor {
		t.Errorf("derived accent %s: contrast %.2f", p.Accent, c)
	}
}

// Without OMALEARN_THEME, Load reads Omarchy's current theme under $HOME.
func TestDefaultPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("OMALEARN_THEME", "")
	want := filepath.Join(home, ".local/state/omarchy/current/theme/colors.toml")
	if Path() != want {
		t.Fatalf("Path() = %q, want %q", Path(), want)
	}
	if p := Load(); !reflect.DeepEqual(p, Fallback) || !ModTime().IsZero() {
		t.Errorf("no current theme: got %+v, mtime %v", p, ModTime())
	}
	if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(want, []byte(gruvboxLight), 0o644); err != nil {
		t.Fatal(err)
	}
	if p := Load(); p.Name != "theme" || p.Background != "#fbf1c7" || p.Dark || ModTime().IsZero() {
		t.Errorf("current theme: Name=%q bg=%s Dark=%v", p.Name, p.Background, p.Dark)
	}
}

func TestBadValuesCountAsMissing(t *testing.T) {
	writeTheme(t, "bad", "mode = \"light\"\nbackground = \" #FFF \"\nforeground = \"#000\"\nred = \"rgba(1,2,3,1)\"\nblue = \"#12345\"\ngreen = 7\n")
	p := Load()
	if p.Background != "#ffffff" || p.Foreground != "#000000" {
		t.Errorf("short hex: bg %q fg %q", p.Background, p.Foreground)
	}
	for _, k := range []string{"red", "blue", "green"} {
		if v := colours(p)[k]; v == "" || v == colours(Fallback)[k] {
			t.Errorf("%s = %q", k, v)
		}
	}
	for _, bad := range []string{"#1g2233", "#12345g", "#+12233", "#-1-1-1", "#0x1234", "# 12345", "#ggg", "#12", "#1234567", "1a2b3c", ""} {
		if _, ok := normHex(bad); ok {
			t.Errorf("normHex(%q) accepted", bad)
		}
	}
	for in, want := range map[string]string{"#ABC": "#aabbcc", " #1A2b3C ": "#1a2b3c", "#000": "#000000"} {
		if got, ok := normHex(in); !ok || got != want {
			t.Errorf("normHex(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestHelpers(t *testing.T) {
	for _, c := range []string{"#7aa2f7", "#9d0006", "#000000", "#ffffff", "#808080", "#3b7550"} {
		if got := fromHSL(hsl(c)); got != c {
			t.Errorf("hsl round trip %s -> %s", c, got)
		}
	}
	if c := Contrast("#000000", "#ffffff"); c < 20.9 || c > 21.1 {
		t.Errorf("black/white contrast %.2f", c)
	}
	if Contrast("nope", "#ffffff") != 1 {
		t.Error("unparseable contrast should be 1")
	}
	if Mix("#000000", "#ffffff", 0) != "#000000" || Mix("#000000", "#ffffff", 1) != "#ffffff" || Mix("#000000", "#ffffff", 0.5) != "#808080" {
		t.Error("Mix endpoints/midpoint")
	}
	if Mix("bad", "#123456", 0.3) != "#123456" || Mix("", "", 0.5) != "" {
		t.Error("Mix with bad input")
	}
	p := Fallback
	if p.Readable(p.Red, MinColor) != p.Red {
		t.Error("Readable changed an already readable colour")
	}
	if c := Contrast(p.Subtle(), p.Background); c < MinSubtle {
		t.Errorf("Fallback Subtle contrast %.2f", c)
	}
	// literal palettes with gaps must not panic or return junk
	for _, q := range []Palette{{}, {Muted: "#zzz"}, {Background: "#ffffff", Foreground: "#ffffff", Muted: "#ffffff"}} {
		if _, ok := normHex(q.Subtle()); !ok {
			t.Errorf("Subtle on %+v = %q", q, q.Subtle())
		}
	}
}

// setFrom lists, per palette key, the theme keys that set it as is.
var setFrom = map[string][]string{"selection": {"selection", "selection_background"}, "muted": {"muted", "color8"}}

// setValue returns the colour a theme sets for palette key k, if any.
func setValue(raw map[string]any, k string) (string, bool) {
	keys := setFrom[k]
	if keys == nil {
		keys = []string{k}
	}
	for _, rk := range keys {
		if s, ok := raw[rk].(string); ok {
			if h, ok := normHex(s); ok {
				return h, true
			}
		}
	}
	return "", false
}

// aliases are the ANSI keys a missing hue is taken from, in order.
var aliases = map[string][]string{
	"red": {"color1", "bright_red", "color9"}, "green": {"color2", "bright_green", "color10"},
	"yellow": {"color3", "bright_yellow", "color11"}, "blue": {"color4", "bright_blue", "color12"},
	"magenta": {"color5", "bright_magenta", "color13"}, "cyan": {"color6", "bright_cyan", "color14"},
	"orange": {"bright_orange"},
}

// shiftedFallback is Fallback with every colour except Background and
// Foreground moved by 32 on all three channels: the same hue angles (derive
// may take those from Fallback, and the background/foreground pair), but
// none of the same values. checkPalette derives each theme again with it in
// place of Fallback (no test in this package runs in parallel).
func shiftedFallback(t *testing.T) Palette {
	t.Helper()
	q := Fallback
	for _, f := range []*string{&q.Accent, &q.Selection, &q.Muted, &q.DarkBackground, &q.LightBg, &q.DimForeground,
		&q.Red, &q.Yellow, &q.Orange, &q.Green, &q.Cyan, &q.Blue, &q.Magenta} {
		c, _ := rgb(*f)
		d := 32.0
		if max(c[0], c[1], c[2])+d > 255 {
			d = -d
		}
		h0, _, _ := hsl(*f)
		*f = hexOf([3]float64{c[0] + d, c[1] + d, c[2] + d})
		if h1, _, _ := hsl(*f); math.Abs(h0-h1) > 1e-6 || min(c[0], c[1], c[2])+d < 0 {
			t.Fatalf("shifting Fallback's colours by %v changes a hue: pick another shift", d)
		}
	}
	return q
}

// apart reports whether two colours differ by more than 1 on some channel.
func apart(a, b string) bool {
	x, _ := rgb(a)
	y, _ := rgb(b)
	for i := range x {
		if math.Abs(x[i]-y[i]) > 1 {
			return true
		}
	}
	return false
}

// checkPalette asserts everything Load promises about a theme's raw keys:
// set colours unchanged, nothing taken from Fallback beyond what Load
// documents (derive again from a shifted Fallback: nothing may move),
// derived text colours readable (ANSI ones unchanged when they already
// are), Subtle readable, Dark following the colours (mode only when they
// can't tell).
func checkPalette(t *testing.T, name string, raw map[string]any, p Palette) (derived int) {
	t.Helper()
	saved := Fallback
	Fallback = shiftedFallback(t)
	alt := colours(derive(raw))
	Fallback = saved
	cs := colours(p)
	floor := min(MinColor, Contrast(p.Foreground, p.Background))
	for k, v := range cs {
		if _, ok := normHex(v); !ok || v != strings.ToLower(v) {
			t.Errorf("%s: %s = %q", name, k, v)
		}
		if want, set := setValue(raw, k); set {
			if v != want {
				t.Errorf("%s: set %s changed: %s, want %s", name, k, v, want)
			}
			continue
		}
		derived++
		if os.Getenv("THEMEDUMP") != "" {
			t.Logf("%-28s %-16s %s (contrast %.2f)", name, k, v, Contrast(v, p.Background))
		}
		if apart(v, alt[k]) {
			t.Errorf("%s: %s %s comes from Fallback (a shifted Fallback gives %s)", name, k, v, alt[k])
		}
		if k == "dark_foreground" || slices.Contains(hues, k) {
			if c := Contrast(v, p.Background); c < floor {
				t.Errorf("%s: derived %s %s has contrast %.2f", name, k, v, c)
			}
		}
		for _, a := range aliases[k] {
			if h, ok := setValue(raw, a); ok && Contrast(h, p.Background) >= MinColor {
				if v != h {
					t.Errorf("%s: %s is %s, not its first readable alias %s %s", name, k, v, a, h)
				}
				break
			}
		}
	}
	if c := Contrast(p.Subtle(), p.Background); c < min(MinSubtle, Contrast(p.Foreground, p.Background)) {
		t.Errorf("%s: Subtle %s contrast %.2f", name, p.Subtle(), c)
	}
	_, bok := setValue(raw, "background")
	_, fok := setValue(raw, "foreground")
	mode, _ := raw["mode"].(string)
	light, dark := strings.EqualFold(mode, "light"), strings.EqualFold(mode, "dark")
	switch {
	case !bok && !fok:
		if p.Dark == light {
			t.Errorf("%s: no background or foreground, mode %q, but Dark=%v", name, mode, p.Dark)
		}
	case bok != fok: // the missing one is picked to read against the other
		if c := Contrast(p.Foreground, p.Background); c < MinColor {
			t.Errorf("%s: derived %s on %s has contrast %.2f", name, p.Foreground, p.Background, c)
		}
	}
	if luminance(p.Background) == luminance(p.Foreground) && (light || dark) && p.Dark != dark {
		t.Errorf("%s: equally bright bg/fg, mode %q, but Dark=%v", name, mode, p.Dark)
	}
	if p.Dark && luminance(p.Background) > luminance(p.Foreground) || !p.Dark && luminance(p.Background) < luminance(p.Foreground) {
		t.Errorf("%s: Dark=%v with bg %s fg %s", name, p.Dark, p.Background, p.Foreground)
	}
	return derived
}

// Every theme installed on this machine (plus what Omarchy generates for a
// theme that only ships alacritty.toml) passes checkPalette. Which themes
// exist and what they hold differs per machine, so nothing here expects a
// particular theme; the ones that once loaded wrong are fixtures in
// TestModeContradictsColours, TestANSIKeysAndModeFromBackground and
// TestGeneratedLegacyTheme. THEMEDUMP=1 also logs every derived colour.
func TestInstalledThemes(t *testing.T) {
	home, _ := os.UserHomeDir()
	var files []string
	for _, g := range []string{
		"/usr/share/omarchy/themes/*/colors.toml",
		filepath.Join(home, ".config/omarchy/themes/*/colors.toml"),
		filepath.Join(home, ".local/share/omarchy/themes/*/colors.toml"),
		filepath.Join(home, ".local/state/omarchy/current/theme/colors.toml"),
	} {
		m, _ := filepath.Glob(g)
		files = append(files, m...)
	}
	legacy := writeTheme(t, "generated-legacy", generatedLegacy)
	files = append(files, legacy)
	derived := 0
	for _, f := range files {
		var raw map[string]any
		if _, err := toml.DecodeFile(f, &raw); err != nil {
			t.Logf("skip unreadable %s: %v", f, err)
			continue
		}
		t.Setenv("OMALEARN_THEME", f)
		p := Load()
		name := filepath.Base(filepath.Dir(f))
		derived += checkPalette(t, name, raw, p)
	}
	t.Logf("%d themes, %d derived colours", len(files), derived)
}

// Readable depends only on Background and Foreground: internal/arcade builds
// Palette{Background: selection, Foreground: ink} to get colours readable on
// a selection bar.
func TestReadableUsesOnlyBgFg(t *testing.T) {
	writeTheme(t, "gruvbox-light", gruvboxLight)
	full := Load()
	bare := Palette{Background: full.Background, Foreground: full.Foreground}
	for _, c := range []string{full.Yellow, full.Muted, full.Accent, "#ffffff", "#fbf1c7", "#808080", "bad"} {
		for _, m := range []float64{1.5, MinColor, MinSubtle, 7} {
			if a, b := full.Readable(c, m), bare.Readable(c, m); a != b {
				t.Errorf("Readable(%s, %.1f): full palette %s, bg+fg only %s", c, m, a, b)
			}
		}
	}
}
