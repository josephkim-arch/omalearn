package progress

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"unicode/utf8"
)

var utc = time.UTC

func at(y int, m time.Month, d, h, min int) time.Time { return time.Date(y, m, d, h, min, 0, 0, utc) }

// testState returns a fresh state with a controllable clock and a temp save path.
func testState(t *testing.T, now time.Time) (*State, *time.Time) {
	t.Helper()
	clk := now
	s := &State{path: filepath.Join(t.TempDir(), "progress.json"), Settings: DefaultSettings()}
	s.now = func() time.Time { return clk }
	s.upgrade()
	return s, &clk
}

func TestAchievementTable(t *testing.T) {
	// 41 = the brief's required mix (2 onboarding, 13+1 tracks, 3 streaks, 3 levels,
	// 2 review, 3 combos, perfect, speed, no-hints, 2 time-of-day, 5 arcade, 3 eggs, comeback).
	if n := len(Achievements); n < 30 || n > 41 {
		t.Fatalf("want 30-41 achievements, have %d", n)
	}
	seen := map[string]bool{}
	secret := 0
	for _, a := range Achievements {
		if seen[a.ID] {
			t.Errorf("duplicate id %q", a.ID)
		}
		seen[a.ID] = true
		if a.Title == "" || a.Desc == "" {
			t.Errorf("%s: empty title/desc", a.ID)
		}
		r, size := utf8.DecodeRuneInString(a.Icon)
		if size != len(a.Icon) || !(r >= 0xE000 && r <= 0xF8FF || r >= 0xF0000 && r <= 0xFFFFD) {
			t.Errorf("%s: icon %q is not a single Nerd Font (private-use) rune", a.ID, a.Icon)
		}
		if checks[a.ID] == nil {
			t.Errorf("%s: no unlock check", a.ID)
		}
		if a.Secret {
			secret++
		}
		if got, ok := AchievementByID(a.ID); !ok || got != a {
			t.Errorf("AchievementByID(%q) mismatch", a.ID)
		}
	}
	if secret < 3 {
		t.Errorf("want some secret achievements, have %d", secret)
	}
	for id := range checks {
		if !seen[id] {
			t.Errorf("check for unknown achievement %q", id)
		}
	}
	if _, ok := AchievementByID("nope"); ok {
		t.Error("AchievementByID found a missing id")
	}
	hidden := Achievements[len(Achievements)-1].Display(false)
	if hidden.Title != "???" {
		t.Errorf("secret badge not hidden: %+v", hidden)
	}
	if a := Achievements[0].Display(false); a != Achievements[0] {
		t.Error("non-secret badge altered by Display")
	}
}

func TestComboBonus(t *testing.T) {
	for _, c := range []struct{ combo, want int }{
		{-1, 0}, {0, 0}, {1, 0}, {2, 0}, {3, 2}, {4, 3}, {5, 3}, {6, 4}, {10, 6}, {18, 10}, {19, 10}, {100, 10},
	} {
		if got := ComboBonus(c.combo); got != c.want {
			t.Errorf("ComboBonus(%d) = %d, want %d", c.combo, got, c.want)
		}
	}
	for i := 1; i < 200; i++ {
		if ComboBonus(i) < ComboBonus(i-1) {
			t.Fatalf("ComboBonus not monotonic at %d", i)
		}
	}
}

func TestStreakAcrossMidnight(t *testing.T) {
	s, clk := testState(t, at(2026, 3, 1, 23, 59))
	steps := []struct {
		when   time.Time
		streak int
	}{
		{at(2026, 3, 1, 23, 59), 1},
		{at(2026, 3, 2, 0, 1), 2},   // two minutes later, next day
		{at(2026, 3, 2, 22, 0), 2},  // same day again
		{at(2026, 3, 3, 23, 59), 3}, // late next day
		{at(2026, 3, 5, 0, 0), 1},   // skipped the 4th
	}
	for i, st := range steps {
		*clk = st.when
		s.CompleteStep("l", i, 10, 1, "")
		if s.Streak != st.streak {
			t.Fatalf("step %d at %v: streak %d, want %d", i, st.when, s.Streak, st.streak)
		}
	}
	if s.Best != 3 {
		t.Errorf("best streak %d, want 3", s.Best)
	}
	*clk = at(2026, 3, 7, 12, 0)
	if s.CurrentStreak() != 0 {
		t.Error("streak should lapse after a missed day")
	}
}

func TestRank(t *testing.T) {
	for _, c := range []struct {
		lvl  int
		want string
	}{{-5, "Tourist"}, {0, "Tourist"}, {1, "Tourist"}, {2, "Tab Masher"}, {7, "Dotfile Tinkerer"}, {20, "Arch Wizard"}, {999, "Arch Wizard"}} {
		if got := Rank(c.lvl); got != c.want {
			t.Errorf("Rank(%d) = %q, want %q", c.lvl, got, c.want)
		}
	}
	if n := len(Ranks); n < 10 || n > 14 {
		t.Errorf("%d ranks", n)
	}
	if title, lvl, ok := NextRank(1); !ok || title != "Tab Masher" || lvl != 2 {
		t.Errorf("NextRank(1) = %q %d %v", title, lvl, ok)
	}
	if _, _, ok := NextRank(20); ok {
		t.Error("NextRank at top should be !ok")
	}
}

// finishLesson completes a 2-step lesson and reports step + lesson events.
func finishLesson(s *State, id, track string, perfect bool) {
	s.Record(Event{Kind: "lesson_start", Lesson: id})
	for i := 0; i < 2; i++ {
		s.CompleteStep(id, i, 2, XPDo, "")
		s.Record(Event{Kind: "step", Lesson: id, Track: track, StepKind: "do"})
	}
	s.Record(Event{Kind: "lesson", Lesson: id, Track: track, Perfect: perfect})
}

