// Package lesson loads and validates the embedded curriculum.
package lesson

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
)

type Track struct {
	ID      string `toml:"id"`
	Title   string `toml:"title"`
	Icon    string `toml:"icon"`
	Blurb   string `toml:"blurb"`
	Level   string `toml:"level"`
	Lessons []*Lesson
}

type Cmd struct {
	Name    string `toml:"name"`
	Usage   string `toml:"usage"`
	Desc    string `toml:"desc"`
	Example string `toml:"example"`
	Lesson  *Lesson
}

type Check struct {
	Type    string `toml:"type"`
	Path    string `toml:"path"`
	Dir     *bool  `toml:"dir"`
	Text    string `toml:"text"`
	Pattern string `toml:"pattern"`
	Mode    string `toml:"mode"`
	Msg     string `toml:"msg"`
}

type Step struct {
	Kind    string   `toml:"kind"`
	Prompt  string   `toml:"prompt"`
	Note    string   `toml:"note"`
	Hint    string   `toml:"hint"`
	Answer  string   `toml:"answer"`
	Explain string   `toml:"explain"`
	Setup   []string `toml:"setup"`
	Checks  []Check  `toml:"check"`
	Accept  []string `toml:"accept"`
	Choices []string `toml:"choices"`
	Correct int      `toml:"correct"`
	Why     []string `toml:"why"`
	Command string   `toml:"command"`
	Card    *bool    `toml:"card"`

	acceptRe []*regexp.Regexp
}

type Lesson struct {
	ID      string `toml:"id"`
	Title   string `toml:"title"`
	Level   string `toml:"level"`
	Summary string `toml:"summary"`
	Intro   string `toml:"intro"`
	Cmds    []Cmd  `toml:"cmd"`
	Steps   []Step `toml:"step"`
	Track   *Track
	File    string
}

type Curriculum struct {
	Tracks []*Track
	byID   map[string]*Lesson
}

// IsCard reports whether a completed step becomes a review card.
func (s *Step) IsCard() bool {
	if s.Kind != "quiz" && s.Kind != "type" {
		return false
	}
	if s.Card != nil {
		return *s.Card
	}
	return true
}

var spaces = regexp.MustCompile(`\s+`)

// NormalizeCmd trims and collapses whitespace in a typed command.
func NormalizeCmd(s string) string { return spaces.ReplaceAllString(strings.TrimSpace(s), " ") }

// Accepts reports whether a typed command satisfies a `type` step.
func (s *Step) Accepts(input string) bool {
	in := NormalizeCmd(input)
	for _, re := range s.acceptRe {
		if re.MatchString(in) {
			return true
		}
	}
	return in == NormalizeCmd(s.Answer)
}

// CardID identifies a step for spaced repetition.
func CardID(l *Lesson, i int) string { return fmt.Sprintf("%s#%d", l.ID, i) }

func (c *Curriculum) Lesson(id string) *Lesson { return c.byID[id] }

// Step resolves a card id back to its lesson and step.
func (c *Curriculum) Step(cardID string) (*Lesson, int, bool) {
	id, n, ok := strings.Cut(cardID, "#")
	if !ok {
		return nil, 0, false
	}
	l := c.byID[id]
	var i int
	if l == nil || func() bool { _, err := fmt.Sscanf(n, "%d", &i); return err != nil }() || i < 0 || i >= len(l.Steps) {
		return nil, 0, false
	}
	return l, i, true
}

// AllCmds returns every cheat-sheet entry in curriculum order.
func (c *Curriculum) AllCmds() []*Cmd {
	var out []*Cmd
	for _, t := range c.Tracks {
		for _, l := range t.Lessons {
			for i := range l.Cmds {
				out = append(out, &l.Cmds[i])
			}
		}
	}
	return out
}

var checkTypes = map[string][]string{
	"path_exists":         {"path"},
	"path_absent":         {"path"},
	"file_contains":       {"path", "text"},
	"file_regex":          {"path", "pattern"},
	"file_mode":           {"path", "mode"},
	"output_contains":     {"text"},
	"output_regex":        {"pattern"},
	"command_regex":       {"pattern"},
	"output_not_contains": {"text"},
	"output_not_regex":    {"pattern"},
	"cwd":                 {},
}

