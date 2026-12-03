package arcade

import (
	"fmt"
	"image/color"
	"regexp"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"omalearn/internal/lesson"
)

const sprintDur = 60 * time.Second

type sprintTick struct {
	tok uint64
	t   time.Time
}

type sprintItem struct {
	text string
	cmd  *lesson.Cmd
}

type sprint struct {
	c    *core
	pool []sprintItem
	deck []int
	di   int

	cur        sprintItem
	typed      []rune
	prev       string
	left       time.Duration
	keys, good int // keystrokes, correct keystrokes
	doneChars  int
	completed  int
	streak     int
	bestStreak int
	clean      bool // no wrong key on the current command
	errAt      time.Duration
	okAt       time.Duration
	gain       int
}

// Built-in practice lines, used when the curriculum gives too few. Notes
// paraphrase this machine's --help / man pages.
var sprintFallback = []lesson.Cmd{
	{Example: "ls -la", Name: "ls", Desc: "-l use a long listing format, -a do not ignore entries starting with ."},
	{Example: "cd ~/Downloads", Name: "cd", Desc: "change the shell working directory; ~ is your home"},
	{Example: "mkdir -p projects/demo", Name: "mkdir", Desc: "-p: no error if existing, make parent directories as needed"},
	{Example: "cp -r notes backup", Name: "cp", Desc: "-r: copy directories recursively"},
	{Example: "grep -rn TODO .", Name: "grep", Desc: "-r search directories recursively, -n prefix each match with its line number"},
	{Example: "find . -name '*.log'", Name: "find", Desc: "search for files in a directory hierarchy; -name matches the file name against a glob"},
	{Example: "sort names.txt | uniq -c", Name: "uniq", Desc: "-c prefixes lines by the number of occurrences; sort first so equal lines are adjacent"},
	{Example: "head -n 5 access.log", Name: "head", Desc: "print the first 5 lines instead of the first 10"},
	{Example: "chmod +x deploy.sh", Name: "chmod", Desc: "change file mode bits: +x adds execute permission"},
	{Example: "ps aux | grep ssh", Name: "ps", Desc: "ps aux lists every process on the system (BSD syntax); grep keeps the ssh lines"},
	{Example: "kill -15 4321", Name: "kill", Desc: "send signal 15 (TERM) to PID 4321, asking it to exit"},
	{Example: "journalctl -b -p err", Name: "journalctl", Desc: "-b current boot, -p err: priority err and more important"},
	{Example: "systemctl --user status", Name: "systemctl", Desc: "--user connects to the user service manager; status shows runtime status"},
	{Example: "du -sh ~/.cache", Name: "du", Desc: "-s display only a total for each argument, -h human readable sizes"},
	{Example: "df -h", Name: "df", Desc: "report file system space usage, -h in powers of 1024 (e.g. 1023M)"},
	{Example: "tar -czf backup.tar.gz notes", Name: "tar", Desc: "-c create a new archive, -z filter it through gzip, -f archive file name"},
	{Example: "wc -l *.txt", Name: "wc", Desc: "-l print the newline counts of every .txt file"},
	{Example: "echo $PATH", Name: "echo", Desc: "PATH: the colon-separated list of directories the shell looks in for commands"},
	{Example: "tail -n 20 app.log", Name: "tail", Desc: "output the last 20 lines instead of the last 10"},
	{Example: "pacman -Qi bash", Name: "pacman", Desc: "-Q query the package database, -i view package information"},
}

var (
	placeholder = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	printable   = regexp.MustCompile(`^[ -~]+$`)
	word        = regexp.MustCompile(`[A-Za-z0-9_]+`)
)

// sprintable reports whether a cheat-sheet line is a concrete command worth
// typing. Usage lines (usage=true) are syntax summaries, so they must start
// with the command itself and carry no placeholders (FILE, NAME, [opts]).
func sprintable(s string, cmd *lesson.Cmd, usage bool) bool {
	s = strings.TrimSpace(s)
	if len(s) < 4 || len(s) > 52 || !printable.MatchString(s) || strings.HasPrefix(s, "#") {
		return false
	}
	if usage {
		if strings.ContainsAny(s, "[]|<>{}") || strings.Contains(s, "...") {
			return false
		}
		first, ok := strings.Fields(s)[0], false
		for _, part := range strings.Split(cmd.Name, "/") {
			ok = ok || first == baseWord(part) || first == "sudo"
		}
		if !ok {
			return false // prose such as "one pattern per line"
		}
		for _, tok := range word.FindAllString(s, -1) {
			if len(tok) >= 2 && placeholder.MatchString(tok) && tok != "HEAD" {
				return false // hyprctl getoption SECTION:OPTION
			}
		}
	}
	for _, f := range strings.Fields(s) {
		if placeholder.MatchString(strings.Trim(f, ",.:;")) && (usage || len(f) > 2) {
			return false // FILE, PID, CMD1
		}
	}
	return true
}

