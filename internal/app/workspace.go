package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/git"
	"github.com/one-editor-new/one-editor-new/internal/scm"
	"github.com/one-editor-new/one-editor-new/internal/search"
)

// rootGitState is the cached source-control state of one workspace folder.
type rootGitState struct {
	branch  string
	head    string
	isGit   bool
	entries map[string]git.Entry
	changes []git.Change
	// provider is the SCM backend (git or jj) that produced this state.
	provider     scm.Provider
	providerName string
	// Commit history paging (T6-06): commits holds the loaded pages,
	// historyDone is true once a page returned fewer than a full page.
	commits       []git.Commit
	historyLoaded int
	historyDone   bool
	stamp         string
}

// detectSCM resolves the source-control provider for a workspace folder using
// the scm.providers setting.
func (a *App) detectSCM(root string) scm.Provider {
	return scm.Detect(root, a.cfg.SCM.Providers)
}

// rootSCM returns the provider for root. It prefers the cached provider of
// the root's state and falls back to detection (or git for legacy states
// created without a provider).
func (a *App) rootSCM(root string) scm.Provider {
	if st := a.rootGit(root); st != nil {
		if st.provider != nil {
			return st.provider
		}
		if st.isGit {
			return scm.Git()
		}
		return nil
	}
	return a.detectSCM(root)
}

// providerIsJj reports whether the root's provider is Jujutsu.
func (a *App) providerIsJj(root string) bool {
	if root == "" {
		return false
	}
	if st := a.rootGit(root); st != nil && st.providerName != "" {
		return st.providerName == "jj"
	}
	p := a.rootSCM(root)
	return p != nil && p.Name() == "jj"
}

// anyJjRoot reports whether any workspace folder uses the Jujutsu provider.
func (a *App) anyJjRoot() bool {
	for _, root := range a.workspaceRoots() {
		if a.providerIsJj(root) {
			return true
		}
	}
	return false
}

// workspaceRoots returns the workspace folders in display order. It always
// returns at least one entry when a.root is set.
func (a *App) workspaceRoots() []string {
	if len(a.roots) > 0 {
		return a.roots
	}
	if a.root != "" {
		return []string{a.root}
	}
	return nil
}

// rootName returns the display name of workspace folder i: its explicit
// workspace-file name, or the directory base name.
func (a *App) rootName(i int) string {
	roots := a.workspaceRoots()
	if i < 0 || i >= len(roots) {
		return ""
	}
	if i < len(a.rootNames) && a.rootNames[i] != "" {
		return a.rootNames[i]
	}
	return filepath.Base(roots[i])
}

// rootDisplayName returns the display name for a root path, or "" when the
// path is not a workspace folder.
func (a *App) rootDisplayName(root string) string {
	for i, r := range a.workspaceRoots() {
		if r == root {
			return a.rootName(i)
		}
	}
	return ""
}

// samePath compares two cleaned absolute paths, case-insensitively on
// Windows.
func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if os.PathSeparator == '\\' {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// rootForPath finds the workspace folder containing abs. When folders are
// nested, the most specific (longest) matching folder wins so nested roots
// stay independent. rel is the slash-separated path relative to that folder.
func (a *App) rootForPath(abs string) (idx int, rel string, ok bool) {
	if abs == "" {
		return 0, "", false
	}
	bestLen := -1
	for i, root := range a.workspaceRoots() {
		if root == "" || !pathWithin(abs, root) {
			continue
		}
		r, err := filepath.Rel(root, abs)
		if err != nil || strings.HasPrefix(r, "..") {
			continue
		}
		if len(root) > bestLen {
			bestLen = len(root)
			idx = i
			rel = filepath.ToSlash(r)
			ok = true
		}
	}
	return idx, rel, ok
}

// rootOfTab returns the workspace folder index of t, or 0 for untitled tabs
// and files outside every folder.
func (a *App) rootOfTab(t *Tab) int {
	if t == nil || t.Buf == nil || t.Buf.Doc.Path == "" {
		return 0
	}
	if idx, _, ok := a.rootForPath(t.Buf.Doc.Path); ok {
		return idx
	}
	return 0
}

// nestedRootRels returns the slash-separated relative paths, under workspace
// folder i, of other workspace folders nested inside it. Parent folder walks
// skip these paths so nested roots stay independent (their files belong to
// the deeper root only).
func (a *App) nestedRootRels(i int) []string {
	roots := a.workspaceRoots()
	if i < 0 || i >= len(roots) {
		return nil
	}
	base := roots[i]
	var out []string
	for j, other := range roots {
		if j == i || other == "" || other == base {
			continue
		}
		if pathWithin(other, base) {
			if rel, err := filepath.Rel(base, other); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
				out = append(out, filepath.ToSlash(rel))
			}
		}
	}
	return out
}

