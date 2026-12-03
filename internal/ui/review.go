package ui

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"omalearn/internal/lesson"
	"omalearn/internal/mascot"
	"omalearn/internal/progress"
)

const reviewBatch = 20

type reviewView struct {
	ids   []string
	i     int
	right int

	l  *lesson.Lesson
	si int

	input    textinput.Model
	order    []int
	sel      int
	answered bool
	correct  bool
	done     bool

	combo, best int // consecutive right answers this session
	mood        mascot.Mood
	say         string
	box         [4]int // last drawn box: x, y, w, h (for the sparkle)
}

func newReviewView(a *App) *reviewView {
	v := &reviewView{input: a.sty.input("❯ "), mood: mascot.Wave, say: mascot.Line("review", a.fx.nextSeed())}
	v.ids = a.dueCards()
	if len(v.ids) > reviewBatch {
		v.ids = v.ids[:reviewBatch]
	}
	rand.Shuffle(len(v.ids), func(i, j int) { v.ids[i], v.ids[j] = v.ids[j], v.ids[i] })
	v.load(a)
	a.react()
	return v
}

func (v *reviewView) restyle(a *App) {
	val := v.input.Value()
	v.input = a.sty.input("❯ ")
	v.input.SetValue(val)
	v.focus()
}

func (v *reviewView) load(a *App) {
	if v.i >= len(v.ids) {
		v.done = true
		v.input.Blur()
		if len(v.ids) > 0 {
			v.mood, v.say = mascot.Cheer, fmt.Sprintf("%d of %d right. %s", v.right, len(v.ids), mascot.Line("review", a.fx.nextSeed()))
			a.react()
		}
		return
	}
	v.l, v.si, _ = a.cur.Step(v.ids[v.i])
	v.answered, v.correct, v.sel = false, false, 0
	v.input.SetValue("")
	st := v.step()
	v.order = rand.Perm(len(st.Choices))
}

func (v *reviewView) step() *lesson.Step { return &v.l.Steps[v.si] }

func (v *reviewView) focus() tea.Cmd {
	if !v.done && v.step().Kind == "type" {
		return v.input.Focus()
	}
	v.input.Blur()
	return nil
}

func (v *reviewView) grade(a *App, ok bool) {
	v.answered, v.correct = true, ok
	xp := a.st.Review(v.ids[v.i], ok)
	a.record(progress.Event{Kind: "review", Right: ok})
	if ok {
		v.right++
		v.combo++
		v.best = max(v.best, v.combo)
		v.mood, v.say = mascot.Happy, mascot.Line("correct", a.fx.nextSeed())
		if v.combo >= 3 && (v.combo == 3 || v.combo%5 == 0) {
			v.mood, v.say = mascot.Wow, fmt.Sprintf("%d in a row! %s", v.combo, v.say)
		}
		a.flare()
		b := v.box
		w, h := min(b[2], 36), min(b[3], 10)
		a.celebrate("review", "", "", b[0]+b[2]-w, b[1], w, h)
	} else {
		v.combo = 0
		v.mood, v.say = mascot.Oops, mascot.Line("miss", a.fx.nextSeed())
	}
	a.react()
	if xp > 0 {
		a.flash(fmt.Sprintf("+%d xp", xp))
	}
	a.save()
}

func (v *reviewView) leave(a *App) tea.Cmd {
	a.save()
	a.enterHome()
	return nil
}

func (v *reviewView) update(a *App, msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		if p, isPaste := msg.(tea.PasteMsg); isPaste && v.input.Focused() {
			var cmd tea.Cmd
			v.input, cmd = v.input.Update(p)
			return cmd
		}
		return nil
	}
	if k.String() == "esc" {
		return v.leave(a)
	}
	if v.done {
		if k.String() == "enter" || k.String() == "q" || k.String() == "space" {
			return v.leave(a)
		}
		return nil
	}
	st := v.step()
	if v.answered {
		if k.String() == "enter" || k.String() == "space" {
			v.i++
			v.load(a)
			return v.focus()
		}
		return nil
	}
	if st.Kind == "type" {
		if k.String() == "enter" {
			in := strings.TrimSpace(v.input.Value())
			if in != "" {
				v.grade(a, st.Accepts(in))
				v.input.Blur()
			}
			return nil
		}
		if k.String() == "alt+a" || k.String() == "f2" {
			v.grade(a, false)
			v.input.Blur()
			return nil
		}
		var cmd tea.Cmd
		v.input, cmd = v.input.Update(k)
		return cmd
	}
	n := len(st.Choices)
	switch key := k.String(); key {
	case "up", "k":
		v.sel = (v.sel + n - 1) % n
	case "down", "j":
		v.sel = (v.sel + 1) % n
	case "enter", "space":
		v.grade(a, v.order[v.sel] == st.Correct)
	default:
		if d, err := strconv.Atoi(key); err == nil && d >= 1 && d <= n {
			v.sel = d - 1
			v.grade(a, v.order[v.sel] == st.Correct)
		}
	}
	return nil
}

