package intro

import (
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// previewModel hosts the intro full-screen for manual inspection.
// Keys after the intro finishes: r = replay full, s = replay short, q = quit.
type previewModel struct {
	m    *Model
	w, h int
	p    theme.Palette
}

func (pm *previewModel) Init() tea.Cmd { return pm.m.Init() }

func (pm *previewModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		pm.w, pm.h = msg.Width, msg.Height
		return pm, nil
	case tea.KeyPressMsg:
		if pm.m.Done() {
			switch msg.String() {
			case "q", "ctrl+c", "esc":
				return pm, tea.Quit
			case "r", "s":
				pm.m = New(pm.p, Options{Short: msg.String() == "s", Version: "0.4.0", Name: os.Getenv("USER"), Greeting: "Lv 4 · 7-day streak", Tracks: 13})
				return pm, pm.m.Init()
			}
			return pm, nil
		}
		if msg.String() == "ctrl+c" {
			return pm, tea.Quit
		}
	}
	return pm, pm.m.Update(msg)
}

func (pm *previewModel) View() tea.View {
	s := ""
	if pm.w > 0 && pm.h > 0 {
		s = pm.m.View(pm.w, pm.h)
	}
	v := tea.NewView(s)
	v.AltScreen = true
	return v
}

// FXPREVIEW=1 (or "short") runs the intro interactively. Build with
// `go test -c -o <scratch>/introprev ./internal/intro` and run the binary
// with -test.run TestPreview inside a real terminal.
func TestPreview(t *testing.T) {
	mode := os.Getenv("FXPREVIEW")
	if mode == "" {
		t.Skip()
	}
	p := theme.Load()
	m := New(p, Options{Short: mode == "short", Version: "0.4.0", Name: os.Getenv("USER"), Greeting: "Lv 4 · 7-day streak", Tracks: 13})
	if _, err := tea.NewProgram(&previewModel{m: m, p: p}).Run(); err != nil {
		t.Fatal(err)
	}
}
