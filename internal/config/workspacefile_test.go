package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceFileSaveLoadRoundTripRelative(t *testing.T) {
	base := t.TempDir()
	app := filepath.Join(base, "app")
	lib := filepath.Join(base, "libs", "shared")
	for _, d := range []string{app, lib} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Save from a different working directory: folders stay relative to the
	// workspace file's directory.
	wsPath := filepath.Join(base, "demo.oen")
	folders := []ResolvedFolder{
		{Path: app, Name: "app"},
		{Path: lib, Name: "Shared Lib"},
	}
	if err := SaveWorkspaceFile(wsPath, folders); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(wsPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, `"path": "app"`) || !strings.Contains(text, `"path": "libs/shared"`) {
		t.Fatalf("workspace file should hold relative paths:\n%s", text)
	}
	if !strings.Contains(text, `"name": "Shared Lib"`) {
		t.Fatalf("explicit display name not stored:\n%s", text)
	}
	if strings.Contains(text, `"name": "app"`) {
		t.Fatalf("default name should be omitted:\n%s", text)
	}

	got, err := LoadWorkspaceFile(wsPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Path != app || got[0].Name != "app" || got[1].Path != lib || got[1].Name != "Shared Lib" {
		t.Fatalf("loaded folders = %+v", got)
	}
}

func TestWorkspaceFileLoadHandlesDuplicatesMissingAndJSONC(t *testing.T) {
	base := t.TempDir()
	a := filepath.Join(base, "a")
	b := filepath.Join(base, "b")
	for _, d := range []string{a, b} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	wsPath := filepath.Join(base, "ws.json")
	// Comments, trailing commas, duplicates, empty and missing folders.
	content := `{
  // mixed roots
  "folders": [
    { "path": "a" },
    { "path": "./a/" },
    { "path": "b", "name": "Bee" },
    { "path": "does-not-exist" },
    { "path": "" },
  ],
}`
	if err := os.WriteFile(wsPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadWorkspaceFile(wsPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Path != a || got[1].Path != b || got[1].Name != "Bee" {
		t.Fatalf("loaded = %+v", got)
	}

	// No valid folder remains -> error.
	if err := os.WriteFile(wsPath, []byte(`{"folders":[{"path":"missing"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWorkspaceFile(wsPath); err == nil {
		t.Fatal("expected error when no folder exists")
	}
	// Invalid JSON and empty folders -> error.
	if err := os.WriteFile(wsPath, []byte(`{"folders": [`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWorkspaceFile(wsPath); err == nil || !strings.Contains(err.Error(), "invalid workspace file") {
		t.Fatalf("invalid JSON error = %v", err)
	}
	if err := os.WriteFile(wsPath, []byte(`{"folders": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWorkspaceFile(wsPath); err == nil {
		t.Fatal("expected error for empty folders")
	}
	// SaveWorkspaceFile rejects an empty list.
	if err := SaveWorkspaceFile(filepath.Join(base, "x.oen"), nil); err == nil {
		t.Fatal("expected error saving zero folders")
	}
}

func TestWorkspaceFileAbsolutePathFallback(t *testing.T) {
	// An absolute folder entry loads as-is (not joined with the file dir).
	base := t.TempDir()
	other := t.TempDir()
	wsPath := filepath.Join(base, "abs.oen")
	if err := os.WriteFile(wsPath, []byte(`{"folders":[{"path":`+quoteJSON(other)+`}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadWorkspaceFile(wsPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != other || got[0].Name != filepath.Base(other) {
		t.Fatalf("loaded = %+v, want %s", got, other)
	}
}

func quoteJSON(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}
