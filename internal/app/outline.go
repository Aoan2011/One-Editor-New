package app

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/lsp"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// outlineNode is one symbol in the merged Outline tree. Line/Col are the
// zero-based start of SelectionRange in UTF-16 columns; they identify the
// symbol across servers and are converted with lsp.RuneCol when jumping.
type outlineNode struct {
	Name     string
	Detail   string
	Kind     int
	Line     int
	Col      int
	EndLine  int
	EndCol   int
	Key      string
	Children []*outlineNode
}

// outlineRow is one visible flattened row of the Outline sidebar.
type outlineRow struct {
	Node        *outlineNode
	Depth       int
	Key         string
	HasChildren bool
	Collapsed   bool
}

func outlineNodeKey(n *outlineNode) string {
	return fmt.Sprintf("%d:%d:%s", n.Line, n.Col, n.Name)
}

func outlineNodeFromLSP(s lsp.DocumentSymbol) *outlineNode {
	n := &outlineNode{
		Name:    strings.TrimSpace(s.Name),
		Detail:  strings.TrimSpace(s.Detail),
		Kind:    s.Kind,
		Line:    s.SelectionRange.Start.Line,
		Col:     s.SelectionRange.Start.Character,
		EndLine: s.Range.End.Line,
		EndCol:  s.Range.End.Character,
	}
	if n.Name == "" {
		n.Name = "(anonymous)"
	}
	n.Key = outlineNodeKey(n)
	for _, ch := range s.Children {
		n.Children = append(n.Children, outlineNodeFromLSP(ch))
	}
	return n
}

// mergeOutlineResults merges documentSymbol trees from several servers in
// provider order. Symbols at the same selection position and name are treated
// as duplicates and their children merged; every level is ordered by source
// position. The input slices are not mutated.
func mergeOutlineResults(groups [][]lsp.DocumentSymbol) []*outlineNode {
	var roots []*outlineNode
	for _, group := range groups {
		for _, sym := range group {
			mergeOutlineNode(&roots, outlineNodeFromLSP(sym))
		}
	}
	sortOutlineNodes(roots)
	return roots
}

func mergeOutlineNode(dst *[]*outlineNode, n *outlineNode) {
	if n == nil {
		return
	}
	for _, existing := range *dst {
		if existing.Key == n.Key {
			if existing.Detail == "" {
				existing.Detail = n.Detail
			}
			if n.EndLine > existing.EndLine || (n.EndLine == existing.EndLine && n.EndCol > existing.EndCol) {
				existing.EndLine, existing.EndCol = n.EndLine, n.EndCol
			}
			for _, ch := range n.Children {
				mergeOutlineNode(&existing.Children, ch)
			}
			return
		}
	}
	*dst = append(*dst, n)
}

func sortOutlineNodes(nodes []*outlineNode) {
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Col != b.Col {
			return a.Col < b.Col
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Kind < b.Kind
	})
	for _, n := range nodes {
		if len(n.Children) > 0 {
			sortOutlineNodes(n.Children)
		}
	}
}

// outlineVisibleRows flattens the outline respecting collapsed nodes.
func (a *App) outlineVisibleRows() []outlineRow {
	return a.flattenOutline(a.outlineNodes, false)
}

// allOutlineRows flattens every symbol regardless of collapse state (used by
// the Go to Symbol palette so folded children remain searchable).
func (a *App) allOutlineRows() []outlineRow {
	return a.flattenOutline(a.outlineNodes, true)
}

func (a *App) flattenOutline(nodes []*outlineNode, includeCollapsed bool) []outlineRow {
	var rows []outlineRow
	var walk func(list []*outlineNode, depth int, prefix string)
	walk = func(list []*outlineNode, depth int, prefix string) {
		for _, n := range list {
			if n == nil {
				continue
			}
			full := prefix + "/" + n.Key
			collapsed := a.outlineCollapsed[full]
			rows = append(rows, outlineRow{
				Node: n, Depth: depth, Key: full,
				HasChildren: len(n.Children) > 0, Collapsed: collapsed,
			})
			if len(n.Children) > 0 && (includeCollapsed || !collapsed) {
				walk(n.Children, depth+1, full)
			}
		}
	}
	walk(nodes, 0, "")
	return rows
}

