package app

import (
	"math"
	"os"
	"path/filepath"

	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/editor"
)

const maxEditorGroups = 16

// Split directions for splitNode.dir.
const (
	splitNone  = 0
	splitRight = 1 // children side by side (left | right)
	splitDown  = 2 // children stacked (top / bottom)
)

// Group is one editor group: a tab list with an active tab and a screen rect.
type Group struct {
	ID         int
	Tabs       []*Tab
	Active     int
	X, Y, W, H int
	tabRects   []Rect
}

// splitNode is a leaf (one editor group) or a binary split of two children.
type splitNode struct {
	leaf  *Group
	dir   int
	a, b  *splitNode
	ratio float64
	rect  Rect
}

type divider struct {
	rect Rect
	node *splitNode
	dir  int
}

func newLeaf(g *Group) *splitNode { return &splitNode{leaf: g} }

// ensureGroup makes sure at least one editor group and a layout root exist.
func (a *App) ensureGroup() {
	if len(a.groups) == 0 {
		g := &Group{ID: a.nextGroupID, Active: a.active}
		a.nextGroupID++
		a.groups = []*Group{g}
		a.activeGroup = 0
		a.layout = newLeaf(g)
	}
}

// syncGroup stores the live tab slice into the active group.
func (a *App) syncGroup() {
	if len(a.groups) == 0 || a.activeGroup < 0 || a.activeGroup >= len(a.groups) {
		return
	}
	g := a.groups[a.activeGroup]
	g.Tabs = a.tabs
	g.Active = a.active
	if g.Active >= 0 && g.Active < len(g.Tabs) {
		if t := g.Tabs[g.Active]; t != nil && t.Term == nil && t.Buf != nil && t.Buf.Doc.Path != "" {
			a.lastFileTab = t
		}
	}
	a.applyActiveGit()
}

// switchGroup focuses group i and loads its tabs.
func (a *App) switchGroup(i int) {
	if i < 0 || i >= len(a.groups) || i == a.activeGroup {
		return
	}
	a.cancelTermForward()
	a.syncGroup()
	a.activeGroup = i
	g := a.groups[i]
	a.tabs = g.Tabs
	a.active = g.Active
	if a.active < 0 || a.active >= len(a.tabs) {
		a.active = max(0, len(a.tabs)-1)
	}
	a.focus = focusEditor
	a.pendingClose = nil
	a.comp = nil
	a.hover = nil
	a.clearPending()
	if a.findBar != nil {
		a.closeFindBar()
	}
	a.autoRevealActive()
	a.refreshOutlineIfVisible()
}

// groupOf returns the group containing tab, if any.
func (a *App) groupOf(tab *Tab) (int, *Group) {
	a.syncGroup()
	for i, g := range a.groups {
		for _, t := range g.Tabs {
			if t == tab {
				return i, g
			}
		}
	}
	if len(a.groups) > 0 {
		return a.activeGroup, a.groups[a.activeGroup]
	}
	return -1, nil
}

// tabView describes a buffer view in one group; views of the same document
// share Doc and Hist.
type sharedView struct {
	path string
	doc  *core.Doc
	hist *core.History
}

func findSharedView(groups []*Group, path string) *sharedView {
	for _, g := range groups {
		for _, t := range g.Tabs {
			if t.Buf != nil && t.Buf.Doc != nil && t.Buf.Doc.Path == path {
				return &sharedView{path: path, doc: t.Buf.Doc, hist: t.Buf.Hist}
			}
		}
	}
	return nil
}

// placeholderTab creates an untouched untitled document numbered across the
// workspace. Opening a file replaces it; editing keeps it as its own tab.
func (a *App) placeholderTab() *Tab {
	a.untitledSeq++
	buf := editor.Scratch()
	t := &Tab{Buf: buf, Syn: nil, Lang: "text", lspVersion: -1, placeholder: true, number: a.untitledSeq}
	t.Buf.AutoIndent = a.cfg.AutoIndentOn()
	t.Buf.AutoDedent = a.cfg.AutoDedentOn()
	t.Buf.AutoClose = a.cfg.AutoCloseOn()
	t.Buf.TabSize = a.cfg.TabSize
	t.Buf.UseTabs = a.cfg.UseTabs
	return t
}

