package dap

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ErrNoLaunchFile means the folder has no .oen/launch.json or
// .vscode/launch.json.
var ErrNoLaunchFile = errors.New("dap: no launch.json")

// Target is one validated launch.json configuration.
type Target struct {
	Name       string
	Type       string
	Request    string
	Folder     string
	LaunchFile string
	Index      int
	Arguments  map[string]any
}

// LaunchFile is a parsed launch.json file.
type LaunchFile struct {
	Path    string
	Version string
	Targets []Target
}

// FindLaunchFile returns the active launch.json path for folder, preferring
// .oen/launch.json over .vscode/launch.json, or "" when neither exists.
func FindLaunchFile(folder string) string {
	for _, rel := range []string{filepath.Join(".oen", "launch.json"), filepath.Join(".vscode", "launch.json")} {
		p := filepath.Join(folder, rel)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// LoadLaunchFile reads and validates the workspace launch.json. A missing file
// returns ErrNoLaunchFile; malformed JSON, empty configurations and invalid
// entries are errors (no silent fallback when .oen/launch.json exists).
func LoadLaunchFile(folder string) (*LaunchFile, error) {
	path := FindLaunchFile(folder)
	if path == "" {
		return nil, ErrNoLaunchFile
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseLaunchFile(folder, path, data)
}

// ParseLaunchFile parses launch.json bytes located at path.
func ParseLaunchFile(folder, path string, data []byte) (*LaunchFile, error) {
	clean := stripJSONC(data)
	dec := json.NewDecoder(bytes.NewReader(clean))
	dec.UseNumber()
	var root map[string]any
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %w", filepath.Base(path), err)
	}
	if root == nil {
		return nil, fmt.Errorf("%s: launch file must be a JSON object", path)
	}
	rawConfigs, ok := root["configurations"]
	if !ok {
		return nil, fmt.Errorf("%s: missing configurations array", path)
	}
	arr, ok := rawConfigs.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: configurations must be an array", path)
	}
	if len(arr) == 0 {
		return nil, fmt.Errorf("%s: configurations is empty", path)
	}
	version, _ := root["version"].(string)
	lf := &LaunchFile{Path: path, Version: version}
	for i, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: configuration %d must be an object", path, i)
		}
		name, _ := m["name"].(string)
		typ, _ := m["type"].(string)
		req, _ := m["request"].(string)
		name, typ, req = strings.TrimSpace(name), strings.TrimSpace(typ), strings.TrimSpace(req)
		if name == "" {
			return nil, fmt.Errorf("%s: configuration %d is missing name", path, i)
		}
		if typ == "" {
			return nil, fmt.Errorf("%s: configuration %q is missing type", path, name)
		}
		if req == "" {
			return nil, fmt.Errorf("%s: configuration %q is missing request", path, name)
		}
		if req != "launch" && req != "attach" {
			return nil, fmt.Errorf("%s: configuration %q has invalid request %q (want launch or attach)", path, name, req)
		}
		lf.Targets = append(lf.Targets, Target{
			Name: name, Type: typ, Request: req, Folder: folder, LaunchFile: path,
			Index: i, Arguments: deepCloneMap(m),
		})
	}
	return lf, nil
}

// Variables supplies launch configuration interpolation values.
type Variables struct {
	WorkspaceFolder string
	File            string
	Python          string
	Getenv          func(string) string
	PickProcess     func() (string, error)
}

func (v Variables) getenv(name string) string {
	if v.Getenv != nil {
		return v.Getenv(name)
	}
	return os.Getenv(name)
}

// ExpandArguments recursively interpolates launch variables. Unknown
// placeholders are preserved; ${input:...}, ${workspaceFolder:name} and
// preLaunchTask return explicit errors.
func ExpandArguments(args map[string]any, vars Variables) (map[string]any, error) {
	out := make(map[string]any, len(args))
	for k, val := range args {
		if k == "preLaunchTask" {
			if s, ok := val.(string); !ok || strings.TrimSpace(s) != "" {
				return nil, fmt.Errorf("preLaunchTask is not supported yet")
			}
		}
		ev, err := expandValue(val, vars)
		if err != nil {
			return nil, err
		}
		out[k] = ev
	}
	return out, nil
}

