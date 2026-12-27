package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/git"
	"github.com/one-editor-new/one-editor-new/internal/scm"
)

const historyPageSize = 10

// changeRowKind identifies one row of the Source Control sidebar model.
type changeRowKind int

const (
	changeRepo changeRowKind = iota
	changeCommitBox
	changeSection
	changeFile
	changeFolder
	changeHistoryHeader
	changeCommit
	changeLoadOlder
	changeNoChanges
	// GitHub pull request review rows (T6-14).
	changePRHeader
	changePRMeta
	changePRFile
)

// changeRow is one selectable line in the Changes panel. The model is rebuilt
// from repository state for drawing, keyboard and mouse handling.
type changeRow struct {
	kind      changeRowKind
	root      int
	section   string // "staged" or "changes"
	path      string // repo-relative path or folder prefix
	staged    bool
	untracked bool
	unmerged  bool
	code      byte
	depth     int
	key       string
	count     int
	commit    git.Commit
	label     string
	prIndex   int
}

// changeButton is a clickable inline button recorded while drawing a row.
type changeButton struct {
	rect    Rect
	row     int    // model row index
	action  string // stage, unstage, discard, loadOlder, repoMenu
	root    int
	section string
	path    string
	staged  bool
}

// changeEntry is kept for older callers: one changed file row.
type changeEntry struct {
	Rel      string
	Code     byte
	Root     int
	Header   bool
	RootName string
}

