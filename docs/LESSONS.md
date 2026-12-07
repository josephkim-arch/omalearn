# Lesson format

Lessons are TOML files embedded into the binary at build time.

```
lessons/
  tracks.toml                 # track list
  <track-id>/<NN>-<slug>.toml # one lesson per file, NN = order within track
```

## tracks.toml

```toml
[[track]]
id = "basics"          # matches the folder name
title = "First Steps"
icon = "󰉋"             # one Nerd Font glyph
blurb = "Move around the filesystem and manage files."
level = "beginner"     # beginner | intermediate
```

Track order = file order.

## Lesson file

```toml
id = "basics-02-files"           # unique, "<track>-<NN>-<slug>"
title = "Making and moving files"
level = "beginner"               # beginner | intermediate
summary = "touch, mkdir, cp, mv, rm"   # one line, shown in the sidebar/detail
intro = """
Markdown shown in the Guide › Briefing tab. Keep it short: 3–8 sentences,
one idea, one example in a ```bash fence. Second person, no filler.
"""

[[cmd]]                          # cheat-sheet entries (also searchable)
name = "mkdir"
usage = "mkdir [-p] DIR..."
desc = "Create directories; -p creates parents and ignores existing ones."
example = "mkdir -p projects/omalearn/docs"

[[step]]
kind = "do"
prompt = "Create a directory called `notes`."
hint = "The command is short for *make directory*."
answer = "mkdir notes"
explain = "`mkdir` creates a directory. Add `-p` to create nested paths in one go."
setup = ["touch todo.txt"]       # optional, run in the sandbox before this step
[[step.check]]
type = "path_exists"
path = "notes"
dir = true
```

### Step kinds

| kind      | user does                                         | required fields                    |
|-----------|---------------------------------------------------|------------------------------------|
| `read`    | reads `prompt`, presses Enter                     | `prompt`                           |
| `do`      | types real commands in the sandbox shell until all checks pass | `prompt`, `answer`, ≥1 `check` |
| `type`    | types one command; matched, not executed          | `prompt`, `answer`, `accept`       |
| `quiz`    | picks one of `choices`                            | `prompt`, `choices`, `correct`     |
| `explore` | runs a read-only command on the real system and reads the output | `prompt`, `command`     |

Common optional fields: `note` (compact just-in-time concept/reference callout shown right under `prompt` while solving), `hint`, `explain` (shown after success, or beside output on `explore`), `setup` (do only). Built-in lessons avoid passive `read` steps in favor of `note` on active steps or crisp `quiz`/`explore` steps.

- `type`: `accept` is a list of Go regexps matched against the trimmed command line (whitespace collapsed to single spaces). Anchor them (`^…$`). Accept reasonable variants (`-Syu` vs `-Suy`, with/without `.service`, `sudo` where it is required). `answer` is the canonical form shown on reveal.
- `quiz`: `correct` is the 0-based index. 3–4 choices, plausible distractors. `explain` says why the right one is right. Optional `why` (array of strings, same length as `choices`, `""` at `correct`, each entry single-line and ≤ 96 runes) gives per-distractor feedback explaining why that wrong choice is wrong.
- `explore`: `command` runs on the **host**, unsandboxed, 5 s timeout, no stdin. It MUST be read-only (`--help`, `list`, `status`, `current`, `hyprctl clients`, `pacman -Qi`, …). Never anything that changes state.
- `quiz` and `type` steps become spaced-repetition review cards once completed. Set `card = false` to opt out.

### Checks (`do` steps)

All checks of a step must pass. They are evaluated after every command the learner runs. Paths are relative to the sandbox home (`~`).

| type              | fields                 | passes when                                          |
|-------------------|------------------------|------------------------------------------------------|
| `path_exists`     | `path`, `dir` (bool, optional) | path exists (and is a dir / regular file if `dir` set) |
| `path_absent`     | `path`                 | path does not exist                                  |
| `file_contains`   | `path`, `text`         | file content contains `text`                         |
| `file_regex`      | `path`, `pattern`      | file content matches regexp                          |
| `file_mode`       | `path`, `mode` ("755") | permission bits equal `mode` (octal)                 |
| `output_contains` | `text`                 | last command's combined stdout+stderr contains `text`|
| `output_regex`    | `pattern`              | last command's output matches regexp                 |
| `output_not_contains` / `output_not_regex` | `text` / `pattern` | last output does NOT contain / match (pair with a positive check) |
| `command_regex`   | `pattern`              | last command line matches regexp                     |
| `cwd`             | `path` ("" = home)     | shell's current directory equals `~/path`            |

Use `output_*` + `command_regex` together when the point is to *see* something (e.g. `wc -l`), since any command could print the text.

Every `[[step.check]]` also accepts an optional `msg` string to override the default diagnostic message when that check fails. Use it for domain-specific checks (e.g. bare repositories, active merge conflicts, or expecting empty stdout/stderr); keep `msg` spoiler-free so it guides without giving away the answer.

## Sandbox

`do` steps run inside bubblewrap: read-only `/usr` and `/etc`, private writable home `/home/learner` (persisted per lesson under `~/.cache/omalearn/sandbox/<lesson-id>`), tmpfs `/tmp`, no network, no sudo, 10 s timeout, stdin closed, `PAGER=cat`. Each command runs in a fresh `bash -c`; the current directory, exported variables and anything in `~/.bashrc` (sourced before every command, aliases enabled) carry over between commands. Interactive programs (vim, less, top) don't work there: teach those with `quiz`/`type` and concise `note` callouts.

The sandbox home is created empty when the lesson starts. Each lesson must build its own files with `setup` (on the first step that needs them; setup runs once, when the step is reached). `alt+r` resets the lesson sandbox; on entering a step, earlier `do` answers are replayed so the sandbox is always in the expected state.

Anything needing root, the network, or the real desktop (pacman, systemctl, hyprctl, omarchy) is taught with `type`, `quiz`, or `explore`.

## Style

- Beginner to intermediate. Each lesson 4–8 steps; mix kinds; end with a small challenge `do` or `type`.
- Prompts say *what to achieve*, not which command (the hint gives a nudge, `answer` gives it away).
- Commands and facts must be correct for current Arch Linux / Omarchy. Check `--help`/`man` on this machine; don't rely on memory.
- No emoji. Nerd Font glyphs only in `tracks.toml` icons.
- **Never remove or reorder existing steps without adding a `progress.State.Migrate` revision.** Saved progress (`Done[id]`) and spaced-repetition card IDs (`<lesson-id>#<i>`) are index-keyed; shifting step indexes without a migration corrupts existing learners' state.
