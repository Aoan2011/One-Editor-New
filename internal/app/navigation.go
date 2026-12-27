package app

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/lsp"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// LocationItem is one destination in the multi-result navigation picker.
type LocationItem struct {
	Path    string
	Line    int
	Col     int
	Preview string
}

// LocationPicker is the dropdown shown when navigation returns several
// definitions/implementations/type definitions (T7-11).
type LocationPicker struct {
	Title  string
	Items  []LocationItem
	Sel    int
	Scroll int
	X, Y   int
}

const (
	navDefinition     = "definition"
	navImplementation = "implementation"
	navTypeDefinition = "typeDefinition"
)

func navTitle(kind string) string {
	switch kind {
	case navImplementation:
		return "Implementations"
	case navTypeDefinition:
		return "Type Definitions"
	default:
		return "Definitions"
	}
}

// gotoDefinition jumps to the definition of the symbol at the caret. When
// the server returns several locations a picker is shown instead.
func (a *App) gotoDefinition() { a.navigateTo(navDefinition) }

// goToImplementation jumps to implementations of the symbol at the caret.
func (a *App) goToImplementation() { a.navigateTo(navImplementation) }

// goToTypeDefinition jumps to type definitions of the symbol at the caret.
func (a *App) goToTypeDefinition() { a.navigateTo(navTypeDefinition) }

// navigateTo queries the language server for destination locations and either
// jumps directly (single hit) or opens the multi-result picker. Late replies
// from superseded requests are discarded via navSeq.
func (a *App) navigateTo(kind string) {
	t := a.ActiveTab()
	if t == nil || t.Term != nil {
		a.toast("No active document", toastInfo)
		return
	}
	if t.Buf.Doc.Path == "" {
		a.toast("Save the file first", toastInfo)
		return
	}
	if a.navigateFn != nil {
		a.navSeq++
		seq := a.navSeq
		locs, err := a.navigateFn(t, kind)
		a.applyNavigation(seq, t, kind, locs, err)
		return
	}
	clients := a.clientsForTab(t)
	if len(clients) == 0 {
		a.toast("No language server for "+t.Lang, toastInfo)
		return
	}
	cur := t.Buf.Cursor
	lineText := t.Buf.Line(cur.Line)
	path := t.Buf.Doc.Path
	a.navSeq++
	seq := a.navSeq
	go func() {
		results := queryLSPClients(clients, 2*time.Second, a.lspProviderGracePeriod(), func(ctx context.Context, cl *lsp.Client) ([]lsp.Location, error) {
			switch kind {
			case navImplementation:
				return cl.Implementation(ctx, path, cur.Line, cur.Col, lineText)
			case navTypeDefinition:
				return cl.TypeDefinition(ctx, path, cur.Line, cur.Col, lineText)
			default:
				return cl.DefinitionLocations(ctx, path, cur.Line, cur.Col, lineText)
			}
		})
		var locs []lsp.Location
		var firstErr error
		anySuccess := false
		for _, r := range results {
			if r.Dropped {
				continue
			}
			if r.Err != nil {
				if firstErr == nil {
					firstErr = r.Err
				}
				continue
			}
			anySuccess = true
			locs = append(locs, r.Val...)
		}
		err := firstErr
		if anySuccess {
			err = nil
		}
		a.Post(func() { a.applyNavigation(seq, t, kind, locs, err) })
	}()
}

// applyNavigation installs navigation results on the UI goroutine. Stale
// replies (newer request or different active tab) are dropped.
func (a *App) applyNavigation(seq int, t *Tab, kind string, locs []lsp.Location, err error) {
	if seq != a.navSeq || a.ActiveTab() != t {
		return
	}
	if err != nil {
		a.logOutput(outputChannelLSP, "warn", strings.ToLower(navTitle(kind))+": "+err.Error())
		a.toast(navTitle(kind)+" failed: "+err.Error(), toastError)
		return
	}
	seen := map[string]bool{}
	items := make([]LocationItem, 0, len(locs))
	for _, loc := range locs {
		if loc.Path == "" {
			continue
		}
		path := loc.Path
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		key := path + ":" + itoa(loc.Line) + ":" + itoa(loc.Col)
		if seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, LocationItem{
			Path:    path,
			Line:    loc.Line,
			Col:     loc.Col,
			Preview: referencePreview(path, loc.Line),
		})
	}
	if len(items) == 0 {
		a.toast("No "+strings.ToLower(navTitle(kind))+" found", toastInfo)
		return
	}
	if len(items) == 1 {
		a.jumpToLocation(items[0])
		return
	}
	cur := t.Buf.Cursor
	x := a.geom.editorX + a.geom.gutterW + cur.Col - t.Left
	y := a.geom.editorY + cur.Line - t.Top
	a.locPicker = &LocationPicker{Title: navTitle(kind), Items: items, X: x, Y: y}
	a.comp = nil
	a.hover = nil
	if a.sigHelp != nil {
		a.clearSignatureHelp()
	}
}

