package arcade

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

func rogueStart(t *testing.T, seed int64) (*clockDriver, *rogue) {
	g := New("rogue", theme.Fallback, nil, 0, seed)
	d := startPlay(t, g)
	return d, d.c.g.(*rogue)
}

func (g *rogue) spawnNow(k pkind) *proc {
	g.spawn(k)
	p := g.procs[len(g.procs)-1]
	g.sel = p.pid
	return p
}

func TestRogueIdleOverheats(t *testing.T) {
	d, r := rogueStart(t, 1)
	for i := 0; d.c.ph == phPlay; i++ {
		d.tick(1)
		if i%300 == 0 {
			checkAll(t, d.c, "rogue idle")
		}
		if r.alive > 5*time.Minute {
			t.Fatal("never overheated")
		}
	}
	if r.causeTitle != "THERMAL SHUTDOWN" {
		t.Fatalf("cause %q", r.causeTitle)
	}
	t.Logf("idle survived %s, score %d", clock(r.alive), r.score())
	finishResults(t, d.c, d, "rogue")
}

func TestRogueSignals(t *testing.T) {
	d, r := rogueStart(t, 2)
	r.nextSpawn, r.nextJob = time.Hour, time.Hour // only what the test spawns
	// polite: TERM exits after a moment, +100
	p := r.spawnNow(kPolite)
	before := r.points
	d.key("t")
	if r.points != before+100 || p.termAt == 0 {
		t.Fatal("TERM on polite")
	}
	d.tick(60)
	if !p.gone() {
		t.Fatal("polite did not exit")
	}
	// polite + KILL = overkill
	p = r.spawnNow(kPolite)
	before = r.points
	d.key("k")
	if r.points != before-50 || r.overkill != 1 || !p.gone() {
		t.Fatal("overkill")
	}
	// a stopped one would not have exited on TERM (it waits for CONT), so
	// KILL is no overkill; TERM, then CONT still earns more
	p = r.spawnNow(kPolite)
	d.key("s")
	before, tamed := r.points, r.tamed
	d.key("k")
	if r.points != before || r.overkill != 1 || r.tamed != tamed+1 || !p.gone() || !strings.Contains(r.c.banner, "+0") {
		t.Fatalf("KILL on a stopped runaway: points %+d, overkill %d, %q", r.points-before, r.overkill, r.c.banner)
	}
	p = r.spawnNow(kPolite)
	d.key("s")
	before = r.points
	d.key("t")
	d.key("c")
	if r.points != before+100 || p.termAt == 0 {
		t.Fatalf("TERM, CONT on a stopped runaway: points %+d", r.points-before)
	}
	// stubborn ignores TERM, KILL after TERM is textbook
	p = r.spawnNow(kStubborn)
	d.key("t")
	d.tick(60)
	if p.gone() || !p.triedTerm {
		t.Fatal("stubborn should ignore TERM")
	}
	before = r.points
	d.key("9")
	if !p.gone() || r.points != before+200 {
		t.Fatal("KILL on stubborn")
	}
	// STOP / CONT, pending TERM
	p = r.spawnNow(kPolite)
	d.key("s")
	d.tick(20)
	if p.state != 'T' || p.cpu != 0 {
		t.Fatal("STOP")
	}
	d.key("t")
	d.tick(60)
	if p.gone() || !p.pending {
		t.Fatal("TERM to stopped process should wait")
	}
	d.key("c")
	d.tick(60)
	if !p.gone() {
		t.Fatal("pending TERM not delivered on CONT")
	}
	// zombies: signals do nothing; TERM the parent reaps them
	par := r.spawnNow(kParent)
	d.tick(int(4 * time.Second / fast))
	var z *proc
	for _, q := range r.procs {
		if q.kind == kZombie && q.ppid == par.pid {
			z = q
		}
	}
	if z == nil {
		t.Fatal("no zombie spawned")
	}
	r.sel = z.pid
	d.key("k")
	if z.gone() {
		t.Fatal("killed a zombie")
	}
	r.sel = par.pid
	d.key("t")
	d.tick(60)
	if !z.gone() || r.reaped == 0 {
		t.Fatal("zombie not reaped with its parent")
	}
	// job finishes for a bonus
	j := r.spawnNow(kJob)
	before = r.points
	d.tick(int(jobWork/fast) + 30)
	if !j.gone() || r.jobsDone != 1 {
		t.Fatalf("job progress %.2f", j.progress)
	}
	checkAll(t, d.c, "rogue signals")
	// sorting keeps the selection on the same PID
	q := r.spawnNow(kPolite)
	for _, k := range []string{"P", "M", "N"} {
		d.key(k)
		if r.sel != q.pid {
			t.Fatal("selection moved on sort")
		}
	}
	// signalling PID 1 ends the game
	r.sel = 1
	d.key("t")
	if d.c.ph != phResults || r.causeTitle != "SYSTEM DOWN" {
		t.Fatal("PID 1")
	}
	finishResults(t, d.c, d, "rogue")
}

