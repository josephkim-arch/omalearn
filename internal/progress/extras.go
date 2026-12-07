package progress

import (
	"strconv"
	"time"
)

const (
	XPEgg     = 15 // first time an easter egg is found
	XPDaily   = 30 // daily challenge
	XPGameMax = 25 // cap per arcade round
)

// Settings are user preferences. Missing keys in old files load as DefaultSettings.
type Settings struct {
	Intro   string `json:"intro"` // "full", "short" or "off"
	Effects bool   `json:"effects"`
	Mascot  bool   `json:"mascot"`
	Sound   bool   `json:"sound"` // chiptune sound effects
	Music   bool   `json:"music"` // deprecated; kept for progress.json compatibility
}

func DefaultSettings() Settings {
	return Settings{Intro: "full", Effects: true, Mascot: true, Sound: true, Music: false}
}

// Score is one arcade game's record. Last is the date it was last played.
type Score struct {
	Best  int    `json:"best"`
	Plays int    `json:"plays"`
	Last  string `json:"last"`
}

// GameGoals is the score that counts as a "great round" per arcade game: it earns
// XPGameMax and unlocks the game's achievement. Unknown games use DefaultGoal.
// Set from simulated players with human timing (internal/arcade sim_test.go,
// medians of 40 rounds; a goal sits just under the "great" player's median):
//
//	          novice  average  great  elite
//	sprint        65      130    217    319   chars x accuracy^2 in 60 s; 210 = ~43 wpm, 98%
//	blitz        616     2547   7037  13598   45 s quiz, combo up to x3; the k-th wrong answer in a row costs 150k
//	pipeline    1240     3180   4760   5680   5 rounds; speed bonus only for clean solves; the k-th miss costs 200k
//	rogue       4770     8770  13400  17340   10/s survived + points; 13000 = ~3:25, TERM first, sorted by %CPU
//
// Zero-knowledge play stays under a tenth of the goal, so it earns no XP
// (TestSimExploits, TestXPRate: any of 11 keys held down, signal mashing,
// blind guessing, hint spam): holding s in rogue ~1000 (out of memory at
// ~1:08), pipeline mark-guided reshuffling p90 ~210 and hint spam 0, blitz
// held enter, 1/enter mashing and random answers 0.
var GameGoals = map[string]int{
	"sprint":   210,
	"blitz":    6000,
	"pipeline": 4700,
	"rogue":    13000,
}

const DefaultGoal = 100

// Games lists the arcade game ids, in display order.
var Games = []string{"sprint", "blitz", "pipeline", "rogue"}

func goal(game string) int {
	if g := GameGoals[game]; g > 0 {
		return g
	}
	return DefaultGoal
}

