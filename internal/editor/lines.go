package editor

import (
	"strings"
	"unicode"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

// collapseForLineOp drops secondary cursors before a line operation, matching
// ttt's behaviour for duplicate/delete/join/sort where multi-cursor semantics
// are ambiguous.
func (b *Buffer) collapseForLineOp() {
	if len(b.extra) > 0 {
		b.CollapseCursors()
	}
}

// selectedLineRange returns the inclusive line range covered by the primary
// selection. A selection ending at column 0 of a later line excludes that
// line.
func (b *Buffer) selectedLineRange() (start, end int, hasSel bool) {
	s, e, ok := b.SelectionRange()
	if !ok {
		return 0, 0, false
	}
	start, end = s.Line, e.Line
	if e.Col == 0 && end > start {
		end--
	}
	start = b.Doc.ClampLine(start)
	end = b.Doc.ClampLine(end)
	if end < start {
		end = start
	}
	return start, end, true
}

// lineRange returns the selected line range, or the whole file excluding a
// trailing empty line.
func (b *Buffer) lineRange() (start, end int) {
	if s, e, ok := b.selectedLineRange(); ok {
		return s, e
	}
	end = len(b.Doc.Lines) - 1
	if end > 0 && b.Doc.Lines[end] == "" {
		end--
	}
	return 0, end
}

// replaceLineBlock replaces lines [start..end] with repl and records one undo
// step. It returns true when the document changed.
func (b *Buffer) replaceLineBlock(start, end int, repl []string) bool {
	if start < 0 || end >= len(b.Doc.Lines) || start > end {
		return false
	}
	oldText := strings.Join(b.Doc.Lines[start:end+1], "\n")
	newText := strings.Join(repl, "\n")
	if oldText == newText {
		return false
	}
	return b.ApplyEdits([]Edit{{
		Start: core.Pos{Line: start, Col: 0},
		End:   core.Pos{Line: end, Col: b.Doc.RuneLen(end)},
		Text:  newText,
	}})
}

// MoveLineUp moves the current line or selected lines up by one, keeping the
// cursor and selection attached to the moved block.
func (b *Buffer) MoveLineUp() bool { return b.MoveLines(-1) }

// MoveLineDown moves the current line or selected lines down by one.
func (b *Buffer) MoveLineDown() bool { return b.MoveLines(1) }

// MoveLines moves the current line or selected lines by delta (-1 or +1).
func (b *Buffer) MoveLines(delta int) bool {
	if delta == 0 {
		return false
	}
	b.collapseForLineOp()
	start, end, hasSel := b.selectedLineRange()
	if !hasSel {
		start, end = b.Cursor.Line, b.Cursor.Line
	}
	n := len(b.Doc.Lines)
	if delta < 0 && start == 0 {
		return false
	}
	if delta > 0 && end == n-1 {
		return false
	}
	views := b.views()
	var replaceStart, replaceEnd int
	var repl []string
	if delta < 0 {
		replaceStart, replaceEnd = start-1, end
		repl = make([]string, 0, end-start+2)
		repl = append(repl, b.Doc.Lines[start:end+1]...)
		repl = append(repl, b.Doc.Lines[start-1])
	} else {
		replaceStart, replaceEnd = start, end+1
		repl = make([]string, 0, end-start+2)
		repl = append(repl, b.Doc.Lines[end+1])
		repl = append(repl, b.Doc.Lines[start:end+1]...)
	}
	if !b.replaceLineBlock(replaceStart, replaceEnd, repl) {
		return false
	}
	// Shift the views with the moved block.
	v := views[0]
	v.Pos.Line += delta
	v.Pos.Col = min(v.Pos.Col, b.Doc.RuneLen(v.Pos.Line))
	if v.Sel.Active {
		v.Sel.Anchor.Line += delta
		ancLine := min(max(v.Sel.Anchor.Line, 0), len(b.Doc.Lines)-1)
		v.Sel.Anchor.Line = ancLine
		v.Sel.Anchor.Col = min(v.Sel.Anchor.Col, b.Doc.RuneLen(ancLine))
	}
	v.GoalCol = -1
	b.folds = nil
	b.setViews([]CursorView{v})
	return true
}

// DuplicateLine copies the current line or selected lines below themselves.
func (b *Buffer) DuplicateLine() bool {
	b.collapseForLineOp()
	start, end, hasSel := b.selectedLineRange()
	if !hasSel {
		start, end = b.Cursor.Line, b.Cursor.Line
	}
	block := make([]string, end-start+1)
	copy(block, b.Doc.Lines[start:end+1])
	text := "\n" + strings.Join(block, "\n")
	views := b.views()
	if !b.ApplyEdits([]Edit{{
		Start: core.Pos{Line: end, Col: b.Doc.RuneLen(end)},
		End:   core.Pos{Line: end, Col: b.Doc.RuneLen(end)},
		Text:  text,
	}}) {
		return false
	}
	blockSize := end - start + 1
	v := views[0]
	v.Pos.Line += blockSize
	v.Pos.Col = min(v.Pos.Col, b.Doc.RuneLen(v.Pos.Line))
	if v.Sel.Active {
		v.Sel.Anchor.Line += blockSize
		v.Sel.Anchor.Line = min(max(v.Sel.Anchor.Line, 0), len(b.Doc.Lines)-1)
		v.Sel.Anchor.Col = min(v.Sel.Anchor.Col, b.Doc.RuneLen(v.Sel.Anchor.Line))
	}
	b.setViews([]CursorView{v})
	return true
}

// DeleteLine removes the current line or selected lines.
func (b *Buffer) DeleteLine() bool {
	b.collapseForLineOp()
	start, end, hasSel := b.selectedLineRange()
	if !hasSel {
		start, end = b.Cursor.Line, b.Cursor.Line
	}
	n := len(b.Doc.Lines)
	var edit Edit
	switch {
	case start == 0 && end == n-1:
		// Whole document: leave one empty line.
		edit = Edit{
			Start: core.Pos{Line: 0, Col: 0},
			End:   core.Pos{Line: n - 1, Col: b.Doc.RuneLen(n - 1)},
			Text:  "",
		}
	case end == n-1:
		// Deleting the tail: also remove the newline before the block.
		edit = Edit{
			Start: core.Pos{Line: start - 1, Col: b.Doc.RuneLen(start - 1)},
			End:   core.Pos{Line: end, Col: b.Doc.RuneLen(end)},
			Text:  "",
		}
	default:
		edit = Edit{
			Start: core.Pos{Line: start, Col: 0},
			End:   core.Pos{Line: end + 1, Col: 0},
			Text:  "",
		}
	}
	if !b.ApplyEdits([]Edit{edit}) {
		return false
	}
	line := min(start, len(b.Doc.Lines)-1)
	b.Cursor = core.Pos{Line: line, Col: 0}
	b.Sel.Active = false
	b.goalCol = -1
	return true
}

// InsertLineBelow inserts an empty line below the current line (Ctrl+Enter).
func (b *Buffer) InsertLineBelow() bool {
	b.collapseForLineOp()
	views := b.views()
	line := views[0].Pos.Line
	if !b.ApplyEdits([]Edit{{
		Start: core.Pos{Line: line, Col: b.Doc.RuneLen(line)},
		End:   core.Pos{Line: line, Col: b.Doc.RuneLen(line)},
		Text:  "\n",
	}}) {
		return false
	}
	v := CursorView{Pos: core.Pos{Line: line + 1, Col: 0}, GoalCol: -1}
	b.setViews([]CursorView{v})
	return true
}

// InsertLineAbove inserts an empty line above the current line.
func (b *Buffer) InsertLineAbove() bool {
	b.collapseForLineOp()
	views := b.views()
	line := views[0].Pos.Line
	if !b.ApplyEdits([]Edit{{
		Start: core.Pos{Line: line, Col: 0},
		End:   core.Pos{Line: line, Col: 0},
		Text:  "\n",
	}}) {
		return false
	}
	v := CursorView{Pos: core.Pos{Line: line, Col: 0}, GoalCol: -1}
	b.setViews([]CursorView{v})
	return true
}

// joinTwo joins line idx with idx+1 following ttt's rule: the next line is
// left-trimmed and a single space is inserted when both sides are non-empty
// and the current line does not already end with a space. It returns the
// column where the join happened.
func joinTwo(lines []string, idx int) (string, int) {
	current := lines[idx]
	next := lines[idx+1]
	trimmed := strings.TrimLeftFunc(next, unicode.IsSpace)
	sep := ""
	if len([]rune(current)) > 0 && trimmed != "" && !strings.HasSuffix(current, " ") {
		sep = " "
	}
	return current + sep + trimmed, len([]rune(current))
}

// JoinLines joins the current line with the next line, or joins all lines in
// the selected range into the first one (Ctrl+K J).
func (b *Buffer) JoinLines() bool {
	b.collapseForLineOp()
	start, end, hasSel := b.selectedLineRange()
	views := b.views()
	if !hasSel {
		start, end = b.Cursor.Line, b.Cursor.Line
		if start >= len(b.Doc.Lines)-1 {
			return false
		}
		end = start
	}
	if start > end {
		return false
	}
	if start >= len(b.Doc.Lines)-1 {
		return false
	}
	if end > len(b.Doc.Lines)-1 {
		end = len(b.Doc.Lines) - 1
	}
	// Repeatedly join line `start` with its successor so the whole range
	// collapses into the first line. With no selection a single join is done;
	// a selection spanning one line only has nothing to join.
	joinCol := 0
	count := end - start
	if !hasSel {
		count = 1
	}
	if count <= 0 {
		return false
	}
	for k := 0; k < count; k++ {
		cur := b.Doc.Lines[start]
		nextLine := b.Doc.Lines[start+1]
		trimmed := strings.TrimLeftFunc(nextLine, unicode.IsSpace)
		sep := ""
		if len([]rune(cur)) > 0 && trimmed != "" && !strings.HasSuffix(cur, " ") {
			sep = " "
		}
		if k == 0 {
			joinCol = len([]rune(cur))
		}
		b.ApplyEdits([]Edit{{
			Start: core.Pos{Line: start, Col: b.Doc.RuneLen(start)},
			End:   core.Pos{Line: start + 1, Col: b.Doc.RuneLen(start + 1)},
			Text:  sep + trimmed,
		}})
	}
	v := views[0]
	v.Sel.Active = false
	if hasSel {
		v.Pos.Line = start
		lineLen := b.Doc.RuneLen(start)
		if v.Pos.Col > lineLen {
			v.Pos.Col = lineLen
		}
	} else {
		v.Pos = core.Pos{Line: start, Col: joinCol}
	}
	v.GoalCol = -1
	b.setViews([]CursorView{v})
	return true
}
