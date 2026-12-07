package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/josephkim-arch/omalearn/v2/internal/arcade"
	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
)

func TestMainMenuSequentialNavigation(t *testing.T) {
	// Fresh Main Menu: pure ↑↓ vertical navigation with Your Path context (no Tab, no Trophies, no XP).
	a := newApp(t, 120, 36, nil)
	f := plain(a.render())
	for _, want := range []string{"Main Menu", "Track 1/", "First Steps", "Learn", "Daily challenge", "Review", "Arcade", "Cheat sheet", "Options", "Quit"} {
		if !strings.Contains(f, want) {
			t.Errorf("120×36 Main Menu missing %q:\n%s", want, f)
		}
	}
	for _, forbid := range []string{"Trophies", " xp", "Lv 1", "Music:"} {
		if strings.Contains(f, forbid) {
			t.Errorf("120×36 Main Menu should not show %q:\n%s", forbid, f)
		}
	}
	// Up once from item 0 wraps straight to Quit; Enter quits.
	a.Update(key("up"))
	items := a.mainMenuItems()
	if items[a.clampMainMenu(items)] != mmQuit {
		t.Fatalf("up from top: got %v, want mmQuit", items[a.clampMainMenu(items)])
	}
	if !strings.Contains(plain(a.render()), "▸ Quit") {
		t.Fatalf("Quit not highlighted:\n%s", plain(a.render()))
	}
	// Right arrow on Quit must NOT accidentally quit.
	if cmd := a.updateHome(key("right")); quits(cmd) {
		t.Fatal("right arrow on Quit should not quit")
	}
	if cmd := a.updateHome(key("enter")); !quits(cmd) {
		t.Fatal("Enter on Quit did not quit")
	}

	// Sequential navigation into every sub-screen via ↑↓ + Enter and back via Esc.
	targets := []struct {
		id  mainMenuID
		scr screen
	}{
		{mmLearn, scrTracks},
		{mmReview, scrReview},
		{mmArcade, scrArcade},
		{mmCheats, scrCheats},
		{mmOptions, scrOptions},
	}
	for _, tc := range targets {
		b := newApp(t, 100, 30, nil)
		for i, id := range b.mainMenuItems() {
			if id == tc.id {
				for range i {
					b.Update(key("down"))
				}
				break
			}
		}
		b.Update(key("enter"))
		if b.scr != tc.scr {
			t.Fatalf("Enter on %v: scr=%v, want %v", tc.id, b.scr, tc.scr)
		}
		if tc.id == mmLearn {
			// Learn opens focused on the current lesson inside Learning Path;
			// Esc steps back to Tracks, then Esc returns to Main Menu.
			if !b.focusL {
				t.Fatal("Learn did not land focused on the current lesson")
			}
			b.Update(key("esc"))
			if b.scr != scrTracks || b.focusL {
				t.Fatalf("first Esc from Learn: scr=%v focusL=%v, want scrTracks false", b.scr, b.focusL)
			}
		}
		b.Update(key("esc"))
		if b.scr != scrHome {
			t.Fatalf("Esc from %v: scr=%v, want scrHome", tc.scr, b.scr)
		}
	}

	// At 60×18: Your Path + all 7 menu items fit without scrolling.
	c := newApp(t, 60, 18, nil)
	cf := plain(c.render())
	checkFrame(t, "60x18 main menu", c.render(), 60, 18, false)
	for _, want := range []string{"First Steps", "Learn", "Daily challenge", "Review", "Arcade", "Cheat sheet", "Options", "Quit"} {
		if !strings.Contains(cf, want) {
			t.Errorf("60×18 Main Menu missing %q:\n%s", want, cf)
		}
	}
}

