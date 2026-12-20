package editor

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

// CursorView is one caret with its selection and sticky goal column. The
// primary view lives in Buffer.Cursor/Sel; additional views live in
// Buffer.extra.
type CursorView struct {
	Pos     core.Pos
	Sel     Selection
	GoalCol int
}

func posLess(a, b core.Pos) bool {
	return a.Line < b.Line || (a.Line == b.Line && a.Col < b.Col)
}

func posLE(a, b core.Pos) bool { return !posLess(b, a) }

// posAfterPos returns the position after text inserted at start.
func posAfterPos(start core.Pos, text string) core.Pos {
	if !strings.Contains(text, "\n") {
		return core.Pos{Line: start.Line, Col: start.Col + utf8.RuneCountInString(text)}
	}
	parts := strings.Split(text, "\n")
	return core.Pos{Line: start.Line + len(parts) - 1, Col: utf8.RuneCountInString(parts[len(parts)-1])}
}

// viewRange returns the normalized selection range of a view.
func viewRange(v CursorView) (core.Pos, core.Pos, bool) {
	if !v.Sel.Active || v.Sel.Anchor == v.Pos {
		return v.Pos, v.Pos, false
	}
	a, c := v.Sel.Anchor, v.Pos
	if posLess(c, a) {
		a, c = c, a
	}
	return a, c, true
}

// CursorCount returns the number of active cursors (1 when only the primary
// cursor exists).
func (b *Buffer) CursorCount() int { return 1 + len(b.extra) }

// ExtraCursors returns the secondary cursor positions in document order.
func (b *Buffer) ExtraCursors() []core.Pos {
	out := make([]core.Pos, len(b.extra))
	for i, v := range b.extra {
		out[i] = v.Pos
	}
	return out
}

// views returns primary + secondary cursors. The returned slice is a copy.
func (b *Buffer) views() []CursorView {
	out := make([]CursorView, 0, len(b.extra)+1)
	out = append(out, CursorView{Pos: b.Cursor, Sel: b.Sel, GoalCol: b.goalCol})
	out = append(out, b.extra...)
	return out
}

func (b *Buffer) setViews(vs []CursorView) {
	if len(vs) == 0 {
		return
	}
	b.Cursor = vs[0].Pos
	b.Cursor.Line, b.Cursor.Col = b.Doc.ClampPos(b.Cursor.Line, b.Cursor.Col)
	b.Sel = vs[0].Sel
	if b.Sel.Active {
		b.Sel.Anchor.Line, b.Sel.Anchor.Col = b.Doc.ClampPos(b.Sel.Anchor.Line, b.Sel.Anchor.Col)
		if b.Sel.Anchor == b.Cursor {
			b.Sel.Active = false
		}
	}
	b.goalCol = vs[0].GoalCol
	b.extra = b.extra[:0]
	for _, v := range vs[1:] {
		v.Pos.Line, v.Pos.Col = b.Doc.ClampPos(v.Pos.Line, v.Pos.Col)
		if v.Sel.Active {
			v.Sel.Anchor.Line, v.Sel.Anchor.Col = b.Doc.ClampPos(v.Sel.Anchor.Line, v.Sel.Anchor.Col)
			if v.Sel.Anchor == v.Pos {
				v.Sel.Active = false
			}
		}
		b.extra = append(b.extra, v)
	}
	b.Hist.BreakTyping()
}

// normalizeViews clamps and dedupes views, keeping the first occurrence.
func (b *Buffer) normalizeViews(vs []CursorView) []CursorView {
	out := make([]CursorView, 0, len(vs))
	seen := map[[5]int]bool{}
	for _, v := range vs {
		v.Pos.Line, v.Pos.Col = b.Doc.ClampPos(v.Pos.Line, v.Pos.Col)
		key := [5]int{v.Pos.Line, v.Pos.Col, 0, 0, 0}
		if v.Sel.Active && v.Sel.Anchor != v.Pos {
			key[2], key[3], key[4] = 1, v.Sel.Anchor.Line, v.Sel.Anchor.Col
		} else {
			v.Sel.Active = false
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, v)
	}
	return out
}