func newSprint(c *core, cmds []*lesson.Cmd) *sprint {
	g := &sprint{c: c, left: sprintDur, clean: true}
	seen := map[string]bool{}
	add := func(t string, cmd *lesson.Cmd) {
		t = lesson.NormalizeCmd(t)
		if !seen[t] {
			seen[t] = true
			g.pool = append(g.pool, sprintItem{t, cmd})
		}
	}
	for _, cmd := range cmds {
		if cmd == nil {
			continue
		}
		if sprintable(cmd.Example, cmd, false) {
			add(cmd.Example, cmd)
		}
		if sprintable(cmd.Usage, cmd, true) {
			add(cmd.Usage, cmd)
		}
	}
	if len(g.pool) < 12 {
		for i := range sprintFallback {
			add(sprintFallback[i].Example, &sprintFallback[i])
		}
	}
	g.deck = c.rng.Perm(len(g.pool))
	g.cur = g.pool[g.deck[0]]
	return g
}

func (g *sprint) tickOf(msg tea.Msg) (uint64, time.Time, bool) {
	t, ok := msg.(sprintTick)
	return t.tok, t.t, ok
}
func (g *sprint) newTick(tok uint64, t time.Time) tea.Msg { return sprintTick{tok, t} }

func (g *sprint) rules() []string {
	return []string{
		"Real commands from your lessons scroll in. Type each one exactly; it advances the moment it matches.",
		"Mistakes turn red: fix them with backspace (ctrl+w drops a word, ctrl+u the line).",
		"Clean commands in a row build a streak. Score is correct characters weighted by accuracy.",
	}
}

func (g *sprint) start() {}

func (g *sprint) step(dt time.Duration) {
	g.left -= dt
	if g.left <= 0 {
		g.left = 0
		g.c.end()
	}
}

func (g *sprint) busy() bool { return true }

func (g *sprint) target() []rune { return []rune(g.cur.text) }

func (g *sprint) prefixOK() int {
	t := g.target()
	n := 0
	for n < len(g.typed) && n < len(t) && g.typed[n] == t[n] {
		n++
	}
	return n
}

func (g *sprint) key(k tea.KeyPressMsg) {
	switch k.String() {
	case "backspace":
		if len(g.typed) > 0 {
			g.typed = g.typed[:len(g.typed)-1]
		}
		return
	case "ctrl+w", "alt+backspace", "ctrl+backspace":
		i := len(g.typed)
		for i > 0 && g.typed[i-1] == ' ' {
			i--
		}
		for i > 0 && g.typed[i-1] != ' ' {
			i--
		}
		g.typed = g.typed[:i]
		return
	case "ctrl+u":
		g.typed = g.typed[:0]
		return
	}
	if k.Text == "" || k.Mod.Contains(tea.ModCtrl) || k.Mod.Contains(tea.ModAlt) {
		return
	}
	t := g.target()
	for _, r := range k.Text {
		if r < ' ' || r > '~' {
			continue
		}
		pos := len(g.typed)
		g.keys++
		if pos < len(t) && r == t[pos] {
			g.good++
		} else {
			g.clean = false
			g.streak = 0
			g.errAt = g.c.clock
		}
		if pos < len(t)+6 {
			g.typed = append(g.typed, r)
		}
		if string(g.typed) == g.cur.text {
			g.complete()
			return
		}
	}
}

func (g *sprint) complete() {
	n := len(g.target())
	g.doneChars += n
	g.completed++
	if g.clean {
		g.streak++
		g.bestStreak = max(g.bestStreak, g.streak)
	}
	g.gain, g.okAt = n, g.c.clock
	g.prev = g.cur.text
	g.typed = g.typed[:0]
	g.clean = true
	g.di++
	if g.di >= len(g.deck) {
		g.deck = g.c.rng.Perm(len(g.pool))
		g.di = 0
	}
	g.cur = g.pool[g.deck[g.di]]
}

func (g *sprint) elapsed() time.Duration { return sprintDur - g.left }

func (g *sprint) chars() int { return g.doneChars + g.prefixOK() }

func (g *sprint) acc() float64 {
	if g.keys == 0 {
		return 1
	}
	return float64(g.good) / float64(g.keys)
}

func (g *sprint) wpm() int {
	e := g.elapsed()
	if e < 3*time.Second {
		e = 3 * time.Second
	}
	return int(float64(g.chars()) / 5 / e.Minutes())
}

func (g *sprint) score() int {
	a := g.acc()
	return int(float64(g.chars())*a*a + 0.5)
}

func (g *sprint) finish() Result {
	return Result{Score: g.score(), Summary: fmt.Sprintf("%d wpm · %d%% accuracy · %d commands", g.wpm(), int(g.acc()*100+0.5), g.completed)}
}

func (g *sprint) takeaway() string {
	return "In bash, ctrl+w deletes the word before the cursor and ctrl+u everything before it: faster than holding backspace."
}

func (g *sprint) verdict() (string, bool) { return "TIME!", false }

func (g *sprint) status() string {
	s := g.c.s
	return s.c(s.subtle).Render("score ") + s.b(s.fg).Render(itoa(g.score()))
}

