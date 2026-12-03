<div align="center">

<br>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/media/wordmark-dark.svg">
  <img src="docs/media/wordmark-light.svg" width="600" alt="omalearn">
</picture>

### Learn the Omarchy command line by doing it.

A terminal tutor for [Omarchy](https://omarchy.org). Real commands in a safe sandbox,<br>
quizzes that explain why, an arcade, and a small robot named Oma who believes in you.

<br>

<a href="https://github.com/verified-human-42/omalearn/releases/download/v0.2.0/omalearn-intro.mp4"><img src="docs/media/demo.webp" width="880" alt="omalearn in motion: the boot sequence, Oma, a lesson, the arcade, easter eggs and live theme switching"></a>

<sub>Highlights. The full intro, with sound (66 s): <a href="https://github.com/verified-human-42/omalearn/releases/download/v0.2.0/omalearn-intro.mp4">omalearn-intro.mp4</a></sub>

<br>

**13** tracks &nbsp;·&nbsp; **53** lessons &nbsp;·&nbsp; **382** hands-on steps &nbsp;·&nbsp; **4** arcade games &nbsp;·&nbsp; **41** achievements &nbsp;·&nbsp; **30** easter eggs

<br>

</div>

Omarchy gives you a beautiful desktop and a terminal. omalearn teaches you what to type in it, from `ls` to `systemctl`, `hyprctl` and `git`, by having you type it. Every practice step runs your command for real, in a throwaway sandbox, and checks the result.

<p align="center">
  <img src="docs/media/home.webp" width="880" alt="The omalearn home screen: the OMALEARN logo, Oma, the thirteen tracks and the lessons of the selected track">
</p>

## Install

```sh
git clone https://github.com/verified-human-42/omalearn
cd omalearn
bash scripts/install.sh
```

Then press <kbd>Super</kbd> <kbd>Space</kbd> and type **omalearn**, or run `omalearn` in a terminal.

The installer builds `~/.local/bin/omalearn` and adds an app-launcher entry (`--no-launcher` skips it). It needs Go (`omarchy-install-dev-env go`) and bubblewrap (`sudo pacman -S bubblewrap`).

## A tour

### Learn by doing

<p align="center">
  <img src="docs/media/lesson.webp" width="880" alt="A lesson: the explanation and steps on the left, the sandbox shell on the right with two checks passed, a x3 combo in the header">
</p>

Each lesson mixes five kinds of step: **read**, **explore** (real output from your own system), **practice** (type it in the sandbox; checks run after every command), **type the command**, and **quizzes** that explain the answer. Mistakes are free: the sandbox is a throwaway home with no network and no root, and <kbd>alt</kbd>+<kbd>r</kbd> resets it.

What you learn comes back in spaced-repetition **review**. A **daily challenge** picks one step you've learned for +30 XP, and <kbd>/</kbd> opens a searchable **cheat sheet** of every command you've met.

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

### Level up

<table>
  <tr>
    <td width="50%"><img src="docs/media/trophies.webp" alt="Trophies: badges with dates, level and rank, stats and arcade best scores"></td>
    <td width="50%"><img src="docs/media/sl.webp" alt="An easter egg: the sl steam train, with Oma riding along"></td>
  </tr>
  <tr>
    <td><b>Trophies</b><br><sub>XP, levels and ranks from Tourist to Arch Wizard, a daily streak, combos for clean solves, and 41 achievements (some secret).</sub></td>
    <td><b>Easter eggs</b><br><sub>Thirty of them, hidden in the practice shell. Try the classics.</sub></td>
  </tr>
</table>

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
| Home | `↑↓` move, `→`/`enter` open, `c` continue, `r` review, `d` daily challenge, `a` arcade, `t` trophies, `/` cheat sheet, `o` options, `q` quit |
| Lesson | `enter` run (practice), check (type), continue; on a lesson's intro the first `enter` scrolls to step 1; on a read/explore step with an explanation the first `enter` shows it, the next moves on. Quiz: `↑↓`/`1-9` choose, `enter` pick. Shell: `tab` complete, `↑↓` history, `ctrl+l` clear, `ctrl+c` stop the running command. `alt+h` hint, `alt+a` answer, `alt+r` reset sandbox, `alt+←→` step, `pgup/pgdn` scroll, `esc` home |
| Review | `↑↓`/`1-9` choose, `enter` pick, then `enter` next card; type cards: `enter` check, `alt+a` give up; `esc` home |
| Cheat sheet | type to search, `↑↓` select, `enter` open the lesson, `esc` clear the search, then home |
| Arcade | `↑↓` select, `enter` or `1-4` play, `esc` home (in a game, `esc` quits it: a quit round keeps no score or XP) |
| Trophies | `↑↓`/`pgup/pgdn` scroll, `tab` switch badges/stats, `esc` home |
| Options | `↑↓` select, `←→` change, `p` play the intro, `esc` home |

F1–F5 mirror hint, answer, next, previous and reset for terminals that eat `alt`. Any key skips the intro, a celebration or an easter egg animation. `ctrl+c` quits from any screen, except while a practice command runs: then it stops that command, as in a real shell (`esc` also stops it). Below 60×18 a resize note replaces the screen and a running game pauses.

</details>

| Flag | |
|---|---|
| `--intro` | play the full intro this time |
| `--no-intro` | skip the intro this time |
| `--version` | print the version |
| `--check` | validate every lesson (see [`docs/LESSONS.md`](docs/LESSONS.md)) |

The intro plays in full on the very first launch, then as Options says (full, short or off). Effects, celebrations and Oma can be turned off in Options too.

## Under the hood

- **Sandbox.** Practice steps run in bubblewrap: read-only `/usr` and `/etc`, a throwaway home, no network, no root. Sandboxes live in `~/.cache/omalearn/`.
- **Progress.** XP, streaks, review cards and settings are saved to `$XDG_STATE_HOME/omalearn/` (default `~/.local/state/omalearn/`). Progress saved under the app's old name (`…/lil/progress.json`) is carried over and left untouched.
- **Lessons** are TOML files in [`lessons/`](lessons), embedded in the binary. To write one, read [`docs/LESSONS.md`](docs/LESSONS.md), then run `go run . --check`: it runs every answer in a sandbox and every explore command on your machine.
- **Stack.** Go, [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss). A single binary; practice steps need bubblewrap.
- **The intro video** is real footage. The app was recorded in tmux, replayed through xterm.js and cut in [Remotion](https://www.remotion.dev); the score is synthesized in Python. Everything is in [`video/`](video).

**Known issue.** Inside tmux 3.8 a row can show a few cells short after a screen change, until the next resize. tmux mishandles the hard tabs Bubble Tea uses for cursor moves. Other terminals are fine.

## License

[MIT](LICENSE)
