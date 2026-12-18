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
}

// Default returns the built-in settings.
func Default() Settings {
	return Settings{
		Theme:         "lazyvim",
		TabSize:       4,
		UseTabs:       false,
		ShowExplorer:  true,
		ExplorerWidth: 28,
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