// requestOutline fetches document symbols for t (unless a fresh result for
// the same document is cached and force is false), merges responses from all
// of the tab's language servers and updates the Outline sidebar state.
func (a *App) requestOutline(t *Tab, force bool) {
	if a.outlineCollapsed == nil {
		a.outlineCollapsed = map[string]bool{}
	}
	invalid := t == nil || t.Buf == nil || t.Term != nil || t.Diff != nil || t.Buf.Doc.Path == ""
	if invalid {
		a.outlineSeq++
		a.outlineTab = t
		a.outlinePath = ""
		a.outlineNodes = nil
		a.outlineLoading = false
		a.outlineLoaded = false
		a.outlineErr = ""
		if a.outlinePalettePending {
			a.outlinePalettePending = false
			a.openOutlinePaletteFromCache(t)
		}
		return
	}
	path := filepath.Clean(t.Buf.Doc.Path)
	same := a.outlineTab == t && a.outlinePath == path
	if !same {
		a.outlineTab = t
		a.outlinePath = path
		a.outlineNodes = nil
		a.outlineCollapsed = map[string]bool{}
		a.outlineErr = ""
		a.outlineLoaded = false
		a.sideSel = 0
		a.sideScroll = 0
	}
	if !force && same && (a.outlineLoading || a.outlineLoaded) {
		return
	}
	clients := a.clientsForTab(t)
	if len(clients) == 0 {
		a.outlineSeq++
		a.outlineNodes = nil
		a.outlineLoading = a.anyLSPStarting(t.Lang)
		a.outlineLoaded = !a.outlineLoading
		a.outlineErr = ""
		if !a.outlineLoading {
			switch {
			case !a.cfg.LSPEnabledOn():
				a.outlineErr = "Language support is disabled (lspEnabled = false)"
			case len(a.cfg.ServersForLanguage(t.Lang)) == 0:
				a.outlineErr = fmt.Sprintf("No language server for %s — open Language Tools", t.Lang)
			default:
				a.outlineErr = fmt.Sprintf("Language server for %s is not ready", t.Lang)
			}
		}
		if a.outlinePalettePending {
			a.outlinePalettePending = false
			a.openOutlinePaletteFromCache(t)
		}
		return
	}
	a.outlineSeq++
	seq := a.outlineSeq
	a.outlineLoading = true
	a.outlineLoaded = false
	a.outlineErr = ""
	timeout := a.outlineTimeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	grace := a.lspProviderGracePeriod()
	go func(t *Tab, clients []*lsp.Client, path string, seq int) {
		results := queryLSPClients(clients, timeout, grace, func(ctx context.Context, cl *lsp.Client) ([]lsp.DocumentSymbol, error) {
			return cl.DocumentSymbols(ctx, path)
		})
		groups := make([][]lsp.DocumentSymbol, 0, len(results))
		var lastErr error
		for _, r := range results {
			if r.Dropped {
				continue
			}
			if r.Err != nil {
				lastErr = r.Err
				continue
			}
			groups = append(groups, r.Val)
		}
		merged := mergeOutlineResults(groups)
		errText := ""
		if len(merged) == 0 && lastErr != nil {
			errText = "Outline unavailable: " + lastErr.Error()
		}
		a.Post(func() {
			if a.outlineSeq != seq {
				return
			}
			if a.outlineTab != t || a.outlinePath != path {
				return
			}
			a.outlineNodes = merged
			a.outlineLoading = false
			a.outlineLoaded = true
			a.outlineErr = errText
			if a.outlinePalettePending {
				a.outlinePalettePending = false
				a.openOutlinePaletteFromCache(t)
			}
		})
	}(t, clients, path, seq)
}

// refreshOutlineIfVisible refreshes the Outline when its sidebar is showing.
func (a *App) refreshOutlineIfVisible() {
	if !a.sidebarVisible || a.sidebarView != sidebarOutline {
		return
	}
	a.requestOutline(a.ActiveTab(), true)
}

