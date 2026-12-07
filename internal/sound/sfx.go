package sound

import "math"

// Cue identifies a chiptune sound effect.
type Cue int

const (
	CueNone        Cue = iota
	CueTick            // soft menu cursor blip
	CueOpen            // confirm / enter lesson / launch
	CueBack            // back / cancel / close overlay
	CueToggle          // toggle an option
	CueCorrect         // step / quiz / review passed (supports combo pitch lift)
	CueWrong           // wrong answer / failed check
	CueHint            // hint or answer reveal chime
	CueComplete        // lesson or track complete victory fanfare
	CueLevelUp         // level up RPG fanfare
	CueTrophy          // achievement unlocked shimmer
	CueEgg             // easter egg secret discovered flourish
	CueArcadeStart     // arcade 3-2-1 go!
	CueArcadeCount     // arcade countdown pip
	CueArcadeHit       // arcade positive action
	CueArcadeMiss      // arcade miss / damage
	CueArcadeOver      // arcade round over
	CueNewBest         // arcade new high score fanfare
	CueIntroBoot       // intro POST beep
	CueIntroTick       // intro boot log data chirp
	CueIntroGlitch     // intro pre-warp glitch zap
	CueIntroWarp       // intro 1.35s hyperspace warp sweep + flash hit
	CueIntroDecode     // intro matrix rain logo decode sparkles
	CueIntroReveal     // intro OMALEARN shimmer reveal fanfare
	CueIntroShort      // short intro snappy reveal chime
	CueIntroType       // intro typewriter slogan key blip
)

// isIntro reports whether cue belongs to the opening sequence (cancelled on Skip).
func (c Cue) isIntro() bool {
	switch c {
	case CueIntroBoot, CueIntroTick, CueIntroGlitch, CueIntroWarp,
		CueIntroDecode, CueIntroReveal, CueIntroShort, CueIntroType:
		return true
	}
	return false
}

// comboSemitones maps a first-try streak to a rising major-scale pitch shift.
var comboSemitones = []float64{0, 0, 2, 4, 5, 7, 9, 11, 12}

func shiftHz(hz, semitones float64) float64 {
	if semitones == 0 {
		return hz
	}
	return hz * math.Pow(2.0, semitones/12.0)
}

