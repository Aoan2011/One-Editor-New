//go:build !windows && !darwin

package trash

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	gioCommand = "gio"
	// trashInfoAttempts bounds the retry loop used when another process
	// claims the same trash entry between choosing a name and reserving its
	// metadata file.
	trashInfoAttempts = 100
)

// Hooks replaced in tests so the freedesktop.org backend can be exercised
// without gio, without the real home directory and without the real clock.
var (
	lookPath     = exec.LookPath
	userTrashDir = defaultUserTrashDir
	timeNow      = time.Now
	runGio       = func(gio, path string) ([]byte, error) {
		return exec.Command(gio, "trash", "--", path).CombinedOutput()
	}
)

// platformMove moves abs to the freedesktop.org Trash. It prefers
// `gio trash` when GLib's gio tool is installed because gio also implements
// per-mount trash directories; otherwise it writes the trash entry directly
// under $XDG_DATA_HOME/Trash (falling back to ~/.local/share/Trash).
func platformMove(abs string) error {
	if gio, err := lookPath(gioCommand); err == nil {
		out, err := runGio(gio, abs)
		if err != nil {
			if detail := strings.TrimSpace(string(out)); detail != "" {
				return fmt.Errorf("trash: gio trash: %w: %s", err, detail)
			}
			return fmt.Errorf("trash: gio trash: %w", err)
		}
		return nil
	}
	dir, err := userTrashDir()
	if err != nil {
		return err
	}
	return trashInto(dir, abs)
}

// platformAvailable reports whether gio is installed or the user's XDG trash
// directory already exists or can be created.
func platformAvailable() bool {
	if _, err := lookPath(gioCommand); err == nil {
		return true
	}
	dir, err := userTrashDir()
	if err != nil {
		return false
	}
	return ensureTrashDirs(dir) == nil
}

// defaultUserTrashDir implements the XDG base directory lookup for the home
// trash: $XDG_DATA_HOME/Trash, or ~/.local/share/Trash when XDG_DATA_HOME is
// unset or not absolute.
func defaultUserTrashDir() (string, error) {
	if dataHome := os.Getenv("XDG_DATA_HOME"); dataHome != "" && filepath.IsAbs(dataHome) {
		return filepath.Join(dataHome, "Trash"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("%w: cannot locate home directory: %v", ErrUnavailable, err)
	}
	if home == "" {
		return "", fmt.Errorf("%w: cannot locate home directory", ErrUnavailable)
	}
	return filepath.Join(home, ".local", "share", "Trash"), nil
}

// ensureTrashDirs creates the files/ and info/ subdirectories of the XDG
// trash directory dir.
func ensureTrashDirs(dir string) error {
	for _, sub := range []string{"files", "info"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return fmt.Errorf("trash: create trash directory: %w", err)
		}
	}
	return nil
}

// trashInto moves abs into the XDG trash directory dir, creating the item
// under files/ and its recovery metadata under info/ as described by the
// freedesktop.org Trash specification.
func trashInto(dir, abs string) error {
	if err := ensureTrashDirs(dir); err != nil {
		return err
	}
	name := filepath.Base(abs)
	if name == "" || name == "." || name == ".." || name == string(filepath.Separator) {
		return fmt.Errorf("trash: cannot trash %q", abs)
	}
	for attempt := 0; attempt < trashInfoAttempts; attempt++ {
		unique, err := uniqueTrashName(dir, name)
		if err != nil {
			return err
		}
		infoPath := filepath.Join(dir, "info", unique+".trashinfo")
		// Reserve the metadata file with O_EXCL so two concurrent trashes of
		// the same name cannot claim the same entry.
		f, err := os.OpenFile(infoPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("trash: create metadata: %w", err)
		}
		info := formatTrashInfo(abs, timeNow())
		_, werr := f.WriteString(info)
		cerr := f.Close()
		if werr == nil {
			werr = cerr
		}
		if werr != nil {
			_ = os.Remove(infoPath)
			return fmt.Errorf("trash: write metadata: %w", werr)
		}
		dst := filepath.Join(dir, "files", unique)
		if err := movePath(abs, dst); err != nil {
			// No item without metadata: never leave a recovery record for an
			// item that stayed in place.
			_ = os.Remove(infoPath)
			return err
		}
		return nil
	}
	return fmt.Errorf("trash: could not reserve a trash entry for %q", abs)
}
