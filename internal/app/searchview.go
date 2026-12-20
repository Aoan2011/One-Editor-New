package app

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/fileicons"
	"github.com/one-editor-new/one-editor-new/internal/search"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// searchViewState holds the sidebar Search view: query text, toggles, globs,
// grouped workspace matches and selection. Search runs asynchronously after a
// short debounce; stale results are discarded through seq.
type searchViewState struct {
	Query         string
	CaseSensitive bool
	Regex         bool
	WholeWord     bool
	Include       string
	Exclude       string

	// Inline secondary inputs: replace row (Ctrl+H), include and exclude glob
	// rows (Ctrl+I / Ctrl+E or clicking the inc/exc chips). Focus selects which
	// input receives typing (searchFocus* constants).
	ReplaceOpen bool
	Replace     string
	IncludeOpen bool
	ExcludeOpen bool
	Focus       int

	Results   []search.Match
	Collapsed map[string]bool

	Sel    int
	Scroll int
	Rows   []searchRow

	Searching bool
	Err       string

	seq             int
	debouncePending bool
	debounceAt      time.Time
}

// Search view input focus identifiers. Visible inputs are ordered query,
// replace (when open), include (when open), exclude (when open); Tab and
// Shift+Tab cycle through the visible ones.
const (
	searchFocusQuery = iota
	searchFocusReplace
	searchFocusInclude
	searchFocusExclude
)

// searchRow is one visible row of the Search result tree: a workspace-folder
// group header (multi-root only), a file header or a match line.
type searchRow struct {
	IsRoot bool
	IsFile bool
	Root   int
	// Path is the display/relative path for file rows and the collapse key
	// for file/root rows.
	Path  string
	Label string
	Count int
	Match search.Match
}

// searchFileKey returns the collapse-map key for a file under workspace folder
// root. Single-root searches keep the bare relative path.
func (a *App) searchFileKey(root int, path string) string {
	if len(a.workspaceRoots()) <= 1 {
		return path
	}
	return itoa(root) + ":" + path
}

// searchRootKey returns the collapse-map key for a root group header.
func (a *App) searchRootKey(root int) string {
	return "\x00root:" + itoa(root)
}

// searchRows flattens Results into root headers (multi-root), file headers
// plus match rows for expanded files.
func (a *App) searchRows() []searchRow {
	st := &a.searchView
	multi := len(a.workspaceRoots()) > 1
	rows := make([]searchRow, 0, len(st.Results)+4)
	if !multi {
		lastPath := ""
		for _, m := range st.Results {
			key := a.searchFileKey(0, m.Path)
			if m.Path != lastPath {
				lastPath = m.Path
				count := 0
				for _, o := range st.Results {
					if o.Path == m.Path && o.Root == m.Root {
						count++
					}
				}
				rows = append(rows, searchRow{IsFile: true, Root: m.Root, Path: key, Label: m.Path, Count: count})
			}
			if st.Collapsed != nil && st.Collapsed[key] {
				continue
			}
			rows = append(rows, searchRow{Root: m.Root, Path: key, Label: m.Path, Match: m})
		}
		return rows
	}
	// Multi-root: emit a root header before the first file of each folder.
	seenRoot := map[int]bool{}
	rootCollapsed := map[int]bool{}
	seenFile := map[string]bool{}
	rootCounts := map[int]int{}
	for _, m := range st.Results {
		rootCounts[m.Root]++
	}
	for _, m := range st.Results {
		if !seenRoot[m.Root] {
			seenRoot[m.Root] = true
			rk := a.searchRootKey(m.Root)
			rows = append(rows, searchRow{IsRoot: true, Root: m.Root, Path: rk, Label: a.rootName(m.Root), Count: rootCounts[m.Root]})
			rootCollapsed[m.Root] = st.Collapsed != nil && st.Collapsed[rk]
		}
		if rootCollapsed[m.Root] {
			continue
		}
		key := a.searchFileKey(m.Root, m.Path)
		if !seenFile[key] {
			seenFile[key] = true
			count := 0
			for _, o := range st.Results {
				if o.Path == m.Path && o.Root == m.Root {
					count++
				}
			}
			rows = append(rows, searchRow{IsFile: true, Root: m.Root, Path: key, Label: m.Path, Count: count})
		}
		if st.Collapsed != nil && st.Collapsed[key] {
			continue
		}
		rows = append(rows, searchRow{Root: m.Root, Path: key, Label: m.Path, Match: m})
	}
	return rows
}