func TestUnlockPaths(t *testing.T) {
	base := at(2026, 6, 10, 12, 0)
	type tc struct {
		id  string
		run func(s *State, clk *time.Time)
	}
	cases := []tc{
		{"first_step", func(s *State, _ *time.Time) {
			s.CompleteStep("a", 0, 3, XPDo, "")
			s.Record(Event{Kind: "step", StepKind: "do"})
		}},
		{"first_lesson", func(s *State, _ *time.Time) { finishLesson(s, "a", "basics", false) }},
		{"track_all", func(s *State, _ *time.Time) {
			for _, tr := range TrackIDs {
				s.Record(Event{Kind: "track", Track: tr})
			}
		}},
		{"streak_3", func(s *State, clk *time.Time) {
			for i := 0; i < 3; i++ {
				*clk = base.AddDate(0, 0, i)
				s.AddXP(1)
			}
			s.Record(Event{Kind: "launch"})
		}},
		{"streak_7", func(s *State, _ *time.Time) { s.Best = 7; s.Record(Event{Kind: "launch"}) }},
		{"streak_30", func(s *State, clk *time.Time) {
			for i := 0; i < 30; i++ {
				*clk = base.AddDate(0, 0, i)
				s.Review("none", true) // touches with 0 xp
				s.AddXP(0)
			}
			s.Record(Event{Kind: "review"})
		}},
		{"level_5", func(s *State, _ *time.Time) { s.AddXP(700); s.Record(Event{Kind: "step"}) }},
		{"level_10", func(s *State, _ *time.Time) { s.Record(Event{Kind: "level", Level: 10}) }},
		{"level_20", func(s *State, _ *time.Time) { s.AddXP(20000); s.Record(Event{Kind: "launch"}) }},
		{"review_50", func(s *State, _ *time.Time) {
			for i := 0; i < 50; i++ {
				s.Record(Event{Kind: "review", Right: i%2 == 0})
			}
		}},
		{"review_250", func(s *State, _ *time.Time) {
			for i := 0; i < 250; i++ {
				s.Record(Event{Kind: "review"})
			}
		}},
		{"combo_5", func(s *State, _ *time.Time) { s.Record(Event{Kind: "step", FirstTry: true, Combo: 5}) }},
		{"combo_10", func(s *State, _ *time.Time) { s.Record(Event{Kind: "step", FirstTry: true, Combo: 10}) }},
		{"combo_25", func(s *State, _ *time.Time) {
			for i := 1; i <= 25; i++ {
				s.Record(Event{Kind: "step", FirstTry: true, Combo: i})
			}
		}},
		{"perfect", func(s *State, _ *time.Time) { finishLesson(s, "a", "basics", true) }},
		{"speed", func(s *State, clk *time.Time) {
			s.Record(Event{Kind: "lesson_start", Lesson: "a"})
			*clk = clk.Add(2*time.Minute + 59*time.Second)
			s.CompleteStep("a", 0, 1, XPDo, "")
			s.Record(Event{Kind: "lesson", Lesson: "a"})
		}},
		{"no_hints_track", func(s *State, _ *time.Time) {
			s.Record(Event{Kind: "hint", Track: "text"})
			s.Record(Event{Kind: "track", Track: "basics"})
		}},
		{"night_owl", func(s *State, _ *time.Time) { s.Record(Event{Kind: "step", Now: at(2026, 6, 11, 0, 30)}) }},
		{"early_bird", func(s *State, _ *time.Time) { s.Record(Event{Kind: "step", Now: at(2026, 6, 11, 5, 59)}) }},
		{"arcade_all", func(s *State, _ *time.Time) {
			for _, g := range Games {
				s.Record(Event{Kind: "game", Game: g, Score: 1})
			}
		}},
		{"egg_1", func(s *State, _ *time.Time) { s.FoundEgg("cowsay"); s.Record(Event{Kind: "egg", Egg: "cowsay"}) }},
		{"egg_5", func(s *State, _ *time.Time) {
			for _, e := range []string{"a", "b", "c", "d", "e"} {
				s.Record(Event{Kind: "egg", Egg: e}) // Record before FoundEgg also counts
				s.FoundEgg(e)
			}
		}},
		{"egg_all", func(s *State, _ *time.Time) {
			for _, e := range []string{"a", "b", "c"} {
				s.FoundEgg(e)
				s.Record(Event{Kind: "egg", Egg: e, Total: 3})
			}
		}},
		{"comeback", func(s *State, clk *time.Time) {
			s.Launch()
			s.AddXP(5)
			s.launched = false // simulate a restart
			*clk = clk.AddDate(0, 0, 7)
			s.Launch()
			s.Record(Event{Kind: "launch"})
		}},
	}
	for _, tr := range TrackIDs {
		tr := tr
		cases = append(cases, tc{"track_" + tr, func(s *State, _ *time.Time) {
			s.Record(Event{Kind: "track", Track: tr})
			s.Record(Event{Kind: "track", Track: tr}) // repeats are harmless
		}})
	}
	for _, g := range Games {
		g := g
		cases = append(cases, tc{"game_" + g, func(s *State, _ *time.Time) {
			s.RecordGame(g, GameGoals[g])
			s.Record(Event{Kind: "game", Game: g, Score: GameGoals[g]})
		}})
	}

	covered := map[string]bool{}
	for _, c := range cases {
		covered[c.id] = true
		t.Run(c.id, func(t *testing.T) {
			s, clk := testState(t, base)
			c.run(s, clk)
			if !s.Unlocked(c.id) {
				t.Fatalf("%s not unlocked; stats %v", c.id, s.Stats)
			}
			if s.UnlockedAt(c.id) == "" {
				t.Error("no unlock date")
			}
		})
	}
	for _, a := range Achievements {
		if !covered[a.ID] {
			t.Errorf("no unlock-path test for %s", a.ID)
		}
	}
}

func TestNegativePaths(t *testing.T) {
	base := at(2026, 6, 10, 12, 0)
	cases := []struct {
		id  string
		run func(s *State, clk *time.Time)
	}{
		{"speed", func(s *State, clk *time.Time) { // too slow
			s.Record(Event{Kind: "lesson_start", Lesson: "a"})
			*clk = clk.Add(3 * time.Minute)
			s.CompleteStep("a", 0, 1, XPDo, "")
			s.Record(Event{Kind: "lesson", Lesson: "a"})
		}},
		{"speed", func(s *State, clk *time.Time) { // resumed a partly done lesson
			s.CompleteStep("a", 0, 2, XPDo, "")
			s.Record(Event{Kind: "lesson_start", Lesson: "a"})
			*clk = clk.Add(10 * time.Second)
			s.CompleteStep("a", 1, 2, XPDo, "")
			s.Record(Event{Kind: "lesson", Lesson: "a"})
		}},
		{"no_hints_track", func(s *State, _ *time.Time) {
			s.Record(Event{Kind: "answer", Track: "basics"})
			s.Record(Event{Kind: "track", Track: "basics"})
		}},
		{"night_owl", func(s *State, _ *time.Time) { s.Record(Event{Kind: "step", Now: at(2026, 6, 11, 4, 0)}) }},
		{"night_owl", func(s *State, _ *time.Time) { s.Record(Event{Kind: "launch", Now: at(2026, 6, 11, 1, 0)}) }},
		{"early_bird", func(s *State, _ *time.Time) { s.Record(Event{Kind: "step", Now: at(2026, 6, 11, 6, 0)}) }},
		{"perfect", func(s *State, _ *time.Time) { finishLesson(s, "a", "basics", false) }},
		{"egg_all", func(s *State, _ *time.Time) { s.FoundEgg("a"); s.Record(Event{Kind: "egg", Egg: "a", Total: 2}) }},
		{"egg_all", func(s *State, _ *time.Time) { s.FoundEgg("a"); s.Record(Event{Kind: "egg", Egg: "a"}) }}, // total unknown
		{"comeback", func(s *State, clk *time.Time) {
			s.Launch()
			s.AddXP(5)
			s.launched = false
			*clk = clk.AddDate(0, 0, 6)
			s.Launch()
			s.Record(Event{Kind: "launch"})
		}},
		{"arcade_all", func(s *State, _ *time.Time) {
			for _, g := range Games[1:] {
				s.Record(Event{Kind: "game", Game: g, Score: 1})
			}
		}},
		{"game_rogue", func(s *State, _ *time.Time) {
			s.RecordGame("rogue", GameGoals["rogue"]-1)
			s.Record(Event{Kind: "game", Game: "rogue", Score: GameGoals["rogue"] - 1})
		}},
		{"track_all", func(s *State, _ *time.Time) {
			for _, tr := range TrackIDs[1:] {
				s.Record(Event{Kind: "track", Track: tr})
			}
		}},
		{"combo_5", func(s *State, _ *time.Time) { s.Record(Event{Kind: "step", Combo: 4}) }},
	}
	for i, c := range cases {
		s, clk := testState(t, base)
		c.run(s, clk)
		if s.Unlocked(c.id) {
			t.Errorf("case %d: %s unlocked unexpectedly", i, c.id)
		}
	}
}

func TestRecordOrderAndRepeat(t *testing.T) {
	s, _ := testState(t, at(2026, 6, 10, 12, 0))
	s.CompleteStep("a", 0, 1, XPDo, "")
	got := s.Record(Event{Kind: "step", FirstTry: true, Combo: 10})
	var ids []string
	for _, a := range got {
		ids = append(ids, a.ID)
	}
	want := []string{"first_step", "first_lesson", "combo_5", "combo_10"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("unlocked %v, want %v", ids, want)
	}
	if again := s.Record(Event{Kind: "step", FirstTry: true, Combo: 10}); len(again) != 0 {
		t.Fatalf("repeat event unlocked %v", again)
	}
	if s.UnlockedCount() != 4 {
		t.Errorf("UnlockedCount = %d", s.UnlockedCount())
	}
}

