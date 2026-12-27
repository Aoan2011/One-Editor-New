package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// explorerRow returns the selected tree row, if any.
func (a *App) explorerRow() (TreeRow, bool) {
	if a.treeSel < 0 || a.treeSel >= len(a.tree) {
		return TreeRow{}, false
	}
	return a.tree[a.treeSel], true
}

// explorerRowAbs returns the absolute path of a tree row.
func (a *App) explorerRowAbs(row TreeRow) string {
	return filepath.Join(a.rowRoot(row), filepath.FromSlash(row.Node.Rel))
}

// explorerRowRel returns the workspace-relative slash path of row's parent
// directory and its absolute path.
func (a *App) explorerRowDir(row TreeRow) (absDir, relDir string) {
	abs := a.explorerRowAbs(row)
	if row.Node.Dir {
		return abs, row.Node.Rel
	}
	return filepath.Dir(abs), slashDir(row.Node.Rel)
}

func slashDir(rel string) string {
	d := filepath.ToSlash(filepath.Dir(rel))
	if d == "." || d == "/" {
		return ""
	}
	return d
}

// validateNewRelName validates a relative name typed for New File/Folder.
func validateNewRelName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("name cannot be empty")
	}
	if filepath.IsAbs(name) || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "\\") {
		return "", errors.New("name must be relative to the selected folder")
	}
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errors.New("name cannot leave the selected folder")
	}
	return clean, nil
}

// validateRenameBase rejects path separators and traversal in a rename.
func validateRenameBase(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("name cannot be empty")
	}
	if name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		return "", errors.New("name cannot contain path separators")
	}
	return name, nil
}

// pathWithin reports whether abs equals prefix or lies inside it.
func pathWithin(abs, prefix string) bool {
	if abs == prefix {
		return true
	}
	return strings.HasPrefix(abs, prefix+string(filepath.Separator))
}

// anyDirtyTabUnder reports whether an open modified tab covers prefix.
func (a *App) anyDirtyTabUnder(prefix string) bool {
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			if p := t.Buf.Doc.Path; p != "" && pathWithin(p, prefix) && t.Buf.Doc.Dirty {
				return true
			}
		}
	}
	return false
}

// explorerNewFile creates an empty file under the selected folder (or the
// selected file's folder), then opens it. Typed names may contain "/" to
// create nested folders.
func (a *App) explorerNewFile() {
	row, ok := a.explorerRow()
	if !ok {
		a.toast("Select a folder in the Explorer first", toastInfo)
		return
	}
	baseDir, relDir := a.explorerRowDir(row)
	a.openInput("New File (in "+explorerDirLabel(relDir)+")", "", func(input string) {
		clean, err := validateNewRelName(input)
		if err != nil {
			a.toast("New File: "+err.Error(), toastWarn)
			return
		}
		target := filepath.Join(baseDir, clean)
		if _, err := os.Lstat(target); err == nil {
			a.toast("New File: "+input+" already exists", toastWarn)
			return
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			a.toast("New File failed: "+err.Error(), toastError)
			return
		}
		if err := os.WriteFile(target, nil, 0o644); err != nil {
			a.toast("New File failed: "+err.Error(), toastError)
			return
		}
		a.reloadTree()
		a.revealInTree(target)
		a.refreshGit()
		a.toast("Created "+filepath.ToSlash(clean), toastInfo)
		if err := a.OpenPath(target); err != nil {
			a.toast("Created but could not open: "+err.Error(), toastWarn)
		}
	})
}

func explorerDirLabel(relDir string) string {
	if relDir == "" {
		return "workspace root"
	}
	return relDir
}

