package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

// WorkspacePath returns the path of the workspace settings overlay for root.
func WorkspacePath(root string) string {
	return filepath.Join(root, ".oen", "settings.json")
}

// WorkspaceStatus describes the state of a workspace settings overlay.
type WorkspaceStatus struct {
	Exists  bool
	Corrupt bool
	Error   string
	Path    string
}

// wrapOverridePatch mirrors WrapOverride with a pointer break string so an
// explicit empty string can be distinguished from an absent key.
type wrapOverridePatch struct {
	WordWrap       *bool   `json:"wordWrap,omitempty"`
	WordWrapColumn *int    `json:"wordWrapColumn,omitempty"`
	WordWrapBreak  *string `json:"wordWrapBreak,omitempty"`
}

// workspaceOverlay is the partial shape of a workspace settings file. Every
// scalar field is a pointer so absent keys (nil) can be told apart from
// explicit zero values.
type workspaceOverlay struct {
	Theme                   *string                       `json:"theme,omitempty"`
	TabSize                 *int                          `json:"tabSize,omitempty"`
	UseTabs                 *bool                         `json:"useTabs,omitempty"`
	ShowExplorer            *bool                         `json:"showExplorer,omitempty"`
	ExplorerWidth           *int                          `json:"explorerWidth,omitempty"`
	LSP                     map[string]string             `json:"lsp,omitempty"`
	LSPServers              *[]LSPServerConfig            `json:"lspServers,omitempty"`
	LSPProviderGracePeriod  *int                          `json:"lspProviderGracePeriod,omitempty"`
	LSPHover                *bool                         `json:"lspHover,omitempty"`
	LSPHoverDelay           *int                          `json:"lspHoverDelay,omitempty"`
	LSPEnabled              *bool                         `json:"lspEnabled,omitempty"`
	LSPSaveOnRename         *bool                         `json:"lspSaveOnRename,omitempty"`
	LSPCodeActionsOnSave    *[]string                     `json:"lspCodeActionsOnSave,omitempty"`
	FormatOnSave            *bool                         `json:"formatOnSave,omitempty"`
	Formatters              *[]FormatterConfig            `json:"formatters,omitempty"`
	InlayHints              *bool                         `json:"inlayHints,omitempty"`
	InlayHintsByLanguage    map[string]bool               `json:"inlayHintsByLanguage,omitempty"`
	KeymapPreset            *string                       `json:"keymapPreset,omitempty"`
	WordWrap                *bool                         `json:"wordWrap,omitempty"`
	WordWrapColumn          *int                          `json:"wordWrapColumn,omitempty"`
	WordWrapBreak           *string                       `json:"wordWrapBreak,omitempty"`
	AutoIndent              *bool                         `json:"autoIndent,omitempty"`
	AutoDedent              *bool                         `json:"autoDedent,omitempty"`
	AutoClose               *bool                         `json:"autoClose,omitempty"`
	BracketPairColorization *bool                         `json:"bracketPairColorization,omitempty"`
	FullLineSelection       *bool                         `json:"fullLineSelection,omitempty"`
	RestoreTabs             *bool                         `json:"restoreTabs,omitempty"`
	ShowMenuBar             *bool                         `json:"showMenuBar,omitempty"`
	ShowPanel               *bool                         `json:"showPanel,omitempty"`
	AutoReload              *bool                         `json:"autoReload,omitempty"`
	AutoReloadMaxMB         *int                          `json:"autoReloadMaxMB,omitempty"`
	LargeFileHighlightMB    *int                          `json:"largeFileHighlightMB,omitempty"`
	LargeFileReadOnlyMB     *int                          `json:"largeFileReadOnlyMB,omitempty"`
	ShowLineNumbers         *bool                         `json:"showLineNumbers,omitempty"`
	ShowIndentGuides        *bool                         `json:"showIndentGuides,omitempty"`
	ShowTrailingNewline     *bool                         `json:"showTrailingNewline,omitempty"`
	GutterStyle             *string                       `json:"gutterStyle,omitempty"`
	SyntaxHighlight         *bool                         `json:"syntaxHighlight,omitempty"`
	LinksNative             *bool                         `json:"linksNative,omitempty"`
	TabBarStyle             *string                       `json:"tabBarStyle,omitempty"`
	HighlightSplit          *bool                         `json:"highlightActiveSplit,omitempty"`
	LanguageOverrides       map[string]*wrapOverridePatch `json:"languageOverrides,omitempty"`
	Terminal                *terminalOverlay              `json:"terminal,omitempty"`
	Keyboard                *keyboardOverlay              `json:"keyboard,omitempty"`
	Panel                   *panelOverlay                 `json:"panel,omitempty"`
	Links                   *linksOverlay                 `json:"links,omitempty"`
	Applications            *[]AppConfig                  `json:"applications,omitempty"`
	Editor                  *editorOptsOverlay            `json:"editor,omitempty"`
	Explorer                *explorerOptsOverlay          `json:"explorer,omitempty"`
	Git                     *gitOptsOverlay               `json:"git,omitempty"`
	SCM                     *scmOptsOverlay               `json:"scm,omitempty"`
	Autocomplete            *autocompleteOverlay          `json:"autocomplete,omitempty"`
}

type autocompleteOverlay struct {
	AutoSuggest    *bool `json:"autoSuggest,omitempty"`
	SignatureHelp  *bool `json:"signatureHelp,omitempty"`
	PathCompletion *bool `json:"pathCompletion,omitempty"`
	Debounce       *int  `json:"debounce,omitempty"`
}

