package e2e

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/orchard-suite/platformkit/v3/device"
	"github.com/orchard-suite/platformkit/v3/device/devicetest"
	"github.com/orchard-suite/toolshed/reader/keep"

	"github.com/orchard-suite/tender/internal/config"
	"github.com/orchard-suite/tender/internal/kept"
)

// shed is a Toolshed that answers with one signed list, behind the door.
type shed struct {
	srv    *httptest.Server
	files  map[string][]byte
	answer keep.Answer
	asks   []int
}

func (s *shed) file(b []byte) keep.File {
	sum := sha256.Sum256(b)
	f := keep.File{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(b))}
	s.files[f.SHA256] = b
	return f
}

func newShed(t *testing.T, auth *devicetest.Authority, key *ecdsa.PrivateKey) *shed {
	s := &shed{files: map[string][]byte{}}
	var h http.Handler
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, r) }))
	t.Cleanup(s.srv.Close)
	door, err := device.New(device.Config{Audience: s.srv.URL, Roots: auth.Roots, HTTP: auth.Server.Client()}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	program := s.file([]byte("#!/bin/sh\necho 3\n"))
	program.OS, program.Arch = runtime.GOOS, runtime.GOARCH
	plugin := s.file(tarball(t, ".claude-plugin/plugin.json", `{"name":"orders","version":"1.2.0"}`))
	plugin.Archive = true
	raw, err := json.Marshal(keep.List{Version: keep.ListVersion, Serial: 1, Tools: []keep.Tool{
		{Kind: keep.CLI, Name: "till", Version: "3.0.0", Files: []keep.File{program}},
		{Kind: keep.Plugin, Name: "orders", Version: "1.2.0", Marketplace: "shop", Files: []keep.File{plugin}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	r, v, err := ecdsa.Sign(rand.Reader, key, keep.Digest(raw))
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	v.FillBytes(sig[32:])
	s.answer = keep.Answer{Person: "user@example.com", List: raw, Signature: sig, Held: []string{"cli/till", "plugin/orders"}}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /tender/v1/readers/toolshed/tools", func(w http.ResponseWriter, r *http.Request) {
		b, _ := json.Marshal(s.answer)
		sum := sha256.Sum256(b)
		mark := `"` + hex.EncodeToString(sum[:8]) + `"`
		w.Header().Set("ETag", mark)
		if r.Header.Get("If-None-Match") == mark {
			s.asks = append(s.asks, http.StatusNotModified)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		s.asks = append(s.asks, http.StatusOK)
		w.Write(b)
	})
	mux.HandleFunc("GET /tender/v1/readers/toolshed/files/{sha256}", func(w http.ResponseWriter, r *http.Request) {
		w.Write(s.files[r.PathValue("sha256")])
	})
	h = door.Wrap(mux)
	return s
}

func tarball(t *testing.T, name, text string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(text))}); err != nil {
		t.Fatal(err)
	}
	io.WriteString(w, text)
	w.Close()
	z.Close()
	return b.Bytes()
}

func TestTenderKeepsWhatItsPersonHolds(t *testing.T) {
	auth := devicetest.New(t)
	signer, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&signer.PublicKey)
	s := newShed(t, auth, signer)
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	cfg, err := config.Parse([]byte("readers:\n  toolshed:\n    address: " + s.srv.URL + "\n    settings: { keep: { keys: [\"" + base64.StdEncoding.EncodeToString(der) + "\"], bin: \"" + filepath.ToSlash(bin) + "\" } }\n"))
	if err != nil {
		t.Fatal(err)
	}
	k := kept.Keeper{
		Endpoint: cfg.Endpoints()[0], Key: writeIdentity(t, auth.Issue(t, devicetest.Leaf{CN: "laptop-1", Email: "user@example.com"})),
		Dir: filepath.Join(home, "state", "toolshed"), Home: home, UserAgent: "tender/test", Now: time.Now, Log: slog.New(slog.DiscardHandler),
	}
	pass := func() keep.Pass {
		t.Helper()
		p, on, err := k.Pass(context.Background())
		if err != nil || !on {
			t.Fatalf("on %v: %v", on, err)
		}
		return p
	}
	till := filepath.Join(bin, "till")
	if runtime.GOOS == "windows" {
		till += ".exe"
	}
	if p := pass(); len(p.Got) != 2 || p.Held != 2 {
		t.Errorf("the first pass got %+v", p)
	}
	if _, err := os.Stat(till); err != nil {
		t.Error(err)
	}
	if p := pass(); len(p.Got)+len(p.Gone) != 0 || s.asks[len(s.asks)-1] != http.StatusNotModified {
		t.Errorf("a pass with nothing new did %+v, and was answered %v", p, s.asks)
	}
	s.answer.Held = []string{"plugin/orders"}
	if p := pass(); len(p.Gone) != 1 || p.Gone[0] != "cli/till" {
		t.Errorf("a tool that was taken stays: %+v", p)
	}
	if _, err := os.Stat(till); err == nil {
		t.Error("the program is still there")
	}
	s.srv.Close()
	if _, _, err := k.Pass(context.Background()); err == nil {
		t.Error("a pass that could not ask says so")
	}
	saved, err := keep.Load(k.Dir)
	if err != nil || len(saved.Placed) != 1 {
		t.Errorf("with Toolshed gone the machine keeps what it has: %+v, %v", saved.Placed, err)
	}
}
