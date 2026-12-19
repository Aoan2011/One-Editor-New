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

	// Bufferline.
	if my == a.geom.tabY {
		for i, r := range a.geom.tabRects {
			if !r.Contains(mx, my) {
				continue
			}
			if i == a.active && mx >= r.X+r.W-3 {
				a.closeActiveTab()
				return
			}
			if i != a.active && i < len(a.tabs) {
				a.active = i
				a.focus = focusEditor
				a.hover = nil
				a.comp = nil
			}
			return
		}
		return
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
