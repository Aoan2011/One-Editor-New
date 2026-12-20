package trash

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// setupTrashLayout creates an empty XDG trash layout (files/ and info/) under
// a temporary directory and returns the trash root. It does not depend on
// platform-specific code so it runs on every host.
func setupTrashLayout(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"files", "info"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// failRename replaces renamePath with a function that always fails, which
// forces movePath onto its copy fallback even on a single filesystem.
func failRename(t *testing.T, err error) {
	t.Helper()
	orig := renamePath
	renamePath = func(oldpath, newpath string) error {
		return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: err}
	}
	t.Cleanup(func() { renamePath = orig })
}

func TestMoveInvalidPath(t *testing.T) {
	for _, path := range []string{"", "a\x00b"} {
		if err := Move(path); !errors.Is(err, os.ErrInvalid) {
			t.Errorf("Move(%q) = %v, want os.ErrInvalid", path, err)
		}
	}
}

func TestMoveMissingPathReturnsOSError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	err := Move(missing)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Move(missing) = %v, want os.ErrNotExist", err)
	}
	if errors.Is(err, ErrUnavailable) {
		t.Fatalf("Move(missing) = %v, must not be ErrUnavailable", err)
	}
}

func TestEscapeTrashPath(t *testing.T) {
	tests := []struct{ in, want string }{
		{"/home/user/notes.txt", "/home/user/notes.txt"},
		{"/home/user/my notes.txt", "/home/user/my%20notes.txt"},
		{"/tmp/a#b?c&d.txt", "/tmp/a%23b%3Fc%26d.txt"},
		{"/tmp/100%.txt", "/tmp/100%25.txt"},
		{"/tmp/new\nline.txt", "/tmp/new%0Aline.txt"},
		{"/tmp/carriage\rreturn\t.txt", "/tmp/carriage%0Dreturn%09.txt"},
		{"/home/u/日本語.txt", "/home/u/%E6%97%A5%E6%9C%AC%E8%AA%9E.txt"},
		{"/tmp/a-b_c.d~e/f", "/tmp/a-b_c.d~e/f"},
	}
	for _, tc := range tests {
		if got := escapeTrashPath(tc.in); got != tc.want {
			t.Errorf("escapeTrashPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatTrashInfo(t *testing.T) {
	at := time.Date(2026, 12, 20, 9, 5, 7, 0, time.UTC)
	got := formatTrashInfo("/tmp/my file.txt", at)
	want := "[Trash Info]\nPath=/tmp/my%20file.txt\nDeletionDate=2026-12-20T09:05:07\n"
	if got != want {
		t.Fatalf("formatTrashInfo = %q, want %q", got, want)
	}
}

func TestUniqueTrashName(t *testing.T) {
	dir := setupTrashLayout(t)
	touch := func(rel string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if got, err := uniqueTrashName(dir, "notes.txt"); err != nil || got != "notes.txt" {
		t.Fatalf("empty trash: uniqueTrashName = %q, %v; want notes.txt", got, err)
	}
	touch("files/notes.txt")
	if got, err := uniqueTrashName(dir, "notes.txt"); err != nil || got != "notes.txt.2" {
		t.Fatalf("file collision: uniqueTrashName = %q, %v; want notes.txt.2", got, err)
	}
	touch("info/notes.txt.2.trashinfo")
	if got, err := uniqueTrashName(dir, "notes.txt"); err != nil || got != "notes.txt.3" {
		t.Fatalf("metadata collision: uniqueTrashName = %q, %v; want notes.txt.3", got, err)
	}
	touch("files/notes.txt.3")
	if got, err := uniqueTrashName(dir, "notes.txt"); err != nil || got != "notes.txt.4" {
		t.Fatalf("second file collision: uniqueTrashName = %q, %v; want notes.txt.4", got, err)
	}
	// Directories with dots keep the whole name as the prefix.
	touch("files/dir.v1")
	if got, err := uniqueTrashName(dir, "dir.v1"); err != nil || got != "dir.v1.2" {
		t.Fatalf("directory with dots: uniqueTrashName = %q, %v; want dir.v1.2", got, err)
	}
	// A dangling symlink in files/ still occupies the name.
	if err := os.Symlink(filepath.Join(dir, "missing-target"), filepath.Join(dir, "files", "link")); err != nil {
		t.Logf("symlink unavailable, skipping dangling-link case: %v", err)
	} else if got, err := uniqueTrashName(dir, "link"); err != nil || got != "link.2" {
		t.Fatalf("dangling symlink: uniqueTrashName = %q, %v; want link.2", got, err)
	}

	for _, bad := range []string{"", ".", "..", "a/b"} {
		if _, err := uniqueTrashName(dir, bad); err == nil {
			t.Errorf("uniqueTrashName(%q) succeeded, want error", bad)
		}
	}
}

func TestMovePathRename(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(dir, "dst.txt")
	if err := os.WriteFile(src, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := movePath(src, dst); err != nil {
		t.Fatalf("movePath: %v", err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still present after move: %v", err)
	}
	if data, err := os.ReadFile(dst); err != nil || string(data) != "payload" {
		t.Fatalf("dst = %q, %v; want payload", data, err)
	}
}

func TestMovePathCopyFallbackFile(t *testing.T) {
	failRename(t, errors.New("simulated EXDEV"))
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(dir, "dst.txt")
	if err := os.WriteFile(src, []byte("payload"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := movePath(src, dst); err != nil {
		t.Fatalf("movePath: %v", err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still present after copy fallback: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "payload" {
		t.Fatalf("dst = %q, %v; want payload", data, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(dst)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o640 {
			t.Fatalf("copied mode = %o, want 640", perm)
		}
	}
}

func TestMovePathCopyFallbackDir(t *testing.T) {
	failRename(t, errors.New("simulated EXDEV"))
	dir := t.TempDir()
	src := filepath.Join(dir, "tree")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "top.txt"), []byte("top"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "deep.txt"), []byte("deep"), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "moved")
	if err := movePath(src, dst); err != nil {
		t.Fatalf("movePath: %v", err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still present after copy fallback: %v", err)
	}
	want := map[string]string{"top.txt": "top", "sub/deep.txt": "deep"}
	for rel, content := range want {
		data, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rel)))
		if err != nil || string(data) != content {
			t.Fatalf("copied %s = %q, %v; want %q", rel, data, err, content)
		}
	}
}

func TestMovePathCopyFallbackSymlink(t *testing.T) {
	dir := t.TempDir()
	srcDir := filepath.Join(dir, "src")
	if err := os.Mkdir(srcDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target-does-not-exist", filepath.Join(srcDir, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	failRename(t, errors.New("simulated EXDEV"))
	dst := filepath.Join(dir, "dst")
	if err := movePath(srcDir, dst); err != nil {
		t.Fatalf("movePath: %v", err)
	}
	if _, err := os.Lstat(srcDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still present after copy fallback: %v", err)
	}
	got, err := os.Readlink(filepath.Join(dst, "link"))
	if err != nil || got != "target-does-not-exist" {
		t.Fatalf("copied link = %q, %v; want target-does-not-exist", got, err)
	}
}

func TestMovePathCopyFailureKeepsSource(t *testing.T) {
	failRename(t, errors.New("simulated EXDEV"))
	dir := t.TempDir()
	src := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(src, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The destination parent does not exist, so the copy fallback must fail.
	dst := filepath.Join(dir, "missing", "child", "keep.txt")
	if err := movePath(src, dst); err == nil {
		t.Fatal("movePath succeeded, want error")
	}
	if data, err := os.ReadFile(src); err != nil || string(data) != "keep" {
		t.Fatalf("source changed after failed move: %q, %v", data, err)
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial destination left behind: %v", err)
	}
}
