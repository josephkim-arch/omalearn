package eggs

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// samples has at least one triggering line per egg ID.
var samples = map[string][]string{
	"fork-bomb":     {":(){ :|:& };:", ":(){:|:&};:"},
	"rm-rf":         {"rm -rf /", "rm -rf ~", "RM -RF /", "rm -fr /*", "rm -r -f ~/", "sudo rm -rf /", "rm -rf --no-preserve-root /", "rm -rf $HOME", "rm -R ~/*"},
	"sudo-sandwich": {"sudo make me a sandwich", "Sudo make me a sandwich!"},
	"sandwich":      {"make me a sandwich", "make me a sandwich."},
	"sudo":          {"sudo ls", "sudo !!", "sudo", "sudo pacman -Syu"},
	"vim":           {"vim", "vim notes.txt", "nvim", "vi x"},
	"nano":          {"nano", "nano todo.txt"},
	"emacs":         {"emacs", "emacs -nw"},
	"vim-quit":      {":q", ":wq", ":q!", "ZZ"},
	"sl":            {"sl", "sl -a"},
	"matrix":        {"cmatrix", "matrix"},
	"party":         {"party", "confetti", "PARTY!", "celebrate"},
	"fireworks":     {"fireworks"},
	"hack":          {"hack", "hackertyper", "hack the planet"},
	"aquarium":      {"aquarium", "fishtank", "asciiquarium"},
	"xyzzy":         {"xyzzy"},
	"42":            {"42"},
	"hello":         {"hello", "  hi  ", "Hello!", "hey oma", "hey dhh", "hello world"},
	"whoami":        {"whoami", "  whoami "},
	"fetch":         {"fastfetch", "neofetch"},
	"rainbow":       {"rainbow hello there", "lolcat", "rainbow"},
	"man-woman":     {"man woman"},
	"dhh":           {"dhh", "who is dhh", "oma", "omalearn", "oma?", "omakase"},
	"teapot":        {"coffee", "make coffee", "brew coffee"},
	"git-gud":       {"git gud"},
	"thanks":        {"thanks", "thank you!", "<3", "ty", "thanks dhh"},
	"dance":         {"dance", "oma dance", "dhh dance"},
	"zzz":           {"zzz", "nap"},
	"fortune":       {"fortune", "fortune -s"},
	"cowsay":        {"cowsay hello", "cowsay", "COWSAY Moo", "cowthink hmm", "dhhsay sharp knives"},
}

var negatives = []string{
	"", "   ", "ls", "ls -la", "rm -rf ~/trash", "rm -rf /tmp/x", "rm -rf work-backup", "rm -r work-backup",
	"rm -rf *", "rm -f /", "rm ~", "whoami | cat", "whoami && ls", "echo hello", "echo sudo", "sleep 1",
	"man 5 passwd", "ls --help", "yay", "fish", "help", "help cd", "exit", "clear", "cat 42", "hi there friend",
	"hello.sh", "./hello.sh", "git status", "fastfetch --help", "slack", "sleep", "make", "make test", "hacker",
	"cd ~", "dance.sh", "top -b -n 1", "type cd; help cd", "fortune.txt",
	// Run eggs match only the exact command the sandbox will run
	"WhoAmI", "whoami!", "whoami.", "WHOAMI", "MAN WOMAN", "Man woman", "man woman?",
}

func TestMatchTable(t *testing.T) {
	p := theme.Fallback
	for id, lines := range samples {
		for _, l := range lines {
			e, ok := Match(l, p, 7)
			if !ok || e.ID != id {
				t.Errorf("Match(%q) = %q,%v; want %q", l, e.ID, ok, id)
			}
		}
	}
	for _, l := range negatives {
		if e, ok := Match(l, p, 7); ok {
			t.Errorf("Match(%q) unexpectedly matched %q", l, e.ID)
		}
	}
}

func TestAllConsistent(t *testing.T) {
	ids := All()
	if len(ids) < 15 {
		t.Fatalf("only %d eggs", len(ids))
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Errorf("duplicate id %q", id)
		}
		seen[id] = true
		if len(samples[id]) == 0 {
			t.Errorf("egg %q has no sample line", id)
		}
	}
	for id := range samples {
		if !seen[id] {
			t.Errorf("sample id %q not in All()", id)
		}
	}
}

func TestEggContent(t *testing.T) {
	p := theme.Fallback
	for _, id := range All() {
		for _, seed := range []int64{-5, 0, 1, 2, 3, 1 << 50} {
			e, _ := Match(samples[id][0], p, seed)
			if e.Text == "" {
				t.Errorf("%s: empty Text", id)
			}
			checkRunes(t, id+" text", e.Text)
			if e.Styled != nil {
				for _, w := range []int{1, 20, 40, 56, 100} {
					out := e.Styled(w)
					for i, l := range strings.Split(out, "\n") {
						if lw := ansi.StringWidth(l); lw > max(w, 20) && w >= 20 {
							t.Errorf("%s Styled(%d) line %d width %d", id, w, i, lw)
						}
					}
					checkRunes(t, id+" styled", out)
				}
			}
		}
	}
	runs := map[string]bool{}
	for _, id := range All() {
		e, _ := Match(samples[id][0], p, 0)
		if e.Run {
			runs[id] = true
			if e.Anim != nil {
				t.Errorf("%s: Run eggs must not have an Anim", id)
			}
		}
	}
	for _, id := range []string{"whoami", "man-woman"} {
		if !runs[id] {
			t.Errorf("%s must set Run", id)
		}
	}
	for _, id := range []string{"rm-rf", "fork-bomb", "sudo", "sl"} {
		if runs[id] {
			t.Errorf("%s must not set Run", id)
		}
	}
}

type clocked interface{ clockID() uint64 }

