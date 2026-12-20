//go:build windows

package clipboard

import (
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procGetClipboardData = user32.NewProc("GetClipboardData")

	procGlobalAlloc  = kernel32.NewProc("GlobalAlloc")
	procGlobalFree   = kernel32.NewProc("GlobalFree")
	procGlobalLock   = kernel32.NewProc("GlobalLock")
	procGlobalUnlock = kernel32.NewProc("GlobalUnlock")
	procGlobalSize   = kernel32.NewProc("GlobalSize")
)

// pointerFromUintptr turns an address returned by a Win32 API into an
// unsafe.Pointer. Win32 addresses for clipboard handles refer to global
// memory owned by Windows, not the Go heap, so converting them does not
// involve Go pointer liveness. The round trip through &addr avoids a direct
// uintptr-to-unsafe.Pointer conversion that go vet cannot verify.
func pointerFromUintptr(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

// platformReadText reads CF_UNICODETEXT directly through the Win32 API.
func platformReadText() (string, error) {
	// Clipboard ownership is per-thread; stay on one OS thread until
	// CloseClipboard has run.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if r1, _, _ := procOpenClipboard.Call(0); r1 == 0 {
		return "", ErrUnavailable
	}
	defer procCloseClipboard.Call()

	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		// The clipboard is empty or holds no Unicode text.
		return "", nil
	}

	ptr, _, _ := procGlobalLock.Call(h)
	if ptr == 0 {
		return "", ErrUnavailable
	}
	defer procGlobalUnlock.Call(h)

	size, _, _ := procGlobalSize.Call(h)
	if size < 2 {
		return "", nil
	}

	units := unsafe.Slice((*uint16)(pointerFromUintptr(ptr)), int(size/2))
	n := 0
	for n < len(units) && units[n] != 0 {
		n++
	}
	if n == 0 {
		return "", nil
	}
	return string(utf16.Decode(units[:n])), nil
}

// platformWriteText replaces the clipboard with CF_UNICODETEXT using the Win32
// API. The system takes ownership of the global memory on success.
func platformWriteText(text string) error {
	// CF_UNICODETEXT cannot represent text past an embedded NUL.
	if i := strings.IndexByte(text, 0); i >= 0 {
		text = text[:i]
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	units := utf16.Encode([]rune(text))
	count := len(units) + 1
	// GlobalAlloc takes a byte count; include the terminating NUL.
	h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(count)*2)
	if h == 0 {
		return ErrUnavailable
	}
	owned := true
	defer func() {
		if owned {
			_, _, _ = procGlobalFree.Call(h)
		}
	}()

	ptr, _, _ := procGlobalLock.Call(h)
	if ptr == 0 {
		return ErrUnavailable
	}
	dst := unsafe.Slice((*uint16)(pointerFromUintptr(ptr)), count)
	copy(dst, units)
	dst[len(units)] = 0
	_, _, _ = procGlobalUnlock.Call(h)

	if r1, _, _ := procOpenClipboard.Call(0); r1 == 0 {
		return ErrUnavailable
	}
	defer procCloseClipboard.Call()

	if r1, _, _ := procEmptyClipboard.Call(); r1 == 0 {
		return ErrUnavailable
	}
	if r1, _, _ := procSetClipboardData.Call(cfUnicodeText, h); r1 == 0 {
		return ErrUnavailable
	}
	// On success the clipboard owns h; freeing it here would corrupt the
	// clipboard data. Deferred cleanup still closes the clipboard first.
	owned = false
	return nil
}
