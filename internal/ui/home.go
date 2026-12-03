package ui

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"omalearn/internal/fx"
	"omalearn/internal/lesson"
	"omalearn/internal/mascot"
	"omalearn/internal/progress"
	"omalearn/internal/sandbox"
)

const subtitle = "learn the Omarchy command line by doing it"

func (a *App) updateHome(msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok || len(a.cur.Tracks) == 0 {
		return nil
	}
	t := a.curTrack()
	switch k.String() {
	case "q":
		a.save()
		return tea.Quit
	case "up", "k":
		if a.focusL {
			a.lsn = max(0, a.lsn-1)
		} else {
			a.track = max(0, a.track-1)
			a.lsn = 0
		}
	case "down", "j":
		if a.focusL {
			a.lsn = min(len(t.Lessons)-1, a.lsn+1)
		} else {
			a.track = min(len(a.cur.Tracks)-1, a.track+1)
			a.lsn = 0
		}
	case "right", "l", "tab":
		if len(t.Lessons) > 0 {
			a.focusL = true
		}
	case "left", "h", "shift+tab":
		a.focusL = false
	case "enter", "space":
		if !a.focusL {
			if len(t.Lessons) > 0 {
				a.focusL = true
			}
			return nil
		}
		if a.lsn < len(t.Lessons) {
			return a.openLesson(t.Lessons[a.lsn])
		}
	case "c":
		if l := a.nextLesson(); l != nil {
			return a.openLesson(l)
		}
	case "r":
		return a.openReview()
	case "/", "s":
		a.cs = newCheatView(a)
		a.scr = scrCheats
		return a.cs.input.Focus()
	case "a":
		return a.openArcade()
	case "t":
		return a.openTrophies()
	case "o":
		return a.openOptions()
	case "d":
		return a.openDaily()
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
		a.flash("daily challenge done · back tomorrow")
		return nil
	}
	l, i, ok := a.dailyStep()
	if !ok {
		return nil
	}
	ls, cmd := newLessonView(a, l, i)
	a.ls, a.scr = ls, scrLesson
	return cmd
}

// ── view ────────────────────────────────────────────────────────

// homeView is one centred block, like the arcade: the logo (with Oma beside
// it when there's room, else Oma alone above), Tracks and the selected track's
// lessons side by side, and one line of what's waiting. Short terminals drop
// the logo, then Oma, then that line; the panels keep every track in view as
// long as they can.
func (a *App) homeView() string {
	s := a.sty
	bodyH := a.h - 2
	tw, dw := a.homeWidths()
	bw := tw + dw
	need := a.homePanelsNeed(dw)
	minP := min(need, len(a.cur.Tracks)+2) // every track in view
	logoW := fx.BigWidth("OMALEARN")
	mascotOn := a.st.Settings.Mascot
	bandOma := mascotOn && bw-(2+logoW+3) >= mascot.Width()+1+24

	avail := bodyH
	var head []string
	switch {
	case (bandOma || !mascotOn) && bw >= logoW+4 && avail >= homeBandH+1+need:
		head = append(strings.Split(a.homeBand(bw, homeBandH, bandOma), "\n"), "")
	case mascotOn && avail >= mascot.Height()+1+minP:
		say := a.sayFit(a.greetMood, a.mascotFrame(), a.greet, bw, mascot.Height())
		head = append(strings.Split(lipgloss.PlaceHorizontal(bw, lipgloss.Center, say), "\n"), "")
	}
	avail -= len(head)
	var foot []string
	if st := a.homeStatus(bw); st != "" && avail-2 >= minP {
		foot = []string{"", st}
	}
	ph := min(need, avail-len(foot))
	panels := lipgloss.JoinHorizontal(lipgloss.Top, a.tracksPanel(tw, ph), a.trackDetail(dw, ph))
	block := strings.Join(append(append(head, panels), foot...), "\n")
	body := lipgloss.Place(a.w, bodyH, lipgloss.Center, lipgloss.Center, block)
	// As many as fit, in this order: moving and opening a lesson outlive the
	// extras, which every screen also lists in the README.
	keys := a.sty.keysFit(a.keysRoom(), "↑↓", "move", "enter", "open", "c", "continue", "r", "review",
		"d", "daily", "a", "arcade", "t", "trophies", "/", "cheats", "o", "options", "q", "quit")
	return a.header(s.faint.Render("learn the Omarchy command line"), "") + "\n" + body + "\n" + a.footer(keys)
}

const homeBandH = 8 // the logo band: a blank row, 6 logo rows, the subtitle

