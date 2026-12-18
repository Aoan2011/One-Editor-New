// Package editor turns the document model into an editable buffer: cursor
// movement, selection, typing, deletion and undo/redo.
package editor

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

// Selection is the anchor side of a selection; the cursor is the active side.
type Selection struct {
	Active bool
	Anchor core.Pos
}

// Buffer is one open document plus its cursor, selection and history.
type Buffer struct {
	Doc     *core.Doc
	Hist    *core.History
	Cursor  core.Pos
	Sel     Selection
	goalCol int
	Now     func() time.Time
	TabSize int
	UseTabs bool
}

// NewBuffer wraps doc in an editable buffer.
func NewBuffer(doc *core.Doc) *Buffer {
	return &Buffer{Doc: doc, Hist: core.NewHistory(), goalCol: -1, Now: time.Now, TabSize: 4}
}

// Load opens path into a buffer.
func Load(path string) (*Buffer, error) {
	doc, err := core.LoadDoc(path)
	if err != nil {
		return nil, err
	}
	return NewBuffer(doc), nil
}

// Scratch returns an empty untitled buffer.
func Scratch() *Buffer {
	return NewBuffer(core.NewDoc("", []string{""}))
}

func (b *Buffer) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

// --- selection ---

// HasSelection reports whether a non-empty selection is active.
func (b *Buffer) HasSelection() bool {
	if !b.Sel.Active {
		return false
	}
	return b.Sel.Anchor != b.Cursor
}

// SelectionRange returns the normalized start and end of the selection.
func (b *Buffer) SelectionRange() (core.Pos, core.Pos, bool) {
	if !b.HasSelection() {
		return core.Pos{}, core.Pos{}, false
	}
	a, c := b.Sel.Anchor, b.Cursor
	if a.Line > c.Line || (a.Line == c.Line && a.Col > c.Col) {
		a, c = c, a
	}
	return a, c, true
}

// ClearSelection drops the selection anchor.
func (b *Buffer) ClearSelection() { b.Sel.Active = false }

// SelectedText returns the selected text, or "".
func (b *Buffer) SelectedText() string {
	start, end, ok := b.SelectionRange()
	if !ok {
		return ""
	}
	if start.Line == end.Line {
		return core.RuneSubstr(b.Doc.Lines[start.Line], start.Col, end.Col)
	}
	var sb strings.Builder
	sb.WriteString(core.RuneSubstr(b.Doc.Lines[start.Line], start.Col, b.Doc.RuneLen(start.Line)))
	for l := start.Line + 1; l < end.Line; l++ {
		sb.WriteByte('\n')
		sb.WriteString(b.Doc.Lines[l])
	}
	sb.WriteByte('\n')
	sb.WriteString(core.RuneSubstr(b.Doc.Lines[end.Line], 0, end.Col))
	return sb.String()
}

// SelectAll selects the whole document.
func (b *Buffer) SelectAll() {
	b.Sel = Selection{Active: true, Anchor: core.Pos{}}
	last := len(b.Doc.Lines) - 1
	b.Cursor = core.Pos{Line: last, Col: b.Doc.RuneLen(last)}
}

// --- cursor movement ---

func (b *Buffer) moveTo(p core.Pos) {
	p.Line, p.Col = b.Doc.ClampPos(p.Line, p.Col)
	b.Cursor = p
	b.goalCol = -1
	b.Hist.BreakTyping()
}

func (b *Buffer) moveToKeepGoal(p core.Pos) {
	p.Line, p.Col = b.Doc.ClampPos(p.Line, p.Col)
	b.Cursor = p
	b.Hist.BreakTyping()
}

// SetCursor moves the cursor to p, extending the selection when extend is set.
func (b *Buffer) SetCursor(p core.Pos, extend bool) {
	if extend && !b.Sel.Active {
		b.Sel = Selection{Active: true, Anchor: b.Cursor}
	}
	if !extend {
		b.Sel.Active = false
	}
	b.moveTo(p)
}

