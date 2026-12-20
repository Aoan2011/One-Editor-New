package app

import (
	"os"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/fileicons"
	"github.com/one-editor-new/one-editor-new/internal/git"
	"github.com/one-editor-new/one-editor-new/internal/syntax"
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
	editorX, editorW := 0, c.W
	if a.sidebarVisible && c.W >= 50 && bodyH >= 3 {
		sw := min(a.sidebarWidth, c.W/2)
		a.drawSidebar(c, Rect{X: 0, Y: bodyY, W: sw, H: bodyH})
		editorX = sw
		editorW = c.W - sw
	} else {
		a.geom.sidebar = Rect{}
		a.geom.treeRowRects = a.geom.treeRowRects[:0]
	}
	editorH := bodyH
	if a.panelVisible && bodyH >= 8 {
		ph := min(8, max(4, bodyH/3))
		editorH = bodyH - ph
		a.drawBottomPanel(c, Rect{X: editorX, Y: bodyY + editorH, W: editorW, H: ph})
	} else {
		a.geom.panelRect = Rect{}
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

// drawEditor paints the active tab: gutter, folded/wrapped lines, selections of
// every cursor, search and bracket highlights and secondary carets.
func (a *App) drawEditor(c *ui.Canvas, t *Tab, r Rect, focused bool) {
	th := a.th
	if focused {
		a.geom.editorX, a.geom.editorY, a.geom.editorW, a.geom.editorH = r.X, r.Y, r.W, r.H
	}
	if t == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	b := t.Buf
	a.ensureVisible(t, r.H)
	total := b.LineCount()
	numW := 0
	if a.cfg.ShowLineNumbers {
		numW = max(2, len(itoa(total)))
	}
	gutterW := 3 + numW + 1 // git bar, sign, pad, number, gap
	if !a.cfg.ShowLineNumbers {
		gutterW = 3
	}
	if focused {
		a.geom.gutterW = gutterW
	}
	textX := r.X + gutterW
	textW := r.W - gutterW
	if textW < 1 {
		textW = 1
	}
	cur := b.Cursor
	if cur.Col < t.Left {
		t.Left = cur.Col
	}
	if cur.Col >= t.Left+textW {
		t.Left = cur.Col - textW + 1
	}
	if t.Left < 0 {
		t.Left = 0
	}
	if t.Syn != nil {
		t.Syn.Sync(b.Doc.Lines, b.Doc.Version)
	}
	tabW := t.Buf.TabSize
	if tabW <= 0 {
		tabW = 4
	}
	spans := b.Selections()
	selBg := th.Selection.GetBackground()
	diagSev := map[int]int{}
	for _, d := range t.Diags {
		if d.Line < 0 || d.Line >= total {
			continue
		}
		if cur, ok := diagSev[d.Line]; !ok || d.Severity < cur {
			diagSev[d.Line] = d.Severity
		}
	}
	// Secondary carets (primary carets use the terminal cursor).
	caretCols := map[int]map[int]bool{}
	carets := b.Carets()
	if len(carets) > 1 {
		for _, p := range carets[1:] {
			if caretCols[p.Line] == nil {
				caretCols[p.Line] = map[int]bool{}
			}
			caretCols[p.Line][p.Col] = true
		}
	}
	// Bracket matching highlight when the editor is focused and no search bar
	// covers the buffer.
	var bracketPos [2]core.Pos
	hasBracket := false
	if focused && a.focus == focusEditor && a.findBar == nil && a.comp == nil {
		if m := b.MatchBracketAt(cur); m.OK {
			bracketPos = [2]core.Pos{m.Open, m.Close}
			hasBracket = true
		}
	}

	visRow := 0
	for lineIdx := t.Top; lineIdx < total && visRow < r.H; lineIdx++ {
		if b.IsHidden(lineIdx) {
			continue
		}
		y := r.Y + visRow
		visRow++
		isCur := lineIdx == cur.Line && focused && a.focus == focusEditor
		rowBg := th.BaseBg
		rowStyle := th.EditorBg
		if isCur && a.focus == focusEditor {
			rowBg = th.ActiveLineBg
			rowStyle = th.ActiveLineStyle
		}
		c.Fill(r.X, y, r.W, 1, rowStyle)

		// Git gutter bar.
		if t.HasGit {
			ch, st := "", th.GitAdded
			if lineIdx < len(t.GitDiff.Marks) {
				switch t.GitDiff.Marks[lineIdx] {
				case git.MarkAdded:
					ch, st = glyphGitBar, th.GitAdded
				case git.MarkModified:
					ch, st = glyphGitBar, th.GitModified
				}
			}
			if ch == "" && t.GitDiff.DeletedAfter[lineIdx] {
				ch, st = glyphGitDeleted, th.GitDeleted
			}
			if ch != "" {
				c.Set(r.X, y, ch, st.Background(rowBg))
			}
		}

		// Diagnostic sign.
		if sev, ok := diagSev[lineIdx]; ok {
			ch, st := diagSign(sev, th)
			c.Set(r.X+1, y, ch, st.Background(rowBg))
		}

		// Hybrid line numbers: absolute on the cursor line, distance elsewhere.
		if a.cfg.ShowLineNumbers {
			num := lineIdx - cur.Line
			if num < 0 {
				num = -num
			}
			numStyle := th.LineNumber.Background(rowBg)
			if lineIdx == cur.Line {
				num = lineIdx + 1
				numStyle = th.LineNumberActive
			}
			digits := itoa(num)
			c.Put(r.X+3+numW-ui.Width(digits), y, numW, digits, numStyle)
		}

		// Text with syntax, indent guides, selections and scroll.
		line := b.Doc.Lines[lineIdx]
		runes := []rune(line)
		var synSpans []syntax.Span
		if t.Syn != nil {
			synSpans = t.Syn.Spans(lineIdx, line)
		}
		leadW := indentWidth(line, tabW)
		guideStyle := th.IndentGuide.Background(rowBg)
		if isCur {
			guideStyle = th.IndentGuideActive.Background(rowBg)
		}
		// Selection flags per rune for every cursor's selection.
		lineLen := len(runes)
		var selRune []bool
		contSel := false
		for _, sp := range spans {
			start, end := sp.Start, sp.End
			if lineIdx < start.Line || lineIdx > end.Line {
				continue
			}
			if lineIdx < end.Line {
				// Selection continues on the next line: the newline is selected.
				if lineIdx > start.Line || start.Col <= lineLen {
					contSel = true
				}
			}
			lo := 0
			if lineIdx == start.Line {
				lo = start.Col
			}
			hi := lineLen + 1
			if lineIdx == end.Line {
				hi = end.Col
			}
			if hi <= lo {
				continue
			}
			if selRune == nil {
				selRune = make([]bool, lineLen+1)
			}
			for i := lo; i < hi && i <= lineLen; i++ {
				selRune[i] = true
			}
		}
		// Search matches for this line.
		lineMatches, curMatch, hasCurMatch := a.lineMatchesFor(lineIdx)
		spanIdx := 0
		vcol := 0
		for ri, rr := range runes {
			w := 1
			text := string(rr)
			isTab := rr == '\t'
			if isTab {
				w = tabW - vcol%tabW
				if w < 1 {
					w = 1
				}
				text = " "
			} else {
				w = ui.Width(text)
				if w < 1 {
					w = 1
				}
			}
			if vcol+w <= t.Left {
				vcol += w
				continue
			}
			for spanIdx < len(synSpans) && synSpans[spanIdx].End <= ri {
				spanIdx++
			}
			st := th.EditorBg
			if spanIdx < len(synSpans) && synSpans[spanIdx].Start <= ri && ri < synSpans[spanIdx].End {
				if s, ok := th.Syntax[synSpans[spanIdx].Cat]; ok {
					st = s
				}
			}
			st = st.Background(rowBg)
			if selRune != nil && ri < len(selRune) && selRune[ri] {
				st = st.Background(selBg)
			}
			// Search match highlights override the background.
			for _, m := range lineMatches {
				if ri >= m.Start && ri < m.End {
					st = th.SearchMatch
					if hasCurMatch && ri >= curMatch.Start && ri < curMatch.End {
						st = th.SearchMatch.Bold(true).Underline(true)
					}
					break
				}
			}
			// Bracket pair highlight.
			if hasBracket && ((lineIdx == bracketPos[0].Line && ri == bracketPos[0].Col) || (lineIdx == bracketPos[1].Line && ri == bracketPos[1].Col)) {
				st = th.SearchMatch.Bold(true)
			}
			sx := textX + vcol - t.Left
			if sx >= textX+textW {
				break
			}
			showGuides := a.cfg.ShowIndentGuides
			if isTab {
				for k := 0; k < w; k++ {
					col := vcol + k
					if col < t.Left {
						continue
					}
					px := textX + col - t.Left
					if px >= textX+textW {
						break
					}
					if showGuides && col < leadW && col%tabW == 0 && !(selRune != nil && ri < len(selRune) && selRune[ri]) {
						c.Set(px, y, "│", guideStyle)
					} else {
						c.Set(px, y, " ", st)
					}
				}
			} else if showGuides && rr == ' ' && vcol < leadW && vcol%tabW == 0 && !(selRune != nil && ri < len(selRune) && selRune[ri]) {
				c.Set(sx, y, "│", guideStyle)
			} else {
				c.Put(sx, y, max(1, textW-(sx-textX)), text, st)
			}
			// Secondary caret on this rune.
			if caretCols[lineIdx] != nil && caretCols[lineIdx][ri] {
				if sx >= textX && sx < textX+textW {
					c.Set(sx, y, text, th.PopupKey)
				}
			}
			vcol += w
		}
		// Caret at the end of the line (after the last rune).
		if caretCols[lineIdx] != nil && caretCols[lineIdx][lineLen] {
			endCol := vcol - t.Left
			if endCol >= 0 && endCol < textW {
				c.Set(textX+endCol, y, "▏", th.PopupKey)
			}
		}
		// When any selection continues below this line, its newline is
		// selected too: paint the rest of the row with the selection color.
		if contSel {
			lineVW := indentWidth(line, tabW)
			for _, rr := range runes {
				if rr == '\t' {
					lineVW += tabW - lineVW%tabW
				} else {
					lineVW += max(1, ui.Width(string(rr)))
				}
			}
			for col := max(lineVW, t.Left); col < t.Left+textW; col++ {
				c.Set(textX+col-t.Left, y, " ", th.Selection)
			}
		}
		// Fold placeholder after a folded header line.
		if summary := b.FoldSummary(lineIdx); summary != "" {
			lineVW := indentWidth(line, tabW)
			for _, rr := range runes {
				if rr == '\t' {
					lineVW += tabW - lineVW%tabW
				} else {
					lineVW += max(1, ui.Width(string(rr)))
				}
			}
			px := textX + lineVW + 1 - t.Left
			if px >= textX && px < textX+textW {
				c.Put(px, y, textW-(px-textX), " "+summary, th.PopupMuted.Background(rowBg))
			}
		}
	}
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
	c.Fill(x, y, w, 1, th.TabBar)
	g.tabRects = g.tabRects[:0]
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
		return " EXPLORER ", th.ModeExplorer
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
		place(indent, th.StatusInfo)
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