var sizes = [][2]int{{20, 6}, {30, 8}, {60, 14}, {120, 40}, {56, 3}, {56, 5}, {46, 8}, {5, 2}, {1, 1}}

func TestAnims(t *testing.T) {
	p := theme.Fallback
	for _, id := range All() {
		e, _ := Match(samples[id][0], p, 42)
		if e.Anim == nil {
			continue
		}
		a := e.Anim
		if a.Init() == nil {
			t.Fatalf("%s: Init returned nil", id)
		}
		c, ok := a.(clocked)
		if !ok {
			t.Fatalf("%s: anim has no clock", id)
		}
		// a stale tick from another animation must be ignored
		if a.Update(tickMsg{id: c.clockID() + 1000}) != nil {
			t.Errorf("%s: reacted to a foreign tick", id)
		}
		ticks := 0
		for !a.Done() {
			for _, sz := range sizes {
				checkView(t, id, ticks, a.View(sz[0], sz[1]), sz[0], sz[1])
			}
			cmd := a.Update(tickMsg{id: c.clockID()})
			ticks++
			if !a.Done() && cmd == nil {
				t.Fatalf("%s: no next tick while running", id)
			}
			if ticks > 200 {
				t.Fatalf("%s: never finished", id)
			}
		}
		if ticks < 55 || ticks > 155 {
			t.Errorf("%s: ran %d ticks (%.1fs), want 2-5s", id, ticks, float64(ticks)*frameDur.Seconds())
		}
		if a.Update(tickMsg{id: c.clockID()}) != nil {
			t.Errorf("%s: ticks after done", id)
		}
		for _, sz := range sizes {
			checkView(t, id, -1, a.View(sz[0], sz[1]), sz[0], sz[1])
		}
		// any key ends a fresh one
		e2, _ := Match(samples[id][0], p, 43)
		e2.Anim.Init()
		e2.Anim.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		if !e2.Anim.Done() {
			t.Errorf("%s: key press didn't end it", id)
		}
	}
}

func checkView(t *testing.T, id string, tick int, v string, w, h int) {
	t.Helper()
	ls := strings.Split(v, "\n")
	if len(ls) != h {
		t.Fatalf("%s tick %d @%dx%d: %d lines", id, tick, w, h, len(ls))
	}
	for i, l := range ls {
		if lw := ansi.StringWidth(l); lw != w {
			t.Fatalf("%s tick %d @%dx%d: line %d width %d: %q", id, tick, w, h, i, lw, ansi.Strip(l))
		}
	}
	checkRunes(t, id, v)
}

func emojiProne(r rune) bool {
	switch r {
	case 0x266A, 0x266B: // music notes: not Emoji=Yes
		return false
	case 0x25AA, 0x25AB, 0x25B6, 0x25C0, 0x2B05, 0x2B06, 0x2B07, 0x2B1B, 0x2B1C, 0x2B50, 0x2B55,
		0x2665, 0x2666, 0x2660, 0x2663, 0x2728, 0x2733, 0x2734, 0x2744, 0x2747, 0x2764, 0x203C, 0x2049:
		return true
	}
	return (r >= 0x25FB && r <= 0x25FE) || (r >= 0x2600 && r <= 0x26FF) || r >= 0x1F000
}

func checkRunes(t *testing.T, where, s string) {
	t.Helper()
	for _, r := range ansi.Strip(s) {
		if r == '\n' {
			continue
		}
		if emojiProne(r) || ansi.StringWidth(string(r)) != 1 {
			t.Errorf("%s: unsafe rune %q U+%04X", where, r, r)
			return
		}
	}
}

func TestUserTextSanitised(t *testing.T) {
	p := theme.Fallback
	for _, l := range []string{"cowsay \x1b[31mred\x07", "rainbow 日本\ttab", "cowsay " + strings.Repeat("x", 500)} {
		e, ok := Match(l, p, 1)
		if !ok {
			t.Fatalf("no match for %q", l)
		}
		if strings.ContainsAny(e.Text, "\x1b\x07\t") {
			t.Errorf("control chars in Text: %q", e.Text)
		}
		if e.Anim != nil {
			e.Anim.Init()
			c := e.Anim.(clocked)
			for i := 0; i < 40; i++ {
				e.Anim.Update(tickMsg{id: c.clockID()})
			}
			checkView(t, "user text", 40, e.Anim.View(30, 8), 30, 8)
		}
		if e.Styled != nil {
			for _, ln := range strings.Split(e.Styled(40), "\n") {
				if ansi.StringWidth(ln) > 40 {
					t.Errorf("styled too wide: %q", ansi.Strip(ln))
				}
			}
		}
	}
}

// EGGFRAMES=<line> go test -run Frames -v ./internal/eggs  dumps plain frames.
func TestFrames(t *testing.T) {
	line := os.Getenv("EGGFRAMES")
	if line == "" {
		t.Skip("set EGGFRAMES=<line>")
	}
	w, h := 60, 12
	fmt.Sscanf(os.Getenv("EGGSIZE"), "%dx%d", &w, &h)
	p := theme.Load()
	e, ok := Match(line, p, 3)
	if !ok {
		t.Fatalf("no egg for %q", line)
	}
	if e.Anim != nil {
		c := e.Anim.(clocked)
		for i := 0; !e.Anim.Done(); i++ {
			if i%15 == 0 {
				fmt.Printf("---- t=%.2fs\n%s\n", float64(i)*frameDur.Seconds(), ansi.Strip(e.Anim.View(w, h)))
			}
			e.Anim.Update(tickMsg{id: c.clockID()})
		}
	}
	fmt.Println("---- text\n" + e.Text)
	if e.Styled != nil {
		fmt.Println("---- styled\n" + e.Styled(w))
	}
}
