package editor

import "github.com/one-editor-new/one-editor-new/internal/core"

// BracketMatch describes a matching bracket pair, with both positions pointing
// at the bracket runes themselves.
type BracketMatch struct {
	Open, Close core.Pos
	OK          bool
}

// MatchBracketAt finds the matching bracket for the bracket at or just before
// pos. Opening brackets match forward, closing brackets match backward.
// Nesting is validated with a stack so crossing pairs such as "([)]" do not
// match.
func (b *Buffer) MatchBracketAt(pos core.Pos) BracketMatch {
	line := pos.Line
	if line < 0 || line >= len(b.Doc.Lines) {
		return BracketMatch{}
	}
	runes := []rune(b.Doc.Lines[line])
	col := pos.Col
	if col < 0 {
		col = 0
	}
	var at core.Pos
	var ch rune
	if col < len(runes) && isBracketRune(runes[col]) {
		at = core.Pos{Line: line, Col: col}
		ch = runes[col]
	} else if col > 0 && col-1 < len(runes) && isBracketRune(runes[col-1]) {
		at = core.Pos{Line: line, Col: col - 1}
		ch = runes[col-1]
	} else {
		return BracketMatch{}
	}
	if closer, ok := bracketOpener(ch); ok {
		stack := []rune{closer}
		for l := at.Line; l < len(b.Doc.Lines); l++ {
			rs := []rune(b.Doc.Lines[l])
			start := 0
			if l == at.Line {
				start = at.Col + 1
			}
			for i := start; i < len(rs); i++ {
				r := rs[i]
				if _, isOpen := bracketOpener(r); isOpen {
					c, _ := bracketOpener(r)
					stack = append(stack, c)
					continue
				}
				if isBracketRune(r) {
					if len(stack) == 0 || stack[len(stack)-1] != r {
						return BracketMatch{}
					}
					stack = stack[:len(stack)-1]
					if len(stack) == 0 {
						return BracketMatch{Open: at, Close: core.Pos{Line: l, Col: i}, OK: true}
					}
				}
			}
		}
		return BracketMatch{}
	}
	if opener, ok := bracketOpenerForCloser(ch); ok {
		stack := []rune{opener}
		for l := at.Line; l >= 0; l-- {
			rs := []rune(b.Doc.Lines[l])
			end := len(rs) - 1
			if l == at.Line {
				end = at.Col - 1
			}
			for i := end; i >= 0; i-- {
				r := rs[i]
				if _, isCloser := bracketOpenerForCloser(r); isCloser {
					o, _ := bracketOpenerForCloser(r)
					stack = append(stack, o)
					continue
				}
				if isBracketRune(r) {
					if len(stack) == 0 || stack[len(stack)-1] != r {
						return BracketMatch{}
					}
					stack = stack[:len(stack)-1]
					if len(stack) == 0 {
						return BracketMatch{Open: core.Pos{Line: l, Col: i}, Close: at, OK: true}
					}
				}
			}
		}
		return BracketMatch{}
	}
	return BracketMatch{}
}

func isBracketRune(r rune) bool {
	switch r {
	case '(', ')', '[', ']', '{', '}':
		return true
	}
	return false
}

func bracketOpener(r rune) (closer rune, ok bool) {
	switch r {
	case '(':
		return ')', true
	case '[':
		return ']', true
	case '{':
		return '}', true
	}
	return 0, false
}

func bracketOpenerForCloser(r rune) (opener rune, ok bool) {
	switch r {
	case ')':
		return '(', true
	case ']':
		return '[', true
	case '}':
		return '{', true
	}
	return 0, false
}

// JumpToMatchingBracket moves the primary cursor to the matching bracket
// (Ctrl+K M). The cursor may sit on a bracket or just after a closing bracket.
// It returns false when the cursor is not on a bracket or no match exists.
func (b *Buffer) JumpToMatchingBracket() bool {
	m := b.MatchBracketAt(b.Cursor)
	if !m.OK {
		return false
	}
	target := m.Open
	if b.Cursor == m.Open {
		target = m.Close
	} else if b.Cursor.Col > 0 && b.Cursor.Line == m.Close.Line && b.Cursor.Col == m.Close.Col+1 {
		target = m.Open
	}
	b.extra = nil
	b.SetCursor(target, false)
	return true
}
