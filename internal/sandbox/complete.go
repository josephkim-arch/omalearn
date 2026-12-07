package sandbox

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
)

const maxCompletions = 64

// Completion is the result of tab-completing a practice-shell command line.
type Completion struct {
	Lines  []string // full replacement lines, capped at 64
	Names  []string // short display names (e.g. "mkdir", "notes/"), same order
	Total  int      // total matches before the 64 cap
	Cmd    bool     // command-name completion: single match gets a trailing space
	Common string   // rune-safe common prefix across the full uncapped match set
}

// sandboxPathDirs matches the fixed PATH set inside bwrap (sandbox.go).
// Completion never reads host os.Getenv("PATH") and never spawns bwrap.
var sandboxPathDirs = []string{"/usr/local/bin", "/usr/bin"}

// sandboxROBindPrefixes are the read-only host paths exposed inside bwrap.
var sandboxROBindPrefixes = []string{"/bin", "/etc", "/lib", "/lib64", "/sbin", "/usr"}

// sandboxRootDirs are the top-level directories exposed at "/" in the sandbox.
var sandboxRootDirs = []string{"bin", "etc", "home", "lib", "lib64", "sbin", "usr"}

// bashBuiltins is the sorted list of bash builtins from `bash -c 'compgen -b'`
// on this machine, excluding punctuation names (`.`, `:`, `[`).
var bashBuiltins = []string{
	"alias", "bg", "bind", "break", "builtin", "caller", "cd", "command",
	"compgen", "complete", "compopt", "continue", "declare", "dirs", "disown",
	"echo", "enable", "eval", "exec", "exit", "export", "false", "fc", "fg",
	"getopts", "hash", "help", "history", "jobs", "kill", "let", "local",
	"logout", "mapfile", "popd", "printf", "pushd", "pwd", "read", "readarray",
	"readonly", "return", "set", "shift", "shopt", "source", "suspend", "test",
	"times", "trap", "true", "type", "typeset", "ulimit", "umask", "unalias",
	"unset", "wait",
}

// bashKeywords is the sorted list of bash keywords from `bash -c 'compgen -k'`
// on this machine, excluding punctuation names (`!`, `[[`, `]]`, `{`, `}`).
var bashKeywords = []string{
	"case", "coproc", "do", "done", "elif", "else", "esac", "fi", "for",
	"function", "if", "in", "select", "then", "time", "until", "while",
}

var (
	shellBuiltins   []string
	shellBuiltinSet map[string]bool
)

func init() {
	shellBuiltinSet = make(map[string]bool, len(bashBuiltins)+len(bashKeywords))
	shellBuiltins = make([]string, 0, len(bashBuiltins)+len(bashKeywords))
	for _, w := range bashBuiltins {
		if !shellBuiltinSet[w] {
			shellBuiltinSet[w] = true
			shellBuiltins = append(shellBuiltins, w)
		}
	}
	for _, w := range bashKeywords {
		if !shellBuiltinSet[w] {
			shellBuiltinSet[w] = true
			shellBuiltins = append(shellBuiltins, w)
		}
	}
	sort.Strings(shellBuiltins)
}

var (
	commandsOnce sync.Once
	commandsList []string
	commandsSet  map[string]bool
)

func loadCommands() {
	commandsOnce.Do(func() {
		seen := make(map[string]bool, 4096)
		for _, dir := range sandboxPathDirs {
			ents, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range ents {
				// Use dirent type only — zero per-file stat calls.
				typ := e.Type()
				if typ.IsDir() || (!typ.IsRegular() && typ&os.ModeSymlink == 0) {
					continue
				}
				name := e.Name()
				if !isValidCmdToken(name) {
					continue
				}
				seen[name] = true
			}
		}
		list := make([]string, 0, len(seen))
		for name := range seen {
			list = append(list, name)
		}
		sort.Strings(list)
		commandsList = list
		commandsSet = seen
	})
}

// Commands returns the sorted command names on the sandbox PATH
// (/usr/local/bin and /usr/bin), cached via sync.Once.
func Commands() []string {
	loadCommands()
	return slices.Clone(commandsList)
}

