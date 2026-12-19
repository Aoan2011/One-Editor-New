package plugin

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const validManifestJSON = `{
  "id": "fixture-hello",
  "name": "Fixture Hello",
  "version": "0.1.0",
  "apiVersion": 1,
  "engines": { "oen": ">=0.2.0" },
  "description": "A fixture plugin",
  "author": "Test",
  "categories": ["ui"],
  "main": "main.lua",
  "activationEvents": ["onCommand:fixture-hello.hello"],
  "contributes": {
    "commands": [{ "id": "fixture-hello.hello", "title": "Hello", "category": "Fixture" }],
    "views": [{ "id": "fixture-hello.view", "title": "Hello", "location": "sidebar" }],
    "statusBarItems": [{ "id": "fixture-hello.status", "text": "Hi", "alignment": "left", "command": "fixture-hello.hello" }],
    "themes": [{ "name": "fixture-dark", "label": "Fixture Dark", "type": "dark", "path": "themes/fixture-dark.json" }],
    "locales": [{ "locale": "zh-CN", "name": "简体中文", "path": "locales/zh-CN.json" }],
    "configuration": { "title": "Fixture", "properties": { "fixture.greeting": { "type": "string", "default": "hi" } } }
  },
  "permissions": {
    "workspace.read": ["src"],
    "editor.read": true,
    "storage": true
  }
}`

func TestParseManifestDefaultsAndWarnings(t *testing.T) {
	m, warnings, err := ParseManifest([]byte(`{
      "id": "fixture-theme",
      "version": "1.2.3",
      "themes": [],
      "contributes": { "themes": [{ "name": "midnight", "path": "themes/midnight.json" }], "languages": [] },
      "futureField": { "x": 1 }
    }`))
	if err != nil {
		t.Fatal(err)
	}
	if m.APIVersion != 1 {
		t.Errorf("apiVersion default = %d, want 1", m.APIVersion)
	}
	wantWarnings := []string{
		`unknown field "futureField"`,
		`unknown field "themes"`,
		"unsupported contribution point contributes.languages",
	}
	if !reflect.DeepEqual(warnings, wantWarnings) {
		t.Errorf("warnings = %#v, want %#v", warnings, wantWarnings)
	}
	if got := Validate(m, "fixture-theme", APIVersion, HostVersion); len(got) != 0 {
		t.Errorf("unexpected problems: %v", got)
	}
}

func TestParseManifestRejectsMalformedJSON(t *testing.T) {
	for _, data := range []string{`{`, `[]`, `"x"`, `{ "permissions": [] }`, `{ "permissions": { "editor.read": ["x"] } }`, `{ "contributes": { "commands": {} } }`} {
		if _, _, err := ParseManifest([]byte(data)); err == nil {
			t.Errorf("ParseManifest(%s) succeeded, want error", data)
		}
	}
}

