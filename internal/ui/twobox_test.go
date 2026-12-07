package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
	"github.com/josephkim-arch/omalearn/v2/internal/sandbox"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

// cardLines is the lesson card's rows (both boxes and the gap), styled.
func cardLines(a *App) []string {
	rows := strings.Split(normalize(a.render(), a.w, a.h), "\n")
	r := a.ls.cardRect
	var out []string
	for y := r[1]; y < r[1]+r[3]; y++ {
		out = append(out, xansi.Cut(rows[y], r[0], r[0]+r[2]))
	}
	return out
}

// Every kind draws a heavy question box over a light answer box, with a blank
// row between them from 24 rows up and none below.
func TestTwoBoxGrammar(t *testing.T) {
	for _, sz := range [][2]int{{60, 18}, {80, 23}, {80, 24}, {120, 36}, {180, 50}} {
		for _, kind := range []string{"do", "quiz", "type", "explore"} {
			a := newApp(t, sz[0], sz[1], nil)
			l, i := findStep(t, kind)
			openStep(a, l, i)
			c := cardLines(a)
			name := fmt.Sprintf("%dx%d %s", sz[0], sz[1], kind)
			q, top := a.ls.qH, a.ls.cardQEnd
			gap := 0
			if sz[1] >= 24 {
				gap = 1
			}
			if top-q != gap {
				t.Errorf("%s: gap %d, want %d", name, top-q, gap)
			}
			ends := func(y int, l, r string) {
				t.Helper()
				if s := plain(c[y]); !strings.HasPrefix(s, l) || !strings.HasSuffix(s, r) {
					t.Errorf("%s: row %d = %q, want %s…%s", name, y, s, l, r)
				}
			}
			ends(0, "┏", "┓")
			for y := 1; y < q-1; y++ {
				ends(y, "┃", "┃")
			}
			ends(q-1, "┗", "┛")
			ends(top, "╭", "╮")
			ends(len(c)-1, "╰", "╯")
			if f := plain(strings.Join(c, "\n")); strings.ContainsAny(f, "┌┐└┘") {
				t.Errorf("%s: nested inset box:\n%s", name, f)
			}
		}
	}
}

// Until a step is solved its question box never changes by a cell, at any
// size, whatever the learner does; from 22 rows up (80 columns) it doesn't
// change on solving either, and nothing in the strip needs scrolling.
func TestQuestionBoxNeverMoves(t *testing.T) {
	for _, sz := range [][2]int{{60, 18}, {60, 20}, {80, 22}, {80, 24}, {120, 36}} {
		for _, tr := range curriculum(t).Tracks {
			for _, l := range tr.Lessons {
				for i := range l.Steps {
					a := newApp(t, sz[0], sz[1], func(s *progress.State) { s.Settings.Effects = false })
					openStep(a, l, i)
					q := func() string { c := cardLines(a); return strings.Join(c[:a.ls.cardQEnd], "\n") }
					base := q()
					check := func(state string) {
						t.Helper()
						if q() != base {
							t.Errorf("%dx%d %s step %d: question box changed: %s", sz[0], sz[1], l.ID, i+1, state)
						}
						if sz[1] >= 22 && a.ls.stripMax > 0 {
							t.Errorf("%dx%d %s step %d: strip scrolls: %s", sz[0], sz[1], l.ID, i+1, state)
						}
					}
					switch l.Steps[i].Kind {
					case "do":
						a.Update(runDoneMsg{res: sandbox.Result{Command: "ls", Output: strings.Repeat("line\n", 30)}})
						check("output")
						a.Update(runDoneMsg{res: sandbox.Result{Command: "lz", Code: 127, Output: "bash: lz: command not found\n"}})
					case "quiz":
						pickQuiz(a, false)
					case "type":
						answerType(a, "nope")
					}
					check("wrong")
					if graded(l.Steps[i].Kind) {
						a.Update(key("alt+h"))
						check("hint")
						a.Update(key("alt+a"))
						check("answer")
						if sz[1] >= 22 {
							a.ls.solve(a)
							check("solved")
						}
					}
				}
			}
		}
	}
}

// At 60×18 a long hint scrolls inside the strip instead of pushing the note
// out: pgdown brings every row of it into view.
func TestTightHintReachable(t *testing.T) {
	scrolled := 0
	for _, tr := range curriculum(t).Tracks {
		for _, l := range tr.Lessons {
			for i := range l.Steps {
				if k := l.Steps[i].Kind; k != "do" && k != "type" || strings.TrimSpace(l.Steps[i].Hint) == "" {
					continue
				}
				a := newApp(t, 60, 18, func(s *progress.State) { s.Settings.Effects = false })
				openStep(a, l, i)
				a.Update(key("alt+h"))
				seen := plain(a.render())
				if a.ls.stripMax > 0 {
					scrolled++
					if !strings.Contains(seen, "more · pgdn") {
						t.Errorf("%s step %d: no pgdn label:\n%s", l.ID, i+1, seen)
					}
				}
				for range a.ls.stripMax {
					a.Update(key("pgdown"))
					seen += plain(a.render())
				}
				hint, _ := a.ls.helpBlocks(a, cardW(60)-4)
				for _, h := range hint {
					if h = strings.TrimSpace(plain(h)); !strings.Contains(seen, h) {
						t.Errorf("%s step %d: hint row %q never shows", l.ID, i+1, h)
					}
				}
			}
		}
	}
	t.Logf("%d hints scroll at 60x18", scrolled)
}

