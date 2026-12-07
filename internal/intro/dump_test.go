package intro

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// FXDUMP=<dir> writes intro frames (ANSI) at fixed timestamps for eyeballing.
// FXSIZE=WxH overrides 120x40; FXLIGHT=1 uses the live palette.
func TestDumpIntro(t *testing.T) {
	dir := os.Getenv("FXDUMP")
	if dir == "" {
		t.Skip()
	}
	p := theme.Fallback
	if os.Getenv("FXLIGHT") != "" {
		p = theme.Load()
	}
	w, h := 120, 40
	if s := os.Getenv("FXSIZE"); s != "" {
		fmt.Sscanf(s, "%dx%d", &w, &h)
	}
	for _, short := range []bool{false, true} {
		m := New(p, Options{Short: short, Version: "0.4.0", Name: "jk", Greeting: "Lv 4 · 7-day streak", Tracks: 13, Seed: 7})
		m.View(w, h)
		el := 0.0
		for _, at := range []float64{0.3, 0.9, 1.4, 1.8, 2.4, 2.75, 3.0, 3.3, 3.6, 4.0, 4.4, 5.0, 5.6} {
			if short && at > 2 {
				break
			}
			if short {
				at /= 2.5
			}
			for el < at {
				m.Advance(33 * time.Millisecond)
				el += 0.033
			}
			name := fmt.Sprintf("intro_%v_%04.2f.txt", short, at)
			os.WriteFile(filepath.Join(dir, name), []byte(m.View(w, h)), 0o644)
		}
	}
}
