// Package ui is the Bubble Tea front end.
package ui

import (
	"fmt"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"omalearn/internal/intro"
	"omalearn/internal/lesson"
	"omalearn/internal/mascot"
	"omalearn/internal/progress"
	"omalearn/internal/theme"
)

// Smallest supported terminal.
const minW, minH = 60, 18

type screen int

const (
	scrHome screen = iota
	scrLesson
	scrDone
	scrReview
	scrCheats
	scrIntro
	scrArcade
	scrGame
	scrTrophies
	scrOptions
)

// Config is what main passes in.
type Config struct {
	Version string
	// Intro: "" = follow Settings.Intro (full on the very first run),
	// "full" = force the full intro (--intro), "off" = skip it (--no-intro).
	Intro string
	Name  string // shown in the intro greeting ($USER)
}

// IntroPlan decides whether the intro plays and in which length.
func IntroPlan(flag, setting string, firstRun bool) (play, short bool) {
	switch {
	case flag == "off":
		return false, false
	case flag == "full" || firstRun:
		return true, false
	case setting == "off":
		return false, false
	case setting == "short":
		return true, true
	}
	return true, false
}

type App struct {
	cur *lesson.Curriculum
	st  *progress.State
	sty styles
	cfg Config

	mdR     *glamour.TermRenderer
	mdWidth int

	w, h     int
	scr      screen
	themeMod time.Time

	// home
	track, lsn int
	focusL     bool
	greet      string      // mascot greeting, picked at launch
	greetMood  mascot.Mood // mood while greeting
	firstRun   bool

	ls *lessonView
	rv *reviewView
	cs *cheatView
	av *arcadeView
	tv *trophyView
	ov *optionsView
	in *intro.Model
	// introBack is where a replayed intro (from Options) returns to.
	introBack screen

	note      string    // footer note on screen (notes[:noteShown] joined)
	noteAt    time.Time // when it went on screen
	noteUntil time.Time
	noteGen   int        // the expiry timer that counts
	notes     []footNote // queue; the head is on screen
	noteShown int
	noteSeq   int // seq when the queue was last replaced
	seq       int // Update counter: notes from one Update show together
	pending   []tea.Cmd
	frame     int

	daily     dailyPick // today's challenge, fixed once picked
	fx        fxLayer
	combo     int // session first-try combo across steps
	lastLevel int
	held      *heldCeleb             // lesson celebration waiting for the done screen
	launchAch []progress.Achievement // unlocked at launch, shown after the intro
}

// heldCeleb collects what finished at one moment so it plays as one banner.
type heldCeleb struct {
	lesson string // lesson title
	track  string // track title, when the lesson finished its track
	level  int    // new level, when it changed
}

type themeTick struct{}
type spinTick struct{}

// New builds the app and records the launch (progress.Launch + launch event,
// plus retroactive track badges).
func New(cur *lesson.Curriculum, st *progress.State, cfg Config) *App {
	a := &App{cur: cur, st: st, cfg: cfg, themeMod: theme.ModTime(), fx: newFxLayer()}
	a.sty = newStyles(theme.Load())
	// Start on the track/lesson last worked on.
	if l := cur.Lesson(st.LastLesson); l != nil {
		for ti, t := range cur.Tracks {
			for li, x := range t.Lessons {
				if x == l {
					a.track, a.lsn = ti, li
				}
			}
		}
	}
	a.firstRun = st.Launch()
	ach := st.Record(progress.Event{Kind: "launch"})
	for _, t := range cur.Tracks {
		if st.TracksDone[t.ID] == "" && st.TrackComplete(lessonIDs(t)) {
			ach = append(ach, st.Record(progress.Event{Kind: "track", Track: t.ID})...)
		}
	}
	a.launchAch = ach
	a.lastLevel, _ = st.Level()
	a.pickGreeting(time.Now())
	if play, short := IntroPlan(cfg.Intro, st.Settings.Intro, a.firstRun); play {
		a.in = intro.New(a.sty.pal, a.introOptions(short))
		a.scr = scrIntro
	} else {
		a.enterHome()
	}
	_ = st.Save()
	return a
}

