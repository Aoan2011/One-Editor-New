package app

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/fileicons"
	"github.com/one-editor-new/one-editor-new/internal/finder"
	"github.com/one-editor-new/one-editor-new/internal/git"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// TreeNode is a directory or file in the explorer tree.
type TreeNode struct {
	Name     string
	Rel      string
	Dir      bool
	Root     int // workspace folder index
	Children []*TreeNode
	// CompactName is the joined "a/b/c" label shown for compacted single-child
	// directory chains (empty when compaction does not apply).
	CompactName string
}

// TreeRow is one visible line of the flattened tree.
type TreeRow struct {
	Node  *TreeNode
	Depth int
	Root  int // workspace folder index (mirrors Node.Root)
	// FilterMatch marks rows matching an active Explorer filter directly;
	// ancestor context rows keep FilterMatch=false and render dimmed.
	FilterMatch bool
}

// fileEntry is one file in the workspace-wide quick-open list.
type fileEntry struct {
	Root int
	Rel  string
}

func buildTree(root string, files []string, dirs []string) *TreeNode {
	r := &TreeNode{Name: filepath.Base(root), Dir: true}
	index := map[string]*TreeNode{"": r}
	ensure := func(parts []string, finalDir bool) {
		cur := r
		rel := ""
		for i, part := range parts {
			if part == "" {
				continue
			}
			if rel == "" {
				rel = part
			} else {
				rel += "/" + part
			}
			child, ok := index[rel]
			if !ok {
				child = &TreeNode{Name: part, Rel: rel, Dir: i < len(parts)-1 || finalDir}
				index[rel] = child
				cur.Children = append(cur.Children, child)
			}
			cur = child
		}
	}
	for _, f := range files {
		ensure(strings.Split(f, "/"), false)
	}
	// Empty directories are not implied by any file path, so add them
	// explicitly to keep the Explorer tree faithful to the filesystem.
	for _, d := range dirs {
		if d == "" {
			continue
		}
		ensure(strings.Split(d, "/"), true)
	}
	sortTree(r)
	return r
}

// markTreeRoot stamps root index idx on every node of the tree.
func markTreeRoot(n *TreeNode, idx int) {
	if n == nil {
		return
	}
	n.Root = idx
	for _, c := range n.Children {
		markTreeRoot(c, idx)
	}
}

func sortTree(n *TreeNode) {
	sort.SliceStable(n.Children, func(i, j int) bool {
		a, b := n.Children[i], n.Children[j]
		if a.Dir != b.Dir {
			return a.Dir
		}
		la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if la != lb {
			return la < lb
		}
		return a.Name < b.Name
	})
	for _, c := range n.Children {
		sortTree(c)
	}
}

// compactTree folds single-child directory chains (a/b/c) into the top
// directory node: the intermediate nodes are removed and the top node's
// CompactName carries the joined label.
func compactTree(n *TreeNode) {
	if n == nil {
		return
	}
	for _, c := range n.Children {
		compactTree(c)
	}
	if len(n.Children) == 1 && n.Children[0].Dir {
		only := n.Children[0]
		name := n.Name
		if n.CompactName != "" {
			name = n.CompactName
		}
		childName := only.Name
		if only.CompactName != "" {
			childName = only.CompactName
		}
		n.CompactName = name + "/" + childName
		n.Children = only.Children
	}
}

// hasSingleChildDir reports whether n has exactly one child and it is a
// directory (so compaction applies to n).
func hasSingleChildDir(n *TreeNode) bool {
	return n != nil && len(n.Children) == 1 && n.Children[0].Dir
}

