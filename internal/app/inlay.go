package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/lsp"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// inlayHintEntry is one hint together with the server that produced it.
type inlayHintEntry struct {
	Hint      lsp.InlayHint
	Client    *lsp.Client
	ServerKey string
}

// inlayHintHit records where a rendered hint was drawn for mouse hover.
type inlayHintHit struct {
	Line  int
	Index int
	Rect  Rect
}

// inlayDrawHint is one hint laid out for a specific buffer line.
type inlayDrawHint struct {
	Index   int
	RuneCol int
	Width   int
	Text    string
}

func (a *App) inlayHintsEnabledForClient(lang string, cl *lsp.Client) bool {
	if !a.cfg.LSPEnabledOn() {
		return false
	}
	id := ""
	if cl != nil {
		a.lspMgr.ensure()
		id = a.lspMgr.clientID[cl]
	}
	return a.cfg.InlayHintsForServer(lang, id)
}

// requestInlayHints refreshes inlay hints for t from every eligible server.
func (a *App) requestInlayHints(t *Tab) {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil || t.Term != nil || t.Diff != nil || t.Merge != nil {
		return
	}
	if t.Buf.Doc.Path == "" || !a.cfg.LSPEnabledOn() {
		t.inlayHintSeq++
		t.inlayHints = nil
		return
	}
	t.inlayHintSeq++
	seq := t.inlayHintSeq
	var eligible []*lsp.Client
	for _, cl := range a.clientsForTab(t) {
		if cl == nil || !cl.Alive() {
			continue
		}
		if !a.inlayHintsEnabledForClient(t.Lang, cl) {
			continue
		}
		if !cl.Capabilities().Supports("inlayHint") {
			continue
		}
		eligible = append(eligible, cl)
	}
	if len(eligible) == 0 {
		t.inlayHints = nil
		return
	}
	version := t.Buf.Doc.Version
	path := t.Buf.Doc.Path
	last := len(t.Buf.Doc.Lines) - 1
	lastText := t.Buf.Line(last)
	rng := lsp.Range{
		Start: lsp.Position{Line: 0},
		End:   lsp.Position{Line: last, Character: lsp.UTF16Col(lastText, len([]rune(lastText)))},
	}
	go func() {
		// Wait for every eligible server (grace 0) so hints from secondary
		// providers are not dropped on large documents.
		res := queryLSPClients(eligible, 3*time.Second, 0,
			func(ctx context.Context, cl *lsp.Client) ([]lsp.InlayHint, error) {
				return cl.InlayHints(ctx, path, rng)
			})
		var entries []inlayHintEntry
		seen := map[string]bool{}
		for i, r := range res {
			if r.Err != nil || r.Dropped || i >= len(eligible) {
				continue
			}
			cl := eligible[i]
			key := a.clientServerKey(cl)
			for _, h := range r.Val {
				if strings.TrimSpace(h.Label) == "" || h.Position.Line < 0 {
					continue
				}
				dkey := fmt.Sprintf("%s|%d|%d|%s", key, h.Position.Line, h.Position.Character, h.Label)
				if seen[dkey] {
					continue
				}
				seen[dkey] = true
				entries = append(entries, inlayHintEntry{Hint: h, Client: cl, ServerKey: key})
				if len(entries) >= 500 {
					break
				}
			}
		}
		a.Post(func() {
			if seq != t.inlayHintSeq || !a.tabOpen(t) || t.Buf.Doc.Version != version {
				return
			}
			t.inlayHints = entries
			a.resolveInlayHintTooltips(t, seq, entries)
		})
	}()
}

// resolveInlayHintTooltips eagerly resolves hints whose server supports
// inlayHint/resolve and whose tooltip is missing.
func (a *App) resolveInlayHintTooltips(t *Tab, seq int, entries []inlayHintEntry) {
	for i, e := range entries {
		if strings.TrimSpace(e.Hint.Tooltip) != "" || len(e.Hint.Data) == 0 {
			continue
		}
		if e.Client == nil || !e.Client.Capabilities().InlayHintResolve() {
			continue
		}
		a.resolveInlayHintTooltip(t, seq, i, e)
	}
}

func (a *App) resolveInlayHintTooltip(t *Tab, seq, index int, entry inlayHintEntry) {
	cl := entry.Client
	orig := entry.Hint
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		resolved, err := cl.ResolveInlayHint(ctx, orig)
		if err != nil || strings.TrimSpace(resolved.Tooltip) == "" {
			return
		}
		a.Post(func() {
			if seq != t.inlayHintSeq || !a.tabOpen(t) {
				return
			}
			if index < 0 || index >= len(t.inlayHints) {
				return
			}
			cur := &t.inlayHints[index]
			if cur.ServerKey != entry.ServerKey || cur.Hint.Position != orig.Position || cur.Hint.Label != orig.Label {
				return
			}
			if strings.TrimSpace(cur.Hint.Tooltip) == "" {
				cur.Hint.Tooltip = resolved.Tooltip
			}
		})
	}()
}

