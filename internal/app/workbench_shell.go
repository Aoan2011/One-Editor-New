package app

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/fileicons"
	"github.com/one-editor-new/one-editor-new/internal/plugin"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// Sidebar view identifiers shown by the activity bar.
const (
	sidebarExplorer   = "explorer"
	sidebarSearch     = "search"
	sidebarChanges    = "changes"
	sidebarRun        = "run"
	sidebarExtensions = "extensions"
	sidebarApps       = "apps"
)

const activityBarWidth = 4

// sidebarTitle returns the display title of the active sidebar view.
func (a *App) sidebarTitle() string {
	switch a.sidebarView {
	case sidebarSearch:
		return "Search"
	case sidebarChanges:
		return "Source Control"
	case sidebarRun:
		return "Run and Debug"
	case sidebarExtensions:
		return "Extensions"
	case sidebarApps:
		return "Apps"
	default:
		return "Explorer"
	}
}

// sidebarViewGlyph returns the activity-bar glyph for the active sidebar
// view.
func (a *App) sidebarViewGlyph() string {
	switch a.sidebarView {
	case sidebarSearch:
		return "\uf002"
	case sidebarChanges:
		return glyphBranch
	case sidebarRun:
		return "\uf04b"
	case sidebarExtensions:
		return "\uf12e"
	case sidebarApps:
		return glyphApps
	default:
		return "\ue5ff"
	}
}

// sidebarAction is one clickable title-bar button of a sidebar view.
type sidebarAction struct {
	glyph string
	label string
	run   func()
}

// sidebarActions returns the title-bar action buttons of the active view.
func (a *App) sidebarActions() []sidebarAction {
	switch a.sidebarView {
	case sidebarExplorer:
		return []sidebarAction{
			{"\uf15b", "New File", a.explorerNewFile},
			{"\uf07b", "New Folder", a.explorerNewFolder},
			{"\uf021", "Refresh", a.explorerRefresh},
			{"\uf066", "Collapse All", a.collapseAllFolders},
			{"/", "Filter", a.startTreeFilter},
		}
	case sidebarSearch:
		return []sidebarAction{
			{"✕", "Clear Results", func() { a.clearSidebarSearch(); a.closeSearchSecondary() }},
			{"\uf066", "Collapse All", func() { a.toggleSearchCollapseAll(false) }},
			{"\uf067", "Expand All", func() { a.toggleSearchCollapseAll(true) }},
			{"?", "Search Help", a.searchHelp},
		}
	case sidebarChanges:
		return []sidebarAction{
			{"\uf021", "Refresh", func() { a.refreshGit(); a.toast("Source control refreshed", toastInfo) }},
		}
	case sidebarExtensions:
		return []sidebarAction{
			{"\uf021", "Reload Plugins", func() { a.pluginListSeq++; a.reloadPlugins() }},
		}
	case sidebarApps:
		return []sidebarAction{
			{"\uf067", "Add App", a.openAddAppDialog},
			{"\uf05c", "Remove App", a.removeSelectedApp},
		}
	}
	return nil
}

// drawSidebarHeader paints the view title honouring sidebarTitleStyle
// ("label", "label-icon" or "icon") and records clickable action buttons on
// the right edge.
func (a *App) drawSidebarHeader(c *ui.Canvas, rect Rect) {
	th := a.th
	bg := th.SidebarBg.GetBackground()
	actions := a.sidebarActions()
	a.geom.sidebarActionRects = make([]Rect, len(actions))
	right := rect.X + rect.W
	for i := len(actions) - 1; i >= 0; i-- {
		const w = 3
		if right-w < rect.X+6 {
			break
		}
		right -= w
		a.geom.sidebarActionRects[i] = Rect{X: right, Y: rect.Y, W: w, H: 1}
		c.Put(right, rect.Y, w, " "+actions[i].glyph+" ", th.SidebarMuted.Background(bg))
	}
	title := strings.ToUpper(a.sidebarTitle())
	label := title
	switch a.sidebarTitleStyle {
	case "icon":
		label = a.sidebarViewGlyph()
	case "label-icon":
		label = a.sidebarViewGlyph() + " " + title
	}
	avail := max(0, right-1-(rect.X+2))
	c.Put(rect.X+2, rect.Y, avail, ui.Fit(label, avail), th.SidebarHeader.Background(bg))
}