// A bot that plays well should survive much longer than an idle player.
func TestRogueBot(t *testing.T) {
	d, r := rogueStart(t, 3)
	for d.c.ph == phPlay && r.alive < 4*time.Minute {
		d.tick(12) // ~0.4 s per action
		// pick the hottest non-job, non-critical, live process
		var best *proc
		for _, p := range r.procs {
			if p.gone() || p.state == 'Z' || p.kind == kCritical || p.kind == kIdle || p.termAt > 0 {
				continue
			}
			if p.kind == kJob {
				if r.temp > 80 && p.state == 'R' {
					r.sel = p.pid
					d.key("s")
				} else if r.temp < 65 && p.state == 'T' {
					r.sel = p.pid
					d.key("c")
				}
				continue
			}
			if best == nil || p.cpu > best.cpu {
				best = p
			}
		}
		if best == nil {
			continue
		}
		r.sel = best.pid
		switch {
		case best.state == 'T':
			d.key("c")
		case best.triedTerm:
			d.key("k")
		default:
			d.key("t")
		}
	}
	t.Logf("bot: %s survived, score %d, %+v", clock(r.alive), r.score(), d.c.Result())
	if r.alive < 90*time.Second {
		t.Fatal("bot died too early: game too hard?")
	}
	checkAll(t, d.c, "rogue bot")
}

func runaway(p *proc) bool {
	return p.kind == kPolite || p.kind == kStubborn || p.kind == kParent
}

// After the selected hog exits under a %CPU sort (as the rules teach), the
// cursor moves to the next hottest process, never to an idle one, and the
// hottest rows stay in view at 60x18 meanwhile. Real keys only.
func TestRogueSelectionAfterExit(t *testing.T) {
	for seed := int64(1); seed <= 60; seed++ {
		d, r := rogueStart(t, seed)
		r.nextJob = time.Hour // keep it to runaways and the desktop
		d.key("P")
		hot := func() []*proc {
			var out []*proc
			for _, p := range r.rows() {
				if runaway(p) && !p.gone() && p.termAt == 0 && p.state == 'R' && p.cpu > 50 {
					out = append(out, p)
				}
			}
			return out
		}
		for d.c.ph == phPlay && len(hot()) < 2 {
			d.tick(1)
		}
		d.key("home")
		for d.c.ph == phPlay && !runaway(r.find(r.sel)) {
			d.key("down")
		}
		target := r.sel
		d.key("t")
		if p := r.find(target); !p.gone() && p.termAt == 0 {
			d.key("k") // it ignored TERM
		}
		for d.c.ph == phPlay && r.find(target) != nil {
			d.tick(1)
			if h := hot(); len(h) > 0 {
				top := h[0]
				row := fmt.Sprintf("%d", top.pid)
				seen := false
				for _, l := range strings.Split(ansi.Strip(d.c.View(60, 18)), "\n") {
					if strings.Contains(l, row) && strings.Contains(l, top.name) {
						seen = true
					}
				}
				if !seen {
					t.Fatalf("seed %d: the hottest process %d %s scrolled out of view while %d exits:\n%s", seed, top.pid, top.name, target, ansi.Strip(d.c.View(60, 18)))
				}
			}
		}
		if d.c.ph != phPlay {
			continue
		}
		p := r.find(r.sel)
		if p == nil || p.gone() || p.kind == kIdle || p.kind == kCritical {
			t.Fatalf("seed %d: after %d exited the cursor is on %+v (hot: %d)", seed, target, p, len(hot()))
		}
	}
}

