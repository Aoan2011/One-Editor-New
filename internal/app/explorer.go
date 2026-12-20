package app

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/fileicons"
	"github.com/one-editor-new/one-editor-new/internal/finder"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// TreeNode is a directory or file in the explorer tree.
type TreeNode struct {
	Name     string
	Rel      string
	Dir      bool
	Children []*TreeNode
}

// TreeRow is one visible line of the flattened tree.
type TreeRow struct {
	Node  *TreeNode
	Depth int
}

func buildTree(root string, files []string, dirs []string) *TreeNode {
	r := &TreeNode{Name: filepath.Base(root), Dir: true}
	index := map[string]*TreeNode{"": r}
	ensure := func(parts []string, finalDir bool) {
		cur := r
		rel := ""
		for i, part := range parts {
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

func flattenTree(root *TreeNode, expanded map[string]bool) []TreeRow {
	var rows []TreeRow
	var walk func(n *TreeNode, depth int)
	walk = func(n *TreeNode, depth int) {
		rows = append(rows, TreeRow{Node: n, Depth: depth})
		if n.Dir && (depth == 0 || expanded[n.Rel]) {
			for _, c := range n.Children {
				walk(c, depth+1)
			}
		}
	}
	if root != nil {
		walk(root, 0)
	}
	return rows
}

// refreshTree walks the workspace and rebuilds visible rows.
func (a *App) refreshTree() {
	if a.root == "" {
		a.tree = nil
		return
	}
	a.files = finder.Walk(a.root, 20000)
	dirs := finder.WalkDirs(a.root, 5000)
	a.filesLoaded = true
	root := buildTree(a.root, a.files, dirs)
	a.tree = flattenTree(root, a.expanded)
	if a.treeSel >= len(a.tree) {
		a.treeSel = max(0, len(a.tree)-1)
	}
}

// reloadTree forces a fresh walk on next refresh.
func (a *App) reloadTree() {
	a.filesLoaded = false
	a.refreshTree()
}

// revealInTree expands ancestors of abs and selects it.
func (a *App) revealInTree(abs string) {
	rel, err := filepath.Rel(a.root, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return
	}
	rel = filepath.ToSlash(rel)
	if rel == "." {
		a.selectTreeRel("")
		return
	}
	parts := strings.Split(rel, "/")
	for i := 1; i < len(parts); i++ {
		a.expanded[strings.Join(parts[:i], "/")] = true
	}
	a.refreshTree()
	a.selectTreeRel(rel)
}

func (a *App) selectTreeRel(rel string) {
	for i, row := range a.tree {
		if row.Node.Rel == rel {
			a.treeSel = i
			return
		}
	}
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
	rel := row.Node.Rel
	if a.expanded[rel] {
		delete(a.expanded, rel)
	} else {
		a.expanded[rel] = true
	}
	a.refreshTree()
	a.selectTreeRel(rel)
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
	path := filepath.Join(a.root, filepath.FromSlash(row.Node.Rel))
	if err := a.OpenPath(path); err != nil {
		a.toast("Cannot open "+row.Node.Rel+": "+err.Error(), toastError)
	}
}

// gitBadgeStyle returns the badge style for a status code.
func (a *App) gitBadgeStyle(code byte) tcell.Style {
	switch code {
	case '?':
		return a.th.GitUntracked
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
	title := strings.ToUpper(a.sidebarTitle())
	c.Fill(rect.X, rect.Y, rect.W, 1, th.SidebarBg)
	c.Put(rect.X+2, rect.Y, rect.W-3, ui.Fit(title, rect.W-3), th.SidebarHeader)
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
	default:
		a.drawExplorerTree(c, body)
	}
}

// drawExplorerTree paints the workspace file tree into rect.
func (a *App) drawExplorerTree(c *ui.Canvas, rect Rect) {
	th := a.th
	a.geom.treeRowRects = a.geom.treeRowRects[:0]
	if rect.W < 8 || rect.H < 2 {
		return
	}

	// Scroll so the selected row stays visible.
	visible := rect.H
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

	for i := 0; i < visible; i++ {
		idx := a.treeScroll + i
		if idx >= len(a.tree) {
			break
		}
		y := rect.Y + i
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
			x = rect.X + 1
			c.Set(x, y, glyphChevDown, muted.Background(bgColor))
			x += 2
			x += drawStyledGlyph(c, x, y, fileicons.DirOpen.Glyph, a.iconStyle(fileicons.DirOpen.Color).Background(bgColor))
			x++
			nameStyle := th.SidebarHeader.Background(bgColor)
			if selected {
				nameStyle = th.SidebarSelected
			}
			c.Put(x, y, rect.X+rect.W-x, node.Name, nameStyle)
			if a.focus == focusExplorer && selected {
				c.Set(rect.X, y, glyphTabAccent, th.TabAccent.Background(bgColor))
			}
			continue
		}
		x = rect.X + 1 + (row.Depth-1)*2
		if node.Dir {
			chev := glyphChevRight
			if a.expanded[node.Rel] {
				chev = glyphChevDown
			}
			c.Set(x, y, chev, muted)
			x += 2
			ic := fileicons.ForDir(a.expanded[node.Rel])
			x += drawStyledGlyph(c, x, y, ic.Glyph, a.iconStyle(ic.Color).Background(bgColor))
			x++
		} else {
			ic := fileicons.ForFile(node.Name)
			x += drawStyledGlyph(c, x, y, ic.Glyph, a.iconStyle(ic.Color).Background(bgColor))
			x++
		}
		badge := byte(0)
		if !node.Dir {
			if e, ok := a.gitEntries[node.Rel]; ok {
				badge = e.Code
			}
		}
		maxW := rect.X + rect.W - 1 - x
		if badge != 0 {
			maxW -= 2
			c.Set(rect.X+rect.W-2, y, string(badge), a.gitBadgeStyle(badge).Background(bgColor).Bold(true))
		}
		if maxW > 0 {
			c.Put(x, y, maxW, node.Name, nameStyle.Background(bgColor))
		}
	}
}

// drawStyledGlyph draws one grapheme with a full style (foreground and bg).
func drawStyledGlyph(c *ui.Canvas, x, y int, g string, st tcell.Style) int {
	return c.Put(x, y, 4, g, st) - x
}
