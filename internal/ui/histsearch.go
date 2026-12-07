package ui

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/sound"
)

const shellHistCap = 200

// addShellHist appends line to the session practice-shell history, deduplicating
// consecutive identical entries and capping at shellHistCap.
func (a *App) addShellHist(line string) {
	if line == "" {
		return
	}
	if len(a.shellHist) > 0 && a.shellHist[len(a.shellHist)-1] == line {
		return
	}
	a.shellHist = append(a.shellHist, line)
	if len(a.shellHist) > shellHistCap {
		a.shellHist = append([]string(nil), a.shellHist[len(a.shellHist)-shellHistCap:]...)
	}
}

// histSearch returns the greatest index i <= from where hist[i] contains q
// (case-sensitive) and does not equal skip, or -1 if none matches.
func histSearch(hist []string, q string, from int, skip string) int {
	if q == "" || len(hist) == 0 || from < 0 {
		return -1
	}
	if from >= len(hist) {
		from = len(hist) - 1
	}
	for i := from; i >= 0; i-- {
		if skip != "" && hist[i] == skip {
			continue
		}
		if strings.Contains(hist[i], q) {
			return i
		}
	}
	return -1
}

func (v *lessonView) openRS(a *App) {
	if v.histIdx >= len(a.shellHist) {
		v.histDraft = v.input.Value()
	}
	v.rsDraft = v.input.Value()
	v.rsDraftAt = v.input.Position()
	v.rsQuery = ""
	v.rsIdx = len(a.shellHist)
	v.rsMatched = ""
	v.rsFail = false
	v.clearComps()
	v.rs = true
	a.playCue(sound.CueTick)
}

func (v *lessonView) resetRS() {
	if v.rsQuery != "" {
		v.rsLastQuery = v.rsQuery
	}
	v.rs = false
	v.rsQuery = ""
	v.rsIdx = 0
	v.rsMatched = ""
	v.rsFail = false
	v.rsDraft = ""
	v.rsDraftAt = 0
}

func (v *lessonView) rsHasMatch(a *App) bool {
	return v.rs && v.rsIdx >= 0 && v.rsIdx < len(a.shellHist) && v.rsMatched != ""
}

func (v *lessonView) closeRSKeep(a *App) {
	idx := min(max(v.rsIdx, 0), len(a.shellHist))
	v.histIdx = idx
	v.resetRS()
	v.input.CursorEnd()
	v.syncInputPlaceholder()
}

func (v *lessonView) cancelRS(a *App) {
	draft, at := v.rsDraft, v.rsDraftAt
	v.resetRS()
	v.input.SetValue(draft)
	v.input.SetCursor(at)
	v.syncInputPlaceholder()
	a.playCue(sound.CueTick)
}

func (v *lessonView) rsAppend(a *App, s string) {
	if s == "" {
		return
	}
	v.rsQuery += s
	from := min(v.rsIdx, len(a.shellHist)-1)
	if i := histSearch(a.shellHist, v.rsQuery, from, ""); i >= 0 {
		v.rsIdx = i
		v.rsMatched = a.shellHist[i]
		v.input.SetValue(a.shellHist[i])
		v.input.CursorEnd()
		v.syncInputPlaceholder()
		v.rsFail = false
	} else {
		v.rsFail = true
	}
}

func (v *lessonView) rsPaste(a *App, content string) {
	if i := strings.IndexAny(content, "\r\n"); i >= 0 {
		content = content[:i]
	}
	var b strings.Builder
	for _, r := range content {
		if !unicode.IsControl(r) {
			b.WriteRune(r)
		}
	}
	v.rsAppend(a, b.String())
}

