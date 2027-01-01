package config

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestSchemaCoversEverySettingsJSONField(t *testing.T) {
	excluded := map[string]bool{
		"lsp":                    true, // structured map, edited through its own UI
		"lspServers":             true, // structured language-server list
		"lspProviderGracePeriod": true,
		"lspHover":               true,
		"lspHoverDelay":          true,
		"lspEnabled":             true,
		"lspSaveOnRename":        true,
		"lspCodeActionsOnSave":   true,
		"formatOnSave":           true,
		"formatters":             true,
		"inlayHints":             true,
		"inlayHintsByLanguage":   true,
		"languageOverrides":      true, // structured per-language map
		"terminal":               true, // structured terminal settings block
		"keyboard":               true, // structured keyboard settings block
		"panel":                  true, // structured panel settings block
		"links":                  true, // structured links settings block
		"applications":           true, // structured applications list
		"editor":                 true, // structured editor diff/git/merge block
		"explorer":               true, // structured explorer block
		"git":                    true, // structured git block
		"scm":                    true, // structured source-control provider block
		"autocomplete":           true, // structured autocomplete settings block
		"markdown":               true, // structured markdown preview settings block
		"debug":                  true, // structured debug adapter registry
	}
	// Schema keys that edit fields inside structured blocks rather than
	// top-level Settings fields.
	nestedKeys := map[string]bool{
		"diffMode": true, "diffContext": true, "diffWordWrap": true, "diffHighContrast": true,
		"diffSigns": true, "diffSignsColor": true, "diffGutterHighlight": true,
		"diffColorGutterNumbers": true, "diffScrollbarGitMarks": true, "diffEmphasizeCollapsedRows": true,
		"gitGutter": true, "scrollbarGitMarks": true, "mergeConflictView": true,
		"mergeToolbarPosition": true, "gitFileView": true, "gitPollInterval": true,
		"explorerGitStatusColors": true, "explorerDimStagedGitColors": true,
		"markdownRememberViewState": true, "markdownWrapWidth": true,
	}
	typ := reflect.TypeOf(Settings{})
	want := make(map[string]bool)
	for i := 0; i < typ.NumField(); i++ {
		tag := typ.Field(i).Tag.Get("json")
		key := strings.Split(tag, ",")[0]
		if key == "" || key == "-" {
			t.Fatalf("field %s has no json key", typ.Field(i).Name)
		}
		if excluded[key] {
			continue
		}
		if want[key] {
			t.Fatalf("duplicate json key %q on Settings", key)
		}
		want[key] = true
	}

	entries := Schema()
	got := make(map[string]bool)
	for _, e := range entries {
		if e.Key == "" {
			t.Errorf("schema entry with empty key: %+v", e)
		}
		if got[e.Key] {
			t.Errorf("duplicate schema key %q", e.Key)
		}
		got[e.Key] = true
		if excluded[e.Key] {
			t.Errorf("schema should not include structural key %q", e.Key)
		}
	}
	for key := range want {
		if !got[key] {
			t.Errorf("Settings json key %q missing from Schema", key)
		}
	}
	for key := range got {
		if !want[key] && !nestedKeys[key] {
			t.Errorf("Schema key %q has no matching Settings json field", key)
		}
	}

	// The keys called out by the settings editor contract must all resolve.
	required := []string{
		"theme", "keymapPreset", "tabSize", "useTabs", "showExplorer",
		"explorerWidth", "wordWrap", "wordWrapColumn", "wordWrapBreak",
		"markdownRememberViewState", "markdownWrapWidth",
		"autoIndent", "autoDedent", "autoClose", "bracketPairColorization",
		"fullLineSelection", "restoreTabs", "showMenuBar", "showPanel",
		"autoReload", "autoReloadMaxMB", "largeFileHighlightMB",
		"largeFileReadOnlyMB", "showLineNumbers", "showIndentGuides",
		"showTrailingNewline", "gutterStyle", "syntaxHighlight", "linksNative", "tabBarStyle", "highlightActiveSplit",
		"diffMode", "diffContext", "diffWordWrap", "diffHighContrast", "diffSigns", "diffSignsColor",
		"diffGutterHighlight", "diffColorGutterNumbers", "diffScrollbarGitMarks", "diffEmphasizeCollapsedRows",
		"gitGutter", "scrollbarGitMarks", "mergeConflictView", "mergeToolbarPosition",
		"gitFileView", "gitPollInterval", "explorerGitStatusColors", "explorerDimStagedGitColors",
	}
	if len(entries) != len(required) {
		t.Errorf("Schema length = %d, want %d", len(entries), len(required))
	}
	for _, key := range required {
		e, ok := FindSchema(key)
		if !ok {
			t.Errorf("FindSchema(%q) not found", key)
			continue
		}
		if e.Key != key {
			t.Errorf("FindSchema(%q).Key = %q", key, e.Key)
		}
	}
}

