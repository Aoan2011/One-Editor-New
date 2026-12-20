package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/search"
)

func TestSidebarTitleStylesActionsAndCollapseAll(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.showExplorer()
	a.toggleTreeDir(treeIndex(a, "notes"))
	if treeIndex(a, "notes/scratch.txt") < 0 {
		t.Fatalf("notes should be expanded: %+v", a.tree)
	}
	// Default "label" style shows the uppercase title and five action buttons.
	out := dump(renderRows(a, 130, 34))
	if !strings.Contains(out, "EXPLORER") {
		t.Fatalf("explorer title missing\n%s", out)
	}
	if len(a.geom.sidebarActionRects) != 5 {
		t.Fatalf("explorer actions = %d, want 5", len(a.geom.sidebarActionRects))
	}
	for i, r := range a.geom.sidebarActionRects {
		if r.W != 3 || r.H != 1 || r.Y != a.geom.sidebar.Y {
			t.Fatalf("action rect %d = %+v", i, r)
		}
	}
	// Clicking Refresh (index 2) runs the action.
	r := a.geom.sidebarActionRects[2]
	clickAt(a, r.X+1, r.Y)
	if !strings.Contains(a.toastText, "Explorer refreshed") {
		t.Fatalf("refresh action toast = %q", a.toastText)
	}
	// Clicking Collapse All (index 3) collapses expanded folders and saves state.
	renderRows(a, 130, 34)
	r = a.geom.sidebarActionRects[3]
	clickAt(a, r.X+1, r.Y)
	if treeIndex(a, "notes/scratch.txt") >= 0 {
		t.Fatalf("collapse all should hide notes children: %+v", a.tree)
	}
	if a.treeSel != 0 || !strings.Contains(a.toastText, "collapsed folders") {
		t.Fatalf("collapse all state: sel=%d toast=%q", a.treeSel, a.toastText)
	}
	// Clicking New File (index 0) opens the input prompt with the root selected.
	renderRows(a, 130, 34)
	r = a.geom.sidebarActionRects[0]
	clickAt(a, r.X+1, r.Y)
	if a.input == nil || !strings.Contains(a.input.Title, "New File") {
		t.Fatalf("new file action prompt = %+v", a.input)
	}
	a.handleKey(key(tcell.KeyEscape, 0))

	// Title style cycles label → label-icon → icon and renders accordingly.
	a.runCommand("view.cycleSidebarTitleStyle")
	if a.sidebarTitleStyle != "label-icon" {
		t.Fatalf("style after 1 cycle = %q", a.sidebarTitleStyle)
	}
	header := renderRows(a, 130, 34)[a.geom.sidebar.Y]
	if !strings.Contains(header, a.sidebarViewGlyph()+" EXPLORER") {
		t.Fatalf("label-icon header = %q", header)
	}
	a.runCommand("view.cycleSidebarTitleStyle")
	if a.sidebarTitleStyle != "icon" {
		t.Fatalf("style after 2 cycles = %q", a.sidebarTitleStyle)
	}
	header = renderRows(a, 130, 34)[a.geom.sidebar.Y]
	if !strings.Contains(header, a.sidebarViewGlyph()) || strings.Contains(header, "EXPLORER") {
		t.Fatalf("icon header = %q", header)
	}
	a.runCommand("view.cycleSidebarTitleStyle")
	if a.sidebarTitleStyle != "label" {
		t.Fatalf("style after 3 cycles = %q", a.sidebarTitleStyle)
	}
	a.runCommand("view.cycleSidebarTitleStyle") // leave on label-icon to test persistence

	// Search view title actions: clear / collapse all / expand all / help.
	a.sidebarWidth = 56
	a.showSidebarView(sidebarSearch)
	a.searchView.Query = "package"
	a.runSidebarSearchNow()
	renderRows(a, 130, 34)
	if len(a.geom.sidebarActionRects) != 4 {
		t.Fatalf("search actions = %d, want 4", len(a.geom.sidebarActionRects))
	}
	allRows := len(a.searchRows())
	r = a.geom.sidebarActionRects[1] // collapse all
	clickAt(a, r.X+1, r.Y)
	if got := len(a.searchRows()); got >= allRows || got == 0 {
		t.Fatalf("search collapse all rows = %d (was %d)", got, allRows)
	}
	renderRows(a, 130, 34)
	r = a.geom.sidebarActionRects[2] // expand all
	clickAt(a, r.X+1, r.Y)
	if got := len(a.searchRows()); got != allRows {
		t.Fatalf("search expand all rows = %d, want %d", got, allRows)
	}
	renderRows(a, 130, 34)
	r = a.geom.sidebarActionRects[0] // clear
	clickAt(a, r.X+1, r.Y)
	if a.searchView.Query != "" || len(a.searchView.Results) != 0 {
		t.Fatalf("search clear action: query=%q results=%d", a.searchView.Query, len(a.searchView.Results))
	}

	// Persisted style survives a restart.
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	b := New(nil, cfg, root)
	t.Cleanup(b.CloseLSP)
	if b.sidebarTitleStyle != "label-icon" {
		t.Fatalf("restored title style = %q", b.sidebarTitleStyle)
	}
	if b.sidebarView != sidebarSearch {
		t.Fatalf("restored sidebar view = %q", b.sidebarView)
	}
}

