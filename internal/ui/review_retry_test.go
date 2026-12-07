package ui

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/mascot"
	"github.com/josephkim-arch/omalearn/v2/internal/progress"
	"github.com/josephkim-arch/omalearn/v2/internal/sandbox"
	"github.com/josephkim-arch/omalearn/v2/internal/sound"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

func TestNearMissTable(t *testing.T) {
	cw := curriculumWords(curriculum(t))

	// sandbox.IsCommand works package-level with no Box.
	if !sandbox.IsCommand("cut") || !sandbox.IsCommand("cat") || !sandbox.IsCommand("cd") {
		t.Fatal("sandbox.IsCommand failed for known commands/builtins")
	}
	if sandbox.IsCommand("tlrd") || sandbox.IsCommand("systemclt") {
		t.Fatal("sandbox.IsCommand returned true for typo tokens")
	}

	cases := []struct {
		name     string
		expected string
		got      string
		want     bool
	}{
		// Opus 5.5 §2.4 table — positives (4) & negatives (8).
		{"§2.4 arg transposition tldr tra", "tldr tar", "tldr tra", true},
		{"§2.4 head typo tlrd tar", "tldr tar", "tlrd tar", true},
		{"§2.4 systemctl stauts", "systemctl status", "systemctl stauts", true},
		{"§2.4 path typo projetcs/site", "cd projects/site", "cd projetcs/site", true},
		{"§2.4 flag letter -l vs -a", "ls -l", "ls -a", false},
		{"§2.4 real command swap cut for cat", "cat f", "cut f", false},
		{"§2.4 numeric token 5 vs 6", "head -n 5 f", "head -n 6 f", false},
		{"§2.4 length < 3 ls vs sl", "ls", "sl", false},
		{"§2.4 distant command man tar", "tldr tar", "man tar", false},
		{"§2.4 mode token u+x vs g+x", "chmod u+x f", "chmod g+x f", false},
		{"§2.4 path skeleton ~/notes vs /notes", "cd ~/notes", "cd /notes", false},
		{"§2.4 curriculum word start for restart", "systemctl restart x", "systemctl start x", false},

		// Additional guards: flag case, long flags, octal modes, redirects, token count, command swaps, distances.
		{"flag case -S vs -s", "pacman -S", "pacman -s", false},
		{"flag case in full cmd", "sudo pacman -S htop", "sudo pacman -s htop", false},
		{"long flag typo", "systemctl --failed", "systemctl --failde", false},
		{"octal mode 644 vs 755", "chmod 644 a", "chmod 755 a", false},
		{"octal mode 644 vs 645", "chmod 644 a", "chmod 645 a", false},
		{"redirect > vs >>", "echo hi > a", "echo hi >> a", false},
		{"different token count (missing sudo)", "sudo pacman -S htop", "pacman -S htop", false},
		{"different token count (missing arg)", "systemctl status sshd", "systemctl status", false},
		{"completely different command", "systemctl status sshd", "journalctl -u sshd", false},
		{"two differing tokens", "systemctl status sshd", "systemclt stauts sshd", false},
		{"real command swap tldr tar vs tac", "tldr tar", "tldr tac", false},
		{"real command swap after sudo", "sudo cat f", "sudo cut f", false},
		{"4-letter word edit distance 2", "sudo pacman -S htop", "sudo pacman -S hpto", false},
		{"6-letter word edit distance 2", "systemctl status", "systemctl sttuas", false},
		{"exact match", "systemctl status sshd", "systemctl status sshd", false},
		{"exact match extra spaces", "systemctl status sshd", "  systemctl   status   sshd ", false},
		{"empty got", "systemctl status sshd", "", false},
		{"whitespace-only got", "systemctl status sshd", "   ", false},
		{"empty expected", "", "ls", false},

		// Additional positives: spacing-only, single word typo, 7+ rune dist 2, case-only.
		{"transposition in systemctl", "systemctl status sshd", "systemclt status sshd", true},
		{"dropped letter in journalctl", "journalctl -xe", "jounalctl -xe", true},
		{"two edits in 7-rune token", "sudo systemctl restart bluetooth", "sudo systemctl rstaret bluetooth", true},
		{"two edits in >=8-rune token", "journalctl -xe", "jounralclt -xe", true},
		{"case-only word diff", "cd Documents", "cd documents", true},
		{"case-only mixed unit name", "journalctl -u NetworkManager", "journalctl -u networkmanager", true},
		{"spacing-only redirect", "cmd 2>/dev/null", "cmd 2> /dev/null", true},
		{"spacing-only reverse", "cmd 2> /dev/null", "cmd 2>/dev/null", true},
		{"spacing-only merged tokens", "sudo pacman -S htop", "sudopacman -S htop", true},
		{"4-letter word transposition", "sudo pacman -S htop", "sudo pacman -S htpo", true},
		{"7-rune word edit distance 1", "sudo systemctl restart bluetooth", "sudo systemctl restatr bluetooth", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := nearMiss(tc.expected, tc.got, cw); got != tc.want {
				t.Errorf("nearMiss(%q, %q) = %v, want %v", tc.expected, tc.got, got, tc.want)
			}
		})
	}

	// Verify curricWords actively rejects a distance-1 different curriculum word.
	customWords := map[string]bool{"restarts": true}
	if nearMiss("systemctl restart x", "systemctl restarts x", customWords) {
		t.Error("nearMiss should reject distance-1 token present in curricWords")
	}
	if !nearMiss("systemctl restart x", "systemctl restarts x", nil) {
		t.Error("nearMiss with nil curricWords should accept distance-1 typo")
	}
}