// underAnyRel reports whether slash path rel equals or lies under one of the
// directory prefixes in dirs.
func underAnyRel(rel string, dirs []string) bool {
	for _, d := range dirs {
		if rel == d || strings.HasPrefix(rel, d+"/") {
			return true
		}
	}
	return false
}

// filterNestedPaths removes files and directories under nested root paths.
func filterNestedPaths(files, dirs []string, nested []string) ([]string, []string) {
	if len(nested) == 0 {
		return files, dirs
	}
	kf := make([]string, 0, len(files))
	for _, f := range files {
		if underAnyRel(f, nested) {
			continue
		}
		kf = append(kf, f)
	}
	kd := make([]string, 0, len(dirs))
	for _, d := range dirs {
		if underAnyRel(d, nested) {
			continue
		}
		kd = append(kd, d)
	}
	return kf, kd
}

// searchOptionsForRoot returns a copy of opts that excludes nested workspace
// folders inside root index i.
func (a *App) searchOptionsForRoot(opts search.Options, i int) search.Options {
	nested := a.nestedRootRels(i)
	if len(nested) == 0 {
		return opts
	}
	opts.Exclude = append([]string(nil), opts.Exclude...)
	for _, rel := range nested {
		opts.Exclude = append(opts.Exclude, rel+"/**")
	}
	return opts
}

// expandedKey builds the expanded-map key for rel under workspace folder
// root. Folder 0 keeps bare relative paths so single-root state and existing
// persisted layouts stay valid; other folders are prefixed with their root
// path.
func (a *App) expandedKey(root int, rel string) string {
	roots := a.workspaceRoots()
	if root <= 0 || root >= len(roots) {
		return rel
	}
	return "\x00" + roots[root] + "\x00" + rel
}

// isExpanded reports whether rel under folder root is expanded.
func (a *App) isExpanded(root int, rel string) bool {
	return a.expanded[a.expandedKey(root, rel)]
}

// setExpanded toggles the expanded state of rel under folder root.
func (a *App) setExpanded(root int, rel string, open bool) {
	if a.expanded == nil {
		a.expanded = map[string]bool{}
	}
	key := a.expandedKey(root, rel)
	if open {
		a.expanded[key] = true
	} else {
		delete(a.expanded, key)
	}
}

// rowRoot returns the absolute workspace folder path of a tree row.
func (a *App) rowRoot(row TreeRow) string {
	roots := a.workspaceRoots()
	r := row.Node.Root
	if r < 0 || r >= len(roots) {
		if len(roots) > 0 {
			return roots[0]
		}
		return a.root
	}
	return roots[r]
}

