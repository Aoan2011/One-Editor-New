package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/plugin"
)

func channelIndexByName(a *App, name string) int {
	for i, n := range a.outputChannelNames() {
		if n == name {
			return i
		}
	}
	return -1
}

func TestPanelDockRightTabOrderPersistenceAndRestore(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	renderRows(a, 140, 40)
	a.runCommand("panel.toggle")
	if !a.panelVisible || a.panelTabKind() != panelProblems {
		t.Fatalf("panel.toggle: visible=%v kind=%d", a.panelVisible, a.panelTabKind())
	}
	renderRows(a, 140, 40)
	left, width := a.geom.panelRect.X, a.geom.panelRect.W
	bodyY, bodyH := a.geom.bodyY, a.geom.fullBodyH

	// Dock right moves the panel beside the editor and keeps all tabs visible.
	a.runCommand("panel.dockRight")
	if a.panelDock != "right" || !strings.Contains(a.toastText, "docked right") {
		t.Fatalf("dock right: dock=%q toast=%q", a.panelDock, a.toastText)
	}
	out := dump(renderRows(a, 140, 40))
	for _, want := range []string{"Problems", "Output", "Terminal", "References"} {
		if !strings.Contains(out, want) {
			t.Errorf("right panel missing tab %q\n%s", want, out)
		}
	}
	pr := a.geom.panelRect
	if pr.X <= left || pr.X+pr.W != left+width {
		t.Fatalf("right panel rect = %+v, want right edge %d (editor left %d, width %d)", pr, left+width, left, width)
	}
	if pr.Y != bodyY || pr.H != bodyH {
		t.Fatalf("right panel height = %d at %d, want %d at %d", pr.H, pr.Y, bodyH, bodyY)
	}
	if a.geom.editorW+pr.W != width || a.geom.editorX != left {
		t.Fatalf("editor shrank: x=%d w=%d panelW=%d area=%d@%d", a.geom.editorX, a.geom.editorW, pr.W, width, left)
	}
	if len(a.geom.panelTabRects) != 4 {
		t.Fatalf("panel tab rects = %d, want 4", len(a.geom.panelTabRects))
	}

	// Terminal panel in right dock: body height == panel height - tab row;
	// terminal columns stay inside the panel width.
	installFakeTerminals(a)
	a.runCommand("terminal.toggle")
	renderRows(a, 140, 40)
	if a.panelTabKind() != panelTerminal {
		t.Fatalf("terminal toggle kind = %d", a.panelTabKind())
	}
	pr = a.geom.panelRect
	if pr.Y != bodyY || pr.H != bodyH {
		t.Fatalf("terminal right dock rect = %+v", pr)
	}
	if a.geom.termRows != pr.H-1 {
		t.Fatalf("termRows = %d, want panel height - 1 = %d", a.geom.termRows, pr.H-1)
	}
	if a.geom.termCols <= 0 || a.geom.termCols >= pr.W {
		t.Fatalf("termCols = %d, want inside panel width %d", a.geom.termCols, pr.W)
	}
	if a.geom.termScrollRect.X != pr.X+pr.W-1 {
		t.Fatalf("terminal scrollbar x = %d, want panel right edge %d", a.geom.termScrollRect.X, pr.X+pr.W-1)
	}

	// Toggle dock back to bottom.
	a.runCommand("panel.toggleDock")
	if a.panelDock != "bottom" {
		t.Fatalf("toggleDock dock = %q", a.panelDock)
	}
	renderRows(a, 140, 40)
	if a.geom.panelRect.W != width || a.geom.panelRect.Y <= bodyY || a.geom.panelRect.H >= bodyH {
		t.Fatalf("bottom panel geometry = %+v (body %d at %d, width %d)", a.geom.panelRect, bodyH, bodyY, width)
	}

	// Tab order: moving the active Output tab right swaps it with Terminal.
	ids := func() []string {
		var out []string
		for _, d := range a.panelTabDefs() {
			out = append(out, d.ID)
		}
		return out
	}
	a.showPanelTab(panelOutput)
	before := strings.Join(ids(), ",")
	if before != "problems,output,terminal,references" {
		t.Fatalf("default tab order = %s", before)
	}
	a.runCommand("panel.moveTabRight")
	if got := strings.Join(ids(), ","); got != "problems,terminal,output,references" {
		t.Fatalf("tab order after move = %s", got)
	}
	if a.panelTabID() != "output" || a.panelTab != 2 {
		t.Fatalf("active after move = %q idx=%d, want output idx 2", a.panelTabID(), a.panelTab)
	}
	a.runCommand("panel.moveTabLeft")
	if got := strings.Join(ids(), ","); got != "problems,output,terminal,references" {
		t.Fatalf("tab order after move back = %s", got)
	}
	a.runCommand("panel.moveTabRight")

	// Persisted state records order, active tab, dock and visibility.
	raw, err := os.ReadFile(filepath.Join(os.Getenv("OEN_CONFIG_DIR"), "state.json"))
	if err != nil {
		t.Fatalf("state.json: %v", err)
	}
	var st uiState
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(st.PanelOrder, ","); got != "problems,terminal,output,references" {
		t.Fatalf("persisted panelOrder = %s", got)
	}
	if st.PanelTab != "output" || st.PanelPosition != "bottom" || st.PanelVisible == nil || !*st.PanelVisible {
		t.Fatalf("persisted panel state = %+v", st)
	}

	// A fresh app restores the order (and size/position) even with
	// restoreVisibility off, but starts closed with no shell.
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	cfg.Panel.Position = "right" // state bottom overrides the setting
	a2 := NewWithOptions(nil, cfg, root, Options{})
	t.Cleanup(a2.ClosePlugins)
	t.Cleanup(a2.CloseLSP)
	if a2.panelVisible {
		t.Fatal("panel must start closed unless panel.restoreVisibility is enabled")
	}
	if a2.panelDock != "bottom" {
		t.Fatalf("state dock should override setting: %q", a2.panelDock)
	}
	var ids2 []string
	for _, d := range a2.panelTabDefs() {
		ids2 = append(ids2, d.ID)
	}
	if got := strings.Join(ids2, ","); got != "problems,terminal,output,references" {
		t.Fatalf("reloaded tab order = %s", got)
	}

	// Restore visibility: panel reopens on the saved tab, state position and
	// size win over settings.
	vis := true
	st.PanelVisible = &vis
	st.PanelTab = "references"
	st.PanelPosition = "right"
	st.PanelWidth = 46
	st.PanelOrder = []string{"output", "problems", "terminal", "references"}
	raw, _ = json.MarshalIndent(st, "", "  ")
	if err := os.WriteFile(filepath.Join(os.Getenv("OEN_CONFIG_DIR"), "state.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg3 := config.Default()
	cfg3.LSP = map[string]string{}
	cfg3.Panel.RestoreVisibility = true
	cfg3.Panel.Position = "bottom"
	a3 := NewWithOptions(nil, cfg3, root, Options{})
	t.Cleanup(a3.ClosePlugins)
	t.Cleanup(a3.CloseLSP)
	if !a3.panelVisible || a3.panelDock != "right" || a3.panelTabKind() != panelReferences {
		t.Fatalf("restored panel: visible=%v dock=%q kind=%d", a3.panelVisible, a3.panelDock, a3.panelTabKind())
	}
	if a3.panelWidth != 46 {
		t.Fatalf("restored panel width = %d, want 46", a3.panelWidth)
	}
	if err := a3.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	renderRows(a3, 140, 40)
	if a3.geom.panelRect.W != 46 {
		t.Fatalf("rendered restored panel width = %d, want 46", a3.geom.panelRect.W)
	}
	if got := strings.Join(func() []string {
		var out []string
		for _, d := range a3.panelTabDefs() {
			out = append(out, d.ID)
		}
		return out
	}(), ","); got != "output,problems,terminal,references" {
		t.Fatalf("restored order = %s", got)
	}

	// With restoreVisibility off the same state keeps the panel closed.
	cfg4 := config.Default()
	cfg4.LSP = map[string]string{}
	a4 := NewWithOptions(nil, cfg4, root, Options{})
	t.Cleanup(a4.ClosePlugins)
	t.Cleanup(a4.CloseLSP)
	if a4.panelVisible || a4.panelDock != "right" || len(a4.termTabs) != 0 {
		t.Fatalf("restoreVisibility off: visible=%v dock=%q terms=%d", a4.panelVisible, a4.panelDock, len(a4.termTabs))
	}
}

func TestOutputPanelChannelsFollowWrapAndClear(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.showPanelTab(panelOutput)
	out := dump(renderRows(a, 120, 32))
	if !strings.Contains(out, "No output yet") {
		t.Fatalf("empty output message missing\n%s", out)
	}
	// All host sources share the App OutputStore with plugins.
	a.plugins.Output().Add(plugin.OutputLine{Channel: "demo-plugin", Level: "info", Text: "plugin line"})
	a.logSearchOutput("info", "search: 3 matches in 2 files")
	a.logFormatterOutput("warn", "formatter skipped: empty output")
	a.logDebugOutput("gopls", "info", "debug adapter listening")
	a.logUpdateOutput("info", "update channel ready")
	if a.plugins.Output() != a.outputStore() {
		t.Fatal("plugin manager and App must share one OutputStore")
	}
	wantChannels := "debug:gopls,demo-plugin,formatter,search,update"
	if got := strings.Join(a.outputChannelNames(), ","); got != wantChannels {
		t.Fatalf("channels = %s, want %s", got, wantChannels)
	}
	renderRows(a, 120, 32)
	// Selecting each channel renders its lines and header.
	for channel, want := range map[string]string{
		"debug:gopls": "debug adapter listening",
		"demo-plugin": "plugin line",
		"formatter":   "formatter skipped: empty output",
		"search":      "search: 3 matches in 2 files",
		"update":      "update channel ready",
	} {
		idx := channelIndexByName(a, channel)
		if idx < 0 {
			t.Fatalf("channel %s missing", channel)
		}
		a.panelChannel = idx
		out = dump(renderRows(a, 120, 32))
		if !strings.Contains(out, channel) || !strings.Contains(out, want) {
			t.Fatalf("output panel for %s missing %q\n%s", channel, want, out)
		}
		if !strings.Contains(out, "[ / ] channel") {
			t.Fatalf("output hint missing for %s\n%s", channel, out)
		}
	}

	// Long lines wrap into continuation rows instead of being truncated.
	long := "BEGIN-" + strings.Repeat("abcdefghij", 24) + "-TAIL-MARKER"
	a.logOutput("wrap-demo", "info", long)
	if idx := channelIndexByName(a, "wrap-demo"); idx >= 0 {
		a.panelChannel = idx
	}
	out = dump(renderRows(a, 100, 32))
	if !strings.Contains(out, "BEGIN-") || !strings.Contains(out, "TAIL-") || !strings.Contains(out, "MARKER") {
		t.Fatalf("wrapped line missing head/tail\n%s", out)
	}
	if a.geom.panelOutputRows < 2 {
		t.Fatalf("wrapped line rows = %d, want >= 2", a.geom.panelOutputRows)
	}

	// Auto-follow: many lines show the newest ones; scrolling up turns follow
	// off and new lines do not yank the viewport; f toggles follow back on.
	for i := 0; i < 40; i++ {
		a.logOutput("stream", "info", "stream-line-"+itoa(i))
	}
	if idx := channelIndexByName(a, "stream"); idx >= 0 {
		a.panelChannel = idx
	}
	renderRows(a, 120, 30)
	if !a.panelFollow {
		t.Fatal("new channel should follow output")
	}
	out = dump(renderRows(a, 120, 30))
	if !strings.Contains(out, "stream-line-39") {
		t.Fatalf("follow did not show newest line\n%s", out)
	}
	if strings.Contains(out, "stream-line-00") {
		t.Fatalf("follow should hide oldest lines\n%s", out)
	}
	pr := a.geom.panelRect
	for i := 0; i < 3; i++ {
		a.handleMouse(tcell.NewEventMouse(pr.X+pr.W/2, pr.Y+2, tcell.WheelUp, tcell.ModNone))
	}
	if a.panelFollow {
		t.Fatal("scrolling up should disable follow")
	}
	scrollBefore := a.panelScroll
	renderRows(a, 120, 30)
	a.logOutput("stream", "info", "stream-line-40")
	renderRows(a, 120, 30)
	if a.panelFollow || a.panelScroll != scrollBefore {
		t.Fatalf("follow off must keep viewport: follow=%v scroll=%d want %d", a.panelFollow, a.panelScroll, scrollBefore)
	}
	if a.focus != focusPanel {
		t.Fatal("wheel should focus the panel")
	}
	a.handleKey(runeKey("f"))
	if !a.panelFollow {
		t.Fatal("f should re-enable follow")
	}
	out = dump(renderRows(a, 120, 30))
	if !strings.Contains(out, "stream-line-40") {
		t.Fatalf("follow on did not show newest line\n%s", out)
	}
	// c clears only the active channel.
	a.handleKey(runeKey("c"))
	if !strings.Contains(a.toastText, "Cleared output channel stream") {
		t.Fatalf("clear toast = %q", a.toastText)
	}
	if channelIndexByName(a, "stream") >= 0 {
		t.Fatal("stream channel should be gone after clear")
	}
	// Clearing everything returns to the empty placeholder.
	a.outputStore().Clear()
	a.panelChannel = 0
	out = dump(renderRows(a, 120, 30))
	if !strings.Contains(out, "No output yet") {
		t.Fatalf("empty output placeholder missing\n%s", out)
	}
}

func TestReferencesPanelNavigationAndLSPLogChannel(t *testing.T) {
	a, root := newTestApp(t)
	mainPath := filepath.Join(root, "main.go")
	notesPath := filepath.Join(root, "notes", "scratch.txt")
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	a.findReferencesFn = func(t *Tab) ([]referenceEntry, error) {
		return []referenceEntry{
			{Path: mainPath, Line: 3, Col: 5},
			{Path: notesPath, Line: 1, Col: 0},
		}, nil
	}
	a.runCommand("editor.findReferences")
	if !a.panelVisible || a.panelTabKind() != panelReferences {
		t.Fatalf("references panel: visible=%v kind=%d", a.panelVisible, a.panelTabKind())
	}
	if a.focus == focusPanel {
		t.Fatal("find references should not steal focus from the editor")
	}
	if len(a.references) != 2 || a.references[0].Preview == "" {
		t.Fatalf("references = %+v", a.references)
	}
	out := dump(renderRows(a, 120, 34))
	for _, want := range []string{"References (2)", "main.go:4:6", "notes/scratch.txt:2:1", "greet"} {
		if !strings.Contains(out, want) {
			t.Errorf("references panel missing %q\n%s", want, out)
		}
	}
	if !strings.Contains(a.toastText, "Found 2 reference") {
		t.Fatalf("references toast = %q", a.toastText)
	}
	// Keyboard navigation in the panel: Down selects the second reference and
	// Enter opens it at the recorded location.
	a.focus = focusPanel
	a.handleKey(key(tcell.KeyDown, 0))
	if a.panelSel != 1 {
		t.Fatalf("panelSel = %d, want 1", a.panelSel)
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	tab := a.ActiveTab()
	if tab == nil || filepath.Clean(tab.Buf.Doc.Path) != filepath.Clean(notesPath) {
		t.Fatalf("active after references Enter = %v", tabNames(a))
	}
	if tab.Buf.Cursor.Line != 1 || tab.Buf.Cursor.Col != 0 || a.focus != focusEditor {
		t.Fatalf("cursor after reference jump = %+v focus=%d", tab.Buf.Cursor, a.focus)
	}
	// Clicking a row selects it; double click opens the location.
	renderRows(a, 120, 34)
	rows := a.geom.panelRowRects
	if len(rows) != 2 {
		t.Fatalf("reference row rects = %d, want 2", len(rows))
	}
	clickAt(a, rows[0].X+3, rows[0].Y)
	if a.panelSel != 0 {
		t.Fatalf("click reference row sel = %d", a.panelSel)
	}
	clickAt(a, rows[0].X+3, rows[0].Y)
	tab = a.ActiveTab()
	if tab == nil || filepath.Clean(tab.Buf.Doc.Path) != filepath.Clean(mainPath) {
		t.Fatalf("double click reference did not open main.go: %v", tabNames(a))
	}
	if tab.Buf.Cursor.Line != 3 || tab.Buf.Cursor.Col != 5 {
		t.Fatalf("double click cursor = %+v", tab.Buf.Cursor)
	}
	// Empty references shows the placeholder; r selects the tab from the panel.
	a.setReferences(nil)
	a.focus = focusPanel
	a.handleKey(key(tcell.KeyEscape, 0))
	a.handleKey(runeKey("r"))
	if a.panelTabKind() != panelReferences {
		t.Fatalf("r did not show references: kind=%d", a.panelTabKind())
	}
	if !strings.Contains(dump(renderRows(a, 120, 34)), "No references yet") {
		t.Fatal("empty references placeholder missing")
	}

	// Missing language server binary is logged to the shared lsp channel.
	dir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", dir)
	lroot := t.TempDir()
	lfile := filepath.Join(lroot, "main.go")
	if err := os.WriteFile(lfile, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.LSP = map[string]string{"go": "oen-missing-lsp-binary-xyz"}
	la := NewWithOptions(nil, cfg, lroot, Options{})
	t.Cleanup(la.ClosePlugins)
	t.Cleanup(la.CloseLSP)
	if err := la.OpenPath(lfile); err != nil {
		t.Fatal(err)
	}
	if !pump(la, 10*time.Second, func() bool {
		return len(la.outputStore().Channel("lsp")) > 0
	}) {
		t.Fatalf("lsp channel empty; channels=%v", la.outputStore().Channels())
	}
	lines := la.outputStore().Channel("lsp")
	joined := ""
	for _, l := range lines {
		joined += l.Text + "\n"
	}
	if !strings.Contains(joined, "oen-missing-lsp-binary-xyz") || !strings.Contains(joined, "not found") {
		t.Fatalf("lsp log lines = %q", joined)
	}
}

func TestPluginPanelTabAndPanelContextMenu(t *testing.T) {
	a, root, _ := newPluginApp(t, Options{}, "fixture-panel")
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	idx := a.panelIndexForID("plugin:fixture-panel.view")
	if idx < 0 {
		t.Fatalf("plugin panel tab missing: %+v", a.panelTabDefs())
	}
	if def := a.panelTabDefs()[idx]; def.Title != "Build Panel" || def.PluginID != "fixture-panel" {
		t.Fatalf("plugin panel def = %+v", def)
	}
	a.panelVisible = true
	a.selectPanelTab(idx)
	out := dump(renderRows(a, 130, 34))
	for _, want := range []string{"Build Panel", "Plugin panel provided by fixture-panel."} {
		if !strings.Contains(out, want) {
			t.Errorf("plugin panel missing %q\n%s", want, out)
		}
	}
	// Right-click the panel tab opens the panel context menu with radio dock
	// items and move actions.
	renderRows(a, 130, 34)
	if len(a.geom.panelTabRects) != 5 {
		t.Fatalf("panel tab rects = %d, want 5 (built-ins + plugin panel)", len(a.geom.panelTabRects))
	}
	tr := a.geom.panelTabRects[idx]
	clickAt(a, tr.X+1, tr.Y)
	a.handleMouse(tcell.NewEventMouse(tr.X+1, tr.Y, tcell.Button2, tcell.ModNone))
	if a.menu == nil {
		t.Fatal("right click on panel tab did not open a menu")
	}
	menuLabels := map[string]int{}
	for i, it := range a.menu.Items {
		menuLabels[it.Label] = i
	}
	for _, want := range []string{"Move Tab Left", "Move Tab Right", "Dock Panel Right", "Dock Panel Bottom"} {
		if _, ok := menuLabels[want]; !ok {
			t.Errorf("panel context menu missing %q: %v", want, menuLabels)
		}
	}
	out = dump(renderRows(a, 130, 34))
	if !strings.Contains(out, "Dock Panel Bottom") || !strings.Contains(out, "●") {
		t.Fatalf("panel context menu radio marks missing\n%s", out)
	}
	// Choose Dock Panel Right via mouse click.
	m := a.menu
	clickAt(a, m.X+4, m.Y+1+menuLabels["Dock Panel Right"])
	if a.menu != nil || a.panelDock != "right" {
		t.Fatalf("dock right from menu: menu=%v dock=%q", a.menu != nil, a.panelDock)
	}
	renderRows(a, 130, 34)
	if a.panelTabKind() != panelPlugin {
		t.Fatalf("active tab changed after dock: kind=%d", a.panelTabKind())
	}
	if a.geom.panelRect.X <= a.geom.editorX || a.geom.panelRect.Y != a.geom.bodyY {
		t.Fatalf("docked right panel rect = %+v (editorX %d bodyY %d)", a.geom.panelRect, a.geom.editorX, a.geom.bodyY)
	}
	if a.geom.panelRect.X+a.geom.panelRect.W != a.geom.editorX+a.geom.editorW+a.geom.panelRect.W {
		t.Fatalf("right panel edge mismatch: panel=%+v editor=%d+%d", a.geom.panelRect, a.geom.editorX, a.geom.editorW)
	}
}
