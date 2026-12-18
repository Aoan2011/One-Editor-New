package ui

import (
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestCanvasPutClipsAndHandlesWideGraphemes(t *testing.T) {
	c := NewCanvas(10, 2)
	st := tcell.StyleDefault
	n := c.Put(0, 0, 6, "ab你好cd", st)
	if n != 6 {
		t.Fatalf("Put returned %d, want 6 (two wide graphemes use four cells plus two letters)", n)
	}
	if got := c.RowText(0); got != "ab你好cd  " {
		t.Fatalf("row = %q", got)
	}
}

func TestCanvasTextFitsWithEllipsis(t *testing.T) {
	c := NewCanvas(8, 1)
	c.Text(0, 0, 5, "keymaps.lua", tcell.StyleDefault)
	if got := c.RowText(0); got != "keym…   " {
		t.Fatalf("row = %q", got)
	}
}

func TestCanvasPutRightAligns(t *testing.T) {
	c := NewCanvas(10, 1)
	start := c.PutRight(0, 10, "lua", tcell.StyleDefault)
	if start != 7 {
		t.Fatalf("start = %d, want 7", start)
	}
	if got := c.RowText(0); got != "       lua" {
		t.Fatalf("row = %q", got)
	}
}

func TestCanvasBoxDrawsRoundedCorners(t *testing.T) {
	c := NewCanvas(5, 3)
	c.Box(0, 0, 5, 3, tcell.StyleDefault)
	rows := []string{c.RowText(0), c.RowText(1), c.RowText(2)}
	want := []string{"╭───╮", "│   │", "╰───╯"}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %q, want %q", i, rows[i], want[i])
		}
	}
}
