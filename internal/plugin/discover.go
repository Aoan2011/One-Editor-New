package plugin

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// PluginDirName is the subdirectory under the user config dir that holds
// user-installed plugins.
const PluginDirName = "plugins"

// Discovered is one validated plugin found on disk or inside the builtin
// filesystem.
type Discovered struct {
	Manifest *Manifest
	FS       fs.FS // filesystem rooted at the plugin directory
	Dir      string
	Origin   string // human-readable location for output and messages
	Source   Source
	Warnings []string
}

// DiscoverOptions configures plugin discovery.
type DiscoverOptions struct {
	ConfigDir      string // user config dir (~/.config/one-editor-new)
	Workspace      string // workspace root; workspace plugins live in .oen/plugins
	SystemDir      string // optional system-wide plugin directory
	Builtin        fs.FS  // optional embedded builtin plugins (one directory per plugin)
	HostAPIVersion int
	HostVersion    string
	TrustWorkspace bool
}

// Discovery is the result of scanning every plugin location.
type Discovery struct {
	Plugins  []Discovered
	Warnings []string
}

// Discover scans user, workspace, system and builtin plugin locations. For
// duplicate ids the first source in that order wins. Invalid plugins are
// skipped with a warning and never prevent other plugins from loading.
func Discover(opts DiscoverOptions) Discovery {
	var out Discovery
	hostAPI := opts.HostAPIVersion
	if hostAPI < 1 {
		hostAPI = APIVersion
	}
	hostVer := opts.HostVersion
	if hostVer == "" {
		hostVer = HostVersion
	}
	seen := map[string]string{} // plugin id -> origin that claimed it
	accept := func(d candidateDir) {
		m, warnings, err := parseCandidate(d, hostAPI, hostVer)
		if err != nil {
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s: %v", d.origin, err))
			return
		}
		if d.source != SourceBuiltin && strings.HasPrefix(m.ID, "oen.") {
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s: id %q is reserved for built-in plugins", d.origin, m.ID))
			return
		}
		if prev, ok := seen[m.ID]; ok {
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s: plugin %q ignored because it is already provided by %s", d.origin, m.ID, prev))
			return
		}
		seen[m.ID] = d.origin
		out.Plugins = append(out.Plugins, Discovered{
			Manifest: m,
			FS:       d.fsys,
			Dir:      d.dir,
			Origin:   d.origin,
			Source:   d.source,
			Warnings: warnings,
		})
	}
	dirSource := func(root string, source Source, label string) []candidateDir {
		entries, err := os.ReadDir(root)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				out.Warnings = append(out.Warnings, fmt.Sprintf("%s plugins dir %s: %v", label, root, err))
			}
			return nil
		}
		var list []candidateDir
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(root, e.Name())
			if _, statErr := os.Stat(filepath.Join(dir, "plugin.json")); statErr != nil {
				continue
			}
			list = append(list, candidateDir{
				manifestPath: "plugin.json",
				fsys:         os.DirFS(dir),
				dir:          dir,
				dirName:      e.Name(),
				origin:       fmt.Sprintf("%s plugin %s (%s)", label, e.Name(), dir),
				source:       source,
			})
		}
		return list
	}

	// Precedence: user > workspace > system > builtin.
	if opts.ConfigDir != "" {
		for _, d := range dirSource(filepath.Join(opts.ConfigDir, PluginDirName), SourceUser, "user") {
			accept(d)
		}
	}
	if opts.Workspace != "" {
		root := filepath.Join(opts.Workspace, ".oen", PluginDirName)
		if opts.TrustWorkspace {
			for _, d := range dirSource(root, SourceWorkspace, "workspace") {
				accept(d)
			}
		} else {
			if hasPluginDirs(root) {
				out.Warnings = append(out.Warnings, fmt.Sprintf("workspace plugins under %s are disabled until the workspace is trusted", root))
			}
		}
	}
	if opts.SystemDir != "" {
		for _, d := range dirSource(opts.SystemDir, SourceSystem, "system") {
			accept(d)
		}
	}
	if opts.Builtin != nil {
		entries, err := fs.ReadDir(opts.Builtin, ".")
		if err != nil {
			out.Warnings = append(out.Warnings, fmt.Sprintf("builtin plugins: %v", err))
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			name := e.Name()
			if _, statErr := fs.Stat(opts.Builtin, name+"/plugin.json"); statErr != nil {
				continue
			}
			sub, subErr := fs.Sub(opts.Builtin, name)
			if subErr != nil {
				out.Warnings = append(out.Warnings, fmt.Sprintf("builtin plugin %s: %v", name, subErr))
				continue
			}
			accept(candidateDir{
				manifestPath: "plugin.json",
				fsys:         sub,
				dir:          "",
				dirName:      name,
				origin:       "builtin plugin " + name,
				source:       SourceBuiltin,
			})
		}
	}

	sort.SliceStable(out.Plugins, func(i, j int) bool {
		return out.Plugins[i].Manifest.ID < out.Plugins[j].Manifest.ID
	})
	return out
}

// candidateDir is one candidate plugin directory before validation.
type candidateDir struct {
	manifestPath string
	fsys         fs.FS
	dir          string
	dirName      string
	origin       string
	source       Source
}

// parseCandidate reads and validates plugin.json in a candidate directory.
func parseCandidate(d candidateDir, hostAPI int, hostVersion string) (*Manifest, []string, error) {
	data, err := fs.ReadFile(d.fsys, d.manifestPath)
	if err != nil {
		return nil, nil, err
	}
	m, warnings, err := ParseManifest(data)
	if err != nil {
		return nil, nil, err
	}
	if problems := Validate(m, d.dirName, hostAPI, hostVersion); len(problems) > 0 {
		return nil, nil, errors.New(strings.Join(problems, "; "))
	}
	if m.Main != "" {
		if _, err := fs.Stat(d.fsys, m.Main); err != nil {
			return nil, nil, fmt.Errorf("main %q not found in plugin directory", m.Main)
		}
	}
	for _, t := range m.Contributes.Themes {
		if _, err := fs.Stat(d.fsys, t.Path); err != nil {
			return nil, nil, fmt.Errorf("theme %q file %q not found", t.Name, t.Path)
		}
	}
	for _, l := range m.Contributes.Locales {
		if _, err := fs.Stat(d.fsys, l.Path); err != nil {
			return nil, nil, fmt.Errorf("locale %q file %q not found", l.Locale, l.Path)
		}
	}
	return m, warnings, nil
}

// hasPluginDirs reports whether root contains at least one subdirectory with
// a plugin.json manifest.
func hasPluginDirs(root string) bool {
	entries, err := os.ReadDir(root)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() {
			if _, err := os.Stat(filepath.Join(root, e.Name(), "plugin.json")); err == nil {
				return true
			}
		}
	}
	return false
}
