package arcade

import (
	"strings"
	"testing"
	"time"

	"omalearn/internal/lesson"
	"omalearn/internal/theme"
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
