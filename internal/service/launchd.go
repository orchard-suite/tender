package service

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// launchd is how the LaunchAgent is loaded: launchctl, a clock to wait on
// it, when a process started, and what launchd logged about a job. Tests
// replace them all.
type launchd struct {
	run     func(args ...string) (string, error) // launchctl with args, and what it printed
	sleep   func(time.Duration)
	started func(pid int) (time.Time, error)
	why     func(target string) string // launchd's last words about the job, or ""
}

// gone is how long to wait for launchd to let go of a job it was told to
// unload, and how often to look. settle is how long a job just loaded has
// to be running: launchd loads a job before it checks that it may start
// the program, and drops the job when it may not; a build it has not seen
// before can sit in xpcproxy for some seconds while macOS checks it.
const (
	goneWait   = 10 * time.Second
	goneStep   = 100 * time.Millisecond
	settleWait = 30 * time.Second
	settleStep = 500 * time.Millisecond
)

// job is what `launchctl print` says of a loaded job.
type job struct {
	state    string // running, not running, spawn scheduled, ...
	pid      int
	lastExit string
}

var (
	jobState = regexp.MustCompile(`(?m)^\tstate = (.+)$`)
	jobPID   = regexp.MustCompile(`(?m)^\tpid = (\d+)$`)
	jobExit  = regexp.MustCompile(`(?m)^\tlast exit code = (.+)$`)
)

// job reads a job, and reports whether launchd has it.
func (l launchd) job(target string) (job, bool) {
	out, err := l.run("print", target)
	if err != nil {
		return job{}, false
	}
	var j job
	if m := jobState.FindStringSubmatch(out); m != nil {
		j.state = strings.TrimSpace(m[1])
	}
	if m := jobPID.FindStringSubmatch(out); m != nil {
		j.pid, _ = strconv.Atoi(m[1])
	}
	if m := jobExit.FindStringSubmatch(out); m != nil {
		j.lastExit = strings.TrimSpace(m[1])
	}
	return j, true
}

func (j job) running() bool { return j.state == "running" && j.pid > 0 }

// loaded reports whether the job is loaded in the domain.
func (l launchd) loaded(target string) bool { _, ok := l.job(target); return ok }

// unload boots the job out and waits until launchd no longer has it:
// bootout returns before the job is gone, and a bootstrap that follows too
// soon fails with "Bootstrap failed: 5".
func (l launchd) unload(target string) error {
	if !l.loaded(target) {
		return nil
	}
	_, _ = l.run("bootout", target) // a job that left on its own is fine
	for waited := time.Duration(0); waited < goneWait; waited += goneStep {
		if !l.loaded(target) {
			return nil
		}
		l.sleep(goneStep)
	}
	return fmt.Errorf("launchd still has %s %v after bootout", target, goneWait)
}

// differs reports whether the file at path holds something other than b.
func differs(path string, b []byte) (bool, error) {
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return !bytes.Equal(old, b), nil
}

// start leaves the job in domain running on the plist at path: a loaded
// job is restarted in place, so it runs the program now at its path; a job
// not loaded is bootstrapped. Then it waits for launchd to run it, and
// says why when launchd will not.
func (l launchd) start(domain, path string) error {
	target := domain + "/" + Label
	if l.loaded(target) {
		if _, err := l.run("kickstart", "-k", target); err != nil {
			return err
		}
	} else if _, err := l.run("bootstrap", domain, path); err != nil {
		return err
	}
	return l.settle(target)
}

// settle waits for a job just started to be running.
func (l launchd) settle(target string) error {
	var j job
	for waited := time.Duration(0); ; waited += settleStep {
		var ok bool
		if j, ok = l.job(target); !ok {
			return fmt.Errorf("launchd dropped %s after loading it%s", target, l.reason(target))
		}
		if j.running() {
			return nil
		}
		if waited >= settleWait {
			break
		}
		l.sleep(settleStep)
	}
	msg := fmt.Sprintf("%s is loaded but %s", target, orElse(j.state, "not running"))
	if j.lastExit != "" && j.lastExit != "(never exited)" {
		msg += ", last exit code " + j.lastExit
	}
	return errors.New(msg + l.reason(target))
}

func (l launchd) reason(target string) string {
	if l.why == nil {
		return ""
	}
	if w := l.why(target); w != "" {
		return ": " + w
	}
	return ""
}

