package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/git"
	"github.com/one-editor-new/one-editor-new/internal/scm"
	"github.com/one-editor-new/one-editor-new/internal/syntax"
)

// diffKind identifies what a diff tab compares.
type diffKind int

const (
	diffWorktree       diffKind = iota // index vs working tree ("(diff)")
	diffStaged                         // HEAD vs working tree ("(staged)")
	diffCommit                         // parent vs commit
	diffCurrentChanges                 // all uncommitted changes across the repository
	diffPR                             // GitHub pull request files (base → head)
)

// diffFile is one file's comparison inside a diff tab.
type diffFile struct {
	path      string
	oldPath   string
	status    byte
	base      []string
	cur       []string
	full      []git.DiffRow
	binary    bool
	missing   bool
	editable  bool
	collapsed bool
	expanded  map[int]bool
	synBase   *syntax.Highlighter
	synCur    *syntax.Highlighter
}

// displayRow is one row of the rendered diff model. kind is:
//
//	'H' meta header, 'T' toolbar, 'F' file header, 'G' gap, 'D' diff row, 'B' binary note
type displayRow struct {
	kind       byte
	fileIdx    int
	row        git.DiffRow  // unified row or gap
	left       *git.DiffRow // split left
	right      *git.DiffRow // split right
	controlIdx int          // index into diffState.controls, -1 when none
	text       string       // header/text for H/T/F/B rows
}

type diffControlKind int

const (
	ctrlCollapseAll diffControlKind = iota
	ctrlExpandAll
	ctrlFileHeader
	ctrlGap
)

type diffControl struct {
	kind     diffControlKind
	fileIdx  int
	gapStart int
	label    string
	rowIdx   int
}

type diffFind struct {
	fileIdx int
	side    byte // 'o' old, 'n' new
	line    int  // 1-based line number on that side
	start   int  // rune offsets in the line
	end     int
}

type diffRowRect struct {
	y      int
	h      int
	rowIdx int
	rect   Rect
}

type diffControlHit struct {
	rect    Rect
	control int // index into controls, or -1 with rowIdx for non-control rows
	rowIdx  int
}

// diffState is attached to a Tab (Tab.Diff) for every diff view.
type diffState struct {
	kind     diffKind
	root     int
	path     string // repo-relative path for single-file diffs
	editable bool

	files []*diffFile
	meta  string // commit metadata header text

	// Per-tab presentation overrides (commands); empty/nil defers to settings.
	layoutOverride       string
	contextOverride      string
	wordWrapOverride     *bool
	highContrastOverride *bool

	cursor     int // selected display row index
	leftCursor int // split left pane cursor
	leftFocus  bool
	controlSel int // selected control index, -1 when none
	top        int

	// Cached rendered model, rebuilt on demand.
	valid           bool
	display         []displayRow
	controls        []diffControl
	layout          string
	wordWrap        bool
	highContrast    bool
	signs           bool
	signsColor      bool
	gutterHighlight bool
	colorNumbers    bool
	emphasize       bool
	changesOnly     bool
	multi           bool
	binaryLayout    string

	// Geometry recorded by the last draw for mouse/cursor positioning.
	splitX      int
	rowRects    []diffRowRect
	hitControls []diffControlHit
	contentRect Rect
	cursorX     int
	cursorY     int
	cursorValid bool
	scrollRect  Rect
	scrollMarks []scrollMark

	// Find across both sides.
	findMatches []diffFind
	findIndex   int

	// Commit details source.
	commit     git.Commit
	commitHash string

	// Pull request diff source (GitHub review, T6-14).
	prID     int
	prNumber int
}

// scrollMark is one git change mark drawn on the editor scrollbar.
type scrollMark struct {
	Y     int
	Line  int
	Style tcell.Style
}

// --- model building ---

func bufferDiffLines(t *Tab) []string {
	if t == nil || t.Buf == nil {
		return nil
	}
	lines := append([]string(nil), t.Buf.Doc.Lines...)
	if n := len(lines); n > 1 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	return lines
}

