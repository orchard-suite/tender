package service

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func plistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", Label+".plist"), nil
}

func system() launchd {
	return launchd{
		run: func(args ...string) (string, error) {
			out, err := exec.Command("launchctl", args...).CombinedOutput()
			if err != nil {
				return string(out), fmt.Errorf("launchctl %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
			}
			return string(out), nil
		},
		sleep:   time.Sleep,
		started: started,
		why:     launchdSaid,
	}
}

// started is when a process began.
func started(pid int) (time.Time, error) {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return time.Time{}, err
	}
	tv := kp.Proc.P_starttime
	return time.Unix(tv.Sec, int64(tv.Usec)*1000), nil
}

// launchdSaid is launchd's last few lines about the job in the unified
// log: why it would not spawn the program, when it would not. launchd
// names the job in the line's prefix, "[gui/501/<label> [pid]:]", and the
// message holds the label in its own words.
func launchdSaid(target string) string {
	label := target[strings.LastIndex(target, "/")+1:]
	out, err := exec.Command("log", "show", "--last", "2m", "--style", "compact",
		"--predicate", fmt.Sprintf(`process == "launchd" AND eventMessage CONTAINS %q`, label)).Output()
	if err != nil {
		return ""
	}
	return launchdLines(string(out), target)
}

func domain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

// Install writes the LaunchAgent and leaves it running on this build, as
// often as it is run.
func Install(s Spec) (string, error) {
	path, err := plistPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(s.LogDir, 0o700); err != nil {
		return "", err
	}
	if err := system().install(domain(), path, []byte(LaunchAgent(s))); err != nil {
		return "", err
	}
	return path, nil
}

// Uninstall stops the LaunchAgent and removes it.
func Uninstall() (string, error) {
	path, err := plistPath()
	if err != nil {
		return "", err
	}
	return path, system().uninstall(domain(), path)
}

// allUsersPlist is the LaunchAgent launchd loads in every person's
// session.
const allUsersPlist = "/Library/LaunchAgents/" + Label + ".plist"

// signedIn is everyone with a session on the Mac now: each person signed
// in has a loginwindow of their own, the one at the screen and the ones
// switched away from. The login window itself runs as root, and is no
// one.
func signedIn() ([]session, error) {
	out, err := exec.Command("ps", "-axo", "uid=,comm=").Output()
	if err != nil {
		return nil, err
	}
	uids := loginUIDs(string(out))
	if uid := consoleUser(); uid != 0 {
		uids[uid] = true
	}
	people := make([]session, 0, len(uids))
	for uid := range uids {
		p := session{uid: uid, name: strconv.Itoa(uid)}
		if u, err := user.LookupId(strconv.Itoa(uid)); err == nil {
			p.name = u.Username
			p.state = filepath.Join(u.HomeDir, "Library", "Application Support", "tender", "state.json")
		}
		people = append(people, p)
	}
	sort.Slice(people, func(i, j int) bool { return people[i].uid < people[j].uid })
	return people, nil
}

// consoleUser is the person signed in at the screen, or 0 when no one is.
func consoleUser() int {
	fi, err := os.Stat("/dev/console")
	if err != nil {
		return 0
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return int(st.Uid)
	}
	return 0
}

// adminGroup is macOS's group of administrators.
const adminGroup = 80

// administrator says whether a person may administer this Mac.
func administrator(uid uint32) bool {
	u, err := user.LookupId(strconv.FormatUint(uint64(uid), 10))
	if err != nil {
		return false
	}
	groups, err := u.GroupIds()
	return err == nil && slices.Contains(groups, strconv.Itoa(adminGroup))
}

// InstallAll writes the LaunchAgent every person's session loads, and
// leaves it running for everyone signed in now. It needs root. A person's
// own LaunchAgent has the same label, so one session never runs two.
func InstallAll(s Spec) (string, error) {
	if os.Geteuid() != 0 {
		return "", errors.New("--all-users needs root")
	}
	if err := replaceable(s.Exe, administrator, adminGroup); err != nil {
		return "", fmt.Errorf("%w; put it in /usr/local/bin, then install it again", err)
	}
	people, err := signedIn()
	if err != nil {
		return "", err
	}
	out := s.Out
	if out == nil {
		out = io.Discard
	}
	return allUsersPlist, system().installAll(people, allUsersPlist, []byte(LaunchAgent(Spec{Exe: s.Exe})), s.Exe, out)
}

// UninstallAll stops the LaunchAgent for everyone signed in and removes
// it for everyone.
func UninstallAll() (string, error) {
	if os.Geteuid() != 0 {
		return "", errors.New("--all-users needs root")
	}
	people, err := signedIn()
	if err != nil {
		return "", err
	}
	return allUsersPlist, system().uninstallAll(people, allUsersPlist)
}
