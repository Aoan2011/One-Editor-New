package editor

import (
	"sort"
	"strings"
	"unicode"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

// TransformSelections applies fn to every active selection as one undo step
// and keeps the transformed text selected. Cursors without a selection are
// left untouched. It returns how many selections changed.
func (b *Buffer) TransformSelections(fn func(string) string) int {
	views := b.normalizeViews(b.views())
	ves := make([]viewEdit, 0, len(views))
	for i, v := range views {
		s, e, hasSel := viewRange(v)
		if !hasSel {
			continue
		}
		text := b.rangeText(s, e)
		nt := fn(text)
		if nt == text {
			continue
		}
		ves = append(ves, viewEdit{view: i, edit: Edit{Start: s, End: e, Text: nt}, caret: -1})
	}
	if len(ves) == 0 {
		return 0
	}
	// Normalize edits exactly like applyViewEdits does.
	sort.SliceStable(ves, func(i, j int) bool {
		a, c := ves[i].edit.Start, ves[j].edit.Start
		if a == c {
			return posLess(ves[i].edit.End, ves[j].edit.End)
		}
		return posLess(a, c)
	})
	kept := ves[:0]
	edits := make([]Edit, 0, len(ves))
	for _, ve := range ves {
		e := ve.edit
		if n := len(edits); n > 0 && posLess(e.Start, edits[n-1].End) {
			continue
		}
		kept = append(kept, ve)
		edits = append(edits, e)
	}
	if len(edits) == 0 {
		return 0
	}
	b.applySortedEdits(edits)
	out := make([]CursorView, len(views))
	byView := map[int]int{}
	for i, ve := range kept {
		byView[ve.view] = i
	}
	for vi, v := range views {
		ei, hasEdit := byView[vi]
		pos := mapPosUpTo(v.Pos, edits, len(edits))
		nv := CursorView{Pos: pos, GoalCol: -1}
		if v.Sel.Active {
			anc := mapPosUpTo(v.Sel.Anchor, edits, len(edits))
			if anc != pos {
				nv.Sel = Selection{Active: true, Anchor: anc}
			}
		}
		if hasEdit {
			ve := kept[ei]
			start := mapPosUpTo(ve.edit.Start, edits, ei)
			end := posAfterPos(start, ve.edit.Text)
			nv = CursorView{Pos: end, Sel: Selection{Active: true, Anchor: start}, GoalCol: -1}
		}
		out[vi] = nv
	}
	b.setViews(b.normalizeViews(out))
	return len(kept)
}

// TransformUppercase upper-cases every selection.
func (b *Buffer) TransformUppercase() int {
	return b.TransformSelections(strings.ToUpper)
}

// TransformLowercase lower-cases every selection.
func (b *Buffer) TransformLowercase() int {
	return b.TransformSelections(strings.ToLower)
}

// TitleCase returns s with the first letter of each word title-cased and the
// remaining letters lower-cased.
func TitleCase(s string) string {
	var sb strings.Builder
	prevLetter := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if prevLetter {
				sb.WriteRune(unicode.ToLower(r))
			} else {
				sb.WriteRune(unicode.ToTitle(r))
			}
			prevLetter = true
			continue
		}
		prevLetter = false
		sb.WriteRune(r)
	}
	return sb.String()
}

// TransformTitlecase title-cases every selection.
func (b *Buffer) TransformTitlecase() int {
	return b.TransformSelections(TitleCase)
}

// transformLines replaces the selected lines (or the whole file when nothing
// is selected) with fn(lines) as one undo step.
func (b *Buffer) transformLines(fn func([]string) []string) bool {
	b.collapseForLineOp()
	start, end := b.lineRange()
	if start > end {
		return false
	}
	old := make([]string, end-start+1)
	copy(old, b.Doc.Lines[start:end+1])
	repl := fn(old)
	if len(repl) == 0 {
		// Deleting every line still leaves one empty line.
		repl = []string{""}
	}
	oldCol := b.Cursor.Col
	if !b.replaceLineBlock(start, end, repl) {
		return false
	}
	b.Cursor = core.Pos{Line: min(max(b.Cursor.Line, start), max(start, len(b.Doc.Lines)-1)), Col: 0}
	// Keep the caret line where it was when the block kept at least that
	// many lines; clamp the column to the new content.
	line := min(b.Cursor.Line, len(b.Doc.Lines)-1)
	b.Cursor.Line = line
	b.Cursor.Col = min(oldCol, b.Doc.RuneLen(line))
	b.Sel.Active = false
	b.goalCol = -1
	b.extra = nil
	return true
}

// SortLinesAscending sorts the selected lines (or the whole file) ascending.
func (b *Buffer) SortLinesAscending() bool {
	return b.transformLines(func(lines []string) []string {
		out := append([]string(nil), lines...)
		sort.Strings(out)
		return out
	})
}

// SortLinesDescending sorts the selected lines (or the whole file) descending.
func (b *Buffer) SortLinesDescending() bool {
	return b.transformLines(func(lines []string) []string {
		out := append([]string(nil), lines...)
		sort.Sort(sort.Reverse(sort.StringSlice(out)))
		return out
	})
}

// ReverseLines reverses the order of the selected lines (or the whole file).
func (b *Buffer) ReverseLines() bool {
	return b.transformLines(func(lines []string) []string {
		out := make([]string, len(lines))
		for i, l := range lines {
			out[len(lines)-1-i] = l
		}
		return out
	})
}

// UniqueLines removes duplicate lines, keeping first occurrences.
func (b *Buffer) UniqueLines() bool {
	return b.transformLines(func(lines []string) []string {
		seen := make(map[string]bool, len(lines))
		out := make([]string, 0, len(lines))
		for _, l := range lines {
			if seen[l] {
				continue
			}
			seen[l] = true
			out = append(out, l)
		}
		return out
	})
}

// TrimTrailingWhitespace removes trailing spaces and tabs from the selected
// lines, or from the whole file when nothing is selected.
func (b *Buffer) TrimTrailingWhitespace() int {
	changed := 0
	b.collapseForLineOp()
	start, end := b.lineRange()
	oldCol := b.Cursor.Col
	oldLine := b.Cursor.Line
	lines := make([]string, end-start+1)
	copy(lines, b.Doc.Lines[start:end+1])
	trimmed := make([]string, len(lines))
	same := true
	for i, l := range lines {
		trimmed[i] = strings.TrimRight(l, " \t")
		if trimmed[i] != l {
			changed++
			same = false
		}
	}
	if same {
		return 0
	}
	if !b.replaceLineBlock(start, end, trimmed) {
		return 0
	}
	line := min(oldLine, len(b.Doc.Lines)-1)
	b.Cursor = core.Pos{Line: line, Col: min(oldCol, b.Doc.RuneLen(line))}
	b.Sel.Active = false
	b.goalCol = -1
	return changed
}

// SplitSelectionIntoLines is the command-palette name for
// SplitSelectionToLines.
func (b *Buffer) SplitSelectionIntoLines() bool { return b.SplitSelectionToLines() }