type editorOptsOverlay struct {
	DiffMode                   *string          `json:"diffMode,omitempty"`
	DiffContext                *string          `json:"diffContext,omitempty"`
	DiffWordWrap               *bool            `json:"diffWordWrap,omitempty"`
	DiffHighContrast           *bool            `json:"diffHighContrast,omitempty"`
	DiffEmphasizeCollapsedRows *bool            `json:"diffEmphasizeCollapsedRows,omitempty"`
	DiffSigns                  *bool            `json:"diffSigns,omitempty"`
	DiffSignsColor             *bool            `json:"diffSignsColor,omitempty"`
	DiffGutterHighlight        *bool            `json:"diffGutterHighlight,omitempty"`
	DiffColorGutterNumbers     *bool            `json:"diffColorGutterNumbers,omitempty"`
	DiffScrollbarGitMarks      *bool            `json:"diffScrollbarGitMarks,omitempty"`
	GitGutter                  *bool            `json:"gitGutter,omitempty"`
	ScrollbarGitMarks          *bool            `json:"scrollbarGitMarks,omitempty"`
	MergeConflictView          *string          `json:"mergeConflictView,omitempty"`
	MergeToolbarPosition       *string          `json:"mergeToolbarPosition,omitempty"`
	Grammars                   *[]GrammarConfig `json:"grammars,omitempty"`
}

type explorerOptsOverlay struct {
	GitStatusColors    *bool `json:"gitStatusColors,omitempty"`
	DimStagedGitColors *bool `json:"dimStagedGitColors,omitempty"`
	ShowHidden         *bool `json:"showHidden,omitempty"`
	ShowGitIgnored     *bool `json:"showGitIgnored,omitempty"`
	AutoReveal         *bool `json:"autoReveal,omitempty"`
	CompactFolders     *bool `json:"compactFolders,omitempty"`
	UseTrash           *bool `json:"useTrash,omitempty"`
}

type gitOptsOverlay struct {
	FileView     *string `json:"fileView,omitempty"`
	PollInterval *int    `json:"pollInterval,omitempty"`
}

type scmOptsOverlay struct {
	Providers *[]string `json:"providers,omitempty"`
}

type keyboardOverlay struct {
	ModifierKey *string `json:"modifierKey,omitempty"`
}

type panelOverlay struct {
	Position          *string `json:"position,omitempty"`
	RestoreVisibility *bool   `json:"restoreVisibility,omitempty"`
}

type linksOverlay struct {
	Native *bool `json:"native,omitempty"`
}

// terminalOverlay is the partial shape of the workspace "terminal" block.
type terminalOverlay struct {
	Shell            *string  `json:"shell,omitempty"`
	Args             []string `json:"args,omitempty"`
	PaddingX         *int     `json:"padding_x,omitempty"`
	Scrollback       *int     `json:"scrollback,omitempty"`
	CtrlVPastes      *bool    `json:"ctrlVPastes,omitempty"`
	ForwardShortcuts *bool    `json:"forwardShortcuts,omitempty"`
	SelectionStyle   *string  `json:"selectionStyle,omitempty"`
	ShellIntegration *bool    `json:"shellIntegration,omitempty"`
}

// LoadScoped returns the user settings with the workspace overlay for root
// applied on top. An empty root or a missing or malformed workspace file
// yields the plain user settings. Comments and trailing commas are accepted
// in the workspace file; unknown keys are ignored.
func LoadScoped(root string) Settings {
	s, _ := LoadScopedStatus(root)
	return s
}

// LoadScopedStatus is LoadScoped plus a description of the workspace file.
// Malformed JSONC or read errors in the workspace file never fail the load:
// the user settings are returned and the problem is reported in the status.
func LoadScopedStatus(root string) (Settings, WorkspaceStatus) {
	return LoadScopedFrom(Load(), root)
}

// LoadScopedFrom applies the workspace overlay at root on top of an already
// loaded user configuration. Startup uses this to avoid reading and parsing
// settings.json twice.
func LoadScopedFrom(base Settings, root string) (Settings, WorkspaceStatus) {
	if root == "" {
		return base, WorkspaceStatus{}
	}
	path := WorkspacePath(root)
	status := WorkspaceStatus{Path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			status.Error = err.Error()
		}
		return base, status
	}
	status.Exists = true
	var ov workspaceOverlay
	if err := json.Unmarshal(stripJSONC(data), &ov); err != nil {
		status.Corrupt = true
		status.Error = err.Error()
		return base, status
	}
	merged := applyOverlay(base, &ov)
	merged.normalize()
	return merged, status
}

