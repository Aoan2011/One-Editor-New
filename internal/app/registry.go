package app

import (
	"github.com/one-editor-new/one-editor-new/internal/editor"
)

// appCommand is one entry of the command registry. Every UI surface (command
// palette, keymap, menus, plugin bridge) resolves commands through this table.
type appCommand struct {
	ID    string
	Title string // palette label
	Hint  string // short label for chord hints and menus; defaults to Title
	Glyph string
	Color string
	Run   func()
}

func (c appCommand) hint() string {
	if c.Hint != "" {
		return c.Hint
	}
	return c.Title
}

// onEditor runs fn on the active tab when the editor has focus and calls
// afterEdit when fn reports a document change.
func (a *App) onEditor(fn func(t *Tab) bool) func() {
	return func() {
		t := a.ActiveTab()
		if t == nil || a.focus != focusEditor {
			return
		}
		t.freeScroll = false
		if fn(t) {
			a.afterEdit(t)
		}
	}
}

// onEditorBuf is onEditor with only the buffer argument.
func (a *App) onEditorBuf(fn func(t *Tab, b *editor.Buffer) bool) func() {
	return a.onEditor(func(t *Tab) bool { return fn(t, t.Buf) })
}

// commandTable returns the built-in command registry. Order is the palette
// order: frequently used commands come first.
func (a *App) commandTable() []appCommand {
	eb := a.onEditorBuf
	cmds := []appCommand{
		{ID: "file.quickOpen", Title: "Find File", Hint: "Find File", Glyph: "\uf002", Color: "blue", Run: a.openFilePalette},
		{ID: "command.palette", Title: "Command Palette", Hint: "Commands", Glyph: "\uf120", Color: "mauve", Run: a.openCommandPalette},
		{ID: "search.workspaceGrep", Title: "Grep Workspace", Hint: "Grep Workspace", Glyph: "\uf002", Color: "blue", Run: a.openGrepPalette},
		{ID: "file.new", Title: "New File", Hint: "New File", Glyph: "\uf15b", Color: "green", Run: func() { a.NewScratch() }},
		{ID: "file.save", Title: "Save File", Hint: "Save", Glyph: "\uf0c7", Color: "green", Run: a.SaveActive},
		{ID: "file.saveAs", Title: "Save As…", Hint: "Save As", Run: a.saveAsPrompt},
		{ID: "file.reloadFromDisk", Title: "Reload File from Disk", Run: func() { a.reloadActiveFromDisk() }},
		{ID: "workspace.openFolder", Title: "Open Folder…", Run: a.openFolderPrompt},
		{ID: "tab.close", Title: "Close Buffer", Hint: "Close Buffer", Glyph: glyphClose, Color: "red", Run: a.closeActiveTab},
		{ID: "tab.next", Title: "Next Tab", Run: func() { a.nextTab(1) }},
		{ID: "tab.prev", Title: "Previous Tab", Run: func() { a.nextTab(-1) }},
		{ID: "tab.pin", Title: "Pin / Unpin Tab", Run: a.togglePinTab},
		{ID: "tab.closeOthers", Title: "Close Other Tabs", Run: a.closeOtherTabs},
		{ID: "tab.closeAll", Title: "Close All Tabs", Run: a.closeAllTabsCmd},
		{ID: "tab.closeAllSaved", Title: "Close All Saved Tabs", Run: a.closeAllSavedTabs},
		{ID: "tab.reopenClosed", Title: "Reopen Closed Tab", Run: a.reopenClosedTab},
		{ID: "tab.moveLeft", Title: "Move Tab Left", Run: func() { a.moveTab(-1) }},
		{ID: "tab.moveRight", Title: "Move Tab Right", Run: func() { a.moveTab(1) }},
		{ID: "tab.openToSide", Title: "Open to the Side", Run: a.openToSide},
		{ID: "split.right", Title: "Split: Split Right", Run: func() { a.splitActive(splitRight) }},
		{ID: "split.down", Title: "Split: Split Down", Run: func() { a.splitActive(splitDown) }},
		{ID: "split.close", Title: "Split: Close Split", Run: func() { a.closeSplit() }},
		{ID: "split.equalize", Title: "Split: Equalize Sizes", Run: a.equalizeSplits},
		{ID: "split.openToSide", Title: "Split: Open to the Side", Run: a.openToSide},
		{ID: "split.openExplorerToSide", Title: "Split: Open Explorer File to the Side", Run: a.openExplorerFileToSide},
		{ID: "split.moveToOtherGroup", Title: "Split: Move to Other Group", Run: a.moveTabToOtherGroup},
		{ID: "focus.nextGroup", Title: "Focus Next Group", Run: func() { a.focusNextGroup(1) }},
		{ID: "focus.prevGroup", Title: "Focus Previous Group", Run: func() { a.focusNextGroup(-1) }},
		{ID: "focus.editorLeft", Title: "Focus Editor Group Left", Run: func() { a.focusGroupDir("left") }},
		{ID: "focus.editorRight", Title: "Focus Editor Group Right", Run: func() { a.focusGroupDir("right") }},
		{ID: "focus.editorUp", Title: "Focus Editor Group Up", Run: func() { a.focusGroupDir("up") }},
		{ID: "focus.editorDown", Title: "Focus Editor Group Down", Run: func() { a.focusGroupDir("down") }},
		{ID: "session.clear", Title: "Session: Clear Saved Tabs", Run: a.clearSession},
		{ID: "sidebar.toggle", Title: "Toggle Explorer", Hint: "Explorer", Glyph: "\ue5ff", Color: "blue", Run: a.toggleSidebar},
		{ID: "sidebar.explorer", Title: "Show Explorer", Hint: "Explorer", Run: a.showExplorer},
		{ID: "sidebar.search", Title: "Search Across Files", Hint: "Search", Glyph: "\uf002", Color: "blue", Run: func() { a.showSidebarView(sidebarSearch) }},
		{ID: "sidebar.searchReplace", Title: "Replace in Files", Run: a.searchReplaceFlow},
		{ID: "sidebar.changes", Title: "Show Source Control", Hint: "Source Control", Glyph: glyphBranch, Color: "green", Run: func() { a.showSidebarView(sidebarChanges) }},
		{ID: "sidebar.run", Title: "Show Run and Debug", Hint: "Run and Debug", Glyph: "\uf04b", Color: "red", Run: func() { a.showSidebarView(sidebarRun) }},
		{ID: "debug.startOrContinue", Title: "Debug: Start Debugging", Hint: "F5", Glyph: "\uf04b", Color: "green", Run: a.debugStartOrContinue},
		{ID: "debug.continue", Title: "Debug: Continue", Hint: "F5", Glyph: "\uf04b", Color: "green", Run: a.debugContinue},
		{ID: "debug.stop", Title: "Debug: Stop", Hint: "Shift+F5", Glyph: "■", Color: "red", Run: a.debugStop},
		{ID: "debug.pause", Title: "Debug: Pause", Run: a.debugPause},
		{ID: "debug.stepOver", Title: "Debug: Step Over", Hint: "F10", Run: func() { a.debugStep("next") }},
		{ID: "debug.stepIn", Title: "Debug: Step Into", Hint: "F11", Run: func() { a.debugStep("stepIn") }},
		{ID: "debug.stepOut", Title: "Debug: Step Out", Hint: "Shift+F11", Run: func() { a.debugStep("stepOut") }},
		{ID: "debug.configure", Title: "Debug: Open Launch Configuration…", Run: a.debugConfigure},
		{ID: "debug.showOutput", Title: "Debug: Show Debug Output", Run: func() { a.openDebugOutput(a.debugSessTargetName()) }},
		{ID: "debug.restart", Title: "Debug: Restart Debugging", Run: a.debugRestart},
		{ID: "sidebar.extensions", Title: "Show Extensions", Hint: "Extensions", Glyph: "\uf12e", Color: "mauve", Run: func() { a.showSidebarView(sidebarExtensions) }},
		{ID: "sidebar.apps", Title: "Show Apps", Hint: "Apps", Glyph: glyphApps, Color: "green", Run: func() { a.showSidebarView(sidebarApps) }},
		{ID: "sidebar.outline", Title: "Outline: Show Outline", Hint: "Outline", Glyph: "\uf03a", Color: "blue", Run: a.showOutlineSidebar},
		{ID: "sidebar.languageTools", Title: "Language Tools: Show Language Tools", Hint: "Language Tools", Glyph: "\uf0ad", Color: "yellow", Run: func() { a.showLanguageTools(langToolsModeLSP) }},
		{ID: "langtools.showLSP", Title: "Language Tools: Language Servers (LSP)", Run: func() { a.showLanguageTools(langToolsModeLSP) }},
		{ID: "langtools.showFormatters", Title: "Language Tools: Formatters", Run: func() { a.showLanguageTools(langToolsModeFormatters) }},
		{ID: "langtools.showDebugAdapters", Title: "Language Tools: Debug Adapters", Run: func() { a.showLanguageTools(langToolsModeDebug) }},
		{ID: "apps.add", Title: "Apps: Add App…", Run: a.openAddAppDialog},
		{ID: "apps.remove", Title: "Apps: Remove App…", Run: a.promptRemoveApp},
		{ID: "file.openWith", Title: "File: Open Current File With…", Run: a.openCurrentFileWithPicker},
		{ID: "sidebar.focus", Title: "Focus Sidebar", Run: a.focusSidebar},
		{ID: "explorer.newFile", Title: "Explorer: New File…", Run: a.explorerNewFile},
		{ID: "explorer.newFolder", Title: "Explorer: New Folder…", Run: a.explorerNewFolder},
		{ID: "explorer.rename", Title: "Explorer: Rename…", Run: a.explorerRename},
		{ID: "explorer.duplicate", Title: "Explorer: Duplicate", Run: a.explorerDuplicate},
		{ID: "explorer.delete", Title: "Explorer: Delete (Move to Trash)…", Run: a.explorerDelete},
		{ID: "explorer.refresh", Title: "Explorer: Refresh", Run: a.explorerRefresh},
		{ID: "explorer.copyPath", Title: "Explorer: Copy Path", Run: a.explorerCopyPath},
		{ID: "explorer.reveal", Title: "Explorer: Reveal in File Manager", Run: a.explorerReveal},
		{ID: "explorer.toggleHidden", Title: "Explorer: Toggle Hidden Files", Run: a.toggleHiddenFiles},
		{ID: "explorer.toggleCompactFolders", Title: "Explorer: Toggle Compact Folders", Run: a.toggleCompactFolders},
		{ID: "explorer.toggleAutoReveal", Title: "Explorer: Toggle Follow Active File", Run: a.toggleAutoReveal},
		{ID: "explorer.toggleGitIgnored", Title: "Explorer: Toggle Hide Git-Ignored Files", Run: a.toggleGitIgnored},
		{ID: "explorer.collapseAll", Title: "Explorer: Collapse All Folders", Run: a.collapseAllFolders},
		{ID: "explorer.toggleUseTrash", Title: "Explorer: Toggle Delete to Trash / Permanently", Run: a.toggleUseTrash},
		{ID: "explorer.favorite", Title: "Workspace: Add/Remove Folder Favorite…", Run: a.toggleFavoriteRootPrompt},
		{ID: "workspace.addFolder", Title: "Workspace: Add Folder to Workspace…", Run: a.addFolderPrompt},
		{ID: "workspace.removeFolder", Title: "Workspace: Remove Folder from Workspace…", Run: a.removeFolderPrompt},
		{ID: "workspace.saveAs", Title: "Workspace: Save Workspace As…", Run: a.saveWorkspaceAsPrompt},
		{ID: "workspace.openWorkspace", Title: "Workspace: Open Workspace from File…", Run: a.openWorkspaceFilePrompt},
		{ID: "git.clone", Title: "Git: Clone Repository…", Run: a.gitClonePrompt},
		{ID: "git.refresh", Title: "Git: Refresh", Run: a.gitRefreshAction},
		{ID: "git.pull", Title: "Git: Pull", Run: a.gitPull},
		{ID: "git.push", Title: "Git: Push", Run: a.gitPush},
		{ID: "git.sync", Title: "Git: Sync (Pull then Push)", Run: a.gitSync},
		{ID: "git.newBranch", Title: "Git: New Branch…", Run: a.newBranchPrompt},
		{ID: "git.commit", Title: "Git: Commit Staged Changes…", Run: a.focusCommitForActiveRoot},
		{ID: "git.discardAll", Title: "Git: Discard All Unstaged Changes", Run: func() { a.discardAllAction(a.activeGitRoot()) }},
		{ID: "git.jjUndo", Title: "Jujutsu: Undo Last Operation", Run: func() { a.jjUndoAction(a.activeGitRoot()) }},
		{ID: "github.openPR", Title: "GitHub: Open Pull Request…", Run: a.githubOpenPRPrompt},
		{ID: "github.openPRDiff", Title: "GitHub: Open Pull Request Diff", Run: a.githubOpenPRDiff},
		{ID: "github.closePR", Title: "GitHub: Close Pull Request Review", Run: a.githubClosePR},
		{ID: "github.copyPermalink", Title: "GitHub: Copy Permalink", Run: a.githubCopyPermalink},
		{ID: "github.openPermalink", Title: "GitHub: Open Permalink in Browser", Run: a.githubOpenPermalink},
		{ID: "git.toggleGutter", Title: "Git: Toggle Git Gutter", Run: func() { a.toggleBoolSetting("gitGutter") }},
		{ID: "git.toggleScrollbarMarks", Title: "Git: Toggle Scrollbar Git Marks", Run: func() { a.toggleBoolSetting("scrollbarGitMarks") }},
		{ID: "diff.open", Title: "Git: Open Changes for Current File", Hint: "Changes", Run: a.openChangesForActiveFile},
		{ID: "diff.openFile", Title: "Diff: Show Original File", Run: a.openFileFromDiff},
		{ID: "diff.currentChanges", Title: "Git: Open Current Changes", Run: a.openCurrentChanges},
		{ID: "diff.toggleInline", Title: "Git: Toggle Inline Diff", Run: a.toggleInlineDiff},
		{ID: "diff.nextChange", Title: "Diff: Next Change", Run: a.diffNextHunk},
		{ID: "diff.prevChange", Title: "Diff: Previous Change", Run: a.diffPrevHunk},
		{ID: "diff.nextFile", Title: "Diff: Next File", Run: a.diffNextFile},
		{ID: "diff.prevFile", Title: "Diff: Previous File", Run: a.diffPrevFile},
		{ID: "diff.toggleLayout", Title: "Diff: Toggle Split/Unified", Run: a.toggleDiffLayout},
		{ID: "diff.showChangesOnly", Title: "Diff: Show Changes Only", Run: func() { a.setDiffContext("changes") }},
		{ID: "diff.showFullFile", Title: "Diff: Show Full File", Run: func() { a.setDiffContext("full") }},
		{ID: "diff.toggleWordWrap", Title: "Diff: Toggle Word Wrap", Run: a.toggleDiffWordWrap},
		{ID: "diff.toggleHighContrast", Title: "Diff: Toggle High Contrast", Run: a.toggleDiffHighContrast},
		{ID: "merge.prevConflict", Title: "Merge: Previous Conflict", Run: a.mergePrevCmd},
		{ID: "merge.nextConflict", Title: "Merge: Next Conflict", Run: a.mergeNextCmd},
		{ID: "merge.acceptCurrent", Title: "Merge: Accept Current", Run: a.mergeAcceptCurrentCmd},
		{ID: "merge.acceptIncoming", Title: "Merge: Accept Incoming", Run: a.mergeAcceptIncomingCmd},
		{ID: "merge.acceptBoth", Title: "Merge: Accept Both Sides", Run: a.mergeAcceptBothCmd},
		{ID: "merge.acceptAllCurrent", Title: "Merge: Accept Current for All Conflicts", Run: a.mergeAcceptAllCurrentCmd},
		{ID: "merge.acceptAllIncoming", Title: "Merge: Accept Incoming for All Conflicts", Run: a.mergeAcceptAllIncomingCmd},
		{ID: "merge.swapOrder", Title: "Merge: Swap Order", Run: a.mergeSwapOrderCmd},
		{ID: "merge.keepNeither", Title: "Merge: Keep Neither", Run: a.mergeKeepNeitherCmd},
		{ID: "merge.markResolved", Title: "Merge: Mark Resolved", Run: a.mergeMarkResolvedCmd},
		{ID: "merge.reset", Title: "Merge: Reset Conflicts", Run: a.mergeResetCmd},
		{ID: "merge.finish", Title: "Merge: Finish and Stage", Run: a.mergeFinishCmd},
		{ID: "merge.complete", Title: "Merge: Complete Merge", Run: a.mergeFinishCmd},
		{ID: "merge.viewText", Title: "Merge: View Text", Run: func() { a.mergeSetViewCmd(mergeViewText) }},
		{ID: "merge.viewTwo", Title: "Merge: View Two Column", Run: func() { a.mergeSetViewCmd(mergeViewTwo) }},
		{ID: "merge.viewThree", Title: "Merge: View Three Column", Run: func() { a.mergeSetViewCmd(mergeViewThree) }},
		{ID: "view.toggleAux", Title: "View: Toggle Secondary Side Bar", Run: a.toggleAuxSidebar},
		{ID: "view.cycleSidebarTitleStyle", Title: "View: Cycle Sidebar Title Style (label / label-icon / icon)", Run: a.cycleSidebarTitleStyle},
		{ID: "view.toggleSyntaxHighlight", Title: "View: Toggle Syntax Highlighting", Run: a.toggleSyntaxHighlight},
		{ID: "editor.changeIndentation", Title: "Change Indentation…", Run: a.openIndentPalette},
		{ID: "editor.changeLanguageMode", Title: "Change Language Mode…", Run: a.openLanguagePicker},
		{ID: "editor.changeLineEnding", Title: "Change Line Ending…", Run: a.openLineEndingPalette},
		{ID: "markdown.togglePreview", Title: "Markdown: Toggle Preview", Hint: "Toggle Markdown Preview", Glyph: "\uf15c", Color: "blue", Run: a.toggleMarkdownPreview},
		{ID: "keymap.resetUser", Title: "Keyboard Shortcuts: Reset All Custom Keybindings…", Run: a.resetUserKeybindingsPrompt},
		{ID: "panel.toggle", Title: "Toggle Bottom Panel", Run: a.togglePanel},
		{ID: "panel.taller", Title: "Panel: Increase Height", Run: func() { a.adjustPanelHeight(2) }},
		{ID: "panel.shorter", Title: "Panel: Decrease Height", Run: func() { a.adjustPanelHeight(-2) }},
		{ID: "panel.dockRight", Title: "Panel: Dock Right", Run: a.dockPanelRight},
		{ID: "panel.dockBottom", Title: "Panel: Dock Bottom", Run: a.dockPanelBottom},
		{ID: "panel.toggleDock", Title: "Panel: Toggle Dock Right / Bottom", Run: a.togglePanelDock},
		{ID: "panel.moveTabLeft", Title: "Panel: Move Tab Left", Run: func() { a.movePanelTab(-1) }},
		{ID: "panel.moveTabRight", Title: "Panel: Move Tab Right", Run: func() { a.movePanelTab(1) }},
		{ID: "panel.focus", Title: "Panel: Focus Bottom Panel", Run: a.focusPanel},
		{ID: "terminal.toggle", Title: "Terminal: Toggle Panel", Hint: "Terminal", Glyph: "\uf120", Color: "green", Run: a.toggleTerminal},
		{ID: "terminal.fullscreen", Title: "Terminal: Toggle Fullscreen", Run: a.toggleTerminalFullscreen},
		{ID: "terminal.new", Title: "Terminal: New Terminal", Hint: "New Terminal", Glyph: "\uf120", Color: "green", Run: func() { a.newTerminalTab(true) }},
		{ID: "terminal.newInEditor", Title: "Terminal: New Terminal in Editor", Run: func() { a.newEditorTerminalTab(nil) }},
		{ID: "terminal.close", Title: "Terminal: Kill Active Terminal", Run: a.closeTerminalCommand},
		{ID: "terminal.closeAll", Title: "Terminal: Close All", Run: a.closeAllTerminals},
		{ID: "terminal.rename", Title: "Terminal: Rename Terminal…", Run: a.renameTerminalPrompt},
		{ID: "terminal.sendNextKey", Title: "Terminal: Send Next Key to Terminal", Run: a.armTerminalForward},
		{ID: "terminal.toggleShortcutForwarding", Title: "Terminal: Toggle Shortcut Forwarding", Run: a.toggleTerminalShortcutForwarding},
		{ID: "terminal.moveToPanel", Title: "Terminal: Move to Terminal Panel", Run: a.moveTerminalToPanel},
		{ID: "terminal.moveToEditor", Title: "Terminal: Move to Editor", Run: a.moveTerminalToEditor},
		{ID: "terminal.openInExplorer", Title: "Explorer: Open in Terminal", Run: a.openExplorerInTerminal},
		{ID: "menubar.toggle", Title: "Toggle Menu Bar", Run: a.toggleMenuBar},
		{ID: "menu.file", Title: "File Menu", Run: func() { a.openMenu("menu.file") }},
		{ID: "menu.edit", Title: "Edit Menu", Run: func() { a.openMenu("menu.edit") }},
		{ID: "menu.selection", Title: "Selection Menu", Run: func() { a.openMenu("menu.selection") }},
		{ID: "menu.view", Title: "View Menu", Run: func() { a.openMenu("menu.view") }},
		{ID: "menu.go", Title: "Go Menu", Run: func() { a.openMenu("menu.go") }},
		{ID: "menu.run", Title: "Run Menu", Run: func() { a.openMenu("menu.run") }},
		{ID: "menu.terminal", Title: "Terminal Menu", Run: func() { a.openMenu("menu.terminal") }},
		{ID: "menu.options", Title: "Options Menu", Run: func() { a.openMenu("menu.options") }},
		{ID: "menu.help", Title: "Help Menu", Run: func() { a.openMenu("menu.help") }},
		{ID: "panel.problems", Title: "Panel: Show Problems", Run: func() { a.showPanelTab(panelProblems) }},
		{ID: "panel.output", Title: "Panel: Show Output", Run: func() { a.showPanelTab(panelOutput) }},
		{ID: "panel.terminal", Title: "Panel: Show Terminal", Run: func() { a.showPanelTab(panelTerminal) }},
		{ID: "panel.references", Title: "Panel: Show References", Run: func() { a.showPanelTab(panelReferences) }},
		{ID: "panel.clearOutput", Title: "Output: Clear Channel", Run: func() {
			a.showPanelTab(panelOutput)
			a.clearActiveOutputChannel()
		}},
		{ID: "panel.focus", Title: "Panel: Focus Bottom Panel", Run: a.focusPanel},
		{ID: "settings.openUI", Title: "Open Settings", Run: a.openSettingsPalette},
		{ID: "settings.openJSON", Title: "Preferences: Open Settings (JSON)", Run: a.openSettingsJSON},
		{ID: "settings.openWorkspaceJSON", Title: "Preferences: Open Workspace Settings (JSON)", Run: a.openWorkspaceSettingsJSON},
		{ID: "settings.reload", Title: "Preferences: Reload Settings", Run: a.reloadSettings},
		{ID: "keymap.openJSON", Title: "Preferences: Open Keyboard Shortcuts (JSON)", Run: a.openKeybindingsJSON},
		{ID: "view.keybindings", Title: "Open Keyboard Shortcuts", Hint: "Keymaps", Glyph: "\uf11c", Color: "yellow", Run: a.openKeymapPalette},
		{ID: "view.outline", Title: "Outline: Show Symbols", Run: a.showOutlineSidebar},
		{ID: "outline.gotoSymbol", Title: "Go to Symbol in Editor…", Hint: "Go to Symbol", Glyph: "\uf03a", Color: "blue", Run: a.openOutlinePalette},
		{ID: "lsp.restartServer", Title: "LSP: Restart Server…", Glyph: "\uf021", Color: "yellow", Run: a.openLSPRestartPalette},
		{ID: "lsp.showServerLog", Title: "LSP: Show Server Log", Glyph: "\uf121", Color: "blue", Run: a.openLSPOutput},
		{ID: "help.shortcuts", Title: "Keyboard Shortcuts Reference", Run: a.openKeymapPalette},
		{ID: "view.scrollLineUp", Title: "Scroll Line Up", Run: func() { a.scrollActive(-1, false) }},
		{ID: "view.scrollLineDown", Title: "Scroll Line Down", Run: func() { a.scrollActive(1, false) }},
		{ID: "view.scrollUp", Title: "Scroll Up", Run: func() { a.scrollActive(-1, true) }},
		{ID: "view.scrollDown", Title: "Scroll Down", Run: func() { a.scrollActive(1, true) }},
		{ID: "editor.quit", Title: "Quit", Hint: "Quit", Glyph: "\uf011", Color: "red", Run: a.requestQuit},

		// Editing.
		{ID: "editor.undo", Title: "Undo", Hint: "Undo", Glyph: "\uf2ea", Color: "yellow", Run: a.undoCommand},
		{ID: "editor.redo", Title: "Redo", Hint: "Redo", Glyph: "\uf2f9", Color: "yellow", Run: a.redoCommand},
		{ID: "editor.selectAll", Title: "Select All", Run: a.selectAllActive},
		{ID: "editor.copy", Title: "Copy", Run: a.copySelection},
		{ID: "editor.cut", Title: "Cut", Run: a.cutSelection},
		{ID: "editor.paste", Title: "Paste", Run: a.pasteClipboard},
		{ID: "editor.goToLine", Title: "Go to Line…", Run: a.openGotoLine},
		{ID: "editor.goToFileStart", Title: "Go to Start of File", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.MoveToFileStart(false); return false })},
		{ID: "editor.goToFileEnd", Title: "Go to End of File", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.MoveToFileEnd(false); return false })},
		{ID: "editor.selectToFileStart", Title: "Select to Start of File", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.MoveToFileStart(true); return false })},
		{ID: "editor.selectToFileEnd", Title: "Select to End of File", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.MoveToFileEnd(true); return false })},
		{ID: "editor.goToLineStart", Title: "Go to Line Start", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.MoveToLineStart(false); return false })},
		{ID: "editor.goToLineEnd", Title: "Go to Line End", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.MoveToLineEnd(false); return false })},
		{ID: "editor.selectToLineStart", Title: "Select to Line Start", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.SelectToLineStart(); return false })},
		{ID: "editor.selectToLineEnd", Title: "Select to Line End", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.SelectToLineEnd(); return false })},
		{ID: "editor.moveWordLeft", Title: "Move Word Left", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.MoveWordLeft(false); return false })},
		{ID: "editor.moveWordRight", Title: "Move Word Right", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.MoveWordRight(false); return false })},
		{ID: "editor.selectWordLeft", Title: "Select Word Left", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.MoveWordLeft(true); return false })},
		{ID: "editor.selectWordRight", Title: "Select Word Right", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.MoveWordRight(true); return false })},
		{ID: "editor.deleteWordLeft", Title: "Delete Word Left", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.DeleteWordLeft() })},
		{ID: "editor.deleteWordRight", Title: "Delete Word Right", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.DeleteWordRight() })},
		{ID: "editor.selectCharLeft", Title: "Select Character Left", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.SelectCharLeft(); return false })},
		{ID: "editor.selectCharRight", Title: "Select Character Right", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.SelectCharRight(); return false })},
		{ID: "editor.toggleComment", Title: "Toggle Line Comment", Hint: "Toggle Comment", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.ToggleComment(t.Lang) })},
		{ID: "editor.insertLineBelow", Title: "Insert Line Below", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.InsertLineBelow() })},
		{ID: "editor.insertLineAbove", Title: "Insert Line Above", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.InsertLineAbove() })},
		{ID: "editor.moveLineUp", Title: "Move Line Up", Hint: "Move Line Up", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.MoveLineUp() })},
		{ID: "editor.moveLineDown", Title: "Move Line Down", Hint: "Move Line Down", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.MoveLineDown() })},
		{ID: "editor.deleteLine", Title: "Delete Line", Hint: "Delete Line", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.DeleteLine() })},
		{ID: "editor.duplicateLine", Title: "Duplicate Line", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.DuplicateLine() })},
		{ID: "editor.joinLines", Title: "Join Lines", Hint: "Join Lines", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.JoinLines() })},
		{ID: "editor.sortLinesAsc", Title: "Sort Lines Ascending", Hint: "Sort Asc", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.SortLinesAscending() })},
		{ID: "editor.sortLinesDesc", Title: "Sort Lines Descending", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.SortLinesDescending() })},
		{ID: "editor.reverseLines", Title: "Reverse Lines", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.ReverseLines() })},
		{ID: "editor.uniqueLines", Title: "Unique Lines", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.UniqueLines() })},
		{ID: "editor.trimTrailingWhitespace", Title: "Trim Trailing Whitespace", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.TrimTrailingWhitespace() > 0 })},
		{ID: "editor.toUpperCase", Title: "Transform to Uppercase", Hint: "Uppercase", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.TransformUppercase() > 0 })},
		{ID: "editor.toLowerCase", Title: "Transform to Lowercase", Hint: "Lowercase", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.TransformLowercase() > 0 })},
		{ID: "editor.toTitleCase", Title: "Transform to Titlecase", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.TransformTitlecase() > 0 })},
		{ID: "editor.splitSelectionToLines", Title: "Split Selection into Lines", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.SplitSelectionToLines() })},
		{ID: "editor.goToMatchingBracket", Title: "Go to Matching Bracket", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.JumpToMatchingBracket(); return false })},

		// Multi-cursor.
		{ID: "multicursor.selectNext", Title: "Add Next Occurrence", Hint: "Next Occurrence", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.SelectNextOccurrence(); return false })},
		{ID: "multicursor.selectAll", Title: "Select All Occurrences", Hint: "All Occurrences", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.SelectAllOccurrences(); return false })},
		{ID: "multicursor.undoCursor", Title: "Undo Cursor", Hint: "Undo Cursor", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.UndoCursor(); return false })},
		{ID: "multicursor.addCursorAbove", Title: "Add Cursor Above", Hint: "Add Cursor Above", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.AddCursorAbove(); return false })},
		{ID: "multicursor.addCursorBelow", Title: "Add Cursor Below", Hint: "Add Cursor Below", Run: eb(func(t *Tab, b *editor.Buffer) bool { b.AddCursorBelow(); return false })},

		// Folding.
		{ID: "fold.toggle", Title: "Toggle Fold", Hint: "Toggle Fold", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.ToggleFold(b.Cursor.Line) })},
		{ID: "fold.collapseAll", Title: "Fold All", Hint: "Fold All", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.CollapseAllFolds() > 0 })},
		{ID: "fold.expandAll", Title: "Unfold All", Hint: "Unfold All", Run: eb(func(t *Tab, b *editor.Buffer) bool { return b.ExpandAllFolds() })},

		// Search.
		{ID: "search.find", Title: "Find", Run: func() { a.openFindBar(false) }},
		{ID: "search.replace", Title: "Find and Replace", Run: func() { a.openFindBar(true) }},
		{ID: "search.findNext", Title: "Find Next", Run: a.findNext},
		{ID: "search.findPrev", Title: "Find Previous", Run: a.findPrev},
		{ID: "search.clear", Title: "Search: Clear Results", Run: a.clearSidebarSearch},
		{ID: "search.collapseAll", Title: "Search: Collapse All", Run: func() { a.toggleSearchCollapseAll(false) }},
		{ID: "search.expandAll", Title: "Search: Expand All", Run: func() { a.toggleSearchCollapseAll(true) }},
		{ID: "search.help", Title: "Search: Show Search Help", Run: a.searchHelp},
		{ID: "search.configureDebounce", Title: "Search: Set Debounce Delay (ms)…", Run: a.promptSearchDebounce},

		// LSP.
		{ID: "editor.autocomplete", Title: "Trigger Suggest", Run: a.triggerCompletion},
		{ID: "editor.hover", Title: "Show Hover", Hint: "Hover Docs", Run: a.requestHover},
		{ID: "editor.goToDefinition", Title: "Go to Definition", Hint: "Definition", Run: a.gotoDefinition},
		{ID: "editor.goToImplementation", Title: "Go to Implementation", Hint: "Implementation", Run: a.goToImplementation},
		{ID: "editor.goToTypeDefinition", Title: "Go to Type Definition", Hint: "Type Definition", Run: a.goToTypeDefinition},
		{ID: "editor.findReferences", Title: "Find All References", Hint: "References", Run: a.requestReferences},
		{ID: "editor.rename", Title: "Rename Symbol…", Hint: "Rename", Run: a.renameSymbol},
		{ID: "editor.codeActions", Title: "Show Code Actions…", Hint: "Code Actions", Run: a.showCodeActions},
		{ID: "editor.organizeImports", Title: "Organize Imports", Run: a.organizeImports},
		{ID: "editor.fixAll", Title: "Fix All", Run: a.fixAllActions},
		{ID: "editor.formatDocument", Title: "Format Document", Hint: "Format", Run: a.formatDocument},
		{ID: "editor.formatSelection", Title: "Format Selection", Run: a.formatSelection},
		{ID: "editor.formatExternal", Title: "Format Document With External Formatter", Run: a.formatExternal},
	}
	// Dynamic per-application commands ("App: <command-text>", id
	// apps.run:<name>) follow the built-in table.
	cmds = append(cmds, a.appCommands()...)
	return cmds
}

// findCommand returns the command with id.
func (a *App) findCommand(id string) (appCommand, bool) {
	for _, c := range a.commandTable() {
		if c.ID == id {
			return c, true
		}
	}
	return appCommand{}, false
}

// runCommand executes a command id from the keymap or palette.
func (a *App) runCommand(id string) {
	if ok, _ := a.executeCommandByID(id); ok {
		return
	}
	if c, ok := a.findCommand(id); ok {
		a.recordCommandUse(id)
		if c.Run != nil {
			c.Run()
		}
		return
	}
	a.toast("Command not available in this build: "+id, toastWarn)
}
