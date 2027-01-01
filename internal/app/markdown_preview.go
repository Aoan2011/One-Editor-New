package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/markdown"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// previewSelection is a selection over rendered preview visual lines. Lines
// and columns are rune offsets in mdPreviewLine.plain (columns exclude the
// line terminator); Anchor is where the selection started, Cursor where it
// currently ends. The source buffer's cursor/selection never change.
type previewSelection struct {
	Active     bool
	AnchorLine int
	AnchorCol  int
	CursorLine int
	CursorCol  int
}

// mdPreviewRun is a run of text on one visual line with its source span.
type mdPreviewRun struct {
	text string
	span markdown.Span
}

// mdPreviewLine is one visual (already wrapped) preview line.
type mdPreviewLine struct {
	runs        []mdPreviewRun
	plain       string
	rowIndex    int
	kind        markdown.RowKind
	level       int
	summaryID   int
	detailID    int
	detailsOpen bool
	imageSrc    string
	imageAlt    string
	graphic     *previewGraphicSpec
}

// mdPreviewLayout is a wrapped preview layout for one viewport width.
type mdPreviewLayout struct {
	lines    []mdPreviewLine
	offsetX  int // relative to the editor/preview rectangle
	wrapCol  int
	doc      *markdown.Document
	width    int
	wrapMax  int
	collapse string
}

// mdPreviewCache is stored on a Tab and rebuilt when the document version,
// viewport width, configured wrap width or detail-collapse state changes.
type mdPreviewCache struct {
	version   int
	doc       *markdown.Document
	width     int
	wrapLimit int
	collapse  string
	lines     []mdPreviewLine
	offsetX   int
	wrapCol   int
}

func tabIsMarkdown(t *Tab) bool {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil {
		return false
	}
	if t.Lang == "markdown" {
		return true
	}
	if t.Lang != "" && t.Lang != "plaintext" {
		return false
	}
	ext := strings.ToLower(filepath.Ext(t.Buf.Doc.Path))
	return ext == ".md" || ext == ".markdown" || ext == ".mdown" || ext == ".mkd" || ext == ".mdx"
}

// previewLayoutFor returns the current preview layout for t using the recorded
// preview viewport width (falling back to the editor width).
func (a *App) previewLayoutFor(t *Tab) *mdPreviewLayout {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil {
		return nil
	}
	w := a.geom.previewRect.W
	if w <= 0 {
		w = a.geom.editorW
	}
	if w <= 0 {
		w = max(20, a.w-4)
	}
	return a.buildPreviewLayout(t, w)
}