func lessonIDs(t *lesson.Track) []string {
	ids := make([]string, len(t.Lessons))
	for i, l := range t.Lessons {
		ids[i] = l.ID
	}
	return ids
}

func (a *App) introOptions(short bool) intro.Options {
	lvl, _ := a.st.Level()
	g := fmt.Sprintf("Lv %d · %s", lvl, progress.Rank(lvl))
	if n := a.st.CurrentStreak(); n > 0 {
		g += fmt.Sprintf(" · %d-day streak", n)
	}
	return intro.Options{Short: short, Version: a.cfg.Version, Name: a.cfg.Name, Greeting: g, Tracks: len(a.cur.Tracks)}
}

// pickGreeting chooses the home greeting once (Views stay deterministic).
func (a *App) pickGreeting(now time.Time) {
	ev := "welcome"
	switch h := now.Hour(); {
	case a.firstRun:
	case a.st.AwayDays() >= 7:
		ev = "comeback"
	case h < 5 || h >= 22:
		ev = "night"
	case h < 12:
		ev = "morning"
	case h >= 18:
		ev = "evening"
	}
	a.greet = mascot.Line(ev, now.UnixNano())
	a.greetMood = mascot.Wave
}

// enterHome switches to the home screen and replays its arrival animation.
func (a *App) enterHome() {
	a.scr = scrHome
	if a.launchAch != nil {
		a.achieve(a.launchAch)
		a.launchAch = nil
	}
	a.flushHeld()
	a.startShimmer()
}

func (a *App) Init() tea.Cmd {
	cmds := append([]tea.Cmd{themeTickCmd()}, a.pending...)
	a.pending = nil
	if a.in != nil {
		cmds = append(cmds, a.in.Init())
	}
	return tea.Batch(append(cmds, a.kick())...)
}

// playIntro replays the intro now (Options), then returns to back.
func (a *App) playIntro(short bool, back screen) tea.Cmd {
	a.clearFx()
	a.in = intro.New(a.sty.pal, a.introOptions(short))
	a.scr, a.introBack = scrIntro, back
	return a.in.Init()
}

func themeTickCmd() tea.Cmd {
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return themeTick{} })
}

func spinCmd() tea.Cmd {
	return tea.Tick(90*time.Millisecond, func(time.Time) tea.Msg { return spinTick{} })
}

func (a *App) renderer(w int) *glamour.TermRenderer {
	if a.mdR == nil || a.mdWidth != w {
		a.mdR, a.mdWidth = a.sty.markdown(w), w
	}
	return a.mdR
}

func (a *App) save() {
	if err := a.st.Save(); err != nil {
		a.flash("could not save progress: " + err.Error())
	}
}

// record sends a progress event and shows what it unlocked.
func (a *App) record(ev progress.Event) {
	a.achieve(a.st.Record(ev))
}

// checkLevel notices level changes after any XP gain (steps, combo bonus,
// reviews, games, eggs, the daily challenge) and celebrates them.
func (a *App) checkLevel() {
	lvl, _ := a.st.Level()
	if lvl <= a.lastLevel {
		a.lastLevel = max(a.lastLevel, lvl)
		return
	}
	a.lastLevel = lvl
	a.record(progress.Event{Kind: "level", Level: lvl})
	a.save()
	if a.held != nil {
		a.held.level = lvl
		return
	}
	a.levelUp(lvl)
}

func rankLine(lvl int) string {
	r := progress.Rank(lvl)
	if lvl > 1 && progress.Rank(lvl-1) != r {
		return "new rank: " + r
	}
	return r
}

func (a *App) levelUp(lvl int) {
	if !a.effectsOn() {
		a.flash(fmt.Sprintf("level %d · %s", lvl, progress.Rank(lvl)))
		return
	}
	a.celebrate("levelup", fmt.Sprintf("LEVEL %d", lvl), rankLine(lvl))
}