func expandValue(v any, vars Variables) (any, error) {
	switch x := v.(type) {
	case string:
		return expandString(x, vars)
	case map[string]any:
		return ExpandArguments(x, vars)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			ev, err := expandValue(item, vars)
			if err != nil {
				return nil, err
			}
			out[i] = ev
		}
		return out, nil
	default:
		return x, nil
	}
}

func expandString(s string, vars Variables) (string, error) {
	if strings.Contains(s, "${input:") {
		return "", fmt.Errorf("${input:...} variables are not supported yet")
	}
	if idx := strings.Index(s, "${workspaceFolder:"); idx >= 0 {
		end := strings.Index(s[idx:], "}")
		name := ""
		if end > 0 {
			name = s[idx+len("${workspaceFolder:") : idx+end]
		}
		return "", fmt.Errorf("${workspaceFolder:%s} is not supported (multi-root names are unavailable)", name)
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		start := strings.Index(s[i:], "${")
		if start < 0 {
			b.WriteString(s[i:])
			break
		}
		start += i
		b.WriteString(s[i:start])
		end := strings.Index(s[start:], "}")
		if end < 0 {
			b.WriteString(s[start:])
			break
		}
		end += start
		token := s[start+2 : end]
		val, handled, err := resolveToken(token, vars)
		if err != nil {
			return "", err
		}
		if handled {
			b.WriteString(val)
		} else {
			b.WriteString(s[start : end+1])
		}
		i = end + 1
	}
	return b.String(), nil
}

func resolveToken(token string, vars Variables) (string, bool, error) {
	if name, ok := strings.CutPrefix(token, "env:"); ok {
		return vars.getenv(name), true, nil
	}
	if strings.HasPrefix(token, "command:") {
		if token == "command:pickProcess" {
			if vars.PickProcess == nil {
				return "", true, fmt.Errorf("pickProcess is unavailable in this context")
			}
			pid, err := vars.PickProcess()
			if err != nil {
				return "", true, err
			}
			return pid, true, nil
		}
		return "", false, nil
	}
	fileVal := func() (string, error) {
		if strings.TrimSpace(vars.File) == "" {
			return "", fmt.Errorf("${%s} requires an open file", token)
		}
		return vars.File, nil
	}
	switch token {
	case "workspaceFolder":
		return vars.WorkspaceFolder, true, nil
	case "file":
		v, err := fileVal()
		return v, true, err
	case "fileDirname":
		v, err := fileVal()
		if err != nil {
			return "", true, err
		}
		return filepath.Dir(v), true, nil
	case "fileBasename":
		v, err := fileVal()
		if err != nil {
			return "", true, err
		}
		return filepath.Base(v), true, nil
	case "fileBasenameNoExtension":
		v, err := fileVal()
		if err != nil {
			return "", true, err
		}
		base := filepath.Base(v)
		return strings.TrimSuffix(base, filepath.Ext(base)), true, nil
	case "fileExtname":
		v, err := fileVal()
		if err != nil {
			return "", true, err
		}
		return filepath.Ext(v), true, nil
	case "relativeFile":
		v, err := fileVal()
		if err != nil {
			return "", true, err
		}
		rel, err := filepath.Rel(vars.WorkspaceFolder, v)
		if err != nil {
			return filepath.ToSlash(v), true, nil
		}
		return filepath.ToSlash(rel), true, nil
	case "python":
		if vars.Python != "" {
			return vars.Python, true, nil
		}
		return "python", true, nil
	default:
		return "", false, nil
	}
}

// Expand returns a copy of the target with all arguments interpolated.
func (t Target) Expand(vars Variables) (Target, error) {
	if vars.WorkspaceFolder == "" {
		vars.WorkspaceFolder = t.Folder
	}
	args, err := ExpandArguments(t.Arguments, vars)
	if err != nil {
		return Target{}, err
	}
	out := t
	out.Arguments = args
	return out, nil
}