func TestMainMenuStatusAndPortrait(t *testing.T) {
	// Due card + daily done shown directly in Main Menu metadata.
	l, si := findStep(t, "quiz")
	a := newApp(t, 120, 36, func(st *progress.State) {
		st.Cards[lesson.CardID(l, si)] = &progress.Card{Box: 1, Due: "2000-01-01"}
		st.CompleteDaily()
	})
	f := plain(a.render())
	if !strings.Contains(f, "done") || !strings.Contains(f, "1 due") {
		t.Fatalf("Main Menu missing daily done / due count:\n%s", f)
	}
	// Wide Main Menu displays the 28×14 DHH portrait + stacked bubble tail.
	art := mascot.HomeArt(0)
	if !strings.Contains(f, art[len(art)-1]) || !strings.Contains(f, "▾") {
		t.Fatalf("120×36 Main Menu missing DHH portrait or stacked bubble tail:\n%s", f)
	}
	// Medium 80×24 shows compact animated face chip beside DHH speech bubble.
	b := newApp(t, 80, 24, nil)
	bf := plain(b.render())
	if !strings.Contains(bf, mascot.HomeFacePlain(0)) || !strings.Contains(bf, "◂") {
		t.Errorf("80×24 Main Menu expected compact DHH face chip:\n%s", bf)
	}
}

func TestHomeGreetingWraps(t *testing.T) {
	long := "This is an eighty character greeting line meant to wrap cleanly across two lines."
	for _, sz := range [][2]int{{80, 24}, {100, 32}, {120, 36}} {
		a := newApp(t, sz[0], sz[1], nil)
		a.greet = long
		f := squash(a.render())
		if !strings.Contains(f, "across two lines.") {
			t.Errorf("%dx%d: wrapped greeting truncated:\n%s", sz[0], sz[1], plain(a.render()))
		}
	}
}

func TestHomeCrumbNeverCut(t *testing.T) {
	for _, sz := range [][2]int{{60, 18}, {80, 24}, {100, 30}, {120, 36}} {
		a := newApp(t, sz[0], sz[1], nil)
		hdr := strings.Split(plain(a.render()), "\n")[0]
		if strings.Contains(hdr, "…") {
			t.Errorf("%dx%d: header truncated: %q", sz[0], sz[1], hdr)
		}
	}
	l, si := findStep(t, "quiz")
	a := newApp(t, 60, 18, func(st *progress.State) {
		st.Cards[lesson.CardID(l, si)] = &progress.Card{Box: 1, Due: "2000-01-01"}
	})
	hdr := strings.Split(plain(a.render()), "\n")[0]
	if !strings.Contains(hdr, subtitle) || strings.Contains(hdr, "…") {
		t.Errorf("60×18 with due cards: expected full slogan in header, got %q", hdr)
	}
}

func TestHomeIdleStable(t *testing.T) {
	a := newApp(t, 120, 36, nil)
	a.advance(5 * 1e9) // settle shimmer
	r1 := a.render()
	r2 := a.render()
	if r1 != r2 {
		t.Fatal("settled 120×36 Home frame is not byte-identical across renders")
	}
}

func TestHomeAmbientAnimation(t *testing.T) {
	a := newApp(t, 120, 36, nil)
	if !a.homeAnimOn || a.homePose() != 0 {
		t.Fatalf("expected home ambient timer armed at pose 0, got on=%v pose=%d", a.homeAnimOn, a.homePose())
	}
	gen := a.homeAnimGen
	seenFrames := map[string]bool{a.render(): true}
	seenPoses := map[int]bool{a.homePose(): true}
	for i := 0; i < len(homeScript)+4; i++ {
		_, cmd := a.Update(homeAnimTick{gen: gen})
		if cmd == nil {
			t.Fatalf("step %d: expected next homeAnimTick cmd", i)
		}
		frame := a.render()
		checkFrame(t, "home anim", frame, 120, 36, false)
		seenFrames[frame] = true
		seenPoses[a.homePose()] = true
	}
	if len(seenPoses) < 5 || len(seenFrames) < 5 {
		t.Fatalf("expected subtle Home animation across >=5 poses, saw %d poses / %d frames", len(seenPoses), len(seenFrames))
	}
	if a.homeBeat < homeLoopStart {
		t.Fatalf("expected wrapped beat >= %d, got %d", homeLoopStart, a.homeBeat)
	}
	prevBeat := a.homeBeat
	if cmd := a.onHomeAnimTick(gen - 1); cmd != nil || a.homeBeat != prevBeat {
		t.Fatal("stale homeAnimTick was not ignored")
	}
	// Leaving Main Menu (including into Tracks) stops the ambient timer.
	a.openTracks()
	if a.homeAnimOn || a.onHomeAnimTick(gen) != nil {
		t.Fatal("home ambient animation kept running after leaving Main Menu")
	}
	for _, tweak := range []func(*progress.State){
		func(st *progress.State) { st.Settings.Effects = false },
		func(st *progress.State) { st.Settings.Mascot = false },
	} {
		b := newApp(t, 120, 36, tweak)
		if b.homeAnimOn || b.homePose() != 0 {
			t.Fatalf("expected no home ambient animation: on=%v pose=%d", b.homeAnimOn, b.homePose())
		}
		if cmd := b.onHomeAnimTick(b.homeAnimGen); cmd != nil {
			t.Fatal("homeAnimTick scheduled when disabled")
		}
	}
}

