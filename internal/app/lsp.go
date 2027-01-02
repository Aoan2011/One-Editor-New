package app

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/lsp"
)

// LSPManager owns the language server clients for each language id, started
// lazily. clients/starting/failed are the primary (legacy) per-language maps;
// instances and the *Keys maps track every configured server instance.
type LSPManager struct {
	clients  map[string]*lsp.Client
	starting map[string]bool
	failed   map[string]bool

	instances    map[string]map[string]*lsp.Client // lang -> server id -> client
	startingKeys map[string]bool                   // lang\x00id
	failedKeys   map[string]bool
	clientKey    map[*lsp.Client]string
	clientLang   map[*lsp.Client]string
	clientID     map[*lsp.Client]string

	// Crash/restart bookkeeping (T7-18). crashes counts unexpected exits per
	// lang\x00id key until a manual restart resets it; notifiedMissing avoids
	// repeating the "binary not found" toast on every open.
	crashes         map[string]int
	notifiedMissing map[string]bool
}

func (m *LSPManager) ensure() {
	if m.clients == nil {
		m.clients = map[string]*lsp.Client{}
	}
	if m.starting == nil {
		m.starting = map[string]bool{}
	}
	if m.failed == nil {
		m.failed = map[string]bool{}
	}
	if m.instances == nil {
		m.instances = map[string]map[string]*lsp.Client{}
	}
	if m.startingKeys == nil {
		m.startingKeys = map[string]bool{}
	}
	if m.failedKeys == nil {
		m.failedKeys = map[string]bool{}
	}
	if m.clientKey == nil {
		m.clientKey = map[*lsp.Client]string{}
	}
	if m.clientLang == nil {
		m.clientLang = map[*lsp.Client]string{}
	}
	if m.clientID == nil {
		m.clientID = map[*lsp.Client]string{}
	}
	if m.crashes == nil {
		m.crashes = map[string]int{}
	}
	if m.notifiedMissing == nil {
		m.notifiedMissing = map[string]bool{}
	}
}

