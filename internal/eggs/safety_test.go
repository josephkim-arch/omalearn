package eggs

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// The UI calls Match on every practice-shell line before running it, so an
// egg must never stand between a learner and a command a lesson needs.

// cantRun are eggs allowed to replace a real command because that command
// cannot work in the practice shell anyway: there is no root (sudo) and no
// terminal for interactive editors.
var cantRun = map[string]bool{"sudo": true, "vim": true, "nano": true}

func loadLessons(t *testing.T) *lesson.Curriculum {
	t.Helper()
	cur, err := lesson.Load(os.DirFS("../.."), "lessons")
	if cur == nil {
		t.Fatalf("lessons: %v", err)
	}
	if err != nil { // lessons are edited concurrently; check what loads
		t.Logf("lesson load errors (those lessons are skipped): %v", err)
	}
	n := 0
	for _, tr := range cur.Tracks {
		n += len(tr.Lessons)
	}
	if n < 40 {
		t.Fatalf("only %d lessons loaded", n)
	}
	return cur
}

// candidates are the lines a learner would submit for an answer: the whole
// answer, each line of a multi-line one, and each line with a trailing
// comment removed.
func candidates(answer string) []string {
	out := []string{answer}
	for _, l := range strings.Split(answer, "\n") {
		if l = strings.TrimSpace(l); l != "" && l != answer {
			out = append(out, l)
		}
	}
	return out
}

func TestDoStepsNotShadowed(t *testing.T) {
	cur := loadLessons(t)
	p := theme.Fallback
	steps := 0
	for _, tr := range cur.Tracks {
		for _, l := range tr.Lessons {
			for i := range l.Steps {
				s := &l.Steps[i]
				if s.Kind != "do" {
					continue
				}
				steps++
				for _, line := range candidates(s.Answer) {
					for _, seed := range []int64{0, 1, 7} {
						e, ok := Match(line, p, seed)
						if !ok {
							continue
						}
						if !e.Run {
							t.Errorf("%s step %d: answer %q is swallowed by egg %q", l.ID, i+1, line, e.ID)
							continue
						}
						checkInvisible(t, l.ID, i, s, e)
					}
				}
				// any egg trigger a step would accept as correct
				for id, lines := range samples {
					for _, sl := range lines {
						if acceptsLine(s, sl) {
							if e, _ := Match(sl, p, 0); !e.Run {
								t.Errorf("%s step %d accepts %q, which egg %q swallows", l.ID, i+1, sl, id)
							}
						}
					}
				}
			}
		}
	}
	if steps < 100 {
		t.Errorf("only %d do steps checked", steps)
	}
	t.Logf("checked %d do steps", steps)
}

// acceptsLine reports whether a do step would count line as its answer:
// equal after whitespace normalisation, or matched by an accept pattern.
func acceptsLine(s *lesson.Step, line string) bool {
	if len(s.Accept) == 0 {
		return lesson.NormalizeCmd(line) == lesson.NormalizeCmd(s.Answer)
	}
	return s.Accepts(line)
}

// checkInvisible: a Run egg's note must not be able to change the step's
// verdict even if a host wrongly appended it to the command output.
func checkInvisible(t *testing.T, id string, i int, s *lesson.Step, e Egg) {
	t.Helper()
	for _, c := range s.Checks {
		hit := false
		switch c.Type {
		case "output_contains", "output_not_contains":
			hit = strings.Contains(e.Text, c.Text)
		case "output_regex", "output_not_regex":
			re, err := regexp.Compile(c.Pattern)
			hit = err == nil && re.MatchString(e.Text)
		}
		if hit {
			t.Errorf("%s step %d: egg %q's note would affect check %s %q%q", id, i+1, e.ID, c.Type, c.Text, c.Pattern)
		}
	}
}

// commonCommands must never be swallowed (they may only match Run eggs).
var commonCommands = []string{
	"ls", "ls -la", "ls -lh ~", "ll", "cd", "cd ..", "cd ~", "cd -", "pwd", "cat notes.txt", "less notes.txt",
	"head -n 5 log.txt", "tail -f log.txt", "grep -rn todo .", "find . -name '*.txt'", "echo hello",
	"echo hello world", "printf 'hi\\n'", "mkdir -p a/b", "touch x", "cp a b", "mv a b", "rm x", "rm -r dir",
	"rm -rf dir", "rm -rf ./build", "rm -rf ~/trash", "rm -rf *", "chmod +x run.sh", "./run.sh", "bash run.sh",
	"git status", "git log --oneline", "git add .", "git commit -m 'first'", "git diff", "git init",
	"git switch -c feature", "git push", "man ls", "man man", "help cd", "type ls", "which bash", "whoami",
	"id", "groups", "ps aux", "kill 1234", "jobs", "fg", "sleep 1", "history", "alias", "export X=1", "env",
	"date", "cal", "df -h", "du -sh *", "free -h", "uname -a", "hostname", "wc -l file", "sort -h",
	"uniq -c", "cut -d: -f1 /etc/passwd", "tr a-z A-Z", "sed -n 1p f", "awk '{print $1}' f", "xargs",
	"tee out.txt", "tar -czf a.tar.gz dir", "systemctl status", "journalctl -b", "pacman -Qi bash",
	"yay", "hyprctl clients", "omarchy", "clear", "exit", "true", "false", "test -f x", "source ~/.bashrc",
	"make", "make test", "fastfetch --help", "hello.sh", "./hello.sh", "python3 -c 'print(1)'",
	"echo sudo", "echo rm -rf /", "ls; whoami", "time ls", "seq 42", "echo 42", "cowsay.txt",
}

func TestCommonCommandsNotShadowed(t *testing.T) {
	cur := loadLessons(t)
	lines := append([]string(nil), commonCommands...)
	for _, tr := range cur.Tracks {
		for _, l := range tr.Lessons {
			for _, c := range l.Cmds {
				if c.Example != "" {
					lines = append(lines, c.Example)
				}
			}
			for _, s := range l.Steps {
				switch s.Kind {
				case "explore":
					lines = append(lines, s.Command)
				case "type":
					lines = append(lines, s.Answer)
				}
			}
		}
	}
	p := theme.Fallback
	for _, line := range lines {
		for _, c := range candidates(line) {
			if e, ok := Match(c, p, 3); ok && !e.Run && !cantRun[e.ID] {
				t.Errorf("%q is swallowed by egg %q", c, e.ID)
			}
		}
	}
	t.Logf("checked %d commands", len(lines))
}
