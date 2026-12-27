package app

import (
	"context"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/lsp"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// SignatureInfo is one overload shown in the signature help popup.
type SignatureInfo struct {
	Label  string
	Doc    string
	Params []string
	Docs   []string
}

// SignatureHelp is the active signature help popup (T7-09).
type SignatureHelp struct {
	Signatures  []SignatureInfo
	Active      int
	ActiveParam int
	X, Y        int
	Tab         *Tab
}

// handleSignatureTrigger is called right after "(" or "," is typed. It syncs
// the changed document to the server immediately (so the request sees the new
// character) and then requests signatures; the normal debounced sync becomes
// a no-op because the version is already current.
func (a *App) handleSignatureTrigger(t *Tab, trigger string) {
	if t == nil || t.Buf == nil || t.Term != nil || !a.cfg.Autocomplete.SignatureHelpOn() {
		return
	}
	if a.signatureHelpFn == nil {
		clients := a.clientsForTab(t)
		if len(clients) == 0 || t.Buf.Doc.Path == "" {
			return
		}
		a.syncTabForSignature(t)
	}
	a.triggerSignatureHelp(t, trigger)
}

// clearSignatureHelp dismisses the popup and invalidates in-flight replies.
func (a *App) clearSignatureHelp() {
	a.sigHelp = nil
	a.sigSeq++
}

// triggerSignatureHelp requests signatures at the caret for trigger ("(" or
// ","). Servers with declared trigger characters only fire for those; other
// servers default to "(" and ",". Clients are tried in order and earlier
// non-empty results win.
func (a *App) triggerSignatureHelp(t *Tab, trigger string) {
	if t == nil || t.Buf == nil || t.Term != nil || !a.cfg.Autocomplete.SignatureHelpOn() {
		return
	}
	if t.Buf.Doc.Path == "" || a.ActiveTab() != t || a.focus != focusEditor {
		return
	}
	if trigger == "" {
		return
	}
	cur := t.Buf.Cursor
	lineText := t.Buf.Line(cur.Line)
	path := t.Buf.Doc.Path
	editSeq := t.editSeq
	ver := t.Buf.Doc.Version
	x := a.geom.editorX + a.geom.gutterW + cur.Col - t.Left
	y := a.geom.editorY + cur.Line - t.Top
	a.sigSeq++
	seq := a.sigSeq
	if a.signatureHelpFn != nil {
		help, err := a.signatureHelpFn(t, trigger)
		a.applySignatureHelp(seq, t, editSeq, ver, x, y, help, err)
		return
	}
	clients := a.clientsForTab(t)
	if len(clients) == 0 {
		return
	}
	allowed := false
	for _, cl := range clients {
		triggers := cl.Capabilities().SignatureTriggerCharacters()
		if len(triggers) == 0 {
			if trigger == "(" || trigger == "," {
				allowed = true
			}
		} else {
			for _, ch := range triggers {
				if ch == trigger {
					allowed = true
					break
				}
			}
		}
		if allowed {
			break
		}
	}
	if !allowed {
		return
	}
	go func() {
		help, err := querySignatureHelpOrdered(clients, 2*time.Second, a.lspProviderGracePeriod(), func(ctx context.Context, cl *lsp.Client) (*lsp.SignatureHelp, error) {
			return cl.SignatureHelp(ctx, path, cur.Line, cur.Col, lineText, trigger)
		})
		a.Post(func() {
			a.applySignatureHelp(seq, t, editSeq, ver, x, y, help, err)
		})
	}()
}

// querySignatureHelpOrdered tries servers in provider order and returns the
// first non-empty signature help. With multiple servers, if the primary misses
// the grace period its late reply is dropped so a secondary can answer.
func querySignatureHelpOrdered(clients []*lsp.Client, timeout, grace time.Duration, fn func(context.Context, *lsp.Client) (*lsp.SignatureHelp, error)) (*lsp.SignatureHelp, error) {
	if len(clients) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	type msg struct {
		idx  int
		help *lsp.SignatureHelp
		err  error
	}
	ch := make(chan msg, len(clients))
	for i, cl := range clients {
		go func(idx int, c *lsp.Client) {
			h, err := fn(ctx, c)
			ch <- msg{idx: idx, help: h, err: err}
		}(i, cl)
	}
	res := make([]msg, len(clients))
	done := make([]bool, len(clients))
	valid := func(m msg) bool {
		return m.err == nil && m.help != nil && len(m.help.Signatures) > 0
	}
	var graceC <-chan time.Time
	var timer *time.Timer
	if len(clients) > 1 && grace > 0 {
		timer = time.NewTimer(grace)
		defer timer.Stop()
		graceC = timer.C
	}
	for {
		allDone := true
		for i := range clients {
			if !done[i] {
				allDone = false
				break
			}
			if valid(res[i]) {
				return res[i].help, nil
			}
		}
		if allDone {
			for i := range res {
				if res[i].err != nil {
					return nil, res[i].err
				}
			}
			return nil, nil
		}
		select {
		case m := <-ch:
			if done[m.idx] {
				continue
			}
			done[m.idx] = true
			res[m.idx] = m
			if m.idx == 0 && timer != nil {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				graceC = nil
			}
		case <-graceC:
			graceC = nil
			if !done[0] {
				done[0] = true
				res[0] = msg{idx: 0, err: context.DeadlineExceeded}
			}
		case <-ctx.Done():
			for i := range clients {
				if !done[i] {
					done[i] = true
					res[i] = msg{idx: i, err: ctx.Err()}
				}
			}
			for i := range res {
				if valid(res[i]) {
					return res[i].help, nil
				}
			}
			return nil, ctx.Err()
		}
	}
}

// applySignatureHelp installs a signature response on the UI goroutine. Stale
// replies (newer request, edit, version or tab switch) are discarded.
func (a *App) applySignatureHelp(seq int, t *Tab, editSeq, ver, x, y int, help *lsp.SignatureHelp, err error) {
	if seq != a.sigSeq || a.ActiveTab() != t || t.editSeq != editSeq || t.Buf.Doc.Version != ver {
		return
	}
	if err != nil || help == nil || len(help.Signatures) == 0 {
		a.sigHelp = nil
		return
	}
	out := make([]SignatureInfo, 0, len(help.Signatures))
	for _, s := range help.Signatures {
		info := SignatureInfo{Label: s.Label, Doc: s.Documentation}
		for _, p := range s.Parameters {
			info.Params = append(info.Params, p.Label)
			info.Docs = append(info.Docs, p.Documentation)
		}
		out = append(out, info)
	}
	active := help.ActiveSignature
	if active < 0 || active >= len(out) {
		active = 0
	}
	param := help.ActiveParameter
	if param < 0 {
		param = 0
	}
	if n := len(out[active].Params); n > 0 && param >= n {
		param = n - 1
	}
	a.sigHelp = &SignatureHelp{
		Signatures:  out,
		Active:      active,
		ActiveParam: param,
		X:           x,
		Y:           y,
		Tab:         t,
	}
	a.comp = nil
	a.hover = nil
}

// handleSignatureHelpKey handles Escape (dismiss) and Alt+Up/Down (cycle
// overloads) while signature help is shown. Other keys pass through.
func (a *App) handleSignatureHelpKey(ev *tcell.EventKey) bool {
	sh := a.sigHelp
	if sh == nil {
		return false
	}
	if a.ActiveTab() != sh.Tab {
		a.sigHelp = nil
		return false
	}
	switch ev.Key() {
	case tcell.KeyEscape:
		a.clearSignatureHelp()
		return true
	case tcell.KeyUp:
		if ev.Modifiers()&tcell.ModAlt != 0 {
			a.cycleSignatureHelp(-1)
			return true
		}
	case tcell.KeyDown:
		if ev.Modifiers()&tcell.ModAlt != 0 {
			a.cycleSignatureHelp(1)
			return true
		}
	}
	return false
}

func (a *App) cycleSignatureHelp(delta int) {
	sh := a.sigHelp
	if sh == nil || len(sh.Signatures) == 0 {
		return
	}
	n := len(sh.Signatures)
	sh.Active = (sh.Active + delta + n) % n
	if count := len(sh.Signatures[sh.Active].Params); count > 0 && sh.ActiveParam >= count {
		sh.ActiveParam = count - 1
	}
}

// drawSignatureHelp paints the signature popup below the caret (flipping
// above when there is no room).
func (a *App) drawSignatureHelp(c *ui.Canvas) {
	sh := a.sigHelp
	if sh == nil || len(sh.Signatures) == 0 || a.ActiveTab() != sh.Tab {
		return
	}
	active := sh.Active
	if active < 0 || active >= len(sh.Signatures) {
		active = 0
	}
	sig := sh.Signatures[active]
	th := a.th
	boxW := max(28, min(c.W-4, 80))
	innerW := boxW - 4
	label := wrapOneLine(sig.Label, innerW)
	docLines := wrapText(sig.Doc, innerW, 3)
	paramDoc := ""
	if sh.ActiveParam >= 0 && sh.ActiveParam < len(sig.Docs) {
		paramDoc = sig.Docs[sh.ActiveParam]
	}
	if paramDoc == "" && sh.ActiveParam >= 0 && sh.ActiveParam < len(sig.Params) {
		paramDoc = ""
	}
	paramLines := wrapText(paramDoc, innerW, 2)
	overload := ""
	if len(sh.Signatures) > 1 {
		overload = " " + itoa(active+1) + "/" + itoa(len(sh.Signatures))
	}
	lines := 1 + len(docLines) + len(paramLines)
	boxH := lines + 2
	x := sh.X
	if x+boxW > c.W-1 {
		x = c.W - boxW - 1
	}
	if x < 1 {
		x = 1
	}
	y := sh.Y + 1
	if y+boxH > c.H-2 {
		y = sh.Y - boxH
	}
	if y < 1 {
		y = 1
	}
	drawPopupBox(c, x, y, boxW, boxH, "", th)
	row := y + 1
	labelW := innerW
	if overload != "" {
		labelW = innerW - len([]rune(overload)) - 1
	}
	nextX := c.Put(x+2, row, labelW, label, th.PopupMatch)
	if overload != "" {
		c.Put(min(nextX+1, x+boxW-2-len([]rune(overload))), row, len([]rune(overload)), overload, th.PopupMuted)
	}
	row++
	for _, l := range docLines {
		c.Put(x+2, row, innerW, l, th.PopupText)
		row++
	}
	for _, l := range paramLines {
		c.Put(x+2, row, innerW, l, th.PopupMuted)
		row++
	}
}
