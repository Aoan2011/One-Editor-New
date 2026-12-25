package terminal

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/eugenioenko/xterm-go"
	"github.com/gdamore/tcell/v3"
)

func waitSession(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for session state")
}

func TestIntegrateShellBashOnly(t *testing.T) {
	for _, tc := range []struct {
		shell string
		args  []string
	}{
		{"/usr/bin/fish", nil},
		{"/bin/zsh", nil},
		{"/bin/bash", []string{"-l"}},
		{"bash", []string{"-c", "true"}},
	} {
		gotShell, gotArgs := IntegrateShell(tc.shell, tc.args)
		if gotShell != tc.shell || len(gotArgs) != len(tc.args) {
			t.Fatalf("IntegrateShell(%q, %q) = %q %q, want unchanged", tc.shell, tc.args, gotShell, gotArgs)
		}
		for i := range gotArgs {
			if gotArgs[i] != tc.args[i] {
				t.Fatalf("IntegrateShell(%q, %q) args[%d] = %q, want %q", tc.shell, tc.args, i, gotArgs[i], tc.args[i])
			}
		}
	}
	for _, shell := range []string{"/usr/bin/bash", "bash", "C:\\Program Files\\Git\\bin\\bash.exe"} {
		gotShell, args := IntegrateShell(shell, nil)
		if gotShell != shell || len(args) != 3 || args[0] != "--rcfile" || args[2] != "-i" {
			t.Fatalf("IntegrateShell(%q) = %q %q, want --rcfile <script> -i", shell, gotShell, args)
		}
		data, err := os.ReadFile(args[1])
		if err != nil {
			t.Fatalf("read rcfile: %v", err)
		}
		if string(data) != BashIntegrationScript {
			t.Fatalf("rcfile content mismatch")
		}
		for _, want := range []string{". \"$HOME/.bashrc\"", "133;A", "133;B", "133;C", `__oen_osc133 "D;${__oen_status}"`, "PROMPT_COMMAND"} {
			if !strings.Contains(BashIntegrationScript, want) {
				t.Errorf("bash integration script missing %q", want)
			}
		}
	}
}

func newLoopSession(t *testing.T, cols, rows int) (*Session, *LoopbackBackend) {
	t.Helper()
	fb := NewLoopbackBackend()
	s := NewWithBackend(fb, cols, rows, 100, nil)
	t.Cleanup(func() { _ = s.Close() })
	return s, fb
}

