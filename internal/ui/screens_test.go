package ui

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/arcade"
	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
	"github.com/josephkim-arch/omalearn/v2/internal/sound"
)

func TestCheatZeroMatchNoPanicAndEmptyState(t *testing.T) {
	a := newAudioApp(t, "off")
	a.Update(key("/"))
	if a.scr != scrCheats {
		t.Fatalf("expected scrCheats, got %v", a.scr)
	}
	typeText(a, "zzznonexistentxyz")
	if len(a.cs.res) != 0 || a.cs.sel != 0 {
		t.Fatalf("expected 0 matches and sel=0, got res=%d sel=%d", len(a.cs.res), a.cs.sel)
	}
	// None of these navigation or activation keys may panic or make sel negative.
	for _, k := range []string{"down", "pgdown", "up", "pgup", "enter", "shift+enter"} {
		a.Update(key(k))
		if a.scr != scrCheats || a.cs.sel != 0 {
			t.Fatalf("after %s with 0 matches: scr=%v sel=%d", k, a.scr, a.cs.sel)
		}
	}
	for _, sz := range [][2]int{{60, 18}, {80, 24}, {120, 36}, {180, 50}} {
		a.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		f := a.render()
		checkFrame(t, fmt.Sprintf("cheats empty %dx%d", sz[0], sz[1]), f, sz[0], sz[1], false)
		pf := plain(f)
		for _, want := range []string{"ls", "grep", "pacman", "hyprctl", "clears search"} {
			if !strings.Contains(pf, want) {
				t.Errorf("%dx%d empty cheats missing %q:\n%s", sz[0], sz[1], want, pf)
			}
		}
		if foot := footerOf(a); !strings.Contains(foot, "esc clear") || strings.Contains(foot, "esc home") {
			t.Errorf("%dx%d non-empty query footer = %q, want esc clear", sz[0], sz[1], foot)
		}
	}
	// Esc clears search first (with CueTick), second Esc returns home (with CueBack).
	a.sfx.ResetRecorded()
	a.Update(key("esc"))
	if a.scr != scrCheats || a.cs.input.Value() != "" || len(a.cs.res) != len(a.cs.all) {
		t.Fatalf("first esc did not clear search: scr=%v val=%q res=%d", a.scr, a.cs.input.Value(), len(a.cs.res))
	}
	if !slices.Contains(a.sfx.Recorded(), sound.CueTick) {
		t.Errorf("expected CueTick on clearing search, got %v", a.sfx.Recorded())
	}
	if foot := footerOf(a); !strings.Contains(foot, "esc home") {
		t.Errorf("cleared cheats footer = %q, want esc home", foot)
	}
	a.sfx.ResetRecorded()
	a.Update(key("esc"))
	if a.scr != scrHome {
		t.Fatalf("second esc did not return home: scr=%v", a.scr)
	}
	if !slices.Contains(a.sfx.Recorded(), sound.CueBack) {
		t.Errorf("expected CueBack on leaving cheats, got %v", a.sfx.Recorded())
	}
}