func TestRecordNeverGrantsXP(t *testing.T) {
	s, _ := testState(t, at(2026, 6, 10, 12, 0))
	for _, k := range []string{"launch", "lesson_start", "step", "wrong", "hint", "answer", "command",
		"lesson", "track", "review", "game", "egg", "daily", "level", "bogus"} {
		s.Record(Event{Kind: k, Lesson: "a", Track: "basics", Game: "sprint", Score: 999, Egg: "x"})
	}
	if s.XP != 0 {
		t.Errorf("Record granted %d XP", s.XP)
	}
	if s.Stat("hints") != 1 || s.Stat("answers") != 1 || s.Stat("wrong") != 1 || s.Stat("commands") != 1 {
		t.Errorf("stats %v", s.Stats)
	}
}

func TestZeroStateIsSafe(t *testing.T) {
	var s State
	s.Record(Event{Kind: "step", Combo: 3})
	s.RecordGame("sprint", 10)
	s.FoundEgg("x")
	s.CompleteDaily()
	s.Launch()
	s.AddXP(1)
	if s.XP == 0 || s.EggCount() != 1 {
		t.Errorf("zero state misbehaved: %+v", s)
	}
}

func TestRecordGame(t *testing.T) {
	s, _ := testState(t, at(2026, 6, 10, 12, 0))
	const g = "mystery" // unknown id: DefaultGoal, independent of tuned GameGoals
	for i, c := range []struct {
		score     int
		best      bool
		xp        int
		bestAfter int
	}{
		{0, false, 0, 0},
		{DefaultGoal / 2, true, XPGameMax / 2, DefaultGoal / 2},
		{DefaultGoal * 2 / 5, false, XPGameMax * 2 / 5, DefaultGoal / 2},
		{DefaultGoal, true, XPGameMax, DefaultGoal},
		{DefaultGoal * 60, true, XPGameMax, DefaultGoal * 60}, // capped
		{1, false, 0, DefaultGoal * 60},                       // no minimum: a near-zero round earns nothing
		{-5, false, 0, DefaultGoal * 60},
	} {
		best, xp := s.RecordGame(g, c.score)
		if best != c.best || xp != c.xp || s.BestScore(g) != c.bestAfter {
			t.Errorf("%d: RecordGame(%d) = %v,%d best=%d; want %v,%d best=%d",
				i, c.score, best, xp, s.BestScore(g), c.best, c.xp, c.bestAfter)
		}
	}
	if sc := s.Scores[g]; sc.Plays != 7 || sc.Last != "2026-06-10" {
		t.Errorf("score %+v", sc)
	}
	if want := XPGameMax/2 + XPGameMax*2/5 + 2*XPGameMax; s.XP != want {
		t.Errorf("XP %d, want %d", s.XP, want)
	}
	for _, id := range Games {
		_, xp := s.RecordGame(id, goal(id))
		if xp != XPGameMax {
			t.Errorf("%s at goal gives %d xp", id, xp)
		}
	}
}

func TestEggsDailyLaunch(t *testing.T) {
	s, clk := testState(t, at(2026, 6, 10, 12, 0))
	if !s.Launch() {
		t.Error("fresh state should be first run")
	}
	if !s.Launch() {
		t.Error("second Launch in a session should repeat the answer")
	}
	if s.Stat("launches") != 1 {
		t.Errorf("launches %d", s.Stat("launches"))
	}
	if !s.FoundEgg("cowsay") || s.FoundEgg("cowsay") || s.FoundEgg("") {
		t.Error("FoundEgg new/repeat wrong")
	}
	if s.EggCount() != 1 || s.XP != XPEgg {
		t.Errorf("eggs %d xp %d", s.EggCount(), s.XP)
	}
	if s.DailyDone() {
		t.Error("daily done before completing")
	}
	if xp := s.CompleteDaily(); xp != XPDaily || !s.DailyDone() || s.CompleteDaily() != 0 {
		t.Error("daily completion wrong")
	}
	seed := s.DailySeed()
	*clk = clk.AddDate(0, 0, 1)
	if s.DailyDone() || s.DailySeed() == seed || s.DailySeed() != 20260611 {
		t.Error("daily should reset next day with a new seed")
	}
	s.launched = false
	if s.Launch() {
		t.Error("returning user is not first run")
	}
	if s.AwayDays() != 1 {
		t.Errorf("away %d", s.AwayDays())
	}
}

func TestOldJSONLoads(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	old := `{"done":{"basics-1":[true,true,false]},"finished":{"basics-0":"2026-01-02"},"xp":1200,
"streak":4,"best":9,"last_active":"2026-01-03","cards":{"ls":{"box":2,"due":"2026-01-05","seen":5,"miss":1}},
"last_lesson":"basics-1","days":{"2026-01-03":40}}`
	if err := os.MkdirAll(filepath.Join(dir, "omalearn"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "omalearn", "progress.json"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Load()
	if s.Settings != DefaultSettings() {
		t.Errorf("settings %+v", s.Settings)
	}
	if s.Stat("steps") != 2 || s.Stat("lessons") != 1 || s.Stat("reviews") != 5 || s.Stat("reviews_right") != 4 {
		t.Errorf("backfill %v", s.Stats)
	}
	if s.XP != 1200 || s.Best != 9 || s.Cards["ls"].Box != 2 {
		t.Error("old fields lost")
	}
	if s.Launch() {
		t.Error("old user with progress is not a first run")
	}
	got := s.Record(Event{Kind: "launch"})
	var ids []string
	for _, a := range got {
		ids = append(ids, a.ID)
	}
	// retroactive: steps, lesson, best streak 9, level 5 (1200 xp), comeback (Jan -> Jun)
	for _, want := range []string{"first_step", "first_lesson", "streak_3", "streak_7", "level_5"} {
		if !s.Unlocked(want) {
			t.Errorf("retroactive %s missing (got %v)", want, ids)
		}
	}
}

func TestSettingsFalseSurvives(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	os.MkdirAll(filepath.Join(dir, "omalearn"), 0o755)
	for _, c := range []struct {
		json string
		want Settings
	}{
		{`{"settings":{"intro":"off","effects":false,"mascot":false}}`, Settings{Intro: "off", Effects: false, Mascot: false, Sound: true, Music: false}},
		{`{"settings":{"intro":"off","effects":false,"mascot":false,"sound":false,"music":false}}`, Settings{Intro: "off", Effects: false, Mascot: false, Sound: false, Music: false}},
		{`{"settings":{"effects":false,"music":true}}`, Settings{Intro: "full", Effects: false, Mascot: true, Sound: true, Music: true}},
		{`{"settings":{"intro":"weird"}}`, Settings{Intro: "full", Effects: true, Mascot: true, Sound: true, Music: false}},
		{`{}`, DefaultSettings()},
		{`not json`, DefaultSettings()},
	} {
		os.WriteFile(filepath.Join(dir, "omalearn", "progress.json"), []byte(c.json), 0o644)
		if got := Load().Settings; got != c.want {
			t.Errorf("%s: settings %+v, want %+v", c.json, got, c.want)
		}
	}
}

func TestLegacyLilFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", "")
	p := filepath.Join(home, ".local/state/lil/progress.json")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte(`{"xp":77}`), 0o644)
	s := Load()
	if s.XP != 77 {
		t.Fatalf("legacy file not read: xp %d", s.XP)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local/state/omalearn/progress.json")); err != nil {
		t.Errorf("save did not go to the new path: %v", err)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	s := Load()
	clk := at(2026, 6, 10, 12, 0)
	s.now = func() time.Time { return clk }
	s.Launch()
	finishLesson(s, "a", "basics", true)
	s.Record(Event{Kind: "hint", Track: "text"})
	s.Record(Event{Kind: "track", Track: "basics"})
	s.RecordGame("rogue", 1234)
	s.FoundEgg("sl")
	s.CompleteDaily()
	s.Settings = Settings{Intro: "short", Effects: false, Mascot: true, Sound: false, Music: true}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	r := Load()
	r.now = s.now
	cmp := func(name string, a, b any) {
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s: %v != %v", name, a, b)
		}
	}
	cmp("xp", r.XP, s.XP)
	cmp("stats", r.Stats, s.Stats)
	cmp("unlocks", r.Unlocks, s.Unlocks)
	cmp("tracks", r.TracksDone, s.TracksDone)
	cmp("hinted", r.Hinted, s.Hinted)
	cmp("scores", r.Scores, s.Scores)
	cmp("eggs", r.Eggs, s.Eggs)
	cmp("settings", r.Settings, s.Settings)
	cmp("lastseen", r.LastSeen, s.LastSeen)
	cmp("done", r.Done, s.Done)
	if !r.DailyDone() || r.BestScore("rogue") != 1234 || !r.Unlocked("no_hints_track") {
		t.Error("round trip lost derived state")
	}
	// The file is plain JSON with the documented keys.
	b, _ := os.ReadFile(s.path)
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"stats", "unlocks", "tracks_done", "hinted", "scores", "eggs", "daily_date", "last_seen", "settings"} {
		if _, ok := m[k]; !ok {
			t.Errorf("saved file lacks %q", k)
		}
	}
}