// applyOverlay merges the keys present in ov onto base, leaving keys absent
// from ov untouched.
func applyOverlay(base Settings, ov *workspaceOverlay) Settings {
	s := base
	if ov.Theme != nil {
		s.Theme = *ov.Theme
	}
	if ov.TabSize != nil {
		s.TabSize = *ov.TabSize
	}
	if ov.UseTabs != nil {
		s.UseTabs = *ov.UseTabs
	}
	if ov.ShowExplorer != nil {
		s.ShowExplorer = *ov.ShowExplorer
	}
	if ov.ExplorerWidth != nil {
		s.ExplorerWidth = *ov.ExplorerWidth
	}
	if ov.LSP != nil {
		merged := make(map[string]string, len(base.LSP)+len(ov.LSP))
		for k, v := range base.LSP {
			merged[k] = v
		}
		// An empty command deletes the key; non-empty values replace or add.
		for k, v := range ov.LSP {
			if v == "" {
				delete(merged, k)
				continue
			}
			merged[k] = v
		}
		s.LSP = merged
	} else if base.LSP != nil {
		s.LSP = cloneStringMap(base.LSP)
	}
	if ov.LSPProviderGracePeriod != nil {
		s.LSPProviderGracePeriod = *ov.LSPProviderGracePeriod
	}
	if ov.LSPHover != nil {
		s.LSPHover = cloneBoolPtr(ov.LSPHover)
	}
	if ov.LSPHoverDelay != nil {
		s.LSPHoverDelay = *ov.LSPHoverDelay
	}
	if ov.LSPEnabled != nil {
		s.LSPEnabled = cloneBoolPtr(ov.LSPEnabled)
	}
	if ov.LSPSaveOnRename != nil {
		s.LSPSaveOnRename = cloneBoolPtr(ov.LSPSaveOnRename)
	}
	if ov.LSPCodeActionsOnSave != nil {
		s.LSPCodeActionsOnSave = append([]string(nil), (*ov.LSPCodeActionsOnSave)...)
	}
	if ov.FormatOnSave != nil {
		s.FormatOnSave = *ov.FormatOnSave
	}
	if ov.Formatters != nil {
		s.Formatters = cloneFormatters(*ov.Formatters)
	} else if base.Formatters != nil {
		s.Formatters = cloneFormatters(base.Formatters)
	}
	if ov.InlayHints != nil {
		s.InlayHints = *ov.InlayHints
	}
	if len(ov.InlayHintsByLanguage) > 0 {
		merged := make(map[string]bool, len(base.InlayHintsByLanguage)+len(ov.InlayHintsByLanguage))
		for k, v := range base.InlayHintsByLanguage {
			merged[k] = v
		}
		for k, v := range ov.InlayHintsByLanguage {
			merged[strings.ToLower(strings.TrimSpace(k))] = v
		}
		delete(merged, "")
		s.InlayHintsByLanguage = merged
	} else if base.InlayHintsByLanguage != nil {
		s.InlayHintsByLanguage = make(map[string]bool, len(base.InlayHintsByLanguage))
		for k, v := range base.InlayHintsByLanguage {
			s.InlayHintsByLanguage[k] = v
		}
	}
	if ov.LSPServers != nil {
		s.LSPServers = cloneLSPServers(*ov.LSPServers)
	} else if base.LSPServers != nil {
		s.LSPServers = cloneLSPServers(base.LSPServers)
	}
	if ov.KeymapPreset != nil {
		s.KeymapPreset = *ov.KeymapPreset
	}
	if ov.WordWrap != nil {
		s.WordWrap = *ov.WordWrap
	}
	if ov.WordWrapColumn != nil {
		s.WordWrapColumn = *ov.WordWrapColumn
	}
	if ov.WordWrapBreak != nil {
		s.WordWrapBreak = *ov.WordWrapBreak
	}
	if ov.AutoIndent != nil {
		s.AutoIndent = cloneBoolPtr(ov.AutoIndent)
	}
	if ov.AutoDedent != nil {
		s.AutoDedent = cloneBoolPtr(ov.AutoDedent)
	}
	if ov.AutoClose != nil {
		s.AutoClose = cloneBoolPtr(ov.AutoClose)
	}
	if ov.BracketPairColorization != nil {
		s.BracketPairColorization = *ov.BracketPairColorization
	}
	if ov.FullLineSelection != nil {
		s.FullLineSelection = *ov.FullLineSelection
	}
	if ov.RestoreTabs != nil {
		s.RestoreTabs = *ov.RestoreTabs
	}
	if ov.ShowMenuBar != nil {
		s.ShowMenuBar = cloneBoolPtr(ov.ShowMenuBar)
	}
	if ov.ShowPanel != nil {
		s.ShowPanel = *ov.ShowPanel
	}
	if ov.AutoReload != nil {
		s.AutoReload = cloneBoolPtr(ov.AutoReload)
	}
	if ov.AutoReloadMaxMB != nil {
		s.AutoReloadMaxMB = *ov.AutoReloadMaxMB
	}
	if ov.LargeFileHighlightMB != nil {
		s.LargeFileHighlightMB = *ov.LargeFileHighlightMB
	}
	if ov.LargeFileReadOnlyMB != nil {
		s.LargeFileReadOnlyMB = *ov.LargeFileReadOnlyMB
	}
	if ov.ShowLineNumbers != nil {
		s.ShowLineNumbers = *ov.ShowLineNumbers
	}
	if ov.ShowIndentGuides != nil {
		s.ShowIndentGuides = *ov.ShowIndentGuides
	}
	if ov.ShowTrailingNewline != nil {
		s.ShowTrailingNewline = *ov.ShowTrailingNewline
	}
	if ov.GutterStyle != nil {
		s.GutterStyle = *ov.GutterStyle
	}
	if ov.SyntaxHighlight != nil {
		s.SyntaxHighlight = cloneBoolPtr(ov.SyntaxHighlight)
	}
	if ov.LinksNative != nil {
		s.LinksNative = cloneBoolPtr(ov.LinksNative)
	}
	if ov.TabBarStyle != nil {
		s.TabBarStyle = *ov.TabBarStyle
	}
	if ov.HighlightSplit != nil {
		s.HighlightSplit = cloneBoolPtr(ov.HighlightSplit)
	}
	s.LanguageOverrides = mergeLanguageOverrides(base.LanguageOverrides, ov.LanguageOverrides)
	if ov.Terminal != nil {
		t := s.Terminal
		p := ov.Terminal
		if p.Shell != nil {
			t.Shell = *p.Shell
		}
		if p.Args != nil {
			t.Args = append([]string(nil), p.Args...)
		}
		if p.PaddingX != nil {
			t.PaddingX = *p.PaddingX
		}
		if p.Scrollback != nil {
			t.Scrollback = *p.Scrollback
		}
		if p.CtrlVPastes != nil {
			t.CtrlVPastes = cloneBoolPtr(p.CtrlVPastes)
		}
		if p.ForwardShortcuts != nil {
			t.ForwardShortcuts = cloneBoolPtr(p.ForwardShortcuts)
		}
		if p.SelectionStyle != nil {
			t.SelectionStyle = *p.SelectionStyle
		}
		if p.ShellIntegration != nil {
			t.ShellIntegration = cloneBoolPtr(p.ShellIntegration)
		}
		s.Terminal = t
	}
	if ov.Keyboard != nil && ov.Keyboard.ModifierKey != nil {
		s.Keyboard.ModifierKey = *ov.Keyboard.ModifierKey
	}
	if ov.Panel != nil {
		if ov.Panel.Position != nil {
			s.Panel.Position = *ov.Panel.Position
		}
		if ov.Panel.RestoreVisibility != nil {
			s.Panel.RestoreVisibility = *ov.Panel.RestoreVisibility
		}
	}
	if ov.Links != nil && ov.Links.Native != nil {
		s.Links.Native = cloneBoolPtr(ov.Links.Native)
	}
	if ov.Autocomplete != nil {
		ac, p := s.Autocomplete, ov.Autocomplete
		if p.AutoSuggest != nil {
			ac.AutoSuggest = cloneBoolPtr(p.AutoSuggest)
		}
		if p.SignatureHelp != nil {
			ac.SignatureHelp = cloneBoolPtr(p.SignatureHelp)
		}
		if p.PathCompletion != nil {
			ac.PathCompletion = cloneBoolPtr(p.PathCompletion)
		}
		if p.Debounce != nil {
			ac.DebounceMs = *p.Debounce
		}
		s.Autocomplete = ac
	}
	if ov.Applications != nil {
		s.Applications = cloneApps(*ov.Applications)
	}
	if ov.Editor != nil {
		e, p := s.Editor, ov.Editor
		if p.DiffMode != nil {
			e.DiffMode = *p.DiffMode
		}
		if p.DiffContext != nil {
			e.DiffContext = *p.DiffContext
		}
		if p.DiffWordWrap != nil {
			e.DiffWordWrap = *p.DiffWordWrap
		}
		if p.DiffHighContrast != nil {
			e.DiffHighContrast = *p.DiffHighContrast
		}
		if p.DiffEmphasizeCollapsedRows != nil {
			e.DiffEmphasizeCollapsedRows = *p.DiffEmphasizeCollapsedRows
		}
		if p.DiffSigns != nil {
			e.DiffSigns = *p.DiffSigns
		}
		if p.DiffSignsColor != nil {
			e.DiffSignsColor = cloneBoolPtr(p.DiffSignsColor)
		}
		if p.DiffGutterHighlight != nil {
			e.DiffGutterHighlight = cloneBoolPtr(p.DiffGutterHighlight)
		}
		if p.DiffColorGutterNumbers != nil {
			e.DiffColorGutterNumbers = *p.DiffColorGutterNumbers
		}
		if p.DiffScrollbarGitMarks != nil {
			e.DiffScrollbarGitMarks = *p.DiffScrollbarGitMarks
		}
		if p.GitGutter != nil {
			e.GitGutter = cloneBoolPtr(p.GitGutter)
		}
		if p.ScrollbarGitMarks != nil {
			e.ScrollbarGitMarks = cloneBoolPtr(p.ScrollbarGitMarks)
		}
		if p.MergeConflictView != nil {
			e.MergeConflictView = *p.MergeConflictView
		}
		if p.MergeToolbarPosition != nil {
			e.MergeToolbarPosition = *p.MergeToolbarPosition
		}
		if p.Grammars != nil {
			// The workspace list replaces editor.grammars from user settings.
			e.Grammars = cloneGrammarConfigs(*p.Grammars)
		}
		s.Editor = e
	}
	if ov.Explorer != nil {
		e, p := s.Explorer, ov.Explorer
		if p.GitStatusColors != nil {
			e.GitStatusColors = cloneBoolPtr(p.GitStatusColors)
		}
		if p.DimStagedGitColors != nil {
			e.DimStagedGitColors = *p.DimStagedGitColors
		}
		if p.ShowHidden != nil {
			e.ShowHidden = cloneBoolPtr(p.ShowHidden)
		}
		if p.ShowGitIgnored != nil {
			e.ShowGitIgnored = cloneBoolPtr(p.ShowGitIgnored)
		}
		if p.AutoReveal != nil {
			e.AutoReveal = cloneBoolPtr(p.AutoReveal)
		}
		if p.CompactFolders != nil {
			e.CompactFolders = cloneBoolPtr(p.CompactFolders)
		}
		if p.UseTrash != nil {
			e.UseTrash = cloneBoolPtr(p.UseTrash)
		}
		s.Explorer = e
	}
	if ov.Git != nil {
		if ov.Git.FileView != nil {
			s.Git.FileView = *ov.Git.FileView
		}
		if ov.Git.PollInterval != nil {
			s.Git.PollInterval = *ov.Git.PollInterval
		}
	}
	if ov.SCM != nil && ov.SCM.Providers != nil {
		s.SCM.Providers = append([]string(nil), (*ov.SCM.Providers)...)
	}
	return s
}

