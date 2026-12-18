package editor

import (
	"testing"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

func TestInsertSmartPairsBracketsAndQuotes(t *testing.T) {
	b := newTestBuffer("")
	b.InsertSmart('(')
	if got := b.Line(0); got != "()" {
		t.Fatalf("line = %q, want ()", got)
	}
	if b.Cursor != (core.Pos{Line: 0, Col: 1}) {
		t.Fatalf("cursor = %+v, want inside pair", b.Cursor)
	}
	b.InsertSmart(')') // step over the closer
	if b.Cursor != (core.Pos{Line: 0, Col: 2}) || b.Line(0) != "()" {
		t.Fatalf("overtype: line=%q cursor=%+v", b.Line(0), b.Cursor)
	}
	b.InsertSmart('"')
	if got := b.Line(0); got != `()""` {
		t.Fatalf("quote pair = %q", got)
	}
	b.InsertSmart('"')
	if got := b.Line(0); got != `()""` || b.Cursor.Col != 4 {
		t.Fatalf("quote overtype: %q col=%d", got, b.Cursor.Col)
	}
}

func TestBackspaceSmartRemovesEmptyPair(t *testing.T) {
	b := newTestBuffer("")
	b.InsertSmart('{')
	b.BackspaceSmart()
	if got := b.Line(0); got != "" {
		t.Fatalf("line = %q, want empty", got)
	}
	if b.Cursor != (core.Pos{}) {
		t.Fatalf("cursor = %+v", b.Cursor)
	}
	// Backspace inside a non-empty pair removes only the opener.
	b.InsertSmart('(')
	b.InsertRune('x')
	b.MoveTo(0, 1, false)
	b.BackspaceSmart()
	if got := b.Line(0); got != "x)" {
		t.Fatalf("line = %q, want x)", got)
	}
}

func TestApostropheDoesNotPairInsideWord(t *testing.T) {
	b := newTestBuffer("don")
	b.MoveTo(0, 3, false)
	b.InsertSmart('\'')
	b.InsertRune('t')
	if got := b.Line(0); got != "don't" {
		t.Fatalf("line = %q", got)
	}
}
