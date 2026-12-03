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
		{`{"settings":{"intro":"off","effects":false,"mascot":false}}`, Settings{"off", false, false}},
		{`{"settings":{"effects":false}}`, Settings{"full", false, true}},
		{`{"settings":{"intro":"weird"}}`, Settings{"full", true, true}},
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
	s.Settings = Settings{Intro: "short", Effects: false, Mascot: true}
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
