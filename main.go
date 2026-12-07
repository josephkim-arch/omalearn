// omalearn — a terminal tutor for the Omarchy command line.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
	"github.com/josephkim-arch/omalearn/v2/internal/sandbox"
	"github.com/josephkim-arch/omalearn/v2/internal/ui"
)

//go:embed lessons
var lessonsFS embed.FS

var version = "2.0.1"

// options are the parsed command-line flags.
type options struct {
	check, explore, version bool
	only                    string
	intro                   string // "" = per settings, "full" (--intro), "off" (--no-intro)
}

// flags defines the command line on fs (writing into o); full and skip are
// --intro and --no-intro.
func flags(fs *flag.FlagSet, o *options) (full, skip *bool) {
	fs.BoolVar(&o.check, "check", false, "validate every lesson: parse, run each practice answer in a sandbox, run explore commands")
	fs.BoolVar(&o.explore, "explore", true, "with -check, also run explore commands on this host")
	fs.StringVar(&o.only, "only", "", "with -check, only lessons whose id contains this")
	fs.BoolVar(&o.version, "version", false, "print version")
	return fs.Bool("intro", false, "play the full intro, whatever the settings say"),
		fs.Bool("no-intro", false, "skip the intro")
}

// usage prints the flag help.
func usage(w io.Writer) {
	fs := flag.NewFlagSet("omalearn", flag.ContinueOnError)
	flags(fs, &options{})
	fs.SetOutput(w)
	fmt.Fprintln(w, "usage: omalearn [flags]")
	fs.PrintDefaults()
}

// parseArgs parses the command line. It prints nothing (see start).
func parseArgs(args []string) (options, error) {
	var o options
	fs := flag.NewFlagSet("omalearn", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	full, skip := flags(fs, &o)
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	switch {
	case *full && *skip:
		return o, fmt.Errorf("use either --intro or --no-intro")
	case *full:
		o.intro = "full"
	case *skip:
		o.intro = "off"
	}
	return o, nil
}

// start handles what ends the program before anything loads: -h (usage,
// exit 0), a bad command line (one error line and the usage, exit 2) and
// --version. It returns the exit code, or -1 to go on.
func start(args []string, stdout, stderr io.Writer) (options, int) {
	o, err := parseArgs(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		usage(stdout)
		return o, 0
	case err != nil:
		fmt.Fprintln(stderr, "omalearn:", err)
		usage(stderr)
		return o, 2
	case o.version:
		fmt.Fprintln(stdout, "omalearn", version)
		return o, 0
	}
	return o, -1
}

func main() {
	o, code := start(os.Args[1:], os.Stdout, os.Stderr)
	if code >= 0 {
		os.Exit(code)
	}
	cur, err := lesson.Load(lessonsFS, "lessons")
	if o.check {
		os.Exit(runCheck(cur, err, o.explore, o.only))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "omalearn:", err)
		if cur == nil || len(cur.Tracks) == 0 {
			os.Exit(1)
		}
	}
	if !sandbox.Available() {
		fmt.Fprintln(os.Stderr, "omalearn: bubblewrap (bwrap) is required for practice steps: sudo pacman -S bubblewrap")
		os.Exit(1)
	}
	st := progress.Load()
	app := ui.New(cur, st, ui.Config{Version: version, Intro: o.intro, Name: os.Getenv("USER")})
	defer app.Close()
	if _, err := tea.NewProgram(app).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "omalearn:", err)
		os.Exit(1)
	}
	_ = st.Save()
}

var unsafeExplore = regexp.MustCompile(`(^|[\s;&|])(rm|mv|cp|dd|kill|pkill|reboot|poweroff|shutdown|sudo|tee|install|remove|set|restart|stop|start|enable|disable|dispatch|reload|keyword|-S|-R|-U|update)([\s;&|]|$)|>`)

