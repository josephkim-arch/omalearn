package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"omalearn/internal/arcade"
	"omalearn/internal/eggs"
	"omalearn/internal/progress"
)

// trophyView shows the badges and a stats panel (side by side when wide,
// as two tabs otherwise). Both scroll.
type trophyView struct {
	focus int    // 0 badges, 1 stats
	top   [2]int // scroll offsets
	room  [2]int // visible rows at the last draw
	total [2]int // content rows at the last draw
}

func newTrophyView(a *App) *trophyView { return &trophyView{} }

func (v *trophyView) update(a *App, msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	f := v.focus
	page := max(1, v.room[f]-1)
	switch k.String() {
	case "esc", "q":
		a.enterHome()
	case "tab", "shift+tab", "left", "right", "h", "l":
		v.focus = 1 - v.focus
	case "up", "k":
		v.top[f]--
	case "down", "j":
		v.top[f]++
	case "pgup":
		v.top[f] -= page
	case "pgdown", "space":
		v.top[f] += page
	case "home", "g":
		v.top[f] = 0
	case "end", "G":
		v.top[f] = v.total[f]
	}
	v.top[f] = max(0, min(v.top[f], v.total[f]-v.room[f]))
	return nil
}

func (v *trophyView) view(a *App) string {
	s := a.sty
	bodyH := a.h - 2
	wide := a.w >= 100
	n := len(progress.Achievements)
	right := s.title.Render(fmt.Sprintf("󰔸 %d/%d", a.st.UnlockedCount(), n))
	var body string
	if wide {
		sw := min(46, a.w*2/5)
		bw := a.w - sw
		body = lipgloss.JoinHorizontal(lipgloss.Top, v.badgePanel(a, bw, bodyH), v.statsPanel(a, sw, bodyH))
	} else {
		tabs := v.tabs(a)
		ph := bodyH - 1
		if v.focus == 0 {
			body = tabs + "\n" + v.badgePanel(a, a.w, ph)
		} else {
			body = tabs + "\n" + v.statsPanel(a, a.w, ph)
		}
	}
	keys := []string{"↑↓", "scroll", "tab", "switch", "esc", "home"}
	if wide {
		keys = []string{"↑↓", "scroll", "pgup/dn", "page", "tab", "focus", "esc", "home"}
	}
	return a.header(s.faint.Render("trophies"), right) + "\n" + body + "\n" + a.footerKeys(keys...)
}

func (v *trophyView) tabs(a *App) string {
	s := a.sty
	name := []string{"Badges", "Stats"}
	var parts []string
	for i, n := range name {
		if i == v.focus {
			parts = append(parts, s.badge.Render(n))
		} else {
			parts = append(parts, s.faint.Render(" "+n+" "))
		}
	}
	return exact(" "+strings.Join(parts, " "), a.w)
}

// scroll shows rows[top:top+h] and records the extent for key handling.
func (v *trophyView) scroll(i int, rows []string, h int) []string {
	v.room[i], v.total[i] = h, len(rows)
	v.top[i] = max(0, min(v.top[i], len(rows)-h))
	end := min(len(rows), v.top[i]+h)
	return rows[v.top[i]:end]
}

// scrollTitle adds "N-M of T" to a panel title when the content scrolls.
func (v *trophyView) scrollTitle(i int, title string) string {
	if v.total[i] <= v.room[i] {
		return title
	}
	more := ""
	if v.top[i] > 0 {
		more += "↑"
	}
	if v.top[i]+v.room[i] < v.total[i] {
		more += "↓"
	}
	return title + "  " + more
}

func (v *trophyView) badgePanel(a *App, w, h int) string {
	s := a.sty
	iw := w - 4
	cols := 1
	if iw >= 2*44+3 {
		cols = 2
	}
	gap := 3
	cw := (iw - gap*(cols-1)) / cols
	var cells [][2]string
	for _, ach := range progress.Achievements {
		cells = append(cells, v.badge(a, ach, cw))
	}
	var rows []string
	for r := 0; r*cols < len(cells); r++ {
		var l1, l2 []string
		for c := 0; c < cols; c++ {
			i := r*cols + c
			if i >= len(cells) {
				break
			}
			l1 = append(l1, fit(cells[i][0], cw))
			l2 = append(l2, fit(cells[i][1], cw))
		}
		sep := strings.Repeat(" ", gap)
		rows = append(rows, strings.Join(l1, sep), strings.Join(l2, sep))
	}
	vis := v.scroll(0, rows, h-2)
	title := v.scrollTitle(0, fmt.Sprintf("󰔸 Badges %d/%d", a.st.UnlockedCount(), len(progress.Achievements)))
	return s.panel(title, strings.Join(vis, "\n"), w, h, v.focus == 0)
}

