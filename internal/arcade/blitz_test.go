package arcade

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

func TestRedact(t *testing.T) {
	cases := [][3]string{
		{"sort", "Sort lines; sort -n numerically.", "▒▒▒▒ lines; ▒▒▒▒ -n numerically."},
		{"whoami / id / groups", "Print who you are; id shows identity and groups.", "Print who you are; ▒▒▒ shows identity and ▒▒▒▒▒▒."},
		{"systemctl start/stop/restart", "Use systemctl to start a unit.", "Use ▒▒▒▒▒▒ to ▒▒▒▒▒ a unit."},
		{"usermod -aG", "usermod adds groups", "▒▒▒▒▒▒ adds groups"},
		{"alias", "`alias` lists, `unalias NAME` removes", "`▒▒▒▒▒` lists, `un▒▒▒▒▒ NAME` removes"},
		{"cat", "concatenate with cat", "concatenate with ▒▒▒"},
		{"resolvectl dns", "DNS servers resolvectl uses", "▒▒▒ servers ▒▒▒▒▒▒ uses"},
		{"git commit", "Record staged changes as a new commit; git log lists them.", "Record staged changes as a new ▒▒▒▒▒▒; ▒▒▒ log lists them."},
		{"sudo", "sudoedit edits a root-owned file", "▒▒▒▒edit edits a root-owned file"},
		{"eza --tree", "Show a tree. lt is eza --tree --level=2", "Show a ▒▒▒▒. lt is ▒▒▒ --▒▒▒▒ --level=2"},
		{"sed -n p", "-n turns off printing, so only lines the p command prints appear.", "▒▒▒ turns off printing, so only lines the ▒▒▒ command prints appear."},
		{"pacman -S", "Install packages; -s searches the repositories.", "Install packages; -s searches the repositories."},
		{"systemctl --user", "your per-user systemd", "your per-▒▒▒▒ systemd"},
		{"awk BEGIN/END", "BEGIN runs first, END after the last line.", "▒▒▒▒▒ runs first, ▒▒▒ after the last line."},
		{"head / tail in pipes", "Keep only the first N lines in a pipe.", "Keep only the first N lines in a pipe."},
		{"sed s///", "Omarchy's sed: s replaces", "Omarchy's ▒▒▒: ▒▒▒ replaces"},
	}
	for _, c := range cases {
		if got := redact(c[0], c[1]); got != c[2] {
			t.Errorf("redact(%q)\n got %q\nwant %q", c[0], got, c[2])
		}
	}
}

func TestBlitzSession(t *testing.T) {
	for _, cmds := range [][]*lesson.Cmd{fixtureCmds(), realCmds(t), nil} {
		g := New("blitz", theme.Fallback, cmds, 1000, 5)
		d := startPlay(t, g)
		b := d.c.g.(*blitz)
		n := 0
		for d.c.ph == phPlay {
			q := b.q
			if len(q.opts) != 4 {
				t.Fatalf("%d options", len(q.opts))
			}
			names := map[string]bool{}
			for _, o := range q.opts {
				if names[baseWord(o.Name)] {
					t.Fatalf("duplicate option %q", o.Name)
				}
				names[baseWord(o.Name)] = true
			}
			if strings.Contains(strings.ToLower(q.text), strings.ToLower(baseWord(q.cmd.Name))+" ") && len(baseWord(q.cmd.Name)) > 3 {
				t.Logf("name may leak: %q in %q", q.cmd.Name, q.text)
			}
			if !b.reveal {
				d.tick(10)
				switch n % 5 {
				case 3:
					d.key(itoa((q.ans+1)%4 + 1)) // wrong
				case 4:
					d.key("down")
					b.sel = q.ans
					d.key("enter")
				default:
					d.key(itoa(q.ans + 1))
				}
				n++
				if n%7 == 0 {
					checkAll(t, g, "blitz reveal")
				}
			}
			d.tick(5)
		}
		r := finishResults(t, g, d, "blitz")
		if b.right == 0 || b.wrong == 0 || r.Score <= 0 {
			t.Fatalf("%+v", r)
		}
		t.Logf("blitz: %+v (best combo %d)", r, b.bestCombo)
	}
}