// flattenTree flattens the tree into visible rows. expandedKey maps a
// (root, rel) pair to the expanded-map key. When multiRoot is true, root rows
// are collapsible; single-root trees always show the root's children.
func flattenTree(root *TreeNode, expanded map[string]bool, expandedKey func(root int, rel string) string, multiRoot bool) []TreeRow {
	var rows []TreeRow
	var walk func(n *TreeNode, depth int, forceOpen bool)
	walk = func(n *TreeNode, depth int, forceOpen bool) {
		rows = append(rows, TreeRow{Node: n, Depth: depth, Root: n.Root})
		open := false
		if n.Dir {
			if depth == 0 && !multiRoot {
				open = true
			} else {
				open = expanded[expandedKey(n.Root, n.Rel)]
			}
		}
		if !open {
			return
		}
		for _, c := range n.Children {
			walk(c, depth+1, false)
		}
	}
	if root != nil {
		walk(root, 0, true)
	}
	return rows
}

// refreshTree walks every workspace folder and rebuilds visible rows.
func (a *App) refreshTree() {
	roots := a.workspaceRoots()
	if len(roots) == 0 || (len(roots) == 1 && roots[0] == "") {
		a.tree, a.rootsTree, a.files = nil, nil, nil
		a.workspaceFiles = nil
		return
	}
	a.files = nil
	a.workspaceFiles = nil
	a.rootsTree = nil
	if a.singleFileWindow {
		// Single-file window: only the launch files appear, no folder scan.
		root := a.root
		var files []string
		for _, f := range a.singleFileFiles {
			rel, err := filepath.Rel(root, f)
			if err == nil && !strings.HasPrefix(rel, "..") {
				slash := filepath.ToSlash(rel)
				files = append(files, slash)
				a.workspaceFiles = append(a.workspaceFiles, fileEntry{Root: 0, Rel: slash})
			}
		}
		a.files = files
		node := buildTree(root, files, nil)
		markTreeRoot(node, 0)
		a.rootsTree = []*TreeNode{node}
		a.filesLoaded = true
		if a.treeFilter != "" {
			a.rebuildFilteredTree()
		} else {
			a.tree = flattenTree(node, a.expanded, a.expandedKey, false)
		}
		if a.treeSel >= len(a.tree) {
			a.treeSel = max(0, len(a.tree)-1)
		}
		return
	}
	multi := len(roots) > 1
	a.ignoredByRoot = map[string]map[string]bool{}
	for i, root := range roots {
		files := finder.WalkOpts(root, 20000, a.showHidden)
		dirs := finder.WalkDirsOpts(root, 5000, a.showHidden)
		if nested := a.nestedRootRels(i); len(nested) > 0 {
			files, dirs = filterNestedPaths(files, dirs, nested)
		}
		if a.hideGitIgnored {
			ign := map[string]bool{}
			if prov := a.rootSCM(root); prov != nil {
				ign = prov.Ignored(root)
			}
			a.ignoredByRoot[root] = ign
			files, dirs = filterIgnoredPaths(files, dirs, ign)
		}
		if i == 0 {
			a.files = files
		}
		for _, rel := range files {
			a.workspaceFiles = append(a.workspaceFiles, fileEntry{Root: i, Rel: rel})
		}
		node := buildTree(root, files, dirs)
		if a.compactFolders {
			compactTree(node)
		}
		markTreeRoot(node, i)
		a.rootsTree = append(a.rootsTree, node)
	}
	a.filesLoaded = true
	if a.treeFilter != "" {
		a.rebuildFilteredTree()
		if a.treeSel >= len(a.tree) {
			a.treeSel = max(0, len(a.tree)-1)
		}
		return
	}
	var rows []TreeRow
	for _, node := range a.rootsTree {
		rows = append(rows, flattenTree(node, a.expanded, a.expandedKey, multi)...)
	}
	a.tree = rows
	if a.treeSel >= len(a.tree) {
		a.treeSel = max(0, len(a.tree)-1)
	}
}