// A run keeps the answer box's height: the strip's rows stay reserved while
// the next command runs.
func TestAnswerBoxHoldsHeight(t *testing.T) {
	a := newApp(t, 80, 24, nil)
	openStep(a, a.cur.Lesson("basics-01-navigate"), 0)
	a.Update(runDoneMsg{res: sandbox.Result{Command: "ls", Output: "notes\nprojects\n"}})
	a.render()
	h := a.ls.cardRect[3]
	a.ls.startRun(a, "ls")
	a.render()
	if a.ls.cardRect[3] < h {
		t.Errorf("answer box shrank while running: %d < %d", a.ls.cardRect[3], h)
	}
	a.ls.cancel()
}

// Both boxes' borders reach 3:1 in every state on every theme.
func TestTwoBoxBorderContrast(t *testing.T) {
	for name, f := range themeFiles(t) {
		t.Setenv("OMALEARN_THEME", f)
		p := theme.Load()
		s := newStyles(p)
		for i, c := range []string{hexColor(s.fg), hexColor(s.subtle), hexColor(s.accent), hexColor(s.green), hexColor(s.red), hexColor(s.cyan), hexColor(s.yellow)} {
			if x := theme.Contrast(c, p.Background); x < 2.995 {
				t.Errorf("%s colour %d: %.2f", name, i, x)
			}
		}
	}
}

// Review draws the same two boxes; grading never moves the question from 24
// rows up, and every choice can be reached at 60×18.
func TestReviewTwoBox(t *testing.T) {
	for _, sz := range [][2]int{{60, 18}, {80, 24}, {120, 36}} {
		for _, tr := range curriculum(t).Tracks {
			for _, l := range tr.Lessons {
				for i := range l.Steps {
					if !l.Steps[i].IsCard() {
						continue
					}
					cid := lesson.CardID(l, i)
					a := newApp(t, sz[0], sz[1], func(s *progress.State) {
						s.Settings.Effects = false
						s.Cards[cid] = &progress.Card{Box: 2, Due: "2000-01-01"}
					})
					a.openReview()
					fresh := plain(a.render())
					if !strings.Contains(fresh, "┏━ ") || strings.ContainsAny(fresh, "┌┐└┘") {
						t.Fatalf("%dx%d %s: not the two-box card:\n%s", sz[0], sz[1], cid, fresh)
					}
					q := a.rv.qH
					for k := range a.rv.step().Choices {
						a.rv.sel = k
						if !strings.Contains(plain(a.render()), fmt.Sprintf(" ›  %d  ", k+1)) {
							t.Errorf("%dx%d %s: choice %d not reachable", sz[0], sz[1], cid, k+1)
						}
					}
					a.rv.lastTyped = "zz"
					a.rv.grade(a, false)
					a.render()
					if sz[1] >= 24 && (a.rv.qH != q || a.rv.explainMax > 0) {
						t.Errorf("%dx%d %s: question moved (%d -> %d) or explanation scrolls (%d)", sz[0], sz[1], cid, q, a.rv.qH, a.rv.explainMax)
					}
				}
			}
		}
	}
}

