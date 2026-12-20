package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WorkspaceFolder is one entry of a workspace file's "folders" array. Path is
// stored relative to the workspace file's directory when possible; Name is an
// optional display label.
type WorkspaceFolder struct {
	Path string `json:"path"`
	Name string `json:"name,omitempty"`
}

// WorkspaceFile is the JSON document behind a multi-root workspace file
// (for example "project.oen"):
//
//	{
//	  "folders": [
//	    { "path": "app" },
//	    { "path": "../shared", "name": "Shared" }
//	  ]
//	}
type WorkspaceFile struct {
	Folders []WorkspaceFolder `json:"folders"`
}

// ResolvedFolder is a workspace folder with its absolute path and display
// name (the explicit name, or the directory base name when unnamed).
type ResolvedFolder struct {
	Path string
	Name string
}

// LoadWorkspaceFile reads a workspace file and resolves its folders against
// the file's directory. Relative folder paths are resolved relative to the
// workspace file; absolute paths are kept. Duplicate paths (after cleaning,
// compared case-insensitively on Windows) are ignored. Folders that do not
// exist or are not directories are skipped; when no valid folder remains the
// call returns an error.
func LoadWorkspaceFile(path string) ([]ResolvedFolder, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	var wf WorkspaceFile
	if err := json.Unmarshal(stripJSONC(data), &wf); err != nil {
		return nil, fmt.Errorf("invalid workspace file: %w", err)
	}
	if len(wf.Folders) == 0 {
		return nil, errors.New("workspace file has no folders")
	}
	dir := filepath.Dir(abs)
	var out []ResolvedFolder
	seen := map[string]bool{}
	skipped := 0
	for _, f := range wf.Folders {
		p := strings.TrimSpace(f.Path)
		if p == "" {
			skipped++
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, filepath.FromSlash(p))
		}
		p, err = filepath.Abs(p)
		if err != nil {
			skipped++
			continue
		}
		p = filepath.Clean(p)
		key := pathKey(p)
		if seen[key] {
			continue
		}
		info, serr := os.Stat(p)
		if serr != nil || !info.IsDir() {
			skipped++
			continue
		}
		seen[key] = true
		name := strings.TrimSpace(f.Name)
		if name == "" {
			name = filepath.Base(p)
		}
		out = append(out, ResolvedFolder{Path: p, Name: name})
	}
	if len(out) == 0 {
		return nil, errors.New("workspace file folders do not exist")
	}
	return out, nil
}

// SaveWorkspaceFile writes folders to path as a workspace file. Folder paths
// are stored relative to the file's directory (slash-separated) when a
// relative path is possible, otherwise absolute. An empty folders slice is an
// error. The file is written atomically with two-space indentation.
func SaveWorkspaceFile(path string, folders []ResolvedFolder) error {
	if len(folders) == 0 {
		return errors.New("workspace file needs at least one folder")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(abs)
	wf := WorkspaceFile{Folders: make([]WorkspaceFolder, 0, len(folders))}
	for _, f := range folders {
		p := f.Path
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, filepath.FromSlash(p))
		}
		pa, err := filepath.Abs(p)
		if err != nil {
			return err
		}
		pa = filepath.Clean(pa)
		stored := pa
		if rel, rerr := filepath.Rel(dir, pa); rerr == nil && rel != "" {
			stored = filepath.ToSlash(rel)
		}
		entry := WorkspaceFolder{Path: stored}
		name := strings.TrimSpace(f.Name)
		if name != "" && name != filepath.Base(pa) {
			entry.Name = name
		}
		wf.Folders = append(wf.Folders, entry)
	}
	data, err := json.MarshalIndent(wf, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".oen-workspacefile-*")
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
	if err := os.Rename(name, abs); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// pathKey normalizes an absolute path for duplicate comparison.
func pathKey(p string) string {
	p = filepath.Clean(p)
	if os.PathSeparator == '\\' {
		return strings.ToLower(p)
	}
	return p
}
