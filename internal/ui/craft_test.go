package ui

import (
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/progress"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

func TestFitText(t *testing.T) {
	cases := []struct {
		name string
		in   string
		w    int
		want string
	}{
		{
			name: "whole sentence >=60pct",
			in:   "Opinionated defaults, plain text, full sovereignty. Let's get to work.",
			w:    56,
			want: "Opinionated defaults, plain text, full sovereignty.",
		},
		{
			name: "first sentence word cut at 35",
			in:   "Opinionated defaults, plain text, full sovereignty.",
			w:    35,
			want: "Opinionated defaults, plain text…",
		},
		{
			name: "two sentences word cut at 35",
			in:   "Opinionated defaults, plain text, full sovereignty. Let's get to work.",
			w:    35,
			want: "Opinionated defaults, plain text…",
		},
		{
			name: "menu desc word cut at 41",
			in:   "Pick up your path, restart, or browse all tracks",
			w:    41,
			want: "Pick up your path, restart, or browse…",
		},
		{
			name: "short sentence under 60pct falls back to word cut",
			in:   "Glad you're here. A computer should be malleable, not a sealed box.",
			w:    50,
			want: "Glad you're here. A computer should be…",
		},
		{
			name: "double dot never ends sentence or leaks",
			in:   "Change directory. No argument or ~ goes home, .. goes up one level.",
			w:    48,
			want: "Change directory. No argument or ~ goes home…",
		},
		{
			name: "e.g. not treated as sentence end",
			in:   "Search files, e.g. logs or config files in the system.",
			w:    26,
			want: "Search files, e.g. logs…",
		},
		{
			name: "i.e. not treated as sentence end",
			in:   "Use the root, i.e. top directory of the tree.",
			w:    26,
			want: "Use the root, i.e. top…",
		},
		{
			name: "etc. not treated as sentence end",
			in:   "Edit configs, etc. in your home folder.",
			w:    26,
			want: "Edit configs, etc. in…",
		},
		{
			name: "vs. not treated as sentence end",
			in:   "Compare hard vs. soft links in practice.",
			w:    24,
			want: "Compare hard vs. soft…",
		},
		{
			name: "glob question mark not sentence end",
			in:   "Match file names with a glob (* ? []); -iname ignores case.",
			w:    44,
			want: "Match file names with a glob (* ? [])…",
		},
		{
			name: "exact fit untouched",
			in:   "Short sentence.",
			w:    20,
			want: "Short sentence.",
		},
		{
			name: "whitespace collapsed",
			in:   "  Hello\n\tworld.   Next line.  ",
			w:    40,
			want: "Hello world. Next line.",
		},
		{
			name: "width zero",
			in:   "Hello world.",
			w:    0,
			want: "",
		},
		{
			name: "width one",
			in:   "Hello world.",
			w:    1,
			want: "…",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := fitText(tc.in, tc.w)
			if got != tc.want {
				t.Errorf("fitText(%q, %d) = %q, want %q", tc.in, tc.w, got, tc.want)
			}
			if tc.w > 0 && lipgloss.Width(got) > tc.w {
				t.Errorf("fitText(%q, %d) width %d > %d: %q", tc.in, tc.w, lipgloss.Width(got), tc.w, got)
			}
		})
	}

	// Sweep all curriculum command descriptions at widths 24..60: never end in
	// " …", ",…", ";…", ":…", "(…", or "..", and never exceed w.
	cur := curriculum(t)
	badSuffixes := []string{" …", ",…", ";…", ":…", "(…", ".."}
	for _, cmd := range cur.AllCmds() {
		for _, w := range []int{24, 30, 36, 42, 48, 56, 60} {
			got := fitText(cmd.Desc, w)
			if lipgloss.Width(got) > w {
				t.Fatalf("cmd %q w=%d: width %d > %d (%q)", cmd.Name, w, lipgloss.Width(got), w, got)
			}
			for _, bad := range badSuffixes {
				if strings.HasSuffix(got, bad) {
					t.Errorf("cmd %q w=%d: bad suffix %q in %q (from %q)", cmd.Name, w, bad, got, cmd.Desc)
				}
			}
		}
	}
}

