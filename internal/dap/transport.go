package dap

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ProcessConn adapts a spawned debug adapter's stdio pipes or an arbitrary
// socket/pipe ReadWriteCloser to the transport interface used by Client.
type ProcessConn struct {
	rwc       io.ReadWriteCloser
	cmd       *exec.Cmd
	closeOnce sync.Once
	doneOnce  sync.Once
	done      chan struct{}
}

// NewRWC wraps an arbitrary ReadWriteCloser (net.Pipe, net.Conn, pipe file).
func NewRWC(rwc io.ReadWriteCloser) *ProcessConn {
	return &ProcessConn{rwc: rwc, done: make(chan struct{})}
}

// Read implements io.Reader.
func (c *ProcessConn) Read(p []byte) (int, error) { return c.rwc.Read(p) }

// Write implements io.Writer.
func (c *ProcessConn) Write(p []byte) (int, error) { return c.rwc.Write(p) }

func (c *ProcessConn) markDone() {
	if c.done != nil {
		c.doneOnce.Do(func() { close(c.done) })
	}
}

// Close closes the transport and kills a spawned adapter process.
func (c *ProcessConn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		if c.cmd != nil && c.cmd.Process != nil {
			_ = c.cmd.Process.Kill()
		}
		if c.rwc != nil {
			err = c.rwc.Close()
		}
		c.markDone()
	})
	return err
}

// Done reports transport/process termination.
func (c *ProcessConn) Done() <-chan struct{} { return c.done }

type stdioRWC struct {
	r io.ReadCloser
	w io.WriteCloser
}

func (s *stdioRWC) Read(p []byte) (int, error)  { return s.r.Read(p) }
func (s *stdioRWC) Write(p []byte) (int, error) { return s.w.Write(p) }
func (s *stdioRWC) Close() error {
	_ = s.w.Close()
	return s.r.Close()
}

// StartProcess launches argv with stdio DAP framing. cwd and env are optional;
// stderr receives scanned lines (adapters such as dlv print listen addresses
// there).
func StartProcess(ctx context.Context, argv []string, cwd string, env map[string]string, stderr func(string)) (*ProcessConn, error) {
	if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
		return nil, fmt.Errorf("dap: empty adapter command")
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	if cwd != "" {
		cmd.Dir = cwd
	}
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), formatEnv(env)...)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, fmt.Errorf("dap: start adapter %s: %w", argv[0], err)
	}
	conn := &ProcessConn{
		rwc:  &stdioRWC{r: stdout, w: stdin},
		cmd:  cmd,
		done: make(chan struct{}),
	}
	go scanStderr(stderrPipe, stderr)
	go func() {
		_ = cmd.Wait()
		conn.markDone()
	}()
	return conn, nil
}

func formatEnv(env map[string]string) []string {
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}

func scanStderr(r io.ReadCloser, fn func(string)) {
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadString('\n')
		if line != "" && fn != nil {
			fn(strings.TrimRight(line, "\r\n"))
		}
		if err != nil {
			return
		}
	}
}

// ConnectNetwork dials an adapter listening on TCP/Unix socket network:address,
// retrying briefly until ctx expires because server adapters may need a moment
// to bind.
func ConnectNetwork(ctx context.Context, network, address string) (*ProcessConn, error) {
	var lastErr error
	for {
		conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
		if err == nil {
			return NewRWC(conn), nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("dap: dial %s %s: %w", network, address, lastErr)
		case <-time.After(40 * time.Millisecond):
		}
	}
}

// ConnectPipe dials a named pipe (Windows `\\.\pipe\name`) or Unix socket path.
func ConnectPipe(ctx context.Context, path string) (*ProcessConn, error) {
	if runtime.GOOS == "windows" {
		p := path
		if !strings.HasPrefix(p, `\\.\pipe\`) {
			p = `\\.\pipe\` + filepath.Base(p)
		}
		var lastErr error
		for {
			f, err := os.OpenFile(p, os.O_RDWR, 0)
			if err == nil {
				return NewRWC(f), nil
			}
			lastErr = err
			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("dap: open pipe %s: %w", p, lastErr)
			case <-time.After(40 * time.Millisecond):
			}
		}
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		return nil, fmt.Errorf("dap: connect pipe %s: %w", path, err)
	}
	return NewRWC(conn), nil
}