// LaunchFilePath returns the workspace .oen/launch.json path.
func LaunchFilePath(folder string) string {
	return filepath.Join(folder, ".oen", "launch.json")
}

// EncodeLaunchFile encodes configurations as a launch.json document with
// version 0.2.0 and stable field order.
func EncodeLaunchFile(configs []map[string]any) ([]byte, error) {
	if configs == nil {
		configs = []map[string]any{}
	}
	doc := struct {
		Version        string           `json:"version"`
		Configurations []map[string]any `json:"configurations"`
	}{Version: "0.2.0", Configurations: configs}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// WriteLaunchFile writes configurations atomically to path (creating parent
// directories).
func WriteLaunchFile(path string, configs []map[string]any) error {
	data, err := EncodeLaunchFile(configs)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".oen-launch-*")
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

// CreateLaunchFile writes .oen/launch.json without overwriting an existing
// file. It returns the path and true when created, false when it already
// existed.
func CreateLaunchFile(folder string, configs []map[string]any) (string, bool, error) {
	path := LaunchFilePath(folder)
	if _, err := os.Stat(path); err == nil {
		return path, false, nil
	} else if !os.IsNotExist(err) {
		return path, false, err
	}
	if err := WriteLaunchFile(path, configs); err != nil {
		return path, false, err
	}
	return path, true, nil
}

// BuildLaunchConfiguration applies form values to a launch.json configuration
// while preserving unknown keys already present in existing. Recognized form
// keys: name, type, request, program, args, cwd, env, console, stopOnEntry,
// processId, hostname, port.
func BuildLaunchConfiguration(existing map[string]any, values map[string]string) (map[string]any, error) {
	out := deepCloneMap(existing)
	if out == nil {
		out = map[string]any{}
	}
	reqName := strings.TrimSpace(values["name"])
	reqType := strings.TrimSpace(values["type"])
	reqKind := strings.TrimSpace(values["request"])
	if reqName == "" {
		return nil, fmt.Errorf("name is required")
	}
	if reqType == "" {
		return nil, fmt.Errorf("type is required")
	}
	if reqKind != "launch" && reqKind != "attach" {
		return nil, fmt.Errorf("request must be launch or attach")
	}
	out["name"] = reqName
	out["type"] = reqType
	out["request"] = reqKind

	// Optional string fields: blank clears the known key, untouched keys stay.
	for _, key := range []string{"program", "cwd", "console"} {
		if v, ok := values[key]; ok {
			v = strings.TrimSpace(v)
			if v == "" {
				delete(out, key)
			} else {
				out[key] = v
			}
		}
	}
	if v, ok := values["args"]; ok {
		args := parseArgValue(v)
		if len(args) == 0 {
			delete(out, "args")
		} else {
			out["args"] = args
		}
	}
	if v, ok := values["env"]; ok {
		env, err := parseEnvValue(v)
		if err != nil {
			return nil, err
		}
		if len(env) == 0 {
			delete(out, "env")
		} else {
			out["env"] = env
		}
	}
	if v, ok := values["stopOnEntry"]; ok {
		v = strings.ToLower(strings.TrimSpace(v))
		if v == "" {
			delete(out, "stopOnEntry")
		} else {
			b, err := parseFormBool(v)
			if err != nil {
				return nil, fmt.Errorf("stopOnEntry: %w", err)
			}
			out["stopOnEntry"] = b
		}
	}
	if v, ok := values["processId"]; ok {
		v = strings.TrimSpace(v)
		if v == "" {
			delete(out, "processId")
		} else if n, err := strconv.Atoi(v); err == nil && n > 0 {
			out["processId"] = n
		} else if strings.HasPrefix(v, "${") {
			out["processId"] = v
		} else {
			return nil, fmt.Errorf("processId must be a positive number")
		}
	}
	if v, ok := values["hostname"]; ok {
		v = strings.TrimSpace(v)
		if v == "" {
			delete(out, "hostname")
		} else {
			out["hostname"] = v
		}
	}
	if v, ok := values["port"]; ok {
		v = strings.TrimSpace(v)
		if v == "" {
			delete(out, "port")
		} else if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			out["port"] = n
		} else if strings.HasPrefix(v, "${") {
			out["port"] = v
		} else {
			return nil, fmt.Errorf("port must be a number")
		}
	}
	return out, nil
}