func (a *App) collapseSignature(t *Tab) string {
	if len(t.previewCollapsed) == 0 {
		return ""
	}
	ids := make([]int, 0, len(t.previewCollapsed))
	for id := range t.previewCollapsed {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	var b strings.Builder
	for _, id := range ids {
		b.WriteString(strconv.Itoa(id))
		if t.previewCollapsed[id] {
			b.WriteString(":1;")
		} else {
			b.WriteString(":0;")
		}
	}
	return b.String()
}

func (a *App) buildPreviewLayout(t *Tab, width int) *mdPreviewLayout {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil {
		return nil
	}
	wrapLimit := a.cfg.Markdown.WrapWidth
	if wrapLimit < 0 {
		wrapLimit = 0
	}
	sig := a.collapseSignature(t)
	version := t.Buf.Doc.Version
	cache := t.previewCache
	needParse := cache == nil || cache.version != version || cache.doc == nil
	if needParse {
		src := strings.Join(t.Buf.Doc.Lines, "\n")
		doc := markdown.Parse(src)
		cache = &mdPreviewCache{version: version, doc: doc}
		t.previewCache = cache
	}
	if !needParse && cache.width == width && cache.wrapLimit == wrapLimit && cache.collapse == sig {
		return &mdPreviewLayout{
			lines: cache.lines, offsetX: cache.offsetX, wrapCol: cache.wrapCol,
			doc: cache.doc, width: cache.width, wrapMax: cache.wrapLimit, collapse: cache.collapse,
		}
	}
	pad := 2
	avail := width - 2*pad - 1
	if avail < 1 {
		avail = max(1, width-1)
	}
	wrapCol := avail
	if wrapLimit > 0 && wrapLimit < wrapCol {
		wrapCol = wrapLimit
	}
	if wrapCol < 1 {
		wrapCol = 1
	}
	offsetX := pad
	if avail > wrapCol {
		offsetX += (avail - wrapCol) / 2
	}
	doc := cache.doc
	lines := make([]mdPreviewLine, 0, len(doc.Rows))
	visible := doc.VisibleRows(t.previewCollapsed)
	for _, ri := range visible {
		row := doc.Rows[ri]
		switch row.Kind {
		case markdown.RowParagraph:
			if len(row.Spans) == 0 && row.Prefix == "" && row.Indent == 0 && row.SummaryID < 0 {
				lines = append(lines, mdPreviewLine{rowIndex: ri, kind: row.Kind, summaryID: -1, detailID: row.DetailID})
				continue
			}
		}
		if row.Kind == markdown.RowHR {
			lines = append(lines, mdPreviewLine{
				runs:  []mdPreviewRun{{text: strings.Repeat("─", wrapCol), span: markdown.Span{Marker: true}}},
				plain: strings.Repeat("─", wrapCol), rowIndex: ri, kind: row.Kind, summaryID: -1, detailID: row.DetailID,
			})
			continue
		}
		if row.Kind == markdown.RowImage {
			lines = append(lines, a.layoutPreviewImageRow(row, ri, wrapCol)...)
			continue
		}
		var runs []mdPreviewRun
		if row.SummaryID >= 0 {
			open := !doc.Collapsed(row.SummaryID, t.previewCollapsed)
			marker := "▸ "
			if open {
				marker = "▾ "
			}
			runs = append(runs, mdPreviewRun{text: marker, span: markdown.Span{Marker: true, Bold: true}})
		} else if row.Prefix != "" {
			prefix := row.Prefix
			if row.Kind == markdown.RowList || row.Kind == markdown.RowQuote {
				prefix = strings.Repeat("  ", row.Indent) + prefix
			}
			sp := markdown.Span{Marker: true}
			if row.Kind == markdown.RowQuote {
				sp.Quote = true
			}
			runs = append(runs, mdPreviewRun{text: prefix, span: sp})
		}
		for _, sp := range row.Spans {
			text := strings.ReplaceAll(sp.Text, "\t", "    ")
			if text == "" {
				continue
			}
			runs = append(runs, mdPreviewRun{text: text, span: sp})
		}
		if len(runs) == 0 {
			lines = append(lines, mdPreviewLine{
				rowIndex: ri, kind: row.Kind, level: row.Level, summaryID: -1,
				detailID: row.DetailID, detailsOpen: row.DetailsOpen,
			})
			continue
		}
		plain := runsPlain(runs)
		segs := ui.WrapLine(plain, wrapCol, 4, "word")
		for _, seg := range segs {
			sub, subPlain := slicePreviewRuns(runs, seg.Start, seg.End)
			subPlain = strings.TrimRight(subPlain, " ")
			sub = trimPreviewRunsRight(sub)
			lines = append(lines, mdPreviewLine{
				runs: sub, plain: subPlain, rowIndex: ri, kind: row.Kind, level: row.Level,
				summaryID: row.SummaryID, detailID: row.DetailID,
				detailsOpen: row.SummaryID >= 0 && !doc.Collapsed(row.SummaryID, t.previewCollapsed),
			})
		}
	}
	cache.width = width
	cache.wrapLimit = wrapLimit
	cache.collapse = sig
	cache.lines = lines
	cache.offsetX = offsetX
	cache.wrapCol = wrapCol
	return &mdPreviewLayout{
		lines: lines, offsetX: offsetX, wrapCol: wrapCol, doc: doc,
		width: width, wrapMax: wrapLimit, collapse: sig,
	}
}

func (a *App) layoutPreviewImageRow(row markdown.Row, ri, wrapCol int) []mdPreviewLine {
	alt := row.ImageAlt
	if alt == "" {
		alt = filepath.Base(row.ImageSrc)
	}
	if alt == "" {
		alt = "image"
	}
	proto, cols, rows, graphicPath := a.previewImageGraphicPlan(row.ImageSrc, wrapCol)
	if proto != "" {
		cols = max(4, min(cols, wrapCol))
		rows = max(1, rows)
		first := mdPreviewLine{
			runs: []mdPreviewRun{
				{text: "🖼 " + alt, span: markdown.Span{Image: true, ImageAlt: alt}},
				{text: "  " + row.ImageSrc + " [" + proto + "]", span: markdown.Span{Marker: true}},
			},
			rowIndex: ri, kind: row.Kind, summaryID: -1, detailID: row.DetailID,
			imageSrc: row.ImageSrc, imageAlt: alt,
			graphic: &previewGraphicSpec{Src: graphicPath, RawSrc: row.ImageSrc, Alt: alt, Protocol: proto, Cols: cols, Rows: rows},
		}
		first.plain = runsPlain(first.runs)
		out := []mdPreviewLine{first}
		for i := 1; i < rows; i++ {
			out = append(out, mdPreviewLine{rowIndex: ri, kind: markdown.RowKind(-1), summaryID: -1, detailID: row.DetailID})
		}
		return out
	}
	// Fallback: inline placeholder plus source path line.
	src := row.ImageSrc
	if src == "" {
		src = "(missing image source)"
	}
	fallback := fmt.Sprintf("[image: %s]", alt)
	firstRuns := []mdPreviewRun{{text: fallback, span: markdown.Span{Image: true, ImageAlt: alt}}}
	firstPlain := fallback
	firstSegs := ui.WrapLine(firstPlain, wrapCol, 4, "word")
	var out []mdPreviewLine
	for _, seg := range firstSegs {
		sub, subPlain := slicePreviewRuns(firstRuns, seg.Start, seg.End)
		out = append(out, mdPreviewLine{
			runs: sub, plain: strings.TrimRight(subPlain, " "), rowIndex: ri, kind: row.Kind,
			summaryID: -1, detailID: row.DetailID, imageSrc: row.ImageSrc, imageAlt: alt,
		})
	}
	srcRuns := []mdPreviewRun{{text: src, span: markdown.Span{Marker: true}}}
	for _, seg := range ui.WrapLine(src, wrapCol, 4, "word") {
		sub, subPlain := slicePreviewRuns(srcRuns, seg.Start, seg.End)
		out = append(out, mdPreviewLine{
			runs: sub, plain: strings.TrimRight(subPlain, " "), rowIndex: ri, kind: markdown.RowKind(-1),
			summaryID: -1, detailID: row.DetailID, imageSrc: row.ImageSrc, imageAlt: alt,
		})
	}
	return out
}

func runsPlain(runs []mdPreviewRun) string {
	var b strings.Builder
	for _, r := range runs {
		b.WriteString(r.text)
	}
	return b.String()
}

func slicePreviewRuns(runs []mdPreviewRun, start, end int) ([]mdPreviewRun, string) {
	if start < 0 {
		start = 0
	}
	if end < start {
		end = start
	}
	out := make([]mdPreviewRun, 0, len(runs))
	var b strings.Builder
	pos := 0
	for _, r := range runs {
		rs := []rune(r.text)
		rsLen := len(rs)
		rs0, rs1 := pos, pos+rsLen
		pos = rs1
		if rs1 <= start || rs0 >= end {
			continue
		}
		from := max(0, start-rs0)
		to := min(rsLen, end-rs0)
		if from >= to {
			continue
		}
		piece := string(rs[from:to])
		nr := r
		nr.text = piece
		out = append(out, nr)
		b.WriteString(piece)
	}
	return out, b.String()
}

func trimPreviewRunsRight(runs []mdPreviewRun) []mdPreviewRun {
	if len(runs) == 0 {
		return runs
	}
	out := append([]mdPreviewRun(nil), runs...)
	for len(out) > 0 {
		last := out[len(out)-1]
		trimmed := strings.TrimRight(last.text, " ")
		if trimmed == last.text {
			break
		}
		if trimmed == "" {
			out = out[:len(out)-1]
			continue
		}
		out[len(out)-1].text = trimmed
		break
	}
	return out
}

// --- drawing ---

func (a *App) drawMarkdownPreview(c *ui.Canvas, t *Tab, r Rect, focused bool) {
	th := a.th
	if r.W <= 0 || r.H <= 0 {
		return
	}
	c.Fill(r.X, r.Y, r.W, r.H, th.EditorBg)
	lay := a.buildPreviewLayout(t, r.W)
	if lay == nil {
		return
	}
	textX := r.X + lay.offsetX
	a.geom.previewRect = r
	a.geom.previewTextX = textX
	a.geom.previewTextW = lay.wrapCol
	maxTop := max(0, len(lay.lines)-r.H)
	if t.previewTop > maxTop {
		t.previewTop = maxTop
	}
	if t.previewTop < 0 {
		t.previewTop = 0
	}
	selSL, selSC, selEL, selEC := previewSelectionRange(t.previewSel)
	if len(lay.lines) == 0 {
		c.Text(textX, r.Y+r.H/2, r.W, "(empty Markdown document)", th.LineNumber)
	}
	for i := 0; i < r.H; i++ {
		li := t.previewTop + i
		if li >= len(lay.lines) {
			break
		}
		ln := lay.lines[li]
		y := r.Y + i
		x := textX
		if ln.isBlank() {
			continue
		}
		if ln.kind == markdown.RowHR {
			for cx := textX; cx < textX+lay.wrapCol && cx < r.X+r.W-1; cx++ {
				c.Set(cx, y, "─", th.MDHr)
			}
			continue
		}
		if ln.graphic != nil && a.scr != nil {
			g := *ln.graphic
			g.X, g.Y = textX, y
			g.MaxCols = lay.wrapCol
			a.previewGraphics = append(a.previewGraphics, g)
		}
		runeIdx := 0
		for _, run := range ln.runs {
			for _, ch := range run.text {
				st := a.previewRunStyle(ln, run.span)
				if t.previewSel.Active && previewCellSelected(li, runeIdx, selSL, selSC, selEL, selEC) {
					st = th.Selection
				}
				w := ui.Width(string(ch))
				if w <= 0 {
					w = 1
				}
				if x >= r.X+r.W-1 {
					break
				}
				c.Set(x, y, string(ch), st)
				x += w
				runeIdx++
			}
		}
	}
	// Scrollbar.
	if len(lay.lines) > r.H {
		sbX := r.X + r.W - 1
		c.Set(sbX, r.Y, "▲", th.TabSeparator)
		for i := 1; i < r.H-1; i++ {
			c.Set(sbX, r.Y+i, "│", th.TabSeparator)
		}
		c.Set(sbX, r.Y+r.H-1, "▼", th.TabSeparator)
		thumbH := max(1, r.H*r.H/max(1, len(lay.lines)))
		thumbY := r.Y + 1 + (r.H-2-thumbH)*t.previewTop/max(1, maxTop)
		for i := 0; i < thumbH && thumbY+i < r.Y+r.H-1; i++ {
			c.Set(sbX, thumbY+i, "█", th.TabActive)
		}
		a.geom.previewScrollRect = Rect{X: sbX, Y: r.Y, W: 1, H: r.H}
	} else {
		a.geom.previewScrollRect = Rect{}
	}
}

func (ln mdPreviewLine) isBlank() bool {
	if len(ln.runs) == 0 {
		return true
	}
	for _, r := range ln.runs {
		if strings.TrimSpace(r.text) != "" {
			return false
		}
	}
	return true
}

func (a *App) previewRunStyle(ln mdPreviewLine, sp markdown.Span) tcell.Style {
	th := a.th
	st := th.EditorBg
	switch {
	case ln.kind == markdown.RowHeading:
		switch {
		case ln.level <= 1 || sp.Heading == 1:
			st = th.MDHeading1
		case ln.level == 2 || sp.Heading == 2:
			st = th.MDHeading2
		default:
			st = th.MDHeading3
		}
	case sp.Code:
		if ln.kind == markdown.RowCode {
			st = th.MDCodeBlock
		} else {
			st = th.MDCode
		}
	case ln.kind == markdown.RowCode:
		st = th.MDCodeBlock
	case sp.Image:
		st = th.MDImage
	case sp.Link:
		st = th.MDLink
	case ln.kind == markdown.RowDetailsSummary:
		if sp.Marker {
			st = th.MDDetails
		} else {
			st = th.MDDetails
		}
	case sp.Marker:
		st = th.MDMarker
	case sp.Quote || ln.kind == markdown.RowQuote:
		st = th.MDQuote
	case ln.kind == markdown.RowTable && sp.Bold:
		st = th.MDTableHead
	}
	if sp.Bold {
		st = st.Bold(true)
	}
	if sp.Italic {
		st = st.Italic(true)
	}
	if sp.Strike {
		st = st.StrikeThrough(true)
	}
	if sp.Link {
		st = st.Underline(true)
	}
	return st
}

func previewSelectionRange(sel previewSelection) (int, int, int, int) {
	if !sel.Active {
		return 0, 0, 0, 0
	}
	al, ac, cl, cc := sel.AnchorLine, sel.AnchorCol, sel.CursorLine, sel.CursorCol
	if al > cl || (al == cl && ac > cc) {
		al, cl = cl, al
		ac, cc = cc, ac
	}
	return al, ac, cl, cc
}

func previewCellSelected(line, col, sl, sc, el, ec int) bool {
	if line < sl || line > el {
		return false
	}
	if line == sl && col < sc {
		return false
	}
	if line == el && col >= ec {
		return false
	}
	return true
}

// --- keyboard / mouse interaction ---

func (a *App) handleMarkdownPreviewKey(ev *tcell.EventKey, t *Tab) {
	lay := a.previewLayoutFor(t)
	if lay == nil {
		return
	}
	h := max(1, a.geom.previewRect.H)
	if h <= 0 {
		h = max(1, a.geom.editorH)
	}
	lineCount := len(lay.lines)
	if lineCount == 0 {
		return
	}
	ensureSel := func() (int, int) {
		if t.previewSel.CursorLine < 0 || t.previewSel.CursorLine >= lineCount {
			t.previewSel.CursorLine = min(max(t.previewTop, 0), lineCount-1)
			t.previewSel.CursorCol = 0
		}
		return t.previewSel.CursorLine, t.previewSel.CursorCol
	}
	moveTo := func(line, col int, extend bool) {
		line = min(max(line, 0), lineCount-1)
		maxCol := len([]rune(lay.lines[line].plain))
		col = min(max(col, 0), maxCol)
		if !extend {
			t.previewSel.AnchorLine, t.previewSel.AnchorCol = line, col
			t.previewSel.Active = false
		} else if !t.previewSel.Active {
			// Anchor was last set to the previous cursor position.
			t.previewSel.Active = true
		}
		t.previewSel.CursorLine, t.previewSel.CursorCol = line, col
		if line < t.previewTop {
			t.previewTop = line
		}
		if line >= t.previewTop+h {
			t.previewTop = line - h + 1
		}
		a.clampPreviewTop(t, lineCount, h)
	}
	curLine, curCol := ensureSel()
	shift := ev.Modifiers()&tcell.ModShift != 0
	switch ev.Key() {
	case tcell.KeyUp:
		moveTo(curLine-1, curCol, shift)
	case tcell.KeyDown:
		moveTo(curLine+1, curCol, shift)
	case tcell.KeyLeft:
		if curCol > 0 {
			moveTo(curLine, curCol-1, shift)
		} else if curLine > 0 {
			prevLen := len([]rune(lay.lines[curLine-1].plain))
			moveTo(curLine-1, prevLen, shift)
		}
	case tcell.KeyRight:
		maxCol := len([]rune(lay.lines[curLine].plain))
		if curCol < maxCol {
			moveTo(curLine, curCol+1, shift)
		} else if curLine+1 < lineCount {
			moveTo(curLine+1, 0, shift)
		}
	case tcell.KeyPgUp:
		moveTo(curLine-h, curCol, shift)
	case tcell.KeyPgDn:
		moveTo(curLine+h, curCol, shift)
	case tcell.KeyHome:
		if ev.Modifiers()&tcell.ModCtrl != 0 {
			t.previewTop = 0
			moveTo(0, 0, shift)
		} else {
			moveTo(curLine, 0, shift)
		}
	case tcell.KeyEnd:
		if ev.Modifiers()&tcell.ModCtrl != 0 {
			t.previewTop = max(0, lineCount-h)
			moveTo(lineCount-1, len([]rune(lay.lines[lineCount-1].plain)), shift)
		} else {
			moveTo(curLine, len([]rune(lay.lines[curLine].plain)), shift)
		}
	case tcell.KeyEnter:
		a.previewActivateLine(t, lay, curLine)
	case tcell.KeyEscape:
		t.previewSel.Active = false
	case tcell.KeyCtrlC:
		a.copyPreviewSelection(t)
	case tcell.KeyRune:
		switch ev.Str() {
		case "j":
			moveTo(curLine+1, curCol, false)
		case "k":
			moveTo(curLine-1, curCol, false)
		case "g":
			t.previewTop = 0
			moveTo(0, 0, false)
		case "G":
			t.previewTop = max(0, lineCount-h)
			moveTo(lineCount-1, 0, false)
		case " ":
			if curLine < len(lay.lines) && lay.lines[curLine].summaryID >= 0 {
				a.togglePreviewDetail(t, lay.lines[curLine].summaryID)
			} else {
				moveTo(curLine+h, curCol, false)
			}
		case "y":
			a.copyPreviewSelection(t)
		case "o":
			if u := a.previewLinkAt(t, lay, curLine, curCol); u != "" {
				a.openPreviewLink(t, u)
			}
		case "r":
			if t.Buf != nil && t.Buf.Doc != nil {
				t.previewCache = nil
			}
		}
	}
}

func (a *App) clampPreviewTop(t *Tab, lineCount, h int) {
	maxTop := max(0, lineCount-h)
	if t.previewTop > maxTop {
		t.previewTop = maxTop
	}
	if t.previewTop < 0 {
		t.previewTop = 0
	}
}

func (a *App) previewActivateLine(t *Tab, lay *mdPreviewLayout, line int) {
	if lay == nil || line < 0 || line >= len(lay.lines) {
		return
	}
	ln := lay.lines[line]
	if ln.summaryID >= 0 {
		a.togglePreviewDetail(t, ln.summaryID)
		return
	}
	col := 0
	if t.previewSel.CursorLine == line {
		col = t.previewSel.CursorCol
	}
	if u := a.previewLinkAt(t, lay, line, col); u != "" {
		a.openPreviewLink(t, u)
	}
}

func (a *App) togglePreviewDetail(t *Tab, id int) {
	if t.previewCollapsed == nil {
		t.previewCollapsed = map[int]bool{}
	}
	doc := a.previewDoc(t)
	if doc == nil {
		return
	}
	cur := doc.Collapsed(id, t.previewCollapsed)
	t.previewCollapsed[id] = !cur
	// Cache key includes the collapse signature; no explicit invalidation needed.
	if t.previewSel.CursorLine >= 0 {
		// Keep cursor line in range after rows disappear.
		lay := a.previewLayoutFor(t)
		if lay != nil && t.previewSel.CursorLine >= len(lay.lines) {
			t.previewSel.CursorLine = max(0, len(lay.lines)-1)
			t.previewSel.AnchorLine = t.previewSel.CursorLine
			t.previewSel.Active = false
		}
	}
}

func (a *App) previewDoc(t *Tab) *markdown.Document {
	lay := a.previewLayoutFor(t)
	if lay != nil {
		return lay.doc
	}
	if t != nil && t.previewCache != nil {
		return t.previewCache.doc
	}
	return nil
}

func (a *App) previewLinkAt(t *Tab, lay *mdPreviewLayout, line, col int) string {
	if lay == nil || line < 0 || line >= len(lay.lines) {
		return ""
	}
	pos := 0
	for _, run := range lay.lines[line].runs {
		n := len([]rune(run.text))
		if col >= pos && col < pos+n {
			if run.span.URL != "" {
				return run.span.URL
			}
			return ""
		}
		pos += n
	}
	return ""
}

func (a *App) openPreviewLink(t *Tab, target string) {
	if target == "" {
		return
	}
	lower := strings.ToLower(target)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:") {
		open := a.openURLFunc
		if open == nil {
			open = defaultOpenURL
		}
		if err := open(target); err != nil {
			a.toast("Cannot open link: "+err.Error(), toastError)
		}
		return
	}
	if strings.HasPrefix(target, "#") {
		if lay := a.previewLayoutFor(t); lay != nil {
			if line := previewHeadingLine(lay, target[1:]); line >= 0 {
				t.previewTop = line
				t.previewSel.CursorLine = line
				t.previewSel.CursorCol = 0
			}
		}
		return
	}
	path := target
	anchor := ""
	if i := strings.IndexAny(path, "#"); i >= 0 {
		anchor = path[i+1:]
		path = path[:i]
	}
	if path == "" {
		return
	}
	if strings.HasPrefix(lower, "file://") {
		path = strings.TrimPrefix(target, "file://")
	}
	if !filepath.IsAbs(path) && t.Buf != nil && t.Buf.Doc.Path != "" {
		path = filepath.Join(filepath.Dir(t.Buf.Doc.Path), path)
	}
	path = filepath.Clean(path)
	if st, err := os.Stat(path); err != nil || st.IsDir() {
		// Try opening as an external URL if it looks like one.
		if strings.Contains(target, "://") {
			if open := a.openURLFunc; open != nil {
				_ = open(target)
			}
			return
		}
		a.toast("Link target not found: "+target, toastWarn)
		return
	}
	if err := a.OpenPath(path); err != nil {
		a.toast("Cannot open link: "+err.Error(), toastError)
		return
	}
	if anchor != "" {
		if cur := a.ActiveTab(); cur != nil && cur.Buf != nil {
			if line := markdownAnchorLine(cur, anchor); line >= 0 {
				cur.Buf.MoveTo(line, 0, false)
				cur.Top = max(0, line-max(1, a.geom.editorH)/2)
			}
		}
	}
}

