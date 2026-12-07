// Package eggs holds the practice-shell easter eggs: lines the learner can
// type that trigger a joke, a card or a small animation instead of (or as
// well as) running in the sandbox.
//
// Hosting (also in the #fun [done] post on the board):
//   - Call Match on every line submitted to a `do` step's practice shell,
//     BEFORE the shell's own clear/exit/vim/nano intercepts. Never call it on
//     `type` or quiz input (type answers like "sudo pacman -Syu" would match).
//     Tests guarantee no lesson `do` answer is swallowed; eggs that match a
//     real, runnable command set Run.
//   - If Anim != nil: run Anim.Init(), then forward every tea.Msg to
//     Anim.Update (as well as handling it normally) until Anim.Done(). Key
//     presses belong to the Anim (any key ends it; don't type them into the
//     input). Draw Anim.View(w, h) in place of the terminal panel's interior;
//     any w, h works. When Done, print the static output. A tick scheduled
//     before Done may still arrive once; it is ignored.
//   - Static output: Render, when non-nil, returns a pre-styled block no
//     wider than w (the panel's inner width) in palette p, to print as is;
//     call it on every redraw with the current palette, so a live theme
//     switch recolours it. Otherwise print Text (plain, may contain
//     newlines) wrapped to w. Styled is Render with the Match-time palette.
//   - Run: also run the line in the sandbox exactly as typed, and print the
//     egg's output as a note AFTER the command's output. Never feed egg text
//     into the Result that checks read. Run eggs have no Anim.
package eggs

