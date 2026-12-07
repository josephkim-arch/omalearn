package arcade

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/josephkim-arch/omalearn/v2/internal/lesson"
	"github.com/josephkim-arch/omalearn/v2/internal/theme"
)

func TestSprintSession(t *testing.T) {
	for _, cmds := range [][]*lesson.Cmd{fixtureCmds(), realCmds(t), nil} {
		g := New("sprint", theme.Fallback, cmds, 100, 42)
		d := startPlay(t, g)
		sp := d.c.g.(*sprint)
		for _, it := range sp.pool {
			if strings.Contains(it.text, "ï") || strings.Contains(it.text, "[-") {
				t.Fatalf("unsuitable line in pool: %q", it.text)
			}
		}
		typed := 0
		for d.c.ph == phPlay {
			tg := sp.target()
			pos := len(sp.typed)
			switch {
			case typed%17 == 5:
				d.key("q") // likely wrong
			case pos > sp.prefixOK():
				d.key("backspace")
			default:
				ch := string(tg[pos])
				if ch == " " {
					ch = "space"
				}
				d.key(ch)
			}
			typed++
			if typed%3 == 0 {
				d.tick(2)
			}
			if typed%97 == 0 {
				checkAll(t, g, "sprint play")
			}
		}
		if sp.completed < 5 {
			t.Fatalf("bot completed only %d commands", sp.completed)
		}
		r := finishResults(t, g, d, "sprint")
		if r.Score <= 0 || !strings.Contains(r.Summary, "wpm") {
			t.Fatalf("%+v", r)
		}
		t.Logf("sprint: %+v", r)
	}
}

func TestSprintEditing(t *testing.T) {
	g := New("sprint", theme.Fallback, nil, 0, 1)
	d := startPlay(t, g)
	sp := d.c.g.(*sprint)
	sp.cur = sprintItem{text: "ls -la"}
	for _, k := range []string{"l", "s", "space", "x", "y"} {
		d.key(k)
	}
	d.key("ctrl+w")
	if string(sp.typed) != "ls " {
		t.Fatalf("ctrl+w left %q", string(sp.typed))
	}
	d.key("ctrl+u")
	if len(sp.typed) != 0 {
		t.Fatal("ctrl+u")
	}
	for _, k := range []string{"l", "s", "space", "-", "l", "a"} {
		d.key(k)
	}
	if sp.completed != 1 || sp.streak != 0 {
		t.Fatalf("completed %d streak %d", sp.completed, sp.streak)
	}
	d.tick(int(sprintDur/fast) + 10)
	_ = time.Second
	if d.c.ph != phResults {
		t.Fatal("timer did not end the game")
	}
}

func TestSprintable(t *testing.T) {
	c := func(name string) *lesson.Cmd { return &lesson.Cmd{Name: name} }
	cases := []struct {
		line  string
		cmd   *lesson.Cmd
		usage bool
		ok    bool
	}{
		{"lsblk -o NAME,SIZE,FSTYPE", c("lsblk"), false, true},
		{"git reset --soft HEAD~2", c("git reset"), true, true},
		{"git add README.md", c("git add"), false, true},
		{"sudo pacman -Syu", c("pacman -Syu"), true, true},
		{"id -nG", c("whoami / id / groups"), true, true},
		{"hyprctl getoption SECTION:OPTION", c("hyprctl getoption"), true, false},
		{"hyprctl eval 'LUA'", c("hyprctl eval"), true, false},
		{"alias NAME='COMMAND'", c("alias"), true, false},
		{"$(COMMAND)", c("$( )"), true, false},
		{"one pattern per line", c(".gitignore"), true, false},
		{"grep [-i] PATTERN FILE", c("grep"), true, false},
		{"#!/usr/bin/env bash", c("shebang"), false, false},
		{"kill PID", c("kill"), false, false},
	}
	for _, k := range cases {
		if got := sprintable(k.line, k.cmd, k.usage); got != k.ok {
			t.Errorf("sprintable(%q, usage=%v) = %v", k.line, k.usage, got)
		}
	}
}

func TestSprintPolish(t *testing.T) {
	g := New("sprint", theme.Fallback, nil, 0, 1)
	var cues []string
	SetSound(g, func(c string) { cues = append(cues, c) })
	d := startPlay(t, g)
	cues = nil
	sp := d.c.g.(*sprint)
	sp.cur = sprintItem{
		text: "find /var/log/journal -name '*.journal' -type f -ls!", // 52 chars
		cmd:  &lesson.Cmd{Name: "find", Desc: "search for files in a directory hierarchy and evaluate expressions across many wrapped lines"},
	}
	// Wrong char emits "miss", completing emits "hit", HUD shows done N.
	d.key("z")
	if len(cues) != 1 || cues[0] != "miss" {
		t.Fatalf("typo cues = %v, want [miss]", cues)
	}
	d.key("ctrl+u")
	// Type 52 chars + 4 overtyped wrong chars at w=60: scrolls with ‹ and stays 60 wide.
	for _, r := range sp.cur.text[:51] {
		d.key(keyName(r))
	}
	for range 5 {
		d.key("x") // 1 wrong at pos 51 + 4 overtype chars (56 total + cursor = 57 > 54)
	}
	v := checkView(t, g, 60, 18, "sprint long overtype")
	plain := ansi.Strip(v)
	if !strings.Contains(plain, "done 0") {
		t.Fatalf("HUD missing done count:\n%s", plain)
	}
	if !strings.Contains(plain, "‹") {
		t.Fatalf("expected horizontal scroll indicator at w=60:\n%s", plain)
	}
	// Wrapped info continuation line keeps ANSI styling (doesn't revert to unstyled default).
	for _, line := range strings.Split(v, "\n") {
		if strings.Contains(ansi.Strip(line), "evaluate expressions") && !strings.Contains(line, "\x1b[") {
			t.Fatalf("wrapped info line lost styling: %q", line)
		}
	}
	// Complete command -> emits "hit" and HUD increments to done 1.
	cues = nil
	d.key("ctrl+u")
	for _, r := range sp.cur.text {
		d.key(keyName(r))
	}
	if sp.completed != 1 || len(cues) != 1 || cues[0] != "hit" {
		t.Fatalf("complete: completed=%d cues=%v, want 1 [hit]", sp.completed, cues)
	}
	if plain := ansi.Strip(checkView(t, g, 60, 18, "sprint done 1")); !strings.Contains(plain, "done 1") {
		t.Fatalf("HUD missing done 1:\n%s", plain)
	}
}