// STOP is not free: a stopped process keeps its memory, the gauge warns,
// and RAM full ends the game. STOP on your own job is still fine.
func TestRogueOutOfMemory(t *testing.T) {
	d, r := rogueStart(t, 4)
	warned := false
	for d.c.ph == phPlay && r.alive < 10*time.Minute {
		d.tick(3)
		d.key("s") // held down: every new runaway is stopped and stays
		if mem, _ := r.memory(); mem >= memWarn && d.c.ph == phPlay {
			warned = warned || strings.Contains(strings.ToLower(ansi.Strip(d.c.View(80, 24))), "memory nearly full")
		}
	}
	if r.causeTitle != "OUT OF MEMORY" || !warned {
		t.Fatalf("cause %q after %s, warned %v", r.causeTitle, clock(r.alive), warned)
	}
	if r.alive > 3*time.Minute {
		t.Fatalf("holding s lasted %s", clock(r.alive))
	}
	for _, w := range dimW {
		for _, h := range dimH {
			checkView(t, d.c, w, h, "rogue out of memory")
		}
	}
	if v := ansi.Strip(d.c.View(80, 24)); !strings.Contains(v, "OUT OF MEMORY") || !strings.Contains(v, "keeps all its memory") {
		t.Fatalf("results:\n%s", v)
	}
	finishResults(t, d.c, d, "rogue")

	// your own job, stopped, holds memory but no CPU, and costs nothing
	d, r = rogueStart(t, 5)
	r.nextSpawn, r.nextJob = time.Hour, time.Hour
	j := r.spawnNow(kJob)
	before := r.points
	d.key("s")
	d.tick(int(5 * time.Second / fast))
	if j.state != 'T' || j.cpu != 0 || r.points != before || d.c.ph != phPlay {
		t.Fatalf("stopping a job: state %c cpu %.1f points %d->%d", j.state, j.cpu, before, r.points)
	}
	if !strings.Contains(ansi.Strip(d.c.View(100, 30)), "mem ") {
		t.Fatal("no memory gauge")
	}
}

// STOP under a %CPU sort sinks the stopped row to the bottom. The cursor
// stays where the player was looking, on the next hottest process, so the
// running hogs stay in view at 60x18 (item 2's rule, for STOP). Real keys.
func TestRogueSelectionAfterStop(t *testing.T) {
	for seed := int64(1); seed <= 40; seed++ {
		d, r := rogueStart(t, seed)
		r.nextSpawn, r.nextJob = time.Hour, time.Hour
		for range 6 {
			r.spawnNow(kPolite)
		}
		r.spawnNow(kJob)
		cool := func(n int) { // keep it about the cursor, not the heat
			for range n {
				r.temp = 50
				d.tick(1)
			}
		}
		cool(int(4 * time.Second / fast))
		d.key("P")
		d.key("home")
		for i := range 3 {
			top := r.find(r.sel)
			if top.cpu < 50 {
				t.Fatalf("seed %d: top row %s at %.0f%%", seed, top.name, top.cpu)
			}
			d.key("s")
			p := r.find(r.sel)
			if top.state != 'T' || p == top || p.state != 'R' || p.cpu < 50 {
				t.Fatalf("seed %d, STOP %d: stopped %s; the cursor is on %s (%c, %.0f%%)", seed, i+1, top.name, p.name, p.state, p.cpu)
			}
			for range int(1500 * time.Millisecond / fast) {
				cool(1)
				var hot *proc
				for _, q := range r.rows() {
					if q.state == 'R' && q.kind != kIdle && q.kind != kCritical && !q.gone() {
						hot = q
						break
					}
				}
				v := ansi.Strip(d.c.View(60, 18))
				if !strings.Contains(v, fmt.Sprintf("%d", hot.pid)) || r.find(r.sel).state == 'T' {
					t.Fatalf("seed %d: after STOP on %s the hottest running %s is out of view (or the cursor followed):\n%s", seed, top.name, hot.name, v)
				}
			}
		}
	}
}

// STOP on the lowest runaway under a %CPU sort: the cursor goes to the
// nearest other runaway hog, so the hogs stay in view at 60x18; with none
// left it stays on the stopped process. Either way the taught "s, then t
// or k" never lands on chromium or Hyprland, which move up into the stopped
// row, nor on the player's own job, which runs as hot as a runaway.
func TestRogueStopLowestHog(t *testing.T) {
	for _, job := range []bool{false, true} {
		for _, n := range []int{1, 3} {
			for _, key := range []string{"s", "t", "k"} {
				name := fmt.Sprintf("%d hogs, s then %s", n, key)
				if job {
					name = "job and " + name
				}
				t.Run(name, func(t *testing.T) {
					for seed := int64(1); seed <= 30; seed++ {
						stopLowestHog(t, seed, n, job, key)
					}
				})
			}
		}
	}
}