func TestSearchInlineGlobsTabCycleReplaceCurrentAndCancel(t *testing.T) {
	a, root := newTestApp(t)
	setupSearchWorkspace(t, a, root)
	if err := a.OpenPath(filepath.Join(root, "other", "d.txt")); err != nil {
		t.Fatal(err)
	}
	a.sidebarWidth = 60
	a.showSidebarView(sidebarSearch)
	a.focus = focusExplorer
	a.searchView.Query = "beta"
	a.runSidebarSearchNow()
	if len(a.searchView.Results) != 5 {
		t.Fatalf("baseline results = %d", len(a.searchView.Results))
	}
	// Ctrl+I opens the inline include input (no prompt overlay) and focuses it.
	a.handleKey(key(tcell.KeyCtrlI, tcell.ModCtrl))
	if a.input != nil {
		t.Fatal("Ctrl+I should not open the prompt overlay")
	}
	if !a.searchView.IncludeOpen || a.searchView.Focus != searchFocusInclude {
		t.Fatalf("Ctrl+I: includeOpen=%v focus=%d", a.searchView.IncludeOpen, a.searchView.Focus)
	}
	typeText(a, "*.go")
	if a.searchView.Include != "*.go" || a.searchView.Query != "beta" {
		t.Fatalf("typing include: include=%q query=%q", a.searchView.Include, a.searchView.Query)
	}
	if !a.searchView.debouncePending {
		t.Fatal("editing include should schedule a debounced search")
	}
	a.runSidebarSearchNow()
	if len(a.searchView.Results) != 1 || a.searchView.Results[0].Path != "sub/c.go" {
		t.Fatalf("include *.go results = %+v", a.searchView.Results)
	}
	out := dump(renderRows(a, 150, 42))
	if !strings.Contains(out, "*.go") || !strings.Contains(out, "+ *.go") && !strings.Contains(out, "*.go") {
		t.Fatalf("include row not rendered\n%s", out)
	}
	// Tab cycles query → include → exclude → query among visible inputs.
	// Currently only query + include are visible: Tab from include goes to query.
	a.handleKey(key(tcell.KeyTab, 0))
	if a.searchView.Focus != searchFocusQuery {
		t.Fatalf("Tab from include = %d, want query", a.searchView.Focus)
	}
	a.handleKey(key(tcell.KeyTab, 0))
	if a.searchView.Focus != searchFocusInclude {
		t.Fatalf("Tab from query = %d, want include", a.searchView.Focus)
	}
	// Ctrl+E opens exclude and focuses it; now visible order is query, include, exclude.
	a.handleKey(key(tcell.KeyCtrlE, tcell.ModCtrl))
	if !a.searchView.ExcludeOpen || a.searchView.Focus != searchFocusExclude {
		t.Fatalf("Ctrl+E: excludeOpen=%v focus=%d", a.searchView.ExcludeOpen, a.searchView.Focus)
	}
	typeText(a, "vendor/**")
	if a.searchView.Exclude != "vendor/**" {
		t.Fatalf("exclude = %q", a.searchView.Exclude)
	}
	a.handleKey(key(tcell.KeyTab, 0))
	if a.searchView.Focus != searchFocusQuery {
		t.Fatalf("Tab from exclude = %d, want query (wrap)", a.searchView.Focus)
	}
	a.handleKey(key(tcell.KeyBacktab, 0))
	if a.searchView.Focus != searchFocusExclude {
		t.Fatalf("Shift+Tab from query = %d, want exclude", a.searchView.Focus)
	}
	a.handleKey(key(tcell.KeyBacktab, 0))
	if a.searchView.Focus != searchFocusInclude {
		t.Fatalf("Shift+Tab from exclude = %d, want include", a.searchView.Focus)
	}
	renderRows(a, 150, 42)
	if len(a.geom.searchInputRects) != 3 || len(a.geom.searchInputIDs) != 3 {
		t.Fatalf("visible inputs = %d/%d, want 3", len(a.geom.searchInputRects), len(a.geom.searchInputIDs))
	}
	// Clicking an input row focuses its id.
	excRect := a.geom.searchInputRects[2]
	clickAt(a, excRect.X+3, excRect.Y)
	if a.searchView.Focus != searchFocusExclude {
		t.Fatalf("click exclude row focus = %d", a.searchView.Focus)
	}
	// Backspace in exclude edits the exclude text.
	a.handleKey(key(tcell.KeyBackspace, 0))
	if a.searchView.Exclude != "vendor/*" {
		t.Fatalf("backspace exclude = %q", a.searchView.Exclude)
	}
	// Enter in include/exclude returns focus to the query.
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.searchView.Focus != searchFocusQuery {
		t.Fatalf("Enter in exclude focus = %d", a.searchView.Focus)
	}
	// Esc closes all secondary inputs (include/exclude/replace) at once.
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.searchView.IncludeOpen || a.searchView.ExcludeOpen || a.searchView.Focus != searchFocusQuery {
		t.Fatalf("Esc did not close secondary inputs: %+v", a.searchView)
	}
	if a.focus != focusExplorer {
		t.Fatalf("Esc closing inputs should keep sidebar focus, focus=%d", a.focus)
	}

	// Replace current match: Alt+Enter in the replace input replaces only the
	// selected match row.
	a.searchView.Include = ""
	a.searchView.Exclude = ""
	a.searchView.Query = "beta"
	a.searchView.CaseSensitive = true
	a.searchView.Regex = false
	a.searchView.WholeWord = false
	a.runSidebarSearchNow()
	a.handleKey(key(tcell.KeyCtrlH, tcell.ModCtrl))
	typeText(a, "omega")
	if a.searchView.Replace != "omega" || a.searchView.Focus != searchFocusReplace {
		t.Fatalf("replace input: %q focus=%d", a.searchView.Replace, a.searchView.Focus)
	}
	// Rows for a.txt: header (0), matches at rows 1..3. Select row 2 (line 2).
	a.searchView.Sel = 2
	a.handleKey(key(tcell.KeyEnter, tcell.ModAlt))
	if !strings.Contains(a.toastText, "Replaced 1 occurrence") {
		t.Fatalf("replace current toast = %q", a.toastText)
	}
	data, _ := os.ReadFile(filepath.Join(root, "a.txt"))
	if string(data) != "beta one\nomega two\nbeta three\n" {
		t.Fatalf("a.txt after replace current = %q", data)
	}
	// b.md's BETA is untouched (case sensitive) and sub/c.go still has beta.
	bdata, _ := os.ReadFile(filepath.Join(root, "b.md"))
	if !strings.Contains(string(bdata), "BETA upper") {
		t.Fatalf("b.md changed: %q", bdata)
	}
	// Selecting a file header row cannot replace current.
	a.searchView.Sel = 0
	a.handleKey(key(tcell.KeyEnter, tcell.ModAlt))
	if !strings.Contains(a.toastText, "Select a match row") {
		t.Fatalf("header replace toast = %q", a.toastText)
	}

	// Async replace all: progress is shown, Esc cancels and partial work is
	// reported. The injected replace function blocks until cancellation.
	var once sync.Once
	started := make(chan struct{})
	a.replaceFn = func(ctx context.Context, root, q, r string, opts search.Options) (search.ReplaceResult, error) {
		once.Do(func() { close(started) })
		<-ctx.Done()
		return search.ReplaceResult{Matches: 1, Files: []search.FileReplace{{Path: "a.txt", Count: 1}}}, ctx.Err()
	}
	a.searchView.Sel = 0
	// Plain Enter in the replace input starts the asynchronous replace-all job.
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.replaceJob == nil {
		t.Fatal("replace-all job did not start")
	}
	<-started
	out = dump(renderRows(a, 150, 42))
	if !strings.Contains(out, "Replacing") || !strings.Contains(out, "Esc cancel") {
		t.Fatalf("replace progress not rendered\n%s", out)
	}
	// Esc while the job runs cancels it.
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.replaceJob == nil || !a.replaceJob.canceling {
		t.Fatalf("Esc should cancel the job: %+v", a.replaceJob)
	}
	waitPosted(t, a, func() bool { return strings.Contains(a.toastText, "Replace cancelled") })
	if a.replaceJob != nil {
		t.Fatal("replace job should be cleared after cancellation")
	}
	if !strings.Contains(a.toastText, "1 occurrence(s) in 1 file(s)") {
		t.Fatalf("cancel toast = %q", a.toastText)
	}
}