func TestBoxRowUnderline(t *testing.T) {
	s := newStyles(theme.Load())

	for _, w := range []int{58, 80} {
		rows := []boxRow{
			{text: "  Briefing  Commands  Steps  Keys"},
			{div: true, under: [2]int{12, 22}},
			{text: "Body line"},
		}
		lines := s.box(w, s.title.Render("Guide"), s.faint.Render("esc back"), rows, "", s.accent)
		if len(lines) != 5 {
			t.Fatalf("w=%d: got %d box lines, want 5", w, len(lines))
		}
		div := lines[2]
		if gotW := lipgloss.Width(div); gotW != w {
			t.Fatalf("w=%d: divider width = %d, want %d (plain=%q)", w, gotW, w, xansi.Strip(div))
		}
		plain := []rune(xansi.Strip(div))
		if len(plain) != w {
			t.Fatalf("w=%d: plain rune len = %d, want %d (%q)", w, len(plain), w, string(plain))
		}
		if plain[0] != '├' || plain[w-1] != '┤' {
			t.Errorf("w=%d: corners = (%q, %q), want ('├', '┤')", w, plain[0], plain[w-1])
		}
		heavy := 0
		for col := 1; col < w-1; col++ {
			want := '─'
			if col >= 12 && col < 22 {
				want = '━'
				heavy++
			}
			if plain[col] != want {
				t.Errorf("w=%d col=%d: got %q, want %q (line=%q)", w, col, plain[col], want, string(plain))
			}
		}
		if heavy != 10 {
			t.Errorf("w=%d: heavy cell count = %d, want 10", w, heavy)
		}
	}

	// Clamping out-of-range bounds preserves corners and exact width.
	clamped := s.box(40, "", "", []boxRow{
		{div: true, under: [2]int{0, 60}},
		{div: true, under: [2]int{50, 60}},
		{div: true, text: s.faint.Render("label"), under: [2]int{2, 12}},
	}, "", s.accent)
	for i, line := range clamped {
		if gotW := lipgloss.Width(line); gotW != 40 {
			t.Errorf("clamped line %d width = %d, want 40", i, gotW)
		}
	}
	c0 := []rune(xansi.Strip(clamped[1]))
	if c0[0] != '├' || c0[39] != '┤' || c0[1] != '━' || c0[38] != '━' {
		t.Errorf("full clamp unexpected: %q", string(c0))
	}
	c1 := xansi.Strip(clamped[2])
	if strings.Contains(c1, "━") {
		t.Errorf("past-end underline should draw no heavy cells: %q", c1)
	}
	c2 := xansi.Strip(clamped[3])
	if !strings.Contains(c2, "label") || strings.Count(c2, "━") != 10 {
		t.Errorf("divider with label + underline unexpected: %q", c2)
	}
}

func TestCrumbKeepsLast(t *testing.T) {
	a := newApp(t, 60, 18, nil)

	// 1. Direct header calls at 60×18.
	guideHdr := xansi.Strip(a.header("󰉋 First Steps › Finding your way around › Guide", 60))
	if lipgloss.Width(guideHdr) != 60 {
		t.Errorf("guide header width = %d, want 60 (%q)", lipgloss.Width(guideHdr), guideHdr)
	}
	if !strings.Contains(guideHdr, "› Guide") || strings.Contains(guideHdr, "› G…") {
		t.Errorf("60×18 guide header must keep '› Guide' intact: %q", guideHdr)
	}

	reviewHdr := xansi.Strip(a.header("󰑓 review", 60))
	if lipgloss.Width(reviewHdr) != 60 {
		t.Errorf("review header width = %d, want 60 (%q)", lipgloss.Width(reviewHdr), reviewHdr)
	}
	if !strings.Contains(reviewHdr, "review") {
		t.Errorf("60×18 review header missing 'review': %q", reviewHdr)
	}
	// 2. Real Guide screens at 60×18 (both basics-01-navigate and longer basics-02-files).
	for _, id := range []string{"basics-01-navigate", "basics-02-files"} {
		l := a.cur.Lesson(id)
		if l == nil {
			t.Fatalf("missing lesson %s", id)
		}
		a.openLesson(l)
		a.Update(key("alt+g"))
		row0 := headerOf(a)
		if lipgloss.Width(row0) != 60 {
			t.Errorf("%s guide row0 width = %d, want 60 (%q)", id, lipgloss.Width(row0), row0)
		}
		if !strings.Contains(row0, "› Guide") || strings.Contains(row0, "› G…") {
			t.Errorf("%s 60×18 guide header cut '› Guide': %q", id, row0)
		}
		if id == "basics-02-files" && !strings.Contains(row0, "… › Making, copying, moving, deleting › Guide") {
			t.Errorf("%s 60×18 guide header should left-truncate track segment: %q", id, row0)
		}
	}

	// 3. Multi-segment left-truncation drops leading segments one at a time,
	// preserving the last segment; single segment falls back to fitText.
	longCrumb := a.sty.faint.Render("󰉋 First Steps › ") +
		a.sty.bold.Render("A Very Long Lesson Title That Exceeds Room Completely") +
		a.sty.faint.Render(" › Guide")
	gotLong := xansi.Strip(a.header(longCrumb, 60))
	if !strings.Contains(gotLong, "… › Guide") {
		t.Errorf("expected two leading segments collapsed to '… › Guide': %q", gotLong)
	}

	singleLong := xansi.Strip(a.header(a.sty.faint.Render("Opinionated defaults, plain text, full sovereignty. Let's get to work."), 60))
	if strings.Contains(singleLong, " …") || strings.Contains(singleLong, ",…") {
		t.Errorf("single-segment fallback produced bad ellipsis: %q", singleLong)
	}
	if !strings.Contains(singleLong, "…") {
		t.Errorf("single-segment overflow should be fitted: %q", singleLong)
	}
}

