package editor

import (
	"regexp"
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

// FindOptions controls buffer search.
type FindOptions struct {
	// CaseSensitive matches case-sensitively. When false the query uses
	// smart-case: an all-lower-case query ignores case, any upper-case rune
	// makes it case-sensitive.
	CaseSensitive bool
	// Regex treats the query as a Go regular expression matched per line.
	Regex bool
}

// smartCaseSensitive reports whether query should match case-sensitively
// under the given options.
func (o FindOptions) smartCaseSensitive(query string) bool {
	if o.CaseSensitive || o.Regex {
		return true
	}
	return FindSmartCase(query)
}

// FindQuery finds every match of query in lines according to opts. Matches are
// returned in document order; columns are rune indices with End exclusive.
// Regex matches are non-overlapping per line.
func FindInLines(lines []string, query string, opts FindOptions) []Match {
	return FindRangeInLines(lines, query, opts, 0, len(lines))
}

// FindRangeInLines searches lines[startLine:endLine) and returns absolute line
// indices. An invalid regex or an empty query yields no matches.
func FindRangeInLines(lines []string, query string, opts FindOptions, startLine, endLine int) []Match {
	if query == "" {
		return nil
	}
	if startLine < 0 {
		startLine = 0
	}
	if endLine > len(lines) {
		endLine = len(lines)
	}
	if startLine >= endLine {
		return nil
	}
	if opts.Regex {
		re, err := compileLineRegex(query, opts.CaseSensitive)
		if err != nil {
			return nil
		}
		var out []Match
		for li := startLine; li < endLine; li++ {
			line := lines[li]
			locs := re.FindAllStringIndex(line, -1)
			for _, loc := range locs {
				if loc[0] == loc[1] {
					// Zero-width matches cannot be replaced sensibly.
					continue
				}
				out = append(out, Match{
					Line:  li,
					Start: runeColAtByte(line, loc[0]),
					End:   runeColAtByte(line, loc[1]),
				})
			}
		}
		return out
	}
	qr := []rune(query)
	caseSensitive := opts.smartCaseSensitive(query)
	if !caseSensitive {
		for i := range qr {
			qr[i] = unicode.ToLower(qr[i])
		}
	}
	var out []Match
	for li := startLine; li < endLine; li++ {
		lr := []rune(lines[li])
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

// compileLineRegex compiles query for per-line matching. When caseSensitive
// is false the (?i) flag is added unless the pattern already sets flags; the
// smart-case rule is applied by the caller for literal search only, regex
// search defaults to case-sensitive unless the user disables "Aa".
func compileLineRegex(query string, caseSensitive bool) (*regexp.Regexp, error) {
	pat := query
	if !caseSensitive && !strings.HasPrefix(pat, "(?") {
		pat = "(?i)" + pat
	}
	return regexp.Compile(pat)
}

func runeColAtByte(s string, off int) int {
	if off <= 0 {
		return 0
	}
	if off > len(s) {
		off = len(s)
	}
	n := 0
	for i := range s {
		if i >= off {
			break
		}
		n++
	}
	return n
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
// buffer using smart-case, in document order. Matching is single-line.
func (b *Buffer) FindAll(query string) []Match {
	return FindInLines(b.Doc.Lines, query, FindOptions{})
}

// FindWithOptions searches the buffer with explicit options.
func (b *Buffer) FindWithOptions(query string, opts FindOptions) []Match {
	return FindInLines(b.Doc.Lines, query, opts)
}

// ReplaceTextFor computes the replacement text for match m under opts. For
// regex search, replacement may reference capture groups with $1, ${name} or
// $0. An invalid replacement template yields the literal replacement.
func ReplaceTextFor(line, query, replacement string, opts FindOptions, m Match) string {
	if !opts.Regex {
		return replacement
	}
	re, err := compileLineRegex(query, opts.CaseSensitive)
	if err != nil {
		return replacement
	}
	runes := []rune(line)
	if m.Start < 0 || m.End > len(runes) || m.Start > m.End {
		return replacement
	}
	startByte := len(string(runes[:m.Start]))
	endByte := len(string(runes[:m.End]))
	locs := re.FindAllStringSubmatchIndex(line, -1)
	for _, loc := range locs {
		if loc[0] == startByte && loc[1] == endByte {
			return string(re.ExpandString(nil, replacement, line, loc))
		}
	}
	return replacement
}

// Find returns the next match starting at or after pos (wrapping around when
// wrap is set). It is used by F3 / Shift+F3.
func (b *Buffer) FindNext(query string, opts FindOptions, pos core.Pos, wrap bool) (Match, bool) {
	matches := b.FindWithOptions(query, opts)
	if len(matches) == 0 {
		return Match{}, false
	}
	for _, m := range matches {
		if m.Line > pos.Line || (m.Line == pos.Line && m.Start >= pos.Col) {
			return m, true
		}
	}
	if wrap {
		return matches[0], true
	}
	return Match{}, false
}

// FindPrev returns the previous match ending at or before pos (wrapping around
// when wrap is set).
func (b *Buffer) FindPrev(query string, opts FindOptions, pos core.Pos, wrap bool) (Match, bool) {
	matches := b.FindWithOptions(query, opts)
	if len(matches) == 0 {
		return Match{}, false
	}
	for i := len(matches) - 1; i >= 0; i-- {
		m := matches[i]
		if m.Line < pos.Line || (m.Line == pos.Line && m.End <= pos.Col) || (m.Line == pos.Line && m.Start < pos.Col) {
			return m, true
		}
	}
	if wrap {
		return matches[len(matches)-1], true
	}
	return Match{}, false
}

// ReplaceMatchWith replaces match m with the replacement text computed for
// query/opts as one undo step.
func (b *Buffer) ReplaceMatchWith(m Match, query, replacement string, opts FindOptions) bool {
	if m.Line < 0 || m.Line >= len(b.Doc.Lines) {
		return false
	}
	line := b.Doc.Lines[m.Line]
	text := ReplaceTextFor(line, query, replacement, opts, m)
	b.Sel.Active = false
	b.apply(m.Line, m.Start, m.Line, m.End, text)
	return true
}

// ReplaceAllWith replaces every match of query as a single undo step and
// returns how many matches were replaced.
func (b *Buffer) ReplaceAllWith(query, replacement string, opts FindOptions) int {
	matches := b.FindWithOptions(query, opts)
	if len(matches) == 0 {
		return 0
	}
	clean := make([]Match, 0, len(matches))
	for _, m := range matches {
		if m.Line < 0 || m.Line >= len(b.Doc.Lines) || m.Start < 0 || m.End > b.Doc.RuneLen(m.Line) || m.Start >= m.End {
			continue
		}
		clean = append(clean, m)
	}
	if len(clean) == 0 {
		return 0
	}
	edits := make([]Edit, 0, len(clean))
	for _, m := range clean {
		text := ReplaceTextFor(b.Doc.Lines[m.Line], query, replacement, opts, m)
		edits = append(edits, Edit{
			Start: core.Pos{Line: m.Line, Col: m.Start},
			End:   core.Pos{Line: m.Line, Col: m.End},
			Text:  text,
		})
	}
	norm := sortedUniqueEdits(edits, b.Doc)
	if len(norm) == 0 {
		return 0
	}
	b.applySortedEdits(norm)
	b.extra = nil
	return len(norm)
}

// SelectRange selects [(sl, sc), (el, ec)) with the cursor at the end. It does
// not modify the document.
func (b *Buffer) SelectRange(sl, sc, el, ec int) {
	sl, sc = b.Doc.ClampPos(sl, sc)
	el, ec = b.Doc.ClampPos(el, ec)
	b.extra = nil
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
