package ui

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/arcade"
	"github.com/josephkim-arch/omalearn/v2/internal/fx"
	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/sandbox"
	"github.com/josephkim-arch/omalearn/v2/internal/sound"
)

const (
	subtitle      = "Learn Omarchy & the Linux CLI — with DHH"
	homeLoopStart = 4 // ongoing ambient loop skips the initial arrival wink
)

type mainMenuID int

const (
	mmLearn mainMenuID = iota
	mmDaily
	mmReview
	mmArcade
	mmCheats
	mmOptions
	mmQuit
)

type homeBeat struct {
	pose int
	dur  time.Duration
}

// homeScript choreographs DHH's subtle idle animation on the Main Menu:
// calm rest beats punctuated by a soft hair breeze, natural eye blinks, an
// occasional 1-px glance toward the menu, and a gentle relaxed smile.
var homeScript = []homeBeat{
	{pose: 0, dur: 900 * time.Millisecond},  // arrival rest during logo shimmer
	{pose: 1, dur: 480 * time.Millisecond},  // subtle hair breeze
	{pose: 5, dur: 320 * time.Millisecond},  // friendly arrival wink
	{pose: 0, dur: 2400 * time.Millisecond}, // settle into calm rest

	// Ambient loop (repeats gently from here; < 1 redraw/sec average).
	{pose: 1, dur: 850 * time.Millisecond},  // soft crown/left hair wave
	{pose: 2, dur: 850 * time.Millisecond},  // sheen drifts across right wave
	{pose: 0, dur: 1900 * time.Millisecond}, // rest
	{pose: 3, dur: 170 * time.Millisecond},  // natural blink
	{pose: 0, dur: 2600 * time.Millisecond}, // rest
	{pose: 4, dur: 1100 * time.Millisecond}, // subtle glance right toward menu
	{pose: 3, dur: 160 * time.Millisecond},  // blink back to center
	{pose: 0, dur: 2200 * time.Millisecond}, // rest
	{pose: 1, dur: 800 * time.Millisecond},  // gentle hair wave
	{pose: 6, dur: 1500 * time.Millisecond}, // soft relaxed smile
	{pose: 2, dur: 800 * time.Millisecond},  // hair sheen drift
	{pose: 0, dur: 2100 * time.Millisecond}, // rest
	{pose: 3, dur: 150 * time.Millisecond},  // double-blink (1)
	{pose: 0, dur: 140 * time.Millisecond},  // open
	{pose: 3, dur: 160 * time.Millisecond},  // double-blink (2)
	{pose: 0, dur: 2800 * time.Millisecond}, // rest
}

func (a *App) homeAnimActive() bool {
	return a.scr == scrHome && a.st.Settings.Effects && a.st.Settings.Mascot
}

func (a *App) startHomeAnim() {
	a.homeAnimGen++
	a.homeBeat = 0
	a.homeAnimOn = false
	if !a.homeAnimActive() {
		return
	}
	a.homeAnimOn = true
	gen := a.homeAnimGen
	d := homeScript[0].dur
	a.pending = append(a.pending, tea.Tick(d, func(time.Time) tea.Msg { return homeAnimTick{gen: gen} }))
}

func (a *App) stopHomeAnim() {
	a.homeAnimGen++
	a.homeBeat = 0
	a.homeAnimOn = false
}

func (a *App) onHomeAnimTick(gen int) tea.Cmd {
	if gen != a.homeAnimGen {
		return nil
	}
	a.homeAnimOn = false
	if !a.homeAnimActive() {
		a.homeBeat = 0
		return nil
	}
	a.homeBeat++
	if a.homeBeat >= len(homeScript) {
		a.homeBeat = homeLoopStart
	}
	a.homeAnimOn = true
	d := homeScript[a.homeBeat].dur
	return tea.Tick(d, func(time.Time) tea.Msg { return homeAnimTick{gen: gen} })
}

func (a *App) homePose() int {
	if !a.effectsOn() || a.homeBeat < 0 || a.homeBeat >= len(homeScript) {
		return 0
	}
	return homeScript[a.homeBeat].pose
}

// homeDims holds curriculum-wide display widths solved once in New so columns
// prioritize whole track names and lesson titles over decoration.
type homeDims struct {
	name         int // max width of "<icon>  <track title>"
	title        int // max width of any lesson title
	cnt          int // max width of track "<done>/<total>"
	lcnt         int // max width of lesson "<done>/<steps>"
	levelW       int // max width of any track level name
	labelFull    int // minimum detail box width for "(level) ━━──── d/t" in top border
	labelPill    int // minimum detail box width for "(level) d/t" in top border
	totalLessons int
}

func measureHome(cur *lesson.Curriculum) homeDims {
	d := homeDims{cnt: 3, lcnt: 3, levelW: 12}
	if cur == nil {
		return d
	}
	for _, t := range cur.Tracks {
		nw := lipgloss.Width(xansi.Strip(t.Icon) + "  " + t.Title)
		d.name = max(d.name, nw)
		cw := len(fmt.Sprintf("%d/%d", len(t.Lessons), len(t.Lessons)))
		d.cnt = max(d.cnt, cw)
		lw := lipgloss.Width(t.Level)
		d.levelW = max(d.levelW, lw)
		d.totalLessons += len(t.Lessons)
		for _, l := range t.Lessons {
			d.title = max(d.title, lipgloss.Width(l.Title))
			scw := len(fmt.Sprintf("%d/%d", len(l.Steps), len(l.Steps)))
			d.lcnt = max(d.lcnt, scw)
		}
	}
	for _, t := range cur.Tracks {
		tw := lipgloss.Width(xansi.Strip(t.Icon) + "  " + t.Title)
		pillW := lipgloss.Width(t.Level) + 2
		fullLabel := pillW + 1 + 6 + 1 + d.cnt
		pillLabel := pillW + 1 + d.cnt
		d.labelFull = max(d.labelFull, 9+tw+fullLabel)
		d.labelPill = max(d.labelPill, 9+tw+pillLabel)
	}
	return d
}

// nextStepIndex returns the first unfinished step index of l (0 if none or all done).
func (a *App) nextStepIndex(l *lesson.Lesson) int {
	if l == nil || a.st.Finished[l.ID] != "" {
		return 0
	}
	for i := range l.Steps {
		if !a.st.StepDone(l.ID, i) {
			return i
		}
	}
	return 0
}

// isResumable reports whether l has partial progress (started, not finished),
// so opening it normally continues mid-way rather than from the Briefing.
func (a *App) isResumable(l *lesson.Lesson) bool {
	return a.nextStepIndex(l) > 0
}

// trackTarget returns the first unfinished lesson in t, or 0 if all are done (or empty).
func (a *App) trackTarget(t *lesson.Track) int {
	if t == nil {
		return 0
	}
	for i, l := range t.Lessons {
		if a.st.Finished[l.ID] == "" {
			return i
		}
	}
	return 0
}

func (a *App) clampLsn(t *lesson.Track) int {
	if t == nil || len(t.Lessons) == 0 {
		return 0
	}
	return max(0, min(a.lsn, len(t.Lessons)-1))
}

func (a *App) mainMenuItems() []mainMenuID {
	var items []mainMenuID
	if len(a.cur.Tracks) > 0 {
		items = append(items, mmLearn)
	}
	items = append(items,
		mmDaily,
		mmReview,
		mmArcade,
		mmCheats,
		mmOptions,
		mmQuit,
	)
	return items
}

// syncToNext moves the Learning Path cursor to the player's current track and
// lesson so opening Learn lands right where they are in the curriculum.
func (a *App) syncToNext() {
	nl := a.nextLesson()
	if nl == nil {
		return
	}
	for ti, t := range a.cur.Tracks {
		for li, x := range t.Lessons {
			if x == nl {
				a.track, a.lsn = ti, li
				return
			}
		}
	}
}

func (a *App) clampMainMenu(items []mainMenuID) int {
	if len(items) == 0 {
		return 0
	}
	return max(0, min(a.menuSel, len(items)-1))
}

