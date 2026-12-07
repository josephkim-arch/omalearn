package ui

import (
	"strings"
	"sync"
	"testing"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
)

func TestCmdSearchRanking(t *testing.T) {
	cur := curriculum(t)
	idx := getCmdIndex(cur)
	if got := getCmdIndex(cur); got != idx {
		t.Fatalf("getCmdIndex did not return cached pointer")
	}

	// Concurrent cache access smoke test.
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := getCmdIndex(cur); got != idx {
				t.Errorf("concurrent getCmdIndex returned different pointer")
			}
			_ = idx.search("grep", nil)
		}()
	}
	wg.Wait()

	// Commands that exist as bare exact names must rank #1 at tierExactName;
	// commands that only appear with flags/subcommands (ps, ip, find, chmod,
	// git, systemctl, pacman) must rank #1 at tierFirstWord with matching base.
	exactExpected := map[string]bool{
		"tar": true, "ssh": true, "top": true, "rm": true,
		"cat": true, "man": true, "head": true, "jq": true,
		"grep": true, "ls": true, "cd": true,
	}
	queries := []string{
		"ps", "ip", "tar", "ssh", "top", "find", "rm", "cat", "man",
		"head", "jq", "grep", "ls", "cd", "chmod", "git", "systemctl", "pacman",
	}
	for _, q := range queries {
		hits := idx.search(q, nil)
		if len(hits) == 0 {
			t.Fatalf("search(%q) returned 0 hits", q)
		}
		first := hits[0]
		name := strings.ToLower(strings.TrimSpace(first.cmd.Name))
		base := strings.Fields(name)[0]
		if base != q {
			t.Errorf("search(%q) hit #1 = %q (base %q, tier %d), want base %q", q, first.cmd.Name, base, first.tier, q)
		}
		if exactExpected[q] {
			if name != q || first.tier != tierExactName {
				t.Errorf("search(%q) hit #1 = %q (tier %d), want exact name %q at tier %d", q, first.cmd.Name, first.tier, q, tierExactName)
			}
		} else if first.tier != tierFirstWord {
			t.Errorf("search(%q) hit #1 = %q (tier %d), want tierFirstWord (%d)", q, first.cmd.Name, first.tier, tierFirstWord)
		}
		for i := 1; i < len(hits); i++ {
			if hits[i].tier < hits[i-1].tier {
				t.Errorf("search(%q) tier not monotonic at %d: %q (tier %d) after %q (tier %d)",
					q, i, hits[i].cmd.Name, hits[i].tier, hits[i-1].cmd.Name, hits[i-1].tier)
				break
			}
		}
	}

	// Case-insensitivity, whitespace trimming, multi-word, whole-word, and fuzzy.
	cases := []struct {
		q        string
		wantName string
		wantTier int
	}{
		{"  PS  ", "ps aux", tierFirstWord},
		{"ln -s", "ln -s", tierExactName},
		{"GIT   LOG", "git log", tierExactName},
		{"tree", "eza --tree", tierNameWord},
		{"restart", "systemctl start/stop/restart", tierNameWord},
		{"git graph", "git log --graph", tierNameWord},
		{"jctl", "journalctl", tierFuzzyName},
		{"sctl", "systemctl status", tierFuzzyName},
		{"hctl", "hyprctl (queries)", tierFuzzyName},
		{"drel", "systemctl daemon-reload", tierFuzzyName},
	}
	for _, tc := range cases {
		hits := idx.search(tc.q, nil)
		if len(hits) == 0 {
			t.Fatalf("search(%q) returned 0 hits, want %q", tc.q, tc.wantName)
		}
		if hits[0].cmd.Name != tc.wantName || hits[0].tier != tc.wantTier {
			t.Errorf("search(%q) hit #1 = %q (tier %d), want %q (tier %d)",
				tc.q, hits[0].cmd.Name, hits[0].tier, tc.wantName, tc.wantTier)
		}
	}

	// Fuzzy matching must not drag in random noise for short queries or exact words.
	if hits := idx.search("jctl", nil); len(hits) != 2 {
		names := make([]string, len(hits))
		for i, h := range hits {
			names[i] = h.cmd.Name
		}
		t.Errorf("search(\"jctl\") returned %d hits (%v), want exactly 2 journalctl commands", len(hits), names)
	}
	for _, q := range []string{"ps", "ip", "rm", "cat", "tar", "top"} {
		for _, h := range idx.search(q, nil) {
			if h.tier == tierFuzzyName {
				t.Errorf("search(%q) produced unexpected fuzzy noise hit %q", q, h.cmd.Name)
			}
		}
	}
}

