package arcade

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// Test palettes: the dark fallback, two light ones (one with an orange taken
// from the dark fallback, as theme.Load does when a light theme omits it, and
// near-grey red/green like some real light themes), and a degenerate one.
func testPalettes() map[string]theme.Palette {
	light := theme.Palette{
		Name: "light", Dark: false,
		Accent: "#2f7a86", Selection: "#d5c4a1", Muted: "#a89984",
		Background: "#fbf1c7", DarkBackground: "#f2e5bc", LightBg: "#fdf6d8",
		Foreground: "#3c3836", DimForeground: "#7c6f64",
		Red: "#9d0006", Yellow: "#a8690f", Orange: "#af3a03", Green: "#686309",
		Cyan: "#3b7550", Blue: "#076678", Magenta: "#8f3f71",
	}
	sand := theme.Palette{
		Name: "sand", Dark: false,
		Accent: "#4a606c", Selection: "#c3cdcc", Muted: "#7d8a8c",
		Background: "#e4dac2", DarkBackground: "#d9cfb6", LightBg: "#eee6d1",
		Foreground: "#1c262b", DimForeground: "#475359",
		Red: "#4f585c", Yellow: "#6c6046", Orange: theme.Fallback.Orange, Green: "#505b62",
		Cyan: "#4e5a5e", Blue: "#4a606c", Magenta: "#5c5c5c",
	}
	mono := theme.Palette{Name: "mono", Dark: true}
	for _, f := range []*string{&mono.Accent, &mono.Selection, &mono.Muted, &mono.LightBg, &mono.DarkBackground,
		&mono.Foreground, &mono.DimForeground, &mono.Red, &mono.Yellow, &mono.Orange, &mono.Green,
		&mono.Cyan, &mono.Blue, &mono.Magenta} {
		*f = "#c0c0c0"
	}
	mono.Background = "#000000"
	return map[string]theme.Palette{"dark": theme.Fallback, "light": light, "sand": sand, "mono": mono}
}

var (
	dimW = []int{20, 21, 24, 30, 37, 40, 45, 52, 59, 60, 61, 72, 80, 99, 100, 120, 160, 233}
	dimH = []int{6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 22, 24, 30, 40, 64}
)

// TestDimensions renders every game in every phase and in many play states
// at many sizes and in several palettes: always exactly h lines of exactly w
// cells, and no panics.
func TestDimensions(t *testing.T) {
	for pname, pal := range testPalettes() {
		for _, info := range Games() {
			g := New(info.ID, pal, realCmds(t), 300, 21)
			d := newDriver(g)
			states := 0
			shot := func(label string) {
				states++
				for wi, w := range dimW {
					for hi, h := range dimH {
						if pname != "dark" && (wi+hi)%3 != 0 {
							continue // other palettes: a third of the sizes
						}
						checkView(t, g, w, h, fmt.Sprintf("%s/%s/%s", pname, info.ID, label))
					}
				}
				for _, sz := range [][2]int{{1, 1}, {5, 3}, {12, 4}} { // below spec: still well-formed
					checkView(t, g, sz[0], sz[1], fmt.Sprintf("%s/%s/%s tiny", pname, info.ID, label))
				}
			}
			shot("ready")
			d.key("enter")
			d.tick(3)
			shot("countdown")
			for d.c.ph == phCount {
				d.tick(1)
			}
			d.tick(2)
			shot("play")
			d.key("esc")
			shot("paused")
			d.key("esc")
			script(d, info.ID, shot)
			for d.c.ph == phPlay {
				d.tick(30)
			}
			d.tick(4)
			shot("results")
			d.tick(int(celebrate/fast) + 2)
			shot("results settled")
			d.key("right")
			d.key("enter")
			shot("done")
			if !g.Done() {
				t.Fatalf("%s: not done", info.ID)
			}
		}
	}
}

var sgr = regexp.MustCompile("\x1b\\[([0-9;]*)m")

// contrast is the WCAG contrast ratio of two colours (1 to 21).
func contrast(a, b color.Color) float64 { return theme.Contrast(hexOf(a), hexOf(b)) }

// lowContrast scans a styled frame and returns the visible glyphs whose
// foreground falls under ratio min against their background.
func lowContrast(frame string, p theme.Palette, min float64) []string {
	defFg, defBg := lipgloss.Color(p.Foreground), lipgloss.Color(p.Background)
	var bad []string
	for y, line := range strings.Split(frame, "\n") {
		fg, bg := defFg, defBg
		rest := line
		for len(rest) > 0 {
			loc := sgr.FindStringSubmatchIndex(rest)
			text := rest
			if loc != nil {
				text = rest[:loc[0]]
			}
			for _, r := range ansi.Strip(text) {
				if r == ' ' || (r >= 0x2500 && r <= 0x259f) {
					continue // box drawing and blocks (borders, gauges, big digits, redaction marks) are decoration
				}
				if c := contrast(fg, bg); c < min {
					bad = append(bad, fmt.Sprintf("row %d %q %.2f", y, string(r), c))
				}
			}
			if loc == nil {
				break
			}
			params := strings.Split(rest[loc[2]:loc[3]], ";")
			rest = rest[loc[1]:]
			for i := 0; i < len(params); i++ {
				switch params[i] {
				case "", "0":
					fg, bg = defFg, defBg
				case "39":
					fg = defFg
				case "49":
					bg = defBg
				case "38", "48":
					if i+4 < len(params) && params[i+1] == "2" {
						rgb := [3]uint8{}
						for k := range rgb {
							v, _ := strconv.Atoi(params[i+2+k])
							rgb[k] = uint8(v)
						}
						c := color.RGBA{rgb[0], rgb[1], rgb[2], 255}
						if params[i] == "38" {
							fg = c
						} else {
							bg = c
						}
						i += 4
					}
				}
			}
		}
	}
	return bad
}

