package service

import (
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/orchard-suite/tender/internal/state"
)

// readerLines says how each reader's last ask or send went, from the
// person's state file, so whoever installed Tender for them sees whether
// it reports without asking them.
func readerLines(out io.Writer, path string) {
	if path == "" {
		return
	}
	st, err := state.Load(path)
	if err != nil {
		fmt.Fprintf(out, "  state: %v\n", err)
		return
	}
	if len(st.Readers) == 0 {
		fmt.Fprintln(out, "  no reader has run yet")
		return
	}
	names := make([]string, 0, len(st.Readers))
	for n := range st.Readers {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		r := st.Readers[n]
		line := "  " + n + ":"
		if r.Last != nil {
			line += fmt.Sprintf(" last %s at %s", r.Last.Outcome, stamp(r.Last.At))
			if r.Last.Status != 0 {
				line += fmt.Sprintf(" (%d)", r.Last.Status)
			}
			if r.Last.Error != "" {
				line += ": " + r.Last.Error
			}
		}
		if !r.LastOK.IsZero() {
			line += ", last report taken " + stamp(r.LastOK)
		} else {
			line += ", no report taken yet"
		}
		fmt.Fprintln(out, line)
	}
}

func stamp(t time.Time) string { return t.Local().Format("2006-01-02 15:04 MST") }