// homeWidths are the Tracks and lessons panel widths: fixed and centred on
// wide terminals, sharing the width below that.
func (a *App) homeWidths() (int, int) {
	const tw, dw = 48, 60
	if a.w >= tw+dw {
		return tw, dw
	}
	lw := min(max(a.w*2/5, 36), 52)
	if a.w < 100 {
		// narrow: the tracks panel drops its bars and leaves the lessons
		// column the room (60 cols: 26 + 34, 80 cols: 36 + 44)
		lw = min(36, 26+(a.w-minW)/2)
	}
	return lw, a.w - lw
}

// homePanelsNeed is the panels' height with nothing cut: every track plus
// the lesson total, or the longest track's lessons at two rows each, so the
// block doesn't jump as the selection moves.
func (a *App) homePanelsNeed(dw int) int {
	need := len(a.cur.Tracks) + 3
	for _, t := range a.cur.Tracks {
		blurb := len(strings.Split(wrap(t.Blurb, dw-4), "\n"))
		need = max(need, blurb+2+2*len(t.Lessons))
	}
	return need + 2
}

// homeStatus is one centred line of what's waiting: the next lesson, the
// daily challenge and due review cards, each with its key. Empty when even
// the first doesn't fit.
func (a *App) homeStatus(w int) string {
	s := a.sty
	var parts []string
	if nl := a.nextLesson(); nl != nil {
		parts = append(parts, s.key.Render("c")+s.faint.Render(" next ")+s.text.Render(nl.Title))
	}
	if a.st.DailyDone() {
		parts = append(parts, s.ok.Render("✓ daily done"))
	} else if _, _, ok := a.dailyStep(); ok {
		parts = append(parts, s.key.Render("d")+s.faint.Render(" 󰃭 daily ")+s.title.Render(fmt.Sprintf("+%d xp", progress.XPDaily)))
	}
	if due := len(a.dueCards()); due > 0 {
		parts = append(parts, s.key.Render("r")+s.info.Render(" 󰑓 "+plural(due, "card")+" due"))
	}
	for n := len(parts); n > 0; n-- {
		if line := strings.Join(parts[:n], s.faint.Render("   ·   ")); lipgloss.Width(line) <= w {
			return lipgloss.PlaceHorizontal(w, lipgloss.Center, line)
		}
	}
	return ""
}

// homeBand is the big OMALEARN logo (shimmering briefly on arrival) with the
// mascot's greeting beside it when there is room.
func (a *App) homeBand(w, h int, withMascot bool) string {
	s := a.sty
	pc := fx.PaletteColors(s.rpal)
	logo := fx.BigText("OMALEARN")
	lw := fx.BigWidth("OMALEARN")
	var art string
	if t := a.shimmerT(); t >= 0 {
		art = fx.Shimmer(logo, pc.Accent, pc.Fg, t)
		g := fx.GradientFunc(lw, len(logo), pc.Accent, pc.Magenta)
		cv := fx.NewCanvas(lw, len(logo))
		cv.Paint(0, 0, logo, fx.ShimmerFunc(lw, len(logo), g, pc.Fg, t), false)
		art = cv.String()
	} else {
		art = fx.Gradient(logo, pc.Accent, pc.Magenta)
	}
	lines := make([]string, h)
	al := strings.Split(art, "\n")
	pad := "  "
	if !withMascot {
		pad = strings.Repeat(" ", max(0, (w-lw)/2))
	}
	for i := 0; i < len(al) && i+1 < h; i++ {
		lines[i+1] = pad + exact(al[i], lw)
	}
	if h >= 8 {
		sub := pad
		if !withMascot {
			sub = strings.Repeat(" ", max(0, (w-len(subtitle))/2))
		}
		lines[7] = sub + s.faint.Render(subtitle)
	}
	if withMascot {
		mx := 2 + lw + 3
		say := a.homeSay(w-mx-1, h)
		sl := strings.Split(say, "\n")
		top := max(0, (h-len(sl))/2)
		for i, l := range sl {
			if y := top + i; y < h {
				lines[y] = exact(lines[y], mx) + l
			}
		}
	}
	for i := range lines {
		lines[i] = exact(lines[i], w)
	}
	return strings.Join(lines, "\n")
}

// homeSay is the mascot with its greeting bubble, at most maxH lines.
func (a *App) homeSay(maxW, maxH int) string {
	return a.sayFit(a.greetMood, a.mascotFrame(), a.greet, maxW, maxH)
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
	for lipgloss.Height(out) > maxH && len(text) > 12 {
		text = shorten(text, len(text)*3/4)
		out = mascot.Say(m, frame, text, maxW, a.sty.pal)
	}
	if lipgloss.Height(out) > maxH || lipgloss.Width(out) > maxW {
		return clip(art, maxH)
	}
	return out
}

// shorten cuts plain text at a word boundary before n bytes and adds "…".
func shorten(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := strings.LastIndexByte(s[:n], ' ')
	if cut < n/2 {
		cut = n
	}
	return strings.TrimRight(s[:cut], " ,.;:") + "…"
}