func previewHeadingLine(lay *mdPreviewLayout, slug string) int {
	if lay == nil || lay.doc == nil {
		return -1
	}
	want := normalizeAnchor(slug)
	line := 0
	seen := map[int]bool{}
	for i, ln := range lay.lines {
		if ln.kind != markdown.RowHeading {
			continue
		}
		idx := ln.rowIndex
		if idx < 0 || idx >= len(lay.doc.Rows) || seen[idx] {
			continue
		}
		seen[idx] = true
		if normalizeAnchor(lay.doc.Rows[idx].Plain()) == want {
			line = i
			return line
		}
	}
	return -1
}

func normalizeAnchor(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r >= 0x4e00 && r <= 0x9fff {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' {
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func markdownAnchorLine(t *Tab, slug string) int {
	if t == nil || t.Buf == nil {
		return -1
	}
	want := normalizeAnchor(slug)
	for i, line := range t.Buf.Doc.Lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			text := strings.TrimLeft(trimmed, "#")
			if normalizeAnchor(text) == want {
				return i
			}
		}
	}
	return -1
}

// previewHit maps screen coordinates to a visual line and rune column.
func (a *App) previewHit(t *Tab, lay *mdPreviewLayout, mx, my int) (int, int, bool) {
	if t == nil || lay == nil {
		return 0, 0, false
	}
	r := a.geom.previewRect
	if mx < r.X || mx >= r.X+r.W || my < r.Y || my >= r.Y+r.H {
		return 0, 0, false
	}
	line := t.previewTop + (my - r.Y)
	if line < 0 || line >= len(lay.lines) {
		return 0, 0, false
	}
	textX := a.geom.previewTextX
	if textX == 0 && lay.offsetX > 0 {
		textX = r.X + lay.offsetX
	}
	col := previewColForX(lay.lines[line].runs, mx-textX)
	return line, col, true
}