func TestTrackComplete(t *testing.T) {
	s, _ := testState(t, at(2026, 6, 10, 12, 0))
	finishLesson(s, "a", "basics", false)
	if s.TrackComplete(nil) || s.TrackComplete([]string{"a", "b"}) || !s.TrackComplete([]string{"a"}) {
		t.Error("TrackComplete wrong")
	}
}

func TestIntervalDays(t *testing.T) {
	cases := []struct {
		box, want int
	}{
		{-5, 0}, {-1, 0}, {0, 0}, {1, 1}, {2, 3}, {3, 7}, {4, 14}, {5, 30}, {6, 60}, {7, 60}, {99, 60},
	}
	for _, tc := range cases {
		if got := IntervalDays(tc.box); got != tc.want {
			t.Errorf("IntervalDays(%d) = %d, want %d", tc.box, got, tc.want)
		}
	}
}

func TestDueOrdering(t *testing.T) {
	s, _ := testState(t, at(2026, 6, 10, 12, 0))
	s.Cards = map[string]*Card{
		// Box 1 ties: oldest due first, then highest miss, then id asc.
		"z-box1-old-miss1": {Box: 1, Due: "2026-06-05", Miss: 1},
		"a-box1-old-miss3": {Box: 1, Due: "2026-06-05", Miss: 3},
		"b-box1-today-m5":  {Box: 1, Due: "2026-06-10", Miss: 5},
		"a-box1-today-m5":  {Box: 1, Due: "2026-06-10", Miss: 5},
		"c-box1-today-m0":  {Box: 1, Due: "2026-06-10", Miss: 0},
		// Box 0 beats Box 1 even if due later (today).
		"m-box0-today": {Box: 0, Due: "2026-06-10", Miss: 0},
		// Box 2 comes after Box 1 even if older overdue.
		"a-box2-ancient": {Box: 2, Due: "2026-01-01", Miss: 9},
		// Future card must not be included.
		"future-card": {Box: 1, Due: "2026-06-11", Miss: 4},
		// Nil entry must not panic.
		"nil-card": nil,
	}
	got := s.Due()
	want := []string{
		"m-box0-today",
		"a-box1-old-miss3",
		"z-box1-old-miss1",
		"a-box1-today-m5",
		"b-box1-today-m5",
		"c-box1-today-m0",
		"a-box2-ancient",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Due() =\n  %v\nwant:\n  %v", got, want)
	}
}

func TestDeckSummary(t *testing.T) {
	s, _ := testState(t, at(2026, 6, 10, 12, 0))

	// Empty deck.
	if got := s.DeckSummary(nil); got != (DeckSummary{}) {
		t.Fatalf("empty DeckSummary = %+v, want zero", got)
	}

	s.Cards = map[string]*Card{
		"due-today":    {Box: 1, Due: "2026-06-10"},
		"due-overdue":  {Box: 2, Due: "2026-06-08"},
		"future-2d-a":  {Box: 2, Due: "2026-06-12"},
		"future-2d-b":  {Box: 3, Due: "2026-06-12"},
		"future-7d":    {Box: 4, Due: "2026-06-17"},
		"clamped-hi":   {Box: 99, Due: "2026-06-30"},
		"clamped-lo":   {Box: -2, Due: "2026-06-10"},
		"orphan-due":   {Box: 1, Due: "2026-06-10"},
		"orphan-next1": {Box: 1, Due: "2026-06-11"},
		"nil-entry":    nil,
	}
	valid := func(id string) bool {
		return id != "orphan-due" && id != "orphan-next1"
	}
	got := s.DeckSummary(valid)
	want := DeckSummary{
		Total:     7,
		Due:       3,
		NextDays:  2,
		NextCount: 2,
		Boxes:     [7]int{1, 1, 2, 1, 1, 0, 1},
	}
	if got != want {
		t.Fatalf("DeckSummary(valid) = %+v, want %+v", got, want)
	}

	// nil valid counts all non-nil cards, including orphan-next1 (1 day away).
	gotAll := s.DeckSummary(nil)
	if gotAll.Total != 9 || gotAll.Due != 4 || gotAll.NextDays != 1 || gotAll.NextCount != 1 {
		t.Fatalf("DeckSummary(nil) = %+v", gotAll)
	}

	// Deck with only due cards reports NextDays == 0, NextCount == 0.
	onlyDue := s.DeckSummary(func(id string) bool { return id == "due-today" || id == "due-overdue" })
	if onlyDue.Total != 2 || onlyDue.Due != 2 || onlyDue.NextDays != 0 || onlyDue.NextCount != 0 {
		t.Fatalf("onlyDue DeckSummary = %+v", onlyDue)
	}
}

func TestPracticeAhead(t *testing.T) {
	s, _ := testState(t, at(2026, 6, 10, 12, 0))
	s.Cards = map[string]*Card{
		"due-now":       {Box: 1, Due: "2026-06-10", Miss: 5},
		"overdue":       {Box: 1, Due: "2026-06-09", Miss: 5},
		"b1-d2-m0":      {Box: 1, Due: "2026-06-12", Miss: 0},
		"b1-d1-m1":      {Box: 1, Due: "2026-06-11", Miss: 1},
		"b1-d1-m3":      {Box: 1, Due: "2026-06-11", Miss: 3},
		"b2-d1-m9":      {Box: 2, Due: "2026-06-11", Miss: 9},
		"b3-d5-m0":      {Box: 3, Due: "2026-06-15", Miss: 0},
		"orphan-future": {Box: 0, Due: "2026-06-11", Miss: 9},
		"nil-entry":     nil,
	}
	valid := func(id string) bool { return id != "orphan-future" }

	if got := s.PracticeAhead(valid, 0); len(got) != 0 {
		t.Fatalf("limit 0 returned %v", got)
	}
	if got := s.PracticeAhead(valid, -3); len(got) != 0 {
		t.Fatalf("negative limit returned %v", got)
	}

	got := s.PracticeAhead(valid, 3)
	want := []string{"b1-d1-m3", "b1-d1-m1", "b1-d2-m0"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("PracticeAhead(valid, 3) = %v, want %v", got, want)
	}

	gotAll := s.PracticeAhead(valid, 10)
	wantAll := []string{"b1-d1-m3", "b1-d1-m1", "b1-d2-m0", "b2-d1-m9", "b3-d5-m0"}
	if !reflect.DeepEqual(gotAll, wantAll) {
		t.Fatalf("PracticeAhead(valid, 10) = %v, want %v", gotAll, wantAll)
	}

	// Ensure PracticeAhead never mutates card boxes or due dates.
	if s.Cards["b1-d1-m3"].Box != 1 || s.Cards["b1-d1-m3"].Due != "2026-06-11" {
		t.Errorf("PracticeAhead mutated card: %+v", s.Cards["b1-d1-m3"])
	}
}