func stopLowestHog(t *testing.T, seed int64, n int, job bool, key string) {
	t.Helper()
	d, r := rogueStart(t, seed)
	r.nextSpawn = time.Hour
	if job {
		r.spawnNow(kJob) // and more jobs may start on their own
	} else {
		r.nextJob = time.Hour
	}
	for i := range n {
		r.spawnNow([]pkind{kPolite, kStubborn, kParent}[(int(seed)+i)%3])
	}
	for range int(3 * time.Second / fast) {
		r.temp = 50
		d.tick(1)
	}
	d.key("P")
	d.key("home")
	rows := r.rows()
	var hogs, jobs []*proc
	for _, q := range rows {
		switch {
		case q.kind == kJob && q.state == 'R' && q.cpu > 10:
			jobs = append(jobs, q)
		case runaway(q) && q.state == 'R' && q.cpu > 10:
			hogs = append(hogs, q)
		case q.cpu > 10:
			t.Fatalf("seed %d: %s at %.0f%%", seed, q.name, q.cpu)
		}
	}
	if len(hogs) != n || job != (len(jobs) > 0) {
		t.Fatalf("seed %d: want %d runaway hogs and job %v, got %d and %d jobs", seed, n, job, len(hogs), len(jobs))
	}
	low := hogs[n-1]
	for range rows {
		if r.sel != low.pid {
			d.key("down")
		}
	}
	d.key("s")
	cur := r.find(r.sel)
	switch {
	case low.state != 'T':
		t.Fatalf("seed %d: s did not stop %s", seed, low.name)
	case n == 1 && cur != low, n > 1 && (!runaway(cur) || cur.state != 'R' || cur.cpu <= 10):
		t.Fatalf("seed %d: after STOP on %s the cursor is on %s (%c, %.0f%%)", seed, low.name, cur.name, cur.state, cur.cpu)
	}
	v := ansi.Strip(d.c.View(60, 18))
	for _, h := range hogs[:n-1] {
		if !strings.Contains(v, fmt.Sprintf("%d", h.pid)) {
			t.Fatalf("seed %d: after STOP on %s the running %s is out of view:\n%s", seed, low.name, h.name, v)
		}
	}
	before := r.points
	d.key(key)
	if d.c.ph != phPlay || r.oops > 0 || n == 1 && r.points < before {
		t.Fatalf("seed %d: STOP %s, then %s: phase %d, %d innocent, points %d -> %d", seed, low.name, key, d.c.ph, r.oops, before, r.points)
	}
	for _, q := range append(jobs, r.find(1422), r.find(1120)) {
		if q.state == 'T' || q.termAt > 0 || q.gone() {
			t.Fatalf("seed %d: STOP %s, then %s hit %s (%c)", seed, low.name, key, q.name, q.state)
		}
	}
	switch {
	case n > 1:
	case key == "s" && (r.sel != low.pid || low.state != 'T'),
		key == "t" && !low.pending,
		key == "k" && !low.gone() && low.termAt == 0:
		t.Fatalf("seed %d: STOP %s, then %s missed it (state %c, cursor on pid %d)", seed, low.name, key, low.state, r.sel)
	}
}

// STOP the hottest of three runaways while your own job runs right below
// it: the cursor skips the job to the next runaway, and t there never ends
// the job.
func TestRogueStopNextToJob(t *testing.T) {
	below := 0
	for seed := int64(1); seed <= 40; seed++ {
		d, r := rogueStart(t, seed)
		r.nextSpawn = time.Hour
		job := r.spawnNow(kJob)
		for i := range 3 {
			r.spawnNow([]pkind{kPolite, kStubborn, kParent}[(int(seed)+i)%3])
		}
		for range int(3 * time.Second / fast) {
			r.temp = 50
			d.tick(1)
		}
		d.key("P")
		d.key("home")
		rows := r.rows()
		i := slices.IndexFunc(rows, runaway)
		for range i {
			d.key("down")
		}
		top := r.find(r.sel)
		if top != rows[i] || top.cpu <= 10 || rows[i+1].cpu <= 10 {
			t.Fatalf("seed %d: want the cursor on the hottest runaway, got %s", seed, top.name)
		}
		if rows[i+1] == job {
			below++
		}
		d.key("s")
		cur := r.find(r.sel)
		if top.state != 'T' || !runaway(cur) || cur.state != 'R' || cur.cpu <= 10 {
			t.Fatalf("seed %d: after STOP on %s the cursor is on %s (%c, %.0f%%)", seed, top.name, cur.name, cur.state, cur.cpu)
		}
		d.key("t")
		if r.oops > 0 || job.state != 'R' || job.termAt > 0 {
			t.Fatalf("seed %d: STOP %s, then t: job %s %c, %d innocent", seed, top.name, job.name, job.state, r.oops)
		}
	}
	if below == 0 {
		t.Fatal("the job never ran right below the stopped runaway")
	}
	t.Logf("job right below the stopped runaway in %d of 40 seeds", below)
}

