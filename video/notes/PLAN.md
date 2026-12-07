# omalearn 2.0.0 intro video — plan and state

Two cuts of one film, both 1920x1080 @ 60 fps, no voiceover, everything code-made (real app footage, motion design, synthesized score):

| Cut | Composition id | Length | File | For |
|---|---|---|---|---|
| A | `IntroGitHub` | 56.0 s = 28 bars = 3360 frames | `$C/renders/omalearn-v2-github.mp4` | README and the v2.0.0 release |
| B | `IntroX` | 32.0 s = 16 bars = 1920 frames | `$C/renders/omalearn-v2-x.mp4` | X: autoplay, usually muted, usually a phone |

Waves, all done 2026-12-07: 1 footage + this plan · 2A score (`audio/`) and 2B compositions (`src/`), in parallel, both from this file · 3 renders, mastering, QA, README media (§9: recipe, measurements, what is left).

## 1. Truth sheet (only these on screen)

- `13` tracks · `53` lessons · `368` hands-on steps · `174` commands · `81` quizzes that explain why · `4` arcade games · `30` easter eggs · `v2.0.0`.
  Counted from `lessons/` on 2026-12-07 (368 `[[step]]`, 81 `kind = "quiz"`, 174 `[[cmd]]`); the app itself shows `174 commands`, `Track 3/13`, `course 9/53`, `(2/30)`, `4 mini-games`, `v2.0.0`.
- Mascot: **DHH**. Tagline, as the app prints it: `Learn Omarchy & the Linux CLI — with DHH`.
- Never: Oma, LEVEL, XP, achievements, trophies (all gone in 2.0). Every frame of every clip was scanned for them: none, see §8 for the three harmless look-alikes.
- Themes: say "Every Omarchy theme", no number. The wall shows the 24 stock themes of `/usr/share/omarchy/themes/`.
- End card may show `github.com/josephkim-arch/omalearn` and `Super + Space → omalearn` (README: the installer adds a launcher entry). Licence: MIT.
- Privacy: captures run as `learner` with HOME/XDG in `$C/st-*`; `capture.sh` refuses a `.raw` that names this user or host. The intro prints `hello, learner` and the lesson prints `4370` (programs in `/usr/bin` here): both fine.
- The app's own numbers that are **not** claims: `5-day streak` (seeded), `108 wpm` and scores (the bot's), `2 due`.

### Themes, dark to light (background luminance; `tools/theme-order.py`)

`ALL_THEMES` (24, wall order):
`vantablack, anduril-bluechip, last-horizon, ethereal, hackerman, matte-black, solitude, retro-82, tokyo-night, starship, catppuccin, kanagawa, miasma, lumon, jade-horse, ristretto, gruvbox, nord, everforest, catppuccin-latte, rose-pine, lupine, flexoki-light, white`

- Dark (19, luminance <= 0.035): the first 19. Light (5, >= 0.87): `catppuccin-latte, rose-pine, lupine, flexoki-light, white`.
- **Fast cuts use dark themes only** (flash safety: no dark↔light alternation faster than 3 Hz; the light five appear only inside the wall, as small tiles).
- `CASCADE` (most distinct accents first, for hard cuts on one layout):
  `tokyo-night, gruvbox, catppuccin, everforest, retro-82, hackerman, ristretto, nord, kanagawa, matte-black, lumon, ethereal, jade-horse, starship, miasma, anduril-bluechip`

## 2. Layout and pipeline

