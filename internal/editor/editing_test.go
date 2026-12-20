package editor

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

func TestMultiCursorTypingAndUndoOneStep(t *testing.T) {
	b := newTestBuffer("foo bar foo", "baz foo")
	b.MoveTo(0, 1, false)
	if b.SelectNextOccurrence() {
		t.Fatal("first Ctrl+D only selects the word")
	}
	if got := b.SelectedText(); got != "foo" {
		t.Fatalf("selected = %q", got)
	}
	if b.Cursor != (core.Pos{Line: 0, Col: 3}) {
		t.Fatalf("cursor = %+v", b.Cursor)
	}
	if !b.SelectNextOccurrence() {
		t.Fatal("second Ctrl+D should add a cursor")
	}
	if b.CursorCount() != 2 {
		t.Fatalf("cursors = %d", b.CursorCount())
	}
	b.InsertRune('X')
	if b.Line(0) != "X bar X" || b.Line(1) != "baz foo" {
		t.Fatalf("lines = %q / %q", b.Line(0), b.Line(1))
	}
	if b.Cursor != (core.Pos{Line: 0, Col: 1}) {
		t.Fatalf("primary cursor = %+v", b.Cursor)
	}
	extras := b.ExtraCursors()
	if len(extras) != 1 || extras[0] != (core.Pos{Line: 0, Col: 7}) {
		t.Fatalf("extras = %+v", extras)
	}
	if !b.Undo() {
		t.Fatal("undo failed")
	}
	if b.Line(0) != "foo bar foo" || b.Line(1) != "baz foo" {
		t.Fatalf("after undo = %q / %q", b.Line(0), b.Line(1))
	}
	if b.CursorCount() != 1 {
		t.Fatalf("undo should collapse cursors, got %d", b.CursorCount())
	}
	if !b.Redo() || b.Line(0) != "X bar X" {
		t.Fatalf("redo = %q", b.Line(0))
	}
}

func TestSelectAllOccurrencesAndUndoCursor(t *testing.T) {
	b := newTestBuffer("ab ab", "ab")
	b.MoveTo(0, 1, false)
	if !b.SelectAllOccurrences() {
		t.Fatal("select all failed")
	}
	if b.CursorCount() != 3 {
		t.Fatalf("cursors = %d, want 3", b.CursorCount())
	}
	if got := b.SelectedText(); got != "ab" {
		t.Fatalf("selected = %q", got)
	}
	// Undo the cursor addition.
	if !b.UndoCursor() || b.CursorCount() != 1 || b.SelectedText() != "ab" {
		t.Fatalf("undoCursor: count=%d sel=%q", b.CursorCount(), b.SelectedText())
	}
	// Use Ctrl+K L again and replace all matches in one step.
	b.SelectAllOccurrences()
	b.InsertRune('X')
	if b.Line(0) != "X X" || b.Line(1) != "X" {
		t.Fatalf("lines = %q / %q", b.Line(0), b.Line(1))
	}
	if !b.Undo() || b.Line(0) != "ab ab" || b.Line(1) != "ab" {
		t.Fatalf("undo = %q / %q", b.Line(0), b.Line(1))
	}
}

func TestMultiCursorBackspaceDeleteNewlinePairs(t *testing.T) {
	b := newTestBuffer("foo", "bar")
	b.MoveTo(0, 1, false)
	b.AddCursorAt(core.Pos{Line: 1, Col: 1})
	b.InsertRune('X')
	if b.Line(0) != "fXoo" || b.Line(1) != "bXar" {
		t.Fatalf("insert = %q / %q", b.Line(0), b.Line(1))
	}
	b.Backspace()
	if b.Line(0) != "foo" || b.Line(1) != "bar" {
		t.Fatalf("backspace = %q / %q", b.Line(0), b.Line(1))
	}
	b.Delete()
	if b.Line(0) != "fo" || b.Line(1) != "br" {
		t.Fatalf("delete = %q / %q", b.Line(0), b.Line(1))
	}

	// Newlines at several cursors, then paired typing on the new lines.
	n := newTestBuffer("foo", "bar")
	n.MoveTo(0, 3, false)
	n.AddCursorAt(core.Pos{Line: 1, Col: 3})
	n.InsertNewline()
	if !reflect.DeepEqual(n.Doc.Lines, []string{"foo", "", "bar", ""}) {
		t.Fatalf("after newline = %#v", n.Doc.Lines)
	}
	if n.CursorCount() != 2 {
		t.Fatalf("cursors = %d", n.CursorCount())
	}
	n.InsertSmart('(')
	if n.CursorCount() != 2 {
		t.Fatalf("cursors after pair = %d", n.CursorCount())
	}
	if n.Line(1) != "()" || n.Line(3) != "()" {
		t.Fatalf("paired lines = %q / %q", n.Line(1), n.Line(3))
	}
	if n.Cursor != (core.Pos{Line: 1, Col: 1}) {
		t.Fatalf("cursor after pair = %+v", n.Cursor)
	}
	n.InsertSmart(')') // steps over both closers
	if n.Line(1) != "()" || n.Line(3) != "()" {
		t.Fatalf("after step over = %q / %q", n.Line(1), n.Line(3))
	}
	if n.Cursor != (core.Pos{Line: 1, Col: 2}) {
		t.Fatalf("cursor after step over = %+v", n.Cursor)
	}
	// Move back inside the pairs and remove both empty pairs.
	n.MoveLeft(false)
	n.BackspaceSmart()
	if n.Line(1) != "" || n.Line(3) != "" {
		t.Fatalf("after backspaceSmart = %q / %q", n.Line(1), n.Line(3))
	}
}

