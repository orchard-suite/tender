package service

import "testing"

func TestIsRunMatchesEveryRunOfThePath(t *testing.T) {
	placed := `C:\Program Files\Acme\bin\tender.exe`
	paths := []string{placed, ""}
	for _, c := range []struct {
		name string
		p    proc
		want bool
	}{
		{"the new build", proc{Name: "tender.exe", Started: placed, Now: placed}, true},
		{"an old build renamed beside it", proc{Name: "tender.exe", Started: placed, Now: `C:\Program Files\Acme\bin\.tender.1f2e.old`}, true},
		{"a renamed build whose start is unreadable", proc{Name: "tender.exe", Now: `C:\Program Files\Acme\bin\.tender.1f2e.old`}, true},
		{"a long-path form", proc{Name: "TENDER.EXE", Now: `\\?\c:\program files\acme\bin\tender.exe`}, true},
		{"a start in another form", proc{Name: "tender.exe", Started: `c:/Program Files/Acme/bin/tender.exe`}, true},
		{"another copy", proc{Name: "tender.exe", Started: `C:\Users\a user\tender.exe`, Now: `C:\Users\a user\tender.exe`}, false},
		{"another program in the folder", proc{Name: "other.exe", Started: `C:\Program Files\Acme\bin\other.exe`}, false},
		{"nothing readable", proc{Name: "tender.exe"}, false},
	} {
		if got, why := isRun(c.p, paths); got != c.want {
			t.Errorf("%s: isRun = %v (%s), want %v", c.name, got, why, c.want)
		}
	}
}

func TestWinPathForms(t *testing.T) {
	for in, want := range map[string]string{
		`\\?\C:\a\b.exe`:       `C:\a\b.exe`,
		`\??\C:\a\b.exe`:       `C:\a\b.exe`,
		`\\?\UNC\srv\s\b.exe`:  `\\srv\s\b.exe`,
		`C:/a//b.exe`:          `C:\a\b.exe`,
		`C:\a\`:                `C:\a`,
		`\\srv\share\tender.x`: `\\srv\share\tender.x`,
	} {
		if got := winPath(in); got != want {
			t.Errorf("winPath(%q) = %q, want %q", in, got, want)
		}
	}
}