// addTabToGroup appends tab to group g. When g's active tab is an untouched
// placeholder it is replaced instead.
func (a *App) addTabToGroup(g *Group, t *Tab) {
	if g.Active >= 0 && g.Active < len(g.Tabs) {
		cur := g.Tabs[g.Active]
		if cur.placeholder && !cur.Buf.Doc.Dirty {
			a.lspCloseTab(cur)
			g.Tabs[g.Active] = t
			return
		}
	}
	g.Tabs = append(g.Tabs, t)
	g.Active = len(g.Tabs) - 1
}

// splitActive creates a new editor group by splitting the active one to the
// right (splitRight) or downward (splitDown). The new group starts with an
// independent numbered untitled placeholder and takes focus.
func (a *App) splitActive(dir int) (*Group, bool) {
	if len(a.groups) >= maxEditorGroups {
		a.toast("Maximum of 16 editor groups reached", toastWarn)
		return nil, false
	}
	a.ensureGroup()
	a.syncGroup()
	parentLeaf := a.findLeafNode(a.layout, a.groups[a.activeGroup])
	if parentLeaf == nil {
		return nil, false
	}
	ng := &Group{ID: a.nextGroupID}
	a.nextGroupID++
	ph := a.placeholderTab()
	ng.Tabs = []*Tab{ph}
	ng.Active = 0
	// Insert the new group right after the active one.
	idx := a.activeGroup
	a.groups = append(a.groups[:idx+1], append([]*Group{ng}, a.groups[idx+1:]...)...)
	inner := &splitNode{dir: dir, a: parentLeaf, b: newLeaf(ng), ratio: 0.5}
	a.layout = a.replaceLeaf(a.layout, parentLeaf, inner)
	a.syncGroup() // groups slice changed indices after insert
	// The active group index shifted only for groups after it; the new group
	// now sits at idx+1.
	a.switchGroup(idx + 1)
	a.toast("Split editor group ("+itoa(len(a.groups))+"/16)", toastInfo)
	return ng, true
}

// findLeafNode returns the leaf node whose group is g.
func (a *App) findLeafNode(n *splitNode, g *Group) *splitNode {
	if n == nil {
		return nil
	}
	if n.leaf != nil {
		if n.leaf == g {
			return n
		}
		return nil
	}
	if l := a.findLeafNode(n.a, g); l != nil {
		return l
	}
	return a.findLeafNode(n.b, g)
}

// replaceLeaf returns a copy of n with old replaced by repl; the original
// node may be mutated in place for simplicity.
func (a *App) replaceLeaf(n, old, repl *splitNode) *splitNode {
	if n == old {
		return repl
	}
	if n == nil || n.leaf != nil {
		return n
	}
	n.a = a.replaceLeaf(n.a, old, repl)
	n.b = a.replaceLeaf(n.b, old, repl)
	return n
}

// removeLeaf drops the leaf for group g from the layout, collapsing its
// parent into the sibling.
func (a *App) removeLeaf(n *splitNode, g *Group) *splitNode {
	if n == nil {
		return nil
	}
	if n.leaf != nil {
		if n.leaf == g {
			return nil
		}
		return n
	}
	if n.a != nil && n.a.leaf == g {
		return n.b
	}
	if n.b != nil && n.b.leaf == g {
		return n.a
	}
	n.a = a.removeLeaf(n.a, g)
	n.b = a.removeLeaf(n.b, g)
	return n
}

