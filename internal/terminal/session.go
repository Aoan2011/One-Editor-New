package terminal

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	pty "github.com/aymanbagabas/go-pty"
	"github.com/eugenioenko/xterm-go"
	"github.com/gdamore/tcell/v3"
)

// Backend is the transport under a Session: a real PTY or an in-memory
// loopback used by tests.
type Backend interface {
	io.ReadWriteCloser
	Resize(cols, rows int) error
	Kill() error
}

// Options configures a terminal session.
type Options struct {
	Shell string   // shell command line (empty = platform default)
	Args  []string // extra arguments appended to the shell command
	// Command launches an executable directly (used by Apps): it is not split
	// as a command line and Args are passed verbatim, with no shell added.
	Command    string
	Cwd        string   // working directory (empty = process cwd)
	Env        []string // environment (nil = os.Environ plus terminal defaults)
	Cols, Rows int
	Scrollback int
	// ShellIntegration starts bash with an --rcfile that installs OSC 133
	// prompt marks (fish does this natively; other shells are unchanged).
	// Ignored when Args is non-empty.
	ShellIntegration bool
	// OnExit is called once when the backend read loop ends (nil-safe).
	OnExit func(error)
	// OnBell is called when the emulator processes BEL.
	OnBell func()
	// OnTitle is called when the program sets the window title (OSC 0/2).
	OnTitle func(string)
}

// Session is one PTY-backed terminal: an xterm-go emulator plus its process.
// All emulator access is guarded by mu; backend writes are serialised by
// writeMu so emulator replies (OnData) can be written while mu is held.
type Session struct {
	mu      sync.Mutex
	emu     *xterm.Terminal
	backend Backend

	writeMu sync.Mutex

	titleMu sync.Mutex
	title   string

	cols, rows int

	exited   atomic.Bool
	exitOnce sync.Once
	exitErr  error
	onExit   func(error)
	onBell   func()
	onTitle  func(string)

	closed atomic.Bool
	done   chan struct{}

	// OSC 133 shell integration prompt marks. Guarded by mu; the OSC handler
	// runs inside emu.Write while mu is held.
	osc133State  byte
	promptAbs    int // absolute line index of the last prompt start (A mark)
	promptActive bool
}

// New starts a shell under a new pseudo-terminal and returns the session.
func New(opts Options) (*Session, error) {
	if opts.Scrollback == 0 {
		opts.Scrollback = 1000
	}
	var shell string
	var args []string
	if opts.Command != "" {
		shell = opts.Command
		args = append([]string(nil), opts.Args...)
	} else {
		shell, args = ResolveShell(opts.Shell, opts.Args)
		if shell == "" {
			return nil, errors.New("terminal: no shell available")
		}
		if opts.ShellIntegration {
			shell, args = IntegrateShell(shell, args)
		}
	}
	cols, rows := clampSize(opts.Cols, opts.Rows)
	p, err := pty.New()
	if err != nil {
		return nil, err
	}
	cmd := p.Command(shell, args...)
	cmd.Dir = opts.Cwd
	cmd.Env = buildEnv(opts.Env)
	if err := cmd.Start(); err != nil {
		_ = p.Close()
		return nil, err
	}
	// Best-effort initial size; Resize is applied again once the view knows
	// the real panel geometry.
	_ = p.Resize(cols, rows)
	b := newPtyBackend(p, cmd)
	return newSession(b, cols, rows, opts), nil
}

// NewWithBackend starts a session over an arbitrary backend (tests, embedded
// streams). It does not spawn a process.
func NewWithBackend(b Backend, cols, rows, scrollback int, onExit func(error)) *Session {
	if scrollback < 0 {
		scrollback = 0
	}
	return newSession(b, cols, rows, Options{Scrollback: scrollback, OnExit: onExit})
}

func clampSize(cols, rows int) (int, int) {
	if cols < 2 {
		cols = 80
	}
	if rows < 1 {
		rows = 24
	}
	return cols, rows
}

