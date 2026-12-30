package kept

import (
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"

	"howett.net/plist"
)

func managedFolder() string { return "/Library/Application Support/ClaudeCode" }

// deviceSettings reads what a configuration profile sets for Claude Code:
// for this person, else for the Mac.
func deviceSettings() (map[string]any, error) {
	const root, name = "/Library/Managed Preferences", "com.anthropic.claudecode.plist"
	at := []string{filepath.Join(root, name)}
	if u, err := user.Current(); err == nil {
		at = append([]string{filepath.Join(root, u.Username, name)}, at...)
	}
	for _, p := range at {
		b, err := os.ReadFile(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var out map[string]any
		if _, err := plist.Unmarshal(b, &out); err != nil {
			return nil, err
		}
		return out, nil
	}
	return nil, nil
}
