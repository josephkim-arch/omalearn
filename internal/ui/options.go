package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// optionsView edits progress.Settings; every change is saved at once.
type optionsView struct{ sel int }

type option struct {
	name, desc string
	values     []string
}

var options = []option{
	{"Intro", "The animated intro on launch: full, a short version, or none. The very first launch always plays it in full.", []string{"full", "short", "off"}},
	{"Effects", "Celebrations, toasts and animations. Off = a calm, instant interface; achievements show as a note in the footer.", []string{"on", "off"}},
	{"Mascot", "Oma, the mascot, on the home screen, in lessons and in review.", []string{"on", "off"}},
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func (v *optionsView) value(a *App, i int) string {
	set := a.st.Settings
	switch i {
	case 0:
		return set.Intro
	case 1:
		return onOff(set.Effects)
	}
	return onOff(set.Mascot)
}

// cycle moves option i by d steps through its values and saves.
func (v *optionsView) cycle(a *App, i, d int) {
	o := options[i]
	cur := 0
	for k, x := range o.values {
		if x == v.value(a, i) {
			cur = k
		}
	}
	n := len(o.values)
	val := o.values[((cur+d)%n+n)%n]
	set := &a.st.Settings
	switch i {
	case 0:
		set.Intro = val
	case 1:
		set.Effects = val == "on"
		if !set.Effects {
			a.clearFx()
		} else {
			a.react()
		}
	case 2:
		set.Mascot = val == "on"
	}
	a.save()
}

func (v *optionsView) update(a *App, msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	n := len(options)
	switch k.String() {
	case "esc", "q":
		a.enterHome()
	case "up", "k", "shift+tab":
		v.sel = (v.sel + n - 1) % n
	case "down", "j", "tab":
		v.sel = (v.sel + 1) % n
	case "right", "l", "space":
		v.cycle(a, v.sel, 1)
	case "left", "h":
		v.cycle(a, v.sel, -1)
	case "enter":
		if v.sel == 0 && a.st.Settings.Intro != "off" {
			return a.playIntro(a.st.Settings.Intro == "short", scrOptions)
		}
		v.cycle(a, v.sel, 1)
	case "p":
		return a.playIntro(a.st.Settings.Intro == "short", scrOptions)
	}
	return nil
}

func (v *optionsView) view(a *App) string {
	s := a.sty
	bodyH := a.h - 2
	w := min(a.w-4, 72)
	iw := w - 4
	var lines []string
	for i, o := range options {
		cur := v.value(a, i)
		var vals []string
		for _, x := range o.values {
			switch {
			case x == cur && i == v.sel:
				vals = append(vals, s.badge.Render(x))
			case x == cur:
				vals = append(vals, s.selRow.Bold(true).Padding(0, 1).Render(x))
			default:
				vals = append(vals, s.faint.Padding(0, 1).Render(x))
			}
		}
		name := s.text.Render(fit(o.name, 10))
		mark := "  "
		if i == v.sel {
			name = s.title.Render(fit(o.name, 10))
			mark = s.title.Render("▸ ")
		}
		lines = append(lines, mark+name+strings.Join(vals, " "))
		if bodyH >= 3*len(options)+8 {
			lines = append(lines, "")
		}
	}
	desc := strings.Split(wrap(options[v.sel].desc, iw), "\n")
	lines = append(lines, "")
	for _, l := range desc {
		lines = append(lines, s.faint.Render(l))
	}
	if bodyH >= len(lines)+5 {
		lines = append(lines, "", s.keys("p", "play the intro now"))
	}
	box := s.panel("\U000F062E Options", strings.Join(lines, "\n"), w, min(bodyH, len(lines)+2), true)
	body := lipgloss.Place(a.w, bodyH, lipgloss.Center, lipgloss.Center, box)
	return a.header(s.faint.Render("options"), "") + "\n" + body + "\n" +
		a.footerKeys("↑↓", "select", "←→", "change", "p", "play intro", "esc", "home")
}