func newSession(b Backend, cols, rows int, opts Options) *Session {
	cols, rows = clampSize(cols, rows)
	scrollback := opts.Scrollback
	if scrollback < 0 {
		scrollback = 0
	}
	emu := xterm.New(xterm.WithCols(cols), xterm.WithRows(rows), xterm.WithScrollback(scrollback))
	s := &Session{
		emu:       emu,
		backend:   b,
		cols:      cols,
		rows:      rows,
		promptAbs: -1,
		onExit:    opts.OnExit,
		onBell:    opts.OnBell,
		onTitle:   opts.OnTitle,
		done:      make(chan struct{}),
	}
	// OSC 133 shell integration marks: A prompt start, B prompt end, C
	// command start, D;exit command finished.
	emu.RegisterOscHandler(133, xterm.NewOscStringHandler(func(data string) bool {
		s.handleOSC133Locked(data)
		return true
	}))
	emu.OnData(func(data string) {
		// Terminal reply (e.g. cursor position report, device attributes).
		s.writeBackend([]byte(data))
	})
	emu.OnTitleChange(func(title string) {
		s.titleMu.Lock()
		s.title = title
		s.titleMu.Unlock()
		if s.onTitle != nil {
			s.onTitle(title)
		}
	})
	emu.OnBell(func() {
		if s.onBell != nil {
			s.onBell()
		}
	})
	go s.readLoop()
	return s
}

func (s *Session) readLoop() {
	buf := make([]byte, 32*1024)
	var readErr error
	for {
		n, err := s.backend.Read(buf)
		if n > 0 {
			s.feed(buf[:n])
		}
		if err != nil {
			readErr = err
			break
		}
	}
	s.finish(readErr)
}

func (s *Session) feed(p []byte) {
	s.mu.Lock()
	_, _ = s.emu.Write(p)
	s.mu.Unlock()
}

func (s *Session) finish(err error) {
	s.exitOnce.Do(func() {
		s.exitErr = err
		s.exited.Store(true)
		_ = s.backend.Close()
		close(s.done)
		if s.onExit != nil {
			s.onExit(err)
		}
	})
}

func (s *Session) writeBackend(data []byte) {
	if len(data) == 0 || s.closed.Load() {
		return
	}
	s.writeMu.Lock()
	_, _ = s.backend.Write(data)
	s.writeMu.Unlock()
}

// WriteInput sends raw bytes (keyboard input) to the program.
func (s *Session) WriteInput(data string) {
	s.writeBackend([]byte(data))
}

// Paste sends text to the program: wrapped in bracketed-paste markers when the
// program enabled that mode, otherwise newlines are converted to CR.
func (s *Session) Paste(text string) {
	if text == "" {
		return
	}
	bracketed := false
	s.View(func(v View) { bracketed = v.BracketedPaste() })
	if bracketed {
		s.WriteInput(BracketedPaste(text))
		return
	}
	s.WriteInput(NormalizePaste(text))
}

// EncodeKey encodes a tcell key event using the emulator's cursor-key mode.
func (s *Session) EncodeKey(ev *tcell.EventKey) []byte {
	appCursor := false
	s.View(func(v View) { appCursor = v.AppCursor() })
	return EncodeKey(ev, appCursor)
}

// handleOSC133Locked records an OSC 133 prompt mark. It is called by the
// emulator's OSC handler inside emu.Write, so the session mutex is held.
// The payload is "A", "B", "C" or "D;<exit>" (possibly with extra params).
func (s *Session) handleOSC133Locked(data string) {
	kind := data
	if i := strings.IndexByte(kind, ';'); i >= 0 {
		kind = kind[:i]
	}
	if kind == "" {
		return
	}
	switch kind[0] {
	case 'A':
		buf := s.emu.Buffer()
		s.promptAbs = buf.YBase + s.emu.CursorY()
		s.promptActive = true
		s.osc133State = 'A'
	case 'B':
		if s.osc133State == 'A' || s.osc133State == 'B' {
			s.osc133State = 'B'
		}
	case 'C':
		s.osc133State = 'C'
		s.promptActive = false
		s.promptAbs = -1
	case 'D':
		s.osc133State = 'D'
		s.promptActive = false
		s.promptAbs = -1
	}
}

// clearPromptForResize erases the current prompt (from its OSC 133 A mark to
// the cursor) before a resize so the shell's redraw does not leave the old
// prompt behind. Caller holds s.mu.
func (s *Session) clearPromptForResize() {
	if !s.promptActive || s.promptAbs < 0 {
		return
	}
	defer func() {
		s.promptActive = false
		s.promptAbs = -1
		s.osc133State = 0
	}()
	buf := s.emu.Buffer()
	curAbs := buf.YBase + s.emu.CursorY()
	if s.promptAbs < buf.YBase || s.promptAbs > curAbs {
		return
	}
	delta := curAbs - s.promptAbs
	if delta > s.rows-1 {
		return
	}
	seq := "\r\x1b[0J"
	if delta > 0 {
		seq = "\x1b[" + strconv.Itoa(delta) + "A\r\x1b[0J"
	}
	_, _ = s.emu.Write([]byte(seq))
}