func TestNearMissCurriculum(t *testing.T) {
	cur := curriculum(t)
	cw := curriculumWords(cur)
	type typeItem struct {
		id string
		st *lesson.Step
	}
	var items []typeItem
	for _, tr := range cur.Tracks {
		for _, l := range tr.Lessons {
			for si := range l.Steps {
				st := &l.Steps[si]
				if st.Kind == "type" {
					items = append(items, typeItem{id: lesson.CardID(l, si), st: st})
				}
			}
		}
	}
	if len(items) != 52 {
		t.Fatalf("curriculum type step count = %d, want 52", len(items))
	}

	// Zero pairwise collisions across all 52 type answers.
	for i := range items {
		for j := range items {
			if i == j {
				continue
			}
			if nearMiss(items[i].st.Answer, items[j].st.Answer, cw) {
				t.Errorf("collision: nearMiss(%s %q, %s %q) = true",
					items[i].id, items[i].st.Answer, items[j].id, items[j].st.Answer)
			}
		}
	}

	var (
		flagChangedN, flagChangedFP int
		flagCaseN, flagCaseFP       int
		flagDropN, flagDropFP       int
		transposeN, transposeTP     int
		dropLetterN, dropLetterTP   int
		dropLongN, dropLongTP       int
		spacingN, spacingTP         int
	)

	for _, it := range items {
		ans := lesson.NormalizeCmd(it.st.Answer)
		toks := strings.Fields(ans)

		// Spacing-only mutation: join two adjacent tokens by removing a space.
		if len(toks) >= 2 {
			joined := toks[0] + toks[1]
			if len(toks) > 2 {
				joined += " " + strings.Join(toks[2:], " ")
			}
			if !it.st.Accepts(joined) {
				spacingN++
				if nearMiss(ans, joined, cw) {
					spacingTP++
				} else {
					t.Errorf("%s: spacing-only %q not detected as nearMiss of %q", it.id, joined, ans)
				}
			}
		}

		for idx, tok := range toks {
			replaceAt := func(newTok string) string {
				cp := slices.Clone(toks)
				cp[idx] = newTok
				return strings.Join(cp, " ")
			}

			if strings.HasPrefix(tok, "-") {
				// 1. Flag letter changed.
				b := []byte(tok)
				changed := false
				for k := 1; k < len(b); k++ {
					if b[k] == '-' {
						continue
					}
					switch {
					case 'a' <= b[k] && b[k] <= 'z':
						if b[k] == 'z' {
							b[k] = 'x'
						} else {
							b[k]++
						}
					case 'A' <= b[k] && b[k] <= 'Z':
						if b[k] == 'Z' {
							b[k] = 'X'
						} else {
							b[k]++
						}
					default:
						b[k] = '9'
					}
					changed = true
					break
				}
				if changed {
					mut := replaceAt(string(b))
					if !it.st.Accepts(mut) {
						flagChangedN++
						if nearMiss(ans, mut, cw) {
							flagChangedFP++
							t.Errorf("%s: false positive on flag-letter change %q -> %q", it.id, ans, mut)
						}
					}
				}

				// 2. Flag case flipped (-S <-> -s).
				cb := []byte(tok)
				flipped := false
				for k := 1; k < len(cb); k++ {
					if 'a' <= cb[k] && cb[k] <= 'z' {
						cb[k] -= 'a' - 'A'
						flipped = true
						break
					}
					if 'A' <= cb[k] && cb[k] <= 'Z' {
						cb[k] += 'a' - 'A'
						flipped = true
						break
					}
				}
				if flipped {
					mut := replaceAt(string(cb))
					if !it.st.Accepts(mut) {
						flagCaseN++
						if nearMiss(ans, mut, cw) {
							flagCaseFP++
							t.Errorf("%s: false positive on flag-case flip %q -> %q", it.id, ans, mut)
						}
					}
				}

				// 3. Flag dropped.
				if len(toks) > 1 {
					cp := append(slices.Clone(toks[:idx]), toks[idx+1:]...)
					mut := strings.Join(cp, " ")
					if !it.st.Accepts(mut) {
						flagDropN++
						if nearMiss(ans, mut, cw) {
							flagDropFP++
							t.Errorf("%s: false positive on flag drop %q -> %q", it.id, ans, mut)
						}
					}
				}
				continue
			}

			if !isNearMissToken(tok) {
				continue
			}

			// 4. Adjacent transposition of two letters/digits (preserving path skeleton).
			rs := []rune(tok)
			for k := 0; k+1 < len(rs); k++ {
				if rs[k] != rs[k+1] {
					cp := slices.Clone(rs)
					cp[k], cp[k+1] = cp[k+1], cp[k]
					mutTok := string(cp)
					if cp[0] == '-' || pathSkeleton(mutTok) != pathSkeleton(tok) {
						continue
					}
					if (isCommandPos(toks, idx) && sandbox.IsCommand(mutTok)) || cw[strings.ToLower(mutTok)] {
						continue
					}
					mut := replaceAt(mutTok)
					if !it.st.Accepts(mut) {
						transposeN++
						if nearMiss(ans, mut, cw) {
							transposeTP++
						} else {
							t.Errorf("%s: missed word transposition %q -> %q", it.id, ans, mut)
						}
					}
					break
				}
			}

			// 5. Dropped letter in a word-like token.
			letters := 0
			dropIdx := -1
			for k, r := range rs {
				if ('A' <= r && r <= 'Z') || ('a' <= r && r <= 'z') {
					letters++
					// Prefer dropping an interior letter so we never expose a leading '-'.
					if k > 0 && dropIdx < 0 {
						dropIdx = k
					}
				}
			}
			if dropIdx >= 0 {
				cp := append(slices.Clone(rs[:dropIdx]), rs[dropIdx+1:]...)
				mutTok := string(cp)
				mut := replaceAt(mutTok)
				if !it.st.Accepts(mut) {
					dropLetterN++
					hit := nearMiss(ans, mut, cw)
					if hit {
						dropLetterTP++
					}
					if letters >= 5 {
						dropLongN++
						if hit {
							dropLongTP++
						} else {
							t.Errorf("%s: missed dropped letter in >=5-letter word %q -> %q", it.id, ans, mut)
						}
					}
				}
			}
		}
	}

	if flagChangedN == 0 || flagChangedFP != 0 {
		t.Errorf("flag-letter changes: %d/%d false positives (want 0, n>0)", flagChangedFP, flagChangedN)
	}
	if flagCaseN == 0 || flagCaseFP != 0 {
		t.Errorf("flag-case flips: %d/%d false positives (want 0, n>0)", flagCaseFP, flagCaseN)
	}
	if flagDropN == 0 || flagDropFP != 0 {
		t.Errorf("flag drops: %d/%d false positives (want 0, n>0)", flagDropFP, flagDropN)
	}
	if transposeN == 0 || transposeTP != transposeN {
		t.Errorf("word transpositions: %d/%d true positives (want 100%%)", transposeTP, transposeN)
	}
	if spacingN == 0 || spacingTP != spacingN {
		t.Errorf("spacing-only: %d/%d true positives (want 100%%)", spacingTP, spacingN)
	}
	if dropLongN == 0 || dropLongTP != dropLongN {
		t.Errorf("dropped letter (>=5 letters): %d/%d true positives (want 100%%)", dropLongTP, dropLongN)
	}
	if dropLetterN == 0 || dropLetterTP*100/dropLetterN < 70 {
		t.Errorf("dropped letter (all word-like): %d/%d true positives (want >= 70%%)", dropLetterTP, dropLetterN)
	}
}

