package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/theme"
)

// openGotoLine asks for a 1-based line (accepting an optional leading colon)
// and clamps to the document (Ctrl+G).
func (a *App) openGotoLine() {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	a.openInput("Go to Line (:line)", "", func(input string) {
		s := strings.TrimSpace(input)
		s = strings.TrimPrefix(s, ":")
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			a.toast("Invalid line number: "+input, toastWarn)
			return
		}
		line, ok := t.Buf.GoToLine(n)
		t.freeScroll = false
		if !ok {
			a.toast("Line "+itoa(n)+" is out of range — jumped to line "+itoa(line+1), toastWarn)
		}
	})
}

// togglePanel shows or hides the bottom/right panel and persists visibility.
func (a *App) togglePanel() {
	a.panelVisible = !a.panelVisible
	if a.panelVisible {
		if idx := a.panelIndexForKind(panelProblems); idx >= 0 {
			a.panelTab = idx
		}
	}
	a.saveState()
}

// focusPanel shows the bottom panel and gives it keyboard focus.
func (a *App) focusPanel() {
	a.panelVisible = true
	a.focus = focusPanel
	a.comp = nil
	a.hover = nil
}

// openSettingsPaletteFiltered opens the settings palette filtered by prefix
// (used by the Options menu categories: Editor, Appearance, Files, Keymap,
// General).
func (a *App) openSettingsPaletteFiltered(prefix string) {
	a.openSettingsPalette()
	if a.palette == nil {
		return
	}
	a.palette.Query = []rune(prefix)
	a.palette.Sel = 0
	a.palette.Scroll = 0
	a.palette.Filter()
}

// toggleMenuBar shows or hides the top menu strip.
func (a *App) toggleMenuBar() {
	a.menuVisible = !a.menuVisible
	a.cfg.ShowMenuBar = &a.menuVisible
	a.saveSettings()
}

// saveSettings persists the user settings and reports failures.
func (a *App) saveSettings() {
	if err := config.Save(a.cfg); err != nil {
		a.toast("Cannot save settings: "+err.Error(), toastError)
	}
}

// toggleBool flips an optional boolean setting whose default is def.
func toggleBool(p **bool, def bool) bool {
	cur := def
	if *p != nil {
		cur = **p
	}
	nv := !cur
	*p = &nv
	return nv
}

// applyAutoFlags copies auto-editing settings onto every open buffer.
func (a *App) applyAutoFlags() {
	for _, t := range a.tabs {
		t.Buf.AutoIndent = a.cfg.AutoIndentOn()
		t.Buf.AutoDedent = a.cfg.AutoDedentOn()
		t.Buf.AutoClose = a.cfg.AutoCloseOn()
	}
}

// settingSectionLabel maps a schema section to its palette prefix.
func settingSectionLabel(section string) string {
	switch section {
	case "editor":
		return "Editor"
	case "appearance":
		return "Appearance"
	case "files":
		return "Files"
	case "keymap":
		return "Keymap"
	default:
		return "General"
	}
}

// settingPaletteLabel returns the palette label for a schema entry.
func settingPaletteLabel(e config.SchemaEntry) string {
	if e.Key == "keymapPreset" {
		return "Keymap: Preset"
	}
	return settingSectionLabel(e.Section) + ": " + e.Title
}