func TestCmdSearchHerePriority(t *testing.T) {
	cur := curriculum(t)
	idx := getCmdIndex(cur)

	// "status" ties at tierNameWord between "systemctl status" (earlier in curriculum)
	// and "git status" (later). With here = git-01-first-repo, "git status" wins.
	gitFirst := cur.Lesson("git-01-first-repo")
	if gitFirst == nil {
		t.Fatal("missing lesson git-01-first-repo")
	}
	plain := idx.search("status", nil)
	if len(plain) < 2 || plain[0].cmd.Name != "systemctl status" {
		t.Fatalf("search(\"status\", nil) hit #1 = %v, want systemctl status", plain)
	}
	inGit := idx.search("status", gitFirst)
	if len(inGit) < 2 {
		t.Fatalf("search(\"status\", git-01-first-repo) returned %d hits", len(inGit))
	}
	if inGit[0].cmd.Name != "git status" || !inGit[0].inHere {
		t.Errorf("search(\"status\", git-01-first-repo) hit #1 = %q (inHere=%v), want git status (inHere=true)",
			inGit[0].cmd.Name, inGit[0].inHere)
	}
	if inGit[1].cmd.Name != "systemctl status" || inGit[1].inHere {
		t.Errorf("search(\"status\", git-01-first-repo) hit #2 = %q (inHere=%v), want systemctl status (inHere=false)",
			inGit[1].cmd.Name, inGit[1].inHere)
	}

	// "reload" ties at tierNameWord between "systemctl daemon-reload" and "hyprctl reload".
	hyprCfg := cur.Lesson("hyprland-04-config")
	if hyprCfg == nil {
		t.Fatal("missing lesson hyprland-04-config")
	}
	inHypr := idx.search("reload", hyprCfg)
	if len(inHypr) < 2 || inHypr[0].cmd.Name != "hyprctl reload" || !inHypr[0].inHere {
		t.Errorf("search(\"reload\", hyprland-04-config) hit #1 = %+v, want hyprctl reload with inHere=true", inHypr[0])
	}

	// here tie-break must NEVER outrank a strictly better match tier.
	pipes := cur.Lesson("pipes-01-pipe")
	if pipes == nil {
		t.Fatal("missing lesson pipes-01-pipe")
	}
	psInPipes := idx.search("ps", pipes)
	if len(psInPipes) == 0 || psInPipes[0].cmd.Name != "ps aux" {
		t.Errorf("search(\"ps\", pipes-01-pipe) hit #1 = %v, want ps aux", psInPipes[0].cmd.Name)
	}

	// Empty query with here != nil preserves exact curriculum order and marks inHere.
	all := cur.AllCmds()
	emptyHere := idx.search("", gitFirst)
	if len(emptyHere) != len(all) {
		t.Fatalf("search(\"\", gitFirst) returned %d hits, want %d", len(emptyHere), len(all))
	}
	hereCount := 0
	for i, h := range emptyHere {
		if h.cmd != all[i] {
			t.Fatalf("empty query order mismatch at %d: got %q, want %q", i, h.cmd.Name, all[i].Name)
		}
		wantHere := all[i].Lesson == gitFirst
		if h.inHere != wantHere {
			t.Errorf("empty query hit %d (%q) inHere=%v, want %v", i, h.cmd.Name, h.inHere, wantHere)
		}
		if h.inHere {
			hereCount++
		}
	}
	if hereCount != len(gitFirst.Cmds) {
		t.Errorf("inHere count = %d, want %d", hereCount, len(gitFirst.Cmds))
	}
}