func (v *reviewView) view(a *App) string {
	s := a.sty
	bodyH := a.h - 2
	w := min(a.w-4, 96)
	iw := w - 4
	var lines, keys []string
	right := ""
	switch {
	case len(v.ids) == 0:
		lines = []string{
			s.bold.Render("Nothing to review right now."), "",
			s.faint.Render(wrap("Quiz and type steps you complete become review cards. Each one comes back after 1, 3, 7, 14, 30 and 60 days while you keep getting it right, and resets to tomorrow when you miss it.", iw)),
		}
		keys = []string{"esc", "home"}
	case v.done:
		pct := 100 * v.right / len(v.ids)
		lines = []string{
			s.ok.Render("✓  Review done"), "",
			s.text.Render(fmt.Sprintf("%d of %d right", v.right, len(v.ids))) + "   " + s.bar(20, float64(pct)/100, s.green),
		}
		if v.best >= 3 {
			lines = append(lines, s.hot.Render(fmt.Sprintf("󰈸 best run x%d", v.best)))
		}
		lines = append(lines, "", s.faint.Render(plural(len(a.dueCards()), "card")+" still due"))
		keys = []string{"enter", "home"}
	default:
		st := v.step()
		right = s.faint.Render(fmt.Sprintf("card %d/%d", v.i+1, len(v.ids)))
		if tag := a.comboTag(v.combo); tag != "" {
			right = tag + "  " + right
		}
		r := a.renderer(iw)
		lines = append(lines,
			s.faint.Render(v.l.Track.Icon+"  "+v.l.Track.Title+" › "+v.l.Title),
			s.bar(iw, float64(v.i)/float64(len(v.ids)), s.accent), "",
			s.md(r, st.Prompt), "")
		if st.Kind == "type" {
			lines = append(lines, v.input.View(), "")
			if v.answered {
				if v.correct {
					lines = append(lines, s.ok.Render("✓ correct"))
				} else {
					lines = append(lines, s.bad.Render("✗ ")+s.faint.Render("answer: ")+s.code.Render(" "+st.Answer+" "))
				}
			}
		} else {
			for i, oi := range v.order {
				c := st.Choices[oi]
				num := fmt.Sprintf(" %d ", i+1)
				var row string
				switch {
				case v.answered && oi == st.Correct:
					row = s.ok.Render(" ✓ ") + " " + s.inline(c, s.ok, iw-6)
				case v.answered && i == v.sel:
					row = s.bad.Render(" ✗ ") + " " + s.inline(c, s.faint.Strikethrough(true), iw-6)
				case !v.answered && i == v.sel:
					row = s.badge.Padding(0).Render(num) + " " + s.inline(c, s.bold, iw-6)
				default:
					row = s.faint.Render(num) + " " + s.inline(c, s.text, iw-6)
				}
				lines = append(lines, indentRest(row, 5))
			}
		}
		switch {
		case v.answered:
			if st.Explain != "" {
				lines = append(lines, "", s.md(r, st.Explain))
			}
			keys = []string{"enter", "next card", "esc", "home"}
		case st.Kind == "type":
			keys = []string{"enter", "check", "alt+a", "give up", "esc", "home"}
		default:
			keys = []string{"↑↓/1-9", "choose", "enter", "pick", "esc", "home"}
		}
	}
	inner := strings.Join(lines, "\n")
	ih := lipgloss.Height(inner)
	// The mascot sits under the card when there's room.
	if a.st.Settings.Mascot && bodyH-2 >= ih+1+mascot.Height() && iw >= mascot.Width()+1+24 {
		inner += "\n\n" + a.sayFit(v.mood, a.mascotFrame(), v.say, iw, mascot.Height())
		ih = lipgloss.Height(inner)
	}
	h := min(bodyH, ih+2)
	box := s.panel("󰑓 Review", inner, w, h, true)
	v.box = [4]int{(a.w - w) / 2, 1 + (bodyH-h)/2, w, h}
	body := lipgloss.Place(a.w, bodyH, lipgloss.Center, lipgloss.Center, box)
	return a.header(s.faint.Render("spaced repetition"), right) + "\n" + body + "\n" + a.footerKeys(keys...)
}