// jumpToLocation opens loc and moves the caret to its line/column.
func (a *App) jumpToLocation(loc LocationItem) {
	a.locPicker = nil
	if err := a.OpenPath(loc.Path); err != nil {
		a.toast("Cannot open "+loc.Path+": "+err.Error(), toastError)
		return
	}
	nt := a.ActiveTab()
	if nt == nil || nt.Buf == nil {
		return
	}
	line := loc.Line
	if line < 0 {
		line = 0
	}
	if line >= nt.Buf.LineCount() {
		line = nt.Buf.LineCount() - 1
	}
	col := loc.Col
	if col < 0 {
		col = 0
	}
	if maxCol := nt.Buf.RuneLen(line); col > maxCol {
		col = maxCol
	}
	nt.Buf.MoveTo(line, col, false)
	nt.freeScroll = false
}

// handleLocationPickerKey routes keys while the location picker is open.
func (a *App) handleLocationPickerKey(ev *tcell.EventKey) bool {
	p := a.locPicker
	if p == nil {
		return false
	}
	switch ev.Key() {
	case tcell.KeyEscape:
		a.locPicker = nil
		return true
	case tcell.KeyUp:
		if p.Sel > 0 {
			p.Sel--
		}
		return true
	case tcell.KeyDown:
		if p.Sel < len(p.Items)-1 {
			p.Sel++
		}
		return true
	case tcell.KeyPgUp:
		p.Sel -= 8
		if p.Sel < 0 {
			p.Sel = 0
		}
		return true
	case tcell.KeyPgDn:
		p.Sel += 8
		if p.Sel >= len(p.Items) {
			p.Sel = len(p.Items) - 1
		}
		if p.Sel < 0 {
			p.Sel = 0
		}
		return true
	case tcell.KeyEnter, tcell.KeyTab:
		if p.Sel >= 0 && p.Sel < len(p.Items) {
			loc := p.Items[p.Sel]
			a.locPicker = nil
			a.jumpToLocation(loc)
		} else {
			a.locPicker = nil
		}
		return true
	}
	// Other keys dismiss the picker and are handled normally.
	a.locPicker = nil
	return false
}

// acceptLocation selects item idx from the picker (used by mouse clicks).
func (a *App) acceptLocation(idx int) {
	p := a.locPicker
	if p == nil || idx < 0 || idx >= len(p.Items) {
		return
	}
	loc := p.Items[idx]
	a.locPicker = nil
	a.jumpToLocation(loc)
}

func (a *App) locationLabel(it LocationItem) string {
	path := it.Path
	if a.root != "" {
		if rel, err := filepath.Rel(a.root, it.Path); err == nil && !strings.HasPrefix(rel, "..") {
			path = filepath.ToSlash(rel)
		}
	}
	return path + ":" + itoa(it.Line+1) + ":" + itoa(it.Col+1)
}

// drawLocationPicker paints the multi-result navigation dropdown.
func (a *App) drawLocationPicker(c *ui.Canvas) {
	p := a.locPicker
	if p == nil || len(p.Items) == 0 {
		return
	}
	th := a.th
	boxW := min(max(44, c.W/2), c.W-4)
	if boxW < 20 {
		boxW = max(10, c.W-2)
	}
	rows := min(len(p.Items), 8)
	boxH := rows + 3 // title + rows + footer hint? title included in box
	x := p.X
	if x+boxW > c.W-1 {
		x = c.W - boxW - 1
	}
	if x < 1 {
		x = 1
	}
	y := p.Y + 1
	if y+boxH > c.H-2 {
		y = p.Y - boxH
	}
	if y < 1 {
		y = 1
	}
	a.geom.locRect = Rect{X: x, Y: y, W: boxW, H: boxH}
	a.geom.locRowRects = a.geom.locRowRects[:0]
	drawPopupBox(c, x, y, boxW, boxH, p.Title, th)
	if p.Sel < p.Scroll {
		p.Scroll = p.Sel
	}
	if p.Sel >= p.Scroll+rows {
		p.Scroll = p.Sel - rows + 1
	}
	if p.Scroll < 0 {
		p.Scroll = 0
	}
	for i := 0; i < rows; i++ {
		idx := p.Scroll + i
		if idx >= len(p.Items) {
			break
		}
		it := p.Items[idx]
		row := y + 1 + i
		base := th.PopupText
		if idx == p.Sel {
			c.Fill(x+1, row, boxW-2, 1, th.PopupSelected)
			base = th.PopupSelected
		}
		a.geom.locRowRects = append(a.geom.locRowRects, Rect{X: x + 1, Y: row, W: boxW - 2, H: 1})
		label := a.locationLabel(it)
		cx := c.Put(x+2, row, boxW-4, label, base)
		if it.Preview != "" && cx+2 < x+boxW-2 {
			c.Put(cx+2, row, x+boxW-2-(cx+2), it.Preview, th.PopupMuted)
		}
	}
	footerRow := y + 1 + rows
	c.Put(x+2, footerRow, boxW-4, "↑↓ Select  Enter Go  Esc Cancel", th.PopupMuted)
}
