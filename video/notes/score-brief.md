You are worker "score": the composer and sound designer for a 72-second cinematic product intro video for omalearn, a terminal app that teaches the Omarchy (Arch Linux + Hyprland) command line with lessons, a sandbox shell, arcade games, easter eggs and a robot mascot named Oma. You work unattended: nobody answers questions. Decide, record decisions in your notes, continue.

## Hard rules
- Everything original and synthesized by code you write. No samples, no downloaded audio, no paid or AI generation services, no network audio. Do not imitate or quote any existing melody.
- You cannot listen. Verify by measurement (below) and by reasoning about the DSP. Say so in your report.
- Work only in video/audio/ (sources + outputs) and ~/.cache/omalearn-video/score/ (venv, temp; not synced). Keep video/notes/score.md current (what's done, decisions, what's left) so a successor can resume.
- Python: create a venv with `uv venv ~/.cache/omalearn-video/score/venv` and `uv pip install --python .../venv numpy scipy`. ffmpeg/ffprobe are installed. No other system changes.

## Deliverables (48 kHz, stereo)
- audio/score.wav (24-bit or float): the full mix, exactly 72.000 s.
- audio/stems/music.wav and audio/stems/sfx.wav (same length; they sum to the mix before mastering is fine, note it).
- audio/render_score.py (or a small package): deterministic, re-runnable, all parameters at the top, a CUES table that mirrors the cue sheet below so the editor can shift a hit by editing one number.
- audio/report.md: measurements (below), the cue list with actual onset times, decisions.

## Tempo and form
120 BPM, 4/4: beat 0.5 s, bar 2 s. Bar n starts at (n-1)*2 s. Key: D minor for the body (progression suggestion Dm - Bb - F - C, your call), with the finale resolving somewhere bright (e.g. D major or a lifted Bb(add9) -> F); your call, justify it.
Style: hybrid cinematic electronic: analog-style synths (saw/pulse stacks, sub bass, arpeggios), huge low hits ("braams"), risers, whooshes, glitchy digital textures, tight electronic drums. Think premium product launch / sci-fi title sequence: restraint first, then lift-off. Mix must translate on laptop speakers (sub content backed by harmonics) and headphones.