// cycleSidebarTitleStyle cycles label → label-icon → icon and persists it.
func (a *App) cycleSidebarTitleStyle() {
	order := []string{"label", "label-icon", "icon"}
	cur := a.sidebarTitleStyle
	if cur == "" {
		cur = "label"
	}
	next := "label"
	for i, v := range order {
		if v == cur {
			next = order[(i+1)%len(order)]
			break
		}
	}
	a.sidebarTitleStyle = next
	a.saveState()
	a.toast("Sidebar title style: "+next, toastInfo)
}

// collapseAllFolders collapses every expanded Explorer folder (and the root
// groups in multi-root workspaces).
func (a *App) collapseAllFolders() {
	if len(a.workspaceRoots()) > 1 {
		a.expanded = map[string]bool{}
	} else {
		a.expanded = map[string]bool{"": true}
	}
	a.treeFilter = ""
	a.treeFilterEditing = false
	a.treeSel, a.treeScroll = 0, 0
	a.refreshTree()
	a.saveState()
	a.toast("Explorer: collapsed folders", toastInfo)
}

// activityEntry is one icon in the activity bar.
type activityEntry struct {
	view  string // sidebar view to open; empty for standalone actions
	glyph string
	color string
	label string
	run   func()
}

// activityEntries returns the activity bar icons in draw order: the six view
// icons, followed by the two bottom actions (AI sidebar toggle and settings).
func (a *App) activityEntries() []activityEntry {
	return []activityEntry{
		{view: sidebarExplorer, glyph: "\ue5ff", color: "blue", label: "Explorer"},
		{view: sidebarSearch, glyph: "\uf002", color: "blue", label: "Search"},
		{view: sidebarChanges, glyph: glyphBranch, color: "green", label: "Source Control"},
		{view: sidebarRun, glyph: "\uf04b", color: "red", label: "Run and Debug"},
		{view: sidebarExtensions, glyph: "\uf12e", color: "mauve", label: "Extensions"},
		{view: sidebarApps, glyph: glyphApps, color: "green", label: "Apps"},
		{glyph: "✦", color: "mauve", label: "Toggle Secondary Side Bar", run: a.toggleAuxSidebar},
		{glyph: "\uf013", color: "yellow", label: "Settings", run: a.openSettingsPalette},
	}
}

// showExplorer makes the explorer view visible and focuses the sidebar.
func (a *App) showExplorer() {
	a.showSidebarView(sidebarExplorer)
}

// showSidebarView selects a sidebar view and focuses the sidebar.
func (a *App) showSidebarView(view string) {
	a.sidebarVisible = true
	a.sidebarView = view
	a.sideSel = 0
	a.sideScroll = 0
	if len(a.tabs) > 0 {
		a.focus = focusExplorer
	}
	a.whichKey = nil
	a.comp = nil
	a.hover = nil
	if view == sidebarChanges {
		a.refreshGit()
	}
	if view == sidebarSearch {
		// Prefill a single-line selection from the active buffer.
		if t := a.ActiveTab(); t != nil {
			if s, e, ok := t.Buf.SelectionRange(); ok && s.Line == e.Line {
				if txt := t.Buf.SelectedText(); txt != "" && !strings.Contains(txt, "\n") {
					a.searchView.Query = txt
				}
			}
		}
		if a.searchView.Query != "" {
			a.scheduleSidebarSearch()
		}
	}
	a.saveState()
}

