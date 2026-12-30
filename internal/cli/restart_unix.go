//go:build !windows

package cli

import (
	"os"
	"syscall"
)

// startAgain becomes the program that is now at path, in this process, so
// the operating system's service manager sees one run go on. The run lock
// is let go with the old program. It returns only when it cannot.
func startAgain(path string) error {
	return syscall.Exec(path, os.Args, os.Environ())
}
