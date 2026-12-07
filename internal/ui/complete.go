package ui

import (
	"fmt"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/sound"
)

var lessonHeadsCache sync.Map // *lesson.Lesson -> []string

// lessonCmdHeads returns the deduplicated first field of each lesson Cmd.Name,
// cached per lesson pointer so completion needs no extra field on lessonView.
func lessonCmdHeads(l *lesson.Lesson) []string {
	if l == nil || len(l.Cmds) == 0 {
		return nil
	}
	if cached, ok := lessonHeadsCache.Load(l); ok {
		return cached.([]string)
	}
	var heads []string
	seen := make(map[string]bool, len(l.Cmds))
	for _, c := range l.Cmds {
		fields := strings.Fields(c.Name)
		if len(fields) == 0 {
			continue
		}
		h := fields[0]
		if !seen[h] {
			seen[h] = true
			heads = append(heads, h)
		}
	}
	lessonHeadsCache.Store(l, heads)
	return heads
}

func (v *lessonView) clearComps() {
	v.comps = nil
	v.compPrefix = ""
	v.compAll = nil
	v.compEmpty = false
}

func isEmptyCmdWord(line string, isCmd bool) bool {
	if !isCmd {
		return false
	}
	if line == "" {
		return true
	}
	switch line[len(line)-1] {
	case ' ', '\t', '|', ';', '&', '(', '`':
		return true
	}
	return false
}

func formatCompDisplay(names []string, total int) []string {
	displayNames := append([]string(nil), names...)
	if total > len(names) {
		displayNames = append(displayNames, fmt.Sprintf("+%d more", total-len(names)))
	}
	return displayNames
}

func (v *lessonView) tabComplete(a *App) tea.Cmd {
	if v.box == nil || v.busy {
		return nil
	}
	before := v.input.Value()
	res := v.box.CompleteLine(before, lessonCmdHeads(v.l))
	switch res.Total {
	case 0:
		if len(v.comps) > 0 {
			v.clearComps()
			v.layout(a)
		}
		return nil
	case 1:
		val := res.Lines[0]
		if (res.Cmd || !strings.HasSuffix(val, "/")) && !strings.HasSuffix(val, " ") {
			val += " "
		}
		v.input.SetValue(val)
		v.input.CursorEnd()
		v.clearComps()
		a.playCue(sound.CueTick)
	default:
		next := res.Common
		if res.Total == len(res.Lines) && next == "" {
			next = commonPrefix(res.Lines)
		}
		v.input.SetValue(next)
		v.input.CursorEnd()
		v.compPrefix = next
		v.compEmpty = isEmptyCmdWord(before, res.Cmd)
		if v.compEmpty {
			v.compAll = append([]string(nil), res.Names...)
		} else {
			v.compAll = nil
		}
		v.comps = formatCompDisplay(res.Names, res.Total)
		a.playCue(sound.CueTick)
	}
	v.syncInputPlaceholder()
	v.layout(a)
	return nil
}

// refilterComps live-refilters an open Tab completion row as the user types or
// backspaces within the same word, clearing the row once <= 1 candidate remains
// or the input no longer extends the listed prefix.
func (v *lessonView) refilterComps(a *App, prevVal string) {
	if len(v.comps) == 0 {
		return
	}
	cur := v.input.Value()
	if cur == prevVal || cur == "" || !strings.HasPrefix(cur, v.compPrefix) {
		v.clearComps()
		return
	}
	tail := cur[len(v.compPrefix):]
	if strings.ContainsAny(tail, " \t|;&<>()") {
		v.clearComps()
		return
	}
	if v.compEmpty {
		var kept []string
		for _, name := range v.compAll {
			if strings.HasPrefix(name, tail) {
				kept = append(kept, name)
			}
		}
		if len(kept) <= 1 {
			v.clearComps()
			return
		}
		v.comps = kept
		return
	}
	if v.box == nil {
		v.clearComps()
		return
	}
	res := v.box.CompleteLine(cur, lessonCmdHeads(v.l))
	if res.Total <= 1 {
		v.clearComps()
		return
	}
	v.comps = formatCompDisplay(res.Names, res.Total)
}

func commonPrefix(ss []string) string {
	if len(ss) == 0 {
		return ""
	}
	p := []rune(ss[0])
	for _, s := range ss[1:] {
		r := []rune(s)
		n := min(len(p), len(r))
		i := 0
		for i < n && p[i] == r[i] {
			i++
		}
		p = p[:i]
		if len(p) == 0 {
			return ""
		}
	}
	return string(p)
}