// --- batched edits ---

// Edit is one replacement [Start, End) -> Text in a batched multi-cursor edit.
type Edit struct {
	Start, End core.Pos
	Text       string
}

type viewEdit struct {
	view  int
	edit  Edit
	caret int // rune offset into Text where the caret lands; -1 means end
}

// mapPosUpTo maps p through edits[:n] (edits sorted in original coordinates).
func mapPosUpTo(p core.Pos, edits []Edit, n int) core.Pos {
	r := p
	for i := 0; i < n && i < len(edits); i++ {
		e := edits[i]
		if posLess(p, e.Start) {
			break
		}
		newEnd := posAfterPos(mapPosUpTo(e.Start, edits, i), e.Text)
		if posLE(e.End, p) {
			// At or after the replaced range: anchor at the shifted end.
			if p.Line == e.End.Line {
				r = core.Pos{Line: newEnd.Line + (p.Line - e.End.Line), Col: newEnd.Col + (p.Col - e.End.Col)}
			} else {
				r = core.Pos{Line: p.Line + (newEnd.Line - e.End.Line), Col: p.Col}
			}
			continue
		}
		// Strictly inside (Start, End): collapse to the end of the new text.
		r = newEnd
	}
	return r
}

// sortedUniqueEdits sorts edits and drops invalid, empty and overlapping ones.
func sortedUniqueEdits(edits []Edit, doc *core.Doc) []Edit {
	out := make([]Edit, 0, len(edits))
	for _, e := range edits {
		e.Start.Line, e.Start.Col = doc.ClampPos(e.Start.Line, e.Start.Col)
		e.End.Line, e.End.Col = doc.ClampPos(e.End.Line, e.End.Col)
		if posLess(e.End, e.Start) {
			e.Start, e.End = e.End, e.Start
		}
		if e.Start == e.End && e.Text == "" {
			continue
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Start == out[j].Start {
			return posLess(out[i].End, out[j].End)
		}
		return posLess(out[i].Start, out[j].Start)
	})
	kept := out[:0]
	for _, e := range out {
		if n := len(kept); n > 0 && posLess(e.Start, kept[n-1].End) {
			continue
		}
		kept = append(kept, e)
	}
	return kept
}

// runeOffsetIn returns the rune offset of pos inside text, where text starts
// at base (a line/col position in the document).
func runeOffsetIn(text string, base, pos core.Pos) int {
	lines := strings.Split(text, "\n")
	off := 0
	for l := 0; l < pos.Line-base.Line && l < len(lines); l++ {
		off += utf8.RuneCountInString(lines[l]) + 1
	}
	lineIdx := pos.Line - base.Line
	col := pos.Col
	if lineIdx == 0 {
		col -= base.Col
	}
	if lineIdx < 0 || lineIdx >= len(lines) {
		return off
	}
	if col < 0 {
		col = 0
	}
	if n := utf8.RuneCountInString(lines[lineIdx]); col > n {
		col = n
	}
	return off + col
}

// spliceText replaces each edit range inside oldText (which begins at base)
// with its new text.
func spliceText(oldText string, base core.Pos, edits []Edit) string {
	if len(edits) == 1 && base == edits[0].Start {
		// Fast path: the batch covers exactly one range.
		return edits[0].Text
	}
	runes := []rune(oldText)
	var sb strings.Builder
	cur := 0
	for _, e := range edits {
		so := runeOffsetIn(oldText, base, e.Start)
		eo := runeOffsetIn(oldText, base, e.End)
		if so < cur {
			so = cur
		}
		if eo < so {
			eo = so
		}
		if eo > len(runes) {
			eo = len(runes)
		}
		sb.WriteString(string(runes[cur:so]))
		sb.WriteString(e.Text)
		cur = eo
	}
	if cur < len(runes) {
		sb.WriteString(string(runes[cur:]))
	}
	return sb.String()
}

