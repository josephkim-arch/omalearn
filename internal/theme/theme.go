// Package theme reads the active Omarchy palette.
package theme

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Palette is an Omarchy theme's colours as "#rrggbb" strings. Palettes from
// Load always have every colour set; keys a theme leaves out are derived from
// its own colours (see Load).
type Palette struct {
	Name           string
	Dark           bool
	Accent         string `toml:"accent"`
	Selection      string `toml:"selection"`
	Muted          string `toml:"muted"`
	Background     string `toml:"background"`
	DarkBackground string `toml:"dark_background"`
	LightBg        string `toml:"lighter_background"`
	Foreground     string `toml:"foreground"`
	DimForeground  string `toml:"dark_foreground"`
	Red            string `toml:"red"`
	Yellow         string `toml:"yellow"`
	Orange         string `toml:"orange"`
	Green          string `toml:"green"`
	Cyan           string `toml:"cyan"`
	Blue           string `toml:"blue"`
	Magenta        string `toml:"magenta"`
	Mode           string `toml:"mode"`
}

// Fallback is a Tokyo Night–style palette for non-Omarchy systems.
var Fallback = Palette{
	Name: "default", Dark: true,
	Accent: "#7aa2f7", Selection: "#33467c", Muted: "#565f89",
	Background: "#1a1b26", DarkBackground: "#16161e", LightBg: "#24283b",
	Foreground: "#c0caf5", DimForeground: "#a9b1d6",
	Red: "#f7768e", Yellow: "#e0af68", Orange: "#ff9e64", Green: "#9ece6a",
	Cyan: "#7dcfff", Blue: "#7aa2f7", Magenta: "#bb9af7",
}

// Minimum contrast ratios (WCAG formula) against Background.
const (
	MinColor  = 3.0 // colours Load derives for keys a theme leaves out
	MinSubtle = 3.5 // Subtle(): secondary text
)

// Path is the active theme's colors.toml.
func Path() string {
	if p := os.Getenv("OMALEARN_THEME"); p != "" {
		return p
	}
	return filepath.Join(os.Getenv("HOME"), ".local/state/omarchy/current/theme/colors.toml")
}