func TestParseAndValidateValidManifest(t *testing.T) {
	m, warnings, err := ParseManifest([]byte(validManifestJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if problems := Validate(m, "fixture-hello", APIVersion, HostVersion); len(problems) != 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	if !m.Permissions.Has("workspace.read") || m.Permissions.Values["workspace.read"].All {
		t.Errorf("workspace.read = %+v", m.Permissions.Values["workspace.read"])
	}
	if !m.Permissions.Values["editor.read"].All {
		t.Errorf("editor.read = %+v", m.Permissions.Values["editor.read"])
	}
	if len(m.Contributes.Commands) != 1 || m.Contributes.Commands[0].Category != "Fixture" {
		t.Errorf("commands = %+v", m.Contributes.Commands)
	}
	if m.Contributes.Configuration == nil || len(m.Contributes.Configuration.Properties) != 1 {
		t.Errorf("configuration = %+v", m.Contributes.Configuration)
	}
}

func TestValidateReportsProblems(t *testing.T) {
	base := func(mutate func(m *Manifest)) *Manifest {
		m := &Manifest{
			ID:         "fixture-ok",
			Name:       "OK",
			Version:    "1.0.0",
			APIVersion: 1,
			Main:       "main.lua",
		}
		mutate(m)
		return m
	}
	cases := []struct {
		name     string
		manifest *Manifest
		dir      string
		want     string
	}{
		{"nil", nil, "", "manifest is nil"},
		{"missing id", base(func(m *Manifest) { m.ID = "" }), "", "id is required"},
		{"bad id", base(func(m *Manifest) { m.ID = "Bad_ID" }), "", "kebab-case"},
		{"dir mismatch", base(func(m *Manifest) {}), "other-dir", "must match the plugin directory"},
		{"bad version", base(func(m *Manifest) { m.Version = "1.0" }), "", "not valid semver"},
		{"missing version", base(func(m *Manifest) { m.Version = "" }), "", "version is required"},
		{"api too new", base(func(m *Manifest) { m.APIVersion = 2 }), "", "host supports up to v1"},
		{"engine too new", base(func(m *Manifest) { m.Engines.OEN = ">=9.0.0" }), "", `requires oen ">=9.0.0"`},
		{"engine invalid", base(func(m *Manifest) { m.Engines.OEN = ">=" }), "", "engines.oen"},
		{"main escape", base(func(m *Manifest) { m.Main = "../evil.lua" }), "", "must be a relative path"},
		{"bad event", base(func(m *Manifest) { m.ActivationEvents = []string{"onMoon"} }), "", "unknown activation event"},
		{"duplicate event", base(func(m *Manifest) { m.ActivationEvents = []string{"onStartup", "onStartup"} }), "", "duplicate activation event"},
		{"command title", base(func(m *Manifest) {
			m.Contributes.Commands = []CommandContribution{{ID: "fixture-ok.cmd", Title: ""}}
		}), "", "title is required"},
		{"duplicate ids", base(func(m *Manifest) {
			m.Contributes.Commands = []CommandContribution{{ID: "fixture-ok.cmd", Title: "A"}}
			m.Contributes.Views = []ViewContribution{{ID: "fixture-ok.cmd", Title: "B"}}
		}), "", "already used by"},
		{"view location", base(func(m *Manifest) {
			m.Contributes.Views = []ViewContribution{{ID: "fixture-ok.view", Title: "V", Location: "drawer"}}
		}), "", "location"},
		{"status text", base(func(m *Manifest) {
			m.Contributes.StatusBarItems = []StatusBarItem{{ID: "fixture-ok.status", Text: " "}}
		}), "", "text is required"},
		{"theme path", base(func(m *Manifest) {
			m.Contributes.Themes = []ThemeContribution{{Name: "t", Path: "/abs.json"}}
		}), "", "must be a relative path"},
		{"theme type", base(func(m *Manifest) {
			m.Contributes.Themes = []ThemeContribution{{Name: "t", Path: "t.json", Type: "sepia"}}
		}), "", "must be dark, light or hc"},
		{"locale tag", base(func(m *Manifest) {
			m.Contributes.Locales = []LocaleContribution{{Locale: "!!", Path: "l.json"}}
		}), "", "not a valid language tag"},
		{"empty configuration", base(func(m *Manifest) {
			m.Contributes.Configuration = &ConfigurationContribution{Properties: map[string]json.RawMessage{}}
		}), "", "must not be empty"},
		{"unknown permission", &Manifest{ID: "fixture-ok", Version: "1.0.0", Permissions: Permissions{Unknown: []string{"root.everything"}}}, "", `unknown permission "root.everything"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			problems := Validate(tc.manifest, tc.dir, APIVersion, HostVersion)
			joined := strings.Join(problems, "; ")
			if !strings.Contains(joined, tc.want) {
				t.Errorf("problems = %v, want substring %q", problems, tc.want)
			}
		})
	}
}

func TestEngineCompatible(t *testing.T) {
	cases := []struct {
		host, constraint string
		want             bool
		err              bool
	}{
		{"0.2.0", ">=0.2.0", true, false},
		{"0.1.9", ">=0.2.0", false, false},
		{"0.3.1", ">=0.2.0, <1.0.0", true, false},
		{"1.0.0", ">=0.2.0, <1.0.0", false, false},
		{"0.2.5", "^0.2.0", true, false},
		{"0.3.0", "^0.2.0", false, false},
		{"1.9.0", "^1.2.0", true, false},
		{"2.0.0", "^1.2.0", false, false},
		{"1.2.3", "=1.2.3", true, false},
		{"1.2.3", "1.2.3", true, false},
		{"1.2.4", "<1.2.4", false, false},
		{"0.2.0", ">=abc", false, true},
		{"0.2.0", "", false, true},
		{"nope", ">=0.2.0", false, true},
	}
	for _, tc := range cases {
		got, err := engineCompatible(tc.host, tc.constraint)
		if (err != nil) != tc.err || got != tc.want {
			t.Errorf("engineCompatible(%q, %q) = %v, %v; want %v, err=%v", tc.host, tc.constraint, got, err, tc.want, tc.err)
		}
	}
}

func TestPermissionsParseAndSubset(t *testing.T) {
	var p Permissions
	if err := json.Unmarshal([]byte(`{
      "workspace.read": ["src", "docs/", "src", ""],
      "workspace.write": true,
      "process.exec": [],
      "editor.read": false,
      "storage": true,
      "mystery.cap": true
    }`), &p); err != nil {
		t.Fatal(err)
	}
	if got := p.Required(); !reflect.DeepEqual(got, []string{"storage", "workspace.read", "workspace.write"}) {
		t.Fatalf("required = %v", got)
	}
	if p.Has("process.exec") || p.Has("editor.read") {
		t.Error("empty list and false must not request a permission")
	}
	if !reflect.DeepEqual(p.Unknown, []string{"mystery.cap"}) {
		t.Errorf("unknown = %v", p.Unknown)
	}
	if got := p.Values["workspace.read"].List; !reflect.DeepEqual(got, []string{"src", "docs/"}) {
		t.Errorf("workspace.read list = %v", got)
	}

	// Round trip through JSON.
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var back Permissions
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if !p.GrantedBy(back) || !back.GrantedBy(p) {
		t.Errorf("round trip changed permissions: %s", data)
	}

	cases := []struct {
		name    string
		request Permissions
		granted Permissions
		want    bool
	}{
		{
			"empty request",
			Permissions{},
			Permissions{},
			true,
		},
		{
			"exact list subset",
			Permissions{Values: map[string]PermissionValue{"workspace.read": {Set: true, List: []string{"src"}}}},
			Permissions{Values: map[string]PermissionValue{"workspace.read": {Set: true, List: []string{"src", "docs"}}}},
			true,
		},
		{
			"missing scope",
			Permissions{Values: map[string]PermissionValue{"workspace.read": {Set: true, List: []string{"src", "docs"}}}},
			Permissions{Values: map[string]PermissionValue{"workspace.read": {Set: true, List: []string{"src"}}}},
			false,
		},
		{
			"all grant covers list",
			Permissions{Values: map[string]PermissionValue{"process.exec": {Set: true, List: []string{"go"}}}},
			Permissions{Values: map[string]PermissionValue{"process.exec": {Set: true, All: true}}},
			true,
		},
		{
			"list does not cover all",
			Permissions{Values: map[string]PermissionValue{"process.exec": {Set: true, All: true}}},
			Permissions{Values: map[string]PermissionValue{"process.exec": {Set: true, List: []string{"go"}}}},
			false,
		},
		{
			"missing permission",
			Permissions{Values: map[string]PermissionValue{"editor.read": {Set: true, All: true}}},
			Permissions{},
			false,
		},
	}
	for _, tc := range cases {
		if got := tc.request.GrantedBy(tc.granted); got != tc.want {
			t.Errorf("%s: GrantedBy = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPermissionsAllowsPath(t *testing.T) {
	p := Permissions{Values: map[string]PermissionValue{
		"workspace.read":  {Set: true, List: []string{"src", "docs/"}},
		"workspace.write": {Set: true, All: true},
	}}
	cases := []struct {
		key, rel string
		want     bool
	}{
		{"workspace.read", "src/main.go", true},
		{"workspace.read", "src/deep/util.go", true},
		{"workspace.read", "src2/main.go", false},
		{"workspace.read", "docs/readme.md", true},
		{"workspace.read", "secret.txt", false},
		{"workspace.write", "anything/at/all.txt", true},
		{"editor.read", "src/main.go", false},
	}
	for _, tc := range cases {
		if got := p.AllowsPath(tc.key, tc.rel); got != tc.want {
			t.Errorf("AllowsPath(%q, %q) = %v, want %v", tc.key, tc.rel, got, tc.want)
		}
	}
	if !NewPermissions(nil).Empty() {
		t.Error("empty permissions should report Empty")
	}
	keys := PermissionKeys()
	if len(keys) == 0 || PermissionDescription(keys[0]) == "Unknown permission" {
		t.Errorf("permission metadata missing: %v", keys)
	}
}
