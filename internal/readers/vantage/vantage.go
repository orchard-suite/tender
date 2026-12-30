// Package vantage carries Vantage's reader, which lives in Vantage's own
// repository, behind Tender's reader interface.
package vantage

import (
	"context"
	"encoding/json"
	"fmt"

	"gopkg.in/yaml.v3"

	"github.com/orchard-suite/vantage/reader"
)

// Reader is Vantage's reader. It takes no settings.
type Reader struct{}

func (Reader) Name() string { return reader.Name }

func (Reader) Versions() []int { return []int{reader.Version} }

func (Reader) Read(ctx context.Context, version int, _ yaml.Node, _ json.RawMessage) (any, error) {
	if version != reader.Version {
		return nil, fmt.Errorf("vantage: cannot write version %d", version)
	}
	return reader.Read(ctx)
}
