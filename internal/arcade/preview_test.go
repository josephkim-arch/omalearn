package arcade

import (
	"os"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// previewModel hosts one game full-screen, the way the app will.
type previewModel struct {
	g    Game
	w, h int
}

func (m *previewModel) Init() tea.Cmd { return m.g.Init() }

func (m *previewModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if ws, ok := msg.(tea.WindowSizeMsg); ok {
		m.w, m.h = ws.Width, ws.Height
		return m, nil
	}
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "ctrl+c" {
		return m, tea.Quit
	}
	cmd := m.g.Update(msg)
	if m.g.Done() {
		return m, tea.Quit
	}
	return m, cmd
}

func (m *previewModel) View() tea.View {
	v := tea.NewView("")
	if m.w > 0 {
		v = tea.NewView(m.g.View(m.w, m.h))
	}
	v.AltScreen = true
	return v
}

// TestPreview runs a game interactively: ARCADEPREVIEW=<id> (needs a TTY;
// build with go test -c and run the binary in tmux).
func TestPreview(t *testing.T) {
	id := os.Getenv("ARCADEPREVIEW")
	if id == "" {
		t.Skip("set ARCADEPREVIEW=<game id>")
	}
	best := 0
	if os.Getenv("ARCADEBEST") != "" {
		best = 1
	}
	g := New(id, theme.Load(), realCmds(t), best, time.Now().UnixNano())
	if g == nil {
		t.Fatalf("unknown game %q", id)
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		t.Skip("no tty")
	}
	defer tty.Close()
	if _, err := tea.NewProgram(&previewModel{g: g}, tea.WithInput(tty), tea.WithOutput(tty)).Run(); err != nil {
		t.Fatal(err)
	}
	t.Logf("result: %+v", g.Result())
}