// splitGlobList splits comma-separated include/exclude globs.
func splitGlobList(s string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' }) {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// searchViewOptions builds search.Options from the sidebar toggles.
func (a *App) searchViewOptions() search.Options {
	st := &a.searchView
	return search.Options{
		Regex:         st.Regex,
		CaseSensitive: st.CaseSensitive,
		WholeWord:     st.WholeWord,
		Include:       splitGlobList(st.Include),
		Exclude:       splitGlobList(st.Exclude),
		Max:           search.DefaultMax,
	}
}

// runSearchAcrossRoots runs fn for every workspace folder and merges the
// matches, stamping each match with its folder index.
func (a *App) runSearchAcrossRoots(fn func(root, query string, opts search.Options) ([]search.Match, error), query string, opts search.Options) ([]search.Match, error) {
	roots := a.workspaceRoots()
	var all []search.Match
	for i, root := range roots {
		if root == "" {
			continue
		}
		matches, err := fn(root, query, a.searchOptionsForRoot(opts, i))
		if err != nil {
			return nil, err
		}
		for _, m := range matches {
			m.Root = i
			all = append(all, m)
		}
	}
	return all, nil
}

// clampSearchSel keeps the Search selection inside the visible rows.
func (a *App) clampSearchSel() {
	st := &a.searchView
	st.Rows = a.searchRows()
	if len(st.Rows) == 0 {
		st.Sel, st.Scroll = 0, 0
		return
	}
	st.Sel = clampInt(st.Sel, 0, len(st.Rows)-1)
}

// scheduleSidebarSearch debounces a sidebar search update after the query or
// options changed. Old in-flight results are invalidated immediately.
func (a *App) scheduleSidebarSearch() {
	st := &a.searchView
	st.seq++
	if strings.TrimSpace(st.Query) == "" || len(a.workspaceRoots()) == 0 || a.root == "" {
		st.Results = nil
		st.Rows = nil
		st.Err = ""
		st.Searching = false
		st.Sel, st.Scroll = 0, 0
		st.debouncePending = false
		return
	}
	st.Err = ""
	st.Searching = true
	st.debouncePending = true
	st.debounceAt = a.now().Add(a.searchDebounce())
}

// searchDebounce returns the debounce delay for sidebar searches (150ms by
// default; tests and tuning may override a.searchDebounceMs).
func (a *App) searchDebounce() time.Duration {
	if a.searchDebounceMs > 0 {
		return time.Duration(a.searchDebounceMs) * time.Millisecond
	}
	return 150 * time.Millisecond
}

// tickSidebarSearch starts a due debounced sidebar search.
func (a *App) tickSidebarSearch(now time.Time) {
	st := &a.searchView
	if !st.debouncePending || now.Before(st.debounceAt) {
		return
	}
	st.debouncePending = false
	a.startSidebarSearch()
}

// startSidebarSearch runs the search off the UI goroutine and applies results
// through Post when the sequence still matches.
func (a *App) startSidebarSearch() {
	st := &a.searchView
	query := st.Query
	if strings.TrimSpace(query) == "" || len(a.workspaceRoots()) == 0 || a.root == "" {
		st.Searching = false
		return
	}
	fn := a.searchOptsFn
	if fn == nil {
		fn = search.FindChecked
	}
	opts, seq := a.searchViewOptions(), st.seq
	st.Searching = true
	go func() {
		matches, err := a.runSearchAcrossRoots(fn, query, opts)
		a.Post(func() {
			if seq != a.searchView.seq || a.sidebarView != sidebarSearch {
				return
			}
			cur := &a.searchView
			cur.Searching = false
			if err != nil {
				cur.Err = err.Error()
				cur.Results = nil
				cur.Rows = nil
				cur.Sel, cur.Scroll = 0, 0
				return
			}
			cur.Results = matches
			if cur.Collapsed == nil {
				cur.Collapsed = map[string]bool{}
			}
			cur.Sel, cur.Scroll = 0, 0
			cur.Rows = a.searchRows()
		})
	}()
}

// clearSidebarSearch clears the query, results and error state.
func (a *App) clearSidebarSearch() {
	st := &a.searchView
	st.Query = ""
	st.Results, st.Rows = nil, nil
	st.Err = ""
	st.Sel, st.Scroll = 0, 0
	st.Searching = false
	st.debouncePending = false
	st.seq++
}

// runSidebarSearchNow bypasses the debounce for tests and immediate refresh.
func (a *App) runSidebarSearchNow() {
	st := &a.searchView
	st.debouncePending = false
	if strings.TrimSpace(st.Query) == "" || len(a.workspaceRoots()) == 0 || a.root == "" {
		st.Searching = false
		st.Err = ""
		st.Results, st.Rows = nil, nil
		st.Sel, st.Scroll = 0, 0
		return
	}
	fn := a.searchOptsFn
	if fn == nil {
		fn = search.FindChecked
	}
	matches, err := a.runSearchAcrossRoots(fn, st.Query, a.searchViewOptions())
	st.Searching = false
	if err != nil {
		st.Err = err.Error()
		st.Results, st.Rows = nil, nil
	} else {
		st.Err = ""
		st.Results = matches
		st.Sel, st.Scroll = 0, 0
		st.Rows = a.searchRows()
	}
}

// toggleSearchOption flips a boolean sidebar search option.
func (a *App) toggleSearchOption(key string) {
	st := &a.searchView
	switch key {
	case "case":
		st.CaseSensitive = !st.CaseSensitive
	case "regex":
		st.Regex = !st.Regex
	case "word":
		st.WholeWord = !st.WholeWord
	}
	a.scheduleSidebarSearch()
}

// toggleSearchCollapseAll collapses all root and file groups when expand is
// false, or expands everything when true.
func (a *App) toggleSearchCollapseAll(expand bool) {
	st := &a.searchView
	if st.Collapsed == nil {
		st.Collapsed = map[string]bool{}
	}
	if expand {
		st.Collapsed = map[string]bool{}
		a.clampSearchSel()
		return
	}
	seenRoot := map[int]bool{}
	for _, m := range st.Results {
		if len(a.workspaceRoots()) > 1 && !seenRoot[m.Root] {
			seenRoot[m.Root] = true
			st.Collapsed[a.searchRootKey(m.Root)] = true
		}
		st.Collapsed[a.searchFileKey(m.Root, m.Path)] = true
	}
	st.Sel, st.Scroll = 0, 0
	a.clampSearchSel()
}

// searchHelp shows a summary of the Search view shortcuts.
func (a *App) searchHelp() {
	a.showSidebarView(sidebarSearch)
	a.toast("Search: type to filter · Alt+C case · Alt+R regex · Alt+W word · Ctrl+I/E globs · Tab switch inputs · Ctrl+H replace · Alt+Enter replace current", toastInfo)
}

// searchVisibleFocuses lists the currently visible input focus ids in Tab
// order.
func (a *App) searchVisibleFocuses() []int {
	st := &a.searchView
	out := []int{searchFocusQuery}
	if st.ReplaceOpen {
		out = append(out, searchFocusReplace)
	}
	if st.IncludeOpen {
		out = append(out, searchFocusInclude)
	}
	if st.ExcludeOpen {
		out = append(out, searchFocusExclude)
	}
	return out
}

// focusSearchInput opens the secondary input row belonging to id and focuses
// it.
func (a *App) focusSearchInput(id int) {
	st := &a.searchView
	switch id {
	case searchFocusReplace:
		st.ReplaceOpen = true
	case searchFocusInclude:
		st.IncludeOpen = true
	case searchFocusExclude:
		st.ExcludeOpen = true
	}
	st.Focus = id
}

// closeSearchSecondary closes the replace/include/exclude rows and returns
// focus to the query.
func (a *App) closeSearchSecondary() {
	st := &a.searchView
	st.ReplaceOpen = false
	st.IncludeOpen = false
	st.ExcludeOpen = false
	st.Focus = searchFocusQuery
}

// cycleSearchFocus moves focus to the next (or previous) visible input.
func (a *App) cycleSearchFocus(reverse bool) {
	st := &a.searchView
	ids := a.searchVisibleFocuses()
	if len(ids) <= 1 {
		return
	}
	idx := 0
	for i, id := range ids {
		if id == st.Focus {
			idx = i
			break
		}
	}
	if reverse {
		idx = (idx - 1 + len(ids)) % len(ids)
	} else {
		idx = (idx + 1) % len(ids)
	}
	st.Focus = ids[idx]
}

// openSearchGlobInput opens and focuses the inline include or exclude row.
func (a *App) openSearchGlobInput(key string) {
	if key == "exclude" {
		a.focusSearchInput(searchFocusExclude)
		return
	}
	a.focusSearchInput(searchFocusInclude)
}

// activateSearchRow opens the selected match or toggles the selected group.
func (a *App) activateSearchRow(row searchRow) {
	if row.IsRoot || row.IsFile {
		if a.searchView.Collapsed == nil {
			a.searchView.Collapsed = map[string]bool{}
		}
		a.searchView.Collapsed[row.Path] = !a.searchView.Collapsed[row.Path]
		a.clampSearchSel()
		return
	}
	m := row.Match
	a.openLocationInRoot(m.Root, m.Path, m.Line, m.Col)
}

// handleSearchViewKey handles keys while the Search sidebar view is focused.
func (a *App) handleSearchViewKey(ev *tcell.EventKey) {
	st := &a.searchView
	mods := ev.Modifiers()
	switch ev.Key() {
	case tcell.KeyEscape:
		if a.replaceJob != nil {
			a.cancelReplace()
			return
		}
		if st.ReplaceOpen || st.IncludeOpen || st.ExcludeOpen {
			a.closeSearchSecondary()
			return
		}
		a.focus = focusEditor
	case tcell.KeyEnter:
		switch st.Focus {
		case searchFocusReplace:
			if mods&tcell.ModAlt != 0 {
				a.replaceCurrentSearchMatch()
			} else {
				a.startReplaceInFiles(st.Query, st.Replace)
			}
			return
		case searchFocusInclude, searchFocusExclude:
			st.Focus = searchFocusQuery
			return
		}
		st.Rows = a.searchRows()
		if st.Sel >= 0 && st.Sel < len(st.Rows) {
			a.activateSearchRow(st.Rows[st.Sel])
		}
	case tcell.KeyTab:
		a.cycleSearchFocus(mods&tcell.ModShift != 0)
	case tcell.KeyBacktab:
		a.cycleSearchFocus(true)
	case tcell.KeyUp:
		a.moveSearchSel(-1)
	case tcell.KeyDown:
		a.moveSearchSel(1)
	case tcell.KeyPgUp:
		a.moveSearchSel(-8)
	case tcell.KeyPgDn:
		a.moveSearchSel(8)
	case tcell.KeyLeft:
		if st.Focus != searchFocusQuery {
			return
		}
		st.Rows = a.searchRows()
		if st.Sel >= 0 && st.Sel < len(st.Rows) {
			row := st.Rows[st.Sel]
			if row.IsFile || row.IsRoot {
				if st.Collapsed == nil {
					st.Collapsed = map[string]bool{}
				}
				st.Collapsed[row.Path] = true
				a.clampSearchSel()
			}
		}
	case tcell.KeyRight:
		if st.Focus != searchFocusQuery {
			return
		}
		st.Rows = a.searchRows()
		if st.Sel >= 0 && st.Sel < len(st.Rows) {
			row := st.Rows[st.Sel]
			if (row.IsFile || row.IsRoot) && st.Collapsed != nil && st.Collapsed[row.Path] {
				delete(st.Collapsed, row.Path)
				a.clampSearchSel()
			}
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if mods&(tcell.ModCtrl|tcell.ModAlt) != 0 {
			return
		}
		a.backspaceSearchInput()
	case tcell.KeyCtrlI:
		a.openSearchGlobInput("include")
	case tcell.KeyCtrlE:
		a.openSearchGlobInput("exclude")
	case tcell.KeyCtrlH:
		a.toggleSearchReplace()
	case tcell.KeyRune:
		if mods&tcell.ModCtrl != 0 {
			switch strings.ToLower(ev.Str()) {
			case "h":
				a.toggleSearchReplace()
			}
			return
		}
		if mods&tcell.ModAlt != 0 {
			switch strings.ToLower(ev.Str()) {
			case "c":
				a.toggleSearchOption("case")
			case "r":
				a.toggleSearchOption("regex")
			case "w":
				a.toggleSearchOption("word")
			}
			return
		}
		if mods&tcell.ModMeta != 0 {
			return
		}
		if s := ev.Str(); s != "" {
			a.typeSearchInput(s)
		}
	}
}

// typeSearchInput inserts text into the focused Search view input.
func (a *App) typeSearchInput(text string) {
	st := &a.searchView
	switch st.Focus {
	case searchFocusReplace:
		if st.ReplaceOpen {
			st.Replace += text
		}
	case searchFocusInclude:
		if st.IncludeOpen {
			st.Include += text
			a.scheduleSidebarSearch()
		}
	case searchFocusExclude:
		if st.ExcludeOpen {
			st.Exclude += text
			a.scheduleSidebarSearch()
		}
	default:
		st.Query += text
		st.Sel, st.Scroll = 0, 0
		a.scheduleSidebarSearch()
	}
}

// backspaceSearchInput removes one rune from the focused Search view input.
func (a *App) backspaceSearchInput() {
	st := &a.searchView
	trimLast := func(v string) string {
		rs := []rune(v)
		if len(rs) == 0 {
			return v
		}
		return string(rs[:len(rs)-1])
	}
	switch st.Focus {
	case searchFocusReplace:
		st.Replace = trimLast(st.Replace)
	case searchFocusInclude:
		st.Include = trimLast(st.Include)
		a.scheduleSidebarSearch()
	case searchFocusExclude:
		st.Exclude = trimLast(st.Exclude)
		a.scheduleSidebarSearch()
	default:
		rs := []rune(st.Query)
		if len(rs) > 0 {
			st.Query = string(rs[:len(rs)-1])
			st.Sel, st.Scroll = 0, 0
			a.scheduleSidebarSearch()
		}
	}
}

// toggleSearchReplace opens or closes the inline replace row (Ctrl+H), moving
// keyboard focus between the query and replace inputs.
func (a *App) toggleSearchReplace() {
	st := &a.searchView
	if st.ReplaceOpen {
		if st.Focus == searchFocusReplace {
			st.Focus = searchFocusQuery
		} else {
			st.Focus = searchFocusReplace
		}
		return
	}
	st.ReplaceOpen = true
	st.Focus = searchFocusReplace
}

// moveSearchSel moves the selection within the visible result rows.
func (a *App) moveSearchSel(delta int) {
	st := &a.searchView
	st.Rows = a.searchRows()
	if len(st.Rows) == 0 {
		return
	}
	st.Sel = clampInt(st.Sel+delta, 0, len(st.Rows)-1)
}

// searchReplaceFlow opens the replace UI. With the Search view focused and a
// query present it opens the inline replace row; an empty query keeps the
// prompt flow (find, then replacement).
func (a *App) searchReplaceFlow() {
	st := &a.searchView
	if len(a.workspaceRoots()) == 0 || a.root == "" {
		a.toast("No workspace folder to replace in", toastWarn)
		return
	}
	if strings.TrimSpace(st.Query) == "" {
		a.openInput("Replace in files — find", "", func(q string) {
			q = strings.TrimSpace(q)
			if q == "" {
				return
			}
			st.Query = q
			a.promptReplaceWith(q)
		})
		return
	}
	if a.sidebarView == sidebarSearch && a.sidebarVisible {
		a.focus = focusExplorer
		st.ReplaceOpen = true
		st.Focus = searchFocusReplace
		return
	}
	a.promptReplaceWith(st.Query)
}

func (a *App) promptReplaceWith(query string) {
	a.openInput("Replace with (in files matching \""+query+"\")", "", func(replacement string) {
		a.replaceInFiles(query, replacement)
	})
}

// replaceInFiles applies ReplaceWithOptions across every workspace folder,
// refreshes the tree and git state, reloads clean open tabs and reports the
// summary.
func (a *App) replaceInFiles(query, replacement string) {
	if strings.TrimSpace(query) == "" {
		return
	}
	opts := a.searchViewOptions()
	opts.Max = 0 // replace ignores the match cap
	changed := map[string]bool{}
	totalMatches, totalFiles, totalSkipped := 0, 0, 0
	for i, root := range a.workspaceRoots() {
		if root == "" {
			continue
		}
		res, err := search.ReplaceWithOptions(root, query, replacement, a.searchOptionsForRoot(opts, i))
		if err != nil {
			a.toast("Replace failed: "+err.Error(), toastError)
			return
		}
		totalMatches += res.Matches
		totalFiles += len(res.Files)
		totalSkipped += res.Skipped
		for _, f := range res.Files {
			changed[filepath.Clean(filepath.Join(root, filepath.FromSlash(f.Path)))] = true
		}
	}
	if totalMatches == 0 {
		a.toast("No matches replaced", toastInfo)
		return
	}
	dirtySkipped := 0
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			p := t.Buf.Doc.Path
			if p == "" || !changed[filepath.Clean(p)] {
				continue
			}
			if t.Buf.Doc.Dirty {
				t.diskChanged = true
				dirtySkipped++
				continue
			}
			a.reloadTabFromDisk(t)
		}
	}
	a.reloadTree()
	a.refreshGit()
	// Refresh the sidebar results immediately when the Search view is active,
	// otherwise schedule a debounced refresh for the next time it opens.
	if a.sidebarView == sidebarSearch && strings.TrimSpace(a.searchView.Query) != "" {
		a.searchView.seq++
		a.runSidebarSearchNow()
	} else if a.searchView.Query != "" {
		a.scheduleSidebarSearch()
	}
	msg := "Replaced " + itoa(totalMatches) + " occurrence(s) in " + itoa(totalFiles) + " file(s)"
	if dirtySkipped > 0 {
		msg += " — " + itoa(dirtySkipped) + " unsaved buffer(s) left untouched"
		a.toast(msg, toastWarn)
	} else if totalSkipped > 0 {
		msg += " — " + itoa(totalSkipped) + " file(s) skipped"
		a.toast(msg, toastInfo)
	} else {
		a.toast(msg, toastInfo)
	}
}

