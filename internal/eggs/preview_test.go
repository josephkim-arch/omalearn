package eggs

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

// Preview harness: hosts eggs the way the lesson view's practice shell will.
//
//	go test -c -o $SCRATCH/eggprev ./internal/eggs
//	EGGPREVIEW='sl;hello;fortune' $SCRATCH/eggprev -test.run '^TestPreview$'
//
// Environment:
//   - EGGPREVIEW: lines to submit, separated by ";" (each one after the
//     previous egg finishes). Non-egg lines are echoed as "(would run)".
//   - EGGSEED: seed (default: time-based).
//   - EGGLAYOUT: "app" (default): the terminal panel sits where internal/ui
//     puts it for this window size (bottom when w<110, right otherwise) and
//     the Anim gets the panel interior; "full": the Anim gets the whole
//     window.
//   - EGGHOLD: keep running after the last egg (q quits); otherwise quit 4 s
//     after it.
//   - EGGLOG: file to append timing stats to (ticks, duration, ticks after
//     done).
//   - OMALEARN_THEME: picks the palette as in the app.
func TestPreview(t *testing.T) {
	spec := os.Getenv("EGGPREVIEW")
	if spec == "" {
		t.Skip("set EGGPREVIEW=<line>[;<line>...]")
	}
	seed := time.Now().UnixNano()
	if s, err := strconv.ParseInt(os.Getenv("EGGSEED"), 10, 64); err == nil {
		seed = s
	}
	m := &previewModel{
		p:     theme.Load(),
		queue: strings.Split(spec, ";"),
		seed:  seed,
		full:  os.Getenv("EGGLAYOUT") == "full",
		hold:  os.Getenv("EGGHOLD") != "",
	}
	if _, err := tea.NewProgram(m).Run(); err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("EGGLOG"); path != "" {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err == nil {
			m.stats = append(m.stats, fmt.Sprintf("stray ticks after anims ended: %d", m.foreignTick))
			for _, s := range m.stats {
				fmt.Fprintln(f, s)
			}
			f.Close()
		}
	}
}

type previewModel struct {
	p          theme.Palette
	queue      []string
	seed       int64
	full, hold bool
	w, h       int

	plain   []entry
	cur     *Egg
	curLine string

	// timing
	started     time.Time
	ticks       int
	foreignTick int
	stats       []string
	quitting    bool
}

// entry is one transcript item, re-rendered at the current width.
type entry struct {
	line string
	egg  *Egg
}

type nextMsg struct{}
type quitMsg struct{}

func (m *previewModel) Init() tea.Cmd {
	return func() tea.Msg { return nextMsg{} }
}

func (m *previewModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case quitMsg:
		return m, tea.Quit
	case nextMsg:
		return m, m.next()
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" || (m.cur == nil && msg.String() == "q") {
			return m, tea.Quit
		}
	}
	// Host recipe: while an Anim plays, every msg goes to it.
	if m.cur != nil && m.cur.Anim != nil && !m.cur.Anim.Done() {
		if _, ok := msg.(tickMsg); ok {
			m.ticks++
		}
		cmd := m.cur.Anim.Update(msg)
		if m.cur.Anim.Done() {
			if cmd != nil {
				m.stats = append(m.stats, m.cur.ID+": WARN cmd returned on the finishing update")
			}
			return m, m.finish()
		}
		return m, cmd
	}
	if _, ok := msg.(tickMsg); ok {
		m.foreignTick++
	}
	return m, nil
}

// next submits the next queued line.
func (m *previewModel) next() tea.Cmd {
	if len(m.queue) == 0 {
		if m.hold {
			return nil
		}
		return tea.Tick(4*time.Second, func(time.Time) tea.Msg { return quitMsg{} })
	}
	line := strings.TrimSpace(m.queue[0])
	m.queue = m.queue[1:]
	e, ok := Match(line, m.p, m.seed)
	if !ok {
		m.plain = append(m.plain, entry{line: line})
		return func() tea.Msg { return nextMsg{} }
	}
	m.cur, m.curLine = &e, line
	m.started, m.ticks = time.Now(), 0
	if e.Anim == nil {
		return m.finish()
	}
	return e.Anim.Init()
}

// finish prints the egg's static output into the transcript.
func (m *previewModel) finish() tea.Cmd {
	e := m.cur
	if e.Anim != nil {
		m.stats = append(m.stats, fmt.Sprintf("%s: %d ticks, %.2fs wall", e.ID, m.ticks, time.Since(m.started).Seconds()))
	}
	m.plain = append(m.plain, entry{line: m.curLine, egg: e})
	m.cur = nil
	return tea.Tick(400*time.Millisecond, func(time.Time) tea.Msg { return nextMsg{} })
}

