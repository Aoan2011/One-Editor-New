package editor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

func writeTrailingFile(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadWithTrailingNewlineTrueAndFalse(t *testing.T) {
	path := writeTrailingFile(t, "a\nb\n")

	kept, err := LoadWithTrailingNewline(path, true)
	if err != nil {
		t.Fatalf("LoadWithTrailingNewline(true): %v", err)
	}
	if got, want := kept.LineCount(), 3; got != want {
		t.Fatalf("true LineCount = %d, want %d", got, want)
	}
	if got, want := kept.Line(1), "b"; got != want {
		t.Fatalf("true Line(1) = %q, want %q", got, want)
	}
	if got, want := kept.Line(2), ""; got != want {
		t.Fatalf("true Line(2) = %q, want %q", got, want)
	}
	if got, want := kept.Doc.Text(), "a\nb\n"; got != want {
		t.Fatalf("true Doc.Text = %q, want %q", got, want)
	}

	dropped, err := LoadWithTrailingNewline(path, false)
	if err != nil {
		t.Fatalf("LoadWithTrailingNewline(false): %v", err)
	}
	if got, want := dropped.LineCount(), 2; got != want {
		t.Fatalf("false LineCount = %d, want %d", got, want)
	}
	if got, want := dropped.Line(1), "b"; got != want {
		t.Fatalf("false Line(1) = %q, want %q", got, want)
	}
	if got, want := dropped.Line(2), ""; got != want {
		t.Fatalf("false Line(2) = %q, want %q", got, want)
	}
	if got, want := dropped.Doc.Text(), "a\nb"; got != want {
		t.Fatalf("false Doc.Text = %q, want %q", got, want)
	}
	if dropped.Doc.Path != path {
		t.Fatalf("false Doc.Path = %q, want %q", dropped.Doc.Path, path)
	}
	if dropped.Doc.Dirty || dropped.Doc.Version != 0 {
		t.Fatalf("fresh buffer Dirty=%v Version=%d, want false/0", dropped.Doc.Dirty, dropped.Doc.Version)
	}

	// Load() keeps the default three-line behavior.
	legacy, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got, want := legacy.LineCount(), 3; got != want {
		t.Fatalf("Load LineCount = %d, want %d", got, want)
	}
	if got, want := legacy.Line(1), "b"; got != want {
		t.Fatalf("Load Line(1) = %q, want %q", got, want)
	}
	if got, want := legacy.Doc.Text(), "a\nb\n"; got != want {
		t.Fatalf("Load Doc.Text = %q, want %q", got, want)
	}
}

func TestLoadWithTrailingNewlineMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.txt")
	buf, err := LoadWithTrailingNewline(missing, false)
	if err == nil {
		t.Fatalf("expected error, got buffer %#v", buf)
	}
	if buf != nil {
		t.Fatalf("buf = %#v, want nil", buf)
	}
}

func TestLoadWithTrailingNewlineEditThenTypedNewline(t *testing.T) {
	path := writeTrailingFile(t, "a\nb\n")
	b, err := LoadWithTrailingNewline(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := b.LineCount(), 2; got != want {
		t.Fatalf("LineCount = %d, want %d", got, want)
	}

	// Edit the last line, then press Enter at the end of it.
	b.MoveTo(1, len("b"), false)
	b.InsertRune('!')
	if got, want := b.Doc.Text(), "a\nb!"; got != want {
		t.Fatalf("after edit Doc.Text = %q, want %q", got, want)
	}
	b.InsertNewline()
	if got, want := b.LineCount(), 3; got != want {
		t.Fatalf("after newline LineCount = %d, want %d", got, want)
	}
	if got, want := b.Line(2), ""; got != want {
		t.Fatalf("after newline Line(2) = %q, want %q", got, want)
	}
	if got, want := b.Doc.Text(), "a\nb!\n"; got != want {
		t.Fatalf("after newline Doc.Text = %q, want %q", got, want)
	}

	// Undo removes the typed newline again; the synthetic trailing line does
	// not come back on its own.
	if !b.Undo() {
		t.Fatalf("Undo returned false")
	}
	if got, want := b.Doc.Text(), "a\nb!"; got != want {
		t.Fatalf("after undo Doc.Text = %q, want %q", got, want)
	}
}

func TestLoadWithTrailingNewlineTypedNewlineOnFreshBuffer(t *testing.T) {
	path := writeTrailingFile(t, "a\nb\n")
	b, err := LoadWithTrailingNewline(path, false)
	if err != nil {
		t.Fatal(err)
	}
	b.MoveTo(1, 1, false)
	b.InsertNewline()
	if got, want := b.LineCount(), 3; got != want {
		t.Fatalf("LineCount = %d, want %d", got, want)
	}
	if got, want := b.Doc.Text(), "a\nb\n"; got != want {
		t.Fatalf("Doc.Text = %q, want %q", got, want)
	}
	if !b.Doc.Dirty {
		t.Fatalf("Dirty = false after typing newline")
	}
}

func TestLoadWithTrailingNewlineCRLFBOM(t *testing.T) {
	path := writeTrailingFile(t, "\ufeffa\r\nb\r\n")
	b, err := LoadWithTrailingNewline(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := b.LineCount(), 2; got != want {
		t.Fatalf("LineCount = %d, want %d", got, want)
	}
	if got, want := b.Line(1), "b"; got != want {
		t.Fatalf("Line(1) = %q, want %q", got, want)
	}
	if !b.Doc.BOM || b.Doc.EOL != "\r\n" {
		t.Fatalf("BOM=%v EOL=%q, want true/\\r\\n", b.Doc.BOM, b.Doc.EOL)
	}
	if got, want := b.Doc.Text(), "\ufeffa\r\nb"; got != want {
		t.Fatalf("Doc.Text = %q, want %q", got, want)
	}
	// Cursor clamping works against the shortened line list.
	b.MoveTo(99, 99, false)
	if got, want := len(b.Doc.Lines)-1, 1; b.Cursor.Line != got {
		t.Fatalf("Cursor.Line = %d, want %d (want lines=%d)", b.Cursor.Line, got, want)
	}
	if b.Cursor.Col != 1 {
		t.Fatalf("Cursor.Col = %d, want 1", b.Cursor.Col)
	}
	var _ core.Pos = b.Cursor
}
