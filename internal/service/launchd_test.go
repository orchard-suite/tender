package service

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeJob is one session's job as launchd keeps it.
type fakeJob struct {
	loaded    bool
	pid       int
	lingering int // prints that still find the job after a bootout
}

// fakeLaunchd is launchd as it behaves: bootout returns while the job is
// still going away, a bootstrap of a job still loaded fails with 5, and
// with refuse set it loads a job and then drops it, as it does a program
// it may not spawn.
type fakeLaunchd struct {
	jobs    map[string]*fakeJob // by domain
	forever bool
	refuse  bool
	calls   []string
	slept   time.Duration
	nextPID int
	start   time.Time // when every process started
}

func newFake() *fakeLaunchd {
	return &fakeLaunchd{jobs: map[string]*fakeJob{}, nextPID: 100, start: time.Now().Add(time.Hour)}
}

func (f *fakeLaunchd) job(target string) *fakeJob {
	d := strings.TrimSuffix(target, "/"+Label)
	j := f.jobs[d]
	if j == nil {
		j = &fakeJob{}
		f.jobs[d] = j
	}
	return j
}

func (f *fakeLaunchd) spawn(j *fakeJob) {
	f.nextPID++
	j.pid = f.nextPID
}

func (f *fakeLaunchd) launchd() launchd {
	return launchd{
		run: func(args ...string) (string, error) {
			f.calls = append(f.calls, strings.Join(args, " "))
			switch args[0] {
			case "print":
				j := f.job(args[1])
				if !j.loaded {
					return "", errors.New("could not find service")
				}
				if j.lingering > 0 && !f.forever {
					j.lingering--
					if j.lingering == 0 {
						j.loaded = false
					}
				}
				if j.pid == 0 {
					return "\tstate = not running\n", nil
				}
				return "\tstate = running\n\tpid = " + strconv.Itoa(j.pid) + "\n", nil
			case "bootout":
				j := f.job(args[1])
				if !j.loaded {
					return "", errors.New("no such process")
				}
				j.lingering, j.pid = 3, 0
			case "bootstrap":
				j := f.job(args[1] + "/" + Label)
				if j.loaded {
					return "", errors.New("Bootstrap failed: 5: Input/output error")
				}
				if !f.refuse {
					j.loaded = true
					f.spawn(j)
				}
			case "kickstart":
				j := f.job(args[2])
				if !j.loaded {
					return "", errors.New("could not find service")
				}
				f.spawn(j)
			}
			return "", nil
		},
		sleep:   func(d time.Duration) { f.slept += d },
		started: func(int) (time.Time, error) { return f.start, nil },
		why: func(string) string {
			return "Service could not initialize: Unable to verify trusted spawn"
		},
	}
}

func (f *fakeLaunchd) did(verb string) int {
	n := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, verb) {
			n++
		}
	}
	return n
}

const target = "gui/501/" + Label

