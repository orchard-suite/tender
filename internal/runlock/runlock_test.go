package runlock

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func fakeHooks(t *testing.T, stopFn func(int) error) {
	t.Helper()
	oldStop, oldSleep := stop, sleep
	stop, sleep = stopFn, func(time.Duration) {}
	t.Cleanup(func() { stop, sleep = oldStop, oldSleep })
}

func TestTakeAFreeLock(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	fakeHooks(t, func(int) error { t.Fatal("stopped a run when none held the lock"); return nil })
	l, took, err := Take(dir, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()
	if took.From != 0 {
		t.Errorf("took from %d, want no one", took.From)
	}
	if got := holder(dir); got != os.Getpid() {
		t.Errorf("the lock names %d, want this process %d", got, os.Getpid())
	}
}

func TestTakeStopsTheRunThatHoldsIt(t *testing.T) {
	dir := t.TempDir()
	first, _, err := Take(dir, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	// The run before is another process.
	if err := os.WriteFile(filepath.Join(dir, pidName), []byte("4242\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stopped []int
	fakeHooks(t, func(pid int) error {
		stopped = append(stopped, pid)
		return first.Release()
	})
	second, took, err := Take(dir, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Release()
	if took.From != 4242 || len(stopped) != 1 || stopped[0] != 4242 {
		t.Errorf("took from %d, stopped %v; want 4242 once", took.From, stopped)
	}
	if got := holder(dir); got != os.Getpid() {
		t.Errorf("the lock names %d, want the new run %d", got, os.Getpid())
	}
}

func TestTakeGivesUpOnARunThatWillNotStop(t *testing.T) {
	dir := t.TempDir()
	first, _, err := Take(dir, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Release()
	if err := os.WriteFile(filepath.Join(dir, pidName), []byte("4242\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fakeHooks(t, func(int) error { return nil })
	if _, _, err := Take(dir, time.Second); err == nil || !strings.Contains(err.Error(), "4242") {
		t.Errorf("Take = %v, want an error naming the run that holds it", err)
	}
}

// TestHelperRun is the run before, in its own process: it holds the lock
// until it is stopped.
func TestHelperRun(t *testing.T) {
	dir := os.Getenv("RUNLOCK_HELPER_DIR")
	if dir == "" {
		t.Skip("run only as a helper")
	}
	if _, _, err := Take(dir, time.Second); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "ready"), nil, 0o600)
	time.Sleep(time.Minute)
	t.Fatal("never stopped")
}

func TestANewRunStopsAnOldOne(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the helper's exit is checked on Unix")
	}
	dir := t.TempDir()
	old := exec.Command(os.Args[0], "-test.run=^TestHelperRun$")
	old.Env = append(os.Environ(), "RUNLOCK_HELPER_DIR="+dir)
	if err := old.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- old.Wait() }()
	for i := 0; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
			break
		}
		if i > 200 {
			old.Process.Kill()
			t.Fatal("the old run never took the lock")
		}
		time.Sleep(25 * time.Millisecond)
	}
	l, took, err := Take(dir, 10*time.Second)
	if err != nil {
		old.Process.Kill()
		t.Fatal(err)
	}
	defer l.Release()
	if took.From != old.Process.Pid {
		t.Errorf("took from %d, want the old run %d", took.From, old.Process.Pid)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		old.Process.Kill()
		t.Error("the old run is still running")
	}
}