// setWorkspaceRoots replaces the workspace folders (normally called from the
// CLI before the first frame). names may be nil or shorter than roots.
func (a *App) SetWorkspaceFolders(paths []string, names []string) {
	var roots, display []string
	for i, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		abs = filepath.Clean(abs)
		dup := false
		for _, old := range roots {
			if samePath(old, abs) {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		name := ""
		if i < len(names) {
			name = strings.TrimSpace(names[i])
		}
		if name == "" {
			name = filepath.Base(abs)
		}
		roots = append(roots, abs)
		display = append(display, name)
	}
	if len(roots) == 0 {
		return
	}
	a.roots = roots
	a.rootNames = display
	a.root = roots[0]
	a.expanded = map[string]bool{"": true}
	for i := 1; i < len(roots); i++ {
		a.setExpanded(i, "", true)
	}
	a.applySavedExpanded()
	a.filesLoaded = false
	a.treeSel, a.treeScroll = 0, 0
	a.treeGen++
	if !a.fastStartup {
		a.reloadTree()
		a.refreshGit()
	}
}

// addWorkspaceFolder adds path as an additional workspace root. Duplicate
// paths are ignored (added=false, err=nil). The path must be an existing
// directory.
func (a *App) addWorkspaceFolder(path string) (added bool, err error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return false, errors.New("empty folder path")
	}
	if !filepath.IsAbs(path) {
		base := a.root
		if base == "" {
			base, _ = os.Getwd()
		}
		path = filepath.Join(base, path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	abs = filepath.Clean(abs)
	info, err := os.Stat(abs)
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, errors.New("not a folder: " + abs)
	}
	for _, r := range a.workspaceRoots() {
		if samePath(r, abs) {
			return false, nil
		}
	}
	if len(a.roots) == 0 {
		a.roots = a.workspaceRoots()
		a.rootNames = make([]string, len(a.roots))
		for i, r := range a.roots {
			a.rootNames[i] = filepath.Base(r)
			if a.rootNames[i] == "" || a.rootNames[i] == "." {
				a.rootNames[i] = r
			}
		}
	}
	a.roots = append(a.roots, abs)
	a.rootNames = append(a.rootNames, filepath.Base(abs))
	if a.root == "" {
		a.root = abs
	}
	a.setExpanded(len(a.roots)-1, "", true)
	a.treeGen++
	a.filesLoaded = false
	a.reloadTree()
	a.refreshGit()
	return true, nil
}

// removeWorkspaceFolder removes the workspace folder at index i. The last
// folder cannot be removed.
func (a *App) removeWorkspaceFolder(i int) error {
	roots := a.workspaceRoots()
	if len(roots) <= 1 {
		return errors.New("cannot remove the last workspace folder")
	}
	if i < 0 || i >= len(roots) {
		return errors.New("no such workspace folder")
	}
	removed := roots[i]
	if i == 0 {
		// Folder 0 uses bare relative keys; migrate the other folders'
		// path-prefixed keys to bare keys before dropping folder 0.
		next := map[string]bool{"": true}
		for j := 1; j < len(roots); j++ {
			prefix := "\x00" + roots[j] + "\x00"
			for k, v := range a.expanded {
				if v && strings.HasPrefix(k, prefix) {
					next[strings.TrimPrefix(k, prefix)] = true
				}
			}
		}
		a.expanded = next
	} else {
		// Drop expanded keys that belong to the removed folder.
		prefix := "\x00" + removed + "\x00"
		for k := range a.expanded {
			if strings.HasPrefix(k, prefix) {
				delete(a.expanded, k)
			}
		}
	}
	newRoots := append([]string(nil), a.roots[:i]...)
	newRoots = append(newRoots, a.roots[i+1:]...)
	newNames := append([]string(nil), a.rootNames[:i]...)
	newNames = append(newNames, a.rootNames[i+1:]...)
	a.roots = newRoots
	a.rootNames = newNames
	a.root = newRoots[0]
	if a.gitByRoot != nil {
		delete(a.gitByRoot, removed)
	}
	a.treeGen++
	a.filesLoaded = false
	a.treeSel, a.treeScroll = 0, 0
	a.reloadTree()
	a.refreshGit()
	return nil
}

// addFolderPrompt asks for a folder path and adds it to the workspace.
func (a *App) addFolderPrompt() {
	a.openInput("Add Folder to Workspace", "", func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		added, err := a.addWorkspaceFolder(path)
		if err != nil {
			a.toast("Cannot add folder: "+err.Error(), toastError)
			return
		}
		if !added {
			a.toast("Folder is already in the workspace", toastWarn)
			return
		}
		a.toast("Added "+filepath.Base(path)+" to the workspace", toastInfo)
	})
}

// removeFolderPrompt lets the user pick a workspace folder to remove.
func (a *App) removeFolderPrompt() {
	roots := a.workspaceRoots()
	if len(roots) <= 1 {
		a.toast("Cannot remove the last workspace folder", toastWarn)
		return
	}
	items := make([]PaletteItem, 0, len(roots))
	for i, r := range roots {
		idx := i
		items = append(items, PaletteItem{
			Label:     a.rootName(i),
			Detail:    r,
			Icon:      "\ue5ff",
			IconColor: "blue",
			Run: func() {
				if err := a.removeWorkspaceFolder(idx); err != nil {
					a.toast("Remove folder: "+err.Error(), toastError)
					return
				}
				a.toast("Removed "+a.rootName(0)+"... workspace now has "+itoa(len(a.workspaceRoots()))+" folders", toastInfo)
			},
		})
	}
	a.openPalette("Remove Folder from Workspace", "removefolder", items)
}

