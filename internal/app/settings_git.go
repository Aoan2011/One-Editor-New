package app

import "github.com/one-editor-new/one-editor-new/internal/config"

// settingChecked reports whether a boolean schema key is On.
func (a *App) settingChecked(key string) bool {
	v, ok := settingValue(a, key)
	return ok && v == "On"
}

func settingValue(a *App, key string) (string, bool) {
	return config.GetSetting(a.cfg, key)
}

// settingValueIs reports whether schema key key currently displays val.
func (a *App) settingValueIs(key, val string) bool {
	v, ok := config.GetSetting(a.cfg, key)
	return ok && v == val
}

func findSchema(key string) (config.SchemaEntry, bool) { return config.FindSchema(key) }

// setEnumSetting assigns an enum schema value directly (menu radio items).
func (a *App) setEnumSetting(key, val string) {
	defer a.invalidateDiffViews()
	switch key {
	case "diffMode":
		a.cfg.Editor.DiffMode = val
	case "diffContext":
		a.cfg.Editor.DiffContext = val
	case "mergeConflictView":
		a.cfg.Editor.MergeConflictView = val
	case "mergeToolbarPosition":
		a.cfg.Editor.MergeToolbarPosition = val
	case "gitFileView":
		a.cfg.Git.FileView = val
	default:
		return
	}
	a.saveSettings()
	if sc, ok := findSchema(key); ok {
		a.toast(settingPaletteLabel(sc)+": "+val, toastInfo)
	}
}

func (a *App) diffOptionsMenu() []menuItem {
	radio := func(label, key, val string) menuItem {
		return menuItem{Label: label, Radio: true, Checked: a.settingValueIs(key, val), Run: func() { a.setEnumSetting(key, val) }}
	}
	toggle := func(label, key string) menuItem {
		return menuItem{Label: label, Checked: a.settingChecked(key), Run: func() { a.toggleBoolSetting(key) }}
	}
	return []menuItem{
		{Label: "Layout", Submenu: []menuItem{
			radio("Split", "diffMode", "split"),
			radio("Unified", "diffMode", "unified"),
		}},
		{Label: "Context", Submenu: []menuItem{
			radio("Changes Only", "diffContext", "changes"),
			radio("Full File", "diffContext", "full"),
		}},
		{Separator: true},
		toggle("Word Wrap", "diffWordWrap"),
		toggle("High Contrast", "diffHighContrast"),
		toggle("Emphasize Collapsed Rows", "diffEmphasizeCollapsedRows"),
		{Separator: true},
		toggle("Gutter Highlight", "diffGutterHighlight"),
		toggle("Gutter Signs", "diffSigns"),
		toggle("Colored Gutter Signs", "diffSignsColor"),
		toggle("Color Gutter Numbers", "diffColorGutterNumbers"),
		toggle("Diff Scrollbar Marks", "diffScrollbarGitMarks"),
		{Separator: true},
		{Label: "Merge Conflict View", Submenu: []menuItem{
			radio("Text", "mergeConflictView", "text"),
			radio("Two Column", "mergeConflictView", "two-column"),
			radio("Three Column", "mergeConflictView", "three-column"),
		}},
		{Label: "Merge Toolbar Position", Submenu: []menuItem{
			radio("Top Left", "mergeToolbarPosition", "top-left"),
			radio("Top Right", "mergeToolbarPosition", "top-right"),
			radio("Bottom Left", "mergeToolbarPosition", "bottom-left"),
			radio("Bottom Right", "mergeToolbarPosition", "bottom-right"),
		}},
	}
}

func (a *App) gitFilesOptionsMenu() []menuItem {
	toggle := func(label, key string) menuItem {
		return menuItem{Label: label, Checked: a.settingChecked(key), Run: func() { a.toggleBoolSetting(key) }}
	}
	return []menuItem{
		{Label: "List", Radio: true, Checked: a.settingValueIs("gitFileView", "list"), Run: func() { a.setEnumSetting("gitFileView", "list") }},
		{Label: "Tree", Radio: true, Checked: a.settingValueIs("gitFileView", "tree"), Run: func() { a.setEnumSetting("gitFileView", "tree") }},
		{Separator: true},
		toggle("Git Gutter", "gitGutter"),
		toggle("Scrollbar Git Marks", "scrollbarGitMarks"),
		toggle("Explorer Git Status Colors", "explorerGitStatusColors"),
		toggle("Dim Staged Git Colors", "explorerDimStagedGitColors"),
		{Separator: true},
		{Label: "Poll Interval…", Hint: "seconds", Run: func() { a.cycleSetting("gitPollInterval") }},
	}
}