func TestAddCursorAboveBelowKeepsColumnAndSkipsFoldedLines(t *testing.T) {
	b := newTestBuffer("abcdef", "x", "abcdef", "abcdef")
	b.MoveTo(0, 4, false)
	if !b.AddCursorBelow() {
		t.Fatal("add below should succeed")
	}
	b.AddCursorBelow()
	b.AddCursorBelow()
	if b.CursorCount() != 4 {
		t.Fatalf("cursors = %d, want 4", b.CursorCount())
	}
	extras := b.ExtraCursors()
	foundLine1, foundLine2, foundLine3 := false, false, false
	for _, p := range extras {
		switch p {
		case (core.Pos{Line: 1, Col: 1}):
			foundLine1 = true
		case (core.Pos{Line: 2, Col: 4}):
			foundLine2 = true
		case (core.Pos{Line: 3, Col: 4}):
			foundLine3 = true
		}
	}
	if !foundLine1 || !foundLine2 || !foundLine3 {
		t.Fatalf("extras = %+v", extras)
	}
	b.InsertRune('!')
	if b.Line(2) != "abcd!ef" || b.Line(3) != "abcd!ef" || b.Line(1) != "x!" {
		t.Fatalf("lines = %q / %q / %q", b.Line(1), b.Line(2), b.Line(3))
	}
	if b.MoveLineUp() {
		t.Fatal("line op should collapse cursors first")
	}
	// Folded lines are skipped when adding a cursor: from line 2 the line
	// above is hidden, so the cursor lands on the fold header (line 0).
	f := newTestBuffer("root", "  child", "next")
	f.CollapseAllFolds()
	f.MoveTo(2, 0, false)
	if !f.AddCursorAbove() {
		t.Fatalf("cursor should skip folded line 1 and land on header")
	}
	if ex := f.ExtraCursors(); len(ex) != 1 || ex[0] != (core.Pos{Line: 0, Col: 0}) {
		t.Fatalf("extras = %+v", ex)
	}
	if f.AddCursorAbove() {
		t.Fatal("nothing above line 0")
	}
}

func TestSplitSelectionToLines(t *testing.T) {
	b := newTestBuffer("aa", "bbbb", "cc")
	b.SelectRange(0, 1, 2, 2)
	if !b.SplitSelectionToLines() {
		t.Fatal("split failed")
	}
	if b.CursorCount() != 3 {
		t.Fatalf("cursors = %d", b.CursorCount())
	}
	extras := b.ExtraCursors()
	if extras[0] != (core.Pos{Line: 1, Col: 4}) || extras[1] != (core.Pos{Line: 2, Col: 2}) {
		t.Fatalf("extras = %+v", extras)
	}
	b.InsertRune('!')
	if b.Line(0) != "aa!" || b.Line(1) != "bbbb!" || b.Line(2) != "cc!" {
		t.Fatalf("lines = %q / %q / %q", b.Line(0), b.Line(1), b.Line(2))
	}
	if !b.Undo() || b.Line(0) != "aa" || b.Line(1) != "bbbb" || b.Line(2) != "cc" {
		t.Fatalf("undo = %#v", b.Doc.Lines)
	}
}

func TestMultiCursorMovementAndEscapeCollapse(t *testing.T) {
	b := newTestBuffer("abcd", "efgh")
	b.MoveTo(0, 0, false)
	b.AddCursorAt(core.Pos{Line: 1, Col: 3})
	b.MoveRight(false)
	if b.Cursor != (core.Pos{Line: 0, Col: 1}) {
		t.Fatalf("primary = %+v", b.Cursor)
	}
	if ex := b.ExtraCursors(); len(ex) != 1 || ex[0] != (core.Pos{Line: 1, Col: 4}) {
		t.Fatalf("extras = %+v", ex)
	}
	b.MoveVertical(-1, false) // primary clamps at line 0; extra moves to line 0
	if b.CursorCount() != 2 {
		t.Fatalf("cursors = %d", b.CursorCount())
	}
	b.CollapseCursors()
	if b.CursorCount() != 1 {
		t.Fatalf("collapse left %d cursors", b.CursorCount())
	}
}

