package app

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/lsp"
)

type codeActionPick struct {
	Action  lsp.CodeAction
	Client  *lsp.Client
	Version int
}

type codeActionRequest struct {
	only        []string
	triggerKind int
	interactive bool
	onSave      bool
	silent      bool
	emptyMsg    string
	onDone      func()
}

// lspPosLess orders two LSP positions.
func lspPosLess(a, b lsp.Position) bool {
	if a.Line != b.Line {
		return a.Line < b.Line
	}
	return a.Character < b.Character
}

func lspDiagRange(d Diagnostic) lsp.Range {
	end := lsp.Position{Line: d.EndLine, Character: d.EndCol}
	start := lsp.Position{Line: d.Line, Character: d.Col}
	if lspPosLess(end, start) {
		end = start
	}
	return lsp.Range{Start: start, End: end}
}

func lspRangesOverlap(a, b lsp.Range) bool {
	return !lspPosLess(a.End, b.Start) && !lspPosLess(b.End, a.Start)
}

func tabPosToLSP(t *Tab, p core.Pos) lsp.Position {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil {
		return lsp.Position{}
	}
	line := p.Line
	if line < 0 {
		line = 0
	}
	if line >= len(t.Buf.Doc.Lines) {
		line = len(t.Buf.Doc.Lines) - 1
	}
	text := t.Buf.Line(line)
	col := p.Col
	if col < 0 {
		col = 0
	}
	if n := len([]rune(text)); col > n {
		col = n
	}
	return lsp.Position{Line: line, Character: lsp.UTF16Col(text, col)}
}

func tabRangeBetween(t *Tab, start, end core.Pos) lsp.Range {
	sp := tabPosToLSP(t, start)
	ep := tabPosToLSP(t, end)
	if lspPosLess(ep, sp) {
		sp, ep = ep, sp
	}
	return lsp.Range{Start: sp, End: ep}
}

// currentCodeActionRange returns the selection range when present, otherwise
// the caret position as an empty range.
func currentCodeActionRange(t *Tab) lsp.Range {
	if t == nil || t.Buf == nil {
		return lsp.Range{}
	}
	if s, e, ok := t.Buf.SelectionRange(); ok {
		return tabRangeBetween(t, s, e)
	}
	p := tabPosToLSP(t, t.Buf.Cursor)
	return lsp.Range{Start: p, End: p}
}

// ownDiagnosticsForRange returns only cl's own diagnostics for t that overlap
// rng (LSP context.diagnostics must never contain another server's results).
func (a *App) ownDiagnosticsForRange(t *Tab, cl *lsp.Client, rng lsp.Range) []lsp.Diagnostic {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil || cl == nil || a.lspDiags == nil {
		return nil
	}
	key := a.clientServerKey(cl)
	if key == "" {
		key = lspServerKey(t.Lang, t.Lang)
	}
	path := filepath.Clean(t.Buf.Doc.Path)
	byServer := a.lspDiags[path]
	if byServer == nil {
		byServer = a.lspDiags[t.Buf.Doc.Path]
	}
	if byServer == nil {
		return nil
	}
	diags := byServer[key]
	if len(diags) == 0 {
		return nil
	}
	out := make([]lsp.Diagnostic, 0, len(diags))
	for _, d := range diags {
		dr := lspDiagRange(d)
		if !lspRangesOverlap(rng, dr) {
			continue
		}
		out = append(out, lsp.Diagnostic{
			Line:     d.Line,
			Col:      d.Col,
			EndLine:  d.EndLine,
			EndCol:   d.EndCol,
			Severity: d.Severity,
			Message:  d.Message,
			Source:   d.Source,
		})
	}
	return out
}

// showCodeActions requests quick fixes and source actions from every server
// and shows them in an interactive picker (T7-14).
func (a *App) showCodeActions() {
	t, ok := a.editableTab()
	if !ok {
		return
	}
	a.startCodeActions(t, codeActionRequest{triggerKind: 1, interactive: true})
}

// organizeImports requests and applies source.organizeImports actions.
func (a *App) organizeImports() {
	a.startSourceAction("source.organizeImports", "No organize-imports action available")
}

// fixAllActions requests and applies source.fixAll actions.
func (a *App) fixAllActions() {
	a.startSourceAction("source.fixAll", "No fix-all action available")
}

func (a *App) startSourceAction(kind, emptyMsg string) {
	t, ok := a.editableTab()
	if !ok {
		return
	}
	a.startCodeActions(t, codeActionRequest{
		only:        []string{kind},
		triggerKind: 1,
		emptyMsg:    emptyMsg,
	})
}