import (
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

type Egg struct {
	ID   string
	Text string // plain text, may contain newlines; the host styles/wraps it
	Anim Anim   // nil if static only
	Run  bool   // true = ALSO run the real command in the sandbox afterwards

	// Render optionally draws a richer, already-styled version of Text, no
	// wider than w cells (w is the terminal panel's inner width), in palette
	// p. Nil = use Text. Hosts should pass their current palette.
	Render func(w int, p theme.Palette) string

	// Styled is Render with the palette given to Match (kept for hosts that
	// don't redraw on theme changes). Nil exactly when Render is nil.
	Styled func(w int) string
}

// Anim plays inside the terminal panel and ends by itself (2-5 s) or on any key.
type Anim interface {
	Init() tea.Cmd
	Update(msg tea.Msg) tea.Cmd
	View(w, h int) string
	Done() bool
}

type spec struct {
	id    string
	match func(l line) bool
	make  func(l line, p theme.Palette, seed int64) Egg
}

// line is a submitted command in a few normalised forms.
type line struct {
	raw   string   // trimmed, inner whitespace collapsed, original case
	low   string   // raw lowercased
	bare  string   // low without trailing !?. and spaces
	words []string // fields of low
	args  string   // raw after the first word
}

func parse(s string) line {
	raw := strings.Join(strings.Fields(s), " ")
	l := line{raw: raw, low: strings.ToLower(raw)}
	l.bare = strings.TrimRight(l.low, "!?. ")
	l.words = strings.Fields(l.low)
	if i := strings.IndexByte(raw, ' '); i >= 0 {
		l.args = strings.TrimSpace(raw[i+1:])
	}
	return l
}

func (l line) first() string {
	if len(l.words) == 0 {
		return ""
	}
	return l.words[0]
}

func oneOf(s string, opts ...string) bool {
	for _, o := range opts {
		if s == o {
			return true
		}
	}
	return false
}

func is(opts ...string) func(line) bool {
	return func(l line) bool { return oneOf(l.bare, opts...) }
}

// exactly matches the line as typed (case and punctuation included), for Run
// eggs: the sandbox runs that same line, so "WhoAmI" or "whoami!" would only
// print "command not found" under a note about the real output.
func exactly(s string) func(line) bool {
	return func(l line) bool { return l.raw == s }
}

func firstIs(opts ...string) func(line) bool {
	return func(l line) bool { return oneOf(l.first(), opts...) }
}

var rmrfRe = regexp.MustCompile(`^(sudo )?rm( +-{1,2}[a-z-]+(=[a-z]*)?)* +(/|/\*|~|~/|~/\*|\$home|\$home/|\$home/\*|"\$home")$`)

// isRmRf: a recursive rm of / or ~ that rm would really run. A long option
// rm rejects (ambiguous, unknown, --help, ...) makes it print a message and
// delete nothing, so such a line runs in the sandbox instead.
func isRmRf(l line) bool {
	if !rmrfRe.MatchString(l.low) {
		return false
	}
	rec := false
	for _, w := range l.words[1:] {
		switch {
		case w == "--" || !strings.HasPrefix(w, "-"): // end of options, sudo's rm, the target
		case strings.HasPrefix(w, "--"):
			name, _, ok := rmLong(w)
			if !ok || name == "help" || name == "version" {
				return false
			}
			rec = rec || name == "recursive"
		default: // -r, -R, -rf, -fr ...
			rec = rec || strings.Contains(w, "r")
		}
	}
	return rec
}

// rmLong resolves a GNU rm (coreutils 9) long option such as "--forc" or
// "--interactive=once" the way rm does: its full name or any unique prefix,
// except --no-preserve-root, which must be spelled out; --interactive's WHEN
// is never/no/none, once or always/yes, also by unique prefix. It returns
// the option's name and, for --interactive, never/once/always; ok is false
// for anything rm refuses to run with.
func rmLong(opt string) (name, when string, ok bool) {
	given, val, hasVal := strings.Cut(strings.TrimPrefix(opt, "--"), "=")
	if given == "" {
		return "", "", false
	}
	if strings.HasPrefix("no-preserve-root", given) {
		return "no-preserve-root", "", given == "no-preserve-root" && !hasVal
	}
	for _, o := range []string{"force", "interactive", "one-file-system", "preserve-root", "recursive", "dir", "verbose", "help", "version"} {
		if o == given {
			name = o
			break
		}
		if strings.HasPrefix(o, given) {
			if name != "" {
				return "", "", false // ambiguous: --v is --verbose or --version
			}
			name = o
		}
	}
	switch {
	case name == "":
		return "", "", false
	case name == "interactive" && !hasVal:
		return name, "always", true
	case name == "interactive":
		when = argmatch(val, [][2]string{{"never", "never"}, {"no", "never"}, {"none", "never"},
			{"once", "once"}, {"always", "always"}, {"yes", "always"}})
		return name, when, when != ""
	case name == "preserve-root" && hasVal:
		return name, "", argmatch(val, [][2]string{{"all", "all"}}) != ""
	}
	return name, "", !hasVal
}

// argmatch picks the value of the key that val spells out or uniquely
// abbreviates (keys that share a value may share a prefix), as coreutils
// does for option arguments; "" if none or ambiguous.
func argmatch(val string, keys [][2]string) string {
	got := ""
	for _, kv := range keys {
		if kv[0] == val {
			return kv[1]
		}
		if val != "" && strings.HasPrefix(kv[0], val) {
			if got != "" && got != kv[1] {
				return ""
			}
			got = kv[1]
		}
	}
	return got
}

func isForkBomb(l line) bool {
	s := strings.ReplaceAll(l.low, " ", "")
	return s == ":(){:|:&};:" || s == ":(){:|:&;};:"
}

// specs are tried in order; the first match wins.
var specs = []spec{
	{"fork-bomb", isForkBomb, forkBomb},
	{"rm-rf", isRmRf, rmRf},
	{"sudo-sandwich", is("sudo make me a sandwich"), sudoSandwich},
	{"sandwich", is("make me a sandwich"), sandwich},
	{"sudo", firstIs("sudo", "doas"), sudoEgg},
	{"vim", firstIs("vim", "vi", "nvim", "vimtutor"), vimEgg},
	{"nano", firstIs("nano"), nanoEgg},
	{"emacs", firstIs("emacs", "emacsclient"), emacsEgg},
	{"vim-quit", func(l line) bool {
		return oneOf(l.low, ":q", ":q!", ":wq", ":wq!", ":x", ":qa", ":qa!", "zz", ":quit", ":exit")
	}, vimQuit},
	{"sl", firstIs("sl"), slEgg},
	{"matrix", firstIs("cmatrix", "matrix", "unimatrix"), matrixEgg},
	{"party", is("party", "confetti", "celebrate", "tada", "woohoo"), partyEgg},
	{"fireworks", is("fireworks", "firework"), fireworksEgg},
	{"hack", firstIs("hack", "hackertyper", "hollywood"), hackEgg},
	{"aquarium", firstIs("aquarium", "asciiquarium", "fishtank"), aquariumEgg},
	{"xyzzy", is("xyzzy", "plugh"), xyzzy},
	{"42", is("42"), fortyTwo},
	{"hello", is("hello", "hi", "hey", "hiya", "howdy", "hello oma", "hi oma", "hey oma", "hello dhh", "hi dhh", "hey dhh", "hello world", "hello, world", "yo"), helloEgg},
	{"whoami", exactly("whoami"), whoami},
	{"fetch", is("fastfetch", "neofetch", "screenfetch"), fetchEgg},
	{"rainbow", firstIs("rainbow", "lolcat"), rainbowEgg},
	{"man-woman", exactly("man woman"), manWoman},
	{"dhh", is("oma", "omalearn", "who is oma", "where is oma", "dhh", "who is dhh", "omakase"), dhhEgg},
	{"teapot", is("coffee", "make coffee", "brew coffee", "make me a coffee", "make me coffee", "make tea", "tea"), teapot},
	{"git-gud", is("git gud"), gitGud},
	{"thanks", is("thanks", "thank you", "thx", "ty", "<3", "thanks oma", "thank you oma", "thanks dhh", "thank you dhh", "good bot", "good oma", "i love you", "love you oma"), thanks},
	{"dance", is("dance", "oma dance", "dance oma", "dhh dance", "dance dhh", "boogie"), danceEgg},
	{"zzz", is("zzz", "nap", "snooze", "go to sleep oma", "sleepy"), zzzEgg},
	{"fortune", firstIs("fortune"), fortuneEgg},
	{"cowsay", firstIs("cowsay", "cowthink", "omasay", "dhhsay"), cowsayEgg},
}

// Match reports whether a typed practice-shell line is an easter egg.
// Matching ignores case, extra whitespace and (mostly) trailing "!?.", except
// for Run eggs: those match only the exact line the sandbox will run. seed
// varies the content.
func Match(s string, p theme.Palette, seed int64) (Egg, bool) {
	l := parse(s)
	if l.raw == "" {
		return Egg{}, false
	}
	for _, sp := range specs {
		if sp.match(l) {
			e := sp.make(l, p, seed)
			e.ID = sp.id
			if r := e.Render; r != nil {
				e.Styled = func(w int) string { return r(w, p) }
			}
			return e, true
		}
	}
	return Egg{}, false
}

// All returns every egg ID, for "found N of M".
func All() []string {
	ids := make([]string, len(specs))
	for i, s := range specs {
		ids[i] = s.id
	}
	return ids
}

// ---- static eggs ----

func forkBomb(l line, p theme.Palette, seed int64) Egg {
	return Egg{Text: "Fork bomb defused.\n" +
		"That line defines a function named : that calls itself twice, in the background, " +
		"forever, until the system runs out of processes. DHH cut the blue wire before it ran.\n" +
		"On a real machine it multiplies until it hits a limit on processes (ulimit -u shows one of them; systemd sets another per user), and everything crawls until then. Never paste a line you can't read."}
}

func rmRf(l line, p theme.Palette, seed int64) Egg {
	return Egg{Anim: panicAnim(l.raw, p, seed), Text: rmText(l)}
}

// rmText explains the rm line as typed: only the flags it really has.
func rmText(l line) string {
	f := strings.Fields(l.raw)
	sudo := strings.EqualFold(f[0], "sudo")
	if sudo {
		f = f[1:]
	}
	target := f[len(f)-1]
	flags := f[1 : len(f)-1]
	what := "every file on the system, from the top"
	if strings.Contains(target, "~") || strings.Contains(strings.ToLower(target), "home") {
		what = "your entire home directory: documents, photos, configs, everything"
	}
	// GNU rm: -f, -i, -I and --interactive[=WHEN] each set when to prompt;
	// the last one given wins. Without them it asks about write-protected
	// files only, and root is never asked that.
	rec, noRoot := "", ""
	how := ", asking only about write-protected files"
	if sudo {
		how = ", as root, so without asking even about write-protected files"
	}
	prompt := func(when, fl string) {
		switch when {
		case "never":
			how = ", never asking (" + fl + ")"
		case "always":
			how = ", asking before every file (" + fl + ")"
		case "once":
			how = ", asking once before it starts (" + fl + ")"
		}
	}
	for _, fl := range flags {
		low := strings.ToLower(fl)
		switch {
		case low == "--":
		case strings.HasPrefix(low, "--"):
			switch name, when, _ := rmLong(low); name {
			case "recursive":
				if rec == "" {
					rec = fl
				}
			case "no-preserve-root":
				noRoot = fl
			case "preserve-root":
				noRoot = ""
			case "force":
				prompt("never", fl)
			case "interactive":
				prompt(when, fl)
			}
		default:
			for _, r := range fl[1:] {
				switch r {
				case 'r', 'R':
					if rec == "" {
						rec = "-" + string(r)
					}
				case 'f', 'F': // "RM -RF /" matches too; it means -f
					prompt("never", "-f")
				case 'i':
					prompt("always", "-i")
				case 'I':
					prompt("once", "-I")
				}
			}
		}
	}
	if rec == "" {
		rec = "-r"
	}
	guard := "rm refuses a bare / by default (--preserve-root), but /* and ~ have no such guard."
	if noRoot != "" {
		guard = noRoot + " switches off the guard that makes rm refuse a bare /."
	}
	return "Nothing was deleted. DHH intercepted that one.\n" +
		l.raw + " means: remove " + target + " and everything under it (" + rec + ")" + how + ". " +
		"That's " + what + ", with no undo and no trash can.\n" +
		guard + " Before any rm -r, run ls on the same path first and read what it lists."
}

func sudoSandwich(l line, p theme.Palette, seed int64) Egg {
	art := []string{
		"   .-~~~~~~~~~~-.",
		"  (______________)",
		"   ~~~~~~~~~~~~~~ ",
		"   ▓▓▓▓▓▓▓▓▓▓▓▓▓▓ ",
		"   ░░░░░░░░░░░░░░ ",
		"  (______________)",
	}
	return Egg{
		Text: "Okay.\n" + strings.Join(art, "\n") + "\n(One sandwich, compiled from source. Root access not required after all.)",
		Render: func(w int, p theme.Palette) string {
			return fg(p.Foreground, true, "Okay.") + "\n" + styledLines(art, w, func(i int) color.Color {
				switch i {
				case 2:
					return ink(p, p.Green)
				case 3:
					return ink(p, p.Red)
				case 4:
					return ink(p, p.Yellow)
				}
				return ink(p, p.Orange)
			}) + "\n" + fgc(soft(p), false, strings.Join(wrapPlain("One sandwich, compiled from source. Root access not required after all.", w), "\n"))
		},
	}
}

func sandwich(l line, p theme.Palette, seed int64) Egg {
	return Egg{Text: "What? Make it yourself.\n(Some requests need more authority. Not that you have any in here.)"}
}

func sudoEgg(l line, p theme.Palette, seed int64) Egg {
	return Egg{
		Anim: reportAnim(p, seed),
		Text: "learner is not in the sudoers file. This incident will be reported.\n" +
			"(It won't. sudo can't work in the practice sandbox and there is no root in here, on purpose: nothing typed here can touch your real system. " +
			"On your own Omarchy, sudo runs one command as root after asking for your password, so save it for things that really need it: installing packages, editing files in /etc.)",
	}
}

const noInteractive = "Interactive programs can't run in the practice shell; try it in a real terminal."

func vimEgg(l line, p theme.Palette, seed int64) Egg {
	jokes := []string{
		"Opening vim in here would trap us both. For the record, the way out is :q (or :q! to quit without saving).",
		"Vim: easy to start, famously hard to leave. Remember esc, then :q! (quit without saving), and you'll never be stuck.",
		"Bold choice. In vim, i starts typing, esc stops, :wq saves and quits.",
	}
	return Egg{Text: pickS(jokes, seed) + "\n" + noInteractive}
}

func nanoEgg(l line, p theme.Palette, seed int64) Egg {
	return Egg{Text: "nano is the friendly one: its shortcuts are listed along the bottom, and ctrl+x exits.\n" + noInteractive}
}

func emacsEgg(l line, p theme.Palette, seed int64) Egg {
	first := "emacs isn't installed here. Omarchy ships Neovim instead: in a real Omarchy terminal, n opens it."
	if installed(l.first()) {
		first = "emacs can't run in the practice shell; try it in a real terminal. Omarchy also ships Neovim: there, n opens it."
	}
	return Egg{Text: first + "\n(The menu is omakase: Neovim is on it, and it's glorious.)"}
}

func vimQuit(l line, p theme.Palette, seed int64) Egg {
	return Egg{Text: pickS([]string{
		"You're not in vim. You're free. You were always free.",
		"Muscle memory detected. Relax, this is just the shell.",
		"Nothing to quit: this is bash. But that reflex will serve you well in vim.",
	}, seed)}
}

func xyzzy(l line, p theme.Palette, seed int64) Egg {
	return Egg{Text: "Nothing happens.\n...well, almost nothing. A hollow voice whispers: \"tab completes filenames.\""}
}

func fortyTwo(l line, p theme.Palette, seed int64) Egg {
	return Egg{Text: "42: the answer. The question is still compiling.\nIn the meantime, man is a good place to look for questions."}
}

func whoami(l line, p theme.Palette, seed int64) Egg {
	return Egg{Run: true, Text: pickS([]string{
		"The shell says learner. DHH says: someone taking back ownership of their machine.",
		"A deep question for one command. The short answer is above; sovereignty is the long one.",
		"learner, apparently. And on Arch + Hyprland, that's a great place to be.",
	}, seed)}
}

func manWoman(l line, p theme.Palette, seed int64) Egg {
	return Egg{Run: true, Text: "Fair enough. Try man man instead: it's the manual for the manual."}
}

func teapot(l line, p theme.Palette, seed int64) Egg {
	return Egg{Text: "418 I'm a teapot.\nNo espresso in the sandbox, just plain text and sharp tools."}
}

func gitGud(l line, p theme.Palette, seed int64) Egg {
	return Egg{Text: "git: 'gud' is not a git command.\nBut practising is. One lesson a day does it."}
}

// sayFitEgg renders the full 28×14 DHH mascot beside a speech bubble when
// the terminal has room, falling back to the compact face chip + bubble at
// very narrow widths (e.g. 20 cols).
func sayFitEgg(m mascot.Mood, frame int, msg string, w int, p theme.Palette) string {
	if w >= mascot.Width() {
		return mascot.Say(m, frame, msg, min(w, 60), p)
	}
	return mascot.Bubble(msg, max(w, 6), p)
}

func thanks(l line, p theme.Palette, seed int64) Egg {
	msg := pickS([]string{
		"Anytime. Keep sharpening the knives.",
		"You're welcome. That's what developer happiness is all about.",
		"My pleasure. Now go build something glorious.",
	}, seed)
	return Egg{
		Text:   "DHH: " + msg,
		Render: func(w int, p theme.Palette) string { return sayFitEgg(mascot.Happy, int(seed), msg, w, p) },
	}
}

func fortuneEgg(l line, p theme.Palette, seed int64) Egg {
	tip := mascot.Tip(seed)
	return Egg{
		Text:   "Your fortune: " + tip + "\nLucky numbers: 0, 22, 127.",
		Render: func(w int, p theme.Palette) string { return fortuneCard(tip, w, p) },
	}
}

func cowsayEgg(l line, p theme.Palette, seed int64) Egg {
	msg := mascot.Clean(l.args)
	msg = strings.Join(strings.Fields(msg), " ")
	if msg == "" {
		msg = "The menu is omakase. Make it shine, make it art."
	}
	note := l.first() + " isn't installed here, so DHH will say it:"
	if installed(l.first()) {
		note = "DHH's version of " + l.first() + ":"
	}
	return Egg{
		Text: note + "\n" + mascot.SayPlain(mascot.Happy, 0, msg, 44),
		Render: func(w int, p theme.Palette) string {
			return fgc(soft(p), false, strings.Join(wrapPlain(note, w), "\n")) + "\n" + sayFitEgg(mascot.Happy, 0, msg, w, p)
		},
	}
}

func fetchEgg(l line, p theme.Palette, seed int64) Egg {
	info := fetchInfo(p.Name)
	var plain []string
	for _, kv := range info {
		plain = append(plain, padRight(kv[0], 9)+kv[1])
	}
	const note = "This is the sandbox's side of the story. The real fastfetch works in any Omarchy terminal."
	return Egg{
		Text: "learner@omalearn\n" + strings.Join(plain, "\n") + "\n" + note,
		Render: func(w int, p theme.Palette) string {
			return fetchCard(fetchInfo(p.Name), w, p) + "\n" + fgc(soft(p), false, strings.Join(wrapPlain(note, w), "\n"))
		},
	}
}

func fetchInfo(name string) [][2]string {
	osName := "Arch Linux"
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, ln := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(ln, "PRETTY_NAME="); ok {
				if v = strings.Trim(v, `"'`); v != "" {
					osName = v
				}
			}
		}
	}
	kernel := "linux"
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		kernel = strings.TrimSpace(string(b))
	}
	themeName := name
	if themeName == "theme" { // palette read from .../current/theme/colors.toml
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(theme.Path())), "theme.name")); err == nil {
			themeName = strings.TrimSpace(string(b))
		}
	}
	if themeName == "" || themeName == "theme" {
		themeName = "the current Omarchy theme"
	}
	return [][2]string{
		{"OS", osName + " (read-only /usr)"},
		{"Kernel", kernel},
		{"Shell", "bash, a fresh one per command"},
		{"Home", "/home/learner (this lesson only)"},
		{"Network", "none, by design"},
		{"Root", "no, also by design"},
		{"Timeout", "10 s per command"},
		{"Theme", themeName},
		{"Guide", "DHH (opinionated defaults)"},
	}
}

