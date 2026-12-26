package git

// DiffRowKind classifies a row in a line diff.
const (
	DiffEqual  byte = ' '
	DiffAdd    byte = '+'
	DiffDelete byte = '-'
	DiffGap    byte = '~'
)

// DiffRow is one row of a line diff between an old and a new version.
type DiffRow struct {
	Kind    byte
	OldNo   int // 1-based old line number (0 for added lines)
	NewNo   int // 1-based new line number (0 for deleted lines)
	OldText string
	NewText string
	// Gap fields (Kind == DiffGap): the number of omitted equal lines and the
	// slice [FullStart, FullEnd) of the full row list they cover.
	Gap       int
	FullStart int
	FullEnd   int
}

// DiffText computes a line diff from old to new (LCS based, with prefix and
// suffix trimming). It always returns one row per old or new line.
func DiffText(old, new []string) []DiffRow {
	prefix := 0
	for prefix < len(old) && prefix < len(new) && old[prefix] == new[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(old)-prefix && suffix < len(new)-prefix &&
		old[len(old)-1-suffix] == new[len(new)-1-suffix] {
		suffix++
	}
	rows := make([]DiffRow, 0, len(old)+len(new))
	for i := 0; i < prefix; i++ {
		rows = append(rows, DiffRow{Kind: DiffEqual, OldNo: i + 1, NewNo: i + 1, OldText: old[i], NewText: new[i]})
	}
	a := old[prefix : len(old)-suffix]
	b := new[prefix : len(new)-suffix]
	rows = append(rows, diffMiddle(a, b, prefix, prefix)...)
	for i := 0; i < suffix; i++ {
		oi := len(old) - suffix + i
		ni := len(new) - suffix + i
		rows = append(rows, DiffRow{Kind: DiffEqual, OldNo: oi + 1, NewNo: ni + 1, OldText: old[oi], NewText: new[ni]})
	}
	return rows
}

const maxLCS = 4_000_000

func diffMiddle(a, b []string, oldBase, newBase int) []DiffRow {
	n, m := len(a), len(b)
	var rows []DiffRow
	if n == 0 {
		for j := 0; j < m; j++ {
			rows = append(rows, DiffRow{Kind: DiffAdd, NewNo: newBase + j + 1, NewText: b[j]})
		}
		return rows
	}
	if m == 0 {
		for i := 0; i < n; i++ {
			rows = append(rows, DiffRow{Kind: DiffDelete, OldNo: oldBase + i + 1, OldText: a[i]})
		}
		return rows
	}
	if n*m > maxLCS {
		// Fallback: pair lines positionally, then emit the remainder.
		paired := min(n, m)
		for k := 0; k < paired; k++ {
			if a[k] == b[k] {
				rows = append(rows, DiffRow{Kind: DiffEqual, OldNo: oldBase + k + 1, NewNo: newBase + k + 1, OldText: a[k], NewText: b[k]})
				continue
			}
			rows = append(rows,
				DiffRow{Kind: DiffDelete, OldNo: oldBase + k + 1, OldText: a[k]},
				DiffRow{Kind: DiffAdd, NewNo: newBase + k + 1, NewText: b[k]},
			)
		}
		for k := paired; k < n; k++ {
			rows = append(rows, DiffRow{Kind: DiffDelete, OldNo: oldBase + k + 1, OldText: a[k]})
		}
		for k := paired; k < m; k++ {
			rows = append(rows, DiffRow{Kind: DiffAdd, NewNo: newBase + k + 1, NewText: b[k]})
		}
		return rows
	}
	lcs := make([]int32, (n+1)*(m+1))
	at := func(i, j int) int { return i*(m+1) + j }
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[at(i, j)] = lcs[at(i+1, j+1)] + 1
			} else if lcs[at(i+1, j)] >= lcs[at(i, j+1)] {
				lcs[at(i, j)] = lcs[at(i+1, j)]
			} else {
				lcs[at(i, j)] = lcs[at(i, j+1)]
			}
		}
	}
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			rows = append(rows, DiffRow{Kind: DiffEqual, OldNo: oldBase + i + 1, NewNo: newBase + j + 1, OldText: a[i], NewText: b[j]})
			i++
			j++
		case i < n && (j >= m || lcs[at(i+1, j)] >= lcs[at(i, j+1)]):
			rows = append(rows, DiffRow{Kind: DiffDelete, OldNo: oldBase + i + 1, OldText: a[i]})
			i++
		default:
			rows = append(rows, DiffRow{Kind: DiffAdd, NewNo: newBase + j + 1, NewText: b[j]})
			j++
		}
	}
	return rows
}