// startCodeActions sends textDocument/codeAction to all clients for t.
func (a *App) startCodeActions(t *Tab, req codeActionRequest) {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil {
		if req.onDone != nil {
			req.onDone()
		}
		return
	}
	if t.Buf.Doc.Path == "" {
		if !req.silent && !req.onSave {
			a.toast("Save the file first", toastInfo)
		}
		if req.onDone != nil {
			req.onDone()
		}
		return
	}
	clients := a.clientsForTab(t)
	if len(clients) == 0 {
		if !req.silent && !req.onSave {
			a.toast("No language server for "+t.Lang, toastInfo)
		}
		if req.onDone != nil {
			req.onDone()
		}
		return
	}
	version := t.Buf.Doc.Version
	rng := currentCodeActionRange(t)
	if req.onSave {
		// Save actions operate on the whole document.
		last := len(t.Buf.Doc.Lines) - 1
		lastText := t.Buf.Line(last)
		rng = lsp.Range{
			Start: lsp.Position{Line: 0},
			End:   lsp.Position{Line: last, Character: lsp.UTF16Col(lastText, len([]rune(lastText)))},
		}
	}
	path := t.Buf.Doc.Path
	diagsByClient := make(map[*lsp.Client][]lsp.Diagnostic, len(clients))
	queryClients := make([]*lsp.Client, 0, len(clients))
	for _, cl := range clients {
		if cl == nil || !cl.Alive() || !cl.Capabilities().Supports("codeAction") {
			continue
		}
		queryClients = append(queryClients, cl)
		diagsByClient[cl] = a.ownDiagnosticsForRange(t, cl, rng)
	}
	if len(queryClients) == 0 {
		if !req.silent && !req.onSave {
			a.toast("Code actions not supported by "+t.Lang+" language server", toastWarn)
		}
		if req.onDone != nil {
			req.onDone()
		}
		return
	}
	a.codeActionSeq++
	seq := a.codeActionSeq
	only := append([]string(nil), req.only...)
	trigger := req.triggerKind
	results := make([]codeActionPick, 0)
	go func() {
		// queryLSPClients fans out concurrently and preserves provider order.
		res := queryLSPClients(queryClients, 5*time.Second, a.lspProviderGracePeriod(),
			func(ctx context.Context, cl *lsp.Client) ([]lsp.CodeAction, error) {
				return cl.CodeAction(ctx, path, rng, diagsByClient[cl], only, trigger)
			})
		var firstErr error
		for i, r := range res {
			if r.Err != nil {
				if firstErr == nil {
					firstErr = r.Err
				}
				continue
			}
			if r.Dropped {
				continue
			}
			for _, action := range r.Val {
				if action.Title == "" {
					continue
				}
				results = append(results, codeActionPick{
					Action:  action,
					Client:  queryClients[i],
					Version: version,
				})
			}
		}
		a.Post(func() {
			a.finishCodeActions(seq, t, results, firstErr, req)
		})
	}()
}

func (a *App) finishCodeActions(seq int, t *Tab, picks []codeActionPick, err error, req codeActionRequest) {
	if seq != a.codeActionSeq || !a.tabOpen(t) {
		return
	}
	if len(picks) == 0 {
		if err != nil {
			a.logOutput(outputChannelLSP, "warn", "code action request failed: "+err.Error())
			if !req.silent && !req.onSave {
				a.toast("Code actions failed: "+err.Error(), toastError)
			}
		} else if !req.silent && !req.onSave {
			a.toast("No code actions available", toastInfo)
		}
		if req.onDone != nil {
			req.onDone()
		}
		return
	}
	if req.interactive {
		a.showCodeActionPalette(t, picks)
		return
	}
	// Direct/source/save actions: apply eligible picks in provider order.
	applied := 0
	for _, pick := range picks {
		if req.onSave && !a.clientOwnsEdits(pick.Client) {
			a.logOutput(outputChannelLSP, "warn", a.clientLabel(pick.Client)+" ignored code action on save from non-primary server")
			continue
		}
		if a.runCodeActionNow(t, pick) {
			applied++
		}
	}
	if applied == 0 {
		if !req.silent && !req.onSave {
			msg := req.emptyMsg
			if msg == "" {
				msg = "No code actions applied"
			}
			a.toast(msg, toastInfo)
		}
	} else if !req.silent && !req.onSave {
		a.toast(fmt.Sprintf("Applied %d code action(s)", applied), toastInfo)
	}
	if req.onDone != nil {
		req.onDone()
	}
}

func (a *App) showCodeActionPalette(t *Tab, picks []codeActionPick) {
	// Preferred actions first, preserving provider order otherwise.
	sorted := append([]codeActionPick(nil), picks...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Action.IsPreferred && !sorted[j].Action.IsPreferred
	})
	multiple := len(sorted) > 0
	if multiple {
		seen := map[*lsp.Client]bool{}
		n := 0
		for _, p := range sorted {
			if !seen[p.Client] {
				seen[p.Client] = true
				n++
			}
		}
		multiple = n > 1
	}
	items := make([]PaletteItem, 0, len(sorted))
	for _, pick := range sorted {
		pick := pick
		label := pick.Action.Title
		if multiple {
			if lbl := a.clientLabel(pick.Client); lbl != "" {
				label = lbl + " " + label
			}
		}
		detail := pick.Action.Kind
		if pick.Action.IsPreferred {
			if detail != "" {
				detail += " · preferred"
			} else {
				detail = "preferred"
			}
		}
		items = append(items, PaletteItem{
			Label:  label,
			Detail: detail,
			Run: func() {
				a.chooseCodeAction(t, pick)
			},
		})
	}
	a.openPalette("Code Actions", "codeactions", items)
}

