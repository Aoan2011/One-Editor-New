package quickinput

import (
	"fmt"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/finder"
)

// List is a generic fuzzy-filtered list model (quick open, command palette,
// buffer picker, live grep). All holds every candidate; Items holds the
// currently visible, filtered copies. Filtering never mutates All.
type List[T any] struct {
	Title  string
	Kind   string
	Query  []rune
	All    []T
	Items  []T
	Sel    int
	Scroll int
	// Limit caps the number of filtered items; values <= 0 mean 200.
	Limit int
	// MatchText returns the haystack for an item. When nil, items are
	// stringified with fmt.Sprint.
	MatchText func(T) string
	// SetPositions attaches fuzzy match rune positions to the filtered copy.
	// It is optional; nil skips position decoration.
	SetPositions func(*T, []int)
}

// NewList builds a list over all and immediately applies the (empty) filter
// so Items is populated.
func NewList[T any](title, kind string, all []T, limit int, match func(T) string, setPos func(*T, []int)) *List[T] {
	l := &List[T]{
		Title:        title,
		Kind:         kind,
		All:          all,
		Limit:        limit,
		MatchText:    match,
		SetPositions: setPos,
	}
	l.Filter()
	return l
}

func (l *List[T]) matchText(item T) string {
	if l.MatchText != nil {
		return l.MatchText(item)
	}
	return fmt.Sprint(item)
}

// Filter ranks All against Query with finder.Fuzzy, copies the hits into a
// fresh Items slice (applying SetPositions to each copy) and clamps Sel.
// Sel is preserved when still in range, otherwise clamped to max(0, len-1).
func (l *List[T]) Filter() {
	keys := make([]string, len(l.All))
	for i := range l.All {
		keys[i] = l.matchText(l.All[i])
	}
	limit := l.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	if strings.TrimSpace(string(l.Query)) == "" {
		// Empty query keeps the caller's order (palette MRU, file walk order);
		// Fuzzy would otherwise re-sort by score/length/alphabet.
		n := len(l.All)
		if n > limit {
			n = limit
		}
		items := make([]T, n)
		for i := 0; i < n; i++ {
			items[i] = l.All[i]
			if l.SetPositions != nil {
				l.SetPositions(&items[i], nil)
			}
		}
		l.Items = items
		l.clampSel()
		l.clampScroll()
		return
	}
	matches := finder.Fuzzy(string(l.Query), keys, limit)
	items := make([]T, 0, len(matches))
	for _, m := range matches {
		it := l.All[m.Index]
		if l.SetPositions != nil {
			pos := append([]int(nil), m.Positions...)
			l.SetPositions(&it, pos)
		}
		items = append(items, it)
	}
	l.Items = items
	l.clampSel()
	l.clampScroll()
}

// Type appends the runes of s to Query, resets selection and scroll to the
// top and re-filters.
func (l *List[T]) Type(s string) {
	l.Query = append(l.Query, []rune(s)...)
	l.Sel = 0
	l.Scroll = 0
	l.Filter()
}

// Backspace removes the last query rune and re-filters. It reports whether a
// rune was removed; false means the query was already empty and the caller
// may close the palette.
func (l *List[T]) Backspace() bool {
	if len(l.Query) == 0 {
		return false
	}
	l.Query = l.Query[:len(l.Query)-1]
	l.Sel = 0
	l.Scroll = 0
	l.Filter()
	return true
}

// Move shifts Sel by delta, clamped to Items bounds without wrapping.
func (l *List[T]) Move(delta int) {
	if len(l.Items) == 0 {
		l.Sel = 0
		return
	}
	l.Sel += delta
	if l.Sel < 0 {
		l.Sel = 0
	}
	if l.Sel >= len(l.Items) {
		l.Sel = len(l.Items) - 1
	}
}

// Selected returns the highlighted item, or the zero value and false when
// Sel is out of range.
func (l *List[T]) Selected() (T, bool) {
	var zero T
	if l.Sel < 0 || l.Sel >= len(l.Items) {
		return zero, false
	}
	return l.Items[l.Sel], true
}

// SetItems replaces Items only (for async results that are already filtered)
// and clamps Sel and Scroll to the new bounds.
func (l *List[T]) SetItems(items []T) {
	l.Items = items
	l.clampSel()
	l.clampScroll()
}

// ReplaceAll replaces All and Items with items without filtering, copying
// items for Items so later filtering cannot mutate the caller's snapshot.
// Sel and Scroll reset to the top.
func (l *List[T]) ReplaceAll(items []T) {
	l.All = items
	if len(items) == 0 {
		l.Items = nil
	} else {
		l.Items = append([]T(nil), items...)
	}
	l.Sel = 0
	l.Scroll = 0
}

// Clear drops all candidates and results and resets selection and scroll.
func (l *List[T]) Clear() {
	l.All = nil
	l.Items = nil
	l.Sel = 0
	l.Scroll = 0
}

func (l *List[T]) clampSel() {
	if l.Sel >= len(l.Items) {
		l.Sel = max(0, len(l.Items)-1)
	}
	if l.Sel < 0 {
		l.Sel = 0
	}
}

func (l *List[T]) clampScroll() {
	if l.Scroll < 0 {
		l.Scroll = 0
	}
	if l.Scroll >= len(l.Items) {
		l.Scroll = max(0, len(l.Items)-1)
	}
}
