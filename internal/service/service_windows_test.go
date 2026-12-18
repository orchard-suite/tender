package service

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestMain lets this test program stand in for a running tender.
func TestMain(m *testing.M) {
	if os.Getenv("TENDER_TEST_STAND_IN") == "1" {
		time.Sleep(2 * time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// An update renames the running program and puts the new one at its path,
// then installs from the new one: every run of the path ends, and a copy
// elsewhere does not.
func TestStopRunsEndsARunWhoseProgramWasRenamed(t *testing.T) {
	placed := filepath.Join(t.TempDir(), "tender.exe")
	elsewhere := filepath.Join(t.TempDir(), "tender.exe")
	copyTestProgram(t, placed)
	copyTestProgram(t, elsewhere)
	old := standIn(t, placed)
	other := standIn(t, elsewhere)
	time.Sleep(500 * time.Millisecond)

	renamed := filepath.Join(filepath.Dir(placed), ".tender.1f2e.old")
	if err := os.Rename(placed, renamed); err != nil {
		t.Fatal(err)
	}
	copyTestProgram(t, placed)
	if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(old.cmd.Process.Pid)); err == nil {
		started, err := startPath(uint32(old.cmd.Process.Pid))
		t.Logf("after the rename, the old run's program is %q; it started from %q (%v)", imagePath(h), started, err)
		windows.CloseHandle(h)
	}

	var said bytes.Buffer
	stopRuns([]string{placed}, false, &said)
	t.Logf("stopRuns said:\n%s", said.String())

	if !exited(old, 10*time.Second) {
		t.Error("the renamed run still runs")
	}
	if exited(other, time.Second) {
		t.Error("the copy elsewhere was ended")
	}
}

func copyTestProgram(t *testing.T, to string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

// standInRun is a stand-in tender and the channel closed when it exits.
type standInRun struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func standIn(t *testing.T, exe string) standInRun {
	t.Helper()
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "TENDER_TEST_STAND_IN=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-done
	})
	return standInRun{cmd, done}
}

func exited(r standInRun, within time.Duration) bool {
	select {
	case <-r.done:
		return true
	case <-time.After(within):
		return false
	}
}
