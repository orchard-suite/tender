package service

import (
	"fmt"
	"io"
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
func InstallAll(s Spec) (string, error) {
	if err := checkTrusted(s.Exe); err != nil {
		return "", err
	}
	return register(s, "", true)
}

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
	end(all, s.Exe, s.Out)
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
	end(all, "", nil)
	if err := run("schtasks", "/Delete", "/F", "/TN", Task); err != nil {
		return "", err
	}
	return `scheduled task \` + Task, nil
}

// end stops the task and every run of its program. schtasks /End ends the
// task's action, conhost, but not the tender it started, which runs on
// until sign-out; so every tender run of the task's program, of exe, or of
// this program is ended too, but this process: every person's when all,
// else this person's. It says on out what it found and did.
func end(all bool, exe string, out io.Writer) {
	paths := []string{exe}
	if q, err := exec.Command("schtasks", "/Query", "/TN", Task, "/XML").Output(); err == nil {
		paths = append(paths, TaskExe(q))
	}
	if self, err := os.Executable(); err == nil {
		paths = append(paths, self)
	}
	if err := run("schtasks", "/End", "/TN", Task); err != nil {
		say(out, "The task was not running: %v", err)
	}
	stopRuns(paths, all, out)
}

func say(out io.Writer, format string, a ...any) {
	if out != nil {
		fmt.Fprintf(out, format+"\n", a...)
	}
}

// stopRuns ends each run of paths, but this process. It does what it can:
// a process it may not open is left, and said so.
func stopRuns(paths []string, all bool, out io.Writer) {
	var named []string
	for _, p := range paths {
		if p != "" {
			named = append(named, p)
		}
	}
	say(out, "Ending every run of %s", strings.Join(named, ", "))
	me := ""
	if all {
		if err := enableDebug(); err != nil {
			say(out, "Cannot open other people's processes: %v", err)
		}
	} else {
		var err error
		if me, err = tokenUser(windows.CurrentProcess()); err != nil {
			say(out, "Ended no run: cannot read who runs this: %v", err)
			return
		}
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		say(out, "Ended no run: cannot list processes: %v", err)
		return
	}
	defer windows.CloseHandle(snap)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	self, seen := uint32(os.Getpid()), 0
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if entry.ProcessID == self || !sameName(name, named) {
			continue
		}
		seen++
		say(out, "Process %d (%s): %s", entry.ProcessID, name, stop(entry.ProcessID, name, named, all, me))
	}
	if seen == 0 {
		say(out, "No other run is running")
	}
}

// stop ends the process when it is a run of paths, and says what it did.
func stop(pid uint32, name string, paths []string, all bool, me string) string {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return fmt.Sprintf("left: cannot open it: %v", err)
	}
	defer windows.CloseHandle(h)
	p := proc{Name: name, Now: imagePath(h)}
	p.Started, _ = startPath(pid)
	where := fmt.Sprintf("started from %q, runs %q", p.Started, p.Now)
	ok, why := isRun(p, paths)
	if !ok {
		return fmt.Sprintf("left: %s; %s", why, where)
	}
	owner, err := tokenUser(h)
	if !all && (err != nil || owner != me) {
		return fmt.Sprintf("left: another person's (%s); %s", owner, where)
	}
	if err := windows.TerminateProcess(h, 0); err != nil {
		return fmt.Sprintf("left: cannot end it: %v; %s", err, where)
	}
	_, _ = windows.WaitForSingleObject(h, 5000)
	return fmt.Sprintf("ended, %s, as %s; %s", why, owner, where)
}

// imagePath is where the process's program file is now, or "".
func imagePath(h windows.Handle) string {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// startPath is the program the process was started from, as its own
// parameters keep it: a rename of the file does not change it.
func startPath(pid uint32) (string, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, pid)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	var info windows.PROCESS_BASIC_INFORMATION
	if err := windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation, unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), nil); err != nil {
		return "", err
	}
	var peb windows.PEB
	if err := read(h, uintptr(unsafe.Pointer(info.PebBaseAddress)), unsafe.Pointer(&peb), unsafe.Sizeof(peb)); err != nil {
		return "", err
	}
	var params windows.RTL_USER_PROCESS_PARAMETERS
	if err := read(h, uintptr(unsafe.Pointer(peb.ProcessParameters)), unsafe.Pointer(&params), unsafe.Sizeof(params)); err != nil {
		return "", err
	}
	image := params.ImagePathName
	if image.Length == 0 {
		return "", nil
	}
	buf := make([]uint16, image.Length/2)
	if err := read(h, uintptr(unsafe.Pointer(image.Buffer)), unsafe.Pointer(&buf[0]), uintptr(image.Length)); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buf), nil
}

func read(h windows.Handle, at uintptr, into unsafe.Pointer, size uintptr) error {
	return windows.ReadProcessMemory(h, at, (*byte)(into), size, nil)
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
func enableDebug() error {
	var t windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &t); err != nil {
		return err
	}
	defer t.Close()
	var luid windows.LUID
	name, _ := windows.UTF16PtrFromString("SeDebugPrivilege")
	if err := windows.LookupPrivilegeValue(nil, name, &luid); err != nil {
		return err
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	return windows.AdjustTokenPrivileges(t, false, &tp, 0, nil, nil)
}
