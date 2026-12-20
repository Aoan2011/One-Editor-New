//go:build darwin

package trash

import (
	"fmt"
	"os/exec"
	"strings"
)

// darwinDeleteScript asks Finder to move the POSIX file given as the first
// run argument to the Trash. The path is passed as data via argv and never
// interpolated into the script text, so filenames cannot inject AppleScript.
const darwinDeleteScript = `on run argv
	tell application "Finder" to delete POSIX file (item 1 of argv)
end run`

const osascriptName = "osascript"

// Hooks replaced in tests so the Finder backend can be exercised without
// launching osascript.
var (
	lookPath     = exec.LookPath
	runOsascript = func(bin, path string) ([]byte, error) {
		return exec.Command(bin, "-e", darwinDeleteScript, path).CombinedOutput()
	}
)

// platformMove moves abs to the macOS Trash through osascript and Finder.
func platformMove(abs string) error {
	bin, err := lookPath(osascriptName)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	out, err := runOsascript(bin, abs)
	if err != nil {
		if detail := strings.TrimSpace(string(out)); detail != "" {
			return fmt.Errorf("trash: osascript: %w: %s", err, detail)
		}
		return fmt.Errorf("trash: osascript: %w", err)
	}
	return nil
}

// platformAvailable reports whether osascript is on PATH.
func platformAvailable() bool {
	_, err := lookPath(osascriptName)
	return err == nil
}
