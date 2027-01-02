package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func boolPtr(v bool) *bool { return &v }

func intPtr(v int) *int { return &v }

func writeUserSettings(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeWorkspaceSettings(t *testing.T, root, body string) {
	t.Helper()
	path := WorkspacePath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWorkspacePath(t *testing.T) {
	got := WorkspacePath(filepath.Join("some", "root"))
	want := filepath.Join("some", "root", ".oen", "settings.json")
	if got != want {
		t.Fatalf("WorkspacePath = %q, want %q", got, want)
	}
}

func TestLoadScopedFromMatchesLoadScopedStatus(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{"theme":"midnight","tabSize":2,"lsp":{"go":"gopls"}}`)
	root := t.TempDir()
	writeWorkspaceSettings(t, root, `{
		// workspace overrides
		"theme": "daylight",
		"lsp": {"go": "", "python": "pyright"},
	}`)
	base := Load()
	got, status := LoadScopedFrom(base, root)
	want, wantStatus := LoadScopedStatus(root)
	if !reflect.DeepEqual(got, want) || status != wantStatus {
		t.Fatalf("LoadScopedFrom mismatch:\n got  %+v %+v\n want %+v %+v", got, status, want, wantStatus)
	}
	if got.Theme != "daylight" || got.TabSize != 2 || got.LSP["python"] != "pyright" {
		t.Fatalf("overlay not applied: theme=%q tab=%d lsp=%v", got.Theme, got.TabSize, got.LSP)
	}
	if _, exists := got.LSP["go"]; exists {
		t.Fatalf("empty workspace lsp value should delete inherited key: %v", got.LSP)
	}
	// Empty root and missing workspace file return the base untouched.
	if same, st := LoadScopedFrom(base, ""); !reflect.DeepEqual(same, base) || st.Exists || st.Corrupt {
		t.Fatalf("empty root = %+v %+v", same, st)
	}
	empty := t.TempDir()
	if same, st := LoadScopedFrom(base, empty); !reflect.DeepEqual(same, base) || st.Exists || st.Path == "" {
		t.Fatalf("missing workspace = %+v %+v", same, st)
	}
}

func TestLoadScopedMergesPartialOverlay(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{
  "theme": "user-theme",
  "tabSize": 2,
  "useTabs": true,
  "wordWrap": true,
  "wordWrapColumn": 40,
  "showMenuBar": true,
  "autoIndent": false,
  "lsp": {"go": "gopls-user"},
  "languageOverrides": {
    "go": {"wordWrap": false, "wordWrapColumn": 60, "wordWrapBreak": "character"}
  }
}`)
	root := t.TempDir()
	writeWorkspaceSettings(t, root, `{
  // workspace overlay
  "tabSize": 8,
  "wordWrap": false,
  "showMenuBar": false,
  "autoIndent": true,
  "lsp": {"go": "gopls-ws", "rust": "rust-analyzer"},
  "languageOverrides": {
    "markdown": {},
    "go": {"wordWrapColumn": 100},
  },
}`)
	got, status := LoadScopedStatus(root)
	if !status.Exists || status.Corrupt || status.Error != "" || status.Path != WorkspacePath(root) {
		t.Fatalf("status = %+v", status)
	}
	if got.Theme != "user-theme" {
		t.Errorf("theme = %q, want inherited user-theme", got.Theme)
	}
	if got.TabSize != 8 {
		t.Errorf("tabSize = %d, want 8", got.TabSize)
	}
	if !got.UseTabs {
		t.Errorf("useTabs = false, want inherited true")
	}
	if got.WordWrap {
		t.Errorf("wordWrap = true, want explicit false override")
	}
	if got.WordWrapColumn != 40 {
		t.Errorf("wordWrapColumn = %d, want inherited 40", got.WordWrapColumn)
	}
	if got.ShowMenuBar == nil || *got.ShowMenuBar {
		t.Errorf("showMenuBar = %v, want explicit false", got.ShowMenuBar)
	}
	if got.AutoIndent == nil || !*got.AutoIndent {
		t.Errorf("autoIndent = %v, want explicit true", got.AutoIndent)
	}
	if got.AutoDedent != nil {
		t.Errorf("autoDedent = %v, want inherited nil", got.AutoDedent)
	}
	if got.LSP["go"] != "gopls-ws" {
		t.Errorf("lsp go = %q, want gopls-ws", got.LSP["go"])
	}
	if got.LSP["rust"] != "rust-analyzer" {
		t.Errorf("lsp rust = %q, want rust-analyzer", got.LSP["rust"])
	}
	if got.LSP["typescript"] != "typescript-language-server --stdio" {
		t.Errorf("lsp typescript = %q, want inherited default", got.LSP["typescript"])
	}
	md, ok := got.LanguageOverrides["markdown"]
	if !ok {
		t.Fatalf("languageOverrides missing explicit empty markdown entry: %+v", got.LanguageOverrides)
	}
	if !reflect.DeepEqual(md, WrapOverride{}) {
		t.Errorf("markdown override = %+v, want empty", md)
	}
	goOv, ok := got.LanguageOverrides["go"]
	if !ok {
		t.Fatalf("languageOverrides missing go entry: %+v", got.LanguageOverrides)
	}
	wantGo := WrapOverride{WordWrap: boolPtr(false), WordWrapColumn: intPtr(100), WordWrapBreak: "character"}
	if !reflect.DeepEqual(goOv, wantGo) {
		t.Errorf("go override = %+v, want %+v", goOv, wantGo)
	}
}

func TestLoadScopedExplicitZeroAndEmptyValues(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{
  "theme": "user-theme",
  "wordWrapColumn": 40,
  "autoReloadMaxMB": 10,
  "largeFileHighlightMB": 7,
  "largeFileReadOnlyMB": 8,
  "explorerWidth": 40,
  "tabBarStyle": "hidden"
}`)
	root := t.TempDir()
	writeWorkspaceSettings(t, root, `{
  "theme": "",
  "tabBarStyle": "",
  "wordWrapColumn": 0,
  "autoReloadMaxMB": 0,
  "largeFileHighlightMB": 0,
  "largeFileReadOnlyMB": 0
}`)
	got := LoadScoped(root)
	// Explicit empty strings override the user's value and are normalized
	// back to the built-in defaults.
	if got.Theme != "lazyvim" {
		t.Errorf("theme = %q, want normalized default lazyvim", got.Theme)
	}
	if got.TabBarStyle != "extended" {
		t.Errorf("tabBarStyle = %q, want normalized default extended", got.TabBarStyle)
	}
	if got.WordWrapColumn != 0 || got.AutoReloadMaxMB != 0 || got.LargeFileHighlightMB != 0 || got.LargeFileReadOnlyMB != 0 {
		t.Errorf("explicit zeros not applied: col=%d reload=%d hl=%d ro=%d",
			got.WordWrapColumn, got.AutoReloadMaxMB, got.LargeFileHighlightMB, got.LargeFileReadOnlyMB)
	}
	// Absent keys still inherit the user value.
	if got.ExplorerWidth != 40 {
		t.Errorf("explorerWidth = %d, want inherited 40", got.ExplorerWidth)
	}
}

func TestLoadScopedAcceptsCommentsAndUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	root := t.TempDir()
	writeWorkspaceSettings(t, root, `{
  /* block comment */
  "futureKey": {"nested": true},
  "tabSize": 3, // trailing comment
}`)
	got := LoadScoped(root)
	if got.TabSize != 3 {
		t.Errorf("tabSize = %d, want 3", got.TabSize)
	}
	if got.Theme != "lazyvim" {
		t.Errorf("theme = %q, want default lazyvim", got.Theme)
	}
}

func TestLoadScopedMissingOrEmptyRootUsesUserSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{"theme": "user-theme", "tabSize": 2}`)
	user := Load()
	if user.Theme != "user-theme" || user.TabSize != 2 {
		t.Fatalf("user settings = %+v", user)
	}

	root := t.TempDir()
	got, status := LoadScopedStatus(root)
	if !reflect.DeepEqual(got, user) {
		t.Errorf("missing workspace changed settings: %+v", got)
	}
	if status.Exists || status.Corrupt || status.Error != "" || status.Path != WorkspacePath(root) {
		t.Errorf("missing status = %+v", status)
	}

	got, status = LoadScopedStatus("")
	if !reflect.DeepEqual(got, user) {
		t.Errorf("empty root changed settings: %+v", got)
	}
	if status.Exists || status.Corrupt || status.Error != "" || status.Path != "" {
		t.Errorf("empty root status = %+v", status)
	}
}

