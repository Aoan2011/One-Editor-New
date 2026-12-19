package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// APIVersion is the highest plugin API version this host understands.
const APIVersion = 1

// HostVersion is the editor version plugin manifests are checked against via
// engines.oen. It tracks the plan phase rather than the build ldflags version.
const HostVersion = "0.2.0"

// Manifest is the parsed plugin.json of a plugin.
type Manifest struct {
	ID               string        `json:"id"`
	Name             string        `json:"name"`
	Version          string        `json:"version"`
	APIVersion       int           `json:"apiVersion"`
	Engines          Engines       `json:"engines"`
	Description      string        `json:"description"`
	Author           string        `json:"author"`
	Categories       []string      `json:"categories"`
	Icon             string        `json:"icon"`
	Main             string        `json:"main"`
	ActivationEvents []string      `json:"activationEvents"`
	Contributes      Contributions `json:"contributes"`
	Permissions      Permissions   `json:"permissions"`
}

// Engines declares host compatibility ranges.
type Engines struct {
	OEN string `json:"oen"`
}

// DisplayName returns the human-facing plugin name.
func (m *Manifest) DisplayName() string {
	if m == nil {
		return ""
	}
	if m.Name != "" {
		return m.Name
	}
	return m.ID
}

// CommandContribution declares a command in the command registry.
type CommandContribution struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Category string `json:"category,omitempty"`
	Icon     string `json:"icon,omitempty"`
}

// ViewContribution declares a sidebar or panel view.
type ViewContribution struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Location string `json:"location,omitempty"` // sidebar (default) or panel
	Icon     string `json:"icon,omitempty"`
}

// StatusBarItem declares an item in the status bar.
type StatusBarItem struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Tooltip   string `json:"tooltip,omitempty"`
	Command   string `json:"command,omitempty"`
	Alignment string `json:"alignment,omitempty"` // left (default) or right
	Priority  int    `json:"priority,omitempty"`
}

// ThemeContribution declares a color theme file.
type ThemeContribution struct {
	Name  string `json:"name"`
	Label string `json:"label,omitempty"`
	Type  string `json:"type,omitempty"` // dark, light or hc
	Path  string `json:"path"`
}

// LocaleContribution declares an interface translation catalog.
type LocaleContribution struct {
	Locale string `json:"locale"`
	Name   string `json:"name,omitempty"`
	Path   string `json:"path"`
}

// ConfigurationContribution declares plugin settings.
type ConfigurationContribution struct {
	Title      string                     `json:"title,omitempty"`
	Properties map[string]json.RawMessage `json:"properties"`
}

// Contributions holds every contribution point declared by a manifest.
type Contributions struct {
	Commands       []CommandContribution      `json:"commands"`
	Views          []ViewContribution         `json:"views"`
	StatusBarItems []StatusBarItem            `json:"statusBarItems"`
	Themes         []ThemeContribution        `json:"themes"`
	Locales        []LocaleContribution       `json:"locales"`
	Configuration  *ConfigurationContribution `json:"configuration"`

	// Unknown lists contribution points this host version does not understand.
	Unknown []string `json:"-"`
}

// UnmarshalJSON decodes the known contribution points and records unknown
// keys so ParseManifest can surface them as warnings.
func (c *Contributions) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || strings.TrimSpace(string(data)) == "null" {
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	for k, v := range raw {
		var err error
		switch k {
		case "commands":
			err = json.Unmarshal(v, &c.Commands)
		case "views":
			err = json.Unmarshal(v, &c.Views)
		case "statusBarItems":
			err = json.Unmarshal(v, &c.StatusBarItems)
		case "themes":
			err = json.Unmarshal(v, &c.Themes)
		case "locales":
			err = json.Unmarshal(v, &c.Locales)
		case "configuration":
			err = json.Unmarshal(v, &c.Configuration)
		default:
			c.Unknown = append(c.Unknown, k)
		}
		if err != nil {
			return fmt.Errorf("contributes.%s: %w", k, err)
		}
	}
	sort.Strings(c.Unknown)
	return nil
}

var knownTopLevel = map[string]bool{
	"id": true, "name": true, "version": true, "apiVersion": true, "engines": true,
	"description": true, "author": true, "categories": true, "icon": true, "main": true,
	"activationEvents": true, "contributes": true, "permissions": true,
}