func parseFormBool(v string) (bool, error) {
	switch v {
	case "true", "1", "on", "yes", "y":
		return true, nil
	case "false", "0", "off", "no", "n":
		return false, nil
	default:
		return false, fmt.Errorf("expected true or false")
	}
}

func parseEnvValue(v string) (map[string]string, error) {
	env := map[string]string{}
	lines := strings.Split(strings.ReplaceAll(v, ";", "\n"), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, val, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("env entry %q must be KEY=VALUE", line)
		}
		env[strings.TrimSpace(k)] = val
	}
	return env, nil
}

func parseArgValue(v string) []string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if strings.Contains(v, "\n") {
		var out []string
		for _, line := range strings.Split(v, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				out = append(out, line)
			}
		}
		return out
	}
	var out []string
	var cur strings.Builder
	var quote rune
	escape := false
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range v {
		if escape {
			cur.WriteRune(r)
			escape = false
			continue
		}
		if r == '\\' && quote != 0 {
			escape = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
			continue
		}
		if r == '"' || r == '\'' {
			quote = r
			continue
		}
		if r == ' ' || r == '\t' {
			flush()
			continue
		}
		cur.WriteRune(r)
	}
	flush()
	return out
}

func deepCloneMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = deepCloneValue(v)
	}
	return out
}

func deepCloneValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return deepCloneMap(x)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = deepCloneValue(item)
		}
		return out
	default:
		return v
	}
}

// TargetsFromConfigurations clones explicit launch templates and fills in the
// adapter type when missing.
func TargetsFromConfigurations(adapterID string, configs []map[string]any) []map[string]any {
	if len(configs) == 0 {
		return []map[string]any{{"name": "Launch", "type": adapterID, "request": "launch"}}
	}
	out := make([]map[string]any, 0, len(configs))
	for _, c := range configs {
		m := deepCloneMap(c)
		if m == nil {
			m = map[string]any{}
		}
		if _, ok := m["type"]; !ok {
			m["type"] = adapterID
		}
		if _, ok := m["request"]; !ok {
			m["request"] = "launch"
		}
		if _, ok := m["name"]; !ok {
			m["name"] = "Launch " + adapterID
		}
		out = append(out, m)
	}
	return out
}

// DefaultTargetsFromAdapter builds launch configurations for a new
// .oen/launch.json from a configured adapter's catalog templates. If the
// adapter has no template, a single generic launch entry is generated.
func DefaultTargetsFromAdapter(adapterID string, cfg map[string]any) []map[string]any {
	if cfg == nil {
		cfg = map[string]any{}
	}
	if raw, ok := cfg["configurations"]; ok {
		switch list := raw.(type) {
		case []map[string]any:
			out := make([]map[string]any, 0, len(list))
			for _, c := range list {
				m := deepCloneMap(c)
				if _, ok := m["type"]; !ok {
					m["type"] = adapterID
				}
				out = append(out, m)
			}
			if len(out) > 0 {
				return out
			}
		case []any:
			var out []map[string]any
			for _, item := range list {
				if m, ok := item.(map[string]any); ok {
					m = deepCloneMap(m)
					if _, ok := m["type"]; !ok {
						m["type"] = adapterID
					}
					out = append(out, m)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return []map[string]any{{
		"name":    "Launch",
		"type":    adapterID,
		"request": "launch",
	}}
}

// SortedAdapterIDs returns sorted keys of a debug adapter map for stable UI.
func SortedAdapterIDs(adapters map[string]map[string]any) []string {
	ids := make([]string, 0, len(adapters))
	for id := range adapters {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// stripJSONC removes // and /* */ comments and trailing commas (JSONC).
func stripJSONC(data []byte) []byte {
	var out []byte
	inString, escaped := false, false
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
			if i < len(data) {
				out = append(out, '\n')
			}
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
	var cleaned bytes.Buffer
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
	return cleaned.Bytes()
}
