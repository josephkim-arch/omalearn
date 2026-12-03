package arcade

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"omalearn/internal/lesson"
	"omalearn/internal/theme"
)

var sizes = [][2]int{{20, 6}, {60, 18}, {100, 30}, {200, 60}}

func fixtureCmds() []*lesson.Cmd {
	ta := &lesson.Track{ID: "text", Title: "Text"}
	tb := &lesson.Track{ID: "procs", Title: "Processes"}
	la := &lesson.Lesson{ID: "text-1", Track: ta}
	lb := &lesson.Lesson{ID: "procs-1", Track: tb}
	mk := func(l *lesson.Lesson, name, usage, desc, ex string) *lesson.Cmd {
		return &lesson.Cmd{Name: name, Usage: usage, Desc: desc, Example: ex, Lesson: l}
	}
	return []*lesson.Cmd{
		mk(la, "sort", "sort [-n] [-r] FILE", "Sort lines; -n numerically, -r reverse.", "sort -t, -k2 visits.csv"),
		mk(la, "uniq", "uniq [-c] FILE", "Collapse adjacent duplicate lines (sort first); uniq -c counts.", "sort names.txt | uniq -c"),
		mk(la, "cut", "cut -d SEP -f LIST FILE", "Print selected fields of each line.", "cut -d: -f1 /etc/passwd"),
		mk(la, "tr", "tr SET1 SET2", "Translate or delete characters from stdin.", "tr a-z A-Z < notes.txt"),
		mk(la, "wc", "wc -l", "Count lines, words and bytes.", "wc -l notes.txt"),
		mk(lb, "kill", "kill [-SIGNAL] PID...", "Send a signal (default TERM) to processes by PID.", "kill -9 4321"),
		mk(lb, "pkill", "pkill [-SIGNAL] PATTERN", "Signal processes by name.", "pkill -e chromium"),
		mk(lb, "whoami / id / groups", "whoami", "Print who you are; id shows uid and groups.", "id"),
		mk(nil, "systemctl start/stop/restart", "", "Control a unit right now.", "systemctl --user restart mako"),
		{Name: "weird", Desc: "", Example: "naïve ünïcode"},
		nil,
	}
}

var (
	realOnce sync.Once
	realList []*lesson.Cmd
	realErr  error
)

// realCmds is the curriculum's cheat sheet, loaded once per test binary.
func realCmds(t *testing.T) []*lesson.Cmd {
	realOnce.Do(func() {
		cur, err := lesson.Load(os.DirFS("../.."), "lessons")
		if cur != nil {
			realList = cur.AllCmds()
		}
		realErr = err
	})
	if realList == nil {
		t.Logf("curriculum not loadable: %v", realErr)
	}
	return realList
}

func checkView(t *testing.T, g Game, w, h int, where string) string {
	t.Helper()
	v := g.View(w, h)
	lines := strings.Split(v, "\n")
	if len(lines) != h {
		t.Fatalf("%s %dx%d: %d lines, want %d", where, w, h, len(lines), h)
	}
	for i, l := range lines {
		if lw := ansi.StringWidth(l); lw != w {
			t.Fatalf("%s %dx%d: line %d is %d wide: %q", where, w, h, i, lw, ansi.Strip(l))
		}
	}
	return v
}

func checkAll(t *testing.T, g Game, where string) {
	t.Helper()
	for _, sz := range sizes {
		checkView(t, g, sz[0], sz[1], where)
	}
}

// clockDriver feeds a game fake ticks 33ms apart.
type clockDriver struct {
	c      *core
	now    time.Time
	until  time.Duration // simulated player's own clock (sim_test.go)
	onTick func()
}

func newDriver(g Game) *clockDriver {
	return &clockDriver{c: g.(*core), now: time.Unix(1_700_000_000, 0)}
}

func (d *clockDriver) tick(n int) {
	for i := 0; i < n; i++ {
		d.now = d.now.Add(fast)
		d.c.Update(d.c.g.newTick(d.c.tok, d.now))
		d.noteFlash()
		if d.onTick != nil {
			d.onTick()
		}
	}
}

func (d *clockDriver) key(s string) tea.Cmd {
	cmd := d.c.Update(keyMsg(s))
	d.noteFlash()
	return cmd
}

// flashLog, while set, collects every flash a driven game shows (text ->
// game id), for TestFlashFits.
var flashLog map[string]string