## Cue sheet (seconds; picture is locked to these)
- 0.0-8.0 VOID: near-silence opening. A low, dark drone fades in by ~1.5 s. A soft "heartbeat" sub pulse every 1.0 s starting at 1.0 (beats 1 and 3) at low level; a tiny high "cursor blink" tick on every beat (every 0.5 s) from 0.5 to 8.0, very quiet, like a monitor ping. Gentle swells under text cards at 4.0 and 6.0.
- 8.0-12.0 IGNITION: a 4-second riser (noise + pitched) building tension. Keystroke clicks (short, crisp, slightly varied mechanical clicks; sfx stem) at 8.60, 8.74, 8.86, 9.02, 9.14, 9.31, 9.44, 9.57 (typing "omalearn"). Reverse swell sucking into 12.0, with 120 ms of near-silence right before 12.0.
- 12.0 ENTER: one hard enter-key click + an impact (sub drop + transient). Then 12.0-13.6 a fast, low-volume 16th-note digital pulse (boot log scrolling) with tiny ticks.
- 13.6-15.0 WARP: hyperspace whoosh, rising pitch, stereo spread, peaking ~14.6, then a glitchy digital "decode" texture 15.0-16.0 (bit-crushed chirps, granular sparkle).
- 16.0 LOGO LOCK: the biggest hit so far: braam (low brass-like synth chord, Dm), sub boom, bright transient. Sustain into a wide, airy pad 16.0-20.0 (tagline and greeting on screen; leave space, soft).
- 20.0-24.0 MEET OMA: a playful, warm motif (pluck/marimba-like synth, 4-6 notes, major-leaning, friendly), light clicks. A small "robot chirp" sfx at 20.3 (mascot waves). Build a short drum fill / riser into 24.0.
- 24.0-36.0 LEARN BY DOING: DROP at 24.0: main groove: kick four-on-the-floor, sub bass following the progression, closed hats on 8ths/16ths, an arpeggio (16ths). Text cards change on downbeats at 26.0, 28.0, 30.0 (small accent each: a reverse-cymbal-ish swoosh into the bar). "Success" sparkle sfx (bright, short, rising 3-note chime) at 25.0, 27.0, 29.0 (a step solved). Combo stinger at 30.5 and 31.0 (escalating pitch). 32.0 LEVEL UP: a triumphant swell + chime + crash. 34.0 LESSON COMPLETE: fireworks: crash + a few pops/crackles 34.0-35.5.
- 36.0-48.0 PLAY: energy up: add snare/clap backbeat (beats 2 and 4), brighter arp/lead. Game switches on downbeats 38.0, 40.0, 42.0 (a hit + a quick glitch swish each). 44.0-48.0 easter eggs: at 44.0 a playful two-tone train whistle made of synth (sl egg), at 46.0 a digital-rain shimmer (matrix egg), 47.0 two firework pops.
- 48.0-52.0 COLLECT: breakdown: drums thin out to hats + sub, filtered (low-pass opening up), achievement "unlock" chimes at 48.5, 49.5, 50.5 (each a short rising arpeggio, 3 notes), a filter-sweep riser into 52.0.
- 52.0-62.0 YOUR OMARCHY (themes): full energy, the peak. Picture changes theme on every beat 52-56, every half-beat 56-58, every 16th 58-60, then a "wall of themes" 60-62. Mirror it: a tick/stab on each change (sfx stem: short, tonal, cycling through the scale) at those rates; a big riser 60.0-62.0.
- 62.0-64.0 COLLAPSE: everything sucks inward (reverse swell + downward pitch), then TRUE SILENCE from 63.55 to 64.0.
- 64.0 FINAL HIT: the biggest moment: braam + sub boom + crash + the bright resolution chord. Hold and let it bloom 64.0-68.0 (wordmark + tagline on screen); a final restatement of Oma's motif, slow and wide, 65.0-68.0.
- 68.0-72.0 END CARD: soft resolve, reverb tail decaying to silence by 71.8. Exactly silent (digital zero) for the last 0.1 s.

## Measurements to pass (record all in audio/report.md)
- Integrated loudness -14 LUFS ±1 (ffmpeg ebur128), true peak <= -1.0 dBTP (ebur128 peak=true), no clipped samples (astats), DC offset ~0.
- Spectrogram image of the full mix (ffmpeg showspectrumpic) saved as audio/spectrogram.png; look at it yourself and describe it.
- Onset check: compute onsets (energy flux in the mix, or log the times you placed events) and confirm every cue hit above lands within ±10 ms of its time. List them.
- Loudness shape: momentary loudness per second (ebur128 metadata) showing quiet open (< -30 LUFS momentary for 0-8 s except the cards), the 16.0 and 64.0 peaks as the loudest moments, the 63.55-64.0 silence.

## Quality bar (you can't hear, so engineer it)
- Band-limited oscillators (polyBLEP or additive), no aliasing hash; smooth envelopes (no clicks: every note gets attack/release >= 2 ms); crossfades on all edits.
- Real space: a decent algorithmic reverb (FDN or Freeverb-style) on pads/hits, stereo delays on plucks, mid/side width on pads; keep kick and sub mono.
- Sidechain the pad/bass to the kick in the groove sections.
- Gentle saturation on bus, then a look-ahead limiter for the master. Leave headroom before limiting.
- Avoid harsh 2-5 kHz build-up; high-pass everything that isn't bass/kick at ~120 Hz.

## Report
Append a one-line `#score [done]` to video/notes/board.md (create it if missing) and finish with a final reply: files, measurements, the cue/onset table, decisions, known limits.