// reviewTypeFixture returns a due review App positioned on `systemd-02-control#0`
// (`sudo systemctl restart bluetooth`) with audio cue recording enabled.
func reviewTypeFixture(t *testing.T, w, h int, box int, due string) (*App, string) {
	t.Helper()
	cid := "systemd-02-control#0"
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	st := progress.Load()
	st.Cards[cid] = &progress.Card{Box: box, Due: due, Seen: 4, Miss: 1}
	a := New(curriculum(t), st, Config{Version: "test", Intro: "off", RecordAudio: true})
	t.Cleanup(a.Close)
	a.Update(tea.WindowSizeMsg{Width: w, Height: h})
	a.openReview()
	return a, cid
}

func TestReviewSoftRetryNoGrade(t *testing.T) {
	a, cid := reviewTypeFixture(t, 80, 24, 3, "2000-01-01")
	a.rv.combo = 2
	beforeCard := *a.st.Cards[cid]
	beforeXP := a.st.XP
	beforeStats := maps.Clone(a.st.Stats)

	// Remove the progress file written at startup so any a.save() is immediately observable.
	pfile := filepath.Join(progress.Dir(), "progress.json")
	if err := os.Remove(pfile); err != nil && !os.IsNotExist(err) {
		t.Fatalf("remove progress.json: %v", err)
	}
	a.sfx.ResetRecorded()

	const typo = "sudo systemclt restart bluetooth"
	typeText(a, typo)
	a.Update(key("enter"))

	if a.rv.answered {
		t.Fatal("near-miss soft retry must not mark card answered")
	}
	if !a.rv.retrying {
		t.Fatal("expected v.retrying = true after near-miss")
	}
	if !a.rv.softMiss[cid] {
		t.Fatal("expected v.softMiss[cid] = true after near-miss")
	}
	if got := *a.st.Cards[cid]; got != beforeCard {
		t.Errorf("card mutated on soft retry: got %+v, want %+v", got, beforeCard)
	}
	if a.rv.combo != 2 {
		t.Errorf("combo changed on soft retry: got %d, want 2", a.rv.combo)
	}
	if a.rv.right != 0 || a.rv.missed != 0 || len(a.rv.ids) != 1 {
		t.Errorf("session counters changed: right=%d missed=%d len(ids)=%d", a.rv.right, a.rv.missed, len(a.rv.ids))
	}
	if a.st.XP != beforeXP || !maps.Equal(a.st.Stats, beforeStats) {
		t.Errorf("progress stats mutated on soft retry: xp %d->%d stats %v->%v", beforeXP, a.st.XP, beforeStats, a.st.Stats)
	}
	if _, err := os.Stat(pfile); !os.IsNotExist(err) {
		t.Errorf("expected no save() on soft retry, stat err=%v", err)
	}
	if !a.rv.input.Focused() {
		t.Error("input should remain focused on soft retry")
	}
	if got := a.rv.input.Value(); got != typo {
		t.Errorf("input value = %q, want %q", got, typo)
	}
	cues := a.sfx.Recorded()
	if !slices.Contains(cues, sound.CueTick) {
		t.Errorf("expected CueTick on soft retry, got %v", cues)
	}
	if slices.Contains(cues, sound.CueWrong) {
		t.Errorf("unexpected CueWrong on soft retry: %v", cues)
	}

	// Editing the input keeps the retry notice visible until load() or grade().
	a.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if !a.rv.retrying {
		t.Error("editing after soft retry must keep retrying notice visible")
	}
}

