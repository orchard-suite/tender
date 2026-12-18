package service

import "strings"

// proc is a process that may be an earlier tender run, as Windows shows it.
type proc struct {
	Name    string // its name in the process list, from when it started
	Started string // the program it was started from, as its own memory keeps it
	Now     string // where its program's file is now, after any rename
}

// isRun says whether p is a run of one of paths, and why. A program can be
// renamed while it runs, and an update renames the old file beside the
// new one, so a run matches when it was started from a path, its file is
// at a path, or it was started under a path's name and its file is still
// in that path's folder. The path alone cannot tell an earlier run from
// the new build, so every run it names matches.
func isRun(p proc, paths []string) (bool, string) {
	if !sameName(p.Name, paths) {
		return false, "another program"
	}
	if p.Started == "" && p.Now == "" {
		return false, "its program cannot be read"
	}
	for _, q := range paths {
		switch {
		case q == "":
		case p.Started != "" && sameFile(p.Started, q):
			return true, "started from " + q
		case p.Now != "" && sameFile(p.Now, q):
			return true, "runs " + q
		case p.Now != "" && sameFile(winDir(p.Now), winDir(q)):
			return true, "runs a renamed " + q
		}
	}
	return false, "runs another copy"
}

func sameName(name string, paths []string) bool {
	for _, q := range paths {
		if q != "" && strings.EqualFold(name, winBase(q)) {
			return true
		}
	}
	return false
}

func sameFile(a, b string) bool { return strings.EqualFold(winPath(a), winPath(b)) }

// winPath is a Windows path in one form: backslashes, without the
// long-path or NT prefixes, without a trailing separator.
func winPath(p string) string {
	p = strings.ReplaceAll(p, "/", `\`)
	switch {
	case strings.HasPrefix(p, `\\?\UNC\`):
		p = `\\` + p[len(`\\?\UNC\`):]
	case strings.HasPrefix(p, `\\?\`), strings.HasPrefix(p, `\??\`):
		p = p[4:]
	}
	for strings.Contains(p, `\\`) && !strings.HasPrefix(p, `\\`) {
		p = strings.ReplaceAll(p, `\\`, `\`)
	}
	return strings.TrimRight(p, `\`)
}

func winDir(p string) string {
	p = winPath(p)
	if i := strings.LastIndex(p, `\`); i >= 0 {
		return p[:i]
	}
	return ""
}

func winBase(p string) string {
	p = winPath(p)
	return p[strings.LastIndex(p, `\`)+1:]
}
