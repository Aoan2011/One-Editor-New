package app

import (
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// mergeEnsureSources rebuilds the full-file projections shown in the Incoming
// (side 0) and Current (side 1) source panes.
func (a *App) mergeEnsureSources(m *mergeState) {
	for side := 0; side < 2; side++ {
		var lines []string
		var owners []int
		starts := make([]int, len(m.blocks))
		for i, b := range m.blocks {
			if i < len(m.plainSegs) {
				for _, ln := range m.plainSegs[i] {
					lines = append(lines, ln)
					owners = append(owners, -1)
				}
			}
			starts[i] = len(lines)
			var sideLines []string
			if side == 0 {
				sideLines = b.incoming
			} else {
				sideLines = b.current
			}
			if len(sideLines) == 0 {
				lines = append(lines, "")
				owners = append(owners, i)
				continue
			}
			for _, ln := range sideLines {
				lines = append(lines, ln)
				owners = append(owners, i)
			}
		}
		if len(m.plainSegs) > len(m.blocks) {
			for _, ln := range m.plainSegs[len(m.blocks)] {
				lines = append(lines, ln)
				owners = append(owners, -1)
			}
		}
		m.srcLines[side] = lines
		m.srcOwners[side] = owners
		m.srcBlockStart[side] = starts
	}
}

func mergeScrollEnsure(top *int, target, height, total int) {
	if height < 1 {
		height = 1
	}
	if target < *top {
		*top = target
	}
	if target >= *top+height {
		*top = target - height + 1
	}
	if *top < 0 {
		*top = 0
	}
	if maxTop := max(0, total-height); *top > maxTop {
		*top = maxTop
	}
}

func mergeDrawTextLine(c *ui.Canvas, x, y, w int, text string, st tcell.Style) {
	if w <= 0 {
		return
	}
	c.Put(x, y, w, ui.Fit(text, w), st)
}

// drawMergeEditor paints the merge view (Text, Two Column or Three Column).
func (a *App) drawMergeEditor(c *ui.Canvas, t *Tab, r Rect, focused bool) {
	th := a.th
	m := t.Merge
	if m == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	if focused {
		a.geom.editorX, a.geom.editorY, a.geom.editorW, a.geom.editorH = r.X, r.Y, r.W, r.H
		a.geom.editorScrollRect = Rect{}
		a.geom.editorScrollMarks = a.geom.editorScrollMarks[:0]
	}
	m.hits = m.hits[:0]
	m.contentRect = r
	m.cursorValid = false
	m.srcRects = [2]Rect{}
	m.resRect = Rect{}
	m.textRect = Rect{}
	c.Fill(r.X, r.Y, r.W, r.H, th.EditorBg)
	a.mergeEnsureSources(m)
	if len(m.blocks) == 0 {
		c.Put(r.X+2, r.Y, max(0, r.W-4), "No conflicts remain — use Finish to save and stage.", th.Muted)
		if a.findBar == nil {
			a.drawMergeToolbar(c, t, m, r)
		}
		return
	}
	pos := a.cfg.Editor.MergeToolbarPosition
	toolbarTop := pos == "top-left" || pos == "top-right"
	top := r.Y
	h := r.H
	if toolbarTop {
		top++
		h--
	} else {
		h--
	}
	if h < 2 {
		h = max(1, r.H)
	}
	area := Rect{X: r.X, Y: top, W: r.W, H: h}
	switch m.view {
	case mergeViewText:
		a.drawMergeText(c, t, m, area, focused)
	case mergeViewThree:
		a.drawMergeThree(c, t, m, area, focused)
	default:
		a.drawMergeTwo(c, t, m, area, focused)
	}
	if a.findBar == nil {
		a.drawMergeToolbar(c, t, m, r)
	}
}

func (a *App) drawMergeToolbar(c *ui.Canvas, t *Tab, m *mergeState, r Rect) {
	th := a.th
	pos := a.cfg.Editor.MergeToolbarPosition
	if pos == "" {
		pos = "top-right"
	}
	y := r.Y
	if strings.HasPrefix(pos, "bottom") {
		y = r.Y + r.H - 1
	}
	type btn struct {
		label  string
		action string
		st     tcell.Style
		w      int
	}
	btns := []btn{
		{" View ▾ ", "viewBtn", th.PopupSelected, 0},
		{" ↶ ", "resetBtn", th.PopupKey, 0},
		{" ✓ Finish ", "finishBtn", th.ModeInsert, 0},
		{" ⋮ ", "moreBtn", th.PopupKey, 0},
	}
	total := 0
	for i := range btns {
		btns[i].w = ui.Width(btns[i].label)
		total += btns[i].w + 1
	}
	x := r.X + 1
	if strings.HasSuffix(pos, "right") {
		x = r.X + max(0, r.W-total-1)
	}
	for _, b := range btns {
		if x+b.w > r.X+r.W {
			break
		}
		c.Put(x, y, b.w, b.label, b.st)
		m.hits = append(m.hits, mergeHit{
			rect:   Rect{X: x, Y: y, W: b.w, H: 1},
			action: b.action,
			block:  -1,
			side:   -1,
			label:  strings.TrimSpace(b.label),
		})
		x += b.w + 1
	}
}

func mergeSideCheck(b *mergeBlock, side int) bool {
	if side == 0 {
		return b.selIncoming
	}
	return b.selCurrent
}

// drawSourcePane renders one full-file source projection (Incoming or Current).
func (a *App) drawSourcePane(c *ui.Canvas, m *mergeState, side int, rect Rect, focused bool, title string, checked bool) {
	th := a.th
	if rect.H < 1 || rect.W < 4 {
		return
	}
	// Header row with the accept-all checkbox beside Incoming/Current.
	hdrSt := th.SidebarHeader.Background(th.Mantle)
	if focused && m.focus == side {
		hdrSt = th.SidebarSelected.Background(th.Surface)
	}
	c.Fill(rect.X, rect.Y, rect.W, 1, hdrSt)
	box := "☐"
	if checked {
		box = "☑"
	}
	label := box + " " + title
	c.Put(rect.X+1, rect.Y, max(0, rect.W-2), ui.Fit(label, max(0, rect.W-2)), hdrSt)
	m.hits = append(m.hits, mergeHit{
		rect:   Rect{X: rect.X, Y: rect.Y, W: max(1, rect.W), H: 1},
		action: "acceptAll",
		block:  -1,
		side:   side,
		label:  title,
	})
	body := Rect{X: rect.X, Y: rect.Y + 1, W: rect.W, H: rect.H - 1}
	if side == 0 {
		m.srcRects[0] = body
	} else {
		m.srcRects[1] = body
	}
	if body.H < 1 {
		return
	}
	lines := m.srcLines[side]
	owners := m.srcOwners[side]
	gut := 4
	m.srcGutterW = gut
	// Keep the current conflict visible.
	target := 0
	if m.cur >= 0 && m.cur < len(m.srcBlockStart[side]) {
		target = m.srcBlockStart[side][m.cur]
	}
	mergeScrollEnsure(&m.srcTop, target, body.H, len(lines))
	defaultBg := th.EditorBg.GetBackground()
	blockBg := th.DiffIncomingBg.GetBackground()
	if side == 1 {
		blockBg = th.DiffCurrentBg.GetBackground()
	}
	// Vertical separator on the right edge.
	sepX := rect.X + rect.W - 1
	row := 0
	for y := body.Y; y < body.Y+body.H; y++ {
		idx := m.srcTop + row
		row++
		if idx < 0 || idx >= len(lines) {
			c.Fill(body.X, y, body.W, 1, th.EditorBg)
			c.Set(sepX, y, "│", th.TabSeparator.Background(defaultBg))
			continue
		}
		owner := owners[idx]
		bg := defaultBg
		if owner >= 0 {
			bg = blockBg
		}
		c.Fill(body.X, y, body.W, 1, tcell.StyleDefault.Background(bg))
		// Conflict checkbox at the start of each block's first line.
		boxCell := " "
		boxSt := th.Muted.Background(bg)
		if owner >= 0 {
			first := idx == m.srcBlockStart[side][owner]
			if first {
				if mergeSideCheck(m.blocks[owner], side) {
					boxCell = "☑"
					if side == 0 {
						boxSt = th.DiffIncomingFg.Background(bg)
					} else {
						boxSt = th.DiffCurrentFg.Background(bg)
					}
				} else {
					boxCell = "☐"
				}
			}
		}
		c.Set(body.X+1, y, boxCell, boxSt)
		if owner >= 0 {
			// Highlight the source block text with its accent foreground.
			st := th.EditorBg
			if side == 0 {
				st = th.DiffIncomingFg
			} else {
				st = th.DiffCurrentFg
			}
			st = tcell.StyleDefault.Background(bg)
			textX := body.X + gut
			mergeDrawTextLine(c, textX, y, max(0, body.W-gut-1), lines[idx], st)
		} else {
			mergeDrawTextLine(c, body.X+gut, y, max(0, body.W-gut-1), lines[idx], th.EditorBg.Background(bg))
		}
		c.Set(sepX, y, "│", th.TabSeparator.Background(bg))
	}
}

// drawResultsPane renders the editable Results buffer and records its rect.
func (a *App) drawResultsPane(c *ui.Canvas, m *mergeState, rect Rect, focused bool, showHeader bool) {
	th := a.th
	if rect.H < 1 || rect.W < 4 {
		return
	}
	yStart := rect.Y
	if showHeader {
		a.drawMergeResultsHeader(c, m, rect, focused)
		yStart++
	}
	body := Rect{X: rect.X, Y: yStart, W: rect.W, H: rect.H - (yStart - rect.Y)}
	m.resRect = body
	if body.H < 1 {
		return
	}
	lines := m.previewLines
	curLine := m.resultBuf.Cursor.Line
	mergeScrollEnsure(&m.resTop, curLine, body.H, len(lines))
	gut := max(3, len(itoa(len(lines)))+2)
	m.resGutterW = gut
	textX := body.X + gut
	textW := max(1, body.W-gut-1)
	// Current conflict range tint.
	curStart, curEnd := -1, -1
	if m.cur >= 0 && m.cur < len(m.ranges) {
		curStart, curEnd = m.ranges[m.cur][0], m.ranges[m.cur][1]
	}
	for row := 0; row < body.H; row++ {
		y := body.Y + row
		idx := m.resTop + row
		if idx < 0 || idx >= len(lines) {
			c.Fill(body.X, y, body.W, 1, th.EditorBg)
			continue
		}
		bg := th.EditorBg.GetBackground()
		if idx >= curStart && idx < curEnd {
			bg = th.ActiveLineBg
		}
		st := th.EditorBg.Background(bg)
		c.Fill(body.X, y, body.W, 1, tcell.StyleDefault.Background(bg))
		num := itoa(idx + 1)
		c.Put(body.X+gut-1-len(num), y, len(num), num, th.LineNumber.Background(bg))
		line := lines[idx]
		c.Put(textX, y, textW, ui.Fit(line, textW), st)
		if focused && m.focus == 2 && idx == curLine {
			runes := []rune(line)
			col := clampInt(m.resultBuf.Cursor.Col, 0, len(runes))
			w := ui.DisplayWidth(string(runes[:col]), 4, 0)
			m.cursorX = textX + w
			m.cursorY = y
			m.cursorValid = m.cursorX < textX+textW
		}
	}
}

// drawMergeResultsHeader paints the reviewed count, conflict counter/arrows
// and Mark Resolved button at the top of the Results pane.
func (a *App) drawMergeResultsHeader(c *ui.Canvas, m *mergeState, rect Rect, focused bool) {
	th := a.th
	y := rect.Y
	bg := th.Mantle
	c.Fill(rect.X, y, rect.W, 1, tcell.StyleDefault.Background(th.Mantle))
	x := rect.X + 1
	put := func(text string, style tcell.Style) {
		w := ui.Width(text)
		if x+w > rect.X+rect.W {
			return
		}
		c.Put(x, y, w, text, style)
		x += w
	}
	title := "Results"
	if focused && m.focus == 2 {
		title = "Results*"
	}
	put(title, th.SidebarHeader.Background(bg))
	put("  ", tcell.StyleDefault.Background(bg))
	put(itoa(a.mergeReviewedCount(m))+"/"+itoa(len(m.blocks))+" reviewed", th.BlameAuthor.Background(bg))
	put("  ", tcell.StyleDefault.Background(bg))
	// Prev/next arrows.
	put("◀", th.PopupKey.Background(bg))
	m.hits = append(m.hits, mergeHit{rect: Rect{X: x - ui.Width("◀"), Y: y, W: ui.Width("◀"), H: 1}, action: "prev", block: -1, side: -1, label: "Previous conflict"})
	put(" ", tcell.StyleDefault.Background(bg))
	// Conflict counter (current/total) next to arrows.
	counter := itoa(m.cur+1) + "/" + itoa(len(m.blocks))
	put(counter, th.PopupText.Background(bg))
	put(" ", tcell.StyleDefault.Background(bg))
	put("▶", th.PopupKey.Background(bg))
	m.hits = append(m.hits, mergeHit{rect: Rect{X: x - ui.Width("▶"), Y: y, W: ui.Width("▶"), H: 1}, action: "next", block: -1, side: -1, label: "Next conflict"})
	put("  ", tcell.StyleDefault.Background(bg))
	// Mark Resolved button.
	label := " Mark Resolved "
	if m.cur >= 0 && m.cur < len(m.blocks) && m.blocks[m.cur].reviewed {
		label = " ✓ Resolved "
	}
	if x+ui.Width(label) <= rect.X+rect.W {
		bs := th.TabBar.Background(th.Surface)
		c.Put(x, y, ui.Width(label), label, bs)
		m.hits = append(m.hits, mergeHit{rect: Rect{X: x, Y: y, W: ui.Width(label), H: 1}, action: "markResolved", block: -1, side: -1, label: "Mark Resolved"})
	}
}

func (a *App) drawMergeTwo(c *ui.Canvas, t *Tab, m *mergeState, area Rect, focused bool) {
	th := a.th
	if area.H < 4 {
		area.H = 4
	}
	srcH := max(3, area.H*45/100)
	if srcH > area.H-2 {
		srcH = area.H - 2
	}
	leftW := (area.W - 1) / 2
	if leftW < 4 {
		leftW = max(1, area.W/2)
	}
	rightX := area.X + leftW + 1
	rightW := area.W - leftW - 1
	if rightW < 1 {
		rightW = 1
	}
	inTitle := "Incoming"
	if len(m.blocks) > 0 {
		if lbl := m.blocks[0].incomingLabel(); lbl != "" {
			inTitle += " " + lbl
		}
	}
	curTitle := "Current"
	if len(m.blocks) > 0 {
		if lbl := m.blocks[0].currentLabel(); lbl != "" {
			curTitle += " " + lbl
		}
	}
	// Accept-all checkbox "shows a check when all conflicts use that side".
	allIn, allCur := len(m.blocks) > 0, len(m.blocks) > 0
	for _, b := range m.blocks {
		if !b.selIncoming || b.neither || b.custom {
			allIn = false
		}
		if !b.selCurrent || b.neither || b.custom {
			allCur = false
		}
	}
	a.drawSourcePane(c, m, 0, Rect{X: area.X, Y: area.Y, W: leftW, H: srcH}, focused, inTitle, allIn)
	a.drawSourcePane(c, m, 1, Rect{X: rightX, Y: area.Y, W: rightW, H: srcH}, focused, curTitle, allCur)
	// Divider between source panes and results.
	divY := area.Y + srcH
	for y := area.Y; y < divY; y++ {
		c.Set(area.X+leftW, y, "│", th.TabSeparator.Background(th.EditorBg.GetBackground()))
	}
	c.Fill(area.X, divY, area.W, 1, tcell.StyleDefault.Background(th.Surface))
	// Results pane below the source panes.
	resRect := Rect{X: area.X, Y: divY, W: area.W, H: area.H - srcH}
	a.drawResultsPane(c, m, resRect, focused, true)
}

func (a *App) drawMergeThree(c *ui.Canvas, t *Tab, m *mergeState, area Rect, focused bool) {
	th := a.th
	colW := max(4, (area.W-2)/3)
	leftX := area.X
	midX := area.X + colW + 1
	rightX := midX + colW + 1
	rightW := area.W - (rightX - area.X)
	if rightW < 4 {
		rightW = 4
	}
	inTitle := "Incoming"
	curTitle := "Current"
	if len(m.blocks) > 0 {
		if lbl := m.blocks[0].incomingLabel(); lbl != "" {
			inTitle += " " + lbl
		}
		if lbl := m.blocks[0].currentLabel(); lbl != "" {
			curTitle += " " + lbl
		}
	}
	allIn, allCur := len(m.blocks) > 0, len(m.blocks) > 0
	for _, b := range m.blocks {
		if !b.selIncoming || b.neither || b.custom {
			allIn = false
		}
		if !b.selCurrent || b.neither || b.custom {
			allCur = false
		}
	}
	a.drawSourcePane(c, m, 0, Rect{X: leftX, Y: area.Y, W: colW, H: area.H}, focused, inTitle, allIn)
	a.drawResultsPane(c, m, Rect{X: midX, Y: area.Y, W: colW, H: area.H}, focused, true)
	a.drawSourcePane(c, m, 1, Rect{X: rightX, Y: area.Y, W: rightW, H: area.H}, focused, curTitle, allCur)
	for y := area.Y; y < area.Y+area.H; y++ {
		c.Set(area.X+colW, y, "│", th.TabSeparator.Background(th.EditorBg.GetBackground()))
		c.Set(midX+colW, y, "│", th.TabSeparator.Background(th.EditorBg.GetBackground()))
	}
}

// drawMergeText paints the inline Text view with Accept Current/Incoming
// buttons on conflict markers.
func (a *App) drawMergeText(c *ui.Canvas, t *Tab, m *mergeState, area Rect, focused bool) {
	th := a.th
	m.textRect = area
	type textRow struct {
		text   string
		style  tcell.Style
		btn    string
		action string
		block  int
	}
	var rows []textRow
	curMarker := th.DiffCurrentMarker
	inMarker := th.DiffIncomingMarker
	curBg := th.DiffCurrentBg.Background(th.DiffCurrentBg.GetBackground())
	inBg := th.DiffIncomingBg.Background(th.DiffIncomingBg.GetBackground())
	normal := th.EditorBg
	for i, b := range m.blocks {
		if i < len(m.plainSegs) {
			for _, ln := range m.plainSegs[i] {
				rows = append(rows, textRow{text: ln, style: normal, action: ""})
			}
		}
		curChecked := b.selCurrent && !b.neither && !b.custom
		inChecked := b.selIncoming && !b.neither && !b.custom
		curBtn := " Accept Current "
		if curChecked {
			curBtn = " ✓ Accept Current "
		}
		inBtn := " Accept Incoming "
		if inChecked {
			inBtn = " ✓ Accept Incoming "
		}
		rows = append(rows, textRow{text: b.startLn, style: curMarker, btn: curBtn, action: "acceptCurrent", block: i})
		for _, ln := range b.current {
			rows = append(rows, textRow{text: ln, style: curBg, action: ""})
		}
		rows = append(rows, textRow{text: b.sepLn, style: th.Muted, action: ""})
		for _, ln := range b.incoming {
			rows = append(rows, textRow{text: ln, style: inBg, action: ""})
		}
		rows = append(rows, textRow{text: b.endLn, style: inMarker, btn: inBtn, action: "acceptIncoming", block: i})
	}
	if len(m.plainSegs) > len(m.blocks) {
		for _, ln := range m.plainSegs[len(m.blocks)] {
			rows = append(rows, textRow{text: ln, style: normal, action: ""})
		}
	}
	if len(rows) == 0 {
		rows = append(rows, textRow{text: "", style: normal})
	}
	mergeScrollEnsure(&m.textTop, m.textTop, area.H, len(rows))
	gut := max(3, len(itoa(len(rows)))+2)
	for i := 0; i < area.H; i++ {
		idx := m.textTop + i
		y := area.Y + i
		if idx >= len(rows) {
			c.Fill(area.X, y, area.W, 1, th.EditorBg)
			continue
		}
		row := rows[idx]
		// Fill line background from the style's background when it's a
		// conflict accent, otherwise the editor background.
		bg := row.style.GetBackground()
		if bg == tcell.ColorDefault {
			bg = th.EditorBg.GetBackground()
		}
		c.Fill(area.X, y, area.W, 1, tcell.StyleDefault.Background(bg))
		num := itoa(idx + 1)
		c.Put(area.X+gut-1-len(num), y, len(num), num, th.LineNumber.Background(bg))
		textX := area.X + gut
		textW := max(1, area.W-gut-1)
		// Draw marker/text; buttons are appended after the text.
		c.Put(textX, y, textW, ui.Fit(row.text, textW), row.style.Background(bg))
		if row.btn != "" {
			bx := textX + ui.Width(row.text) + 2
			bw := ui.Width(row.btn)
			if bx+bw < area.X+area.W {
				bst := curBg
				if row.action == "acceptIncoming" {
					bst = inBg
				}
				bst = bst.Bold(true)
				c.Put(bx, y, bw, row.btn, bst)
				m.hits = append(m.hits, mergeHit{
					rect:   Rect{X: bx, Y: y, W: bw, H: 1},
					action: row.action,
					block:  row.block,
					side:   -1,
					label:  strings.TrimSpace(row.btn),
				})
			}
		}
	}
	// Scrollbar on the right edge.
	total := len(rows)
	if total > area.H && area.W > 4 {
		sbX := area.X + area.W - 1
		thumbH := max(1, area.H*area.H/total)
		top := clampInt(m.textTop, 0, max(0, total-area.H))
		thumbTop := int(float64(top) * float64(area.H-thumbH) / float64(max(1, total-area.H)))
		for k := 0; k < thumbH; k++ {
			c.Set(sbX, area.Y+thumbTop+k, "█", th.TabPillMuted.Background(th.Mantle))
		}
	}
}
