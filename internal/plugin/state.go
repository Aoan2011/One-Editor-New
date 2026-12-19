package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Source names where a plugin was discovered from.
type Source string

const (
	SourceBuiltin   Source = "builtin"
	SourceSystem    Source = "system"
	SourceWorkspace Source = "workspace"
	SourceUser      Source = "user"
)

// PluginState is the persisted per-plugin state stored in plugins.json.
type PluginState struct {
	Enabled  bool        `json:"enabled"`
	Approved bool        `json:"approved"`
	Granted  Permissions `json:"granted,omitempty"`
	Source   Source      `json:"source,omitempty"`
	Version  string      `json:"version,omitempty"`
}

// State is the persisted plugin registry state (plugins.json).
type State struct {
	Plugins map[string]*PluginState `json:"plugins"`
}

// NewState returns an empty state.
func NewState() *State {
	return &State{Plugins: map[string]*PluginState{}}
}

// LoadState reads plugins.json. A missing file yields an empty state.
func LoadState(path string) (*State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return NewState(), nil
		}
		return nil, err
	}
	st := NewState()
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("plugins.json: %w", err)
	}
	if st.Plugins == nil {
		st.Plugins = map[string]*PluginState{}
	}
	for id, ps := range st.Plugins {
		if ps == nil {
			delete(st.Plugins, id)
		}
	}
	return st, nil
}

// SaveState writes plugins.json atomically.
func SaveState(path string, st *State) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if st.Plugins == nil {
		st.Plugins = map[string]*PluginState{}
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".plugins-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

// Ensure returns the state entry for id, creating an enabled default entry
// when it is missing. The second result reports whether an entry was created.
func (s *State) Ensure(id string) (*PluginState, bool) {
	if ps, ok := s.Plugins[id]; ok && ps != nil {
		return ps, false
	}
	ps := &PluginState{Enabled: true}
	s.Plugins[id] = ps
	return ps, true
}

// NeedsApproval reports whether the plugin still requires the user to confirm
// its permissions. Plugins without requested permissions never prompt; an
// already approved plugin prompts again once its manifest requests new ones.
func NeedsApproval(m *Manifest, ps *PluginState) bool {
	if m == nil || m.Permissions.Empty() {
		return false
	}
	if ps != nil && ps.Approved && m.Permissions.GrantedBy(ps.Granted) {
		return false
	}
	return true
}

// BackupsPath returns the sidecar path used when plugins.json is corrupt.
func BackupsPath(path string) string { return path + ".bak" }