// PromptActive reports whether shell integration reported a prompt waiting
// for input (between OSC 133 A and C) and it has not been cleared yet.
func (s *Session) PromptActive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.promptActive
}

// Resize resizes both the emulator and the backend. Sizes below the emulator
// minimum (2 columns, 1 row) are clamped. With shell integration active, the
// old prompt is cleared before resizing so the shell redraws it cleanly.
func (s *Session) Resize(cols, rows int) error {
	if cols < 2 {
		cols = 2
	}
	if rows < 1 {
		rows = 1
	}
	s.mu.Lock()
	if cols == s.cols && rows == s.rows {
		s.mu.Unlock()
		return nil
	}
	s.clearPromptForResize()
	s.cols, s.rows = cols, rows
	s.emu.Resize(cols, rows)
	s.mu.Unlock()
	s.writeMu.Lock()
	err := s.backend.Resize(cols, rows)
	s.writeMu.Unlock()
	return err
}

// Cols returns the emulator width in cells.
func (s *Session) Cols() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cols
}

// Rows returns the emulator height in cells.
func (s *Session) Rows() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rows
}

// View runs fn with locked access to the emulator state.
func (s *Session) View(fn func(v View)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(View{term: s.emu, buf: s.emu.Buffer()})
}

// ScrollLines scrolls the viewport by delta lines (negative = up).
func (s *Session) ScrollLines(delta int) {
	s.mu.Lock()
	s.emu.ScrollLines(delta)
	s.mu.Unlock()
}

// ScrollToBottom jumps the viewport back to the live output.
func (s *Session) ScrollToBottom() {
	s.mu.Lock()
	s.emu.ScrollToBottom()
	s.mu.Unlock()
}

// ScrollToLine scrolls the viewport so that line (0-based) is at the top.
func (s *Session) ScrollToLine(line int) {
	s.mu.Lock()
	s.emu.ScrollToLine(line)
	s.mu.Unlock()
}

// ScrollToTop scrolls to the oldest scrollback line.
func (s *Session) ScrollToTop() {
	s.mu.Lock()
	s.emu.ScrollToTop()
	s.mu.Unlock()
}

// AtBottom reports whether the viewport shows the live output.
func (s *Session) AtBottom() bool {
	at := true
	s.View(func(v View) { at = v.YDisp() >= v.YBase() })
	return at
}

// Title returns the last window title set via OSC 0/2.
func (s *Session) Title() string {
	s.titleMu.Lock()
	defer s.titleMu.Unlock()
	return s.title
}

// Alive reports whether the backend read loop is still running.
func (s *Session) Alive() bool { return !s.exited.Load() }

// Done is closed when the session has exited.
func (s *Session) Done() <-chan struct{} { return s.done }

// ExitErr returns the error that ended the read loop (nil while alive or on a
// clean EOF).
func (s *Session) ExitErr() error { return s.exitErr }

// Close terminates the session: the process is killed and the PTY closed. The
// read loop then finishes and OnExit fires. Close is idempotent.
func (s *Session) Close() error {
	if s.closed.Swap(true) {
		return nil
	}
	var err error
	if s.backend != nil {
		err = s.backend.Kill()
		_ = s.backend.Close()
	}
	return err
}

// View is a locked snapshot handle passed to Session.View callbacks. It
// exposes the emulator buffer for rendering and state queries; do not retain
// it after the callback returns.
type View struct {
	term *xterm.Terminal
	buf  *xterm.Buffer
}

// Cols returns the width in cells.
func (v View) Cols() int { return v.buf.Cols() }

// Rows returns the height in cells.
func (v View) Rows() int { return v.buf.Rows() }

// LineCount returns the total number of lines in the buffer (scrollback plus
// screen).
func (v View) LineCount() int { return v.buf.Lines.Length() }

// LineAt returns the buffer line at absolute index abs (0 = oldest scrollback
// line), or nil when out of range.
func (v View) LineAt(abs int) *xterm.BufferLine {
	if abs < 0 || abs >= v.buf.Lines.Length() {
		return nil
	}
	return v.buf.Lines.Get(abs)
}

// Line returns the line displayed at viewport row y (0 = top visible row).
func (v View) Line(y int) *xterm.BufferLine { return v.LineAt(v.buf.YDisp + y) }

// YDisp returns the absolute index of the top visible line.
func (v View) YDisp() int { return v.buf.YDisp }

// YBase returns the absolute index of the first live screen line (number of
// scrollback lines above the viewport when scrolled to the bottom).
func (v View) YBase() int { return v.buf.YBase }