// explorerNewFolder creates a directory under the selected folder.
func (a *App) explorerNewFolder() {
	row, ok := a.explorerRow()
	if !ok {
		a.toast("Select a folder in the Explorer first", toastInfo)
		return
	}
	baseDir, relDir := a.explorerRowDir(row)
	a.openInput("New Folder (in "+explorerDirLabel(relDir)+")", "", func(input string) {
		clean, err := validateNewRelName(input)
		if err != nil {
			a.toast("New Folder: "+err.Error(), toastWarn)
			return
		}
		target := filepath.Join(baseDir, clean)
		if _, err := os.Lstat(target); err == nil {
			a.toast("New Folder: "+input+" already exists", toastWarn)
			return
		}
		if err := os.MkdirAll(target, 0o755); err != nil {
			a.toast("New Folder failed: "+err.Error(), toastError)
			return
		}
		a.reloadTree()
		a.revealInTree(target)
		a.refreshGit()
		a.toast("Created folder "+filepath.ToSlash(clean), toastInfo)
	})
}

// explorerRename renames the selected file or directory in place and updates
// every open tab whose path moved.
func (a *App) explorerRename() {
	row, ok := a.explorerRow()
	if !ok {
		a.toast("Select a file or folder in the Explorer first", toastInfo)
		return
	}
	if row.Depth == 0 {
		a.toast("Cannot rename the workspace root", toastWarn)
		return
	}
	oldPath := a.explorerRowAbs(row)
	a.openInput("Rename "+row.Node.Name, row.Node.Name, func(input string) {
		name, err := validateRenameBase(input)
		if err != nil {
			a.toast("Rename: "+err.Error(), toastWarn)
			return
		}
		newPath := filepath.Join(filepath.Dir(oldPath), name)
		if newPath == oldPath {
			return
		}
		if a.anyDirtyTabUnder(oldPath) {
			a.toast("Save or close unsaved files under "+row.Node.Name+" first", toastWarn)
			return
		}
		if _, err := os.Lstat(newPath); err == nil {
			a.toast("Rename: "+name+" already exists", toastWarn)
			return
		}
		if err := os.Rename(oldPath, newPath); err != nil {
			a.toast("Rename failed: "+err.Error(), toastError)
			return
		}
		a.retargetTabs(oldPath, newPath)
		a.reloadTree()
		a.revealInTree(newPath)
		a.refreshGit()
		a.toast("Renamed to "+name, toastInfo)
	})
}

// retargetTabs updates the paths of open tabs after a rename/move.
func (a *App) retargetTabs(oldPath, newPath string) {
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			p := t.Buf.Doc.Path
			if p == "" || !pathWithin(p, oldPath) {
				continue
			}
			np := newPath + strings.TrimPrefix(p, oldPath)
			t.Buf.Doc.Path = np
			// A manual language mode is kept across rename; auto-detected tabs
			// switch to the grammar of the new name.
			a.applyTabLanguage(t)
			a.configureTab(t)
			a.updateGitDiff(t)
		}
	}
}

// nextDuplicatePath implements ttt's copy naming: "<stem> copy<ext>",
// "<stem> copy 2<ext>", ... in the same directory.
func nextDuplicatePath(path string) (string, error) {
	dir := filepath.Dir(path)
	name := filepath.Base(path)
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if stem == "" {
		stem, ext = name, ""
	}
	for n := 1; n <= 1000; n++ {
		suffix := " copy"
		if n > 1 {
			suffix = fmt.Sprintf(" copy %d", n)
		}
		candidate := filepath.Join(dir, stem+suffix+ext)
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("no free duplicate name for %q", name)
}

// copyTree duplicates a directory tree, rejecting sockets/devices.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := dst
		if rel != "." {
			target = filepath.Join(dst, rel)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(target, info.Mode().Perm()|0o700)
		case d.Type()&os.ModeSymlink != 0:
			// Preserve symbolic links as links instead of following them.
			link, lerr := os.Readlink(path)
			if lerr != nil {
				return lerr
			}
			return os.Symlink(link, target)
		case info.Mode().IsRegular():
			return copyRegularFile(path, target, info.Mode())
		default:
			return nil
		}
	})
}

func copyRegularFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	return out.Close()
}