func TestTracksBrowserAndSequentialBack(t *testing.T) {
	// Track titles stay whole at 80×24, 100×30, 120×36.
	for _, sz := range [][2]int{{80, 24}, {100, 30}, {120, 36}} {
		a := newApp(t, sz[0], sz[1], nil)
		a.openTracks()
		f := plain(a.render())
		for _, tr := range a.cur.Tracks {
			if !strings.Contains(f, tr.Title) {
				t.Errorf("%dx%d: track title %q truncated:\n%s", sz[0], sz[1], tr.Title, f)
			}
		}
	}
	// Lesson titles stay whole across every track at 60×18, 100×30, 120×36.
	for _, sz := range [][2]int{{60, 18}, {100, 30}, {120, 36}} {
		a := newApp(t, sz[0], sz[1], nil)
		a.openTracks()
		a.focusL = true
		for ti, tr := range a.cur.Tracks {
			a.track, a.lsn = ti, 0
			f := plain(a.render())
			for _, ls := range tr.Lessons {
				if !strings.Contains(f, ls.Title) {
					t.Errorf("%dx%d track %q: lesson title %q truncated:\n%s", sz[0], sz[1], tr.Title, ls.Title, f)
				}
			}
		}
	}

	// Sequential flow: Main Menu -> Tracks -> Lessons -> Lesson -> Esc back to Tracks -> Esc back to Main Menu.
	a := newApp(t, 60, 18, nil)
	a.openTracks()
	l0 := a.curTrack().Lessons[0]
	a.Update(key("enter")) // Tracks -> Lessons
	if !a.focusL || !strings.Contains(plain(a.render()), l0.Title) {
		t.Fatal("enter on Tracks did not enter Lessons")
	}
	a.Update(key("enter")) // Lessons -> Lesson
	if a.scr != scrLesson || a.ls.l != l0 {
		t.Fatalf("enter on Lessons did not open %q", l0.ID)
	}
	a.Update(key("esc")) // Lesson -> back to Tracks!
	if a.scr != scrTracks || !a.focusL {
		t.Fatalf("esc from lesson opened via Tracks: scr=%v focusL=%v, want scrTracks true", a.scr, a.focusL)
	}
	a.Update(key("left")) // Lessons -> Tracks
	if a.scr != scrTracks || a.focusL {
		t.Fatalf("left from Lessons: scr=%v focusL=%v, want scrTracks false", a.scr, a.focusL)
	}
	a.Update(key("left")) // Tracks -> Main Menu!
	if a.scr != scrHome {
		t.Fatalf("left from Tracks did not return to Main Menu (scr=%v)", a.scr)
	}
}

func TestTracksButtonAndTargetLesson(t *testing.T) {
	a := newApp(t, 120, 36, func(st *progress.State) {
		tr := curriculum(t).Tracks[1]
		st.Finished[tr.Lessons[0].ID] = "2026-01-01"
		st.Finished[tr.Lessons[1].ID] = "2026-01-01"
	})
	a.openTracks()
	if f := plain(a.render()); !strings.Contains(f, "Pick a lesson") {
		t.Fatalf("tracks focused missing Pick a lesson:\n%s", f)
	}
	a.Update(key("down"))
	if a.track != 1 || a.lsn != 2 {
		t.Fatalf("after moving onto track 1: track=%d lsn=%d, want 1, 2", a.track, a.lsn)
	}
	a.Update(key("enter")) // focus Lessons
	if !a.focusL || !strings.Contains(plain(a.render()), "Start lesson 03") {
		t.Fatalf("expected Start lesson 03:\n%s", plain(a.render()))
	}
	l2 := a.curTrack().Lessons[2]
	a.st.Done[l2.ID] = []bool{true}
	if f := plain(a.render()); !strings.Contains(f, "Continue lesson 03") {
		t.Fatalf("resumable lesson missing Continue lesson 03:\n%s", f)
	}
	a.st.Finished[l2.ID] = "2026-01-01"
	if f := plain(a.render()); !strings.Contains(f, "Revisit lesson 03") {
		t.Fatalf("finished lesson missing Revisit lesson 03:\n%s", f)
	}
}

