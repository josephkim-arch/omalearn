package intro

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

var sizes = [][2]int{{20, 6}, {60, 18}, {120, 40}, {233, 64}}

func check(t *testing.T, s string, w, h int, at time.Duration) {
	t.Helper()
	lines := strings.Split(s, "\n")
	if len(lines) != h {
		t.Fatalf("%dx%d at %v: %d lines", w, h, at, len(lines))
	}
	for i, l := range lines {
		if lw := ansi.StringWidth(l); lw != w {
			t.Fatalf("%dx%d at %v: line %d width %d: %q", w, h, at, i, lw, l)
		}
	}
}

func opts(short bool) Options {
	return Options{Short: short, Version: "0.4.0", Name: "learner", Greeting: "Lv 4 · 7-day streak", Tracks: 13, Seed: 11}
}

func TestViewDimensions(t *testing.T) {
	light := theme.Fallback
	light.Dark, light.Background, light.Foreground = false, "#f4f1e8", "#202020"
	for _, p := range []theme.Palette{theme.Fallback, light} {
		for _, short := range []bool{false, true} {
			for _, sz := range sizes {
				w, h := sz[0], sz[1]
				m := New(p, opts(short))
				for i := 0; !m.Ready() && i < 400; i++ {
					if i%3 == 0 {
						check(t, m.View(w, h), w, h, m.Elapsed())
					}
					m.Advance(33 * time.Millisecond)
				}
				if !m.Ready() {
					t.Fatalf("intro (short=%v) never reached ready prompt", short)
				}
				// Linger on "press any key" — must not auto-skip.
				for i := 0; i < 60; i++ {
					m.Advance(33 * time.Millisecond)
				}
				if m.Done() {
					t.Fatalf("intro (short=%v) auto-finished without a key press", short)
				}
				check(t, m.View(w, h), w, h, m.Elapsed())
				m.Skip()
				check(t, m.View(w, h), w, h, m.Elapsed())
			}
		}
	}
}

func TestOddSizesAndResize(t *testing.T) {
	m := New(theme.Fallback, opts(false))
	for i := 0; i < 220; i++ {
		w, h := 20+(i*37)%220, 6+(i*13)%60
		check(t, m.View(w, h), w, h, m.Elapsed())
		m.Advance(33 * time.Millisecond)
	}
	// degenerate sizes must not panic
	m.View(1, 1)
	m.View(0, 0)
	_ = New(theme.Palette{}, Options{}).View(30, 8)
}

func TestTimeline(t *testing.T) {
	for _, c := range []struct {
		short    bool
		min, max float64
	}{{false, 4.5, 5.6}, {true, 1.0, 1.5}} {
		m := New(theme.Fallback, opts(c.short))
		m.View(80, 24)
		for !m.Ready() {
			m.Advance(33 * time.Millisecond)
		}
		if s := m.Elapsed().Seconds(); s < c.min || s > c.max {
			t.Errorf("short=%v reached ready at %.2fs, want %.1f-%.1f", c.short, s, c.min, c.max)
		}
		// Must stay on "press any key" until a key is pressed (even 10s later).
		for i := 0; i < 300; i++ {
			m.Advance(33 * time.Millisecond)
		}
		if m.Done() {
			t.Errorf("short=%v auto-dismissed without key press", c.short)
		}
	}
}

func TestDeterministic(t *testing.T) {
	a, b := New(theme.Fallback, opts(false)), New(theme.Fallback, opts(false))
	for i := 0; i < 150; i++ {
		if a.View(120, 40) != b.View(120, 40) {
			t.Fatalf("frames differ at step %d", i)
		}
		a.Advance(33 * time.Millisecond)
		b.Advance(33 * time.Millisecond)
	}
}

func TestKeySkipsAndTicks(t *testing.T) {
	m := New(theme.Fallback, opts(false))
	cmd := m.Init()
	if cmd == nil {
		t.Fatal("Init should start ticking")
	}
	msg := cmd()
	tk, ok := msg.(tickMsg)
	if !ok {
		t.Fatalf("tick cmd produced %T", msg)
	}
	if m.Update(tk) == nil {
		t.Fatal("tick should schedule the next tick while running")
	}
	stale := tickMsg{gen: tk.gen - 1, at: tk.at}
	if m.Update(stale) != nil {
		t.Fatal("stale tick must be ignored")
	}
	m.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if !m.Done() {
		t.Fatal("key should finish the intro")
	}
	if m.Update(tickMsg{gen: m.gen, at: tk.at.Add(time.Second)}) != nil || m.Init() != nil {
		t.Fatal("no ticks once done")
	}
	out := ansi.Strip(m.View(120, 40))
	if !strings.Contains(out, "press any key") || !strings.Contains(out, "learner") {
		t.Fatalf("skip should show the final frame:\n%s", out)
	}
	if !strings.Contains(out, "Learn Omarchy & the Linux CLI — with DHH") {
		t.Fatalf("final frame missing slogan:\n%s", out)
	}
}

func TestIntroAudioCues(t *testing.T) {
	// Full intro emits every phase cue in order.
	var full []string
	o := opts(false)
	o.OnAudio = func(c string) { full = append(full, c) }
	m := New(theme.Fallback, o)
	m.Init()
	for !m.Ready() {
		m.Advance(33 * time.Millisecond)
	}
	wantOrder := []string{"intro_boot", "intro_tick", "intro_glitch", "intro_warp", "intro_decode", "intro_reveal", "intro_type"}
	pos := 0
	for _, c := range full {
		if pos < len(wantOrder) && c == wantOrder[pos] {
			pos++
		}
	}
	if pos != len(wantOrder) {
		t.Fatalf("full intro cues %v missing ordered sequence %v", full, wantOrder)
	}
	// Pressing a key after ready emits intro_confirm (not intro_skip).
	m.Skip()
	if full[len(full)-1] != "intro_confirm" {
		t.Fatalf("post-ready key cues = %v, want trailing intro_confirm", full)
	}

	// Short intro emits intro_short + intro_type.
	var short []string
	os2 := opts(true)
	os2.OnAudio = func(c string) { short = append(short, c) }
	ms := New(theme.Fallback, os2)
	ms.Init()
	for !ms.Ready() {
		ms.Advance(33 * time.Millisecond)
	}
	hasShort, hasType := false, false
	for _, c := range short {
		if c == "intro_short" {
			hasShort = true
		}
		if c == "intro_type" {
			hasType = true
		}
	}
	if !hasShort || !hasType {
		t.Fatalf("short intro cues = %v, want intro_short and intro_type", short)
	}

	// Skipping emits intro_skip.
	var skipped []string
	os3 := opts(false)
	os3.OnAudio = func(c string) { skipped = append(skipped, c) }
	mk := New(theme.Fallback, os3)
	mk.Init()
	mk.Skip()
	if len(skipped) == 0 || skipped[len(skipped)-1] != "intro_skip" {
		t.Fatalf("Skip cues = %v, want trailing intro_skip", skipped)
	}
}

func BenchmarkIntroFrame200x60(b *testing.B) {
	m := New(theme.Fallback, opts(false))
	m.View(200, 60)
	for m.Elapsed() < 3500*time.Millisecond {
		m.Advance(33 * time.Millisecond)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.t = 3.5
		m.done = false
		m.Advance(time.Millisecond)
		_ = m.View(200, 60)
	}
}
