package service

import (
	"fmt"
	"path/filepath"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

// trusted are who may change a program that runs for every person: SYSTEM,
// the Administrators, and Windows' own installer.
var trusted = []string{
	"S-1-5-18",
	"S-1-5-32-544",
	"S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464",
}

const (
	fileWriteData   = 0x0002
	fileDeleteChild = 0x0040
	inheritOnly     = 0x08
	// takes is every right that lets somebody put another thing in place of
	// this one, whether it is a file or a folder.
	takes = windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER | windows.GENERIC_ALL
)

// checkTrusted refuses a program somebody who is no administrator could
// replace: by its own file, or by a folder above it.
func checkTrusted(exe string) error {
	rights := windows.ACCESS_MASK(takes | fileWriteData | windows.GENERIC_WRITE)
	for p := exe; ; p = filepath.Dir(p) {
		if err := onlyTrusted(p, rights); err != nil {
			return fmt.Errorf("%w; put it under Program Files, then install it again", err)
		}
		if p == filepath.Dir(p) {
			return nil
		}
		rights = takes | fileDeleteChild
	}
}

// onlyTrusted holds the rights on path to whoever is trusted.
func onlyTrusted(path string, rights windows.ACCESS_MASK) error {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("read who may change %s: %w", path, err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return fmt.Errorf("read who may change %s: %w", path, err)
	}
	if dacl == nil {
		return fmt.Errorf("everybody may change %s", path)
	}
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return fmt.Errorf("read who may change %s: %w", path, err)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceFlags&inheritOnly != 0 || ace.Mask&rights == 0 {
			continue
		}
		if who := (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String(); !slices.Contains(trusted, who) {
			return fmt.Errorf("%s, who is no administrator, may change %s", who, path)
		}
	}
	return nil
}
