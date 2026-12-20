package app

import (
	"path/filepath"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// menuItem is one entry of a context menu.
type menuItem struct {
	Label string
	Hint  string
	Run   func()
}

// contextMenu is the right-click context menu overlay.
type contextMenu struct {
	Title     string
	Items     []menuItem
	Sel       int
	X, Y      int
	W, H      int
	menuIndex int // >=0 when opened from the menu strip (highlights that title)
}

// openContextMenu positions and shows a context menu near (mx, my).
func (a *App) openContextMenu(title string, items []menuItem, mx, my int) {
	if len(items) == 0 {
		return
	}
	w := 18
	for _, it := range items {
		w = max(w, ui.Width(it.Label)+ui.Width(it.Hint)+10)
	}
	screenW, screenH := a.w, a.h
	if screenW <= 0 {
		screenW = 80
	}
	if screenH <= 0 {
		screenH = 24
	}
	w = min(w, screenW-2)
	h := len(items) + 2
	x := clampInt(mx, 0, max(0, screenW-w))
	y := clampInt(my, 0, max(0, screenH-h))
	a.menu = &contextMenu{Title: title, Items: items, X: x, Y: y, W: w, H: h, menuIndex: -1}
	a.clearPending()
	a.comp = nil
	a.hover = nil
	a.linkHover = nil
	if a.palette != nil {
		a.closePalette()
	}
	if a.findBar != nil {
		a.closeFindBar()
	}
}

// openTabContextMenu opens the right-click menu for a tab in group gi.
func (a *App) openTabContextMenu(tab *Tab, gi int, mx, my int) {
	if tab == nil || gi < 0 || gi >= len(a.groups) {
		return
	}
	a.switchGroup(gi)
	g := a.groups[a.activeGroup]
	idx := indexOfTab(g.Tabs, tab)
	if idx < 0 || idx >= len(g.Tabs) {
		return
	}
	g.Active = idx
	a.active = idx
	a.tabs = g.Tabs
	a.syncGroup()
	a.focus = focusEditor

	items := []menuItem{
		{Label: "Split Right", Hint: "Ctrl+\\", Run: func() { a.splitActive(splitRight) }},
		{Label: "Split Down", Run: func() { a.splitActive(splitDown) }},
		{Label: "Close Split", Run: func() { a.closeSplit() }},
		{Label: "Open to the Side", Run: a.openToSide},
		{Label: "Move to Other Group", Run: a.moveTabToOtherGroup},
	}
	if tab.Pinned {
		items = append(items, menuItem{Label: "Unpin Tab", Run: a.togglePinTab})
	} else {
		items = append(items, menuItem{Label: "Pin Tab", Hint: "Ctrl+K Enter", Run: a.togglePinTab})
	}
	items = append(items,
		menuItem{Label: "Close Tab", Hint: "Ctrl+W", Run: a.closeActiveTab},
		menuItem{Label: "Close Others", Run: a.closeOtherTabs},
		menuItem{Label: "Close All Saved", Run: a.closeAllSavedTabs},
		menuItem{Label: "Move Tab Left", Hint: "Ctrl+K ←", Run: func() { a.moveTab(-1) }},
		menuItem{Label: "Move Tab Right", Hint: "Ctrl+K →", Run: func() { a.moveTab(1) }},
	)
	if tab.Buf.Doc.Path != "" {
		path := tab.Buf.Doc.Path
		items = append(items, menuItem{Label: "Copy Path", Run: func() {
			a.clipboard = path
			a.toast("Copied path", toastInfo)
		}})
	}
	a.openContextMenu(tabName(tab), items, mx, my)
}

// openEditorContextMenu opens the right-click menu for the editor area.
func (a *App) openEditorContextMenu(t *Tab, mx, my int) {
	if t == nil {
		return
	}
	items := []menuItem{
		{Label: "Cut", Hint: "Ctrl+X", Run: a.cutSelection},
		{Label: "Copy", Hint: "Ctrl+C", Run: a.copySelection},
		{Label: "Paste", Hint: "Ctrl+V", Run: a.pasteClipboard},
		{Label: "Select All", Hint: "Ctrl+A", Run: func() { a.runCommand("editor.selectAll") }},
		{Label: "Toggle Line Comment", Hint: "Ctrl+/", Run: func() { a.runCommand("editor.toggleComment") }},
		{Label: "Transform to Uppercase", Run: func() { a.runCommand("editor.toUpperCase") }},
		{Label: "Transform to Lowercase", Run: func() { a.runCommand("editor.toLowerCase") }},
		{Label: "Find…", Hint: "Ctrl+F", Run: func() { a.openFindBar(false) }},
		{Label: "Find and Replace…", Hint: "Ctrl+R", Run: func() { a.openFindBar(true) }},
		{Label: "Go to Line…", Hint: "Ctrl+G", Run: a.openGotoLine},
		{Label: "Go to Definition", Hint: "F12", Run: a.gotoDefinition},
		{Label: "Command Palette", Hint: "Ctrl+Shift+P", Run: a.openCommandPalette},
	}
	a.openContextMenu(filepath.Base(tabName(t)), items, mx, my)
}

// handleMenuKey processes keys while the context menu is open.
func (a *App) handleMenuKey(ev *tcell.EventKey) {
	m := a.menu
	if m == nil {
		return
	}
	switch ev.Key() {
	case tcell.KeyEscape:
		a.menu = nil
	case tcell.KeyUp:
		m.Sel = (m.Sel - 1 + len(m.Items)) % len(m.Items)
	case tcell.KeyDown:
		m.Sel = (m.Sel + 1) % len(m.Items)
	case tcell.KeyEnter:
		if m.Sel >= 0 && m.Sel < len(m.Items) {
			run := m.Items[m.Sel].Run
			a.menu = nil
			if run != nil {
				run()
			}
		}
	}
}

// mouseMenu handles mouse presses while the context menu is open.
func (a *App) mouseMenu(mx, my int, btn tcell.ButtonMask) {
	if btn&tcell.Button1 == 0 {
		return
	}
	m := a.menu
	if !a.geom.menuRect.Contains(mx, my) {
		a.menu = nil
		return
	}
	row := my - (m.Y + 1)
	if row < 0 || row >= len(m.Items) {
		return
	}
	run := m.Items[row].Run
	a.menu = nil
	if run != nil {
		run()
	}
}

// drawContextMenu paints the context menu overlay.
func (a *App) drawContextMenu(c *ui.Canvas) {
	m := a.menu
	if m == nil {
		return
	}
	th := a.th
	a.geom.menuRect = Rect{X: m.X, Y: m.Y, W: m.W, H: m.H}
	drawPopupBox(c, m.X, m.Y, m.W, m.H, m.Title, th)
	for i, it := range m.Items {
		row := m.Y + 1 + i
		base := th.PopupText
		hint := th.PopupMuted
		if i == m.Sel {
			c.Fill(m.X+1, row, m.W-2, 1, th.PopupSelected)
			base = th.PopupSelected
			hint = th.PopupSelectedMute
		}
		cx := m.X + 2
		cx = c.Put(cx, row, m.W-4, ui.Fit(it.Label, m.W-4), base)
		if it.Hint != "" && cx+ui.Width(it.Hint)+1 < m.X+m.W-1 {
			c.PutRight(row, m.X+m.W-2, it.Hint, hint)
		}
	}
}