func TestCardInfo(t *testing.T) {
	var zero State
	if b, iv, ok := zero.CardInfo("missing"); ok || b != 0 || iv != 0 {
		t.Fatalf("zero.CardInfo = (%d, %d, %v), want (0, 0, false)", b, iv, ok)
	}
	if got := zero.Due(); len(got) != 0 {
		t.Fatalf("zero.Due = %v", got)
	}
	if got := zero.DeckSummary(nil); got != (DeckSummary{}) {
		t.Fatalf("zero.DeckSummary = %+v", got)
	}
	if got := zero.PracticeAhead(nil, 5); len(got) != 0 {
		t.Fatalf("zero.PracticeAhead = %v", got)
	}

	s, _ := testState(t, at(2026, 6, 10, 12, 0))
	s.Cards["c1"] = &Card{Box: 3, Due: "2026-06-17"}
	s.Cards["c-hi"] = &Card{Box: 42, Due: "2026-08-01"}
	s.Cards["c-lo"] = &Card{Box: -3, Due: "2026-06-10"}
	s.Cards["c-nil"] = nil

	if b, iv, ok := s.CardInfo("c1"); !ok || b != 3 || iv != 7 {
		t.Fatalf("CardInfo(c1) = (%d, %d, %v), want (3, 7, true)", b, iv, ok)
	}
	if b, iv, ok := s.CardInfo("c-hi"); !ok || b != 6 || iv != 60 {
		t.Fatalf("CardInfo(c-hi) = (%d, %d, %v), want (6, 60, true)", b, iv, ok)
	}
	if b, iv, ok := s.CardInfo("c-lo"); !ok || b != 0 || iv != 0 {
		t.Fatalf("CardInfo(c-lo) = (%d, %d, %v), want (0, 0, true)", b, iv, ok)
	}
	if _, _, ok := s.CardInfo("c-nil"); ok {
		t.Fatal("CardInfo(c-nil) should be !ok")
	}
	if _, _, ok := s.CardInfo("nope"); ok {
		t.Fatal("CardInfo(nope) should be !ok")
	}
}