// The advice line under the table: memory first (full RAM ends the round at
// once), and STOP is suggested only while memory has room.
func TestRogueWarning(t *testing.T) {
	d, r := rogueStart(t, 6)
	r.nextSpawn, r.nextJob = time.Hour, time.Hour
	fill := func(target float64) {
		for mem, _ := r.memory(); mem < target; mem, _ = r.memory() {
			p := r.spawnNow(kPolite)
			p.state, p.mem = 'T', min(4, target-mem+0.1)
		}
	}
	cases := []struct {
		temp, mem   float64
		want, never string
	}{
		{90, 30, "or STOP them", ""},
		{90, 75, "TERM the CPU hogs", "or STOP"},
		{60, 88, "memory nearly full", "or STOP"},
		{90, 92, "running hot, memory nearly full", "or STOP"},
	}
	for _, c := range cases {
		fill(c.mem)
		r.temp = c.temp
		r.c.banner = ""
		v := ansi.Strip(d.c.View(60, 18))
		if !strings.Contains(v, c.want) || (c.never != "" && strings.Contains(v, c.never)) {
			t.Errorf("temp %.0f, mem %.0f: want %q, never %q, in:\n%s", c.temp, c.mem, c.want, c.never, v)
		}
	}
}

func TestRoguePolish(t *testing.T) {
	d, r := rogueStart(t, 7)
	var cues []string
	SetSound(d.c, func(c string) { cues = append(cues, c) })
	r.nextSpawn, r.nextJob = time.Hour, time.Hour

	// Lowercase p/m/n sort and emit "tick", and active sort column shows in table header at w=60.
	for _, tc := range []struct {
		key, sortBy, hdr string
	}{
		{"p", "P", "%CPU▼"},
		{"m", "M", "%MEM▼"},
		{"n", "N", "PID▲"},
	} {
		cues = nil
		d.key(tc.key)
		if r.sortBy != tc.sortBy {
			t.Fatalf("key %q: sortBy=%q, want %q", tc.key, r.sortBy, tc.sortBy)
		}
		if !slices.Contains(cues, "tick") {
			t.Fatalf("key %q: cues=%v, want tick", tc.key, cues)
		}
		v60 := ansi.Strip(checkView(t, d.c, 60, 18, "rogue hdr "+tc.key))
		if !strings.Contains(v60, tc.hdr) {
			t.Fatalf("key %q: header at w=60 missing %q:\n%s", tc.key, tc.hdr, v60)
		}
	}

	// Uppercase S/C/T/K work for Caps Lock, and STOP/CONT emit "toggle".
	p := r.spawnNow(kPolite)
	cues = nil
	d.key("S")
	if p.state != 'T' || !slices.Contains(cues, "toggle") {
		t.Fatalf("S (STOP): state=%c cues=%v", p.state, cues)
	}
	cues = nil
	d.key("C")
	if p.state != 'R' || !slices.Contains(cues, "toggle") {
		t.Fatalf("C (CONT): state=%c cues=%v", p.state, cues)
	}
	d.key("T")
	if p.termAt == 0 {
		t.Fatal("T (TERM) did not start exit")
	}
	p2 := r.spawnNow(kPolite)
	d.key("K")
	if !p2.gone() {
		t.Fatal("K (KILL) did not exit process")
	}

	// Off-screen hot hog alert when sortBy == "N" hides a hot hog below the fold at 60x18.
	d, r = rogueStart(t, 8)
	r.nextSpawn, r.nextJob = time.Hour, time.Hour
	d.key("n")
	d.key("home") // select PID 1 at top
	for range 4 {
		h := r.spawnNow(kPolite)
		h.cpu = 85
	}
	r.sel = 1
	r.c.banner = ""
	r.temp = 55
	v60 := ansi.Strip(checkView(t, d.c, 60, 18, "rogue hot below"))
	if !strings.Contains(v60, "↓ hot hog below · P sorts %CPU") {
		t.Fatalf("expected off-screen hot-hog alert at 60x18:\n%s", v60)
	}

	// Vertical centering on tall terminals (200x60): top body rows are blank padding.
	vTall := strings.Split(ansi.Strip(checkView(t, d.c, 200, 60, "rogue 200x60")), "\n")
	if strings.TrimSpace(vTall[1]) != "" || strings.TrimSpace(vTall[2]) != "" {
		t.Fatalf("expected vertical centering padding on 200x60, got top rows:\n%q\n%q", vTall[1], vTall[2])
	}
}