// explorerDuplicate copies the selected item using ttt's "copy"/"copy N"
// naming and selects the new path.
func (a *App) explorerDuplicate() {
	row, ok := a.explorerRow()
	if !ok {
		a.toast("Select a file or folder in the Explorer first", toastInfo)
		return
	}
	if row.Depth == 0 {
		a.toast("Cannot duplicate the workspace root", toastWarn)
		return
	}
	src := a.explorerRowAbs(row)
	info, err := os.Lstat(src)
	if err != nil {
		a.toast("Duplicate failed: "+err.Error(), toastError)
		return
	}
	dst, err := nextDuplicatePath(src)
	if err != nil {
		a.toast("Duplicate failed: "+err.Error(), toastError)
		return
	}
	if info.IsDir() {
		err = copyTree(src, dst)
	} else if info.Mode().IsRegular() {
		err = copyRegularFile(src, dst, info.Mode())
	} else {
		err = errors.New("unsupported item type")
	}
	if err != nil {
		a.toast("Duplicate failed: "+err.Error(), toastError)
		return
	}
	a.reloadTree()
	// Keep the selection on the source row (ttt keeps the original selected),
	// so duplicating again yields "name copy 2.ext".
	a.selectTreeRow(row.Root, row.Node.Rel)
	a.refreshGit()
	a.toast("Duplicated as "+filepath.Base(dst), toastInfo)
}

// closeTabsUnder closes every open tab whose path lies under prefix.
func (a *App) closeTabsUnder(prefix string) {
	for {
		a.syncGroup()
		found := false
		for gi := 0; gi < len(a.groups) && !found; gi++ {
			g := a.groups[gi]
			for ti, t := range g.Tabs {
				p := t.Buf.Doc.Path
				if p == "" || !pathWithin(p, prefix) {
					continue
				}
				if gi != a.activeGroup {
					a.switchGroup(gi)
				}
				a.groups[a.activeGroup].Active = ti
				a.syncGroup()
				a.closeActiveTab()
				found = true
				break
			}
		}
		if !found {
			break
		}
	}
}

// moveToTrash moves path to the OS trash using the app's trash backend.
func (a *App) moveToTrash(path string) error {
	if a.trashMove != nil {
		return a.trashMove(path)
	}
	return os.RemoveAll(path) // never reached in production (trashMove is set)
}

// explorerDelete asks for typed confirmation, moves the selected item to the
// OS trash, closes its tabs and refreshes the Explorer.
func (a *App) explorerDelete() {
	row, ok := a.explorerRow()
	if !ok {
		a.toast("Select a file or folder in the Explorer first", toastInfo)
		return
	}
	if row.Depth == 0 {
		a.toast("Cannot delete the workspace root", toastWarn)
		return
	}
	abs := a.explorerRowAbs(row)
	if a.anyDirtyTabUnder(abs) {
		a.toast("Save or close unsaved files under "+row.Node.Name+" first", toastWarn)
		return
	}
	if a.useTrash {
		a.openInput("Delete "+row.Node.Rel+"? Type yes to move it to Trash", "", func(input string) {
			if !strings.EqualFold(strings.TrimSpace(input), "yes") {
				a.toast("Delete cancelled", toastInfo)
				return
			}
			if err := a.moveToTrash(abs); err != nil {
				a.toast("Cannot move to Trash: "+err.Error(), toastError)
				return
			}
			a.closeTabsUnder(abs)
			a.reloadTree()
			a.refreshGit()
			a.toast("Moved "+row.Node.Name+" to Trash", toastInfo)
		})
		return
	}
	// useTrash=false: permanent deletion still requires the typed confirmation.
	a.openInput("Permanently delete "+row.Node.Rel+"? Type yes to delete (cannot be undone)", "", func(input string) {
		if !strings.EqualFold(strings.TrimSpace(input), "yes") {
			a.toast("Delete cancelled", toastInfo)
			return
		}
		if err := os.RemoveAll(abs); err != nil {
			a.toast("Delete failed: "+err.Error(), toastError)
			return
		}
		a.closeTabsUnder(abs)
		a.reloadTree()
		a.refreshGit()
		a.toast("Deleted "+row.Node.Name+" permanently", toastWarn)
	})
}