// filterIgnoredPaths removes git-ignored files and directories whose
// contents are entirely ignored (any ignored file under the directory).
func filterIgnoredPaths(files, dirs []string, ignored map[string]bool) ([]string, []string) {
	if len(ignored) == 0 {
		return files, dirs
	}
	keptFiles := make([]string, 0, len(files))
	for _, f := range files {
		if ignored[f] {
			continue
		}
		keptFiles = append(keptFiles, f)
	}
	// A directory stays visible when at least one non-ignored file lives
	// under it (or it has no files at all, e.g. an empty directory).
	hasIgnored := map[string]bool{}
	for f := range ignored {
		dir := filepath.ToSlash(filepath.Dir(f))
		for dir != "." && dir != "/" && dir != "" {
			hasIgnored[dir] = true
			dir = filepath.ToSlash(filepath.Dir(dir))
		}
	}
	visible := map[string]bool{}
	for _, f := range keptFiles {
		dir := filepath.ToSlash(filepath.Dir(f))
		for dir != "." && dir != "/" && dir != "" {
			visible[dir] = true
			dir = filepath.ToSlash(filepath.Dir(dir))
		}
	}
	keptDirs := make([]string, 0, len(dirs))
	for _, d := range dirs {
		if hasIgnored[d] && !visible[d] {
			continue
		}
		keptDirs = append(keptDirs, d)
	}
	return keptFiles, keptDirs
}

// reloadTree forces a fresh walk on next refresh.
func (a *App) reloadTree() {
	a.filesLoaded = false
	a.refreshTree()
}

// rebuildTreeRows flattens the cached per-root trees without touching the
// filesystem. It is used after expansion/filter changes when the tree snapshot
// is already complete (notably fast startup).
func (a *App) rebuildTreeRows() {
	if len(a.rootsTree) == 0 {
		a.tree = nil
		return
	}
	if a.treeFilter != "" {
		a.rebuildFilteredTree()
	} else if a.singleFileWindow {
		a.tree = flattenTree(a.rootsTree[0], a.expanded, a.expandedKey, false)
	} else {
		multi := len(a.workspaceRoots()) > 1
		var rows []TreeRow
		for _, node := range a.rootsTree {
			rows = append(rows, flattenTree(node, a.expanded, a.expandedKey, multi)...)
		}
		a.tree = rows
	}
	if a.treeSel >= len(a.tree) {
		a.treeSel = max(0, len(a.tree)-1)
	}
}

// revealInTree expands ancestors of abs and selects it.
func (a *App) revealInTree(abs string) {
	idx, rel, ok := a.rootForPath(abs)
	if !ok {
		return
	}
	if rel == "." || rel == "" {
		if !a.fastStartup || a.filesLoaded {
			a.selectTreeRow(idx, "")
		}
		return
	}
	parts := strings.Split(rel, "/")
	a.setExpanded(idx, "", true)
	for i := 1; i < len(parts); i++ {
		a.setExpanded(idx, strings.Join(parts[:i], "/"), true)
	}
	if a.fastStartup && !a.filesLoaded {
		// The deferred snapshot will honour the expanded map when it lands;
		// never trigger a synchronous workspace walk on the startup path.
		return
	}
	if a.fastStartup && len(a.rootsTree) > 0 {
		a.rebuildTreeRows()
	} else {
		a.refreshTree()
	}
	a.selectTreeRow(idx, rel)
}

// selectTreeRow selects the row for rel under workspace folder root.
func (a *App) selectTreeRow(root int, rel string) {
	for i, row := range a.tree {
		if row.Root == root && row.Node.Rel == rel {
			a.treeSel = i
			return
		}
	}
}

func (a *App) selectTreeRel(rel string) {
	a.selectTreeRow(0, rel)
}

// toggleTreeDir expands or collapses the directory at index i.
func (a *App) toggleTreeDir(i int) {
	if i < 0 || i >= len(a.tree) {
		return
	}
	row := a.tree[i]
	if !row.Node.Dir {
		return
	}
	root, rel := row.Root, row.Node.Rel
	a.setExpanded(root, rel, !a.isExpanded(root, rel))
	a.refreshTree()
	a.selectTreeRow(root, rel)
	a.saveState()
}