func previewColForX(runs []mdPreviewRun, dx int) int {
	if dx <= 0 {
		return 0
	}
	x := 0
	col := 0
	for _, run := range runs {
		for _, r := range run.text {
			w := ui.Width(string(r))
			if w <= 0 {
				w = 1
			}
			if dx < x+w {
				return col
			}
			x += w
			col++
		}
	}
	return col
}

// previewMousePress handles the initial left-button press in preview mode.
func (a *App) previewMousePress(t *Tab, mx, my int, mods tcell.ModMask) bool {
	lay := a.previewLayoutFor(t)
	if lay == nil {
		return false
	}
	line, col, ok := a.previewHit(t, lay, mx, my)
	if !ok {
		return false
	}
	if mods&tcell.ModCtrl != 0 {
		if u := a.previewLinkAt(t, lay, line, col); u != "" {
			a.openPreviewLink(t, u)
			return false
		}
	}
	ln := lay.lines[line]
	if ln.summaryID >= 0 && col <= 1 {
		a.togglePreviewDetail(t, ln.summaryID)
		return false
	}
	t.previewSel = previewSelection{AnchorLine: line, AnchorCol: col, CursorLine: line, CursorCol: col}
	return true
}

// previewMouseDrag extends the preview selection to the pointer position.
func (a *App) previewMouseDrag(t *Tab, mx, my int) bool {
	lay := a.previewLayoutFor(t)
	if lay == nil {
		return false
	}
	r := a.geom.previewRect
	if my < r.Y {
		t.previewTop = max(0, t.previewTop-1)
	} else if my >= r.Y+r.H {
		t.previewTop++
	}
	line, col, ok := a.previewHit(t, lay, mx, my)
	if !ok {
		// Clamp to nearest visible line while dragging outside horizontally.
		line = t.previewTop + min(max(my-r.Y, 0), max(0, r.H-1))
		line = min(max(line, 0), len(lay.lines)-1)
		col = len([]rune(lay.lines[line].plain))
		if mx < a.geom.previewTextX {
			col = 0
		}
	}
	if t.previewSel.AnchorLine == t.previewSel.CursorLine && t.previewSel.AnchorCol == t.previewSel.CursorCol &&
		(line != t.previewSel.AnchorLine || col != t.previewSel.AnchorCol) {
		t.previewSel.Active = true
	}
	t.previewSel.CursorLine, t.previewSel.CursorCol = line, col
	if line != t.previewSel.AnchorLine || col != t.previewSel.AnchorCol {
		t.previewSel.Active = true
	}
	return true
}

