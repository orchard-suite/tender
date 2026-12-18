package service

import (
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Install registers a scheduled task that runs at the person's logon, as
// that person, and starts it now. The task is defined in XML: the defaults
// of schtasks stop a task after three days and skip it on battery.
func Install(s Spec) (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	return register(s, u.Username, false)
}

// InstallAll registers the task for every member of Users, at anyone's
// logon, as that person, and starts it now. It needs an administrator. It
// takes the place of a person's own task, which has the same name.
func InstallAll(s Spec) (string, error) { return register(s, "", true) }

func register(s Spec, userID string, all bool) (string, error) {
	dir, err := os.MkdirTemp("", "tender-task-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	xmlPath := filepath.Join(dir, "task.xml")
	if err := os.WriteFile(xmlPath, utf16LE(TaskXML(s, userID)), 0o600); err != nil {
		return "", err
	}
	end(all, s.Exe)
	if err := run("schtasks", "/Create", "/F", "/TN", Task, "/XML", xmlPath); err != nil {
		return "", err
	}
	if err := run("schtasks", "/Run", "/TN", Task); err != nil {
		return "", err
	}
	return `scheduled task \` + Task, nil
}

// UninstallAll stops the task and every person's run, and deletes it.
func UninstallAll() (string, error) { return uninstall(true) }

// Uninstall stops the task and this person's run, and deletes it.
func Uninstall() (string, error) { return uninstall(false) }

func uninstall(all bool) (string, error) {
	end(all, "")
	if err := run("schtasks", "/Delete", "/F", "/TN", Task); err != nil {
		return "", err
	}
	return `scheduled task \` + Task, nil
}

// end stops the task and every run it started. schtasks /End ends the
// task's action, conhost, but not the tender it started, which runs on
// until sign-out; so each tender started from the task's program, or from
// exe, is ended too: every person's when all, else this person's.
func end(all bool, exe string) {
	paths := []string{exe}
	if out, err := exec.Command("schtasks", "/Query", "/TN", Task, "/XML").Output(); err == nil {
		paths = append(paths, TaskExe(out))
	}
	if self, err := os.Executable(); err == nil {
		paths = append(paths, self)
	}
	_ = run("schtasks", "/End", "/TN", Task)
	stopRuns(paths, all)
}

// stopRuns ends each process, but this one, whose program is one of
// paths. It does what it can: a process it may not open is left.
func stopRuns(paths []string, all bool) {
	if all {
		enableDebug()
	}
	me, err := tokenUser(windows.CurrentProcess())
	if err != nil {
		return
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snap)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	self := uint32(os.Getpid())
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		if entry.ProcessID == self || !sameName(windows.UTF16ToString(entry.ExeFile[:]), paths) {
			continue
		}
		stopIf(entry.ProcessID, paths, all, me)
	}
}

func stopIf(pid uint32, paths []string, all bool, me string) {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil || !samePath(windows.UTF16ToString(buf[:n]), paths) {
		return
	}
	if !all {
		if owner, err := tokenUser(h); err != nil || owner != me {
			return
		}
	}
	if windows.TerminateProcess(h, 0) == nil {
		_, _ = windows.WaitForSingleObject(h, 5000)
	}
}

func sameName(name string, paths []string) bool {
	for _, q := range paths {
		if q != "" && strings.EqualFold(name, filepath.Base(q)) {
			return true
		}
	}
	return false
}

func samePath(p string, paths []string) bool {
	for _, q := range paths {
		if q != "" && strings.EqualFold(filepath.Clean(p), filepath.Clean(q)) {
			return true
		}
	}
	return false
}

// tokenUser is the SID a process runs as.
func tokenUser(h windows.Handle) (string, error) {
	var t windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &t); err != nil {
		return "", err
	}
	defer t.Close()
	u, err := t.GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

// enableDebug lets an administrator open every person's process.
func enableDebug() {
	var t windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &t); err != nil {
		return
	}
	defer t.Close()
	var luid windows.LUID
	name, _ := windows.UTF16PtrFromString("SeDebugPrivilege")
	if windows.LookupPrivilegeValue(nil, name, &luid) != nil {
		return
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	_ = windows.AdjustTokenPrivileges(t, false, &tp, 0, nil, nil)
}
