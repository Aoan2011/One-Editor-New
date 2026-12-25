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
	"github.com/one-editor-new/one-editor-new/internal/theme"
)

func tabByBase(a *App, base string) *Tab {
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			if strings.HasSuffix(t.Buf.Doc.Path, base) {
				return t
			}
		}
	}
	return nil
}

func TestPanelProblemsOutputInteraction(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	mainTab := a.ActiveTab()
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	readmeTab := a.ActiveTab()
	mainTab.Diags = []Diagnostic{
		{Line: 2, Col: 4, Severity: 1, Message: "undefined: foo", Source: "gopls"},
		{Line: 0, Col: 1, Severity: 2, Message: "unused import"},
	}
	readmeTab.Diags = []Diagnostic{{Line: 0, Col: 0, Severity: 3, Message: "doc warning"}}
	// Make main.go the active tab again (active-tab diagnostics sort first).
	a.active = 0
	a.syncGroup()

	a.runCommand("panel.toggle")
	if !a.panelVisible || a.panelTab != panelProblems {
		t.Fatalf("panel.toggle: visible=%v tab=%d", a.panelVisible, a.panelTab)
	}
	out := dump(renderRows(a, 120, 34))
	for _, want := range []string{"Problems (3)", "unused import", "undefined: foo", "doc warning", "main.go:1:2", "main.go:3:5", "README.md:1:1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("problems panel missing %q\n%s", want, out)
		}
	}
	if len(a.geom.panelRowRects) != 3 {
		t.Fatalf("problem rows = %d, want 3", len(a.geom.panelRowRects))
	}
	if !strings.Contains(dump(renderRows(a, 120, 34)), "Problems (3)") {
		t.Fatal("problem count missing")
	}
	// Keyboard: focus panel, move to the second problem (undefined: foo) and
	// Enter jumps to its file, line and column.
	a.focus = focusPanel
	a.handleKey(key(tcell.KeyDown, 0))
	if a.panelSel != 1 {
		t.Fatalf("panelSel after Down = %d", a.panelSel)
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.focus != focusEditor {
		t.Fatal("Enter on a problem should focus the editor")
	}
	tb := a.ActiveTab()
	if tb != mainTab {
		t.Fatalf("active tab = %q, want main.go", tabName(tb))
	}
	if tb.Buf.Cursor.Line != 2 || tb.Buf.Cursor.Col != 4 {
		t.Fatalf("cursor after problem jump = %+v, want line 2 col 4", tb.Buf.Cursor)
	}
	if a.panelTab != panelProblems || !a.panelVisible {
		t.Fatal("panel should stay visible after jumping")
	}

	// Clicking the Output tab switches tabs and focuses the panel.
	renderRows(a, 120, 34)
	if len(a.geom.panelTabRects) != 4 {
		t.Fatalf("panel tab rects = %d, want 4 (Problems, Output, Terminal, References)", len(a.geom.panelTabRects))
	}
	tr := a.geom.panelTabRects[1]
	clickAt(a, tr.X+1, tr.Y)
	if a.panelTab != panelOutput || a.focus != focusPanel {
		t.Fatalf("output tab click: tab=%d focus=%d", a.panelTab, a.focus)
	}
	out = dump(renderRows(a, 120, 34))
	if !strings.Contains(out, "No output yet") {
		t.Fatalf("empty output panel message missing\n%s", out)
	}

	// Plugin output channels appear in the panel with [ / ] cycling and c clear.
	a.plugins.Output().Add(plugin.OutputLine{Channel: "fixture-hello", Level: "info", Text: "hello run 1"})
	a.plugins.Output().Add(plugin.OutputLine{Channel: "lsp", Level: "warn", Text: "gopls warming up"})
	a.panelChannel = 0
	out = dump(renderRows(a, 120, 34))
	for _, want := range []string{"fixture-hello", "hello run 1", "[ / ] channel"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output panel missing %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "gopls warming up") {
		t.Fatalf("only the selected channel should render\n%s", out)
	}
	a.handleKey(key(tcell.KeyRight, 0)) // cycles to "lsp"
	out = dump(renderRows(a, 120, 34))
	for _, want := range []string{"lsp", "gopls warming up"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output channel switch missing %q\n%s", want, out)
		}
	}
	a.handleKey(runeKey("c"))
	if got := a.plugins.Output().Channel("lsp"); len(got) != 0 {
		t.Fatalf("channel not cleared: %+v", got)
	}
	if !strings.Contains(a.toastText, "Cleared output channel lsp") {
		t.Fatalf("clear toast = %q", a.toastText)
	}
	// The emptied channel disappears; the next remaining channel is selected.
	if got := a.panelChannelName(); got != "fixture-hello" {
		t.Fatalf("channel after clearing lsp = %q, want fixture-hello", got)
	}
	out = dump(renderRows(a, 120, 34))
	if !strings.Contains(out, "hello run 1") {
		t.Fatalf("remaining channel should render after clearing lsp\n%s", out)
	}
	a.handleKey(runeKey("c")) // clear fixture-hello too
	out = dump(renderRows(a, 120, 34))
	if !strings.Contains(out, "No output yet") || a.plugins.Output().Channels() != nil && len(a.plugins.Output().Channels()) != 0 {
		t.Fatalf("clearing all channels should show the empty output message\n%s", out)
	}
	// Tab cycles panel tabs; p/o/t select them directly; Esc returns to editor.
	a.handleKey(key(tcell.KeyTab, 0))
	if a.panelTab != panelTerminal {
		t.Fatalf("Tab from Output should reach Terminal, got %d", a.panelTab)
	}
	if !strings.Contains(dump(renderRows(a, 120, 34)), "No terminal sessions.") {
		t.Fatal("terminal placeholder missing")
	}
	a.handleKey(runeKey("p"))
	if a.panelTab != panelProblems {
		t.Fatalf("p should show Problems, got %d", a.panelTab)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.focus != focusEditor {
		t.Fatalf("Escape should return to the editor, focus=%d", a.focus)
	}
}

