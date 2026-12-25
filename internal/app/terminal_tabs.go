package app

import (
	"os"
	"path/filepath"

	"github.com/one-editor-new/one-editor-new/internal/editor"
)

// cancelTermForward disarms a pending Send Next Key (Ctrl+K) forwarding.
func (a *App) cancelTermForward() {
	a.termForwardArmed = false
}

// detachTabTerminal stops and closes the editor terminal session hosted by t
// (if any) before t is removed from the tab list.
func (a *App) detachTabTerminal(t *Tab) {
	if t == nil || t.Term == nil {
		return
	}
	tt := t.Term
	t.Term = nil
	if tt.editorTab == t {
		tt.editorTab = nil
	}
	a.closeTermTabSession(tt)
}

// removeTabObject removes t from whichever editor group hosts it. When
// closeSession is true its terminal session (if any) is stopped. focusEditor
// moves focus out of the panel when the removed tab was focused. It reports
// whether the tab was found.
func (a *App) removeTabObject(t *Tab, closeSession bool, refocus bool) bool {
	if t == nil {
		return false
	}
	a.syncGroup()
	gi, idx := -1, -1
	for i, g := range a.groups {
		if j := indexOfTab(g.Tabs, t); j >= 0 {
			gi, idx = i, j
			break
		}
	}
	if gi < 0 {
		if t.Term != nil {
			tt := t.Term
			t.Term = nil
			if closeSession {
				a.closeTermTabSession(tt)
			}
		}
		return false
	}
	if t.Term != nil {
		tt := t.Term
		t.Term = nil
		if tt.editorTab == t {
			tt.editorTab = nil
		}
		if closeSession {
			a.closeTermTabSession(tt)
		}
	}
	if t.Buf != nil {
		a.lspCloseTab(t)
	}
	g := a.groups[gi]
	// Drop any placeholder sharing handling etc. just remove by index.
	g.Tabs = append(g.Tabs[:idx], g.Tabs[idx+1:]...)
	if g.Active > idx {
		g.Active--
	}
	if g.Active >= len(g.Tabs) {
		g.Active = len(g.Tabs) - 1
	}
	if g.Active < 0 {
		g.Active = 0
	}
	a.pendingClose = nil
	if gi == a.activeGroup {
		a.tabs = g.Tabs
		a.active = g.Active
	}
	if len(g.Tabs) == 0 {
		if gi == a.activeGroup {
			a.closeEmptyGroup()
		} else {
			a.groups = append(a.groups[:gi], a.groups[gi+1:]...)
			a.layout = a.removeLeaf(a.layout, g)
			if gi < a.activeGroup {
				a.activeGroup--
			}
		}
	} else if gi == a.activeGroup {
		a.syncGroup()
	}
	a.comp = nil
	a.hover = nil
	if a.findBar != nil && a.ActiveTab() == nil {
		a.closeFindBar()
	}
	if refocus && a.focus == focusPanel {
		a.focus = focusEditor
	}
	a.saveSession()
	return true
}

// moveTerminalToPanel moves the active editor terminal tab into the Terminal
// panel, keeping its session and name. It focuses the panel terminal.
func (a *App) moveTerminalToPanel() {
	t := a.ActiveTab()
	if t == nil || t.Term == nil {
		a.toast("No editor terminal to move", toastInfo)
		return
	}
	tt := t.Term
	t.Term = nil
	tt.editorTab = nil
	// Remove the editor tab without closing the session.
	a.syncGroup()
	gi, idx := -1, -1
	for i, g := range a.groups {
		if j := indexOfTab(g.Tabs, t); j >= 0 {
			gi, idx = i, j
			break
		}
	}
	if gi >= 0 {
		g := a.groups[gi]
		g.Tabs = append(g.Tabs[:idx], g.Tabs[idx+1:]...)
		if g.Active > idx {
			g.Active--
		}
		if g.Active >= len(g.Tabs) {
			g.Active = len(g.Tabs) - 1
		}
		if g.Active < 0 {
			g.Active = 0
		}
		if gi == a.activeGroup {
			a.tabs = g.Tabs
			a.active = g.Active
		}
		if len(g.Tabs) == 0 {
			if gi == a.activeGroup {
				a.closeEmptyGroup()
			} else {
				a.groups = append(a.groups[:gi], a.groups[gi+1:]...)
				a.layout = a.removeLeaf(a.layout, g)
				if gi < a.activeGroup {
					a.activeGroup--
				}
			}
		} else if gi == a.activeGroup {
			a.syncGroup()
		}
	}
	a.termTabs = append(a.termTabs, tt)
	a.termActive = len(a.termTabs) - 1
	a.termClearSelection()
	a.panelVisible = true
	if i := a.panelIndexForKind(panelTerminal); i >= 0 {
		a.selectPanelTab(i)
	}
	a.focus = focusPanel
	a.toast("Moved "+tt.label()+" to the Terminal panel", toastInfo)
}

