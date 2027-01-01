package config

import (
	"strconv"
	"strings"
)

// DefaultLSPProviderGracePeriod is how long (in milliseconds) a request waits
// for the primary language server before falling back to secondary servers.
const DefaultLSPProviderGracePeriod = 500

// MaxLSPProviderGracePeriod bounds lspProviderGracePeriod.
const MaxLSPProviderGracePeriod = 10000

// DefaultLSPHoverDelay is how long (in milliseconds) the pointer rests over a
// symbol before a mouse hover request is sent.
const DefaultLSPHoverDelay = 300

// MaxLSPHoverDelay bounds lspHoverDelay.
const MaxLSPHoverDelay = 5000

// LSPServerConfig describes one additional language server process. The
// legacy lsp map still maps a language id to a single command; entries here
// add secondary servers or override the primary server for one or more
// languages. Order controls provider query order (lower runs first) and
// Primary marks the server that owns edits.
type LSPServerConfig struct {
	ID                    string         `json:"id,omitempty"`
	Command               string         `json:"command"`
	Languages             []string       `json:"languages,omitempty"`
	Order                 int            `json:"order,omitempty"`
	Primary               bool           `json:"primary,omitempty"`
	RootMarkers           []string       `json:"rootMarkers,omitempty"`
	InitializationOptions map[string]any `json:"initializationOptions,omitempty"`
	// Settings is sent via workspace/didChangeConfiguration after initialize
	// and returned for matching workspace/configuration sections.
	Settings map[string]any `json:"settings,omitempty"`
	Env      []string       `json:"env,omitempty"`
	// InlayHints overrides the global/per-language inlay hint switch for this
	// server when non-nil.
	InlayHints *bool `json:"inlayHints,omitempty"`
}

// CloneLSPServerConfig returns a deep-enough copy for overlay/save use.
func CloneLSPServerConfig(c LSPServerConfig) LSPServerConfig {
	out := c
	if c.Languages != nil {
		out.Languages = append([]string(nil), c.Languages...)
	}
	if c.RootMarkers != nil {
		out.RootMarkers = append([]string(nil), c.RootMarkers...)
	}
	if c.Env != nil {
		out.Env = append([]string(nil), c.Env...)
	}
	if c.InitializationOptions != nil {
		out.InitializationOptions = cloneAnyMap(c.InitializationOptions)
	}
	if c.Settings != nil {
		out.Settings = cloneAnyMap(c.Settings)
	}
	if c.InlayHints != nil {
		v := *c.InlayHints
		out.InlayHints = &v
	}
	return out
}

// cloneAnyMap copies a JSON-like map deeply enough that workspace/save diffs
// and server start options cannot alias nested maps or slices.
func cloneAnyMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = cloneAny(v)
	}
	return out
}

func cloneAny(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return cloneAnyMap(x)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = cloneAny(item)
		}
		return out
	default:
		return v
	}
}

func cloneLSPServers(in []LSPServerConfig) []LSPServerConfig {
	if in == nil {
		return nil
	}
	out := make([]LSPServerConfig, len(in))
	for i, s := range in {
		out[i] = CloneLSPServerConfig(s)
	}
	return out
}

// normalizeLSPServers trims fields, lowercases language ids, drops entries
// without a command, and assigns stable unique ids. A nil input stays nil so
// workspace overlays can distinguish "inherit" from an explicit empty list.
func normalizeLSPServers(in []LSPServerConfig) []LSPServerConfig {
	if in == nil {
		return nil
	}
	out := make([]LSPServerConfig, 0, len(in))
	used := map[string]bool{}
	keep := make([]bool, len(in))
	prepared := make([]LSPServerConfig, len(in))
	// First reserve explicit ids so auto-generated ids (from a language id)
	// never steal the id of an explicit entry that appears later.
	for i, raw := range in {
		s := CloneLSPServerConfig(raw)
		s.ID = strings.TrimSpace(s.ID)
		s.Command = strings.TrimSpace(s.Command)
		if s.Command == "" {
			continue
		}
		var langs []string
		seenLang := map[string]bool{}
		for _, l := range s.Languages {
			l = strings.ToLower(strings.TrimSpace(l))
			if l == "" || seenLang[l] {
				continue
			}
			seenLang[l] = true
			langs = append(langs, l)
		}
		s.Languages = langs
		if len(s.Languages) == 0 {
			if s.ID == "" {
				continue
			}
			// An id without languages is treated as a language id.
			s.Languages = []string{strings.ToLower(s.ID)}
		}
		prepared[i] = s
		keep[i] = true
		if s.ID != "" {
			if used[s.ID] {
				keep[i] = false
				continue
			}
			used[s.ID] = true
		}
	}
	for i := range prepared {
		if !keep[i] {
			continue
		}
		s := prepared[i]
		if s.ID == "" {
			base := s.Languages[0]
			id := base
			for n := 2; used[id]; n++ {
				id = base + "-" + strconv.Itoa(n)
			}
			s.ID = id
			used[id] = true
		}
		if s.RootMarkers != nil {
			markers := make([]string, 0, len(s.RootMarkers))
			for _, m := range s.RootMarkers {
				if m = strings.TrimSpace(m); m != "" {
					markers = append(markers, m)
				}
			}
			s.RootMarkers = markers
		}
		out = append(out, s)
	}
	return out
}

