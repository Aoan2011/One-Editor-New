package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/keymap"
	"github.com/one-editor-new/one-editor-new/internal/syntax"
	"github.com/one-editor-new/one-editor-new/internal/theme"
)

type closedTab struct {
	path string
	line int
	col  int
}

// loadKeymap builds the resolver from the configured preset plus user
// overrides in keybindings.json.
func (a *App) loadKeymap() *keymap.Resolver {
	var user []keymap.Binding
	path := filepath.Join(theme.Dir(), "keybindings.json")
	if data, err := os.ReadFile(path); err == nil {
		b, err := keymap.ParseUserBindings(data)
		if err != nil {
			a.toast(err.Error(), toastWarn)
		} else {
			user = b
		}
	}
	return keymap.NewResolver(keymap.Preset(a.cfg.KeymapPreset), user)
}

// configureTab applies indentation detection, .editorconfig and the language
// for a freshly created tab.
func (a *App) configureTab(t *Tab) {
	b := t.Buf
	info := editor.DetectIndent(b.Doc.Lines)
	size, useTabs := a.cfg.TabSize, a.cfg.UseTabs
	if !info.Found {
		size, useTabs = a.cfg.TabSize, a.cfg.UseTabs
	} else {
		size, useTabs = info.Size, info.UseTabs
	}
	if b.Doc.Path != "" {
		if ec, ok := editor.LoadEditorConfig(b.Doc.Path); ok {
			size, useTabs = ec.ResolvedIndent(size, useTabs)
		}
	}
	if size < 1 || size > 16 {
		size = 4
	}
	b.TabSize = size
	b.UseTabs = useTabs
}

func (a *App) togglePinTab() {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	t.Pinned = !t.Pinned
	if t.Pinned {
		a.toast("Pinned "+tabName(t), toastInfo)
	} else {
		a.toast("Unpinned "+tabName(t), toastInfo)
	}
}

// removeTabAt removes the tab at index without prompting. The caller handles
// dirty checks.
func (a *App) removeTabAt(idx int) {
	if idx < 0 || idx >= len(a.tabs) {
		return
	}
	t := a.tabs[idx]
	a.detachTabTerminal(t)
	a.lspClose(t)
	a.tabs = append(a.tabs[:idx], a.tabs[idx+1:]...)
	if a.active >= len(a.tabs) {
		a.active = len(a.tabs) - 1
	}
	if a.active < 0 {
		a.active = 0
	}
	a.comp = nil
	a.hover = nil
	if a.findBar != nil {
		a.closeFindBar()
	}
}

// rememberClosed pushes a closed file tab onto the reopen stack.
func (a *App) rememberClosed(t *Tab) {
	if t == nil || t.Buf.Doc.Path == "" {
		return
	}
	stack := append(a.closedStack, closedTab{
		path: t.Buf.Doc.Path,
		line: t.Buf.Cursor.Line,
		col:  t.Buf.Cursor.Col,
	})
	if len(stack) > 32 {
		stack = stack[len(stack)-32:]
	}
	a.closedStack = stack
}

// closeOtherTabs closes every tab except the active one and pinned tabs.
// Dirty unpinned tabs are skipped and reported.
func (a *App) closeOtherTabs() {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	var kept []*Tab
	var skipped int
	for _, tab := range a.tabs {
		if tab == t || tab.Pinned {
			kept = append(kept, tab)
			continue
		}
		if tab.Buf.Doc.Dirty {
			skipped++
			kept = append(kept, tab)
			continue
		}
		a.detachTabTerminal(tab)
		a.lspClose(tab)
		a.rememberClosed(tab)
	}
	a.tabs = kept
	for i, tab := range kept {
		if tab == t {
			a.active = i
			break
		}
	}
	a.comp = nil
	a.hover = nil
	if a.activeGroup < len(a.groups) {
		a.syncGroup()
	}
	if skipped > 0 {
		a.toast("Kept "+itoa(skipped)+" unsaved tab(s)", toastWarn)
	}
}

// closeAllTabsCmd closes every tab, keeping dirty ones open with a notice.
func (a *App) closeAllTabsCmd() {
	if len(a.tabs) == 0 {
		return
	}
	var kept []*Tab
	var skipped int
	for _, tab := range a.tabs {
		if tab.Buf.Doc.Dirty {
			skipped++
			kept = append(kept, tab)
			continue
		}
		a.detachTabTerminal(tab)
		a.lspClose(tab)
		a.rememberClosed(tab)
	}
	a.tabs = kept
	if a.active >= len(kept) {
		a.active = len(kept) - 1
	}
	if a.active < 0 {
		a.active = 0
	}
	a.comp = nil
	a.hover = nil
	if len(a.tabs) == 0 {
		a.closeEmptyGroup()
		a.saveSession()
	} else if a.activeGroup < len(a.groups) {
		a.syncGroup()
	}
	if skipped > 0 {
		a.toast("Kept "+itoa(skipped)+" unsaved tab(s)", toastWarn)
	}
}

