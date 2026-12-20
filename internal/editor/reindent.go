package editor

import (
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

// normalizeIndentTabSize clamps a target indentation width to 1..16, using 4
// when the value is not positive.
func normalizeIndentTabSize(tabSize int) int {
	if tabSize <= 0 {
		return 4
	}
	if tabSize > 16 {
		return 16
	}
	return tabSize
}

// SetIndent sets b.UseTabs/b.TabSize without modifying text and reports
// whether anything changed. tabSize is clamped to 1..16 (default 4).
func (b *Buffer) SetIndent(useTabs bool, tabSize int) bool {
	size := normalizeIndentTabSize(tabSize)
	if b.UseTabs == useTabs && b.TabSize == size {
		return false
	}
	b.UseTabs = useTabs
	b.TabSize = size
	return true
}

// indentScan describes the leading whitespace of one line.
type indentScan struct {
	width     int  // display columns; tabs advance to the next tab stop
	spaces    int  // number of leading space runes
	runes     int  // number of leading whitespace runes
	bytes     int  // byte length of the leading whitespace
	hasTab    bool // leading whitespace contains a tab
	startsTab bool // the line's first rune is a tab
	blank     bool // the line is empty or whitespace-only
}

// scanLeadingIndent measures the leading spaces and tabs of line. Tabs expand
// to tab stops of tabSize columns, matching the editor's display width.
func scanLeadingIndent(line string, tabSize int) indentScan {
	var s indentScan
	for s.bytes < len(line) {
		switch line[s.bytes] {
		case ' ':
			s.width++
			s.spaces++
		case '\t':
			if s.bytes == 0 {
				s.startsTab = true
			}
			s.hasTab = true
			s.width += TabWidthAt(s.width, tabSize)
		default:
			return s
		}
		s.bytes++
		s.runes++
	}
	s.blank = true
	return s
}

// renderIndent renders width columns of indentation. With useTabs each full
// tabSize columns becomes a tab and the remainder becomes spaces.
func renderIndent(width int, useTabs bool, tabSize int) string {
	if width <= 0 {
		return ""
	}
	if !useTabs {
		return strings.Repeat(" ", width)
	}
	tabs := width / tabSize
	spaces := width % tabSize
	return strings.Repeat("\t", tabs) + strings.Repeat(" ", spaces)
}

// Reindent converts the leading whitespace of the selected lines (or the whole
// document when nothing is selected) to the target indentation settings:
// useTabs=false uses spaces with tabSize columns per level, useTabs=true uses
// tab characters for each full level plus spaces for any remainder. Existing
// leading tabs are measured using b.TabSize (4 when b.TabSize <= 0) and expand
// to tab stops. Whitespace-only lines become empty. Lines without leading
// whitespace are left alone, and the trailing text of non-blank lines is not
// touched.
//
// The conversion rule is:
//   - oldWidth is the display width of the line's leading whitespace.
//   - oldUnit is the source tab size when any indented non-blank line in the
//     range starts with a tab; otherwise it is the smallest positive leading
//     space count among indented non-blank lines in the range, falling back to
//     the source tab size.
//   - levels = oldWidth / oldUnit, remainder = oldWidth % oldUnit.
//   - newWidth = levels * targetTabSize + remainder.
//   - newWidth is rendered as tabs plus spaces when useTabs is true, else as
//     spaces only.
//
// The whole change is one undo step. The cursor stays on its line with the
// same offset inside the non-blank content when possible (clamped to the new
// line length); the selection and secondary cursors are cleared. The buffer's
// own UseTabs/TabSize are not changed (see SetIndent). Reindent returns the
// number of lines whose leading whitespace changed. It returns 0, records no
// history entry and leaves the cursor/selection untouched when nothing
// changes. The target tabSize is clamped to 1..16 (default 4).
func (b *Buffer) Reindent(useTabs bool, tabSize int) int {
	if b.Doc == nil || len(b.Doc.Lines) == 0 {
		return 0
	}
	targetTab := normalizeIndentTabSize(tabSize)
	sourceTab := b.TabSize
	if sourceTab <= 0 {
		sourceTab = 4
	}

	start, end, hasSel := b.selectedLineRange()
	if !hasSel {
		start, end = 0, len(b.Doc.Lines)-1
	}
	start = b.Doc.ClampLine(start)
	end = b.Doc.ClampLine(end)
	if end < start {
		end = start
	}

	count := end - start + 1
	scans := make([]indentScan, count)
	for i := 0; i < count; i++ {
		scans[i] = scanLeadingIndent(b.Doc.Lines[start+i], sourceTab)
	}

	// Detect the source indentation unit among indented non-blank lines.
	anyStartsTab := false
	minSpaces := 0
	for _, sc := range scans {
		if sc.blank || sc.width == 0 {
			continue
		}
		if sc.startsTab {
			anyStartsTab = true
		}
		if sc.spaces > 0 && (minSpaces == 0 || sc.spaces < minSpaces) {
			minSpaces = sc.spaces
		}
	}
	oldUnit := sourceTab
	if !anyStartsTab && minSpaces > 0 {
		oldUnit = minSpaces
	}

	repl := make([]string, count)
	oldLeadRunes := make([]int, count)
	newLeadRunes := make([]int, count)
	changed := 0
	for i := 0; i < count; i++ {
		line := b.Doc.Lines[start+i]
		sc := scans[i]
		oldLeadRunes[i] = sc.runes
		switch {
		case sc.blank:
			// Whitespace-only lines become empty.
			repl[i] = ""
			newLeadRunes[i] = 0
		case sc.width == 0:
			repl[i] = line
			newLeadRunes[i] = 0
		default:
			levels := sc.width / oldUnit
			remainder := sc.width % oldUnit
			newWidth := levels*targetTab + remainder
			indent := renderIndent(newWidth, useTabs, targetTab)
			repl[i] = indent + line[sc.bytes:]
			newLeadRunes[i] = len([]rune(indent))
		}
		if repl[i] != line {
			changed++
		}
	}
	if changed == 0 {
		return 0
	}

	// Map the primary cursor before the edit replaces the block.
	cursor := b.Cursor
	newCol := cursor.Col
	if cursor.Line >= start && cursor.Line <= end {
		i := cursor.Line - start
		if cursor.Col >= oldLeadRunes[i] {
			newCol = newLeadRunes[i] + (cursor.Col - oldLeadRunes[i])
		} else {
			newCol = min(cursor.Col, newLeadRunes[i])
		}
	}

	if !b.replaceLineBlock(start, end, repl) {
		return 0
	}
	// Keep the cursor on its line, clear selection/secondary cursors and
	// record the restored caret.
	b.setViews([]CursorView{{Pos: core.Pos{Line: cursor.Line, Col: newCol}, GoalCol: -1}})
	b.cursorUndo = nil
	return changed
}
