package plugin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const rtManifest = `{
  "id": "fixture-rt",
  "name": "Runtime Fixture",
  "version": "1.0.0",
  "apiVersion": 1,
  "main": "main.lua",
  "contributes": {
    "commands": [
      { "id": "fixture-rt.a", "title": "A" },
      { "id": "fixture-rt.b", "title": "B" },
      { "id": "fixture-rt.loop", "title": "Loop" }
    ]
  }
}`

func testPermissions(t *testing.T, raw string) Permissions {
	t.Helper()
	if raw == "" {
		return NewPermissions(nil)
	}
	var p Permissions
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func newTestRuntime(t *testing.T, perms Permissions, env HostEnv, budget time.Duration) *runtime {
	t.Helper()
	m, warnings, err := ParseManifest([]byte(rtManifest))
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected manifest warnings: %v", warnings)
	}
	rt := newRuntime(m, perms, env, budget)
	t.Cleanup(rt.close)
	return rt
}

func TestRuntimeSandboxHasNoDangerousGlobals(t *testing.T) {
	rt := newTestRuntime(t, NewPermissions(nil), HostEnv{}, 0)
	err := rt.activate(`
		assert(os == nil, "os must not be exposed")
		assert(io == nil, "io must not be exposed")
		assert(package == nil, "package must not be exposed")
		assert(debug == nil, "debug must not be exposed")
		assert(dofile == nil and loadfile == nil and load == nil and loadstring == nil, "loaders must be removed")
		local ok, err = pcall(require, "os")
		assert(not ok and string.find(tostring(err), "not found"), tostring(err))
		local oen = require("oen")
		assert(type(oen) == "table")
		assert(type(oen.commands) == "table" and type(oen.workspace) == "table" and type(oen.storage) == "table")
	`, "main.lua")
	if err != nil {
		t.Fatalf("sandbox probe failed: %v", err)
	}
}

func TestRuntimeCommandsOutputAndNotify(t *testing.T) {
	var outputs []string
	var notes [][2]string
	env := HostEnv{
		Output: func(s string) { outputs = append(outputs, s) },
		Notify: func(level, msg string) { notes = append(notes, [2]string{level, msg}) },
	}
	rt := newTestRuntime(t, NewPermissions(nil), env, 0)
	err := rt.activate(`
		local oen = require("oen")
		oen.commands.register("fixture-rt.a", function()
			oen.log("ran", "a")
			print("printed", 1)
			oen.ui.notify("info", "hello ui")
			oen.ui.notify("warning", "careful")
		end)
	`, "main.lua")
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.callCommand("fixture-rt.a"); err != nil {
		t.Fatalf("callCommand: %v", err)
	}
	if len(outputs) != 2 || outputs[0] != "ran a" || outputs[1] != "printed\t1" {
		t.Errorf("outputs = %#v", outputs)
	}
	if len(notes) != 2 || notes[0] != [2]string{"info", "hello ui"} || notes[1] != [2]string{"warn", "careful"} {
		t.Errorf("notes = %#v", notes)
	}
	if err := rt.callCommand("fixture-rt.b"); err == nil || !strings.Contains(err.Error(), "no handler") {
		t.Errorf("unregistered handler error = %v", err)
	}
	rt.close()
	if err := rt.callCommand("fixture-rt.a"); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Errorf("closed runtime error = %v", err)
	}
}

func TestRuntimeRegisterRejectsUndeclaredCommand(t *testing.T) {
	rt := newTestRuntime(t, NewPermissions(nil), HostEnv{}, 0)
	err := rt.activate(`
		local oen = require("oen")
		oen.commands.register("fixture-rt.undeclared", function() end)
	`, "main.lua")
	if err == nil || !strings.Contains(err.Error(), "not declared") {
		t.Fatalf("error = %v, want not declared", err)
	}
}