func TestReviewSoftRetryOnce(t *testing.T) {
	a, cid := reviewTypeFixture(t, 80, 24, 3, "2000-01-01")

	// 1st near-miss triggers soft retry.
	typeText(a, "sudo systemclt restart bluetooth")
	a.Update(key("enter"))
	if a.rv.answered || !a.rv.retrying || !a.rv.softMiss[cid] {
		t.Fatalf("1st near-miss: answered=%v retrying=%v softMiss=%v", a.rv.answered, a.rv.retrying, a.rv.softMiss[cid])
	}

	// 2nd near-miss grades wrong, demotes to Box 1, and re-queues once.
	a.rv.input.SetValue("sudo systemctl restatr bluetooth")
	a.sfx.ResetRecorded()
	a.Update(key("enter"))
	if !a.rv.answered || a.rv.correct || a.rv.retrying {
		t.Fatalf("2nd near-miss: answered=%v correct=%v retrying=%v", a.rv.answered, a.rv.correct, a.rv.retrying)
	}
	if a.st.Cards[cid].Box != 1 {
		t.Errorf("Box = %d after 2nd near-miss, want 1", a.st.Cards[cid].Box)
	}
	if a.st.Cards[cid].Seen != 5 || a.st.Cards[cid].Miss != 2 {
		t.Errorf("card counters after 2nd near-miss = %+v, want Seen=5 Miss=2", a.st.Cards[cid])
	}
	if len(a.rv.ids) != 2 || a.rv.ids[1] != cid {
		t.Fatalf("expected card re-queued once: ids=%v", a.rv.ids)
	}
	if !slices.Contains(a.sfx.Recorded(), sound.CueWrong) {
		t.Errorf("expected CueWrong on 2nd near-miss, got %v", a.sfx.Recorded())
	}

	// Advance to the re-queued presentation: softMiss[cid] persists across load().
	a.Update(key("enter"))
	if a.rv.i != 1 || !a.rv.wasRetry || a.rv.answered || a.rv.retrying {
		t.Fatalf("re-queued load: i=%d wasRetry=%v answered=%v retrying=%v", a.rv.i, a.rv.wasRetry, a.rv.answered, a.rv.retrying)
	}
	if !a.rv.softMiss[cid] {
		t.Fatal("load() must not clear softMiss for re-queued card")
	}

	// Near-miss on re-queued card gets NO second retry.
	typeText(a, "sudo systemclt restart bluetooth")
	a.Update(key("enter"))
	if !a.rv.answered || a.rv.correct || a.rv.retrying {
		t.Fatalf("re-queued near-miss should grade wrong immediately: answered=%v correct=%v retrying=%v",
			a.rv.answered, a.rv.correct, a.rv.retrying)
	}
	if len(a.rv.ids) != 2 {
		t.Errorf("re-queued card should not re-queue a second time: ids=%v", a.rv.ids)
	}

	// Also verify alt+a during retrying grades wrong immediately.
	a2, _ := reviewTypeFixture(t, 80, 24, 3, "2000-01-01")
	typeText(a2, "sudo systemclt restart bluetooth")
	a2.Update(key("enter"))
	if !a2.rv.retrying {
		t.Fatal("expected retrying before alt+a")
	}
	a2.Update(key("alt+a"))
	if !a2.rv.answered || a2.rv.correct || a2.rv.retrying {
		t.Fatalf("alt+a during retrying: answered=%v correct=%v retrying=%v", a2.rv.answered, a2.rv.correct, a2.rv.retrying)
	}

	// If the first pass missed without using soft retry (e.g. totally wrong command),
	// the re-queued presentation still gets its one soft retry.
	a3, cid3 := reviewTypeFixture(t, 80, 24, 3, "2000-01-01")
	typeText(a3, "totally wrong")
	a3.Update(key("enter"))
	if !a3.rv.answered || a3.rv.correct || a3.rv.softMiss[cid3] {
		t.Fatalf("non-near-miss 1st pass: answered=%v correct=%v softMiss=%v", a3.rv.answered, a3.rv.correct, a3.rv.softMiss[cid3])
	}
	a3.Update(key("enter")) // advance to re-queued presentation
	if !a3.rv.wasRetry || a3.rv.softMiss[cid3] {
		t.Fatalf("re-queued presentation without prior softMiss: wasRetry=%v softMiss=%v", a3.rv.wasRetry, a3.rv.softMiss[cid3])
	}
	typeText(a3, "sudo systemclt restart bluetooth")
	a3.Update(key("enter"))
	if a3.rv.answered || !a3.rv.retrying || !a3.rv.softMiss[cid3] {
		t.Fatalf("re-queued near-miss should get its one soft retry: answered=%v retrying=%v softMiss=%v",
			a3.rv.answered, a3.rv.retrying, a3.rv.softMiss[cid3])
	}
}

