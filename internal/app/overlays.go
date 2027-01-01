package app

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/fileicons"
	"github.com/one-editor-new/one-editor-new/internal/keymap"
	"github.com/one-editor-new/one-editor-new/internal/lsp"
	"github.com/one-editor-new/one-editor-new/internal/quickinput"
	"github.com/one-editor-new/one-editor-new/internal/search"
	"github.com/one-editor-new/one-editor-new/internal/theme"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

const (
	toastInfo = iota
	toastWarn
	toastError
)

// --- toast ---

func (a *App) toast(text string, kind int) {
	a.toastText = text
	a.toastKind = kind
	a.toastTill = a.now().Add(3 * time.Second)
}

func (a *App) drawToast(c *ui.Canvas) {
	if a.toastText == "" {
		return
	}
	st := a.th.Toast
	prefix := " "
	switch a.toastKind {
	case toastError:
		st = a.th.ToastError
		prefix = " " + glyphDiagError + " "
	case toastWarn:
		st = a.th.ToastWarning
		prefix = " " + glyphDiagWarn + " "
	}
	text := prefix + a.toastText + " "
	w := ui.Width(text) + 2
	x := (c.W - w) / 2
	y := c.H - 3
	if len(a.tabs) == 0 {
		y = c.H - 4
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	c.Fill(x, y, w, 1, st)
	c.Put(x+1, y, w-2, text, st)
}

// --- input box ---

// InputBox is the quick-input single-line prompt overlay. The editing model
// lives in internal/quickinput; the app only maps terminal keys and submits.
type InputBox struct {
	*quickinput.Input
	OnSubmit func(string)
}

func (a *App) openInput(title, initial string, onSubmit func(string)) {
	a.cancelTermForward()
	a.input = &InputBox{Input: quickinput.NewInput(title, initial), OnSubmit: onSubmit}
	a.whichKey = nil
}

func (a *App) handleInputKey(ev *tcell.EventKey) {
	in := a.input
	switch ev.Key() {
	case tcell.KeyEscape:
		a.input = nil
	case tcell.KeyEnter:
		a.input = nil
		if in.OnSubmit != nil {
			in.OnSubmit(in.String())
		}
	case tcell.KeyLeft:
		in.Left()
	case tcell.KeyRight:
		in.Right()
	case tcell.KeyHome, tcell.KeyCtrlA:
		in.Home()
	case tcell.KeyEnd, tcell.KeyCtrlE:
		in.End()
	case tcell.KeyCtrlU:
		in.Clear()
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		in.Backspace()
	case tcell.KeyDelete:
		in.Delete()
	default:
		if ev.Key() == tcell.KeyRune {
			in.Insert(ev.Str())
		}
	}
}

func (a *App) drawInput(c *ui.Canvas) {
	in := a.input
	if in == nil {
		return
	}
	boxW := min(64, c.W-8)
	if boxW < 24 {
		boxW = min(24, c.W-2)
	}
	x := (c.W - boxW) / 2
	y := max(1, c.H/4)
	drawPopupBox(c, x, y, boxW, 3, in.Title, a.th)
	ix := x + 2
	ix = c.Put(ix, y+1, 2, glyphPrompt+" ", a.th.Prompt)
	// Show the tail of the text so the cursor stays visible.
	avail := boxW - (ix - x) - 2
	text := in.Text
	cur := in.Cursor
	for cur > avail-1 && avail > 1 {
		text = text[1:]
		cur--
	}
	end := c.Put(ix, y+1, avail, string(text), a.th.PopupText)
	curX := ix + ui.Width(string(text[:cur]))
	_ = end
	if curX >= ix+avail {
		curX = ix + avail - 1
	}
	c.Fill(curX, y+1, 1, 1, a.th.PopupMatch)
}

// --- palette ---

// PaletteItem is one row of a palette overlay.
type PaletteItem struct {
	Label     string
	Detail    string
	Icon      string
	IconColor string
	Run       func()
	Positions []int
	SelBg     bool
	// Binding is set on keymap palette rows so the Delete key can remove the
	// shortcut without parsing the label back.
	Binding *keymap.Binding
}

func (it PaletteItem) matchText() string {
	if it.Detail == "" {
		return it.Label
	}
	return it.Label + " " + it.Detail
}

// Palette is the quick-open / command / buffer picker. Filtering, query
// editing and selection movement are provided by internal/quickinput; the app
// supplies the item haystack (Label + Detail) and fuzzy positions.
type Palette struct {
	*quickinput.List[PaletteItem]
}

// newPalette builds a filtered quick-input list over items.
func newPalette(title, kind string, items []PaletteItem) *Palette {
	l := quickinput.NewList(title, kind, items, 500,
		func(it PaletteItem) string { return it.matchText() },
		func(it *PaletteItem, pos []int) { it.Positions = pos },
	)
	return &Palette{List: l}
}

// move shifts the selection within the filtered items (keyboard/mouse helper).
func (p *Palette) move(delta int) { p.Move(delta) }

// openPalette shows the fuzzy quick-open / command / buffer picker.
func (a *App) openPalette(title, kind string, items []PaletteItem) {
	a.setPalette(newPalette(title, kind, items))
}

// setPalette replaces the active palette and drops any other overlay.
func (a *App) setPalette(p *Palette) {
	a.cancelSearch()
	a.cancelTermForward()
	a.palette = p
	a.whichKey = nil
	a.comp = nil
	a.hover = nil
}

// closePalette dismisses the palette and invalidates in-flight grep results.
func (a *App) closePalette() {
	a.palette = nil
	a.cancelSearch()
}

// cancelSearch bumps the generation so stale async grep results are ignored.
func (a *App) cancelSearch() {
	a.searchSeq++
	a.searching = false
}

// filterPalette delegates fuzzy filtering to the quick-input list model.
func (a *App) filterPalette(p *Palette) { p.Filter() }

// queryChanged re-filters a fuzzy palette or starts a new workspace grep.
func (a *App) queryChanged(p *Palette) {
	if p.Kind == "grep" {
		a.scheduleGrep()
		return
	}
	// "?" in quick open or the command palette switches to Help topics.
	if (p.Kind == "files" || p.Kind == "commands" || p.Kind == "help") && strings.HasPrefix(string(p.Query), "?") {
		a.openHelpPalette(strings.TrimPrefix(string(p.Query), "?"))
		return
	}
	p.Filter()
}

// grepLimit is how many line matches the live grep palette keeps.
const grepLimit = search.DefaultMax

// openGrepPalette opens the live workspace grep palette (Ctrl+K /).
func (a *App) openGrepPalette() {
	a.openGrepPaletteQuery("")
}

// openGrepPaletteQuery opens the live workspace grep palette with an initial
// query (typing in the Search sidebar view starts one).
func (a *App) openGrepPaletteQuery(initial string) {
	if len(a.workspaceRoots()) == 0 || a.root == "" {
		a.toast("No workspace folder to search", toastWarn)
		return
	}
	p := newPalette("Live Grep", "grep", nil)
	p.Query = []rune(initial)
	a.setPalette(p)
	if initial != "" {
		a.scheduleGrep()
	}
}

// scheduleGrep starts an async search for the palette query across every
// workspace folder. Older in-flight searches are ignored through the sequence
// counter.
func (a *App) scheduleGrep() {
	p := a.palette
	if p == nil || p.Kind != "grep" {
		return
	}
	query := string(p.Query)
	a.searchSeq++
	seq := a.searchSeq
	p.All, p.Items = nil, nil
	p.Sel, p.Scroll = 0, 0
	roots := a.workspaceRoots()
	if strings.TrimSpace(query) == "" || len(roots) == 0 || a.root == "" {
		a.searching = false
		return
	}
	fn := a.searchFn
	if fn == nil {
		fn = search.Find
	}
	rootsCopy := append([]string(nil), roots...)
	nestedByRoot := make([][]string, len(rootsCopy))
	for i := range rootsCopy {
		nestedByRoot[i] = a.nestedRootRels(i)
	}
	a.searching = true
	go func() {
		var matches []search.Match
		remaining := grepLimit
		for i, root := range rootsCopy {
			if remaining <= 0 {
				break
			}
			found := fn(root, query, remaining)
			nested := nestedByRoot[i]
			for _, m := range found {
				if underAnyRel(m.Path, nested) {
					continue
				}
				m.Root = i
				matches = append(matches, m)
				remaining--
				if remaining <= 0 {
					break
				}
			}
		}
		a.Post(func() {
			if seq != a.searchSeq || a.palette != p || a.palette.Kind != "grep" || string(a.palette.Query) != query {
				return
			}
			a.applyGrepMatches(matches)
		})
	}()
}

// applyGrepMatches fills the grep palette with search hits.
func (a *App) applyGrepMatches(matches []search.Match) {
	p := a.palette
	if p == nil {
		return
	}
	multi := len(a.workspaceRoots()) > 1
	items := make([]PaletteItem, 0, len(matches))
	for _, m := range matches {
		hit := m
		ic := fileicons.ForFile(hit.Path)
		detail := hit.Path + ":" + itoa(hit.Line)
		if multi {
			detail = a.rootName(hit.Root) + "/" + detail
		}
		items = append(items, PaletteItem{
			Label:     hit.Text,
			Detail:    detail,
			Icon:      ic.Glyph,
			IconColor: ic.Color,
			Positions: hit.Positions,
			Run:       func() { a.openLocationInRoot(hit.Root, hit.Path, hit.Line, hit.Col) },
		})
	}
	p.All = items
	p.Items = items
	p.Sel = 0
	p.Scroll = 0
	a.searching = false
}

func (a *App) handlePaletteKey(ev *tcell.EventKey) {
	p := a.palette
	switch ev.Key() {
	case tcell.KeyEscape:
		a.closePalette()
	case tcell.KeyUp:
		p.move(-1)
	case tcell.KeyDown:
		p.move(1)
	case tcell.KeyPgUp:
		p.move(-8)
	case tcell.KeyPgDn:
		p.move(8)
	case tcell.KeyCtrlP:
		p.move(-1)
	case tcell.KeyCtrlN:
		p.move(1)
	case tcell.KeyEnter:
		if p.Sel >= 0 && p.Sel < len(p.Items) {
			run := p.Items[p.Sel].Run
			a.closePalette()
			if run != nil {
				run()
			}
		}
	case tcell.KeyDelete:
		// Keymap palette: Delete removes the selected shortcut.
		if p.Kind == "keymaps" && p.Sel >= 0 && p.Sel < len(p.Items) && p.Items[p.Sel].Binding != nil {
			b := *p.Items[p.Sel].Binding
			a.closePalette()
			a.removeKeybinding(b)
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if p.Backspace() {
			a.queryChanged(p)
		} else if p.Kind == "grep" {
			a.closePalette()
		}
	case tcell.KeyRune:
		p.Type(ev.Str())
		a.queryChanged(p)
	}
}

func (a *App) drawPalette(c *ui.Canvas) {
	p := a.palette
	if p == nil {
		return
	}
	th := a.th
	boxW := min(76, c.W-6)
	if boxW < 24 {
		boxW = max(10, c.W-2)
	}
	maxRows := 10
	if c.H < 16 {
		maxRows = max(3, c.H-8)
	}
	visible := min(len(p.Items), maxRows)
	if visible == 0 {
		visible = 1
	}
	boxH := 3 + visible + 1
	if boxH > c.H-2 {
		boxH = c.H - 2
	}
	x := (c.W - boxW) / 2
	y := min(max(1, c.H/6), max(1, c.H-boxH-1))
	a.geom.paletteRect = Rect{X: x, Y: y, W: boxW, H: boxH}
	drawPopupBox(c, x, y, boxW, boxH, p.Title, th)

	// Input row.
	ix := x + 2
	ix = c.Put(ix, y+1, 2, glyphPrompt+" ", th.Prompt)
	query := string(p.Query)
	qEnd := c.Put(ix, y+1, boxW-3-(ix-x)-4, query, th.PopupText)
	c.Set(qEnd, y+1, "▏", th.Prompt)
	if p.Kind == "grep" && query == "" && qEnd+2 < x+boxW-2 {
		c.Put(qEnd+1, y+1, x+boxW-2-qEnd-2, "Search workspace…", th.PopupMuted)
	}
	// Match count on the right of the input row.
	count := ui.Fit(itoa(len(p.Items))+" results", boxW/3)
	switch {
	case p.Kind == "grep" && a.searching:
		count = ui.Fit("searching…", boxW/3)
	case p.Kind == "grep" && strings.TrimSpace(query) == "":
		count = ""
	case p.Kind == "grep":
		count = ui.Fit(itoa(len(p.Items))+" matches", boxW/3)
	}
	if count != "" {
		c.PutRight(y+1, x+boxW-2, count, th.PopupMuted)
	}

	// Divider.
	for dx := 1; dx < boxW-1; dx++ {
		c.Set(x+dx, y+2, "─", th.PopupMuted)
	}

	listH := boxH - 4
	if p.Sel < p.Scroll {
		p.Scroll = p.Sel
	}
	if p.Sel >= p.Scroll+listH {
		p.Scroll = p.Sel - listH + 1
	}
	if p.Scroll < 0 {
		p.Scroll = 0
	}
	for i := 0; i < listH; i++ {
		idx := p.Scroll + i
		if idx >= len(p.Items) {
			break
		}
		it := p.Items[idx]
		row := y + 3 + i
		selected := idx == p.Sel
		base := th.PopupText
		muted := th.PopupMuted
		match := th.PopupMatch
		if selected {
			c.Fill(x+1, row, boxW-2, 1, th.PopupSelected)
			base = th.PopupSelected
			muted = th.PopupSelectedMute
			match = th.PopupMatchSel
		}
		bg := base.GetBackground()
		cx := x + 2
		if it.Icon != "" {
			st := a.iconStyle(it.IconColor).Background(bg)
			if selected {
				st = st.Bold(true)
			}
			cx += drawStyledGlyph(c, cx, row, it.Icon, st) + 1
		}
		// Detail is right aligned; reserve room for it.
		detail := it.Detail
		maxDetail := boxW / 3
		if ui.Width(detail) > maxDetail {
			detail = ui.Fit(detail, maxDetail)
		}
		detailW := 0
		if detail != "" {
			detailW = ui.Width(detail) + 2
			c.PutRight(row, x+boxW-2, detail, muted)
		}
		label := it.Label
		labelMax := x + boxW - 2 - detailW - cx
		if ui.Width(label) > labelMax {
			label = ui.Fit(label, max(labelMax, 0))
		}
		posSet := map[int]bool{}
		for _, pos := range it.Positions {
			posSet[pos] = true
		}
		rx := cx
		runes := []rune(label)
		for ri, r := range runes {
			st := base
			if posSet[ri] {
				st = match
			}
			if rx >= x+boxW-2 {
				break
			}
			c.Set(rx, row, string(r), st)
			rx++
		}
	}
	if len(p.Items) == 0 && p.Kind == "grep" {
		msg, st := "Type to search across the workspace", th.PopupMuted
		switch {
		case a.searching:
			msg = "Searching…"
		case strings.TrimSpace(query) != "":
			msg = "No matches for \"" + query + "\""
			st = th.PopupGroup
		}
		c.Put(x+2, y+3, boxW-4, msg, st)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// --- popup box helper ---

func drawPopupBox(c *ui.Canvas, x, y, w, h int, title string, th *theme.Theme) {
	if w < 4 || h < 2 {
		return
	}
	c.Fill(x, y, w, h, th.PopupBg)
	c.Box(x, y, w, h, th.PopupBorder)
	if title != "" {
		label := " " + title + " "
		c.Put(x+2, y, w-4, label, th.PopupTitle)
	}
}

// --- which-key ---

// LeaderEntry is one binding listed by the leader popup.
type LeaderEntry struct {
	Key      rune
	KeyLabel string
	Label    string
	Run      func()
}

// WhichKey is the hint overlay shown while a chord prefix is pending (for
// example after Ctrl+K).
type WhichKey struct {
	Title   string
	Entries []LeaderEntry
}

func (e LeaderEntry) keyLabel() string {
	if e.KeyLabel != "" {
		return e.KeyLabel
	}
	if e.Key != 0 {
		return string(e.Key)
	}
	return "?"
}

func (a *App) drawWhichKey(c *ui.Canvas) {
	wk := a.whichKey
	if wk == nil {
		return
	}
	th := a.th
	title := wk.Title
	if title == "" {
		title = "Ctrl+K leader"
	}
	keyW := 2
	labelW := 0
	for _, e := range wk.Entries {
		keyW = max(keyW, ui.Width(e.keyLabel()))
		labelW = max(labelW, ui.Width(e.Label))
	}
	boxW := min(max(24, keyW+labelW+10), c.W-4)
	boxH := len(wk.Entries) + 3
	x := c.W - boxW - 2
	y := c.H - 1 - boxH - 1
	if len(a.tabs) == 0 {
		y = c.H - boxH - 2
	}
	if y < 1 {
		y = 1
	}
	if x < 1 {
		x = 1
	}
	a.geom.whichRect = Rect{X: x, Y: y, W: boxW, H: boxH}
	drawPopupBox(c, x, y, boxW, boxH, title, th)
	for i, e := range wk.Entries {
		row := y + 1 + i
		cx := x + 2
		cx = c.Put(cx, row, keyW, e.keyLabel(), th.PopupKey)
		cx = c.Put(cx, row, 2, "  ", th.PopupTitle)
		c.Put(cx, row, x+boxW-2-cx, e.Label, th.PopupText)
	}
}

// --- completion popup ---

// CompletionItem is one candidate in the completion menu.
type CompletionItem struct {
	Label            string
	Kind             string
	KindGlyph        string
	KindColor        string
	Detail           string
	InsertText       string
	Doc              string
	FilterText       string
	InsertTextFormat int // 1 plain text, 2 snippet
	origin           int // index into Completion.all / lspItems
	pathMode         bool
}

// Completion is the active completion popup.
type Completion struct {
	Items  []CompletionItem
	Sel    int
	Scroll int
	X, Y   int // anchor cell (cursor position), popup opens below

	all        []CompletionItem // unfiltered items for live filtering
	lspItems   []lsp.CompletionItem
	lspClients []*lsp.Client // server that produced lspItems[i]
	tab        *Tab
	client     *lsp.Client
	pathMode   bool
	pathToken  string
	resolving  map[int]bool
}

// setItems replaces the visible list, resetting selection and scroll.
func (c *Completion) setItems(items []CompletionItem) {
	c.Items = items
	c.Sel = 0
	c.Scroll = 0
}

// updateAnchor positions the popup at the current cursor cell.
func (c *Completion) updateAnchor(t *Tab, a *App) {
	if t == nil || t.Buf == nil {
		return
	}
	cur := t.Buf.Cursor
	c.X = a.geom.editorX + a.geom.gutterW + cur.Col - t.Left
	c.Y = a.geom.editorY + cur.Line - t.Top
}

func (a *App) drawCompletion(c *ui.Canvas) {
	comp := a.comp
	if comp == nil || len(comp.Items) == 0 {
		return
	}
	th := a.th
	listW := 36
	if c.W < 60 {
		listW = max(20, c.W-8)
	}
	sel := comp.Items[comp.Sel]
	docLines := wrapText(sel.Doc, 34, 6)
	showDoc := len(docLines) > 0 && c.W >= 96
	docW := 0
	if showDoc {
		docW = 38
	}
	boxW := listW + docW + 2
	if boxW > c.W-2 {
		boxW = c.W - 2
		showDoc = false
		docW = 0
	}
	rows := min(len(comp.Items), 6)
	if len(docLines)+1 > rows {
		rows = len(docLines) + 1
	}
	boxH := rows + 2
	x := comp.X
	if x+boxW > c.W-1 {
		x = c.W - boxW - 1
	}
	if x < 1 {
		x = 1
	}
	y := comp.Y + 1
	if y+boxH > c.H-2 {
		y = comp.Y - boxH
	}
	if y < 1 {
		y = 1
	}
	a.geom.compRect = Rect{X: x, Y: y, W: boxW, H: boxH}
	drawPopupBox(c, x, y, boxW, boxH, "", th)

	if comp.Sel < comp.Scroll {
		comp.Scroll = comp.Sel
	}
	if comp.Sel >= comp.Scroll+rows {
		comp.Scroll = comp.Sel - rows + 1
	}
	if comp.Scroll < 0 {
		comp.Scroll = 0
	}
	a.geom.completionRowRects = a.geom.completionRowRects[:0]
	for i := 0; i < rows; i++ {
		idx := comp.Scroll + i
		if idx >= len(comp.Items) {
			break
		}
		it := comp.Items[idx]
		row := y + 1 + i
		selected := idx == comp.Sel
		base := th.PopupText
		if selected {
			c.Fill(x+1, row, listW, 1, th.PopupSelected)
			base = th.PopupSelected
		}
		a.geom.completionRowRects = append(a.geom.completionRowRects, Rect{X: x + 1, Y: row, W: listW, H: 1})
		bg := base.GetBackground()
		cx := x + 2
		cx += drawStyledGlyph(c, cx, row, it.KindGlyph, a.iconStyle(it.KindColor).Background(bg)) + 1
		labelMax := listW - (cx - x) - 1
		c.Put(cx, row, labelMax, it.Label, base)
	}
	if showDoc {
		dx := x + 1 + listW
		for yy := y + 1; yy < y+boxH-1; yy++ {
			c.Set(dx, yy, "│", th.PopupDivider)
		}
		tx := dx + 2
		tw := boxW - (tx - x) - 2
		c.Put(tx, y+1, tw, sel.Label, th.PopupMatch)
		sig := wrapOneLine(sel.Detail, tw)
		if sig != "" {
			c.Put(tx, y+2, tw, sig, th.PopupMuted)
		}
		for i, line := range docLines {
			row := y + 3 + i
			if row >= y+boxH-1 {
				break
			}
			c.Put(tx, row, tw, line, th.PopupText)
		}
	}
}

// --- hover popup ---

// Hover is the active hover documentation popup.
type Hover struct {
	Lines []string
	X, Y  int
	// Mouse marks popups opened by pointer hover. They dismiss automatically
	// when the pointer moves off the anchor cell and the popup, while explicit
	// keyboard hovers (Ctrl+K I) stay until Escape or another action.
	Mouse bool
	// HideAt is the fallback auto-dismiss deadline for pointer hovers in
	// terminals that do not report pointer motion outside the editor.
	HideAt time.Time
}

func (a *App) drawHover(c *ui.Canvas) {
	h := a.hover
	if h == nil || len(h.Lines) == 0 {
		return
	}
	th := a.th
	w := 0
	for _, l := range h.Lines {
		w = max(w, ui.Width(l))
	}
	boxW := min(max(24, w+4), c.W-4)
	boxH := len(h.Lines) + 2
	x := h.X
	if x+boxW > c.W-2 {
		x = c.W - boxW - 2
	}
	if x < 1 {
		x = 1
	}
	y := h.Y - boxH
	if y < 1 {
		y = h.Y + 2
	}
	if y+boxH > c.H-2 {
		y = max(1, c.H-2-boxH)
	}
	a.geom.hoverRect = Rect{X: x, Y: y, W: boxW, H: boxH}
	drawPopupBox(c, x, y, boxW, boxH, "", th)
	for i, line := range h.Lines {
		c.Put(x+2, y+1+i, boxW-4, line, th.PopupText)
	}
}

// wrapOneLine trims text to one line with an ellipsis.
func wrapOneLine(text string, width int) string {
	text = strings.ReplaceAll(text, "\n", " ")
	return ui.Fit(strings.TrimSpace(text), width)
}

// wrapText soft-wraps plain text to width columns and at most maxLines rows.
func wrapText(text string, width, maxLines int) []string {
	if text == "" || width <= 0 {
		return nil
	}
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		para = strings.TrimRight(para, " \t")
		if para == "" {
			if len(out) > 0 && len(out) < maxLines && out[len(out)-1] != "" {
				out = append(out, "")
			}
			continue
		}
		line := ""
		for _, word := range strings.Fields(para) {
			switch {
			case line == "":
				line = word
			case ui.Width(line)+1+ui.Width(word) <= width:
				line += " " + word
			default:
				out = append(out, ui.Fit(line, width))
				if len(out) >= maxLines {
					return out
				}
				line = word
			}
		}
		if line != "" {
			out = append(out, ui.Fit(line, width))
		}
		if len(out) >= maxLines {
			break
		}
	}
	if len(out) > maxLines {
		out = out[:maxLines]
	}
	return out
}

// relDir returns the directory of t relative to the workspace for the
// bufferline breadcrumb pill.
func (a *App) relDir(t *Tab) string {
	rel := a.tabRel(t)
	dir := filepath.ToSlash(filepath.Dir(rel))
	if dir == "." {
		return ""
	}
	return dir
}
