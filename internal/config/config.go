// Package config loads the small settings file of one-editor-new.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/theme"
)

// Settings mirrors ~/.config/one-editor-new/settings.json. Missing keys keep
// their defaults.
type Settings struct {
	Theme         string `json:"theme"`
	TabSize       int    `json:"tabSize"`
	UseTabs       bool   `json:"useTabs"`
	ShowExplorer  bool   `json:"showExplorer"`
	ExplorerWidth int    `json:"explorerWidth"`
	// LSP maps a language id to the server command line, e.g. "go": "gopls".
	LSP map[string]string `json:"lsp,omitempty"`

	// KeymapPreset selects the default keybinding table: "vscode" or "ttt".
	KeymapPreset string `json:"keymapPreset"`
	// Soft wrapping (T1-12).
	WordWrap       bool   `json:"wordWrap"`
	WordWrapColumn int    `json:"wordWrapColumn"`
	WordWrapBreak  string `json:"wordWrapBreak"`
	// Auto editing toggles default to true when omitted.
	AutoIndent *bool `json:"autoIndent,omitempty"`
	AutoDedent *bool `json:"autoDedent,omitempty"`
	AutoClose  *bool `json:"autoClose,omitempty"`
	// Appearance / behaviour toggles.
	BracketPairColorization bool  `json:"bracketPairColorization"`
	FullLineSelection       bool  `json:"fullLineSelection"`
	RestoreTabs             bool  `json:"restoreTabs"`
	ShowMenuBar             *bool `json:"showMenuBar,omitempty"`
	ShowPanel               bool  `json:"showPanel"`
	// External file reload (T1-16).
	AutoReload      *bool `json:"autoReload,omitempty"`
	AutoReloadMaxMB int   `json:"autoReloadMaxMB"`
	// Large file safeguards (T1-20), in MiB.
	LargeFileHighlightMB int `json:"largeFileHighlightMB"`
	LargeFileReadOnlyMB  int `json:"largeFileReadOnlyMB"`
	// Editor paragraph styling.
	ShowLineNumbers     bool `json:"showLineNumbers"`
	ShowIndentGuides    bool `json:"showIndentGuides"`
	ShowTrailingNewline bool `json:"showTrailingNewline"`
	// GutterStyle selects the gutter layout: "minimal", "compact" or
	// "extended" (ttt editor.gutterStyle).
	GutterStyle string `json:"gutterStyle"`
	// SyntaxHighlight toggles syntax highlighting (default true when omitted).
	SyntaxHighlight *bool `json:"syntaxHighlight,omitempty"`
	// LinksNative emits OSC 8 hyperlinks for web URLs so the outer terminal
	// handles hover/click (ttt links.native). File references still open in
	// the editor.
	LinksNative *bool  `json:"linksNative,omitempty"`
	TabBarStyle string `json:"tabBarStyle"`
	// HighlightSplit outlines the focused editor group when splits are shown.
	HighlightSplit *bool `json:"highlightActiveSplit,omitempty"`
	// LanguageOverrides holds per-language soft-wrap overrides keyed by
	// language id (for example "markdown" or "typescript").
	LanguageOverrides map[string]WrapOverride `json:"languageOverrides,omitempty"`
	// Terminal configures the integrated terminal (ttt terminal.* settings).
	Terminal TerminalSettings `json:"terminal"`
}

// TerminalSettings mirrors the ttt terminal.* settings.
type TerminalSettings struct {
	Shell            string   `json:"shell,omitempty"`
	Args             []string `json:"args,omitempty"`
	PaddingX         int      `json:"padding_x"`
	Scrollback       int      `json:"scrollback"`
	CtrlVPastes      *bool    `json:"ctrlVPastes,omitempty"`
	ForwardShortcuts *bool    `json:"forwardShortcuts,omitempty"`
	SelectionStyle   string   `json:"selectionStyle"`
	ShellIntegration *bool    `json:"shellIntegration,omitempty"`
}

// DefaultTerminalSettings returns the built-in terminal configuration.
func DefaultTerminalSettings() TerminalSettings {
	return TerminalSettings{
		PaddingX:       1,
		Scrollback:     1000,
		SelectionStyle: "background",
	}
}