func TestMigrate020Fixture(t *testing.T) {
	steps := map[string]int{
		"basics-01-navigate":     6,
		"basics-02-files":        8,
		"basics-03-help":         6,
		"basics-04-file-types":   6,
		"text-01-viewing":        7,
		"pipes-01-pipe":          5,
		"pipes-03-chaining":      6,
		"sedawk-04-surgery":      7,
		"perms-01-reading":       6,
		"perms-02-chmod":         6,
		"perms-04-scripts-umask": 6,
		"procs-02-signals":       6,
		"procs-03-jobs":          6,
		"procs-04-monitor":       6,
		"pacman-01-query":        7,
		"git-01-first-repo":      8,
	}

	t.Run("mid_lesson_cards_and_unfinished_text01", func(t *testing.T) {
		dir := t.TempDir()
		t.Setenv("XDG_STATE_HOME", dir)
		fixture := `{
  "done": {
    "basics-01-navigate": [true, true, true, false, false, false, false],
    "basics-02-files": [true, true, false, false, false, false, false, false],
    "basics-03-help": [true, true, true, true, true, true, true, true],
    "perms-04-scripts-umask": [true, true, true, true, true, false, false],
    "pipes-01-pipe": [true, true, true, true, true, true],
    "pacman-01-query": [true, true, true, true, true, true, true, true],
    "text-01-viewing": [true, true, true, false, false, false, false]
  },
  "finished": {
    "basics-03-help": "2026-03-10",
    "pipes-01-pipe": "2026-03-11",
    "pacman-01-query": "2026-03-12"
  },
  "xp": 420,
  "streak": 3,
  "best": 5,
  "last_active": "2026-06-09",
  "cards": {
    "basics-03-help#2": {"box": 3, "due": "2026-06-15", "seen": 4, "miss": 1},
    "basics-03-help#4": {"box": 2, "due": "2026-06-12", "seen": 2, "miss": 0},
    "basics-03-help#5": {"box": 1, "due": "2026-06-10", "seen": 1, "miss": 0},
    "basics-03-help#6": {"box": 5, "due": "2026-07-01", "seen": 8, "miss": 2},
    "perms-04-scripts-umask#2": {"box": 2, "due": "2026-06-14", "seen": 3, "miss": 0},
    "perms-04-scripts-umask#3": {"box": 4, "due": "2026-06-25", "seen": 6, "miss": 1},
    "perms-04-scripts-umask#4": {"box": 1, "due": "2026-06-10", "seen": 1, "miss": 0},
    "pipes-01-pipe#3": {"box": 4, "due": "2026-06-20", "seen": 5, "miss": 1},
    "pacman-01-query#2": {"box": 2, "due": "2026-06-11", "seen": 2, "miss": 0},
    "pacman-01-query#4": {"box": 3, "due": "2026-06-13", "seen": 3, "miss": 0},
    "pacman-01-query#5": {"box": 4, "due": "2026-06-17", "seen": 4, "miss": 1},
    "pacman-01-query#7": {"box": 5, "due": "2026-06-30", "seen": 6, "miss": 0}
  },
  "last_lesson": "basics-01-navigate",
  "days": {"2026-06-09": 50}
}`
		if err := os.MkdirAll(filepath.Join(dir, "omalearn"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "omalearn", "progress.json"), []byte(fixture), 0o644); err != nil {
			t.Fatal(err)
		}
		s := Load()
		clk := at(2026, 6, 10, 12, 0)
		s.now = func() time.Time { return clk }
		if s.Rev != 0 {
			t.Fatalf("0.2.0 fixture Rev = %d, want 0", s.Rev)
		}

		s.Migrate(steps)

		if s.Rev != 1 {
			t.Fatalf("Rev after Migrate = %d, want 1", s.Rev)
		}

		// basics-01-navigate: [T,T,T,F,F,F,F] -> drop idx 0 -> [T,T,F,F,F,F].
		wantNav := []bool{true, true, false, false, false, false}
		if !reflect.DeepEqual(s.Done["basics-01-navigate"], wantNav) {
			t.Errorf("basics-01-navigate Done = %v, want %v", s.Done["basics-01-navigate"], wantNav)
		}
		if s.Finished["basics-01-navigate"] != "" {
			t.Errorf("basics-01-navigate Finished = %q, want empty", s.Finished["basics-01-navigate"])
		}
		// Completing the remaining steps must finish the lesson.
		for _, idx := range []int{2, 3, 4, 5} {
			card := ""
			if idx == 4 {
				card = "basics-01-navigate#4"
			}
			s.CompleteStep("basics-01-navigate", idx, 6, XPDo, card)
		}
		if s.Finished["basics-01-navigate"] != "2026-06-10" {
			t.Errorf("basics-01-navigate Finished after completing = %q, want 2026-06-10", s.Finished["basics-01-navigate"])
		}
		if len(s.Done["basics-01-navigate"]) != 6 || s.Count("basics-01-navigate") != 6 {
			t.Errorf("basics-01-navigate Done = %v", s.Done["basics-01-navigate"])
		}

		// basics-03-help: 8 -> 6, finished preserved, cards #2,#4,#6 -> #1,#3,#4, removed #5 dropped.
		if len(s.Done["basics-03-help"]) != 6 || s.Count("basics-03-help") != 6 {
			t.Errorf("basics-03-help Done = %v", s.Done["basics-03-help"])
		}
		if s.Finished["basics-03-help"] != "2026-03-10" {
			t.Errorf("basics-03-help Finished = %q, want 2026-03-10", s.Finished["basics-03-help"])
		}
		wantHelpCards := map[string]Card{
			"basics-03-help#1": {Box: 3, Due: "2026-06-15", Seen: 4, Miss: 1},
			"basics-03-help#3": {Box: 2, Due: "2026-06-12", Seen: 2, Miss: 0},
			"basics-03-help#4": {Box: 5, Due: "2026-07-01", Seen: 8, Miss: 2},
		}
		for k, want := range wantHelpCards {
			got := s.Cards[k]
			if got == nil || *got != want {
				t.Errorf("Cards[%q] = %+v, want %+v", k, got, want)
			}
		}
		for _, gone := range []string{"basics-03-help#0", "basics-03-help#2", "basics-03-help#5", "basics-03-help#6"} {
			if _, ok := s.Cards[gone]; ok {
				t.Errorf("stale card %q still present", gone)
			}
		}

		// perms-04-scripts-umask: removed idx 4; cards #2,#3 preserved, #4 dropped.
		wantPerms := []bool{true, true, true, true, false, false}
		if !reflect.DeepEqual(s.Done["perms-04-scripts-umask"], wantPerms) {
			t.Errorf("perms-04-scripts-umask Done = %v, want %v", s.Done["perms-04-scripts-umask"], wantPerms)
		}
		if s.Cards["perms-04-scripts-umask#2"] == nil || s.Cards["perms-04-scripts-umask#2"].Box != 2 {
			t.Errorf("perms-04-scripts-umask#2 = %+v", s.Cards["perms-04-scripts-umask#2"])
		}
		if s.Cards["perms-04-scripts-umask#3"] == nil || s.Cards["perms-04-scripts-umask#3"].Box != 4 {
			t.Errorf("perms-04-scripts-umask#3 = %+v", s.Cards["perms-04-scripts-umask#3"])
		}
		if _, ok := s.Cards["perms-04-scripts-umask#4"]; ok {
			t.Error("perms-04-scripts-umask#4 (removed step) still present")
		}

		// pipes-01-pipe: 6 -> 5, card #3 -> #2.
		if len(s.Done["pipes-01-pipe"]) != 5 || s.Finished["pipes-01-pipe"] != "2026-03-11" {
			t.Errorf("pipes-01-pipe Done=%v Finished=%q", s.Done["pipes-01-pipe"], s.Finished["pipes-01-pipe"])
		}
		if s.Cards["pipes-01-pipe#2"] == nil || s.Cards["pipes-01-pipe#2"].Box != 4 {
			t.Errorf("pipes-01-pipe#2 = %+v", s.Cards["pipes-01-pipe#2"])
		}
		if _, ok := s.Cards["pipes-01-pipe#3"]; ok {
			t.Error("pipes-01-pipe#3 still present")
		}

		// pacman-01-query: 8 -> 7, cards #2,#4,#5,#7 -> #1,#3,#4,#6.
		if len(s.Done["pacman-01-query"]) != 7 || s.Finished["pacman-01-query"] != "2026-03-12" {
			t.Errorf("pacman-01-query Done=%v Finished=%q", s.Done["pacman-01-query"], s.Finished["pacman-01-query"])
		}
		for k, wantBox := range map[string]int{
			"pacman-01-query#1": 2,
			"pacman-01-query#3": 3,
			"pacman-01-query#4": 4,
			"pacman-01-query#6": 5,
		} {
			if c := s.Cards[k]; c == nil || c.Box != wantBox {
				t.Errorf("Cards[%q] = %+v, want Box %d", k, c, wantBox)
			}
		}
		for _, gone := range []string{"pacman-01-query#2", "pacman-01-query#5", "pacman-01-query#7"} {
			if _, ok := s.Cards[gone]; ok {
				t.Errorf("stale card %q still present", gone)
			}
		}

		// text-01-viewing (unfinished, no card #1): Done[1] cleared so learner gets the new quiz.
		wantText := []bool{true, false, true, false, false, false, false}
		if !reflect.DeepEqual(s.Done["text-01-viewing"], wantText) {
			t.Errorf("text-01-viewing Done = %v, want %v", s.Done["text-01-viewing"], wantText)
		}
		if s.Finished["text-01-viewing"] != "" {
			t.Errorf("text-01-viewing Finished = %q, want empty", s.Finished["text-01-viewing"])
		}
		if _, ok := s.Cards["text-01-viewing#1"]; ok {
			t.Error("unfinished text-01-viewing should not get card #1 during migration")
		}

		// Unchanged lesson stays unchanged; untouched lesson stays absent.
		wantFiles := []bool{true, true, false, false, false, false, false, false}
		if !reflect.DeepEqual(s.Done["basics-02-files"], wantFiles) {
			t.Errorf("basics-02-files Done = %v", s.Done["basics-02-files"])
		}
		if _, ok := s.Done["git-01-first-repo"]; ok {
			t.Error("untouched lesson git-01-first-repo should not be added to Done")
		}

		// Save/Load preserves Rev = 1.
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
		reloaded := Load()
		if reloaded.Rev != 1 {
			t.Errorf("reloaded Rev = %d, want 1", reloaded.Rev)
		}
	})

	t.Run("text01_finished_creates_card", func(t *testing.T) {
		s, _ := testState(t, at(2026, 6, 10, 12, 0))
		s.Done["text-01-viewing"] = []bool{true, true, true, true, true, true, true}
		s.Finished["text-01-viewing"] = "2026-03-15"
		s.Cards["text-01-viewing#4"] = &Card{Box: 3, Due: "2026-06-20", Seen: 4, Miss: 0}

		s.Migrate(steps)

		if !s.StepDone("text-01-viewing", 1) {
			t.Error("finished text-01-viewing should keep Done[1] = true")
		}
		if s.Finished["text-01-viewing"] != "2026-03-15" {
			t.Errorf("Finished date changed: %q", s.Finished["text-01-viewing"])
		}
		c1 := s.Cards["text-01-viewing#1"]
		if c1 == nil || c1.Box != 1 || c1.Due != "2026-06-11" {
			t.Errorf("text-01-viewing#1 = %+v, want Box=1 Due=2026-06-11", c1)
		}
		if c4 := s.Cards["text-01-viewing#4"]; c4 == nil || c4.Box != 3 {
			t.Errorf("text-01-viewing#4 altered: %+v", c4)
		}
	})

	t.Run("text01_existing_card_preserved", func(t *testing.T) {
		// Unfinished lesson that already earned card #1 keeps Done[1]=true.
		s1, _ := testState(t, at(2026, 6, 10, 12, 0))
		s1.Done["text-01-viewing"] = []bool{true, true, false, false, false, false, false}
		s1.Cards["text-01-viewing#1"] = &Card{Box: 2, Due: "2026-06-13", Seen: 1}
		s1.Migrate(steps)
		if !s1.StepDone("text-01-viewing", 1) {
			t.Error("unfinished text-01-viewing with existing card #1 should keep Done[1]=true")
		}
		if s1.Cards["text-01-viewing#1"].Box != 2 {
			t.Errorf("existing card #1 overwritten: %+v", s1.Cards["text-01-viewing#1"])
		}

		// Finished lesson that already earned card #1 keeps its card untouched.
		s2, _ := testState(t, at(2026, 6, 10, 12, 0))
		s2.Done["text-01-viewing"] = []bool{true, true, true, true, true, true, true}
		s2.Finished["text-01-viewing"] = "2026-05-01"
		s2.Cards["text-01-viewing#1"] = &Card{Box: 4, Due: "2026-06-24", Seen: 5}
		s2.Migrate(steps)
		if s2.Cards["text-01-viewing#1"].Box != 4 || s2.Cards["text-01-viewing#1"].Due != "2026-06-24" {
			t.Errorf("existing card #1 on finished lesson overwritten: %+v", s2.Cards["text-01-viewing#1"])
		}
	})

	t.Run("removing_unchecked_read_finishes_lesson", func(t *testing.T) {
		s, _ := testState(t, at(2026, 6, 10, 12, 0))
		s.Done["perms-04-scripts-umask"] = []bool{true, true, true, true, false, true, true}
		s.Migrate(steps)
		if len(s.Done["perms-04-scripts-umask"]) != 6 || s.Count("perms-04-scripts-umask") != 6 {
			t.Errorf("Done = %v", s.Done["perms-04-scripts-umask"])
		}
		if s.Finished["perms-04-scripts-umask"] != "2026-06-10" {
			t.Errorf("Finished = %q, want 2026-06-10", s.Finished["perms-04-scripts-umask"])
		}
	})

	t.Run("cards_without_done_and_zero_state_safe", func(t *testing.T) {
		var zero State
		zero.Migrate(steps)
		if zero.Rev != 1 || len(zero.Done) != 0 || len(zero.Finished) != 0 || len(zero.Cards) != 0 {
			t.Errorf("zero state after Migrate: rev=%d done=%v fin=%v cards=%v", zero.Rev, zero.Done, zero.Finished, zero.Cards)
		}

		// 0.2.0 user who called ResetLesson (no Done/Finished, old cards remain).
		s, _ := testState(t, at(2026, 6, 10, 12, 0))
		s.Cards["basics-03-help#2"] = &Card{Box: 2, Due: "2026-06-12"}
		s.Cards["basics-03-help#4"] = &Card{Box: 3, Due: "2026-06-15"}
		s.Cards["basics-03-help#6"] = &Card{Box: 4, Due: "2026-06-20"}
		s.Migrate(steps)
		if s.Cards["basics-03-help#1"] == nil || s.Cards["basics-03-help#1"].Box != 2 ||
			s.Cards["basics-03-help#3"] == nil || s.Cards["basics-03-help#3"].Box != 3 ||
			s.Cards["basics-03-help#4"] == nil || s.Cards["basics-03-help#4"].Box != 4 {
			t.Errorf("orphaned old cards not remapped: %+v", s.Cards)
		}
		if _, ok := s.Cards["basics-03-help#2"]; ok {
			t.Error("basics-03-help#2 should be removed")
		}
		if _, ok := s.Cards["basics-03-help#6"]; ok {
			t.Error("basics-03-help#6 should be removed")
		}

		// Already-new-length Done with already-new cards (pre-Rev dev build) must not double-shift.
		dev, _ := testState(t, at(2026, 6, 10, 12, 0))
		dev.Done["basics-03-help"] = []bool{true, true, true, true, true, true}
		dev.Finished["basics-03-help"] = "2026-06-09"
		dev.Cards["basics-03-help#1"] = &Card{Box: 2, Due: "2026-06-12"}
		dev.Cards["basics-03-help#3"] = &Card{Box: 3, Due: "2026-06-15"}
		dev.Cards["basics-03-help#4"] = &Card{Box: 4, Due: "2026-06-20"}
		dev.Migrate(steps)
		if dev.Cards["basics-03-help#1"] == nil || dev.Cards["basics-03-help#1"].Box != 2 ||
			dev.Cards["basics-03-help#3"] == nil || dev.Cards["basics-03-help#3"].Box != 3 ||
			dev.Cards["basics-03-help#4"] == nil || dev.Cards["basics-03-help#4"].Box != 4 {
			t.Errorf("already-migrated new-length cards corrupted: %+v", dev.Cards)
		}
	})
}

