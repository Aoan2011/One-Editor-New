package editor

import "github.com/one-editor-new/one-editor-new/internal/core"

// closingFor maps opener runes to their closer. Quotes close themselves.
var closingFor = map[rune]rune{
	'(': ')', '[': ']', '{': '}',
	'"': '"', '\'': '\'', '`': '`',
}

func isCloser(r rune) bool {
	return r == ')' || r == ']' || r == '}' || r == '"' || r == '\'' || r == '`'
}

func isWordRune(r rune) bool {
	return r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// InsertSmart types r with bracket and quote pairing:
//   - typing a closer that already sits at the caret just steps over it;
//   - typing an opener inserts the pair and keeps the caret inside;
//   - quotes skip pairing when they would wrap an existing word (apostrophes,
//     adding quotes around a word).
func (b *Buffer) InsertSmart(r rune) {
	if len(b.extra) > 0 {
		b.multiInsertSmart(r)
		return
	}
	if b.HasSelection() {
		if b.AutoClose && b.wrapSelections(r) {
			return
		}
		b.InsertRune(r)
		return
	}
	if !b.AutoClose {
		b.InsertRune(r)
		return
	}
	cur := b.Cursor
	runes := []rune(b.Line(cur.Line))
	var prev, next rune
	if cur.Col > 0 && cur.Col-1 < len(runes) {
		prev = runes[cur.Col-1]
	}
	if cur.Col < len(runes) {
		next = runes[cur.Col]
	}
	if isCloser(r) && next == r {
		b.MoveRight(false)
		return
	}
	if b.shouldDedentCloser(cur, r) {
		prefix := core.RuneSubstr(b.Line(cur.Line), 0, cur.Col)
		if reduced := b.dedentPrefix(prefix); reduced != prefix {
			b.apply(cur.Line, 0, cur.Line, cur.Col, reduced+string(r))
			return
		}
	}
	closer, isOpener := closingFor[r]
	if !isOpener {
		b.InsertRune(r)
		return
	}
	quote := r == '"' || r == '\'' || r == '`'
	if quote && (isWordRune(prev) || isWordRune(next)) {
		b.InsertRune(r)
		return
	}
	line, col := cur.Line, cur.Col
	b.InsertRune(r)
	b.InsertRune(closer)
	b.MoveTo(line, col+1, false)
	b.Hist.BreakTyping()
}

// BackspaceSmart deletes an empty pair "()" / "{}" / "[]" / quotes together;
// otherwise it behaves like Backspace.
func (b *Buffer) BackspaceSmart() {
	if len(b.extra) > 0 {
		b.multiBackspaceSmart()
		return
	}
	if !b.HasSelection() {
		cur := b.Cursor
		runes := []rune(b.Line(cur.Line))
		if cur.Col > 0 && cur.Col < len(runes) {
			prev, next := runes[cur.Col-1], runes[cur.Col]
			if closer, ok := closingFor[prev]; ok && closer == next {
				b.MoveTo(cur.Line, cur.Col-1, false)
				b.MoveTo(cur.Line, cur.Col+1, true)
				b.InsertText("")
				b.Hist.BreakTyping()
				return
			}
		}
	}
	b.Backspace()
}