func (g *sprint) footer(w int) string {
	return g.c.s.keysFit(w, "type", "the command", "ctrl+w", "word", "ctrl+u", "line", "esc", "quit")
}

func (g *sprint) flames() string {
	s := g.c.s
	n := min(g.streak, 8)
	if n == 0 {
		return s.c(s.subtle).Render("no streak")
	}
	cols := []color.Color{s.red, s.orange, s.yellow}
	var b strings.Builder
	ph := int(g.c.clock / (110 * time.Millisecond))
	for i := 0; i < n; i++ {
		b.WriteString(s.b(cols[(i+ph)%3]).Render("\U000f0238"))
	}
	return b.String() + s.b(s.orange).Render(fmt.Sprintf(" %d", g.streak))
}

// renderTarget colours the target per character: correct, wrong, cursor, untyped.
func (g *sprint) renderTarget() string {
	s := g.c.s
	t := g.target()
	cursorOn := (g.c.clock/(400*time.Millisecond))%2 == 0 || g.c.clock-g.errAt < 300*time.Millisecond
	var b strings.Builder
	okSt := s.c(s.green)
	badSt := lipgloss.NewStyle().Foreground(s.bg).Background(s.red)
	todo := s.c(s.fg)
	cur := lipgloss.NewStyle().Foreground(s.bg).Background(s.accent)
	if !cursorOn {
		cur = lipgloss.NewStyle().Foreground(s.accent).Underline(true)
	}
	for i, r := range t {
		ch := string(r)
		switch {
		case i < len(g.typed) && g.typed[i] == r:
			b.WriteString(okSt.Render(ch))
		case i < len(g.typed):
			if r == ' ' {
				ch = "·"
			}
			b.WriteString(badSt.Render(ch))
		case i == len(g.typed):
			b.WriteString(cur.Render(ch))
		default:
			b.WriteString(todo.Render(ch))
		}
	}
	for i := len(t); i < len(g.typed); i++ {
		ch := string(g.typed[i])
		if ch == " " {
			ch = "·"
		}
		b.WriteString(badSt.Render(ch))
	}
	if len(g.typed) >= len(t) {
		b.WriteString(cur.Render(" "))
	}
	return b.String()
}

func (g *sprint) body(w, h int) []string {
	s := g.c.s
	iw := min(w-4, 80)
	pad := strings.Repeat(" ", max(0, (w-iw)/2))
	secs := int((g.left + time.Second - 1) / time.Second)
	tcol := s.accent
	if g.left < 10*time.Second {
		tcol = s.red
		if (g.c.clock/(250*time.Millisecond))%2 == 0 {
			tcol = s.orange
		}
	}
	timer := s.bar(iw-6, float64(g.left)/float64(sprintDur), tcol) + s.b(tcol).Render(fmt.Sprintf(" %3ds", secs))

	prompt := s.b(s.accent).Render("❯ ")
	if g.c.clock-g.errAt < 250*time.Millisecond {
		prompt = s.b(s.red).Render("❯ ")
	} else if g.c.clock-g.okAt < 350*time.Millisecond {
		prompt = s.b(s.green).Render("❯ ")
	}
	line := prompt + g.renderTarget()

	prev := ""
	if g.prev != "" {
		prev = s.c(s.green).Render("✓ ") + s.c(s.subtle).Render(g.prev)
		if d := g.c.clock - g.okAt; d < 700*time.Millisecond {
			prev += s.b(s.green).Render(fmt.Sprintf("  +%d", g.gain))
		}
	}
	info := ""
	if g.cur.cmd != nil {
		info = s.b(s.cyan).Render(g.cur.cmd.Name) + s.c(s.subtle).Render("  "+g.cur.cmd.Desc)
	}
	var next []string
	for i := 1; i <= 2; i++ {
		it := g.pool[g.deck[(g.di+i)%len(g.deck)]]
		next = append(next, s.c(s.subtle).Render("  "+it.text))
	}

	pct := int(g.acc()*100 + 0.5)
	accCol := s.green
	if pct < 90 {
		accCol = s.yellow
	}
	if pct < 75 {
		accCol = s.red
	}
	stats := s.b(s.fg).Render(itoa(g.wpm())) + s.c(s.subtle).Render(" wpm   ") +
		s.b(accCol).Render(fmt.Sprintf("%d%%", pct)) + s.c(s.subtle).Render(" accuracy   ") + g.flames()

	var out []string
	add := func(l ...string) {
		for _, x := range l {
			out = append(out, pad+x)
		}
	}
	add(timer)
	if h >= 14 {
		add("")
	}
	add(prev)
	if h >= 12 {
		add("")
	}
	add(line)
	for _, l := range wrapLines(info, iw-2) {
		add("  " + l)
	}
	if h >= 16 {
		add("")
	}
	if h >= 11 {
		add(s.c(s.subtle).Render("next"))
		add(next...)
	}
	return settleNear(out, []string{pad + stats}, h, 2)
}
