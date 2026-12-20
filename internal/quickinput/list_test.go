package quickinput

import (
	"testing"

	"github.com/one-editor-new/one-editor-new/internal/finder"
)

type row struct {
	Label     string
	Detail    string
	Positions []int
}

func (r row) matchText() string {
	if r.Detail == "" {
		return r.Label
	}
	return r.Label + " " + r.Detail
}

func rowMatch(r row) string { return r.matchText() }

func rowSetPos(r *row, pos []int) { r.Positions = pos }

func sampleRows() []row {
	return []row{
		{Label: "open file", Detail: "File"},
		{Label: "open folder", Detail: "File"},
		{Label: "toggle sidebar", Detail: "View"},
		{Label: "save as", Detail: "File"},
	}
}

func TestNewListPopulatesItems(t *testing.T) {
	all := sampleRows()
	l := NewList("Palette", "commands", all, 0, rowMatch, rowSetPos)
	if l.Title != "Palette" || l.Kind != "commands" {
		t.Fatalf("title/kind = %q/%q", l.Title, l.Kind)
	}
	if l.Limit != 0 {
		t.Fatalf("Limit = %d, want 0 (stored as given)", l.Limit)
	}
	if len(l.Items) != len(all) {
		t.Fatalf("len(Items) = %d, want %d", len(l.Items), len(all))
	}
	if l.Sel != 0 || l.Scroll != 0 {
		t.Fatalf("Sel/Scroll = %d/%d, want 0/0", l.Sel, l.Scroll)
	}
	// Every item must be present even if the empty-query ranking reorders them.
	seen := map[string]bool{}
	for _, it := range l.Items {
		seen[it.Label] = true
	}
	for _, it := range all {
		if !seen[it.Label] {
			t.Fatalf("item %q missing from filtered Items", it.Label)
		}
	}
}

func TestListFilterOrderAndPositions(t *testing.T) {
	all := sampleRows()
	l := NewList("Palette", "commands", all, 0, rowMatch, rowSetPos)
	l.Type("of")

	keys := make([]string, len(all))
	for i, it := range all {
		keys[i] = it.matchText()
	}
	want := finder.Fuzzy("of", keys, 200)
	if len(l.Items) != len(want) {
		t.Fatalf("len(Items) = %d, want %d", len(l.Items), len(want))
	}
	for i, m := range want {
		got := l.Items[i]
		if got.Label != all[m.Index].Label || got.Detail != all[m.Index].Detail {
			t.Fatalf("Items[%d] = %+v, want %+v", i, got, all[m.Index])
		}
		if len(got.Positions) != len(m.Positions) {
			t.Fatalf("Items[%d].Positions = %v, want %v", i, got.Positions, m.Positions)
		}
		for j := range m.Positions {
			if got.Positions[j] != m.Positions[j] {
				t.Fatalf("Items[%d].Positions = %v, want %v", i, got.Positions, m.Positions)
			}
		}
	}
	// Filtering must never mutate All or leave match positions on it.
	for i, it := range l.All {
		if it.Label != all[i].Label || it.Detail != all[i].Detail {
			t.Fatalf("All[%d] mutated: %+v", i, it)
		}
		if len(it.Positions) != 0 {
			t.Fatalf("All[%d].Positions = %v, want nil", i, it.Positions)
		}
	}
}

func TestListFilterCopiesNotAliases(t *testing.T) {
	all := sampleRows()
	l := NewList("Palette", "commands", all, 0, rowMatch, rowSetPos)
	if len(l.Items) == 0 {
		t.Fatal("expected items")
	}
	l.Items[0].Label = "MUTATED"
	l.Items[0].Positions = []int{99}
	idx := -1
	for i, it := range all {
		if it.Label == "MUTATED" {
			idx = i
		}
	}
	if idx >= 0 {
		t.Fatalf("All was mutated through Items copy: %+v", all[idx])
	}
	for i, it := range l.All {
		if it.Label == "MUTATED" {
			t.Fatalf("All[%d] aliases Items slice", i)
		}
		if len(it.Positions) != 0 {
			t.Fatalf("All[%d].Positions = %v", i, it.Positions)
		}
	}
}

