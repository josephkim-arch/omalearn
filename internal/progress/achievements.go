package progress

import "time"

// Achievement is a badge. Secret ones should be shown via Display until unlocked.
type Achievement struct {
	ID, Title, Desc, Icon string
	Secret                bool
}

// Display returns how the badge should be shown: secret, locked badges become "???".
func (a Achievement) Display(unlocked bool) Achievement {
	if a.Secret && !unlocked {
		return Achievement{ID: a.ID, Title: "???", Desc: "A secret. Keep exploring.", Icon: "\U000F033E", Secret: true}
	}
	return a
}

// TrackIDs are the curriculum tracks; finishing all of them unlocks track_all.
var TrackIDs = []string{"basics", "text", "pipes", "sedawk", "perms", "procs", "pacman",
	"systemd", "system", "omarchy", "hyprland", "git", "power"}

// Achievements in display order; Record returns new unlocks in this order.
var Achievements = []Achievement{
	// onboarding
	{ID: "first_step", Title: "Hello, World", Desc: "Complete your first step.", Icon: "\U000F018D"},
	{ID: "first_lesson", Title: "Exit Code 0", Desc: "Finish your first lesson. No errors reported.", Icon: "\U000F05E0"},
	// tracks
	{ID: "track_basics", Title: "There's No Place Like ~", Desc: "Finish First Steps.", Icon: "\U000F024B"},
	{ID: "track_text", Title: "Needle, Meet Haystack", Desc: "Finish Reading & Searching.", Icon: "\U000F0349"},
	{ID: "track_pipes", Title: "Licensed Plumber", Desc: "Finish Pipes & Redirection.", Icon: "\U000F07E5"},
	{ID: "track_sedawk", Title: "Stream Surgeon", Desc: "Finish Text Surgery. Scalpel: s///g.", Icon: "\U000F0190"},
	{ID: "track_perms", Title: "chmod Responsibly", Desc: "Finish Permissions & Users. 777 is not a lucky number.", Icon: "\U000F0306"},
	{ID: "track_procs", Title: "Kill -15 With Kindness", Desc: "Finish Processes & Jobs. Ask nicely before -9.", Icon: "\U000F061A"},
	{ID: "track_pacman", Title: "See You -Syu Later", Desc: "Finish Packages.", Icon: "\U000F03D6"},
	{ID: "track_systemd", Title: "Unit Tested", Desc: "Finish Services & Logs.", Icon: "\U000F0493"},
	{ID: "track_system", Title: "Know Thy Hardware", Desc: "Finish Disks, Network & Hardware.", Icon: "\U000F02CA"},
	{ID: "track_omarchy", Title: "Chef's Choice", Desc: "Finish The omarchy Command. Omakase, served.", Icon: "\U000F08C7"},
	{ID: "track_hyprland", Title: "Tiling Is a Lifestyle", Desc: "Finish Hyprland from the Shell.", Icon: "\U000F0570"},
	{ID: "track_git", Title: "Commitment Issues Resolved", Desc: "Finish Git Essentials.", Icon: "\U000F02A2"},
	{ID: "track_power", Title: "Power User, Literally", Desc: "Finish Power-User Shell.", Icon: "\U000F140B"},
	{ID: "track_all", Title: "uid=0", Desc: "Finish every track. You are root now (metaphorically).", Icon: "\U000F01A5"},
	// streaks
	{ID: "streak_3", Title: "Cron Job", Desc: "Learn 3 days in a row. Scheduled and reliable.", Icon: "\U000F0238"},
	{ID: "streak_7", Title: "Uptime: 1 Week", Desc: "Learn 7 days in a row.", Icon: "\U000F0238"},
	{ID: "streak_30", Title: "Daemonized", Desc: "Learn 30 days in a row. You run in the background now.", Icon: "\U000F06E4"},
	// levels
	{ID: "level_5", Title: "Sudoer", Desc: "Reach level 5. With great power...", Icon: "\U000F0498"},
	{ID: "level_10", Title: "Loadable Module", Desc: "Reach level 10. Inserted into the kernel of knowledge.", Icon: "\U000F04CE"},
	{ID: "level_20", Title: "BTW, I Use Arch", Desc: "Reach level 20. Now you've earned the right to say it.", Icon: "\U000F0538"},
	// review
	{ID: "review_50", Title: "Spaced Out", Desc: "Answer 50 review cards.", Icon: "\U000F0638"},
	{ID: "review_250", Title: "Long-Term Storage", Desc: "Answer 250 review cards. Written to disk, fsync'd.", Icon: "\U000F09D1"},
	// combos
	{ID: "combo_5", Title: "Tab Complete", Desc: "Solve 5 steps in a row on the first try.", Icon: "\U000F0241"},
	{ID: "combo_10", Title: "Zero Warnings", Desc: "Solve 10 steps in a row on the first try.", Icon: "\U000F04FE"},
	{ID: "combo_25", Title: "No Core Dumped", Desc: "Solve 25 steps in a row on the first try.", Icon: "\U000F04E5", Secret: true},
	// lesson quality
	{ID: "perfect", Title: "Clean Build", Desc: "Finish a lesson without revealing a hint or answer.", Icon: "\U000F0987"},
	{ID: "speed", Title: "Overclocked", Desc: "Finish a whole lesson in under 3 minutes.", Icon: "\U000F051B"},
	{ID: "no_hints_track", Title: "Look Ma, No --help", Desc: "Finish a whole track without revealing a hint or answer.", Icon: "\U000F0335"},
	// time of day
	{ID: "night_owl", Title: "Night Shift", Desc: "Complete a step between midnight and 4am.", Icon: "\U000F0594", Secret: true},
	{ID: "early_bird", Title: "Early Boot", Desc: "Complete a step between 4am and 6am.", Icon: "\U000F0599", Secret: true},
	// arcade
	{ID: "arcade_all", Title: "Insert Coin", Desc: "Play every arcade game.", Icon: "\U000F0297"},
	{ID: "game_sprint", Title: "Typing at Line Rate", Desc: "Hit the goal score in the sprint game.", Icon: "\U000F030C"},
	{ID: "game_blitz", Title: "Beat the Clock", Desc: "Hit the goal score in the blitz game.", Icon: "\U000F0020"},
	{ID: "game_pipeline", Title: "Zero-Copy", Desc: "Hit the goal score in the pipeline game.", Icon: "\U000F1064"},
	{ID: "game_rogue", Title: "Dungeon Sysadmin", Desc: "Hit the goal score in the rogue game.", Icon: "\U000F068C"},
	// easter eggs
	{ID: "egg_1", Title: "Undocumented Feature", Desc: "Find an easter egg.", Icon: "\U000F0AAF"},
	{ID: "egg_5", Title: "ls -a", Desc: "Find 5 easter eggs. You read the dotfiles too.", Icon: "\U000F0AB0"},
	{ID: "egg_all", Title: "Nothing Left to grep", Desc: "Find every easter egg.", Icon: "\U000F05F9", Secret: true},
	// comeback
	{ID: "comeback", Title: "Resumed from Suspend", Desc: "Come back after 7 or more days away.", Icon: "\U000F0459", Secret: true},
}

