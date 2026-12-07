package arcade

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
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
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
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
	d.key("right") // select Back to arcade
	d.key("enter")
	if !g.Done() {
		t.Fatal("enter on Back to arcade should finish")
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
		// esc during play opens the pause overlay and freezes ticks
		clkBefore := d.c.clock
		if cmd := d.key("esc"); cmd != nil {
			t.Fatal(info.ID, "pause started a tick")
		}
		if g.Done() || !d.c.paused {
			t.Fatalf("%s: esc did not pause (done=%v paused=%v)", info.ID, g.Done(), d.c.paused)
		}
		checkAll(t, g, info.ID+" paused")
		if cmd := d.c.Update(d.c.g.newTick(d.c.tok, d.now.Add(time.Second))); cmd != nil || d.c.clock != clkBefore {
			t.Fatalf("%s: clock advanced while paused (%v -> %v)", info.ID, clkBefore, d.c.clock)
		}
		// esc again resumes play cleanly
		d.key("esc")
		if d.c.paused || g.Done() {
			t.Fatalf("%s: second esc did not resume", info.ID)
		}
		// esc -> Quit ends the round with Quit=true
		d.key("esc")
		d.key("left") // wrap 0 (Resume) -> 2 (Quit)
		d.key("enter")
		if !g.Done() {
			t.Fatal(info.ID, "Quit in pause menu did not quit")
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

func TestReadyAndPauseAndReplay(t *testing.T) {
	// Ready screen: Back button quits with Quit=true and emits tick/back cues.
	g := New("sprint", theme.Fallback, fixtureCmds(), 50, 1)
	var cues []string
	SetSound(g, func(c string) { cues = append(cues, c) })
	d := newDriver(g)
	d.key("right") // Start -> Back
	d.key("enter")
	if !g.Done() || !g.Result().Quit {
		t.Fatalf("Back button on ready did not quit: done=%v res=%+v", g.Done(), g.Result())
	}
	if !strings.Contains(strings.Join(cues, ","), "tick,back") {
		t.Fatalf("ready cues = %v, want tick,back", cues)
	}

	// Pause -> Restart resets the game into a fresh countdown.
	g = New("sprint", theme.Fallback, fixtureCmds(), 50, 2)
	d = startPlay(t, g)
	oldTok := d.c.tok
	d.tick(30)
	d.key("esc")   // pause
	d.key("right") // Resume -> Restart
	cmd := d.key("enter")
	if cmd == nil || d.c.ph != phCount || d.c.paused || d.c.tok == oldTok || g.Done() {
		t.Fatalf("pause restart failed: ph=%d paused=%v sameTok=%v done=%v", d.c.ph, d.c.paused, d.c.tok == oldTok, g.Done())
	}

	// Results -> Play again invokes OnFinish, updates best, and restarts cleanly.
	g = New("sprint", theme.Fallback, fixtureCmds(), 10, 3)
	var finished []Result
	SetOnFinish(g, func(r Result) { finished = append(finished, r) })
	d = startPlay(t, g)
	sp := d.c.g.(*sprint)
	for _, r := range sp.cur.text {
		d.key(keyName(r))
	}
	d.c.end()
	d.tick(int(enterLock/fast) + 2)
	score1 := d.c.res.Score
	if score1 <= 0 {
		t.Fatalf("expected positive score, got %d", score1)
	}
	cmd = d.key("enter") // default button 0: Play again
	if cmd == nil || d.c.ph != phCount || g.Done() {
		t.Fatalf("Play again did not restart: ph=%d done=%v", d.c.ph, g.Done())
	}
	if len(finished) != 1 || finished[0].Score != score1 || finished[0].Quit {
		t.Fatalf("OnFinish got %+v, want score %d", finished, score1)
	}
	if d.c.best != max(10, score1) {
		t.Fatalf("best not updated on replay: got %d, want %d", d.c.best, max(10, score1))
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

func TestResultsIgnoreTrailingTyping(t *testing.T) {
	// Natural Sprint timeout into phResults with active enterLock.
	g := New("sprint", theme.Fallback, fixtureCmds(), 0, 7)
	var cues []string
	SetSound(g, func(c string) { cues = append(cues, c) })
	d := startPlay(t, g)
	for d.c.ph == phPlay {
		d.tick(1)
	}
	if d.c.ph != phResults {
		t.Fatalf("expected phResults after sprint timeout, got %d", d.c.ph)
	}
	if d.c.since() >= enterLock {
		t.Fatalf("expected active enterLock on entry, since=%v", d.c.since())
	}
	cues = nil

	// During enterLock: EVERY key is ignored (no exit, no selection flip, no cue).
	lockedKeys := []string{
		"q", "esc", "h", "j", "k", "l", "r",
		"enter", "space", "right", "left", "up", "down", "tab", "shift+tab",
	}
	for _, k := range lockedKeys {
		d.key(k)
		if d.c.ph != phResults || g.Done() || d.c.resultsSel != 0 || len(cues) != 0 {
			t.Fatalf("during enterLock key %q had effect: ph=%d done=%v sel=%d cues=%v",
				k, d.c.ph, g.Done(), d.c.resultsSel, cues)
		}
	}
	// Still locked partway through enterLock.
	d.tick(int(enterLock/fast) / 2)
	if d.c.since() >= enterLock {
		t.Fatalf("half-lock check overshot enterLock: since=%v", d.c.since())
	}
	for _, k := range []string{"q", "esc", "h", "l", "enter", "space", "right"} {
		d.key(k)
		if d.c.ph != phResults || g.Done() || d.c.resultsSel != 0 || len(cues) != 0 {
			t.Fatalf("mid-lock key %q had effect: ph=%d done=%v sel=%d cues=%v",
				k, d.c.ph, g.Done(), d.c.resultsSel, cues)
		}
	}

	// Advance past enterLock.
	d.tick(int(enterLock/fast) + 2)
	if d.c.since() < enterLock {
		t.Fatalf("expected past enterLock, since=%v", d.c.since())
	}

	// Results footer matches working keys (esc arcade, no bare letter shortcuts).
	plain := ansi.Strip(checkView(t, g, 80, 24, "results footer"))
	if !strings.Contains(plain, "esc arcade") {
		t.Fatalf("results footer missing 'esc arcade':\n%s", plain)
	}

	// After enterLock: bare letter aliases STILL do nothing.
	for _, k := range []string{"q", "h", "j", "k", "l", "r"} {
		d.key(k)
		if d.c.ph != phResults || g.Done() || d.c.resultsSel != 0 || len(cues) != 0 {
			t.Fatalf("post-lock letter %q had effect: ph=%d done=%v sel=%d cues=%v",
				k, d.c.ph, g.Done(), d.c.resultsSel, cues)
		}
	}

	// Navigation keys toggle selection cleanly after enterLock.
	for _, k := range []string{"right", "left", "down", "up", "tab", "shift+tab"} {
		before := d.c.resultsSel
		d.key(k)
		if d.c.resultsSel == before || d.c.ph != phResults || g.Done() {
			t.Fatalf("post-lock nav key %q failed: before=%d after=%d ph=%d done=%v",
				k, before, d.c.resultsSel, d.c.ph, g.Done())
		}
	}

	// Select Back to arcade and confirm with enter -> exits cleanly.
	d.key("right")
	if d.c.resultsSel != 1 {
		t.Fatalf("right did not select Back to arcade: sel=%d", d.c.resultsSel)
	}
	d.key("enter")
	if !g.Done() || d.c.ph != phDone || g.Result().Quit {
		t.Fatalf("enter on Back to arcade failed: done=%v ph=%d res=%+v", g.Done(), d.c.ph, g.Result())
	}

	// After enterLock, space activates Play again (sel==0) and esc exits cleanly.
	g2 := New("blitz", theme.Fallback, fixtureCmds(), 0, 11)
	d2 := startPlay(t, g2)
	d2.c.end()
	d2.key("esc") // locked
	if g2.Done() || d2.c.ph != phResults {
		t.Fatalf("esc during enterLock exited early: done=%v ph=%d", g2.Done(), d2.c.ph)
	}
	d2.tick(int(enterLock/fast) + 2)
	if cmd := d2.key("space"); cmd == nil || d2.c.ph != phCount || g2.Done() {
		t.Fatalf("space on Play again did not restart: cmd=%v ph=%d done=%v", cmd != nil, d2.c.ph, g2.Done())
	}
	for d2.c.ph == phCount {
		d2.tick(1)
	}
	d2.c.end()
	d2.tick(int(enterLock/fast) + 2)
	d2.key("esc")
	if !g2.Done() || d2.c.ph != phDone || g2.Result().Quit {
		t.Fatalf("esc after enterLock did not exit cleanly: done=%v ph=%d res=%+v", g2.Done(), d2.c.ph, g2.Result())
	}

	// Countdown bar reads cleanly without color ("━" filled vs "─" remainder).
	s := newSty(theme.Fallback)
	if got := ansi.Strip(s.bar(10, 0.4, s.accent)); got != "━━━━──────" {
		t.Fatalf("bar(10, 0.4) plain = %q, want %q", got, "━━━━──────")
	}
}

func TestChromeConsistency(t *testing.T) {
	checkSizes := [][2]int{{60, 18}, {100, 30}, {140, 40}}
	for _, info := range Games() {
		wantHead := "  " + info.Icon + " " + info.Title
		g := New(info.ID, theme.Fallback, fixtureCmds(), 50, 7)
		d := newDriver(g)

		// Ready: row 0 header (2-col indent), • rule bullets, ▸ only for selection, row h-1 footer (no floating keys).
		for _, sz := range checkSizes {
			w, h := sz[0], sz[1]
			plain := ansi.Strip(checkView(t, g, w, h, info.ID+" ready chrome"))
			lines := strings.Split(plain, "\n")
			if !strings.HasPrefix(lines[0], wantHead) {
				t.Errorf("%s ready %dx%d row 0 = %q, want prefix %q", info.ID, w, h, lines[0], wantHead)
			}
			foot := lines[h-1]
			if !strings.HasPrefix(foot, " ") || !strings.Contains(foot, "esc back") || !strings.Contains(foot, " · ") {
				t.Errorf("%s ready %dx%d footer = %q, want leading space + ' · ' + 'esc back'", info.ID, w, h, foot)
			}
			if strings.Contains(foot, "  ·  ") {
				t.Errorf("%s ready %dx%d footer still uses wide separator: %q", info.ID, w, h, foot)
			}
			body := strings.Join(lines[1:h-1], "\n")
			if strings.Contains(body, "←→ select") || strings.Contains(body, "esc back") {
				t.Errorf("%s ready %dx%d body still has floating inline keys:\n%s", info.ID, w, h, body)
			}
			if !strings.Contains(body, "• ") {
				t.Errorf("%s ready %dx%d body missing '• ' rule bullets:\n%s", info.ID, w, h, body)
			}
			if !strings.Contains(body, "▸ Start") {
				t.Errorf("%s ready %dx%d body missing '▸ Start' selection:\n%s", info.ID, w, h, body)
			}
			// No rule line should lead with ▸ (▸ is strictly selection).
			for _, bl := range lines[1 : h-1] {
				tr := strings.TrimSpace(bl)
				if strings.HasPrefix(tr, "▸ ") && !strings.Contains(tr, "Start") && !strings.Contains(tr, "Back") {
					t.Errorf("%s ready %dx%d rule line uses ▸ instead of •: %q", info.ID, w, h, tr)
				}
			}
		}

		// Countdown: row 0 header (2-col indent), row h-1 footer with " · ".
		d.key("enter")
		d.tick(2)
		for _, sz := range checkSizes {
			w, h := sz[0], sz[1]
			plain := ansi.Strip(checkView(t, g, w, h, info.ID+" count chrome"))
			lines := strings.Split(plain, "\n")
			if !strings.HasPrefix(lines[0], wantHead) {
				t.Errorf("%s count %dx%d row 0 = %q, want prefix %q", info.ID, w, h, lines[0], wantHead)
			}
			foot := lines[h-1]
			if !strings.HasPrefix(foot, " ") || !strings.Contains(foot, "enter skip · esc quit") {
				t.Errorf("%s count %dx%d footer = %q, want ' enter skip · esc quit'", info.ID, w, h, foot)
			}
		}

		// Pause: row 0 header, left-titled "╭─ Paused ─", row h-1 footer with " · ".
		for d.c.ph == phCount {
			d.tick(1)
		}
		d.tick(2)
		d.key("esc")
		for _, sz := range checkSizes {
			w, h := sz[0], sz[1]
			plain := ansi.Strip(checkView(t, g, w, h, info.ID+" pause chrome"))
			lines := strings.Split(plain, "\n")
			if !strings.HasPrefix(lines[0], wantHead) {
				t.Errorf("%s pause %dx%d row 0 = %q, want prefix %q", info.ID, w, h, lines[0], wantHead)
			}
			body := strings.Join(lines[1:h-1], "\n")
			if !strings.Contains(body, "╭─ Paused ─") {
				t.Errorf("%s pause %dx%d missing left-titled '╭─ Paused ─':\n%s", info.ID, w, h, body)
			}
			if !strings.Contains(body, " clock frozen ─╯") {
				t.Errorf("%s pause %dx%d missing bottom border label ' clock frozen ─╯':\n%s", info.ID, w, h, body)
			}
			// Balanced interior rows: blank · buttons · blank.
			topIdx, botIdx := -1, -1
			for i, l := range lines {
				if strings.Contains(l, "╭─ Paused ─") {
					topIdx = i
				}
				if strings.Contains(l, " clock frozen ─╯") {
					botIdx = i
				}
			}
			if topIdx < 0 || botIdx != topIdx+4 {
				t.Errorf("%s pause %dx%d expected balanced 5-row box (blank · buttons · blank), got top=%d bot=%d:\n%s", info.ID, w, h, topIdx, botIdx, body)
			} else {
				r1 := strings.TrimSpace(strings.Trim(lines[topIdx+1], "│ "))
				r2 := strings.TrimSpace(strings.Trim(lines[topIdx+2], "│ "))
				r3 := strings.TrimSpace(strings.Trim(lines[topIdx+3], "│ "))
				if r1 != "" || !strings.Contains(r2, "Resume") || r3 != "" {
					t.Errorf("%s pause %dx%d interior not blank · buttons · blank: r1=%q r2=%q r3=%q", info.ID, w, h, r1, r2, r3)
				}
			}
			if strings.Contains(body, "PAUSED") {
				t.Errorf("%s pause %dx%d still contains uppercase PAUSED:\n%s", info.ID, w, h, body)
			}
			foot := lines[h-1]
			if !strings.HasPrefix(foot, " ") || !strings.Contains(foot, "esc resume") || strings.Contains(foot, "  ·  ") {
				t.Errorf("%s pause %dx%d footer = %q", info.ID, w, h, foot)
			}
		}
		// Selecting Quit puts the quit warning into the bottom border label with identical box width.
		d.key("left") // Resume -> Quit
		pQuit := ansi.Strip(checkView(t, g, 80, 24, info.ID+" pause quit"))
		if !strings.Contains(pQuit, " score won't be kept ─╯") {
			t.Errorf("%s pause Quit missing bottom border warning:\n%s", info.ID, pQuit)
		}
	}
}
