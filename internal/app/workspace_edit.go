package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/lsp"
)

// workspaceEditSummary describes what a WorkspaceEdit changed.
type workspaceEditSummary struct {
	Files     int // distinct files with text edits applied
	Open      int // open tabs edited in memory
	Written   int // unopened files written to disk
	Created   int
	Renamed   int
	Deleted   int
	SavedTabs int
}

// allOpenTabs returns every tab across all editor groups (deduplicated).
func (a *App) allOpenTabs() []*Tab {
	seen := map[*Tab]bool{}
	var out []*Tab
	add := func(t *Tab) {
		if t == nil || seen[t] {
			return
		}
		seen[t] = true
		out = append(out, t)
	}
	for _, g := range a.groups {
		if g == nil {
			continue
		}
		for _, t := range g.Tabs {
			add(t)
		}
	}
	for _, t := range a.tabs {
		add(t)
	}
	return out
}

// tabOpen reports whether t is still hosted by any editor group.
func (a *App) tabOpen(t *Tab) bool {
	if t == nil {
		return false
	}
	for _, open := range a.allOpenTabs() {
		if open == t {
			return true
		}
	}
	return false
}

func (a *App) workspaceAbsPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(a.root, p)
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return filepath.Clean(p)
}

func sameFilePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func (a *App) openTabsForPath(path string) []*Tab {
	var out []*Tab
	for _, t := range a.allOpenTabs() {
		if t.Buf != nil && t.Buf.Doc != nil && sameFilePath(t.Buf.Doc.Path, path) {
			out = append(out, t)
		}
	}
	return out
}

// lspEditToEditor converts one LSP text edit (UTF-16 columns) into an editor
// batch edit using the document lines as they were before any edit is applied.
func lspEditToEditor(lines []string, te lsp.TextEdit) editor.Edit {
	if len(lines) == 0 {
		return editor.Edit{Start: core.Pos{}, End: core.Pos{}, Text: te.NewText}
	}
	clampLine := func(line int) int {
		if line < 0 {
			return 0
		}
		if line >= len(lines) {
			return len(lines) - 1
		}
		return line
	}
	sl := clampLine(te.Range.Start.Line)
	el := clampLine(te.Range.End.Line)
	startLine := lines[sl]
	endLine := lines[el]
	scol := lsp.RuneCol(startLine, te.Range.Start.Character)
	ecol := lsp.RuneCol(endLine, te.Range.End.Character)
	if n := len([]rune(startLine)); scol > n {
		scol = n
	}
	if n := len([]rune(endLine)); ecol > n {
		ecol = n
	}
	return editor.Edit{
		Start: core.Pos{Line: sl, Col: scol},
		End:   core.Pos{Line: el, Col: ecol},
		Text:  te.NewText,
	}
}

func lspEditsToEditor(lines []string, edits []lsp.TextEdit) []editor.Edit {
	out := make([]editor.Edit, 0, len(edits))
	for _, te := range edits {
		out = append(out, lspEditToEditor(lines, te))
	}
	return out
}

// applyTextEditsToTab applies a batch of LSP text edits to an open tab as one
// undo step and notifies language servers. It returns true when the buffer
// changed.
func (a *App) applyTextEditsToTab(t *Tab, edits []lsp.TextEdit) bool {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil || len(edits) == 0 {
		return false
	}
	lines := append([]string(nil), t.Buf.Doc.Lines...)
	batch := lspEditsToEditor(lines, edits)
	if !t.Buf.ApplyEdits(batch) {
		return false
	}
	a.afterEdit(t)
	return true
}

