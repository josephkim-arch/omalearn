package arcade

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func joinOrder(p puzzle, order []int) string {
	parts := make([]string, len(order))
	for i, o := range order {
		parts[i] = p.stages[o].cmd
	}
	return strings.Join(parts, " | ")
}

// runAll runs every order in one clean bash (no profile, minimal env) and
// returns each pipeline's stdout.
func runAll(t *testing.T, dir, locale string, p puzzle, orders [][]int) []string {
	t.Helper()
	var sc strings.Builder
	for i, o := range orders {
		fmt.Fprintf(&sc, "printf '\\036%d\\n'\n( %s ) </dev/null 2>/dev/null\n", i, joinOrder(p, o))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "--noprofile", "--norc", "-c", sc.String())
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "LC_ALL=" + locale}
	b, err := cmd.Output()
	if err != nil && ctx.Err() != nil {
		t.Fatal(err)
	}
	out := make([]string, len(orders))
	for _, chunk := range strings.Split(string(b), "\x1e")[1:] {
		num, rest, _ := strings.Cut(chunk, "\n")
		i, err := strconv.Atoi(num)
		if err != nil {
			t.Fatalf("bad marker %q", num)
		}
		out[i] = rest
	}
	return out
}

// TestPuzzlesRun proves every puzzle: the listed order prints out, and among
// all orderings of its tiles exactly the listed ones (answer + alts) do.
func TestPuzzlesRun(t *testing.T) {
	if len(puzzles) < 20 {
		t.Fatalf("only %d puzzles", len(puzzles))
	}
	dir := t.TempDir()
	for name, body := range fixtures {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for pi, p := range puzzles {
		t.Run(strconv.Itoa(pi), func(t *testing.T) {
			if _, ok := fixtures[p.file]; !ok {
				t.Fatalf("no fixture %s", p.file)
			}
			if len(p.stages) < 2 || len(p.stages) > 9 {
				t.Fatalf("%d stages", len(p.stages))
			}
			want := [][]int{identity(len(p.stages))}
			want = append(want, p.alts...)
			// The stage that names the input file must come first: anything
			// before it would read nothing. Among those orders, the listed
			// answer and every alt must work in every locale, and nothing
			// else anywhere: players' terminals sort differently.
			var all [][]int
			for _, o := range perms(len(p.stages)) {
				if o[0] == 0 {
					all = append(all, o)
				}
			}
			for _, loc := range []string{"C", "C.UTF-8", "en_US.utf8"} {
				outs := runAll(t, dir, loc, p, all)
				var got [][]int
				for i, o := range all {
					if outs[i] == p.out {
						got = append(got, o)
					}
				}
				for _, w := range want {
					if !slices.ContainsFunc(got, func(g []int) bool { return slices.Equal(g, w) }) {
						i := slices.IndexFunc(all, func(g []int) bool { return slices.Equal(g, w) })
						t.Errorf("[%s] %s\n  printed %q\n  want    %q", loc, joinOrder(p, w), outs[i], p.out)
					}
				}
				for _, g := range got {
					if !slices.ContainsFunc(want, func(w []int) bool { return slices.Equal(g, w) }) {
						t.Errorf("[%s] unlisted order also prints the answer: %s  (alt %v)", loc, joinOrder(p, g), g)
					}
				}
			}
		})
	}
}

func TestPuzzleTable(t *testing.T) {
	for i, p := range puzzles {
		if p.goal == "" || p.out == "" {
			t.Errorf("puzzle %d incomplete", i)
		}
		seen := map[string]bool{}
		for _, s := range p.stages {
			if s.does == "" || seen[s.cmd] {
				t.Errorf("puzzle %d: stage %q missing note or duplicated", i, s.cmd)
			}
			seen[s.cmd] = true
			if strings.ContainsAny(s.cmd, ">") && !strings.Contains(s.cmd, "'") {
				t.Errorf("puzzle %d: stage %q writes a file", i, s.cmd)
			}
		}
		for _, a := range p.alts {
			if len(a) != len(p.stages) {
				t.Errorf("puzzle %d: bad alt %v", i, a)
			}
		}
	}
}
