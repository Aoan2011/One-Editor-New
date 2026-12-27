package config

import "time"

// AutocompleteSettings mirrors the ttt "autocomplete" settings block.
// Booleans default to true when omitted; DebounceMs defaults to 150ms.
type AutocompleteSettings struct {
	// AutoSuggest opens completion automatically while typing identifiers.
	AutoSuggest *bool `json:"autoSuggest,omitempty"`
	// SignatureHelp shows the parameter signature popup after "(" and ",".
	SignatureHelp *bool `json:"signatureHelp,omitempty"`
	// PathCompletion suggests filesystem entries for ./ ../ ~/ and absolute
	// path prefixes.
	PathCompletion *bool `json:"pathCompletion,omitempty"`
	// DebounceMs delays LSP completion/sync requests after typing (default 150).
	DebounceMs int `json:"debounce,omitempty"`
}

// DefaultAutocompleteSettings returns the built-in autocomplete defaults.
func DefaultAutocompleteSettings() AutocompleteSettings {
	t := true
	return AutocompleteSettings{
		AutoSuggest:    &t,
		SignatureHelp:  &t,
		PathCompletion: &t,
		DebounceMs:     150,
	}
}

// AutoSuggestOn reports whether auto-suggest is enabled (default true).
func (a AutocompleteSettings) AutoSuggestOn() bool { return a.AutoSuggest == nil || *a.AutoSuggest }

// SignatureHelpOn reports whether signature help is enabled (default true).
func (a AutocompleteSettings) SignatureHelpOn() bool {
	return a.SignatureHelp == nil || *a.SignatureHelp
}

// PathCompletionOn reports whether path completion is enabled (default true).
func (a AutocompleteSettings) PathCompletionOn() bool {
	return a.PathCompletion == nil || *a.PathCompletion
}

// Debounce returns the configured completion/sync debounce delay, clamped to
// [10ms, 2000ms] with a 150ms default.
func (a AutocompleteSettings) Debounce() time.Duration {
	n := a.DebounceMs
	if n <= 0 {
		n = 150
	}
	if n < 10 {
		n = 10
	}
	if n > 2000 {
		n = 2000
	}
	return time.Duration(n) * time.Millisecond
}

func normalizeAutocomplete(a *AutocompleteSettings) {
	if a.DebounceMs <= 0 {
		a.DebounceMs = 150
	}
	if a.DebounceMs < 10 {
		a.DebounceMs = 10
	}
	if a.DebounceMs > 2000 {
		a.DebounceMs = 2000
	}
}
