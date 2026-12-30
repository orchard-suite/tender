package kept

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

// helperKey is the managed setting that names the program Claude Code
// asks for its policy.
const helperKey = "policyHelper"

// Claude Code reads one source of managed settings, and the program it
// asks answers in place of all of it. So the policy starts from the
// source that named the program: device management's first, else the
// managed settings files.
func managed() (map[string]any, error) {
	device, err := deviceSettings()
	if err != nil {
		return nil, err
	}
	if _, ok := device[helperKey]; ok {
		return device, nil
	}
	return fileSettings(managedFolder())
}

// fileSettings reads managed-settings.json and the files beside it in
// managed-settings.d, by name, as Claude Code does.
func fileSettings(dir string) (map[string]any, error) {
	files := []string{filepath.Join(dir, "managed-settings.json")}
	drop := filepath.Join(dir, "managed-settings.d")
	entries, err := os.ReadDir(drop)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries { // sorted by name
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && !strings.HasPrefix(e.Name(), ".") {
			files = append(files, filepath.Join(drop, e.Name()))
		}
	}
	out := map[string]any{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var one map[string]any
		if err := json.Unmarshal(b, &one); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		out = merge(out, one, "")
	}
	return out, nil
}

// whole are the settings Claude Code takes from the last file that sets
// them, and the ones whose every entry it takes so.
var (
	whole   = []string{"fallbackModel", "modelPicker"}
	entries = []string{"extraKnownMarketplaces", "managedMcpServers"}
)

// merge lays a later file on the ones before it: an object key by key, a
// list by adding what it lacks, and anything else by replacing.
func merge(base, over map[string]any, at string) map[string]any {
	out := maps.Clone(base)
	for k, v := range over {
		if at == "" && slices.Contains(whole, k) || slices.Contains(entries, at) {
			out[k] = v
			continue
		}
		switch v := v.(type) {
		case map[string]any:
			if was, ok := out[k].(map[string]any); ok {
				out[k] = merge(was, v, strings.TrimPrefix(at+"."+k, "."))
				continue
			}
		case []any:
			if was, ok := out[k].([]any); ok {
				out[k] = union(was, v)
				continue
			}
		}
		out[k] = v
	}
	return out
}

func union(a, b []any) []any {
	out := slices.Clone(a)
	for _, v := range b {
		if !slices.ContainsFunc(out, func(have any) bool { return reflect.DeepEqual(have, v) }) {
			out = append(out, v)
		}
	}
	return out
}
