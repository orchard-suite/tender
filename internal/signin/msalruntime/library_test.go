package msalruntime

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"testing"
	"testing/fstest"

	"github.com/orchard-suite/tender/internal/signin"
)

func libFS(t *testing.T, body []byte, sum string) fstest.MapFS {
	t.Helper()
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	w.Write(body)
	w.Close()
	return fstest.MapFS{
		"lib/msalruntime-darwin-arm64.dylib.gz":     {Data: gz.Bytes()},
		"lib/msalruntime-darwin-arm64.dylib.sha256": {Data: []byte(sum + "\n")},
	}
}

func hash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func TestExtractWritesTheLibraryUnderItsHash(t *testing.T) {
	body := []byte("a library")
	dir := t.TempDir()
	fsys := libFS(t, body, hash(body))
	path, err := extract(fsys, dir, "darwin", "arm64")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, body) {
		t.Errorf("wrote %q", got)
	}
	again, err := extract(fsys, dir, "darwin", "arm64")
	if err != nil || again != path {
		t.Errorf("a second run uses the same file: %s %v", again, err)
	}
	os.WriteFile(path, []byte("changed"), 0o600)
	if _, err := extract(fsys, dir, "darwin", "arm64"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, body) {
		t.Error("a file that lost its hash is written again")
	}
}

func TestExtractRefusals(t *testing.T) {
	body := []byte("a library")
	if _, err := extract(libFS(t, body, hash([]byte("another"))), t.TempDir(), "darwin", "arm64"); err == nil {
		t.Error("a library whose hash is wrong was written")
	}
	if _, err := extract(libFS(t, body, hash(body)), t.TempDir(), "windows", "amd64"); !errors.Is(err, signin.ErrNoBroker) {
		t.Errorf("a build with no library for the platform: %v", err)
	}
}
