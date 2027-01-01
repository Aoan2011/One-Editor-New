package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"

	"github.com/one-editor-new/one-editor-new/internal/theme"
)

// explorerPrefs stores Explorer display toggles in state.json.
type explorerPrefs struct {
	ShowHidden     *bool `json:"showHidden,omitempty"`
	CompactFolders *bool `json:"compactFolders,omitempty"`
	AutoReveal     *bool `json:"autoReveal,omitempty"`
	HideGitIgnored *bool `json:"hideGitIgnored,omitempty"`
	UseTrash       *bool `json:"useTrash,omitempty"`
}

// uiState is persisted in <config>/state.json. It stores small cross-session
// UI preferences that are not settings: command palette MRU history, recent
// files, sidebar view, Explorer display toggles, per-workspace expanded
// folders and favorite workspace folders.
type uiState struct {
	CommandHistory    []string            `json:"commandHistory,omitempty"`
	RecentFiles       []string            `json:"recentFiles,omitempty"`
	SidebarView       string              `json:"sidebarView,omitempty"`
	SidebarTitleStyle string              `json:"sidebarTitleStyle,omitempty"`
	SidebarVisible    *bool               `json:"sidebarVisible,omitempty"`
	Explorer          *explorerPrefs      `json:"explorer,omitempty"`
	Expanded          map[string][]string `json:"expanded,omitempty"`
	Favorites         []string            `json:"favoriteFolders,omitempty"`
	SearchDebounceMs  int                 `json:"searchDebounceMs,omitempty"`
	// MarkdownView remembers the last Markdown preview/source choice ("preview"
	// or "source") when markdown.rememberViewState is on.
	MarkdownView string `json:"markdownView,omitempty"`
	// Panel layout state (T5-09): persisted tab order, active tab, dock side,
	// visibility (restored only with panel.restoreVisibility) and sizes.
	PanelOrder    []string `json:"panelOrder,omitempty"`
	PanelVisible  *bool    `json:"panelVisible,omitempty"`
	PanelPosition string   `json:"panelPosition,omitempty"`
	PanelTab      string   `json:"panelTab,omitempty"`
	PanelHeight   int      `json:"panelHeight,omitempty"`
	PanelWidth    int      `json:"panelWidth,omitempty"`
}

const (
	maxCommandHistory = 8
	maxRecentFiles    = 12
)

func (a *App) statePath() string {
	return filepath.Join(theme.Dir(), "state.json")
}

// loadState reads state.json into memory. Missing or corrupt files are ignored
// (the editor starts with defaults).
func (a *App) loadState() {
	data, err := os.ReadFile(a.statePath())
	if err != nil {
		return
	}
	var st uiState
	if err := json.Unmarshal(data, &st); err != nil {
		return
	}
	seen := map[string]bool{}
	for _, id := range st.CommandHistory {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		a.cmdHistory = append(a.cmdHistory, id)
		if len(a.cmdHistory) >= maxCommandHistory {
			break
		}
	}
	seenFile := map[string]bool{}
	for _, p := range st.RecentFiles {
		if p == "" || seenFile[p] {
			continue
		}
		seenFile[p] = true
		a.recentFiles = append(a.recentFiles, p)
		if len(a.recentFiles) >= maxRecentFiles {
			break
		}
	}
	switch st.SidebarView {
	case sidebarExplorer, sidebarSearch, sidebarChanges, sidebarRun, sidebarExtensions, sidebarApps, sidebarOutline, sidebarLanguageTools:
		a.sidebarView = st.SidebarView
	}
	switch st.SidebarTitleStyle {
	case "label", "label-icon", "icon":
		a.sidebarTitleStyle = st.SidebarTitleStyle
	}
	if st.SidebarVisible != nil {
		a.sidebarVisible = *st.SidebarVisible
	}
	if st.Explorer != nil {
		if st.Explorer.ShowHidden != nil {
			a.showHidden = *st.Explorer.ShowHidden
		}
		if st.Explorer.CompactFolders != nil {
			a.compactFolders = *st.Explorer.CompactFolders
		}
		if st.Explorer.AutoReveal != nil {
			a.autoReveal = *st.Explorer.AutoReveal
		}
		if st.Explorer.HideGitIgnored != nil {
			a.hideGitIgnored = *st.Explorer.HideGitIgnored
		}
		if st.Explorer.UseTrash != nil {
			a.useTrash = *st.Explorer.UseTrash
		}
	}
	seenFav := map[string]bool{}
	for _, f := range st.Favorites {
		if f == "" || seenFav[f] {
			continue
		}
		seenFav[f] = true
		a.favoriteFolders = append(a.favoriteFolders, f)
	}
	a.savedExpanded = st.Expanded
	if st.SearchDebounceMs > 0 {
		a.searchDebounceMs = st.SearchDebounceMs
	}
	switch st.MarkdownView {
	case "preview", "source":
		a.mdViewMode = st.MarkdownView
	default:
		a.mdViewMode = "source"
	}
	// Panel layout: dock side, tab order and sizes are restored regardless of
	// restoreVisibility; visibility (and starting a shell for a restored
	// Terminal tab) only when panel.restoreVisibility is enabled.
	if st.PanelPosition == "right" || st.PanelPosition == "bottom" {
		a.panelDock = st.PanelPosition
	}
	seenPanel := map[string]bool{}
	for _, id := range st.PanelOrder {
		if id == "" || seenPanel[id] {
			continue
		}
		seenPanel[id] = true
		a.panelOrder = append(a.panelOrder, id)
	}
	if st.PanelHeight > 0 {
		a.panelHeight = st.PanelHeight
	}
	if st.PanelWidth > 0 {
		a.panelWidth = st.PanelWidth
	}
	if a.cfg.Panel.RestoreVisibility && st.PanelVisible != nil && *st.PanelVisible {
		a.panelVisible = true
		tab := st.PanelTab
		if tab == "" {
			tab = panelIDProblems
		}
		a.restorePanelTab = tab
	}
	a.applySavedExpanded()
}