// selectActivityView handles an activity bar click: clicking the active view
// toggles the sidebar, clicking another view switches to it.
func (a *App) selectActivityView(view string) {
	if a.sidebarVisible && a.sidebarView == view {
		a.sidebarVisible = false
		if a.focus == focusExplorer {
			a.focus = focusEditor
		}
		a.saveState()
		return
	}
	a.showSidebarView(view)
}

// focusSidebar focuses the sidebar, showing the last view when hidden.
func (a *App) focusSidebar() {
	a.sidebarVisible = true
	a.focus = focusExplorer
	a.comp = nil
	a.hover = nil
}

// toggleAuxSidebar shows or hides the secondary (AI) side bar.
func (a *App) toggleAuxSidebar() {
	a.auxVisible = !a.auxVisible
	if a.auxVisible {
		a.toast("Secondary side bar shown — AI assistant (plugin provided)", toastInfo)
	}
}

// drawActivityBar paints the vertical icon bar on the left of the body.
func (a *App) drawActivityBar(c *ui.Canvas, r Rect) {
	th := a.th
	a.geom.activityRect = r
	a.geom.activityRects = a.geom.activityRects[:0]
	if r.W <= 0 || r.H <= 0 {
		return
	}
	bg := th.Default.Background(th.Mantle)
	c.Fill(r.X, r.Y, r.W, r.H, bg)
	for y := r.Y; y < r.Y+r.H; y++ {
		c.Set(r.X+r.W-1, y, "│", th.TabSeparator.Background(th.Mantle))
	}
	entries := a.activityEntries()
	top := entries[:6]
	bottom := entries[6:]
	iconX := r.X + 1
	for i, e := range top {
		y := r.Y + 1 + i*2
		if y >= r.Y+r.H-(len(bottom)+1) {
			break
		}
		active := e.view == a.sidebarView && a.sidebarVisible
		rect := Rect{X: r.X, Y: y - 1, W: r.W - 1, H: 2}
		a.geom.activityRects = append(a.geom.activityRects, rect)
		if active {
			c.Set(r.X, y, glyphTabAccent, th.TabAccent.Background(th.Mantle))
		}
		st := a.iconStyle(e.color).Background(th.Mantle)
		if active {
			st = st.Bold(true)
		} else {
			st = st.Foreground(th.Muted.GetForeground())
		}
		c.Put(iconX, y, 1, e.glyph, st)
	}
	// Bottom actions are anchored to the bottom of the bar, top to bottom.
	baseY := r.Y + r.H - 1 - len(bottom)*2
	if baseY < r.Y+1+len(top)*2 {
		baseY = r.Y + r.H - len(bottom)
	}
	for i, e := range bottom {
		y := baseY + i*2
		if y < r.Y || y >= r.Y+r.H {
			continue
		}
		rect := Rect{X: r.X, Y: y, W: r.W - 1, H: 1}
		a.geom.activityRects = append(a.geom.activityRects, rect)
		active := e.view == "" && e.label == "Toggle Secondary Side Bar" && a.auxVisible
		if active {
			c.Set(r.X, y, glyphTabAccent, th.TabAccent.Background(th.Mantle))
		}
		st := a.iconStyle(e.color).Background(th.Mantle)
		c.Put(iconX, y, 1, e.glyph, st)
	}
}

// mouseActivityClick activates the activity bar entry at index i.
func (a *App) mouseActivityClick(i int) {
	entries := a.activityEntries()
	if i < 0 || i >= len(entries) {
		return
	}
	e := entries[i]
	if e.view != "" {
		a.selectActivityView(e.view)
		return
	}
	if e.run != nil {
		e.run()
	}
}

// sideCount returns the number of selectable rows in the active sidebar view.
func (a *App) sideCount() int {
	switch a.sidebarView {
	case sidebarSearch:
		return len(a.searchRows())
	case sidebarChanges:
		return len(a.changeEntries())
	case sidebarExtensions:
		return a.extensionCount()
	case sidebarApps:
		return len(a.filteredApps())
	}
	return 0
}