// scheduleOutlineRefresh debounces an outline refresh after document edits.
func (a *App) scheduleOutlineRefresh() {
	if !a.sidebarVisible || a.sidebarView != sidebarOutline {
		return
	}
	t := a.ActiveTab()
	if t == nil || t.Buf == nil || t.Term != nil || t.Buf.Doc.Path == "" {
		return
	}
	a.outlineRefreshSeq++
	seq := a.outlineRefreshSeq
	delay := a.outlineRefreshDelay
	if delay <= 0 {
		delay = 300 * time.Millisecond
	}
	time.AfterFunc(delay, func() {
		a.Post(func() {
			if a.outlineRefreshSeq != seq || !a.sidebarVisible || a.sidebarView != sidebarOutline {
				return
			}
			if a.ActiveTab() == t {
				a.requestOutline(t, true)
			}
		})
	})
}

// outlineKindGlyph maps an LSP SymbolKind to a glyph and theme color.
func outlineKindGlyph(kind int) (string, string) {
	switch kind {
	case 2, 3, 4:
		return "\uf07b", "blue" // module / namespace / package
	case 5, 23:
		return "\uf0e8", "yellow" // class / struct
	case 6, 9:
		return "\uf121", "purple" // method / constructor
	case 10, 22:
		return "\uf0ca", "green" // enum / enum member
	case 11:
		return "\uf0e8", "blue" // interface
	case 12:
		return "\uf121", "purple" // function
	case 7, 8:
		return "\uf022", "cyan" // property / field
	case 13, 14:
		return "\uf0c1", "cyan" // variable / constant
	case 15:
		return "\uf1a0", "green"
	case 16, 17:
		return "\uf1a0", "orange"
	case 18, 19, 20, 21:
		return "\uf07b", "cyan"
	case 24:
		return "\uf0e7", "yellow"
	case 25:
		return "\uf0c3", "blue"
	case 26:
		return "\uf1c1", "mauve"
	default:
		return "\uf03a", "blue"
	}
}

// drawOutlinePane paints the Outline sidebar view.
func (a *App) drawOutlinePane(c *ui.Canvas, r Rect) {
	th := a.th
	bg := th.SidebarBg.GetBackground()
	if r.H < 1 {
		return
	}
	t := a.ActiveTab()
	if t == nil || t.Buf == nil || t.Term != nil || t.Diff != nil || t.Buf.Doc.Path == "" {
		a.drawSidebarHint(c, r, r.Y+1, "No active file.")
		a.drawSidebarHint(c, r, r.Y+3, "Open a source file to see its outline.")
		return
	}
	path := filepath.Clean(t.Buf.Doc.Path)
	if a.outlineTab != t || a.outlinePath != path {
		a.drawSidebarHint(c, r, r.Y+1, "Outline not loaded.")
		a.drawSidebarHint(c, r, r.Y+3, "Press r to refresh.")
		return
	}
	if a.outlineLoading && len(a.outlineNodes) == 0 {
		a.drawSidebarHint(c, r, r.Y+1, "Loading symbols…")
		return
	}
	if len(a.outlineNodes) == 0 {
		if a.outlineErr != "" {
			a.drawSidebarHint(c, r, r.Y+1, a.outlineErr)
		} else {
			a.drawSidebarHint(c, r, r.Y+1, "No symbols found.")
			a.drawSidebarHint(c, r, r.Y+3, "Press r to refresh.")
		}
		return
	}
	rows := a.outlineVisibleRows()
	all := len(a.allOutlineRows())
	header := fmt.Sprintf("%d symbols · %s", all, t.Lang)
	if a.outlineLoading {
		header += " · refreshing…"
	}
	if a.outlineErr != "" {
		header = a.outlineErr
	}
	c.Put(r.X+2, r.Y, r.W-3, ui.Fit(header, r.W-3), th.SidebarMuted.Background(bg))
	rowsTop := r.Y + 1
	visible := r.H - 2
	if visible < 1 {
		visible = 1
	}
	a.clampSideSel(visible)
	a.geom.sideRowRects = a.geom.sideRowRects[:0]
	for i := 0; i < visible; i++ {
		idx := a.sideScroll + i
		if idx >= len(rows) {
			break
		}
		y := rowsTop + i
		row := rows[idx]
		rect := Rect{X: r.X, Y: y, W: r.W, H: 1}
		a.geom.sideRowRects = append(a.geom.sideRowRects, rect)
		selected := idx == a.sideSel && a.focus == focusExplorer
		rowBg := bg
		textSt := th.SidebarText.Background(bg)
		muted := th.SidebarMuted.Background(bg)
		if idx == a.sideSel {
			c.Fill(r.X, y, r.W, 1, th.SidebarSelected)
			rowBg = th.SidebarSelected.GetBackground()
			textSt = th.SidebarSelected.Background(rowBg)
			muted = th.SidebarSelectedMute
			if selected {
				c.Set(r.X, y, glyphTabAccent, th.TabAccent.Background(rowBg))
			}
		}
		depth := row.Depth
		if depth > 6 {
			depth = 6
		}
		cx := r.X + 2 + depth*2
		chev := "  "
		if row.HasChildren {
			if row.Collapsed {
				chev = "▸ "
			} else {
				chev = "▾ "
			}
		}
		c.Put(cx, y, 2, chev, muted)
		cx += 2
		glyph, color := outlineKindGlyph(row.Node.Kind)
		c.Set(cx, y, glyph, a.iconStyle(color).Background(rowBg))
		cx += 2
		lineLabel := ":" + itoa(row.Node.Line+1)
		lineW := ui.Width(lineLabel)
		c.PutRight(y, r.X+r.W-2, lineLabel, muted)
		nameW := max(0, r.X+r.W-2-lineW-1-cx)
		name := row.Node.Name
		if nameW > 0 {
			c.Put(cx, y, nameW, ui.Fit(name, nameW), textSt)
		}
	}
	if r.H >= 2 {
		c.PutRight(r.Y+r.H-1, r.X+r.W-2, " Enter jump · r refresh ", th.SidebarMuted.Background(bg))
	}
}

