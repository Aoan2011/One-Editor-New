package app

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/search"
)

func treeIndex(a *App, rel string) int {
	for i, r := range a.tree {
		if r.Node.Rel == rel {
			return i
		}
	}
	return -1
}

func TestExplorerCRUDAndContextMenu(t *testing.T) {
	a, root := newTestApp(t)
	trashDir := t.TempDir()
	a.trashMove = func(p string) error {
		if err := os.MkdirAll(trashDir, 0o755); err != nil {
			return err
		}
		return os.Rename(p, filepath.Join(trashDir, filepath.Base(p)))
	}
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.reloadTree()
	a.showExplorer()
	idx := treeIndex(a, "notes")
	if idx < 0 {
		t.Fatalf("notes folder missing from tree: %+v", a.tree)
	}
	a.treeSel = idx

	// a: New File in the selected folder; nested "/" paths are allowed and the
	// new file opens.
	a.handleKey(runeKey("a"))
	if a.input == nil || !strings.Contains(a.input.Title, "New File (in notes)") {
		t.Fatalf("new file prompt = %+v", a.input)
	}
	typeText(a, "deep/new.txt")
	a.handleKey(key(tcell.KeyEnter, 0))
	newPath := filepath.Join(root, "notes", "deep", "new.txt")
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("new file not created: %v", err)
	}
	if tb := a.ActiveTab(); tb == nil || tb.Buf.Doc.Path != newPath {
		t.Fatalf("new file should open, active = %+v", a.ActiveTab())
	}
	if got := a.tree[a.treeSel].Node.Rel; got != "notes/deep/new.txt" {
		t.Fatalf("tree selection after new file = %q", got)
	}

	// A: New Folder in selected folder.
	a.showExplorer()
	a.treeSel = treeIndex(a, "notes")
	a.handleKey(runeKey("A"))
	if a.input == nil || !strings.Contains(a.input.Title, "New Folder (in notes)") {
		t.Fatalf("new folder prompt = %+v", a.input)
	}
	typeText(a, "sub")
	a.handleKey(key(tcell.KeyEnter, 0))
	if fi, err := os.Stat(filepath.Join(root, "notes", "sub")); err != nil || !fi.IsDir() {
		t.Fatalf("new folder not created: %v", err)
	}
	if got := a.tree[a.treeSel].Node.Rel; got != "notes/sub" {
		t.Fatalf("tree selection after new folder = %q", got)
	}
	// Invalid names are rejected without touching the filesystem.
	before := len(a.tree)
	a.handleKey(runeKey("a"))
	typeText(a, "../escape.txt")
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.input != nil {
		t.Fatal("invalid new-file prompt should close after submit")
	}
	if _, err := os.Stat(filepath.Join(root, "..", "escape.txt")); err == nil {
		t.Fatal("path traversal created a file outside the workspace")
	}
	if len(a.tree) != before {
		t.Fatalf("invalid name changed tree rows: %d -> %d", before, len(a.tree))
	}
	if !strings.Contains(a.toastText, "leave the selected folder") {
		t.Fatalf("invalid name toast = %q", a.toastText)
	}

	// F2: rename main.go; the open tab retargets to the new path.
	mainIdx := treeIndex(a, "main.go")
	a.showExplorer()
	a.treeSel = mainIdx
	a.handleKey(key(tcell.KeyF2, 0))
	if a.input == nil || string(a.input.Text) != "main.go" {
		t.Fatalf("rename prompt = %+v", a.input)
	}
	a.handleKey(key(tcell.KeyCtrlU, tcell.ModCtrl))
	typeText(a, "renamed.go")
	a.handleKey(key(tcell.KeyEnter, 0))
	renamed := filepath.Join(root, "renamed.go")
	if _, err := os.Stat(renamed); err != nil {
		t.Fatalf("renamed.go missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "main.go")); err == nil {
		t.Fatal("main.go should be gone after rename")
	}
	tab := tabByBase(a, "renamed.go")
	if tab == nil || tab.Buf.Doc.Path != renamed || tab.Lang != "go" || tabName(tab) != "renamed.go" {
		t.Fatalf("open tab not retargeted: %+v", tab)
	}
	if got := a.tree[a.treeSel].Node.Rel; got != "renamed.go" {
		t.Fatalf("tree selection after rename = %q", got)
	}
	// Renaming onto an existing name is rejected.
	a.showExplorer()
	a.treeSel = treeIndex(a, "README.md")
	a.handleKey(key(tcell.KeyF2, 0))
	a.handleKey(key(tcell.KeyCtrlU, tcell.ModCtrl))
	typeText(a, "renamed.go")
	a.handleKey(key(tcell.KeyEnter, 0))
	if !strings.Contains(a.toastText, "already exists") {
		t.Fatalf("rename collision toast = %q", a.toastText)
	}

	// d: duplicate README.md twice -> "README copy.md", "README copy 2.md".
	a.showExplorer()
	a.treeSel = treeIndex(a, "README.md")
	a.handleKey(runeKey("d"))
	if _, err := os.Stat(filepath.Join(root, "README copy.md")); err != nil {
		t.Fatalf("first duplicate missing: %v", err)
	}
	if got := a.tree[a.treeSel].Node.Rel; got != "README.md" {
		t.Fatalf("selection after duplicate = %q, want source row", got)
	}
	a.handleKey(runeKey("d"))
	if _, err := os.Stat(filepath.Join(root, "README copy 2.md")); err != nil {
		t.Fatalf("second duplicate missing: %v", err)
	}
	// Duplicate a directory tree.
	a.showExplorer()
	a.treeSel = treeIndex(a, "notes")
	a.handleKey(runeKey("d"))
	if _, err := os.Stat(filepath.Join(root, "notes copy", "deep", "new.txt")); err != nil {
		t.Fatalf("directory duplicate missing nested file: %v", err)
	}

	// y: copy absolute path to the clipboard.
	a.showExplorer()
	a.treeSel = treeIndex(a, "README.md")
	a.handleKey(runeKey("y"))
	if a.clipboard != filepath.Join(root, "README.md") {
		t.Fatalf("copied path = %q", a.clipboard)
	}

	// Right-click a row: Explorer context menu with all actions.
	renderRows(a, 150, 42)
	rowIdx := treeIndex(a, "README.md")
	a.treeSel = rowIdx
	renderRows(a, 150, 42)
	// Find the row rect for README.md (treeRowRects are indexed from treeScroll).
	ri := rowIdx - a.treeScroll
	rr := a.geom.treeRowRects[ri]
	a.handleMouse(tcell.NewEventMouse(rr.X+3, rr.Y, tcell.Button3, tcell.ModNone))
	if a.menu == nil || a.menu.Title != "README.md" {
		t.Fatalf("explorer context menu = %+v", a.menu)
	}
	labels := ""
	for _, it := range a.menu.Items {
		labels += it.Label + "|"
	}
	for _, want := range []string{"New File…", "New Folder…", "Rename…", "Duplicate", "Delete (Trash)…", "Copy Path", "Refresh"} {
		if !strings.Contains(labels, want) {
			t.Fatalf("explorer menu missing %q (%s)", want, labels)
		}
	}
	a.handleKey(key(tcell.KeyEscape, 0))

	// Root row menu omits Rename/Duplicate/Delete.
	a.treeSel = 0
	renderRows(a, 150, 42)
	rr = a.geom.treeRowRects[0]
	a.handleMouse(tcell.NewEventMouse(rr.X+3, rr.Y, tcell.Button3, tcell.ModNone))
	if a.menu == nil {
		t.Fatal("root context menu did not open")
	}
	for _, it := range a.menu.Items {
		switch it.Label {
		case "Rename…", "Duplicate", "Delete (Trash)…":
			t.Fatalf("root menu should not offer %q", it.Label)
		}
	}
	a.handleKey(key(tcell.KeyEscape, 0))

	// Delete: typed confirmation, moves to the trash backend, removes the
	// folder from disk/tree and closes its tabs.
	notesIdx := treeIndex(a, "notes")
	a.showExplorer()
	a.treeSel = notesIdx
	a.handleKey(key(tcell.KeyDelete, 0))
	if a.input == nil || !strings.Contains(a.input.Title, "Delete notes?") {
		t.Fatalf("delete prompt = %+v", a.input)
	}
	// A wrong confirmation cancels.
	typeText(a, "no")
	a.handleKey(key(tcell.KeyEnter, 0))
	if _, err := os.Stat(filepath.Join(root, "notes")); err != nil {
		t.Fatal("cancelled delete removed the folder")
	}
	a.showExplorer()
	a.treeSel = treeIndex(a, "notes")
	a.handleKey(key(tcell.KeyDelete, 0))
	typeText(a, "yes")
	a.handleKey(key(tcell.KeyEnter, 0))
	if _, err := os.Stat(filepath.Join(root, "notes")); err == nil {
		t.Fatal("deleted folder still exists in workspace")
	}
	if _, err := os.Stat(filepath.Join(trashDir, "notes")); err != nil {
		t.Fatalf("folder was not moved to trash backend: %v", err)
	}
	if treeIndex(a, "notes") >= 0 {
		t.Fatal("deleted folder still listed in tree")
	}
	if !strings.Contains(a.toastText, "Moved notes to Trash") {
		t.Fatalf("delete toast = %q", a.toastText)
	}

	// Dirty buffer under target blocks delete/rename.
	tab = tabByBase(a, "renamed.go")
	if tab == nil {
		t.Fatal("renamed.go tab missing")
	}
	tab.Buf.MoveTo(0, 0, false)
	a.handleKey(runeKey("Z")) // focus editor? handleKey writes to active tab
	if a.ActiveTab() != tab {
		a.switchGroup(0)
		a.active = indexOfTab(a.tabs, tab)
		a.syncGroup()
	}
	if !tab.Buf.Doc.Dirty {
		tab.Buf.InsertRune('Z')
	}
	a.showExplorer()
	a.treeSel = treeIndex(a, "renamed.go")
	a.handleKey(key(tcell.KeyDelete, 0))
	if a.input != nil {
		t.Fatal("dirty file should block delete before prompting")
	}
	if !strings.Contains(a.toastText, "unsaved files") {
		t.Fatalf("dirty delete toast = %q", a.toastText)
	}
	if _, err := os.Stat(renamed); err != nil {
		t.Fatal("dirty file was removed")
	}
}

