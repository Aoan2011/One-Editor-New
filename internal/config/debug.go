package config

import (
	"maps"
	"slices"
	"strings"
)

// DebugSettings mirrors ttt debug.* settings. Adapters maps a launch.json
// "type" to its adapter definition; Language Tools writes entries here when a
// debugger is enabled and users may also edit them manually.
type DebugSettings struct {
	Adapters map[string]DebugAdapterConfig `json:"adapters,omitempty"`
}

// DebugFileLaunchOverride replaces fileLaunch arguments for filenames matching
// Pattern (path.Match glob semantics, first match wins).
type DebugFileLaunchOverride struct {
	Pattern   string         `json:"pattern"`
	Arguments map[string]any `json:"arguments"`
}

// DebugAdapterOverrides tweaks adapter capabilities.
type DebugAdapterOverrides struct {
	EvaluateForHovers *bool `json:"evaluateForHovers,omitempty"`
}

// DebugAdapterConfig describes one debug adapter command and its metadata.
type DebugAdapterConfig struct {
	Command             []string                  `json:"command,omitempty"`
	Transport           string                    `json:"transport,omitempty"`
	Address             string                    `json:"address,omitempty"`
	AddressPattern      string                    `json:"addressPattern,omitempty"`
	Languages           []string                  `json:"languages,omitempty"`
	Markers             []string                  `json:"markers,omitempty"`
	Configurations      []map[string]any          `json:"configurations,omitempty"`
	FileLaunch          map[string]any            `json:"fileLaunch,omitempty"`
	FileLaunchOverrides []DebugFileLaunchOverride `json:"fileLaunchOverrides,omitempty"`
	Cwd                 string                    `json:"cwd,omitempty"`
	Env                 map[string]string         `json:"env,omitempty"`
	Provider            string                    `json:"provider,omitempty"`
	Overrides           DebugAdapterOverrides     `json:"overrides,omitzero"`
}

// ProviderOrDefault normalizes the provider hook name.
func (c DebugAdapterConfig) ProviderOrDefault() string {
	switch p := strings.ToLower(strings.TrimSpace(c.Provider)); p {
	case "delve", "jsdebug", "debugpy":
		return p
	case "", "generic":
		return "generic"
	default:
		return "generic"
	}
}

// TransportOrDefault returns stdio when transport is unset or unknown.
func (c DebugAdapterConfig) TransportOrDefault() string {
	switch t := strings.ToLower(strings.TrimSpace(c.Transport)); t {
	case "stdio", "server", "listen", "tcp":
		return t
	default:
		return "stdio"
	}
}

// EvaluateForHoversEnabled reports the hover-evaluation override when set.
func (c DebugAdapterConfig) EvaluateForHoversEnabled(advertised bool) bool {
	if c.Overrides.EvaluateForHovers != nil {
		return *c.Overrides.EvaluateForHovers
	}
	return advertised
}

// CloneDebugAdapterConfig returns a deep copy safe for overlays and settings
// writes.
func CloneDebugAdapterConfig(c DebugAdapterConfig) DebugAdapterConfig {
	out := c
	out.Command = slices.Clone(c.Command)
	out.Languages = slices.Clone(c.Languages)
	out.Markers = slices.Clone(c.Markers)
	out.Cwd = strings.TrimSpace(c.Cwd)
	out.Address = strings.TrimSpace(c.Address)
	out.AddressPattern = strings.TrimSpace(c.AddressPattern)
	out.Env = maps.Clone(c.Env)
	if c.Configurations != nil {
		out.Configurations = make([]map[string]any, len(c.Configurations))
		for i, m := range c.Configurations {
			out.Configurations[i] = cloneDebugMap(m)
		}
	}
	out.FileLaunch = cloneDebugMap(c.FileLaunch)
	if c.FileLaunchOverrides != nil {
		out.FileLaunchOverrides = make([]DebugFileLaunchOverride, len(c.FileLaunchOverrides))
		for i, ov := range c.FileLaunchOverrides {
			out.FileLaunchOverrides[i] = DebugFileLaunchOverride{Pattern: ov.Pattern, Arguments: cloneDebugMap(ov.Arguments)}
		}
	}
	if c.Overrides.EvaluateForHovers != nil {
		v := *c.Overrides.EvaluateForHovers
		out.Overrides.EvaluateForHovers = &v
	}
	return out
}

func cloneDebugMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = cloneDebugValue(v)
	}
	return out
}

func cloneDebugValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return cloneDebugMap(x)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = cloneDebugValue(item)
		}
		return out
	default:
		return v
	}
}

func normalizeDebugSettings(d *DebugSettings) {
	if len(d.Adapters) == 0 {
		if d.Adapters != nil {
			d.Adapters = nil
		}
		return
	}
	out := make(map[string]DebugAdapterConfig, len(d.Adapters))
	for rawKey, raw := range d.Adapters {
		key := strings.TrimSpace(rawKey)
		if key == "" {
			continue
		}
		c := CloneDebugAdapterConfig(raw)
		command := make([]string, 0, len(c.Command))
		for _, part := range c.Command {
			if p := strings.TrimSpace(part); p != "" {
				command = append(command, p)
			}
		}
		if len(command) == 0 {
			continue
		}
		c.Command = command
		switch c.ProviderOrDefault() {
		case "generic":
			c.Provider = ""
		default:
			c.Provider = c.ProviderOrDefault()
		}
		c.Transport = c.TransportOrDefault()
		c.Languages = normalizeLowerList(c.Languages)
		markers := make([]string, 0, len(c.Markers))
		for _, m := range c.Markers {
			if m = strings.TrimSpace(m); m != "" {
				markers = append(markers, m)
			}
		}
		if len(markers) == 0 {
			markers = nil
		}
		c.Markers = markers
		if len(c.Configurations) == 0 {
			c.Configurations = nil
		}
		if len(c.FileLaunchOverrides) == 0 {
			c.FileLaunchOverrides = nil
		}
		if len(c.Env) == 0 {
			c.Env = nil
		}
		out[key] = c
	}
	if len(out) == 0 {
		d.Adapters = nil
		return
	}
	d.Adapters = out
}

func normalizeLowerList(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// DebugAdapter returns the configured adapter for a launch.json type.
func (s Settings) DebugAdapter(name string) (DebugAdapterConfig, bool) {
	if len(s.Debug.Adapters) == 0 {
		return DebugAdapterConfig{}, false
	}
	c, ok := s.Debug.Adapters[strings.TrimSpace(name)]
	if !ok {
		return DebugAdapterConfig{}, false
	}
	return CloneDebugAdapterConfig(c), true
}
