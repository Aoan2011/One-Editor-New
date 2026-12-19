package app

import (
	"os"
	"strings"

	"github.com/gdamore/tcell/v3"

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
		a.geom.bodyY, a.geom.bodyH = 0, c.H
		a.drawDashboard(c)
		a.drawPalette(c)
		a.drawInput(c)
		a.drawWhichKey(c)
		a.drawApproval(c)
		a.drawToast(c)
		return
	}
	a.drawBufferline(c)
	bodyY := 1
	bodyH := max(0, c.H-2)
	a.geom.bodyY, a.geom.bodyH = bodyY, bodyH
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
	a.drawEditor(c, a.ActiveTab(), Rect{X: editorX, Y: bodyY, W: editorW, H: bodyH})
	a.drawStatusline(c)
	a.drawCompletion(c)
	a.drawHover(c)
	a.drawWhichKey(c)
	a.drawPalette(c)
	a.drawInput(c)
	a.drawApproval(c)
	a.drawToast(c)
}

// drawEditor paints the gutter and text of the active tab.
func (a *App) drawEditor(c *ui.Canvas, t *Tab, r Rect) {
	th := a.th
	a.geom.editorX, a.geom.editorY, a.geom.editorW, a.geom.editorH = r.X, r.Y, r.W, r.H
	if t == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	a.ensureVisible(t, r.H)
	total := t.Buf.LineCount()
	numW := max(2, len(itoa(total)))
	gutterW := 4 + numW // git bar, sign, pad, number, gap
	a.geom.gutterW = gutterW
	textX := r.X + gutterW
	textW := r.W - gutterW
	if textW < 1 {
		textW = 1
	}
	cur := t.Buf.Cursor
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
		t.Syn.Sync(t.Buf.Doc.Lines, t.Buf.Doc.Version)
	}
	tabW := a.cfg.TabSize
	if tabW <= 0 {
		tabW = 4
	}
	selStart, selEnd, hasSel := t.Buf.SelectionRange()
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

	for row := 0; row < r.H; row++ {
		lineIdx := t.Top + row
		y := r.Y + row
		if lineIdx >= total {
			continue
		}
		isCur := lineIdx == cur.Line && a.focus == focusEditor
		rowBg := th.BaseBg
		rowStyle := th.EditorBg
		if isCur {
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

		// Text with syntax, indent guides, selection and horizontal scroll.
		line := t.Buf.Doc.Lines[lineIdx]
		runes := []rune(line)
		var spans []syntax.Span
		if t.Syn != nil {
			spans = t.Syn.Spans(lineIdx, line)
		}
		leadW := indentWidth(line, tabW)
		guideStyle := th.IndentGuide.Background(rowBg)
		if isCur {
			guideStyle = th.IndentGuideActive.Background(rowBg)
		}
		lineSelStart, lineSelEnd := -1, -1
		if hasSel && lineIdx >= selStart.Line && lineIdx <= selEnd.Line {
			if lineIdx == selStart.Line {
				lineSelStart = selStart.Col
			} else {
				lineSelStart = 0
			}
			if lineIdx == selEnd.Line {
				lineSelEnd = selEnd.Col
			} else {
				lineSelEnd = len(runes) + 1
			}
		}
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
			for spanIdx < len(spans) && spans[spanIdx].End <= ri {
				spanIdx++
			}
			st := th.EditorBg
			if spanIdx < len(spans) && spans[spanIdx].Start <= ri && ri < spans[spanIdx].End {
				if s, ok := th.Syntax[spans[spanIdx].Cat]; ok {
					st = s
				}
			}
			st = st.Background(rowBg)
			if lineSelStart >= 0 && ri >= lineSelStart && ri < lineSelEnd {
				st = st.Background(selBg)
			}
			sx := textX + vcol - t.Left
			if sx >= textX+textW {
				break
			}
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
					if col < leadW && col%tabW == 0 {
						gs := guideStyle
						if lineSelStart >= 0 && ri >= lineSelStart && ri < lineSelEnd {
							gs = gs.Background(selBg)
						}
						c.Set(px, y, "│", gs)
					} else {
						c.Set(px, y, " ", st)
					}
				}
			} else if rr == ' ' && vcol < leadW && vcol%tabW == 0 {
				gs := guideStyle
				if lineSelStart >= 0 && ri >= lineSelStart && ri < lineSelEnd {
					gs = gs.Background(selBg)
				}
				c.Set(sx, y, "│", gs)
			} else {
				c.Put(sx, y, max(1, textW-(sx-textX)), text, st)
			}
			vcol += w
		}
		// When the selection continues below this line, its newline is
		// selected too: paint the rest of the row with the selection color.
		if hasSel && lineIdx < selEnd.Line && lineIdx >= selStart.Line {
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

// drawBufferline paints the single-row tab strip.
func (a *App) drawBufferline(c *ui.Canvas) {
	th := a.th
	c.Fill(0, 0, c.W, 1, th.TabBar)
	a.geom.tabRects = a.geom.tabRects[:0]
	rightLimit := c.W - 1

	// Right-side breadcrumb pill.
	if t := a.ActiveTab(); t != nil {
		dir := a.relDir(t)
		if dir != "" {
			pill := " " + dir + " "
			maxPill := max(6, c.W/3)
			if ui.Width(pill) > maxPill {
				pill = " " + ui.Fit(dir, maxPill-2) + " "
			}
			pw := ui.Width(pill)
			if pw < c.W-12 {
				c.Put(c.W-1-pw, 0, pw, pill, th.TabPill)
				rightLimit = c.W - 1 - pw - 1
			}
		}
	}

	x := 0
	for i, tab := range a.tabs {
		active := i == a.active
		base := tabName(tab)
		dirty := tab.Buf.Doc.Dirty
		base = strings.TrimSuffix(base, "*")
		glyph, color := a.fileIcon(tab.Buf.Doc.Path)
		if tab.Buf.Doc.Path == "" {
			glyph, color = fileicons.File.Glyph, fileicons.File.Color
		}
		segW := 1 + 1 + ui.Width(glyph) + 1 + ui.Width(base) + 1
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
		if x+total > rightLimit {
			break
		}
		startX := x
		segX := x
		if active {
			c.Set(x, 0, glyphTabAccent, th.TabAccent)
			segX = x + 1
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
		c.Fill(segX, 0, segW+closeW, 1, fill)
		bg := fill.GetBackground()
		cx := segX + 1
		cx += drawStyledGlyph(c, cx, 0, glyph, a.iconStyle(color).Background(bg).Bold(active)) + 1
		cx = c.Put(cx, 0, ui.Width(base), base, textStyle)
		if dirty {
			cx++
			c.Set(cx, 0, glyphDirty, dotStyle)
			cx++
		}
		if active {
			cx++
			c.Set(cx, 0, glyphClose, closeStyle)
		}
		a.geom.tabRects = append(a.geom.tabRects, Rect{X: startX, Y: 0, W: total, H: 1})
		x += total
	}
}

// modeBadge returns the labelled block shown at the left of the status line.
func (a *App) modeBadge() (string, tcell.Style) {
	th := a.th
	switch {
	case a.palette != nil || a.input != nil:
		return " COMMAND ", th.ModeCommand
	case a.focus == focusExplorer:
		return " EXPLORER ", th.ModeExplorer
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
		place(" "+itoa(a.scrollPercent(t))+"% ", th.StatusInfo)
		rx--
		cur := t.Buf.Cursor
		place("Ln "+itoa(cur.Line+1)+", Col "+itoa(cur.Col+1), th.StatusInfo)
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