func TestLoadScopedMalformedWorkspaceIsIgnored(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{"theme": "user-theme", "tabSize": 2}`)
	user := Load()
	root := t.TempDir()
	writeWorkspaceSettings(t, root, `{"theme": "ws-theme", "tabSize": }`)

	got, status := LoadScopedStatus(root)
	if !reflect.DeepEqual(got, user) {
		t.Errorf("malformed workspace should be ignored, got %+v", got)
	}
	if !status.Exists || !status.Corrupt {
		t.Errorf("status = %+v, want Exists and Corrupt", status)
	}
	if status.Error == "" {
		t.Errorf("status.Error is empty, want parse error")
	}
	if status.Path != WorkspacePath(root) {
		t.Errorf("status.Path = %q, want %q", status.Path, WorkspacePath(root))
	}

	// Type mismatch is also treated as corrupt rather than breaking the load.
	writeWorkspaceSettings(t, root, `{"tabSize": "huge"}`)
	got, status = LoadScopedStatus(root)
	if !reflect.DeepEqual(got, user) || !status.Corrupt || status.Error == "" {
		t.Errorf("type mismatch: got=%+v status=%+v", got, status)
	}
}

func TestSaveScopedRoundTripWritesOnlyChangedKeys(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{"theme": "user-theme", "tabSize": 2}`)
	root := t.TempDir()

	s := Load()
	s.TabSize = 8
	s.WordWrap = true
	s.AutoIndent = boolPtr(false)
	s.ShowMenuBar = boolPtr(true)
	s.LSP["go"] = "gopls -remote=auto"
	s.LanguageOverrides = map[string]WrapOverride{
		"markdown": {WordWrap: boolPtr(false), WordWrapColumn: intPtr(80), WordWrapBreak: "character"},
	}

	if err := SaveScoped(root, s); err != nil {
		t.Fatalf("SaveScoped: %v", err)
	}
	path := WorkspacePath(root)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read workspace file: %v", err)
	}
	if !strings.HasSuffix(string(data), "\n") {
		t.Errorf("workspace file should end with a newline: %q", data)
	}
	if !strings.Contains(string(data), "\n  \"") {
		t.Errorf("workspace file should use two-space indentation: %q", data)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		t.Fatalf("workspace file is not plain JSON: %v\n%s", err, data)
	}
	wantKeys := map[string]bool{
		"tabSize":           true,
		"wordWrap":          true,
		"autoIndent":        true,
		"showMenuBar":       true,
		"lsp":               true,
		"languageOverrides": true,
	}
	for k := range wantKeys {
		if _, ok := keys[k]; !ok {
			t.Errorf("workspace file missing changed key %q: %s", k, data)
		}
	}
	for k := range keys {
		if !wantKeys[k] {
			t.Errorf("workspace file unexpectedly contains unchanged key %q: %s", k, data)
		}
	}
	if _, ok := keys["theme"]; ok {
		t.Errorf("workspace file must not contain unchanged theme: %s", data)
	}
	var lsp map[string]string
	if err := json.Unmarshal(keys["lsp"], &lsp); err != nil {
		t.Fatalf("unmarshal lsp: %v", err)
	}
	if len(lsp) != 1 || lsp["go"] != "gopls -remote=auto" {
		t.Errorf("lsp diff = %+v, want only changed go entry", lsp)
	}

	got, status := LoadScopedStatus(root)
	if status.Corrupt || status.Error != "" {
		t.Fatalf("round trip status = %+v", status)
	}
	if !reflect.DeepEqual(got, s) {
		t.Errorf("round trip mismatch:\n got  %+v\n want %+v", got, s)
	}
}

