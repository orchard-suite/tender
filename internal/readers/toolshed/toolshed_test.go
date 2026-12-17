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
	// A command line only the member's answer names, as a pack placed it,
	// and one it names under another command.
	os.WriteFile(filepath.Join(bin, "pim"), []byte("#!/bin/sh\necho pim 1.2.0\n"), 0o755)
	os.WriteFile(filepath.Join(bin, "acme-notes"), []byte("#!/bin/sh\necho notes 3.0.0\n"), 0o755)
	var settings yaml.Node
	if err := yaml.Unmarshal([]byte("clis: [hedge]"), &settings); err != nil {
		t.Fatal(err)
	}
	r := Reader{}
	if !treader.Supports(r, 1) || !treader.Supports(r, 2) {
		t.Fatal("the reader must write report versions 1 and 2")
	}
	look := json.RawMessage(`{"clis":["pim"],"tools":[{"name":"pim","kind":"cli"},{"name":"notes","kind":"cli","aliases":["acme-notes"]}]}`)
	report, err := r.Read(context.Background(), 2, *settings.Content[0], look)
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
	if !strings.Contains(string(top["apps"]), `"name":"notes","kind":"cli","version":"3.0.0"`) {
		t.Errorf("a tool the answer names is found under its other names: %s", top["apps"])
	}
	if _, ok := top["host"]; !ok {
		t.Errorf("version 2 carries the host name: %s", b)
	}
	one, err := r.Read(context.Background(), 1, yaml.Node{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := treader.Encode(one); strings.Contains(string(b), `"host"`) {
		t.Errorf("version 1 has no host: %s", b)
	}
	if _, err := r.Read(context.Background(), 3, yaml.Node{}, nil); err == nil {
		t.Error("version 3 must be refused")
	}
}
