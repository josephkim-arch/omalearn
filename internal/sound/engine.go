package sound

import (
	"encoding/binary"
	"io"
	"math"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

const (
	// Master mix level for chiptune sound effects.
	sfxMaster = 0.85

	// Keep the audio pipe warm briefly after SFX finish so consecutive cues
	// have zero cold-start latency, then close it to stay idle at 0% CPU.
	idleDrainBlocks = 75 // ~1.5 s at 20 ms/block
	maxVoices       = 48
)

// Config configures a Player.
type Config struct {
	SFX      bool // play chiptune sound effects
	Disabled bool // force no-op audio output (still records cues if Record is true)
	Record   bool // keep a log of triggered cues (for tests)
}

type liveVoice struct {
	v     voice
	intro bool
}

type audioProc struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
}

func (p *audioProc) close() {
	if p == nil {
		return
	}
	if p.stdin != nil {
		_ = p.stdin.Close()
	}
	if p.cmd != nil && p.cmd.Process != nil {
		done := make(chan struct{})
		go func() {
			_ = p.cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(150 * time.Millisecond):
			_ = p.cmd.Process.Kill()
			<-done
		}
	}
}

// Player mixes chiptune sound effects in real time and streams stereo 16-bit
// PCM to the host audio server.
type Player struct {
	mu       sync.Mutex
	sfxOn    bool
	closed   bool
	silent   bool
	record   bool
	recorded []Cue

	voices  []liveVoice
	sfxLP   lpFilter
	seedSeq uint16

	wake chan struct{}
	stop chan struct{}
	done chan struct{}
}

// New creates a chiptune audio player. Audio output is automatically muted in
// `go test` runs and when OMALEARN_NO_AUDIO is non-empty.
func New(cfg Config) *Player {
	silent := cfg.Disabled || os.Getenv("OMALEARN_NO_AUDIO") != "" || testing.Testing()
	p := &Player{
		sfxOn:   cfg.SFX,
		silent:  silent,
		record:  cfg.Record,
		sfxLP:   newLPFilter(11500),
		seedSeq: 0x1337,
		wake:    make(chan struct{}, 1),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	if !silent {
		go p.run()
	} else {
		close(p.done)
	}
	return p
}

func (p *Player) signal() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// Play triggers a chiptune sound effect if SFX is enabled.
func (p *Player) Play(c Cue) {
	p.play(c, 0)
}

// PlayCombo triggers CueCorrect with a rising major-scale pitch shift for combo.
func (p *Player) PlayCombo(combo int) {
	p.play(CueCorrect, combo)
}

func (p *Player) play(c Cue, combo int) {
	if p == nil || c == CueNone {
		return
	}
	p.mu.Lock()
	if p.closed || !p.sfxOn {
		p.mu.Unlock()
		return
	}
	if p.record {
		p.recorded = append(p.recorded, c)
	}
	if p.silent {
		p.mu.Unlock()
		return
	}
	specs := cueSpecs(c, combo)
	intro := c.isIntro()
	for _, sp := range specs {
		p.seedSeq = p.seedSeq*109 + 1021
		if len(p.voices) >= maxVoices {
			p.voices = p.voices[1:]
		}
		p.voices = append(p.voices, liveVoice{
			v:     newVoice(sp, p.seedSeq),
			intro: intro,
		})
	}
	p.mu.Unlock()
	p.signal()
}

// StopIntro cancels any in-flight intro animation sounds (e.g. when skipped).
func (p *Player) StopIntro() {
	if p == nil {
		return
	}
	p.mu.Lock()
	k := 0
	for _, lv := range p.voices {
		if !lv.intro {
			p.voices[k] = lv
			k++
		}
	}
	clear(p.voices[k:])
	p.voices = p.voices[:k]
	p.mu.Unlock()
}

// SetSFX enables or disables sound effects.
func (p *Player) SetSFX(on bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.sfxOn = on
	if !on {
		p.voices = nil
	}
	p.mu.Unlock()
}

// Recorded returns a copy of cues triggered while Config.Record was enabled.
func (p *Player) Recorded() []Cue {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Cue, len(p.recorded))
	copy(out, p.recorded)
	return out
}

// ResetRecorded clears the recorded cue log.
func (p *Player) ResetRecorded() {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.recorded = nil
	p.mu.Unlock()
}

// Close shuts down the audio worker and terminates any child audio player.
func (p *Player) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	p.voices = nil
	p.mu.Unlock()
	close(p.stop)
	<-p.done
}

// mixBlock synthesizes blockFrames stereo PCM frames into buf (len == blockFrames*4).
// active reports whether any SFX produced audio during the block.
func (p *Player) mixBlock(buf []byte) (active bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	for i := 0; i < blockFrames; i++ {
		var sl, sr float64
		k := 0
		for _, lv := range p.voices {
			vl, vr := lv.v.sample()
			sl += vl
			sr += vr
			if !lv.v.done {
				p.voices[k] = lv
				k++
			}
		}
		clear(p.voices[k:])
		p.voices = p.voices[:k]
		if k > 0 {
			active = true
		}

		// Gentle console low-pass on SFX bus
		sl, sr = p.sfxLP.process(sl, sr)

		outL := floatToInt16(sl * sfxMaster)
		outR := floatToInt16(sr * sfxMaster)
		off := i * 4
		binary.LittleEndian.PutUint16(buf[off:], uint16(outL))
		binary.LittleEndian.PutUint16(buf[off+2:], uint16(outR))
	}
	return active
}

func (p *Player) hasWork() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.voices) > 0
}