// activateTree opens the file or toggles the directory at the selected row.
func (a *App) activateTree(i int) {
	if i < 0 || i >= len(a.tree) {
		return
	}
	row := a.tree[i]
	if row.Node.Dir {
		a.toggleTreeDir(i)
		return
	}
	path := filepath.Join(a.rowRoot(row), filepath.FromSlash(row.Node.Rel))
	if err := a.OpenPath(path); err != nil {
		a.toast("Cannot open "+row.Node.Rel+": "+err.Error(), toastError)
	}
}

// gitBadgeStyle returns the badge style for a status code.
func (a *App) gitBadgeStyle(code byte) tcell.Style {
	switch code {
	case 'U', '?':
		return a.th.GitAdded
	case 'A':
		return a.th.GitAdded
	case 'D':
		return a.th.GitDeleted
	case 'R':
		return a.th.GitRenamed
	default:
		return a.th.GitModified
	}
}

// drawSidebar paints the active sidebar view (Explorer, Search, Source
// Control, Run or Extensions) into rect.
func (a *App) drawSidebar(c *ui.Canvas, rect Rect) {
	th := a.th
	a.geom.sidebar = rect
	a.geom.treeRowRects = a.geom.treeRowRects[:0]
	a.geom.sideRowRects = a.geom.sideRowRects[:0]
	if rect.W < 8 || rect.H < 2 {
		return
	}
	c.Fill(rect.X, rect.Y, rect.W, rect.H, th.SidebarBg)
	c.Fill(rect.X, rect.Y, rect.W, 1, th.SidebarBg)
	a.drawSidebarHeader(c, rect)
	if rect.H < 3 {
		return
	}
	body := Rect{X: rect.X, Y: rect.Y + 1, W: rect.W, H: rect.H - 1}
	switch a.sidebarView {
	case sidebarSearch:
		a.drawSearchPane(c, body)
	case sidebarChanges:
		a.drawChangesPane(c, body)
	case sidebarRun:
		a.drawRunPane(c, body)
	case sidebarExtensions:
		a.drawExtensionsPane(c, body)
	case sidebarApps:
		a.drawAppsPane(c, body)
	case sidebarOutline:
		a.drawOutlinePane(c, body)
	case sidebarLanguageTools:
		a.drawLanguageToolsPane(c, body)
	default:
		a.drawExplorerTree(c, body)
	}
}

// nodeLabel returns the visible label of a tree node (compacted chains show
// their joined "a/b/c" label).
func nodeLabel(n *TreeNode) string {
	if n.CompactName != "" {
		return n.CompactName
	}
	return n.Name
}

// nodeSelfMatch reports whether node n directly matches the lowercase filter
// query q. Queries containing "/" match against the relative path; others
// match the node label.
func nodeSelfMatch(n *TreeNode, q string) bool {
	if q == "" {
		return true
	}
	if strings.Contains(q, "/") {
		return strings.Contains(strings.ToLower(n.Rel), q)
	}
	return strings.Contains(strings.ToLower(nodeLabel(n)), q)
}

// filterNode returns a pruned copy of n keeping nodes that match q and their
// ancestors (context rows). ok is false when nothing in the subtree matches.
func filterNode(n *TreeNode, q string) (*TreeNode, bool) {
	self := nodeSelfMatch(n, q)
	var kids []*TreeNode
	for _, c := range n.Children {
		if fc, ok := filterNode(c, q); ok {
			kids = append(kids, fc)
		}
	}
	if !self && len(kids) == 0 {
		return nil, false
	}
	cp := *n
	cp.Children = kids
	return &cp, true
}

// flattenFiltered flattens a pruned filter tree, keeping every directory on a
// matching branch expanded. Rows matching the filter directly carry
// FilterMatch=true.
func flattenFiltered(root *TreeNode, q string) []TreeRow {
	var rows []TreeRow
	var walk func(n *TreeNode, depth int)
	walk = func(n *TreeNode, depth int) {
		rows = append(rows, TreeRow{Node: n, Depth: depth, Root: n.Root, FilterMatch: depth > 0 && nodeSelfMatch(n, q)})
		for _, c := range n.Children {
			walk(c, depth+1)
		}
	}
	if root != nil {
		walk(root, 0)
	}
	return rows
}

