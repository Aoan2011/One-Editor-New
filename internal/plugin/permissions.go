package plugin

import (
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"
)

// PermissionValue describes one requested or granted permission. Set is false
// when the permission was not requested (false, null or an empty list).
type PermissionValue struct {
	Set  bool
	All  bool
	List []string
}

// MarshalJSON encodes the permission as true, false or a list of scopes.
func (v PermissionValue) MarshalJSON() ([]byte, error) {
	switch {
	case !v.Set:
		return []byte("false"), nil
	case v.All:
		return []byte("true"), nil
	default:
		return json.Marshal(v.List)
	}
}

// Summary returns the human-readable scope of a requested permission.
func (v PermissionValue) Summary() string {
	if !v.Set {
		return ""
	}
	if v.All {
		return "all"
	}
	return strings.Join(v.List, ", ")
}

// Permissions is the set of capabilities requested by a manifest or granted
// in the plugin state file.
type Permissions struct {
	Values  map[string]PermissionValue
	Unknown []string
}

type permKind int

const (
	permBool permKind = iota
	permScoped
)

var permissionSpecs = map[string]permKind{
	"workspace.read":   permScoped,
	"workspace.write":  permScoped,
	"editor.read":      permBool,
	"editor.write":     permBool,
	"process.exec":     permScoped,
	"network.http":     permScoped,
	"terminal.control": permBool,
	"terminal.read":    permBool,
	"clipboard.read":   permBool,
	"clipboard.write":  permBool,
	"settings.write":   permBool,
	"events.editor":    permBool,
	"events.workspace": permBool,
	"storage":          permBool,
}

var permissionDescriptions = map[string]string{
	"workspace.read":   "Read files and list folders in the workspace",
	"workspace.write":  "Create, modify or delete files in the workspace",
	"editor.read":      "Read the contents of open editor buffers",
	"editor.write":     "Modify open editor buffers (changes go through undo)",
	"process.exec":     "Run external programs (all programs, or only the listed ones)",
	"network.http":     "Make HTTP requests (all hosts, or only the listed hosts)",
	"terminal.control": "Create, write to and close terminal sessions",
	"terminal.read":    "Read terminal output",
	"clipboard.read":   "Read the system clipboard",
	"clipboard.write":  "Write to the system clipboard",
	"settings.write":   "Change the plugin's own settings",
	"events.editor":    "Observe editor and buffer events",
	"events.workspace": "Observe workspace file events",
	"storage":          "Store private data for this plugin",
}

// PermissionKeys returns every known permission key in sorted order.
func PermissionKeys() []string {
	keys := make([]string, 0, len(permissionSpecs))
	for k := range permissionSpecs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// PermissionDescription explains a permission key for approval dialogs.
func PermissionDescription(key string) string {
	if d, ok := permissionDescriptions[key]; ok {
		return d
	}
	return "Unknown permission"
}

// NewPermissions builds a permission set from key/value pairs. Scoped values
// may use nil/empty to mean "not requested".
func NewPermissions(pairs map[string]PermissionValue) Permissions {
	p := Permissions{Values: map[string]PermissionValue{}}
	for k, v := range pairs {
		if v.Set {
			p.Values[k] = v
		}
	}
	return p
}

// UnmarshalJSON parses {"workspace.read": true, "process.exec": ["go"]}.
func (p *Permissions) UnmarshalJSON(data []byte) error {
	p.Values = map[string]PermissionValue{}
	p.Unknown = nil
	if len(data) == 0 || strings.TrimSpace(string(data)) == "null" {
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("permissions must be an object: %w", err)
	}
	for k, v := range raw {
		kind, known := permissionSpecs[k]
		pv, err := parsePermissionValue(k, v)
		if err != nil {
			return err
		}
		if !known {
			p.Unknown = append(p.Unknown, k)
			continue
		}
		if kind == permBool && pv.Set && !pv.All {
			return fmt.Errorf("permission %s must be true or false", k)
		}
		if pv.Set {
			p.Values[k] = pv
		}
	}
	sort.Strings(p.Unknown)
	return nil
}

// MarshalJSON encodes the granted permissions; absent keys are omitted.
func (p Permissions) MarshalJSON() ([]byte, error) {
	out := map[string]json.RawMessage{}
	for k, v := range p.Values {
		if !v.Set {
			continue
		}
		b, err := v.MarshalJSON()
		if err != nil {
			return nil, err
		}
		out[k] = b
	}
	return json.Marshal(out)
}

func parsePermissionValue(key string, raw json.RawMessage) (PermissionValue, error) {
	s := strings.TrimSpace(string(raw))
	switch s {
	case "true":
		return PermissionValue{Set: true, All: true}, nil
	case "false", "null":
		return PermissionValue{}, nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		return PermissionValue{}, fmt.Errorf("permission %s must be true, false or a list of strings", key)
	}
	seen := map[string]bool{}
	var clean []string
	for _, item := range list {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		clean = append(clean, item)
	}
	if len(clean) == 0 {
		return PermissionValue{}, nil
	}
	return PermissionValue{Set: true, List: clean}, nil
}

// Empty reports whether no permission is requested.
func (p Permissions) Empty() bool { return len(p.Values) == 0 }

// Has reports whether key is requested (with any scope).
func (p Permissions) Has(key string) bool { return p.Values[key].Set }

// Required returns the requested permission keys in sorted order.
func (p Permissions) Required() []string {
	keys := make([]string, 0, len(p.Values))
	for k, v := range p.Values {
		if v.Set {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// GrantedBy reports whether granted covers every permission requested by p.
// "true" covers any list, while a list only covers the exact listed scopes.
func (p Permissions) GrantedBy(granted Permissions) bool {
	for k, want := range p.Values {
		if !want.Set {
			continue
		}
		have, ok := granted.Values[k]
		if !ok || !have.Set {
			return false
		}
		if have.All {
			continue
		}
		if want.All {
			return false
		}
		for _, item := range want.List {
			if !containsString(have.List, item) {
				return false
			}
		}
	}
	return true
}

// AllowsPath reports whether a scoped permission allows rel. The path is
// interpreted relative to the workspace; list entries are prefixes, exact
// paths, "." or shell globs.
func (p Permissions) AllowsPath(key, rel string) bool {
	pv, ok := p.Values[key]
	if !ok || !pv.Set {
		return false
	}
	if pv.All {
		return true
	}
	rel = strings.TrimPrefix(path.Clean(strings.ReplaceAll(rel, "\\", "/")), "./")
	for _, allow := range pv.List {
		a := strings.TrimPrefix(path.Clean(strings.ReplaceAll(allow, "\\", "/")), "./")
		switch {
		case a == ".", a == "*", a == "**":
			return true
		case rel == a:
			return true
		case strings.HasPrefix(rel, strings.TrimSuffix(a, "/")+"/"):
			return true
		}
		if ok, _ := path.Match(a, rel); ok {
			return true
		}
	}
	return false
}

func containsString(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}
