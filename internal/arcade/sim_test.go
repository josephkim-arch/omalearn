package arcade

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// Simulated players with human timing, to find realistic score ranges.
// Run with ARCADESIM=1 go test -run TestSim -v ./internal/arcade/.

type simPlayer struct {
	name string
	// sprint: words per minute on shell commands, wrong-key rate, pause
	// before each new command
	wpm      float64
	typo     float64
	readNext time.Duration
	// blitz: chance of knowing the answer, median answer time when known
	know   float64
	answer time.Duration
	// pipeline: seconds to see the order (base + per tile), wrong submits per
	// round (mean), chance of taking one hint
	think, perTile time.Duration
	wrongs, hint   float64
	// rogue: reaction time per action, time per row moved, chance of
	// spotting the hottest process (else any hog), habits
	react, perRow               time.Duration
	spot                        float64
	sortCPU, knowsStubborn, ops bool // ops: pauses jobs, minds zombie parents
	overkill                    float64
}

var simPlayers = []simPlayer{
	{name: "novice", wpm: 22, typo: 0.07, readNext: 1200 * time.Millisecond,
		know: 0.55, answer: 4500 * time.Millisecond,
		think: 40 * time.Second, perTile: 7 * time.Second, wrongs: 1.2, hint: 0.4,
		react: 2 * time.Second, perRow: 150 * time.Millisecond, spot: 0.6, overkill: 0.3},
	{name: "average", wpm: 38, typo: 0.04, readNext: 700 * time.Millisecond,
		know: 0.75, answer: 3 * time.Second,
		think: 22 * time.Second, perTile: 4 * time.Second, wrongs: 0.5, hint: 0.15,
		react: 1300 * time.Millisecond, perRow: 110 * time.Millisecond, spot: 0.85, sortCPU: true, ops: true, overkill: 0.1},
	{name: "great", wpm: 58, typo: 0.025, readNext: 400 * time.Millisecond,
		know: 0.92, answer: 1900 * time.Millisecond,
		think: 10 * time.Second, perTile: 2500 * time.Millisecond, wrongs: 0.15, hint: 0.03,
		react: 900 * time.Millisecond, perRow: 90 * time.Millisecond, spot: 0.95, sortCPU: true, knowsStubborn: true, ops: true},
	{name: "elite", wpm: 80, typo: 0.015, readNext: 250 * time.Millisecond,
		know: 0.98, answer: 1300 * time.Millisecond,
		think: 6 * time.Second, perTile: 1500 * time.Millisecond, wrongs: 0.05,
		react: 650 * time.Millisecond, perRow: 80 * time.Millisecond, spot: 1, sortCPU: true, knowsStubborn: true, ops: true},
}

var traceRogue func(*rogue)

// wait lets dur pass on the player's clock; ticks are 33ms apart, so the
// player's clock runs ahead by the remainder instead of rounding up.
func (d *clockDriver) wait(dur time.Duration) {
	d.until = max(d.until, d.c.clock-fast) + dur
	for d.c.clock < d.until && d.c.ph == phPlay {
		d.tick(1)
		if rg, ok := d.c.g.(*rogue); ok && traceRogue != nil {
			traceRogue(rg)
		}
	}
}

func jitter(r *rand.Rand, d time.Duration, spread float64) time.Duration {
	return time.Duration(float64(d) * math.Exp(r.NormFloat64()*spread))
}

func quietStart(g Game) *clockDriver {
	d := newDriver(g)
	d.key("enter")
	for d.c.ph == phCount {
		d.tick(1)
	}
	d.onTick = func() { lastClock = d.c.clock }
	return d
}