func TestCheatSearchByExampleAndPracticeFlow(t *testing.T) {
	a := newAudioApp(t, "off")
	a.Update(key("/"))

	// Find a command with a non-empty Example containing a distinctive token.
	var target *lesson.Cmd
	var token string
	for _, c := range a.cs.all {
		if c.Example == "" {
			continue
		}
		other := strings.ToLower(c.Name + " " + c.Usage + " " + c.Desc + " " + c.Lesson.Title + " " + c.Lesson.Track.Title)
		for _, tok := range strings.Fields(c.Example) {
			if len(tok) >= 5 && !strings.Contains(other, strings.ToLower(tok)) {
				target, token = c, tok
				break
			}
		}
		if target != nil {
			break
		}
	}
	if target == nil {
		t.Fatal("expected at least one command with a unique token in Example")
	}

	typeText(a, token)
	found := false
	for _, idx := range a.cs.res {
		if a.cs.all[idx] == target {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("searching example token %q did not match %s (%q)", token, target.Name, target.Example)
	}

	// Clear and test navigation ticks + CTA verbs across lesson states.
	a.Update(key("esc"))
	a.sfx.ResetRecorded()
	a.Update(key("down"))
	if a.cs.sel != 1 || !slices.Contains(a.sfx.Recorded(), sound.CueTick) {
		t.Fatalf("down should advance sel and play CueTick: sel=%d cues=%v", a.cs.sel, a.sfx.Recorded())
	}
	a.sfx.ResetRecorded()
	a.Update(key("up"))
	a.Update(key("up")) // at 0, should not play a second tick
	if len(a.sfx.Recorded()) != 1 {
		t.Errorf("expected exactly 1 CueTick when moving 1->0 then clamping at 0, got %v", a.sfx.Recorded())
	}

	c := a.cs.all[a.cs.res[0]]
	l := c.Lesson
	if f := plain(a.render()); !strings.Contains(f, "Practice") {
		t.Errorf("unstarted command missing Practice CTA:\n%s", f)
	}
	a.st.Done[l.ID] = make([]bool, len(l.Steps))
	a.st.Done[l.ID][0] = true
	if f := plain(a.render()); !strings.Contains(f, "Continue") {
		t.Errorf("resumable command missing Continue CTA:\n%s", f)
	}
	a.st.Finished[l.ID] = "2026-01-01"
	if f := plain(a.render()); !strings.Contains(f, "Revisit") {
		t.Errorf("finished command missing Revisit CTA:\n%s", f)
	}

	// Enter opens the lesson with lessonBack == scrCheats and plays CueOpen.
	delete(a.st.Finished, l.ID)
	a.sfx.ResetRecorded()
	a.Update(key("enter"))
	if a.scr != scrLesson || a.ls.l != l || a.lessonBack != scrCheats {
		t.Fatalf("enter from cheats: scr=%v lesson=%v back=%v, want scrLesson %s scrCheats", a.scr, a.ls.l.ID, a.lessonBack, l.ID)
	}
	if !slices.Contains(a.sfx.Recorded(), sound.CueOpen) {
		t.Errorf("expected CueOpen launching lesson from cheats, got %v", a.sfx.Recorded())
	}

	// Shift+enter opens fresh at step 0 with lessonBack == scrCheats.
	a.openCheats()
	a.Update(key("shift+enter"))
	if a.scr != scrLesson || a.ls.l != l || a.ls.step != 0 || a.lessonBack != scrCheats {
		t.Fatalf("shift+enter from cheats: scr=%v step=%d back=%v, want scrLesson 0 scrCheats", a.scr, a.ls.step, a.lessonBack)
	}
}

func TestCheatCompactCenteredLayout(t *testing.T) {
	cases := []struct {
		w, h, wantBW, wantBH int
	}{
		{60, 18, 60, 16},
		{80, 24, 80, 22},
		{100, 30, 100, 28},
		{120, 36, 118, 30},
		{180, 50, 126, 30},
	}
	for _, tc := range cases {
		x, y, bw, bh := cheatBox(tc.w, tc.h)
		if bw != tc.wantBW || bh != tc.wantBH || x != (tc.w-bw)/2 || y != (tc.h-2-bh)/2 {
			t.Errorf("cheatBox(%d,%d) = (%d,%d,%d,%d), want bw=%d bh=%d", tc.w, tc.h, x, y, bw, bh, tc.wantBW, tc.wantBH)
		}
		a := newApp(t, tc.w, tc.h, nil)
		a.Update(key("/"))
		f := a.render()
		checkFrame(t, fmt.Sprintf("cheats %dx%d", tc.w, tc.h), f, tc.w, tc.h, false)
		pf := plain(f)
		if !strings.Contains(pf, "1/") || !strings.Contains(pf, "Practice") {
			t.Errorf("%dx%d cheats missing sel/total or Practice CTA:\n%s", tc.w, tc.h, pf)
		}
	}
	// Wide layouts have a 1-column gutter between Commands and Details (no colliding ││ or ╮╭),
	// and centered Details usage wraps completely at 120x40 and 80x24.
	for _, sz := range [][2]int{{120, 40}, {80, 24}} {
		a := newApp(t, sz[0], sz[1], nil)
		a.Update(key("/"))
		v := a.cs
		x, _, bw, bh := cheatBox(sz[0], sz[1])
		_, lw, rw, _, _ := cheatSplit(bw, bh)
		if lw+1+rw != bw {
			t.Fatalf("%dx%d cheatSplit lw=%d rw=%d, want lw+1+rw=%d", sz[0], sz[1], lw, rw, bw)
		}
		pf := plain(a.render())
		if strings.Contains(pf, "╮╭") || strings.Contains(pf, "││") || strings.Contains(pf, "╯╰") {
			t.Errorf("%dx%d cheats panes collide without gutter:\n%s", sz[0], sz[1], pf)
		}
		detX := x + bw - rw
		for i := range v.res {
			v.sel = i
			c := v.all[v.res[i]]
			var det []string
			for _, row := range strings.Split(a.render(), "\n") {
				det = append(det, xansi.Strip(xansi.Cut(row, detX+1, x+bw-1)))
			}
			got := strings.Join(strings.Fields(strings.Join(det, "")), "")
			if want := strings.Join(strings.Fields(c.Usage), ""); !strings.Contains(got, want) {
				t.Errorf("%dx%d %s: usage %q cut in centered Details", sz[0], sz[1], c.Name, c.Usage)
			}
		}
	}
}

func TestReviewDueCardsIgnoresNonCards(t *testing.T) {
	doL, doI := findStep(t, "do")
	qL, qI := findStep(t, "quiz")
	a := newApp(t, 100, 30, func(st *progress.State) {
		st.Cards[lesson.CardID(doL, doI)] = &progress.Card{Box: 1, Due: "2000-01-01"}
		st.Cards["missing-lesson#0"] = &progress.Card{Box: 1, Due: "2000-01-01"}
		st.Cards[lesson.CardID(qL, qI)] = &progress.Card{Box: 2, Due: "2000-01-01"}
	})
	due := a.dueCards()
	want := lesson.CardID(qL, qI)
	if len(due) != 1 || due[0] != want {
		t.Fatalf("dueCards() = %v, want [%s] (non-card steps must be excluded)", due, want)
	}
}

func TestReviewLeitnerRequeueAndInputWidth(t *testing.T) {
	qL, qI := findStep(t, "quiz")
	tL, tI := findStep(t, "type")
	qID := lesson.CardID(qL, qI)
	tID := lesson.CardID(tL, tI)

	a := newAudioApp(t, "off")
	a.st.Cards[qID] = &progress.Card{Box: 2, Due: "2000-01-01"}
	a.st.Cards[tID] = &progress.Card{Box: 1, Due: "2000-01-01"}
	a.openReview()
	// Deterministic order: quiz first, type second.
	a.rv.ids = []string{qID, tID}
	a.rv.i = 0
	a.rv.load(a)

	// Card width is capped at 80 and input width fits cleanly inside the answer box.
	w, _ := a.rv.cardDims(a)
	if w != 80 {
		t.Errorf("120x36 review card width = %d, want 80", w)
	}
	if iw := a.rv.input.Width(); iw <= 0 || iw > w-8 {
		t.Errorf("review type input width = %d, want in (0, %d]", iw, w-8)
	}

	// Quiz card shows Box 2/6 · 3d, unified choice styling, and exact 1-<N> footer.
	f := plain(a.render())
	if !strings.Contains(f, "Box 2/6 · 3d") {
		t.Errorf("quiz review missing Leitner box label:\n%s", f)
	}
	if !strings.Contains(f, "›") {
		t.Errorf("quiz review missing unified selection indicator:\n%s", f)
	}
	wantRange := fmt.Sprintf("↑↓/1-%d", len(qL.Steps[qI].Choices))
	if foot := footerOf(a); !strings.Contains(foot, wantRange) || !strings.Contains(foot, "enter check") || strings.Contains(foot, "enter pick") {
		t.Errorf("quiz footer = %q, want %q and 'enter check' (not 'enter pick')", foot, wantRange)
	}

	// Up/down on quiz plays CueTick.
	a.sfx.ResetRecorded()
	a.Update(key("down"))
	if !slices.Contains(a.sfx.Recorded(), sound.CueTick) {
		t.Errorf("expected CueTick on quiz down, got %v", a.sfx.Recorded())
	}

	// Miss quiz card on first pass -> back to Box 1 and re-queued once at end.
	wrongChoice := 0
	for d, oi := range a.rv.order {
		if oi != qL.Steps[qI].Correct {
			wrongChoice = d
			break
		}
	}
	a.Update(key(fmt.Sprint(wrongChoice + 1)))
	if len(a.rv.ids) != 3 || a.rv.ids[2] != qID {
		t.Fatalf("missed card not re-queued once: ids=%v", a.rv.ids)
	}
	if a.st.Cards[qID].Box != 1 || a.st.Cards[qID].Miss != 1 || a.st.Cards[qID].Seen != 1 {
		t.Fatalf("unexpected card state after first miss: %+v", a.st.Cards[qID])
	}
	fMiss := plain(a.render())
	if !strings.Contains(fMiss, "back to Box 1 (re-queued this session)") {
		t.Errorf("first miss feedback missing:\n%s", fMiss)
	}
	if !strings.Contains(fMiss, "Next card") {
		t.Errorf("expected Next card button after re-queue:\n%s", fMiss)
	}

	// Advance to type card (plays CueTick and resets mood from Oops back to Idle).
	a.sfx.ResetRecorded()
	a.Update(key("enter"))
	if a.rv.i != 1 || !slices.Contains(a.sfx.Recorded(), sound.CueTick) {
		t.Fatalf("advance to card 2: i=%d cues=%v", a.rv.i, a.sfx.Recorded())
	}
	if a.rv.mood != mascot.Idle {
		t.Errorf("mood did not reset to Idle on next fresh card: got %v", a.rv.mood)
	}
	fType := plain(a.render())
	if !strings.Contains(fType, "Box 1/6 · 1d") || !strings.Contains(fType, "alt+a shows the answer") {
		t.Errorf("type review missing box label or alt+a cue:\n%s", fType)
	}
	// Type the right answer -> Box 1 -> 2, next review in 3 days.
	typeText(a, tL.Steps[tI].Answer)
	a.Update(key("enter"))
	if !a.rv.answered || !a.rv.correct || a.st.Cards[tID].Box != 2 {
		t.Fatalf("type answer not graded right: answered=%v correct=%v box=%d", a.rv.answered, a.rv.correct, a.st.Cards[tID].Box)
	}
	if fOk := plain(a.render()); !strings.Contains(fOk, "Box 1 → 2 · next review in 3 days") {
		t.Errorf("type right feedback missing box promotion:\n%s", fOk)
	}

	// Advance to card 3 (same-session retry of quiz card).
	a.Update(key("enter"))
	if !a.rv.wasRetry || a.rv.i != 2 {
		t.Fatalf("expected retry card at index 2, got i=%d wasRetry=%v", a.rv.i, a.rv.wasRetry)
	}
	rightChoice := 0
	for d, oi := range a.rv.order {
		if oi == qL.Steps[qI].Correct {
			rightChoice = d
			break
		}
	}
	a.Update(key(fmt.Sprint(rightChoice + 1)))
	if fRetry := plain(a.render()); !strings.Contains(fRetry, "Got it on retry · scheduled for tomorrow") || !strings.Contains(fRetry, "Finish") {
		t.Errorf("retry right feedback or Finish button missing:\n%s", fRetry)
	}
	if foot := footerOf(a); !strings.Contains(foot, "enter finish") {
		t.Errorf("last card answered footer = %q, want enter finish", foot)
	}
	// Retry must NOT have double-mutated Box/Seen/Miss!
	if a.st.Cards[qID].Box != 1 || a.st.Cards[qID].Seen != 1 || a.st.Cards[qID].Miss != 1 {
		t.Fatalf("retry mutated card state: %+v", a.st.Cards[qID])
	}

	// Also verify missing a retry shows "Missed again" without re-queuing or incrementing Miss.
	b := newApp(t, 100, 30, func(st *progress.State) {
		st.Cards[qID] = &progress.Card{Box: 2, Due: "2000-01-01"}
	})
	b.openReview()
	b.rv.grade(b, false) // miss #1 -> re-queued
	b.Update(key("enter"))
	b.rv.grade(b, false) // miss #2 on retry
	if len(b.rv.ids) != 2 || b.st.Cards[qID].Miss != 1 || b.st.Cards[qID].Seen != 1 {
		t.Fatalf("retry miss re-queued or double-counted: ids=%d card=%+v", len(b.rv.ids), b.st.Cards[qID])
	}
	if fAgain := plain(b.render()); !strings.Contains(fAgain, "Missed again · back tomorrow") {
		t.Errorf("retry miss feedback missing:\n%s", fAgain)
	}
}

func TestReviewEmptyPracticeAheadAndNextBatch(t *testing.T) {
	// 1. Empty deck (0 cards): Open Learn opens scrTracks synced to next lesson.
	a := newApp(t, 100, 30, nil)
	a.openReview()
	if f := plain(a.render()); !strings.Contains(f, "▸ Open Learn") || !strings.Contains(f, "Back to home") {
		t.Fatalf("empty deck missing Open Learn / Back to home buttons:\n%s", f)
	}
	a.Update(key("enter"))
	if a.scr != scrTracks || !a.focusL {
		t.Fatalf("Open Learn from empty review: scr=%v focusL=%v, want scrTracks true", a.scr, a.focusL)
	}

	// 2. Non-empty deck with future cards: shows summary + Practice ahead.
	qL, qI := findStep(t, "quiz")
	qID := lesson.CardID(qL, qI)
	futureDue := time.Now().AddDate(0, 0, 3).Format("2006-01-02")
	b := newApp(t, 120, 18, func(st *progress.State) {
		st.Cards[qID] = &progress.Card{Box: 2, Due: futureDue, Seen: 1}
	})
	b.openReview()
	fEmpty := plain(b.render())
	checkFrame(t, "120x18 review empty", b.render(), 120, 18, false)
	for _, want := range []string{"1 card in deck", "next due in 3 days", "▸ Practice ahead", mascot.FacePlain(b.rv.mood, b.mascotFrame())} {
		if !strings.Contains(fEmpty, want) {
			t.Errorf("120x18 review empty missing %q:\n%s", want, fEmpty)
		}
	}
	if strings.Contains(fEmpty, "next 1 due") {
		t.Errorf("120x18 review empty should say 'next due', not 'next 1 due':\n%s", fEmpty)
	}
	// With 2 future cards due in 3 days, plural form "next 2 due in 3 days" stays.
	tL, tI := findStep(t, "type")
	b2 := newApp(t, 120, 18, func(st *progress.State) {
		st.Cards[qID] = &progress.Card{Box: 2, Due: futureDue, Seen: 1}
		st.Cards[lesson.CardID(tL, tI)] = &progress.Card{Box: 2, Due: futureDue, Seen: 1}
	})
	b2.openReview()
	if fPlural := plain(b2.render()); !strings.Contains(fPlural, "next 2 due in 3 days") {
		t.Errorf("2 future cards missing 'next 2 due in 3 days':\n%s", fPlural)
	}
	// At 120x36 (bodyH-y0 >= 20), empty Review renders the fixed 28x20 portraitColumn with tail ▾.
	b.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	fEmptyWide := plain(b.render())
	checkFrame(t, "120x36 review empty", b.render(), 120, 36, false)
	if !strings.Contains(fEmptyWide, "▾") || !strings.Contains(fEmptyWide, "󰑓 review") {
		t.Errorf("120x36 review empty missing portrait tail or review crumb:\n%s", fEmptyWide)
	}
	b.Update(tea.WindowSizeMsg{Width: 120, Height: 18})
	b.Update(key("enter")) // launch practice ahead
	if !b.rv.ahead || len(b.rv.ids) != 1 || b.rv.ids[0] != qID {
		t.Fatalf("practice ahead failed: ahead=%v ids=%v", b.rv.ahead, b.rv.ids)
	}
	b.rv.grade(b, true)
	if fPA := plain(b.render()); !strings.Contains(fPA, "Correct · practice only") {
		t.Errorf("practice ahead feedback missing:\n%s", fPA)
	}
	// Practice ahead must NOT mutate Leitner Box, Due, Seen, or Miss.
	if c := b.st.Cards[qID]; c.Box != 2 || c.Due != futureDue || c.Seen != 1 || c.Miss != 0 {
		t.Fatalf("practice ahead mutated card: %+v", c)
	}

	// 3. Done screen with >20 due cards offers Review next batch.
	c := newApp(t, 100, 30, func(st *progress.State) {
		added := 0
		for _, tr := range curriculum(t).Tracks {
			for _, l := range tr.Lessons {
				for i := range l.Steps {
					if l.Steps[i].IsCard() && added < 22 {
						st.Cards[lesson.CardID(l, i)] = &progress.Card{Box: 1, Due: "2000-01-01"}
						added++
					}
				}
			}
		}
	})
	c.openReview()
	if len(c.rv.ids) != reviewBatch {
		t.Fatalf("expected batch of %d, got %d", reviewBatch, len(c.rv.ids))
	}
	for _, id := range c.rv.ids {
		c.st.Review(id, true)
	}
	c.rv.i = len(c.rv.ids)
	c.rv.load(c)
	fDone := plain(c.render())
	if !strings.Contains(fDone, "2 cards still due") || !strings.Contains(fDone, "▸ Review next batch") {
		t.Fatalf("done screen missing Review next batch:\n%s", fDone)
	}
	c.Update(key("enter"))
	if c.rv.done || len(c.rv.ids) != 2 {
		t.Fatalf("Review next batch did not start remaining 2 cards: done=%v len=%d", c.rv.done, len(c.rv.ids))
	}

	// 4. Compact DHH chip shows on narrow screens (!sideMascot).
	for _, sz := range [][2]int{{60, 18}, {80, 24}, {120, 18}, {120, 36}, {180, 50}} {
		c.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		f := c.render()
		checkFrame(t, fmt.Sprintf("review %dx%d", sz[0], sz[1]), f, sz[0], sz[1], false)
		if sz[0] < 112 && !strings.Contains(plain(f), mascot.FacePlain(c.rv.mood, c.mascotFrame())) {
			t.Errorf("%dx%d review missing compact DHH face chip:\n%s", sz[0], sz[1], plain(f))
		}
	}
}

func TestArcade2DNavigationAnd60x18Layout(t *testing.T) {
	// At 60x18: cols == 2 and cards show blurb + stats + goal bar!
	a := newApp(t, 60, 18, nil)
	a.openArcade()
	_, cols, _ := a.av.gridLayout(a)
	if cols != 2 {
		t.Fatalf("60x18 arcade cols = %d, want 2", cols)
	}
	f60 := a.render()
	checkFrame(t, "60x18 arcade", f60, 60, 18, false)
	pf60 := plain(f60)
	for _, want := range []string{"Command Sprint", "Man Page Blitz", "Pipeline Puzzle", "Runaway Processes", "─", "not played yet"} {
		if !strings.Contains(pf60, want) {
			t.Errorf("60x18 arcade missing %q:\n%s", want, pf60)
		}
	}

	// 2D vertical + horizontal navigation (0,1 / 2,3 / 4=Back).
	checkSel := func(k string, want int) {
		t.Helper()
		a.Update(key(k))
		if a.av.sel != want {
			t.Fatalf("key %q: sel=%d, want %d", k, a.av.sel, want)
		}
	}
	checkSel("down", 2)  // 0 -> 2
	checkSel("down", 4)  // 2 -> Back
	checkSel("down", 0)  // Back -> 0
	checkSel("right", 1) // 0 -> 1
	checkSel("down", 3)  // 1 -> 3
	checkSel("down", 4)  // 3 -> Back (remembers col 1)
	checkSel("up", 3)    // Back -> 3
	checkSel("up", 1)    // 3 -> 1
	checkSel("up", 4)    // 1 -> Back (remembers col 1)
	checkSel("left", 3)  // Back -> 3
	checkSel("right", 4) // 3 -> Back
	checkSel("right", 0) // Back -> 0

	// Tight height 120x18: side portrait uses DHH speech strip instead of dropping the line.
	b := newApp(t, 120, 18, nil)
	b.openArcade()
	f120 := b.render()
	checkFrame(t, "120x18 arcade", f120, 120, 18, false)
	if !strings.Contains(plain(f120), "DHH:") {
		t.Errorf("120x18 arcade missing tight-height DHH speech strip:\n%s", plain(f120))
	}
}

func TestArcadePlayAgainOnFinishAndSoundCues(t *testing.T) {
	a := newAudioApp(t, "off")
	a.openArcade()
	a.av.sel = 0 // sprint
	a.av.launch(a)

	// Ready screen: arrow toggles Start/Back -> CueTick; Esc -> CueBack.
	a.sfx.ResetRecorded()
	a.Update(key("right"))
	a.Update(key("esc"))
	cues := a.sfx.Recorded()
	for _, want := range []sound.Cue{sound.CueTick, sound.CueBack} {
		if !slices.Contains(cues, want) {
			t.Errorf("arcade ready audio missing cue %d in %v", want, cues)
		}
	}

	// Verify all arcade sound cue mappings (including hint, toggle, tick, back).
	wantCues := map[string]sound.Cue{
		"count":    sound.CueArcadeCount,
		"start":    sound.CueArcadeStart,
		"hit":      sound.CueArcadeHit,
		"miss":     sound.CueArcadeMiss,
		"over":     sound.CueArcadeOver,
		"complete": sound.CueComplete,
		"newbest":  sound.CueNewBest,
		"hint":     sound.CueHint,
		"toggle":   sound.CueToggle,
		"tick":     sound.CueTick,
		"back":     sound.CueBack,
	}
	for name, want := range wantCues {
		if got := arcadeSoundCue(name); got != want {
			t.Errorf("arcadeSoundCue(%q) = %v, want %v", name, got, want)
		}
	}

	// Verify New Best on finish produces NEW BEST toast with NO duplicate blocking banner.
	a.openArcade()
	a.av.sel = 0
	a.av.launch(a)
	a.av.game = &fakeGame{res: arcade.Result{Game: "sprint", Score: 900, Summary: "fast"}}
	a.fx.banners, a.fx.toasts = nil, nil
	a.Update(key("x"))
	if a.scr != scrArcade || a.st.BestScore("sprint") != 900 || a.st.Scores["sprint"].Plays != 1 {
		t.Fatalf("finish did not record score: scr=%v best=%d plays=%d", a.scr, a.st.BestScore("sprint"), a.st.Scores["sprint"].Plays)
	}
	if len(a.fx.banners) != 0 {
		t.Errorf("expected no duplicate blocking NEW BEST banner, got %+v", a.fx.banners)
	}
	if len(a.fx.toasts) != 1 || a.fx.toasts[0].head != "NEW BEST" || !strings.Contains(a.fx.toasts[0].title, "score 900") {
		t.Errorf("expected clean NEW BEST toast with score 900, got %+v", a.fx.toasts)
	}

	// Verify Play again recording via recordResult / OnFinish persists score and
	// quitting the subsequent round with score 0 keeps the saved round intact.
	b := newAudioApp(t, "off")
	b.openArcade()
	b.av.sel = 1 // blitz
	b.av.launch(b)
	if ok, newBest, notable := b.av.recordResult(b, arcade.Result{Game: "blitz", Score: 600, Summary: "6 right"}); !ok || !newBest || !notable {
		t.Fatalf("recordResult returned ok=%v newBest=%v notable=%v", ok, newBest, notable)
	}
	if b.st.BestScore("blitz") != 600 || b.st.Scores["blitz"].Plays != 1 {
		t.Fatalf("recordResult did not persist score: best=%d", b.st.BestScore("blitz"))
	}
	b.av.replaySaved = true
	b.av.replayLast = arcade.Result{Game: "blitz", Score: 600, Summary: "6 right"}
	b.av.game = &fakeGame{res: arcade.Result{Game: "blitz", Score: 0, Quit: true}}
	b.Update(key("x"))
	if b.st.BestScore("blitz") != 600 || b.st.Scores["blitz"].Plays != 1 {
		t.Fatalf("quit after replay corrupted saved score: best=%d plays=%d", b.st.BestScore("blitz"), b.st.Scores["blitz"].Plays)
	}
	if !strings.Contains(b.av.say, "6 right") {
		t.Errorf("expected DHH to acknowledge saved replay summary, got %q", b.av.say)
	}

	// Guard against double-recording if recordedDone is set when finish runs.
	b.openArcade()
	b.av.sel = 1
	b.av.launch(b)
	b.av.recordedDone = true
	b.av.game = &fakeGame{res: arcade.Result{Game: "blitz", Score: 600, Summary: "6 right"}}
	b.Update(key("x"))
	if b.st.Scores["blitz"].Plays != 1 {
		t.Fatalf("finish double-recorded after OnFinish: plays=%d, want 1", b.st.Scores["blitz"].Plays)
	}
}

func TestOptionsConsistentEnterAndAudio(t *testing.T) {
	a := newAudioApp(t, "off")
	a.Update(key("o"))
	if a.scr != scrOptions || a.ov.sel != 0 {
		t.Fatalf("expected scrOptions sel=0, got scr=%v sel=%d", a.scr, a.ov.sel)
	}
	// Enter on row 0 (Intro) cycles full -> short -> off -> full consistently without launching intro.
	a.sfx.ResetRecorded()
	a.Update(key("enter"))
	if a.scr != scrOptions || a.st.Settings.Intro != "short" {
		t.Fatalf("enter #1 on Intro: scr=%v intro=%q, want scrOptions short", a.scr, a.st.Settings.Intro)
	}
	if !slices.Contains(a.sfx.Recorded(), sound.CueToggle) {
		t.Errorf("expected CueToggle on Intro enter, got %v", a.sfx.Recorded())
	}
	a.Update(key("enter"))
	if a.scr != scrOptions || a.st.Settings.Intro != "off" {
		t.Fatalf("enter #2 on Intro: scr=%v intro=%q, want scrOptions off", a.scr, a.st.Settings.Intro)
	}
	a.Update(key("enter"))
	if a.scr != scrOptions || a.st.Settings.Intro != "full" {
		t.Fatalf("enter #3 on Intro: scr=%v intro=%q, want scrOptions full", a.scr, a.st.Settings.Intro)
	}
	// Mascot description mentions home, lessons, review and arcade.
	a.Update(key("down")) // Effects
	a.Update(key("down")) // Mascot
	if f := squash(a.render()); !strings.Contains(f, "lessons, review and arcade") {
		t.Errorf("Mascot description not updated:\n%s", plain(a.render()))
	}
	// Setting rows show "←→/enter change · esc home"; action row shows "←→ choose · enter open · esc home".
	for _, sz := range [][2]int{{120, 36}, {60, 18}} {
		a.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		a.ov.sel = 0
		fSet := footerOf(a)
		if !strings.Contains(fSet, "←→/enter change") || !strings.Contains(fSet, "esc home") {
			t.Errorf("%dx%d options setting footer = %q, want ←→/enter change and esc home", sz[0], sz[1], fSet)
		}
		a.ov.sel = len(options)
		fAct := footerOf(a)
		if !strings.Contains(fAct, "←→ choose") || !strings.Contains(fAct, "enter open") || !strings.Contains(fAct, "esc home") {
			t.Errorf("%dx%d options action footer = %q, want ←→ choose, enter open, esc home", sz[0], sz[1], fAct)
		}
	}
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	// Pressing p plays CueOpen and launches intro.
	a.sfx.ResetRecorded()
	a.Update(key("p"))
	if a.scr != scrIntro {
		t.Fatalf("p in options did not start intro: scr=%v", a.scr)
	}
	if !slices.Contains(a.sfx.Recorded(), sound.CueOpen) {
		t.Errorf("expected CueOpen on p replay, got %v", a.sfx.Recorded())
	}
}

func TestHomeDailyPreviewAndTrackLevelUpCue(t *testing.T) {
	a := newAudioApp(t, "off")
	dl, di, ok := a.dailyStep()
	if !ok || dl == nil {
		t.Fatal("expected a daily step")
	}
	wantBadge := kindBadge[dl.Steps[di].Kind]
	wantMeta := wantBadge + " · " + dl.Track.Title

	// Select Daily challenge on Main Menu to inspect its meta and footer description.
	a.Update(key("down")) // mmDaily
	f := plain(a.render())
	if !strings.Contains(f, wantMeta) {
		t.Errorf("Main Menu Daily preview missing %q:\n%s", wantMeta, f)
	}
	if !strings.Contains(f, dl.Title) {
		t.Errorf("Main Menu Daily description missing lesson title %q:\n%s", dl.Title, f)
	}

	// Select Arcade to verify updated description.
	a.Update(key("down")) // mmReview
	a.Update(key("down")) // mmArcade
	if fa := plain(a.render()); !strings.Contains(fa, "Typing, man-page quiz, pipelines") {
		t.Errorf("Main Menu Arcade description not updated:\n%s", fa)
	}

	// When DailyDone() is true, pressing 'd' or Enter on mmDaily plays CueTick (not CueOpen).
	a.st.CompleteDaily()
	a.sfx.ResetRecorded()
	a.Update(key("d"))
	if a.scr != scrHome || !strings.Contains(a.note, "daily challenge done · back tomorrow") {
		t.Fatalf("daily done 'd': scr=%v note=%q", a.scr, a.note)
	}
	cues := a.sfx.Recorded()
	if !slices.Contains(cues, sound.CueTick) || slices.Contains(cues, sound.CueOpen) {
		t.Errorf("daily done 'd' cues = %v, want CueTick and NOT CueOpen", cues)
	}
	// Also via mmDaily + enter.
	a.menuSel = 1 // mmDaily
	a.sfx.ResetRecorded()
	a.Update(key("enter"))
	cues = a.sfx.Recorded()
	if !slices.Contains(cues, sound.CueTick) || slices.Contains(cues, sound.CueOpen) {
		t.Errorf("daily done mmDaily enter cues = %v, want CueTick and NOT CueOpen", cues)
	}

	// flushHeld plays CueComplete for lesson-only, CueLevelUp for track complete!
	a.sfx.ResetRecorded()
	a.held = &heldCeleb{lesson: "Finding your way around"}
	a.flushHeld()
	cues = a.sfx.Recorded()
	if !slices.Contains(cues, sound.CueComplete) || slices.Contains(cues, sound.CueLevelUp) {
		t.Errorf("lesson-only flushHeld cues = %v, want CueComplete only", cues)
	}

	a.sfx.ResetRecorded()
	a.held = &heldCeleb{lesson: "Getting help", track: "First Steps"}
	a.flushHeld()
	cues = a.sfx.Recorded()
	if !slices.Contains(cues, sound.CueLevelUp) || slices.Contains(cues, sound.CueComplete) {
		t.Errorf("track complete flushHeld cues = %v, want CueLevelUp only", cues)
	}
}

func TestCheatSheetExactRankingAndStepJump(t *testing.T) {
	a := newApp(t, 120, 36, nil)
	a.Update(key("/"))
	if a.scr != scrCheats {
		t.Fatalf("expected scrCheats, got %v", a.scr)
	}
	// Search box has unified "❯ " prompt anchor and "󰍉 cheat sheet" crumb.
	fCheat := plain(a.render())
	if !strings.Contains(fCheat, "│ ❯ ") {
		t.Errorf("cheat sheet missing '❯ ' prompt anchor:\n%s", fCheat)
	}
	if hdr := headerOf(a); !strings.Contains(hdr, "󰍉 cheat sheet") {
		t.Errorf("cheat sheet header missing '󰍉 cheat sheet': %q", hdr)
	}

	// Exact-name and first-word commands always rank #1.
	for _, q := range []string{"ps", "ip", "tar", "ssh", "top", "find", "rm", "cat", "man", "head", "jq"} {
		a.cs.input.SetValue(q)
		a.cs.filter()
		if len(a.cs.res) == 0 {
			t.Fatalf("cheatView search(%q) returned 0 results", q)
		}
		topCmd := a.cs.all[a.cs.res[0]]
		base := strings.Fields(strings.ToLower(strings.TrimSpace(topCmd.Name)))[0]
		if base != q {
			t.Errorf("cheatView search(%q) rank #1 = %q (base %q), want base %q", q, topCmd.Name, base, q)
		}
	}

	// Search "grep -r" -> rank #1 is grep -r, and pressing Enter jumps directly to findCmdStep!
	a.cs.input.SetValue("grep -r")
	a.cs.filter()
	if len(a.cs.res) == 0 {
		t.Fatal("expected match for grep -r")
	}
	c := a.cs.all[a.cs.res[0]]
	if c.Name != "grep -r" {
		t.Fatalf("rank #1 for 'grep -r' = %q, want 'grep -r'", c.Name)
	}
	wantStep := findCmdStep(c.Lesson, c)
	if wantStep <= 0 {
		t.Fatalf("expected findCmdStep(%s, grep -r) > 0, got %d", c.Lesson.ID, wantStep)
	}

	// Footer verb tracks CTA: practice -> continue -> revisit.
	if foot := footerOf(a); !strings.Contains(foot, "enter practice") {
		t.Errorf("unstarted cheat footer = %q, want enter practice", foot)
	}
	// Unstarted lesson: Enter opens directly on findCmdStep!
	a.Update(key("enter"))
	if a.scr != scrLesson || a.ls.l != c.Lesson || a.ls.step != wantStep || a.lessonBack != scrCheats {
		t.Fatalf("enter unstarted grep -r: scr=%v lesson=%v step=%d back=%v, want %s step %d scrCheats",
			a.scr, a.ls.l.ID, a.ls.step, a.lessonBack, c.Lesson.ID, wantStep)
	}

	// Already finished lesson: footer says "enter revisit" and Enter still jumps to findCmdStep!
	a.openCheats()
	a.cs.input.SetValue("grep -r")
	a.cs.filter()
	a.st.Finished[c.Lesson.ID] = "2026-01-01"
	if foot := footerOf(a); !strings.Contains(foot, "enter revisit") {
		t.Errorf("finished cheat footer = %q, want enter revisit", foot)
	}
	a.Update(key("enter"))
	if a.scr != scrLesson || a.ls.l != c.Lesson || a.ls.step != wantStep || a.lessonBack != scrCheats {
		t.Fatalf("enter finished grep -r: scr=%v step=%d back=%v, want step %d scrCheats",
			a.scr, a.ls.step, a.lessonBack, wantStep)
	}

	// Actively in-progress (resumable) lesson: footer says "enter continue" and Enter resumes where left off.
	delete(a.st.Finished, c.Lesson.ID)
	a.st.Done[c.Lesson.ID] = make([]bool, len(c.Lesson.Steps))
	a.st.Done[c.Lesson.ID][0] = true
	a.openCheats()
	a.cs.input.SetValue("grep -r")
	a.cs.filter()
	if foot := footerOf(a); !strings.Contains(foot, "enter continue") {
		t.Errorf("resumable cheat footer = %q, want enter continue", foot)
	}
	a.Update(key("enter"))
	if a.scr != scrLesson || a.ls.l != c.Lesson || a.ls.step != 1 || a.lessonBack != scrCheats {
		t.Fatalf("enter resumable grep -r: scr=%v step=%d back=%v, want step 1 scrCheats",
			a.scr, a.ls.step, a.lessonBack)
	}
}

func TestReviewExplainReachable60x18(t *testing.T) {
	cur := curriculum(t)
	checked := 0
	scrolled := 0
	for _, tr := range cur.Tracks {
		for _, l := range tr.Lessons {
			for si := range l.Steps {
				st := &l.Steps[si]
				if !st.IsCard() {
					continue
				}
				cid := lesson.CardID(l, si)
				for _, wantRight := range []bool{true, false} {
					a := newApp(t, 60, 18, func(s *progress.State) {
						s.Cards[cid] = &progress.Card{Box: 2, Due: "2000-01-01"}
					})
					a.openReview()
					a.rv.ids = []string{cid}
					a.rv.i = 0
					a.rv.load(a)
					if st.Kind == "type" && !wantRight {
						// Supply a realistic near-miss to exercise the diagnostic line too.
						if strings.HasPrefix(st.Answer, "sudo ") {
							a.rv.lastTyped = strings.TrimPrefix(st.Answer, "sudo ")
						} else {
							a.rv.lastTyped = strings.Fields(st.Answer)[0] + " --wrong"
						}
					}
					a.rv.grade(a, wantRight)
					f0 := a.render()
					checkFrame(t, fmt.Sprintf("60x18 review %s right=%v", cid, wantRight), f0, 60, 18, false)
					if foot := footerOf(a); !strings.Contains(foot, "esc home") {
						t.Errorf("60x18 %s right=%v: footer missing esc home: %q", cid, wantRight, foot)
					}
					if strings.TrimSpace(st.Explain) == "" {
						continue
					}
					checked++
					w, _ := a.rv.cardDims(a)
					wantLines := a.rv.renderExplain(a, cid, max(1, w-4-2), st.Explain)
					var nonEmpty []string
					for _, ln := range wantLines {
						if s := strings.TrimSpace(plain(ln)); s != "" {
							nonEmpty = append(nonEmpty, s)
						}
					}
					if a.rv.explainVis < 1 {
						t.Fatalf("60x18 %s right=%v: explainVis=%d, want >= 1:\n%s", cid, wantRight, a.rv.explainVis, plain(f0))
					}
					if a.rv.explainMax > 0 {
						scrolled++
						if foot := footerOf(a); !strings.Contains(foot, "pgup/dn more") {
							t.Errorf("60x18 %s right=%v: overflowing explain missing pgup/dn more in footer: %q", cid, wantRight, foot)
						}
						if !strings.Contains(plain(f0), "↓ ") || !strings.Contains(plain(f0), " more") {
							t.Errorf("60x18 %s right=%v: overflowing explain missing ↓ N more marker:\n%s", cid, wantRight, plain(f0))
						}
					}
					seen := plain(f0)
					for step := 0; step < a.rv.explainMax+3; step++ {
						prev := a.rv.explainOff
						a.Update(key("pgdown"))
						if d := a.rv.explainOff - prev; d > a.rv.explainVis {
							t.Fatalf("60x18 %s right=%v: pgdown jumped %d > vis %d", cid, wantRight, d, a.rv.explainVis)
						}
						fr := a.render()
						checkFrame(t, fmt.Sprintf("60x18 review %s pgdn %d", cid, step), fr, 60, 18, false)
						seen += "\n" + plain(fr)
					}
					if a.rv.explainMax > 0 {
						endPlain := plain(a.render())
						if !strings.Contains(endPlain, "↑ ") || !strings.Contains(endPlain, " more") {
							t.Errorf("60x18 %s right=%v: at bottom missing ↑ N more marker:\n%s", cid, wantRight, endPlain)
						}
						// Page back to top with pgup and verify ↑/↓/j/k scroll by 1.
						for range a.rv.explainMax + 3 {
							a.Update(key("pgup"))
						}
						if a.rv.explainOff != 0 {
							t.Errorf("60x18 %s right=%v: pgup did not return to top (off=%d)", cid, wantRight, a.rv.explainOff)
						}
						a.Update(key("j"))
						if a.rv.explainOff != 1 {
							t.Errorf("60x18 %s right=%v: j did not scroll down by 1 (off=%d)", cid, wantRight, a.rv.explainOff)
						}
						a.Update(key("k"))
						if a.rv.explainOff != 0 {
							t.Errorf("60x18 %s right=%v: k did not scroll back to 0 (off=%d)", cid, wantRight, a.rv.explainOff)
						}
					}
					for _, wl := range nonEmpty {
						if !strings.Contains(seen, wl) {
							t.Errorf("60x18 %s right=%v: explanation line permanently clipped: %q\nseen:\n%s", cid, wantRight, wl, seen)
						}
					}
				}
			}
		}
	}
	if checked == 0 || scrolled == 0 {
		t.Fatalf("expected to sweep review explanations with some scrolling at 60x18, got checked=%d scrolled=%d", checked, scrolled)
	}
}

func TestReviewPolishDiagnosticsRestyleAndFixedMascot(t *testing.T) {
	// Find a type step requiring sudo to verify diagnoseTypeMiss targeted feedback.
	sudoL, sudoI := findStepWith(t, "type", func(s *lesson.Step) bool {
		return strings.HasPrefix(strings.TrimSpace(s.Answer), "sudo ")
	})
	sudoID := lesson.CardID(sudoL, sudoI)
	qL, qI := findStep(t, "quiz")
	qID := lesson.CardID(qL, qI)

	a := newApp(t, 120, 36, func(st *progress.State) {
		st.Cards[sudoID] = &progress.Card{Box: 1, Due: "2000-01-01"}
		st.Cards[qID] = &progress.Card{Box: 1, Due: "2000-01-01"}
	})
	a.openReview()
	// Injectable deterministic RNG.
	a.rv.rng = rand.New(rand.NewPCG(42, 99))
	a.rv.ids = []string{sudoID, qID}
	a.rv.i = 0
	a.rv.load(a)
	a.rv.focus()

	// Unanswered card at 0% uses thin ─ meter (not ━).
	f0 := plain(a.render())
	if !strings.Contains(f0, "────────") {
		t.Errorf("unanswered 0%% review card missing thin meter:\n%s", f0)
	}

	// Wide Review (120x36): card x-position never shifts when DHH's speech bubble changes length.
	cardCol := func() int {
		for _, ln := range strings.Split(plain(a.render()), "\n") {
			if idx := strings.Index(ln, "┏━ "); idx >= 0 {
				return len([]rune(ln[:idx]))
			}
		}
		return -1
	}
	a.rv.say = "Go."
	colShort := cardCol()
	a.rv.say = "A much longer DHH speech bubble line that wraps across multiple rows on wide screens."
	colLong := cardCol()
	if colShort < 0 || colShort != colLong {
		t.Fatalf("wide review card jittered horizontally: short=%d long=%d", colShort, colLong)
	}

	// Missing sudo triggers diagnoseTypeMiss feedback right above Answer:.
	typeText(a, strings.TrimPrefix(sudoL.Steps[sudoI].Answer, "sudo "))
	a.Update(key("enter"))
	if !a.rv.answered || a.rv.correct {
		t.Fatalf("expected wrong answer for missing sudo: answered=%v correct=%v", a.rv.answered, a.rv.correct)
	}
	fWrong := plain(a.render())
	diagIdx := strings.Index(fWrong, "needs root privileges")
	ansIdx := strings.Index(fWrong, "Answer:")
	if diagIdx < 0 || ansIdx < 0 || diagIdx >= ansIdx {
		t.Errorf("expected diagnoseTypeMiss sudo feedback above Answer (diag=%d ans=%d):\n%s", diagIdx, ansIdx, fWrong)
	}

	// B15: restyle() on an answered type card must NOT refocus v.input!
	if a.rv.input.Focused() {
		t.Fatal("answered type card input should be blurred")
	}
	a.rv.restyle(a)
	if a.rv.input.Focused() {
		t.Fatal("restyle() refocused v.input on an already-answered type card (B15)")
	}

	// 'l' advances on an answered card.
	a.Update(key("l"))
	if a.rv.i != 1 {
		t.Fatalf("'l' did not advance answered review card: i=%d, want 1", a.rv.i)
	}

	// Answer remaining cards to reach Done screen and verify missed summary + esc home when due == 0.
	a.rv.grade(a, true)
	a.Update(key("l")) // retry of sudoID
	a.rv.grade(a, true)
	a.Update(key("l")) // Done!
	if !a.rv.done {
		t.Fatalf("expected review done, got i=%d len=%d", a.rv.i, len(a.rv.ids))
	}
	fDone := plain(a.render())
	if !strings.Contains(fDone, "Missed") || !strings.Contains(fDone, sudoL.Steps[sudoI].Answer) {
		t.Errorf("review done missing compact missed-card summary:\n%s", fDone)
	}
	if foot := footerOf(a); !strings.Contains(foot, "esc home") {
		t.Errorf("review done (due==0) footer = %q, want esc home", foot)
	}
}

func TestArcadePicker60x18ShowsAllBestAndMeter(t *testing.T) {
	a := newApp(t, 60, 18, nil)
	a.openArcade()
	f := a.render()
	checkFrame(t, "60x18 arcade picker", f, 60, 18, false)
	pf := plain(f)
	if strings.Contains(pf, "best 0") {
		t.Errorf("60x18 unplayed arcade should not show noisy 'best 0':\n%s", pf)
	}
	if got := strings.Count(pf, "not played yet"); got != 4 {
		t.Errorf("60x18 unplayed arcade shows 'not played yet' %d times, want 4:\n%s", got, pf)
	}
	for _, want := range []string{"goal 210", "goal 6000", "goal 4700", "goal 13000"} {
		if !strings.Contains(pf, want) {
			t.Errorf("60x18 arcade missing aligned %q:\n%s", want, pf)
		}
	}
	// Body uses thin ─ meter when unplayed (no heavy ━ anywhere in body).
	bodyLines := strings.Split(pf, "\n")[1:17]
	bodyStr := strings.Join(bodyLines, "\n")
	if strings.Contains(bodyStr, "━") || !strings.Contains(bodyStr, "───────────────") {
		t.Errorf("60x18 unplayed arcade should use equal 15-cell thin ─ meter (no ━):\n%s", bodyStr)
	}
	if foot := footerOf(a); !strings.Contains(foot, "esc home") {
		t.Errorf("60x18 arcade footer = %q, want esc home", foot)
	}

	// Played games show plays · best B on stats row (or best B ✓ when goal reached),
	// never on the title row.
	a.st.RecordGame("rogue", 4120)
	a.st.RecordGame("sprint", progress.GameGoals["sprint"])
	fPlayed := plain(a.render())
	checkFrame(t, "60x18 arcade played", a.render(), 60, 18, false)
	for _, want := range []string{"1 play · best 4120", fmt.Sprintf("best %d ✓", progress.GameGoals["sprint"])} {
		if !strings.Contains(fPlayed, want) {
			t.Errorf("60x18 played arcade missing %q:\n%s", want, fPlayed)
		}
	}
	for _, ln := range strings.Split(fPlayed, "\n") {
		if (strings.Contains(ln, "Command Sprint") || strings.Contains(ln, "Runaway Processes")) && strings.Contains(ln, "best") {
			t.Errorf("arcade title row should not contain best: %q", ln)
		}
	}

	// At 60x18: compact DHH strip is left-aligned (col 0).
	chipStr := mascot.FacePlain(a.av.mood, a.mascotFrame())
	foundChip := false
	for _, ln := range strings.Split(pf, "\n") {
		if strings.Contains(ln, chipStr) {
			foundChip = true
			if !strings.HasPrefix(ln, chipStr) {
				t.Errorf("60x18 arcade compact DHH strip should be left-aligned at col 0, got %q", ln)
			}
			break
		}
	}
	if !foundChip {
		t.Errorf("60x18 arcade missing compact DHH strip %q:\n%s", chipStr, pf)
	}

	// Wide arcade (120x36): top-aligned portraitColumn aligns bubble top ╭ with card 1's ╭─ 1
	// AND keeps 2x2 grid from shifting horizontally OR vertically when bubble length changes.
	b := newApp(t, 120, 36, nil)
	b.openArcade()
	gridAndBubblePos := func() (col, row, bubRow int) {
		col, row, bubRow = -1, -1, -1
		for y, ln := range strings.Split(plain(b.render()), "\n") {
			if idx := strings.Index(ln, "╭─ 1 "); idx >= 0 {
				col = len([]rune(ln[:idx]))
				row = y
			}
			if bubRow < 0 && strings.Contains(ln, "╭────────") && !strings.Contains(ln, "╭─ 1 ") {
				bubRow = y
			} else if bubRow < 0 && strings.Contains(ln, "╭─ 1 ") && strings.Count(ln, "╭") >= 3 {
				bubRow = y
			}
		}
		return col, row, bubRow
	}
	b.av.say = "Go."
	c1, r1, b1 := gridAndBubblePos()
	b.av.say = "This is a much longer arcade mascot bubble that wraps over several rows in the side column."
	c2, r2, b2 := gridAndBubblePos()
	if c1 < 0 || c1 != c2 || r1 != r2 {
		t.Fatalf("wide arcade grid jittered: short=(%d,%d) long=(%d,%d)", c1, r1, c2, r2)
	}
	if b1 != r1 || b2 != r2 {
		t.Errorf("wide arcade bubble top not aligned with card 1 top: short(bub=%d,grid=%d) long(bub=%d,grid=%d)", b1, r1, b2, r2)
	}
}

func TestReviewTopAnchored(t *testing.T) {
	qL, qI := findStep(t, "quiz")
	tL, tI := findStep(t, "type")
	qID := lesson.CardID(qL, qI)
	tID := lesson.CardID(tL, tI)

	for _, sz := range [][2]int{{120, 36}, {100, 30}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			a := newApp(t, sz[0], sz[1], func(st *progress.State) {
				st.Cards[qID] = &progress.Card{Box: 1, Due: "2000-01-01"}
				st.Cards[tID] = &progress.Card{Box: 2, Due: "2000-01-01"}
			})
			a.openReview()
			a.rv.ids = []string{qID, tID}
			a.rv.i = 0
			a.rv.load(a)

			_, y0, _, _ := stage(sz[0], sz[1])
			wantTop := 2 + y0

			checkState := func(label, wantRail string) int {
				t.Helper()
				f := a.render()
				checkFrame(t, fmt.Sprintf("%dx%d %s", sz[0], sz[1], label), f, sz[0], sz[1], false)
				rows := strings.Split(plain(f), "\n")
				hdr := rows[a.fx.head[1]]
				if strings.Contains(hdr, "card ") {
					t.Errorf("%s: header right must not contain 'card ': %q", label, hdr)
				}
				if !strings.Contains(hdr, "󰑓 review") {
					t.Errorf("%s: header missing '󰑓 review': %q", label, hdr)
				}
				if a.rv.box[1] != wantTop {
					t.Errorf("%s: v.box[1] = %d, want %d (2+y0)", label, a.rv.box[1], wantTop)
				}
				railRow := rows[a.rv.box[1]-1]
				if !strings.Contains(railRow, wantRail) {
					t.Errorf("%s: rail row %d = %q, want %q", label, a.rv.box[1]-1, railRow, wantRail)
				}
				cardTop := rows[a.rv.box[1]]
				if !strings.Contains(cardTop, "┏━ ") {
					t.Errorf("%s: card top row %d = %q, want Review top border", label, a.rv.box[1], cardTop)
				}
				if sz[0] >= 112 {
					// Fixed 28x20 portraitColumn keeps tail ▾ on row 1+y0+5 right above head.
					tailRow := rows[1+y0+5]
					if !strings.Contains(tailRow, "▾") {
						t.Errorf("%s: expected bubble tail ▾ on row %d, got %q", label, 1+y0+5, tailRow)
					}
					if len(a.fx.keep) < 2 {
						t.Errorf("%s: expected keep rects for both card and portrait, got %v", label, a.fx.keep)
					}
				} else if len(a.fx.keep) != 1 || a.fx.keep[0] != a.rv.box {
					t.Errorf("%s: expected keep rect == v.box %v, got %v", label, a.rv.box, a.fx.keep)
				}
				return a.rv.box[1]
			}

			yQuiz := checkState("active quiz", "card 1 of 2")

			// Verify speech bubble length changes never shift card x or y.
			xBefore := a.rv.box[0]
			a.rv.say = "Go."
			_ = a.render()
			xShort, yShort := a.rv.box[0], a.rv.box[1]
			a.rv.say = "A long speech bubble with several sentences so it fills all four text lines inside the fixed slot."
			_ = a.render()
			if a.rv.box[0] != xBefore || a.rv.box[0] != xShort || a.rv.box[1] != yShort {
				t.Errorf("bubble length shifted card: (%d,%d) vs (%d,%d)", xShort, yShort, a.rv.box[0], a.rv.box[1])
			}

			a.rv.grade(a, true)
			yQuizAns := checkState("answered quiz", "card 1 of 2")

			a.Update(key("enter"))
			yType := checkState("active type", "card 2 of 2")

			a.rv.grade(a, true)
			yTypeAns := checkState("answered type", "card 2 of 2")

			if yQuiz != yQuizAns || yQuiz != yType || yQuiz != yTypeAns {
				t.Errorf("review card top row moved across states: quiz=%d quizAns=%d type=%d typeAns=%d",
					yQuiz, yQuizAns, yType, yTypeAns)
			}
		})
	}
}