// applySortedEdits applies already normalized, sorted edits as a single undo
// step and returns the normalized edits.
func (b *Buffer) applySortedEdits(edits []Edit) []Edit {
	if len(edits) == 0 {
		return nil
	}
	first := edits[0].Start
	last := edits[len(edits)-1].End
	oldText := b.textBetween(first.Line, first.Col, last.Line, last.Col)
	newText := spliceText(oldText, first, edits)
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		b.Doc.Replace(e.Start.Line, e.Start.Col, e.End.Line, e.End.Col, e.Text)
	}
	finalEnd := posAfterPos(first, newText)
	b.Hist.Record(core.Edit{Start: first, End: finalEnd, Old: oldText, New: newText}, b.now())
	b.folds = nil
	b.Cursor = finalEnd
	b.Sel.Active = false
	b.goalCol = -1
	return edits
}

// ApplyEdits replaces every non-overlapping range in edits as a single undo
// step. The caret moves to the end of the last edit.
func (b *Buffer) ApplyEdits(edits []Edit) bool {
	norm := sortedUniqueEdits(edits, b.Doc)
	if len(norm) == 0 {
		return false
	}
	b.applySortedEdits(norm)
	b.extra = nil
	return true
}

// applyViewEdits applies one edit per view and returns the resulting views.
// Views without an edit are carried through the coordinate shift.
func (b *Buffer) applyViewEdits(views []CursorView, ves []viewEdit) []CursorView {
	// Sort and filter view edits.
	sort.SliceStable(ves, func(i, j int) bool {
		a, c := ves[i].edit, ves[j].edit
		if a.Start == c.Start {
			return posLess(a.End, c.End)
		}
		return posLess(a.Start, c.Start)
	})
	kept := make([]viewEdit, 0, len(ves))
	edits := make([]Edit, 0, len(ves))
	for _, ve := range ves {
		e := ve.edit
		e.Start.Line, e.Start.Col = b.Doc.ClampPos(e.Start.Line, e.Start.Col)
		e.End.Line, e.End.Col = b.Doc.ClampPos(e.End.Line, e.End.Col)
		if posLess(e.End, e.Start) {
			e.Start, e.End = e.End, e.Start
		}
		if e.Start == e.End && e.Text == "" {
			// Pure caret update (for example stepping over a closer).
			continue
		}
		if n := len(edits); n > 0 && posLess(e.Start, edits[n-1].End) {
			continue
		}
		ve.edit = e
		kept = append(kept, ve)
		edits = append(edits, e)
	}
	if len(edits) == 0 {
		return views
	}
	b.applySortedEdits(edits)
	out := make([]CursorView, len(views))
	byView := map[int]int{}
	for i, ve := range kept {
		byView[ve.view] = i
	}
	for vi, v := range views {
		if ei, ok := byView[vi]; ok {
			ve := kept[ei]
			start := mapPosUpTo(ve.edit.Start, edits, ei)
			text := ve.edit.Text
			caret := ve.caret
			runes := []rune(text)
			if caret < 0 || caret > len(runes) {
				caret = len(runes)
			}
			out[vi] = CursorView{Pos: posAfterPos(start, string(runes[:caret])), GoalCol: -1}
			continue
		}
		pos := mapPosUpTo(v.Pos, edits, len(edits))
		nv := CursorView{Pos: pos, GoalCol: v.GoalCol}
		if v.Sel.Active {
			anc := mapPosUpTo(v.Sel.Anchor, edits, len(edits))
			if anc != pos {
				nv.Sel = Selection{Active: true, Anchor: anc}
			}
		}
		out[vi] = nv
	}
	return b.normalizeViews(out)
}

// --- multi-cursor aware typing and deletion ---

// multiInsert replaces every cursor's selection (or inserts at the caret) with
// text as one undo step.
func (b *Buffer) multiInsert(text string) {
	views := b.normalizeViews(b.views())
	ves := make([]viewEdit, 0, len(views))
	for i, v := range views {
		s, e, _ := viewRange(v)
		ves = append(ves, viewEdit{view: i, edit: Edit{Start: s, End: e, Text: text}, caret: -1})
	}
	b.setViews(b.applyViewEdits(views, ves))
}

