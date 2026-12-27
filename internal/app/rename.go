package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/lsp"
)

// clientLabel returns the configured display label for a registered client.
func (a *App) clientLabel(cl *lsp.Client) string {
	if cl == nil {
		return ""
	}
	a.lspMgr.ensure()
	lang := a.lspMgr.clientLang[cl]
	id := a.lspMgr.clientID[cl]
	if lang == "" {
		if key := a.lspMgr.clientKey[cl]; key != "" {
			if i := strings.IndexByte(key, 0); i >= 0 {
				lang = key[:i]
				id = key[i+1:]
			}
		}
	}
	if lang == "" {
		return ""
	}
	if id == "" {
		id = lang
	}
	return lspServerLabel(lang, id)
}

// primaryClientFor returns the edit-owning server for t, or nil when the
// primary is not running.
func (a *App) primaryClientFor(t *Tab) *lsp.Client {
	if t == nil {
		return nil
	}
	for _, cl := range a.clientsForTab(t) {
		if a.clientOwnsEdits(cl) {
			return cl
		}
	}
	return nil
}

// identifierAt returns the identifier around the caret, used as the initial
// value of the rename prompt.
func identifierAt(t *Tab) string {
	if t == nil || t.Buf == nil {
		return ""
	}
	cur := t.Buf.Cursor
	if cur.Line < 0 || cur.Line >= len(t.Buf.Doc.Lines) {
		return ""
	}
	line := []rune(t.Buf.Line(cur.Line))
	if len(line) == 0 {
		return ""
	}
	col := cur.Col
	if col > len(line) {
		col = len(line)
	}
	if col == len(line) || !isIdentRune(line[col]) {
		if col == 0 || !isIdentRune(line[col-1]) {
			return ""
		}
		col--
	}
	start := col
	for start > 0 && isIdentRune(line[start-1]) {
		start--
	}
	end := col + 1
	for end < len(line) && isIdentRune(line[end]) {
		end++
	}
	return string(line[start:end])
}

// editorTabFor edits checks that the active tab is an editable file buffer.
func (a *App) editableTab() (*Tab, bool) {
	t := a.ActiveTab()
	if t == nil || t.Buf == nil {
		a.toast("Open a file to do that", toastInfo)
		return nil, false
	}
	if t.Term != nil || t.Diff != nil || t.Merge != nil {
		a.toast("Not available in this view", toastWarn)
		return nil, false
	}
	if t.ReadOnly {
		a.toast("File is read-only (large-file protection)", toastWarn)
		return nil, false
	}
	return t, true
}

// renameSymbol prompts for a new name and asks the primary language server to
// rename the symbol under the caret (T7-13).
func (a *App) renameSymbol() {
	t, ok := a.editableTab()
	if !ok {
		return
	}
	if t.Buf.Doc.Path == "" {
		a.toast("Save the file first", toastInfo)
		return
	}
	clients := a.clientsForTab(t)
	if len(clients) == 0 {
		a.toast("No language server for "+t.Lang, toastInfo)
		return
	}
	cl := a.primaryClientFor(t)
	if cl == nil {
		a.toast("Primary language server for "+t.Lang+" is not running", toastWarn)
		return
	}
	if !cl.Capabilities().Supports("rename") {
		a.toast("Rename not supported by "+a.clientLabel(cl), toastWarn)
		return
	}
	initial := identifierAt(t)
	a.openInput("Rename symbol", initial, func(newName string) {
		newName = strings.TrimSpace(newName)
		if newName == "" {
			return
		}
		if newName == initial {
			a.toast("Rename: name unchanged", toastInfo)
			return
		}
		if !a.tabOpen(t) {
			return
		}
		a.renameSeq++
		seq := a.renameSeq
		cur := t.Buf.Cursor
		lineText := ""
		if cur.Line >= 0 && cur.Line < len(t.Buf.Doc.Lines) {
			lineText = t.Buf.Line(cur.Line)
		}
		path := t.Buf.Doc.Path
		line, col := cur.Line, cur.Col
		label := a.clientLabel(cl)
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			edit, err := cl.Rename(ctx, path, line, col, lineText, newName)
			a.Post(func() {
				if seq != a.renameSeq || !a.tabOpen(t) {
					return
				}
				if err != nil {
					a.logOutput(outputChannelLSP, "warn", label+" rename failed: "+err.Error())
					a.toast("Rename failed: "+err.Error(), toastError)
					return
				}
				if edit == nil || edit.Empty() {
					a.toast("Rename: language server returned no edits", toastInfo)
					return
				}
				sum, aerr := a.applyWorkspaceEdit(edit, a.cfg.LSPSaveOnRenameOn())
				if aerr != nil {
					a.logOutput(outputChannelLSP, "error", label+" rename apply failed: "+aerr.Error())
					a.toast("Rename failed: "+aerr.Error(), toastError)
					return
				}
				if sum.Files == 0 && sum.Created+sum.Renamed+sum.Deleted == 0 {
					a.toast("Rename: no changes applied", toastInfo)
					return
				}
				a.logOutput(outputChannelLSP, "info", fmt.Sprintf("%s renamed to %s (%d file(s))", label, newName, sum.Files))
				a.toast(fmt.Sprintf("Renamed to %s: %d file(s) updated", newName, sum.Files), toastInfo)
			})
		}()
	})
}