// flushHeld plays a held lesson/track/level celebration as one banner.
func (a *App) flushHeld() {
	h := a.held
	if h == nil {
		return
	}
	a.held = nil
	var sub []string
	kind, text := "lesson", "LESSON COMPLETE"
	if h.track != "" {
		kind, text = "track", "TRACK COMPLETE"
		sub = append(sub, h.track)
	} else if h.lesson != "" {
		sub = append(sub, h.lesson)
	}
	if h.level > 0 {
		sub = append(sub, fmt.Sprintf("level %d · %s", h.level, progress.Rank(h.level)))
	}
	if !a.effectsOn() {
		if h.level > 0 {
			a.flash(fmt.Sprintf("level %d · %s", h.level, progress.Rank(h.level)))
		}
		return
	}
	a.celebrate(kind, text, strings.Join(sub, "  ·  "))
}

// busy reports whether any timer-driven chain is running: the fx ticker, the
// sandbox spinner, an egg animation, the intro or an arcade game. Idle
// screens have none (only the 2 s theme poll).
func (a *App) busy() bool {
	switch {
	case a.fx.ticking:
		return true
	case a.scr == scrIntro && a.in != nil && !a.in.Done():
		return true
	case a.scr == scrGame && a.av != nil && a.av.game != nil:
		return true
	case a.ls != nil && (a.scr == scrLesson || a.scr == scrDone) && (a.ls.busy || a.ls.egg != nil):
		return true
	}
	return false
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	a.seq++
	cmd := a.update(msg)
	a.checkLevel()
	cmds := append(a.pending, cmd, a.kick())
	a.pending = nil
	return a, tea.Batch(cmds...)
}

func (a *App) restyle() {
	a.sty = newStyles(theme.Load())
	a.mdR = nil
	if a.in != nil {
		a.in.SetPalette(a.sty.pal)
	}
	if a.ls != nil {
		a.ls.restyle(a)
	}
	if a.rv != nil {
		a.rv.restyle(a)
	}
	if a.cs != nil {
		a.cs.restyle(a)
	}
	if a.av != nil && a.av.game != nil {
		a.av.game.SetPalette(a.sty.pal)
	}
}

func (a *App) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
		if a.ls != nil {
			a.ls.resized(a)
		}
		if a.cs != nil {
			a.cs.layout(a)
		}
		if a.scr == scrGame && a.av != nil && !a.tooSmall() {
			return a.av.resume(a)
		}
		return nil
	case themeTick:
		if m := theme.ModTime(); !m.Equal(a.themeMod) {
			a.themeMod = m
			a.restyle()
		}
		return themeTickCmd()
	case animTick:
		a.onTick(msg.at)
		return nil
	case noteExpire:
		if msg.gen == a.noteGen {
			a.noteDone()
		}
		return nil
	case sleepCheck:
		if a.ls == msg.v {
			return a.ls.onSleepCheck(a)
		}
		return nil
	case spinTick:
		a.frame++
		if a.ls != nil {
			a.ls.pollLive(a)
		}
		if a.ls != nil && a.ls.busy {
			return spinCmd()
		}
		return nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			// As in a shell: ctrl+c stops a running practice command; with
			// nothing running it quits.
			if a.scr == scrLesson && a.ls != nil && a.ls.running {
				a.ls.cancel()
				return nil
			}
			a.save()
			return tea.Quit
		}
		// Too small, the screen isn't drawn (the intro draws at any size):
		// keys must not act on what nobody can see.
		if a.scr != scrIntro && a.tooSmall() {
			return nil
		}
		if a.scr != scrIntro && a.scr != scrGame && a.skipBanner() {
			// A printable key for the focused shell input still types: the
			// banner shouldn't eat the first letter of the next command.
			if !(a.scr == scrLesson && a.ls != nil && a.ls.input.Focused() && msg.Text != "" && msg.Mod&^tea.ModShift == 0) {
				return nil
			}
		}
	case tea.PasteMsg:
		if a.scr != scrIntro && a.tooSmall() {
			return nil
		}
	}
	switch a.scr {
	case scrIntro:
		cmd := a.in.Update(msg)
		if a.in.Done() {
			a.in = nil
			if a.introBack == scrOptions && a.ov != nil {
				a.scr, a.introBack = scrOptions, scrHome
				return nil
			}
			a.enterHome()
			return nil
		}
		return cmd
	case scrLesson, scrDone:
		return a.ls.update(a, msg)
	case scrReview:
		return a.rv.update(a, msg)
	case scrCheats:
		return a.cs.update(a, msg)
	case scrArcade, scrGame:
		return a.av.update(a, msg)
	case scrTrophies:
		return a.tv.update(a, msg)
	case scrOptions:
		return a.ov.update(a, msg)
	}
	return a.updateHome(msg)
}

