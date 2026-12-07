package ui

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/sandbox"
)

var curricWordsCache sync.Map // map[*lesson.Curriculum]map[string]bool

// curriculumWords returns the lowercased word set extracted from curriculum
// command names, usages, examples, and step answers (also split on punctuation),
// cached per *lesson.Curriculum.
func curriculumWords(cur *lesson.Curriculum) map[string]bool {
	if cur == nil {
		return nil
	}
	if v, ok := curricWordsCache.Load(cur); ok {
		return v.(map[string]bool)
	}
	words := make(map[string]bool, 512)
	for _, tr := range cur.Tracks {
		for _, l := range tr.Lessons {
			for _, c := range l.Cmds {
				addCurriculumWords(words, c.Name)
				addCurriculumWords(words, c.Usage)
				addCurriculumWords(words, c.Example)
			}
			for _, st := range l.Steps {
				addCurriculumWords(words, st.Answer)
			}
		}
	}
	actual, _ := curricWordsCache.LoadOrStore(cur, words)
	return actual.(map[string]bool)
}

func addCurriculumWords(dst map[string]bool, s string) {
	if s == "" {
		return
	}
	low := strings.ToLower(s)
	for _, tok := range strings.FieldsFunc(low, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-')
	}) {
		if t := strings.Trim(tok, "-"); t != "" {
			dst[t] = true
		}
	}
	for _, tok := range strings.FieldsFunc(low, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r))
	}) {
		if tok != "" {
			dst[tok] = true
		}
	}
}

// nearMiss reports whether got is a likely typo or spacing slip for expected
// on a Review `type` card, without forgiving flag, numeric, mode/operator,
// path-prefix, real-command, or different-curriculum-word mistakes.
func nearMiss(expected, got string, curricWords map[string]bool) bool {
	exp := lesson.NormalizeCmd(expected)
	g := lesson.NormalizeCmd(got)
	if exp == "" || g == "" || g == exp {
		return false
	}
	// Rule 1: spacing-only difference (e.g. "2> /dev/null" vs "2>/dev/null").
	if stripSpaces(exp) == stripSpaces(g) {
		return true
	}
	// Rule 2: same token count, exactly one differing token.
	eToks := strings.Fields(exp)
	gToks := strings.Fields(g)
	if len(eToks) != len(gToks) {
		return false
	}
	diff := -1
	for i := range eToks {
		if eToks[i] != gToks[i] {
			if diff >= 0 {
				return false
			}
			diff = i
		}
	}
	if diff < 0 {
		return false
	}
	eTok, gTok := eToks[diff], gToks[diff]
	if !isNearMissToken(eTok) || !isNearMissToken(gTok) {
		return false
	}
	// Same path skeleton: strip [A-Za-z0-9_-]; remaining chars (/ ~ . * etc.) must match.
	if pathSkeleton(eTok) != pathSkeleton(gTok) {
		return false
	}
	// Case-only difference on the same word (e.g. "Documents" vs "documents").
	if strings.EqualFold(eTok, gTok) {
		return true
	}
	// Command position must not substitute another real command ("cut" for "cat").
	if isCommandPos(eToks, diff) && sandbox.IsCommand(gTok) {
		return false
	}
	// Different curriculum word ("start" for "restart") is a knowledge miss.
	if curricWords[strings.ToLower(gTok)] {
		return false
	}
	limit := 1
	if utf8.RuneCountInString(eTok) >= 7 && utf8.RuneCountInString(gTok) >= 7 {
		limit = 2
	}
	return osaDistance(eTok, gTok) <= limit
}

func stripSpaces(s string) string {
	return strings.ReplaceAll(s, " ", "")
}

// isNearMissToken reports whether tok is eligible for Rule 2 typo tolerance:
// non-flag, length >= 3 runes, contains at least one ASCII letter (rejecting
// pure numeric tokens and bare operators), and has no mode/operator punctuation
// (+ = , :).
func isNearMissToken(tok string) bool {
	if tok == "" || tok[0] == '-' {
		return false
	}
	if utf8.RuneCountInString(tok) < 3 {
		return false
	}
	if strings.ContainsAny(tok, "+=,:") {
		return false
	}
	for _, r := range tok {
		if ('A' <= r && r <= 'Z') || ('a' <= r && r <= 'z') {
			return true
		}
	}
	return false
}

// pathSkeleton strips [A-Za-z0-9_-] so only structural characters (/ ~ . * etc.) remain.
func pathSkeleton(tok string) string {
	var b strings.Builder
	for _, r := range tok {
		if ('A' <= r && r <= 'Z') || ('a' <= r && r <= 'z') || ('0' <= r && r <= '9') || r == '_' || r == '-' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isCommandPos(toks []string, idx int) bool {
	if idx == 0 {
		return true
	}
	switch toks[idx-1] {
	case "sudo", "|", "||", "&&", ";", "tldr", "man":
		return true
	}
	return false
}