// multiDelete removes each cursor's selection, or one unit in direction dir
// (-1 backspace, +1 delete) when nothing is selected.
func (b *Buffer) multiDelete(dir int) {
	views := b.normalizeViews(b.views())
	ves := make([]viewEdit, 0, len(views))
	for i, v := range views {
		s, e, hasSel := viewRange(v)
		if hasSel {
			ves = append(ves, viewEdit{view: i, edit: Edit{Start: s, End: e, Text: ""}, caret: -1})
			continue
		}
		p := v.Pos
		var ds, de core.Pos
		if dir < 0 {
			switch {
			case p.Col > 0:
				ds, de = core.Pos{Line: p.Line, Col: p.Col - 1}, p
			case p.Line > 0:
				ds, de = core.Pos{Line: p.Line - 1, Col: b.Doc.RuneLen(p.Line - 1)}, p
			default:
				continue
			}
		} else {
			n := b.Doc.RuneLen(p.Line)
			switch {
			case p.Col < n:
				ds, de = p, core.Pos{Line: p.Line, Col: p.Col + 1}
			case p.Line < len(b.Doc.Lines)-1:
				ds, de = p, core.Pos{Line: p.Line + 1, Col: 0}
			default:
				continue
			}
		}
		ves = append(ves, viewEdit{view: i, edit: Edit{Start: ds, End: de, Text: ""}, caret: 0})
	}
	b.setViews(b.applyViewEdits(views, ves))
}

// multiInsertNewline inserts a newline (with indentation) at every cursor.
func (b *Buffer) multiInsertNewline() {
	views := b.normalizeViews(b.views())
	ves := make([]viewEdit, 0, len(views))
	for i, v := range views {
		s, e, _ := viewRange(v)
		indent := b.newlineIndent(s, e, true, true)
		ves = append(ves, viewEdit{view: i, edit: Edit{Start: s, End: e, Text: "\n" + indent}, caret: -1})
	}
	b.setViews(b.applyViewEdits(views, ves))
}

// multiInsertTab inserts one tab stop worth of indentation at every cursor.
func (b *Buffer) multiInsertTab() {
	if b.UseTabs {
		b.multiInsert("\t")
		return
	}
	size := b.TabSize
	if size <= 0 {
		size = 4
	}
	views := b.normalizeViews(b.views())
	ves := make([]viewEdit, 0, len(views))
	for i, v := range views {
		s, e, hasSel := viewRange(v)
		if hasSel {
			ves = append(ves, viewEdit{view: i, edit: Edit{Start: s, End: e, Text: ""}, caret: -1})
			continue
		}
		n := size - s.Col%size
		ves = append(ves, viewEdit{view: i, edit: Edit{Start: s, End: s, Text: strings.Repeat(" ", n)}, caret: -1})
	}
	b.setViews(b.applyViewEdits(views, ves))
}

// multiInsertSmart types r at every cursor with pairing when the cursor has
// no selection, mirroring InsertSmart's single-cursor rules.
func (b *Buffer) multiInsertSmart(r rune) {
	if !b.AutoClose {
		b.multiInsert(string(r))
		return
	}
	views := b.normalizeViews(b.views())
	for _, v := range views {
		if v.Sel.Active && v.Sel.Anchor != v.Pos {
			if b.smartMultiWithSelections(r) {
				return
			}
			break
		}
	}
	ves := make([]viewEdit, 0, len(views))
	for i, v := range views {
		s, e, hasSel := viewRange(v)
		if hasSel {
			ves = append(ves, viewEdit{view: i, edit: Edit{Start: s, End: e, Text: string(r)}, caret: -1})
			continue
		}
		cur := v.Pos
		runes := []rune(b.Line(cur.Line))
		var prev, next rune
		if cur.Col > 0 && cur.Col-1 < len(runes) {
			prev = runes[cur.Col-1]
		}
		if cur.Col < len(runes) {
			next = runes[cur.Col]
		}
		if isCloser(r) && next == r {
			// Step over the existing closer by replacing it with itself.
			ves = append(ves, viewEdit{view: i, edit: Edit{Start: cur, End: core.Pos{Line: cur.Line, Col: cur.Col + 1}, Text: string(r)}, caret: -1})
			continue
		}
		if b.shouldDedentCloser(cur, r) {
			prefix := core.RuneSubstr(b.Line(cur.Line), 0, cur.Col)
			if reduced := b.dedentPrefix(prefix); reduced != prefix {
				ves = append(ves, viewEdit{view: i, edit: Edit{Start: core.Pos{Line: cur.Line, Col: 0}, End: cur, Text: reduced + string(r)}, caret: -1})
				continue
			}
		}
		closer, isOpener := closingFor[r]
		if isOpener && !(isQuoteRune(r) && (isWordRune(prev) || isWordRune(next))) {
			ves = append(ves, viewEdit{view: i, edit: Edit{Start: cur, End: cur, Text: string(r) + string(closer)}, caret: 1})
			continue
		}
		ves = append(ves, viewEdit{view: i, edit: Edit{Start: cur, End: cur, Text: string(r)}, caret: -1})
	}
	b.setViews(b.applyViewEdits(views, ves))
}

