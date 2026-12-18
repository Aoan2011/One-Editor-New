package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDocInsertDeleteAndRoundTrip(t *testing.T) {
	d := NewDoc("", []string{"hello world"})
	endLine, endCol := d.InsertText(0, 5, ", brave\nnew")
	if endLine != 1 || endCol != 3 {
		t.Fatalf("insert end = %d:%d, want 1:3", endLine, endCol)
	}
	if got, want := d.Text(), "hello, brave\nnew world"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	removed := d.DeleteRange(0, 5, 1, 3)
	if removed != ", brave\nnew" {
		t.Fatalf("removed = %q", removed)
	}
	if got := d.Text(); got != "hello world" {
		t.Fatalf("after delete = %q", got)
	}
}

func TestDocUnicodeColumnsAreRunes(t *testing.T) {
	d := NewDoc("", []string{"你好世界"})
	d.InsertText(0, 2, "，")
	if got := d.Text(); got != "你好，世界" {
		t.Fatalf("text = %q", got)
	}
	if removed := d.DeleteRange(0, 2, 0, 3); removed != "，" {
		t.Fatalf("removed = %q", removed)
	}
}

func TestDocSavePreservesCRLFAndBOM(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "crlf.txt")
	if err := os.WriteFile(path, []byte("\ufeffa\r\nb\r\n"), 0644); err != nil {
		t.Fatal(err)
	}
	d, err := LoadDoc(path)
	if err != nil {
		t.Fatal(err)
	}
	if !d.BOM || d.EOL != "\r\n" {
		t.Fatalf("BOM=%v EOL=%q", d.BOM, d.EOL)
	}
	if len(d.Lines) != 3 || d.Lines[0] != "a" || d.Lines[2] != "" {
		t.Fatalf("lines = %#v", d.Lines)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "\ufeffa\r\nb\r\n" {
		t.Fatalf("saved bytes = %q", data)
	}
}

func TestHistoryUndoRedoAndCoalescing(t *testing.T) {
	d := NewDoc("", []string{""})
	h := NewHistory()
	now := time.Unix(100, 0)
	type step struct {
		col  int
		text string
	}
	for _, s := range []step{{0, "a"}, {1, "b"}, {2, "c"}} {
		el, ec := d.InsertText(0, s.col, s.text)
		h.Record(Edit{Start: Pos{Line: 0, Col: s.col}, End: Pos{Line: 0, Col: ec}, New: s.text}, now)
		_ = el
		now = now.Add(10 * time.Millisecond)
	}
	if len(h.done) != 1 {
		t.Fatalf("typed runes did not coalesce: %d steps", len(h.done))
	}
	// A separate edit: replace "abc" with "XYZ".
	st, en := 0, 3
	endLine, endCol, removed := d.Replace(0, st, 0, en, "XYZ")
	h.Record(Edit{Start: Pos{Line: 0, Col: st}, End: Pos{Line: endLine, Col: endCol}, Old: removed, New: "XYZ"}, now.Add(time.Second))
	if d.Text() != "XYZ" {
		t.Fatalf("text = %q", d.Text())
	}

	p, ok := h.Undo(d)
	if !ok || d.Text() != "abc" || p != (Pos{Line: 0, Col: 0}) {
		t.Fatalf("undo: ok=%v text=%q pos=%+v", ok, d.Text(), p)
	}
	if _, ok := h.Undo(d); !ok || d.Text() != "" {
		t.Fatalf("second undo text = %q", d.Text())
	}
	if _, ok := h.Redo(d); !ok || d.Text() != "abc" {
		t.Fatalf("redo text = %q", d.Text())
	}
	if _, ok := h.Redo(d); !ok || d.Text() != "XYZ" {
		t.Fatalf("second redo text = %q", d.Text())
	}
}