func TestListFilterClampsSel(t *testing.T) {
	all := sampleRows()
	l := NewList("Palette", "commands", all, 0, rowMatch, rowSetPos)

	l.Type("toggle")
	if len(l.Items) != 1 {
		t.Fatalf("len(Items) = %d, want 1", len(l.Items))
	}
	l.Sel = 1
	l.Filter()
	if l.Sel != 0 {
		t.Fatalf("Sel = %d, want clamped to 0", l.Sel)
	}
	l.Sel = -3
	l.Filter()
	if l.Sel != 0 {
		t.Fatalf("Sel = %d, want clamped to 0", l.Sel)
	}

	// No matches: Sel becomes 0.
	l.Type("zzzzz")
	if len(l.Items) != 0 {
		t.Fatalf("len(Items) = %d, want 0", len(l.Items))
	}
	l.Sel = 5
	l.Filter()
	if l.Sel != 0 {
		t.Fatalf("Sel = %d, want 0 when empty", l.Sel)
	}

	// Preserve Sel when still in range.
	all2 := []row{{Label: "aaa"}, {Label: "bbb"}, {Label: "ccc"}}
	l2 := NewList("P", "k", all2, 0, rowMatch, rowSetPos)
	l2.Type("a")
	// Query "a" matches all three rows (aaa, bbb? no—only aaa). Use a broader query instead.
	if len(l2.Items) != 1 {
		t.Fatalf("len(Items) = %d, want 1", len(l2.Items))
	}
	l2.Backspace()
	if len(l2.Items) != 3 {
		t.Fatalf("len(Items) = %d, want 3", len(l2.Items))
	}
	l2.Sel = 2
	l2.Filter()
	if l2.Sel != 2 {
		t.Fatalf("Sel = %d, want preserved at 2", l2.Sel)
	}
}

func TestListDefaultLimitAndCustomLimit(t *testing.T) {
	many := make([]int, 250)
	for i := range many {
		many[i] = i
	}
	// Limit 0 -> 200.
	l := NewList("N", "nums", many, 0, nil, nil)
	if len(l.Items) != 200 {
		t.Fatalf("len(Items) with limit 0 = %d, want 200", len(l.Items))
	}
	// Negative -> 200.
	l.Limit = -5
	l.Filter()
	if len(l.Items) != 200 {
		t.Fatalf("len(Items) with negative limit = %d, want 200", len(l.Items))
	}
	// Explicit small limit.
	l.Limit = 3
	l.Filter()
	if len(l.Items) != 3 {
		t.Fatalf("len(Items) with limit 3 = %d, want 3", len(l.Items))
	}
}

func TestListNilMatchTextUsesSprint(t *testing.T) {
	l := NewList("N", "nums", []int{1, 2, 11, 21, 30}, 0, nil, nil)
	l.Type("11")
	if len(l.Items) != 1 || l.Items[0] != 11 {
		t.Fatalf("Items = %v, want [11]", l.Items)
	}
	if l.MatchText != nil {
		t.Fatal("MatchText should stay nil")
	}
	l.Backspace()
	l.Backspace()
	l.Type("2")
	for _, it := range l.Items {
		if it != 2 && it != 21 {
			t.Fatalf("unexpected item %d for query 2 (Items=%v)", it, l.Items)
		}
	}
	if len(l.Items) != 2 {
		t.Fatalf("len(Items) for query 2 = %v, want 2 items", l.Items)
	}
}

func TestListNilSetPositions(t *testing.T) {
	l := NewList("N", "words", []string{"alpha", "beta"}, 0, nil, nil)
	l.Type("bt")
	if len(l.Items) != 1 || l.Items[0] != "beta" {
		t.Fatalf("Items = %v, want [beta]", l.Items)
	}
}

