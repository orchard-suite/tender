package kept

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/orchard-suite/tender/internal/config"
)

// binFolder is where this person's command lines go: the settings' own
// folder, or Toolshed\bin beside their other programs. It puts the folder
// on the person's PATH, which new windows read.
func binFolder(set, home string) (string, error) {
	bin := config.ExpandHome(set)
	if bin == "" {
		local := os.Getenv("LOCALAPPDATA")
		if home != "" {
			local = filepath.Join(home, "AppData", "Local")
		}
		if local == "" {
			return "", errors.New("LOCALAPPDATA is not set")
		}
		bin = filepath.Join(local, "Toolshed", "bin")
	}
	if home != "" {
		return bin, nil // another home than this person's: a test
	}
	if err := onPath(bin); err != nil {
		return bin, fmt.Errorf("put %s on the PATH: %w", bin, err)
	}
	return bin, nil
}

func onPath(bin string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	// The value is read as it is written, with its %NAMES% left in.
	path, _, err := k.GetStringValue("Path")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	next, add := withFolder(path, bin)
	if !add {
		return nil
	}
	if err := k.SetExpandStringValue("Path", next); err != nil {
		return err
	}
	tell()
	return nil
}

// tell has Explorer read the environment again, so the next window it
// opens has the new PATH.
func tell() {
	name, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	const broadcast, settingChange, abortIfHung = 0xFFFF, 0x001A, 0x0002
	windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").
		Call(broadcast, settingChange, 0, uintptr(unsafe.Pointer(name)), abortIfHung, 2000, 0)
}

// withFolder adds a folder to a PATH that does not have it.
func withFolder(path, folder string) (string, bool) {
	for _, p := range strings.Split(path, ";") {
		if e, err := registry.ExpandString(p); err == nil {
			p = e
		}
		if strings.EqualFold(strings.TrimRight(p, `\`), strings.TrimRight(folder, `\`)) {
			return path, false
		}
	}
	if path = strings.TrimRight(path, ";"); path != "" {
		path += ";"
	}
	return path + folder, true
}
