package terminal

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/eugenioenko/xterm-go"
	"github.com/gdamore/tcell/v3"
)

func waitView(t *testing.T, s *Session, cond func(v View) bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ok := false
		s.View(func(v View) { ok = cond(v) })
		if ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for terminal state")
}

func rowText(v View, row int) string {
	line := v.Line(row)
	if line == nil {
		return ""
	}
	return strings.TrimRight(line.TranslateToString(true, 0, v.Cols()), " ")
}

func TestLoopbackSessionRenderingColorsAndAttributes(t *testing.T) {
	fb := NewLoopbackBackend()
	s := NewWithBackend(fb, 24, 4, 100, nil)
	defer s.Close()
	pal := DefaultPalette()
	fb.Emit("\x1b[31mred\x1b[0m \x1b[38;5;196mX\x1b[0m \x1b[38;2;1;2;3mY\x1b[0m\r\n\x1b[1;4mB\x1b[0m")
	waitView(t, s, func(v View) bool {
		return v.Line(0) != nil && strings.HasPrefix(strings.TrimRight(v.Line(0).TranslateToString(true, 0, v.Cols()), " "), "red")
	})
	s.View(func(v View) {
		if got := rowText(v, 0); got != "red X Y" {
			t.Fatalf("row 0 = %q", got)
		}
		cell := xterm.NewCellData()
		v.Line(0).LoadCell(0, cell)
		st := StyleFor(cell.AttributeData, pal)
		if st.GetForeground() != pal.Ansi[1] {
			t.Fatalf("SGR 31 fg = %v, want %v", st.GetForeground(), pal.Ansi[1])
		}
		v.Line(0).LoadCell(4, cell)
		st = StyleFor(cell.AttributeData, pal)
		want196 := IndexedColor(196, pal)
		if st.GetForeground() != want196 {
			t.Fatalf("256-color fg = %v, want %v", st.GetForeground(), want196)
		}
		v.Line(0).LoadCell(6, cell)
		st = StyleFor(cell.AttributeData, pal)
		if st.GetForeground() != tcell.NewRGBColor(1, 2, 3) {
			t.Fatalf("truecolor fg = %v", st.GetForeground())
		}
		v.Line(1).LoadCell(0, cell)
		st = StyleFor(cell.AttributeData, pal)
		if !st.HasBold() || !st.HasUnderline() {
			t.Fatalf("bold/underline not applied: %+v", st)
		}
		if cell.GetChars() != "B" || cell.GetWidth() != 1 {
			t.Fatalf("cell = %q width=%d", cell.GetChars(), cell.GetWidth())
		}
	})
	// Cursor position reports come back through OnData -> backend writes.
	fb.TakeInput()
	fb.Emit("\x1b[6n")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && fb.Input() == "" {
		time.Sleep(5 * time.Millisecond)
	}
	if in := fb.Input(); !strings.Contains(in, "\x1b[") || !strings.HasSuffix(in, "R") {
		t.Fatalf("cursor position report = %q", in)
	}
}