// ServersForLanguage returns the configured servers for lang in provider
// order. The legacy lsp[lang] command is included as a server with id lang
// unless an explicit lspServers entry with the same id overrides it. The
// first returned server is always marked Primary.
func (s Settings) ServersForLanguage(lang string) []LSPServerConfig {
	lang = strings.ToLower(strings.TrimSpace(lang))
	if lang == "" {
		return nil
	}
	type entry struct {
		spec   LSPServerConfig
		seq    int
		legacy bool
	}
	var entries []entry
	explicit := normalizeLSPServers(s.LSPServers)
	legacyCommand := strings.TrimSpace(s.LSP[lang])
	overridden := false
	if legacyCommand != "" {
		for _, srv := range explicit {
			if srv.ID == lang {
				overridden = true
				break
			}
		}
	}
	seq := 0
	if legacyCommand != "" && !overridden {
		entries = append(entries, entry{
			spec: LSPServerConfig{
				ID:        lang,
				Command:   legacyCommand,
				Languages: []string{lang},
			},
			seq:    seq,
			legacy: true,
		})
		seq++
	}
	for _, srv := range explicit {
		match := false
		for _, l := range srv.Languages {
			if l == lang {
				match = true
				break
			}
		}
		if !match {
			continue
		}
		entries = append(entries, entry{spec: CloneLSPServerConfig(srv), seq: seq})
		seq++
	}
	if len(entries) == 0 {
		return nil
	}
	// Primary servers sort first, then lower Order, then config order (legacy
	// first on ties). This keeps explicit primary ownership independent from
	// provider order while remaining deterministic.
	sortEntries := func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.spec.Primary != b.spec.Primary {
			return a.spec.Primary
		}
		if a.spec.Order != b.spec.Order {
			return a.spec.Order < b.spec.Order
		}
		if (a.spec.ID == lang) != (b.spec.ID == lang) {
			return a.spec.ID == lang
		}
		return a.seq < b.seq
	}
	for i := 1; i < len(entries); i++ {
		for j := i; j > 0 && sortEntries(j, j-1); j-- {
			entries[j], entries[j-1] = entries[j-1], entries[j]
		}
	}
	out := make([]LSPServerConfig, len(entries))
	hasPrimary := false
	for i, e := range entries {
		out[i] = e.spec
		if out[i].Primary {
			hasPrimary = true
		}
	}
	if !hasPrimary {
		out[0].Primary = true
	}
	return out
}

// LSPGracePeriod returns the normalized provider grace period in ms.
func (s Settings) LSPGracePeriod() int {
	v := s.LSPProviderGracePeriod
	if v < 0 {
		return 0
	}
	if v > MaxLSPProviderGracePeriod {
		return MaxLSPProviderGracePeriod
	}
	return v
}

// LSPHoverOn reports whether hover popups are enabled (default on).
func (s Settings) LSPHoverOn() bool { return s.LSPHover == nil || *s.LSPHover }

// LSPHoverDelayMs returns the normalized mouse hover delay in ms.
func (s Settings) LSPHoverDelayMs() int {
	v := s.LSPHoverDelay
	if v < 0 {
		return 0
	}
	if v > MaxLSPHoverDelay {
		return MaxLSPHoverDelay
	}
	return v
}