// moveTerminalToEditor moves the active panel terminal into an editor tab,
// keeping its session, name, output and cursor state.
func (a *App) moveTerminalToEditor() {
	idx := a.termActive
	if idx < 0 || idx >= len(a.termTabs) {
		a.toast("No panel terminal to move", toastInfo)
		return
	}
	tt := a.termTabs[idx]
	a.termTabs = append(a.termTabs[:idx], a.termTabs[idx+1:]...)
	if a.termActive >= len(a.termTabs) {
		a.termActive = max(0, len(a.termTabs)-1)
	}
	if a.termSel != nil && a.termSel.tab == tt {
		a.termClearSelection()
	}
	buf := editor.Scratch()
	tab := &Tab{Buf: buf, Lang: "terminal", Term: tt, lspVersion: -1}
	tt.editorTab = tab
	tt.closed = false
	a.addTab(tab)
	a.focus = focusEditor
	a.toast("Moved "+tt.label()+" to an editor tab", toastInfo)
}

// terminalForwardShortcutsOn returns the effective forwarding mode: the
// per-session override set by Ctrl+F6 when present, else the saved default.
func (a *App) terminalForwardShortcutsOn() bool {
	if a.forwardOverride != nil {
		return *a.forwardOverride
	}
	return a.cfg.Terminal.ForwardShortcutsOn()
}

// toggleTerminalShortcutForwarding implements Ctrl+F6: switch forwarding for
// this session without changing the saved terminal.forwardShortcuts default.
func (a *App) toggleTerminalShortcutForwarding() {
	next := !a.terminalForwardShortcutsOn()
	a.forwardOverride = &next
	a.cancelTermForward()
	if next {
		a.toast("Terminal shortcuts forwarded to the program (session only)", toastInfo)
	} else {
		a.toast("Shortcut priority restored: reserved shortcuts and chords win", toastInfo)
	}
}

// applyAppTerminalSettings refreshes per-app terminal metadata after a
// settings reload (application padding overrides apply to existing tabs).
func (a *App) applyAppTerminalSettings() {
	for _, tt := range a.termTabs {
		a.refreshAppTabPadding(tt)
	}
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			if t != nil && t.Term != nil {
				a.refreshAppTabPadding(t.Term)
			}
		}
	}
}

func (a *App) refreshAppTabPadding(tt *termTab) {
	if tt == nil || tt.appName == "" {
		return
	}
	app, ok := a.cfg.FindApp(tt.appName)
	if !ok {
		return
	}
	if app.PaddingX != nil {
		v := *app.PaddingX
		if v < 0 {
			v = 0
		}
		tt.paddingX = &v
	} else {
		tt.paddingX = nil
	}
}

// closeAllTerminalSessions stops every panel and editor terminal session
// without touching the panel tab list (used on quit so no child process
// survives the editor).
func (a *App) closeAllTerminalSessions() {
	a.termMouseDown = false
	a.termMouseTab = nil
	for _, tt := range a.termTabs {
		a.closeTermTabSession(tt)
	}
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			if t == nil || t.Term == nil {
				continue
			}
			tt := t.Term
			t.Term = nil
			if tt.editorTab == t {
				tt.editorTab = nil
			}
			a.closeTermTabSession(tt)
		}
	}
	if a.termSel != nil {
		for _, tt := range a.termTabs {
			if a.termSel.tab == tt {
				a.termClearSelection()
				break
			}
		}
	}
}

// openExplorerInTerminal opens a Terminal panel tab rooted at the selected
// Explorer row's folder (the parent folder for files).
func (a *App) openExplorerInTerminal() {
	row, ok := a.explorerRow()
	if !ok {
		a.toast("Select a file or folder in the Explorer first", toastInfo)
		return
	}
	target := a.explorerRowAbs(row)
	if fi, err := os.Stat(target); err != nil || !fi.IsDir() {
		target = filepath.Dir(target)
	}
	if !dirExists(target) {
		target = a.defaultTerminalCwd()
	}
	if tt, _ := a.spawnTerminal(termTabSpec{launch: terminalLaunch{cwd: target}}, true); tt != nil {
		a.toast("Opened terminal in "+filepath.Base(target), toastInfo)
	}
}
