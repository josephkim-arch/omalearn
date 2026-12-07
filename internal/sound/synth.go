// Package sound synthesizes 8-bit/16-bit chiptune sound effects in pure Go
// (no CGO, no asset files) and streams stereo PCM to the host audio daemon
// (PipeWire pw-cat, paplay, or aplay).
package sound

import "math"

const (
	// SampleRate is the PCM output rate in Hz.
	SampleRate = 44100
	// Channels is stereo output (interleaved L, R int16).
	Channels = 2
	// blockFrames is ~20 ms per synthesis chunk for low latency.
	blockFrames = 882
)

// Wave identifies a classic chiptune oscillator waveform.
type Wave uint8

const (
	WavePulse25  Wave = iota // 25% duty pulse: iconic bright NES lead
	WavePulse50              // 50% square: warm hollow harmony/arpeggio
	WavePulse12              // 12.5% narrow pulse: crisp reedy accent
	WaveTriangle             // 4-bit quantized NES triangle bass
	WaveNoise                // 15-bit NES LFSR pseudo-random noise
	WaveSine                 // smooth sine for subtle chimes
)

// midiHz converts a fractional MIDI note number (69 = A4 = 440 Hz) to Hz.
func midiHz(note float64) float64 {
	return 440.0 * math.Pow(2.0, (note-69.0)/12.0)
}

// polyBLEP reduces aliasing discontinuities on pulse edges so square/pulse
// waves sound warm and crisp instead of harsh and buzzy.
func polyBLEP(t, dt float64) float64 {
	if dt <= 0 {
		return 0
	}
	if t < dt {
		x := t / dt
		return x + x - x*x - 1.0
	}
	if t > 1.0-dt {
		x := (t - 1.0) / dt
		return x*x + x + x + 1.0
	}
	return 0
}

// pulseSample renders a band-limited pulse wave at phase [0,1) with duty in (0,1).
func pulseSample(phase, dt, duty float64) float64 {
	var v float64
	if phase < duty {
		v = 1.0
	} else {
		v = -1.0
	}
	v += polyBLEP(phase, dt)
	p2 := phase - duty
	if p2 < 0 {
		p2 += 1.0
	}
	v -= polyBLEP(p2, dt)
	return v
}

// triangleSample renders a 4-bit quantized NES-style triangle wave (16 steps)
// for authentic retro bass warmth and gentle upper harmonics.
func triangleSample(phase float64) float64 {
	var v float64
	if phase < 0.5 {
		v = 4.0*phase - 1.0
	} else {
		v = 3.0 - 4.0*phase
	}
	// Quantize to 16 discrete levels (-1..+1) like the NES APU triangle channel.
	return math.Round(v*7.5) / 7.5
}

// lfsr implements a 15-bit NES-style linear feedback shift register noise generator.
type lfsr struct {
	reg   uint16
	accum float64
	out   float64
}

func newLFSR(seed uint16) lfsr {
	if seed == 0 {
		seed = 0x4B2D
	}
	return lfsr{reg: seed, out: 1}
}

// next advances the LFSR at clock rate freq Hz (higher = brighter hi-hat/snare).
func (l *lfsr) next(freq float64) float64 {
	if l.reg == 0 {
		l.reg = 0x4B2D
	}
	l.accum += freq / SampleRate
	for l.accum >= 1.0 {
		l.accum -= 1.0
		bit := (l.reg ^ (l.reg >> 1)) & 1
		l.reg = (l.reg >> 1) | (bit << 14)
		if l.reg&1 == 1 {
			l.out = 1.0
		} else {
			l.out = -1.0
		}
	}
	return l.out
}

// toneSpec defines one synthesized note or sweep inside an SFX cue.
type toneSpec struct {
	wave     Wave
	delay    float64 // start offset in seconds
	dur      float64 // duration in seconds
	startHz  float64 // frequency (or LFSR clock for WaveNoise)
	endHz    float64 // 0 = hold startHz; >0 = exponential pitch glide to endHz
	amp      float64 // peak gain (0..1)
	pan      float64 // stereo pan (-1 left .. +1 right)
	attack   float64 // attack time in seconds (default 0.003)
	decay    float64 // exponential decay rate (0 = linear release)
	vibHz    float64 // optional vibrato LFO rate in Hz
	vibDepth float64 // vibrato depth in semitones
	vibDelay float64 // seconds before vibrato fades in
}

