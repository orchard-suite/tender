// Package toolshed carries Toolshed's agent-tooling reader, which lives in
// Toolshed's own repository, behind Tender's reader interface.
package toolshed

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/orchard-suite/toolshed/reader"

	"github.com/orchard-suite/tender/internal/config"
	"github.com/orchard-suite/tender/internal/kept"
)

// Settings are the reader's settings in tender.yaml.
type Settings struct {
	// CLIs are more command lines to look for, beside the agent ones and
	// the ones Toolshed asks for.
	CLIs []string `yaml:"clis"`
	// Keep has Tender keep the person's tools (internal/kept), and then
	// the report says what it keeps.
	Keep kept.Settings `yaml:"keep"`
}

// Look is what Toolshed's answer asks the reader to look for.
type Look struct {
	// CLIs are the command lines the shed admits.
	CLIs []string `json:"clis"`
	// Tools are the command lines and desktop apps the shed admits, with
	// the other names each is installed under.
	Tools []reader.Tool `json:"tools"`
}

// Reader is Toolshed's reader.
type Reader struct{}

func (Reader) Name() string { return reader.Name }

func (Reader) Versions() []int { return reader.Versions }

func (Reader) Read(ctx context.Context, version int, settings yaml.Node, look json.RawMessage) (any, error) {
	if !slices.Contains(reader.Versions, version) {
		return nil, fmt.Errorf("toolshed: cannot write version %d", version)
	}
	var s Settings
	if !settings.IsZero() {
		if err := settings.Decode(&s); err != nil {
			return nil, fmt.Errorf("toolshed settings: %w", err)
		}
	}
	var l Look
	if len(look) > 0 {
		if err := json.Unmarshal(look, &l); err != nil {
			return nil, fmt.Errorf("toolshed look: %w", err)
		}
	}
	c := reader.Config{CLIs: append(s.CLIs, l.CLIs...), Tools: l.Tools, ReportVersion: version}
	if s.Keep.On() {
		paths, err := config.DefaultPaths()
		if err != nil {
			return nil, err
		}
		c.Kept = kept.Dir(paths)
	}
	return reader.Read(ctx, c)
}