// openSettingsPalette shows the schema-driven settings editor: every entry in
// config.Schema() with its current value. Booleans toggle, enums cycle, and
// numbers/strings prompt for a value; every change is written to
// settings.json immediately.
func (a *App) openSettingsPalette() {
	items := make([]PaletteItem, 0, len(config.Schema())+3)
	for _, e := range config.Schema() {
		key := e.Key
		val, _ := config.GetSetting(a.cfg, key)
		icon, color := "\uf013", "blue"
		switch e.Kind {
		case config.KindEnum:
			icon, color = "\uf0dc", "mauve"
		case config.KindInt:
			icon, color = "\uf3a5", "green"
		case config.KindString:
			icon, color = "\uf031", "yellow"
		}
		items = append(items, PaletteItem{
			Label:     settingPaletteLabel(e),
			Detail:    val,
			Icon:      icon,
			IconColor: color,
			Run:       func() { a.cycleSetting(key) },
		})
	}
	items = append(items,
		PaletteItem{Label: "Open Settings (JSON)", Detail: "settings.json", Icon: "\uf15c", IconColor: "yellow", Run: a.openSettingsJSON},
		PaletteItem{Label: "Open Workspace Settings (JSON)", Detail: ".oen/settings.json", Icon: "\uf15c", IconColor: "yellow", Run: a.openWorkspaceSettingsJSON},
		PaletteItem{Label: "Reload Settings", Detail: "from disk", Icon: "\uf021", IconColor: "blue", Run: a.reloadSettings},
	)
	a.openPalette("Settings", "settings", items)
}

// cycleSetting edits one schema setting: booleans toggle, enums cycle, ints
// and strings prompt for a value. Changes apply immediately and are saved.
func (a *App) cycleSetting(key string) {
	sc, ok := config.FindSchema(key)
	if !ok {
		return
	}
	defer a.invalidateDiffViews()
	cur, _ := config.GetSetting(a.cfg, key)
	switch sc.Kind {
	case config.KindBool:
		nv := cur != "On"
		switch key {
		case "useTabs":
			a.cfg.UseTabs = nv
		case "showExplorer":
			a.cfg.ShowExplorer = nv
			a.sidebarVisible = nv
		case "wordWrap":
			a.cfg.WordWrap = nv
		case "autoIndent":
			a.cfg.AutoIndent = &nv
			a.applyAutoFlags()
		case "markdownRememberViewState":
			a.cfg.Markdown.RememberViewState = &nv
			if nv {
				a.mdViewMode = a.rememberedMDViewMode()
			}
		case "autoDedent":
			a.cfg.AutoDedent = &nv
			a.applyAutoFlags()
		case "autoClose":
			a.cfg.AutoClose = &nv
			a.applyAutoFlags()
		case "bracketPairColorization":
			a.cfg.BracketPairColorization = nv
		case "fullLineSelection":
			a.cfg.FullLineSelection = nv
		case "restoreTabs":
			a.cfg.RestoreTabs = nv
		case "showMenuBar":
			a.menuVisible = nv
			a.cfg.ShowMenuBar = &a.menuVisible
		case "showPanel":
			a.cfg.ShowPanel = nv
			a.panelVisible = nv
		case "autoReload":
			a.cfg.AutoReload = &nv
		case "showLineNumbers":
			a.cfg.ShowLineNumbers = nv
		case "showIndentGuides":
			a.cfg.ShowIndentGuides = nv
		case "showTrailingNewline":
			a.cfg.ShowTrailingNewline = nv
		case "syntaxHighlight":
			a.cfg.SyntaxHighlight = &nv
		case "linksNative":
			a.cfg.LinksNative = &nv
		case "highlightActiveSplit":
			a.cfg.HighlightSplit = &nv
		case "diffWordWrap":
			a.cfg.Editor.DiffWordWrap = nv
		case "diffHighContrast":
			a.cfg.Editor.DiffHighContrast = nv
		case "diffEmphasizeCollapsedRows":
			a.cfg.Editor.DiffEmphasizeCollapsedRows = nv
		case "diffSigns":
			a.cfg.Editor.DiffSigns = nv
		case "diffSignsColor":
			a.cfg.Editor.DiffSignsColor = &nv
		case "diffGutterHighlight":
			a.cfg.Editor.DiffGutterHighlight = &nv
		case "diffColorGutterNumbers":
			a.cfg.Editor.DiffColorGutterNumbers = nv
		case "diffScrollbarGitMarks":
			a.cfg.Editor.DiffScrollbarGitMarks = nv
		case "gitGutter":
			a.cfg.Editor.GitGutter = &nv
		case "scrollbarGitMarks":
			a.cfg.Editor.ScrollbarGitMarks = &nv
		case "explorerGitStatusColors":
			a.cfg.Explorer.GitStatusColors = &nv
		case "explorerDimStagedGitColors":
			a.cfg.Explorer.DimStagedGitColors = nv
		}
		a.saveSettings()
		if v, ok := config.GetSetting(a.cfg, key); ok {
			a.toast(settingPaletteLabel(sc)+": "+v, toastInfo)
		}
	case config.KindEnum:
		idx := 0
		for i, v := range sc.Enum {
			if v == cur {
				idx = i
				break
			}
		}
		nv := sc.Enum[(idx+1)%len(sc.Enum)]
		switch key {
		case "keymapPreset":
			a.cfg.KeymapPreset = nv
			a.keyres = a.loadKeymap()
		case "wordWrapBreak":
			a.cfg.WordWrapBreak = nv
		case "tabBarStyle":
			a.cfg.TabBarStyle = nv
			a.resetTabBarAuto()
		case "gutterStyle":
			a.cfg.GutterStyle = nv
		case "theme":
			a.cfg.Theme = nv
			a.th = theme.Load(nv)
		case "diffMode":
			a.cfg.Editor.DiffMode = nv
		case "diffContext":
			a.cfg.Editor.DiffContext = nv
		case "mergeConflictView":
			a.cfg.Editor.MergeConflictView = nv
		case "mergeToolbarPosition":
			a.cfg.Editor.MergeToolbarPosition = nv
		case "gitFileView":
			a.cfg.Git.FileView = nv
		}
		a.saveSettings()
		a.toast(settingPaletteLabel(sc)+": "+nv, toastInfo)
	case config.KindInt:
		a.openInput(settingPaletteLabel(sc)+" (current "+cur+")", cur, func(in string) {
			n, err := strconv.Atoi(strings.TrimSpace(in))
			if err != nil {
				a.toast("Invalid number: "+in, toastWarn)
				return
			}
			if (sc.Min > 0 && n < sc.Min) || (sc.Max > 0 && n > sc.Max) {
				a.toast("Value out of range for "+sc.Key, toastWarn)
				return
			}
			a.setIntSetting(key, n)
			a.saveSettings()
			if v, ok := config.GetSetting(a.cfg, key); ok {
				a.toast(settingPaletteLabel(sc)+": "+v, toastInfo)
			}
		})
	case config.KindString:
		a.openInput(settingPaletteLabel(sc), cur, func(in string) {
			in = strings.TrimSpace(in)
			if in == "" {
				return
			}
			if key == "theme" {
				a.cfg.Theme = in
				a.th = theme.Load(in)
			}
			a.saveSettings()
			a.toast(settingPaletteLabel(sc)+": "+in, toastInfo)
		})
	}
}

