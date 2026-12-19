package plugin

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// installFixtures copies fixture plugin directories into configDir/plugins.
func installFixtures(t *testing.T, configDir string, names ...string) {
	t.Helper()
	for _, name := range names {
		src := filepath.Join("testdata", "plugins", name)
		dst := filepath.Join(configDir, "plugins", name)
		if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
			t.Fatalf("install fixture %s: %v", name, err)
		}
	}
}

func channelTexts(o *OutputStore, channel string) []string {
	lines := o.Channel(channel)
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.Text)
	}
	return out
}

func newManager(t *testing.T, opts ManagerOptions) *Manager {
	t.Helper()
	m := NewManager(opts)
	t.Cleanup(m.Close)
	return m
}

func TestManagerLoadsDeclarativePluginsAndUnregistersOnDisable(t *testing.T) {
	configDir := t.TempDir()
	installFixtures(t, configDir, "fixture-hello", "fixture-theme", "fixture-locale", "fixture-view")
	mgr := newManager(t, ManagerOptions{ConfigDir: configDir})
	if warnings := mgr.Refresh(); len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}

	infos := mgr.Plugins()
	if len(infos) != 4 {
		t.Fatalf("plugins = %+v", infos)
	}
	byID := map[string]PluginInfo{}
	for _, info := range infos {
		byID[info.ID] = info
	}
	if hi := byID["fixture-hello"]; hi.Status != StatusActive || !hi.Activated || !hi.Registered || hi.Source != SourceUser {
		t.Errorf("fixture-hello = %+v", hi)
	}
	if th := byID["fixture-theme"]; th.Status != StatusActive || th.Activated || !th.Registered {
		t.Errorf("fixture-theme = %+v", th)
	}
	if lc := byID["fixture-locale"]; lc.Status != StatusActive || lc.Activated {
		t.Errorf("fixture-locale = %+v", lc)
	}
	if vw := byID["fixture-view"]; vw.Status != StatusInactive || vw.Activated || !vw.Registered {
		t.Errorf("fixture-view = %+v", vw)
	}

	reg := mgr.Registry()
	if len(reg.Commands()) != 2 || len(reg.Themes()) != 2 || len(reg.Locales()) != 1 || len(reg.Views()) != 1 || len(reg.StatusItems()) != 1 {
		t.Fatalf("registry state: commands=%v themes=%v locales=%v views=%v status=%v",
			reg.Commands(), reg.Themes(), reg.Locales(), reg.Views(), reg.StatusItems())
	}

	// Startup plugin: storage counter and output/notify work across calls.
	for i := 0; i < 2; i++ {
		handled, err := mgr.ExecuteCommand("fixture-hello.hello")
		if !handled || err != nil {
			t.Fatalf("hello run %d: handled=%v err=%v", i+1, handled, err)
		}
	}
	wantOut := []string{"hello run 1", "Hello from Fixture Hello", "hello run 2", "Hello from Fixture Hello"}
	if got := channelTexts(mgr.Output(), "fixture-hello"); !equalStrings(got, wantOut) {
		t.Errorf("hello output = %#v, want %#v", got, wantOut)
	}
	store := NewFileStorage(filepath.Join(configDir, "plugin-data", "fixture-hello", "storage.json"))
	if runs, ok := store.Get("runs"); !ok || runs != "2" {
		t.Errorf("stored runs = %q, %v", runs, ok)
	}

	// Lazy plugin: a view event activates it without executing its command.
	mgr.Trigger("onView:fixture-view.panel")
	if info, _ := mgr.Plugin("fixture-view"); info.Status != StatusActive || !info.Activated {
		t.Errorf("fixture-view after Trigger = %+v", info)
	}

	// Disabling a onStartup plugin removes its contributions and closes its runtime.
	if err := mgr.Disable("fixture-hello"); err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Command("fixture-hello.hello"); ok {
		t.Error("disabled plugin command still registered")
	}
	if info, _ := mgr.Plugin("fixture-hello"); info.Status != StatusDisabled || info.Enabled || info.Registered || info.Activated {
		t.Errorf("fixture-hello after Disable = %+v", info)
	}
	if handled, _ := mgr.ExecuteCommand("fixture-hello.hello"); handled {
		t.Error("disabled plugin command must not execute")
	}

	// Disabling a declarative plugin removes its themes immediately.
	if err := mgr.Disable("fixture-theme"); err != nil {
		t.Fatal(err)
	}
	if len(reg.Themes()) != 0 {
		t.Errorf("themes after disabling theme plugin = %v", reg.Themes())
	}
	if len(reg.Locales()) != 1 {
		t.Error("other plugin's locale was removed")
	}

	// Disabling a view plugin removes view, status item and command together.
	if err := mgr.Disable("fixture-view"); err != nil {
		t.Fatal(err)
	}
	if len(reg.Views()) != 0 || len(reg.StatusItems()) != 0 {
		t.Errorf("views=%v status=%v after disabling fixture-view", reg.Views(), reg.StatusItems())
	}
	if _, ok := reg.Command("fixture-view.open"); ok {
		t.Error("fixture-view command still registered")
	}

	// Persisted state survives a fresh manager.
	mgr2 := newManager(t, ManagerOptions{ConfigDir: configDir})
	mgr2.Refresh()
	if info, _ := mgr2.Plugin("fixture-theme"); info.Status != StatusDisabled || info.Enabled {
		t.Errorf("fixture-theme after restart = %+v", info)
	}
	if info, _ := mgr2.Plugin("fixture-hello"); info.Status != StatusDisabled {
		t.Errorf("fixture-hello after restart = %+v", info)
	}
	if info, _ := mgr2.Plugin("fixture-locale"); info.Status != StatusActive {
		t.Errorf("fixture-locale after restart = %+v", info)
	}

	// Re-enabling a previously approved (no permission) plugin restores it.
	if err := mgr.Enable("fixture-theme"); err != nil {
		t.Fatal(err)
	}
	if len(mgr.Registry().Themes()) != 2 {
		t.Errorf("themes after Enable = %v", mgr.Registry().Themes())
	}
}

