package app

import (
	"strings"

	"github.com/gdamore/tcell/v3"
)

func (a *App) mergeStepFocus(t *Tab, dir int) bool {
	m := t.Merge
	if m == nil || m.view == mergeViewText {
		return false
	}
	order := []int{0, 1, 2}
	if m.view == mergeViewThree {
		order = []int{0, 2, 1}
	}
	idx := -1
	for i, f := range order {
		if f == m.focus {
			idx = i
			break
		}
	}
	if idx < 0 {
		m.focus = order[0]
		return true
	}
	ni := idx + dir
	if ni < 0 || ni >= len(order) {
		return false
	}
	m.focus = order[ni]
	return true
}

func (a *App) handleMergeKey(ev *tcell.EventKey, t *Tab) {
	m := t.Merge
	if m == nil {
		return
	}
	if m.view == mergeViewText {
		switch ev.Key() {
		case tcell.KeyUp:
			m.textTop = max(0, m.textTop-1)
		case tcell.KeyDown:
			m.textTop++
		case tcell.KeyPgUp:
			m.textTop = max(0, m.textTop-max(1, a.geom.editorH-1))
		case tcell.KeyPgDn:
			m.textTop += max(1, a.geom.editorH-1)
		case tcell.KeyHome:
			m.textTop = 0
		}
		return
	}
	if m.focus != 2 {
		// Source panes are read-only projections.
		switch ev.Key() {
		case tcell.KeyUp:
			m.cur = max(0, m.cur-1)
		case tcell.KeyDown:
			m.cur = min(len(m.blocks)-1, m.cur+1)
		case tcell.KeyPgUp:
			m.srcTop = max(0, m.srcTop-8)
		case tcell.KeyPgDn:
			m.srcTop += 8
		case tcell.KeyRune:
			if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
				return
			}
			switch ev.Str() {
			case " ":
				side := 0
				if m.focus == 1 {
					side = 1
				}
				a.mergeToggleSide(t, m, m.cur, side)
			case "j":
				m.cur = min(len(m.blocks)-1, m.cur+1)
			case "k":
				m.cur = max(0, m.cur-1)
			}
		case tcell.KeyEnter:
			side := 0
			if m.focus == 1 {
				side = 1
			}
			a.mergeToggleSide(t, m, m.cur, side)
		}
		return
	}
	// Results pane: editable buffer.
	b := m.resultBuf
	if b == nil {
		return
	}
	extend := ev.Modifiers()&tcell.ModShift != 0
	switch ev.Key() {
	case tcell.KeyUp:
		b.MoveVertical(-1, extend)
		a.mergeCursorMoved(m)
		return
	case tcell.KeyDown:
		b.MoveVertical(1, extend)
		a.mergeCursorMoved(m)
		return
	case tcell.KeyPgUp:
		b.MoveVertical(-max(1, a.geom.editorH-2), extend)
		a.mergeCursorMoved(m)
		return
	case tcell.KeyPgDn:
		b.MoveVertical(max(1, a.geom.editorH-2), extend)
		a.mergeCursorMoved(m)
		return
	case tcell.KeyLeft:
		b.MoveLeft(extend)
		a.mergeCursorMoved(m)
		return
	case tcell.KeyRight:
		b.MoveRight(extend)
		a.mergeCursorMoved(m)
		return
	case tcell.KeyHome:
		b.MoveToLineStart(extend)
		a.mergeCursorMoved(m)
		return
	case tcell.KeyEnd:
		b.MoveToLineEnd(extend)
		a.mergeCursorMoved(m)
		return
	case tcell.KeyEscape:
		b.ClearSelection()
		return
	}
	// Editing keys: snapshot first so one Undo reverses the edit.
	var mutate func()
	switch ev.Key() {
	case tcell.KeyRune:
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return
		}
		runes := []rune(ev.Str())
		if len(runes) == 0 {
			return
		}
		mutate = func() {
			if len(runes) == 1 {
				b.InsertSmart(runes[0])
			} else {
				b.InsertText(string(runes))
			}
		}
	case tcell.KeyEnter:
		mutate = func() { b.InsertNewline() }
	case tcell.KeyTab:
		mutate = func() { b.InsertTab() }
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		mutate = func() { b.BackspaceSmart() }
	case tcell.KeyDelete:
		mutate = func() { b.Delete() }
	}
	if mutate == nil {
		return
	}
	a.mergePush(t, m)
	mutate()
	a.flushMergeResultEdits(t, m)
	a.mergeCursorMoved(m)
}

func (a *App) mergeCursorMoved(m *mergeState) {
	if m == nil || m.resultBuf == nil {
		return
	}
	if bi := m.blockAtResultLine(m.resultBuf.Cursor.Line); bi >= 0 {
		m.cur = bi
	}
	m.resTop = m.resultBuf.Cursor.Line
	// The draw clamps resTop to keep the cursor visible.
}

func (a *App) mergeHitActivate(t *Tab, m *mergeState, h mergeHit) {
	switch h.action {
	case "viewBtn":
		a.openMergeViewMenu(t, m, h.rect.X, h.rect.Y+1)
	case "resetBtn":
		a.mergeReset(t)
	case "finishBtn":
		a.mergeFinish(t)
	case "moreBtn":
		a.openMergeMoreMenu(t, m, h.rect.X, h.rect.Y+1)
	case "prev":
		a.mergePrevConflict(t)
	case "next":
		a.mergeNextConflict(t)
	case "markResolved":
		a.mergeMarkResolved(t, m)
	case "acceptCurrent":
		if h.block >= 0 {
			m.cur = h.block
		}
		a.mergeAcceptSide(t, m, h.block, 1)
	case "acceptIncoming":
		if h.block >= 0 {
			m.cur = h.block
		}
		a.mergeAcceptSide(t, m, h.block, 0)
	case "toggleSide":
		a.mergeToggleSide(t, m, h.block, h.side)
	case "acceptAll":
		a.mergeAcceptAll(t, m, h.side)
	}
}

