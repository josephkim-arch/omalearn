package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/arcade"
	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
	"github.com/josephkim-arch/omalearn/v2/internal/sound"
)

// arcadeView is the game picker (scrArcade) and the running game (scrGame).
type arcadeView struct {
	sel          int
	lastCol      int // column remembered when stepping onto Back to home in 2-col layout
	game         arcade.Game
	info         arcade.Info
	mood         mascot.Mood
	say          string
	held         []tea.Msg // the game's messages while the terminal is too small (paused)
	recordedDone bool
	replaySaved  bool
	replayBest   bool
	replayLast   arcade.Result
}

func newArcadeView(a *App) *arcadeView {
	return &arcadeView{mood: mascot.Wave, say: mascot.Line("arcade", a.fx.nextSeed())}
}

func (v *arcadeView) gridLayout(a *App) (sideMascot bool, cols, gridW int) {
	bodyH := max(0, a.h-2)
	sideMascot = a.st.Settings.Mascot && a.w >= 116 && bodyH >= mascot.Height()
	gridW = a.w
	if sideMascot {
		gridW = a.w - mascot.Width() - 4
	}
	return sideMascot, 2, gridW
}

func (v *arcadeView) update(a *App, msg tea.Msg) tea.Cmd {
	if v.game != nil {
		if a.tooSmall() {
			// Paused: the game's clock only moves on its own ticks, so hold
			// them until the terminal is big enough to show it again.
			if _, isKey := msg.(tea.KeyPressMsg); !isKey {
				v.held = append(v.held, msg)
			}
			return nil
		}
		cmd := v.game.Update(msg)
		if v.game.Done() {
			v.finish(a)
		}
		return cmd
	}
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	games := arcade.Games()
	ng := len(games)
	n := ng + 1 // game cards + Back to home button
	_, cols, _ := v.gridLayout(a)

	switch key := k.String(); key {
	case "esc", "q":
		a.playCue(sound.CueBack)
		a.enterHome()
	case "left", "h", "shift+tab":
		v.sel = (v.sel + n - 1) % n
		if v.sel < ng {
			v.lastCol = v.sel % cols
		}
		a.playCue(sound.CueTick)
	case "right", "l", "tab":
		v.sel = (v.sel + 1) % n
		if v.sel < ng {
			v.lastCol = v.sel % cols
		}
		a.playCue(sound.CueTick)
	case "up", "k":
		if ng == 0 {
			v.sel = 0
		} else if v.sel == ng {
			lastRow := (ng - 1) / cols
			cand := lastRow*cols + min(v.lastCol, cols-1)
			if cand >= ng {
				cand = ng - 1
			}
			v.sel = cand
		} else if v.sel >= cols {
			v.sel -= cols
			v.lastCol = v.sel % cols
		} else {
			v.lastCol = v.sel % cols
			v.sel = ng
		}
		a.playCue(sound.CueTick)
	case "down", "j":
		if ng == 0 {
			v.sel = 0
		} else if v.sel == ng {
			v.sel = min(v.lastCol, ng-1)
		} else if v.sel+cols < ng {
			v.sel += cols
			v.lastCol = v.sel % cols
		} else {
			v.lastCol = v.sel % cols
			v.sel = ng
		}
		a.playCue(sound.CueTick)
	case "enter", "space":
		if v.sel >= ng {
			a.playCue(sound.CueBack)
			a.enterHome()
			return nil
		}
		a.playCue(sound.CueOpen)
		return v.launch(a)
	default:
		if d, err := strconv.Atoi(key); err == nil && d >= 1 && d <= ng {
			v.sel = d - 1
			v.lastCol = v.sel % cols
			a.playCue(sound.CueOpen)
			return v.launch(a)
		}
	}
	return nil
}

// launch starts the selected game full screen. Celebrations are dropped (a
// blocking banner couldn't be dismissed during play); toasts wait.
func (v *arcadeView) launch(a *App) tea.Cmd {
	info := arcade.Games()[v.sel]
	g := arcade.New(info.ID, a.sty.pal, a.arcadeCmds(), a.st.BestScore(info.ID), time.Now().UnixNano())
	if g == nil {
		return nil
	}
	v.recordedDone = false
	v.replaySaved = false
	v.replayBest = false
	v.replayLast = arcade.Result{}

	arcade.SetSound(g, func(cue string) {
		if c := arcadeSoundCue(cue); c != sound.CueNone {
			a.playCue(c)
		}
	})
	arcade.SetOnFinish(g, func(r arcade.Result) {
		if ok, _, notable := v.recordResult(a, r); ok {
			v.replaySaved = true
			v.replayLast = r
			if notable {
				v.replayBest = true
			}
			if g.Done() {
				v.recordedDone = true
			}
		}
	})
	v.game, v.info = g, info
	a.clearFx()
	a.scr = scrGame
	return g.Init()
}

