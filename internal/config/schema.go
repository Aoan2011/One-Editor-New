package config

import "strconv"

// SettingKind classifies how a setting value is edited and displayed.
type SettingKind int

const (
	KindBool SettingKind = iota
	KindInt
	KindEnum
	KindString
)

// SchemaEntry describes one editable setting for the settings UI.
type SchemaEntry struct {
	Key         string // JSON key as used in settings.json (e.g. "wordWrap", "tabBarStyle")
	Section     string // "editor" | "appearance" | "files" | "keymap" | "general"
	Title       string // human label, e.g. "Word Wrap"
	Description string // one-line help
	Kind        SettingKind
	Enum        []string // for KindEnum
	Default     string   // display default as string
	Min, Max    int      // for KindInt (0 means unbounded)
}

// schemaEntries is the stable, section-grouped schema. lsp and
// languageOverrides are structured maps and are intentionally not listed.
var schemaEntries = []SchemaEntry{
	// Editor.
	{
		Key:         "tabSize",
		Section:     "editor",
		Title:       "Tab Size",
		Description: "Number of columns one indentation level occupies (1-16).",
		Kind:        KindInt,
		Default:     "4",
		Min:         1,
		Max:         16,
	},
	{
		Key:         "useTabs",
		Section:     "editor",
		Title:       "Use Tabs",
		Description: "Indent with tab characters instead of spaces.",
		Kind:        KindBool,
		Default:     "Off",
	},
	{
		Key:         "wordWrap",
		Section:     "editor",
		Title:       "Word Wrap",
		Description: "Soft-wrap long lines by default; per-language overrides live in languageOverrides.",
		Kind:        KindBool,
		Default:     "Off",
	},
	{
		Key:         "wordWrapColumn",
		Section:     "editor",
		Title:       "Word Wrap Column",
		Description: "Column at which wrapped lines break; 0 wraps at the viewport edge.",
		Kind:        KindInt,
		Default:     "0",
	},
	{
		Key:         "wordWrapBreak",
		Section:     "editor",
		Title:       "Word Wrap Break",
		Description: "Break wrapped lines at word boundaries or at any character.",
		Kind:        KindEnum,
		Enum:        []string{"word", "character"},
		Default:     "word",
	},
	{
		Key:         "autoIndent",
		Section:     "editor",
		Title:       "Auto Indent",
		Description: "Keep the current indentation when pressing Enter.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "markdownRememberViewState",
		Section:     "editor",
		Title:       "Markdown: Remember View State",
		Description: "Remember the last Markdown preview/source choice across tabs and restarts.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "markdownWrapWidth",
		Section:     "editor",
		Title:       "Markdown Preview Wrap Width",
		Description: "Column width of Markdown preview content; 0 uses the editor viewport width.",
		Kind:        KindInt,
		Default:     "0",
		Min:         0,
		Max:         500,
	},
	{
		Key:         "autoDedent",
		Section:     "editor",
		Title:       "Auto Dedent",
		Description: "Dedent the current line when typing a closing bracket.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "autoClose",
		Section:     "editor",
		Title:       "Auto Close Brackets",
		Description: "Pair brackets and quotes automatically while typing.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "bracketPairColorization",
		Section:     "editor",
		Title:       "Bracket Pair Colorization",
		Description: "Color matching bracket pairs with alternating highlights.",
		Kind:        KindBool,
		Default:     "Off",
	},
	{
		Key:         "fullLineSelection",
		Section:     "editor",
		Title:       "Full Line Selection",
		Description: "Select whole lines when a selection crosses line boundaries.",
		Kind:        KindBool,
		Default:     "Off",
	},
	{
		Key:         "showLineNumbers",
		Section:     "editor",
		Title:       "Show Line Numbers",
		Description: "Display the line number gutter in editors.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "showIndentGuides",
		Section:     "editor",
		Title:       "Show Indent Guides",
		Description: "Draw guide lines at each indentation level.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "showTrailingNewline",
		Section:     "editor",
		Title:       "Show Trailing Newline",
		Description: "Keep an empty last line for a file that ends with a newline; when off, the trailing empty line is dropped on load so saving omits the final newline (applies to newly opened or reloaded files).",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "gutterStyle",
		Section:     "editor",
		Title:       "Gutter Style",
		Description: "Gutter layout: minimal, compact or extended.",
		Kind:        KindEnum,
		Enum:        []string{"minimal", "compact", "extended"},
		Default:     "compact",
	},
	{
		Key:         "syntaxHighlight",
		Section:     "editor",
		Title:       "Syntax Highlighting",
		Description: "Color source code using the active theme's syntax palette.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "linksNative",
		Section:     "general",
		Title:       "Open Web Links in Outer Terminal",
		Description: "Emit OSC 8 links for web URLs so the terminal handles hover and click; file references still open in the editor.",
		Kind:        KindBool,
		Default:     "Off",
	},

	// Appearance.
	{
		Key:         "theme",
		Section:     "appearance",
		Title:       "Theme",
		Description: "Color theme name loaded from the bundled or user theme directory.",
		Kind:        KindString,
		Default:     "lazyvim",
	},
	{
		Key:         "showExplorer",
		Section:     "appearance",
		Title:       "Show Explorer",
		Description: "Show the file explorer sidebar.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "explorerWidth",
		Section:     "appearance",
		Title:       "Explorer Width",
		Description: "Width of the file explorer sidebar in columns (16-80).",
		Kind:        KindInt,
		Default:     "28",
		Min:         16,
		Max:         80,
	},
	{
		Key:         "showMenuBar",
		Section:     "appearance",
		Title:       "Show Menu Bar",
		Description: "Show the top menu bar; hidden by default (toggle with Alt+Shift+M).",
		Kind:        KindBool,
		Default:     "Off",
	},
	{
		Key:         "showPanel",
		Section:     "appearance",
		Title:       "Show Panel",
		Description: "Show the bottom panel area.",
		Kind:        KindBool,
		Default:     "Off",
	},
	{
		Key:         "tabBarStyle",
		Section:     "appearance",
		Title:       "Tab Bar Style",
		Description: "How the tab bar is shown: extended, hidden, or auto-hidden.",
		Kind:        KindEnum,
		Enum:        []string{"extended", "hidden", "auto-hide"},
		Default:     "extended",
	},
	{
		Key:         "highlightActiveSplit",
		Section:     "appearance",
		Title:       "Highlight Active Split",
		Description: "Outline the focused editor group when splits are shown.",
		Kind:        KindBool,
		Default:     "On",
	},

	// Files.
	{
		Key:         "restoreTabs",
		Section:     "files",
		Title:       "Restore Tabs",
		Description: "Reopen previously open tabs when a workspace starts.",
		Kind:        KindBool,
		Default:     "Off",
	},
	{
		Key:         "autoReload",
		Section:     "files",
		Title:       "Auto Reload",
		Description: "Reload files changed externally on disk.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "autoReloadMaxMB",
		Section:     "files",
		Title:       "Auto Reload Max Size (MB)",
		Description: "Largest file size in MiB considered for automatic reloading.",
		Kind:        KindInt,
		Default:     "64",
		Min:         0,
	},
	{
		Key:         "largeFileHighlightMB",
		Section:     "files",
		Title:       "Large File Highlight Limit (MB)",
		Description: "Files larger than this many MiB skip syntax highlighting.",
		Kind:        KindInt,
		Default:     "2",
		Min:         0,
	},
	{
		Key:         "largeFileReadOnlyMB",
		Section:     "files",
		Title:       "Large File Read-Only Limit (MB)",
		Description: "Files larger than this many MiB open in read-only mode.",
		Kind:        KindInt,
		Default:     "10",
		Min:         0,
	},

	// Diff / git gutter / merge conflict options.
	{
		Key:         "diffMode",
		Section:     "editor",
		Title:       "Diff Mode",
		Description: "Default diff layout: split (side by side) or unified.",
		Kind:        KindEnum,
		Enum:        []string{"split", "unified"},
		Default:     "split",
	},
	{
		Key:         "diffContext",
		Section:     "editor",
		Title:       "Diff Context",
		Description: "Show only changed hunks with context or the full file.",
		Kind:        KindEnum,
		Enum:        []string{"changes", "full"},
		Default:     "changes",
	},
	{
		Key:         "diffWordWrap",
		Section:     "editor",
		Title:       "Diff Word Wrap",
		Description: "Wrap long lines in diff views.",
		Kind:        KindBool,
		Default:     "Off",
	},
	{
		Key:         "diffHighContrast",
		Section:     "editor",
		Title:       "Diff High Contrast",
		Description: "Use semantic red/green foregrounds on changed diff lines.",
		Kind:        KindBool,
		Default:     "Off",
	},
	{
		Key:         "diffSigns",
		Section:     "editor",
		Title:       "Diff Gutter Signs",
		Description: "Draw + and - signs in the diff gutter.",
		Kind:        KindBool,
		Default:     "Off",
	},
	{
		Key:         "diffSignsColor",
		Section:     "editor",
		Title:       "Colored Diff Gutter Signs",
		Description: "Color diff gutter signs with added/deleted colors.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "diffGutterHighlight",
		Section:     "editor",
		Title:       "Diff Gutter Highlight",
		Description: "Tint the gutter background of added and deleted diff rows.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "diffColorGutterNumbers",
		Section:     "editor",
		Title:       "Colored Diff Line Numbers",
		Description: "Color line numbers of added and deleted rows.",
		Kind:        KindBool,
		Default:     "Off",
	},
	{
		Key:         "diffScrollbarGitMarks",
		Section:     "editor",
		Title:       "Diff Scrollbar Marks",
		Description: "Mark added and deleted rows on the diff scrollbar.",
		Kind:        KindBool,
		Default:     "Off",
	},
	{
		Key:         "diffEmphasizeCollapsedRows",
		Section:     "editor",
		Title:       "Emphasize Collapsed Rows",
		Description: "Emphasize collapsed or omitted-line gap rows in diffs.",
		Kind:        KindBool,
		Default:     "Off",
	},
	{
		Key:         "gitGutter",
		Section:     "editor",
		Title:       "Git Gutter",
		Description: "Show git change indicators against the index in the gutter.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "scrollbarGitMarks",
		Section:     "editor",
		Title:       "Scrollbar Git Marks",
		Description: "Mark git changes on the editor scrollbar.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "mergeConflictView",
		Section:     "editor",
		Title:       "Merge Conflict View",
		Description: "Default layout for merge conflict files.",
		Kind:        KindEnum,
		Enum:        []string{"two-column", "three-column", "text"},
		Default:     "two-column",
	},
	{
		Key:         "mergeToolbarPosition",
		Section:     "editor",
		Title:       "Merge Toolbar Position",
		Description: "Corner of the editor for the merge toolbar.",
		Kind:        KindEnum,
		Enum:        []string{"top-right", "top-left", "bottom-right", "bottom-left"},
		Default:     "top-right",
	},
	{
		Key:         "gitFileView",
		Section:     "editor",
		Title:       "Git File View",
		Description: "Show changed files as a flat list or a compact tree.",
		Kind:        KindEnum,
		Enum:        []string{"list", "tree"},
		Default:     "list",
	},
	{
		Key:         "gitPollInterval",
		Section:     "editor",
		Title:       "Git Poll Interval (s)",
		Description: "Fallback status refresh interval while the changes view is visible.",
		Kind:        KindInt,
		Default:     "5",
		Min:         1,
		Max:         600,
	},
	{
		Key:         "explorerGitStatusColors",
		Section:     "editor",
		Title:       "Explorer Git Status Colors",
		Description: "Color Explorer files and folders by git status.",
		Kind:        KindBool,
		Default:     "On",
	},
	{
		Key:         "explorerDimStagedGitColors",
		Section:     "editor",
		Title:       "Dim Staged Explorer Colors",
		Description: "Render staged changes in a dimmed status color in Explorer.",
		Kind:        KindBool,
		Default:     "Off",
	},
	// Keymap.
	{
		Key:         "keymapPreset",
		Section:     "keymap",
		Title:       "Keymap Preset",
		Description: "Default keybinding table to use.",
		Kind:        KindEnum,
		Enum:        []string{"vscode", "ttt"},
		Default:     "vscode",
	},
}

