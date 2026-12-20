package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/one-editor-new/one-editor-new/internal/theme"
)

// uiState is persisted in <config>/state.json. It stores small cross-session
// UI preferences that are not settings, starting with the command palette's
// most-recently-used command ids.
type uiState struct {
	CommandHistory []string `json:"commandHistory,omitempty"`
}

const maxCommandHistory = 8

func (a *App) statePath() string {
	return filepath.Join(theme.Dir(), "state.json")
}

// loadState reads state.json into memory. Missing or corrupt files are ignored
// (the editor starts with empty history).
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
}

// saveState writes state.json atomically, creating the config directory.
func (a *App) saveState() {
	st := uiState{CommandHistory: append([]string(nil), a.cmdHistory...)}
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
		{Label: "Source Control", Detail: "Ctrl+Shift+G — branch and changed files", Icon: glyphBranch, IconColor: "green", Run: func() { a.showSidebarView(sidebarChanges) }},
		{Label: "Extensions", Detail: "Ctrl+Shift+X — enable/disable plugins", Icon: "\uf12e", IconColor: "mauve", Run: func() { a.showSidebarView(sidebarExtensions) }},
		{Label: "Explorer File Actions", Detail: "a new file, A new folder, F2 rename, d duplicate, Delete trash", Icon: "\ue5ff", IconColor: "blue", Run: func() {
			a.toast("In Explorer: a new file · A new folder · F2 rename · d duplicate · Delete trash · right-click for all actions", toastInfo)
		}},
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