func (a *App) previewSelectedText(t *Tab) string {
	if t == nil || !t.Preview || !tabIsMarkdown(t) || !t.previewSel.Active {
		return ""
	}
	lay := a.previewLayoutFor(t)
	if lay == nil || len(lay.lines) == 0 {
		return ""
	}
	sl, sc, el, ec := previewSelectionRange(t.previewSel)
	sl = min(max(sl, 0), len(lay.lines)-1)
	el = min(max(el, 0), len(lay.lines)-1)
	if sl > el || (sl == el && sc >= ec) {
		return ""
	}
	var parts []string
	for line := sl; line <= el; line++ {
		rs := []rune(lay.lines[line].plain)
		from, to := 0, len(rs)
		if line == sl {
			from = min(max(sc, 0), len(rs))
		}
		if line == el {
			to = min(max(ec, 0), len(rs))
		}
		if from > to {
			from = to
		}
		parts = append(parts, string(rs[from:to]))
	}
	return strings.TrimRight(strings.Join(parts, "\n"), " ")
}

func (a *App) copyPreviewSelection(t *Tab) bool {
	if t == nil || !t.Preview || !tabIsMarkdown(t) {
		return false
	}
	if !t.previewSel.Active {
		a.toast("Nothing selected in preview", toastWarn)
		return true
	}
	text := a.previewSelectedText(t)
	if text == "" {
		a.toast("Nothing selected in preview", toastWarn)
		return true
	}
	if a.clipWrite != nil {
		a.clipWrite(text)
	}
	lines := strings.Count(text, "\n") + 1
	a.toast(fmt.Sprintf("Copied %d line(s), %d chars from preview", lines, len([]rune(text))), toastInfo)
	return true
}