func TestSaveScopedExplicitZeroAndFalseRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	root := t.TempDir()

	s := Load()
	s.WordWrapColumn = 0 // equals default, should be omitted
	s.ShowExplorer = false
	s.AutoReload = boolPtr(false)
	s.ShowMenuBar = boolPtr(false)
	s.LargeFileHighlightMB = 0
	s.WordWrapBreak = "character"

	if err := SaveScoped(root, s); err != nil {
		t.Fatalf("SaveScoped: %v", err)
	}
	data, err := os.ReadFile(WorkspacePath(root))
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		t.Fatal(err)
	}
	if _, ok := keys["wordWrapColumn"]; ok {
		t.Errorf("unchanged zero wordWrapColumn should be omitted: %s", data)
	}
	if string(keys["showExplorer"]) != "false" {
		t.Errorf("showExplorer in file = %s, want false", keys["showExplorer"])
	}
	if string(keys["autoReload"]) != "false" {
		t.Errorf("autoReload in file = %s, want false", keys["autoReload"])
	}
	if string(keys["showMenuBar"]) != "false" {
		t.Errorf("showMenuBar in file = %s, want false", keys["showMenuBar"])
	}
	if string(keys["largeFileHighlightMB"]) != "0" {
		t.Errorf("largeFileHighlightMB in file = %s, want 0", keys["largeFileHighlightMB"])
	}
	got := LoadScoped(root)
	if !reflect.DeepEqual(got, s) {
		t.Errorf("round trip mismatch:\n got  %+v\n want %+v", got, s)
	}
}