func TestContinueAndStartFresh(t *testing.T) {
	prep := func(st *progress.State) {
		l := curriculum(t).Tracks[0].Lessons[0]
		st.Done[l.ID] = make([]bool, len(l.Steps))
		st.Done[l.ID][0] = true
		st.Done[l.ID][1] = true
		st.LastLesson = l.ID
	}

	// 1. Unified Learn flow: Main Menu shows Your Path context -> Enter opens
	// Learning Path focused on the in-progress lesson -> Enter opens inline
	// Continue / Start fresh chooser with step context!
	a := newApp(t, 120, 36, prep)
	f := plain(a.render())
	if !strings.Contains(f, "First Steps") || !strings.Contains(f, "step 3/") {
		t.Fatalf("Main Menu should show Your Path and current step:\n%s", f)
	}
	a.Update(key("enter")) // Learn -> Learning Path (focused on lesson 01)
	if a.scr != scrTracks || !a.focusL || a.track != 0 || a.lsn != 0 {
		t.Fatalf("Enter on Learn: scr=%v focusL=%v track=%d lsn=%d", a.scr, a.focusL, a.track, a.lsn)
	}
	a.Update(key("enter")) // In-progress lesson -> inline Continue / Start fresh chooser
	if !a.launchModal || a.launchSel != 0 {
		t.Fatalf("Enter on in-progress lesson did not open inline launch chooser: modal=%v sel=%d", a.launchModal, a.launchSel)
	}
	mf := plain(a.render())
	for _, want := range []string{"Continue from step 3", "Start fresh from step 1", "Next:"} {
		if !strings.Contains(mf, want) {
			t.Fatalf("inline launch chooser missing %q:\n%s", want, mf)
		}
	}
	checkFrame(t, "120x36 launch modal", a.render(), 120, 36, false)
	// Confirm choice 0 (Continue) -> opens directly at step 3 (index 2).
	a.Update(key("enter"))
	if a.scr != scrLesson || a.ls.step != 2 {
		t.Fatalf("Continue: scr=%v step=%d, want scrLesson 2", a.scr, a.ls.step)
	}
	// Inside resumed lesson: first shift+enter arms confirmation, second restarts at step 1 (index 0).
	a.Update(prepDoneMsg{step: 2})
	a.Update(key("shift+enter"))
	if !a.ls.confirmRestart || a.ls.step != 2 {
		t.Fatalf("first shift+enter inside resumed lesson: confirmRestart=%v step=%d, want true 2", a.ls.confirmRestart, a.ls.step)
	}
	a.Update(key("shift+enter"))
	if a.ls.step != 0 {
		t.Fatalf("second shift+enter inside resumed lesson: step=%d, want 0", a.ls.step)
	}
	a.Update(key("esc"))
	if a.scr != scrTracks {
		t.Fatalf("Esc from lesson opened via Learning Path: scr=%v, want scrTracks", a.scr)
	}

	// 2. Inline chooser: pick Start fresh from step 1 -> opens step 1 preserving progress.
	b := newApp(t, 60, 18, prep)
	l0 := b.curTrack().Lessons[0]
	b.Update(key("enter")) // Learn -> Learning Path
	b.Update(key("enter")) // open inline chooser
	checkFrame(t, "60x18 launch modal", b.render(), 60, 18, false)
	b.Update(key("down")) // Start fresh from step 1
	b.Update(key("enter"))
	if b.scr != scrLesson || b.ls.step != 0 {
		t.Fatalf("Inline Start fresh: scr=%v step=%d, want scrLesson 0", b.scr, b.ls.step)
	}
	if b.st.Count(l0.ID) != 2 {
		t.Fatalf("start fresh should preserve earned progress, got %d", b.st.Count(l0.ID))
	}

	// 3. Inline chooser: Esc cancels cleanly back to lesson list.
	c := newApp(t, 100, 30, prep)
	c.Update(key("enter")) // Learn -> Learning Path
	c.Update(key("enter")) // open inline chooser
	c.Update(key("esc"))   // cancel
	if c.launchModal || c.scr != scrTracks || !c.focusL {
		t.Fatalf("Esc on launch chooser: modal=%v scr=%v focusL=%v", c.launchModal, c.scr, c.focusL)
	}

	// 4. Fast-path shift+enter on Learning Path starts fresh directly (skipping chooser).
	c.Update(key("shift+enter"))
	if c.scr != scrLesson || c.ls.step != 0 {
		t.Fatalf("Learning Path shift+enter: scr=%v step=%d", c.scr, c.ls.step)
	}

	// 5. Guide Steps tab: up to row 0 (guideSel == -1) restarts cleanly at step 1.
	e := newApp(t, 100, 30, prep)
	e.openLesson(e.curTrack().Lessons[0])
	e.Update(prepDoneMsg{step: e.ls.step})
	e.Update(key("alt+g"))
	e.Update(key("3")) // Steps tab
	for e.ls.guideSel >= 0 {
		e.Update(key("up"))
	}
	if !strings.Contains(plain(e.render()), "Start from step 1") {
		t.Fatalf("Guide Steps missing Start from step 1:\n%s", plain(e.render()))
	}
	e.Update(key("enter"))
	if e.ls.guide != 0 || e.ls.step != 0 {
		t.Fatalf("Guide Start from step 1: guide=%d step=%d", e.ls.guide, e.ls.step)
	}
}