// IsCommand reports whether name is a known bash builtin/keyword or executable
// on the sandbox PATH (no Box required).
func IsCommand(name string) bool {
	if name == "" {
		return false
	}
	if shellBuiltinSet[name] {
		return true
	}
	loadCommands()
	return commandsSet[name]
}

// isValidCmdToken matches ^[A-Za-z0-9][A-Za-z0-9._+-]*$.
func isValidCmdToken(s string) bool {
	if s == "" {
		return false
	}
	b := s[0]
	if !((b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')) {
		return false
	}
	for i := 1; i < len(s); i++ {
		b = s[i]
		if !((b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') ||
			b == '.' || b == '_' || b == '+' || b == '-') {
			return false
		}
	}
	return true
}

func isKnownCommand(name string) bool {
	if !isValidCmdToken(name) {
		return false
	}
	if shellBuiltinSet[name] {
		return true
	}
	loadCommands()
	return commandsSet[name]
}

// CompleteLine returns tab completions for line, completing either command
// names (when the last word is in command position) or sandbox filesystem
// paths otherwise. lessonCmds are ranked first when in command position.
func (b *Box) CompleteLine(line string, lessonCmds []string) Completion {
	scan := scanLine(line)
	if scan.cmdPos {
		return completeCommands(line[:scan.wordStart], scan.word, lessonCmds)
	}
	lines, names, common := b.completePaths(line, scan)
	return buildCompletion(lines, names, common, false)
}

// Complete returns path tab completions for the last word of line, staying
// strictly within the sandbox filesystem (home dir and read-only binds).
func (b *Box) Complete(line string) []string {
	scan := scanLine(line)
	lines, _, _ := b.completePaths(line, scan)
	return lines
}

func completeCommands(prefix, word string, lessonCmds []string) Completion {
	loadCommands()
	seen := make(map[string]bool)
	var allNames []string

	// Tier 1: lesson heads (valid command tokens that exist as builtin, keyword, or on sandbox PATH).
	for _, c := range lessonCmds {
		if !isKnownCommand(c) || !strings.HasPrefix(c, word) || seen[c] {
			continue
		}
		seen[c] = true
		allNames = append(allNames, c)
	}

	// Empty word in command position offers lesson heads only.
	if word != "" {
		// Tier 2: static bash builtins and keywords.
		for _, b := range shellBuiltins {
			if !strings.HasPrefix(b, word) || seen[b] {
				continue
			}
			seen[b] = true
			allNames = append(allNames, b)
		}

		// Tier 3: sandbox PATH (/usr/local/bin and /usr/bin).
		idx := sort.SearchStrings(commandsList, word)
		for idx < len(commandsList) && strings.HasPrefix(commandsList[idx], word) {
			name := commandsList[idx]
			if !seen[name] {
				seen[name] = true
				allNames = append(allNames, name)
			}
			idx++
		}
	}

	total := len(allNames)
	if total == 0 {
		return Completion{Cmd: true}
	}
	common := prefix + commonPrefixStrings(allNames)
	shown := allNames
	if len(shown) > maxCompletions {
		shown = shown[:maxCompletions]
	}
	lines := make([]string, len(shown))
	names := make([]string, len(shown))
	for i, name := range shown {
		lines[i] = prefix + name
		names[i] = name
	}
	return Completion{
		Lines:  lines,
		Names:  names,
		Total:  total,
		Cmd:    true,
		Common: common,
	}
}

func buildCompletion(lines, names []string, common string, cmd bool) Completion {
	total := len(lines)
	if total == 0 {
		return Completion{Cmd: cmd}
	}
	if len(lines) > maxCompletions {
		lines = lines[:maxCompletions]
		names = names[:maxCompletions]
	}
	return Completion{
		Lines:  lines,
		Names:  names,
		Total:  total,
		Cmd:    cmd,
		Common: common,
	}
}

// ── command-position & path-word scanner ────────────────────────

type segState struct {
	hasCmd      bool
	wrapper     string
	wantFlagArg bool
	endOpts     bool
	wantRedir   bool
}

func isWrapperWord(w string) bool {
	switch w {
	case "sudo", "env", "command", "exec", "nohup", "time", "builtin", "!":
		return true
	}
	return false
}

func wrapperFlagTakesArg(wrapper, flag string) bool {
	if strings.Contains(flag, "=") {
		return false
	}
	switch wrapper {
	case "sudo":
		switch flag {
		case "-u", "-g", "-C", "-D", "-p", "-R", "-T", "-U",
			"--user", "--group", "--close-from", "--chdir",
			"--prompt", "--chroot", "--command-timeout", "--other-user":
			return true
		}
	case "env":
		switch flag {
		case "-C", "-u", "-a", "-S",
			"--chdir", "--unset", "--argv0", "--split-string", "--env0-from":
			return true
		}
	case "exec":
		return flag == "-a"
	}
	return false
}

// isEnvAssign reports whether raw starts with an unquoted POSIX NAME= prefix.
func isEnvAssign(raw string) bool {
	eq := strings.IndexByte(raw, '=')
	if eq <= 0 {
		return false
	}
	for i := 0; i < eq; i++ {
		c := raw[i]
		isLetter := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 {
			if !isLetter {
				return false
			}
		} else if !isLetter && !isDigit {
			return false
		}
	}
	return true
}

func (st *segState) acceptWord(raw, val string, wasQuoted bool) {
	if st.hasCmd {
		return
	}
	if st.wantRedir {
		st.wantRedir = false
		return
	}
	if st.wantFlagArg {
		st.wantFlagArg = false
		return
	}
	if st.wrapper != "" && !st.endOpts && !wasQuoted {
		if val == "--" {
			st.endOpts = true
			return
		}
		if strings.HasPrefix(val, "-") {
			if wrapperFlagTakesArg(st.wrapper, val) {
				st.wantFlagArg = true
			}
			return
		}
	}
	if (st.wrapper == "" || st.wrapper == "env" || st.wrapper == "sudo") && isEnvAssign(raw) {
		return
	}
	if !wasQuoted && isWrapperWord(val) {
		st.wrapper = val
		st.wantFlagArg = false
		st.endOpts = false
		return
	}
	st.hasCmd = true
	st.wrapper = ""
	st.wantFlagArg = false
	st.endOpts = false
}

type scanResult struct {
	cmdPos    bool
	wordStart int
	word      string
	pathStart int
	quote     byte // 0, '\'' or '"' if the current path word is inside an open quote
	blocked   bool // dangling trailing escape or closed quote inside current word
}

// scanLine makes one forward pass over line honoring single/double quotes and
// backslash escapes to decide whether the last word is in command position and
// locate the start/quoting of the word to replace.
func scanLine(line string) scanResult {
	var (
		seg        segState
		stack      []segState
		inSingle   bool
		inDouble   bool
		esc        bool
		inBacktick bool

		inWord            bool
		wordStart         int
		wordQuoted        bool
		closedQuoteInWord bool
		pathStart         int
		pathQuote         byte
		seenSlash         bool
		seenEq            bool
		allDigits         = true
		wordBuf           strings.Builder
	)

	resetWord := func(nextPos int) {
		inWord = false
		wordStart = nextPos
		wordQuoted = false
		closedQuoteInWord = false
		pathStart = nextPos
		pathQuote = 0
		seenSlash = false
		seenEq = false
		allDigits = true
		wordBuf.Reset()
	}

	flushWord := func(endPos int) {
		if !inWord {
			return
		}
		seg.acceptWord(line[wordStart:endPos], wordBuf.String(), wordQuoted)
		resetWord(endPos)
	}

	flushWordIfNotFD := func(endPos int) {
		if !inWord {
			return
		}
		if allDigits && !wordQuoted {
			resetWord(endPos)
			return
		}
		flushWord(endPos)
	}

	for i := 0; i < len(line); i++ {
		c := line[i]
		if esc {
			esc = false
			wordBuf.WriteByte(c)
			allDigits = false
			continue
		}
		if inSingle {
			if c == '\'' {
				inSingle = false
				closedQuoteInWord = true
				pathQuote = 0
			} else {
				wordBuf.WriteByte(c)
			}
			continue
		}
		if inDouble {
			if c == '\\' {
				if i+1 == len(line) {
					esc = true
					continue
				}
				nx := line[i+1]
				if nx == '"' || nx == '\\' || nx == '$' || nx == '`' {
					esc = true
					continue
				}
				wordBuf.WriteByte(c)
				continue
			}
			if c == '"' {
				inDouble = false
				closedQuoteInWord = true
				pathQuote = 0
				continue
			}
			wordBuf.WriteByte(c)
			continue
		}

		switch c {
		case ' ', '\t':
			flushWord(i)
			resetWord(i + 1)
			continue
		case '\\':
			if !inWord {
				inWord = true
				wordStart = i
			}
			wordQuoted = true
			allDigits = false
			esc = true
			continue
		case '\'':
			if !inWord {
				inWord = true
				wordStart = i
			}
			if i == pathStart && !closedQuoteInWord {
				pathStart = i + 1
				pathQuote = '\''
			}
			inSingle = true
			wordQuoted = true
			allDigits = false
			continue
		case '"':
			if !inWord {
				inWord = true
				wordStart = i
			}
			if i == pathStart && !closedQuoteInWord {
				pathStart = i + 1
				pathQuote = '"'
			}
			inDouble = true
			wordQuoted = true
			allDigits = false
			continue
		case '|':
			flushWord(i)
			seg = segState{}
			if i+1 < len(line) && (line[i+1] == '|' || line[i+1] == '&') {
				i++
			}
			resetWord(i + 1)
			continue
		case ';':
			flushWord(i)
			seg = segState{}
			if i+1 < len(line) && line[i+1] == ';' {
				i++
			}
			resetWord(i + 1)
			continue
		case '&':
			if i+1 < len(line) && line[i+1] == '&' {
				flushWord(i)
				seg = segState{}
				i++
				resetWord(i + 1)
				continue
			}
			if i+1 < len(line) && line[i+1] == '>' {
				// Redirection (&> or &>>), NOT background separator &.
				flushWord(i)
				i++
				if i+1 < len(line) && line[i+1] == '>' {
					i++
				}
				seg.wantRedir = true
				resetWord(i + 1)
				continue
			}
			// Standalone & (background separator) starts a new segment.
			flushWord(i)
			seg = segState{}
			resetWord(i + 1)
			continue
		case '>', '<':
			if i+1 < len(line) && line[i+1] == '(' {
				// Process substitution <(...) or >(...).
				flushWord(i)
				stack = append(stack, seg)
				seg = segState{}
				i++
				resetWord(i + 1)
				continue
			}
			flushWordIfNotFD(i)
			if c == '>' {
				if i+1 < len(line) && (line[i+1] == '>' || line[i+1] == '&' || line[i+1] == '|') {
					i++
				}
			} else if i+1 < len(line) && (line[i+1] == '<' || line[i+1] == '&' || line[i+1] == '>') {
				i++
				if line[i] == '<' && i+1 < len(line) && line[i+1] == '<' {
					i++
				}
			}
			seg.wantRedir = true
			resetWord(i + 1)
			continue
		case '$':
			if i+1 < len(line) && line[i+1] == '(' && !(i+2 < len(line) && line[i+2] == '(') {
				flushWord(i)
				stack = append(stack, seg)
				seg = segState{}
				i++
				resetWord(i + 1)
				continue
			}
		case '(':
			flushWord(i)
			stack = append(stack, seg)
			seg = segState{}
			resetWord(i + 1)
			continue
		case ')':
			flushWord(i)
			if len(stack) > 0 {
				seg = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if seg.wantRedir {
					seg.wantRedir = false
				} else {
					seg.hasCmd = true
				}
			}
			resetWord(i + 1)
			continue
		case '`':
			flushWord(i)
			if !inBacktick {
				stack = append(stack, seg)
				seg = segState{}
				inBacktick = true
			} else {
				if len(stack) > 0 {
					seg = stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					if seg.wantRedir {
						seg.wantRedir = false
					} else {
						seg.hasCmd = true
					}
				}
				inBacktick = false
			}
			resetWord(i + 1)
			continue
		}

		if !inWord {
			inWord = true
			wordStart = i
		}
		if c < '0' || c > '9' {
			allDigits = false
		}
		if c == '/' {
			seenSlash = true
		}
		if c == '=' && !seenSlash && !seenEq && !closedQuoteInWord {
			seenEq = true
			pathStart = i + 1
		}
		wordBuf.WriteByte(c)
	}

	rawWord := line[wordStart:]
	cmdPos := !inSingle && !inDouble && !esc && !wordQuoted &&
		!seg.hasCmd && !seg.wantFlagArg && !seg.wantRedir &&
		!strings.ContainsAny(rawWord, "/=")
	if cmdPos && len(rawWord) > 0 {
		switch rawWord[0] {
		case '-', '$', '~', '.':
			cmdPos = false
		}
	}
	blocked := esc || (closedQuoteInWord && !inSingle && !inDouble)
	return scanResult{
		cmdPos:    cmdPos,
		wordStart: wordStart,
		word:      rawWord,
		pathStart: pathStart,
		quote:     pathQuote,
		blocked:   blocked,
	}
}

// ── sandbox-confined path completion (R2 + R8) ──────────────────

func isSandboxROBind(virtDir string) bool {
	for _, p := range sandboxROBindPrefixes {
		if virtDir == p || strings.HasPrefix(virtDir, p+"/") {
			return true
		}
	}
	return false
}

func evalOrClean(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return filepath.Clean(r)
	}
	return filepath.Clean(p)
}

func pathWithin(p, base string) bool {
	p = filepath.Clean(p)
	base = filepath.Clean(base)
	if base == string(filepath.Separator) {
		return false
	}
	return p == base || strings.HasPrefix(p, base+string(filepath.Separator))
}

func isResolvedSandboxROBind(realDir string) bool {
	for _, p := range sandboxROBindPrefixes {
		if pathWithin(realDir, evalOrClean(p)) {
			return true
		}
	}
	return false
}

// splitRawPath splits raw at the last unescaped '/', returning the raw
// directory prefix (including '/') and the raw base fragment.
func splitRawPath(raw string, quote byte) (rawDir, rawBase string) {
	lastSlash := -1
	esc := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if esc {
			esc = false
			continue
		}
		if c == '\\' {
			if quote == 0 {
				esc = true
				continue
			}
			if quote == '"' && i+1 < len(raw) {
				nx := raw[i+1]
				if nx == '"' || nx == '\\' || nx == '$' || nx == '`' {
					esc = true
					continue
				}
			}
		}
		if c == '/' {
			lastSlash = i
		}
	}
	if lastSlash < 0 {
		return "", raw
	}
	return raw[:lastSlash+1], raw[lastSlash+1:]
}

