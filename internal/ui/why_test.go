package ui

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
)

func TestWhyNoSpoilers(t *testing.T) {
	cur := curriculum(t)
	checked := 0
	for _, tr := range cur.Tracks {
		for _, l := range tr.Lessons {
			for si := range l.Steps {
				st := &l.Steps[si]
				if st.Kind != "quiz" || len(st.Why) == 0 {
					continue
				}
				checked++
				if len(st.Why) != len(st.Choices) {
					t.Errorf("%s#%d: len(Why)=%d, want %d", l.ID, si, len(st.Why), len(st.Choices))
					continue
				}
				if st.Why[st.Correct] != "" {
					t.Errorf("%s#%d: Why[%d] (correct) = %q, want empty", l.ID, si, st.Correct, st.Why[st.Correct])
				}

				ans := strings.TrimSpace(st.Choices[st.Correct])
				ansPlain := strings.TrimSpace(strings.ReplaceAll(ans, "`", ""))
				ansLow := strings.ToLower(ans)
				ansPlainLow := strings.ToLower(ansPlain)

				for ci, w := range st.Why {
					if ci == st.Correct {
						continue
					}
					if strings.TrimSpace(w) == "" {
						t.Errorf("%s#%d: Why[%d] (distractor %q) is empty", l.ID, si, ci, st.Choices[ci])
						continue
					}
					if strings.ContainsAny(w, "\r\n") {
						t.Errorf("%s#%d: Why[%d] must be single-line: %q", l.ID, si, ci, w)
					}
					if n := utf8.RuneCountInString(w); n > 96 {
						t.Errorf("%s#%d: Why[%d] exceeds 96 runes (%d): %q", l.ID, si, ci, n, w)
					}
					wLow := strings.ToLower(w)
					if utf8.RuneCountInString(ans) >= 5 && strings.Contains(wLow, ansLow) {
						t.Errorf("%s#%d: Why[%d] spoils correct choice %q: %q", l.ID, si, ci, ans, w)
					} else if ansPlain != ans && utf8.RuneCountInString(ansPlain) >= 5 && strings.Contains(wLow, ansPlainLow) {
						t.Errorf("%s#%d: Why[%d] spoils correct choice %q: %q", l.ID, si, ci, ansPlain, w)
					}
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("expected at least one quiz with why entries")
	}
}

func TestWhyBasicsAndTextCoverage(t *testing.T) {
	cur := curriculum(t)
	wantTracks := map[string]bool{"basics": true, "text": true}
	seenTracks := map[string]bool{}
	quizzes := 0

	// 60-col card strip text width: cardW(60)=58, iw=54, minus rule("▌ "=2) and mascot chip("[◕‿◕] "=6) = 46.
	const stripW60 = 46

	for _, tr := range cur.Tracks {
		if !wantTracks[tr.ID] {
			continue
		}
		seenTracks[tr.ID] = true
		for _, l := range tr.Lessons {
			for si := range l.Steps {
				st := &l.Steps[si]
				if st.Kind != "quiz" {
					continue
				}
				quizzes++
				if len(st.Why) != len(st.Choices) {
					t.Errorf("%s#%d: len(Why)=%d, want %d", l.ID, si, len(st.Why), len(st.Choices))
					continue
				}
				for ci, w := range st.Why {
					if ci == st.Correct {
						continue
					}
					if n := len(lines(wrap("✗ "+w, stripW60))); n > 2 {
						t.Errorf("%s#%d: Why[%d] wraps to %d rows at 60 cols (want <= 2): %q", l.ID, si, ci, n, w)
					}
				}
			}
		}
	}

	for id := range wantTracks {
		if !seenTracks[id] {
			t.Errorf("track %q not found in curriculum", id)
		}
	}
	if quizzes != 11 {
		t.Errorf("basics+text quiz count = %d, want 11", quizzes)
	}

	// Verify basics-01-navigate step 3 (index 2) Tab note reflects practice-shell command completion and fits <= 2 lines @ 74 cols.
	nav := cur.Lesson("basics-01-navigate")
	if nav == nil || len(nav.Steps) <= 2 {
		t.Fatal("basics-01-navigate step 3 missing")
	}
	note := nav.Steps[2].Note
	if strings.Contains(strings.ToLower(note), "in your own terminal") {
		t.Errorf("basics-01-navigate#2 note still claims command Tab completion is only in user's own terminal: %q", note)
	}
	a := newApp(t, 80, 24, nil)
	if n := len(a.prose(74, note, "note")); n > 2 {
		t.Errorf("basics-01-navigate#2 note renders to %d lines at 74 cols (want <= 2): %q", n, note)
	}
}

func TestWhyAll81QuizzesCovered(t *testing.T) {
	cur := curriculum(t)
	if len(cur.Tracks) != 13 {
		t.Fatalf("track count = %d, want 13", len(cur.Tracks))
	}

	// 60-col lesson strip width (46) and 60-col indented review why width (44: 54 - 2 rule - 6 chip - 2 indent).
	const (
		lessonStripW60 = 46
		reviewStripW60 = 44
	)

	quizzes := 0
	for _, tr := range cur.Tracks {
		for _, l := range tr.Lessons {
			for si := range l.Steps {
				st := &l.Steps[si]
				if st.Kind != "quiz" {
					continue
				}
				quizzes++
				if len(st.Why) != len(st.Choices) {
					t.Errorf("%s#%d: len(Why)=%d, want %d", l.ID, si, len(st.Why), len(st.Choices))
					continue
				}
				if st.Why[st.Correct] != "" {
					t.Errorf("%s#%d: Why[%d] (correct) = %q, want empty", l.ID, si, st.Correct, st.Why[st.Correct])
				}

				ans := strings.TrimSpace(st.Choices[st.Correct])
				ansPlain := strings.TrimSpace(strings.ReplaceAll(ans, "`", ""))
				ansLow := strings.ToLower(ans)
				ansPlainLow := strings.ToLower(ansPlain)

				for ci, w := range st.Why {
					if ci == st.Correct {
						continue
					}
					if strings.TrimSpace(w) == "" {
						t.Errorf("%s#%d: Why[%d] (distractor %q) is empty", l.ID, si, ci, st.Choices[ci])
						continue
					}
					if strings.ContainsAny(w, "\r\n") {
						t.Errorf("%s#%d: Why[%d] must be single-line: %q", l.ID, si, ci, w)
					}
					if n := utf8.RuneCountInString(w); n > 96 {
						t.Errorf("%s#%d: Why[%d] exceeds 96 runes (%d): %q", l.ID, si, ci, n, w)
					}
					wLow := strings.ToLower(w)
					if utf8.RuneCountInString(ans) >= 5 && strings.Contains(wLow, ansLow) {
						t.Errorf("%s#%d: Why[%d] spoils correct choice %q: %q", l.ID, si, ci, ans, w)
					} else if ansPlain != ans && utf8.RuneCountInString(ansPlain) >= 5 && strings.Contains(wLow, ansPlainLow) {
						t.Errorf("%s#%d: Why[%d] spoils correct choice %q: %q", l.ID, si, ci, ansPlain, w)
					}
					if n := len(lines(wrap("✗ "+w, lessonStripW60))); n > 2 {
						t.Errorf("%s#%d: Why[%d] wraps to %d rows at 60 cols (lesson strip, want <= 2): %q", l.ID, si, ci, n, w)
					}
					if n := len(lines(wrap(w, reviewStripW60))); n > 2 {
						t.Errorf("%s#%d: Why[%d] wraps to %d rows at 60 cols (review strip, want <= 2): %q", l.ID, si, ci, n, w)
					}
				}
			}
		}
	}
	if quizzes != 81 {
		t.Errorf("total quiz count = %d, want 81", quizzes)
	}
}

func TestWhyFollowsShuffleReview(t *testing.T) {
	fs := fstest.MapFS{
		"lessons/tracks.toml": &fstest.MapFile{Data: []byte(`
[[track]]
id = "syn"
title = "Synthetic"
icon = ">"
blurb = "test"
level = "Beginner"
`)},
		"lessons/syn/01-quiz.toml": &fstest.MapFile{Data: []byte(`
id = "syn-01-quiz"
title = "Synthetic Quiz"
level = "Beginner"
summary = "test"

[[step]]
kind = "quiz"
prompt = "Pick the right sentinel."
choices = ["Right choice", "Distractor Alpha", "Distractor Beta", "Distractor Gamma"]
correct = 0
why = ["", "SENTINEL_WHY_ALPHA", "SENTINEL_WHY_BETA", "SENTINEL_WHY_GAMMA"]
explain = "SENTINEL_EXPLAIN_BODY"
`)},
	}
	cur, err := lesson.Load(fs, "lessons")
	if err != nil {
		t.Fatalf("load synthetic curriculum: %v", err)
	}
	const cid = "syn-01-quiz#0"
	sentinels := []string{"", "SENTINEL_WHY_ALPHA", "SENTINEL_WHY_BETA", "SENTINEL_WHY_GAMMA"}

	perms := map[string]bool{}
	for seed := uint64(1); seed <= 50; seed++ {
		for pickRow := 0; pickRow < 4; pickRow++ {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			t.Setenv("XDG_CACHE_HOME", t.TempDir())
			st := progress.Load()
			st.Cards[cid] = &progress.Card{Box: 2, Due: "2000-01-01"}
			a := New(cur, st, Config{Version: "test", Intro: "off"})
			a.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			a.openReview()
			a.rv.rng = rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
			a.rv.ids = []string{cid}
			a.rv.i = 0
			a.rv.load(a)

			order := append([]int(nil), a.rv.order...)
			perms[fmt.Sprint(order)] = true
			orig := order[pickRow]

			a.Update(key(strconv.Itoa(pickRow + 1)))
			if !a.rv.answered {
				t.Fatalf("seed=%d row=%d: expected answered", seed, pickRow)
			}
			frame := plain(a.render())

			if orig == 0 {
				if !a.rv.correct {
					t.Fatalf("seed=%d row=%d: picking correct choice marked wrong", seed, pickRow)
				}
				for _, s := range sentinels[1:] {
					if strings.Contains(frame, s) {
						t.Errorf("seed=%d row=%d: correct pick showed distractor why %q:\n%s", seed, pickRow, s, frame)
					}
				}
				continue
			}

			if a.rv.correct {
				t.Fatalf("seed=%d row=%d (orig=%d): wrong pick marked correct", seed, pickRow, orig)
			}
			wantWhy := sentinels[orig]
			whyIdx := strings.Index(frame, wantWhy)
			if whyIdx < 0 {
				t.Fatalf("seed=%d row=%d (orig=%d): missing expected why %q:\n%s", seed, pickRow, orig, wantWhy, frame)
			}
			for oi, s := range sentinels {
				if oi == 0 || oi == orig {
					continue
				}
				if strings.Contains(frame, s) {
					t.Errorf("seed=%d row=%d (orig=%d): leaked other distractor why %q:\n%s", seed, pickRow, orig, s, frame)
				}
			}
			fbIdx := strings.Index(frame, "Not quite")
			expIdx := strings.Index(frame, "SENTINEL_EXPLAIN_BODY")
			if fbIdx < 0 || expIdx < 0 || !(fbIdx < whyIdx && whyIdx < expIdx) {
				t.Errorf("seed=%d row=%d: expected Not quite (%d) < why (%d) < explain (%d):\n%s",
					seed, pickRow, fbIdx, whyIdx, expIdx, frame)
			}
		}
	}
	if len(perms) < 10 {
		t.Errorf("expected diverse shuffle orders across 50 seeds, got only %d", len(perms))
	}
}

func TestReviewWhyShown(t *testing.T) {
	cur := curriculum(t)

	// 1. Concrete ordering check on a real curriculum quiz at 80×24.
	qL := cur.Lesson("basics-03-help")
	if qL == nil || len(qL.Steps) <= 1 || qL.Steps[1].Kind != "quiz" {
		t.Fatal("missing basics-03-help#1 quiz")
	}
	qID := lesson.CardID(qL, 1)
	a := newApp(t, 80, 24, func(st *progress.State) {
		st.Cards[qID] = &progress.Card{Box: 2, Due: "2000-01-01"}
	})
	a.openReview()
	a.rv.ids = []string{qID}
	a.rv.i = 0
	a.rv.load(a)

	st := a.rv.step()
	wrongRow := -1
	for r, orig := range a.rv.order {
		if orig != st.Correct {
			wrongRow = r
			break
		}
	}
	if wrongRow < 0 {
		t.Fatal("no wrong choice found")
	}
	wantWhy := st.Why[a.rv.order[wrongRow]]
	a.Update(key(strconv.Itoa(wrongRow + 1)))
	f80 := plain(a.render())
	checkFrame(t, "80x24 review quiz why", a.render(), 80, 24, false)

	fbIdx := strings.Index(f80, "Not quite")
	// 80×24 has iw=72, rule=2, chip+space=6, indent=2 -> whyW = 62.
	whyFirst := lines(wrap(wantWhy, 62))[0]
	whyIdx := strings.Index(f80, whyFirst)
	expFirst := strings.TrimSpace(plain(a.rv.renderExplain(a, qID, 70, st.Explain)[0]))
	expIdx := strings.Index(f80, expFirst)
	if fbIdx < 0 || whyIdx < 0 || expIdx < 0 || !(fbIdx < whyIdx && whyIdx < expIdx) {
		t.Fatalf("expected Not quite (%d) < why %q (%d) < explain %q (%d):\n%s",
			fbIdx, whyFirst, whyIdx, expFirst, expIdx, f80)
	}

	// 2. Sweep ALL 81 quizzes at 60×18 picking a wrong distractor: verify exact Why is visible
	//    on the initial frame AND every line of st.Explain stays reachable with 0 clipped.
	checked := 0
	for _, tr := range cur.Tracks {
		for _, l := range tr.Lessons {
			for si := range l.Steps {
				step := &l.Steps[si]
				if step.Kind != "quiz" || !step.IsCard() {
					continue
				}
				checked++
				cid := lesson.CardID(l, si)
				app := newApp(t, 60, 18, func(s *progress.State) {
					s.Cards[cid] = &progress.Card{Box: 2, Due: "2000-01-01"}
				})
				app.openReview()
				app.rv.ids = []string{cid}
				app.rv.i = 0
				app.rv.load(app)

				row := -1
				for r, orig := range app.rv.order {
					if orig != step.Correct {
						row = r
						break
					}
				}
				orig := app.rv.order[row]
				app.Update(key(strconv.Itoa(row + 1)))

				f0 := app.render()
				checkFrame(t, "60x18 review why "+cid, f0, 60, 18, false)
				p0 := plain(f0)

				w, _ := app.rv.cardDims(app)
				// 60×18 with mascot on: iw=54, rule=2, chip+space=6, why indent=2 -> whyW = 44.
				whyW := max(1, w-4-2-6-2)
				for _, wl := range lines(wrap(step.Why[orig], whyW)) {
					if !strings.Contains(p0, wl) {
						t.Errorf("60x18 %s: distractor why line %q not visible:\n%s", cid, wl, p0)
					}
				}

				if strings.TrimSpace(step.Explain) == "" {
					continue
				}
				if app.rv.explainVis < 1 {
					t.Fatalf("60x18 %s: explainVis=%d, want >= 1:\n%s", cid, app.rv.explainVis, p0)
				}
				seen := p0
				for s := 0; s < app.rv.explainMax+3; s++ {
					app.Update(key("pgdown"))
					seen += "\n" + plain(app.render())
				}
				for _, el := range app.rv.renderExplain(app, cid, max(1, w-4-2), step.Explain) {
					trimmed := strings.TrimSpace(plain(el))
					if trimmed != "" && !strings.Contains(seen, trimmed) {
						t.Errorf("60x18 %s: explain line clipped: %q", cid, trimmed)
					}
				}
			}
		}
	}
	if checked != 81 {
		t.Errorf("checked %d quiz cards at 60x18, want 81", checked)
	}
}

func TestReviewQuizWhy(t *testing.T) {
	cur := curriculum(t)
	l := cur.Lesson("basics-01-navigate")
	if l == nil || len(l.Steps) <= 4 || l.Steps[4].Kind != "quiz" {
		t.Fatal("missing basics-01-navigate#4 quiz")
	}
	cid := lesson.CardID(l, 4)

	for _, sz := range [][2]int{{60, 18}, {120, 36}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			a := newApp(t, sz[0], sz[1], func(s *progress.State) {
				s.Cards[cid] = &progress.Card{Box: 2, Due: "2000-01-01"}
			})
			a.openReview()
			a.rv.ids = []string{cid}
			a.rv.i = 0
			a.rv.load(a)

			st := a.rv.step()
			wrongRow := -1
			for r, orig := range a.rv.order {
				if orig != st.Correct {
					wrongRow = r
					break
				}
			}
			orig := a.rv.order[wrongRow]
			wantWhy := st.Why[orig]

			a.Update(key(strconv.Itoa(wrongRow + 1)))
			f0 := a.render()
			checkFrame(t, fmt.Sprintf("review quiz why %dx%d", sz[0], sz[1]), f0, sz[0], sz[1], false)
			p0 := plain(f0)
			rows := strings.Split(p0, "\n")

			// Locate verdict row, why first row, and explain first row.
			verdictRow, whyRow, explainRow := -1, -1, -1
			w, sideMascot := a.rv.cardDims(a)
			iw := w - 4
			indLen := 0
			if !sideMascot && a.st.Settings.Mascot {
				indLen = 6
			}
			whyLines := lines(wrap(wantWhy, max(1, iw-2-indLen-2)))
			expLines := a.rv.renderExplain(a, cid, max(1, iw-2), st.Explain)
			expFirst := strings.TrimSpace(plain(expLines[0]))

			for i, r := range rows {
				if strings.Contains(r, "✗ Not quite") && verdictRow < 0 {
					verdictRow = i
				}
				if strings.Contains(r, whyLines[0]) && whyRow < 0 {
					whyRow = i
				}
				if expFirst != "" && strings.Contains(r, expFirst) && explainRow < 0 {
					explainRow = i
				}
			}
			if verdictRow < 0 || whyRow < 0 || explainRow < 0 {
				t.Fatalf("missing rows: verdict=%d why=%d explain=%d\n%s", verdictRow, whyRow, explainRow, p0)
			}
			if whyRow != verdictRow+1 {
				t.Errorf("expected verdict to be 1 clean row with why right beneath it (verdict=%d why=%d):\n%s", verdictRow, whyRow, p0)
			}
			if sz[0] == 60 && !strings.Contains(rows[verdictRow], "back to Box 1 · re-queued") {
				t.Errorf("60×18 expected short verdict form on 1 row, got %q", rows[verdictRow])
			}
			if sz[0] == 120 && !strings.Contains(rows[verdictRow], "back to Box 1 (re-queued this session)") {
				t.Errorf("120×36 expected long verdict form, got %q", rows[verdictRow])
			}
			if !(verdictRow < whyRow && whyRow < explainRow) {
				t.Errorf("expected verdict (%d) < why (%d) < explain (%d)", verdictRow, whyRow, explainRow)
			}

			// Verify 2-space indent of why under verdict text ("✗ Not...") and explain at rule column.
			runeCol := func(s, sub string) int {
				idx := strings.Index(s, sub)
				if idx < 0 {
					return -1
				}
				return utf8.RuneCountInString(s[:idx])
			}
			verdictCol := runeCol(rows[verdictRow], "✗")
			whyCol := runeCol(rows[whyRow], whyLines[0])
			ruleCol := runeCol(rows[explainRow], "▌")
			expCol := runeCol(rows[explainRow], expFirst)
			if whyCol != verdictCol+2 {
				t.Errorf("why indent col = %d, want verdictCol+2 (%d)\nverdict: %q\nwhy:     %q",
					whyCol, verdictCol+2, rows[verdictRow], rows[whyRow])
			}
			if expCol != ruleCol+2 {
				t.Errorf("explain col = %d, want ruleCol+2 (%d)\nexplain: %q", expCol, ruleCol+2, rows[explainRow])
			}

			// Scrolling explanation never scrolls why rows away.
			for step := 0; step < a.rv.explainMax+2; step++ {
				a.Update(key("pgdown"))
				fr := a.render()
				checkFrame(t, fmt.Sprintf("review quiz why scroll %dx%d #%d", sz[0], sz[1], step), fr, sz[0], sz[1], false)
				pr := plain(fr)
				for _, wl := range whyLines {
					if !strings.Contains(pr, wl) {
						t.Errorf("after pgdown #%d: why line %q scrolled away:\n%s", step, wl, pr)
					}
				}
			}
		})
	}
}
