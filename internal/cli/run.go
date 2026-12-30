package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/orchard-suite/tender/internal/agent"
	"github.com/orchard-suite/tender/internal/config"
	"github.com/orchard-suite/tender/internal/kept"
	"github.com/orchard-suite/tender/internal/reader"
	"github.com/orchard-suite/tender/internal/runlock"
	"github.com/orchard-suite/tender/internal/service"
	"github.com/orchard-suite/tender/internal/state"
)

const (
	// maxSleep bounds a wait, so a changed config takes effect within it.
	maxSleep = 5 * time.Minute
	// renewEvery is how often the loop checks whether its certificate is due.
	renewEvery = time.Hour
	// takeoverWait bounds how long a run waits for the run it replaces.
	takeoverWait = 30 * time.Second
)

func cmdRun(ctx context.Context, e *env, args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	lock, took, err := runlock.Take(e.paths.State, takeoverWait)
	if err != nil {
		return err
	}
	defer lock.Release()
	if took.From != 0 {
		e.log.Info("took over from the run before", "pid", took.From)
	}
	st, err := state.Load(e.statePath())
	if err != nil {
		return fmt.Errorf("read the state: %w", err)
	}
	cfg, stamp, err := e.loadConfigStamp()
	if err != nil {
		return err
	}
	keys := &keyring{cfg: cfg.Identity, stateDir: e.paths.State, now: e.now}
	a := e.newAgent(cfg, st, keys)
	e.log.Info("tender started", "readers", len(a.Endpoints), "config", e.paths.Config)
	var lastRenewCheck, lastKept time.Time
	mine := thisBuild()
	for {
		if c, s, err := e.loadConfigStamp(); err != nil {
			e.log.Warn("config not reloaded", "error", err.Error())
		} else if !s.Equal(stamp) {
			cfg, stamp = c, s
			keys = &keyring{cfg: cfg.Identity, stateDir: e.paths.State, now: e.now}
			a.Endpoints, a.Key = e.endpoints(cfg), keys.Key
			e.log.Info("config reloaded", "readers", len(a.Endpoints))
		}
		if e.now().Sub(lastRenewCheck) >= renewEvery {
			lastRenewCheck = e.now()
			if renewed, err := e.renew(ctx, cfg, keys, false); err != nil {
				e.log.Warn("renewal failed", "error", err.Error())
			} else if renewed {
				keys.forget()
			}
		}
		// Tools first: the report that follows says what is now there.
		if e.now().Sub(lastKept) >= kept.Every {
			lastKept = e.now()
			e.keepTools(ctx, cfg, st, keys)
		}
		next := a.Tick(ctx)
		if err := state.Save(e.statePath(), st); err != nil {
			e.log.Warn("state not saved", "error", err.Error())
		}
		if mine.replaced(e.now()) {
			e.log.Info("a new build is in place, so this run becomes it")
			err := startAgain(mine.path)
			e.log.Warn("still on the old build", "error", err.Error())
			mine = thisBuild()
		}
		wait := maxSleep
		if st.Kept != nil {
			wait = max(lastKept.Add(kept.Every).Sub(e.now()), time.Second)
		}
		if !next.IsZero() {
			wait = min(max(next.Sub(e.now()), time.Second), wait)
		}
		select {
		case <-ctx.Done():
			e.log.Info("tender stopped")
			return nil
		case <-time.After(wait):
		}
	}
}

// loadConfigStamp reads the config and the last time either file changed.
func (e *env) loadConfigStamp() (*config.Config, time.Time, error) {
	var stamp time.Time
	for _, p := range []string{e.paths.Machine, e.paths.Config} {
		if fi, err := os.Stat(p); err == nil && fi.ModTime().After(stamp) {
			stamp = fi.ModTime()
		}
	}
	c, err := e.loadConfig()
	return c, stamp, err
}

func cmdOnce(ctx context.Context, e *env, args []string) error {
	fs := flag.NewFlagSet("once", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := e.loadConfig()
	if err != nil {
		return err
	}
	st, err := state.Load(e.statePath())
	if err != nil {
		return fmt.Errorf("read the state: %w", err)
	}
	keys := &keyring{cfg: cfg.Identity, stateDir: e.paths.State, now: e.now}
	a := e.newAgent(cfg, st, keys)
	if len(a.Endpoints) == 0 {
		fmt.Fprintln(e.out, "No reader has an address; nothing to send.")
		return nil
	}
	e.keepTools(ctx, cfg, st, keys)
	results := a.Once(ctx)
	if err := state.Save(e.statePath(), st); err != nil {
		return fmt.Errorf("save the state: %w", err)
	}
	failed := false
	if st.Kept != nil {
		fmt.Fprintf(e.out, "%-8s %s\n", "tools", describeKept(*st.Kept))
		failed = st.Kept.Error != ""
	}
	for _, name := range sortedNames(results) {
		fmt.Fprintf(e.out, "%-8s %s\n", name, describe(results[name]))
		if r := results[name]; r.Outcome != agent.Sent && r.Outcome != agent.Declined {
			failed = true
		}
	}
	if failed {
		return fmt.Errorf("not everything went well")
	}
	return nil
}

// describe prints a result as names and counts.
func describe(r state.Result) string {
	s := r.Outcome
	if r.Version != 0 {
		s += fmt.Sprintf(" v%d", r.Version)
	}
	if r.Bytes != 0 {
		s += fmt.Sprintf(", %d bytes", r.Bytes)
	}
	if len(r.Counts) > 0 {
		s += ", " + reader.FormatCounts(r.Counts)
	}
	if r.Status != 0 && r.Outcome != agent.Sent {
		s += fmt.Sprintf(", status %d", r.Status)
	}
	if r.Error != "" {
		s += ": " + r.Error
	}
	return s
}

// allUsers reads install's and uninstall's one flag, before anything
// looks for a person's files: --all-users is for the machine, and needs no
// person.
func allUsers(cmd string, args []string) (bool, error) {
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	all := fs.Bool("all-users", false, "for every person who signs in; needs an administrator")
	if err := fs.Parse(args); err != nil {
		return false, err
	}
	if fs.NArg() > 0 {
		err := fmt.Errorf("%s takes no arguments, got %q", cmd, fs.Args())
		fmt.Fprintln(fs.Output(), err)
		return false, err
	}
	return *all, nil
}

// everyone installs or removes the service every person runs. It reads
// and writes nothing of the person running it.
func everyone(cmd string, out io.Writer) error {
	if cmd == "uninstall" {
		where, err := service.UninstallAll()
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Removed %s\n", where)
		return nil
	}
	exe, err := executable()
	if err != nil {
		return err
	}
	where, err := service.InstallAll(service.Spec{Exe: exe, Out: out})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Tender runs for every person who signs in: %s\n", where)
	return nil
}

func executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

func cmdInstall(_ context.Context, e *env, _ []string) error {
	exe, err := executable()
	if err != nil {
		return err
	}
	where, err := service.Install(service.Spec{Exe: exe, LogDir: e.paths.Logs, Out: e.out})
	if err != nil {
		return err
	}
	e.log.Info("service installed", "where", where)
	fmt.Fprintf(e.out, "Tender runs as this user's service: %s\nLogs: %s\n", where, e.paths.Logs)
	return nil
}

func cmdUninstall(_ context.Context, e *env, _ []string) error {
	where, err := service.Uninstall()
	if err != nil {
		return err
	}
	e.log.Info("service removed", "where", where)
	fmt.Fprintf(e.out, "Removed %s\n", where)
	return nil
}