// explorerRefresh re-walks the workspace and refreshes git badges.
func (a *App) explorerRefresh() {
	a.reloadTree()
	a.refreshGit()
	a.toast("Explorer refreshed", toastInfo)
}

// explorerCopyPath copies the selected item's absolute path.
func (a *App) explorerCopyPath() {
	row, ok := a.explorerRow()
	if !ok {
		a.toast("Select a file or folder in the Explorer first", toastInfo)
		return
	}
	a.setClipboard(a.explorerRowAbs(row))
	a.toast("Copied path", toastInfo)
}

// openExplorerContextMenu shows the right-click menu for an Explorer row.
func (a *App) openExplorerContextMenu(row TreeRow, mx, my int) {
	title := row.Node.Name
	if row.Depth == 0 {
		title = a.rootName(row.Root)
	}
	items := []menuItem{
		{Label: "New File…", Hint: "a", Run: a.explorerNewFile},
		{Label: "New Folder…", Hint: "A", Run: a.explorerNewFolder},
	}
	if row.Depth > 0 {
		items = append(items,
			menuItem{Label: "Rename…", Hint: "F2", Run: a.explorerRename},
			menuItem{Label: "Duplicate", Hint: "d", Run: a.explorerDuplicate},
			menuItem{Label: "Delete (Trash)…", Hint: "Del", Run: a.explorerDelete},
		)
	}
	items = append(items, menuItem{Label: "Copy Path", Hint: "y", Run: a.explorerCopyPath})
	clickedPath := a.explorerRowAbs(row)
	items = append(items, menuItem{Label: "Open in Terminal", Run: a.openExplorerInTerminal})
	items = append(items, menuItem{Label: "Open with", Submenu: a.appOpenWithMenuItems(clickedPath)})
	items = append(items, menuItem{Label: "Reveal in File Manager", Run: func() { a.revealPath(clickedPath) }})
	if row.Depth == 0 {
		rootPath := a.rowRoot(row)
		items = append(items,
			menuItem{Label: "Add Folder to Workspace…", Run: a.addFolderPrompt},
		)
		if len(a.workspaceRoots()) > 1 {
			rootIdx := row.Root
			items = append(items, menuItem{Label: "Remove Folder from Workspace", Run: func() {
				if err := a.removeWorkspaceFolder(rootIdx); err != nil {
					a.toast("Remove folder: "+err.Error(), toastError)
				}
			}})
		}
		fav := "Add Folder to Favorites"
		if a.isFavoriteFolder(rootPath) {
			fav = "Remove Folder from Favorites"
		}
		items = append(items, menuItem{Label: fav, Run: func() {
			if a.toggleFavoriteFolder(rootPath) {
				a.toast("Added "+a.rootDisplayName(rootPath)+" to favorites", toastInfo)
			} else {
				a.toast("Removed "+a.rootDisplayName(rootPath)+" from favorites", toastInfo)
			}
		}})
		hidden := "Show Hidden Files"
		if a.showHidden {
			hidden = "Hide Hidden Files"
		}
		compact := "Enable Compact Folders"
		if a.compactFolders {
			compact = "Disable Compact Folders"
		}
		ignored := "Hide Git-Ignored Files"
		if a.hideGitIgnored {
			ignored = "Show Git-Ignored Files"
		}
		trash := "Delete Permanently (Trash Off)"
		if !a.useTrash {
			trash = "Delete to Trash (Trash On)"
		}
		items = append(items,
			menuItem{Label: hidden, Run: a.toggleHiddenFiles},
			menuItem{Label: compact, Run: a.toggleCompactFolders},
			menuItem{Label: ignored, Run: a.toggleGitIgnored},
			menuItem{Label: trash, Run: a.toggleUseTrash},
		)
	}
	items = append(items, menuItem{Label: "Refresh", Hint: "r", Run: a.explorerRefresh})
	a.openContextMenu(title, items, mx, my)
}
