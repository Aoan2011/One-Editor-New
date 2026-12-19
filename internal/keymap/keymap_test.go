package keymap

import (
	"strings"
	"testing"
)

func TestParseChord(t *testing.T) {
	cases := []struct {
		in   string
		key  string
		mods Mods
		disp string
	}{
		{"ctrl+k", "k", ModCtrl, "Ctrl+K"},
		{"Ctrl+Shift+P", "p", ModCtrl | ModShift, "Ctrl+Shift+P"},
		{"alt+shift+up", "up", ModAlt | ModShift, "Alt+Shift+Up"},
		{"ctrl+/", "/", ModCtrl, "Ctrl+/"},
		{"ctrl++", "+", ModCtrl, "Ctrl++"},
		{"F3", "f3", 0, "F3"},
		{"shift+f3", "f3", ModShift, "Shift+F3"},
		{"ctrl+enter", "enter", ModCtrl, "Ctrl+Enter"},
		{"alt+.", ".", ModAlt, "Alt+."},
		{"ctrl+backquote", "`", ModCtrl, "Ctrl+`"},
		{"ESC", "escape", 0, "Esc"},
		{"ctrl+k", "k", ModCtrl, "Ctrl+K"},
	}
	for _, c := range cases {
		got, err := ParseChord(c.in)
		if err != nil {
			t.Errorf("ParseChord(%q): %v", c.in, err)
			continue
		}
		if got.Key != c.key || got.Mods != c.mods {
			t.Errorf("ParseChord(%q) = %+v, want key=%q mods=%v", c.in, got, c.key, c.mods)
		}
		if got.String() != c.disp {
			t.Errorf("Chord(%q).String() = %q, want %q", c.in, got.String(), c.disp)
		}
	}
	for _, bad := range []string{"", "ctrl+", "hyper+a", "ctrl+notakey", "ctrl+ab"} {
		if _, err := ParseChord(bad); err == nil {
			t.Errorf("ParseChord(%q) should fail", bad)
		}
	}
}

func TestParseSequence(t *testing.T) {
	seq, err := ParseSequence("ctrl+k ctrl+s")
	if err != nil || len(seq) != 2 {
		t.Fatalf("ParseSequence: %v %v", seq, err)
	}
	if Label(seq) != "Ctrl+K Ctrl+S" {
		t.Fatalf("Label = %q", Label(seq))
	}
	seq, err = ParseSequence("Ctrl+K, 0")
	if err != nil || len(seq) != 2 || seq[1].Key != "0" {
		t.Fatalf("comma sequence: %v %v", seq, err)
	}
}

func TestEvalWhen(t *testing.T) {
	ctx := Context{
		"editorTextFocus": true,
		"inQuickInput":    false,
		"activeViewlet":   "explorer",
		"cursorCount":     3,
	}
	cases := []struct {
		expr string
		want bool
	}{
		{"", true},
		{"editorTextFocus", true},
		{"inQuickInput", false},
		{"!inQuickInput", true},
		{"editorTextFocus && !editorReadonly", true},
		{"editorTextFocus && editorReadonly", false},
		{"inQuickInput || editorTextFocus", true},
		{"inQuickInput || !editorTextFocus", false},
		{"(inQuickInput || editorTextFocus) && activeViewlet == 'explorer'", true},
		{"activeViewlet == \"files\"", false},
		{"activeViewlet != 'files'", true},
		{"cursorCount == 3", true},
		{"cursorCount == 1", false},
		{"missing", false},
		{"!missing", true},
		{"missing == ''", true},
		{"editorTextFocus ==", false},
		{"editorTextFocus &&", false},
	}
	for _, c := range cases {
		if got := EvalWhen(c.expr, ctx); got != c.want {
			t.Errorf("EvalWhen(%q) = %v, want %v", c.expr, got, c.want)
		}
	}
	if err := ValidateWhen("editorTextFocus && (multipleCursors || hasSelection)"); err != nil {
		t.Errorf("ValidateWhen valid: %v", err)
	}
	if err := ValidateWhen("editorTextFocus &&"); err == nil {
		t.Error("ValidateWhen should reject dangling &&")
	}
}

