package progress

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestMain points HOME (and the XDG dirs) at a temp dir for the whole
// package: Load falls back to $HOME/.local/state/lil, and a test must never
// pick up the real machine's old progress file.
func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "omalearn-progress-test-")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", filepath.Join(tmp, "home"))
	os.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	code := m.Run()
	os.RemoveAll(tmp)
	os.Exit(code)
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Progress saved under the app's old name (lil) loads when there is no
// omalearn progress yet, whether XDG_STATE_HOME is set (Omarchy exports it)
// or not; the old file is only read, never changed or removed.
func TestOldNameFallback(t *testing.T) {
	const old = `{"xp":1234,"streak":2,"best":5,"last_lesson":"basics-02-files"}`
	const newer = `{"xp":77}`
	cases := []struct {
		name  string
		xdg   bool              // XDG_STATE_HOME set
		files map[string]string // relative to the test root
		want  int               // xp after Load
	}{
		{"xdg old file", true, map[string]string{"state/lil/progress.json": old}, 1234},
		{"home old file, xdg set", true, map[string]string{"home/.local/state/lil/progress.json": old}, 1234},
		{"home old file, xdg unset", false, map[string]string{"home/.local/state/lil/progress.json": old}, 1234},
		{"xdg old file wins over home", true, map[string]string{"state/lil/progress.json": old, "home/.local/state/lil/progress.json": `{"xp":5}`}, 1234},
		{"omalearn file wins (xdg)", true, map[string]string{"state/lil/progress.json": old, "state/omalearn/progress.json": newer}, 77},
		{"omalearn file wins (home)", false, map[string]string{"home/.local/state/lil/progress.json": old, "home/.local/state/omalearn/progress.json": newer}, 77},
		{"corrupt omalearn file still counts as existing", true, map[string]string{"state/lil/progress.json": old, "state/omalearn/progress.json": "{not json"}, 0},
		{"nothing", true, nil, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("HOME", filepath.Join(root, "home"))
			if c.xdg {
				t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
			} else {
				t.Setenv("XDG_STATE_HOME", "")
			}
			for rel, body := range c.files {
				writeFile(t, filepath.Join(root, rel), body)
			}
			s := Load()
			if s.XP != c.want {
				t.Fatalf("xp %d, want %d", s.XP, c.want)
			}
			s.AddXP(1)
			if err := s.Save(); err != nil {
				t.Fatal(err)
			}
			// Saving writes the omalearn file; old files stay byte-identical.
			want := filepath.Join(root, "state", "omalearn", "progress.json")
			if !c.xdg {
				want = filepath.Join(root, "home", ".local", "state", "omalearn", "progress.json")
			}
			if _, err := os.Stat(want); err != nil {
				t.Errorf("not saved to %s: %v", want, err)
			}
			for rel, body := range c.files {
				if filepath.Base(filepath.Dir(rel)) != "lil" {
					continue
				}
				b, err := os.ReadFile(filepath.Join(root, rel))
				if err != nil || !bytes.Equal(b, []byte(body)) {
					t.Errorf("old file %s changed: %q, %v", rel, b, err)
				}
			}
			if c.want == 1234 {
				if r := Load(); r.XP != 1235 {
					t.Errorf("reload after save: xp %d, want 1235", r.XP)
				}
			}
		})
	}
}
