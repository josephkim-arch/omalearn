# omalearn intro video — plan and state

Goal: cinematic product intro for omalearn 0.2.0. 16:9, 1920x1080 @ 60 fps master (4K = re-render), ~72 s, no voiceover.
Everything original and code-made: real app footage, motion design, synthesized score. No paid generation.

## Truth / privacy rules
- Only real screens and real numbers: 13 tracks, 53 lessons, 382 steps, 41 achievements, 30 eggs, 4 arcade games, v0.2.0.
- Theme count on screen = "every Omarchy theme" (no number; 54 is this machine's count).
- No username/hostname/home paths/git identity in frame: capture with USER=learner, HOME + all XDG in a capture dir.
- No invented URL/repo on the end card.

## Layout (since 2026-12-02: moved from app/omalearn-video into omalearn/video)
- Source here: src/, tools/, scenes/, notes/, audio/ (score script), footage/raw/ (captures), configs.
- Derived in $C = ${OMALEARN_VIDEO_CACHE:-~/.cache/omalearn-video}: omalearn (capture binary), st-* (state dirs: pass $C/st-NAME to capture.sh),
  score/venv, public/ (fonts + footage/*.json; remotion.config.ts sets the public dir), out/ (stills), renders/.
- tools/setup.sh rebuilds node_modules (Dropbox-ignored), fonts and the binary.

## Pipeline
1. capture: tools/capture.sh — runs the real binary in tmux under `script --log-timing` (bytes + timing), keys from a scene script.
2. replay: tools/replay.mjs — feeds bytes through @xterm/headless at their real timestamps, samples cell grids at 60 fps -> footage/<scene>.json (deduped frames).
3. compose: Remotion (video/), canvas cell renderer with custom block/box glyphs, JetBrainsMono Nerd Font.
4. score: audio/score.wav synthesized against the cue sheet (one subagent), verified by measurement (ebur128, astats, spectrogram, onsets).
5. encode: libx264 yuv420p bt709 +faststart, AAC 48 kHz.

## Tempo grid
120 BPM, 4/4: beat = 0.5 s = 30 frames; bar = 2 s = 120 frames. Bar n starts at (n-1)*2 s.

## Cue sheet (bars)
- 1-3   (0-6 s)   cut 2026-12-02 (user: start at the blinking cursor). HEAD = 6 in src/Intro.tsx and audio/render_score.py: the film and score open at 6.0 s; all times here stay cue-sheet seconds (film time = cue - 6).
- 4     (6-8 s)   fade in on "~ $" and the blinking block cursor (ticks on beats).
- 5-6   (8-12 s)  IGNITION: riser; `omalearn` typed at the prompt, enter on 12.0 s.
- 7-10  (12-20 s) INTRO: the real omalearn intro, huge; braam at 12.0; logo landing hit synced to intro reveal; camera pulls back to a floating terminal.
- 11-12 (20-24 s) MEET OMA: mascot close-up, greeting bubble. Card: "Meet Oma."
- 13-18 (24-36 s) LEARN BY DOING: drums in at 24.0. Real lesson typing, sparkle, combo, level-up (bar 17), lesson complete fireworks (bar 18). Cards on downbeats: "Real commands." "A real shell." "A sandbox you can't break." "382 hands-on steps."
- 19-24 (36-48 s) PLAY: one game per bar (sprint, blitz, pipeline, rogue), then eggs (sl, matrix, fireworks). Card: "4 arcade games. 30 easter eggs."
- 25-26 (48-52 s) COLLECT: trophies, streak, daily. Card: "41 achievements."
- 27-31 (52-62 s) YOUR OMARCHY: theme cascade accelerating (per beat -> half beat -> 16th), then a wall of themes. Card: "Lives in your theme."
- 32-34 (62-68 s) FINALE: drop-out on bar 32 beat 4, final logo hit at 64.0, wordmark, tagline.
- 35-36 (68-72 s) END CARD: "Super + Space → omalearn" · "Built for Omarchy" · v0.2.0. Reverb tail to 72 s.

## State (2026-12-02)
- [x] workspace, Remotion 4.0.548 + @xterm/headless, fonts in public/fonts
- [x] capture (tools/capture.sh, tools/explore.sh, tools/bot.py plays games), replay (tools/replay.mjs [--from --to --theme --out])
- [x] fidelity proof: canvas renderer src/components/Terminal.tsx (geometry for blocks/braille/box)
- [x] footage (public/footage/*.json, all tokyo-night 120x34 unless noted):
  intro (boot 0.15-1.6, warp 1.6-3.0, decode 3.0-4.1, logo ~4.1, home 8.0+),
  lesson (pipes-01: step2 typed ~6.8-9.6, step3 ~13-16.6, quiz ~19.4-22, hero cmd ~25-29.6, LEVEL 10 + Loadable Module ~29.8-32,
          step6 ~36-39.6 + Tab Complete, LESSON COMPLETE 43.2-46),
  game-sprint (play 5-20), game-blitz (title 3, play 5-20), game-pipeline (solves ~10, ~16), game-rogue (8-28),
  eggs (sl 7-9.5, cmatrix 16.5-21, fireworks 24-28, aquarium 30-35, cowsay 38-41), trophies (veteran, Lv 12), home (fresh user),
  themes/<24 stock themes> (one home frame each, from one live session swapping the theme file)
- [x] score: audio/render_score.py -> $C/audio/score.wav (-14.0 LUFS, -1.4 dBTP, max GR 5.75 dB after fixing the limiter's start-of-file artifact). Not auditioned by ear.
- [x] composition src/Intro.tsx (composition id Intro); half-res draft reviewed, crops/cards fixed
- [x] final 2026-12-02: $C/renders/omalearn-intro.mp4 (66 s since the HEAD cut; the 72 s cut is omalearn-intro-72s.mp4, 1080p60 h264 crf17 bt709 tv range, AAC 320k, -14.7 LUFS, -1.3 dBFS peak), copied to ~/Videos/omalearn-intro.mp4. QA: one frame per shot and 8-frame strips at the 7.7/12/20/22/58/64 s cuts (freezedetect cannot fire through per-frame grain). Open: score combo stingers at 30.5/31.0 s have no picture event. Recipe: remotion render Intro -> intro-silent.mp4 (crf 14), then ffmpeg re-encode + mux score.wav with volume -0.7dB.

## Event index (clip seconds; from tools/events.mjs) — drive the edit from these
- intro (recaptured 2026-12-02 with the new home): boot 0.07-1.53, warp ~1.6-3.0, logo shape LOCKS 3.917 (=> video 16.000; intro plays 1:1, clip = video - 12.083),
  tagline typed by 4.667, "hello," 4.733, "press any key" 5.067, home screen 6.583 (centred block: logo + Oma bubble "Hello! I'll be over here, quietly rooting for you." right of it, Tracks | First Steps below)
- lesson: step2 typing 7.0, success 8.667 | step3 typing 13.35, success 15.133 | quiz success + COMBO 19.733 |
  hero typing 24.18-~28.9, success 29.117, Loadable Module toast 29.18-32.07, LEVEL 10 banner ~29.2-31.53 |
  step6 success + Tab Complete 39.033 | LESSON COMPLETE 42.017+
- eggs (recaptured, no level/achievement overlays): sl 5.95 (toast 6.05), cmatrix 15.93, fireworks 22.98, aquarium 29.95, cowsay 38.3
- blitz: correct answers 6.117, 7.45, 11.73, 13.17, 14.57 (combo from here), 15.87, 17.3, 18.58, 20.02; WRONG at 8.933 (avoid 8.9-11.1)
- pipeline: clean solves 8.617, 12.883, 18.15, 22.53 (2.6 is the rules screen)
- rogue: "got TERM" 14.6, 17.98; "ignores TERM" 21.98
- sprint: gameplay 5.4-20 (wpm visible)

## Shot plan (agreed draft; video seconds)
24-26 lesson clip in 7.667 (success@25) wide tilt | 26-28 in 14.133 (success@27) terminal crop | 28-30 in 18.733 (quiz success@29)
30-32 hero typing time-warped (pipes near 30.5/31.0) | 32-34 LEVEL 10 (clip 29.15 @ 32.0) | 34-36 LESSON COMPLETE (clip 42.017 @ 34.0)
36-38 sprint | 38-40 blitz (avoid 8.9-11.1) | 40-42 pipeline (solve @41) | 42-44 rogue | 44-46 sl | 46-47 cmatrix | 47-48 fireworks
48-52 trophies pan (chimes 48.5/49.5/50.5) | 52-60 theme cascade: DARK themes only for the fast part (flash safety), sorted by bg luminance
60-62 wall of all 24 themes | 62-64 collapse, black 63.55-64 | 64 logo slam (logo rows 8-12 of intro @5.0) | 65-68 tagline | 68-72 end card
Meet Oma 20-24: Oma close-ups cropped from intro home (>=6.583; Oma at cols ~76-88, rows ~6-11 of 120x34) and lesson mascot rows 25-31; >=1.5 s holds.
Cue conflicts to send to score in ONE revision after the animatic: combo stingers 30.5/31.0 have no picture event (map to typed pipes or move).

## Next
0. [x] (2026-12-02) Home screen redesigned; intro, home, themes recaptured (tools/recapture-home.sh), event index updated.
   Other clips start on the old home for 1-2 s before their action; none of the shot plan uses those seconds.
1. src/Intro.tsx composition (World bg+grain+vignette, floating 3D window, kinetic cards, ghost commands, impact FX), timeline table.
2. Time a 120-frame render of the heaviest shot; silent animatic at low res; contact sheet review.
3. Consolidated cue revision to the score; mux; encode; review stills, blackdetect/freezedetect.
- [x] README media 2026-12-02: tools/readme-media.sh -> docs/media (stills from the footage, wordmark SVGs, demo.webp cut from the film; release asset v0.2.0/omalearn-intro.mp4 is the 66 s film).
