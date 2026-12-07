package sound

import (
	"bytes"
	"encoding/binary"
	"testing"
)

var allCues = []Cue{
	CueTick, CueOpen, CueBack, CueToggle,
	CueCorrect, CueWrong, CueHint,
	CueComplete, CueLevelUp, CueTrophy, CueEgg,
	CueArcadeStart, CueArcadeCount, CueArcadeHit, CueArcadeMiss, CueArcadeOver, CueNewBest,
	CueIntroBoot, CueIntroTick, CueIntroGlitch, CueIntroWarp,
	CueIntroDecode, CueIntroReveal, CueIntroShort, CueIntroType,
}

func TestAllCuesRender(t *testing.T) {
	for _, c := range allCues {
		pcm := RenderCue(c, 0)
		if len(pcm) < 100 || len(pcm)%Channels != 0 {
			t.Fatalf("cue %d: unexpected PCM len %d", c, len(pcm))
		}
		var peak int16
		for _, s := range pcm {
			a := s
			if a < 0 {
				a = -a
			}
			if a > peak {
				peak = a
			}
		}
		if peak < 400 {
			t.Errorf("cue %d: nearly silent (peak %d)", c, peak)
		}
	}
	if pcm := RenderCue(CueNone, 0); len(pcm) != 0 {
		t.Errorf("CueNone produced %d samples", len(pcm))
	}
}

func TestComboPitchShift(t *testing.T) {
	a := RenderCue(CueCorrect, 1)
	b := RenderCue(CueCorrect, 5)
	if len(b) <= len(a) {
		t.Errorf("combo 5 should add sparkle tail: len(1)=%d len(5)=%d", len(a), len(b))
	}
	diff := 0
	for i := 0; i < min(len(a), len(b)); i++ {
		if a[i] != b[i] {
			diff++
		}
	}
	if diff < len(a)/4 {
		t.Errorf("combo pitch shift barely changed waveform: diff=%d/%d", diff, len(a))
	}
}

func TestWriteWAV(t *testing.T) {
	pcm := RenderCue(CueOpen, 0)
	var buf bytes.Buffer
	if err := WriteWAV(&buf, pcm); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	if len(b) != 44+len(pcm)*2 {
		t.Fatalf("WAV len %d, want %d", len(b), 44+len(pcm)*2)
	}
	if string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		t.Fatalf("bad WAV header: %q %q", b[0:4], b[8:12])
	}
	if sr := binary.LittleEndian.Uint32(b[24:28]); sr != SampleRate {
		t.Errorf("sample rate %d, want %d", sr, SampleRate)
	}
}

func TestPlayerLifecycleAndMix(t *testing.T) {
	p := New(Config{SFX: true, Record: true})
	defer p.Close()

	// In `go test`, Player stays silent (no external audio process), but records cues.
	p.Play(CueOpen)
	p.PlayCombo(4)
	p.SetSFX(false)
	p.Play(CueWrong) // muted, should not record
	got := p.Recorded()
	if len(got) != 2 || got[0] != CueOpen || got[1] != CueCorrect {
		t.Fatalf("recorded cues = %v, want [CueOpen CueCorrect]", got)
	}

	// Exercise the real-time SFX mixer directly (idle -> active -> StopIntro -> idle).
	p.mu.Lock()
	p.silent = false
	p.sfxOn = true
	p.mu.Unlock()

	buf := make([]byte, blockFrames*Channels*2)
	if p.hasWork() || p.mixBlock(buf) {
		t.Fatal("idle player with no SFX voices should report inactive")
	}

	// Intro SFX mixes active audio and can be cancelled by StopIntro.
	p.Play(CueIntroWarp)
	if !p.hasWork() || !p.mixBlock(buf) {
		t.Fatal("expected active audio block after Play(CueIntroWarp)")
	}
	p.StopIntro()
	p.mu.Lock()
	leftIntro := 0
	for _, v := range p.voices {
		if v.intro {
			leftIntro++
		}
	}
	p.mu.Unlock()
	if leftIntro != 0 {
		t.Errorf("StopIntro left %d intro voices", leftIntro)
	}
	if p.hasWork() {
		t.Error("expected no work remaining after StopIntro")
	}

	// Close is idempotent.
	p.Close()
	p.Close()
}
