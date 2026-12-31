package service

import (
	"os"
	"path/filepath"
	"testing"
)

// What runs for every person is only ever a program an administrator put
// there: Windows' own programs are, and one in a person's folder is not.
func TestAProgramOthersCouldReplaceIsRefused(t *testing.T) {
	if err := checkTrusted(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")); err != nil {
		t.Errorf("Windows' own program: %v", err)
	}
	if err := checkTrusted(os.Getenv("ProgramFiles")); err != nil {
		t.Errorf("Program Files: %v", err)
	}
	exe := filepath.Join(t.TempDir(), "tender.exe")
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	// Whoever runs this may replace it, and so may everybody.
	if err := run("icacls", exe, "/grant", "*S-1-5-32-545:(M)"); err != nil {
		t.Fatal(err)
	}
	if err := checkTrusted(exe); err == nil {
		t.Error("a program every person may change was taken")
	}
}
