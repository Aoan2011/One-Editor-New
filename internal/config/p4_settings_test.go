package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStructuredSettingsDefaultsAndJSONShape(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	def := Default()
	if def.Keyboard.ModifierKey != "control" || def.Panel.Position != "bottom" || def.Panel.RestoreVisibility {
		t.Fatalf("structured defaults = %+v %+v", def.Keyboard, def.Panel)
	}
	if def.Links.Native != nil || def.LinksNativeOn() {
		t.Fatalf("links native must default off: %+v", def.Links)
	}
	body := `{
  "links": { "native": true },
  "keyboard": { "modifierKey": "control+super" },
  "panel": { "position": "right", "restoreVisibility": true },
  "applications": [
    { "name": "edamame", "command": "edamame", "args": ["{file}"], "command-text": "Preview Markdown", "icon": "E", "openWith": true },
    { "name": "btop", "command": "btop", "location": "panel", "padding_x": 2, "keepOpen": true },
    { "name": "dup", "command": "one" },
    { "name": "dup", "command": "two" },
    { "name": "", "command": "bad" },
    { "name": "nocmd", "command": "  " },
    { "name": "lazygit", "command": "lazygit", "cwd": "{workspace}" }
  ]
}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	s := Load()
	if !s.LinksNativeOn() || s.Links.Native == nil || !*s.Links.Native {
		t.Fatalf("links.native not loaded: %+v", s.Links)
	}
	if s.Keyboard.ModifierKey != "control+super" || !s.ModifierSuper() || !s.ModifierNeedsCtrl() {
		t.Fatalf("keyboard = %+v", s.Keyboard)
	}
	if s.Panel.Position != "right" || !s.Panel.RestoreVisibility {
		t.Fatalf("panel = %+v", s.Panel)
	}
	if len(s.Applications) != 4 {
		t.Fatalf("normalized applications = %+v", s.Applications)
	}
	app, ok := s.FindApp("edamame")
	if !ok || app.PaletteLabel() != "App: Preview Markdown" || app.LocationOrDefault() != "editor" || app.KeepOpenOn() {
		t.Fatalf("edamame = %+v", app)
	}
	if app.PaddingFor(3) != 3 {
		t.Fatalf("unset app padding should inherit global: %d", app.PaddingFor(3))
	}
	btop, _ := s.FindApp("btop")
	if btop.LocationOrDefault() != "panel" || btop.PaddingFor(9) != 2 || !btop.KeepOpenOn() {
		t.Fatalf("btop = %+v", btop)
	}
	lazy, _ := s.FindApp("lazygit")
	if lazy.PaletteLabel() != "App: lazygit" {
		t.Fatalf("palette label = %q", lazy.PaletteLabel())
	}

	// Invalid enum values normalize to safe defaults and nested links.native
	// takes precedence over the legacy flat key.
	body = `{"linksNative": true, "links": {"native": false}, "keyboard": {"modifierKey": "hyper"}, "panel": {"position": "left"}}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	s = Load()
	if s.Keyboard.ModifierKey != "control" || s.ModifierSuper() {
		t.Fatalf("invalid modifierKey not normalized: %+v", s.Keyboard)
	}
	if s.Panel.Position != "bottom" {
		t.Fatalf("invalid panel position not normalized: %+v", s.Panel)
	}
	if s.LinksNativeOn() {
		t.Fatal("nested links.native=false must override legacy linksNative=true")
	}
	// Legacy flat key still works when the nested block is absent.
	body = `{"linksNative": true}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if s := Load(); !s.LinksNativeOn() {
		t.Fatal("legacy linksNative=true should still enable native links")
	}
}

func TestSaveScopedStructuredBlocksRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	root := t.TempDir()
	base := Default()
	s := base
	s.Keyboard.ModifierKey = "super"
	s.Panel = PanelSettings{Position: "right", RestoreVisibility: true}
	on := true
	s.Links.Native = &on
	px := 0
	keep := true
	s.Applications = []AppConfig{{Name: "edamame", Command: "edamame", Args: []string{"{file}"}, CommandText: "Preview", Icon: "E", OpenWith: true, Location: "editor", PaddingX: &px, KeepOpen: &keep}}
	if err := SaveScoped(root, s); err != nil {
		t.Fatalf("SaveScoped: %v", err)
	}
	raw, err := os.ReadFile(WorkspacePath(root))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{`"modifierKey": "super"`, `"position": "right"`, `"restoreVisibility": true`, `"native": true`, `"applications"`, `"command-text": "Preview"`, `"padding_x": 0`, `"keepOpen": true`} {
		if !strings.Contains(text, want) {
			t.Errorf("workspace overlay missing %s:\n%s", want, text)
		}
	}
	if strings.Contains(text, `"terminal"`) || strings.Contains(text, `"theme"`) {
		t.Errorf("unchanged blocks should not be written:\n%s", text)
	}
	got := LoadScoped(root)
	if got.Keyboard.ModifierKey != "super" || got.Panel.Position != "right" || !got.Panel.RestoreVisibility || !got.LinksNativeOn() {
		t.Fatalf("LoadScoped structured blocks = %+v %+v %+v", got.Keyboard, got.Panel, got.Links)
	}
	if len(got.Applications) != 1 || got.Applications[0].Name != "edamame" || got.Applications[0].PaddingX == nil || *got.Applications[0].PaddingX != 0 || !got.Applications[0].KeepOpenOn() {
		t.Fatalf("LoadScoped applications = %+v", got.Applications)
	}
	// Restoring base removes the overlay file.
	if err := SaveScoped(root, base); err != nil {
		t.Fatalf("SaveScoped base: %v", err)
	}
	if _, err := os.Stat(WorkspacePath(root)); !os.IsNotExist(err) {
		t.Fatalf("overlay should be removed when nothing differs: %v", err)
	}
}
