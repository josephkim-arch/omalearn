package arcade

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

func TestPipelineSession(t *testing.T) {
	g := New("pipeline", theme.Fallback, nil, 0, 11)
	d := startPlay(t, g)
	pp := d.c.g.(*pipeline)
	for round := 0; d.c.ph == phPlay; round++ {
		if pp.accepted(pp.tiles) {
			t.Fatal("dealt an already-solved order")
		}
		d.tick(30 * (round + 1)) // think
		switch round % 3 {
		case 0: // wrong submit, then hints until solved
			d.key("enter")
			if pp.solved || pp.wrongs != 1 {
				t.Fatal("wrong order accepted")
			}
			checkAll(t, g, "pipeline marked")
			for i := 0; !pp.accepted(pp.tiles); i++ {
				d.key("h")
				if i > 10 {
					t.Fatal("hints never solve it")
				}
			}
		case 1: // solve by hand: selection sort with lift + arrows
			for slot := range pp.tiles {
				want := pp.nearest()[slot]
				for pp.tiles[slot] != want {
					d.key("down")
					if pp.cur == 0 {
						d.key("up")
					}
					j := slices.Index(pp.tiles, want)
					pp.cur = j
					d.key("space")
					for pp.cur > slot {
						d.key("up")
					}
					d.key("space")
				}
			}
		default: // digits swap
			for slot := range pp.tiles {
				want := pp.nearest()[slot]
				if pp.tiles[slot] != want {
					pp.cur = slices.Index(pp.tiles, want)
					d.key(itoa(slot + 1))
				}
			}
		}
		checkAll(t, g, "pipeline before submit")
		d.key("enter")
		if !pp.solved {
			t.Fatalf("round %d not solved: %v", round, pp.tiles)
		}
		checkAll(t, g, "pipeline solved")
		d.tick(10)
		d.key("enter")
	}
	r := finishResults(t, g, d, "pipeline")
	if pp.done != pipeRounds || r.Score <= 0 {
		t.Fatalf("%+v", r)
	}
	t.Logf("pipeline: %+v", r)
}

func TestPipelineLocks(t *testing.T) {
	g := New("pipeline", theme.Fallback, nil, 0, 3)
	d := startPlay(t, g)
	pp := d.c.g.(*pipeline)
	d.key("h")
	li := slices.Index(pp.locked, true)
	if li < 0 || pp.hints != 1 {
		t.Fatal("hint did not lock a tile")
	}
	before := slices.Clone(pp.tiles)
	pp.cur = li
	d.key("space")
	d.key("down")
	d.key("up")
	if !slices.Equal(before, pp.tiles) {
		t.Fatal("locked tile moved")
	}
}

// Hinting a round through from the deal leaves it worth nothing, on every
// puzzle, and every hint and miss flash shows what it actually took: the
// costs flashed add up to what the round lost.
func TestPipelineHintThrough(t *testing.T) {
	cost := regexp.MustCompile(`  -(\d+)`)
	for i := range puzzles {
		for seed := range int64(6) {
			g := New("pipeline", theme.Fallback, nil, 0, seed)
			d := startPlay(t, g)
			pp := d.c.g.(*pipeline)
			pp.order[0] = i
			pp.load()
			value := 250 + 40*len(pp.tiles)
			taken := 0
			note := func() {
				if m := cost.FindStringSubmatch(pp.c.banner); m != nil {
					n, _ := strconv.Atoi(m[1])
					taken += n
				}
			}
			if seed%2 == 1 { // a miss first
				d.key("enter")
				note()
			}
			for n := 0; !pp.accepted(pp.tiles); n++ {
				d.key("h")
				note()
				if n > len(pp.tiles) {
					t.Fatalf("puzzle %d: hints never finish", i+1)
				}
			}
			d.key("enter")
			if !pp.solved || pp.gain != 0 || value-taken != 0 {
				t.Fatalf("puzzle %d seed %d: hinted through for %d (flashes took %d of %d): %q", i+1, seed, pp.gain, taken, value, pp.c.banner)
			}
		}
	}
}

// The deal puts no tile where any accepted order has it, when the puzzle
// allows that, so a check of the untouched deal marks nothing right.
func TestPipelineDeal(t *testing.T) {
	for i, p := range puzzles {
		g := New("pipeline", theme.Fallback, nil, 0, int64(i))
		d := startPlay(t, g)
		pp := d.c.g.(*pipeline)
		pp.order[0] = i
		pp.load()
		in := 0
		for _, a := range pp.answers() {
			in = max(in, pp.matches(pp.tiles, a))
		}
		if in > 0 && len(p.alts) == 0 {
			t.Errorf("puzzle %d: %d tile(s) dealt in place: %v", i+1, in, pp.tiles)
		}
		d.key("enter")
		if in == 0 && slices.Contains(pp.mark, 1) {
			t.Errorf("puzzle %d: the untouched deal was marked %v", i+1, pp.mark)
		}
	}
}

func TestPipelinePolish(t *testing.T) {
	g := New("pipeline", theme.Fallback, nil, 0, 5)
	var cues []string
	SetSound(g, func(c string) { cues = append(cues, c) })
	d := startPlay(t, g)
	cues = nil
	pp := d.c.g.(*pipeline)

	// Footer at w=60 keeps "h hint"; wider footer shows dynamic "1-N" matching stage count.
	v60 := ansi.Strip(checkView(t, g, 60, 18, "pipeline 60x18"))
	if !strings.Contains(v60, "h hint") {
		t.Fatalf("footer at w=60 missing h hint:\n%s", v60)
	}
	v100 := ansi.Strip(checkView(t, g, 100, 30, "pipeline 100x30"))
	wantSlots := fmt.Sprintf("1-%d", len(pp.tiles))
	if !strings.Contains(v100, wantSlots) {
		t.Fatalf("footer at w=100 missing dynamic slot hint %q:\n%s", wantSlots, v100)
	}

	// While grab==true, pressing enter drops safely without submitting (no miss penalty).
	d.key("space")
	if !pp.grab {
		t.Fatal("space did not grab tile")
	}
	d.key("enter")
	if pp.grab || pp.wrongs != 0 {
		t.Fatalf("enter while grabbed should drop safely: grab=%v wrongs=%d", pp.grab, pp.wrongs)
	}

	// h emits "hint" sound cue.
	cues = nil
	d.key("h")
	if !slices.Contains(cues, "hint") {
		t.Fatalf("hint cues = %v, want hint", cues)
	}

	// Final-round solved footer says "enter finish".
	pp.ri = len(pp.order) - 1
	pp.load()
	copy(pp.tiles, pp.nearest())
	d.key("enter")
	if !pp.solved {
		t.Fatal("final round not solved")
	}
	vFinal := ansi.Strip(checkView(t, g, 60, 18, "pipeline final solved"))
	if !strings.Contains(vFinal, "enter finish") {
		t.Fatalf("final-round solved footer missing 'enter finish':\n%s", vFinal)
	}
}
