package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/lsp"
	"github.com/one-editor-new/one-editor-new/internal/theme"
)

// diagnosticSpan is the portion of one diagnostic that covers a single line.
type diagnosticSpan struct {
	start, end int // rune columns, end exclusive
	severity   int
}

// diagnosticStyle returns the text style used for inline diagnostic marks.
func diagnosticStyle(th *theme.Theme, severity int) tcell.Style {
	switch severity {
	case 1:
		return th.DiagError
	case 2:
		return th.DiagWarn
	case 3:
		return th.DiagInfo
	default:
		return th.DiagHint
	}
}

// diagnosticSeverityLabel returns the human label of a diagnostic severity.
func diagnosticSeverityLabel(severity int) string {
	switch severity {
	case 1:
		return "error"
	case 2:
		return "warning"
	case 3:
		return "info"
	default:
		return "hint"
	}
}

// diagnosticSpansByLine expands diagnostics into per-line column spans. A
// multi-line diagnostic covers the rest of each intermediate line; diagnostics
// without an end position cover one rune at their start.
func diagnosticSpansByLine(t *Tab) map[int][]diagnosticSpan {
	if t == nil || len(t.Diags) == 0 {
		return nil
	}
	total := 1
	if t.Buf != nil {
		total = t.Buf.LineCount()
	}
	out := map[int][]diagnosticSpan{}
	for _, d := range t.Diags {
		line := d.Line
		if line < 0 || line >= total {
			continue
		}
		endLine := d.EndLine
		if endLine < line {
			endLine = line
		}
		if endLine >= total {
			endLine = total - 1
		}
		startCol := max(0, d.Col)
		for l := line; l <= endLine; l++ {
			start := 0
			if l == line {
				start = startCol
			}
			end := 1 << 30
			if l == endLine {
				end = d.EndCol
				if end <= start {
					end = start + 1
				}
			}
			out[l] = append(out[l], diagnosticSpan{start: start, end: end, severity: d.Severity})
		}
	}
	return out
}

// diagnosticSeverityAt returns the most severe diagnostic covering col.
func diagnosticSeverityAt(spans []diagnosticSpan, col int) (int, bool) {
	best := 0
	for _, sp := range spans {
		if col < sp.start || col >= sp.end {
			continue
		}
		sev := sp.severity
		if sev <= 0 {
			sev = 1
		}
		if best == 0 || sev < best {
			best = sev
		}
	}
	return best, best != 0
}

// diagnosticContains reports whether (line, col) is inside d's range.
func diagnosticContains(d Diagnostic, line, col int) bool {
	if line < d.Line {
		return false
	}
	endLine := d.EndLine
	if endLine < d.Line {
		endLine = d.Line
	}
	if line > endLine {
		return false
	}
	if line == d.Line && col < d.Col {
		return false
	}
	if line == endLine {
		endCol := d.EndCol
		if endCol <= d.Col && endLine == d.Line {
			endCol = d.Col + 1
		}
		if endLine > d.Line && endCol <= 0 {
			// An empty end column on a later line means the whole line.
			return true
		}
		if col >= endCol {
			return false
		}
	}
	return true
}

// formatDiagnosticLine renders one diagnostic as a hover/problem line.
func formatDiagnosticLine(d Diagnostic) string {
	msg := strings.TrimSpace(d.Message)
	label := diagnosticSeverityLabel(d.Severity)
	if msg == "" {
		msg = "(no message)"
	}
	src := strings.TrimSpace(d.Source)
	if src != "" {
		return fmt.Sprintf("%s [%s]: %s", label, src, msg)
	}
	return label + ": " + msg
}

// hoverDiagnosticsAt returns diagnostic lines covering (line, col), ordered by
// severity then provider order (the tab's merged list is already provider
// ordered).
func (a *App) hoverDiagnosticsAt(t *Tab, line, col int) []string {
	if t == nil {
		return nil
	}
	var out []string
	for _, sev := range []int{1, 2, 3, 4} {
		for _, d := range t.Diags {
			dsev := d.Severity
			if dsev <= 0 {
				dsev = 1
			}
			if dsev != sev || !diagnosticContains(d, line, col) {
				continue
			}
			out = append(out, formatDiagnosticLine(d))
		}
	}
	return out
}

