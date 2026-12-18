package app

import "github.com/gdamore/tcell/v3"

// LSPManager owns the language server clients. The full implementation lives
// in lsp_client.go; this file defines the surface the rest of App calls.

// handleCompletionKey routes keys while the completion popup is open. It
// returns true when the key was consumed.
func (a *App) handleCompletionKey(ev *tcell.EventKey) bool {
	comp := a.comp
	if comp == nil {
		return false
	}
	switch ev.Key() {
	case tcell.KeyEscape:
		a.comp = nil
		return true
	case tcell.KeyUp:
		if comp.Sel > 0 {
			comp.Sel--
		}
		return true
	case tcell.KeyDown:
		if comp.Sel < len(comp.Items)-1 {
			comp.Sel++
		}
		return true
	case tcell.KeyEnter, tcell.KeyTab:
		if comp.Sel >= 0 && comp.Sel < len(comp.Items) {
			a.acceptCompletion(comp.Sel)
		}
		return true
	}
	if isCtrlSpace(ev) {
		a.comp = nil
		return true
	}
	// Any other key dismisses the popup and is handled by the editor.
	a.comp = nil
	return false
}

// acceptCompletion inserts the selected completion item.
func (a *App) acceptCompletion(idx int) {
	if a.comp == nil || idx < 0 || idx >= len(a.comp.Items) {
		return
	}
	it := a.comp.Items[idx]
	a.comp = nil
	t := a.ActiveTab()
	if t == nil {
		return
	}
	// Replace the identifier prefix being typed with the completion text.
	ins := it.InsertText
	if ins == "" {
		ins = it.Label
	}
	b := t.Buf
	cur := b.Cursor
	line := b.Line(cur.Line)
	runes := []rune(line)
	start := cur.Col
	for start > 0 && isIdentRune(runes[start-1]) {
		start--
	}
	b.MoveTo(cur.Line, start, false)
	if start < cur.Col {
		// Selecting the prefix and inserting over it keeps the whole
		// completion in one undo step.
		b.MoveTo(cur.Line, cur.Col, true)
	}
	t.suppressAuto = true
	b.InsertText(ins)
	a.afterEdit(t)
}

func isIdentRune(r rune) bool {
	return r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}