func TestBlitzTimeout(t *testing.T) {
	g := New("blitz", theme.Fallback, fixtureCmds(), 0, 5)
	d := startPlay(t, g)
	b := d.c.g.(*blitz)
	d.tick(int(blitzQMax/fast) + 2)
	if !b.reveal || b.picked != -1 || b.wrong != 1 {
		t.Fatalf("timeout not counted: reveal=%v picked=%d wrong=%d", b.reveal, b.picked, b.wrong)
	}
	for d.c.ph == phPlay {
		d.tick(10)
	}
	finishResults(t, g, d, "blitz")
}

// TestRedactRealCurriculum: no word of a card's name stays readable in its
// description (whole words; four letters or more also inside words), so no
// card can be answered by matching words against the options.
func TestRedactRealCurriculum(t *testing.T) {
	cmds := realCmds(t)
	if len(cmds) < 100 {
		t.Fatalf("only %d cheat-sheet commands loaded: is the curriculum broken?", len(cmds))
	}
	isWord := func(r rune) bool {
		return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
	}
	whole := func(text, tok string, fold, dashIsWord bool) bool {
		if fold {
			text, tok = strings.ToLower(text), strings.ToLower(tok)
		}
		for i := 0; ; {
			j := strings.Index(text[i:], tok)
			if j < 0 {
				return false
			}
			j += i
			before, after := ' ', ' '
			if j > 0 {
				before = rune(text[j-1])
			}
			if k := j + len(tok); k < len(text) {
				after = rune(text[k])
			}
			edge := func(r rune) bool { return !isWord(r) && !(dashIsWord && r == '-') }
			if edge(before) && edge(after) {
				return true
			}
			i = j + 1
		}
	}
	for _, c := range cmds {
		got := redact(c.Name, c.Desc)
		for _, f := range strings.FieldsFunc(c.Name, func(r rune) bool { return r == '/' || r == ' ' }) {
			f = strings.Trim(f, "()[]<>{},.:;'`\"|")
			if f == "" || redactStop[strings.ToLower(f)] {
				continue
			}
			if f[0] == '-' || f[0] == '+' {
				if whole(got, f, false, true) {
					t.Errorf("%q: flag %s readable in %q", c.Name, f, got)
				}
				if f = strings.TrimLeft(f, "-+"); len(f) < 3 {
					continue
				}
			}
			switch {
			case len(f) == 1:
				if strings.Contains(" "+got+" ", " "+f+" ") {
					t.Errorf("%q: %s readable in %q", c.Name, f, got)
				}
			case whole(got, f, true, false):
				t.Errorf("%q: %s readable in %q", c.Name, f, got)
			case len(f) >= 4 && strings.Contains(strings.ToLower(got), strings.ToLower(f)):
				t.Errorf("%q: %s readable inside a word in %q", c.Name, f, got)
			}
		}
	}
}

// Nothing is picked when a card appears, so enter alone (a held key) answers
// nothing: the card times out, which costs time but no points.
func TestBlitzEnterNeedsAPick(t *testing.T) {
	g := New("blitz", theme.Fallback, realCmds(t), 0, 3)
	d := startPlay(t, g)
	b := d.c.g.(*blitz)
	for range 10 {
		d.key("enter")
		d.key("space")
	}
	if b.reveal || b.sel != -1 {
		t.Fatalf("enter with nothing picked answered (sel %d, reveal %v)", b.sel, b.reveal)
	}
	if v := ansi.Strip(d.c.View(60, 18)); strings.Contains(v, "◂") {
		t.Fatalf("an option looks picked:\n%s", v)
	}
	d.key("down")
	if v := ansi.Strip(d.c.View(60, 18)); b.sel != 0 || !strings.Contains(v, b.q.opts[0].Name+"  ◂") {
		t.Fatalf("down picked %d:\n%s", b.sel, v)
	}
	d.key("enter")
	if !b.reveal || b.picked != 0 {
		t.Fatal("enter after a pick did not answer")
	}
	// held enter for a whole round: every card times out, the score stays 0
	g = New("blitz", theme.Fallback, realCmds(t), 0, 4)
	d = startPlay(t, g)
	for d.c.ph == phPlay {
		d.tick(1)
		d.key("enter")
	}
	if r := g.Result(); r.Score != 0 || g.(*core).g.(*blitz).right != 0 {
		t.Fatalf("held enter: %+v", r)
	}
}

