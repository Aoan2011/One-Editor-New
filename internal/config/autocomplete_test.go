package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAutocompleteSettingsDefaultsAndLoad(t *testing.T) {
	cfg := Default()
	if !cfg.Autocomplete.AutoSuggestOn() || !cfg.Autocomplete.SignatureHelpOn() || !cfg.Autocomplete.PathCompletionOn() {
		t.Fatalf("autocomplete defaults should all be on: %+v", cfg.Autocomplete)
	}
	if got := cfg.Autocomplete.Debounce(); got != 150*time.Millisecond {
		t.Fatalf("default debounce = %v, want 150ms", got)
	}

	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{
  "autocomplete": {"autoSuggest": false, "signatureHelp": false, "pathCompletion": false, "debounce": 40}
}`), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded := Load()
	if loaded.Autocomplete.AutoSuggestOn() || loaded.Autocomplete.SignatureHelpOn() || loaded.Autocomplete.PathCompletionOn() {
		t.Fatalf("autocomplete toggles not loaded: %+v", loaded.Autocomplete)
	}
	if got := loaded.Autocomplete.Debounce(); got != 40*time.Millisecond {
		t.Fatalf("loaded debounce = %v, want 40ms", got)
	}

	// Clamp out-of-range debounce values.
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"autocomplete":{"debounce":1}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Load().Autocomplete.Debounce(); got != 10*time.Millisecond {
		t.Fatalf("debounce clamp low = %v, want 10ms", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"autocomplete":{"debounce":99999}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Load().Autocomplete.Debounce(); got != 2000*time.Millisecond {
		t.Fatalf("debounce clamp high = %v, want 2000ms", got)
	}
}

func TestAutocompleteWorkspaceOverlayAndSave(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	root := t.TempDir()
	wsDir := filepath.Join(root, ".oen")
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "settings.json"), []byte(`{
  "autocomplete": {"signatureHelp": false, "debounce": 80}
}`), 0o644); err != nil {
		t.Fatal(err)
	}
	scoped := LoadScoped(root)
	if !scoped.Autocomplete.AutoSuggestOn() || scoped.Autocomplete.SignatureHelpOn() || !scoped.Autocomplete.PathCompletionOn() {
		t.Fatalf("workspace autocomplete overlay mismatch: %+v", scoped.Autocomplete)
	}
	if got := scoped.Autocomplete.Debounce(); got != 80*time.Millisecond {
		t.Fatalf("workspace debounce = %v, want 80ms", got)
	}

	// Saving a changed autoSuggest writes only the autocomplete field that
	// differs from the user settings.
	save := scoped
	off := false
	save.Autocomplete.AutoSuggest = &off
	if err := SaveScoped(root, save); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(wsDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, `"autoSuggest": false`) || !strings.Contains(text, `"debounce": 80`) {
		t.Fatalf("saved workspace overlay missing autocomplete fields:\n%s", text)
	}
	if strings.Contains(text, `"pathCompletion"`) {
		t.Fatalf("saved overlay wrote unchanged pathCompletion:\n%s", text)
	}
}