func unescapePath(raw string, quote byte) string {
	if quote == '\'' {
		return raw
	}
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '\\' && i+1 < len(raw) {
			nx := raw[i+1]
			if quote == 0 || (quote == '"' && (nx == '"' || nx == '\\' || nx == '$' || nx == '`')) {
				b.WriteByte(nx)
				i++
				continue
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}

func needsUnquotedEscape(c byte) bool {
	switch c {
	case ' ', '\t', '\'', '"', '\\', '|', '&', ';', '(', ')', '<', '>', '$', '`', '*', '?', '[', ']', '{', '}', '#', '!':
		return true
	}
	return false
}

func formatPathEntry(name string, isDir bool, quote byte, closeQuote bool) string {
	var b strings.Builder
	b.Grow(len(name) + 4)
	switch quote {
	case 0:
		for i := 0; i < len(name); i++ {
			c := name[i]
			if needsUnquotedEscape(c) || (i == 0 && c == '~') {
				b.WriteByte('\\')
			}
			b.WriteByte(c)
		}
		if isDir {
			b.WriteByte('/')
		}
	case '"':
		for i := 0; i < len(name); i++ {
			c := name[i]
			if c == '"' || c == '\\' || c == '$' || c == '`' {
				b.WriteByte('\\')
			}
			b.WriteByte(c)
		}
		if isDir {
			b.WriteByte('/')
		} else if closeQuote {
			b.WriteByte('"')
		}
	case '\'':
		for i := 0; i < len(name); i++ {
			c := name[i]
			if c == '\'' {
				b.WriteString(`'\''`)
			} else {
				b.WriteByte(c)
			}
		}
		if isDir {
			b.WriteByte('/')
		} else if closeQuote {
			b.WriteByte('\'')
		}
	}
	return b.String()
}

// trimDanglingEscape strips an unpaired trailing backslash produced when the
// common prefix of two escaped paths splits an escape sequence (e.g. "\ " vs "\!").
func trimDanglingEscape(s string, quote byte) string {
	if quote == '\'' {
		return s
	}
	bs := 0
	for i := len(s) - 1; i >= 0 && s[i] == '\\'; i-- {
		bs++
	}
	if bs%2 == 1 {
		return s[:len(s)-1]
	}
	return s
}

func (b *Box) completePaths(line string, scan scanResult) (lines, names []string, common string) {
	if b == nil || scan.blocked {
		return nil, nil, ""
	}
	rawPath := line[scan.pathStart:]
	rawDir, rawBase := splitRawPath(rawPath, scan.quote)
	dir := unescapePath(rawDir, scan.quote)
	base := unescapePath(rawBase, scan.quote)

	var virtDir string
	switch {
	case scan.quote == 0 && strings.HasPrefix(dir, "~/"):
		virtDir = filepath.Clean(Home + "/" + dir[2:])
	case strings.HasPrefix(dir, "/"):
		virtDir = filepath.Clean(dir)
	default:
		virtCwd := Home
		if c := b.Cwd(); c != "" {
			if strings.HasPrefix(c, "/") {
				virtCwd = c
			} else {
				virtCwd = Home + "/" + c
			}
		}
		virtDir = filepath.Clean(virtCwd + "/" + dir)
	}

	prefix := line[:scan.pathStart] + rawDir
	switch {
	case virtDir == "/":
		for _, n := range sandboxRootDirs {
			if strings.HasPrefix(n, base) {
				lines = append(lines, prefix+formatPathEntry(n, true, scan.quote, true))
				names = append(names, n+"/")
			}
		}
		return lines, names, commonPrefixStrings(lines)
	case virtDir == "/home":
		if strings.HasPrefix("learner", base) {
			l := prefix + formatPathEntry("learner", true, scan.quote, true)
			return []string{l}, []string{"learner/"}, l
		}
		return nil, nil, ""
	}

	var hostDir string
	switch {
	case virtDir == Home:
		hostDir = b.HomeDir()
	case strings.HasPrefix(virtDir, Home+"/"):
		hostDir = filepath.Join(b.HomeDir(), strings.TrimPrefix(virtDir, Home+"/"))
	case isSandboxROBind(virtDir):
		hostDir = virtDir
	default:
		return nil, nil, ""
	}

	realDir, err := filepath.EvalSymlinks(hostDir)
	if err != nil {
		return nil, nil, ""
	}
	realDir = filepath.Clean(realDir)
	realHome := evalOrClean(b.HomeDir())
	if !pathWithin(realDir, realHome) && !isResolvedSandboxROBind(realDir) {
		return nil, nil, ""
	}

	ents, err := os.ReadDir(realDir)
	if err != nil {
		return nil, nil, ""
	}
	type pair struct {
		line     string
		unclosed string
		name     string
	}
	var pairs []pair
	for _, e := range ents {
		n := e.Name()
		if !strings.HasPrefix(n, base) || (strings.HasPrefix(n, ".") && !strings.HasPrefix(base, ".")) {
			continue
		}
		isDir := e.IsDir()
		disp := n
		if isDir {
			disp += "/"
		}
		pairs = append(pairs, pair{
			line:     prefix + formatPathEntry(n, isDir, scan.quote, true),
			unclosed: prefix + formatPathEntry(n, isDir, scan.quote, false),
			name:     disp,
		})
	}
	if len(pairs) == 0 {
		return nil, nil, ""
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].name < pairs[j].name })
	lines = make([]string, len(pairs))
	names = make([]string, len(pairs))
	for i, p := range pairs {
		lines[i] = p.line
		names[i] = p.name
	}
	if len(pairs) == 1 {
		return lines, names, lines[0]
	}
	unclosed := make([]string, len(pairs))
	for i, p := range pairs {
		unclosed[i] = p.unclosed
	}
	return lines, names, trimDanglingEscape(commonPrefixStrings(unclosed), scan.quote)
}

func commonPrefixStrings(ss []string) string {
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
