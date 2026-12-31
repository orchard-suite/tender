//go:build darwin || linux

package service

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// replaceable says who but an administrator could put another program at
// path, or nil: the program and every folder above it belong to an
// administrator, and nobody else may write to them. A sticky folder lets
// people add to it, and never take what is another's.
func replaceable(path string, administrator func(uid uint32) bool, group uint32) error {
	for p := path; ; p = filepath.Dir(p) {
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("%s does not say who owns it", p)
		}
		mode := fi.Mode()
		switch {
		case st.Uid != 0 && !administrator(st.Uid):
			return fmt.Errorf("%s belongs to a person who is not an administrator", p)
		case mode.Perm()&0o002 != 0 && mode&fs.ModeSticky == 0:
			return fmt.Errorf("everybody may write to %s", p)
		case mode.Perm()&0o020 != 0 && mode&fs.ModeSticky == 0 && st.Gid != 0 && st.Gid != group:
			return fmt.Errorf("a group that is not the administrators' may write to %s", p)
		}
		if p == filepath.Dir(p) {
			return nil
		}
	}
}
