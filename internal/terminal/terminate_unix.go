//go:build unix

package terminal

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// terminateProcessPlatform sends SIGHUP to the session's process group so
// interactive shells propagate the hangup to their jobs, waits briefly for a
// clean exit, and then delivers SIGKILL to the whole group. go-pty starts
// commands with Setsid, so the child's PID is also its process group ID.
func terminateProcessPlatform(p *os.Process, exited <-chan struct{}) error {
	pid := p.Pid
	if pid > 0 {
		_ = syscall.Kill(-pid, syscall.SIGHUP)
	}
	if waitExited(exited, 150*time.Millisecond) {
		return nil
	}
	if pid > 0 {
		if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			// Fall back to killing the session leader itself.
			_ = p.Kill()
			return err
		}
	}
	if !waitExited(exited, 150*time.Millisecond) && pid > 0 {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
	return nil
}
