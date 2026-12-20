package trash

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// maxTrashNameAttempts bounds the collision search so a pathological trash
// directory can never loop forever.
const maxTrashNameAttempts = 10000

// trashInfoTimeLayout is the DeletionDate format required by the XDG trash
// specification: ISO 8601 local time with seconds resolution and no zone.
const trashInfoTimeLayout = "2006-01-02T15:04:05"

// trashEntryExists reports whether name is already used in either files/ or
// info/ of the trash directory dir. Lstat is used so dangling symlinks in
// files/ still count as taken.
func trashEntryExists(dir, name string) (bool, error) {
	for _, p := range []string{
		filepath.Join(dir, "info", name+".trashinfo"),
		filepath.Join(dir, "files", name),
	} {
		_, err := os.Lstat(p)
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
	}
	return false, nil
}

// uniqueTrashName returns the name an item called name should use inside the
// XDG trash directory dir: name itself when free, otherwise "name.2",
// "name.3", ... The original name (including any extension or dots) is kept
// as the prefix, as the specification requires.
func uniqueTrashName(dir, name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/"+string(os.PathSeparator)) {
		return "", fmt.Errorf("trash: invalid trash entry name %q", name)
	}
	for n := 1; n <= maxTrashNameAttempts; n++ {
		candidate := name
		if n > 1 {
			candidate = fmt.Sprintf("%s.%d", name, n)
		}
		taken, err := trashEntryExists(dir, candidate)
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("trash: no free name for %q after %d attempts", name, maxTrashNameAttempts)
}

// escapeTrashPath percent-encodes an absolute path for the Path field of a
// .trashinfo file. Only RFC 3986 unreserved characters and '/' stay literal,
// so spaces, newlines, '%' and non-ASCII bytes (encoded as UTF-8) can never
// corrupt the line-based file.
func escapeTrashPath(path string) string {
	const upperhex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(path))
	for i := 0; i < len(path); i++ {
		c := path[i]
		if c == '/' || c == '-' || c == '.' || c == '_' || c == '~' ||
			('0' <= c && c <= '9') || ('A' <= c && c <= 'Z') || ('a' <= c && c <= 'z') {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(upperhex[c>>4])
		b.WriteByte(upperhex[c&0x0F])
	}
	return b.String()
}

// formatTrashInfo builds the contents of a .trashinfo file for absPath
// deleted at deletion.
func formatTrashInfo(absPath string, deletion time.Time) string {
	return "[Trash Info]\nPath=" + escapeTrashPath(absPath) + "\nDeletionDate=" + deletion.Format(trashInfoTimeLayout) + "\n"
}

// renamePath is os.Rename. Tests replace it to exercise the copy fallback
// without needing two real filesystems.
var renamePath = os.Rename

// movePath moves src to dst. It first tries os.Rename, which is atomic and
// preserves all metadata. If renaming fails (for example EXDEV across
// filesystems) it falls back to a recursive copy followed by removing src.
// src is only removed once the copy has completely succeeded, and copyPath
// removes whatever it created when it fails.
func movePath(src, dst string) error {
	renameErr := renamePath(src, dst)
	if renameErr == nil {
		return nil
	}
	if copyErr := copyPath(src, dst); copyErr != nil {
		return fmt.Errorf("trash: move %s: %w (copy fallback failed: %v)", src, renameErr, copyErr)
	}
	if err := os.RemoveAll(src); err != nil {
		return fmt.Errorf("trash: copied %s to trash but could not remove the original: %w", src, err)
	}
	return nil
}

// copyPath recursively copies src to dst without following symlinks. dst must
// not exist. On failure everything copyPath created is removed again.
func copyPath(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	mode := info.Mode()
	switch {
	case mode&os.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	case info.IsDir():
		// Ensure the owner can traverse and populate the new directory even
		// when the source directory was read-only.
		if err := os.Mkdir(dst, mode.Perm()|0o700); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err == nil {
			for _, entry := range entries {
				if err = copyPath(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
					break
				}
			}
		}
		if err != nil {
			_ = os.RemoveAll(dst)
			return err
		}
		return nil
	case mode.IsRegular():
		return copyFile(src, dst, mode.Perm())
	default:
		return fmt.Errorf("trash: cannot copy non-regular file %s", src)
	}
}

// copyFile copies the regular file src to the new file dst, preserving the
// permission bits. A partial dst is removed on failure.
func copyFile(src, dst string, perm os.FileMode) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			_ = os.Remove(dst)
		}
	}()
	_, err = io.Copy(out, in)
	return err
}
