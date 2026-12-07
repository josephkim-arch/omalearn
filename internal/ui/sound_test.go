package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/progress"
	"github.com/josephkim-arch/omalearn/v2/internal/sound"
)

func newAudioApp(t *testing.T, introMode string) *App {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	st := progress.Load()
	a := New(curriculum(t), st, Config{Intro: introMode, RecordAudio: true})
	t.Cleanup(a.Close)
	a.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	return a
}

func TestHomeSloganAndSoundDefault(t *testing.T) {
	a := newAudioApp(t, "off")
	frame := plain(a.render())
	if !strings.Contains(frame, "Learn Omarchy & the Linux CLI — with DHH") {
		t.Fatalf("home screen missing new slogan:\n%s", frame)
	}
	if !a.st.Settings.Sound || a.st.Settings.Music {
		t.Fatalf("expected SFX on and music off by default: %+v", a.st.Settings)
	}
	if strings.Contains(frame, "Music:") {
		t.Fatalf("Main Menu should not advertise background music:\n%s", frame)
	}
	if !strings.Contains(frame, "Sound: on") {
		t.Fatalf("Main Menu Options row should show Sound: on:\n%s", frame)
	}
}

func TestOptionsSoundPersist(t *testing.T) {
	a := newAudioApp(t, "off")
	a.Update(key("o"))
	// 0=Intro, 1=Effects, 2=Mascot, 3=Sound
	a.Update(key("down"))
	a.Update(key("down"))
	a.Update(key("down"))
	a.Update(key("space")) // Sound -> off
	st := progress.Load()
	if st.Settings.Sound {
		t.Fatalf("Sound off not persisted: %+v", st.Settings)
	}
	if !slices.Contains(a.sfx.Recorded(), sound.CueTick) {
		t.Errorf("expected CueTick during menu navigation, got %v", a.sfx.Recorded())
	}
}

func TestIntroAudioWiring(t *testing.T) {
	a := newAudioApp(t, "full")
	if a.scr != scrIntro || a.in == nil {
		t.Fatalf("expected scrIntro, got %v", a.scr)
	}
	a.Init()
	for a.in != nil && !a.in.Ready() {
		a.in.Advance(33 * time.Millisecond)
	}
	// Stays on intro until a key is pressed.
	for i := 0; i < 60; i++ {
		a.in.Advance(33 * time.Millisecond)
	}
	if a.in.Done() || a.scr != scrIntro {
		t.Fatal("intro should wait for a key press instead of auto-skipping")
	}
	cues := a.sfx.Recorded()
	for _, want := range []sound.Cue{sound.CueIntroBoot, sound.CueIntroWarp, sound.CueIntroDecode, sound.CueIntroReveal} {
		if !slices.Contains(cues, want) {
			t.Errorf("intro audio missing cue %d in %v", want, cues)
		}
	}
	// Pressing any key dismisses the intro to Home.
	a.Update(key("enter"))
	if a.scr != scrHome {
		t.Fatalf("expected scrHome after pressing key, got %v", a.scr)
	}
}

func TestLessonAudioCues(t *testing.T) {
	a := newAudioApp(t, "off")
	l := a.cur.Lesson("basics-01-navigate")
	if l == nil {
		t.Fatal("missing basics-01-navigate")
	}
	a.openLesson(l)
	a.sfx.ResetRecorded()

	// Lessons open straight on step 1 (do, no Briefing gate).
	a.ls.busy, a.ls.prepping = false, false
	// Open Guide -> CueOpen; close -> CueBack
	a.Update(key("alt+g"))
	a.Update(key("esc"))
	// Hint on step 1 (do) -> CueHint
	a.Update(key("alt+h"))
	// Jump to quiz step (step 5, index 4); pick one wrong choice then the right one.
	a.ls.stepTo(a, 4)
	a.ls.busy, a.ls.prepping = false, false
	s := a.ls.cur()
	wrongIdx, rightIdx := 0, 0
	for i, orig := range a.ls.order {
		if orig == s.Correct {
			rightIdx = i
		} else {
			wrongIdx = i
		}
	}
	a.Update(key(string(rune('1' + wrongIdx))))
	a.Update(key(string(rune('1' + rightIdx))))

	cues := a.sfx.Recorded()
	for _, want := range []sound.Cue{sound.CueOpen, sound.CueBack, sound.CueHint, sound.CueWrong, sound.CueCorrect} {
		if !slices.Contains(cues, want) {
			t.Errorf("lesson audio missing cue %d in %v", want, cues)
		}
	}
}