func splitDiffData(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return []string{}
	}
	return strings.Split(text, "\n")
}

func containsNUL(data []byte) bool {
	for _, b := range data {
		if b == 0 {
			return true
		}
	}
	return false
}

func (a *App) diffFileForPath(path string) *diffFile {
	return &diffFile{path: path, expanded: map[int]bool{}}
}

func rebuildDiffFile(f *diffFile) {
	if f.expanded == nil {
		f.expanded = map[int]bool{}
	}
	if f.binary {
		f.full = nil
		return
	}
	f.full = git.DiffText(f.base, f.cur)
	f.synBase = syntax.ForPath(f.path)
	if f.synBase != nil {
		f.synBase.Sync(f.base, 1)
	}
	f.synCur = syntax.ForPath(f.path)
	if f.synCur != nil {
		f.synCur.Sync(f.cur, 1)
	}
}

// refreshDiffData refreshes baseline/current lines for every file in t.
func (a *App) refreshDiffData(t *Tab) {
	s := t.Diff
	if s == nil {
		return
	}
	roots := a.workspaceRoots()
	if s.root < 0 || s.root >= len(roots) {
		s.root = 0
	}
	root := ""
	if len(roots) > 0 {
		root = roots[s.root]
	}
	// Preserve per-file UI state across rebuilds.
	type uiState struct {
		expanded  map[int]bool
		collapsed bool
	}
	ui := map[string]uiState{}
	for _, f := range s.files {
		cp := map[int]bool{}
		for k, v := range f.expanded {
			cp[k] = v
		}
		ui[f.path] = uiState{expanded: cp, collapsed: f.collapsed}
	}
	applyUI := func(f *diffFile) {
		if u, ok := ui[f.path]; ok {
			f.expanded = u.expanded
			f.collapsed = u.collapsed
		}
		if f.expanded == nil {
			f.expanded = map[int]bool{}
		}
	}

	prov := a.rootSCM(root)
	if prov == nil {
		prov = scm.Git()
	}

	switch s.kind {
	case diffWorktree, diffStaged:
		rel := filepath.ToSlash(s.path)
		f := a.diffFileForPath(rel)
		f.editable = s.editable
		applyUI(f)
		if s.kind == diffStaged {
			if lines, ok := prov.ShowRef(root, "HEAD", rel); ok {
				f.base = lines
			}
		} else {
			if lines, ok := prov.ShowIndex(root, rel); ok {
				f.base = lines
			}
		}
		if f.editable {
			f.cur = bufferDiffLines(t)
		} else {
			if lines, ok := prov.ShowIndex(root, rel); ok {
				f.cur = lines
			}
		}
		rebuildDiffFile(f)
		s.files = []*diffFile{f}

	case diffCommit:
		sha := s.commitHash
		if sha == "" {
			sha = s.commit.Hash
		}
		var files []*diffFile
		for _, cf := range prov.CommitFiles(root, sha) {
			f := a.diffFileForPath(cf.Path)
			f.oldPath = cf.OldPath
			f.status = cf.Status
			applyUI(f)
			baseRel := cf.Path
			if cf.OldPath != "" {
				baseRel = cf.OldPath
			}
			var oldData, newData []byte
			if parent := prov.FirstParent(root, sha); parent != "" {
				oldData, _ = prov.FileAt(root, parent, baseRel)
			}
			newData, newOK := prov.FileAt(root, sha, cf.Path)
			if containsNUL(oldData) || containsNUL(newData) {
				f.binary = true
			} else {
				f.base = splitDiffData(oldData)
				if newOK {
					f.cur = splitDiffData(newData)
				}
			}
			rebuildDiffFile(f)
			files = append(files, f)
		}
		s.files = files

	case diffCurrentChanges:
		var files []*diffFile
		for _, c := range prov.Changes(root) {
			f := a.diffFileForPath(c.Path)
			f.status = changeRowCode(c)
			applyUI(f)
			if c.Untracked {
				f.base = nil
			} else if lines, ok := prov.ShowRef(root, "HEAD", c.Path); ok {
				f.base = lines
			}
			full := filepath.Join(root, filepath.FromSlash(c.Path))
			if data, err := os.ReadFile(full); err == nil {
				if containsNUL(data) {
					f.binary = true
				} else {
					f.cur = splitDiffData(data)
				}
			} else {
				f.missing = true
			}
			rebuildDiffFile(f)
			files = append(files, f)
		}
		s.files = files

	case diffPR:
		// PR diff files are filled asynchronously from the GitHub API by
		// loadPRDiffContents; nothing to recompute from the local repository.
		return
	}
	s.valid = false
}