// clearClosedTabDiagnostics drops a closed tab's diagnostics. Stored per-server
// diagnostics for the path are removed once no open tab shows that path.
func (a *App) clearClosedTabDiagnostics(t *Tab) {
	if t == nil || t.Buf == nil || t.Buf.Doc.Path == "" {
		return
	}
	t.Diags = nil
	clean := filepath.Clean(t.Buf.Doc.Path)
	shared := false
	seen := map[*Tab]bool{}
	for _, g := range a.groups {
		for _, other := range g.Tabs {
			if other == nil || other == t || seen[other] {
				continue
			}
			seen[other] = true
			if other.Buf != nil && other.Buf.Doc.Path != "" && filepath.Clean(other.Buf.Doc.Path) == clean {
				shared = true
			}
		}
	}
	for _, other := range a.tabs {
		if other != nil && other != t && !seen[other] && other.Buf != nil && other.Buf.Doc.Path != "" && filepath.Clean(other.Buf.Doc.Path) == clean {
			shared = true
		}
	}
	if a.lspDiags != nil {
		if shared {
			a.rebuildDiagnosticsForPath(clean)
		} else {
			delete(a.lspDiags, clean)
		}
	}
	if !shared && a.lspWorkspacePrev != nil {
		for _, prev := range a.lspWorkspacePrev {
			delete(prev, clean)
		}
	}
	if t == a.ActiveTab() {
		a.hover = nil
	}
}

// requestWorkspaceDiagnostics asks one server that advertises workspace
// diagnostics for findings across the workspace, including unopened files.
func (a *App) requestWorkspaceDiagnostics(serverKey string, cl *lsp.Client) {
	if cl == nil || !cl.Alive() || !cl.Capabilities().DiagnosticWorkspace() {
		return
	}
	if a.lspWorkspacePrev == nil {
		a.lspWorkspacePrev = map[string]map[string]string{}
	}
	prev := map[string]string{}
	for p, id := range a.lspWorkspacePrev[serverKey] {
		prev[p] = id
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		rep, err := cl.WorkspaceDiagnostic(ctx, prev)
		if err != nil {
			return
		}
		a.Post(func() {
			a.lspMgr.ensure()
			if a.lspMgr.clientKey[cl] != serverKey {
				return
			}
			a.applyWorkspaceDiagnosticReport(serverKey, rep)
		})
	}()
}

// requestWorkspaceDiagnosticsForLang refreshes workspace diagnostics for every
// alive server serving lang.
func (a *App) requestWorkspaceDiagnosticsForLang(lang string) {
	a.lspMgr.ensure()
	for id, cl := range a.lspMgr.instances[lang] {
		if cl != nil && cl.Alive() && cl.Capabilities().DiagnosticWorkspace() {
			a.requestWorkspaceDiagnostics(lspServerKey(lang, id), cl)
		}
	}
}

// applyWorkspaceDiagnosticReport stores full workspace diagnostic reports and
// updates previous result ids so unchanged documents can be skipped next time.
func (a *App) applyWorkspaceDiagnosticReport(serverKey string, rep *lsp.WorkspaceDiagnosticReport) {
	if rep == nil {
		return
	}
	if a.lspWorkspacePrev == nil {
		a.lspWorkspacePrev = map[string]map[string]string{}
	}
	prev := a.lspWorkspacePrev[serverKey]
	if prev == nil {
		prev = map[string]string{}
		a.lspWorkspacePrev[serverKey] = prev
	}
	for _, item := range rep.Items {
		if item.Path == "" {
			continue
		}
		clean := filepath.Clean(item.Path)
		switch item.Kind {
		case "unchanged":
			// Keep the diagnostics already stored for this path.
		default:
			a.applyServerDiagnostics(serverKey, clean, item.Items)
		}
		if item.ResultID != "" {
			prev[clean] = item.ResultID
		} else {
			delete(prev, clean)
		}
	}
}

// mouseHoverState delays hover requests until the pointer rests over a cell.
type mouseHoverState struct {
	tab       *Tab
	line, col int
	x, y      int
	due       time.Time
}

