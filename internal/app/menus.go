package app

import (
	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// menuBarTitles are the top-level menus in draw order. menu.file, menu.edit,
// menu.selection, menu.view, menu.go, menu.run, menu.terminal and menu.help
// open the corresponding drop-down (also triggered by clicking the strip).
var menuBarTitles = []string{"File", "Edit", "Selection", "View", "Go", "Run", "Terminal", "Help"}

// menuBarIndex maps a menu id ("menu.file", ...) to its strip index.
func menuBarIndex(id string) int {
	switch id {
	case "menu.file":
		return 0
	case "menu.edit":
		return 1
	case "menu.selection":
		return 2
	case "menu.view":
		return 3
	case "menu.go":
		return 4
	case "menu.run":
		return 5
	case "menu.terminal":
		return 6
	case "menu.help":
		return 7
	case "menu.options":
		return -1
	}
	return -1
}

// openMenu opens the drop-down menu for command id at the strip position of
// its title (or at the top-left corner when the menu strip is hidden, e.g.
// via the ttt Alt+ accelerator keys).
func (a *App) openMenu(id string) {
	items := a.menuItemsFor(id)
	if len(items) == 0 {
		return
	}
	title := "Options"
	if idx := menuBarIndex(id); idx >= 0 {
		title = menuBarTitles[idx]
	}
	x, y := 0, 0
	if idx := menuBarIndex(id); idx >= 0 {
		if a.menuVisible && idx < len(a.geom.menuBarRects) {
			x = a.geom.menuBarRects[idx].X
			y = a.geom.menuBarRects[idx].Y
		} else if a.menuVisible {
			x = 1 + idx*9
		} else {
			x = 1 + idx*9
		}
	}
	a.openContextMenu(title, items, x, y)
	if a.menu != nil {
		a.menu.menuIndex = menuBarIndex(id)
	}
	// Clamp the menu horizontally where possible (openContextMenu already does).
}

// openMenuAt opens the drop-down of the strip title at index i (mouse click).
func (a *App) openMenuAt(i int) {
	if i < 0 || i >= len(menuBarTitles) {
		return
	}
	id := "menu." + lowerTitle(menuBarTitles[i])
	items := a.menuItemsFor(id)
	if len(items) == 0 {
		return
	}
	x, y := 0, 0
	if a.menuVisible && i < len(a.geom.menuBarRects) {
		r := a.geom.menuBarRects[i]
		x, y = r.X, r.Y
	} else {
		x = 1 + i*9
	}
	a.openContextMenu(menuBarTitles[i], items, x, y)
	if a.menu != nil {
		a.menu.menuIndex = i
	}
}

func lowerTitle(s string) string {
	switch s {
	case "File":
		return "file"
	case "Edit":
		return "edit"
	case "Selection":
		return "selection"
	case "View":
		return "view"
	case "Go":
		return "go"
	case "Run":
		return "run"
	case "Terminal":
		return "terminal"
	case "Help":
		return "help"
	}
	return ""
}

// menuItemsFor builds the contextual drop-down entries for a menu id.
func (a *App) menuItemsFor(id string) []menuItem {
	cmd := func(id string) func() {
		return func() { a.runCommand(id) }
	}
	switch id {
	case "menu.file":
		return []menuItem{
			{Label: "New File", Hint: "Ctrl+N", Run: cmd("file.new")},
			{Label: "Find File…", Hint: "Ctrl+P", Run: cmd("file.quickOpen")},
			{Label: "Open Folder…", Hint: "Ctrl+O", Run: cmd("workspace.openFolder")},
			{Label: "Open Current File With…", Run: cmd("file.openWith")},
			{Label: "Save", Hint: "Ctrl+S", Run: cmd("file.save")},
			{Label: "Save As…", Hint: "Ctrl+Shift+S", Run: cmd("file.saveAs")},
			{Label: "Reload from Disk", Run: cmd("file.reloadFromDisk")},
			{Label: "Close Tab", Hint: "Ctrl+W", Run: cmd("tab.close")},
			{Label: "Close Other Tabs", Run: cmd("tab.closeOthers")},
			{Label: "Close All Saved Tabs", Run: cmd("tab.closeAllSaved")},
			{Label: "Reopen Closed Tab", Run: cmd("tab.reopenClosed")},
			{Label: "Clear Saved Tabs", Run: cmd("session.clear")},
			{Label: "Quit", Hint: "Ctrl+Q", Run: cmd("editor.quit")},
		}
	case "menu.edit":
		return []menuItem{
			{Label: "Undo", Hint: "Ctrl+Z", Run: cmd("editor.undo")},
			{Label: "Redo", Hint: "Ctrl+Y", Run: cmd("editor.redo")},
			{Label: "Cut", Hint: "Ctrl+X", Run: cmd("editor.cut")},
			{Label: "Copy", Hint: "Ctrl+C", Run: cmd("editor.copy")},
			{Label: "Paste", Hint: "Ctrl+V", Run: cmd("editor.paste")},
			{Label: "Select All", Hint: "Ctrl+A", Run: cmd("editor.selectAll")},
			{Label: "Find", Hint: "Ctrl+F", Run: cmd("search.find")},
			{Label: "Find and Replace", Hint: "Ctrl+R", Run: cmd("search.replace")},
			{Label: "Toggle Line Comment", Hint: "Ctrl+/", Run: cmd("editor.toggleComment")},
			{Label: "Transform to Uppercase", Run: cmd("editor.toUpperCase")},
			{Label: "Transform to Lowercase", Run: cmd("editor.toLowerCase")},
			{Label: "Sort Lines Ascending", Run: cmd("editor.sortLinesAsc")},
			{Label: "Unique Lines", Run: cmd("editor.uniqueLines")},
			{Label: "Trim Trailing Whitespace", Run: cmd("editor.trimTrailingWhitespace")},
		}
	case "menu.selection":
		return []menuItem{
			{Label: "Select All", Hint: "Ctrl+A", Run: cmd("editor.selectAll")},
			{Label: "Add Next Occurrence", Hint: "Ctrl+D", Run: cmd("multicursor.selectNext")},
			{Label: "Select All Occurrences", Hint: "Ctrl+Shift+L", Run: cmd("multicursor.selectAll")},
			{Label: "Undo Cursor", Hint: "Ctrl+U", Run: cmd("multicursor.undoCursor")},
			{Label: "Add Cursor Above", Hint: "Alt+Shift+Up", Run: cmd("multicursor.addCursorAbove")},
			{Label: "Add Cursor Below", Hint: "Alt+Shift+Down", Run: cmd("multicursor.addCursorBelow")},
			{Label: "Split Selection into Lines", Hint: "Alt+Shift+I", Run: cmd("editor.splitSelectionToLines")},
			{Label: "Select to Line Start", Hint: "Shift+Home", Run: cmd("editor.selectToLineStart")},
			{Label: "Select to Line End", Hint: "Shift+End", Run: cmd("editor.selectToLineEnd")},
			{Label: "Select to Start of File", Run: cmd("editor.selectToFileStart")},
			{Label: "Select to End of File", Run: cmd("editor.selectToFileEnd")},
		}
	case "menu.view":
		return []menuItem{
			{Label: "Command Palette", Hint: "Ctrl+Shift+P", Run: cmd("command.palette")},
			{Label: "Explorer", Hint: "Ctrl+Shift+E", Run: cmd("sidebar.explorer")},
			{Label: "Search", Hint: "Ctrl+Shift+F", Run: cmd("sidebar.search")},
			{Label: "Source Control", Hint: "Ctrl+Shift+G", Run: cmd("sidebar.changes")},
			{Label: "Open Changes for Current File", Run: cmd("diff.open")},
			{Label: "Open Current Changes", Run: cmd("diff.currentChanges")},
			{Label: "Copy GitHub Permalink", Run: cmd("github.copyPermalink")},
			{Label: "Open GitHub Permalink in Browser", Run: cmd("github.openPermalink")},
			{Label: "Open Pull Request…", Run: cmd("github.openPR")},
			{Label: "Open Pull Request Diff", Run: cmd("github.openPRDiff")},
			{Label: "Close Pull Request Review", Run: cmd("github.closePR")},
			{Label: "Toggle Inline Diff", Run: cmd("diff.toggleInline")},
			{Label: "Next Change", Run: cmd("diff.nextChange")},
			{Label: "Previous Change", Run: cmd("diff.prevChange")},
			{Label: "Run and Debug", Hint: "Ctrl+Shift+D", Run: cmd("sidebar.run")},
			{Label: "Extensions", Hint: "Ctrl+Shift+X", Run: cmd("sidebar.extensions")},
			{Label: "Apps", Run: cmd("sidebar.apps")},
			{Label: "Outline", Run: cmd("sidebar.outline")},
			{Label: "Language Tools", Run: cmd("sidebar.languageTools")},
			{Label: "Language Tools: Formatters", Run: cmd("langtools.showFormatters")},
			{Label: "Language Tools: Debug Adapters", Run: cmd("langtools.showDebugAdapters")},
			{Label: "Restart Language Server…", Run: cmd("lsp.restartServer")},
			{Label: "Show Language Server Log", Run: cmd("lsp.showServerLog")},
			{Separator: true},
			{Label: "Add App…", Run: cmd("apps.add")},
			{Label: "Toggle Primary Side Bar", Hint: "Ctrl+B", Run: cmd("sidebar.toggle")},
			{Label: "Toggle Secondary Side Bar", Hint: "Ctrl+Alt+B", Run: cmd("view.toggleAux")},
			{Label: "Toggle Bottom Panel", Hint: "Ctrl+K B", Run: cmd("panel.toggle")},
			{Label: "Dock Panel Right", Radio: true, Checked: a.panelDock == "right", Run: cmd("panel.dockRight")},
			{Label: "Dock Panel Bottom", Radio: true, Checked: a.panelDock != "right", Run: cmd("panel.dockBottom")},
			{Label: "Toggle Menu Bar", Hint: "Alt+Shift+M", Run: cmd("menubar.toggle")},
			{Label: "Toggle Word Wrap", Run: func() { a.cycleSetting("wordWrap") }},
			{Label: "Toggle Syntax Highlighting", Run: cmd("view.toggleSyntaxHighlight")},
			{Label: "Tab Bar Style", Run: func() { a.cycleSetting("tabBarStyle") }},
			{Label: "Gutter Style", Run: func() { a.cycleSetting("gutterStyle") }},
			{Label: "Change Indentation…", Run: cmd("editor.changeIndentation")},
			{Label: "Change Line Ending…", Run: cmd("editor.changeLineEnding")},
			{Label: "Markdown: Toggle Preview", Hint: "Ctrl+Shift+V", Run: cmd("markdown.togglePreview")},
			{Label: "Theme", Run: func() { a.cycleSetting("theme") }},
		}
	case "menu.go":
		return []menuItem{
			{Label: "Go to Line…", Hint: "Ctrl+G", Run: cmd("editor.goToLine")},
			{Label: "Go to Symbol in Editor…", Run: cmd("outline.gotoSymbol")},
			{Label: "Go to Definition", Hint: "F12", Run: cmd("editor.goToDefinition")},
			{Label: "Find All References", Hint: "Ctrl+Shift+R", Run: cmd("editor.findReferences")},
			{Label: "Go to Matching Bracket", Hint: "Ctrl+K M", Run: cmd("editor.goToMatchingBracket")},
			{Label: "Go to Start of File", Hint: "Ctrl+Home", Run: cmd("editor.goToFileStart")},
			{Label: "Go to End of File", Hint: "Ctrl+End", Run: cmd("editor.goToFileEnd")},
			{Label: "Next Tab", Hint: "Alt+.", Run: cmd("tab.next")},
			{Label: "Previous Tab", Hint: "Alt+,", Run: cmd("tab.prev")},
			{Label: "Focus Group Left", Hint: "Ctrl+K Left", Run: cmd("focus.editorLeft")},
			{Label: "Focus Group Right", Hint: "Ctrl+K Right", Run: cmd("focus.editorRight")},
			{Label: "Focus Group Up", Hint: "Ctrl+K Up", Run: cmd("focus.editorUp")},
			{Label: "Focus Group Down", Hint: "Ctrl+K Down", Run: cmd("focus.editorDown")},
			{Label: "Next Group", Hint: "F6", Run: cmd("focus.nextGroup")},
			{Label: "Back", Run: func() { a.openGotoLine() }},
		}
	case "menu.run":
		return []menuItem{
			{Label: "Show Run and Debug", Hint: "Ctrl+Shift+D", Run: cmd("sidebar.run")},
			{Label: "Start Debugging", Hint: "F5", Run: cmd("debug.startOrContinue")},
			{Label: "Stop Debugging", Hint: "Shift+F5", Run: cmd("debug.stop"), Disabled: a.debugSess == nil},
			{Separator: true},
			{Label: "Continue", Hint: "F5", Run: cmd("debug.continue"), Disabled: a.debugSess == nil || a.debugSess.state != debugStateStopped},
			{Label: "Step Over", Hint: "F10", Run: cmd("debug.stepOver"), Disabled: a.debugSess == nil || a.debugSess.state != debugStateStopped},
			{Label: "Step Into", Hint: "F11", Run: cmd("debug.stepIn"), Disabled: a.debugSess == nil || a.debugSess.state != debugStateStopped},
			{Label: "Step Out", Hint: "Shift+F11", Run: cmd("debug.stepOut"), Disabled: a.debugSess == nil || a.debugSess.state != debugStateStopped},
			{Label: "Pause", Run: cmd("debug.pause"), Disabled: a.debugSess == nil || a.debugSess.state != debugStateRunning},
			{Separator: true},
			{Label: "Open Launch Configuration…", Run: cmd("debug.configure")},
			{Label: "Debug Adapters", Run: cmd("langtools.showDebugAdapters")},
			{Label: "Show Debug Output", Run: cmd("debug.showOutput")},
		}
	case "menu.terminal":
		return []menuItem{
			{Label: "Show Terminal Panel", Hint: "Ctrl+T", Run: func() { a.showPanelTab(panelTerminal) }},
			{Label: "Toggle Terminal Fullscreen", Hint: "Alt+T", Run: cmd("terminal.fullscreen")},
			{Label: "New Terminal", Hint: "Ctrl+K T", Run: cmd("terminal.new")},
			{Label: "New Terminal in Editor", Run: cmd("terminal.newInEditor")},
			{Label: "Send Next Key to Terminal", Run: cmd("terminal.sendNextKey")},
			{Label: "Toggle Shortcut Forwarding (session)", Hint: "Ctrl+F6", Run: cmd("terminal.toggleShortcutForwarding")},
			{Label: "Rename Terminal…", Run: cmd("terminal.rename")},
			{Label: "Kill Active Terminal", Run: cmd("terminal.close")},
			{Label: "Close All Terminals", Run: cmd("terminal.closeAll")},
			{Separator: true},
			{Label: "Show Problems Panel", Run: func() { a.showPanelTab(panelProblems) }},
			{Label: "Show Output Panel", Run: func() { a.showPanelTab(panelOutput) }},
			{Label: "Show References Panel", Run: func() { a.showPanelTab(panelReferences) }},
			{Label: "Toggle Bottom Panel", Hint: "Ctrl+K B", Run: cmd("panel.toggle")},
			{Label: "Dock Panel Right", Radio: true, Checked: a.panelDock == "right", Run: cmd("panel.dockRight")},
			{Label: "Dock Panel Bottom", Radio: true, Checked: a.panelDock != "right", Run: cmd("panel.dockBottom")},
			{Label: "Move Panel Tab Left", Run: cmd("panel.moveTabLeft")},
			{Label: "Move Panel Tab Right", Run: cmd("panel.moveTabRight")},
			{Separator: true},
			{Label: "Run Active File", Run: func() { a.toast("Tasks and test runners arrive with the toolchain milestone (P6)", toastInfo) }},
		}
	case "menu.help":
		return []menuItem{
			{Label: "Command Palette", Hint: "Ctrl+Shift+P", Run: cmd("command.palette")},
			{Label: "Keyboard Shortcuts", Hint: "Ctrl+K Ctrl+S", Run: cmd("view.keybindings")},
			{Label: "Open Settings", Hint: "Ctrl+,", Run: cmd("settings.openUI")},
			{Label: "Open Settings (JSON)", Run: cmd("settings.openJSON")},
			{Label: "Show Output Panel", Run: func() { a.showPanelTab(panelOutput) }},
			{Label: "Show Problems Panel", Run: func() { a.showPanelTab(panelProblems) }},
			{Label: "About one-editor-new", Run: func() { a.toast("one-editor-new "+Version+" — terminal editor", toastInfo) }},
		}
	case "menu.options":
		return []menuItem{
			{Label: "Editor Options…", Hint: "Settings", Run: func() { a.openSettingsPaletteFiltered("Editor") }},
			{Label: "Appearance Options…", Run: func() { a.openSettingsPaletteFiltered("Appearance") }},
			{Label: "Files Options…", Run: func() { a.openSettingsPaletteFiltered("Files") }},
			{Label: "Keymap Options…", Run: func() { a.openSettingsPaletteFiltered("Keymap") }},
			{Label: "General Options…", Run: func() { a.openSettingsPaletteFiltered("General") }},
			{Label: "Toggle Word Wrap", Run: func() { a.cycleSetting("wordWrap") }},
			{Label: "Tab Bar Style", Run: func() { a.cycleSetting("tabBarStyle") }},
			{Label: "Gutter Style", Run: func() { a.cycleSetting("gutterStyle") }},
			{Label: "Full Line Selection", Run: func() { a.cycleSetting("fullLineSelection") }},
			{Label: "Show Trailing Newline", Run: func() { a.cycleSetting("showTrailingNewline") }},
			{Label: "Toggle Syntax Highlighting", Run: cmd("view.toggleSyntaxHighlight")},
			{Label: "Open Web Links in Outer Terminal", Run: func() { a.cycleSetting("linksNative") }},
			{Label: "Menu Bar", Run: func() { a.cycleSetting("showMenuBar") }},
			{Label: "Diff Views", Submenu: a.diffOptionsMenu()},
			{Label: "Git Files", Submenu: a.gitFilesOptionsMenu()},
			{Label: "Change Indentation…", Run: cmd("editor.changeIndentation")},
			{Label: "Open Settings (JSON)", Run: cmd("settings.openJSON")},
		}
	}
	return nil
}

// handleMenuBarMouse handles clicks on the menu strip row.
func (a *App) handleMenuBarMouse(mx, my int, btn tcell.ButtonMask) bool {
	if !a.menuVisible || my != 0 || btn&tcell.Button1 == 0 {
		return false
	}
	for i, r := range a.geom.menuBarRects {
		if r.Contains(mx, my) {
			a.openMenuAt(i)
			return true
		}
	}
	return false
}

var _ = ui.Width
