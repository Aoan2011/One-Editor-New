package config

import (
	"path/filepath"
	"strings"
)

// FormatterConfig describes an external formatter for one language and/or a
// set of file extensions. The command receives the buffer text on stdin and
// must print the formatted document to stdout. Arguments may contain {file}
// (absolute path), {dir} (containing directory) and {workspace} placeholders.
type FormatterConfig struct {
	Language   string   `json:"language,omitempty"`
	Extensions []string `json:"extensions,omitempty"`
	Command    string   `json:"command"`
	Args       []string `json:"args,omitempty"`
	Env        []string `json:"env,omitempty"`
}

// CloneFormatterConfig returns a deep-enough copy for overlay/save use.
func CloneFormatterConfig(f FormatterConfig) FormatterConfig {
	out := f
	if f.Extensions != nil {
		out.Extensions = append([]string(nil), f.Extensions...)
	}
	if f.Args != nil {
		out.Args = append([]string(nil), f.Args...)
	}
	if f.Env != nil {
		out.Env = append([]string(nil), f.Env...)
	}
	return out
}

func cloneFormatters(in []FormatterConfig) []FormatterConfig {
	if in == nil {
		return nil
	}
	out := make([]FormatterConfig, len(in))
	for i, f := range in {
		out[i] = CloneFormatterConfig(f)
	}
	return out
}

func normalizeFormatters(in []FormatterConfig) []FormatterConfig {
	if len(in) == 0 {
		if in == nil {
			return nil
		}
		return []FormatterConfig{}
	}
	out := make([]FormatterConfig, 0, len(in))
	for _, raw := range in {
		f := CloneFormatterConfig(raw)
		f.Language = strings.ToLower(strings.TrimSpace(f.Language))
		f.Command = strings.TrimSpace(f.Command)
		if f.Command == "" {
			continue
		}
		if len(f.Extensions) > 0 {
			exts := make([]string, 0, len(f.Extensions))
			seen := map[string]bool{}
			for _, e := range f.Extensions {
				e = strings.ToLower(strings.TrimSpace(e))
				if e == "" {
					continue
				}
				if !strings.HasPrefix(e, ".") {
					e = "." + e
				}
				if seen[e] {
					continue
				}
				seen[e] = true
				exts = append(exts, e)
			}
			f.Extensions = exts
		}
		out = append(out, f)
	}
	return out
}

// Matches reports whether f applies to lang/path. A language match wins; a
// formatter with neither language nor extensions never matches.
func (f FormatterConfig) Matches(lang, path string) bool {
	if l := strings.ToLower(strings.TrimSpace(f.Language)); l != "" && l == strings.ToLower(strings.TrimSpace(lang)) {
		return true
	}
	if len(f.Extensions) > 0 {
		ext := strings.ToLower(filepath.Ext(path))
		if ext != "" {
			for _, e := range f.Extensions {
				e = strings.ToLower(strings.TrimSpace(e))
				if e != "" && !strings.HasPrefix(e, ".") {
					e = "." + e
				}
				if e == ext {
					return true
				}
			}
		}
	}
	return false
}

// FormatterFor returns the first configured external formatter matching lang
// or path.
func (s Settings) FormatterFor(lang, path string) (FormatterConfig, bool) {
	for _, f := range s.Formatters {
		if f.Matches(lang, path) {
			return CloneFormatterConfig(f), true
		}
	}
	return FormatterConfig{}, false
}

// normalizeCodeActionKinds trims kinds, drops empties and duplicates while
// preserving order.
func normalizeCodeActionKinds(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, k := range in {
		k = strings.TrimSpace(k)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// LSPEnabledOn reports whether language servers are started (default on).
func (s Settings) LSPEnabledOn() bool { return s.LSPEnabled == nil || *s.LSPEnabled }

// LSPSaveOnRenameOn reports whether open tabs touched by a rename are saved
// after the workspace edit is applied (default off; unopened files are always
// written to disk).
func (s Settings) LSPSaveOnRenameOn() bool {
	return s.LSPSaveOnRename != nil && *s.LSPSaveOnRename
}

// CodeActionsOnSaveKinds returns a copy of the configured save action kinds.
func (s Settings) CodeActionsOnSaveKinds() []string {
	if len(s.LSPCodeActionsOnSave) == 0 {
		return nil
	}
	return append([]string(nil), s.LSPCodeActionsOnSave...)
}

// InlayHintsOn reports whether inlay hints are enabled for lang. Per-language
// entries override the global inlayHints switch (default off).
func (s Settings) InlayHintsOn(lang string) bool {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if s.InlayHintsByLanguage != nil {
		if v, ok := s.InlayHintsByLanguage[lang]; ok {
			return v
		}
	}
	return s.InlayHints
}

// InlayHintsForServer resolves inlay hints for one server id. An explicit
// per-server inlayHints value overrides the global/per-language settings.
func (s Settings) InlayHintsForServer(lang, id string) bool {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if id != "" {
		for _, srv := range s.ServersForLanguage(lang) {
			if srv.ID == id && srv.InlayHints != nil {
				return *srv.InlayHints
			}
		}
	}
	return s.InlayHintsOn(lang)
}
