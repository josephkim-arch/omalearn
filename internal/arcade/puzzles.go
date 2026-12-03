package arcade

// Pipeline puzzles. Every pipeline, alternative order and expected output is
// checked by TestPuzzlesRun against the fixtures below with GNU coreutils,
// grep, sed and gawk (all permutations are tried: only the listed orders may
// produce the expected output). Stage notes paraphrase this machine's
// --help / man pages.

type stage struct{ cmd, does string }

type puzzle struct {
	goal   string
	file   string // input shown as a sample
	stages []stage
	alts   [][]int // other accepted orders, as indices into stages
	out    string  // what the pipeline prints
}

var fixtures = map[string]string{
	"access.log": `10.0.0.5 - - [30/Nov/2026:09:02:11 +0000] "GET / HTTP/1.1" 200 5120
192.168.1.20 - - [30/Nov/2026:09:15:42 +0000] "GET /about HTTP/1.1" 200 2048
10.0.0.7 - - [30/Nov/2026:09:31:05 +0000] "GET /admin HTTP/1.1" 404 512
10.0.0.5 - - [30/Nov/2026:13:01:17 +0000] "GET /blog HTTP/1.1" 200 8192
172.16.0.3 - - [30/Nov/2026:13:05:59 +0000] "GET /admin HTTP/1.1" 404 512
192.168.1.20 - - [30/Nov/2026:13:12:30 +0000] "GET /blog HTTP/1.1" 200 8192
10.0.0.7 - - [30/Nov/2026:13:20:44 +0000] "POST /admin HTTP/1.1" 500 128
10.0.0.5 - - [30/Nov/2026:13:33:08 +0000] "GET /old HTTP/1.1" 301 256
10.0.0.9 - - [30/Nov/2026:13:47:21 +0000] "GET /missing HTTP/1.1" 404 512
192.168.1.20 - - [30/Nov/2026:13:58:02 +0000] "GET / HTTP/1.1" 200 5120
10.0.0.5 - - [30/Nov/2026:14:03:36 +0000] "GET /about HTTP/1.1" 200 2048
10.0.0.7 - - [30/Nov/2026:14:10:10 +0000] "GET /admin HTTP/1.1" 500 128
192.168.1.99 - - [30/Nov/2026:14:25:51 +0000] "GET /missing HTTP/1.1" 404 512
192.168.1.20 - - [30/Nov/2026:14:40:13 +0000] "GET /blog HTTP/1.1" 200 8192
172.16.0.3 - - [30/Nov/2026:22:14:27 +0000] "GET / HTTP/1.1" 200 5120
10.0.0.5 - - [30/Nov/2026:22:48:09 +0000] "GET /blog HTTP/1.1" 200 8192
10.0.0.5 - - [01/Dec/2026:13:02:40 +0000] "GET /about HTTP/1.1" 200 2048
10.0.0.9 - - [01/Dec/2026:13:41:03 +0000] "GET /missing HTTP/1.1" 404 512
192.168.1.99 - - [01/Dec/2026:22:05:12 +0000] "GET /blog HTTP/1.1" 200 8192
`,
	"app.log": `2026-11-30 09:12:01 INFO alice login ok
2026-11-30 09:14:22 WARN bob disk 85% full
2026-11-30 09:20:05 ERROR alice timeout talking to db
2026-11-30 10:02:47 INFO bob backup started
2026-11-30 10:30:13 ERROR bob disk full
2026-11-30 11:05:39 INFO carol login ok
2026-11-30 11:45:00 WARN alice slow response 2300 ms
2026-11-30 12:10:31 ERROR carol timeout talking to db
2026-11-30 13:22:18 INFO alice logout
2026-11-30 14:01:55 ERROR alice permission denied on /srv/data
2026-11-30 15:17:42 WARN carol cache miss storm
2026-11-30 16:40:09 ERROR carol queue overflow
2026-11-30 16:52:31 ERROR alice queue still full
2026-11-30 17:03:26 INFO bob backup finished
`,
	"passwd.txt": `root:x:0:0:root:/root:/bin/bash
bin:x:1:1::/:/usr/bin/nologin
daemon:x:2:2::/:/usr/bin/nologin
mail:x:8:12::/var/spool/mail:/usr/bin/nologin
ftp:x:14:11::/srv/ftp:/usr/bin/nologin
http:x:33:33::/srv/http:/usr/bin/nologin
maria:x:1000:1000:Maria:/home/maria:/bin/bash
dev:x:1001:1001:Dev Box:/home/dev:/usr/bin/zsh
alex:x:1002:1002:Alex:/home/alex:/bin/bash
sam:x:1003:1003:Sam:/home/sam:/usr/bin/fish
kim:x:1004:1004:Kim:/home/kim:/usr/bin/zsh
ben:x:1005:1005:Ben:/home/ben:/bin/bash
`,
	"users.csv": `name,age,city,email
Maria,34,Lisbon,Maria@Example.com
Jonas,51,Berlin,jonas@mail.org
Aiko,27,Osaka,aiko@example.com
Lena,45,Vienna,lena@MAIL.org
Omar,62,Cairo,omar@example.com
Ravi,38,Pune,ravi@post.net
Ines,19,Porto,ines@Post.net
`,
	"poem.txt": `The fox and the owl sat up on the hill,
the owl said "Hush", and the fox kept still.
Then the wind came in and the owl took flight,
and the fox ran to the hill, and the owl called goodnight.
`,
	"files.txt": `docs/intro.md
docs/setup.md
src/main.go
src/util.go
src/util_test.go
notes/todo.txt
notes/ideas.md
guide/README.md
assets/logo.png
docs/faq.md
notes/done.txt
`,
	"todo.txt": `buy milk
fix the bike
call mum
back up laptop
write report
`,
	"ps.txt": `USER         PID %CPU %MEM    VSZ   RSS TTY      STAT START   TIME COMMAND
root           1  0.0  0.1  22000 12000 ?        Ss   08:00   0:02 systemd
maria       1201  2.5 12.4 900000 400000 ?       Sl   08:05   3:10 chromium
maria       1302  0.3  1.2  50000 40000 pts/0    Ss   08:06   0:00 bash
maria       1410  9.8  6.1 600000 200000 ?       Sl   08:10   1:45 code
maria       1522  0.1  0.4  30000 15000 pts/1    S+   08:12   0:00 nvim
maria       1633 15.2  3.3 300000 110000 ?       Rl   08:20   4:30 ffmpeg
root         712  0.2  0.9  40000 30000 ?        Ss   08:00   0:01 NetworkManager
maria       1744  0.0  8.7 700000 280000 ?       Sl   08:25   0:50 spotify
`,
	"app.conf": `# app.conf: sample settings
port=8080

# logging
log_level=info
log_file=/var/log/app.log

#cache=off
workers=4
`,
	"words.txt": `Linux
shell
pipe
kernel
Shell
terminal
grep
pipe
filesystem
awk
Kernel
process
`,
}

