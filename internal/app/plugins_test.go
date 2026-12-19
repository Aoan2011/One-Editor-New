package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/plugin"
)

// installAppFixture copies a plugin fixture from the plugin package testdata
// into the app's config plugin directory.
func installAppFixture(t *testing.T, configDir, name string) {
	t.Helper()
	src := filepath.Join("..", "plugin", "testdata", "plugins", name)
	dst := filepath.Join(configDir, "plugins", name)
	if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
		t.Fatalf("install fixture %s: %v", name, err)
	}
}

func mustWriteFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newPluginApp builds a headless app with the given fixtures installed into a
// temporary OEN_CONFIG_DIR and a small workspace containing allowed/in.txt,
// secret.txt and README.md.
func newPluginApp(t *testing.T, opts Options, fixtures ...string) (*App, string, string) {
	t.Helper()
	configDir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", configDir)
	for _, name := range fixtures {
		installAppFixture(t, configDir, name)
	}
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "allowed", "in.txt"), "hello")
	mustWriteFile(t, filepath.Join(root, "secret.txt"), "TOP SECRET")
	mustWriteFile(t, filepath.Join(root, "README.md"), "# demo\n")

	cfg := config.Default()
	cfg.LSP = map[string]string{} // keep language servers out of the plugin UI tests
	a := NewWithOptions(nil, cfg, root, opts)
	t.Cleanup(a.CloseLSP)
	t.Cleanup(a.ClosePlugins)
	now := time.Unix(1700000000, 0)
	a.now = func() time.Time {
		now = now.Add(10 * time.Millisecond)
		return now
	}
	return a, root, configDir
}

func paletteLabels(a *App) []string {
	if a.palette == nil {
		return nil
	}
	labels := make([]string, 0, len(a.palette.Items))
	for _, it := range a.palette.Items {
		labels = append(labels, it.Label)
	}
	return labels
}

func hasLabel(labels []string, want string) bool {
	for _, l := range labels {
		if l == want {
			return true
		}
	}
	return false
}

// runPaletteItem selects the item with the exact label and presses Enter.
func runPaletteItem(a *App, label string) bool {
	if a.palette == nil {
		return false
	}
	for i, it := range a.palette.Items {
		if it.Label == label {
			a.palette.Sel = i
			a.handleKey(key(tcell.KeyEnter, 0))
			return true
		}
	}
	return false
}

func outputTexts(o *plugin.OutputStore, channel string) []string {
	lines := o.Channel(channel)
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.Text)
	}
	return out
}