// ── Main Menu update ────────────────────────────────────────────

func (a *App) updateHome(msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	items := a.mainMenuItems()
	if len(items) == 0 {
		if k.String() == "q" {
			a.save()
			return tea.Quit
		}
		return nil
	}
	cur := a.clampMainMenu(items)
	ks := k.String()

	switch ks {
	case "up", "k", "shift+tab":
		a.menuSel = (cur + len(items) - 1) % len(items)
		a.playCue(sound.CueTick)
	case "down", "j", "tab":
		a.menuSel = (cur + 1) % len(items)
		a.playCue(sound.CueTick)
	case "home":
		a.menuSel = 0
		a.playCue(sound.CueTick)
	case "end":
		a.menuSel = len(items) - 1
		a.playCue(sound.CueTick)
	case "enter", "space":
		return a.activateMainMenu(items[cur])
	case "right", "l":
		// Forward arrow drills into sub-menus (never accidentally quits).
		if items[cur] != mmQuit {
			return a.activateMainMenu(items[cur])
		}
	case "shift+enter", "alt+enter":
		if items[cur] == mmLearn {
			if nl := a.nextLesson(); nl != nil {
				a.playCue(sound.CueOpen)
				return a.openLessonFrom(nl, true, scrHome)
			}
		}
	// Optional fast-path shortcuts remain available alongside the sequential menu.
	case "q":
		a.save()
		return tea.Quit
	case "c":
		if nl := a.nextLesson(); nl != nil {
			a.playCue(sound.CueOpen)
			return a.openLessonFrom(nl, false, scrHome)
		}
	case "r":
		a.playCue(sound.CueOpen)
		return a.openReview()
	case "/", "s":
		a.playCue(sound.CueOpen)
		return a.openCheats()
	case "a":
		a.playCue(sound.CueOpen)
		return a.openArcade()
	case "o":
		a.playCue(sound.CueOpen)
		return a.openOptions()
	case "d":
		return a.openDaily()
	}
	return nil
}

func (a *App) activateMainMenu(id mainMenuID) tea.Cmd {
	switch id {
	case mmLearn:
		if len(a.cur.Tracks) > 0 {
			a.playCue(sound.CueOpen)
			a.syncToNext()
			a.focusL = len(a.curTrack().Lessons) > 0
			return a.openTracks()
		}
	case mmDaily:
		return a.openDaily()
	case mmReview:
		a.playCue(sound.CueOpen)
		return a.openReview()
	case mmArcade:
		a.playCue(sound.CueOpen)
		return a.openArcade()
	case mmCheats:
		a.playCue(sound.CueOpen)
		return a.openCheats()
	case mmOptions:
		a.playCue(sound.CueOpen)
		return a.openOptions()
	case mmQuit:
		a.save()
		return tea.Quit
	}
	return nil
}

// ── Learning Path (Tracks & Lessons) update ─────────────────────

func (a *App) updateTracks(msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	if len(a.cur.Tracks) == 0 {
		if k.String() == "esc" || k.String() == "q" || k.String() == "left" {
			a.playCue(sound.CueBack)
			a.enterHome()
		}
		return nil
	}
	t := a.curTrack()
	ks := k.String()

	// Inline Continue / Start fresh chooser for an in-progress lesson.
	if a.launchModal {
		if len(t.Lessons) == 0 {
			a.launchModal = false
			return nil
		}
		l := t.Lessons[a.clampLsn(t)]
		switch ks {
		case "up", "k", "down", "j", "tab", "shift+tab":
			a.launchSel = 1 - a.launchSel
			a.playCue(sound.CueTick)
		case "enter", "space":
			fresh := a.launchSel == 1
			a.launchModal = false
			a.playCue(sound.CueOpen)
			return a.openLessonFrom(l, fresh, scrTracks)
		case "esc", "left", "h":
			a.launchModal = false
			a.playCue(sound.CueBack)
		case "q":
			a.launchModal = false
			a.playCue(sound.CueBack)
			a.enterHome()
		}
		return nil
	}

	switch ks {
	case "q":
		a.playCue(sound.CueBack)
		a.enterHome()
	case "esc":
		if a.focusL {
			a.focusL = false
			a.playCue(sound.CueBack)
		} else {
			a.playCue(sound.CueBack)
			a.enterHome()
		}
	case "up", "k":
		if a.focusL {
			cur := a.clampLsn(t)
			if cur > 0 {
				a.lsn = cur - 1
				a.playCue(sound.CueTick)
			}
		} else if a.track > 0 {
			a.track--
			a.lsn = a.trackTarget(a.curTrack())
			a.playCue(sound.CueTick)
		}
	case "down", "j":
		if a.focusL {
			cur := a.clampLsn(t)
			if next := min(len(t.Lessons)-1, cur+1); next != cur {
				a.lsn = next
				a.playCue(sound.CueTick)
			}
		} else if next := min(len(a.cur.Tracks)-1, a.track+1); next != a.track {
			a.track = next
			a.lsn = a.trackTarget(a.curTrack())
			a.playCue(sound.CueTick)
		}
	case "right", "l", "tab":
		if !a.focusL && len(t.Lessons) > 0 {
			a.focusL = true
			a.lsn = a.clampLsn(t)
			a.playCue(sound.CueTick)
		}
	case "left", "h", "shift+tab":
		if a.focusL {
			a.focusL = false
			a.playCue(sound.CueBack)
		} else {
			a.playCue(sound.CueBack)
			a.enterHome()
		}
	case "enter", "space":
		if !a.focusL {
			if len(t.Lessons) > 0 {
				a.focusL = true
				a.lsn = a.clampLsn(t)
				a.playCue(sound.CueTick)
			}
			return nil
		}
		if len(t.Lessons) > 0 {
			l := t.Lessons[a.clampLsn(t)]
			if a.isResumable(l) {
				a.launchModal = true
				a.launchSel = 0
				a.playCue(sound.CueOpen)
				return nil
			}
			a.playCue(sound.CueOpen)
			return a.openLessonFrom(l, false, scrTracks)
		}
	case "shift+enter", "alt+enter":
		if a.focusL && len(t.Lessons) > 0 {
			l := t.Lessons[a.clampLsn(t)]
			a.playCue(sound.CueOpen)
			return a.openLessonFrom(l, true, scrTracks)
		}
	}
	return nil
}

// ── daily challenge ─────────────────────────────────────────────

// dailyPick caches the daily challenge for one day (its DailySeed).
type dailyPick struct {
	seed int64
	l    *lesson.Lesson
	i    int
	ok   bool
}

// dailyStep is today's challenge. It is picked once per day and kept, so
// solving steps during the day doesn't move it (see pickDaily).
func (a *App) dailyStep() (*lesson.Lesson, int, bool) {
	seed := a.st.DailySeed()
	if a.daily.l != nil && a.daily.seed == seed {
		return a.daily.l, a.daily.i, a.daily.ok
	}
	l, i, ok := a.savedDaily(seed)
	if !ok {
		if l, i, ok = a.pickDaily(); ok {
			_ = os.MkdirAll(filepath.Dir(dailyFile()), 0o755)
			_ = os.WriteFile(dailyFile(), fmt.Appendf(nil, "%d %s %d\n", seed, l.ID, i), 0o644)
		}
	}
	a.daily = dailyPick{seed: seed, l: l, i: i, ok: ok}
	return l, i, ok
}

// dailyFile keeps the day's pick across restarts: pickDaily hashes over the
// completed steps, so it would move as more get done during the day.
func dailyFile() string { return filepath.Join(sandbox.CacheDir(), "daily") }

func (a *App) savedDaily(seed int64) (*lesson.Lesson, int, bool) {
	b, err := os.ReadFile(dailyFile())
	if err != nil {
		return nil, 0, false
	}
	var s int64
	var id string
	var i int
	if n, _ := fmt.Sscanf(string(b), "%d %s %d", &s, &id, &i); n != 3 || s != seed {
		return nil, 0, false
	}
	l := a.cur.Lesson(id)
	if l == nil || i < 0 || i >= len(l.Steps) {
		return nil, 0, false
	}
	return l, i, true
}

