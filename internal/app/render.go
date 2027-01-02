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
	// Keep the recorded screen size in sync even when Render is called
	// directly (tests, first frame) so pointer hit-testing uses the frame's
	// geometry.
	a.w, a.h = c.W, c.H
	a.resetPreviewGraphics()
	c.Fill(0, 0, c.W, c.H, th.Default)
	if len(a.tabs) == 0 {
		a.geom.tabY = 0
		a.geom.tabH = 0
		a.geom.tabMoreRect = Rect{}
		a.geom.bodyY, a.geom.bodyH = 0, c.H
		a.geom.groupRects = a.geom.groupRects[:0]
		a.geom.dividerRects = a.geom.dividerRects[:0]
		a.geom.activityRect = Rect{}
		a.geom.activityRects = a.geom.activityRects[:0]
		a.geom.auxRect = Rect{}
		a.geom.sideRowRects = a.geom.sideRowRects[:0]
		a.geom.langToolsTabRects = a.geom.langToolsTabRects[:0]
		a.geom.appsAddRect = Rect{}
		a.geom.appsSearchRect = Rect{}
		a.geom.statusIndentRect = Rect{}
		a.geom.statusLangRect = Rect{}
		a.geom.statusEOLRect = Rect{}
		a.geom.statusLSPRect = Rect{}
		a.geom.previewRect = Rect{}
		a.geom.previewTextX, a.geom.previewTextW = 0, 0
		a.geom.previewScrollRect = Rect{}
		a.geom.sidebar = Rect{}
		a.geom.panelRect = Rect{}
		a.geom.panelTabRects = a.geom.panelTabRects[:0]
		a.geom.panelRowRects = a.geom.panelRowRects[:0]
		a.geom.panelOutputRows = 0
		a.geom.menuBarRects = a.geom.menuBarRects[:0]
		a.geom.fullBodyH = 0
		a.geom.termTabRects = a.geom.termTabRects[:0]
		a.geom.termScrollRect = Rect{}
		a.geom.inlayHints = a.geom.inlayHints[:0]
		a.drawDashboard(c)
		a.drawPalette(c)
		a.drawInput(c)
		a.drawWhichKey(c)
		a.drawApproval(c)
		a.drawContextMenu(c)
		a.drawForm(c)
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
	tabH := a.tabBarHeight()
	a.geom.tabH = tabH
	a.geom.tabMoreRect = Rect{}
	bodyY := y + tabH
	bodyH := max(0, c.H-bodyY-1)
	a.geom.activityRect = Rect{}
	a.geom.activityRects = a.geom.activityRects[:0]
	a.geom.auxRect = Rect{}
	a.geom.sideRowRects = a.geom.sideRowRects[:0]
	a.geom.langToolsTabRects = a.geom.langToolsTabRects[:0]
	a.geom.panelTabRects = a.geom.panelTabRects[:0]
	a.geom.panelRowRects = a.geom.panelRowRects[:0]
	if !a.menuVisible {
		a.geom.menuBarRects = a.geom.menuBarRects[:0]
	}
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
		a.geom.langToolsTabRects = a.geom.langToolsTabRects[:0]
		a.geom.appsAddRect = Rect{}
		a.geom.appsSearchRect = Rect{}
	}
	a.geom.fullBodyH = bodyH
	editorH := bodyH
	panelDrawn := false
	if a.panelVisible && bodyH >= 8 {
		if a.panelDock == "right" && editorW >= 44 {
			// Right-docked panel: occupies columns on the right of the editor
			// area (between editor and secondary sidebar). Fullscreen takes
			// the whole editor area.
			pw := a.panelWidthFor(editorW)
			if a.panelFullscreen {
				pw = editorW
			}
			panelRect := Rect{X: editorX + editorW - pw, Y: bodyY, W: pw, H: bodyH}
			editorW -= pw
			editorH = bodyH
			a.drawBottomPanel(c, panelRect)
			panelDrawn = true
		} else {
			ph := a.panelHeightFor(bodyH)
			if a.panelFullscreen {
				ph = bodyH
			}
			editorH = bodyH - ph
			a.drawBottomPanel(c, Rect{X: editorX, Y: bodyY + editorH, W: editorW, H: ph})
			panelDrawn = true
		}
	}
	if !panelDrawn {
		a.geom.panelRect = Rect{}
		a.geom.panelTabRects = a.geom.panelTabRects[:0]
		a.geom.panelRowRects = a.geom.panelRowRects[:0]
		a.geom.panelOutputRows = 0
		a.geom.termTabRects = a.geom.termTabRects[:0]
		a.geom.termScrollRect = Rect{}
		a.geom.inlayHints = a.geom.inlayHints[:0]
		a.geom.termCols, a.geom.termRows = 0, 0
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
		// Single group: the tab strip spans the top rows and the editor fills
		// the remaining body. The strip height follows tabBarStyle (3 rows for
		// extended/expanded auto-hide, 1 divider row for hidden/collapsed).
		a.geom.tabY = y
		g := a.groups[0]
		a.drawBufferlineIn(c, g, true, 0, y, c.W, tabH)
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
	a.drawSignatureHelp(c)
	a.drawLocationPicker(c)
	a.drawHover(c)
	a.drawWhichKey(c)
	a.drawPalette(c)
	a.drawFindBar(c)
	a.drawInput(c)
	a.drawApproval(c)
	a.drawContextMenu(c)
	a.drawForm(c)
	a.drawToast(c)
}

