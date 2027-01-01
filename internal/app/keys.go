package app

import (
	"sort"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/keymap"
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

// keyContext builds the when-clause context for the current UI state.
func (a *App) keyContext() keymap.Context {
	t := a.ActiveTab()
	modal := a.palette != nil || a.input != nil || a.form != nil || a.findBar != nil
	ctx := keymap.Context{
		keymap.WhenInQuickInput:    modal,
		keymap.WhenEditorTextFocus: a.focus == focusEditor && t != nil && t.Term == nil && !modal && a.pendingApproval() == nil,
		keymap.WhenSidebarFocus:    a.focus == focusExplorer && !modal,
		keymap.WhenPanelFocus:      a.focus == focusPanel && !modal,
		keymap.WhenTerminalFocus:   a.terminalFocused() && !modal,
		"hasSelection":             t != nil && t.Buf.HasSelection(),
	}
	if t != nil {
		ctx[keymap.WhenMultipleCursors] = t.Buf.CursorCount() > 1
	}
	return ctx
}

// keyContextForTerminal builds a context for terminal-focused shortcut
// resolution: editor- and sidebar-scoped bindings are excluded so chords that
// would edit a hidden buffer reach the shell instead.
func (a *App) keyContextForTerminal() keymap.Context {
	ctx := a.keyContext()
	ctx[keymap.WhenEditorTextFocus] = false
	ctx[keymap.WhenSidebarFocus] = false
	ctx[keymap.WhenInQuickInput] = false
	ctx[keymap.WhenTerminalFocus] = true
	ctx[keymap.WhenMultipleCursors] = false
	ctx["hasSelection"] = false
	ctx[keymap.WhenPanelFocus] = a.focus == focusPanel && a.panelTabKind() == panelTerminal
	return ctx
}

// clearPending drops any half-entered chord, its hint overlay and any armed
// terminal shortcut forwarding.
func (a *App) clearPending() {
	a.pendingKeys = nil
	a.whichKey = nil
	a.cancelTermForward()
}

// hintEntries converts resolver hints into which-key entries.
func (a *App) hintEntries(hints []keymap.Hint) []LeaderEntry {
	entries := make([]LeaderEntry, 0, len(hints))
	for _, h := range hints {
		label := h.Binding.Command
		if c, ok := a.findCommand(h.Binding.Command); ok {
			label = c.hint()
		}
		keyLabel := h.Next
		if h.Chord.IsRune() && h.Chord.Mods == 0 {
			keyLabel = h.Chord.Key
		}
		entries = append(entries, LeaderEntry{KeyLabel: keyLabel, Label: label})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].KeyLabel < entries[j].KeyLabel
	})
	return entries
}

// handleChord resolves one chord, possibly completing a multi-chord sequence.
// It returns true when the key was consumed by the keymap (matched a command,
// extended a pending prefix, or cancelled an unknown pending continuation).
func (a *App) handleChord(ch keymap.Chord) bool {
	seq := make([]keymap.Chord, 0, len(a.pendingKeys)+1)
	seq = append(seq, a.pendingKeys...)
	seq = append(seq, ch)
	m := a.keyres.Resolve(seq, a.keyContext())
	switch {
	case m.Found:
		a.clearPending()
		a.runCommand(m.Command)
		return true
	case m.Prefix:
		a.pendingKeys = seq
		a.whichKey = &WhichKey{Title: keymap.Label(seq) + " leader", Entries: a.hintEntries(m.Hints)}
		a.comp = nil
		a.hover = nil
		return true
	default:
		if len(a.pendingKeys) > 0 {
			a.clearPending()
			return true
		}
		return false
	}
}