// AchievementByID finds an achievement.
func AchievementByID(id string) (Achievement, bool) {
	for _, a := range Achievements {
		if a.ID == id {
			return a, true
		}
	}
	return Achievement{}, false
}

// Event is what the UI reports to Record. See the board / package docs for which
// fields each Kind needs:
//
//	launch        app started (call Launch() first)                 -
//	lesson_start  lesson opened                                       Lesson
//	step          step completed (after CompleteStep)                 Lesson, Track, StepKind, FirstTry, Combo
//	wrong         wrong attempt at a step                             Lesson, Track
//	hint          hint revealed                                       Lesson, Track
//	answer        answer revealed                                     Lesson, Track
//	command       a command run in the practice shell                 -
//	lesson        lesson finished                                     Lesson, Track, Perfect
//	track         every lesson of a track finished (may repeat)       Track
//	review        review card answered (after Review)                 Right
//	game          arcade round over (after RecordGame)                Game, Score
//	egg           easter egg triggered (after FoundEgg)               Egg, Total (number of eggs in existence)
//	daily         daily challenge done (after CompleteDaily)          -
//	level         level changed                                       Level (optional)
//
// Now defaults to the State's clock when zero.
type Event struct {
	Kind          string
	Lesson, Track string
	StepKind      string // do/type/quiz/explore/read
	FirstTry      bool   // step solved without wrong tries, hint or answer
	Perfect       bool   // lesson finished with no hints/answers revealed this session
	Combo         int    // current first-try combo
	Game          string
	Score         int
	Egg           string
	Total         int  // egg events: total number of eggs, enables egg_all
	Right         bool // review events: card answered correctly
	Level         int
	Now           time.Time
}