func TestMeterNeverHidesProgress(t *testing.T) {
	s := newStyles(theme.Load())
	for _, w := range []int{4, 8, 20} {
		cases := []struct {
			name      string
			frac      float64
			wantHeavy int
		}{
			{"zero", 0, 0},
			{"1/53", 1.0 / 53.0, 1},
			{"52/53", 52.0 / 53.0, w - 1},
			{"full", 1.0, w},
		}
		for _, tc := range cases {
			plain := xansi.Strip(s.meter(w, tc.frac, s.accent))
			heavy := strings.Count(plain, "━")
			rail := strings.Count(plain, "─")
			if heavy != tc.wantHeavy || rail != w-tc.wantHeavy || lipgloss.Width(plain) != w {
				t.Errorf("meter(%d, %s) = %q (heavy=%d rail=%d), want heavy=%d rail=%d",
					w, tc.name, plain, heavy, rail, tc.wantHeavy, w-tc.wantHeavy)
			}
		}
	}

	// Done screen at 1/53 lessons shows a non-empty 20-cell course bar.
	a := newApp(t, 120, 36, func(st *progress.State) {
		st.Finished["basics-01-navigate"] = "2026-01-01"
	})
	l := a.cur.Lesson("basics-01-navigate")
	if l == nil {
		t.Fatal("missing basics-01-navigate")
	}
	a.openLesson(l)
	a.ls.step = len(l.Steps) - 1
	a.ls.next(a)
	frame := xansi.Strip(a.render())
	wantCourse := "course 1/53  ━" + strings.Repeat("─", 19)
	if !strings.Contains(frame, wantCourse) {
		t.Errorf("Done screen at 1/53 missing %q:\n%s", wantCourse, frame)
	}
}

