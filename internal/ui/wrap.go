package ui

// WrapSegment is one visual row of a logical line, expressed as a rune range.
type WrapSegment struct {
	Start, End int // rune range [Start, End) shown on this row
	Col        int // display width in cells of this segment
}

// isWordBreakAfter reports whether a row may end right after r when wrapping in
// word mode. Spaces are included so the separating space stays on the row it
// terminates.
func isWordBreakAfter(r rune) bool {
	switch r {
	case ' ', '.', ',', ';', '/', '|', '&', '?', ')', ']', '}':
		return true
	}
	return false
}

// isWordBreakBefore reports whether a row prefers to start right before r.
func isWordBreakBefore(r rune) bool {
	switch r {
	case '(', '[', '{':
		return true
	}
	return false
}

// isWideRune reports whether r occupies two or more terminal cells.
func isWideRune(r rune) bool {
	return Width(string(r)) >= 2
}

// tabAdvance returns how many cells a tab advances from absolute column col.
func tabAdvance(col, tabW int) int {
	if tabW <= 0 {
		tabW = 4
	}
	if col < 0 {
		col = 0
	}
	return tabW - col%tabW
}

// runeCellWidth returns the cell width of r drawn at absolute column col.
func runeCellWidth(r rune, col, tabW int) int {
	if r == '\t' {
		return tabAdvance(col, tabW)
	}
	return Width(string(r))
}

// DisplayWidth returns the display cell width of line starting at display column startCol; tabs advance to the next tab stop of tabW (tabW <= 0 means 4) and wide runes use Width.
func DisplayWidth(line string, tabW, startCol int) int {
	if tabW <= 0 {
		tabW = 4
	}
	if startCol < 0 {
		startCol = 0
	}
	col := startCol
	for _, r := range line {
		col += runeCellWidth(r, col, tabW)
	}
	return col - startCol
}

// WrapLine splits a logical line into visual rows each at most width display cells.
// width <= 0 is treated as 1; tabW <= 0 is treated as 4.
// mode == "character" fills each row strictly by display width.
// Any other mode ("word", the default) prefers word breaks:
//   - ends a row after a space or after '.', ',', ';', '/', '|', '&', '?' and closing brackets ) ] }
//   - prefers breaking before an opening bracket ( [ {
//   - breaks next to a wide rune (Width(string(r)) >= 2)
//   - a space at the row edge stays on the current row instead of starting the next one
//   - a token wider than the row breaks at the character that overflows
//
// The empty line returns exactly one segment {Start:0, End:0, Col:0}. Concatenating segments covers runes [0, len([]rune(line))) without gaps or overlap. Each segment except the last is non-empty.
//
// Segment widths are measured from column 0 of their own row, so tab stops
// restart at the beginning of every visual row.
func WrapLine(line string, width, tabW int, mode string) []WrapSegment {
	if width <= 0 {
		width = 1
	}
	if tabW <= 0 {
		tabW = 4
	}
	rs := []rune(line)
	if len(rs) == 0 {
		return []WrapSegment{{Start: 0, End: 0, Col: 0}}
	}
	wordMode := mode != "character"
	segs := make([]WrapSegment, 0, len(rs)/width+1)
	start := 0
	for start < len(rs) {
		col := 0
		i := start
		lastAfter, lastWideAfter, lastBefore := -1, -1, -1
		for i < len(rs) {
			r := rs[i]
			w := runeCellWidth(r, col, tabW)
			if col+w > width && i > start {
				if !wordMode {
					break
				}
				if r == ' ' {
					// A space at the row edge stays on the current row.
					col += w
					i++
					break
				}
				// Pick the latest preferred break opportunity in this row.
				k := -1
				if lastAfter > k {
					k = lastAfter
				}
				if lastWideAfter > k {
					k = lastWideAfter
				}
				if lastBefore > k {
					k = lastBefore
				}
				if isWordBreakBefore(r) || isWideRune(r) {
					if i > k {
						k = i
					}
				}
				if k > start && k <= i {
					i = k
				}
				break
			}
			col += w
			i++
			j := i - 1
			// A break right after a leading space would leave a whitespace-only
			// row, so do not treat it as a preferred break.
			if isWordBreakAfter(rs[j]) && !(rs[j] == ' ' && j == start) {
				lastAfter = j + 1
			}
			if isWideRune(rs[j]) {
				lastWideAfter = j + 1
			}
			if j > start && (isWordBreakBefore(rs[j]) || isWideRune(rs[j])) {
				lastBefore = j
			}
		}
		segCol := DisplayWidth(string(rs[start:i]), tabW, 0)
		segs = append(segs, WrapSegment{Start: start, End: i, Col: segCol})
		start = i
	}
	return segs
}

// WrapRowOf returns the segment index containing rune column col. A caret at a segment boundary after a non-empty segment belongs to the previous segment when col == seg.End && col > seg.Start (so the caret shows at the end of the wrapped row), except col == 0 belongs to row 0 and a col beyond the line clamps to the last row.
func WrapRowOf(segs []WrapSegment, col int) int {
	if len(segs) == 0 {
		return 0
	}
	if col <= 0 {
		return 0
	}
	last := len(segs) - 1
	for i, seg := range segs {
		if col < seg.End {
			return i
		}
		if col == seg.End && seg.End > seg.Start {
			return i
		}
	}
	return last
}