func (a *App) selectAllPreview(t *Tab) bool {
	if t == nil || !t.Preview || !tabIsMarkdown(t) {
		return false
	}
	lay := a.previewLayoutFor(t)
	if lay == nil || len(lay.lines) == 0 {
		return true
	}
	last := len(lay.lines) - 1
	t.previewSel = previewSelection{
		Active: true, AnchorLine: 0, AnchorCol: 0,
		CursorLine: last, CursorCol: len([]rune(lay.lines[last].plain)),
	}
	return true
}

// selectAllActive selects all preview text when a Markdown preview has focus,
// otherwise the active buffer's whole text.
func (a *App) selectAllActive() {
	t := a.ActiveTab()
	if t == nil || t.Buf == nil || a.focus != focusEditor {
		return
	}
	if tabIsMarkdown(t) && t.Preview {
		a.selectAllPreview(t)
		return
	}
	t.Buf.SelectAll()
}

// previewWheel scrolls the preview without touching the source view scroll.
func (a *App) previewWheel(t *Tab, dy int) {
	lay := a.previewLayoutFor(t)
	if lay == nil {
		return
	}
	h := max(1, a.geom.previewRect.H)
	if h <= 0 {
		h = max(1, a.geom.editorH)
	}
	t.previewTop += dy
	a.clampPreviewTop(t, len(lay.lines), h)
}

