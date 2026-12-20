package keymap

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func testLabels(bs []Binding) []string {
	out := make([]string, len(bs))
	for i, b := range bs {
		out[i] = b.Label()
	}
	return out
}

func testUserEntry(t *testing.T, keys, command, when string) Binding {
	t.Helper()
	seq, err := ParseSequence(keys)
	if err != nil {
		t.Fatalf("ParseSequence(%q): %v", keys, err)
	}
	return Binding{Keys: seq, Key: Label(seq), Command: command, When: when, Source: "user"}
}

func assertLabels(t *testing.T, got []Binding, want ...string) {
	t.Helper()
	if dif := testLabels(got); !reflect.DeepEqual(dif, want) && !(len(dif) == 0 && len(want) == 0) {
		t.Fatalf("labels = %v, want %v", dif, want)
	}
}

func TestLoadUserFileMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keybindings.json")
	got, err := LoadUserFile(path)
	if err != nil {
		t.Fatalf("LoadUserFile missing: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("LoadUserFile missing = %#v, want empty non-nil slice", got)
	}
}

func TestLoadUserFileEmpty(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"empty.json":      "",
		"blank.json":      "  \n\t\n",
		"comments.json":   "// nothing here\n/* and nothing here */\n",
		"emptyarray.json": "[\n]\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		got, err := LoadUserFile(path)
		if err != nil {
			t.Errorf("LoadUserFile(%s): %v", name, err)
			continue
		}
		if len(got) != 0 {
			t.Errorf("LoadUserFile(%s) = %#v, want empty", name, got)
		}
	}
}

func TestLoadUserFileMalformed(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"broken.json":     `[{"key": "ctrl+k", "command": "copy"`,
		"garbage.json":    `not json at all`,
		"object.json":     `{"key": "ctrl+k", "command": "copy"}`,
		"missingcmd.json": `[{"key": "ctrl+k"}]`,
		"missingkey.json": `[{"command": "copy"}]`,
		"badkeys.json":    `[{"key": "hyper+notakey", "command": "copy"}]`,
		"badwhen.json":    `[{"key": "ctrl+k", "command": "copy", "when": "editorTextFocus &&"}]`,
	}
	for name, content := range cases {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		if _, err := LoadUserFile(path); err == nil {
			t.Errorf("LoadUserFile(%s) should fail", name)
		}
	}
}

