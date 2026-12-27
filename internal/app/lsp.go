package app

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/lsp"
)

// LSPManager owns one language server client per language id, started lazily.
type LSPManager struct {
	clients  map[string]*lsp.Client
	starting map[string]bool
	failed   map[string]bool
}

func (m *LSPManager) ensure() {
	if m.clients == nil {
		m.clients = map[string]*lsp.Client{}
		m.starting = map[string]bool{}
		m.failed = map[string]bool{}
	}
}

// CloseLSP shuts down every language server.
func (a *App) CloseLSP() {
	for lang, cl := range a.lspMgr.clients {
		if cl != nil {
			cl.Close()
		}
		delete(a.lspMgr.clients, lang)
	}
}

// lspLanguageID maps our grammar language ids to LSP language identifiers.
func lspLanguageID(lang string) string {
	switch lang {
	case "tsx":
		return "typescriptreact"
	case "jsx":
		return "javascriptreact"
	case "ts":
		return "typescript"
	case "js":
		return "javascript"
	default:
		return lang
	}
}

func (a *App) clientFor(t *Tab) *lsp.Client {
	a.lspMgr.ensure()
	return a.lspMgr.clients[t.Lang]
}

// clientsForTab returns the alive servers for t in preference order. It is
// the hook through which multi-server fallback (T7-07) is layered.
func (a *App) clientsForTab(t *Tab) []*lsp.Client {
	if t == nil {
		return nil
	}
	a.lspMgr.ensure()
	var out []*lsp.Client
	if cl := a.lspMgr.clients[t.Lang]; cl != nil && cl.Alive() {
		out = append(out, cl)
	}
	return out
}

