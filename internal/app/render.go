package app

import (
	"os"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/fileicons"
	"github.com/one-editor-new/one-editor-new/internal/theme"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// Render paints a complete frame into c.
func (a *App) Render(c *ui.Canvas) {
	th := a.th
	c.Fill(0, 0, c.W, c.H, th.Default)
	if len(a.tabs) == 0 {
		a.geom.tabY = 0
		a.geom.bodyY, a.geom.bodyH = 0, c.H
		a.geom.groupRects = a.geom.groupRects[:0]
		a.geom.dividerRects = a.geom.dividerRects[:0]
		a.geom.activityRect = Rect{}
		a.geom.activityRects = a.geom.activityRects[:0]
		a.geom.auxRect = Rect{}
		a.geom.sideRowRects = a.geom.sideRowRects[:0]
		a.geom.statusIndentRect = Rect{}
		a.geom.sidebar = Rect{}
		a.geom.panelRect = Rect{}
		a.drawDashboard(c)
		a.drawPalette(c)
		a.drawInput(c)
		a.drawWhichKey(c)
		a.drawApproval(c)
		a.drawToast(c)
		return
	}
	a.ensureGroup()
	a.syncGroup()
	y := 0
	if a.menuVisible {
		a.drawMenuBar(c, 0)
		y = 1
	}
	bodyY := y + 1
	bodyH := max(0, c.H-bodyY-1)
	a.geom.activityRect = Rect{}
	a.geom.activityRects = a.geom.activityRects[:0]
	a.geom.auxRect = Rect{}
	a.geom.sideRowRects = a.geom.sideRowRects[:0]
	contentX := 0
	if c.W >= 40 && bodyH >= 3 {
		// Activity bar runs down the left edge of the body, below the tab row.
		a.drawActivityBar(c, Rect{X: 0, Y: bodyY, W: activityBarWidth, H: bodyH})
		contentX = activityBarWidth
	}
	availRight := c.W
	var aux Rect
	if a.auxVisible && c.W >= 80 && bodyH >= 3 {
		aw := clampInt(a.auxWidth, 22, c.W/3)
		aux = Rect{X: c.W - aw, Y: bodyY, W: aw, H: bodyH}
		availRight = c.W - aw
	}
	editorX, editorW := contentX, availRight-contentX
	if a.sidebarVisible && availRight-contentX >= 46 && bodyH >= 3 {
		sw := min(a.sidebarWidth, (availRight-contentX)/2)
		a.drawSidebar(c, Rect{X: contentX, Y: bodyY, W: sw, H: bodyH})
		editorX = contentX + sw
		editorW = availRight - editorX
	} else {
		a.geom.sidebar = Rect{}
		a.geom.treeRowRects = a.geom.treeRowRects[:0]
		a.geom.sideRowRects = a.geom.sideRowRects[:0]
	}
	editorH := bodyH
	if a.panelVisible && bodyH >= 8 {
		ph := min(8, max(4, bodyH/3))
		editorH = bodyH - ph
		a.drawBottomPanel(c, Rect{X: editorX, Y: bodyY + editorH, W: editorW, H: ph})
	} else {
		a.geom.panelRect = Rect{}
	}
	if aux.W > 0 {
		a.drawAuxSidebar(c, aux)
	} else {
		a.geom.auxRect = Rect{}
	}
	a.geom.bodyY, a.geom.bodyH = bodyY, editorH
	area := Rect{X: editorX, Y: bodyY, W: editorW, H: editorH}
	a.layoutGroups(area)
	if len(a.groups) <= 1 {
		// Single group: the tab strip sits on the top row and the editor fills
		// the remaining body, exactly as before splits existed.
		a.geom.tabY = y
		g := a.groups[0]
		a.drawBufferlineIn(c, g, true, 0, y, c.W)
		g.X, g.Y, g.W, g.H = editorX, bodyY, editorW, editorH
		a.drawEditor(c, a.ActiveTab(), area, true)
	} else {
		prevG, prevTabs, prevActive := a.activeGroup, a.tabs, a.active
		order := make([]int, 0, len(a.groups))
		for i := range a.groups {
			if i != prevG {
				order = append(order, i)
			}
		}
		order = append(order, prevG)
		for _, gi := range order {
			g := a.groups[gi]
			focused := gi == prevG
			a.activeGroup = gi
			a.tabs = g.Tabs
			a.active = g.Active
			a.drawGroup(c, g, focused)
		}
		a.activeGroup, a.tabs, a.active = prevG, prevTabs, prevActive
		a.syncGroup()
		a.drawDividers(c)
		if a.cfg.HighlightActiveSplit() && prevG >= 0 && prevG < len(a.groups) {
			a.drawActiveGroupBorder(c, a.groups[prevG])
		}
	}
	a.drawStatusline(c)
	a.drawCompletion(c)
	a.drawHover(c)
	a.drawWhichKey(c)
	a.drawPalette(c)
	a.drawFindBar(c)
	a.drawInput(c)
	a.drawApproval(c)
	a.drawContextMenu(c)
	a.drawToast(c)
}

// drawGroup paints one editor group in a split layout: its own tab strip on
// the first row and the editor below it.
func (a *App) drawGroup(c *ui.Canvas, g *Group, focused bool) {
	if g.W <= 0 || g.H <= 0 {
		return
	}
	a.drawBufferlineIn(c, g, focused, g.X, g.Y, g.W)
	if g.H > 1 {
		a.drawEditor(c, a.ActiveTab(), Rect{X: g.X, Y: g.Y + 1, W: g.W, H: g.H - 1}, focused)
	}
}

// drawDividers paints the one-cell separators between split groups.
func (a *App) drawDividers(c *ui.Canvas) {
	th := a.th
	for _, d := range a.dividers {
		r := d.rect
		if r.W <= 0 && r.H <= 0 {
			continue
		}
		if d.dir == splitRight {
			for y := r.Y; y < r.Y+r.H; y++ {
				if y >= 0 && y < c.H && r.X >= 0 && r.X < c.W {
					c.Set(r.X, y, "│", th.TabSeparator)
				}
			}
			continue
		}
		for x := r.X; x < r.X+r.W; x++ {
			if x >= 0 && x < c.W && r.Y >= 0 && r.Y < c.H {
				c.Set(x, r.Y, "─", th.TabSeparator)
			}
		}
	}
}

// drawActiveGroupBorder outlines the focused group with heavy vertical box
// characters on its left and right edges (T2-04, toggleable via
// highlightActiveSplit). Horizontal edges are omitted so tab strips stay
// readable.
func (a *App) drawActiveGroupBorder(c *ui.Canvas, g *Group) {
	if g.W < 2 || g.H < 2 {
		return
	}
	st := a.th.TabSeparator.Bold(true)
	y0, y1 := g.Y, g.Y+g.H-1
	for y := y0; y <= y1; y++ {
		if y < 0 || y >= c.H {
			continue
		}
		for _, x := range [2]int{g.X, g.X + g.W - 1} {
			if x >= 0 && x < c.W {
				c.Set(x, y, "┃", st)
			}
		}
	}
}

// lineMatchesFor returns the find-bar matches on lineIdx and the current
// match range, when the find bar is open with results.
func (a *App) lineMatchesFor(lineIdx int) (all []editor.Match, cur editor.Match, hasCur bool) {
	bar := a.findBar
	if bar == nil || len(bar.Matches) == 0 {
		return nil, editor.Match{}, false
	}
	for i, m := range bar.Matches {
		if m.Line != lineIdx {
			continue
		}
		all = append(all, m)
		if i == bar.Index {
			cur, hasCur = m, true
		}
	}
	return all, cur, hasCur
}

func indentWidth(line string, tabW int) int {
	w := 0
	for _, r := range line {
		switch r {
		case ' ':
			w++
		case '\t':
			w += tabW - w%tabW
		default:
			return w
		}
	}
	return w
}

func diagSign(sev int, th *theme.Theme) (string, tcell.Style) {
	switch sev {
	case 1:
		return glyphDiagError, th.DiagError
	case 2:
		return glyphDiagWarn, th.DiagWarn
	case 3:
		return glyphDiagInfo, th.DiagInfo
	default:
		return glyphDiagInfo, th.DiagHint
	}
}

// drawMenuBar paints the one-row menu strip. Full menus arrive with the
// appearance milestone; the strip itself is toggled with Alt+Shift+M.
func (a *App) drawMenuBar(c *ui.Canvas, y int) {
	th := a.th
	c.Fill(0, y, c.W, 1, th.StatusBar)
	x := 1
	for _, item := range []string{"File", "Edit", "Selection", "View", "Go", "Run", "Terminal", "Help"} {
		x = c.Put(x, y, ui.Width(item)+2, " "+item+" ", th.StatusInfo)
	}
	c.PutRight(y, c.W-2, a.workspaceName()+" ", th.StatusInfo)
}

// drawBottomPanel paints the docked bottom panel (Problems / Output /
// Terminal placeholders). Panel content arrives with the terminal and output
// milestones.
func (a *App) drawBottomPanel(c *ui.Canvas, r Rect) {
	th := a.th
	a.geom.panelRect = r
	c.Fill(r.X, r.Y, r.W, r.H, th.Default.Background(th.Mantle))
	for dx := 0; dx < r.W; dx++ {
		c.Set(r.X+dx, r.Y, "─", th.TabSeparator.Background(th.Mantle))
	}
	tabs := []string{"Problems", "Output", "Terminal"}
	x := r.X + 2
	for i, tab := range tabs {
		st := th.TabInactive
		if i == a.panelTab {
			st = th.TabActive
		}
		label := " " + tab + " "
		x = c.Put(x, r.Y, ui.Width(label), label, st)
	}
	msg := "No problems detected."
	switch a.panelTab {
	case 1:
		msg = "Output channels: open Plugins: Show Output from the command palette."
	case 2:
		msg = "Terminal sessions arrive with the terminal milestone (P4)."
	}
	if r.H > 1 {
		c.Put(r.X+2, r.Y+1, r.W-4, ui.Fit(msg, r.W-4), th.SidebarMuted.Background(th.Mantle))
	}
	c.PutRight(r.Y, r.X+r.W-2, " Ctrl+K B ", th.SidebarMuted)
}

// drawBufferlineIn paints the tab strip of group g inside [x, y, w). It
// records the tab hit rectangles on the group and, for the focused group,
// on the shared geometry for mouse handling.
func (a *App) drawBufferlineIn(c *ui.Canvas, g *Group, focused bool, x, y, w int) {
	th := a.th
	if w <= 0 {
		return
	}
	g.tabRects = g.tabRects[:0]
	style := a.cfg.TabBarStyle
	hidden := style == "hidden" || (style == "auto-hide" && !a.tabBarHover)
	if hidden {
		// Hidden / collapsed tab bar: a single divider row. Tabs still exist
		// and every keyboard and palette tab action keeps working; there are
		// no tab mouse targets while hidden.
		c.Fill(x, y, w, 1, th.TabBar)
		for dx := 0; dx < w; dx++ {
			c.Set(x+dx, y, "─", th.TabSeparator)
		}
		if focused {
			a.geom.tabRects = a.geom.tabRects[:0]
			a.geom.tabY = y
		}
		return
	}
	c.Fill(x, y, w, 1, th.TabBar)
	if focused {
		a.geom.tabRects = a.geom.tabRects[:0]
		a.geom.tabY = y
	}
	rightLimit := x + w - 1

	// Right-side breadcrumb pill.
	if focused {
		if t := a.ActiveTab(); t != nil {
			dir := a.relDir(t)
			if dir != "" {
				pill := " " + dir + " "
				maxPill := max(6, w/3)
				if ui.Width(pill) > maxPill {
					pill = " " + ui.Fit(dir, maxPill-2) + " "
				}
				pw := ui.Width(pill)
				if pw < w-12 {
					c.Put(x+w-1-pw, y, pw, pill, th.TabPill)
					rightLimit = x + w - 1 - pw - 1
				}
			}
		}
	}

	cx0 := x
	for i, tab := range g.Tabs {
		active := i == g.Active
		base := tabName(tab)
		dirty := tab.Buf.Doc.Dirty
		base = strings.TrimSuffix(base, "*")
		glyph, color := a.fileIcon(tab.Buf.Doc.Path)
		if tab.Buf.Doc.Path == "" {
			glyph, color = fileicons.File.Glyph, fileicons.File.Color
		}
		segW := 1 + 1 + ui.Width(glyph) + 1 + ui.Width(base) + 1
		if tab.Pinned {
			segW += 2
		}
		if dirty {
			segW += 2
		}
		closeW := 0
		if active {
			closeW = 2
		}
		total := segW + closeW
		if active {
			total++ // accent cell
		}
		if cx0+total > rightLimit {
			break
		}
		startX := cx0
		segX := cx0
		if active {
			c.Set(cx0, y, glyphTabAccent, th.TabAccent)
			segX = cx0 + 1
		}
		fill := th.TabInactive
		textStyle := th.TabInactive
		dotStyle := th.TabDirtyIdle
		closeStyle := th.TabCloseIdle
		if active {
			fill = th.TabActive
			textStyle = th.TabActive
			dotStyle = th.TabDirty
			closeStyle = th.TabClose
		}
		if focused && active {
			// The focused group's active tab keeps the bright accent.
			fill = th.TabActive
		}
		c.Fill(segX, y, segW+closeW, 1, fill)
		bg := fill.GetBackground()
		cx := segX + 1
		cx += drawStyledGlyph(c, cx, y, glyph, a.iconStyle(color).Background(bg).Bold(active)) + 1
		cx = c.Put(cx, y, ui.Width(base), base, textStyle)
		if tab.Pinned {
			cx++
			c.Set(cx, y, "\uf08d", th.TabInactive)
			cx++
		}
		if dirty {
			cx++
			c.Set(cx, y, glyphDirty, dotStyle)
			cx++
		}
		if active {
			cx++
			c.Set(cx, y, glyphClose, closeStyle)
		}
		r := Rect{X: startX, Y: y, W: total, H: 1}
		g.tabRects = append(g.tabRects, r)
		cx0 += total
	}
	if focused {
		a.geom.tabRects = append(a.geom.tabRects, g.tabRects...)
	}
}

// drawBufferline paints the top-level tab strip for the single-group layout.
func (a *App) drawBufferline(c *ui.Canvas) {
	if len(a.groups) == 0 {
		return
	}
	a.drawBufferlineIn(c, a.groups[a.activeGroup], true, 0, a.geom.tabY, c.W)
}

// modeBadge returns the labelled block shown at the left of the status line.
func (a *App) modeBadge() (string, tcell.Style) {
	th := a.th
	switch {
	case a.palette != nil || a.input != nil:
		return " COMMAND ", th.ModeCommand
	case a.focus == focusExplorer:
		return a.sidebarModeLabel(), th.ModeExplorer
	case a.focus == focusPanel:
		return " PANEL ", th.ModeCommand
	case a.ActiveTab() != nil && a.ActiveTab().Buf.HasSelection():
		return " VISUAL ", th.ModeVisual
	default:
		return " INSERT ", th.ModeInsert
	}
}

// drawStatusline paints the pill status line on the last row.
func (a *App) drawStatusline(c *ui.Canvas) {
	th := a.th
	a.geom.statusIndentRect = Rect{}
	y := c.H - 1
	c.Fill(0, y, c.W, 1, th.StatusBar)
	x := 0
	mode, modeStyle := a.modeBadge()
	x = c.Put(x, y, ui.Width(mode), mode, modeStyle)
	x++

	if a.branch != "" {
		label := " " + glyphBranch + " " + a.branch + " "
		if x+ui.Width(label) < c.W-30 {
			x = c.Put(x, y, ui.Width(label), label, th.StatusBranch)
			x++
		}
	}

	t := a.ActiveTab()
	if t != nil && x < c.W-20 {
		glyph, color := a.fileIcon(t.Buf.Doc.Path)
		if t.Buf.Doc.Path == "" {
			glyph, color = fileicons.File.Glyph, fileicons.File.Color
		}
		c.Set(x, y, glyph, a.iconStyle(color).Background(th.Mantle))
		x += ui.Width(glyph) + 1
		name := a.tabRel(t)
		if t.Buf.Doc.Dirty {
			name += " ●"
		}
		x = c.Put(x, y, max(0, c.W-x-36), name, th.StatusFile)
	}

	// Right metadata cluster, laid out from the right edge.
	rx := c.W - 1
	place := func(text string, st tcell.Style) {
		w := ui.Width(text)
		if rx-w < x+1 {
			return
		}
		c.Put(rx-w, y, w, text, st)
		rx -= w
	}
	if t != nil {
		ft := " " + t.Lang + " "
		place(ft, th.StatusFiletype)
		rx--
		// Indentation status item (toggleable from settings in ttt; here it
		// shows the resolved .editorconfig/detected value).
		indent := " Spaces: " + itoa(t.Buf.TabSize) + " "
		if t.Buf.UseTabs {
			indent = " Tabs: " + itoa(t.Buf.TabSize) + " "
		}
		if iw := ui.Width(indent); rx-iw >= x+1 {
			c.Put(rx-iw, y, iw, indent, th.StatusInfo)
			a.geom.statusIndentRect = Rect{X: rx - iw, Y: y, W: iw, H: 1}
			rx -= iw
		}
		rx--
		place(" "+itoa(a.scrollPercent(t))+"% ", th.StatusInfo)
		rx--
		cur := t.Buf.Cursor
		place("Ln "+itoa(cur.Line+1)+", Col "+itoa(cur.Col+1), th.StatusInfo)
		if n := t.Buf.CursorCount(); n > 1 {
			rx--
			place(" "+itoa(n)+" cursors ", th.StatusDiagWarn)
		}
		if t.ReadOnly {
			rx--
			place(" READ ONLY ", th.StatusDiagWarn)
		}
		if t.diskChanged {
			rx--
			place(" ↻ Reload ", th.StatusDiagWarn)
		}
		errs, warns := a.diagCounts(t)
		if warns > 0 {
			rx--
			place(glyphDiagWarn+" "+itoa(warns)+" ", th.StatusDiagWarn)
		}
		if errs > 0 {
			rx--
			place(glyphDiagError+" "+itoa(errs)+" ", th.StatusDiagError)
		}
	}
}

// --- dashboard ---

var logoLines = []string{
	" ██████╗ ███╗   ██╗███████╗",
	"██╔═══██╗████╗  ██║██╔════╝",
	"██║   ██║██╔██╗ ██║█████╗  ",
	"██║   ██║██║╚██╗██║██╔══╝  ",
	"╚██████╔╝██║ ╚████║███████╗",
	" ╚═════╝ ╚═╝  ╚═══╝╚══════╝",
}

type dashItem struct {
	label string
	key   string
	glyph string
	color string
	run   func()
}

func (a *App) dashItems() []dashItem {
	items := []dashItem{
		{"Find File", "Ctrl+P", "\uf002", "blue", a.openFilePalette},
		{"New File", "Ctrl+N", "\uf15b", "green", func() { a.NewScratch() }},
		{"Command Palette", "Ctrl+K c", "\uf120", "mauve", a.openCommandPalette},
		{"Toggle Explorer", "Ctrl+B", fileicons.DirOpen.Glyph, "blue", a.toggleSidebar},
		{"Keymaps", "Ctrl+K ?", "\uf11c", "yellow", a.openKeymapPalette},
		{"Quit", "Ctrl+Q", "\uf011", "red", func() { a.requestQuit() }},
	}
	return items
}

func (a *App) drawDashboard(c *ui.Canvas) {
	th := a.th
	c.Fill(0, 0, c.W, c.H, th.Default)
	logoW := 0
	for _, l := range logoLines {
		logoW = max(logoW, ui.Width(l))
	}
	lx := max(0, (c.W-logoW)/2)
	ly := max(1, c.H/6)
	for i, l := range logoLines {
		st := th.Logo[min(i, len(th.Logo)-1)]
		c.Put(lx, ly+i, logoW, l, st)
	}
	sub := "one-editor-new  ·  lightweight lazy-style editor"
	if ui.Width(sub) <= c.W {
		c.Put((c.W-ui.Width(sub))/2, ly+len(logoLines)+1, ui.Width(sub), sub, th.DashSubtitle)
	}

	items := a.dashItems()
	if a.dashSel < 0 {
		a.dashSel = 0
	}
	if a.dashSel >= len(items) {
		a.dashSel = len(items) - 1
	}
	menuW := min(46, c.W-3)
	mx := (c.W - menuW) / 2
	if mx < 0 {
		mx = 0
	}
	my := ly + len(logoLines) + 3
	a.geom.dashItemRects = a.geom.dashItemRects[:0]
	for i, it := range items {
		y := my + i
		if y >= c.H-2 {
			break
		}
		r := Rect{X: mx, Y: y, W: menuW, H: 1}
		a.geom.dashItemRects = append(a.geom.dashItemRects, r)
		selected := i == a.dashSel
		base := th.DashItem
		key := th.DashKey
		if selected {
			c.Fill(mx, y, menuW, 1, th.DashSelected)
			base = th.DashSelected
			key = th.DashKeySel
		}
		bg := base.GetBackground()
		cx := mx + 2
		cx += drawStyledGlyph(c, cx, y, it.glyph, a.iconStyle(it.color).Background(bg).Bold(selected)) + 2
		c.Put(cx, y, menuW-4-(cx-mx), it.label, base)
		if ui.Width(it.key)+3 < menuW-(cx-mx)+ui.Width(it.label) {
			c.PutRight(y, mx+menuW-2, it.key, key)
		}
	}

	// Footer.
	fy := c.H - 1
	left := "  one-editor-new " + Version
	c.Put(0, fy, c.W, left, th.DashFooter)
	ws := shortPath(a.root)
	if a.branch != "" {
		ws += "  " + glyphBranch + " " + a.branch
	}
	c.PutRight(fy, c.W-1, ws+"  ", th.DashFooter)
}

// shortPath replaces the user's home prefix with ~.
func shortPath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}
