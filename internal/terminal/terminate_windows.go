//go:build windows

package terminal

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

// terminateProcessPlatform terminates the whole Windows process tree with
// taskkill /T /F (ConPTY shells spawn child processes that a plain
// Process.Kill would orphan), falling back to killing the root process.
func terminateProcessPlatform(p *os.Process, _ <-chan struct{}) error {
	if p == nil {
		return nil
	}
	kill := exec.Command("taskkill", "/PID", strconv.Itoa(p.Pid), "/T", "/F")
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = kill.Run()
	// The process may already be gone; Process.Kill is best-effort.
	_ = p.Kill()
	return nil
}
