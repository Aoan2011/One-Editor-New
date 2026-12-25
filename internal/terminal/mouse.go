package terminal

import "github.com/gdamore/tcell/v3"

// MouseButton identifies a mouse button reported to a terminal program.
type MouseButton int

const (
	MouseLeft MouseButton = iota
	MouseMiddle
	MouseRight
	MouseNone
	MouseWheelUp
	MouseWheelDown
	MouseWheelLeft
	MouseWheelRight
)

// MouseAction identifies the phase of a mouse event.
type MouseAction int

const (
	MousePress MouseAction = iota
	MouseRelease
	MouseMove
)

// MouseTracking reports whether the running program enabled mouse reporting,
// together with the DEC tracking mode ("X10", "VT200", "DRAG", "ANY") and
// encoding ("DEFAULT", "SGR", "SGR_PIXELS").
func (v View) MouseTracking() (active bool, mode, encoding string) {
	dm := v.term.DecPrivateModes()
	mode, encoding = dm.MouseTrackingMode, dm.MouseEncoding
	active = mode != "" && mode != "NONE"
	return
}

// MouseTracking is the locked Session variant of View.MouseTracking.
func (s *Session) MouseTracking() (active bool, mode, encoding string) {
	s.View(func(v View) { active, mode, encoding = v.MouseTracking() })
	return
}

// SendMouse forwards a mouse event to the program when it enabled mouse
// tracking. col and row are 1-based cell coordinates inside the terminal
// grid; the emulator applies the active tracking mode's filtering and
// encoding (SGR 1006, legacy X10-style, ...) and writes the report to the
// backend. It reports whether a report was sent.
func (s *Session) SendMouse(col, row int, btn MouseButton, action MouseAction, mods tcell.ModMask) bool {
	if col < 1 {
		col = 1
	}
	if row < 1 {
		row = 1
	}
	active, _, _ := s.MouseTracking()
	if !active {
		return false
	}
	ev := mouseEventFor(col, row, btn, action, mods)
	s.mu.Lock()
	sent := s.emu.TriggerMouseEvent(ev)
	s.mu.Unlock()
	return sent
}