func cloneSchemaEntry(e SchemaEntry) SchemaEntry {
	if e.Enum != nil {
		enum := make([]string, len(e.Enum))
		copy(enum, e.Enum)
		e.Enum = enum
	}
	return e
}

// Schema returns the settings schema in a stable, section-grouped order. The
// returned slice and its Enum slices are fresh copies.
func Schema() []SchemaEntry {
	out := make([]SchemaEntry, len(schemaEntries))
	for i, e := range schemaEntries {
		out[i] = cloneSchemaEntry(e)
	}
	return out
}

// FindSchema returns the entry for key.
func FindSchema(key string) (SchemaEntry, bool) {
	for _, e := range schemaEntries {
		if e.Key == key {
			return cloneSchemaEntry(e), true
		}
	}
	return SchemaEntry{}, false
}

// GetSetting returns the current display value of a schema key from s:
// "On"/"Off" for bool settings, a decimal string for int settings, and the
// raw string for string and enum settings. Unknown keys return ok=false.
func GetSetting(s Settings, key string) (string, bool) {
	switch key {
	case "theme":
		return s.Theme, true
	case "tabSize":
		return strconv.Itoa(s.TabSize), true
	case "useTabs":
		return onOff(s.UseTabs), true
	case "showExplorer":
		return onOff(s.ShowExplorer), true
	case "explorerWidth":
		return strconv.Itoa(s.ExplorerWidth), true
	case "keymapPreset":
		return s.KeymapPreset, true
	case "wordWrap":
		return onOff(s.WordWrap), true
	case "wordWrapColumn":
		return strconv.Itoa(s.WordWrapColumn), true
	case "wordWrapBreak":
		return s.WordWrapBreak, true
	case "autoIndent":
		return onOff(s.AutoIndentOn()), true
	case "markdownRememberViewState":
		return onOff(s.Markdown.RememberViewStateOn()), true
	case "markdownWrapWidth":
		return strconv.Itoa(s.Markdown.WrapWidth), true
	case "autoDedent":
		return onOff(s.AutoDedentOn()), true
	case "autoClose":
		return onOff(s.AutoCloseOn()), true
	case "bracketPairColorization":
		return onOff(s.BracketPairColorization), true
	case "fullLineSelection":
		return onOff(s.FullLineSelection), true
	case "restoreTabs":
		return onOff(s.RestoreTabs), true
	case "showMenuBar":
		return onOff(s.MenuBarVisible()), true
	case "showPanel":
		return onOff(s.ShowPanel), true
	case "autoReload":
		return onOff(s.AutoReloadOn()), true
	case "autoReloadMaxMB":
		return strconv.Itoa(s.AutoReloadMaxMB), true
	case "largeFileHighlightMB":
		return strconv.Itoa(s.LargeFileHighlightMB), true
	case "largeFileReadOnlyMB":
		return strconv.Itoa(s.LargeFileReadOnlyMB), true
	case "showLineNumbers":
		return onOff(s.ShowLineNumbers), true
	case "showIndentGuides":
		return onOff(s.ShowIndentGuides), true
	case "showTrailingNewline":
		return onOff(s.ShowTrailingNewline), true
	case "gutterStyle":
		return s.GutterStyle, true
	case "syntaxHighlight":
		return onOff(s.SyntaxHighlightOn()), true
	case "linksNative":
		return onOff(s.LinksNativeOn()), true
	case "tabBarStyle":
		return s.TabBarStyle, true
	case "highlightActiveSplit":
		return onOff(s.HighlightActiveSplit()), true
	case "diffMode":
		return s.Editor.DiffMode, true
	case "diffContext":
		return s.Editor.DiffContext, true
	case "diffWordWrap":
		return onOff(s.Editor.DiffWordWrap), true
	case "diffHighContrast":
		return onOff(s.Editor.DiffHighContrast), true
	case "diffSigns":
		return onOff(s.Editor.DiffSigns), true
	case "diffSignsColor":
		return onOff(s.Editor.DiffSignsColorOn()), true
	case "diffGutterHighlight":
		return onOff(s.Editor.DiffGutterHighlightOn()), true
	case "diffColorGutterNumbers":
		return onOff(s.Editor.DiffColorGutterNumbers), true
	case "diffScrollbarGitMarks":
		return onOff(s.Editor.DiffScrollbarGitMarks), true
	case "diffEmphasizeCollapsedRows":
		return onOff(s.Editor.DiffEmphasizeCollapsedRows), true
	case "gitGutter":
		return onOff(s.Editor.GitGutterOn()), true
	case "scrollbarGitMarks":
		return onOff(s.Editor.ScrollbarGitMarksOn()), true
	case "mergeConflictView":
		return s.Editor.MergeConflictView, true
	case "mergeToolbarPosition":
		return s.Editor.MergeToolbarPosition, true
	case "gitFileView":
		return s.Git.FileView, true
	case "gitPollInterval":
		return strconv.Itoa(s.Git.PollInterval), true
	case "explorerGitStatusColors":
		return onOff(s.Explorer.GitStatusColorsOn()), true
	case "explorerDimStagedGitColors":
		return onOff(s.Explorer.DimStagedGitColors), true
	}
	return "", false
}

func onOff(on bool) string {
	if on {
		return "On"
	}
	return "Off"
}