// CloseLSP shuts down every language server.
func (a *App) CloseLSP() {
	a.CloseDebug()
	a.lspMgr.ensure()
	closed := map[*lsp.Client]bool{}
	for _, byID := range a.lspMgr.instances {
		for _, cl := range byID {
			if cl != nil && !closed[cl] {
				cl.Close()
				closed[cl] = true
			}
		}
	}
	for _, cl := range a.lspMgr.clients {
		if cl != nil && !closed[cl] {
			cl.Close()
			closed[cl] = true
		}
	}
	a.lspMgr = LSPManager{}
	a.lspDiags = nil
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

// clientsForLang returns the alive servers for lang in provider order.
func (a *App) clientsForLang(lang string) []*lsp.Client {
	if lang == "" {
		return nil
	}
	a.lspMgr.ensure()
	var out []*lsp.Client
	seen := map[*lsp.Client]bool{}
	for _, spec := range a.cfg.ServersForLanguage(lang) {
		byID := a.lspMgr.instances[lang]
		if byID == nil {
			continue
		}
		cl := byID[spec.ID]
		if cl != nil && cl.Alive() && !seen[cl] {
			seen[cl] = true
			out = append(out, cl)
		}
	}
	// Fallback for tests or legacy callers that populated clients directly.
	if cl := a.lspMgr.clients[lang]; cl != nil && cl.Alive() && !seen[cl] {
		out = append(out, cl)
	}
	return out
}

// clientsForTab returns the alive servers for t in preference order.
func (a *App) clientsForTab(t *Tab) []*lsp.Client {
	if t == nil {
		return nil
	}
	return a.clientsForLang(t.Lang)
}

// clientFor returns the first alive server for t (the primary when present).
func (a *App) clientFor(t *Tab) *lsp.Client {
	if t == nil {
		return nil
	}
	if clients := a.clientsForTab(t); len(clients) > 0 {
		return clients[0]
	}
	a.lspMgr.ensure()
	return a.lspMgr.clients[t.Lang]
}

// clientForLang returns the first alive server for lang.
func (a *App) clientForLang(lang string) *lsp.Client {
	if clients := a.clientsForLang(lang); len(clients) > 0 {
		return clients[0]
	}
	a.lspMgr.ensure()
	return a.lspMgr.clients[lang]
}

// clientServerKey returns the lang\x00id key for a registered client.
func (a *App) clientServerKey(cl *lsp.Client) string {
	if cl == nil {
		return ""
	}
	a.lspMgr.ensure()
	if key := a.lspMgr.clientKey[cl]; key != "" {
		return key
	}
	if lang := a.lspMgr.clientLang[cl]; lang != "" {
		id := a.lspMgr.clientID[cl]
		if id == "" {
			id = lang
		}
		return lspServerKey(lang, id)
	}
	return ""
}

func (a *App) anyLSPStarting(lang string) bool {
	a.lspMgr.ensure()
	if a.lspMgr.starting[lang] {
		return true
	}
	for _, spec := range a.cfg.ServersForLanguage(lang) {
		if a.lspMgr.startingKeys[lspServerKey(lang, spec.ID)] {
			return true
		}
	}
	return false
}

// retireServer closes and forgets one server instance, clearing its
// per-server diagnostics and state so the next lspOpen can restart it.
func (a *App) retireServer(lang, id string) {
	a.lspMgr.ensure()
	key := lspServerKey(lang, id)
	if byID := a.lspMgr.instances[lang]; byID != nil {
		if cl := byID[id]; cl != nil {
			cl.Close()
			delete(a.lspMgr.clientKey, cl)
			delete(a.lspMgr.clientLang, cl)
			delete(a.lspMgr.clientID, cl)
			delete(byID, id)
			if a.lspMgr.clients[lang] == cl {
				delete(a.lspMgr.clients, lang)
			}
		}
		if len(byID) == 0 {
			delete(a.lspMgr.instances, lang)
		}
	}
	delete(a.lspMgr.startingKeys, key)
	delete(a.lspMgr.failedKeys, key)
	// Forget this instance's per-tab document versions so a replacement
	// server receives didOpen instead of being skipped as up to date.
	for _, t := range a.tabs {
		if t != nil && t.lspVersions != nil {
			delete(t.lspVersions, key)
		}
	}
	a.clearServerDiagnostics(key)
	if id == a.primaryServerID(lang) {
		delete(a.lspMgr.failed, lang)
		delete(a.lspMgr.starting, lang)
	}
}

// lspOpen starts every configured server for t's language on first use and
// announces the open document to each of them.
func (a *App) lspOpen(t *Tab) {
	if t == nil || t.Buf == nil || t.Buf.Doc.Path == "" {
		return
	}
	if !a.cfg.LSPEnabledOn() {
		return
	}
	a.lspMgr.ensure()
	lang := t.Lang
	specs := a.cfg.ServersForLanguage(lang)
	if len(specs) == 0 {
		return
	}
	root := a.root
	for _, spec := range specs {
		spec := spec
		key := lspServerKey(lang, spec.ID)
		if byID := a.lspMgr.instances[lang]; byID != nil {
			if cl := byID[spec.ID]; cl != nil {
				if cl.Alive() {
					a.lspSendOpenKey(cl, key, t)
					continue
				}
				// Dead instance: retire it (and its diagnostics) and restart.
				a.retireServer(lang, spec.ID)
			}
		}
		if a.lspMgr.startingKeys[key] || a.lspMgr.failedKeys[key] {
			continue
		}
		parts := strings.Fields(spec.Command)
		if len(parts) == 0 {
			continue
		}
		bin := parts[0]
		label := lspServerLabel(lang, spec.ID)
		// Binary lookup (LookPath) scans PATH and can take hundreds of
		// milliseconds on Windows; keep it off the UI goroutine so opening the
		// first file/displaying the first frame never blocks on LSP discovery.
		a.lspMgr.startingKeys[key] = true
		if spec.Primary {
			a.lspMgr.starting[lang] = true
		}
		args := append([]string(nil), parts[1:]...)
		effectiveSettings := a.effectiveLSPSettings(spec)
		initOptions := a.effectiveLSPInitializationOptions(spec, lang)
		go func(spec config.LSPServerConfig, key, label string, bin string, args []string, effectiveSettings, initOptions any) {
			ownsEdits := spec.Primary
			serverID := spec.ID
			resolved, lookErr := exec.LookPath(bin)
			if lookErr != nil {
				a.Post(func() {
					a.lspMgr.ensure()
					delete(a.lspMgr.startingKeys, key)
					if ownsEdits {
						delete(a.lspMgr.starting, lang)
					}
					a.lspMgr.failedKeys[key] = true
					if ownsEdits {
						a.lspMgr.failed[lang] = true
					}
					a.notifyMissingLSPServer(lang, spec, label, bin, lookErr)
				})
				return
			}
			hooks := lsp.Hooks{
				OnDiagnostics: func(path string, diags []lsp.Diagnostic) {
					a.Post(func() { a.applyServerDiagnostics(key, path, diags) })
				},
				OnLog: func(line string) {
					a.Post(func() { a.logOutput(outputChannelLSP, "info", label+" "+line) })
				},
				OnApplyEdit: func(edit *lsp.WorkspaceEdit) bool {
					if !ownsEdits {
						a.Post(func() {
							a.logOutput(outputChannelLSP, "warn", label+" ignored workspace/applyEdit from non-primary server")
						})
						return false
					}
					if edit == nil || edit.Empty() {
						return true
					}
					type applyOutcome struct {
						ok  bool
						sum workspaceEditSummary
						err error
					}
					res := make(chan applyOutcome, 1)
					job := func() {
						sum, err := a.applyWorkspaceEdit(edit, a.cfg.LSPSaveOnRenameOn())
						if err != nil {
							a.logOutput(outputChannelLSP, "error", label+" workspace/applyEdit failed: "+err.Error())
							a.toast("Workspace edit failed: "+err.Error(), toastError)
						} else {
							a.logOutput(outputChannelLSP, "info", fmt.Sprintf("%s applied workspace/applyEdit (%d file(s))", label, sum.Files))
						}
						res <- applyOutcome{ok: err == nil, sum: sum, err: err}
					}
					timer := time.NewTimer(2 * time.Second)
					select {
					case a.updates <- job:
						timer.Stop()
					case <-timer.C:
						a.Post(func() {
							a.logOutput(outputChannelLSP, "warn", label+" workspace/applyEdit timed out waiting for UI")
						})
						return false
					}
					select {
					case out := <-res:
						return out.ok
					case <-time.After(5 * time.Second):
						return false
					}
				},
				OnRefresh: func(kind string) {
					switch kind {
					case "diagnostic":
						a.Post(func() { a.requestWorkspaceDiagnosticsForLang(lang) })
					case "inlayHint":
						a.Post(func() { a.refreshInlayHintsForLang(lang) })
					case "documentSymbol":
						a.Post(func() { a.refreshOutlineIfVisible() })
					}
				},
				OnExit: func(exitErr error) {
					a.Post(func() { a.handleLSPServerExit(lang, serverID, key, label, exitErr) })
				},
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			cl, err := lsp.StartWithOptions(ctx, lsp.StartOptions{
				Command:               resolved,
				Args:                  args,
				Root:                  root,
				Hooks:                 hooks,
				Env:                   spec.Env,
				InitializationOptions: initOptions,
				Settings:              effectiveSettings,
			})
			cancel()
			a.Post(func() {
				a.lspMgr.ensure()
				delete(a.lspMgr.startingKeys, key)
				if ownsEdits {
					delete(a.lspMgr.starting, lang)
				}
				if err != nil || cl == nil {
					a.lspMgr.failedKeys[key] = true
					if ownsEdits {
						a.lspMgr.failed[lang] = true
					}
					if err != nil {
						a.logOutput(outputChannelLSP, "error", label+" failed to start "+bin+": "+err.Error())
					}
					return
				}
				byID := a.lspMgr.instances[lang]
				if byID == nil {
					byID = map[string]*lsp.Client{}
					a.lspMgr.instances[lang] = byID
				}
				delete(a.lspMgr.failedKeys, key)
				if ownsEdits {
					delete(a.lspMgr.failed, lang)
				}
				byID[serverID] = cl
				a.lspMgr.clientKey[cl] = key
				a.lspMgr.clientLang[cl] = lang
				a.lspMgr.clientID[cl] = serverID
				if ownsEdits {
					a.lspMgr.clients[lang] = cl
				}
				a.logOutput(outputChannelLSP, "info", label+" "+bin+" ready")
				for _, tab := range a.tabs {
					if tab != nil && tab.Lang == lang {
						a.lspSendOpenKey(cl, key, tab)
						a.requestInlayHints(tab)
					}
				}
				a.refreshOutlineIfVisible()
				if cl.Capabilities().DiagnosticWorkspace() {
					a.requestWorkspaceDiagnostics(key, cl)
				}
			})
		}(spec, key, label, bin, args, effectiveSettings, initOptions)
	}
}

// lspResetTabVersions forgets which document versions were sent so every
// server gets a fresh didOpen after a language switch.
func (a *App) lspResetTabVersions(t *Tab) {
	if t == nil {
		return
	}
	t.lspVersions = nil
	t.lspVersion = -1
	t.inlayHints = nil
	t.inlayHintSeq++
}

// lspSendOpenKey announces one open document to one server if the server has
// not seen the current version.
func (a *App) lspSendOpenKey(cl *lsp.Client, key string, t *Tab) {
	if cl == nil || t == nil || t.Buf == nil || t.Buf.Doc.Path == "" {
		return
	}
	ver := t.Buf.Doc.Version
	if t.lspVersions == nil {
		t.lspVersions = map[string]int{}
	}
	if v, ok := t.lspVersions[key]; ok && v == ver {
		return
	}
	t.lspVersions[key] = ver
	if t.lspVersion < 0 {
		t.lspVersion = ver
	}
	_ = cl.DidOpen(t.Buf.Doc.Path, lspLanguageID(t.Lang), t.Buf.Doc.Text())
}

// lspSendOpen is the legacy single-client helper used by tests.
func (a *App) lspSendOpen(cl *lsp.Client, t *Tab) {
	key := a.clientServerKey(cl)
	if key == "" && t != nil {
		key = lspServerKey(t.Lang, t.Lang)
	}
	a.lspSendOpenKey(cl, key, t)
}

// lspClose tells every server for the tab's language that the document closed.
func (a *App) lspClose(t *Tab) {
	if t == nil || t.Buf == nil {
		return
	}
	if t.Buf.Doc.Path == "" {
		t.Diags = nil
		t.inlayHints = nil
		t.inlayHintSeq++
		return
	}
	seen := map[*lsp.Client]bool{}
	for _, cl := range a.clientsForTab(t) {
		if cl == nil || !cl.Alive() || seen[cl] {
			continue
		}
		seen[cl] = true
		_ = cl.DidClose(t.Buf.Doc.Path)
	}
	// Reset versions so a reopened tab announces the document again.
	for key := range t.lspVersions {
		if strings.HasPrefix(key, t.Lang+"\x00") {
			delete(t.lspVersions, key)
		}
	}
	t.lspVersion = -1
	t.inlayHints = nil
	t.inlayHintSeq++
	if a.comp != nil {
		a.comp = nil
	}
	a.clearClosedTabDiagnostics(t)
}

// lspCloseLanguage closes the document on every server belonging to lang.
func (a *App) lspCloseLanguage(t *Tab, lang string) {
	if t == nil || t.Buf == nil || t.Buf.Doc.Path == "" || lang == "" {
		return
	}
	for _, cl := range a.clientsForLang(lang) {
		if cl != nil && cl.Alive() {
			_ = cl.DidClose(t.Buf.Doc.Path)
		}
	}
	for key := range t.lspVersions {
		if strings.HasPrefix(key, lang+"\x00") {
			delete(t.lspVersions, key)
		}
	}
	t.lspVersion = -1
	t.inlayHints = nil
	t.inlayHintSeq++
}

// lspDidSave notifies every server for the tab's language about a save.
func (a *App) lspDidSave(t *Tab) {
	if t == nil || t.Buf == nil || t.Buf.Doc.Path == "" {
		return
	}
	seen := map[*lsp.Client]bool{}
	for _, cl := range a.clientsForTab(t) {
		if cl == nil || !cl.Alive() || seen[cl] {
			continue
		}
		seen[cl] = true
		_ = cl.DidSave(t.Buf.Doc.Path)
	}
}

// lspDidChange debounces a full-text sync and triggers completion after the
// user types an identifier.
func (a *App) lspDidChange(t *Tab) {
	if t == nil || t.Buf == nil || t.Buf.Doc.Path == "" {
		return
	}
	if len(a.clientsForTab(t)) == 0 {
		return
	}
	t.editSeq++
	seq := t.editSeq
	delay := a.cfg.Autocomplete.Debounce()
	go func() {
		time.Sleep(delay)
		a.Post(func() { a.lspFlushEdit(t, seq) })
	}()
}

func (a *App) lspFlushEdit(t *Tab, seq int) {
	if t == nil || t.Buf == nil || t.editSeq != seq || t.Buf.Doc.Path == "" {
		return
	}
	clients := a.clientsForTab(t)
	if len(clients) == 0 {
		return
	}
	ver := t.Buf.Doc.Version
	if t.lspVersions == nil {
		t.lspVersions = map[string]int{}
	}
	changed := false
	for _, cl := range clients {
		key := a.clientServerKey(cl)
		if key == "" {
			key = lspServerKey(t.Lang, t.Lang)
		}
		if v, ok := t.lspVersions[key]; ok && v == ver {
			continue
		}
		t.lspVersions[key] = ver
		_ = cl.DidChange(t.Buf.Doc.Path, t.Buf.Doc.Text(), ver)
		changed = true
	}
	if !changed {
		return
	}
	t.lspVersion = ver
	a.requestInlayHints(t)
	a.scheduleOutlineRefresh()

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

// syncTabForSignature sends any pending document version to every server
// immediately before a signatureHelp request, bypassing the edit debounce.
func (a *App) syncTabForSignature(t *Tab) {
	if t == nil || t.Buf == nil || t.Buf.Doc.Path == "" {
		return
	}
	if t.lspVersions == nil {
		t.lspVersions = map[string]int{}
	}
	ver := t.Buf.Doc.Version
	for _, cl := range a.clientsForTab(t) {
		key := a.clientServerKey(cl)
		if key == "" {
			key = lspServerKey(t.Lang, t.Lang)
		}
		if v, ok := t.lspVersions[key]; ok && v == ver {
			continue
		}
		t.lspVersions[key] = ver
		_ = cl.DidChange(t.Buf.Doc.Path, t.Buf.Doc.Text(), ver)
	}
	t.lspVersion = ver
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

// completionSource pairs one completion item with the server that produced it
// so completionItem/resolve goes back to the right server.
type completionSource struct {
	client *lsp.Client
	item   lsp.CompletionItem
}

func (a *App) requestCompletion(t *Tab, manual bool) {
	if t == nil || t.Buf == nil || t.Buf.Doc.Path == "" {
		return
	}
	clients := a.clientsForTab(t)
	if len(clients) == 0 {
		if manual {
			if a.anyLSPStarting(t.Lang) {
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
	timeout := 2 * time.Second
	grace := a.lspProviderGracePeriod()
	go func() {
		results := queryLSPClients(clients, timeout, grace, func(ctx context.Context, cl *lsp.Client) ([]lsp.CompletionItem, error) {
			return cl.Completion(ctx, path, cur.Line, cur.Col, lineText)
		})
		type itemKey struct {
			label string
			kind  int
		}
		seen := map[itemKey]bool{}
		var sources []completionSource
		for i, r := range results {
			if r.Dropped || r.Err != nil {
				continue
			}
			for _, it := range r.Val {
				key := itemKey{label: it.Label, kind: it.Kind}
				if it.Label == "" {
					key.label = it.InsertText
				}
				if seen[key] {
					continue
				}
				seen[key] = true
				sources = append(sources, completionSource{client: clients[i], item: it})
			}
		}
		if len(sources) == 0 {
			return
		}
		a.Post(func() {
			if a.ActiveTab() != t || t.Buf.Doc.Version != ver || t.editSeq != seq {
				return
			}
			a.showCompletionSources(t, sources)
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
	sources := make([]completionSource, len(items))
	for i, it := range items {
		sources[i] = completionSource{client: cl, item: it}
	}
	a.showCompletionSources(t, sources)
}

func (a *App) showCompletionSources(t *Tab, sources []completionSource) {
	if len(sources) > 60 {
		sources = sources[:60]
	}
	kept := make([]lsp.CompletionItem, len(sources))
	clients := make([]*lsp.Client, len(sources))
	out := make([]CompletionItem, 0, len(sources))
	for i, src := range sources {
		kept[i] = src.item
		clients[i] = src.client
		glyph, color := kindBadge(src.item.Kind)
		out = append(out, CompletionItem{
			Label:            src.item.Label,
			FilterText:       src.item.FilterText,
			KindGlyph:        glyph,
			KindColor:        color,
			Detail:           src.item.Detail,
			InsertText:       src.item.InsertText,
			InsertTextFormat: src.item.InsertTextFormat,
			Doc:              src.item.Documentation,
			origin:           i,
		})
	}
	var primary *lsp.Client
	for _, cl := range clients {
		if cl != nil {
			primary = cl
			break
		}
	}
	comp := &Completion{
		Items:      out,
		all:        out,
		lspItems:   kept,
		lspClients: clients,
		tab:        t,
		client:     primary,
		resolving:  map[int]bool{},
	}
	comp.updateAnchor(t, a)
	a.comp = comp
	a.hover = nil
	a.resolveSelectedCompletion(comp)
}

// resolveSelectedCompletion asks the originating server for documentation and
// detail of the selected item (500ms fallback, stale responses ignored).
func (a *App) resolveSelectedCompletion(comp *Completion) {
	if comp == nil || comp.pathMode || comp.resolving == nil || len(comp.Items) == 0 {
		return
	}
	vis := comp.Sel
	if vis < 0 || vis >= len(comp.Items) {
		return
	}
	idx := comp.Items[vis].origin
	if idx < 0 || idx >= len(comp.lspItems) {
		return
	}
	base := comp.lspItems[idx]
	if base.Documentation != "" || len(base.Data) == 0 || comp.resolving[idx] {
		return
	}
	cl := comp.client
	if idx < len(comp.lspClients) && comp.lspClients[idx] != nil {
		cl = comp.lspClients[idx]
	}
	if cl == nil {
		return
	}
	comp.resolving[idx] = true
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

// applyDiagnostics stores pushed diagnostics for the matching open tab
// (single-server legacy helper; multi-server hooks use applyServerDiagnostics).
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

// requestHover asks for diagnostics and documentation at the caret, placing
// diagnostics before LSP responses in the popup.
func (a *App) requestHover() {
	t := a.ActiveTab()
	if t == nil || t.Buf == nil {
		return
	}
	if !a.cfg.LSPHoverOn() {
		a.hover = nil
		return
	}
	cur := t.Buf.Cursor
	lineText := t.Buf.Line(cur.Line)
	col := cur.Col
	if runes := []rune(lineText); col >= len(runes) {
		col = max(0, len(runes)-1)
	}
	x := a.geom.editorX + a.geom.gutterW + cur.Col - t.Left
	y := a.geom.editorY + cur.Line - t.Top
	a.requestHoverAt(t, cur.Line, col, x, y)
}

// requestHoverAt requests hover content for a buffer position and anchors the
// popup at screen coordinates x,y. Diagnostics take priority over server docs;
// server answers are appended in provider order. The optional fromMouse flag
// marks pointer-triggered popups so they dismiss when the pointer leaves.
func (a *App) requestHoverAt(t *Tab, line, col, x, y int, fromMouse ...bool) {
	if t == nil || t.Buf == nil {
		return
	}
	mouse := len(fromMouse) > 0 && fromMouse[0]
	setHover := func(lines []string) {
		a.hover = &Hover{Lines: lines, X: x, Y: y, Mouse: mouse}
		if mouse {
			a.hover.HideAt = a.now().Add(20 * time.Second)
		}
	}
	if tip, ok := a.inlayHintTooltipAt(t, x, y); ok {
		a.mouseHover = nil
		a.hoverSeq++
		if lines := hoverLines(tip, 62, 10); len(lines) > 0 {
			setHover(lines)
			a.comp = nil
		}
		return
	}
	a.mouseHover = nil
	local := a.hoverDiagnosticsAt(t, line, col)
	if t.Buf.Doc.Path == "" {
		if len(local) == 0 {
			a.toast("No language server for "+t.Lang, toastInfo)
			return
		}
		setHover(hoverLines(strings.Join(local, "\n"), 62, 10))
		a.comp = nil
		return
	}
	clients := a.clientsForTab(t)
	if len(clients) == 0 {
		if len(local) == 0 {
			a.toast("No language server for "+t.Lang, toastInfo)
			return
		}
		setHover(hoverLines(strings.Join(local, "\n"), 62, 10))
		a.comp = nil
		return
	}
	lineText := t.Buf.Line(line)
	if runes := []rune(lineText); col >= len(runes) {
		col = max(0, len(runes)-1)
	}
	path := t.Buf.Doc.Path
	a.hoverSeq++
	seq := a.hoverSeq
	timeout := 2 * time.Second
	grace := a.lspProviderGracePeriod()
	go func() {
		results := queryLSPClients(clients, timeout, grace, func(ctx context.Context, cl *lsp.Client) (string, error) {
			return cl.Hover(ctx, path, line, col, lineText)
		})
		var parts []string
		anyOK := false
		for _, r := range results {
			if r.Dropped || r.Err != nil {
				continue
			}
			anyOK = true
			if s := strings.TrimSpace(r.Val); s != "" {
				parts = append(parts, s)
			}
		}
		a.Post(func() {
			if a.ActiveTab() != t || a.hoverSeq != seq {
				return
			}
			diagLines := a.hoverDiagnosticsAt(t, line, col)
			text := strings.Join(parts, "\n\n")
			if len(diagLines) > 0 {
				if text != "" {
					text = strings.Join(diagLines, "\n") + "\n\n" + text
				} else {
					text = strings.Join(diagLines, "\n")
				}
			}
			if text == "" {
				if !anyOK && len(diagLines) == 0 {
					a.toast("No hover information", toastInfo)
				}
				return
			}
			lines := hoverLines(text, 62, 10)
			if len(lines) == 0 {
				a.toast("No hover information", toastInfo)
				return
			}
			setHover(lines)
			a.comp = nil
		})
	}()
}

// hoverLines turns markdown hover text into wrapped plain lines, stripping
// common markdown markers (headings, emphasis, inline code, links, bullets and
// fences) while preserving readable content.
func hoverLines(text string, width, maxLines int) []string {
	var kept []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			continue
		}
		if trimmed == "---" || trimmed == "***" || trimmed == "___" {
			kept = append(kept, strings.Repeat("─", max(4, min(width, 24))))
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			trimmed = strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			line = trimmed
		} else if strings.HasPrefix(trimmed, "> ") {
			line = "│ " + strings.TrimSpace(strings.TrimPrefix(trimmed, "> "))
		} else if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ ") {
			line = "• " + strings.TrimSpace(trimmed[2:])
		}
		line = stripHoverMarkdown(line)
		kept = append(kept, line)
	}
	return wrapText(strings.Join(kept, "\n"), width, maxLines)
}

// stripHoverMarkdown removes inline markdown markers from one hover line.
func stripHoverMarkdown(s string) string {
	for {
		start := strings.Index(s, "[")
		if start < 0 {
			break
		}
		mid := strings.Index(s[start:], "](")
		if mid < 0 {
			break
		}
		mid += start
		end := strings.Index(s[mid:], ")")
		if end < 0 {
			break
		}
		end += mid
		label := s[start+1 : mid]
		url := s[mid+2 : end]
		repl := label
		if url != "" && url != label {
			repl = label + " (" + url + ")"
		}
		s = s[:start] + repl + s[end+1:]
	}
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "`", "")
	return s
}