// cueSpecs returns the chiptune tones composing cue. combo > 1 lifts CueCorrect
// up a rising major scale and adds a sparkly high-octave harmonic at combo >= 3.
func cueSpecs(c Cue, combo int) []toneSpec {
	n := midiHz
	switch c {
	case CueTick:
		return []toneSpec{
			{wave: WaveTriangle, dur: 0.022, startHz: n(76), endHz: n(79), amp: 0.14, decay: 65, attack: 0.002},
		}

	case CueOpen:
		return []toneSpec{
			{wave: WavePulse25, delay: 0.000, dur: 0.048, startHz: n(72), amp: 0.22, pan: -0.1, decay: 22},
			{wave: WavePulse25, delay: 0.036, dur: 0.085, startHz: n(79), amp: 0.24, pan: 0.1, decay: 18},
		}

	case CueBack:
		return []toneSpec{
			{wave: WavePulse50, delay: 0.000, dur: 0.045, startHz: n(67), amp: 0.18, pan: 0.08, decay: 24},
			{wave: WaveTriangle, delay: 0.032, dur: 0.075, startHz: n(62), endHz: n(59), amp: 0.22, pan: -0.08, decay: 20},
		}

	case CueToggle:
		return []toneSpec{
			{wave: WavePulse25, delay: 0.000, dur: 0.040, startHz: n(69), amp: 0.20, decay: 25},
			{wave: WavePulse25, delay: 0.034, dur: 0.075, startHz: n(76), amp: 0.22, decay: 20},
		}

	case CueCorrect:
		idx := max(0, min(combo, len(comboSemitones)-1))
		lift := comboSemitones[idx]
		out := []toneSpec{
			{wave: WavePulse25, delay: 0.000, dur: 0.070, startHz: shiftHz(n(72), lift), amp: 0.26, pan: -0.15, decay: 14},
			{wave: WavePulse25, delay: 0.055, dur: 0.075, startHz: shiftHz(n(76), lift), amp: 0.28, pan: 0.15, decay: 13},
			{wave: WavePulse25, delay: 0.110, dur: 0.160, startHz: shiftHz(n(79), lift), amp: 0.30, pan: -0.05, decay: 10},
			{wave: WavePulse50, delay: 0.110, dur: 0.160, startHz: shiftHz(n(84), lift), amp: 0.16, pan: 0.18, decay: 11},
			{wave: WaveTriangle, delay: 0.000, dur: 0.180, startHz: shiftHz(n(60), lift), amp: 0.20, decay: 9},
		}
		if combo >= 3 {
			// Combo sparkle ping on the high octave!
			out = append(out,
				toneSpec{wave: WavePulse12, delay: 0.165, dur: 0.180, startHz: shiftHz(n(84), lift), amp: 0.20, pan: 0.25, decay: 11, vibHz: 7, vibDepth: 0.18, vibDelay: 0.04},
			)
		}
		return out

	case CueWrong:
		return []toneSpec{
			{wave: WavePulse25, delay: 0.000, dur: 0.100, startHz: n(52), endHz: n(50), amp: 0.26, pan: -0.1, decay: 10},
			{wave: WavePulse25, delay: 0.095, dur: 0.170, startHz: n(48), endHz: n(45), amp: 0.28, pan: 0.1, decay: 9},
			{wave: WaveTriangle, delay: 0.095, dur: 0.170, startHz: n(36), amp: 0.22, decay: 10},
		}

	case CueHint:
		return []toneSpec{
			{wave: WavePulse50, delay: 0.000, dur: 0.070, startHz: n(69), amp: 0.20, pan: -0.12, decay: 16},
			{wave: WavePulse50, delay: 0.060, dur: 0.080, startHz: n(74), amp: 0.20, pan: 0.0, decay: 14},
			{wave: WavePulse50, delay: 0.120, dur: 0.140, startHz: n(76), amp: 0.22, pan: 0.14, decay: 12},
		}

	case CueComplete:
		// Classic 3-voice 8-bit victory fanfare in C major (~1.35s).
		return []toneSpec{
			// Lead (25% pulse)
			{wave: WavePulse25, delay: 0.00, dur: 0.10, startHz: n(72), amp: 0.28, pan: -0.12, decay: 9},
			{wave: WavePulse25, delay: 0.11, dur: 0.10, startHz: n(76), amp: 0.28, pan: -0.12, decay: 9},
			{wave: WavePulse25, delay: 0.22, dur: 0.10, startHz: n(79), amp: 0.29, pan: -0.12, decay: 9},
			{wave: WavePulse25, delay: 0.33, dur: 0.20, startHz: n(84), amp: 0.31, pan: -0.10, decay: 6},
			{wave: WavePulse25, delay: 0.55, dur: 0.12, startHz: n(79), amp: 0.27, pan: -0.10, decay: 8},
			{wave: WavePulse25, delay: 0.68, dur: 0.62, startHz: n(84), amp: 0.32, pan: -0.08, decay: 2.5, vibHz: 6.2, vibDepth: 0.22, vibDelay: 0.14},
			// Harmony (50% pulse)
			{wave: WavePulse50, delay: 0.33, dur: 0.20, startHz: n(76), amp: 0.18, pan: 0.20, decay: 6},
			{wave: WavePulse50, delay: 0.55, dur: 0.12, startHz: n(74), amp: 0.17, pan: 0.20, decay: 8},
			{wave: WavePulse50, delay: 0.68, dur: 0.62, startHz: n(79), amp: 0.20, pan: 0.22, decay: 2.8, vibHz: 6.2, vibDepth: 0.15, vibDelay: 0.16},
			// Sparkle top arpeggio on the held chord
			{wave: WavePulse12, delay: 0.72, dur: 0.12, startHz: n(88), amp: 0.13, pan: 0.30, decay: 14},
			{wave: WavePulse12, delay: 0.80, dur: 0.12, startHz: n(91), amp: 0.13, pan: -0.30, decay: 14},
			{wave: WavePulse12, delay: 0.88, dur: 0.32, startHz: n(96), amp: 0.14, pan: 0.25, decay: 7},
			// Triangle bass
			{wave: WaveTriangle, delay: 0.00, dur: 0.32, startHz: n(48), amp: 0.28, decay: 4},
			{wave: WaveTriangle, delay: 0.33, dur: 0.20, startHz: n(53), amp: 0.28, decay: 5},
			{wave: WaveTriangle, delay: 0.55, dur: 0.12, startHz: n(55), amp: 0.28, decay: 6},
			{wave: WaveTriangle, delay: 0.68, dur: 0.60, startHz: n(48), amp: 0.30, decay: 2.8},
			// Snare accent on arrival
			{wave: WaveNoise, delay: 0.68, dur: 0.08, startHz: 7200, endHz: 2400, amp: 0.12, decay: 30},
		}

	case CueLevelUp:
		// Sparkling ascending RPG level-up fanfare (~1.15s).
		notes := []float64{60, 64, 67, 72, 74, 76, 79, 84}
		out := make([]toneSpec, 0, len(notes)+5)
		for i, m := range notes {
			d := float64(i) * 0.068
			dur := 0.11
			vib := 0.0
			if i == len(notes)-1 {
				dur = 0.58
				vib = 6.5
			}
			pan := -0.25 + 0.50*float64(i)/float64(len(notes)-1)
			out = append(out, toneSpec{
				wave: WavePulse25, delay: d, dur: dur, startHz: n(m),
				amp: 0.27, pan: pan, decay: 3.5, vibHz: vib, vibDepth: 0.22, vibDelay: 0.12,
			})
		}
		out = append(out,
			toneSpec{wave: WavePulse50, delay: 0.476, dur: 0.58, startHz: n(79), amp: 0.19, pan: -0.20, decay: 3.2},
			toneSpec{wave: WavePulse12, delay: 0.476, dur: 0.58, startHz: n(88), amp: 0.14, pan: 0.28, decay: 3.8},
			toneSpec{wave: WaveTriangle, delay: 0.000, dur: 0.46, startHz: n(48), amp: 0.26, decay: 3.0},
			toneSpec{wave: WaveTriangle, delay: 0.476, dur: 0.58, startHz: n(60), amp: 0.28, decay: 2.8},
		)
		return out

	case CueTrophy:
		// Gleaming golden 4-note achievement chime (~0.62s).
		return []toneSpec{
			{wave: WavePulse25, delay: 0.00, dur: 0.08, startHz: n(79), amp: 0.24, pan: -0.22, decay: 13},
			{wave: WavePulse25, delay: 0.06, dur: 0.08, startHz: n(83), amp: 0.25, pan: -0.08, decay: 13},
			{wave: WavePulse25, delay: 0.12, dur: 0.09, startHz: n(86), amp: 0.26, pan: 0.08, decay: 12},
			{wave: WavePulse25, delay: 0.18, dur: 0.36, startHz: n(91), amp: 0.27, pan: 0.22, decay: 5.5, vibHz: 6.5, vibDepth: 0.16, vibDelay: 0.08},
			{wave: WavePulse50, delay: 0.18, dur: 0.36, startHz: n(83), amp: 0.16, pan: -0.18, decay: 6.0},
			{wave: WaveTriangle, delay: 0.18, dur: 0.34, startHz: n(67), amp: 0.20, decay: 5.5},
		}

	case CueEgg:
		// Original retro Lydian "secret discovered!" flourish (~0.82s).
		seq := []float64{67, 69, 71, 73, 74, 78, 79}
		out := make([]toneSpec, 0, len(seq)+2)
		for i, m := range seq {
			dur := 0.09
			dec := 14.0
			if i == len(seq)-1 {
				dur = 0.34
				dec = 5.0
			}
			pan := -0.25 + 0.50*float64(i)/float64(len(seq)-1)
			out = append(out, toneSpec{
				wave: WavePulse12, delay: float64(i) * 0.072, dur: dur,
				startHz: n(m), amp: 0.25, pan: pan, decay: dec,
			})
		}
		out = append(out,
			toneSpec{wave: WavePulse50, delay: 6 * 0.072, dur: 0.34, startHz: n(74), amp: 0.16, pan: -0.2, decay: 5.5},
			toneSpec{wave: WaveTriangle, delay: 6 * 0.072, dur: 0.34, startHz: n(55), amp: 0.22, decay: 5.5},
		)
		return out

	case CueArcadeCount:
		return []toneSpec{
			{wave: WavePulse25, dur: 0.085, startHz: n(69), amp: 0.25, decay: 18},
		}

	case CueArcadeStart:
		return []toneSpec{
			{wave: WavePulse25, delay: 0.00, dur: 0.06, startHz: n(72), amp: 0.26, pan: -0.15, decay: 16},
			{wave: WavePulse25, delay: 0.05, dur: 0.06, startHz: n(76), amp: 0.27, pan: 0.0, decay: 16},
			{wave: WavePulse25, delay: 0.10, dur: 0.06, startHz: n(79), amp: 0.28, pan: 0.15, decay: 16},
			{wave: WavePulse25, delay: 0.15, dur: 0.22, startHz: n(84), amp: 0.30, decay: 8},
			{wave: WaveTriangle, delay: 0.15, dur: 0.22, startHz: n(60), amp: 0.24, decay: 8},
		}

	case CueArcadeHit:
		return []toneSpec{
			{wave: WavePulse25, delay: 0.00, dur: 0.055, startHz: n(76), endHz: n(83), amp: 0.24, pan: -0.1, decay: 20},
			{wave: WavePulse12, delay: 0.04, dur: 0.095, startHz: n(88), amp: 0.18, pan: 0.15, decay: 16},
		}

	case CueArcadeMiss:
		return []toneSpec{
			{wave: WavePulse25, delay: 0.00, dur: 0.11, startHz: n(55), endHz: n(43), amp: 0.26, decay: 14},
			{wave: WaveNoise, delay: 0.00, dur: 0.07, startHz: 4200, endHz: 1400, amp: 0.14, decay: 26},
		}

	case CueArcadeOver:
		// Classic retro descending cadence (~0.75s).
		return []toneSpec{
			{wave: WavePulse25, delay: 0.00, dur: 0.13, startHz: n(67), amp: 0.25, pan: -0.1, decay: 9},
			{wave: WavePulse25, delay: 0.14, dur: 0.13, startHz: n(66), amp: 0.24, pan: 0.0, decay: 9},
			{wave: WavePulse25, delay: 0.28, dur: 0.13, startHz: n(65), amp: 0.24, pan: 0.1, decay: 9},
			{wave: WavePulse25, delay: 0.42, dur: 0.34, startHz: n(64), endHz: n(60), amp: 0.25, decay: 5.5},
			{wave: WaveTriangle, delay: 0.42, dur: 0.34, startHz: n(48), amp: 0.26, decay: 5.5},
		}

	case CueNewBest:
		// Sparkly high-score fanfare (~1.05s).
		return []toneSpec{
			{wave: WavePulse25, delay: 0.00, dur: 0.07, startHz: n(72), amp: 0.26, pan: -0.2, decay: 14},
			{wave: WavePulse25, delay: 0.06, dur: 0.07, startHz: n(76), amp: 0.26, pan: -0.1, decay: 14},
			{wave: WavePulse25, delay: 0.12, dur: 0.07, startHz: n(79), amp: 0.27, pan: 0.0, decay: 14},
			{wave: WavePulse25, delay: 0.18, dur: 0.07, startHz: n(84), amp: 0.28, pan: 0.1, decay: 14},
			{wave: WavePulse25, delay: 0.24, dur: 0.07, startHz: n(88), amp: 0.29, pan: 0.2, decay: 14},
			{wave: WavePulse25, delay: 0.31, dur: 0.62, startHz: n(91), amp: 0.30, pan: 0.0, decay: 3.0, vibHz: 6.5, vibDepth: 0.20, vibDelay: 0.10},
			{wave: WavePulse50, delay: 0.31, dur: 0.62, startHz: n(84), amp: 0.18, pan: -0.22, decay: 3.2},
			{wave: WavePulse12, delay: 0.31, dur: 0.62, startHz: n(79), amp: 0.16, pan: 0.22, decay: 3.5},
			{wave: WaveTriangle, delay: 0.31, dur: 0.60, startHz: n(60), amp: 0.26, decay: 3.0},
		}

	// ── intro animation synced audio ────────────────────────────────
	case CueIntroBoot:
		// Classic crisp retro terminal POST startup beep!
		return []toneSpec{
			{wave: WavePulse50, delay: 0.00, dur: 0.095, startHz: n(72), amp: 0.22, decay: 14},
			{wave: WavePulse25, delay: 0.085, dur: 0.120, startHz: n(79), amp: 0.24, decay: 12},
		}

	case CueIntroTick:
		// Subtle retro floppy / boot-line data pulse.
		return []toneSpec{
			{wave: WavePulse12, dur: 0.024, startHz: n(81), endHz: n(76), amp: 0.11, pan: -0.12, decay: 65, attack: 0.002},
			{wave: WaveNoise, dur: 0.014, startHz: 9500, amp: 0.04, decay: 95, attack: 0.001},
		}

	case CueIntroGlitch:
		// Short digital glitch burst right before hyperspace warp.
		return []toneSpec{
			{wave: WaveNoise, delay: 0.00, dur: 0.14, startHz: 11000, endHz: 2600, amp: 0.14, decay: 12},
			{wave: WavePulse12, delay: 0.02, dur: 0.05, startHz: n(84), endHz: n(60), amp: 0.18, pan: -0.3, decay: 24},
			{wave: WavePulse12, delay: 0.07, dur: 0.06, startHz: n(62), endHz: n(86), amp: 0.18, pan: 0.3, decay: 22},
		}

	case CueIntroWarp:
		// 1.35s accelerating starfield hyperspace sweep -> bright flash at 1.25s!
		out := []toneSpec{
			// Rising triangle warp engine hum
			{wave: WaveTriangle, delay: 0.00, dur: 1.28, startHz: n(36), endHz: n(67), amp: 0.26, attack: 0.08, decay: 0.3},
			// Filtered starfield whoosh rising to flash
			{wave: WaveNoise, delay: 0.10, dur: 1.18, startHz: 1800, endHz: 14000, amp: 0.10, attack: 0.35, decay: 0.4},
			// Hyperspace flash impact at 1.24s
			{wave: WavePulse25, delay: 1.24, dur: 0.18, startHz: n(84), endHz: n(91), amp: 0.24, decay: 12},
			{wave: WaveNoise, delay: 1.24, dur: 0.14, startHz: 14000, endHz: 3200, amp: 0.13, decay: 18},
		}
		// Accelerating shimmer arpeggio pips through the warp tunnel
		arp := []float64{60, 64, 67, 72, 74, 76, 79, 83, 84, 86, 88, 91}
		for i, m := range arp {
			u := float64(i) / float64(len(arp))
			d := 0.12 + 1.05*math.Pow(u, 0.85)
			pan := -0.35 + 0.70*float64(i%2)
			out = append(out, toneSpec{
				wave: WavePulse12, delay: d, dur: 0.09, startHz: n(m),
				amp: 0.11 + 0.07*u, pan: pan, decay: 18,
			})
		}
		return out

	case CueIntroDecode:
		// Cascading crystal raindrop blips as OMALEARN decodes out of matrix rain (~0.95s).
		notes := []float64{72, 76, 79, 83, 86, 84, 79, 88, 91}
		out := make([]toneSpec, 0, len(notes))
		for i, m := range notes {
			pan := -0.35 + 0.70*float64(i)/float64(len(notes)-1)
			out = append(out, toneSpec{
				wave: WavePulse50, delay: float64(i) * 0.095, dur: 0.11,
				startHz: n(m), amp: 0.15, pan: pan, decay: 15,
			})
		}
		return out

	case CueIntroReveal:
		// Iconic triumphant 16-bit OMALEARN shimmer reveal fanfare (~1.25s).
		return []toneSpec{
			// Shimmering Cmaj9 rise
			{wave: WavePulse25, delay: 0.00, dur: 0.14, startHz: n(72), amp: 0.25, pan: -0.22, decay: 9},
			{wave: WavePulse25, delay: 0.07, dur: 0.14, startHz: n(79), amp: 0.26, pan: -0.08, decay: 9},
			{wave: WavePulse25, delay: 0.14, dur: 0.16, startHz: n(83), amp: 0.27, pan: 0.08, decay: 8},
			{wave: WavePulse25, delay: 0.21, dur: 0.20, startHz: n(86), amp: 0.28, pan: 0.22, decay: 6},
			{wave: WavePulse25, delay: 0.30, dur: 0.90, startHz: n(84), amp: 0.29, pan: 0.00, decay: 2.2, vibHz: 5.8, vibDepth: 0.20, vibDelay: 0.18},
			// Lush stereo chord bed
			{wave: WavePulse50, delay: 0.30, dur: 0.90, startHz: n(76), amp: 0.17, pan: -0.28, decay: 2.4},
			{wave: WavePulse50, delay: 0.30, dur: 0.90, startHz: n(79), amp: 0.17, pan: 0.28, decay: 2.4},
			{wave: WavePulse12, delay: 0.36, dur: 0.55, startHz: n(91), amp: 0.12, pan: 0.32, decay: 4.0},
			// Warm triangle bass swell
			{wave: WaveTriangle, delay: 0.00, dur: 0.28, startHz: n(48), amp: 0.24, decay: 4.0},
			{wave: WaveTriangle, delay: 0.30, dur: 0.90, startHz: n(48), amp: 0.30, decay: 2.2},
		}

	case CueIntroShort:
		// Crisp ~0.75s boot chime for the returning-user short intro.
		return []toneSpec{
			{wave: WavePulse25, delay: 0.00, dur: 0.10, startHz: n(72), amp: 0.23, pan: -0.18, decay: 12},
			{wave: WavePulse25, delay: 0.08, dur: 0.10, startHz: n(79), amp: 0.24, pan: 0.00, decay: 12},
			{wave: WavePulse25, delay: 0.16, dur: 0.12, startHz: n(83), amp: 0.25, pan: 0.18, decay: 11},
			{wave: WavePulse25, delay: 0.25, dur: 0.48, startHz: n(84), amp: 0.26, pan: 0.00, decay: 3.5, vibHz: 6.0, vibDepth: 0.16, vibDelay: 0.10},
			{wave: WavePulse50, delay: 0.25, dur: 0.48, startHz: n(76), amp: 0.15, pan: -0.24, decay: 3.8},
			{wave: WaveTriangle, delay: 0.25, dur: 0.46, startHz: n(48), amp: 0.24, decay: 3.5},
		}

	case CueIntroType:
		// Tiny soft retro terminal typewriter key blip for the slogan reveal.
		return []toneSpec{
			{wave: WaveTriangle, dur: 0.018, startHz: n(79), endHz: n(74), amp: 0.10, pan: 0.08, decay: 80, attack: 0.001},
		}
	}
	return nil
}
