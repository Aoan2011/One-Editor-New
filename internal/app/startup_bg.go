package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/finder"
	"github.com/one-editor-new/one-editor-new/internal/scm"
)

// treeSnapshot is the filesystem-walk output computed off the UI goroutine.
type treeSnapshot struct {
	gen            uint64
	empty          bool
	files          []string
	workspaceFiles []fileEntry
	rootsTree      []*TreeNode
	ignoredByRoot  map[string]map[string]bool
}

// treeSnapshotInput is an immutable copy of the workspace settings needed for
// a background tree walk. Capturing it on the UI goroutine keeps the walk free
// of concurrent reads of App fields.
type treeSnapshotInput struct {
	gen              uint64
	roots            []string
	singleFileWindow bool
	root             string
	singleFileFiles  []string
	showHidden       bool
	hideGitIgnored   bool
	compactFolders   bool
	providers        []string
}

func (a *App) captureTreeSnapshotInput() treeSnapshotInput {
	return treeSnapshotInput{
		gen:              a.treeGen,
		roots:            append([]string(nil), a.workspaceRoots()...),
		singleFileWindow: a.singleFileWindow,
		root:             a.root,
		singleFileFiles:  append([]string(nil), a.singleFileFiles...),
		showHidden:       a.showHidden,
		hideGitIgnored:   a.hideGitIgnored,
		compactFolders:   a.compactFolders,
		providers:        append([]string(nil), a.cfg.SCM.Providers...),
	}
}

// startDeferredStartup launches post-first-frame work for FastStartup:
// workspace tree indexing and SCM run off the UI goroutine, while panel
// restoration and plugin discovery run as a queued UI task.
func (a *App) startDeferredStartup() {
	if a.deferredStarted {
		return
	}
	a.deferredStarted = true
	p := a.startup
	if p != nil {
		p.BeginBackground()
		p.BackgroundStart("explorer")
	}
	in := a.captureTreeSnapshotInput()
	go func() {
		snap := computeTreeSnapshot(in)
		a.Post(func() {
			a.applyTreeSnapshot(snap)
			a.completeBackgroundStage("explorer")
		})
	}()

	if p != nil {
		p.BackgroundStart("scm")
	}
	a.refreshGitAsyncDone(func() { a.completeBackgroundStage("scm") })

	a.Post(func() {
		if !a.restoredPanelDone {
			a.restoredPanelDone = true
			a.applyRestoredPanel()
		}
		if p != nil {
			p.BackgroundStart("plugins")
		}
		if a.plugins != nil {
			a.plugins.Refresh()
		}
		a.completeBackgroundStage("plugins")
	})
}

func (a *App) completeBackgroundStage(id string) {
	if a.startup == nil {
		return
	}
	a.startup.BackgroundDone(id)
	if !a.startup.BackgroundComplete() || a.startupReadyToast {
		return
	}
	a.startupReadyToast = true
	elapsed := a.startup.Elapsed()
	if elapsed >= 300*time.Millisecond {
		a.toast(fmt.Sprintf("Workspace ready · %d ms", elapsed.Milliseconds()), toastInfo)
	}
}

func nestedRootRelsFor(roots []string, i int) []string {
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

// computeTreeSnapshot walks the workspace using only the captured input so it
// is safe to run off the UI goroutine.
func computeTreeSnapshot(in treeSnapshotInput) treeSnapshot {
	snap := treeSnapshot{gen: in.gen, ignoredByRoot: map[string]map[string]bool{}}
	roots := in.roots
	if len(roots) == 0 || (len(roots) == 1 && roots[0] == "") {
		snap.empty = true
		return snap
	}
	if in.singleFileWindow {
		root := in.root
		var files []string
		for _, f := range in.singleFileFiles {
			if rel, err := filepath.Rel(root, f); err == nil && !strings.HasPrefix(rel, "..") {
				slash := filepath.ToSlash(rel)
				files = append(files, slash)
				snap.workspaceFiles = append(snap.workspaceFiles, fileEntry{Root: 0, Rel: slash})
			}
		}
		snap.files = files
		node := buildTree(root, files, nil)
		markTreeRoot(node, 0)
		snap.rootsTree = []*TreeNode{node}
		return snap
	}
	for i, root := range roots {
		files := finder.WalkOpts(root, 20000, in.showHidden)
		dirs := finder.WalkDirsOpts(root, 5000, in.showHidden)
		if nested := nestedRootRelsFor(roots, i); len(nested) > 0 {
			files, dirs = filterNestedPaths(files, dirs, nested)
		}
		if in.hideGitIgnored {
			ign := map[string]bool{}
			if prov := scm.Detect(root, in.providers); prov != nil {
				ign = prov.Ignored(root)
			}
			snap.ignoredByRoot[root] = ign
			files, dirs = filterIgnoredPaths(files, dirs, ign)
		}
		if i == 0 {
			snap.files = files
		}
		for _, rel := range files {
			snap.workspaceFiles = append(snap.workspaceFiles, fileEntry{Root: i, Rel: rel})
		}
		node := buildTree(root, files, dirs)
		if in.compactFolders {
			compactTree(node)
		}
		markTreeRoot(node, i)
		snap.rootsTree = append(snap.rootsTree, node)
	}
	return snap
}

// applyTreeSnapshot installs a snapshot on the UI goroutine and rebuilds the
// visible flattened rows using the current expansion and filter state.
func (a *App) applyTreeSnapshot(snap treeSnapshot) {
	if snap.gen != a.treeGen {
		// Workspace roots or the single-file set changed while the snapshot was
		// being computed; walk the current workspace instead of installing
		// stale data.
		a.reloadTree()
		return
	}
	a.ignoredByRoot = snap.ignoredByRoot
	if a.ignoredByRoot == nil {
		a.ignoredByRoot = map[string]map[string]bool{}
	}
	a.files = snap.files
	a.workspaceFiles = snap.workspaceFiles
	a.rootsTree = snap.rootsTree
	if snap.empty || len(snap.rootsTree) == 0 {
		a.tree = nil
		a.filesLoaded = false
		return
	}
	a.filesLoaded = true
	a.rebuildTreeRows()
	if a.autoReveal {
		a.autoRevealActive()
	}
}
