package eggs

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// EGGAUDIT=1 go test -run Audit -v ./internal/eggs
//
// Renders every animated egg and every mascot mood with every installed
// Omarchy palette and reports how many drawn cells fall below a contrast
// ratio against what's behind them. Bold cells are the ones meant to be read
// (heads, labels, text); plain ones are often deliberate fades.
func TestAudit(t *testing.T) {
	if os.Getenv("EGGAUDIT") == "" {
		t.Skip("set EGGAUDIT=1")
	}
	var files []string
	for _, g := range []string{"/usr/share/omarchy/themes/*/colors.toml", os.ExpandEnv("$HOME/.config/omarchy/themes/*/colors.toml")} {
		m, _ := filepath.Glob(g)
		files = append(files, m...)
	}
	type row struct {
		theme, what  string
		light        bool
		boldLow, low float64 // share of bold cells < 2.5, share of all cells < 1.5
		minFace      float64
	}
	var rows []row
	for _, f := range files {
		t.Setenv("OMALEARN_THEME", f)
		p := theme.Load()
		name := filepath.Base(filepath.Dir(f))
		bg := col(p.Background)
		for _, id := range All() {
			e, _ := Match(samples[id][0], p, 5)
			a, ok := e.Anim.(*anim)
			if !ok {
				continue
			}
			var bold, boldLow, all, low int
			for tk := 0; float64(tk)*frameDur.Seconds() < a.length(); tk += 5 {
				g := newGrid(76, 8)
				a.draw(g, float64(tk)*frameDur.Seconds())
				for _, c := range g.c {
					if c.r == ' ' || c.r == 0 {
						continue
					}
					fgc, bgc := c.fg, c.bg
					if fgc == nil {
						fgc = col(p.Foreground)
					}
					if bgc == nil {
						bgc = bg
					}
					cr := contrast(fgc, bgc)
					all++
					if cr < 1.5 {
						low++
					}
					if c.bold {
						bold++
						if cr < 2.5 {
							boldLow++
						}
					}
				}
			}
			rows = append(rows, row{name, id, !p.Dark, pct(boldLow, bold), pct(low, all), 0})
		}
		for _, m := range mascot.Moods {
			minC := 99.0
			for f := 0; f < mascot.Frames(m); f++ {
				for y, r := range mascot.Glyphs(m, f, p) {
					for _, c := range r {
						if c.R == ' ' || c.Fg == nil {
							continue
						}
						b := c.Bg
						if b == nil {
							b = bg
						}
						if cr := contrast(c.Fg, b); cr < minC && y == 2 {
							minC = cr // face row: must be legible
						}
					}
				}
			}
			rows = append(rows, row{name, "dhh-" + m.String(), !p.Dark, 0, 0, minC})
		}
	}
	// worst offenders
	sort.Slice(rows, func(i, j int) bool { return rows[i].boldLow+rows[i].low > rows[j].boldLow+rows[j].low })
	var b strings.Builder
	fmt.Fprintln(&b, "worst egg/theme pairs (bold<2.5 %, all<1.5 %):")
	for _, r := range rows[:min(25, len(rows))] {
		fmt.Fprintf(&b, "  %-8s %-28s %-10s %5.1f %5.1f\n", map[bool]string{true: "light", false: "dark"}[r.light], r.theme, r.what, r.boldLow, r.low)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].minFace < rows[j].minFace })
	fmt.Fprintln(&b, "lowest mascot face contrast:")
	n := 0
	for _, r := range rows {
		if strings.HasPrefix(r.what, "dhh-") && n < 15 {
			fmt.Fprintf(&b, "  %-8s %-28s %-12s %.2f\n", map[bool]string{true: "light", false: "dark"}[r.light], r.theme, r.what, r.minFace)
			n++
		}
	}
	t.Log("\n" + b.String())
}

func pct(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return 100 * float64(a) / float64(b)
}
