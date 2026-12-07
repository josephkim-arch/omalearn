package lesson

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

func boolPtr(v bool) *bool { return &v }

func TestStepIsCard(t *testing.T) {
	cases := []struct {
		kind string
		card *bool
		want bool
	}{
		{"quiz", nil, true},
		{"quiz", boolPtr(true), true},
		{"quiz", boolPtr(false), false},
		{"type", nil, true},
		{"type", boolPtr(true), true},
		{"type", boolPtr(false), false},
		{"do", nil, false},
		{"do", boolPtr(false), false},
		{"do", boolPtr(true), false},
		{"read", nil, false},
		{"read", boolPtr(false), false},
		{"read", boolPtr(true), false},
		{"explore", nil, false},
		{"explore", boolPtr(false), false},
		{"explore", boolPtr(true), false},
	}
	for _, tc := range cases {
		s := Step{Kind: tc.kind, Card: tc.card}
		if got := s.IsCard(); got != tc.want {
			t.Errorf("Step{Kind:%q, Card:%v}.IsCard() = %v, want %v", tc.kind, tc.card, got, tc.want)
		}
	}
}

func TestValidateStepCard(t *testing.T) {
	tracksTOML := `[[track]]
id = "t"
title = "Test"
icon = "x"
blurb = "b"
level = "beginner"
`
	cases := []struct {
		name    string
		step    string
		wantErr bool
	}{
		{
			name: "read with card=true rejected",
			step: `[[step]]
kind = "read"
prompt = "Hello"
card = true
`,
			wantErr: true,
		},
		{
			name: "do with card=true rejected",
			step: `[[step]]
kind = "do"
prompt = "Run pwd"
answer = "pwd"
card = true
[[step.check]]
type = "output_contains"
text = "/home"
`,
			wantErr: true,
		},
		{
			name: "explore with card=true rejected",
			step: `[[step]]
kind = "explore"
prompt = "Look"
command = "uname"
card = true
`,
			wantErr: true,
		},
		{
			name: "do with card=false allowed",
			step: `[[step]]
kind = "do"
prompt = "Run pwd"
answer = "pwd"
card = false
[[step.check]]
type = "output_contains"
text = "/home"
`,
			wantErr: false,
		},
		{
			name: "quiz with card=true allowed",
			step: `[[step]]
kind = "quiz"
prompt = "Pick one"
choices = ["a", "b"]
correct = 0
card = true
`,
			wantErr: false,
		},
		{
			name: "quiz with card=false allowed",
			step: `[[step]]
kind = "quiz"
prompt = "Pick one"
choices = ["a", "b"]
correct = 0
card = false
`,
			wantErr: false,
		},
		{
			name: "type with card=true allowed",
			step: `[[step]]
kind = "type"
prompt = "Type ls"
answer = "ls"
accept = ["^ls$"]
card = true
`,
			wantErr: false,
		},
		{
			name: "type with card=false allowed",
			step: `[[step]]
kind = "type"
prompt = "Type ls"
answer = "ls"
accept = ["^ls$"]
card = false
`,
			wantErr: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lessonTOML := "id = \"t-01\"\ntitle = \"One\"\n" + tc.step
			fsys := fstest.MapFS{
				"lessons/tracks.toml":    {Data: []byte(tracksTOML)},
				"lessons/t/01-test.toml": {Data: []byte(lessonTOML)},
			}
			_, err := Load(fsys, "lessons")
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected validation error, got nil")
				}
				if !strings.Contains(err.Error(), "card") {
					t.Fatalf("expected error mentioning card, got %v", err)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestLoadRealCurriculum(t *testing.T) {
	cur, err := Load(os.DirFS("../.."), "lessons")
	if err != nil {
		t.Fatalf("Load real lessons: %v", err)
	}
	if len(cur.Tracks) == 0 {
		t.Fatal("no tracks loaded")
	}
	for _, tr := range cur.Tracks {
		for _, l := range tr.Lessons {
			for i := range l.Steps {
				st := &l.Steps[i]
				if st.IsCard() && st.Kind != "quiz" && st.Kind != "type" {
					t.Errorf("%s step %d: non-reviewable kind %q marked IsCard()", l.ID, i+1, st.Kind)
				}
			}
		}
	}
}

// TestStepManifest locks down the exact step count and step-kind sequence for
// every lesson in the curriculum. Saved user progress (Done slices and review
// card IDs "<lesson>#<index>") is index-keyed, so removing, inserting before
// existing steps, changing a step's kind in place, or reordering steps without
// a corresponding progress.State.Migrate revision will corrupt saved progress.
func TestStepManifest(t *testing.T) {
	cur, err := Load(os.DirFS("../.."), "lessons")
	if err != nil {
		t.Fatalf("Load real lessons: %v", err)
	}

	manifest := map[string][]string{
		"basics-01-navigate":         {"do", "do", "do", "do", "quiz", "do"},
		"basics-02-files":            {"do", "do", "do", "do", "do", "quiz", "do", "do"},
		"basics-03-help":             {"do", "quiz", "do", "type", "quiz", "do"},
		"basics-04-file-types":       {"do", "do", "do", "quiz", "do", "do"},
		"text-01-viewing":            {"do", "quiz", "do", "do", "quiz", "do", "do"},
		"text-02-grep":               {"do", "do", "do", "quiz", "do", "do", "do"},
		"text-03-find":               {"do", "quiz", "do", "do", "do", "do", "do"},
		"text-04-sort-cut":           {"do", "quiz", "do", "do", "quiz", "do", "do"},
		"pipes-01-pipe":              {"do", "do", "quiz", "do", "do"},
		"pipes-02-redirect":          {"do", "do", "quiz", "do", "do", "quiz", "do", "do"},
		"pipes-03-chaining":          {"do", "do", "quiz", "do", "quiz", "do"},
		"pipes-04-tee-xargs-subst":   {"do", "quiz", "type", "do", "do", "quiz", "do"},
		"sedawk-01-tr-sed":           {"do", "do", "do", "do", "quiz", "do", "do", "do"},
		"sedawk-02-addresses":        {"do", "quiz", "do", "do", "do", "do", "do"},
		"sedawk-03-awk":              {"do", "do", "quiz", "do", "do", "do", "do"},
		"sedawk-04-surgery":          {"do", "do", "do", "quiz", "do", "do", "do"},
		"perms-01-reading":           {"do", "quiz", "quiz", "explore", "do", "do"},
		"perms-02-chmod":             {"do", "do", "quiz", "do", "do", "do"},
		"perms-03-users":             {"explore", "quiz", "type", "type", "quiz", "quiz", "type"},
		"perms-04-scripts-umask":     {"do", "do", "quiz", "quiz", "do", "do"},
		"procs-01-ps":                {"do", "quiz", "explore", "explore", "do", "do"},
		"procs-02-signals":           {"do", "do", "quiz", "do", "quiz", "do"},
		"procs-03-jobs":              {"do", "quiz", "type", "type", "quiz", "do"},
		"procs-04-monitor":           {"explore", "quiz", "explore", "quiz", "do", "do"},
		"pacman-01-query":            {"explore", "quiz", "explore", "type", "quiz", "explore", "type"},
		"pacman-02-install-remove":   {"explore", "explore", "type", "type", "quiz", "quiz", "type"},
		"pacman-03-aur-yay":          {"quiz", "type", "type", "quiz", "explore", "quiz", "type"},
		"pacman-04-maintenance":      {"explore", "type", "do", "do", "do", "quiz", "explore", "type"},
		"systemd-01-status":          {"explore", "quiz", "explore", "type", "explore", "type"},
		"systemd-02-control":         {"type", "quiz", "type", "explore", "quiz", "quiz", "type"},
		"systemd-03-user-units":      {"explore", "explore", "do", "type", "explore", "quiz", "type"},
		"systemd-04-journalctl":      {"explore", "quiz", "type", "explore", "type", "type", "quiz", "type"},
		"system-01-disk-space":       {"explore", "quiz", "explore", "do", "do", "do", "quiz", "type"},
		"system-02-mounts":           {"explore", "quiz", "explore", "explore", "quiz", "do", "type"},
		"system-03-network":          {"explore", "quiz", "explore", "explore", "quiz", "explore", "type", "type"},
		"system-04-hardware":         {"do", "explore", "do", "quiz", "do", "explore", "explore", "type"},
		"omarchy-01-command-center":  {"explore", "explore", "quiz", "quiz", "explore", "type"},
		"omarchy-02-themes-fonts":    {"explore", "explore", "type", "quiz", "type", "explore", "type"},
		"omarchy-03-install-update":  {"type", "explore", "explore", "type", "quiz", "type", "type"},
		"omarchy-04-config-files":    {"quiz", "explore", "explore", "quiz", "do", "do"},
		"hyprland-01-query":          {"explore", "explore", "explore", "quiz", "explore", "explore", "type"},
		"hyprland-02-json-jq":        {"explore", "do", "do", "do", "do", "type"},
		"hyprland-03-dispatch":       {"type", "type", "quiz", "type", "explore", "quiz", "type"},
		"hyprland-04-config":         {"explore", "do", "do", "type", "explore", "quiz", "do"},
		"git-01-first-repo":          {"do", "do", "do", "do", "do", "do", "quiz", "do"},
		"git-02-changes":             {"do", "quiz", "do", "do", "do", "do", "quiz", "do"},
		"git-03-branches":            {"do", "do", "do", "do", "quiz", "do", "do"},
		"git-04-undo":                {"do", "do", "do", "do", "quiz", "do", "do", "do"},
		"git-05-remotes":             {"do", "do", "do", "do", "quiz", "do", "type", "do"},
		"power-01-variables-quoting": {"do", "quiz", "do", "do", "do", "quiz", "do"},
		"power-02-globs-archives":    {"do", "do", "quiz", "do", "do", "do", "do", "do"},
		"power-03-aliases-history":   {"do", "do", "do", "do", "quiz", "quiz", "type"},
		"power-04-scripts-remote":    {"do", "quiz", "do", "do", "do", "do", "type", "type"},
	}

	const migrateNote = "Removing, inserting, changing kind in place, or reordering existing steps breaks index-keyed progress/cards — add a progress.State.Migrate revision (bump State.Rev) before updating this manifest."

	seen := map[string]bool{}
	for _, tr := range cur.Tracks {
		for _, l := range tr.Lessons {
			seen[l.ID] = true
			got := make([]string, len(l.Steps))
			for i, st := range l.Steps {
				got[i] = st.Kind
			}
			want, ok := manifest[l.ID]
			if !ok {
				t.Errorf("unexpected lesson %q (%d steps %v) not in step manifest. Add it to TestStepManifest (if replacing/renaming an existing lesson, add a progress.State.Migrate revision).", l.ID, len(got), got)
				continue
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("step manifest mismatch for %q:\n  got  (%d): %v\n  want (%d): %v\n%s",
					l.ID, len(got), got, len(want), want, migrateNote)
			}
		}
	}
	for id := range manifest {
		if !seen[id] {
			t.Errorf("lesson %q in step manifest is missing from curriculum. %s", id, migrateNote)
		}
	}
	if len(seen) != 53 {
		t.Errorf("curriculum lesson count = %d, want 53", len(seen))
	}
}

func TestValidateWhy(t *testing.T) {
	tracksTOML := `[[track]]
id = "t"
title = "Test"
icon = "x"
blurb = "b"
level = "beginner"
`
	exact96 := strings.Repeat("—", 96) // multi-byte UTF-8, exactly 96 runes
	over96 := strings.Repeat("a", 97)
	over96UTF8 := strings.Repeat("—", 97)

	cases := []struct {
		name    string
		step    string
		wantErr bool
	}{
		{
			name: "valid quiz with why",
			step: `[[step]]
kind = "quiz"
prompt = "Pick one"
choices = ["a", "b", "c"]
correct = 1
why = ["Choice a is wrong.", "", "` + exact96 + `"]
`,
			wantErr: false,
		},
		{
			name: "valid quiz without why",
			step: `[[step]]
kind = "quiz"
prompt = "Pick one"
choices = ["a", "b"]
correct = 0
`,
			wantErr: false,
		},
		{
			name: "valid quiz with empty why slice",
			step: `[[step]]
kind = "quiz"
prompt = "Pick one"
choices = ["a", "b"]
correct = 0
why = []
`,
			wantErr: false,
		},
		{
			name: "wrong length too short",
			step: `[[step]]
kind = "quiz"
prompt = "Pick one"
choices = ["a", "b", "c"]
correct = 0
why = ["", "nope"]
`,
			wantErr: true,
		},
		{
			name: "wrong length too long",
			step: `[[step]]
kind = "quiz"
prompt = "Pick one"
choices = ["a", "b"]
correct = 0
why = ["", "nope", "extra"]
`,
			wantErr: true,
		},
		{
			name: "non-empty at correct index",
			step: `[[step]]
kind = "quiz"
prompt = "Pick one"
choices = ["a", "b", "c"]
correct = 1
why = ["wrong a", "should be empty", "wrong c"]
`,
			wantErr: true,
		},
		{
			name: "multiline entry rejected",
			step: `[[step]]
kind = "quiz"
prompt = "Pick one"
choices = ["a", "b"]
correct = 0
why = ["", "line one\nline two"]
`,
			wantErr: true,
		},
		{
			name: "exceeds 96 runes ascii",
			step: `[[step]]
kind = "quiz"
prompt = "Pick one"
choices = ["a", "b"]
correct = 0
why = ["", "` + over96 + `"]
`,
			wantErr: true,
		},
		{
			name: "exceeds 96 runes utf8",
			step: `[[step]]
kind = "quiz"
prompt = "Pick one"
choices = ["a", "b"]
correct = 0
why = ["", "` + over96UTF8 + `"]
`,
			wantErr: true,
		},
		{
			name: "why on do step rejected",
			step: `[[step]]
kind = "do"
prompt = "Run pwd"
answer = "pwd"
why = ["no"]
[[step.check]]
type = "output_contains"
text = "/home"
`,
			wantErr: true,
		},
		{
			name: "why on type step rejected",
			step: `[[step]]
kind = "type"
prompt = "Type ls"
answer = "ls"
accept = ["^ls$"]
why = ["no"]
`,
			wantErr: true,
		},
		{
			name: "why on read step rejected",
			step: `[[step]]
kind = "read"
prompt = "Read"
why = ["no"]
`,
			wantErr: true,
		},
		{
			name: "why on explore step rejected",
			step: `[[step]]
kind = "explore"
prompt = "Look"
command = "uname"
why = ["no"]
`,
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lessonTOML := "id = \"t-01\"\ntitle = \"One\"\n" + tc.step
			fsys := fstest.MapFS{
				"lessons/tracks.toml":    {Data: []byte(tracksTOML)},
				"lessons/t/01-test.toml": {Data: []byte(lessonTOML)},
			}
			cur, err := Load(fsys, "lessons")
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected validation error, got nil")
				}
				if !strings.Contains(err.Error(), "why") {
					t.Fatalf("expected error mentioning why, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.name == "valid quiz with why" {
				got := cur.Lesson("t-01").Steps[0].Why
				want := []string{"Choice a is wrong.", "", exact96}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("decoded Why = %#v, want %#v", got, want)
				}
			}
		})
	}
}
