package app

import (
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// menuItem is one entry of a context menu. Separator entries render a rule
// and are skipped by keyboard navigation; Checked/Radio render a leading mark;
// Submenu makes the entry open a nested menu on Right or click.
type menuItem struct {
	Label     string
	Hint      string
	Run       func()
	Separator bool
	Disabled  bool
	Checked   bool
	Radio     bool
	Submenu   []menuItem
}

// selectable reports whether the item can receive the selection cursor.
func (it menuItem) selectable() bool { return !it.Separator && !it.Disabled }

// hasSubmenu reports whether the entry opens a nested menu.
func (it menuItem) hasSubmenu() bool { return len(it.Submenu) > 0 }

// contextMenu is the right-click / drop-down menu overlay. Submenus are kept
// as a linked chain (Sub is the open child of this menu, Parent points back),
// so the root in App.menu owns the whole tree.
type contextMenu struct {
	Title     string
	Items     []menuItem
	Sel       int
	X, Y      int
	W, H      int
	menuIndex int // >=0 when opened from the menu strip (highlights that title)

	Sub       *contextMenu
	Parent    *contextMenu
	ParentIdx int
}

// menuMetrics returns the popup width and height for items.
func menuMetrics(items []menuItem) (w, h int) {
	w = 18
	h = len(items) + 2
	for _, it := range items {
		if it.Separator {
			continue
		}
		rowW := ui.Width(it.Label) + ui.Width(it.Hint) + 10
		if it.Checked || it.Radio {
			rowW += 2
		}
		if it.hasSubmenu() {
			rowW += 2
		}
		if rowW > w {
			w = rowW
		}
	}
	// Leave room for the border and a submenu arrow on entries with children.
	for _, it := range items {
		if it.hasSubmenu() && ui.Width(it.Label)+8 > w {
			w = ui.Width(it.Label) + 8
		}
	}
	return w, h
}

// firstSelectable returns the first selectable item index starting at start
// moving in dir (+1/-1), or -1 when none exists.
func menuFirstSelectable(items []menuItem, start, dir int) int {
	if len(items) == 0 {
		return -1
	}
	i := start
	for n := 0; n < len(items); n++ {
		if i >= 0 && i < len(items) && items[i].selectable() {
			return i
		}
		i += dir
		if i < 0 {
			i = len(items) - 1
		} else if i >= len(items) {
			i = 0
		}
	}
	return -1
}

// moveMenuSel moves the selection within m by one entry, skipping separators
// and disabled entries, wrapping around.
func moveMenuSel(m *contextMenu, delta int) {
	if m == nil || len(m.Items) == 0 {
		return
	}
	dir := 1
	if delta < 0 {
		dir = -1
	}
	cur := menuFirstSelectable(m.Items, m.Sel, dir)
	if cur < 0 {
		return
	}
	next := cur
	for n := 0; n < len(m.Items); n++ {
		next += dir
		if next < 0 {
			next = len(m.Items) - 1
		} else if next >= len(m.Items) {
			next = 0
		}
		if m.Items[next].selectable() {
			break
		}
	}
	m.Sel = next
	m.Sub = nil // moving in a parent closes its submenu
}

// openContextMenu positions and shows a context menu near (mx, my).
func (a *App) openContextMenu(title string, items []menuItem, mx, my int) {
	if len(items) == 0 {
		return
	}
	w, h := menuMetrics(items)
	screenW, screenH := a.w, a.h
	if screenW <= 0 {
		screenW = 80
	}
	if screenH <= 0 {
		screenH = 24
	}
	w = min(w, screenW-2)
	x := clampInt(mx, 0, max(0, screenW-w))
	y := clampInt(my, 0, max(0, screenH-h))
	m := &contextMenu{Title: title, Items: items, X: x, Y: y, W: w, H: h, menuIndex: -1}
	m.Sel = menuFirstSelectable(items, 0, 1)
	a.menu = m
	a.clearPending()
	a.form = nil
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

// openSubmenu opens the nested menu of item idx in parent (or reports false
// when the item has none / is not selectable).
func (a *App) openSubmenu(parent *contextMenu, idx int) bool {
	if parent == nil || idx < 0 || idx >= len(parent.Items) {
		return false
	}
	it := parent.Items[idx]
	if !it.selectable() || !it.hasSubmenu() {
		return false
	}
	parent.Sel = idx
	if parent.Sub != nil {
		parent.Sub = nil
	}
	screenW, screenH := a.w, a.h
	if screenW <= 0 {
		screenW = 80
	}
	if screenH <= 0 {
		screenH = 24
	}
	w, h := menuMetrics(it.Submenu)
	w = min(max(w, 14), screenW-2)
	rowY := parent.Y + 1 + idx
	x := parent.X + parent.W - 1
	if x+w > screenW {
		x = parent.X - w + 1
	}
	if x < 0 {
		x = 0
	}
	y := clampInt(rowY, 0, max(0, screenH-h))
	sub := &contextMenu{
		Title:     "",
		Items:     it.Submenu,
		X:         x,
		Y:         y,
		W:         w,
		H:         h,
		menuIndex: -1,
		Parent:    parent,
		ParentIdx: idx,
	}
	sub.Sel = menuFirstSelectable(sub.Items, 0, 1)
	parent.Sub = sub
	return true
}

// activeMenu returns the deepest open menu (the one owning the keyboard).
func (a *App) activeMenu() *contextMenu {
	m := a.menu
	if m == nil {
		return nil
	}
	for m.Sub != nil {
		m = m.Sub
	}
	return m
}

// menuRunItem activates item idx of menu m. Submenu entries open their child,
// leaf entries close the whole menu tree and run the callback.
func (a *App) menuRunItem(m *contextMenu, idx int) {
	if m == nil || idx < 0 || idx >= len(m.Items) {
		return
	}
	it := m.Items[idx]
	if !it.selectable() {
		return
	}
	if it.hasSubmenu() {
		a.openSubmenu(m, idx)
		return
	}
	run := it.Run
	a.menu = nil
	if run != nil {
		run()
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
		{Separator: true},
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
		menuItem{Separator: true},
		menuItem{Label: "Move Tab Left", Hint: "Ctrl+K ←", Run: func() { a.moveTab(-1) }},
		menuItem{Label: "Move Tab Right", Hint: "Ctrl+K →", Run: func() { a.moveTab(1) }},
	)
	if tab.Buf != nil && tab.Buf.Doc.Path != "" {
		path := tab.Buf.Doc.Path
		items = append(items, menuItem{Label: "Copy Path", Run: func() {
			a.clipboard = path
			a.toast("Copied path", toastInfo)
		}})
	}
	if tab.Term != nil {
		items = append(items,
			menuItem{Label: "Rename Terminal…", Run: a.renameTerminalPrompt},
			menuItem{Label: "Move Terminal to Panel", Run: a.moveTerminalToPanel},
			menuItem{Label: "Kill Terminal", Hint: "Ctrl+W", Run: a.closeTerminalCommand},
		)
	}
	a.openContextMenu(tabName(tab), items, mx, my)
}

// openEditorContextMenu opens the right-click menu for the editor area.
func (a *App) openEditorContextMenu(t *Tab, mx, my int) {
	if t == nil {
		return
	}
	cmd := func(id string) func() { return func() { a.runCommand(id) } }
	items := []menuItem{
		{Label: "Cut", Hint: "Ctrl+X", Run: a.cutSelection},
		{Label: "Copy", Hint: "Ctrl+C", Run: a.copySelection},
		{Label: "Paste", Hint: "Ctrl+V", Run: a.pasteClipboard},
		{Label: "Select All", Hint: "Ctrl+A", Run: cmd("editor.selectAll")},
		{Separator: true},
		{Label: "Go to Definition", Hint: "F12", Run: cmd("editor.goToDefinition")},
		{Label: "Find All References", Hint: "Ctrl+Shift+R", Run: cmd("editor.findReferences")},
		{Label: "Rename Symbol…", Hint: "F2", Run: cmd("editor.rename")},
		{Label: "Show Code Actions…", Hint: "Ctrl+.", Run: cmd("editor.codeActions")},
		{Label: "Organize Imports", Run: cmd("editor.organizeImports")},
		{Label: "Fix All", Run: cmd("editor.fixAll")},
		{Separator: true},
		{Label: "Debug", Submenu: []menuItem{
			{Label: "Start Debugging", Hint: "F5", Run: cmd("debug.startOrContinue")},
			{Label: "Stop Debugging", Hint: "Shift+F5", Run: cmd("debug.stop")},
			{Separator: true},
			{Label: "Step Over", Hint: "F10", Run: cmd("debug.stepOver")},
			{Label: "Step Into", Hint: "F11", Run: cmd("debug.stepIn")},
			{Label: "Step Out", Hint: "Shift+F11", Run: cmd("debug.stepOut")},
			{Label: "Pause", Run: cmd("debug.pause")},
			{Separator: true},
			{Label: "Configure launch.json…", Run: cmd("debug.configure")},
			{Label: "Show Run and Debug", Hint: "Ctrl+Shift+D", Run: cmd("sidebar.run")},
		}},
		{Separator: true},
		{Label: "Format", Submenu: []menuItem{
			{Label: "Format Document", Hint: "Shift+Alt+F", Run: cmd("editor.formatDocument")},
			{Label: "Format Selection", Run: cmd("editor.formatSelection")},
			{Label: "Format with External Formatter", Run: cmd("editor.formatExternal")},
		}},
		{Label: "Toggle Line Comment", Hint: "Ctrl+/", Run: cmd("editor.toggleComment")},
		{Label: "Transform", Submenu: []menuItem{
			{Label: "Transform to Uppercase", Run: cmd("editor.toUpperCase")},
			{Label: "Transform to Lowercase", Run: cmd("editor.toLowerCase")},
			{Separator: true},
			{Label: "Sort Lines Ascending", Run: cmd("editor.sortLinesAsc")},
			{Label: "Unique Lines", Run: cmd("editor.uniqueLines")},
			{Label: "Trim Trailing Whitespace", Run: cmd("editor.trimTrailingWhitespace")},
		}},
		{Separator: true},
		{Label: "Find…", Hint: "Ctrl+F", Run: func() { a.openFindBar(false) }},
		{Label: "Find and Replace…", Hint: "Ctrl+R", Run: func() { a.openFindBar(true) }},
		{Label: "Go to Line…", Hint: "Ctrl+G", Run: a.openGotoLine},
		{Label: "Command Palette", Hint: "Ctrl+Shift+P", Run: a.openCommandPalette},
	}
	if tabIsMarkdown(t) {
		preview := a.previewContextItems(t)
		if t.Preview {
			// Preview is read-only: disable source-editing commands.
			for i := range items {
				switch items[i].Label {
				case "Cut", "Paste", "Toggle Line Comment", "Format":
					items[i].Disabled = true
				}
			}
		}
		items = append(preview, append([]menuItem{{Separator: true}}, items...)...)
	}
	a.openContextMenu(filepath.Base(tabName(t)), items, mx, my)
}

// openHoverMenu shows the context menu of an open hover popup.
func (a *App) openHoverMenu(mx, my int) {
	h := a.hover
	if h == nil {
		return
	}
	text := strings.Join(h.Lines, "\n")
	items := []menuItem{
		{Label: "Copy Hover Text", Run: func() {
			a.setClipboard(text)
			a.toast("Copied hover text", toastInfo)
		}},
		{Label: "Close Hover", Hint: "Esc", Run: func() {
			a.hover = nil
			a.mouseHover = nil
			a.hoverSeq++
		}},
	}
	a.openContextMenu("Hover", items, mx, my)
}

// handleMenuKey processes keys while the context menu is open. Up/Down move
// within the deepest menu, Right opens a submenu, Left closes the current
// submenu, Enter activates and Escape closes one level.
func (a *App) handleMenuKey(ev *tcell.EventKey) {
	root := a.menu
	if root == nil {
		return
	}
	m := a.activeMenu()
	switch ev.Key() {
	case tcell.KeyEscape:
		if m.Parent != nil {
			m.Parent.Sub = nil
		} else {
			a.menu = nil
		}
	case tcell.KeyUp:
		moveMenuSel(m, -1)
	case tcell.KeyDown:
		moveMenuSel(m, 1)
	case tcell.KeyRight:
		if m.Sel >= 0 && m.Sel < len(m.Items) && m.Items[m.Sel].hasSubmenu() {
			a.openSubmenu(m, m.Sel)
		}
	case tcell.KeyLeft:
		if m.Parent != nil {
			m.Parent.Sub = nil
		}
	case tcell.KeyEnter:
		a.menuRunItem(m, m.Sel)
	}
}

// menuAtPoint finds the deepest menu containing (mx, my) and the item row
// under it (row -1 means border/padding).
func (a *App) menuAtPoint(mx, my int) (m *contextMenu, row int) {
	for cur := a.menu; cur != nil; cur = cur.Sub {
		if mx >= cur.X && mx < cur.X+cur.W && my >= cur.Y && my < cur.Y+cur.H {
			m = cur
			row = my - (cur.Y + 1)
			if row < 0 || row >= len(cur.Items) {
				row = -1
			}
		}
	}
	return m, row
}

// mouseMenu handles mouse presses while the context menu is open.
func (a *App) mouseMenu(mx, my int, btn tcell.ButtonMask) {
	if btn&tcell.Button1 == 0 {
		return
	}
	m, row := a.menuAtPoint(mx, my)
	if m == nil {
		a.menu = nil
		return
	}
	if row < 0 {
		return
	}
	// Clicking an ancestor of an open submenu closes that child.
	for cur := a.activeMenu(); cur != m && cur != nil; cur = cur.Parent {
		if cur.Parent == m {
			m.Sub = nil
		}
	}
	if !m.Items[row].selectable() {
		return
	}
	m.Sel = row
	// A click on a submenu parent opens the submenu; a leaf runs at once.
	a.menuRunItem(m, row)
}

// drawMenuItems paints items of m starting at its first interior row and
// records the geometry used by mouse hit testing.
func (a *App) drawMenuTree(c *ui.Canvas, m *contextMenu) {
	if m == nil {
		return
	}
	th := a.th
	drawPopupBox(c, m.X, m.Y, m.W, m.H, m.Title, th)
	marked := false
	for _, it := range m.Items {
		if !it.Separator && (it.Checked || it.Radio) {
			marked = true
			break
		}
	}
	for i, it := range m.Items {
		row := m.Y + 1 + i
		if it.Separator {
			for x := m.X + 2; x < m.X+m.W-2; x++ {
				c.Set(x, row, "─", th.PopupDivider)
			}
			continue
		}
		base := th.PopupText
		hint := th.PopupMuted
		selected := i == m.Sel
		if selected {
			c.Fill(m.X+1, row, m.W-2, 1, th.PopupSelected)
			base = th.PopupSelected
			hint = th.PopupSelectedMute
		}
		if it.Disabled {
			base = hint
		}
		cx := m.X + 2
		if marked {
			if it.Checked {
				mark := "✓"
				if it.Radio {
					mark = "●"
				}
				c.Set(cx, row, mark, base)
			}
			cx += 2
		}
		arrow := 0
		if it.hasSubmenu() {
			arrow = 2
		}
		hintW := 0
		if it.Hint != "" {
			right := m.X + m.W - 2 - arrow
			if cx+ui.Width(it.Label)+ui.Width(it.Hint)+3 <= right {
				c.PutRight(row, right, it.Hint, hint)
				hintW = ui.Width(it.Hint) + 2
			}
		}
		if it.hasSubmenu() {
			c.Set(m.X+m.W-2, row, "▸", hint)
		}
		labelW := max(0, m.X+m.W-2-arrow-(cx)-hintW)
		c.Put(cx, row, labelW, ui.Fit(it.Label, labelW), base)
	}
	if m.Sub != nil {
		a.drawMenuTree(c, m.Sub)
	}
}

// drawContextMenu paints the context menu overlay (including open submenus).
func (a *App) drawContextMenu(c *ui.Canvas) {
	m := a.menu
	if m == nil {
		return
	}
	a.geom.menuRect = Rect{X: m.X, Y: m.Y, W: m.W, H: m.H}
	a.drawMenuTree(c, m)
}
