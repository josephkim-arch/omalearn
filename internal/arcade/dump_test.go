package arcade

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// TestDump writes plain-text frames of every game at key moments, for
// eyeballing layouts without a terminal: ARCADEDUMP=<dir>.
func TestDump(t *testing.T) {
	dir := os.Getenv("ARCADEDUMP")
	if dir == "" {
		t.Skip("set ARCADEDUMP=<dir>")
	}
	sizes := [][2]int{{60, 18}, {80, 24}, {120, 40}}
	for _, info := range Games() {
		for _, sz := range sizes {
			w, h := sz[0], sz[1]
			g := New(info.ID, theme.Fallback, realCmds(t), 120, 4)
			d := newDriver(g)
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%dx%d.txt", info.ID, w, h)))
			if err != nil {
				t.Fatal(err)
			}
			shot := func(label string) {
				fmt.Fprintf(f, "==== %s\n%s\n", label, ansi.Strip(g.View(w, h)))
			}
			shot("ready")
			d.key("enter")
			d.tick(10)
			shot("countdown")
			for d.c.ph == phCount {
				d.tick(1)
			}
			d.tick(30)
			shot("play start")
			script(d, info.ID, shot)
			for d.c.ph == phPlay {
				d.tick(30)
			}
			d.tick(20)
			shot("results")
			d.tick(int(celebrate / fast))
			shot("results settled")
			f.Close()
		}
	}
}

// script plays a little of each game and takes snapshots on the way.
func script(d *clockDriver, id string, shot func(string)) {
	switch g := d.c.g.(type) {
	case *sprint:
		for i := 0; i < 3; i++ {
			for _, r := range g.cur.text {
				d.key(keyName(r))
				d.tick(5)
			}
		}
		for _, r := range g.cur.text[:3] {
			d.key(keyName(r))
		}
		d.key("x")
		shot("play typing with error")
	case *blitz:
		d.tick(40)
		shot("question")
		d.key(itoa(g.q.ans + 1))
		d.tick(5)
		shot("right")
		d.tick(30)
		d.key(itoa((g.q.ans+1)%4 + 1))
		d.tick(5)
		shot("wrong")
	case *pipeline:
		d.key("down")
		d.key("space")
		shot("lifted")
		d.key("space")
		d.key("enter")
		d.tick(3)
		shot("wrong submit")
		d.tick(60)
		d.key("h")
		d.tick(3)
		shot("hint")
		for !g.accepted(g.tiles) {
			d.key("h")
		}
		d.key("enter")
		d.tick(5)
		shot("solved")
		d.key("enter")
		for d.c.ph == phPlay {
			for !g.accepted(g.tiles) {
				d.key("h")
			}
			d.key("enter")
			d.tick(5)
			d.key("enter")
		}
	case *rogue:
		d.tick(int(8 * time.Second / fast))
		shot("8s")
		d.key("t")
		d.tick(3)
		shot("term")
		d.tick(int(20 * time.Second / fast))
		d.key("P")
		shot("28s sorted by cpu")
		d.tick(int(10 * time.Second / fast))
		shot("38s")
	}
}

func keyName(r rune) string {
	if r == ' ' {
		return "space"
	}
	return string(r)
}
