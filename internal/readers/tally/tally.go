// Package tally carries Tally's agent-work reader, which lives in Tally's
// own repository, behind Tender's reader interface.
package tally

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/orchard-suite/tally/reader"
)

// Settings are the reader's settings in tender.yaml.
type Settings struct {
	// Route is an AI gateway's host, such as ai.example.com: only the
	// replies it served are reported. Except reports every reply it did
	// not serve instead. Set one or neither.
	Route  string `yaml:"route"`
	Except string `yaml:"except"`
	// ClaudeURL is where Claude Code sends its requests when its own
	// settings do not say.
	ClaudeURL string `yaml:"claude_url"`
}

// Reader is Tally's reader.
type Reader struct{}

func (Reader) Name() string { return reader.Name }

func (Reader) Versions() []int { return reader.Versions }

func (Reader) Read(ctx context.Context, version int, settings yaml.Node, look json.RawMessage) (any, error) {
	if !slices.Contains(reader.Versions, version) {
		return nil, fmt.Errorf("tally: cannot write version %d", version)
	}
	var s Settings
	if !settings.IsZero() {
		if err := settings.Decode(&s); err != nil {
			return nil, fmt.Errorf("tally settings: %w", err)
		}
	}
	if s.Route != "" && s.Except != "" {
		return nil, fmt.Errorf("tally settings: set route or except, not both")
	}
	var l reader.Look
	if len(look) > 0 {
		if err := json.Unmarshal(look, &l); err != nil {
			return nil, fmt.Errorf("tally look: %w", err)
		}
	}
	c := reader.Config{Route: s.Route, ClaudeURL: s.ClaudeURL}
	if s.Except != "" {
		c.Route, c.Except = s.Except, true
	}
	return reader.Read(ctx, c, l)
}
