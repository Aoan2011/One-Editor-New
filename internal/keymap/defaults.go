package keymap

// Preset names accepted by Preset.
const (
	PresetVSCode = "vscode"
	PresetTTT    = "ttt"
)

// When-context keys evaluated by the built-in bindings. The app sets them on
// every key press.
const (
	WhenEditorTextFocus = "editorTextFocus"
	WhenEditorReadonly  = "editorReadonly"
	WhenInQuickInput    = "inQuickInput"
	WhenInMenu          = "inMenu"
	WhenSidebarFocus    = "sidebarFocus"
	WhenPanelFocus      = "panelFocus"
	WhenTerminalFocus   = "terminalFocus"
	WhenMultipleCursors = "multipleCursors"
)

// Preset returns the default bindings for name ("vscode" or "ttt"). Unknown
// names fall back to the VS Code preset.
func Preset(name string) []Binding {
	if name == PresetTTT {
		return tttBindings()
	}
	return vscodeBindings()
}

func bind(table *[]Binding, seq, command, when string) {
	b, err := NewBinding(seq, command, when)
	if err != nil {
		panic(err)
	}
	*table = append(*table, b)
}

// vscodeBindings follows VS Code habits and keeps the legacy Ctrl+K leader
// aliases from the P0 prototype so existing muscle memory keeps working.
func vscodeBindings() []Binding {
	var t []Binding
	// General / navigation.
	bind(&t, "ctrl+shift+p", "command.palette", "")
	bind(&t, "ctrl+p", "file.quickOpen", "")
	bind(&t, "ctrl+shift+e", "sidebar.explorer", "")
	bind(&t, "ctrl+shift+f", "sidebar.search", "")
	bind(&t, "ctrl+shift+g", "sidebar.changes", "")
	bind(&t, "ctrl+shift+d", "sidebar.run", "")
	bind(&t, "ctrl+shift+x", "sidebar.extensions", "")
	bind(&t, "ctrl+alt+b", "view.toggleAux", "")
	bind(&t, "ctrl+b", "sidebar.toggle", "")
	bind(&t, "ctrl+0", "sidebar.focus", "")
	bind(&t, "ctrl+shift+m", "panel.toggle", "")
	// Terminal.
	bind(&t, "ctrl+t", "terminal.toggle", "")
	bind(&t, "alt+t", "terminal.fullscreen", "")
	bind(&t, "ctrl+k t", "terminal.new", "")
	bind(&t, "ctrl+k", "terminal.sendNextKey", WhenTerminalFocus)
	bind(&t, "ctrl+f6", "terminal.toggleShortcutForwarding", "")
	bind(&t, "ctrl+,", "settings.openUI", "")
	bind(&t, "f6", "focus.nextGroup", "")
	bind(&t, "shift+f6", "focus.prevGroup", "")
	bind(&t, "ctrl+k left", "focus.editorLeft", "")
	bind(&t, "ctrl+k right", "focus.editorRight", "")
	bind(&t, "ctrl+k up", "focus.editorUp", "")
	bind(&t, "ctrl+k down", "focus.editorDown", "")
	bind(&t, "ctrl+q", "editor.quit", "")
	// Legacy P0 leader aliases (VS Code preset only).
	bind(&t, "ctrl+k c", "command.palette", "")
	bind(&t, "ctrl+k f", "file.quickOpen", "")
	bind(&t, "ctrl+k /", "search.workspaceGrep", "")
	bind(&t, "ctrl+k e", "sidebar.explorer", "")
	bind(&t, "ctrl+k w", "file.save", "")
	bind(&t, "ctrl+k x", "tab.close", "")
	bind(&t, "ctrl+k q", "editor.quit", "")
	bind(&t, "ctrl+k ?", "view.keybindings", "")
	bind(&t, "ctrl+k b", "panel.toggle", "")
	bind(&t, "ctrl+k k", "editor.hover", WhenEditorTextFocus)
	bind(&t, "ctrl+k d", "editor.goToDefinition", WhenEditorTextFocus)
	// File.
	bind(&t, "ctrl+n", "file.new", "")
	bind(&t, "ctrl+o", "workspace.openFolder", "")
	bind(&t, "ctrl+s", "file.save", "")
	bind(&t, "ctrl+k s", "file.saveAs", "")
	bind(&t, "ctrl+shift+s", "file.saveAs", "")
	// Tabs.
	bind(&t, "alt+.", "tab.next", "!inQuickInput")
	bind(&t, "alt+,", "tab.prev", "!inQuickInput")
	bind(&t, "ctrl+w", "tab.close", "!inQuickInput")
	bind(&t, "ctrl+k enter", "tab.pin", WhenEditorTextFocus)
	// Splits.
	bind(&t, "ctrl+\\", "split.right", WhenEditorTextFocus)
	// Keybindings editor.
	bind(&t, "ctrl+k ctrl+s", "view.keybindings", "")
	// Editor editing.
	const ed = WhenEditorTextFocus
	bind(&t, "ctrl+z", "editor.undo", ed)
	bind(&t, "ctrl+y", "editor.redo", ed)
	bind(&t, "ctrl+shift+z", "editor.redo", ed)
	bind(&t, "ctrl+a", "editor.selectAll", ed)
	bind(&t, "ctrl+c", "editor.copy", ed)
	bind(&t, "ctrl+x", "editor.cut", ed)
	bind(&t, "ctrl+v", "editor.paste", ed)
	bind(&t, "ctrl+g", "editor.goToLine", ed)
	bind(&t, "ctrl+home", "editor.goToFileStart", ed)
	bind(&t, "ctrl+end", "editor.goToFileEnd", ed)
	bind(&t, "ctrl+shift+home", "editor.selectToFileStart", ed)
	bind(&t, "ctrl+shift+end", "editor.selectToFileEnd", ed)
	bind(&t, "ctrl+left", "editor.moveWordLeft", ed)
	bind(&t, "ctrl+right", "editor.moveWordRight", ed)
	bind(&t, "ctrl+shift+left", "editor.selectWordLeft", ed)
	bind(&t, "ctrl+shift+right", "editor.selectWordRight", ed)
	bind(&t, "alt+backspace", "editor.deleteWordLeft", ed)
	bind(&t, "alt+delete", "editor.deleteWordRight", ed)
	bind(&t, "ctrl+delete", "editor.deleteWordRight", ed)
	bind(&t, "ctrl+/", "editor.toggleComment", ed)
	bind(&t, "ctrl+enter", "editor.insertLineBelow", ed)
	bind(&t, "alt+up", "editor.moveLineUp", ed)
	bind(&t, "alt+down", "editor.moveLineDown", ed)
	bind(&t, "ctrl+shift+k", "editor.deleteLine", ed)
	bind(&t, "ctrl+k j", "editor.joinLines", ed)
	bind(&t, "ctrl+k o", "editor.sortLinesAsc", ed)
	bind(&t, "ctrl+k m", "editor.goToMatchingBracket", ed)
	bind(&t, "ctrl+shift+\\", "editor.deleteLine", ed)
	// Multi-cursor.
	bind(&t, "ctrl+d", "multicursor.selectNext", ed)
	bind(&t, "ctrl+shift+l", "multicursor.selectAll", ed)
	bind(&t, "ctrl+k l", "multicursor.selectAll", ed)
	bind(&t, "ctrl+u", "multicursor.undoCursor", ed)
	bind(&t, "ctrl+k u", "multicursor.undoCursor", ed)
	bind(&t, "alt+shift+up", "multicursor.addCursorAbove", ed)
	bind(&t, "alt+shift+down", "multicursor.addCursorBelow", ed)
	bind(&t, "alt+shift+left", "editor.selectCharLeft", ed)
	bind(&t, "alt+shift+right", "editor.selectCharRight", ed)
	bind(&t, "alt+shift+i", "editor.splitSelectionToLines", ed)
	// Folding.
	bind(&t, "ctrl+k [", "fold.toggle", ed)
	bind(&t, "ctrl+k 0", "fold.collapseAll", ed)
	bind(&t, "ctrl+k 9", "fold.expandAll", ed)
	// Search.
	bind(&t, "ctrl+f", "search.find", ed)
	bind(&t, "ctrl+h", "search.replace", ed)
	bind(&t, "ctrl+r", "search.replace", ed)
	bind(&t, "f3", "search.findNext", ed)
	bind(&t, "shift+f3", "search.findPrev", ed)
	// Scrolling.
	bind(&t, "ctrl+up", "view.scrollLineUp", ed)
	bind(&t, "ctrl+down", "view.scrollLineDown", ed)
	bind(&t, "ctrl+k pgup", "view.scrollUp", ed)
	bind(&t, "ctrl+k pgdn", "view.scrollDown", ed)
	// LSP.
	bind(&t, "ctrl+space", "editor.autocomplete", ed)
	bind(&t, "ctrl+k i", "editor.hover", ed)
	bind(&t, "ctrl+.", "editor.codeActions", ed)
	bind(&t, "f2", "editor.rename", ed)
	bind(&t, "f12", "editor.goToDefinition", ed)
	bind(&t, "shift+f12", "editor.goToImplementation", ed)
	bind(&t, "ctrl+shift+f12", "editor.goToTypeDefinition", ed)
	bind(&t, "ctrl+shift+r", "editor.findReferences", ed)
	bind(&t, "shift+alt+f", "editor.formatDocument", ed)
	bind(&t, "ctrl+shift+v", "markdown.togglePreview", ed)
	// Help.
	bind(&t, "ctrl+k ctrl+p", "help.shortcuts", "")
	return t
}