func TestReviewSoftRetryThenRight(t *testing.T) {
	a, cid := reviewTypeFixture(t, 80, 24, 2, "2000-01-01")

	typeText(a, "sudo systemclt restart bluetooth")
	a.Update(key("enter"))
	if a.rv.answered || !a.rv.retrying {
		t.Fatalf("expected soft retry, got answered=%v retrying=%v", a.rv.answered, a.rv.retrying)
	}

	// Fix the typo and submit.
	a.rv.input.SetValue("sudo systemctl restart bluetooth")
	a.Update(key("enter"))
	if !a.rv.answered || !a.rv.correct || a.rv.retrying {
		t.Fatalf("after correcting typo: answered=%v correct=%v retrying=%v", a.rv.answered, a.rv.correct, a.rv.retrying)
	}
	if a.st.Cards[cid].Box != 3 {
		t.Errorf("Box = %d after retry-then-right, want 3 (promoted normally)", a.st.Cards[cid].Box)
	}
	if a.rv.prevBox != 2 || a.rv.nextBox != 3 {
		t.Errorf("prevBox=%d nextBox=%d, want 2->3", a.rv.prevBox, a.rv.nextBox)
	}
	if a.rv.combo != 1 || a.rv.right != 1 {
		t.Errorf("combo=%d right=%d, want 1, 1", a.rv.combo, a.rv.right)
	}
	if a.rv.input.Focused() {
		t.Error("input should blur after grading right")
	}
}