func runCheck(cur *lesson.Curriculum, loadErr error, explore bool, only string) int {
	fails := 0
	if loadErr != nil {
		fmt.Println("LOAD", loadErr)
		fails++
	}
	if cur == nil {
		return 1
	}
	tmp, err := os.MkdirTemp("", "omalearn-check-")
	if err != nil {
		fmt.Println(err)
		return 1
	}
	defer os.RemoveAll(tmp)
	os.Setenv("XDG_CACHE_HOME", tmp)

	nLessons, nSteps, nCmds := 0, 0, 0
	nQuizzes, nQuizWhys := 0, 0
	answerEqExamples := 0
	for _, t := range cur.Tracks {
		for _, l := range t.Lessons {
			nLessons++
			nSteps += len(l.Steps)
			nCmds += len(l.Cmds)
			for i := range l.Steps {
				if l.Steps[i].Kind == "quiz" {
					nQuizzes++
					if len(l.Steps[i].Why) > 0 {
						nQuizWhys++
					}
				}
			}
			if only != "" && !strings.Contains(l.ID, only) {
				continue
			}
			if len(l.Steps) > 0 {
				s0 := &l.Steps[0]
				if s0.Kind == "quiz" {
					fmt.Printf("WARN %s step 1: starts with a quiz\n", l.ID)
				}
				if s0.Kind != "explore" && strings.TrimSpace(s0.Note) == "" {
					fmt.Printf("WARN %s step 1: neither explore nor has a note\n", l.ID)
				}
			}
			cmdExamples := make(map[string]bool, len(l.Cmds))
			for _, c := range l.Cmds {
				if ex := lesson.NormalizeCmd(c.Example); ex != "" {
					cmdExamples[ex] = true
				}
			}
			box, err := sandbox.Open(l.ID)
			if err != nil {
				fmt.Println("FAIL", l.ID, err)
				fails++
				continue
			}
			bad := func(i int, f string, a ...any) {
				fails++
				fmt.Printf("FAIL %s step %d: %s\n", l.ID, i+1, fmt.Sprintf(f, a...))
			}
			for i := range l.Steps {
				s := &l.Steps[i]
				if ans := lesson.NormalizeCmd(s.Answer); ans != "" && cmdExamples[ans] {
					answerEqExamples++
					if only != "" {
						fmt.Printf("WARN %s step %d: answer equals a cmd.example in the same lesson (%q)\n", l.ID, i+1, ans)
					}
				}
				switch s.Kind {
				case "do":
					for _, c := range s.Setup {
						if r := box.Setup(c); r.Code != 0 {
							bad(i, "setup %q exit %d: %s", c, r.Code, strings.TrimSpace(r.Output))
						}
					}
					pre := box.Run(":")
					if box.Passes(s, &pre) {
						fmt.Printf("WARN %s step %d: checks already pass before the answer\n", l.ID, i+1)
					}
					r := box.Run(s.Answer)
					if !box.Passes(s, &r) {
						var failed []string
						for _, ch := range s.Checks {
							if !box.Check(ch, &r) {
								failed = append(failed, ch.Type+":"+ch.Path+ch.Text+ch.Pattern+ch.Mode)
							}
						}
						bad(i, "answer %q does not pass %v (exit %d, cwd ~/%s)\n     output: %s", s.Answer, failed, r.Code, r.Cwd, strings.ReplaceAll(strings.TrimSpace(r.Output), "\n", "\n             "))
					}
				case "explore":
					if unsafeExplore.MatchString(s.Command) && !strings.Contains(s.Command, "--help") {
						fmt.Printf("WARN %s step %d: explore command may not be read-only: %s\n", l.ID, i+1, s.Command)
					}
					if explore {
						out, err := sandbox.Explore(s.Command, 76)
						switch {
						case err != nil && (strings.Contains(err.Error(), "timed out") || strings.Contains(err.Error(), "127")):
							bad(i, "explore %q: %v", s.Command, err)
						case err != nil || strings.TrimSpace(out) == "":
							fmt.Printf("WARN %s step %d: explore %q: err=%v, %d bytes output\n", l.ID, i+1, s.Command, err, len(out))
						}
					}
				}
			}
		}
	}
	if only == "" && answerEqExamples > 0 {
		fmt.Printf("WARN %d step(s) have an answer equal to a cmd.example in the same lesson (run with --only <id> to list)\n", answerEqExamples)
	}
	fmt.Printf("%d tracks, %d lessons, %d steps, %d cheat-sheet commands, %d/%d quiz whys — %d failure(s)\n", len(cur.Tracks), nLessons, nSteps, nCmds, nQuizWhys, nQuizzes, fails)
	if fails > 0 {
		return 1
	}
	return 0
}