func pickS(list []string, seed int64) string {
	i := seed % int64(len(list))
	if i < 0 {
		i = -i
	}
	return list[i]
}

func padRight(s string, n int) string {
	for len([]rune(s)) < n {
		s += " "
	}
	return s
}

// sandboxPATH is the practice sandbox's PATH (set by internal/sandbox; its
// /usr is this machine's, read-only).
var sandboxPATH = []string{"/usr/local/bin", "/usr/bin"}

// installed reports whether a program is on the practice sandbox's PATH, so
// egg text never claims a program is missing after the learner installs it.
// A var so tests can try both answers.
var installed = func(name string) bool { return onPath(name, sandboxPATH) }

// onPath reports whether one of dirs holds an executable file called name.
func onPath(name string, dirs []string) bool {
	for _, dir := range dirs {
		if st, err := os.Stat(filepath.Join(dir, name)); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return true
		}
	}
	return false
}

// ---- animated eggs ----

func slEgg(l line, p theme.Palette, seed int64) Egg {
	first := "sl isn't installed here, so that was DHH's own train. Did you mean ls? Everyone does, eventually."
	if installed("sl") {
		first = "That was DHH's own train, not the real sl. Did you mean ls? Everyone does, eventually."
	}
	return Egg{Anim: trainAnim(p, seed), Text: pickS([]string{
		first,
		"Choo choo. That was sl, the classic reward for typing ls too fast. The real ls is two letters the other way round.",
	}, seed)}
}