// pickDaily chooses a completed do/type/quiz step by a date-seeded hash, or,
// before anything is completed, the first such step of the next lesson.
func (a *App) pickDaily() (*lesson.Lesson, int, bool) {
	seed := a.st.DailySeed()
	var best *lesson.Lesson
	bi, bh := -1, uint64(0)
	for _, t := range a.cur.Tracks {
		for _, l := range t.Lessons {
			for i := range l.Steps {
				switch l.Steps[i].Kind {
				case "do", "type", "quiz":
				default:
					continue
				}
				if !a.st.StepDone(l.ID, i) {
					continue
				}
				h := fnv.New64a()
				fmt.Fprintf(h, "%d/%s/%d", seed, l.ID, i)
				if v := h.Sum64(); best == nil || v < bh {
					best, bi, bh = l, i, v
				}
			}
		}
	}
	if best != nil {
		return best, bi, true
	}
	l := a.nextLesson()
	if l == nil || len(l.Steps) == 0 {
		return nil, 0, false
	}
	for i := range l.Steps {
		switch l.Steps[i].Kind {
		case "do", "type", "quiz":
			return l, i, true
		}
	}
	return l, 0, true
}

func (a *App) openDaily() tea.Cmd {
	if a.st.DailyDone() {
		a.playCue(sound.CueTick)
		a.flash("daily challenge done · back tomorrow")
		return nil
	}
	l, i, ok := a.dailyStep()
	if !ok {
		a.playCue(sound.CueTick)
		return nil
	}
	a.playCue(sound.CueOpen)
	a.stopHomeAnim()
	a.lessonBack = scrHome
	ls, cmd := newLessonView(a, l, i, false)
	a.ls, a.scr = ls, scrLesson
	return cmd
}

// ── Main Menu view (classic sequential game menu) ───────────────

func (a *App) homeFooterKeys() []string {
	return []string{"↑↓", "move", "enter", "open"}
}

func (a *App) homeView() string {
	a.fx.setKeep()
	s := a.sty
	bodyH := max(0, a.h-2)

	items := a.mainMenuItems()
	cur := a.clampMainMenu(items)

	bw := min(a.w, 118)
	if a.w >= 110 {
		bw = min(a.w-2, 118)
	}
	mascotOn := a.st.Settings.Mascot
	wideMascot := mascotOn && bw >= 92 && bodyH >= mascot.Height()

	// Base menu height without Your Path or padding:
	// items + group div + foot div + foot + 2 borders = len(items)+5.
	// With 2-line Your Path (+3) = len(items)+8; with 1-line (+2) = len(items)+7.
	hasPath := a.nextLesson() != nil
	menuBaseH := len(items) + 5
	menuFullPathH := menuBaseH
	if hasPath {
		menuFullPathH += 3
	}

	logoW := fx.BigWidth("OMALEARN")
	logoMinStage := menuFullPathH
	if wideMascot {
		logoMinStage = max(logoMinStage, mascot.Height()+3)
	} else if mascotOn {
		logoMinStage += 4
	}
	showLogo := bw >= logoW+4 && bodyH >= 8+logoMinStage

	stageMaxH := bodyH
	if showLogo {
		stageMaxH -= 8
	}

	var rows []string
	if showLogo {
		rows = append(a.homeLogo(bw), "")
	}
	var card [4]int // the part of rows the header and footer dock to

	pathLinesFor := func(avail int) int {
		if !hasPath {
			return 0
		}
		if avail >= menuBaseH+3 {
			return 2
		}
		if avail >= menuBaseH+2 {
			return 1
		}
		return 0
	}

	switch {
	case wideMascot:
		gap := 3
		if bw < 104 {
			gap = 2
		}
		mw := min(74, bw-mascot.Width()-gap)
		pl := pathLinesFor(stageMaxH)
		extra := 0
		if pl > 0 {
			extra = pl + 1
		}
		padMenu := stageMaxH >= menuBaseH+extra+2
		menuBox := a.mainMenuBox(mw, items, cur, pl, padMenu)
		card = [4]int{(bw-mascot.Width()-gap-mw)/2 + mascot.Width() + gap, 0, mw}

		greet := strings.TrimSpace(a.greet)
		// Stack DHH's speech bubble above his head when height allows,
		// else put a single-line speech strip cleanly above the whole stage.
		if stageMaxH >= mascot.Height()+3 {
			dhh := a.homeDhhStacked(greet, stageMaxH)
			card[1] = max(0, len(dhh)-len(menuBox)) // the menu stands at his feet
			stage := strings.Split(lipgloss.JoinHorizontal(lipgloss.Bottom, strings.Join(dhh, "\n"), strings.Repeat(" ", gap), strings.Join(menuBox, "\n")), "\n")
			for _, r := range stage {
				rows = append(rows, lipgloss.PlaceHorizontal(bw, lipgloss.Center, r))
			}
		} else {
			art := strings.Split(mascot.HomeRender(a.homePose(), s.pal), "\n")
			if greet != "" && stageMaxH >= max(len(art), len(menuBox))+1 {
				line := s.faint.Render("DHH: ") + s.text.Render(fitText(mascot.Clean(greet), max(1, bw-7)))
				rows = append(rows, lipgloss.PlaceHorizontal(bw, lipgloss.Center, line))
			}
			stage := strings.Split(lipgloss.JoinHorizontal(lipgloss.Bottom, strings.Join(art, "\n"), strings.Repeat(" ", gap), strings.Join(menuBox, "\n")), "\n")
			for _, r := range stage {
				rows = append(rows, lipgloss.PlaceHorizontal(bw, lipgloss.Center, r))
			}
		}

	default:
		mw := min(bw, 76)
		card = [4]int{(bw - mw) / 2, 0, mw}
		greet := strings.TrimSpace(a.greet)
		if mascotOn && greet != "" {
			if stageMaxH >= 4+menuFullPathH {
				// Compact DHH face chip beside his 1-2 line speech bubble (e.g. 80×24).
				maxLines := 1
				if stageMaxH >= 5+menuFullPathH {
					maxLines = 2
				}
				bub := a.homeCompactBubble(mw, greet, maxLines)
				for _, r := range bub {
					rows = append(rows, lipgloss.PlaceHorizontal(bw, lipgloss.Center, r))
				}
				if stageMaxH >= len(bub)+1+menuFullPathH {
					rows = append(rows, "")
				}
			} else if stageMaxH >= 1+menuBaseH {
				// Single-line compact greeting above the menu (e.g. 60×18).
				chip := mascot.HomeFace(a.homePose(), s.pal)
				tail := lipgloss.NewStyle().Foreground(mascot.TailColor(s.pal)).Bold(true).Render("◂")
				gText := fitText(mascot.Clean(greet), max(1, mw-9))
				line := chip + " " + tail + " " + s.text.Render(gText)
				rows = append(rows, lipgloss.PlaceHorizontal(bw, lipgloss.Center, exact(line, mw)))
			}
		}
		remH := stageMaxH - len(rows)
		pl := pathLinesFor(remH)
		extra := 0
		if pl > 0 {
			extra = pl + 1
		}
		padMenu := remH >= menuBaseH+extra+2
		menuBox := a.mainMenuBox(mw, items, cur, pl, padMenu)
		for _, r := range menuBox {
			rows = append(rows, lipgloss.PlaceHorizontal(bw, lipgloss.Center, r))
		}
	}

	for i := range rows {
		rows[i] = exact(rows[i], bw)
	}
	crumb := s.faint.Render(subtitle)
	if showLogo {
		crumb = "" // the logo is the header
	}
	card[3] = len(rows) - card[1]
	f, _, _ := a.centred(rows, card, crumb, a.homeFooterKeys()...)
	return f
}

