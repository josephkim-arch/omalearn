package arcade

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
)

const (
	blitzDur     = 45 * time.Second
	blitzQMax    = 10 * time.Second
	blitzQMin    = 4 * time.Second
	blitzPenalty = 3 * time.Second
	blitzMiss    = 150 // the k-th wrong answer in a row costs k*150 points
)

type blitzTick struct {
	tok uint64
	t   time.Time
}

type blitzQ struct {
	cmd  *lesson.Cmd
	text string // desc with the name redacted
	opts []*lesson.Cmd
	ans  int
}

type blitz struct {
	c     *core
	cmds  []*lesson.Cmd
	deck  []int
	di    int
	q     blitzQ
	sel   int
	left  time.Duration // total time left
	qLeft time.Duration // this question's time left
	qMax  time.Duration

	score, right, wrong, combo, bestCombo int
	misses                                int // wrong answers in a row
	reveal                                bool
	revealAt                              time.Duration
	picked                                int // -1 = timed out
	gain                                  int
}

// Fallback cards: descriptions are this machine's man page NAME lines (man -f),
// usage lines its --help.
var blitzFallback = []*lesson.Cmd{
	{Name: "ls", Desc: "list directory contents", Usage: "ls [OPTION]... [FILE]..."},
	{Name: "cp", Desc: "copy files and directories", Usage: "cp [OPTION]... [-T] SOURCE DEST"},
	{Name: "mv", Desc: "move (rename) files", Usage: "mv [OPTION]... [-T] SOURCE DEST"},
	{Name: "rm", Desc: "remove files or directories", Usage: "rm [OPTION]... [FILE]..."},
	{Name: "mkdir", Desc: "make directories", Usage: "mkdir [OPTION]... DIRECTORY..."},
	{Name: "pwd", Desc: "print name of current/working directory", Usage: "pwd [OPTION]..."},
	{Name: "cat", Desc: "concatenate files and print on the standard output", Usage: "cat [OPTION]... [FILE]..."},
	{Name: "head", Desc: "output the first part of files", Usage: "head [OPTION]... [FILE]..."},
	{Name: "tail", Desc: "output the last part of files", Usage: "tail [OPTION]... [FILE]..."},
	{Name: "sort", Desc: "sort lines of text files", Usage: "sort [OPTION]... [FILE]..."},
	{Name: "uniq", Desc: "report or omit repeated lines", Usage: "uniq [OPTION]... [INPUT [OUTPUT]]"},
	{Name: "wc", Desc: "word, line, and byte or character count", Usage: "wc [OPTION]... [FILE]..."},
	{Name: "chmod", Desc: "change file mode bits", Usage: "chmod [OPTION]... MODE[,MODE]... FILE..."},
	{Name: "kill", Desc: "terminate a process", Usage: "kill [options] <pid>|<pid>:<pidfd_ino>|<name>..."},
}

var nameWord = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)

// baseWord is the command a cheat-sheet name starts with.
func baseWord(name string) string {
	f := strings.Fields(name)
	if len(f) == 0 {
		return name
	}
	return f[0]
}

// Name words too common to hide ("head / tail in pipes").
var redactStop = map[string]bool{"a": true, "an": true, "the": true, "in": true, "of": true, "to": true, "and": true, "or": true}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)