// ModTime returns the palette file's mtime (zero if absent).
func ModTime() time.Time {
	st, err := os.Stat(Path())
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

// Load returns the active Omarchy palette, or Fallback if there is none.
//
// Colours the theme sets under their own names (red, accent, muted, ...) are
// used exactly as they are. Everything else is derived from the theme's own
// colours, never from the dark Fallback:
//   - red..magenta: the first of the ANSI keys (color1..color6, then
//     bright_red... / color9..color14) that is readable already, else the
//     first one set; if all are missing, Fallback's hue angle with the
//     average saturation and lightness of the colours the theme does set
//   - orange: bright_orange, else the midpoint of red and yellow
//   - accent: blue; dark_foreground: foreground faded 30% toward the
//     background
//   - muted: color8, else between foreground and background; selection:
//     selection_background, else accent faded into the background;
//     dark_background / lighter_background: background
//
// The derived text colours (red..magenta, orange, accent, dark_foreground),
// including ones taken from ANSI keys, reach MinColor contrast: the hues by
// moving their lightness toward the foreground's (hue and saturation kept,
// so yellow stays yellow), dark_foreground by Readable's pull toward the
// foreground. Muted and the backgrounds are decoration and stay as they are;
// use Subtle for secondary text. Values that aren't "#rgb"/"#rrggbb" count
// as missing.
//
// A theme that sets only one of background and foreground gets, for the
// other, whichever of Fallback's background and foreground contrasts more
// with it; one that sets neither gets Fallback's pair, swapped when mode is
// "light". Dark then follows the luminance of background against foreground;
// the mode key decides only when the two are equally bright (so a theme whose
// mode contradicts its own colours still gets the right one).
func Load() Palette {
	b, err := os.ReadFile(Path())
	if err != nil {
		return Fallback
	}
	var raw map[string]any
	if _, err := toml.Decode(string(b), &raw); err != nil {
		return Fallback
	}
	p := derive(raw)
	p.Name = filepath.Base(filepath.Dir(Path()))
	return p
}

// derive builds a complete palette from a theme's raw keys.
func derive(raw map[string]any) Palette {
	get := func(keys ...string) string {
		for _, k := range keys {
			if s, ok := raw[k].(string); ok {
				if h, ok := normHex(s); ok {
					return h
				}
			}
		}
		return ""
	}
	p := Palette{Mode: strings.TrimSpace(fmt.Sprint(raw["mode"]))}
	if p.Mode == "<nil>" {
		p.Mode = ""
	}

	// the missing one of background/foreground: whichever of Fallback's pair
	// reads better against the one the theme sets
	other := func(set string) string {
		if Contrast(Fallback.Background, set) >= Contrast(Fallback.Foreground, set) {
			return Fallback.Background
		}
		return Fallback.Foreground
	}
	mode := strings.ToLower(p.Mode)
	p.Background, p.Foreground = get("background"), get("foreground")
	switch {
	case p.Background == "" && p.Foreground == "":
		p.Background, p.Foreground = Fallback.Background, Fallback.Foreground
		if mode == "light" {
			p.Background, p.Foreground = Fallback.Foreground, Fallback.Background
		}
	case p.Background == "":
		p.Background = other(p.Foreground)
	case p.Foreground == "":
		p.Foreground = other(p.Background)
	}
	switch lb, lf := luminance(p.Background), luminance(p.Foreground); {
	case lb != lf:
		p.Dark = lb < lf
	case mode == "light":
		p.Dark = false
	case mode == "dark":
		p.Dark = true
	default:
		p.Dark = lb < 0.4
	}

	readable := func(hex string) string { return p.Readable(hex, MinColor) }
	readableHue := func(hex string) string { return p.readableHue(hex, MinColor) }
	// A hue the theme lacks entirely takes Fallback's hue angle with the
	// saturation and lightness of the theme's own colours, so it fits in.
	var refs []string
	for _, k := range []string{"red", "yellow", "orange", "green", "cyan", "blue", "magenta", "accent",
		"color1", "color2", "color3", "color4", "color5", "color6"} {
		if h := get(k); h != "" {
			refs = append(refs, h)
		}
	}
	sat, light := 0.55, 0.65
	if !p.Dark {
		light = 0.4
	}
	if len(refs) > 0 {
		sat, light = 0, 0
		for _, h := range refs {
			_, s, l := hsl(h)
			sat, light = sat+s/float64(len(refs)), light+l/float64(len(refs))
		}
	}
	// hue: the theme's named colour as is; else the first of its ANSI
	// aliases that is readable already, or the first one made readable, or
	// a colour in the theme's style made readable.
	hue := func(fallback, name string, aliases ...string) string {
		if h := get(name); h != "" {
			return h
		}
		for _, a := range aliases {
			if h := get(a); h != "" && Contrast(h, p.Background) >= MinColor {
				return h
			}
		}
		if h := get(aliases...); h != "" {
			return readableHue(h)
		}
		hh, _, _ := hsl(fallback)
		return readableHue(fromHSL(hh, sat, light))
	}
	p.Red = hue(Fallback.Red, "red", "color1", "bright_red", "color9")
	p.Green = hue(Fallback.Green, "green", "color2", "bright_green", "color10")
	p.Yellow = hue(Fallback.Yellow, "yellow", "color3", "bright_yellow", "color11")
	p.Blue = hue(Fallback.Blue, "blue", "color4", "bright_blue", "color12")
	p.Magenta = hue(Fallback.Magenta, "magenta", "color5", "bright_magenta", "color13")
	p.Cyan = hue(Fallback.Cyan, "cyan", "color6", "bright_cyan", "color14")
	if p.Orange = get("orange"); p.Orange == "" {
		if p.Orange = get("bright_orange"); p.Orange == "" {
			p.Orange = Mix(p.Red, p.Yellow, 0.5)
		}
		p.Orange = readableHue(p.Orange)
	}
	if p.Accent = get("accent"); p.Accent == "" {
		p.Accent = readableHue(p.Blue)
	}
	if p.Muted = get("muted", "color8"); p.Muted == "" {
		p.Muted = Mix(p.Foreground, p.Background, 0.55)
	}
	if p.Selection = get("selection", "selection_background"); p.Selection == "" {
		p.Selection = Mix(p.Accent, p.Background, 0.65)
	}
	if p.DimForeground = get("dark_foreground"); p.DimForeground == "" {
		p.DimForeground = readable(Mix(p.Foreground, p.Background, 0.3))
	}
	if p.DarkBackground = get("dark_background"); p.DarkBackground == "" {
		p.DarkBackground = p.Background
	}
	if p.LightBg = get("lighter_background"); p.LightBg == "" {
		p.LightBg = p.Background
	}
	return p
}

// Subtle is the colour for secondary text (hints, captions, key help): the
// theme's Muted, pulled toward Foreground until it has MinSubtle contrast
// against Background. Use it instead of Muted for anything people need to
// read: Muted is below 3:1 on most Omarchy themes. Muted stays fine for
// rules, borders and other decoration.
func (p Palette) Subtle() string { return p.Readable(p.Muted, MinSubtle) }

// readableHue is Readable for a derived hue: it moves hex's lightness toward
// the foreground's side, keeping its hue and saturation, to the nearest
// value with min contrast against Background, so a pale yellow becomes a
// darker yellow rather than a khaki mix with the text colour. Where no
// lightness gets there, it is Readable.
func (p Palette) readableHue(hex string, min float64) string {
	c, ok := normHex(hex)
	if !ok || Contrast(c, p.Background) >= min {
		return p.Readable(hex, min)
	}
	h, s, l := hsl(c)
	reaches := func(l float64) bool { return Contrast(fromHSL(h, s, l), p.Background) >= min }
	good, bad := 0.0, l // darker, on a light theme
	if luminance(p.Foreground) > luminance(p.Background) {
		good = 1
	}
	if !reaches(good) {
		return p.Readable(hex, min)
	}
	for range 24 {
		if mid := (good + bad) / 2; reaches(mid) {
			good = mid
		} else {
			bad = mid
		}
	}
	return fromHSL(h, s, good)
}

// Readable returns hex pulled toward Foreground (in 10% steps) until its
// contrast against Background is at least min. Colours that already have it
// come back unchanged; if even Foreground falls short, Foreground is returned.
// Unparseable palette colours fall back to Fallback's.
func (p Palette) Readable(hex string, min float64) string {
	bg, fg := orDefault(p.Background, Fallback.Background), orDefault(p.Foreground, Fallback.Foreground)
	c, ok := normHex(hex)
	if !ok {
		return fg
	}
	if Contrast(c, bg) >= min {
		return c
	}
	for i := 1; i <= 10; i++ {
		if m := Mix(c, fg, float64(i)/10); Contrast(m, bg) >= min {
			return m
		}
	}
	return fg
}

func orDefault(hex, def string) string {
	if h, ok := normHex(hex); ok {
		return h
	}
	return def
}

// Mix blends hex colour a toward b by t (0 = a, 1 = b) and returns "#rrggbb".
// An unparseable input yields the other one.
func Mix(a, b string, t float64) string {
	ar, aok := rgb(a)
	br, bok := rgb(b)
	switch {
	case !aok && !bok:
		return ""
	case !aok:
		return hexOf(br)
	case !bok:
		return hexOf(ar)
	}
	t = math.Max(0, math.Min(1, t))
	var m [3]float64
	for i := range m {
		m[i] = ar[i]*(1-t) + br[i]*t
	}
	return hexOf(m)
}

// Contrast is the WCAG contrast ratio of two hex colours (1 to 21); 1 if
// either doesn't parse.
func Contrast(a, b string) float64 {
	if _, ok := normHex(a); !ok {
		return 1
	}
	if _, ok := normHex(b); !ok {
		return 1
	}
	la, lb := luminance(a), luminance(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

func luminance(hex string) float64 {
	c, _ := rgb(hex)
	lin := func(x float64) float64 {
		x /= 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c[0]) + 0.7152*lin(c[1]) + 0.0722*lin(c[2])
}

// normHex accepts "#rgb" or "#rrggbb" (any case, surrounding space) and
// returns lowercase "#rrggbb".
func normHex(s string) (string, bool) {
	c, ok := rgb(s)
	if !ok {
		return "", false
	}
	return hexOf(c), true
}

func rgb(s string) ([3]float64, bool) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") {
		return [3]float64{}, false
	}
	s = s[1:]
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return [3]float64{}, false
	}
	var v [3]float64
	for i := range v {
		x, err := strconv.ParseUint(s[2*i:2*i+2], 16, 8)
		if err != nil {
			return [3]float64{}, false
		}
		v[i] = float64(x)
	}
	return v, true
}

func hexOf(c [3]float64) string {
	b := func(x float64) int { return int(math.Round(math.Max(0, math.Min(255, x)))) }
	return fmt.Sprintf("#%02x%02x%02x", b(c[0]), b(c[1]), b(c[2]))
}

// hsl converts a hex colour to hue (degrees), saturation and lightness (0-1).
func hsl(hex string) (h, s, l float64) {
	c, _ := rgb(hex)
	r, g, b := c[0]/255, c[1]/255, c[2]/255
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (mx + mn) / 2
	d := mx - mn
	if d == 0 {
		return 0, 0, l
	}
	s = d / (1 - math.Abs(2*l-1))
	switch mx {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s, l
}

func fromHSL(h, s, l float64) string {
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - c/2
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return hexOf([3]float64{(r + m) * 255, (g + m) * 255, (b + m) * 255})
}
