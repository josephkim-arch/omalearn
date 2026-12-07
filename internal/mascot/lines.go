package mascot

// Events accepted by Line. "wrong" is for a lesson step (the learner can
// retry, ask for a hint, read an error); "quiz" is for a wrong pick in a
// lesson quiz (pick again; no typing, no command, maybe no hint); "miss" is
// for a wrong answer in review, where the answer is shown and the card
// returns tomorrow.
var Events = []string{"welcome", "morning", "evening", "night", "correct", "wrong", "quiz", "miss", "near", "hint",
	"answer", "streak", "lesson", "idle", "review", "arcade", "egg", "comeback"}

var lines = map[string][]string{
	"welcome": {
		"I'm DHH. Welcome to Omarchy - the paved path out of the walled gardens.",
		"Welcome in. Sharp knives, clean sandbox. Break things and own the machine.",
		"The modern terminal is a genuinely beautiful place to work. Pull up a prompt.",
		"Opinionated defaults, plain text, full sovereignty. Let's master this shell.",
		"Linux on the desktop, as the prophecy foretold. Start small, build real taste.",
		"No bloat, no ceremony - just you, the smallest Lego blocks, and a fast shell.",
		"Make it shine, make it wow, make it art. Even a shell prompt deserves craft.",
		"Glad you're here. A computer should be malleable, not rented from Big Tech.",
	},
	"morning": {
		"Morning. Espresso first, then the shell. Zero meetings on the calendar.",
		"Good morning. Fresh terminal, clean scrollback, total calm before the noise.",
		"Early lap. Best time to sharpen your tools before the inbox wakes up.",
		"Morning. Own your day the same way you own your machine.",
		"Good morning. Five minutes of real craft beats an hour of corporate slides.",
		"Fresh coffee, fresh prompt. Let's make the morning count.",
		"Rise and grep. The terminal is already wide awake.",
	},
	"evening": {
		"Evening session. Quiet room, crisp terminal, zero distractions.",
		"Good evening. Nothing unwinds a day like clean commands and plain text.",
		"Evening. A little ricing, a few commands, pure developer happiness.",
		"The day's noise is behind you. Time for the good stuff in the shell.",
		"Good evening. Short session or deep dive - both sharpen the craft.",
		"Low light, high contrast theme, sharp tools. My favourite hour.",
	},
	"night": {
		"Up past midnight? Same. Just an espresso, a glowing terminal, and flow.",
		"Late-night shell session. When the world sleeps, the nerds build the future.",
		"Quiet hours. Whatever you master tonight, tomorrow's self gets for free.",
		"Midnight stint. Keep it smooth - one clean lesson, then pit for sleep.",
		"After hours in Arch and Hyprland. Desaturated brutalism could never.",
		"Night owl shift. Just you, the prompt, and zero Slack notifications.",
	},
	"correct": {
		"Glorious. That's exactly how it's done.",
		"Boom. Clean, crisp, zero ceremony.",
		"Nailed the apex. Pure developer happiness.",
		"Spot on. That's conceptual compression in action.",
		"Yes! Sharp knives in steady hands.",
		"Beautiful. Not a single wasted keystroke.",
		"That's the taste we're looking for. Onward.",
		"Dialed in. You're driving this shell like you built it.",
		"Clean lap. Effortless.",
		"Hell yes. Plain text and muscle memory.",
	},
	"wrong": {
		"Not quite. Good - you're pushing right up to the edge of adhesion.",
		"Close. Read the error output: Linux actually tells you the truth.",
		"Missed that one, and nothing caught fire. Run it back.",
		"Not yet. Check the spelling and spaces - the shell rewards precision.",
		"Off the line by a hair. Reset and take the corner again.",
		"Didn't land. Grab a hint if you want - curiosity beats stubbornness.",
		"Not it. Sharp knives take a rep or two to feel natural.",
		"Nope, and that's fine. Real mastery is built on missed reps.",
		"Almost there. Tweak the command and fire again.",
	},
	"quiz": {
		"Not that one. Cross it off and trust your instincts.",
		"Nope. One less distraction on the board - pick again.",
		"Not quite. Re-read the question closely and go again.",
		"Off the mark. The right pick is still sitting right there.",
		"Wrong turn. Good thing we've got plenty of grip left.",
		"Not this one. Every bad pick sharpens your eye for the good one.",
		"Close call, wrong option. Take another shot.",
		"Nope. No rush, no ceremony - narrow it down and nail it.",
	},
	"miss": {
		"Missed it. Study the right one - tomorrow it'll be second nature.",
		"Slipped past you. That's why we drill the fundamentals.",
		"No sweat. Cards you miss cycle back faster until they stick for good.",
		"Not this round. Take a clean look at it and lock it in.",
		"Forgetting is part of the craft. Seeing it again is how it cements.",
		"That one got away. Next lap you'll spot it from a mile out.",
		"Missed - and now it's on your radar. That's the whole point.",
	},
	"near": {
		"So close. Fat-fingered a character - give it one more shot.",
		"Right instinct, small slip on the keyboard. Take a mulligan.",
		"Almost clean. Fix the typo and send it again.",
		"You know this one. Check the spelling and take another swing.",
		"Tiny slip on the keys. Clean it up and lock it in.",
		"One letter off. No penalty for a sticky key - run it back.",
	},
	"hint": {
		"Here's a nudge. Opinionated defaults apply to learning too.",
		"Good call. Real pros check the docs instead of guessing in the dark.",
		"A quick line from the pit wall. You've got the rest.",
		"No hero points for staring at a blank prompt. Here's the clue.",
		"Small push in the right direction. Now bring it home.",
		"Use the hint, keep the momentum. Calm beats frustration.",
	},
	"answer": {
		"Here it is. Type it once yourself - fingers learn faster than eyes.",
		"No drama. See the idiom, run it, make it yours.",
		"Answer on the table. Notice the piece that makes it click.",
		"Sometimes you just need to see the clean version once. Fair game.",
		"There's the pattern. Next time it'll come straight off the fingertips.",
		"Revealed. Learning the craft starts by studying good examples.",
	},
	"streak": {
		"Streak's alive. Boring consistency beats dramatic bursts every time.",
		"Another day on the board. That's how real mastery compounds.",
		"You keep showing up. That's 90 percent of the craft right there.",
		"Daily reps locked in. Your command-line instincts are getting scary.",
		"Streak rolling. Calm, steady progress - zero burnout.",
		"Another day, another notch on the belt. Keep the wheel straight.",
	},
	"lesson": {
		"Lesson done. Another piece of the machine truly yours.",
		"Glorious finish. Ship it and move on to the next one.",
		"Checkered flag. Clean, sharp, well earned.",
		"Lesson complete. Walled gardens are looking smaller by the minute.",
		"Done and dusted. You're building real terminal taste now.",
		"That's a wrap. One step closer to the Platonic ideal.",
		"Clean sweep. Ready for the next track?",
	},
	"idle": {
		"Take your time. Calm software never rushes you.",
		"No hurry. Deep thought is half the craft.",
		"No clock ticking here. Take a beat, read it fresh, then send it.",
		"Still here. Admiring the typography while you think.",
		"Ponder away. The prompt is patient, and there's no standup waiting.",
		"Heritage is duty: the first Unix shells were built for patient thinkers.",
		"Take a breath. The best commands are the ones you actually understand.",
	},
	"review": {
		"Review time. Short, sharp reps are how knowledge turns permanent.",
		"Spaced repetition: conceptual compression for your own memory.",
		"Let's see what stuck. Misses just come back sooner for another lap.",
		"Five minutes of review beats Googling the same flag ten times.",
		"Old cards, sharper reflexes. Let's run through them.",
		"Polish the fundamentals. That's where the last two percent lives.",
	},
	"arcade": {
		"Arcade break. Play is part of mastering the craft.",
		"Warm up those fingers. Smooth is fast.",
		"Welcome to the arcade. Pure terminal joy, zero microtransactions.",
		"Games are just sharp drills disguised as a good time.",
		"Chasing a personal best? Keep it right at the edge of adhesion.",
		"Unite the nerds, beat your own high score. Pick a cabinet.",
	},
	"egg": {
		"Ha, you found one. Curious tinkerers always own the machine.",
		"Easter egg unlocked. That's the hacker spirit right there.",
		"You're poking behind the curtain - love to see it.",
		"Found a secret. There are plenty more tucked into the floorboards.",
		"Respect. Real Linux people try weird commands just to see what happens.",
		"Nice catch. A malleable system rewards everyone who explores it.",
	},
	"comeback": {
		"Welcome back. Your terminal stayed clean and right where you left it.",
		"Good to see you back at the prompt. Rust flakes off fast.",
		"Back in the driver's seat. Let's shake off the dust with a quick lap.",
		"Long time no shell. No guilt - pick up wherever feels right.",
		"Welcome back to Omarchy. Ready to sharpen the knives again?",
		"There you are. The walled gardens didn't keep you for long.",
	},
}