// voice is a live playing toneSpec mixed sample-by-sample.
type voice struct {
	spec  toneSpec
	t     float64 // elapsed seconds since cue triggered
	phase float64
	noise lfsr
	done  bool
}

func newVoice(s toneSpec, seed uint16) voice {
	if s.attack <= 0 {
		s.attack = 0.003
	}
	return voice{spec: s, noise: newLFSR(seed)}
}

// sample advances the voice by one frame and adds its stereo contribution to l, r.
func (v *voice) sample() (l, r float64) {
	s := &v.spec
	dtSec := 1.0 / SampleRate
	t := v.t
	v.t += dtSec
	if t < s.delay {
		return 0, 0
	}
	rel := t - s.delay
	if rel >= s.dur {
		v.done = true
		return 0, 0
	}

	// Pitch (with optional exponential glide and delayed vibrato).
	freq := s.startHz
	if s.endHz > 0 && s.dur > 0 {
		u := rel / s.dur
		freq = s.startHz * math.Pow(s.endHz/s.startHz, u)
	}
	if s.vibHz > 0 && s.vibDepth > 0 && rel > s.vibDelay {
		vt := rel - s.vibDelay
		ramp := math.Min(1.0, vt/0.12)
		semi := math.Sin(2*math.Pi*s.vibHz*vt) * s.vibDepth * ramp
		freq *= math.Pow(2.0, semi/12.0)
	}

	// Amplitude envelope (short de-click attack + exponential or smooth release).
	env := 1.0
	if rel < s.attack {
		env = rel / s.attack
	}
	if s.decay > 0 {
		env *= math.Exp(-s.decay * rel)
	}
	tail := s.dur - rel
	release := math.Min(0.015, s.dur*0.25)
	if release > 0 && tail < release {
		env *= tail / release
	}

	var raw float64
	dtPhase := freq / SampleRate
	switch s.wave {
	case WavePulse12:
		raw = pulseSample(v.phase, dtPhase, 0.125)
	case WavePulse25:
		raw = pulseSample(v.phase, dtPhase, 0.25)
	case WavePulse50:
		raw = pulseSample(v.phase, dtPhase, 0.50)
	case WaveTriangle:
		raw = triangleSample(v.phase)
	case WaveNoise:
		raw = v.noise.next(freq)
	case WaveSine:
		raw = math.Sin(2 * math.Pi * v.phase)
	}
	v.phase += dtPhase
	if v.phase >= 1.0 {
		v.phase -= math.Floor(v.phase)
	}

	out := raw * s.amp * env
	pan := math.Max(-1, math.Min(1, s.pan))
	angle := (pan + 1.0) * 0.25 * math.Pi
	return out * math.Cos(angle), out * math.Sin(angle)
}

// lpFilter is a gentle 1-pole stereo low-pass filter that rounds off harsh top-end
// digital edges like a real retro console output stage.
type lpFilter struct {
	alpha float64
	yl    float64
	yr    float64
}

func newLPFilter(cutoffHz float64) lpFilter {
	rc := 1.0 / (2.0 * math.Pi * cutoffHz)
	dt := 1.0 / SampleRate
	return lpFilter{alpha: dt / (rc + dt)}
}

func (f *lpFilter) process(l, r float64) (float64, float64) {
	f.yl += f.alpha * (l - f.yl)
	f.yr += f.alpha * (r - f.yr)
	return f.yl, f.yr
}

// softClip smoothly saturates peaks without hard digital clipping.
func softClip(x float64) float64 {
	return math.Tanh(x)
}

// floatToInt16 converts a [-1, 1] sample to signed 16-bit PCM.
func floatToInt16(x float64) int16 {
	x = softClip(x)
	if x > 0.9999 {
		return 32767
	}
	if x < -0.9999 {
		return -32767
	}
	return int16(x * 32767.0)
}
