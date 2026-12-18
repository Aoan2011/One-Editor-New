package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaultsWhenMissing(t *testing.T) {
	t.Setenv("OEN_CONFIG_DIR", t.TempDir())
	s := Load()
	if s.Theme != "lazyvim" || s.TabSize != 4 || !s.ShowExplorer || s.ExplorerWidth != 28 {
		t.Fatalf("defaults = %+v", s)
	}
	if s.LSP["go"] != "gopls" {
		t.Errorf("go LSP default = %q", s.LSP["go"])
	}
}

func TestLoadJSONCOverridesDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	body := `{
  // comment
  "theme": "nord-ish",
  "tabSize": 2,
  "lsp": { "go": "gopls -remote=auto", },
}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	s := Load()
	if s.Theme != "nord-ish" || s.TabSize != 2 {
		t.Fatalf("loaded = %+v", s)
	}
	if s.LSP["go"] != "gopls -remote=auto" {
		t.Errorf("lsp go = %q", s.LSP["go"])
	}
	if s.ExplorerWidth != 28 {
		t.Errorf("unset explorerWidth = %d", s.ExplorerWidth)
	}
}

func TestMalformedSettingsFallBack(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{nope"), 0644); err != nil {
		t.Fatal(err)
	}
	if s := Load(); s.Theme != "lazyvim" || s.TabSize != 4 {
		t.Fatalf("fallback = %+v", s)
	}
}
