package app

import (
	"path/filepath"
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
	Include       string
	Exclude       string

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

// searchRow is one visible row of the Search result tree: a file header or a
// match line.
type searchRow struct {
	IsFile bool
	Path   string
	Count  int
	Match  search.Match
}

// searchRows flattens Results into file header rows plus match rows for
// expanded files.
func (a *App) searchRows() []searchRow {
	st := &a.searchView
	rows := make([]searchRow, 0, len(st.Results)+4)
	lastPath := ""
	for _, m := range st.Results {
		if m.Path != lastPath {
			lastPath = m.Path
			count := 0
			for _, o := range st.Results {
				if o.Path == m.Path {
					count++
				}
			}
			rows = append(rows, searchRow{IsFile: true, Path: m.Path, Count: count})
		}
		if st.Collapsed != nil && st.Collapsed[m.Path] {
			continue
		}
		rows = append(rows, searchRow{Path: m.Path, Match: m})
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
		Include:       splitGlobList(st.Include),
		Exclude:       splitGlobList(st.Exclude),
		Max:           search.DefaultMax,
	}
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
	if strings.TrimSpace(st.Query) == "" || a.root == "" {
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
	st.debounceAt = a.now().Add(150 * time.Millisecond)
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
	if strings.TrimSpace(query) == "" || a.root == "" {
		st.Searching = false
		return
	}
	fn := a.searchOptsFn
	if fn == nil {
		fn = search.FindChecked
	}
	root, opts, seq := a.root, a.searchViewOptions(), st.seq
	st.Searching = true
	go func() {
		matches, err := fn(root, query, opts)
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

// runSidebarSearchNow bypasses the debounce for tests and immediate refresh.
func (a *App) runSidebarSearchNow() {
	st := &a.searchView
	st.debouncePending = false
	if strings.TrimSpace(st.Query) == "" {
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
	matches, err := fn(a.root, st.Query, a.searchViewOptions())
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
	}
	a.scheduleSidebarSearch()
}

// promptSearchGlob opens an input prompt for the include/exclude globs.
func (a *App) promptSearchGlob(key string) {
	st := &a.searchView
	title, initial := "Include files (globs, comma separated)", st.Include
	if key == "exclude" {
		title, initial = "Exclude files (globs, comma separated)", st.Exclude
	}
	a.openInput(title, initial, func(input string) {
		if key == "exclude" {
			a.searchView.Exclude = strings.TrimSpace(input)
		} else {
			a.searchView.Include = strings.TrimSpace(input)
		}
		a.scheduleSidebarSearch()
	})
}

// activateSearchRow opens the selected match or toggles the selected file
// group.
func (a *App) activateSearchRow(row searchRow) {
	if row.IsFile {
		if a.searchView.Collapsed == nil {
			a.searchView.Collapsed = map[string]bool{}
		}
		a.searchView.Collapsed[row.Path] = !a.searchView.Collapsed[row.Path]
		a.clampSearchSel()
		return
	}
	m := row.Match
	a.openLocation(m.Path, m.Line, m.Col)
}

// handleSearchViewKey handles keys while the Search sidebar view is focused.
func (a *App) handleSearchViewKey(ev *tcell.EventKey) {
	st := &a.searchView
	mods := ev.Modifiers()
	switch ev.Key() {
	case tcell.KeyEscape:
		a.focus = focusEditor
	case tcell.KeyEnter:
		st.Rows = a.searchRows()
		if st.Sel >= 0 && st.Sel < len(st.Rows) {
			a.activateSearchRow(st.Rows[st.Sel])
		}
	case tcell.KeyUp:
		a.moveSearchSel(-1)
	case tcell.KeyDown:
		a.moveSearchSel(1)
	case tcell.KeyPgUp:
		a.moveSearchSel(-8)
	case tcell.KeyPgDn:
		a.moveSearchSel(8)
	case tcell.KeyLeft:
		st.Rows = a.searchRows()
		if st.Sel >= 0 && st.Sel < len(st.Rows) {
			row := st.Rows[st.Sel]
			if row.IsFile {
				if st.Collapsed == nil {
					st.Collapsed = map[string]bool{}
				}
				st.Collapsed[row.Path] = true
				a.clampSearchSel()
			}
		}
	case tcell.KeyRight:
		st.Rows = a.searchRows()
		if st.Sel >= 0 && st.Sel < len(st.Rows) {
			row := st.Rows[st.Sel]
			if row.IsFile && st.Collapsed != nil && st.Collapsed[row.Path] {
				delete(st.Collapsed, row.Path)
				a.clampSearchSel()
			}
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if mods&(tcell.ModCtrl|tcell.ModAlt) != 0 {
			return
		}
		rs := []rune(st.Query)
		if len(rs) > 0 {
			st.Query = string(rs[:len(rs)-1])
			st.Sel, st.Scroll = 0, 0
			a.scheduleSidebarSearch()
		}
	case tcell.KeyCtrlI:
		a.promptSearchGlob("include")
	case tcell.KeyCtrlE:
		a.promptSearchGlob("exclude")
	case tcell.KeyRune:
		if mods&tcell.ModCtrl != 0 {
			switch strings.ToLower(ev.Str()) {
			case "h":
				a.searchReplaceFlow()
			}
			return
		}
		if mods&tcell.ModAlt != 0 {
			switch strings.ToLower(ev.Str()) {
			case "c":
				a.toggleSearchOption("case")
			case "r":
				a.toggleSearchOption("regex")
			}
			return
		}
		if mods&tcell.ModMeta != 0 {
			return
		}
		s := ev.Str()
		if s != "" {
			st.Query += s
			st.Sel, st.Scroll = 0, 0
			a.scheduleSidebarSearch()
		}
	}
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

// searchReplaceFlow asks for the search/replacement text (reusing the current
// query when present) and replaces across workspace files.
func (a *App) searchReplaceFlow() {
	st := &a.searchView
	if a.root == "" {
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
	a.promptReplaceWith(st.Query)
}

func (a *App) promptReplaceWith(query string) {
	a.openInput("Replace with (in files matching \""+query+"\")", "", func(replacement string) {
		a.replaceInFiles(query, replacement)
	})
}

// replaceInFiles applies ReplaceWithOptions synchronously, refreshes the tree
// and git state, reloads clean open tabs and reports the summary.
func (a *App) replaceInFiles(query, replacement string) {
	if strings.TrimSpace(query) == "" {
		return
	}
	opts := a.searchViewOptions()
	opts.Max = 0 // replace ignores the match cap
	res, err := search.ReplaceWithOptions(a.root, query, replacement, opts)
	if err != nil {
		a.toast("Replace failed: "+err.Error(), toastError)
		return
	}
	if res.Matches == 0 {
		a.toast("No matches replaced", toastInfo)
		return
	}
	changed := map[string]bool{}
	for _, f := range res.Files {
		changed[f.Path] = true
	}
	dirtySkipped := 0
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			p := t.Buf.Doc.Path
			if p == "" {
				continue
			}
			rel, err := filepathRelSlash(a.root, p)
			if err != nil || !changed[rel] {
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
	msg := "Replaced " + itoa(res.Matches) + " occurrence(s) in " + itoa(len(res.Files)) + " file(s)"
	if dirtySkipped > 0 {
		msg += " — " + itoa(dirtySkipped) + " unsaved buffer(s) left untouched"
		a.toast(msg, toastWarn)
	} else {
		a.toast(msg, toastInfo)
	}
}

// drawSearchPane paints the Search sidebar view: query input, option chips,
// summary and the grouped result tree. The input is focused while the sidebar
// is focused, so typing edits the query directly.
func (a *App) drawSearchPane(c *ui.Canvas, r Rect) {
	th := a.th
	st := &a.searchView
	bg := th.SidebarBg.GetBackground()
	a.geom.searchChipRects = a.geom.searchChipRects[:0]
	if r.H < 1 {
		return
	}
	focused := a.focus == focusExplorer
	// Row 0: query input.
	inputSt := th.SidebarBg
	if focused {
		inputSt = th.SidebarSelected
	}
	c.Fill(r.X, r.Y, r.W, 1, inputSt)
	ibg := inputSt.GetBackground()
	c.Put(r.X+1, r.Y, 2, glyphPrompt+" ", th.Prompt.Background(ibg))
	maxQ := r.W - 5
	q := ui.Fit(st.Query, maxQ)
	end := c.Put(r.X+3, r.Y, maxQ, q, inputSt.Background(ibg))
	if focused {
		c.Set(end, r.Y, "▏", th.Prompt.Background(ibg))
	}
	if st.Query == "" && !focused {
		c.Put(r.X+3, r.Y, max(0, r.W-4), "Search workspace…", th.SidebarMuted.Background(ibg))
	}
	if r.H < 2 {
		return
	}
	// Row 1: option chips (clear, case, regex, include, exclude).
	type chip struct {
		id    string
		label string
		on    bool
	}
	chips := []chip{
		{"clear", "✕", false},
		{"case", "Aa", st.CaseSensitive},
		{"regex", ".*", st.Regex},
		{"include", "inc", st.Include != ""},
		{"exclude", "exc", st.Exclude != ""},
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
		c.Put(x, r.Y+1, w, label, cst)
		a.geom.searchChipRects = append(a.geom.searchChipRects, Rect{X: x, Y: r.Y + 1, W: w, H: 1})
		x += w + 1
	}
	if r.H < 3 {
		return
	}
	// Row 2: summary.
	var summary string
	switch {
	case st.Err != "":
		summary = "Error: " + st.Err
	case st.Searching || st.debouncePending:
		summary = "Searching…"
	case strings.TrimSpace(st.Query) == "":
		summary = "Type to search · Alt+C case · Alt+R regex · Ctrl+I/E globs"
	case len(st.Results) == 0:
		summary = "No results"
	default:
		files := 0
		last := ""
		for _, m := range st.Results {
			if m.Path != last {
				files++
				last = m.Path
			}
		}
		summary = itoa(len(st.Results)) + " results in " + itoa(files) + " files"
	}
	sumSt := th.SidebarMuted.Background(bg)
	if st.Err != "" {
		sumSt = th.DiagError.Background(bg)
	}
	c.Put(r.X+2, r.Y+2, max(0, r.W-3), ui.Fit(summary, max(0, r.W-3)), sumSt)
	if r.H < 4 {
		return
	}
	rows := a.searchRows()
	st.Rows = rows
	top := r.Y + 3
	visible := r.H - 3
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
		if row.IsFile {
			collapsed := st.Collapsed != nil && st.Collapsed[row.Path]
			chev := glyphChevDown
			if collapsed {
				chev = glyphChevRight
			}
			c.Set(r.X+2, y, chev, muted)
			ic := fileicons.ForFile(row.Path)
			cx := r.X + 4
			cx += drawStyledGlyph(c, cx, y, ic.Glyph, a.iconStyle(ic.Color).Background(rowBg)) + 1
			countStr := " (" + itoa(row.Count) + ")"
			c.PutRight(y, r.X+r.W-2, countStr, muted)
			nameW := max(0, r.X+r.W-2-ui.Width(countStr)-1-cx)
			c.Put(cx, y, nameW, ui.Fit(row.Path, nameW), textSt.Bold(true))
			continue
		}
		m := row.Match
		c.Put(r.X+4, y, 10, itoa(m.Line)+":"+itoa(m.Col), muted)
		textW := max(0, r.X+r.W-5-13)
		// Highlight matched runes within the trimmed line text.
		text := m.Text
		positions := map[int]bool{}
		for _, p := range m.Positions {
			positions[p] = true
		}
		// In regex/case-insensitive modes Positions may be approximate; plain
		// rendering still works when empty.
		if len(m.Positions) == 0 {
			c.Put(r.X+17, y, textW, ui.Fit(text, textW), textSt)
			continue
		}
		runes := []rune(text)
		cx := r.X + 17
		limit := r.X + 17 + textW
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

// handleSearchViewMouse handles clicks inside the Search sidebar view:
// option chips and result rows (click selects; double click activates; file
// rows also toggle on the chevron).
func (a *App) handleSearchViewMouse(mx, my int, btn tcell.ButtonMask, mods tcell.ModMask, sidebarRect Rect) bool {
	if btn&tcell.Button1 == 0 {
		return false
	}
	// Option chips.
	ids := []string{"clear", "case", "regex", "include", "exclude"}
	for i, cr := range a.geom.searchChipRects {
		if !cr.Contains(mx, my) {
			continue
		}
		id := ""
		if i < len(ids) {
			id = ids[i]
		}
		st := &a.searchView
		switch id {
		case "clear":
			st.Query = ""
			st.Results, st.Rows = nil, nil
			st.Err = ""
			st.Sel, st.Scroll = 0, 0
			a.scheduleSidebarSearch()
		case "case", "regex":
			a.toggleSearchOption(id)
		case "include", "exclude":
			a.promptSearchGlob(id)
		}
		return true
	}
	// Result rows.
	rows := a.searchRows()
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
		if dbl {
			a.activateSearchRow(rows[idx])
		} else if rows[idx].IsFile && mx < sidebarRect.X+6 {
			// Clicking the file chevron toggles the group immediately.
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