// MoveLeft moves one rune left, wrapping to the previous line.
func (b *Buffer) MoveLeft(extend bool) {
	p := b.Cursor
	switch {
	case p.Col > 0:
		p.Col--
	case p.Line > 0:
		p.Line--
		p.Col = b.Doc.RuneLen(p.Line)
	}
	b.SetCursor(p, extend)
}

// MoveRight moves one rune right, wrapping to the next line.
func (b *Buffer) MoveRight(extend bool) {
	p := b.Cursor
	n := b.Doc.RuneLen(p.Line)
	switch {
	case p.Col < n:
		p.Col++
	case p.Line < len(b.Doc.Lines)-1:
		p.Line++
		p.Col = 0
	}
	b.SetCursor(p, extend)
}

// MoveVertical moves by delta lines keeping the goal column.
func (b *Buffer) MoveVertical(delta int, extend bool) {
	if b.goalCol < 0 {
		b.goalCol = b.Cursor.Col
	}
	line := min(max(b.Cursor.Line+delta, 0), len(b.Doc.Lines)-1)
	col := min(b.goalCol, b.Doc.RuneLen(line))
	if extend && !b.Sel.Active {
		b.Sel = Selection{Active: true, Anchor: b.Cursor}
	}
	if !extend {
		b.Sel.Active = false
	}
	b.Cursor = core.Pos{Line: line, Col: col}
	b.Hist.BreakTyping()
}

// MoveToLineStart moves to the first rune (or first non-blank when smart).
func (b *Buffer) MoveToLineStart(extend bool) {
	p := core.Pos{Line: b.Cursor.Line, Col: 0}
	b.SetCursor(p, extend)
}

// MoveToLineEnd moves past the last rune.
func (b *Buffer) MoveToLineEnd(extend bool) {
	p := core.Pos{Line: b.Cursor.Line, Col: b.Doc.RuneLen(b.Cursor.Line)}
	b.SetCursor(p, extend)
}

// MoveTo moves to line/col (clamped), used by mouse clicks and jumps.
func (b *Buffer) MoveTo(line, col int, extend bool) {
	if extend && !b.Sel.Active {
		b.Sel = Selection{Active: true, Anchor: b.Cursor}
	}
	if !extend {
		b.Sel.Active = false
	}
	b.moveTo(core.Pos{Line: line, Col: col})
}

// --- edits ---

// apply replaces [sl,sc)-(el,ec) with text, records it in history and leaves
// the cursor at the end of the inserted text.
func (b *Buffer) apply(sl, sc, el, ec int, text string) {
	if sl > el || (sl == el && sc > ec) {
		sl, sc, el, ec = el, ec, sl, sc
	}
	endLine, endCol, removed := b.Doc.Replace(sl, sc, el, ec, text)
	start := core.Pos{Line: sl, Col: sc}
	end := core.Pos{Line: endLine, Col: endCol}
	b.Hist.Record(core.Edit{Start: start, End: end, Old: removed, New: text}, b.now())
	b.Cursor = end
	b.goalCol = -1
}

// insert replaces the selection (if any) or inserts at the cursor.
func (b *Buffer) insert(text string) {
	if s, e, ok := b.SelectionRange(); ok {
		b.Sel.Active = false
		b.apply(s.Line, s.Col, e.Line, e.Col, text)
		return
	}
	b.apply(b.Cursor.Line, b.Cursor.Col, b.Cursor.Line, b.Cursor.Col, text)
}

// InsertRune types one rune.
func (b *Buffer) InsertRune(r rune) {
	if b.UseTabs && r == '\t' {
		b.insert("\t")
		return
	}
	b.insert(string(r))
}

// InsertText inserts arbitrary text at the cursor (paste, completion accept).
func (b *Buffer) InsertText(text string) { b.insert(text) }