var (
	idPattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9]*(?:[.-][a-z0-9]+)*$`)
	versionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
	localePattern  = regexp.MustCompile(`^[A-Za-z]{2,3}(?:-[A-Za-z0-9]{2,8})*$`)
)

// ParseManifest decodes plugin.json, applies defaults and reports unknown
// top-level fields and unsupported contribution points as warnings.
func ParseManifest(data []byte) (*Manifest, []string, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if top == nil {
		return nil, nil, errors.New("manifest must be a JSON object")
	}
	m := &Manifest{}
	if err := json.Unmarshal(data, m); err != nil {
		return nil, nil, err
	}
	if m.APIVersion == 0 {
		m.APIVersion = 1
	}
	var warnings []string
	for k := range top {
		if !knownTopLevel[k] {
			warnings = append(warnings, "unknown field "+strconv.Quote(k))
		}
	}
	for _, k := range m.Contributes.Unknown {
		warnings = append(warnings, "unsupported contribution point contributes."+k)
	}
	sort.Strings(warnings)
	return m, warnings, nil
}

// Validate checks a manifest against the host. It returns a list of problems;
// an empty list means the manifest is acceptable. dirName is the directory
// the manifest was loaded from; the plugin id must match it.
func Validate(m *Manifest, dirName string, hostAPI int, hostVersion string) []string {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}
	if m == nil {
		return []string{"manifest is nil"}
	}
	if m.ID == "" {
		add("id is required")
	} else {
		if !idPattern.MatchString(m.ID) {
			add("id %q must be kebab-case (letters, digits, single '.' or '-' separators)", m.ID)
		}
		if dirName != "" && m.ID != dirName {
			add("id %q must match the plugin directory name %q", m.ID, dirName)
		}
	}
	if m.Version == "" {
		add("version is required")
	} else if !versionPattern.MatchString(m.Version) {
		add("version %q is not valid semver (expected MAJOR.MINOR.PATCH)", m.Version)
	}
	if hostAPI < 1 {
		hostAPI = APIVersion
	}
	if m.APIVersion < 1 {
		add("apiVersion must be >= 1")
	} else if m.APIVersion > hostAPI {
		add("requires plugin API v%d, host supports up to v%d", m.APIVersion, hostAPI)
	}
	if m.Engines.OEN != "" {
		ok, err := engineCompatible(hostVersion, m.Engines.OEN)
		if err != nil {
			add("engines.oen: %v", err)
		} else if !ok {
			add("requires oen %q, host is %q", m.Engines.OEN, hostVersion)
		}
	}
	if m.Main != "" && !validRelPath(m.Main) {
		add("main %q must be a relative path inside the plugin directory", m.Main)
	}
	if m.Icon != "" && !validRelPath(m.Icon) {
		add("icon %q must be a relative path inside the plugin directory", m.Icon)
	}
	for _, cat := range m.Categories {
		if strings.TrimSpace(cat) == "" {
			add("categories must not contain empty values")
			break
		}
	}
	seenEvents := map[string]bool{}
	for _, ev := range m.ActivationEvents {
		if !validActivationEvent(ev) {
			add("unknown activation event %q", ev)
			continue
		}
		if seenEvents[ev] {
			add("duplicate activation event %q", ev)
		}
		seenEvents[ev] = true
	}

	seenID := map[string]string{}
	checkID := func(kind, id string) {
		if id == "" {
			add("%s: id is required", kind)
			return
		}
		if !idPattern.MatchString(id) {
			add("%s: id %q must be kebab-case", kind, id)
		}
		if prev, ok := seenID[id]; ok {
			add("%s: id %q is already used by %s", kind, id, prev)
			return
		}
		seenID[id] = kind
	}

	for i, c := range m.Contributes.Commands {
		checkID(fmt.Sprintf("commands[%d]", i), c.ID)
		if strings.TrimSpace(c.Title) == "" {
			add("commands[%d] (%s): title is required", i, c.ID)
		}
	}
	for i, v := range m.Contributes.Views {
		checkID(fmt.Sprintf("views[%d]", i), v.ID)
		if strings.TrimSpace(v.Title) == "" {
			add("views[%d] (%s): title is required", i, v.ID)
		}
		switch v.Location {
		case "", "sidebar", "panel":
		default:
			add("views[%d] (%s): location %q must be sidebar or panel", i, v.ID, v.Location)
		}
	}
	for i, s := range m.Contributes.StatusBarItems {
		checkID(fmt.Sprintf("statusBarItems[%d]", i), s.ID)
		if strings.TrimSpace(s.Text) == "" {
			add("statusBarItems[%d] (%s): text is required", i, s.ID)
		}
		switch s.Alignment {
		case "", "left", "right":
		default:
			add("statusBarItems[%d] (%s): alignment %q must be left or right", i, s.ID, s.Alignment)
		}
	}
	seenTheme := map[string]bool{}
	for i, t := range m.Contributes.Themes {
		if t.Name == "" {
			add("themes[%d]: name is required", i)
		} else {
			if !idPattern.MatchString(t.Name) {
				add("themes[%d]: name %q must be kebab-case", i, t.Name)
			}
			if seenTheme[t.Name] {
				add("themes[%d]: duplicate theme name %q", i, t.Name)
			}
			seenTheme[t.Name] = true
		}
		if !validRelPath(t.Path) {
			add("themes[%d] (%s): path %q must be a relative path", i, t.Name, t.Path)
		}
		switch t.Type {
		case "", "dark", "light", "hc":
		default:
			add("themes[%d] (%s): type %q must be dark, light or hc", i, t.Name, t.Type)
		}
	}
	seenLocale := map[string]bool{}
	for i, l := range m.Contributes.Locales {
		if l.Locale == "" {
			add("locales[%d]: locale is required", i)
		} else {
			if !localePattern.MatchString(l.Locale) {
				add("locales[%d]: locale %q is not a valid language tag", i, l.Locale)
			}
			if seenLocale[l.Locale] {
				add("locales[%d]: duplicate locale %q", i, l.Locale)
			}
			seenLocale[l.Locale] = true
		}
		if !validRelPath(l.Path) {
			add("locales[%d] (%s): path %q must be a relative path", i, l.Locale, l.Path)
		}
	}
	if m.Contributes.Configuration != nil {
		if len(m.Contributes.Configuration.Properties) == 0 {
			add("contributes.configuration.properties must not be empty")
		}
		keys := make([]string, 0, len(m.Contributes.Configuration.Properties))
		for k := range m.Contributes.Configuration.Properties {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if strings.TrimSpace(k) == "" {
				add("contributes.configuration.properties contains an empty key")
			}
		}
	}
	for _, k := range m.Permissions.Unknown {
		add("unknown permission %q", k)
	}
	return problems
}

// validActivationEvent checks the event names supported by activationEvents.
func validActivationEvent(ev string) bool {
	if ev == "onStartup" {
		return true
	}
	for _, prefix := range []string{"onLanguage:", "onCommand:", "onView:", "workspaceContains:", "onAI:"} {
		if strings.HasPrefix(ev, prefix) && len(ev) > len(prefix) {
			return true
		}
	}
	return false
}

// validRelPath reports whether p is a clean relative slash path that stays
// inside the plugin directory.
func validRelPath(p string) bool {
	if p == "" || strings.ContainsRune(p, 0) || filepath.IsAbs(p) {
		return false
	}
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") {
		return false
	}
	sl := strings.ReplaceAll(p, "\\", "/")
	if len(sl) >= 2 && sl[1] == ':' {
		return false
	}
	clean := path.Clean(sl)
	return clean != "." && clean != ".." && !strings.HasPrefix(clean, "../")
}

// semverParts is a parsed numeric version (prerelease suffixes ignored).
type semverParts struct {
	major, minor, patch int
}

func parseSemver(s string) (semverParts, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "v")
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 1 || len(parts) > 3 {
		return semverParts{}, false
	}
	var nums [3]int
	for i, part := range parts {
		if part == "" {
			return semverParts{}, false
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return semverParts{}, false
		}
		nums[i] = n
	}
	return semverParts{nums[0], nums[1], nums[2]}, true
}

func (v semverParts) compare(o semverParts) int {
	switch {
	case v.major != o.major:
		if v.major < o.major {
			return -1
		}
		return 1
	case v.minor != o.minor:
		if v.minor < o.minor {
			return -1
		}
		return 1
	case v.patch != o.patch:
		if v.patch < o.patch {
			return -1
		}
		return 1
	}
	return 0
}

// engineCompatible evaluates a comma-separated constraint list such as
// ">=0.2.0, <1.0.0". Supported operators: >=, <=, >, <, =, ^ and bare equality.
func engineCompatible(host, constraint string) (bool, error) {
	hv, ok := parseSemver(host)
	if !ok {
		return false, fmt.Errorf("host version %q is not semver", host)
	}
	clauses := strings.Split(constraint, ",")
	valid := false
	for _, clause := range clauses {
		clause = strings.TrimSpace(clause)
		if clause == "" {
			continue
		}
		valid = true
		op := "="
		rest := clause
		for _, candidate := range []string{">=", "<=", ">", "<", "=", "^"} {
			if strings.HasPrefix(clause, candidate) {
				op = candidate
				rest = strings.TrimSpace(strings.TrimPrefix(clause, candidate))
				break
			}
		}
		want, ok := parseSemver(rest)
		if !ok {
			return false, fmt.Errorf("invalid version range %q", clause)
		}
		cmp := hv.compare(want)
		pass := false
		switch op {
		case ">=":
			pass = cmp >= 0
		case "<=":
			pass = cmp <= 0
		case ">":
			pass = cmp > 0
		case "<":
			pass = cmp < 0
		case "=":
			pass = cmp == 0
		case "^":
			// Compatible with the left-most non-zero component: ^0.2.0 allows
			// 0.2.x, ^1.2.0 allows 1.x.
			upper := semverParts{major: want.major + 1}
			if want.major == 0 {
				upper = semverParts{minor: want.minor + 1}
			}
			pass = cmp >= 0 && hv.compare(upper) < 0
		}
		if !pass {
			return false, nil
		}
	}
	if !valid {
		return false, fmt.Errorf("empty version range")
	}
	return true, nil
}
