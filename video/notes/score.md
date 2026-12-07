# Score: the two 2.0.0 intro cuts

Two scores, synthesized from nothing but oscillators and seeded noise (numpy + scipy, no
samples), 120 BPM 4/4, bar lines on even seconds. Each cut has its own arrangement; the
short one is not a chop of the long one.

| cut | file | length | form |
|---|---|---|---|
| IntroGitHub (A) | `$C/audio/score-github.wav` | 56.000 s, 28 bars | prompt, boot/warp/decode, logo lock, DHH's motif, LEARN, KEEP, PLAY, eggs, THEMES, wall hit, silence, finale |
| IntroX (B) | `$C/audio/score-x.wav` | 32.000 s, 16 bars | 3-stab hook from sample 0, logo lock at 2.0, drop at 4.0, then the same story at double pace |

`$C` = `$OMALEARN_VIDEO_CACHE` or `~/.cache/omalearn-video`. All files: 48 kHz, stereo, 24-bit PCM.

## Run

    $C/score/venv/bin/python video/audio/render_score.py [--cut github|x|all]   # ~70 s for both
    $C/score/venv/bin/python video/audio/measure.py      [--cut github|x|all]   # exit 1 on any failure

Per cut the renderer writes `score-<cut>.wav`, `stems/<cut>-music.wav`, `stems/<cut>-sfx.wav`
(they sum to the mix within 1 LSB) and `events-<cut>.json` (every placed cue: time, stem,
kind). `measure.py` adds `measure-<cut>.json` and `spectrogram-<cut>.png`. Rendering twice
gives byte-identical files (fixed seed, per-sound RNGs).

**Stale, from the old 72 s film, no longer written:** `$C/audio/score.wav`, `events.json`,
`stems/music.wav`, `stems/sfx.wav`. Wave 3 must use the `score-github` / `score-x` names.

## Timing

Every cue time is read from `notes/cuts.json` (`A.cues`, `B.cues`); the script holds no
timestamps. Cue time = film time = audio time (no head offset). The render fails if a cue
in that file is never read or never placed and logged, so a cue added there cannot be
silently unscored. To move a hit, edit `cuts.json` and render again.

## What plays

Harmony: D minor. IV–V–I into F on LESSON COMPLETE, A (the dominant) under the theme wall
hit, D major on the final hit.

- A: Dm (0) F (8) C (10) | Dm Bb F C Dm (12–22) Bb (22) C (23) F (24) | Dm (26) Bb (28) C (29) | Dm Bb F C (30–38) | Bb (38) C (40) | Dm (42) Bb (44) C (46) A (48) | D (50)
- B: Dm Bb C (0, 0.5, 1) Dm (2) | Dm Bb F C (4–12) Bb (12) C (13) F (14) | Bb (16) C (17) | Dm Bb F C (18–22) | Bb (22) C (23) | Dm (24) Bb (25) C (26) A (27) | D (28)

DHH's motif: six notes, 3+3+2 rhythm, 1-3-5-6-5-3 of the chord. A: warm pluck in F at
`meet_dhh`, the lead in PLAY and THEMES, restated slow in D major after the final hit with
its third note on `cta`. B: double speed as the hook's lead and in PLAY, same finale.

Chip DNA: the UI sounds are a port of the app's own voice (`internal/sound`: 12.5/25/50 %
PolyBLEP pulses, the 4-bit triangle, the 15-bit LFSR noise, its envelope and 11.5 kHz
output filter) playing the app's own cue shapes (`tick`, `open`, `toggle`, `correct`,
`correct_combo`, `wrong`, `hint`, `complete`, `arcade_start`, `arcade_hit`, the `intro_*`
set), transposed onto the chord under them. The synthwave bed (kick, sub, mid-bass, supersaw
pad and arp, lead, brass braams, FDN hall and room) carries them.