func (a *App) tracksPanel(w, h int) string {
	s := a.sty
	iw := w - 4
	ih := h - 2
	var rows []string
	for i, t := range a.cur.Tracks {
		done, total := a.trackDone(t), len(t.Lessons)
		frac := 0.0
		if total > 0 {
			frac = float64(done) / float64(total)
		}
		count := fmt.Sprintf("%d/%d", done, total)
		bw := 8
		if iw < 36 {
			bw = 0 // narrow: titles before bars
		}
		col := s.accent
		if done == total && total > 0 {
			col = s.green
		}
		nameW := iw - len(count) - 1
		if bw > 0 {
			nameW -= bw + 1
		}
		st, cs := s.text, s.faint // title, count
		if i == a.track {
			st = s.selRow
			if a.focusL {
				st = lipgloss.NewStyle().Foreground(s.accent).Bold(true)
			}
			cs = st
		}
		row := st.Render(fit(t.Icon+"  "+t.Title, nameW)) + st.Render(" ")
		if bw > 0 {
			row += s.bar(bw, frac, col) + st.Render(" ")
		}
		row += cs.Render(count)
		rows = append(rows, row)
	}
	var tl, td int
	for _, t := range a.cur.Tracks {
		tl += len(t.Lessons)
		td += a.trackDone(t)
	}
	foot := []string{"", s.faint.Render(fmt.Sprintf("%d of %d lessons complete", td, tl))}
	if tl > 0 {
		foot = append(foot, s.bar(iw, float64(td)/float64(tl), s.green))
	}
	if len(rows)+len(foot) > ih {
		// Too short for everything: keep the selected track in view.
		if len(rows) > ih {
			top := min(max(0, a.track-ih/2), len(rows)-ih)
			rows = rows[top : top+ih]
		} else {
			foot = foot[:max(0, ih-len(rows))]
		}
	}
	return s.panel("Tracks", strings.Join(append(rows, foot...), "\n"), w, h, !a.focusL)
}

func (a *App) trackDetail(w, h int) string {
	s := a.sty
	t := a.curTrack()
	iw := w - 4
	ih := h - 2
	head := []string{}
	for _, l := range strings.Split(wrap(t.Blurb, iw), "\n") {
		head = append(head, s.faint.Render(l))
	}
	head = append(head, s.pill.Render(t.Level)+" "+s.faint.Render(fmt.Sprintf("%d lessons", len(t.Lessons))), "")
	var chips []string
	if a.focusL && a.lsn < len(t.Lessons) {
		l := t.Lessons[a.lsn]
		if len(l.Cmds) > 0 {
			var cs []string
			for _, c := range l.Cmds {
				cs = append(cs, s.code.Render(" "+c.Name+" "))
			}
			chips = append([]string{"", s.faint.Render("commands in this lesson")}, strings.Split(wrapChips(cs, iw), "\n")...)
		}
	}
	// Two rows per lesson (title + summary) when there's room, else one.
	per := 2
	if len(head)+2*len(t.Lessons)+len(chips) > ih {
		chips = nil
	}
	if len(head)+2*len(t.Lessons) > ih {
		per = 1
	}
	if len(head)+per*len(t.Lessons) > ih && len(head) > 2 {
		head = head[len(head)-2:] // drop the blurb
	}
	var rows []string
	for i, l := range t.Lessons {
		n := len(l.Steps)
		c := a.st.Count(l.ID)
		mark := s.faint.Render("○")
		switch {
		case a.st.Finished[l.ID] != "":
			mark = s.ok.Render("✓")
		case c > 0:
			mark = s.warn.Render("◐")
		}
		num := fmt.Sprintf(" %02d  ", i+1)
		if iw < 44 {
			num = " " // narrow: the title matters more than its number
		}
		meta := fmt.Sprintf("%d/%d", c, n)
		tw := iw - 3 - len(num) - len(meta)
		if a.focusL && i == a.lsn {
			rows = append(rows, mark+" "+s.selRow.Render(num+fit(l.Title, tw)+" "+meta))
		} else {
			rows = append(rows, mark+" "+s.faint.Render(num)+s.text.Render(fit(l.Title, tw))+" "+s.faint.Render(meta))
		}
		if per == 2 {
			rows = append(rows, "      "+s.faint.Render(fit(l.Summary, iw-6)))
		}
	}
	room := ih - len(head) - len(chips)
	if len(rows) > room && room > 0 {
		sel := 0
		if a.focusL {
			sel = a.lsn * per
		}
		top := min(max(0, sel-room/2), len(rows)-room)
		rows = rows[top : top+room]
	}
	lines := append(append(head, rows...), chips...)
	return s.panel(xansi.Strip(t.Icon)+"  "+t.Title, strings.Join(lines, "\n"), w, h, a.focusL)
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