func TestReviewSoftRetryAhead(t *testing.T) {
	// Card is not due yet, so opening Review lands on the "Practice ahead" prompt.
	a, cid := reviewTypeFixture(t, 80, 24, 3, "2099-01-01")
	if len(a.rv.ids) != 0 {
		t.Fatalf("expected 0 due cards, got %v", a.rv.ids)
	}
	a.Update(key("enter")) // start Practice ahead
	if !a.rv.ahead || len(a.rv.ids) != 1 || a.rv.ids[0] != cid {
		t.Fatalf("practice ahead did not start: ahead=%v ids=%v", a.rv.ahead, a.rv.ids)
	}

	beforeCard := *a.st.Cards[cid]
	a.sfx.ResetRecorded()
	typeText(a, "sudo systemclt restart bluetooth")
	a.Update(key("enter"))
	if a.rv.answered || !a.rv.retrying || !a.rv.softMiss[cid] {
		t.Fatalf("practice-ahead near-miss: answered=%v retrying=%v softMiss=%v", a.rv.answered, a.rv.retrying, a.rv.softMiss[cid])
	}
	if !slices.Contains(a.sfx.Recorded(), sound.CueTick) {
		t.Errorf("expected CueTick in practice-ahead soft retry, got %v", a.sfx.Recorded())
	}

	// Correcting after retry grades right without mutating Leitner schedule.
	a.rv.input.SetValue("sudo systemctl restart bluetooth")
	a.Update(key("enter"))
	if !a.rv.answered || !a.rv.correct || a.rv.retrying {
		t.Fatalf("practice-ahead retry-then-right: answered=%v correct=%v retrying=%v", a.rv.answered, a.rv.correct, a.rv.retrying)
	}
	if got := *a.st.Cards[cid]; got != beforeCard {
		t.Errorf("practice-ahead mutated card: got %+v, want %+v", got, beforeCard)
	}

	// Starting a fresh practice-ahead session clears softMiss so the card gets a retry again.
	a.rv.startPracticeAhead(a)
	if a.rv.softMiss[cid] {
		t.Fatal("resetSession should clear softMiss for a new session")
	}
	typeText(a, "sudo systemclt restart bluetooth")
	a.Update(key("enter"))
	if a.rv.answered || !a.rv.retrying {
		t.Fatalf("new practice-ahead session should allow soft retry again: answered=%v retrying=%v", a.rv.answered, a.rv.retrying)
	}
	// Unchanged Enter while retrying is a silent no-op.
	a.sfx.ResetRecorded()
	a.Update(key("enter"))
	if a.rv.answered || !a.rv.retrying || len(a.sfx.Recorded()) != 0 {
		t.Fatalf("unchanged Enter in practice-ahead retry should be silent no-op: answered=%v retrying=%v cues=%v",
			a.rv.answered, a.rv.retrying, a.sfx.Recorded())
	}
	// Editing to a second wrong answer in practice ahead grades wrong.
	a.rv.input.SetValue("sudo systemctl restatr bluetooth")
	a.Update(key("enter"))
	if !a.rv.answered || a.rv.correct || a.rv.retrying {
		t.Fatalf("2nd near-miss in practice ahead: answered=%v correct=%v retrying=%v", a.rv.answered, a.rv.correct, a.rv.retrying)
	}
}

func reviewTldrFixture(t *testing.T, w, h int, box int) (*App, string) {
	t.Helper()
	cid := "basics-03-help#3" // tldr tar
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	st := progress.Load()
	st.Cards[cid] = &progress.Card{Box: box, Due: "2000-01-01", Seen: 2}
	a := New(curriculum(t), st, Config{Version: "test", Intro: "off", RecordAudio: true})
	t.Cleanup(a.Close)
	a.Update(tea.WindowSizeMsg{Width: w, Height: h})
	a.openReview()
	settle(t, a)
	return a, cid
}

