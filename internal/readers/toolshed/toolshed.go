// Package toolshed carries Toolshed's agent-tooling reader, which lives in
// Toolshed's own repository, behind Tender's reader interface.
package toolshed

import (
	"context"
	"fmt"

	"gopkg.in/yaml.v3"

	"github.com/orchard-suite/toolshed/reader"
)

// Settings are the reader's settings in tender.yaml.
type Settings struct {
	// CLIs are more command lines to look for, beside the agent ones.
	CLIs []string `yaml:"clis"`
}

// Reader is Toolshed's reader.
type Reader struct{}

func (Reader) Name() string { return reader.Name }

func (Reader) Versions() []int { return []int{reader.Version} }

func (Reader) Read(ctx context.Context, version int, settings yaml.Node) (any, error) {
	if version != reader.Version {
		return nil, fmt.Errorf("toolshed: cannot write version %d", version)
	}
	var s Settings
	if !settings.IsZero() {
		if err := settings.Decode(&s); err != nil {
			return nil, fmt.Errorf("toolshed settings: %w", err)
		}
	}
	return reader.Read(ctx, reader.Config{CLIs: s.CLIs})
}