func TestCmdSearchEmptyAndZero(t *testing.T) {
	cur := curriculum(t)
	idx := getCmdIndex(cur)
	all := cur.AllCmds()

	if len(all) != 174 {
		t.Fatalf("curriculum AllCmds() = %d, want 174", len(all))
	}
	for _, q := range []string{"", "   ", "\t\n"} {
		hits := idx.search(q, nil)
		if len(hits) != 174 {
			t.Fatalf("search(%q) returned %d hits, want 174", q, len(hits))
		}
		for i, h := range hits {
			if h.cmd != all[i] {
				t.Fatalf("search(%q) mismatch at %d: got %q, want %q", q, i, h.cmd.Name, all[i].Name)
			}
			if h.inHere {
				t.Errorf("search(%q, nil) set inHere=true on %q", q, h.cmd.Name)
			}
		}
	}

	for _, gibberish := range []string{"xyzzy999", "qwertyuiop", "zzzz", "notarealcommand", "ps xyzzy999"} {
		if hits := idx.search(gibberish, nil); len(hits) != 0 {
			names := make([]string, len(hits))
			for i, h := range hits {
				names[i] = h.cmd.Name
			}
			t.Errorf("search(%q) returned %d hits (%v), want 0", gibberish, len(hits), names)
		}
	}

	// Nil safety.
	if got := getCmdIndex(nil).search("ls", nil); len(got) != 0 {
		t.Errorf("getCmdIndex(nil).search returned %d hits, want 0", len(got))
	}
	var nilIdx *cmdIndex
	if got := nilIdx.search("ls", nil); len(got) != 0 {
		t.Errorf("(*cmdIndex)(nil).search returned %d hits, want 0", len(got))
	}
}