// homeDhhStacked draws DHH's 28×14 subtly animated portrait with his speech
// bubble stacked directly above his head, fitting inside maxH rows.
func (a *App) homeDhhStacked(greet string, maxH int) []string {
	s := a.sty
	art := strings.Split(mascot.HomeRender(a.homePose(), s.pal), "\n")
	w := mascot.Width()
	if greet == "" || maxH < mascot.Height()+3 {
		return art
	}
	maxTextLines := min(4, maxH-mascot.Height()-2)
	if maxTextLines <= 0 {
		return art
	}
	ls := wrapGreet(greet, w-4, maxTextLines)
	b := lipgloss.NewStyle().Foreground(s.rail)
	tSt := lipgloss.NewStyle().Foreground(mascot.TailColor(s.pal)).Bold(true)
	out := []string{edge(b, w, "╭", "╮", "", "")}
	for _, g := range ls {
		out = append(out, b.Render("│")+" "+exact(s.text.Render(g), w-4)+" "+b.Render("│"))
	}
	tailAt := w/2 - 1
	bot := b.Render("╰"+strings.Repeat("─", tailAt)) + tSt.Render("▾") + b.Render(strings.Repeat("─", max(0, w-tailAt-3))+"╯")
	out = append(out, bot)
	return append(out, art...)
}

// homeCompactBubble draws DHH's 5-cell animated face chip beside a 1-2 line
// speech bubble, totaling exactly w cells wide.
func (a *App) homeCompactBubble(w int, greet string, maxLines int) []string {
	s := a.sty
	bw := max(10, w-7)
	ls := wrapGreet(greet, bw-4, maxLines)
	b := lipgloss.NewStyle().Foreground(s.rail)
	box := []string{edge(b, bw, "╭", "╮", "", "")}
	for _, g := range ls {
		box = append(box, b.Render("│")+" "+exact(s.text.Render(g), bw-4)+" "+b.Render("│"))
	}
	box = append(box, edge(b, bw, "╰", "╯", "", ""))

	chip := mascot.HomeFace(a.homePose(), s.pal)
	tail := lipgloss.NewStyle().Foreground(mascot.TailColor(s.pal)).Bold(true).Render("◂")
	out := make([]string, len(box))
	for i, row := range box {
		pre := strings.Repeat(" ", 7)
		if i == 1 {
			pre = chip + " " + tail
		}
		out[i] = pre + row
	}
	return out
}

func (a *App) mainMenuEntry(id mainMenuID, metaRoom, descRoom int) (label, meta string, metaStyle lipgloss.Style, desc string) {
	s := a.sty
	nl := a.nextLesson()
	metaStyle = s.faint

	switch id {
	case mmLearn:
		label = "Learn"
		if nl == nil {
			return label, "", metaStyle, "Browse tracks and start a lesson"
		}
		num := lessonIndex(nl) + 1
		var cands []string
		switch {
		case a.isResumable(nl):
			step := a.nextStepIndex(nl) + 1
			desc = "Continue, start fresh, or switch tracks"
			cands = append(cands,
				fmt.Sprintf("%02d %s · step %d/%d", num, nl.Title, step, len(nl.Steps)),
				fmt.Sprintf("step %d/%d · %s", step, len(nl.Steps), nl.Title),
				fmt.Sprintf("step %d/%d", step, len(nl.Steps)),
			)
			metaStyle = s.warn
		case a.st.Finished[nl.ID] != "":
			desc = "All lessons complete · replay or explore any track"
			cands = append(cands, fmt.Sprintf("all %d lessons complete", a.dims.totalLessons), "all done")
			metaStyle = s.ok
		default:
			desc = firstFit([]string{
				"Pick up your path, restart, or browse all tracks",
				"Continue, restart or browse tracks",
			}, descRoom)
			if desc == "" {
				desc = "Continue, restart or browse tracks"
			}
			cands = append(cands,
				fmt.Sprintf("%02d %s", num, nl.Title),
				nl.Title,
			)
		}
		meta = firstFit(cands, metaRoom)
		if meta == "" && metaRoom >= 8 {
			meta = fitText(nl.Title, metaRoom)
		}

	case mmDaily:
		label = "Daily challenge"
		if a.st.DailyDone() {
			meta = "✓ done today"
			if lipgloss.Width(meta) > metaRoom {
				meta = "✓ done"
			}
			metaStyle = s.ok
			desc = "Daily challenge complete · back tomorrow"
		} else {
			meta = "1 step"
			metaStyle = s.title
			desc = "One sharp step to keep your streak alive"
			if dl, di, ok := a.dailyStep(); ok && dl != nil && di >= 0 && di < len(dl.Steps) {
				badge := kindBadge[dl.Steps[di].Kind]
				if badge == "" {
					badge = strings.ToUpper(dl.Steps[di].Kind)
				}
				var cands []string
				if dl.Track != nil && dl.Track.Title != "" {
					cands = append(cands, badge+" · "+dl.Track.Title)
				}
				cands = append(cands, "1 step")
				if m := firstFit(cands, metaRoom); m != "" {
					meta = m
				}
				desc = dl.Title + " — one sharp step to keep your streak alive"
			}
		}

	case mmReview:
		label = "Review"
		if due := len(a.dueCards()); due > 0 {
			meta = fmt.Sprintf("%d due", due)
			metaStyle = s.info
			desc = fmt.Sprintf("%s ready for spaced repetition", plural(due, "card"))
		} else {
			meta = "all caught up"
			desc = "Spaced repetition cards to lock commands into memory"
		}

	case mmArcade:
		label = "Arcade"
		meta = plural(len(arcade.Games()), "mini-game")
		desc = "Typing, man-page quiz, pipelines, and process drills"

	case mmCheats:
		label = "Cheat sheet"
		meta = fmt.Sprintf("%d commands", len(a.cur.AllCmds()))
		desc = "Fuzzy-search every Linux and Omarchy command"

	case mmOptions:
		label = "Options"
		meta = "Sound: " + onOff(a.st.Settings.Sound)
		desc = "Intro, effects, DHH mascot, and sound effects"

	case mmQuit:
		label = "Quit"
		desc = "Save progress and exit omalearn"
	}
	return label, meta, metaStyle, desc
}

func firstFit(cands []string, room int) string {
	for _, c := range cands {
		if lipgloss.Width(c) <= room {
			return c
		}
	}
	return ""
}

