package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/eggs"
	"github.com/josephkim-arch/omalearn/v2/internal/fx"
	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
	"github.com/josephkim-arch/omalearn/v2/internal/sandbox"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

func hasSweepItem(a *App) bool {
	for _, it := range a.fx.items {
		if it.sweep {
			return true
		}
	}
	return false
}

// answerRect is card rect r without its question box (whose border is "━").
func answerRect(r [4]int, qH int) [4]int { return [4]int{r[0], r[1] + qH, r[2], r[3] - qH} }

func assertNoSweepBarInRect(t *testing.T, label, composed string, r [4]int) {
	t.Helper()
	if r[2] <= 0 || r[3] <= 0 {
		t.Fatalf("%s: empty rect %v", label, r)
	}
	rows := strings.Split(plain(composed), "\n")
	for y := r[1]; y < r[1]+r[3] && y < len(rows); y++ {
		seg := xansi.Cut(rows[y], r[0], r[0]+r[2])
		if strings.Contains(seg, "━") {
			t.Errorf("%s: stale sweep '━' found inside card rect %v at row %d: %q", label, r, y, seg)
		}
	}
}

func TestStaleSweepClearedOnAdvance(t *testing.T) {
	testSizes := [][2]int{{60, 18}, {80, 24}, {120, 36}}

	t.Run("lesson", func(t *testing.T) {
		// basics-03-help has quiz (step 1) -> do (step 2) and type (step 3) -> quiz (step 4).
		l := curriculum(t).Lesson("basics-03-help")
		if l == nil || len(l.Steps) < 5 {
			t.Fatalf("unexpected basics-03-help lesson: %v", l)
		}
		for _, sz := range testSizes {
			w, h := sz[0], sz[1]
			for _, startStep := range []int{1, 3} {
				a := newApp(t, w, h, func(st *progress.State) { st.Settings.Effects = true })
				openStep(a, l, startStep)
				settle(t, a)
				_ = a.View().Content

				// Solve the current step so the bottom-border EdgeSweep starts.
				a.ls.solve(a)
				if !hasSweepItem(a) {
					t.Fatalf("%dx%d step %d: solve did not create sweep item", w, h, startStep)
				}
				// Advance 150ms into the sweep and confirm it is actively painting the solved card's bottom border.
				a.advance(150 * time.Millisecond)
				mid := strings.Split(plain(a.View().Content), "\n")
				sr := a.ls.cardRect
				bot := xansi.Cut(mid[sr[1]+sr[3]-1], sr[0], sr[0]+sr[2])
				if !strings.Contains(bot, "━") {
					t.Fatalf("%dx%d step %d: expected active sweep '━' on solved card bottom border at 150ms, got %q", w, h, startStep, bot)
				}

				// Press enter to advance to the next step while the sweep is mid-flight.
				a.Update(key("enter"))
				if a.ls.step != startStep+1 {
					t.Fatalf("%dx%d: expected advance from step %d to %d, got %d", w, h, startStep, startStep+1, a.ls.step)
				}
				if hasSweepItem(a) {
					t.Fatalf("%dx%d step %d->%d: sweep item survived enter()", w, h, startStep, startStep+1)
				}
				// Clear prep busy if the next step is a do step so full card renders.
				a.Update(prepDoneMsg{step: a.ls.step})
				composed := a.View().Content
				assertNoSweepBarInRect(t, fmt.Sprintf("lesson %dx%d step %d->%d", w, h, startStep, startStep+1), composed, answerRect(a.ls.cardRect, a.ls.qH))

				// One more tick must also remain clean.
				a.advance(50 * time.Millisecond)
				assertNoSweepBarInRect(t, fmt.Sprintf("lesson %dx%d step %d->%d +50ms", w, h, startStep, startStep+1), a.View().Content, answerRect(a.ls.cardRect, a.ls.qH))
			}
		}
	})

	t.Run("review_quiz", func(t *testing.T) {
		cur := curriculum(t)
		var quizCards []string
		for _, tr := range cur.Tracks {
			for _, l := range tr.Lessons {
				for i := range l.Steps {
					if l.Steps[i].Kind == "quiz" && l.Steps[i].IsCard() {
						quizCards = append(quizCards, lesson.CardID(l, i))
						if len(quizCards) >= 2 {
							break
						}
					}
				}
				if len(quizCards) >= 2 {
					break
				}
			}
			if len(quizCards) >= 2 {
				break
			}
		}
		if len(quizCards) < 2 {
			t.Fatal("need at least 2 quiz review cards")
		}
		today := time.Now().Format("2006-01-02")

		for _, sz := range testSizes {
			w, h := sz[0], sz[1]
			a := newApp(t, w, h, func(st *progress.State) {
				st.Settings.Effects = true
				for _, cid := range quizCards {
					st.Cards[cid] = &progress.Card{Box: 1, Due: today}
				}
			})
			a.openReview()
			settle(t, a)
			_ = a.View().Content

			// Pick the correct choice on the first review quiz card.
			st := a.rv.step()
			pickRow := -1
			for row, orig := range a.rv.order {
				if orig == st.Correct {
					pickRow = row
					break
				}
			}
			if pickRow < 0 {
				t.Fatalf("correct choice not found in review order")
			}
			a.Update(key(strconv.Itoa(pickRow + 1)))
			if !a.rv.answered || !a.rv.correct {
				t.Fatalf("%dx%d: review quiz pick did not mark correct", w, h)
			}
			if !hasSweepItem(a) {
				t.Fatalf("%dx%d: review quiz correct answer did not start sweep", w, h)
			}

			// Advance 150ms into the sweep and verify it is active on the answered card.
			a.advance(150 * time.Millisecond)
			mid := strings.Split(plain(a.View().Content), "\n")
			sr := a.rv.box
			bot := xansi.Cut(mid[sr[1]+sr[3]-1], sr[0], sr[0]+sr[2])
			if !strings.Contains(bot, "━") {
				t.Fatalf("%dx%d review: expected active sweep '━' at 150ms, got %q", w, h, bot)
			}

			// Advance to the next review card with enter.
			a.Update(key("enter"))
			if a.rv.i != 1 {
				t.Fatalf("%dx%d review: expected card index 1, got %d", w, h, a.rv.i)
			}
			if hasSweepItem(a) {
				t.Fatalf("%dx%d review: sweep item survived load()", w, h)
			}
			assertNoSweepBarInRect(t, fmt.Sprintf("review %dx%d next card", w, h), a.View().Content, answerRect(a.rv.box, a.rv.qH))
			a.advance(50 * time.Millisecond)
			assertNoSweepBarInRect(t, fmt.Sprintf("review %dx%d next card +50ms", w, h), a.View().Content, answerRect(a.rv.box, a.rv.qH))
		}
	})

	t.Run("compose_guard_skips_mismatched_sweep", func(t *testing.T) {
		a := newApp(t, 80, 24, func(st *progress.State) { st.Settings.Effects = true })
		l, i := findStep(t, "do")
		openStep(a, l, i)
		settle(t, a)
		_ = a.View().Content
		r := a.ls.cardRect

		// Inject a stale sweep aimed at an interior row (not the current card's bottom border).
		es := fx.NewEdgeSweep(r[2], a.sty.green, a.sty.accent)
		a.fx.items = append(a.fx.items, &fxItem{
			e:     es,
			x:     r[0],
			y:     r[1] + r[3] - 3, // interior divider row, NOT r[1]+r[3]-1
			w:     r[2],
			h:     1,
			sweep: true,
		})
		a.advance(150 * time.Millisecond)
		assertNoSweepBarInRect(t, "mismatched sweep row", a.View().Content, answerRect(r, a.ls.qH))
	})
}