func TestCmdSearchBoundaries(t *testing.T) {
	cur := curriculum(t)
	idx := getCmdIndex(cur)

	// 1. splitUsageMetavars separates uppercase placeholders from flags and $VARS.
	clean, mv := splitUsageMetavars("chmod -R MODE DIR")
	if !strings.Contains(clean, "-r") || strings.Contains(clean, "dir") || strings.Contains(clean, "mode") {
		t.Errorf("splitUsageMetavars(chmod -R MODE DIR) clean = %q", clean)
	}
	if mv != "mode dir" {
		t.Errorf("splitUsageMetavars(chmod -R MODE DIR) metavars = %q, want %q", mv, "mode dir")
	}
	cleanVar, mvVar := splitUsageMetavars("echo $PATH FILE")
	if !strings.Contains(cleanVar, "$path") || strings.Contains(mvVar, "path") || mvVar != "file" {
		t.Errorf("splitUsageMetavars(echo $PATH FILE) = (%q, %q), want $path kept and metavars='file'", cleanVar, mvVar)
	}

	// 2. "dir" excludes mid-word matches ("redirection", "redirects", "mkdir" in examples)
	// and ranks name -> meta -> metavar cleanly.
	nav := cur.Lesson("basics-01-navigate")
	if nav == nil {
		t.Fatal("missing lesson basics-01-navigate")
	}
	dirHits := idx.search("dir", nav)
	names := make([]string, len(dirHits))
	for i, h := range dirHits {
		names[i] = h.cmd.Name
	}
	if len(dirHits) != 25 {
		t.Errorf("search(\"dir\") returned %d hits (%v), want 25", len(dirHits), names)
	}
	banned := map[string]bool{
		"curl": true, "curl -I": true, "&&": true, "globs": true,
		"|": true, "> / >>": true, "<": true, "2> / 2>&1": true, "&> /dev/null": true,
		"$?": true, "||": true, ";": true, "tee": true, "xargs": true, "$( )": true,
	}
	for _, h := range dirHits {
		if banned[h.cmd.Name] {
			t.Errorf("search(\"dir\") included mid-word noise hit %q (tier %d)", h.cmd.Name, h.tier)
		}
		if h.cmd.Lesson != nil && h.cmd.Lesson.Track != nil && h.cmd.Lesson.Track.ID == "pipes" {
			t.Errorf("search(\"dir\") matched pipes-track command %q via 'Redirection'", h.cmd.Name)
		}
	}
	// First two are name matches (mkdir, rmdir); next three are this-lesson meta matches (pwd, ls, cd).
	if len(dirHits) >= 5 {
		if dirHits[0].cmd.Name != "mkdir" || dirHits[0].tier != tierNameSub ||
			dirHits[1].cmd.Name != "rmdir" || dirHits[1].tier != tierNameSub {
			t.Errorf("dirHits[0:2] = [(%q,t=%d), (%q,t=%d)], want mkdir/rmdir at tierNameSub",
				dirHits[0].cmd.Name, dirHits[0].tier, dirHits[1].cmd.Name, dirHits[1].tier)
		}
		wantHere := []string{"pwd", "ls", "cd"}
		for i, want := range wantHere {
			h := dirHits[2+i]
			if h.cmd.Name != want || !h.inHere || h.tier != tierMeta {
				t.Errorf("dirHits[%d] = (%q, inHere=%v, tier=%d), want (%q, true, tierMeta=%d)",
					2+i, h.cmd.Name, h.inHere, h.tier, want, tierMeta)
			}
		}
	}
	// Last three hits are placeholder-only matches at tierMetavar.
	if len(dirHits) >= 3 {
		wantMV := []string{"find -name", "find -size / -mtime", "tar"}
		tail := dirHits[len(dirHits)-3:]
		for i, want := range wantMV {
			if tail[i].cmd.Name != want || tail[i].tier != tierMetavar {
				t.Errorf("dirHits tail[%d] = (%q, tier=%d), want (%q, tierMetavar=%d)",
					i, tail[i].cmd.Name, tail[i].tier, want, tierMetavar)
			}
		}
	}
	if !(tierMeta < tierMetavar && tierMetavar < tierFuzzyName) {
		t.Fatalf("tier order invalid: meta=%d metavar=%d fuzzy=%d", tierMeta, tierMetavar, tierFuzzyName)
	}

	// 3. Symbol-prefixed queries preserve substring matches; "ls" drops mid-word "tools".
	countCases := []struct {
		q    string
		want int
	}{
		{"-p", 14},
		{"-r", 21},
		{"/etc", 6},
		{">", 10},
		{"$", 20},
		{"head", 8},
		{"ls", 12},
	}
	for _, tc := range countCases {
		got := idx.search(tc.q, nil)
		if len(got) != tc.want {
			gotNames := make([]string, len(got))
			for i, h := range got {
				gotNames[i] = h.cmd.Name
			}
			t.Errorf("search(%q) = %d hits (%v), want %d", tc.q, len(got), gotNames, tc.want)
		}
	}

	// 4. Multi-word queries handle tierMetavar without falling through to tierFuzzyName.
	tarDir := idx.search("tar dir", nil)
	if len(tarDir) == 0 || tarDir[0].cmd.Name != "tar" || tarDir[0].tier != tierMetavar {
		t.Errorf("search(\"tar dir\") = %+v, want tar at tierMetavar (%d)", tarDir, tierMetavar)
	}
	findDir := idx.search("find dir", nil)
	foundFindName := false
	for _, h := range findDir {
		if h.cmd.Name == "find -name" {
			foundFindName = true
			if h.tier != tierMetavar {
				t.Errorf("search(\"find dir\"): find -name tier = %d, want tierMetavar (%d)", h.tier, tierMetavar)
			}
		}
		if h.cmd.Name == "find -type" && h.tier != tierMeta {
			t.Errorf("search(\"find dir\"): find -type tier = %d, want tierMeta (%d)", h.tier, tierMeta)
		}
	}
	if !foundFindName {
		t.Errorf("search(\"find dir\") missing find -name: %+v", findDir)
	}
}