// Cursor returns the cursor cell inside the viewport and whether it is
// visible (not hidden and the viewport is at the live bottom).
func (v View) Cursor() (x, y int, visible bool) {
	x, y = v.term.CursorX(), v.term.CursorY()
	visible = v.buf.YDisp >= v.buf.YBase && !v.term.IsCursorHidden()
	return
}

// AltScreen reports whether the alternate screen buffer is active.
func (v View) AltScreen() bool { return v.term.IsAltBufferActive() }

// AppCursor reports DECCKM application cursor key mode.
func (v View) AppCursor() bool { return v.term.DecPrivateModes().ApplicationCursorKeys }

// BracketedPaste reports whether the program enabled bracketed paste mode.
func (v View) BracketedPaste() bool { return v.term.DecPrivateModes().BracketedPasteMode }

// Modes returns the DEC private modes snapshot.
func (v View) Modes() xterm.DecPrivateModes { return v.term.DecPrivateModes() }

// LinkData returns the OSC 8 hyperlink data for a URL id stored in cell
// extended attributes, or nil.
func (v View) LinkData(id int) *xterm.OscLinkData {
	if id == 0 {
		return nil
	}
	return v.term.GetLinkData(id)
}

// --- pty backend ---

type ptyBackend struct {
	p   pty.Pty
	cmd *pty.Cmd

	readerDone chan struct{}
	readerOnce sync.Once
	closeOnce  sync.Once
	exited     chan struct{}
	mu         sync.Mutex
	exitErr    error
}

// newPtyBackend wraps a started PTY command. A waiter goroutine reaps the
// process; on Windows ConPTY the output pipe does not close by itself when
// the process exits, so after a short drain grace period the waiter closes
// the pseudo console to unblock Read.
func newPtyBackend(p pty.Pty, cmd *pty.Cmd) *ptyBackend {
	b := &ptyBackend{p: p, cmd: cmd, readerDone: make(chan struct{}), exited: make(chan struct{})}
	go func() {
		err := cmd.Wait()
		b.mu.Lock()
		b.exitErr = err
		b.mu.Unlock()
		close(b.exited)
		select {
		case <-b.readerDone:
		case <-time.After(150 * time.Millisecond):
		}
		_ = b.closePTY()
	}()
	return b
}

func (b *ptyBackend) Read(p []byte) (int, error) {
	n, err := b.p.Read(p)
	if err != nil {
		b.readerOnce.Do(func() { close(b.readerDone) })
	}
	return n, err
}
func (b *ptyBackend) Write(p []byte) (int, error) { return b.p.Write(p) }
func (b *ptyBackend) Resize(cols, rows int) error { return b.p.Resize(cols, rows) }

func (b *ptyBackend) closePTY() error {
	var err error
	b.closeOnce.Do(func() { err = b.p.Close() })
	return err
}

func (b *ptyBackend) Close() error { return b.closePTY() }

func (b *ptyBackend) Kill() error {
	if b.cmd == nil || b.cmd.Process == nil {
		return nil
	}
	// HUP the process group/tree first so shells can clean up jobs, then
	// force-kill after a short grace period (Unix) or taskkill /T /F (Windows).
	return terminateProcess(b.cmd.Process, b.exited)
}

// --- environment / shell resolution ---

// ResolveShell returns the program path and argument list for a session. An
// empty shell uses the platform default ($SHELL on Unix, %COMSPEC% or cmd.exe
// on Windows, pwsh when available on Windows is not assumed). A non-empty
// shell command line is split with quote support and extra args appended.
func ResolveShell(shell string, extra []string) (string, []string) {
	shell = strings.TrimSpace(shell)
	if shell == "" {
		if runtime.GOOS == "windows" {
			if c := os.Getenv("COMSPEC"); c != "" {
				return c, append([]string(nil), extra...)
			}
			if p, err := exec.LookPath("cmd.exe"); err == nil {
				return p, append([]string(nil), extra...)
			}
			return "cmd.exe", append([]string(nil), extra...)
		}
		if s := os.Getenv("SHELL"); s != "" {
			return s, append([]string(nil), extra...)
		}
		for _, cand := range []string{"/bin/bash", "/bin/zsh", "/bin/sh"} {
			if _, err := os.Stat(cand); err == nil {
				return cand, append([]string(nil), extra...)
			}
		}
		return "/bin/sh", append([]string(nil), extra...)
	}
	parts := SplitCommandLine(shell)
	if len(parts) == 0 {
		return "", nil
	}
	args := append(parts[1:], extra...)
	return parts[0], args
}