// badge renders one achievement as two lines: icon, title and date; description.
func (v *trophyView) badge(a *App, ach progress.Achievement, w int) [2]string {
	s := a.sty
	got := a.st.Unlocked(ach.ID)
	d := ach.Display(got)
	if !got {
		l1 := s.faint.Render(d.Icon + "  " + d.Title)
		return [2]string{l1, s.faint.Render("   " + d.Desc)}
	}
	date := s.faint.Render(a.st.UnlockedAt(ach.ID))
	l1 := lipgloss.NewStyle().Foreground(s.yellow).Render(d.Icon) + "  " + s.bold.Render(d.Title)
	if gap := w - lipgloss.Width(l1) - lipgloss.Width(date); gap >= 2 {
		l1 += strings.Repeat(" ", gap) + date
	}
	return [2]string{l1, s.text.Render("   " + d.Desc)}
}

func (v *trophyView) statsPanel(a *App, w, h int) string {
	s := a.sty
	iw := w - 4
	st := a.st
	lvl, frac := st.Level()
	var rows []string
	rows = append(rows,
		s.title.Render(fmt.Sprintf("Lv %d", lvl))+"  "+s.bold.Render(progress.Rank(lvl)),
		s.bar(min(iw-6, 24), frac, s.accent)+s.faint.Render(fmt.Sprintf(" %d%%", int(frac*100))))
	if t, at, ok := progress.NextRank(lvl); ok {
		rows = append(rows, s.faint.Render(fmt.Sprintf("next rank: %s at Lv %d", t, at)))
	}
	total, steps := 0, 0
	for _, t := range a.cur.Tracks {
		total += len(t.Lessons)
		for _, l := range t.Lessons {
			steps += st.Count(l.ID)
		}
	}
	pct := func(a, b int) int {
		if b == 0 {
			return 0
		}
		return 100 * a / b
	}
	stat := func(k, val, extra string) string {
		l := s.faint.Render(fit(k, 13)) + s.text.Render(val)
		if extra != "" && !strings.HasPrefix(extra, "0 ") {
			l += s.faint.Render("  " + extra)
		}
		return l
	}
	rows = append(rows, "", s.title.Render("Stats"),
		stat("lessons", fmt.Sprintf("%d/%d", len(st.Finished), total), fmt.Sprintf("%d perfect", st.Stat("perfect"))),
		stat("steps", fmt.Sprint(steps), fmt.Sprintf("%d first try", st.Stat("firsttry"))),
		stat("best combo", fmt.Sprintf("x%d", st.Stat("best_combo")), ""),
		stat("reviews", fmt.Sprint(st.Stat("reviews")), map[bool]string{true: fmt.Sprintf("%d%% right", pct(st.Stat("reviews_right"), st.Stat("reviews")))}[st.Stat("reviews") > 0]),
		stat("easter eggs", fmt.Sprintf("%d/%d", st.EggCount(), len(eggs.All())), ""),
		stat("daily", fmt.Sprint(st.Stat("daily")), ""),
		stat("streak", plural(st.CurrentStreak(), "day"), fmt.Sprintf("best %d", st.Best)),
		stat("xp", fmt.Sprint(st.XP), ""),
		"", s.title.Render("Arcade"))
	for _, g := range arcade.Games() {
		best := st.BestScore(g.ID)
		val := s.faint.Render("-")
		if best > 0 {
			val = s.text.Render(fmt.Sprint(best))
		}
		mark := ""
		if st.Unlocked("game_" + g.ID) {
			mark = s.ok.Render(" ✓")
		}
		rows = append(rows, s.faint.Render(fit(g.Icon+" "+g.Title, min(20, iw-8)))+" "+val+mark)
	}
	rows = append(rows, "", s.title.Render("Ranks"))
	for _, r := range progress.Ranks {
		lv := fmt.Sprintf("%2d ", r.MinLevel)
		switch {
		case progress.Rank(lvl) == r.Title:
			rows = append(rows, s.title.Render("▸ "+lv+r.Title))
		case lvl >= r.MinLevel:
			rows = append(rows, s.ok.Render("✓ ")+s.faint.Render(lv)+s.text.Render(r.Title))
		default:
			rows = append(rows, s.faint.Render("  "+lv+r.Title))
		}
	}
	vis := v.scroll(1, rows, h-2)
	return s.panel(v.scrollTitle(1, "Stats"), strings.Join(vis, "\n"), w, h, v.focus == 1)
}

// plural is "1 day", "3 days".
func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}