// cloneApps deep-copies an applications slice (nil-safe).
func cloneApps(apps []AppConfig) []AppConfig {
	if apps == nil {
		return nil
	}
	out := make([]AppConfig, len(apps))
	for i, app := range apps {
		out[i] = app
		if app.Args != nil {
			out[i].Args = append([]string(nil), app.Args...)
		}
		if app.PaddingX != nil {
			v := *app.PaddingX
			out[i].PaddingX = &v
		}
		if app.KeepOpen != nil {
			v := *app.KeepOpen
			out[i].KeepOpen = &v
		}
	}
	return out
}

// appsEqual compares two application lists field by field.
func appsEqual(a, b []AppConfig) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := a[i], b[i]
		if x.Name != y.Name || x.Command != y.Command || x.CommandText != y.CommandText ||
			x.Icon != y.Icon || x.OpenWith != y.OpenWith || x.Cwd != y.Cwd ||
			x.Location != y.Location || (x.PaddingX == nil) != (y.PaddingX == nil) ||
			(x.KeepOpen == nil) != (y.KeepOpen == nil) {
			return false
		}
		if (x.PaddingX != nil && *x.PaddingX != *y.PaddingX) || (x.KeepOpen != nil && *x.KeepOpen != *y.KeepOpen) {
			return false
		}
		if len(x.Args) != len(y.Args) {
			return false
		}
		for j := range x.Args {
			if x.Args[j] != y.Args[j] {
				return false
			}
		}
	}
	return true
}