// SplitCommandLine splits a command line into words, honouring single and
// double quotes and backslash escapes outside single quotes.
func SplitCommandLine(s string) []string {
	var out []string
	var cur strings.Builder
	started := false
	inSingle, inDouble := false, false
	flush := func() {
		if started {
			out = append(out, cur.String())
			cur.Reset()
			started = false
		}
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case inSingle:
			if ch == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(ch)
			}
		case inDouble:
			if ch == '"' {
				inDouble = false
			} else if ch == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\') {
				i++
				cur.WriteByte(s[i])
			} else {
				cur.WriteByte(ch)
			}
		default:
			switch ch {
			case '\'':
				inSingle, started = true, true
			case '"':
				inDouble, started = true, true
			case '\\':
				// Only escape whitespace, quotes and another backslash; other
				// backslashes (Windows paths) stay literal.
				if i+1 < len(s) && (s[i+1] == ' ' || s[i+1] == '\t' || s[i+1] == '"' || s[i+1] == '\'' || s[i+1] == '\\') {
					i++
					cur.WriteByte(s[i])
				} else {
					cur.WriteByte('\\')
				}
				started = true
			case ' ', '\t', '\n', '\r':
				flush()
			default:
				cur.WriteByte(ch)
				started = true
			}
		}
	}
	flush()
	return out
}

// buildEnv returns the environment for a new terminal process: env (or
// os.Environ when nil) with TERM=xterm-256color and COLORTERM=truecolor
// ensured (existing values are replaced).
func buildEnv(env []string) []string {
	if env == nil {
		env = os.Environ()
	}
	out := make([]string, 0, len(env)+2)
	for _, kv := range env {
		if strings.HasPrefix(kv, "TERM=") || strings.HasPrefix(kv, "COLORTERM=") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "TERM=xterm-256color", "COLORTERM=truecolor")
	return out
}

// --- loopback backend (tests, embedded streams) ---

// LoopbackBackend is an in-memory Backend: Emit feeds program output to the
// emulator and Input returns everything the terminal wrote back.
type LoopbackBackend struct {
	mu       sync.Mutex
	ch       chan []byte
	buf      []byte
	written  bytes.Buffer
	closed   bool
	cols     int
	rows     int
	resizes  int
	killed   bool
	readDone chan struct{}
}

// NewLoopbackBackend creates a loopback backend. The session's read loop pulls
// output from Emit calls.
func NewLoopbackBackend() *LoopbackBackend {
	return &LoopbackBackend{ch: make(chan []byte, 256), readDone: make(chan struct{})}
}

// Emit queues program output to be parsed by the emulator.
func (b *LoopbackBackend) Emit(data string) {
	if data == "" {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	select {
	case b.ch <- []byte(data):
	default:
	}
}

// Input returns all bytes written by the terminal to the "program".
func (b *LoopbackBackend) Input() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.written.String()
}

// TakeInput returns and clears the recorded input.
func (b *LoopbackBackend) TakeInput() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.written.String()
	b.written.Reset()
	return s
}

// LastSize returns the last size passed to Resize and how many resizes ran.
func (b *LoopbackBackend) LastSize() (cols, rows, count int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.cols, b.rows, b.resizes
}

// Killed reports whether Kill was called.
func (b *LoopbackBackend) Killed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.killed
}

func (b *LoopbackBackend) Read(p []byte) (int, error) {
	b.mu.Lock()
	if len(b.buf) > 0 {
		n := copy(p, b.buf)
		b.buf = b.buf[n:]
		b.mu.Unlock()
		return n, nil
	}
	closed := b.closed
	ch := b.ch
	b.mu.Unlock()
	if closed {
		return 0, io.EOF
	}
	data, ok := <-ch
	if !ok {
		return 0, io.EOF
	}
	n := copy(p, data)
	if n < len(data) {
		b.mu.Lock()
		b.buf = append(b.buf, data[n:]...)
		b.mu.Unlock()
	}
	return n, nil
}

func (b *LoopbackBackend) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return 0, io.ErrClosedPipe
	}
	return b.written.Write(p)
}

func (b *LoopbackBackend) Resize(cols, rows int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cols, b.rows = cols, rows
	b.resizes++
	return nil
}

func (b *LoopbackBackend) Kill() error {
	b.mu.Lock()
	b.killed = true
	b.mu.Unlock()
	return nil
}

func (b *LoopbackBackend) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil
	}
	b.closed = true
	close(b.ch)
	return nil
}