func TestListTypeAndBackspace(t *testing.T) {
	l := NewList("Palette", "commands", sampleRows(), 0, rowMatch, rowSetPos)
	l.Sel = 2
	l.Scroll = 4

	l.Type("o")
	if string(l.Query) != "o" {
		t.Fatalf("Query = %q, want o", string(l.Query))
	}
	if l.Sel != 0 || l.Scroll != 0 {
		t.Fatalf("Sel/Scroll after Type = %d/%d, want 0/0", l.Sel, l.Scroll)
	}

	// Multi-rune Type appends all runes in order.
	l.Type("pe")
	if string(l.Query) != "ope" {
		t.Fatalf("Query = %q, want ope", string(l.Query))
	}

	// Backspace pops one rune at a time, resetting sel/scroll.
	l.Sel = 1
	l.Scroll = 3
	if !l.Backspace() {
		t.Fatal("Backspace returned false with non-empty query")
	}
	if string(l.Query) != "op" {
		t.Fatalf("Query = %q, want op", string(l.Query))
	}
	if l.Sel != 0 || l.Scroll != 0 {
		t.Fatalf("Sel/Scroll after Backspace = %d/%d, want 0/0", l.Sel, l.Scroll)
	}
	if !l.Backspace() {
		t.Fatal("Backspace returned false with one rune left")
	}
	if !l.Backspace() {
		t.Fatal("Backspace returned false with one rune left")
	}
	if len(l.Query) != 0 {
		t.Fatalf("Query = %q, want empty", string(l.Query))
	}
	if l.Backspace() {
		t.Fatal("Backspace on empty query returned true")
	}
	if len(l.Items) != len(l.All) {
		t.Fatalf("len(Items) = %d, want %d after clearing query", len(l.Items), len(l.All))
	}
}

func TestListTypeEmptyStringStillResetsAndFilters(t *testing.T) {
	l := NewList("Palette", "commands", sampleRows(), 0, rowMatch, rowSetPos)
	l.Sel = 2
	l.Scroll = 1
	l.Type("")
	if string(l.Query) != "" {
		t.Fatalf("Query = %q, want empty", string(l.Query))
	}
	if len(l.Items) != len(l.All) {
		t.Fatalf("len(Items) = %d, want %d", len(l.Items), len(l.All))
	}
	if l.Sel != 0 || l.Scroll != 0 {
		t.Fatalf("Sel/Scroll = %d/%d, want 0/0", l.Sel, l.Scroll)
	}

	// Type("") does not erase a non-empty query, it only re-filters.
	l.Type("zzzz")
	if len(l.Items) != 0 {
		t.Fatalf("expected no matches, got %d", len(l.Items))
	}
	l.Type("")
	if string(l.Query) != "zzzz" || len(l.Items) != 0 {
		t.Fatalf("Type(\"\") changed query to %q with %d items", string(l.Query), len(l.Items))
	}
}

func TestListMoveClampsWithoutWrap(t *testing.T) {
	l := NewList("P", "k", []string{"a", "b", "c"}, 0, nil, nil)
	if len(l.Items) != 3 {
		t.Fatalf("len(Items) = %d, want 3", len(l.Items))
	}
	l.Move(1)
	if l.Sel != 1 {
		t.Fatalf("Sel = %d, want 1", l.Sel)
	}
	l.Move(8)
	if l.Sel != 2 {
		t.Fatalf("Sel = %d, want 2 (clamped, no wrap)", l.Sel)
	}
	l.Move(-8)
	if l.Sel != 0 {
		t.Fatalf("Sel = %d, want 0 (clamped, no wrap)", l.Sel)
	}
	l.Move(-1)
	if l.Sel != 0 {
		t.Fatalf("Sel = %d, want 0", l.Sel)
	}

	// Empty list keeps Sel at 0.
	l.Type("nope")
	l.Sel = 4
	l.Move(1)
	if l.Sel != 0 {
		t.Fatalf("Sel on empty list = %d, want 0", l.Sel)
	}
}

func TestListSelected(t *testing.T) {
	l := NewList("P", "k", []row{{Label: "a"}, {Label: "b"}}, 0, rowMatch, rowSetPos)
	// Find the row labelled "b" in Items order and select it.
	for i, it := range l.Items {
		if it.Label == "b" {
			l.Sel = i
		}
	}
	got, ok := l.Selected()
	if !ok || got.Label != "b" {
		t.Fatalf("Selected = %+v, %v; want b, true", got, ok)
	}

	l.Sel = -1
	if got, ok := l.Selected(); ok || got.Label != "" {
		t.Fatalf("Selected out of range(neg) = %+v, %v; want zero, false", got, ok)
	}
	l.Sel = len(l.Items)
	if got, ok := l.Selected(); ok || got.Label != "" {
		t.Fatalf("Selected out of range = %+v, %v; want zero, false", got, ok)
	}

	// Empty list.
	l.Clear()
	if got, ok := l.Selected(); ok || got.Label != "" {
		t.Fatalf("Selected on empty list = %+v, %v; want zero, false", got, ok)
	}
}

