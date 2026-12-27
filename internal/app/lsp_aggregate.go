package app

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/lsp"
)

// lspServerKey uniquely identifies one server instance for a language.
func lspServerKey(lang, id string) string { return lang + "\x00" + id }

// lspServerLabel is the Output prefix for a server instance. The primary /
// legacy server (id == lang) keeps the historical "[lang]" prefix.
func lspServerLabel(lang, id string) string {
	if id == "" || id == lang {
		return "[" + lang + "]"
	}
	return "[" + lang + ":" + id + "]"
}

// lspQueryResult is one client's contribution to a multi-server request.
type lspQueryResult[T any] struct {
	Val     T
	Err     error
	Dropped bool // primary missed the provider grace period or request timed out
}

// queryLSPClients fans a request out to every client concurrently and returns
// results in client (provider) order. When several servers are configured and
// the primary (index 0) has not answered within grace, its late reply is
// dropped so secondary servers can serve the request without stalling the UI.
// With a single server the full timeout is always used.
func queryLSPClients[T any](clients []*lsp.Client, timeout, grace time.Duration, fn func(context.Context, *lsp.Client) (T, error)) []lspQueryResult[T] {
	if len(clients) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	type msg struct {
		idx int
		val T
		err error
	}
	ch := make(chan msg, len(clients))
	for i, cl := range clients {
		go func(idx int, c *lsp.Client) {
			v, err := fn(ctx, c)
			ch <- msg{idx: idx, val: v, err: err}
		}(i, cl)
	}
	res := make([]lspQueryResult[T], len(clients))
	done := make([]bool, len(clients))
	pending := len(clients)
	countPending := func() int {
		n := 0
		for i := range done {
			if !done[i] {
				n++
			}
		}
		return n
	}
	var graceC <-chan time.Time
	var timer *time.Timer
	if len(clients) > 1 && grace > 0 {
		timer = time.NewTimer(grace)
		defer timer.Stop()
		graceC = timer.C
	}
	for pending > 0 {
		select {
		case m := <-ch:
			if done[m.idx] {
				continue
			}
			done[m.idx] = true
			pending = countPending()
			res[m.idx] = lspQueryResult[T]{Val: m.val, Err: m.err}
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
				res[0] = lspQueryResult[T]{Dropped: true}
				pending = countPending()
			}
		case <-ctx.Done():
			for i := range res {
				if !done[i] {
					res[i] = lspQueryResult[T]{Dropped: true}
				}
			}
			return res
		}
	}
	return res
}

// lspProviderGracePeriod returns the configured provider grace period.
func (a *App) lspProviderGracePeriod() time.Duration {
	return time.Duration(a.cfg.LSPGracePeriod()) * time.Millisecond
}

// applyServerDiagnostics stores the latest diagnostics published by one server
// instance and rebuilds the merged list for every matching tab. Diagnostics
// stay separated per server so restarting/removing one server only clears its
// own findings.
func (a *App) applyServerDiagnostics(serverKey, path string, diags []lsp.Diagnostic) {
	clean := filepath.Clean(path)
	if a.lspDiags == nil {
		a.lspDiags = map[string]map[string][]Diagnostic{}
	}
	if len(diags) == 0 {
		if byServer := a.lspDiags[clean]; byServer != nil {
			delete(byServer, serverKey)
			if len(byServer) == 0 {
				delete(a.lspDiags, clean)
			}
		}
	} else {
		out := make([]Diagnostic, 0, len(diags))
		for _, d := range diags {
			out = append(out, Diagnostic{
				Line: d.Line, Col: d.Col, EndLine: d.EndLine, EndCol: d.EndCol,
				Severity: d.Severity, Message: d.Message, Source: d.Source,
			})
		}
		byServer := a.lspDiags[clean]
		if byServer == nil {
			byServer = map[string][]Diagnostic{}
			a.lspDiags[clean] = byServer
		}
		byServer[serverKey] = out
	}
	a.rebuildDiagnosticsForPath(clean)
}