func TestOSC133PromptClearedOnResize(t *testing.T) {
	s, fb := newLoopSession(t, 30, 8)
	fb.Emit("\x1b]133;A\x07user@host$ ")
	waitSession(t, func() bool { return s.PromptActive() })
	// B marks prompt end; the prompt is still waiting for input.
	fb.Emit("\x1b]133;B\x07")
	// Give the read loop time to consume B before resizing.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		has := false
		s.View(func(v View) {
			for y := 0; y < v.Rows(); y++ {
				if strings.Contains(v.Line(y).TranslateToString(true, 0, v.Cols()), "user@host$") {
					has = true
				}
			}
		})
		if has {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := s.Resize(40, 8); err != nil {
		t.Fatal(err)
	}
	if s.PromptActive() {
		t.Fatal("prompt should be cleared and inactive after resize")
	}
	s.View(func(v View) {
		for y := 0; y < v.Rows(); y++ {
			if line := v.Line(y).TranslateToString(true, 0, v.Cols()); strings.Contains(line, "user@host$") {
				t.Fatalf("resize left old prompt on row %d: %q", y, line)
			}
		}
	})
	// The shell redraws a prompt after SIGWINCH; the new prompt stays live.
	fb.Emit("\x1b]133;A\x07user@host$ ")
	waitSession(t, func() bool { return s.PromptActive() })

	// Output of a running command is not cleared by resize.
	fb.Emit("\x1b]133;C\x07ls\r\nkeep-output\r\n\x1b]133;D;0\x07")
	waitSession(t, func() bool { return !s.PromptActive() })
	if err := s.Resize(44, 8); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	found := false
	s.View(func(v View) {
		for y := 0; y < v.Rows(); y++ {
			if strings.Contains(v.Line(y).TranslateToString(true, 0, v.Cols()), "keep-output") {
				found = true
			}
		}
	})
	if !found {
		t.Fatal("resize cleared command output after OSC 133 D")
	}
}

func TestSendMouseSGRAndLegacy(t *testing.T) {
	s, fb := newLoopSession(t, 40, 10)
	if active, _, _ := s.MouseTracking(); active {
		t.Fatal("mouse tracking should start disabled")
	}
	if s.SendMouse(5, 2, MouseLeft, MousePress, 0) {
		t.Fatal("SendMouse must be ignored while tracking is off")
	}
	fb.Emit("\x1b[?1006h\x1b[?1000h")
	waitSession(t, func() bool {
		active, mode, enc := s.MouseTracking()
		return active && mode == "VT200" && enc == "SGR"
	})
	fb.TakeInput()
	if !s.SendMouse(5, 2, MouseLeft, MousePress, 0) {
		t.Fatal("left press was not sent")
	}
	if !s.SendMouse(5, 2, MouseLeft, MouseRelease, 0) {
		t.Fatal("left release was not sent")
	}
	if !s.SendMouse(3, 4, MouseRight, MousePress, tcell.ModCtrl|tcell.ModShift) {
		t.Fatal("modified right press was not sent")
	}
	if !s.SendMouse(1, 1, MouseWheelUp, MousePress, 0) || !s.SendMouse(1, 1, MouseWheelDown, MousePress, 0) {
		t.Fatal("wheel events were not sent")
	}
	// VT200 ignores motion.
	if s.SendMouse(6, 2, MouseLeft, MouseMove, 0) {
		t.Fatal("VT200 must drop motion events")
	}
	want := "\x1b[<0;5;2M\x1b[<0;5;2m\x1b[<22;3;4M\x1b[<64;1;1M\x1b[<65;1;1M"
	if got := fb.Input(); got != want {
		t.Fatalf("SGR reports = %q, want %q", got, want)
	}
	// Drag tracking (1002) accepts motion reports with the held button.
	fb.Emit("\x1b[?1002h")
	waitSession(t, func() bool { _, mode, _ := s.MouseTracking(); return mode == "DRAG" })
	fb.TakeInput()
	if !s.SendMouse(7, 3, MouseLeft, MouseMove, 0) {
		t.Fatal("DRAG mode should forward motion with a button")
	}
	if got := fb.Input(); got != "\x1b[<32;7;3M" {
		t.Fatalf("motion report = %q", got)
	}
	// Legacy encoding: CSI M + button/col/row bytes.
	fb.Emit("\x1b[?1006l")
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if _, _, enc := s.MouseTracking(); enc == "DEFAULT" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	fb.TakeInput()
	if !s.SendMouse(5, 2, MouseLeft, MousePress, tcell.ModShift) {
		t.Fatal("legacy press was not sent")
	}
	if got := fb.Input(); got != "\x1b[M\x24\x25\x22" {
		t.Fatalf("legacy report = %q, want ESC[M 0x24 0x25 0x22", got)
	}
	// Turning tracking off stops reports.
	fb.Emit("\x1b[?1000l")
	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if active, _, _ := s.MouseTracking(); !active {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if s.SendMouse(5, 2, MouseLeft, MousePress, 0) {
		t.Fatal("SendMouse should stop after tracking is disabled")
	}
}

func TestOSC8LinksVisibleInCells(t *testing.T) {
	s, fb := newLoopSession(t, 30, 4)
	fb.Emit("\x1b]8;id=doc;https://example.com/page\x07label\x1b]8;;\x07 plain")
	waitSession(t, func() bool {
		found := false
		s.View(func(v View) {
			line := v.Line(0)
			if line == nil {
				return
			}
			scratch := xterm.NewCellData()
			line.LoadCell(0, scratch)
			if scratch.Extended != nil && scratch.Extended.URLID() != 0 {
				if ld := v.LinkData(scratch.Extended.URLID()); ld != nil && ld.URI == "https://example.com/page" {
					found = true
				}
			}
		})
		return found
	})
}
