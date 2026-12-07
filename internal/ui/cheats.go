package ui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/sound"
)

type cheatView struct {
	input textinput.Model
	idx   *cmdIndex
	all   []*lesson.Cmd
	pos   map[*lesson.Cmd]int
	nameW int
	res   []int
	sel   int
	top   int
	listH int
	query string
}

// cheatBox computes the compact centred browser bounds on a w×h terminal.
func cheatBox(w, h int) (x, y, bw, bh int) {
	bw = w
	if w >= 110 {
		bw = min(w-2, 126) // the Tracks width
	}
	bh = max(0, min(h-2, 30))
	return (w - bw) / 2, max(0, (h-2-bh)/2), bw, bh
}

// cheatSplit partitions the browser area beneath the 3-row search bar into
// side-by-side panes (w >= 80) or stacked panes (w < 80) so Details stays readable.
func cheatSplit(bw, bh int) (stacked bool, lw, rw, lh, dh int) {
	ih := max(4, bh-3)
	if bw < 80 {
		dh = min(max(8, ih*58/100), max(2, ih-5))
		lh = max(2, ih-dh)
		if lh+dh > ih {
			dh = max(2, ih-lh)
		}
		return true, bw, bw, lh, dh
	}
	listW := 32 // names only: Details has the description
	if bw >= 100 {
		listW = min(bw*3/5, 76)
	}
	lw = listW - 1
	rw = bw - listW
	return false, lw, rw, ih, ih
}

func newCheatView(a *App) *cheatView {
	idx := getCmdIndex(a.cur)
	v := &cheatView{
		input: a.sty.input("❯ "),
		idx:   idx,
		all:   idx.all,
		pos:   make(map[*lesson.Cmd]int, len(idx.all)),
	}
	v.input.Placeholder = "search commands, e.g. \"delete\", \"service\", \"theme\""
	widths := make([]int, 0, len(v.all))
	maxW := 0
	for i, c := range v.all {
		v.pos[c] = i
		w := lipgloss.Width(c.Name)
		widths = append(widths, w)
		maxW = max(maxW, w)
	}
	if len(widths) > 0 {
		slices.Sort(widths)
		p90 := widths[(len(widths)-1)*90/100]
		v.nameW = min(22, min(maxW, max(8, p90)))
	}
	v.filter()
	v.layout(a)
	return v
}

func (v *cheatView) restyle(a *App) {
	val, ph := v.input.Value(), v.input.Placeholder
	v.input = a.sty.input("❯ ")
	v.input.Placeholder = ph
	v.input.SetValue(val)
	v.input.Focus()
	v.layout(a)
}

func fitName(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) > w {
		cut := strings.TrimRight(xansi.Truncate(s, max(0, w-1), ""), " ,;:(/")
		if cut == "" {
			s = xansi.Truncate(s, w, "…")
		} else {
			s = cut + "…"
		}
	}
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}

func (v *cheatView) layout(a *App) {
	_, _, bw, bh := cheatBox(a.w, a.h)
	_, _, _, lh, _ := cheatSplit(bw, bh)
	v.input.SetWidth(max(10, bw-10))
	v.listH = max(1, lh-2)
	v.clampScroll()
}

func (v *cheatView) clampScroll() {
	if len(v.res) == 0 {
		v.sel, v.top = 0, 0
		return
	}
	v.sel = max(0, min(v.sel, len(v.res)-1))
	if v.sel < v.top {
		v.top = v.sel
	}
	if v.sel >= v.top+v.listH {
		v.top = v.sel - v.listH + 1
	}
	maxTop := max(0, len(v.res)-v.listH)
	v.top = max(0, min(v.top, maxTop))
}

func (v *cheatView) filter() {
	q := strings.TrimSpace(v.input.Value())
	v.query = q
	v.res = v.res[:0]
	for _, h := range v.idx.search(q, nil) {
		if i, ok := v.pos[h.cmd]; ok {
			v.res = append(v.res, i)
		}
	}
	v.sel, v.top = 0, 0
}