// setIntSetting assigns an integer schema setting.
func (a *App) setIntSetting(key string, n int) {
	switch key {
	case "tabSize":
		a.cfg.TabSize = n
	case "explorerWidth":
		a.cfg.ExplorerWidth = n
	case "wordWrapColumn":
		a.cfg.WordWrapColumn = n
	case "markdownWrapWidth":
		a.cfg.Markdown.WrapWidth = n
	case "autoReloadMaxMB":
		a.cfg.AutoReloadMaxMB = n
	case "largeFileHighlightMB":
		a.cfg.LargeFileHighlightMB = n
	case "largeFileReadOnlyMB":
		a.cfg.LargeFileReadOnlyMB = n
	case "gitPollInterval":
		a.cfg.Git.PollInterval = n
	}
}

// toggleBoolSetting flips one boolean schema setting and persists it.
func (a *App) toggleBoolSetting(key string) {
	if _, ok := config.FindSchema(key); !ok {
		return
	}
	a.cycleSetting(key)
}

// ensureFile creates path with initial contents when it does not exist.
func ensureFile(path, initial string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(initial), 0o644)
}

// openSettingsJSON opens the user settings file for editing (creating it when
// missing).
func (a *App) openSettingsJSON() {
	path := config.Path()
	if err := ensureFile(path, "{\n}\n"); err != nil {
		a.toast("Cannot create settings.json: "+err.Error(), toastError)
		return
	}
	if err := a.OpenPath(path); err != nil {
		a.toast("Cannot open settings.json: "+err.Error(), toastError)
	}
}