// yourPathRows renders 1 or 2 compact spatial-context lines showing which
// track and lesson the learner is currently on inside the curriculum.
func (a *App) yourPathRows(iw, maxLines int) []boxRow {
	nl := a.nextLesson()
	if nl == nil || nl.Track == nil || maxLines <= 0 {
		return nil
	}
	s := a.sty
	t := nl.Track
	ti := 1
	for i, x := range a.cur.Tracks {
		if x == t {
			ti = i + 1
			break
		}
	}
	done, total := a.trackDone(t), len(t.Lessons)
	frac := 0.0
	if total > 0 {
		frac = float64(done) / float64(total)
	}
	barCol := s.accent
	if total > 0 && done >= total {
		barCol = s.green
	}

	cnt := fmt.Sprintf("%d/%d", done, total)
	right := s.meter(6, frac, barCol) + " " + s.faint.Render(cnt)
	if iw < 44 {
		right = s.faint.Render(cnt)
	}
	rw := lipgloss.Width(right)
	trackPos := fmt.Sprintf("Track %d/%d", ti, len(a.cur.Tracks))
	leftFull := fmt.Sprintf("%s  %s · %s", xansi.Strip(t.Icon), t.Title, trackPos)
	leftMed := fmt.Sprintf("%s %s · %d/%d", xansi.Strip(t.Icon), t.Title, ti, len(a.cur.Tracks))
	leftRoom := max(1, iw-rw-2)
	leftText := firstFit([]string{leftFull, leftMed}, leftRoom)
	if leftText == "" {
		icon := xansi.Strip(t.Icon)
		leftText = icon + " " + fitText(t.Title, max(1, leftRoom-lipgloss.Width(icon)-1))
	}
	// Highlight track name, keep "· Track N/M" faint when present.
	left := s.bold.Render(leftText)
	if head, tail, ok := strings.Cut(leftText, " · "); ok {
		left = s.bold.Render(head) + s.faint.Render(" · "+tail)
	}
	gap := max(1, iw-lipgloss.Width(left)-rw)
	out := []boxRow{{text: left + strings.Repeat(" ", gap) + right}}
	if maxLines < 2 {
		return out
	}

	// Second line: lessons along the active track (✓ done, ◐ in-progress, ▸ current, ○ upcoming).
	var pills []string
	used := 0
	for i, l := range t.Lessons {
		c := a.st.Count(l.ID)
		finished := a.st.Finished[l.ID] != ""
		isCur := l == nl
		var glyph string
		var st lipgloss.Style
		switch {
		case finished:
			glyph, st = s.ok.Render("✓"), s.faint
		case isCur && c > 0:
			glyph, st = s.warn.Render("◐"), s.bold
		case isCur:
			glyph, st = s.title.Render("▸"), s.bold
		case c > 0:
			glyph, st = s.warn.Render("◐"), s.text
		default:
			glyph, st = s.faint.Render("○"), s.faint
		}
		var item string
		if isCur {
			stepTag := ""
			if c > 0 && !finished {
				stepTag = fmt.Sprintf(" (%d/%d)", c, len(l.Steps))
			}
			// Give the active lesson its title (truncated nicely if needed).
			budget := max(12, iw-used-(len(t.Lessons)-1)*6)
			label := fmt.Sprintf("%02d %s%s", i+1, l.Title, stepTag)
			if lipgloss.Width(label) > budget {
				label = fitText(fmt.Sprintf("%02d %s", i+1, l.Title), max(6, budget-lipgloss.Width(stepTag))) + stepTag
			}
			item = glyph + " " + st.Render(label)
		} else {
			item = glyph + " " + st.Render(fmt.Sprintf("%02d", i+1))
		}
		sep := 0
		if len(pills) > 0 {
			sep = 2
		}
		pw := lipgloss.Width(item)
		if used+sep+pw > iw {
			if len(pills) == 0 {
				pills = append(pills, xansi.Truncate(item, iw, "…"))
			}
			break
		}
		pills = append(pills, item)
		used += sep + pw
	}
	out = append(out, boxRow{text: strings.Join(pills, "  ")})
	return out
}

// mainMenuBox draws the vertical sequential Main Menu box with Your Path context.
func (a *App) mainMenuBox(w int, items []mainMenuID, cur, pathLines int, pad bool) []string {
	s := a.sty
	iw := w - 4
	accentCursor := lipgloss.NewStyle().Foreground(s.accent).Bold(true).Render("▌")

	var rows []boxRow
	if pr := a.yourPathRows(iw, pathLines); len(pr) > 0 {
		rows = append(rows, pr...)
		rows = append(rows, boxRow{div: true})
	}
	if pad {
		rows = append(rows, boxRow{})
	}
	selDesc := ""
	selID := items[cur]
	ctaLbl := "Open"
	switch selID {
	case mmLearn:
		ctaLbl = "Learn"
	case mmQuit:
		ctaLbl = "Quit"
	}
	btn := s.button("enter", ctaLbl)
	btnW := lipgloss.Width(btn)
	descRoom := max(0, iw-btnW-2)

	labelCol := 18 // "▸ Daily challenge "
	metaRoom := max(0, iw-labelCol-2)

	for i, id := range items {
		if id == mmCheats {
			rows = append(rows, boxRow{div: true})
		}
		lbl, meta, metaSt, desc := a.mainMenuEntry(id, metaRoom, descRoom)
		isCur := i == cur
		if isCur {
			selDesc = desc
		}
		prefix := "  "
		if isCur {
			prefix = "▸ "
		}
		leftPlain := fit(prefix+lbl, min(labelCol, iw))
		var left string
		if isCur {
			left = s.selRow.Bold(true).Render(leftPlain)
		} else {
			left = s.text.Render(leftPlain)
		}
		line := left
		if meta != "" && metaRoom > 0 {
			m := fitText(meta, metaRoom)
			gap := max(1, iw-lipgloss.Width(left)-lipgloss.Width(m))
			if isCur {
				line = left + s.selRow.Render(strings.Repeat(" ", gap)+m)
			} else {
				line = left + strings.Repeat(" ", gap) + metaSt.Render(m)
			}
		} else if isCur {
			if padW := iw - lipgloss.Width(left); padW > 0 {
				line = left + s.selRow.Render(strings.Repeat(" ", padW))
			}
		}
		gutter := ""
		if isCur {
			gutter = accentCursor
		}
		rows = append(rows, boxRow{text: line, mark: gutter})
	}
	if pad {
		rows = append(rows, boxRow{})
	}

	footLeft := ""
	if descRoom >= 12 && selDesc != "" {
		footLeft = s.faint.Render(fitText(selDesc, descRoom))
	}
	footGap := max(1, iw-lipgloss.Width(footLeft)-btnW)
	foot := footLeft + strings.Repeat(" ", footGap) + btn
	if lipgloss.Width(foot) > iw {
		foot = lipgloss.PlaceHorizontal(iw, lipgloss.Right, btn)
	}

	rows = append(rows, boxRow{div: true}, boxRow{text: foot})

	return s.box(w, s.title.Render("Main Menu"), "", rows, "", s.accent)
}

// ── hero logo band ──────────────────────────────────────────────

func (a *App) homeLogoArt() []string {
	pc := fx.PaletteColors(a.sty.rpal)
	logo := fx.BigText("OMALEARN")
	lw := fx.BigWidth("OMALEARN")
	var art string
	if t := a.shimmerT(); t >= 0 {
		g := fx.GradientFunc(lw, len(logo), pc.Accent, pc.Magenta)
		cv := fx.NewCanvas(lw, len(logo))
		cv.Paint(0, 0, logo, fx.ShimmerFunc(lw, len(logo), g, pc.Fg, t), false)
		art = cv.String()
	} else {
		art = fx.Gradient(logo, pc.Accent, pc.Magenta)
	}
	out := strings.Split(art, "\n")
	for i := range out {
		out[i] = exact(out[i], lw)
	}
	return out
}

// homeSlogan renders the tagline under the hero logo.
func (a *App) homeSlogan() string {
	return a.sty.faint.Render(subtitle)
}

func (a *App) homeLogo(w int) []string {
	art := a.homeLogoArt()
	out := make([]string, 0, len(art)+1)
	for _, row := range art {
		out = append(out, lipgloss.PlaceHorizontal(w, lipgloss.Center, row))
	}
	out = append(out, lipgloss.PlaceHorizontal(w, lipgloss.Center, a.homeSlogan()))
	return out
}

func wrapGreet(text string, iw, maxL int) []string {
	if text == "" || iw <= 0 || maxL <= 0 {
		return nil
	}
	ls := strings.Split(wrap(mascot.Clean(text), iw), "\n")
	if len(ls) > maxL {
		rem := strings.Join(ls[maxL-1:], " ")
		ls = append(ls[:maxL-1], fitText(rem, iw))
	}
	return ls
}

func lessonIndex(l *lesson.Lesson) int {
	if l == nil || l.Track == nil {
		return 0
	}
	for i, x := range l.Track.Lessons {
		if x == l {
			return i
		}
	}
	return 0
}

// ── Tracks & Lessons browser view (scrTracks) ───────────────────

func (a *App) tracksFooterKeys() []string {
	if len(a.cur.Tracks) == 0 {
		return []string{"esc", "menu"}
	}
	if a.launchModal {
		return []string{"↑↓", "choose", "enter", "launch", "esc", "back"}
	}
	if a.focusL {
		t := a.curTrack()
		if len(t.Lessons) > 0 && a.isResumable(t.Lessons[a.clampLsn(t)]) {
			return []string{"↑↓", "move", "enter", "open", "shift+enter", "start fresh", "←/esc", "tracks"}
		}
		return []string{"↑↓", "move", "enter", "open", "←/esc", "tracks"}
	}
	return []string{"↑↓", "move", "enter", "lessons", "←/esc", "menu"}
}

