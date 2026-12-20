package quickinput

import "testing"

func TestNewInput(t *testing.T) {
	in := NewInput("Rename", "hello")
	if in.Title != "Rename" {
		t.Fatalf("Title = %q, want Rename", in.Title)
	}
	if in.String() != "hello" {
		t.Fatalf("String() = %q, want hello", in.String())
	}
	if in.Cursor != 5 {
		t.Fatalf("Cursor = %d, want 5", in.Cursor)
	}

	empty := NewInput("Empty", "")
	if len(empty.Text) != 0 || empty.Cursor != 0 || empty.String() != "" {
		t.Fatalf("empty input = %+v", empty)
	}
}

func TestInputInsertAtEndAndMiddle(t *testing.T) {
	in := NewInput("t", "ac")
	in.Insert("d")
	if in.String() != "acd" || in.Cursor != 3 {
		t.Fatalf("after end insert: %q cursor=%d", in.String(), in.Cursor)
	}

	// Insert in the middle.
	in.Left() // cursor 2, between c and d
	in.Insert("XY")
	if in.String() != "acXYd" {
		t.Fatalf("String() = %q, want acXYd", in.String())
	}
	if in.Cursor != 4 {
		t.Fatalf("Cursor = %d, want 4", in.Cursor)
	}

	// Insert at the very start.
	in.Home()
	in.Insert(">")
	if in.String() != ">acXYd" || in.Cursor != 1 {
		t.Fatalf("after start insert: %q cursor=%d", in.String(), in.Cursor)
	}

	// Multiple consecutive inserts preserve order.
	in2 := NewInput("t", "")
	in2.Insert("a")
	in2.Insert("b")
	in2.Insert("c")
	if in2.String() != "abc" || in2.Cursor != 3 {
		t.Fatalf("sequential inserts: %q cursor=%d", in2.String(), in2.Cursor)
	}
}

func TestInputInsertEmptyIgnored(t *testing.T) {
	in := NewInput("t", "abc")
	in.Home()
	in.Right()
	in.Insert("")
	if in.String() != "abc" || in.Cursor != 1 {
		t.Fatalf("empty insert changed state: %q cursor=%d", in.String(), in.Cursor)
	}
}

func TestInputMultibyteRunes(t *testing.T) {
	in := NewInput("t", "日本")
	if len(in.Text) != 2 || in.Cursor != 2 {
		t.Fatalf("Text len=%d cursor=%d, want 2/2", len(in.Text), in.Cursor)
	}
	// Cursor moves by rune, not byte.
	if !in.Left() {
		t.Fatal("Left at end returned false")
	}
	if in.Cursor != 1 {
		t.Fatalf("Cursor = %d, want 1", in.Cursor)
	}
	in.Insert("é")
	if in.String() != "日é本" {
		t.Fatalf("String() = %q, want 日é本", in.String())
	}
	if in.Cursor != 2 {
		t.Fatalf("Cursor = %d, want 2", in.Cursor)
	}

	// Backspace removes one rune, including multibyte.
	if !in.Backspace() {
		t.Fatal("Backspace returned false")
	}
	if in.String() != "日本" || in.Cursor != 1 {
		t.Fatalf("after backspace: %q cursor=%d", in.String(), in.Cursor)
	}

	// Delete removes the rune at the cursor (multibyte).
	if !in.Delete() {
		t.Fatal("Delete returned false")
	}
	if in.String() != "日" || in.Cursor != 1 {
		t.Fatalf("after delete: %q cursor=%d", in.String(), in.Cursor)
	}

	// Inserting a multibyte string advances cursor by rune count.
	in3 := NewInput("t", "")
	in3.Insert("你好世界")
	if len(in3.Text) != 4 || in3.Cursor != 4 || in3.String() != "你好世界" {
		t.Fatalf("multibyte insert: len=%d cursor=%d str=%q", len(in3.Text), in3.Cursor, in3.String())
	}
}

func TestInputCursorMovementBoundaries(t *testing.T) {
	in := NewInput("t", "abc")
	// Already at end.
	if in.Right() {
		t.Fatal("Right at end returned true")
	}
	if in.Cursor != 3 {
		t.Fatalf("Cursor = %d, want 3", in.Cursor)
	}

	if !in.Left() || !in.Left() || !in.Left() {
		t.Fatal("Left returned false before reaching start")
	}
	if in.Cursor != 0 {
		t.Fatalf("Cursor = %d, want 0", in.Cursor)
	}
	if in.Left() {
		t.Fatal("Left at start returned true")
	}
	if in.Cursor != 0 {
		t.Fatalf("Cursor = %d, want 0", in.Cursor)
	}

	if !in.Right() {
		t.Fatal("Right returned false inside text")
	}
	if in.Cursor != 1 {
		t.Fatalf("Cursor = %d, want 1", in.Cursor)
	}
	in.Right()
	in.Right()
	if in.Cursor != 3 {
		t.Fatalf("Cursor = %d, want 3", in.Cursor)
	}
	if in.Right() {
		t.Fatal("Right at end returned true on second check")
	}

	// Home / End (bound to Home/Ctrl+A and End/Ctrl+E by the host).
	in.Home()
	if in.Cursor != 0 {
		t.Fatalf("Cursor after Home = %d, want 0", in.Cursor)
	}
	in.Home()
	if in.Cursor != 0 {
		t.Fatalf("Cursor after repeated Home = %d, want 0", in.Cursor)
	}
	in.End()
	if in.Cursor != 3 {
		t.Fatalf("Cursor after End = %d, want 3", in.Cursor)
	}
	in.End()
	if in.Cursor != 3 {
		t.Fatalf("Cursor after repeated End = %d, want 3", in.Cursor)
	}

	// Movement on empty input never leaves the [0,0] range.
	empty := NewInput("t", "")
	if empty.Left() || empty.Right() {
		t.Fatal("movement on empty input reported a move")
	}
	if empty.Cursor != 0 {
		t.Fatalf("empty Cursor = %d, want 0", empty.Cursor)
	}
	empty.Home()
	empty.End()
	if empty.Cursor != 0 {
		t.Fatalf("empty Cursor = %d, want 0", empty.Cursor)
	}
}

