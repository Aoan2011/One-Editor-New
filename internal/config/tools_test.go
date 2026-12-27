package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestToolsSettingsDefaults(t *testing.T) {
	cfg := Default()
	if !cfg.LSPEnabledOn() {
		t.Fatal("lspEnabled should default to on")
	}
	if cfg.LSPSaveOnRenameOn() {
		t.Fatal("lspSaveOnRename should default to off")
	}
	if got := cfg.CodeActionsOnSaveKinds(); len(got) != 0 {
		t.Fatalf("lspCodeActionsOnSave default = %v", got)
	}
	if cfg.FormatOnSave {
		t.Fatal("formatOnSave should default to off")
	}
	if cfg.InlayHints || cfg.InlayHintsOn("go") || cfg.InlayHintsOn("") {
		t.Fatal("inlayHints should default to off")
	}
	if _, ok := cfg.FormatterFor("go", "main.go"); ok {
		t.Fatal("no formatter should be configured by default")
	}
}

func TestToolsSettingsLoadAndNormalize(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{
  "lspEnabled": false,
  "lspSaveOnRename": true,
  "lspCodeActionsOnSave": [" source.organizeImports ", "", "source.fixAll", "source.organizeImports"],
  "formatOnSave": true,
  "formatters": [
    {"language": " Go ", "extensions": ["go", ".GO", "", ".txt"], "command": "  gopls fmt  ", "args": ["--x"], "env": ["A=B"]},
    {"language": "go", "command": "   "},
    {"extensions": ["md"], "command": "mdformat"}
  ],
  "inlayHints": true,
  "inlayHintsByLanguage": {" Go ": true, "PYTHON": false, " ": true}
}`)
	s := Load()
	if s.LSPEnabledOn() {
		t.Fatal("lspEnabled false not loaded")
	}
	if !s.LSPSaveOnRenameOn() {
		t.Fatal("lspSaveOnRename true not loaded")
	}
	wantKinds := []string{"source.organizeImports", "source.fixAll"}
	if got := s.CodeActionsOnSaveKinds(); !reflect.DeepEqual(got, wantKinds) {
		t.Fatalf("lspCodeActionsOnSave = %v, want %v", got, wantKinds)
	}
	// The accessor returns a copy.
	kinds := s.CodeActionsOnSaveKinds()
	kinds[0] = "mutated"
	if s.LSPCodeActionsOnSave[0] != "source.organizeImports" {
		t.Fatal("CodeActionsOnSaveKinds aliases settings")
	}
	if !s.FormatOnSave {
		t.Fatal("formatOnSave not loaded")
	}
	if len(s.Formatters) != 2 {
		t.Fatalf("formatters = %+v", s.Formatters)
	}
	f0 := s.Formatters[0]
	if f0.Language != "go" || f0.Command != "gopls fmt" || !reflect.DeepEqual(f0.Extensions, []string{".go", ".txt"}) {
		t.Fatalf("formatter[0] not normalized: %+v", f0)
	}
	if f0.Args[0] != "--x" || f0.Env[0] != "A=B" {
		t.Fatalf("formatter args/env lost: %+v", f0)
	}
	f1 := s.Formatters[1]
	if f1.Language != "" || f1.Command != "mdformat" || !reflect.DeepEqual(f1.Extensions, []string{".md"}) {
		t.Fatalf("formatter[1] = %+v", f1)
	}
	if !s.InlayHints || !s.InlayHintsOn("go") || s.InlayHintsOn("python") {
		t.Fatalf("inlay hints load mismatch: global=%v map=%v", s.InlayHints, s.InlayHintsByLanguage)
	}
	if _, ok := s.InlayHintsByLanguage[""]; ok || len(s.InlayHintsByLanguage) != 2 {
		t.Fatalf("inlayHintsByLanguage not normalized: %+v", s.InlayHintsByLanguage)
	}
	got, ok := s.FormatterFor("go", "main.txt")
	if !ok || got.Command != "gopls fmt" {
		t.Fatalf("FormatterFor language match = %+v ok=%v", got, ok)
	}
	got, ok = s.FormatterFor("rust", "README.md")
	if !ok || got.Command != "mdformat" {
		t.Fatalf("FormatterFor extension match = %+v ok=%v", got, ok)
	}
	got.Args = append(got.Args, "mutated")
	if len(s.Formatters[0].Args) != 1 {
		t.Fatal("FormatterFor returns aliased args")
	}
	if _, ok := s.FormatterFor("python", "main.py"); ok {
		t.Fatal("unexpected formatter match for python")
	}
}

func TestFormatterForLanguageAndExtensions(t *testing.T) {
	s := Default()
	s.Formatters = []FormatterConfig{
		{Extensions: []string{".md"}, Command: "fmt-md"},
		{Language: "go", Command: "fmt-go", Args: []string{"--x"}},
		{Extensions: []string{"go"}, Command: "fmt-ext"},
	}
	if got, ok := s.FormatterFor("go", "a.md"); !ok || got.Command != "fmt-md" {
		t.Fatalf("first matching formatter should win: %+v ok=%v", got, ok)
	}
	if got, ok := s.FormatterFor("go", "a.txt"); !ok || got.Command != "fmt-go" {
		t.Fatalf("language match = %+v ok=%v", got, ok)
	}
	if got, ok := s.FormatterFor("rust", "a.go"); !ok || got.Command != "fmt-ext" {
		t.Fatalf("extension match = %+v ok=%v", got, ok)
	}
	if _, ok := s.FormatterFor("python", "a.py"); ok {
		t.Fatal("unexpected match for python")
	}
}

func TestInlayHintsResolutionPrecedence(t *testing.T) {
	s := Default()
	on, off := true, false
	s.LSPServers = []LSPServerConfig{
		{ID: "s1", Command: "s1-lsp", Languages: []string{"go"}, InlayHints: &on},
		{ID: "s2", Command: "s2-lsp", Languages: []string{"go"}, InlayHints: &off},
	}
	if !s.InlayHintsForServer("go", "s1") || s.InlayHintsForServer("go", "s2") || s.InlayHintsForServer("go", "missing") {
		t.Fatalf("per-server inlay hints with global off: s1=%v s2=%v missing=%v",
			s.InlayHintsForServer("go", "s1"), s.InlayHintsForServer("go", "s2"), s.InlayHintsForServer("go", "missing"))
	}
	s.InlayHints = true
	if !s.InlayHintsForServer("go", "s1") || s.InlayHintsForServer("go", "s2") || !s.InlayHintsForServer("go", "missing") {
		t.Fatalf("per-server override should beat global on: s1=%v s2=%v missing=%v",
			s.InlayHintsForServer("go", "s1"), s.InlayHintsForServer("go", "s2"), s.InlayHintsForServer("go", "missing"))
	}
	s.InlayHintsByLanguage = map[string]bool{"go": false}
	if !s.InlayHintsForServer("go", "s1") || s.InlayHintsForServer("go", "s2") || s.InlayHintsForServer("go", "missing") {
		t.Fatalf("per-language override should beat global on: s1=%v s2=%v missing=%v",
			s.InlayHintsForServer("go", "s1"), s.InlayHintsForServer("go", "s2"), s.InlayHintsForServer("go", "missing"))
	}
}

func TestWorkspaceOverlayAndSaveTools(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{
  "lspEnabled": false,
  "lspSaveOnRename": true,
  "lspCodeActionsOnSave": ["source.fixAll"],
  "formatOnSave": false,
  "formatters": [{"language": "go", "command": "userfmt"}],
  "inlayHints": false,
  "inlayHintsByLanguage": {"go": true, "python": true}
}`)
	root := t.TempDir()
	writeWorkspaceSettings(t, root, `{
  "formatOnSave": true,
  "lspCodeActionsOnSave": ["source.organizeImports"],
  "formatters": [{"language": "go", "extensions": ["go"], "command": "wsfmt", "args": ["{file}"]}],
  "inlayHints": true,
  "inlayHintsByLanguage": {"python": false, "rust": true}
}`)
	got, status := LoadScopedStatus(root)
	if status.Corrupt || status.Error != "" {
		t.Fatalf("status = %+v", status)
	}
	if got.LSPEnabledOn() {
		t.Fatal("inherited lspEnabled=false lost")
	}
	if !got.LSPSaveOnRenameOn() {
		t.Fatal("inherited lspSaveOnRename=true lost")
	}
	if !got.FormatOnSave {
		t.Fatal("workspace formatOnSave=true not applied")
	}
	if kinds := got.CodeActionsOnSaveKinds(); !reflect.DeepEqual(kinds, []string{"source.organizeImports"}) {
		t.Fatalf("workspace codeActionsOnSave = %v", kinds)
	}
	if len(got.Formatters) != 1 || got.Formatters[0].Command != "wsfmt" || !reflect.DeepEqual(got.Formatters[0].Args, []string{"{file}"}) {
		t.Fatalf("workspace formatters = %+v", got.Formatters)
	}
	if !got.InlayHints {
		t.Fatal("workspace inlayHints=true not applied")
	}
	wantInlay := map[string]bool{"go": true, "python": false, "rust": true}
	if !reflect.DeepEqual(got.InlayHintsByLanguage, wantInlay) {
		t.Fatalf("merged inlayHintsByLanguage = %+v, want %+v", got.InlayHintsByLanguage, wantInlay)
	}

	// Saving writes only keys changed relative to the user base; unchanged
	// inherited entries are preserved on reload.
	if err := SaveScoped(root, got); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, ".oen", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		`"formatOnSave": true`,
		`"lspCodeActionsOnSave"`,
		`"wsfmt"`,
		`"inlayHints": true`,
		`"python": false`,
		`"rust": true`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("saved workspace settings missing %q:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{`"lspEnabled"`, `"lspSaveOnRename"`, `"go": true`} {
		if strings.Contains(text, unwanted) {
			t.Fatalf("saved workspace settings wrote inherited key %q:\n%s", unwanted, text)
		}
	}
	reloaded := LoadScoped(root)
	if !reloaded.FormatOnSave || reloaded.LSPEnabledOn() || !reloaded.LSPSaveOnRenameOn() ||
		len(reloaded.Formatters) != 1 || reloaded.Formatters[0].Command != "wsfmt" ||
		!reflect.DeepEqual(reloaded.InlayHintsByLanguage, wantInlay) {
		t.Fatalf("workspace reload mismatch: %+v", reloaded)
	}
	// Clearing formatters writes an explicit empty list because the user base
	// has a formatter; booleans matching the user base (false) are omitted.
	cleared := got
	cleared.InlayHints = false
	cleared.FormatOnSave = false
	cleared.Formatters = nil
	if err := SaveScoped(root, cleared); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(root, ".oen", "settings.json"))
	text = string(data)
	if !strings.Contains(text, `"formatters": []`) {
		t.Fatalf("explicit empty formatters override not saved:\n%s", text)
	}
	if strings.Contains(text, `"formatOnSave": false`) || strings.Contains(text, `"inlayHints": false`) {
		t.Fatalf("booleans equal to user base should be omitted:\n%s", text)
	}
}