// CtrlVPastesOn reports whether Ctrl+V pastes into the terminal (default on).
func (t TerminalSettings) CtrlVPastesOn() bool { return t.CtrlVPastes == nil || *t.CtrlVPastes }

// ForwardShortcutsOn reports whether reserved shortcuts are forwarded to the
// terminal (default off: global shortcuts keep priority).
func (t TerminalSettings) ForwardShortcutsOn() bool {
	return t.ForwardShortcuts != nil && *t.ForwardShortcuts
}

// ShellIntegrationOn reports whether shell prompt integration is enabled
// (default on).
func (t TerminalSettings) ShellIntegrationOn() bool {
	return t.ShellIntegration == nil || *t.ShellIntegration
}

// Default returns the built-in settings.
func Default() Settings {
	return Settings{
		Theme:                "lazyvim",
		TabSize:              4,
		UseTabs:              false,
		ShowExplorer:         true,
		ExplorerWidth:        28,
		KeymapPreset:         "vscode",
		WordWrapBreak:        "word",
		AutoReloadMaxMB:      64,
		LargeFileHighlightMB: 2,
		LargeFileReadOnlyMB:  10,
		ShowLineNumbers:      true,
		ShowIndentGuides:     true,
		ShowTrailingNewline:  true,
		GutterStyle:          "compact",
		TabBarStyle:          "extended",
		Terminal:             DefaultTerminalSettings(),
		LSP: map[string]string{
			"go":         "gopls",
			"typescript": "typescript-language-server --stdio",
			"tsx":        "typescript-language-server --stdio",
			"javascript": "typescript-language-server --stdio",
			"jsx":        "typescript-language-server --stdio",
			"python":     "pyright-langserver --stdio",
		},
	}
}

// Path returns the settings file path.
func Path() string { return filepath.Join(theme.Dir(), "settings.json") }

// Save writes settings to path atomically with stable indentation.
func Save(s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(Path())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".oen-settings-*")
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
	if err := os.Rename(name, Path()); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// Load reads settings.json over the defaults. A missing or unreadable file
// yields defaults; malformed JSON also yields defaults.
func Load() Settings {
	s := Default()
	data, err := os.ReadFile(Path())
	if err != nil {
		return s
	}
	data = stripJSONC(data)
	if err := json.Unmarshal(data, &s); err != nil {
		return Default()
	}
	s.normalize()
	return s
}

func (s *Settings) normalize() {
	if s.Theme == "" {
		s.Theme = "lazyvim"
	}
	if s.TabSize < 1 || s.TabSize > 16 {
		s.TabSize = 4
	}
	if s.ExplorerWidth < 16 {
		s.ExplorerWidth = 28
	}
	if s.ExplorerWidth > 80 {
		s.ExplorerWidth = 80
	}
	if s.LSP == nil {
		s.LSP = Default().LSP
	}
	if s.KeymapPreset == "" {
		s.KeymapPreset = "vscode"
	}
	if s.WordWrapBreak != "character" {
		s.WordWrapBreak = "word"
	}
	if s.WordWrapColumn < 0 {
		s.WordWrapColumn = 0
	}
	if s.AutoReloadMaxMB < 0 {
		s.AutoReloadMaxMB = 0
	}
	if s.LargeFileHighlightMB < 0 {
		s.LargeFileHighlightMB = 0
	}
	if s.LargeFileReadOnlyMB < 0 {
		s.LargeFileReadOnlyMB = 0
	}
	if s.TabBarStyle == "" {
		s.TabBarStyle = "extended"
	}
	switch s.GutterStyle {
	case "minimal", "compact", "extended":
	default:
		s.GutterStyle = "compact"
	}
	if s.Terminal.PaddingX < 0 {
		s.Terminal.PaddingX = 0
	}
	if s.Terminal.Scrollback < 0 {
		s.Terminal.Scrollback = 0
	}
	if s.Terminal.SelectionStyle != "invert" {
		s.Terminal.SelectionStyle = "background"
	}
}

// SyntaxHighlightOn reports whether syntax highlighting is enabled.
func (s Settings) SyntaxHighlightOn() bool { return s.SyntaxHighlight == nil || *s.SyntaxHighlight }