- Source in `video/`: `src/` (Remotion), `tools/`, `scenes/*.keys`, `notes/`, `audio/` (score script), `footage/raw/*.{raw,tim,meta,log}` (tracked captures).
- Derived in `$C = ${OMALEARN_VIDEO_CACHE:-~/.cache/omalearn-video}`: `omalearn` (capture binary, 2.0.0), `st-<scene>` (state dirs), `public/footage/*.json` + `public/footage/themes/<name>.json`, `public/fonts`, `out/` (stills), `renders/`, `audio/`, `score/venv`. Nothing derived in the Dropbox tree; no symlinks.
- `tools/setup.sh` — node_modules, fonts, capture binary.
- `tools/capture-all.sh [scene...]` — seeds (`seed-video.py`), records (`capture.sh`) and replays (`replay.mjs`) every scene, one after another. Scenes: `intro home lesson review cheats game-sprint game-blitz game-pipeline game-rogue eggs themes`.
  - `capture.sh`: tmux + `script` (bytes + timing), `env -i`, `USER=learner`, `OMALEARN_NO_AUDIO=1`, binary run by name from PATH (no path in `script`'s header), `TZ` set so the app's clock reads about 14:00 (DHH's greeting is a welcome line at any real hour). Scene helpers: `k t w scr has wf pick mark bail`. Scenes wait on the screen (`wf`), never on guessed sleeps; `pick` finds a shuffled quiz choice by its text; `bail` (exit 7) re-rolls a take (intro: until DHH's line is "I'm DHH…"; review: until the type card is first).
  - `seed-video.py out.json [mid|eggs|fresh]`: `rev` = the app's `currentRev` (**1**, not 2), step counts and card ids read from `lessons/`. `mid`: First Steps + Reading & Searching done (8 lessons, 54 steps, 12 cards, 2 due today). A launch changes nothing in `done`/`cards` (checked by diffing the saved file).
  - `replay.mjs SCENE [--from --to --theme --out]`: @xterm/headless at the recorded timestamps, sampled at 60 fps, deduped. Fixed in this wave: it now skips `script`'s header line, which the timing file does not count (before, every chunk was applied about 170 bytes late).
- `tools/events.mjs CLIP 're'…` (when text appears/disappears), `tools/frametext.mjs CLIP T` (the screen as text), `tools/boxes.mjs CLIP T ['re'…]` (ink bounds, every drawn box and regex matches as cell rects: use it for any new crop).
- `notes/cuts.json`: both cuts as data (shots, cameras, hits, headlines, cue sheets). `tools/cuts.mjs` checks it against the footage (every hit on its frame and inside the camera, no camera cutting a row in half, cues and hits agree) and prints the tables of §5/§6 (`--md A|B`, `--cues A|B`). Edit the JSON, re-run, paste.
- `tools/qa.py probe FILE SECONDS` / `sheets FILE A|B [DIR]`: the checks of §9 on an encoded MP4 (spec, faststart, loudness, true peak, black and silent gaps; contact sheets by frame index, the cut frames from `notes/cuts.json`).
- `tools/bot.py` plays the four games by reading the screen (blitz now parses `lessons/` with tomllib and matches across wrapped lines: 36 right, 0 wrong in a full round).

## 3. Grid, camera and units (both cuts)

- 120 BPM, 4/4. beat = 0.5 s = 30 frames; bar = 2.0 s = 120 frames; 16th = 0.125 s = 7.5 frames. Bar n starts at (n−1)·2 s. **No HEAD offset: cue time = film time.** A picture event with cue time t shows on frame `Math.round(t·60)`; every hit is a frame time except the 16ths at x.125 and x.375 (half a frame: picture 8 ms after the sound). Audio uses the cue times as written.
- Footage: 120x34 cells, `tokyo-night` (bg `#1a1b26`, accent `#7aa2f7`, green `#9ece6a`, red `#f7768e`, yellow `#e0af68`, magenta `#bb9af7`). Cell aspect `RATIO = 31/16` (h/w).
- `View {x, y, w}` (src/components/Terminal.tsx): `x` = left column, `y` = top row, `w` = columns across the window; rows shown = `w · (H/W) / RATIO`.
  - Standard window (cut A) `1560x820`, centred, 70 px down: rows = **0.2713·w** (w 120 → 32.6 rows; w 80 → 21.7; w 60 → 16.3).
  - X window (cut B) `1720x880`, centred, 78 px down (top edge at y 178, bottom margin 22): rows = **0.2641·w** (w 84 → 22.2 rows). The 178 px band above it holds one 92 px headline line.
  - Whole screen: omit `view` (`fitView` centres 120x34: `{x:-2.7, y:0, w:125.4}` in the standard window, `{x:-4.4, y:0, w:128.8}` in the X window).
  - Rects below are `(x, y, w, h)` in cells. A view that frames a rect of height h needs `w >= h / 0.271` (cut A) or `h / 0.264` (cut B).
- Shot rows in §5/§6: `from–to` film seconds · `clip` · `t0` (clip second shown at `from`) · `rate` (clip seconds per film second) · `view → view2` (eased over the shot). Clip time = `t0 + (film − from)·rate`. "hit" = a visual event that must land on that frame.

## 4. Verified event index (clip seconds) and landmark boxes

All clips: 120x34, `tokyo-night`, 60 fps sampling (frame times are k/60), in `$C/public/footage/<clip>.json`. Times are the first frame that shows the event (`tools/events.mjs`); rects are `(x, y, w, h)` in cells (`tools/boxes.mjs`). Every time used by a shot is re-checked by `tools/cuts.mjs`.

### `intro` (15.57 s, fresh learner, `--intro`)

| t | event |
|---|---|
| 0.067–1.533 | boot text (`omalearn 2.0.0: booting…`, `Loaded 13 tracks.`) |
| 1.6–3.0 | warp (braille star field), peak about 2.8 |
| 3.0–3.88 | logo decodes out of noise |
| **3.883** | **logo lock** |
| 4.183–4.65 | tagline types: `Learn Omarchy & the Linux CLI — with DHH` |
| 4.683 | `hello, learner  ·  53 hands-on lessons` and `v2.0.0` (bottom right) |
| 5.050 | `press any key`; glyph rain keeps moving around the logo until 7.7 |
| **7.717** | **Home** (first run): `First Steps · Track 1/13`, DHH says "I'm DHH. Welcome to Omarchy - the paved path out of the walled gardens." Fully drawn on its first frame; ambient frames at 9.42, 11.82, 12.67, 13.52, 15.42 |

- Logo screen (4.7–7.7): logo `(27,8,65,6)`, tagline `(40,15,40,1)`, greeting `(41,17,38,1)`, press any key `(53,19,13,1)`, `v2.0.0` `(113,33,6,1)`. Rain never enters x 26..96, rows 7..19.
- Home: logo `(27,3,65,6)`, tagline `(40,9,40,1)`, bubble `(7,11,28,6)`, DHH portrait x 7..34 rows 17–30, Main Menu `(38,14,74,17)`, key hint `(39,31,20,1)`; all ink `(7,3,105,29)`.

### `home` (20.01 s, `mid` seed: Track 3/13, `2 due`)

| t | event |
|---|---|
| 0.067–7.3 | Home; DHH: "No bloat, no ceremony - just you, the smallest Lego blocks, and a fast shell."; the menu cursor roams 3.6–6.4; `2 due` at `(105,21)` |
| 7.317 | Learning Path opens on `Tracks › Pipes & Redirection` |
| 10.683, 11.033, 11.367, 11.717, 12.067, 12.417, 12.750, 13.100, 13.450, 13.800 | cursor to Text Surgery, Permissions, Processes, Packages, Services & Logs, Disks, the omarchy Command, Hyprland, Git, Power-User Shell |
| 15.05–16.87 | back up to First Steps |
| 18.033 | into the lesson list of First Steps; cursor down at 19.0, 19.5, 20.0 |

- Learning Path: header row 6, Tracks box `(1,7,46,20)`, lessons box `(49,7,70,20)`, footer row 27; all ink `(1,6,118,22)`.

### `lesson` (63.29 s, `pipes-01-pipe`, five steps)

Stage: columns 20..99. Header row 3, progress rail row 4, question box from row 5, shell key row 32, footer row 33. Confetti reaches x 4..114.

| t | event | where |
|---|---|---|
| 1.617 | step 1 opens: question `(20,5,80,6)`, PRACTICE SHELL `(20,12,80,13)` | |
| 4.100 | typing `ls /usr/` | input row 18 |
| **5.183**–6.683 | **Tab candidates** `bin/  include/  lib/ …` | row 17, x 22..94 |
| 8.317 | `ls /usr/bin \| wc -l` complete | |
| **8.833** | **success 1**: `4370`, `✓ check passed`; shell grows to `(20,12,80,17)`; sweep on row 28 8.90–9.23; confetti until about 10.0 | |
| 11.883 | step 2: question `(20,5,80,7)`, shell `(20,13,80,15)` | |
| **15.450** | **diagnostic** after `ls -S logs`: "Output didn't match yet — check your command, arguments, or flags." | row 23 |
| **17.917** | **hint** (alt+h): "ls -S sorts by size, biggest first. Pipe it into head."; shell `(20,13,80,17)` | row 25 |
| 22.750 | success 2 (`ls -S logs \| head -n 3`) | |
| 25.800 | step 3, quiz: question `(20,5,80,3)`, answers `(20,9,80,13)`, footer row 24 | |
| **28.433** | **wrong pick, why**: "✗ The pipe sends grep's output into wc -l, not the screen, so only wc prints. Pick again." | rows 16–17 |
| 31.717 | right pick (sweep 31.77) | |
| 34.783 | step 4: question `(20,5,80,4)`, shell `(20,10,80,20)` | |
| 37.05–38.9 | `cut -d' ' -f1 access.log` typed (Tab completes `access.log`) | |
| 39.533 | diagnostic (first stage only) | |
| **41.583**–44.000 | **reverse search**: `(reverse-i-search)'cut': cut -d' ' -f1 access.log`; `cut` typed by 42.33; the footer shows the search keys | row 21, x 23..70 |
| 44.0–47.2 | ` \| sort \| uniq -c \| sort -rn` typed | |
| **47.750** | **success 4 (hero)**: three counted lines, `✓ check passed`; shell `(20,10,80,22)`; sweep 47.82; confetti gone by 48.8 | command row 18, output rows 19–21 |
| 51.000 | step 5; 56.617 success 5 | |
| 59.483 | Done screen `(20,3,80,28)` | |
| **59.783**–61.900 | **LESSON COMPLETE** banner (block letters, rows 10–21); rockets rise in the margins from 60.28; **bursts from 61.17**, peak 61.8, gone by 63.3 | |
| 61.900 | settled: `✓ Lesson complete`, `course 9/53`, `5-day streak`, DHH: "Lesson done. Another piece of the machine truly yours." | |

### `review` (22.86 s, two due cards)

Card columns 35..114; header row 3, rail row 4, question `(35,5,80,4)`, answer box `(35,10,80,9)` growing to 11 rows, footer row 23. DHH bubble `(5,5,28,5)`, portrait x 7..31 rows 10–23. Nothing below row 24.

| t | event |
|---|---|
| 3.483 | card 1 (TYPE, answer `tldr tar`), `Box 1/6 · 1d` |
| **7.267** | **near miss** after `tldr tra`: "󰌶 Close — check spelling and try once more." `(41,14,41,1)` |
| **11.233** | **`✓ Correct on 2nd try · Box 1 → 2 · next review in 3 days`** `(41,14,54,1)`; sweep 11.30–11.63 |
| 14.700 | card 2 (QUIZ) |
| 17.383 | right: Box 2 → 3 (sweep 17.45) |
| 20.850 | Review done, `2 of 2 right` |

### `cheats` (17.28 s)

Search box `(1,2,118,3)`, Commands `(1,5,69,27)`, Details `(71,5,48,27)`; all ink `(1,1,118,32)`.

| t | event |
|---|---|
| 1.6 | cheat sheet opens, `174 of 174` |
| 4.033–4.283 | `grep` typed → `7 of 174` |
| 6.083, 6.833, 7.583 | selection to `grep -r`, `grep -E -o`, `pgrep` |
| 9.600–9.817 | `hypr` → `11 of 174` |
| 14.483–14.817 | `theme` → `5 of 174` |

### Games (each: arcade menu 1.4, title 3.10–4.97, countdown, play from 7.25–7.28)

| clip | length | events | content |
|---|---|---|---|
| `game-sprint` | 30.37 | a command completed at 9.600, 11.050, **13.000** (`cd ~/projects/site`), 14.833, 17.383, 18.417, 20.867, 23.467; about 108 wpm | x 20..98, rows 7–20; title and score row 0 |
| `game-blitz` | 30.83 | right answer at 7.967, 9.300, 10.783, 12.100, 13.533, **14.933** (combo x3), **16.250**, 17.683, 19.000, 20.417, 21.717, 23.033, 24.450, 25.983, 27.317, 28.667; none wrong | question `(22,8,76,4)`, choices rows 14–17, stats row 22, timer row 6 |
| `game-pipeline` | 36.16 | rounds solved at 10.267, **17.583** (`✓ clean solve in 5s +1240`), 23.000, 27.267, 31.517; results 33.133 (`ALL PIPES CONNECTED`, 5 of 5) | x 12..110, rows 4–26 |
| `game-rogue` | 40.85 | 50 °C at 12.35, 60 °C and sort by %CPU at 15.5; TERM at **15.800** (busy-beaver), **17.000** (thumbnailer), 19.133, 23.467, 28.833, 34.900, 38.150 | heat bar row 3, table rows 5–17, status rows 26–27 |

### `eggs` (34.89 s; question `(20,5,80,6)`, shell `(20,12,80,19)`)

| t | event |
|---|---|
| **4.000**–8.917 | **`sl`**, no "found" toast (seeded as found): the `omalearn` locomotive pulls DHH right to left; its nose is at x 86 (4.8), 76 (5.2), 67 (5.6), 57 (6.0), 47 (6.4), 37 (6.8), 28 (7.2); train rows 13–25 |
| 10.817–15.100 | `cmatrix` with the toast `easter egg found (2/30)` `(73,13,46,4)` until 13.8 |
| 17.100–21.900 | `fireworks` with the toast `(3/30)` until 20.1 |
| **23.767**–28.050 | `cmatrix`, clean |
| **30.100**–34.900 | `fireworks`, clean; densest 31.9–34.0 |

### `themes/<name>` (24 clips, one frame each)

The `mid` Home in every stock theme, taken 2.7 s after the theme file changed in one live session (marks in `footage/raw/themes.log`); `theme-order.py --verify` checked background, foreground and at least 20 accent cells per theme. DHH: "Opinionated defaults, plain text, full sovereignty. Let's master this shell."

## 5. Cut A: GitHub, 56 s, 28 bars (`IntroGitHub`)

Source of truth: `notes/cuts.json` → `A` (`node tools/cuts.mjs` re-checks it; `--md A`, `--cues A` print the tables below).

| bars | film s | section | picture | music |
|---|---|---|---|---|
| 1 | 0–2 | PROMPT | a prompt, `omalearn` typed | near-silence, key clicks, reverse swell, 120 ms gap before 2.0 |
| 2–3 | 2–6 | BOOT / WARP / DECODE | the app's real intro, 1:1 | enter impact, 16th boot pulse, warp whoosh peaking 4.9, glitch decode |
| 4 | 6–8 | LOGO LOCK | logo, tagline, greeting | braam Dm + sub boom on 6.0, airy pad |
| 5–6 | 8–12 | MEET DHH / TRACKS | Home, then the 13 tracks | warm motif from 8.0, track ticks on 8ths, fill from 11.0 |
| 7–12 | 12–24 | LEARN BY DOING | one lesson, five beats of it | drop on 12.0: four-on-the-floor, sub, 16th arp |
| 13 | 24–26 | LESSON COMPLETE | banner and fireworks | crash + rise on 24.0, fireworks pops from 25.0 |
| 14–15 | 26–30 | KEEP IT | review, cheat sheet | half-time breather: drums thin, motif returns |
| 16–19 | 30–38 | PLAY | four games, a bar each | energy up: backbeat, brighter lead, a hit on each switch |
| 20–21 | 38–42 | EASTER EGGS | sl, cmatrix, fireworks | synth train whistle, rain shimmer, two pops |
| 22–25 | 42–50 | YOUR THEME | cascade, wall, collapse | the peak: a tick per theme, riser 46.5–48, hit 48.0, collapse, true silence 49.6–50.0 |
| 26–28 | 50–56 | FINALE | logo slam, end card | the biggest hit on 50.0, bright resolution, tail to silence |

| # | film s | frames | clip | t0 | rate | view → view2 (move) | what, **hits** |
|---|---|---|---|---|---|---|---|
| A01 | 0–2 | 0–120 | prompt | — | — | — | black; `~ $ ▌` prompt, `omalearn` typed on the key cues, Enter on 2.0. |
| A02 | 2–8 | 120–480 | `intro` | -0.112 | 1 | fit (full→std 6.6–7.8) | boot text, warp, decode, logo lock, tagline, greeting, press any key. **2.183** boot, **3.7** warp, **5.117** decode, **6** logo_lock, **6.767** tagline, **6.8** greeting, **7.167** any_key |
| A03 | 8–10 | 480–600 | `intro` | 7.722 | 1 | fit → {x:3, y:10, w:82} (8.5–9.8) | Home lands (first run): logo, DHH and his line, Main Menu; push in on DHH. **8** meet_dhh |
| A04 | 10–12 | 600–720 | `home` | 10.341 | 1.385 | {x:0, y:0.7, w:120} | Learning Path: the cursor runs down the 13 tracks, one per 8th note. **10.25** track_ticks, **10.5** track_ticks, **10.75** track_ticks, **11** track_ticks, **11.25** track_ticks, **11.5** track_ticks, **11.75** track_ticks |
| A05 | 12–14 | 720–840 | `lesson` | 4.188 | 1 | {x:2.5, y:2.9, w:115} → {x:18, y:2.6, w:84} (12.2–13.6) | step 1: `ls /usr/` typed, Tab lists the candidates. **13** tab |
| A06 | 14–16 | 840–960 | `lesson` | 7.838 | 1 | {x:18, y:2.6, w:84} → {x:2.5, y:2.9, w:115} (14.4–15) | `ls /usr/bin \| wc -l` runs: 4370, check passed, sweep and confetti. **15** sparkles |
| A07 | 16–18 | 960–1080 | `lesson` | 14.222 | 2.467 | {x:18, y:12, w:84} | step 2: a wrong try gets a diagnostic, then alt+h opens the hint. **16.5** diag, **17.5** hint |
| A08 | 18–20 | 1080–1200 | `lesson` | 27.938 | 1 | {x:18, y:2.6, w:84} | quiz: a wrong pick and why it is wrong. **18.5** why |
| A09 | 20–21 | 1200–1260 | `lesson` | 41.588 | 2.417 | {x:15.5, y:9.9, w:89} | step 4: Ctrl+R reverse search finds the earlier `cut` command. **20** rsearch |
| A10 | 21–22 | 1260–1320 | `lesson` | 44.005 | 3.75 | {x:15.5, y:9.9, w:89} | the rest of the pipeline typed at 3.75x (same camera: one continuous take with A09 and A11). **21** type_warp |
| A11 | 22–24 | 1320–1440 | `lesson` | 47.755 | 1 | {x:15.5, y:9.9, w:89} → {x:2.5, y:2.9, w:115} (22–22.7) | hero success: `cut \| sort \| uniq -c \| sort -rn`, counts, check passed, sweep, confetti. **22** sparkles |
| A12 | 24–26 | 1440–1560 | `lesson` | 59.788 | 1.384 | fit | LESSON COMPLETE banner, rockets, fireworks in the margins. **24** lesson_complete, **24.367** rockets, **25** fireworks |
| A13 | 26–27 | 1560–1620 | `review` | 6.772 | 1 | {x:33, y:2.6, w:84} | review, type card: `tldr tra` is a near miss, one more try. **26.5** near_miss |
| A14 | 27–28 | 1620–1680 | `review` | 10.738 | 1 | {x:33, y:2.6, w:84} | retyped right: the card moves up a Leitner box. **27.5** box_up |
| A15 | 28–30 | 1680–1800 | `cheats` | 3.013 | 2.05 | fit | cheat sheet: `grep` narrows 174 commands to 7, selection walks down. **28.5** search, **29.5** search_moves, **29.867** search_moves |
| A16 | 30–32 | 1800–1920 | `game-sprint` | 12.005 | 1 | {x:13.5, y:1.5, w:92} | Command Sprint: a command typed, the next one slides up. **30** play, **31** game_hits |
| A17 | 32–34 | 1920–2040 | `game-blitz` | 14.28 | 1.317 | {x:16, y:2.5, w:88} | Man Page Blitz: two right answers, combo x3. **32** game_switches, **32.5** game_hits, **33.5** game_hits |
| A18 | 34–36 | 2040–2160 | `game-pipeline` | 16.588 | 1 | {x:8, y:1.4, w:104} | Pipeline Puzzle: the last stage drops in, clean solve. **34** game_switches, **35** game_hits |
| A19 | 36–38 | 2160–2280 | `game-rogue` | 15.205 | 1.2 | {x:9, y:1.9, w:100} | Runaway Processes: TERM to busy-beaver, then to thumbnailer. **36** game_switches, **36.5** game_hits, **37.5** game_hits |
| A20 | 38–40 | 2280–2400 | `eggs` | 4.005 | 1.6 | {x:18, y:11.2, w:84} | `sl`: the omalearn train, DHH aboard, crosses the practice shell. **38** sl |
| A21 | 40–41 | 2400–2460 | `eggs` | 24.6 | 1 | {x:18, y:11.2, w:84} | `cmatrix`: digital rain in the shell. **40** matrix |
| A22 | 41–42 | 2460–2520 | `eggs` | 32 | 1 | {x:18, y:11.2, w:84} | `fireworks` in the shell. **41** egg_pops, **41.5** egg_pops |
| A23 | 42–46.5 | 2520–2790 | cascade | — | — | — | the same Home screen, hard cuts through 16 dark themes: 4 on beats, 8 on half-beats, 4 on 16ths. 42 tokyo-night, 42.5 gruvbox, 43 catppuccin, 43.5 everforest, 44 retro-82, 44.25 hackerman, 44.5 ristretto, 44.75 nord, 45 kanagawa, 45.25 matte-black, 45.5 lumon, 45.75 ethereal, 46 jade-horse, 46.125 starship, 46.25 miasma, 46.375 anduril-bluechip |
| A24 | 46.5–50 | 2790–3000 | wall | — | — | — | wall of all 24 themes (6x4, dark to light) builds 46.5–47.9, headline hit 48.0, collapse 49.2–49.6, black and silence 49.6–50.0. **46.5** wall, **48** wall_hit, **49.2** collapse, **49.6** silence |
| A25 | 50–56 | 3000–3360 | `intro` | 3.888 | 1 | {x:26, y:7.3, w:67} in 1600x410 | logo slam (real logo + tagline, transparent bg), then the end card. **50** final_hit, **50.767** final_tagline, **52** cta, **55.2** fade |

| film s | headline | subline / placement |
|---|---|---|
| 8.15–9.85 | Meet DHH. | Your guide to Omarchy and the Linux command line. |
| 10.1–11.85 | 13 tracks. 53 lessons. | From ls to systemctl, hyprctl and git. |
| 12.1–13.85 | Learn by doing. | Type real commands. Tab completes them. |
| 14.1–15.85 | A real shell. | In a sandbox you can't break. |
| 16.1–17.85 | Stuck? Get a nudge. | Feedback first. Then a hint. No spoilers. |
| 18.1–19.85 | 81 quizzes that explain why. | Wrong answers teach too. |
| 20.1–21.85 | Tab. History. Ctrl+R. | It behaves like your shell. |
| 22.1–23.85 | 368 hands-on steps. | One small win at a time. |
| 26.1–27.85 | Spaced repetition. | Typos get a second try. Right answers move up a box. |
| 28.1–29.85 | 174 commands. One search. |  |
| 30.1–31.85 | 4 arcade games. | Command Sprint |
| 32.1–33.85 | 4 arcade games. (stays) | Man Page Blitz |
| 34.1–35.85 | 4 arcade games. (stays) | Pipeline Puzzle |
| 36.1–37.85 | 4 arcade games. (stays) | Runaway Processes |
| 38.1–41.85 | 30 easter eggs. | Go on. Type sl. |
| 42.1–46.4 | It follows your theme. | Switch Omarchy's theme and omalearn switches with it. |
| 48–49.2 | Every Omarchy theme. | centre, over the wall, 120 px, gradient |

Shot notes:

- **A01 prompt** (motion design, not app footage): black, a mono prompt `~ $ ` with a block cursor centred at 46 px cell width; one letter of `omalearn` per `keys` cue; Enter on 2.0 cuts straight to A02 (no fade). Visible from frame 0 (cursor already on).
- **A02 intro**: film second = clip second + 2.112, 1:1, nothing skipped (the first 0.18 s after Enter is the empty screen: real launch latency). Full-bleed 1920x1080 without chrome until 6.6, then the frame eases into the standard window by 7.8 (the old `IntroScene` pull). `Flash` and camera shake on 6.0 only.
- **A03**: starts on the first Home frame exactly on the downbeat. `view2` crops the Main Menu's right side on purpose: the move is toward DHH and his line.
- **A04**: rate 1.385 puts the seven cursor moves on the 8th notes 10.25…11.75 (each within half a frame).
- **A05–A11** are one lesson; A09, A10 and A11 share one camera and run on in the clip (41.59 → 49.76), so they must read as one take with a speed ramp (2.42x, 3.75x, 1x).
- **A06, A11**: the pull-back ends as the success lands, so the confetti (wider than the card) plays over the whole stage.
- **A12**: rate 1.384 puts the rockets on 24.37 and the first firework bursts on 25.0. No headline: the screen says it.
- **A13/A14** jump-cut inside one card (the retyping is skipped); same camera.
- **A16–A19**: the game's name is the subline; the headline stays up across all four.
- **A20**: Enter was pressed at clip 4.0, so the shot opens on the empty shell and the train enters from the right at 38.2; at 1.6x its nose reaches x 28 by 40.0.
- **A23 cascade**: `themes/<name>` frame 0 in the standard window, whole screen, hard cuts at the listed times, backdrop glow in each theme's accent. Dark themes only; no `Flash`.
- **A24 wall**: 6x4 grid of `ThemeTile`s in `all_themes` order (dark → light, row by row), tile i pops at 46.5 + i·0.06 s (scale 0.8 → 1 in 0.18 s; last one lands 47.9). Headline on 48.0. 49.2–49.6 the tiles fall into the centre and fade; 49.6–50.0 is pure black (and digital silence).
- **A25 finale**: on 50.0 the real logo slams in: `Win` 1600x410, centred at y 390, `bg: null`, no border or shadow, `Flash`; clip time 3.888 + (film − 50), frozen at 5.0 (the tagline types 50.30–50.77; `press any key` is outside the view). End card below it, all centred:
  - 52.0 `github.com/josephkim-arch/omalearn` (mono, 54 px, ink)
  - 53.0 `Super + Space → omalearn` (30 px, dim)
  - 53.5 `13 tracks · 53 lessons · 368 steps · 174 commands · 4 games · 30 easter eggs` (28 px, dim)
  - 54.0 `Free and open source · MIT · v2.0.0` (26 px, dim)
  - fade to black 55.2–55.9; black to 56.0.

### Cue sheet A (film seconds = audio seconds; the score is exactly 56.000 s)

```python
CUES_GITHUB = {  # IntroGitHub, 56.0 s
    "keys": [0.4, 0.52, 0.63, 0.76, 0.88, 1.02, 1.14, 1.26],
    "pre_enter_gap": 1.88,
    "enter": 2,
    "boot": 2.183,
    "boot_end": 3.65,
    "warp": 3.7,
    "warp_peak": 4.9,
    "decode": 5.117,
    "logo_lock": 6,
    "tagline": 6.767,
    "greeting": 6.8,
    "any_key": 7.167,
    "meet_dhh": 8,
    "track_ticks": [10.25, 10.5, 10.75, 11, 11.25, 11.5, 11.75],
    "fill": 11,
    "drop": 12,
    "card_swooshes": [10, 14, 16, 18, 20, 26, 28],
    "tab": 13,
    "sparkles": [15, 22],
    "diag": 16.5,
    "hint": 17.5,
    "why": 18.5,
    "rsearch": 20,
    "type_warp": 21,
    "lesson_complete": 24,
    "rockets": 24.367,
    "fireworks": 25,
    "fireworks_end": 26,
    "near_miss": 26.5,
    "box_up": 27.5,
    "search": 28.5,
    "search_moves": [29.5, 29.867],
    "play": 30,
    "game_switches": [32, 34, 36],
    "game_hits": [31, 32.5, 33.5, 35, 36.5, 37.5],
    "sl": 38,
    "matrix": 40,
    "egg_pops": [41, 41.5],
    "themes": 42,
    "theme_beats": [42, 42.5, 43, 43.5],
    "theme_halves": [44, 44.25, 44.5, 44.75, 45, 45.25, 45.5, 45.75],
    "theme_16ths": [46, 46.125, 46.25, 46.375],
    "wall": 46.5,
    "wall_hit": 48,
    "collapse": 49.2,
    "silence": 49.6,
    "final_hit": 50,
    "final_tagline": 50.767,
    "cta": 52,
    "fade": 55.2,
    "end": 55.9,
}
```

| cue | sound |
|---|---|
| `keys`, `enter` | mechanical key clicks; Enter is a harder click plus an impact (sub drop + transient), after `pre_enter_gap` of near-silence |
| `boot`…`boot_end` | quiet 16th-note digital pulse (boot log) |
| `warp`, `warp_peak`, `decode` | rising whoosh with stereo spread; then bit-crushed chirps until the lock |
| `logo_lock` | braam (Dm), sub boom, bright transient; pad to 8.0 (`tagline` types 6.30–6.77: tiny ticks optional) |
| `meet_dhh` | DHH's motif: warm pluck, 4–6 notes, friendly; restated slow and wide after `final_hit` |
| `track_ticks` | one soft tonal tick per track, rising scale |
| `fill`, `drop` | drum fill into the main groove |
| `card_swooshes` | small reverse swoosh into the bar where a headline changes (besides the ones that already carry a hit) |
| `tab` | soft double click (completion) |
| `sparkles` | "step solved": bright rising 3-note chime, with the sweep |
| `diag` | low, soft two-note "not yet" (never a harsh buzzer) |
| `hint` | gentle upward blip |
| `why` | muted thud, then a small "aha" note |
| `rsearch`, `type_warp` | search blip; then a fast key roll and riser into the next `sparkles` |
| `lesson_complete`, `rockets`, `fireworks`…`fireworks_end` | crash + triumphant swell; rising whistles; pops and crackles |
| `near_miss`, `box_up` | soft "almost" blip; rising chime (lighter than `sparkles`) |
| `search`, `search_moves` | key clicks; list ticks |
| `play`, `game_switches`, `game_hits` | backbeat enters; hit + glitch swish per game; a small stinger per in-game score |
| `sl`, `matrix`, `egg_pops` | two-tone synth train whistle; digital-rain shimmer; firework pops |
| `themes`, `theme_beats`, `theme_halves`, `theme_16ths` | full energy; a short tonal stab per theme, cycling the scale |
| `wall`, `wall_hit` | riser 46.5 → 48.0; big stab on the headline |
| `collapse`, `silence` | reverse swell + downward pitch; digital zero 49.6–50.0 |
| `final_hit`, `final_tagline`, `cta` | the biggest hit: braam + sub + crash + bright resolution; soft tick roll while the tagline types; a clear single chime for the URL |
| `fade`, `end` | tail decays from 55.2, silent by 55.9, digital zero for the last 0.1 s |

## 6. Cut B: X, 32 s, 16 bars (`IntroX`)

Source of truth: `notes/cuts.json` → `B`. Built for a muted phone in a feed:

- **No fade-in, no black.** Frame 0 is the thumbnail: DHH on the left, the first headline line already readable (at least 80 % opacity by frame 3).
- **Muted-first**: every beat has one headline, one line, 92 px, at most 31 characters, in the 178 px band above the window. No sublines (the games use a chip on the window instead). The story reads from headlines alone.
- **Bigger picture**: the X window (1720x880) and cameras that frame the card, never the whole 120x34 screen, except where the whole screen is the point (Lesson Complete, themes). Cells are 19–24 px wide (cut A: 13–18).
- Cuts every 1–2 s, each on a beat; the hit inside a shot lands on a beat too.
- The end card holds the URL for 2.0 s before the fade.
- Flash safety as in cut A: dark themes only in the cascade (4 Hz, dark to dark), `Flash` only on 2.0 and 28.0.

| bars | film s | section | picture | music |
|---|---|---|---|---|
| 1 | 0–2 | HOOK | DHH + three lines | starts at full presence: a stab per line (0.0, 0.5, 1.0), riser from 1.0 |
| 2 | 2–4 | LOGO | logo lock, tagline | braam on 2.0, fill from 3.5 |
| 3–7 | 4–14 | LEARN | lesson beats | drop on 4.0, main groove |
| 8 | 14–16 | LESSON COMPLETE | banner, fireworks | crash + swell on 14.0, pops from 15.0 |
| 9 | 16–18 | KEEP IT | review, cheat sheet | one-bar breather |
| 10–11 | 18–22 | PLAY | four games, a beat pair each | energy up, a hit per switch |
| 12 | 22–24 | EASTER EGGS | sl, cmatrix, fireworks | whistle, shimmer, pop |
| 13–14 | 24–28 | YOUR THEME | cascade, wall, collapse | peak, tick per theme, riser, hit 27.0, silence 27.6–28.0 |
| 15–16 | 28–32 | FINALE | logo slam, CTA | the biggest hit on 28.0, resolution, tail |

| # | film s | frames | clip | t0 | rate | view → view2 (move) | what, **hits** |
|---|---|---|---|---|---|---|---|
| B01 | 0–2 | 0–120 | `intro` | 7.75 | 1 | {x:5, y:9, w:32} in 620x900 | frame 0 is already the picture: DHH (real Home, his line in the bubble) left, three headline lines right. **0** hook, **0.5** hook, **1** hook |
| B02 | 2–4 | 120–240 | `intro` | 3.888 | 1 | {x:19.5, y:3.2, w:80} | cut on the logo lock: logo, tagline types, greeting, v2.0.0. **2** logo_lock, **2.767** tagline, **2.8** greeting |
| B03 | 4–6 | 240–360 | `lesson` | 4.188 | 1 | {x:14.5, y:4.9, w:91} | step 1: `ls /usr/` typed, Tab lists the candidates. **4** drop, **5** tab |
| B04 | 6–8 | 360–480 | `lesson` | 7.838 | 1 | {x:14.5, y:4.9, w:91} | `ls /usr/bin \| wc -l` runs: 4370, check passed, sweep and confetti. **7** sparkles |
| B05 | 8–10 | 480–600 | `lesson` | 14.222 | 2.467 | {x:18, y:12, w:84} | a wrong try gets a diagnostic, then the hint. **8.5** diag, **9.5** hint |
| B06 | 10–12 | 600–720 | `lesson` | 27.938 | 1 | {x:18, y:2.9, w:84} | quiz: a wrong pick and why it is wrong. **10.5** why |
| B07 | 12–13 | 720–780 | `lesson` | 44.005 | 3.75 | {x:18, y:9.9, w:84} | the pipeline typed at 3.75x. **12** type_warp |
| B08 | 13–14 | 780–840 | `lesson` | 47.755 | 1 | {x:18, y:9.9, w:84} | hero success: counts, check passed, sweep. **13** sparkles |
| B09 | 14–16 | 840–960 | `lesson` | 59.788 | 1.384 | fit | LESSON COMPLETE banner, rockets, fireworks. **14** lesson_complete, **14.367** rockets, **15** fireworks |
| B10 | 16–17 | 960–1020 | `review` | 10.738 | 1 | {x:33, y:2.6, w:84} | review card answered: Box 1 → 2, next review in 3 days. **16.5** box_up |
| B11 | 17–18 | 1020–1080 | `cheats` | 3.013 | 2.05 | {x:-1, y:1, w:72} | cheat sheet: `grep` typed, 174 commands narrow to 7. **17.5** search |
| B12 | 18–19 | 1080–1140 | `game-sprint` | 12.505 | 1 | {x:19, y:3.1, w:82} | Command Sprint. **18** play, **18.5** game_hits |
| B13 | 19–20 | 1140–1200 | `game-blitz` | 14.438 | 1 | {x:20, y:3.6, w:80} | Man Page Blitz. **19** game_switches, **19.5** game_hits |
| B14 | 20–21 | 1200–1260 | `game-pipeline` | 17.088 | 1 | {x:7, y:3.3, w:90} | Pipeline Puzzle. **20** game_switches, **20.5** game_hits |
| B15 | 21–22 | 1260–1320 | `game-rogue` | 15.305 | 1 | {x:11, y:2.8, w:96} | Runaway Processes. **21** game_switches, **21.5** game_hits |
| B16 | 22–23 | 1320–1380 | `eggs` | 5.2 | 1.6 | {x:19, y:11, w:82} | `sl`: the omalearn train with DHH aboard. **22** sl |
| B17 | 23–23.5 | 1380–1410 | `eggs` | 24.6 | 1 | {x:19, y:11, w:82} | `cmatrix`. **23** matrix |
| B18 | 23.5–24 | 1410–1440 | `eggs` | 32.2 | 1 | {x:19, y:11, w:82} | `fireworks`. **23.5** egg_pops |
| B19 | 24–26 | 1440–1560 | cascade | — | — | — | Home, hard cuts through 8 dark themes on half-beats. 24 tokyo-night, 24.25 gruvbox, 24.5 catppuccin, 24.75 everforest, 25 retro-82, 25.25 hackerman, 25.5 ristretto, 25.75 nord |
| B20 | 26–28 | 1560–1680 | wall | — | — | — | wall of all 24 themes builds 26.0–27.0, headline hit 27.0, collapse 27.3–27.6, black and silence 27.6–28.0. **26** wall, **27** wall_hit, **27.3** collapse, **27.6** silence |
| B21 | 28–32 | 1680–1920 | `intro` | 3.888 | 1 | {x:26, y:7.3, w:67} in 1700x436 | logo slam, tagline, then the CTA end card. **28** final_hit, **28.767** final_tagline, **29.5** cta, **31.5** fade |

| film s | headline | subline / placement |
|---|---|---|
| 0–1.9 | Learn the Linux CLI. / By doing. / With DHH. | right half, three lines at 0.0, 0.5, 1.0 (third in the gradient), 104 px |
| 2.1–3.85 | The terminal tutor for Omarchy. |  |
| 4.1–5.85 | Learn by doing. |  |
| 6.1–7.85 | Real commands. Real shell. |  |
| 8.1–9.85 | Stuck? Get a hint. No spoilers. |  |
| 10.1–11.85 | Quizzes that explain why. |  |
| 12.1–13.85 | 368 hands-on steps. |  |
| 14.1–15.85 | 53 lessons. 13 tracks. |  |
| 16.1–16.95 | Spaced repetition. |  |
| 17.05–17.9 | 174 commands. One search. |  |
| 18.1–21.85 | 4 arcade games. | chip, lower left of the window, changes each second: Command Sprint, Man Page Blitz, Pipeline Puzzle, Runaway Processes |
| 22.1–23.85 | 30 easter eggs. Type sl. |  |
| 24.1–25.9 | It follows your theme. |  |
| 27–27.3 | Every Omarchy theme. | centre, over the wall, 130 px, gradient; fades in from 26.3 at 35 % so it reads muted, snaps to full on 27.0 |

Shot notes:

- **B01 hook**: left, the DHH panel: `Win` 620x900 at x 110, y 90, slight tilt, real footage (`intro` from 7.75: Home's DHH with his "I'm DHH…" line), visible from frame 0. Right column (x 800..1840), left-aligned, 104 px, weight 700: `Learn the Linux CLI.` (0.0), `By doing.` (0.5), `With DHH.` (1.0, gradient). Above them from frame 0 a mono chip `omalearn 2.0` (34 px, accent); under them from 1.4 `free · open source · for Omarchy` (34 px, dim).
- **B02**: cut on the lock (the clip is already locked on its first frame), `Flash` on 2.0. The view shows logo, tagline, greeting and `press any key` with rain around them.
- **B03/B04** share a camera on both boxes (question + shell); **B07/B08** share one on the shell and run on in the clip.
- **B11**: a detail of the cheat sheet: the search box and the top of the list (both run off the frame on purpose).
- **B12–B15**: one second each, the hit on the half; the game's name is a chip in the window's lower left corner (mono 30 px on a dim plate).
- **B19/B20**: as A23/A24 in the X window; tile i pops at 26.0 + i/24 s; the wall headline fades up to 35 % from 26.3 and snaps to full on 27.0.
- **B21 finale**: 28.0 logo slam (`Win` 1700x436, centred at y 330, `bg: null`, clip time 3.888 + (film − 28), frozen at 5.0; tagline complete 28.77). 29.5 `github.com/josephkim-arch/omalearn` (mono, 64 px). 30.2 `Free · open source · v2.0.0` (36 px, dim). Hold; fade 31.5–31.9; black to 32.0.

### Cue sheet B (the score is exactly 32.000 s)

```python
CUES_X = {  # IntroX, 32.0 s
    "hook": [0, 0.5, 1],
    "hook_riser": 1,
    "logo_lock": 2,
    "tagline": 2.767,
    "greeting": 2.8,
    "fill": 3.5,
    "drop": 4,
    "tab": 5,
    "sparkles": [7, 13],
    "diag": 8.5,
    "hint": 9.5,
    "why": 10.5,
    "type_warp": 12,
    "lesson_complete": 14,
    "rockets": 14.367,
    "fireworks": 15,
    "fireworks_end": 16,
    "box_up": 16.5,
    "search": 17.5,
    "play": 18,
    "game_switches": [19, 20, 21],
    "game_hits": [18.5, 19.5, 20.5, 21.5],
    "sl": 22,
    "matrix": 23,
    "egg_pops": [23.5],
    "themes": 24,
    "theme_halves": [24, 24.25, 24.5, 24.75, 25, 25.25, 25.5, 25.75],
    "wall": 26,
    "wall_hit": 27,
    "collapse": 27.3,
    "silence": 27.6,
    "final_hit": 28,
    "final_tagline": 28.767,
    "cta": 29.5,
    "fade": 31.5,
    "end": 31.9,
}
```

Same cue names mean the same sounds as in cut A. Differences: `hook` is three stabs (the third the brightest) with a riser from `hook_riser` into the lock, and the piece starts at full presence (no drone intro, first transient within 20 ms). Cut B has no `enter`, `boot`, `warp`, `near_miss` or `track_ticks`.

### Both scores

- 48 kHz stereo, −14 LUFS integrated (±1), true peak ≤ −1.0 dBTP, deterministic, onsets within ±10 ms of the cue. Key and palette as before (D minor body, bright resolution on the final hit), DHH's motif instead of the old mascot's.
- Out: `$C/audio/score-github.wav` (56.000 s) and `$C/audio/score-x.wav` (32.000 s), plus stems. One script, `--cut github|x`; cue times from `notes/cuts.json` (or these dicts verbatim).
- Cut B is not cut A shortened: 16 bars with its own form, but the same themes, groove and sounds.

## 7. README media plan (`tools/readme-media.sh`, after the renders)

Stills are `ReadmeShot` props. `FULL` = `width 1840, height 1079` (the whole 120x34 screen); `CROP` = `width 1300, height 755` (same 0.271 rows per column as the standard window, so cut A's views fit).

| file | clip | t | view | size | shows |
|---|---|---|---|---|---|
| `home.webp` | `themes/tokyo-night` | 0 | — | FULL | Home: logo, DHH, Main Menu, `2 due`, `174 commands` |
| `lesson.webp` | `lesson` | 49.2 | — | FULL | hero step solved: the pipeline, its counts, `✓ check passed`, DHH's explanation |
| `tracks.webp` (new, replaces `trophies.webp`) | `home` | 8.6 | — | FULL | Learning Path: 13 tracks, the lessons of Pipes & Redirection |
| `review.webp` (new) | `review` | 12.6 | `{x:3, y:-3, w:118}` | FULL | review card, `Box 1 → 2 · next review in 3 days`, DHH |
| `sprint.webp` | `game-sprint` | 12.6 | `{x:13.5, y:1.5, w:92}` | CROP | Command Sprint |
| `blitz.webp` | `game-blitz` | 15.0 | `{x:16, y:2.5, w:88}` | CROP | Man Page Blitz, combo x3 |
| `pipeline.webp` | `game-pipeline` | 17.7 | `{x:8, y:1.4, w:104}` | CROP | Pipeline Puzzle, clean solve |
| `rogue.webp` | `game-rogue` | 16.0 | `{x:9, y:1.9, w:100}` | CROP | Runaway Processes |
| `sl.webp` | `eggs` | 6.2 | `{x:18, y:11.2, w:84}` | CROP | the `sl` train with DHH |
| `themes.webp` | `ReadmeThemes` | — | — | 1840x756 | the wall of 24 themes (`ALL_THEMES`) |

`demo.webp`: cut from `$C/renders/omalearn-v2-github.mp4` (film seconds, no offset), 16 fps, 880 px wide, about 17.6 s (277 frames, 3.24 MB). The frames go through `format=bgra`: the film is BT.709 and WebP is BT.601, so without it the colours shift a few levels.

| segment | what |
|---|---|
| 5.10–7.00 | decode → logo lock, tagline |
| 8.15–9.85 | Meet DHH |
| 12.15–13.85 | Tab completion |
| 14.15–15.85 | first success |
| 18.15–19.85 | quiz that explains why |
| 24.00–25.90 | Lesson Complete |
| 34.15–35.85 | Pipeline Puzzle |
| 38.15–39.85 | sl |
| 44.00–46.40 | theme cascade |
| 47.90–49.10 | theme wall |

`readme-media.sh` has exactly these shots and segments, and the root `README.md` embeds every file it writes (`tracks` and `review` side by side under "Learn by doing"); `trophies.webp` is deleted. Keep the three in step: a shot added here needs an `<img>` there.

## 8. State and notes for wave 2

- Done in wave 1 (2026-12-07): all 11 scenes + 24 theme frames captured from the 2.0.0 binary and verified (events above, `cuts.mjs` 0 problems, `theme-order.py --verify` all ok, raw files scanned: no user name, host name or home path). Nothing rendered, nothing committed.
- **2B (compositions)**: add `IntroGitHub` (3360 frames) and `IntroX` (1920 frames) to `src/Root.tsx`; read shots, cards and theme times from `notes/cuts.json` (or copy them: then `cuts.mjs` stays the check). Keep `ReadmeShot`, `ReadmeThemes` and the `ALL_THEMES` export (the README script needs them); `ALL_THEMES` must equal `all_themes` here. The old `Intro` (72 s, `HEAD = 6`, Oma, trophies, level-up) can go: its `oma`, `trophies` and old game clips no longer exist. There is no `HEAD` any more: cue time = film time.
- `Terminal` already draws heavy box glyphs (`┏━┓`) as geometry and accepts views past the grid (negative x or y just show background).
- `Std` eases `view → view2` over the whole shot; shots with `move` need the ease limited to those film seconds. `A02` and the finales use `Win` directly.
- Frame lookup is "last frame at or before t" and frame times are k/60: the `t0`s here sit 5 ms after the frame they need, so a hit never falls one frame late. Don't round them.
- What is real and what is not: every terminal pixel is replayed capture. Motion design is limited to the prompt (A01), headlines, the hook's type, the wall layout and the end cards.
- **2A (score)**: §5/§6 cue sheets. `audio/render_score.py` is the 72 s score of the old film (its `CUES`, `HEAD` and the `meet_oma`, `level_up`, `unlock` cues are obsolete). `notes/score-brief.md` and `notes/score.md` are that film's brief and notes: keep their engineering bar (measurements, DSP quality), ignore their cue sheet and mascot.
- The app seeds its effects from the clock, so quiz order, review order and DHH's lines differ per run: the scenes read the screen and re-roll (`bail`) until the take matches. A recapture reproduces the same events but not the same timestamps: re-run `tools/events.mjs` and `cuts.mjs` after any recapture.
- Banned-term scan of all 35 clips, every frame (`XP`, `Oma`, `LEVEL`, `achiev`, `troph`): clean. Look-alikes, all fine: the intro's boot joke `[ WARN ] Coffee level low, continuing anyway.` (clip 0.73–1.40), the tagline typing passing through `Learn Oma▌` for one frame on its way to `Omarchy` (4.12), and a Pipeline Puzzle goal about log `level`s (24.6–27.3, in no shot).
- `$C/public/footage/preview.json` (and the git-ignored `footage/raw/preview.*`) is 1.x footage with XP and trophies on screen: never use it.
- `rev` in `progress.json` is 1 (`currentRev` in `internal/progress/progress.go`), not 2.
- The games still show `combo` and a streak flame, and Home shows `2 due`: real 2.0 UI, fine on screen. Scores, wpm and the 5-day streak are the bot's and the seed's: never quote them in a headline.
- Removed: `scenes/trophies.keys`, `footage/raw/trophies.*`, `tools/recapture-home.sh` (replaced by `capture-all.sh`).
- Fixed in wave 3: `video/omalearn-intro.mp4` (the old 72 s film, 98 MB, git-ignored) is gone from the Dropbox tree (the same bytes are `$C/renders/omalearn-intro-72s.mp4`), and the root `AGENTS.md` describes the 2.0 pipeline.

## 9. Render, mastering and QA (wave 3, done 2026-12-07)

Recipe, from `video/` (`C` as in §2; Remotion 4.0.548, ffmpeg n9.1, x264 core 165):

```sh
B=$C/out/wave3/bundle; R=$C/renders
npx remotion bundle src/index.ts --out-dir=$B   # never the default ./build: that is inside the Dropbox tree
for c in IntroGitHub:github IntroX:x; do
  npx remotion render $B ${c%:*} $R/omalearn-v2-${c#*:}-silent.mp4 \
    --crf=14 --concurrency=8 --color-space=bt709 --image-format=png
done
for c in github:56 x:32; do
  ffmpeg -i $R/omalearn-v2-${c%:*}-silent.mp4 -i $C/audio/score-${c%:*}.wav -map 0:v:0 -map 1:a:0 \
    -c:v libx264 -preset slow -crf 16 -profile:v high -level:v 4.2 -refs 4 -pix_fmt yuv420p \
    -colorspace bt709 -color_primaries bt709 -color_trc bt709 -color_range tv \
    -af volume=-0.5dB -c:a aac -b:a 320k -ar 48000 -ac 2 -movflags +faststart -t ${c#*:} \
    $R/omalearn-v2-${c%:*}.mp4
done
python3 tools/qa.py probe $R/omalearn-v2-github.mp4 56 && python3 tools/qa.py sheets $R/omalearn-v2-github.mp4 A $C/out/wave3
python3 tools/qa.py probe $R/omalearn-v2-x.mp4 32 && python3 tools/qa.py sheets $R/omalearn-v2-x.mp4 B $C/out/wave3
bash tools/readme-media.sh
```

Render times here: 6 min 41 s (A) and 3 min 45 s (B); each encode about a minute.

Why the flags that are not obvious:

- `--color-space=bt709 --image-format=png`: Remotion 4 defaults to JPEG frames and BT.601 full range (`yuvj420p`, `bt470bg`). ffmpeg's `-colorspace…` flags only tag, they do not convert, so without these the file would say BT.709 over BT.601 pixels. Checked on the shipped files against a PNG still of the same frame (A frame 2550, B frame 1860): 20 px block means differ by 1.3 levels on average and 4 (A) or 5 (B) at most, with no hue shift.
- `-level:v 4.2 -refs 4`: preset `slow` asks for 5 reference frames, which makes 1080p60 Level 5.0. Four keep it at 4.2 (phones, X).
- `volume=-0.5dB`: the WAVs peak at −1.4 / −1.3 dBTP, but AAC at 320k overshoots to −0.65 dBTP on both. −0.4 dB leaves cut A at −1.02; −0.5 dB gives −1.15 / −1.21.
- `-t`: pins the container to the film's length (AAC pads its last frame).
- `-crf 16`, no `-tune grain`: the backdrop glows carry grain, and with levels stretched to 0–14 % the final shows the same smooth gradients as its source: A's prompt (frame 60), A's end card (3250) and B's hook (0) against the crf 14 master, B's end card (1860) against a PNG still, and a cascade probe encoded the same way. No banding. SSIM against the master 0.9952 (A), 0.9959 (B).

Final files, `$C/renders/` and byte-identical copies in `~/Videos/`:

| | `omalearn-v2-github.mp4` | `omalearn-v2-x.mp4` |
|---|---|---|
| size | 62,594,015 bytes (62.6 MB) | 30,494,642 bytes (30.5 MB) |
| length | 56.000 s, 3360 frames | 32.000 s, 1920 frames |
| video | h264 High L4.2, 1920x1080, 60/1 fps, yuv420p, bt709 (space, transfer, primaries), tv range, 8.61 Mb/s | the same, 7.30 Mb/s |
| audio | AAC-LC, 48 kHz, stereo, 315 kb/s | the same |
| container | mp4, 8.94 Mb/s, `moov` before `mdat` | mp4, 7.62 Mb/s, `moov` before `mdat` |
| loudness (ebur128) | −14.6 LUFS integrated, LRA 4.5 LU | −14.6 LUFS, LRA 5.2 LU |
| true peak | −1.2 dBTP (loudnorm: −1.15) | −1.2 dBTP (loudnorm: −1.21) |
| black (`blackdetect=d=0.05:pix_th=0.02:pic_th=0.999`) | 49.600–50.000 s, 55.900 s–end | 27.600–28.000 s, 31.900 s–end |
| black (`blackdetect=d=0.05`, ffmpeg's default thresholds) | 49.567–50.000 s, 55.833 s–end | 27.567–28.000 s, 31.867 s–end |
| silence (−90 dB, 50 ms) | 1.928–1.994 (the gap before Enter), 49.617–49.996, 55.883–end | 27.623–27.996, 31.890–end |
| sha256, first 16 | `cfba297681c682df` | `f94b3fe1caff4abf` |

QA on the encoded files (all pass):

- Spec: the table above; video and audio both start at 0, lengths exact. The silent gap sits inside the black gap in both cuts, so picture and sound are in sync at the slam.
- Black: only the slam drop and the end of the fade, at the strict thresholds and at ffmpeg's defaults (which also count the last dim frames of the collapse and the fade). Cut A's prompt (0–2 s) registers as black at neither (prompt and glow from frame 0); cut B has no black at frame 0 (DHH and the first headline line at full strength).
- Seen, frame by index from the final MP4s: 44 section frames (A) and 35 (B), the last and first frame at all 24 (A) and 20 (B) cuts, and six frames at 1:1 (both end cards, the wall headline, a confetti frame, the X hook and a game chip; 21 are extracted). Every cut lands on its frame, every hit of §5/§6 is there, no clipped text, no bad crop, no compression artifacts on text or gradients. Sheets: `$C/out/wave3/sheet-{github,x}-{sections,cuts}-N.png`, frames in `frames-{github,x}/`.
- As rendered, small differences from the shot notes above (2B's choices, fine on screen): cut A's last end-card line is `Built for Omarchy · Free and open source · MIT · v2.0.0`; cut B's is `Free · open source · for Omarchy` with `v2.0.0` as a chip under the tagline; cut B's game chip sits on the window's top left corner, not the lower left. In both cuts the last cascade frame shrinks away under the first wall tiles (about 10 frames from the wall cue).
- `docs/media/` (regenerated, each one looked at): `home`, `lesson`, `tracks`, `review` 1840x1079 (76–108 KB), `sprint`, `blitz`, `pipeline`, `rogue`, `sl` 1300x755 (28–69 KB), `themes` 1840x756 (182 KB), `demo.webp` 880x496, 277 frames, 3.24 MB, both wordmark SVGs (unchanged). `trophies.webp` deleted.
- Hygiene: no `.mp4`, `build/`, `out/` or symlink in the tree outside `node_modules`; no user name, host name or home path in any tracked or new file under `video/`, `docs/` or in the MP4s' metadata; `go vet ./...` and `go test . ./internal/intro` pass.

Left for the release: upload `omalearn-v2-github.mp4` to the GitHub release `v2.0.0` (the README links `releases/download/v2.0.0/omalearn-v2-github.mp4`, dead until then); post `omalearn-v2-x.mp4` on X. In the cache and safe to delete: the silent masters are already gone; `$C/renders/omalearn-intro.mp4` (66 s, the v0.2.0 release asset) and `omalearn-intro-72s.mp4` are the old film, `$C/audio/score.wav` its score.
