package ui

import (
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
)

// Ranking tiers for command search (lower is better).
const (
	tierExactName  = iota // name == q (e.g. "tar", "ln -s", "git log")
	tierFirstWord         // first whitespace token of name == q (e.g. "ps" -> "ps aux")
	tierNamePrefix        // strings.HasPrefix(name, q)
	tierNameWord          // whole word in name (space/hyphen/slash-delimited, e.g. "tree" -> "eza --tree")
	tierNameSub           // substring in name
	tierUsageEx           // word-boundary match in non-placeholder usage or example
	tierMeta              // word-boundary match in desc, lesson title, or track title
	tierMetavar           // word-boundary match in all-caps usage placeholder (e.g. DIR, FILE)
	tierFuzzyName         // tightened ordered-rune subsequence match in name (e.g. "jctl" -> "journalctl")
)

// cmdHit is a single ranked result returned by cmdIndex.search.
type cmdHit struct {
	cmd    *lesson.Cmd
	inHere bool // true when here != nil && cmd.Lesson == here
	tier   int  // match tier (tierExactName..tierFuzzyName); 0 for empty queries
}

type cmdEntry struct {
	cmd       *lesson.Cmd
	name      string   // trimmed, lowercased cmd.Name
	firstWord string   // first whitespace-separated token of name
	words     []string // unique whole-word tokens extracted from name
	usageEx   string   // lowercased usage (all-caps placeholders removed) + example
	meta      string   // lowercased desc + lesson title + track title
	metavars  string   // lowercased all-caps placeholders extracted from usage
}

// cmdIndex holds pre-lowercased searchable fields for every command in a
// curriculum, built once and cached per *lesson.Curriculum.
type cmdIndex struct {
	all     []*lesson.Cmd
	entries []cmdEntry
}

var cmdIndexCache sync.Map // map[*lesson.Curriculum]*cmdIndex

// getCmdIndex returns the cached command search index for cur, building it on
// first access. It is safe for concurrent use.
func getCmdIndex(cur *lesson.Curriculum) *cmdIndex {
	if cur == nil {
		return &cmdIndex{}
	}
	if v, ok := cmdIndexCache.Load(cur); ok {
		return v.(*cmdIndex)
	}
	idx := buildCmdIndex(cur)
	actual, _ := cmdIndexCache.LoadOrStore(cur, idx)
	return actual.(*cmdIndex)
}

func buildCmdIndex(cur *lesson.Curriculum) *cmdIndex {
	all := cur.AllCmds()
	entries := make([]cmdEntry, len(all))
	for i, c := range all {
		name := strings.ToLower(strings.TrimSpace(c.Name))
		first := ""
		if fields := strings.Fields(name); len(fields) > 0 {
			first = fields[0]
		}
		lessonTitle, trackTitle := "", ""
		if c.Lesson != nil {
			lessonTitle = c.Lesson.Title
			if c.Lesson.Track != nil {
				trackTitle = c.Lesson.Track.Title
			}
		}
		cleanUsage, metavars := splitUsageMetavars(c.Usage)
		entries[i] = cmdEntry{
			cmd:       c,
			name:      name,
			firstWord: first,
			words:     extractNameWords(name),
			usageEx:   cleanUsage + " " + strings.ToLower(c.Example),
			meta:      strings.ToLower(c.Desc + " " + lessonTitle + " " + trackTitle),
			metavars:  metavars,
		}
	}
	return &cmdIndex{all: all, entries: entries}
}