// drawGroup paints one editor group in a split layout: its own tab strip on
// the first row and the editor below it.
func (a *App) drawGroup(c *ui.Canvas, g *Group, focused bool) {
	if g.W <= 0 || g.H <= 0 {
		return
	}
	stripH := a.tabBarHeight()
	if stripH > g.H-1 {
		stripH = max(1, g.H-1)
	}
	a.drawBufferlineIn(c, g, focused, g.X, g.Y, g.W, stripH)
	if g.H > stripH {
		a.drawEditor(c, a.ActiveTab(), Rect{X: g.X, Y: g.Y + stripH, W: g.W, H: g.H - stripH}, focused)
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
	// The border starts below the group's tab strip so it never overwrites the
	// active tab box or the strip's baseline.
	y0, y1 := g.Y+a.tabBarHeight(), g.Y+g.H-1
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

// drawMenuBar paints the one-row menu strip and records click targets for the
// drop-down menus (File, Edit, Selection, View, Go, Run, Terminal, Help).
func (a *App) drawMenuBar(c *ui.Canvas, y int) {
	th := a.th
	c.Fill(0, y, c.W, 1, th.StatusBar)
	a.geom.menuBarRects = a.geom.menuBarRects[:0]
	x := 1
	for i, item := range menuBarTitles {
		label := " " + item + " "
		w := ui.Width(label)
		st := th.StatusInfo
		if a.menu != nil && a.menu.menuIndex == i {
			st = th.TabActive
		}
		x = c.Put(x, y, w, label, st)
		a.geom.menuBarRects = append(a.geom.menuBarRects, Rect{X: x - w, Y: y, W: w, H: 1})
		x++
	}
	c.PutRight(y, c.W-2, a.workspaceName()+" ", th.StatusInfo)
}

// drawBufferlineIn paints the tab strip of group g inside [x, y, w, h). It
// records the tab hit rectangles on the group and, for the focused group, on
// the shared geometry for mouse handling. Hidden/collapsed strips are a single
// divider row; extended strips are three rows (top border with the active tab
// box, tab labels, baseline). The focused extended strip carries a ⋮ More
// button (Split Right / Split Down / Close Split) and a directory pill.
func (a *App) drawBufferlineIn(c *ui.Canvas, g *Group, focused bool, x, y, w, h int) {
	th := a.th
	if w <= 0 {
		return
	}
	g.tabRects = g.tabRects[:0]
	if focused {
		a.geom.tabRects = a.geom.tabRects[:0]
		a.geom.tabY = y
		a.geom.tabH = max(1, h)
		a.geom.tabMoreRect = Rect{}
	}
	style := a.tabBarEffectiveStyle()
	if h < 3 || style == "hidden" || style == "bufferline" {
		// Hidden / collapsed tab bar: a single divider row. Tabs still exist
		// and every keyboard and palette tab action keeps working; there are
		// no tab or More-button mouse targets while hidden.
		c.Fill(x, y, w, max(1, h), th.TabBar)
		for dx := 0; dx < w; dx++ {
			c.Set(x+dx, y, "─", th.TabSeparator)
		}
		return
	}

	top, mid, bot := y, y+1, y+2
	barBg := th.TabBar.GetBackground()
	c.Fill(x, y, w, 3, th.TabBar)
	// Baseline row; active tabs carve their bottom border into it below.
	for dx := 0; dx < w; dx++ {
		c.Set(x+dx, bot, "─", th.TabSeparator.Background(barBg))
	}
	rightLimit := x + w - 1

	// More button on the focused strip's label row.
	moreRect := Rect{}
	if focused && w >= 16 {
		moreW := 3
		moreRect = Rect{X: x + w - 1 - moreW, Y: mid, W: moreW, H: 1}
		c.Put(moreRect.X, mid, moreW, " ⋮ ", th.TabPill)
		rightLimit = moreRect.X - 1
		a.geom.tabMoreRect = moreRect
	}

	// Right-side breadcrumb pill on the label row.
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
				px := rightLimit - pw + 1
				if px > x+8 {
					c.Put(px, mid, pw, pill, th.TabPill)
					rightLimit = px - 2
				}
			}
		}
	}

	type tabSpan struct {
		idx      int
		tab      *Tab
		start    int
		total    int
		active   bool
		pinned   bool
		dirty    bool
		glyph    string
		color    string
		base     string
		contentW int
	}
	spans := make([]tabSpan, 0, len(g.Tabs))
	cx0 := x
	for i, tab := range g.Tabs {
		active := i == g.Active
		base := strings.TrimSuffix(tabName(tab), "*")
		glyph, color := a.fileIcon(tab.Buf.Doc.Path)
		if tab.Buf.Doc.Path == "" {
			glyph, color = fileicons.File.Glyph, fileicons.File.Color
		}
		if tab.Term != nil {
			glyph, color = terminalTabGlyph(tab.Term)
		}
		contentW := ui.Width(glyph) + 1 + ui.Width(base)
		if tab.Pinned {
			contentW += 2
		}
		if tab.Buf.Doc.Dirty {
			contentW += 2
		}
		total := contentW + 2 // leading + trailing gap
		if active {
			total = contentW + 5 // border + accent + content + close(2) + border
		}
		if cx0+total > rightLimit+1 {
			break
		}
		spans = append(spans, tabSpan{
			idx: i, tab: tab, start: cx0, total: total, active: active,
			pinned: tab.Pinned, dirty: tab.Buf.Doc.Dirty, glyph: glyph,
			color: color, base: base, contentW: contentW,
		})
		cx0 += total
	}

	borderStyle := func(bg tcell.Color) tcell.Style {
		return th.TabSeparator.Background(bg).Bold(true)
	}

	for _, sp := range spans {
		sx, total := sp.start, sp.total
		if sp.active {
			fill := th.TabActive
			bg := fill.GetBackground()
			border := borderStyle(bg)
			// Top box border: ╭───╮
			c.Set(sx, top, "╭", border)
			for k := sx + 1; k < sx+total-1; k++ {
				c.Set(k, top, "─", border)
			}
			if total > 1 {
				c.Set(sx+total-1, top, "╮", border)
			}
			// Label row fill and borders.
			c.Fill(sx, mid, total, 1, fill)
			c.Set(sx, mid, "│", border)
			if total > 1 {
				c.Set(sx+total-1, mid, "│", border)
			}
			// Accent cell inside the left border.
			cx := sx + 1
			c.Set(cx, mid, glyphTabAccent, th.TabAccent.Background(bg))
			cx++
			cx += drawStyledGlyph(c, cx, mid, sp.glyph, a.iconStyle(sp.color).Background(bg).Bold(true)) + 1
			cx = c.Put(cx, mid, ui.Width(sp.base), sp.base, fill)
			if sp.pinned {
				cx++
				c.Set(cx, mid, "\uf08d", th.TabInactive.Background(bg))
				cx++
			}
			if sp.dirty {
				cx++
				c.Set(cx, mid, glyphDirty, th.TabDirty.Background(bg))
				cx++
			}
			// Close button sits just inside the right border.
			if total >= 5 {
				c.Set(sx+total-3, mid, glyphClose, th.TabClose.Background(bg))
			}
			// Bottom box border: ╰───╯
			c.Set(sx, bot, "╰", border)
			for k := sx + 1; k < sx+total-1; k++ {
				c.Set(k, bot, " ", fill)
			}
			if total > 1 {
				c.Set(sx+total-1, bot, "╯", border)
			}
		} else {
			fill := th.TabInactive
			bg := fill.GetBackground()
			c.Fill(sx, mid, total, 1, fill)
			cx := sx + 1
			cx += drawStyledGlyph(c, cx, mid, sp.glyph, a.iconStyle(sp.color).Background(bg)) + 1
			cx = c.Put(cx, mid, ui.Width(sp.base), sp.base, fill)
			if sp.pinned {
				cx++
				c.Set(cx, mid, "\uf08d", th.TabInactive.Background(bg))
				cx++
			}
			if sp.dirty {
				cx++
				c.Set(cx, mid, glyphDirty, th.TabDirtyIdle.Background(bg))
				cx++
			}
		}
		r := Rect{X: sx, Y: y, W: total, H: 3}
		if focused {
			g.tabRects = append(g.tabRects, r)
		} else {
			g.tabRects = append(g.tabRects, r)
		}
	}
	if focused {
		a.geom.tabRects = append(a.geom.tabRects, g.tabRects...)
	}
}