// activateOutlineRow jumps to the symbol at flattened row idx.
func (a *App) activateOutlineRow(idx int) bool {
	rows := a.outlineVisibleRows()
	if idx < 0 || idx >= len(rows) {
		return false
	}
	return a.jumpToOutlineNode(rows[idx].Node)
}

// jumpToOutlineNode moves the caret to the node's selection start and returns
// focus to the editor.
func (a *App) jumpToOutlineNode(n *outlineNode) bool {
	t := a.ActiveTab()
	if t == nil || t.Buf == nil || n == nil {
		return false
	}
	line := clampInt(n.Line, 0, max(0, t.Buf.LineCount()-1))
	col := lsp.RuneCol(t.Buf.Line(line), n.Col)
	col = clampInt(col, 0, t.Buf.RuneLen(line))
	a.forceSourceView(t)
	t.Buf.MoveTo(line, col, false)
	t.freeScroll = false
	a.wrapGoalX = -1
	a.focus = focusEditor
	a.closePalette()
	a.comp = nil
	a.hover = nil
	return true
}

// toggleOutlineRow folds/unfolds a symbol row. Rows without children are left
// untouched.
func (a *App) toggleOutlineRow(idx int) bool {
	rows := a.outlineVisibleRows()
	if idx < 0 || idx >= len(rows) || !rows[idx].HasChildren {
		return false
	}
	if a.outlineCollapsed == nil {
		a.outlineCollapsed = map[string]bool{}
	}
	key := rows[idx].Key
	if a.outlineCollapsed[key] {
		delete(a.outlineCollapsed, key)
	} else {
		a.outlineCollapsed[key] = true
	}
	return true
}

// collapseOutlineAll collapses every parent (Sidebar title action).
func (a *App) collapseOutlineAll() {
	if a.outlineCollapsed == nil {
		a.outlineCollapsed = map[string]bool{}
	}
	var walk func(nodes []*outlineNode, prefix string)
	walk = func(nodes []*outlineNode, prefix string) {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			full := prefix + "/" + n.Key
			if len(n.Children) > 0 {
				a.outlineCollapsed[full] = true
				walk(n.Children, full)
			}
		}
	}
	walk(a.outlineNodes, "")
	a.sideSel = 0
	a.sideScroll = 0
}

// expandOutlineAll clears all fold state.
func (a *App) expandOutlineAll() {
	a.outlineCollapsed = map[string]bool{}
}