func simSprint(p simPlayer, cmds []*lesson.Cmd, seed int64) Result {
	g := New("sprint", theme.Fallback, cmds, 0, seed)
	d := quietStart(g)
	r := rand.New(rand.NewPCG(uint64(seed), 7))
	sp := d.c.g.(*sprint)
	perKey := time.Duration(float64(time.Minute) / (p.wpm * 5))
	press := func(k string) {
		d.wait(jitter(r, perKey, 0.35))
		if d.c.ph == phPlay {
			d.key(k)
		}
	}
	for d.c.ph == phPlay {
		d.wait(jitter(r, p.readNext, 0.3))
		done := sp.completed
		for sp.completed == done && d.c.ph == phPlay {
			t := sp.target()
			if len(sp.typed) > sp.prefixOK() { // a typo is on screen: notice, fix
				d.wait(jitter(r, 250*time.Millisecond, 0.3))
				for len(sp.typed) > sp.prefixOK() && d.c.ph == phPlay {
					press("backspace")
				}
				continue
			}
			if r.Float64() < p.typo {
				press("~")
				if r.IntN(2) == 0 && len(sp.typed) < len(t) {
					press(keyName(t[len(sp.typed)]))
				}
				continue
			}
			press(keyName(t[len(sp.typed)]))
		}
	}
	return g.Result()
}

func simBlitz(p simPlayer, cmds []*lesson.Cmd, seed int64) Result {
	g := New("blitz", theme.Fallback, cmds, 0, seed)
	d := quietStart(g)
	r := rand.New(rand.NewPCG(uint64(seed), 8))
	b := d.c.g.(*blitz)
	for d.c.ph == phPlay {
		if b.reveal {
			hold := 450 * time.Millisecond
			if b.picked != b.q.ans {
				hold = 1500 * time.Millisecond // read the right answer
			}
			d.wait(jitter(r, hold, 0.3))
			if b.reveal && d.c.ph == phPlay {
				d.key("enter")
			}
			continue
		}
		pick := b.q.ans
		rt := jitter(r, p.answer, 0.35)
		if r.Float64() > p.know {
			rt = jitter(r, p.answer*3/2, 0.3)
			pick = r.IntN(len(b.q.opts))
		}
		if rt >= b.qLeft {
			d.wait(b.qLeft + fast)
			continue
		}
		d.wait(rt)
		if !b.reveal && d.c.ph == phPlay {
			d.key(itoa(pick + 1))
		}
	}
	return g.Result()
}

func simPipeline(p simPlayer, seed int64) Result {
	g := New("pipeline", theme.Fallback, nil, 0, seed)
	d := quietStart(g)
	r := rand.New(rand.NewPCG(uint64(seed), 9))
	pp := d.c.g.(*pipeline)
	for d.c.ph == phPlay {
		if pp.solved {
			d.wait(jitter(r, 2*time.Second, 0.3))
			d.key("enter")
			continue
		}
		total := jitter(r, p.think+time.Duration(len(pp.tiles))*p.perTile, 0.3)
		wrongs := 0
		for r.Float64() < p.wrongs/(1+p.wrongs) {
			wrongs++
		}
		for i := 0; i < wrongs; i++ {
			d.wait(total / time.Duration(wrongs+2))
			pp.tiles = wrongOrder(pp, r)
			d.key("enter")
			total += 6 * time.Second // reread after a miss
		}
		if r.Float64() < p.hint {
			d.wait(total / 3)
			d.key("h")
			total -= total / 4
		}
		d.wait(total * 2 / 3)
		copy(pp.tiles, pp.nearest())
		d.key("enter")
	}
	return g.Result()
}

// wrongOrder is a not-accepted arrangement that keeps hinted tiles.
func wrongOrder(pp *pipeline, r *rand.Rand) []int {
	for {
		t := slices.Clone(pp.nearest())
		i, j := r.IntN(len(t)), r.IntN(len(t))
		if pp.locked[i] || pp.locked[j] {
			continue
		}
		t[i], t[j] = t[j], t[i]
		if !pp.accepted(t) {
			return t
		}
	}
}