// redact hides a cheat-sheet name inside desc, so a card can't be answered
// by matching words against the options. Every word of the name goes: "git
// commit" hides git and commit, "awk BEGIN/END" awk, BEGIN and END, "eza
// --tree" eza, --tree and tree. Flags match case-sensitively (-S is not
// -s), single letters only between spaces or brackets, and words of four
// or more letters also inside longer words ("sudoedit", "unalias").
func redact(name, desc string) string {
	var words, flags, short, long []string
	seen := map[string]bool{}
	add := func(list *[]string, tok string) {
		if !seen[tok] {
			seen[tok] = true
			*list = append(*list, regexp.QuoteMeta(tok))
		}
	}
	for _, f := range strings.FieldsFunc(name, func(r rune) bool { return r == '/' || r == ' ' || r == '\t' }) {
		f = strings.Trim(f, "()[]<>{},.:;'`\"|")
		if f == "" || redactStop[strings.ToLower(f)] {
			continue
		}
		if f[0] == '-' || f[0] == '+' {
			add(&flags, f)
			if f = strings.TrimLeft(f, "-+"); len(f) < 3 { // --tree also hides tree
				continue
			}
		}
		if len(f) == 1 {
			add(&short, f)
		} else {
			add(&words, f)
		}
		if len(f) >= 4 && plainWord.MatchString(f) {
			long = append(long, regexp.QuoteMeta(f))
		}
	}
	blank := func(n int) string { return strings.Repeat("▒", min(6, max(3, n))) }
	if len(long) > 0 {
		in := regexp.MustCompile(`(?i)` + strings.Join(long, "|"))
		desc = in.ReplaceAllStringFunc(desc, func(m string) string { return strings.Repeat("▒", min(6, len(m))) })
	}
	for _, re := range []*regexp.Regexp{
		wordRe(`(?i)`, `[^A-Za-z0-9_]`, `[^A-Za-z0-9_]`, words),
		wordRe(``, `[^A-Za-z0-9_-]`, `[^A-Za-z0-9_-]`, flags),
		wordRe(``, "[\\s(`\"]", "[\\s)`\",.;:]", short),
	} {
		if re == nil {
			continue
		}
		for range 3 { // overlapping matches share a boundary character
			desc = re.ReplaceAllStringFunc(desc, func(m string) string {
				sm := re.FindStringSubmatch(m)
				return sm[1] + blank(len(sm[2])) + sm[3]
			})
		}
	}
	return desc
}

// wordRe matches any of toks as a whole word between the given boundaries.
func wordRe(flags, before, after string, toks []string) *regexp.Regexp {
	if len(toks) == 0 {
		return nil
	}
	return regexp.MustCompile(flags + `(^|` + before + `)(` + strings.Join(toks, "|") + `)($|` + after + `)`)
}

func newBlitz(c *core, cmds []*lesson.Cmd) *blitz {
	g := &blitz{c: c, left: blitzDur, qMax: blitzQMax}
	seen := map[string]bool{}
	for _, cmd := range cmds {
		if cmd == nil || !nameWord.MatchString(baseWord(cmd.Name)) || len(cmd.Desc) < 12 || seen[cmd.Name] {
			continue
		}
		seen[cmd.Name] = true
		g.cmds = append(g.cmds, cmd)
	}
	bases := map[string]bool{}
	for _, cmd := range g.cmds {
		bases[baseWord(cmd.Name)] = true
	}
	if len(bases) < 8 {
		for _, cmd := range blitzFallback {
			if !seen[cmd.Name] {
				seen[cmd.Name] = true
				g.cmds = append(g.cmds, cmd)
			}
		}
	}
	g.deck = c.rng.Perm(len(g.cmds))
	g.newQ()
	return g
}

func trackOf(c *lesson.Cmd) string {
	if c.Lesson != nil && c.Lesson.Track != nil {
		return c.Lesson.Track.ID
	}
	return ""
}

func (g *blitz) newQ() {
	if g.di >= len(g.deck) {
		g.deck, g.di = g.c.rng.Perm(len(g.cmds)), 0
	}
	ans := g.cmds[g.deck[g.di]]
	g.di++
	used := map[string]bool{baseWord(ans.Name): true}
	opts := []*lesson.Cmd{ans}
	pick := func(sameTrack bool) {
		for _, i := range g.c.rng.Perm(len(g.cmds)) {
			if len(opts) == 4 {
				return
			}
			d := g.cmds[i]
			if used[baseWord(d.Name)] || (sameTrack && (trackOf(d) == "" || trackOf(d) != trackOf(ans))) {
				continue
			}
			used[baseWord(d.Name)] = true
			opts = append(opts, d)
		}
	}
	pick(true)
	pick(false)
	g.c.rng.Shuffle(len(opts), func(i, j int) { opts[i], opts[j] = opts[j], opts[i] })
	g.q = blitzQ{cmd: ans, text: redact(ans.Name, ans.Desc), opts: opts}
	for i, o := range opts {
		if o == ans {
			g.q.ans = i
		}
	}
	g.sel, g.reveal, g.qLeft = -1, false, g.qMax // nothing picked yet: enter alone answers nothing
}

func (g *blitz) tickOf(msg tea.Msg) (uint64, time.Time, bool) {
	t, ok := msg.(blitzTick)
	return t.tok, t.t, ok
}
func (g *blitz) newTick(tok uint64, t time.Time) tea.Msg { return blitzTick{tok, t} }