// scheduleMouseHover remembers the cell under the pointer and arms a delayed
// hover request. Moving to another cell replaces the pending request.
func (a *App) scheduleMouseHover(t *Tab, mx, my int) {
	if !a.cfg.LSPHoverOn() || t == nil || t.Buf == nil || t.Term != nil || t.Diff != nil || t.Merge != nil {
		a.mouseHover = nil
		return
	}
	if a.focus != focusEditor || a.palette != nil || a.input != nil || a.form != nil || a.findBar != nil || a.menu != nil || a.comp != nil || a.sigHelp != nil {
		a.mouseHover = nil
		return
	}
	if a.hover != nil && a.hover.Mouse && a.geom.hoverRect.W > 0 && a.geom.hoverRect.Contains(mx, my) {
		a.mouseHover = nil
		return
	}
	textX := a.geom.editorX + a.geom.gutterW
	textW := a.geom.editorW - a.geom.gutterW
	if textW <= 0 || mx < textX || mx >= textX+textW || my < a.geom.editorY || my >= a.geom.editorY+a.geom.editorH {
		a.mouseHover = nil
		return
	}
	p, ok := a.bufferPosAt(t, mx, my)
	if !ok {
		a.mouseHover = nil
		return
	}
	if mh := a.mouseHover; mh != nil && mh.tab == t && mh.line == p.Line && mh.col == p.Col && mh.x == mx && mh.y == my {
		return
	}
	delay := time.Duration(a.cfg.LSPHoverDelayMs()) * time.Millisecond
	a.mouseHover = &mouseHoverState{tab: t, line: p.Line, col: p.Col, x: mx, y: my, due: a.now().Add(delay)}
}

// clearMouseHover cancels any pending pointer hover.
func (a *App) clearMouseHover() { a.mouseHover = nil }

// tickMouseHover issues a pending mouse hover once its delay has elapsed.
func (a *App) tickMouseHover(now time.Time) {
	mh := a.mouseHover
	if mh == nil || now.Before(mh.due) {
		return
	}
	a.mouseHover = nil
	if a.ActiveTab() != mh.tab || a.focus != focusEditor || a.palette != nil || a.menu != nil || a.input != nil || a.form != nil || a.findBar != nil || a.pendingApproval() != nil {
		return
	}
	if mh.line < 0 || mh.line >= mh.tab.Buf.LineCount() {
		return
	}
	a.requestHoverAt(mh.tab, mh.line, mh.col, mh.x, mh.y, true)
}

// updateMouseHoverDismiss closes a pointer-driven hover popup once the pointer
// moves off its anchor cell and the popup itself, or leaves the terminal.
func (a *App) updateMouseHoverDismiss(mx, my int) {
	h := a.hover
	if h == nil || !h.Mouse {
		return
	}
	// Keep the popup alive while the pointer is over it (text selection/reading)
	// or on the exact cell that opened it.
	if a.geom.hoverRect.W > 0 && a.geom.hoverRect.Contains(mx, my) {
		a.mouseHover = nil
		return
	}
	if mx == h.X && my == h.Y {
		return
	}
	a.hover = nil
	a.mouseHover = nil
	a.hoverSeq++
}

// tickHoverExpiry auto-dismisses stale pointer hovers after their fallback
// deadline (terminals that do not emit pointer leave events).
func (a *App) tickHoverExpiry(now time.Time) {
	h := a.hover
	if h == nil || !h.Mouse || h.HideAt.IsZero() || now.Before(h.HideAt) {
		return
	}
	a.hover = nil
	a.mouseHover = nil
	a.hoverSeq++
}

// problemGroupCounts counts per-severity diagnostics for one Problems file
// group.
func problemGroupCounts(list []problemEntry, key string) (errs, warns, infos, hints int) {
	for _, pe := range list {
		if problemGroupKey(pe) != key {
			continue
		}
		switch pe.Diag.Severity {
		case 1:
			errs++
		case 2:
			warns++
		case 3:
			infos++
		default:
			hints++
		}
	}
	return
}

// problemGroupKey groups Problems panel rows by path and active-tab priority.
func problemGroupKey(pe problemEntry) string {
	return fmt.Sprintf("%d\x00%s", pe.Order, pe.Path)
}
