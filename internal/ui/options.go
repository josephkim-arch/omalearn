package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/sound"
)

// optionsView edits progress.Settings; every change is saved at once.
// sel 0..len(options)-1 are settings; sel == len(options) is the action row.
type optionsView struct {
	sel       int
	actionSel int // 0: Play intro, 1: Back to home
}

type option struct {
	name, desc string
	values     []string
}

var options = []option{
	{"Intro", "The animated intro on launch: full, a short version, or none. The very first launch always plays it in full.", []string{"full", "short", "off"}},
	{"Effects", "Celebrations, toasts and animations. Off = a calm, instant interface.", []string{"on", "off"}},
	{"Mascot", "Show DHH on the home screen, in lessons, review and arcade.", []string{"on", "off"}},
	{"Sound", "Chiptune sound effects for steps, combos, arcade and the intro.", []string{"on", "off"}},
}

var optionActionDescs = [2]string{
	"Replay the opening sequence right now.",
	"Return to the home screen.",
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
	case 2:
		return onOff(set.Mascot)
	}
	return onOff(set.Sound)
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
			a.stopHomeAnim()
		} else {
			a.react()
		}
	case 2:
		set.Mascot = val == "on"
		if !set.Mascot {
			a.stopHomeAnim()
		}
	case 3:
		set.Sound = val == "on"
		a.sfx.SetSFX(set.Sound)
	}
	a.playCue(sound.CueToggle)
	a.save()
}

func (v *optionsView) update(a *App, msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	n := len(options) + 1 // settings rows + bottom action row
	switch k.String() {
	case "esc", "q":
		a.playCue(sound.CueBack)
		a.enterHome()
	case "up", "k", "shift+tab":
		v.sel = (v.sel + n - 1) % n
		a.playCue(sound.CueTick)
	case "down", "j", "tab":
		v.sel = (v.sel + 1) % n
		a.playCue(sound.CueTick)
	case "right", "l":
		if v.sel == len(options) {
			v.actionSel = 1 - v.actionSel
			a.playCue(sound.CueTick)
			return nil
		}
		v.cycle(a, v.sel, 1)
	case "left", "h":
		if v.sel == len(options) {
			v.actionSel = 1 - v.actionSel
			a.playCue(sound.CueTick)
			return nil
		}
		v.cycle(a, v.sel, -1)
	case "enter", "space":
		if v.sel == len(options) {
			return v.activateAction(a)
		}
		v.cycle(a, v.sel, 1)
	case "p":
		a.playCue(sound.CueOpen)
		return a.playIntro(a.st.Settings.Intro == "short", scrOptions)
	}
	return nil
}

func (v *optionsView) activateAction(a *App) tea.Cmd {
	if v.actionSel == 0 {
		a.playCue(sound.CueOpen)
		return a.playIntro(a.st.Settings.Intro == "short", scrOptions)
	}
	a.playCue(sound.CueBack)
	a.enterHome()
	return nil
}

func (v *optionsView) view(a *App) string {
	a.fx.setKeep()
	s := a.sty
	bodyH := a.h - 2
	w := min(a.w-4, 72)
	iw := w - 4
	var lines []string
	for i, o := range options {
		cur := v.value(a, i)
		var vals []string
		for _, x := range o.values {
			lbl := "○ " + x
			if x == cur {
				lbl = "◉ " + x
			}
			switch {
			case x == cur && i == v.sel:
				vals = append(vals, s.badge.Render(lbl))
			case x == cur:
				vals = append(vals, s.selRow.Bold(true).Padding(0, 1).Render(lbl))
			default:
				vals = append(vals, s.faint.Padding(0, 1).Render(lbl))
			}
		}
		name := s.text.Render(fit(o.name, 10))
		mark := "  "
		if i == v.sel {
			name = s.title.Render(fit(o.name, 10))
			mark = s.title.Render("▸ ")
		}
		lines = append(lines, mark+name+strings.Join(vals, " "))
		if bodyH >= 3*len(options)+8 && i < len(options)-1 {
			lines = append(lines, "")
		}
	}
	descRows := 1
	for _, o := range options {
		descRows = max(descRows, len(strings.Split(wrap(o.desc, iw), "\n")))
	}
	for _, d := range optionActionDescs {
		descRows = max(descRows, len(strings.Split(wrap(d, iw), "\n")))
	}
	descText := ""
	if v.sel < len(options) {
		descText = options[v.sel].desc
	} else {
		descText = optionActionDescs[max(0, min(v.actionSel, len(optionActionDescs)-1))]
	}
	desc := strings.Split(wrap(descText, iw), "\n")
	lines = append(lines, "")
	for _, l := range desc {
		lines = append(lines, s.faint.Render(l))
	}
	for i := len(desc); i < descRows; i++ {
		lines = append(lines, "")
	}
	btn := func(idx int, label string) string {
		if v.sel == len(options) && v.actionSel == idx {
			return s.badge.Render("▸ " + label)
		}
		return s.pill.Render(label)
	}
	actRow := btn(0, "Play intro") + "  " + btn(1, "Back to home")
	if bodyH >= len(lines)+4 {
		lines = append(lines, "", actRow)
	} else if bodyH >= len(lines)+3 {
		lines = append(lines, actRow)
	}
	box := s.panel("\U000F062E Options", strings.Join(lines, "\n"), w, min(bodyH, len(lines)+2), true)
	var footPairs []string
	if v.sel == len(options) {
		footPairs = []string{"↑↓", "select", "←→", "choose", "enter", "open", "esc", "home"}
	} else {
		footPairs = []string{"↑↓", "select", "←→/enter", "change", "esc", "home"}
	}
	block := strings.Split(box, "\n")
	f, _, _ := a.centred(block, [4]int{0, 0, w, len(block)}, s.faint.Render("󰘮 options"), footPairs...)
	return f
}
