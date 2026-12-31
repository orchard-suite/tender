// Package installer holds the install scripts to installing only what the
// release workflow signed.
package installer

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakes are the programs a script calls, standing in for the network and
// for cosign, which says what $COSIGN says and keeps what it was asked.
var fakes = map[string]string{
	"curl": `while [ $# -gt 0 ]; do [ "$1" = -o ] && out=$2; shift; done
case "$out" in
  *SHA256SUMS) for n in tender-darwin-arm64 tender-darwin-amd64 tender-linux-arm64 tender-linux-amd64; do echo "$SUM  $n"; done > "$out" ;;
  *) printf '#!/bin/sh\necho tender 1.0.0\n' > "$out" ;;
esac`,
	"cosign": `echo "$@" > "$ASKED"; exit "$COSIGN"`,
}

const sum = "7ca1d13cbe1e6b4a7e3bfa3f0ec6d3a1b1d0c9e5"

func TestTheScriptInstallsOnlyWhatTheReleaseSigned(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("install.ps1 is for Windows")
	}
	right := digest("#!/bin/sh\necho tender 1.0.0\n")
	for name, c := range map[string]struct {
		cosign, unsigned, sum string
		installs              bool
		says                  string
	}{
		"signed":                {"0", "", right, true, "Signature checked"},
		"signed by another":     {"1", "", right, false, "not signed by"},
		"cosign missing":        {"", "", right, false, "UNSIGNED=1"},
		"cosign missing, asked": {"", "1", right, true, "not checked"},
		"not the listed file":   {"0", "", sum, false, "does not match"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			bin, into, asked := filepath.Join(dir, "bin"), filepath.Join(dir, "into"), filepath.Join(dir, "asked")
			if err := os.Mkdir(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			for prog, body := range fakes {
				if prog == "cosign" && c.cosign == "" {
					continue
				}
				if err := os.WriteFile(filepath.Join(bin, prog), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("/bin/sh", filepath.Join("..", "..", "install.sh"))
			cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin:/usr/sbin:/sbin", "HOME=" + dir, "INSTALL_DIR=" + into, "TMPDIR=" + dir, "SUM=" + c.sum, "COSIGN=" + c.cosign, "UNSIGNED=" + c.unsigned, "ASKED=" + asked}
			out, err := cmd.CombinedOutput()
			_, there := os.Stat(filepath.Join(into, "tender"))
			if (err == nil) != c.installs || (there == nil) != c.installs || !strings.Contains(string(out), c.says) {
				t.Errorf("installed %v, want %v and %q: %s", there == nil, c.installs, c.says, out)
			}
			if c.cosign == "" {
				return
			}
			if b, _ := os.ReadFile(asked); !strings.Contains(string(b), "--certificate-identity https://github.com/orchard-suite/tender/.github/workflows/build.yml@refs/heads/main") {
				t.Errorf("cosign was asked for another signer: %s", b)
			}
		})
	}
}

func TestTheWindowsScriptStopsWithoutASignature(t *testing.T) {
	pwsh, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("pwsh is not on this machine")
	}
	dir := t.TempDir()
	script, err := filepath.Abs(filepath.Join("..", "..", "install.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(pwsh, "-NoProfile", "-Command", `
function Invoke-WebRequest { param([switch]$UseBasicParsing, $Uri, $OutFile) Set-Content -Path $OutFile -Value 'x' }
function Get-Command { }
. '`+script+`'`)
	cmd.Env = append(os.Environ(), "LOCALAPPDATA="+dir, "UNSIGNED=")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "cosign checks") {
		t.Errorf("went on without a signature: %v %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "Programs")); err == nil {
		t.Error("something was installed")
	}
}

func digest(body string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(body))) }