// applySavedExpanded restores expanded-folder state for the current workspace
// from the in-memory copy of state.json.
func (a *App) applySavedExpanded() {
	if len(a.savedExpanded) == 0 {
		return
	}
	keys, ok := a.savedExpanded[a.workspaceSessionKey()]
	if !ok {
		return
	}
	if a.expanded == nil {
		a.expanded = map[string]bool{}
	}
	// Keep the primary root expanded; everything else mirrors the saved keys.
	a.expanded[""] = true
	for _, k := range keys {
		a.expanded[k] = true
	}
}

// collectExpanded returns the expanded-map keys of the current workspace.
func (a *App) collectExpanded() []string {
	keys := make([]string, 0, len(a.expanded))
	for k, v := range a.expanded {
		if v {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// saveState writes state.json atomically, creating the config directory.
func (a *App) saveState() {
	st := uiState{
		CommandHistory:    append([]string(nil), a.cmdHistory...),
		RecentFiles:       append([]string(nil), a.recentFiles...),
		SidebarView:       a.sidebarView,
		SidebarTitleStyle: a.sidebarTitleStyle,
		Favorites:         append([]string(nil), a.favoriteFolders...),
		SearchDebounceMs:  a.searchDebounceMs,
		MarkdownView:      a.mdViewMode,
		PanelOrder:        a.panelOrderForSave(),
		PanelPosition:     a.panelDock,
		PanelTab:          a.panelTabID(),
		PanelHeight:       a.panelHeight,
		PanelWidth:        a.panelWidth,
	}
	visible := a.sidebarVisible
	st.SidebarVisible = &visible
	panelVisible := a.panelVisible
	st.PanelVisible = &panelVisible
	hidden, compact, reveal, hideIgnored, useTrash := a.showHidden, a.compactFolders, a.autoReveal, a.hideGitIgnored, a.useTrash
	st.Explorer = &explorerPrefs{ShowHidden: &hidden, CompactFolders: &compact, AutoReveal: &reveal, HideGitIgnored: &hideIgnored, UseTrash: &useTrash}
	// Merge the current workspace's expanded folders into the saved map.
	merged := map[string][]string{}
	for k, v := range a.savedExpanded {
		merged[k] = v
	}
	if key := a.workspaceSessionKey(); key != "" {
		if keys := a.collectExpanded(); len(keys) > 0 {
			merged[key] = keys
		}
	}
	st.Expanded = merged
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	data = append(data, '\n')
	dir := filepath.Dir(a.statePath())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".oen-state-*")
	if err != nil {
		return
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return
	}
	if err := os.Rename(name, a.statePath()); err != nil {
		os.Remove(name)
	}
}

// recordCommandUse moves id to the front of the command palette history and
// persists it. Unknown ids are ignored.
func (a *App) recordCommandUse(id string) {
	if _, ok := a.findCommand(id); !ok {
		return
	}
	next := make([]string, 0, len(a.cmdHistory)+1)
	next = append(next, id)
	for _, old := range a.cmdHistory {
		if old != id {
			next = append(next, old)
		}
		if len(next) >= maxCommandHistory {
			break
		}
	}
	a.cmdHistory = next
	a.saveState()
}

// recordRecentFile moves path to the front of the recent-files list shown by
// Find File and persists it.
func (a *App) recordRecentFile(path string) {
	if path == "" {
		return
	}
	abs, err := filepath.Abs(path)
	if err == nil {
		path = abs
	}
	next := make([]string, 0, len(a.recentFiles)+1)
	next = append(next, path)
	for _, old := range a.recentFiles {
		if old != path {
			next = append(next, old)
		}
		if len(next) >= maxRecentFiles {
			break
		}
	}
	a.recentFiles = next
	a.saveState()
}

// toggleFavoriteFolder adds or removes root from the favorite folders list.
func (a *App) toggleFavoriteFolder(root string) bool {
	if root == "" {
		return false
	}
	for i, f := range a.favoriteFolders {
		if samePath(f, root) {
			a.favoriteFolders = append(a.favoriteFolders[:i], a.favoriteFolders[i+1:]...)
			a.saveState()
			return false
		}
	}
	a.favoriteFolders = append(a.favoriteFolders, root)
	a.saveState()
	return true
}

// isFavoriteFolder reports whether root is favorited.
func (a *App) isFavoriteFolder(root string) bool {
	for _, f := range a.favoriteFolders {
		if samePath(f, root) {
			return true
		}
	}
	return false
}

// openHelpPalette shows quick-open help topics. It is opened by typing "?" in
// the quick-open or command palette (query is the text typed after "?").
func (a *App) openHelpPalette(query string) {
	topics := []PaletteItem{
		{Label: "Keyboard Shortcuts", Detail: "Ctrl+K Ctrl+S", Icon: "\uf11c", IconColor: "yellow", Run: func() { a.runCommand("view.keybindings") }},
		{Label: "Command Palette", Detail: "Ctrl+Shift+P / F1", Icon: "\uf120", IconColor: "mauve", Run: a.openCommandPalette},
		{Label: "Quick Open (Find File)", Detail: "Ctrl+P — type ? for these help topics", Icon: "\uf002", IconColor: "blue", Run: a.openFilePalette},
		{Label: "Live Workspace Search", Detail: "Ctrl+Shift+F / Ctrl+K /", Icon: "\uf002", IconColor: "blue", Run: a.openGrepPalette},
		{Label: "Go to Line", Detail: "Ctrl+G — accepts :line", Icon: "\uf3c5", IconColor: "green", Run: a.openGotoLine},
		{Label: "Go to Definition", Detail: "F12", Icon: "\uf05a", IconColor: "blue", Run: a.gotoDefinition},
		{Label: "Multi-cursor Editing", Detail: "Ctrl+D, Ctrl+K L, Alt+Click, Alt+Shift+Up/Down, Alt+Shift+I", Icon: "\uf0c5", IconColor: "green", Run: func() {
			a.toast("Ctrl+D adds next occurrence · Ctrl+K L selects all · Alt+Click adds a cursor · Esc collapses cursors", toastInfo)
		}},
		{Label: "Find and Replace in Buffer", Detail: "Ctrl+F / Ctrl+R — Alt+C case, Alt+R regex, F3 next", Icon: "\uf002", IconColor: "yellow", Run: func() { a.openFindBar(true) }},
		{Label: "Search Sidebar", Detail: "Ctrl+Shift+F — type to search the workspace", Icon: "\ue5ff", IconColor: "blue", Run: func() { a.showSidebarView(sidebarSearch) }},
		{Label: "Search in Files", Detail: "Alt+C case, Alt+R regex, Alt+W word, Ctrl+H replace", Icon: "\uf002", IconColor: "yellow", Run: a.searchHelp},
		{Label: "Source Control", Detail: "Ctrl+Shift+G — branch and changed files", Icon: glyphBranch, IconColor: "green", Run: func() { a.showSidebarView(sidebarChanges) }},
		{Label: "Extensions", Detail: "Ctrl+Shift+X — enable/disable plugins", Icon: "\uf12e", IconColor: "mauve", Run: func() { a.showSidebarView(sidebarExtensions) }},
		{Label: "Explorer File Actions", Detail: "a new file, A new folder, F2 rename, d duplicate, Delete trash", Icon: "\ue5ff", IconColor: "blue", Run: func() {
			a.toast("In Explorer: a new file · A new folder · F2 rename · d duplicate · Delete trash · / filter · right-click for all actions", toastInfo)
		}},
		{Label: "Explorer Filter", Detail: "/ filters the tree; Esc clears; hidden/compact toggles", Icon: "\uf0b0", IconColor: "blue", Run: func() {
			a.toast("Explorer: / filter tree · Esc clear · right-click Show Hidden Files / Compact Folders", toastInfo)
		}},
		{Label: "Multi-root Workspaces", Detail: "Add/Remove Folder, Save Workspace As (.oen)", Icon: "\uf07b", IconColor: "green", Run: a.addFolderPrompt},
		{Label: "Clone Repository", Detail: "Git: Clone — git clone into a folder", Icon: "\uf09b", IconColor: "green", Run: a.gitClonePrompt},
		{Label: "Recent Files", Detail: "Ctrl+P with an empty query lists recent files first", Icon: "\uf1da", IconColor: "blue", Run: a.openFilePalette},
		{Label: "Settings", Detail: "Ctrl+, — schema-driven settings editor", Icon: "\uf013", IconColor: "yellow", Run: a.openSettingsPalette},
		{Label: "Menu Bar", Detail: "Alt+Shift+M toggles File/Edit/… menus", Icon: "\uf0c9", IconColor: "blue", Run: a.toggleMenuBar},
		{Label: "Tab Bar Styles", Detail: "extended (3 rows) / hidden / auto-hide", Icon: "\uf0c9", IconColor: "green", Run: func() {
			a.toast("Settings → Appearance: Tab Bar Style (extended, hidden, auto-hide); More ⋮ menu has Split Right/Down, Close Split", toastInfo)
		}},
	}
	p := newPalette("Help Topics", "help", topics)
	if query != "" {
		p.Query = []rune(query)
		p.Filter()
	}
	a.setPalette(p)
}