func TestQuickOpenHelpHistoryAndPersistence(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	// Command palette MRU: the most recently run command comes first.
	a.runCommand("editor.selectAll")
	a.runCommand("sidebar.toggle")
	a.runCommand("editor.goToLine")
	a.handleKey(key(tcell.KeyEscape, 0)) // close input
	if len(a.cmdHistory) != 3 || a.cmdHistory[0] != "editor.goToLine" || a.cmdHistory[1] != "sidebar.toggle" {
		t.Fatalf("cmdHistory = %v", a.cmdHistory)
	}
	a.openCommandPalette()
	if a.palette == nil || len(a.palette.Items) < 2 {
		t.Fatal("command palette not populated")
	}
	if a.palette.Items[0].Label != "Go to Line…" || a.palette.Items[1].Label != "Toggle Explorer" {
		t.Fatalf("MRU ordering: first items = %q, %q", a.palette.Items[0].Label, a.palette.Items[1].Label)
	}
	// Running the same command moves it to the front without duplication.
	a.handleKey(key(tcell.KeyEscape, 0))
	a.runCommand("editor.selectAll")
	if len(a.cmdHistory) != 3 || a.cmdHistory[0] != "editor.selectAll" {
		t.Fatalf("cmdHistory after repeat = %v", a.cmdHistory)
	}
	// History is persisted to state.json and reloaded by a new app instance.
	data, err := os.ReadFile(filepath.Join(os.Getenv("OEN_CONFIG_DIR"), "state.json"))
	if err != nil || !strings.Contains(string(data), "editor.selectAll") {
		t.Fatalf("state.json = %s err=%v", data, err)
	}
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	b := New(nil, cfg, root)
	t.Cleanup(b.CloseLSP)
	if len(b.cmdHistory) != 3 || b.cmdHistory[0] != "editor.selectAll" || b.cmdHistory[1] != "editor.goToLine" {
		t.Fatalf("reloaded cmdHistory = %v", b.cmdHistory)
	}

	// "?" in quick open switches to Help topics; typing filters them.
	a.handleKey(key(tcell.KeyEscape, 0))
	a.openFilePalette()
	typeText(a, "?")
	if a.palette == nil || a.palette.Kind != "help" || a.palette.Title != "Help Topics" {
		t.Fatalf("? did not open help palette: %+v", a.palette)
	}
	labels := strings.Join(paletteLabels(a), "\n")
	for _, want := range []string{"Keyboard Shortcuts", "Command Palette", "Multi-cursor Editing", "Settings"} {
		if !strings.Contains(labels, want) {
			t.Fatalf("help topics missing %q\n%s", want, labels)
		}
	}
	typeText(a, "keyboard")
	if len(a.palette.Items) == 0 || a.palette.Items[0].Label != "Keyboard Shortcuts" {
		t.Fatalf("filtered help = %v", paletteLabels(a))
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.palette == nil || a.palette.Kind != "keymaps" {
		t.Fatalf("help topic action did not open keymap palette: %+v", a.palette)
	}
	// "?" in the command palette opens help too.
	a.openCommandPalette()
	typeText(a, "?")
	if a.palette == nil || a.palette.Kind != "help" {
		t.Fatalf("? in command palette: %+v", a.palette)
	}
}

func setupSearchWorkspace(t *testing.T, a *App, root string) {
	t.Helper()
	files := map[string]string{
		"a.txt":             "beta one\nbeta two\nbeta three\n",
		"b.md":              "BETA upper\nnothing\n",
		"sub/c.go":          "package sub\n// beta in go\n",
		"other/d.txt":       "no match here\n",
		"notes/scratch.txt": "scratch only\n",
	}
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.reloadTree()
}

func TestSidebarSearchViewResultsOptionsAndTree(t *testing.T) {
	a, root := newTestApp(t)
	setupSearchWorkspace(t, a, root)
	if err := a.OpenPath(filepath.Join(root, "other", "d.txt")); err != nil {
		t.Fatal(err)
	}
	a.sidebarWidth = 38
	a.showSidebarView(sidebarSearch)
	a.searchView.Query = "beta"
	a.runSidebarSearchNow()
	if a.searchView.Err != "" {
		t.Fatalf("search error: %s", a.searchView.Err)
	}
	// Smart-case finds lowercase "beta" (3 in a.txt + 1 in sub/c.go) and "BETA"
	// in b.md: 5 matches in 3 files.
	if len(a.searchView.Results) != 5 {
		t.Fatalf("results = %+v, want 5", a.searchView.Results)
	}
	rows := a.searchRows()
	if len(rows) != 8 { // 3 file headers + 5 matches
		t.Fatalf("rows = %d, want 8", len(rows))
	}
	out := dump(renderRows(a, 150, 40))
	for _, want := range []string{"5 results in 3 files", "a.txt", "(3)", "beta one", "b.md", "sub/c.go", "Aa", "inc", "exc"} {
		if !strings.Contains(out, want) {
			t.Fatalf("search sidebar missing %q\n%s", want, out)
		}
	}
	if len(a.geom.searchChipRects) != 5 {
		t.Fatalf("chip rects = %d, want 5", len(a.geom.searchChipRects))
	}

	// Alt+C toggles case sensitivity: only lowercase beta remains (4 matches).
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModAlt))
	if !a.searchView.CaseSensitive || !a.searchView.debouncePending {
		t.Fatalf("Alt+C: case=%v pending=%v", a.searchView.CaseSensitive, a.searchView.debouncePending)
	}
	a.runSidebarSearchNow()
	if len(a.searchView.Results) != 4 {
		t.Fatalf("case-sensitive results = %d, want 4", len(a.searchView.Results))
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModAlt)) // back to smart-case
	a.runSidebarSearchNow()
	if len(a.searchView.Results) != 5 {
		t.Fatalf("smart-case results after toggling back = %d, want 5", len(a.searchView.Results))
	}

	// Tree collapse/expand: select the first file header and use Left/Right.
	a.searchView.Sel = 0
	a.handleKey(key(tcell.KeyLeft, 0))
	if !a.searchView.Collapsed["a.txt"] || len(a.searchRows()) != 5 {
		t.Fatalf("Left should collapse a.txt: collapsed=%v rows=%d", a.searchView.Collapsed["a.txt"], len(a.searchRows()))
	}
	a.handleKey(key(tcell.KeyRight, 0))
	if a.searchView.Collapsed["a.txt"] || len(a.searchRows()) != 8 {
		t.Fatalf("Right should expand a.txt: rows=%d", len(a.searchRows()))
	}
	// Clicking the file chevron collapses it; clicking chip Aa toggles option.
	renderRows(a, 150, 40)
	// rows: header a.txt at index 0 -> sideRowRects[0]
	hr := a.geom.sideRowRects[0]
	clickAt(a, hr.X+2, hr.Y)
	if !a.searchView.Collapsed["a.txt"] {
		t.Fatal("clicking chevron should collapse the file group")
	}
	renderRows(a, 150, 40)
	ch := a.geom.searchChipRects[1]
	clickAt(a, ch.X+1, ch.Y)
	if !a.searchView.CaseSensitive {
		t.Fatal("clicking Aa chip should toggle case sensitivity")
	}
	ch = a.geom.searchChipRects[1]
	clickAt(a, ch.X+1, ch.Y) // back off
	// Clear chip resets query and results.
	renderRows(a, 150, 40)
	ch = a.geom.searchChipRects[0]
	clickAt(a, ch.X+1, ch.Y)
	if a.searchView.Query != "" || len(a.searchView.Results) != 0 {
		t.Fatalf("clear chip: query=%q results=%d", a.searchView.Query, len(a.searchView.Results))
	}

	// Include glob limits results to Go files.
	a.searchView.Query = "beta"
	a.searchView.Include = "*.go"
	a.runSidebarSearchNow()
	if len(a.searchView.Results) != 1 || a.searchView.Results[0].Path != "sub/c.go" {
		t.Fatalf("include *.go results = %+v", a.searchView.Results)
	}
	a.searchView.Include = ""
	a.searchView.Exclude = "sub/**"
	a.runSidebarSearchNow()
	if len(a.searchView.Results) != 4 {
		t.Fatalf("exclude sub/** results = %d, want 4 (a.txt x3 + b.md)", len(a.searchView.Results))
	}
	for _, m := range a.searchView.Results {
		if strings.HasPrefix(m.Path, "sub/") {
			t.Fatalf("excluded path returned: %+v", m)
		}
	}
	a.searchView.Exclude = "**"
	a.runSidebarSearchNow()
	if len(a.searchView.Results) != 0 {
		t.Fatalf("exclude ** results = %d, want 0", len(a.searchView.Results))
	}
	a.searchView.Exclude = ""

	// Regex mode with capture: "be+ta" matches beta/BETA; invalid regex errors.
	a.searchView.Query = "be+ta"
	a.searchView.Regex = true
	a.runSidebarSearchNow()
	if len(a.searchView.Results) != 5 {
		t.Fatalf("regex results = %d, want 5", len(a.searchView.Results))
	}
	a.searchView.Query = "("
	a.runSidebarSearchNow()
	if a.searchView.Err == "" {
		t.Fatal("invalid regex should set Err")
	}
	out = dump(renderRows(a, 150, 40))
	if !strings.Contains(out, "Error:") {
		t.Fatalf("error summary missing\n%s", out)
	}
	a.searchView.Regex = false

	// Enter on a match row jumps to the file/line/col. Rows for a.txt:
	// header, line1, line2, line3.
	a.searchView.Query = "beta"
	a.runSidebarSearchNow()
	// a.txt was collapsed by the chevron click above; expand it again.
	a.searchView.Sel = 0
	a.handleKey(key(tcell.KeyRight, 0))
	if a.searchView.Collapsed["a.txt"] || len(a.searchRows()) != 8 {
		t.Fatalf("a.txt should expand again: rows=%d", len(a.searchRows()))
	}
	renderRows(a, 150, 40)
	a.handleKey(key(tcell.KeyDown, 0)) // header -> first match
	a.handleKey(key(tcell.KeyDown, 0)) // second match ("beta two", line 2 col 1)
	renderRows(a, 150, 40)
	a.handleKey(key(tcell.KeyEnter, 0))
	tb := a.ActiveTab()
	if tb == nil || !strings.HasSuffix(tb.Buf.Doc.Path, "a.txt") {
		t.Fatalf("Enter on result opened %+v", a.ActiveTab())
	}
	if line, col := a.cursorPos(); line != 1 || col != 0 {
		t.Fatalf("search jump cursor = %d,%d, want 1,0", line, col)
	}

	// Selection prefill: selecting text and opening the Search view sets the query.
	a.handleKey(key(tcell.KeyEscape, 0))
	tb.Buf.SelectRange(0, 0, 0, 4) // "beta"
	a.showSidebarView(sidebarSearch)
	if a.searchView.Query != "beta" || !a.searchView.debouncePending {
		t.Fatalf("selection prefill: query=%q pending=%v", a.searchView.Query, a.searchView.debouncePending)
	}
	a.runSidebarSearchNow()
	if len(a.searchView.Results) != 5 {
		t.Fatalf("prefilled results = %d", len(a.searchView.Results))
	}
}