// CollapseDiff folds long runs of unchanged lines into gap rows while keeping
// context equal lines around every change. context < 0 means no collapsing.
func CollapseDiff(full []DiffRow, context int) []DiffRow {
	if context < 0 {
		return append([]DiffRow(nil), full...)
	}
	keep := make([]bool, len(full))
	for i, r := range full {
		if r.Kind == DiffEqual {
			continue
		}
		lo := max(0, i-context)
		hi := min(len(full)-1, i+context)
		for k := lo; k <= hi; k++ {
			if full[k].Kind == DiffEqual {
				keep[k] = true
			} else {
				keep[k] = true
			}
		}
		keep[i] = true
	}
	// Context windows around every change already keep at most `context`
	// unchanged lines before the first change and after the last one; the
	// remaining leading/trailing equals stay folded into gap rows.
	var out []DiffRow
	for i := 0; i < len(full); {
		if keep[i] || full[i].Kind != DiffEqual {
			out = append(out, full[i])
			i++
			continue
		}
		start := i
		for i < len(full) && !keep[i] && full[i].Kind == DiffEqual {
			i++
		}
		out = append(out, DiffRow{Kind: DiffGap, Gap: i - start, FullStart: start, FullEnd: i})
	}
	return out
}

// DiffStats returns added and deleted line counts for rows.
func DiffStats(rows []DiffRow) (added, deleted int) {
	for _, r := range rows {
		switch r.Kind {
		case DiffAdd:
			added++
		case DiffDelete:
			deleted++
		}
	}
	return
}

// HunkStarts returns the row indexes where change runs begin. Deleted and
// added rows are adjacent inside one run; equal or gap rows split runs.
func HunkStarts(rows []DiffRow) []int {
	var starts []int
	prevChange := false
	for i, r := range rows {
		change := r.Kind == DiffAdd || r.Kind == DiffDelete
		if change && !prevChange {
			starts = append(starts, i)
		}
		prevChange = change
	}
	return starts
}

// SplitRow pairs the old (left) and new (right) side of a diff row for a
// side-by-side layout.
type SplitRow struct {
	Left  *DiffRow
	Right *DiffRow
}

// SplitRows converts a unified row list into aligned left/right pairs. Deleted
// and added runs are zipped together, padding the shorter side with nil.
func SplitRows(rows []DiffRow) []SplitRow {
	var out []SplitRow
	for i := 0; i < len(rows); i++ {
		r := rows[i]
		switch r.Kind {
		case DiffEqual, DiffGap:
			rr := r
			out = append(out, SplitRow{Left: &rr, Right: &rr})
		case DiffDelete:
			// Collect consecutive deletions and additions following them.
			var dels, adds []DiffRow
			for i < len(rows) && rows[i].Kind == DiffDelete {
				dels = append(dels, rows[i])
				i++
			}
			for i < len(rows) && rows[i].Kind == DiffAdd {
				adds = append(adds, rows[i])
				i++
			}
			i--
			n := max(len(dels), len(adds))
			for k := 0; k < n; k++ {
				var sp SplitRow
				if k < len(dels) {
					d := dels[k]
					sp.Left = &d
				}
				if k < len(adds) {
					a := adds[k]
					sp.Right = &a
				}
				out = append(out, sp)
			}
		case DiffAdd:
			a := r
			out = append(out, SplitRow{Right: &a})
		}
	}
	return out
}

// Similarity returns the fraction of unchanged lines between old and new
// (used to decide whether a rename/binary file is shown as text).
func Similarity(rows []DiffRow, oldLen, newLen int) float64 {
	if oldLen == 0 && newLen == 0 {
		return 1
	}
	_, _ = rows, oldLen
	same := 0
	for _, r := range rows {
		if r.Kind == DiffEqual {
			same++
		}
	}
	den := max(oldLen, newLen)
	if den == 0 {
		return 1
	}
	return float64(same) / float64(den)
}