func TestPluginApprovalDialogThenPaletteRunsCommands(t *testing.T) {
	a, root, _ := newPluginApp(t, Options{}, "fixture-hello", "fixture-scoped")
	req := a.pendingApproval()
	if req == nil || req.ID != "fixture-scoped" {
		t.Fatalf("pending approval = %+v", req)
	}

	rows := renderRows(a, 120, 34)
	out := dump(rows)
	for _, want := range []string{
		"Allow plugin permissions?",
		"Fixture Scoped",
		"workspace.read [allowed]",
		"workspace.write [allowed]",
		"[Enter / y] Allow",
		"[Esc / n] Deny",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("approval dialog missing %q\n%s", want, out)
		}
	}

	// The dialog is modal: global shortcuts and palette keys are ignored.
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("c"))
	if a.palette != nil || a.whichKey != nil {
		t.Fatal("modal approval dialog must block other shortcuts")
	}

	// Enter approves: the plugin registers its commands but stays lazy.
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.pendingApproval() != nil {
		t.Fatal("approval dialog should close after approving")
	}
	info, _ := a.plugins.Plugin("fixture-scoped")
	if info.Status != plugin.StatusInactive || !info.Registered || !info.Approved {
		t.Fatalf("after approval = %+v", info)
	}

	// The command palette lists core commands, plugin management and plugin commands.
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("c"))
	if a.palette == nil || a.palette.Kind != "commands" {
		t.Fatalf("palette = %+v", a.palette)
	}
	labels := paletteLabels(a)
	for _, want := range []string{"Fixture: Hello", "Fixture: Roundtrip", "Plugins: Show Output", "Plugins: Reload Plugins"} {
		if !hasLabel(labels, want) {
			t.Fatalf("command palette missing %q: %v", want, labels)
		}
	}
	// Run Fixture: Roundtrip (scoped workspace read/write, lazy activation).
	typeText(a, "Roundtrip")
	if len(a.palette.Items) != 1 || a.palette.Items[0].Label != "Fixture: Roundtrip" {
		t.Fatalf("filtered palette = %v", paletteLabels(a))
	}
	rows = renderRows(a, 122, 36)
	if !strings.Contains(dump(rows), "Fixture: Roundtrip") {
		t.Fatalf("rendered palette missing plugin command\n%s", dump(rows))
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.palette != nil {
		t.Fatal("palette should close after running a command")
	}
	if data, err := os.ReadFile(filepath.Join(root, "allowed", "out.txt")); err != nil || string(data) != "HELLO" {
		t.Fatalf("out.txt = %q, %v", data, err)
	}
	info, _ = a.plugins.Plugin("fixture-scoped")
	if info.Status != plugin.StatusActive || !info.Activated {
		t.Fatalf("after running command = %+v", info)
	}
	if got := outputTexts(a.plugins.Output(), "fixture-scoped"); len(got) != 1 || got[0] != "roundtrip ok" {
		t.Fatalf("fixture-scoped output = %#v", got)
	}

	// Run Fixture: Hello (startup plugin, storage counter, notify).
	a.handleKey(key(tcell.KeyF1, 0))
	if a.palette == nil || a.palette.Kind != "commands" {
		t.Fatalf("F1 palette = %+v", a.palette)
	}
	typeText(a, "Hello")
	if !runPaletteItem(a, "Fixture: Hello") {
		t.Fatalf("Fixture: Hello not found in %v", paletteLabels(a))
	}
	if got := outputTexts(a.plugins.Output(), "fixture-hello"); len(got) == 0 || got[0] != "hello run 1" {
		t.Fatalf("fixture-hello output = %#v", got)
	}
	if !strings.Contains(a.toastText, "Hello from Fixture Hello") {
		t.Errorf("toast = %q", a.toastText)
	}
}

func TestPluginApprovalDenyHidesCommands(t *testing.T) {
	a, _, configDir := newPluginApp(t, Options{}, "fixture-scoped")
	if a.pendingApproval() == nil {
		t.Fatal("expected an approval prompt")
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.pendingApproval() != nil {
		t.Fatal("Escape should deny and close the dialog")
	}
	info, _ := a.plugins.Plugin("fixture-scoped")
	if info.Status != plugin.StatusDisabled || info.Enabled || info.Registered {
		t.Fatalf("after deny = %+v", info)
	}
	a.handleKey(key(tcell.KeyF1, 0))
	if a.palette == nil || a.palette.Kind != "commands" {
		t.Fatalf("F1 palette = %+v", a.palette)
	}
	for _, l := range paletteLabels(a) {
		if strings.Contains(l, "Roundtrip") || strings.Contains(l, "Steal") {
			t.Fatalf("denied plugin commands leaked into the palette: %v", paletteLabels(a))
		}
	}
	data, err := os.ReadFile(filepath.Join(configDir, "plugins.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"enabled": false`) || !strings.Contains(string(data), `"approved": false`) {
		t.Fatalf("plugins.json after deny = %s", data)
	}
}

func TestPluginCrashIsolatedAndOutputPalette(t *testing.T) {
	a, root, _ := newPluginApp(t, Options{}, "fixture-crash", "fixture-hello")
	if a.pendingApproval() != nil {
		t.Fatalf("permissionless fixtures should not prompt: %+v", a.pendingApproval())
	}

	// Run the crashing command from the command palette.
	a.handleKey(key(tcell.KeyF1, 0))
	typeText(a, "Boom")
	if !runPaletteItem(a, "Fixture: Boom") {
		t.Fatalf("Fixture: Boom missing from %v", paletteLabels(a))
	}
	if a.palette != nil {
		t.Fatal("palette should close after running the command")
	}
	if !strings.Contains(a.toastText, "activation exploded") {
		t.Errorf("toast after crash = %q", a.toastText)
	}
	info, _ := a.plugins.Plugin("fixture-crash")
	if info.Status != plugin.StatusError || info.Activated {
		t.Fatalf("crashed plugin = %+v", info)
	}

	// The editor stays fully responsive after the plugin failure.
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatalf("editor broken after plugin crash: %v", err)
	}
	a.handleKey(key(tcell.KeyEnd, 0))
	a.handleKey(runeKey("x"))
	rows := renderRows(a, 120, 30)
	if !strings.Contains(dump(rows), "# demox") {
		t.Fatalf("editor not responsive after plugin crash\n%s", dump(rows))
	}

	// A healthy plugin still executes.
	a.handleKey(key(tcell.KeyF1, 0))
	typeText(a, "Hello")
	if !runPaletteItem(a, "Fixture: Hello") {
		t.Fatalf("Fixture: Hello missing from %v", paletteLabels(a))
	}
	if got := outputTexts(a.plugins.Output(), "fixture-hello"); len(got) == 0 || got[0] != "hello run 1" {
		t.Fatalf("fixture-hello output = %#v", got)
	}

	// The output palette shows both the crash trace and the healthy log.
	a.handleKey(key(tcell.KeyF1, 0))
	typeText(a, "Show Output")
	if !runPaletteItem(a, "Plugins: Show Output") {
		t.Fatalf("Plugins: Show Output missing from %v", paletteLabels(a))
	}
	if a.palette == nil || a.palette.Title != "Plugin Output" {
		t.Fatalf("output palette = %+v", a.palette)
	}
	// Long lines are truncated on narrow screens, so check the full labels on
	// the palette items as well as the rendered frame.
	joined := strings.Join(paletteLabels(a), "\n")
	if !strings.Contains(joined, "activation exploded") || !strings.Contains(joined, "hello run 1") {
		t.Fatalf("output palette labels = %q", joined)
	}
	rows = renderRows(a, 120, 36)
	out := dump(rows)
	for _, want := range []string{"Plugin Output", "activation failed", "hello run 1", "fixture-crash", "fixture-hello"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output palette missing %q\n%s", want, out)
		}
	}
}