// installedPalettes loads every Omarchy theme on this machine (the same
// places internal/theme's tests look), plus the synthetic test palettes.
func installedPalettes(t *testing.T) map[string]theme.Palette {
	t.Helper()
	out := testPalettes()
	delete(out, "mono")
	home, _ := os.UserHomeDir()
	var files []string
	for _, g := range []string{
		"/usr/share/omarchy/themes/*/colors.toml",
		filepath.Join(home, ".config/omarchy/themes/*/colors.toml"),
		filepath.Join(home, ".local/share/omarchy/themes/*/colors.toml"),
	} {
		m, _ := filepath.Glob(g)
		files = append(files, m...)
	}
	for _, f := range files {
		t.Setenv("OMALEARN_THEME", f)
		out[filepath.Base(filepath.Dir(f))] = theme.Load()
	}
	return out
}

// TestReadable checks that steady (non-animating) screens keep every glyph
// at 3:1 or better against its background, on every installed theme.
func TestReadable(t *testing.T) {
	for pname, pal := range installedPalettes(t) {
		for _, info := range Games() {
			g := New(info.ID, pal, realCmds(t), 100, 5)
			d := newDriver(g)
			check := func(label string) {
				t.Helper()
				for _, sz := range [][2]int{{60, 18}, {100, 30}} {
					if bad := lowContrast(g.View(sz[0], sz[1]), pal, minColor); len(bad) > 0 {
						t.Errorf("%s/%s/%s %dx%d: %d low-contrast glyphs, e.g. %v", pname, info.ID, label, sz[0], sz[1], len(bad), bad[:min(4, len(bad))])
					}
				}
			}
			check("ready")
			d.key("enter")
			for d.c.ph == phCount {
				d.tick(1)
			}
			d.tick(20)
			check("play")
			d.key("esc")
			check("paused")
			d.key("left")
			check("paused quit")
			d.key("esc")
			script(d, info.ID, func(label string) { check(label) })
			for d.c.ph == phPlay {
				d.tick(30)
			}
			d.tick(int(celebrate/fast) + 2)
			check("results")
		}
	}
}

func TestLegible(t *testing.T) {
	pals := installedPalettes(t)
	pals["mono"] = testPalettes()["mono"]
	for name, p := range pals {
		s := newSty(p)
		for i, c := range []color.Color{s.fg, s.accent, s.red, s.green, s.yellow, s.orange, s.cyan, s.blue, s.magenta} {
			if r := contrast(c, s.bg); r < minColor-0.01 && name != "mono" {
				t.Errorf("%s colour %d: contrast %.2f", name, i, r)
			}
		}
		if r := contrast(s.subtle, s.bg); r < theme.MinSubtle-0.01 && name != "mono" {
			t.Errorf("%s subtle text: contrast %.2f", name, r)
		}
		// text on the selection highlight: the header ink, and every colour
		// a selected rogue row can take
		if r := contrast(s.ink, s.sel); r < 4.5 {
			t.Errorf("%s ink on selection: contrast %.2f", name, r)
		}
		for i, c := range []color.Color{s.fg, s.dim, s.subtle, s.red, s.orange, s.blue, s.cyan, s.magenta} {
			if r := contrast(s.selCol(c), s.sel); r < minSel-0.01 {
				t.Errorf("%s colour %d on selection: contrast %.2f", name, i, r)
			}
		}
	}
}

// TestRogueSelectedRows walks the cursor over every kind of row (hog,
// stopped, zombie, job, idle, exiting, gone) on every installed theme:
// the table header and the selected row stay readable.
func TestRogueSelectedRows(t *testing.T) {
	for pname, pal := range installedPalettes(t) {
		g := New("rogue", pal, nil, 0, 8)
		d := newDriver(g)
		d.key("enter")
		for d.c.ph == phCount {
			d.tick(1)
		}
		r := d.c.g.(*rogue)
		r.nextSpawn, r.nextJob = time.Hour, time.Hour
		r.spawnNow(kPolite)
		r.spawnNow(kStubborn)
		d.key("s")
		r.spawnNow(kJob)
		par := r.spawnNow(kParent)
		d.tick(int(3 * time.Second / fast))
		r.spawnNow(kPolite)
		d.key("t")
		r.sel = par.pid
		r.spawnNow(kPolite)
		d.key("k") // overkill: the row fades out
		d.key("home")
		for range len(r.rows()) {
			for _, sz := range [][2]int{{60, 18}} {
				if bad := lowContrast(g.View(sz[0], sz[1]), pal, minColor); len(bad) > 0 {
					p := r.find(r.sel)
					t.Errorf("%s rogue %dx%d, %s selected: %d low-contrast glyphs, e.g. %v", pname, sz[0], sz[1], p.name, len(bad), bad[:min(4, len(bad))])
				}
			}
			d.key("down")
		}
	}
}

func TestLowContrastDetects(t *testing.T) {
	p := testPalettes()["light"]
	bad := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Selection)).Render("faint") +
		lipgloss.NewStyle().Foreground(lipgloss.Color(p.Foreground)).Background(lipgloss.Color(p.Background)).Render("ok")
	if got := lowContrast(bad, p, 2.3); len(got) != 5 {
		t.Fatalf("detector found %v", got)
	}
}