func TestInstallFirstTimeBootstraps(t *testing.T) {
	path := filepath.Join(t.TempDir(), Label+".plist")
	f := newFake()
	if err := f.launchd().install("gui/501", path, []byte("v1")); err != nil {
		t.Fatal(err)
	}
	if !f.job(target).loaded || f.did("bootstrap") != 1 || f.did("bootout") != 0 {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestRerunWithTheSamePlistRestartsInPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), Label+".plist")
	f := newFake()
	l := f.launchd()
	if err := l.install("gui/501", path, []byte("v1")); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	if err := l.install("gui/501", path, []byte("v1")); err != nil {
		t.Fatal(err)
	}
	if f.did("kickstart -k "+target) != 1 || f.did("bootout") != 0 || f.did("bootstrap") != 0 {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestRerunWithANewPlistWaitsForTheOldJobToGo(t *testing.T) {
	path := filepath.Join(t.TempDir(), Label+".plist")
	f := newFake()
	l := f.launchd()
	if err := l.install("gui/501", path, []byte("v1")); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	if err := l.install("gui/501", path, []byte("v2")); err != nil {
		t.Fatalf("%v; calls = %v", err, f.calls)
	}
	if !f.job(target).loaded || f.did("bootout") != 1 || f.did("bootstrap") != 1 || f.slept == 0 {
		t.Errorf("calls = %v, slept %v", f.calls, f.slept)
	}
	if b, _ := os.ReadFile(path); string(b) != "v2" {
		t.Errorf("plist = %q", b)
	}
}

func TestAJobThatNeverGoesIsAnErrorNotAHang(t *testing.T) {
	path := filepath.Join(t.TempDir(), Label+".plist")
	f := newFake()
	f.forever = true
	f.job(target).loaded = true
	err := f.launchd().install("gui/501", path, []byte("v2"))
	if err == nil || f.slept < goneWait {
		t.Errorf("err = %v, slept %v", err, f.slept)
	}
	if f.did("bootstrap") != 0 {
		t.Error("bootstrapped over a job still loaded")
	}
}

// launchd accepts the bootstrap, then drops the job because it may not
// spawn the program. Install must fail with launchd's reason, not say it
// is installed.
func TestAJobLaunchdDropsFailsWithItsReason(t *testing.T) {
	path := filepath.Join(t.TempDir(), Label+".plist")
	f := newFake()
	f.refuse = true
	err := f.launchd().install("gui/501", path, []byte("v1"))
	if err == nil || !strings.Contains(err.Error(), "trusted spawn") {
		t.Fatalf("err = %v", err)
	}
	var out bytes.Buffer
	f.calls = nil
	err = f.launchd().installAll([]session{{uid: 501, name: "a-user"}}, path, []byte("v1"), path, &out)
	if err == nil || !strings.Contains(out.String(), "a-user: not running: launchd dropped") {
		t.Errorf("err = %v, out = %q", err, out.String())
	}
}

func TestUninstallWaitsAndRemoves(t *testing.T) {
	path := filepath.Join(t.TempDir(), Label+".plist")
	f := newFake()
	l := f.launchd()
	if err := l.install("gui/501", path, []byte("v1")); err != nil {
		t.Fatal(err)
	}
	if err := l.uninstall("gui/501", path); err != nil {
		t.Fatal(err)
	}
	if f.job(target).loaded {
		t.Error("still loaded")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("plist left behind")
	}
	if err := l.uninstall("gui/501", path); err != nil {
		t.Errorf("a second uninstall failed: %v", err)
	}
}

// Two people are signed in: one already runs Tender, the other does not.
// Both run it after, the running one untouched; a second run with nothing
// changed touches neither; a newer build restarts both.
func TestInstallAllStartsEverySessionAndLeavesARunningOneAlone(t *testing.T) {
	dir := t.TempDir()
	path, exe := filepath.Join(dir, Label+".plist"), filepath.Join(dir, "tender")
	os.WriteFile(exe, []byte("v1"), 0o755)
	os.WriteFile(path, []byte("p1"), 0o644)
	f := newFake()
	f.job("gui/501").loaded = true
	f.spawn(f.job("gui/501"))
	people := []session{{uid: 501, name: "a-user"}, {uid: 502, name: "b-user"}}
	l := f.launchd()
	var out bytes.Buffer
	if err := l.installAll(people, path, []byte("p1"), exe, &out); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	if f.did("kickstart") != 0 || f.did("bootstrap gui/502") != 1 || f.did("bootstrap gui/501") != 0 {
		t.Errorf("calls = %v", f.calls)
	}
	if !strings.Contains(out.String(), "a-user: running") || !strings.Contains(out.String(), "b-user: running") {
		t.Errorf("out = %q", out.String())
	}
	f.calls = nil
	if err := l.installAll(people, path, []byte("p1"), exe, &out); err != nil {
		t.Fatal(err)
	}
	if f.did("kickstart") != 0 || f.did("bootstrap") != 0 || f.did("bootout") != 0 {
		t.Errorf("nothing changed, yet calls = %v", f.calls)
	}
	f.calls = nil
	f.start = time.Now().Add(-time.Hour) // the runs began before this build
	if err := l.installAll(people, path, []byte("p1"), exe, &out); err != nil {
		t.Fatal(err)
	}
	if f.did("kickstart") != 2 {
		t.Errorf("a newer build must restart every run: calls = %v", f.calls)
	}
}

// At the login window no one is signed in: the console belongs to root.
// The plist is written for the next sign-in, and nothing is loaded.
func TestNoOneSignedInWritesThePlistOnly(t *testing.T) {
	if got := loginUIDs("  0 /System/Library/CoreServices/loginwindow.app/Contents/MacOS/loginwindow\n  501 /usr/sbin/cfprefsd\n"); len(got) != 0 {
		t.Errorf("root's login window is no one: %v", got)
	}
	got := loginUIDs("501 /System/Library/CoreServices/loginwindow.app/Contents/MacOS/loginwindow\n 502 /System/Library/CoreServices/loginwindow.app/Contents/MacOS/loginwindow\n")
	if !got[501] || !got[502] || len(got) != 2 {
		t.Errorf("two people signed in: %v", got)
	}
	path := filepath.Join(t.TempDir(), Label+".plist")
	f := newFake()
	if err := f.launchd().installAll(nil, path, []byte("p1"), path, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "p1" || len(f.calls) != 0 {
		t.Errorf("plist %q, calls %v", b, f.calls)
	}
}

// launchd writes the job in the line's prefix, not in its message; a
// reason read from the message alone is always empty.
func TestLaunchdLinesReadsTheReasonFromTheLog(t *testing.T) {
	log := "Timestamp               Ty Process[PID:TID]\n" +
		"2026-12-18 17:35:59.703 E  launchd[1:10291b3] [gui/501/" + Label + " [39865]:] Service could not initialize: Unable to verify trusted spawn, error 0xa1\n" +
		"2026-12-18 17:35:59.703 Df launchd[1:1028bc7] [gui/501 [100023]:] service inactive: " + Label + "\n" +
		"2026-12-18 17:35:59.703 E  launchd[1:10291b3] [gui/502/" + Label + " [39866]:] not this person\n"
	got := launchdLines(log, "gui/501/"+Label)
	if got != "Service could not initialize: Unable to verify trusted spawn, error 0xa1" {
		t.Errorf("got %q", got)
	}
}
