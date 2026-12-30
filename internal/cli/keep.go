package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/orchard-suite/tender/internal/config"
	"github.com/orchard-suite/tender/internal/kept"
	"github.com/orchard-suite/tender/internal/state"
)

// policyName is the name Claude Code runs Tender by, to ask what it
// starts with. A setting of Claude Code's takes a program and no
// arguments, so the name is the command.
const policyName = "claude-policy"

// IsPolicy reports whether this program was run by that name.
func IsPolicy(name string) bool {
	name = strings.TrimSuffix(strings.ToLower(filepath.Base(filepath.ToSlash(name))), ".exe")
	return name == policyName
}

// Policy prints what Claude Code starts with on this machine. Claude Code
// does not start when the program it asks fails, so whatever is wrong
// here, it answers that it has nothing to say, and the estate's settings
// apply as they are.
func Policy(out, errs io.Writer) int {
	settings, err := policy()
	answer := map[string]any{}
	if err != nil {
		fmt.Fprintln(errs, "tender:", err)
	} else {
		answer["managedSettings"] = settings
	}
	if err := json.NewEncoder(out).Encode(answer); err != nil {
		return 1
	}
	return 0
}

func policy() (map[string]any, error) {
	paths, err := config.DefaultPaths()
	if err != nil {
		return nil, err
	}
	cfg, err := (&env{paths: paths}).loadConfig()
	if err != nil {
		return nil, err
	}
	return kept.Policy(cfg, paths)
}

// keepTools makes this machine hold its person's tools, when the estate
// has Tender keep them, and records how it went.
func (e *env) keepTools(ctx context.Context, c *config.Config, st *state.State, keys *keyring) {
	var at *config.Endpoint
	for _, ep := range c.Endpoints() {
		if ep.Name == kept.Reader {
			at = &ep
		}
	}
	if at == nil {
		st.Kept = nil
		return
	}
	pass, on, err := kept.Keeper{
		Endpoint: *at, Key: keys.Key, Dir: kept.Dir(e.paths),
		UserAgent: "tender/" + Version, Now: e.now, Log: e.log,
	}.Pass(ctx)
	if !on && err == nil {
		st.Kept = nil
		return
	}
	now := state.Kept{At: e.now(), Held: pass.Held, Got: pass.Got, Gone: pass.Gone}
	if st.Kept != nil {
		now.LastOK = st.Kept.LastOK
		if pass.Held == 0 && err != nil {
			now.Held = st.Kept.Held // nothing was learned, and nothing changed
		}
	}
	if err != nil {
		now.Error = err.Error()
	} else {
		now.LastOK = now.At
	}
	was := st.Kept
	st.Kept = &now
	switch {
	case err != nil:
		e.log.Warn("tools not all kept", "error", now.Error, "held", now.Held, "got", now.Got, "gone", now.Gone)
	case len(now.Got)+len(now.Gone) > 0 || was == nil || was.Error != "":
		e.log.Info("tools kept", "held", now.Held, "got", now.Got, "gone", now.Gone)
	}
}

// describeKept says how the last pass went.
func describeKept(k state.Kept) string {
	s := fmt.Sprintf("%d tools", k.Held)
	if len(k.Got) > 0 {
		s += ", got " + strings.Join(k.Got, " ")
	}
	if len(k.Gone) > 0 {
		s += ", took away " + strings.Join(k.Gone, " ")
	}
	if k.Error != "" {
		s += ": " + strings.ReplaceAll(k.Error, "\n", "; ")
	}
	return s
}

// build is the program this run started from, so a run knows when a newer
// one is in its place.
type build struct {
	path string
	info os.FileInfo
}

// settled is how long a new program must have been there before a run
// moves to it, so one still being written is never started.
const settled = 10 * time.Second

func thisBuild() build {
	path, err := os.Executable()
	if err != nil {
		return build{}
	}
	info, err := os.Stat(path)
	if err != nil {
		return build{}
	}
	return build{path: path, info: info}
}

// replaced reports whether another program is where this run's was.
func (b build) replaced(now time.Time) bool {
	if b.info == nil {
		return false
	}
	info, err := os.Stat(b.path)
	if err != nil || info.Size() == 0 || now.Sub(info.ModTime()).Abs() < settled {
		return false
	}
	return !os.SameFile(info, b.info) || !info.ModTime().Equal(b.info.ModTime())
}