func isQuoteRune(r rune) bool { return r == '"' || r == '\'' || r == '`' }

// multiBackspaceSmart deletes an empty bracket/quote pair before the caret at
// each cursor when present; otherwise each cursor deletes one rune left.
func (b *Buffer) multiBackspaceSmart() {
	views := b.normalizeViews(b.views())
	ves := make([]viewEdit, 0, len(views))
	for i, v := range views {
		s, e, hasSel := viewRange(v)
		if hasSel {
			ves = append(ves, viewEdit{view: i, edit: Edit{Start: s, End: e, Text: ""}, caret: -1})
			continue
		}
		cur := v.Pos
		runes := []rune(b.Line(cur.Line))
		if cur.Col > 0 && cur.Col < len(runes) {
			prev, next := runes[cur.Col-1], runes[cur.Col]
			if closer, ok := closingFor[prev]; ok && closer == next {
				ves = append(ves, viewEdit{view: i, edit: Edit{
					Start: core.Pos{Line: cur.Line, Col: cur.Col - 1},
					End:   core.Pos{Line: cur.Line, Col: cur.Col + 1},
				}, caret: -1})
				continue
			}
		}
		switch {
		case cur.Col > 0:
			ves = append(ves, viewEdit{view: i, edit: Edit{
				Start: core.Pos{Line: cur.Line, Col: cur.Col - 1}, End: cur,
			}, caret: -1})
		case cur.Line > 0:
			ves = append(ves, viewEdit{view: i, edit: Edit{
				Start: core.Pos{Line: cur.Line - 1, Col: b.Doc.RuneLen(cur.Line - 1)}, End: cur,
			}, caret: -1})
		}
	}
	b.setViews(b.applyViewEdits(views, ves))
}

// skipHidden moves line out of a folded region in direction dir. Moving past
// the document edge lands on the fold header when that is the nearest visible
// line; otherwise line is returned unchanged.
func (b *Buffer) skipHidden(line, dir int) int {
	if len(b.folds) == 0 || !b.IsHidden(line) {
		return line
	}
	orig := line
	for b.IsHidden(line) {
		s, e, ok := b.FoldEndFor(line)
		if !ok {
			break
		}
		if dir > 0 {
			if e+1 >= len(b.Doc.Lines) {
				return orig
			}
			line = e + 1
		} else {
			if s <= 0 {
				return s
			}
			line = s - 1
		}
	}
	return line
}

// --- movement across cursors ---

// moveViews applies fn to every cursor view.
func (b *Buffer) moveViews(fn func(v *CursorView)) {
	vs := b.normalizeViews(b.views())
	for i := range vs {
		fn(&vs[i])
	}
	b.setViews(vs)
}

func beginSelect(v *CursorView, extend bool) {
	if extend && !v.Sel.Active {
		v.Sel = Selection{Active: true, Anchor: v.Pos}
	}
	if !extend {
		v.Sel.Active = false
	}
}

func moveViewLeft(v *CursorView, doc *core.Doc) {
	p := v.Pos
	switch {
	case p.Col > 0:
		p.Col--
	case p.Line > 0:
		p.Line--
		p.Col = doc.RuneLen(p.Line)
	}
	v.Pos = p
	v.GoalCol = -1
}