// SpeedLimit is the lesson time for the "speed" achievement.
const SpeedLimit = 3 * time.Minute

type ctx struct {
	ev   Event
	fast bool
}

var checks = map[string]func(s *State, c ctx) bool{
	"first_step":   func(s *State, c ctx) bool { return s.Stats["steps"] > 0 },
	"first_lesson": func(s *State, c ctx) bool { return max(len(s.Finished), s.Stats["lessons"]) > 0 },
	"track_all": func(s *State, c ctx) bool {
		for _, t := range TrackIDs {
			if s.TracksDone[t] == "" {
				return false
			}
		}
		return true
	},
	"streak_3":       func(s *State, c ctx) bool { return max(s.Best, s.CurrentStreak()) >= 3 },
	"streak_7":       func(s *State, c ctx) bool { return max(s.Best, s.CurrentStreak()) >= 7 },
	"streak_30":      func(s *State, c ctx) bool { return max(s.Best, s.CurrentStreak()) >= 30 },
	"level_5":        func(s *State, c ctx) bool { return s.level(c) >= 5 },
	"level_10":       func(s *State, c ctx) bool { return s.level(c) >= 10 },
	"level_20":       func(s *State, c ctx) bool { return s.level(c) >= 20 },
	"review_50":      func(s *State, c ctx) bool { return s.Stats["reviews"] >= 50 },
	"review_250":     func(s *State, c ctx) bool { return s.Stats["reviews"] >= 250 },
	"combo_5":        func(s *State, c ctx) bool { return s.Stats["best_combo"] >= 5 },
	"combo_10":       func(s *State, c ctx) bool { return s.Stats["best_combo"] >= 10 },
	"combo_25":       func(s *State, c ctx) bool { return s.Stats["best_combo"] >= 25 },
	"perfect":        func(s *State, c ctx) bool { return s.Stats["perfect"] > 0 },
	"speed":          func(s *State, c ctx) bool { return c.fast },
	"no_hints_track": func(s *State, c ctx) bool { return c.ev.Kind == "track" && c.ev.Track != "" && !s.Hinted[c.ev.Track] },
	"night_owl":      func(s *State, c ctx) bool { return c.ev.Kind == "step" && c.ev.Now.Hour() < 4 },
	"early_bird": func(s *State, c ctx) bool {
		h := c.ev.Now.Hour()
		return c.ev.Kind == "step" && h >= 4 && h < 6
	},
	"arcade_all": func(s *State, c ctx) bool {
		for _, g := range Games {
			if s.Stats["game_"+g] == 0 && (s.Scores[g] == nil || s.Scores[g].Plays == 0) {
				return false
			}
		}
		return true
	},
	"egg_1":    func(s *State, c ctx) bool { return s.Stats["eggs"] >= 1 },
	"egg_5":    func(s *State, c ctx) bool { return s.Stats["eggs"] >= 5 },
	"egg_all":  func(s *State, c ctx) bool { t := s.Stats["eggs_total"]; return t > 0 && s.Stats["eggs"] >= t },
	"comeback": func(s *State, c ctx) bool { return s.away >= 7 },
}