// handleOutlineSideKey routes keys while the Outline sidebar is focused.
func (a *App) handleOutlineSideKey(ev *tcell.EventKey) bool {
	switch ev.Key() {
	case tcell.KeyEscape:
		a.focus = focusEditor
		return true
	case tcell.KeyUp:
		a.sideSel = max(0, a.sideSel-1)
		return true
	case tcell.KeyDown:
		a.sideSel = min(max(0, a.sideCount()-1), a.sideSel+1)
		return true
	case tcell.KeyPgUp:
		a.sideSel = max(0, a.sideSel-8)
		return true
	case tcell.KeyPgDn:
		a.sideSel = min(max(0, a.sideCount()-1), a.sideSel+8)
		return true
	case tcell.KeyLeft:
		rows := a.outlineVisibleRows()
		if a.sideSel >= 0 && a.sideSel < len(rows) && rows[a.sideSel].HasChildren && !rows[a.sideSel].Collapsed {
			a.toggleOutlineRow(a.sideSel)
		}
		return true
	case tcell.KeyRight:
		rows := a.outlineVisibleRows()
		if a.sideSel >= 0 && a.sideSel < len(rows) && rows[a.sideSel].HasChildren && rows[a.sideSel].Collapsed {
			a.toggleOutlineRow(a.sideSel)
		}
		return true
	case tcell.KeyEnter:
		a.activateOutlineRow(a.sideSel)
		return true
	case tcell.KeyRune:
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return false
		}
		switch ev.Str() {
		case "k":
			a.sideSel = max(0, a.sideSel-1)
		case "j":
			a.sideSel = min(max(0, a.sideCount()-1), a.sideSel+1)
		case "r":
			a.requestOutline(a.ActiveTab(), true)
			a.toast("Outline refreshed", toastInfo)
		case "o", " ":
			a.activateOutlineRow(a.sideSel)
		case "g", "/":
			a.openOutlinePalette()
		case "l", "L":
			a.toggleOutlineRow(a.sideSel)
		default:
			return false
		}
		return true
	}
	return false
}

// openOutlinePalette opens the Go to Symbol palette. When the outline for the
// active document is not cached yet it requests it and opens the palette as
// soon as the response arrives.
func (a *App) openOutlinePalette() {
	t := a.ActiveTab()
	if t == nil || t.Buf == nil || t.Term != nil || t.Diff != nil || t.Buf.Doc.Path == "" {
		a.openPalette("Outline", "outline", []PaletteItem{{
			Label: "No active file", Detail: "open a file to see its outline", Icon: "\uf121", IconColor: "blue",
		}})
		return
	}
	path := filepath.Clean(t.Buf.Doc.Path)
	if a.outlineTab == t && a.outlinePath == path && a.outlineLoaded && !a.outlineLoading {
		a.openOutlinePaletteFromCache(t)
		return
	}
	a.outlinePalettePending = true
	a.requestOutline(t, true)
	if !a.outlineLoading && a.outlinePalettePending {
		a.outlinePalettePending = false
		a.openOutlinePaletteFromCache(t)
	}
}

// openOutlinePaletteFromCache builds the symbol palette from the cached tree.
func (a *App) openOutlinePaletteFromCache(t *Tab) {
	rows := a.allOutlineRows()
	var items []PaletteItem
	for _, row := range rows {
		row := row
		if row.Node == nil {
			continue
		}
		node := row.Node
		glyph, color := outlineKindGlyph(node.Kind)
		indent := strings.Repeat("  ", min(row.Depth, 6))
		detail := "Ln " + itoa(node.Line+1)
		if node.Detail != "" {
			detail = node.Detail + " · " + detail
		}
		items = append(items, PaletteItem{
			Label:     indent + node.Name,
			Detail:    detail,
			Icon:      glyph,
			IconColor: color,
			Run: func() {
				a.jumpToOutlineNode(node)
			},
		})
	}
	if len(items) == 0 {
		detail := tabName(t) + " — no document symbols returned"
		if a.outlineErr != "" {
			detail = a.outlineErr
		}
		items = []PaletteItem{{
			Label: "No symbols available", Detail: detail, Icon: "\uf121", IconColor: "blue",
		}}
	}
	a.openPalette("Outline — "+tabName(t), "outline", items)
}