func TestDoneBannerTeesAndConfettiHalo(t *testing.T) {
	// 1. Done banner at 120×36 joins the Done card border with ├ / ┤ tees.
	a := newApp(t, 120, 36, func(st *progress.State) { st.Settings.Effects = true })
	l := a.cur.Tracks[0].Lessons[0]
	a.openLesson(l)
	a.ls.step = len(l.Steps) - 1
	a.ls.next(a)
	a.celebrate("lesson", "LESSON COMPLETE", l.Title)
	a.fx.items = nil // isolate banner from fireworks
	a.advance(time.Second)
	a.fx.items = nil
	comp := a.View().Content
	rows := strings.Split(xansi.Strip(comp), "\n")
	dr := a.ls.doneRect
	if dr[2] == 0 || dr[3] == 0 {
		t.Fatalf("empty doneRect: %v", dr)
	}
	teeRows := 0
	for y := dr[1] + 1; y < dr[1]+dr[3]-1; y++ {
		seg := xansi.Cut(rows[y], dr[0], dr[0]+dr[2])
		if strings.HasPrefix(seg, "╭") || strings.HasSuffix(seg, "╮") ||
			strings.HasPrefix(seg, "╰") || strings.HasSuffix(seg, "╯") {
			t.Errorf("120×36 Done row %d has rounded corners inside doneRect: %q", y, seg)
		}
		if strings.HasPrefix(seg, "├") && strings.HasSuffix(seg, "┤") {
			teeRows++
		}
	}
	if teeRows != 2 {
		t.Errorf("120×36 Done banner expected 2 tee rows (top & bottom), got %d (doneRect=%v):\n%s",
			teeRows, dr, strings.Join(rows, "\n"))
	}
	// Smaller terminal sizes: banner rows strictly inside doneRect use ├/┤,
	// while rows at/outside doneRect's top/bottom edges keep ╭/╮ and ╰/╯.
	for _, sz := range [][2]int{{70, 20}, {100, 30}} {
		as := newApp(t, sz[0], sz[1], func(st *progress.State) { st.Settings.Effects = true })
		as.openLesson(l)
		as.ls.step = len(l.Steps) - 1
		as.ls.next(as)
		as.celebrate("lesson", "LESSON COMPLETE", l.Title)
		as.fx.items = nil
		as.advance(time.Second)
		as.fx.items = nil
		srows := strings.Split(xansi.Strip(as.View().Content), "\n")
		sdr := as.ls.doneRect
		for y := 1; y < sz[1]-1; y++ {
			seg := xansi.Cut(srows[y], sdr[0], sdr[0]+sdr[2])
			inside := y > sdr[1] && y < sdr[1]+sdr[3]-1
			if !inside && strings.HasPrefix(seg, "├") {
				t.Errorf("%dx%d row %d outside doneRect %v drew dangling tee: %q", sz[0], sz[1], y, sdr, seg)
			}
		}
	}

	// 2. Step celebration applies a 1-cell side+bottom halo around cardRect and
	// spawns the below-card burst at cy+ch+1.
	a2 := newApp(t, 120, 36, func(st *progress.State) { st.Settings.Effects = true })
	a2.openLesson(l)
	settle(t, a2)
	a2.render()
	a2.ls.solve(a2)
	r := a2.ls.cardRect
	sawBelow := false
	for _, it := range a2.fx.items {
		if !it.sweep && it.x >= r[0] && it.x < r[0]+r[2] && it.y > r[1] {
			sawBelow = true
			if it.y != r[1]+r[3]+1 {
				t.Errorf("below-card burst y = %d, want %d (cy+ch+1)", it.y, r[1]+r[3]+1)
			}
		}
	}
	if !sawBelow {
		t.Errorf("120×36 step solve expected a below-card confetti burst (cardRect=%v)", r)
	}
	for step := 1; step <= 12; step++ {
		a2.advance(80 * time.Millisecond)
		compLines := strings.Split(xansi.Strip(a2.View().Content), "\n")
		saved := a2.fx.items
		a2.fx.items = nil
		baseLines := strings.Split(xansi.Strip(a2.View().Content), "\n")
		a2.fx.items = saved
		cr := a2.ls.cardRect
		for y := cr[1]; y < cr[1]+cr[3]; y++ {
			if cr[0]-1 >= 0 && xansi.Cut(compLines[y], cr[0]-1, cr[0]) != xansi.Cut(baseLines[y], cr[0]-1, cr[0]) {
				t.Fatalf("step %d row %d: left halo cell (%d) not cleared: %q vs %q",
					step, y, cr[0]-1, xansi.Cut(compLines[y], cr[0]-1, cr[0]), xansi.Cut(baseLines[y], cr[0]-1, cr[0]))
			}
			if cr[0]+cr[2] < 120 && xansi.Cut(compLines[y], cr[0]+cr[2], cr[0]+cr[2]+1) != xansi.Cut(baseLines[y], cr[0]+cr[2], cr[0]+cr[2]+1) {
				t.Fatalf("step %d row %d: right halo cell (%d) not cleared", step, y, cr[0]+cr[2])
			}
		}
		if botHalo := cr[1] + cr[3]; botHalo < 35 {
			x0, x1 := max(0, cr[0]-1), min(120, cr[0]+cr[2]+1)
			if xansi.Cut(compLines[botHalo], x0, x1) != xansi.Cut(baseLines[botHalo], x0, x1) {
				t.Fatalf("step %d row %d: bottom halo not cleared: %q", step, botHalo, xansi.Cut(compLines[botHalo], x0, x1))
			}
		}
	}
}

func TestGlamourCodeNoNBSP(t *testing.T) {
	s := newStyles(theme.Load())
	rendered := s.md(s.markdown(60), "Run `pwd` now.")
	plain := xansi.Strip(rendered)
	if strings.Contains(plain, "\u00a0") {
		t.Errorf("glamour inline code still has NBSP padding: %q", plain)
	}
	if !strings.Contains(plain, "Run pwd now.") {
		t.Errorf("glamour inline code unexpected text: %q", plain)
	}
}
