//go:build windows

package trash

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

// TestSHFileOpStructLayout guards the hand-written mirror of SHFILEOPSTRUCTW
// against accidental field reordering, which would corrupt memory or silently
// recycle the wrong data.
func TestSHFileOpStructLayout(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("offset assertions target 64-bit Windows")
	}
	var op shFileOpStruct
	checks := []struct {
		field string
		got   uintptr
		want  uintptr
	}{
		{"hwnd", unsafe.Offsetof(op.hwnd), 0},
		{"wFunc", unsafe.Offsetof(op.wFunc), 8},
		{"pFrom", unsafe.Offsetof(op.pFrom), 16},
		{"pTo", unsafe.Offsetof(op.pTo), 24},
		{"fFlags", unsafe.Offsetof(op.fFlags), 32},
		{"fAnyOperationsAborted", unsafe.Offsetof(op.fAnyOperationsAborted), 36},
		{"hNameMappings", unsafe.Offsetof(op.hNameMappings), 40},
		{"lpszProgressTitle", unsafe.Offsetof(op.lpszProgressTitle), 48},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("offsetof(%s) = %d, want %d", c.field, c.got, c.want)
		}
	}
	if got := unsafe.Sizeof(op); got != 56 {
		t.Errorf("sizeof(SHFILEOPSTRUCTW) = %d, want 56", got)
	}
}

func stubShellOp(t *testing.T, fn func(string) (uintptr, error)) {
	t.Helper()
	orig := shellOp
	shellOp = fn
	t.Cleanup(func() { shellOp = orig })
}

func TestAvailableWindows(t *testing.T) {
	if !Available() {
		t.Fatal("Available() = false; shell32 SHFileOperationW should be usable on Windows")
	}
}

func TestMoveUnavailableWhenShell32Missing(t *testing.T) {
	orig := shellDLL
	shellDLL = syscall.NewLazyDLL("oen-editor-missing-shell32.dll")
	t.Cleanup(func() { shellDLL = orig })

	if Available() {
		t.Fatal("Available() = true without shell32.dll")
	}
	src := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(src, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Move(src)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Move = %v, want ErrUnavailable", err)
	}
	if _, serr := os.Lstat(src); serr != nil {
		t.Fatalf("source changed after failed Move: %v", serr)
	}
}

func TestShellOpFailureCodePropagates(t *testing.T) {
	if !platformAvailable() {
		t.Skip("shell32 unavailable")
	}
	var calls []string
	stubShellOp(t, func(path string) (uintptr, error) {
		calls = append(calls, path)
		return 0x78, nil // DE_INVALIDFILES / aborted
	})
	src := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(src, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Move(src)
	if err == nil || !strings.Contains(err.Error(), "SHFileOperation failed (120)") {
		t.Fatalf("Move = %v, want SHFileOperation failure code 120", err)
	}
	if errors.Is(err, ErrUnavailable) {
		t.Fatalf("Move = %v; shell failure must not be ErrUnavailable", err)
	}
	wantAbs, aerr := filepath.Abs(src)
	if aerr != nil {
		t.Fatal(aerr)
	}
	if len(calls) != 1 || calls[0] != wantAbs {
		t.Fatalf("shellOp called with %v, want [%q]", calls, wantAbs)
	}
	if data, rerr := os.ReadFile(src); rerr != nil || string(data) != "keep" {
		t.Fatalf("source changed after failed Move: %q, %v", data, rerr)
	}
}

func TestShellOpInjectedErrorPropagates(t *testing.T) {
	if !platformAvailable() {
		t.Skip("shell32 unavailable")
	}
	sentinel := errors.New("simulated shell failure")
	stubShellOp(t, func(string) (uintptr, error) { return 0, sentinel })
	src := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(src, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Move(src)
	if !errors.Is(err, sentinel) {
		t.Fatalf("Move = %v, want wrapped sentinel error", err)
	}
	if _, rerr := os.Lstat(src); rerr != nil {
		t.Fatalf("source removed after failed Move: %v", rerr)
	}
}

func TestShellOpInjectedSuccess(t *testing.T) {
	if !platformAvailable() {
		t.Skip("shell32 unavailable")
	}
	var got string
	stubShellOp(t, func(path string) (uintptr, error) {
		got = path
		return 0, nil
	})
	src := filepath.Join(t.TempDir(), "fake.txt")
	if err := os.WriteFile(src, []byte("fake"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Move(src); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if got == "" {
		t.Fatal("shellOp was not called")
	}
	// The injected implementation does not touch the file; Move must report
	// what shellOp returned without doing any file work itself.
	if data, err := os.ReadFile(src); err != nil || string(data) != "fake" {
		t.Fatalf("injected shellOp should not touch the file: %q, %v", data, err)
	}
}

// TestRealRecycleBin moves a throwaway file to the real Recycle Bin. It is
// opt-in so the default test run never changes the user's desktop state.
func TestRealRecycleBin(t *testing.T) {
	if os.Getenv("OEN_TEST_TRASH") != "1" {
		t.Skip("set OEN_TEST_TRASH=1 to exercise the real Recycle Bin")
	}
	if !Available() {
		t.Skip("Recycle Bin backend unavailable")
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
	t.Logf("moved %s to the Recycle Bin; restore or empty it manually", src)
}
