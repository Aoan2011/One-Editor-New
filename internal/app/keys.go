package app

import (
	"time"

	"github.com/gdamore/tcell/v3"
)

// HandleEvent routes one terminal event.
func (a *App) HandleEvent(ev tcell.Event) {
	switch e := ev.(type) {
	case *tcell.EventKey:
		a.handleKey(e)
	case *tcell.EventMouse:
		a.handleMouse(e)
	case *tcell.EventResize:
		if a.scr != nil {
			a.scr.Sync()
		}
	}
}

func (a *App) handleKey(ev *tcell.EventKey) {
	// The permission dialog is modal: nothing else reacts until it is answered.
	if a.pendingApproval() != nil {
		a.handleApprovalKey(ev)
		return
	}
	if a.input != nil {
		a.handleInputKey(ev)
		return
	}
	if a.palette != nil {
		a.handlePaletteKey(ev)
		return
	}
	if a.whichKey != nil {
		a.handleWhichKey(ev)
		return
	}
	if a.comp != nil && a.handleCompletionKey(ev) {
		return
	}
	// Global shortcuts.
	switch ev.Key() {
	case tcell.KeyF1:
		a.openCommandPalette()
		return
	case tcell.KeyCtrlC:
		a.copySelection()
		return
	case tcell.KeyCtrlQ:
		a.requestQuit()
		return
	case tcell.KeyCtrlS:
		a.SaveActive()
		return
	case tcell.KeyCtrlP:
		a.openFilePalette()
		return
	case tcell.KeyCtrlN:
		a.NewScratch()
		return
	case tcell.KeyCtrlW:
		a.closeActiveTab()
		return
	case tcell.KeyCtrlB:
		a.toggleSidebar()
		return
	case tcell.KeyCtrlK:
		a.startLeader()
		return
	case tcell.KeyCtrlZ:
		if t := a.ActiveTab(); t != nil && a.focus == focusEditor {
			t.Buf.Undo()
			a.afterEdit(t)
		}
		return
	case tcell.KeyCtrlY:
		if t := a.ActiveTab(); t != nil && a.focus == focusEditor {
			t.Buf.Redo()
			a.afterEdit(t)
		}
		return
	case tcell.KeyCtrlV:
		a.pasteClipboard()
		return
	case tcell.KeyCtrlA:
		if t := a.ActiveTab(); t != nil && a.focus == focusEditor {
			t.Buf.SelectAll()
		}
		return
	}
	if isCtrlSpace(ev) {
		a.triggerCompletion()
		return
	}
	if len(a.tabs) == 0 {
		a.handleDashboardKey(ev)
		return
	}
	if a.focus == focusExplorer {
		a.handleExplorerKey(ev)
		return
	}
	a.handleEditorKey(ev)
}

// isCtrlSpace reports whether ev is Ctrl+Space, which terminals encode either
// as NUL or as a space rune with the control modifier.
func isCtrlSpace(ev *tcell.EventKey) bool {
	return ev.Key() == tcell.KeyNUL || (ev.Key() == tcell.KeyRune && ev.Str() == " " && ev.Modifiers()&tcell.ModCtrl != 0)
}

func (a *App) requestQuit() {
	now := a.now()
	if a.pendingQuit.IsZero() || now.After(a.pendingQuit) {
		for _, t := range a.tabs {
			if t.Buf.Doc.Dirty {
				a.pendingQuit = now.Add(2 * time.Second)
				a.toast("Unsaved changes — press Ctrl+Q again to quit", toastWarn)
				return
			}
		}
	}
	a.Quit()
}

// toggleSidebar shows/focuses the explorer or hides it when already focused.
func (a *App) toggleSidebar() {
	if len(a.tabs) == 0 {
		a.sidebarVisible = !a.sidebarVisible
		return
	}
	switch {
	case !a.sidebarVisible:
		a.sidebarVisible = true
		a.focus = focusExplorer
	case a.focus != focusExplorer:
		a.focus = focusExplorer
	default:
		a.focus = focusEditor
	}
	a.comp = nil
	a.hover = nil
}

func (a *App) copySelection() {
	t := a.ActiveTab()
	if t == nil || !t.Buf.HasSelection() {
		a.toast("Nothing selected — drag or Shift+arrows to select", toastInfo)
		return
	}
	a.clipboard = t.Buf.SelectedText()
	t.Buf.ClearSelection()
	a.toast("Copied "+itoa(len([]rune(a.clipboard)))+" chars", toastInfo)
}

func (a *App) pasteClipboard() {
	t := a.ActiveTab()
	if t == nil || a.focus != focusEditor || a.clipboard == "" {
		return
	}
	t.Buf.InsertText(a.clipboard)
	a.afterEdit(t)
}

// afterEdit updates derived state after the buffer changed.
func (a *App) afterEdit(t *Tab) {
	a.hover = nil
	a.lspDidChange(t)
}

