package fx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// FXDUMP=<dir> writes effect frames (ANSI) for eyeballing; FXLIGHT=1 uses
// the live (light) palette instead of the dark fallback.
func TestDumpFrames(t *testing.T) {
	dir := os.Getenv("FXDUMP")
	if dir == "" {
		t.Skip()
	}
	p := theme.Fallback
	if os.Getenv("FXLIGHT") != "" {
		p = theme.Load()
	}
	w, h := 100, 30
	mk := map[string]func() Effect{
		"rain":      func() Effect { return NewMatrixRain(w, h, p, 1) },
		"stars":     func() Effect { return NewStarfield(w, h, p, 1) },
		"warp":      func() Effect { s := NewWarp(w, h, p, 1); s.Speed = 2.2; return s },
		"plasma":    func() Effect { return NewPlasma(w, h, p) },
		"plasmas":   func() Effect { s := NewPlasmaField(w, h, p); s.Smooth = true; return s },
		"confetti":  func() Effect { return NewConfetti(w, h, p, 1, w/2, h-4) },
		"fireworks": func() Effect { return NewFireworks(w, h, p, 1) },
		"fire":      func() Effect { return NewFire(w, h, p, 1) },
	}
	for name, f := range mk {
		e := f()
		c := NewCanvas(w, h)
		el := 0.0
		for _, at := range []float64{0.3, 0.8, 1.5, 2.2, 3.0} {
			for el < at {
				e.Step(33 * time.Millisecond)
				el += 0.033
			}
			c.Clear()
			e.Draw(c)
			os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s_%.1f.txt", name, at)), []byte(c.String()), 0o644)
		}
	}
	c := NewCanvas(w, 20)
	lines := BigText("OMALEARN 42!")
	c.Paint(1, 1, lines, GradientFunc(BigWidth("OMALEARN 42!"), 6, Hex(p.Accent), Hex(p.Magenta)), false)
	l2 := BigText("SHINE")
	c.Paint(1, 8, l2, ShimmerFunc(BigWidth("SHINE"), 6, GradientFunc(BigWidth("SHINE"), 6, Hex(p.Accent), Hex(p.Magenta)), Hex(p.Foreground), 0.5), false)
	c.Text(1, 15, Decode("learn the Omarchy command line by doing it", 0.5, 3), Hex(p.Foreground))
	os.WriteFile(filepath.Join(dir, "text.txt"), []byte(c.String()+"\n"+Rainbow(BigText("RAINBOW"), p, 0)), 0o644)
	fmt.Println(strings.Join(BigText("OMALEARN"), "\n"))
}