func (a *App) handleKey(ev *tcell.EventKey) {
	// The permission dialog is modal: nothing else reacts until it is answered.
	if a.pendingApproval() != nil {
		a.handleApprovalKey(ev)
		return
	}
	if a.form != nil {
		a.handleFormKey(ev)
		return
	}
	if a.menu != nil {
		a.handleMenuKey(ev)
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
	if a.findBar != nil {
		a.handleFindKey(ev)
		return
	}
	if a.sigHelp != nil && a.handleSignatureHelpKey(ev) {
		return
	}
	if a.locPicker != nil && a.handleLocationPickerKey(ev) {
		return
	}
	if a.comp != nil && a.handleCompletionKey(ev) {
		return
	}
	// Terminal focus routes keys through the forwarding rules: global
	// shortcuts/chords take priority (editor-scoped chords are excluded) unless
	// terminal.forwardShortcuts forwards them directly; Ctrl+K arms Send Next
	// Key, and terminal-local clipboard/scroll handling runs last.
	if a.terminalFocused() {
		a.handleTerminalFocusedKey(ev)
		return
	}
	if a.termForwardArmed {
		a.termForwardArmed = false
	}
	// F6 cycles merge panes first; past the last pane the normal focus-cycle
	// command takes over.
	if a.focus == focusEditor && ev.Key() == tcell.KeyF6 {
		if t := a.ActiveTab(); t != nil && t.Merge != nil {
			dir := 1
			if ev.Modifiers()&tcell.ModShift != 0 {
				dir = -1
			}
			if a.mergeStepFocus(t, dir) {
				return
			}
		}
	}
	if chord, ok := a.chordForEvent(ev); ok && a.handleChord(chord) {
		return
	}
	if len(a.pendingKeys) > 0 {
		a.clearPending()
		return
	}
	// Raw fallbacks for keys that are not in the binding table.
	switch ev.Key() {
	case tcell.KeyF1:
		a.openCommandPalette()
		return
	}
	if isCtrlSpace(ev) {
		a.triggerCompletion()
		return
	}
	// Escape cancels a tab drag before anything else consumes it.
	if a.dragTab != nil && ev.Key() == tcell.KeyEscape {
		a.dragTab, a.dragFrom, a.dragMoved = nil, nil, false
		a.doingDragReset()
		return
	}
	if len(a.tabs) == 0 {
		a.handleDashboardKey(ev)
		return
	}
	if a.focus == focusExplorer {
		if a.sidebarView == sidebarExplorer {
			a.handleExplorerKey(ev)
		} else {
			a.handleSideViewKey(ev)
		}
		return
	}
	if a.focus == focusPanel {
		a.handlePanelKey(ev)
		return
	}
	a.handleEditorKey(ev)
}

// doingDragReset clears leftover drag flags after a cancelled tab drag.
func (a *App) doingDragReset() { a.dragging = false }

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

// toggleSidebar shows/focuses the active sidebar view or hides it when already
// focused (Ctrl+B keeps the existing focus-toggling habit).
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
	a.whichKey = nil
	a.comp = nil
	a.hover = nil
	a.saveState()
}

// setClipboard stores text in the internal fallback buffer and writes it to
// the system clipboard when a backend is available. Clipboard failures never
// block editing; paste falls back to the internal buffer.
func (a *App) setClipboard(text string) {
	a.clipboard = text
	if a.clipWrite != nil {
		_ = a.clipWrite(text)
	}
}

// readClipboard returns the system clipboard text when readable, falling back
// to the internal buffer only when no system backend is available.
func (a *App) readClipboard() string {
	if a.clipRead != nil {
		if text, err := a.clipRead(); err == nil {
			return strings.ReplaceAll(text, "\r\n", "\n")
		}
	}
	return a.clipboard
}

func (a *App) copySelection() {
	t := a.ActiveTab()
	if t != nil && a.focus == focusEditor && tabIsMarkdown(t) && t.Preview {
		a.copyPreviewSelection(t)
		return
	}
	if t != nil && t.Merge != nil && a.focus == focusEditor {
		b := t.Merge.resultBuf
		if b != nil && b.HasSelection() {
			a.setClipboard(b.SelectedText())
			a.toast("Copied "+itoa(len([]rune(a.clipboard)))+" chars", toastInfo)
			return
		}
	}
	if t == nil || a.focus != focusEditor || !t.Buf.HasSelection() {
		a.toast("Nothing selected — drag or Shift+arrows to select", toastInfo)
		return
	}
	a.setClipboard(t.Buf.SelectedText())
	a.toast("Copied "+itoa(len([]rune(a.clipboard)))+" chars", toastInfo)
}

func (a *App) cutSelection() {
	t := a.ActiveTab()
	if t != nil && a.focus == focusEditor && tabIsMarkdown(t) && t.Preview {
		a.toast("Markdown preview is read-only — toggle to source to edit", toastWarn)
		return
	}
	if t != nil && t.Merge != nil && a.focus == focusEditor {
		m := t.Merge
		if b := m.resultBuf; b != nil && b.HasSelection() {
			a.mergePush(t, m)
			a.setClipboard(b.CutSelection())
			a.flushMergeResultEdits(t, m)
			a.toast("Cut "+itoa(len([]rune(a.clipboard)))+" chars", toastInfo)
			return
		}
	}
	if t == nil || a.focus != focusEditor || !t.Buf.HasSelection() {
		a.toast("Nothing selected — drag or Shift+arrows to select", toastInfo)
		return
	}
	a.setClipboard(t.Buf.CutSelection())
	a.afterEdit(t)
	a.toast("Cut "+itoa(len([]rune(a.clipboard)))+" chars", toastInfo)
}

func (a *App) pasteClipboard() {
	t := a.ActiveTab()
	if t == nil || a.focus != focusEditor {
		return
	}
	if tabIsMarkdown(t) && t.Preview {
		a.toast("Markdown preview is read-only — toggle to source to edit", toastWarn)
		return
	}
	text := a.readClipboard()
	if text == "" {
		return
	}
	if t.Merge != nil && t.Merge.resultBuf != nil {
		a.mergePush(t, t.Merge)
		t.Merge.resultBuf.InsertText(text)
		a.flushMergeResultEdits(t, t.Merge)
		return
	}
	t.Buf.InsertText(text)
	a.afterEdit(t)
}

// afterEdit updates derived state after the buffer changed.
func (a *App) afterEdit(t *Tab) {
	a.hover = nil
	t.freeScroll = false
	if t != nil && t.Term == nil {
		// Gutter marks refresh after a short pause, off the keystroke path.
		a.scheduleGitDiff(t)
	}
	a.lspDidChange(t)
	a.afterEditOverlays(t)
}