func (g *blitz) rules() []string {
	return []string{
		"A command's description appears with its name blanked out. Pick the command: 1-4, or arrows and enter.",
		"Each question has its own shrinking timer, and it gets shorter as you go. Answer fast for bonus points.",
		"Right answers in a row build a combo multiplier (up to x3). A wrong answer or a timeout costs 3 seconds of the 45.",
		"Guessing doesn't pay: a wrong answer also costs 150 points, 300 if the one before was wrong too, and so on.",
	}
}

func (g *blitz) start() {}

func (g *blitz) busy() bool { return true }

// mult is the combo multiplier: x2 after 3 right in a row, x3 after 6.
func (g *blitz) mult() int { return min(3, 1+g.combo/3) }

func (g *blitz) step(dt time.Duration) {
	if g.reveal {
		hold := 700 * time.Millisecond
		if g.picked != g.q.ans {
			hold = 2200 * time.Millisecond
		}
		if g.c.clock-g.revealAt >= hold {
			g.advance()
		}
		return
	}
	g.left -= dt
	g.qLeft -= dt
	if g.left <= 0 {
		g.left = 0
		g.c.end()
		return
	}
	if g.qLeft <= 0 {
		g.answer(-1)
	}
}

func (g *blitz) advance() {
	if g.left <= 0 {
		g.c.end()
		return
	}
	g.newQ()
}

func (g *blitz) answer(i int) {
	g.reveal, g.revealAt, g.picked = true, g.c.clock, i
	s := g.c.s
	if i == g.q.ans {
		g.right++
		g.misses = 0
		g.combo++
		g.bestCombo = max(g.bestCombo, g.combo)
		frac := float64(g.qLeft) / float64(g.qMax)
		g.gain = (100 + int(100*frac)) * g.mult()
		g.score += g.gain
		g.qMax = max(blitzQMin, g.qMax-400*time.Millisecond)
		msg := fmt.Sprintf("+%d", g.gain)
		if g.mult() > 1 {
			msg += fmt.Sprintf("  combo x%d", g.mult())
		}
		g.c.flash(msg, s.green, 700*time.Millisecond)
		return
	}
	g.wrong++
	g.combo = 0
	g.left -= blitzPenalty
	if i < 0 { // not an answer: costs time only, and ends a run of wrong ones
		g.misses = 0
		g.c.flash("too slow  -3s", s.red, 1200*time.Millisecond)
		return
	}
	g.misses++
	g.score -= blitzMiss * g.misses // may go below 0: a guess has to cost something
	g.c.flash(fmt.Sprintf("wrong  -%d  -3s", blitzMiss*g.misses), s.red, 1200*time.Millisecond)
}

func (g *blitz) key(k tea.KeyPressMsg) {
	key := k.String()
	if g.reveal {
		if g.c.clock-g.revealAt > 300*time.Millisecond && (key == "enter" || key == "space") {
			g.advance()
		}
		return
	}
	n := len(g.q.opts)
	switch key {
	case "up", "k", "left", "h", "shift+tab":
		g.sel = (max(g.sel, 0) + n - 1) % n
		g.c.play("tick")
	case "down", "j", "right", "l", "tab":
		g.sel = (g.sel + 1) % n
		g.c.play("tick")
	case "enter", "space":
		if g.sel >= 0 {
			g.answer(g.sel)
		}
	default:
		if d, err := strconv.Atoi(key); err == nil && d >= 1 && d <= n {
			g.sel = d - 1
			g.answer(g.sel)
		}
	}
}

func (g *blitz) finish() Result {
	return Result{Score: max(0, g.score), Summary: fmt.Sprintf("%d right · %d wrong · best combo %d", g.right, g.wrong, g.bestCombo)}
}

func (g *blitz) takeaway() string {
	return "Forgot a command's name? apropos KEYWORD (or man -k KEYWORD) searches the names and short descriptions of the manual pages."
}

func (g *blitz) verdict() (string, bool) { return "TIME!", false }

func (g *blitz) status() string {
	s := g.c.s
	out := s.c(s.subtle).Render("score ") + s.b(s.fg).Render(itoa(g.score))
	if m := g.mult(); m > 1 {
		out = s.on(s.orange).Render(fmt.Sprintf(" x%d ", m)) + "  " + out
	}
	return out
}

func (g *blitz) footer(w int) string {
	if g.reveal {
		return g.c.s.keysFit(w, "enter", "next", "esc", "pause")
	}
	return g.c.s.keysFit(w, "1-4", "answer", "↑↓", "move", "enter", "pick", "esc", "pause")
}