// install leaves the job loaded on what plist says, whatever was there
// before: a changed plist, or a job not loaded, is unloaded and
// bootstrapped afresh; a loaded job with the same plist is restarted.
func (l launchd) install(domain, path string, plist []byte) error {
	changed, err := differs(path, plist)
	if err != nil {
		return err
	}
	if changed {
		if err := l.unload(domain + "/" + Label); err != nil {
			return err
		}
		if err := writeFile(path, string(plist)); err != nil {
			return err
		}
	}
	return l.start(domain, path)
}

// session is a person signed in to the Mac, whose GUI domain runs the
// LaunchAgent.
type session struct {
	uid   int
	name  string
	state string // the path of their Tender state file, or ""
}

// loginUIDs reads `ps -axo uid=,comm=` for the people with a loginwindow.
func loginUIDs(ps string) map[int]bool {
	uids := map[int]bool{}
	for _, line := range strings.Split(ps, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || filepath.Base(strings.Join(f[1:], " ")) != "loginwindow" {
			continue
		}
		if uid, err := strconv.Atoi(f[0]); err == nil && uid != 0 {
			uids[uid] = true
		}
	}
	return uids
}

func (s session) domain() string { return fmt.Sprintf("gui/%d", s.uid) }

// installAll writes the plist every session loads, and leaves the job
// running in each session signed in now. A job already running this
// plist and this build of exe is left alone; one that runs an older build
// is restarted. It says for each person whether Tender runs, and how
// their readers' last sends went, and fails when it does not run for
// someone.
func (l launchd) installAll(people []session, path string, plist []byte, exe string, out io.Writer) error {
	changed, err := differs(path, plist)
	if err != nil {
		return err
	}
	if changed {
		for _, p := range people {
			if err := l.unload(p.domain() + "/" + Label); err != nil {
				return err
			}
		}
		if err := writeFile(path, string(plist)); err != nil {
			return err
		}
	}
	if len(people) == 0 {
		fmt.Fprintln(out, "no one is signed in: Tender starts at the next sign-in")
		return nil
	}
	failed := 0
	for _, p := range people {
		target := p.domain() + "/" + Label
		j, ok := l.job(target)
		var err error
		switch {
		case !changed && ok && j.running() && l.current(j.pid, exe):
		default:
			if err = l.start(p.domain(), path); err == nil {
				j, _ = l.job(target)
			}
		}
		if err != nil {
			failed++
			fmt.Fprintf(out, "%s: not running: %v\n", p.name, err)
		} else {
			fmt.Fprintf(out, "%s: running, pid %d\n", p.name, j.pid)
		}
		readerLines(out, p.state)
	}
	if failed > 0 {
		return fmt.Errorf("tender does not run for %d of %d signed-in people", failed, len(people))
	}
	return nil
}

// current reports whether the process pid started after exe last
// changed, so it runs the build at exe now.
func (l launchd) current(pid int, exe string) bool {
	fi, err := os.Stat(exe)
	if err != nil || l.started == nil {
		return false
	}
	at, err := l.started(pid)
	return err == nil && !at.Before(fi.ModTime())
}

// uninstallAll unloads the job from each session and removes the plist.
func (l launchd) uninstallAll(people []session, path string) error {
	for _, p := range people {
		if err := l.unload(p.domain() + "/" + Label); err != nil {
			return err
		}
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// uninstall unloads the job and removes its plist.
func (l launchd) uninstall(domain, path string) error {
	if err := l.unload(domain + "/" + Label); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// launchdLines keeps, from `log show --style compact`, the last few
// distinct messages launchd wrote about the job at target.
func launchdLines(log, target string) string {
	var said []string
	for _, line := range strings.Split(log, "\n") {
		if !strings.Contains(line, "["+target) {
			continue
		}
		i := strings.Index(line, ":] ")
		if i < 0 {
			continue
		}
		msg := strings.TrimSpace(line[i+3:])
		if len(said) == 0 || said[len(said)-1] != msg {
			said = append(said, msg)
		}
	}
	if len(said) > 3 {
		said = said[len(said)-3:]
	}
	return strings.Join(said, "; ")
}

func orElse(s, d string) string {
	if s == "" {
		return d
	}
	return s
}
