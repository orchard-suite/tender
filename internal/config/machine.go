package config

import (
	"os"
	"path/filepath"
	"runtime"
)

// MachinePath is where an estate's device management puts the settings
// for every person on this machine:
//
//	macOS:   /Library/Application Support/tender/tender.yaml
//	Linux:   /etc/tender/tender.yaml
//	Windows: %ProgramData%\tender\tender.yaml
//
// TENDER_MACHINE_CONFIG names another file.
func MachinePath() string {
	if c := os.Getenv("TENDER_MACHINE_CONFIG"); c != "" {
		return c
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join("/Library", "Application Support", "tender", FileName)
	case "windows":
		data := os.Getenv("ProgramData")
		if data == "" {
			data = `C:\ProgramData`
		}
		return filepath.Join(data, "tender", FileName)
	default:
		return filepath.Join("/etc", "tender", FileName)
	}
}

// Merge lays a person's config under the machine's. The machine's
// identity, when it names one, and every reader it names win whole; the
// person keeps their own identity where the machine names none, and the
// readers the machine does not name. The machine's sign-in, when it names
// one, wins whole too.
func Merge(machine, person *Config) *Config {
	out := &Config{Identity: person.Identity, Readers: map[string]Reader{}, SignIn: person.SignIn}
	if machine.Identity != (Identity{}) {
		out.Identity = machine.Identity
	}
	if machine.SignIn.Set() {
		out.SignIn = machine.SignIn
	}
	for name, r := range person.Readers {
		out.Readers[name] = r
	}
	for name, r := range machine.Readers {
		out.Readers[name] = r
	}
	return out
}
