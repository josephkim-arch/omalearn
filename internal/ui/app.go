// Package ui is the Bubble Tea front end.
package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/glamour/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/intro"
	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
	"github.com/josephkim-arch/omalearn/v2/internal/sound"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// Smallest supported terminal.
const minW, minH = 60, 18

type screen int

const (
	scrHome screen = iota
	scrTracks
	scrLesson
	scrDone
	scrReview
	scrCheats
	scrIntro
	scrArcade
	scrGame
	scrOptions
)

// Config is what main passes in.
type Config struct {
	Version string
	// Intro: "" = follow Settings.Intro (full on the very first run),
	// "full" = force the full intro (--intro), "off" = skip it (--no-intro).
	Intro       string
	Name        string // shown in the intro greeting ($USER)
	RecordAudio bool   // record triggered sound cues (for tests)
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

	// home (main menu) & learning path browser
	track, lsn  int
	focusL      bool
	menuSel     int
	launchModal bool   // inline Continue / Start fresh choice on scrTracks
	launchSel   int    // 0 = Continue from step N, 1 = Start fresh from step 1
	lessonBack  screen // where leaving a lesson returns (scrHome, scrTracks or scrCheats)
	dims        homeDims
	greet       string // mascot greeting, picked at launch
	firstRun    bool
	homeBeat    int  // current index into homeScript
	homeAnimGen int  // generation counter for homeAnimTick
	homeAnimOn  bool // a homeAnimTick is currently scheduled

	ls *lessonView
	rv *reviewView
	cs *cheatView
	av *arcadeView
	ov *optionsView
	in *intro.Model
	// introBack is where a replayed intro (from Options) returns to.
	introBack screen

	note      string // footer note on screen (notes[:noteShown] joined)
	noteUntil time.Time
	noteGen   int        // the expiry timer that counts
	notes     []footNote // queue; the head is on screen
	noteShown int
	noteSeq   int // seq when the queue was last replaced
	seq       int // Update counter: notes from one Update show together
	pending   []tea.Cmd
	frame     int
	spinGen   int  // generation counter for spinTick
	spinning  bool // a spinTick is currently scheduled

	daily     dailyPick // today's challenge, fixed once picked
	fx        fxLayer
	sfx       *sound.Player
	combo     int        // session first-try combo across steps
	held      *heldCeleb // lesson celebration waiting for the done screen
	shellHist []string   // practice-shell command history (session-only, capped)
}

// heldCeleb collects what finished at one moment so it plays as one banner.
type heldCeleb struct {
	lesson string // lesson title
	track  string // track title, when the lesson finished its track
}

type themeTick struct{}
type spinTick struct{ gen int }
type homeAnimTick struct{ gen int }

