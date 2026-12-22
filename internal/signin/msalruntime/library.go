// Package msalruntime is a signin.Broker over Microsoft's MSALRuntime, which
// asks the operating system's own broker for the person's token: the
// Enterprise SSO extension on macOS and the Web Account Manager on Windows.
// The device's sign-in, and any conditional access policy on the device,
// stand behind every token it hands out.
//
// The library is embedded in the build (lib/) and written to the state
// folder under its own hash the first time it is needed.
package msalruntime

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/orchard-suite/tender/internal/signin"
)

//go:embed lib
var libs embed.FS

// libName is the library's file name for a platform.
func libName(goos, goarch string) string {
	ext := ".dylib"
	if goos == "windows" {
		ext = ".dll"
	}
	return "msalruntime-" + goos + "-" + goarch + ext
}

// extract writes this platform's library under dir, in a folder named for
// its hash, and returns its path. A file already there with the right hash
// is used as it is, so a library another process has loaded is never
// written over.
func extract(fsys fs.FS, dir, goos, goarch string) (string, error) {
	name := libName(goos, goarch)
	sum, err := fs.ReadFile(fsys, "lib/"+name+".sha256")
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: this build carries no sign-in library for %s/%s", signin.ErrNoBroker, goos, goarch)
	}
	if err != nil {
		return "", err
	}
	want := strings.TrimSpace(string(sum))
	if len(want) != 64 {
		return "", fmt.Errorf("lib/%s.sha256 holds no sha256", name)
	}
	path := filepath.Join(dir, "msalruntime", want[:16], name)
	if got, err := fileHash(path); err == nil && got == want {
		return path, nil
	}
	gz, err := fsys.Open("lib/" + name + ".gz")
	if err != nil {
		return "", err
	}
	defer gz.Close()
	zr, err := gzip.NewReader(gz)
	if err != nil {
		return "", fmt.Errorf("lib/%s.gz: %w", name, err)
	}
	var b bytes.Buffer
	if _, err := io.Copy(&b, zr); err != nil {
		return "", fmt.Errorf("lib/%s.gz: %w", name, err)
	}
	h := sha256.Sum256(b.Bytes())
	if got := hex.EncodeToString(h[:]); got != want {
		return "", fmt.Errorf("lib/%s.gz has sha256 %s, want %s", name, got, want)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), name+".*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b.Bytes()); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		// Another process wrote the same file first.
		if got, herr := fileHash(path); herr == nil && got == want {
			return path, nil
		}
		return "", err
	}
	return path, nil
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Library extracts this platform's library under dir and returns its path.
func Library(dir string) (string, error) {
	return extract(libs, dir, runtime.GOOS, runtime.GOARCH)
}
