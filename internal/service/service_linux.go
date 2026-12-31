package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func unitPath() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "systemd", "user", Unit), nil
}

// Install writes the systemd user unit, enables it, and (re)starts it.
func Install(s Spec) (string, error) {
	path, err := unitPath()
	if err != nil {
		return "", err
	}
	if err := writeFile(path, SystemdUnit(s)); err != nil {
		return "", err
	}
	for _, args := range [][]string{
		{"--user", "daemon-reload"},
		{"--user", "enable", Unit},
		{"--user", "restart", Unit},
	} {
		if err := run("systemctl", args...); err != nil {
			return "", err
		}
	}
	return path, nil
}

// Uninstall stops and disables the unit and removes it.
func Uninstall() (string, error) {
	path, err := unitPath()
	if err != nil {
		return "", err
	}
	_ = run("systemctl", "--user", "disable", "--now", Unit)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	_ = run("systemctl", "--user", "daemon-reload")
	return path, nil
}

// allUsersUnit is the user unit every person's systemd loads.
const allUsersUnit = "/etc/systemd/user/" + Unit

// InstallAll writes the user unit for every person and enables it, so it
// starts at each person's next sign-in. It needs root.
func InstallAll(s Spec) (string, error) {
	if os.Geteuid() != 0 {
		return "", errors.New("--all-users needs root")
	}
	if err := replaceable(s.Exe, func(uint32) bool { return false }, 0); err != nil {
		return "", fmt.Errorf("%w; put it in /usr/local/bin, then install it again", err)
	}
	if err := writeFile(allUsersUnit, SystemdUnit(s)); err != nil {
		return "", err
	}
	return allUsersUnit, run("systemctl", "--global", "enable", Unit)
}

// UninstallAll disables the unit for every person and removes it. It
// needs root.
func UninstallAll() (string, error) {
	if os.Geteuid() != 0 {
		return "", errors.New("--all-users needs root")
	}
	_ = run("systemctl", "--global", "disable", Unit)
	if err := os.Remove(allUsersUnit); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return allUsersUnit, nil
}