// InsertTab inserts spaces up to the next tab stop (or a tab character).
func (b *Buffer) InsertTab() {
	size := b.TabSize
	if size <= 0 {
		size = 4
	}
	if b.UseTabs {
		b.insert("\t")
		return
	}
	n := size - b.Cursor.Col%size
	b.insert(strings.Repeat(" ", n))
}

// leadingWhitespace returns the indentation of line.
func leadingWhitespace(line string) string {
	n := 0
	for _, r := range line {
		if r != ' ' && r != '\t' {
			break
		}
		n++
	}
	return string([]rune(line)[:n])
}

// InsertNewline splits the line and keeps the current indentation.
func (b *Buffer) InsertNewline() {
	line := ""
	if b.Cursor.Line < len(b.Doc.Lines) {
		line = b.Doc.Lines[b.Cursor.Line]
	}
	indent := core.RuneSubstr(leadingWhitespace(line), 0, b.Cursor.Col)
	b.insert("\n" + indent)
}

// Backspace deletes the selection or the rune before the cursor.
func (b *Buffer) Backspace() {
	if s, e, ok := b.SelectionRange(); ok {
		b.Sel.Active = false
		b.apply(s.Line, s.Col, e.Line, e.Col, "")
		return
	}
	p := b.Cursor
	switch {
	case p.Col > 0:
		b.apply(p.Line, p.Col-1, p.Line, p.Col, "")
	case p.Line > 0:
		prevLen := b.Doc.RuneLen(p.Line - 1)
		b.apply(p.Line-1, prevLen, p.Line, 0, "")
	}
}

// Delete removes the selection or the rune at the cursor.
func (b *Buffer) Delete() {
	if s, e, ok := b.SelectionRange(); ok {
		b.Sel.Active = false
		b.apply(s.Line, s.Col, e.Line, e.Col, "")
		return
	}
	p := b.Cursor
	n := b.Doc.RuneLen(p.Line)
	switch {
	case p.Col < n:
		b.apply(p.Line, p.Col, p.Line, p.Col+1, "")
	case p.Line < len(b.Doc.Lines)-1:
		b.apply(p.Line, p.Col, p.Line+1, 0, "")
	}
}

// CutSelection removes and returns the selected text.
func (b *Buffer) CutSelection() string {
	s, e, ok := b.SelectionRange()
	if !ok {
		return ""
	}
	text := b.SelectedText()
	b.Sel.Active = false
	b.apply(s.Line, s.Col, e.Line, e.Col, "")
	return text
}

// Undo reverts one history step.
func (b *Buffer) Undo() bool {
	p, ok := b.Hist.Undo(b.Doc)
	if ok {
		b.Sel.Active = false
		b.Cursor = p
		b.Cursor.Line, b.Cursor.Col = b.Doc.ClampPos(p.Line, p.Col)
		b.goalCol = -1
	}
	return ok
}

// Redo re-applies one undone step.
func (b *Buffer) Redo() bool {
	p, ok := b.Hist.Redo(b.Doc)
	if ok {
		b.Sel.Active = false
		b.Cursor = p
		b.Cursor.Line, b.Cursor.Col = b.Doc.ClampPos(p.Line, p.Col)
		b.goalCol = -1
	}
	return ok
}

// LineCount reports the number of lines.
func (b *Buffer) LineCount() int { return len(b.Doc.Lines) }

// Line returns line text, or "" when out of range.
func (b *Buffer) Line(i int) string {
	if i < 0 || i >= len(b.Doc.Lines) {
		return ""
	}
	return b.Doc.Lines[i]
}

// RuneLen returns the rune length of line i.
func (b *Buffer) RuneLen(i int) int { return b.Doc.RuneLen(i) }

// RuneCol converts a byte offset in line i to a rune column.
func (b *Buffer) RuneCol(line, byteOff int) int {
	if line < 0 || line >= len(b.Doc.Lines) {
		return 0
	}
	s := b.Doc.Lines[line]
	if byteOff > len(s) {
		byteOff = len(s)
	}
	return utf8.RuneCountInString(s[:byteOff])
}
