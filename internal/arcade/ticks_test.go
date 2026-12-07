package arcade

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// live reports whether the game would keep its tick chain going.
func live(d *clockDriver) bool {
	d.now = d.now.Add(fast)
	return d.c.Update(d.c.g.newTick(d.c.tok, d.now)) != nil
}

func TestTicksOnlyWhenNeeded(t *testing.T) {
	for _, info := range Games() {
		g := New(info.ID, theme.Fallback, nil, 1<<30, 2) // best out of reach: no celebration
		if g.Init() != nil {
			t.Fatal(info.ID, "ticks on the ready screen")
		}
		if g.Update(tea.WindowSizeMsg{Width: 80, Height: 24}) != nil {
			t.Fatal(info.ID, "foreign message started a tick")
		}
		d := startPlay(t, g)
		d.c.end()
		d.tick(int(countUp/fast) + 2)
		if d.c.next() != nil || live(d) {
			t.Fatal(info.ID, "still ticking after the results count-up")
		}
		if d.c.shown != d.c.res.Score {
			t.Fatal(info.ID, "count-up did not finish")
		}
	}
}

func TestPipelineIdlesWhenSolved(t *testing.T) {
	g := New("pipeline", theme.Fallback, nil, 0, 4)
	d := startPlay(t, g)
	pp := d.c.g.(*pipeline)
	copy(pp.tiles, pp.nearest())
	d.key("enter")
	if !pp.solved {
		t.Fatal("not solved")
	}
	d.tick(int(2 * time.Second / fast)) // the "+N" banner fades
	if live(d) {
		t.Fatal("solved round keeps ticking")
	}
	if cmd := d.key("enter"); cmd == nil || pp.solved {
		t.Fatal("next round should restart the clock")
	}
	before := d.c.clock
	d.tick(3)
	if d.c.clock-before > 3*fast {
		t.Fatal("idle gap leaked into the round clock")
	}
}