func TestInputBackspaceAndDelete(t *testing.T) {
	in := NewInput("t", "abc")

	// Backspace at start does nothing.
	in.Home()
	if in.Backspace() {
		t.Fatal("Backspace at cursor 0 returned true")
	}
	if in.String() != "abc" || in.Cursor != 0 {
		t.Fatalf("Backspace at start changed state: %q cursor=%d", in.String(), in.Cursor)
	}

	// Backspace in the middle.
	in.Right() // cursor 1, between a and b
	if !in.Backspace() {
		t.Fatal("Backspace returned false")
	}
	if in.String() != "bc" || in.Cursor != 0 {
		t.Fatalf("after middle backspace: %q cursor=%d", in.String(), in.Cursor)
	}

	// Backspace at end removes last rune.
	in.End()
	if !in.Backspace() {
		t.Fatal("Backspace at end returned false")
	}
	if in.String() != "b" || in.Cursor != 1 {
		t.Fatalf("after end backspace: %q cursor=%d", in.String(), in.Cursor)
	}

	// Delete at end does nothing.
	in.End()
	if in.Delete() {
		t.Fatal("Delete at end returned true")
	}
	if in.String() != "b" || in.Cursor != 1 {
		t.Fatalf("Delete at end changed state: %q cursor=%d", in.String(), in.Cursor)
	}

	// Delete in the middle/start.
	in2 := NewInput("t", "abcd")
	in2.Home()
	if !in2.Delete() {
		t.Fatal("Delete at start returned false")
	}
	if in2.String() != "bcd" || in2.Cursor != 0 {
		t.Fatalf("after delete at start: %q cursor=%d", in2.String(), in2.Cursor)
	}
	in2.Right() // cursor 1, before c
	if !in2.Delete() {
		t.Fatal("Delete in middle returned false")
	}
	if in2.String() != "bd" || in2.Cursor != 1 {
		t.Fatalf("after middle delete: %q cursor=%d", in2.String(), in2.Cursor)
	}

	// Deleting repeatedly until empty, then false.
	if !in2.Delete() {
		t.Fatal("Delete before end returned false")
	}
	in2.Home()
	if !in2.Delete() {
		t.Fatal("Delete last rune returned false")
	}
	if in2.String() != "" || in2.Cursor != 0 {
		t.Fatalf("after deleting all: %q cursor=%d", in2.String(), in2.Cursor)
	}
	if in2.Delete() || in2.Backspace() {
		t.Fatal("edit on empty input returned true")
	}
}

func TestInputClear(t *testing.T) {
	in := NewInput("t", "hello world")
	in.Left()
	in.Left()
	in.Clear()
	if in.String() != "" {
		t.Fatalf("String() after Clear = %q, want empty", in.String())
	}
	if len(in.Text) != 0 || in.Cursor != 0 {
		t.Fatalf("after Clear: len=%d cursor=%d, want 0/0", len(in.Text), in.Cursor)
	}
	// Clear on an empty input is a no-op.
	in.Clear()
	if in.Cursor != 0 || in.String() != "" {
		t.Fatalf("second Clear: %q cursor=%d", in.String(), in.Cursor)
	}
	// Input remains usable after Clear.
	in.Insert("new")
	if in.String() != "new" || in.Cursor != 3 {
		t.Fatalf("after Clear+Insert: %q cursor=%d", in.String(), in.Cursor)
	}
}

func TestInputZeroValueSafe(t *testing.T) {
	var in Input
	if in.Backspace() || in.Delete() || in.Left() || in.Right() {
		t.Fatal("zero Input reported an edit or move")
	}
	in.Insert("ok")
	if in.String() != "ok" || in.Cursor != 2 {
		t.Fatalf("zero Input after Insert: %q cursor=%d", in.String(), in.Cursor)
	}
	in.Home()
	in.Delete()
	if in.String() != "k" || in.Cursor != 0 {
		t.Fatalf("zero Input after Home+Delete: %q cursor=%d", in.String(), in.Cursor)
	}
}