// clampSideSel keeps sideSel and sideScroll inside the current view.
func (a *App) clampSideSel(visible int) {
	n := a.sideCount()
	if n <= 0 {
		a.sideSel, a.sideScroll = 0, 0
		return
	}
	a.sideSel = clampInt(a.sideSel, 0, n-1)
	if visible < 1 {
		visible = 1
	}
	if a.sideSel < a.sideScroll {
		a.sideScroll = a.sideSel
	}
	if a.sideSel >= a.sideScroll+visible {
		a.sideScroll = a.sideSel - visible + 1
	}
	maxScroll := max(0, n-visible)
	a.sideScroll = clampInt(a.sideScroll, 0, maxScroll)
}

// changeEntry is one changed file shown by the Source Control view, or a
// workspace-folder header row in multi-root workspaces.
type changeEntry struct {
	Rel      string
	Code     byte
	Root     int
	Header   bool
	RootName string
}

// changeEntries lists git-changed files sorted by path. Single-root
// workspaces read the mirrored gitEntries map; multi-root workspaces emit a
// folder header row per repository with changes.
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
		if st == nil || !st.isGit {
			continue
		}
		if len(st.entries) == 0 {
			continue
		}
		var rels []string
		for rel := range st.entries {
			rels = append(rels, rel)
		}
		sort.Strings(rels)
		out = append(out, changeEntry{Root: i, Header: true, RootName: a.rootName(i)})
		for _, rel := range rels {
			out = append(out, changeEntry{Root: i, Rel: rel, Code: st.entries[rel].Code})
		}
	}
	return out
}

// extensionPlugins returns the plugin snapshots for the Extensions view.
func (a *App) extensionPlugins() []plugin.PluginInfo {
	if a.plugins == nil {
		return nil
	}
	return a.plugins.Plugins()
}

func (a *App) extensionCount() int { return len(a.extensionPlugins()) }

// activateSideRow activates row idx of the current non-explorer sidebar view.
func (a *App) activateSideRow(idx int) {
	switch a.sidebarView {
	case sidebarSearch:
		a.openGrepPalette()
	case sidebarChanges:
		list := a.changeEntries()
		if idx < 0 || idx >= len(list) {
			return
		}
		row := list[idx]
		if row.Header {
			return
		}
		roots := a.workspaceRoots()
		if row.Root < 0 || row.Root >= len(roots) {
			row.Root = 0
		}
		if len(roots) == 0 {
			return
		}
		path := filepath.Join(roots[row.Root], filepath.FromSlash(row.Rel))
		if err := a.OpenPath(path); err != nil {
			a.toast("Cannot open "+row.Rel+": "+err.Error(), toastError)
		}
	case sidebarRun:
		a.toast("Run and Debug arrives with the debugger milestone (P7)", toastInfo)
	}
}

// activateExtensionRow enables or disables plugin row idx.
func (a *App) activateExtensionRow(idx int) {
	if a.plugins == nil {
		return
	}
	list := a.plugins.Plugins()
	if idx < 0 || idx >= len(list) {
		return
	}
	p := list[idx]
	if p.Enabled {
		if err := a.plugins.Disable(p.ID); err != nil {
			a.toast("Disable "+p.Name+": "+err.Error(), toastError)
			return
		}
		a.toast("Disabled "+p.Name, toastInfo)
	} else {
		if err := a.plugins.Enable(p.ID); err != nil {
			a.toast("Enable "+p.Name+": "+err.Error(), toastError)
			return
		}
		a.toast("Enabled "+p.Name, toastInfo)
	}
}

