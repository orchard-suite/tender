package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func plistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", Label+".plist"), nil
}

func system() launchd {
	return launchd{run: func(args ...string) error { return run("launchctl", args...) }, sleep: time.Sleep}
}

func domain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

// Install writes the LaunchAgent and leaves it loaded on this build, as
// often as it is run.
func Install(s Spec) (string, error) {
	path, err := plistPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(s.LogDir, 0o700); err != nil {
		return "", err
	}
	if err := system().install(domain(), Label, path, []byte(LaunchAgent(s))); err != nil {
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
	return path, system().uninstall(domain(), Label, path)
}

// allUsersPlist is the LaunchAgent launchd loads in every person's
// session.
const allUsersPlist = "/Library/LaunchAgents/" + Label + ".plist"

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

// InstallAll writes the LaunchAgent every person's session loads, and
// loads it now for the person at the screen. It needs root. A person's
// own LaunchAgent has the same label, so one session never runs two.
func InstallAll(s Spec) (string, error) {
	if os.Geteuid() != 0 {
		return "", errors.New("--all-users needs root")
	}
	plist := []byte(LaunchAgent(Spec{Exe: s.Exe}))
	uid := consoleUser()
	if uid == 0 {
		return allUsersPlist, writeFile(allUsersPlist, string(plist))
	}
	return allUsersPlist, system().install(fmt.Sprintf("gui/%d", uid), Label, allUsersPlist, plist)
}

// UninstallAll stops the LaunchAgent for the person at the screen and
// removes it for everyone.
func UninstallAll() (string, error) {
	if os.Geteuid() != 0 {
		return "", errors.New("--all-users needs root")
	}
	uid := consoleUser()
	if uid == 0 {
		if err := os.Remove(allUsersPlist); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		return allUsersPlist, nil
	}
	return allUsersPlist, system().uninstall(fmt.Sprintf("gui/%d", uid), Label, allUsersPlist)
}
