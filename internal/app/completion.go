package app

import (
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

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
			a.resolveSelectedCompletion(comp)
		}
		return true
	case tcell.KeyDown:
		if comp.Sel < len(comp.Items)-1 {
			comp.Sel++
			a.resolveSelectedCompletion(comp)
		}
		return true
	case tcell.KeyPgUp:
		comp.Sel -= 6
		if comp.Sel < 0 {
			comp.Sel = 0
		}
		a.resolveSelectedCompletion(comp)
		return true
	case tcell.KeyPgDn:
		comp.Sel += 6
		if comp.Sel >= len(comp.Items) {
			comp.Sel = len(comp.Items) - 1
		}
		if comp.Sel < 0 {
			comp.Sel = 0
		}
		a.resolveSelectedCompletion(comp)
		return true
	case tcell.KeyEnter, tcell.KeyTab:
		if comp.Sel >= 0 && comp.Sel < len(comp.Items) {
			a.acceptCompletion(comp.Sel)
		}
		return true
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		// Let the editor delete the character; afterEdit refilters the popup.
		return false
	}
	if isCtrlSpace(ev) {
		a.comp = nil
		return true
	}
	if comp.pathMode {
		if isPathCompletionRune(ev) {
			return false
		}
		a.comp = nil
		return false
	}
	if isIdentCompletionKey(ev) {
		// Keep the popup open while typing identifier characters so the list
		// filters live; the editor still handles the key.
		return false
	}
	// Any other key dismisses the popup and is handled by the editor.
	a.comp = nil
	return false
}

// isIdentCompletionKey reports whether ev inserts an identifier rune that
// should keep the completion popup open for live filtering.
func isIdentCompletionKey(ev *tcell.EventKey) bool {
	if ev.Key() != tcell.KeyRune || ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt) != 0 {
		return false
	}
	r := ev.Str()
	if len(r) == 0 {
		return false
	}
	for _, ch := range r {
		if !isIdentRune(ch) {
			return false
		}
	}
	return true
}

// acceptCompletion inserts the selected completion item. The replacement is
// recorded as a single undo step (including snippet expansion).
func (a *App) acceptCompletion(idx int) {
	if a.comp == nil || idx < 0 || idx >= len(a.comp.Items) {
		return
	}
	comp := a.comp
	it := comp.Items[idx]
	a.comp = nil
	t := a.ActiveTab()
	if t == nil {
		return
	}
	b := t.Buf
	cur := b.Cursor
	line := b.Line(cur.Line)
	runes := []rune(line)
	start := cur.Col
	if comp.pathMode {
		start = pathTokenStart(runes, cur.Col)
	} else {
		for start > 0 && isIdentRune(runes[start-1]) {
			start--
		}
	}
	ins := it.InsertText
	if ins == "" {
		ins = it.Label
	}
	cursorOff := -1
	if it.InsertTextFormat == 2 {
		plain, off := expandSnippet(ins)
		ins = plain
		cursorOff = off
	}
	b.MoveTo(cur.Line, start, false)
	if start < cur.Col {
		// Selecting the prefix and inserting over it keeps the whole
		// completion in one undo step.
		b.MoveTo(cur.Line, cur.Col, true)
	}
	t.suppressAuto = true
	b.InsertText(ins)
	if cursorOff >= 0 && cursorOff < len([]rune(ins)) {
		// Place the caret at the first snippet tabstop.
		ln, col := offsetToPos(ins, cursorOff)
		posLine := cur.Line + ln
		posCol := col
		if ln == 0 {
			posCol = start + col
		}
		b.SetCursor(core.Pos{Line: posLine, Col: posCol}, false)
	}
	a.afterEdit(t)
}

// offsetToPos converts a rune offset within text into a line/col pair.
func offsetToPos(text string, off int) (int, int) {
	line, col := 0, 0
	count := 0
	for _, r := range text {
		if count >= off {
			break
		}
		if r == '\n' {
			line++
			col = 0
		} else {
			col++
		}
		count++
	}
	return line, col
}

func isIdentRune(r rune) bool {
	return r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// refilterCompletion updates the open completion popup after an edit: LSP
// results are fuzzy-filtered by the current identifier token; path completion
// rebuilds its directory listing for the updated path token.
func (a *App) refilterCompletion(t *Tab) {
	comp := a.comp
	if comp == nil || comp.tab != t || t == nil || t.Buf == nil {
		return
	}
	cur := t.Buf.Cursor
	line := []rune(t.Buf.Line(cur.Line))
	if comp.pathMode {
		tok := pathTokenAt(line, cur.Col)
		if tok == "" {
			a.comp = nil
			return
		}
		items, ok := a.pathCandidates(t, tok)
		if !ok {
			a.comp = nil
			return
		}
		comp.setItems(items)
		comp.pathToken = tok
		comp.updateAnchor(t, a)
		return
	}
	start := cur.Col
	for start > 0 && isIdentRune(line[start-1]) {
		start--
	}
	query := string(line[start:cur.Col])
	if query == "" {
		a.comp = nil
		return
	}
	filtered := filterCompletionItems(comp.all, query)
	comp.setItems(filtered)
	comp.updateAnchor(t, a)
}

// filterCompletionItems keeps runtime order, ranking prefix matches before
// subsequence matches. Matching is case-insensitive.
func filterCompletionItems(all []CompletionItem, query string) []CompletionItem {
	q := strings.ToLower(query)
	if q == "" {
		return all
	}
	out := make([]CompletionItem, 0, len(all))
	var subseq []CompletionItem
	for _, it := range all {
		text := it.FilterText
		if text == "" {
			text = it.Label
		}
		lower := strings.ToLower(text)
		if strings.HasPrefix(lower, q) {
			out = append(out, it)
			continue
		}
		if fuzzySubsequence(lower, q) {
			subseq = append(subseq, it)
		}
	}
	// Also consider prefix matches on Label when FilterText differs.
	seen := map[string]bool{}
	for _, it := range out {
		seen[it.Label+"\x00"+it.InsertText] = true
	}
	for _, it := range subseq {
		if seen[it.Label+"\x00"+it.InsertText] {
			continue
		}
		out = append(out, it)
	}
	return out
}

func fuzzySubsequence(text, query string) bool {
	ti := 0
	for qi := 0; qi < len(query); qi++ {
		if ti >= len(text) {
			return false
		}
		idx := strings.IndexByte(text[ti:], query[qi])
		if idx < 0 {
			return false
		}
		ti += idx + 1
	}
	return true
}