// tttBindings mirrors the default shortcuts documented by the ttt reference
// so migrating users can enable "keymap.preset": "ttt" and keep their muscle
// memory. Commands that are not yet implemented in this build are reported as
// unavailable rather than silently swallowed.
func tttBindings() []Binding {
	var t []Binding
	const ed = WhenEditorTextFocus
	// General.
	bind(&t, "ctrl+q", "editor.quit", "")
	bind(&t, "ctrl+p", "command.palette", "")
	bind(&t, "ctrl+k p", "file.quickOpen", "")
	bind(&t, "f6", "focus.nextGroup", "")
	bind(&t, "shift+f6", "focus.prevGroup", "")
	bind(&t, "ctrl+k left", "focus.editorLeft", "")
	bind(&t, "ctrl+k right", "focus.editorRight", "")
	bind(&t, "ctrl+k up", "focus.editorUp", "")
	bind(&t, "ctrl+k down", "focus.editorDown", "")
	// File.
	bind(&t, "ctrl+n", "file.new", "")
	bind(&t, "ctrl+o", "workspace.openFolder", "")
	bind(&t, "ctrl+s", "file.save", "")
	bind(&t, "ctrl+k s", "file.saveAs", "")
	// Editor.
	bind(&t, "ctrl+z", "editor.undo", ed)
	bind(&t, "ctrl+y", "editor.redo", ed)
	bind(&t, "ctrl+a", "editor.selectAll", ed)
	bind(&t, "ctrl+c", "editor.copy", ed)
	bind(&t, "ctrl+x", "editor.cut", ed)
	bind(&t, "ctrl+v", "editor.paste", ed)
	bind(&t, "ctrl+shift+v", "markdown.togglePreview", ed)
	bind(&t, "ctrl+g", "editor.goToLine", ed)
	bind(&t, "ctrl+/", "editor.toggleComment", ed)
	bind(&t, "ctrl+enter", "editor.insertLineBelow", ed)
	bind(&t, "alt+up", "editor.moveLineUp", ed)
	bind(&t, "alt+down", "editor.moveLineDown", ed)
	bind(&t, "ctrl+k k", "editor.deleteLine", ed)
	bind(&t, "ctrl+k j", "editor.joinLines", ed)
	bind(&t, "ctrl+k o", "editor.sortLinesAsc", ed)
	bind(&t, "ctrl+k m", "editor.goToMatchingBracket", ed)
	// Word navigation.
	bind(&t, "ctrl+home", "editor.goToFileStart", ed)
	bind(&t, "ctrl+end", "editor.goToFileEnd", ed)
	bind(&t, "ctrl+shift+home", "editor.selectToFileStart", ed)
	bind(&t, "ctrl+shift+end", "editor.selectToFileEnd", ed)
	bind(&t, "home", "editor.goToLineStart", ed)
	bind(&t, "end", "editor.goToLineEnd", ed)
	bind(&t, "shift+home", "editor.selectToLineStart", ed)
	bind(&t, "shift+end", "editor.selectToLineEnd", ed)
	bind(&t, "ctrl+left", "editor.moveWordLeft", ed)
	bind(&t, "ctrl+right", "editor.moveWordRight", ed)
	bind(&t, "ctrl+shift+left", "editor.selectWordLeft", ed)
	bind(&t, "ctrl+shift+right", "editor.selectWordRight", ed)
	bind(&t, "alt+backspace", "editor.deleteWordLeft", ed)
	bind(&t, "alt+delete", "editor.deleteWordRight", ed)
	bind(&t, "ctrl+delete", "editor.deleteWordRight", ed)
	// Multi-cursor.
	bind(&t, "ctrl+d", "multicursor.selectNext", ed)
	bind(&t, "ctrl+k l", "multicursor.selectAll", ed)
	bind(&t, "ctrl+k u", "multicursor.undoCursor", ed)
	bind(&t, "alt+shift+up", "multicursor.addCursorAbove", ed)
	bind(&t, "alt+shift+down", "multicursor.addCursorBelow", ed)
	bind(&t, "alt+shift+left", "editor.selectCharLeft", ed)
	bind(&t, "alt+shift+right", "editor.selectCharRight", ed)
	bind(&t, "alt+shift+i", "editor.splitSelectionToLines", ed)
	// Code folding.
	bind(&t, "ctrl+k [", "fold.toggle", ed)
	bind(&t, "ctrl+k 0", "fold.collapseAll", ed)
	bind(&t, "ctrl+k 9", "fold.expandAll", ed)
	// Search.
	bind(&t, "ctrl+f", "search.find", ed)
	bind(&t, "ctrl+r", "search.replace", ed)
	bind(&t, "f3", "search.findNext", ed)
	bind(&t, "shift+f3", "search.findPrev", ed)
	// View.
	bind(&t, "ctrl+b", "sidebar.toggle", "")
	bind(&t, "ctrl+shift+e", "sidebar.explorer", "")
	bind(&t, "ctrl+shift+f", "sidebar.search", "")
	bind(&t, "ctrl+shift+g", "sidebar.changes", "")
	bind(&t, "ctrl+shift+d", "sidebar.run", "")
	bind(&t, "ctrl+shift+x", "sidebar.extensions", "")
	bind(&t, "ctrl+alt+b", "view.toggleAux", "")
	bind(&t, "ctrl+up", "view.scrollLineUp", ed)
	bind(&t, "ctrl+down", "view.scrollLineDown", ed)
	bind(&t, "ctrl+k b", "panel.toggle", "")
	bind(&t, "alt+shift+m", "menubar.toggle", "")
	bind(&t, "ctrl+k e", "sidebar.explorer", "")
	bind(&t, "ctrl+k f", "sidebar.search", "")
	bind(&t, "ctrl+k r", "sidebar.searchReplace", "")
	bind(&t, "ctrl+k c", "sidebar.changes", "")
	bind(&t, "ctrl+k y", "view.keybindings", "")
	bind(&t, "ctrl+k ,", "settings.openUI", "")
	bind(&t, "ctrl+0", "sidebar.focus", "")
	// Tabs.
	bind(&t, "alt+.", "tab.next", "")
	bind(&t, "alt+,", "tab.prev", "")
	bind(&t, "ctrl+w", "tab.close", "")
	bind(&t, "ctrl+k enter", "tab.pin", ed)
	// LSP.
	bind(&t, "ctrl+space", "editor.autocomplete", ed)
	bind(&t, "ctrl+u", "editor.autocomplete", ed)
	bind(&t, "ctrl+k i", "editor.hover", ed)
	bind(&t, "ctrl+.", "editor.codeActions", ed)
	bind(&t, "f2", "editor.rename", ed)
	bind(&t, "f12", "editor.goToDefinition", ed)
	bind(&t, "shift+f12", "editor.goToImplementation", ed)
	bind(&t, "ctrl+l i", "editor.goToImplementation", ed)
	bind(&t, "ctrl+l e", "editor.formatDocument", ed)
	bind(&t, "ctrl+l f", "editor.formatExternal", ed)
	bind(&t, "ctrl+l s", "editor.formatSelection", ed)
	bind(&t, "ctrl+l o", "editor.organizeImports", ed)
	bind(&t, "ctrl+l x", "editor.fixAll", ed)
	bind(&t, "ctrl+l r", "editor.findReferences", ed)
	bind(&t, "ctrl+l t", "editor.goToTypeDefinition", ed)
	// Terminal.
	bind(&t, "ctrl+t", "terminal.toggle", "")
	bind(&t, "alt+t", "terminal.fullscreen", "")
	bind(&t, "ctrl+k t", "terminal.new", "")
	bind(&t, "ctrl+k", "terminal.sendNextKey", WhenTerminalFocus)
	bind(&t, "ctrl+f6", "terminal.toggleShortcutForwarding", "")
	// Menus.
	bind(&t, "alt+f", "menu.file", "")
	bind(&t, "alt+e", "menu.edit", "")
	bind(&t, "alt+s", "menu.selection", "")
	bind(&t, "alt+v", "menu.view", "")
	bind(&t, "alt+o", "menu.options", "")
	bind(&t, "alt+h", "menu.help", "")
	// Debug.
	bind(&t, "f5", "debug.startOrContinue", "")
	bind(&t, "shift+f5", "debug.stop", "")
	bind(&t, "f10", "debug.stepOver", "")
	bind(&t, "f11", "debug.stepIn", "")
	bind(&t, "shift+f11", "debug.stepOut", "")
	return t
}
