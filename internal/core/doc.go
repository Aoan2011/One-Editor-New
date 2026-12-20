// Package core holds the document model: a line buffer, cursor positions,
// selections and undo history. It has no UI or terminal dependencies.
package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Doc is a mutable text document stored as lines without their line endings.
// A file that ends with a newline keeps a trailing empty line, so the buffer
// round-trips exactly.
type Doc struct {
	Lines   []string
	Path    string
	Dirty   bool
	Version int
	EOL     string
	BOM     bool
}

// NewDoc wraps lines in a document for path (which may be empty for scratch).
func NewDoc(path string, lines []string) *Doc {
	if len(lines) == 0 {
		lines = []string{""}
	}
	return &Doc{Lines: lines, Path: path, EOL: "\n"}
}

// LoadDoc reads path from disk.
func LoadDoc(path string) (*Doc, error) {
	return LoadDocWithTrailingNewline(path, true)
}

// LoadDocWithTrailingNewline reads path like LoadDoc. When showTrailingNewline
// is false and the file's text ends with a newline (LF or CRLF), the single
// trailing empty line produced by splitting is dropped. An empty file still
// yields the single empty line, and a file that does not end with a newline is
// unchanged. LoadDoc keeps the showTrailingNewline=true behavior.
func LoadDocWithTrailingNewline(path string, showTrailingNewline bool) (*Doc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := string(data)
	doc := &Doc{Path: path, EOL: "\n"}
	if strings.HasPrefix(text, "\ufeff") {
		doc.BOM = true
		text = strings.TrimPrefix(text, "\ufeff")
	}
	if strings.Contains(text, "\r\n") {
		doc.EOL = "\r\n"
		text = strings.ReplaceAll(text, "\r\n", "\n")
	}
	lines := strings.Split(text, "\n")
	if len(lines) == 0 {
		lines = []string{""}
	}
	if !showTrailingNewline && strings.HasSuffix(text, "\n") && len(lines) > 1 {
		lines = lines[:len(lines)-1]
	}
	doc.Lines = lines
	return doc, nil
}

// Text returns the document contents with its line endings.
func (d *Doc) Text() string {
	var b strings.Builder
	if d.BOM {
		b.WriteString("\ufeff")
	}
	for i, line := range d.Lines {
		if i > 0 {
			b.WriteString(d.EOL)
		}
		b.WriteString(line)
	}
	return b.String()
}

// Save writes the document back to its path atomically.
func (d *Doc) Save() error {
	if d.Path == "" {
		return errors.New("document has no path")
	}
	return d.SaveAs(d.Path)
}

// SaveAs writes the document to path and adopts it.
func (d *Doc) SaveAs(path string) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".oen-save-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.WriteString(d.Text()); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	d.Path = path
	d.Dirty = false
	return nil
}

// RuneLen returns the number of runes on a line (0 for out-of-range lines).
func (d *Doc) RuneLen(line int) int {
	if line < 0 || line >= len(d.Lines) {
		return 0
	}
	return utf8.RuneCountInString(d.Lines[line])
}

// ClampLine bounds line to a valid index.
func (d *Doc) ClampLine(line int) int {
	if line < 0 {
		return 0
	}
	if line >= len(d.Lines) {
		return len(d.Lines) - 1
	}
	return line
}

// ClampPos bounds a position to the document.
func (d *Doc) ClampPos(line, col int) (int, int) {
	line = d.ClampLine(line)
	n := d.RuneLen(line)
	if col < 0 {
		col = 0
	}
	if col > n {
		col = n
	}
	return line, col
}

// byteOffset converts a rune column to a byte offset in s.
func byteOffset(s string, col int) int {
	if col <= 0 {
		return 0
	}
	n := 0
	for i := range s {
		if n == col {
			return i
		}
		n++
	}
	return len(s)
}

// RuneSubstr returns runes [start, end) of s.
func RuneSubstr(s string, start, end int) string {
	n := utf8.RuneCountInString(s)
	if start < 0 {
		start = 0
	}
	if end > n {
		end = n
	}
	if start >= end {
		return ""
	}
	return string([]rune(s)[start:end])
}

// InsertText inserts text at (line, col) and returns the position just after
// the inserted text. text may contain newlines.
func (d *Doc) InsertText(line, col int, text string) (int, int) {
	line, col = d.ClampPos(line, col)
	parts := strings.Split(text, "\n")
	cur := d.Lines[line]
	off := byteOffset(cur, col)
	head, tail := cur[:off], cur[off:]
	if len(parts) == 1 {
		d.Lines[line] = head + parts[0] + tail
		d.Version++
		d.Dirty = true
		return line, col + utf8.RuneCountInString(parts[0])
	}
	inserted := make([]string, 0, len(parts))
	inserted = append(inserted, head+parts[0])
	inserted = append(inserted, parts[1:len(parts)-1]...)
	last := parts[len(parts)-1]
	inserted = append(inserted, last+tail)
	d.Lines = append(d.Lines[:line], append(inserted, d.Lines[line+1:]...)...)
	d.Version++
	d.Dirty = true
	return line + len(parts) - 1, utf8.RuneCountInString(last)
}

// DeleteRange removes the text between (sl, sc) and (el, ec) and returns it.
// The range is normalized so sl,sc must not come after el,ec.
func (d *Doc) DeleteRange(sl, sc, el, ec int) string {
	sl, sc = d.ClampPos(sl, sc)
	el, ec = d.ClampPos(el, ec)
	if sl > el || (sl == el && sc > ec) {
		sl, sc, el, ec = el, ec, sl, sc
	}
	if sl == el {
		line := d.Lines[sl]
		a, b := byteOffset(line, sc), byteOffset(line, ec)
		if a == b {
			return ""
		}
		d.Lines[sl] = line[:a] + line[b:]
		d.Version++
		d.Dirty = true
		return line[a:b]
	}
	first := d.Lines[sl]
	last := d.Lines[el]
	a, b := byteOffset(first, sc), byteOffset(last, ec)
	removed := first[a:] + "\n" + strings.Join(d.Lines[sl+1:el], "\n")
	if el > sl+1 {
		removed += "\n"
	}
	removed += last[:b]
	merged := first[:a] + last[b:]
	d.Lines = append(d.Lines[:sl], append([]string{merged}, d.Lines[el+1:]...)...)
	d.Version++
	d.Dirty = true
	return removed
}

// Replace swaps the range for text and returns the end position of the new
// text, plus the removed text.
func (d *Doc) Replace(sl, sc, el, ec int, text string) (int, int, string) {
	// Record the insertion point before deleting: DeleteRange normalizes order.
	if sl > el || (sl == el && sc > ec) {
		sl, sc, el, ec = el, ec, sl, sc
	}
	removed := d.DeleteRange(sl, sc, el, ec)
	endLine, endCol := d.InsertText(sl, sc, text)
	return endLine, endCol, removed
}