func TestLoopbackAltScreenScrollbackResizeAndTitle(t *testing.T) {
	fb := NewLoopbackBackend()
	s := NewWithBackend(fb, 20, 3, 50, nil)
	defer s.Close()
	fb.Emit("normal line\r\n\x1b]2;my-title\x07")
	waitView(t, s, func(v View) bool { return rowText(v, 0) == "normal line" })
	if s.Title() != "my-title" {
		t.Fatalf("title = %q", s.Title())
	}
	// Alternate screen: content is isolated, cursor hidden state respected.
	fb.Emit("\x1b[?1049h\x1b[H\x1b[?25lALT")
	waitView(t, s, func(v View) bool { return v.AltScreen() && rowText(v, 0) == "ALT" })
	s.View(func(v View) {
		if x, y, visible := v.Cursor(); x != 3 || y != 0 || visible {
			t.Fatalf("alt cursor = %d,%d visible=%v", x, y, visible)
		}
	})
	fb.Emit("\x1b[?1049l")
	waitView(t, s, func(v View) bool { return !v.AltScreen() && rowText(v, 0) == "normal line" })

	// Scrollback grows beyond the 3-row viewport.
	var b strings.Builder
	for i := 0; i < 20; i++ {
		b.WriteString("line-")
		b.WriteByte(byte('A' + i%26))
		b.WriteString("\r\n")
	}
	fb.Emit(b.String())
	waitView(t, s, func(v View) bool { return v.YBase() > 0 })
	s.View(func(v View) {
		if v.LineCount() <= v.Rows() {
			t.Fatalf("line count = %d, rows = %d", v.LineCount(), v.Rows())
		}
		if v.YDisp() != v.YBase() {
			t.Fatalf("should start at bottom: disp=%d base=%d", v.YDisp(), v.YBase())
		}
	})
	baseBefore := 0
	s.View(func(v View) { baseBefore = v.YBase() })
	s.ScrollLines(-3)
	if s.AtBottom() {
		t.Fatal("scrolling up should leave the bottom")
	}
	s.View(func(v View) {
		if v.YDisp() != baseBefore-3 {
			t.Fatalf("YDisp after scroll = %d, want %d", v.YDisp(), baseBefore-3)
		}
	})
	s.ScrollToTop()
	s.View(func(v View) {
		if v.YDisp() != 0 {
			t.Fatalf("YDisp at top = %d", v.YDisp())
		}
	})
	s.ScrollToBottom()
	if !s.AtBottom() {
		t.Fatal("ScrollToBottom should return to live view")
	}

	// Resize updates emulator and reports the new size to the backend.
	if err := s.Resize(40, 10); err != nil {
		t.Fatal(err)
	}
	if s.Cols() != 40 || s.Rows() != 10 {
		t.Fatalf("size = %dx%d", s.Cols(), s.Rows())
	}
	s.View(func(v View) {
		if v.Cols() != 40 || v.Rows() != 10 {
			t.Fatalf("view size = %dx%d", v.Cols(), v.Rows())
		}
	})
	if c, r, n := fb.LastSize(); c != 40 || r != 10 || n != 1 {
		t.Fatalf("backend resize = %d,%d x%d", c, r, n)
	}
	// Below-minimum sizes are clamped (2 columns, 1 row).
	if err := s.Resize(1, 0); err != nil {
		t.Fatal(err)
	}
	s.View(func(v View) {
		if v.Cols() != 2 || v.Rows() != 1 {
			t.Fatalf("clamped size = %dx%d", v.Cols(), v.Rows())
		}
	})
}

func TestLoopbackBracketedPasteInputAndExit(t *testing.T) {
	fb := NewLoopbackBackend()
	exited := make(chan error, 1)
	s := NewWithBackend(fb, 20, 4, 100, func(err error) { exited <- err })
	s.Paste("plain\ntext")
	if got := fb.TakeInput(); got != "plain\rtext" {
		t.Fatalf("non-bracketed paste = %q", got)
	}
	fb.Emit("\x1b[?2004h")
	waitView(t, s, func(v View) bool { return v.BracketedPaste() })
	s.Paste("a\nb\x1b[201~c")
	if got := fb.TakeInput(); got != "\x1b[200~a\nbc\x1b[201~" {
		t.Fatalf("bracketed paste = %q", got)
	}
	s.WriteInput("ls\r")
	if got := fb.TakeInput(); got != "ls\r" {
		t.Fatalf("WriteInput = %q", got)
	}
	// Closing kills the backend, ends the read loop and fires OnExit once.
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		t.Fatal("OnExit not called after Close")
	}
	if s.Alive() {
		t.Fatal("session should be not alive")
	}
	if !fb.Killed() {
		t.Fatal("backend Kill not called")
	}
	_ = s.Close() // idempotent
}