func TestLineOperations(t *testing.T) {
	b := newTestBuffer("one", "two", "three")
	b.MoveTo(1, 2, false)
	if !b.MoveLineUp() {
		t.Fatal("move up failed")
	}
	if !reflect.DeepEqual(b.Doc.Lines, []string{"two", "one", "three"}) {
		t.Fatalf("lines = %#v", b.Doc.Lines)
	}
	if b.Cursor != (core.Pos{Line: 0, Col: 2}) {
		t.Fatalf("cursor = %+v", b.Cursor)
	}
	if !b.Undo() || !reflect.DeepEqual(b.Doc.Lines, []string{"one", "two", "three"}) {
		t.Fatalf("undo = %#v", b.Doc.Lines)
	}
	// Moving the first line up is a no-op.
	b.MoveTo(0, 0, false)
	if b.MoveLineUp() {
		t.Fatal("move up at line 0 should fail")
	}
	// Selection multi-line block moves together.
	b.SelectRange(0, 0, 1, 3)
	if !b.MoveLineDown() {
		t.Fatal("move down failed")
	}
	if !reflect.DeepEqual(b.Doc.Lines, []string{"three", "one", "two"}) {
		t.Fatalf("lines = %#v", b.Doc.Lines)
	}
	if got := b.SelectedText(); got != "one\ntwo" {
		t.Fatalf("selection after move = %q", got)
	}

	// Delete line.
	d := newTestBuffer("a", "b", "c")
	d.MoveTo(1, 0, false)
	if !d.DeleteLine() || !reflect.DeepEqual(d.Doc.Lines, []string{"a", "c"}) || d.Cursor != (core.Pos{Line: 1, Col: 0}) {
		t.Fatalf("delete middle = %#v cursor %+v", d.Doc.Lines, d.Cursor)
	}
	d.MoveTo(1, 1, false)
	if !d.DeleteLine() || !reflect.DeepEqual(d.Doc.Lines, []string{"a"}) || d.Cursor != (core.Pos{Line: 0, Col: 0}) {
		t.Fatalf("delete last = %#v cursor %+v", d.Doc.Lines, d.Cursor)
	}
	if !d.DeleteLine() || !reflect.DeepEqual(d.Doc.Lines, []string{""}) {
		t.Fatalf("delete only = %#v", d.Doc.Lines)
	}

	// Insert below / above.
	e := newTestBuffer("a", "b")
	e.MoveTo(0, 1, false)
	e.InsertLineBelow()
	if !reflect.DeepEqual(e.Doc.Lines, []string{"a", "", "b"}) || e.Cursor != (core.Pos{Line: 1, Col: 0}) {
		t.Fatalf("insert below = %#v cursor %+v", e.Doc.Lines, e.Cursor)
	}
	e.MoveTo(2, 1, false)
	e.InsertLineAbove()
	if !reflect.DeepEqual(e.Doc.Lines, []string{"a", "", "", "b"}) || e.Cursor != (core.Pos{Line: 2, Col: 0}) {
		t.Fatalf("insert above = %#v cursor %+v", e.Doc.Lines, e.Cursor)
	}

	// Duplicate.
	dup := newTestBuffer("xx", "yy")
	dup.MoveTo(0, 1, false)
	if !dup.DuplicateLine() {
		t.Fatal("duplicate failed")
	}
	if !reflect.DeepEqual(dup.Doc.Lines, []string{"xx", "xx", "yy"}) || dup.Cursor != (core.Pos{Line: 1, Col: 1}) {
		t.Fatalf("duplicate = %#v cursor %+v", dup.Doc.Lines, dup.Cursor)
	}

	// Join adds one space and leaves the caret where the join happened.
	j := newTestBuffer("foo", "   bar", "baz")
	j.MoveTo(0, 2, false)
	if !j.JoinLines() {
		t.Fatal("join failed")
	}
	if !reflect.DeepEqual(j.Doc.Lines, []string{"foo bar", "baz"}) || j.Cursor != (core.Pos{Line: 0, Col: 3}) {
		t.Fatalf("join = %#v cursor %+v", j.Doc.Lines, j.Cursor)
	}
	if !j.Undo() || !reflect.DeepEqual(j.Doc.Lines, []string{"foo", "   bar", "baz"}) {
		t.Fatalf("join undo = %#v", j.Doc.Lines)
	}
	// Joining across a selection joins all lines.
	j.SelectRange(0, 0, 2, 1)
	if !j.JoinLines() {
		t.Fatal("join selection failed")
	}
	if !reflect.DeepEqual(j.Doc.Lines, []string{"foo bar baz"}) {
		t.Fatalf("join selection = %#v", j.Doc.Lines)
	}
}

func TestTextTransforms(t *testing.T) {
	b := newTestBuffer("hello world")
	b.SelectRange(0, 0, 0, 5)
	if n := b.TransformUppercase(); n != 1 {
		t.Fatalf("n = %d", n)
	}
	if b.Line(0) != "HELLO world" || b.SelectedText() != "HELLO" {
		t.Fatalf("upper = %q sel %q", b.Line(0), b.SelectedText())
	}
	b.TransformLowercase()
	if b.Line(0) != "hello world" {
		t.Fatalf("lower = %q", b.Line(0))
	}
	if got := TitleCase("hello WORLD foo-bar_baz 42x"); got != "Hello World Foo-Bar_Baz 42x" {
		t.Fatalf("TitleCase = %q", got)
	}
	// Case transforms only touch selections.
	c := newTestBuffer("abc")
	c.MoveTo(0, 1, false)
	if n := c.TransformUppercase(); n != 0 || c.Line(0) != "abc" {
		t.Fatalf("no selection changed: n=%d line=%q", n, c.Line(0))
	}
	// Multiple selections transform and undo as one step.
	m := newTestBuffer("ab ab ab")
	m.MoveTo(0, 0, false)
	m.SelectAllOccurrences()
	m.TransformUppercase()
	if m.Line(0) != "AB AB AB" || m.CursorCount() != 3 {
		t.Fatalf("multi transform = %q cursors=%d", m.Line(0), m.CursorCount())
	}
	if !m.Undo() || m.Line(0) != "ab ab ab" {
		t.Fatalf("multi undo = %q", m.Line(0))
	}

	s := newTestBuffer("c", "a", "b", "a", "")
	if !s.SortLinesAscending() || !reflect.DeepEqual(s.Doc.Lines, []string{"a", "a", "b", "c", ""}) {
		t.Fatalf("sort asc = %#v", s.Doc.Lines)
	}
	if !s.SortLinesDescending() || !reflect.DeepEqual(s.Doc.Lines, []string{"c", "b", "a", "a", ""}) {
		t.Fatalf("sort desc = %#v", s.Doc.Lines)
	}
	if !s.ReverseLines() || !reflect.DeepEqual(s.Doc.Lines, []string{"a", "a", "b", "c", ""}) {
		t.Fatalf("reverse = %#v", s.Doc.Lines)
	}
	u := newTestBuffer("b", "a", "b", "c", "a")
	if !u.UniqueLines() || !reflect.DeepEqual(u.Doc.Lines, []string{"b", "a", "c"}) {
		t.Fatalf("unique = %#v", u.Doc.Lines)
	}
	// Selection-scoped sort only touches selected lines.
	sel := newTestBuffer("z", "c", "a")
	sel.SelectRange(1, 0, 2, 1)
	sel.SortLinesAscending()
	if !reflect.DeepEqual(sel.Doc.Lines, []string{"z", "a", "c"}) {
		t.Fatalf("selected sort = %#v", sel.Doc.Lines)
	}
	tr := newTestBuffer("a  ", "b\t", "c")
	tr.MoveTo(1, 2, false)
	if n := tr.TrimTrailingWhitespace(); n != 2 {
		t.Fatalf("trim changed = %d", n)
	}
	if !reflect.DeepEqual(tr.Doc.Lines, []string{"a", "b", "c"}) || tr.Cursor != (core.Pos{Line: 1, Col: 1}) {
		t.Fatalf("trim = %#v cursor %+v", tr.Doc.Lines, tr.Cursor)
	}
}