func TestSecondaryScreensArrowButtons(t *testing.T) {
	a := newApp(t, 100, 30, nil)
	a.openOptions()
	for range len(options) {
		a.Update(key("down"))
	}
	a.Update(key("right")) // Back to home
	if !strings.Contains(plain(a.render()), "▸ Back to home") {
		t.Fatalf("options Back to home not highlighted:\n%s", plain(a.render()))
	}
	a.Update(key("enter"))
	if a.scr != scrHome {
		t.Fatalf("options Back to home: scr=%v, want scrHome", a.scr)
	}

	a.openArcade()
	a.Update(key("left")) // wraps to Back to home
	if !strings.Contains(plain(a.render()), "▸ Back to home") {
		t.Fatalf("arcade Back to home not highlighted:\n%s", plain(a.render()))
	}
	a.Update(key("enter"))
	if a.scr != scrHome {
		t.Fatalf("arcade Back to home: scr=%v, want scrHome", a.scr)
	}

	l := a.curTrack().Lessons[0]
	a.openLesson(l)
	a.ls.step = len(l.Steps) - 1
	a.ls.next(a)
	a.Update(key("right")) // Review
	if !strings.Contains(plain(a.render()), "▸ Review") {
		t.Fatalf("done screen Review button not highlighted:\n%s", plain(a.render()))
	}
	a.Update(key("right")) // Home
	a.Update(key("enter"))
	if a.scr != scrHome {
		t.Fatalf("done screen Home button: scr=%v, want scrHome", a.scr)
	}

	a.openReview()
	if !strings.Contains(plain(a.render()), "▸ Open Learn") {
		t.Fatalf("empty review missing Open Learn button:\n%s", plain(a.render()))
	}
	a.Update(key("right")) // Back to home
	if !strings.Contains(plain(a.render()), "▸ Back to home") {
		t.Fatalf("empty review missing Back to home button:\n%s", plain(a.render()))
	}
	a.Update(key("enter"))
	if a.scr != scrHome {
		t.Fatalf("empty review Enter: scr=%v, want scrHome", a.scr)
	}
}