func moveViewRight(v *CursorView, doc *core.Doc) {
	p := v.Pos
	n := doc.RuneLen(p.Line)
	switch {
	case p.Col < n:
		p.Col++
	case p.Line < len(doc.Lines)-1:
		p.Line++
		p.Col = 0
	}
	v.Pos = p
	v.GoalCol = -1
}

func (b *Buffer) moveViewVertical(v *CursorView, delta int) {
	if v.GoalCol < 0 {
		v.GoalCol = v.Pos.Col
	}
	line := min(max(v.Pos.Line+delta, 0), len(b.Doc.Lines)-1)
	line = b.skipHidden(line, delta)
	col := min(v.GoalCol, b.Doc.RuneLen(line))
	v.Pos = core.Pos{Line: line, Col: col}
}

// --- cursor stack operations ---

// pushCursors snapshots the current cursor views so UndoCursor can restore
// them.
func (b *Buffer) pushCursors() {
	snap := b.views()
	b.cursorUndo = append(b.cursorUndo, snap)
}

// UndoCursor restores the cursor set from before the last cursor addition.
// With no recorded addition it collapses to the primary cursor.
func (b *Buffer) UndoCursor() bool {
	if len(b.cursorUndo) > 0 {
		vs := b.cursorUndo[len(b.cursorUndo)-1]
		b.cursorUndo = b.cursorUndo[:len(b.cursorUndo)-1]
		b.setViews(b.normalizeViews(vs))
		return true
	}
	if len(b.extra) > 0 {
		b.extra = nil
		b.Hist.BreakTyping()
		return true
	}
	return false
}

// AddCursorAt adds a secondary cursor at p (Alt+Click). It is a no-op when an
// identical caret already exists.
func (b *Buffer) AddCursorAt(p core.Pos) {
	p.Line, p.Col = b.Doc.ClampPos(p.Line, p.Col)
	for _, v := range b.views() {
		if v.Pos == p && !v.Sel.Active {
			return
		}
	}
	b.pushCursors()
	b.extra = append(b.extra, CursorView{Pos: p, GoalCol: -1})
	b.Hist.BreakTyping()
}

// CollapseCursors drops secondary cursors, keeping the primary caret.
func (b *Buffer) CollapseCursors() {
	b.extra = nil
	b.cursorUndo = nil
	b.Hist.BreakTyping()
}

// wordAt returns the word (or rune) range under pos, and whether a word was
// found.
func (b *Buffer) wordAt(pos core.Pos) (core.Pos, core.Pos, bool) {
	runes := []rune(b.Line(pos.Line))
	if len(runes) == 0 {
		return pos, pos, false
	}
	col := pos.Col
	if col > len(runes) {
		col = len(runes)
	}
	// If the caret sits at the end of a word, treat the rune before it.
	idx := col
	if idx >= len(runes) || !isWordRune(runes[idx]) {
		if idx > 0 && isWordRune(runes[idx-1]) {
			idx--
		} else if idx < len(runes) {
			// Not on a word: select the single rune under the caret.
			return core.Pos{Line: pos.Line, Col: idx}, core.Pos{Line: pos.Line, Col: idx + 1}, true
		} else {
			return pos, pos, false
		}
	}
	start := idx
	for start > 0 && isWordRune(runes[start-1]) {
		start--
	}
	end := idx + 1
	for end < len(runes) && isWordRune(runes[end]) {
		end++
	}
	return core.Pos{Line: pos.Line, Col: start}, core.Pos{Line: pos.Line, Col: end}, true
}

// rangeText returns the text between two normalized positions.
func (b *Buffer) rangeText(start, end core.Pos) string {
	return b.textBetween(start.Line, start.Col, end.Line, end.Col)
}