// New builds the app and records the launch (progress.Launch + launch event,
// plus retroactive track badges).
func New(cur *lesson.Curriculum, st *progress.State, cfg Config) *App {
	steps := make(map[string]int)
	for _, t := range cur.Tracks {
		for _, l := range t.Lessons {
			steps[l.ID] = len(l.Steps)
		}
	}
	st.Migrate(steps)

	a := &App{cur: cur, st: st, cfg: cfg, themeMod: theme.ModTime(), fx: newFxLayer()}
	a.sfx = sound.New(sound.Config{
		SFX:    st.Settings.Sound,
		Record: cfg.RecordAudio,
	})
	a.sty = newStyles(theme.Load())
	a.dims = measureHome(cur)
	// Start on the track/lesson last worked on (or the first unfinished lesson
	// on that track if the last one is already finished).
	if l := cur.Lesson(st.LastLesson); l != nil {
		for ti, t := range cur.Tracks {
			for li, x := range t.Lessons {
				if x == l {
					a.track, a.lsn = ti, li
				}
			}
		}
	}
	if len(cur.Tracks) > 0 {
		t := a.curTrack()
		if a.lsn >= len(t.Lessons) || (len(t.Lessons) > 0 && st.Finished[t.Lessons[a.lsn].ID] != "") {
			a.lsn = a.trackTarget(t)
		}
	}
	a.firstRun = st.Launch()
	st.Record(progress.Event{Kind: "launch"})
	for _, t := range cur.Tracks {
		if st.TracksDone[t.ID] == "" && st.TrackComplete(lessonIDs(t)) {
			st.Record(progress.Event{Kind: "track", Track: t.ID})
		}
	}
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

// Close releases app-owned resources (such as the background audio stream).
func (a *App) Close() {
	if a.sfx != nil {
		a.sfx.Close()
	}
}

func (a *App) playCue(c sound.Cue) {
	if a.sfx != nil {
		a.sfx.Play(c)
	}
}

func (a *App) playCombo(n int) {
	if a.sfx != nil {
		a.sfx.PlayCombo(n)
	}
}

func lessonIDs(t *lesson.Track) []string {
	ids := make([]string, len(t.Lessons))
	for i, l := range t.Lessons {
		ids[i] = l.ID
	}
	return ids
}

func (a *App) courseProgress() (done, total int) {
	for _, t := range a.cur.Tracks {
		total += len(t.Lessons)
		done += a.trackDone(t)
	}
	return done, total
}

func (a *App) introOptions(short bool) intro.Options {
	done, total := a.courseProgress()
	g := fmt.Sprintf("%d hands-on lessons", total)
	if done > 0 {
		g = fmt.Sprintf("%d/%d lessons done", done, total)
	}
	if n := a.st.CurrentStreak(); n > 0 {
		g += fmt.Sprintf(" · %d-day streak", n)
	}
	return intro.Options{
		Short:    short,
		Version:  a.cfg.Version,
		Name:     a.cfg.Name,
		Greeting: g,
		Tracks:   len(a.cur.Tracks),
		OnAudio:  a.introAudio,
	}
}

func (a *App) introAudio(cue string) {
	switch cue {
	case "intro_boot":
		a.playCue(sound.CueIntroBoot)
	case "intro_tick":
		a.playCue(sound.CueIntroTick)
	case "intro_glitch":
		a.playCue(sound.CueIntroGlitch)
	case "intro_warp":
		a.playCue(sound.CueIntroWarp)
	case "intro_decode":
		a.playCue(sound.CueIntroDecode)
	case "intro_reveal":
		a.playCue(sound.CueIntroReveal)
	case "intro_short":
		a.playCue(sound.CueIntroShort)
	case "intro_type":
		a.playCue(sound.CueIntroType)
	case "intro_skip":
		if a.sfx != nil {
			a.sfx.StopIntro()
		}
	case "intro_confirm":
		a.playCue(sound.CueOpen)
	}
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
}

// enterHome switches to the Main Menu screen and replays its arrival animation.
func (a *App) enterHome() {
	a.scr = scrHome
	a.launchModal = false
	a.flushHeld()
	a.startShimmer()
	a.startHomeAnim()
}

// openTracks opens the unified Learning Path (Tracks & Lessons) browser.
func (a *App) openTracks() tea.Cmd {
	a.stopHomeAnim()
	a.scr = scrTracks
	a.launchModal = false
	return nil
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
	a.stopHomeAnim()
	a.clearFx()
	a.in = intro.New(a.sty.pal, a.introOptions(short))
	a.scr, a.introBack = scrIntro, back
	return a.in.Init()
}

func themeTickCmd() tea.Cmd {
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return themeTick{} })
}

func spinCmd(gen int) tea.Cmd {
	return tea.Tick(90*time.Millisecond, func(time.Time) tea.Msg { return spinTick{gen: gen} })
}

// startSpin starts the spinner tick chain if none is already running.
func (a *App) startSpin() tea.Cmd {
	if a.spinning {
		return nil
	}
	a.spinGen++
	a.spinning = true
	return spinCmd(a.spinGen)
}

