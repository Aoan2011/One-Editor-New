package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestServersForLanguageOrderPrimaryAndLegacy(t *testing.T) {
	s := Default()
	s.LSP["go"] = "gopls"
	s.LSPServers = []LSPServerConfig{
		{ID: "lint", Command: "lint-lsp --stdio", Languages: []string{"Go"}, Order: 2},
		{ID: "rich", Command: "rich-lsp", Languages: []string{"go"}, Order: 1, Primary: true},
		{ID: "other", Command: "other-lsp", Languages: []string{"python"}},
	}
	got := s.ServersForLanguage("go")
	if len(got) != 3 {
		t.Fatalf("servers for go = %+v", got)
	}
	ids := []string{got[0].ID, got[1].ID, got[2].ID}
	want := []string{"rich", "go", "lint"}
	if !reflect.DeepEqual(ids, want) {
		t.Fatalf("order = %v, want %v", ids, want)
	}
	if !got[0].Primary || got[1].Primary || got[2].Primary {
		t.Fatalf("primary flags = %v %v %v", got[0].Primary, got[1].Primary, got[2].Primary)
	}
	if got[1].Command != "gopls" {
		t.Fatalf("legacy command = %q", got[1].Command)
	}
	py := s.ServersForLanguage("python")
	if len(py) != 2 || py[0].ID != "python" || !py[0].Primary || py[1].ID != "other" {
		t.Fatalf("python servers = %+v", py)
	}
}

func TestServersForLanguageNormalizeAndOverrideLegacy(t *testing.T) {
	s := Default()
	s.LSP["go"] = "gopls"
	s.LSPServers = []LSPServerConfig{
		{Command: "  extra  ", Languages: []string{" Go ", "go", ""}},
		{ID: "go", Command: "custom-gopls", Languages: []string{"go"}, Order: 0},
		{ID: "dup", Command: "dup", Languages: []string{"go"}},
		{ID: "dup", Command: "dropped-duplicate-id", Languages: []string{"go"}},
		{ID: "empty", Command: "   "},
	}
	got := s.ServersForLanguage("go")
	if len(got) != 3 {
		t.Fatalf("servers = %+v", got)
	}
	// Explicit id "go" overrides legacy lsp.go, and becomes primary because
	// no entry marks Primary.
	if got[0].ID != "go" || got[0].Command != "custom-gopls" || !got[0].Primary {
		t.Fatalf("primary = %+v", got[0])
	}
	if got[1].ID != "go-2" || got[1].Command != "extra" || len(got[1].Languages) != 1 || got[1].Languages[0] != "go" {
		t.Fatalf("normalized second = %+v", got[1])
	}
	for _, srv := range got {
		if srv.Command == "gopls" {
			t.Fatalf("legacy should have been overridden: %+v", got)
		}
	}
	if grace := s.LSPGracePeriod(); grace != DefaultLSPProviderGracePeriod {
		t.Fatalf("default grace = %d", grace)
	}
	s.LSPProviderGracePeriod = 999999
	if grace := s.LSPGracePeriod(); grace != MaxLSPProviderGracePeriod {
		t.Fatalf("clamped grace = %d", grace)
	}
	s.LSPProviderGracePeriod = -5
	if grace := s.LSPGracePeriod(); grace != 0 {
		t.Fatalf("negative grace = %d", grace)
	}
}

func TestWorkspaceOverlayAndSaveLSPServers(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	root := t.TempDir()

	base := Default()
	s := base
	s.LSP = cloneStringMap(base.LSP)
	s.LSP["go"] = "gopls -remote=auto"
	s.LSPProviderGracePeriod = 120
	s.LSPServers = []LSPServerConfig{
		{ID: "go-extra", Command: "extra-lsp --stdio", Languages: []string{"go"}, Order: 5, Env: []string{"A=1"}},
	}
	if err := SaveScoped(root, s); err != nil {
		t.Fatalf("SaveScoped: %v", err)
	}
	data, err := os.ReadFile(WorkspacePath(root))
	if err != nil {
		t.Fatalf("read overlay: %v", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("overlay JSON: %v\n%s", err, data)
	}
	if _, ok := raw["lspServers"]; !ok {
		t.Fatalf("overlay missing lspServers: %s", data)
	}
	if _, ok := raw["lspProviderGracePeriod"]; !ok {
		t.Fatalf("overlay missing lspProviderGracePeriod: %s", data)
	}
	got, status := LoadScopedStatus(root)
	if status.Corrupt || status.Error != "" {
		t.Fatalf("LoadScopedStatus = %+v", status)
	}
	if !reflect.DeepEqual(got, s) {
		t.Fatalf("round trip mismatch:\n got  %+v\n want %+v", got, s)
	}

	// Clearing servers in the workspace writes an explicit empty list, and
	// overlay replacement does not mutate the base settings slice.
	w := s
	w.LSPServers = []LSPServerConfig{}
	if err := SaveScoped(root, w); err != nil {
		t.Fatalf("SaveScoped clear: %v", err)
	}
	var raw2 map[string][]json.RawMessage
	_ = raw2
	got2, _ := LoadScopedStatus(root)
	if got2.LSPServers == nil || len(got2.LSPServers) != 0 {
		t.Fatalf("cleared servers = %#v", got2.LSPServers)
	}
	if len(s.LSPServers) != 1 {
		t.Fatalf("base servers mutated: %+v", s.LSPServers)
	}
	if err := os.Remove(filepath.Join(dir, "settings.json")); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestLSPHoverSettingsDefaultsClampAndOverlay(t *testing.T) {
	s := Default()
	if !s.LSPHoverOn() || s.LSPHoverDelayMs() != DefaultLSPHoverDelay {
		t.Fatalf("defaults hover=%v delay=%d", s.LSPHoverOn(), s.LSPHoverDelayMs())
	}
	off := false
	s.LSPHover = &off
	s.LSPHoverDelay = -10
	s.normalize()
	if s.LSPHoverOn() || s.LSPHoverDelayMs() != 0 {
		t.Fatalf("negative delay/hover off = %v %d", s.LSPHoverOn(), s.LSPHoverDelayMs())
	}
	s.LSPHoverDelay = MaxLSPHoverDelay + 100
	s.normalize()
	if s.LSPHoverDelayMs() != MaxLSPHoverDelay {
		t.Fatalf("clamped hover delay = %d", s.LSPHoverDelayMs())
	}

	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	root := t.TempDir()
	base := Default()
	w := base
	w.LSPHover = &off
	w.LSPHoverDelay = 750
	if err := SaveScoped(root, w); err != nil {
		t.Fatalf("SaveScoped: %v", err)
	}
	data, err := os.ReadFile(WorkspacePath(root))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("overlay JSON: %v\n%s", err, data)
	}
	if _, ok := raw["lspHover"]; !ok {
		t.Fatalf("overlay missing lspHover: %s", data)
	}
	if _, ok := raw["lspHoverDelay"]; !ok {
		t.Fatalf("overlay missing lspHoverDelay: %s", data)
	}
	got, status := LoadScopedStatus(root)
	if status.Corrupt || status.Error != "" {
		t.Fatalf("LoadScopedStatus = %+v", status)
	}
	if got.LSPHoverOn() || got.LSPHoverDelayMs() != 750 {
		t.Fatalf("round trip hover off=%v delay=%d", got.LSPHoverOn(), got.LSPHoverDelayMs())
	}
	if base.LSPHoverOn() != true || base.LSPHoverDelayMs() != DefaultLSPHoverDelay {
		t.Fatalf("base defaults mutated: %+v", base)
	}
	_ = os.Remove(filepath.Join(dir, "settings.json"))
}
