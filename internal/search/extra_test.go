package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeTemp(t *testing.T, root, rel, body string) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestWholeWordOptionsAndReplace(t *testing.T) {
	root := t.TempDir()
	writeTemp(t, root, "a.txt", "cat catalog cat\nscatter cat\nCat\n")
	opts := Options{WholeWord: true, Max: 100}
	got, err := FindChecked(root, "cat", opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("matches = %+v, want 3 lines", got)
	}
	if len(got[0].Positions) != 2 || got[0].Positions[0] != 0 || got[0].Positions[1] != 12 {
		t.Fatalf("line 1 positions = %v, want [0 12]", got[0].Positions)
	}
	if len(got[1].Positions) != 1 || got[1].Positions[0] != 8 {
		t.Fatalf("line 2 positions = %v, want [8]", got[1].Positions)
	}
	if len(got[2].Positions) != 1 || got[2].Positions[0] != 0 {
		t.Fatalf("line 3 positions = %v, want [0]", got[2].Positions)
	}
	// Regex whole-word honours boundaries too.
	reGot, err := FindChecked(root, "c.t", Options{WholeWord: true, Regex: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(reGot) != 3 { // cat catalog scatter cat Cat
		t.Fatalf("regex whole word = %+v", reGot)
	}
	// Whole-word replace leaves catalog/scatter alone and keeps Cat's case.
	writeTemp(t, root, "b.txt", "cat catalog scatter cat\n")
	if _, err := ReplaceWithOptions(root, "cat", "dog", opts); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(root, "b.txt"))
	if string(data) != "dog catalog scatter dog\n" {
		t.Fatalf("after whole-word replace = %q", data)
	}
	// Non-word boundaries: underscores and digits count as word runes.
	writeTemp(t, root, "c.txt", "xcat cat_x cat2 (cat)\n")
	cGot, _ := FindChecked(root, "cat", opts)
	if len(cGot) != 1 || len(cGot[0].Positions) != 1 || cGot[0].Positions[0] != 17 {
		t.Fatalf("punctuation boundary positions = %+v", cGot)
	}
}

func TestReplaceAtSingleOccurrence(t *testing.T) {
	root := t.TempDir()
	p := writeTemp(t, root, "dir/f.txt", "one cat two cat\r\ncat three\r\n")
	// Replace the second "cat" on line 1 (rune col 13).
	ok, err := ReplaceAt(root, "dir/f.txt", "cat", "dog", 1, 13, Options{})
	if err != nil || !ok {
		t.Fatalf("ReplaceAt literal: ok=%v err=%v", ok, err)
	}
	data, _ := os.ReadFile(p)
	if string(data) != "one cat two dog\r\ncat three\r\n" {
		t.Fatalf("file after ReplaceAt = %q", data)
	}
	// No match at that column -> ok=false, file untouched.
	if ok, err := ReplaceAt(root, "dir/f.txt", "cat", "dog", 1, 13, Options{}); err != nil || ok {
		t.Fatalf("ReplaceAt at non-match col: ok=%v err=%v", ok, err)
	}
	// Whole-word mode refuses a partial-word position ("catalog").
	writeTemp(t, root, "words.txt", "catalog\n")
	if ok, _ := ReplaceAt(root, "words.txt", "cat", "dog", 1, 1, Options{WholeWord: true}); ok {
		t.Fatal("ReplaceAt whole-word replaced a prefix of catalog")
	}
	// Regex mode with capture expansion at the given rune column.
	writeTemp(t, root, "re.txt", "id=12 name=ab id=34\n")
	ok, err = ReplaceAt(root, "re.txt", `id=(\d+)`, "id[$1]", 1, 15, Options{Regex: true})
	if err != nil || !ok {
		t.Fatalf("ReplaceAt regex: ok=%v err=%v", ok, err)
	}
	data, _ = os.ReadFile(filepath.Join(root, "re.txt"))
	if string(data) != "id=12 name=ab id[34]\n" {
		t.Fatalf("regex ReplaceAt = %q", data)
	}
	// Invalid regex reports an error.
	if _, err := ReplaceAt(root, "re.txt", "(", "x", 1, 1, Options{Regex: true}); err == nil {
		t.Fatal("expected invalid regex error")
	}
	// Missing file reports an error.
	if _, err := ReplaceAt(root, "nope.txt", "a", "b", 1, 1, Options{}); err == nil {
		t.Fatal("expected missing file error")
	}
}

func TestReplaceWithOptionsContextCancellation(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 5; i++ {
		writeTemp(t, root, "f"+string(rune('a'+i))+".txt", "alpha beta\n")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := ReplaceWithOptionsContext(ctx, root, "alpha", "gamma", Options{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if res.Matches != 0 || len(res.Files) != 0 {
		t.Fatalf("canceled replace wrote files: %+v", res)
	}
	// A live context replaces normally.
	res, err = ReplaceWithOptionsContext(context.Background(), root, "alpha", "gamma", Options{})
	if err != nil || res.Matches != 5 || len(res.Files) != 5 {
		t.Fatalf("live replace = %+v err=%v", res, err)
	}
}
