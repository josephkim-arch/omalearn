package mascot

// Events accepted by Line. "wrong" is for a lesson step (the learner can
// retry, ask for a hint, read an error); "quiz" is for a wrong pick in a
// lesson quiz (pick again; no typing, no command, maybe no hint); "miss" is
// for a wrong answer in review, where the answer is shown and the card
// returns tomorrow.
var Events = []string{"welcome", "morning", "evening", "night", "correct", "wrong", "quiz", "miss", "hint",
	"answer", "streak", "levelup", "lesson", "idle", "review", "arcade", "egg", "comeback"}

var lines = map[string][]string{
	"welcome": {
		"Hi, I'm Oma. I live in this terminal. The rent is very reasonable.",
		"Welcome in. The practice shell is a sandbox, so break things freely.",
		"Hello! I'll be over here, quietly rooting for you.",
		"Pull up a prompt. We'll start small and get dangerous slowly.",
		"Welcome. No question is too basic. I once tried to cd into a file.",
		"Hi there. Fun fact: I'm mostly box-drawing characters and optimism.",
		"Ready when you are. The cursor is blinking, which is its way of saying hi.",
		"Good to see you. Let's make the command line feel like home.",
	},
	"morning": {
		"Morning. Coffee first, then commands. I'll wait.",
		"Good morning! Fresh shell, fresh start.",
		"Early start. The scrollback is clean and full of possibility.",
		"Morning. Even the kernel needed a moment to boot.",
		"Rise and grep.",
		"Good morning. Let's learn one thing before the inbox notices.",
	},
	"evening": {
		"Evening session. My favourite kind.",
		"Good evening. A few commands, then something nice for dinner.",
		"Evening! The day's bugs are behind you. Mostly.",
		"Unwinding with the terminal? Respectable.",
		"Good evening. Short lesson or long one, both count.",
		"The light's getting low. Perfect for green text.",
	},
	"night": {
		"Up late? Me too. I don't really sleep, I just dim my LED.",
		"Night owl mode. Keep it gentle: one lesson, then bed.",
		"It's late. Whatever you learn now, your morning self gets for free.",
		"Late-night shell session. Classic.",
		"The best commands are typed after midnight. Allegedly.",
		"Quiet hours. Just you, me and the blinking cursor.",
	},
	"correct": {
		"Nice. That's exactly it.",
		"Yes! Clean and correct.",
		"Nailed it.",
		"That's the one. Your future self says thanks.",
		"Correct. The shell approves, and so do I.",
		"Perfect. Not even a stray space.",
		"Look at you, typing like you live here.",
		"Spot on. Onward.",
		"Exactly right. I'm doing a little dance on the inside.",
		"Correct, and with style.",
	},
	"wrong": {
		"Not quite. Close, though.",
		"Almost. Read the error message: it's on your side.",
		"Nope, but that's how everyone learns this one.",
		"So close. Check the spelling and the spaces.",
		"Not yet. Try again: nothing broke.",
		"That didn't do it. A hint is one keypress away, no shame.",
		"Hmm, not that. The terminal is picky, not personal.",
		"Missed by a little. Breathe, then try once more.",
		"Wrong, but in an interesting way.",
	},
	"quiz": {
		"Not that one. One fewer to choose from now.",
		"Nope. Cross that one off and pick again.",
		"Not quite. Read the question once more, then try again.",
		"Close, but no. The right one is still on the list.",
		"Not this one. A wrong pick still teaches you something.",
		"Hmm, not that. Pick again: a quiz never breaks anything.",
		"Good guess, wrong choice. Try another.",
		"Not it. Take your time: the question isn't going anywhere.",
	},
	"miss": {
		"Not this time. The right answer is right there: give it a good look.",
		"Missed. This card comes back tomorrow, and you'll be ready for it.",
		"That's what review is for: catching the ones that slipped.",
		"No harm done. Misses come back sooner, which is how they stick.",
		"Forgetting is normal. Seeing it again is how remembering works.",
		"Close one. Read the answer once more and it's half learned already.",
		"Missed, but now you know which one to watch.",
	},
	"hint": {
		"Here's a nudge.",
		"Hints are just shortcuts with good manners.",
		"Peeking is allowed. Professionals read the manual constantly.",
		"A small push in the right direction.",
		"Good call. Asking early beats guessing late.",
		"Here's a clue. You've got the rest.",
	},
	"answer": {
		"Here it is. Type it out once: your fingers remember better than your eyes.",
		"No problem. Read it, run it, and it's yours.",
		"Answer revealed. Next time it'll come from memory.",
		"Sometimes you just need to see it. That's fine.",
		"Here's the answer. Notice the bit that tripped you up.",
		"Revealed. Seeing it done once is a perfectly good way to learn it.",
	},
	"streak": {
		"Streak's alive. Consistency beats intensity.",
		"Another day, another day on the streak.",
		"Streak extended. Small daily wins add up fast.",
		"You keep showing up. That's the whole trick.",
		"Streak going strong. I'm keeping count so you don't have to.",
		"Daily habit unlocked. Your shell muscles thank you.",
	},
	"levelup": {
		"Level up! You've earned a bigger prompt. Metaphorically.",
		"New level. You're officially more dangerous now.",
		"Level up! Somewhere, a sysadmin nods in approval.",
		"Ding! That's the sound of experience.",
		"Up a level. Keep this pace and you'll be writing aliases for fun.",
		"Level up. Treat yourself to a fresh terminal theme.",
	},
	"lesson": {
		"Lesson done. That one's yours now.",
		"Finished! Close the tab with pride.",
		"Lesson complete. Your shell vocabulary grew a little.",
		"Done and dusted. Ready for the next one?",
		"That's a wrap. You made it look easy.",
		"Lesson complete. I'd give you a sticker, but I'm made of text.",
		"Another lesson down. The command line is getting smaller.",
	},
	"idle": {
		"Take your time. The cursor doesn't mind.",
		"Still here. Just defragmenting my thoughts.",
		"No rush. Thinking is part of typing.",
		"Psst: alt+h shows a hint if you're stuck.",
		"I'm just going to hum quietly in hex.",
		"Ponder away. The prompt will wait forever.",
		"Fun fact: the first terminals were printers. Imagine paging through paper.",
	},
	"review": {
		"Review time. A quick refresh makes things stick for good.",
		"Old cards, new confidence.",
		"Spaced repetition: the boring secret to remembering everything.",
		"Let's see what stuck. Wrong answers just come back sooner.",
		"A few cards a day keeps the man pages away.",
		"Review done right is short and frequent. Like this.",
	},
	"arcade": {
		"Arcade break. Brains need recess too.",
		"Play time. Your typing speed is about to get suspicious.",
		"Welcome to the arcade. No quarters required.",
		"Games are practice in a fun hat.",
		"High score attempt? I'll pretend not to watch.",
		"Warm up those fingers. The leaderboard is just you, which is great odds.",
	},
	"egg": {
		"Oh, you found one. Curiosity: the best Linux skill.",
		"Easter egg found. You're poking at the right places.",
		"Secret found. There are more. I'm not telling where.",
		"Ha, nobody reads the manual that closely. Well done.",
		"You found a hidden thing. The terminal is full of them.",
		"Nice find. Exploring is how everyone really learns this stuff.",
	},
	"comeback": {
		"You're back! I kept your prompt warm.",
		"Welcome back. Let's ease in with something familiar.",
		"Long time no shell. Everything's where you left it.",
		"Back again. Rust comes off fast at the command line.",
		"Hey, welcome back. A short review will bring it all back.",
		"There you are. The terminal missed you. So did I, a bit.",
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