// A wrong answer costs 150 points, 300 for a second in a row and so on (a
// right answer resets that); a timeout costs none. The flash shows exactly
// what was taken, and a blind guess loses on average.
func TestBlitzWrongCosts(t *testing.T) {
	g := New("blitz", theme.Fallback, realCmds(t), 0, 6)
	d := startPlay(t, g)
	b := d.c.g.(*blitz)
	next := func() {
		for b.reveal && d.c.ph == phPlay {
			d.tick(1)
		}
	}
	wrong := func(want int) {
		t.Helper()
		before := b.score
		d.key(itoa((b.q.ans+1)%4 + 1))
		if lost := before - b.score; lost != want || !strings.Contains(b.c.banner, fmt.Sprintf("-%d ", want)) {
			t.Fatalf("wrong answer took %d (want %d), flash %q", lost, want, b.c.banner)
		}
		next()
	}
	right := func() int {
		before := b.score
		d.key(itoa(b.q.ans + 1))
		next()
		return b.score - before
	}
	wrong(150)
	wrong(300)
	if b.score != -450 || !strings.Contains(ansi.Strip(d.c.View(80, 24)), "score -450") {
		t.Fatalf("score %d not shown as is", b.score)
	}
	gain := right()
	wrong(150)
	before := b.score
	d.tick(int(blitzQMax/fast) + 2) // time out
	if b.score != before || b.picked != -1 {
		t.Fatalf("a timeout cost %d points", before-b.score)
	}
	next()
	// an instant blind guess is right 1 in 4 for the fastest gain (no
	// combo), else costs at least blitzMiss: it must lose on average
	if gain != 200 || 0.25*float64(gain) >= 0.75*float64(blitzMiss) {
		t.Fatalf("a blind guess pays: %d for right, %d for wrong", gain, blitzMiss)
	}
	for d.c.ph == phPlay {
		d.tick(10)
	}
	if r := g.Result(); r.Score != 0 {
		t.Fatalf("negative round recorded as %d", r.Score)
	}
}

func TestBlitzPolish(t *testing.T) {
	g := New("blitz", theme.Fallback, fixtureCmds(), 0, 2)
	d := startPlay(t, g)
	b := d.c.g.(*blitz)
	// tab moves forward, shift+tab moves backward.
	d.key("tab")
	if b.sel != 0 {
		t.Fatalf("tab sel=%d, want 0", b.sel)
	}
	d.key("tab")
	if b.sel != 1 {
		t.Fatalf("second tab sel=%d, want 1", b.sel)
	}
	d.key("shift+tab")
	if b.sel != 0 {
		t.Fatalf("shift+tab sel=%d, want 0", b.sel)
	}
	d.key("shift+tab")
	if b.sel != 3 {
		t.Fatalf("shift+tab wrap sel=%d, want 3", b.sel)
	}

	// 3+ line wrapped description + long usage at 60x18 keeps banner visible & truncates usage with ….
	b.q.text = strings.Repeat("search through directory trees and print matching lines ", 3)
	b.q.cmd = &lesson.Cmd{
		Name:  b.q.opts[b.q.ans].Name,
		Usage: "find [-H] [-L] [-P] [-Olevel] [-D debugopts] [starting-point...] [expression]",
	}
	d.key(itoa(b.q.ans + 1))
	v := ansi.Strip(checkView(t, g, 60, 18, "blitz 60x18 3+ lines"))
	if !strings.Contains(v, "usage  ") || !strings.Contains(v, "…") {
		t.Fatalf("usage not truncated cleanly with …:\n%s", v)
	}
	if !strings.Contains(v, "+") {
		t.Fatalf("feedback banner clipped off at 60x18:\n%s", v)
	}
}