func TestSchemaStableAndReturnsFreshCopies(t *testing.T) {
	a := Schema()
	b := Schema()
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("Schema is not deterministic")
	}
	keysA := make([]string, len(a))
	keysB := make([]string, len(b))
	for i := range a {
		keysA[i] = a[i].Key
		keysB[i] = b[i].Key
		if a[i].Kind == KindEnum && len(a[i].Enum) == 0 {
			t.Errorf("%s is KindEnum without Enum values", a[i].Key)
		}
	}
	if !reflect.DeepEqual(keysA, keysB) {
		t.Errorf("key order differs between calls: %v vs %v", keysA, keysB)
	}

	// Mutating a returned schema must not leak into later calls.
	a[0].Key = "mutated"
	a[0].Title = "mutated"
	for i := range a {
		if len(a[i].Enum) > 0 {
			a[i].Enum[0] = "mutated"
		}
	}
	c := Schema()
	if !reflect.DeepEqual(c, b) {
		t.Errorf("mutating Schema() result changed subsequent Schema() output")
	}

	e, ok := FindSchema("wordWrapBreak")
	if !ok {
		t.Fatal("FindSchema(wordWrapBreak) not found")
	}
	if len(e.Enum) == 0 || e.Enum[0] != "word" {
		t.Fatalf("wordWrapBreak enum = %v, want word first", e.Enum)
	}
	e.Enum[0] = "mutated"
	again, _ := FindSchema("wordWrapBreak")
	if again.Enum[0] != "word" {
		t.Errorf("mutating FindSchema result changed stored schema: %v", again.Enum)
	}
}