// modeBadge returns the labelled block shown at the left of the status line.
func (a *App) modeBadge() (string, tcell.Style) {
	th := a.th
	switch {
	case a.palette != nil || a.input != nil || a.form != nil:
		return " COMMAND ", th.ModeCommand
	case a.focus == focusExplorer:
		return a.sidebarModeLabel(), th.ModeExplorer
	case a.focus == focusPanel:
		return " PANEL ", th.ModeCommand
	case a.focus == focusEditor && a.ActiveTab() != nil && a.ActiveTab().Term != nil:
		return " TERMINAL ", th.ModeCommand
	case a.ActiveTab() != nil && a.ActiveTab().Buf.HasSelection():
		return " VISUAL ", th.ModeVisual
	default:
		return " INSERT ", th.ModeInsert
	}
}

// terminalTabGlyph returns the tab-strip glyph and colour for a terminal tab
// (per-app icon when configured, otherwise the terminal icon).
func terminalTabGlyph(tt *termTab) (string, string) {
	if tt != nil && tt.icon != "" {
		return tt.icon, "green"
	}
	return "\uf120", "green"
}

// drawStatusline paints the pill status line on the last row.
func (a *App) drawStatusline(c *ui.Canvas) {
	th := a.th
	a.geom.statusIndentRect = Rect{}
	a.geom.statusLangRect = Rect{}
	a.geom.statusEOLRect = Rect{}
	a.geom.statusLSPRect = Rect{}
	a.geom.statusDiagRect = Rect{}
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
	// Deferred startup pill: spinner + active task + completed/total count.
	if a.startup != nil {
		if text, _, pending := a.startup.HUD(); pending {
			pill := " " + a.startup.Spin() + " " + text + " "
			pw := ui.Width(pill)
			if x+pw < c.W-30 {
				x = c.Put(x, y, pw, pill, th.StatusBranch.Background(th.Mantle))
				x++
			}
		}
	}

	t := a.ActiveTab()
	if t != nil && t.Term != nil && x < c.W-20 {
		glyph, color := terminalTabGlyph(t.Term)
		c.Set(x, y, glyph, a.iconStyle(color).Background(th.Mantle))
		x += ui.Width(glyph) + 1
		x = c.Put(x, y, max(0, c.W-x-36), t.Term.label(), th.StatusFile)
	} else if t != nil && x < c.W-20 {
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
	// Inline git blame for the current line (author, relative time, summary).
	if t != nil && t.Term == nil && t.Diff == nil {
		if bt := a.blameFor(t); bt != "" && x+4 < c.W-40 {
			avail := max(0, c.W-x-42)
			x = c.Put(x+2, y, avail, ui.Fit(bt, avail), th.Blame)
		}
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
		// Language mode item: clicking it opens the language picker (T7-03).
		ft := " " + t.Lang + " "
		if fw := ui.Width(ft); rx-fw >= x+1 {
			c.Put(rx-fw, y, fw, ft, th.StatusFiletype)
			a.geom.statusLangRect = Rect{X: rx - fw, Y: y, W: fw, H: 1}
			rx -= fw
			rx--
		} else {
			rx -= 1
		}
		// Line ending item (T7-22): click opens the LF/CRLF picker.
		eolText := " " + docEOLName(t.Buf.Doc) + " "
		if ew := ui.Width(eolText); rx-ew >= x+1 {
			c.Put(rx-ew, y, ew, eolText, th.StatusInfo)
			a.geom.statusEOLRect = Rect{X: rx - ew, Y: y, W: ew, H: 1}
			rx -= ew
			rx--
		}
		// LSP indicator: ready / starting / failed server for the language;
		// clicking it opens the Output panel on the "lsp" channel (T7-04).
		if state := a.lspIndicatorState(t.Lang); state != "" {
			lspText, lspStyle := " LSP ", th.StatusInfo
			switch state {
			case "starting":
				lspText, lspStyle = " LSP\u2026 ", th.StatusDiagWarn
			case "failed":
				lspText, lspStyle = " LSP ! ", th.StatusDiagWarn
			}
			if lw := ui.Width(lspText); rx-lw >= x+1 {
				c.Put(rx-lw, y, lw, lspText, lspStyle)
				a.geom.statusLSPRect = Rect{X: rx - lw, Y: y, W: lw, H: 1}
				rx -= lw
				rx--
			}
		}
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
		diagRight := rx
		if warns > 0 {
			rx--
			place(glyphDiagWarn+" "+itoa(warns)+" ", th.StatusDiagWarn)
		}
		if errs > 0 {
			rx--
			place(glyphDiagError+" "+itoa(errs)+" ", th.StatusDiagError)
		}
		if rx < diagRight {
			a.geom.statusDiagRect = Rect{X: rx + 1, Y: y, W: diagRight - rx - 1, H: 1}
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