func TestAutoRevealedHintMarksHinted(t *testing.T) {
	t.Run("do_two_stalls", func(t *testing.T) {
		a := newApp(t, 100, 30, nil)
		l, i := findStepWith(t, "do", func(s *lesson.Step) bool {
			return strings.TrimSpace(s.Hint) != "" && strings.Fields(s.Answer)[0] != ""
		})
		openStep(a, l, i)
		a.combo = 5
		cmd := strings.Fields(l.Steps[i].Answer)[0] // counts as an attempt, exits 0, fails checks

		a.Update(runDoneMsg{v: a.ls, res: sandbox.Result{Command: cmd, Code: 0}})
		a.Update(runDoneMsg{v: a.ls, res: sandbox.Result{Command: cmd, Code: 0}})
		if !a.ls.showHint || !a.ls.hinted[i] {
			t.Fatalf("after 2 stalls: showHint=%v hinted=%v, want true/true", a.ls.showHint, a.ls.hinted[i])
		}
		if a.combo != 5 || a.ls.missed[i] || a.st.Stat("hints") != 0 {
			t.Fatalf("auto-reveal should not charge a miss: combo=%d missed=%v hints=%d", a.combo, a.ls.missed[i], a.st.Stat("hints"))
		}

		// Toggling the auto-revealed hint off and back on must not falsely charge a miss or break combo.
		a.Update(key("alt+h"))
		if a.ls.showHint {
			t.Fatalf("first alt+h should hide auto-revealed hint")
		}
		a.Update(key("alt+h"))
		if !a.ls.showHint {
			t.Fatalf("second alt+h should re-show hint")
		}
		if a.combo != 5 || a.ls.missed[i] || a.st.Stat("hints") != 0 {
			t.Fatalf("re-showing auto-revealed hint charged a miss: combo=%d missed=%v hints=%d", a.combo, a.ls.missed[i], a.st.Stat("hints"))
		}
	})

	t.Run("type_two_misses", func(t *testing.T) {
		a := newApp(t, 100, 30, nil)
		l, i := findStepWith(t, "type", func(s *lesson.Step) bool {
			return strings.TrimSpace(s.Hint) != ""
		})
		openStep(a, l, i)

		typeText(a, "wrong1")
		a.Update(key("enter"))
		a.ls.input.SetValue("wrong2")
		a.Update(key("enter"))
		if !a.ls.showHint || !a.ls.hinted[i] {
			t.Fatalf("type after 2 misses: showHint=%v hinted=%v, want true/true", a.ls.showHint, a.ls.hinted[i])
		}
		hintsBefore := a.st.Stat("hints")
		a.Update(key("alt+h")) // hide
		a.Update(key("alt+h")) // show again
		if a.st.Stat("hints") != hintsBefore {
			t.Fatalf("re-showing auto-revealed hint incremented hints stat from %d to %d", hintsBefore, a.st.Stat("hints"))
		}
	})

	t.Run("quiz_two_misses", func(t *testing.T) {
		a := newApp(t, 100, 30, nil)
		tr := &lesson.Track{ID: "t", Title: "Test", Icon: "x"}
		l := &lesson.Lesson{
			ID:    "t-quiz-hint",
			Title: "Quiz Hint",
			Track: tr,
			Steps: []lesson.Step{
				{
					Kind:    "quiz",
					Prompt:  "Pick one",
					Hint:    "Think carefully.",
					Choices: []string{"wrong 1", "right", "wrong 2"},
					Correct: 1,
				},
			},
		}
		openStep(a, l, 0)
		st := &l.Steps[0]
		picked := 0
		for row, orig := range a.ls.order {
			if orig == st.Correct {
				continue
			}
			a.Update(key(strconv.Itoa(row + 1)))
			picked++
			if picked == 2 {
				break
			}
		}
		if !a.ls.showHint || !a.ls.hinted[0] {
			t.Fatalf("quiz after 2 misses: showHint=%v hinted=%v, want true/true", a.ls.showHint, a.ls.hinted[0])
		}
		hintsBefore := a.st.Stat("hints")
		a.Update(key("alt+h")) // hide
		a.Update(key("alt+h")) // show again
		if a.st.Stat("hints") != hintsBefore {
			t.Fatalf("re-showing auto-revealed quiz hint incremented hints stat from %d to %d", hintsBefore, a.st.Stat("hints"))
		}
	})
}