// geometry mirrors internal/ui lessonView.layout: bodyH = h-3; panel on the
// right (w>=110, rw = w - w*11/20) or below (rh = bodyH - bodyH*11/20).
func (m *previewModel) geometry() (lw, lh, rw, rh int, wide bool) {
	bodyH := m.h - 3
	wide = m.w >= 110
	if wide {
		lw = m.w * 11 / 20
		return lw, bodyH, m.w - lw, bodyH, true
	}
	lh = bodyH * 11 / 20
	return m.w, lh, m.w, bodyH - lh, false
}

func (m *previewModel) View() tea.View {
	if m.w == 0 {
		return tea.NewView("")
	}
	var out string
	if m.full && m.cur != nil && m.cur.Anim != nil && !m.cur.Anim.Done() {
		out = m.cur.Anim.View(m.w, m.h)
	} else {
		out = m.appView()
	}
	v := tea.NewView(out)
	v.AltScreen = true
	return v
}

func (m *previewModel) appView() string {
	p := m.p
	acc := lipgloss.NewStyle().Foreground(col(p.Accent))
	faint := lipgloss.NewStyle().Foreground(col(p.Muted))
	lw, lh, rw, rh, wide := m.geometry()

	panel := func(title, body string, w, h int, st lipgloss.Style) []string {
		iw, ih := max(0, w-4), max(0, h-2)
		ls := strings.Split(body, "\n")
		top := "╭─ " + title + " "
		top = ansi.Truncate(top, max(0, w-1), "") + strings.Repeat("─", max(0, w-1-ansi.StringWidth(top))) + "╮"
		out := []string{st.Render(top)}
		for i := 0; i < ih; i++ {
			l := ""
			if i < len(ls) {
				l = ansi.Truncate(ls[i], iw, "")
			}
			out = append(out, st.Render("│")+" "+l+strings.Repeat(" ", max(0, iw-ansi.StringWidth(l)))+" "+st.Render("│"))
		}
		return append(out, st.Render("╰"+strings.Repeat("─", max(0, w-2))+"╯"))
	}

	lesson := faint.Render(strings.Repeat("lesson text · ", 40))
	left := panel("Lesson", ansi.Truncate(lesson, max(0, lw-4), ""), lw, lh, faint)

	iw := rw - 4
	var body string
	title := "Terminal · sandbox"
	if m.cur != nil && m.cur.Anim != nil && !m.cur.Anim.Done() {
		body = m.cur.Anim.View(iw, rh-2) // the Anim gets the whole interior
		title += " · " + m.cur.ID
	} else {
		tl := m.transcript(iw)
		th := max(1, rh-4)
		if len(tl) > th {
			tl = tl[len(tl)-th:]
		}
		for len(tl) < th {
			tl = append(tl, "")
		}
		tl = append(tl, faint.Render(strings.Repeat("─", max(0, iw))), acc.Bold(true).Render("~ $ ")+"█")
		body = strings.Join(tl, "\n")
	}
	right := panel(title, body, rw, rh, acc)

	var rows []string
	rows = append(rows, acc.Bold(true).Render(ansi.Truncate(" omalearn · egg preview", m.w, "")))
	if wide {
		for i := 0; i < max(len(left), len(right)); i++ {
			l, r := "", ""
			if i < len(left) {
				l = left[i]
			}
			if i < len(right) {
				r = right[i]
			}
			rows = append(rows, l+r)
		}
	} else {
		rows = append(rows, left...)
		rows = append(rows, right...)
	}
	for len(rows) < m.h {
		rows = append(rows, faint.Render(ansi.Truncate(" q quit · ctrl+c abort", m.w, "")))
	}
	return strings.Join(rows[:m.h], "\n")
}

// transcript renders the session like the practice shell: prompt + command,
// then the egg's Render block in the current palette (or wrapped Text in
// the note style).
func (m *previewModel) transcript(w int) []string {
	p := m.p
	acc := lipgloss.NewStyle().Foreground(col(p.Accent)).Bold(true)
	note := lipgloss.NewStyle().Foreground(col(p.Yellow))
	faint := lipgloss.NewStyle().Foreground(col(p.Muted))
	var out []string
	for _, e := range m.plain {
		out = append(out, acc.Render("~ $ ")+lipgloss.NewStyle().Bold(true).Render(e.line))
		var block string
		switch {
		case e.egg == nil:
			block = faint.Render("(not an egg: would run in the sandbox)")
		case e.egg.Render != nil:
			block = e.egg.Render(w, p)
		default:
			block = note.Render(ansi.Wrap(e.egg.Text, w, ""))
		}
		if e.egg != nil && e.egg.Run {
			out = append(out, faint.Render("(real command output here)"))
		}
		out = append(out, strings.Split(block, "\n")...)
	}
	return out
}