// findOccurrences returns literal occurrences of query in document order.
// Matching is smart-case: an all-lower-case query ignores case.
func (b *Buffer) findOccurrences(query string) []Match {
	if query == "" {
		return nil
	}
	qr := []rune(query)
	caseSensitive := false
	for _, r := range qr {
		if unicode.IsUpper(r) {
			caseSensitive = true
			break
		}
	}
	if !caseSensitive {
		for i := range qr {
			qr[i] = unicode.ToLower(qr[i])
		}
	}
	var out []Match
	for li, line := range b.Doc.Lines {
		lr := []rune(line)
		for i := 0; i+len(qr) <= len(lr); {
			hit := true
			for j := range qr {
				r := lr[i+j]
				if !caseSensitive {
					r = unicode.ToLower(r)
				}
				if r != qr[j] {
					hit = false
					break
				}
			}
			if hit {
				out = append(out, Match{Line: li, Start: i, End: i + len(qr)})
				i += len(qr)
			} else {
				i++
			}
		}
	}
	return out
}

// overlapsAny reports whether [start, end) overlaps any view's selection
// range.
func overlapsAny(views []CursorView, start, end core.Pos) bool {
	for _, v := range views {
		s, e, _ := viewRange(v)
		if posLess(s, end) && posLess(start, e) {
			return true
		}
	}
	return false
}

// SelectNextOccurrence implements Ctrl+D: it selects the word at the primary
// cursor when nothing is selected, then adds a cursor at the next occurrence
// of the selected text. It reports whether a new cursor was added.
func (b *Buffer) SelectNextOccurrence() bool {
	views := b.normalizeViews(b.views())
	prim := &views[0]
	if !prim.Sel.Active || prim.Sel.Anchor == prim.Pos {
		start, end, ok := b.wordAt(prim.Pos)
		if !ok || start == end {
			return false
		}
		// When the caret already sits at the start of a word, the whole word
		// is selected. This is the first Ctrl+D press and adds no cursor.
		prim.Sel = Selection{Active: true, Anchor: start}
		prim.Pos = end
		prim.GoalCol = -1
		b.setViews(views)
		b.cursorUndo = nil
		return false
	}
	s, e, _ := viewRange(*prim)
	query := b.rangeText(s, e)
	if query == "" {
		return false
	}
	matches := b.findOccurrences(query)
	// Find the last selection end and pick the next match after it.
	last := core.Pos{}
	for i, v := range views {
		_, ve, _ := viewRange(v)
		if i == 0 || posLess(last, ve) {
			last = ve
		}
	}
	var pick *Match
	for i := range matches {
		m := matches[i]
		ms := core.Pos{Line: m.Line, Col: m.Start}
		me := core.Pos{Line: m.Line, Col: m.End}
		if overlapsAny(views, ms, me) {
			continue
		}
		if posLE(last, ms) {
			pick = &matches[i]
			break
		}
	}
	if pick == nil {
		// Wrap around and take the first non-selected occurrence.
		for i := range matches {
			m := matches[i]
			ms := core.Pos{Line: m.Line, Col: m.Start}
			me := core.Pos{Line: m.Line, Col: m.End}
			if overlapsAny(views, ms, me) {
				continue
			}
			pick = &matches[i]
			break
		}
	}
	if pick == nil {
		return false
	}
	b.pushCursors()
	ms := core.Pos{Line: pick.Line, Col: pick.Start}
	me := core.Pos{Line: pick.Line, Col: pick.End}
	views = append(views, CursorView{Pos: me, Sel: Selection{Active: true, Anchor: ms}, GoalCol: -1})
	b.setViews(views)
	return true
}

// SelectAllOccurrences implements Ctrl+K L: select every occurrence of the
// current word or selection at once.
func (b *Buffer) SelectAllOccurrences() bool {
	views := b.normalizeViews(b.views())
	prim := views[0]
	s, e, hasSel := viewRange(prim)
	if !hasSel {
		ws, we, ok := b.wordAt(prim.Pos)
		if !ok || ws == we {
			return false
		}
		s, e = ws, we
	}
	query := b.rangeText(s, e)
	matches := b.findOccurrences(query)
	if len(matches) == 0 {
		return false
	}
	if !hasSel {
		// Select the word under the caret first so UndoCursor returns to a
		// single selection rather than a bare caret.
		prim.Sel = Selection{Active: true, Anchor: s}
		prim.Pos = e
		b.setViews([]CursorView{prim})
	}
	b.pushCursors()
	out := make([]CursorView, 0, len(matches))
	for _, m := range matches {
		ms := core.Pos{Line: m.Line, Col: m.Start}
		me := core.Pos{Line: m.Line, Col: m.End}
		v := CursorView{Pos: me, Sel: Selection{Active: true, Anchor: ms}, GoalCol: -1}
		// Keep the primary selection's orientation on the first match.
		if len(out) == 0 && posLess(prim.Pos, prim.Sel.Anchor) {
			v.Pos, v.Sel.Anchor = ms, me
		}
		out = append(out, v)
	}
	b.setViews(out)
	return true
}