func TestSaveScopedPointerBoolInherit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{"autoIndent": false, "showMenuBar": true}`)
	root := t.TempDir()

	s := Load()
	if s.AutoIndentOn() || !s.MenuBarVisible() {
		t.Fatalf("user pointer bools not loaded: %+v", s)
	}
	// Only theme changes; nil pointer bools mean inherit and must not be
	// written even though the user settings set them explicitly.
	s.Theme = "other"
	if err := SaveScoped(root, s); err != nil {
		t.Fatalf("SaveScoped: %v", err)
	}
	data, err := os.ReadFile(WorkspacePath(root))
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		t.Fatal(err)
	}
	if _, ok := keys["autoIndent"]; ok {
		t.Errorf("nil autoIndent (inherit) must not be written: %s", data)
	}
	if _, ok := keys["showMenuBar"]; ok {
		t.Errorf("nil showMenuBar (inherit) must not be written: %s", data)
	}
	if _, ok := keys["theme"]; !ok {
		t.Errorf("changed theme missing: %s", data)
	}
	got := LoadScoped(root)
	if got.Theme != "other" {
		t.Errorf("theme = %q, want other", got.Theme)
	}
	if got.AutoIndentOn() {
		t.Errorf("autoIndent should inherit user false")
	}
	if !got.MenuBarVisible() {
		t.Errorf("showMenuBar should inherit user true")
	}

	// Setting a pointer to the same value as the user is also omitted.
	s.AutoIndent = boolPtr(false)
	s.ShowMenuBar = boolPtr(true)
	if err := SaveScoped(root, s); err != nil {
		t.Fatalf("SaveScoped same pointers: %v", err)
	}
	data, _ = os.ReadFile(WorkspacePath(root))
	keys = nil
	if err := json.Unmarshal(data, &keys); err != nil {
		t.Fatal(err)
	}
	if _, ok := keys["autoIndent"]; ok {
		t.Errorf("autoIndent equal to user should be omitted: %s", data)
	}
	if _, ok := keys["showMenuBar"]; ok {
		t.Errorf("showMenuBar equal to user should be omitted: %s", data)
	}
	if !reflect.DeepEqual(LoadScoped(root), s) {
		t.Errorf("round trip with equal pointers failed")
	}
}

func TestSaveScopedLanguageOverridesDiff(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{"languageOverrides": {"go": {"wordWrap": false}}}`)
	root := t.TempDir()

	s := Load()
	// go is unchanged and should not be written; markdown is new.
	s.LanguageOverrides["markdown"] = WrapOverride{WordWrap: boolPtr(true)}
	if err := SaveScoped(root, s); err != nil {
		t.Fatalf("SaveScoped: %v", err)
	}
	data, err := os.ReadFile(WorkspacePath(root))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		LanguageOverrides map[string]WrapOverride `json:"languageOverrides"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.LanguageOverrides) != 1 {
		t.Fatalf("written overrides = %+v, want only markdown: %s", file.LanguageOverrides, data)
	}
	if _, ok := file.LanguageOverrides["markdown"]; !ok {
		t.Errorf("markdown override missing: %s", data)
	}
	got := LoadScoped(root)
	if !reflect.DeepEqual(got, s) {
		t.Errorf("round trip mismatch:\n got  %+v\n want %+v", got.LanguageOverrides, s.LanguageOverrides)
	}
}

func TestSaveScopedRemovesFileWhenNothingDiffers(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	root := t.TempDir()
	base := Load()

	// Saving identical settings does not create a file.
	if err := SaveScoped(root, base); err != nil {
		t.Fatalf("SaveScoped no diff: %v", err)
	}
	if _, err := os.Stat(WorkspacePath(root)); !os.IsNotExist(err) {
		t.Fatalf("workspace file should not exist, stat err = %v", err)
	}

	// Create a file via a real change, then remove it by saving the baseline.
	changed := base
	changed.TabSize = 2
	if err := SaveScoped(root, changed); err != nil {
		t.Fatalf("SaveScoped changed: %v", err)
	}
	if _, err := os.Stat(WorkspacePath(root)); err != nil {
		t.Fatalf("workspace file should exist: %v", err)
	}
	if err := SaveScoped(root, base); err != nil {
		t.Fatalf("SaveScoped baseline: %v", err)
	}
	if _, err := os.Stat(WorkspacePath(root)); !os.IsNotExist(err) {
		t.Fatalf("workspace file should be removed, stat err = %v", err)
	}
}

func TestSaveScopedEmptyRootErrors(t *testing.T) {
	t.Setenv("OEN_CONFIG_DIR", t.TempDir())
	if err := SaveScoped("", Load()); err == nil {
		t.Errorf("SaveScoped with empty root should error")
	}
	if err := RemoveWorkspace(""); err == nil {
		t.Errorf("RemoveWorkspace with empty root should error")
	}
}

func TestRemoveWorkspace(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	root := t.TempDir()
	s := Load()
	s.TabSize = 2
	if err := SaveScoped(root, s); err != nil {
		t.Fatalf("SaveScoped: %v", err)
	}
	if err := RemoveWorkspace(root); err != nil {
		t.Fatalf("RemoveWorkspace: %v", err)
	}
	if _, err := os.Stat(WorkspacePath(root)); !os.IsNotExist(err) {
		t.Fatalf("workspace file still present after RemoveWorkspace, stat err = %v", err)
	}
	// Removing again (missing) is not an error.
	if err := RemoveWorkspace(root); err != nil {
		t.Fatalf("second RemoveWorkspace: %v", err)
	}
	if got := LoadScoped(root); !reflect.DeepEqual(got, Load()) {
		t.Errorf("after removal LoadScoped != user settings")
	}
}

func TestLoadScopedLSPDeletion(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{
  "lsp": {"go": "gopls-user", "python": "pyright-user", "rust": "rust-analyzer"}
}`)
	user := Load()
	before := cloneStringMap(user.LSP)
	root := t.TempDir()
	writeWorkspaceSettings(t, root, `{"lsp": {"go": "", "python": "pyright"}}`)

	got := LoadScoped(root)
	if _, ok := got.LSP["go"]; ok {
		t.Errorf("lsp go should be deleted, got %q", got.LSP["go"])
	}
	if got.LSP["python"] != "pyright" {
		t.Errorf("lsp python = %q, want pyright", got.LSP["python"])
	}
	if got.LSP["rust"] != "rust-analyzer" {
		t.Errorf("lsp rust = %q, want inherited rust-analyzer", got.LSP["rust"])
	}
	if got.LSP["typescript"] != "typescript-language-server --stdio" {
		t.Errorf("lsp typescript = %q, want inherited default", got.LSP["typescript"])
	}
	if !reflect.DeepEqual(user.LSP, before) {
		t.Errorf("user lsp map mutated: got %+v, want %+v", user.LSP, before)
	}
	if after := Load(); !reflect.DeepEqual(after.LSP, before) {
		t.Errorf("reloaded user lsp changed: got %+v, want %+v", after.LSP, before)
	}

	// Deleting a key absent from the base is a no-op.
	writeWorkspaceSettings(t, root, `{"lsp": {"nosuch": ""}}`)
	got = LoadScoped(root)
	if _, ok := got.LSP["nosuch"]; ok {
		t.Errorf("deleted absent key should stay absent: %+v", got.LSP)
	}
	if !reflect.DeepEqual(got.LSP, before) {
		t.Errorf("no-op deletion changed lsp: got %+v, want %+v", got.LSP, before)
	}
}