func TestLoadUserFileJSONC(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keybindings.json")
	content := `// user overrides
[
  /* multi
     line */
  {"key": "ctrl+k, s", "command": "save", "when": "editorTextFocus",},
  {"key": "ctrl+d", "command": "-",},
]
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	got, err := LoadUserFile(path)
	if err != nil {
		t.Fatalf("LoadUserFile JSONC: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2: %#v", len(got), got)
	}
	if got[0].Label() != "Ctrl+K S" || got[0].Command != "save" || got[0].When != "editorTextFocus" || got[0].Source != "user" {
		t.Fatalf("entry 0 = %+v (label %q)", got[0], got[0].Label())
	}
	if len(got[0].Keys) != 2 {
		t.Fatalf("entry 0 Keys = %v, want 2 chords", got[0].Keys)
	}
	if got[1].Label() != "Ctrl+D" || got[1].Command != "-" || got[1].When != "" || got[1].Source != "user" {
		t.Fatalf("entry 1 = %+v (label %q)", got[1], got[1].Label())
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "deeper", "keybindings.json")

	user, err := UpsertUserBinding(nil, "ctrl+k, s", "save", "")
	if err != nil {
		t.Fatalf("UpsertUserBinding: %v", err)
	}
	user[0].Args = []string{"--all", "--force"}
	user, err = AddUnbind(user, "ctrl+d", "editorTextFocus")
	if err != nil {
		t.Fatalf("AddUnbind: %v", err)
	}
	if err := SaveUserFile(path, user); err != nil {
		t.Fatalf("SaveUserFile: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("saved file missing (parent dirs not created?): %v", err)
	}

	got, err := LoadUserFile(path)
	if err != nil {
		t.Fatalf("LoadUserFile: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2: %#v", len(got), got)
	}
	assertLabels(t, got, "Ctrl+K S", "Ctrl+D")
	if got[0].Command != "save" || got[0].When != "" || got[0].Source != "user" {
		t.Fatalf("entry 0 = %+v", got[0])
	}
	if !reflect.DeepEqual(got[0].Args, []string{"--all", "--force"}) {
		t.Fatalf("entry 0 Args = %v, want preserved args", got[0].Args)
	}
	if got[1].Command != "-" || got[1].When != "editorTextFocus" || got[1].Source != "user" {
		t.Fatalf("entry 1 = %+v", got[1])
	}
	if len(got[1].Keys) != 1 || got[1].Keys[0].Key != "d" || got[1].Keys[0].Mods != ModCtrl {
		t.Fatalf("entry 1 Keys = %v", got[1].Keys)
	}
}

func TestSaveUserFileFormatting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.json")

	// nil and empty slices both serialize as "[]\n", never "null".
	for _, user := range [][]Binding{nil, {}} {
		if err := SaveUserFile(path, user); err != nil {
			t.Fatalf("SaveUserFile(empty): %v", err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if string(data) != "[]\n" {
			t.Fatalf("empty save = %q, want %q", data, "[]\n")
		}
	}

	user, err := UpsertUserBinding(nil, "ctrl+k, s", "save", "")
	if err != nil {
		t.Fatalf("UpsertUserBinding: %v", err)
	}
	if err := SaveUserFile(path, user); err != nil {
		t.Fatalf("SaveUserFile: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	want := "[\n  {\n    \"key\": \"Ctrl+K S\",\n    \"command\": \"save\"\n  }\n]\n"
	if string(data) != want {
		t.Fatalf("saved content =\n%s\nwant:\n%s", data, want)
	}
	if !strings.HasSuffix(string(data), "\n") {
		t.Fatalf("saved content lacks trailing newline: %q", data)
	}

	// A richer entry keeps when/args and is valid JSON.
	user, err = UpsertUserBinding(user, "ctrl+shift+p", "palette", "editorTextFocus")
	if err != nil {
		t.Fatalf("UpsertUserBinding palette: %v", err)
	}
	user[1].Args = []string{"open"}
	if err := SaveUserFile(path, user); err != nil {
		t.Fatalf("SaveUserFile rich: %v", err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatalf("read rich: %v", err)
	}
	if !strings.Contains(string(data), "\n    \"when\": \"editorTextFocus\",\n") {
		t.Fatalf("saved content missing when field:\n%s", data)
	}
	if !strings.Contains(string(data), "\n    \"args\": [\n      \"open\"\n    ]\n") {
		t.Fatalf("saved content missing args field:\n%s", data)
	}
	if !strings.HasSuffix(string(data), "]\n") {
		t.Fatalf("saved content lacks trailing newline:\n%s", data)
	}
	var raw []map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("saved content is not valid JSON: %v\n%s", err, data)
	}
	if len(raw) != 2 {
		t.Fatalf("saved array len = %d, want 2", len(raw))
	}
}

func TestSaveUserFileNormalizesKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.json")

	// A hand-built entry with raw key text and parsed Keys: Save must write Label().
	seq, err := ParseSequence("ctrl+k, s")
	if err != nil {
		t.Fatalf("ParseSequence: %v", err)
	}
	raw := []Binding{{Keys: seq, Key: "ctrl+k, s", Command: "save", Source: "user"}}
	if err := SaveUserFile(path, raw); err != nil {
		t.Fatalf("SaveUserFile: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if strings.Contains(string(data), "ctrl+k, s") {
		t.Fatalf("saved raw key text instead of normalized label:\n%s", data)
	}
	if !strings.Contains(string(data), `"key": "Ctrl+K S"`) {
		t.Fatalf("saved content missing normalized key:\n%s", data)
	}
	got, err := LoadUserFile(path)
	if err != nil {
		t.Fatalf("LoadUserFile: %v", err)
	}
	assertLabels(t, got, "Ctrl+K S")
}

func tempFileNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestSaveUserFileAtomicOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.json")

	first := []Binding{testUserEntry(t, "ctrl+c", "copy", "")}
	if err := SaveUserFile(path, first); err != nil {
		t.Fatalf("SaveUserFile first: %v", err)
	}
	second := []Binding{
		testUserEntry(t, "ctrl+s", "save", ""),
		testUserEntry(t, "ctrl+d", "-", ""),
	}
	if err := SaveUserFile(path, second); err != nil {
		t.Fatalf("SaveUserFile overwrite: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if _, err := ParseUserBindings(data); err != nil {
		t.Fatalf("overwritten file invalid: %v\n%s", err, data)
	}
	got, err := LoadUserFile(path)
	if err != nil {
		t.Fatalf("LoadUserFile: %v", err)
	}
	assertLabels(t, got, "Ctrl+S", "Ctrl+D")
	if got[0].Command != "save" || got[1].Command != "-" {
		t.Fatalf("entries = %+v", got)
	}
	if names := tempFileNames(t, dir); len(names) != 1 || names[0] != "keybindings.json" {
		t.Fatalf("leftover files after atomic save: %v", names)
	}
}

func TestSaveUserFileRenameFailureCleansTemp(t *testing.T) {
	dir := t.TempDir()
	// A directory at the destination path makes the final rename fail.
	target := filepath.Join(dir, "keybindings.json")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatalf("Mkdir target: %v", err)
	}
	err := SaveUserFile(target, []Binding{testUserEntry(t, "ctrl+c", "copy", "")})
	if err == nil {
		t.Fatalf("SaveUserFile onto a directory should fail")
	}
	names := tempFileNames(t, dir)
	if len(names) != 1 || names[0] != "keybindings.json" {
		t.Fatalf("temp file not cleaned up on rename failure: %v", names)
	}
	info, statErr := os.Stat(target)
	if statErr != nil || !info.IsDir() {
		t.Fatalf("destination altered on rename failure: %v %v", info, statErr)
	}
}

func TestUpsertUserBindingErrors(t *testing.T) {
	base := []Binding{testUserEntry(t, "ctrl+a", "selectAll", "")}
	badKeys := []string{"", "   ", "ctrl+", "hyper+a", "ctrl+notakey"}
	for _, keys := range badKeys {
		out, err := UpsertUserBinding(base, keys, "copy", "")
		if err == nil {
			t.Errorf("UpsertUserBinding keys=%q should fail", keys)
		}
		if out != nil {
			t.Errorf("UpsertUserBinding keys=%q returned %v on error", keys, out)
		}
	}
	for _, cmd := range []string{"", "   "} {
		if _, err := UpsertUserBinding(base, "ctrl+c", cmd, ""); err == nil {
			t.Errorf("UpsertUserBinding command=%q should fail", cmd)
		}
	}
	if _, err := UpsertUserBinding(base, "ctrl+c", "-", ""); err == nil {
		t.Errorf("UpsertUserBinding with reserved command %q should fail", "-")
	}
	if _, err := UpsertUserBinding(base, "ctrl+c", "copy", "editorTextFocus &&"); err == nil {
		t.Errorf("UpsertUserBinding with invalid when should fail")
	}
	// Legal when clauses pass validation.
	if _, err := UpsertUserBinding(base, "ctrl+c", "copy", "editorTextFocus && !terminalFocus"); err != nil {
		t.Errorf("UpsertUserBinding valid when: %v", err)
	}
}

func TestUpsertUserBindingAppend(t *testing.T) {
	base := []Binding{testUserEntry(t, "ctrl+a", "selectAll", "")}
	out, err := UpsertUserBinding(base, "ctrl+k, s", "save", "")
	if err != nil {
		t.Fatalf("UpsertUserBinding: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("len = %d, want 2", len(out))
	}
	assertLabels(t, out, "Ctrl+A", "Ctrl+K S")
	wantKeys, _ := ParseSequence("ctrl+k, s")
	if !reflect.DeepEqual(out[1].Keys, wantKeys) {
		t.Fatalf("Keys = %v, want %v", out[1].Keys, wantKeys)
	}
	if out[1].Command != "save" || out[1].When != "" || out[1].Source != "user" {
		t.Fatalf("entry = %+v", out[1])
	}
	if len(out[1].Args) != 0 {
		t.Fatalf("new entry Args = %v, want none", out[1].Args)
	}
	// Input slice is not mutated.
	if len(base) != 1 || base[0].Label() != "Ctrl+A" {
		t.Fatalf("input slice mutated: %+v", base)
	}

	// Same command with a different when clause is a separate override.
	out2, err := UpsertUserBinding(out, "ctrl+k", "save", "editorTextFocus")
	if err != nil {
		t.Fatalf("UpsertUserBinding when: %v", err)
	}
	if len(out2) != 3 {
		t.Fatalf("len = %d, want 3", len(out2))
	}
	assertLabels(t, out2, "Ctrl+A", "Ctrl+K S", "Ctrl+K")
	if out2[2].When != "editorTextFocus" {
		t.Fatalf("entry 2 When = %q", out2[2].When)
	}

	// Same when clause with a different command is a separate override.
	out3, err := UpsertUserBinding(out2, "ctrl+p", "print", "editorTextFocus")
	if err != nil {
		t.Fatalf("UpsertUserBinding other command: %v", err)
	}
	if len(out3) != 4 {
		t.Fatalf("len = %d, want 4", len(out3))
	}
	assertLabels(t, out3, "Ctrl+A", "Ctrl+K S", "Ctrl+K", "Ctrl+P")
}

func TestUpsertUserBindingReplaceInPlace(t *testing.T) {
	base := []Binding{
		testUserEntry(t, "ctrl+a", "selectAll", ""),
		testUserEntry(t, "ctrl+b", "save", "editorTextFocus"),
		testUserEntry(t, "ctrl+c", "copy", ""),
	}
	base[1].Args = []string{"legacy"}

	out, err := UpsertUserBinding(base, "ctrl+k ctrl+s", "save", "editorTextFocus")
	if err != nil {
		t.Fatalf("UpsertUserBinding: %v", err)
	}
	if len(out) != 3 {
		t.Fatalf("len = %d, want 3 (replace in place)", len(out))
	}
	assertLabels(t, out, "Ctrl+A", "Ctrl+K Ctrl+S", "Ctrl+C")
	got := out[1]
	if got.Command != "save" || got.When != "editorTextFocus" || got.Source != "user" {
		t.Fatalf("replaced entry = %+v", got)
	}
	if len(got.Args) != 0 {
		t.Fatalf("replaced entry Args = %v, want cleared", got.Args)
	}
	wantKeys, _ := ParseSequence("ctrl+k ctrl+s")
	if !reflect.DeepEqual(got.Keys, wantKeys) {
		t.Fatalf("replaced Keys = %v, want %v", got.Keys, wantKeys)
	}
	if out[0].Command != "selectAll" || out[2].Command != "copy" {
		t.Fatalf("neighbouring entries changed: %+v", out)
	}

	// The caller's slice is left untouched.
	if base[1].Label() != "Ctrl+B" || !reflect.DeepEqual(base[1].Args, []string{"legacy"}) {
		t.Fatalf("input slice mutated: %+v", base[1])
	}
}

func TestRemoveUserBinding(t *testing.T) {
	base := []Binding{
		testUserEntry(t, "ctrl+a", "a", ""),
		testUserEntry(t, "ctrl+b", "save", "editorTextFocus"),
		testUserEntry(t, "ctrl+k", "save", "editorTextFocus"),
		testUserEntry(t, "ctrl+b", "save", ""),
		testUserEntry(t, "ctrl+b", "-", "editorTextFocus"),
	}

	// keys == "" removes every entry for command+when.
	got := RemoveUserBinding(base, "save", "editorTextFocus", "")
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3: %+v", len(got), got)
	}
	assertLabels(t, got, "Ctrl+A", "Ctrl+B", "Ctrl+B")
	if got[1].Command != "save" || got[1].When != "" {
		t.Fatalf("entry kept for wrong when: %+v", got[1])
	}
	if got[2].Command != "-" {
		t.Fatalf("unbind entry should be untouched: %+v", got[2])
	}

	// Specific keys only removes the entry with that sequence in that when.
	got = RemoveUserBinding(base, "save", "editorTextFocus", "ctrl+b")
	if len(got) != 4 {
		t.Fatalf("len = %d, want 4: %+v", len(got), got)
	}
	assertLabels(t, got, "Ctrl+A", "Ctrl+K", "Ctrl+B", "Ctrl+B")
	if got[1].Label() != "Ctrl+K" {
		t.Fatalf("same command+when with different keys should remain: %+v", got[1])
	}

	// Keys are normalized before comparing.
	got = RemoveUserBinding(base, "save", "editorTextFocus", "Ctrl+B")
	if len(got) != 4 || got[0].Label() != "Ctrl+A" || got[1].Label() != "Ctrl+K" {
		t.Fatalf("normalized removal failed: %+v", got)
	}

	// Same keys with a different when or command are left alone.
	got = RemoveUserBinding(base, "save", "editorTextFocus", "ctrl+b")
	if len(got) != 4 {
		t.Fatalf("len = %d, want 4", len(got))
	}
	got = RemoveUserBinding(base, "other", "editorTextFocus", "ctrl+b")
	if len(got) != 5 {
		t.Fatalf("len = %d, want 5", len(got))
	}

	// Invalid keys remove nothing and do not panic.
	got = RemoveUserBinding(base, "save", "editorTextFocus", "hyper+nope")
	if len(got) != 5 {
		t.Fatalf("invalid keys changed entries: %+v", got)
	}

	// Nil input yields an empty, non-nil result.
	if got := RemoveUserBinding(nil, "save", "", ""); got == nil || len(got) != 0 {
		t.Fatalf("nil input result = %#v, want empty non-nil", got)
	}

	// Input slice is not mutated.
	if len(base) != 5 {
		t.Fatalf("input slice mutated: len %d", len(base))
	}
}

func TestAddUnbind(t *testing.T) {
	base := []Binding{testUserEntry(t, "ctrl+a", "selectAll", "")}
	out, err := AddUnbind(base, "ctrl+k, s", "editorTextFocus")
	if err != nil {
		t.Fatalf("AddUnbind: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("len = %d, want 2", len(out))
	}
	assertLabels(t, out, "Ctrl+A", "Ctrl+K S")
	got := out[1]
	if got.Command != "-" || got.When != "editorTextFocus" || got.Source != "user" {
		t.Fatalf("unbind entry = %+v", got)
	}
	wantKeys, _ := ParseSequence("ctrl+k, s")
	if !reflect.DeepEqual(got.Keys, wantKeys) {
		t.Fatalf("unbind Keys = %v, want %v", got.Keys, wantKeys)
	}
	if len(base) != 1 {
		t.Fatalf("input slice mutated: %+v", base)
	}

	// Empty when is allowed.
	emptyWhen, err := AddUnbind(nil, "ctrl+d", "")
	if err != nil {
		t.Fatalf("AddUnbind empty when: %v", err)
	}
	if len(emptyWhen) != 1 || emptyWhen[0].Command != "-" || emptyWhen[0].When != "" || emptyWhen[0].Label() != "Ctrl+D" {
		t.Fatalf("empty-when unbind = %+v", emptyWhen)
	}

	// Identical unbind entries (after normalization) are not duplicated.
	dup, err := AddUnbind(out, "Ctrl+K S", "editorTextFocus")
	if err != nil {
		t.Fatalf("AddUnbind duplicate: %v", err)
	}
	if len(dup) != 2 {
		t.Fatalf("duplicate unbind added: len %d: %+v", len(dup), dup)
	}
	assertLabels(t, dup, "Ctrl+A", "Ctrl+K S")
	if dup[1].Command != "-" || dup[1].When != "editorTextFocus" {
		t.Fatalf("deduped entry = %+v", dup[1])
	}

	// Same keys with a different when clause is a distinct unbind.
	otherWhen, err := AddUnbind(dup, "ctrl+k s", "")
	if err != nil {
		t.Fatalf("AddUnbind other when: %v", err)
	}
	if len(otherWhen) != 3 {
		t.Fatalf("len = %d, want 3: %+v", len(otherWhen), otherWhen)
	}
	assertLabels(t, otherWhen, "Ctrl+A", "Ctrl+K S", "Ctrl+K S")
	if otherWhen[2].When != "" {
		t.Fatalf("entry 2 When = %q, want empty", otherWhen[2].When)
	}

	// Invalid keys are rejected.
	for _, keys := range []string{"", "   ", "ctrl+", "hyper+a"} {
		if out, err := AddUnbind(nil, keys, ""); err == nil {
			t.Errorf("AddUnbind keys=%q should fail (got %+v)", keys, out)
		}
	}
	if _, err := AddUnbind(nil, "ctrl+d", "editorTextFocus &&"); err == nil {
		t.Errorf("AddUnbind with invalid when should fail")
	}
}

func TestRemoveUnbind(t *testing.T) {
	base := []Binding{
		testUserEntry(t, "ctrl+d", "-", ""),
		testUserEntry(t, "ctrl+d", "-", "editorTextFocus"),
		testUserEntry(t, "ctrl+k", "-", ""),
		testUserEntry(t, "ctrl+a", "selectAll", ""),
	}

	// when == "" removes every unbind entry for those keys.
	got := RemoveUnbind(base, "ctrl+d", "")
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2: %+v", len(got), got)
	}
	assertLabels(t, got, "Ctrl+K", "Ctrl+A")
	if got[0].Command != "-" || got[1].Command != "selectAll" {
		t.Fatalf("unexpected surviving entries: %+v", got)
	}

	// Specific when only removes that unbind entry.
	got = RemoveUnbind(base, "ctrl+d", "editorTextFocus")
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3: %+v", len(got), got)
	}
	assertLabels(t, got, "Ctrl+D", "Ctrl+K", "Ctrl+A")
	if got[0].When != "" {
		t.Fatalf("global unbind entry removed: %+v", got[0])
	}

	// Keys are normalized before comparing.
	got = RemoveUnbind(base, "Ctrl+D", "editorTextFocus")
	if len(got) != 3 {
		t.Fatalf("normalized RemoveUnbind len = %d, want 3", len(got))
	}

	// Normal bindings with the same keys are never touched.
	got = RemoveUnbind(base, "ctrl+a", "")
	if len(got) != 4 {
		t.Fatalf("normal binding was removed: %+v", got)
	}

	// No match or invalid keys leave the list unchanged.
	if got = RemoveUnbind(base, "ctrl+x", ""); len(got) != 4 {
		t.Fatalf("non-matching keys changed list: %+v", got)
	}
	if got = RemoveUnbind(base, "hyper+nope", ""); len(got) != 4 {
		t.Fatalf("invalid keys changed list: %+v", got)
	}
	if len(base) != 4 {
		t.Fatalf("input slice mutated: %+v", base)
	}
}

func TestHasUserOverride(t *testing.T) {
	user := []Binding{
		testUserEntry(t, "ctrl+a", "selectAll", ""),
		testUserEntry(t, "ctrl+b", "save", "editorTextFocus"),
		testUserEntry(t, "ctrl+d", "-", ""),
	}

	if idx, ok := HasUserOverride(user, "selectAll", ""); !ok || idx != 0 {
		t.Fatalf("HasUserOverride(selectAll) = %d, %v; want 0, true", idx, ok)
	}
	if idx, ok := HasUserOverride(user, "save", "editorTextFocus"); !ok || idx != 1 {
		t.Fatalf("HasUserOverride(save, editorTextFocus) = %d, %v; want 1, true", idx, ok)
	}
	if idx, ok := HasUserOverride(user, "save", ""); ok || idx != -1 {
		t.Fatalf("HasUserOverride(save, \"\") = %d, %v; want -1, false", idx, ok)
	}
	if idx, ok := HasUserOverride(user, "unknown", ""); ok || idx != -1 {
		t.Fatalf("HasUserOverride(unknown) = %d, %v; want -1, false", idx, ok)
	}
	// A remove/unbind entry does not count as a user override.
	unbindOnly := []Binding{testUserEntry(t, "ctrl+d", "-", "editorTextFocus")}
	if idx, ok := HasUserOverride(unbindOnly, "-", "editorTextFocus"); ok || idx != -1 {
		t.Fatalf("unbind entry counted as override: %d, %v", idx, ok)
	}
	if idx, ok := HasUserOverride(unbindOnly, "save", ""); ok || idx != -1 {
		t.Fatalf("HasUserOverride on unbind-only list = %d, %v", idx, ok)
	}
	// Reserved/empty commands never match.
	if idx, ok := HasUserOverride(user, "", ""); ok || idx != -1 {
		t.Fatalf("empty command matched: %d, %v", idx, ok)
	}
	if idx, ok := HasUserOverride(user, "-", ""); ok || idx != -1 {
		t.Fatalf("unbind command matched: %d, %v", idx, ok)
	}
	if idx, ok := HasUserOverride(nil, "save", ""); ok || idx != -1 {
		t.Fatalf("nil list matched: %d, %v", idx, ok)
	}
}

func TestUserFileWorkflow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "keybindings.json")

	user, err := LoadUserFile(path)
	if err != nil {
		t.Fatalf("LoadUserFile missing: %v", err)
	}
	if len(user) != 0 {
		t.Fatalf("expected empty, got %+v", user)
	}

	// Bind save, then edit its shortcut; the old entry is replaced.
	user, err = UpsertUserBinding(user, "ctrl+s", "save", "editorTextFocus")
	if err != nil {
		t.Fatalf("Upsert save: %v", err)
	}
	if idx, ok := HasUserOverride(user, "save", "editorTextFocus"); !ok || idx != 0 {
		t.Fatalf("override missing after upsert: %d, %v", idx, ok)
	}
	user, err = UpsertUserBinding(user, "ctrl+shift+s", "save", "editorTextFocus")
	if err != nil {
		t.Fatalf("Upsert save edit: %v", err)
	}
	if len(user) != 1 {
		t.Fatalf("edit shortcut should replace in place, len = %d: %+v", len(user), user)
	}
	// Unbind a default shortcut, then add it again (deduped).
	user, err = AddUnbind(user, "ctrl+q", "")
	if err != nil {
		t.Fatalf("AddUnbind: %v", err)
	}
	user, err = AddUnbind(user, "Ctrl+Q", "")
	if err != nil {
		t.Fatalf("AddUnbind again: %v", err)
	}
	if err := SaveUserFile(path, user); err != nil {
		t.Fatalf("SaveUserFile: %v", err)
	}

	reloaded, err := LoadUserFile(path)
	if err != nil {
		t.Fatalf("LoadUserFile: %v", err)
	}
	if len(reloaded) != 2 {
		t.Fatalf("reloaded len = %d, want 2: %+v", len(reloaded), reloaded)
	}
	assertLabels(t, reloaded, "Ctrl+Shift+S", "Ctrl+Q")
	if reloaded[0].Command != "save" || reloaded[0].When != "editorTextFocus" || reloaded[0].Source != "user" {
		t.Fatalf("reloaded save = %+v", reloaded[0])
	}
	if reloaded[1].Command != "-" || reloaded[1].When != "" || reloaded[1].Source != "user" {
		t.Fatalf("reloaded unbind = %+v", reloaded[1])
	}

	// Reset: remove override and unbind, save, reload.
	reloaded = RemoveUserBinding(reloaded, "save", "editorTextFocus", "")
	reloaded = RemoveUnbind(reloaded, "ctrl+q", "")
	if len(reloaded) != 0 {
		t.Fatalf("reset left entries: %+v", reloaded)
	}
	if err := SaveUserFile(path, reloaded); err != nil {
		t.Fatalf("SaveUserFile reset: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read reset file: %v", err)
	}
	if string(data) != "[]\n" {
		t.Fatalf("reset file = %q, want %q", data, "[]\n")
	}
	final, err := LoadUserFile(path)
	if err != nil {
		t.Fatalf("LoadUserFile reset: %v", err)
	}
	if len(final) != 0 {
		t.Fatalf("final load = %+v, want empty", final)
	}
}