func arcadeSoundCue(cue string) sound.Cue {
	switch cue {
	case "count":
		return sound.CueArcadeCount
	case "start":
		return sound.CueArcadeStart
	case "hit":
		return sound.CueArcadeHit
	case "miss":
		return sound.CueArcadeMiss
	case "over":
		return sound.CueArcadeOver
	case "complete":
		return sound.CueComplete
	case "newbest":
		return sound.CueNewBest
	case "hint":
		return sound.CueHint
	case "toggle":
		return sound.CueToggle
	case "tick":
		return sound.CueTick
	case "back":
		return sound.CueBack
	default:
		return sound.CueNone
	}
}

// resume replays the messages held while the terminal was too small.
func (v *arcadeView) resume(a *App) tea.Cmd {
	held := v.held
	v.held = nil
	var cmds []tea.Cmd
	for _, m := range held {
		cmds = append(cmds, v.update(a, m))
	}
	return tea.Batch(cmds...)
}

// recordResult persists one completed arcade round (ignoring quits and zero scores).
func (v *arcadeView) recordResult(a *App, r arcade.Result) (recorded, newBest, notableBest bool) {
	if r.Score <= 0 || r.Quit {
		return false, false, false
	}
	newBest, _ = a.st.RecordGame(r.Game, r.Score)
	a.record(progress.Event{Kind: "game", Game: r.Game, Score: r.Score})
	a.save()
	goal := progress.GameGoals[r.Game]
	if goal <= 0 {
		goal = progress.DefaultGoal
	}
	notableBest = newBest && r.Score*10 >= goal
	return true, newBest, notableBest
}

// finish records a finished game and returns to the picker.
func (v *arcadeView) finish(a *App) {
	r := v.game.Result()
	v.game = nil
	a.scr = scrArcade
	if v.recordedDone {
		v.recordedDone = false
		return
	}
	if r.Score <= 0 {
		if v.replaySaved {
			v.mood, v.say = mascot.Happy, fmt.Sprintf("%s: %s.", v.info.Title, v.replayLast.Summary)
			if v.replayBest {
				v.mood = mascot.Cheer
			}
			a.react()
		} else {
			v.mood, v.say = mascot.Idle, mascot.Line("arcade", a.fx.nextSeed())
		}
		a.save()
		return
	}
	// esc abandons a round: nothing is kept (no xp, best score, play or
	// stats), so quitting after one good move can't bank a score. A round
	// counts when it ends on its own (time up, game over, results screen).
	if r.Quit {
		v.mood, v.say = mascot.Idle, "Pit-lane quits don't count. Finish the lap to bank the score."
		a.toast("ARCADE", v.info.Icon, fmt.Sprintf("quit · %d not kept", r.Score), "Finish to keep its score.", a.sty.accent)
		return
	}
	_, _, notableBest := v.recordResult(a, r)
	head := "ARCADE"
	v.mood, v.say = mascot.Happy, fmt.Sprintf("%s: %s.", v.info.Title, r.Summary)
	// The game's own Results screen already celebrates New Best; show a clean
	// NEW BEST toast here without firing a second blocking full-screen banner.
	if notableBest {
		head = "NEW BEST"
		v.mood = mascot.Cheer
	}
	a.react()
	a.toast(head, v.info.Icon, fmt.Sprintf("score %d", r.Score), r.Summary, a.sty.accent)
}

