package config

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadEditorGrammarsFromUserSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{
  "editor": {
    "grammars": [
      {"path": "grammars/Just.tmLanguage.json", "language": "Just", "fileTypes": ["just", " ", "Justfile"], "aliases": ["justfile"], "plugin": " lang-just "},
      {"path": ""},
      {"path": "grammars/zig.tmLanguage.json", "language": " ZIG ", "scope": "source.zig", "fileTypes": ["zig"]}
    ]
  }
}`)
	s := Load()
	want := []GrammarConfig{
		{Path: "grammars/Just.tmLanguage.json", Language: "just", FileTypes: []string{"just", "Justfile"}, Aliases: []string{"justfile"}, Plugin: "lang-just"},
		{Path: "grammars/zig.tmLanguage.json", Language: "zig", Scope: "source.zig", FileTypes: []string{"zig"}},
	}
	if !reflect.DeepEqual(s.Editor.Grammars, want) {
		t.Fatalf("editor.grammars = %+v\nwant %+v", s.Editor.Grammars, want)
	}
	// The diff defaults survive alongside the grammar list.
	if s.Editor.DiffMode != "split" || s.Editor.MergeConflictView != "two-column" {
		t.Errorf("editor defaults lost: %+v", s.Editor)
	}
}

func TestWorkspaceOverlayReplacesEditorGrammars(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{
  "editor": {
    "diffMode": "unified",
    "grammars": [{"path": "user.tmLanguage.json", "language": "user"}]
  }
}`)
	root := t.TempDir()
	writeWorkspaceSettings(t, root, `{
  // workspace grammars replace the user list
  "editor": {
    "grammars": [
      {"path": "grammars/demo.tmLanguage.json", "language": "demo", "fileTypes": ["*.demo"]}
    ]
  }
}`)
	got, status := LoadScopedStatus(root)
	if status.Corrupt || status.Error != "" {
		t.Fatalf("status = %+v", status)
	}
	if got.Editor.DiffMode != "unified" {
		t.Errorf("unrelated editor field lost: %q", got.Editor.DiffMode)
	}
	want := []GrammarConfig{{Path: "grammars/demo.tmLanguage.json", Language: "demo", FileTypes: []string{"*.demo"}}}
	if !reflect.DeepEqual(got.Editor.Grammars, want) {
		t.Fatalf("grammars = %+v, want %+v", got.Editor.Grammars, want)
	}

	// Without an editor.grammars key the user list is inherited.
	root2 := t.TempDir()
	writeWorkspaceSettings(t, root2, `{"editor": {"diffContext": "full"}}`)
	got2 := LoadScoped(root2)
	if len(got2.Editor.Grammars) != 1 || got2.Editor.Grammars[0].Language != "user" {
		t.Fatalf("user grammars not inherited: %+v", got2.Editor.Grammars)
	}
	if got2.Editor.DiffContext != "full" {
		t.Errorf("diffContext = %q", got2.Editor.DiffContext)
	}
}

func TestEditorGrammarsForWorkspaceResolvesRelativePaths(t *testing.T) {
	root := t.TempDir()
	abs := filepath.Join(t.TempDir(), "abs.tmLanguage.json")
	o := EditorOptions{Grammars: []GrammarConfig{
		{Path: "grammars/just.tmLanguage.json", Language: "just", FileTypes: []string{"just"}},
		{Path: abs, Language: "abs"},
	}}
	got := o.GrammarsForWorkspace(root)
	if len(got) != 2 {
		t.Fatalf("got %d grammars", len(got))
	}
	if want := filepath.Join(root, "grammars", "just.tmLanguage.json"); got[0].Path != want {
		t.Errorf("relative path = %q, want %q", got[0].Path, want)
	}
	if got[1].Path != abs {
		t.Errorf("absolute path changed: %q", got[1].Path)
	}
	// The returned list is a copy and does not alias the settings slice.
	got[0].FileTypes[0] = "mutated"
	if o.Grammars[0].FileTypes[0] != "just" || o.Grammars[0].Path != "grammars/just.tmLanguage.json" {
		t.Errorf("settings mutated through result: %+v", o.Grammars[0])
	}
	if o.GrammarsForWorkspace(root)[0].Path == o.Grammars[0].Path {
		t.Errorf("relative path was not resolved")
	}
	if res := (EditorOptions{}).GrammarsForWorkspace(root); res != nil {
		t.Errorf("empty grammars resolved to %+v", res)
	}
}