func TestLoadScopedLanguageOverridesDeletion(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{
  "languageOverrides": {
    "markdown": {"wordWrap": false, "wordWrapColumn": 80, "wordWrapBreak": "character"},
    "go": {"wordWrapColumn": 60},
    "rust": {"wordWrapBreak": "character"}
  }
}`)
	user := Load()
	before := make(map[string]WrapOverride, len(user.LanguageOverrides))
	for lang, ov := range user.LanguageOverrides {
		before[lang] = cloneWrapOverride(ov)
	}
	root := t.TempDir()
	writeWorkspaceSettings(t, root, `{"languageOverrides": {"markdown": null, "go": {"wordWrap": true}}}`)

	got := LoadScoped(root)
	if _, ok := got.LanguageOverrides["markdown"]; ok {
		t.Errorf("markdown override should be deleted: %+v", got.LanguageOverrides["markdown"])
	}
	goOv, ok := got.LanguageOverrides["go"]
	if !ok {
		t.Fatalf("languageOverrides missing go entry: %+v", got.LanguageOverrides)
	}
	wantGo := WrapOverride{WordWrap: boolPtr(true), WordWrapColumn: intPtr(60)}
	if !reflect.DeepEqual(goOv, wantGo) {
		t.Errorf("go override = %+v, want %+v", goOv, wantGo)
	}
	if !reflect.DeepEqual(got.LanguageOverrides["rust"], before["rust"]) {
		t.Errorf("rust override = %+v, want inherited %+v", got.LanguageOverrides["rust"], before["rust"])
	}
	if !reflect.DeepEqual(user.LanguageOverrides, before) {
		t.Errorf("user languageOverrides mutated: got %+v, want %+v", user.LanguageOverrides, before)
	}
	if after := Load(); !reflect.DeepEqual(after.LanguageOverrides, before) {
		t.Errorf("reloaded user languageOverrides changed: got %+v, want %+v", after.LanguageOverrides, before)
	}

	// Deleting an absent language is a no-op; explicit {} still keeps/creates
	// the language entry and empty patches preserve existing fields.
	writeWorkspaceSettings(t, root, `{"languageOverrides": {"nosuch": null, "python": {}, "markdown": {}}}`)
	got = LoadScoped(root)
	if _, ok := got.LanguageOverrides["nosuch"]; ok {
		t.Errorf("deleted absent language should stay absent: %+v", got.LanguageOverrides)
	}
	py, ok := got.LanguageOverrides["python"]
	if !ok {
		t.Fatalf("explicit empty python entry missing: %+v", got.LanguageOverrides)
	}
	if !reflect.DeepEqual(py, WrapOverride{}) {
		t.Errorf("python override = %+v, want empty", py)
	}
	md, ok := got.LanguageOverrides["markdown"]
	if !ok {
		t.Fatalf("explicit empty markdown entry missing: %+v", got.LanguageOverrides)
	}
	if !reflect.DeepEqual(md, before["markdown"]) {
		t.Errorf("markdown override = %+v, want preserved %+v", md, before["markdown"])
	}
	if !reflect.DeepEqual(got.LanguageOverrides["go"], before["go"]) {
		t.Errorf("go override = %+v, want inherited %+v", got.LanguageOverrides["go"], before["go"])
	}
}

func TestSaveScopedDeletionRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{
  "lsp": {"go": "gopls-user", "python": "pyright-user"},
  "languageOverrides": {
    "markdown": {"wordWrap": true, "wordWrapColumn": 80},
    "go": {"wordWrap": false}
  }
}`)
	root := t.TempDir()

	s := Load()
	delete(s.LSP, "go")
	delete(s.LanguageOverrides, "markdown")
	if err := SaveScoped(root, s); err != nil {
		t.Fatalf("SaveScoped: %v", err)
	}
	data, err := os.ReadFile(WorkspacePath(root))
	if err != nil {
		t.Fatalf("read workspace file: %v", err)
	}
	if !strings.Contains(string(data), `"go": ""`) {
		t.Errorf("workspace file should contain lsp deletion marker: %s", data)
	}
	if !strings.Contains(string(data), `"markdown": null`) {
		t.Errorf("workspace file should contain languageOverrides deletion marker: %s", data)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		t.Fatalf("workspace file is not plain JSON: %v\n%s", err, data)
	}
	var lsp map[string]string
	if err := json.Unmarshal(keys["lsp"], &lsp); err != nil {
		t.Fatalf("unmarshal lsp: %v", err)
	}
	if len(lsp) != 1 {
		t.Errorf("lsp diff = %+v, want only go deletion", lsp)
	}
	if _, ok := lsp["go"]; !ok {
		t.Errorf("lsp diff missing go deletion marker: %+v", lsp)
	}
	var langs map[string]json.RawMessage
	if err := json.Unmarshal(keys["languageOverrides"], &langs); err != nil {
		t.Fatalf("unmarshal languageOverrides: %v", err)
	}
	if len(langs) != 1 {
		t.Errorf("languageOverrides diff = %s, want only markdown deletion", keys["languageOverrides"])
	}
	if raw, ok := langs["markdown"]; !ok || string(raw) != "null" {
		t.Errorf("markdown diff = %s (present=%v), want null", raw, ok)
	}

	got, status := LoadScopedStatus(root)
	if status.Corrupt || status.Error != "" {
		t.Fatalf("round trip status = %+v", status)
	}
	if _, ok := got.LSP["go"]; ok {
		t.Errorf("round trip lsp still has go: %+v", got.LSP)
	}
	if _, ok := got.LanguageOverrides["markdown"]; ok {
		t.Errorf("round trip languageOverrides still has markdown: %+v", got.LanguageOverrides)
	}
	if !reflect.DeepEqual(got.LSP, s.LSP) {
		t.Errorf("round trip lsp mismatch:\n got  %+v\n want %+v", got.LSP, s.LSP)
	}
	if !reflect.DeepEqual(got.LanguageOverrides, s.LanguageOverrides) {
		t.Errorf("round trip languageOverrides mismatch:\n got  %+v\n want %+v", got.LanguageOverrides, s.LanguageOverrides)
	}
	if !reflect.DeepEqual(got, s) {
		t.Errorf("round trip mismatch:\n got  %+v\n want %+v", got, s)
	}
}