// handleSideViewKey handles keys in the non-explorer sidebar views.
func (a *App) handleSideViewKey(ev *tcell.EventKey) {
	if a.sidebarView == sidebarSearch {
		a.handleSearchViewKey(ev)
		return
	}
	if a.sidebarView == sidebarApps {
		a.handleAppsSideKey(ev)
		return
	}
	gotoEditor := func() { a.focus = focusEditor }
	switch ev.Key() {
	case tcell.KeyEscape:
		gotoEditor()
	case tcell.KeyUp:
		a.sideSel = max(0, a.sideSel-1)
	case tcell.KeyDown:
		a.sideSel = min(max(0, a.sideCount()-1), a.sideSel+1)
	case tcell.KeyPgUp:
		a.sideSel = max(0, a.sideSel-8)
	case tcell.KeyPgDn:
		a.sideSel = min(max(0, a.sideCount()-1), a.sideSel+8)
	case tcell.KeyEnter:
		switch a.sidebarView {
		case sidebarExtensions:
			a.activateExtensionRow(a.sideSel)
		default:
			a.activateSideRow(a.sideSel)
		}
	case tcell.KeyRune:
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return
		}
		s := ev.Str()
		rs := []rune(s)
		if len(rs) == 0 {
			return
		}
		switch a.sidebarView {
		case sidebarChanges, sidebarExtensions:
			switch rs[0] {
			case 'k':
				a.sideSel = max(0, a.sideSel-1)
			case 'j':
				a.sideSel = min(max(0, a.sideCount()-1), a.sideSel+1)
			case 'r':
				if a.sidebarView == sidebarChanges {
					a.refreshGit()
					a.toast("Source control refreshed", toastInfo)
				} else {
					a.pluginListSeq++
					a.reloadPlugins()
				}
			case 'o', ' ':
				if a.sidebarView == sidebarExtensions {
					a.activateExtensionRow(a.sideSel)
				} else {
					a.activateSideRow(a.sideSel)
				}
			}
		case sidebarRun:
			if rs[0] == 'r' || rs[0] == 'o' || rs[0] == ' ' {
				a.activateSideRow(a.sideSel)
			}
		}
	}
}

// --- sidebar view drawing (non-explorer) ---

func (a *App) drawSidebarHint(c *ui.Canvas, r Rect, y int, text string) {
	if y < r.Y || y >= r.Y+r.H || r.W < 4 {
		return
	}
	c.Put(r.X+2, y, r.W-3, ui.Fit(text, r.W-3), a.th.SidebarMuted.Background(a.th.SidebarBg.GetBackground()))
}

// drawChangesPane paints the Source Control sidebar view: the branch and the
// list of changed files with git status badges.
func (a *App) drawChangesPane(c *ui.Canvas, r Rect) {
	th := a.th
	bg := th.SidebarBg.GetBackground()
	if r.H < 1 {
		return
	}
	branch := a.branch
	if branch == "" {
		branch = "(no repository)"
	}
	c.Put(r.X+2, r.Y, r.W-3, ui.Fit(glyphBranch+" "+branch, r.W-3), th.SidebarMuted.Background(bg))
	list := a.changeEntries()
	if len(list) == 0 {
		a.drawSidebarHint(c, r, r.Y+2, "No changes in the workspace.")
		a.drawSidebarHint(c, r, r.Y+4, "Edit or create files, then press r to refresh.")
		return
	}
	rowsTop := r.Y + 2
	visible := r.H - 3
	a.clampSideSel(visible)
	a.geom.sideRowRects = a.geom.sideRowRects[:0]
	for i := 0; i < visible; i++ {
		idx := a.sideScroll + i
		if idx >= len(list) {
			break
		}
		y := rowsTop + i
		row := list[idx]
		rect := Rect{X: r.X, Y: y, W: r.W, H: 1}
		a.geom.sideRowRects = append(a.geom.sideRowRects, rect)
		selected := idx == a.sideSel
		rowBg := bg
		textSt := th.SidebarText.Background(bg)
		muted := th.SidebarMuted.Background(bg)
		if selected {
			c.Fill(r.X, y, r.W, 1, th.SidebarSelected)
			rowBg = th.SidebarSelected.GetBackground()
			textSt = th.SidebarSelected.Background(rowBg)
			muted = th.SidebarSelectedMute
			if a.focus == focusExplorer {
				c.Set(r.X, y, glyphTabAccent, th.TabAccent.Background(rowBg))
			}
		}
		if row.Header {
			name := row.RootName
			if name == "" {
				name = a.rootName(row.Root)
			}
			c.Put(r.X+2, y, max(0, r.W-4), ui.Fit(name, max(0, r.W-4)), textSt.Bold(true))
			continue
		}
		ic := fileicons.ForFile(row.Rel)
		cx := r.X + 2
		cx += drawStyledGlyph(c, cx, y, ic.Glyph, a.iconStyle(ic.Color).Background(rowBg)) + 1
		code := row.Code
		if code == 0 {
			code = 'M'
		}
		c.Set(r.X+r.W-2, y, string(code), a.gitBadgeStyle(code).Background(rowBg).Bold(true))
		dir := filepath.ToSlash(filepath.Dir(row.Rel))
		name := filepath.Base(row.Rel)
		label := name
		if dir != "." && dir != "" {
			label = name + "  " + dir
		}
		c.Put(cx, y, max(0, r.X+r.W-3-cx), ui.Fit(label, max(0, r.X+r.W-3-cx)), textSt)
		_ = muted
	}
	if r.H >= 2 {
		c.PutRight(r.Y+r.H-1, r.X+r.W-2, " Enter open · r refresh ", th.SidebarMuted.Background(bg))
	}
}