// closeAllSavedTabs closes every tab without unsaved changes.
func (a *App) closeAllSavedTabs() {
	if len(a.tabs) == 0 {
		return
	}
	var kept []*Tab
	closed := 0
	for _, tab := range a.tabs {
		if tab.Buf.Doc.Dirty || tab.Pinned {
			kept = append(kept, tab)
			continue
		}
		a.detachTabTerminal(tab)
		a.lspClose(tab)
		a.rememberClosed(tab)
		closed++
	}
	if closed == 0 {
		a.toast("No saved tabs to close", toastInfo)
		return
	}
	a.tabs = kept
	if a.active >= len(kept) {
		a.active = len(kept) - 1
	}
	if a.active < 0 {
		a.active = 0
	}
	a.comp = nil
	a.hover = nil
	if len(a.tabs) == 0 {
		a.closeEmptyGroup()
		a.saveSession()
	} else if a.activeGroup < len(a.groups) {
		a.syncGroup()
	}
}

// reopenClosedTab reopens the most recently closed file tab and restores its
// cursor position.
func (a *App) reopenClosedTab() {
	for len(a.closedStack) > 0 {
		ref := a.closedStack[len(a.closedStack)-1]
		a.closedStack = a.closedStack[:len(a.closedStack)-1]
		if _, err := os.Stat(ref.path); err != nil {
			continue
		}
		if err := a.OpenPath(ref.path); err != nil {
			a.toast("Cannot reopen "+filepath.Base(ref.path)+": "+err.Error(), toastError)
			return
		}
		if t := a.ActiveTab(); t != nil {
			t.Buf.MoveTo(ref.line, ref.col, false)
		}
		return
	}
	a.toast("No closed tab to reopen", toastInfo)
}

// moveTab moves the active tab delta positions left (-1) or right (+1).
func (a *App) moveTab(delta int) {
	idx := a.active
	next := idx + delta
	if idx < 0 || next < 0 || next >= len(a.tabs) {
		return
	}
	a.tabs[idx], a.tabs[next] = a.tabs[next], a.tabs[idx]
	a.active = next
}

// saveAsPrompt asks for a destination path and writes the active buffer.
func (a *App) saveAsPrompt() {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	initial := t.Buf.Doc.Path
	if initial == "" {
		initial = filepath.Join(a.root, "untitled.txt")
	}
	a.openInput("Save as", initial, func(path string) {
		if strings.TrimSpace(path) == "" {
			return
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(a.root, path)
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			a.toast("Save failed: "+err.Error(), toastError)
			return
		}
		if err := t.Buf.Doc.SaveAs(abs); err != nil {
			a.toast("Save failed: "+err.Error(), toastError)
			return
		}
		t.Syn = syntax.ForPath(abs)
		t.Lang = syntax.LanguageForPath(abs)
		a.configureTab(t)
		a.afterSave(t)
	})
}

// openFolderPrompt switches the workspace root.
func (a *App) openFolderPrompt() {
	a.openInput("Open folder", a.root, func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(a.root, path)
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			a.toast("Cannot open folder: "+err.Error(), toastError)
			return
		}
		if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
			a.toast("Not a folder: "+abs, toastError)
			return
		}
		a.roots = []string{abs}
		a.rootNames = []string{filepath.Base(abs)}
		a.root = abs
		a.workspaceFile = ""
		a.expanded = map[string]bool{"": true}
		a.applySavedExpanded()
		a.filesLoaded = false
		a.treeSel = 0
		a.treeScroll = 0
		a.reloadTree()
		a.refreshGit()
		a.toast("Opened "+a.workspaceName(), toastInfo)
	})
}

// reloadActiveFromDisk reloads the active file even when it has unsaved
// changes (the caller confirms first). It reports whether a reload happened.
func (a *App) reloadActiveFromDisk() bool {
	t := a.ActiveTab()
	if t == nil || t.Buf.Doc.Path == "" {
		return false
	}
	if t.Buf.Doc.Dirty {
		path := t.Buf.Doc.Path
		t.Buf.Doc.Dirty = false
		buf, err := a.loadBuffer(path)
		if err != nil {
			t.Buf.Doc.Dirty = true
			a.toast("Reload failed: "+err.Error(), toastError)
			return false
		}
		t.Buf = buf
		t.diskChanged = false
		if fi, statErr := os.Stat(path); statErr == nil {
			t.mtime = fi.ModTime()
		}
		a.configureTab(t)
		a.toast("Reloaded "+filepath.Base(path)+" (unsaved changes discarded)", toastWarn)
		a.afterEdit(t)
		return true
	}
	return a.reloadTabFromDisk(t)
}

// reloadTabFromDisk silently refreshes a clean tab if the file changed.
func (a *App) reloadTabFromDisk(t *Tab) bool {
	if t == nil || t.Buf.Doc.Path == "" {
		return false
	}
	buf, err := a.loadBuffer(t.Buf.Doc.Path)
	if err != nil {
		return false
	}
	if equalLines(buf.Doc.Lines, t.Buf.Doc.Lines) {
		return false
	}
	t.Buf.Doc.Lines = buf.Doc.Lines
	t.Buf.Doc.Version++
	t.Buf.Doc.EOL = buf.Doc.EOL
	t.Buf.Doc.BOM = buf.Doc.BOM
	t.Buf.Doc.Dirty = false
	t.diskChanged = false
	if fi, statErr := os.Stat(t.Buf.Doc.Path); statErr == nil {
		t.mtime = fi.ModTime()
	}
	t.Buf.ClearFolds()
	a.configureTab(t)
	return true
}

func equalLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