func (a *App) chooseCodeAction(t *Tab, pick codeActionPick) {
	if !a.tabOpen(t) {
		return
	}
	if pick.Version != t.Buf.Doc.Version {
		a.toast("Code actions are stale; reopen the menu", toastWarn)
		return
	}
	action := pick.Action
	needsResolve := action.Edit == nil && action.Command == nil && len(action.Data) > 0 &&
		pick.Client != nil && pick.Client.Capabilities().CodeActionResolve()
	if !needsResolve {
		a.runResolvedCodeAction(t, pick, action)
		return
	}
	cl := pick.Client
	label := a.clientLabel(cl)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		resolved, err := cl.CodeActionResolve(ctx, action)
		a.Post(func() {
			if !a.tabOpen(t) {
				return
			}
			if err != nil {
				a.logOutput(outputChannelLSP, "warn", label+" codeAction/resolve failed: "+err.Error())
				a.toast("Code action failed: "+err.Error(), toastError)
				return
			}
			a.runResolvedCodeAction(t, pick, resolved)
		})
	}()
}

// runCodeActionNow applies an already-resolved pick synchronously for edits;
// commands execute asynchronously. It reports whether anything was applied.
func (a *App) runCodeActionNow(t *Tab, pick codeActionPick) bool {
	action := pick.Action
	if action.Edit == nil && action.Command == nil && len(action.Data) > 0 &&
		pick.Client != nil && pick.Client.Capabilities().CodeActionResolve() {
		cl := pick.Client
		label := a.clientLabel(cl)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			resolved, err := cl.CodeActionResolve(ctx, action)
			a.Post(func() {
				if err != nil {
					a.logOutput(outputChannelLSP, "warn", label+" codeAction/resolve failed: "+err.Error())
					return
				}
				if a.tabOpen(t) {
					a.runResolvedCodeAction(t, pick, resolved)
				}
			})
		}()
		return true
	}
	return a.runResolvedCodeAction(t, pick, action)
}

// runResolvedCodeAction applies a code action's WorkspaceEdit (primary edit
// owners only) and/or executes its command.
func (a *App) runResolvedCodeAction(t *Tab, pick codeActionPick, action lsp.CodeAction) bool {
	if !a.tabOpen(t) {
		return false
	}
	label := a.clientLabel(pick.Client)
	applied := false
	if action.Edit != nil && !action.Edit.Empty() {
		if !a.clientOwnsEdits(pick.Client) {
			a.logOutput(outputChannelLSP, "warn", label+" ignored code action workspace edit from non-primary server")
			a.toast("Ignored workspace edit from non-primary server "+label, toastWarn)
			return false
		}
		sum, err := a.applyWorkspaceEdit(action.Edit, false)
		if err != nil {
			a.logOutput(outputChannelLSP, "error", label+" code action apply failed: "+err.Error())
			a.toast("Code action failed: "+err.Error(), toastError)
			return false
		}
		if sum.Files > 0 || sum.Created+sum.Renamed+sum.Deleted > 0 {
			applied = true
		}
	}
	if action.Command != nil {
		cmd := action.Command
		cl := pick.Client
		if cl == nil {
			return applied
		}
		applied = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			err := cl.ExecuteCommand(ctx, cmd.Command, cmd.Arguments)
			if err != nil {
				a.Post(func() {
					a.logOutput(outputChannelLSP, "warn", label+" executeCommand "+cmd.Command+" failed: "+err.Error())
					a.toast("Command failed: "+err.Error(), toastError)
				})
			}
		}()
	}
	if applied {
		a.toast("Applied: "+action.Title, toastInfo)
	}
	return applied
}

// runCodeActionsOnSave runs configured lspCodeActionsOnSave kinds after a
// save, then invokes next (used to chain formatOnSave).
func (a *App) runCodeActionsOnSave(t *Tab, next func()) {
	kinds := a.cfg.CodeActionsOnSaveKinds()
	if len(kinds) == 0 || t == nil || t.Buf == nil || t.Buf.Doc == nil || t.Buf.Doc.Path == "" {
		if next != nil {
			next()
		}
		return
	}
	a.startCodeActions(t, codeActionRequest{
		only:        kinds,
		triggerKind: 2,
		onSave:      true,
		silent:      true,
		onDone:      next,
	})
}
