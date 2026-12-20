package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/git"
)

// defaultReveal opens the platform file manager with path selected (or its
// containing folder for directories).
func defaultReveal(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case "windows":
		if info.IsDir() {
			return exec.Command("explorer", abs).Start()
		}
		return exec.Command("explorer", "/select,"+abs).Start()
	case "darwin":
		if info.IsDir() {
			return exec.Command("open", abs).Start()
		}
		return exec.Command("open", "-R", abs).Start()
	default:
		dir := abs
		if !info.IsDir() {
			dir = filepath.Dir(abs)
		}
		return exec.Command("xdg-open", dir).Start()
	}
}

// explorerReveal reveals the selected Explorer row in the platform file
// manager.
func (a *App) explorerReveal() {
	row, ok := a.explorerRow()
	if !ok {
		a.toast("Select a file or folder in the Explorer first", toastInfo)
		return
	}
	a.revealPath(a.explorerRowAbs(row))
}

// revealPath calls the injected/platform reveal function.
func (a *App) revealPath(path string) {
	fn := a.revealFunc
	if fn == nil {
		fn = defaultReveal
	}
	if err := fn(path); err != nil {
		a.toast("Reveal failed: "+err.Error(), toastError)
		return
	}
	a.toast("Revealed "+filepath.Base(path)+" in file manager", toastInfo)
}

// toggleHiddenFiles shows or hides dot-folders/files in the Explorer and
// persists the choice in state.json.
func (a *App) toggleHiddenFiles() {
	a.showHidden = !a.showHidden
	a.reloadTree()
	a.saveState()
	if a.showHidden {
		a.toast("Explorer: showing hidden files", toastInfo)
	} else {
		a.toast("Explorer: hidden files hidden", toastInfo)
	}
}

// toggleCompactFolders enables or disables single-child directory chain
// compaction and persists the choice in state.json.
func (a *App) toggleCompactFolders() {
	a.compactFolders = !a.compactFolders
	a.reloadTree()
	a.saveState()
	if a.compactFolders {
		a.toast("Explorer: compact folders on", toastInfo)
	} else {
		a.toast("Explorer: compact folders off", toastInfo)
	}
}

// toggleGitIgnored hides or shows git-ignored files in the Explorer and
// persists the choice in state.json.
func (a *App) toggleGitIgnored() {
	a.hideGitIgnored = !a.hideGitIgnored
	a.reloadTree()
	a.saveState()
	if a.hideGitIgnored {
		a.toast("Explorer: hiding git-ignored files", toastInfo)
	} else {
		a.toast("Explorer: showing git-ignored files", toastInfo)
	}
}

// toggleUseTrash switches Explorer Delete between moving items to the OS trash
// (default) and permanent deletion (still requires typing "yes").
func (a *App) toggleUseTrash() {
	a.useTrash = !a.useTrash
	a.saveState()
	if a.useTrash {
		a.toast("Explorer: Delete moves items to Trash", toastInfo)
	} else {
		a.toast("Explorer: Delete removes items permanently", toastWarn)
	}
}

// toggleAutoReveal toggles Follow Active File (autoReveal).
func (a *App) toggleAutoReveal() {
	a.autoReveal = !a.autoReveal
	a.saveState()
	if a.autoReveal {
		a.toast("Explorer: auto reveal active file on", toastInfo)
		a.autoRevealActive()
	} else {
		a.toast("Explorer: auto reveal active file off", toastInfo)
	}
}

// autoRevealActive selects and expands the active tab's file in the Explorer
// when Follow Active File is enabled. It never moves keyboard focus.
func (a *App) autoRevealActive() {
	if !a.autoReveal {
		return
	}
	t := a.ActiveTab()
	if t == nil || t.Buf == nil || t.Buf.Doc.Path == "" {
		return
	}
	a.revealInTree(t.Buf.Doc.Path)
}

// favoriteActiveRoot adds or removes the active tab's workspace folder from
// the favorites list.
func (a *App) toggleFavoriteRootPrompt() {
	roots := a.workspaceRoots()
	if len(roots) == 0 {
		return
	}
	items := make([]PaletteItem, 0, len(roots))
	for i, r := range roots {
		idx := i
		label := a.rootName(i)
		detail := r
		if a.isFavoriteFolder(r) {
			detail = "★ " + detail
		}
		items = append(items, PaletteItem{
			Label:     label,
			Detail:    detail,
			Icon:      "\uf005",
			IconColor: "yellow",
			Run: func() {
				if a.toggleFavoriteFolder(roots[idx]) {
					a.toast("Added "+a.rootName(idx)+" to favorites", toastInfo)
				} else {
					a.toast("Removed "+a.rootName(idx)+" from favorites", toastInfo)
				}
			},
		})
	}
	a.openPalette("Favorite Folders", "favorites", items)
}

// gitClonePrompt asks for a repository URL and target directory, then clones
// asynchronously and adds the clone as a workspace folder.
func (a *App) gitClonePrompt() {
	a.openInput("Git Clone — repository URL", "", func(url string) {
		url = strings.TrimSpace(url)
		if url == "" {
			return
		}
		base := a.root
		if base == "" {
			base, _ = os.Getwd()
		}
		name := cloneDirName(url)
		a.openInput("Git Clone — target directory", filepath.Join(base, name), func(dir string) {
			dir = strings.TrimSpace(dir)
			if dir == "" {
				return
			}
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(base, dir)
			}
			a.gitCloneAsync(url, dir)
		})
	})
}

// cloneDirName derives a default directory name from a clone URL.
func cloneDirName(url string) string {
	u := strings.TrimRight(strings.TrimSpace(url), "/\\")
	if i := strings.LastIndexAny(u, "/\\:"); i >= 0 {
		u = u[i+1:]
	}
	u = strings.TrimSuffix(u, ".git")
	if u == "" {
		return "repo"
	}
	return u
}

// gitCloneAsync clones url into dir off the UI goroutine, then adds the new
// folder to the workspace.
func (a *App) gitCloneAsync(url, dir string) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		a.toast("Clone failed: "+err.Error(), toastError)
		return
	}
	a.toast("Cloning "+url+"…", toastInfo)
	go func() {
		cerr := a.cloneRepo(url, abs)
		a.Post(func() {
			if cerr != nil {
				a.toast("Clone failed: "+cerr.Error(), toastError)
				return
			}
			added, aerr := a.addWorkspaceFolder(abs)
			if aerr != nil {
				a.toast("Cloned, but could not open folder: "+aerr.Error(), toastWarn)
				return
			}
			if !added {
				a.toast("Cloned into "+abs+" (already in workspace)", toastInfo)
				return
			}
			a.toast("Cloned "+cloneDirName(url)+" into "+abs, toastInfo)
		})
	}()
}

// cloneRepo is the clone hook; tests may replace it.
func (a *App) cloneRepo(url, dir string) error {
	if a.cloneFn != nil {
		return a.cloneFn(url, dir)
	}
	if !git.Available() {
		return errors.New("git is not installed")
	}
	return git.Clone(url, dir)
}
