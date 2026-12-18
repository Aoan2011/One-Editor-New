package editor

import (
	"reflect"
	"testing"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

func TestFindAllLiteralSmartCaseAndOverlaps(t *testing.T) {
	b := newTestBuffer(
		"func greet(name string) string {",
		"\tgreet(\"world\") // Greet again",
		"GREETING",
		"aaaa",
		"你好 greet 世界",
	)

	got := b.FindAll("greet")
	want := []Match{
		{Line: 0, Start: 5, End: 10},
		{Line: 1, Start: 1, End: 6},
		{Line: 1, Start: 19, End: 24},
		{Line: 2, Start: 0, End: 5},
		{Line: 4, Start: 3, End: 8},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FindAll(greet) = %#v\nwant %#v", got, want)
	}

	// Upper-case rune in the query switches to case-sensitive matching.
	got = b.FindAll("Greet")
	want = []Match{{Line: 1, Start: 19, End: 24}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FindAll(Greet) = %#v", got)
	}
	if got := b.FindAll("GREET"); len(got) != 1 || got[0].Line != 2 {
		t.Fatalf("FindAll(GREET) = %#v", got)
	}

	// Non-overlapping left-to-right.
	got = b.FindAll("aa")
	if !reflect.DeepEqual(got, []Match{{Line: 3, Start: 0, End: 2}, {Line: 3, Start: 2, End: 4}}) {
		t.Fatalf("FindAll(aa) = %#v", got)
	}

	// Empty query has no matches; regex metacharacters are literal.
	if got := b.FindAll(""); got != nil {
		t.Fatalf("FindAll(empty) = %#v", got)
	}
	if got := b.FindAll("string) string {"); len(got) != 1 || got[0].Start != 16 || got[0].End != 32 {
		t.Fatalf("literal query = %#v", got)
	}
}

func TestSelectRangeSetsAnchorAndCursor(t *testing.T) {
	b := newTestBuffer("hello world")
	b.MoveTo(0, 2, false)
	b.SelectRange(0, 6, 0, 11)
	if !b.HasSelection() {
		t.Fatal("expected a selection")
	}
	if start, end, ok := b.SelectionRange(); !ok || start.Col != 6 || end.Col != 11 {
		t.Fatalf("range = %+v %+v %v", start, end, ok)
	}
	if b.Cursor.Col != 11 {
		t.Fatalf("cursor = %+v", b.Cursor)
	}
	if got := b.SelectedText(); got != "world" {
		t.Fatalf("selected = %q", got)
	}
}

func TestReplaceMatchIsOneUndoStep(t *testing.T) {
	b := newTestBuffer("foo bar foo", "second foo line")
	matches := b.FindAll("foo")
	b.SelectRange(matches[0].Line, matches[0].Start, matches[0].Line, matches[0].End)
	b.ReplaceMatch(matches[1], "baz")
	if got := b.Line(0); got != "foo bar baz" {
		t.Fatalf("line = %q", got)
	}
	if !b.Doc.Dirty {
		t.Fatal("document should be dirty")
	}
	if b.Sel.Active {
		t.Fatal("replace should clear the selection")
	}
	if !b.Undo() || b.Line(0) != "foo bar foo" {
		t.Fatalf("undo left %q", b.Line(0))
	}
	if !b.Redo() || b.Line(0) != "foo bar baz" {
		t.Fatalf("redo left %q", b.Line(0))
	}
}

func TestReplaceMatchesIsSingleUndoStepAcrossLines(t *testing.T) {
	b := newTestBuffer("foo one foo", "middle", "foo three foo tail")
	matches := b.FindAll("foo")
	if len(matches) != 4 {
		t.Fatalf("matches = %#v", matches)
	}
	n := b.ReplaceMatches(matches, "qux")
	if n != 4 {
		t.Fatalf("replaced = %d, want 4", n)
	}
	want := []string{"qux one qux", "middle", "qux three qux tail"}
	if !reflect.DeepEqual(b.Doc.Lines, want) {
		t.Fatalf("lines = %#v", b.Doc.Lines)
	}
	// Cursor lands at the end of the last replacement.
	if b.Cursor != (core.Pos{Line: 2, Col: 13}) {
		t.Fatalf("cursor = %+v", b.Cursor)
	}
	// A single undo restores every replacement.
	if !b.Undo() {
		t.Fatal("undo failed")
	}
	orig := []string{"foo one foo", "middle", "foo three foo tail"}
	if !reflect.DeepEqual(b.Doc.Lines, orig) {
		t.Fatalf("after undo = %#v", b.Doc.Lines)
	}
	if !b.Redo() {
		t.Fatal("redo failed")
	}
	if !reflect.DeepEqual(b.Doc.Lines, want) {
		t.Fatalf("after redo = %#v", b.Doc.Lines)
	}
}

func TestReplaceMatchesWithMultilineTextAndSkipsInvalid(t *testing.T) {
	b := newTestBuffer("a foo b", "foo c")
	matches := []Match{
		{Line: 0, Start: 2, End: 5},
		{Line: 0, Start: 3, End: 4}, // overlaps previous, skipped
		{Line: 5, Start: 0, End: 1}, // out of range, skipped
		{Line: 1, Start: 0, End: 3},
	}
	n := b.ReplaceMatches(matches, "X\nY")
	if n != 2 {
		t.Fatalf("replaced = %d, want 2", n)
	}
	want := []string{"a X", "Y b", "X", "Y c"}
	if !reflect.DeepEqual(b.Doc.Lines, want) {
		t.Fatalf("lines = %#v", b.Doc.Lines)
	}
	if !b.Undo() {
		t.Fatal("undo failed")
	}
	if !reflect.DeepEqual(b.Doc.Lines, []string{"a foo b", "foo c"}) {
		t.Fatalf("after undo = %#v", b.Doc.Lines)
	}
	if n := b.ReplaceMatches(nil, "x"); n != 0 {
		t.Fatalf("empty replace = %d", n)
	}
}
