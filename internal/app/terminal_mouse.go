package app

import (
	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/terminal"
)

// isSGRMouseEncoding reports whether the program's mouse encoding supports
// full SGR reports (1006 / pixel SGR). Legacy X10-style tracking stays local
// for selection and scrolling.
func isSGRMouseEncoding(enc string) bool {
	return enc == "SGR" || enc == "SGR_PIXELS"
}

// terminalTargetAt returns the terminal whose painted text viewport contains
// (mx,my): the panel terminal when visible, or the active tab of an editor
// group hosting a terminal.
func (a *App) terminalTargetAt(mx, my int) *termTab {
	if a.panelVisible && a.panelTabKind() == panelTerminal {
		if tt := a.activeTerm(); tt != nil && tt.sess != nil && tt.textCols > 0 && tt.textRows > 0 {
			if mx >= tt.textX && mx < tt.textX+tt.textCols && my >= tt.textY && my < tt.textY+tt.textRows {
				return tt
			}
		}
	}
	for _, g := range a.groups {
		if g == nil || g.Active < 0 || g.Active >= len(g.Tabs) {
			continue
		}
		t := g.Tabs[g.Active]
		if t == nil || t.Term == nil || t.Term.sess == nil {
			continue
		}
		tt := t.Term
		if tt.textCols > 0 && tt.textRows > 0 &&
			mx >= tt.textX && mx < tt.textX+tt.textCols && my >= tt.textY && my < tt.textY+tt.textRows {
			return tt
		}
	}
	return nil
}

// terminalMouseCell clamps a pointer position to a 1-based cell in tt's grid.
func terminalMouseCell(tt *termTab, mx, my int) (col, row int) {
	if tt == nil || tt.textCols < 1 || tt.textRows < 1 {
		return 1, 1
	}
	col = clampInt(mx-tt.textX+1, 1, tt.textCols)
	row = clampInt(my-tt.textY+1, 1, tt.textRows)
	return col, row
}

// terminalLinkModifier reports whether mods request a terminal link action
// (Ctrl, or Super when keyboard.modifierKey enables Super shortcuts).
func (a *App) terminalLinkModifier(mods tcell.ModMask) bool {
	if mods&tcell.ModCtrl != 0 {
		return true
	}
	return a.cfg.ModifierSuper() && mods&tcell.ModMeta != 0
}

// handleTerminalMouse implements terminal mouse reporting (SGR), terminal
// link hover/click and pointer-capture drags. It returns true when the event
// was consumed by the terminal program or a link; false lets the local
// selection/scroll code handle the event.
func (a *App) handleTerminalMouse(mx, my int, btn tcell.ButtonMask, mods tcell.ModMask) bool {
	// Active forwarded press: keep capturing drag/motion and release until
	// the button is released, even outside the terminal grid.
	if a.termMouseDown {
		tt := a.termMouseTab
		if tt == nil || tt.sess == nil || tt.closed {
			a.termMouseDown = false
			a.termMouseTab = nil
			return false
		}
		col, row := terminalMouseCell(tt, mx, my)
		if btn&(tcell.Button1|tcell.Button2|tcell.Button3) != 0 {
			tt.sess.SendMouse(col, row, a.termMouseBtn, terminal.MouseMove, mods)
			return true
		}
		tt.sess.SendMouse(col, row, a.termMouseBtn, terminal.MouseRelease, mods)
		a.termMouseDown = false
		a.termMouseTab = nil
		return true
	}
	tt := a.terminalTargetAt(mx, my)
	if tt == nil {
		if btn == tcell.ButtonNone {
			a.termLinkHover = nil
		}
		return false
	}
	linkMod := a.terminalLinkModifier(mods)
	active, _, enc := tt.sess.MouseTracking()
	sgr := active && isSGRMouseEncoding(enc)

	if btn == tcell.ButtonNone {
		// Hover: underline terminal links under Ctrl/Super.
		a.updateTerminalLinkHover(tt, mx, my, mods)
		if sgr && !linkMod {
			col, row := terminalMouseCell(tt, mx, my)
			if tt.sess.SendMouse(col, row, terminal.MouseNone, terminal.MouseMove, mods) {
				return true
			}
		}
		return false
	}

	// Wheel events: reported to the program when SGR tracking is active,
	// otherwise local scrolling handles them.
	if btn&(tcell.WheelUp|tcell.WheelDown|tcell.WheelLeft|tcell.WheelRight) != 0 {
		a.termLinkHover = nil
		if sgr {
			col, row := terminalMouseCell(tt, mx, my)
			var wheel terminal.MouseButton
			switch {
			case btn&tcell.WheelUp != 0:
				wheel = terminal.MouseWheelUp
			case btn&tcell.WheelDown != 0:
				wheel = terminal.MouseWheelDown
			case btn&tcell.WheelLeft != 0:
				wheel = terminal.MouseWheelLeft
			default:
				wheel = terminal.MouseWheelRight
			}
			if tt.sess.SendMouse(col, row, wheel, terminal.MousePress, mods) {
				return true
			}
		}
		return false
	}

	if btn&(tcell.Button1|tcell.Button2|tcell.Button3) == 0 {
		return false
	}
	// Ctrl/Super+click: activate a terminal link when one is under the cell,
	// otherwise stay local (selection), even while the program reports mouse
	// input.
	if linkMod {
		if a.activateTerminalLinkAt(tt, mx, my) {
			a.termLinkHover = nil
			return true
		}
		return false
	}
	if !sgr || tt.exited {
		return false
	}
	var button terminal.MouseButton
	switch {
	case btn&tcell.Button1 != 0:
		button = terminal.MouseLeft
	case btn&tcell.Button2 != 0:
		// tcell Button2 is the right/secondary button.
		button = terminal.MouseRight
	default:
		// tcell Button3 is the middle button.
		button = terminal.MouseMiddle
	}
	col, row := terminalMouseCell(tt, mx, my)
	if tt.sess.SendMouse(col, row, button, terminal.MousePress, mods) {
		a.termMouseDown = true
		a.termMouseTab = tt
		a.termMouseBtn = button
		if a.termSel != nil && a.termSel.tab == tt {
			a.termClearSelection()
		}
		return true
	}
	return false
}