// toggleMarkdownPreview switches the active Markdown tab between source and
// rendered preview. The source buffer (cursor, scroll, selections, undo stack)
// is left untouched; only the remembered global preference may update.
func (a *App) toggleMarkdownPreview() {
	t := a.ActiveTab()
	if t == nil || !tabIsMarkdown(t) {
		a.toast("Current tab is not Markdown", toastWarn)
		return
	}
	if a.unsavedPreviewGuard(t) {
		return
	}
	t.Preview = !t.Preview
	t.previewSel = previewSelection{}
	if t.Preview {
		t.previewCache = nil // force fresh render of the current buffer
		lay := a.previewLayoutFor(t)
		if lay != nil {
			h := max(1, a.geom.editorH)
			a.clampPreviewTop(t, len(lay.lines), h)
		}
	} else {
		t.previewTop = 0
	}
	if a.cfg.Markdown.RememberViewStateOn() {
		if t.Preview {
			a.mdViewMode = "preview"
		} else {
			a.mdViewMode = "source"
		}
		a.saveState()
	}
	if t.Preview {
		a.toast("Markdown Preview (Ctrl+Shift+V toggles source)", toastInfo)
	} else {
		a.toast("Markdown Source", toastInfo)
	}
}

// unsavedPreviewGuard is a hook for future large-file/encoding checks.
func (a *App) unsavedPreviewGuard(t *Tab) bool { return false }

// rememberedMDViewMode returns the persisted preview/source choice when
// remembering is enabled, or source otherwise.
func (a *App) rememberedMDViewMode() string {
	if a.mdViewMode == "preview" {
		return "preview"
	}
	return "source"
}

// forceSourceView reveals source for t (for example after a search-result
// jump) without changing the remembered preview/source preference.
func (a *App) forceSourceView(t *Tab) {
	if t == nil || !tabIsMarkdown(t) || !t.Preview {
		return
	}
	t.Preview = false
	t.previewSel = previewSelection{}
}

// previewContextItems returns context-menu additions for a Markdown tab.
func (a *App) previewContextItems(t *Tab) []menuItem {
	if t == nil || !tabIsMarkdown(t) {
		return nil
	}
	label := "Open Markdown Preview"
	if t.Preview {
		label = "Return to Markdown Source"
	}
	return []menuItem{
		{Label: label, Run: a.toggleMarkdownPreview},
		{Label: "Copy Preview Selection", Disabled: !t.Preview || !t.previewSel.Active, Run: func() { a.copyPreviewSelection(a.ActiveTab()) }},
		{Label: "Select All in Preview", Disabled: !t.Preview, Run: func() { a.selectAllPreview(a.ActiveTab()) }},
	}
}