func (v *arcadeView) view(a *App) string {
	if v.game != nil {
		return v.game.View(a.w, a.h)
	}
	a.fx.setKeep()
	s := a.sty
	bodyH := max(0, a.h-2)
	games := arcade.Games()
	sideMascot, cols, gridW := v.gridLayout(a)
	rows := (len(games) + cols - 1) / cols
	cw := min(gridW/cols, 64)
	tightSideStrip := sideMascot && bodyH < mascot.Height()+3 && strings.TrimSpace(v.say) != ""

	var top []string
	if !sideMascot && a.st.Settings.Mascot {
		if bodyH >= rows*6+mascot.Height()+2 {
			say := a.sayFit(v.mood, a.mascotFrame(), v.say, min(a.w-4, cw*cols), mascot.Height())
			top = append(strings.Split(lipgloss.PlaceHorizontal(cw*cols, lipgloss.Center, say), "\n"), "")
		} else if strings.TrimSpace(v.say) != "" && bodyH >= rows*5+2 {
			chip := mascot.Face(v.mood, a.mascotFrame(), s.pal)
			tail := lipgloss.NewStyle().Foreground(mascot.TailColor(s.pal)).Bold(true).Render("◂")
			line := chip + " " + tail + " " + s.text.Render(fitText(mascot.Clean(v.say), max(1, cw*cols-9)))
			top = []string{lipgloss.PlaceHorizontal(cw*cols, lipgloss.Left, line)}
			if bodyH >= rows*7+4 {
				top = append(top, "")
			}
		}
	}

	availH := bodyH - len(top)
	if tightSideStrip {
		availH--
	}
	ch := max(3, min(7, (availH-1)/rows))
	var grid []string
	for r := 0; r < rows; r++ {
		var cards []string
		for c := 0; c < cols; c++ {
			i := r*cols + c
			if i >= len(games) {
				cards = append(cards, strings.Repeat(" ", cw))
				continue
			}
			cards = append(cards, v.card(a, i, games[i], cw, ch))
		}
		grid = append(grid, lipgloss.JoinHorizontal(lipgloss.Top, cards...))
	}
	backBtn := s.pill.Render("Back to home")
	if v.sel == len(games) {
		backBtn = s.badge.Render("▸ Back to home")
	}
	if rows*ch+2 <= availH {
		grid = append(grid, "")
	}
	grid = append(grid, lipgloss.PlaceHorizontal(cw*cols, lipgloss.Center, backBtn))
	block := strings.Join(append(top, grid...), "\n")
	card := [4]int{0, 0, cw * cols, lipgloss.Height(block)} // what the header and footer dock to
	if sideMascot {
		sw := mascot.Width()
		card[0] = sw + 2
		if tightSideStrip {
			art := strings.Join(a.portraitColumn(v.mood, a.mascotFrame(), "", 0), "\n")
			pair := lipgloss.JoinHorizontal(lipgloss.Top, art, "  ", block)
			pw := sw + 2 + cw*cols
			strip := s.faint.Render("DHH: ") + s.text.Render(fitText(mascot.Clean(v.say), max(1, pw-5)))
			block = lipgloss.JoinVertical(lipgloss.Center, strip, pair)
			card[3] = lipgloss.Height(block)
		} else {
			slot := min(6, max(3, bodyH-mascot.Height()))
			pcol := a.portraitColumn(v.mood, a.mascotFrame(), v.say, slot)
			trimmed := 0
			for trimmed < slot && strings.TrimSpace(pcol[trimmed]) == "" {
				trimmed++
			}
			if trimmed > 0 {
				blank := strings.Repeat(" ", sw)
				shifted := make([]string, 0, len(pcol))
				shifted = append(shifted, pcol[trimmed:]...)
				for range trimmed {
					shifted = append(shifted, blank)
				}
				pcol = shifted
			}
			col := strings.Join(pcol, "\n")
			block = lipgloss.JoinHorizontal(lipgloss.Top, col, "  ", block)
		}
	}
	f, _, _ := a.centred(strings.Split(block, "\n"), card, s.faint.Render("󰊗 arcade"),
		"↑↓←→", "select", "enter", "open", "esc", "home")
	return f
}

func arcadeGoalLabelW() int {
	gl := len(fmt.Sprintf("goal %d", progress.DefaultGoal))
	for _, g := range progress.GameGoals {
		gl = max(gl, len(fmt.Sprintf("goal %d", g)))
	}
	return gl
}

// card is one game: title, blurb, stats and an aligned bar toward the goal.
func (v *arcadeView) card(a *App, i int, g arcade.Info, w, h int) string {
	s := a.sty
	iw := w - 4
	n := h - 2
	sel := i == v.sel
	best := a.st.BestScore(g.ID)
	plays := 0
	if sc := a.st.Scores[g.ID]; sc != nil {
		plays = sc.Plays
	}
	goal := progress.GameGoals[g.ID]
	if goal <= 0 {
		goal = progress.DefaultGoal
	}
	ts := s.bold
	if sel {
		ts = s.title
	}
	icon := lipgloss.NewStyle().Foreground(s.magenta).Render(g.Icon)
	title := icon + "  " + ts.Render(g.Title)

	stats := s.faint.Render("not played yet")
	switch {
	case best >= goal:
		stats = s.ok.Render(fmt.Sprintf("best %d ✓", best))
	case plays > 0:
		stats = s.faint.Render(fmt.Sprintf("%s · best %d", plural(plays, "play"), best))
	}

	gl := arcadeGoalLabelW()
	goalStr := fmt.Sprintf("goal %d", goal)
	if len(goalStr) < gl {
		goalStr = strings.Repeat(" ", gl-len(goalStr)) + goalStr
	}
	bw := max(1, iw-1-gl)
	bar := s.meter(bw, float64(best)/float64(goal), s.green) + " " + s.faint.Render(goalStr)

	blurb := strings.Split(wrap(g.Blurb, iw), "\n")
	lines := []string{title}
	switch {
	case n <= 2:
		lines = append(lines, stats)
	case n == 3:
		lines = append(lines, s.text.Render(fitText(g.Blurb, iw)), stats)
	default:
		room := min(len(blurb), n-3)
		if room < len(blurb) {
			blurb = []string{fitText(g.Blurb, iw)}
			room = 1
		}
		for _, l := range blurb[:room] {
			lines = append(lines, s.text.Render(l))
		}
		lines = append(lines, stats, bar)
	}
	return s.panel(strconv.Itoa(i+1), strings.Join(lines, "\n"), w, h, sel)
}
