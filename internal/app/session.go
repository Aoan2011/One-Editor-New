package app

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/theme"
)

const (
	sessionMaxTabs    = 128
	sessionMaxFiles   = 32
	sessionMaxAgeDays = 30
)

type sessionTab struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Col    int    `json:"col"`
	Top    int    `json:"top"`
	Pinned bool   `json:"pinned,omitempty"`
	// Lang is the tab's manual language mode ("" = auto detect).
	Lang string `json:"lang,omitempty"`
}

type sessionGroup struct {
	Tabs   []sessionTab `json:"tabs"`
	Active int          `json:"active"`
}

// sessionLayout mirrors splitNode as JSON; a leaf has Group >= 0 and no
// children.
type sessionLayout struct {
	Group int            `json:"group"`
	Dir   int            `json:"dir,omitempty"`
	Ratio float64        `json:"ratio,omitempty"`
	A     *sessionLayout `json:"a,omitempty"`
	B     *sessionLayout `json:"b,omitempty"`
}

type sessionFile struct {
	Root        string         `json:"root"`
	SavedAt     time.Time      `json:"savedAt"`
	Groups      []sessionGroup `json:"groups"`
	Layout      *sessionLayout `json:"layout,omitempty"`
	ActiveGroup int            `json:"activeGroup"`
}

func sessionsDir() string { return filepath.Join(theme.Dir(), "sessions") }

// sessionPath returns the per-workspace session file inside the config
// directory's sessions/ folder.
func sessionPath(root string) string {
	sum := sha1.Sum([]byte(root))
	name := hex.EncodeToString(sum[:])[:16] + ".json"
	return filepath.Join(sessionsDir(), name)
}

// encodeLayout converts a split tree to JSON form, mapping groups to indices.
func encodeLayout(n *splitNode, index map[*Group]int) *sessionLayout {
	if n == nil {
		return nil
	}
	if n.leaf != nil {
		gi, ok := index[n.leaf]
		if !ok {
			return nil
		}
		return &sessionLayout{Group: gi}
	}
	a := encodeLayout(n.a, index)
	b := encodeLayout(n.b, index)
	if a == nil || b == nil {
		return nil
	}
	return &sessionLayout{Dir: n.dir, Ratio: n.ratio, A: a, B: b}
}

// decodeLayout rebuilds a split tree from JSON, validating group indices.
func decodeLayout(sl *sessionLayout, groups []*Group) *splitNode {
	if sl == nil {
		return nil
	}
	if sl.A == nil && sl.B == nil {
		if sl.Group < 0 || sl.Group >= len(groups) {
			return nil
		}
		return newLeaf(groups[sl.Group])
	}
	a := decodeLayout(sl.A, groups)
	b := decodeLayout(sl.B, groups)
	if a == nil || b == nil {
		return nil
	}
	ratio := sl.Ratio
	if ratio <= 0.05 || ratio >= 0.95 {
		ratio = 0.5
	}
	dir := sl.Dir
	if dir != splitRight && dir != splitDown {
		dir = splitRight
	}
	return &splitNode{dir: dir, a: a, b: b, ratio: ratio}
}