// refreshInlayHintsForLang re-requests hints after workspace/inlayHint/refresh.
func (a *App) refreshInlayHintsForLang(lang string) {
	for _, t := range a.allOpenTabs() {
		if t != nil && t.Lang == lang {
			a.requestInlayHints(t)
		}
	}
}

func inlayHintDisplayLabel(h lsp.InlayHint) string {
	s := h.Label
	if s == "" {
		return ""
	}
	if h.PaddingLeft && !strings.HasPrefix(s, " ") {
		s = " " + s
	}
	if h.PaddingRight && !strings.HasSuffix(s, " ") {
		s = s + " "
	}
	return s
}

func inlayHintRuneCol(lines []string, h lsp.InlayHint) int {
	if h.Position.Line < 0 || h.Position.Line >= len(lines) {
		return -1
	}
	line := lines[h.Position.Line]
	col := lsp.RuneCol(line, h.Position.Character)
	if n := len([]rune(line)); col > n {
		col = n
	}
	return col
}

// inlayHintHiddenAt hides the hint at the caret position so the cursor never
// sits inside virtual hint text (cursor avoidance).
func (a *App) inlayHintHiddenAt(t *Tab, line, runeCol int) bool {
	if t == nil || t.Buf == nil {
		return false
	}
	if a.ActiveTab() != t || a.focus != focusEditor {
		return false
	}
	cur := t.Buf.Cursor
	return cur.Line == line && cur.Col == runeCol
}

// inlayCellWidthBefore returns the visual width of visible hints on line that
// appear before col.
func (a *App) inlayCellWidthBefore(t *Tab, line, col int) int {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil || len(t.inlayHints) == 0 || t.wrap != nil {
		return 0
	}
	if line < 0 || line >= len(t.Buf.Doc.Lines) {
		return 0
	}
	lines := t.Buf.Doc.Lines
	total := 0
	for _, e := range t.inlayHints {
		if e.Hint.Position.Line != line {
			continue
		}
		rc := inlayHintRuneCol(lines, e.Hint)
		if rc < 0 || rc >= col {
			continue
		}
		if a.inlayHintHiddenAt(t, line, rc) {
			continue
		}
		total += ui.Width(inlayHintDisplayLabel(e.Hint))
	}
	return total
}

// inlayBufferColAt maps a non-wrapped text-area cell to a buffer column,
// ignoring the cells occupied by inlay hints.
func (a *App) inlayBufferColAt(t *Tab, line, cell int) int {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil || line < 0 || line >= len(t.Buf.Doc.Lines) {
		return 0
	}
	if cell <= 0 {
		return 0
	}
	lineText := []rune(t.Buf.Line(line))
	if len(t.inlayHints) == 0 || t.wrap != nil {
		if cell > len(lineText) {
			return len(lineText)
		}
		return cell
	}
	byCol := map[int]int{}
	for _, e := range t.inlayHints {
		if e.Hint.Position.Line != line {
			continue
		}
		rc := inlayHintRuneCol(t.Buf.Doc.Lines, e.Hint)
		if rc < 0 || a.inlayHintHiddenAt(t, line, rc) {
			continue
		}
		byCol[rc] += ui.Width(inlayHintDisplayLabel(e.Hint))
	}
	pos := 0
	for col := 0; col <= len(lineText); col++ {
		if w := byCol[col]; w > 0 {
			if cell < pos+w {
				return col
			}
			pos += w
		}
		if col == len(lineText) {
			break
		}
		if cell < pos+1 {
			return col
		}
		pos++
	}
	return len(lineText)
}

// inlayHintEntryAt returns the hint whose rendered rectangle contains (x,y).
func (a *App) inlayHintEntryAt(t *Tab, x, y int) (inlayHintEntry, bool) {
	if t == nil || a.ActiveTab() != t {
		return inlayHintEntry{}, false
	}
	for i := len(a.geom.inlayHints) - 1; i >= 0; i-- {
		hit := a.geom.inlayHints[i]
		if !hit.Rect.Contains(x, y) {
			continue
		}
		if hit.Index >= 0 && hit.Index < len(t.inlayHints) {
			return t.inlayHints[hit.Index], true
		}
	}
	return inlayHintEntry{}, false
}

// inlayHintTooltipAt returns the tooltip of the hint under (x,y), if any.
func (a *App) inlayHintTooltipAt(t *Tab, x, y int) (string, bool) {
	e, ok := a.inlayHintEntryAt(t, x, y)
	if !ok {
		return "", false
	}
	tip := strings.TrimSpace(e.Hint.Tooltip)
	if tip == "" {
		return "", false
	}
	return tip, true
}