func TestSafeModeAppSkipsPlugins(t *testing.T) {
	a, _, _ := newPluginApp(t, Options{SafeMode: true}, "fixture-hello", "fixture-scoped")
	if a.pendingApproval() != nil {
		t.Fatal("safe mode must not prompt for permissions")
	}
	if got := a.plugins.Plugins(); len(got) != 0 {
		t.Fatalf("safe mode loaded plugins: %+v", got)
	}
	a.handleKey(key(tcell.KeyF1, 0))
	if a.palette == nil {
		t.Fatal("command palette should still open in safe mode")
	}
	labels := paletteLabels(a)
	for _, l := range labels {
		if strings.HasPrefix(l, "Fixture:") {
			t.Fatalf("safe mode palette leaked plugin command %q", l)
		}
	}
	if !hasLabel(labels, "Plugins: Show Output") || !hasLabel(labels, "Save File") {
		t.Errorf("core and plugin management commands missing in safe mode: %v", labels)
	}
	// Basic editing remains available.
	a.handleKey(key(tcell.KeyEscape, 0))
	a.handleKey(key(tcell.KeyCtrlN, tcell.ModCtrl))
	a.handleKey(runeKey("a"))
	rows := renderRows(a, 120, 30)
	if !strings.Contains(dump(rows), "a") {
		t.Fatalf("editor not usable in safe mode\n%s", dump(rows))
	}
}

func TestReloadPluginsCommandPicksUpNewPlugin(t *testing.T) {
	a, _, configDir := newPluginApp(t, Options{})
	if len(a.plugins.Plugins()) != 0 {
		t.Fatalf("expected no plugins initially: %+v", a.plugins.Plugins())
	}
	// Install a plugin at runtime, then reload through the palette command.
	installAppFixture(t, configDir, "fixture-hello")
	a.handleKey(key(tcell.KeyF1, 0))
	typeText(a, "Reload Plugins")
	if !runPaletteItem(a, "Plugins: Reload Plugins") {
		t.Fatalf("Plugins: Reload Plugins missing from %v", paletteLabels(a))
	}
	if !strings.Contains(a.toastText, "Plugins reloaded") {
		t.Errorf("toast after reload = %q", a.toastText)
	}
	a.handleKey(key(tcell.KeyF1, 0))
	typeText(a, "Hello")
	if !runPaletteItem(a, "Fixture: Hello") {
		t.Fatalf("newly installed plugin command missing: %v", paletteLabels(a))
	}
	if got := outputTexts(a.plugins.Output(), "fixture-hello"); len(got) == 0 || got[0] != "hello run 1" {
		t.Fatalf("fixture-hello output after reload = %#v", got)
	}
}