// extensionStateIcon returns the status dot and color for an extension row.
func extensionStateIcon(p plugin.PluginInfo) (string, string) {
	switch {
	case p.Err != "":
		return "✕", "red"
	case p.NeedsApproval:
		return "◌", "yellow"
	case p.Enabled:
		return "●", "green"
	default:
		return "○", "blue"
	}
}

// drawExtensionsPane paints the Extensions sidebar view listing installed
// plugins and commands to manage them.
func (a *App) drawExtensionsPane(c *ui.Canvas, r Rect) {
	th := a.th
	bg := th.SidebarBg.GetBackground()
	if r.H < 1 {
		return
	}
	list := a.extensionPlugins()
	if len(list) == 0 {
		a.drawSidebarHint(c, r, r.Y+1, "No plugins installed.")
		a.drawSidebarHint(c, r, r.Y+3, "Add a folder with plugin.json to")
		a.drawSidebarHint(c, r, r.Y+4, "the plugins directory.")
		a.drawSidebarHint(c, r, r.Y+6, "Plugins: Reload Plugins  (reload)")
		return
	}
	c.Put(r.X+2, r.Y, r.W-3, ui.Fit(itoa(len(list))+" installed", r.W-3), th.SidebarMuted.Background(bg))
	rowsTop := r.Y + 1
	visible := r.H - 2
	a.clampSideSel(visible)
	a.geom.sideRowRects = a.geom.sideRowRects[:0]
	for i := 0; i < visible; i++ {
		idx := a.sideScroll + i
		if idx >= len(list) {
			break
		}
		y := rowsTop + i
		p := list[idx]
		rect := Rect{X: r.X, Y: y, W: r.W, H: 1}
		a.geom.sideRowRects = append(a.geom.sideRowRects, rect)
		selected := idx == a.sideSel
		rowBg := bg
		textSt := th.SidebarText.Background(bg)
		muted := th.SidebarMuted.Background(bg)
		if selected {
			c.Fill(r.X, y, r.W, 1, th.SidebarSelected)
			rowBg = th.SidebarSelected.GetBackground()
			textSt = th.SidebarSelected.Background(rowBg)
			muted = th.SidebarSelectedMute
			if a.focus == focusExplorer {
				c.Set(r.X, y, glyphTabAccent, th.TabAccent.Background(rowBg))
			}
		}
		dot, color := extensionStateIcon(p)
		cx := r.X + 2
		c.Set(cx, y, dot, a.iconStyle(color).Background(rowBg))
		cx += 2
		ver := "v" + p.Version
		verW := ui.Width(ver)
		c.PutRight(y, r.X+r.W-2, ver, muted)
		nameW := max(0, r.X+r.W-2-verW-1-cx)
		c.Put(cx, y, nameW, ui.Fit(p.Name, nameW), textSt)
	}
	if r.H >= 2 {
		c.PutRight(r.Y+r.H-1, r.X+r.W-2, " Enter enable/disable · r reload ", th.SidebarMuted.Background(bg))
	}
}

