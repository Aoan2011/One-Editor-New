package plugin

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func sampleContributions(prefix string) Contributions {
	return Contributions{
		Commands: []CommandContribution{
			{ID: prefix + ".run", Title: "Run", Category: "Test"},
			{ID: prefix + ".stop", Title: "Stop"},
		},
		Views: []ViewContribution{
			{ID: prefix + ".view", Title: "View", Location: "sidebar"},
		},
		StatusBarItems: []StatusBarItem{
			{ID: prefix + ".status", Text: prefix, Alignment: "left"},
		},
		Themes: []ThemeContribution{
			{Name: prefix + "-theme", Label: "Theme", Type: "dark", Path: "themes/t.json"},
		},
		Locales: []LocaleContribution{
			{Locale: prefix + "-XX", Path: "locales/x.json"},
		},
	}
}

func TestRegistryRegisterQueryAndUnregister(t *testing.T) {
	r := NewRegistry()
	if err := r.Register("plugin-a", sampleContributions("plugin-a")); err != nil {
		t.Fatal(err)
	}
	if err := r.Register("plugin-b", sampleContributions("plugin-b")); err != nil {
		t.Fatal(err)
	}
	if !r.HasPlugin("plugin-a") || !r.HasPlugin("plugin-b") {
		t.Fatal("plugins should be registered")
	}
	cmds := r.Commands()
	if len(cmds) != 4 || cmds[0].ID != "plugin-a.run" || cmds[0].PluginID != "plugin-a" || cmds[0].Category != "Test" {
		t.Fatalf("commands = %+v", cmds)
	}
	if cmd, ok := r.Command("plugin-b.stop"); !ok || cmd.Title != "Stop" || cmd.PluginID != "plugin-b" {
		t.Fatalf("Command lookup = %+v, %v", cmd, ok)
	}
	if _, ok := r.Command("missing"); ok {
		t.Error("missing command should not resolve")
	}
	if got := len(r.Views()); got != 2 {
		t.Errorf("views = %d", got)
	}
	if got := len(r.StatusItems()); got != 2 {
		t.Errorf("status items = %d", got)
	}
	if got := len(r.Themes()); got != 2 {
		t.Errorf("themes = %d", got)
	}
	if got := len(r.Locales()); got != 2 {
		t.Errorf("locales = %d", got)
	}

	// Re-registering an existing plugin id is rejected.
	if err := r.Register("plugin-a", Contributions{}); err == nil {
		t.Error("duplicate plugin registration should fail")
	}

	// Unregister removes everything owned by the plugin and nothing else.
	r.Unregister("plugin-a")
	if r.HasPlugin("plugin-a") {
		t.Error("plugin-a still registered after Unregister")
	}
	if _, ok := r.Command("plugin-a.run"); ok {
		t.Error("plugin-a command still present")
	}
	views := r.Views()
	if len(views) != 1 || views[0].PluginID != "plugin-b" {
		t.Errorf("views after unregister = %+v", views)
	}
	if len(r.StatusItems()) != 1 || len(r.Themes()) != 1 || len(r.Locales()) != 1 {
		t.Error("other plugins' contributions were removed")
	}
	if len(r.Commands()) != 2 {
		t.Errorf("plugin-b commands should remain, got %+v", r.Commands())
	}
}

