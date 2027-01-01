package langtools

import (
	"strings"
	"testing"
)

func TestCatalogValidateAndCoverage(t *testing.T) {
	if err := Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	servers := Servers()
	if len(servers) < 23 {
		t.Fatalf("catalog has %d servers, want >= 23", len(servers))
	}
	extSeen := map[string]string{}
	rootMarkers := 0
	withInit, withSettings, withInlay, withOverrides := 0, 0, 0, 0
	for _, s := range servers {
		if len(s.RootMarkers) == 0 {
			t.Errorf("%s has no rootMarkers", s.ID)
		}
		rootMarkers += len(s.RootMarkers)
		if len(s.InitializationOptions) > 0 {
			withInit++
		}
		if len(s.Settings) > 0 {
			withSettings++
		}
		if s.InlayHints != nil {
			withInlay++
		}
		if len(s.Overrides) > 0 {
			withOverrides++
		}
		for _, lang := range s.Languages {
			for _, ext := range lang.Extensions {
				if !strings.HasPrefix(ext, ".") {
					t.Errorf("%s extension %q missing dot", s.ID, ext)
				}
				if prev, ok := extSeen[ext]; !ok {
					extSeen[ext] = lang.ID
				} else if prev != lang.ID {
					// Multiple servers may map the same language id (fine);
					// different language ids on one extension are suspicious.
					if s.ID != "typescript-language-server" {
						t.Logf("extension %s mapped by both %s and %s/%s", ext, prev, s.ID, lang.ID)
					}
				}
			}
		}
		if s.Executable() == "" {
			t.Errorf("%s executable empty", s.ID)
		}
		if !strings.HasPrefix(s.InstallURL, "https://") {
			t.Errorf("%s install URL = %q", s.ID, s.InstallURL)
		}
	}
	if rootMarkers < len(servers) {
		t.Errorf("root markers total %d", rootMarkers)
	}
	if withInit < 5 || withSettings < 20 || withInlay < 5 || withOverrides < 1 {
		t.Fatalf("catalog metadata too sparse: init=%d settings=%d inlay=%d overrides=%d", withInit, withSettings, withInlay, withOverrides)
	}
	// Spot check representative extension mappings.
	for ext, want := range map[string]string{
		".go": "go", ".ts": "typescript", ".tsx": "tsx", ".py": "python", ".rs": "rust",
		".cpp": "cpp", ".java": "java", ".cs": "csharp", ".lua": "lua", ".rb": "ruby",
		".php": "php", ".sh": "shell", ".yaml": "yaml", ".json": "json", ".css": "css",
		".html": "html", ".md": "markdown", ".tex": "latex", ".tf": "terraform",
		".sql": "sql", ".ex": "elixir", ".zig": "zig", ".dart": "dart", ".vue": "vue",
		".svelte": "svelte", ".astro": "astro", ".kt": "kotlin", ".swift": "swift",
	} {
		if got := extSeen[ext]; got != want {
			t.Errorf("extension %s -> %q, want %q", ext, got, want)
		}
	}
}

func TestCatalogConversionAndLookups(t *testing.T) {
	ts, ok := Find("typescript-language-server")
	if !ok {
		t.Fatal("typescript-language-server missing")
	}
	cfg := ts.ToConfig()
	if cfg.ID != ts.ID || cfg.Command != ts.Command || len(cfg.Languages) != 4 {
		t.Fatalf("ToConfig = %+v", cfg)
	}
	if len(cfg.RootMarkers) == 0 || cfg.Settings == nil || cfg.InitializationOptions == nil {
		t.Fatalf("converted config missing metadata: %+v", cfg)
	}
	if cfg.InlayHints == nil || !*cfg.InlayHints {
		t.Fatalf("converted inlayHints = %v", cfg.InlayHints)
	}
	base := ts.InitializationOptionsFor("typescript")
	override := ts.InitializationOptionsFor("tsx")
	if base["hostInfo"] != "one-editor-new" || override["hostInfo"] != "one-editor-new" {
		t.Fatalf("merged init options = %v / %v", base, override)
	}
	if _, ok := override["typescript"]; !ok {
		t.Fatalf("tsx override missing typescript settings: %v", override)
	}
	// Mutating a returned map must not affect the catalog.
	cfg.Settings["typescript"] = "mutated"
	again, _ := Find(ts.ID)
	if got, ok := again.Settings["typescript"].(map[string]any); !ok || got == nil {
		t.Fatalf("catalog settings mutated: %#v", again.Settings["typescript"])
	}
	if s, ok := LookupCommand("/usr/local/bin/gopls"); !ok || s.ID != "gopls" {
		t.Fatalf("LookupCommand(gopls) = %+v %v", s, ok)
	}
	if got := InstallURLForCommand("pyright-langserver"); !strings.Contains(got, "pyright") {
		t.Fatalf("InstallURLForCommand(pyright) = %q", got)
	}
	if hint := InstallHintForCommand("gopls"); !strings.Contains(hint, "go install") {
		t.Fatalf("InstallHintForCommand(gopls) = %q", hint)
	}
	if len(Formatters()) < 5 || len(DebugAdapters()) < 5 {
		t.Fatalf("tool catalog too small: formatters=%d debug=%d", len(Formatters()), len(DebugAdapters()))
	}
	for _, d := range DebugAdapters() {
		if d.AdapterType == "" || len(d.Debug.Configurations) == 0 || len(d.Debug.Markers) == 0 {
			t.Errorf("debug adapter %s missing metadata: type=%q markers=%v configs=%d", d.ID, d.AdapterType, d.Debug.Markers, len(d.Debug.Configurations))
		}
		c := d.ToDebugConfig()
		if len(c.Command) == 0 || len(c.Languages) == 0 || c.Transport == "" {
			t.Errorf("debug adapter %s ToDebugConfig incomplete: %+v", d.ID, c)
		}
	}
}