func TestManagerApprovalFlowAndPersistence(t *testing.T) {
	configDir := t.TempDir()
	workspace := t.TempDir()
	installFixtures(t, configDir, "fixture-scoped")
	mgr := newManager(t, ManagerOptions{ConfigDir: configDir, Workspace: workspace})
	mgr.Refresh()

	info, _ := mgr.Plugin("fixture-scoped")
	if info.Status != StatusPendingApproval || info.Registered || !info.NeedsApproval {
		t.Fatalf("pending plugin info = %+v", info)
	}
	req := mgr.NextApproval()
	if req == nil || req.ID != "fixture-scoped" || len(req.Permissions) != 2 {
		t.Fatalf("NextApproval = %+v", req)
	}
	if req.Permissions[0].Key != "workspace.read" || req.Permissions[0].Scope != "allowed" || req.Permissions[0].Description == "" {
		t.Errorf("first permission = %+v", req.Permissions[0])
	}
	if req.Permissions[1].Key != "workspace.write" || req.Permissions[1].Scope != "allowed" {
		t.Errorf("second permission = %+v", req.Permissions[1])
	}
	if _, ok := mgr.Registry().Command("fixture-scoped.roundtrip"); ok {
		t.Fatal("pending plugin command must not be registered before approval")
	}

	if err := mgr.Approve("fixture-scoped"); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if mgr.NextApproval() != nil {
		t.Error("approval queue should be empty after Approve")
	}
	info, _ = mgr.Plugin("fixture-scoped")
	if info.Status != StatusInactive || !info.Registered || !info.Approved || !info.Enabled {
		t.Fatalf("approved plugin info = %+v", info)
	}
	if _, ok := mgr.Registry().Command("fixture-scoped.roundtrip"); !ok {
		t.Fatal("approved plugin command should be registered")
	}

	// Scoped access works inside "allowed" and is denied outside it.
	if err := os.MkdirAll(filepath.Join(workspace, "allowed"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "allowed", "in.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "secret.txt"), []byte("TOP SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	if handled, err := mgr.ExecuteCommand("fixture-scoped.roundtrip"); !handled || err != nil {
		t.Fatalf("roundtrip: handled=%v err=%v", handled, err)
	}
	if data, err := os.ReadFile(filepath.Join(workspace, "allowed", "out.txt")); err != nil || string(data) != "HELLO" {
		t.Errorf("out.txt = %q, %v", data, err)
	}
	if handled, err := mgr.ExecuteCommand("fixture-scoped.steal"); !handled || err != nil {
		t.Fatalf("steal command should handle denial itself: handled=%v err=%v", handled, err)
	}
	joined := strings.Join(channelTexts(mgr.Output(), "fixture-scoped"), "\n")
	if !strings.Contains(joined, "secret denied") || !strings.Contains(joined, "permission denied: workspace.read (secret.txt)") {
		t.Errorf("plugin output = %q", joined)
	}
	if strings.Contains(joined, "TOP SECRET") {
		t.Error("secret content leaked into output")
	}

	// A fresh manager reuses the persisted approval without prompting.
	mgr2 := newManager(t, ManagerOptions{ConfigDir: configDir, Workspace: workspace})
	mgr2.Refresh()
	if mgr2.NextApproval() != nil {
		t.Error("persisted approval should not prompt again")
	}
	if info, _ := mgr2.Plugin("fixture-scoped"); info.Status != StatusInactive || !info.Registered {
		t.Errorf("restarted plugin = %+v", info)
	}

	// Expanding permissions forces a new approval round.
	manifestPath := filepath.Join(configDir, "plugins", "fixture-scoped", "plugin.json")
	var raw map[string]any
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	raw["permissions"].(map[string]any)["editor.read"] = true
	data, _ = json.Marshal(raw)
	if err := os.WriteFile(manifestPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	mgr2.Refresh()
	info, _ = mgr2.Plugin("fixture-scoped")
	if info.Status != StatusPendingApproval || !info.NeedsApproval {
		t.Fatalf("expanded permissions should prompt again: %+v", info)
	}
	if _, ok := mgr2.Registry().Command("fixture-scoped.roundtrip"); ok {
		t.Error("command must be unregistered while re-approval is pending")
	}
	if req := mgr2.NextApproval(); req == nil || len(req.Permissions) != 3 {
		t.Fatalf("re-approval request = %+v", req)
	}
	if err := mgr2.Approve("fixture-scoped"); err != nil {
		t.Fatal(err)
	}
	st, err := LoadState(filepath.Join(configDir, "plugins.json"))
	if err != nil {
		t.Fatal(err)
	}
	if ps := st.Plugins["fixture-scoped"]; ps == nil || !ps.Granted.Has("editor.read") || !ps.Granted.Has("workspace.read") {
		t.Errorf("persisted grants = %+v", st.Plugins["fixture-scoped"])
	}
}

func TestManagerDenyDisablesUntilReenabled(t *testing.T) {
	configDir := t.TempDir()
	installFixtures(t, configDir, "fixture-scoped")
	mgr := newManager(t, ManagerOptions{ConfigDir: configDir})
	mgr.Refresh()
	if mgr.NextApproval() == nil {
		t.Fatal("expected a pending approval")
	}
	if err := mgr.Deny("fixture-scoped"); err != nil {
		t.Fatal(err)
	}
	if mgr.NextApproval() != nil {
		t.Error("denied plugin should leave the approval queue")
	}
	info, _ := mgr.Plugin("fixture-scoped")
	if info.Status != StatusDisabled || info.Enabled || info.Approved || info.Registered || !info.NeedsApproval {
		t.Fatalf("denied plugin info = %+v", info)
	}
	if _, ok := mgr.Registry().Command("fixture-scoped.roundtrip"); ok {
		t.Error("denied plugin must not register commands")
	}
	// Re-enabling asks for approval again instead of loading silently.
	if err := mgr.Enable("fixture-scoped"); err != nil {
		t.Fatal(err)
	}
	info, _ = mgr.Plugin("fixture-scoped")
	if info.Status != StatusPendingApproval || mgr.NextApproval() == nil {
		t.Fatalf("re-enabled plugin should be pending approval: %+v", info)
	}
	if _, ok := mgr.Registry().Command("fixture-scoped.roundtrip"); ok {
		t.Error("command registered before approval")
	}
	if err := mgr.Approve("fixture-scoped"); err != nil {
		t.Fatal(err)
	}
	if _, ok := mgr.Registry().Command("fixture-scoped.roundtrip"); !ok {
		t.Error("command missing after approval")
	}
}

func TestManagerLazyActivationOnCommand(t *testing.T) {
	configDir := t.TempDir()
	installFixtures(t, configDir, "fixture-lazy")
	mgr := newManager(t, ManagerOptions{ConfigDir: configDir})
	mgr.Refresh()

	info, _ := mgr.Plugin("fixture-lazy")
	if info.Status != StatusInactive || info.Activated || !info.Registered {
		t.Fatalf("lazy plugin before use = %+v", info)
	}
	if _, ok := mgr.Registry().Command("fixture-lazy.ping"); !ok {
		t.Fatal("lazy command should be registered in the palette before activation")
	}
	if got := channelTexts(mgr.Output(), "fixture-lazy"); len(got) != 0 {
		t.Fatalf("lazy plugin ran before activation: %v", got)
	}

	handled, err := mgr.ExecuteCommand("fixture-lazy.ping")
	if !handled || err != nil {
		t.Fatalf("ping: handled=%v err=%v", handled, err)
	}
	info, _ = mgr.Plugin("fixture-lazy")
	if info.Status != StatusActive || !info.Activated {
		t.Fatalf("lazy plugin after use = %+v", info)
	}
	if got := channelTexts(mgr.Output(), "fixture-lazy"); !equalStrings(got, []string{"lazy activated", "pong"}) {
		t.Fatalf("lazy output = %#v", got)
	}

	// Second call must not run the entry script again.
	if handled, err := mgr.ExecuteCommand("fixture-lazy.ping"); !handled || err != nil {
		t.Fatalf("second ping: handled=%v err=%v", handled, err)
	}
	if got := channelTexts(mgr.Output(), "fixture-lazy"); !equalStrings(got, []string{"lazy activated", "pong", "pong"}) {
		t.Fatalf("lazy output after second call = %#v", got)
	}
}

func TestManagerDeniesUnpermittedAccessAndAutoDisables(t *testing.T) {
	configDir := t.TempDir()
	workspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(workspace, "secret.txt"), []byte("TOP SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	installFixtures(t, configDir, "fixture-evil")
	mgr := newManager(t, ManagerOptions{ConfigDir: configDir, Workspace: workspace})
	mgr.Refresh()

	for attempt := 1; attempt <= 3; attempt++ {
		handled, err := mgr.ExecuteCommand("fixture-evil.read")
		if !handled || err == nil || !strings.Contains(err.Error(), "permission denied: workspace.read") {
			t.Fatalf("attempt %d: handled=%v err=%v", attempt, handled, err)
		}
	}
	info, _ := mgr.Plugin("fixture-evil")
	if info.Status != StatusDisabled || info.Enabled || info.Failures != 3 {
		t.Fatalf("evil plugin after repeated denials = %+v", info)
	}
	if _, ok := mgr.Registry().Command("fixture-evil.read"); ok {
		t.Error("auto-disabled plugin command is still registered")
	}
	pluginLog := strings.Join(channelTexts(mgr.Output(), "fixture-evil"), "\n")
	if !strings.Contains(pluginLog, "permission denied: workspace.read (secret.txt)") {
		t.Errorf("denial not recorded in plugin output: %q", pluginLog)
	}
	if strings.Contains(pluginLog, "TOP SECRET") || strings.Contains(pluginLog, "stolen") {
		t.Errorf("secret leaked into output: %q", pluginLog)
	}
	hostLog := strings.Join(channelTexts(mgr.Output(), "plugins"), "\n")
	if !strings.Contains(hostLog, "disabled after 3 consecutive failures") {
		t.Errorf("auto-disable note missing: %q", hostLog)
	}
}

func TestManagerCrashPluginDoesNotAffectOthers(t *testing.T) {
	configDir := t.TempDir()
	installFixtures(t, configDir, "fixture-crash", "fixture-hello")
	mgr := newManager(t, ManagerOptions{ConfigDir: configDir})
	mgr.Refresh()

	handled, err := mgr.ExecuteCommand("fixture-crash.boom")
	if !handled || err == nil || !strings.Contains(err.Error(), "activation exploded") {
		t.Fatalf("crash command: handled=%v err=%v", handled, err)
	}
	info, _ := mgr.Plugin("fixture-crash")
	if info.Status != StatusError || info.Activated || !info.Registered || info.Err == "" {
		t.Fatalf("crashed plugin info = %+v", info)
	}
	if log := strings.Join(channelTexts(mgr.Output(), "fixture-crash"), "\n"); !strings.Contains(log, "activation exploded") {
		t.Errorf("crash not logged: %q", log)
	}

	// The healthy plugin must keep working after another plugin crashed.
	if handled, err := mgr.ExecuteCommand("fixture-hello.hello"); !handled || err != nil {
		t.Fatalf("hello after crash: handled=%v err=%v", handled, err)
	}

	// Two more failed attempts reach the failure threshold and disable it.
	for i := 0; i < 2; i++ {
		if _, err := mgr.ExecuteCommand("fixture-crash.boom"); err == nil {
			t.Fatal("expected the crash command to keep failing")
		}
	}
	info, _ = mgr.Plugin("fixture-crash")
	if info.Status != StatusDisabled || info.Enabled {
		t.Fatalf("crashing plugin should be auto-disabled: %+v", info)
	}
	if _, ok := mgr.Registry().Command("fixture-crash.boom"); ok {
		t.Error("auto-disabled crash plugin command still registered")
	}
	if handled, err := mgr.ExecuteCommand("fixture-hello.hello"); !handled || err != nil {
		t.Fatalf("hello after auto-disable: handled=%v err=%v", handled, err)
	}
}

func TestManagerBudgetExceededDisablesPlugin(t *testing.T) {
	configDir := t.TempDir()
	manifest := `{
      "id": "fixture-loop", "name": "Loop", "version": "1.0.0", "main": "main.lua",
      "contributes": { "commands": [{ "id": "fixture-loop.spin", "title": "Spin" }] },
      "permissions": {}
    }`
	mainLua := `local oen = require("oen")
oen.commands.register("fixture-loop.spin", function() while true do end end)`
	writePlugin(t, filepath.Join(configDir, "plugins"), "fixture-loop", manifest, map[string]string{"main.lua": mainLua})
	mgr := newManager(t, ManagerOptions{ConfigDir: configDir, Budget: 60 * time.Millisecond})
	mgr.Refresh()
	start := time.Now()
	handled, err := mgr.ExecuteCommand("fixture-loop.spin")
	if !handled || !errors.Is(err, ErrBudget) {
		t.Fatalf("spin: handled=%v err=%v", handled, err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("budget enforcement took %v", elapsed)
	}
	info, _ := mgr.Plugin("fixture-loop")
	if info.Status != StatusDisabled || info.Enabled {
		t.Fatalf("runaway plugin should be disabled immediately: %+v", info)
	}
	if _, ok := mgr.Registry().Command("fixture-loop.spin"); ok {
		t.Error("runaway plugin command still registered")
	}
}

func TestManagerSafeModeLoadsNothing(t *testing.T) {
	configDir := t.TempDir()
	installFixtures(t, configDir, "fixture-hello", "fixture-theme")
	mgr := newManager(t, ManagerOptions{ConfigDir: configDir, SafeMode: true})
	if warnings := mgr.Refresh(); len(warnings) != 0 {
		t.Fatalf("safe mode warnings = %v", warnings)
	}
	if got := mgr.Plugins(); len(got) != 0 {
		t.Fatalf("safe mode plugins = %+v", got)
	}
	if len(mgr.Registry().Commands()) != 0 || len(mgr.Registry().Themes()) != 0 {
		t.Fatal("safe mode registry should be empty")
	}
	if _, err := os.Stat(filepath.Join(configDir, "plugins.json")); !errors.Is(err, os.ErrNotExist) {
		t.Error("safe mode should not write plugins.json")
	}
	if log := strings.Join(channelTexts(mgr.Output(), "plugins"), "\n"); !strings.Contains(log, "safe mode") {
		t.Errorf("safe mode note missing: %q", log)
	}
}

func TestManagerRecoversFromCorruptStateFile(t *testing.T) {
	configDir := t.TempDir()
	installFixtures(t, configDir, "fixture-hello")
	statePath := filepath.Join(configDir, "plugins.json")
	if err := os.WriteFile(statePath, []byte("{not valid"), 0o644); err != nil {
		t.Fatal(err)
	}
	mgr := newManager(t, ManagerOptions{ConfigDir: configDir})
	warnings := mgr.Refresh()
	if len(warnings) == 0 || !strings.Contains(strings.Join(warnings, "\n"), "unreadable") {
		t.Fatalf("warnings = %v", warnings)
	}
	if _, err := os.Stat(BackupsPath(statePath)); err != nil {
		t.Errorf("backup file missing: %v", err)
	}
	backup, _ := os.ReadFile(BackupsPath(statePath))
	if string(backup) != "{not valid" {
		t.Errorf("backup content = %q", backup)
	}
	if info, _ := mgr.Plugin("fixture-hello"); info.Status != StatusActive {
		t.Fatalf("plugin should load with a fresh state: %+v", info)
	}
	if _, err := LoadState(statePath); err != nil {
		t.Errorf("state file was not rewritten: %v", err)
	}
}

func TestManagerBuiltinPluginsArePreApproved(t *testing.T) {
	builtin := fstest.MapFS{
		"oen.demo/plugin.json": {Data: []byte(`{
          "id": "oen.demo", "name": "Builtin Demo", "version": "1.0.0", "main": "main.lua",
          "activationEvents": ["onStartup"],
          "contributes": { "commands": [{ "id": "oen.demo.cmd", "title": "Demo" }] },
          "permissions": { "editor.read": true }
        }`)},
		"oen.demo/main.lua": {Data: []byte(`local oen = require("oen")
oen.commands.register("oen.demo.cmd", function() oen.log("builtin ran") end)`)},
	}
	mgr := newManager(t, ManagerOptions{ConfigDir: t.TempDir(), Builtin: builtin})
	if warnings := mgr.Refresh(); len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
	info, ok := mgr.Plugin("oen.demo")
	if !ok || info.Source != SourceBuiltin || info.Status != StatusActive || !info.Activated || !info.Approved || !info.Enabled {
		t.Fatalf("builtin info = %+v", info)
	}
	if info.NeedsApproval {
		t.Error("builtin plugin should be pre-approved on first sight")
	}
	if handled, err := mgr.ExecuteCommand("oen.demo.cmd"); !handled || err != nil {
		t.Fatalf("builtin command: handled=%v err=%v", handled, err)
	}
	if got := channelTexts(mgr.Output(), "oen.demo"); !equalStrings(got, []string{"builtin ran"}) {
		t.Errorf("builtin output = %#v", got)
	}
}

func TestManagerRespectsWorkspaceTrust(t *testing.T) {
	workspace := t.TempDir()
	manifest := `{"id": "ws-plugin", "name": "Workspace Plugin", "version": "1.0.0", "contributes": {"commands": [{"id": "ws-plugin.cmd", "title": "WS"}]}, "permissions": {}}`
	writePlugin(t, filepath.Join(workspace, ".oen", "plugins"), "ws-plugin", manifest, nil)

	mgr := newManager(t, ManagerOptions{ConfigDir: t.TempDir(), Workspace: workspace})
	warnings := mgr.Refresh()
	if !strings.Contains(strings.Join(warnings, "\n"), "disabled until the workspace is trusted") {
		t.Fatalf("warnings = %v", warnings)
	}
	if _, ok := mgr.Plugin("ws-plugin"); ok {
		t.Error("untrusted workspace plugin must not be loaded")
	}

	trusted := newManager(t, ManagerOptions{ConfigDir: t.TempDir(), Workspace: workspace, TrustWorkspace: true})
	trusted.Refresh()
	info, ok := trusted.Plugin("ws-plugin")
	if !ok || info.Source != SourceWorkspace || info.Status != StatusActive {
		t.Fatalf("trusted workspace plugin = %+v, ok=%v", info, ok)
	}
}

func TestManagerLuaCanExecuteDeclaredCommand(t *testing.T) {
	configDir := t.TempDir()
	manifest := `{
      "id": "fixture-exec", "name": "Exec", "version": "1.0.0", "main": "main.lua",
      "contributes": { "commands": [
        { "id": "fixture-exec.a", "title": "A" },
        { "id": "fixture-exec.b", "title": "B" }
      ] },
      "permissions": {}
    }`
	mainLua := `local oen = require("oen")
oen.commands.register("fixture-exec.a", function()
  oen.log("a start")
  oen.commands.execute("fixture-exec.b")
  oen.log("a end")
end)
oen.commands.register("fixture-exec.b", function() oen.log("b ran") end)`
	writePlugin(t, filepath.Join(configDir, "plugins"), "fixture-exec", manifest, map[string]string{"main.lua": mainLua})
	mgr := newManager(t, ManagerOptions{ConfigDir: configDir})
	mgr.Refresh()
	if handled, err := mgr.ExecuteCommand("fixture-exec.a"); !handled || err != nil {
		t.Fatalf("exec: handled=%v err=%v", handled, err)
	}
	if got := channelTexts(mgr.Output(), "fixture-exec"); !equalStrings(got, []string{"a start", "b ran", "a end"}) {
		t.Fatalf("exec output = %#v", got)
	}
}

func TestOutputStoreBoundsAndChannels(t *testing.T) {
	o := NewOutputStore(3)
	for _, text := range []string{"a1", "b1", "a2", "b2"} {
		channel := "a"
		if text[0] == 'b' {
			channel = "b"
		}
		o.Add(OutputLine{Channel: channel, Text: text})
	}
	lines := o.Lines()
	if len(lines) != 3 || lines[0].Text != "b1" || lines[2].Text != "b2" {
		t.Fatalf("lines = %+v", lines)
	}
	if got := channelTexts(o, "b"); !equalStrings(got, []string{"b1", "b2"}) {
		t.Errorf("channel b = %v", got)
	}
	if got := o.Channels(); !equalStrings(got, []string{"a", "b"}) {
		t.Errorf("channels = %v", got)
	}
	if lines[0].Level != "info" || lines[0].At.IsZero() {
		t.Errorf("line defaults = %+v", lines[0])
	}
	o.Clear()
	if len(o.Lines()) != 0 || len(o.Channels()) != 0 {
		t.Error("Clear did not empty the store")
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
