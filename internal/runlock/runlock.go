// Package runlock keeps one `tender run` per person. The newest run wins:
// it stops the run that holds the lock and takes it, so after an update
// the new build is the one left running.
package runlock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The lock is held on one file; the holder's process id is written to
// another, since Windows locks are mandatory and would keep it unread.
const (
	lockName = "run.lock"
	pidName  = "run.pid"
	step     = 100 * time.Millisecond
)

// Lock is a held run lock. It is let go when the process ends.
type Lock struct{ f *os.File }

// Took says what Take did to get the lock: the process it stopped, or 0
// when no run held it.
type Took struct{ From int }

// os hooks, replaced in tests.
var (
	stop  = stopProcess
	sleep = time.Sleep
)

// Take holds the run lock in dir. When another run holds it, Take stops
// that run and waits up to wait for it to let go.
func Take(dir string, wait time.Duration) (*Lock, Took, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, Took{}, err
	}
	f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, Took{}, err
	}
	var took Took
	for waited := time.Duration(0); ; waited += step {
		ok, err := tryLock(f)
		if err != nil {
			f.Close()
			return nil, took, err
		}
		if ok {
			if err := os.WriteFile(filepath.Join(dir, pidName), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o600); err != nil {
				f.Close()
				return nil, took, err
			}
			return &Lock{f: f}, took, nil
		}
		if waited >= wait {
			f.Close()
			return nil, took, fmt.Errorf("another tender run (process %d) still holds %s after %v", took.From, filepath.Join(dir, lockName), wait)
		}
		// The holder writes its id just after it locks; until it has, or
		// once its stop is sent, there is nothing more to do but wait.
		if pid := holder(dir); pid > 0 && pid != os.Getpid() && pid != took.From {
			if err := stop(pid); err != nil && !errors.Is(err, os.ErrProcessDone) {
				f.Close()
				return nil, took, fmt.Errorf("stop the tender run (process %d) that holds the lock: %w", pid, err)
			}
			took.From = pid
		}
		sleep(step)
	}
}

// Wait holds the lock on one piece of work in dir, waiting up to wait for
// whoever has it. It stops no one.
func Wait(dir string, wait time.Duration) (*Lock, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	for waited := time.Duration(0); ; waited += step {
		ok, err := tryLock(f)
		if err == nil && !ok && waited >= wait {
			err = fmt.Errorf("another Tender still holds %s after %v", filepath.Join(dir, lockName), wait)
		}
		if err != nil {
			f.Close()
			return nil, err
		}
		if ok {
			return &Lock{f: f}, nil
		}
		sleep(step)
	}
}

// Release lets the lock go.
func (l *Lock) Release() error { return l.f.Close() }

func holder(dir string) int {
	b, err := os.ReadFile(filepath.Join(dir, pidName))
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return 0
	}
	return pid
}
