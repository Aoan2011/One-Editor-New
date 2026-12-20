package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadDocWithTrailingNewlineCases(t *testing.T) {
	cases := []struct {
		name    string
		data    string
		show    bool
		want    []string
		wantStd []string // what LoadDoc (show=true) must return
	}{
		{"a b newline keep", "a\nb\n", true, []string{"a", "b", ""}, []string{"a", "b", ""}},
		{"a b newline drop", "a\nb\n", false, []string{"a", "b"}, []string{"a", "b", ""}},
		{"a b no newline keep", "a\nb", true, []string{"a", "b"}, []string{"a", "b"}},
		{"a b no newline drop", "a\nb", false, []string{"a", "b"}, []string{"a", "b"}},
		{"empty keep", "", true, []string{""}, []string{""}},
		{"empty drop", "", false, []string{""}, []string{""}},
		{"only newline keep", "\n", true, []string{"", ""}, []string{"", ""}},
		{"only newline drop", "\n", false, []string{""}, []string{"", ""}},
		{"double newline keep", "a\n\n", true, []string{"a", "", ""}, []string{"a", "", ""}},
		{"double newline drop", "a\n\n", false, []string{"a", ""}, []string{"a", "", ""}},
		{"single line newline keep", "a\n", true, []string{"a", ""}, []string{"a", ""}},
		{"single line newline drop", "a\n", false, []string{"a"}, []string{"a", ""}},
		{"crlf newline keep", "a\r\nb\r\n", true, []string{"a", "b", ""}, []string{"a", "b", ""}},
		{"crlf newline drop", "a\r\nb\r\n", false, []string{"a", "b"}, []string{"a", "b", ""}},
		{"crlf no newline drop", "a\r\nb", false, []string{"a", "b"}, []string{"a", "b"}},
	}
	dir := t.TempDir()
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, "case"+string(rune('a'+i))+".txt")
			if err := os.WriteFile(path, []byte(tc.data), 0644); err != nil {
				t.Fatal(err)
			}
			doc, err := LoadDocWithTrailingNewline(path, tc.show)
			if err != nil {
				t.Fatalf("LoadDocWithTrailingNewline: %v", err)
			}
			if !reflect.DeepEqual(doc.Lines, tc.want) {
				t.Fatalf("Lines = %#v, want %#v", doc.Lines, tc.want)
			}
			if doc.Path != path {
				t.Fatalf("Path = %q, want %q", doc.Path, path)
			}
			if doc.Version != 0 || doc.Dirty {
				t.Fatalf("Version=%d Dirty=%v, want 0/false", doc.Version, doc.Dirty)
			}
			wantEOL := "\n"
			if strings.Contains(tc.data, "\r\n") {
				wantEOL = "\r\n"
			}
			if doc.EOL != wantEOL {
				t.Fatalf("EOL = %q, want %q", doc.EOL, wantEOL)
			}
			if doc.BOM {
				t.Fatalf("BOM = true, want false")
			}
			// LoadDoc always keeps the showTrailingNewline=true behavior.
			legacy, err := LoadDoc(path)
			if err != nil {
				t.Fatalf("LoadDoc: %v", err)
			}
			if !reflect.DeepEqual(legacy.Lines, tc.wantStd) {
				t.Fatalf("LoadDoc Lines = %#v, want %#v", legacy.Lines, tc.wantStd)
			}
		})
	}
}

func TestLoadDocWithTrailingNewlinePreservesBOMAndCRLF(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "crlf-bom.txt")
	if err := os.WriteFile(path, []byte("\ufeffa\r\nb\r\n"), 0644); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadDocWithTrailingNewline(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if !doc.BOM {
		t.Fatalf("BOM = false, want true")
	}
	if doc.EOL != "\r\n" {
		t.Fatalf("EOL = %q, want \\r\\n", doc.EOL)
	}
	if doc.Path != path {
		t.Fatalf("Path = %q, want %q", doc.Path, path)
	}
	if want := []string{"a", "b"}; !reflect.DeepEqual(doc.Lines, want) {
		t.Fatalf("Lines = %#v, want %#v", doc.Lines, want)
	}
	if got, want := doc.Text(), "\ufeffa\r\nb"; got != want {
		t.Fatalf("Text = %q, want %q", got, want)
	}
	if err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), "\ufeffa\r\nb"; got != want {
		t.Fatalf("saved bytes = %q, want %q", got, want)
	}

	// With the setting on, the CRLF-produced trailing empty line is kept.
	keptPath := filepath.Join(dir, "crlf-bom-kept.txt")
	if err := os.WriteFile(keptPath, []byte("\ufeffa\r\nb\r\n"), 0644); err != nil {
		t.Fatal(err)
	}
	kept, err := LoadDocWithTrailingNewline(keptPath, true)
	if err != nil {
		t.Fatal(err)
	}
	if !kept.BOM || kept.EOL != "\r\n" {
		t.Fatalf("kept BOM=%v EOL=%q, want true/\\r\\n", kept.BOM, kept.EOL)
	}
	if want := []string{"a", "b", ""}; !reflect.DeepEqual(kept.Lines, want) {
		t.Fatalf("kept Lines = %#v, want %#v", kept.Lines, want)
	}
	if got, want := kept.Text(), "\ufeffa\r\nb\r\n"; got != want {
		t.Fatalf("kept Text = %q, want %q", got, want)
	}
}

func TestLoadDocWithTrailingNewlineMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist.txt")
	doc, err := LoadDocWithTrailingNewline(missing, false)
	if err == nil {
		t.Fatalf("expected error for missing file, got doc %#v", doc)
	}
	if doc != nil {
		t.Fatalf("doc = %#v, want nil", doc)
	}
}

func TestLoadDocWithTrailingNewlineSaveDropsTrailingNewline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(path, []byte("a\nb\n"), 0644); err != nil {
		t.Fatal(err)
	}
	doc, err := LoadDocWithTrailingNewline(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "b"}; !reflect.DeepEqual(doc.Lines, want) {
		t.Fatalf("Lines = %#v, want %#v", doc.Lines, want)
	}
	if got, want := doc.Text(), "a\nb"; got != want {
		t.Fatalf("Text = %q, want %q", got, want)
	}
	// Save must not silently re-add the trailing newline.
	if err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), "a\nb"; got != want {
		t.Fatalf("after Save = %q, want %q", got, want)
	}
	if doc.Dirty {
		t.Fatalf("Dirty = true after Save")
	}

	// SaveAs round-trip to a second file keeps the same text.
	other := filepath.Join(dir, "copy.txt")
	if err := doc.SaveAs(other); err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(copied), "a\nb"; got != want {
		t.Fatalf("SaveAs bytes = %q, want %q", got, want)
	}
	if doc.Path != other {
		t.Fatalf("Path = %q, want %q", doc.Path, other)
	}

	// Reloading the saved copy with the setting off yields the same lines.
	again, err := LoadDocWithTrailingNewline(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a", "b"}; !reflect.DeepEqual(again.Lines, want) {
		t.Fatalf("reloaded Lines = %#v, want %#v", again.Lines, want)
	}
}