// splitUsageMetavars separates all-caps placeholder tokens (e.g. DIR, FILE,
// URL_OR_PATH, CMD1) from a usage string so placeholder-only hits rank in
// tierMetavar rather than tierUsageEx. Flags (-R, -Q) and shell variables
// ($PATH, $N) stay in clean usage.
func splitUsageMetavars(usage string) (clean, metavars string) {
	var cleanBuf, metaBuf strings.Builder
	for i := 0; i < len(usage); {
		if !isIdentASCII(usage[i]) {
			cleanBuf.WriteByte(usage[i])
			i++
			continue
		}
		j := i + 1
		for j < len(usage) && isIdentASCII(usage[j]) {
			j++
		}
		tok := usage[i:j]
		prev := byte(0)
		if i > 0 {
			prev = usage[i-1]
		}
		if prev != '-' && prev != '$' && isMetavarToken(tok) {
			if metaBuf.Len() > 0 {
				metaBuf.WriteByte(' ')
			}
			metaBuf.WriteString(strings.ToLower(tok))
			cleanBuf.WriteByte(' ')
		} else {
			cleanBuf.WriteString(tok)
		}
		i = j
	}
	return strings.ToLower(cleanBuf.String()), metaBuf.String()
}

func isIdentASCII(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_'
}

func isMetavarToken(tok string) bool {
	if len(tok) < 2 {
		return false
	}
	hasUpper := false
	for i := 0; i < len(tok); i++ {
		c := tok[i]
		switch {
		case c >= 'A' && c <= 'Z':
			hasUpper = true
		case (c >= '0' && c <= '9') || c == '_':
		default:
			return false
		}
	}
	return hasUpper
}

// containsAtBoundary reports whether needle matches in hay starting at a word
// boundary (start of string or preceded by a non-letter, non-digit rune).
// Queries starting with a symbol (e.g. "-p", "/etc", ">", "$") keep plain
// substring matching.
func containsAtBoundary(hay, needle string) bool {
	if needle == "" {
		return false
	}
	first, _ := utf8.DecodeRuneInString(needle)
	if !unicode.IsLetter(first) && !unicode.IsDigit(first) {
		return strings.Contains(hay, needle)
	}
	for off := 0; off < len(hay); {
		i := strings.Index(hay[off:], needle)
		if i < 0 {
			return false
		}
		pos := off + i
		if pos == 0 {
			return true
		}
		prev, _ := utf8.DecodeLastRuneInString(hay[:pos])
		if !unicode.IsLetter(prev) && !unicode.IsDigit(prev) {
			return true
		}
		_, sz := utf8.DecodeRuneInString(hay[pos:])
		off = pos + sz
	}
	return false
}

