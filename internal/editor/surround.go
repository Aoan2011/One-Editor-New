package editor

import "sort"

// wrapSelections surrounds every active selection with the pair for opener r
// as one undo step, keeping the surrounded text selected for each cursor.
// Unselected cursors are left untouched. It reports whether anything changed.
func (b *Buffer) wrapSelections(r rune) bool { return b.surroundOrInsert(r, false) }

// smartMultiWithSelections wraps every active selection and inserts r at
// cursors without a selection, all as a single undo step.
func (b *Buffer) smartMultiWithSelections(r rune) bool { return b.surroundOrInsert(r, true) }

func (b *Buffer) surroundOrInsert(r rune, insertBare bool) bool {
	closer, ok := closingFor[r]
	if !ok {
		return false
	}
	views := b.normalizeViews(b.views())
	type rec struct {
		view     int
		edit     Edit
		innerLen int // runes of surrounded text; -1 marks a bare insertion
	}
	recs := make([]rec, 0, len(views))
	for i, v := range views {
		s, e, hasSel := viewRange(v)
		if !hasSel {
			if insertBare {
				recs = append(recs, rec{view: i, edit: Edit{Start: s, End: s, Text: string(r)}, innerLen: -1})
			}
			continue
		}
		text := b.rangeText(s, e)
		nt := string(r) + text + string(closer)
		recs = append(recs, rec{
			view:     i,
			edit:     Edit{Start: s, End: e, Text: nt},
			innerLen: len([]rune(text)),
		})
	}
	if len(recs) == 0 {
		return false
	}
	sort.SliceStable(recs, func(i, j int) bool {
		a, c := recs[i].edit.Start, recs[j].edit.Start
		if a == c {
			return posLess(recs[i].edit.End, recs[j].edit.End)
		}
		return posLess(a, c)
	})
	kept := recs[:0]
	edits := make([]Edit, 0, len(recs))
	for _, rc := range recs {
		e := rc.edit
		if n := len(edits); n > 0 && posLess(e.Start, edits[n-1].End) {
			continue
		}
		kept = append(kept, rc)
		edits = append(edits, e)
	}
	if len(edits) == 0 {
		return false
	}
	b.applySortedEdits(edits)
	out := make([]CursorView, len(views))
	byView := map[int]int{}
	for i, rc := range kept {
		byView[rc.view] = i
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
			rc := kept[ei]
			start := mapPosUpTo(rc.edit.Start, edits, ei)
			if rc.innerLen < 0 {
				nv = CursorView{Pos: posAfterPos(start, rc.edit.Text), GoalCol: -1}
			} else {
				innerStart := posAfterPos(start, string(r))
				innerEnd := posAfterPos(innerStart, string([]rune(rc.edit.Text)[1:1+rc.innerLen]))
				nv = CursorView{Pos: innerEnd, Sel: Selection{Active: true, Anchor: innerStart}, GoalCol: -1}
			}
		}
		out[vi] = nv
	}
	b.setViews(b.normalizeViews(out))
	return true
}