func TestToggleComment(t *testing.T) {
	b := newTestBuffer("func f() {", "    x := 1", "}")
	b.MoveTo(0, 3, false)
	if !b.ToggleComment("go") || b.Line(0) != "// func f() {" {
		t.Fatalf("go comment = %q", b.Line(0))
	}
	if !b.ToggleComment("go") || b.Line(0) != "func f() {" {
		t.Fatalf("go uncomment = %q", b.Line(0))
	}
	b.SelectRange(0, 0, 2, 0) // lines 0 and 1 (ends at col 0 of line 2)
	if !b.ToggleComment("go") {
		t.Fatal("multi comment failed")
	}
	if b.Line(0) != "// func f() {" || b.Line(1) != "    // x := 1" || b.Line(2) != "}" {
		t.Fatalf("commented = %#v", b.Doc.Lines)
	}
	b.SelectRange(0, 0, 2, 0)
	b.ToggleComment("go")
	if b.Line(0) != "func f() {" || b.Line(1) != "    x := 1" {
		t.Fatalf("uncommented = %#v", b.Doc.Lines)
	}
	// Mixed commented state comments every line again (no double toggle).
	b.SelectRange(0, 0, 2, 0)
	b.ToggleComment("go")
	if b.Line(0) != "// func f() {" || b.Line(1) != "    // x := 1" {
		t.Fatalf("re-commented = %#v", b.Doc.Lines)
	}
	if !b.Undo() || b.Line(0) != "func f() {" {
		t.Fatalf("undo comment = %q", b.Line(0))
	}

	py := newTestBuffer("def f():")
	py.ToggleComment("python")
	if py.Line(0) != "# def f():" {
		t.Fatalf("python = %q", py.Line(0))
	}
	html := newTestBuffer("hello")
	html.ToggleComment("html")
	if html.Line(0) != "<!-- hello -->" {
		t.Fatalf("html = %q", html.Line(0))
	}
	html.ToggleComment("html")
	if html.Line(0) != "hello" {
		t.Fatalf("html uncomment = %q", html.Line(0))
	}
	empty := newTestBuffer("")
	empty.ToggleComment("go")
	if empty.Line(0) != "// " {
		t.Fatalf("empty comment = %q", empty.Line(0))
	}
	empty.ToggleComment("go")
	if empty.Line(0) != "" {
		t.Fatalf("empty uncomment = %q", empty.Line(0))
	}
}