func simRogue(p simPlayer, seed int64, limit time.Duration) Result {
	g := New("rogue", theme.Fallback, nil, 0, seed)
	d := quietStart(g)
	r := rand.New(rand.NewPCG(uint64(seed), 10))
	rg := d.c.g.(*rogue)
	if p.sortCPU {
		d.key("P")
	}
	for d.c.ph == phPlay && rg.alive < limit {
		d.wait(jitter(r, p.react, 0.3))
		var target *proc
		var hogs []*proc
		sig := ""
		heat := func(q *proc) float64 {
			h := q.cpu
			if p.ops && q.kind == kParent {
				for _, z := range rg.procs {
					if z.kind == kZombie && z.ppid == q.pid && !z.gone() {
						h += 25
					}
				}
			}
			return h
		}
		for _, q := range rg.procs {
			if q.gone() || q.state == 'Z' || q.kind == kCritical || q.kind == kIdle || q.termAt > 0 || q.pending {
				continue
			}
			if q.kind == kJob && p.ops {
				if q.state == 'R' && rg.temp > 82 {
					target, sig = q, "s"
					break
				}
				if q.state == 'T' && rg.temp < 62 {
					target, sig = q, "c"
					break
				}
				continue
			}
			if q.state == 'T' {
				continue
			}
			if q.cpu > 15 {
				hogs = append(hogs, q)
			}
			if target == nil || heat(q) > heat(target) {
				target = q
			}
		}
		if sig == "" && len(hogs) > 0 && r.Float64() > p.spot {
			target = hogs[r.IntN(len(hogs))]
		}
		if target == nil {
			continue
		}
		if sig == "" {
			switch {
			case target.kind == kJob: // a novice treats it as a hog
				sig = "t"
			case target.kind == kStubborn && (target.triedTerm || (p.knowsStubborn && rg.temp > 80)):
				sig = "k"
			case r.Float64() < p.overkill:
				sig = "k"
			default:
				sig = "t"
			}
		}
		// walk the cursor there with the arrow keys (rows may reorder meanwhile)
		for range 40 {
			rows := rg.rows()
			from := slices.IndexFunc(rows, func(q *proc) bool { return q.pid == rg.sel })
			to := slices.IndexFunc(rows, func(q *proc) bool { return q.pid == target.pid })
			if to < 0 || from == to || d.c.ph != phPlay {
				break
			}
			d.wait(jitter(r, p.perRow, 0.2))
			if d.c.ph == phPlay {
				d.key(map[bool]string{true: "up", false: "down"}[to < from])
			}
		}
		if target.gone() || d.c.ph != phPlay || rg.sel != target.pid {
			continue
		}
		d.key(sig)
	}
	res := g.Result()
	res.Summary += " · " + rg.causeTitle
	return res
}

func median(v []int) int {
	v = slices.Clone(v)
	slices.Sort(v)
	return v[len(v)/2]
}

func spreadOf(v []int) string {
	v = slices.Clone(v)
	slices.SortFunc(v, cmp.Compare)
	q := func(f float64) int { return v[int(f*float64(len(v)-1))] }
	return fmt.Sprintf("p10 %5d  median %5d  p90 %5d", q(0.1), q(0.5), q(0.9))
}

// TestSimBalance plays every game with simulated novice, average, great and
// elite players: better players must score more, and progress.GameGoals (a
// "great round") must sit above the average median and within elite reach.
// ARCADESIM=1 plays 40 rounds each and logs the distributions.
func TestSimBalance(t *testing.T) {
	runs, verbose := 6, os.Getenv("ARCADESIM") != ""
	if verbose {
		runs = 40
	}
	play := simPlays(realCmds(t))
	for _, info := range Games() {
		meds := map[string]int{}
		prev := -1
		for _, p := range simPlayers {
			var scores []int
			for i := range runs {
				scores = append(scores, play[info.ID](p, int64(1000+i)).Score)
			}
			meds[p.name] = median(scores)
			if verbose {
				t.Logf("%-8s %-8s %s   e.g. %s", info.ID, p.name, spreadOf(scores), play[info.ID](p, 5).Summary)
			}
			if meds[p.name] <= prev {
				t.Errorf("%s: %s median %d is not above the previous level's %d", info.ID, p.name, meds[p.name], prev)
			}
			prev = meds[p.name]
		}
		goal := progress.GameGoals[info.ID]
		if goal <= meds["average"] || goal > meds["elite"] {
			t.Errorf("%s: goal %d outside (average %d, elite %d]", info.ID, goal, meds["average"], meds["elite"])
		}
	}
}

// Zero-knowledge strategies: held keys, mashing, blind guessing, hint spam.
// None may reach a tenth of the game's goal (where XP starts), or earn XP at
// more than a small fraction of a novice's rate.