func (a *App) tracksView() string {
	a.fx.setKeep()
	s := a.sty
	bodyH := max(0, a.h-2)
	if len(a.cur.Tracks) == 0 {
		f, _, _ := a.centred([]string{exact(" "+s.faint.Render("No tracks loaded."), 40)}, [4]int{0, 0, 40, 1}, s.faint.Render("Tracks"), a.tracksFooterKeys()...)
		return f
	}

	single := a.w < 80
	bw := min(a.w, 126)
	if a.w >= 110 {
		bw = min(a.w-2, 126)
	}
	ph := min(20, bodyH)

	var rows []string
	if single {
		if a.focusL {
			rows = a.trackDetail(bw, ph, true)
		} else {
			rows = a.tracksPanel(bw, ph, true)
		}
	} else {
		gap := 1
		if bw >= 108 {
			gap = 2
		}
		tw := min(46, max(36, bw*41/100))
		dw := bw - gap - tw
		left := strings.Join(a.tracksPanel(tw, ph, false), "\n")
		right := strings.Join(a.trackDetail(dw, ph, false), "\n")
		rows = strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, left, strings.Repeat(" ", gap), right), "\n")
	}

	for i := range rows {
		rows[i] = exact(rows[i], bw)
	}
	crumb := s.faint.Render("Tracks")
	if a.focusL {
		t := a.curTrack()
		crumb = s.faint.Render("Tracks › ") + s.bold.Render(xansi.Strip(t.Title))
	}
	f, _, _ := a.centred(rows, [4]int{0, 0, bw, len(rows)}, crumb, a.tracksFooterKeys()...)
	return f
}

func (a *App) nextTrackIdx() int {
	nl := a.nextLesson()
	if nl == nil || nl.Track == nil {
		return -1
	}
	for i, t := range a.cur.Tracks {
		if t == nl.Track {
			return i
		}
	}
	return -1
}

func (a *App) trackCols(iw int, single bool) (nameW, barW int, tier bool) {
	cntW := a.dims.cnt
	if single {
		barW = 6
		fixed := 2 + a.dims.levelW + 1 + barW + 1 + cntW
		return max(10, iw-fixed), barW, false
	}
	nameMax := max(16, a.dims.name)
	rest := iw - nameMax - 1 - cntW
	if rest >= 5 {
		barW = min(6, rest-1)
		rest -= barW + 1
	}
	if rest >= 3 {
		tier = true
		rest -= 3
	}
	return max(10, nameMax+rest), barW, tier
}

func (a *App) trackRow(i, iw int, single bool, nextIdx int) boxRow {
	s := a.sty
	t := a.cur.Tracks[i]
	done, total := a.trackDone(t), len(t.Lessons)
	frac := 0.0
	if total > 0 {
		frac = float64(done) / float64(total)
	}
	nameW, barW, tier := a.trackCols(iw, single)

	mark := ""
	if i == a.track {
		if !a.focusL {
			mark = lipgloss.NewStyle().Foreground(s.accent).Bold(true).Render("▌")
		} else {
			mark = lipgloss.NewStyle().Foreground(s.accent).Render("▎")
		}
	}

	nameText := fit(xansi.Strip(t.Icon)+"  "+t.Title, nameW)
	var name string
	switch {
	case i == a.track && !a.focusL:
		name = s.selRow.Render(nameText)
	case i == a.track:
		name = s.title.Render(nameText)
	case i == nextIdx:
		name = s.bold.Render(nameText)
	default:
		name = s.text.Render(nameText)
	}

	var b strings.Builder
	b.WriteString(name)
	if single {
		b.WriteString("  ")
		b.WriteString(s.faint.Render(fit(t.Level, a.dims.levelW)))
	}
	if tier {
		glyph := "▃ "
		if strings.EqualFold(t.Level, "intermediate") || strings.EqualFold(t.Level, "advanced") {
			glyph = "▃▆"
		}
		b.WriteString(" ")
		b.WriteString(s.faint.Render(glyph))
	}
	if barW > 0 {
		col := s.accent
		if total > 0 && done >= total {
			col = s.green
		}
		b.WriteString(" ")
		b.WriteString(s.meter(barW, frac, col))
	}

	cnt := fmt.Sprintf("%*s", a.dims.cnt, fmt.Sprintf("%d/%d", done, total))
	cs := s.faint
	switch {
	case total > 0 && done >= total:
		cs = s.ok
	case done > 0:
		cs = s.text
	}
	b.WriteString(" ")
	b.WriteString(cs.Render(cnt))

	return boxRow{text: b.String(), mark: mark}
}

func (a *App) tracksPanel(w, h int, single bool) []string {
	s := a.sty
	iw, inner := w-4, max(0, h-2)
	nextIdx := a.nextTrackIdx()

	all := make([]boxRow, len(a.cur.Tracks))
	for i := range a.cur.Tracks {
		all[i] = a.trackRow(i, iw, single, nextIdx)
	}

	hasFoot := inner >= 15
	listCap := inner
	if hasFoot {
		listCap -= 2
	}

	overflow := ""
	rows := all
	if len(rows) > listCap && listCap > 0 {
		top := min(max(0, a.track-listCap/2), len(rows)-listCap)
		rows = rows[top : top+listCap]
		if rem := len(all) - (top + listCap); rem > 0 {
			overflow = s.faint.Render(fmt.Sprintf("↓ %d more", rem))
		} else if top > 0 {
			overflow = s.faint.Render(fmt.Sprintf("↑ %d more", top))
		}
	}

	var body []boxRow
	if inner >= 17 && len(rows)+1 <= listCap {
		body = append(body, boxRow{})
	}
	body = append(body, rows...)
	for len(body) < listCap {
		body = append(body, boxRow{})
	}

	if hasFoot {
		ndone := 0
		for _, t := range a.cur.Tracks {
			if len(t.Lessons) > 0 && a.trackDone(t) >= len(t.Lessons) {
				ndone++
			}
		}
		right := s.faint.Render(fmt.Sprintf("%d/%d tracks", ndone, len(a.cur.Tracks)))
		rw := lipgloss.Width(right)
		seg := s.segBar(max(0, iw-rw-1), len(a.cur.Tracks), -1, func(i int) bool {
			t := a.cur.Tracks[i]
			return len(t.Lessons) > 0 && a.trackDone(t) >= len(t.Lessons)
		})
		gap := max(1, iw-lipgloss.Width(seg)-rw)
		body = append(body,
			boxRow{div: true, text: overflow},
			boxRow{text: seg + strings.Repeat(" ", gap) + right},
		)
	}

	td, tl := a.courseProgress()
	txt := fmt.Sprintf("%d/%d", td, tl)
	if single {
		txt += " lessons"
	}
	label := s.faint.Render(txt)

	bottom := ""
	if single {
		bottom = s.faint.Render("← menu · ") + s.key.Render("enter") + s.faint.Render(" lessons →")
	} else if !hasFoot && overflow != "" {
		bottom = overflow
	} else if !a.focusL {
		bottom = s.faint.Render("← main menu")
	}

	borderCol := s.subtle
	title := s.faint.Render("Tracks")
	if !a.focusL {
		borderCol = s.accent
		title = s.title.Render("Tracks")
	}
	return s.box(w, title, label, body, bottom, borderCol)
}

// ── Track detail (Lessons) panel ────────────────────────────────

func (a *App) lessonCols(iw int) (numW, barW, titleW int) {
	lcntW := a.dims.lcnt
	titleMax := max(16, a.dims.title)
	if iw-(2+4+1+lcntW) >= titleMax {
		numW = 4
	}
	fixed := 2 + numW + 1 + lcntW
	barW = min(6, iw-fixed-titleMax-1)
	if barW < 4 {
		barW = 0
	}
	extra := 0
	if barW > 0 {
		extra = barW + 1
	}
	titleW = max(8, iw-fixed-extra)
	return numW, barW, titleW
}