// drawSearchPane paints the Search sidebar view: query input (plus an inline
// replace row when open), option chips, summary and the grouped result tree.
// The input is focused while the sidebar is focused, so typing edits directly.
func (a *App) drawSearchPane(c *ui.Canvas, r Rect) {
	th := a.th
	st := &a.searchView
	bg := th.SidebarBg.GetBackground()
	a.geom.searchChipRects = a.geom.searchChipRects[:0]
	a.geom.searchInputRects = a.geom.searchInputRects[:0]
	a.geom.searchInputIDs = a.geom.searchInputIDs[:0]
	if r.H < 1 {
		return
	}
	focused := a.focus == focusExplorer
	drawInputRow := func(y, id int, prompt, text, placeholder string) {
		active := st.Focus == id
		a.geom.searchInputRects = append(a.geom.searchInputRects, Rect{X: r.X, Y: y, W: r.W, H: 1})
		a.geom.searchInputIDs = append(a.geom.searchInputIDs, id)
		inputSt := th.SidebarBg
		if focused && active {
			inputSt = th.SidebarSelected
		}
		c.Fill(r.X, y, r.W, 1, inputSt)
		ibg := inputSt.GetBackground()
		c.Put(r.X+1, y, 2, prompt+" ", th.Prompt.Background(ibg))
		maxQ := max(0, r.W-5)
		q := ui.Fit(text, maxQ)
		end := c.Put(r.X+3, y, maxQ, q, inputSt.Background(ibg))
		if focused && active {
			c.Set(end, y, "▏", th.Prompt.Background(ibg))
		}
		if text == "" && !(focused && active) {
			c.Put(r.X+3, y, max(0, r.W-4), placeholder, th.SidebarMuted.Background(ibg))
		}
	}
	row := r.Y
	type inputSpec struct {
		id          int
		prompt      string
		text        string
		placeholder string
	}
	inputs := []inputSpec{{searchFocusQuery, glyphPrompt, st.Query, "Search workspace…"}}
	if st.ReplaceOpen {
		inputs = append(inputs, inputSpec{searchFocusReplace, "⇄", st.Replace, "Replace…"})
	}
	if st.IncludeOpen {
		inputs = append(inputs, inputSpec{searchFocusInclude, "+", st.Include, "Include globs (e.g. *.go, src/**)"})
	}
	if st.ExcludeOpen {
		inputs = append(inputs, inputSpec{searchFocusExclude, "-", st.Exclude, "Exclude globs (e.g. vendor/**)"})
	}
	for _, in := range inputs {
		if row >= r.Y+r.H {
			return
		}
		drawInputRow(row, in.id, in.prompt, in.text, in.placeholder)
		row++
	}
	// Option chips (clear, case, regex, whole word, include, exclude).
	type chip struct {
		id    string
		label string
		on    bool
	}
	chips := []chip{
		{"clear", "✕", false},
		{"case", "Aa", st.CaseSensitive},
		{"regex", ".*", st.Regex},
		{"word", "ab", st.WholeWord},
		{"include", "inc", st.Include != "" || st.IncludeOpen},
		{"exclude", "exc", st.Exclude != "" || st.ExcludeOpen},
	}
	if row >= r.Y+r.H {
		return
	}
	x := r.X + 1
	for _, ch := range chips {
		label := " " + ch.label + " "
		w := ui.Width(label)
		if x+w > r.X+r.W-1 {
			break
		}
		cst := th.TabInactive
		if ch.on {
			cst = th.TabActive.Bold(true)
		}
		c.Put(x, row, w, label, cst)
		a.geom.searchChipRects = append(a.geom.searchChipRects, Rect{X: x, Y: row, W: w, H: 1})
		x += w + 1
	}
	row++
	if row-rectTop(r) >= r.H {
		return
	}
	// Summary row.
	var summary string
	multi := len(a.workspaceRoots()) > 1
	switch {
	case a.replaceJob != nil:
		summary = a.replaceProgress
		if summary == "" {
			summary = "Replacing…"
		}
		if !a.replaceJob.canceling {
			summary += " · Esc cancel"
		}
	case st.Err != "":
		summary = "Error: " + st.Err
	case st.Searching || st.debouncePending:
		summary = "Searching…"
	case strings.TrimSpace(st.Query) == "":
		summary = "Type to search · Aa .* ab · Ctrl+I/E globs · Ctrl+H replace"
	case len(st.Results) == 0:
		summary = "No results"
	default:
		files := 0
		seen := map[string]bool{}
		last := ""
		for _, m := range st.Results {
			key := itoa(m.Root) + ":" + m.Path
			if key != last {
				files++
				last = key
			}
			seen[key] = true
		}
		summary = itoa(len(st.Results)) + " results in " + itoa(files) + " files"
		if multi {
			rootsHit := 0
			seenRoots := map[int]bool{}
			for _, m := range st.Results {
				if !seenRoots[m.Root] {
					seenRoots[m.Root] = true
					rootsHit++
				}
			}
			summary += " · " + itoa(rootsHit) + " folders"
		}
	}
	sumSt := th.SidebarMuted.Background(bg)
	if st.Err != "" {
		sumSt = th.DiagError.Background(bg)
	}
	c.Put(r.X+2, row, max(0, r.W-3), ui.Fit(summary, max(0, r.W-3)), sumSt)
	row++
	top := row
	visible := r.Y + r.H - top
	if visible < 1 {
		return
	}
	rows := a.searchRows()
	st.Rows = rows
	if len(rows) == 0 {
		return
	}
	st.Sel = clampInt(st.Sel, 0, len(rows)-1)
	if st.Sel < st.Scroll {
		st.Scroll = st.Sel
	}
	if st.Sel >= st.Scroll+visible {
		st.Scroll = st.Sel - visible + 1
	}
	st.Scroll = clampInt(st.Scroll, 0, max(0, len(rows)-visible))
	a.geom.sideRowRects = a.geom.sideRowRects[:0]
	ind := 0
	if multi {
		ind = 2
	}
	for i := 0; i < visible; i++ {
		idx := st.Scroll + i
		if idx >= len(rows) {
			break
		}
		y := top + i
		row := rows[idx]
		rect := Rect{X: r.X, Y: y, W: r.W, H: 1}
		a.geom.sideRowRects = append(a.geom.sideRowRects, rect)
		selected := idx == st.Sel
		rowBg := bg
		textSt := th.SidebarText.Background(bg)
		muted := th.SidebarMuted.Background(bg)
		if selected {
			c.Fill(r.X, y, r.W, 1, th.SidebarSelected)
			rowBg = th.SidebarSelected.GetBackground()
			textSt = th.SidebarSelected.Background(rowBg)
			muted = th.SidebarSelectedMute
			if focused {
				c.Set(r.X, y, glyphTabAccent, th.TabAccent.Background(rowBg))
			}
		}
		if row.IsRoot {
			collapsed := st.Collapsed != nil && st.Collapsed[row.Path]
			chev := glyphChevDown
			if collapsed {
				chev = glyphChevRight
			}
			c.Set(r.X+2, y, chev, muted)
			ic := fileicons.DirOpen
			if collapsed {
				ic = fileicons.DirClosed
			}
			cx := r.X + 4
			cx += drawStyledGlyph(c, cx, y, ic.Glyph, a.iconStyle(ic.Color).Background(rowBg)) + 1
			countStr := " (" + itoa(row.Count) + ")"
			c.PutRight(y, r.X+r.W-2, countStr, muted)
			nameW := max(0, r.X+r.W-2-ui.Width(countStr)-1-cx)
			c.Put(cx, y, nameW, ui.Fit(row.Label, nameW), textSt.Bold(true))
			continue
		}
		if row.IsFile {
			collapsed := st.Collapsed != nil && st.Collapsed[row.Path]
			chev := glyphChevDown
			if collapsed {
				chev = glyphChevRight
			}
			c.Set(r.X+2+ind, y, chev, muted)
			ic := fileicons.ForFile(row.Label)
			cx := r.X + 4 + ind
			cx += drawStyledGlyph(c, cx, y, ic.Glyph, a.iconStyle(ic.Color).Background(rowBg)) + 1
			countStr := " (" + itoa(row.Count) + ")"
			c.PutRight(y, r.X+r.W-2, countStr, muted)
			nameW := max(0, r.X+r.W-2-ui.Width(countStr)-1-cx)
			c.Put(cx, y, nameW, ui.Fit(row.Label, nameW), textSt.Bold(true))
			continue
		}
		m := row.Match
		lineCol := itoa(m.Line) + ":" + itoa(m.Col)
		prefixW := 4 + ind
		textX := r.X + prefixW + max(11, ui.Width(lineCol)+1)
		c.Put(r.X+prefixW, y, max(3, textX-r.X-prefixW), lineCol, muted)
		textW := max(0, r.X+r.W-1-textX)
		text := m.Text
		positions := map[int]bool{}
		for _, p := range m.Positions {
			positions[p] = true
		}
		if len(m.Positions) == 0 {
			c.Put(textX, y, textW, ui.Fit(text, textW), textSt)
			continue
		}
		runes := []rune(text)
		cx := textX
		limit := textX + textW
		for ri := 0; ri < len(runes) && cx < limit; ri++ {
			w := ui.Width(string(runes[ri]))
			if w < 1 {
				w = 1
			}
			stCell := textSt
			if positions[ri] {
				stCell = th.SearchMatch
				if selected {
					stCell = th.PopupSelected
				}
			}
			cx = c.Put(cx, y, w, string(runes[ri]), stCell)
		}
	}
}

