package editor

import (
	"unicode"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

func wordClass(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return 0
	case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
		return 1
	default:
		return 2
	}
}

// wordRight returns the next word boundary to the right of col.
func wordRight(runes []rune, col int) int {
	if col >= len(runes) {
		return len(runes)
	}
	cls := wordClass(runes[col])
	i := col
	if cls == 0 {
		for i < len(runes) && wordClass(runes[i]) == 0 {
			i++
		}
		return i
	}
	if cls == 2 {
		return i + 1
	}
	for i < len(runes) && wordClass(runes[i]) == 1 {
		i++
	}
	return i
}

// wordLeft returns the previous word boundary to the left of col.
func wordLeft(runes []rune, col int) int {
	if col <= 0 {
		return 0
	}
	i := col - 1
	for i >= 0 && wordClass(runes[i]) == 0 {
		i--
	}
	if i < 0 {
		return 0
	}
	cls := wordClass(runes[i])
	if cls == 1 {
		for i > 0 && wordClass(runes[i-1]) == 1 {
			i--
		}
	}
	return i
}

// nextLinePos returns the first position of the next line, if any.
func (b *Buffer) wordPosRight(p core.Pos) core.Pos {
	runes := []rune(b.Line(p.Line))
	if p.Col >= len(runes) {
		if p.Line < len(b.Doc.Lines)-1 {
			return core.Pos{Line: p.Line + 1, Col: 0}
		}
		return core.Pos{Line: p.Line, Col: len(runes)}
	}
	return core.Pos{Line: p.Line, Col: wordRight(runes, p.Col)}
}

func (b *Buffer) wordPosLeft(p core.Pos) core.Pos {
	if p.Col == 0 {
		if p.Line > 0 {
			return core.Pos{Line: p.Line - 1, Col: b.Doc.RuneLen(p.Line - 1)}
		}
		return core.Pos{Line: 0, Col: 0}
	}
	runes := []rune(b.Line(p.Line))
	return core.Pos{Line: p.Line, Col: wordLeft(runes, p.Col)}
}

func (b *Buffer) moveWordViews(extend bool, right bool) {
	if len(b.extra) > 0 {
		b.moveViews(func(v *CursorView) {
			beginSelect(v, extend)
			if right {
				v.Pos = b.wordPosRight(v.Pos)
			} else {
				v.Pos = b.wordPosLeft(v.Pos)
			}
			v.GoalCol = -1
		})
		return
	}
	p := b.Cursor
	if right {
		p = b.wordPosRight(p)
	} else {
		p = b.wordPosLeft(p)
	}
	b.SetCursor(p, extend)
}

// MoveWordLeft moves every cursor to the previous word boundary.
func (b *Buffer) MoveWordLeft(extend bool) { b.moveWordViews(extend, false) }

// MoveWordRight moves every cursor to the next word boundary.
func (b *Buffer) MoveWordRight(extend bool) { b.moveWordViews(extend, true) }

// SelectCharLeft extends or shrinks every cursor's selection by one rune to
// the left.
func (b *Buffer) SelectCharLeft() { b.MoveLeft(true) }

// SelectCharRight extends or shrinks every cursor's selection by one rune to
// the right.
func (b *Buffer) SelectCharRight() { b.MoveRight(true) }

func (b *Buffer) deleteWordViews(left bool) bool {
	views := b.normalizeViews(b.views())
	ves := make([]viewEdit, 0, len(views))
	for i, v := range views {
		s, e, hasSel := viewRange(v)
		if hasSel {
			ves = append(ves, viewEdit{view: i, edit: Edit{Start: s, End: e, Text: ""}, caret: -1})
			continue
		}
		if left {
			s = b.wordPosLeft(v.Pos)
			e = v.Pos
		} else {
			s = v.Pos
			e = b.wordPosRight(v.Pos)
		}
		if s == e {
			continue
		}
		ves = append(ves, viewEdit{view: i, edit: Edit{Start: s, End: e, Text: ""}, caret: -1})
	}
	if len(ves) == 0 {
		return false
	}
	b.setViews(b.applyViewEdits(views, ves))
	return true
}

// DeleteWordLeft deletes the word before every cursor (Alt+Backspace).
func (b *Buffer) DeleteWordLeft() bool { return b.deleteWordViews(true) }

// DeleteWordRight deletes the word after every cursor (Alt+Delete /
// Ctrl+Delete).
func (b *Buffer) DeleteWordRight() bool { return b.deleteWordViews(false) }

func (b *Buffer) moveToFileEnd() core.Pos {
	last := len(b.Doc.Lines) - 1
	return core.Pos{Line: last, Col: b.Doc.RuneLen(last)}
}

// MoveToFileStart moves every cursor to line 1, column 0.
func (b *Buffer) MoveToFileStart(extend bool) {
	if len(b.extra) > 0 {
		b.moveViews(func(v *CursorView) {
			beginSelect(v, extend)
			v.Pos = core.Pos{Line: 0, Col: 0}
			v.GoalCol = -1
		})
		return
	}
	b.SetCursor(core.Pos{Line: 0, Col: 0}, extend)
}

// MoveToFileEnd moves every cursor to the end of the document.
func (b *Buffer) MoveToFileEnd(extend bool) {
	if len(b.extra) > 0 {
		b.moveViews(func(v *CursorView) {
			beginSelect(v, extend)
			v.Pos = b.moveToFileEnd()
			v.GoalCol = -1
		})
		return
	}
	b.SetCursor(b.moveToFileEnd(), extend)
}

// SelectToLineStart extends the selection to column 0.
func (b *Buffer) SelectToLineStart() { b.MoveToLineStartHard(true) }

// SelectToLineEnd extends the selection to the end of the line.
func (b *Buffer) SelectToLineEnd() { b.MoveToLineEnd(true) }

// GoToLine moves the primary cursor to a 1-based line and clamps it to the
// document. Columns are clamped to the line length. It returns the 0-based
// line reached and whether the requested line was in range.
func (b *Buffer) GoToLine(line1 int) (int, bool) {
	ok := line1 >= 1 && line1 <= len(b.Doc.Lines)
	if line1 < 1 {
		line1 = 1
	}
	line := min(line1-1, len(b.Doc.Lines)-1)
	b.extra = nil
	b.UnfoldLine(line)
	b.SetCursor(core.Pos{Line: line, Col: 0}, false)
	return line, ok
}
