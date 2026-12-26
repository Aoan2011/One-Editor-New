package app

import (
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/git"
	"github.com/one-editor-new/one-editor-new/internal/syntax"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

const diffTabWidth = 4

// wrapDiffRuneRanges splits rune indexes of text into segments that fit width.
func wrapDiffRuneRanges(runes []rune, width, tabW int) [][2]int {
	if width < 1 {
		return [][2]int{{0, len(runes)}}
	}
	var segs [][2]int
	start := 0
	vcol := 0
	for i, r := range runes {
		w := 1
		if r == '\t' {
			w = tabW - vcol%tabW
			if w < 1 {
				w = 1
			}
		} else {
			w = ui.Width(string(r))
			if w < 1 {
				w = 1
			}
		}
		if vcol+w > width && i > start {
			segs = append(segs, [2]int{start, i})
			start = i
			vcol = 0
			if r == '\t' {
				w = tabW
			}
		}
		vcol += w
	}
	segs = append(segs, [2]int{start, len(runes)})
	return segs
}

// drawDiffEditor paints a diff view (unified or split) and records geometry.
func (a *App) drawDiffEditor(c *ui.Canvas, t *Tab, r Rect, focused bool) {
	th := a.th
	if focused {
		a.geom.editorX, a.geom.editorY, a.geom.editorW, a.geom.editorH = r.X, r.Y, r.W, r.H
		a.geom.editorScrollRect = Rect{}
		a.geom.editorScrollMarks = a.geom.editorScrollMarks[:0]
	}
	s := a.ensureDiff(t)
	if s == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	s.contentRect = r
	s.rowRects = s.rowRects[:0]
	s.hitControls = s.hitControls[:0]
	s.scrollRect = Rect{}
	s.scrollMarks = s.scrollMarks[:0]
	s.cursorValid = false
	s.splitX = 0
	c.Fill(r.X, r.Y, r.W, r.H, th.EditorBg)
	if len(s.display) == 0 {
		msg := "No changes"
		if len(s.files) == 0 && s.kind == diffCurrentChanges {
			msg = "No current changes."
		}
		c.Put(r.X+2, r.Y, max(0, r.W-4), msg, th.Muted)
		return
	}
	maxNo := 1
	for _, d := range s.display {
		upd := func(rr *git.DiffRow) {
			if rr == nil {
				return
			}
			if rr.OldNo > maxNo {
				maxNo = rr.OldNo
			}
			if rr.NewNo > maxNo {
				maxNo = rr.NewNo
			}
			if rr.FullEnd > maxNo {
				maxNo = rr.FullStart + rr.Gap
			}
		}
		upd(&d.row)
		upd(d.left)
		upd(d.right)
	}
	numW := max(2, len(itoa(maxNo)))
	if s.top < 0 {
		s.top = 0
	}
	if s.top >= len(s.display) {
		s.top = max(0, len(s.display)-1)
	}
	// Keep the selected row on screen.
	if s.cursor < s.top {
		s.top = s.cursor
	}
	if s.cursor >= s.top+r.H {
		s.top = s.cursor - r.H + 1
	}
	if s.top < 0 {
		s.top = 0
	}

	y := r.Y
	if s.layout == "split" {
		a.drawDiffSplit(c, t, s, r, focused, numW, &y)
	} else {
		a.drawDiffUnified(c, t, s, r, focused, numW, &y)
	}
	a.drawDiffScrollbar(c, r, s)
}

func (a *App) drawDiffToolbar(c *ui.Canvas, r Rect, s *diffState, y int) {
	th := a.th
	c.Fill(r.X, y, r.W, 1, th.TabBar)
	x := r.X + 2
	for ci := range s.controls {
		ctrl := s.controls[ci]
		if ctrl.kind != ctrlCollapseAll && ctrl.kind != ctrlExpandAll {
			continue
		}
		st := th.TabInactive.Background(th.Mantle)
		if s.controlSel == ci {
			st = th.PopupSelected
		}
		label := " " + ctrl.label + " "
		w := ui.Width(label)
		c.Put(x, y, w, label, st)
		s.hitControls = append(s.hitControls, diffControlHit{
			rect:    Rect{X: x, Y: y, W: w, H: 1},
			control: ci,
			rowIdx:  -1,
		})
		x += w + 1
	}
}

func (a *App) drawDiffHeaderRow(c *ui.Canvas, r Rect, s *diffState, d displayRow, y int, controlIdx int) {
	th := a.th
	f := s.files[d.fileIdx]
	c.Fill(r.X, y, r.W, 1, tcell.StyleDefault.Background(th.Mantle))
	chev := glyphChevDown
	if f.collapsed {
		chev = glyphChevRight
	}
	label := ""
	if controlIdx >= 0 && controlIdx < len(s.controls) {
		label = s.controls[controlIdx].label
	} else {
		label = diffFileHeaderLabel(f)
	}
	c.Set(r.X+1, y, chev, th.Muted.Background(th.Mantle))
	style := th.PopupKey.Background(th.Mantle)
	if s.controlSel == controlIdx {
		c.Fill(r.X+2, y, max(1, r.W-4), 1, th.PopupSelected)
		style = th.PopupSelected
	}
	c.Put(r.X+3, y, max(0, r.W-5), ui.Fit(label, max(0, r.W-5)), style)
	if controlIdx >= 0 {
		s.hitControls = append(s.hitControls, diffControlHit{
			rect:    Rect{X: r.X, Y: y, W: r.W, H: 1},
			control: controlIdx,
			rowIdx:  -1,
		})
	}
}

func (a *App) drawDiffGapRow(c *ui.Canvas, r Rect, s *diffState, d displayRow, rowIdx, y int, textX, textW int) {
	th := a.th
	bg := th.DiffGap
	if s.emphasize {
		bg = th.DiffGapEmph
	}
	c.Fill(r.X, y, r.W, 1, bg.Background(th.Mantle))
	label := "▸ " + gapLabel(d.row)
	c.Put(textX, y, textW, ui.Fit(label, textW), bg.Background(th.Mantle))
	if d.controlIdx >= 0 {
		s.hitControls = append(s.hitControls, diffControlHit{
			rect:    Rect{X: r.X, Y: y, W: r.W, H: 1},
			control: d.controlIdx,
			rowIdx:  rowIdx,
		})
	}
}

// diffGutterStyle returns the background/style helpers for a changed row.
func diffRowStyles(a *App, s *diffState, kind byte) (rowBg tcell.Color, gutterBg tcell.Color, textStyle tcell.Style, gutterNo tcell.Style, sign tcell.Style) {
	th := a.th
	switch kind {
	case git.DiffAdd:
		if s.gutterHighlight {
			gutterBg = th.DiffAddedGutterBg
		} else {
			gutterBg = th.EditorBg.GetBackground()
		}
		rowBg = th.DiffAddedBg
		textStyle = th.EditorBg
		gutterNo = th.LineNumber
		sign = th.DiffAddedSign
	case git.DiffDelete:
		if s.gutterHighlight {
			gutterBg = th.DiffRemovedGutterBg
		} else {
			gutterBg = th.EditorBg.GetBackground()
		}
		rowBg = th.DiffRemovedBg
		textStyle = th.EditorBg
		gutterNo = th.LineNumber
		sign = th.DiffRemovedSign
	default:
		gutterBg = th.EditorBg.GetBackground()
		rowBg = th.EditorBg.GetBackground()
		textStyle = th.EditorBg
		gutterNo = th.LineNumber
		sign = th.LineNumber
	}
	if s.colorNumbers {
		if kind == git.DiffAdd {
			gutterNo = th.DiffAddedGutterNo
		} else if kind == git.DiffDelete {
			gutterNo = th.DiffRemovedGutterNo
		}
	}
	return
}

func (a *App) drawDiffRunes(c *ui.Canvas, t *Tab, s *diffState, f *diffFile, row git.DiffRow, runes []rune, seg [2]int, textX, y, textW int, bg tcell.Color, base tcell.Style, side byte, lineNo int, focused bool, isCursor bool) {
	th := a.th
	var spans []syntax.Span
	var h *syntax.Highlighter
	if side == 'o' {
		h = a.diffOldHighlighter(f)
	} else if t != nil && f.editable && t.Syn != nil {
		h = t.Syn
	} else {
		h = a.diffNewHighlighter(f)
	}
	if h != nil && lineNo > 0 {
		spans = h.Spans(lineNo-1, string(runes))
	}
	// Find highlights for this file/side/line.
	var matches []diffFind
	for _, m := range s.findMatches {
		if m.fileIdx >= 0 && m.fileIdx < len(s.files) && s.files[m.fileIdx] == f && m.side == side && m.line == lineNo {
			matches = append(matches, m)
		}
	}
	vcol := 0
	for ri := seg[0]; ri < seg[1]; ri++ {
		rr := runes[ri]
		w := 1
		isTab := rr == '\t'
		if isTab {
			w = diffTabWidth - vcol%diffTabWidth
			if w < 1 {
				w = 1
			}
		} else {
			w = ui.Width(string(rr))
			if w < 1 {
				w = 1
			}
		}
		sx := textX + vcol
		if sx >= textX+textW {
			break
		}
		st := base.Background(bg)
		for _, sp := range spans {
			if ri >= sp.Start && ri < sp.End {
				if ts, ok := th.Syntax[sp.Cat]; ok {
					st = ts.Background(bg)
				}
				break
			}
		}
		if s.highContrast {
			if row.Kind == git.DiffAdd {
				st = st.Foreground(th.DiffAddedFg.GetForeground())
			} else if row.Kind == git.DiffDelete {
				st = st.Foreground(th.DiffRemovedFg.GetForeground())
			}
		}
		for _, m := range matches {
			if ri >= m.start && ri < m.end {
				st = th.SearchMatch
				if s.findIndex >= 0 && s.findIndex < len(s.findMatches) && m == s.findMatches[s.findIndex] {
					st = th.SearchMatch.Bold(true).Underline(true)
				}
				break
			}
		}
		if isTab {
			for k := 0; k < w && sx+k < textX+textW; k++ {
				c.Set(sx+k, y, " ", st)
			}
		} else {
			c.Put(sx, y, max(1, textW-(sx-textX)), string(rr), st)
		}
		if isCursor && s.editable && focused && !s.leftFocus && t != nil && side == 'n' {
			// Cursor column is the buffer column on this line.
			if t.Buf.Cursor.Col == ri {
				s.cursorX = sx
				s.cursorY = y
				s.cursorValid = true
			}
		}
		vcol += w
	}
}

func (a *App) drawDiffUnified(c *ui.Canvas, t *Tab, s *diffState, r Rect, focused bool, numW int, y *int) {
	th := a.th
	gut := numW*2 + 4
	textX := r.X + gut
	textW := max(1, r.W-gut-1)
	hitsGutter := gut
	for i := s.top; i < len(s.display) && *y < r.Y+r.H; i++ {
		d := s.display[i]
		yy := *y
		isCursor := i == s.cursor && focused && a.focus == focusEditor
		switch d.kind {
		case 'H':
			c.Fill(r.X, yy, r.W, 1, tcell.StyleDefault.Background(th.Mantle))
			c.Put(r.X+2, yy, max(0, r.W-4), ui.Fit(d.text, max(0, r.W-4)), th.BlameAuthor.Background(th.Mantle))
			*y = yy + 1
		case 'T':
			a.drawDiffToolbar(c, r, s, yy)
			*y = yy + 1
		case 'F':
			a.drawDiffHeaderRow(c, r, s, d, yy, d.controlIdx)
			b := Rect{X: r.X, Y: yy, W: r.W, H: 1}
			s.rowRects = append(s.rowRects, diffRowRect{y: yy, h: 1, rowIdx: i, rect: b})
			*y = yy + 1
		case 'B':
			c.Fill(r.X, yy, r.W, 1, th.DiffGap.Background(th.Mantle))
			c.Put(textX, yy, textW, ui.Fit(d.text, textW), th.PopupMuted.Background(th.Mantle))
			*y = yy + 1
		case 'G':
			a.drawDiffGapRow(c, r, s, d, i, yy, textX, textW)
			b := Rect{X: r.X, Y: yy, W: r.W, H: 1}
			s.rowRects = append(s.rowRects, diffRowRect{y: yy, h: 1, rowIdx: i, rect: b})
			*y = yy + 1
		case 'D':
			row := d.row
			f := s.files[d.fileIdx]
			rowBg, gutterBg, textBase, gutterNo, signSt := diffRowStyles(a, s, row.Kind)
			text := row.NewText
			side := byte('n')
			lineNo := row.NewNo
			if row.Kind == git.DiffDelete {
				text = row.OldText
				side = 'o'
				lineNo = row.OldNo
			} else if row.Kind == git.DiffEqual {
				text = row.NewText
			}
			runes := []rune(text)
			var segs [][2]int
			if s.wordWrap {
				segs = wrapDiffRuneRanges(runes, textW, diffTabWidth)
			} else {
				segs = [][2]int{{0, len(runes)}}
			}
			startY := yy
			for si, seg := range segs {
				if yy >= r.Y+r.H {
					break
				}
				c.Fill(r.X, yy, r.W, 1, tcell.StyleDefault.Background(rowBg))
				// Gutter.
				if gutterBg != rowBg {
					c.Fill(r.X, yy, hitsGutter, 1, tcell.StyleDefault.Background(gutterBg))
				}
				if isCursor && si == 0 {
					c.Set(r.X, yy, glyphTabAccent, th.TabAccent.Background(gutterBg))
				}
				// Line numbers: old number column + new number column.
				numSt := gutterNo.Background(gutterBg)
				if row.Kind != git.DiffAdd && si == 0 && row.OldNo > 0 {
					s := itoa(row.OldNo)
					c.Put(r.X+numW-len(s), yy, len(s), s, numSt)
				}
				if row.Kind != git.DiffDelete && si == 0 && row.NewNo > 0 {
					s := itoa(row.NewNo)
					c.Put(r.X+numW+1+numW-len(s), yy, len(s), s, numSt)
				}
				if si == 0 {
					sign := " "
					ss := signSt.Background(gutterBg)
					switch row.Kind {
					case git.DiffAdd:
						if s.signs {
							sign = "+"
							if !s.signsColor {
								ss = gutterNo.Background(gutterBg)
							}
						}
					case git.DiffDelete:
						if s.signs {
							sign = "-"
							if !s.signsColor {
								ss = gutterNo.Background(gutterBg)
							}
						}
					}
					c.Set(r.X+numW*2+2, yy, sign, ss)
				}
				a.drawDiffRunes(c, t, s, f, row, runes, seg, textX, yy, textW, rowBg, textBase, side, lineNo, focused, isCursor && si == 0)
				yy++
			}
			h := yy - startY
			if h < 1 {
				h = 1
			}
			b := Rect{X: r.X, Y: startY, W: r.W, H: h}
			s.rowRects = append(s.rowRects, diffRowRect{y: startY, h: h, rowIdx: i, rect: b})
			*y = yy
		default:
			*y = yy + 1
		}
	}
}

func (a *App) drawDiffSplit(c *ui.Canvas, t *Tab, s *diffState, r Rect, focused bool, numW int, y *int) {
	th := a.th
	// Reserve the rightmost column for the scrollbar.
	fullW := r.W - 1
	if fullW < 8 {
		fullW = r.W
	}
	leftW := (fullW - 1) / 2
	rightX := r.X + leftW + 1
	rightW := fullW - leftW - 1
	if leftW < 4 {
		leftW = 4
	}
	if rightW < 4 {
		rightW = 4
	}
	s.splitX = r.X + leftW
	gut := numW + 3
	lTextX := r.X + gut
	lTextW := max(1, leftW-gut)
	rTextX := rightX + gut
	rTextW := max(1, rightW-gut)

	drawPane := func(row *git.DiffRow, paneX, paneW, textX, textW int, isLeft bool, yy int, f *diffFile, isCursor bool) int {
		if row == nil {
			c.Fill(paneX, yy, paneW, 1, th.EditorBg)
			c.Fill(paneX, yy, min(gut, paneW), 1, th.EditorBg)
			return 1
		}
		rowBg, gutterBg, textBase, gutterNo, signSt := diffRowStyles(a, s, row.Kind)
		text := row.NewText
		side := byte('n')
		lineNo := row.NewNo
		if isLeft || row.Kind == git.DiffDelete {
			text = row.OldText
			side = 'o'
			lineNo = row.OldNo
			if !isLeft {
				// A deletion should not appear on the new side.
				side = 'n'
			}
		}
		runes := []rune(text)
		var segs [][2]int
		if s.wordWrap {
			segs = wrapDiffRuneRanges(runes, textW, diffTabWidth)
		} else {
			segs = [][2]int{{0, len(runes)}}
		}
		for si, seg := range segs {
			if yy >= r.Y+r.H {
				break
			}
			c.Fill(paneX, yy, paneW, 1, tcell.StyleDefault.Background(rowBg))
			if gutterBg != rowBg {
				c.Fill(paneX, yy, min(gut, paneW), 1, tcell.StyleDefault.Background(gutterBg))
			}
			activeCursor := isCursor && si == 0
			if activeCursor {
				c.Set(paneX, yy, glyphTabAccent, th.TabAccent.Background(gutterBg))
			}
			numSt := gutterNo.Background(gutterBg)
			if row.Kind != git.DiffGap && si == 0 {
				no := row.NewNo
				if isLeft {
					no = row.OldNo
				}
				if no > 0 {
					ns := itoa(no)
					c.Put(paneX+gut-1-len(ns), yy, len(ns), ns, numSt)
				}
				sign := " "
				ss := signSt.Background(gutterBg)
				switch row.Kind {
				case git.DiffAdd:
					if s.signs {
						sign = "+"
						if !s.signsColor {
							ss = gutterNo.Background(gutterBg)
						}
					}
				case git.DiffDelete:
					if s.signs {
						sign = "-"
						if !s.signsColor {
							ss = gutterNo.Background(gutterBg)
						}
					}
				}
				c.Set(paneX+1, yy, sign, ss)
			}
			if isLeft {
				// Left pane is read-only; no editable cursor.
				a.drawDiffRunes(c, t, s, f, *row, runes, seg, textX, yy, textW, rowBg, textBase, side, lineNo, focused && s.leftFocus, false)
			} else {
				a.drawDiffRunes(c, t, s, f, *row, runes, seg, textX, yy, textW, rowBg, textBase, side, lineNo, focused && !s.leftFocus, activeCursor)
			}
			yy++
		}
		if len(segs) == 0 {
			return 1
		}
		return len(segs)
	}

	for i := s.top; i < len(s.display) && *y < r.Y+r.H; i++ {
		d := s.display[i]
		yy := *y
		isCursor := i == s.cursor && focused && a.focus == focusEditor
		switch d.kind {
		case 'H':
			c.Fill(r.X, yy, r.W, 1, tcell.StyleDefault.Background(th.Mantle))
			c.Put(r.X+2, yy, max(0, r.W-4), ui.Fit(d.text, max(0, r.W-4)), th.BlameAuthor.Background(th.Mantle))
			*y = yy + 1
		case 'T':
			a.drawDiffToolbar(c, r, s, yy)
			*y = yy + 1
		case 'F':
			a.drawDiffHeaderRow(c, r, s, d, yy, d.controlIdx)
			b := Rect{X: r.X, Y: yy, W: r.W, H: 1}
			s.rowRects = append(s.rowRects, diffRowRect{y: yy, h: 1, rowIdx: i, rect: b})
			*y = yy + 1
		case 'B':
			c.Fill(r.X, yy, r.W, 1, th.DiffGap.Background(th.Mantle))
			c.Put(r.X+2, yy, max(0, r.W-4), ui.Fit(d.text, max(0, r.W-4)), th.PopupMuted.Background(th.Mantle))
			*y = yy + 1
		case 'G':
			a.drawDiffGapRow(c, r, s, d, i, yy, r.X+2, max(0, r.W-4))
			b := Rect{X: r.X, Y: yy, W: r.W, H: 1}
			s.rowRects = append(s.rowRects, diffRowRect{y: yy, h: 1, rowIdx: i, rect: b})
			*y = yy + 1
		case 'D':
			f := s.files[d.fileIdx]
			// Divider between panes.
			c.Set(r.X+leftW, yy, "│", th.TabSeparator.Background(th.EditorBg.GetBackground()))
			startY := yy
			hL := drawPane(d.left, r.X, leftW, lTextX, lTextW, true, yy, f, isCursor && s.leftFocus)
			hR := drawPane(d.right, rightX, rightW, rTextX, rTextW, false, yy, f, isCursor && !s.leftFocus)
			h := max(hL, hR)
			if h < 1 {
				h = 1
			}
			// If one side wrapped more rows, blank the remainder.
			for k := min(hL, hR); k < h && yy+k < r.Y+r.H; k++ {
				c.Fill(r.X+leftW, yy+k, 1, 1, th.EditorBg)
			}
			b := Rect{X: r.X, Y: startY, W: r.W, H: h}
			s.rowRects = append(s.rowRects, diffRowRect{y: startY, h: h, rowIdx: i, rect: b})
			*y = yy + h
		default:
			*y = yy + 1
		}
	}
}

func (a *App) drawDiffScrollbar(c *ui.Canvas, r Rect, s *diffState) {
	if r.W < 4 {
		return
	}
	sbX := r.X + r.W - 1
	th := a.th
	total := len(s.display)
	if total <= 0 {
		return
	}
	// Draw the track in the last column always (diff views reserve it).
	trackStyle := th.EditorBg.Background(th.Mantle)
	for yy := r.Y; yy < r.Y+r.H; yy++ {
		c.Set(sbX, yy, " ", trackStyle)
	}
	s.scrollRect = Rect{X: sbX, Y: r.Y, W: 1, H: r.H}
	if total <= r.H {
		return
	}
	thumbH := max(1, r.H*r.H/total)
	thumbTop := clampInt(int(float64(s.top)*float64(r.H-thumbH)/float64(max(1, total-r.H))+0.5), 0, r.H-thumbH)
	thumbSt := th.TabPillMuted.Background(th.Mantle)
	for k := 0; k < thumbH; k++ {
		c.Set(sbX, r.Y+thumbTop+k, "█", thumbSt)
	}
	if !a.cfg.Editor.DiffScrollbarGitMarks {
		return
	}
	blocks := []string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}
	for i, d := range s.display {
		if d.kind != 'D' {
			continue
		}
		isAdd, isDel := false, false
		check := func(rr *git.DiffRow) {
			if rr == nil {
				return
			}
			if rr.Kind == git.DiffAdd {
				isAdd = true
			} else if rr.Kind == git.DiffDelete {
				isDel = true
			}
		}
		check(&d.row)
		check(d.left)
		check(d.right)
		if !isAdd && !isDel {
			continue
		}
		st := th.GitDeleted
		if isAdd && !isDel {
			st = th.GitAdded
		} else if isAdd && isDel {
			st = th.GitModified
		}
		pos := float64(i) / float64(total) * float64(r.H)
		row := clampInt(int(pos), 0, r.H-1)
		sub := clampInt(int((pos-float64(row))*8), 0, 7)
		ms := st.Background(th.Mantle)
		c.Set(sbX, r.Y+row, blocks[sub], ms)
		s.scrollMarks = append(s.scrollMarks, scrollMark{Y: r.Y + row, Line: i, Style: ms})
	}
}

func (a *App) diffOldHighlighter(f *diffFile) *syntax.Highlighter {
	if f == nil {
		return nil
	}
	if f.synBase == nil {
		return nil
	}
	return f.synBase
}

func (a *App) diffNewHighlighter(f *diffFile) *syntax.Highlighter {
	if f == nil {
		return nil
	}
	if f.synCur == nil {
		return nil
	}
	return f.synCur
}

var _ = strings.TrimSpace