// simKeys plays a round without looking at the screen: one step every
// `every` (jittered), cycling through steps; a step is one or more keys
// pressed at once ("home t k"). every=fast is a key held down (key repeat).
// Rounds are cut at 3 minutes of game time (a rogue bot still alive by then
// has scored more than a tenth of the goal, so it fails anyway).
func simKeys(id string, cmds []*lesson.Cmd, steps []string, every time.Duration, seed int64) Result {
	g := New(id, theme.Fallback, cmds, 0, seed)
	d := quietStart(g)
	r := rand.New(rand.NewPCG(uint64(seed), 11))
	for i := 0; d.c.ph == phPlay && d.c.clock < 3*time.Minute; i++ {
		d.wait(jitter(r, every, 0.2))
		for _, k := range strings.Fields(steps[i%len(steps)]) {
			if d.c.ph == phPlay {
				d.key(k)
			}
		}
	}
	return g.Result()
}

// simPipeHints knows nothing: h until the order is right, then enter.
func simPipeHints(seed int64) Result {
	g := New("pipeline", theme.Fallback, nil, 0, seed)
	d := quietStart(g)
	r := rand.New(rand.NewPCG(uint64(seed), 12))
	pp := d.c.g.(*pipeline)
	for d.c.ph == phPlay {
		d.wait(jitter(r, 250*time.Millisecond, 0.3))
		switch {
		case pp.solved || pp.accepted(pp.tiles):
			d.key("enter")
		default:
			d.key("h")
		}
	}
	return g.Result()
}

// simPipeMarks knows nothing either: it submits, then reshuffles only the
// tiles the check marked wrong, until the order is accepted.
func simPipeMarks(seed int64) Result {
	g := New("pipeline", theme.Fallback, nil, 0, seed)
	d := quietStart(g)
	r := rand.New(rand.NewPCG(uint64(seed), 13))
	pp := d.c.g.(*pipeline)
	for d.c.ph == phPlay {
		if pp.solved {
			d.wait(jitter(r, 500*time.Millisecond, 0.3))
			d.key("enter")
			continue
		}
		d.wait(jitter(r, 1500*time.Millisecond, 0.3)) // read the marks, swap
		if pp.mark != nil {
			var wrong []int
			for i, m := range pp.mark {
				if m < 0 {
					wrong = append(wrong, i)
				}
			}
			tiles := make([]int, len(wrong))
			for k, i := range wrong {
				tiles[k] = pp.tiles[i]
			}
			r.Shuffle(len(tiles), func(a, b int) { tiles[a], tiles[b] = tiles[b], tiles[a] })
			for k, i := range wrong {
				pp.tiles[i] = tiles[k]
			}
		}
		d.key("enter")
	}
	return g.Result()
}

// simBlitzGuess answers at once, at random.
func simBlitzGuess(cmds []*lesson.Cmd, seed int64) Result {
	g := New("blitz", theme.Fallback, cmds, 0, seed)
	d := quietStart(g)
	r := rand.New(rand.NewPCG(uint64(seed), 14))
	b := d.c.g.(*blitz)
	for d.c.ph == phPlay {
		d.wait(jitter(r, 400*time.Millisecond, 0.3))
		if d.c.ph != phPlay {
			break
		}
		if b.reveal {
			d.key("enter")
		} else {
			d.key(itoa(r.IntN(len(b.q.opts)) + 1))
		}
	}
	return g.Result()
}

type simBot struct {
	game, name string
	play       func(seed int64) Result
	rounds     int // to play in TestSimExploits; 0 means 48
}

