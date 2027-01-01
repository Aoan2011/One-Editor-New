package app

import (
	"sort"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/git"
	"github.com/one-editor-new/one-editor-new/internal/syntax"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// bracketColorsFor returns the cached bracket depth map for t, recomputing it
// when the document version changed.
func (a *App) bracketColorsFor(t *Tab) [][]editor.BracketHit {
	v := t.Buf.Doc.Version
	if t.bracketHits != nil && t.bracketVersion == v {
		return t.bracketHits
	}
	hits := editor.ColorizeBrackets(t.Buf.Doc.Lines)
	t.bracketVersion = v
	t.bracketHits = hits
	return hits
}

// drawEditor paints one editor view: gutter, folded and soft-wrapped lines,
// selections of every cursor, search/bracket/link highlights and secondary
// carets. focused is true for the active editor group, whose geometry is
// recorded for mouse handling and cursor placement.
func (a *App) drawEditor(c *ui.Canvas, t *Tab, r Rect, focused bool) {
	th := a.th
	if focused {
		a.geom.editorX, a.geom.editorY, a.geom.editorW, a.geom.editorH = r.X, r.Y, r.W, r.H
	}
	if t == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	if t.Term != nil {
		a.drawTerminalContent(c, t.Term, r, focused && a.focus == focusEditor, a.termPaddingFor(t.Term), focused && a.focus == focusEditor)
		return
	}
	if t.Diff != nil {
		a.drawDiffEditor(c, t, r, focused)
		return
	}
	if t.Merge != nil {
		a.drawMergeEditor(c, t, r, focused)
		return
	}
	if tabIsMarkdown(t) && t.Preview {
		a.drawMarkdownPreview(c, t, r, focused)
		return
	}
	b := t.Buf
	total := b.LineCount()
	numW := 0
	if a.cfg.ShowLineNumbers {
		numW = max(2, len(itoa(total)))
	}
	// Gutter layout follows ttt editor.gutterStyle widths:
	//   minimal  = digits + 1          (line numbers only, no markers)
	//   compact  = digits + 3          (marker + sign, then number)
	//   extended = digits + 5          (marker + sign + fold column, then number)
	gStyle := a.cfg.GutterStyle
	if gStyle != "minimal" && gStyle != "compact" && gStyle != "extended" {
		gStyle = "compact"
	}
	gutterW, numStart := 0, 0
	switch gStyle {
	case "minimal":
		if a.cfg.ShowLineNumbers {
			gutterW, numStart = numW+1, 0
		}
	case "extended":
		numStart = 4
		if a.cfg.ShowLineNumbers {
			gutterW = numW + 5
		} else {
			gutterW = 4
		}
	default: // compact
		numStart = 2
		if a.cfg.ShowLineNumbers {
			gutterW = numW + 3
		} else {
			gutterW = 2
		}
	}
	markers := gStyle != "minimal"
	syntaxOn := a.cfg.SyntaxHighlightOn()
	if focused {
		a.geom.gutterW = gutterW
		a.geom.editorScrollRect = Rect{}
		a.geom.editorScrollMarks = a.geom.editorScrollMarks[:0]
	}
	sbW := 0
	if total > r.H {
		sbW = 1
	}
	textX := r.X + gutterW
	textW := r.W - gutterW - sbW
	if textW < 1 {
		textW = 1
	}
	cur := b.Cursor
	if syntaxOn && t.Syn != nil {
		t.Syn.Sync(b.Doc.Lines, b.Doc.Version)
	}
	tabW := b.TabSize
	if tabW <= 0 {
		tabW = 4
	}
	wrap := a.wrapFor(t, textW, tabW)
	if wrap != nil {
		t.Left = 0
		a.ensureVisibleWrapped(t, r.H)
	} else {
		a.ensureVisible(t, r.H)
		if cur.Col < t.Left {
			t.Left = cur.Col
		}
		if cur.Col >= t.Left+textW {
			t.Left = cur.Col - textW + 1
		}
		if t.Left < 0 {
			t.Left = 0
		}
		// Account for virtual inlay-hint cells before the caret so it never
		// lands under a hint or past the right edge.
		if extra := a.inlayCellWidthBefore(t, cur.Line, cur.Col); extra > 0 && cur.Col-t.Left+extra >= textW {
			t.Left = cur.Col - textW + 1 + extra
			if t.Left < 0 {
				t.Left = 0
			}
		}
	}
	spans := b.Selections()
	selBg := th.Selection.GetBackground()
	diagSev := map[int]int{}
	for _, d := range t.Diags {
		if d.Line < 0 || d.Line >= total {
			continue
		}
		if c, ok := diagSev[d.Line]; !ok || d.Severity < c {
			diagSev[d.Line] = d.Severity
		}
	}
	// Bracket matching highlight when the editor is focused and no overlay
	// covers the buffer.
	var bpos [2]core.Pos
	hasBracket := false
	if focused && a.focus == focusEditor && a.findBar == nil && a.comp == nil {
		if m := b.MatchBracketAt(cur); m.OK {
			bpos = [2]core.Pos{m.Open, m.Close}
			hasBracket = true
		}
	}
	var bracketHits [][]editor.BracketHit
	if a.cfg.BracketPairColorization {
		bracketHits = a.bracketColorsFor(t)
	}
	showGuides := a.cfg.ShowIndentGuides
	left := t.Left
	if wrap != nil {
		left = 0
	}
	diagSpans := diagnosticSpansByLine(t)
	recordInlay := focused && a.ActiveTab() == t && a.focus == focusEditor
	inlayByLine := map[int][]inlayDrawHint{}
	if wrap == nil && len(t.inlayHints) > 0 {
		lines := t.Buf.Doc.Lines
		for idx, e := range t.inlayHints {
			rc := inlayHintRuneCol(lines, e.Hint)
			if rc < 0 || a.inlayHintHiddenAt(t, e.Hint.Position.Line, rc) {
				continue
			}
			label := inlayHintDisplayLabel(e.Hint)
			w := ui.Width(label)
			if w <= 0 {
				continue
			}
			inlayByLine[e.Hint.Position.Line] = append(inlayByLine[e.Hint.Position.Line], inlayDrawHint{
				Index: idx, RuneCol: rc, Width: w, Text: label,
			})
		}
		for lineIdx := range inlayByLine {
			list := inlayByLine[lineIdx]
			sort.SliceStable(list, func(i, j int) bool {
				if list[i].RuneCol != list[j].RuneCol {
					return list[i].RuneCol < list[j].RuneCol
				}
				return list[i].Index < list[j].Index
			})
		}
	}

	nextLine := t.Top
	for visRow := 0; visRow < r.H; visRow++ {
		var lineIdx int
		var seg ui.WrapSegment
		var firstRow, lastRow bool
		if wrap != nil {
			vr := t.Top + visRow
			if vr >= wrap.totalRows {
				break
			}
			lineIdx = wrap.lineAtRow[vr]
			seg = wrap.segAtRow[vr]
			li := wrap.lines[lineIdx]
			firstRow = vr == li.startRow
			lastRow = vr == li.startRow+len(li.segs)-1
		} else {
			for nextLine < total && b.IsHidden(nextLine) {
				nextLine++
			}
			if nextLine >= total {
				break
			}
			lineIdx = nextLine
			nextLine++
			firstRow, lastRow = true, true
			runes := []rune(b.Doc.Lines[lineIdx])
			seg = ui.WrapSegment{Start: 0, End: len(runes)}
		}
		y := r.Y + visRow
		isCur := lineIdx == cur.Line && focused && a.focus == focusEditor
		rowBg := th.BaseBg
		rowStyle := th.EditorBg
		if isCur {
			rowBg = th.ActiveLineBg
			rowStyle = th.ActiveLineStyle
		}
		c.Fill(r.X, y, r.W, 1, rowStyle)

		if firstRow {
			if markers {
				// Git gutter bar.
				if t.HasGit && a.cfg.Editor.GitGutterOn() {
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
				// Extended gutter adds a fold column between signs and numbers.
				if gStyle == "extended" {
					if b.FoldStartAt(lineIdx) {
						chev := glyphChevDown
						if _, folded := b.FoldedRange(lineIdx); folded {
							chev = glyphChevRight
						}
						c.Set(r.X+2, y, chev, th.LineNumber.Background(rowBg))
					}
				}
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
				c.Put(r.X+numStart+numW-ui.Width(digits), y, numW, digits, numStyle)
			}
		} else if a.cfg.ShowLineNumbers {
			// Wrapped continuation rows carry a small marker instead of a
			// repeated line number.
			c.Put(r.X+numStart, y, numW, ui.Fit("↪", numW), th.LineNumber.Background(rowBg))
		}

		line := b.Doc.Lines[lineIdx]
		runes := []rune(line)
		lineLen := len(runes)
		var synSpans []syntax.Span
		if syntaxOn && t.Syn != nil {
			synSpans = t.Syn.Spans(lineIdx, line)
		}
		leadW := indentWidth(line, tabW)
		guideStyle := th.IndentGuide.Background(rowBg)
		if isCur {
			guideStyle = th.IndentGuideActive.Background(rowBg)
		}

		// Selection flags per rune for every cursor's selection.
		var selRune []bool
		contSel := false
		for _, sp := range spans {
			if lineIdx < sp.Start.Line || lineIdx > sp.End.Line {
				continue
			}
			if lineIdx < sp.End.Line {
				if lineIdx > sp.Start.Line || sp.Start.Col <= lineLen {
					contSel = true
				}
			}
			lo := 0
			if lineIdx == sp.Start.Line {
				lo = sp.Start.Col
			}
			hi := lineLen + 1
			if lineIdx == sp.End.Line {
				hi = sp.End.Col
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
		lineMatches, curMatch, hasCurMatch := a.lineMatchesFor(lineIdx)
		var diagLine []diagnosticSpan
		if diagSpans != nil {
			diagLine = diagSpans[lineIdx]
		}
		var depthAt map[int]int
		if len(bracketHits) > lineIdx && len(bracketHits[lineIdx]) > 0 {
			depthAt = make(map[int]int, len(bracketHits[lineIdx]))
			for _, h := range bracketHits[lineIdx] {
				depthAt[h.Col] = h.Depth
			}
		}
		linkL, linkR := -1, -1
		if lh := a.linkHover; lh != nil && lh.line == lineIdx {
			linkL, linkR = lh.start, lh.end
		}
		// links.native: expose web URLs as OSC 8 hyperlinks so the terminal
		// handles hover/click; file references keep their in-editor handling.
		var nativeURLs []editor.Link
		if a.cfg.LinksNativeOn() {
			for _, nl := range editor.DetectLinks(line) {
				if nl.Kind == editor.LinkURL {
					nativeURLs = append(nativeURLs, nl)
				}
			}
		}

		rowStart, rowEnd := seg.Start, seg.End
		if rowStart < 0 {
			rowStart = 0
		}
		if rowEnd > lineLen {
			rowEnd = lineLen
		}
		if wrap == nil {
			rowStart, rowEnd = 0, lineLen
		}
		spanIdx := 0
		for spanIdx < len(synSpans) && synSpans[spanIdx].End <= rowStart {
			spanIdx++
		}
		gcolBase := 0
		if wrap != nil && seg.Start > 0 {
			gcolBase = ui.DisplayWidth(string(runes[:min(seg.Start, lineLen)]), tabW, 0)
		}
		vcol := 0
		hintsAt := inlayByLine[lineIdx]
		if wrap != nil {
			hintsAt = nil
		}
		hintIdx := 0
		drawHintsAt := func(col int) {
			for hintIdx < len(hintsAt) && hintsAt[hintIdx].RuneCol <= col {
				h := hintsAt[hintIdx]
				hintIdx++
				if h.RuneCol != col {
					continue
				}
				startSX := textX + vcol - left
				style := th.PopupMuted.Background(rowBg).Italic(true)
				for _, hr := range []rune(h.Text) {
					w := ui.Width(string(hr))
					if w < 1 {
						w = 1
					}
					if vcol+w <= left {
						vcol += w
						continue
					}
					hsx := textX + vcol - left
					if hsx < textX+textW {
						if hsx >= textX {
							c.Put(hsx, y, max(1, textW-(hsx-textX)), string(hr), style)
						}
						vcol += w
						continue
					}
					vcol += w
				}
				endSX := textX + vcol - left
				if recordInlay {
					visStart := max(startSX, textX)
					visEnd := min(endSX, textX+textW)
					if visEnd > visStart {
						a.geom.inlayHints = append(a.geom.inlayHints, inlayHintHit{
							Line: lineIdx, Index: h.Index,
							Rect: Rect{X: visStart, Y: y, W: visEnd - visStart, H: 1},
						})
					}
				}
			}
		}
		for ri := rowStart; ri < rowEnd; ri++ {
			drawHintsAt(ri)
			rr := runes[ri]
			isTab := rr == '\t'
			w := 1
			if isTab {
				w = tabW - vcol%tabW
				if w < 1 {
					w = 1
				}
			} else {
				w = ui.Width(string(rr))
				if w < 1 {
					w = 1
				}
			}
			if vcol+w <= left {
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
			for _, nl := range nativeURLs {
				if ri >= nl.Start && ri < nl.End {
					st = st.Url(nl.Text)
					break
				}
			}
			selected := selRune != nil && ri < len(selRune) && selRune[ri]
			if selected {
				st = st.Background(selBg)
			}
			for _, m := range lineMatches {
				if ri >= m.Start && ri < m.End {
					st = th.SearchMatch
					if hasCurMatch && ri >= curMatch.Start && ri < curMatch.End {
						st = th.SearchMatch.Bold(true).Underline(true)
					}
					break
				}
			}
			if hasBracket && ((lineIdx == bpos[0].Line && ri == bpos[0].Col) || (lineIdx == bpos[1].Line && ri == bpos[1].Col)) {
				st = th.SearchMatch.Bold(true)
			}
			if d, ok := depthAt[ri]; ok {
				st = bracketDepthStyle(d).Background(rowBg)
				if selected {
					st = st.Background(selBg)
				}
			}
			if ri >= linkL && ri < linkR {
				st = st.Underline(true)
			}
			if sev, ok := diagnosticSeverityAt(diagLine, ri); ok {
				ds := diagnosticStyle(th, sev)
				st = st.Foreground(ds.GetForeground()).Underline(true)
				if selected {
					st = st.Background(selBg)
				}
			}
			sx := textX + vcol - left
			if sx >= textX+textW {
				break
			}
			if sx < textX {
				vcol += w
				continue
			}
			gcol := gcolBase + vcol
			if isTab {
				for k := 0; k < w; k++ {
					col := vcol + k
					if col < left {
						continue
					}
					px := textX + col - left
					if px >= textX+textW {
						break
					}
					gc := gcol + k
					if showGuides && gc < leadW && gc%tabW == 0 && !selected {
						c.Set(px, y, "│", guideStyle)
					} else {
						c.Set(px, y, " ", st)
					}
				}
			} else if showGuides && rr == ' ' && gcol < leadW && gcol%tabW == 0 && !selected {
				c.Set(sx, y, "│", guideStyle)
			} else {
				c.Put(sx, y, max(1, textW-(sx-textX)), string(rr), st)
			}
			vcol += w
		}
		if wrap == nil && len(hintsAt) > 0 {
			drawHintsAt(lineLen)
		}
		// When a selection continues below this line, its newline is
		// selected too: paint the rest of the last visual row.
		if contSel && lastRow {
			rowVW := seg.Col
			if wrap == nil {
				rowVW = indentWidth(line, tabW)
				for _, rr := range runes {
					if rr == '\t' {
						rowVW += tabW - rowVW%tabW
					} else {
						rowVW += max(1, ui.Width(string(rr)))
					}
				}
			}
			if a.cfg.FullLineSelection {
				for col := max(rowVW, left); col < left+textW; col++ {
					c.Set(textX+col-left, y, " ", th.Selection)
				}
			} else {
				// Default: highlight one cell for the selected line break.
				if col := max(rowVW, left); col < left+textW {
					c.Set(textX+col-left, y, " ", th.Selection)
				}
			}
		}
		// Fold placeholder after the folded header's last visual row.
		if lastRow {
			if summary := b.FoldSummary(lineIdx); summary != "" {
				endW := seg.Col
				if wrap == nil {
					endW = indentWidth(line, tabW)
					for _, rr := range runes {
						if rr == '\t' {
							endW += tabW - endW%tabW
						} else {
							endW += max(1, ui.Width(string(rr)))
						}
					}
				}
				px := textX + endW + 1 - left
				if px >= textX && px < textX+textW {
					c.Put(px, y, textW-(px-textX), " "+summary, th.PopupMuted.Background(rowBg))
				}
			}
		}
	}

	// Editor scrollbar with optional git change marks (editor.scrollbarGitMarks).
	if sbW == 1 {
		sbX := r.X + r.W - 1
		trackBg := th.Mantle
		trackStyle := th.EditorBg.Background(trackBg)
		for y := r.Y; y < r.Y+r.H; y++ {
			c.Set(sbX, y, " ", trackStyle)
		}
		totalRows := total
		topRow := t.Top
		if wrap != nil {
			totalRows = wrap.totalRows
		}
		if totalRows < 1 {
			totalRows = 1
		}
		thumbH := max(1, r.H*r.H/totalRows)
		if thumbH > r.H {
			thumbH = r.H
		}
		maxTop := max(1, totalRows-r.H)
		thumbSt := th.TabPillMuted.Background(trackBg)
		thumbTop := 0
		if totalRows > r.H {
			thumbTop = clampInt(int(float64(topRow)*float64(r.H-thumbH)/float64(max(1, totalRows-r.H))+0.5), 0, r.H-thumbH)
			_ = maxTop
			for k := 0; k < thumbH; k++ {
				c.Set(sbX, r.Y+thumbTop+k, "█", thumbSt)
			}
		}
		if focused {
			a.geom.editorScrollRect = Rect{X: sbX, Y: r.Y, W: 1, H: r.H}
		}
		if t.HasGit && a.cfg.Editor.ScrollbarGitMarksOn() && a.cfg.Editor.GitGutterOn() {
			blocks := []string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}
			addMark := func(line int, st tcell.Style) {
				if total < 1 {
					return
				}
				frac := (float64(line) + 0.5) / float64(total)
				pos := frac * float64(r.H)
				row := clampInt(int(pos), 0, r.H-1)
				sub := clampInt(int((pos-float64(row))*8), 0, 7)
				if sub == 0 && pos-float64(row) < 0.125 {
					// Still measurable for hit testing.
				}
				ms := st.Background(trackBg)
				c.Set(sbX, r.Y+row, blocks[sub], ms)
				mark := scrollMark{Y: r.Y + row, Line: line, Style: ms}
				if focused {
					a.geom.editorScrollMarks = append(a.geom.editorScrollMarks, mark)
				}
			}
			for idx, mk := range t.GitDiff.Marks {
				switch mk {
				case git.MarkAdded:
					addMark(idx, th.GitAdded)
				case git.MarkModified:
					addMark(idx, th.GitModified)
				}
			}
			for idx := range t.GitDiff.DeletedAfter {
				line := idx + 1
				if line < 0 {
					line = 0
				}
				if line >= total {
					line = total - 1
				}
				addMark(line, th.GitDeleted)
			}
		}
	}

	// Secondary carets are overlaid at their mapped screen positions (works
	// for wrapped and non-wrapped views alike).
	carets := b.Carets()
	if len(carets) > 1 {
		for _, p := range carets[1:] {
			sx, sy := a.bufferScreenPos(t, p)
			if sy < r.Y || sy >= r.Y+r.H || sx < textX || sx >= textX+textW {
				continue
			}
			c.Set(sx, sy, "▏", th.PopupKey)
		}
	}
}

var _ = tcell.StyleDefault