func (a *App) homeButton(t *lesson.Track, iw int) string {
	s := a.sty
	if !a.focusL {
		if iw >= 52 {
			return s.button("enter", "Pick a lesson")
		}
		return s.button("enter", "Lessons")
	}
	lsn := a.clampLsn(t)
	l := t.Lessons[lsn]
	verb := "Start"
	switch {
	case a.st.Finished[l.ID] != "":
		verb = "Revisit"
	case a.isResumable(l):
		verb = "Continue"
	}
	if iw >= 52 {
		return s.button("enter", fmt.Sprintf("%s lesson %02d", verb, lsn+1))
	}
	return s.button("enter", verb)
}

// launchDetail renders the inline Continue / Start fresh choice inside the
// right-hand Learning Path panel, showing exact step progress and next step
// context before launching an in-progress lesson.
func (a *App) launchDetail(w, h int) []string {
	s := a.sty
	t := a.curTrack()
	lsn := a.clampLsn(t)
	l := t.Lessons[lsn]
	iw, inner := w-4, max(0, h-2)

	nextIdx := a.nextStepIndex(l)
	doneSteps := a.st.Count(l.ID)
	totalSteps := len(l.Steps)
	title := s.title.Render(fmt.Sprintf("%02d  %s", lsn+1, l.Title))
	label := s.warn.Render(fmt.Sprintf("%d/%d steps", doneSteps, totalSteps))

	var body []boxRow
	icon := xansi.Strip(t.Icon)
	trackTail := fmt.Sprintf("%s · Track %d of %d", t.Title, a.track+1, len(a.cur.Tracks))
	trackLine := icon + "  " + trackTail
	if lipgloss.Width(trackLine) > iw {
		trackLine = icon + "  " + fitText(trackTail, max(1, iw-lipgloss.Width(icon)-2))
	}
	body = append(body, boxRow{text: s.faint.Render(trackLine)})
	if l.Summary != "" {
		body = append(body, boxRow{text: s.text.Render(fitText(l.Summary, iw))})
	}
	if inner >= 12 {
		body = append(body, boxRow{})
	}
	barLab := fmt.Sprintf("%d of %d done", doneSteps, totalSteps)
	barW := iw - lipgloss.Width(barLab) - 2
	if barW >= 8 {
		seg := s.segBar(barW, totalSteps, -1, func(i int) bool { return a.st.StepDone(l.ID, i) })
		gap := max(1, iw-lipgloss.Width(seg)-lipgloss.Width(barLab))
		body = append(body, boxRow{text: seg + strings.Repeat(" ", gap) + s.faint.Render(barLab)})
	} else {
		body = append(body, boxRow{text: s.faint.Render(barLab)})
	}
	if nextIdx < totalSteps {
		prev := firstLine(l.Steps[nextIdx].Prompt)
		afterRows := 3
		if inner >= 13 {
			afterRows = 5
		}
		freeRows := max(0, inner-2) - (len(body) + 1 + afterRows)
		pw := max(1, iw-6)
		if freeRows >= 3 && lipgloss.Width(prev) > pw {
			wl := strings.Split(wrap(prev, pw), "\n")
			if len(wl) > 2 {
				wl = []string{wl[0], fitText(strings.Join(wl[1:], " "), pw)}
			}
			body = append(body, boxRow{text: s.faint.Render("Next: ") + s.text.Render(wl[0])})
			if len(wl) > 1 {
				body = append(body, boxRow{text: "      " + s.text.Render(wl[1])})
			}
		} else {
			body = append(body, boxRow{text: s.faint.Render("Next: ") + s.text.Render(fitText(prev, pw))})
		}
	}
	body = append(body, boxRow{})

	accentCursor := lipgloss.NewStyle().Foreground(s.accent).Bold(true).Render("▌")
	choiceRow := func(idx int, label, sub string) {
		isCur := a.launchSel == idx
		prefix := "  "
		mark := ""
		if isCur {
			prefix = "▸ "
			mark = accentCursor
		}
		main := s.text.Render(fit(prefix+label, iw))
		if isCur {
			main = s.selRow.Bold(true).Render(fit(prefix+label, iw))
		}
		body = append(body, boxRow{text: main, mark: mark})
		if sub != "" && inner >= 13 {
			body = append(body, boxRow{text: "  " + s.faint.Render(fitText(sub, max(1, iw-2))), mark: mark})
		}
	}
	choiceRow(0, fmt.Sprintf("Continue from step %d of %d", nextIdx+1, totalSteps), "Pick up right where you left off")
	choiceRow(1, "Start fresh from step 1", "Clean sandbox · completed checkmarks stay safe")

	L := max(0, inner-2)
	if len(body) > L {
		body = body[:L]
	}
	for len(body) < L {
		body = append(body, boxRow{})
	}
	cta := "Continue"
	if a.launchSel == 1 {
		cta = "Start fresh"
	}
	btn := s.button("enter", cta)
	backHint := s.faint.Render("esc back to lessons")
	if lipgloss.Width(backHint)+2+lipgloss.Width(btn) > iw {
		backHint = ""
	}
	footGap := max(1, iw-lipgloss.Width(backHint)-lipgloss.Width(btn))
	foot := backHint + strings.Repeat(" ", footGap) + btn
	if inner >= 2 {
		body = append(body, boxRow{div: true}, boxRow{text: foot})
	}
	return s.box(w, title, label, body, s.faint.Render("← lessons"), s.accent)
}

// cmdChips formats commands on a single line within room cells, appending "+N"
// if additional commands don't fit.
func cmdChips(s styles, cmds []lesson.Cmd, room int, prefix string) string {
	if room <= 0 || len(cmds) == 0 {
		return ""
	}
	var out strings.Builder
	used := 0
	if prefix != "" {
		pw := lipgloss.Width(prefix)
		if pw+4 <= room {
			out.WriteString(s.faint.Render(prefix))
			used = pw
		}
	}
	shown := 0
	for k, c := range cmds {
		chip := s.code.Render(" " + c.Name + " ")
		cw := lipgloss.Width(chip)
		sep := 0
		if shown > 0 {
			sep = 1
		}
		more := len(cmds) - k - 1
		tailW := 0
		if more > 0 {
			tailW = 1 + len(fmt.Sprintf("+%d", more))
		}
		if used+sep+cw+tailW > room {
			rem := len(cmds) - k
			tag := fmt.Sprintf("+%d", rem)
			tsep := 0
			if shown > 0 {
				tsep = 1
			}
			if used+tsep+len(tag) <= room {
				if tsep > 0 {
					out.WriteByte(' ')
				}
				out.WriteString(s.faint.Render(tag))
			}
			return out.String()
		}
		if sep > 0 {
			out.WriteByte(' ')
		}
		out.WriteString(chip)
		used += sep + cw
		shown++
	}
	return out.String()
}