func TestSchemaEntriesWellFormed(t *testing.T) {
	sections := map[string]bool{
		"editor":     true,
		"appearance": true,
		"files":      true,
		"keymap":     true,
		"general":    true,
	}
	kindNames := map[SettingKind]string{
		KindBool:   "KindBool",
		KindInt:    "KindInt",
		KindEnum:   "KindEnum",
		KindString: "KindString",
	}
	def := Default()
	for _, e := range Schema() {
		if e.Key == "" {
			t.Errorf("entry with empty key: %+v", e)
		}
		if !sections[e.Section] {
			t.Errorf("%s: unknown section %q", e.Key, e.Section)
		}
		if e.Title == "" {
			t.Errorf("%s: missing Title", e.Key)
		}
		if e.Description == "" {
			t.Errorf("%s: missing Description", e.Key)
		}
		if _, ok := kindNames[e.Kind]; !ok {
			t.Errorf("%s: unknown kind %d", e.Key, e.Kind)
		}
		if e.Default == "" {
			t.Errorf("%s: empty Default", e.Key)
		}

		display, ok := GetSetting(def, e.Key)
		if !ok {
			t.Errorf("%s: GetSetting(Default()) returned ok=false", e.Key)
			continue
		}
		if display != e.Default {
			t.Errorf("%s: GetSetting(Default()) = %q, schema Default = %q", e.Key, display, e.Default)
		}

		switch e.Kind {
		case KindBool:
			if e.Default != "On" && e.Default != "Off" {
				t.Errorf("%s: bool default = %q, want On/Off", e.Key, e.Default)
			}
			if len(e.Enum) != 0 {
				t.Errorf("%s: bool entry has Enum %v", e.Key, e.Enum)
			}
		case KindInt:
			if _, err := strconv.Atoi(e.Default); err != nil {
				t.Errorf("%s: int default %q is not an integer", e.Key, e.Default)
			}
			if _, err := strconv.Atoi(display); err != nil {
				t.Errorf("%s: GetSetting display %q is not an integer", e.Key, display)
			}
			if e.Min < 0 || e.Max < 0 {
				t.Errorf("%s: negative bounds Min=%d Max=%d", e.Key, e.Min, e.Max)
			}
			if e.Max != 0 && e.Max < e.Min {
				t.Errorf("%s: Max=%d < Min=%d", e.Key, e.Max, e.Min)
			}
		case KindEnum:
			if len(e.Enum) < 2 {
				t.Errorf("%s: enum needs at least two values, got %v", e.Key, e.Enum)
			}
			found := false
			for _, v := range e.Enum {
				if v == e.Default {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s: enum default %q not in Enum %v", e.Key, e.Default, e.Enum)
			}
			inEnum := false
			for _, v := range e.Enum {
				if v == display {
					inEnum = true
					break
				}
			}
			if !inEnum {
				t.Errorf("%s: GetSetting(Default()) = %q not in Enum %v", e.Key, display, e.Enum)
			}
		case KindString:
			if len(e.Enum) != 0 {
				t.Errorf("%s: string entry has Enum %v", e.Key, e.Enum)
			}
		}
	}
}

func TestSchemaRequiredEnums(t *testing.T) {
	wantEnums := map[string][]string{
		"keymapPreset":  {"vscode", "ttt"},
		"wordWrapBreak": {"word", "character"},
		"tabBarStyle":   {"extended", "hidden", "auto-hide"},
	}
	for key, want := range wantEnums {
		e, ok := FindSchema(key)
		if !ok {
			t.Fatalf("FindSchema(%q) not found", key)
		}
		if e.Kind != KindEnum {
			t.Errorf("%s: Kind = %d, want KindEnum", key, e.Kind)
		}
		if !reflect.DeepEqual(e.Enum, want) {
			t.Errorf("%s: Enum = %v, want %v", key, e.Enum, want)
		}
	}
}

func TestGetSettingValues(t *testing.T) {
	s := Default()
	s.Theme = "nord"
	s.TabSize = 2
	s.UseTabs = true
	s.ShowExplorer = false
	s.ExplorerWidth = 44
	s.KeymapPreset = "ttt"
	s.WordWrap = true
	s.WordWrapColumn = 72
	s.WordWrapBreak = "character"
	s.AutoIndent = boolPtr(false)
	s.AutoDedent = boolPtr(true)
	s.AutoClose = boolPtr(false)
	s.BracketPairColorization = true
	s.FullLineSelection = true
	s.RestoreTabs = true
	s.ShowMenuBar = boolPtr(true)
	s.ShowPanel = true
	s.AutoReload = boolPtr(false)
	s.AutoReloadMaxMB = 128
	s.LargeFileHighlightMB = 5
	s.LargeFileReadOnlyMB = 20
	s.ShowLineNumbers = false
	s.ShowIndentGuides = false
	s.ShowTrailingNewline = true
	s.GutterStyle = "extended"
	s.SyntaxHighlight = boolPtr(false)
	s.LinksNative = boolPtr(true)
	s.TabBarStyle = "auto-hide"
	s.HighlightSplit = boolPtr(false)
	s.Editor.DiffMode = "unified"
	s.Editor.DiffContext = "full"
	s.Editor.DiffWordWrap = true
	s.Editor.DiffHighContrast = true
	s.Editor.DiffSigns = true
	s.Editor.DiffSignsColor = boolPtr(false)
	s.Editor.DiffGutterHighlight = boolPtr(false)
	s.Editor.DiffColorGutterNumbers = true
	s.Editor.DiffScrollbarGitMarks = true
	s.Editor.DiffEmphasizeCollapsedRows = true
	s.Editor.GitGutter = boolPtr(false)
	s.Editor.ScrollbarGitMarks = boolPtr(false)
	s.Editor.MergeConflictView = "three-column"
	s.Editor.MergeToolbarPosition = "bottom-left"
	s.Git.FileView = "tree"
	s.Git.PollInterval = 9
	s.Explorer.GitStatusColors = boolPtr(false)
	s.Explorer.DimStagedGitColors = true

	want := map[string]string{
		"theme":                      "nord",
		"tabSize":                    "2",
		"useTabs":                    "On",
		"showExplorer":               "Off",
		"explorerWidth":              "44",
		"keymapPreset":               "ttt",
		"wordWrap":                   "On",
		"wordWrapColumn":             "72",
		"wordWrapBreak":              "character",
		"autoIndent":                 "Off",
		"autoDedent":                 "On",
		"autoClose":                  "Off",
		"bracketPairColorization":    "On",
		"fullLineSelection":          "On",
		"restoreTabs":                "On",
		"showMenuBar":                "On",
		"showPanel":                  "On",
		"autoReload":                 "Off",
		"autoReloadMaxMB":            "128",
		"largeFileHighlightMB":       "5",
		"largeFileReadOnlyMB":        "20",
		"showLineNumbers":            "Off",
		"showIndentGuides":           "Off",
		"showTrailingNewline":        "On",
		"gutterStyle":                "extended",
		"syntaxHighlight":            "Off",
		"linksNative":                "On",
		"tabBarStyle":                "auto-hide",
		"highlightActiveSplit":       "Off",
		"diffMode":                   "unified",
		"diffContext":                "full",
		"diffWordWrap":               "On",
		"diffHighContrast":           "On",
		"diffSigns":                  "On",
		"diffSignsColor":             "Off",
		"diffGutterHighlight":        "Off",
		"diffColorGutterNumbers":     "On",
		"diffScrollbarGitMarks":      "On",
		"diffEmphasizeCollapsedRows": "On",
		"gitGutter":                  "Off",
		"scrollbarGitMarks":          "Off",
		"mergeConflictView":          "three-column",
		"mergeToolbarPosition":       "bottom-left",
		"gitFileView":                "tree",
		"gitPollInterval":            "9",
		"explorerGitStatusColors":    "Off",
		"explorerDimStagedGitColors": "On",
		"markdownRememberViewState":  "On",
		"markdownWrapWidth":          "0",
	}
	for _, e := range Schema() {
		expected, ok := want[e.Key]
		if !ok {
			t.Errorf("test has no expected value for schema key %q", e.Key)
			continue
		}
		got, ok := GetSetting(s, e.Key)
		if !ok {
			t.Errorf("GetSetting(%q) ok=false", e.Key)
			continue
		}
		if got != expected {
			t.Errorf("GetSetting(%q) = %q, want %q", e.Key, got, expected)
		}
	}

	// Pointer bools: nil means the documented default, explicit values win.
	ptrCases := []struct {
		key  string
		mod  func(*Settings)
		want string
	}{
		{"autoIndent", func(x *Settings) { x.AutoIndent = boolPtr(true) }, "On"},
		{"autoIndent", func(x *Settings) { x.AutoIndent = nil }, "On"},
		{"autoDedent", func(x *Settings) { x.AutoDedent = boolPtr(false) }, "Off"},
		{"autoClose", func(x *Settings) { x.AutoClose = boolPtr(true) }, "On"},
		{"showMenuBar", func(x *Settings) { x.ShowMenuBar = boolPtr(false) }, "Off"},
		{"showMenuBar", func(x *Settings) { x.ShowMenuBar = nil }, "Off"},
		{"autoReload", func(x *Settings) { x.AutoReload = boolPtr(true) }, "On"},
		{"autoReload", func(x *Settings) { x.AutoReload = nil }, "On"},
		{"highlightActiveSplit", func(x *Settings) { x.HighlightSplit = boolPtr(true) }, "On"},
		{"highlightActiveSplit", func(x *Settings) { x.HighlightSplit = nil }, "On"},
	}
	for _, tc := range ptrCases {
		x := Default()
		tc.mod(&x)
		got, ok := GetSetting(x, tc.key)
		if !ok || got != tc.want {
			t.Errorf("GetSetting(%q) = %q, %v; want %q, true", tc.key, got, ok, tc.want)
		}
	}
}

func TestGetSettingUnknownKeys(t *testing.T) {
	s := Default()
	for _, key := range []string{"", "nope", "lsp", "languageOverrides", "highlightSplit", "Theme"} {
		if got, ok := GetSetting(s, key); ok || got != "" {
			t.Errorf("GetSetting(%q) = %q, %v; want \"\", false", key, got, ok)
		}
		if _, ok := FindSchema(key); ok {
			t.Errorf("FindSchema(%q) ok=true, want false", key)
		}
	}
}