func TestFindCmdStep(t *testing.T) {
	cur := curriculum(t)

	findCmd := func(lessonID, cmdName string) (*lesson.Lesson, *lesson.Cmd) {
		t.Helper()
		l := cur.Lesson(lessonID)
		if l == nil {
			t.Fatalf("missing lesson %q", lessonID)
		}
		for i := range l.Cmds {
			if l.Cmds[i].Name == cmdName {
				return l, &l.Cmds[i]
			}
		}
		t.Fatalf("lesson %q has no cmd %q", lessonID, cmdName)
		return nil, nil
	}

	cases := []struct {
		lessonID string
		cmdName  string
		wantStep int
	}{
		// Basics
		{"basics-01-navigate", "pwd", 0},
		{"basics-01-navigate", "ls", 1},
		{"basics-01-navigate", "cd", 2},
		{"basics-02-files", "rm", 7},
		// Text / grep variants
		{"text-02-grep", "grep", 0},
		{"text-02-grep", "grep -r", 4},
		{"text-02-grep", "grep -E -o", 6},
		// Permissions / chmod variants
		{"perms-02-chmod", "chmod (symbolic)", 0},
		{"perms-02-chmod", "chmod -R", 5},
		{"perms-04-scripts-umask", "chmod +x", 1},
		// Pacman (do/type preferred over explore when matched)
		{"pacman-01-query", "pacman -Q", 3},
		{"pacman-02-install-remove", "pacman -S", 2},
		{"pacman-02-install-remove", "pacman -Syu", 3},
		{"pacman-02-install-remove", "pacman -Rns", 6},
		// Explore-only fallback when no do/type step uses the command
		{"system-03-network", "ip -br addr", 0},
		{"system-03-network", "ip route", 2},
		{"procs-04-monitor", "free", 2},
		{"procs-04-monitor", "top", 4},
		// Multi-command git lesson
		{"git-01-first-repo", "git config", 0},
		{"git-01-first-repo", "git init", 2},
		{"git-01-first-repo", "git status", 3},
		{"git-01-first-repo", "git add", 4},
		{"git-01-first-repo", "git commit", 5},
		{"git-01-first-repo", "git log", 7},
		// Background & separator handling
		{"procs-01-ps", "ps aux", 0},
		{"procs-01-ps", "pgrep", 4},
		{"procs-01-ps", "ps -o", 5},
		// Key=value qualifier
		{"sedawk-04-surgery", "awk -v OFS", 4},
		// Fallback to 0 when command is not executed in any step
		{"procs-04-monitor", "btop", 0},
	}

	for _, tc := range cases {
		l, c := findCmd(tc.lessonID, tc.cmdName)
		if got := findCmdStep(l, c); got != tc.wantStep {
			t.Errorf("findCmdStep(%q, %q) = %d, want %d", tc.lessonID, tc.cmdName, got, tc.wantStep)
		}
	}

	// Explicit synthetic command queries: bare "chmod" and specific "pacman -Qi" (explore step 0).
	permsScripts := cur.Lesson("perms-04-scripts-umask")
	if got := findCmdStep(permsScripts, &lesson.Cmd{Name: "chmod"}); got != 1 {
		t.Errorf("findCmdStep(perms-04-scripts-umask, chmod) = %d, want 1", got)
	}
	pacQuery := cur.Lesson("pacman-01-query")
	if got := findCmdStep(pacQuery, &lesson.Cmd{Name: "pacman -Qi"}); got != 0 {
		t.Errorf("findCmdStep(pacman-01-query, pacman -Qi) = %d, want 0 (explore step)", got)
	}
	// Synthetic explore-only match at non-zero index (pacman -Ql at step 6 type vs pacman -Qm at step 5 explore).
	if got := findCmdStep(pacQuery, &lesson.Cmd{Name: "pacman -Qm"}); got != 5 {
		t.Errorf("findCmdStep(pacman-01-query, pacman -Qm) = %d, want 5 (explore step)", got)
	}

	// Nil and out-of-range safety across every real command.
	if got := findCmdStep(nil, &lesson.Cmd{Name: "ls"}); got != 0 {
		t.Errorf("findCmdStep(nil, ls) = %d, want 0", got)
	}
	if got := findCmdStep(pacQuery, nil); got != 0 {
		t.Errorf("findCmdStep(pacQuery, nil) = %d, want 0", got)
	}
	for _, c := range cur.AllCmds() {
		got := findCmdStep(c.Lesson, c)
		if got < 0 || got >= len(c.Lesson.Steps) {
			t.Errorf("findCmdStep(%q, %q) = %d out of range [0, %d)", c.Lesson.ID, c.Name, got, len(c.Lesson.Steps))
		}
	}
}