func (a *App) trackDetail(w, h int, single bool) []string {
	s := a.sty
	t := a.curTrack()
	if a.launchModal && len(t.Lessons) > 0 {
		return a.launchDetail(w, h)
	}
	iw, inner := w-4, max(0, h-2)
	done, total := a.trackDone(t), len(t.Lessons)
	frac := 0.0
	if total > 0 {
		frac = float64(done) / float64(total)
	}

	cntText := fmt.Sprintf("%d/%d", done, total)
	cntSt := s.faint
	switch {
	case total > 0 && done >= total:
		cntSt = s.ok
	case done > 0:
		cntSt = s.text
	}
	cntRendered := cntSt.Render(cntText)
	barCol := s.accent
	if total > 0 && done >= total {
		barCol = s.green
	}

	var label string
	switch {
	case w >= a.dims.labelFull:
		label = s.pill.Render(t.Level) + " " + s.meter(6, frac, barCol) + " " + cntRendered
	case w >= a.dims.labelPill:
		label = s.pill.Render(t.Level) + " " + cntRendered
	default:
		label = cntRendered
	}

	borderCol := s.subtle
	title := s.bold.Render(xansi.Strip(t.Icon) + "  " + t.Title)
	if a.focusL {
		borderCol = s.accent
		title = s.title.Render(xansi.Strip(t.Icon) + "  " + t.Title)
	}
	bottom := ""
	if single || a.focusL {
		bottom = s.faint.Render("← tracks")
	}

	if total == 0 {
		body := make([]boxRow, inner)
		if inner > 0 {
			body[0] = boxRow{text: s.faint.Render("No lessons yet.")}
		}
		return s.box(w, title, label, body, bottom, borderCol)
	}

	var head []boxRow
	for _, bl := range strings.Split(wrap(t.Blurb, iw), "\n") {
		if bl != "" {
			head = append(head, boxRow{text: s.faint.Render(bl)})
		}
	}
	if w < a.dims.labelPill {
		head = append(head, boxRow{text: s.pill.Render(t.Level) + " " + s.faint.Render(plural(total, "lesson"))})
	}

	L := max(0, inner-2)
	blank, spaced, per := false, false, 2
	switch {
	case len(head)+1+3*total-1 <= L:
		blank, spaced = true, true
	case len(head)+1+2*total <= L:
		blank = true
	default:
		for len(head)+2*total > L && len(head) > 0 {
			head = head[1:]
		}
		if 2*total > L {
			per = 1
		}
	}

	numW, barW, titleW := a.lessonCols(iw)
	target := a.trackTarget(t)
	curLsn := a.clampLsn(t)
	accentCursor := lipgloss.NewStyle().Foreground(s.accent).Bold(true).Render("▌")

	var rows []boxRow
	for i, ls := range t.Lessons {
		steps := len(ls.Steps)
		c := a.st.Count(ls.ID)
		finished := a.st.Finished[ls.ID] != ""
		isCur := a.focusL && i == curLsn

		var mark string
		switch {
		case finished:
			mark = s.ok.Render("✓")
		case c > 0:
			mark = s.warn.Render("◐")
		case i == target:
			mark = s.title.Render("▸")
		default:
			mark = s.faint.Render("○")
		}

		gutter := ""
		if isCur {
			gutter = accentCursor
		}

		numPlain := ""
		if numW > 0 {
			numPlain = fmt.Sprintf("%02d  ", i+1)
		}
		titleFit := fit(ls.Title, titleW)
		var nameSpan string
		switch {
		case isCur:
			nameSpan = s.selRow.Render(numPlain + titleFit)
		case c > 0 || i == target:
			nameSpan = s.faint.Render(numPlain) + s.bold.Render(titleFit)
		default:
			nameSpan = s.faint.Render(numPlain) + s.text.Render(titleFit)
		}

		var b strings.Builder
		b.WriteString(mark)
		b.WriteByte(' ')
		b.WriteString(nameSpan)
		if barW > 0 {
			sf := 0.0
			if steps > 0 {
				sf = float64(c) / float64(steps)
			}
			mcol := s.accent
			if finished {
				mcol = s.green
			}
			b.WriteByte(' ')
			b.WriteString(s.meter(barW, sf, mcol))
		}
		meta := fmt.Sprintf("%*s", a.dims.lcnt, fmt.Sprintf("%d/%d", c, steps))
		ms := s.faint
		switch {
		case finished:
			ms = s.ok
		case c > 0 || i == target:
			ms = s.text
		}
		b.WriteByte(' ')
		b.WriteString(ms.Render(meta))

		rows = append(rows, boxRow{text: b.String(), mark: gutter})
		if per == 2 {
			indent := strings.Repeat(" ", 2+numW)
			sumSt := s.faint
			if isCur {
				sumSt = s.text
			}
			sum := fitText(ls.Summary, max(1, iw-2-numW))
			rows = append(rows, boxRow{text: indent + sumSt.Render(sum), mark: gutter})
		}
		if spaced && i < total-1 {
			rows = append(rows, boxRow{})
		}
	}

	var body []boxRow
	body = append(body, head...)
	if blank {
		body = append(body, boxRow{})
	}
	room := max(0, L-len(body))
	overflow := ""
	if len(rows) > room && room > 0 {
		stepH := per
		if spaced {
			stepH++
		}
		selRow := target * stepH
		if a.focusL {
			selRow = curLsn * stepH
		}
		top := min(max(0, selRow-room/2), len(rows)-room)
		rows = rows[top : top+room]
		if rem := len(t.Lessons) - (top+room+stepH-1)/stepH; rem > 0 {
			overflow = s.faint.Render(fmt.Sprintf("↓ %d more", rem))
		}
	}
	body = append(body, rows...)

	fill := L - len(body)
	if fill >= 2 {
		body = append([]boxRow{{}}, body...)
		fill--
	}
	for i := 0; i < fill; i++ {
		body = append(body, boxRow{})
	}

	sel := target
	if a.focusL {
		sel = curLsn
	}
	btn := a.homeButton(t, iw)
	btnW := lipgloss.Width(btn)
	prefix := ""
	if iw >= 60 && iw-btnW-2 >= 36 {
		prefix = "you'll use  "
	}
	chips := cmdChips(s, t.Lessons[sel].Cmds, iw-btnW-2, prefix)
	footGap := max(1, iw-lipgloss.Width(chips)-btnW)
	foot := chips + strings.Repeat(" ", footGap) + btn
	if lipgloss.Width(foot) > iw {
		foot = lipgloss.PlaceHorizontal(iw, lipgloss.Right, btn)
	}

	if inner >= 2 {
		body = append(body, boxRow{div: true, text: overflow}, boxRow{text: foot})
	}
	return s.box(w, title, label, body, bottom, borderCol)
}

// ── shared helpers (also used by lesson, review, arcade, cheats) ─

// portraitColumn renders DHH's fixed 28-column portrait with a bottom-aligned
// speech bubble slot above his head, returning exact 28 wide × (slot + 14) rows.
func (a *App) portraitColumn(mood mascot.Mood, frame int, say string, slot int) []string {
	w := mascot.Width()
	h := mascot.Height()
	slot = max(0, slot)
	out := make([]string, 0, slot+h)
	blank := strings.Repeat(" ", w)
	if slot > 0 {
		var bub []string
		if strings.TrimSpace(say) != "" && slot >= 3 {
			bub = mascot.BubbleFixed(say, w, slot-2, a.sty.pal)
		}
		for i := 0; i < slot-len(bub); i++ {
			out = append(out, blank)
		}
		for _, r := range bub {
			out = append(out, exact(r, w))
		}
	}
	art := strings.Split(mascot.Render(mood, frame, a.sty.pal), "\n")
	for i := 0; i < h; i++ {
		if i < len(art) {
			out = append(out, exact(art[i], w))
		} else {
			out = append(out, blank)
		}
	}
	return out
}

// sayFit is the mascot with text in a speech bubble (shortened until it
// fits) in at most maxH lines of at most maxW cells; just the mascot when
// text is empty or the bubble can't fit.
func (a *App) sayFit(m mascot.Mood, frame int, text string, maxW, maxH int) string {
	art := mascot.Render(m, frame, a.sty.pal)
	if text == "" || maxW < mascot.Width() {
		return clip(art, maxH)
	}
	out := mascot.Say(m, frame, text, maxW, a.sty.pal)
	for lipgloss.Height(out) > maxH && lipgloss.Width(text) > 12 {
		next := fitText(text, max(12, lipgloss.Width(text)*3/4))
		if next == text {
			break
		}
		text = next
		out = mascot.Say(m, frame, text, maxW, a.sty.pal)
	}
	if lipgloss.Height(out) > maxH || lipgloss.Width(out) > maxW {
		return clip(art, maxH)
	}
	return out
}

func wrapChips(chips []string, w int) string {
	var lines []string
	cur := ""
	for _, c := range chips {
		if cur != "" && lipgloss.Width(cur)+1+lipgloss.Width(c) > w {
			lines = append(lines, cur)
			cur = ""
		}
		if cur != "" {
			cur += " "
		}
		cur += c
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return strings.Join(lines, "\n")
}
