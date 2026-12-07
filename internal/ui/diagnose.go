package ui

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/sandbox"
)

// exploreHeads are common read-only / inspection commands learners use while
// poking around the sandbox. A failed run of one of these isn't penalized as
// an attempt unless every head in the step's answer is also in this set.
var exploreHeads = map[string]bool{
	"ls":    true,
	"cat":   true,
	"pwd":   true,
	"cd":    true,
	"echo":  true,
	"head":  true,
	"tail":  true,
	"file":  true,
	"stat":  true,
	"tree":  true,
	"man":   true,
	"help":  true,
	"type":  true,
	"which": true,
	"less":  true,
}

// isAttempt reports whether cmdLine appears to be an attempt at answer rather
// than an unrelated exploratory command (like `ls` or `cat` while inspecting
// the sandbox). It compares command heads across pipes and chains, ignoring
// leading env assignments and wrappers (sudo, command, env, etc.).
func isAttempt(cmdLine, answer string) bool {
	ansHeads := commandHeads(answer)
	if len(ansHeads) == 0 {
		return true
	}
	cmdHeads := commandHeads(cmdLine)
	if len(cmdHeads) == 0 {
		return false
	}
	allAnsExplore := true
	want := make(map[string]bool, len(ansHeads))
	for _, h := range ansHeads {
		want[h] = true
		if !exploreHeads[h] {
			allAnsExplore = false
		}
	}
	for _, h := range cmdHeads {
		if want[h] && (allAnsExplore || !exploreHeads[h]) {
			return true
		}
	}
	return false
}

// commandHeads returns the command word of each piped or chained segment in
// line, ignoring leading env assignments and command wrappers.
func commandHeads(line string) []string {
	var heads []string
	for _, seg := range splitShellSegments(line) {
		if h := segmentHead(seg); h != "" {
			heads = append(heads, h)
		}
	}
	return heads
}

// splitShellSegments splits line on unquoted shell operators (&&, ||, |, ;).
func splitShellSegments(line string) []string {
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
			}
		}
		cur.WriteByte(c)
	}
	flush()
	return segs
}

// shellWords splits a single command segment into words, honoring quotes and
// backslash escapes.
func shellWords(seg string) []string {
	var words []string
	var cur strings.Builder
	inSingle, inDouble, esc, has := false, false, false, false
	flush := func() {
		if has {
			words = append(words, cur.String())
			cur.Reset()
			has = false
		}
	}
	for i := 0; i < len(seg); i++ {
		c := seg[i]
		if esc {
			cur.WriteByte(c)
			esc, has = false, true
			continue
		}
		if c == '\\' && !inSingle {
			esc, has = true, true
			continue
		}
		if c == '\'' && !inDouble {
			inSingle, has = !inSingle, true
			continue
		}
		if c == '"' && !inSingle {
			inDouble, has = !inDouble, true
			continue
		}
		if !inSingle && !inDouble && (c == ' ' || c == '\t' || c == '\n') {
			flush()
			continue
		}
		cur.WriteByte(c)
		has = true
	}
	flush()
	return words
}

// isEnvAssign reports whether tok looks like NAME=value.
func isEnvAssign(tok string) bool {
	eq := strings.IndexByte(tok, '=')
	if eq <= 0 {
		return false
	}
	for i := 0; i < eq; i++ {
		c := tok[i]
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || (i > 0 && c >= '0' && c <= '9')
		if !ok {
			return false
		}
	}
	return true
}

func normalizeHead(tok string) string {
	// Keep relative script invocations like "./run.sh" intact, but normalize
	// absolute paths like "/usr/bin/ls" to "ls".
	if strings.HasPrefix(tok, "/") {
		return path.Base(tok)
	}
	return tok
}

func segmentHead(seg string) string {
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
		return normalizeHead(t)
	}
	return ""
}