| cue (cuts.json) | sound |
|---|---|
| `keys`, `pre_enter_gap`, `enter` (A) | chip key clicks over a drone and riser, -60 dB gap, impact |
| `boot` … `decode` (A) | boot beeps and ticks, warp sweep peaking on `warp_peak`, decode chatter |
| `hook`, `hook_riser` (B) | three stabs Dm Bb C with the motif at double speed, riser into the lock |
| `logo_lock` | Dm braam + sub boom + crash |
| `tagline`, `greeting`, `any_key` | type ticks, chip reveal, soft prompt |
| `meet_dhh`, `track_ticks`, `fill` | motif pluck, one tick per track, snare/tom fill |
| `drop` | kick, sub, crash; four-on-the-floor from here |
| `card_swooshes`, `tab`, `sparkles`, `diag`, `hint`, `why`, `rsearch`, `type_warp` | swoosh, completion blip, `correct` + bell + border sweep, `wrong`, `hint`, quiz answer, search blip, key roll |
| `lesson_complete`, `rockets`, `fireworks` | `complete` fanfare over F brass, rocket whistles, pops |
| `near_miss`, `box_up`, `search`, `search_moves` | KEEP: half-time groove, Leitner blips, list ticks |
| `play`, `game_switches`, `game_hits` | `arcade_start`, tom + glitch per game, `arcade_hit` |
| `sl`, `matrix`, `egg_pops` | two-tone train whistle with chuffs panning right to left, digital rain shimmer, firework pops |
| `themes`, `theme_beats`, `theme_halves`, `theme_16ths` | one tick per theme change, accelerating with the cascade |
| `wall`, `wall_hit`, `collapse`, `silence` | tom slam and riser, A-major stab, tape-stop collapse into digital zero |
| `final_hit`, `final_tagline`, `cta`, `fade`, `end` | D-major braam and chord, tick roll, motif note, fade to digital zero |

## Decisions

- **Two epochs.** Everything before `silence` and everything from `final_hit` are mixed in
  separate buffers, so no reverb or delay tail from before the silence rings under the finale
  and the silence is exact zeros, not a fade.
- **No step into the silence.** The tape-stop slides the low end down to DC; that is filtered
  out of the collapse (20 Hz) and the last 5 ms are ramped, so the last sample before the
  zeros is zero too. (Without it the cut was a -21.6 dBFS step; `measure.py` now checks it.)
- **A breath before the big hits.** Both stems dip 14 dB for 45 ms and are back 2 ms before
  `logo_lock`, `drop`, `lesson_complete`, `play`, `themes`, `wall` and `wall_hit`. This is
  what makes those onsets unambiguous in the full mix, to the ear and to the audit.
- **Loudness is set by the master, not by the levels.** Gain is iterated until the internal
  BS.1770 meter reads -14.0 LUFS through a true-peak look-ahead limiter (4x oversampled,
  3 ms look-ahead, 120 ms release, ceiling -1.4 dBTP). Only the music bus is saturated
  (gentle tanh, 2x oversampled).