// stopSpin invalidates any in-flight spinner tick chain.
func (a *App) stopSpin() {
	a.spinGen++
	a.spinning = false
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

// record silently updates progress counters (no trophy popups).
func (a *App) record(ev progress.Event) {
	a.st.Record(ev)
}

// flushHeld plays a held lesson/track celebration as one banner.
func (a *App) flushHeld() {
	h := a.held
	if h == nil {
		return
	}
	a.held = nil
	kind, text, sub := "lesson", "LESSON COMPLETE", h.lesson
	if h.track != "" {
		kind, text, sub = "track", "TRACK COMPLETE", h.track
	}
	if h.track != "" {
		a.playCue(sound.CueLevelUp)
	} else if h.lesson != "" {
		a.playCue(sound.CueComplete)
	}
	if !a.effectsOn() {
		return
	}
	a.celebrate(kind, text, sub)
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
		if a.rv != nil {
			a.rv.layout(a)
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
	case homeAnimTick:
		return a.onHomeAnimTick(msg.gen)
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
		if msg.gen != 0 && msg.gen != a.spinGen {
			return nil
		}
		a.frame++
		if a.ls != nil {
			a.ls.pollLive(a)
		}
		if a.scr == scrLesson && a.ls != nil && a.ls.busy {
			if msg.gen == 0 && a.spinning {
				return nil
			}
			a.spinning = true
			if msg.gen == 0 {
				a.spinGen++
			}
			return spinCmd(a.spinGen)
		}
		if msg.gen == 0 || msg.gen == a.spinGen {
			a.spinning = false
		}
		return nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			// As in a shell: ctrl+c stops a running practice command or
			// cancels an open history search; with nothing active it quits.
			if a.scr == scrLesson && a.ls != nil {
				if a.ls.running {
					a.ls.cancel()
					return nil
				}
				if a.ls.rs {
					a.ls.cancelRS(a)
					return nil
				}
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
	case scrTracks:
		return a.updateTracks(msg)
	case scrLesson, scrDone:
		return a.ls.update(a, msg)
	case scrReview:
		return a.rv.update(a, msg)
	case scrCheats:
		return a.cs.update(a, msg)
	case scrArcade, scrGame:
		return a.av.update(a, msg)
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
	case scrTracks:
		return a.tracksView()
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

// ── header / footer (drawn by dock.go) ──────────────────────────

// fitCrumb fits a breadcrumb into room cells, dropping leading " › " segments
// into "…" before ever touching the final segment (which falls back to fitText
// only if it alone exceeds room).
func (a *App) fitCrumb(crumb string, room int) string {
	if room <= 0 || crumb == "" {
		return ""
	}
	if lipgloss.Width(crumb) <= room {
		return crumb
	}
	plain := xansi.Strip(crumb)
	segs := splitCrumb(crumb, plain)
	if len(segs) > 1 {
		ell, sep := "…", " › "
		if plain != crumb {
			ell, sep = a.sty.faint.Render("…"), a.sty.faint.Render(" › ")
		}
		for drop := 1; drop < len(segs); drop++ {
			cand := ell + sep + strings.Join(segs[drop:], sep)
			if lipgloss.Width(cand) <= room {
				return cand
			}
		}
	}
	last := segs[len(segs)-1]
	if lipgloss.Width(last) <= room {
		return last
	}
	return fitStyledText(last, room)
}

// splitCrumb splits a possibly ANSI-styled breadcrumb on " › ", keeping each
// segment's styling intact.
func splitCrumb(crumb, plain string) []string {
	parts := strings.Split(plain, " › ")
	if len(parts) <= 1 {
		return []string{crumb}
	}
	if plain == crumb {
		return parts
	}
	sepW := xansi.StringWidth(" › ")
	out := make([]string, len(parts))
	col := 0
	for i, p := range parts {
		w := xansi.StringWidth(p)
		out[i] = xansi.Cut(crumb, col, col+w)
		col += w + sepW
	}
	return out
}

// fitStyledText runs fitText on plain text while preserving a uniform leading
// SGR style when present.
func fitStyledText(s string, w int) string {
	plain := xansi.Strip(s)
	fitted := fitText(plain, w)
	if plain == s || fitted == "" {
		return fitted
	}
	if pre := leadingSGR(s); pre != "" {
		return pre + fitted + "\x1b[m"
	}
	return fitted
}

// leadingSGR returns the active SGR escape sequence(s) immediately preceding
// the first visible character of s.
func leadingSGR(s string) string {
	open := ""
	for strings.HasPrefix(s, "\x1b[") {
		loc := sgrSeq.FindStringSubmatchIndex(s)
		if loc == nil || loc[0] != 0 {
			break
		}
		full := s[loc[0]:loc[1]]
		p := s[loc[2]:loc[3]]
		switch {
		case p == "" || p == "0":
			open = ""
		case strings.HasPrefix(p, "0;"):
			open = full
		default:
			open += full
		}
		s = s[loc[1]:]
	}
	return open
}

func (a *App) noteActive() bool { return a.note != "" && time.Now().Before(a.noteUntil) }

// plural is "1 day", "3 days".
func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// ── navigation helpers ──────────────────────────────────────────

func (a *App) curTrack() *lesson.Track { return a.cur.Tracks[a.track] }

// validCard reports whether id resolves to an existing quiz/type review card.
func (a *App) validCard(id string) bool {
	l, si, ok := a.cur.Step(id)
	return ok && l.Steps[si].IsCard()
}

// dueCards are the review cards due now whose step still exists and is a card
// (a lesson that lost or changed a step leaves a card nothing can show).
func (a *App) dueCards() []string {
	var ids []string
	for _, id := range a.st.Due() {
		if a.validCard(id) {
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
	return a.openLessonFrom(l, false, scrHome)
}

func (a *App) openLessonFrom(l *lesson.Lesson, fresh bool, back screen) tea.Cmd {
	a.stopHomeAnim()
	a.lessonBack = back
	ls, cmd := newLessonView(a, l, -1, fresh)
	a.ls, a.scr = ls, scrLesson
	return cmd
}

// openLessonAt opens a lesson directly on a specific step index (e.g. from the
// Cheat sheet Practice button jumping straight to the step that teaches a command).
func (a *App) openLessonAt(l *lesson.Lesson, step int, back screen) tea.Cmd {
	a.stopHomeAnim()
	a.lessonBack = back
	ls, cmd := newLessonViewAt(a, l, -1, step, false)
	a.ls, a.scr = ls, scrLesson
	return cmd
}

func (a *App) openCheats() tea.Cmd {
	a.stopHomeAnim()
	a.cs = newCheatView(a)
	a.scr = scrCheats
	return a.cs.input.Focus()
}

func (a *App) openReview() tea.Cmd {
	a.stopHomeAnim()
	a.rv = newReviewView(a)
	a.scr = scrReview
	return a.rv.focus()
}

func (a *App) openArcade() tea.Cmd {
	a.stopHomeAnim()
	if a.av == nil {
		a.av = newArcadeView(a)
	}
	a.av.game = nil
	a.scr = scrArcade
	a.react()
	return nil
}

func (a *App) openOptions() tea.Cmd {
	a.stopHomeAnim()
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
