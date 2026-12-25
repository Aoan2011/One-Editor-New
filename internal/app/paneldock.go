package app

import (
	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/terminal"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// panelWidthFor returns the panel width in columns for a right-docked panel
// inside an editor area of availW columns.
func (a *App) panelWidthFor(availW int) int {
	if availW < 24 {
		availW = 24
	}
	maxW := max(24, availW-20)
	w := availW / 2
	if a.panelWidth > 0 {
		w = a.panelWidth
	}
	return clampInt(w, 24, maxW)
}

// setPanelDock docks the panel to "right" or "bottom" and persists the choice
// to state.json (which takes precedence over panel.position on startup).
func (a *App) setPanelDock(pos string) {
	if pos != "right" {
		pos = "bottom"
	}
	if a.panelDock == pos {
		return
	}
	a.panelDock = pos
	a.panelFullscreen = false
	a.saveState()
	a.toast("Panel docked "+pos, toastInfo)
}

func (a *App) dockPanelRight()  { a.setPanelDock("right") }
func (a *App) dockPanelBottom() { a.setPanelDock("bottom") }

// togglePanelDock switches between bottom and right docking.
func (a *App) togglePanelDock() {
	if a.panelDock == "right" {
		a.setPanelDock("bottom")
	} else {
		a.setPanelDock("right")
	}
}

// panelOrderForSave returns the effective panel tab order for state.json:
// the visible order plus any persisted plugin ids currently unknown (kept
// until that plugin loads).
func (a *App) panelOrderForSave() []string {
	defs := a.panelTabDefs()
	out := make([]string, 0, len(defs)+len(a.panelOrder))
	seen := map[string]bool{}
	for _, d := range defs {
		if !seen[d.ID] {
			seen[d.ID] = true
			out = append(out, d.ID)
		}
	}
	for _, id := range a.panelOrder {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// panelOrderWith returns the effective order with the tab at idx moved by
// delta positions (no wrap).
func (a *App) panelOrderWith(idx, delta int) ([]string, int, bool) {
	defs := a.panelTabDefs()
	n := len(defs)
	if n < 2 || idx < 0 || idx >= n {
		return nil, idx, false
	}
	j := idx + delta
	if j < 0 || j >= n {
		return nil, idx, false
	}
	order := a.panelOrderForSave()
	// Move within the prefix that covers the visible defs; plugin ids beyond
	// the visible list stay appended.
	aID, bID := defs[idx].ID, defs[j].ID
	posA, posB := -1, -1
	for k, id := range order {
		if id == aID && posA < 0 {
			posA = k
		}
		if id == bID && posB < 0 {
			posB = k
		}
	}
	if posA < 0 || posB < 0 {
		return nil, idx, false
	}
	order[posA], order[posB] = order[posB], order[posA]
	return order, j, true
}

// movePanelTabAt moves the panel tab at display index idx by delta positions,
// persists the order and keeps the moved tab active when it was active.
func (a *App) movePanelTabAt(idx, delta int) bool {
	order, newIdx, ok := a.panelOrderWith(idx, delta)
	if !ok {
		return false
	}
	wasActive := a.panelTab == idx
	a.panelOrder = order
	if wasActive {
		a.panelTab = newIdx
	} else if a.panelTab > idx && a.panelTab <= newIdx {
		a.panelTab--
	} else if a.panelTab < idx && a.panelTab >= newIdx {
		a.panelTab++
	}
	a.saveState()
	return true
}

// movePanelTab moves the active panel tab left (-1) or right (+1).
func (a *App) movePanelTab(delta int) {
	idx, _ := a.panelTabIndex()
	if !a.movePanelTabAt(idx, delta) {
		a.toast("Panel tab cannot move further", toastInfo)
	}
}

// openPanelTabContextMenu shows the right-click menu for a panel tab.
func (a *App) openPanelTabContextMenu(idx, mx, my int) {
	defs := a.panelTabDefs()
	if idx < 0 || idx >= len(defs) {
		return
	}
	def := defs[idx]
	items := []menuItem{
		{Label: "Move Tab Left", Run: func() { a.movePanelTabAt(idx, -1) }},
		{Label: "Move Tab Right", Run: func() { a.movePanelTabAt(idx, 1) }},
		{Separator: true},
		{Label: "Dock Panel Right", Radio: true, Checked: a.panelDock == "right", Run: a.dockPanelRight},
		{Label: "Dock Panel Bottom", Radio: true, Checked: a.panelDock == "bottom", Run: a.dockPanelBottom},
		{Separator: true},
		{Label: "Show Panel", Run: func() { a.panelVisible = true; a.selectPanelTab(idx) }},
	}
	if def.Kind == panelTerminal {
		items = append(items, menuItem{Label: "New Terminal", Run: func() { a.showPanelTab(panelTerminal); a.newTerminalTab(true) }})
		items = append(items, menuItem{Label: "Close All Terminals", Run: a.closeAllTerminals})
	}
	if def.Kind == panelOutput {
		items = append(items, menuItem{Label: "Clear Output Channel", Run: func() { a.selectPanelTab(idx); a.clearActiveOutputChannel() }})
	}
	a.openContextMenu("Panel: "+a.panelTabTitle(def, len(a.problemEntries())), items, mx, my)
}

// applyRestoredPanel restores the panel tab selected before quitting when
// panel.restoreVisibility is enabled. A restored Terminal tab starts a shell
// when none exists, without moving focus from the editor.
func (a *App) applyRestoredPanel() {
	id := a.restorePanelTab
	if id == "" {
		return
	}
	a.restorePanelTab = ""
	if idx := a.panelIndexForID(id); idx >= 0 {
		a.panelTab = idx
	} else if idx := a.panelIndexForKind(panelProblems); idx >= 0 {
		a.panelTab = idx
	}
	if id == panelIDTerminal && len(a.termTabs) == 0 && a.panelVisible {
		a.newTerminalTab(false)
	}
	a.focus = focusEditor
}

// forwardTerminalMouseClick forwards a press to the program when it enabled
// mouse tracking. It reports true when the event was consumed by the program
// (so local selection does not start). The full pointer handling lives in
// terminal_links.go; this cheap wrapper handles the press cell.
func (a *App) forwardTerminalMouseClick(mx, my int, btn tcell.ButtonMask, mods tcell.ModMask) bool {
	tab := a.activeTerm()
	if tab == nil || tab.sess == nil || tab.exited {
		return false
	}
	active, _, _ := tab.sess.MouseTracking()
	if !active {
		return false
	}
	if mx < a.geom.termTextX || my < a.geom.termTextY || a.geom.termCols < 1 || a.geom.termRows < 1 {
		return false
	}
	col := clampInt(mx-a.geom.termTextX, 0, a.geom.termCols-1) + 1
	row := clampInt(my-a.geom.termTextY, 0, a.geom.termRows-1) + 1
	var button terminal.MouseButton
	switch {
	case btn&tcell.Button1 != 0:
		button = terminal.MouseLeft
	case btn&tcell.Button2 != 0:
		button = terminal.MouseMiddle
	case btn&tcell.Button3 != 0:
		button = terminal.MouseRight
	default:
		return false
	}
	return tab.sess.SendMouse(col, row, button, terminal.MousePress, mods)
}

// panelTabAtPoint returns the panel tab index under (mx,my), or -1.
func (a *App) panelTabAtPoint(mx, my int) int {
	if !a.panelVisible {
		return -1
	}
	for i, r := range a.geom.panelTabRects {
		if r.Contains(mx, my) {
			return i
		}
	}
	return -1
}

var _ = ui.Width