func TestWordNavigationAndDeletion(t *testing.T) {
	b := newTestBuffer("foo bar-baz")
	b.MoveTo(0, 0, false)
	b.MoveWordRight(false)
	if b.Cursor.Col != 3 {
		t.Fatalf("right 1 = %+v", b.Cursor)
	}
	b.MoveWordRight(false)
	if b.Cursor.Col != 4 {
		t.Fatalf("right 2 = %+v", b.Cursor)
	}
	b.MoveWordRight(false)
	if b.Cursor.Col != 7 {
		t.Fatalf("right 3 = %+v", b.Cursor)
	}
	b.MoveWordRight(false)
	if b.Cursor.Col != 8 {
		t.Fatalf("right 4 = %+v", b.Cursor)
	}
	b.MoveWordRight(false)
	if b.Cursor.Col != 11 {
		t.Fatalf("right 5 = %+v", b.Cursor)
	}
	b.MoveWordLeft(false)
	if b.Cursor.Col != 8 {
		t.Fatalf("left 1 = %+v", b.Cursor)
	}
	b.MoveWordLeft(false)
	if b.Cursor.Col != 7 {
		t.Fatalf("left 2 = %+v", b.Cursor)
	}
	b.MoveWordLeft(false)
	if b.Cursor.Col != 4 {
		t.Fatalf("left 3 = %+v", b.Cursor)
	}
	b.MoveWordLeft(false)
	if b.Cursor.Col != 0 {
		t.Fatalf("left 4 = %+v", b.Cursor)
	}
	b.MoveWordLeft(false)
	if b.Cursor.Col != 0 {
		t.Fatalf("left at start = %+v", b.Cursor)
	}
	// Wraps across lines at line boundaries.
	ml := newTestBuffer("one", "two")
	ml.MoveTo(0, 3, false)
	ml.MoveWordRight(false)
	if ml.Cursor != (core.Pos{Line: 1, Col: 0}) {
		t.Fatalf("wrap right = %+v", ml.Cursor)
	}
	ml.MoveWordLeft(false)
	if ml.Cursor != (core.Pos{Line: 0, Col: 3}) {
		t.Fatalf("wrap left = %+v", ml.Cursor)
	}
	// Unicode word boundaries.
	u := newTestBuffer("你好，世界")
	u.MoveTo(0, 0, false)
	u.MoveWordRight(false)
	if u.Cursor.Col != 2 {
		t.Fatalf("unicode right 1 = %+v", u.Cursor)
	}
	u.MoveWordRight(false)
	if u.Cursor.Col != 3 {
		t.Fatalf("unicode right 2 = %+v", u.Cursor)
	}
	u.MoveWordRight(false)
	if u.Cursor.Col != 5 {
		t.Fatalf("unicode right 3 = %+v", u.Cursor)
	}

	d := newTestBuffer("foo bar baz")
	d.MoveTo(0, 7, false)
	d.DeleteWordLeft()
	if d.Line(0) != "foo  baz" || d.Cursor.Col != 4 {
		t.Fatalf("deleteWordLeft = %q cursor %+v", d.Line(0), d.Cursor)
	}
	d.MoveTo(0, 0, false)
	d.DeleteWordRight()
	if d.Line(0) != "  baz" || d.Cursor.Col != 0 {
		t.Fatalf("deleteWordRight = %q cursor %+v", d.Line(0), d.Cursor)
	}

	// Smart Home toggles between first non-blank and column 0.
	h := newTestBuffer("    foo")
	h.MoveTo(0, 7, false)
	h.MoveToLineStart(false)
	if h.Cursor.Col != 4 {
		t.Fatalf("smart home 1 = %+v", h.Cursor)
	}
	h.MoveToLineStart(false)
	if h.Cursor.Col != 0 {
		t.Fatalf("smart home 2 = %+v", h.Cursor)
	}
	h.MoveToLineStart(false)
	if h.Cursor.Col != 4 {
		t.Fatalf("smart home 3 = %+v", h.Cursor)
	}
	h.MoveToFileStart(false)
	h.MoveToFileEnd(true)
	if !h.HasSelection() || h.Cursor != (core.Pos{Line: 0, Col: 7}) {
		t.Fatalf("select to file end = %+v sel=%v", h.Cursor, h.HasSelection())
	}
}

func TestBracketMatching(t *testing.T) {
	b := newTestBuffer("(a [b] c)", "func {", "  x", "}")
	cases := []struct {
		pos      core.Pos
		open     core.Pos
		close    core.Pos
		wantJump core.Pos
	}{
		{core.Pos{Line: 0, Col: 0}, core.Pos{Line: 0, Col: 0}, core.Pos{Line: 0, Col: 8}, core.Pos{Line: 0, Col: 8}},
		{core.Pos{Line: 0, Col: 3}, core.Pos{Line: 0, Col: 3}, core.Pos{Line: 0, Col: 5}, core.Pos{Line: 0, Col: 5}},
		{core.Pos{Line: 0, Col: 8}, core.Pos{Line: 0, Col: 0}, core.Pos{Line: 0, Col: 8}, core.Pos{Line: 0, Col: 0}},
		{core.Pos{Line: 0, Col: 9}, core.Pos{Line: 0, Col: 0}, core.Pos{Line: 0, Col: 8}, core.Pos{Line: 0, Col: 0}},
		{core.Pos{Line: 1, Col: 5}, core.Pos{Line: 1, Col: 5}, core.Pos{Line: 3, Col: 0}, core.Pos{Line: 3, Col: 0}},
	}
	for _, c := range cases {
		m := b.MatchBracketAt(c.pos)
		if !m.OK || m.Open != c.open || m.Close != c.close {
			t.Fatalf("MatchBracketAt(%+v) = %+v", c.pos, m)
		}
		b.MoveTo(c.pos.Line, c.pos.Col, false)
		if !b.JumpToMatchingBracket() {
			t.Fatalf("jump from %+v failed", c.pos)
		}
		if b.Cursor != c.wantJump {
			t.Fatalf("jump from %+v -> %+v, want %+v", c.pos, b.Cursor, c.wantJump)
		}
	}
	if m := b.MatchBracketAt(core.Pos{Line: 1, Col: 0}); m.OK {
		t.Fatalf("non-bracket position should not match: %+v", m)
	}
	bad := newTestBuffer("(a [b) c]")
	if bad.MatchBracketAt(core.Pos{Line: 0, Col: 0}).OK {
		t.Fatalf("crossing brackets should not match: %+v", bad.MatchBracketAt(core.Pos{Line: 0, Col: 0}))
	}
	if bad.MatchBracketAt(core.Pos{Line: 0, Col: 3}).OK {
		t.Fatalf("bracket opened before a bad closer should not match: %+v", bad.MatchBracketAt(core.Pos{Line: 0, Col: 3}))
	}
	nested := newTestBuffer("([x])")
	if m := nested.MatchBracketAt(core.Pos{Line: 0, Col: 1}); !m.OK || m.Close != (core.Pos{Line: 0, Col: 3}) {
		t.Fatalf("nested bracket = %+v", m)
	}
	if m := nested.MatchBracketAt(core.Pos{Line: 0, Col: 0}); !m.OK || m.Close != (core.Pos{Line: 0, Col: 4}) {
		t.Fatalf("outer bracket = %+v", m)
	}
}