// rebuildFilteredTree rebuilds visible rows from the cached per-root trees
// using a.treeFilter.
func (a *App) rebuildFilteredTree() {
	q := strings.ToLower(strings.TrimSpace(a.treeFilter))
	if q == "" {
		return
	}
	var rows []TreeRow
	for _, node := range a.rootsTree {
		if pruned, ok := filterNode(node, q); ok {
			rows = append(rows, flattenFiltered(pruned, q)...)
		}
	}
	a.tree = rows
	if len(rows) == 0 {
		a.treeSel = 0
		return
	}
	if a.treeSel >= len(rows) || rows[a.treeSel].Depth == 0 || !rows[a.treeSel].FilterMatch {
		for i, r := range rows {
			if r.FilterMatch {
				a.treeSel = i
				break
			}
		}
	}
}

// setTreeFilter updates the Explorer filter and rebuilds rows.
func (a *App) setTreeFilter(q string) {
	a.treeFilter = q
	if strings.TrimSpace(q) == "" {
		a.treeFilter = ""
		a.refreshTree()
		return
	}
	a.rebuildFilteredTree()
	a.treeScroll = 0
}

// startTreeFilter enters Explorer inline filter mode (/).
func (a *App) startTreeFilter() {
	a.treeFilterEditing = true
	if a.treeFilter != "" {
		a.rebuildFilteredTree()
	}
}

// cancelTreeFilter clears the filter query and leaves filter mode. When keep
// is true the query stays active (Enter keeps the filtered view).
func (a *App) cancelTreeFilter(keep bool) {
	a.treeFilterEditing = false
	if keep {
		return
	}
	if a.treeFilter != "" {
		a.treeFilter = ""
		a.refreshTree()
	}
}

// handleTreeFilterKey handles keys while the Explorer inline filter is being
// edited. Returning true means the key was consumed.
func (a *App) handleTreeFilterKey(ev *tcell.EventKey) bool {
	switch ev.Key() {
	case tcell.KeyEscape:
		a.cancelTreeFilter(false)
		return true
	case tcell.KeyEnter:
		a.cancelTreeFilter(true)
		if a.treeSel >= 0 && a.treeSel < len(a.tree) && !a.tree[a.treeSel].Node.Dir {
			a.activateTree(a.treeSel)
		}
		return true
	case tcell.KeyUp:
		if a.treeSel > 0 {
			a.treeSel--
		}
		return true
	case tcell.KeyDown:
		if a.treeSel < len(a.tree)-1 {
			a.treeSel++
		}
		return true
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		rs := []rune(a.treeFilter)
		if len(rs) > 0 {
			a.setTreeFilter(string(rs[:len(rs)-1]))
		}
		return true
	case tcell.KeyRune:
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return true
		}
		if s := ev.Str(); s != "" {
			a.setTreeFilter(a.treeFilter + s)
		}
		return true
	}
	return true
}

// treeGitEntry returns the git status entry for a tree row within its own
// workspace folder.
func (a *App) treeGitEntry(row TreeRow) (git.Entry, bool) {
	if row.Node == nil || row.Node.Dir {
		return git.Entry{}, false
	}
	if len(a.workspaceRoots()) > 1 {
		if st := a.rootGit(a.rowRoot(row)); st != nil && st.isGit {
			e, ok := st.entries[row.Node.Rel]
			return e, ok
		}
		return git.Entry{}, false
	}
	e, ok := a.gitEntries[row.Node.Rel]
	return e, ok
}