// changeEntries lists changed files sorted by path, or workspace-folder
// header rows in multi-root workspaces.
func (a *App) changeEntries() []changeEntry {
	roots := a.workspaceRoots()
	if len(roots) <= 1 {
		out := make([]changeEntry, 0, len(a.gitEntries))
		for rel, e := range a.gitEntries {
			out = append(out, changeEntry{Rel: rel, Code: e.Code})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
		return out
	}
	var out []changeEntry
	for i, root := range roots {
		st := a.rootGit(root)
		if st == nil || !st.isGit || len(st.changes) == 0 {
			continue
		}
		out = append(out, changeEntry{Root: i, Header: true, RootName: a.rootName(i)})
		for _, c := range st.changes {
			out = append(out, changeEntry{Root: i, Rel: c.Path, Code: c.Code})
		}
	}
	return out
}

// --- model ---

func (a *App) changeSectionChanges(root int, section string) []git.Change {
	roots := a.workspaceRoots()
	if root < 0 || root >= len(roots) {
		return nil
	}
	st := a.rootGit(roots[root])
	if st == nil || !st.isGit {
		return nil
	}
	var out []git.Change
	for _, c := range st.changes {
		if section == "staged" {
			if c.Staged && !c.Unmerged {
				out = append(out, c)
			}
		} else if c.Unmerged || c.Unstaged {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func changeRowCode(c git.Change) byte {
	if c.Untracked {
		return 'U'
	}
	if c.Unmerged {
		return '!'
	}
	return c.Code
}

func changeRepoCollapsedKey(root int) string              { return fmt.Sprintf("%d:repo", root) }
func changeSectionCollapsedKey(root int, s string) string { return fmt.Sprintf("%d:%s", root, s) }
func changeTreeKey(root int, section, path string) string {
	return fmt.Sprintf("%d:%s:%s", root, section, path)
}

// changeModel builds the selectable rows of the Source Control view.
func (a *App) changeModel() []changeRow {
	roots := a.workspaceRoots()
	var rows []changeRow
	multi := len(roots) > 1
	for ri, root := range roots {
		st := a.rootGit(root)
		if st == nil || !st.isGit {
			continue
		}
		label := st.branch
		if st.providerName == "jj" {
			label = "jj · " + label
		}
		if multi {
			label = a.rootName(ri) + "  " + label
		}
		rows = append(rows, changeRow{kind: changeRepo, root: ri, label: label})
		if a.changeCollapsed[changeRepoCollapsedKey(ri)] {
			continue
		}
		rows = append(rows, changeRow{kind: changeCommitBox, root: ri})
		for pi, rev := range a.prReviews {
			if rev.rootIdx != ri {
				continue
			}
			label := fmt.Sprintf("PR #%d", rev.number)
			switch {
			case rev.loading:
				label += " · Loading…"
			case rev.errText != "":
				label += " · Failed"
			default:
				label += " · " + rev.pr.Title
			}
			rows = append(rows, changeRow{kind: changePRHeader, root: ri, prIndex: pi, label: label})
			meta := ""
			switch {
			case rev.loading:
				meta = "Fetching from GitHub…"
			case rev.errText != "":
				meta = rev.errText
			default:
				meta = rev.pr.StatusLabel()
				if rev.pr.Author != "" {
					meta += " · " + rev.pr.Author
				}
				if rev.pr.HeadRef != "" || rev.pr.BaseRef != "" {
					meta += " · " + rev.pr.HeadRef + " → " + rev.pr.BaseRef
				}
				meta += fmt.Sprintf(" · +%d −%d · %d files", rev.pr.Additions, rev.pr.Deletions, len(rev.files))
			}
			rows = append(rows, changeRow{kind: changePRMeta, root: ri, prIndex: pi, label: meta})
			if !rev.loading && rev.errText == "" {
				for _, pf := range rev.files {
					rows = append(rows, changeRow{
						kind:    changePRFile,
						root:    ri,
						section: "pr",
						path:    pf.Filename,
						prIndex: pi,
						code:    pf.ChangeCode(),
						label:   pf.Filename,
					})
				}
			}
		}
		staged := a.changeSectionChanges(ri, "staged")
		unstaged := a.changeSectionChanges(ri, "changes")
		if st.provider != nil && !st.provider.SupportsStaging() {
			staged = nil
		}
		if len(staged) == 0 && len(unstaged) == 0 {
			rows = append(rows, changeRow{kind: changeNoChanges, root: ri})
		}
		sections := []struct {
			name  string
			items []git.Change
		}{{"staged", staged}, {"changes", unstaged}}
		if st.provider != nil && !st.provider.SupportsStaging() {
			sections = sections[1:]
		}
		for _, sec := range sections {
			if len(staged) == 0 && len(unstaged) == 0 {
				break
			}
			rows = append(rows, changeRow{
				kind:    changeSection,
				root:    ri,
				section: sec.name,
				count:   len(sec.items),
				label:   sec.name,
			})
			if a.changeCollapsed[changeSectionCollapsedKey(ri, sec.name)] {
				continue
			}
			if a.cfg.Git.FileView == "tree" {
				rows = append(rows, a.changeTreeRows(ri, sec.name, sec.items)...)
			} else {
				for _, c := range sec.items {
					rows = append(rows, changeFileRow(ri, sec.name, c, 0))
				}
			}
		}
		if st.head != "" {
			rows = append(rows, changeRow{kind: changeHistoryHeader, root: ri, count: len(st.commits)})
			for _, c := range st.commits {
				rows = append(rows, changeRow{kind: changeCommit, root: ri, commit: c})
			}
			if !st.historyDone {
				rows = append(rows, changeRow{kind: changeLoadOlder, root: ri})
			}
		}
	}
	return rows
}

func changeFileRow(root int, section string, c git.Change, depth int) changeRow {
	return changeRow{
		kind:      changeFile,
		root:      root,
		section:   section,
		path:      c.Path,
		staged:    section == "staged",
		untracked: c.Untracked,
		unmerged:  c.Unmerged,
		code:      changeRowCode(c),
		depth:     depth,
	}
}

type changeDir struct {
	name  string
	path  string
	dirs  map[string]*changeDir
	files []git.Change
}

func (a *App) changeTreeRows(root int, section string, items []git.Change) []changeRow {
	base := &changeDir{dirs: map[string]*changeDir{}}
	for _, c := range items {
		parts := strings.Split(c.Path, "/")
		cur := base
		for i := 0; i < len(parts)-1; i++ {
			p := parts[i]
			next := cur.dirs[p]
			if next == nil {
				next = &changeDir{name: p, path: joinSlash(cur.path, p), dirs: map[string]*changeDir{}}
				cur.dirs[p] = next
			}
			cur = next
		}
		cur.files = append(cur.files, c)
	}
	var rows []changeRow
	var walk func(d *changeDir, depth int)
	walk = func(d *changeDir, depth int) {
		names := make([]string, 0, len(d.dirs))
		for n := range d.dirs {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			child := d.dirs[n]
			count := len(changeTreeFiles(child))
			key := changeTreeKey(root, section, child.path)
			rows = append(rows, changeRow{
				kind:    changeFolder,
				root:    root,
				section: section,
				path:    child.path,
				staged:  section == "staged",
				count:   count,
				depth:   depth,
				key:     key,
				label:   child.name,
			})
			open, ok := a.changeTreeOpen[key]
			if !ok {
				open = true
			}
			if open {
				walk(child, depth+1)
			}
		}
		sort.Slice(d.files, func(i, j int) bool { return d.files[i].Path < d.files[j].Path })
		for _, c := range d.files {
			rows = append(rows, changeFileRow(root, section, c, depth))
		}
	}
	walk(base, 0)
	return rows
}

func changeTreeFiles(d *changeDir) []git.Change {
	var out []git.Change
	out = append(out, d.files...)
	for _, c := range d.dirs {
		out = append(out, changeTreeFiles(c)...)
	}
	return out
}

func joinSlash(a, b string) string {
	if a == "" {
		return b
	}
	return a + "/" + b
}

// selectedChangeRow returns the row at sideSel, clamping the selection.
func (a *App) selectedChangeRow() (changeRow, []changeRow, int, bool) {
	rows := a.changeModel()
	if len(rows) == 0 {
		return changeRow{}, rows, 0, false
	}
	a.sideSel = clampInt(a.sideSel, 0, len(rows)-1)
	return rows[a.sideSel], rows, a.sideSel, true
}

func (a *App) activeGitRoot() int {
	roots := a.workspaceRoots()
	if len(roots) <= 1 {
		return 0
	}
	if t := a.ActiveTab(); t != nil && t.Buf != nil && t.Buf.Doc.Path != "" {
		if idx, _, ok := a.rootForPath(t.Buf.Doc.Path); ok && idx < len(roots) {
			if st := a.rootGit(roots[idx]); st != nil && st.isGit {
				return idx
			}
		}
	}
	for i, root := range roots {
		if st := a.rootGit(root); st != nil && st.isGit {
			return i
		}
	}
	return 0
}

func (a *App) gitRootForRow(r changeRow) int {
	roots := a.workspaceRoots()
	if len(roots) == 0 {
		return 0
	}
	return clampInt(r.root, 0, len(roots)-1)
}

// --- loading / history ---

// loadRootGitState computes the source-control snapshot of one workspace
// folder using prov (git or jj). It runs off the UI goroutine from
// refreshGitAsync, so it only reads its arguments and a.prev snapshots passed
// in.
func (a *App) loadRootGitState(root string, prov scm.Provider, prev *rootGitState, resetHistory bool) *rootGitState {
	if prov == nil {
		return &rootGitState{entries: map[string]git.Entry{}, providerName: "none"}
	}
	branch := prov.Branch(root)
	isRepo := branch != ""
	if prov.Name() == "jj" {
		// Detection only returns the jj provider for colocated repositories.
		isRepo = true
	}
	st := &rootGitState{branch: branch, isGit: isRepo, provider: prov, providerName: prov.Name()}
	if !st.isGit {
		st.entries = map[string]git.Entry{}
		return st
	}
	changes := prov.Changes(root)
	st.changes = changes
	entries := make(map[string]git.Entry, len(changes))
	for _, c := range changes {
		e := git.Entry{X: c.X, Y: c.Y, Code: c.Code}
		entries[c.Path] = e
		if c.OrigPath != "" {
			entries[c.OrigPath] = e
		}
	}
	st.entries = entries
	st.head = prov.Head(root)
	st.stamp = prov.MetadataStamp(root)
	if prev != nil && prev.isGit && prev.providerName == st.providerName && prev.head == st.head && !resetHistory && len(prev.commits) > 0 {
		st.commits = append([]git.Commit(nil), prev.commits...)
		st.historyLoaded = prev.historyLoaded
		st.historyDone = prev.historyDone
	} else if st.head != "" {
		page := prov.Log(root, historyPageSize, 0)
		st.commits = page
		st.historyLoaded = len(page)
		st.historyDone = len(page) < historyPageSize
	} else {
		st.historyDone = true
	}
	return st
}

func sameChanges(a, b []git.Change) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// loadOlderCommits appends the next history page for root.
func (a *App) loadOlderCommits(root int) bool {
	roots := a.workspaceRoots()
	if root < 0 || root >= len(roots) {
		return false
	}
	st := a.rootGit(roots[root])
	if st == nil || !st.isGit || st.historyDone {
		return false
	}
	prov := st.provider
	if prov == nil {
		prov = scm.Git()
	}
	page := prov.Log(roots[root], historyPageSize, len(st.commits))
	if len(page) == 0 {
		st.historyDone = true
		return false
	}
	st.commits = append(st.commits, page...)
	st.historyLoaded = len(st.commits)
	if len(page) < historyPageSize {
		st.historyDone = true
	}
	return true
}

// --- staging / discarding / committing ---

func conflictMarkerPresent(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return false
	}
	text := string(data)
	return strings.Contains(text, "<<<<<<<") && strings.Contains(text, "=======") && strings.Contains(text, ">>>>>>>")
}

func (a *App) rowChangeMap(root int, section string) map[string]git.Change {
	m := map[string]git.Change{}
	for _, c := range a.changeSectionChanges(root, section) {
		m[c.Path] = c
	}
	return m
}

// rowTargetPaths returns the paths a row action applies to.
func (a *App) rowTargetPaths(r changeRow) []string {
	roots := a.workspaceRoots()
	if r.root < 0 || r.root >= len(roots) {
		return nil
	}
	switch r.kind {
	case changeFile:
		return []string{r.path}
	case changeFolder:
		var out []string
		for _, c := range a.changeSectionChanges(r.root, r.section) {
			if strings.HasPrefix(c.Path, r.path+"/") {
				out = append(out, c.Path)
			}
		}
		return out
	case changeSection:
		var out []string
		for _, c := range a.changeSectionChanges(r.root, r.section) {
			out = append(out, c.Path)
		}
		return out
	}
	return nil
}

func (a *App) stagePathsWithConfirm(root int, paths []string, unstage bool) {
	roots := a.workspaceRoots()
	if root < 0 || root >= len(roots) || len(paths) == 0 {
		return
	}
	dir := roots[root]
	if !a.stagingSupported(root) {
		a.toast("Jujutsu has no staging area — all changes are committed together (press c)", toastInfo)
		return
	}
	if !unstage {
		var marked []string
		changes := a.rowChangeMap(root, "changes")
		for _, p := range paths {
			c, ok := changes[p]
			if ok && c.Unmerged && conflictMarkerPresent(filepath.Join(dir, filepath.FromSlash(p))) {
				marked = append(marked, p)
			}
		}
		if len(marked) > 0 {
			a.openInput(fmt.Sprintf("Stage %d conflicted file(s) that still contain conflict markers? Type y to confirm", len(marked)), "", func(in string) {
				if !isYes(in) {
					return
				}
				a.doStagePaths(root, paths, false)
			})
			return
		}
	}
	a.doStagePaths(root, paths, unstage)
}

func isYes(in string) bool {
	switch strings.ToLower(strings.TrimSpace(in)) {
	case "y", "yes":
		return true
	}
	return false
}

// stagingSupported reports whether the root's provider has a staging area.
func (a *App) stagingSupported(root int) bool {
	roots := a.workspaceRoots()
	if root < 0 || root >= len(roots) {
		return false
	}
	prov := a.rootSCM(roots[root])
	if prov == nil {
		return true
	}
	return prov.SupportsStaging()
}

func (a *App) doStagePaths(root int, paths []string, unstage bool) {
	roots := a.workspaceRoots()
	if root < 0 || root >= len(roots) {
		return
	}
	prov := a.rootSCM(roots[root])
	if prov == nil {
		prov = scm.Git()
	}
	if !prov.SupportsStaging() {
		a.toast("Jujutsu has no staging area — all changes are committed together (press c)", toastInfo)
		return
	}
	var err error
	if unstage {
		err = prov.Unstage(roots[root], paths...)
	} else {
		err = prov.Stage(roots[root], paths...)
	}
	if err != nil {
		a.toast("Git failed: "+err.Error(), toastError)
		return
	}
	verb := "Staged"
	if unstage {
		verb = "Unstaged"
	}
	a.toast(fmt.Sprintf("%s %d file(s)", verb, len(paths)), toastInfo)
	a.afterGitMutation(root, nil)
}

func (a *App) stageRow(r changeRow) {
	switch r.kind {
	case changeFile:
		a.stagePathsWithConfirm(r.root, []string{r.path}, r.section == "staged")
	case changeFolder, changeSection:
		paths := a.rowTargetPaths(r)
		a.stagePathsWithConfirm(r.root, paths, r.section == "staged")
	case changeCommitBox:
		a.focusCommitBox(r.root)
	}
}

func (a *App) stageAllAction(root int, unstage bool) {
	paths := a.rowTargetPaths(changeRow{kind: changeSection, root: root, section: "changes"})
	if unstage {
		paths = a.rowTargetPaths(changeRow{kind: changeSection, root: root, section: "staged"})
	}
	if len(paths) == 0 {
		if unstage {
			a.toast("Nothing staged to unstage", toastInfo)
		} else {
			a.toast("Nothing to stage", toastInfo)
		}
		return
	}
	a.stagePathsWithConfirm(root, paths, unstage)
}

func (a *App) discardPaths(root int, paths []string) {
	roots := a.workspaceRoots()
	if root < 0 || root >= len(roots) || len(paths) == 0 {
		return
	}
	dir := roots[root]
	changes := a.rowChangeMap(root, "changes")
	// Unmerged entries are skipped by discard.
	var targets []git.Change
	for _, p := range paths {
		c, ok := changes[p]
		if !ok || c.Unmerged {
			continue
		}
		targets = append(targets, c)
	}
	if len(targets) == 0 {
		a.toast("Nothing to discard (conflicted files are skipped)", toastInfo)
		return
	}
	prov := a.rootSCM(dir)
	if prov == nil {
		prov = scm.Git()
	}
	isJJ := prov.Name() == "jj"
	var failed []string
	for _, c := range targets {
		if err := prov.DiscardPath(dir, c.Path, c.Untracked); err != nil {
			failed = append(failed, c.Path)
		}
	}
	if len(failed) > 0 {
		if isJJ {
			a.toast(fmt.Sprintf("Restore failed for %d file(s): %s", len(failed), failed[0]), toastError)
		} else {
			a.toast(fmt.Sprintf("Discard failed for %d file(s): %s", len(failed), failed[0]), toastError)
		}
	} else if isJJ {
		a.toast(fmt.Sprintf("Restored %d file(s) — jj undo can revert", len(targets)), toastInfo)
	} else {
		a.toast(fmt.Sprintf("Discarded %d file(s)", len(targets)), toastInfo)
	}
	var rels []string
	for _, c := range targets {
		rels = append(rels, c.Path)
	}
	a.afterGitMutation(root, rels)
}

func (a *App) discardRow(r changeRow) {
	var paths []string
	switch r.kind {
	case changeFile:
		if r.staged {
			a.toast("Discard only applies to unstaged changes", toastInfo)
			return
		}
		if r.unmerged {
			a.toast("Conflicted files cannot be discarded", toastWarn)
			return
		}
		paths = []string{r.path}
	case changeFolder, changeSection:
		if r.section == "staged" {
			a.toast("Discard only applies to unstaged changes", toastInfo)
			return
		}
		paths = a.rowTargetPaths(r)
		// Filter unmerged entries out for the prompt count.
		var keep []string
		changes := a.rowChangeMap(r.root, "changes")
		for _, p := range paths {
			if c, ok := changes[p]; ok && !c.Unmerged {
				keep = append(keep, p)
			}
		}
		paths = keep
		if len(paths) == 0 {
			a.toast("Nothing to discard (conflicted files are skipped)", toastInfo)
			return
		}
	default:
		return
	}
	what := r.path
	if r.kind != changeFile {
		what = fmt.Sprintf("%d files", len(paths))
	}
	if a.providerIsJj(rootsAt(a, r.root)) {
		a.openInput("Restore "+what+" from the parent revision? jj undo can revert this. Type y to confirm", "", func(in string) {
			if !isYes(in) {
				return
			}
			a.discardPaths(r.root, paths)
		})
		return
	}
	a.openInput("Discard changes to "+what+"? This cannot be undone. Type y to confirm", "", func(in string) {
		if !isYes(in) {
			return
		}
		a.discardPaths(r.root, paths)
	})
}

func (a *App) discardAllAction(root int) {
	paths := a.rowTargetPaths(changeRow{kind: changeSection, root: root, section: "changes"})
	changes := a.rowChangeMap(root, "changes")
	var keep []string
	for _, p := range paths {
		if c, ok := changes[p]; ok && !c.Unmerged {
			keep = append(keep, p)
		}
	}
	if len(keep) == 0 {
		a.toast("Nothing to discard (conflicted files are skipped)", toastInfo)
		return
	}
	if a.providerIsJj(rootsAt(a, root)) {
		a.openInput(fmt.Sprintf("Restore all %d change(s) in %s from the parent revision? jj undo can revert this. Type y to confirm", len(keep), a.rootName(root)), "", func(in string) {
			if !isYes(in) {
				return
			}
			a.discardPaths(root, keep)
		})
		return
	}
	a.openInput(fmt.Sprintf("Discard all %d unstaged change(s) in %s? Type y to confirm", len(keep), a.rootName(root)), "", func(in string) {
		if !isYes(in) {
			return
		}
		a.discardPaths(root, keep)
	})
}

// afterGitMutation refreshes git state and reloads affected clean tabs.
func (a *App) afterGitMutation(root int, discardedRel []string) {
	a.refreshGitWith(false)
	if len(discardedRel) > 0 {
		roots := a.workspaceRoots()
		if root >= 0 && root < len(roots) {
			dir := roots[root]
			for _, rel := range discardedRel {
				full := filepath.Join(dir, filepath.FromSlash(rel))
				for _, t := range a.tabs {
					if t != nil && t.Term == nil && samePath(t.Buf.Doc.Path, full) {
						a.reloadTabFromDisk(t)
						a.updateGitDiff(t)
					}
				}
			}
		}
	}
	for _, t := range a.tabs {
		a.updateGitDiff(t)
	}
}

// focusCommitBox gives keyboard focus to the inline commit input of root.
func (a *App) focusCommitBox(root int) {
	roots := a.workspaceRoots()
	if root < 0 || root >= len(roots) {
		return
	}
	a.sidebarVisible = true
	a.sidebarView = sidebarChanges
	a.focus = focusExplorer
	a.commitEditRoot = root
	if _, ok := a.commitCursors[root]; !ok {
		a.commitCursors[root] = len([]rune(a.commitMsgs[root]))
	}
	rows := a.changeModel()
	for i, r := range rows {
		if r.kind == changeCommitBox && r.root == root {
			a.sideSel = i
			break
		}
	}
}

func (a *App) commitMessageRunes(root int) []rune {
	return []rune(a.commitMsgs[root])
}

func (a *App) setCommitMessage(root int, runes []rune) {
	msg := string(runes)
	a.commitMsgs[root] = msg
	cur := clampInt(a.commitCursors[root], 0, len(runes))
	// Editing a recalled history message stops the cycling.
	a.commitHistIdx[root] = -1
	a.commitCursors[root] = cur
}

func (a *App) cycleCommitHistory(root int, older bool) {
	roots := a.workspaceRoots()
	if root < 0 || root >= len(roots) {
		return
	}
	st := a.rootGit(roots[root])
	if st == nil || len(st.commits) == 0 {
		return
	}
	idx, ok := a.commitHistIdx[root]
	if !ok || idx < 0 {
		idx = -1
	}
	if older {
		if idx < 0 {
			a.commitHistOrig[root] = a.commitMsgs[root]
		}
		next := idx + 1
		for next >= len(st.commits) && !st.historyDone {
			if !a.loadOlderCommits(root) {
				break
			}
			st = a.rootGit(roots[root])
		}
		if next >= len(st.commits) {
			return
		}
		a.commitHistIdx[root] = next
		msg := st.commits[next].Subject
		a.commitMsgs[root] = msg
		a.commitCursors[root] = len([]rune(msg))
		return
	}
	if idx < 0 {
		return
	}
	if idx == 0 {
		a.commitHistIdx[root] = -1
		msg := a.commitHistOrig[root]
		a.commitMsgs[root] = msg
		a.commitCursors[root] = len([]rune(msg))
		return
	}
	next := idx - 1
	a.commitHistIdx[root] = next
	msg := st.commits[next].Subject
	a.commitMsgs[root] = msg
	a.commitCursors[root] = len([]rune(msg))
}

func (a *App) handleCommitBoxKey(ev *tcell.EventKey) {
	root := a.commitEditRoot
	if root < 0 {
		return
	}
	runes := a.commitMessageRunes(root)
	cur := clampInt(a.commitCursors[root], 0, len(runes))
	switch ev.Key() {
	case tcell.KeyEscape:
		a.commitEditRoot = -1
		a.commitHistIdx[root] = -1
		return
	case tcell.KeyEnter:
		a.commitChanges(root)
		return
	case tcell.KeyUp:
		a.cycleCommitHistory(root, true)
		return
	case tcell.KeyDown:
		a.cycleCommitHistory(root, false)
		return
	case tcell.KeyLeft:
		a.commitCursors[root] = max(0, cur-1)
		return
	case tcell.KeyRight:
		a.commitCursors[root] = min(len(runes), cur+1)
		return
	case tcell.KeyHome, tcell.KeyCtrlA:
		a.commitCursors[root] = 0
		return
	case tcell.KeyEnd, tcell.KeyCtrlE:
		a.commitCursors[root] = len(runes)
		return
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if cur > 0 {
			runes = append(runes[:cur-1], runes[cur:]...)
			a.commitCursors[root] = cur - 1
			a.setCommitMessage(root, runes)
		}
		return
	case tcell.KeyDelete:
		if cur < len(runes) {
			runes = append(runes[:cur], runes[cur+1:]...)
			a.setCommitMessage(root, runes)
		}
		return
	case tcell.KeyRune:
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return
		}
		ins := []rune(ev.Str())
		out := make([]rune, 0, len(runes)+len(ins))
		out = append(out, runes[:cur]...)
		out = append(out, ins...)
		out = append(out, runes[cur:]...)
		a.commitCursors[root] = cur + len(ins)
		a.setCommitMessage(root, out)
		// setCommitMessage clamped cursor then we applied offset; ensure.
		a.commitCursors[root] = cur + len(ins)
		return
	}
}

func (a *App) commitChanges(root int) {
	roots := a.workspaceRoots()
	if root < 0 || root >= len(roots) {
		return
	}
	msg := strings.TrimSpace(a.commitMsgs[root])
	if msg == "" {
		a.toast("Commit message required", toastWarn)
		return
	}
	dir := roots[root]
	prov := a.rootSCM(dir)
	if prov == nil {
		prov = scm.Git()
	}
	if prov.SupportsStaging() {
		if n := len(a.changeSectionChanges(root, "staged")); n == 0 {
			a.toast("No staged changes to commit", toastWarn)
			return
		}
	} else if n := len(a.changeSectionChanges(root, "changes")); n == 0 {
		a.toast("No changes to commit", toastWarn)
		return
	}
	if _, err := prov.CreateCommit(dir, msg); err != nil {
		a.toast("Commit failed: "+err.Error(), toastError)
		return
	}
	a.commitMsgs[root] = ""
	a.commitCursors[root] = 0
	a.commitHistIdx[root] = -1
	a.commitHistOrig[root] = ""
	a.refreshGitWith(true)
	short := prov.ShortHead(dir)
	line := msg
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	subject := short + " " + line
	if short == "" {
		subject = line
	}
	a.toast("Committed "+subject, toastInfo)
}

// --- row activation and keys ---

func (a *App) openChangeTarget(r changeRow) {
	roots := a.workspaceRoots()
	if r.root < 0 || r.root >= len(roots) {
		return
	}
	full := filepath.Join(roots[r.root], filepath.FromSlash(r.path))
	switch {
	case r.unmerged:
		a.openMergeConflict(full)
	case r.untracked:
		if err := a.OpenPath(full); err != nil {
			a.toast("Cannot open "+r.path+": "+err.Error(), toastError)
		}
	default:
		a.openDiffTabForChange(r.root, r.path, r.section == "staged")
	}
}

func (a *App) activateChangeRow(r changeRow) {
	switch r.kind {
	case changeRepo:
		key := changeRepoCollapsedKey(r.root)
		a.changeCollapsed[key] = !a.changeCollapsed[key]
	case changeCommitBox:
		a.focusCommitBox(r.root)
	case changeSection:
		key := changeSectionCollapsedKey(r.root, r.section)
		a.changeCollapsed[key] = !a.changeCollapsed[key]
	case changeFolder:
		open, ok := a.changeTreeOpen[r.key]
		if !ok {
			open = true
		}
		a.changeTreeOpen[r.key] = !open
	case changeFile:
		a.openChangeTarget(r)
	case changeCommit:
		a.openCommitDetailsView(r.root, r.commit)
	case changeLoadOlder:
		if a.loadOlderCommits(r.root) {
			a.toast(fmt.Sprintf("Loaded older commits (%d)", len(a.rootGit(rootsAt(a, r.root)).commits)), toastInfo)
		}
	case changeHistoryHeader:
		// No-op (history section is always expanded).
	case changePRHeader, changePRMeta:
		if rev := a.prReviewForRow(r); rev != nil {
			a.openPRDiff(rev, "")
		}
	case changePRFile:
		if rev := a.prReviewForRow(r); rev != nil {
			a.openPRDiff(rev, r.path)
		}
	}
}

func rootsAt(a *App, i int) string {
	roots := a.workspaceRoots()
	if i >= 0 && i < len(roots) {
		return roots[i]
	}
	return ""
}

func (a *App) handleChangesKey(ev *tcell.EventKey) {
	if a.commitEditRoot >= 0 {
		a.handleCommitBoxKey(ev)
		return
	}
	rows := a.changeModel()
	gotoEditor := func() { a.focus = focusEditor }
	if len(rows) == 0 {
		if ev.Key() == tcell.KeyEscape {
			gotoEditor()
		} else if ev.Key() == tcell.KeyRune && ev.Str() == "r" {
			a.gitRefreshAction()
		}
		return
	}
	a.sideSel = clampInt(a.sideSel, 0, len(rows)-1)
	move := func(delta int) {
		a.sideSel = clampInt(a.sideSel+delta, 0, len(rows)-1)
	}
	switch ev.Key() {
	case tcell.KeyEscape:
		gotoEditor()
	case tcell.KeyUp:
		move(-1)
	case tcell.KeyDown:
		move(1)
	case tcell.KeyPgUp:
		move(-8)
	case tcell.KeyPgDn:
		move(8)
	case tcell.KeyHome:
		a.sideSel = 0
	case tcell.KeyEnd:
		a.sideSel = len(rows) - 1
	case tcell.KeyEnter:
		a.activateChangeRow(rows[a.sideSel])
	case tcell.KeyLeft:
		r := rows[a.sideSel]
		if r.kind == changeFolder {
			a.changeTreeOpen[r.key] = false
		} else if r.kind == changeFile {
			// Jump to the parent folder row when present.
			for i := a.sideSel - 1; i >= 0; i-- {
				if rows[i].root == r.root && rows[i].section == r.section &&
					(rows[i].kind == changeFolder || rows[i].kind == changeSection) {
					a.sideSel = i
					break
				}
			}
		}
	case tcell.KeyRight:
		r := rows[a.sideSel]
		if r.kind == changeFolder {
			a.changeTreeOpen[r.key] = true
		}
	case tcell.KeyRune:
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return
		}
		rs := []rune(ev.Str())
		if len(rs) == 0 {
			return
		}
		r := rows[a.sideSel]
		switch rs[0] {
		case 'k':
			move(-1)
		case 'j':
			move(1)
		case 'g':
			a.sideSel = 0
		case 'G':
			a.sideSel = len(rows) - 1
		case 'o':
			a.activateChangeRow(r)
		case ' ', 's':
			if a.providerIsJj(rootsAt(a, r.root)) && (r.kind == changeFile || r.kind == changeFolder || r.kind == changeSection) {
				a.toast("Jujutsu has no staging area — all changes are committed together (press c)", toastInfo)
				return
			}
			switch r.kind {
			case changeFile, changeFolder, changeSection:
				a.stageRow(r)
			case changeCommitBox:
				a.focusCommitBox(r.root)
			default:
				a.activateChangeRow(r)
			}
		case 'a':
			if !a.rejectGitOnly(a.gitRootForRow(r), "Stage all") {
				a.stageAllAction(a.gitRootForRow(r), false)
			}
		case 'u':
			if a.providerIsJj(rootsAt(a, r.root)) {
				a.toast("Jujutsu has no staging area — nothing to unstage", toastInfo)
				return
			}
			a.stageAllAction(a.gitRootForRow(r), true)
		case 'z':
			if a.providerIsJj(rootsAt(a, r.root)) {
				a.jjUndoAction(a.gitRootForRow(r))
			}
		case 'd':
			a.discardRow(r)
		case 'D':
			a.discardAllAction(a.gitRootForRow(r))
		case 'c':
			a.focusCommitBox(a.gitRootForRow(r))
		case 'r':
			a.gitRefreshAction()
		case 'p':
			if !a.rejectGitOnly(a.gitRootForRow(r), "Pull") {
				a.gitPullAction(a.gitRootForRow(r))
			}
		case 'P':
			if !a.rejectGitOnly(a.gitRootForRow(r), "Push") {
				a.gitPushAction(a.gitRootForRow(r))
			}
		case '?':
			a.showGitHelp()
		}
	}
}

// --- remote operations ---

func (a *App) gitRefreshAction() {
	a.refreshGitWith(true)
	a.toast("Source control refreshed", toastInfo)
}

func (a *App) gitPullAction(root int) { a.runRemoteOp(root, "pull") }
func (a *App) gitPushAction(root int) { a.runRemoteOp(root, "push") }
func (a *App) gitSyncAction(root int) { a.runRemoteOp(root, "sync") }

func (a *App) gitPull() { a.gitPullAction(a.activeGitRoot()) }
func (a *App) gitPush() { a.gitPushAction(a.activeGitRoot()) }
func (a *App) gitSync() { a.gitSyncAction(a.activeGitRoot()) }

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (a *App) rejectGitOnly(root int, what string) bool {
	if !a.providerIsJj(rootsAt(a, root)) {
		return false
	}
	a.toast(what+" is not available with Jujutsu (Git-only operation)", toastInfo)
	return true
}

// jjUndoAction reverts the last jj operation for the active root.
func (a *App) jjUndoAction(root int) {
	dir := rootsAt(a, root)
	if dir == "" {
		return
	}
	prov := a.rootSCM(dir)
	u, ok := prov.(scm.Undoer)
	if !ok {
		a.toast("Undo is only available with Jujutsu", toastInfo)
		return
	}
	if err := u.Undo(dir); err != nil {
		a.toast("jj undo failed: "+err.Error(), toastError)
		return
	}
	a.toast("Undid last jj operation", toastInfo)
	a.afterGitMutation(root, nil)
}

func (a *App) runRemoteOp(root int, op string) {
	roots := a.workspaceRoots()
	if root < 0 || root >= len(roots) {
		return
	}
	if a.rejectGitOnly(root, capitalize(op)) {
		return
	}
	dir := roots[root]
	prog := map[string]string{"pull": "Pulling…", "push": "Pushing…", "sync": "Syncing…"}[op]
	done := map[string]string{"pull": "Pulled", "push": "Pushed", "sync": "Synced"}[op]
	a.toast(prog, toastInfo)
	prov := a.rootSCM(dir)
	if prov == nil {
		prov = scm.Git()
	}
	go func() {
		var res git.RemoteOpResult
		switch op {
		case "pull":
			res = prov.Pull(dir)
		case "push":
			res = prov.Push(dir)
		case "sync":
			res = prov.Pull(dir)
			if res.OK {
				res = prov.Push(dir)
			}
		}
		a.Post(func() {
			if res.OK {
				a.toast(done, toastInfo)
				a.refreshGitWith(true)
				a.reloadTabsAfterRemote(dir)
				return
			}
			if res.Auth {
				a.toast("Authentication failed — check git credentials or run gh auth login", toastError)
			} else {
				a.toast(capitalize(op)+" failed: "+res.Err, toastError)
			}
		})
	}()
}

func (a *App) reloadTabsAfterRemote(root string) {
	for _, t := range a.tabs {
		if t == nil || t.Term != nil || t.Buf == nil || t.Buf.Doc.Path == "" || t.Buf.Doc.Dirty {
			continue
		}
		if pathWithin(t.Buf.Doc.Path, root) {
			if a.reloadTabFromDisk(t) {
				a.updateGitDiff(t)
			}
		}
	}
}

func (a *App) newBranchPrompt() {
	root := a.activeGitRoot()
	roots := a.workspaceRoots()
	if root < 0 || root >= len(roots) {
		return
	}
	if a.rejectGitOnly(root, "New Branch") {
		return
	}
	a.openInput("New branch name", "", func(in string) {
		name := strings.TrimSpace(in)
		if name == "" {
			return
		}
		prov := a.rootSCM(roots[root])
		if prov == nil {
			prov = scm.Git()
		}
		if err := prov.CreateBranch(roots[root], name); err != nil {
			a.toast("Create branch failed: "+err.Error(), toastError)
			return
		}
		a.refreshGitWith(true)
		a.toast("Created branch "+name, toastInfo)
	})
}

func (a *App) showGitHelp() {
	isJj := a.providerIsJj(rootsAt(a, a.activeGitRoot()))
	if isJj {
		items := []PaletteItem{
			{Label: "c", Detail: "Focus the inline commit message box (jj commit commits all changes)", Run: func() {}},
			{Label: "d / D", Detail: "Restore selected changes / all changes from the parent revision (jj restore)", Run: func() {}},
			{Label: "z", Detail: "Undo the last jj operation (jj undo)", Run: func() {}},
			{Label: "Enter / o", Detail: "Open diff, merge editor or commit details", Run: func() {}},
			{Label: "r", Detail: "Refresh status and history", Run: func() {}},
		}
		a.openPalette("Source Control Help (Jujutsu)", "git-help", items)
		return
	}
	items := []PaletteItem{
		{Label: "Space / s", Detail: "Stage or unstage the selected file, folder or section", Run: func() {}},
		{Label: "a / u", Detail: "Stage all unstaged / unstage all staged files", Run: func() {}},
		{Label: "d / D", Detail: "Discard selected changes / all unstaged changes in the repository", Run: func() {}},
		{Label: "c", Detail: "Focus the inline commit message box", Run: func() {}},
		{Label: "Enter / o", Detail: "Open diff, merge editor or commit details", Run: func() {}},
		{Label: "r", Detail: "Refresh status and history", Run: func() {}},
		{Label: "p / P", Detail: "Pull / push the selected repository", Run: func() {}},
	}
	a.openPalette("Source Control Help", "git-help", items)
}

// handleChangesMouse handles clicks inside the Source Control sidebar.
func (a *App) handleChangesMouse(mx, my int, btn tcell.ButtonMask) {
	rows := a.changeModel()
	if len(rows) == 0 {
		return
	}
	// Inline action buttons take priority over row selection.
	if btn&tcell.Button1 != 0 {
		for _, b := range a.changeButtons {
			if !b.rect.Contains(mx, my) {
				continue
			}
			a.sideSel = clampInt(b.row, 0, len(rows)-1)
			switch b.action {
			case "fileStage", "folderStage", "sectionStage":
				if b.action == "sectionStage" {
					a.stageAllAction(b.root, false)
				} else if b.action == "folderStage" {
					a.stagePathsWithConfirm(b.root, a.rowTargetPaths(changeRow{kind: changeFolder, root: b.root, section: "changes", path: b.path}), false)
				} else {
					a.stagePathsWithConfirm(b.root, []string{b.path}, false)
				}
			case "fileUnstage", "folderUnstage", "sectionUnstage":
				if b.action == "sectionUnstage" {
					a.stageAllAction(b.root, true)
				} else if b.action == "folderUnstage" {
					a.stagePathsWithConfirm(b.root, a.rowTargetPaths(changeRow{kind: changeFolder, root: b.root, section: "staged", path: b.path}), true)
				} else {
					a.stagePathsWithConfirm(b.root, []string{b.path}, true)
				}
			case "sectionDiscard":
				a.discardAllAction(b.root)
			case "repoMenu":
				a.openRepoMenu(b.root, mx, my)
			case "prClose":
				if b.row >= 0 && b.row < len(rows) {
					if rev := a.prReviewForRow(rows[b.row]); rev != nil {
						a.closePRReview(rev)
					}
				}
			}
			return
		}
	}
	for i, rect := range a.geom.sideRowRects {
		if !rect.Contains(mx, my) {
			continue
		}
		idx := a.sideScroll + i
		if idx < 0 || idx >= len(rows) {
			return
		}
		row := rows[idx]
		dbl := idx == a.sideSel && a.now().Sub(a.lastClick) < 450*time.Millisecond &&
			mx == a.lastClickX && my == a.lastClickY
		a.sideSel = idx
		a.lastClick, a.lastClickX, a.lastClickY = a.now(), mx, my
		if btn&tcell.Button3 != 0 {
			a.openChangeRowMenu(row, mx, my)
			return
		}
		if btn&tcell.Button1 == 0 {
			return
		}
		switch row.kind {
		case changeCommitBox:
			a.focusCommitBox(row.root)
		case changeFile:
			if btn&tcell.Button1 != 0 {
				a.openChangeTarget(row)
			}
		case changeRepo, changeSection, changeFolder, changeCommit, changeLoadOlder,
			changePRHeader, changePRMeta, changePRFile:
			if !dbl && row.kind == changeFolder {
				a.activateChangeRow(row)
			} else {
				a.activateChangeRow(row)
			}
		}
		return
	}
}

func (a *App) openRepoMenu(root int, x, y int) {
	var items []menuItem
	if a.providerIsJj(rootsAt(a, root)) {
		items = []menuItem{
			{Label: "Undo Last Operation (jj undo)", Run: func() { a.jjUndoAction(root) }},
			{Separator: true},
			{Label: "Refresh", Run: a.gitRefreshAction},
			{Separator: true},
			{Label: "Open Pull Request…", Run: a.githubOpenPRPrompt},
			{Label: "Copy Permalink", Run: a.githubCopyPermalink},
		}
	} else {
		items = []menuItem{
			{Label: "Pull", Run: func() { a.gitPullAction(root) }},
			{Label: "Push", Run: func() { a.gitPushAction(root) }},
			{Label: "Sync", Run: func() { a.gitSyncAction(root) }},
			{Label: "New Branch…", Run: a.newBranchPrompt},
			{Separator: true},
			{Label: "Refresh", Run: a.gitRefreshAction},
			{Separator: true},
			{Label: "Open Pull Request…", Run: a.githubOpenPRPrompt},
			{Label: "Copy Permalink", Run: a.githubCopyPermalink},
		}
	}
	if a.menu != nil {
		return
	}
	a.openContextMenu("Repository", items, x, y)
}

func (a *App) openChangeRowMenu(row changeRow, x, y int) {
	var items []menuItem
	switch row.kind {
	case changeRepo:
		a.openRepoMenu(row.root, x, y)
		return
	case changeCommitBox:
		items = []menuItem{
			{Label: "Focus Commit Message", Run: func() { a.focusCommitBox(row.root) }},
			{Label: "Refresh", Run: a.gitRefreshAction},
		}
	case changeSection:
		if row.section == "staged" {
			items = append(items, menuItem{Label: "Unstage All", Run: func() { a.stageAllAction(row.root, true) }})
		} else if a.providerIsJj(rootsAt(a, row.root)) {
			items = append(items, menuItem{Label: "Restore All Changes (jj restore)", Run: func() { a.discardAllAction(row.root) }})
		} else {
			items = append(items,
				menuItem{Label: "Stage All", Run: func() { a.stageAllAction(row.root, false) }},
				menuItem{Label: "Discard All Changes", Run: func() { a.discardAllAction(row.root) }},
			)
		}
	case changeFolder:
		if row.section == "staged" {
			items = append(items, menuItem{Label: "Unstage Folder", Run: func() {
				a.stagePathsWithConfirm(row.root, a.rowTargetPaths(row), true)
			}})
		} else if a.providerIsJj(rootsAt(a, row.root)) {
			items = append(items, menuItem{Label: "Restore Folder (jj restore)", Run: func() { a.discardRow(row) }})
		} else {
			items = append(items,
				menuItem{Label: "Stage Folder", Run: func() { a.stagePathsWithConfirm(row.root, a.rowTargetPaths(row), false) }},
				menuItem{Label: "Discard Folder Changes", Run: func() { a.discardRow(row) }},
			)
		}
	case changeFile:
		if row.staged {
			items = append(items, menuItem{Label: "Unstage File", Run: func() { a.stagePathsWithConfirm(row.root, []string{row.path}, true) }})
		} else if a.providerIsJj(rootsAt(a, row.root)) {
			items = append(items, menuItem{Label: "Restore File (jj restore)", Run: func() { a.discardRow(row) }})
		} else {
			items = append(items, menuItem{Label: "Stage File", Run: func() { a.stagePathsWithConfirm(row.root, []string{row.path}, false) }})
			items = append(items, menuItem{Label: "Discard Changes", Run: func() { a.discardRow(row) }})
		}
		items = append(items, menuItem{Separator: true})
		if row.untracked {
			items = append(items, menuItem{Label: "Open File", Run: func() { a.openChangeTarget(row) }})
		} else {
			items = append(items, menuItem{Label: "Open Diff", Run: func() { a.openChangeTarget(row) }})
			items = append(items, menuItem{Label: "Open File", Run: func() { a.openFileOnly(row) }})
		}
		items = append(items, menuItem{Label: "Copy Path", Run: func() {
			a.setClipboard(a.changeFullPath(row))
		}})
	case changeCommit:
		items = append(items, menuItem{Label: "Open Commit Details", Run: func() { a.openCommitDetailsView(row.root, row.commit) }})
	case changeLoadOlder:
		items = append(items, menuItem{Label: "Load Older Commits", Run: func() { a.loadOlderCommits(row.root) }})
	case changePRHeader, changePRMeta:
		if rev := a.prReviewForRow(row); rev != nil {
			items = append(items,
				menuItem{Label: "Open PR Diff", Run: func() { a.openPRDiff(rev, "") }},
				menuItem{Label: "Close PR Review", Run: func() { a.closePRReview(rev) }},
				menuItem{Label: "Copy PR URL", Run: func() { a.setClipboard(prWebURL(rev)) }},
			)
		}
	case changePRFile:
		if rev := a.prReviewForRow(row); rev != nil {
			items = append(items,
				menuItem{Label: "Open PR Diff", Run: func() { a.openPRDiff(rev, row.path) }},
				menuItem{Label: "Copy Path", Run: func() { a.setClipboard(row.path) }},
			)
		}
	}
	if len(items) == 0 || a.menu != nil {
		return
	}
	a.openContextMenu("Source Control", items, x, y)
}

func (a *App) changeFullPath(row changeRow) string {
	roots := a.workspaceRoots()
	if row.root < 0 || row.root >= len(roots) {
		return row.path
	}
	return filepath.Join(roots[row.root], filepath.FromSlash(row.path))
}

func (a *App) openFileOnly(row changeRow) {
	if err := a.OpenPath(a.changeFullPath(row)); err != nil {
		a.toast("Cannot open "+row.path+": "+err.Error(), toastError)
	}
}

// focusCommitForActiveRoot opens the Changes view and focuses the commit box
// of the active repository.
func (a *App) focusCommitForActiveRoot() {
	a.sidebarVisible = true
	a.focusCommitBox(a.activeGitRoot())
}

// openGitTitleMenu opens the Source Control title-bar menu (Pull, Push, Sync,
// New Branch, Refresh) for the active repository.
func (a *App) openGitTitleMenu() {
	root := a.activeGitRoot()
	var items []menuItem
	if a.providerIsJj(rootsAt(a, root)) {
		items = []menuItem{
			{Label: "Undo Last Operation (jj undo)", Run: func() { a.jjUndoAction(root) }},
			{Separator: true},
			{Label: "Refresh", Run: a.gitRefreshAction},
			{Separator: true},
			{Label: "Open Pull Request…", Run: a.githubOpenPRPrompt},
			{Label: "Copy Permalink", Run: a.githubCopyPermalink},
		}
	} else {
		items = []menuItem{
			{Label: "Pull", Run: func() { a.gitPullAction(root) }},
			{Label: "Push", Run: func() { a.gitPushAction(root) }},
			{Label: "Sync", Run: func() { a.gitSyncAction(root) }},
			{Label: "New Branch…", Run: a.newBranchPrompt},
			{Separator: true},
			{Label: "Refresh", Run: a.gitRefreshAction},
			{Separator: true},
			{Label: "Open Pull Request…", Run: a.githubOpenPRPrompt},
			{Label: "Copy Permalink", Run: a.githubCopyPermalink},
		}
	}
	x, y := 16, 2
	if r := a.geom.sidebar; r.W > 0 {
		x = max(0, r.X+r.W-20)
		y = r.Y
	}
	a.openContextMenu("Git", items, x, y)
}