// orderedDiagnosticKeys returns the server keys for lang in provider order.
func (a *App) orderedDiagnosticKeys(lang string) []string {
	specs := a.cfg.ServersForLanguage(lang)
	out := make([]string, 0, len(specs))
	seen := map[string]bool{}
	for _, spec := range specs {
		key := lspServerKey(lang, spec.ID)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	return out
}

// rebuildDiagnosticsForPath recomputes Tab.Diags for tabs showing clean by
// merging each server's diagnostics in provider order and dropping exact
// duplicates.
func (a *App) rebuildDiagnosticsForPath(clean string) {
	if a.lspDiags == nil && len(a.tabs) == 0 {
		return
	}
	byServer := a.lspDiags[clean]
	seenTabs := map[*Tab]bool{}
	var tabs []*Tab
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			if t != nil && !seenTabs[t] {
				seenTabs[t] = true
				tabs = append(tabs, t)
			}
		}
	}
	for _, t := range a.tabs {
		if t != nil && !seenTabs[t] {
			seenTabs[t] = true
			tabs = append(tabs, t)
		}
	}
	for _, t := range tabs {
		if t.Buf == nil || t.Buf.Doc.Path == "" || filepath.Clean(t.Buf.Doc.Path) != clean {
			continue
		}
		if len(byServer) == 0 {
			t.Diags = nil
			continue
		}
		t.Diags = a.mergeDiagnosticsForPath(t.Lang, byServer)
	}
}

// mergeDiagnosticsForPath merges one path's per-server diagnostics in provider
// order for lang, dropping exact duplicates.
func (a *App) mergeDiagnosticsForPath(lang string, byServer map[string][]Diagnostic) []Diagnostic {
	if len(byServer) == 0 {
		return nil
	}
	keys := a.orderedDiagnosticKeys(lang)
	known := make(map[string]bool, len(keys))
	for _, k := range keys {
		known[k] = true
	}
	var extra []string
	for k := range byServer {
		if !known[k] {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	keys = append(keys, extra...)
	var merged []Diagnostic
	seen := map[string]bool{}
	for _, k := range keys {
		for _, d := range byServer[k] {
			dedupe := fmt.Sprintf("%d:%d:%d:%d:%d:%s:%s", d.Severity, d.Line, d.Col, d.EndLine, d.EndCol, d.Source, d.Message)
			if seen[dedupe] {
				continue
			}
			seen[dedupe] = true
			merged = append(merged, d)
		}
	}
	return merged
}

// clearServerDiagnostics removes every diagnostic published by one server
// instance and refreshes the affected tabs.
func (a *App) clearServerDiagnostics(serverKey string) {
	if a.lspDiags == nil {
		return
	}
	var paths []string
	for path, byServer := range a.lspDiags {
		if _, ok := byServer[serverKey]; !ok {
			continue
		}
		delete(byServer, serverKey)
		if len(byServer) == 0 {
			delete(a.lspDiags, path)
		}
		paths = append(paths, path)
	}
	for _, p := range paths {
		a.rebuildDiagnosticsForPath(p)
	}
}

// primaryServerID returns the id of the server that owns edits for lang.
func (a *App) primaryServerID(lang string) string {
	specs := a.cfg.ServersForLanguage(lang)
	for _, spec := range specs {
		if spec.Primary {
			return spec.ID
		}
	}
	if len(specs) > 0 {
		return specs[0].ID
	}
	return ""
}

// serverOwnsEdits reports whether (lang, id) is the primary edit owner.
func (a *App) serverOwnsEdits(lang, id string) bool {
	return id != "" && id == a.primaryServerID(lang)
}

// clientOwnsEdits reports whether cl is the primary edit-owning server.
func (a *App) clientOwnsEdits(cl *lsp.Client) bool {
	if cl == nil {
		return false
	}
	a.lspMgr.ensure()
	if lang, ok := a.lspMgr.clientLang[cl]; ok {
		if id, ok := a.lspMgr.clientID[cl]; ok {
			return a.serverOwnsEdits(lang, id)
		}
	}
	for lang, c := range a.lspMgr.clients {
		if c == cl {
			return a.serverOwnsEdits(lang, lang)
		}
	}
	return false
}

// handleServerApplyEdit enforces edit ownership for server-initiated
// workspace/applyEdit requests: only the primary server may edit files.
func (a *App) handleServerApplyEdit(lang, id string, edit *lsp.WorkspaceEdit) bool {
	if !a.serverOwnsEdits(lang, id) {
		a.logOutput(outputChannelLSP, "warn", lspServerLabel(lang, id)+" ignored workspace/applyEdit from non-primary server")
		return false
	}
	if edit == nil || edit.Empty() {
		return true
	}
	sum, err := a.applyWorkspaceEdit(edit, a.cfg.LSPSaveOnRenameOn())
	if err != nil {
		a.logOutput(outputChannelLSP, "error", lspServerLabel(lang, id)+" workspace/applyEdit failed: "+err.Error())
		return false
	}
	a.logOutput(outputChannelLSP, "info", fmt.Sprintf("%s applied workspace/applyEdit (%d file(s))", lspServerLabel(lang, id), sum.Files))
	return true
}