func TestMenuBarDropdownsOptionsAndTTTAccelerator(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.runCommand("menubar.toggle")
	if !a.menuVisible {
		t.Fatal("menubar.toggle should show the strip")
	}
	renderRows(a, 140, 38)
	if len(a.geom.menuBarRects) != len(menuBarTitles) {
		t.Fatalf("menu bar rects = %d, want %d", len(a.geom.menuBarRects), len(menuBarTitles))
	}
	// Click File: dropdown opens with File actions.
	fr := a.geom.menuBarRects[0]
	clickAt(a, fr.X+1, fr.Y)
	if a.menu == nil || a.menu.Title != "File" {
		t.Fatalf("File menu did not open: %+v", a.menu)
	}
	out := dump(renderRows(a, 140, 38))
	for _, want := range []string{"File", "New File", "Save As…", "Reload from Disk", "Quit"} {
		if !strings.Contains(out, want) {
			t.Fatalf("File menu missing %q\n%s", want, out)
		}
	}
	// Down moves to "Find File…" and Enter runs it (opens the file palette).
	a.handleKey(key(tcell.KeyDown, 0))
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.menu != nil || a.palette == nil || a.palette.Kind != "files" {
		t.Fatalf("menu action did not open Find File: menu=%v palette=%+v", a.menu != nil, a.palette)
	}
	a.handleKey(key(tcell.KeyEscape, 0))

	// Keyboard menu command (menu.edit) opens Edit actions; Escape closes.
	renderRows(a, 140, 38)
	a.runCommand("menu.edit")
	if a.menu == nil || a.menu.Title != "Edit" {
		t.Fatalf("Edit menu not opened: %+v", a.menu)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.menu != nil {
		t.Fatal("Escape should close the menu")
	}

	// Options menu: category entries open the settings palette filtered to
	// that section; toggles flip and persist.
	a.runCommand("menu.options")
	if a.menu == nil || a.menu.Title != "Options" {
		t.Fatalf("Options menu not opened: %+v", a.menu)
	}
	findMenu := func(label string) int {
		for i, it := range a.menu.Items {
			if it.Label == label {
				return i
			}
		}
		return -1
	}
	idx := findMenu("Editor Options…")
	if idx < 0 {
		t.Fatalf("Editor Options… missing from Options menu: %+v", a.menu.Items)
	}
	a.menu.Sel = idx
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.palette == nil || a.palette.Kind != "settings" || string(a.palette.Query) != "Editor" {
		t.Fatalf("Editor Options did not filter settings: palette=%+v", a.palette)
	}
	if len(a.palette.Items) == 0 {
		t.Fatal("filtered Editor settings are empty")
	}
	for _, it := range a.palette.Items {
		if !strings.HasPrefix(it.Label, "Editor:") {
			t.Fatalf("filtered Editor settings contains %q", it.Label)
		}
	}
	a.handleKey(key(tcell.KeyEscape, 0))

	// View menu: Toggle Word Wrap flips the setting and saves it.
	a.runCommand("menu.view")
	idx = findMenu("Toggle Word Wrap")
	if idx < 0 {
		t.Fatal("Toggle Word Wrap missing from View menu")
	}
	a.menu.Sel = idx
	a.handleKey(key(tcell.KeyEnter, 0))
	if !a.cfg.WordWrap {
		t.Fatal("View > Toggle Word Wrap should enable wordWrap")
	}
	if data, err := os.ReadFile(filepath.Join(theme.Dir(), "settings.json")); err != nil || !strings.Contains(string(data), `"wordWrap": true`) {
		t.Fatalf("wordWrap not persisted: %s err=%v", data, err)
	}

	// ttt preset: Alt+F opens the File menu through the keymap.
	b, broot := newPresetApp(t, "ttt")
	if err := b.OpenPath(filepath.Join(broot, "main.go")); err != nil {
		t.Fatal(err)
	}
	b.handleKey(tcell.NewEventKey(tcell.KeyRune, "f", tcell.ModAlt))
	if b.menu == nil || b.menu.Title != "File" {
		t.Fatalf("Alt+F on ttt preset did not open the File menu: %+v", b.menu)
	}
	b.handleKey(key(tcell.KeyEscape, 0))
	if b.menu != nil {
		t.Fatal("Escape should close the ttt menu")
	}
}

func TestTabStripMoreMenuGraceAreaAndHiddenHeight(t *testing.T) {
	a, root := newTestApp(t)
	for _, rel := range []string{"main.go", "README.md"} {
		if err := a.OpenPath(filepath.Join(root, rel)); err != nil {
			t.Fatal(err)
		}
	}
	renderRows(a, 120, 34)
	if a.geom.tabH != 3 {
		t.Fatalf("extended strip height = %d, want 3", a.geom.tabH)
	}
	extY, extH := a.geom.editorY, a.geom.editorH
	if a.geom.tabMoreRect.W != 3 {
		t.Fatalf("More button rect = %+v", a.geom.tabMoreRect)
	}
	mr := a.geom.tabMoreRect
	clickAt(a, mr.X+1, mr.Y)
	if a.menu == nil || a.menu.Title != "Tab Actions" {
		t.Fatalf("More button should open Tab Actions: %+v", a.menu)
	}
	if len(a.menu.Items) != 3 {
		t.Fatalf("More menu items = %+v, want Split Right/Split Down/Close Split", a.menu.Items)
	}
	wantLabels := []string{"Split Right", "Split Down", "Close Split"}
	for i, want := range wantLabels {
		if a.menu.Items[i].Label != want {
			t.Fatalf("More menu[%d] = %q, want %q", i, a.menu.Items[i].Label, want)
		}
	}
	// Enter runs the first item: Split Right creates a second group.
	a.handleKey(key(tcell.KeyEnter, 0))
	if len(a.groups) != 2 {
		t.Fatalf("Split Right from More menu: groups = %d", len(a.groups))
	}
	// Collapse back to one group for the height check.
	a.runCommand("split.close")
	if len(a.groups) != 1 {
		t.Fatalf("after close split groups = %d", len(a.groups))
	}

	// Hidden style: 1-row divider, no tab/More mouse targets, editor gains 2 rows.
	a.cfg.TabBarStyle = "hidden"
	renderRows(a, 120, 34)
	if a.geom.tabH != 1 || a.geom.editorY != extY-2 || a.geom.editorH != extH+2 {
		t.Fatalf("hidden layout: tabH=%d editorY=%d editorH=%d (extended editorY=%d H=%d)", a.geom.tabH, a.geom.editorY, a.geom.editorH, extY, extH)
	}
	if len(a.geom.tabRects) != 0 || a.geom.tabMoreRect.W != 0 {
		t.Fatalf("hidden strip should have no mouse targets: tabs=%d more=%+v", len(a.geom.tabRects), a.geom.tabMoreRect)
	}

	// Auto-hide: grace area keeps it open; a menu keeps it open; after closing
	// the menu it collapses.
	now := time.Unix(1700000000, 0)
	a.now = func() time.Time { return now }
	a.cfg.TabBarStyle = "auto-hide"
	a.resetTabBarAuto()
	renderRows(a, 120, 34)
	if a.geom.tabH != 1 {
		t.Fatalf("auto-hide collapsed height = %d", a.geom.tabH)
	}
	a.handleMouse(tcell.NewEventMouse(10, 0, tcell.ButtonNone, tcell.ModNone))
	now = now.Add(tabBarAutoShowDelay)
	a.tick()
	if !a.tabAutoExpanded {
		t.Fatal("auto-hide did not expand on top-edge hover")
	}
	renderRows(a, 120, 34)
	if a.geom.tabH != 3 {
		t.Fatalf("expanded auto-hide height = %d", a.geom.tabH)
	}
	// One cell below the expanded strip is inside the grace area: stays open.
	a.handleMouse(tcell.NewEventMouse(10, 3, tcell.ButtonNone, tcell.ModNone))
	if !a.tabBarHover || a.tabAutoPending {
		t.Fatalf("grace area row should keep the strip open: hover=%v pending=%v", a.tabBarHover, a.tabAutoPending)
	}
	// Leaving the grace area schedules collapse; a menu blocks it.
	a.handleMouse(tcell.NewEventMouse(10, 6, tcell.ButtonNone, tcell.ModNone))
	if a.tabBarHover || !a.tabAutoPending {
		t.Fatalf("leaving strip should schedule collapse: hover=%v pending=%v", a.tabBarHover, a.tabAutoPending)
	}
	a.runCommand("menu.file")
	if a.menu == nil {
		t.Fatal("menu.file did not open")
	}
	now = now.Add(tabBarAutoHideDelay)
	a.tick()
	if !a.tabAutoExpanded {
		t.Fatal("an open menu must keep the auto-hide strip expanded")
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	a.updateTabBarHover(10, 6)
	now = now.Add(tabBarAutoHideDelay)
	a.tick()
	if a.tabAutoExpanded {
		t.Fatal("auto-hide should collapse after the menu closes and the pointer is away")
	}
	renderRows(a, 120, 34)
	if a.geom.tabH != 1 {
		t.Fatalf("collapsed height = %d", a.geom.tabH)
	}
}

func TestShowTrailingNewlineSetting(t *testing.T) {
	a, root := newTestApp(t)
	path := filepath.Join(root, "nl.txt")
	if err := os.WriteFile(path, []byte("a\nb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !config.Default().ShowTrailingNewline {
		t.Fatal("showTrailingNewline should default to true")
	}
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	if tb.Buf.LineCount() != 3 || tb.Buf.Line(2) != "" {
		t.Fatalf("default load lines = %#v, want trailing empty line", tb.Buf.Doc.Lines)
	}
	// Turning the setting off and reloading drops the synthetic last line; the
	// editor shows 2 rows and a save writes no final newline.
	a.cfg.ShowTrailingNewline = false
	if !a.reloadActiveFromDisk() {
		t.Fatal("reload with showTrailingNewline=false failed")
	}
	tb = a.ActiveTab()
	if tb.Buf.LineCount() != 2 || tb.Buf.Line(0) != "a" || tb.Buf.Line(1) != "b" {
		t.Fatalf("lines with showTrailingNewline off = %#v", tb.Buf.Doc.Lines)
	}
	a.SaveActive()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "a\nb" {
		t.Fatalf("saved content with showTrailingNewline off = %q, want no trailing newline", data)
	}
	// With the setting on, a file ending in a newline loads the trailing empty
	// line again (and saving keeps it).
	a.cfg.ShowTrailingNewline = true
	if err := os.WriteFile(path, []byte("x\ny\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !a.reloadActiveFromDisk() {
		t.Fatal("reload with showTrailingNewline=true failed")
	}
	tb = a.ActiveTab()
	if tb.Buf.LineCount() != 3 || tb.Buf.Line(2) != "" {
		t.Fatalf("lines with showTrailingNewline on = %#v", tb.Buf.Doc.Lines)
	}
	a.SaveActive()
	data, _ = os.ReadFile(path)
	if string(data) != "x\ny\n" {
		t.Fatalf("saved content with showTrailingNewline on = %q, want trailing newline", data)
	}
	// The Options menu exposes the toggle and persists the value.
	a.cfg.ShowTrailingNewline = true
	a.runCommand("menu.options")
	found := -1
	for i, it := range a.menu.Items {
		if it.Label == "Show Trailing Newline" {
			found = i
		}
	}
	if found < 0 {
		t.Fatal("Options menu missing Show Trailing Newline")
	}
	a.menu.Sel = found
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.cfg.ShowTrailingNewline {
		t.Fatal("Options > Show Trailing Newline should turn the setting off")
	}
	if data, err := os.ReadFile(filepath.Join(theme.Dir(), "settings.json")); err != nil || !strings.Contains(string(data), `"showTrailingNewline": false`) {
		t.Fatalf("showTrailingNewline not persisted: %s err=%v", data, err)
	}
}