func cloneBoolPtr(p *bool) *bool {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneIntPtr(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneStringMap(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func cloneWrapOverride(ov WrapOverride) WrapOverride {
	return WrapOverride{
		WordWrap:       cloneBoolPtr(ov.WordWrap),
		WordWrapColumn: cloneIntPtr(ov.WordWrapColumn),
		WordWrapBreak:  ov.WordWrapBreak,
	}
}

// mergeLanguageOverrides merges per-language overrides field by field. A
// nil patch entry (JSON null) deletes the language key from the merged
// result. A non-nil patch entry keeps the language key even when the patch is
// empty, so an explicit "markdown": {} keeps the language entry.
func mergeLanguageOverrides(base map[string]WrapOverride, patch map[string]*wrapOverridePatch) map[string]WrapOverride {
	if base == nil && patch == nil {
		return nil
	}
	out := make(map[string]WrapOverride, len(base)+len(patch))
	for lang, ov := range base {
		out[lang] = cloneWrapOverride(ov)
	}
	for lang, p := range patch {
		if p == nil {
			delete(out, lang)
			continue
		}
		ov := out[lang]
		if p.WordWrap != nil {
			ov.WordWrap = cloneBoolPtr(p.WordWrap)
		}
		if p.WordWrapColumn != nil {
			ov.WordWrapColumn = cloneIntPtr(p.WordWrapColumn)
		}
		if p.WordWrapBreak != nil {
			ov.WordWrapBreak = *p.WordWrapBreak
		}
		out[lang] = ov
	}
	return out
}

// workspaceSave is the shape written by SaveScoped. Only keys that differ
// from the user settings are populated; pointers with omitempty keep explicit
// false, zero and empty-string values.
type workspaceSave struct {
	Theme                   *string                  `json:"theme,omitempty"`
	TabSize                 *int                     `json:"tabSize,omitempty"`
	UseTabs                 *bool                    `json:"useTabs,omitempty"`
	ShowExplorer            *bool                    `json:"showExplorer,omitempty"`
	ExplorerWidth           *int                     `json:"explorerWidth,omitempty"`
	LSP                     map[string]string        `json:"lsp,omitempty"`
	LSPServers              *[]LSPServerConfig       `json:"lspServers,omitempty"`
	LSPProviderGracePeriod  *int                     `json:"lspProviderGracePeriod,omitempty"`
	LSPHover                *bool                    `json:"lspHover,omitempty"`
	LSPHoverDelay           *int                     `json:"lspHoverDelay,omitempty"`
	LSPEnabled              *bool                    `json:"lspEnabled,omitempty"`
	LSPSaveOnRename         *bool                    `json:"lspSaveOnRename,omitempty"`
	LSPCodeActionsOnSave    *[]string                `json:"lspCodeActionsOnSave,omitempty"`
	FormatOnSave            *bool                    `json:"formatOnSave,omitempty"`
	Formatters              *[]FormatterConfig       `json:"formatters,omitempty"`
	InlayHints              *bool                    `json:"inlayHints,omitempty"`
	InlayHintsByLanguage    map[string]bool          `json:"inlayHintsByLanguage,omitempty"`
	KeymapPreset            *string                  `json:"keymapPreset,omitempty"`
	WordWrap                *bool                    `json:"wordWrap,omitempty"`
	WordWrapColumn          *int                     `json:"wordWrapColumn,omitempty"`
	WordWrapBreak           *string                  `json:"wordWrapBreak,omitempty"`
	AutoIndent              *bool                    `json:"autoIndent,omitempty"`
	AutoDedent              *bool                    `json:"autoDedent,omitempty"`
	AutoClose               *bool                    `json:"autoClose,omitempty"`
	BracketPairColorization *bool                    `json:"bracketPairColorization,omitempty"`
	FullLineSelection       *bool                    `json:"fullLineSelection,omitempty"`
	RestoreTabs             *bool                    `json:"restoreTabs,omitempty"`
	ShowMenuBar             *bool                    `json:"showMenuBar,omitempty"`
	ShowPanel               *bool                    `json:"showPanel,omitempty"`
	AutoReload              *bool                    `json:"autoReload,omitempty"`
	AutoReloadMaxMB         *int                     `json:"autoReloadMaxMB,omitempty"`
	LargeFileHighlightMB    *int                     `json:"largeFileHighlightMB,omitempty"`
	LargeFileReadOnlyMB     *int                     `json:"largeFileReadOnlyMB,omitempty"`
	ShowLineNumbers         *bool                    `json:"showLineNumbers,omitempty"`
	ShowIndentGuides        *bool                    `json:"showIndentGuides,omitempty"`
	ShowTrailingNewline     *bool                    `json:"showTrailingNewline,omitempty"`
	GutterStyle             *string                  `json:"gutterStyle,omitempty"`
	SyntaxHighlight         *bool                    `json:"syntaxHighlight,omitempty"`
	LinksNative             *bool                    `json:"linksNative,omitempty"`
	TabBarStyle             *string                  `json:"tabBarStyle,omitempty"`
	HighlightSplit          *bool                    `json:"highlightActiveSplit,omitempty"`
	LanguageOverrides       map[string]*WrapOverride `json:"languageOverrides,omitempty"`
	Terminal                *terminalSave            `json:"terminal,omitempty"`
	Keyboard                *keyboardSave            `json:"keyboard,omitempty"`
	Panel                   *panelSave               `json:"panel,omitempty"`
	Links                   *linksSave               `json:"links,omitempty"`
	Autocomplete            *autocompleteSave        `json:"autocomplete,omitempty"`
	Applications            *[]AppConfig             `json:"applications,omitempty"`
}

type autocompleteSave struct {
	AutoSuggest    *bool `json:"autoSuggest,omitempty"`
	SignatureHelp  *bool `json:"signatureHelp,omitempty"`
	PathCompletion *bool `json:"pathCompletion,omitempty"`
	Debounce       *int  `json:"debounce,omitempty"`
}

type keyboardSave struct {
	ModifierKey *string `json:"modifierKey,omitempty"`
}

type panelSave struct {
	Position          *string `json:"position,omitempty"`
	RestoreVisibility *bool   `json:"restoreVisibility,omitempty"`
}

type linksSave struct {
	Native *bool `json:"native,omitempty"`
}

func keyboardDiff(v, base KeyboardSettings) *keyboardSave {
	if v.ModifierKey == base.ModifierKey {
		return nil
	}
	s := v.ModifierKey
	return &keyboardSave{ModifierKey: &s}
}

func panelDiff(v, base PanelSettings) *panelSave {
	out := &panelSave{}
	changed := false
	if v.Position != base.Position {
		s := v.Position
		out.Position = &s
		changed = true
	}
	if v.RestoreVisibility != base.RestoreVisibility {
		b := v.RestoreVisibility
		out.RestoreVisibility = &b
		changed = true
	}
	if !changed {
		return nil
	}
	return out
}

func autocompleteDiff(v, base AutocompleteSettings) *autocompleteSave {
	out := &autocompleteSave{}
	changed := false
	if p := ptrBoolDiff(v.AutoSuggest, base.AutoSuggest); p != nil {
		out.AutoSuggest = p
		changed = true
	}
	if p := ptrBoolDiff(v.SignatureHelp, base.SignatureHelp); p != nil {
		out.SignatureHelp = p
		changed = true
	}
	if p := ptrBoolDiff(v.PathCompletion, base.PathCompletion); p != nil {
		out.PathCompletion = p
		changed = true
	}
	if v.DebounceMs != base.DebounceMs {
		n := v.DebounceMs
		out.Debounce = &n
		changed = true
	}
	if !changed {
		return nil
	}
	return out
}

func linksDiff(v, base LinksSettings) *linksSave {
	var out linksSave
	changed := false
	if v.Native != nil {
		if base.Native == nil || *base.Native != *v.Native {
			b := *v.Native
			out.Native = &b
			changed = true
		}
	} else if base.Native != nil {
		// Explicitly clearing the nested key inherits the legacy flat value;
		// browsers/workspace overlays cannot delete a key, so write the
		// inherited value when the flat setting is disabled.
		if *base.Native {
			b := false
			out.Native = &b
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return &out
}

func appsDiff(v, base []AppConfig) *[]AppConfig {
	if appsEqual(v, base) {
		return nil
	}
	copied := cloneApps(v)
	if copied == nil {
		copied = []AppConfig{}
	}
	return &copied
}

// terminalSave is the diff shape written for the workspace terminal block.
type terminalSave struct {
	Shell            *string  `json:"shell,omitempty"`
	Args             []string `json:"args,omitempty"`
	PaddingX         *int     `json:"padding_x,omitempty"`
	Scrollback       *int     `json:"scrollback,omitempty"`
	CtrlVPastes      *bool    `json:"ctrlVPastes,omitempty"`
	ForwardShortcuts *bool    `json:"forwardShortcuts,omitempty"`
	SelectionStyle   *string  `json:"selectionStyle,omitempty"`
	ShellIntegration *bool    `json:"shellIntegration,omitempty"`
}

func boolDiff(v, base bool) *bool {
	if v == base {
		return nil
	}
	b := v
	return &b
}

func intDiff(v, base int) *int {
	if v == base {
		return nil
	}
	b := v
	return &b
}

func stringDiff(v, base string) *string {
	if v == base {
		return nil
	}
	b := v
	return &b
}

// ptrBoolDiff treats a nil overlay pointer as "inherit". A non-nil value is
// written when the base is nil or holds a different value.
func ptrBoolDiff(v, base *bool) *bool {
	if v == nil {
		return nil
	}
	if base != nil && *base == *v {
		return nil
	}
	b := *v
	return &b
}

// lspDiff returns the LSP entries that are new or differ from base, plus an
// empty-string deletion marker for every base entry missing from v.
func lspDiff(v, base map[string]string) map[string]string {
	var out map[string]string
	set := func(k, val string) {
		if out == nil {
			out = make(map[string]string)
		}
		out[k] = val
	}
	for k, val := range v {
		bv, ok := base[k]
		if val == "" {
			// Empty string is the deletion marker: only emit it when it
			// actually removes a non-empty base entry.
			if ok && bv != "" {
				set(k, "")
			}
			continue
		}
		if !ok || bv != val {
			set(k, val)
		}
	}
	for k := range base {
		if _, ok := v[k]; !ok {
			set(k, "")
		}
	}
	return out
}

// languageOverridesDiff returns the full language entries from v that are
// absent from base or differ from base's entry, and a nil entry for every
// base language missing from v (JSON null deletes it in the overlay).
func languageOverridesDiff(v, base map[string]WrapOverride) map[string]*WrapOverride {
	var out map[string]*WrapOverride
	set := func(lang string, ov *WrapOverride) {
		if out == nil {
			out = make(map[string]*WrapOverride)
		}
		out[lang] = ov
	}
	for lang, ov := range v {
		if baseOv, ok := base[lang]; ok && reflect.DeepEqual(ov, baseOv) {
			continue
		}
		cloned := cloneWrapOverride(ov)
		set(lang, &cloned)
	}
	for lang := range base {
		if _, ok := v[lang]; !ok {
			set(lang, nil)
		}
	}
	return out
}

// lspServersDiff writes the full server list when it differs from base, using
// an explicit empty array to clear a user-level list from a workspace.
func lspServersDiff(v, base []LSPServerConfig) *[]LSPServerConfig {
	if reflect.DeepEqual(v, base) {
		return nil
	}
	out := cloneLSPServers(v)
	if out == nil {
		out = []LSPServerConfig{}
	}
	return &out
}

func stringSliceDiff(v, base []string) *[]string {
	if reflect.DeepEqual(v, base) {
		return nil
	}
	out := append([]string(nil), v...)
	if out == nil {
		out = []string{}
	}
	return &out
}

func formattersDiff(v, base []FormatterConfig) *[]FormatterConfig {
	if reflect.DeepEqual(v, base) {
		return nil
	}
	out := cloneFormatters(v)
	if out == nil {
		out = []FormatterConfig{}
	}
	return &out
}

func inlayHintsByLanguageDiff(v, base map[string]bool) map[string]bool {
	var out map[string]bool
	set := func(lang string, on bool) {
		if out == nil {
			out = make(map[string]bool)
		}
		out[lang] = on
	}
	for lang, on := range v {
		if bv, ok := base[lang]; ok && bv == on {
			continue
		}
		set(lang, on)
	}
	for lang, bv := range base {
		if _, ok := v[lang]; !ok {
			// A false entry in the workspace map overrides an inherited true
			// value; true entries from base can only be neutralized this way.
			if bv {
				set(lang, false)
			}
		}
	}
	return out
}

func diffWorkspace(s, base Settings) workspaceSave {
	return workspaceSave{
		Theme:                   stringDiff(s.Theme, base.Theme),
		TabSize:                 intDiff(s.TabSize, base.TabSize),
		UseTabs:                 boolDiff(s.UseTabs, base.UseTabs),
		ShowExplorer:            boolDiff(s.ShowExplorer, base.ShowExplorer),
		ExplorerWidth:           intDiff(s.ExplorerWidth, base.ExplorerWidth),
		LSP:                     lspDiff(s.LSP, base.LSP),
		LSPServers:              lspServersDiff(s.LSPServers, base.LSPServers),
		LSPProviderGracePeriod:  intDiff(s.LSPProviderGracePeriod, base.LSPProviderGracePeriod),
		LSPHover:                ptrBoolDiff(s.LSPHover, base.LSPHover),
		LSPHoverDelay:           intDiff(s.LSPHoverDelay, base.LSPHoverDelay),
		LSPEnabled:              ptrBoolDiff(s.LSPEnabled, base.LSPEnabled),
		LSPSaveOnRename:         ptrBoolDiff(s.LSPSaveOnRename, base.LSPSaveOnRename),
		LSPCodeActionsOnSave:    stringSliceDiff(s.LSPCodeActionsOnSave, base.LSPCodeActionsOnSave),
		FormatOnSave:            boolDiff(s.FormatOnSave, base.FormatOnSave),
		Formatters:              formattersDiff(s.Formatters, base.Formatters),
		InlayHints:              boolDiff(s.InlayHints, base.InlayHints),
		InlayHintsByLanguage:    inlayHintsByLanguageDiff(s.InlayHintsByLanguage, base.InlayHintsByLanguage),
		KeymapPreset:            stringDiff(s.KeymapPreset, base.KeymapPreset),
		WordWrap:                boolDiff(s.WordWrap, base.WordWrap),
		WordWrapColumn:          intDiff(s.WordWrapColumn, base.WordWrapColumn),
		WordWrapBreak:           stringDiff(s.WordWrapBreak, base.WordWrapBreak),
		AutoIndent:              ptrBoolDiff(s.AutoIndent, base.AutoIndent),
		AutoDedent:              ptrBoolDiff(s.AutoDedent, base.AutoDedent),
		AutoClose:               ptrBoolDiff(s.AutoClose, base.AutoClose),
		BracketPairColorization: boolDiff(s.BracketPairColorization, base.BracketPairColorization),
		FullLineSelection:       boolDiff(s.FullLineSelection, base.FullLineSelection),
		RestoreTabs:             boolDiff(s.RestoreTabs, base.RestoreTabs),
		ShowMenuBar:             ptrBoolDiff(s.ShowMenuBar, base.ShowMenuBar),
		ShowPanel:               boolDiff(s.ShowPanel, base.ShowPanel),
		AutoReload:              ptrBoolDiff(s.AutoReload, base.AutoReload),
		AutoReloadMaxMB:         intDiff(s.AutoReloadMaxMB, base.AutoReloadMaxMB),
		LargeFileHighlightMB:    intDiff(s.LargeFileHighlightMB, base.LargeFileHighlightMB),
		LargeFileReadOnlyMB:     intDiff(s.LargeFileReadOnlyMB, base.LargeFileReadOnlyMB),
		ShowLineNumbers:         boolDiff(s.ShowLineNumbers, base.ShowLineNumbers),
		ShowIndentGuides:        boolDiff(s.ShowIndentGuides, base.ShowIndentGuides),
		ShowTrailingNewline:     boolDiff(s.ShowTrailingNewline, base.ShowTrailingNewline),
		GutterStyle:             stringDiff(s.GutterStyle, base.GutterStyle),
		SyntaxHighlight:         ptrBoolDiff(s.SyntaxHighlight, base.SyntaxHighlight),
		LinksNative:             ptrBoolDiff(s.LinksNative, base.LinksNative),
		TabBarStyle:             stringDiff(s.TabBarStyle, base.TabBarStyle),
		HighlightSplit:          ptrBoolDiff(s.HighlightSplit, base.HighlightSplit),
		LanguageOverrides:       languageOverridesDiff(s.LanguageOverrides, base.LanguageOverrides),
		Terminal:                terminalDiff(s.Terminal, base.Terminal),
		Keyboard:                keyboardDiff(s.Keyboard, base.Keyboard),
		Panel:                   panelDiff(s.Panel, base.Panel),
		Links:                   linksDiff(s.Links, base.Links),
		Autocomplete:            autocompleteDiff(s.Autocomplete, base.Autocomplete),
		Applications:            appsDiff(s.Applications, base.Applications),
	}
}

// terminalDiff returns the terminal fields that differ from base, or nil when
// the whole block is unchanged.
func terminalDiff(v, base TerminalSettings) *terminalSave {
	out := &terminalSave{}
	changed := false
	if v.Shell != base.Shell {
		s := v.Shell
		out.Shell = &s
		changed = true
	}
	if len(v.Args) != len(base.Args) {
		out.Args = append([]string(nil), v.Args...)
		changed = true
	} else {
		for i := range v.Args {
			if v.Args[i] != base.Args[i] {
				out.Args = append([]string(nil), v.Args...)
				changed = true
				break
			}
		}
	}
	if v.PaddingX != base.PaddingX {
		n := v.PaddingX
		out.PaddingX = &n
		changed = true
	}
	if v.Scrollback != base.Scrollback {
		n := v.Scrollback
		out.Scrollback = &n
		changed = true
	}
	if p := ptrBoolDiff(v.CtrlVPastes, base.CtrlVPastes); p != nil {
		out.CtrlVPastes = p
		changed = true
	}
	if p := ptrBoolDiff(v.ForwardShortcuts, base.ForwardShortcuts); p != nil {
		out.ForwardShortcuts = p
		changed = true
	}
	if v.SelectionStyle != base.SelectionStyle {
		s := v.SelectionStyle
		out.SelectionStyle = &s
		changed = true
	}
	if p := ptrBoolDiff(v.ShellIntegration, base.ShellIntegration); p != nil {
		out.ShellIntegration = p
		changed = true
	}
	if !changed {
		return nil
	}
	return out
}

// SaveScoped writes the keys of s that differ from the user settings into the
// workspace overlay at .oen/settings.json under root. The file is plain JSON
// with two-space indentation and a trailing newline; the parent directory is
// created when needed. If nothing differs, any existing workspace file is
// removed. Pointer bools with a nil value are treated as "inherit" and are
// never written.
func SaveScoped(root string, s Settings) error {
	if root == "" {
		return errors.New("config: empty workspace root")
	}
	base := Load()
	ov := diffWorkspace(s, base)
	path := WorkspacePath(root)
	if reflect.DeepEqual(ov, workspaceSave{}) {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	data, err := json.MarshalIndent(ov, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".oen-workspace-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// RemoveWorkspace deletes the workspace settings overlay for root. A missing
// file is not an error.
func RemoveWorkspace(root string) error {
	if root == "" {
		return errors.New("config: empty workspace root")
	}
	if err := os.Remove(WorkspacePath(root)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// LoadStatus describes the outcome of reading the user settings file.
type LoadStatus struct {
	Missing bool
	Corrupt bool
	Backup  string // path of the backup copy when Corrupt
	Error   string
}

// LoadWithStatus reads the user settings file, backing up a malformed file to
// settings.json.bak beside it (overwriting an older backup) before returning
// defaults. Comments and trailing commas are accepted.
func LoadWithStatus() (Settings, LoadStatus) {
	s := Default()
	data, err := os.ReadFile(Path())
	if err != nil {
		if os.IsNotExist(err) {
			return s, LoadStatus{Missing: true}
		}
		return s, LoadStatus{Error: err.Error()}
	}
	if err := json.Unmarshal(stripJSONC(data), &s); err != nil {
		status := LoadStatus{Corrupt: true, Error: err.Error()}
		backup := filepath.Join(filepath.Dir(Path()), "settings.json.bak")
		if werr := os.WriteFile(backup, data, 0o644); werr != nil {
			status.Error = err.Error() + "; backup failed: " + werr.Error()
		} else {
			status.Backup = backup
		}
		return Default(), status
	}
	s.normalize()
	return s, LoadStatus{}
}