func TestSaveScopedNoDeletionWritesOnlyChangedEntries(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{
  "lsp": {"go": "gopls-user", "python": "pyright-user"},
  "languageOverrides": {
    "markdown": {"wordWrap": true, "wordWrapColumn": 80},
    "go": {"wordWrap": false}
  }
}`)
	root := t.TempDir()

	s := Load()
	s.LSP["python"] = "pyright-new"
	s.LanguageOverrides["markdown"] = WrapOverride{WordWrap: boolPtr(false), WordWrapColumn: intPtr(100)}
	if err := SaveScoped(root, s); err != nil {
		t.Fatalf("SaveScoped: %v", err)
	}
	data, err := os.ReadFile(WorkspacePath(root))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `""`) {
		t.Errorf("no deletion marker expected in lsp: %s", data)
	}
	if strings.Contains(string(data), "null") {
		t.Errorf("no null marker expected in languageOverrides: %s", data)
	}
	var file struct {
		LSP               map[string]string        `json:"lsp"`
		LanguageOverrides map[string]*WrapOverride `json:"languageOverrides"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.LSP) != 1 || file.LSP["python"] != "pyright-new" {
		t.Errorf("lsp diff = %+v, want only changed python entry", file.LSP)
	}
	if len(file.LanguageOverrides) != 1 {
		t.Errorf("languageOverrides diff = %+v, want only changed markdown entry", file.LanguageOverrides)
	}
	md := file.LanguageOverrides["markdown"]
	if md == nil {
		t.Fatalf("markdown override missing: %s", data)
	}
	wantMD := WrapOverride{WordWrap: boolPtr(false), WordWrapColumn: intPtr(100)}
	if !reflect.DeepEqual(*md, wantMD) {
		t.Errorf("markdown diff = %+v, want %+v", *md, wantMD)
	}
	if _, ok := file.LanguageOverrides["go"]; ok {
		t.Errorf("unchanged go override must not be written: %s", data)
	}
	got := LoadScoped(root)
	if !reflect.DeepEqual(got, s) {
		t.Errorf("round trip mismatch:\n got  %+v\n want %+v", got, s)
	}
}