// osaDistance returns the rune-level Optimal String Alignment
// (restricted Damerau-Levenshtein) distance between a and b, where an
// adjacent transposition counts as 1 edit.
func osaDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	m, n := len(ra), len(rb)
	if m == 0 {
		return n
	}
	if n == 0 {
		return m
	}
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
		dp[i][0] = i
	}
	for j := range dp[0] {
		dp[0][j] = j
	}
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			v := min(dp[i-1][j]+1, min(dp[i][j-1]+1, dp[i-1][j-1]+cost))
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				v = min(v, dp[i-2][j-2]+1)
			}
			dp[i][j] = v
		}
	}
	return dp[m][n]
}

func isAnagram(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	if len(ra) != len(rb) {
		return false
	}
	slices.Sort(ra)
	slices.Sort(rb)
	return slices.Equal(ra, rb)
}

// missingCommandName extracts the missing command name from bash's
// "command not found" output, falling back to cmdLine's first head.
func missingCommandName(cmdLine, out string) string {
	for _, line := range strings.Split(out, "\n") {
		low := strings.ToLower(line)
		idx := strings.Index(low, ": command not found")
		if idx < 0 {
			idx = strings.Index(low, "command not found")
		}
		if idx <= 0 {
			continue
		}
		prefix := strings.TrimSpace(line[:idx])
		if sep := strings.LastIndex(prefix, ": "); sep >= 0 {
			prefix = strings.TrimSpace(prefix[sep+2:])
		}
		prefix = strings.Trim(prefix, "'\"` ")
		if prefix != "" {
			return prefix
		}
	}
	if heads := commandHeads(cmdLine); len(heads) > 0 {
		return heads[0]
	}
	if f := strings.Fields(cmdLine); len(f) > 0 {
		return f[0]
	}
	return ""
}

// closestCmd finds the closest command name in cmds using Optimal String
// Alignment distance (transposition = 1), allowing distance 1 on 2-letter
// commands and up to distance 2 on longer ones. Ties break by: (1) anagram
// of miss, (2) equal rune length, (3) lesson command order.
func closestCmd(miss string, cmds []lesson.Cmd) string {
	if miss == "" {
		return ""
	}
	mlen := len([]rune(miss))
	maxDist := 2
	if mlen <= 2 {
		maxDist = 1
	}
	seen := map[string]bool{}
	best, bestDist := "", maxDist+1
	bestAnag, bestEqLen := false, false
	better := func(d int, anag, eqLen bool) bool {
		if best == "" {
			return true
		}
		if d != bestDist {
			return d < bestDist
		}
		if anag != bestAnag {
			return anag
		}
		if eqLen != bestEqLen {
			return eqLen
		}
		return false
	}
	consider := func(cand string) {
		if cand == "" || cand == miss || seen[cand] {
			return
		}
		seen[cand] = true
		clen := len([]rune(cand))
		d := osaDistance(miss, cand)
		if d <= 0 || d > maxDist {
			return
		}
		if d >= max(mlen, clen) && !(d == 1 && mlen >= 2 && clen >= 2) {
			return
		}
		anag := isAnagram(miss, cand)
		eqLen := clen == mlen
		if better(d, anag, eqLen) {
			best, bestDist, bestAnag, bestEqLen = cand, d, anag, eqLen
		}
	}
	for _, c := range cmds {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			continue
		}
		if fields := strings.Fields(name); len(fields) > 0 {
			consider(fields[0])
		}
		consider(name)
	}
	return best
}

// looksLikeLocalScript reports whether a missing bare command looks like a
// local script (ends in .sh/.py, or matches a regular file in box's cwd)
// that should be invoked with ./.
func looksLikeLocalScript(box *sandbox.Box, miss string) bool {
	if miss == "" || miss == "." || miss == ".." || strings.Contains(miss, "/") {
		return false
	}
	if strings.HasSuffix(miss, ".sh") || strings.HasSuffix(miss, ".py") {
		return true
	}
	if box != nil {
		cwd := box.Cwd()
		if !strings.HasPrefix(cwd, "/") {
			if info, err := os.Stat(filepath.Join(box.HomeDir(), cwd, miss)); err == nil && !info.IsDir() {
				return true
			}
		}
	}
	return false
}

// diagnoseShellError classifies a non-zero practice-shell exit into a short,
// actionable hint without leaking the step's answer.
func diagnoseShellError(cmdLine, out string, code int, cmds []lesson.Cmd) string {
	return diagnoseShellErrorIn(nil, cmdLine, out, code, cmds)
}