func (p *Player) run() {
	defer close(p.done)

	var proc *audioProc
	defer func() {
		if proc != nil {
			proc.close()
		}
	}()

	buf := make([]byte, blockFrames*Channels*2)
	const blockDur = time.Duration(blockFrames) * time.Second / SampleRate // ~20 ms
	idleBlocks := 0
	var retryAt time.Time
	var nextAt time.Time

	for {
		if !p.hasWork() && proc == nil {
			select {
			case <-p.stop:
				return
			case <-p.wake:
				continue
			}
		}

		select {
		case <-p.stop:
			return
		default:
		}

		if proc == nil {
			if time.Now().Before(retryAt) {
				// Drain voices silently while waiting to retry a missing daemon.
				p.mixBlock(buf)
				select {
				case <-p.stop:
					return
				case <-time.After(blockDur):
				}
				continue
			}
			var err error
			proc, err = startBackend()
			if err != nil {
				retryAt = time.Now().Add(5 * time.Second)
				p.mixBlock(buf)
				continue
			}
			idleBlocks = 0
			// Pre-fill 2 blocks (~40 ms) ahead of real time to avoid underruns
			// without letting the OS pipe buffer grow to 360 ms of lag.
			nextAt = time.Now().Add(-blockDur)
		}

		active := p.mixBlock(buf)
		if _, err := proc.stdin.Write(buf); err != nil {
			proc.close()
			proc = nil
			retryAt = time.Now().Add(2 * time.Second)
			continue
		}

		if active {
			idleBlocks = 0
		} else {
			idleBlocks++
			if idleBlocks >= idleDrainBlocks {
				proc.close()
				proc = nil
				idleBlocks = 0
				continue
			}
		}

		nextAt = nextAt.Add(blockDur)
		now := time.Now()
		if wait := nextAt.Sub(now); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-p.stop:
				timer.Stop()
				return
			case <-timer.C:
			}
		} else if now.Sub(nextAt) > 4*blockDur {
			// Resync after any system pause/suspend.
			nextAt = now
		}
	}
}

// backendArgs returns the best available Linux PCM audio player command.
func backendArgs() (string, []string, bool) {
	if p, err := exec.LookPath("pw-cat"); err == nil {
		return p, []string{
			"-p", "--raw",
			"--rate", "44100",
			"--channels", "2",
			"--format", "s16",
			"--latency", "30ms",
			"--media-role", "Game",
			"-P", "application.name=omalearn",
			"-",
		}, true
	}
	if p, err := exec.LookPath("paplay"); err == nil {
		return p, []string{
			"--raw",
			"--rate=44100",
			"--channels=2",
			"--format=s16le",
			"--client-name=omalearn",
			"--stream-name=omalearn",
		}, true
	}
	if p, err := exec.LookPath("aplay"); err == nil {
		return p, []string{"-q", "-t", "raw", "-f", "S16_LE", "-r", "44100", "-c", "2", "-"}, true
	}
	return "", nil, false
}

func startBackend() (*audioProc, error) {
	bin, args, ok := backendArgs()
	if !ok {
		return nil, exec.ErrNotFound
	}
	cmd := exec.Command(bin, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, err
	}
	return &audioProc{cmd: cmd, stdin: stdin}, nil
}

// RenderCue deterministically synthesizes cue to interleaved stereo int16 PCM.
func RenderCue(c Cue, combo int) []int16 {
	specs := cueSpecs(c, combo)
	if len(specs) == 0 {
		return nil
	}
	maxSec := 0.0
	vs := make([]voice, len(specs))
	for i, sp := range specs {
		vs[i] = newVoice(sp, uint16(0x1337+i*131))
		if end := sp.delay + sp.dur; end > maxSec {
			maxSec = end
		}
	}
	frames := int(math.Ceil((maxSec + 0.02) * SampleRate))
	lp := newLPFilter(11500)
	out := make([]int16, frames*Channels)
	for i := 0; i < frames; i++ {
		var l, r float64
		for j := range vs {
			if !vs[j].done {
				vl, vr := vs[j].sample()
				l += vl
				r += vr
			}
		}
		l, r = lp.process(l, r)
		out[i*2] = floatToInt16(l * sfxMaster)
		out[i*2+1] = floatToInt16(r * sfxMaster)
	}
	return out
}

// WriteWAV writes interleaved stereo 16-bit 44.1 kHz PCM as a standard RIFF WAV.
func WriteWAV(w io.Writer, samples []int16) error {
	dataBytes := uint32(len(samples) * 2)
	var hdr [44]byte
	copy(hdr[0:4], "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:8], 36+dataBytes)
	copy(hdr[8:12], "WAVE")
	copy(hdr[12:16], "fmt ")
	binary.LittleEndian.PutUint32(hdr[16:20], 16)
	binary.LittleEndian.PutUint16(hdr[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(hdr[22:24], Channels)
	binary.LittleEndian.PutUint32(hdr[24:28], SampleRate)
	binary.LittleEndian.PutUint32(hdr[28:32], SampleRate*Channels*2)
	binary.LittleEndian.PutUint16(hdr[32:34], Channels*2)
	binary.LittleEndian.PutUint16(hdr[34:36], 16)
	copy(hdr[36:40], "data")
	binary.LittleEndian.PutUint32(hdr[40:44], dataBytes)
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	buf := make([]byte, len(samples)*2)
	for i, s := range samples {
		binary.LittleEndian.PutUint16(buf[i*2:], uint16(s))
	}
	_, err := w.Write(buf)
	return err
}