func TestSaveScopedRemoveAllOverrides(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{
  "lsp": {"go": "gopls-user", "python": "pyright-user"},
  "languageOverrides": {
    "markdown": {"wordWrap": true},
    "go": {"wordWrap": false}
  }
}`)
	root := t.TempDir()
	s := Load()
	s.LSP = map[string]string{}
	s.LanguageOverrides = map[string]WrapOverride{}
	if err := SaveScoped(root, s); err != nil {
		t.Fatalf("SaveScoped: %v", err)
	}
	got := LoadScoped(root)
	if got.LSP == nil || len(got.LSP) != 0 {
		t.Errorf("lsp = %#v, want empty non-nil map", got.LSP)
	}
	if got.LanguageOverrides == nil || len(got.LanguageOverrides) != 0 {
		t.Errorf("languageOverrides = %#v, want empty non-nil map", got.LanguageOverrides)
	}
	if !reflect.DeepEqual(got.LSP, s.LSP) {
		t.Errorf("lsp round trip = %#v, want %#v", got.LSP, s.LSP)
	}
	if !reflect.DeepEqual(got.LanguageOverrides, s.LanguageOverrides) {
		t.Errorf("languageOverrides round trip = %#v, want %#v", got.LanguageOverrides, s.LanguageOverrides)
	}
	if !reflect.DeepEqual(got, s) {
		t.Errorf("round trip mismatch:\n got  %+v\n want %+v", got, s)
	}

	// Nil maps also remove every base entry; LoadScoped returns empty non-nil
	// maps, so nil and empty maps are not reflect.DeepEqual.
	sNil := Load()
	sNil.LSP = nil
	sNil.LanguageOverrides = nil
	rootNil := t.TempDir()
	if err := SaveScoped(rootNil, sNil); err != nil {
		t.Fatalf("SaveScoped nil maps: %v", err)
	}
	gotNil := LoadScoped(rootNil)
	if len(gotNil.LSP) != 0 || len(gotNil.LanguageOverrides) != 0 {
		t.Errorf("nil maps did not clear entries: lsp=%+v langs=%+v", gotNil.LSP, gotNil.LanguageOverrides)
	}
	if !reflect.DeepEqual(gotNil.LSP, map[string]string{}) {
		t.Errorf("lsp = %#v, want empty map", gotNil.LSP)
	}
	if !reflect.DeepEqual(gotNil.LanguageOverrides, map[string]WrapOverride{}) {
		t.Errorf("languageOverrides = %#v, want empty map", gotNil.LanguageOverrides)
	}
}

func TestLoadWithStatusMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	got, status := LoadWithStatus()
	if !status.Missing || status.Corrupt || status.Backup != "" || status.Error != "" {
		t.Fatalf("status = %+v", status)
	}
	if !reflect.DeepEqual(got, Default()) {
		t.Errorf("settings = %+v, want defaults", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "settings.json.bak")); !os.IsNotExist(err) {
		t.Errorf("backup should not exist for a missing file, stat err = %v", err)
	}
}

func TestLoadWithStatusValidJSONC(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	writeUserSettings(t, dir, `{
  // comment
  "theme": "nord-ish",
  "tabSize": 2,
  "lsp": {"go": "gopls -x",},
}`)
	got, status := LoadWithStatus()
	if status.Missing || status.Corrupt || status.Backup != "" || status.Error != "" {
		t.Fatalf("status = %+v", status)
	}
	if got.Theme != "nord-ish" || got.TabSize != 2 || got.LSP["go"] != "gopls -x" {
		t.Errorf("loaded = %+v", got)
	}
	if got.ExplorerWidth != 28 || !got.ShowLineNumbers {
		t.Errorf("defaults not preserved: %+v", got)
	}
}

func TestLoadWithStatusCorruptBacksUpAndOverwrites(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	body := []byte("{\n  // keep me\n  \"theme\": \"nord\",\n  \"tabSize\": ,\n}")
	writeUserSettings(t, dir, string(body))
	backupPath := filepath.Join(dir, "settings.json.bak")
	if err := os.WriteFile(backupPath, []byte("older backup"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, status := LoadWithStatus()
	if !status.Corrupt || status.Missing {
		t.Fatalf("status = %+v, want Corrupt", status)
	}
	if status.Error == "" {
		t.Errorf("status.Error is empty, want parse error")
	}
	if status.Backup != backupPath {
		t.Errorf("status.Backup = %q, want %q", status.Backup, backupPath)
	}
	if !reflect.DeepEqual(got, Default()) {
		t.Errorf("settings = %+v, want defaults", got)
	}
	backupData, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if string(backupData) != string(body) {
		t.Errorf("backup = %q, want raw original %q", backupData, body)
	}
}

func TestLoadWithStatusCorruptTypeMismatch(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	body := `{"tabSize": "big"}`
	writeUserSettings(t, dir, body)
	got, status := LoadWithStatus()
	if !status.Corrupt || status.Error == "" {
		t.Fatalf("status = %+v, want Corrupt with error", status)
	}
	if status.Backup != filepath.Join(dir, "settings.json.bak") {
		t.Errorf("status.Backup = %q", status.Backup)
	}
	if !reflect.DeepEqual(got, Default()) {
		t.Errorf("settings = %+v, want defaults", got)
	}
	backupData, err := os.ReadFile(status.Backup)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if string(backupData) != body {
		t.Errorf("backup = %q, want %q", backupData, body)
	}
}
