package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
)

var dockSizes = [][2]int{{60, 18}, {70, 20}, {80, 24}, {100, 30}, {120, 24}, {120, 36}, {140, 52}, {180, 50}}

// chromeTouched names the docked header, footer or shell keys when they differ
// between two frames.
func chromeTouched(a *App, got, want string) string {
	g, w := lines(got), lines(want)
	rows := map[string][4]int{"header": a.fx.head, "footer": a.fx.foot}
	if a.scr == scrLesson && a.ls.guide == 0 && a.ls.cur().Kind == "do" {
		rows["shell keys"] = [4]int{a.fx.foot[0], a.ls.footY - 1, a.fx.foot[2], 1}
	}
	for name, r := range rows {
		if r[2] > 0 && !slices.Equal(styledCells(g[r[1]], r[0], r[0]+r[2]), styledCells(w[r[1]], r[0], r[0]+r[2])) {
			return name
		}
	}
	return ""
}

// Every screen's header sits directly on its content and its footer directly
// under it, in the content's columns, with no stats beside the crumb.
func TestChromeDocked(t *testing.T) {
	ql, qi := findStep(t, "quiz")
	for _, sz := range dockSizes {
		w, h := sz[0], sz[1]
		a := newApp(t, w, h, func(st *progress.State) {
			st.Cards[lesson.CardID(ql, qi)] = &progress.Card{Box: 1, Due: "2000-01-01"}
			st.Streak, st.LastActive = 2, time.Now().Format("2006-01-02")
		})
		check := func(name, crumb string) {
			t.Helper()
			name = fmt.Sprintf("%dx%d %s", w, h, name)
			f := a.render()
			checkFrame(t, name, f, w, h, false)
			rows := lines(plain(normalize(f, w, h)))
			top, bot := a.fx.head, a.fx.foot
			if top[2] == 0 {
				if crumb != "" {
					t.Errorf("%s: no header", name)
				}
			} else {
				if got := strings.TrimSpace(string([]rune(rows[top[1]])[top[0]:])); got != strings.TrimSpace("omalearn  "+crumb) {
					t.Errorf("%s: header %q, want just %q", name, got, crumb)
				}
				if under := string([]rune(rows[top[1]+1])[top[0]:]); strings.TrimSpace(under) == "" {
					t.Errorf("%s: blank row under the header", name)
				}
			}
			if !strings.Contains(rows[bot[1]], "enter") && !strings.Contains(rows[bot[1]], "esc") {
				t.Errorf("%s: footer row %d = %q", name, bot[1], rows[bot[1]])
			}
			if a.scr != scrLesson && a.scr != scrReview && strings.TrimSpace(rows[bot[1]-1]) == "" {
				t.Errorf("%s: blank row above the footer", name)
			}
			if above := bot[1] + 1; above < h && a.scr != scrHome && a.scr != scrArcade && a.scr != scrReview {
				if rest := strings.TrimSpace(strings.Join(rows[above:], "")); rest != "" {
					t.Errorf("%s: content under the footer: %q", name, rest)
				}
			}
		}
		home := subtitle
		if strings.Contains(plain(a.render()), "██╔") { // the logo is the header
			home = ""
		}
		check("home", home)
		a.openTracks()
		check("tracks", "Tracks")
		a.focusL = true
		check("lessons", "Tracks › "+a.curTrack().Title)
		a.openOptions()
		check("options", "󰘮 options")
		a.openCheats()
		check("cheats", "󰍉 cheat sheet")
		a.openArcade()
		check("arcade", "󰊗 arcade")
		a.openReview()
		check("review", "󰑓 review")
		a.rv.done = true
		check("review done", "󰑓 review")
		a.rv.ids = nil
		check("review empty", "󰑓 review")
		l := a.cur.Lesson("basics-01-navigate")
		crumb := l.Track.Icon + " " + l.Track.Title + " › " + l.Title
		openStep(a, l, 0)
		check("lesson", crumb)
		a.Update(key("alt+g"))
		if w < 70 {
			check("guide", "… › "+l.Title+" › Guide")
		} else {
			check("guide", crumb+" › Guide")
		}
		a.Update(key("alt+g"))
		a.scr = scrDone
		check("done", crumb)
		if h <= 24 && w <= 80 { // a full screen loses nothing to the dock
			a.openCheats()
			a.render()
			if a.fx.head[1] != 0 || a.fx.foot[1] != h-1 {
				t.Errorf("%dx%d cheats: header on row %d, footer on row %d", w, h, a.fx.head[1], a.fx.foot[1])
			}
		}
	}
}

