package toolshed

import (
	"context"
	"encoding/json"
	"testing"

	"gopkg.in/yaml.v3"

	treader "github.com/orchard-suite/tender/internal/reader"
)

func TestReadsWithinTheLimit(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var settings yaml.Node
	if err := yaml.Unmarshal([]byte("clis: [hedge]"), &settings); err != nil {
		t.Fatal(err)
	}
	r := Reader{}
	if !treader.Supports(r, 1) {
		t.Fatal("the reader must write report version 1")
	}
	report, err := r.Read(context.Background(), 1, *settings.Content[0])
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
	if _, err := r.Read(context.Background(), 2, yaml.Node{}); err == nil {
		t.Error("version 2 must be refused")
	}
}