func (v *cheatView) update(a *App, msg tea.Msg) tea.Cmd {
	if p, ok := msg.(tea.PasteMsg); ok {
		var cmd tea.Cmd
		v.input, cmd = v.input.Update(p)
		v.filter()
		return cmd
	}
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch k.String() {
	case "esc":
		if v.input.Value() != "" {
			v.input.SetValue("")
			v.filter()
			a.playCue(sound.CueTick)
			return nil
		}
		a.playCue(sound.CueBack)
		a.enterHome()
		return nil
	case "up", "ctrl+p":
		if len(v.res) == 0 {
			return nil
		}
		prev := v.sel
		v.sel = max(0, v.sel-1)
		if v.sel != prev {
			a.playCue(sound.CueTick)
		}
	case "down", "ctrl+n":
		if len(v.res) == 0 {
			return nil
		}
		prev := v.sel
		v.sel = min(len(v.res)-1, v.sel+1)
		if v.sel != prev {
			a.playCue(sound.CueTick)
		}
	case "pgup":
		if len(v.res) == 0 {
			return nil
		}
		prev := v.sel
		v.sel = max(0, v.sel-v.listH)
		if v.sel != prev {
			a.playCue(sound.CueTick)
		}
	case "pgdown":
		if len(v.res) == 0 {
			return nil
		}
		prev := v.sel
		v.sel = min(len(v.res)-1, v.sel+v.listH)
		if v.sel != prev {
			a.playCue(sound.CueTick)
		}
	case "enter":
		if len(v.res) > 0 && v.sel >= 0 && v.sel < len(v.res) {
			c := v.all[v.res[v.sel]]
			l := c.Lesson
			a.playCue(sound.CueOpen)
			if a.st.Count(l.ID) == 0 || a.st.Finished[l.ID] != "" || !a.isResumable(l) {
				return a.openLessonAt(l, findCmdStep(l, c), scrCheats)
			}
			return a.openLessonFrom(l, false, scrCheats)
		}
		return nil
	case "shift+enter", "alt+enter":
		if len(v.res) > 0 && v.sel >= 0 && v.sel < len(v.res) {
			a.playCue(sound.CueOpen)
			return a.openLessonFrom(v.all[v.res[v.sel]].Lesson, true, scrCheats)
		}
		return nil
	default:
		var cmd tea.Cmd
		v.input, cmd = v.input.Update(k)
		if strings.TrimSpace(v.input.Value()) != v.query {
			v.filter()
		}
		return cmd
	}
	v.clampScroll()
	return nil
}

func (v *cheatView) lessonStatus(a *App, l *lesson.Lesson) (glyph, label, verb string) {
	s := a.sty
	switch {
	case a.st.Finished[l.ID] != "":
		return s.ok.Render("✓"), s.ok.Render("✓ learned"), "Revisit"
	case a.isResumable(l):
		return s.warn.Render("◐"), s.warn.Render("◐ in progress"), "Continue"
	case a.st.Count(l.ID) > 0:
		return s.warn.Render("◐"), s.warn.Render("◐ in progress"), "Practice"
	default:
		return s.faint.Render("○"), s.faint.Render("○ not started"), "Practice"
	}
}