// rsKey handles keys while reverse-i-search is open. Returning consumed=false
// closes the search keeping the current line so the key acts normally.
func (v *lessonView) rsKey(a *App, k tea.KeyPressMsg) (bool, tea.Cmd) {
	if !v.rs {
		return false, nil
	}
	switch k.String() {
	case "ctrl+r":
		if v.rsQuery == "" {
			if v.rsLastQuery == "" {
				return true, nil
			}
			v.rsQuery = v.rsLastQuery
			if i := histSearch(a.shellHist, v.rsQuery, len(a.shellHist)-1, ""); i >= 0 {
				v.rsIdx = i
				v.rsMatched = a.shellHist[i]
				v.input.SetValue(a.shellHist[i])
				v.input.CursorEnd()
				v.syncInputPlaceholder()
				v.rsFail = false
				a.playCue(sound.CueTick)
			} else {
				v.rsFail = true
			}
			return true, nil
		}
		if i := histSearch(a.shellHist, v.rsQuery, v.rsIdx-1, v.rsMatched); i >= 0 {
			v.rsIdx = i
			v.rsMatched = a.shellHist[i]
			v.input.SetValue(a.shellHist[i])
			v.input.CursorEnd()
			v.syncInputPlaceholder()
			v.rsFail = false
			a.playCue(sound.CueTick)
		} else {
			v.rsFail = true
		}
		return true, nil
	case "backspace":
		if v.rsQuery == "" {
			return true, nil
		}
		r := []rune(v.rsQuery)
		v.rsQuery = string(r[:len(r)-1])
		if v.rsQuery == "" {
			v.rsIdx = len(a.shellHist)
			v.rsMatched = ""
			v.rsFail = false
			v.input.SetValue(v.rsDraft)
			v.input.SetCursor(v.rsDraftAt)
			v.syncInputPlaceholder()
		} else if i := histSearch(a.shellHist, v.rsQuery, len(a.shellHist)-1, ""); i >= 0 {
			v.rsIdx = i
			v.rsMatched = a.shellHist[i]
			v.input.SetValue(a.shellHist[i])
			v.input.CursorEnd()
			v.syncInputPlaceholder()
			v.rsFail = false
		} else {
			v.rsFail = true
		}
		return true, nil
	case "enter":
		if !v.rsHasMatch(a) {
			v.cancelRS(a)
			return true, nil
		}
		v.closeRSKeep(a)
		return false, nil
	case "right", "tab", "end", "ctrl+e", "esc", "ctrl+j":
		v.closeRSKeep(a)
		a.playCue(sound.CueTick)
		return true, nil
	case "ctrl+g", "ctrl+c":
		v.cancelRS(a)
		return true, nil
	}
	if k.Text != "" && k.Mod&^tea.ModShift == 0 {
		v.rsAppend(a, k.Text)
		return true, nil
	}
	v.closeRSKeep(a)
	return false, nil
}

// tailCells returns the rightmost suffix of s fitting in at most maxW display cells.
func tailCells(s string, maxW int) string {
	if maxW <= 0 || s == "" {
		return ""
	}
	rs := []rune(s)
	w := 0
	i := len(rs)
	for i > 0 {
		rw := xansi.StringWidth(string(rs[i-1]))
		if w+rw > maxW {
			break
		}
		w += rw
		i--
	}
	return string(rs[i:])
}

// windowMatch windows line to at most avail cells around the matched span q,
// keeping up to 8 cells before the span with "…" on any cut end.
func windowMatch(line, q string, avail int) (before, match, after string) {
	if avail <= 0 || line == "" {
		return "", "", ""
	}
	idx := -1
	if q != "" {
		idx = strings.Index(line, q)
	}
	if idx < 0 {
		if xansi.StringWidth(line) <= avail {
			return line, "", ""
		}
		return xansi.Truncate(line, avail, "…"), "", ""
	}
	rawBefore := line[:idx]
	rawMatch := line[idx : idx+len(q)]
	rawAfter := line[idx+len(q):]
	if xansi.StringWidth(line) <= avail {
		return rawBefore, rawMatch, rawAfter
	}
	bw := xansi.StringWidth(rawBefore)
	mw := xansi.StringWidth(rawMatch)
	aw := xansi.StringWidth(rawAfter)

	needTrail := 0
	if aw > 0 {
		needTrail = 1
	}
	if bw == 0 {
		if mw >= avail {
			return "", xansi.Truncate(rawMatch, avail, "…"), ""
		}
		rem := avail - mw
		if aw <= rem {
			return "", rawMatch, rawAfter
		}
		return "", rawMatch, xansi.Truncate(rawAfter, rem, "…")
	}
	if bw <= 8 && bw+mw+needTrail <= avail {
		rem := avail - bw - mw
		if aw <= rem {
			return rawBefore, rawMatch, rawAfter
		}
		return rawBefore, rawMatch, xansi.Truncate(rawAfter, rem, "…")
	}
	if avail == 1 {
		return "…", "", ""
	}
	if 1+mw > avail {
		return "…", xansi.Truncate(rawMatch, avail-1, "…"), ""
	}
	maxBefore := avail - 1 - mw - needTrail
	if maxBefore < 0 {
		maxBefore = avail - 1 - mw
	}
	wantBefore := min(bw, min(8, maxBefore))
	if 1+wantBefore+mw+aw <= avail {
		wantBefore = min(bw, avail-1-mw-aw)
	}
	before = "…" + tailCells(rawBefore, wantBefore)
	rem := avail - xansi.StringWidth(before) - mw
	if rem <= 0 {
		after = ""
	} else if aw <= rem {
		after = rawAfter
	} else {
		after = xansi.Truncate(rawAfter, rem, "…")
	}
	return before, rawMatch, after
}

