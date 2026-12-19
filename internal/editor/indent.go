package editor

import (
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

// smartLineStart returns the column smart Home should move to: the first
// non-blank rune, or column 0 when the caret is already there.
func smartLineStart(line string, col int) int {
	runes := []rune(line)
	first := 0
	for first < len(runes) && (runes[first] == ' ' || runes[first] == '\t') {
		first++
	}
	if first == len(runes) {
		first = 0
	}
	if col == first {
		return 0
	}
	return first
}

func moveViewLineStart(v *CursorView, doc *core.Doc) {
	v.Pos.Col = smartLineStart(doc.Lines[v.Pos.Line], v.Pos.Col)
	v.GoalCol = -1
}

// indentUnit returns one indentation level under the buffer's settings.
func (b *Buffer) indentUnit() string {
	if b.UseTabs {
		return "\t"
	}
	size := b.TabSize
	if size <= 0 {
		size = 4
	}
	return strings.Repeat(" ", size)
}

// newlineIndent computes the indentation of the line created by Enter when it
// replaces [s, e). It copies the leading whitespace before s and adds one
// level after an opener when auto-indent is on.
func (b *Buffer) newlineIndent(s, e core.Pos, autoIndent, autoDedent bool) string {
	if s.Line < 0 || s.Line >= len(b.Doc.Lines) {
		return ""
	}
	line := []rune(b.Doc.Lines[s.Line])
	col := s.Col
	if col > len(line) {
		col = len(line)
	}
	prefix := string(line[:col])
	indent := leadingWhitespace(prefix)
	if autoIndent {
		trimmed := strings.TrimRight(prefix, " \t")
		if trimmed != "" {
			last := trimmed[len(trimmed)-1]
			switch last {
			case '{', '(', '[', ':':
				// Do not add a level when the opener is already followed by
				// the closer on the same line, or when the rest of the line
				// after the caret starts with a closer (the pair is inline).
				rest := strings.TrimLeft(string(line[col:]), " \t")
				if !(len(rest) > 0 && isHardCloser(rune(rest[0]))) {
					indent += b.indentUnit()
				}
			}
		}
	}
	return indent
}

// isHardCloser reports whether r is a closing bracket that triggers dedent.
func isHardCloser(r rune) bool { return r == '}' || r == ')' || r == ']' }

// dedentPrefix removes one indentation level from a whitespace-only prefix.
func (b *Buffer) dedentPrefix(prefix string) string {
	unit := b.indentUnit()
	if strings.HasSuffix(prefix, unit) {
		return prefix[:len(prefix)-len(unit)]
	}
	if unit == "\t" {
		if strings.HasSuffix(prefix, "    ") {
			return prefix[:len(prefix)-4]
		}
		return prefix
	}
	// Tabs may have been used before switching to spaces: drop one tab.
	if strings.HasSuffix(prefix, "\t") {
		return prefix[:len(prefix)-1]
	}
	// Partial indentation shorter than a level: remove up to len(unit) spaces.
	n := strings.LastIndexFunc(prefix, func(r rune) bool { return r != ' ' && r != '\t' })
	if n+1 < len(prefix) {
		spaces := len(prefix) - (n + 1)
		if spaces > len(unit) {
			spaces = len(unit)
		}
		return prefix[:len(prefix)-spaces]
	}
	return prefix
}

// shouldDedentCloser reports whether typing the closing bracket r at pos (with
// no selection) should dedent the current line first.
func (b *Buffer) shouldDedentCloser(pos core.Pos, r rune) bool {
	if !b.AutoDedent || !isHardCloser(r) {
		return false
	}
	if pos.Line < 0 || pos.Line >= len(b.Doc.Lines) {
		return false
	}
	line := []rune(b.Doc.Lines[pos.Line])
	if pos.Col > len(line) {
		return false
	}
	prefix := string(line[:pos.Col])
	if prefix == "" {
		return false
	}
	return strings.TrimSpace(prefix) == ""
}

// IndentInfo describes the indentation detected for a document.
type IndentInfo struct {
	Size    int
	UseTabs bool
	Found   bool
}

// DetectIndent guesses the indentation of lines. Tabs win when most indented
// lines use tabs; the space width is the most frequent positive indent or the
// greatest common divisor of observed indents, clamped to 1..16.
func DetectIndent(lines []string) IndentInfo {
	tabLines, spaceLines := 0, 0
	sizeCount := map[int]int{}
	var indents []int
	for i, line := range lines {
		if i >= 4000 {
			break
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		w := 0
		hasTab, hasSpace := false, false
		for _, r := range line {
			if r == ' ' {
				w++
				hasSpace = true
			} else if r == '\t' {
				w += 4 - w%4
				hasTab = true
			} else {
				break
			}
		}
		if hasTab {
			tabLines++
		} else if hasSpace {
			spaceLines++
		}
		if w > 0 && !hasTab {
			indents = append(indents, w)
			sizeCount[w]++
		}
	}
	if tabLines == 0 && spaceLines == 0 {
		return IndentInfo{}
	}
	if tabLines > spaceLines {
		return IndentInfo{Size: 4, UseTabs: true, Found: true}
	}
	if len(indents) == 0 {
		return IndentInfo{}
	}
	// Most common indent width is a good hint, but nested code only shows
	// multiples (4, 8, 12); use the GCD of all indents to recover the unit.
	g := 0
	for _, n := range indents {
		g = gcd(g, n)
	}
	if g < 1 || g > 16 {
		g = 4
	}
	// Prefer the smallest frequent indent when the GCD collapses to 1
	// (alignment spaces).
	if g == 1 {
		bestW, bestN := 4, 0
		for w := 2; w <= 8; w++ {
			if sizeCount[w] > bestN {
				bestW, bestN = w, sizeCount[w]
			}
		}
		g = bestW
	}
	return IndentInfo{Size: g, UseTabs: false, Found: true}
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// ApplyIndent sets TabSize/UseTabs on the buffer.
func (b *Buffer) ApplyIndent(info IndentInfo, fallbackSize int, fallbackTabs bool) {
	if info.Found {
		b.TabSize = info.Size
		b.UseTabs = info.UseTabs
		return
	}
	if fallbackSize < 1 || fallbackSize > 16 {
		fallbackSize = 4
	}
	b.TabSize = fallbackSize
	b.UseTabs = fallbackTabs
}

// TabWidthAt returns the number of cells the tab at display column w spans.
func TabWidthAt(w, tabSize int) int {
	if tabSize <= 0 {
		tabSize = 4
	}
	return tabSize - w%tabSize
}
