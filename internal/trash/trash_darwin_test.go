//go:build darwin

package trash

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stubDarwin(t *testing.T, look func(string) (string, error), run func(bin, path string) ([]byte, error)) {
	t.Helper()
	origLook, origRun := lookPath, runOsascript
	lookPath = look
	runOsascript = run
	t.Cleanup(func() { lookPath, runOsascript = origLook, origRun })
}

func TestDarwinMovePassesPathAsArgument(t *testing.T) {
	var gotBin, gotPath string
	stubDarwin(t, func(name string) (string, error) {
		if name != osascriptName {
			return "", errors.New("unexpected lookup: " + name)
		}
		return "/usr/bin/osascript", nil
	}, func(bin, path string) ([]byte, error) {
		gotBin, gotPath = bin, path
		return nil, nil
	})

	// A filename crafted to look like AppleScript code must arrive as argv
	// data, never as part of the script text.
	src := filepath.Join(t.TempDir(), `x" & (do shell script "echo pwned") & ".txt`)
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
	if gotBin != "/usr/bin/osascript" {
		t.Fatalf("osascript binary = %q, want /usr/bin/osascript", gotBin)
	}
	if gotPath != wantAbs {
		t.Fatalf("path argument = %q, want %q", gotPath, wantAbs)
	}
	if strings.Contains(darwinDeleteScript, "pwned") {
		t.Fatal("path was interpolated into the AppleScript source")
	}
}

func TestDarwinMoveUnavailableWithoutOsascript(t *testing.T) {
	stubDarwin(t, func(string) (string, error) { return "", errors.New("not found") }, func(string, string) ([]byte, error) {
		t.Error("osascript runner called although lookup failed")
		return nil, nil
	})
	src := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(src, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if Available() {
		t.Fatal("Available() = true without osascript")
	}
	err := Move(src)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Move = %v, want ErrUnavailable", err)
	}
	if _, serr := os.Lstat(src); serr != nil {
		t.Fatalf("source changed after failed Move: %v", serr)
	}
}

func TestDarwinMoveRunnerError(t *testing.T) {
	stubDarwin(t, func(string) (string, error) { return "/usr/bin/osascript", nil }, func(string, string) ([]byte, error) {
		return []byte("execution error: Finder got an error\n"), errors.New("exit status 1")
	})
	src := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(src, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Move(src)
	if err == nil || !strings.Contains(err.Error(), "Finder got an error") {
		t.Fatalf("Move = %v, want osascript error detail", err)
	}
	if errors.Is(err, ErrUnavailable) {
		t.Fatalf("runner failure must not be ErrUnavailable: %v", err)
	}
	if _, serr := os.Lstat(src); serr != nil {
		t.Fatalf("source changed after failed Move: %v", serr)
	}
}

func TestRealTrashOptIn(t *testing.T) {
	if os.Getenv("OEN_TEST_TRASH") != "1" {
		t.Skip("set OEN_TEST_TRASH=1 to exercise the real macOS Trash")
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