func TestRegistryConflictIsAtomic(t *testing.T) {
	r := NewRegistry()
	if err := r.Register("plugin-a", sampleContributions("plugin-a")); err != nil {
		t.Fatal(err)
	}
	// plugin-b declares a fresh command and view but reuses plugin-a's status id.
	clash := Contributions{
		Commands: []CommandContribution{{ID: "plugin-b.run", Title: "Run"}},
		Views:    []ViewContribution{{ID: "plugin-b.view", Title: "View"}},
		StatusBarItems: []StatusBarItem{
			{ID: "plugin-a.status", Text: "clash"},
		},
	}
	err := r.Register("plugin-b", clash)
	if err == nil {
		t.Fatal("expected conflict error")
	}
	if _, ok := r.Command("plugin-b.run"); ok {
		t.Error("partially registered command from conflicted plugin")
	}
	if len(r.Views()) != 1 || r.HasPlugin("plugin-b") {
		t.Error("conflicted plugin should not be registered")
	}

	themeClash := Contributions{Themes: []ThemeContribution{{Name: "plugin-a-theme", Path: "x.json"}}}
	if err := r.Register("plugin-b", themeClash); err == nil {
		t.Error("expected theme conflict")
	}
	localeClash := Contributions{Locales: []LocaleContribution{{Locale: "plugin-a-XX", Path: "x.json"}}}
	if err := r.Register("plugin-b", localeClash); err == nil {
		t.Error("expected locale conflict")
	}
	dupTheme := Contributions{Themes: []ThemeContribution{{Name: "dup", Path: "a.json"}, {Name: "dup", Path: "b.json"}}}
	if err := r.Register("plugin-b", dupTheme); err == nil {
		t.Error("expected duplicate theme error")
	}
	// After fixing the conflict, registration succeeds.
	if err := r.Register("plugin-b", sampleContributions("plugin-b")); err != nil {
		t.Fatal(err)
	}
}

func TestStateStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cfg", "plugins.json")
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Plugins) != 0 {
		t.Fatalf("missing file should yield empty state: %+v", st.Plugins)
	}
	ps, created := st.Ensure("fixture-hello")
	if !created || !ps.Enabled || ps.Approved {
		t.Fatalf("default entry = %+v, created=%v", ps, created)
	}
	if _, created := st.Ensure("fixture-hello"); created {
		t.Error("Ensure should reuse an existing entry")
	}
	ps.Approved = true
	ps.Source = SourceUser
	ps.Version = "0.1.0"
	ps.Granted = NewPermissions(map[string]PermissionValue{
		"workspace.read": {Set: true, List: []string{"src"}},
		"editor.read":    {Set: true, All: true},
	})
	if err := SaveState(path, st); err != nil {
		t.Fatal(err)
	}
	back, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	got := back.Plugins["fixture-hello"]
	if got == nil || !got.Enabled || !got.Approved || got.Source != SourceUser || got.Version != "0.1.0" {
		t.Fatalf("reloaded state = %+v", got)
	}
	if !got.Granted.Values["editor.read"].All || !reflect.DeepEqual(got.Granted.Values["workspace.read"].List, []string{"src"}) {
		t.Fatalf("granted = %+v", got.Granted)
	}
	// No temporary files are left behind.
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("unexpected files after save: %v", entries)
	}
}

func TestStateLoadRejectsCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plugins.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadState(path); err == nil {
		t.Fatal("corrupt plugins.json should return an error")
	}
}

func TestNeedsApproval(t *testing.T) {
	m := &Manifest{ID: "p", Version: "1.0.0", Permissions: NewPermissions(map[string]PermissionValue{
		"workspace.read": {Set: true, List: []string{"src"}},
		"editor.read":    {Set: true, All: true},
	})}
	if !NeedsApproval(m, &PluginState{Enabled: true}) {
		t.Error("fresh state needs approval")
	}
	ps := &PluginState{Enabled: true, Approved: true, Granted: NewPermissions(map[string]PermissionValue{
		"editor.read": {Set: true, All: true},
	})}
	if !NeedsApproval(m, ps) {
		t.Error("approval missing a requested permission should prompt again")
	}
	ps.Granted = NewPermissions(map[string]PermissionValue{
		"editor.read":    {Set: true, All: true},
		"workspace.read": {Set: true, All: true},
	})
	if NeedsApproval(m, ps) {
		t.Error("all requested permissions granted should not prompt")
	}
	noPerms := &Manifest{ID: "theme", Version: "1.0.0"}
	if NeedsApproval(noPerms, &PluginState{Enabled: true}) {
		t.Error("plugins without permissions never prompt")
	}
	if NeedsApproval(nil, ps) {
		t.Error("nil manifest never prompts")
	}
}
