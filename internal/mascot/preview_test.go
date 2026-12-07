package mascot

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// Preview harness for eyeballing DHH in a real terminal (e.g. tmux):
//
//	go test -c -o $SCRATCH/mascotprev ./internal/mascot
//	MASCOTPREVIEW=1 $SCRATCH/mascotprev -test.run '^TestPreview$'
//
// Environment:
//   - MASCOTPREVIEW=1: interactive: tab/left/right switch page, n re-seeds,
//     space pauses, q quits. Pages: moods (every Mood animated), say
//     (Say/Bubble at widths 20/30/44/60/full), lines (one Line per event),
//     tips (Tip in a bubble).
//   - MASCOTPREVIEW=print: print every mood's frames and a few Says, then
//     exit.
//   - MASCOTPAGE=0..3: start page; MASCOTSEED=n: start seed.
//   - OMALEARN_THEME: picks the palette as in the app.
func TestPreview(t *testing.T) {
	mode := os.Getenv("MASCOTPREVIEW")
	if mode == "" {
		t.Skip("set MASCOTPREVIEW=1 (interactive) or print")
	}
	p := theme.Load()
	if mode == "print" {
		printAll(p)
		return
	}
	m := &preview{p: p}
	m.page, _ = strconv.Atoi(os.Getenv("MASCOTPAGE"))
	m.seed, _ = strconv.ParseInt(os.Getenv("MASCOTSEED"), 10, 64)
	if _, err := tea.NewProgram(m).Run(); err != nil {
		t.Fatal(err)
	}
}

func printAll(p theme.Palette) {
	for _, m := range Moods {
		rows := make([]string, Height())
		for f := 0; f < Frames(m); f++ {
			for i, l := range strings.Split(Render(m, f, p), "\n") {
				rows[i] += l + "   "
			}
		}
		fmt.Println(m.String())
		fmt.Println(strings.Join(rows, "\n"))
	}
	for _, w := range []int{20, 30, 44, 60} {
		fmt.Printf("-- Say maxW=%d\n%s\n", w, Say(Wave, 0, Line("welcome", 3), w, p))
	}
}

var pages = []string{"moods", "say", "lines", "tips"}

type preview struct {
	p      theme.Palette
	w, h   int
	page   int
	seed   int64
	frame  int
	paused bool
}

type frameMsg struct{}

// 4 fps: the frame rate a host would animate DHH at.
func frameTick() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg { return frameMsg{} })
}

func (m *preview) Init() tea.Cmd { return frameTick() }

func (m *preview) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case frameMsg:
		if !m.paused {
			m.frame++
		}
		return m, frameTick()
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "tab", "right", "l":
			m.page = (m.page + 1) % len(pages)
		case "shift+tab", "left", "h":
			m.page = (m.page + len(pages) - 1) % len(pages)
		case "n":
			m.seed++
		case "space":
			m.paused = !m.paused
		}
	}
	return m, nil
}

func (m *preview) View() tea.View {
	if m.w == 0 {
		return tea.NewView("")
	}
	p := m.p
	acc := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Accent)).Bold(true)
	faint := lipgloss.NewStyle().Foreground(lipgloss.Color(p.Muted))
	var tabs []string
	for i, name := range pages {
		if i == m.page {
			tabs = append(tabs, acc.Render("["+name+"]"))
		} else {
			tabs = append(tabs, faint.Render(" "+name+" "))
		}
	}
	head := acc.Render("DHH preview ") + strings.Join(tabs, " ") + faint.Render(fmt.Sprintf("  seed %d frame %d", m.seed, m.frame))
	var body []string
	switch pages[m.page] {
	case "moods":
		body = m.moods()
	case "say":
		body = m.says()
	case "lines":
		body = m.lines()
	case "tips":
		body = m.tips()
	}
	out := append([]string{head, ""}, body...)
	foot := faint.Render("tab/←→ page · n reseed · space pause · q quit")
	for len(out) < m.h-1 {
		out = append(out, "")
	}
	out = append(out[:m.h-1], foot)
	for i, l := range out {
		out[i] = ansi.Truncate(l, m.w, "")
	}
	v := tea.NewView(strings.Join(out, "\n"))
	v.AltScreen = true
	return v
}

func (m *preview) moods() []string {
	cellW := Width() + 3
	cols := max(1, m.w/cellW)
	var out []string
	for i := 0; i < len(Moods); i += cols {
		rows := make([]string, Height()+1)
		for _, md := range Moods[i:min(i+cols, len(Moods))] {
			for j, l := range strings.Split(Render(md, m.frame, m.p), "\n") {
				rows[j] += l + "   "
			}
			label := fmt.Sprintf("%s %d/%d", md, m.frame%Frames(md), Frames(md))
			rows[Height()] += lipgloss.NewStyle().Foreground(lipgloss.Color(m.p.Muted)).Render(label) + strings.Repeat(" ", max(0, cellW-len(label)))
		}
		out = append(out, rows...)
		out = append(out, "")
	}
	return out
}

func (m *preview) says() []string {
	var out []string
	ev := Events[int(m.seed)%len(Events)]
	md := Moods[int(m.seed)%len(Moods)]
	for _, w := range []int{20, 30, 44, 60, m.w} {
		out = append(out, lipgloss.NewStyle().Foreground(lipgloss.Color(m.p.Muted)).Render(fmt.Sprintf("Say(%s, %q) maxW=%d", md, ev, w)))
		out = append(out, strings.Split(Say(md, m.frame, Line(ev, m.seed), w, m.p), "\n")...)
	}
	out = append(out, "Bubble maxW=24:")
	return append(out, strings.Split(Bubble(Line("idle", m.seed), 24, m.p), "\n")...)
}

func (m *preview) lines() []string {
	var out []string
	key := lipgloss.NewStyle().Foreground(lipgloss.Color(m.p.Accent)).Bold(true)
	txt := lipgloss.NewStyle().Foreground(lipgloss.Color(m.p.Foreground))
	for _, ev := range Events {
		out = append(out, key.Render(fmt.Sprintf("%-9s", ev))+" "+txt.Render(Line(ev, m.seed)))
	}
	return out
}

func (m *preview) tips() []string {
	out := strings.Split(Say(Think, m.frame, Tip(m.seed), min(m.w, 64), m.p), "\n")
	return append(out, "", fmt.Sprintf("tip %d of %d", int(m.seed%int64(len(Tips))), len(Tips)))
}