func TestCodeFolding(t *testing.T) {
	b := newTestBuffer(
		"func main() {",
		"    if x {",
		"        a()",
		"    }",
		"    b()",
		"}",
		"tail",
	)
	ranges := FoldableRanges(b.Doc.Lines)
	if !reflect.DeepEqual(ranges, []FoldRange{{Start: 0, End: 4}, {Start: 1, End: 2}}) {
		t.Fatalf("ranges = %+v", ranges)
	}
	if !b.FoldStartAt(0) || !b.FoldStartAt(1) || b.FoldStartAt(3) || b.FoldStartAt(6) {
		t.Fatal("FoldStartAt mismatch")
	}
	if !b.ToggleFold(0) {
		t.Fatal("toggle failed")
	}
	for _, l := range []int{1, 2, 3, 4} {
		if !b.IsHidden(l) {
			t.Fatalf("line %d should be hidden", l)
		}
	}
	if b.IsHidden(0) || b.IsHidden(5) {
		t.Fatal("header and following lines are visible")
	}
	if b.HiddenLineCount() != 4 {
		t.Fatalf("hidden = %d", b.HiddenLineCount())
	}
	if got := b.FoldSummary(0); got != "⋯ 4 lines" {
		t.Fatalf("summary = %q", got)
	}
	// Vertical movement skips folded lines.
	b.MoveTo(0, 0, false)
	b.MoveVertical(1, false)
	if b.Cursor.Line != 5 {
		t.Fatalf("down from header = %+v", b.Cursor)
	}
	b.MoveVertical(-1, false)
	if b.Cursor.Line != 0 {
		t.Fatalf("up into fold lands on header: %+v", b.Cursor)
	}
	b.MoveTo(5, 0, false)
	b.MoveVertical(-1, false)
	if b.Cursor.Line != 0 {
		t.Fatalf("up from after fold = %+v", b.Cursor)
	}
	// Unfold by toggling the header.
	b.ToggleFold(0)
	if b.IsHidden(2) {
		t.Fatal("unfold hides nothing")
	}
	// Collapse all, then expand all.
	if n := b.CollapseAllFolds(); n != 2 {
		t.Fatalf("collapse all = %d", n)
	}
	if b.FoldedCount() != 2 || b.HiddenLineCount() != 4 {
		t.Fatalf("folds = %d hidden = %d", b.FoldedCount(), b.HiddenLineCount())
	}
	if !b.ExpandAllFolds() || b.FoldedCount() != 0 {
		t.Fatal("expand all failed")
	}
	// UnfoldLine opens folds hiding a jump target.
	b.CollapseAllFolds()
	b.UnfoldLine(3)
	if b.IsHidden(3) {
		t.Fatal("UnfoldLine should reveal line 3")
	}
	b.CollapseAllFolds()
	b.MoveTo(2, 0, false)
	b.InsertRune('x')
	if b.FoldedCount() != 0 {
		t.Fatalf("edit should clear folds, got %d", b.FoldedCount())
	}
}

func TestFindOptionsRegexAndReplace(t *testing.T) {
	b := newTestBuffer("foo Foo bar", "a1 b2 c3", "foo")
	if got := b.FindWithOptions("foo", FindOptions{}); len(got) != 3 {
		t.Fatalf("smart-case matches = %+v", got)
	}
	if got := b.FindWithOptions("foo", FindOptions{CaseSensitive: true}); len(got) != 2 {
		t.Fatalf("case-sensitive matches = %+v", got)
	}
	if got := b.FindWithOptions("Foo", FindOptions{}); len(got) != 1 || got[0].Line != 0 || got[0].Start != 4 {
		t.Fatalf("smart-case uppercase = %+v", got)
	}
	re := b.FindWithOptions(`([a-z])(\d)`, FindOptions{Regex: true, CaseSensitive: true})
	want := []Match{{Line: 1, Start: 0, End: 2}, {Line: 1, Start: 3, End: 5}, {Line: 1, Start: 6, End: 8}}
	if !reflect.DeepEqual(re, want) {
		t.Fatalf("regex = %+v", re)
	}
	// Regex search defaults to case-insensitive until case sensitivity is on.
	if got := b.FindWithOptions("FOO", FindOptions{Regex: true}); len(got) != 3 {
		t.Fatalf("regex insensitive = %+v", got)
	}
	if got := b.FindWithOptions("Foo", FindOptions{Regex: true, CaseSensitive: true}); len(got) != 1 {
		t.Fatalf("regex sensitive = %+v", got)
	}
	if got := b.FindWithOptions("FOO", FindOptions{Regex: true, CaseSensitive: true}); len(got) != 0 {
		t.Fatalf("regex sensitive no match = %+v", got)
	}
	if got := b.FindWithOptions(`(`, FindOptions{Regex: true}); len(got) != 0 {
		t.Fatalf("invalid regex = %+v", got)
	}
	// Regex replacement expands capture groups.
	if n := b.ReplaceAllWith(`([a-z])(\d)`, "$2$1", FindOptions{Regex: true, CaseSensitive: true}); n != 3 {
		t.Fatalf("replaced = %d", n)
	}
	if b.Line(1) != "1a 2b 3c" {
		t.Fatalf("line = %q", b.Line(1))
	}
	if !b.Undo() || b.Line(1) != "a1 b2 c3" {
		t.Fatalf("undo = %q", b.Line(1))
	}
	// Literal replace-all is a single undo step and supports multiline text.
	if n := b.ReplaceAllWith("foo", "X\nY", FindOptions{}); n != 3 {
		t.Fatalf("literal replaced = %d", n)
	}
	wantLines := []string{"X", "Y X", "Y bar", "a1 b2 c3", "X", "Y"}
	if !reflect.DeepEqual(b.Doc.Lines, wantLines) {
		t.Fatalf("lines = %#v", b.Doc.Lines)
	}
	if !b.Undo() || b.Line(0) != "foo Foo bar" || b.LineCount() != 3 {
		t.Fatalf("undo = %#v", b.Doc.Lines)
	}
	// FindNext / FindPrev wrap around.
	m, ok := b.FindNext("foo", FindOptions{}, core.Pos{Line: 0, Col: 1}, true)
	if !ok || m.Line != 0 || m.Start != 4 {
		t.Fatalf("next = %+v %v", m, ok)
	}
	m, ok = b.FindNext("foo", FindOptions{}, core.Pos{Line: 2, Col: 3}, true)
	if !ok || m.Line != 0 || m.Start != 0 {
		t.Fatalf("next wrap = %+v %v", m, ok)
	}
	m, ok = b.FindPrev("foo", FindOptions{}, core.Pos{Line: 2, Col: 3}, true)
	if !ok || m.Line != 2 || m.Start != 0 {
		t.Fatalf("prev = %+v %v", m, ok)
	}
	m, ok = b.FindPrev("foo", FindOptions{}, core.Pos{Line: 0, Col: 0}, true)
	if !ok || m.Line != 2 {
		t.Fatalf("prev wrap = %+v %v", m, ok)
	}
	if _, ok := b.FindNext("nope", FindOptions{}, core.Pos{}, true); ok {
		t.Fatal("no match should not succeed")
	}
}

