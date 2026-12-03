package fx

import (
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"omalearn/internal/theme"
)

var sizes = [][2]int{{20, 6}, {60, 18}, {120, 40}, {233, 64}}

func checkFrame(t *testing.T, name string, s string, w, h int) {
	t.Helper()
	lines := strings.Split(s, "\n")
	if len(lines) != h {
		t.Fatalf("%s %dx%d: %d lines, want %d", name, w, h, len(lines), h)
	}
	for i, l := range lines {
		if lw := ansi.StringWidth(l); lw != w {
			t.Fatalf("%s %dx%d: line %d width %d, want %d: %q", name, w, h, i, lw, w, l)
		}
	}
}

func palettes() []theme.Palette {
	light := theme.Palette{Name: "paper", Dark: false, Mode: "light",
		Accent: "#b9501a", Selection: "#eac8a0", Muted: "#8c9078", Background: "#dde0c6",
		DarkBackground: "#d1d5b8", LightBg: "#ebeed8", Foreground: "#171a14", DimForeground: "#4b5040",
		Red: "#a8392c", Yellow: "#8a6212", Orange: "#a64212", Green: "#4a6420",
		Cyan: "#1f6a68", Blue: "#3d5878", Magenta: "#7a4262"}
	return []theme.Palette{theme.Fallback, light, {}} // {} = empty palette must not panic
}

func effects(w, h int, p theme.Palette, seed int64) map[string]Effect {
	warp := NewWarp(w, h, p, seed)
	warp.Speed = 3
	sm := NewPlasmaField(w, h, p)
	sm.Smooth = true
	return map[string]Effect{
		"rain":      NewMatrixRain(w, h, p, seed),
		"stars":     NewStarfield(w, h, p, seed),
		"warp":      warp,
		"plasma":    NewPlasma(w, h, p),
		"plasma2":   sm,
		"confetti":  NewConfetti(w, h, p, seed, w/2, h-1),
		"confetti0": NewConfetti(w, h, p, seed, 0, 0),
		"fireworks": NewFireworks(w, h, p, seed),
		"fire":      NewFire(w, h, p, seed),
	}
}

func TestEffectsFrames(t *testing.T) {
	for _, p := range palettes() {
		for _, sz := range sizes {
			w, h := sz[0], sz[1]
			for name, e := range effects(w, h, p, 42) {
				c := NewCanvas(w, h)
				for i := 0; i < 160; i++ {
					e.Step(33 * time.Millisecond)
					if i%7 == 0 {
						c.Clear()
						e.Draw(c)
						checkFrame(t, name, c.String(), w, h)
					}
				}
			}
		}
	}
}

func TestEffectsResizeAndOddSteps(t *testing.T) {
	p := theme.Fallback
	for name, e := range effects(30, 10, p, 3) {
		for i, sz := range [][2]int{{0, 0}, {1, 1}, {20, 6}, {233, 64}, {5, 40}} {
			e.Resize(sz[0], sz[1])
			e.Step(-time.Second)
			e.Step(10 * time.Second) // clamped
			e.Step(0)
			c := NewCanvas(sz[0], sz[1])
			e.Draw(c)
			if sz[1] > 0 {
				checkFrame(t, name, c.String(), sz[0], sz[1])
			}
			_ = i
		}
		// drawing onto a canvas of a different size than the effect must not panic
		e.Resize(50, 20)
		e.Draw(NewCanvas(20, 6))
		e.Draw(NewCanvas(120, 40))
	}
}

func TestEffectsDeterministic(t *testing.T) {
	a := effects(60, 18, theme.Fallback, 9)
	b := effects(60, 18, theme.Fallback, 9)
	for name := range a {
		ca, cb := NewCanvas(60, 18), NewCanvas(60, 18)
		for i := 0; i < 45; i++ {
			a[name].Step(33 * time.Millisecond)
			b[name].Step(33 * time.Millisecond)
		}
		a[name].Draw(ca)
		b[name].Draw(cb)
		if ca.String() != cb.String() {
			t.Errorf("%s not deterministic for equal seeds", name)
		}
	}
}

func TestFiniteEffectsEnd(t *testing.T) {
	p := theme.Fallback
	run := func(e Effect, secs float64) {
		for el := 0.0; el < secs; el += 0.033 {
			e.Step(33 * time.Millisecond)
		}
	}
	for name, e := range effects(80, 24, p, 1) {
		finite := name == "confetti" || name == "confetti0" || name == "fireworks"
		run(e, 1.5)
		if e.Done() {
			t.Errorf("%s done too early", name)
		}
		run(e, 3.0)
		if e.Done() != finite {
			t.Errorf("%s Done()=%v after 4.5s, want %v", name, e.Done(), finite)
		}
	}
}

