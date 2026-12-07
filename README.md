<div align="center">

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/media/wordmark-dark.svg">
  <img src="docs/media/wordmark-light.svg" width="600" alt="omalearn">
</picture>

### Learn Omarchy & the Linux CLI — with DHH.

A terminal tutor for [Omarchy](https://omarchy.org). Real commands in a safe sandbox,<br>
quizzes that explain why, an arcade, 8-bit chiptune sound effects, and DHH cheering you on.

<br>

<a href="https://github.com/josephkim-arch/omalearn/releases/download/v2.0.0/omalearn-v2-github.mp4"><img src="docs/media/demo.webp" width="880" alt="omalearn in motion: the boot sequence, DHH, a lesson, the arcade, easter eggs and live theme switching"></a>

<sub>Highlights. The full intro, with sound (56 s): <a href="https://github.com/josephkim-arch/omalearn/releases/download/v2.0.0/omalearn-v2-github.mp4">omalearn-v2-github.mp4</a></sub>

<br>

**13** tracks &nbsp;·&nbsp; **53** lessons &nbsp;·&nbsp; **368** hands-on steps &nbsp;·&nbsp; **174** commands &nbsp;·&nbsp; **4** arcade games &nbsp;·&nbsp; **30** easter eggs

<br>

</div>

Omarchy gives you a beautiful desktop and a terminal. omalearn teaches you what to type in it, from `ls` to `systemctl`, `hyprctl` and `git`, by having you type it. Every practice step runs your command for real, in a throwaway sandbox, and checks the result.

<p align="center">
  <img src="docs/media/home.webp" width="880" alt="The omalearn home screen with the OMALEARN logo, DHH, and the learning path">
</p>

## Install

**With Go:**

```sh
go install github.com/josephkim-arch/omalearn/v2@latest
```

**Or from source (with Omarchy app-launcher entry):**

```sh
git clone https://github.com/josephkim-arch/omalearn
cd omalearn
bash scripts/install.sh
```

Prebuilt Linux binaries (`amd64` / `arm64`) are also attached on [Releases](https://github.com/josephkim-arch/omalearn/releases/latest).

Then press <kbd>Super</kbd> <kbd>Space</kbd> and type **omalearn**, or run `omalearn` in a terminal.

The installer builds `~/.local/bin/omalearn` and adds an app-launcher entry (`--no-launcher` skips it). Practice steps need `bubblewrap` (`sudo pacman -S bubblewrap`), and building from source needs Go (`omarchy-install-dev-env go`).

## A tour

### Learn by doing

<p align="center">
  <img src="docs/media/lesson.webp" width="880" alt="An omalearn lesson with a practice step running commands in the safe sandbox shell">
</p>

Lessons open straight onto step 1 on a centred, compact stage (`<= 80×28`): a heavy **Question** box fixed above a light **Answer / Practice shell** box, with the progress rail directly above and DHH as an in-card chip. Each lesson mixes four hands-on step kinds: **explore** (read-only output from your own system), **practice** (type it in the sandbox; checks run after every command), **type the command**, and **quizzes** where all **81** quizzes explain both why the right answer works and why each wrong pick is wrong.

- **Real practice shell.** Mistake-free throwaway home with no network and no root. Supports **`Ctrl+R` reverse history search** (`ctrl+r` older, `enter` run, `esc` edit, `ctrl+g`/`ctrl+c` cancel), **sandboxed Tab completion** for both command names and file paths (press <kbd>Tab</kbd> again to list matches), `↑↓` history, <kbd>ctrl</kbd>+<kbd>l</kbd> to clear, and <kbd>alt</kbd>+<kbd>r</kbd> to reset the sandbox. The shell's keys stay on screen, right above the footer.
- **Spoiler-free diagnostics.** Exploring the sandbox (`ls`, `pwd`, `cat`) never counts as a miss, and failed checks explain what didn't match without giving away the answer.
- **On-demand Guide & 174-command search.** Press <kbd>alt</kbd>+<kbd>g</kbd> (<kbd>F6</kbd>) to open the lesson Guide (Briefing, Commands, Steps, Keys) inside the same card frame, or <kbd>alt</kbd>+<kbd>/</kbd> (<kbd>F7</kbd>) to search all **174** commands across the curriculum without leaving your step.
- **Spaced-repetition Review.** Top-anchored Leitner cards reschedule missed items in the same session, explain wrong quiz picks, give **one gentle retry** on near-miss spelling typos on type cards, and let you **Practice ahead** when you're caught up.
- **Daily challenge & Cheat Sheet.** A **daily challenge** picks one step you've learned each day. Press <kbd>/</kbd> on Home for the **Cheat Sheet**: exact command names rank first, <kbd>enter</kbd> jumps straight to the step that teaches that command, and <kbd>shift</kbd>+<kbd>enter</kbd> starts any lesson fresh.

<table>
  <tr>
    <td width="50%"><img src="docs/media/tracks.webp" alt="The Learning Path: the 13 tracks on the left, the four lessons of Pipes &amp; Redirection on the right"></td>
    <td width="50%"><img src="docs/media/review.webp" alt="A review card answered on the second try: Box 1 to 2, next review in 3 days, with DHH beside it"></td>
  </tr>
  <tr>
    <td><b>Learning Path</b><br><sub>13 tracks, 53 lessons. Pick up where you left off, or start any lesson fresh.</sub></td>
    <td><b>Review</b><br><sub>A typo gets one more try. A right answer moves the card up a Leitner box.</sub></td>
  </tr>
</table>

<details>
<summary><b>The 13 tracks</b></summary>
<br>

| Track | | Lessons |
|---|---|:-:|
| First Steps | Move around the filesystem and manage files. | 4 |
| Reading & Searching | View files and find what you need with grep and find. | 4 |
| Pipes & Redirection | Chain small tools into powerful one-liners. | 4 |
| Text Surgery | Edit and reshape text streams with sed, awk and tr. | 4 |
| Permissions & Users | Who can read, write and run what, and when to sudo. | 4 |
| Processes & Jobs | See what is running and stop what shouldn't be. | 4 |
| Packages | Install, update and remove software with pacman and yay. | 4 |
| Services & Logs | Control services with systemctl and read logs with journalctl. | 4 |
| Disks, Network & Hardware | Check space, mounts, interfaces, ports and hardware. | 4 |
| The omarchy Command | Themes, updates, installs and menus from the command center. | 4 |
| Hyprland from the Shell | Query and drive your desktop with hyprctl. | 4 |
| Git Essentials | Track changes, branch and undo mistakes with git. | 5 |
| Power-User Shell | Variables, globs, aliases, scripts and archives. | 4 |

</details>

### Play

Four arcade games, built from the commands you've met.

<table>
  <tr>
    <td width="50%"><img src="docs/media/sprint.webp" alt="Command Sprint"></td>
    <td width="50%"><img src="docs/media/blitz.webp" alt="Man Page Blitz"></td>
  </tr>
  <tr>
    <td><b>Command Sprint</b><br><sub>Type real commands against a 60 second clock.</sub></td>
    <td><b>Man Page Blitz</b><br><sub>Read the description, name the command. Fast.</sub></td>
  </tr>
  <tr>
    <td><img src="docs/media/pipeline.webp" alt="Pipeline Puzzle"></td>
    <td><img src="docs/media/rogue.webp" alt="Runaway Processes"></td>
  </tr>
  <tr>
    <td><b>Pipeline Puzzle</b><br><sub>Put the stages of a real pipeline in order.</sub></td>
    <td><b>Runaway Processes</b><br><sub>Signal the CPU hogs before the machine melts.</sub></td>
  </tr>
</table>

### Easter eggs

<p align="center">
  <img src="docs/media/sl.webp" width="520" alt="An easter egg: the sl steam train, with DHH riding along">
</p>

Thirty easter eggs are hidden in the practice shell. Try the classics.

### Lives in your theme

<p align="center">
  <img src="docs/media/themes.webp" width="880" alt="The home screen in all 24 themes that ship with Omarchy, dark to light">
</p>

Every colour comes from your current Omarchy theme and changes the moment you switch. Above: all 24 themes that ship with Omarchy.

## Keys

The footer always lists the keys that work right now.

<details>
<summary><b>All keys</b></summary>
<br>

| Screen | Keys |
|---|---|
| Home (Main Menu) | `↑↓`/`tab` move, `enter`/`→` open, `shift+enter` start fresh (on Learn), `c` continue, `d` daily challenge, `r` review, `a` arcade, `/` cheat sheet, `o` options, `q` quit |
| Learning Path | `↑↓` move, `←`/`→`/`tab` switch tracks and lessons, `enter` open (inline Continue / Start fresh chooser for in-progress lessons), `shift+enter` start fresh, `esc` home |
| Lesson | Each step splits into a heavy Question box over a light Answer/Shell box (`<= 80×28`); `enter` does what its button says (run, check, got it, next). Quiz: `↑↓`/`1-9` choose. Shell: `tab` completes command names & paths (press again to list), `↑↓` history, `ctrl+r` reverse history search (`ctrl+r` older, `enter` run, `esc` edit, `ctrl+g`/`ctrl+c` cancel), `ctrl+l` clear, `ctrl+c` stop running command. `alt+g` guide (Briefing, Commands, Steps, Keys), `alt+/` search all 174 commands, `alt+h` hint, `alt+a` answer, `alt+r` reset sandbox, `alt+n`/`alt+p` next/previous step, `shift+enter` (twice) start lesson fresh, `pgup`/`pgdn` scroll text, `shift+↑↓` scroll shell or output, `esc` back |
| Review | Quiz: `↑↓`/`1-9` choose, `enter` check. Type: `enter` check (near-miss typo gets one gentle retry), `alt+a` show answer. After grading: `↑↓`/`pgup`/`pgdn` scroll explanation, `enter` next card. When caught up: Practice ahead. `esc` home |
| Cheat sheet | type to search (exact command names ranked first), `↑↓`/`pgup`/`pgdn` select, `enter` jump to that command's step (or continue in-progress lesson), `shift+enter` start fresh, `esc` clear search, then home |
| Arcade | `↑↓`/`←→` select, `enter` or `1-4` play, `esc` home (during play, `esc` pauses with Resume / Restart / Quit; a quit round keeps no score) |
| Options | `↑↓` select, `←→`/`enter` change (Intro, Effects, Mascot, Sound), `p` play the intro, `esc` home |

`F1`–`F7` mirror hint (`alt+h`), answer (`alt+a`), next (`alt+n`), previous (`alt+p`), reset (`alt+r`), guide (`alt+g`), and command search (`alt+/`) for terminals that eat `alt`. Any key skips the intro, a celebration, or an easter egg animation. `ctrl+c` quits from any screen, except while a practice command runs (stops that command, as in a real shell) or while reverse history search is open (cancels the search). Below 60×18 a resize note replaces the screen and a running game pauses.

</details>

| Flag | |
|---|---|
| `--intro` | play the full intro this time |
| `--no-intro` | skip the intro this time |
| `--version` | print the version |
| `--check` | validate every lesson (see [`docs/LESSONS.md`](docs/LESSONS.md)) |

The intro plays in full on the very first launch, then as Options says (full, short or off). Effects, DHH and chiptune sound effects can be turned off in Options too.

## Under the hood

- **Sandbox.** Practice steps run in bubblewrap: read-only `/usr` and `/etc`, a throwaway home, no network, no root. Sandboxes live in `~/.cache/omalearn/`.
- **Audio.** Pure-Go 8-bit/16-bit chiptune sound effects (SFX-only, no background music) plus beat-synced intro audio streamed via `pw-cat`, `paplay`, or `aplay`. Set `OMALEARN_NO_AUDIO=1` to mute.
- **Progress.** Completed steps, streaks, Leitner review cards, arcade best scores, easter eggs and settings are saved to `$XDG_STATE_HOME/omalearn/` (default `~/.local/state/omalearn/`). Progress saved under the app's old name (`…/lil/progress.json`) is carried over and left untouched.
- **Lessons** are TOML files in [`lessons/`](lessons), embedded in the binary. To write one, read [`docs/LESSONS.md`](docs/LESSONS.md), then run `go run . --check`: it runs every answer in a sandbox and every explore command on your machine.
- **Stack.** Go, [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss). A single binary; practice steps need bubblewrap.
- **The intro video** is real footage. The app was recorded in tmux, replayed through xterm.js and cut in [Remotion](https://www.remotion.dev); the score is synthesized in Python. Everything is in [`video/`](video).

**Known issue.** Inside tmux 3.8 a row can show a few cells short after a screen change, until the next resize. tmux mishandles the hard tabs Bubble Tea uses for cursor moves. Other terminals are fine.

## License

[MIT](LICENSE)
