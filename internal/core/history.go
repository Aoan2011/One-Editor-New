package core

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Pos is a rune-indexed position in a document.
type Pos struct {
	Line int
	Col  int
}

// Edit is one reversible replacement: the text in [Start, End) was replaced
// by New. End is the position after the edit was applied. Before that edit the
// same range held Old.
type Edit struct {
	Start Pos
	End   Pos
	Old   string
	New   string
}

// History is a linear undo stack with redo support. Consecutive typed runes
// and backspaces coalesce into a single undo step.
type History struct {
	done, undone []Edit
	lastAt       time.Time
	typing       bool
	limit        int
}

const coalesceWindow = 800 * time.Millisecond

// NewHistory returns an empty history.
func NewHistory() *History { return &History{limit: 2000} }

// Record pushes an applied edit, merging it into the previous step when it
// continues a typing or backspace run.
func (h *History) Record(e Edit, now time.Time) {
	charEdit := false
	if (e.Old == "" || e.New == "") && !strings.ContainsAny(e.Old+e.New, "\n") {
		if n := len(h.done); n > 0 && h.typing && now.Sub(h.lastAt) < coalesceWindow {
			last := &h.done[n-1]
			switch {
			case e.New != "" && last.New != "" && last.Old == "" &&
				e.Start.Line == last.Start.Line && e.Start.Line == last.End.Line &&
				e.Start.Col == last.End.Col && utf8.RuneCountInString(e.New) == 1:
				last.End = e.End
				last.New += e.New
				h.lastAt = now
				h.undone = h.undone[:0]
				return
			case e.New == "" && last.New == "" && last.Old != "" &&
				e.Start.Line == last.Start.Line && e.Start.Line == last.End.Line &&
				e.End.Col == last.Start.Col:
				last.Start = e.Start
				last.Old = e.Old + last.Old
				h.lastAt = now
				h.undone = h.undone[:0]
				return
			}
		}
		charEdit = utf8.RuneCountInString(e.New)+utf8.RuneCountInString(e.Old) == 1
	}
	h.done = append(h.done, e)
	if len(h.done) > h.limit {
		h.done = h.done[len(h.done)-h.limit:]
	}
	h.undone = h.undone[:0]
	h.typing = charEdit
	h.lastAt = now
}

// BreakTyping ends the current coalescing run, e.g. on cursor movement.
func (h *History) BreakTyping() { h.typing = false }

// CanUndo reports whether there is a step to undo.
func (h *History) CanUndo() bool { return len(h.done) > 0 }

// CanRedo reports whether there is a step to redo.
func (h *History) CanRedo() bool { return len(h.undone) > 0 }

// Undo reverts the last edit and returns the position the cursor should take.
func (h *History) Undo(d *Doc) (Pos, bool) {
	if len(h.done) == 0 {
		return Pos{}, false
	}
	e := h.done[len(h.done)-1]
	h.done = h.done[:len(h.done)-1]
	d.Replace(e.Start.Line, e.Start.Col, e.End.Line, e.End.Col, e.Old)
	h.undone = append(h.undone, e)
	h.typing = false
	return e.Start, true
}

// Redo re-applies the last undone edit.
func (h *History) Redo(d *Doc) (Pos, bool) {
	if len(h.undone) == 0 {
		return Pos{}, false
	}
	e := h.undone[len(h.undone)-1]
	h.undone = h.undone[:len(h.undone)-1]
	oldEnd := posAfter(e.Start, e.Old)
	d.Replace(e.Start.Line, e.Start.Col, oldEnd.Line, oldEnd.Col, e.New)
	h.done = append(h.done, e)
	h.typing = false
	return posAfter(e.Start, e.New), true
}

func posAfter(start Pos, text string) Pos {
	lines := strings.Split(text, "\n")
	if len(lines) == 1 {
		return Pos{Line: start.Line, Col: start.Col + utf8.RuneCountInString(text)}
	}
	return Pos{Line: start.Line + len(lines) - 1, Col: utf8.RuneCountInString(lines[len(lines)-1])}
}