func (g *blitz) body(w, h int) []string {
	s := g.c.s
	iw := min(w-4, 76)
	pad := strings.Repeat(" ", max(0, (w-iw)/2))
	var out []string
	add := func(l ...string) {
		for _, x := range l {
			out = append(out, pad+x)
		}
	}
	text := wrapLines(g.q.text, iw-4)
	// Budget optional blank spacers against the actual wrapped card height so
	// 3+ line descriptions never push the feedback banner off a 60x18 screen.
	room := h - 1 // bottom stats take 1 row
	base := 1 + (len(text) + 2) + 1 + len(g.q.opts) + 2
	spare := room - base
	gapOpts := spare >= 1
	gapTimer := spare >= 2
	gapMeter := spare >= 3

	secs := int((g.left + time.Second - 1) / time.Second)
	tcol := s.accent
	if g.left < 10*time.Second {
		tcol = s.red
	}
	add(s.bar(iw-6, float64(g.left)/float64(blitzDur), tcol) + s.b(tcol).Render(fmt.Sprintf(" %3ds", secs)))
	if gapTimer {
		add("")
	}

	// the question card
	border := s.muted
	switch {
	case g.reveal && g.picked == g.q.ans:
		border = s.green
	case g.reveal:
		border = s.red
	}
	bs := s.c(border)
	title := " which command? "
	card := []string{bs.Render("╭─") + s.b(s.accent).Render(title) + bs.Render(strings.Repeat("─", max(0, iw-3-len(title)))+"╮")}
	for _, l := range text {
		l = strings.ReplaceAll(l, "▒", "\x00")
		var b strings.Builder
		for _, part := range strings.SplitAfter(l, "\x00") {
			if strings.HasSuffix(part, "\x00") {
				b.WriteString(s.c(s.fg).Render(strings.TrimSuffix(part, "\x00")))
				b.WriteString(s.c(s.accent).Render("▒"))
			} else {
				b.WriteString(s.c(s.fg).Render(part))
			}
		}
		card = append(card, bs.Render("│ ")+padTo(b.String(), iw-4)+bs.Render(" │"))
	}
	card = append(card, bs.Render("╰"+strings.Repeat("─", iw-2)+"╯"))
	add(card...)

	qcol := s.cyan
	frac := float64(g.qLeft) / float64(g.qMax)
	if frac < 0.3 {
		qcol = s.orange
	}
	if g.reveal {
		add(strings.Repeat(" ", iw))
	} else {
		bw := int(float64(iw) * float64(g.qMax) / float64(blitzQMax))
		add(s.meter(bw, frac, qcol))
	}
	if gapMeter {
		add("")
	}
	for i, o := range g.q.opts {
		num := fmt.Sprintf(" %d ", i+1)
		var row string
		switch {
		case g.reveal && i == g.q.ans:
			row = s.on(s.green).Render(" ✓ ") + " " + s.b(s.green).Render(o.Name)
		case g.reveal && i == g.picked:
			row = s.on(s.red).Render(" ✗ ") + " " + s.c(s.red).Strikethrough(true).Render(o.Name)
		case g.reveal:
			row = s.c(s.subtle).Render(num + " " + o.Name)
		case i == g.sel: // marked by more than colour: enter answers this one
			row = s.on(s.accent).Render(num) + " " + s.b(s.fg).Render(o.Name) + s.b(s.accent).Render("  ◂")
		default:
			row = s.c(s.subtle).Render(num) + " " + s.c(s.fg).Render(o.Name)
		}
		add(row)
	}
	if gapOpts {
		add("")
	}
	// fixed slots when there is room, so nothing jumps when an answer is revealed
	if g.reveal && g.q.cmd.Usage != "" {
		add(s.c(s.subtle).Render("usage  ") + s.c(s.accent).Render(trunc(g.q.cmd.Usage, iw-7)))
	} else if spare >= 0 {
		add("")
	}
	if g.c.bannerOn() {
		add(s.b(g.c.bannerCol).Render(g.c.banner))
	} else {
		add("")
	}
	flames := ""
	if g.combo > 0 {
		flames = s.b(s.orange).Render(strings.Repeat("\U000f0238", min(g.combo, 10))) + s.c(s.subtle).Render(fmt.Sprintf(" combo %d", g.combo))
	}
	return settleNear(out, []string{pad + s.c(s.subtle).Render(fmt.Sprintf("%d right  %d wrong   ", g.right, g.wrong)) + flames}, h, 1)
}