func TestReviewNearMissRetry(t *testing.T) {
	for _, sz := range [][2]int{{60, 18}, {80, 24}, {120, 36}} {
		t.Run(fmt.Sprintf("%dx%d", sz[0], sz[1]), func(t *testing.T) {
			a, cid := reviewTldrFixture(t, sz[0], sz[1], 2)
			beforeCard := *a.st.Cards[cid]
			_ = a.render()
			topBefore, hBefore := a.rv.box[1], a.rv.box[3]

			// 1. First Enter with near-miss ("tldr tra") -> retrying state, 1-row cyan strip, top unchanged.
			a.sfx.ResetRecorded()
			typeText(a, "tldr tra")
			a.Update(key("enter"))
			if a.rv.answered || !a.rv.retrying {
				t.Fatalf("expected retrying state: answered=%v retrying=%v", a.rv.answered, a.rv.retrying)
			}
			if !a.rv.input.Focused() || a.rv.input.Value() != "tldr tra" {
				t.Fatalf("input state: focused=%v val=%q", a.rv.input.Focused(), a.rv.input.Value())
			}
			if got := *a.st.Cards[cid]; got != beforeCard {
				t.Errorf("CardInfo mutated on near-miss: got %+v, want %+v", got, beforeCard)
			}
			if a.rv.mood != mascot.Think || strings.TrimSpace(a.rv.say) == "" {
				t.Errorf("expected Think mood + near say, got mood=%v say=%q", a.rv.mood, a.rv.say)
			}
			if a.busy() || a.kick() != nil {
				t.Error("near-miss retrying state must not tick when idle")
			}

			fNear := a.render()
			checkFrame(t, fmt.Sprintf("%dx%d near-miss", sz[0], sz[1]), fNear, sz[0], sz[1], false)
			if a.rv.box[1] != topBefore {
				t.Errorf("card top moved on near-miss: %d -> %d", topBefore, a.rv.box[1])
			}
			grow := 1 // the strip's row, from 24 rows up with a blank one
			if airy(sz[1]) {
				grow = 2
			}
			if a.rv.box[3] != hBefore+grow {
				t.Errorf("card height on near-miss = %d, want %d", a.rv.box[3], hBefore+grow)
			}
			pNear := plain(fNear)
			for _, want := range []string{"\U000F0336", "Close — check spelling and try once more.", "alt+a shows the answer", "Check"} {
				if !strings.Contains(pNear, want) {
					t.Errorf("near-miss frame missing %q:\n%s", want, pNear)
				}
			}

			// 2. Pressing Enter again with unchanged text is a silent no-op.
			a.sfx.ResetRecorded()
			a.Update(key("enter"))
			if a.rv.answered || !a.rv.retrying || len(a.sfx.Recorded()) != 0 {
				t.Fatalf("unchanged Enter not a silent no-op: answered=%v retrying=%v cues=%v",
					a.rv.answered, a.rv.retrying, a.sfx.Recorded())
			}
			if got := *a.st.Cards[cid]; got != beforeCard {
				t.Errorf("unchanged Enter mutated card: %+v", got)
			}

			// 3. Edit to right answer ("tldr tar") -> graded right with "2nd try" verdict & Box 2 -> 3.
			a.rv.input.SetValue("tldr tar")
			a.Update(key("enter"))
			if !a.rv.answered || !a.rv.correct || a.rv.retrying || !a.rv.wasNear {
				t.Fatalf("2nd try right state: answered=%v correct=%v retrying=%v wasNear=%v",
					a.rv.answered, a.rv.correct, a.rv.retrying, a.rv.wasNear)
			}
			if a.st.Cards[cid].Box != 3 {
				t.Errorf("Box = %d, want 3", a.st.Cards[cid].Box)
			}
			pRight := plain(a.render())
			if !strings.Contains(pRight, "Correct on 2nd try") || !strings.Contains(pRight, "Box 2 → 3") {
				t.Errorf("2nd try right verdict missing expected text:\n%s", pRight)
			}

			// 4. Fresh card: tldr tra -> Enter, then edit to tldr tat -> Enter => graded wrong, Box 1, cyan strip gone.
			b, cid2 := reviewTldrFixture(t, sz[0], sz[1], 2)
			typeText(b, "tldr tra")
			b.Update(key("enter"))
			if !b.rv.retrying {
				t.Fatal("expected retrying on tldr tra")
			}
			b.rv.input.SetValue("tldr tat")
			b.Update(key("enter"))
			if !b.rv.answered || b.rv.correct || b.rv.retrying || b.rv.wasNear {
				t.Fatalf("2nd try wrong state: answered=%v correct=%v retrying=%v wasNear=%v",
					b.rv.answered, b.rv.correct, b.rv.retrying, b.rv.wasNear)
			}
			if b.st.Cards[cid2].Box != 1 {
				t.Errorf("Box = %d after 2nd try wrong, want 1", b.st.Cards[cid2].Box)
			}
			pWrong := plain(b.render())
			if strings.Contains(pWrong, "Close — check spelling") {
				t.Errorf("cyan near-miss strip still present after grading wrong:\n%s", pWrong)
			}
			if !strings.Contains(pWrong, "Not quite") {
				t.Errorf("missing Not quite verdict:\n%s", pWrong)
			}

			// 5. Fresh card: tldr tra -> Enter, then alt+a => graded wrong immediately, Box 1, cyan strip gone.
			c, cid3 := reviewTldrFixture(t, sz[0], sz[1], 2)
			typeText(c, "tldr tra")
			c.Update(key("enter"))
			if !c.rv.retrying {
				t.Fatal("expected retrying before alt+a")
			}
			c.Update(key("alt+a"))
			if !c.rv.answered || c.rv.correct || c.rv.retrying {
				t.Fatalf("alt+a during retry: answered=%v correct=%v retrying=%v", c.rv.answered, c.rv.correct, c.rv.retrying)
			}
			if c.st.Cards[cid3].Box != 1 {
				t.Errorf("Box = %d after alt+a, want 1", c.st.Cards[cid3].Box)
			}
			if pAlt := plain(c.render()); strings.Contains(pAlt, "Close — check spelling") {
				t.Errorf("cyan near-miss strip still present after alt+a:\n%s", pAlt)
			}
		})
	}
}