func (v *cheatView) view(a *App) string {
	a.fx.setKeep()
	s := a.sty
	_, _, bw, bh := cheatBox(a.w, a.h)
	stacked, lw, rw, lh, dh := cheatSplit(bw, bh)
	v.listH = max(1, lh-2)
	v.input.SetWidth(max(10, bw-10))
	v.clampScroll()

	searchLabel := s.faint.Render(fmt.Sprintf("%d commands", len(v.all)))
	if v.query != "" {
		if len(v.res) == 0 {
			searchLabel = s.bad.Render("0 matches")
		} else {
			searchLabel = s.title.Render(fmt.Sprintf("%d of %d", len(v.res), len(v.all)))
		}
	}
	searchBox := strings.Join(s.box(bw, s.title.Render("󰍉 Cheat sheet"), searchLabel, []boxRow{{text: v.input.View()}}, "", s.accent), "\n")

	// ── Commands list box ────────────────────────────────────────
	iw := max(1, lw-4)
	nameW := min(v.nameW, max(8, iw/2))
	descW := max(0, iw-nameW-3)
	if descW < 28 && !stacked {
		nameW, descW = iw-2, 0
	}
	accentCursor := lipgloss.NewStyle().Foreground(s.accent).Bold(true).Render("▌")

	var listRows []boxRow
	if len(v.res) == 0 {
		q := xansi.Truncate(v.query, max(6, iw-18), "…")
		samples := s.faint.Render("Try: ") +
			s.code.Render(" ls ") + " " +
			s.code.Render(" grep ") + " " +
			s.code.Render(" pacman ") + " " +
			s.code.Render(" hyprctl ")
		listRows = append(listRows, boxRow{text: s.bold.Render(fmt.Sprintf("No matches for %q", q))})
		if v.listH >= 4 {
			listRows = append(listRows, boxRow{})
		}
		if v.listH >= 2 {
			listRows = append(listRows, boxRow{text: samples})
		}
		if v.listH >= 3 {
			listRows = append(listRows, boxRow{text: s.key.Render("esc") + " " + s.faint.Render("clears search")})
		}
	} else {
		for i := v.top; i < len(v.res) && i < v.top+v.listH; i++ {
			c := v.all[v.res[i]]
			glyph, _, _ := v.lessonStatus(a, c.Lesson)
			name := fitName(c.Name, nameW)
			desc := gist(c.Desc, descW)
			if i == v.sel {
				row := glyph + " " + s.selRow.Bold(true).Render(name)
				if descW > 0 {
					row += " " + s.text.Render(desc)
				}
				listRows = append(listRows, boxRow{text: row, mark: accentCursor})
			} else {
				row := glyph + " " + s.title.Render(name)
				if descW > 0 {
					row += " " + s.faint.Render(desc)
				}
				listRows = append(listRows, boxRow{text: row})
			}
		}
	}
	for len(listRows) < v.listH {
		listRows = append(listRows, boxRow{})
	}
	if len(listRows) > v.listH {
		listRows = listRows[:v.listH]
	}

	listLabel := s.faint.Render(fmt.Sprintf("0/%d", len(v.all)))
	if len(v.res) > 0 {
		listLabel = s.faint.Render(fmt.Sprintf("%d/%d", v.sel+1, len(v.res)))
	}
	listBottom := ""
	if rem := len(v.res) - (v.top + v.listH); rem > 0 {
		listBottom = s.faint.Render(fmt.Sprintf("↓ %d more", rem))
	} else if v.top > 0 {
		listBottom = s.faint.Render(fmt.Sprintf("↑ %d more", v.top))
	}
	listBox := strings.Join(s.box(lw, s.bold.Render("Commands"), listLabel, listRows, listBottom, s.subtle), "\n")

	// ── Details box ──────────────────────────────────────────────
	dw := max(1, rw-4)
	detInner := max(0, dh-2)
	detTitle := s.bold.Render("Details")
	detLabel := ""
	var detRows []boxRow

	if len(v.res) > 0 && v.sel >= 0 && v.sel < len(v.res) {
		c := v.all[v.res[v.sel]]
		l := c.Lesson
		_, mark, verb := v.lessonStatus(a, l)
		detLabel = mark

		hasFooter := detInner >= 4
		contentCap := detInner
		if hasFooter {
			contentCap = detInner - 2
		}

		addLines := func(target *[]boxRow, block string) {
			for _, ln := range lines(block) {
				*target = append(*target, boxRow{text: ln})
			}
		}

		if contentCap <= 6 {
			// Compact stacked Details (e.g. 60×18): name moves to the top border
			// so usage, description, example and lesson stay readable.
			detTitle = s.title.Render(c.Name)
			if c.Usage != "" && c.Usage != c.Name {
				addLines(&detRows, s.codeLines(wrapAt(c.Usage, max(1, dw-2), "|")))
			}
			if len(detRows) < contentCap {
				detRows = append(detRows, boxRow{text: s.text.Render(fitText(c.Desc, dw))})
			}
			if c.Example != "" && len(detRows) < contentCap {
				ex := c.Example
				if lipgloss.Width(ex) > max(1, dw-2) {
					ex = strings.TrimRight(xansi.Truncate(ex, max(1, dw-3), ""), " ") + "…"
				}
				detRows = append(detRows, boxRow{text: s.faint.Render("$ ") + s.bold.Render(ex)})
			}
			if len(detRows) < contentCap {
				taught := l.Track.Title + " › " + l.Title
				detRows = append(detRows, boxRow{text: s.faint.Render("in ") + s.text.Render(fitText(taught, max(1, dw-3)))})
			}
		} else {
			descLines := lines(s.text.Render(wrap(c.Desc, dw)))
			var exLines []string
			if c.Example != "" {
				exLines = append(exLines, s.faint.Render("example"))
				for i, el := range lines(wrap(c.Example, max(1, dw-2))) {
					pre := "  "
					if i == 0 {
						pre = s.faint.Render("$ ")
					}
					exLines = append(exLines, pre+s.bold.Render(el))
				}
			}
			taughtTail := l.Track.Title + " › " + l.Title
			taughtLine := l.Track.Icon + "  " + taughtTail
			if lipgloss.Width(taughtLine) > dw {
				taughtLine = l.Track.Icon + "  " + fitText(taughtTail, max(1, dw-lipgloss.Width(l.Track.Icon)-2))
			}
			lessonLines := []string{
				s.faint.Render("taught in"),
				s.text.Render(taughtLine),
			}
			var others []string
			for _, o := range l.Cmds {
				if o.Name != c.Name {
					others = append(others, s.code.Render(" "+o.Name+" "))
				}
			}
			var sameLines []string
			if len(others) > 0 {
				sameLines = append(sameLines, s.faint.Render("same lesson"))
				sameLines = append(sameLines, lines(wrapChips(others, dw))...)
			}

			sections := [][]string{
				{s.title.Render(c.Name)},
			}
			if c.Usage != "" && c.Usage != c.Name {
				sections = append(sections, lines(s.codeLines(wrapAt(c.Usage, max(1, dw-2), "|"))))
			}
			sections = append(sections, descLines)
			if len(exLines) > 0 {
				sections = append(sections, exLines)
			}
			sections = append(sections, lessonLines)
			if len(sameLines) > 0 {
				sections = append(sections, sameLines)
			}

			// Drop blank separators or the optional "same lesson" section if tight.
			countRows := func(secs [][]string, sep bool) int {
				n := 0
				for i, sec := range secs {
					if i > 0 && sep {
						n++
					}
					n += len(sec)
				}
				return n
			}
			sep := true
			if countRows(sections, true) > contentCap {
				sep = false
			}
			if countRows(sections, sep) > contentCap && len(sameLines) > 0 {
				sections = sections[:len(sections)-1]
			}
			for i, sec := range sections {
				if i > 0 && sep {
					detRows = append(detRows, boxRow{})
				}
				for _, ln := range sec {
					detRows = append(detRows, boxRow{text: ln})
				}
			}
		}

		if len(detRows) > contentCap {
			detRows = detRows[:contentCap]
		}
		for len(detRows) < contentCap {
			detRows = append(detRows, boxRow{})
		}
		if hasFooter {
			btn := s.button("enter", verb)
			leftFoot := s.faint.Render(plural(len(l.Steps), "step"))
			if a.isResumable(l) {
				leftFoot = s.faint.Render("shift+enter fresh")
			}
			if lipgloss.Width(leftFoot)+2+lipgloss.Width(btn) > dw {
				leftFoot = ""
			}
			gap := max(1, dw-lipgloss.Width(leftFoot)-lipgloss.Width(btn))
			foot := leftFoot + strings.Repeat(" ", gap) + btn
			if lipgloss.Width(foot) > dw {
				foot = lipgloss.PlaceHorizontal(dw, lipgloss.Right, btn)
			}
			detRows = append(detRows, boxRow{div: true}, boxRow{text: foot})
		}
	} else {
		msg := wrap("Clear the search to browse all commands, or try a keyword like ls, grep, pacman, or hyprctl.", dw)
		for _, ln := range lines(msg) {
			detRows = append(detRows, boxRow{text: s.faint.Render(ln)})
		}
		if len(detRows) > detInner {
			detRows = detRows[:detInner]
		}
		for len(detRows) < detInner {
			detRows = append(detRows, boxRow{})
		}
	}
	detailBox := strings.Join(s.box(rw, detTitle, detLabel, detRows, "", s.subtle), "\n")

	var content string
	if stacked {
		content = lipgloss.JoinVertical(lipgloss.Left, searchBox, listBox, detailBox)
	} else {
		content = lipgloss.JoinVertical(lipgloss.Left, searchBox, lipgloss.JoinHorizontal(lipgloss.Top, listBox, " ", detailBox))
	}

	var pairs []string
	if len(v.res) > 0 {
		verb := "practice"
		if v.sel >= 0 && v.sel < len(v.res) {
			_, _, cta := v.lessonStatus(a, v.all[v.res[v.sel]].Lesson)
			verb = strings.ToLower(cta)
		}
		pairs = append(pairs, "↑↓", "select", "enter", verb)
	}
	if v.input.Value() != "" {
		pairs = append(pairs, "esc", "clear")
	} else {
		pairs = append(pairs, "type", "search", "esc", "home")
	}
	block := strings.Split(content, "\n")
	f, _, _ := a.centred(block, [4]int{0, 0, bw, len(block)}, s.faint.Render("󰍉 cheat sheet"), pairs...)
	return f
}