func (a *App) handleEditorKey(ev *tcell.EventKey) {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	b := t.Buf
	extend := ev.Modifiers()&tcell.ModShift != 0
	switch ev.Key() {
	case tcell.KeyRune, tcell.KeyEnter, tcell.KeyTab, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete:
		t.suppressAuto = false
	}
	switch ev.Key() {
	case tcell.KeyRune:
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return
		}
		runes := []rune(ev.Str())
		if len(runes) == 0 {
			return
		}
		a.hover = nil
		if len(runes) == 1 {
			b.InsertSmart(runes[0])
		} else {
			b.InsertText(string(runes))
		}
		a.afterEdit(t)
	case tcell.KeyEnter:
		b.InsertNewline()
		a.afterEdit(t)
	case tcell.KeyTab:
		b.InsertTab()
		a.afterEdit(t)
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		b.BackspaceSmart()
		a.afterEdit(t)
	case tcell.KeyDelete:
		b.Delete()
		a.afterEdit(t)
	case tcell.KeyLeft:
		b.MoveLeft(extend)
	case tcell.KeyRight:
		b.MoveRight(extend)
	case tcell.KeyUp:
		b.MoveVertical(-1, extend)
	case tcell.KeyDown:
		b.MoveVertical(1, extend)
	case tcell.KeyHome:
		b.MoveToLineStart(extend)
	case tcell.KeyEnd:
		b.MoveToLineEnd(extend)
	case tcell.KeyPgUp:
		b.MoveVertical(-max(1, a.geom.editorH-1), extend)
	case tcell.KeyPgDn:
		b.MoveVertical(max(1, a.geom.editorH-1), extend)
	case tcell.KeyEscape:
		b.ClearSelection()
		a.hover = nil
		a.comp = nil
	}
}

func (a *App) handleExplorerKey(ev *tcell.EventKey) {
	switch ev.Key() {
	case tcell.KeyEscape:
		a.focus = focusEditor
	case tcell.KeyUp:
		if a.treeSel > 0 {
			a.treeSel--
		}
	case tcell.KeyDown:
		if a.treeSel < len(a.tree)-1 {
			a.treeSel++
		}
	case tcell.KeyEnter:
		a.activateTree(a.treeSel)
	case tcell.KeyLeft:
		if a.treeSel < len(a.tree) && a.tree[a.treeSel].Node.Dir && a.expanded[a.tree[a.treeSel].Node.Rel] && a.tree[a.treeSel].Depth > 0 {
			a.toggleTreeDir(a.treeSel)
		} else if a.treeSel > 0 {
			// Jump to parent row.
			depth := a.tree[a.treeSel].Depth
			for i := a.treeSel - 1; i >= 0; i-- {
				if a.tree[i].Depth < depth {
					a.treeSel = i
					break
				}
			}
		}
	case tcell.KeyRight:
		if a.treeSel < len(a.tree) && a.tree[a.treeSel].Node.Dir && !a.expanded[a.tree[a.treeSel].Node.Rel] {
			a.toggleTreeDir(a.treeSel)
		} else if a.treeSel+1 < len(a.tree) && a.tree[a.treeSel+1].Depth > a.tree[a.treeSel].Depth {
			a.treeSel++
		}
	case tcell.KeyRune:
		r := []rune(ev.Str())
		if len(r) == 0 {
			return
		}
		switch r[0] {
		case 'k':
			if a.treeSel > 0 {
				a.treeSel--
			}
		case 'j':
			if a.treeSel < len(a.tree)-1 {
				a.treeSel++
			}
		case 'h':
			a.handleExplorerKey(tcell.NewEventKey(tcell.KeyLeft, "", 0))
		case 'l':
			a.handleExplorerKey(tcell.NewEventKey(tcell.KeyRight, "", 0))
		case 'o', ' ':
			a.activateTree(a.treeSel)
		}
	}
}

func (a *App) handleDashboardKey(ev *tcell.EventKey) {
	items := a.dashItems()
	switch ev.Key() {
	case tcell.KeyUp:
		if a.dashSel > 0 {
			a.dashSel--
		}
	case tcell.KeyDown:
		if a.dashSel < len(items)-1 {
			a.dashSel++
		}
	case tcell.KeyEnter:
		if a.dashSel >= 0 && a.dashSel < len(items) && items[a.dashSel].run != nil {
			items[a.dashSel].run()
		}
	case tcell.KeyRune:
		switch ev.Str() {
		case "k":
			a.handleDashboardKey(tcell.NewEventKey(tcell.KeyUp, "", 0))
		case "j":
			a.handleDashboardKey(tcell.NewEventKey(tcell.KeyDown, "", 0))
		}
	}
}

// leaderEntries is the flat leader tree shown by which-key after Ctrl+K.
func (a *App) leaderEntries() []LeaderEntry {
	return []LeaderEntry{
		{Key: 'f', Label: "Find File", Run: a.openFilePalette},
		{Key: '/', Label: "Grep Workspace", Run: a.openGrepPalette},
		{Key: 'e', Label: "Explorer", Run: a.toggleSidebar},
		{Key: 'k', Label: "Hover Docs", Run: a.requestHover},
		{Key: 'd', Label: "Definition", Run: a.gotoDefinition},
		{Key: 'b', Label: "Buffers", Run: a.openBufferPalette},
		{Key: 'c', Label: "Commands", Run: a.openCommandPalette},
		{Key: 'w', Label: "Save", Run: a.SaveActive},
		{Key: 'x', Label: "Close Buffer", Run: a.closeActiveTab},
		{Key: '?', Label: "Keymaps", Run: a.openKeymapPalette},
		{Key: 'q', Label: "Quit", Run: a.requestQuit},
	}
}