// Load parses tracks.toml and every lesson under root.
func Load(fsys fs.FS, root string) (*Curriculum, error) {
	var tf struct {
		Track []*Track `toml:"track"`
	}
	b, err := fs.ReadFile(fsys, path.Join(root, "tracks.toml"))
	if err != nil {
		return nil, err
	}
	if _, err := toml.Decode(string(b), &tf); err != nil {
		return nil, fmt.Errorf("tracks.toml: %w", err)
	}
	c := &Curriculum{Tracks: tf.Track, byID: map[string]*Lesson{}}
	var errs []string
	for _, t := range c.Tracks {
		dir := path.Join(root, t.ID)
		ents, err := fs.ReadDir(fsys, dir)
		if err != nil {
			continue
		}
		names := []string{}
		for _, e := range ents {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".toml") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, n := range names {
			f := path.Join(dir, n)
			b, err := fs.ReadFile(fsys, f)
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			l := &Lesson{}
			md, err := toml.Decode(string(b), l)
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", f, err))
				continue
			}
			for _, k := range md.Undecoded() {
				errs = append(errs, fmt.Sprintf("%s: unknown key %q", f, k.String()))
			}
			l.Track, l.File = t, f
			if e := validate(l); len(e) > 0 {
				for _, x := range e {
					errs = append(errs, fmt.Sprintf("%s: %s", f, x))
				}
				continue
			}
			if c.byID[l.ID] != nil {
				errs = append(errs, fmt.Sprintf("%s: duplicate id %s", f, l.ID))
				continue
			}
			for i := range l.Cmds {
				l.Cmds[i].Lesson = l
			}
			c.byID[l.ID] = l
			t.Lessons = append(t.Lessons, l)
		}
	}
	if len(errs) > 0 {
		return c, fmt.Errorf("%d lesson error(s):\n  %s", len(errs), strings.Join(errs, "\n  "))
	}
	return c, nil
}

func validate(l *Lesson) []string {
	var e []string
	if l.ID == "" || l.Title == "" {
		e = append(e, "missing id or title")
	}
	if len(l.Steps) == 0 {
		e = append(e, "no steps")
	}
	for i := range l.Steps {
		s := &l.Steps[i]
		at := fmt.Sprintf("step %d (%s)", i+1, s.Kind)
		if s.Prompt == "" {
			e = append(e, at+": empty prompt")
		}
		if s.Card != nil && *s.Card && s.Kind != "quiz" && s.Kind != "type" {
			e = append(e, at+": card = true is only valid for quiz and type steps")
		}
		if s.Kind != "quiz" && len(s.Why) > 0 {
			e = append(e, at+": why is only valid for quiz steps")
		}
		switch s.Kind {
		case "read":
		case "do":
			if len(s.Checks) == 0 || s.Answer == "" {
				e = append(e, at+": needs answer and at least one check")
			}
			for _, ch := range s.Checks {
				req, ok := checkTypes[ch.Type]
				if !ok {
					e = append(e, fmt.Sprintf("%s: unknown check %q", at, ch.Type))
					continue
				}
				for _, r := range req {
					if (r == "path" && ch.Path == "") || (r == "text" && ch.Text == "") ||
						(r == "pattern" && ch.Pattern == "") || (r == "mode" && ch.Mode == "") {
						e = append(e, fmt.Sprintf("%s: check %s needs %s", at, ch.Type, r))
					}
				}
				if ch.Pattern != "" {
					if _, err := regexp.Compile(ch.Pattern); err != nil {
						e = append(e, fmt.Sprintf("%s: bad pattern: %v", at, err))
					}
				}
			}
		case "type":
			if s.Answer == "" || len(s.Accept) == 0 {
				e = append(e, at+": needs answer and accept")
			}
			for _, a := range s.Accept {
				re, err := regexp.Compile(a)
				if err != nil {
					e = append(e, fmt.Sprintf("%s: bad accept: %v", at, err))
					continue
				}
				s.acceptRe = append(s.acceptRe, re)
			}
			if len(s.acceptRe) == len(s.Accept) && !s.Accepts(s.Answer) {
				e = append(e, at+": accept does not match answer")
			}
		case "quiz":
			if len(s.Choices) < 2 || s.Correct < 0 || s.Correct >= len(s.Choices) {
				e = append(e, at+": needs >=2 choices and a valid correct index")
			} else if len(s.Why) > 0 {
				if len(s.Why) != len(s.Choices) {
					e = append(e, fmt.Sprintf("%s: why has %d entries, want %d (one per choice)", at, len(s.Why), len(s.Choices)))
				} else {
					if s.Why[s.Correct] != "" {
						e = append(e, fmt.Sprintf("%s: why[%d] (the correct choice) must be empty", at, s.Correct))
					}
					for wi, w := range s.Why {
						if strings.ContainsAny(w, "\r\n") {
							e = append(e, fmt.Sprintf("%s: why[%d] must be single-line", at, wi))
						}
						if n := utf8.RuneCountInString(w); n > 96 {
							e = append(e, fmt.Sprintf("%s: why[%d] exceeds 96 runes (%d)", at, wi, n))
						}
					}
				}
			}
		case "explore":
			if s.Command == "" {
				e = append(e, at+": needs command")
			}
		default:
			e = append(e, at+": unknown kind")
		}
	}
	return e
}
