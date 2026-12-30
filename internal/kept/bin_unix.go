//go:build !windows

package kept

import (
	"path/filepath"
	"runtime"

	"golang.org/x/sys/unix"

	"github.com/orchard-suite/tender/internal/config"
)

// estateBin is the folder an estate's device management makes on a Mac
// for this person's command lines, and puts on every shell's PATH.
const estateBin = "/usr/local/toolshed/bin"

// binFolder is where this person's command lines go: the settings' own
// folder, the one device management made, or ~/.local/bin.
func binFolder(set, home string) (string, error) {
	if set != "" {
		return config.ExpandHome(set), nil
	}
	if runtime.GOOS == "darwin" && unix.Access(estateBin, unix.W_OK) == nil {
		return estateBin, nil
	}
	if home == "" {
		return config.ExpandHome("~/.local/bin"), nil
	}
	return filepath.Join(home, ".local", "bin"), nil
}
