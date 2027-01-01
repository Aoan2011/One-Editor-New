package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/git"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func treeRowIndex(a *App, root int, rel string) int {
	for i, r := range a.tree {
		if r.Root == root && r.Node.Rel == rel {
			return i
		}
	}
	return -1
}

func TestMultiRootTreeQuickOpenAndAddRemoveFolder(t *testing.T) {
	a, root := newTestApp(t)
	second := filepath.Join(t.TempDir(), "lib")
	writeFile(t, filepath.Join(second, "util.go"), "package lib\n")
	writeFile(t, filepath.Join(second, "docs", "guide.md"), "# guide\n")

	added, err := a.addWorkspaceFolder(second)
	if err != nil || !added {
		t.Fatalf("add folder: added=%v err=%v", added, err)
	}
	if len(a.roots) != 2 || a.roots[0] != root || a.roots[1] != second {
		t.Fatalf("roots = %v", a.roots)
	}
	// Duplicate folder is ignored.
	if added, err := a.addWorkspaceFolder(second); err != nil || added {
		t.Fatalf("duplicate add: added=%v err=%v", added, err)
	}
	if len(a.roots) != 2 {
		t.Fatalf("duplicate changed roots: %v", a.roots)
	}
	if got := a.workspaceName(); got != "Workspace (2 folders)" {
		t.Fatalf("workspaceName = %q", got)
	}
	// Both roots appear as depth-0 rows with their own children.
	r0 := treeRowIndex(a, 0, "")
	r1 := treeRowIndex(a, 1, "")
	if r0 < 0 || r1 < 0 || a.tree[r0].Depth != 0 || a.tree[r1].Depth != 0 {
		t.Fatalf("root rows missing: r0=%d r1=%d", r0, r1)
	}
	// Second root children are expanded by default and carry Root=1.
	if idx := treeRowIndex(a, 1, "util.go"); idx < 0 || a.tree[idx].Depth != 1 {
		t.Fatalf("second root file row missing: %+v", a.tree)
	}
	// Opening a file from the second root via the tree uses that root's path.
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	a.showExplorer()
	idx := treeRowIndex(a, 1, "util.go")
	a.treeSel = idx
	a.handleKey(key(tcell.KeyEnter, 0))
	tb := a.ActiveTab()
	if tb == nil || tb.Buf.Doc.Path != filepath.Join(second, "util.go") {
		t.Fatalf("tree open from second root = %+v", tb)
	}
	if got := a.tabRel(tb); got != "lib/util.go" {
		t.Fatalf("tabRel multi-root = %q, want lib/util.go", got)
	}
	// Opening from the first root still works.
	a.focus = focusExplorer
	a.treeSel = treeRowIndex(a, 0, "main.go")
	a.handleKey(key(tcell.KeyEnter, 0))
	tb = a.ActiveTab()
	if tb == nil || tb.Buf.Doc.Path != filepath.Join(root, "main.go") {
		t.Fatalf("tree open from first root = %+v", tb)
	}
	if got := a.tabRel(tb); got != a.rootName(0)+"/main.go" {
		t.Fatalf("tabRel root 0 multi-root = %q", got)
	}

	// Collapsing a root hides its children.
	a.focus = focusExplorer
	a.treeSel = treeRowIndex(a, 1, "")
	a.handleKey(key(tcell.KeyLeft, 0))
	if treeRowIndex(a, 1, "util.go") >= 0 {
		t.Fatal("collapsed root should hide its children")
	}
	a.handleKey(key(tcell.KeyRight, 0))
	if treeRowIndex(a, 1, "util.go") < 0 {
		t.Fatal("expanded root should show its children again")
	}

	// Reveal in tree expands ancestors under the correct root.
	a.revealInTree(filepath.Join(second, "docs", "guide.md"))
	if a.treeSel >= len(a.tree) || a.tree[a.treeSel].Root != 1 || a.tree[a.treeSel].Node.Rel != "docs/guide.md" {
		t.Fatalf("reveal selected %+v", a.tree[a.treeSel])
	}

	// Quick open lists files from both roots with root-prefixed details.
	a.openFilePalette()
	details := map[string]string{}
	for _, it := range a.palette.Items {
		details[it.Label] = it.Detail
	}
	if details["guide.md"] != "lib/docs" || details["main.go"] != a.rootName(0) {
		t.Fatalf("quick open details = %v", details)
	}
	// Typing a query filters across roots; Enter opens the second-root file.
	for _, r := range "guide" {
		a.handleKey(runeKey(string(r)))
	}
	if len(a.palette.Items) == 0 || a.palette.Items[0].Label != "guide.md" {
		t.Fatalf("filtered items = %v", paletteLabels(a))
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if tb := a.ActiveTab(); tb == nil || tb.Buf.Doc.Path != filepath.Join(second, "docs", "guide.md") {
		t.Fatalf("quick open second root opened %+v", a.ActiveTab())
	}

	// Removing the second folder keeps the remaining root and its tree.
	if err := a.removeWorkspaceFolder(1); err != nil {
		t.Fatal(err)
	}
	if len(a.roots) != 1 || a.roots[0] != root || a.root != root {
		t.Fatalf("roots after remove = %v root=%q", a.roots, a.root)
	}
	if treeRowIndex(a, 1, "") >= 0 {
		t.Fatal("removed root row still visible")
	}
	if err := a.removeWorkspaceFolder(0); err == nil {
		t.Fatal("removing the last folder must fail")
	}
}

func TestMultiRootSearchGrepReplaceAndGrouping(t *testing.T) {
	a, root := newTestApp(t)
	second := filepath.Join(t.TempDir(), "lib")
	writeFile(t, filepath.Join(second, "needle.txt"), "needle in lib\n")
	writeFile(t, filepath.Join(second, "sub", "more.txt"), "another needle\n")
	a.SetWorkspaceFolders([]string{root, second}, []string{"app", "Lib"})
	writeFile(t, filepath.Join(root, "needle-app.txt"), "needle in app\n")
	a.reloadTree()
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	a.sidebarWidth = 64
	a.searchView.Query = "needle"
	a.showSidebarView(sidebarSearch)
	a.runSidebarSearchNow()
	if a.searchView.Err != "" {
		t.Fatalf("search error: %s", a.searchView.Err)
	}
	if len(a.searchView.Results) != 3 {
		t.Fatalf("results = %+v", a.searchView.Results)
	}
	rootsSeen := map[int]int{}
	for _, m := range a.searchView.Results {
		rootsSeen[m.Root]++
	}
	if rootsSeen[0] != 1 || rootsSeen[1] != 2 {
		t.Fatalf("results per root = %v", rootsSeen)
	}
	rows := a.searchRows()
	// 2 root headers + 3 file headers + 3 matches.
	if len(rows) != 8 {
		t.Fatalf("rows = %d (%+v), want 8", len(rows), rows)
	}
	if !rows[0].IsRoot || rows[0].Label != "app" || (rows[1].IsRoot && rows[1].Label == "app") {
		t.Fatalf("first rows = %+v", rows[:2])
	}
	out := dump(renderRows(a, 150, 42))
	for _, want := range []string{"app", "Lib", "3 results in 3 files", "2 folders", "needle in lib"} {
		if !strings.Contains(out, want) {
			t.Fatalf("search sidebar missing %q\n%s", want, out)
		}
	}
	// Collapsing the Lib root hides its files and matches.
	libRow := -1
	for i, r := range rows {
		if r.IsRoot && r.Label == "Lib" {
			libRow = i
		}
	}
	a.searchView.Sel = libRow
	a.handleKey(key(tcell.KeyLeft, 0))
	if !a.searchView.Collapsed[a.searchRootKey(1)] {
		t.Fatal("Left on root row should collapse the root group")
	}
	rows = a.searchRows()
	if len(rows) != 4 { // 2 root headers + app file header + app match
		t.Fatalf("rows after collapsing Lib = %d (%+v)", len(rows), rows)
	}
	a.handleKey(key(tcell.KeyRight, 0))
	rows = a.searchRows()
	if len(rows) != 8 {
		t.Fatalf("rows after expanding Lib = %d", len(rows))
	}
	// Collapsing a file under the second root uses a root-scoped key.
	fileRow := -1
	for i, r := range rows {
		if r.IsFile && r.Label == "sub/more.txt" {
			fileRow = i
		}
	}
	if fileRow < 0 {
		t.Fatalf("second-root file row missing: %+v", rows)
	}
	a.searchView.Sel = fileRow
	a.handleKey(key(tcell.KeyLeft, 0))
	if !a.searchView.Collapsed["1:sub/more.txt"] {
		t.Fatalf("collapsed keys = %v", a.searchView.Collapsed)
	}
	a.handleKey(key(tcell.KeyRight, 0))
	// Enter on a match in the second root opens the right absolute path.
	a.searchView.Sel = fileRow + 1
	renderRows(a, 150, 42)
	a.handleKey(key(tcell.KeyEnter, 0))
	tb := a.ActiveTab()
	if tb == nil || tb.Buf.Doc.Path != filepath.Join(second, "sub", "more.txt") {
		t.Fatalf("Enter on second-root match opened %+v", a.ActiveTab())
	}

	// Search collapse all / expand all commands.
	a.runCommand("search.collapseAll")
	if len(a.searchRows()) != 2 {
		t.Fatalf("collapseAll rows = %d, want 2 root headers", len(a.searchRows()))
	}
	a.runCommand("search.expandAll")
	if len(a.searchRows()) != 8 {
		t.Fatalf("expandAll rows = %d, want 8", len(a.searchRows()))
	}

	// Replace across all workspace roots.
	a.searchView.Query = "needle"
	a.searchView.CaseSensitive = true
	a.replaceInFiles("needle", "pin")
	if !strings.Contains(a.toastText, "Replaced 3 occurrence(s) in 3 file(s)") {
		t.Fatalf("replace toast = %q", a.toastText)
	}
	for _, p := range []string{
		filepath.Join(second, "needle.txt"),
		filepath.Join(second, "sub", "more.txt"),
		filepath.Join(root, "needle-app.txt"),
	} {
		data, _ := os.ReadFile(p)
		if !strings.Contains(string(data), "pin") || strings.Contains(string(data), "needle") {
			t.Fatalf("%s after replace = %q", p, data)
		}
	}

	// Live grep palette merges roots and opens the right file.
	a.searchView.Query = ""
	a.showSidebarView(sidebarExplorer)
	a.openGrepPaletteQuery("pin")
	deadline := time.Now().Add(3 * time.Second)
	for len(a.palette.Items) == 0 && time.Now().Before(deadline) {
		select {
		case fn := <-a.updates:
			fn()
		case <-time.After(10 * time.Millisecond):
		}
	}
	if len(a.palette.Items) != 3 {
		t.Fatalf("grep items = %d (%v)", len(a.palette.Items), paletteLabels(a))
	}
	joined := ""
	for _, it := range a.palette.Items {
		joined += it.Detail + "\n"
	}
	if !strings.Contains(joined, "Lib/needle.txt:1") || !strings.Contains(joined, "app/needle-app.txt:1") {
		t.Fatalf("grep details =\n%s", joined)
	}
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func initRepo(t *testing.T, dir, branch string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "init")
	gitRun(t, dir, "checkout", "-b", branch)
	writeFile(t, filepath.Join(dir, "a.txt"), "base\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "init")
	writeFile(t, filepath.Join(dir, "a.txt"), "base\nchanged\n")
}

func TestMultiRootGitFollowsActiveTabAndChangesGrouping(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	t.Setenv("OEN_CONFIG_DIR", t.TempDir())
	base := t.TempDir()
	r1 := filepath.Join(base, "repo-one")
	r2 := filepath.Join(base, "repo-two")
	initRepo(t, r1, "main")
	initRepo(t, r2, "trunk")
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	a := New(nil, cfg, r1)
	t.Cleanup(a.CloseLSP)
	if !a.isGit || a.branch != "main" {
		t.Fatalf("primary git state branch=%q isGit=%v", a.branch, a.isGit)
	}
	added, err := a.addWorkspaceFolder(r2)
	if err != nil || !added {
		t.Fatalf("add repo2: %v %v", added, err)
	}
	if st := a.rootGit(r2); st == nil || !st.isGit || st.branch != "trunk" {
		t.Fatalf("repo2 git state = %+v", st)
	}
	if err := a.OpenPath(filepath.Join(r1, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if a.branch != "main" {
		t.Fatalf("branch with repo1 tab = %q, want main", a.branch)
	}
	if tb := a.ActiveTab(); tb == nil || !tb.HasGit {
		t.Fatalf("repo1 tab should have a git diff: %+v", tb)
	}
	// Opening a file in the second repo switches the status-bar branch.
	if err := a.OpenPath(filepath.Join(r2, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if a.branch != "trunk" {
		t.Fatalf("branch with repo2 tab = %q, want trunk", a.branch)
	}
	if tb := a.ActiveTab(); tb == nil || !tb.HasGit {
		t.Fatalf("repo2 tab should have a git diff: %+v", tb)
	}
	// Switching tabs switches back.
	a.nextTab(1)
	if a.branch != "main" {
		t.Fatalf("branch after switching tab = %q, want main", a.branch)
	}

	// Changes pane groups entries under a folder header per repository.
	a.showSidebarView(sidebarChanges)
	if tb := a.ActiveTab(); tb == nil || !strings.HasPrefix(tb.Buf.Doc.Path, r1) {
		// Ensure repo1 tab active for stable assertion below.
		for _, tab := range a.tabs {
			if tab.Buf.Doc.Path == filepath.Join(r1, "a.txt") {
				a.active = indexOfTab(a.tabs, tab)
				a.syncGroup()
			}
		}
	}
	entries := a.changeEntries()
	var headers []string
	fileRows := 0
	for _, e := range entries {
		if e.Header {
			headers = append(headers, e.RootName)
		} else if e.Rel == "a.txt" {
			fileRows++
		}
	}
	if len(headers) != 2 || headers[0] != "repo-one" || headers[1] != "repo-two" || fileRows != 2 {
		t.Fatalf("change entries = %+v", entries)
	}
	out := dump(renderRows(a, 140, 36))
	for _, want := range []string{"SOURCE CONTROL", "repo-one", "repo-two", "a.txt"} {
		if !strings.Contains(out, want) {
			t.Fatalf("changes pane missing %q\n%s", want, out)
		}
	}
	// Activating the repo-two file row opens its absolute path.
	model := a.changeModel()
	activated := false
	for i, r := range model {
		if r.kind == changeFile && r.root == 1 {
			a.sideSel = i
			a.activateSideRow(i)
			activated = true
			break
		}
	}
	if !activated {
		t.Fatalf("repo-two file row missing from model: %+v", model)
	}
	if tb := a.ActiveTab(); tb == nil || tb.Buf.Doc.Path != filepath.Join(r2, "a.txt") {
		t.Fatalf("activateSideRow opened %+v", a.ActiveTab())
	}
}

func TestWorkspaceFileSaveOpenAndSession(t *testing.T) {
	a, root := newTestApp(t)
	second := filepath.Join(filepath.Dir(root), "ws-second")
	writeFile(t, filepath.Join(second, "lib.txt"), "lib\n")
	a.SetWorkspaceFolders([]string{root, second}, []string{"App", "Library"})
	ws := filepath.Join(t.TempDir(), "demo.oen")
	if err := a.SaveWorkspaceAs(ws); err != nil {
		t.Fatal(err)
	}
	if a.workspaceName() != "demo" || a.workspaceFile != ws {
		t.Fatalf("workspace name=%q file=%q", a.workspaceName(), a.workspaceFile)
	}
	raw, _ := os.ReadFile(ws)
	if !strings.Contains(string(raw), `"path": "`) || !strings.Contains(string(raw), `"name": "Library"`) {
		t.Fatalf("workspace file content:\n%s", raw)
	}
	if strings.Contains(string(raw), root) {
		t.Fatalf("workspace file should store relative paths:\n%s", raw)
	}

	// A fresh app opens the workspace file and restores both folders + names.
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	cfg.RestoreTabs = true
	b := New(nil, cfg, root)
	t.Cleanup(b.CloseLSP)
	if err := b.OpenWorkspaceFile(ws); err != nil {
		t.Fatal(err)
	}
	if len(b.roots) != 2 || b.roots[0] != root || b.roots[1] != second {
		t.Fatalf("loaded roots = %v", b.roots)
	}
	if b.rootName(0) != "App" || b.rootName(1) != "Library" {
		t.Fatalf("loaded names = %v", b.rootNames)
	}
	if b.workspaceName() != "demo" {
		t.Fatalf("loaded workspace name = %q", b.workspaceName())
	}
	if treeRowIndex(b, 1, "lib.txt") < 0 {
		t.Fatalf("loaded workspace tree missing second-root file: %+v", b.tree)
	}
	// Session key is workspace-file based for multi-root and sessions round-trip.
	if key := b.workspaceSessionKey(); !strings.Contains(key, ws) {
		t.Fatalf("session key = %q", key)
	}
	if err := b.OpenPath(filepath.Join(second, "lib.txt")); err != nil {
		t.Fatal(err)
	}
	b.saveSession()
	c := New(nil, cfg, root)
	t.Cleanup(c.CloseLSP)
	if err := c.OpenWorkspaceFile(ws); err != nil {
		t.Fatal(err)
	}
	if !c.RestoreSession() {
		t.Fatal("multi-root session was not restored")
	}
	if tb := c.ActiveTab(); tb == nil || tb.Buf.Doc.Path != filepath.Join(second, "lib.txt") {
		t.Fatalf("restored tab = %+v", c.ActiveTab())
	}
	// Invalid workspace file returns an error and leaves the workspace intact.
	before := append([]string(nil), b.roots...)
	if err := b.OpenWorkspaceFile(filepath.Join(t.TempDir(), "missing.oen")); err == nil {
		t.Fatal("expected error for missing workspace file")
	}
	if len(b.roots) != len(before) || b.roots[0] != before[0] {
		t.Fatalf("failed open changed roots: %v -> %v", before, b.roots)
	}

	// Add/Remove folder prompts and palette.
	a.addFolderPrompt()
	if a.input == nil || !strings.Contains(a.input.Title, "Add Folder") {
		t.Fatalf("add folder prompt = %+v", a.input)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	a.removeFolderPrompt()
	if a.palette == nil || a.palette.Kind != "removefolder" || len(a.palette.Items) != 2 {
		t.Fatalf("remove folder palette = %+v", a.palette)
	}
	a.palette.Items[1].Run()
	if len(a.roots) != 1 {
		t.Fatalf("removing through palette left roots = %v", a.roots)
	}
}

func TestExplorerExtrasFilterHiddenCompactRevealFavorites(t *testing.T) {
	a, root := newTestApp(t)
	writeFile(t, filepath.Join(root, "chain", "one", "two", "leaf.txt"), "leaf\n")
	writeFile(t, filepath.Join(root, ".hidden", "secret.txt"), "secret\n")
	a.reloadTree()
	// Compact folders (default on): chain/one/two collapses into one row.
	idx := treeIndex(a, "chain")
	if idx < 0 {
		t.Fatalf("chain row missing")
	}
	label := nodeLabel(a.tree[idx].Node)
	if label != "chain/one/two" {
		t.Fatalf("compact label = %q, want chain/one/two", label)
	}
	if treeIndex(a, "chain/one") >= 0 || treeIndex(a, "chain/one/two") >= 0 {
		t.Fatal("compacted intermediate rows should not be listed")
	}
	// Expanding the compacted row shows its children.
	a.toggleTreeDir(idx)
	if treeIndex(a, "chain/one/two/leaf.txt") < 0 {
		t.Fatalf("expanded compacted row should show leaf: %+v", a.tree)
	}
	// Toggling compact folders off restores the individual rows (expanding
	// the levels shows the nested children again).
	a.toggleCompactFolders()
	if treeIndex(a, "chain") < 0 || treeIndex(a, "chain/one") < 0 {
		t.Fatalf("compact off should list each directory level: %+v", a.tree)
	}
	if nodeLabel(a.tree[treeIndex(a, "chain")].Node) != "chain" {
		t.Fatalf("label after compact off = %q", nodeLabel(a.tree[treeIndex(a, "chain")].Node))
	}
	a.toggleTreeDir(treeIndex(a, "chain/one"))
	if treeIndex(a, "chain/one/two") < 0 {
		t.Fatalf("expanded chain/one should reveal chain/one/two")
	}
	// Hidden files are hidden by default and appear after toggling.
	if treeIndex(a, ".hidden") >= 0 {
		t.Fatal(".hidden should be hidden by default")
	}
	a.toggleHiddenFiles()
	if treeIndex(a, ".hidden") < 0 {
		t.Fatalf("hidden toggle did not reveal .hidden: %+v", a.tree)
	}
	a.toggleTreeDir(treeIndex(a, ".hidden"))
	if treeIndex(a, ".hidden/secret.txt") < 0 {
		t.Fatalf("expanding .hidden should reveal secret.txt: %+v", a.tree)
	}

	// Reveal uses the injected reveal function.
	var revealed string
	a.revealFunc = func(p string) error { revealed = p; return nil }
	a.showExplorer()
	a.treeSel = treeIndex(a, "main.go")
	a.explorerReveal()
	if revealed != filepath.Join(root, "main.go") {
		t.Fatalf("revealed path = %q", revealed)
	}

	// Follow Active File: switching tabs re-selects the active file row.
	a.autoReveal = true
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	a.nextTab(-1)
	if a.treeSel >= len(a.tree) || a.tree[a.treeSel].Node.Rel != "main.go" {
		t.Fatalf("autoReveal after switch selected %+v", a.tree[a.treeSel])
	}
	a.autoReveal = false
	a.nextTab(1)
	if a.treeSel >= len(a.tree) || a.tree[a.treeSel].Node.Rel != "main.go" {
		t.Fatalf("autoReveal off moved selection to %+v", a.tree[a.treeSel])
	}

	// Favorites persist in state.json.
	if !a.toggleFavoriteFolder(root) || !a.isFavoriteFolder(root) {
		t.Fatal("favorite add failed")
	}
	_ = a.OpenPath(filepath.Join(root, "README.md"))
	a.saveState()

	// Explorer inline filter: "/" then type, Up/Down, Enter opens match, Esc clears.
	a.toggleCompactFolders() // compact on again for filter context
	a.showExplorer()
	a.treeSel = 0
	a.handleKey(runeKey("/"))
	if !a.treeFilterEditing {
		t.Fatal("/ should start filter editing")
	}
	typeText(a, "scratch")
	if a.treeFilter != "scratch" {
		t.Fatalf("treeFilter = %q", a.treeFilter)
	}
	if a.treeSel >= len(a.tree) || a.tree[a.treeSel].Node.Rel != "notes/scratch.txt" {
		t.Fatalf("filter selection = %+v", a.tree[a.treeSel])
	}
	if a.treeSel == 0 || a.tree[a.treeSel].FilterMatch != true {
		t.Fatalf("selected row should be a direct match: %+v", a.tree[a.treeSel])
	}
	// Ancestor context rows are present but not marked as direct matches.
	sawContext := false
	for _, r := range a.tree {
		if r.Depth > 0 && !r.FilterMatch {
			sawContext = true
		}
	}
	if !sawContext {
		t.Fatalf("filter rows should include ancestor context: %+v", a.tree)
	}
	out := dump(renderRows(a, 130, 34))
	if !strings.Contains(out, "Filter: scratch") || !strings.Contains(out, "scratch.txt") {
		t.Fatalf("filtered explorer rendering missing content\n%s", out)
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.treeFilterEditing {
		t.Fatal("Enter should leave filter editing")
	}
	if tb := a.ActiveTab(); tb == nil || !strings.HasSuffix(tb.Buf.Doc.Path, "scratch.txt") {
		t.Fatalf("Enter in filter opened %+v", a.ActiveTab())
	}
	if a.treeFilter != "scratch" {
		t.Fatalf("Enter should keep the filter active, got %q", a.treeFilter)
	}
	a.focus = focusExplorer
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.treeFilter != "" {
		t.Fatalf("Esc should clear filter, got %q", a.treeFilter)
	}
	if treeIndex(a, "main.go") < 0 {
		t.Fatal("clearing filter should restore full tree")
	}
	// Backspace in filter editing edits the query.
	a.handleKey(runeKey("/"))
	typeText(a, "read")
	a.handleKey(key(tcell.KeyBackspace, 0))
	if a.treeFilter != "rea" {
		t.Fatalf("Backspace filter = %q", a.treeFilter)
	}
	a.handleKey(key(tcell.KeyEscape, 0))

	// A fresh app with the same config dir restores display toggles, favorites
	// and the sidebar view.
	a.showSidebarView(sidebarSearch)
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	b := New(nil, cfg, root)
	t.Cleanup(b.CloseLSP)
	if !b.showHidden || !b.compactFolders || b.autoReveal {
		t.Fatalf("restored explorer prefs: hidden=%v compact=%v autoReveal=%v", b.showHidden, b.compactFolders, b.autoReveal)
	}
	if !b.isFavoriteFolder(root) {
		t.Fatalf("favorites not restored: %v", b.favoriteFolders)
	}
	if b.sidebarView != sidebarSearch {
		t.Fatalf("sidebar view not restored: %q", b.sidebarView)
	}
}

func TestSearchInlineReplaceWholeWordAndPersistence(t *testing.T) {
	a, root := newTestApp(t)
	writeFile(t, filepath.Join(root, "words.txt"), "cat catalog cat\nscatter cat\n")
	a.reloadTree()
	if err := a.OpenPath(filepath.Join(root, "words.txt")); err != nil {
		t.Fatal(err)
	}
	a.sidebarWidth = 40
	a.showSidebarView(sidebarSearch)
	a.searchView.Query = "cat"
	a.runSidebarSearchNow()
	// Without whole-word: cat, catalog(2 occurrences? positions cat at 0 and 4 "cat" in catalog) and scatter + cat.
	plain := len(a.searchView.Results)
	if plain != 2 {
		t.Fatalf("plain results = %d (%+v)", plain, a.searchView.Results)
	}
	// Alt+W toggles whole-word; only standalone "cat" positions remain.
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "w", tcell.ModAlt))
	if !a.searchView.WholeWord || !a.searchView.debouncePending {
		t.Fatalf("Alt+W: word=%v pending=%v", a.searchView.WholeWord, a.searchView.debouncePending)
	}
	a.runSidebarSearchNow()
	if len(a.searchView.Results) != 2 {
		t.Fatalf("whole-word results = %d (%+v)", len(a.searchView.Results), a.searchView.Results)
	}
	found := 0
	for _, m := range a.searchView.Results {
		for _, p := range m.Positions {
			_ = p
			found++
		}
	}
	// Line 1 has two whole-word "cat" hits, line 2 has one trailing "cat".
	if found != 3 {
		t.Fatalf("whole-word positions = %d (%+v)", found, a.searchView.Results)
	}
	// Word chip appears in the chip row with 6 chips total.
	rows := renderRows(a, 150, 40)
	if len(a.geom.searchChipRects) != 6 {
		t.Fatalf("chips = %d", len(a.geom.searchChipRects))
	}
	_ = rows

	// Ctrl+H opens the inline replace row focused on replacement; typing edits
	// the replacement, not the query.
	a.handleKey(key(tcell.KeyCtrlH, tcell.ModCtrl))
	if !a.searchView.ReplaceOpen || a.searchView.Focus != 1 {
		t.Fatalf("Ctrl+H: open=%v focus=%d", a.searchView.ReplaceOpen, a.searchView.Focus)
	}
	out := dump(renderRows(a, 150, 40))
	if !strings.Contains(out, "⇄") || len(a.geom.searchInputRects) != 2 {
		t.Fatalf("replace row not rendered\n%s", out)
	}
	typeText(a, "dog")
	if a.searchView.Replace != "dog" || a.searchView.Query != "cat" {
		t.Fatalf("typing in replace row: query=%q replace=%q", a.searchView.Query, a.searchView.Replace)
	}
	// Tab moves focus back to the query; typing would edit the query, so tab
	// back to replace before pressing Enter.
	a.handleKey(key(tcell.KeyTab, 0))
	if a.searchView.Focus != 0 {
		t.Fatalf("Tab focus = %d", a.searchView.Focus)
	}
	a.handleKey(key(tcell.KeyTab, 0))
	// Enter in the replace row replaces whole-word matches only (asynchronous
	// replace job; wait for the completion toast).
	a.handleKey(key(tcell.KeyEnter, 0))
	waitPosted(t, a, func() bool { return strings.Contains(a.toastText, "Replaced 3 occurrence(s)") })
	if a.replaceJob != nil {
		t.Fatal("replace job still running after completion toast")
	}
	data, _ := os.ReadFile(filepath.Join(root, "words.txt"))
	if string(data) != "dog catalog dog\nscatter dog\n" {
		t.Fatalf("inline whole-word replace = %q", data)
	}
	if !strings.Contains(a.toastText, "Replaced 3 occurrence(s) in 1 file(s)") {
		t.Fatalf("inline replace toast = %q", a.toastText)
	}
	// Escape closes the replace row (first Esc), second Esc leaves sidebar.
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.searchView.ReplaceOpen || a.searchView.Focus != 0 {
		t.Fatalf("Esc should close replace row: open=%v focus=%d", a.searchView.ReplaceOpen, a.searchView.Focus)
	}
	if a.focus != focusExplorer {
		t.Fatalf("first Esc should keep sidebar focus, focus=%d", a.focus)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.focus != focusEditor {
		t.Fatalf("second Esc should focus editor, focus=%d", a.focus)
	}

	// Search help and clear commands.
	a.runCommand("search.help")
	if !strings.Contains(a.toastText, "Alt+W") {
		t.Fatalf("search help toast = %q", a.toastText)
	}
	a.searchView.Query = "dog"
	a.runSidebarSearchNow()
	if len(a.searchView.Results) == 0 {
		t.Fatal("expected results for dog")
	}
	a.runCommand("search.clear")
	if a.searchView.Query != "" || len(a.searchView.Results) != 0 {
		t.Fatalf("search.clear left query=%q results=%d", a.searchView.Query, len(a.searchView.Results))
	}

	// Ctrl+H through searchReplaceFlow opens the inline row when a query
	// exists and the Search view is active.
	a.searchView.Query = "dog"
	a.showSidebarView(sidebarSearch)
	a.searchReplaceFlow()
	if !a.searchView.ReplaceOpen || a.searchView.Focus != 1 || a.focus != focusExplorer {
		t.Fatalf("searchReplaceFlow inline: %+v focus=%d", a.searchView, a.focus)
	}
	// Clicking the query row focuses the query input; replace row focuses replace.
	renderRows(a, 150, 40)
	if len(a.geom.searchInputRects) != 2 {
		t.Fatalf("search input rects = %d", len(a.geom.searchInputRects))
	}
	qr := a.geom.searchInputRects[0]
	clickAt(a, qr.X+3, qr.Y)
	if a.searchView.Focus != 0 {
		t.Fatalf("click query row focus = %d", a.searchView.Focus)
	}
	rr := a.geom.searchInputRects[1]
	clickAt(a, rr.X+3, rr.Y)
	if a.searchView.Focus != 1 {
		t.Fatalf("click replace row focus = %d", a.searchView.Focus)
	}
	// Debounce duration is configurable (default stays 150ms).
	a.searchView.ReplaceOpen = false
	now := time.Unix(1700000000, 0)
	a.now = func() time.Time { return now }
	a.searchDebounceMs = 350
	a.searchView.Query = "dog"
	a.scheduleSidebarSearch()
	now = now.Add(200 * time.Millisecond)
	a.tick()
	if !a.searchView.debouncePending {
		t.Fatal("custom 350ms debounce fired too early")
	}
	now = now.Add(150 * time.Millisecond)
	a.tick()
	waitPosted(t, a, func() bool { return !a.searchView.Searching })
	if a.searchView.debouncePending {
		t.Fatal("custom debounce should have fired at 350ms")
	}
}

func TestRecentFilesCloneSingleFileWindowAndUntitled(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	a.openFilePalette()
	if len(a.palette.Items) < 2 || a.palette.Items[0].Label != "README.md" || a.palette.Items[1].Label != "main.go" {
		t.Fatalf("recent ordering = %v", paletteLabels(a))
	}
	// Recent files are not duplicated in the rest of the list.
	count := 0
	for _, it := range a.palette.Items {
		if it.Label == "README.md" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("README.md listed %d times", count)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if len(a.recentFiles) < 2 || a.recentFiles[0] != filepath.Join(root, "README.md") {
		t.Fatalf("recentFiles = %v", a.recentFiles)
	}

	// Git clone (injected): on success the cloned folder joins the workspace.
	target := filepath.Join(t.TempDir(), "cloned-repo")
	a.cloneFn = func(url, dir string) error {
		writeFile(t, filepath.Join(dir, "cloned.txt"), "cloned\n")
		return nil
	}
	a.gitCloneAsync("https://example.com/org/cloned-repo.git", target)
	waitPosted(t, a, func() bool { return strings.Contains(a.toastText, "Cloned") })
	if len(a.roots) != 2 || a.roots[1] != target {
		t.Fatalf("roots after clone = %v", a.roots)
	}
	if treeRowIndex(a, 1, "cloned.txt") < 0 {
		t.Fatalf("cloned file missing from tree: %+v", a.tree)
	}
	// Prompt flow wires URL and target inputs.
	a.gitClonePrompt()
	if a.input == nil || !strings.Contains(a.input.Title, "repository URL") {
		t.Fatalf("clone URL prompt = %+v", a.input)
	}
	typeText(a, "https://example.com/org/demo.git")
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.input == nil || !strings.Contains(a.input.Title, "target directory") || !strings.HasSuffix(string(a.input.Text), "demo") {
		t.Fatalf("clone target prompt = %+v", a.input)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	// Failed clones report an error and leave the workspace unchanged.
	a.cloneFn = func(url, dir string) error { return os.ErrPermission }
	a.gitCloneAsync("https://example.com/org/bad.git", filepath.Join(t.TempDir(), "bad"))
	waitPosted(t, a, func() bool { return strings.Contains(a.toastText, "Clone failed") })
	if len(a.roots) != 2 {
		t.Fatalf("failed clone changed roots: %v", a.roots)
	}

	// Single-file window: only the launch file appears in tree and quick open,
	// and no session is written.
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	cfg.RestoreTabs = true
	b := New(nil, cfg, root)
	t.Cleanup(b.CloseLSP)
	b.SetSingleFileFiles([]string{filepath.Join(root, "main.go")})
	if !b.singleFileWindow {
		t.Fatal("singleFileWindow not set")
	}
	rows := b.tree
	if len(rows) != 2 || rows[0].Depth != 0 || rows[1].Node.Rel != "main.go" {
		t.Fatalf("single-file tree = %+v", rows)
	}
	b.openFilePalette()
	if len(b.palette.Items) != 1 || b.palette.Items[0].Label != "main.go" {
		t.Fatalf("single-file quick open = %v", paletteLabels(b))
	}
	b.closePalette()
	if key := b.workspaceSessionKey(); key != "" {
		t.Fatalf("single-file session key = %q", key)
	}
	if err := b.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	b.saveSession()
	if _, err := os.Stat(sessionPath(root)); err == nil {
		t.Fatal("single-file window must not write a session")
	}
	// Recent files still reload in a fresh app.
	c := New(nil, cfg, root)
	t.Cleanup(c.CloseLSP)
	if len(c.recentFiles) < 2 {
		t.Fatalf("recent files not restored: %v", c.recentFiles)
	}
	hasREADME := false
	for _, rf := range c.recentFiles {
		if rf == filepath.Join(root, "README.md") {
			hasREADME = true
		}
	}
	if !hasREADME {
		t.Fatalf("recent files missing README.md: %v", c.recentFiles)
	}
}

func TestOpenFileAtStdinTextAndOutline(t *testing.T) {
	a, root := newTestApp(t)
	// file:line:col positioning via OpenFileAt.
	if err := a.OpenFileAt(filepath.Join(root, "notes", "scratch.txt"), 3, 2); err != nil {
		t.Fatal(err)
	}
	if line, col := a.cursorPos(); line != 2 || col != 1 {
		t.Fatalf("OpenFileAt cursor = %d,%d want 2,1", line, col)
	}
	// Stdin / "-" becomes a dirty untitled buffer with the piped lines.
	a.OpenUntitledText("hello\nworld\n")
	tb := a.ActiveTab()
	if tb == nil || tb.Buf.Doc.Path != "" || !tb.Buf.Doc.Dirty {
		t.Fatalf("untitled tab = %+v", tb)
	}
	if tb.Buf.LineCount() != 2 || tb.Buf.Line(0) != "hello" || tb.Buf.Line(1) != "world" {
		t.Fatalf("untitled lines = %q, %q", tb.Buf.Line(0), tb.Buf.Line(1))
	}
	a.OpenUntitledText("")
	if tb := a.ActiveTab(); tb == nil || tb.Buf.Doc.Dirty || tb.Buf.LineCount() != 1 {
		t.Fatalf("empty stdin tab = %+v", tb)
	}
	// Outline entry opens the Outline sidebar view.
	a.runCommand("view.outline")
	if !a.sidebarVisible || a.sidebarView != sidebarOutline {
		t.Fatalf("outline sidebar = visible %v view %q", a.sidebarVisible, a.sidebarView)
	}
	// Go to Symbol on an unsaved buffer still opens the palette with a hint.
	a.runCommand("outline.gotoSymbol")
	if a.palette == nil || a.palette.Kind != "outline" || len(a.palette.Items) != 1 {
		t.Fatalf("outline palette = %+v", a.palette)
	}

	// Workspace commands are registered.
	for _, id := range []string{
		"workspace.addFolder", "workspace.removeFolder", "workspace.saveAs", "workspace.openWorkspace",
		"git.clone", "explorer.reveal", "explorer.toggleHidden", "explorer.toggleCompactFolders",
		"explorer.toggleAutoReveal", "explorer.favorite", "search.clear", "search.collapseAll",
		"search.expandAll", "search.help", "view.outline", "outline.gotoSymbol",
		"sidebar.languageTools", "lsp.restartServer", "lsp.showServerLog",
	} {
		if _, ok := a.findCommand(id); !ok {
			t.Errorf("command %q missing from registry", id)
		}
	}
	_ = runtime.GOOS
}

func TestExplorerHideGitIgnored(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	t.Setenv("OEN_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".gitignore"), "ignored.txt\nigdir/\n")
	writeFile(t, filepath.Join(dir, "ignored.txt"), "x\n")
	writeFile(t, filepath.Join(dir, "igdir", "sub", "a.txt"), "y\n")
	writeFile(t, filepath.Join(dir, "keep.txt"), "z\n")
	gitRun(t, dir, "init")
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	a := New(nil, cfg, dir)
	t.Cleanup(a.CloseLSP)
	// Ignored files are shown by default.
	if treeIndex(a, "ignored.txt") < 0 || treeIndex(a, "igdir") < 0 || treeIndex(a, "keep.txt") < 0 {
		t.Fatalf("default tree missing files: %+v", a.tree)
	}
	a.toggleGitIgnored()
	if !a.hideGitIgnored {
		t.Fatal("hideGitIgnored should be on")
	}
	if treeIndex(a, "ignored.txt") >= 0 || treeIndex(a, "igdir") >= 0 {
		t.Fatalf("git-ignored entries still visible: %+v", a.tree)
	}
	if treeIndex(a, "keep.txt") < 0 || treeIndex(a, ".gitignore") < 0 {
		t.Fatalf("non-ignored files should stay visible: %+v", a.tree)
	}
	// The toggle persists across restarts.
	b := New(nil, cfg, dir)
	t.Cleanup(b.CloseLSP)
	if !b.hideGitIgnored {
		t.Fatal("hideGitIgnored not restored from state.json")
	}
	if treeIndex(b, "ignored.txt") >= 0 {
		t.Fatalf("restored app shows ignored file: %+v", b.tree)
	}
	// Toggling off shows ignored files again.
	a.toggleGitIgnored()
	if a.hideGitIgnored || treeIndex(a, "ignored.txt") < 0 || treeIndex(a, "igdir") < 0 {
		t.Fatalf("showing ignored again failed: %+v", a.tree)
	}
	if treeIndex(a, "igdir/sub") >= 0 {
		t.Fatalf("igdir should start collapsed: %+v", a.tree)
	}
}
