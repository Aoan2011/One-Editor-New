package app

import (
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

func (a *App) handleMouse(mev *tcell.EventMouse) {
	mx, my := mev.Position()
	btn := mev.Buttons()
	if a.pendingApproval() != nil {
		return
	}
	if a.palette != nil {
		a.mousePalette(mx, my, btn)
		return
	}
	if a.input != nil {
		return
	}
	if btn&tcell.Button1 != 0 && len(a.pendingKeys) > 0 {
		a.clearPending()
	}
	// Tab drag release: drop on the group under the pointer.
	if a.dragTab != nil && btn&tcell.Button1 == 0 {
		a.finishTabDrag(mx, my)
		a.dragging = false
		return
	}
	if a.dragTab != nil && btn&tcell.Button1 != 0 {
		if abs(mx-a.dragStartX) > 1 || abs(my-a.dragStartY) > 1 {
			a.dragMoved = true
		}
		return
	}
	// Divider drag continues while the button is held.
	if a.dragSplit != nil {
		if btn&tcell.Button1 != 0 {
			a.dragDividerTo(a.dragSplit, mx, my)
			return
		}
		a.dragSplit = nil
	}
	if a.findBar != nil {
		if btn&tcell.Button1 != 0 && !a.geom.findRect.Contains(mx, my) {
			a.closeFindBar()
		} else {
			return
		}
	}
	if len(a.tabs) == 0 {
		a.mouseDashboard(mx, my, btn)
		return
	}
	t := a.ActiveTab()

	// Editor drag selection continues while button 1 is held.
	if btn&tcell.Button1 != 0 && a.dragging && t != nil {
		a.focus = focusEditor
		a.setCursorFromMouse(t, mx, my, true)
		return
	}
	if btn == tcell.ButtonNone {
		a.dragging = false
		return
	}
	if btn&tcell.WheelUp != 0 || btn&tcell.WheelDown != 0 {
		delta := -3
		if btn&tcell.WheelDown != 0 {
			delta = 3
		}
		if a.geom.sidebar.Contains(mx, my) && a.sidebarVisible {
			a.treeSel = clampInt(a.treeSel+delta/3, 0, max(0, len(a.tree)-1))
			return
		}
		if t != nil {
			a.scrollTab(t, delta)
		}
		return
	}
	if btn&tcell.Button1 == 0 {
		return
	}

	// Clicking outside the completion popup dismisses it first.
	if a.comp != nil && !a.geom.compRect.Contains(mx, my) {
		a.comp = nil
	}
	// Completion popup clicks win over the editor underneath.
	if a.comp != nil && a.geom.compRect.Contains(mx, my) {
		for i, r := range a.geom.completionRowRects {
			if r.Contains(mx, my) {
				idx := a.comp.Scroll + i
				if idx < len(a.comp.Items) {
					a.acceptCompletion(idx)
				}
				return
			}
		}
		return
	}

	// Split divider drag takes precedence over editor and chrome clicks.
	if btn&tcell.Button1 != 0 {
		a.syncGroup()
		if len(a.groups) > 1 {
			if d := a.dividerAt(mx, my); d != nil {
				a.dragSplit = d.node
				return
			}
		}
	}
	// Bufferline of the focused group (single-group layout keeps it on the
	// top row; split layouts draw one strip per group at the group's top).
	if my == a.geom.tabY {
		for i, r := range a.geom.tabRects {
			if !r.Contains(mx, my) {
				continue
			}
			a.mouseTabClick(i, r, mx)
			return
		}
	}
	// Tab strips of the other editor groups.
	if len(a.groups) > 1 {
		for gi, g := range a.groups {
			if my != g.Y || mx < g.X || mx >= g.X+g.W {
				continue
			}
			for i, r := range g.tabRects {
				if !r.Contains(mx, my) {
					continue
				}
				gidx := gi
				a.switchGroup(gidx)
				a.mouseTabClickIn(a.groups[a.activeGroup], i, r, mx)
				return
			}
			return
		}
	}

	// Explorer.
	if a.sidebarVisible && a.geom.sidebar.Contains(mx, my) {
		a.focus = focusExplorer
		for i, r := range a.geom.treeRowRects {
			if !r.Contains(mx, my) {
				continue
			}
			idx := a.treeScroll + i
			if idx >= len(a.tree) {
				return
			}
			dbl := idx == a.treeSel && a.now().Sub(a.lastClick) < 450*time.Millisecond &&
				mx == a.lastClickX && my == a.lastClickY
			a.treeSel = idx
			a.lastClick, a.lastClickX, a.lastClickY = a.now(), mx, my
			if a.tree[idx].Node.Dir {
				a.toggleTreeDir(idx)
			} else if dbl {
				a.activateTree(idx)
			}
			return
		}
		return
	}

	// Clicking inside another group's area focuses that group first.
	if len(a.groups) > 1 {
		a.syncGroup()
		if gi := a.groupIndexAt(mx, my); gi >= 0 {
			if gi != a.activeGroup {
				a.switchGroup(gi)
			}
			t = a.ActiveTab()
		}
	}
	// Editor text area.
	body := Rect{X: a.geom.editorX, Y: a.geom.bodyY, W: a.geom.editorW, H: a.geom.bodyH}
	if t != nil && body.Contains(mx, my) && mx >= a.geom.editorX+a.geom.gutterW {
		a.focus = focusEditor
		mods := mev.Modifiers()
		extend := mods&tcell.ModShift != 0
		if mods&tcell.ModAlt != 0 {
			// Alt+Click adds a cursor at the clicked position.
			line := a.editorLineAt(t, my-a.geom.editorY)
			col := t.Left + (mx - a.geom.editorX - a.geom.gutterW)
			line, col = t.Buf.Doc.ClampPos(line, col)
			t.Buf.AddCursorAt(core.Pos{Line: line, Col: col})
			return
		}
		if !extend {
			a.dragging = true
		}
		a.setCursorFromMouse(t, mx, my, extend)
	}
}

// mouseTabClick handles a press on a tab of the focused group.
func (a *App) mouseTabClick(i int, r Rect, mx int) {
	g := a.groups[a.activeGroup]
	a.mouseTabClickIn(g, i, r, mx)
}

// mouseTabClickIn handles a press on tab i of group g: the close cell closes
// the tab; anywhere else activates it and prepares a possible drag.
func (a *App) mouseTabClickIn(g *Group, i int, r Rect, mx int) {
	if g == nil || i < 0 || i >= len(g.Tabs) {
		return
	}
	active := i == g.Active
	if active && mx >= r.X+r.W-3 {
		a.closeActiveTab()
		a.dragTab = nil
		return
	}
	g.Active = i
	if g == a.groups[a.activeGroup] {
		a.active = i
		a.tabs = g.Tabs
	}
	a.focus = focusEditor
	a.hover = nil
	a.comp = nil
	a.clearPending()
	a.dragTab = g.Tabs[i]
	a.dragFrom = g
	a.dragStartX, a.dragStartY = mx, r.Y
	a.dragMoved = false
}

// finishTabDrag drops the dragged tab at (mx, my): reordering within a group,
// moving to another group (dropping between tab titles chooses the position;
// dropping over the editor appends), or cancelling outside any group.
func (a *App) finishTabDrag(mx, my int) {
	tab, from := a.dragTab, a.dragFrom
	moved := a.dragMoved
	a.dragTab, a.dragFrom, a.dragMoved = nil, nil, false
	if tab == nil || from == nil || !moved {
		return
	}
	a.syncGroup()
	gi := a.groupIndexAt(mx, my)
	if gi < 0 && len(a.groups) == 1 && my == a.geom.tabY {
		// Single-group layout draws its tab strip on the top row, above the
		// group rectangle.
		gi = a.activeGroup
	}
	if gi < 0 {
		return
	}
	dst := a.groups[gi]
	if dst == from {
		// Intra-group reorder based on tab centers.
		cur := indexOfTab(from.Tabs, tab)
		if cur < 0 {
			return
		}
		idx := len(from.Tabs) - 1
		for i, r := range from.tabRects {
			if mx < r.X+r.W/2 {
				idx = i
				break
			}
		}
		from.Tabs = append(from.Tabs[:cur], from.Tabs[cur+1:]...)
		if idx > cur {
			idx--
		}
		idx = min(max(idx, 0), len(from.Tabs))
		from.Tabs = append(from.Tabs, nil)
		copy(from.Tabs[idx+1:], from.Tabs[idx:])
		from.Tabs[idx] = tab
		from.Active = idx
		if dst == a.groups[a.activeGroup] {
			a.tabs = from.Tabs
			a.active = idx
		}
		return
	}
	// Cross-group drop: compute the insertion index from the destination
	// tab strip when the pointer is on the tab row, otherwise append.
	insertAt := len(dst.Tabs)
	if len(dst.tabRects) > 0 && my == dst.Y {
		insertAt = len(dst.Tabs)
		for i, r := range dst.tabRects {
			if mx < r.X+r.W/2 {
				insertAt = i
				break
			}
		}
	}
	// Moving a document already open in the destination keeps one view.
	if tab.Buf.Doc.Path != "" && !tab.placeholder {
		for i, dt := range dst.Tabs {
			if dt != tab && dt.Buf.Doc.Path == tab.Buf.Doc.Path {
				a.removeTabFromGroup(from, tab)
				dst.Active = i
				a.focusGroupAfterMove(dst)
				return
			}
		}
	}
	// Remove the tab from its source group.
	srcIdx := indexOfTab(from.Tabs, tab)
	if srcIdx < 0 {
		return
	}
	a.removeTabFromGroup(from, tab)
	if from != a.groups[a.activeGroup] {
		from.Active = min(from.Active, max(0, len(from.Tabs)-1))
	}
	// Replace an untouched destination placeholder when dropping at/after its
	// position; otherwise insert at insertAt.
	replaced := false
	if dst.Active >= 0 && dst.Active < len(dst.Tabs) {
		ph := dst.Tabs[dst.Active]
		if ph.placeholder && !ph.Buf.Doc.Dirty && insertAt >= dst.Active && insertAt <= len(dst.Tabs) {
			a.lspCloseTab(ph)
			dst.Tabs[dst.Active] = tab
			insertAt = dst.Active
			replaced = true
		}
	}
	if !replaced {
		insertAt = min(max(insertAt, 0), len(dst.Tabs))
		dst.Tabs = append(dst.Tabs, nil)
		copy(dst.Tabs[insertAt+1:], dst.Tabs[insertAt:])
		dst.Tabs[insertAt] = tab
		dst.Active = insertAt
	}
	// Drop an emptied source group and focus the destination.
	if len(from.Tabs) == 0 && len(a.groups) > 1 {
		for i, g := range a.groups {
			if g == from {
				a.groups = append(a.groups[:i], a.groups[i+1:]...)
				a.layout = a.removeLeaf(a.layout, from)
				break
			}
		}
	}
	a.focusGroupAfterMove(dst)
}

// focusGroupAfterMove makes dst the active group after a tab move.
func (a *App) focusGroupAfterMove(dst *Group) {
	for i, g := range a.groups {
		if g == dst {
			a.activeGroup = i
			break
		}
	}
	if a.activeGroup < 0 || a.activeGroup >= len(a.groups) {
		a.activeGroup = 0
	}
	g := a.groups[a.activeGroup]
	a.tabs = g.Tabs
	a.active = min(max(g.Active, 0), max(0, len(a.tabs)-1))
	a.focus = focusEditor
	a.comp = nil
	a.hover = nil
	if a.findBar != nil {
		a.closeFindBar()
	}
}

// editorLineAt maps a screen row offset inside the editor to the logical
// buffer line, skipping lines hidden by folds.
func (a *App) editorLineAt(t *Tab, rowOff int) int {
	if t == nil {
		return 0
	}
	if rowOff < 0 {
		rowOff = 0
	}
	vis := 0
	for li := t.Top; li < t.Buf.LineCount(); li++ {
		if t.Buf.IsHidden(li) {
			continue
		}
		if vis == rowOff {
			return li
		}
		vis++
	}
	return max(0, t.Buf.LineCount()-1)
}

func (a *App) scrollTab(t *Tab, delta int) {
	t.freeScroll = false
	a.ensureVisible(t, a.geom.editorH)
	top := t.Top + delta
	maxTop := max(0, t.Buf.LineCount()-1)
	if top > maxTop {
		top = maxTop
	}
	if top < 0 {
		top = 0
	}
	t.Top = top
	cur := t.Buf.Cursor
	if cur.Line < top {
		t.Buf.MoveTo(top, cur.Col, false)
	} else if cur.Line >= top+a.geom.editorH {
		t.Buf.MoveTo(top+a.geom.editorH-1, cur.Col, false)
	}
}

func (a *App) mousePalette(mx, my int, btn tcell.ButtonMask) {
	p := a.palette
	if btn&tcell.WheelUp != 0 {
		p.move(-1)
		return
	}
	if btn&tcell.WheelDown != 0 {
		p.move(1)
		return
	}
	if btn&tcell.Button1 == 0 {
		return
	}
	r := a.geom.paletteRect
	if !r.Contains(mx, my) {
		a.closePalette()
		return
	}
	row := my - (r.Y + 3)
	if row < 0 || my >= r.Y+r.H-1 {
		return
	}
	idx := p.Scroll + row
	if idx < 0 || idx >= len(p.Items) {
		return
	}
	p.Sel = idx
	run := p.Items[idx].Run
	a.closePalette()
	if run != nil {
		run()
	}
}

func (a *App) mouseDashboard(mx, my int, btn tcell.ButtonMask) {
	if btn&tcell.Button1 == 0 {
		return
	}
	for i, r := range a.geom.dashItemRects {
		if !r.Contains(mx, my) {
			continue
		}
		dbl := i == a.dashSel && a.now().Sub(a.lastClick) < 450*time.Millisecond &&
			mx == a.lastClickX && my == a.lastClickY
		a.dashSel = i
		first := a.lastClickX != mx || a.lastClickY != my
		a.lastClick, a.lastClickX, a.lastClickY = a.now(), mx, my
		if !first || dbl {
			items := a.dashItems()
			if i < len(items) && items[i].run != nil {
				items[i].run()
			}
		}
		return
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