// OpenWorkspaceFile loads a multi-root workspace file and makes its folders
// the current workspace.
func (a *App) OpenWorkspaceFile(path string) error {
	folders, err := config.LoadWorkspaceFile(path)
	if err != nil {
		return err
	}
	abs, aerr := filepath.Abs(path)
	if aerr != nil {
		abs = path
	}
	roots := make([]string, len(folders))
	names := make([]string, len(folders))
	for i, f := range folders {
		roots[i] = f.Path
		names[i] = f.Name
	}
	a.workspaceFile = abs
	a.SetWorkspaceFolders(roots, names)
	return nil
}

// SaveWorkspaceAs writes the current folders to a workspace file at path.
// Relative paths are resolved against the workspace folder shown first.
func (a *App) SaveWorkspaceAs(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return errors.New("empty workspace file path")
	}
	if !filepath.IsAbs(path) {
		base := a.root
		if base == "" {
			base, _ = os.Getwd()
		}
		path = filepath.Join(base, path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	roots := a.workspaceRoots()
	folders := make([]config.ResolvedFolder, 0, len(roots))
	for i, r := range roots {
		folders = append(folders, config.ResolvedFolder{Path: r, Name: a.rootName(i)})
	}
	if err := config.SaveWorkspaceFile(abs, folders); err != nil {
		return err
	}
	a.workspaceFile = abs
	return nil
}

// saveWorkspaceAsPrompt asks for a workspace file path and saves it.
func (a *App) saveWorkspaceAsPrompt() {
	initial := a.workspaceFile
	if initial == "" {
		base := a.workspaceName()
		if base == "" || strings.ContainsAny(base, `/\`) {
			base = "workspace"
		}
		dir := a.root
		if dir == "" {
			dir, _ = os.Getwd()
		}
		initial = filepath.Join(dir, base+".oen")
	}
	a.openInput("Save Workspace As (.oen)", initial, func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		if err := a.SaveWorkspaceAs(path); err != nil {
			a.toast("Save workspace failed: "+err.Error(), toastError)
			return
		}
		a.toast("Saved workspace "+filepath.Base(a.workspaceFile), toastInfo)
	})
}

// openWorkspaceFilePrompt asks for a workspace file path and opens it.
func (a *App) openWorkspaceFilePrompt() {
	a.openInput("Open Workspace from File (.oen)", "", func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(a.root, path)
		}
		if err := a.OpenWorkspaceFile(path); err != nil {
			a.toast("Open workspace failed: "+err.Error(), toastError)
			return
		}
		a.toast("Opened workspace "+filepath.Base(a.workspaceFile), toastInfo)
	})
}

// SetSingleFileFiles switches the app into single-file window mode: the
// workspace folder becomes the directory of the first file so the Explorer
// shows only the explicitly opened files (no workspace scan), quick open
// lists only those files and sessions are not stored.
func (a *App) SetSingleFileFiles(paths []string) {
	a.singleFileWindow = true
	a.singleFileFiles = nil
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		a.singleFileFiles = append(a.singleFileFiles, filepath.Clean(abs))
	}
	if len(a.singleFileFiles) > 0 {
		dir := filepath.Dir(a.singleFileFiles[0])
		a.roots = []string{dir}
		a.rootNames = []string{filepath.Base(dir)}
		a.root = dir
	}
	a.expanded = map[string]bool{"": true}
	a.treeGen++
	a.filesLoaded = false
	a.treeSel, a.treeScroll = 0, 0
	if !a.fastStartup {
		a.reloadTree()
		a.refreshGit()
	}
}

// workspaceSessionKey identifies the workspace for session files. Single-root
// workspaces keep using the folder path; multi-root workspaces use the
// workspace file path when available, otherwise the joined folder list.
func (a *App) workspaceSessionKey() string {
	if a.singleFileWindow {
		return ""
	}
	roots := a.workspaceRoots()
	if len(roots) <= 1 {
		return a.root
	}
	if a.workspaceFile != "" {
		return "workspace:" + a.workspaceFile
	}
	return "roots:" + strings.Join(roots, "\n")
}

// workspaceDisplayName names the workspace for the menu bar / dashboard.
func (a *App) workspaceMultiName() string {
	roots := a.workspaceRoots()
	if len(roots) <= 1 {
		if a.root == "" {
			return "workspace"
		}
		return filepath.Base(a.root)
	}
	if a.workspaceFile != "" {
		base := filepath.Base(a.workspaceFile)
		return strings.TrimSuffix(base, filepath.Ext(base))
	}
	return "Workspace (" + itoa(len(roots)) + " folders)"
}