func TestMigrateIdempotent(t *testing.T) {
	steps := map[string]int{
		"basics-01-navigate":     6,
		"basics-03-help":         6,
		"perms-04-scripts-umask": 6,
		"text-01-viewing":        7,
		"pipes-01-pipe":          5,
	}

	s, clk := testState(t, at(2026, 6, 10, 12, 0))
	s.Done["basics-01-navigate"] = []bool{true, true, true, false, false, false, false}
	s.Done["basics-03-help"] = []bool{true, true, true, true, true, true, true, true}
	s.Done["perms-04-scripts-umask"] = []bool{true, true, true, true, true, false, false}
	s.Done["text-01-viewing"] = []bool{true, true, true, true, true, true, true}
	s.Done["pipes-01-pipe"] = []bool{true, true, true, true, false, false}
	s.Finished["basics-03-help"] = "2026-03-10"
	s.Finished["text-01-viewing"] = "2026-03-15"
	s.Cards["basics-03-help#2"] = &Card{Box: 2, Due: "2026-06-12", Seen: 2}
	s.Cards["basics-03-help#4"] = &Card{Box: 3, Due: "2026-06-15", Seen: 4}
	s.Cards["basics-03-help#6"] = &Card{Box: 4, Due: "2026-06-20", Seen: 6}
	s.Cards["pipes-01-pipe#3"] = &Card{Box: 1, Due: "2026-06-11", Seen: 1}
	s.Cards["text-01-viewing#4"] = &Card{Box: 3, Due: "2026-06-17", Seen: 3}

	s.Migrate(steps)
	first, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}

	// Calling Migrate again (even on a later date) must produce identical state.
	*clk = at(2026, 6, 12, 9, 0)
	s.Migrate(steps)
	s.Migrate(steps)
	second, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("Migrate not idempotent:\nfirst:  %s\nsecond: %s", first, second)
	}

	// Even with Rev >= 1, Migrate still truncates stale longer Done slices and
	// recomputes Finished without re-running Rev 0 -> 1 card shifts.
	s2, _ := testState(t, at(2026, 6, 10, 12, 0))
	s2.Rev = 1
	s2.Done["basics-01-navigate"] = []bool{true, true, true, true, true, true, false}
	s2.Cards["basics-01-navigate#4"] = &Card{Box: 2, Due: "2026-06-13", Seen: 2}
	s2.Migrate(steps)
	if len(s2.Done["basics-01-navigate"]) != 6 || s2.Finished["basics-01-navigate"] != "2026-06-10" {
		t.Errorf("Rev=1 stale slice not truncated/finished: Done=%v Finished=%q", s2.Done["basics-01-navigate"], s2.Finished["basics-01-navigate"])
	}
	if s2.Cards["basics-01-navigate#4"] == nil || s2.Cards["basics-01-navigate#4"].Box != 2 {
		t.Errorf("Rev=1 should not re-shift card #4: %+v", s2.Cards)
	}
}