// exploitBots are the zero-knowledge strategies: every game with any of a
// dozen keys held down, or quit after one key; rogue's signal mashers and
// blind "sort, signal the top row", blitz's 1/enter mash and random
// answers, pipeline's hint spam and mark-guided reshuffling.
func exploitBots(cmds []*lesson.Cmd) []simBot {
	keys := func(id string, every time.Duration, steps ...string) func(int64) Result {
		return func(seed int64) Result { return simKeys(id, cmds, steps, every, seed) }
	}
	var bots []simBot
	for _, info := range Games() {
		for _, k := range []string{"enter", "space", "1", "h", "s", "k", "t", "c", "tab", "e", "backspace"} {
			bots = append(bots, simBot{info.ID, "hold " + k, keys(info.ID, fast, k), 16}) // held keys barely vary
		}
		bots = append(bots, simBot{info.ID, "one key, esc", func(seed int64) Result { return simQuit(info.ID, cmds, seed) }, 0})
	}
	for _, every := range []time.Duration{100, 200, 330} {
		for _, k := range []string{"s", "k", "t"} {
			bots = append(bots, simBot{"rogue", fmt.Sprintf("%s every %dms", k, every), keys("rogue", every*time.Millisecond, k), 0})
		}
	}
	for _, every := range []time.Duration{120, 200, 300} {
		bots = append(bots, simBot{"blitz", fmt.Sprintf("1, enter every %dms", every), keys("blitz", every*time.Millisecond, "1", "enter"), 0})
	}
	bots = append(bots,
		simBot{"rogue", "s, k every 200ms", keys("rogue", 200*time.Millisecond, "s", "k"), 0},
		simBot{"rogue", "t, k every 200ms", keys("rogue", 200*time.Millisecond, "t", "k"), 0},
		simBot{"rogue", "s, c every 200ms", keys("rogue", 200*time.Millisecond, "s", "c"), 0},
		simBot{"rogue", "P home t k every 1s", keys("rogue", time.Second, "P home t k"), 0},
		simBot{"rogue", "P home t k every 300ms", keys("rogue", 300*time.Millisecond, "P home t k"), 0},
		simBot{"pipeline", "hint spam", simPipeHints, 0},
		simBot{"pipeline", "mark-guided shuffling", simPipeMarks, 0},
		simBot{"blitz", "random answers 400ms", func(seed int64) Result { return simBlitzGuess(cmds, seed) }, 0},
	)
	return bots
}

func percentile(v []int, f float64) int {
	v = slices.Clone(v)
	slices.Sort(v)
	return v[int(f*float64(len(v)-1))]
}

// TestSimExploits plays every zero-knowledge bot over 48 rounds (16 for a
// held key): its p90
// must stay under a tenth of the game's goal (where XP starts), and it may
// earn at most a tenth of an honest novice's XP per minute, while that
// novice earns at least 1 XP a minute in every game.
func TestSimExploits(t *testing.T) {
	verbose := os.Getenv("ARCADESIM") != ""
	cmds := realCmds(t)
	play := simPlays(cmds)
	novice := map[string]float64{}
	for _, info := range Games() {
		id := info.ID
		novice[id] = xpRate(id, 24, timed(func(seed int64) Result { return play[id](simPlayers[0], seed) }))
		if verbose {
			avg := xpRate(id, 24, timed(func(seed int64) Result { return play[id](simPlayers[1], seed) }))
			t.Logf("%-8s novice %5.1f xp/min   average %5.1f xp/min", id, novice[id], avg)
		}
		if novice[id] < 1 {
			t.Errorf("%s: an honest novice earns %.1f xp/min, want at least 1", id, novice[id])
		}
	}
	for _, b := range exploitBots(cmds) {
		var scores []int
		var xp int
		var took time.Duration
		var eg Result
		for i := range cmp.Or(b.rounds, 48) {
			res, d := timed(b.play)(int64(3000 + i))
			x := roundXP(res)
			scores, xp, took, eg = append(scores, res.Score), xp+x, took+d, res
		}
		p90, lim, rate := percentile(scores, 0.9), progress.GameGoals[b.game]/10, float64(xp)/took.Minutes()
		if verbose {
			t.Logf("%-8s %-24s %s  max %5d  (goal/10 %d)  %4.2f xp/min (novice %.1f)   e.g. %s", b.game, b.name, spreadOf(scores), slices.Max(scores), lim, rate, novice[b.game], eg.Summary)
		}
		if p90 >= lim {
			t.Errorf("%s %s: p90 %d, want under %d (a tenth of the goal)", b.game, b.name, p90, lim)
		}
		if rate > novice[b.game]/10 {
			t.Errorf("%s %s earns %.2f xp/min, want at most a tenth of a novice's %.1f", b.game, b.name, rate, novice[b.game])
		}
	}
}