func extractNameWords(name string) []string {
	var out []string
	add := func(w string) {
		if w == "" || w == "/" || w == "|" {
			return
		}
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	for _, tok := range strings.Fields(name) {
		add(tok)
		for _, sub := range strings.FieldsFunc(tok, isWordSep) {
			add(sub)
		}
	}
	return out
}

func isWordSep(r rune) bool {
	switch r {
	case '/', '-', '(', ')', '.', '|', '_':
		return true
	}
	return unicode.IsSpace(r)
}

func (e *cmdEntry) hasWord(w string) bool {
	return slices.Contains(e.words, w)
}

// search returns all matching commands ranked by match tier.
//
// Empty or whitespace-only queries return every command in curriculum order
// with inHere populated from here. Non-empty queries rank matches from exact
// command name down to tightened fuzzy name match; ties put here's commands
// first, then curriculum order (within tierFuzzyName, higher alignment score
// breaks ties before curriculum order).
func (idx *cmdIndex) search(q string, here *lesson.Lesson) []cmdHit {
	if idx == nil || len(idx.entries) == 0 {
		return nil
	}
	toks := strings.Fields(strings.ToLower(q))
	if len(toks) == 0 {
		hits := make([]cmdHit, len(idx.entries))
		for i, e := range idx.entries {
			hits[i] = cmdHit{
				cmd:    e.cmd,
				inHere: here != nil && e.cmd.Lesson == here,
			}
		}
		return hits
	}

	type scored struct {
		hit cmdHit
		fsc int // fuzzy alignment score (used only when hit.tier == tierFuzzyName)
		seq int // original curriculum order
	}

	var matched []scored
	normQ := toks[0]
	if len(toks) > 1 {
		normQ = strings.Join(toks, " ")
	}
	for i := range idx.entries {
		e := &idx.entries[i]
		var tier, fsc int
		var ok bool
		if len(toks) == 1 {
			tier, fsc, ok = e.matchToken(normQ)
		} else {
			tier, fsc, ok = e.matchMulti(normQ, toks)
		}
		if !ok {
			continue
		}
		matched = append(matched, scored{
			hit: cmdHit{
				cmd:    e.cmd,
				inHere: here != nil && e.cmd.Lesson == here,
				tier:   tier,
			},
			fsc: fsc,
			seq: i,
		})
	}

	slices.SortFunc(matched, func(a, b scored) int {
		if a.hit.tier != b.hit.tier {
			return a.hit.tier - b.hit.tier
		}
		if a.hit.inHere != b.hit.inHere {
			if a.hit.inHere {
				return -1
			}
			return 1
		}
		if a.hit.tier == tierFuzzyName && a.fsc != b.fsc {
			return b.fsc - a.fsc
		}
		return a.seq - b.seq
	})

	hits := make([]cmdHit, len(matched))
	for i, m := range matched {
		hits[i] = m.hit
	}
	return hits
}

func (e *cmdEntry) matchToken(q string) (tier, fsc int, ok bool) {
	switch {
	case e.name == q:
		return tierExactName, 0, true
	case e.firstWord == q:
		return tierFirstWord, 0, true
	case strings.HasPrefix(e.name, q):
		return tierNamePrefix, 0, true
	case e.hasWord(q):
		return tierNameWord, 0, true
	case strings.Contains(e.name, q):
		return tierNameSub, 0, true
	case containsAtBoundary(e.usageEx, q):
		return tierUsageEx, 0, true
	case containsAtBoundary(e.meta, q):
		return tierMeta, 0, true
	case containsAtBoundary(e.metavars, q):
		return tierMetavar, 0, true
	}
	if sc, matched := fuzzyNameScore(q, e.name); matched {
		return tierFuzzyName, sc, true
	}
	return 0, 0, false
}

func (e *cmdEntry) matchMulti(normQ string, toks []string) (tier, fsc int, ok bool) {
	if e.name == normQ {
		return tierExactName, 0, true
	}
	if strings.HasPrefix(e.name, normQ) {
		return tierNamePrefix, 0, true
	}
	worst := 0
	fscSum := 0
	for _, tok := range toks {
		t, fs, m := e.matchToken(tok)
		if !m {
			return 0, 0, false
		}
		if t > worst {
			worst = t
		}
		if t == tierFuzzyName {
			fscSum += fs
		}
	}
	switch {
	case strings.Contains(e.name, normQ):
		return min(worst, tierNameSub), 0, true
	case worst <= tierNameWord:
		return tierNameWord, 0, true
	case worst == tierNameSub:
		return tierNameSub, 0, true
	case worst == tierUsageEx || containsAtBoundary(e.usageEx, normQ):
		return tierUsageEx, 0, true
	case worst == tierMeta:
		return tierMeta, 0, true
	case worst == tierMetavar:
		return tierMetavar, 0, true
	default:
		return tierFuzzyName, fscSum, true
	}
}

func isFuzzyBoundary(nr []rune, i int) bool {
	if i == 0 {
		return true
	}
	return isWordSep(nr[i-1])
}

// fuzzyNameScore scores a tightened ordered-rune subsequence match of q inside
// name. Both inputs are expected to be lowercased. It requires at least 3
// runes, an anchor at a word boundary, compact total span, and mostly
// contiguous or boundary-aligned runes so real abbreviations like "jctl" ->
// "journalctl" match without pulling in unrelated noise.
func fuzzyNameScore(q, name string) (int, bool) {
	qr := []rune(q)
	nr := []rune(name)
	nq, nn := len(qr), len(nr)
	if nq < 3 || nq > nn {
		return 0, false
	}

	const negInf = -1 << 28
	maxSpan := max(nq*3, nq+6)
	minStrong := nq - 1
	if nq >= 5 {
		minStrong = nq - 2
	}

	prevSc := make([]int, nn)
	curSc := make([]int, nn)
	prevStr := make([]int, nn)
	curStr := make([]int, nn)

	best := negInf
	found := false

	for s := 0; s <= nn-nq; s++ {
		if nr[s] != qr[0] || !isFuzzyBoundary(nr, s) {
			continue
		}
		for j := s; j < nn; j++ {
			prevSc[j] = negInf
			prevStr[j] = 0
		}
		if s == 0 {
			prevSc[s] = 3
		} else {
			prevSc[s] = 0
		}
		prevStr[s] = 1

		alive := true
		for qi := 1; qi < nq; qi++ {
			ch := qr[qi]
			anyNext := false
			limit := min(nn, s+maxSpan)
			for j := s; j < limit; j++ {
				curSc[j] = negInf
				curStr[j] = 0
			}
			for j := s + qi; j < limit; j++ {
				if nr[j] != ch {
					continue
				}
				bestSc := negInf
				bestStr := 0
				for p := s + qi - 1; p < j; p++ {
					if prevSc[p] == negInf {
						continue
					}
					gap := j - p - 1
					var candSc, candStr int
					switch {
					case gap == 0:
						candSc = prevSc[p] + 6
						candStr = prevStr[p] + 1
					case isFuzzyBoundary(nr, j):
						candSc = prevSc[p] + 4 - min(gap, 4)
						candStr = prevStr[p] + 1
					default:
						candSc = prevSc[p] - gap
						candStr = prevStr[p]
					}
					if candSc > bestSc || (candSc == bestSc && candStr > bestStr) {
						bestSc = candSc
						bestStr = candStr
					}
				}
				if bestSc > negInf {
					curSc[j] = bestSc
					curStr[j] = bestStr
					anyNext = true
				}
			}
			if !anyNext {
				alive = false
				break
			}
			prevSc, curSc = curSc, prevSc
			prevStr, curStr = curStr, prevStr
		}
		if !alive {
			continue
		}
		limit := min(nn, s+maxSpan)
		for end := s + nq - 1; end < limit; end++ {
			if prevSc[end] == negInf {
				continue
			}
			span := end - s + 1
			if prevStr[end] < minStrong || span > nq*3 || (nq == 3 && span > 6) {
				continue
			}
			finalSc := prevSc[end] - (span - nq)
			if !found || finalSc > best {
				best = finalSc
				found = true
			}
		}
	}
	return best, found
}

// findCmdStep returns the step index in l that best practices cmd:
//  1. First do/type step whose Answer matches cmd's base word and qualifiers
//     (subcommand/flags), if cmd carries qualifiers.
//  2. First explore step whose Command matches cmd's base word and qualifiers.
//  3. First do/type step whose Answer uses cmd's base word.
//  4. First explore step whose Command uses cmd's base word.
//  5. 0 if no step matches (or inputs are nil/empty).
func findCmdStep(l *lesson.Lesson, cmd *lesson.Cmd) int {
	if l == nil || cmd == nil || len(l.Steps) == 0 {
		return 0
	}
	spec := parseCmdSpec(cmd.Name)
	if len(spec.bases) == 0 && len(spec.ops) == 0 {
		return 0
	}
	hasQuals := len(spec.quals) > 0 || len(spec.ops) > 0

	if hasQuals {
		for i, st := range l.Steps {
			if st.Kind == "do" || st.Kind == "type" {
				if _, specific := spec.matchLine(st.Answer); specific {
					return i
				}
			}
		}
		for i, st := range l.Steps {
			if st.Kind == "explore" {
				if _, specific := spec.matchLine(st.Command); specific {
					return i
				}
			}
		}
	}
	for i, st := range l.Steps {
		if st.Kind == "do" || st.Kind == "type" {
			if base, _ := spec.matchLine(st.Answer); base {
				return i
			}
		}
	}
	for i, st := range l.Steps {
		if st.Kind == "explore" {
			if base, _ := spec.matchLine(st.Command); base {
				return i
			}
		}
	}
	return 0
}

type cmdSpec struct {
	bases []string   // acceptable base command heads (e.g. ["grep"], ["fg", "bg"])
	quals [][]string // each group requires at least one alternative to match an arg
	ops   []string   // literal shell operators/tokens (e.g. ["|"], ["--help"], ["./"])
}

func parseCmdSpec(raw string) cmdSpec {
	s := strings.TrimSpace(raw)
	if s == "" {
		return cmdSpec{}
	}
	switch s {
	case "|", "<", "&", ";", "&&", "||", "$?", "> / >>", "2> / 2>&1", "&> /dev/null":
		var ops []string
		for _, t := range strings.Fields(s) {
			if t != "/" {
				ops = append(ops, t)
			}
		}
		return cmdSpec{ops: ops}
	case "$( )":
		return cmdSpec{ops: []string{"$("}}
	case "--help":
		return cmdSpec{ops: []string{"--help"}}
	case ".gitignore":
		return cmdSpec{ops: []string{".gitignore"}}
	case "./script":
		return cmdSpec{ops: []string{"./"}}
	case "globs":
		return cmdSpec{ops: []string{"*", "?", "["}}
	case "shebang":
		return cmdSpec{ops: []string{"#!"}}
	case "for / if":
		return cmdSpec{bases: []string{"for", "if"}}
	case "history expansion":
		return cmdSpec{ops: []string{"!!", "!$", "!"}}
	}

	clean := stripParens(s)
	if before, _, ok := strings.Cut(clean, " | "); ok {
		clean = strings.TrimSpace(before)
	}
	parts := strings.Fields(clean)
	if len(parts) == 0 {
		return cmdSpec{}
	}

	// Slash-separated base commands like "whoami / id / groups", "fg / bg",
	// or "head / tail in pipes".
	if len(parts) >= 3 && parts[1] == "/" {
		var bases []string
		for i := 0; i < len(parts); {
			bases = append(bases, parts[i])
			if i+1 < len(parts) && parts[i+1] == "/" {
				i += 2
			} else {
				break
			}
		}
		return cmdSpec{bases: bases}
	}

	base := parts[0]
	rest := parts[1:]
	var quals [][]string
	for i := 0; i < len(rest); i++ {
		tok := rest[i]
		if tok == "/" {
			continue
		}
		group := splitQualToken(tok)
		for i+2 < len(rest) && rest[i+1] == "/" {
			group = append(group, splitQualToken(rest[i+2])...)
			i += 2
		}
		if len(group) > 0 {
			quals = append(quals, group)
		}
	}
	return cmdSpec{bases: []string{base}, quals: quals}
}

func stripParens(s string) string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(r)
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func splitQualToken(tok string) []string {
	if strings.Contains(tok, "///") {
		return []string{"s/"}
	}
	if strings.Contains(tok, "/") && !strings.HasPrefix(tok, "/") {
		var out []string
		for _, p := range strings.Split(tok, "/") {
			if p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	return []string{tok}
}

func (sp cmdSpec) matchLine(line string) (baseMatched, specMatched bool) {
	if line == "" {
		return false, false
	}
	if len(sp.ops) > 0 {
		for _, op := range sp.ops {
			if strings.Contains(line, op) {
				return true, true
			}
		}
		return false, false
	}

	lines := append([]string{line}, extractSubshells(line)...)
	for _, ln := range lines {
		for _, seg := range splitCmdSegments(ln) {
			head, args, raw := cmdHeadAndArgs(seg)
			isBase := slices.Contains(sp.bases, head) || (len(raw) > 0 && slices.Contains(sp.bases, raw[0]))
			if !isBase {
				continue
			}
			baseMatched = true
			if len(sp.quals) == 0 {
				specMatched = true
				continue
			}
			allQuals := true
			for _, group := range sp.quals {
				groupHit := false
				for _, want := range group {
					for _, arg := range args {
						if qualArgMatches(want, arg) {
							groupHit = true
							break
						}
					}
					if groupHit {
						break
					}
				}
				if !groupHit {
					allQuals = false
					break
				}
			}
			if allQuals {
				specMatched = true
			}
		}
	}
	return baseMatched, specMatched
}

func qualArgMatches(want, arg string) bool {
	if arg == want {
		return true
	}
	if want == "s/" && strings.Contains(arg, "s/") {
		return true
	}
	// Combined single-letter short flag, e.g. want "-r" matching "-rn" or "-o" matching "-eo".
	if len(want) == 2 && want[0] == '-' && isASCIILetterOrDigit(want[1]) {
		if len(arg) >= 2 && arg[0] == '-' && !strings.HasPrefix(arg, "--") && strings.IndexByte(arg[1:], want[1]) >= 0 {
			return true
		}
	}
	// Multi-letter short flag prefix, e.g. want "-Qdt" matching "-Qdtq" or "-i" matching "-i.bak".
	if len(want) >= 2 && want[0] == '-' && !strings.HasPrefix(want, "--") && strings.HasPrefix(arg, want) {
		return true
	}
	// Key=value forms, e.g. want "--level" matching "--level=2" or "OFS" matching "OFS=,".
	if strings.HasPrefix(arg, want+"=") {
		return true
	}
	return false
}

func isASCIILetterOrDigit(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// splitCmdSegments splits a shell line on unquoted ;, |, ||, &&, and
// background-job & (leaving redirections like 2>&1 and &> intact).
func splitCmdSegments(line string) []string {
	var segs []string
	var cur strings.Builder
	inSingle, inDouble, esc := false, false, false
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			segs = append(segs, s)
		}
		cur.Reset()
	}
	for i := 0; i < len(line); i++ {
		c := line[i]
		if esc {
			cur.WriteByte(c)
			esc = false
			continue
		}
		if c == '\\' && !inSingle {
			cur.WriteByte(c)
			esc = true
			continue
		}
		if c == '\'' && !inDouble {
			inSingle = !inSingle
			cur.WriteByte(c)
			continue
		}
		if c == '"' && !inSingle {
			inDouble = !inDouble
			cur.WriteByte(c)
			continue
		}
		if !inSingle && !inDouble {
			switch c {
			case ';':
				flush()
				continue
			case '|':
				flush()
				if i+1 < len(line) && line[i+1] == '|' {
					i++
				}
				continue
			case '&':
				if i+1 < len(line) && line[i+1] == '&' {
					flush()
					i++
					continue
				}
				prevGt := i > 0 && line[i-1] == '>'
				nextGt := i+1 < len(line) && line[i+1] == '>'
				if !prevGt && !nextGt {
					flush()
					continue
				}
			}
		}
		cur.WriteByte(c)
	}
	flush()
	return segs
}

// extractSubshells returns the inner command strings of $(...) expansions
// outside single quotes.
func extractSubshells(line string) []string {
	var out []string
	inSingle := false
	for i := 0; i < len(line); i++ {
		if line[i] == '\'' {
			inSingle = !inSingle
			continue
		}
		if !inSingle && line[i] == '$' && i+1 < len(line) && line[i+1] == '(' {
			depth := 1
			j := i + 2
			for j < len(line) && depth > 0 {
				switch line[j] {
				case '(':
					depth++
				case ')':
					depth--
				}
				j++
			}
			if depth == 0 {
				if inner := strings.TrimSpace(line[i+2 : j-1]); inner != "" {
					out = append(out, inner)
				}
				i = j - 1
			}
		}
	}
	return out
}

func cmdHeadAndArgs(seg string) (head string, args []string, raw []string) {
	toks := shellWords(seg)
	skipFlags := false
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t == "" {
			continue
		}
		if skipFlags && strings.HasPrefix(t, "-") {
			continue
		}
		skipFlags = false
		if isEnvAssign(t) {
			continue
		}
		switch t {
		case "sudo", "env":
			skipFlags = true
			continue
		case "nohup", "time", "builtin", "!":
			continue
		case "command":
			if i+1 < len(toks) && !strings.HasPrefix(toks[i+1], "-") {
				continue
			}
		}
		return normalizeHead(t), toks[i+1:], toks
	}
	return "", nil, toks
}