func TestRuntimePermissionDeniedIsReported(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "secret.txt"), []byte("TOP SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	var denied []string
	env := HostEnv{
		WorkspaceRoot: root,
		OnDenied:      func(perm, detail string) { denied = append(denied, perm+"|"+detail) },
	}
	rt := newTestRuntime(t, NewPermissions(nil), env, 0)
	err := rt.activate(`
		local oen = require("oen")
		oen.commands.register("fixture-rt.a", function()
			local data = oen.workspace.readFile("secret.txt")
			oen.log("read: " .. tostring(data))
		end)
	`, "main.lua")
	if err != nil {
		t.Fatal(err)
	}
	err = rt.callCommand("fixture-rt.a")
	if err == nil || !strings.Contains(err.Error(), "permission denied: workspace.read") {
		t.Fatalf("error = %v, want permission denied", err)
	}
	if strings.Contains(err.Error(), "TOP SECRET") {
		t.Fatalf("error leaked file content: %v", err)
	}
	if len(denied) != 1 || denied[0] != "workspace.read|secret.txt" {
		t.Errorf("denied = %#v", denied)
	}
	// workspace.list is also gated by the same permission.
	err = rt.activate(`
		local oen = require("oen")
		oen.commands.register("fixture-rt.b", function() oen.workspace.list() end)
	`, "main.lua")
	if err != nil {
		t.Fatal(err)
	}
	err = rt.callCommand("fixture-rt.b")
	if err == nil || !strings.Contains(err.Error(), "permission denied: workspace.read") {
		t.Fatalf("list error = %v, want permission denied", err)
	}
}

func TestRuntimeScopedWorkspaceAccess(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "ws")
	if err := os.MkdirAll(filepath.Join(root, "allowed"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "allowed", "hello.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.txt"), []byte("TOP SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "outside.txt"), []byte("OUTSIDE"), 0o644); err != nil {
		t.Fatal(err)
	}
	perms := testPermissions(t, `{"workspace.read": ["allowed"], "workspace.write": ["allowed"]}`)
	var denied []string
	env := HostEnv{
		WorkspaceRoot: root,
		OnDenied:      func(perm, detail string) { denied = append(denied, perm+"|"+detail) },
	}
	rt := newTestRuntime(t, perms, env, 0)

	err := rt.activate(`
		local oen = require("oen")
		oen.commands.register("fixture-rt.a", function()
			local data, err = oen.workspace.readFile("allowed/hello.txt")
			assert(err == nil and data == "hello", tostring(err))
			local ok, werr = oen.workspace.writeFile("allowed/new.txt", "written")
			assert(ok == true and werr == nil, tostring(werr))
			local files = oen.workspace.list()
			local names = {}
			for _, f in ipairs(files) do names[f] = true end
			assert(names["allowed/hello.txt"], "allowed file missing from list")
			for f in pairs(names) do
				assert(string.sub(f, 1, 8) == "allowed/", "unexpected listed file: " .. f)
			end
			assert(oen.workspace.root() ~= "", "workspace.root is empty")
		end)
		oen.commands.register("fixture-rt.b", function()
			local ok1, err1 = pcall(oen.workspace.readFile, "secret.txt")
			assert(not ok1 and string.find(tostring(err1), "permission denied: workspace.read"), tostring(err1))
			local ok2, err2 = pcall(oen.workspace.writeFile, "secret.txt", "x")
			assert(not ok2 and string.find(tostring(err2), "permission denied: workspace.write"), tostring(err2))
			local ok3, err3 = pcall(oen.workspace.readFile, "allowed/../secret.txt")
			assert(not ok3 and string.find(tostring(err3), "permission denied: workspace.read"), tostring(err3))
			local ok4, err4 = pcall(oen.workspace.readFile, "../outside.txt")
			assert(not ok4 and string.find(tostring(err4), "invalid path"), tostring(err4))
		end)
	`, "main.lua")
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.callCommand("fixture-rt.a"); err != nil {
		t.Fatalf("allowed operations failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "allowed", "new.txt"))
	if err != nil || string(got) != "written" {
		t.Fatalf("written file = %q, %v", got, err)
	}
	if err := rt.callCommand("fixture-rt.b"); err != nil {
		t.Fatalf("denial assertions failed: %v", err)
	}
	if len(denied) != 3 {
		t.Errorf("denied = %#v, want 3 entries", denied)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "secret.txt")); string(b) != "TOP SECRET" {
		t.Error("secret file was modified")
	}
}

func TestSafeReadRejectsSymlinkEscape(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "ws")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("TOP SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	if _, err := safeReadPath(root, "link/secret.txt"); err == nil {
		t.Fatal("reading through a symlink outside the workspace must fail")
	}
	if _, err := safeWritePath(root, "link/secret.txt"); err == nil {
		t.Fatal("writing through a symlink outside the workspace must fail")
	}
}

