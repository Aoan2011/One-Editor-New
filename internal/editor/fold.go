package editor

import "unicode"

// FoldRange is an indent-based foldable region: lines Start+1..End are hidden
// when Start is folded. End is inclusive.
type FoldRange struct {
	Start int
	End   int
}

// lineIndentWidth returns the leading indentation of line in columns using a
// fixed tab width of 4 so detection is independent from display settings.
func foldIndent(line string) (width int, blank bool) {
	for _, r := range line {
		switch r {
		case ' ':
			width++
		case '\t':
			width += 4 - width%4
		default:
			return width, unicode.IsSpace(r)
		}
	}
	return width, true
}

// FoldableRanges returns every indentation-based foldable region in lines.
func FoldableRanges(lines []string) []FoldRange {
	n := len(lines)
	indent := make([]int, n)
	blank := make([]bool, n)
	for i, l := range lines {
		indent[i], blank[i] = foldIndent(l)
	}
	var out []FoldRange
	for i := 0; i < n; i++ {
		if blank[i] {
			continue
		}
		// Find the next non-blank line; a fold exists only when it is
		// indented deeper than line i.
		j := i + 1
		for j < n && blank[j] {
			j++
		}
		if j >= n || indent[j] <= indent[i] {
			continue
		}
		end := j
		for k := j; k < n; k++ {
			if blank[k] {
				continue
			}
			if indent[k] <= indent[i] {
				break
			}
			end = k
		}
		if end > i {
			out = append(out, FoldRange{Start: i, End: end})
		}
	}
	return out
}

// foldRangeFor computes the foldable region starting at line, if any.
func (b *Buffer) foldRangeFor(line int) (FoldRange, bool) {
	for _, r := range FoldableRanges(b.Doc.Lines) {
		if r.Start == line {
			return r, true
		}
	}
	return FoldRange{}, false
}

// FoldStartAt reports whether line starts a foldable region.
func (b *Buffer) FoldStartAt(line int) bool {
	_, ok := b.foldRangeFor(line)
	return ok
}

// FoldedRange returns the hidden range [Start+1..End] if line is folded.
func (b *Buffer) FoldedRange(line int) (FoldRange, bool) {
	if b.folds == nil {
		return FoldRange{}, false
	}
	r, ok := b.folds[line]
	return r, ok
}

// FoldedCount returns the number of folded regions.
func (b *Buffer) FoldedCount() int { return len(b.folds) }

// ToggleFold folds or unfolds the region starting at line.
func (b *Buffer) ToggleFold(line int) bool {
	if b.folds == nil {
		b.folds = map[int]FoldRange{}
	}
	if r, ok := b.folds[line]; ok {
		delete(b.folds, line)
		_ = r
		return true
	}
	// Also allow unfolding from a folded header line that has a nested fold.
	r, ok := b.foldRangeFor(line)
	if !ok {
		return false
	}
	b.folds[line] = r
	return true
}

// CollapseAllFolds folds every foldable region.
func (b *Buffer) CollapseAllFolds() int {
	if b.folds == nil {
		b.folds = map[int]FoldRange{}
	}
	n := 0
	for _, r := range FoldableRanges(b.Doc.Lines) {
		if _, ok := b.folds[r.Start]; !ok {
			n++
		}
		b.folds[r.Start] = r
	}
	return n
}

// ExpandAllFolds unfolds everything.
func (b *Buffer) ExpandAllFolds() bool {
	if len(b.folds) == 0 {
		return false
	}
	b.folds = nil
	return true
}

// IsHidden reports whether line is hidden inside a folded region.
func (b *Buffer) IsHidden(line int) bool {
	for start, r := range b.folds {
		if line > start && line <= r.End {
			return true
		}
	}
	return false
}

func (b *Buffer) isHidden(line int) bool { return b.IsHidden(line) }

// UnfoldLine removes folds hiding line so jumps can land on it.
func (b *Buffer) UnfoldLine(line int) {
	for start, r := range b.folds {
		if line > start && line <= r.End {
			delete(b.folds, start)
		}
	}
}

// FoldEndFor returns the last hidden line of the fold hiding line, and the
// header line; ok is false when line is visible.
func (b *Buffer) FoldEndFor(line int) (start, end int, ok bool) {
	for s, r := range b.folds {
		if line > s && line <= r.End {
			return s, r.End, true
		}
	}
	return 0, 0, false
}

// visibleStep returns the next visible line from line moving dir (-1/+1),
// skipping folded regions.
func (b *Buffer) visibleStep(line, dir int) (int, bool) {
	for {
		line += dir
		if line < 0 || line >= len(b.Doc.Lines) {
			return 0, false
		}
		if !b.IsHidden(line) {
			return line, true
		}
	}
}

// HiddenLineCount returns how many lines are hidden by folds (for tests and
// the status bar).
func (b *Buffer) HiddenLineCount() int {
	hidden := map[int]bool{}
	for start, r := range b.folds {
		for l := start + 1; l <= r.End && l < len(b.Doc.Lines); l++ {
			hidden[l] = true
		}
	}
	return len(hidden)
}

// FoldSummary is the placeholder shown on a folded header line.
func (b *Buffer) FoldSummary(line int) string {
	r, ok := b.folds[line]
	if !ok {
		return ""
	}
	n := r.End - line
	if b.IsHidden(r.End) {
		// Nested folds inside: count only directly hidden lines.
		n = 0
		for l := line + 1; l <= r.End; l++ {
			if b.IsHidden(l) {
				n++
			}
		}
	}
	if n == 1 {
		return "⋯ 1 line"
	}
	return "⋯ " + itoaLocal(n) + " lines"
}

func itoaLocal(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// ClearFolds drops all fold state (called after buffer edits).
func (b *Buffer) ClearFolds() { b.folds = nil }
