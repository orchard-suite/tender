package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTheNameClaudeCodeRunsTenderBy(t *testing.T) {
	for name, want := range map[string]bool{"/usr/local/bin/claude-policy": true, "claude-policy.exe": true, "/usr/local/bin/tender": false, "tender.exe": false} {
		if IsPolicy(name) != want {
			t.Errorf("IsPolicy(%q) is not %v", name, want)
		}
	}
}

// Claude Code does not start when this fails, whatever the reason.
func TestThePolicyAnswersWhateverIsWrong(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "tender.yaml")
	os.WriteFile(bad, []byte("readers: ["), 0o600)
	for name, cfg := range map[string]string{"no config": filepath.Join(t.TempDir(), "none.yaml"), "a config that cannot be read": bad} {
		t.Setenv("TENDER_CONFIG", cfg)
		t.Setenv("TENDER_MACHINE_CONFIG", filepath.Join(t.TempDir(), "none.yaml"))
		var out, errs bytes.Buffer
		if code := Policy(&out, &errs); code != 0 || out.String() != "{}\n" || errs.Len() == 0 {
			t.Errorf("%s: exit %d, %q, and on stderr %q", name, code, out.String(), errs.String())
		}
	}
}

func TestARunSeesTheBuildThatTookItsPlace(t *testing.T) {
	at := filepath.Join(t.TempDir(), "tender")
	put := func(text string, when time.Time) {
		t.Helper()
		if err := os.WriteFile(at+".new", []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(at+".new", when, when)
		if err := os.Rename(at+".new", at); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	put("one", now.Add(-time.Hour))
	info, err := os.Stat(at)
	if err != nil {
		t.Fatal(err)
	}
	b := build{path: at, info: info}
	if b.replaced(now) {
		t.Error("nothing took its place")
	}
	put("two", now)
	if b.replaced(now) {
		t.Error("one put there this moment may still be written")
	}
	if !b.replaced(now.Add(time.Minute)) {
		t.Error("a new build is in its place")
	}
	os.Remove(at)
	if b.replaced(now.Add(time.Minute)) {
		t.Error("with nothing there, the run goes on")
	}
}
