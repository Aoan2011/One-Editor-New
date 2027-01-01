package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/langtools"
)

func langToolsServerByID(t *testing.T, id string) langtools.Server {
	t.Helper()
	s, ok := langtools.Find(id)
	if !ok {
		t.Fatalf("catalog server %q missing", id)
	}
	return s
}

func outputText(a *App, channel string) string {
	store := a.outputStore()
	if store == nil {
		return ""
	}
	lines := store.Channel(channel)
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		out = append(out, ln.Text)
	}
	return strings.Join(out, "\n")
}

func TestLanguageToolsCatalogSidebarDetectionAndSettings(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.langToolsLookPath = func(bin string) (string, error) {
		switch bin {
		case "gopls", "gofmt", "dlv":
			return "/fake/" + bin, nil
		default:
			return "", errors.New("not found")
		}
	}
	a.langToolsDetected = nil
	a.showLanguageTools(langToolsModeLSP)
	if !a.sidebarVisible || a.sidebarView != sidebarLanguageTools || a.langToolsMode() != langToolsModeLSP {
		t.Fatalf("language tools sidebar not shown: vis=%v view=%q mode=%q", a.sidebarVisible, a.sidebarView, a.langToolsMode())
	}
	rows := a.langToolsRows()
	if len(rows) < 23 {
		t.Fatalf("LSP catalog rows = %d, want >= 23", len(rows))
	}
	if a.langToolsStatusSummary() == "" || !strings.Contains(a.langToolsStatusSummary(), "lsp") {
		t.Fatalf("summary = %q", a.langToolsStatusSummary())
	}
	out := dump(renderRows(a, 120, 34))
	for _, want := range []string{"LANGUAGE TOOLS", "LSP", "Formatters", "Debug", "Go (gopls)"} {
		if !strings.Contains(out, want) {
			t.Fatalf("Language Tools sidebar missing %q:\n%s", want, out)
		}
	}
	// Right-click on the gofmt-like first LSP row offers enable/copy/install.
	a.sideSel = 0
	renderCanvas(a, 120, 34)
	if len(a.geom.sideRowRects) == 0 {
		t.Fatal("no Language Tools row hit rects")
	}
	r0 := a.geom.sideRowRects[0]
	a.handleMouse(tcell.NewEventMouse(r0.X+4, r0.Y, tcell.Button3, tcell.ModNone))
	if a.menu == nil {
		t.Fatal("Language Tools row context menu did not open")
	}
	var labels []string
	for _, it := range a.menu.Items {
		if !it.Separator {
			labels = append(labels, it.Label)
		}
	}
	joined := strings.Join(labels, "|")
	for _, want := range []string{"Enable Server", "Copy Command", "Copy Install Instructions", "Open Install Page", "Rescan PATH"} {
		if !strings.Contains(joined, want) {
			t.Errorf("row menu missing %q: %s", want, joined)
		}
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.menu != nil {
		t.Fatal("Escape did not close row menu")
	}

	// Toggling Go writes a full lspServers entry to settings.json.
	gopls := langToolsServerByID(t, "gopls")
	if a.langToolsServerEnabled(gopls) {
		t.Fatal("fixture config has empty lsp map; gopls must start disabled")
	}
	if !a.toggleLanguageToolServer("gopls") {
		t.Fatal("toggle gopls failed")
	}
	if !a.langToolsServerEnabled(gopls) {
		t.Fatal("gopls should be enabled after toggle")
	}
	raw, err := os.ReadFile(filepath.Join(os.Getenv("OEN_CONFIG_DIR"), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	js := string(raw)
	for _, want := range []string{`"lspServers"`, `"id": "gopls"`, `"rootMarkers"`, `"initializationOptions"`, `"settings"`, `"inlayHints": true`} {
		if !strings.Contains(js, want) {
			t.Errorf("saved settings missing %s:\n%s", want, js)
		}
	}
	if !a.toggleLanguageToolServer("gopls") {
		t.Fatal("toggle gopls off failed")
	}
	if a.langToolsServerEnabled(gopls) {
		t.Fatal("gopls should be disabled after second toggle")
	}
	raw, _ = os.ReadFile(filepath.Join(os.Getenv("OEN_CONFIG_DIR"), "settings.json"))
	if strings.Contains(string(raw), `"id": "gopls"`) {
		t.Fatalf("disabled gopls still in settings:\n%s", string(raw))
	}

	// Formatters and debug adapter catalogs expose their entries.
	a.showLanguageTools(langToolsModeFormatters)
	if n := len(a.langToolsRows()); n < 5 {
		t.Fatalf("formatter rows = %d", n)
	}
	out = dump(renderRows(a, 120, 34))
	if !strings.Contains(out, "Formatters") || !strings.Contains(out, "gofmt") {
		t.Fatalf("formatter pane not rendered:\n%s", out)
	}
	a.showLanguageTools(langToolsModeDebug)
	if n := len(a.langToolsRows()); n < 5 {
		t.Fatalf("debug adapter rows = %d", n)
	}
	out = dump(renderRows(a, 120, 34))
	if !strings.Contains(out, "Delve") {
		t.Fatalf("debug adapter pane not rendered:\n%s", out)
	}
	// Keyboard: Tab cycles modes, r rescans without panicking.
	a.handleKey(runeKey("2"))
	if a.langToolsMode() != langToolsModeFormatters {
		t.Fatalf("key 2 did not switch to formatters: %q", a.langToolsMode())
	}
	a.handleKey(runeKey("3"))
	if a.langToolsMode() != langToolsModeDebug {
		t.Fatalf("key 3 did not switch to debug adapters: %q", a.langToolsMode())
	}
	a.handleKey(key(tcell.KeyTab, 0))
	if a.langToolsMode() != langToolsModeLSP {
		t.Fatalf("Tab cycle from debug -> %q", a.langToolsMode())
	}
	a.handleKey(runeKey("r"))
	if len(a.langToolsDetected) != 0 {
		t.Fatalf("r did not clear detection cache: %v", a.langToolsDetected)
	}

	// Formatter row context menu offers copy/open actions.
	a.showLanguageTools(langToolsModeFormatters)
	renderCanvas(a, 120, 34)
	r0 = a.geom.sideRowRects[0]
	a.handleMouse(tcell.NewEventMouse(r0.X+4, r0.Y, tcell.Button3, tcell.ModNone))
	if a.menu == nil || !strings.Contains(a.menu.Title, "Language Tools") {
		t.Fatalf("formatter row menu = %+v", a.menu)
	}
	foundCopy := false
	for _, it := range a.menu.Items {
		if it.Label == "Copy Command" {
			foundCopy = true
			it.Run()
		}
	}
	if !foundCopy {
		t.Fatal("formatter menu missing Copy Command")
	}
	if got := a.readClipboard(); !strings.Contains(got, "gofmt") {
		t.Fatalf("copied formatter command = %q", got)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
}

func TestLegacyLSPDisablePersistsBlankMapping(t *testing.T) {
	a, _ := newTestApp(t)
	cfg := config.Default()
	a.cfg = cfg
	a.langToolsLookPath = func(string) (string, error) { return "", errors.New("missing") }
	goServer := langToolsServerByID(t, "gopls")
	if !a.langToolsServerEnabled(goServer) {
		t.Fatal("default legacy lsp[go]=gopls should count as enabled")
	}
	if !a.toggleLanguageToolServer("gopls") {
		t.Fatal("disable gopls failed")
	}
	if a.cfg.LSP["go"] != "" {
		t.Fatalf("legacy lsp[go] = %q, want blank", a.cfg.LSP["go"])
	}
	reloaded := config.Load()
	if specs := reloaded.ServersForLanguage("go"); len(specs) != 0 {
		t.Fatalf("reloaded go servers = %+v, want none", specs)
	}
	if got := config.Default().ServersForLanguage("go"); len(got) != 1 {
		t.Fatalf("default config changed: %+v", got)
	}
}

func TestLSPCrashRecoveryRestartAndNotifications(t *testing.T) {
	root, mainPath := writeMultiLSPFixture(t)
	cfg := p6SingleServerConfig(t, root, "main.go")
	logPath := filepath.Join(root, "helper-starts.log")
	settingsLog := filepath.Join(root, "helper-settings.json")
	marker := filepath.Join(root, "crashed-once.marker")
	appendServerEnv(&cfg, "primary",
		"OEN_APP_LSP_HELPER_CRASH_ON=textDocument/hover",
		"OEN_APP_LSP_HELPER_CRASH_MARKER="+marker,
		"OEN_APP_LSP_HELPER_START_LOG="+logPath,
		"OEN_APP_LSP_HELPER_SETTINGS_LOG="+settingsLog,
	)
	cfg.LSPServers[0].Settings = map[string]any{"oenTest": map[string]any{"mode": "settings-check"}}
	cfg.LSPServers[0].InitializationOptions = map[string]any{"initOption": "yes"}
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	a.lspRestartDelay = 30 * time.Millisecond
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	tab := a.ActiveTab()
	if !pump(a, 10*time.Second, func() bool { return len(a.clientsForTab(tab)) == 1 }) {
		t.Fatalf("language server did not start: %+v", a.lspMgr)
	}
	// Settings are delivered via workspace/didChangeConfiguration.
	if !pump(a, 5*time.Second, func() bool {
		data, err := os.ReadFile(settingsLog)
		return err == nil && strings.Contains(string(data), "settings-check")
	}) {
		data, _ := os.ReadFile(settingsLog)
		t.Fatalf("settings notification not received: %q", string(data))
	}
	// First hover crashes the helper; the app notices, retires it, and
	// auto-restarts it once the crash marker prevents a second crash.
	_ = renderCanvas(a, 120, 34)
	a.requestHover()
	if !pump(a, 10*time.Second, func() bool {
		data, _ := os.ReadFile(logPath)
		return strings.Count(string(data), "start pid=") >= 2 &&
			len(a.clientsForTab(tab)) == 1 &&
			a.lspMgr.crashes[lspServerKey("go", "primary")] >= 1
	}) {
		data, _ := os.ReadFile(logPath)
		t.Fatalf("server did not auto-restart after crash: starts=%q mgr=%+v", string(data), a.lspMgr)
	}
	logText := outputText(a, outputChannelLSP)
	if !strings.Contains(logText, "disconnected") || !strings.Contains(logText, "restarting") {
		t.Fatalf("crash log missing disconnect/restart entries:\n%s", logText)
	}
	a.hover = nil
	a.requestHover()
	if !pump(a, 8*time.Second, func() bool {
		return a.hover != nil && strings.Contains(strings.Join(a.hover.Lines, "\n"), "p hover")
	}) {
		t.Fatalf("hover did not recover after automatic restart: %+v", a.hover)
	}

	// Manual restart palette lists the configured server and restarts it.
	beforeData, _ := os.ReadFile(logPath)
	beforeStarts := strings.Count(string(beforeData), "start pid=")
	a.runCommand("lsp.restartServer")
	if a.palette == nil || a.palette.Kind != "lsp-restart" || len(a.palette.Items) != 1 {
		t.Fatalf("restart palette = %+v", a.palette)
	}
	if !strings.Contains(a.palette.Items[0].Label, "primary") {
		t.Fatalf("restart palette label = %q", a.palette.Items[0].Label)
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if !pump(a, 10*time.Second, func() bool {
		data, _ := os.ReadFile(logPath)
		return strings.Count(string(data), "start pid=") > beforeStarts && len(a.clientsForTab(tab)) == 1
	}) {
		t.Fatalf("manual restart did not respawn server")
	}
	// Show Server Log opens the Output panel on the lsp channel.
	a.runCommand("lsp.showServerLog")
	if !a.panelVisible || a.panelTabKind() != panelOutput || a.panelChannelName() != outputChannelLSP {
		t.Fatalf("lsp log panel not opened: visible=%v tab=%d channel=%q", a.panelVisible, a.panelTabKind(), a.panelChannelName())
	}
}

func TestMissingLSPServerNotification(t *testing.T) {
	a, root := newTestApp(t)
	cfg := config.Default()
	cfg.LSP = map[string]string{"go": "oen-definitely-missing-lsp-binary"}
	cfg.LSPServers = nil
	b := New(nil, cfg, root)
	t.Cleanup(b.CloseLSP)
	if err := b.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	if !pump(a, 5*time.Second, func() bool {
		return strings.Contains(b.toastText, "not found") && strings.Contains(b.toastText, "Language Tools")
	}) {
		t.Fatalf("missing server toast = %q", b.toastText)
	}
	if b.lspIndicatorState("go") != "failed" {
		t.Fatalf("lsp indicator state = %q, want failed", b.lspIndicatorState("go"))
	}
	out := outputText(b, outputChannelLSP)
	if !strings.Contains(out, "not found") || !strings.Contains(out, "oen-definitely-missing-lsp-binary") {
		t.Fatalf("missing server log = %q", out)
	}
}

func TestOutlineMultiServerMergeClickFoldPaletteContextMenu(t *testing.T) {
	root := t.TempDir()
	src := "package main\n\ntype Foo struct {\n\tBar int\n}\n\nfunc main() {\n\textra()\n}\n\nfunc shared() {}\n"
	mainPath := filepath.Join(root, "main.go")
	if err := os.WriteFile(mainPath, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	command := os.Args[0] + " -test.run=^TestHelperAppLSPProcess$"
	cfg := multiLSPConfig(t, root, command, 120, false)
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	tab := a.ActiveTab()
	if !pump(a, 10*time.Second, func() bool { return len(a.clientsForTab(tab)) == 2 }) {
		t.Fatalf("servers did not start: %+v", a.lspMgr)
	}
	a.runCommand("view.outline")
	if a.sidebarView != sidebarOutline || !a.sidebarVisible {
		t.Fatalf("view.outline did not show sidebar: view=%q vis=%v", a.sidebarView, a.sidebarVisible)
	}
	if !pump(a, 10*time.Second, func() bool {
		return a.outlineLoaded && !a.outlineLoading && a.outlineTab == tab
	}) {
		t.Fatalf("outline not loaded: %+v", a.outlineStateSummary())
	}
	if len(a.outlineNodes) != 3 {
		t.Fatalf("merged top-level symbols = %d, want 3: %s", len(a.outlineNodes), outlineNames(a.outlineNodes))
	}
	order := outlineNames(a.outlineNodes)
	if order != "Foo,main,shared" {
		t.Fatalf("merged order = %q, want Foo,main,shared", order)
	}
	if len(a.outlineNodes[0].Children) != 1 || a.outlineNodes[0].Children[0].Name != "Bar" {
		t.Fatalf("Foo children = %s", outlineNames(a.outlineNodes[0].Children))
	}
	if len(a.outlineNodes[1].Children) != 1 || a.outlineNodes[1].Children[0].Name != "extra" {
		t.Fatalf("main merged children = %s", outlineNames(a.outlineNodes[1].Children))
	}
	if len(a.outlineNodes[2].Children) != 0 {
		t.Fatalf("shared should be deduped: %s", outlineNames(a.outlineNodes[2].Children))
	}
	rows := a.outlineVisibleRows()
	if len(rows) != 5 {
		t.Fatalf("visible rows = %d, want 5: %+v", len(rows), rows)
	}
	canvasOut := dump(renderRows(a, 130, 34))
	for _, want := range []string{"OUTLINE", "Foo", "Bar", "main", "extra", "shared"} {
		if !strings.Contains(canvasOut, want) {
			t.Fatalf("outline pane missing %q:\n%s", want, canvasOut)
		}
	}
	// Click "extra" row -> caret jumps to line 7 (0-based), col 2.
	extraRow := -1
	for i, row := range rows {
		if row.Node.Name == "extra" {
			extraRow = i
			break
		}
	}
	if extraRow < 0 {
		t.Fatal("extra row missing")
	}
	renderCanvas(a, 130, 34)
	rect := a.geom.sideRowRects[extraRow-a.sideScroll]
	clickAt(a, rect.X+14, rect.Y)
	if got := tab.Buf.Cursor; got.Line != 7 || got.Col != 2 {
		t.Fatalf("click outline row cursor = %+v, want 7:2", got)
	}
	// Click the chevron on "main" to collapse, then expand again.
	renderCanvas(a, 130, 34)
	mainRow := -1
	for i, row := range a.outlineVisibleRows() {
		if row.Node.Name == "main" {
			mainRow = i
			break
		}
	}
	if mainRow < 0 {
		t.Fatal("main row missing")
	}
	mainRect := a.geom.sideRowRects[mainRow]
	clickAt(a, mainRect.X+3, mainRect.Y)
	if len(a.outlineVisibleRows()) != 4 {
		t.Fatalf("after collapse visible rows = %d, want 4", len(a.outlineVisibleRows()))
	}
	renderCanvas(a, 130, 34)
	mainRect = a.geom.sideRowRects[mainRow]
	clickAt(a, mainRect.X+3, mainRect.Y)
	if len(a.outlineVisibleRows()) != 5 {
		t.Fatalf("after expand visible rows = %d, want 5", len(a.outlineVisibleRows()))
	}
	// Keyboard: r refreshes, Right/Left fold, Enter jumps.
	a.focus = focusExplorer
	a.sideSel = mainRow
	beforeSeq := a.outlineSeq
	a.handleKey(runeKey("r"))
	if a.outlineSeq <= beforeSeq {
		t.Fatal("r did not trigger outline refresh")
	}
	if !pump(a, 8*time.Second, func() bool { return a.outlineLoaded && !a.outlineLoading }) {
		t.Fatal("outline refresh did not finish")
	}
	a.focus = focusExplorer
	a.sideSel = mainRow
	a.handleKey(key(tcell.KeyLeft, 0))
	if len(a.outlineVisibleRows()) != 4 {
		t.Fatalf("Left did not collapse main: %d rows", len(a.outlineVisibleRows()))
	}
	a.handleKey(key(tcell.KeyRight, 0))
	if len(a.outlineVisibleRows()) != 5 {
		t.Fatalf("Right did not expand main: %d rows", len(a.outlineVisibleRows()))
	}
	// Palette contains every symbol and jumps.
	a.openOutlinePalette()
	if a.palette == nil || a.palette.Kind != "outline" || len(a.palette.Items) != 5 {
		t.Fatalf("outline palette = %+v", a.palette)
	}
	idx := -1
	for i, it := range a.palette.Items {
		if strings.Contains(it.Label, "extra") {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("palette missing extra symbol")
	}
	a.palette.Sel = idx
	a.handleKey(key(tcell.KeyEnter, 0))
	if got := tab.Buf.Cursor; got.Line != 7 || got.Col != 2 {
		t.Fatalf("palette jump cursor = %+v, want 7:2", got)
	}
	if a.palette != nil {
		t.Fatal("palette should close after symbol jump")
	}
	// Outline row right-click menu.
	renderCanvas(a, 130, 34)
	rect = a.geom.sideRowRects[mainRow]
	a.handleMouse(tcell.NewEventMouse(rect.X+10, rect.Y, tcell.Button3, tcell.ModNone))
	if a.menu == nil || !strings.HasPrefix(a.menu.Title, "Outline") {
		t.Fatalf("outline row menu = %+v", a.menu)
	}
	menuText := ""
	for _, it := range a.menu.Items {
		if !it.Separator {
			menuText += it.Label + "|"
		}
	}
	for _, want := range []string{"Go to Symbol", "Copy Symbol Name", "Refresh Outline"} {
		if !strings.Contains(menuText, want) {
			t.Errorf("outline menu missing %q: %s", want, menuText)
		}
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	// Status bar LSP right-click menu.
	renderCanvas(a, 130, 34)
	if a.geom.statusLSPRect.W <= 0 {
		t.Fatal("status LSP rect is empty with running servers")
	}
	click := tcell.NewEventMouse(a.geom.statusLSPRect.X+1, a.geom.statusLSPRect.Y, tcell.Button3, tcell.ModNone)
	a.handleMouse(click)
	if a.menu == nil || a.menu.Title != "LSP" {
		t.Fatalf("status LSP menu = %+v", a.menu)
	}
	statusText := ""
	for _, it := range a.menu.Items {
		if !it.Separator {
			statusText += it.Label + "|"
		}
	}
	for _, want := range []string{"Show Language Server Log", "Restart Language Server…", "Outline", "Go to Symbol…", "Language Tools", "Hover Hints"} {
		if !strings.Contains(statusText, want) {
			t.Errorf("status LSP menu missing %q: %s", want, statusText)
		}
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	// Status language and indentation menus exist too.
	a.handleMouse(tcell.NewEventMouse(a.geom.statusLangRect.X+1, a.geom.statusLangRect.Y, tcell.Button3, tcell.ModNone))
	if a.menu == nil || a.menu.Title != "Language" {
		t.Fatalf("status language menu = %+v", a.menu)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	a.handleMouse(tcell.NewEventMouse(a.geom.statusIndentRect.X+1, a.geom.statusIndentRect.Y, tcell.Button3, tcell.ModNone))
	if a.menu == nil || a.menu.Title != "Indentation" {
		t.Fatalf("status indentation menu = %+v", a.menu)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	// Outline pane background right-click menu.
	renderCanvas(a, 130, 34)
	sb := a.geom.sidebar
	a.handleMouse(tcell.NewEventMouse(sb.X+2, sb.Y, tcell.Button3, tcell.ModNone))
	if a.menu == nil || a.menu.Title != "Outline" {
		t.Fatalf("outline pane menu = %+v", a.menu)
	}
	paneText := ""
	for _, it := range a.menu.Items {
		if !it.Separator {
			paneText += it.Label + "|"
		}
	}
	for _, want := range []string{"Go to Symbol…", "Refresh Outline", "Collapse All", "Expand All"} {
		if !strings.Contains(paneText, want) {
			t.Errorf("outline pane menu missing %q: %s", want, paneText)
		}
	}
	a.handleKey(key(tcell.KeyEscape, 0))
}

func TestOutlineFlatSymbolInformationShape(t *testing.T) {
	root := t.TempDir()
	src := "package main\n\ntype Foo struct {\n\tBar int\n}\n\nfunc main() {\n\textra()\n}\n\nfunc shared() {}\n"
	mainPath := filepath.Join(root, "main.go")
	if err := os.WriteFile(mainPath, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := p6SingleServerConfig(t, root, "main.go")
	appendServerEnv(&cfg, "primary", "OEN_APP_LSP_HELPER_SYMBOLS=flat")
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	tab := a.ActiveTab()
	if !pump(a, 10*time.Second, func() bool { return len(a.clientsForTab(tab)) == 1 }) {
		t.Fatalf("server did not start: %+v", a.lspMgr)
	}
	a.showOutlineSidebar()
	if !pump(a, 10*time.Second, func() bool { return a.outlineLoaded && !a.outlineLoading }) {
		t.Fatal("outline did not load")
	}
	if got := outlineNames(a.outlineNodes); got != "Foo,main,shared" {
		t.Fatalf("flat symbols = %q, want Foo,main,shared", got)
	}
	if len(a.outlineNodes[0].Children) != 1 || a.outlineNodes[0].Children[0].Name != "Bar" {
		t.Fatalf("flat Bar nesting = %s", outlineNames(a.outlineNodes[0].Children))
	}
	if len(a.outlineNodes[1].Children) != 1 || a.outlineNodes[1].Children[0].Name != "extra" {
		t.Fatalf("flat extra nesting = %s", outlineNames(a.outlineNodes[1].Children))
	}
}

func outlineNames(nodes []*outlineNode) string {
	names := make([]string, 0, len(nodes))
	for _, n := range nodes {
		names = append(names, n.Name)
	}
	return strings.Join(names, ",")
}

func (a *App) outlineStateSummary() string {
	return "loading=" + boolText(a.outlineLoading) + " loaded=" + boolText(a.outlineLoaded) + " err=" + a.outlineErr + " nodes=" + outlineNames(a.outlineNodes)
}