func diagnoseShellErrorIn(box *sandbox.Box, cmdLine, out string, code int, cmds []lesson.Cmd) string {
	low := strings.ToLower(out)
	switch {
	case strings.Contains(low, "command not found") || (code == 127 && !strings.Contains(low, "no such file or directory")):
		miss := missingCommandName(cmdLine, out)
		if miss == "" {
			return "Command not found — check the spelling."
		}
		if looksLikeLocalScript(box, miss) {
			return "To run a local script, prefix it with ./ (e.g. ./script.sh)."
		}
		if sug := closestCmd(miss, cmds); sug != "" {
			return fmt.Sprintf("Command '%s' not found — did you mean '%s'?", miss, sug)
		}
		return fmt.Sprintf("Command '%s' not found — check the spelling.", miss)
	case strings.Contains(low, "no such file or directory"):
		return "No such file or directory — check the path with ls."
	case strings.Contains(low, "permission denied"):
		return "Permission denied — check file permissions or use ./ for scripts."
	case strings.Contains(low, "invalid option") || strings.Contains(low, "unrecognized option"):
		cmd := ""
		if heads := commandHeads(cmdLine); len(heads) > 0 {
			cmd = heads[0]
		}
		if cmd != "" {
			return fmt.Sprintf("Invalid option — run '%s --help' to check the flags.", cmd)
		}
		return "Invalid option — run the command with '--help' to check the flags."
	case strings.Contains(low, "missing operand") || strings.Contains(low, "missing file operand") || strings.Contains(low, "missing destination file operand"):
		return "Missing argument — check what path or value the command expects."
	case code == 1:
		last := ""
		if heads := commandHeads(cmdLine); len(heads) > 0 {
			last = heads[len(heads)-1]
		}
		switch last {
		case "grep", "egrep", "fgrep":
			if strings.TrimSpace(out) == "" {
				return "No matching lines found (grep exits 1 when nothing matches)."
			}
		case "diff", "cmp":
			return "Files differ (exit 1) — check what the step asks for."
		case "test", "[", "[[":
			if strings.TrimSpace(out) == "" {
				return "Condition evaluated false (exit 1)."
			}
		}
		return fmt.Sprintf("Command failed (exit %d). Check the output above and try again.", code)
	default:
		return fmt.Sprintf("Command failed (exit %d). Check the output above and try again.", code)
	}
}

func hasLeadingSudo(cmd string) bool {
	for _, t := range shellWords(cmd) {
		if t == "" || isEnvAssign(t) {
			continue
		}
		return t == "sudo"
	}
	return false
}

// diagnoseTypeMiss gives targeted feedback for a wrong `type` step entry
// without revealing the expected flags or answer.
func diagnoseTypeMiss(expected, got string) string {
	expNorm := lesson.NormalizeCmd(expected)
	gotNorm := lesson.NormalizeCmd(got)
	expHead, gotHead := "", ""
	if hs := commandHeads(expNorm); len(hs) > 0 {
		expHead = hs[0]
	}
	if hs := commandHeads(gotNorm); len(hs) > 0 {
		gotHead = hs[0]
	}
	if expHead != "" && gotHead == expHead {
		expSudo := hasLeadingSudo(expNorm)
		gotSudo := hasLeadingSudo(gotNorm)
		if expSudo && !gotSudo {
			return "This command needs root privileges — try with sudo."
		}
		if !expSudo && gotSudo {
			return "No sudo needed for this command."
		}
		return fmt.Sprintf("Right command (%s) — check the flags or arguments.", gotHead)
	}
	if expHead != "" && gotHead != "" {
		d := osaDistance(expHead, gotHead)
		el, gl := len([]rune(expHead)), len([]rune(gotHead))
		if d > 0 && d <= 2 && (d < max(el, gl) || (d == 1 && el >= 2 && gl >= 2)) {
			return "Close — check the command spelling."
		}
	}
	return fmt.Sprintf("Not quite: %q isn't it. Edit it and try again.", got)
}