func TestTracksFooterKeepsBackAt60x18(t *testing.T) {
	// Resumable lesson on scrTracks at 60x18 keeps ←/esc tracks visible!
	a := newApp(t, 60, 18, func(st *progress.State) {
		l := curriculum(t).Tracks[0].Lessons[0]
		st.Done[l.ID] = make([]bool, len(l.Steps))
		st.Done[l.ID][0] = true
		st.LastLesson = l.ID
	})
	// Home screen dynamically reports arcade game count.
	if fHome := plain(a.render()); !strings.Contains(fHome, fmt.Sprintf("%d mini-games", len(arcade.Games()))) {
		t.Errorf("60x18 Home missing dynamic arcade count:\n%s", fHome)
	}

	a.openTracks()
	a.focusL = true
	a.track, a.lsn = 0, 0
	f := a.render()
	checkFrame(t, "60x18 tracks resumable", f, 60, 18, false)
	if foot := footerOf(a); !strings.Contains(foot, "←/esc tracks") {
		t.Errorf("60x18 resumable tracks footer = %q, want ←/esc tracks", foot)
	}

	// Empty tracks fallback footer lists only esc menu (no non-working ↑↓ or enter).
	emptyApp := newApp(t, 60, 18, nil)
	emptyApp.cur = &lesson.Curriculum{}
	emptyApp.openTracks()
	ef := emptyApp.render()
	checkFrame(t, "60x18 empty tracks", ef, 60, 18, false)
	efoot := footerOf(emptyApp)
	if !strings.Contains(efoot, "esc menu") || strings.Contains(efoot, "↑↓") || strings.Contains(efoot, "enter") {
		t.Errorf("empty tracks footer = %q, want only esc menu", efoot)
	}
}

func TestHomeNoRedundantProgressAndChooserCraft(t *testing.T) {
	// Wide Home: the logo is the header, and nothing repeats the course progress.
	a := newApp(t, 120, 36, nil)
	f := plain(a.render())
	body := f
	if strings.Contains(f, "omalearn") {
		t.Errorf("120x36 Home repeats the logo in a header:\n%s", f)
	}
	if strings.Contains(body, "0/53 lessons") || strings.Contains(body, "0 of 53 lessons") {
		t.Errorf("120x36 Home body repeats course progress:\n%s", body)
	}
	if !strings.Contains(body, subtitle) {
		t.Errorf("120x36 Home missing tagline %q:\n%s", subtitle, body)
	}
	if !strings.Contains(body, "Pick up your path, restart, or browse all tracks") {
		t.Errorf("120x36 Home missing full Learn description:\n%s", body)
	}

	// Narrow Home (60x18): picks clean short Learn description with no mid-word cut.
	narrow := newApp(t, 60, 18, nil)
	fn := plain(narrow.render())
	if !strings.Contains(fn, "Continue, restart or browse tracks") {
		t.Errorf("60x18 Home expected short Learn description:\n%s", fn)
	}

	// Inline Continue / Start fresh chooser: "2 of N done" label and 2-line Next: preview on tall panes.
	l := curriculum(t).Tracks[0].Lessons[0]
	// Find a step with a prompt wider than 58 chars so 2-line wrap is exercised at 120x36.
	longStepIdx := 2
	for _, tr := range curriculum(t).Tracks {
		for _, ls := range tr.Lessons {
			for i := 2; i < len(ls.Steps); i++ {
				if len(firstLine(ls.Steps[i].Prompt)) > 72 {
					l = ls
					longStepIdx = i
					goto found
				}
			}
		}
	}
found:
	b := newApp(t, 120, 36, func(st *progress.State) {
		st.Done[l.ID] = make([]bool, len(l.Steps))
		for i := 0; i < longStepIdx; i++ {
			st.Done[l.ID][i] = true
		}
		st.LastLesson = l.ID
	})
	b.Update(key("enter")) // Learn -> Learning Path
	b.Update(key("enter")) // inline chooser
	mf := plain(b.render())
	checkFrame(t, "120x36 chooser craft", b.render(), 120, 36, false)
	wantDone := fmt.Sprintf("%d of %d done", longStepIdx, len(l.Steps))
	if !strings.Contains(mf, wantDone) {
		t.Errorf("chooser missing %q:\n%s", wantDone, mf)
	}
	if strings.Contains(mf, "next") && strings.Contains(mf, "step "+fmt.Sprint(longStepIdx+1)+" of") {
		t.Errorf("chooser still shows old 'step N of M next' wording:\n%s", mf)
	}
	// Verify Next: wraps onto a second hanging-indented line when prompt > pw and freeRows >= 3.
	nextLineIdx := -1
	mrows := strings.Split(mf, "\n")
	for i, r := range mrows {
		if strings.Contains(r, "Next: ") {
			nextLineIdx = i
			break
		}
	}
	if nextLineIdx < 0 || nextLineIdx+1 >= len(mrows) {
		t.Fatalf("chooser missing Next: row:\n%s", mf)
	}
	if strings.TrimSpace(strings.Trim(mrows[nextLineIdx+1], "│ ")) == "" {
		t.Errorf("expected long Next: prompt to wrap onto 2 lines at 120x36:\n%s\n%s", mrows[nextLineIdx], mrows[nextLineIdx+1])
	}
}

