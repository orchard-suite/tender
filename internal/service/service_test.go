package service

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestDefinitionsRunTenderAsTheUser(t *testing.T) {
	s := Spec{Exe: "/Users/a user/.local/bin/tender", LogDir: "/tmp/logs"}

	plist := LaunchAgent(s)
	if err := xml.Unmarshal([]byte(plist), new(any)); err != nil {
		t.Errorf("the plist is not XML: %v", err)
	}
	for _, want := range []string{"<string>" + Label + "</string>", "<string>/Users/a user/.local/bin/tender</string>", "<string>run</string>", "<key>RunAtLoad</key>"} {
		if !strings.Contains(plist, want) {
			t.Errorf("plist lacks %s", want)
		}
	}

	if unit := SystemdUnit(s); !strings.Contains(unit, `ExecStart="/Users/a user/.local/bin/tender" run`) || !strings.Contains(unit, "WantedBy=default.target") {
		t.Errorf("unit = %s", unit)
	}

	task := TaskXML(Spec{Exe: `C:\Users\a&b\tender.exe`}, `ACME\user`)
	if err := xml.Unmarshal([]byte(strings.Replace(task, `encoding="UTF-16"`, "", 1)), new(any)); err != nil {
		t.Errorf("the task is not XML: %v", err)
	}
	for _, want := range []string{`--headless "C:\Users\a&amp;b\tender.exe" run`, "<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>", `<UserId>ACME\user</UserId>`, "<LogonTrigger>"} {
		if !strings.Contains(task, want) {
			t.Errorf("task lacks %s", want)
		}
	}
}

func TestEveryPersonsDefinitions(t *testing.T) {
	plist := LaunchAgent(Spec{Exe: "/usr/local/bin/tender"})
	if err := xml.Unmarshal([]byte(plist), new(any)); err != nil {
		t.Errorf("the plist is not XML: %v", err)
	}
	if strings.Contains(plist, "StandardErrorPath") {
		t.Error("a LaunchAgent for every person names no one's log folder")
	}

	task := TaskXML(Spec{Exe: `C:\Program Files\Toolshed\bin\tender.exe`}, "")
	if err := xml.Unmarshal([]byte(strings.Replace(task, `encoding="UTF-16"`, "", 1)), new(any)); err != nil {
		t.Errorf("the task is not XML: %v", err)
	}
	if !strings.Contains(task, "<GroupId>"+Users+"</GroupId>") || strings.Contains(task, "<UserId>") {
		t.Errorf("the task runs for every member of Users, at anyone's logon:\n%s", task)
	}
}

func TestTaskExeReadsWhatTheTaskRuns(t *testing.T) {
	exe := `C:\Program Files\A & B\tender.exe`
	for _, userID := range []string{`ACME\a user`, ""} {
		x := TaskXML(Spec{Exe: exe}, userID)
		if got := TaskExe([]byte(x)); got != exe {
			t.Errorf("TaskExe(text, %q) = %q, want %q", userID, got, exe)
		}
		if got := TaskExe(utf16LE(x)); got != exe {
			t.Errorf("TaskExe(UTF-16, %q) = %q, want %q", userID, got, exe)
		}
	}
	if got := TaskExe([]byte("ERROR: The system cannot find the file specified.")); got != "" {
		t.Errorf("TaskExe(no task) = %q, want none", got)
	}
}