func TestCanvasBasics(t *testing.T) {
	c := NewCanvas(10, 3)
	red := Hex("#ff0000")
	c.Text(-2, 0, "hello world", red) // clipped left and right
	c.Text(8, 1, "日本", red)           // wide rune at the edge degrades
	c.Text(0, 2, "a日b\x01́c", nil)
	c.Set(100, 100, 'x', red) // out of bounds
	c.Lines(3, 0, []string{"  Z"}, Hex("#00ff00"))
	checkFrame(t, "canvas", c.String(), 10, 3)
	if got := ansi.Strip(c.Row(0)); got != "llo wZrld " {
		t.Errorf("row0 = %q", got)
	}
	// overwriting half of a wide rune must keep the width
	c.Text(0, 1, "日日日日日", red)
	c.Set(1, 1, 'x', red)
	c.Set(4, 1, 'y', red)
	checkFrame(t, "canvas-wide", c.String(), 10, 3)
	if NewCanvas(0, 0).String() != "" {
		t.Error("empty canvas should render empty")
	}
	// plain cells produce no escapes at all
	p := NewCanvas(4, 2)
	p.Text(0, 0, "ab", nil)
	if s := p.String(); s != "ab  \n    " {
		t.Errorf("plain render = %q", s)
	}
}

func TestCanvasCoalesces(t *testing.T) {
	c := NewCanvas(40, 1)
	c.Text(0, 0, strings.Repeat("x", 40), Hex("#123456"))
	s := c.String()
	if n := strings.Count(s, "\x1b["); n != 2 { // one SGR + final reset
		t.Errorf("want 2 escapes for a single-style run, got %d: %q", n, s)
	}
}

func TestOverlay(t *testing.T) {
	base := "\x1b[31mred text here\x1b[0m and more\n\x1b[1;44mbold on blue\x1b[0m\nshort"
	c := NewCanvas(30, 4)
	c.Set(2, 0, '*', Hex("#ffff00"))
	c.Set(29, 1, '#', Hex("#00ffff"))
	c.Set(0, 3, '@', nil)
	out := Overlay(base, c)
	checkFrame(t, "overlay", out, 30, 4)
	lines := strings.Split(ansi.Strip(out), "\n")
	if !strings.HasPrefix(lines[0], "re*") || !strings.HasSuffix(lines[1], "#") || lines[3][0] != '@' {
		t.Errorf("overlay content wrong: %q", lines)
	}
}

func TestFont(t *testing.T) {
	for _, set := range []map[rune][]string{glyphs, glyphs2} {
		for r, g := range set {
			for _, row := range g {
				if utf8.RuneCountInString(row) != utf8.RuneCountInString(g[0]) {
					t.Errorf("glyph %q rows differ in width", r)
				}
				for _, x := range row {
					if runeWidth(x) != 1 {
						t.Errorf("glyph %q has non-width-1 rune %q", r, x)
					}
				}
			}
		}
	}
	for _, r := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 .!?-+:/;" {
		if _, ok := glyphs[r]; !ok {
			t.Errorf("missing glyph %q", r)
		}
	}
	for _, s := range []string{"OMALEARN", "hello world!", "a~b", ""} {
		rows := BigText(s)
		if len(rows) != BigRows {
			t.Fatalf("BigText(%q) rows=%d", s, len(rows))
		}
		for _, r := range rows {
			if ansi.StringWidth(r) != BigWidth(s) {
				t.Errorf("BigText(%q) width %d != BigWidth %d", s, ansi.StringWidth(r), BigWidth(s))
			}
		}
		r2 := BigTextScale(s, 2)
		if len(r2) != 11 || ansi.StringWidth(r2[0]) != BigWidthScale(s, 2) {
			t.Errorf("BigTextScale(%q,2) shape wrong", s)
		}
	}
}

func TestTextHelpers(t *testing.T) {
	target := "learn the Omarchy\ncommand line"
	if Decode(target, 1, 5) != target {
		t.Error("Decode at 1 must return target")
	}
	prev := 0
	for p := 0.0; p <= 1.0; p += 0.05 {
		for seed := int64(0); seed < 3; seed++ {
			d := Decode(target, p, seed)
			if utf8.RuneCountInString(d) != utf8.RuneCountInString(target) {
				t.Fatal("Decode changed rune count")
			}
			n := 0
			tr := []rune(target)
			for i, r := range []rune(d) {
				if (tr[i] == ' ' || tr[i] == '\n') && r != tr[i] {
					t.Fatal("Decode must preserve spaces/newlines")
				}
				if p >= RevealAt(i, len(tr)) && r != tr[i] {
					t.Fatal("revealed rune not final")
				}
				if r == tr[i] {
					n++
				}
			}
			_ = n
		}
		// revealed count is monotonic in progress (independent of seed)
		cnt := 0
		for i := range []rune(target) {
			if p >= RevealAt(i, len([]rune(target))) {
				cnt++
			}
		}
		if cnt < prev {
			t.Fatal("reveal not monotonic")
		}
		prev = cnt
	}
	if Typewriter("héllo", 2) != "hé" || Typewriter("hi", 9) != "hi" || Typewriter("hi", -1) != "" {
		t.Error("Typewriter wrong")
	}
	g := Glitch("hello world", 0.5, 1)
	if utf8.RuneCountInString(g) != 11 || g[5] != ' ' {
		t.Errorf("Glitch = %q", g)
	}
	if Glitch("abc", 0, 1) != "abc" {
		t.Error("Glitch 0 must be identity")
	}
	p := theme.Fallback
	lines := BigText("HI")
	for _, s := range []string{
		Gradient(lines, Hex(p.Accent), Hex(p.Magenta)),
		Rainbow(lines, p, 0.3),
		Shimmer(lines, Hex(p.Accent), Hex(p.Foreground), 0.5),
	} {
		checkFrame(t, "styled", s, BigWidth("HI"), BigRows)
	}
	if Blend(nil, nil, 0.5) != nil || Blend(Hex("#000000"), nil, 0.5) == nil {
		t.Error("Blend nil handling")
	}
	if got := toRGBA(Blend(Hex("#000000"), Hex("#ffffff"), 0.5)); got != (color.RGBA{128, 128, 128, 255}) {
		t.Errorf("Blend mid = %v", got)
	}
}

