package fileicons

import "testing"

func TestForFilePicksDevicons(t *testing.T) {
	cases := map[string]string{
		"main.go":       "\ue627",
		"init.lua":      "\ue620",
		"app.tsx":       "\ue7ba",
		"package.json":  "\ue60b",
		"README.md":     "\uf48a",
		"Makefile":      "\ue673",
		"Dockerfile":    "\uf308",
		".gitignore":    "\ue702",
		"notes.unknown": "\uf15b",
	}
	for name, glyph := range cases {
		if got := ForFile(name).Glyph; got != glyph {
			t.Errorf("ForFile(%q) = %q, want %q", name, got, glyph)
		}
	}
	if ForDir(true).Glyph == ForDir(false).Glyph {
		t.Error("open and closed folders should use different glyphs")
	}
}