// render draws the current screen: exactly a.h lines of a.w cells.
func (a *App) render() string {
	if a.w <= 0 || a.h <= 0 {
		return ""
	}
	if a.scr == scrIntro && a.in != nil {
		return a.in.View(a.w, a.h)
	}
	if a.tooSmall() {
		msg := wrap(fmt.Sprintf("make the terminal at least %d×%d (now %d×%d)", minW, minH, a.w, a.h), a.w)
		return lipgloss.Place(a.w, a.h, lipgloss.Center, lipgloss.Center,
			a.sty.title.Render("omalearn")+"\n"+lipgloss.NewStyle().Align(lipgloss.Center).Render(a.sty.faint.Render(msg)))
	}
	switch a.scr {
	case scrLesson:
		return a.ls.view(a)
	case scrDone:
		return a.ls.doneView(a)
	case scrReview:
		return a.rv.view(a)
	case scrCheats:
		return a.cs.view(a)
	case scrArcade, scrGame:
		return a.av.view(a)
	case scrTrophies:
		return a.tv.view(a)
	case scrOptions:
		return a.ov.view(a)
	}
	return a.homeView()
}

// tooSmall: below the smallest supported size only a resize note shows.
func (a *App) tooSmall() bool { return a.w < minW || a.h < minH }

func (a *App) View() tea.View {
	body := ""
	if a.w > 0 && a.h > 0 {
		body = a.compose(normalize(a.render(), a.w, a.h))
	}
	v := tea.NewView(body)
	v.AltScreen = true
	v.WindowTitle = "omalearn"
	return v
}

// ── header / footer ─────────────────────────────────────────────

// header is the top line: badge and crumb at the left, right (default: the
// stats line) at the right. The crumb is cut to make room for right; right
// is dropped only when that would leave the crumb under 12 cells.
func (a *App) header(crumb, right string) string {
	badge := a.sty.badge.Render("omalearn")
	if right == "" {
		right = a.statsLine()
	}
	room := a.w - 2 - lipgloss.Width(badge) - 1 - lipgloss.Width(right) - 2
	if room < 12 {
		right, room = "", a.w-2-lipgloss.Width(badge)-1
	}
	left := badge + " " + xansi.Truncate(crumb, max(0, room), "…")
	gap := a.w - lipgloss.Width(left) - lipgloss.Width(right) - 2
	return exact(" "+left+strings.Repeat(" ", max(0, gap))+right+" ", a.w)
}

func (a *App) statsLine() string {
	s := a.sty
	lvl, frac := a.st.Level()
	streak := a.st.CurrentStreak()
	fire := s.faint.Render("󰈸 " + fmt.Sprint(streak))
	if streak > 0 {
		fire = s.warn.Render("󰈸 " + fmt.Sprint(streak))
	}
	parts := []string{
		fire,
		s.title.Render(fmt.Sprintf("Lv %d", lvl)) + " " + s.bar(8, frac, s.accent) + " " + s.faint.Render(fmt.Sprintf("%d xp", a.st.XP)),
	}
	if n := len(a.dueCards()); n > 0 {
		parts = append(parts, s.info.Render(fmt.Sprintf("󰑓 %d due", n)))
	}
	return strings.Join(parts, s.faint.Render("  ·  "))
}