// rectTop returns r.Y (helper keeping the row bookkeeping readable).
func rectTop(r Rect) int { return r.Y }

// handleSearchViewMouse handles clicks inside the Search sidebar view:
// option chips and result rows (click selects; double click activates; file
// and root rows also toggle on the chevron).
func (a *App) handleSearchViewMouse(mx, my int, btn tcell.ButtonMask, mods tcell.ModMask, sidebarRect Rect) bool {
	if btn&tcell.Button1 == 0 {
		return false
	}
	// Option chips.
	ids := []string{"clear", "case", "regex", "word", "include", "exclude"}
	for i, cr := range a.geom.searchChipRects {
		if !cr.Contains(mx, my) {
			continue
		}
		id := ""
		if i < len(ids) {
			id = ids[i]
		}
		switch id {
		case "clear":
			a.clearSidebarSearch()
			a.closeSearchSecondary()
		case "case", "regex", "word":
			a.toggleSearchOption(id)
		case "include", "exclude":
			a.openSearchGlobInput(id)
		}
		return true
	}
	// Inline inputs: clicking focuses the clicked query/replace/glob row.
	st := &a.searchView
	for i, ir := range a.geom.searchInputRects {
		if !ir.Contains(mx, my) {
			continue
		}
		if i < len(a.geom.searchInputIDs) {
			st.Focus = a.geom.searchInputIDs[i]
		}
		return true
	}
	// Result rows.
	rows := a.searchRows()
	multi := len(a.workspaceRoots()) > 1
	for i, rr := range a.geom.sideRowRects {
		if !rr.Contains(mx, my) {
			continue
		}
		idx := a.searchView.Scroll + i
		if idx >= len(rows) {
			return true
		}
		st := &a.searchView
		dbl := idx == st.Sel && a.now().Sub(a.lastClick) < 450*time.Millisecond &&
			mx == a.lastClickX && my == a.lastClickY
		a.lastClick, a.lastClickX, a.lastClickY = a.now(), mx, my
		st.Sel = idx
		chevLimit := sidebarRect.X + 6
		if multi && rows[idx].IsFile {
			chevLimit += 2
		}
		if dbl {
			a.activateSearchRow(rows[idx])
		} else if (rows[idx].IsFile || rows[idx].IsRoot) && mx < chevLimit {
			// Clicking the row chevron toggles the group immediately.
			a.activateSearchRow(rows[idx])
		}
		return true
	}
	return false
}

// filepathRelSlash returns the workspace-relative slash path of abs, or an
// error when abs is outside root.
func filepathRelSlash(root, abs string) (string, error) {
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

// promptSearchDebounce asks for the sidebar search debounce delay in
// milliseconds (0 restores the 150ms default) and persists it in state.json.
func (a *App) promptSearchDebounce() {
	cur := itoa(int(a.searchDebounce() / time.Millisecond))
	a.openInput("Search debounce delay in ms (0 = default 150ms)", cur, func(in string) {
		n, err := strconv.Atoi(strings.TrimSpace(in))
		if err != nil || n < 0 || n > 5000 {
			a.toast("Invalid debounce delay: "+in, toastWarn)
			return
		}
		a.searchDebounceMs = n
		a.saveState()
		a.toast("Search debounce: "+itoa(int(a.searchDebounce()/time.Millisecond))+"ms", toastInfo)
	})
}