// explorerGitStatus resolves the status code and dim flag of an Explorer row,
// including folders (which inherit the highest-priority descendant status).
func (a *App) explorerGitStatus(row TreeRow) (byte, bool, bool) {
	if !a.cfg.Explorer.GitStatusColorsOn() || row.Node == nil {
		return 0, false, false
	}
	roots := a.workspaceRoots()
	rootIdx := rawRootSafe(row.Node.Root, len(roots))
	var entries map[string]git.Entry
	var st *rootGitState
	if rootIdx < len(roots) {
		st = a.rootGit(roots[rootIdx])
	}
	if st != nil && st.isGit {
		entries = st.entries
	} else if len(roots) <= 1 {
		entries = a.gitEntries
	}
	if len(entries) == 0 {
		return 0, false, false
	}
	rank := func(c byte) int {
		switch c {
		case '!':
			return 6
		case 'D':
			return 5
		case 'M':
			return 4
		case 'R':
			return 3
		case 'A':
			return 2
		case '?':
			return 1
		}
		return 0
	}
	code := byte(0)
	bestRank := 0
	bestDim := false
	consider := func(e git.Entry) {
		r := rank(e.Code)
		if r > bestRank {
			bestRank = r
			code = e.Code
			staged := e.X != 0 && e.X != ' ' && e.X != '?' && e.X != '!'
			unstaged := e.Y != 0 && e.Y != ' ' && e.Y != '?'
			bestDim = a.cfg.Explorer.DimStagedGitColors && staged && !unstaged
		}
	}
	if row.Node.Dir {
		prefix := row.Node.Rel
		if prefix != "" {
			prefix += "/"
		}
		for rel, e := range entries {
			if prefix == "" || strings.HasPrefix(rel, prefix) {
				consider(e)
			}
		}
	} else if e, ok := entries[row.Node.Rel]; ok {
		consider(e)
	}
	if code == 0 {
		return 0, false, false
	}
	if code == '?' {
		code = 'U'
	}
	return code, bestDim, true
}