func TestRuntimeBudgetStopsInfiniteLoop(t *testing.T) {
	rt := newTestRuntime(t, NewPermissions(nil), HostEnv{}, 80*time.Millisecond)
	err := rt.activate(`
		local oen = require("oen")
		oen.commands.register("fixture-rt.loop", function()
			while true do end
		end)
	`, "main.lua")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err = rt.callCommand("fixture-rt.loop")
	elapsed := time.Since(start)
	if !errors.Is(err, ErrBudget) {
		t.Fatalf("error = %v, want ErrBudget", err)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("budget took too long: %v", elapsed)
	}
}

func TestRuntimeLuaErrorsAreIsolated(t *testing.T) {
	var outputs []string
	rt := newTestRuntime(t, NewPermissions(nil), HostEnv{Output: func(s string) { outputs = append(outputs, s) }}, 0)
	err := rt.activate(`
		local oen = require("oen")
		oen.commands.register("fixture-rt.a", function() error("boom") end)
		oen.commands.register("fixture-rt.b", function() oen.log("still alive") end)
	`, "main.lua")
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.callCommand("fixture-rt.a"); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("error = %v, want boom", err)
	}
	if err := rt.callCommand("fixture-rt.b"); err != nil {
		t.Fatalf("runtime unusable after a Lua error: %v", err)
	}
	if len(outputs) != 1 || outputs[0] != "still alive" {
		t.Errorf("outputs = %#v", outputs)
	}
}

func TestRuntimeStorageRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plugin-data", "fixture-rt", "storage.json")
	store := NewFileStorage(path)
	if _, ok := store.Get("count"); ok {
		t.Fatal("empty storage returned a value")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("storage file should not exist before first write: %v", err)
	}
	rt := newTestRuntime(t, NewPermissions(nil), HostEnv{Storage: store}, 0)
	err := rt.activate(`
		local oen = require("oen")
		oen.commands.register("fixture-rt.a", function()
			local n = tonumber(oen.storage.get("count") or "0") + 1
			oen.storage.set("count", tostring(n))
			assert(oen.storage.get("count") == tostring(n))
			assert(oen.storage.get("missing") == nil)
		end)
	`, "main.lua")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := rt.callCommand("fixture-rt.a"); err != nil {
			t.Fatal(err)
		}
	}
	count, ok := store.Get("count")
	if !ok || count != "2" {
		t.Fatalf("count = %q, %v", count, ok)
	}
	reloaded := NewFileStorage(path)
	if count, ok := reloaded.Get("count"); !ok || count != "2" {
		t.Fatalf("reloaded count = %q, %v", count, ok)
	}
}

func TestCleanRelPath(t *testing.T) {
	valid := map[string]string{
		"a.txt":            "a.txt",
		"src/main.go":      "src/main.go",
		`src\main.go`:      "src/main.go",
		"src/./deep/x.txt": "src/deep/x.txt",
		"src/../a.txt":     "a.txt",
	}
	for in, want := range valid {
		if got, ok := cleanRelPath(in); !ok || got != want {
			t.Errorf("cleanRelPath(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", ".", "..", "../x", "a/../../x", "/abs", `\abs`, "C:/x", "a\x00b"} {
		if got, ok := cleanRelPath(in); ok {
			t.Errorf("cleanRelPath(%q) = %q, want rejected", in, got)
		}
	}
}