func TestMultiRootNonASCIIAndNestedRootAcceptance(t *testing.T) {
	a, outer := newTestApp(t)
	// Nested root inside the outer workspace: the nested root wins for files
	// under it (Root index 1), while outer files stay on Root 0.
	nested := filepath.Join(outer, "nested-root")
	writeFile(t, filepath.Join(nested, "笔记.txt"), "第一行 你好 needle 世界\n第二行 needle\n")
	writeFile(t, filepath.Join(nested, "中文目录", "深层.md"), "deep needle\n")
	writeFile(t, filepath.Join(outer, "外层.txt"), "outer needle\n")
	a.SetWorkspaceFolders([]string{outer, nested}, []string{"外层", "内嵌"})
	if got := a.workspaceName(); got != "Workspace (2 folders)" {
		t.Fatalf("workspace name = %q", got)
	}
	// Duplicate nested root via ./ is ignored.
	if added, err := a.addWorkspaceFolder(nested + string(filepath.Separator) + "."); err != nil || added {
		t.Fatalf("duplicate nested root: added=%v err=%v", added, err)
	}
	// Tree has both root rows and the non-ASCII entries under the right roots.
	if treeRowIndex(a, 1, "笔记.txt") < 0 {
		t.Fatalf("non-ASCII file missing from nested root tree: %+v", a.tree)
	}
	if treeRowIndex(a, 0, "外层.txt") < 0 {
		t.Fatalf("non-ASCII outer file missing: %+v", a.tree)
	}
	// rootForPath picks the nested root for nested files and the outer root
	// for outer files.
	if idx, rel, ok := a.rootForPath(filepath.Join(nested, "笔记.txt")); !ok || idx != 1 || rel != "笔记.txt" {
		t.Fatalf("rootForPath nested = %d %q %v", idx, rel, ok)
	}
	if idx, rel, ok := a.rootForPath(filepath.Join(outer, "外层.txt")); !ok || idx != 0 || rel != "外层.txt" {
		t.Fatalf("rootForPath outer = %d %q %v", idx, rel, ok)
	}

	// Quick open lists and filters non-ASCII names from both roots.
	if err := a.OpenPath(filepath.Join(outer, "外层.txt")); err != nil {
		t.Fatal(err)
	}
	a.openFilePalette()
	for _, r := range "笔记" {
		a.handleKey(runeKey(string(r)))
	}
	if len(a.palette.Items) == 0 || a.palette.Items[0].Label != "笔记.txt" {
		t.Fatalf("quick open non-ASCII filter = %v", paletteLabels(a))
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if tb := a.ActiveTab(); tb == nil || tb.Buf.Doc.Path != filepath.Join(nested, "笔记.txt") {
		t.Fatalf("quick open opened %+v", a.ActiveTab())
	}
	if got := a.tabRel(a.ActiveTab()); got != "内嵌/笔记.txt" {
		t.Fatalf("tabRel nested = %q", got)
	}

	// Search across roots groups files by root and reports rune columns on
	// non-ASCII lines.
	a.sidebarWidth = 64
	a.showSidebarView(sidebarSearch)
	a.searchView.Query = "needle"
	a.runSidebarSearchNow()
	if len(a.searchView.Results) != 4 {
		t.Fatalf("non-ASCII search results = %+v", a.searchView.Results)
	}
	byRoot := map[int]int{}
	for _, m := range a.searchView.Results {
		byRoot[m.Root]++
	}
	if byRoot[0] != 1 || byRoot[1] != 3 {
		t.Fatalf("results per root = %v", byRoot)
	}
	rows := a.searchRows()
	if len(rows) != 2+3+4 {
		t.Fatalf("rows = %d, want 9", len(rows))
	}
	out := dump(renderRows(a, 160, 44))
	for _, want := range []string{"外层", "内嵌", "笔记.txt", "4 results in 3 files"} {
		if !strings.Contains(out, want) {
			t.Fatalf("multi-root non-ASCII search frame missing %q\n%s", want, out)
		}
	}

	// Explorer inline filter matches non-ASCII names in the nested root.
	a.showExplorer()
	a.treeSel = 0
	a.handleKey(runeKey("/"))
	typeText(a, "深层")
	if a.treeSel >= len(a.tree) || a.tree[a.treeSel].Node.Rel != "中文目录/深层.md" || a.tree[a.treeSel].Root != 1 {
		t.Fatalf("non-ASCII filter selection = %+v", a.tree[a.treeSel])
	}
	a.handleKey(key(tcell.KeyEscape, 0))

	// Replace across roots rewrites the non-ASCII files and reports totals.
	a.searchView.Query = "needle"
	a.searchView.CaseSensitive = true
	a.replaceInFiles("needle", "线索")
	if !strings.Contains(a.toastText, "Replaced 4 occurrence(s) in 3 file(s)") {
		t.Fatalf("replace toast = %q", a.toastText)
	}
	data, _ := os.ReadFile(filepath.Join(nested, "笔记.txt"))
	if !strings.Contains(string(data), "你好 线索 世界") || !strings.Contains(string(data), "第二行 线索") {
		t.Fatalf("non-ASCII file after replace = %q", data)
	}
}

func TestExplorerPermanentDeleteAndSymlinkDuplicate(t *testing.T) {
	a, root := newTestApp(t)
	if !a.useTrash {
		t.Fatal("useTrash should default to true")
	}
	a.toggleUseTrash()
	if a.useTrash {
		t.Fatal("toggleUseTrash should turn trash off")
	}
	trashCalled := false
	a.trashMove = func(p string) error { trashCalled = true; return nil }
	a.showExplorer()
	a.toggleTreeDir(treeIndex(a, "notes"))
	a.treeSel = treeIndex(a, "notes/scratch.txt")
	a.explorerDelete()
	if a.input == nil || !strings.Contains(a.input.Title, "Permanently delete") {
		t.Fatalf("permanent delete prompt = %+v", a.input)
	}
	typeText(a, "no")
	a.handleKey(key(tcell.KeyEnter, 0))
	if _, err := os.Stat(filepath.Join(root, "notes", "scratch.txt")); err != nil {
		t.Fatal("cancelled permanent delete removed the file")
	}
	if trashCalled {
		t.Fatal("permanent delete must not call the trash backend")
	}
	a.treeSel = treeIndex(a, "notes/scratch.txt")
	a.explorerDelete()
	typeText(a, "yes")
	a.handleKey(key(tcell.KeyEnter, 0))
	if _, err := os.Stat(filepath.Join(root, "notes", "scratch.txt")); err == nil {
		t.Fatal("file still exists after permanent delete")
	}
	if trashCalled {
		t.Fatal("trash backend called while useTrash=false")
	}
	if !strings.Contains(a.toastText, "permanently") {
		t.Fatalf("permanent delete toast = %q", a.toastText)
	}
	// The preference persists in state.json.
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	b := New(nil, cfg, root)
	t.Cleanup(b.CloseLSP)
	if b.useTrash {
		t.Fatal("useTrash=false not restored from state.json")
	}

	// Duplicating a directory preserves symbolic links as links.
	linkDir := filepath.Join(root, "linkdir")
	writeFile(t, filepath.Join(linkDir, "target.txt"), "target\n")
	if err := os.Symlink("target.txt", filepath.Join(linkDir, "link.txt")); err != nil {
		t.Skipf("symlinks unsupported here: %v", err)
	}
	a.reloadTree()
	idx := treeIndex(a, "linkdir")
	if idx < 0 {
		t.Fatalf("linkdir missing from tree: %+v", a.tree)
	}
	a.showExplorer()
	a.treeSel = idx
	a.explorerDuplicate()
	copyLink := filepath.Join(root, "linkdir copy", "link.txt")
	info, err := os.Lstat(copyLink)
	if err != nil {
		t.Fatalf("duplicated symlink missing: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("duplicated entry is not a symlink: %v", info.Mode())
	}
	if target, _ := os.Readlink(copyLink); target != "target.txt" {
		t.Fatalf("symlink target = %q, want target.txt", target)
	}
	if data, err := os.ReadFile(filepath.Join(root, "linkdir copy", "target.txt")); err != nil || string(data) != "target\n" {
		t.Fatalf("regular file not copied: %q err=%v", data, err)
	}
}