func TestCompleteStepStaleLength(t *testing.T) {
	s, _ := testState(t, at(2026, 6, 10, 12, 0))
	// Stale 7-step Done slice on a 6-step lesson, plus a corrupt nil card entry.
	s.Done["basics-01-navigate"] = []bool{true, true, true, false, false, false, false}
	s.Cards["basics-01-navigate#4"] = nil

	if xp := s.CompleteStep("basics-01-navigate", 3, 6, XPDo, ""); xp != XPDo {
		t.Fatalf("step 3 xp = %d, want %d", xp, XPDo)
	}
	if len(s.Done["basics-01-navigate"]) != 6 {
		t.Fatalf("len(Done) after truncation = %d, want 6", len(s.Done["basics-01-navigate"]))
	}
	if s.Finished["basics-01-navigate"] != "" {
		t.Fatalf("finished prematurely after step 3: %q", s.Finished["basics-01-navigate"])
	}

	if xp := s.CompleteStep("basics-01-navigate", 4, 6, XPQuiz, "basics-01-navigate#4"); xp != XPQuiz {
		t.Fatalf("step 4 xp = %d, want %d", xp, XPQuiz)
	}
	c := s.Cards["basics-01-navigate#4"]
	if c == nil || c.Box != 1 || c.Due != "2026-06-11" {
		t.Fatalf("nil card not recreated: %+v", c)
	}

	if xp := s.CompleteStep("basics-01-navigate", 5, 6, XPDo, ""); xp != XPDo+XPLesson {
		t.Fatalf("final step xp = %d, want %d", xp, XPDo+XPLesson)
	}
	if s.Finished["basics-01-navigate"] != "2026-06-10" {
		t.Fatalf("Finished = %q, want 2026-06-10", s.Finished["basics-01-navigate"])
	}
	if len(s.Done["basics-01-navigate"]) != 6 || s.Count("basics-01-navigate") != 6 {
		t.Errorf("Done = %v", s.Done["basics-01-navigate"])
	}
}

func TestReviewBoxOutOfRange(t *testing.T) {
	s, _ := testState(t, at(2026, 6, 10, 12, 0))
	s.Cards["neg-right"] = &Card{Box: -3, Due: "2026-06-10"}
	s.Cards["neg-wrong"] = &Card{Box: -3, Due: "2026-06-10"}
	s.Cards["huge-right"] = &Card{Box: 99, Due: "2026-06-10"}
	s.Cards["huge-wrong"] = &Card{Box: 99, Due: "2026-06-10"}
	s.Cards["edge-hi"] = &Card{Box: len(intervals), Due: "2026-06-10"}
	s.Cards["nil-card"] = nil

	if xp := s.Review("neg-right", true); xp != XPReview {
		t.Errorf("neg-right xp = %d, want %d", xp, XPReview)
	}
	if c := s.Cards["neg-right"]; c.Box != 1 || c.Due != "2026-06-11" || c.Seen != 1 || c.Miss != 0 {
		t.Errorf("neg-right card = %+v, want Box=1 Due=2026-06-11 Seen=1 Miss=0", c)
	}

	if xp := s.Review("neg-wrong", false); xp != 0 {
		t.Errorf("neg-wrong xp = %d, want 0", xp)
	}
	if c := s.Cards["neg-wrong"]; c.Box != 1 || c.Due != "2026-06-11" || c.Seen != 1 || c.Miss != 1 {
		t.Errorf("neg-wrong card = %+v, want Box=1 Due=2026-06-11 Seen=1 Miss=1", c)
	}

	if xp := s.Review("huge-right", true); xp != XPReview {
		t.Errorf("huge-right xp = %d, want %d", xp, XPReview)
	}
	if c := s.Cards["huge-right"]; c.Box != len(intervals)-1 || c.Due != "2026-08-09" || c.Seen != 1 || c.Miss != 0 {
		t.Errorf("huge-right card = %+v, want Box=%d Due=2026-08-09 Seen=1 Miss=0", c, len(intervals)-1)
	}

	if xp := s.Review("huge-wrong", false); xp != 0 {
		t.Errorf("huge-wrong xp = %d, want 0", xp)
	}
	if c := s.Cards["huge-wrong"]; c.Box != 1 || c.Due != "2026-06-11" || c.Seen != 1 || c.Miss != 1 {
		t.Errorf("huge-wrong card = %+v, want Box=1 Due=2026-06-11 Seen=1 Miss=1", c)
	}

	if xp := s.Review("edge-hi", true); xp != XPReview {
		t.Errorf("edge-hi xp = %d, want %d", xp, XPReview)
	}
	if c := s.Cards["edge-hi"]; c.Box != len(intervals)-1 || c.Due != "2026-08-09" {
		t.Errorf("edge-hi card = %+v, want Box=%d Due=2026-08-09", c, len(intervals)-1)
	}

	if xp := s.Review("nil-card", true); xp != 0 {
		t.Errorf("nil-card xp = %d, want 0", xp)
	}
	if xp := s.Review("missing", true); xp != 0 {
		t.Errorf("missing xp = %d, want 0", xp)
	}

	// Manually constructed State with nil maps/clock must not panic either.
	manual := State{Cards: map[string]*Card{"x": {Box: 99}}}
	if xp := manual.Review("x", true); xp != XPReview || manual.Cards["x"].Box != len(intervals)-1 {
		t.Errorf("manual Review = xp %d, card %+v", xp, manual.Cards["x"])
	}
}

func TestLoadCorruptBacksUp(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	p := filepath.Join(dir, "omalearn", "progress.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}

	firstCorrupt := `{"xp": 999, broken`
	if err := os.WriteFile(p, []byte(firstCorrupt), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Load()
	if s.Rev != currentRev {
		t.Fatalf("corrupt Load Rev = %d, want %d", s.Rev, currentRev)
	}
	if s.Settings != DefaultSettings() || s.XP != 0 || len(s.Done) != 0 {
		t.Fatalf("corrupt Load did not reset state cleanly: %+v", s)
	}
	backupPath := p + ".corrupt"
	got, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatalf("expected .corrupt backup at %s: %v", backupPath, err)
	}
	if string(got) != firstCorrupt {
		t.Fatalf(".corrupt backup = %q, want %q", string(got), firstCorrupt)
	}

	// A second corrupt load must NOT overwrite the existing .corrupt backup.
	secondCorrupt := `{"xp": 111, also broken`
	if err := os.WriteFile(p, []byte(secondCorrupt), 0o644); err != nil {
		t.Fatal(err)
	}
	s2 := Load()
	if s2.Rev != currentRev {
		t.Fatalf("second corrupt Load Rev = %d, want %d", s2.Rev, currentRev)
	}
	got2, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatalf("reading .corrupt backup: %v", err)
	}
	if string(got2) != firstCorrupt {
		t.Fatalf(".corrupt backup overwritten: got %q, want %q", string(got2), firstCorrupt)
	}

	// Type-mismatch JSON also backs up and discards partially decoded fields.
	dir2 := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir2)
	p2 := filepath.Join(dir2, "omalearn", "progress.json")
	if err := os.MkdirAll(filepath.Dir(p2), 0o755); err != nil {
		t.Fatal(err)
	}
	typeMismatch := `{"xp": 500, "streak": "not-an-int"}`
	if err := os.WriteFile(p2, []byte(typeMismatch), 0o644); err != nil {
		t.Fatal(err)
	}
	s3 := Load()
	if s3.Rev != currentRev || s3.XP != 0 || s3.Settings != DefaultSettings() {
		t.Fatalf("type-mismatch Load not reset cleanly: rev=%d xp=%d settings=%+v", s3.Rev, s3.XP, s3.Settings)
	}
	got3, err := os.ReadFile(p2 + ".corrupt")
	if err != nil || string(got3) != typeMismatch {
		t.Fatalf("type-mismatch .corrupt = %q (err=%v), want %q", string(got3), err, typeMismatch)
	}
}