// inputRow renders the practice-shell input row (1 row tall in every state).
func (v *lessonView) inputRow(a *App, iw int) string {
	if !v.rs {
		return v.input.View()
	}
	if iw <= 0 {
		return ""
	}
	s := a.sty
	q := strings.NewReplacer("\r", "", "\n", "").Replace(v.rsQuery)
	line := ""
	if v.rsHasMatch(a) {
		line = strings.NewReplacer("\r", "", "\n", "").Replace(v.rsMatched)
	}

	// Empty history with empty query: right-align "no history yet".
	if len(a.shellHist) == 0 && q == "" && !v.rsFail {
		hint := "no history yet"
		prefixes := []string{"(reverse-i-search)", "(r-i-search)", ""}
		prefix := prefixes[len(prefixes)-1]
		for _, cand := range prefixes {
			if len(cand)+4+1+len(hint) <= iw {
				prefix = cand
				break
			}
		}
		left := s.faint.Render(prefix + "`': ")
		right := s.faint.Render(hint)
		gap := iw - lipgloss.Width(left) - lipgloss.Width(right)
		if gap >= 1 {
			return left + strings.Repeat(" ", gap) + right
		}
		return xansi.Truncate(left, iw, "…")
	}

	var prefixes []string
	var prefixStyle lipgloss.Style
	if v.rsFail {
		prefixes = []string{"(failed reverse-i-search)", "(failed)"}
		prefixStyle = s.warn
	} else {
		prefixes = []string{"(reverse-i-search)", "(r-i-search)", ""}
		prefixStyle = s.faint
	}

	qw := xansi.StringWidth(q)
	lw := xansi.StringWidth(line)
	minLineRoom := 0
	if lw > 0 {
		minLineRoom = min(lw, 16)
	}
	prefix := prefixes[len(prefixes)-1]
	for _, cand := range prefixes {
		if len(cand)+4+qw+minLineRoom <= iw {
			prefix = cand
			break
		}
	}

	maxQ := iw - len(prefix) - 4
	if lw > 0 && maxQ > 12 && len(prefix)+4+qw+minLineRoom > iw {
		maxQ = max(8, iw-len(prefix)-4-minLineRoom)
	}
	dispQ := q
	if maxQ <= 0 {
		dispQ = ""
	} else if xansi.StringWidth(dispQ) > maxQ {
		if maxQ == 1 {
			dispQ = "…"
		} else {
			dispQ = "…" + tailCells(dispQ, maxQ-1)
		}
	}

	var head strings.Builder
	if prefix != "" {
		head.WriteString(prefixStyle.Render(prefix))
	}
	head.WriteString(s.faint.Render("`"))
	if dispQ != "" {
		head.WriteString(s.title.Render(dispQ))
	}
	head.WriteString(s.faint.Render("': "))

	headStr := head.String()
	avail := iw - lipgloss.Width(headStr)
	if avail <= 0 || line == "" {
		return xansi.Truncate(headStr, iw, "…")
	}

	before, match, after := windowMatch(line, q, avail)
	var body strings.Builder
	if before != "" {
		body.WriteString(s.text.Render(before))
	}
	if match != "" {
		body.WriteString(s.text.Reverse(true).Render(match))
	}
	if after != "" {
		body.WriteString(s.text.Render(after))
	}
	row := headStr + body.String()
	if lipgloss.Width(row) > iw {
		return xansi.Truncate(row, iw, "…")
	}
	return row
}