func TestListSetItemsClampsSelAndScroll(t *testing.T) {
	l := NewList("P", "k", []string{"a", "b", "c"}, 0, nil, nil)
	l.Sel = 2
	l.Scroll = 2
	l.SetItems([]string{"x", "y"})
	if len(l.Items) != 2 {
		t.Fatalf("len(Items) = %d, want 2", len(l.Items))
	}
	if l.Sel != 1 {
		t.Fatalf("Sel = %d, want 1 (clamped to last)", l.Sel)
	}
	if l.Scroll != 1 {
		t.Fatalf("Scroll = %d, want 1 (clamped)", l.Scroll)
	}
	if len(l.All) != 3 {
		t.Fatalf("SetItems changed All: len = %d, want 3", len(l.All))
	}

	// Sel in range is preserved; negative scroll resets.
	l.SetItems([]string{"x", "y", "z"})
	l.Sel = 1
	l.Scroll = -2
	l.SetItems([]string{"x", "y", "z", "w"})
	if l.Sel != 1 || l.Scroll != 0 {
		t.Fatalf("Sel/Scroll = %d/%d, want 1/0", l.Sel, l.Scroll)
	}

	// Empty replacement resets both.
	l.SetItems(nil)
	if l.Sel != 0 || l.Scroll != 0 {
		t.Fatalf("Sel/Scroll after empty SetItems = %d/%d, want 0/0", l.Sel, l.Scroll)
	}
}

func TestListReplaceAll(t *testing.T) {
	l := NewList("P", "k", []string{"a", "b", "c"}, 0, nil, nil)
	l.Type("a")
	l.Sel = 1
	l.Scroll = 1

	repl := []string{"hit1", "hit2", "hit3", "hit4"}
	l.ReplaceAll(repl)
	if len(l.All) != 4 || len(l.Items) != 4 {
		t.Fatalf("All/Items len = %d/%d, want 4/4", len(l.All), len(l.Items))
	}
	if l.Sel != 0 || l.Scroll != 0 {
		t.Fatalf("Sel/Scroll = %d/%d, want 0/0", l.Sel, l.Scroll)
	}
	// No filtering: Items equals repl in the given order even with a non-empty query.
	for i, want := range repl {
		if l.Items[i] != want || l.All[i] != want {
			t.Fatalf("index %d = %q/%q, want %q", i, l.All[i], l.Items[i], want)
		}
	}
	if string(l.Query) != "a" {
		t.Fatalf("ReplaceAll changed Query to %q", string(l.Query))
	}
	// Mutating the filtered Items must not disturb the All snapshot.
	l.Items[0] = "CHANGED"
	if l.All[0] != "hit1" {
		t.Fatalf("All[0] = %q after mutating Items, want hit1", l.All[0])
	}
}

func TestListClear(t *testing.T) {
	l := NewList("P", "k", []string{"a", "b"}, 0, nil, nil)
	l.Sel = 1
	l.Scroll = 1
	l.Clear()
	if l.All != nil || l.Items != nil {
		t.Fatalf("All/Items = %v/%v, want nil", l.All, l.Items)
	}
	if l.Sel != 0 || l.Scroll != 0 {
		t.Fatalf("Sel/Scroll = %d/%d, want 0/0", l.Sel, l.Scroll)
	}
	// Query is preserved by Clear.
	l.Type("x")
	if len(l.Items) != 0 {
		t.Fatalf("len(Items) = %d, want 0", len(l.Items))
	}
}

func TestListZeroValueFilter(t *testing.T) {
	var l List[string]
	l.Filter()
	if len(l.Items) != 0 || l.Sel != 0 || l.Scroll != 0 {
		t.Fatalf("zero list after Filter: items=%v sel=%d scroll=%d", l.Items, l.Sel, l.Scroll)
	}
	if _, ok := l.Selected(); ok {
		t.Fatal("Selected on zero list returned ok")
	}
	l.Backspace()
	if len(l.Query) != 0 {
		t.Fatalf("Query = %q", string(l.Query))
	}
}
