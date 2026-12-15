package cli

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/orchard-suite/tender/internal/config"
)

// TestLoadsTheMachineFileFirst reads the estate's settings with the
// person's under them, and picks up a change to either.
func TestLoadsTheMachineFileFirst(t *testing.T) {
	dir := t.TempDir()
	e := &env{
		paths: config.Paths{Config: filepath.Join(dir, "person.yaml"), Machine: filepath.Join(dir, "machine.yaml"), State: dir, Logs: dir},
		log:   slog.New(slog.NewJSONHandler(io.Discard, nil)),
		out:   io.Discard,
		now:   time.Now,
	}
	c, _, err := e.loadConfigStamp()
	if err != nil || len(c.Endpoints()) != 0 {
		t.Fatalf("with neither file every reader is off, got %v %v", c, err)
	}
	os.WriteFile(e.paths.Machine, []byte("readers: {toolshed: {address: https://toolshed.example.com}}\n"), 0o644)
	os.WriteFile(e.paths.Config, []byte("readers: {toolshed: {address: https://elsewhere.example.com}, muster: {address: https://muster.example.com}}\n"), 0o600)
	c, stamp, err := e.loadConfigStamp()
	if err != nil {
		t.Fatal(err)
	}
	if eps := c.Endpoints(); len(eps) != 2 || eps[1].Audience() != "https://toolshed.example.com" {
		t.Errorf("the machine's toolshed and the person's muster, got %+v", eps)
	}
	later := stamp.Add(time.Minute)
	os.Chtimes(e.paths.Machine, later, later)
	if _, s, _ := e.loadConfigStamp(); !s.Equal(later) {
		t.Error("a change to the machine's file is a change")
	}
	os.WriteFile(e.paths.Machine, []byte("readers: [\n"), 0o644)
	if _, _, err := e.loadConfigStamp(); err == nil {
		t.Error("a broken machine file is an error, never ignored")
	}
}