func matrixEgg(l line, p theme.Palette, seed int64) Egg {
	return Egg{Anim: matrixAnim(p, seed), Text: "Homemade digital rain. Nothing was hacked, except a few seconds of your attention."}
}

func partyEgg(l line, p theme.Palette, seed int64) Egg {
	return Egg{Anim: partyAnim(p, seed), Text: "Confetti deployed. Cleanup is automatic, because it was never really there."}
}

func fireworksEgg(l line, p theme.Palette, seed int64) Egg {
	return Egg{Anim: fireworksAnim(p, seed), Text: "Ooh. Aah. No pets were frightened: these fireworks are silent and made of punctuation."}
}

func hackEgg(l line, p theme.Palette, seed int64) Egg {
	return Egg{Anim: hackAnim(p, seed), Text: "Access granted to: your own sandbox, which you already had.\nReal hacking is mostly reading man pages very carefully. You're on the right track."}
}

func aquariumEgg(l line, p theme.Palette, seed int64) Egg {
	return Egg{Anim: aquariumAnim(p, seed), Text: "The fish are fine. They're made of brackets and need no feeding."}
}

func helloEgg(l line, p theme.Palette, seed int64) Egg {
	msg := pickS([]string{
		"Hey! I'm DHH. Welcome to the terminal - a genuinely beautiful place to work.",
		"Hello! Pull up a prompt and make yourself at home.",
		"Hey there. Sharp tools, plain text, zero walled gardens.",
		"Hello, world. And hello to Linux on the desktop.",
	}, seed)
	return Egg{
		Anim:   sayAnim(mascot.Wave, msg, 3*time.Second, p),
		Text:   "DHH: " + msg,
		Render: func(w int, p theme.Palette) string { return sayFitEgg(mascot.Wave, 0, msg, w, p) },
	}
}

