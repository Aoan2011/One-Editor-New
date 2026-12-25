package terminal

import (
	"os"
	"time"

	"github.com/eugenioenko/xterm-go"
	"github.com/gdamore/tcell/v3"
)

// mouseEventFor converts the terminal package's mouse types into the
// xterm-go core event consumed by Terminal.TriggerMouseEvent.
func mouseEventFor(col, row int, btn MouseButton, action MouseAction, mods tcell.ModMask) xterm.CoreMouseEvent {
	ev := xterm.CoreMouseEvent{
		Col:    col,
		Row:    row,
		X:      col,
		Y:      row,
		Ctrl:   mods&tcell.ModCtrl != 0,
		Alt:    mods&(tcell.ModAlt|tcell.ModMeta) != 0,
		Shift:  mods&tcell.ModShift != 0,
		Button: xterm.MouseButtonLeft,
		Action: xterm.MouseActionDown,
	}
	switch btn {
	case MouseLeft:
		ev.Button = xterm.MouseButtonLeft
	case MouseMiddle:
		ev.Button = xterm.MouseButtonMiddle
	case MouseRight:
		ev.Button = xterm.MouseButtonRight
	case MouseNone:
		ev.Button = xterm.MouseButtonNone
	case MouseWheelUp:
		ev.Button = xterm.MouseButtonWheel
		// Wheel up is reported as button 64 (MouseActionUp contributes 0).
		ev.Action = xterm.MouseActionUp
	case MouseWheelDown:
		ev.Button = xterm.MouseButtonWheel
		// Wheel down is reported as button 65.
		ev.Action = xterm.MouseActionDown
	case MouseWheelLeft:
		ev.Button = xterm.MouseButtonWheel
		// Wheel left is reported as button 66.
		ev.Action = xterm.MouseActionLeft
	case MouseWheelRight:
		ev.Button = xterm.MouseButtonWheel
		// Wheel right is reported as button 67.
		ev.Action = xterm.MouseActionRight
	}
	wheel := btn == MouseWheelUp || btn == MouseWheelDown || btn == MouseWheelLeft || btn == MouseWheelRight
	if !wheel {
		switch action {
		case MouseRelease:
			ev.Action = xterm.MouseActionUp
		case MouseMove:
			ev.Action = xterm.MouseActionMove
		default:
			ev.Action = xterm.MouseActionDown
		}
	}
	return ev
}

// terminateProcess asks the process group (or process tree on Windows) to
// terminate gracefully, then forces it after a short grace period. exited is
// closed by the waiter goroutine once the process has been reaped.
func terminateProcess(p *os.Process, exited <-chan struct{}) error {
	if p == nil {
		return nil
	}
	return terminateProcessPlatform(p, exited)
}

// waitExited reports whether the process exited within d.
func waitExited(exited <-chan struct{}, d time.Duration) bool {
	if exited == nil {
		return false
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-exited:
		return true
	case <-t.C:
		return false
	}
}
