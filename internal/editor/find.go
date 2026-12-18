package editor

import (
	"strings"
	"unicode"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

// Match is one non-overlapping occurrence of a find query inside a line.
// Columns are rune indices and End is exclusive.
type Match struct {
	Line       int
	Start, End int
}

// FindSmartCase reports whether query should be matched case-sensitively: any
// upper-case rune turns it on.
func FindSmartCase(query string) bool {
	for _, r := range query {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// FindAll returns every non-overlapping literal occurrence of query in the
// buffer, in document order. Matching is single-line; an all-lower-case query
// ignores case, any upper-case rune makes it case-sensitive.
func (b *Buffer) FindAll(query string) []Match {
	qr := []rune(query)
	if len(qr) == 0 {
		return nil
	}
	caseSensitive := FindSmartCase(query)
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

// SelectRange selects [(sl, sc), (el, ec)) with the cursor at the end. It does
// not modify the document.
func (b *Buffer) SelectRange(sl, sc, el, ec int) {
	sl, sc = b.Doc.ClampPos(sl, sc)
	el, ec = b.Doc.ClampPos(el, ec)
	b.Sel = Selection{Active: true, Anchor: core.Pos{Line: sl, Col: sc}}
	b.Cursor = core.Pos{Line: el, Col: ec}
	b.goalCol = -1
	b.Hist.BreakTyping()
}

// ReplaceMatch replaces the text covered by m with text as one undo step.
func (b *Buffer) ReplaceMatch(m Match, text string) {
	b.Sel.Active = false
	b.apply(m.Line, m.Start, m.Line, m.End, text)
}

// ReplaceMatches replaces every match with text and returns how many were
// replaced. Matches must be sorted in document order and refer to the current
// document; invalid or overlapping entries are skipped. All replacements are
// recorded as a single undo step.
func (b *Buffer) ReplaceMatches(matches []Match, text string) int {
	clean := make([]Match, 0, len(matches))
	for _, m := range matches {
		if m.Line < 0 || m.Line >= len(b.Doc.Lines) {
			continue
		}
		if m.Start < 0 || m.End > b.Doc.RuneLen(m.Line) || m.Start >= m.End {
			continue
		}
		if n := len(clean); n > 0 {
			prev := clean[n-1]
			if m.Line < prev.Line || (m.Line == prev.Line && m.Start < prev.End) {
				continue
			}
		}
		clean = append(clean, m)
	}
	if len(clean) == 0 {
		return 0
	}
	first, last := clean[0], clean[len(clean)-1]
	var sb strings.Builder
	curLine, curCol := first.Line, first.Start
	for _, m := range clean {
		sb.WriteString(b.textBetween(curLine, curCol, m.Line, m.Start))
		sb.WriteString(text)
		curLine, curCol = m.Line, m.End
	}
	b.Sel.Active = false
	b.apply(first.Line, first.Start, last.Line, last.End, sb.String())
	return len(clean)
}

// textBetween returns the document text in [(sl, sc), (el, ec)).
func (b *Buffer) textBetween(sl, sc, el, ec int) string {
	if sl == el {
		return core.RuneSubstr(b.Doc.Lines[sl], sc, ec)
	}
	var sb strings.Builder
	sb.WriteString(core.RuneSubstr(b.Doc.Lines[sl], sc, b.Doc.RuneLen(sl)))
	for l := sl + 1; l < el; l++ {
		sb.WriteByte('\n')
		sb.WriteString(b.Doc.Lines[l])
	}
	sb.WriteByte('\n')
	sb.WriteString(core.RuneSubstr(b.Doc.Lines[el], 0, ec))
	return sb.String()
}