// ensure lazily initialises everything the new APIs touch, so a zero State works.
func (s *State) ensure() {
	if s.now == nil {
		s.now = time.Now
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
	if s.Stats == nil {
		s.Stats = map[string]int{}
	}
	if s.Unlocks == nil {
		s.Unlocks = map[string]string{}
	}
	if s.TracksDone == nil {
		s.TracksDone = map[string]string{}
	}
	if s.Hinted == nil {
		s.Hinted = map[string]bool{}
	}
	if s.Scores == nil {
		s.Scores = map[string]*Score{}
	}
	if s.Eggs == nil {
		s.Eggs = map[string]string{}
	}
	if s.lessonStart == nil {
		s.lessonStart = map[string]time.Time{}
	}
}

// upgrade runs after loading: fills defaults and backfills counters for files
// written before Stats existed.
func (s *State) upgrade() {
	old := s.Stats == nil
	s.ensure()
	if old {
		for id := range s.Done {
			s.Stats["steps"] += s.Count(id)
		}
		s.Stats["lessons"] = len(s.Finished)
		for _, c := range s.Cards {
			s.Stats["reviews"] += c.Seen
			s.Stats["reviews_right"] += max(c.Seen-c.Miss, 0)
		}
	}
	switch s.Settings.Intro {
	case "full", "short", "off":
	default:
		s.Settings.Intro = "full"
	}
}

// Stat returns a counter. Keys: steps, steps_<kind>, firsttry, best_combo, lessons,
// perfect, tracks, reviews, reviews_right, hints, answers, wrong, commands, games,
// game_<id>, eggs, daily, launches.
func (s *State) Stat(key string) int { return s.Stats[key] }

// AddXP awards bonus XP (combo, arcade, ...) and counts the day for the streak.
func (s *State) AddXP(xp int) {
	s.ensure()
	s.touch(max(xp, 0))
}

// ComboBonus is the extra XP for a step solved first-try at the given combo:
// 0 below 3, then 2, 3, 3, 4, 4, ... capped at 10.
func ComboBonus(combo int) int {
	if combo < 3 {
		return 0
	}
	return min(1+combo/2, 10)
}

func dayDiff(from, to string) int {
	a, err1 := time.Parse("2006-01-02", from)
	b, err2 := time.Parse("2006-01-02", to)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(b.Sub(a).Hours()/24 + 0.5)
}

// Launch counts an app start and remembers how long the user was away. Call once at
// startup, before anything else touches progress. Returns true only for a brand-new
// user (no launches and no progress yet). Further calls in the same session are no-ops.
func (s *State) Launch() (firstRun bool) {
	s.ensure()
	if s.launched {
		return s.firstRun
	}
	s.launched = true
	s.firstRun = s.Stats["launches"] == 0 && s.XP == 0 && len(s.Done) == 0 && len(s.Finished) == 0
	prev := s.LastSeen
	if s.LastActive > prev {
		prev = s.LastActive
	}
	t := s.today()
	if prev != "" {
		s.away = dayDiff(prev, t)
	}
	s.Stats["launches"]++
	s.LastSeen = t
	return s.firstRun
}

// AwayDays is how many days passed since the previous launch (valid after Launch).
func (s *State) AwayDays() int { return s.away }

// RecordGame stores an arcade result and awards XP proportional to the score
// (XPGameMax at the game's goal, capped). A round under a tenth of the goal
// earns nothing: start, a key, esc (or hinting or guessing through a round)
// must not farm XP faster than playing. newBest is true when the score beats
// a previous best (or is the first positive score).
func (s *State) RecordGame(id string, score int) (newBest bool, xp int) {
	s.ensure()
	sc := s.Scores[id]
	if sc == nil {
		sc = &Score{}
		s.Scores[id] = sc
	}
	sc.Plays++
	sc.Last = s.today()
	if score > sc.Best {
		sc.Best = score
		newBest = true
	}
	if score > 0 && score*10 >= goal(id) {
		xp = min(XPGameMax, score*XPGameMax/goal(id))
	}
	s.touch(xp)
	return newBest, xp
}

// BestScore is the best arcade score for a game. (Named BestScore because the
// field Best already holds the best streak.)
func (s *State) BestScore(game string) int {
	if sc := s.Scores[game]; sc != nil {
		return sc.Best
	}
	return 0
}

// FoundEgg records an easter egg; true (and XPEgg awarded) the first time.
func (s *State) FoundEgg(id string) bool {
	s.ensure()
	if id == "" || s.Eggs[id] != "" {
		return false
	}
	s.Eggs[id] = s.today()
	s.touch(XPEgg)
	return true
}

func (s *State) EggCount() int { return len(s.Eggs) }

// DailyDone reports whether today's daily challenge is complete.
func (s *State) DailyDone() bool { return s.DailyDate != "" && s.DailyDate == s.today() }

// CompleteDaily marks today's challenge done; returns XP (0 if already done today).
func (s *State) CompleteDaily() int {
	s.ensure()
	if s.DailyDone() {
		return 0
	}
	s.DailyDate = s.today()
	s.Stats["daily"]++
	s.touch(XPDaily)
	return XPDaily
}

// DailySeed is a stable per-day seed (YYYYMMDD) for picking today's challenge.
func (s *State) DailySeed() int64 {
	s.ensure()
	n, _ := strconv.ParseInt(s.now().Format("20060102"), 10, 64)
	return n
}

// Ranks: title held from MinLevel upwards.
type RankInfo struct {
	MinLevel int
	Title    string
}

var Ranks = []RankInfo{
	{1, "Tourist"},
	{2, "Tab Masher"},
	{3, "Prompt Apprentice"},
	{4, "Pipe Fitter"},
	{5, "Grep Detective"},
	{6, "Dotfile Tinkerer"},
	{8, "Shell Scripter"},
	{10, "Daemon Tamer"},
	{12, "Package Whisperer"},
	{14, "Tiling Virtuoso"},
	{17, "Sysadmin Sage"},
	{20, "Arch Wizard"},
}

// Rank is the title for a level; clamps below 1 and above the top rank.
func Rank(level int) string {
	r := Ranks[0].Title
	for _, x := range Ranks {
		if level >= x.MinLevel {
			r = x.Title
		}
	}
	return r
}

// NextRank is the next title above level and the level it arrives at;
// ok is false at the top rank.
func NextRank(level int) (title string, at int, ok bool) {
	for _, x := range Ranks {
		if x.MinLevel > level {
			return x.Title, x.MinLevel, true
		}
	}
	return "", 0, false
}