func TestPrepCancelOnLeaveAndReenter(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	l, i := findStep(t, "do")
	a.openLesson(l)
	a.ls.enter(a, i)
	if a.ls.prepCancel == nil {
		t.Fatal("entering do step did not set prepCancel")
	}

	// Entering another step cancels the previous prepCancel.
	cancelled := false
	a.ls.prepCancel = func() { cancelled = true }
	a.ls.enter(a, i)
	if !cancelled {
		t.Fatal("enter() did not cancel prior prepCancel")
	}

	// leave() cancels the active prepCancel and clears it.
	cancelled = false
	a.ls.prepCancel = func() { cancelled = true }
	a.ls.leave(a)
	if !cancelled || a.ls.prepCancel != nil {
		t.Fatalf("leave() cancelled=%v prepCancel=%v", cancelled, a.ls.prepCancel)
	}

	// Cancelling prepCmdContext aborts slow setup without marking setup-0 complete.
	if !sandbox.Available() {
		return
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	box, err := sandbox.Open("prep-cancel-test")
	if err != nil {
		t.Fatal(err)
	}
	slowLesson := &lesson.Lesson{
		ID: "prep-cancel-test",
		Steps: []lesson.Step{
			{Kind: "do", Setup: []string{"sleep 8"}, Answer: "true"},
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	start := time.Now()
	_ = prepCmdContext(ctx, nil, box, slowLesson, 0, false)()
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("cancelled prepCmdContext took %v", d)
	}
	if box.Get("setup-0") != "" {
		t.Fatalf("cancelled prep marked setup-0=%q, want empty", box.Get("setup-0"))
	}
}

func TestAllDoAnswersClean(t *testing.T) {
	cur := curriculum(t)
	pal := theme.Load()
	n := 0
	for _, tr := range cur.Tracks {
		for _, l := range tr.Lessons {
			for i := range l.Steps {
				s := &l.Steps[i]
				if s.Kind != "do" {
					continue
				}
				n++
				ans := s.Answer
				line := strings.TrimSpace(ans)
				loc := fmt.Sprintf("%s step %d (%q)", l.ID, i+1, ans)
				if line == "" {
					t.Errorf("%s: empty do answer", loc)
					continue
				}
				if strings.ContainsAny(ans, "\r\n") {
					t.Errorf("%s: answer contains newline", loc)
				}
				if line == "clear" || line == "exit" {
					t.Errorf("%s: answer trips built-in shell intercept %q", loc, line)
				}
				if isInteractiveCmd(line) {
					t.Errorf("%s: answer trips isInteractiveCmd", loc)
				}
				if e, ok := eggs.Match(line, pal, 0); ok {
					t.Errorf("%s: answer trips eggs.Match (%q)", loc, e.ID)
				}
				if !isAttempt(line, ans) {
					t.Errorf("%s: isAttempt(ans, ans) is false", loc)
				}
			}
		}
	}
	if n != 181 {
		t.Errorf("checked %d do answers, expected 181", n)
	}
}
