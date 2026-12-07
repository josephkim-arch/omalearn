// Package progress persists completion, XP, streaks and review cards.
package progress

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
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
	Rev        int               `json:"rev,omitempty"`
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
		if json.Unmarshal(b, s) != nil {
			backup := s.path + ".corrupt"
			if os.MkdirAll(filepath.Dir(backup), 0o755) == nil {
				if f, ferr := os.OpenFile(backup, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644); ferr == nil {
					_, _ = f.Write(b)
					_ = f.Close()
				}
			}
			s = &State{path: s.path, now: time.Now, Settings: DefaultSettings(), Rev: currentRev}
		}
	} else {
		s.Rev = currentRev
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
	s.ensure()
	if n <= 0 || i < 0 || i >= n {
		return 0
	}
	d := s.Done[id]
	if len(d) > n {
		d = d[:n:n]
	}
	for len(d) < n {
		d = append(d, false)
	}
	s.Done[id] = d
	s.LastLesson = id
	if d[i] {
		return 0
	}
	d[i] = true
	if card != "" && s.Cards[card] == nil {
		s.Cards[card] = &Card{Box: 1, Due: s.addDays(intervals[1])}
	}
	all := true
	for _, v := range d[:n] {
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

func clampBox(box int) int {
	if box < 0 {
		return 0
	}
	if box >= len(intervals) {
		return len(intervals) - 1
	}
	return box
}

// IntervalDays returns the Leitner review interval in days for a box index,
// clamped to [0, len(intervals)-1].
func IntervalDays(box int) int {
	return intervals[clampBox(box)]
}

// DeckSummary summarises the active review deck.
type DeckSummary struct {
	Total, Due, NextDays, NextCount int
	Boxes                           [7]int
}

// DeckSummary counts valid cards across Leitner boxes, how many are due today
// or earlier, and the earliest future due day offset and card count. If valid
// is nil, every card is counted.
func (s *State) DeckSummary(valid func(id string) bool) DeckSummary {
	s.ensure()
	today := s.today()
	var ds DeckSummary
	for id, c := range s.Cards {
		if c == nil || (valid != nil && !valid(id)) {
			continue
		}
		ds.Total++
		ds.Boxes[clampBox(c.Box)]++
		if c.Due <= today {
			ds.Due++
			continue
		}
		days := dayDiff(today, c.Due)
		if days <= 0 {
			continue
		}
		if ds.NextDays == 0 || days < ds.NextDays {
			ds.NextDays = days
			ds.NextCount = 1
		} else if days == ds.NextDays {
			ds.NextCount++
		}
	}
	return ds
}

func (s *State) sortCards(ids []string) {
	sort.Slice(ids, func(i, j int) bool {
		a, b := s.Cards[ids[i]], s.Cards[ids[j]]
		if a.Box != b.Box {
			return a.Box < b.Box
		}
		if a.Due != b.Due {
			return a.Due < b.Due
		}
		if a.Miss != b.Miss {
			return a.Miss > b.Miss
		}
		return ids[i] < ids[j]
	})
}

// Due returns card ids due today or earlier: lowest box, oldest due, most
// missed, then id.
func (s *State) Due() []string {
	s.ensure()
	t := s.today()
	var ids []string
	for id, c := range s.Cards {
		if c != nil && c.Due <= t {
			ids = append(ids, id)
		}
	}
	s.sortCards(ids)
	return ids
}

// PracticeAhead returns up to limit valid non-due card ids, lowest box and
// soonest due first (then most missed, then id), for optional practice-ahead
// drills without advancing boxes. If valid is nil, every non-due card qualifies.
func (s *State) PracticeAhead(valid func(id string) bool, limit int) []string {
	s.ensure()
	if limit <= 0 {
		return nil
	}
	t := s.today()
	var ids []string
	for id, c := range s.Cards {
		if c == nil || (valid != nil && !valid(id)) {
			continue
		}
		if c.Due > t {
			ids = append(ids, id)
		}
	}
	s.sortCards(ids)
	if len(ids) > limit {
		ids = ids[:limit]
	}
	return ids
}

// CardInfo returns a card's current Leitner box (clamped) and its review
// interval in days.
func (s *State) CardInfo(id string) (box int, interval int, ok bool) {
	c := s.Cards[id]
	if c == nil {
		return 0, 0, false
	}
	b := clampBox(c.Box)
	return b, intervals[b], true
}

// Review grades a card: right promotes it, wrong sends it back to box 1.
func (s *State) Review(id string, right bool) int {
	c := s.Cards[id]
	if c == nil {
		return 0
	}
	s.ensure()
	c.Box = clampBox(c.Box)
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
	c.Box = clampBox(c.Box)
	c.Due = s.addDays(intervals[c.Box])
	s.touch(xp)
	return xp
}

type stepRemoval struct {
	oldLen       int
	removed      []int // sorted ascending, 0-based old step indices
	oldOnlyCards []int // 0-based old card indices that are not valid new card indices
}

// rev1Removals records lessons whose 0.2.0 `read` steps were removed in 0.3.0
// (progress revision 0 -> 1). Any future removal, insertion before existing
// steps, or reordering of lesson steps requires a new Rev and migration pass.
const currentRev = 1

var rev1Removals = map[string]stepRemoval{
	"basics-01-navigate":     {oldLen: 7, removed: []int{0}, oldOnlyCards: []int{5}},
	"basics-04-file-types":   {oldLen: 7, removed: []int{0}, oldOnlyCards: []int{4}},
	"perms-01-reading":       {oldLen: 7, removed: []int{0}, oldOnlyCards: []int{3}},
	"perms-02-chmod":         {oldLen: 7, removed: []int{0}, oldOnlyCards: []int{3}},
	"pipes-03-chaining":      {oldLen: 7, removed: []int{0}, oldOnlyCards: []int{3, 5}},
	"procs-02-signals":       {oldLen: 7, removed: []int{0}, oldOnlyCards: []int{3, 5}},
	"procs-03-jobs":          {oldLen: 7, removed: []int{0}, oldOnlyCards: []int{5}},
	"procs-04-monitor":       {oldLen: 7, removed: []int{0}, oldOnlyCards: []int{2, 4}},
	"pipes-01-pipe":          {oldLen: 6, removed: []int{0}, oldOnlyCards: []int{3}},
	"pacman-01-query":        {oldLen: 8, removed: []int{0}, oldOnlyCards: []int{2, 5, 7}},
	"sedawk-04-surgery":      {oldLen: 8, removed: []int{0}, oldOnlyCards: []int{4}},
	"basics-03-help":         {oldLen: 8, removed: []int{0, 5}, oldOnlyCards: []int{2, 6}},
	"perms-04-scripts-umask": {oldLen: 7, removed: []int{4}},
}

// Migrate updates persisted step progress and review cards to match the current
// curriculum layout. steps maps lesson ID -> current step count. Safe on zero
// States and idempotent across repeated calls.
func (s *State) Migrate(steps map[string]int) {
	s.ensure()
	if s.Rev < 1 {
		for id, m := range rev1Removals {
			hadOldLen := len(s.Done[id]) == m.oldLen
			if hadOldLen {
				s.Done[id] = dropIndices(s.Done[id], m.removed)
			}
			newLen := m.oldLen - len(m.removed)
			if hadOldLen || (len(s.Done[id]) == 0 && (s.Finished[id] != "" || s.hasAnyCard(id))) || s.hasOldCard(id, newLen, m) {
				s.remapLessonCards(id, m.removed)
			}
		}
		s.migrateText01Viewing()
		s.Rev = 1
	}

	for id, d := range s.Done {
		n := steps[id]
		if n <= 0 || len(d) == 0 {
			continue
		}
		if len(d) > n {
			d = d[:n:n]
			s.Done[id] = d
		} else if len(d) < n {
			for len(d) < n {
				d = append(d, false)
			}
			s.Done[id] = d
		}
		all := true
		for _, v := range d {
			if !v {
				all = false
				break
			}
		}
		if all && s.Finished[id] == "" {
			s.Finished[id] = s.today()
		}
	}
}

func (s *State) migrateText01Viewing() {
	const id = "text-01-viewing"
	const cardID = "text-01-viewing#1"
	if s.Finished[id] != "" {
		if d := s.Done[id]; len(d) > 1 {
			d[1] = true
		}
		if s.Cards[cardID] == nil {
			s.Cards[cardID] = &Card{Box: 1, Due: s.addDays(intervals[1])}
		}
		return
	}
	if d := s.Done[id]; len(d) > 1 && s.Cards[cardID] == nil {
		d[1] = false
	}
}

func dropIndices(d []bool, removed []int) []bool {
	out := make([]bool, 0, len(d))
	r := 0
	for i, v := range d {
		if r < len(removed) && removed[r] == i {
			r++
			continue
		}
		out = append(out, v)
	}
	return out
}

func remapIndex(idx int, removed []int) (int, bool) {
	if idx < 0 {
		return -1, false
	}
	shift := 0
	for _, r := range removed {
		if idx == r {
			return -1, false
		}
		if r < idx {
			shift++
		}
	}
	return idx - shift, true
}

func parseCardKey(k string) (string, int, bool) {
	lid, tail, ok := strings.Cut(k, "#")
	if !ok || lid == "" || tail == "" {
		return "", 0, false
	}
	idx, err := strconv.Atoi(tail)
	if err != nil || idx < 0 || strconv.Itoa(idx) != tail {
		return "", 0, false
	}
	return lid, idx, true
}

func (s *State) hasAnyCard(id string) bool {
	for k := range s.Cards {
		if lid, _, ok := parseCardKey(k); ok && lid == id {
			return true
		}
	}
	return false
}

func (s *State) hasOldCard(id string, newLen int, m stepRemoval) bool {
	for k := range s.Cards {
		lid, idx, ok := parseCardKey(k)
		if !ok || lid != id {
			continue
		}
		if idx >= newLen {
			return true
		}
		for _, r := range m.removed {
			if idx == r {
				return true
			}
		}
		for _, oc := range m.oldOnlyCards {
			if idx == oc {
				return true
			}
		}
	}
	return false
}

func (s *State) remapLessonCards(id string, removed []int) {
	type entry struct {
		oldKey string
		idx    int
		card   *Card
	}
	var found []entry
	for k, c := range s.Cards {
		lid, idx, ok := parseCardKey(k)
		if !ok || lid != id {
			continue
		}
		found = append(found, entry{oldKey: k, idx: idx, card: c})
	}
	if len(found) == 0 {
		return
	}
	for _, e := range found {
		delete(s.Cards, e.oldKey)
	}
	for _, e := range found {
		if e.card == nil {
			continue
		}
		newIdx, keep := remapIndex(e.idx, removed)
		if !keep {
			continue
		}
		s.Cards[id+"#"+strconv.Itoa(newIdx)] = e.card
	}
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