// saveSession writes the workspace session (layout, groups, tabs and view
// positions) when editor.restoreTabs is enabled. Untitled, terminal and
// plugin tabs are never stored, and a workspace with no text tabs clears its
// record.
func (a *App) saveSession() {
	key := a.workspaceSessionKey()
	if !a.cfg.RestoreTabs || a.sessionPaused || key == "" || a.singleFileWindow {
		return
	}
	a.ensureGroup()
	a.syncGroup()
	type keptGroup struct {
		g    *Group
		tabs []sessionTab
	}
	var kept []keptGroup
	index := map[*Group]int{}
	for _, g := range a.groups {
		var tabs []sessionTab
		for _, t := range g.Tabs {
			if t == nil || t.Buf == nil || t.Buf.Doc == nil || t.Buf.Doc.Path == "" {
				continue
			}
			tabs = append(tabs, sessionTab{
				Path:   t.Buf.Doc.Path,
				Line:   t.Buf.Cursor.Line,
				Col:    t.Buf.Cursor.Col,
				Top:    t.Top,
				Pinned: t.Pinned,
				Lang:   t.LangManual,
			})
		}
		if len(tabs) == 0 {
			continue
		}
		index[g] = len(kept)
		kept = append(kept, keptGroup{g: g, tabs: tabs})
	}
	path := sessionPath(key)
	if len(kept) == 0 {
		_ = os.Remove(path)
		return
	}
	sf := sessionFile{
		Root:    key,
		SavedAt: time.Now(),
	}
	total := 0
	var activeIdx = -1
	for _, kg := range kept {
		if total >= sessionMaxTabs {
			break
		}
		rem := sessionMaxTabs - total
		tabs := kg.tabs
		if len(tabs) > rem {
			tabs = tabs[:rem]
		}
		total += len(tabs)
		sg := sessionGroup{Tabs: tabs, Active: min(kg.g.Active, len(tabs)-1)}
		if kg.g == a.groups[a.activeGroup] {
			activeIdx = len(sf.Groups)
		}
		sf.Groups = append(sf.Groups, sg)
	}
	if len(sf.Groups) == 0 {
		_ = os.Remove(path)
		return
	}
	if activeIdx < 0 {
		activeIdx = 0
	}
	sf.ActiveGroup = activeIdx
	if a.layout != nil {
		// Build a pruned tree containing only kept groups.
		sf.Layout = pruneLayout(a.layout, index, sf.Groups)
	}
	_ = os.MkdirAll(sessionsDir(), 0o755)
	data, err := json.MarshalIndent(sf, "", "  ")
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(sessionsDir(), ".session-*")
	if err != nil {
		return
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return
	}
	pruneSessionFiles()
}

// pruneLayout serializes layout keeping only leaves whose groups are in
// index; groups omitted are dropped and the tree collapsed.
func pruneLayout(n *splitNode, index map[*Group]int, groups []sessionGroup) *sessionLayout {
	if n == nil {
		return nil
	}
	if n.leaf != nil {
		gi, ok := index[n.leaf]
		if !ok || gi >= len(groups) {
			return nil
		}
		return &sessionLayout{Group: gi}
	}
	a := pruneLayout(n.a, index, groups)
	b := pruneLayout(n.b, index, groups)
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	return &sessionLayout{Dir: n.dir, Ratio: n.ratio, A: a, B: b}
}

