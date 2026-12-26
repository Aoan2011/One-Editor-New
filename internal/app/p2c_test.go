package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/git"
	"github.com/one-editor-new/one-editor-new/internal/keymap"
	"github.com/one-editor-new/one-editor-new/internal/search"
	"github.com/one-editor-new/one-editor-new/internal/theme"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

func clickAt(a *App, x, y int) {
	a.handleMouse(tcell.NewEventMouse(x, y, tcell.Button1, tcell.ModNone))
}

func TestActivityBarSwitchesSidebarViews(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.searchFn = func(r, q string, max int) []search.Match { return nil }
	a.searchOptsFn = func(r, q string, o search.Options) ([]search.Match, error) {
		if q == "g" {
			return []search.Match{{Path: "main.go", Line: 4, Col: 11, Text: `greet("world")`, Positions: []int{0}}}, nil
		}
		return nil, nil
	}
	renderRows(a, 140, 40)
	if a.geom.activityRect.W != activityBarWidth || a.geom.activityRect.X != 0 {
		t.Fatalf("activity rect = %+v", a.geom.activityRect)
	}
	if len(a.geom.activityRects) != 8 {
		t.Fatalf("activity hit rects = %d, want 8", len(a.geom.activityRects))
	}
	if a.geom.sidebar.X != activityBarWidth {
		t.Fatalf("sidebar X = %d, want %d (beside activity bar)", a.geom.sidebar.X, activityBarWidth)
	}
	if a.geom.editorX != activityBarWidth+a.geom.sidebar.W {
		t.Fatalf("editor X = %d, sidebar ends at %d", a.geom.editorX, activityBarWidth+a.geom.sidebar.W)
	}

	// Click the Search icon: switches sidebar to the Search view and focuses it.
	sr := a.geom.activityRects[1]
	clickAt(a, sr.X+1, sr.Y+1)
	if !a.sidebarVisible || a.sidebarView != sidebarSearch || a.focus != focusExplorer {
		t.Fatalf("search click: visible=%v view=%q focus=%d", a.sidebarVisible, a.sidebarView, a.focus)
	}
	out := dump(renderRows(a, 140, 40))
	for _, want := range []string{"SEARCH", "Search workspace", "EXPLORER"} {
		_ = want
	}
	if !strings.Contains(out, "SEARCH") || !strings.Contains(out, "Aa") || !strings.Contains(out, "inc") {
		t.Fatalf("search view not rendered\n%s", out)
	}
	if !strings.Contains(a.modeBadgeText(), "SEARCH") {
		t.Fatalf("mode badge = %q", a.modeBadgeText())
	}
	// Typing in the Search view edits the query in place (debounced, no
	// palette overlay) and results render as a grouped tree.
	typeText(a, "g")
	if a.palette != nil {
		t.Fatalf("typing in search view should not open a palette: %+v", a.palette)
	}
	if a.searchView.Query != "g" || !a.searchView.debouncePending {
		t.Fatalf("search state after typing: query=%q pending=%v", a.searchView.Query, a.searchView.debouncePending)
	}
	a.runSidebarSearchNow()
	if len(a.searchView.Results) != 1 || len(a.searchView.Rows) != 2 {
		t.Fatalf("results=%d rows=%d, want 1 match in 2 rows", len(a.searchView.Results), len(a.searchView.Rows))
	}
	out = dump(renderRows(a, 140, 40))
	for _, want := range []string{"1 results in 1 files", "main.go", `greet("world")`} {
		if !strings.Contains(out, want) {
			t.Fatalf("search results missing %q\n%s", want, out)
		}
	}
	// Down selects the match row and Enter jumps to main.go line 4.
	a.handleKey(key(tcell.KeyDown, 0))
	a.handleKey(key(tcell.KeyEnter, 0))
	if tb := a.ActiveTab(); tb == nil || !strings.HasSuffix(tb.Buf.Doc.Path, "main.go") {
		t.Fatalf("Enter on search result opened %+v", a.ActiveTab())
	}
	if line, col := a.cursorPos(); line != 3 || col != 10 {
		t.Fatalf("search jump cursor = %d,%d, want 3,10", line, col)
	}
	// Return to the Search view; Escape leaves the sidebar.
	a.showSidebarView(sidebarSearch)
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.focus != focusEditor || !a.sidebarVisible {
		t.Fatalf("Escape should return to the editor: focus=%d visible=%v", a.focus, a.sidebarVisible)
	}

	// Clicking the active icon hides the sidebar; clicking it again shows it.
	renderRows(a, 140, 40)
	sr = a.geom.activityRects[1]
	clickAt(a, sr.X+1, sr.Y+1)
	if a.sidebarVisible {
		t.Fatal("clicking the active activity icon should hide the sidebar")
	}
	if a.focus != focusEditor {
		t.Fatalf("focus after hiding = %d", a.focus)
	}
	renderRows(a, 140, 40)
	if a.geom.editorX != activityBarWidth {
		t.Fatalf("hidden sidebar: editor X = %d, want activity width %d", a.geom.editorX, activityBarWidth)
	}
	clickAt(a, sr.X+1, sr.Y+1)
	if !a.sidebarVisible || a.sidebarView != sidebarSearch {
		t.Fatalf("second click should show the same view: visible=%v view=%q", a.sidebarVisible, a.sidebarView)
	}

	// Explorer icon returns to the file tree.
	renderRows(a, 140, 40)
	er := a.geom.activityRects[0]
	clickAt(a, er.X+1, er.Y+1)
	if a.sidebarView != sidebarExplorer || !strings.Contains(dump(renderRows(a, 140, 40)), "main.go") {
		t.Fatalf("explorer icon did not restore explorer view (view=%q)", a.sidebarView)
	}

	// Keyboard view shortcuts.
	for _, tc := range []struct {
		key  tcell.Key
		mods tcell.ModMask
		view string
	}{
		{tcell.KeyCtrlF, tcell.ModCtrl | tcell.ModShift, sidebarSearch},
		{tcell.KeyCtrlG, tcell.ModCtrl | tcell.ModShift, sidebarChanges},
		{tcell.KeyCtrlD, tcell.ModCtrl | tcell.ModShift, sidebarRun},
		{tcell.KeyCtrlX, tcell.ModCtrl | tcell.ModShift, sidebarExtensions},
	} {
		a.focus = focusEditor
		a.handleKey(key(tc.key, tc.mods))
		if a.sidebarView != tc.view || !a.sidebarVisible || a.focus != focusExplorer {
			t.Fatalf("shortcut for %q: view=%q visible=%v focus=%d", tc.view, a.sidebarView, a.sidebarVisible, a.focus)
		}
	}
}