func (d *clockDriver) noteFlash() {
	if flashLog != nil && d.c.bannerOn() {
		flashLog[d.c.banner] = d.c.info.ID
	}
}

func keyMsg(s string) tea.KeyPressMsg {
	switch s {
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "ctrl+w":
		return tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl}
	case "ctrl+u":
		return tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

// startPlay walks ready -> countdown -> play, checking frames on the way.
func startPlay(t *testing.T, g Game) *clockDriver {
	t.Helper()
	d := newDriver(g)
	if g.Init() != nil {
		t.Fatal("Init should be idle on the ready screen")
	}
	checkAll(t, g, "ready")
	if cmd := d.key("enter"); cmd == nil {
		t.Fatal("enter on ready should start ticking")
	}
	if cmd := d.key("x"); cmd != nil {
		t.Fatal("second tick chain started")
	}
	for d.c.ph == phCount {
		d.tick(1)
		if d.c.since()%(300*time.Millisecond) < fast {
			checkAll(t, g, "countdown")
		}
	}
	if d.c.ph != phPlay {
		t.Fatalf("phase %d after countdown", d.c.ph)
	}
	return d
}

// finishResults checks the results screen and leaves it.
func finishResults(t *testing.T, g Game, d *clockDriver, id string) Result {
	t.Helper()
	if d.c.ph != phResults {
		t.Fatalf("not on results: phase %d", d.c.ph)
	}
	checkAll(t, g, "results")
	d.key("enter") // locked for a moment
	if g.Done() {
		t.Fatal("enter right away should not leave results")
	}
	d.tick(int(celebrate/fast) + 5)
	checkAll(t, g, "results-settled")
	if d.c.next() != nil {
		t.Fatal("still ticking after celebration")
	}
	d.key("enter")
	if !g.Done() {
		t.Fatal("enter should finish")
	}
	r := g.Result()
	if r.Game != id || r.Quit {
		t.Fatalf("result %+v", r)
	}
	return r
}

func TestGamesAndNew(t *testing.T) {
	if len(Games()) != 4 {
		t.Fatal(Games())
	}
	if New("nope", theme.Fallback, nil, 0, 1) != nil {
		t.Fatal("unknown id should be nil")
	}
	for _, info := range Games() {
		for _, cmds := range [][]*lesson.Cmd{nil, fixtureCmds(), realCmds(t)} {
			g := New(info.ID, theme.Fallback, cmds, 0, 7)
			if g == nil {
				t.Fatal(info.ID)
			}
			checkAll(t, g, info.ID+" ready")
		}
	}
}

func TestEscQuitsEarly(t *testing.T) {
	for _, info := range Games() {
		g := New(info.ID, theme.Fallback, fixtureCmds(), 50, 3)
		d := startPlay(t, g)
		d.tick(60)
		checkAll(t, g, info.ID+" play")
		d.key("esc")
		if !g.Done() {
			t.Fatal(info.ID, "esc did not quit")
		}
		r := g.Result()
		if r.Game != info.ID || !r.Quit || r.Summary == "" {
			t.Fatalf("%s: %+v", info.ID, r)
		}
		// stale ticks after quitting are ignored
		if cmd := d.c.Update(d.c.g.newTick(d.c.tok, d.now.Add(time.Second))); cmd != nil {
			t.Fatal("ticking after done")
		}
	}
}

func TestForeignTicksIgnored(t *testing.T) {
	a := New("sprint", theme.Fallback, nil, 0, 1).(*core)
	b := New("sprint", theme.Fallback, nil, 0, 1).(*core)
	b.Update(keyMsg("enter"))
	if cmd := b.Update(a.g.newTick(a.tok, time.Now())); cmd != nil || b.clock != 0 {
		t.Fatal("tick from another instance was used")
	}
	if cmd := b.Update(blitzTick{b.tok, time.Now()}); cmd != nil {
		t.Fatal("other game's tick type was used")
	}
}

func TestLightPalette(t *testing.T) {
	p := theme.Fallback
	p.Dark = false
	p.Background, p.Foreground, p.LightBg, p.Selection = "#f5f5f5", "#202020", "#e5e5e5", "#c8d0e0"
	for _, info := range Games() {
		g := New(info.ID, theme.Fallback, fixtureCmds(), 10, 9)
		g.SetPalette(p)
		d := startPlay(t, g)
		d.tick(40)
		checkAll(t, g, info.ID+" light")
	}
}