func (a *App) openMergeViewMenu(t *Tab, m *mergeState, x, y int) {
	item := func(label, view string) menuItem {
		return menuItem{Label: label, Radio: true, Checked: m.view == view, Run: func() { a.mergeSetView(t, m, view) }}
	}
	items := []menuItem{
		item("Text", mergeViewText),
		item("Two Column", mergeViewTwo),
		item("Three Column", mergeViewThree),
	}
	a.openContextMenu("View", items, x, y)
}

func (a *App) openMergeMoreMenu(t *Tab, m *mergeState, x, y int) {
	posItems := func() []menuItem {
		pos := func(label, val string) menuItem {
			return menuItem{Label: label, Radio: true, Checked: a.cfg.Editor.MergeToolbarPosition == val, Run: func() { a.setEnumSetting("mergeToolbarPosition", val) }}
		}
		return []menuItem{
			pos("Top Left", "top-left"),
			pos("Top Right", "top-right"),
			pos("Bottom Left", "bottom-left"),
			pos("Bottom Right", "bottom-right"),
		}
	}
	items := []menuItem{
		{Label: "Undo", Hint: "Ctrl+Z", Run: func() { a.mergeUndoAction(t) }},
		{Label: "Mark Resolved", Run: func() { a.mergeMarkResolved(t, m) }},
		{Label: "Accept Both (Incoming first)", Run: a.mergeAcceptBothCmd},
		{Label: "Swap Order", Run: func() { a.mergeSwapOrder(t, m) }},
		{Label: "Keep Neither", Run: func() { a.mergeKeepNeither(t, m) }},
		{Label: "Reset", Run: func() { a.mergeReset(t) }},
		{Separator: true},
		{Label: "View", Submenu: []menuItem{
			{Label: "Text", Radio: true, Checked: m.view == mergeViewText, Run: func() { a.mergeSetView(t, m, mergeViewText) }},
			{Label: "Two Column", Radio: true, Checked: m.view == mergeViewTwo, Run: func() { a.mergeSetView(t, m, mergeViewTwo) }},
			{Label: "Three Column", Radio: true, Checked: m.view == mergeViewThree, Run: func() { a.mergeSetView(t, m, mergeViewThree) }},
		}},
		{Label: "Toolbar Position", Submenu: posItems()},
		{Separator: true},
		{Label: "Complete Merge", Run: func() { a.mergeFinish(t) }},
	}
	a.openContextMenu("Merge", items, x, y)
}

// handleMergeMouse handles clicks in the merge editor.
func (a *App) handleMergeMouse(t *Tab, mx, my int, btn tcell.ButtonMask) bool {
	m := t.Merge
	if m == nil || btn&tcell.Button1 == 0 {
		return false
	}
	// Recorded clickable controls/buttons take priority.
	for _, h := range m.hits {
		if h.rect.Contains(mx, my) {
			a.mergeHitActivate(t, m, h)
			return true
		}
	}
	// Source pane clicks: select conflict, or toggle the gutter checkbox.
	for side := 0; side < 2; side++ {
		r := m.srcRects[side]
		if r.W <= 0 || !r.Contains(mx, my) {
			continue
		}
		lineIdx := m.srcTop + (my - r.Y)
		if lineIdx < 0 || lineIdx >= len(m.srcOwners[side]) {
			return true
		}
		owner := m.srcOwners[side][lineIdx]
		m.focus = side
		if owner >= 0 {
			m.cur = owner
			if mx < r.X+m.srcGutterW+1 {
				a.mergeToggleSide(t, m, owner, side)
				return true
			}
		}
		return true
	}
	// Results pane click places the cursor.
	if rr := m.resRect; rr.W > 0 && rr.Contains(mx, my) {
		m.focus = 2
		line := clampInt(m.resTop+(my-rr.Y), 0, max(0, len(m.previewLines)-1))
		textX := rr.X + m.resGutterW
		lineText := ""
		if line < len(m.previewLines) {
			lineText = m.previewLines[line]
		}
		col := 0
		if mx > textX {
			want := mx - textX
			runes := []rune(lineText)
			acc := 0
			for i, r := range runes {
				rw := 1
				if r == '\t' {
					rw = 4 - acc%4
				} else {
					rw = max(1, len([]rune(string(r))))
				}
				if acc+rw > want {
					break
				}
				acc += rw
				col = i + 1
			}
		}
		m.resultBuf.MoveTo(line, col, false)
		if bi := m.blockAtResultLine(line); bi >= 0 {
			m.cur = bi
		}
		return true
	}
	if m.view == mergeViewText && m.textRect.W > 0 && m.textRect.Contains(mx, my) {
		return true
	}
	return false
}

// undoCommand / redoCommand route to the merge editor when active.
func (a *App) undoCommand() {
	t := a.ActiveTab()
	if t == nil || a.focus != focusEditor {
		return
	}
	t.freeScroll = false
	if t.Merge != nil {
		a.mergeUndoAction(t)
		return
	}
	if t.Buf.Undo() {
		a.afterEdit(t)
	}
}

func (a *App) redoCommand() {
	t := a.ActiveTab()
	if t == nil || a.focus != focusEditor {
		return
	}
	t.freeScroll = false
	if t.Merge != nil {
		return
	}
	if t.Buf.Redo() {
		a.afterEdit(t)
	}
}

var _ = strings.TrimSpace
