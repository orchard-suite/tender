package kept

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The policy Tender answers takes the place of every managed setting, so
// one it read otherwise than Claude Code does would be a setting lost.
func TestManagedFilesCombineAsClaudeCodeCombinesThem(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"managed-settings.json":           `{"env":{"A":"1","B":"1"},"permissions":{"deny":["x"]},"model":"one","extraKnownMarketplaces":{"shop":{"source":{"source":"github"},"autoUpdate":true}}}`,
		"managed-settings.d/20-b.json":    `{"env":{"B":"3"},"permissions":{"deny":["x","z"]},"extraKnownMarketplaces":{"shop":{"source":{"source":"directory"}}}}`,
		"managed-settings.d/10-a.json":    `{"env":{"B":"2","C":"2"},"permissions":{"deny":["y"]},"model":"two","policyHelper":{"path":"/p"}}`,
		"managed-settings.d/.hidden.json": `{"model":"hidden"}`,
		"managed-settings.d/notes.txt":    `not json`,
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := fileSettings(dir)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]any
	json.Unmarshal([]byte(`{"env":{"A":"1","B":"3","C":"2"},"permissions":{"deny":["x","y","z"]},"model":"two","policyHelper":{"path":"/p"},
		"extraKnownMarketplaces":{"shop":{"source":{"source":"directory"}}}}`), &want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	os.WriteFile(filepath.Join(dir, "managed-settings.d", "30.json"), []byte("{"), 0o644)
	if _, err := fileSettings(dir); err == nil {
		t.Error("a file that cannot be read is said, never left out")
	}
}