// pruneSessionFiles removes sessions older than 30 days and keeps at most the
// 32 most recent files.
func pruneSessionFiles() {
	dir := sessionsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		name string
		mod  time.Time
	}
	var files []item
	cutoff := time.Now().Add(-sessionMaxAgeDays * 24 * time.Hour)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
			continue
		}
		files = append(files, item{name: e.Name(), mod: info.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	for i := sessionMaxFiles; i < len(files); i++ {
		_ = os.Remove(filepath.Join(dir, files[i].name))
	}
}

// loadSessionFile reads and validates the workspace session. Missing files
// and non-regular tab paths are skipped.
func loadSessionFile(root string) (*sessionFile, bool) {
	data, err := os.ReadFile(sessionPath(root))
	if err != nil {
		return nil, false
	}
	var sf sessionFile
	if err := json.Unmarshal(data, &sf); err != nil {
		return nil, false
	}
	if sf.Root != "" && sf.Root != root {
		return nil, false
	}
	if len(sf.Groups) == 0 {
		return nil, false
	}
	return &sf, true
}

// RestoreSession restores the saved workspace tabs and split layout. Explicit
// CLI files take precedence, so callers skip this when files are passed.
// It reports whether anything was restored.
func (a *App) RestoreSession() bool {
	key := a.workspaceSessionKey()
	if !a.cfg.RestoreTabs || key == "" {
		return false
	}
	sf, ok := loadSessionFile(key)
	if !ok {
		return false
	}
	// Build empty groups first.
	var groups []*Group
	for range sf.Groups {
		groups = append(groups, &Group{ID: a.nextGroupID})
		a.nextGroupID++
	}
	// Restore at most 128 text tabs total; skip missing or non-regular files.
	total := 0
	for gi := range sf.Groups {
		sg := &sf.Groups[gi]
		g := groups[gi]
		for _, st := range sg.Tabs {
			if total >= sessionMaxTabs {
				break
			}
			info, err := os.Stat(st.Path)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			var buf *editor.Buffer
			if sh := findSharedView(groups, st.Path); sh != nil {
				buf = editor.NewBuffer(sh.doc)
				buf.Hist = sh.hist
			} else {
				buf, err = a.loadBuffer(st.Path)
				if err != nil {
					continue
				}
			}
			t := a.newTab(buf)
			if st.Lang != "" {
				t.LangManual = st.Lang
				a.applyTabLanguage(t)
			}
			t.mtime = info.ModTime()
			mb := info.Size() / (1024 * 1024)
			if a.cfg.LargeFileHighlightMB > 0 && mb >= int64(a.cfg.LargeFileHighlightMB) {
				t.Syn = nil
			}
			if a.cfg.LargeFileReadOnlyMB > 0 && mb >= int64(a.cfg.LargeFileReadOnlyMB) {
				t.ReadOnly = true
			}
			t.Pinned = st.Pinned
			line, col := buf.Doc.ClampPos(st.Line, st.Col)
			buf.Cursor = core.Pos{Line: line, Col: col}
			t.Top = max(0, st.Top)
			g.Tabs = append(g.Tabs, t)
			total++
		}
		if len(g.Tabs) > 0 {
			g.Active = min(max(sg.Active, 0), len(g.Tabs)-1)
		}
	}
	// Drop groups with no restorable tabs and rebuild the layout.
	var kept []*Group
	mapping := map[*Group]int{}
	for _, g := range groups {
		if len(g.Tabs) == 0 {
			continue
		}
		mapping[g] = len(kept)
		kept = append(kept, g)
	}
	if len(kept) == 0 {
		return false
	}
	layout := decodeLayout(sf.Layout, groups)
	if layout == nil {
		// No valid layout: fall back to a single group holding the first
		// group's tabs and drop the rest (keeps only reachable tabs).
		first := kept[0]
		kept = []*Group{first}
		layout = newLeaf(first)
	}
	// Rebuild layout against the pruned group list: decodeLayout referenced
	// original group pointers, which still exist; prune layout leaves not in
	// mapping.
	layout = pruneTree(layout, mapping)
	if layout == nil {
		layout = newLeaf(kept[0])
	}
	// Make sure every kept group is reachable in the layout tree.
	present := map[*Group]bool{}
	var markLeaves func(n *splitNode)
	markLeaves = func(n *splitNode) {
		if n == nil {
			return
		}
		if n.leaf != nil {
			present[n.leaf] = true
			return
		}
		markLeaves(n.a)
		markLeaves(n.b)
	}
	markLeaves(layout)
	for _, g := range kept {
		if !present[g] {
			layout = &splitNode{dir: splitRight, a: layout, b: newLeaf(g), ratio: 0.5}
			present[g] = true
		}
	}
	a.groups = kept
	a.layout = layout
	a.dividers = a.dividers[:0]
	// Pick the active group: saved active group if it survived, else first.
	active := 0
	for i, g := range kept {
		if g == groups[min(sf.ActiveGroup, len(groups)-1)] {
			active = i
			break
		}
	}
	a.activeGroup = active
	g := a.groups[active]
	a.tabs = g.Tabs
	a.active = g.Active
	a.focus = focusEditor
	for _, t := range a.tabs {
		a.lspOpen(t)
	}
	return true
}

// pruneTree drops leaves whose groups are not in mapping and collapses
// parents with a missing child.
func pruneTree(n *splitNode, mapping map[*Group]int) *splitNode {
	if n == nil {
		return nil
	}
	if n.leaf != nil {
		if _, ok := mapping[n.leaf]; !ok {
			return nil
		}
		return n
	}
	a := pruneTree(n.a, mapping)
	b := pruneTree(n.b, mapping)
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	n.a, n.b = a, b
	return n
}

// clearSession deletes the saved tabs for this workspace and pauses saving
// until the next launch (Session: Clear Saved Tabs).
func (a *App) clearSession() {
	a.sessionPaused = true
	if key := a.workspaceSessionKey(); key != "" {
		_ = os.Remove(sessionPath(key))
	}
	a.toast("Cleared saved session tabs", toastInfo)
}
