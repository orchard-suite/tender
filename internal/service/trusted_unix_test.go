//go:build darwin || linux

package service

import (
	"os"
	"path/filepath"
	"testing"
)

// What runs for every person is only ever a program an administrator put
// there: one somebody else could replace is refused.
func TestAProgramOthersCouldReplaceIsRefused(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bin")
	exe := filepath.Join(dir, "tender")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	me := uint32(os.Getuid())
	admin := func(uid uint32) bool { return uid == me }
	const nobodys = 1 << 30
	if err := replaceable(exe, admin, nobodys); err != nil {
		t.Fatalf("an administrator's program: %v", err)
	}
	if me != 0 {
		if err := replaceable(exe, func(uint32) bool { return false }, nobodys); err == nil {
			t.Error("a person's own program was taken for everybody's")
		}
	}
	for name, c := range map[string]struct {
		path string
		mode os.FileMode
	}{
		"the program, by everybody": {exe, 0o757},
		"its folder, by everybody":  {dir, 0o757},
		"its folder, by a group":    {dir, 0o775},
	} {
		if err := os.Chmod(c.path, c.mode); err != nil {
			t.Fatal(err)
		}
		if err := replaceable(exe, admin, nobodys); err == nil && (os.Getgid() != 0 || c.mode&0o002 != 0) {
			t.Errorf("%s: taken", name)
		}
		if err := os.Chmod(c.path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}
