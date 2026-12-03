package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/sahilm/fuzzy"

	"omalearn/internal/lesson"
)

type cheatView struct {
	input textinput.Model
	all   []*lesson.Cmd
	hay   []string
	names []string
	nameW int
	res   []int
	sel   int
	top   int
	listH int
	query string
}

func newCheatView(a *App) *cheatView {
	v := &cheatView{input: a.sty.input("  ")}
	v.input.Placeholder = "search commands, e.g. \"delete\", \"service\", \"theme\""
	v.all = a.cur.AllCmds()
	for _, c := range v.all {
		v.hay = append(v.hay, c.Name+" "+c.Usage+" "+c.Desc+" "+c.Lesson.Title+" "+c.Lesson.Track.Title)
		v.names = append(v.names, c.Name)
		v.nameW = min(22, max(v.nameW, lipgloss.Width(c.Name)))
	}
	v.filter()
	v.layout(a)
	return v
}

func (v *cheatView) restyle(a *App) {
	val, ph := v.input.Value(), v.input.Placeholder
	v.input = a.sty.input("  ")
	v.input.Placeholder = ph
	v.input.SetValue(val)
	v.input.Focus()
	v.layout(a)
}

func (v *cheatView) layout(a *App) {
	v.input.SetWidth(max(10, a.w-10))
	v.listH = max(1, a.h-2-3-2)
}

func (v *cheatView) filter() {
	q := strings.TrimSpace(v.input.Value())
	v.query = q
	v.res = v.res[:0]
	if q == "" {
		for i := range v.all {
			v.res = append(v.res, i)
		}
	} else {
		// Substring hits anywhere first, then fuzzy hits on names.
		seen := map[int]bool{}
		lq := strings.ToLower(q)
		for i, h := range v.hay {
			if strings.Contains(strings.ToLower(h), lq) {
				v.res = append(v.res, i)
				seen[i] = true
			}
		}
		for _, m := range fuzzy.Find(q, v.names) {
			if !seen[m.Index] {
				v.res = append(v.res, m.Index)
			}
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
			return nil
		}
		a.enterHome()
		return nil
	case "up", "ctrl+p":
		v.sel = max(0, v.sel-1)
	case "down", "ctrl+n":
		v.sel = min(len(v.res)-1, v.sel+1)
	case "pgup":
		v.sel = max(0, v.sel-v.listH)
	case "pgdown":
		v.sel = min(len(v.res)-1, v.sel+v.listH)
	case "enter":
		if v.sel < len(v.res) {
			return a.openLesson(v.all[v.res[v.sel]].Lesson)
		}
	default:
		var cmd tea.Cmd
		v.input, cmd = v.input.Update(k)
		if strings.TrimSpace(v.input.Value()) != v.query {
			v.filter()
		}
		return cmd
	}
	if v.sel < v.top {
		v.top = v.sel
	}
	if v.sel >= v.top+v.listH {
		v.top = v.sel - v.listH + 1
	}
	return nil
}

func (v *cheatView) view(a *App) string {
	s := a.sty
	bodyH := a.h - 2
	search := s.panel("󰍉 Cheat sheet", v.input.View(), a.w, 3, true)
	lw := min(max(a.w*9/20, 40), 70)
	rw := a.w - lw
	ih := bodyH - 3
	iw := lw - 4

	var rows []string
	for i := v.top; i < len(v.res) && i < v.top+v.listH; i++ {
		c := v.all[v.res[i]]
		name := fit(c.Name, v.nameW)
		desc := fit(c.Desc, iw-v.nameW-3)
		icon := c.Lesson.Track.Icon
		if i == v.sel {
			rows = append(rows, s.selRow.Render(icon+" "+name+" "+desc))
		} else {
			rows = append(rows, s.faint.Render(icon)+" "+s.title.Render(name)+" "+s.faint.Render(desc))
		}
	}
	if len(v.res) == 0 {
		rows = []string{s.faint.Render("no matches")}
	}
	count := s.faint.Render(fmt.Sprintf("%d of %d", len(v.res), len(v.all)))
	list := s.panel("Commands  "+count, strings.Join(rows, "\n"), lw, ih, false)

	var det []string
	if v.sel < len(v.res) {
		c := v.all[v.res[v.sel]]
		dw := rw - 4
		det = append(det,
			s.title.Render(c.Name), "",
			s.codeLines(wrapAt(c.Usage, dw-2, "|")), "",
			s.text.Render(wrap(c.Desc, dw)), "")
		if c.Example != "" {
			det = append(det, s.faint.Render("example"), s.faint.Render("$ ")+s.bold.Render(wrap(c.Example, dw-2)), "")
		}
		l := c.Lesson
		mark := s.faint.Render("not started")
		if a.st.Finished[l.ID] != "" {
			mark = s.ok.Render("✓ learned")
		} else if a.st.Count(l.ID) > 0 {
			mark = s.warn.Render("◐ in progress")
		}
		det = append(det, s.faint.Render("taught in"), s.text.Render(l.Track.Icon+"  "+l.Track.Title+" › "+l.Title), mark)
		var others []string
		for _, o := range l.Cmds {
			if o.Name != c.Name {
				others = append(others, s.code.Render(" "+o.Name+" "))
			}
		}
		if len(others) > 0 {
			det = append(det, "", s.faint.Render("same lesson"), wrapChips(others, dw))
		}
	}
	detail := s.panel("Details", strings.Join(det, "\n"), rw, ih, false)
	body := lipgloss.JoinVertical(lipgloss.Left, search, lipgloss.JoinHorizontal(lipgloss.Top, list, detail))
	return a.header(s.faint.Render("cheat sheet"), "") + "\n" + body + "\n" +
		a.footerKeys("↑↓", "select", "enter", "open lesson", "esc", "clear/home", "type", "search")
}