func TestResolveExactPrefixAndContext(t *testing.T) {
	r := NewResolver(Preset(PresetVSCode), nil)
	must := func(seq string) []Chord {
		s, err := ParseSequence(seq)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	editor := Context{WhenEditorTextFocus: true}
	empty := Context{}

	if m := r.Resolve(must("ctrl+shift+p"), editor); !m.Found || m.Command != "command.palette" {
		t.Fatalf("ctrl+shift+p = %+v", m)
	}
	// Ctrl+K is a prefix: report hints, not a command.
	m := r.Resolve(must("ctrl+k"), editor)
	if m.Found || !m.Prefix || len(m.Hints) == 0 {
		t.Fatalf("ctrl+k = %+v", m)
	}
	names := map[string]string{}
	for _, h := range m.Hints {
		names[h.Chord.String()] = h.Binding.Command
	}
	if names["F"] != "file.quickOpen" || names["C"] != "command.palette" || names["E"] != "sidebar.explorer" || names["W"] != "file.save" {
		t.Fatalf("hints = %+v", names)
	}
	if names["Ctrl+S"] != "view.keybindings" || names["K"] != "editor.hover" {
		t.Fatalf("hints missing legacy chords: %+v", names)
	}
	if got := r.Resolve(must("ctrl+k f"), editor); !got.Found || got.Command != "file.quickOpen" {
		t.Fatalf("ctrl+k f = %+v", got)
	}
	// Editor-only bindings must not resolve outside the editor.
	if got := r.Resolve(must("ctrl+d"), empty); got.Found || got.Prefix {
		t.Fatalf("ctrl+d outside editor = %+v", got)
	}
	if got := r.Resolve(must("ctrl+d"), editor); !got.Found || got.Command != "multicursor.selectNext" {
		t.Fatalf("ctrl+d in editor = %+v", got)
	}
	// Unbound key falls through.
	if got := r.Resolve(must("ctrl+k z"), editor); got.Found || got.Prefix {
		t.Fatalf("ctrl+k z = %+v", got)
	}
}

func TestPresetTTTMatchesReference(t *testing.T) {
	r := NewResolver(Preset(PresetTTT), nil)
	ctx := Context{WhenEditorTextFocus: true}
	cases := map[string]string{
		"ctrl+p":          "command.palette",
		"ctrl+k p":        "file.quickOpen",
		"ctrl+k s":        "file.saveAs",
		"ctrl+k k":        "editor.deleteLine",
		"ctrl+k j":        "editor.joinLines",
		"ctrl+k o":        "editor.sortLinesAsc",
		"ctrl+k m":        "editor.goToMatchingBracket",
		"ctrl+k l":        "multicursor.selectAll",
		"ctrl+k u":        "multicursor.undoCursor",
		"ctrl+k c":        "sidebar.changes",
		"ctrl+k f":        "sidebar.search",
		"ctrl+k b":        "panel.toggle",
		"ctrl+k y":        "view.keybindings",
		"ctrl+u":          "editor.autocomplete",
		"ctrl+r":          "search.replace",
		"ctrl+k [":        "fold.toggle",
		"ctrl+k 0":        "fold.collapseAll",
		"ctrl+k 9":        "fold.expandAll",
		"alt+shift+i":     "editor.splitSelectionToLines",
		"alt+shift+up":    "multicursor.addCursorAbove",
		"alt+shift+down":  "multicursor.addCursorBelow",
		"ctrl+l e":        "editor.formatDocument",
		"ctrl+l x":        "editor.fixAll",
		"ctrl+t":          "terminal.toggle",
		"alt+f":           "menu.file",
		"ctrl+k enter":    "tab.pin",
		"ctrl+shift+home": "editor.selectToFileStart",
		"ctrl+delete":     "editor.deleteWordRight",
		"ctrl+b":          "sidebar.toggle",
		"ctrl+0":          "sidebar.focus",
	}
	for seq, want := range cases {
		keys, err := ParseSequence(seq)
		if err != nil {
			t.Fatalf("bad sequence %q: %v", seq, err)
		}
		got := r.Resolve(keys, ctx)
		if !got.Found || got.Command != want {
			t.Errorf("ttt preset %q = %q found=%v, want %q", seq, got.Command, got.Found, want)
		}
	}
}

func TestUserOverridesAndRemoval(t *testing.T) {
	user, err := ParseUserBindings([]byte(`[
		// Remap quick open and disable ctrl+p.
		{ "key": "ctrl+shift+o", "command": "file.quickOpen" },
		{ "key": "ctrl+p", "command": "-" },
		{ "key": "ctrl+shift+p", "command": "command.palette", "when": "editorTextFocus" },
	]`))
	if err != nil {
		t.Fatal(err)
	}
	r := NewResolver(Preset(PresetVSCode), user)
	seq := func(s string) []Chord {
		k, err := ParseSequence(s)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	ctx := Context{WhenEditorTextFocus: true}
	if got := r.Resolve(seq("ctrl+p"), ctx); got.Found {
		t.Fatalf("ctrl+p should be removed, got %+v", got)
	}
	if got := r.Resolve(seq("ctrl+shift+o"), Context{}); !got.Found || got.Command != "file.quickOpen" {
		t.Fatalf("remapped quick open = %+v", got)
	}
	// User override with when beats default when context matches.
	if got := r.Resolve(seq("ctrl+shift+p"), ctx); !got.Found || got.Command != "command.palette" {
		t.Fatalf("override = %+v", got)
	}
	if got := r.ShortcutFor("file.save", Context{}); got != "Ctrl+S" {
		t.Fatalf("ShortcutFor(file.save) = %q", got)
	}
	if _, err := ParseUserBindings([]byte(`[{"key": "ctrl+nope", "command": "x"}]`)); err == nil || !strings.Contains(err.Error(), "keybindings.json[0]") {
		t.Fatalf("bad key error = %v", err)
	}
	if _, err := ParseUserBindings([]byte(`[{"key": "ctrl+x", "command": "x", "when": "a &&"}]`)); err == nil {
		t.Fatal("bad when clause should fail")
	}
}

func TestBindingDisplay(t *testing.T) {
	b, err := NewBinding("ctrl+k ctrl+s", "view.keybindings", "")
	if err != nil {
		t.Fatal(err)
	}
	if b.Label() != "Ctrl+K Ctrl+S" {
		t.Fatalf("Label = %q", b.Label())
	}
}