// xpRate plays rounds back to back and returns the XP earned per minute of
// game time (countdown included; menus and results screens are not).
func xpRate(id string, rounds int, play func(seed int64) (Result, time.Duration)) float64 {
	var xp int
	var took time.Duration
	for i := range rounds {
		res, d := play(int64(4000 + i))
		xp += roundXP(res)
		took += d
	}
	return float64(xp) / took.Minutes()
}

// roundXP is the XP the app gives a round (ui/arcadeview.go finish): none
// for a round the player quit with esc (Result.Quit), whatever its score.
func roundXP(r Result) int {
	if r.Quit {
		return 0
	}
	var st progress.State
	_, xp := st.RecordGame(r.Game, r.Score)
	return xp
}

// timed wraps a sim so it also reports how long the round took.
func timed(play func(seed int64) Result) func(int64) (Result, time.Duration) {
	return func(seed int64) (Result, time.Duration) {
		lastClock = 0
		res := play(seed)
		return res, lastClock
	}
}

// lastClock is the game clock of the most recent quietStart game when it ended.
var lastClock time.Duration

// simPlays plays one round of each game with a simulated player.
func simPlays(cmds []*lesson.Cmd) map[string]func(simPlayer, int64) Result {
	return map[string]func(simPlayer, int64) Result{
		"sprint":   func(p simPlayer, seed int64) Result { return simSprint(p, cmds, seed) },
		"blitz":    func(p simPlayer, seed int64) Result { return simBlitz(p, cmds, seed) },
		"pipeline": simPipeline,
		"rogue":    func(p simPlayer, seed int64) Result { return simRogue(p, seed, 10*time.Minute) },
	}
}

// simQuit starts a round, presses one useful key and quits with esc a
// second later: the quit farm, when repeated.
func simQuit(id string, cmds []*lesson.Cmd, seed int64) Result {
	g := New(id, theme.Fallback, cmds, 0, seed)
	d := quietStart(g)
	switch gg := d.c.g.(type) {
	case *sprint:
		d.key(keyName(rune(gg.target()[0])))
	case *blitz:
		d.key(itoa(gg.q.ans + 1))
	case *pipeline:
		d.key("h")
	case *rogue:
		d.wait(1600 * time.Millisecond) // the first runaway
		d.key("t")
	}
	d.wait(time.Second)
	d.key("esc")
	d.key("left") // Quit in pause menu
	d.key("enter")
	return g.Result()
}

// TestQuitFarm: Result keeps the score so far on esc, but the app keeps
// nothing from a quit round, so neither "start, one useful key, esc" nor
// "one clean pipeline, esc" farms anything. A round that ended on its own
// still pays when the player leaves its results screen with esc.
func TestQuitFarm(t *testing.T) {
	cmds := realCmds(t)
	for _, info := range Games() {
		for seed := range int64(8) {
			if r := simQuit(info.ID, cmds, seed); !r.Quit || roundXP(r) != 0 {
				t.Errorf("%s seed %d: quit after one key scored %d for %d xp (quit %v)", info.ID, seed, r.Score, roundXP(r), r.Quit)
			}
		}
	}
	solve := func(n int) (*clockDriver, Game) {
		g := New("pipeline", theme.Fallback, nil, 0, 1)
		d := quietStart(g)
		pp := d.c.g.(*pipeline)
		for range n {
			if d.c.ph != phPlay {
				break
			}
			copy(pp.tiles, pp.nearest())
			d.key("enter") // solved
			d.key("enter") // next pipeline, or results
		}
		return d, g
	}
	d, g := solve(1)
	d.key("esc")
	d.key("left") // Quit in pause menu
	d.key("enter")
	r := g.Result()
	var st progress.State
	if _, raw := st.RecordGame(r.Game, r.Score); !r.Quit || raw == 0 || roundXP(r) != 0 {
		t.Errorf("one clean pipeline, then esc: score %d, quit %v, %d xp if quits paid, %d xp", r.Score, r.Quit, raw, roundXP(r))
	}
	d, g = solve(99)
	if d.c.ph != phResults {
		t.Fatalf("five clean pipelines: phase %d, want results", d.c.ph)
	}
	d.key("esc")
	if r := g.Result(); r.Quit || roundXP(r) == 0 {
		t.Errorf("esc on the results screen: score %d, quit %v, %d xp", r.Score, r.Quit, roundXP(r))
	}
}
