// Package kept makes this machine hold the tools its person holds in the
// estate's Toolshed. The rules of what goes where are Toolshed's own, in
// its reader module's keep package; this package gives them Tender's
// identity, the settings, and the operating system's folders.
package kept

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/orchard-suite/toolshed/reader/keep"
	"gopkg.in/yaml.v3"

	"github.com/orchard-suite/tender/internal/assertion"
	"github.com/orchard-suite/tender/internal/config"
	"github.com/orchard-suite/tender/internal/runlock"
)

const (
	// Every is how often Tender asks which tools its person holds.
	Every = 3 * time.Minute
	// longest bounds one pass, so a slow download never holds up the
	// reports for long. What it got stays, and the next pass goes on.
	longest = 10 * time.Minute
	// busy is how long a pass waits for one another Tender is making.
	busy = time.Minute
)

// Settings are `keep` in the toolshed reader's settings. Without a key
// Tender keeps no tools: it reports what is there.
type Settings struct {
	// Keys are the estate's public keys, one of which signs its list of
	// tools. They come from this machine's settings, never from Toolshed.
	Keys []string `yaml:"keys"`
	// Bin is the folder command lines go to, in place of the operating
	// system's own.
	Bin string `yaml:"bin"`
}

// On reports whether Tender keeps this machine's tools.
func (s Settings) On() bool { return len(s.Keys) > 0 }

// Read takes the settings out of the toolshed reader's.
func Read(node yaml.Node) (Settings, error) {
	var s struct {
		Keep Settings `yaml:"keep"`
	}
	if node.IsZero() {
		return s.Keep, nil
	}
	if err := node.Decode(&s); err != nil {
		return Settings{}, fmt.Errorf("toolshed settings: %w", err)
	}
	return s.Keep, nil
}

// Dir is the folder Tender keeps its own copy of the tools in.
func Dir(p config.Paths) string { return filepath.Join(p.State, "toolshed") }

// Keeper keeps this machine's tools.
type Keeper struct {
	Endpoint  config.Endpoint
	Key       func(context.Context) (assertion.Key, error)
	HTTP      http.RoundTripper
	Dir       string
	UserAgent string
	Now       func() time.Time
	Log       *slog.Logger
	// Home is the person's home folder. Empty is this process's.
	Home string
}

// Pass asks Toolshed once and makes the machine match. On reports whether
// this machine is kept at all.
func (k Keeper) Pass(ctx context.Context) (pass keep.Pass, on bool, err error) {
	s, err := Read(k.Endpoint.Settings)
	if err != nil || !s.On() {
		return keep.Pass{}, false, err
	}
	keys, err := keep.Keys(s.Keys)
	if err != nil {
		return keep.Pass{}, true, fmt.Errorf("toolshed settings: keep.keys: %w", err)
	}
	// `tender once` may run beside the service.
	lock, err := runlock.Wait(k.Dir, busy)
	if err != nil {
		return keep.Pass{}, true, err
	}
	defer lock.Release()
	ctx, cancel := context.WithTimeout(ctx, longest)
	defer cancel()
	bin, pathErr := binFolder(s.Bin, k.Home)
	pass, err = keep.Keeper{
		Toolshed: client{Keeper: k},
		Keys:     keys,
		Dir:      k.Dir,
		Home:     k.Home,
		Bin:      bin,
		Now:      k.Now,
		Log:      k.Log,
	}.Keep(ctx)
	return pass, true, errors.Join(err, pathErr)
}

// Policy is what Claude Code starts with on this machine: the estate's
// managed settings with the person's plugins on them.
func Policy(c *config.Config, p config.Paths) (map[string]any, error) {
	keys, err := estateKeys(c)
	if err != nil {
		return nil, err
	}
	base, err := managed()
	if err != nil {
		return nil, err
	}
	claude, err := claudeFolder()
	if err != nil {
		return nil, err
	}
	return keep.Policy(Dir(p), claude, base, keys)
}

// claudeFolder is where the Claude Code that asks keeps the person's
// settings and plugins: where its own variable says, else ~/.claude.
func claudeFolder() (string, error) {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".claude"), err
}

func estateKeys(c *config.Config) ([]*ecdsa.PublicKey, error) {
	s, err := Read(c.Readers[Reader].Settings)
	if err != nil {
		return nil, err
	}
	if !s.On() {
		return nil, errors.New("Tender does not keep this machine's tools")
	}
	return keep.Keys(s.Keys)
}

// Reader is the reader whose member keeps the tools.
const Reader = "toolshed"