// applyWorkspaceEdit applies a WorkspaceEdit from a rename, code action or
// server workspace/applyEdit request. Open tabs are edited in memory (and
// saved when saveOpen is true); files that are not open are loaded, edited and
// written back to disk. Text edits are applied as one undo step per tab.
func (a *App) applyWorkspaceEdit(we *lsp.WorkspaceEdit, saveOpen bool) (workspaceEditSummary, error) {
	var sum workspaceEditSummary
	if we == nil || we.Empty() {
		return sum, nil
	}

	type pathEdits struct {
		path  string
		edits []lsp.TextEdit
	}
	var groups []pathEdits
	index := map[string]int{}
	addEdits := func(path string, edits []lsp.TextEdit) {
		if len(edits) == 0 {
			return
		}
		abs := a.workspaceAbsPath(path)
		if abs == "" {
			return
		}
		if i, ok := index[abs]; ok {
			groups[i].edits = append(groups[i].edits, edits...)
			return
		}
		index[abs] = len(groups)
		groups = append(groups, pathEdits{path: abs, edits: append([]lsp.TextEdit(nil), edits...)})
	}

	if len(we.DocumentChanges) > 0 {
		for _, dc := range we.DocumentChanges {
			switch dc.Kind {
			case "":
				addEdits(dc.Path, dc.Edits)
			case "create":
				p := a.workspaceAbsPath(dc.Path)
				if p == "" {
					continue
				}
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					return sum, fmt.Errorf("create %s: %w", p, err)
				}
				if _, err := os.Stat(p); os.IsNotExist(err) {
					if err := os.WriteFile(p, nil, 0o644); err != nil {
						return sum, fmt.Errorf("create %s: %w", p, err)
					}
					sum.Created++
				}
			case "rename":
				oldPath := a.workspaceAbsPath(dc.Path)
				newPath := a.workspaceAbsPath(dc.NewPath)
				if oldPath == "" || newPath == "" {
					continue
				}
				if err := os.MkdirAll(filepath.Dir(newPath), 0o755); err != nil {
					return sum, fmt.Errorf("rename %s: %w", newPath, err)
				}
				if err := os.Rename(oldPath, newPath); err != nil {
					return sum, fmt.Errorf("rename %s: %w", oldPath, err)
				}
				for _, open := range a.openTabsForPath(oldPath) {
					open.Buf.Doc.Path = newPath
					a.applyTabLanguage(open)
					a.lspDidChange(open)
				}
				sum.Renamed++
			case "delete":
				p := a.workspaceAbsPath(dc.Path)
				if p == "" {
					continue
				}
				if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
					return sum, fmt.Errorf("delete %s: %w", p, err)
				}
				sum.Deleted++
			}
		}
	} else if len(we.Changes) > 0 {
		paths := make([]string, 0, len(we.Changes))
		for p := range we.Changes {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, p := range paths {
			addEdits(p, we.Changes[p])
		}
	}
	if len(groups) == 0 {
		if sum.Created+sum.Renamed+sum.Deleted > 0 {
			a.refreshTree()
			a.refreshGit()
		}
		return sum, nil
	}

	// Phase 1: prepare unopened files in memory and validate open tabs before
	// mutating anything, so a missing file does not leave a half-applied edit.
	type pendingOpen struct {
		tabs  []*Tab
		edits []lsp.TextEdit
	}
	type pendingDisk struct {
		path string
		buf  *editor.Buffer
	}
	var openOps []pendingOpen
	var diskOps []pendingDisk
	var changedPaths []string
	for _, g := range groups {
		open := a.openTabsForPath(g.path)
		if len(open) > 0 {
			openOps = append(openOps, pendingOpen{tabs: open, edits: g.edits})
			changedPaths = append(changedPaths, g.path)
			continue
		}
		buf, err := editor.Load(g.path)
		if err != nil {
			return sum, fmt.Errorf("edit %s: %w", g.path, err)
		}
		lines := append([]string(nil), buf.Doc.Lines...)
		if !buf.ApplyEdits(lspEditsToEditor(lines, g.edits)) {
			continue
		}
		diskOps = append(diskOps, pendingDisk{path: g.path, buf: buf})
		changedPaths = append(changedPaths, g.path)
	}

	// Phase 2: apply edits to open tabs (one undo step each).
	for _, op := range openOps {
		for _, t := range op.tabs {
			if a.applyTextEditsToTab(t, op.edits) {
				sum.Open++
				if saveOpen {
					if err := a.saveTabQuiet(t); err != nil {
						a.logOutput(outputChannelLSP, "error", "save "+filepath.ToSlash(t.Buf.Doc.Path)+": "+err.Error())
					} else {
						sum.SavedTabs++
					}
				}
			}
		}
	}
	// Phase 3: write unopened files to disk.
	for _, op := range diskOps {
		if err := op.buf.Doc.Save(); err != nil {
			return sum, fmt.Errorf("write %s: %w", op.path, err)
		}
		sum.Written++
		a.logOutput(outputChannelLSP, "info", "applied workspace edit to "+filepath.ToSlash(op.path))
	}
	// Count distinct changed paths.
	seen := map[string]bool{}
	for _, p := range changedPaths {
		key := strings.ToLower(filepath.Clean(p))
		if !seen[key] {
			seen[key] = true
			sum.Files++
		}
	}
	if sum.Files > 0 || sum.Created+sum.Renamed+sum.Deleted > 0 {
		a.refreshTree()
		a.refreshGit()
	}
	return sum, nil
}

// saveTabQuiet writes a dirty tab without showing the "Saved" toast and
// without triggering save hooks (used by rename saveOnRename and on-save
// formatting). It keeps mtime, git markers and language servers in sync.
func (a *App) saveTabQuiet(t *Tab) error {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil || t.Buf.Doc.Path == "" {
		return nil
	}
	if !t.Buf.Doc.Dirty {
		return nil
	}
	if err := t.Buf.Doc.Save(); err != nil {
		return err
	}
	if fi, err := os.Stat(t.Buf.Doc.Path); err == nil {
		t.mtime = fi.ModTime()
	}
	t.diskChanged = false
	a.applyTabLanguage(t)
	a.lspDidSave(t)
	a.refreshGit()
	a.refreshTree()
	return nil
}
