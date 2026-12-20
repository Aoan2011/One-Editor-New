package editor

import (
	"reflect"
	"strings"
	"testing"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

func assertLines(t *testing.T, b *Buffer, want []string) {
	t.Helper()
	if !reflect.DeepEqual(b.Doc.Lines, want) {
		t.Fatalf("lines = %#v, want %#v", b.Doc.Lines, want)
	}
}

func TestReindentSpacesTwoToFour(t *testing.T) {
	b := newTestBuffer(
		"func f() {",
		"  if x {",
		"    y()",
		"  }",
		"}",
	)
	b.TabSize = 2
	b.UseTabs = false
	n := b.Reindent(false, 4)
	if n != 3 {
		t.Fatalf("changed = %d, want 3", n)
	}
	assertLines(t, b, []string{
		"func f() {",
		"    if x {",
		"        y()",
		"    }",
		"}",
	})
}

func TestReindentSpacesFourToTwoOddWidths(t *testing.T) {
	b := newTestBuffer(
		"    a",
		"        b",
		"      c",
		"     d",
	)
	b.TabSize = 4
	n := b.Reindent(false, 2)
	if n != 4 {
		t.Fatalf("changed = %d, want 4", n)
	}
	// Widths 4, 8, 6, 5 become 2, 4, 4, 3: levels scale by 2 and the
	// remainder (6%4=2, 5%4=1) is kept as a partial indent.
	assertLines(t, b, []string{
		"  a",
		"    b",
		"    c",
		"   d",
	})
}

func TestReindentTabsToSpaces(t *testing.T) {
	b := newTestBuffer("\ta", "\t\tb", "\t  c")
	b.TabSize = 4
	b.UseTabs = true
	n := b.Reindent(false, 2)
	if n != 3 {
		t.Fatalf("changed = %d, want 3", n)
	}
	// Display widths 4, 8, 6 with source unit 4 become 2, 4, 4 columns.
	assertLines(t, b, []string{"  a", "    b", "    c"})
}

func TestReindentSpacesToTabs(t *testing.T) {
	b := newTestBuffer("    a", "        b", "      c")
	b.TabSize = 4
	b.UseTabs = false
	n := b.Reindent(true, 4)
	if n != 3 {
		t.Fatalf("changed = %d, want 3", n)
	}
	// Width 6 = one full tab plus two remainder spaces.
	assertLines(t, b, []string{"\ta", "\t\tb", "\t  c"})
}

func TestReindentMixedIndentation(t *testing.T) {
	b := newTestBuffer(
		"\talpha",     // width 4, starts with tab
		"    beta",    // width 4
		"  gamma",     // width 2, partial remainder
		"      delta", // width 6
		"  \tepsilon", // 2 spaces then a tab reaches column 4
	)
	b.TabSize = 4
	n := b.Reindent(false, 2)
	if n != 4 {
		t.Fatalf("changed = %d, want 4", n)
	}
	// A leading tab makes the source unit 4 columns. "  gamma" is width 2
	// (levels 0, remainder 2), so it stays as it is.
	assertLines(t, b, []string{
		"  alpha",
		"  beta",
		"  gamma",
		"    delta",
		"  epsilon",
	})
}

func TestReindentEmptiesBlankLines(t *testing.T) {
	b := newTestBuffer(
		"  a  ", // trailing spaces on content are preserved
		"    ",  // whitespace-only
		"  \t  ",
		"",
		"    b",
	)
	b.TabSize = 2
	n := b.Reindent(false, 4)
	if n != 4 {
		t.Fatalf("changed = %d, want 4", n)
	}
	assertLines(t, b, []string{
		"    a  ",
		"",
		"",
		"",
		"        b",
	})
}

func TestReindentSelectionOnlyRange(t *testing.T) {
	b := newTestBuffer(
		"  top",
		"  one",
		"    two",
		"      three",
		"  bottom",
	)
	b.TabSize = 2
	// Reversed selection from the start of line 4 to the start of line 1.
	// The selection end at column 0 of line 4 excludes line 4, and the
	// reversed anchor at line 4 column 0 excludes line 4 as well.
	b.MoveTo(4, 0, false)
	b.MoveTo(1, 0, true)
	b.AddCursorAt(core.Pos{Line: 0, Col: 0})
	if b.CursorCount() != 2 {
		t.Fatalf("precondition: cursors = %d, want 2", b.CursorCount())
	}
	n := b.Reindent(false, 4)
	if n != 3 {
		t.Fatalf("changed = %d, want 3", n)
	}
	assertLines(t, b, []string{
		"  top",
		"    one",
		"        two",
		"            three",
		"  bottom",
	})
	if b.HasSelection() || b.Sel.Active {
		t.Fatal("selection should be cleared")
	}
	if b.CursorCount() != 1 {
		t.Fatalf("cursors = %d, want 1", b.CursorCount())
	}
	if b.Cursor != (core.Pos{Line: 1, Col: 0}) {
		t.Fatalf("cursor = %+v, want line 1 col 0", b.Cursor)
	}
}

func TestReindentSelectionEndingAtColumnZeroExcludesLine(t *testing.T) {
	b := newTestBuffer("  zero", "  one", "    two", "  three")
	b.TabSize = 2
	b.MoveTo(1, 0, false)
	b.MoveTo(3, 0, true)
	n := b.Reindent(false, 4)
	if n != 2 {
		t.Fatalf("changed = %d, want 2", n)
	}
	assertLines(t, b, []string{"  zero", "    one", "        two", "  three"})
}

func TestReindentNoChangeMakesNoHistory(t *testing.T) {
	b := newTestBuffer("    a", "        b")
	b.TabSize = 4
	b.MoveTo(0, 5, false)
	n := b.Reindent(false, 4)
	if n != 0 {
		t.Fatalf("changed = %d, want 0", n)
	}
	assertLines(t, b, []string{"    a", "        b"})
	if b.Hist.CanUndo() {
		t.Fatal("no-op reindent must not record history")
	}
	if b.Hist.CanRedo() {
		t.Fatal("no-op reindent must not create redo history")
	}
	if b.Cursor != (core.Pos{Line: 0, Col: 5}) {
		t.Fatalf("cursor = %+v, want unchanged", b.Cursor)
	}

	// Tabs that already match the target likewise do nothing.
	tabBuf := newTestBuffer("\ta", "\t\tb")
	tabBuf.TabSize = 4
	if n := tabBuf.Reindent(true, 4); n != 0 {
		t.Fatalf("tab changed = %d, want 0", n)
	}
	if tabBuf.Hist.CanUndo() {
		t.Fatal("no-op tab reindent must not record history")
	}

	// A prior edit's history must stay intact and untouched.
	prior := newTestBuffer("    keep")
	prior.MoveTo(0, prior.Doc.RuneLen(0), false)
	prior.InsertRune('!')
	if prior.Line(0) != "    keep!" {
		t.Fatalf("precondition line = %q", prior.Line(0))
	}
	if n := prior.Reindent(false, 4); n != 0 {
		t.Fatalf("prior changed = %d, want 0", n)
	}
	if !prior.Undo() || prior.Line(0) != "    keep" {
		t.Fatalf("undo after no-op = %q", prior.Line(0))
	}
	if prior.Undo() {
		t.Fatal("no-op reindent should not have added an undo step")
	}
}

func TestReindentCursorContentColumn(t *testing.T) {
	// Spaces 4 -> spaces 2: the caret keeps its offset inside "alpha beta".
	b := newTestBuffer("    alpha beta", "    gamma")
	b.TabSize = 4
	b.MoveTo(0, 9, false) // content offset 5
	n := b.Reindent(false, 2)
	if n != 2 {
		t.Fatalf("changed = %d, want 2", n)
	}
	assertLines(t, b, []string{"  alpha beta", "  gamma"})
	if b.Cursor != (core.Pos{Line: 0, Col: 7}) {
		t.Fatalf("cursor = %+v, want line 0 col 7", b.Cursor)
	}

	// Spaces -> tabs: the caret stays three runes into "foo bar".
	b2 := newTestBuffer("    foo bar")
	b2.TabSize = 4
	b2.MoveTo(0, 7, false) // content offset 3
	if n := b2.Reindent(true, 2); n != 1 {
		t.Fatalf("changed = %d, want 1", n)
	}
	assertLines(t, b2, []string{"\tfoo bar"})
	if b2.Cursor != (core.Pos{Line: 0, Col: 4}) {
		t.Fatalf("cursor = %+v, want line 0 col 4", b2.Cursor)
	}

	// A caret inside the indentation is clamped into the new indentation.
	b3 := newTestBuffer("    x")
	b3.TabSize = 4
	b3.MoveTo(0, 1, false)
	if n := b3.Reindent(false, 2); n != 1 {
		t.Fatalf("changed = %d, want 1", n)
	}
	assertLines(t, b3, []string{"  x"})
	if b3.Cursor != (core.Pos{Line: 0, Col: 1}) {
		t.Fatalf("cursor = %+v, want line 0 col 1", b3.Cursor)
	}

	// A blank indented line collapses to empty and clamps the caret to 0.
	b4 := newTestBuffer("    ")
	b4.TabSize = 4
	b4.MoveTo(0, 4, false)
	if n := b4.Reindent(false, 2); n != 1 {
		t.Fatalf("changed = %d, want 1", n)
	}
	assertLines(t, b4, []string{""})
	if b4.Cursor != (core.Pos{Line: 0, Col: 0}) {
		t.Fatalf("cursor = %+v, want line 0 col 0", b4.Cursor)
	}
}

func TestReindentTabSizeFallbacks(t *testing.T) {
	// b.TabSize <= 0 falls back to source tab width 4, and target 0/negative
	// defaults to 4 spaces per level.
	b := newTestBuffer("\ta")
	b.TabSize = 0
	if n := b.Reindent(false, 0); n != 1 {
		t.Fatalf("changed = %d, want 1", n)
	}
	assertLines(t, b, []string{"    a"})

	b2 := newTestBuffer("\t\ta")
	b2.TabSize = 0
	if n := b2.Reindent(false, -3); n != 1 {
		t.Fatalf("changed = %d, want 1", n)
	}
	assertLines(t, b2, []string{"        a"})

	// Target tabSize above 16 clamps to 16.
	b3 := newTestBuffer("\ta")
	b3.TabSize = 4
	if n := b3.Reindent(false, 99); n != 1 {
		t.Fatalf("changed = %d, want 1", n)
	}
	assertLines(t, b3, []string{strings.Repeat(" ", 16) + "a"})

	b4 := newTestBuffer("  a")
	b4.TabSize = 4
	if n := b4.Reindent(true, 99); n != 1 {
		t.Fatalf("changed = %d, want 1", n)
	}
	assertLines(t, b4, []string{"\ta"})

	// Target 1 is allowed.
	b5 := newTestBuffer("    a")
	b5.TabSize = 4
	if n := b5.Reindent(false, 1); n != 1 {
		t.Fatalf("changed = %d, want 1", n)
	}
	assertLines(t, b5, []string{" a"})
}

func TestReindentUndoRedoOneStep(t *testing.T) {
	orig := []string{"  one", "    two"}
	want := []string{"    one", "        two"}
	b := newTestBuffer(orig...)
	b.TabSize = 2
	if n := b.Reindent(false, 4); n != 2 {
		t.Fatalf("changed = %d, want 2", n)
	}
	assertLines(t, b, want)
	if !b.Hist.CanUndo() || b.Hist.CanRedo() {
		t.Fatal("expected one undo step and no redo")
	}
	if !b.Undo() {
		t.Fatal("undo failed")
	}
	assertLines(t, b, orig)
	if b.Undo() {
		t.Fatal("reindent must be a single undo step")
	}
	if !b.Redo() {
		t.Fatal("redo failed")
	}
	assertLines(t, b, want)
	if !b.Undo() {
		t.Fatal("second undo failed")
	}
	assertLines(t, b, orig)
}

func TestSetIndent(t *testing.T) {
	b := newTestBuffer("  keep", "    me")
	if b.UseTabs || b.TabSize != 4 {
		t.Fatalf("defaults = useTabs %v tabSize %d", b.UseTabs, b.TabSize)
	}
	if b.SetIndent(false, 4) {
		t.Fatal("setting the current indent should report no change")
	}
	if !b.SetIndent(true, 2) {
		t.Fatal("changing UseTabs/TabSize should report a change")
	}
	if !b.UseTabs || b.TabSize != 2 {
		t.Fatalf("state = useTabs %v tabSize %d", b.UseTabs, b.TabSize)
	}
	if b.SetIndent(true, 2) {
		t.Fatal("repeating the same settings should report no change")
	}
	if !b.SetIndent(false, 0) {
		t.Fatal("non-positive tabSize should normalize to 4")
	}
	if b.UseTabs || b.TabSize != 4 {
		t.Fatalf("normalized state = useTabs %v tabSize %d", b.UseTabs, b.TabSize)
	}
	if !b.SetIndent(false, 99) || b.TabSize != 16 {
		t.Fatalf("clamped tabSize = %d", b.TabSize)
	}
	if b.SetIndent(false, 16) {
		t.Fatal("16 is already set")
	}
	if !b.SetIndent(true, 16) || !b.UseTabs {
		t.Fatal("UseTabs should change to true")
	}
	if !b.SetIndent(true, 1) || b.TabSize != 1 {
		t.Fatalf("tabSize = %d, want 1", b.TabSize)
	}
	if !b.SetIndent(false, -2) || b.UseTabs || b.TabSize != 4 {
		t.Fatalf("negative tabSize state = useTabs %v tabSize %d", b.UseTabs, b.TabSize)
	}
	assertLines(t, b, []string{"  keep", "    me"})
	if b.Hist.CanUndo() {
		t.Fatal("SetIndent must not modify history")
	}
}