// LinksNativeOn reports whether web URLs are exposed as OSC 8 terminal links.
func (s Settings) LinksNativeOn() bool { return s.LinksNative != nil && *s.LinksNative }

// AutoIndentOn reports whether Enter should keep indentation.
func (s Settings) AutoIndentOn() bool { return s.AutoIndent == nil || *s.AutoIndent }

// AutoDedentOn reports whether typing a closing bracket dedents.
func (s Settings) AutoDedentOn() bool { return s.AutoDedent == nil || *s.AutoDedent }

// AutoCloseOn reports whether brackets and quotes pair up.
func (s Settings) AutoCloseOn() bool { return s.AutoClose == nil || *s.AutoClose }

// AutoReloadOn reports whether externally changed files reload automatically.
func (s Settings) AutoReloadOn() bool { return s.AutoReload == nil || *s.AutoReload }

// HighlightActiveSplit reports whether the focused group gets a border.
func (s Settings) HighlightActiveSplit() bool {
	return s.HighlightSplit == nil || *s.HighlightSplit
}

// MenuBarVisible reports whether the menu bar is shown. It is hidden by
// default so the bufferline stays on row 0; Alt+Shift+M or the settings
// palette shows it.
func (s Settings) MenuBarVisible() bool { return s.ShowMenuBar != nil && *s.ShowMenuBar }

// WrapOverride overrides soft-wrap fields for one language id. Each field
// resolves independently: language override, then global setting, then the
// built-in default (off for wrapping, 0 for the column, "word" for the break).
type WrapOverride struct {
	WordWrap       *bool  `json:"wordWrap,omitempty"`
	WordWrapColumn *int   `json:"wordWrapColumn,omitempty"`
	WordWrapBreak  string `json:"wordWrapBreak,omitempty"`
}

// WordWrapFor resolves the effective soft-wrap settings for a language id.
// Markdown wraps by default unless a language override disables it.
func (s Settings) WordWrapFor(lang string) (on bool, column int, brk string) {
	on = s.WordWrap
	if lang == "markdown" {
		on = true
	}
	column = s.WordWrapColumn
	brk = s.WordWrapBreak
	if brk == "" {
		brk = "word"
	}
	if langs := s.LanguageOverrides; langs != nil {
		if ov, ok := langs[lang]; ok {
			if ov.WordWrap != nil {
				on = *ov.WordWrap
			}
			if ov.WordWrapColumn != nil {
				column = *ov.WordWrapColumn
			}
			if ov.WordWrapBreak != "" {
				brk = ov.WordWrapBreak
			}
		}
	}
	if column < 0 {
		column = 0
	}
	if brk != "character" {
		brk = "word"
	}
	return on, column, brk
}

// stripJSONC removes // and /* */ comments and trailing commas so settings
// files can be commented like settings.jsonc.
func stripJSONC(data []byte) []byte {
	var out []byte
	inString := false
	escaped := false
	for i := 0; i < len(data); i++ {
		ch := data[i]
		if inString {
			out = append(out, ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			out = append(out, ch)
			continue
		}
		if ch == '/' && i+1 < len(data) && data[i+1] == '/' {
			for i < len(data) && data[i] != '\n' {
				i++
			}
			out = append(out, '\n')
			continue
		}
		if ch == '/' && i+1 < len(data) && data[i+1] == '*' {
			i += 2
			for i+1 < len(data) && !(data[i] == '*' && data[i+1] == '/') {
				i++
			}
			i++
			continue
		}
		out = append(out, ch)
	}
	// Drop trailing commas before } or ] (whitespace allowed in between).
	var cleaned strings.Builder
	for i := 0; i < len(out); i++ {
		if out[i] == ',' {
			j := i + 1
			for j < len(out) && (out[j] == ' ' || out[j] == '\t' || out[j] == '\n' || out[j] == '\r') {
				j++
			}
			if j < len(out) && (out[j] == '}' || out[j] == ']') {
				continue
			}
		}
		cleaned.WriteByte(out[i])
	}
	return []byte(cleaned.String())
}