// Reusable stage notes.
const (
	dSort     = "sort lines (so equal lines end up next to each other)"
	dUniqC    = "uniq -c: merge adjacent equal lines, prefixing each with its count"
	dSortRN   = "sort -rn: numeric sort (-n), reversed (-r): biggest first"
	dSortU    = "sort -u: sort, then output only the first of lines with equal keys: each line once"
	dWcL      = "wc -l: print the newline count, i.e. how many lines arrived"
	dCutIP    = "cut -d' ' -f1: split on spaces, keep field 1 (the client IP)"
	dTailSkip = "tail -n +2: +NUM skips NUM-1 lines at the start, so the header line is dropped"
)

func head(n string) stage {
	return stage{"head -n " + n, "head -n " + n + ": print the first " + lines(n) + " instead of the first 10"}
}

func tail(n string) stage {
	return stage{"tail -n " + n, "tail -n " + n + ": output the last " + lines(n) + " instead of the last 10"}
}

func lines(n string) string {
	if n == "1" {
		return "line"
	}
	return n + " lines"
}

var puzzles = []puzzle{
	{
		goal: "Count requests per IP in access.log and show the top 3 visitors, busiest first.",
		file: "access.log",
		stages: []stage{
			{"cut -d' ' -f1 access.log", dCutIP},
			{"sort", dSort},
			{"uniq -c", dUniqC},
			{"sort -rn", dSortRN},
			head("3"),
		},
		out: "      6 10.0.0.5\n      4 192.168.1.20\n      3 10.0.0.7\n",
	},
	{
		goal: "The 2 most frequent HTTP status codes in access.log, with their counts.",
		file: "access.log",
		stages: []stage{
			{"awk '{print $9}' access.log", "awk: print field 9 of every line (the status code)"},
			{"sort", dSort},
			{"uniq -c", dUniqC},
			{"sort -rn", dSortRN},
			head("2"),
		},
		out: "     11 200\n      5 404\n",
	},
	{
		goal: "The 2 busiest hours of the day in access.log (both days counted together), with request counts.",
		file: "access.log",
		stages: []stage{
			{"cut -d: -f2 access.log", "cut -d: -f2: split on colons, keep field 2 (the hour of the timestamp)"},
			{"sort", dSort},
			{"uniq -c", dUniqC},
			{"sort -rn", dSortRN},
			head("2"),
		},
		out: "      9 13\n      4 14\n",
	},
	{
		goal: "Every IP that requested /admin, each one once, joined on one line with commas.",
		file: "access.log",
		stages: []stage{
			{"grep ' /admin' access.log", "grep: keep only lines matching the pattern \" /admin\""},
			{"cut -d' ' -f1", dCutIP},
			{"sort -u", dSortU},
			{"paste -sd,", "paste -s -d,: paste all lines serially into one, joined by the delimiter , instead of TABs"},
		},
		out: "10.0.0.7,172.16.0.3\n",
	},
	{
		goal: "How many different IPs got a 404 (not found) in access.log?",
		file: "access.log",
		stages: []stage{
			{`grep '" 404 ' access.log`, `grep: keep lines containing '" 404 ', the status right after the request`},
			{"cut -d' ' -f1", dCutIP},
			{"sort -u", dSortU},
			{"wc -l", dWcL},
		},
		out: "4\n",
	},
	{
		goal: "Total bytes sent in successful (status 200) responses in access.log.",
		file: "access.log",
		stages: []stage{
			{"awk '$9 == 200' access.log", "awk: a pattern with no action prints the lines where field 9 is 200"},
			{"awk '{s += $10} END {print s}'", "awk: add field 10 (bytes) of every line, print the sum at the END"},
		},
		out: "62464\n",
	},
	{
		goal: "How many different users ran into an ERROR in app.log?",
		file: "app.log",
		stages: []stage{
			{"grep ERROR app.log", "grep: keep only lines containing ERROR"},
			{"awk '{print $4}'", "awk: print field 4 (the user)"},
			{"sort -u", dSortU},
			{"wc -l", dWcL},
		},
		out: "3\n",
	},
	{
		goal: "The 2 users with the most ERROR lines in app.log, with their counts.",
		file: "app.log",
		stages: []stage{
			{"grep ERROR app.log", "grep: keep only lines containing ERROR"},
			{"awk '{print $4}'", "awk: print field 4 (the user)"},
			{"sort", dSort},
			{"uniq -c", dUniqC},
			{"sort -rn", dSortRN},
			head("2"),
		},
		out: "      3 alice\n      2 carol\n",
	},
	{
		goal: "Just the messages (no date, time, level or user) of the last 3 errors in app.log, newest first.",
		file: "app.log",
		stages: []stage{
			{"grep ERROR app.log", "grep: keep only lines containing ERROR"},
			tail("3"),
			{"tac", "tac: write the lines last line first"},
			{"cut -d' ' -f5-", "cut -d' ' -f5-: keep field 5 to the end of the line"},
		},
		alts: [][]int{{0, 1, 3, 2}, {0, 3, 1, 2}},
		out:  "queue still full\nqueue overflow\npermission denied on /srv/data\n",
	},
	{
		goal: "Show the 2 most recent warnings (WARN) in app.log, newest first.",
		file: "app.log",
		stages: []stage{
			{"grep WARN app.log", "grep: keep only lines containing WARN"},
			{"tail -n 2", "tail -n 2: output the last 2 lines instead of the last 10 (the log is oldest first)"},
			{"tac", "tac: write the lines last line first"},
		},
		out: "2026-11-30 15:17:42 WARN carol cache miss storm\n2026-11-30 11:45:00 WARN alice slow response 2300 ms\n",
	},
	{
		goal: "How many lines of each level (ERROR, INFO, WARN) are in app.log? List the levels alphabetically.",
		file: "app.log",
		stages: []stage{
			{"awk '{print $3}' app.log", "awk: print field 3 (the level)"},
			{"sort", dSort},
			{"uniq -c", dUniqC},
		},
		out: "      6 ERROR\n      5 INFO\n      3 WARN\n",
	},
	{
		goal: "Which login shells are used in passwd.txt, and by how many accounts? Most common first.",
		file: "passwd.txt",
		stages: []stage{
			{"cut -d: -f7 passwd.txt", "cut -d: -f7: split on colons, keep field 7 (the login shell)"},
			{"sort", dSort},
			{"uniq -c", dUniqC},
			{"sort -rn", dSortRN},
		},
		out: "      5 /usr/bin/nologin\n      4 /bin/bash\n      2 /usr/bin/zsh\n      1 /usr/bin/fish\n",
	},
	{
		goal: "Usernames of the accounts whose shell is bash, alphabetically, on one line separated by commas.",
		file: "passwd.txt",
		stages: []stage{
			{"grep '/bin/bash$' passwd.txt", "grep: keep lines ending ($) in /bin/bash"},
			{"cut -d: -f1", "cut -d: -f1: split on colons, keep field 1 (the username)"},
			{"sort", "sort the lines alphabetically"},
			{"paste -sd,", "paste -s -d,: paste all lines serially into one, joined by the delimiter , instead of TABs"},
		},
		alts: [][]int{{0, 2, 1, 3}},
		out:  "alex,ben,maria,root\n",
	},
	{
		goal: "Names of the 3 oldest people in users.csv (the first line is a header).",
		file: "users.csv",
		stages: []stage{
			{"tail -n +2 users.csv", dTailSkip},
			{"sort -t, -k2,2 -rn", "sort -t, -k2,2 -rn: comma-separated, by field 2 only (age), numeric, biggest first"},
			head("3"),
			{"cut -d, -f1", "cut -d, -f1: split on commas, keep field 1 (the name)"},
		},
		alts: [][]int{{0, 1, 3, 2}},
		out:  "Omar\nJonas\nLena\n",
	},
	{
		goal: "The distinct email domains in users.csv, in lower case, sorted.",
		file: "users.csv",
		stages: []stage{
			{"tail -n +2 users.csv", dTailSkip},
			{"cut -d@ -f2", "cut -d@ -f2: split on @, keep field 2 (the domain)"},
			{"tr A-Z a-z", "tr A-Z a-z: translate upper-case letters to lower case"},
			{"sort -u", dSortU},
		},
		alts: [][]int{{0, 2, 1, 3}},
		out:  "example.com\nmail.org\npost.net\n",
	},
	{
		goal: "Print 'city name' for everyone in users.csv, sorted by city, without the header.",
		file: "users.csv",
		stages: []stage{
			{"tail -n +2 users.csv", dTailSkip},
			{"awk -F, '{print $3, $1}'", "awk -F,: fields split on commas; print field 3 (city) then field 1 (name)"},
			{"sort", "sort the lines alphabetically (they now start with the city)"},
		},
		out: "Berlin Jonas\nCairo Omar\nLisbon Maria\nOsaka Aiko\nPorto Ines\nPune Ravi\nVienna Lena\n",
	},
	{
		goal: "The 5 most common words in poem.txt, ignoring upper/lower case, with their counts.",
		file: "poem.txt",
		stages: []stage{
			{"tr A-Z a-z < poem.txt", "tr A-Z a-z: translate upper-case letters to lower case"},
			{`tr -cs 'a-z' '\n'`, "tr -cs: the complement (-c) of the letters a-z becomes newlines, squeezed (-s): one word per line"},
			{"sort", dSort},
			{"uniq -c", dUniqC},
			{"sort -rn", dSortRN},
			head("5"),
		},
		out: "     10 the\n      5 and\n      4 owl\n      3 fox\n      2 hill\n",
	},
	{
		goal: "Which words appear more than once in words.txt, ignoring case?",
		file: "words.txt",
		stages: []stage{
			{"tr A-Z a-z < words.txt", "tr A-Z a-z: translate upper-case letters to lower case"},
			{"sort", dSort},
			{"uniq -d", "uniq -d: only print duplicate lines, one for each group"},
		},
		out: "kernel\npipe\nshell\n",
	},
	{
		goal: "The 3 longest words in words.txt, longest first.",
		file: "words.txt",
		stages: []stage{
			{"awk '{print length, $0}' words.txt", "awk: print each line's length, then the line itself"},
			{"sort -rn", dSortRN},
			head("3"),
			{"cut -d' ' -f2", "cut -d' ' -f2: keep field 2, dropping the length again"},
		},
		alts: [][]int{{0, 1, 3, 2}},
		out:  "filesystem\nterminal\nprocess\n",
	},
	{
		goal: "How many different directories in files.txt hold Markdown (.md) files?",
		file: "files.txt",
		stages: []stage{
			{`grep '\.md$' files.txt`, `grep: keep lines ending ($) in .md (\. is a literal dot)`},
			{`sed 's|/[^/]*$||'`, "sed s|...||: here | is the s command's delimiter, not a pipe. Deletes the last / and everything after it, leaving the directory"},
			{"sort -u", dSortU},
			{"wc -l", dWcL},
		},
		out: "3\n",
	},
	{
		goal: "Which file extensions occur in files.txt, most common first?",
		file: "files.txt",
		stages: []stage{
			{`sed 's/.*\.//' files.txt`, "sed s/.*\\.//: delete everything up to and including the last dot (.* is greedy), leaving the extension"},
			{"sort", dSort},
			{"uniq -c", dUniqC},
			{"sort -rn", dSortRN},
		},
		out: "      5 md\n      3 go\n      2 txt\n      1 png\n",
	},
	{
		goal: "Only the 2nd and 3rd Markdown (.md) files listed in files.txt.",
		file: "files.txt",
		stages: []stage{
			{`grep '\.md$' files.txt`, `grep: keep lines ending ($) in .md (\. is a literal dot)`},
			head("3"),
			tail("2"),
		},
		out: "docs/setup.md\nnotes/ideas.md\n",
	},
	{
		goal: "The account with the highest numeric user ID (UID, field 3) in passwd.txt: just its name.",
		file: "passwd.txt",
		stages: []stage{
			{"sort -t: -k3,3n passwd.txt", "sort -t: -k3,3n: fields split on colons, sort by field 3 only, numerically (smallest first)"},
			tail("1"),
			{"cut -d: -f1", "cut -d: -f1: split on colons, keep field 1 (the username)"},
		},
		alts: [][]int{{0, 2, 1}},
		out:  "ben\n",
	},
	{
		goal: "access.log is in time order. Count the requests per day, without sorting.",
		file: "access.log",
		stages: []stage{
			{"cut -d'[' -f2 access.log", "cut -d'[' -f2: split on [, keep field 2 (the timestamp and the rest)"},
			{"cut -d/ -f1,2", "cut -d/ -f1,2: split on /, keep fields 1 and 2 (day and month)"},
			{"uniq -c", "uniq -c: merge adjacent equal lines, prefixing each with its count (a day's lines are already together)"},
		},
		out: "     16 30/Nov\n      3 01/Dec\n",
	},
	{
		goal: "Command names of the 3 processes using the most memory (%MEM, field 4) in ps.txt.",
		file: "ps.txt",
		stages: []stage{
			{"tail -n +2 ps.txt", dTailSkip},
			{"sort -k4,4 -rn", "sort -k4,4 -rn: by field 4 only (%MEM), numeric, biggest first"},
			head("3"),
			{"awk '{print $11}'", "awk: print field 11 (the command)"},
		},
		alts: [][]int{{0, 1, 3, 2}},
		out:  "chromium\nspotify\ncode\n",
	},
	{
		goal: "Count the real settings in app.conf: skip comment lines (#) and blank lines.",
		file: "app.conf",
		stages: []stage{
			{"grep -v '^#' app.conf", "grep -v '^#': drop the lines that start (^) with # (-v keeps only non-matching lines)"},
			{"grep -v '^$'", "grep -v '^$': drop empty lines (start and end with nothing between)"},
			{"wc -l", dWcL},
		},
		out: "4\n",
	},
}
