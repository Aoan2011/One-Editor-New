//go:build !windows && !darwin

package trash

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func stubLookPath(t *testing.T, fn func(string) (string, error)) {
	t.Helper()
	orig := lookPath
	lookPath = fn
	t.Cleanup(func() { lookPath = orig })
}

func stubUserTrashDir(t *testing.T, dir string, err error) {
	t.Helper()
	orig := userTrashDir
	userTrashDir = func() (string, error) { return dir, err }
	t.Cleanup(func() { userTrashDir = orig })
}

func stubNow(t *testing.T, fn func() time.Time) {
	t.Helper()
	orig := timeNow
	timeNow = fn
	t.Cleanup(func() { timeNow = orig })
}

func TestTrashIntoFile(t *testing.T) {
	trashDir := filepath.Join(t.TempDir(), "Trash")
	src := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(src, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 20, 9, 5, 7, 0, time.UTC)
	stubNow(t, func() time.Time { return at })

	if err := trashInto(trashDir, src); err != nil {
		t.Fatalf("trashInto: %v", err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still present: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(trashDir, "files", "note.txt"))
	if err != nil || string(data) != "hello" {
		t.Fatalf("trashed file = %q, %v; want hello", data, err)
	}
	info, err := os.ReadFile(filepath.Join(trashDir, "info", "note.txt.trashinfo"))
	if err != nil {
		t.Fatal(err)
	}
	want := "[Trash Info]\nPath=" + escapeTrashPath(src) + "\nDeletionDate=2026-12-20T09:05:07\n"
	if string(info) != want {
		t.Fatalf("trashinfo = %q, want %q", info, want)
	}
	for _, sub := range []string{"files", "info"} {
		st, err := os.Stat(filepath.Join(trashDir, sub))
		if err != nil || !st.IsDir() {
			t.Fatalf("%s missing or not a directory: %v", sub, err)
		}
	}
}

func TestTrashIntoNameCollisions(t *testing.T) {
	trashDir := filepath.Join(t.TempDir(), "Trash")
	contents := []string{"first", "second", "third"}
	var sources []string
	for _, content := range contents {
		src := filepath.Join(t.TempDir(), "same.txt")
		if err := os.WriteFile(src, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		sources = append(sources, src)
	}
	for i, src := range sources {
		if err := trashInto(trashDir, src); err != nil {
			t.Fatalf("trashInto #%d: %v", i, err)
		}
	}
	for i, name := range []string{"same.txt", "same.txt.2", "same.txt.3"} {
		data, err := os.ReadFile(filepath.Join(trashDir, "files", name))
		if err != nil || string(data) != contents[i] {
			t.Fatalf("files/%s = %q, %v; want %q", name, data, err, contents[i])
		}
		info, err := os.ReadFile(filepath.Join(trashDir, "info", name+".trashinfo"))
		if err != nil {
			t.Fatalf("info/%s.trashinfo: %v", name, err)
		}
		if !strings.Contains(string(info), "Path="+escapeTrashPath(sources[i])+"\n") {
			t.Fatalf("info/%s.trashinfo = %q, want path %q", name, info, sources[i])
		}
	}
}

func TestTrashIntoDirectory(t *testing.T) {
	trashDir := t.TempDir()
	src := filepath.Join(t.TempDir(), "project")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "file.txt"), []byte("nested"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := trashInto(trashDir, src); err != nil {
		t.Fatalf("trashInto: %v", err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still present: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(trashDir, "files", "project", "sub", "file.txt"))
	if err != nil || string(data) != "nested" {
		t.Fatalf("trashed directory = %q, %v; want nested", data, err)
	}
	if _, err := os.Stat(filepath.Join(trashDir, "info", "project.trashinfo")); err != nil {
		t.Fatalf("missing trashinfo for directory: %v", err)
	}
}

func TestTrashIntoCopyFallback(t *testing.T) {
	failRename(t, errors.New("simulated EXDEV"))
	trashDir := t.TempDir()
	src := filepath.Join(t.TempDir(), "big.bin")
	if err := os.WriteFile(src, []byte("cross-device"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := trashInto(trashDir, src); err != nil {
		t.Fatalf("trashInto: %v", err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still present: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(trashDir, "files", "big.bin"))
	if err != nil || string(data) != "cross-device" {
		t.Fatalf("trashed file = %q, %v; want cross-device", data, err)
	}
	if _, err := os.Stat(filepath.Join(trashDir, "info", "big.bin.trashinfo")); err != nil {
		t.Fatalf("missing trashinfo: %v", err)
	}
}

func TestTrashIntoMissingSourceRemovesMetadata(t *testing.T) {
	trashDir := t.TempDir()
	src := filepath.Join(t.TempDir(), "gone.txt")
	err := trashInto(trashDir, src)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("trashInto(missing) = %v, want os.ErrNotExist", err)
	}
	for _, sub := range []string{"files", "info"} {
		entries, rerr := os.ReadDir(filepath.Join(trashDir, sub))
		if rerr != nil {
			t.Fatal(rerr)
		}
		if len(entries) != 0 {
			t.Fatalf("%s has leftovers after failed trash: %v", sub, entries)
		}
	}
}

func TestTrashIntoSpecialNames(t *testing.T) {
	trashDir := t.TempDir()
	name := "sp ace 'quoted' 日本語\nline.txt"
	src := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(src, []byte("odd name"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := trashInto(trashDir, src); err != nil {
		t.Fatalf("trashInto: %v", err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still present: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(trashDir, "files", name))
	if err != nil || string(data) != "odd name" {
		t.Fatalf("trashed file = %q, %v; want odd name", data, err)
	}
	info, err := os.ReadFile(filepath.Join(trashDir, "info", name+".trashinfo"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(info), "\n")
	if len(lines) != 4 || lines[0] != "[Trash Info]" || lines[1] != "Path="+escapeTrashPath(src) {
		t.Fatalf("trashinfo = %q, want single-line escaped Path entry", info)
	}
	if !strings.HasPrefix(lines[2], "DeletionDate=") || lines[3] != "" {
		t.Fatalf("trashinfo = %q, want DeletionDate line and trailing newline", info)
	}
}

func TestPlatformMoveUsesGio(t *testing.T) {
	stubLookPath(t, func(name string) (string, error) {
		if name != gioCommand {
			return "", errors.New("unexpected lookup: " + name)
		}
		return "/usr/bin/gio", nil
	})
	var gotBin, gotPath string
	origRun := runGio
	runGio = func(gio, path string) ([]byte, error) {
		gotBin, gotPath = gio, path
		return nil, nil
	}
	t.Cleanup(func() { runGio = origRun })

	src := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(src, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Move(src); err != nil {
		t.Fatalf("Move: %v", err)
	}
	wantAbs, err := filepath.Abs(src)
	if err != nil {
		t.Fatal(err)
	}
	if gotBin != "/usr/bin/gio" || gotPath != wantAbs {
		t.Fatalf("gio called as %q %q, want %q %q", gotBin, gotPath, "/usr/bin/gio", wantAbs)
	}
	// gio is the only backend used when present: nothing was written to a
	// manual trash directory.
	if data, rerr := os.ReadFile(src); rerr != nil || string(data) != "x" {
		t.Fatalf("injected gio should not touch the file: %q, %v", data, rerr)
	}
}

func TestPlatformMoveGioError(t *testing.T) {
	stubLookPath(t, func(string) (string, error) { return "/usr/bin/gio", nil })
	origRun := runGio
	runGio = func(gio, path string) ([]byte, error) {
		return []byte("gio: operation not supported\n"), errors.New("exit status 1")
	}
	t.Cleanup(func() { runGio = origRun })

	src := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(src, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Move(src)
	if err == nil || !strings.Contains(err.Error(), "operation not supported") {
		t.Fatalf("Move = %v, want gio error detail", err)
	}
	if errors.Is(err, ErrUnavailable) {
		t.Fatalf("gio failure must not be ErrUnavailable: %v", err)
	}
	if data, rerr := os.ReadFile(src); rerr != nil || string(data) != "keep" {
		t.Fatalf("source changed after failed Move: %q, %v", data, rerr)
	}
}

func TestPlatformMoveWithoutGioUsesManualTrash(t *testing.T) {
	stubLookPath(t, func(string) (string, error) { return "", errors.New("not found") })
	trashDir := filepath.Join(t.TempDir(), "Trash")
	stubUserTrashDir(t, trashDir, nil)

	src := filepath.Join(t.TempDir(), "fallback.txt")
	if err := os.WriteFile(src, []byte("manual"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Move(src); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still present: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(trashDir, "files", "fallback.txt"))
	if err != nil || string(data) != "manual" {
		t.Fatalf("trashed file = %q, %v; want manual", data, err)
	}
	info, err := os.ReadFile(filepath.Join(trashDir, "info", "fallback.txt.trashinfo"))
	if err != nil {
		t.Fatalf("missing trashinfo: %v", err)
	}
	if !strings.Contains(string(info), "Path="+escapeTrashPath(src)+"\n") {
		t.Fatalf("trashinfo = %q, want escaped path %q", info, src)
	}
}

func TestPlatformMoveUnavailable(t *testing.T) {
	stubLookPath(t, func(string) (string, error) { return "", errors.New("not found") })
	stubUserTrashDir(t, "", ErrUnavailable)

	if Available() {
		t.Fatal("Available() = true without gio or a trash directory")
	}
	src := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(src, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Move(src)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Move = %v, want ErrUnavailable", err)
	}
	if data, rerr := os.ReadFile(src); rerr != nil || string(data) != "keep" {
		t.Fatalf("source changed after failed Move: %q, %v", data, rerr)
	}
	// Missing paths still report the OS error, never ErrUnavailable.
	if err := Move(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Move(missing) = %v, want os.ErrNotExist", err)
	}
}

func TestPlatformAvailable(t *testing.T) {
	trashDir := filepath.Join(t.TempDir(), "not", "yet", "Trash")
	stubLookPath(t, func(string) (string, error) { return "", errors.New("not found") })
	stubUserTrashDir(t, trashDir, nil)
	if !Available() {
		t.Fatal("Available() = false with a creatable trash directory")
	}
	if _, err := os.Stat(filepath.Join(trashDir, "info")); err != nil {
		t.Fatalf("Available did not prepare trash directories: %v", err)
	}

	stubLookPath(t, func(string) (string, error) { return "/usr/bin/gio", nil })
	stubUserTrashDir(t, "", ErrUnavailable)
	if !Available() {
		t.Fatal("Available() = false with gio present")
	}

	stubLookPath(t, func(string) (string, error) { return "", errors.New("not found") })
	if Available() {
		t.Fatal("Available() = true without any backend")
	}
}

func TestDefaultUserTrashDir(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/custom/data")
	got, err := defaultUserTrashDir()
	if err != nil || got != filepath.Join("/custom/data", "Trash") {
		t.Fatalf("with XDG_DATA_HOME: = %q, %v", got, err)
	}

	// Relative XDG_DATA_HOME values must be ignored per the XDG spec.
	t.Setenv("XDG_DATA_HOME", "relative/path")
	home := t.TempDir()
	t.Setenv("HOME", home)
	got, err = defaultUserTrashDir()
	if err != nil || got != filepath.Join(home, ".local", "share", "Trash") {
		t.Fatalf("with relative XDG_DATA_HOME: = %q, %v; want home fallback", got, err)
	}
}

func TestRealTrashOptIn(t *testing.T) {
	if os.Getenv("OEN_TEST_TRASH") != "1" {
		t.Skip("set OEN_TEST_TRASH=1 to exercise the real system Trash")
	}
	src := filepath.Join(t.TempDir(), "oen-trash-test.txt")
	if err := os.WriteFile(src, []byte("trash me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Move(src); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source still present after Move: %v", err)
	}
}