- **The limiter works hard on three hits and little elsewhere** (renderer's own log): A is
  over 1 dB of reduction 7.4 % of the time and over 3 dB 1.6 %, deepest 7.5 dB at the wall hit,
  7.3 dB at the final hit, 7.2 dB at the logo lock, 5.0 dB at the hero solve (22.0);
  B 9.8 % and 1.7 %, deepest 7.4 dB at the final hit, 7.0 dB at the wall hit, 6.1 dB at the
  logo lock. Lowering the braams does not change this (the master gain makes it up), so it is
  accepted: those hits are isolated and the reduction is gone within 0.8 s.
- **Levels were tuned by measurement** (per-stem loudness, band balance, sfx-over-music in
  500 Hz–8 kHz), in the `LV` and `SECT` tables at the top of the script.

## Known limits

- **Nobody has listened to these.** Timing, loudness, peaks, silence, format and spectra are
  measured; whether it sounds good is not verified. Listen before shipping.
- The mix is bass-forward: about 60 % of the energy is below 200 Hz. On a phone speaker
  (roughly: high-passed at 200 Hz) both cuts read about 2 LU quieter, -16 LUFS.
- PLAY and THEMES measure equally loud (THEMES is brighter and denser, not louder); both are
  about 2 LU above LEARN.
- The "UI sounds over the music" lines below read some cues low. Checked: `why` is a
  muffled thud on the cue (below 600 Hz, so outside that band) and its chip "aha" comes
  160 ms later, 11 dB over the music in the band, after the 150 ms window. Not checked the
  same way: `lesson_complete` (-16), `final_tagline` (-16), `type_warp` (-10), `enter` (-10).
  For `lesson_complete`, `final_tagline` and `enter` the main sound is on the music stem
  (fanfare and brass, bells, impact) and the sfx stem adds a layer under it.
- The onset audit covers the cues that are transients (81 in A, 48 in B). Sweeps, swooshes,
  ends and gates (`warp`, `warp_peak`, `boot_end`, `card_swooshes`, `fireworks_end`,
  `hook_riser`, `collapse`, …) are placed on the cue and logged, not measured.
- A's second `egg_pops` (41.5) reads -7.0 ms: the detector fires on an earlier burst in the
  sfx stem, 6 to 10 ms before the cue (likely the first pop's crackle). The stem then steps
  up 25 dB between 2 ms before and 2 ms after the cue.

## Verification

Measured by `audio/measure.py` from the written files only (ffmpeg `ebur128=peak=true`,
`astats`, `silencedetect`, plus its own sample counts and onset detector), 2026-12-07, after
two renders with identical sha256. 35 checks (17 for A, 18 for B) and 129 onsets, 0 failures.

| | `score-github.wav` | `score-x.wav` | spec |
|---|---|---|---|
| length | 2,688,000 samples = 56.000 s | 1,536,000 samples = 32.000 s | exact |
| integrated loudness | -14.0 LUFS | -14.0 LUFS | -14.0 ± 0.5 |
| true peak (ffmpeg) | -1.4 dBTP | -1.3 dBTP | <= -1.0 |
| clipped samples | 0 (sample peak -1.41 dBFS) | 0 (sample peak -1.41 dBFS) | 0 |
| silence before the final hit | 49.60–50.00 s, all 19,200 frames exactly 0 | 27.60–28.00 s, all 19,200 frames exactly 0 | digital zero |
| into that silence | last sample 0, peak -54 dBFS in the last 1 ms | last sample 0, peak -55 dBFS in the last 1 ms | no click |
| start / end | first sample 0, fade only falls, exact 0 from 55.90 s | first sample 0, first transient at 1.0 ms, exact 0 from 31.90 s | no pops |
| onsets vs cuts.json | 81 of 81 within 10 ms (-7.0 … +2.7, mean +1.2 ms) | 48 of 48 within 10 ms (+0.8 … +3.9, mean +1.4 ms) | <= 10 ms |
| `logo_lock`, `drop`, `lesson_complete`, `wall`, `wall_hit`, `final_hit` in the mix | +1.2, +1.1, +1.0, +1.1, +1.0, +1.6 ms | +1.1, +1.1, +1.0, +1.1, +1.0, +1.4 ms | <= 10 ms |

The onset detector smooths energy over 1 ms; its lag was not subtracted from these readings.

The full reports, pasted from `measure.py`:

### `score-github.wav` (IntroGitHub)

| check | measured | |
|---|---|---|
| format | 2 ch, 24-bit PCM, 48000 Hz | ok |
| length = 56.000 s | 2688000 samples = 56.000 s | ok |
| integrated loudness -14 ± 0.5 LUFS | -14.0 LUFS (LRA 4.5 LU) | ok |
| true peak <= -1.0 dBTP | -1.4 dBTP | ok |
| no clipped samples | 0 at full scale; sample peak -1.41 dBFS (astats -1.41 dB, flat factor 0.0) | ok |
| DC offset | +0.000011 (astats) | ok |
| digital zero 49.60–50.00 s | 19200 sample frames, 0 non-zero values | ok |
| no step into the silence (last sample before it <= -60 dBFS) | last sample -240 dBFS; peak -54 dBFS in the last 1 ms, -28 dBFS in the 19 ms before that | ok |
| digital zero from 55.90 s to the end | 4800 sample frames, 0 non-zero values; peak -101 dBFS in the 10 ms before | ok |
| fade 55.2–55.9 s only falls | 50 ms RMS -32 → -42 → -84 dBFS, largest step up 0.4 dB | ok |
| start: no pop | first sample 0 LSB; first 0.25 ms -207 dB under the loudest millisecond of the first 20 ms (-93 dBFS) | ok |
| stems sum to the mix | largest difference 1 LSB (24-bit rounding) | ok |
| silencedetect (-90 dB, 50 ms) | 1.928–1.996; 49.600–50.000; 55.883–56.000 | ok |
| loudest moment is the final hit | momentary max -7.9 LUFS at 50.4 s | ok |
| mono-safe low end (L/R correlation below 120 Hz) | 0.991 (full band 0.76) | ok |
| groove contour: PLAY and THEMES at least 1 LU above LEARN | LEARN -15.5, PLAY -13.7, THEMES -13.7 LUFS (mean momentary) | ok |

Mean momentary loudness per section (LUFS): prompt -27.2, boot, warp, decode -18.8, logo lock to drop -15.8, LEARN -15.5, lesson complete -10.7, KEEP -15.8, PLAY -13.7, eggs -15.0, THEMES -13.7, wall hit -11.2, finale -12.6.

Band balance (share of the energy, dB): 0-60 Hz -7.9, 60-200 Hz -3.4, 200-500 Hz -9.0, 500-2000 Hz -7.0, 2000-6000 Hz -15.0, 6000-20000 Hz -16.8.

Integrated loudness with the low end filtered out: -16.1 LUFS above 200 Hz, -17.2 LUFS above 400 Hz (full band -14.0).

UI sounds over the music (sfx stem minus music stem, 500 Hz–8 kHz, 150 ms after the cue, dB): `keys` +24.1 +21.6 +9.4 +5.3 +2.8 +0.3 -2.0 -8.1, `enter` -10.1, `boot` +10.8, `decode` +21.8, `tagline` +0.2, `greeting` +0.6, `any_key` -3.2, `track_ticks` -6.0 -0.9 +3.9 +3.1 +7.3 +5.1 +1.8, `tab` +2.6, `sparkles` +7.0 +0.7, `diag` -4.4, `hint` +6.0, `why` -16.7, `rsearch` +2.9, `type_warp` -10.4, `lesson_complete` -16.1, `rockets` -6.2, `fireworks` -2.5, `near_miss` +3.0, `box_up` +4.3, `search` -8.3, `search_moves` -1.9 -4.0, `play` -6.4, `game_hits` -1.3 -1.1 -1.6 -2.5 -1.1 -1.2, `game_switches` -4.9 -5.2 -4.5, `sl` +5.9, `matrix` +5.1, `egg_pops` -2.0 -7.7, `theme_beats` -8.7 -3.6 -2.1 -2.8, `theme_halves` -5.3 -4.2 -4.0 -4.7 -5.3 -2.8 -5.7 -6.6, `theme_16ths` -0.4 -1.8 -2.1 -3.0, `wall_hit` -6.1, `final_tagline` -15.6, `cta` -1.8.

| check | measured | |
|---|---|---|
| onsets within ±10 ms of cuts.json | 81 of 81 hits; offsets -7.0 … +2.7 ms, mean +1.2 ms | ok |

| cue | cuts.json s | mix onset | music stem | sfx stem | |
|---|---|---|---|---|---|
| `logo_lock` | 6.000 | +1.2 ms | +1.3 ms | — | ok |
| `drop` | 12.000 | +1.1 ms | +1.1 ms | — | ok |
| `lesson_complete` | 24.000 | +1.0 ms | +1.2 ms | +1.1 ms | ok |
| `wall` | 46.500 | +1.1 ms | +1.1 ms | — | ok |
| `wall_hit` | 48.000 | +1.0 ms | +1.0 ms | +1.3 ms | ok |
| `final_hit` | 50.000 | +1.6 ms | +1.6 ms | — | ok |

Every hit, in its stem (ms from the cue): `keys` 0.4 +1.3, `keys` 0.52 +1.1, `keys` 0.63 +1.1, `keys` 0.76 +1.2, `keys` 0.88 +1.2, `keys` 1.02 +1.3, `keys` 1.14 +1.3, `keys` 1.26 +1.2, `enter` 2 +1.1, `enter` 2 +1.4, `boot` 2.183 +2.6, `decode` 5.117 +2.6, `logo_lock` 6 +1.3, `tagline` 6.767 +0.9, `greeting` 6.8 +1.9, `any_key` 7.167 +2.7, `meet_dhh` 8 +1.2, `track_ticks` 10.25 +1.2, `track_ticks` 10.5 +1.1, `track_ticks` 10.75 +1.0, `fill` 11 +2.4, `track_ticks` 11 +1.0, `track_ticks` 11.25 +1.2, `track_ticks` 11.5 +1.1, `track_ticks` 11.75 +1.1, `drop` 12 +1.1, `tab` 13 +1.4, `sparkles` 15 +1.6, `diag` 16.5 +1.7, `hint` 17.5 +1.6, `why` 18.5 +1.3, `rsearch` 20 +1.3, `type_warp` 21 +1.3, `sparkles` 22 +1.4, `lesson_complete` 24 +1.2, `lesson_complete` 24 +1.1, `rockets` 24.367 +1.0, `fireworks` 25 +1.5, `near_miss` 26.5 +1.3, `box_up` 27.5 +1.5, `search` 28.5 +1.2, `search_moves` 29.5 +1.1, `search_moves` 29.867 +1.2, `play` 30 +1.0, `play` 30 +1.3, `game_hits` 31 +1.3, `game_switches` 32 +1.1, `game_hits` 32.5 +1.5, `game_hits` 33.5 +1.5, `game_switches` 34 +1.0, `game_hits` 35 +1.3, `game_switches` 36 +1.1, `game_hits` 36.5 +1.4, `game_hits` 37.5 +1.3, `sl` 38 +2.1, `matrix` 40 +1.1, `egg_pops` 41 +0.9, `egg_pops` 41.5 -7.0, `theme_beats` 42 +1.1, `themes` 42 +1.1, `theme_beats` 42.5 +0.9, `theme_beats` 43 +1.2, `theme_beats` 43.5 +0.8, `theme_halves` 44 +1.0, `theme_halves` 44.25 +0.9, `theme_halves` 44.5 +1.4, `theme_halves` 44.75 +1.3, `theme_halves` 45 +1.0, `theme_halves` 45.25 +1.2, `theme_halves` 45.5 +0.8, `theme_halves` 45.75 +0.9, `theme_16ths` 46 +1.0, `theme_16ths` 46.125 +1.0, `theme_16ths` 46.25 +1.1, `theme_16ths` 46.375 +1.0, `wall` 46.5 +1.1, `wall_hit` 48 +1.0, `wall_hit` 48 +1.3, `final_hit` 50 +1.6, `final_tagline` 50.767 +0.8, `cta` 52 +1.2.

Not transients, placed on the cue and logged (end, gate, peak, start): `pre_enter_gap` 1.88, `boot_end` 3.65, `warp` 3.7, `warp_peak` 4.9, `card_swooshes` 10, `card_swooshes` 14, `card_swooshes` 16, `card_swooshes` 18, `card_swooshes` 20, `card_swooshes` 26, `fireworks_end` 26, `card_swooshes` 28, `collapse` 49.2, `silence` 49.6, `fade` 55.2, `end` 55.9.

### `score-x.wav` (IntroX)

| check | measured | |
|---|---|---|
| format | 2 ch, 24-bit PCM, 48000 Hz | ok |
| length = 32.000 s | 1536000 samples = 32.000 s | ok |
| integrated loudness -14 ± 0.5 LUFS | -14.0 LUFS (LRA 5.3 LU) | ok |
| true peak <= -1.0 dBTP | -1.3 dBTP | ok |
| no clipped samples | 0 at full scale; sample peak -1.41 dBFS (astats -1.41 dB, flat factor 0.0) | ok |
| DC offset | +0.000019 (astats) | ok |
| digital zero 27.60–28.00 s | 19200 sample frames, 0 non-zero values | ok |
| no step into the silence (last sample before it <= -60 dBFS) | last sample -240 dBFS; peak -55 dBFS in the last 1 ms, -21 dBFS in the 19 ms before that | ok |
| digital zero from 31.90 s to the end | 4800 sample frames, 0 non-zero values; peak -89 dBFS in the 10 ms before | ok |
| fade 31.5–31.9 s only falls | 50 ms RMS -33 → -42 → -73 dBFS, largest step up 0.0 dB | ok |
| start: no pop | first sample 0 LSB; first 0.25 ms -68 dB under the loudest millisecond of the first 20 ms (-4 dBFS) | ok |
| first transient within 20 ms | 1.0 ms | ok |
| stems sum to the mix | largest difference 1 LSB (24-bit rounding) | ok |
| silencedetect (-90 dB, 50 ms) | 27.600–28.000; 31.890–32.000 | ok |
| loudest moment is the final hit | momentary max -8.5 LUFS at 28.4 s | ok |
| mono-safe low end (L/R correlation below 120 Hz) | 0.985 (full band 0.73) | ok |
| groove contour: PLAY and THEMES at least 1 LU above LEARN | LEARN -16.3, PLAY -13.9, THEMES -13.8 LUFS (mean momentary) | ok |

Mean momentary loudness per section (LUFS): hook -13.2, logo lock to drop -15.3, LEARN -16.3, lesson complete -11.3, KEEP -16.0, PLAY -13.9, eggs -15.9, THEMES -13.8, wall hit -12.3, finale -12.2.

Band balance (share of the energy, dB): 0-60 Hz -8.1, 60-200 Hz -3.5, 200-500 Hz -8.4, 500-2000 Hz -7.2, 2000-6000 Hz -14.3, 6000-20000 Hz -16.2.

Integrated loudness with the low end filtered out: -16.0 LUFS above 200 Hz, -17.1 LUFS above 400 Hz (full band -14.0).

UI sounds over the music (sfx stem minus music stem, 500 Hz–8 kHz, 150 ms after the cue, dB): `tagline` -0.8, `greeting` -0.3, `tab` +3.5, `sparkles` +8.2 +1.4, `diag` -4.1, `hint` +4.5, `why` -16.7, `type_warp` -10.1, `lesson_complete` -15.9, `rockets` -5.0, `fireworks` -3.7, `box_up` +2.0, `search` -7.9, `play` -6.9, `game_hits` -2.7 -2.9 -2.1 -2.3, `game_switches` -4.9 -5.3 -3.6, `sl` +5.0, `matrix` +3.8, `egg_pops` -6.8, `theme_halves` -9.9 -5.2 -4.6 -5.3 -3.6 -4.6 -4.5 -5.0, `wall_hit` -5.5, `final_tagline` -16.0, `cta` +0.1.

| check | measured | |
|---|---|---|
| onsets within ±10 ms of cuts.json | 48 of 48 hits; offsets +0.8 … +3.9 ms, mean +1.4 ms | ok |

| cue | cuts.json s | mix onset | music stem | sfx stem | |
|---|---|---|---|---|---|
| `logo_lock` | 2.000 | +1.1 ms | +1.1 ms | — | ok |
| `drop` | 4.000 | +1.1 ms | +1.1 ms | — | ok |
| `lesson_complete` | 14.000 | +1.0 ms | +1.2 ms | +1.1 ms | ok |
| `wall` | 26.000 | +1.1 ms | +1.1 ms | — | ok |
| `wall_hit` | 27.000 | +1.0 ms | +1.0 ms | +1.3 ms | ok |
| `final_hit` | 28.000 | +1.4 ms | +1.4 ms | — | ok |

Every hit, in its stem (ms from the cue): `hook` 0 +1.0, `hook` 0.5 +2.7, `hook` 1 +3.9, `logo_lock` 2 +1.1, `tagline` 2.767 +0.9, `greeting` 2.8 +1.9, `fill` 3.5 +2.7, `drop` 4 +1.1, `tab` 5 +1.6, `sparkles` 7 +1.5, `diag` 8.5 +1.7, `hint` 9.5 +1.5, `why` 10.5 +1.3, `type_warp` 12 +1.2, `sparkles` 13 +1.4, `lesson_complete` 14 +1.2, `lesson_complete` 14 +1.1, `rockets` 14.367 +1.1, `fireworks` 15 +1.6, `box_up` 16.5 +1.3, `search` 17.5 +1.2, `play` 18 +1.1, `play` 18 +1.3, `game_hits` 18.5 +2.0, `game_switches` 19 +1.0, `game_hits` 19.5 +1.5, `game_switches` 20 +1.0, `game_hits` 20.5 +1.2, `game_switches` 21 +1.0, `game_hits` 21.5 +1.3, `sl` 22 +2.1, `matrix` 23 +1.6, `egg_pops` 23.5 +1.1, `theme_halves` 24 +1.1, `themes` 24 +1.1, `theme_halves` 24.25 +0.9, `theme_halves` 24.5 +1.0, `theme_halves` 24.75 +1.8, `theme_halves` 25 +1.0, `theme_halves` 25.25 +1.0, `theme_halves` 25.5 +1.3, `theme_halves` 25.75 +1.3, `wall` 26 +1.1, `wall_hit` 27 +1.0, `wall_hit` 27 +1.3, `final_hit` 28 +1.4, `final_tagline` 28.767 +0.8, `cta` 29.5 +1.2.

Not transients, placed on the cue and logged (end, gate, start): `hook_riser` 1, `fireworks_end` 16, `collapse` 27.3, `silence` 27.6, `fade` 31.5, `end` 31.9.

