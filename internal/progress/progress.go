// Package progress persists completion, XP, streaks and review cards.
package progress

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Leitner box intervals in days; box 0 is "due now".
var intervals = []int{0, 1, 3, 7, 14, 30, 60}

const (
	XPRead    = 2
	XPDo      = 10
	XPType    = 8
	XPQuiz    = 5
	XPExplore = 3
	XPLesson  = 20
	XPReview  = 3
)

type Card struct {
	Box  int    `json:"box"`
	Due  string `json:"due"` // YYYY-MM-DD
	Seen int    `json:"seen"`
	Miss int    `json:"miss"`
}

type State struct {
	Done       map[string][]bool `json:"done"` // lesson id -> per-step completion
	Finished   map[string]string `json:"finished"`
	XP         int               `json:"xp"`
	Streak     int               `json:"streak"`
	Best       int               `json:"best"`
	LastActive string            `json:"last_active"`
	Cards      map[string]*Card  `json:"cards"`
	LastLesson string            `json:"last_lesson"`
	Days       map[string]int    `json:"days"` // date -> xp earned

	// Added for omalearn engagement features; all optional in old files.
	Stats      map[string]int    `json:"stats,omitempty"`       // counters, see Stat
	Unlocks    map[string]string `json:"unlocks,omitempty"`     // achievement id -> date unlocked
	TracksDone map[string]string `json:"tracks_done,omitempty"` // track id -> date finished
	Hinted     map[string]bool   `json:"hinted,omitempty"`      // track ids where a hint/answer was revealed
	Scores     map[string]*Score `json:"scores,omitempty"`      // arcade game id -> scores
	Eggs       map[string]string `json:"eggs,omitempty"`        // egg id -> date found
	DailyDate  string            `json:"daily_date,omitempty"`  // date the daily challenge was last completed
	LastSeen   string            `json:"last_seen,omitempty"`   // date of the last launch
	Settings   Settings          `json:"settings"`

	path string
	now  func() time.Time

	// session-only
	launched    bool
	firstRun    bool
	away        int                  // whole days since the previous launch (0 if unknown)
	lessonStart map[string]time.Time // lesson id -> start time, armed by "lesson_start"
}

func Dir() string {
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "omalearn")
	}
	return filepath.Join(os.Getenv("HOME"), ".local/state/omalearn")
}

// oldPaths are where the app kept progress under its old name (lil), most
// specific first: beside Dir() (so under $XDG_STATE_HOME when that is set),
// then the default location under $HOME.
func oldPaths() []string {
	ps := []string{filepath.Join(filepath.Dir(Dir()), "lil", "progress.json")}
	if h := filepath.Join(os.Getenv("HOME"), ".local/state/lil/progress.json"); h != ps[0] {
		ps = append(ps, h)
	}
	return ps
}

// Load reads the progress file. When there is none yet, progress saved under
// the app's old name is carried over (read only: the old file is never
// changed; the next Save writes the new location).
func Load() *State {
	s := &State{path: filepath.Join(Dir(), "progress.json"), now: time.Now, Settings: DefaultSettings()}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		for _, p := range oldPaths() {
			if b, err = os.ReadFile(p); err == nil {
				break
			}
		}
	}
	if err == nil {
		_ = json.Unmarshal(b, s)
	}
	if s.Done == nil {
		s.Done = map[string][]bool{}
	}
	if s.Finished == nil {
		s.Finished = map[string]string{}
	}
	if s.Cards == nil {
		s.Cards = map[string]*Card{}
	}
	if s.Days == nil {
		s.Days = map[string]int{}
	}
	s.upgrade()
	return s
}

func (s *State) Save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *State) today() string { return s.now().Format("2006-01-02") }

// CurrentStreak is the streak as of today (0 if a day was missed).
func (s *State) CurrentStreak() int {
	if s.LastActive == "" {
		return 0
	}
	last, _ := time.Parse("2006-01-02", s.LastActive)
	today, _ := time.Parse("2006-01-02", s.today())
	if today.Sub(last) > 24*time.Hour {
		return 0
	}
	return s.Streak
}

func (s *State) touch(xp int) {
	t := s.today()
	if s.LastActive != t {
		if s.CurrentStreak() > 0 {
			s.Streak++
		} else {
			s.Streak = 1
		}
		s.LastActive = t
	}
	if s.Streak > s.Best {
		s.Best = s.Streak
	}
	s.XP += xp
	s.Days[t] += xp
}

// StepDone reports whether step i of the lesson is complete.
func (s *State) StepDone(id string, i int) bool {
	d := s.Done[id]
	return i < len(d) && d[i]
}

// CompleteStep records a step; returns XP gained (0 if already done).
func (s *State) CompleteStep(id string, i, n, xp int, card string) int {
	d := s.Done[id]
	for len(d) < n {
		d = append(d, false)
	}
	s.Done[id] = d
	s.LastLesson = id
	if d[i] {
		return 0
	}
	d[i] = true
	if card != "" {
		if _, ok := s.Cards[card]; !ok {
			s.Cards[card] = &Card{Box: 1, Due: s.addDays(intervals[1])}
		}
	}
	all := true
	for _, v := range d {
		all = all && v
	}
	if all && s.Finished[id] == "" {
		s.Finished[id] = s.today()
		xp += XPLesson
	}
	s.touch(xp)
	return xp
}

// Count returns completed steps of a lesson.
func (s *State) Count(id string) int {
	c := 0
	for _, v := range s.Done[id] {
		if v {
			c++
		}
	}
	return c
}

func (s *State) ResetLesson(id string) {
	delete(s.Done, id)
	delete(s.Finished, id)
}

func (s *State) addDays(n int) string { return s.now().AddDate(0, 0, n).Format("2006-01-02") }

// Due returns card ids due today or earlier, most-missed first.
func (s *State) Due() []string {
	t := s.today()
	var ids []string
	for id, c := range s.Cards {
		if c.Due <= t {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := s.Cards[ids[i]], s.Cards[ids[j]]
		if a.Box != b.Box {
			return a.Box < b.Box
		}
		return ids[i] < ids[j]
	})
	return ids
}

// Review grades a card: right promotes it, wrong sends it back to box 1.
func (s *State) Review(id string, right bool) int {
	c := s.Cards[id]
	if c == nil {
		return 0
	}
	c.Seen++
	xp := 0
	if right {
		if c.Box < len(intervals)-1 {
			c.Box++
		}
		xp = XPReview
	} else {
		c.Miss++
		c.Box = 1
	}
	c.Due = s.addDays(intervals[c.Box])
	s.touch(xp)
	return xp
}

// Week returns XP per day for the last 7 days, oldest first.
func (s *State) Week() []int {
	out := make([]int, 7)
	for i := 0; i < 7; i++ {
		out[i] = s.Days[s.now().AddDate(0, 0, i-6).Format("2006-01-02")]
	}
	return out
}

// Level derives a level and progress-to-next from total XP.
func (s *State) Level() (lvl int, frac float64) {
	need, xp := 100, s.XP
	lvl = 1
	for xp >= need {
		xp -= need
		lvl++
		need += 50
	}
	return lvl, float64(xp) / float64(need)
}