// drawRunPane paints the Run and Debug placeholder view.
func (a *App) drawRunPane(c *ui.Canvas, r Rect) {
	th := a.th
	bg := th.SidebarBg.GetBackground()
	if r.H < 1 {
		return
	}
	lines := []string{
		"Run and Debug",
		"",
		"No launch configurations.",
		"",
		"Debug adapters and launch.json",
		"land with the debugger milestone",
		"(P7).",
		"",
		"F5  Start Debugging (P7)",
	}
	for i, line := range lines {
		y := r.Y + 1 + i
		if y >= r.Y+r.H {
			break
		}
		st := th.SidebarText.Background(bg)
		if i == 0 {
			st = st.Bold(true)
		}
		if strings.HasPrefix(line, "F5") {
			st = th.SidebarMuted.Background(bg)
		}
		c.Put(r.X+2, y, r.W-3, ui.Fit(line, r.W-3), st)
	}
}

// drawAuxSidebar paints the secondary (AI) side bar. AI capabilities are
// provided by plugins (P9); the core only ships this fixed slot and placeholder.
func (a *App) drawAuxSidebar(c *ui.Canvas, r Rect) {
	th := a.th
	a.geom.auxRect = r
	if r.W <= 0 || r.H <= 0 {
		return
	}
	bgStyle := th.Default.Background(th.Mantle)
	bg := th.Mantle
	c.Fill(r.X, r.Y, r.W, r.H, bgStyle)
	for y := r.Y; y < r.Y+r.H; y++ {
		c.Set(r.X, y, "│", th.TabSeparator.Background(bg))
	}
	// Header.
	c.Fill(r.X+1, r.Y, r.W-1, 1, th.SidebarBg)
	c.Put(r.X+2, r.Y, r.W-3, "✦  AI ASSISTANT", th.SidebarHeader.Background(th.SidebarBg.GetBackground()))
	bodyY := r.Y + 2
	lines := []string{
		"AI chat",
		"",
		"No AI provider is configured.",
		"",
		"AI features come from plugins:",
		"  · chat participants & providers",
		"  · inline completions",
		"  · inline diff edits",
		"  · context providers and tools",
		"",
		"Open Extensions or the command",
		"palette to manage AI plugins.",
		"",
		"AI plugin platform: P9.",
	}
	for i, line := range lines {
		y := bodyY + i
		if y >= r.Y+r.H-1 {
			break
		}
		st := th.Muted.Background(bg)
		if i == 0 {
			st = th.Default.Background(bg).Bold(true)
		}
		if strings.HasPrefix(line, "AI plugin platform") {
			st = th.Muted.Background(bg).Italic(true)
		}
		c.Put(r.X+2, y, max(0, r.W-3), ui.Fit(line, max(0, r.W-3)), st)
	}
	c.PutRight(r.Y+r.H-1, r.X+r.W-2, " Ctrl+Alt+B  Toggle ", th.Muted.Background(bg))
}

// sidebarModeLabel returns the status-bar mode label for the active sidebar
// view ("EXPLORER", "SEARCH", "SOURCE CONTROL", ...).
func (a *App) sidebarModeLabel() string {
	return " " + strings.ToUpper(a.sidebarTitle()) + " "
}
