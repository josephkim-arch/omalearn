package arcade

import (
	"cmp"
	"fmt"
	"image/color"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type rogueTick struct {
	tok uint64
	t   time.Time
}

type pkind int

const (
	kCritical pkind = iota
	kIdle
	kPolite   // exits on TERM
	kStubborn // ignores TERM
	kParent   // spawns zombies, exits on TERM
	kZombie
	kJob // your own heavy work: pause, don't kill
)

type proc struct {
	pid, ppid  int
	user, name string
	kind       pkind
	cpu, mem   float64
	want       float64 // CPU it is heading for
	state      byte    // R S T Z
	termAt     time.Duration
	pending    bool // TERM arrived while stopped
	triedTerm  bool
	progress   float64
	nextChild  time.Duration
	goneAt     time.Duration // >0: exited, row fades then disappears
	flashUntil time.Duration
	flashCol   color.Color
}

func (p *proc) gone() bool { return p.goneAt > 0 }

// hog is a runaway eating CPU: what a STOP should hand the cursor to. Not
// the player's own job (also hot, but ending it costs), not an innocent.
func (p *proc) hog() bool {
	return (p.kind == kPolite || p.kind == kStubborn || p.kind == kParent) && !p.gone() && p.cpu > 10
}

const (
	tempDeath  = 100.0
	tempWarn   = 85.0
	memFull    = 100.0 // %MEM of every live process together: out of memory
	memWarn    = 85.0
	hotGrace   = 1500 * time.Millisecond
	cores      = 4
	refresh    = 500 * time.Millisecond
	fadeOut    = 500 * time.Millisecond
	jobWork    = 22 * time.Second // CPU time a job needs
	firstJobAt = 25 * time.Second
)

var (
	politeNames   = []string{"yes-loop", "spin-cycle", "tab-hoarder", "log-firehose", "cache-warmer", "busy-beaver", "loop-de-loop", "fan-tester", "pixel-pusher", "endless-scroll", "hash-cruncher", "thumbnailer"}
	stubbornNames = []string{"stubborn-daemon", "deaf-worker", "nope.sh", "clingy-cron", "trap-happy", "immortal.py", "unquittable"}
	parentNames   = []string{"lazy-parent", "forgetful-forker", "no-wait.py"}
	jobNames      = []string{"backup-sync", "video-render", "photo-export"}
)

type rogue struct {
	c      *core
	procs  []*proc
	sel    int // selected PID
	selIdx int // the selection's row while it was last alive and not exiting
	sortBy string
	user   string
	moved  bool // player has moved the selection

	temp      float64
	hot       time.Duration
	alive     time.Duration
	nextSpawn time.Duration
	nextJob   time.Duration
	simAcc    time.Duration
	nextPID   int

	points, tamed, overkill, oops, reaped, jobsDone int
	cause, causeTitle                               string
}

func newRogue(c *core) *rogue {
	u := os.Getenv("USER")
	if u == "" || len(u) > 8 {
		u = "you"
	}
	g := &rogue{c: c, sortBy: "N", user: u, temp: 41, nextPID: 2000}
	add := func(pid, ppid int, user, name string, k pkind, cpu, mem float64) {
		g.procs = append(g.procs, &proc{pid: pid, ppid: ppid, user: user, name: name, kind: k, cpu: cpu, want: cpu, mem: mem, state: 'S'})
	}
	add(1, 0, "root", "systemd", kCritical, 0.1, 0.3)
	add(318, 1, "root", "systemd-journald", kIdle, 0.2, 0.6)
	add(604, 1, "root", "NetworkManager", kIdle, 0.3, 0.5)
	add(1120, 1, u, "Hyprland", kCritical, 2.5, 3.1)
	add(1131, 1120, u, "pipewire", kIdle, 0.8, 0.4)
	add(1188, 1120, u, "mako", kIdle, 0.0, 0.2)
	add(1240, 1120, u, "alacritty", kIdle, 1.2, 1.1)
	add(1244, 1240, u, "bash", kIdle, 0.0, 0.1)
	add(1301, 1244, u, "nvim", kIdle, 0.4, 0.9)
	add(1422, 1120, u, "chromium", kIdle, 4.0, 9.5)
	g.sel = 1422
	return g
}

func (g *rogue) tickOf(msg tea.Msg) (uint64, time.Time, bool) {
	t, ok := msg.(rogueTick)
	return t.tok, t.t, ok
}
func (g *rogue) newTick(tok uint64, t time.Time) tea.Msg { return rogueTick{tok, t} }

func (g *rogue) rules() []string {
	return []string{
		"Runaway processes keep spawning and hogging CPU. Keep the temperature below 100°C as long as you can.",
		"↑↓ picks a row; P sorts by %CPU (M %MEM, N PID), the same keys as top. Then signal it: t TERM (15) asks politely, k KILL (9) can't be caught, s STOP (19) pauses, c CONT (18) resumes.",
		"TERM first: KILL on a process that would have exited on TERM costs points. Some ignore TERM.",
		"A stopped process keeps its memory: fill RAM and the OOM killer ends the round.",
		"Zombies (state Z) are already dead: signal their parent (PPID). Pause your own heavy jobs, don't kill them. Never touch systemd or Hyprland.",
	}
}

func (g *rogue) start() {
	g.nextSpawn = 1500 * time.Millisecond
	g.nextJob = firstJobAt
}

func (g *rogue) busy() bool { return true }

func (g *rogue) find(pid int) *proc {
	for _, p := range g.procs {
		if p.pid == pid {
			return p
		}
	}
	return nil
}

func (g *rogue) pick(names []string) string { return names[g.c.rng.IntN(len(names))] }

func (g *rogue) spawn(k pkind) {
	g.nextPID += 1 + g.c.rng.IntN(60)
	p := &proc{pid: g.nextPID, ppid: 1244, user: g.user, kind: k, state: 'R', cpu: 5, mem: 3 + g.c.rng.Float64()*3}
	if g.c.rng.IntN(3) == 0 {
		p.ppid = 1
	}
	switch k {
	case kPolite:
		p.name, p.want = g.pick(politeNames), 70+g.c.rng.Float64()*29
	case kStubborn:
		p.name, p.want = g.pick(stubbornNames), 75+g.c.rng.Float64()*24
	case kParent:
		p.name, p.want = g.pick(parentNames), 25+g.c.rng.Float64()*20
		p.nextChild = g.alive + 1500*time.Millisecond
	case kJob:
		p.name, p.want, p.mem = g.pick(jobNames), 85+g.c.rng.Float64()*10, 6+g.c.rng.Float64()*4
		g.c.flash(p.name+" started: your own job. Too hot? pause it (s)", g.c.s.blue, 4*time.Second)
	}
	g.procs = append(g.procs, p)
	if !g.moved && k != kJob {
		g.sel = p.pid
		g.noteSel(g.rows())
	}
}

// spawnGap is the mean time between runaways: 5 s at the start, shrinking
// steadily (2.1 s at 2:00, 0.9 s at 4:00), so faster players last longer.
func spawnGap(alive time.Duration) float64 {
	return max(0.45, 5*math.Exp(-alive.Seconds()/140))
}

func (g *rogue) spawnZombie(parent *proc) {
	g.nextPID += 1 + g.c.rng.IntN(8)
	g.procs = append(g.procs, &proc{pid: g.nextPID, ppid: parent.pid, user: parent.user, name: "[worker] <defunct>", kind: kZombie, state: 'Z'})
}

func (g *rogue) step(dt time.Duration) {
	g.alive += dt
	sec := dt.Seconds()

	// spawning, harder over time
	if g.alive >= g.nextSpawn {
		r := g.c.rng.Float64()
		k := kPolite
		switch {
		case g.alive > 40*time.Second && r < 0.18:
			k = kParent
		case g.alive > 15*time.Second && r < 0.45:
			k = kStubborn
		}
		g.spawn(k)
		gap := spawnGap(g.alive)
		g.nextSpawn = g.alive + time.Duration((gap*(0.7+0.6*g.c.rng.Float64()))*float64(time.Second))
	}
	if g.alive >= g.nextJob {
		has := slices.ContainsFunc(g.procs, func(p *proc) bool { return p.kind == kJob && !p.gone() })
		if !has {
			g.spawn(kJob)
		}
		g.nextJob = g.alive + 45*time.Second
	}

	total := 0.0
	for _, p := range g.procs {
		if p.gone() {
			continue
		}
		switch {
		case p.termAt > 0 && g.alive >= p.termAt:
			g.exit(p)
			continue
		case p.state == 'T' || p.state == 'Z':
			p.cpu = 0
		case p.termAt > 0:
			p.cpu *= math.Pow(0.2, sec) // winding down
		default:
			p.cpu += (p.want - p.cpu) * (1 - math.Exp(-sec/1.2))
		}
		if p.kind == kParent && p.state == 'R' && g.alive >= p.nextChild {
			g.spawnZombie(p)
			p.nextChild = g.alive + 2500*time.Millisecond
		}
		if p.kind == kJob && p.state == 'R' && p.termAt == 0 {
			p.progress += sec / jobWork.Seconds()
			if p.progress >= 1 {
				p.progress = 1
				g.jobsDone++
				g.points += 300
				g.exit(p)
				g.c.flash(p.name+" finished  +300", g.c.s.green, 2*time.Second)
				continue
			}
		}
		total += p.cpu
	}
	total = min(total, cores*100)

	// top-style refresh: jitter and states
	g.simAcc += dt
	if g.simAcc >= refresh {
		g.simAcc = 0
		for _, p := range g.procs {
			if p.gone() || p.state == 'T' || p.state == 'Z' {
				continue
			}
			if p.kind == kIdle || p.kind == kCritical {
				p.cpu = max(0, p.want*(0.5+g.c.rng.Float64()))
				p.state = 'S'
				if g.c.rng.IntN(6) == 0 {
					p.state = 'R'
				}
			} else {
				p.cpu = max(0, p.cpu+(g.c.rng.Float64()-0.5)*6)
			}
			p.mem = max(0.1, p.mem+(g.c.rng.Float64()-0.5)*0.1) // no drift: RAM only fills by holding processes
		}
		g.noteSel(g.rows())
		g.procs = slices.DeleteFunc(g.procs, func(p *proc) bool { return p.gone() && g.alive-p.goneAt > fadeOut })
		g.keepSel()
	}

	// a stopped process gets no CPU but keeps its memory
	if mem, stopped := g.memory(); mem >= memFull {
		g.over("OUT OF MEMORY", fmt.Sprintf("RAM ran out with %d stopped %s still holding theirs, and the kernel's OOM killer stepped in.", stopped, plural(stopped, "process", "processes")))
		return
	}

	target := 38 + 0.17*total
	g.temp += (target - g.temp) * (1 - math.Exp(-sec/2.2))
	if g.temp >= tempDeath {
		g.hot += dt
		if g.hot >= hotGrace {
			g.over("THERMAL SHUTDOWN", "The CPU passed 100°C and the machine powered off to protect itself.")
		}
	} else {
		g.hot = 0
	}
}

func (g *rogue) over(title, why string) {
	g.causeTitle, g.cause = title, why
	g.c.end()
}

func (g *rogue) exit(p *proc) {
	p.goneAt = max(g.alive, 1)
	p.cpu, p.termAt = 0, 0
	if p.kind == kParent {
		n := 0
		for _, z := range g.procs {
			if z.kind == kZombie && z.ppid == p.pid && !z.gone() {
				z.goneAt = g.alive
				n++
			}
		}
		if n > 0 {
			g.reaped += n
			g.points += 50 * n
			g.c.flash(fmt.Sprintf("%s is gone: %d zombie(s) reaped  +%d", p.name, n, 50*n), g.c.s.green, 2*time.Second)
		}
	}
}

// memory is the %MEM of every live process together, and how many of
// them are stopped runaways (your own paused jobs don't count).
func (g *rogue) memory() (mem float64, stopped int) {
	for _, p := range g.procs {
		if p.gone() {
			continue
		}
		mem += p.mem
		if p.state == 'T' && p.kind != kJob {
			stopped++
		}
	}
	return mem, stopped
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// noteSel remembers the selected row's position while its process is alive
// and not exiting. A dying process sinks in a %CPU sort, so its last row is
// no guide to where the player was looking.
func (g *rogue) noteSel(rows []*proc) {
	i := slices.IndexFunc(rows, func(p *proc) bool { return p.pid == g.sel })
	if i >= 0 && !rows[i].gone() && rows[i].termAt == 0 {
		g.selIdx = i
	}
}

// keepSel moves the selection when its process has vanished: to the live
// row nearest the remembered position, so under P the next hottest
// process takes over instead of whatever idles at the bottom.
func (g *rogue) keepSel() {
	rows := g.rows()
	if len(rows) == 0 || slices.ContainsFunc(rows, func(p *proc) bool { return p.pid == g.sel }) {
		return
	}
	g.selectNear(rows, g.selIdx)
}

// stayAt keeps the cursor near row at when the selected process has just
// moved away from it (STOP sinks it to the bottom of a %CPU sort), so the
// hottest processes stay in view: on the nearest runaway hog at or below
// row at, else the nearest one above. With no hog left the cursor stays on
// the stopped process. Either way the taught "s, then t or k" can't land
// on chromium, Hyprland or the player's own job.
func (g *rogue) stayAt(at int) {
	rows := g.rows()
	if at < 0 || slices.IndexFunc(rows, func(p *proc) bool { return p.pid == g.sel }) == at {
		return
	}
	for i := at; i < len(rows); i++ {
		if rows[i].hog() {
			g.sel, g.selIdx = rows[i].pid, i
			return
		}
	}
	for i := min(at, len(rows)) - 1; i >= 0; i-- {
		if rows[i].hog() {
			g.sel, g.selIdx = rows[i].pid, i
			return
		}
	}
	g.noteSel(rows)
}

// selectNear selects the live row nearest row i, below first.
func (g *rogue) selectNear(rows []*proc, i int) {
	i = min(i, len(rows)-1)
	g.sel, g.selIdx = rows[i].pid, i
	for d := 0; d < len(rows); d++ {
		if j := i + d; j < len(rows) && !rows[j].gone() {
			g.sel, g.selIdx = rows[j].pid, j
			return
		}
		if j := i - d; j >= 0 && !rows[j].gone() {
			g.sel, g.selIdx = rows[j].pid, j
			return
		}
	}
}

func (g *rogue) rows() []*proc {
	rows := slices.Clone(g.procs)
	switch g.sortBy {
	case "P":
		slices.SortStableFunc(rows, func(a, b *proc) int { return cmp.Or(cmp.Compare(b.cpu, a.cpu), cmp.Compare(a.pid, b.pid)) })
	case "M":
		slices.SortStableFunc(rows, func(a, b *proc) int { return cmp.Or(cmp.Compare(b.mem, a.mem), cmp.Compare(a.pid, b.pid)) })
	default:
		slices.SortStableFunc(rows, func(a, b *proc) int { return cmp.Compare(a.pid, b.pid) })
	}
	return rows
}

func (g *rogue) mark(p *proc, col color.Color) {
	p.flashUntil, p.flashCol = g.c.clock+450*time.Millisecond, col
}

func (g *rogue) key(k tea.KeyPressMsg) {
	rows := g.rows()
	i := slices.IndexFunc(rows, func(p *proc) bool { return p.pid == g.sel })
	switch k.String() {
	case "up":
		i = max(0, i-1)
	case "down":
		i = min(len(rows)-1, i+1)
	case "pgup":
		i = max(0, i-10)
	case "pgdown":
		i = min(len(rows)-1, i+10)
	case "home":
		i = 0
	case "end":
		i = len(rows) - 1
	case "P", "p":
		g.sortBy = "P"
		g.noteSel(g.rows())
		g.c.play("tick")
		return
	case "M", "m":
		g.sortBy = "M"
		g.noteSel(g.rows())
		g.c.play("tick")
		return
	case "N", "n":
		g.sortBy = "N"
		g.noteSel(g.rows())
		g.c.play("tick")
		return
	case "t", "T":
		g.signal(15)
		return
	case "k", "K", "9":
		g.signal(9)
		return
	case "s", "S":
		g.signal(19)
		return
	case "c", "C":
		g.signal(18)
		return
	default:
		return
	}
	if i >= 0 && i < len(rows) {
		g.sel = rows[i].pid
		g.moved = true
		g.noteSel(rows)
	}
}

func (g *rogue) signal(sig int) {
	s := g.c.s
	p := g.find(g.sel)
	if p == nil || p.gone() {
		return
	}
	say := func(col color.Color, f string, a ...any) {
		g.c.flash(fmt.Sprintf(f, a...), col, 2200*time.Millisecond)
		g.mark(p, col)
	}
	name := map[int]string{15: "TERM", 9: "KILL", 19: "STOP", 18: "CONT"}[sig]

	if p.kind == kCritical && sig != 18 {
		if p.pid == 1 {
			g.over("SYSTEM DOWN", "You sent "+name+" to PID 1. systemd is the init system: every other process descends from it.")
		} else {
			g.over("SESSION LOST", "You sent "+name+" to Hyprland, your desktop session. Everything on screen went with it.")
		}
		return
	}
	if p.state == 'Z' {
		say(s.magenta, "PID %d is a zombie, already dead: signal PPID %d", p.pid, p.ppid)
		return
	}
	switch sig {
	case 19:
		full := ""
		if mem, _ := g.memory(); mem >= memWarn {
			full = ". Memory nearly full"
		}
		if p.state == 'T' {
			say(s.subtle, "%s is already stopped%s", p.name, full)
			return
		}
		at := slices.Index(g.rows(), p)
		p.state, p.cpu = 'T', 0
		g.stayAt(at)
		switch {
		case full != "":
			say(s.red, "%s stopped%s", p.name, full)
		case p.kind == kJob:
			g.c.play("toggle")
			say(s.blue, "%s paused (STOP, 19): c on its row resumes it", p.name)
		default:
			g.c.play("toggle")
			say(s.blue, "%s got STOP (19): no CPU, keeps its memory", p.name)
		}
		return
	case 18:
		if p.state != 'T' {
			say(s.subtle, "%s isn't stopped, CONT does nothing", p.name)
			return
		}
		p.state = 'R'
		if p.pending {
			p.pending = false
			g.term(p)
			return
		}
		g.c.play("toggle")
		say(s.blue, "%s continues (CONT, 18)", p.name)
		return
	case 15:
		if p.termAt > 0 {
			say(s.subtle, "%s is already shutting down", p.name)
			return
		}
		if p.state == 'T' {
			p.pending = true
			say(s.yellow, "%s is stopped: TERM waits for CONT (c)", p.name)
			return
		}
		g.term(p)
	case 9:
		g.kill(p)
	}
}

// term delivers SIGTERM to a running process.
func (g *rogue) term(p *proc) {
	s := g.c.s
	say := func(col color.Color, f string, a ...any) {
		g.c.flash(fmt.Sprintf(f, a...), col, 2200*time.Millisecond)
		g.mark(p, col)
	}
	switch p.kind {
	case kStubborn:
		p.triedTerm = true
		say(s.orange, "%s ignores TERM (15). Time for KILL (k)", p.name)
		return
	case kPolite, kParent:
		g.points += 100
		g.tamed++
		say(s.green, "%s got TERM and is cleaning up  +100", p.name)
	case kJob:
		g.points -= 150
		g.oops++
		say(s.red, "you ended your own %s at %d%%  -150; s pauses it", p.name, int(p.progress*100))
	case kIdle:
		g.points -= 100
		g.oops++
		say(s.red, "%s was behaving  -100", p.name)
	}
	p.termAt = g.alive + time.Duration(500+g.c.rng.IntN(800))*time.Millisecond
}

func (g *rogue) kill(p *proc) {
	s := g.c.s
	say := func(col color.Color, f string, a ...any) {
		g.c.flash(fmt.Sprintf(f, a...), col, 2200*time.Millisecond)
		g.mark(p, col)
	}
	switch p.kind {
	case kStubborn:
		if p.triedTerm {
			g.points += 200
			say(s.green, "TERM first, then KILL: textbook  +200")
		} else {
			g.points += 150
			say(s.green, "%s can't catch KILL  +150", p.name)
		}
		g.tamed++
	case kPolite, kParent:
		switch {
		case p.termAt > 0:
			say(s.subtle, "%s was already exiting on TERM", p.name)
		case p.state == 'T': // TERM alone would have waited for CONT
			g.tamed++
			say(s.green, "%s KILLed  +0. TERM, then CONT: +100", p.name)
		default:
			g.points -= 50
			g.overkill++
			say(s.orange, "overkill  -50: %s would have exited on TERM", p.name)
		}
	case kJob:
		g.points -= 200
		g.oops++
		say(s.red, "you killed your own %s at %d%%  -200; s pauses it", p.name, int(p.progress*100))
	case kIdle:
		g.points -= 150
		g.oops++
		say(s.red, "%s was behaving  -150", p.name)
	}
	g.exit(p)
}

func (g *rogue) score() int { return max(0, int(g.alive.Seconds())*10+g.points) }

func (g *rogue) finish() Result {
	sum := fmt.Sprintf("%s survived · %d tamed", clock(g.alive), g.tamed)
	if g.overkill > 0 {
		sum += fmt.Sprintf(" · %d overkill", g.overkill)
	}
	if g.oops > 0 {
		sum += fmt.Sprintf(" · %d innocent", g.oops)
	}
	return Result{Score: g.score(), Summary: sum}
}

func clock(d time.Duration) string {
	return fmt.Sprintf("%d:%02d", int(d/time.Minute), int(d/time.Second)%60)
}

func (g *rogue) takeaway() string {
	if g.causeTitle == "OUT OF MEMORY" {
		return g.cause + " STOP (19) only pauses: a stopped process keeps all its memory until it is KILLed, or CONTinued and TERMed."
	}
	if g.cause != "" {
		return g.cause + " Remember: kill PID sends TERM (15) so programs can clean up; kill -9 only when TERM is ignored."
	}
	return "kill PID sends TERM (15) so programs can clean up; kill -9 only when TERM is ignored. A zombie is already dead: its parent has to reap it."
}

func (g *rogue) verdict() (string, bool) {
	if g.causeTitle != "" {
		return g.causeTitle, true
	}
	return "LOGGED OFF", false
}

func (g *rogue) status() string {
	s := g.c.s
	return s.c(s.subtle).Render("up ") + s.c(s.fg).Render(clock(g.alive)) +
		s.c(s.subtle).Render("   score ") + s.b(s.fg).Render(itoa(g.score()))
}

func (g *rogue) footer(w int) string {
	s := g.c.s
	sig := func(k, name, num string, col color.Color) string {
		return s.b(s.accent).Render(k) + " " + s.c(col).Render(name) + s.c(s.subtle).Render(" "+num)
	}
	sep := "  "
	if w < 76 {
		sep = " "
	}
	out := sig("t", "TERM", "15", s.green) + sep + sig("k", "KILL", "9", s.red) + sep +
		sig("s", "STOP", "19", s.blue) + sep + sig("c", "CONT", "18", s.cyan)
	// extras by priority (esc, then sorting, then arrows), shown in a fixed order
	room := w - lipgloss.Width(out)
	sortHint := "  P/M/N sort"
	if room < len("  esc pause")+len(sortHint)+len("  ↑↓ pick") {
		sortHint = "  P sort"
	}
	extras := []string{"  ↑↓ pick", sortHint, "  esc pause"}
	show := make([]bool, len(extras))
	for _, i := range []int{2, 1, 0} {
		if n := lipgloss.Width(extras[i]); n <= room {
			show[i], room = true, room-n
		}
	}
	for i, e := range extras {
		if show[i] {
			out += s.c(s.subtle).Render(e)
		}
	}
	return out
}

func (g *rogue) body(w, h int) []string {
	s := g.c.s
	iw := min(w-2, 84)
	pad := strings.Repeat(" ", max(0, (w-iw)/2))
	var out []string
	add := func(l string) { out = append(out, pad+l) }

	// gauge line
	tc := s.green
	switch {
	case g.temp >= 95:
		tc = s.red
		if (g.c.clock/(200*time.Millisecond))%2 == 0 {
			tc = s.orange
		}
	case g.temp >= tempWarn:
		tc = s.red
	case g.temp >= 70:
		tc = s.yellow
	}
	add(g.gaugeLine(iw, tc))
	if h >= 16 {
		add("")
	}

	// table
	userW := min(8, max(4, len(g.user)))
	pidW := 6
	if iw < 70 {
		pidW = 5
	}
	headSt := lipgloss.NewStyle().Foreground(s.ink).Background(s.sel).Bold(true)
	actSt := s.on(s.accent)
	colHead := func(key, text string, width int) string {
		padN := max(0, width-lipgloss.Width(text))
		if g.sortBy == key {
			return headSt.Render(strings.Repeat(" ", padN)) + actSt.Render(text)
		}
		return headSt.Render(strings.Repeat(" ", padN) + text)
	}
	pidLbl, cpuLbl, memLbl := "PID", "%CPU", "%MEM"
	switch g.sortBy {
	case "N":
		pidLbl = "PID▲"
	case "P":
		cpuLbl = "%CPU▼"
	case "M":
		memLbl = "%MEM▼"
	}
	head := headSt.Render("  ") +
		colHead("N", pidLbl, pidW) +
		headSt.Render(fmt.Sprintf(" %*s %-*s ", pidW, "PPID", userW, "USER")) +
		colHead("P", cpuLbl, 5) +
		headSt.Render(" ") +
		colHead("M", memLbl, 5) +
		headSt.Render(" S COMMAND")
	by := map[string]string{"N": "PID", "P": "%CPU", "M": "%MEM"}[g.sortBy]
	hw := lipgloss.Width(head)
	rightNote := "sorted by " + by + " "
	if hw+len(rightNote)+2 <= iw {
		head += headSt.Render(strings.Repeat(" ", iw-hw-len(rightNote)) + rightNote)
	} else if hw < iw {
		head += headSt.Render(strings.Repeat(" ", iw-hw))
	} else {
		head = padTo(head, iw)
	}
	add(head)
	rows := g.rows()
	// the table gets a fixed height (up to 20 rows), with the selected
	// process's details and messages right below it
	bottomN := 2
	room := max(1, min(20, h-len(out)-bottomN))
	// Scroll only as far as the selection needs, so a %CPU sort keeps the
	// hottest rows in view. While the selected process is on its way out
	// (sinking in that sort), the view stays where the player was looking.
	si := max(0, slices.IndexFunc(rows, func(p *proc) bool { return p.pid == g.sel }))
	if p := g.find(g.sel); p == nil || p.gone() || p.termAt > 0 {
		si = min(g.selIdx, len(rows)-1)
	}
	off := 0
	if len(rows) > room {
		off = min(max(0, si-room+2), len(rows)-room)
	}
	top := len(out)
	for i := off; i < len(rows) && i < off+room; i++ {
		add(g.row(rows[i], iw, pidW, userW))
	}
	for len(out) < top+room {
		out = append(out, "")
	}
	hotBelow := false
	if g.sortBy == "N" {
		for i := off + room; i < len(rows); i++ {
			if rows[i].hog() && rows[i].state == 'R' {
				hotBelow = true
				break
			}
		}
	}

	// detail of the selected process + message
	var bottom []string
	addB := func(l string) { bottom = append(bottom, pad+l) }
	if p := g.find(g.sel); p != nil {
		addB(g.detail(p, iw))
	} else {
		addB("")
	}
	switch l := g.warning(); {
	case g.c.bannerOn():
		addB(s.b(g.c.bannerCol).Render(trunc(g.c.banner, iw)))
	case l != "":
		addB(s.b(s.red).Render(trunc(l, iw)))
	case hotBelow:
		addB(s.b(s.orange).Render(trunc(" ↓ hot hog below · P sorts %CPU", iw)))
	default:
		addB("")
	}
	return settleNear(out, bottom, h, 0)
}

// warning is the advice line under the table while nothing flashes. Full
// memory ends the round at once, so STOP is suggested only while there is
// room left.
func (g *rogue) warning() string {
	mem, _ := g.memory()
	hot, full := g.temp >= tempWarn, mem >= memWarn
	switch {
	case hot && full:
		return " running hot, memory nearly full: TERM hogs, KILL stopped"
	case full:
		return " memory nearly full: stopped ones keep theirs. KILL them"
	case hot && mem >= 70:
		return " running hot: TERM the CPU hogs"
	case hot:
		return " running hot: TERM the CPU hogs, or STOP them"
	}
	return ""
}

// gaugeLine is the temperature gauge with CPU, memory and task counts,
// shortened to fit iw (the details go first, then the gauge shrinks).
func (g *rogue) gaugeLine(iw int, tc color.Color) string {
	s := g.c.s
	var running, stopped, zombies, n int
	var cpu float64
	for _, p := range g.procs {
		if p.gone() {
			continue
		}
		n++
		cpu += p.cpu
		switch p.state {
		case 'R':
			running++
		case 'T':
			stopped++
		case 'Z':
			zombies++
		}
	}
	mem, _ := g.memory()
	mc := s.fg
	switch {
	case mem >= memWarn:
		mc = s.red
	case mem >= 70:
		mc = s.yellow
	}
	icon := s.b(tc).Render("\uf2c9 ")
	temp := s.b(tc).Render(fmt.Sprintf(" %3.0f°C", g.temp))
	memS := s.c(s.subtle).Render("  mem ") + s.b(mc).Render(fmt.Sprintf("%2.0f%%", min(mem, 100)))
	tasks := func(full bool) string {
		out := ""
		if full {
			out = s.c(s.subtle).Render(fmt.Sprintf("  tasks %d: ", n)) + s.c(s.fg).Render(fmt.Sprintf("%d run", running))
		}
		if stopped > 0 {
			out += s.c(s.blue).Render(fmt.Sprintf(" %d stop", stopped))
		}
		if zombies > 0 {
			out += s.c(s.magenta).Render(fmt.Sprintf(" %d zombie", zombies))
		}
		if !full && out != "" {
			out = " " + out
		}
		return out
	}
	cpuS := func(full bool) string {
		if full {
			return s.c(s.subtle).Render(fmt.Sprintf("  cpu %3d%%/%d", int(cpu), cores*100))
		}
		return s.c(s.subtle).Render(fmt.Sprintf("  cpu %3d%%", int(cpu)))
	}
	fixed := lipgloss.Width(icon) + lipgloss.Width(temp)
	var info string
	for _, v := range []string{
		cpuS(true) + memS + tasks(true),
		cpuS(false) + memS + tasks(true),
		cpuS(false) + memS + tasks(false),
		memS + tasks(false),
		memS,
	} {
		info = v
		if fixed+10+lipgloss.Width(v) <= iw {
			break
		}
	}
	gw := max(10, min(40, iw-fixed-lipgloss.Width(info)-2))
	return icon + s.meter(gw, (g.temp-30)/(tempDeath-30), tc) + temp + info
}

func (g *rogue) row(p *proc, iw, pidW, userW int) string {
	s := g.c.s
	sel := p.pid == g.sel
	cmd := p.name
	switch p.kind {
	case kJob:
		cmd += fmt.Sprintf("  %d%%", int(p.progress*100))
	case kCritical:
		cmd += " "
	}
	if p.termAt > 0 {
		cmd += "  (exiting)"
	}
	line := fmt.Sprintf("%*d %*d %-*s %5.1f %5.1f %c %s", pidW, p.pid, pidW, p.ppid, userW, trunc(p.user, userW), p.cpu, p.mem, p.state, cmd)
	fg := s.fg
	switch {
	case p.gone():
		fg = s.subtle
	case p.state == 'Z':
		fg = s.magenta
	case p.state == 'T':
		fg = s.blue
	case p.kind == kJob:
		fg = s.cyan
	case p.cpu >= 50:
		fg = s.red
	case p.cpu >= 20:
		fg = s.orange
	case p.kind == kIdle || p.kind == kCritical:
		fg = s.dim
	}
	st := lipgloss.NewStyle().Foreground(fg)
	if p.gone() {
		st = st.Strikethrough(true)
	}
	prefix := "  "
	if sel {
		prefix = s.b(s.accent).Render("▸ ")
		st = st.Foreground(s.selCol(fg)).Background(s.sel).Bold(true)
	}
	if g.c.clock < p.flashUntil {
		st = lipgloss.NewStyle().Foreground(s.bg).Background(p.flashCol).Bold(true)
	}
	return prefix + st.Render(padTo(line, iw-2))
}

func (g *rogue) detail(p *proc, iw int) string {
	s := g.c.s
	var state, note string
	switch p.state {
	case 'R':
		state = "R running or runnable"
	case 'S':
		state = "S interruptible sleep"
	case 'T':
		state = "T stopped by job control signal"
	case 'Z':
		state = "Z defunct: terminated but not reaped by its parent"
	}
	switch {
	case p.state == 'Z':
		note = fmt.Sprintf("signal its parent, %d", p.ppid)
	case p.kind == kCritical && p.pid == 1:
		note = "PID 1, the init system: hands off"
	case p.kind == kCritical:
		note = "your desktop session: hands off"
	case p.kind == kJob:
		note = "your job: pause, don't kill"
	case p.state == 'T' && p.kind != kJob:
		note = "no CPU, keeps its memory"
	case p.kind == kStubborn && p.triedTerm:
		note = "ignores TERM"
	case p.kind == kParent:
		note = "never reaps its children"
	case p.cpu >= 50:
		note = "hogging a CPU core"
	}
	build := func(state string) string {
		l := s.b(s.accent).Render(fmt.Sprintf("PID %d ", p.pid)) + s.b(s.fg).Render(p.name) + s.c(s.subtle).Render("  "+state)
		if note != "" {
			l += s.c(s.subtle).Render(" · ") + s.c(s.yellow).Render(note)
		}
		return l
	}
	l := build(state)
	if lipgloss.Width(l) > iw && note != "" {
		l = build(state[:1]) // the letter alone; the note matters more
	}
	return trunc(l, iw)
}
