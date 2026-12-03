package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"omalearn/internal/arcade"
	"omalearn/internal/mascot"
	"omalearn/internal/progress"
)

// arcadeView is the game picker (scrArcade) and the running game (scrGame).
type arcadeView struct {
	sel  int
	game arcade.Game
	info arcade.Info
	mood mascot.Mood
	say  string
	held []tea.Msg // the game's messages while the terminal is too small (paused)
}

func newArcadeView(a *App) *arcadeView {
	return &arcadeView{mood: mascot.Wave, say: mascot.Line("arcade", a.fx.nextSeed())}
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
	n := len(games)
	switch key := k.String(); key {
	case "esc", "q":
		a.enterHome()
	case "up", "k", "left", "h", "shift+tab":
		v.sel = (v.sel + n - 1) % n
	case "down", "j", "right", "l", "tab":
		v.sel = (v.sel + 1) % n
	case "enter", "space":
		return v.launch(a)
	default:
		if d, err := strconv.Atoi(key); err == nil && d >= 1 && d <= n {
			v.sel = d - 1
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
	v.game, v.info = g, info
	a.clearFx()
	a.scr = scrGame
	return g.Init()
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

// finish records a finished game and returns to the picker.
func (v *arcadeView) finish(a *App) {
	r := v.game.Result()
	v.game = nil
	a.scr = scrArcade
	if r.Score <= 0 {
		v.mood, v.say = mascot.Idle, mascot.Line("arcade", a.fx.nextSeed())
		a.save()
		return
	}
	// esc abandons a round: nothing is kept (no xp, best score, play or
	// stats), so quitting after one good move can't bank a score. A round
	// counts when it ends on its own (time up, game over, results screen).
	if r.Quit {
		v.mood, v.say = mascot.Idle, "Quit rounds don't count. Play one to the end to keep its score."
		a.toast("ARCADE", v.info.Icon, fmt.Sprintf("quit · %d not kept", r.Score), "Finish a round to keep its score and xp.", a.sty.accent)
		return
	}
	prev := a.st.BestScore(r.Game)
	newBest, xp := a.st.RecordGame(r.Game, r.Score)
	a.record(progress.Event{Kind: "game", Game: r.Game, Score: r.Score})
	a.save()
	goal := progress.GameGoals[r.Game]
	if goal <= 0 {
		goal = progress.DefaultGoal
	}
	head := "ARCADE"
	v.mood, v.say = mascot.Happy, fmt.Sprintf("%s: %s.", v.info.Title, r.Summary)
	// A token score is recorded, but not celebrated.
	if newBest && r.Score*10 >= goal {
		head = "NEW BEST"
		v.mood = mascot.Cheer
		sub := fmt.Sprintf("%s · %d", v.info.Title, r.Score)
		if prev > 0 {
			sub += fmt.Sprintf(" (was %d)", prev)
		}
		a.celebrate("newbest", "NEW BEST", sub)
	}
	a.react()
	title := fmt.Sprintf("score %d", r.Score)
	if xp > 0 {
		title = fmt.Sprintf("+%d xp · score %d", xp, r.Score)
	}
	a.toast(head, v.info.Icon, title, r.Summary, a.sty.accent)
}

func (v *arcadeView) view(a *App) string {
	if v.game != nil {
		return v.game.View(a.w, a.h)
	}
	s := a.sty
	bodyH := a.h - 2
	games := arcade.Games()
	cols := 1
	if a.w >= 100 {
		cols = 2
	}
	rows := (len(games) + cols - 1) / cols
	cw := min(a.w/cols, 64)
	var top []string
	if a.st.Settings.Mascot && bodyH >= rows*6+mascot.Height()+1 {
		say := a.sayFit(v.mood, a.mascotFrame(), v.say, min(a.w-4, cw*cols), mascot.Height())
		top = append(strings.Split(lipgloss.PlaceHorizontal(cw*cols, lipgloss.Center, say), "\n"), "")
	}
	ch := max(3, min(7, (bodyH-len(top))/rows))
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
	block := strings.Join(append(top, grid...), "\n")
	body := lipgloss.Place(a.w, bodyH, lipgloss.Center, lipgloss.Center, block)
	return a.header(s.faint.Render("󰊗 arcade"), "") + "\n" + body + "\n" +
		a.footerKeys("↑↓", "select", "enter", "play", "1-4", "pick", "esc", "home")
}

// card is one game: title, blurb, best score and a bar toward the goal.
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
	bestS := s.faint.Render("best ") + s.text.Render(strconv.Itoa(best))
	title := lipgloss.NewStyle().Foreground(s.magenta).Render(g.Icon) + "  " + ts.Render(g.Title)
	if gap := iw - lipgloss.Width(title) - lipgloss.Width(bestS); gap >= 2 {
		title += strings.Repeat(" ", gap) + bestS
	}
	stats := s.faint.Render("not played yet")
	if plays > 0 {
		stats = s.faint.Render(fmt.Sprintf("%s · goal %d", plural(plays, "play"), goal))
	}
	bw := min(iw, 30)
	bar := s.bar(bw, float64(best)/float64(goal), s.green)
	if a.st.Unlocked("game_" + g.ID) {
		bar += s.ok.Render(" ✓")
	}
	blurb := strings.Split(wrap(g.Blurb, iw), "\n")
	lines := []string{title}
	switch {
	case n <= 2:
		lines = append(lines, stats)
	case n == 3:
		lines = append(lines, s.text.Render(fit(g.Blurb, iw)), stats)
	default:
		room := min(len(blurb), n-3)
		if room < len(blurb) {
			blurb = []string{fit(g.Blurb, iw)}
			room = 1
		}
		for _, l := range blurb[:room] {
			lines = append(lines, s.text.Render(l))
		}
		lines = append(lines, stats, bar)
	}
	return s.panel(strconv.Itoa(i+1), strings.Join(lines, "\n"), w, h, sel)
}