// modeBadgeText returns the status bar mode label text.
func (a *App) modeBadgeText() string {
	if a.focus == focusExplorer {
		return a.sidebarModeLabel()
	}
	return ""
}

func TestChangesAndRunSidebarViews(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.showSidebarView(sidebarChanges)
	// Inject a deterministic change list after refreshGit ran.
	a.branch = "main"
	a.isGit = true
	a.gitEntries = map[string]git.Entry{
		"main.go":   {Code: 'M', Y: 'M'},
		"README.md": {Code: '?', X: '?', Y: '?'},
	}
	a.gitByRoot[root] = &rootGitState{
		branch: "main", isGit: true, entries: a.gitEntries,
		changes: []git.Change{
			{Path: "README.md", X: '?', Y: '?', Code: '?', Untracked: true, Unstaged: true},
			{Path: "main.go", Y: 'M', Code: 'M', Unstaged: true},
		},
	}
	model := a.changeModel()
	findRow := func(path string) int {
		for i, r := range model {
			if r.kind == changeFile && r.path == path {
				return i
			}
		}
		return -1
	}
	readmeIdx := findRow("README.md")
	mainIdx := findRow("main.go")
	if readmeIdx < 0 || mainIdx < 0 {
		t.Fatalf("change model missing files: %+v", model)
	}
	a.sideSel = readmeIdx
	rows := renderRows(a, 130, 34)
	out := dump(rows)
	for _, want := range []string{"SOURCE CONTROL", "main", "README.md", "main.go", "Staged", "Changes"} {
		if !strings.Contains(out, want) {
			t.Fatalf("changes view missing %q\n%s", want, out)
		}
	}
	// Enter opens the selected (first, sorted) file.
	a.handleKey(key(tcell.KeyEnter, 0))
	if tb := a.ActiveTab(); tb == nil || !strings.HasSuffix(tb.Buf.Doc.Path, "README.md") {
		t.Fatalf("Enter on change row opened %+v", a.ActiveTab())
	}
	// Mouse click on the main.go row opens it.
	a.sidebarVisible = true
	a.sidebarView = sidebarChanges
	a.focus = focusExplorer
	a.sideSel = mainIdx
	renderRows(a, 130, 34)
	ri := mainIdx - a.sideScroll
	if ri < 0 || ri >= len(a.geom.sideRowRects) {
		t.Fatalf("main row not visible: idx=%d scroll=%d rows=%d", mainIdx, a.sideScroll, len(a.geom.sideRowRects))
	}
	r := a.geom.sideRowRects[ri]
	clickAt(a, r.X+4, r.Y)
	if tb := a.ActiveTab(); tb == nil || !strings.HasSuffix(tb.Buf.Doc.Path, "main.go") {
		t.Fatalf("click on change row opened %+v", a.ActiveTab())
	}

	// Run view is a placeholder with an informative Enter toast.
	a.showSidebarView(sidebarRun)
	out = dump(renderRows(a, 130, 34))
	if !strings.Contains(out, "RUN AND DEBUG") || !strings.Contains(out, "No launch configurations.") {
		t.Fatalf("run view not rendered\n%s", out)
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if !strings.Contains(a.toastText, "P7") {
		t.Fatalf("run toast = %q", a.toastText)
	}
}

func TestExtensionsViewListsAndTogglesPlugins(t *testing.T) {
	a, root, _ := newPluginApp(t, Options{}, "fixture-hello", "fixture-theme")
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	a.showSidebarView(sidebarExtensions)
	out := dump(renderRows(a, 130, 34))
	for _, want := range []string{"EXTENSIONS", "Fixture Hello", "Fixture Theme", "v0.1.0", "2 installed"} {
		if !strings.Contains(out, want) {
			t.Fatalf("extensions view missing %q\n%s", want, out)
		}
	}
	if len(a.geom.sideRowRects) != 2 {
		t.Fatalf("extension row rects = %d", len(a.geom.sideRowRects))
	}
	if p, _ := a.plugins.Plugin("fixture-hello"); !p.Enabled {
		t.Fatal("fixture-hello should start enabled")
	}
	// Enter toggles the selected extension off, then on again.
	a.handleKey(key(tcell.KeyEnter, 0))
	if p, _ := a.plugins.Plugin("fixture-hello"); p.Enabled {
		t.Fatal("Enter should disable fixture-hello")
	}
	out = dump(renderRows(a, 130, 34))
	if !strings.Contains(out, "○") {
		t.Fatalf("disabled marker not rendered\n%s", out)
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if p, _ := a.plugins.Plugin("fixture-hello"); !p.Enabled {
		t.Fatal("second Enter should re-enable fixture-hello")
	}
	// Clicking the second row toggles fixture-theme.
	renderRows(a, 130, 34)
	r := a.geom.sideRowRects[1]
	clickAt(a, r.X+2, r.Y)
	if p, _ := a.plugins.Plugin("fixture-theme"); p.Enabled {
		t.Fatal("click should disable fixture-theme")
	}
}

func TestSecondaryAuxSidebarToggleAndLayout(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	renderRows(a, 170, 42)
	wBefore := a.geom.editorW
	// Ctrl+Alt+B toggles the secondary side bar.
	ev := tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModCtrl|tcell.ModAlt)
	a.handleKey(ev)
	if !a.auxVisible {
		t.Fatal("Ctrl+Alt+B should show the secondary side bar")
	}
	rows := renderRows(a, 170, 42)
	out := dump(rows)
	for _, want := range []string{"AI ASSISTANT", "No AI provider is configured", "AI plugin platform: P9."} {
		if !strings.Contains(out, want) {
			t.Fatalf("aux sidebar missing %q\n%s", want, out)
		}
	}
	if a.geom.auxRect.W < 22 || a.geom.auxRect.X+a.geom.auxRect.W != 170 {
		t.Fatalf("aux rect = %+v", a.geom.auxRect)
	}
	if a.geom.editorW >= wBefore {
		t.Fatalf("aux sidebar should shrink editor: before=%d after=%d", wBefore, a.geom.editorW)
	}
	// Clicks inside the aux sidebar are swallowed and do not touch the editor.
	tb := a.ActiveTab()
	cur := tb.Buf.Cursor
	clickAt(a, a.geom.auxRect.X+3, a.geom.auxRect.Y+4)
	if tb.Buf.Cursor != cur || len(a.tabs) != 1 {
		t.Fatalf("aux click changed editor state: cursor=%+v tabs=%d", tb.Buf.Cursor, len(a.tabs))
	}
	// Toggle off: layout and width restore.
	a.handleKey(ev)
	if a.auxVisible {
		t.Fatal("second Ctrl+Alt+B should hide the secondary side bar")
	}
	renderRows(a, 170, 42)
	if a.geom.auxRect.W != 0 {
		t.Fatalf("aux rect after hiding = %+v", a.geom.auxRect)
	}
	if a.geom.editorW != wBefore {
		t.Fatalf("editor width not restored: %d vs %d", a.geom.editorW, wBefore)
	}
}

func TestIndentSelectorConvertsAndStatusClick(t *testing.T) {
	a, root := newTestApp(t)
	path := filepath.Join(root, "indent.txt")
	if err := os.WriteFile(path, []byte("root\n  child\n    grand\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	if tb.Buf.TabSize != 2 || tb.Buf.UseTabs {
		t.Fatalf("detected indent = %d tabs=%v, want 2 spaces", tb.Buf.TabSize, tb.Buf.UseTabs)
	}
	rows := renderRows(a, 120, 30)
	if !strings.Contains(rows[len(rows)-1], "Spaces: 2") {
		t.Fatalf("status line missing indent item: %q", rows[len(rows)-1])
	}
	r := a.geom.statusIndentRect
	if r.W == 0 || !r.Contains(r.X+2, r.Y) {
		t.Fatalf("status indent rect = %+v", r)
	}
	// Clicking the status item opens the indentation selector.
	clickAt(a, r.X+2, r.Y)
	if a.palette == nil || a.palette.Kind != "indent" {
		t.Fatalf("status click did not open indent palette: %+v", a.palette)
	}
	out := dump(renderRows(a, 120, 30))
	if !strings.Contains(out, "SELECT INDENTATION") && !strings.Contains(out, "Select Indentation") {
		t.Fatalf("indent palette not rendered\n%s", out)
	}
	typeText(a, "Spaces: 4")
	idx := -1
	for i, it := range a.palette.Items {
		if it.Label == "Indent Using Spaces: 4" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("filtered items = %v", paletteLabels(a))
	}
	a.palette.Sel = idx
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.palette != nil {
		t.Fatal("palette should close after choosing indentation")
	}
	if tb.Buf.Line(1) != "    child" || tb.Buf.Line(2) != "        grand" || tb.Buf.Line(0) != "root" {
		t.Fatalf("reindented lines = %#v", tb.Buf.Doc.Lines)
	}
	if tb.Buf.TabSize != 4 || tb.Buf.UseTabs {
		t.Fatalf("buffer indent = %d tabs=%v", tb.Buf.TabSize, tb.Buf.UseTabs)
	}
	rows = renderRows(a, 120, 30)
	if !strings.Contains(rows[len(rows)-1], "Spaces: 4") {
		t.Fatalf("status line did not update indentation: %q", rows[len(rows)-1])
	}
	if !strings.Contains(a.toastText, "Converted indentation of 2 line(s)") {
		t.Fatalf("toast = %q", a.toastText)
	}
	// The conversion is one undo step.
	a.handleKey(key(tcell.KeyCtrlZ, tcell.ModCtrl))
	if tb.Buf.Line(1) != "  child" || tb.Buf.Line(2) != "    grand" {
		t.Fatalf("undo left %#v", tb.Buf.Doc.Lines)
	}
	// Command path also opens the selector.
	a.runCommand("editor.changeIndentation")
	if a.palette == nil || a.palette.Kind != "indent" {
		t.Fatal("editor.changeIndentation should open the indent palette")
	}
}

func TestKeybindingEditorEditUnbindAndReset(t *testing.T) {
	a, _ := newTestApp(t)
	kbPath := filepath.Join(theme.Dir(), "keybindings.json")
	ctx := a.keyContext()
	resolve := func(seq string) string {
		keys, err := keymap.ParseSequence(seq)
		if err != nil {
			t.Fatalf("ParseSequence(%q): %v", seq, err)
		}
		return a.keyres.Resolve(keys, ctx).Command
	}
	if resolve("ctrl+shift+p") != "command.palette" || resolve("ctrl+p") != "file.quickOpen" {
		t.Fatal("default bindings missing")
	}

	// Open the keymap editor, find the Command Palette binding and edit it.
	a.runCommand("view.keybindings")
	if a.palette == nil || a.palette.Kind != "keymaps" {
		t.Fatalf("keymap palette = %+v", a.palette)
	}
	findItem := func(command, label string) int {
		for i, it := range a.palette.Items {
			if it.Binding != nil && it.Binding.Command == command && it.Binding.Label() == label {
				return i
			}
		}
		return -1
	}
	idx := findItem("command.palette", "Ctrl+Shift+P")
	if idx < 0 {
		t.Fatalf("binding not listed; items=%d", len(a.palette.Items))
	}
	a.palette.Sel = idx
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.input == nil || string(a.input.Text) != "Ctrl+Shift+P" {
		t.Fatalf("edit prompt = %+v", a.input)
	}
	if !strings.Contains(a.input.Title, "Command Palette") {
		t.Fatalf("edit prompt title = %q", a.input.Title)
	}
	a.handleKey(key(tcell.KeyCtrlU, tcell.ModCtrl))
	typeText(a, "ctrl+alt+p")
	rows := renderRows(a, 120, 30)
	if !strings.Contains(dump(rows), "ctrl+alt+p") {
		t.Fatalf("input text not rendered\n%s", dump(rows))
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.input != nil || a.palette == nil || a.palette.Kind != "keymaps" {
		t.Fatalf("after edit: input=%v palette=%+v", a.input != nil, a.palette)
	}
	if !strings.Contains(a.toastText, "Ctrl+Alt+P") {
		t.Fatalf("edit toast = %q", a.toastText)
	}
	user, err := keymap.LoadUserFile(kbPath)
	if err != nil {
		t.Fatal(err)
	}
	sawBind, sawUnbind := false, false
	for _, b := range user {
		if b.Command == "command.palette" && b.Label() == "Ctrl+Alt+P" {
			sawBind = true
		}
		if b.Command == "-" && b.Label() == "Ctrl+Shift+P" && b.When == "" {
			sawUnbind = true
		}
	}
	if !sawBind || !sawUnbind {
		t.Fatalf("keybindings.json entries = %+v (want new binding and old unbind)", user)
	}
	if got := resolve("ctrl+alt+p"); got != "command.palette" {
		t.Fatalf("new shortcut resolves to %q", got)
	}
	if got := resolve("ctrl+shift+p"); got == "command.palette" {
		t.Fatalf("old shortcut still resolves to command.palette")
	}
	// Pressing the new chord opens the command palette.
	a.handleKey(key(tcell.KeyEscape, 0))
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "p", tcell.ModCtrl|tcell.ModAlt))
	if a.palette == nil || a.palette.Kind != "commands" {
		t.Fatalf("new chord did not open command palette: %+v", a.palette)
	}
	a.handleKey(key(tcell.KeyEscape, 0))

	// Invalid input keeps the old shortcut and reports a warning.
	a.openKeymapPalette()
	idx = findItem("command.palette", "Ctrl+Alt+P")
	if idx < 0 {
		t.Fatal("edited user binding not listed")
	}
	a.palette.Sel = idx
	a.handleKey(key(tcell.KeyEnter, 0))
	a.handleKey(key(tcell.KeyCtrlU, tcell.ModCtrl))
	typeText(a, "ctrl+notakey")
	a.handleKey(key(tcell.KeyEnter, 0))
	if !strings.Contains(a.toastText, "unknown") || resolve("ctrl+alt+p") != "command.palette" {
		t.Fatalf("invalid chord handling: toast=%q resolved=%q", a.toastText, resolve("ctrl+alt+p"))
	}

	// Delete removes a default binding by writing an unbind entry.
	a.handleKey(key(tcell.KeyEscape, 0))
	a.openKeymapPalette()
	idx = findItem("file.quickOpen", "Ctrl+P")
	if idx < 0 {
		t.Fatal("Ctrl+P binding not listed")
	}
	a.palette.Sel = idx
	a.handleKey(key(tcell.KeyDelete, 0))
	if a.palette != nil {
		t.Fatal("palette should close after Delete")
	}
	if got := resolve("ctrl+p"); got == "file.quickOpen" {
		t.Fatalf("deleted binding still resolves to %q", got)
	}
	if !strings.Contains(a.toastText, "Removed shortcut Ctrl+P") {
		t.Fatalf("delete toast = %q", a.toastText)
	}
	user, _ = keymap.LoadUserFile(kbPath)
	foundUnbind := false
	for _, b := range user {
		if b.Command == "-" && b.Label() == "Ctrl+P" {
			foundUnbind = true
		}
	}
	if !foundUnbind {
		t.Fatalf("Ctrl+P unbind not persisted: %+v", user)
	}

	// Reset clears every custom entry and restores the preset defaults.
	a.runCommand("keymap.resetUser")
	if a.input == nil {
		t.Fatal("reset prompt did not open")
	}
	typeText(a, "yes")
	a.handleKey(key(tcell.KeyEnter, 0))
	if got := resolve("ctrl+p"); got != "file.quickOpen" {
		t.Fatalf("after reset ctrl+p resolves to %q", got)
	}
	if got := resolve("ctrl+shift+p"); got != "command.palette" {
		t.Fatalf("after reset ctrl+shift+p resolves to %q", got)
	}
	user, err = keymap.LoadUserFile(kbPath)
	if err != nil || len(user) != 0 {
		t.Fatalf("after reset user file = %+v err=%v", user, err)
	}
}

func TestSystemClipboardReadWriteFallback(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	tb.Buf.MoveTo(0, 0, false)
	sys := "from OS"
	a.clipRead = func() (string, error) { return sys, nil }
	a.clipWrite = func(s string) error { sys = s; return nil }
	// Paste takes the system clipboard contents, normalizing CRLF.
	sys = "line1\r\nline2"
	a.runCommand("editor.paste")
	if tb.Buf.LineCount() < 2 || tb.Buf.Line(0) != "line1" || !strings.HasPrefix(tb.Buf.Line(1), "line2") {
		t.Fatalf("paste from system clipboard = %#v", tb.Buf.Doc.Lines)
	}
	if strings.Contains(strings.Join(tb.Buf.Doc.Lines, "\n"), "\r") {
		t.Fatal("CRLF was not normalized on paste")
	}
	// Copy writes the selection to the system clipboard.
	tb.Buf.SelectRange(0, 0, 0, 5)
	a.runCommand("editor.copy")
	if sys != "line1" {
		t.Fatalf("system clipboard after copy = %q, want line1", sys)
	}
}

func TestGutterStylesSyntaxToggleAndFullLineSelection(t *testing.T) {
	a, root := newTestApp(t)
	path := filepath.Join(root, "flow.go")
	body := "func main() {\n    if x {\n        inner()\n    }\n    after()\n}\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	total := tb.Buf.LineCount()
	digits := max(2, len(itoa(total)))
	for _, tc := range []struct {
		style string
		want  int
	}{
		{"minimal", digits + 1},
		{"compact", digits + 3},
		{"extended", digits + 5},
	} {
		a.cfg.GutterStyle = tc.style
		renderRows(a, 120, 30)
		if a.geom.gutterW != tc.want {
			t.Fatalf("gutter style %q: gutterW = %d, want %d", tc.style, a.geom.gutterW, tc.want)
		}
	}
	// No line numbers: minimal collapses to zero, others keep marker columns.
	a.cfg.ShowLineNumbers = false
	a.cfg.GutterStyle = "minimal"
	renderRows(a, 120, 30)
	if a.geom.gutterW != 0 {
		t.Fatalf("minimal without line numbers gutterW = %d", a.geom.gutterW)
	}
	a.cfg.GutterStyle = "extended"
	renderRows(a, 120, 30)
	if a.geom.gutterW != 4 {
		t.Fatalf("extended without line numbers gutterW = %d", a.geom.gutterW)
	}
	a.cfg.ShowLineNumbers = true

	// Extended gutter draws a fold chevron at column 2 of the gutter; folding
	// flips it to the collapsed marker.
	tb.Buf.MoveTo(1, 0, false) // the "if x {" block (indented one level)
	if !tb.Buf.ToggleFold(1) {
		t.Fatal("failed to fold block header")
	}
	a.cfg.GutterStyle = "extended"
	c := ui.NewCanvas(120, 30)
	a.Render(c)
	cell := func(row int) string { return c.Cells[(a.geom.editorY+row)*c.W+a.geom.editorX+2].Ch }
	if cell(1) != glyphChevRight {
		t.Fatalf("folded header marker = %q, want %q", cell(1), glyphChevRight)
	}
	if cell(0) != glyphChevDown {
		t.Fatalf("unfolded foldable header marker = %q, want %q", cell(0), glyphChevDown)
	}
	// Folded content lines are hidden: "inner()" is no longer rendered and the
	// summary shows on the header row.
	if strings.Contains(dump(renderRows(a, 120, 30)), "inner()") {
		t.Fatalf("folded child line still rendered\n%s", dump(renderRows(a, 120, 30)))
	}

	// Syntax highlighting toggle updates settings and persists.
	a.runCommand("view.toggleSyntaxHighlight")
	if a.cfg.SyntaxHighlightOn() {
		t.Fatal("toggle should turn syntax highlighting off")
	}
	if data, err := os.ReadFile(filepath.Join(theme.Dir(), "settings.json")); err != nil || !strings.Contains(string(data), `"syntaxHighlight": false`) {
		t.Fatalf("settings.json after toggle = %s err=%v", data, err)
	}
	a.runCommand("view.toggleSyntaxHighlight")
	if !a.cfg.SyntaxHighlightOn() {
		t.Fatal("second toggle should turn syntax highlighting on")
	}

	// Full line selection: off highlights one cell for the selected line
	// break; on extends the selection highlight to the editor's right edge.
	selPath := filepath.Join(root, "sel.txt")
	if err := os.WriteFile(selPath, []byte("aaaa\nbbbb\ncccc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(selPath); err != nil {
		t.Fatal(err)
	}
	st := a.ActiveTab()
	st.Buf.SelectRange(0, 1, 1, 2)
	textX := a.geom.editorX + a.geom.gutterW
	bgOf := func(full bool) tcell.Color {
		a.cfg.FullLineSelection = full
		cv := ui.NewCanvas(120, 30)
		a.Render(cv)
		y := a.geom.editorY
		return cv.Cells[y*cv.W+textX+12].Style.GetBackground()
	}
	if got := bgOf(false); got == a.th.Selection.GetBackground() {
		t.Fatal("fullLineSelection off should not extend highlight to the right edge")
	}
	if got := bgOf(true); got != a.th.Selection.GetBackground() {
		t.Fatalf("fullLineSelection on should highlight to the right edge; bg=%v want %v", got, a.th.Selection.GetBackground())
	}
	// The cell right after the line text is highlighted in both modes.
	a.cfg.FullLineSelection = false
	cv := ui.NewCanvas(120, 30)
	a.Render(cv)
	y := a.geom.editorY
	if got := cv.Cells[y*cv.W+textX+4].Style.GetBackground(); got != a.th.Selection.GetBackground() {
		t.Fatalf("selected line-break cell bg = %v, want selection %v", got, a.th.Selection.GetBackground())
	}
}

var _ = core.Pos{}

func TestSidebarResizeDragPersistsWidth(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	renderRows(a, 170, 40)
	oldW := a.geom.sidebar.W
	bx := a.geom.editorX - 1
	y := a.geom.bodyY + 5
	// Press on the sidebar's right edge starts a resize drag and does not move
	// the caret or focus the sidebar.
	tb := a.ActiveTab()
	cur := tb.Buf.Cursor
	clickAt(a, bx, y)
	if !a.dragSidebar {
		t.Fatal("press on sidebar edge should start a resize drag")
	}
	if a.focus == focusExplorer || tb.Buf.Cursor != cur {
		t.Fatalf("resize press changed focus/cursor: focus=%d cursor=%+v", a.focus, tb.Buf.Cursor)
	}
	// Drag 16 cells to the right and release.
	a.handleMouse(tcell.NewEventMouse(bx+16, y, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(bx+16, y, tcell.ButtonNone, tcell.ModNone))
	if a.dragSidebar {
		t.Fatal("release should end the resize drag")
	}
	renderRows(a, 170, 40)
	if a.geom.sidebar.W != oldW+16 {
		t.Fatalf("sidebar width after drag = %d, want %d", a.geom.sidebar.W, oldW+16)
	}
	if a.geom.editorX != activityBarWidth+a.geom.sidebar.W {
		t.Fatalf("editor X = %d after resize (sidebar ends %d)", a.geom.editorX, activityBarWidth+a.geom.sidebar.W)
	}
	// Width is written back to settings.json.
	if a.cfg.ExplorerWidth != oldW+16 {
		t.Fatalf("cfg.ExplorerWidth = %d, want %d", a.cfg.ExplorerWidth, oldW+16)
	}
	data, err := os.ReadFile(filepath.Join(theme.Dir(), "settings.json"))
	if err != nil {
		t.Fatalf("settings.json not saved: %v", err)
	}
	if !strings.Contains(string(data), `"explorerWidth": `+itoa(oldW+16)) {
		t.Fatalf("settings.json missing new explorerWidth:/n%s", data)
	}
	// Dragging far left clamps to the minimum width.
	bx = a.geom.editorX - 1
	clickAt(a, bx, y)
	a.handleMouse(tcell.NewEventMouse(0, y, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(0, y, tcell.ButtonNone, tcell.ModNone))
	if a.sidebarWidth != 16 {
		t.Fatalf("sidebar width clamp = %d, want 16", a.sidebarWidth)
	}
}

func TestNativeLinksEmitOSC8AndKeepFileLinksInEditor(t *testing.T) {
	a, root := newTestApp(t)
	path := filepath.Join(root, "links.txt")
	if err := os.WriteFile(path, []byte("see https://example.com/a. and main.go:3:6\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	renderRows(a, 120, 30)
	urlX := a.geom.editorX + a.geom.gutterW + 5
	y := a.geom.editorY
	urlOf := func() string {
		cv := ui.NewCanvas(120, 30)
		a.Render(cv)
		_, u := cv.Cells[y*cv.W+urlX].Style.GetUrl()
		return u
	}
	// Default: no OSC 8 link attached.
	if u := urlOf(); u != "" {
		t.Fatalf("linksNative off should not attach a URL, got %q", u)
	}
	// With linksNative on, URL cells carry the trimmed URL.
	on := true
	a.cfg.LinksNative = &on
	if u := urlOf(); u != "https://example.com/a" {
		t.Fatalf("OSC 8 URL = %q, want https://example.com/a", u)
	}
	// Ctrl+click on a web URL lets the terminal handle it (no browser launch).
	opened := 0
	a.openURLFunc = func(string) error { opened++; return nil }
	a.handleMouse(tcell.NewEventMouse(urlX, y, tcell.Button1, tcell.ModCtrl))
	if opened != 0 {
		t.Fatalf("native links should not launch the browser (opened %d times)", opened)
	}
	// File references still open inside the editor even in native mode.
	fileX := a.geom.editorX + a.geom.gutterW + 31 // inside main.go:3:6
	renderRows(a, 120, 30)
	a.handleMouse(tcell.NewEventMouse(a.geom.editorX+a.geom.gutterW+31, y, tcell.Button1, tcell.ModCtrl))
	_ = fileX
	if tb := a.ActiveTab(); tb == nil || !strings.HasSuffix(tb.Buf.Doc.Path, "main.go") {
		t.Fatalf("file link did not open in editor: %+v", a.ActiveTab())
	}
	if line, col := a.cursorPos(); line != 2 || col != 5 {
		t.Fatalf("file link cursor = %d,%d, want 2,5", line, col)
	}
}
