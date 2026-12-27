package app

import (
	"encoding/binary"
	"hash/fnv"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// wrapLineInfo holds the visual segments of one logical line.
type wrapLineInfo struct {
	segs     []ui.WrapSegment
	startRow int
}

// wrapLayout is the cached soft-wrap layout of one tab at a given width.
type wrapLayout struct {
	width, tabW int
	mode        string
	version     int
	foldSig     uint64
	lines       []wrapLineInfo
	lineAtRow   []int
	segAtRow    []ui.WrapSegment
	totalRows   int
}

func foldSignature(b *editor.Buffer) uint64 {
	if b.FoldedCount() == 0 {
		return 0
	}
	h := fnv.New64a()
	var buf [12]byte
	n := b.LineCount()
	for li := 0; li < n; li++ {
		if r, ok := b.FoldedRange(li); ok {
			binary.LittleEndian.PutUint32(buf[0:4], uint32(li))
			binary.LittleEndian.PutUint32(buf[4:8], uint32(r.End))
			h.Write(buf[:8])
		}
	}
	return h.Sum64()
}

// wrapFor returns the active wrap layout for t at textW cells, or nil when
// wrapping is disabled for the tab's language or the document is too large.
// The layout is rebuilt when the document version, fold state, width, tab
// size or break mode changes.
func (a *App) wrapFor(t *Tab, textW, tabW int) *wrapLayout {
	on, col, mode := a.cfg.WordWrapFor(t.Lang)
	if !on || textW < 1 {
		t.wrap = nil
		return nil
	}
	b := t.Buf
	// Large-file safeguard: very large documents keep the single-row model.
	if b.LineCount() > 20000 {
		t.wrap = nil
		return nil
	}
	width := textW
	if col > 0 && col < width {
		width = col
	}
	if mode != "character" {
		mode = "word"
	}
	sig := foldSignature(b)
	if w := t.wrap; w != nil && w.width == width && w.tabW == tabW && w.mode == mode &&
		w.version == b.Doc.Version && w.foldSig == sig {
		return w
	}
	w := &wrapLayout{
		width: width, tabW: tabW, mode: mode,
		version: b.Doc.Version, foldSig: sig,
		lines: make([]wrapLineInfo, len(b.Doc.Lines)),
	}
	for li, line := range b.Doc.Lines {
		if b.IsHidden(li) {
			w.lines[li] = wrapLineInfo{startRow: w.totalRows}
			continue
		}
		segs := ui.WrapLine(line, width, tabW, mode)
		w.lines[li] = wrapLineInfo{segs: segs, startRow: w.totalRows}
		for _, sg := range segs {
			w.lineAtRow = append(w.lineAtRow, li)
			w.segAtRow = append(w.segAtRow, sg)
		}
		w.totalRows += len(segs)
	}
	t.wrap = w
	return w
}

// posOf maps a logical (line, col) to a visual row and a cell offset within
// that row.
func (w *wrapLayout) posOf(line, col int, tabW int, lines []string) (row, x int) {
	if w == nil || len(w.lines) == 0 {
		return 0, 0
	}
	if line < 0 {
		line = 0
	}
	if line >= len(w.lines) {
		line = len(w.lines) - 1
	}
	li := w.lines[line]
	runes := []rune(lines[line])
	if len(li.segs) == 0 {
		return min(li.startRow, max(0, w.totalRows-1)), 0
	}
	if col < 0 {
		col = 0
	}
	if col > len(runes) {
		col = len(runes)
	}
	idx := ui.WrapRowOf(li.segs, col)
	// A caret exactly on a soft-wrap boundary belongs to the start of the
	// next visual row (unless it is the true end of the logical line), so
	// vertical movement down moves onto the next row instead of staying.
	if idx+1 < len(li.segs) && col == li.segs[idx].End && col == li.segs[idx+1].Start && col < len(runes) {
		idx++
	}
	seg := li.segs[idx]
	if col < seg.Start {
		col = seg.Start
	}
	if col > seg.End {
		col = seg.End
	}
	x = ui.DisplayWidth(string(runes[seg.Start:col]), tabW, 0)
	return li.startRow + idx, x
}

// colAt maps a visual row and cell offset to the closest logical position.
func (w *wrapLayout) colAt(row, x int, lines []string) (line, col int) {
	if w == nil || w.totalRows == 0 {
		return 0, 0
	}
	row = min(max(row, 0), w.totalRows-1)
	line = w.lineAtRow[row]
	seg := w.segAtRow[row]
	runes := []rune(lines[line])
	end := min(seg.End, len(runes))
	start := min(max(seg.Start, 0), end)
	if x < 0 {
		x = 0
	}
	acc := 0
	for c := start; c < end; c++ {
		rw := ui.DisplayWidth(string(runes[c]), w.tabW, acc)
		if rw < 1 {
			rw = 1
		}
		if acc+rw > x {
			return line, c
		}
		acc += rw
	}
	return line, end
}

// ensureVisibleWrapped scrolls the visual-row viewport so the caret stays on
// screen. t.Top is a visual row index while wrapping is active.
func (a *App) ensureVisibleWrapped(t *Tab, h int) {
	w := t.wrap
	if w == nil || w.totalRows == 0 || h < 1 {
		return
	}
	maxTop := max(0, w.totalRows-h)
	if t.freeScroll {
		t.Top = clampInt(t.Top, 0, maxTop)
		return
	}
	row, _ := w.posOf(t.Buf.Cursor.Line, t.Buf.Cursor.Col, w.tabW, t.Buf.Doc.Lines)
	if row < t.Top {
		t.Top = row
	}
	if row >= t.Top+h {
		t.Top = row - h + 1
	}
	t.Top = clampInt(t.Top, 0, maxTop)
}

// bufferScreenPos returns the screen cell of a logical buffer position under
// the current layout and scroll offsets.
func (a *App) bufferScreenPos(t *Tab, p core.Pos) (int, int) {
	textX := a.geom.editorX + a.geom.gutterW
	if w := t.wrap; w != nil && w.totalRows > 0 {
		row, x := w.posOf(p.Line, p.Col, w.tabW, t.Buf.Doc.Lines)
		return textX + x, a.geom.editorY + row - t.Top
	}
	return textX + p.Col + a.inlayCellWidthBefore(t, p.Line, p.Col) - t.Left, a.geom.editorY + p.Line - t.Top
}

// bufferPosAt maps a screen cell to a buffer position using wrap or
// fold-aware line mapping.
func (a *App) bufferPosAt(t *Tab, mx, my int) (core.Pos, bool) {
	if t == nil {
		return core.Pos{}, false
	}
	rowOff := my - a.geom.editorY
	if rowOff < 0 {
		return core.Pos{}, false
	}
	x := mx - (a.geom.editorX + a.geom.gutterW)
	if x < 0 {
		x = 0
	}
	if w := t.wrap; w != nil && w.totalRows > 0 {
		row := clampInt(t.Top+rowOff, 0, w.totalRows-1)
		line, col := w.colAt(row, x, t.Buf.Doc.Lines)
		return core.Pos{Line: line, Col: col}, true
	}
	line := a.editorLineAt(t, rowOff)
	col := a.inlayBufferColAt(t, line, t.Left+x)
	col = min(max(col, 0), t.Buf.RuneLen(line))
	return core.Pos{Line: line, Col: col}, true
}

// moveVisual moves the single cursor by delta visual rows keeping the goal
// cell across short rows (soft-wrap aware Up/Down/PgUp/PgDn).
func (a *App) moveVisual(t *Tab, delta int, extend bool) bool {
	w := t.wrap
	if w == nil || w.totalRows == 0 {
		return false
	}
	curRow, curX := w.posOf(t.Buf.Cursor.Line, t.Buf.Cursor.Col, w.tabW, t.Buf.Doc.Lines)
	goal := curX
	if a.wrapGoalX >= 0 {
		goal = a.wrapGoalX
	}
	target := clampInt(curRow+delta, 0, w.totalRows-1)
	line, col := w.colAt(target, goal, t.Buf.Doc.Lines)
	t.Buf.SetCursor(core.Pos{Line: line, Col: col}, extend)
	a.wrapGoalX = goal
	return true
}

// scrollWrapped implements the scroll commands for a wrapped viewport.
func (a *App) scrollWrapped(t *Tab, dir int, moveCursor bool) {
	w := t.wrap
	h := a.geom.editorH
	if h < 1 {
		h = 20
	}
	maxTop := max(0, w.totalRows-h)
	if !moveCursor {
		top := clampInt(t.Top+dir, 0, maxTop)
		if top == t.Top {
			return
		}
		t.Top = top
		t.freeScroll = true
		return
	}
	step := max(1, h/2)
	newTop := clampInt(t.Top+dir*step, 0, maxTop)
	delta := newTop - t.Top
	if delta == 0 {
		return
	}
	curRow, curX := w.posOf(t.Buf.Cursor.Line, t.Buf.Cursor.Col, w.tabW, t.Buf.Doc.Lines)
	t.Top = newTop
	t.freeScroll = false
	target := clampInt(curRow+delta, newTop, min(newTop+h-1, w.totalRows-1))
	line, col := w.colAt(target, curX, t.Buf.Doc.Lines)
	t.Buf.MoveTo(line, col, false)
	a.wrapGoalX = -1
}

// bracketDepthStyle returns the foreground palette for a bracket depth.
func bracketDepthStyle(depth int) tcell.Style {
	colors := [...]tcell.Color{
		tcell.PaletteColor(6),  // cyan
		tcell.PaletteColor(5),  // magenta
		tcell.PaletteColor(4),  // blue
		tcell.PaletteColor(3),  // yellow
		tcell.PaletteColor(2),  // green
		tcell.PaletteColor(1),  // red
		tcell.PaletteColor(14), // bright cyan
		tcell.PaletteColor(13), // bright magenta
	}
	if depth < 0 {
		depth = 0
	}
	return tcell.StyleDefault.Foreground(colors[depth%len(colors)]).Bold(true)
}
