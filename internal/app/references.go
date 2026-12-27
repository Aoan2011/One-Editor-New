package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/lsp"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// referencePreviews reads up to 160 columns of a source line for display in
// the References panel; missing or unreadable files yield "".
func referencePreview(path string, line int) string {
	if path == "" || line < 0 {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if line >= len(lines) {
		return ""
	}
	text := strings.TrimSpace(strings.ReplaceAll(lines[line], "\t", "  "))
	return ui.Fit(text, 160)
}

// requestReferences implements Find All References (Ctrl+Shift+R /
// editor.findReferences): it queries the language server, stores the results
// and shows the References panel without stealing focus from the editor.
func (a *App) requestReferences() {
	t := a.ActiveTab()
	if t == nil || t.Term != nil {
		a.toast("No active document for references", toastInfo)
		return
	}
	if t.Buf.Doc.Path == "" {
		a.toast("Save the file before finding references", toastInfo)
		return
	}
	a.referenceSeq++
	seq := a.referenceSeq
	if a.findReferencesFn != nil {
		refs, err := a.findReferencesFn(t)
		a.applyReferences(seq, refs, err)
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
	timeout := a.referenceTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	go func() {
		results := queryLSPClients(clients, timeout, a.lspProviderGracePeriod(), func(ctx context.Context, cl *lsp.Client) ([]lsp.Location, error) {
			return cl.References(ctx, path, cur.Line, cur.Col, lineText)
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
		} else if err == nil {
			err = context.DeadlineExceeded
		}
		var refs []referenceEntry
		for _, loc := range locs {
			refs = append(refs, referenceEntry{
				Path: loc.Path, Line: loc.Line, Col: loc.Col,
				Preview: referencePreview(loc.Path, loc.Line),
			})
		}
		a.Post(func() { a.applyReferences(seq, refs, err) })
	}()
}

// applyReferences installs reference results on the UI goroutine and reveals
// the References panel. Stale responses (sequence mismatch) are ignored.
func (a *App) applyReferences(seq int, refs []referenceEntry, err error) {
	if seq != a.referenceSeq {
		return
	}
	if err != nil {
		a.logOutput(outputChannelLSP, "warn", "references: "+err.Error())
		a.toast("Find references failed: "+err.Error(), toastError)
		return
	}
	out := make([]referenceEntry, 0, len(refs))
	seen := map[string]bool{}
	for _, ref := range refs {
		if ref.Path == "" {
			continue
		}
		if abs, err := filepath.Abs(ref.Path); err == nil {
			ref.Path = abs
		}
		key := filepath.Clean(ref.Path) + ":" + itoa(ref.Line) + ":" + itoa(ref.Col)
		if seen[key] {
			continue
		}
		seen[key] = true
		if ref.Preview == "" {
			ref.Preview = referencePreview(ref.Path, ref.Line)
		}
		out = append(out, ref)
	}
	a.references = out
	a.panelSel = 0
	a.panelScroll = 0
	a.showPanelTab(panelReferences)
	if idx := a.panelIndexForKind(panelReferences); idx >= 0 {
		a.panelTab = idx
	}
	a.toast("Found "+itoa(len(out))+" reference(s)", toastInfo)
}

// setReferencesForTest replaces the references list directly (used by tests
// and by future debug/plugin sources).
func (a *App) setReferences(refs []referenceEntry) {
	a.references = refs
	a.panelSel = 0
	a.panelScroll = 0
}

// lspLocationReferences adapts LSP locations to reference entries.
func lspLocationReferences(locs []lsp.Location) []referenceEntry {
	out := make([]referenceEntry, 0, len(locs))
	for _, loc := range locs {
		out = append(out, referenceEntry{
			Path: loc.Path, Line: loc.Line, Col: loc.Col,
			Preview: referencePreview(loc.Path, loc.Line),
		})
	}
	return out
}
