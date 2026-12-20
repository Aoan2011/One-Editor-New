//go:build windows

package trash

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	// wFunc for SHFileOperationW.
	foDelete = 0x0003

	// fFlags for SHFileOperationW.
	fofSilent         = 0x0004
	fofNoConfirmation = 0x0010
	fofAllowUndo      = 0x0040
	fofNoErrorUI      = 0x0400
)

var (
	shellDLL             = syscall.NewLazyDLL("shell32.dll")
	procSHFileOperationW = shellDLL.NewProc("SHFileOperationW")
)

// shFileOpStruct mirrors SHFILEOPSTRUCTW from shellapi.h. Field order and
// types match the C layout on both 386 and amd64; do not reorder.
type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// shellOp is the low-level recycle operation. It returns the Win32 result
// code of SHFileOperationW (zero on success). Tests replace it so Move can
// be exercised without touching the real Recycle Bin.
var shellOp = shFileOperation

func shFileOperation(path string) (uintptr, error) {
	// SHFileOperationW expects a double-NUL terminated list of paths;
	// UTF16FromString already appends the first NUL.
	from, err := syscall.UTF16FromString(path)
	if err != nil {
		return 0, err
	}
	from = append(from, 0)
	op := shFileOpStruct{
		wFunc:  foDelete,
		pFrom:  &from[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI,
	}
	r1, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	// Keep op (and through its pFrom field the path buffer) alive until the
	// call has returned.
	runtime.KeepAlive(&op)
	return r1, nil
}

// platformAvailable reports whether shell32 and SHFileOperationW can be
// loaded.
func platformAvailable() bool {
	return shellDLL.Load() == nil && procSHFileOperationW.Find() == nil
}

// platformMove sends abs to the Recycle Bin with SHFileOperationW(FO_DELETE).
// Any nonzero result code means the shell refused or aborted the operation
// and the file was left in place.
func platformMove(abs string) error {
	if !platformAvailable() {
		return ErrUnavailable
	}
	code, err := shellOp(abs)
	if err != nil {
		return fmt.Errorf("trash: %w", err)
	}
	if code != 0 {
		return fmt.Errorf("trash: SHFileOperation failed (%d)", code)
	}
	return nil
}
