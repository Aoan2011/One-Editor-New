// Package clipboard provides a small, dependency-free abstraction over the
// system clipboard. Backends that cannot be used report ErrUnavailable so
// callers can fall back to an in-process clipboard.
package clipboard

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
)

// ErrUnavailable is returned when no system clipboard backend can be used.
var ErrUnavailable = errors.New("system clipboard unavailable")

// ReadText returns the current system clipboard text. An empty clipboard
// yields ("", nil). When no backend is usable it returns ("", ErrUnavailable).
func ReadText() (string, error) {
	return platformReadText()
}

// WriteText replaces the system clipboard contents with text. It returns
// ErrUnavailable when no backend is usable.
func WriteText(text string) error {
	return platformWriteText(text)
}

// cmdSpec describes one command-line backend candidate.
type cmdSpec struct {
	name string
	args []string
}

// cmdRunner runs a command, feeds it stdin, and returns its stdout. Tests
// replace runCmd to exercise command backends without touching the clipboard.
type cmdRunner func(name string, args []string, stdin string) (string, error)

// execCommand is the exec.Command hook used by defaultRunCmd.
var execCommand = exec.Command

// runCmd and lookPath are package variables so tests can substitute fakes
// without invoking real clipboard tools or consulting PATH.
var (
	runCmd   cmdRunner                    = defaultRunCmd
	lookPath func(string) (string, error) = exec.LookPath
)

// defaultRunCmd runs name with args, supplies stdin and captures stdout.
//
// stdout is written to a temporary file rather than a pipe: helpers such as
// wl-copy and xclip fork a background process that may inherit stdout, and an
// inherited pipe would keep Cmd.Wait blocked until that process exits. Stderr
// is left nil so os/exec connects it to the null device, avoiding the same
// problem there.
func defaultRunCmd(name string, args []string, stdin string) (string, error) {
	cmd := execCommand(name, args...)
	cmd.Stdin = strings.NewReader(stdin)

	out, err := os.CreateTemp("", "oen-clipboard-*")
	if err != nil {
		return "", err
	}
	outName := out.Name()
	defer func() {
		_ = out.Close()
		_ = os.Remove(outName)
	}()

	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		return "", err
	}
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	data, err := io.ReadAll(out)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// runFirstText tries each candidate in order, skipping commands that are not
// on PATH and continuing past commands that fail. It returns the stdout of
// the first command that succeeds, including an empty string, which is a
// valid clipboard value. If no candidate works it returns ErrUnavailable.
func runFirstText(cands []cmdSpec, stdin string) (string, error) {
	for _, cand := range cands {
		if _, err := lookPath(cand.name); err != nil {
			continue
		}
		out, err := runCmd(cand.name, cand.args, stdin)
		if err != nil {
			continue
		}
		return out, nil
	}
	return "", ErrUnavailable
}

// runFirstWrite feeds text to the first working write candidate and discards
// the command's stdout.
func runFirstWrite(cands []cmdSpec, text string) error {
	_, err := runFirstText(cands, text)
	return err
}