func rawRootSafe(i, n int) int {
	if n <= 0 {
		return 0
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

// explorerStatusStyle maps a status code to its semantic Explorer colour.
func (a *App) explorerStatusStyle(code byte) tcell.Style {
	switch code {
	case 'U', 'A', '?':
		return a.th.GitAdded
	case 'D':
		return a.th.GitDeleted
	case 'R':
		return a.th.GitRenamed
	case '!':
		return a.th.GitConflict
	default:
		return a.th.GitModified
	}
}

// drawExplorerTree paints the workspace file tree into rect.
func (a *App) drawExplorerTree(c *ui.Canvas, rect Rect) {
	th := a.th
	a.geom.treeRowRects = a.geom.treeRowRects[:0]
	if rect.W < 8 || rect.H < 2 {
		return
	}
	top := rect.Y
	filterShown := a.treeFilterEditing || a.treeFilter != ""
	if filterShown {
		st := th.SidebarBg
		if a.treeFilterEditing {
			st = th.SidebarSelected
		}
		c.Fill(rect.X, top, rect.W, 1, st)
		line := a.treeFilter
		if line == "" {
			c.Put(rect.X+2, top, rect.W-3, "Filter (Esc clear)", th.SidebarMuted.Background(st.GetBackground()))
		} else {
			c.Put(rect.X+2, top, rect.W-3, ui.Fit("Filter: "+line, rect.W-3), st)
		}
		top++
	}
	visible := rect.H - (top - rect.Y)
	if visible < 1 {
		return
	}

	// Scroll so the selected row stays visible.
	if a.treeSel < a.treeScroll {
		a.treeScroll = a.treeSel
	}
	if a.treeSel >= a.treeScroll+visible {
		a.treeScroll = a.treeSel - visible + 1
	}
	if a.treeScroll < 0 {
		a.treeScroll = 0
	}
	if maxScroll := max(0, len(a.tree)-visible); a.treeScroll > maxScroll {
		a.treeScroll = maxScroll
	}
	multi := len(a.workspaceRoots()) > 1
	filtering := strings.TrimSpace(a.treeFilter) != ""

	for i := 0; i < visible; i++ {
		idx := a.treeScroll + i
		if idx >= len(a.tree) {
			break
		}
		y := top + i
		row := a.tree[idx]
		rowRect := Rect{X: rect.X, Y: y, W: rect.W, H: 1}
		a.geom.treeRowRects = append(a.geom.treeRowRects, rowRect)
		selected := idx == a.treeSel
		bg := th.SidebarBg
		muted := th.SidebarMuted
		nameStyle := th.SidebarText
		if selected {
			bg = th.SidebarSelected
			muted = th.SidebarSelectedMute
			nameStyle = th.SidebarSelected
		}
		c.Fill(rowRect.X, y, rowRect.W, 1, bg)
		bgColor := bg.GetBackground()

		node := row.Node
		var x int
		if row.Depth == 0 {
			open := true
			if multi {
				open = a.isExpanded(row.Root, "")
			}
			x = rect.X + 1
			chev := glyphChevDown
			if !open {
				chev = glyphChevRight
			}
			c.Set(x, y, chev, muted.Background(bgColor))
			x += 2
			dirGlyph := fileicons.DirOpen
			if !open {
				dirGlyph = fileicons.DirClosed
			}
			x += drawStyledGlyph(c, x, y, dirGlyph.Glyph, a.iconStyle(dirGlyph.Color).Background(bgColor))
			x++
			nameStyle := th.SidebarHeader.Background(bgColor)
			if selected {
				nameStyle = th.SidebarSelected
			}
			if code, dim, ok := a.explorerGitStatus(row); ok && code != 0 {
				st := a.explorerStatusStyle(code).Background(bgColor)
				if dim {
					st = st.Dim(true)
				}
				if selected {
					st = st.Bold(true)
				}
				nameStyle = st
			}
			c.Put(x, y, rect.X+rect.W-x, a.rootName(row.Root), nameStyle)
			if a.focus == focusExplorer && selected {
				c.Set(rect.X, y, glyphTabAccent, th.TabAccent.Background(bgColor))
			}
			continue
		}
		x = rect.X + 1 + (row.Depth-1)*2
		if node.Dir {
			chev := glyphChevRight
			open := a.isExpanded(node.Root, node.Rel)
			if filtering {
				open = true
			}
			if open {
				chev = glyphChevDown
			}
			c.Set(x, y, chev, muted)
			x += 2
			ic := fileicons.ForDir(open)
			x += drawStyledGlyph(c, x, y, ic.Glyph, a.iconStyle(ic.Color).Background(bgColor))
			x++
		} else {
			ic := fileicons.ForFile(node.Name)
			x += drawStyledGlyph(c, x, y, ic.Glyph, a.iconStyle(ic.Color).Background(bgColor))
			x++
		}
		badge := byte(0)
		dimStatus := false
		statusCode := byte(0)
		if code, dim, ok := a.explorerGitStatus(row); ok {
			statusCode, dimStatus = code, dim
			if !node.Dir {
				badge = code
			}
		} else if e, ok := a.treeGitEntry(row); ok {
			badge = e.Code
			if badge == '?' {
				badge = 'U'
			}
		}
		maxW := rect.X + rect.W - 1 - x
		if badge != 0 {
			maxW -= 2
			c.Set(rect.X+rect.W-2, y, string(badge), a.gitBadgeStyle(badge).Background(bgColor).Bold(true))
		}
		if maxW > 0 {
			labelStyle := nameStyle.Background(bgColor)
			if statusCode != 0 {
				st := a.explorerStatusStyle(statusCode).Background(bgColor)
				if dimStatus {
					st = st.Dim(true)
				}
				if selected {
					st = st.Bold(true)
				}
				labelStyle = st
			}
			if filtering && !selected && !row.FilterMatch {
				// Ancestor context rows are dimmed while a filter is active.
				labelStyle = th.SidebarMuted.Background(bgColor)
			}
			c.Put(x, y, maxW, nodeLabel(node), labelStyle)
		}
	}
}

// drawStyledGlyph draws one grapheme with a full style (foreground and bg).
func drawStyledGlyph(c *ui.Canvas, x, y int, g string, st tcell.Style) int {
	return c.Put(x, y, 4, g, st) - x
}
