package sandbox

import (
	"context"
	"strings"
	"testing"
	"time"
)

func openBox(t *testing.T) *Box {
	t.Helper()
	if !Available() {
		t.Skip("no bwrap")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	b, err := Open("test")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRun(t *testing.T) {
	b := openBox(t)
	if r := b.Run("echo hi; exit 3"); strings.TrimSpace(r.Output) != "hi" || r.Code != 3 || r.TimedOut {
		t.Fatalf("Run: %+v", r)
	}
	b.Run("mkdir -p d && cd d && export X=1")
	if r := b.Run("pwd; echo $X"); r.Output != "/home/learner/d\n1\n" || r.Cwd != "d" {
		t.Fatalf("cwd and exports must persist: %+v", r)
	}
}

// RunContext stops the command at once when cancelled (ctrl+c), reports
// 130, and the box keeps working.
func TestRunContextCancel(t *testing.T) {
	b := openBox(t)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	start := time.Now()
	r := b.RunContext(ctx, "echo started; sleep 8; echo never")
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("cancel took %v", d)
	}
	if r.Code != 130 || r.TimedOut || strings.Contains(r.Output, "never") {
		t.Fatalf("cancelled run: %+v", r)
	}
	if r := b.Run("echo ok"); strings.TrimSpace(r.Output) != "ok" || r.Code != 0 {
		t.Fatalf("next run after a cancel: %+v", r)
	}
	// a command that ends before the cancel keeps its result
	ctx2, cancel2 := context.WithCancel(context.Background())
	r = b.RunContext(ctx2, "exit 4")
	cancel2()
	if r.Code != 4 {
		t.Fatalf("finished run changed by a later cancel: %+v", r)
	}
}

// RunLive shows complete output lines while the command still runs (a
// follow command prints its first lines at once), and the final result is
// the same as RunContext's.
func TestRunLive(t *testing.T) {
	b := openBox(t)
	ctx, cancel := context.WithCancel(context.Background())
	var live Live
	done := make(chan Result, 1)
	go func() { done <- b.RunLive(ctx, "printf 'one\\ntwo\\npart'; sleep 8", &live) }()
	deadline := time.Now().Add(3 * time.Second)
	for live.Lines() != "one\ntwo\n" {
		if time.Now().After(deadline) {
			t.Fatalf("live lines %q", live.Lines())
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	r := <-done
	if r.Code != 130 || r.Output != "one\ntwo\npart" {
		t.Fatalf("result %+v", r)
	}
}