func TestFitSayAndGist(t *testing.T) {
	for _, c := range [][2]string{
		{"Clean lap. Effortless.", "Clean lap. Effortless."},
		{"Review time. Short, sharp reps are how it sticks.", "Review time."},
		{"The modern terminal is a genuinely beautiful place to work.", ""},
	} {
		if got := fitSay(c[0], 30); got != c[1] {
			t.Errorf("fitSay(%q) = %q, want %q", c[0], got, c[1])
		}
	}
	for _, c := range [][2]string{
		{"Create directories; -p creates missing parents and ignores existing ones.", "Create directories"},
		{"Create empty files, or update the timestamp of existing ones.", "Create empty files, or update the timestamp of…"},
	} {
		if got := gist(c[0], 48); got != c[1] {
			t.Errorf("gist(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

// With no free margin, a toast on a fresh practice step keeps off the task,
// the input line and the button.
func TestToastKeepsOffInput(t *testing.T) {
	a := newApp(t, 60, 18, func(s *progress.State) { s.Settings.Effects = true })
	l, i := findStep(t, "do")
	openStep(a, l, i)
	settle(t, a)
	before := lines(plain(a.View().Content))
	a.toast("EASTER EGG", "*", "Toast Title Here", "a description", a.sty.yellow)
	a.advance(time.Second)
	after := lines(plain(a.View().Content))
	r, hit := a.ls.cardRect, 0
	in := inputRow(a, strings.Join(before, "\n"))
	for y := range after {
		if after[y] == before[y] {
			continue
		}
		hit++
		if y < r[1]+a.ls.cardTask || y == in || y >= r[1]+a.ls.cardBtn {
			t.Errorf("toast on row %d (task ends %d, input %d, button %d)", y, r[1]+a.ls.cardTask, in, r[1]+a.ls.cardBtn)
		}
	}
	if hit == 0 {
		t.Error("toast not drawn")
	}
}

// P1 #1: Tab completion list shows even when the practice shell is at its
// 2-row minimum, without moving the input row or changing card height.
func TestAuditCompsVisibleAtShellMin(t *testing.T) {
	sizes := [][2]int{{60, 18}, {60, 20}, {80, 18}, {80, 20}, {80, 24}}
	for _, tr := range curriculum(t).Tracks {
		for _, l := range tr.Lessons {
			for i, st := range l.Steps {
				if st.Kind != "do" {
					continue
				}
				for _, sz := range sizes {
					a := newApp(t, sz[0], sz[1], func(s *progress.State) { s.Settings.Effects = false })
					openStep(a, l, i)
					check := func(state string) {
						t.Helper()
						a.ls.comps = nil
						before := plain(a.render())
						hBefore := a.ls.cardRect[3]
						inBefore := inputRow(a, before)
						a.ls.comps = []string{"alpha_cand", "beta_cand"}
						after := plain(a.render())
						hAfter := a.ls.cardRect[3]
						inAfter := inputRow(a, after)
						if !strings.Contains(after, "alpha_cand") {
							t.Errorf("%dx%d %s step %d (%s): completion list hidden:\n%s", sz[0], sz[1], l.ID, i+1, state, after)
						}
						if hAfter != hBefore {
							t.Errorf("%dx%d %s step %d (%s): card height moved %d -> %d on comps", sz[0], sz[1], l.ID, i+1, state, hBefore, hAfter)
						}
						if inAfter != inBefore {
							t.Errorf("%dx%d %s step %d (%s): input row moved %d -> %d on comps", sz[0], sz[1], l.ID, i+1, state, inBefore, inAfter)
						}
					}
					check("fresh")
					a.Update(runDoneMsg{res: sandbox.Result{Command: "ls", Output: "a\nb\nc\n"}})
					check("neutral")
					a.Update(runDoneMsg{res: sandbox.Result{Command: "nope", Code: 127, Output: "not found\n"}})
					check("wrong")
					if strings.TrimSpace(st.Hint) != "" {
						a.Update(key("alt+h"))
						check("wrong+hint")
					}
					a.Update(key("alt+a"))
					check("hint+answer")
					a.ls.solve(a)
					check("solved")
				}
			}
		}
	}
}

// P2 #2: "One voice" never shrinks the card on drop, never leaves a status
// border without words/glyph, never cuts help cues mid-word, and keeps DHH's
// chip visible even when the button tucks.
func TestAuditOneVoiceInvariants(t *testing.T) {
	// Exact key-driven repro: 64×18, perms-03-users step 3, two wrong tries.
	a := newApp(t, 64, 18, func(s *progress.State) { s.Settings.Effects = false })
	l := a.cur.Lesson("perms-03-users")
	if l == nil {
		t.Fatal("missing lesson perms-03-users")
	}
	openStep(a, l, 2)
	answerType(a, "nope")
	f1 := a.render()
	h1 := a.ls.cardRect[3]
	answerType(a, "nope again")
	f2 := a.render()
	h2 := a.ls.cardRect[3]
	if h2 < h1 {
		t.Errorf("perms-03-users step 3 shrank %d -> %d:\n%s\n---\n%s", h1, h2, plain(f1), plain(f2))
	}
	if strings.Contains(plain(f2), "counts as a m…") {
		t.Errorf("help cue truncated mid-word:\n%s", plain(f2))
	}

	// Sweep tight sizes across graded steps: border color must match content,
	// chip must stay visible when Mascot is on, and no help cue ends in "…".
	hasChip := func(s string) bool {
		return strings.Contains(s, "[") && strings.Contains(s, "]")
	}
	borderColorHex := func(row string) string {
		// Extract the ANSI SGR foreground color of the first border rune (╭).
		idx := strings.Index(row, "╭")
		if idx <= 0 {
			return ""
		}
		pre := row[:idx]
		last := strings.LastIndex(pre, "\x1b[")
		if last < 0 {
			return ""
		}
		return pre[last:]
	}
	for _, sz := range [][2]int{{60, 18}, {64, 18}, {80, 18}} {
		for _, tr := range curriculum(t).Tracks {
			for _, les := range tr.Lessons {
				for i, st := range les.Steps {
					if !graded(st.Kind) {
						continue
					}
					app := newApp(t, sz[0], sz[1], func(s *progress.State) { s.Settings.Effects = false })
					openStep(app, les, i)
					redSeq := borderColorHex(app.sty.box(10, "", "", nil, "", app.sty.red)[0])
					yelSeq := borderColorHex(app.sty.box(10, "", "", nil, "", app.sty.yellow)[0])
					verify := func(tag string) {
						t.Helper()
						cl := cardLines(app)
						ansTop := cl[app.ls.cardQEnd]
						ansPlain := plain(strings.Join(cl[app.ls.cardQEnd:], "\n"))
						bc := borderColorHex(ansTop)
						if bc == redSeq && !strings.Contains(ansPlain, "✗") {
							t.Errorf("%dx%d %s step %d (%s): red border without ✗:\n%s", sz[0], sz[1], les.ID, i+1, tag, ansPlain)
						}
						if bc == yelSeq && !strings.Contains(ansPlain, "Stopped after") {
							t.Errorf("%dx%d %s step %d (%s): yellow border without timeout text:\n%s", sz[0], sz[1], les.ID, i+1, tag, ansPlain)
						}
						if !hasChip(ansPlain) {
							t.Errorf("%dx%d %s step %d (%s): DHH chip missing:\n%s", sz[0], sz[1], les.ID, i+1, tag, ansPlain)
						}
						btnRow := plain(cl[app.ls.cardBtn])
						if (strings.Contains(btnRow, "alt+a") || strings.Contains(btnRow, "alt+h")) && strings.Contains(btnRow, "…") {
							t.Errorf("%dx%d %s step %d (%s): help cue cut mid-word: %q", sz[0], sz[1], les.ID, i+1, tag, btnRow)
						}
					}
					switch st.Kind {
					case "do":
						app.Update(runDoneMsg{res: sandbox.Result{Command: "lz", Code: 127, Output: "not found\n"}})
					case "quiz":
						pickQuiz(app, false)
					case "type":
						answerType(app, "nope")
					}
					verify("wrong")
					hWrong := app.ls.cardRect[3]
					if strings.TrimSpace(st.Hint) != "" {
						app.Update(key("alt+h"))
						verify("wrong+hint")
						if app.ls.cardRect[3] < hWrong {
							t.Errorf("%dx%d %s step %d: shrank on hint %d -> %d", sz[0], sz[1], les.ID, i+1, hWrong, app.ls.cardRect[3])
						}
					}
					if st.Kind == "do" && strings.TrimSpace(st.Hint) != "" {
						app.ls.fb = fbTimeout
						app.ls.showHint = true
						verify("timeout+hint")
					}
					app.Update(key("alt+a"))
					verify("answer")
				}
			}
		}
	}
}

// P2 #3: When choices clip and the strip overflows without a divider, the
// "more choices" label is preserved instead of being overwritten by pgdn.
func TestAuditBottomBorderBothLabels(t *testing.T) {
	a := newApp(t, 60, 18, func(s *progress.State) { s.Settings.Effects = false })
	l := a.cur.Lesson("sedawk-03-awk")
	if l == nil {
		t.Fatal("missing lesson sedawk-03-awk")
	}
	openStep(a, l, 2)
	pickQuiz(a, false)
	pickQuiz(a, false)
	a.Update(key("alt+h"))
	a.Update(key("alt+a"))
	cl := cardLines(a)
	iw := a.ls.cardRect[2] - 4
	allChoices, _, _ := a.ls.choiceRows(a, iw, false)
	shownChoices := a.ls.cardRows[1] - a.ls.cardRows[0]
	ansPlain := plain(strings.Join(cl[a.ls.cardQEnd:], "\n"))
	bot := plain(cl[len(cl)-1])
	if shownChoices < len(allChoices) && !strings.Contains(ansPlain, "├──") {
		if !strings.Contains(bot, "more choices") {
			t.Errorf("choices clipped (%d/%d) without divider, but bottom border lost 'more choices': %q", shownChoices, len(allChoices), bot)
		}
	}

	// Direct fitCard check guaranteeing div==0, clipped choices, and strip overflow.
	s := a.sty
	f := s.fitCard(cardIn{
		title:  s.badge.Render("QUIZ"),
		task:   []string{s.text.Render("Pick one of the six choices below.")},
		aTitle: s.bold.Render("Pick the right answer"),
		col:    s.subtle,
		mids: []midAlt{{
			rows: []string{"1 one", "2 two", "3 three", "4 four", "5 five", "6 six"},
			keep: [2]int{0, 1},
		}},
		hint:   []string{"▎ Hint   line one", "▎        line two", "▎        line three", "▎        line four"},
		button: s.button("enter", "Check"),
	}, 58, 12, false, 0, 0)
	if f.stripMax <= 0 {
		t.Fatalf("expected strip overflow, got stripMax=%d", f.stripMax)
	}
	directBot := plain(f.rows[len(f.rows)-1])
	if !strings.Contains(directBot, "more choices") || !strings.Contains(directBot, "pgdn") {
		t.Errorf("bottom border should preserve both labels when they fit, got %q", directBot)
	}
}

// P2 #4: Every open explore step shows DHH's chip when Mascot is enabled.
func TestAuditExploreShowsChip(t *testing.T) {
	for _, sz := range [][2]int{{60, 18}, {80, 24}, {120, 36}} {
		for _, tr := range curriculum(t).Tracks {
			for _, l := range tr.Lessons {
				for i, st := range l.Steps {
					if st.Kind != "explore" {
						continue
					}
					a := newApp(t, sz[0], sz[1], func(s *progress.State) { s.Settings.Effects = false })
					openStep(a, l, i)
					ans := plain(strings.Join(cardLines(a)[a.ls.cardQEnd:], "\n"))
					if !strings.Contains(ans, "[") || !strings.Contains(ans, "]") {
						t.Errorf("%dx%d %s step %d: open explore missing DHH chip:\n%s", sz[0], sz[1], l.ID, i+1, ans)
					}
				}
			}
		}
	}
}

// P2 #5: Ctrl+R footer matches the button when there is no match (empty history
// or failed query) and when there is a match.
func TestAuditReverseSearchFooterMatchesButton(t *testing.T) {
	a := newApp(t, 80, 24, func(s *progress.State) { s.Settings.Effects = false })
	l, i := findStep(t, "do")
	openStep(a, l, i)
	a.shellHist = nil
	a.Update(key("ctrl+r"))
	foot := footerOf(a)
	if strings.Contains(foot, "enter run") || strings.Contains(foot, "ctrl+r older") {
		t.Errorf("empty-history Ctrl+R footer disagrees with Cancel button: %q", foot)
	}
	if !strings.Contains(foot, "enter cancel") {
		t.Errorf("empty-history Ctrl+R footer missing 'enter cancel': %q", foot)
	}
	a.Update(key("ctrl+g"))

	a.shellHist = []string{"ls -la"}
	a.Update(key("ctrl+r"))
	typeText(a, "zzzz")
	footFail := footerOf(a)
	if strings.Contains(footFail, "enter run") || strings.Contains(footFail, "ctrl+r older") {
		t.Errorf("failed-search Ctrl+R footer disagrees with Cancel button: %q", footFail)
	}
	if !strings.Contains(footFail, "enter cancel") {
		t.Errorf("failed-search Ctrl+R footer missing 'enter cancel': %q", footFail)
	}
	a.Update(key("ctrl+g"))

	a.Update(key("ctrl+r"))
	typeText(a, "ls")
	footMatch := footerOf(a)
	if !strings.Contains(footMatch, "ctrl+r older") || !strings.Contains(footMatch, "enter run") {
		t.Errorf("matched Ctrl+R footer missing older/run: %q", footMatch)
	}
}

// P2 #6: cutLines preserves ANSI styling on the kept prefix and styles "…".
func TestAuditCutLinesPreservesStyle(t *testing.T) {
	p := theme.Load()
	s := newStyles(p)
	in := []string{
		s.text.Render("First line stays."),
		s.text.Render("Run ") + s.code.Render(" chmod +x script.sh ") + s.text.Render(" to make it executable"),
		s.text.Render("Third line dropped."),
	}
	got := s.cutLines(in, 2, 40)
	if len(got) != 2 {
		t.Fatalf("len(cutLines) = %d, want 2", len(got))
	}
	if !strings.Contains(got[1], "\x1b[") {
		t.Errorf("cutLines stripped all ANSI styling: %q", got[1])
	}
	if !strings.HasSuffix(plain(got[1]), "…") {
		t.Errorf("cutLines missing ellipsis: %q", plain(got[1]))
	}
	// Styled ellipsis should not leave unstyled default-foreground characters.
	if strings.HasSuffix(got[1], "\x1b[m…") {
		t.Errorf("cutLines left ellipsis unstyled: %q", got[1])
	}
}

// P2 #7: Main Menu selection highlight spans the full inner width even on
// entries with no right-hand metadata (such as Quit).
func TestAuditMainMenuQuitFullRowHighlight(t *testing.T) {
	for _, sz := range [][2]int{{60, 18}, {80, 24}} {
		a := newApp(t, sz[0], sz[1], func(s *progress.State) { s.Settings.Effects = false })
		items := a.mainMenuItems()
		quitIdx := -1
		for i, id := range items {
			if id == mmQuit {
				quitIdx = i
				break
			}
		}
		if quitIdx < 0 {
			t.Fatalf("%dx%d: Quit menu item not found", sz[0], sz[1])
		}
		// Render menu directly via mainMenuBox to inspect the exact Quit row.
		cw := min(76, sz[0]-4)
		iw := cw - 4
		box := a.mainMenuBox(cw, items, quitIdx, 0, false)
		quitRow := ""
		for _, r := range box {
			if strings.Contains(plain(r), "▸ Quit") {
				quitRow = r
				break
			}
		}
		if quitRow == "" {
			t.Fatalf("%dx%d: Quit row not found", sz[0], sz[1])
		}
		// Strip left border+gutter ("│▌") and right border (" │"), then verify the
		// trailing spaces carry background styling (not plain unstyled spaces).
		inner := xansi.Cut(quitRow, 2, 2+iw)
		if strings.HasSuffix(inner, "    ") && !strings.Contains(inner[len(inner)-12:], "\x1b[") {
			t.Errorf("%dx%d Quit row highlight does not span inner width (%d): %q", sz[0], sz[1], iw, inner)
		}
	}
}

// P2 #8: Synthetic read steps have a clean answer-box title (no 2-cell border
// hole) and let ↑↓ scroll the body while pgup/pgdn scroll the explanation.
func TestAuditReadStepTitleAndScroll(t *testing.T) {
	longBody := strings.Repeat("This is a line of reading material that wraps cleanly across narrow widths. ", 14)
	longExpl := strings.Repeat("Takeaway detail explaining the concept in depth for scrolling checks. ", 8)
	l := &lesson.Lesson{
		ID:    "test-read",
		Title: "Synthetic Read",
		Track: &lesson.Track{ID: "t", Title: "Track", Icon: "󰉋"},
		Steps: []lesson.Step{{
			Kind:    "read",
			Prompt:  longBody,
			Explain: longExpl,
		}},
	}
	for _, sz := range [][2]int{{60, 18}, {80, 24}} {
		a := newApp(t, sz[0], sz[1], func(s *progress.State) { s.Settings.Effects = false })
		a.openLesson(l)
		cl := cardLines(a)
		ansTop := plain(cl[a.ls.cardQEnd])
		if strings.Contains(ansTop, "╭─  ─") {
			t.Errorf("%dx%d open read step has 2-cell border hole: %q", sz[0], sz[1], ansTop)
		}
		// Solve (Got it) so both body and explanation are present.
		a.Update(key("enter"))
		cl = cardLines(a)
		ansTop = plain(cl[a.ls.cardQEnd])
		if strings.Contains(ansTop, "╭─  ─") {
			t.Errorf("%dx%d solved read step has 2-cell border hole: %q", sz[0], sz[1], ansTop)
		}
		if sz[0] == 60 && sz[1] == 18 {
			if a.ls.bodyMax <= 0 || a.ls.stripMax <= 0 {
				t.Fatalf("expected both bodyMax (%d) and stripMax (%d) > 0 at 60x18", a.ls.bodyMax, a.ls.stripMax)
			}
			a.Update(key("down"))
			if a.ls.bodyOff != 1 {
				t.Errorf("↓ on solved read step moved bodyOff=%d (stripOff=%d), want bodyOff=1", a.ls.bodyOff, a.ls.stripOff)
			}
			a.Update(key("pgdown"))
			if a.ls.stripOff <= 0 {
				t.Errorf("pgdn on solved read step moved stripOff=%d, want > 0", a.ls.stripOff)
			}
		}
	}
}

const shellKeysRow = "tab complete · ↑↓ history · ctrl+r search · ctrl+l clear"

// shellStates opens the first practice step and calls check in every state a
// learner can bring it to.
func shellStates(t *testing.T, a *App, check func(state string)) {
	t.Helper()
	openStep(a, a.cur.Lesson("basics-01-navigate"), 0)
	check("fresh")
	a.ls.busy, a.ls.busyLabel = true, "preparing sandbox"
	check("preparing")
	a.ls.busy = false
	a.Update(runDoneMsg{res: sandbox.Result{Command: "lz", Code: 127, Output: "bash: lz: command not found\n"}})
	check("wrong")
	a.Update(key("alt+h"))
	check("hint")
	a.ls.startRun(a, "ls")
	check("running")
	a.ls.cancel()
	a.Update(runDoneMsg{res: sandbox.Result{Command: "ls", Output: strings.Repeat("line\n", 130)}})
	check("long output")
	a.Update(key("alt+a"))
	check("answer")
	a.ls.solve(a)
	check("solved")
}

// The shell's title is PRACTICE SHELL, centred, and no label moves it: the
// spinner and the scrollback count shorten instead.
func TestPracticeShellTitle(t *testing.T) {
	for _, sz := range [][2]int{{60, 18}, {61, 18}, {64, 20}, {79, 24}, {80, 24}, {120, 36}} {
		a := newApp(t, sz[0], sz[1], func(s *progress.State) { s.Settings.Effects = false })
		shellStates(t, a, func(state string) {
			t.Helper()
			name := fmt.Sprintf("%dx%d %s", sz[0], sz[1], state)
			frame := plain(a.render())
			top := plain(cardLines(a)[a.ls.cardQEnd])
			before, after, ok := strings.Cut(top, " PRACTICE SHELL ")
			l, r := xansi.StringWidth(before), xansi.StringWidth(after)
			if !ok || strings.Trim(before, "╭─") != "" || r-l < 0 || r-l > 1 {
				t.Errorf("%s: title not centred (%d left, %d right): %q", name, l, r, top)
			}
			want := map[string]string{"preparing": "⠋ preparing", "running": "⠋ running", "long output": " more"}[state]
			if !strings.Contains(after, want) || !strings.HasPrefix(after, "─") || !strings.HasSuffix(after, "─╮") {
				t.Errorf("%s: label %q missing or touching: %q", name, want, top)
			}
			if strings.Contains(strings.ToLower(frame), "safe sandbox") {
				t.Errorf("%s: says safe sandbox:\n%s", name, frame)
			}
		})
	}
}

// The shell's keys sit right above the footer, under the card, in every state
// of a practice step. Only the Guide, an easter egg and a reverse search, with
// their own keys in the footer, take them away, and none of them moves the
// card by doing so.
func TestShellKeysAlwaysVisible(t *testing.T) {
	for _, sz := range [][2]int{{60, 18}, {80, 22}, {80, 24}, {120, 36}, {180, 50}} {
		a := newApp(t, sz[0], sz[1], func(s *progress.State) { s.Settings.Effects = false })
		row := func() string { return strings.TrimSpace(lines(plain(normalize(a.render(), a.w, a.h)))[a.ls.footY-1]) }
		shellStates(t, a, func(state string) {
			t.Helper()
			name := fmt.Sprintf("%dx%d %s", sz[0], sz[1], state)
			if got := row(); got != shellKeysRow {
				t.Errorf("%s: row above the footer = %q", name, got)
			}
			if r := a.ls.cardRect; r[1]+r[3] > a.ls.footY-1 {
				t.Errorf("%s: card %v reaches the shell keys", name, r)
			}
			if in := plain(strings.Join(cardLines(a), "\n")); strings.Contains(in, "ctrl+l") {
				t.Errorf("%s: shell keys inside the card:\n%s", name, in)
			}
			if f := footerOf(a); strings.Contains(f, "tab complete") {
				t.Errorf("%s: footer repeats tab: %q", name, f)
			}
		})
		rect := a.ls.cardRect
		a.Update(key("ctrl+r"))
		if got := row(); got != "" || a.ls.cardRect != rect {
			t.Errorf("%dx%d ctrl+r: row %q, card %v -> %v", sz[0], sz[1], got, rect, a.ls.cardRect)
		}
		a.Update(key("ctrl+g"))
		a.Update(key("alt+g"))
		if f := plain(a.render()); strings.Contains(f, shellKeysRow) {
			t.Errorf("%dx%d: shell keys under the Guide:\n%s", sz[0], sz[1], f)
		}
		a.Update(key("alt+g"))
		a.st.Settings.Effects = true
		typeText(a, "sl")
		a.Update(key("enter"))
		if got := row(); a.ls.egg == nil || got != "" {
			t.Errorf("%dx%d easter egg (%v): row %q", sz[0], sz[1], a.ls.egg != nil, got)
		}
		a.Update(key("x"))
		if got := row(); got != shellKeysRow {
			t.Errorf("%dx%d after the easter egg: row %q", sz[0], sz[1], got)
		}
		l, i := findStep(t, "quiz")
		openStep(a, l, i)
		if f := plain(a.render()); strings.Contains(f, "ctrl+l") {
			t.Errorf("%dx%d: shell keys on a quiz:\n%s", sz[0], sz[1], f)
		}
	}
}

// Neither confetti nor a toast ever draws on the shell keys.
func TestShellKeysKeptClear(t *testing.T) {
	for _, sz := range [][2]int{{60, 18}, {80, 24}, {100, 30}, {120, 36}, {120, 40}, {180, 50}} {
		a := newApp(t, sz[0], sz[1], func(s *progress.State) { s.Settings.Effects = true })
		openStep(a, a.cur.Lesson("basics-01-navigate"), 0)
		settle(t, a)
		a.View()
		a.toast("EASTER EGG", "*", "Toast Title Here", "a description", a.sty.yellow)
		for i := range 40 {
			if i == 12 {
				a.ls.solve(a)
			}
			a.advance(50 * time.Millisecond)
			if got := strings.TrimSpace(xansi.Cut(lines(plain(a.View().Content))[a.ls.footY-1], a.fx.foot[0], a.fx.foot[0]+a.fx.foot[2])); got != shellKeysRow {
				t.Fatalf("%dx%d frame %d: shell keys row = %q", sz[0], sz[1], i, got)
			}
		}
	}
}

// answerGaps is the answer box's rows below the input line, "" for a blank row
// and "─" for the divider.
func answerGaps(a *App) []string {
	c := cardLines(a)
	var out []string
	for _, l := range c[a.ls.cardRows[2] : len(c)-1] {
		l = plain(l)
		if strings.HasPrefix(l, "├") {
			out = append(out, "─")
			continue
		}
		f := strings.Fields(strings.Trim(l, "│ "))
		if len(f) == 0 {
			out = append(out, "")
		} else {
			out = append(out, f[0])
		}
	}
	return out
}

// From 24 rows up the shell, the hint and the button have room, and the input
// line stays put through a wrong try and its hint; at 60×18 all of that is
// gone before anything else is.
func TestRoomyAnswerBox(t *testing.T) {
	for _, c := range []struct {
		w, h, rest  int
		fresh, hint string
	}{
		{60, 18, 2, "─|[◕‿◕]", "▌|▎|alt+a"},
		{80, 24, 3, "|─||[◕‿◕]|", "|─|▌||▎||alt+a"},
		{120, 36, 5, "|─||[◕‿◕]|", "|─||▌||▎||alt+a|"},
	} {
		a := newApp(t, c.w, c.h, func(s *progress.State) { s.Settings.Effects = false })
		openStep(a, a.cur.Lesson("basics-01-navigate"), 0)
		in := inputRow(a, plain(a.render()))
		if got := strings.Join(answerGaps(a), "|"); got != c.fresh || a.ls.shellVis != c.rest {
			t.Errorf("%dx%d fresh: %q with %d shell rows, want %q with %d", c.w, c.h, got, a.ls.shellVis, c.fresh, c.rest)
		}
		a.Update(runDoneMsg{res: sandbox.Result{Command: "lz", Code: 127, Output: "bash: lz: command not found\n"}})
		try := cardLines(a)
		a.Update(key("alt+h"))
		f := plain(a.render())
		if airy(c.h) { // the hint opens below what is already on screen
			for y, l := range cardLines(a) {
				if y > a.ls.cardQEnd && strings.Contains(plain(l), "did you mean") {
					break
				}
				if plain(l) != plain(try[y]) {
					t.Errorf("%dx%d: the hint changed card row %d: %q -> %q", c.w, c.h, y, plain(try[y]), plain(l))
				}
			}
		}
		if got := strings.Join(answerGaps(a), "|"); got != c.hint {
			t.Errorf("%dx%d wrong+hint: %q, want %q\n%s", c.w, c.h, got, c.hint, f)
		}
		if !strings.Contains(f, "$ lz") {
			t.Errorf("%dx%d wrong+hint: the last command is cut off\n%s", c.w, c.h, f)
		}
		if airy(c.h) && inputRow(a, f) != in {
			t.Errorf("%dx%d: input line moved %d -> %d", c.w, c.h, in, inputRow(a, f))
		}
		// The next run keeps the hint where it is in the strip.
		hintAt := func() int {
			for y, l := range cardLines(a) {
				if strings.Contains(plain(l), "▎ Hint") {
					return y - a.ls.cardRows[2]
				}
			}
			return -1
		}
		if !airy(c.h) {
			continue
		}
		div := strings.Count(strings.SplitN(c.hint, "─", 2)[0], "|")
		was := hintAt() - div
		a.ls.startRun(a, "ls")
		a.render()
		div = strings.Count(strings.SplitN(strings.Join(answerGaps(a), "|"), "─", 2)[0], "|")
		if now := hintAt() - div; now != was {
			t.Errorf("%dx%d: hint moved in the strip on a run: %d -> %d", c.w, c.h, was, now)
		}
		a.ls.cancel()
	}
}

// Squeezed row by row, the card gives up every blank row before the divider,
// the button's own row or a word of help.
func TestBlankRowsGoFirst(t *testing.T) {
	s := newStyles(theme.Load())
	sawAir, sawTight := false, false
	for maxH := 30; maxH >= 10; maxH-- {
		f := s.fitCard(cardIn{
			title: "T", task: []string{"task"}, aTitle: "PRACTICE SHELL", aMid: true, col: s.subtle,
			flex: func(h int) []string { return slices.Repeat([]string{"out"}, h) }, flexMin: 2, flexNeed: 4, flexWant: 6,
			fb: []string{"▌ wrong"}, hint: []string{"▎ hint 1", "▎ hint 2"}, ans: []string{"▎ answer"},
			button: s.button("enter", "Run"),
		}, 60, maxH, true, 0, 0)
		if len(f.rows) > maxH {
			t.Fatalf("maxH %d: %d rows", maxH, len(f.rows))
		}
		body := plain(strings.Join(f.rows[f.qEnd:], "\n"))
		blank := 0
		for _, l := range lines(body) {
			if strings.Trim(l, "│ ") == "" {
				blank++
			}
		}
		whole := strings.Contains(body, "├") && !strings.Contains(body, "pgdn") && !strings.Contains(lines(body)[f.btn-f.qEnd], "▎")
		for _, w := range []string{"wrong", "hint 1", "hint 2", "answer"} {
			whole = whole && strings.Contains(body, w)
		}
		sawAir, sawTight = sawAir || blank >= 6, sawTight || !whole
		if blank > 0 && !whole {
			t.Errorf("maxH %d: %d blank rows while content is squeezed:\n%s", maxH, blank, body)
		}
	}
	if !sawAir || !sawTight {
		t.Errorf("sweep never saw both ends: air %v, tight %v", sawAir, sawTight)
	}
}