func TestEncodeKeySequences(t *testing.T) {
	ev := func(k tcell.Key, mods tcell.ModMask) *tcell.EventKey { return tcell.NewEventKey(k, "", mods) }
	rk := func(s string, mods tcell.ModMask) *tcell.EventKey { return tcell.NewEventKey(tcell.KeyRune, s, mods) }
	cases := []struct {
		name string
		ev   *tcell.EventKey
		app  bool
		want string
	}{
		{"rune", rk("a", 0), false, "a"},
		{"unicode", rk("中", 0), false, "中"},
		{"ctrl-c", rk("c", tcell.ModCtrl), false, "\x03"},
		{"ctrl-space", rk(" ", tcell.ModCtrl), false, "\x00"},
		{"ctrl-]", rk("]", tcell.ModCtrl), false, "\x1d"},
		{"alt-x", rk("x", tcell.ModAlt), false, "\x1bx"},
		{"ctrl-alt-x", rk("x", tcell.ModCtrl|tcell.ModAlt), false, "\x1b\x18"},
		{"up", ev(tcell.KeyUp, 0), false, "\x1b[A"},
		{"up-app", ev(tcell.KeyUp, 0), true, "\x1bOA"},
		{"shift-up", ev(tcell.KeyUp, tcell.ModShift), false, "\x1b[1;2A"},
		{"ctrl-right", ev(tcell.KeyRight, tcell.ModCtrl), false, "\x1b[1;5C"},
		{"alt-left", ev(tcell.KeyLeft, tcell.ModAlt), false, "\x1b\x1b[D"},
		{"home", ev(tcell.KeyHome, 0), false, "\x1b[H"},
		{"end-app", ev(tcell.KeyEnd, 0), true, "\x1bOF"},
		{"insert", ev(tcell.KeyInsert, 0), false, "\x1b[2~"},
		{"delete-ctrl", ev(tcell.KeyDelete, tcell.ModCtrl), false, "\x1b[3;5~"},
		{"pgup", ev(tcell.KeyPgUp, 0), false, "\x1b[5~"},
		{"pgdn-shift", ev(tcell.KeyPgDn, tcell.ModShift), false, "\x1b[6;2~"},
		{"enter", ev(tcell.KeyEnter, 0), false, "\r"},
		{"tab", ev(tcell.KeyTab, 0), false, "\t"},
		{"shift-tab", ev(tcell.KeyTab, tcell.ModShift), false, "\x1b[Z"},
		{"backtab", ev(tcell.KeyBacktab, 0), false, "\x1b[Z"},
		{"backspace", ev(tcell.KeyBackspace2, 0), false, "\x7f"},
		{"ctrl-backspace", ev(tcell.KeyBackspace, tcell.ModCtrl), false, "\x08"},
		{"alt-backspace", ev(tcell.KeyBackspace2, tcell.ModAlt), false, "\x1b\x7f"},
		{"escape", ev(tcell.KeyEscape, 0), false, "\x1b"},
		{"f1", ev(tcell.KeyF1, 0), false, "\x1bOP"},
		{"f5", ev(tcell.KeyF5, 0), false, "\x1b[15~"},
		{"f12-ctrl", ev(tcell.KeyF12, tcell.ModCtrl), false, "\x1b[24;5~"},
	}
	for _, tc := range cases {
		if got := string(EncodeKey(tc.ev, tc.app)); got != tc.want {
			t.Errorf("%s: EncodeKey = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestResolveShellAndSplitCommandLine(t *testing.T) {
	parts := SplitCommandLine(`bash -lc "echo hi" 'a b' x\ y ""`)
	want := []string{"bash", "-lc", "echo hi", "a b", "x y", ""}
	if len(parts) != len(want) {
		t.Fatalf("parts = %q", parts)
	}
	for i := range want {
		if parts[i] != want[i] {
			t.Fatalf("part %d = %q, want %q (all %q)", i, parts[i], want[i], parts)
		}
	}
	path, args := ResolveShell(`/bin/zsh -l`, []string{"-i"})
	if path != "/bin/zsh" || len(args) != 2 || args[0] != "-l" || args[1] != "-i" {
		t.Fatalf("ResolveShell = %q %q", path, args)
	}
	path, _ = ResolveShell("", nil)
	if path == "" {
		t.Fatal("default shell must not be empty")
	}
	// Windows paths keep their backslashes.
	win := SplitCommandLine(`C://Tools//bin//my-shell /c "echo hi"`)
	if len(win) != 3 || win[0] != `C://Tools//bin//my-shell` || win[2] != "echo hi" {
		t.Fatalf("windows path split = %q", win)
	}
	env := buildEnv([]string{"TERM=dumb", "FOO=bar", "COLORTERM=old"})
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "FOO=bar") || !strings.Contains(joined, "TERM=xterm-256color") || !strings.Contains(joined, "COLORTERM=truecolor") {
		t.Fatalf("env = %v", env)
	}
	if strings.Contains(joined, "TERM=dumb") || strings.Contains(joined, "COLORTERM=old") {
		t.Fatalf("old TERM/COLORTERM kept: %v", env)
	}
}

func TestRealPTYSessionRunsCommand(t *testing.T) {
	var shell string
	if runtime.GOOS == "windows" {
		shell = os.Getenv("ComSpec") + " /c echo pty-ok"
	} else {
		shell = `/bin/sh -c "echo pty-ok; exit"`
	}
	exited := make(chan error, 1)
	s, err := New(Options{Shell: shell, Cols: 60, Rows: 10, Scrollback: 100, OnExit: func(err error) { exited <- err }})
	if err != nil {
		t.Skipf("PTY unavailable in this environment: %v", err)
	}
	defer s.Close()
	waitView(t, s, func(v View) bool {
		for y := 0; y < v.Rows(); y++ {
			if strings.Contains(rowText(v, y), "pty-ok") {
				return true
			}
		}
		return false
	})
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("shell did not exit")
	}
	if s.Alive() {
		t.Fatal("session still alive after shell exit")
	}
}