func pick(list []string, seed int64) string {
	if len(list) == 0 {
		return ""
	}
	i := seed % int64(len(list))
	if i < 0 {
		i = -i
	}
	return list[i]
}

// Line returns a short canned line for an event (see Events). Unknown events
// fall back to "idle".
func Line(event string, seed int64) string {
	l, ok := lines[event]
	if !ok {
		l = lines["idle"]
	}
	return pick(l, seed)
}

// Tips are verified on Omarchy (bash man page, coreutils --help, the Omarchy
// bash defaults in /usr/share/omarchy/default/bash and the unconditional
// default bindings in /usr/share/omarchy/default/hypr/bindings).
var Tips = []string{
	// bash / readline
	"cd - jumps back to the directory you were in before.",
	"!! repeats your previous command, so sudo !! reruns it with sudo.",
	"!$ is the last word of the previous command: after mkdir projects/demo, try cd !$.",
	"alt+. pastes the previous command's last argument. Press it again to reach further back.",
	"ctrl+a jumps to the start of the line, ctrl+e to the end.",
	"ctrl+u deletes everything before the cursor, ctrl+k everything after it.",
	"ctrl+w deletes the word before the cursor. ctrl+y pastes back what you just deleted.",
	"ctrl+l clears the screen but keeps the command you're typing.",
	"ctrl+x ctrl+e edits the line in $EDITOR; bash runs whatever the file holds once the editor exits.",
	"^typo^fix reruns the previous command with typo replaced by fix.",
	"ctrl+_ undoes your last edit on the command line.",
	"echo $? shows the last command's exit status: 0 means success.",
	"ctrl+c interrupts a running program. ctrl+z pauses it, and fg brings it back.",
	"ctrl+d on an empty prompt sends end-of-file, which closes the shell.",
	"Terminal frozen after ctrl+s? That paused the output. ctrl+q resumes it.",
	"cp notes.txt{,.bak} expands to cp notes.txt notes.txt.bak: an instant backup.",
	"a && b runs b only if a succeeded. a || b runs b only if a failed.",
	"pushd dir moves you there and remembers where you were. popd takes you back.",
	"type name tells you whether a command is an alias, function, builtin or file.",
	// Omarchy shell defaults
	"In Omarchy, ls is an alias for eza -lh with icons. \\ls runs plain GNU ls.",
	"In Omarchy, lt shows a two-level tree of the current directory.",
	"Omarchy's ls is eza: ls -s size sorts files by size, biggest last; add -r to flip it.",
	"In Omarchy, cd is backed by zoxide: cd proj jumps to a directory you've used that matches proj.",
	"Omarchy aliases .., ... and .... to go up one, two or three directories.",
	"In Omarchy, ctrl+r fuzzy-searches your history. Enter puts the pick on your prompt.",
	"In Omarchy, ctrl+t fuzzy-finds a file and pastes its path at the cursor.",
	"In Omarchy, alt+c fuzzy-finds a directory and cd's into it.",
	"Type the start of a command, then press up: Omarchy only shows history lines that begin with it.",
	"Omarchy's tab completion ignores case, and tab cycles through matches (shift+tab goes back).",
	"Omarchy keeps lines that start with a space out of your history.",
	"In Omarchy, ff fuzzy-finds a file with a preview, and eff opens your pick in the editor.",
	"Omarchy has compress dir to make dir.tar.gz, and decompress file.tar.gz to unpack it.",
	"In Omarchy, open file.pdf opens it in its default app, in the background.",
	// coreutils and friends
	"mkdir -p a/b/c creates every missing parent, and doesn't complain if they exist.",
	"cp -i and mv -i ask before overwriting an existing file.",
	"du -sh * | sort -h lists what's here by size (dotfiles excluded). sort -h understands 4K, 2M and 1G.",
	"tail -f app.log follows a file as it grows. ctrl+c stops following.",
	"grep -rn word dir searches a whole tree and shows line numbers. Add -i to ignore case.",
	"grep -v shows lines that don't match. grep -c counts matching lines.",
	"watch -n 2 cmd reruns a command every 2 seconds. -d highlights what changed.",
	"column -t lines up messy whitespace-separated output into a neat table.",
	"In less and man: /word searches, n finds the next hit, G jumps to the end, q quits.",
	"Inside less, press F to follow a growing file like tail -f.",
	"man -k word searches the names and one-line descriptions of all man pages for word.",
	"tldr tar shows short, example-first help for tar.",
	"free -h and df -h show memory and disk space in human-friendly units.",
	"lsblk -f shows your drives, partitions, filesystems and where they're mounted.",
	"ip -br a prints one tidy line per network interface with its addresses.",
	"cal -3 shows last month, this month and next month side by side.",
	"nproc prints how many processing units (CPU threads) you can use.",
	// pacman, systemd
	"pacman -Qo /usr/bin/ls tells you which package owns a file.",
	"pacman -Qi name shows a package's version, size and dependencies.",
	"pacman -Qe lists explicitly installed packages: yours plus the ones Omarchy installed.",
	"pacman -Qdt lists orphans: dependencies nothing needs any more.",
	"systemctl --failed lists system units that failed. Add --user for your own.",
	"journalctl -b -p err shows errors, and anything worse, from this boot.",
	"journalctl -fu name follows one service's log live.",
	// Omarchy desktop (default bindings)
	"super+k shows every Omarchy keybinding.",
	"super+space opens the Omarchy menu.",
	"super+return opens a terminal.",
	"super+w closes the focused window.",
	"super+1 to super+9 switch workspaces. Add shift to send the window there.",
	"super+t toggles a window between tiled and floating.",
	"super+f makes the focused window full screen.",
	"super+c and super+v are Omarchy's universal copy and paste.",
	"super+ctrl+v opens the clipboard manager.",
	"super+escape opens the system menu: lock, reboot, shut down.",
	"super+ctrl+t opens the theme menu. omalearn follows the theme live.",
	"super+s toggles the scratchpad, a hidden workspace. super+alt+s sends a window there.",
	"Print takes a screenshot.",
	"omarchy commands lists everything the omarchy command can do.",
	"omarchy theme list shows your themes; omarchy theme set \"Tokyo Night\" applies one.",
}

// Tip returns a random genuinely useful tip.
func Tip(seed int64) string { return pick(Tips, seed) }
