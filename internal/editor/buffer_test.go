package editor

import (
	"testing"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

func newTestBuffer(lines ...string) *Buffer {
	b := NewBuffer(core.NewDoc("", lines))
	now := time.Unix(1000, 0)
	b.Now = func() time.Time {
		now = now.Add(5 * time.Millisecond)
		return now
	}
	return b
}

func TestTypingAndUndo(t *testing.T) {
	b := newTestBuffer("")
	for _, r := range "hi!" {
		b.InsertRune(r)
	}
	if got := b.Line(0); got != "hi!" {
		t.Fatalf("line = %q", got)
	}
	if b.Cursor != (core.Pos{Line: 0, Col: 3}) {
		t.Fatalf("cursor = %+v", b.Cursor)
	}
	if !b.Undo() || b.Line(0) != "" {
		t.Fatalf("undo left %q", b.Line(0))
	}
	if !b.Redo() || b.Line(0) != "hi!" {
		t.Fatalf("redo left %q", b.Line(0))
	}
}

func TestEnterKeepsIndentAndBackspaceJoinsLines(t *testing.T) {
	b := newTestBuffer("    foo")
	b.MoveTo(0, 7, false)
	b.InsertNewline()
	b.InsertRune('b')
	if got := b.Line(0); got != "    foo" {
		t.Fatalf("line 0 = %q", got)
	}
	if got := b.Line(1); got != "    b" {
		t.Fatalf("line 1 = %q", got)
	}
	b.MoveTo(1, 4, false)
	b.Backspace() // deletes the space before b
	if got := b.Line(1); got != "   b" {
		t.Fatalf("after backspace = %q", got)
	}
	b.MoveTo(1, 0, false)
	b.Backspace() // joins with line 0
	if b.LineCount() != 1 || b.Line(0) != "    foo   b" {
		t.Fatalf("joined = %q (lines %d)", b.Line(0), b.LineCount())
	}
	if b.Cursor != (core.Pos{Line: 0, Col: 7}) {
		t.Fatalf("cursor = %+v", b.Cursor)
	}
}

func TestSelectionReplaceAndCut(t *testing.T) {
	b := newTestBuffer("hello world")
	b.MoveTo(0, 6, false)
	b.MoveTo(0, 11, true) // select "world"
	if got := b.SelectedText(); got != "world" {
		t.Fatalf("selected = %q", got)
	}
	b.InsertRune('!')
	if b.Line(0) != "hello !" || b.HasSelection() {
		t.Fatalf("line after replace = %q selection=%v", b.Line(0), b.HasSelection())
	}
	if !b.Undo() || b.Line(0) != "hello world" {
		t.Fatalf("undo = %q", b.Line(0))
	}
	b.SelectAll()
	if cut := b.CutSelection(); cut != "hello world" || b.Line(0) != "" {
		t.Fatalf("cut = %q line = %q", cut, b.Line(0))
	}
}

func TestVerticalMovementKeepsGoalColumn(t *testing.T) {
	b := newTestBuffer("abcdef", "x", "abcdef")
	b.MoveTo(0, 4, false)
	b.MoveVertical(1, false)
	if b.Cursor != (core.Pos{Line: 1, Col: 1}) {
		t.Fatalf("short line cursor = %+v", b.Cursor)
	}
	b.MoveVertical(1, false)
	if b.Cursor != (core.Pos{Line: 2, Col: 4}) {
		t.Fatalf("goal column lost: %+v", b.Cursor)
	}
}

func TestTabInsertsSpaces(t *testing.T) {
	b := newTestBuffer("ab")
	b.MoveTo(0, 2, false)
	b.InsertTab()
	if b.Line(0) != "ab  " {
		t.Fatalf("line = %q", b.Line(0))
	}
}