// closeSplit merges the active group's tabs into a neighbouring group and
// removes the active group. With one group it does nothing.
func (a *App) closeSplit() bool {
	if len(a.groups) <= 1 {
		return false
	}
	a.syncGroup()
	idx := a.activeGroup
	g := a.groups[idx]
	// Neighbour: the next group in slice order, else the previous.
	dstIdx := idx + 1
	if dstIdx >= len(a.groups) {
		dstIdx = idx - 1
	}
	dst := a.groups[dstIdx]
	// Merge tabs, keeping one view per document that exists in both groups.
	for _, t := range g.Tabs {
		if t.placeholder && !t.Buf.Doc.Dirty {
			continue
		}
		if t.Buf.Doc.Path != "" {
			dup := false
			for _, dt := range dst.Tabs {
				if dt.Buf.Doc.Path == t.Buf.Doc.Path {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
		}
		dst.Tabs = append(dst.Tabs, t)
	}
	if dst.Active >= len(dst.Tabs) {
		dst.Active = len(dst.Tabs) - 1
	}
	// Remove the group from the slice and the layout.
	groups := a.groups[:idx]
	groups = append(groups, a.groups[idx+1:]...)
	a.groups = groups
	a.layout = a.removeLeaf(a.layout, g)
	// The destination group's index moved when g was before it.
	if dstIdx > idx {
		dstIdx--
	}
	a.activeGroup = -1
	a.switchGroup(dstIdx)
	a.activeGroup = dstIdx
	if a.active >= len(a.tabs) {
		a.active = max(0, len(a.tabs)-1)
	}
	if a.activeGroup < 0 || a.activeGroup >= len(a.groups) {
		a.activeGroup = 0
	}
	return true
}

// closeEmptyGroup removes the active group when it has no tabs left.
func (a *App) closeEmptyGroup() {
	if len(a.groups) <= 1 {
		a.groups = nil
		a.layout = nil
		a.activeGroup = 0
		a.tabs = nil
		a.active = 0
		return
	}
	a.syncGroup()
	idx := a.activeGroup
	g := a.groups[idx]
	dstIdx := idx + 1
	if dstIdx >= len(a.groups) {
		dstIdx = idx - 1
	}
	a.groups = append(a.groups[:idx], a.groups[idx+1:]...)
	a.layout = a.removeLeaf(a.layout, g)
	if dstIdx > idx {
		dstIdx--
	}
	a.activeGroup = dstIdx
	a.tabs = a.groups[dstIdx].Tabs
	a.active = a.groups[dstIdx].Active
	if a.active < 0 || a.active >= len(a.tabs) {
		a.active = max(0, len(a.tabs)-1)
	}
}

// equalizeSplits sets every split ratio to 0.5.
func (a *App) equalizeSplits() {
	var walk func(n *splitNode)
	walk = func(n *splitNode) {
		if n == nil || n.leaf != nil {
			return
		}
		n.ratio = 0.5
		walk(n.a)
		walk(n.b)
	}
	walk(a.layout)
	a.toast("Split sizes equalized", toastInfo)
}

// nextGroupFrom cycles groups in order starting after cur.
func (a *App) nextGroupFrom(cur, delta int) int {
	n := len(a.groups)
	if n == 0 {
		return 0
	}
	return ((cur+delta)%n + n) % n
}

// focusNextGroup implements F6 / Shift+F6: cycle through editor groups, the
// sidebar and the bottom panel.
func (a *App) focusNextGroup(delta int) {
	if len(a.groups) == 0 {
		return
	}
	if a.focus == focusEditor {
		// Try the next editor group; at the edge continue to sidebar/panel.
		cur := a.activeGroup
		next := cur + delta
		if next >= 0 && next < len(a.groups) {
			a.switchGroup(next)
			return
		}
		if delta > 0 {
			if a.sidebarVisible {
				a.focus = focusExplorer
				return
			}
			if a.panelVisible {
				a.focus = focusPanel
				return
			}
		} else {
			if a.panelVisible {
				a.focus = focusPanel
				return
			}
			if a.sidebarVisible {
				a.focus = focusExplorer
				return
			}
		}
		a.switchGroup(a.nextGroupFrom(cur, delta))
		return
	}
	if a.focus == focusExplorer {
		if delta > 0 && a.panelVisible {
			a.focus = focusPanel
			return
		}
		a.focus = focusEditor
		if delta < 0 || len(a.groups) > 0 {
			a.switchGroup(a.nextGroupFrom(a.activeGroup, delta))
		}
		return
	}
	if a.focus == focusPanel {
		if delta < 0 && a.sidebarVisible {
			a.focus = focusExplorer
			return
		}
		a.focus = focusEditor
		a.switchGroup(a.nextGroupFrom(a.activeGroup, delta))
	}
}

// focusGroupDir moves focus to the nearest editor group in direction
// ("left", "right", "up", "down") based on laid-out rectangles.
func (a *App) focusGroupDir(dir string) bool {
	if len(a.groups) < 2 {
		return false
	}
	a.syncGroup()
	cur := a.groups[a.activeGroup]
	cx := cur.X + cur.W/2
	cy := cur.Y + cur.H/2
	best := -1
	bestDist := math.MaxInt
	for i, g := range a.groups {
		if i == a.activeGroup || g.W == 0 {
			continue
		}
		gx := g.X + g.W/2
		gy := g.Y + g.H/2
		ok := false
		var dist int
		switch dir {
		case "left":
			ok = gx < cx
			dist = cx - gx + abs(gy-cy)*4
		case "right":
			ok = gx > cx
			dist = gx - cx + abs(gy-cy)*4
		case "up":
			ok = gy < cy
			dist = cy - gy + abs(gx-cx)*4
		case "down":
			ok = gy > cy
			dist = gy - cy + abs(gx-cx)*4
		}
		if ok && dist < bestDist {
			bestDist = dist
			best = i
		}
	}
	if best >= 0 {
		a.switchGroup(best)
		return true
	}
	return false
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// layoutGroups computes group rectangles and divider hit areas within area.
func (a *App) layoutGroups(area Rect) {
	a.dividers = a.dividers[:0]
	a.geom.groupRects = a.geom.groupRects[:0]
	a.geom.dividerRects = a.geom.dividerRects[:0]
	if a.layout == nil || len(a.groups) == 0 {
		return
	}
	a.computeLayout(a.layout, area)
	for _, g := range a.groups {
		a.geom.groupRects = append(a.geom.groupRects, Rect{X: g.X, Y: g.Y, W: g.W, H: g.H})
	}
	for _, d := range a.dividers {
		a.geom.dividerRects = append(a.geom.dividerRects, d.rect)
	}
}

func (a *App) computeLayout(n *splitNode, r Rect) {
	if n == nil {
		return
	}
	n.rect = r
	if n.leaf != nil {
		n.leaf.X, n.leaf.Y, n.leaf.W, n.leaf.H = r.X, r.Y, r.W, r.H
		return
	}
	ratio := n.ratio
	if ratio <= 0.05 || ratio >= 0.95 {
		ratio = 0.5
	}
	if n.dir == splitRight {
		usable := r.W - 1
		if usable < 2 {
			a.computeLayout(n.a, r)
			a.computeLayout(n.b, Rect{X: r.X, Y: r.Y, W: 0, H: 0})
			return
		}
		wa := int(math.Round(float64(usable) * ratio))
		wa = min(max(wa, 1), usable-1)
		a.computeLayout(n.a, Rect{X: r.X, Y: r.Y, W: wa, H: r.H})
		div := Rect{X: r.X + wa, Y: r.Y, W: 1, H: r.H}
		a.dividers = append(a.dividers, divider{rect: div, node: n, dir: n.dir})
		a.computeLayout(n.b, Rect{X: r.X + wa + 1, Y: r.Y, W: usable - wa, H: r.H})
		return
	}
	usable := r.H - 1
	if usable < 2 {
		a.computeLayout(n.a, r)
		a.computeLayout(n.b, Rect{X: r.X, Y: r.Y, W: 0, H: 0})
		return
	}
	ha := int(math.Round(float64(usable) * ratio))
	ha = min(max(ha, 1), usable-1)
	a.computeLayout(n.a, Rect{X: r.X, Y: r.Y, W: r.W, H: ha})
	div := Rect{X: r.X, Y: r.Y + ha, W: r.W, H: 1}
	a.dividers = append(a.dividers, divider{rect: div, node: n, dir: n.dir})
	a.computeLayout(n.b, Rect{X: r.X, Y: r.Y + ha + 1, W: r.W, H: usable - ha})
}

// dividerAt returns the divider containing (mx, my). Only divider cells
// themselves count; the first content column beside a divider never does.
func (a *App) dividerAt(mx, my int) *divider {
	for i := range a.dividers {
		d := &a.dividers[i]
		if d.rect.Contains(mx, my) {
			return d
		}
	}
	return nil
}

// dragDividerTo updates the ratio of a split being dragged to mx/my.
func (a *App) dragDividerTo(n *splitNode, mx, my int) {
	if n == nil {
		return
	}
	parent := n.rect
	if n.dir == splitRight {
		usable := parent.W - 1
		if usable < 2 {
			return
		}
		wa := min(max(mx-parent.X, 1), usable-1)
		n.ratio = float64(wa) / float64(usable)
	} else {
		usable := parent.H - 1
		if usable < 2 {
			return
		}
		ha := min(max(my-parent.Y, 1), usable-1)
		n.ratio = float64(ha) / float64(usable)
	}
}

// groupIndexAt returns the group containing (mx, my), or -1.
func (a *App) groupIndexAt(mx, my int) int {
	for i, g := range a.groups {
		if mx >= g.X && mx < g.X+g.W && my >= g.Y && my < g.Y+g.H {
			return i
		}
	}
	return -1
}

// --- multi-view shared documents ---

// openPathInGroup opens path as a view in group gi. If the group already shows
// path its tab is activated; otherwise a new view shares Doc and Hist with any
// existing view of the same file.
func (a *App) openPathInGroup(path string, gi int) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	a.syncGroup()
	if gi < 0 || gi >= len(a.groups) {
		gi = a.activeGroup
	}
	g := a.groups[gi]
	// Already open in this group: just activate it.
	for i, t := range g.Tabs {
		if t.Buf.Doc.Path == abs {
			if gi == a.activeGroup {
				a.active = i
				a.focus = focusEditor
			} else {
				g.Active = i
				a.switchGroup(gi)
			}
			return nil
		}
	}
	var buf *editor.Buffer
	if sh := findSharedView(a.groups, abs); sh != nil {
		// Another group already has this document: create a view sharing
		// text, undo history and save state with an independent cursor.
		buf = editor.NewBuffer(sh.doc)
		buf.Hist = sh.hist
	} else {
		buf, err = a.loadBuffer(abs)
		if err != nil {
			return err
		}
	}
	t := a.newTab(buf)
	if fi, statErr := os.Stat(abs); statErr == nil {
		t.mtime = fi.ModTime()
		mb := fi.Size() / (1024 * 1024)
		if a.cfg.LargeFileHighlightMB > 0 && mb >= int64(a.cfg.LargeFileHighlightMB) {
			t.Syn = nil
		}
		if a.cfg.LargeFileReadOnlyMB > 0 && mb >= int64(a.cfg.LargeFileReadOnlyMB) {
			t.ReadOnly = true
		}
	}
	a.addTabToGroup(g, t)
	g.Active = indexOfTab(g.Tabs, t)
	// If we opened in another group, switch to it so the new view is visible.
	if gi != a.activeGroup {
		a.activeGroup = gi
		a.tabs = g.Tabs
		a.active = g.Active
		a.focus = focusEditor
	} else {
		// Mirror addTab for the active group.
		a.tabs = g.Tabs
		a.active = g.Active
		a.focus = focusEditor
		a.closePalette()
		a.clearPending()
		a.hover = nil
		a.comp = nil
		if a.findBar != nil {
			a.closeFindBar()
		}
		a.lspOpen(t)
	}
	return nil
}

func indexOfTab(tabs []*Tab, t *Tab) int {
	for i, x := range tabs {
		if x == t {
			return i
		}
	}
	return max(0, len(tabs)-1)
}

// openToSide opens another view of the active document. With a single group
// it creates a right split; with multiple groups it uses the group to the
// right, or the next group.
func (a *App) openToSide() {
	a.ensureGroup()
	t := a.ActiveTab()
	if t == nil {
		return
	}
	if t.Buf.Doc.Path == "" {
		a.toast("Save the file before opening it to the side", toastInfo)
		return
	}
	a.openPathToSide(t.Buf.Doc.Path)
}

// openPathToSide opens path in an editor group beside the active one,
// creating a right split when only one group exists.
func (a *App) openPathToSide(path string) {
	if len(a.groups) == 1 {
		if _, ok := a.splitActive(splitRight); !ok {
			return
		}
		_ = a.openPathInGroup(path, a.activeGroup)
		return
	}
	a.syncGroup()
	cur := a.groups[a.activeGroup]
	target := -1
	for i, g := range a.groups {
		if g.X > cur.X && i != a.activeGroup {
			if target < 0 || g.X < a.groups[target].X {
				target = i
			}
		}
	}
	if target < 0 {
		target = a.nextGroupFrom(a.activeGroup, 1)
	}
	_ = a.openPathInGroup(path, target)
}

// openExplorerFileToSide implements "Split: Open Explorer File to the Side"
// for the file selected in the Explorer tree.
func (a *App) openExplorerFileToSide() {
	if a.treeSel < 0 || a.treeSel >= len(a.tree) {
		a.toast("Select a file in the Explorer first", toastInfo)
		return
	}
	row := a.tree[a.treeSel]
	if row.Node.Dir {
		a.toast("Select a file, not a folder", toastInfo)
		return
	}
	a.openPathToSide(filepath.Join(a.rowRoot(row), filepath.FromSlash(row.Node.Rel)))
}

// moveTabToOtherGroup moves the active tab to the other group (creating a
// right split when only one group exists).
func (a *App) moveTabToOtherGroup() {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	if len(a.groups) == 1 {
		if _, ok := a.splitActive(splitRight); !ok {
			return
		}
		// Move the tab from the previous group into the new group, replacing
		// its placeholder.
		prev := a.groups[a.activeGroup-1]
		a.removeTabFromGroup(prev, t)
		dst := a.groups[a.activeGroup]
		dst.Tabs = []*Tab{t}
		dst.Active = 0
		a.tabs = dst.Tabs
		a.active = 0
		a.refocusAfterMove(prev)
		return
	}
	from := a.groups[a.activeGroup]
	dstIdx := a.nextGroupFrom(a.activeGroup, 1)
	dst := a.groups[dstIdx]
	// Moving a document already open in the destination keeps one view.
	for _, dt := range dst.Tabs {
		if dt.Buf.Doc.Path != "" && dt.Buf.Doc.Path == t.Buf.Doc.Path {
			a.removeTabFromGroup(from, t)
			a.refocusAfterMove(from)
			return
		}
	}
	a.removeTabFromGroup(from, t)
	// Replace an untouched placeholder in the destination.
	replaced := false
	if dst.Active >= 0 && dst.Active < len(dst.Tabs) && dst.Tabs[dst.Active].placeholder && !dst.Tabs[dst.Active].Buf.Doc.Dirty {
		dst.Tabs[dst.Active] = t
		replaced = true
	}
	if !replaced {
		dst.Tabs = append(dst.Tabs, t)
		dst.Active = len(dst.Tabs) - 1
	}
	a.refocusAfterMove(from)
}

func (a *App) removeTabFromGroup(g *Group, t *Tab) {
	if g.Active >= 0 && g.Active < len(g.Tabs) && g.Tabs[g.Active] == t {
		a.lspCloseTab(t)
	}
	for i, x := range g.Tabs {
		if x == t {
			g.Tabs = append(g.Tabs[:i], g.Tabs[i+1:]...)
			if g.Active >= len(g.Tabs) {
				g.Active = len(g.Tabs) - 1
			}
			if g.Active < 0 {
				g.Active = 0
			}
			break
		}
	}
}

// refocusAfterMove makes sure the source group still exists and the live
// tab slice reflects the group state.
func (a *App) refocusAfterMove(from *Group) {
	a.syncGroup()
	if len(from.Tabs) == 0 && len(a.groups) > 1 {
		// Remove the emptied source group.
		idx := -1
		for i, g := range a.groups {
			if g == from {
				idx = i
				break
			}
		}
		if idx >= 0 {
			a.groups = append(a.groups[:idx], a.groups[idx+1:]...)
			a.layout = a.removeLeaf(a.layout, from)
			if idx < a.activeGroup {
				a.activeGroup--
			} else if a.activeGroup >= len(a.groups) {
				a.activeGroup = len(a.groups) - 1
			}
		}
	} else if from.Active >= len(from.Tabs) {
		from.Active = max(0, len(from.Tabs)-1)
	}
	if a.activeGroup < 0 || a.activeGroup >= len(a.groups) {
		a.activeGroup = 0
	}
	g := a.groups[a.activeGroup]
	a.tabs = g.Tabs
	a.active = g.Active
	if a.active >= len(a.tabs) {
		a.active = max(0, len(a.tabs)-1)
	}
}

// lspCloseTab closes LSP state for a tab without touching the tab list.
func (a *App) lspCloseTab(t *Tab) {
	if t != nil {
		a.lspClose(t)
	}
}
