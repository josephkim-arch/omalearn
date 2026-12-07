package arcade

import (
	"cmp"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// flashRoom is how wide a flash can be at 60 columns, the smallest
// supported size, before it gets cut: each game's inner width there.
var flashRoom = map[string]int{"rogue": 58, "pipeline": 56, "blitz": 56}

// TestFlashFits plays every game with the sim players, the exploit bots and
// scripts that trigger each rogue and pipeline message with the longest
// names and numbers, and checks that every flash fits at 60 columns whole:
// a cut flash loses its cost or its advice.
func TestFlashFits(t *testing.T) {
	flashLog = map[string]string{}
	defer func() { flashLog = nil }()
	cmds := realCmds(t)
	play := simPlays(cmds)
	for _, info := range Games() {
		for _, p := range simPlayers {
			for seed := range int64(3) {
				play[info.ID](p, seed)
			}
		}
	}
	for _, b := range exploitBots(cmds) {
		b.play(1)
	}
	rogueMessages(t)
	pipelineMessages(t)
	for text, id := range flashLog {
		if w := lipgloss.Width(text); w > flashRoom[id] {
			t.Errorf("%s flash is %d wide, room for %d at 60 columns: %q", id, w, flashRoom[id], text)
		}
	}
	// the scripts must have reached every kind of message
	for _, want := range []string{
		"got STOP (19)", "paused (STOP, 19)", "Memory nearly full", "is already stopped", "KILLed  +0",
		"ignores TERM (15)", "zombie, already dead", "zombie(s) reaped", "started: your own job", "finished  +300",
		"you ended your own", "you killed your own", "overkill  -50", "was behaving", "TERM waits for CONT",
		"continues (CONT", "isn't stopped", "already shutting down", "already exiting", "textbook", "can't catch KILL",
		"read the file first", "of 6 in place", "no speed bonus", "round now worth 0", "hint: slot", "already in order",
		"wrong  -", "too slow", "combo x3",
	} {
		if !slices.ContainsFunc(slices.Collect(mapKeys(flashLog)), func(s string) bool { return strings.Contains(s, want) }) {
			t.Errorf("no flash containing %q was seen", want)
		}
	}
}

func mapKeys(m map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// rogueMessages sends every signal sequence to every kind of runaway, with
// each kind's longest name and five-digit PIDs.
func rogueMessages(t *testing.T) {
	longest := func(names *[]string) func() {
		old := *names
		*names = []string{slices.MaxFunc(old, func(a, b string) int { return cmp.Compare(len(a), len(b)) })}
		return func() { *names = old }
	}
	for _, l := range []*[]string{&politeNames, &stubbornNames, &parentNames, &jobNames} {
		defer longest(l)()
	}
	seqs := [][]string{{"t"}, {"k"}, {"s"}, {"s", "s"}, {"s", "t"}, {"s", "t", "c"}, {"s", "k"}, {"s", "c"}, {"c"}, {"t", "t"}, {"t", "k"}, {"t", "s"}}
	for _, k := range []pkind{kPolite, kStubborn, kParent, kJob} {
		for _, full := range []bool{false, true} {
			for _, seq := range seqs {
				d, r := rogueStart(t, 1)
				r.nextSpawn, r.nextJob, r.nextPID = time.Hour, time.Hour, 99000
				if full { // memory nearly full of stopped runaways
					for mem, _ := r.memory(); mem < memWarn+1; mem, _ = r.memory() {
						r.spawnNow(kPolite).state = 'T'
					}
				}
				p := r.spawnNow(k)
				p.progress = 0.99
				for _, key := range seq {
					d.key(key)
				}
				d.tick(5)
			}
		}
	}
	d, r := rogueStart(t, 2)
	r.nextSpawn, r.nextJob, r.nextPID = time.Hour, time.Hour, 99000
	for _, pid := range []int{318, 604} { // idle: systemd-journald, NetworkManager
		r.sel = pid
		d.key("t")
		r.sel = 1422
		d.key("k")
	}
	par := r.spawnNow(kParent)
	for range 12 {
		r.temp = 50
		d.tick(int(2500 * time.Millisecond / fast))
	}
	for _, q := range r.procs {
		if q.kind == kZombie {
			r.sel = q.pid
		}
	}
	d.key("t")
	r.sel = par.pid
	d.key("t")
	d.tick(60)
	r.spawnNow(kJob)
	for range int(jobWork/fast) + 30 {
		r.temp = 50
		d.tick(1)
	}
}

// pipelineMessages plays every puzzle: a miss with the reader out of
// place, a hint, a miss with it in place, hints through, misses on a
// round worth nothing, then the solve.
func pipelineMessages(t *testing.T) {
	for i := range puzzles {
		g := New("pipeline", theme.Fallback, nil, 0, int64(i))
		d := startPlay(t, g)
		pp := d.c.g.(*pipeline)
		pp.order[0] = i
		pp.load()
		d.key("enter")
		d.key("h")
		if pp.tiles[0] == 0 && !pp.accepted(pp.tiles) {
			d.key("enter")
		}
		for !pp.accepted(pp.tiles) {
			d.key("h")
		}
		d.key("h")
		pp.tiles[0], pp.tiles[len(pp.tiles)-1] = pp.tiles[len(pp.tiles)-1], pp.tiles[0]
		pp.locked = make([]bool, len(pp.tiles))
		d.key("enter")
		copy(pp.tiles, pp.nearest())
		d.key("enter")
		if !pp.solved {
			t.Fatalf("puzzle %d not solved", i)
		}
	}
}

// The selected process's detail line keeps its whole note at 60x18, for
// every kind and state, with each kind's longest name and five-digit PIDs.
func TestRogueDetailFits(t *testing.T) {
	d, r := rogueStart(t, 3)
	r.nextSpawn, r.nextJob, r.nextPID = time.Hour, time.Hour, 99000
	long := func(names []string) string {
		return slices.MaxFunc(names, func(a, b string) int { return cmp.Compare(len(a), len(b)) })
	}
	names := map[pkind]string{kPolite: long(politeNames), kStubborn: long(stubbornNames), kParent: long(parentNames), kJob: long(jobNames)}
	for k, name := range names {
		for _, state := range []byte{'R', 'T'} {
			p := r.spawnNow(k)
			p.name, p.state, p.triedTerm, p.cpu = name, state, k == kStubborn, 90
		}
	}
	par := r.spawnNow(kParent)
	r.spawnZombie(par)
	for _, p := range r.procs {
		if p.state == 'T' {
			p.cpu = 0
		}
	}
	for _, p := range r.procs {
		r.sel = p.pid
		lines := strings.Split(ansi.Strip(d.c.View(60, 18)), "\n")
		detail := lines[len(lines)-3]
		if !strings.Contains(detail, "PID ") || strings.Contains(detail, "…") {
			t.Errorf("%s (%c): detail cut at 60x18: %q", p.name, p.state, detail)
		}
	}
}