// The lesson footer never moves while a step is open, whatever the card does:
// a practice card grows above it, the others are measured for it (an explore
// card once its output is in).
func TestLessonFooterStaysPut(t *testing.T) {
	for _, sz := range dockSizes {
		a := newApp(t, sz[0], sz[1], func(s *progress.State) { s.Settings.Effects = false })
		_, y0, _, maxH := stage(a.w, a.h)
		shellStates(t, a, func(state string) {
			a.render()
			if want := 2 + y0 + maxH; a.fx.foot[1] != want {
				t.Errorf("%dx%d %s: footer on row %d, want %d", a.w, a.h, state, a.fx.foot[1], want)
			}
		})
		for _, tr := range a.cur.Tracks {
			for _, l := range tr.Lessons {
				for i, st := range l.Steps {
					if st.Kind == "do" {
						continue
					}
					openStep(a, l, i)
					a.render()
					row, r := a.fx.foot[1], a.ls.cardRect
					if r[1]+r[3] > row {
						t.Fatalf("%dx%d %s step %d: card %v under the footer %d", a.w, a.h, l.ID, i+1, r, row)
					}
					at := func(state string) {
						t.Helper()
						if a.render(); a.fx.foot[1] != row {
							t.Errorf("%dx%d %s step %d %s: footer moved from row %d to %d", a.w, a.h, l.ID, i+1, state, row, a.fx.foot[1])
						}
					}
					switch st.Kind {
					case "quiz":
						pickQuiz(a, false)
						at("wrong")
						pickQuiz(a, false)
					case "type":
						typeText(a, strings.Fields(st.Answer)[0]+" -wrong")
						a.Update(key("enter"))
					}
					at("wrong again")
					a.Update(key("alt+h"))
					at("hint")
					a.Update(key("alt+a"))
					at("answer")
					a.ls.solve(a)
					at("solved")
				}
			}
		}
	}
}

// Nor does Review's, through a near miss, a miss or a right answer.
func TestReviewFooterStaysPut(t *testing.T) {
	for _, sz := range dockSizes {
		for _, tr := range curriculum(t).Tracks {
			l := tr.Lessons[0]
			for i, st := range l.Steps {
				if !st.IsCard() {
					continue
				}
				for _, right := range []bool{true, false} {
					a := newApp(t, sz[0], sz[1], func(s *progress.State) {
						s.Settings.Effects = false
						s.Cards[lesson.CardID(l, i)] = &progress.Card{Box: 2, Due: "2000-01-01"}
					})
					a.openReview()
					a.render()
					row := a.fx.foot[1]
					if st.Kind == "type" {
						a.rv.lastTyped = strings.Fields(st.Answer)[0] + " --wrong"
					}
					a.rv.grade(a, right)
					if a.render(); a.fx.foot[1] != row {
						t.Errorf("%dx%d %s step %d right=%v: footer moved from row %d to %d", a.w, a.h, l.ID, i+1, right, row, a.fx.foot[1])
					}
				}
			}
		}
	}
}

// Celebrations, the Done banner and toasts stay off the docked header, footer
// and shell keys on every screen and size.
func TestChromeKeptClear(t *testing.T) {
	for _, sz := range dockSizes {
		for _, name := range []string{"do", "quiz", "done", "home", "arcade"} {
			a := newApp(t, sz[0], sz[1], func(s *progress.State) { s.Settings.Effects = true })
			switch name {
			case "do", "quiz":
				l, i := findStep(t, name)
				openStep(a, l, i)
				a.ls.solve(a)
			case "done":
				l := a.cur.Lesson("basics-01-navigate")
				openStep(a, l, len(l.Steps)-1)
				a.scr = scrDone
				a.celebrate("track", "TRACK COMPLETE", l.Title)
			case "home":
				a.enterHome()
			case "arcade":
				a.openArcade()
			}
			a.toast("NEW BEST", "*", "Toast Title Here", "a description long enough to wrap onto a second line", a.sty.yellow)
			for i := range 60 {
				a.advance(50 * time.Millisecond)
				got := a.View().Content
				items, banners, toasts := a.fx.items, a.fx.banners, a.fx.toasts
				a.fx.items, a.fx.banners, a.fx.toasts = nil, nil, nil
				want := a.View().Content
				a.fx.items, a.fx.banners, a.fx.toasts = items, banners, toasts
				if c := chromeTouched(a, got, want); c != "" {
					t.Errorf("%dx%d %s frame %d: effects on the %s:\n%s", sz[0], sz[1], name, i, c, plain(got))
					break
				}
			}
		}
	}
}