// lspOpen starts the configured server for t's language on first use and
// announces the open document.
func (a *App) lspOpen(t *Tab) {
	if t == nil || t.Buf.Doc.Path == "" {
		return
	}
	a.lspMgr.ensure()
	lang := t.Lang
	if cl := a.lspMgr.clients[lang]; cl != nil {
		if cl.Alive() {
			a.lspSendOpen(cl, t)
		}
		return
	}
	if a.lspMgr.starting[lang] || a.lspMgr.failed[lang] {
		return
	}
	command, ok := a.cfg.LSP[lang]
	if !ok || strings.TrimSpace(command) == "" {
		return
	}
	parts := strings.Fields(command)
	bin := parts[0]
	if _, err := exec.LookPath(bin); err != nil {
		a.logOutput(outputChannelLSP, "warn", "["+lang+"] "+bin+" not found: "+err.Error())
		a.lspMgr.failed[lang] = true
		return
	}
	a.lspMgr.starting[lang] = true
	root := a.root
	args := parts[1:]
	go func() {
		hooks := lsp.Hooks{
			OnDiagnostics: func(path string, diags []lsp.Diagnostic) {
				a.Post(func() { a.applyDiagnostics(path, diags) })
			},
			OnLog: func(line string) {
				a.Post(func() { a.logOutput(outputChannelLSP, "info", "["+lang+"] "+line) })
			},
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		cl, err := lsp.Start(ctx, bin, args, root, hooks)
		cancel()
		a.Post(func() {
			delete(a.lspMgr.starting, lang)
			if err != nil || cl == nil {
				a.lspMgr.failed[lang] = true
				if err != nil {
					a.logOutput(outputChannelLSP, "error", "["+lang+"] failed to start "+bin+": "+err.Error())
				}
				return
			}
			a.lspMgr.clients[lang] = cl
			a.logOutput(outputChannelLSP, "info", "["+lang+"] "+bin+" ready")
			for _, tab := range a.tabs {
				if tab.Lang == lang {
					a.lspSendOpen(cl, tab)
				}
			}
		})
	}()
}

func (a *App) lspSendOpen(cl *lsp.Client, t *Tab) {
	if t.Buf.Doc.Path == "" || t.lspVersion == t.Buf.Doc.Version && t.lspVersion >= 0 {
		return
	}
	t.lspVersion = t.Buf.Doc.Version
	_ = cl.DidOpen(t.Buf.Doc.Path, lspLanguageID(t.Lang), t.Buf.Doc.Text())
}

// lspClose tells the server the document closed.
func (a *App) lspClose(t *Tab) {
	if t == nil || t.Buf.Doc.Path == "" {
		return
	}
	if cl := a.clientFor(t); cl != nil && cl.Alive() {
		_ = cl.DidClose(t.Buf.Doc.Path)
	}
	if a.comp != nil {
		a.comp = nil
	}
}

// lspDidSave notifies the server about a save.
func (a *App) lspDidSave(t *Tab) {
	if cl := a.clientFor(t); cl != nil && cl.Alive() && t.Buf.Doc.Path != "" {
		_ = cl.DidSave(t.Buf.Doc.Path)
	}
}

// lspDidChange debounces a full-text sync and triggers completion after the
// user types an identifier.
func (a *App) lspDidChange(t *Tab) {
	if t == nil || t.Buf.Doc.Path == "" {
		return
	}
	cl := a.clientFor(t)
	if cl == nil || !cl.Alive() {
		return
	}
	t.editSeq++
	seq := t.editSeq
	delay := a.cfg.Autocomplete.Debounce()
	go func() {
		time.Sleep(delay)
		a.Post(func() { a.lspFlushEdit(t, cl, seq) })
	}()
}

func (a *App) lspFlushEdit(t *Tab, cl *lsp.Client, seq int) {
	if t.editSeq != seq || !cl.Alive() || t.Buf.Doc.Path == "" {
		return
	}
	ver := t.Buf.Doc.Version
	if ver == t.lspVersion {
		return
	}
	t.lspVersion = ver
	_ = cl.DidChange(t.Buf.Doc.Path, t.Buf.Doc.Text(), ver)

	cur := t.Buf.Cursor
	line := []rune(t.Buf.Line(cur.Line))
	if t.suppressAuto || a.comp != nil || !a.cfg.Autocomplete.AutoSuggestOn() ||
		a.ActiveTab() != t || a.focus != focusEditor ||
		a.palette != nil || a.input != nil || a.whichKey != nil {
		return
	}
	if cur.Col <= 0 || cur.Col > len(line) || !isIdentRune(line[cur.Col-1]) {
		return
	}
	prefixLen := 0
	for i := cur.Col - 1; i >= 0 && isIdentRune(line[i]); i-- {
		prefixLen++
	}
	if prefixLen >= 2 {
		a.requestCompletion(t, false)
	}
}

// triggerCompletion is the explicit completion request (Ctrl+Space).
func (a *App) triggerCompletion() {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	t.suppressAuto = false
	a.requestCompletion(t, true)
}

func (a *App) requestCompletion(t *Tab, manual bool) {
	cl := a.clientFor(t)
	if cl == nil || !cl.Alive() || t.Buf.Doc.Path == "" {
		if manual {
			if a.lspMgr.starting[t.Lang] {
				a.toast("Language server is still starting…", toastInfo)
			} else {
				a.toast("No language server for "+t.Lang, toastInfo)
			}
		}
		return
	}
	cur := t.Buf.Cursor
	lineText := t.Buf.Line(cur.Line)
	ver := t.Buf.Doc.Version
	seq := t.editSeq
	path := t.Buf.Doc.Path
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		items, err := cl.Completion(ctx, path, cur.Line, cur.Col, lineText)
		cancel()
		if err != nil || len(items) == 0 {
			return
		}
		a.Post(func() {
			if a.ActiveTab() != t || t.Buf.Doc.Version != ver || t.editSeq != seq {
				return
			}
			a.showCompletion(t, cl, items)
		})
	}()
}

// kindBadge maps an LSP CompletionItemKind to a devicon glyph and theme color.
func kindBadge(kind int) (string, string) {
	switch kind {
	case 2, 3, 4: // method, function, constructor
		return "\uea8c", "blue"
	case 5, 10: // field, property
		return "\ueb5f", "cyan"
	case 6: // variable
		return "\uea88", "default"
	case 7, 8, 22: // class, interface, struct
		return "\ueb5b", "yellow"
	case 9: // module
		return "\uea8b", "yellow"
	case 13, 14: // enum, keyword
		return "\ueb62", "magenta"
	case 15: // snippet
		return "\ueb66", "green"
	case 20, 21: // enum member, constant
		return "\ueb5d", "magenta"
	case 24: // operator
		return "\ueb64", "cyan"
	default:
		return "\ueb63", "default"
	}
}