func TestAutoIndentDedentAndClose(t *testing.T) {
	b := newTestBuffer("func f() {")
	b.MoveTo(0, 10, false)
	b.InsertNewline()
	if b.Line(1) != "    " || b.Cursor != (core.Pos{Line: 1, Col: 4}) {
		t.Fatalf("auto indent line=%q cursor=%+v", b.Line(1), b.Cursor)
	}
	b.InsertSmart('}')
	if b.Line(1) != "}" || b.LineCount() != 2 {
		t.Fatalf("auto dedent line=%q lines=%#v", b.Line(1), b.Doc.Lines)
	}
	// Enter opens an extra level after a trailing colon.
	py := newTestBuffer("if x:")
	py.MoveTo(0, 5, false)
	py.InsertNewline()
	if py.Line(1) != "    " {
		t.Fatalf("colon indent = %q", py.Line(1))
	}
	// Inline pair: no extra indent when the rest of the line starts with a closer.
	inline := newTestBuffer("func() {}")
	inline.MoveTo(0, 5, false)
	inline.InsertNewline()
	if inline.Line(0) != "func(" || inline.Line(1) != ") {}" {
		t.Fatalf("inline pair lines = %q / %q", inline.Line(0), inline.Line(1))
	}
	// Auto indent can be turned off.
	off := newTestBuffer("func f() {")
	off.AutoIndent = false
	off.MoveTo(0, 10, false)
	off.InsertNewline()
	if off.Line(1) != "" {
		t.Fatalf("auto indent off = %q", off.Line(1))
	}
	// Auto close off inserts only the typed rune.
	noClose := newTestBuffer("")
	noClose.AutoClose = false
	noClose.InsertSmart('(')
	if noClose.Line(0) != "(" {
		t.Fatalf("autoclose off = %q", noClose.Line(0))
	}
	// Tabs setting produces tab indentation.
	tabs := newTestBuffer("func f() {")
	tabs.UseTabs = true
	tabs.MoveTo(0, 10, false)
	tabs.InsertNewline()
	if tabs.Line(1) != "\t" {
		t.Fatalf("tab indent = %q", tabs.Line(1))
	}
}

func TestDetectIndent(t *testing.T) {
	cases := []struct {
		lines   []string
		size    int
		useTabs bool
		found   bool
	}{
		{[]string{"func a() {", "  x", "  if y {", "    z", "  }", "}"}, 2, false, true},
		{[]string{"a", "\tx", "\ty"}, 4, true, true},
		{[]string{"a", "    x", "        y"}, 4, false, true},
		{[]string{"plain", "text"}, 0, false, false},
		{[]string{"  a", "    b", "   c"}, 2, false, true},
	}
	for _, c := range cases {
		got := DetectIndent(c.lines)
		if got.Found != c.found || (c.found && (got.Size != c.size || got.UseTabs != c.useTabs)) {
			t.Errorf("DetectIndent(%q) = %+v, want size=%d tabs=%v found=%v", c.lines, got, c.size, c.useTabs, c.found)
		}
	}
	b := newTestBuffer("  a")
	b.ApplyIndent(DetectIndent(b.Doc.Lines), 8, true)
	if b.TabSize != 2 || b.UseTabs {
		t.Fatalf("apply = %d tabs=%v", b.TabSize, b.UseTabs)
	}
	b.ApplyIndent(IndentInfo{}, 8, true)
	if b.TabSize != 8 || !b.UseTabs {
		t.Fatalf("fallback = %d tabs=%v", b.TabSize, b.UseTabs)
	}
}

