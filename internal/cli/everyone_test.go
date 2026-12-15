package cli

import (
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
)

// TestEveryoneNeedsNoHome runs the machine-wide commands as a
// device-management script does: with no home folder. They must reach the
// service step, never stop at the person's paths.
func TestEveryoneNeedsNoHome(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("as an administrator this would change the machine's service")
	}
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "TENDER_CONFIG"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	for _, cmd := range []string{"install", "uninstall"} {
		code, stderr := mainOut(t, cmd, "--all-users")
		if strings.Contains(stderr, "HOME") {
			t.Errorf("%s --all-users looked for a home folder: %s", cmd, stderr)
		}
		if code == 0 {
			t.Errorf("%s --all-users as a person must fail at the service step, said %q", cmd, stderr)
		}
	}
	if code, stderr := mainOut(t, "status"); code == 0 || !strings.Contains(stderr, "HOME") {
		t.Errorf("status needs a person, got %d %q", code, stderr)
	}
}

func mainOut(t *testing.T, args ...string) (int, string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	was := os.Stderr
	os.Stderr = w
	code := Main(args)
	os.Stderr = was
	w.Close()
	out, _ := io.ReadAll(r)
	return code, string(out)
}

// TestVersionFlag holds Tender to what a reader asks every command line:
// --version prints the version.
func TestVersionFlag(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	was := os.Stdout
	os.Stdout = w
	code := Main([]string{"--version"})
	os.Stdout = was
	w.Close()
	out, _ := io.ReadAll(r)
	if code != 0 || string(out) != "tender "+Version+"\n" {
		t.Errorf("--version: %d %q", code, out)
	}
}
