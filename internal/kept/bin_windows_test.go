package kept

import "testing"

func TestAFolderGoesOnThePathOnce(t *testing.T) {
	t.Setenv("LOCALAPPDATA", `C:\Users\a-user\AppData\Local`)
	const bin = `C:\Users\a-user\AppData\Local\Toolshed\bin`
	for _, has := range []string{bin, `C:\x;` + bin + `\;C:\y`, `%LOCALAPPDATA%\toolshed\bin;C:\y`} {
		if next, add := withFolder(has, bin); add {
			t.Errorf("%q became %q", has, next)
		}
	}
	for was, want := range map[string]string{"": bin, `%USERPROFILE%\x;`: `%USERPROFILE%\x;` + bin} {
		if next, add := withFolder(was, bin); !add || next != want {
			t.Errorf("%q became %q, want %q", was, next, want)
		}
	}
}