// addCursorVertical adds a cursor on the visible line above (dir<0) or below
// (dir>0) the outermost cursor, keeping the goal column across short lines and
// skipping folded lines.
func (b *Buffer) addCursorVertical(dir int) bool {
	views := b.normalizeViews(b.views())
	edge := views[0].Pos.Line
	goal := -1
	for _, v := range views {
		if (dir < 0 && v.Pos.Line < edge) || (dir > 0 && v.Pos.Line > edge) {
			edge = v.Pos.Line
		}
		if goal < 0 {
			goal = v.Pos.Col
		}
	}
	// Keep a single column across the stack: use the primary's goal.
	goal = views[0].Pos.Col
	if views[0].GoalCol >= 0 {
		goal = views[0].GoalCol
	}
	start := edge
	for {
		line := start + dir
		if line < 0 || line >= len(b.Doc.Lines) {
			return false
		}
		start = line
		if !b.isHidden(line) {
			break
		}
	}
	col := min(goal, b.Doc.RuneLen(start))
	p := core.Pos{Line: start, Col: col}
	for _, v := range views {
		if v.Pos == p && !v.Sel.Active {
			return false
		}
	}
	b.pushCursors()
	// Carry the goal column on every view so repeated presses keep the
	// original screen column.
	for i := range views {
		if views[i].GoalCol < 0 {
			views[i].GoalCol = goal
		}
	}
	b.setViews(append(views, CursorView{Pos: p, GoalCol: goal}))
	return true
}

// AddCursorAbove adds a cursor on the visible line above the outermost cursor
// (Alt+Shift+Up), skipping folded lines.
func (b *Buffer) AddCursorAbove() bool { return b.addCursorVertical(-1) }

// AddCursorBelow adds a cursor on the visible line below the outermost cursor
// (Alt+Shift+Down), skipping folded lines.
func (b *Buffer) AddCursorBelow() bool { return b.addCursorVertical(1) }

// SplitSelectionToLines implements Alt+Shift+I: place a cursor at the end of
// each line covered by the (multiline) selection.
func (b *Buffer) SplitSelectionToLines() bool {
	prim := CursorView{Pos: b.Cursor, Sel: b.Sel}
	s, e, hasSel := viewRange(prim)
	if !hasSel || s.Line == e.Line {
		return false
	}
	b.pushCursors()
	out := make([]CursorView, 0, e.Line-s.Line+1)
	for line := s.Line; line <= e.Line; line++ {
		col := b.Doc.RuneLen(line)
		if line == e.Line {
			col = e.Col
		}
		out = append(out, CursorView{Pos: core.Pos{Line: line, Col: col}, GoalCol: -1})
	}
	b.extra = nil
	b.setViews(out)
	return true
}

// SelectionSpan is one cursor's normalized selection range.
type SelectionSpan struct {
	Start, End core.Pos
	Primary    bool
}

// Selections returns the normalized selection ranges of every cursor.
func (b *Buffer) Selections() []SelectionSpan {
	views := b.views()
	out := make([]SelectionSpan, 0, len(views))
	for i, v := range views {
		s, e, ok := viewRange(v)
		if !ok {
			continue
		}
		out = append(out, SelectionSpan{Start: s, End: e, Primary: i == 0})
	}
	return out
}

// Carets returns every cursor position with the primary caret first.
func (b *Buffer) Carets() []core.Pos {
	views := b.views()
	out := make([]core.Pos, len(views))
	for i, v := range views {
		out[i] = v.Pos
	}
	return out
}
