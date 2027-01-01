package app

// scrollActive implements the four scrolling commands.
//   - line mode (moveCursor=false): the viewport moves one visual line and the
//     caret stays where it is (it may scroll out of view);
//   - page mode (moveCursor=true): the viewport moves half a screen (or
//     editor.scrollLines rows) and the caret keeps its screen row.
func (a *App) scrollActive(dir int, moveCursor bool) {
	t := a.ActiveTab()
	if t == nil || a.focus != focusEditor {
		return
	}
	if tabIsMarkdown(t) && t.Preview {
		step := dir
		if moveCursor {
			h := max(1, a.geom.editorH)
			step = dir * max(1, h/2)
		}
		a.previewWheel(t, step)
		return
	}
	if t.wrap != nil {
		a.scrollWrapped(t, dir, moveCursor)
		return
	}
	h := a.geom.editorH
	if h < 1 {
		h = 20
	}
	maxTop := max(0, t.Buf.LineCount()-h)
	if !moveCursor {
		top := clampInt(t.Top+dir, 0, maxTop)
		if top == t.Top {
			return
		}
		t.Top = top
		t.freeScroll = true
		return
	}
	step := max(1, h/2)
	top := clampInt(t.Top+dir*step, 0, maxTop)
	delta := top - t.Top
	if delta == 0 {
		return
	}
	cur := t.Buf.Cursor
	target := clampInt(cur.Line+delta, top, min(top+h-1, t.Buf.LineCount()-1))
	t.Top = top
	t.freeScroll = false
	if target != cur.Line {
		t.Buf.MoveTo(target, cur.Col, false)
		a.afterEdit(t)
	}
}
