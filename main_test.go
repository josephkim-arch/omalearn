package main

import (
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	cases := []struct {
		args  []string
		intro string
		err   bool
	}{
		{nil, "", false},
		{[]string{"--intro"}, "full", false},
		{[]string{"--no-intro"}, "off", false},
		{[]string{"-no-intro"}, "off", false},
		{[]string{"--intro", "--no-intro"}, "", true},
		{[]string{"--bogus"}, "", true},
		{[]string{"stray"}, "", true},
	}
	for _, c := range cases {
		o, err := parseArgs(c.args)
		if (err != nil) != c.err || (!c.err && o.intro != c.intro) {
			t.Errorf("parseArgs(%q) = %+v, %v", c.args, o, err)
		}
	}
	o, err := parseArgs([]string{"--check", "--only", "git-", "--explore=false"})
	if err != nil || !o.check || o.only != "git-" || o.explore {
		t.Errorf("check flags: %+v %v", o, err)
	}
	if o, _ := parseArgs([]string{"--version"}); !o.version {
		t.Error("--version not parsed")
	}
}

// The early exits print once: an unknown flag gives one error line (not the
// flag package's plus ours) and the usage.
func TestStart(t *testing.T) {
	cases := []struct {
		args         []string
		code         int
		stdout, errs string // substrings
	}{
		{[]string{"--bogus"}, 2, "", "flag provided but not defined: -bogus"},
		{[]string{"stray"}, 2, "", `unexpected argument "stray"`},
		{[]string{"--intro", "--no-intro"}, 2, "", "use either --intro or --no-intro"},
		{[]string{"-h"}, 0, "usage: omalearn", ""},
		{[]string{"--version"}, 0, "omalearn " + version, ""},
		{[]string{"--no-intro"}, -1, "", ""},
	}
	for _, c := range cases {
		var out, errs strings.Builder
		_, code := start(c.args, &out, &errs)
		if code != c.code {
			t.Errorf("%q: exit %d, want %d", c.args, code, c.code)
		}
		if !strings.Contains(out.String(), c.stdout) || (c.stdout == "" && out.Len() > 0) {
			t.Errorf("%q: stdout %q", c.args, out.String())
		}
		if c.errs != "" {
			if n := strings.Count(errs.String(), c.errs); n != 1 {
				t.Errorf("%q: error printed %d times: %q", c.args, n, errs.String())
			}
			if !strings.HasPrefix(errs.String(), "omalearn: ") || !strings.Contains(errs.String(), "usage: omalearn") {
				t.Errorf("%q: stderr %q", c.args, errs.String())
			}
		} else if errs.Len() > 0 {
			t.Errorf("%q: stderr %q", c.args, errs.String())
		}
	}
}