func BenchmarkCanvasString200x60(b *testing.B) {
	p := theme.Fallback
	c := NewCanvas(200, 60)
	pl := NewPlasmaField(200, 60, p)
	pl.Smooth = true
	pl.Step(time.Second)
	pl.Draw(c)
	r := NewRain(200, 60, p, 1)
	for i := 0; i < 60; i++ {
		r.Step(33 * time.Millisecond)
	}
	r.Draw(c)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = c.String()
	}
}

func BenchmarkRainFrame200x60(b *testing.B) {
	c := NewCanvas(200, 60)
	r := NewRain(200, 60, theme.Fallback, 1)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r.Step(33 * time.Millisecond)
		c.Clear()
		r.Draw(c)
		_ = c.String()
	}
}

// Drawing must not advance any simulation state: a viewer that redraws more
// often than it steps sees the same frames.
func TestDrawIsPure(t *testing.T) {
	a := effects(60, 18, theme.Fallback, 5)
	b := effects(60, 18, theme.Fallback, 5)
	for name := range a {
		ca, cb := NewCanvas(60, 18), NewCanvas(60, 18)
		for i := 0; i < 90; i++ {
			a[name].Step(33 * time.Millisecond)
			b[name].Step(33 * time.Millisecond)
			ca.Clear()
			a[name].Draw(ca)
			cb.Clear()
			b[name].Draw(cb)
			b[name].Draw(cb)
			b[name].Draw(cb)
			if ca.String() != cb.String() {
				t.Fatalf("%s: frame %d depends on draw count", name, i)
			}
		}
	}
}

func TestFireworksFadeOut(t *testing.T) {
	f := NewFireworks(120, 40, theme.Fallback, 3)
	c := NewCanvas(120, 40)
	peak := 0
	for !f.Done() {
		f.Step(33 * time.Millisecond)
		c.Clear()
		f.Draw(c)
		lit := 0
		for _, cl := range c.Cells {
			if cl.R != 0 {
				lit++
			}
		}
		peak = max(peak, lit)
	}
	if peak == 0 {
		t.Fatal("fireworks never lit")
	}
	// last frame before Done: (near) dark, no abrupt pop
	pf := PaletteColors(theme.Fallback)
	for _, cl := range c.Cells {
		if cl.R == 0 {
			continue
		}
		fg := toRGBA(cl.Fg)
		d := max(absd(fg.R, pf.Bg.R), absd(fg.G, pf.Bg.G), absd(fg.B, pf.Bg.B))
		if d > 40 {
			t.Fatalf("bright spark (%v) on the final frame", fg)
		}
	}
}

func absd(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func TestOverlayResumesStyle(t *testing.T) {
	base := "\x1b[31mred text here\x1b[0m"
	c := NewCanvas(20, 1)
	c.Set(2, 0, '*', Hex("#ffff00"))
	out := Overlay(base, c)
	i := strings.Index(out, "*")
	rest := out[i:]
	j := strings.Index(rest, " text here")
	if j < 0 || !strings.Contains(rest[:j], "\x1b[31m") {
		t.Fatalf("style not resumed after overlay cell: %q", out)
	}
}

func BenchmarkOverlayConfetti200x60(b *testing.B) {
	p := theme.Fallback
	// a styled base frame: a colour change every 7 cells
	var sb strings.Builder
	for y := 0; y < 60; y++ {
		for x := 0; x < 200; x += 7 {
			fmt.Fprintf(&sb, "\x1b[38;2;%d;100;200mabcdefg", (x*3)%256)
		}
		sb.WriteString("\x1b[0m")
		if y < 59 {
			sb.WriteByte('\n')
		}
	}
	base := sb.String()
	cf := NewConfettiBurst(200, 60, p, 1, 100, 50)
	for i := 0; i < 20; i++ {
		cf.Step(33 * time.Millisecond)
	}
	c := NewCanvas(200, 60)
	cf.Draw(c)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Overlay(base, c)
	}
}
