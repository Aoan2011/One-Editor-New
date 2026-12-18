package finder

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFuzzyRanksBoundaryAndBasenameMatches(t *testing.T) {
	items := []string{
		"internal/theme/theme.go",
		"internal/term/screen.go",
		"cmd/oen/main.go",
		"README.md",
		"internal/ui/canvas.go",
	}
	got := Fuzzy("thm", items, 10)
	if len(got) == 0 || got[0].Item != "internal/theme/theme.go" {
		t.Fatalf("Fuzzy(thm) top = %+v", got)
	}
	got = Fuzzy("main", items, 10)
	if len(got) == 0 || got[0].Item != "cmd/oen/main.go" {
		t.Fatalf("Fuzzy(main) top = %+v", got)
	}
	if len(Fuzzy("zzz", items, 10)) != 0 {
		t.Error("unexpected matches for zzz")
	}
}

func TestWalkSkipsNoiseDirectories(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"a.go", "sub/b.ts", ".git/config", "node_modules/x.js", "dist/out.js", ".hidden/x"} {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	files := Walk(dir, 100)
	want := map[string]bool{"a.go": true, "sub/b.ts": true}
	if len(files) != len(want) {
		t.Fatalf("Walk = %v, want %v", files, want)
	}
	for _, f := range files {
		if !want[f] {
			t.Errorf("unexpected file %q", f)
		}
	}
}
