package toolshed

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	treader "github.com/orchard-suite/tender/internal/reader"
)

func TestReadsWithinTheLimit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in command line is a shell script")
	}
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	// A command line only the member's answer names, as a pack placed it.
	os.WriteFile(filepath.Join(bin, "pim"), []byte("#!/bin/sh\necho pim 1.2.0\n"), 0o755)
	var settings yaml.Node
	if err := yaml.Unmarshal([]byte("clis: [hedge]"), &settings); err != nil {
		t.Fatal(err)
	}
	r := Reader{}
	if !treader.Supports(r, 1) {
		t.Fatal("the reader must write report version 1")
	}
	report, err := r.Read(context.Background(), 1, *settings.Content[0], json.RawMessage(`{"clis":["pim"]}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := treader.Encode(report)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"apps", "plugins", "marketplaces", "skills", "agents", "mcpServers"} {
		if _, ok := top[k]; !ok {
			t.Errorf("the report lacks %s", k)
		}
	}
	if !strings.Contains(string(top["apps"]), `"name":"pim","kind":"cli","version":"1.2.0"`) {
		t.Errorf("a command line the answer names is looked for: %s", top["apps"])
	}
	if _, err := r.Read(context.Background(), 2, yaml.Node{}, nil); err == nil {
		t.Error("version 2 must be refused")
	}
}