func init() {
	for _, t := range TrackIDs {
		checks["track_"+t] = func(s *State, c ctx) bool { return s.TracksDone[t] != "" }
	}
	for _, g := range Games {
		checks["game_"+g] = func(s *State, c ctx) bool {
			best := s.BestScore(g)
			if c.ev.Kind == "game" && c.ev.Game == g {
				best = max(best, c.ev.Score)
			}
			return best >= goal(g)
		}
	}
}

func (s *State) level(c ctx) int {
	l, _ := s.Level()
	return max(l, c.ev.Level)
}

// Record is the single entry point for UI events: it updates counters, checks every
// achievement and returns the newly unlocked ones in Achievements order. It never
// awards XP; call CompleteStep/Review/RecordGame/FoundEgg/CompleteDaily for that first.
func (s *State) Record(ev Event) []Achievement {
	s.ensure()
	if ev.Now.IsZero() {
		ev.Now = s.now()
	}
	c := ctx{ev: ev}
	switch ev.Kind {
	case "lesson_start":
		if s.Count(ev.Lesson) == 0 {
			s.lessonStart[ev.Lesson] = ev.Now
		} else {
			delete(s.lessonStart, ev.Lesson)
		}
	case "step":
		s.Stats["steps"]++
		if ev.StepKind != "" {
			s.Stats["steps_"+ev.StepKind]++
		}
		if ev.FirstTry {
			s.Stats["firsttry"]++
		}
		s.Stats["best_combo"] = max(s.Stats["best_combo"], ev.Combo)
	case "wrong":
		s.Stats["wrong"]++
	case "hint", "answer":
		s.Stats[ev.Kind+"s"]++
		if ev.Track != "" {
			s.Hinted[ev.Track] = true
		}
	case "command":
		s.Stats["commands"]++
	case "lesson":
		s.Stats["lessons"]++
		if ev.Perfect {
			s.Stats["perfect"]++
		}
		if st, ok := s.lessonStart[ev.Lesson]; ok {
			d := ev.Now.Sub(st)
			c.fast = d >= 0 && d < SpeedLimit
			delete(s.lessonStart, ev.Lesson)
		}
	case "track":
		if ev.Track != "" && s.TracksDone[ev.Track] == "" {
			s.TracksDone[ev.Track] = s.today()
		}
		s.Stats["tracks"] = len(s.TracksDone)
	case "review":
		s.Stats["reviews"]++
		if ev.Right {
			s.Stats["reviews_right"]++
		}
	case "game":
		s.Stats["games"]++
		if ev.Game != "" {
			s.Stats["game_"+ev.Game]++
		}
	case "egg":
		if ev.Egg != "" && s.Eggs[ev.Egg] == "" {
			s.Stats["eggs"] = max(s.Stats["eggs"], len(s.Eggs)+1) // FoundEgg not called (yet)
		}
		if ev.Total > 0 {
			s.Stats["eggs_total"] = ev.Total
		}
	}
	s.Stats["eggs"] = max(s.Stats["eggs"], len(s.Eggs))
	var out []Achievement
	for _, a := range Achievements {
		if s.Unlocks[a.ID] != "" {
			continue
		}
		if f := checks[a.ID]; f != nil && f(s, c) {
			s.Unlocks[a.ID] = s.today()
			out = append(out, a)
		}
	}
	return out
}

// Unlocked reports whether an achievement has been earned.
func (s *State) Unlocked(id string) bool { return s.Unlocks[id] != "" }

// UnlockedAt is the date (YYYY-MM-DD) an achievement was earned, or "".
func (s *State) UnlockedAt(id string) string { return s.Unlocks[id] }

// UnlockedCount is the number of earned achievements.
func (s *State) UnlockedCount() int { return len(s.Unlocks) }

// TrackComplete reports whether every given lesson is finished; the UI passes a
// track's lesson ids and sends a "track" event when it returns true.
func (s *State) TrackComplete(lessonIDs []string) bool {
	for _, id := range lessonIDs {
		if s.Finished[id] == "" {
			return false
		}
	}
	return len(lessonIDs) > 0
}