func TestCountBarsNoCurrent(t *testing.T) {
	countHeavySegs := func(line, suffix string) int {
		idx := strings.Index(line, suffix)
		if idx < 0 {
			return -1
		}
		barPart := strings.TrimSpace(strings.TrimLeft(line[:idx], "│ "))
		n := 0
		for _, tok := range strings.Fields(barPart) {
			if strings.Contains(tok, "━") {
				n++
			}
		}
		return n
	}

	// 1. Tracks footer ("0/13 tracks" and "2/13 tracks"): heavy segment count == done track count.
	a0 := newApp(t, 120, 36, nil)
	a0.openTracks()
	f0 := plain(a0.render())
	found0 := false
	for _, ln := range strings.Split(f0, "\n") {
		if strings.Contains(ln, "0/13 tracks") {
			found0 = true
			if got := countHeavySegs(ln, "0/13 tracks"); got != 0 {
				t.Errorf("Tracks footer 0/13 has %d heavy segments, want 0: %q", got, ln)
			}
		}
	}
	if !found0 {
		t.Fatalf("missing 0/13 tracks footer:\n%s", f0)
	}

	a2 := newApp(t, 120, 36, func(st *progress.State) {
		for ti := 0; ti < 2; ti++ {
			for _, l := range curriculum(t).Tracks[ti].Lessons {
				st.Finished[l.ID] = "2026-01-01"
			}
		}
	})
	a2.openTracks()
	f2 := plain(a2.render())
	found2 := false
	for _, ln := range strings.Split(f2, "\n") {
		if strings.Contains(ln, "2/13 tracks") {
			found2 = true
			if got := countHeavySegs(ln, "2/13 tracks"); got != 2 {
				t.Errorf("Tracks footer 2/13 has %d heavy segments, want 2: %q", got, ln)
			}
		}
	}
	if !found2 {
		t.Fatalf("missing 2/13 tracks footer:\n%s", f2)
	}

	// 2. Launch chooser ("2 of 6 done" and "4 of 6 done"): heavy segment count == done step count.
	l0 := curriculum(t).Tracks[0].Lessons[0]
	for _, doneN := range []int{2, 4} {
		for _, sz := range [][2]int{{120, 36}, {80, 24}} {
			b := newApp(t, sz[0], sz[1], func(st *progress.State) {
				st.Done[l0.ID] = make([]bool, len(l0.Steps))
				for i := 0; i < doneN; i++ {
					st.Done[l0.ID][i] = true
				}
				st.LastLesson = l0.ID
			})
			b.Update(key("enter")) // Learn -> Learning Path
			b.Update(key("enter")) // inline chooser
			mf := plain(b.render())
			wantLab := fmt.Sprintf("%d of %d done", doneN, len(l0.Steps))
			found := false
			for _, ln := range strings.Split(mf, "\n") {
				if strings.Contains(ln, wantLab) {
					found = true
					if got := countHeavySegs(ln, wantLab); got != doneN {
						t.Errorf("%dx%d chooser %q has %d heavy segments, want %d: %q", sz[0], sz[1], wantLab, got, doneN, ln)
					}
				}
			}
			if !found {
				t.Fatalf("%dx%d chooser missing %q:\n%s", sz[0], sz[1], wantLab, mf)
			}
		}
	}
}
