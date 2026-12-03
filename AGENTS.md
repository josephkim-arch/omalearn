# omalearn — learn the Omarchy command line

Terminal tutor for the Omarchy (Arch + Hyprland) command line, beginner → intermediate. Go + Bubble Tea v2 (`charm.land/*`), lessons embedded from `lessons/`.

## Layout

- `main.go`: entry, flags (`--intro`, `--no-intro`, `--version`, `--check` lesson validator), embeds `lessons/`.
- `internal/lesson`: TOML schema, loader, validation. Format spec: `docs/LESSONS.md`.
- `internal/sandbox`: bubblewrap runner for practice steps (`Run`; `RunContext` for a cancellable run: ctrl+c → code 130; `RunLive` also streams complete output lines to a `Live` the UI polls on its spinner tick), check evaluation, host `explore` runner.
- `internal/progress`: XP, streak, per-step completion, Leitner review cards, achievements (`Record(Event)`), ranks, arcade scores, eggs, daily challenge, settings → `$XDG_STATE_HOME/omalearn/progress.json` (default `~/.local/state/…`; with none there, `Load` reads the old `lil/progress.json` beside it, then under `$HOME/.local/state`, never writing it). Old files must keep loading: add fields, never rename.
- `internal/theme`: reads the live Omarchy palette `~/.local/state/omarchy/current/theme/colors.toml` (polled every 2 s; `OMALEARN_THEME` overrides the path). Use `Palette.Subtle()` for secondary text, not `Muted`.
- `internal/fx`: effects library (canvas, confetti, fireworks, big text, gradients, `Overlay`). No Bubble Tea.
- `internal/intro`: the opening sequence (a sub-model).
- `internal/mascot`: Oma (art, moods, speech bubbles, canned lines, tips). `internal/eggs`: practice-shell easter eggs.
- `internal/arcade`: the mini-games (each a sub-model with its own tick).
- `internal/ui`: the screens. `app.go` (App, routing, header/footer), `fxlayer.go` (the one App ticker, celebrations, toasts, overlay compositing), `home.go` (+ daily challenge), `lessonview.go` (+ mascot, combo, eggs, progress events), `review.go`, `cheats.go`, `arcadeview.go`, `trophies.go`, `options.go`.
- `docs/swarm/` (local only, git-ignored): archive of the multi-agent build (handoff, contract, board, briefs, worker notes). Finished; paths inside are historical.
- `video/`: the product intro video (Remotion + @xterm/headless; real app footage captured with `tools/capture.sh`, replayed by `tools/replay.mjs`). Plan and state: `video/notes/PLAN.md`. Derived data (capture binary, state dirs, score venv, `public/` fonts + footage JSON, stills, renders) lives in `~/.cache/omalearn-video` (`OMALEARN_VIDEO_CACHE`); `video/tools/setup.sh` rebuilds it; `video/tools/readme-media.sh` renders the README images into `docs/media/` (real footage, wordmark SVGs, `demo.webp` cut from the film). The one exception to the rule below: `video/node_modules` must sit beside `package.json`, so it stays here, marked Dropbox-ignored (`attr -s com.dropbox.ignored -V 1`). Go skips `video/` (no .go files).

## UI rules

- Every screen renders exactly `h` lines, none wider than `w`; 60×18 is the smallest supported size (smaller shows a resize note). `ui_test.go` checks every screen at several sizes, dark and light.
- Idle screens must not tick: the App's ~30 fps ticker runs only while something animates (`animating()`); sub-models (intro, egg animations, games, the sandbox spinner) tick only while active. Idle timers: the 2 s theme poll, plus one-shots that end on their own: the lesson mascot's 60 s sleep check and footer-note expiry (2.5 s per note).
- Key hints: `styles.keys`/`keysFit` (pairs joined by ` · `). Footers list only keys that work in the current state.
- `ctrl+c` quits from every screen; while a practice command runs it cancels that command instead. Below 60×18 keys (except `ctrl+c`) are dropped and a game's own messages are held, so it pauses.
- Colours come only from `theme.Palette`; must work on light themes. No emoji (Nerd Font glyphs are fine).
- `Settings.Effects=false` means no overlays and no animation; achievements become a footer note.

## Build / verify

- Go comes from mise (`omarchy-install-dev-env go`); use `mise exec go -- go …` if `go` isn't on PATH.
- After any change: `go vet ./... && go test ./...`. After any lesson or engine change also `go run . --check` (runs every `do` answer in a sandbox, every `explore` command on the host). Must end with `0 failure(s)`.
- UI check without touching real progress: run in tmux with `HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`, `XDG_CONFIG_HOME` and `XDG_DATA_HOME` all pointed into a scratch dir (HOME too: progress falls back to `$HOME/.local/state/lil`), then `tmux capture-pane -p` (`-e` for colours; Bubble Tea emits hard tabs, so expand them to the pane width). Tests set these themselves. `TestFrameContrastAllThemes` scans rendered frames on every installed theme (text 3:1, secondary 3.5:1).
- Install: `bash scripts/install.sh [--no-launcher]` (binary → `~/.local/bin/omalearn` or `$OMALEARN_BIN_DIR`, launcher via `omarchy-tui-install`). Go is the first of `go` on PATH, `$(mise where go)/bin/go`, `mise exec go -- go` whose `version` runs (the mise shim errors without a global version). Test it with HOME/XDG in scratch, `OMALEARN_BIN_DIR` in scratch and `--no-launcher`.

## Rules

- Source only in this Dropbox folder: build output goes to `~/.local/bin` or `~/.cache`, never here. No symlinks (Windows sync).
- Public repo (github.com/verified-human-42/omalearn, MIT). Commit as `verified-human-42 <263787421+verified-human-42@users.noreply.github.com>` (repo-local config). Never commit personal paths, host names or emails; raw captures keep a same-length header (`replay.mjs` slices by byte offset).
- Lesson facts must come from this machine's `--help`/`man`, not memory. `explore` commands must be read-only.
- Sandbox state lives in `~/.cache/omalearn/sandbox/<lesson-id>`; never point checks or setup outside the sandbox home.
