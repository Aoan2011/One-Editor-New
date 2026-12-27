package syntax

import (
	"os"
	"path/filepath"
	"strings"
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

func writeGrammarFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBundledCatalogHas120PlusLanguagesAndJust(t *testing.T) {
	reg := DefaultRegistry()
	langs := reg.Languages()
	if len(langs) < 120 {
		t.Fatalf("bundled languages = %d, want 120+", len(langs))
	}
	var just *Grammar
	for i := range langs {
		if langs[i].ID == "just" {
			just = &langs[i]
		}
	}
	if just == nil || just.Scope != "source.just" || just.External {
		t.Fatalf("just grammar = %+v", just)
	}
	h := reg.ForPath("Justfile")
	if h == nil || h.ID() != "just" || h.Name() != "Just" {
		t.Fatalf("Justfile highlighter = %+v", h)
	}
	// Aliases, ids and extensions all resolve to the same language.
	for _, sel := range []string{"just", "justfile", "Justfile", "tsx", "bash", "typescript"} {
		if g, ok := reg.GrammarForLanguage(sel); !ok || g.ID == "" {
			t.Errorf("GrammarForLanguage(%q) = %+v ok=%v", sel, g, ok)
		}
	}
	if g, ok := reg.GrammarForLanguage("bash"); !ok || g.ID != "shellscript" {
		t.Errorf("bash alias = %+v ok=%v", g, ok)
	}
	if g, ok := reg.GrammarForLanguage("text"); ok {
		t.Errorf("plain text should have no grammar: %+v", g)
	}
	lines := []string{
		"# build the project",
		`build target="release":`,
		`  echo "building {{target}}"`,
	}
	h.Sync(lines, 1)
	if spans := h.Spans(0, lines[0]); !hasCat(spans, textmate.TokenCategoryComment) {
		t.Errorf("just comment spans = %+v", spans)
	}
	if spans := h.Spans(1, lines[1]); !hasCat(spans, textmate.TokenCategoryFunction) {
		t.Errorf("just recipe spans = %+v", spans)
	}
	if spans := h.Spans(2, lines[2]); !hasCat(spans, textmate.TokenCategoryString) {
		t.Errorf("just string spans = %+v", spans)
	}
}

func TestExternalGrammarOverridesBundledAndMatchesFileTypes(t *testing.T) {
	dir := t.TempDir()
	zigPath := writeGrammarFile(t, dir, "zig.tmLanguage.json", `{
  "name": "Zig Override",
  "scopeName": "source.zig",
  "fileTypes": ["zig"],
  "patterns": [
    {"name": "keyword.control.zig", "match": "\\bconst\\b"},
    {"name": "entity.name.function.zig", "match": "\\bfn\\s+[A-Za-z_]+"}
  ]
}`)
	justPath := writeGrammarFile(t, dir, "Just.tmLanguage.json", `{
  "name": "Just Override",
  "scopeName": "source.just",
  "fileTypes": ["just", "justfile"],
  "patterns": [
    {"name": "comment.line.number-sign.just", "match": "#.*$"},
    {"name": "string.quoted.double.just", "begin": "\"", "end": "\""}
  ]
}`)
	reg := NewRegistry([]ExternalGrammar{
		{Path: zigPath, Language: "zig"},
		{Path: justPath},
	})
	if w := reg.Warnings(); len(w) != 0 {
		t.Fatalf("unexpected warnings: %v", w)
	}

	zig, ok := reg.GrammarForPath("src/main.zig")
	if !ok || !zig.External || zig.ID != "zig" || zig.Scope != "source.zig" || zig.Name != "Zig Override" {
		t.Fatalf("zig grammar = %+v ok=%v", zig, ok)
	}
	hz := reg.ForPath("src/main.zig")
	if hz == nil {
		t.Fatal("no zig highlighter")
	}
	hz.Sync([]string{"const x = fn main"}, 1)
	if spans := hz.Spans(0, "const x = fn main"); !hasCat(spans, textmate.TokenCategoryKeyword) || !hasCat(spans, textmate.TokenCategoryFunction) {
		t.Errorf("external zig spans = %+v", spans)
	}

	// External just grammar overrides the bundled supplementary one; the id
	// defaults to the file name and aliases/file types are inherited.
	just, ok := reg.GrammarForPath("Justfile")
	if !ok || !just.External || just.ID != "just" || just.Name != "Just Override" {
		t.Fatalf("just grammar = %+v ok=%v", just, ok)
	}
	if g, ok := reg.GrammarForLanguage("justfile"); !ok || g.Scope != "source.just" || !g.External {
		t.Fatalf("just alias lookup = %+v ok=%v", g, ok)
	}
	// Bundled languages keep working alongside overrides.
	if h := reg.ForPath("main.go"); h == nil || h.ID() != "go" {
		t.Fatalf("go highlighter after overrides = %+v", h)
	}
	count := len(reg.Languages())
	if count < 120 {
		t.Fatalf("languages after overrides = %d", count)
	}
}

func TestExternalGrammarCrossIncludeAndGlobs(t *testing.T) {
	dir := t.TempDir()
	demoPath := writeGrammarFile(t, dir, "demo.tmLanguage.json", `{
  "name": "Demo",
  "scopeName": "source.demo",
  "patterns": [
    {"include": "source.go"},
    {"name": "constant.numeric.demo", "match": "\\b[0-9]+\\b"}
  ]
}`)
	reg := NewRegistry([]ExternalGrammar{{
		Path:      demoPath,
		Language:  "demo",
		FileTypes: []string{"*.demo"},
		Aliases:   []string{"demolang"},
	}})
	if w := reg.Warnings(); len(w) != 0 {
		t.Fatalf("unexpected warnings: %v", w)
	}
	g, ok := reg.GrammarForPath("notes/x.demo")
	if !ok || g.ID != "demo" || !g.External {
		t.Fatalf("demo grammar = %+v ok=%v", g, ok)
	}
	if _, ok := reg.GrammarForPath("notes/x.notdemo"); ok {
		t.Fatal("glob file type matched wrong extension")
	}
	h := reg.ForLanguage("demolang")
	if h == nil || h.ID() != "demo" || h.Scope() != "source.demo" {
		t.Fatalf("demo highlighter = %+v", h)
	}
	line := `func greet() int { return 42 }`
	h.Sync([]string{line}, 1)
	spans := h.Spans(0, line)
	if !hasCat(spans, textmate.TokenCategoryKeyword) {
		t.Errorf("cross-grammar include did not highlight Go keyword: %+v", spans)
	}
	if !hasCat(spans, textmate.TokenCategoryNumber) {
		t.Errorf("demo rule did not highlight number: %+v", spans)
	}
}

func TestExternalGrammarWarnings(t *testing.T) {
	dir := t.TempDir()
	plist := writeGrammarFile(t, dir, "plist.tmLanguage", `<?xml version="1.0"?><plist></plist>`)
	broken := writeGrammarFile(t, dir, "broken.tmLanguage.json", `{"scopeName": "source.broken",}`)
	noScope := writeGrammarFile(t, dir, "noscope.tmLanguage.json", `{"name": "No Scope", "patterns": []}`)
	mismatch := writeGrammarFile(t, dir, "mismatch.tmLanguage.json", `{
  "name": "Mismatch",
  "scopeName": "source.actual",
  "patterns": [{"name": "keyword.control.mismatch", "match": "\\bmagic\\b"}]
}`)
	good := writeGrammarFile(t, dir, "good.tmLanguage.json", `{
  "name": "Good",
  "scopeName": "source.good",
  "patterns": [{"name": "keyword.control.good", "match": "\\bgoodword\\b"}]
}`)
	reg := NewRegistry([]ExternalGrammar{
		{},
		{Path: filepath.Join(dir, "missing.tmLanguage.json")},
		{Path: plist},
		{Path: broken},
		{Path: noScope},
		{Path: mismatch, Language: "mismatch", Scope: "source.wrong"},
		{Path: good, Language: "good"},
	})
	w := reg.Warnings()
	if len(w) < 6 {
		t.Fatalf("warnings = %v, want at least 6", w)
	}
	joined := strings.Join(w, "\n")
	for _, frag := range []string{
		"missing path",
		"cannot read file",
		"unsupported grammar format",
		"invalid grammar",
		"missing scopeName",
		`scope "source.wrong" ignored`,
	} {
		if !strings.Contains(joined, frag) {
			t.Errorf("warnings missing %q:\n%s", frag, joined)
		}
	}
	// The mismatched grammar still loads under its real scope.
	h := reg.ForLanguage("mismatch")
	if h == nil || h.Scope() != "source.actual" {
		t.Fatalf("mismatch highlighter = %+v", h)
	}
	h.Sync([]string{"magic"}, 1)
	if !hasCat(h.Spans(0, "magic"), textmate.TokenCategoryKeyword) {
		t.Errorf("mismatch grammar did not tokenize: %+v", h.Spans(0, "magic"))
	}
	if h := reg.ForPath("x.good"); h == nil {
		t.Fatal("good grammar not loaded after earlier warnings")
	}
}

func TestExternalGrammarLaterEntryWins(t *testing.T) {
	dir := t.TempDir()
	first := writeGrammarFile(t, dir, "first.tmLanguage.json", `{"name": "First", "scopeName": "source.dup", "patterns": [{"name": "keyword.control.dup", "match": "\\bone\\b"}]}`)
	second := writeGrammarFile(t, dir, "second.tmLanguage.json", `{"name": "Second", "scopeName": "source.dup", "patterns": [{"name": "keyword.control.dup", "match": "\\btwo\\b"}]}`)
	reg := NewRegistry([]ExternalGrammar{
		{Path: first, Language: "dup"},
		{Path: second, Language: "dup"},
	})
	if g, ok := reg.GrammarForLanguage("dup"); !ok || g.Name != "Second" {
		t.Fatalf("later entry should win: %+v ok=%v", g, ok)
	}
	// Only one language entry remains for the duplicated id.
	count := 0
	for _, g := range reg.Languages() {
		if g.ID == "dup" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("dup language entries = %d, want 1", count)
	}
}