func (a *App) showCompletion(t *Tab, cl *lsp.Client, items []lsp.CompletionItem) {
	if len(items) > 60 {
		items = items[:60]
	}
	kept := append([]lsp.CompletionItem(nil), items...)
	out := make([]CompletionItem, 0, len(items))
	for i, it := range items {
		glyph, color := kindBadge(it.Kind)
		out = append(out, CompletionItem{
			Label:            it.Label,
			FilterText:       it.FilterText,
			KindGlyph:        glyph,
			KindColor:        color,
			Detail:           it.Detail,
			InsertText:       it.InsertText,
			InsertTextFormat: it.InsertTextFormat,
			Doc:              it.Documentation,
			origin:           i,
		})
	}
	comp := &Completion{
		Items:     out,
		all:       out,
		lspItems:  kept,
		tab:       t,
		client:    cl,
		resolving: map[int]bool{},
	}
	comp.updateAnchor(t, a)
	a.comp = comp
	a.hover = nil
	a.resolveSelectedCompletion(comp)
}

// resolveSelectedCompletion asks the server for documentation/detail of the
// selected item (500ms fallback, stale responses ignored).
func (a *App) resolveSelectedCompletion(comp *Completion) {
	if comp == nil || comp.pathMode || comp.client == nil || comp.resolving == nil {
		return
	}
	idx := comp.Sel
	if idx < 0 || idx >= len(comp.lspItems) {
		return
	}
	base := comp.lspItems[idx]
	if base.Documentation != "" || len(base.Data) == 0 || comp.resolving[idx] {
		return
	}
	comp.resolving[idx] = true
	cl := comp.client
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		resolved, err := cl.ResolveCompletion(ctx, base)
		cancel()
		if err != nil {
			return
		}
		a.Post(func() {
			if a.comp != comp || idx >= len(comp.lspItems) {
				return
			}
			if resolved.Documentation != "" {
				comp.lspItems[idx] = resolved
			}
			if idx < len(comp.all) {
				if resolved.Documentation != "" {
					comp.all[idx].Doc = resolved.Documentation
				}
				if resolved.Detail != "" {
					comp.all[idx].Detail = resolved.Detail
				}
			}
			for i := range comp.Items {
				if comp.Items[i].origin != idx {
					continue
				}
				if resolved.Documentation != "" {
					comp.Items[i].Doc = resolved.Documentation
				}
				if resolved.Detail != "" {
					comp.Items[i].Detail = resolved.Detail
				}
			}
		})
	}()
}

// applyDiagnostics stores pushed diagnostics for the matching open tab.
func (a *App) applyDiagnostics(path string, diags []lsp.Diagnostic) {
	clean := filepath.Clean(path)
	for _, t := range a.tabs {
		if t.Buf.Doc.Path == "" || filepath.Clean(t.Buf.Doc.Path) != clean {
			continue
		}
		out := make([]Diagnostic, 0, len(diags))
		for _, d := range diags {
			out = append(out, Diagnostic{
				Line: d.Line, Col: d.Col, EndLine: d.EndLine, EndCol: d.EndCol,
				Severity: d.Severity, Message: d.Message, Source: d.Source,
			})
		}
		t.Diags = out
	}
}

// requestHover asks the server for documentation at the caret.
func (a *App) requestHover() {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	cl := a.clientFor(t)
	if cl == nil || !cl.Alive() || t.Buf.Doc.Path == "" {
		a.toast("No language server for "+t.Lang, toastInfo)
		return
	}
	cur := t.Buf.Cursor
	lineText := t.Buf.Line(cur.Line)
	col := cur.Col
	if runes := []rune(lineText); col >= len(runes) {
		col = max(0, len(runes)-1)
	}
	path := t.Buf.Doc.Path
	x := a.geom.editorX + a.geom.gutterW + cur.Col - t.Left
	y := a.geom.editorY + cur.Line - t.Top
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		text, err := cl.Hover(ctx, path, cur.Line, col, lineText)
		cancel()
		if err != nil {
			return
		}
		a.Post(func() {
			if a.ActiveTab() != t {
				return
			}
			lines := hoverLines(text, 62, 10)
			if len(lines) == 0 {
				a.toast("No hover information", toastInfo)
				return
			}
			a.hover = &Hover{Lines: lines, X: x, Y: y}
			a.comp = nil
		})
	}()
}

// hoverLines turns markdown hover text into wrapped plain lines.
func hoverLines(text string, width, maxLines int) []string {
	var kept []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			continue
		}
		kept = append(kept, line)
	}
	return wrapText(strings.Join(kept, "\n"), width, maxLines)
}
