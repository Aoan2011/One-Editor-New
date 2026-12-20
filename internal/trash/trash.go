// Package trash moves files and directories to the operating system trash:
// the Recycle Bin on Windows, the Trash on macOS and the freedesktop.org
// Trash on Linux and other Unix-like systems.
//
// The package is dependency-free. When no backend is usable the operation
// reports ErrUnavailable so callers can ask the user to confirm a permanent
// delete instead.
package trash

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ErrUnavailable is returned when no trash backend is available on this
// platform. Callers may fall back to a confirmed permanent delete.
var ErrUnavailable = errors.New("trash unavailable")

// Move moves path (a file, symlink or directory) to the OS trash. It returns
// nil on success. Missing paths return the underlying OS error. When the
// platform backend is unavailable or fails with an unsupported error,
// ErrUnavailable (possibly wrapped) is returned so callers can ask for
// confirmation before a permanent delete.
func Move(path string) error {
	if path == "" || strings.IndexByte(path, 0) >= 0 {
		return &os.PathError{Op: "trash", Path: path, Err: os.ErrInvalid}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return &os.PathError{Op: "trash", Path: path, Err: err}
	}
	// Lstat, not Stat: a broken symlink is still a valid item to trash, and a
	// symlink must be moved as a link rather than its target. Missing paths
	// surface the OS error directly instead of ErrUnavailable.
	if _, err := os.Lstat(abs); err != nil {
		return err
	}
	if err := platformMove(abs); err != nil {
		return &os.PathError{Op: "trash", Path: path, Err: err}
	}
	return nil
}

// Available reports whether a trash backend is usable on this platform.
func Available() bool {
	return platformAvailable()
}