// openWorkspaceSettingsJSON opens <root>/.oen/settings.json (creating it when
// missing) for workspace-scoped overrides.
func (a *App) openWorkspaceSettingsJSON() {
	if a.root == "" {
		a.toast("No workspace folder is open", toastWarn)
		return
	}
	path := config.WorkspacePath(a.root)
	if err := ensureFile(path, "{\n}\n"); err != nil {
		a.toast("Cannot create workspace settings: "+err.Error(), toastError)
		return
	}
	if err := a.OpenPath(path); err != nil {
		a.toast("Cannot open workspace settings: "+err.Error(), toastError)
	}
}

// openKeybindingsJSON opens keybindings.json for editing (creating it when
// missing).
func (a *App) openKeybindingsJSON() {
	path := filepath.Join(theme.Dir(), "keybindings.json")
	if err := ensureFile(path, "[\n]\n"); err != nil {
		a.toast("Cannot create keybindings.json: "+err.Error(), toastError)
		return
	}
	if err := a.OpenPath(path); err != nil {
		a.toast("Cannot open keybindings.json: "+err.Error(), toastError)
	}
}

// reloadSettings re-reads user and workspace settings from disk and applies
// them to the running editor.
func (a *App) reloadSettings() {
	prevForward := a.cfg.Terminal.ForwardShortcutsOn()
	a.cfg = config.LoadScoped(a.root)
	// Grammar files in editor.grammars may have changed on disk.
	a.syntaxReg = a.buildSyntaxRegistry()
	a.refreshAllTabLanguages()
	a.invalidateDiffViews()
	if a.cfg.Terminal.ForwardShortcutsOn() != prevForward {
		// A changed saved default replaces the per-session Ctrl+F6 override.
		a.forwardOverride = nil
	}
	a.applyAppTerminalSettings()
	a.th = theme.Load(a.cfg.Theme)
	a.keyres = a.loadKeymap()
	a.applyAutoFlags()
	a.menuVisible = a.cfg.MenuBarVisible()
	a.sidebarVisible = a.cfg.ShowExplorer
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			t.wrap = nil
			t.bracketHits = nil
		}
	}
	a.toast("Settings reloaded", toastInfo)
}

// watchFiles checks open file tabs for external modifications (T1-16).
// Clean files reload automatically up to editor.largeFiles.autoReloadMaxMB;
// dirty files and oversized files are marked with the ↻ Reload indicator.
func (a *App) watchFiles() {
	a.lastWatch = a.now()
	for _, t := range a.tabs {
		path := t.Buf.Doc.Path
		if path == "" {
			continue
		}
		fi, err := os.Stat(path)
		if err != nil {
			continue
		}
		mt := fi.ModTime()
		if t.mtime.IsZero() {
			t.mtime = mt
			continue
		}
		if !mt.After(t.mtime) {
			continue
		}
		t.mtime = mt
		mb := fi.Size() / (1024 * 1024)
		limit := int64(a.cfg.AutoReloadMaxMB)
		if (limit > 0 && mb >= limit) || t.Buf.Doc.Dirty || !a.cfg.AutoReloadOn() {
			t.diskChanged = true
			continue
		}
		if a.reloadTabFromDisk(t) {
			t.diskChanged = false
			a.toast("Reloaded "+filepath.Base(path)+" (changed on disk)", toastInfo)
		}
	}
}

var _ = time.Second
