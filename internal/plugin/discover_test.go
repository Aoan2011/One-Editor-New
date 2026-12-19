package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func writePlugin(t *testing.T, pluginsDir, dirName, manifest string, files map[string]string) {
	t.Helper()
	dir := filepath.Join(pluginsDir, dirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for rel, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func simpleManifest(id string, extra string) string {
	return `{"id": "` + id + `", "name": "` + id + `", "version": "0.1.0", "apiVersion": 1, "engines": {"oen": ">=0.2.0"}` + extra + `}`
}

func TestDiscoverSourcesAndPrecedence(t *testing.T) {
	base := t.TempDir()
	configDir := filepath.Join(base, "config")
	workspace := filepath.Join(base, "ws")
	systemDir := filepath.Join(base, "system")
	userDir := filepath.Join(configDir, "plugins")
	wsDir := filepath.Join(workspace, ".oen", "plugins")

	writePlugin(t, userDir, "dup", simpleManifest("dup", `, "description": "from user"`), nil)
	writePlugin(t, userDir, "user-only", simpleManifest("user-only", `, "main": "main.lua"`), map[string]string{"main.lua": ""})
	writePlugin(t, systemDir, "dup", simpleManifest("dup", `, "description": "from system"`), nil)
	writePlugin(t, systemDir, "sys-only", simpleManifest("sys-only", ""), nil)
	writePlugin(t, wsDir, "ws-only", simpleManifest("ws-only", ""), nil)

	builtin := fstest.MapFS{
		"oen.demo/plugin.json":  {Data: []byte(simpleManifest("oen.demo", ""))},
		"oen.other/plugin.json": {Data: []byte(simpleManifest("oen.other", `, "main": "main.lua"`))},
		"oen.other/main.lua":    {Data: []byte("")},
		"not-a-plugin/readme":   {Data: []byte("x")},
	}

	// Workspace plugins are not loaded until the workspace is trusted.
	d := Discover(DiscoverOptions{
		ConfigDir:      configDir,
		Workspace:      workspace,
		SystemDir:      systemDir,
		Builtin:        builtin,
		HostAPIVersion: 1,
		HostVersion:    "0.2.0",
	})
	ids := map[string]Source{}
	for _, p := range d.Plugins {
		ids[p.Manifest.ID] = p.Source
	}
	for _, want := range []string{"dup", "user-only", "sys-only", "oen.demo", "oen.other"} {
		if _, ok := ids[want]; !ok {
			t.Errorf("missing plugin %q in %+v", want, ids)
		}
	}
	if _, ok := ids["ws-only"]; ok {
		t.Error("untrusted workspace plugin should not be discovered")
	}
	if ids["dup"] != SourceUser {
		t.Errorf("dup source = %s, want user", ids["dup"])
	}
	joinedWarnings := strings.Join(d.Warnings, "\n")
	if !strings.Contains(joinedWarnings, "already provided by user plugin dup") {
		t.Errorf("missing duplicate warning: %v", d.Warnings)
	}
	if !strings.Contains(joinedWarnings, "disabled until the workspace is trusted") {
		t.Errorf("missing workspace trust warning: %v", d.Warnings)
	}
	if len(d.Warnings) != 2 {
		t.Errorf("warnings = %v", d.Warnings)
	}
	foundTrust := false
	for _, p := range d.Plugins {
		if p.Manifest.ID == "dup" && p.Manifest.Description != "from user" {
			t.Errorf("user plugin should win for duplicate id: %+v", p.Manifest)
		}
		if p.Manifest.ID == "oen.demo" && p.Source != SourceBuiltin {
			t.Errorf("builtin source = %s", p.Source)
		}
		if p.Manifest.ID == "user-only" && p.Dir == "" {
			t.Error("filesystem plugin should record its dir")
		}
		foundTrust = true
	}
	if !foundTrust {
		t.Fatal("no plugins discovered")
	}

	// Trusted workspace plugins are loaded and beat system copies.
	writePlugin(t, wsDir, "dup", simpleManifest("dup", `, "description": "from workspace"`), nil)
	d = Discover(DiscoverOptions{
		ConfigDir:      configDir,
		Workspace:      workspace,
		SystemDir:      systemDir,
		HostAPIVersion: 1,
		HostVersion:    "0.2.0",
		TrustWorkspace: true,
	})
	byID := map[string]Discovered{}
	for _, p := range d.Plugins {
		byID[p.Manifest.ID] = p
	}
	if byID["dup"].Source != SourceUser {
		t.Errorf("user copy should still beat workspace copy, got %s", byID["dup"].Source)
	}
	if byID["ws-only"].Source != SourceWorkspace {
		t.Errorf("ws-only source = %s, want workspace", byID["ws-only"].Source)
	}
}

func TestDiscoverSkipsInvalidPluginsWithWarnings(t *testing.T) {
	configDir := t.TempDir()
	userDir := filepath.Join(configDir, "plugins")
	writePlugin(t, userDir, "good", simpleManifest("good", `, "futureField": 1, "contributes": {"languages": []}`), nil)
	writePlugin(t, userDir, "bad-json", `{`, nil)
	writePlugin(t, userDir, "mismatch", simpleManifest("other-id", ""), nil)
	writePlugin(t, userDir, "too-new", `{"id": "too-new", "version": "1.0.0", "apiVersion": 9}`, nil)
	writePlugin(t, userDir, "old-host", `{"id": "old-host", "version": "1.0.0", "engines": {"oen": ">=9.0.0"}}`, nil)
	writePlugin(t, userDir, "missing-main", simpleManifest("missing-main", `, "main": "nope.lua"`), nil)
	writePlugin(t, userDir, "oen.fake", simpleManifest("oen.fake", ""), nil)
	writePlugin(t, userDir, "missing-theme", `{"id": "missing-theme", "version": "1.0.0", "contributes": {"themes": [{"name": "x", "path": "themes/x.json"}]}}`, nil)
	// A directory without a manifest is silently ignored.
	if err := os.MkdirAll(filepath.Join(userDir, "empty-dir"), 0o755); err != nil {
		t.Fatal(err)
	}

	d := Discover(DiscoverOptions{ConfigDir: configDir, HostAPIVersion: 1, HostVersion: "0.2.0"})
	if len(d.Plugins) != 1 || d.Plugins[0].Manifest.ID != "good" {
		t.Fatalf("plugins = %+v", d.Plugins)
	}
	if len(d.Plugins[0].Warnings) != 2 {
		t.Errorf("warnings for good plugin = %v", d.Plugins[0].Warnings)
	}
	joined := strings.Join(d.Warnings, "\n")
	for _, want := range []string{
		"bad-json", "invalid JSON",
		"mismatch", "must match the plugin directory name",
		"too-new", "host supports up to v1",
		"old-host", `requires oen ">=9.0.0"`,
		"missing-main", `main "nope.lua" not found`,
		"reserved", "reserved for built-in plugins",
		"missing-theme", `file "themes/x.json" not found`,
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("warnings missing %q\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "empty-dir") {
		t.Error("directories without plugin.json should be ignored silently")
	}
}

func TestDiscoverMissingDirsAreQuiet(t *testing.T) {
	d := Discover(DiscoverOptions{
		ConfigDir:      filepath.Join(t.TempDir(), "does-not-exist"),
		Workspace:      filepath.Join(t.TempDir(), "ws"),
		SystemDir:      filepath.Join(t.TempDir(), "sys"),
		HostAPIVersion: 1,
		HostVersion:    "0.2.0",
	})
	if len(d.Plugins) != 0 || len(d.Warnings) != 0 {
		t.Fatalf("missing dirs should produce no plugins or warnings: %+v", d)
	}
}