func (a *App) noteActive() bool { return a.note != "" && time.Now().Before(a.noteUntil) }

// keysRoom is the footer width left for key hints (beside an active note).
func (a *App) keysRoom() int {
	if a.noteActive() {
		return a.w - 2 - lipgloss.Width(a.note) - 3
	}
	return a.w - 2
}

// footer shows key hints and, at the right, the current note.
func (a *App) footer(keys string) string {
	if a.noteActive() {
		t := a.sty.ok.Render(a.note)
		gap := a.w - lipgloss.Width(keys) - lipgloss.Width(t) - 2
		if gap > 1 {
			return exact(" "+keys+strings.Repeat(" ", gap)+t, a.w)
		}
		return exact(" "+t, a.w)
	}
	return exact(" "+keys, a.w)
}

// footerKeys is footer(keysFit(...)), leaving room for the note.
func (a *App) footerKeys(pairs ...string) string {
	return a.footer(a.sty.keysFit(a.keysRoom(), pairs...))
}

func userName() string {
	for _, k := range []string{"USER", "LOGNAME"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// ── navigation helpers ──────────────────────────────────────────

func (a *App) curTrack() *lesson.Track { return a.cur.Tracks[a.track] }

// dueCards are the review cards due now whose step still exists (a lesson
// that lost a step leaves a card nothing can show).
func (a *App) dueCards() []string {
	var ids []string
	for _, id := range a.st.Due() {
		if _, _, ok := a.cur.Step(id); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

func (a *App) trackDone(t *lesson.Track) int {
	n := 0
	for _, l := range t.Lessons {
		if a.st.Finished[l.ID] != "" {
			n++
		}
	}
	return n
}

// nextLesson is the first unfinished lesson after (or at) the last one used.
func (a *App) nextLesson() *lesson.Lesson {
	var all []*lesson.Lesson
	for _, t := range a.cur.Tracks {
		all = append(all, t.Lessons...)
	}
	start := 0
	for i, l := range all {
		if l.ID == a.st.LastLesson {
			start = i
		}
	}
	for i := 0; i < len(all); i++ {
		l := all[(start+i)%len(all)]
		if a.st.Finished[l.ID] == "" {
			return l
		}
	}
	if len(all) > 0 {
		return all[start]
	}
	return nil
}

func (a *App) openLesson(l *lesson.Lesson) tea.Cmd {
	ls, cmd := newLessonView(a, l, -1)
	a.ls, a.scr = ls, scrLesson
	return cmd
}

func (a *App) openReview() tea.Cmd {
	a.rv = newReviewView(a)
	a.scr = scrReview
	return a.rv.focus()
}

func (a *App) openArcade() tea.Cmd {
	if a.av == nil {
		a.av = newArcadeView(a)
	}
	a.av.game = nil
	a.scr = scrArcade
	a.react()
	return nil
}

func (a *App) openTrophies() tea.Cmd {
	a.tv = newTrophyView(a)
	a.scr = scrTrophies
	return nil
}

func (a *App) openOptions() tea.Cmd {
	a.ov = &optionsView{}
	a.scr = scrOptions
	return nil
}

// arcadeCmds is the cheat-sheet pool for arcade games: commands from lessons
// the player has started, or every command until there are enough.
func (a *App) arcadeCmds() []*lesson.Cmd {
	all := a.cur.AllCmds()
	var seen []*lesson.Cmd
	for _, c := range all {
		if a.st.Count(c.Lesson.ID) > 0 {
			seen = append(seen, c)
		}
	}
	if len(seen) >= 20 {
		return seen
	}
	return all
}