func TestHumanDays(t *testing.T) {
	cases := []struct {
		n    int
		want string
	}{
		{0, "tomorrow"},
		{1, "tomorrow"},
		{3, "in 3 days"},
		{5, "in 5 days"},
		{13, "in 13 days"},
		{14, "in 2 weeks"},
		{21, "in 3 weeks"},
		{59, "in 8 weeks"},
		{60, "in 2 months"},
		{90, "in 3 months"},
		{729, "in 24 months"},
		{730, "in 2 years"},
		{900, "in 2 years"},
		{26324, "in 72 years"},
	}
	for _, tc := range cases {
		if got := humanDays(tc.n); got != tc.want {
			t.Errorf("humanDays(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}

	// Live "All caught up" screen formats far-future due dates via humanDays.
	qL, qI := findStep(t, "quiz")
	qID := lesson.CardID(qL, qI)
	farDue := time.Now().AddDate(0, 0, 90).Format("2006-01-02")
	a := newApp(t, 100, 30, func(st *progress.State) {
		st.Cards[qID] = &progress.Card{Box: 6, Due: farDue, Seen: 6}
	})
	a.openReview()
	if f := plain(a.render()); !strings.Contains(f, "in 3 months") {
		t.Errorf("all caught up missing humanDays 'in 3 months':\n%s", f)
	}
}

func TestCheatSheetSkipsDuplicateUsageAndP90NameW(t *testing.T) {
	a := newApp(t, 120, 36, nil)
	a.openCheats()

	// p90 nameW is strictly narrower than the old 22-column cap, giving descriptions generous room.
	if a.cs.nameW < 8 || a.cs.nameW >= 22 {
		t.Fatalf("p90 nameW = %d, want in [8, 22)", a.cs.nameW)
	}

	// Find pwd (Usage == Name) and ls (Usage != Name).
	pwdIdx, lsIdx := -1, -1
	for i, idx := range a.cs.res {
		switch a.cs.all[idx].Name {
		case "pwd":
			pwdIdx = i
		case "ls":
			lsIdx = i
		}
	}
	if pwdIdx < 0 || lsIdx < 0 {
		t.Fatalf("missing pwd (%d) or ls (%d) in cheats", pwdIdx, lsIdx)
	}

	for _, sz := range [][2]int{{120, 36}, {60, 18}} {
		a.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		a.cs.sel = pwdIdx
		fPwd := a.render()
		checkFrame(t, fmt.Sprintf("cheats pwd %dx%d", sz[0], sz[1]), fPwd, sz[0], sz[1], false)
		x, _, bw, bh := cheatBox(sz[0], sz[1])
		stacked, _, rw, lh, _ := cheatSplit(bw, bh)
		rows := strings.Split(plain(fPwd), "\n")
		var detLines []string
		if stacked {
			// Details box starts after header + top margin + search(3) + list(lh).
			_, y, _, _ := cheatBox(sz[0], sz[1])
			start := 1 + y + 3 + lh
			for r := start; r < len(rows)-1; r++ {
				detLines = append(detLines, rows[r])
			}
		} else {
			for _, row := range rows {
				detLines = append(detLines, xansi.Cut(row, x+bw-rw, x+bw))
			}
		}
		// Count standalone "pwd" lines inside Details body (excluding top border & "$ pwd" example).
		pwdStandalone := 0
		for _, dl := range detLines {
			tr := strings.TrimSpace(strings.Trim(dl, "│ "))
			if tr == "pwd" {
				pwdStandalone++
			}
		}
		wantStandalone := 1 // wide Details has title row "pwd" only, no duplicate usage row
		if stacked {
			wantStandalone = 0 // stacked Details puts "pwd" in the top border, no duplicate usage row
		}
		if pwdStandalone != wantStandalone {
			t.Errorf("%dx%d pwd Details has %d standalone 'pwd' rows, want %d (duplicate usage not skipped):\n%s",
				sz[0], sz[1], pwdStandalone, wantStandalone, strings.Join(detLines, "\n"))
		}

		// ls has distinct Usage ("ls [-l] [-a] [-h] [PATH...]"), so it must still render.
		a.cs.sel = lsIdx
		fLs := plain(a.render())
		if !strings.Contains(fLs, "ls [-l]") {
			t.Errorf("%dx%d ls Details missing non-duplicate usage:\n%s", sz[0], sz[1], fLs)
		}
	}
}

func TestPortraitColumnAndOptionsCraft(t *testing.T) {
	a := newApp(t, 120, 36, nil)
	for _, say := range []string{"", "Go.", "Short quip here.", "A much longer line of DHH wisdom that wraps across multiple lines inside the fixed 28-column speech bubble slot above his portrait."} {
		col := a.portraitColumn(mascot.Wave, 0, say, 6)
		if len(col) != 20 {
			t.Fatalf("portraitColumn(%q) len = %d, want 20", say, len(col))
		}
		for i, row := range col {
			if w := xansi.StringWidth(row); w != 28 {
				t.Errorf("portraitColumn(%q) row %d width = %d, want 28: %q", say, i, w, plain(row))
			}
		}
		if strings.TrimSpace(say) != "" && !strings.Contains(plain(col[5]), "▾") {
			t.Errorf("portraitColumn(%q) row 5 missing bottom-aligned tail ▾: %q", say, plain(col[5]))
		}
	}

	// Options: "󰘮 options" crumb and mono-safe ◉ / ○ value toggles.
	a.openOptions()
	fOpt := plain(a.render())
	if hdr := headerOf(a); !strings.Contains(hdr, "󰘮 options") {
		t.Errorf("options header missing '󰘮 options': %q", hdr)
	}
	for _, want := range []string{"◉ full", "○ short", "◉ on", "○ off"} {
		if !strings.Contains(fOpt, want) {
			t.Errorf("options missing mono-safe toggle %q:\n%s", want, fOpt)
		}
	}
	// Toggle Effects (row 1) off -> becomes ○ on / ◉ off.
	a.Update(key("down"))
	a.Update(key("enter"))
	fOff := plain(a.render())
	if !strings.Contains(fOff, "○ on") || !strings.Contains(fOff, "◉ off") {
		t.Errorf("toggled Effects off missing '○ on' / '◉ off':\n%s", fOff)
	}
}

func TestHostScreensNoMidWordEllipsis(t *testing.T) {
	badEll := regexp.MustCompile(`\S …|[,;:(]…`)
	check := func(name string, f string) {
		t.Helper()
		for i, ln := range strings.Split(plain(f), "\n") {
			if i == 0 {
				continue // header left-truncation uses "… › "
			}
			if badEll.MatchString(ln) {
				t.Errorf("%s row %d has bad ellipsis (%q):\n%s", name, i, badEll.FindString(ln), ln)
			}
		}
	}

	qL, qI := findStep(t, "quiz")
	tL, tI := findStep(t, "type")
	qID := lesson.CardID(qL, qI)
	tID := lesson.CardID(tL, tI)

	for _, sz := range [][2]int{{60, 18}, {80, 24}, {100, 30}, {120, 36}} {
		tag := fmt.Sprintf("%dx%d", sz[0], sz[1])
		a := newApp(t, sz[0], sz[1], func(st *progress.State) {
			l := curriculum(t).Tracks[0].Lessons[0]
			st.Done[l.ID] = make([]bool, len(l.Steps))
			st.Done[l.ID][0] = true
			st.Done[l.ID][1] = true
			st.LastLesson = l.ID
			st.Cards[qID] = &progress.Card{Box: 1, Due: "2000-01-01"}
			st.Cards[tID] = &progress.Card{Box: 2, Due: "2000-01-01"}
		})
		check(tag+" home", a.render())
		a.openTracks()
		check(tag+" tracks", a.render())
		a.focusL = true
		check(tag+" tracks lessons", a.render())
		a.launchModal = true
		check(tag+" tracks chooser", a.render())
		a.launchModal = false

		a.openReview()
		check(tag+" review active", a.render())
		a.rv.grade(a, true)
		check(tag+" review answered", a.render())
		a.rv.i = len(a.rv.ids)
		a.rv.load(a)
		check(tag+" review done", a.render())

		a.openCheats()
		check(tag+" cheats", a.render())
		// Also spot-check long-named commands in cheats list.
		for _, q := range []string{"omarchy", "head", "chmod", "zzznomatch"} {
			a.cs.input.SetValue(q)
			a.cs.filter()
			check(tag+" cheats "+q, a.render())
		}

		a.openArcade()
		check(tag+" arcade", a.render())
		a.st.RecordGame("rogue", 4120)
		a.st.RecordGame("sprint", progress.GameGoals["sprint"])
		check(tag+" arcade played", a.render())

		a.openOptions()
		check(tag+" options", a.render())
	}
}

func TestOptionsConstantHeight(t *testing.T) {
	type optState struct {
		sel, actionSel int
	}
	states := []optState{
		{0, 0}, {1, 0}, {2, 0}, {3, 0},
		{len(options), 0}, {len(options), 1},
	}
	for _, sz := range [][2]int{{120, 36}, {80, 24}, {60, 18}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			a := newApp(t, sz[0], sz[1], nil)
			a.openOptions()
			wantTop, wantBot := -1, -1
			for idx, st := range states {
				a.ov.sel = st.sel
				a.ov.actionSel = st.actionSel
				f := a.render()
				checkFrame(t, fmt.Sprintf("options %dx%d state %d", sz[0], sz[1], idx), f, sz[0], sz[1], false)
				rows := strings.Split(plain(f), "\n")
				top, bot := -1, -1
				for y, r := range rows {
					if strings.Contains(r, "╭") && strings.Contains(r, "Options") {
						top = y
					}
					if strings.Contains(r, "╰") && strings.Contains(r, "╯") {
						bot = y
					}
				}
				if top < 0 || bot < 0 {
					t.Fatalf("state %d: could not find Options box borders:\n%s", idx, plain(f))
				}
				if wantTop < 0 {
					wantTop, wantBot = top, bot
				} else if top != wantTop || bot != wantBot {
					t.Errorf("state %d (sel=%d act=%d): box rows [%d..%d], want [%d..%d]\n%s",
						idx, st.sel, st.actionSel, top, bot, wantTop, wantBot, plain(f))
				}
				// Verify no 2-row blank hole immediately after the last option ("Sound").
				for y, r := range rows {
					if strings.Contains(r, "Sound") && y+2 < bot {
						empty1 := strings.TrimSpace(strings.Trim(rows[y+1], "│ ")) == ""
						empty2 := strings.TrimSpace(strings.Trim(rows[y+2], "│ ")) == ""
						if empty1 && empty2 {
							t.Errorf("state %d: 2-row blank hole after Sound:\n%s", idx, plain(f))
						}
						break
					}
				}
			}
		})
	}
}

func TestReviewRailStable(t *testing.T) {
	// Collect 5 distinct card IDs.
	var cardIDs []string
	for _, tr := range curriculum(t).Tracks {
		for _, l := range tr.Lessons {
			for si := range l.Steps {
				if l.Steps[si].IsCard() {
					cardIDs = append(cardIDs, lesson.CardID(l, si))
					if len(cardIDs) == 5 {
						goto collected
					}
				}
			}
		}
	}
collected:
	segWidths := func(railLine string) []int {
		idx := strings.Index(railLine, "card ")
		if idx < 0 {
			return nil
		}
		barPart := strings.TrimSpace(railLine[:idx])
		if barPart == "" {
			return nil
		}
		var out []int
		for _, field := range strings.Fields(barPart) {
			out = append(out, len([]rune(field)))
		}
		return out
	}

	cases := []struct {
		w, h, n int
	}{
		{60, 18, 2},
		{120, 36, 2},
		{120, 36, 5},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%dx%d_%dcards", tc.w, tc.h, tc.n), func(t *testing.T) {
			ids := slices.Clone(cardIDs[:tc.n])
			a := newApp(t, tc.w, tc.h, func(st *progress.State) {
				for _, cid := range ids {
					st.Cards[cid] = &progress.Card{Box: 2, Due: "2000-01-01"}
				}
			})
			a.openReview()
			a.rv.resetSession(slices.Clone(ids), false)
			a.rv.load(a)

			fBefore := a.render()
			checkFrame(t, "rail before", fBefore, tc.w, tc.h, false)
			rowsBefore := strings.Split(plain(fBefore), "\n")
			railBefore := rowsBefore[a.rv.box[1]-1]
			wsBefore := segWidths(xansi.Cut(railBefore, a.rv.box[0], a.rv.box[0]+a.rv.box[2]))
			if len(wsBefore) != tc.n {
				t.Fatalf("before miss: got %d segments (%v) on %q, want %d", len(wsBefore), wsBefore, railBefore, tc.n)
			}

			// Miss card 1 -> re-queues at end of session (n -> n+1).
			a.rv.grade(a, false)
			fMiss := a.render()
			checkFrame(t, "rail after miss", fMiss, tc.w, tc.h, false)
			railMiss := strings.Split(plain(fMiss), "\n")[a.rv.box[1]-1]
			wsMiss := segWidths(xansi.Cut(railMiss, a.rv.box[0], a.rv.box[0]+a.rv.box[2]))
			if len(wsMiss) != tc.n+1 {
				t.Fatalf("after miss: got %d segments (%v) on %q, want %d", len(wsMiss), wsMiss, railMiss, tc.n+1)
			}
			for i, w := range wsMiss {
				if w != wsBefore[0] {
					t.Errorf("after miss: segment %d width = %d, want %d (before=%v after=%v)\nbefore: %q\nafter:  %q",
						i, w, wsBefore[0], wsBefore, wsMiss, railBefore, railMiss)
				}
			}

			// Advance to card 2: segment widths stay identical AND mood resets to Idle (not Oops).
			a.Update(key("enter"))
			if a.rv.mood != mascot.Idle {
				t.Errorf("mood on fresh card 2 = %v, want Idle", a.rv.mood)
			}
			fNext := a.render()
			checkFrame(t, "rail card 2", fNext, tc.w, tc.h, false)
			railNext := strings.Split(plain(fNext), "\n")[a.rv.box[1]-1]
			wsNext := segWidths(xansi.Cut(railNext, a.rv.box[0], a.rv.box[0]+a.rv.box[2]))
			if len(wsNext) != tc.n+1 || wsNext[0] != wsBefore[0] {
				t.Errorf("card 2 rail segments = %v, want %d segments of width %d: %q", wsNext, tc.n+1, wsBefore[0], railNext)
			}
			if tc.w < 112 && strings.Contains(plain(fNext), "[>~<]") {
				t.Errorf("stale Oops chip [>~<] lingered on fresh card 2:\n%s", plain(fNext))
			}
		})
	}

	// Large session (>10 cards at 60×18): seg < 1 uses continuous meter (single contiguous bar, no gaps).
	var many []string
	for _, tr := range curriculum(t).Tracks {
		for _, l := range tr.Lessons {
			for si := range l.Steps {
				if l.Steps[si].IsCard() {
					many = append(many, lesson.CardID(l, si))
					if len(many) == 12 {
						goto gotMany
					}
				}
			}
		}
	}
gotMany:
	am := newApp(t, 60, 18, func(st *progress.State) {
		for _, cid := range many {
			st.Cards[cid] = &progress.Card{Box: 1, Due: "2000-01-01"}
		}
	})
	am.openReview()
	fm := am.render()
	checkFrame(t, "60x18 12-card meter rail", fm, 60, 18, false)
	railM := strings.Split(plain(fm), "\n")[am.rv.box[1]-1]
	if ws := segWidths(railM); len(ws) != 1 {
		t.Errorf("12-card 60x18 rail should fall back to continuous s.meter (1 contiguous bar), got %v on %q", ws, railM)
	}
}