func dhhEgg(l line, p theme.Palette, seed int64) Egg {
	msg := "That's me - DHH. Long hair, strong opinions, Arch and Hyprland, zero walled gardens."
	return Egg{
		Anim:   sayAnim(mascot.Cheer, msg, 3*time.Second, p),
		Text:   "DHH: " + msg,
		Render: func(w int, p theme.Palette) string { return sayFitEgg(mascot.Happy, 0, msg, w, p) },
	}
}

func danceEgg(l line, p theme.Palette, seed int64) Egg {
	return Egg{Anim: danceAnim(p, seed), Text: "DHH has zero rhythm, maximum conviction."}
}

func zzzEgg(l line, p theme.Palette, seed int64) Egg {
	return Egg{Anim: zzzAnim(p), Text: "Even at Le Mans you pit eventually. Catch your breath."}
}

func rainbowEgg(l line, p theme.Palette, seed int64) Egg {
	msg := strings.Join(strings.Fields(mascot.Clean(l.args)), " ")
	if msg == "" {
		msg = "make it shine, make it art"
	}
	if r := []rune(msg); len(r) > 200 {
		msg = string(r[:200])
	}
	note := ""
	if l.first() == "lolcat" {
		note = "lolcat isn't installed here; DHH did it by hand.\n"
		if installed("lolcat") {
			note = "DHH's own lolcat, done by hand.\n"
		}
	}
	return Egg{
		Anim: rainbowAnim(msg, p),
		Text: note + msg,
		Render: func(w int, p theme.Palette) string {
			out := rainbowText(msg, w, p)
			if note != "" {
				out = fgc(soft(p), false, strings.Join(wrapPlain(strings.TrimSuffix(note, "\n"), w), "\n")) + "\n" + out
			}
			return out
		},
	}
}