func (f *diffFile) stats() (added, deleted int) {
	return git.DiffStats(f.full)
}

func diffFileHeaderLabel(f *diffFile) string {
	added, deleted := f.stats()
	code := f.status
	if code == '?' {
		code = 'U'
	}
	if code == 0 {
		code = 'M'
	}
	label := f.path
	if f.oldPath != "" && f.oldPath != f.path {
		label = f.oldPath + " → " + f.path
	}
	stat := ""
	if added > 0 {
		stat += " +" + itoa(added)
	}
	if deleted > 0 {
		stat += " −" + itoa(deleted)
	}
	return string(code) + " " + label + stat
}

// diffVisibleRows expands collapsed gaps according to f.expanded.
func (a *App) diffVisibleRows(f *diffFile, changesOnly bool) []git.DiffRow {
	if f.binary {
		return nil
	}
	if !changesOnly {
		return f.full
	}
	folded := git.CollapseDiff(f.full, 3)
	out := make([]git.DiffRow, 0, len(folded))
	for _, r := range folded {
		if r.Kind == git.DiffGap {
			if f.expanded[r.FullStart] {
				out = append(out, f.full[r.FullStart:r.FullEnd]...)
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

// ensureDiff builds the cached display model for t when needed.
func (a *App) ensureDiff(t *Tab) *diffState {
	s := t.Diff
	if s == nil {
		return nil
	}
	if s.valid {
		return s
	}
	a.refreshDiffData(t)
	layout := s.layoutOverride
	if layout == "" {
		layout = a.cfg.Editor.DiffMode
	}
	if layout != "unified" {
		layout = "split"
	}
	ctx := s.contextOverride
	if ctx == "" {
		ctx = a.cfg.Editor.DiffContext
	}
	changesOnly := ctx != "full"
	wordWrap := a.cfg.Editor.DiffWordWrap
	if s.wordWrapOverride != nil {
		wordWrap = *s.wordWrapOverride
	}
	highContrast := a.cfg.Editor.DiffHighContrast
	if s.highContrastOverride != nil {
		highContrast = *s.highContrastOverride
	}
	s.layout = layout
	s.changesOnly = changesOnly
	s.wordWrap = wordWrap
	s.highContrast = highContrast
	s.signs = a.cfg.Editor.DiffSigns
	s.signsColor = a.cfg.Editor.DiffSignsColorOn()
	s.gutterHighlight = a.cfg.Editor.DiffGutterHighlightOn()
	s.colorNumbers = a.cfg.Editor.DiffColorGutterNumbers
	s.emphasize = a.cfg.Editor.DiffEmphasizeCollapsedRows
	s.multi = len(s.files) > 1 || s.kind == diffCommit || s.kind == diffCurrentChanges || s.kind == diffPR || s.meta != ""

	s.display = s.display[:0]
	s.controls = s.controls[:0]
	addControl := func(c diffControl) int {
		c.rowIdx = len(s.display)
		s.controls = append(s.controls, c)
		return len(s.controls) - 1
	}
	if s.meta != "" {
		s.display = append(s.display, displayRow{kind: 'H', text: s.meta, controlIdx: -1})
	}
	if s.multi {
		toolbarIdx := len(s.display)
		s.display = append(s.display, displayRow{kind: 'T', controlIdx: -1})
		c1 := addControl(diffControl{kind: ctrlCollapseAll, label: "Collapse all"})
		c2 := addControl(diffControl{kind: ctrlExpandAll, label: "Expand all"})
		_ = toolbarIdx
		// Controls have no own row; they share the toolbar row.
		s.controls[c1].rowIdx = toolbarIdx
		s.controls[c2].rowIdx = toolbarIdx
	}
	for fi, f := range s.files {
		if s.multi {
			explicitFile := f.path
			if f.status == 'A' || f.status == 0 {
				// Header label includes stats computed later.
			}
			_ = explicitFile
			cIdx := addControl(diffControl{kind: ctrlFileHeader, fileIdx: fi, label: diffFileHeaderLabel(f)})
			s.display = append(s.display, displayRow{kind: 'F', fileIdx: fi, controlIdx: cIdx})
			if f.collapsed {
				continue
			}
		}
		if f.binary {
			s.display = append(s.display, displayRow{kind: 'B', fileIdx: fi, text: "Binary file — diff not shown", controlIdx: -1})
			continue
		}
		rows := a.diffVisibleRows(f, changesOnly)
		if layout == "split" {
			split := git.SplitRows(rows)
			for _, sp := range split {
				if sp.Left != nil && sp.Right != nil && sp.Left.Kind == git.DiffGap && sp.Right.Kind == git.DiffGap {
					gap := *sp.Left
					cidx := -1
					if s.multi {
						cidx = addControl(diffControl{kind: ctrlGap, fileIdx: fi, gapStart: gap.FullStart, label: gapLabel(gap)})
					}
					s.display = append(s.display, displayRow{kind: 'G', fileIdx: fi, row: gap, controlIdx: cidx})
					continue
				}
				s.display = append(s.display, displayRow{kind: 'D', fileIdx: fi, left: sp.Left, right: sp.Right, controlIdx: -1})
			}
		} else {
			for _, r := range rows {
				if r.Kind == git.DiffGap {
					cidx := -1
					if s.multi {
						cidx = addControl(diffControl{kind: ctrlGap, fileIdx: fi, gapStart: r.FullStart, label: gapLabel(r)})
					}
					s.display = append(s.display, displayRow{kind: 'G', fileIdx: fi, row: r, controlIdx: cidx})
					continue
				}
				s.display = append(s.display, displayRow{kind: 'D', fileIdx: fi, row: r, controlIdx: -1})
			}
		}
	}
	if s.controlSel >= len(s.controls) {
		s.controlSel = len(s.controls) - 1
	}
	if s.cursor >= len(s.display) {
		s.cursor = max(0, len(s.display)-1)
	}
	if s.cursor < 0 {
		s.cursor = 0
	}
	s.valid = true
	if s.editable && !s.leftFocus {
		a.syncDiffCursorFromBuffer(t)
	}
	return s
}

func gapLabel(r git.DiffRow) string {
	n := r.Gap
	unit := "lines"
	if n == 1 {
		unit = "line"
	}
	return "⋯ " + itoa(n) + " " + unit + " ⋯"
}

// syncDiffCursorFromBuffer moves the display cursor to the row carrying the
// current buffer line (new side).
func (a *App) syncDiffCursorFromBuffer(t *Tab) {
	s := t.Diff
	if s == nil || t.Buf == nil {
		return
	}
	line := t.Buf.Cursor.Line + 1
	want := -1
	for i, d := range s.display {
		if d.kind != 'D' {
			continue
		}
		if s.layout == "split" {
			if d.right != nil && d.right.NewNo == line && d.right.Kind != git.DiffGap {
				want = i
				if d.right.Kind == git.DiffAdd || d.right.Kind == git.DiffEqual {
					break
				}
			}
		} else if d.row.NewNo == line && d.row.Kind != git.DiffDelete {
			want = i
			if d.row.Kind == git.DiffAdd || d.row.Kind == git.DiffEqual {
				break
			}
		}
	}
	if want >= 0 {
		s.cursor = want
	}
}

// diffRowHasNew reports whether a display row maps to an editable buffer line
// and returns its 0-based line.
func (s *diffState) diffRowNewLine(d displayRow) (int, bool) {
	if d.kind != 'D' {
		return 0, false
	}
	if s.layout == "split" {
		if d.right != nil && d.right.NewNo > 0 && d.right.Kind != git.DiffGap {
			return d.right.NewNo - 1, true
		}
		return 0, false
	}
	if d.row.NewNo > 0 && d.row.Kind != git.DiffGap {
		return d.row.NewNo - 1, true
	}
	return 0, false
}

func (s *diffState) diffRowOldLine(d displayRow) (int, bool) {
	if d.kind != 'D' {
		return 0, false
	}
	if s.layout == "split" {
		if d.left != nil && d.left.OldNo > 0 && d.left.Kind != git.DiffGap {
			return d.left.OldNo - 1, true
		}
		return 0, false
	}
	if d.row.OldNo > 0 && d.row.Kind != git.DiffGap {
		return d.row.OldNo - 1, true
	}
	return 0, false
}

// diffMoveCursor selects display row idx, updating the buffer caret in editable
// views unless the split left pane has focus.
func (a *App) diffMoveCursor(t *Tab, idx int) {
	s := a.ensureDiff(t)
	if s == nil || len(s.display) == 0 {
		return
	}
	s.cursor = clampInt(idx, 0, len(s.display)-1)
	d := s.display[s.cursor]
	if s.editable && !s.leftFocus {
		if line, ok := s.diffRowNewLine(d); ok && line >= 0 && line < t.Buf.LineCount() {
			col := t.Buf.Cursor.Col
			maxc := t.Buf.RuneLen(line)
			if col > maxc {
				col = maxc
			}
			t.Buf.MoveTo(line, col, false)
		}
	}
	if s.leftFocus {
		s.leftCursor = s.cursor
	}
}

// --- opening diff tabs ---

func (a *App) focusTabObject(target *Tab) bool {
	for gi, g := range a.groups {
		for i, tab := range g.Tabs {
			if tab == target {
				if gi != a.activeGroup {
					a.switchGroup(gi)
				} else {
					a.tabs = g.Tabs
					a.active = i
					g.Active = i
				}
				a.focus = focusEditor
				a.comp = nil
				a.hover = nil
				a.noteActiveFileTab()
				return true
			}
		}
	}
	return false
}

func (a *App) findTabForPath(full string) *Tab {
	for _, g := range a.groups {
		for _, tab := range g.Tabs {
			if tab != nil && tab.Term == nil && tab.Buf != nil && tab.Buf.Doc.Path != "" && samePath(tab.Buf.Doc.Path, full) {
				return tab
			}
		}
	}
	for _, tab := range a.tabs {
		if tab != nil && tab.Term == nil && tab.Buf != nil && tab.Buf.Doc.Path != "" && samePath(tab.Buf.Doc.Path, full) {
			return tab
		}
	}
	return nil
}

func (a *App) newDiffScratchTab(s *diffState) *Tab {
	buf := editor.NewBuffer(core.NewDoc("", []string{""}))
	tt := &Tab{Buf: buf, Lang: "diff", ReadOnly: true, Diff: s, lspVersion: -1}
	return tt
}

// openDiffTabForChange opens (diff) or (staged) for a Changes panel entry.
func (a *App) openDiffTabForChange(root int, rel string, staged bool) {
	roots := a.workspaceRoots()
	if root < 0 || root >= len(roots) {
		return
	}
	full := filepath.Join(roots[root], filepath.FromSlash(rel))
	kind := diffWorktree
	if staged {
		kind = diffStaged
	}
	if staged && !a.stagingSupported(root) {
		a.toast("Jujutsu has no staging area — open the worktree diff instead", toastInfo)
		return
	}
	// Reuse a matching diff tab.
	for _, g := range a.groups {
		for _, tab := range g.Tabs {
			if tab != nil && tab.Diff != nil && tab.Diff.kind == kind && tab.Diff.root == root && tab.Diff.path == rel {
				tab.Diff.valid = false
				a.focusTabObject(tab)
				return
			}
		}
	}
	if !staged {
		// The working-tree diff annotates the file's own editor tab.
		if tab := a.findTabForPath(full); tab != nil && tab.Term == nil {
			if tab.Diff != nil && tab.Diff.kind != diffWorktree {
				// Another diff mode is attached; detach before attaching.
				tab.Diff = nil
			}
			tab.Diff = &diffState{kind: diffWorktree, root: root, path: rel, editable: true, controlSel: -1}
			if !tab.Buf.Doc.Dirty {
				a.reloadTabFromDisk(tab)
			}
			a.focusTabObject(tab)
			a.ensureDiff(tab)
			return
		}
		if err := a.OpenPath(full); err != nil {
			a.toast("Cannot open "+rel+": "+err.Error(), toastError)
			return
		}
		if tab := a.ActiveTab(); tab != nil {
			tab.Diff = &diffState{kind: diffWorktree, root: root, path: rel, editable: true, controlSel: -1}
			a.ensureDiff(tab)
		}
		return
	}
	// Staged diff gets its own tab so (diff) and (staged) can coexist.
	prov := a.rootSCM(roots[root])
	if prov == nil {
		prov = scm.Git()
	}
	var buf *editor.Buffer
	if lines, ok := prov.ShowIndex(roots[root], rel); ok {
		doc := core.NewDoc(full, append([]string(nil), lines...))
		buf = editor.NewBuffer(doc)
	} else if _, err := os.Stat(full); err == nil {
		if b, err := a.loadBuffer(full); err == nil {
			buf = b
		}
	}
	if buf == nil {
		buf = editor.NewBuffer(core.NewDoc("", []string{""}))
		buf.Doc.Path = full
	}
	st := &diffState{kind: diffStaged, root: root, path: rel, editable: true, controlSel: -1}
	tt := &Tab{Buf: buf, Lang: "diff", Diff: st, lspVersion: -1}
	a.configureTab(tt)
	a.addTab(tt)
	a.ensureDiff(tt)
}

// openCurrentChanges opens the aggregated Current Changes tab for the active
// repository.
func (a *App) openCurrentChanges() {
	if !scm.AnyAvailable(a.cfg.SCM.Providers) {
		a.toast("Source control is not available", toastWarn)
		return
	}
	root := a.activeGitRoot()
	if a.rootSCM(rootsAt(a, root)) == nil {
		a.toast("No source control repository in this workspace", toastWarn)
		return
	}
	for _, g := range a.groups {
		for _, tab := range g.Tabs {
			if tab != nil && tab.Diff != nil && tab.Diff.kind == diffCurrentChanges && tab.Diff.root == root {
				tab.Diff.valid = false
				a.focusTabObject(tab)
				a.ensureDiff(tab)
				return
			}
		}
	}
	st := &diffState{kind: diffCurrentChanges, root: root, editable: false, controlSel: -1}
	tt := a.newDiffScratchTab(st)
	a.addTab(tt)
	a.ensureDiff(tt)
}

// openCommitDetailsView opens a read-only tab with the commit's file tree and
// per-file diffs.
func (a *App) openCommitDetailsView(root int, c git.Commit) {
	for _, g := range a.groups {
		for _, tab := range g.Tabs {
			if tab != nil && tab.Diff != nil && tab.Diff.kind == diffCommit && tab.Diff.commitHash == c.Hash {
				tab.Diff.valid = false
				a.focusTabObject(tab)
				a.ensureDiff(tab)
				return
			}
		}
	}
	ts := c.Date
	if !ts.IsZero() {
		// date is kept in the Commit itself; meta adds author and subject.
	}
	meta := c.Short + "  " + c.Author + " · " + c.Subject
	if c.ChangeID != "" {
		meta = c.ChangeID
		if c.Bookmarks != "" {
			meta += " (" + c.Bookmarks + ")"
		}
		if c.Author != "" {
			meta += "  " + c.Author
		}
		meta += " · " + c.Subject
	}
	st := &diffState{
		kind:       diffCommit,
		root:       root,
		editable:   false,
		controlSel: -1,
		commit:     c,
		commitHash: c.Hash,
		meta:       meta,
	}
	tt := a.newDiffScratchTab(st)
	a.addTab(tt)
	a.ensureDiff(tt)
}

// toggleInlineDiff toggles diff mode for the active file tab.
func (a *App) toggleInlineDiff() {
	t := a.ActiveTab()
	if t == nil || t.Term != nil {
		return
	}
	if t.Diff != nil {
		if !t.Diff.editable {
			return
		}
		t.Diff = nil
		a.updateGitDiff(t)
		a.toast("Inline diff off", toastInfo)
		return
	}
	if t.Buf.Doc.Path == "" {
		return
	}
	idx, rel, ok := a.rootForPath(t.Buf.Doc.Path)
	if !ok || rel == "" || rel == "." {
		return
	}
	st := a.rootGit(a.workspaceRoots()[idx])
	if st == nil || !st.isGit {
		a.toast("File is not in a git repository", toastInfo)
		return
	}
	t.Diff = &diffState{kind: diffWorktree, root: idx, path: filepath.ToSlash(rel), editable: true, controlSel: -1}
	a.ensureDiff(t)
	a.toast("Inline diff on", toastInfo)
}

func (a *App) openChangesForActiveFile() {
	t := a.ActiveTab()
	if t == nil || t.Buf == nil || t.Buf.Doc.Path == "" {
		a.toast("No active file", toastInfo)
		return
	}
	idx, rel, ok := a.rootForPath(t.Buf.Doc.Path)
	if !ok || rel == "" || rel == "." {
		a.toast("File is not in the workspace", toastInfo)
		return
	}
	st := a.rootGit(a.workspaceRoots()[idx])
	if st == nil || !st.isGit {
		a.toast("File is not in a git repository", toastInfo)
		return
	}
	a.openDiffTabForChange(idx, filepath.ToSlash(rel), false)
}

func (a *App) openFileFromDiff() {
	t := a.ActiveTab()
	if t == nil || t.Diff == nil {
		return
	}
	if t.Diff.editable {
		t.Diff = nil
		a.updateGitDiff(t)
		a.toast("Inline diff off", toastInfo)
		return
	}
	// Read-only aggregate tabs close or switch to the file.
	if len(t.Diff.files) > 0 && t.Diff.root >= 0 {
		roots := a.workspaceRoots()
		if t.Diff.root < len(roots) {
			full := filepath.Join(roots[t.Diff.root], filepath.FromSlash(t.Diff.files[0].path))
			if err := a.OpenPath(full); err != nil {
				a.toast("Cannot open file: "+err.Error(), toastError)
			}
		}
	}
}

// diff surface override helpers (commands apply to the active diff without
// changing saved defaults).
func (a *App) activeEditableDiff() (*Tab, *diffState) {
	t := a.ActiveTab()
	if t == nil || t.Diff == nil || !t.Diff.editable {
		return nil, nil
	}
	s := a.ensureDiff(t)
	return t, s
}

func (a *App) setDiffLayout(layout string) {
	t, s := a.activeEditableDiff()
	if s == nil {
		if t := a.ActiveTab(); t != nil && t.Diff != nil {
			t.Diff.layoutOverride = layout
			t.Diff.valid = false
			a.ensureDiff(t)
		}
		return
	}
	s.layoutOverride = layout
	s.valid = false
	a.ensureDiff(t)
}

func (a *App) toggleDiffLayout() {
	t := a.ActiveTab()
	if t == nil || t.Diff == nil {
		return
	}
	s := a.ensureDiff(t)
	if s.layout == "split" {
		a.setDiffLayout("unified")
	} else {
		a.setDiffLayout("split")
	}
}

func (a *App) setDiffContext(ctx string) {
	t := a.ActiveTab()
	if t == nil || t.Diff == nil {
		return
	}
	t.Diff.contextOverride = ctx
	t.Diff.valid = false
	a.ensureDiff(t)
}

func (a *App) toggleDiffWordWrap() {
	t := a.ActiveTab()
	if t == nil || t.Diff == nil {
		return
	}
	s := a.ensureDiff(t)
	v := !s.wordWrap
	s.wordWrapOverride = &v
	s.valid = false
	a.ensureDiff(t)
}

func (a *App) toggleDiffHighContrast() {
	t := a.ActiveTab()
	if t == nil || t.Diff == nil {
		return
	}
	s := a.ensureDiff(t)
	v := !s.highContrast
	s.highContrastOverride = &v
	s.valid = false
	a.ensureDiff(t)
}

// diffDisplayStep moves the cursor to the next/previous changed display row.
func (a *App) diffStepChange(t *Tab, dir int) {
	s := a.ensureDiff(t)
	if s == nil || len(s.display) == 0 {
		return
	}
	changeAt := func(i int) bool {
		d := s.display[i]
		if d.kind == 'G' {
			return true
		}
		if d.kind != 'D' {
			return false
		}
		if s.layout == "split" {
			if d.left != nil && (d.left.Kind == git.DiffAdd || d.left.Kind == git.DiffDelete) {
				return true
			}
			if d.right != nil && (d.right.Kind == git.DiffAdd || d.right.Kind == git.DiffDelete) {
				return true
			}
			return false
		}
		return d.row.Kind == git.DiffAdd || d.row.Kind == git.DiffDelete
	}
	idx := s.cursor + dir
	for idx >= 0 && idx < len(s.display) {
		if changeAt(idx) {
			a.diffMoveCursor(t, idx)
			return
		}
		idx += dir
	}
}

func (a *App) diffStepFile(t *Tab, dir int) {
	s := a.ensureDiff(t)
	if s == nil {
		return
	}
	starts := []int{}
	for i, d := range s.display {
		if d.kind == 'F' {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 {
		return
	}
	cur := s.cursor
	next := -1
	if dir > 0 {
		for _, st := range starts {
			if st > cur {
				next = st
				break
			}
		}
		if next < 0 {
			next = starts[0]
		}
	} else {
		for i := len(starts) - 1; i >= 0; i-- {
			if starts[i] < cur {
				next = starts[i]
				break
			}
		}
		if next < 0 {
			next = starts[len(starts)-1]
		}
	}
	a.diffMoveCursor(t, next)
	s.top = max(0, next)
}

func (a *App) diffNextHunk() {
	if t := a.ActiveTab(); t != nil && t.Diff != nil {
		a.diffStepChange(t, 1)
	}
}

func (a *App) diffPrevHunk() {
	if t := a.ActiveTab(); t != nil && t.Diff != nil {
		a.diffStepChange(t, -1)
	}
}

func (a *App) diffNextFile() {
	if t := a.ActiveTab(); t != nil && t.Diff != nil {
		a.diffStepFile(t, 1)
	}
}

func (a *App) diffPrevFile() {
	if t := a.ActiveTab(); t != nil && t.Diff != nil {
		a.diffStepFile(t, -1)
	}
}

// diffTabTitle returns the bufferline title of a diff tab.
func diffTabTitle(t *Tab) string {
	s := t.Diff
	if s == nil {
		return ""
	}
	switch s.kind {
	case diffWorktree:
		return filepath.Base(s.path) + " (diff)"
	case diffStaged:
		return filepath.Base(s.path) + " (staged)"
	case diffCommit:
		short := s.commit.Short
		if short == "" && len(s.commitHash) >= 7 {
			short = s.commitHash[:7]
		}
		if short == "" {
			return "Commit"
		}
		return "Commit " + short
	case diffCurrentChanges:
		return "Current Changes"
	case diffPR:
		if s.prNumber > 0 {
			return fmt.Sprintf("PR #%d", s.prNumber)
		}
		return "PR Diff"
	}
	return "diff"
}

// invalidateDiffViews marks every diff tab for re-layout after settings or
// presentation toggles change.
func (a *App) invalidateDiffViews() {
	seen := map[*Tab]bool{}
	mark := func(t *Tab) {
		if t != nil && t.Diff != nil && !seen[t] {
			seen[t] = true
			t.Diff.valid = false
		}
	}
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			mark(t)
		}
	}
	for _, t := range a.tabs {
		mark(t)
	}
}