func TestSidebarSearchDebounceAndReplaceInFiles(t *testing.T) {
	a, root := newTestApp(t)
	setupSearchWorkspace(t, a, root)
	now := time.Unix(1700000000, 0)
	a.now = func() time.Time { return now }
	var calls int32
	a.searchOptsFn = func(r, q string, opts search.Options) ([]search.Match, error) {
		atomic.AddInt32(&calls, 1)
		return []search.Match{{Path: "a.txt", Line: 2, Col: 1, Text: "beta two", Positions: []int{0}}}, nil
	}
	if err := a.OpenPath(filepath.Join(root, "other", "d.txt")); err != nil {
		t.Fatal(err)
	}
	a.showSidebarView(sidebarSearch)
	a.focus = focusExplorer
	// Type "b": search is debounced 150ms.
	a.handleKey(runeKey("b"))
	if !a.searchView.debouncePending || a.searchView.Query != "b" {
		t.Fatalf("query=%q pending=%v", a.searchView.Query, a.searchView.debouncePending)
	}
	now = now.Add(149 * time.Millisecond)
	a.tick()
	if atomic.LoadInt32(&calls) != 0 || !a.searchView.debouncePending {
		t.Fatalf("search started before debounce elapsed (calls=%d pending=%v)", calls, a.searchView.debouncePending)
	}
	now = now.Add(time.Millisecond)
	a.tick()
	if a.searchView.debouncePending {
		t.Fatal("debounce timer should fire at 150ms")
	}
	waitPosted(t, a, func() bool { return !a.searchView.Searching })
	if atomic.LoadInt32(&calls) != 1 || len(a.searchView.Results) != 1 {
		t.Fatalf("calls=%d results=%d", calls, len(a.searchView.Results))
	}

	// Replace in files: replaces matching files, reloads clean open tabs and
	// refreshes the workspace tree.
	a.searchOptsFn = nil
	if err := a.OpenPath(filepath.Join(root, "a.txt")); err != nil {
		t.Fatal(err)
	}
	a.searchView.Query = "beta"
	a.searchView.Regex = false
	a.searchView.CaseSensitive = true // match lowercase beta only, leaving "BETA"
	a.searchView.Include = ""
	a.searchView.Exclude = ""
	a.runSidebarSearchNow()
	a.replaceInFiles("beta", "delta")
	content, err := os.ReadFile(filepath.Join(root, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "beta") || strings.Count(string(content), "delta") != 3 {
		t.Fatalf("a.txt after replace = %q", content)
	}
	bcontent, _ := os.ReadFile(filepath.Join(root, "b.md"))
	if !strings.Contains(string(bcontent), "BETA upper") {
		t.Fatalf("case-sensitive replace should not touch BETA: %q", bcontent)
	}
	tb := tabByBase(a, "a.txt")
	if tb == nil || tb.Buf.Line(0) != "delta one" || tb.Buf.Doc.Dirty {
		t.Fatalf("open tab after replace = %+v", tb)
	}
	if !strings.Contains(a.toastText, "Replaced 4 occurrence(s) in 2 file(s)") {
		t.Fatalf("replace toast = %q (a.txt 3 + sub/c.go 1)", a.toastText)
	}
	// The sidebar results were refreshed for the new content.
	if len(a.searchView.Results) != 0 {
		t.Fatalf("stale search results after replace: %+v", a.searchView.Results)
	}

	// Replace flow prompts for find and replacement when the query is empty.
	label := "beta"
	_ = label
	a.searchView.Query = ""
	a.searchReplaceFlow()
	if a.input == nil || !strings.Contains(a.input.Title, "Replace in files — find") {
		t.Fatalf("replace find prompt = %+v", a.input)
	}
	typeText(a, "delta")
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.input == nil || !strings.Contains(a.input.Title, "Replace with") {
		t.Fatalf("replace with prompt = %+v", a.input)
	}
	typeText(a, "gamma")
	a.handleKey(key(tcell.KeyEnter, 0))
	content, _ = os.ReadFile(filepath.Join(root, "a.txt"))
	if strings.Count(string(content), "gamma") != 3 {
		t.Fatalf("a.txt after flow replace = %q", content)
	}
	// sub/c.go had one "delta" as well: 4 occurrences in 2 files.
	if !strings.Contains(a.toastText, "Replaced 4 occurrence(s) in 2 file(s)") {
		t.Fatalf("flow replace toast = %q", a.toastText)
	}
}