func TestReviewRetryNoticeFits(t *testing.T) {
	const wantNotice = "Close — check spelling and try once more."
	for _, sz := range [][2]int{{60, 18}, {80, 24}, {120, 36}} {
		for _, mascotOn := range []bool{true, false} {
			name := fmt.Sprintf("%dx%d_mascot_%v", sz[0], sz[1], mascotOn)
			t.Run(name, func(t *testing.T) {
				a, _ := reviewTypeFixture(t, sz[0], sz[1], 2, "2000-01-01")
				a.st.Settings.Mascot = mascotOn
				typeText(a, "sudo systemclt restart bluetooth")
				a.Update(key("enter"))
				if !a.rv.retrying {
					t.Fatal("expected retrying state")
				}
				frame := a.render()
				checkFrame(t, name, frame, sz[0], sz[1], false)
				p := plain(frame)
				if !strings.Contains(p, wantNotice) {
					t.Errorf("%s: retry notice %q missing from frame:\n%s", name, wantNotice, p)
				}
				// Dedicated cyan-rule strip holds the notice; the button row directly below holds alt+a + Check.
				rows := strings.Split(p, "\n")
				foundRow := -1
				for i, ln := range rows {
					if strings.Contains(ln, wantNotice) {
						foundRow = i
						if !strings.Contains(ln, "▌") || !strings.Contains(ln, "\U000F0336") {
							t.Errorf("%s: cyan strip missing rule or lightbulb glyph: %q", name, ln)
						}
						if strings.Contains(ln, "…") {
							t.Errorf("%s: retry strip truncated: %q", name, ln)
						}
						// Must never reveal which token is wrong.
						if strings.Contains(ln, "systemctl") || strings.Contains(ln, "systemclt") {
							t.Errorf("%s: retry strip leaked token: %q", name, ln)
						}
					}
				}
				below := 1 // from 24 rows up a blank row sets the button apart
				if airy(sz[1]) {
					below = 2
				}
				if foundRow < 0 || foundRow+below >= len(rows) {
					t.Fatalf("%s: could not locate dedicated retry strip row", name)
				}
				btnRow := rows[foundRow+below]
				if !strings.Contains(btnRow, "alt+a shows the answer") || !strings.Contains(btnRow, "Check") {
					t.Errorf("%s: button row below retry strip missing cue or Check: %q", name, btnRow)
				}
			})
		}
	}

	// Verify contrast on every installed theme at 60×18 and 80×24 while retrying.
	for name, f := range themeFiles(t) {
		t.Run("contrast/"+name, func(t *testing.T) {
			t.Setenv("OMALEARN_THEME", f)
			pal := theme.Load()
			for _, sz := range [][2]int{{60, 18}, {80, 24}} {
				a, _ := reviewTypeFixture(t, sz[0], sz[1], 2, "2000-01-01")
				typeText(a, "sudo systemclt restart bluetooth")
				a.Update(key("enter"))
				if !a.rv.retrying {
					t.Fatalf("%s %dx%d: expected retrying", name, sz[0], sz[1])
				}
				if bad := lowContrast(a.View().Content, pal); len(bad) > 0 {
					t.Errorf("%s %dx%d retrying: %d low-contrast glyphs, e.g. %v", name, sz[0], sz[1], len(bad), bad[:min(4, len(bad))])
				}
			}
		})
	}
}