func TestEditorConfigParsingGlobsAndPrecedence(t *testing.T) {
	globCases := []struct {
		glob, path string
		want       bool
	}{
		{"*.go", "main.go", true},
		{"*.go", "internal/app/main.go", true},
		{"*.go", "main.py", false},
		{"*.{js,ts}", "a.ts", true},
		{"*.{js,ts}", "a.py", false},
		{"src/**.go", "src/a/b.go", true},
		{"src/**.go", "src/main.go", true},
		{"src/**", "src/deep/x.txt", true},
		{"lib/**/test.go", "lib/test.go", true},
		{"lib/**/test.go", "lib/a/b/test.go", true},
		{"Makefile", "sub/Makefile", true},
		{"[a-c].txt", "b.txt", true},
		{"[a-c].txt", "d.txt", false},
		{"[!a-c].txt", "d.txt", true},
		{"src/*.go", "src/a/b.go", false},
		{"src/*.go", "src/b.go", true},
	}
	for _, c := range globCases {
		if got := matchEditorGlob(c.glob, c.path); got != c.want {
			t.Errorf("matchEditorGlob(%q, %q) = %v, want %v", c.glob, c.path, got, c.want)
		}
	}

	dir := t.TempDir()
	rootEC := "root = true\n\n[*]\nindent_style = space\nindent_size = 2\ntab_width = 8\n\n[*.py]\nindent_size = 4\n\n[Makefile]\nindent_style = tab\nindent_size = tab\n"
	if err := os.WriteFile(filepath.Join(dir, ".editorconfig"), []byte(rootEC), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	subEC := "[*.go]\nindent_size = 6\ntrim_trailing_whitespace = true\ninsert_final_newline = false\nend_of_line = crlf\n"
	if err := os.WriteFile(filepath.Join(sub, ".editorconfig"), []byte(subEC), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, ok := LoadEditorConfig(filepath.Join(sub, "main.go"))
	if !ok {
		t.Fatal("editorconfig not found")
	}
	if cfg.IndentStyle != "space" || cfg.IndentSize != 6 || cfg.TabWidth != 8 {
		t.Fatalf("go config = %+v", cfg)
	}
	if cfg.TrimTrailingWhitespace == nil || !*cfg.TrimTrailingWhitespace || cfg.InsertFinalNewline == nil || *cfg.InsertFinalNewline {
		t.Fatalf("boolean props = %+v", cfg)
	}
	if cfg.EndOfLine != "crlf" {
		t.Fatalf("eol = %q", cfg.EndOfLine)
	}
	if size, useTabs := cfg.ResolvedIndent(4, true); size != 6 || useTabs {
		t.Fatalf("ResolvedIndent = %d %v", size, useTabs)
	}
	py, _ := LoadEditorConfig(filepath.Join(sub, "tool.py"))
	if py.IndentSize != 4 || py.IndentStyle != "space" {
		t.Fatalf("python config = %+v", py)
	}
	mk, _ := LoadEditorConfig(filepath.Join(dir, "Makefile"))
	if size, useTabs := mk.ResolvedIndent(4, false); size != 8 || !useTabs {
		t.Fatalf("makefile = %d %v", size, useTabs)
	}
	// No editorconfig at all.
	if _, ok := LoadEditorConfig(filepath.Join(t.TempDir(), "x.go")); ok {
		t.Fatal("expected no editorconfig")
	}
	// indent_size = tab uses tab_width.
	var c EditorConfig
	c.applyEC(map[string]string{"indent_style": "tab", "indent_size": "tab", "tab_width": "3"})
	if size, useTabs := c.ResolvedIndent(4, false); size != 3 || !useTabs {
		t.Fatalf("indent_size=tab = %d %v", size, useTabs)
	}
}

func TestAutoSurroundSelectionsAndMultiCursor(t *testing.T) {
	b := newTestBuffer("hello world")
	b.SelectRange(0, 0, 0, 5)
	b.InsertSmart('"')
	if b.Line(0) != `"hello" world` {
		t.Fatalf("surround = %q", b.Line(0))
	}
	if !b.HasSelection() || b.SelectedText() != "hello" {
		t.Fatalf("inner selection = %q active=%v", b.SelectedText(), b.HasSelection())
	}
	if !b.Undo() || b.Line(0) != "hello world" {
		t.Fatalf("undo surround = %q", b.Line(0))
	}
	// Brackets surround too, and typing an opener without a selection still pairs.
	b.SelectRange(0, 6, 0, 11)
	b.InsertSmart('(')
	if b.Line(0) != "hello (world)" || b.SelectedText() != "world" {
		t.Fatalf("paren surround = %q sel=%q", b.Line(0), b.SelectedText())
	}
	b.ClearSelection()
	b.MoveTo(0, 0, false)
	b.InsertSmart('[')
	if b.Line(0) != "[]hello (world)" || b.Cursor.Col != 1 {
		t.Fatalf("pair without selection = %q cursor=%+v", b.Line(0), b.Cursor)
	}
	// Multi-cursor: wrap both selections in one undo step.
	m := newTestBuffer("foo bar foo")
	m.MoveTo(0, 1, false)
	m.SelectNextOccurrence()
	m.SelectNextOccurrence()
	m.InsertSmart('(')
	if m.Line(0) != "(foo) bar (foo)" {
		t.Fatalf("multi surround = %q", m.Line(0))
	}
	if m.CursorCount() != 2 || m.SelectedText() != "foo" {
		t.Fatalf("multi inner selection = %q cursors=%d", m.SelectedText(), m.CursorCount())
	}
	if !m.Undo() || m.Line(0) != "foo bar foo" {
		t.Fatalf("multi surround undo = %q", m.Line(0))
	}
	// AutoClose off replaces the selection instead of wrapping.
	off := newTestBuffer("abc def")
	off.AutoClose = false
	off.SelectRange(0, 0, 0, 3)
	off.InsertSmart('"')
	if off.Line(0) != `" def` {
		t.Fatalf("autoclose off selection = %q", off.Line(0))
	}
}