// afterEditOverlays keeps popup state in sync with an edit: signature help
// closes when leaving a call, the completion popup filters live, and path
// completion opens for ./ ../ or absolute path tokens.
func (a *App) afterEditOverlays(t *Tab) {
	if t == nil || t.Buf == nil {
		return
	}
	if t.Buf == nil {
		return
	}
	lastRune := rune(0)
	if cur := t.Buf.Cursor; cur.Col > 0 {
		if line := []rune(t.Buf.Line(cur.Line)); cur.Col <= len(line) {
			lastRune = line[cur.Col-1]
		}
	}
	if a.sigHelp != nil {
		if a.sigHelp.Tab != t {
			a.sigHelp = nil
		} else if t.Buf.Cursor.Col == 0 {
			a.clearSignatureHelp()
		} else {
			switch lastRune {
			case ')', ';', '{', '}':
				a.clearSignatureHelp()
			}
		}
	}
	if (lastRune == '(' || lastRune == ',') && a.ActiveTab() == t && a.focus == focusEditor &&
		a.palette == nil && a.input == nil && a.whichKey == nil {
		a.handleSignatureTrigger(t, string(lastRune))
	}
	if t.Term != nil {
		return
	}
	if a.comp != nil {
		if a.comp.tab == t && a.ActiveTab() == t {
			a.refilterCompletion(t)
		} else {
			a.comp = nil
		}
		return
	}
	if a.ActiveTab() == t {
		a.maybePathCompletion(t)
	}
}

func (a *App) handleEditorKey(ev *tcell.EventKey) {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	if t.Merge != nil {
		a.handleMergeKey(ev, t)
		return
	}
	if a.sigHelp != nil && a.handleSignatureHelpKey(ev) {
		return
	}
	b := t.Buf
	if t.Diff != nil && a.handleDiffKey(ev, t) {
		return
	}
	if tabIsMarkdown(t) && t.Preview {
		a.handleMarkdownPreviewKey(ev, t)
		return
	}
	extend := ev.Modifiers()&tcell.ModShift != 0
	if ev.Key() != tcell.KeyEscape {
		t.freeScroll = false
	}
	// Soft-wrap aware vertical navigation keeps the goal cell across rows.
	switch ev.Key() {
	case tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn:
	default:
		a.wrapGoalX = -1
	}
	if t.wrap != nil && b.CursorCount() == 1 {
		delta := 0
		switch ev.Key() {
		case tcell.KeyUp:
			delta = -1
		case tcell.KeyDown:
			delta = 1
		case tcell.KeyPgUp:
			delta = -max(1, a.geom.editorH-1)
		case tcell.KeyPgDn:
			delta = max(1, a.geom.editorH-1)
		}
		if delta != 0 {
			a.moveVisual(t, delta, extend)
			return
		}
	}
	if t.ReadOnly {
		switch ev.Key() {
		case tcell.KeyRune, tcell.KeyEnter, tcell.KeyTab, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete:
			a.toast("File is read-only (large-file protection)", toastWarn)
			return
		}
	}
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
		// Escape collapses multiple cursors back to the primary one; with a
		// single cursor it clears the selection and dismisses popups.
		if b.CursorCount() > 1 {
			b.CollapseCursors()
		} else {
			b.ClearSelection()
		}
		a.hover = nil
		a.comp = nil
	}
}

func (a *App) handleExplorerKey(ev *tcell.EventKey) {
	if a.treeFilterEditing {
		a.handleTreeFilterKey(ev)
		return
	}
	if ev.Key() == tcell.KeyEscape && a.treeFilter != "" {
		a.cancelTreeFilter(false)
		return
	}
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
		multiRoot := len(a.workspaceRoots()) > 1
		if a.treeSel < len(a.tree) && a.tree[a.treeSel].Node.Dir && a.isExpanded(a.tree[a.treeSel].Root, a.tree[a.treeSel].Node.Rel) && (a.tree[a.treeSel].Depth > 0 || multiRoot) {
			a.toggleTreeDir(a.treeSel)
		} else if a.treeSel > 0 && a.tree[a.treeSel].Depth > 0 {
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
		if a.treeSel < len(a.tree) && a.tree[a.treeSel].Node.Dir && !a.isExpanded(a.tree[a.treeSel].Root, a.tree[a.treeSel].Node.Rel) {
			a.toggleTreeDir(a.treeSel)
		} else if a.treeSel+1 < len(a.tree) && a.tree[a.treeSel+1].Depth > a.tree[a.treeSel].Depth {
			a.treeSel++
		}
	case tcell.KeyF2:
		a.explorerRename()
	case tcell.KeyDelete:
		a.explorerDelete()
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
		case 'a':
			a.explorerNewFile()
		case 'A':
			a.explorerNewFolder()
		case 'd':
			a.explorerDuplicate()
		case 'r':
			a.explorerRefresh()
		case 'y':
			a.explorerCopyPath()
		case '/':
			a.startTreeFilter()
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
