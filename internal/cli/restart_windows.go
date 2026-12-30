package cli

import "errors"

// startAgain does nothing on Windows, where the installer that replaces
// the program starts the task again.
func startAgain(string) error {
	return errors.New("on Windows the installer starts the new build")
}
