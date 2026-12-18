package syntax

import (
	"testing"

	textmate "github.com/eugenioenko/textmate-go"
)

func hasCat(spans []Span, cat textmate.TokenCategory) bool {
	for _, s := range spans {
		if s.Cat == cat {
			return true
		}
	}
	return false
}

func TestForPathSelectsGrammar(t *testing.T) {
	cases := map[string]string{
		"main.go":   "go",
		"init.lua":  "lua",
		"app.tsx":   "tsx",
		"index.ts":  "typescript",
		"README.md": "markdown",
		"data.json": "json",
	}
	for path, want := range cases {
		h := ForPath(path)
		if h == nil {
			t.Errorf("%s: no grammar", path)
			continue
		}
		if h.Language() != want {
			t.Errorf("%s: language = %q, want %q", path, h.Language(), want)
		}
	}
	if h := ForPath("file.unknownext"); h != nil {
		t.Errorf("unknown extension resolved to %q", h.Scope())
	}
}

func TestGoLineSpansClassifyTokens(t *testing.T) {
	h := ForPath("main.go")
	if h == nil {
		t.Fatal("no Go grammar")
	}
	lines := []string{
		"package main",
		"",
		"// greet returns a greeting",
		`func greet(name string) string { return "hi " + name }`,
	}
	h.Sync(lines, 1)
	comment := h.Spans(2, lines[2])
	if !hasCat(comment, textmate.TokenCategoryComment) {
		t.Fatalf("comment spans = %+v", comment)
	}
	code := h.Spans(3, lines[3])
	for _, want := range []textmate.TokenCategory{
		textmate.TokenCategoryKeyword, textmate.TokenCategoryFunction,
		textmate.TokenCategoryString, textmate.TokenCategoryOperator,
		textmate.TokenCategoryPunctuation,
	} {
		if !hasCat(code, want) {
			t.Errorf("line spans missing category %v: %+v", want, code)
		}
	}
	typeLine := "type Point struct{ X int }"
	h.Sync([]string{typeLine}, 2)
	if !hasCat(h.Spans(0, typeLine), textmate.TokenCategoryType) {
		t.Errorf("type declaration did not classify a type: %+v", h.Spans(0, typeLine))
	}
}

func TestSpansCacheInvalidatesOnLineChange(t *testing.T) {
	h := ForPath("main.go")
	if h == nil {
		t.Fatal("no Go grammar")
	}
	h.Sync([]string{"var x = 1"}, 1)
	first := h.Spans(0, "var x = 1")
	if len(first) == 0 {
		t.Fatal("expected spans for declaration")
	}
	h.Sync([]string{"// note"}, 2)
	second := h.Spans(0, "// note")
	if !hasCat(second, textmate.TokenCategoryComment) {
		t.Fatalf("spans after edit = %+v", second)
	}
}
