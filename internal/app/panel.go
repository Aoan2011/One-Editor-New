package app

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/plugin"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// Panel tab kinds. The numeric values are stable logical ids used by commands
// (panel.problems, panel.output, panel.terminal, panel.references); the
// on-screen order lives in panelTabDefs() and is persisted in state.json.
const (
	panelProblems = iota
	panelOutput
	panelTerminal
	panelReferences
	panelPlugin // plugin-contributed panel view (ends the built-in kinds)
)

// Persisted panel tab identifiers.
const (
	panelIDProblems   = "problems"
	panelIDOutput     = "output"
	panelIDTerminal   = "terminal"
	panelIDReferences = "references"
	panelIDPluginPfx  = "plugin:"
)

// panelTabDef is one concrete panel tab in display order.
type panelTabDef struct {
	ID       string
	Kind     int
	Title    string
	PluginID string
	ViewID   string
}

// panelTabDefs returns the panel tabs in persisted order: built-ins
// (Problems, Output, Terminal, References) followed by plugin-contributed
// panel views. Unknown persisted ids are ignored; new tabs append in default
// order.
func (a *App) panelTabDefs() []panelTabDef {
	defs := []panelTabDef{
		{ID: panelIDProblems, Kind: panelProblems, Title: "Problems"},
		{ID: panelIDOutput, Kind: panelOutput, Title: "Output"},
		{ID: panelIDTerminal, Kind: panelTerminal, Title: "Terminal"},
		{ID: panelIDReferences, Kind: panelReferences, Title: "References"},
	}
	if a.plugins != nil {
		for _, v := range a.plugins.Registry().Views() {
			if v.Location != "panel" {
				continue
			}
			title := v.Title
			if title == "" {
				title = v.ID
			}
			defs = append(defs, panelTabDef{
				ID:       panelIDPluginPfx + v.ID,
				Kind:     panelPlugin,
				Title:    title,
				PluginID: v.PluginID,
				ViewID:   v.ID,
			})
		}
	}
	if len(a.panelOrder) == 0 {
		return defs
	}
	byID := make(map[string]panelTabDef, len(defs))
	for _, d := range defs {
		byID[d.ID] = d
	}
	seen := make(map[string]bool, len(defs))
	out := make([]panelTabDef, 0, len(defs))
	for _, id := range a.panelOrder {
		if d, ok := byID[id]; ok && !seen[id] {
			out = append(out, d)
			seen[id] = true
		}
	}
	for _, d := range defs {
		if !seen[d.ID] {
			out = append(out, d)
		}
	}
	return out
}

// panelTabIndex returns the clamped active tab index and its definition.
func (a *App) panelTabIndex() (int, panelTabDef) {
	defs := a.panelTabDefs()
	if len(defs) == 0 {
		return 0, panelTabDef{ID: panelIDProblems, Kind: panelProblems, Title: "Problems"}
	}
	idx := clampInt(a.panelTab, 0, len(defs)-1)
	return idx, defs[idx]
}

// panelTabKind returns the kind of the active panel tab.
func (a *App) panelTabKind() int {
	_, d := a.panelTabIndex()
	return d.Kind
}

// panelTabID returns the persisted id of the active panel tab.
func (a *App) panelTabID() string {
	_, d := a.panelTabIndex()
	return d.ID
}

// panelTabTitle renders the visible label of a tab, including counts.
func (a *App) panelTabTitle(d panelTabDef, problems int) string {
	switch d.Kind {
	case panelProblems:
		return "Problems (" + itoa(problems) + ")"
	case panelOutput:
		return "Output"
	case panelTerminal:
		return "Terminal"
	case panelReferences:
		if n := len(a.references); n > 0 {
			return "References (" + itoa(n) + ")"
		}
		return "References"
	default:
		return d.Title
	}
}

// panelIndexForKind returns the display index of the first tab of kind, or -1.
func (a *App) panelIndexForKind(kind int) int {
	for i, d := range a.panelTabDefs() {
		if d.Kind == kind {
			return i
		}
	}
	return -1
}

// panelIndexForID returns the display index of a persisted tab id, or -1.
func (a *App) panelIndexForID(id string) int {
	for i, d := range a.panelTabDefs() {
		if d.ID == id {
			return i
		}
	}
	return -1
}

// problemEntry is one diagnostic aggregated across open tabs.
type problemEntry struct {
	Tab     *Tab
	Path    string
	AbsPath string
	Diag    Diagnostic
	Order   int
	LineNo  int
}

// referenceEntry is one Find All References result shown in the References
// panel.
type referenceEntry struct {
	Path    string
	Line    int // 0-based
	Col     int // 0-based rune column
	Preview string
}

// problemEntries collects diagnostics from every open tab, ordered by file
// path then line and column. The active tab's diagnostics come first on ties.
func (a *App) problemEntries() []problemEntry {
	var out []problemEntry
	active := a.ActiveTab()
	seen := map[*Tab]bool{}
	openPaths := map[string]bool{}
	collect := func(t *Tab) {
		if t == nil || seen[t] || t.Buf == nil {
			return
		}
		seen[t] = true
		clean := ""
		if t.Buf.Doc.Path != "" {
			clean = filepath.Clean(t.Buf.Doc.Path)
			openPaths[clean] = true
		}
		rel := a.tabRel(t)
		if rel == "" {
			rel = tabName(t)
		}
		for _, d := range t.Diags {
			order := 1
			if t == active {
				order = 0
			}
			out = append(out, problemEntry{Tab: t, Path: rel, AbsPath: clean, Diag: d, Order: order, LineNo: d.Line})
		}
	}
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			collect(t)
		}
	}
	for _, t := range a.tabs {
		collect(t)
	}
	// Workspace diagnostics can report unopened files; include those in the
	// Problems panel until the file is closed/cleared.
	var orphanPaths []string
	for clean, byServer := range a.lspDiags {
		if openPaths[clean] || len(byServer) == 0 {
			continue
		}
		orphanPaths = append(orphanPaths, clean)
	}
	sort.Strings(orphanPaths)
	for _, clean := range orphanPaths {
		lang, _ := a.resolveLanguage(clean, "")
		merged := a.mergeDiagnosticsForPath(lang, a.lspDiags[clean])
		rel := a.shortRefPath(clean)
		if rel == "" {
			rel = filepath.Base(clean)
		}
		for _, d := range merged {
			out = append(out, problemEntry{Path: rel, AbsPath: clean, Diag: d, Order: 1, LineNo: d.Line})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Order != out[j].Order {
			return out[i].Order < out[j].Order
		}
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		if out[i].Diag.Line != out[j].Diag.Line {
			return out[i].Diag.Line < out[j].Diag.Line
		}
		return out[i].Diag.Col < out[j].Diag.Col
	})
	return out
}

// panelVisibleRows returns how many data rows fit in the panel body for the
// active tab. Output reserves one row for its channel header.
func (a *App) panelVisibleRows() int {
	if a.geom.panelRect.H <= 0 {
		return 1
	}
	rows := a.geom.panelRect.H - 1
	if a.panelTabKind() == panelOutput {
		rows--
	}
	return max(1, rows)
}

// clampPanel keeps the panel selection/scroll within the active tab's data.
func (a *App) clampPanel(visible int) {
	if visible < 1 {
		visible = 1
	}
	switch a.panelTabKind() {
	case panelProblems:
		n := len(a.problemEntries())
		if n <= 0 {
			a.panelSel, a.panelScroll = 0, 0
			return
		}
		a.panelSel = clampInt(a.panelSel, 0, n-1)
		if a.panelSel < a.panelScroll {
			a.panelScroll = a.panelSel
		}
		if a.panelSel >= a.panelScroll+visible {
			a.panelScroll = a.panelSel - visible + 1
		}
		a.panelScroll = clampInt(a.panelScroll, 0, max(0, n-visible))
	case panelReferences:
		n := len(a.references)
		if n <= 0 {
			a.panelSel, a.panelScroll = 0, 0
			return
		}
		a.panelSel = clampInt(a.panelSel, 0, n-1)
		if a.panelSel < a.panelScroll {
			a.panelScroll = a.panelSel
		}
		if a.panelSel >= a.panelScroll+visible {
			a.panelScroll = a.panelSel - visible + 1
		}
		a.panelScroll = clampInt(a.panelScroll, 0, max(0, n-visible))
	case panelOutput:
		total := a.geom.panelOutputRows
		if total == 0 {
			total = len(a.outputLinesFor(a.panelChannelName()))
		}
		maxScroll := max(0, total-visible)
		if a.panelFollow {
			a.panelScroll = maxScroll
		} else {
			a.panelScroll = clampInt(a.panelScroll, 0, maxScroll)
		}
	}
}

// outputChannelNames returns the sorted output channels available to the
// Output panel. When nothing has been logged yet the list is empty.
func (a *App) outputChannelNames() []string {
	store := a.outputStore()
	if store == nil {
		return nil
	}
	return store.Channels()
}

// panelChannelName returns the currently selected output channel, or "".
func (a *App) panelChannelName() string {
	names := a.outputChannelNames()
	if len(names) == 0 {
		return ""
	}
	a.panelChannel = clampInt(a.panelChannel, 0, len(names)-1)
	return names[a.panelChannel]
}

// outputLinesFor returns the output lines of one channel.
func (a *App) outputLinesFor(channel string) []plugin.OutputLine {
	store := a.outputStore()
	if store == nil || channel == "" {
		return nil
	}
	return store.Channel(channel)
}

// outputRow is one visual row of the Output panel; long channel lines wrap
// into continuation rows.
type outputRow struct {
	ln   plugin.OutputLine
	text string
	cont bool
}

// outputRowsFor expands channel lines into wrapped visual rows for textW
// columns.
func (a *App) outputRowsFor(channel string, textW int) []outputRow {
	lines := a.outputLinesFor(channel)
	if len(lines) == 0 {
		return nil
	}
	if textW < 4 {
		textW = 4
	}
	out := make([]outputRow, 0, len(lines))
	for _, ln := range lines {
		text := strings.ReplaceAll(ln.Text, "\t", "    ")
		text = strings.ReplaceAll(text, "\r", "")
		runes := []rune(text)
		if len(runes) == 0 {
			out = append(out, outputRow{ln: ln})
			continue
		}
		segs := ui.WrapLine(text, textW, 4, "word")
		if len(segs) == 0 {
			out = append(out, outputRow{ln: ln, text: text})
			continue
		}
		for i, seg := range segs {
			s := clampInt(seg.Start, 0, len(runes))
			e := clampInt(seg.End, s, len(runes))
			out = append(out, outputRow{ln: ln, text: string(runes[s:e]), cont: i > 0})
		}
	}
	return out
}

// cyclePanelChannel switches the Output channel by delta.
func (a *App) cyclePanelChannel(delta int) {
	names := a.outputChannelNames()
	if len(names) == 0 {
		return
	}
	a.panelChannel = (clampInt(a.panelChannel, 0, len(names)-1) + delta + len(names)) % len(names)
	a.panelScroll = 0
	a.panelFollow = true
}

// selectPanelTab switches the visible panel tab by display index and resets
// its selection/scroll state.
func (a *App) selectPanelTab(tab int) {
	defs := a.panelTabDefs()
	if len(defs) == 0 {
		return
	}
	tab = clampInt(tab, 0, len(defs)-1)
	if a.panelTab != tab {
		a.panelTab = tab
		a.panelSel = 0
		a.panelScroll = 0
	}
	a.cancelTermForward()
	def := defs[tab]
	switch def.Kind {
	case panelOutput:
		a.panelFollow = true
	case panelPlugin:
		if a.plugins != nil && def.ViewID != "" {
			a.plugins.Trigger("onView:" + def.ViewID)
		}
	}
}

// showPanelTab shows the panel on a logical tab kind without stealing focus.
func (a *App) showPanelTab(tab int) {
	idx := a.panelIndexForKind(tab)
	if idx < 0 {
		return
	}
	a.panelVisible = true
	a.selectPanelTab(idx)
}

// activateProblem opens the file/position of a Problems entry and focuses the
// editor.
func (a *App) activateProblem(e problemEntry) {
	t := e.Tab
	if t == nil {
		if e.AbsPath == "" {
			return
		}
		if err := a.OpenPath(e.AbsPath); err != nil {
			a.toast("Cannot open "+e.Path+": "+err.Error(), toastError)
			return
		}
		t = a.ActiveTab()
	}
	if t == nil {
		return
	}
	found := false
	for gi, g := range a.groups {
		for ti, cand := range g.Tabs {
			if cand == t {
				if gi != a.activeGroup {
					a.switchGroup(gi)
				}
				a.groups[a.activeGroup].Active = ti
				a.syncGroup()
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		if t.Buf.Doc.Path == "" {
			a.toast("Diagnostic tab is no longer open", toastInfo)
			return
		}
		if err := a.OpenPath(t.Buf.Doc.Path); err != nil {
			a.toast("Cannot open "+t.Buf.Doc.Path+": "+err.Error(), toastError)
			return
		}
		t = a.ActiveTab()
		if t == nil {
			return
		}
	}
	line, col := t.Buf.Doc.ClampPos(e.Diag.Line, e.Diag.Col)
	t.Buf.UnfoldLine(line)
	t.Buf.MoveTo(line, col, false)
	t.freeScroll = false
	a.focus = focusEditor
	a.comp = nil
	a.hover = nil
}

// activateReference opens a References entry and moves the caret there.
func (a *App) activateReference(e referenceEntry) {
	if e.Path == "" {
		return
	}
	if err := a.OpenPath(e.Path); err != nil {
		a.toast("Cannot open "+e.Path+": "+err.Error(), toastError)
		return
	}
	if t := a.ActiveTab(); t != nil && t.Buf != nil {
		line, col := t.Buf.Doc.ClampPos(max(0, e.Line), max(0, e.Col))
		t.Buf.UnfoldLine(line)
		t.Buf.MoveTo(line, col, false)
	}
	a.focus = focusEditor
	a.comp = nil
	a.hover = nil
}

// handlePanelKey handles keys while the panel has focus. When the Terminal
// tab has an active session, keys are forwarded to it (global keymap shortcuts
// were already resolved by handleKey).
func (a *App) handlePanelKey(ev *tcell.EventKey) {
	if a.panelTabKind() == panelTerminal && a.activeTerm() != nil {
		a.handleTerminalKey(ev)
		return
	}
	visible := a.panelVisibleRows()
	switch ev.Key() {
	case tcell.KeyEscape:
		a.focus = focusEditor
	case tcell.KeyTab, tcell.KeyBacktab:
		delta := 1
		if ev.Key() == tcell.KeyBacktab || ev.Modifiers()&tcell.ModShift != 0 {
			delta = -1
		}
		n := len(a.panelTabDefs())
		a.selectPanelTab((a.panelTab + delta + n) % n)
	case tcell.KeyUp:
		a.movePanelSelection(-1, visible)
	case tcell.KeyDown:
		a.movePanelSelection(1, visible)
	case tcell.KeyPgUp:
		a.movePanelSelection(-max(1, visible-1), visible)
	case tcell.KeyPgDn:
		a.movePanelSelection(max(1, visible-1), visible)
	case tcell.KeyLeft:
		if a.panelTabKind() == panelOutput {
			a.cyclePanelChannel(-1)
		}
	case tcell.KeyRight:
		if a.panelTabKind() == panelOutput {
			a.cyclePanelChannel(1)
		}
	case tcell.KeyEnter:
		switch a.panelTabKind() {
		case panelProblems:
			list := a.problemEntries()
			if a.panelSel >= 0 && a.panelSel < len(list) {
				a.activateProblem(list[a.panelSel])
			}
		case panelReferences:
			if a.panelSel >= 0 && a.panelSel < len(a.references) {
				a.activateReference(a.references[a.panelSel])
			}
		case panelTerminal:
			a.newTerminalTab(true)
		}
	case tcell.KeyRune:
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return
		}
		switch ev.Str() {
		case "k":
			a.movePanelSelection(-1, visible)
		case "j":
			a.movePanelSelection(1, visible)
		case "p":
			a.showPanelTab(panelProblems)
		case "o":
			a.showPanelTab(panelOutput)
		case "t":
			a.showPanelTab(panelTerminal)
		case "r":
			a.showPanelTab(panelReferences)
		case "[":
			if a.panelTabKind() == panelOutput {
				a.cyclePanelChannel(-1)
			}
		case "]":
			if a.panelTabKind() == panelOutput {
				a.cyclePanelChannel(1)
			}
		case "c":
			if a.panelTabKind() == panelOutput {
				a.clearActiveOutputChannel()
			}
		case "f":
			if a.panelTabKind() == panelOutput {
				a.panelFollow = !a.panelFollow
				if a.panelFollow {
					a.panelScroll = 0
				}
				a.toast("Output follow: "+onOffLabel(a.panelFollow), toastInfo)
			}
		}
	}
}

func onOffLabel(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// movePanelSelection moves the Problems/References selection, or scrolls the
// Output viewport, by delta rows.
func (a *App) movePanelSelection(delta, visible int) {
	switch a.panelTabKind() {
	case panelProblems:
		n := len(a.problemEntries())
		if n == 0 {
			return
		}
		a.panelSel = clampInt(a.panelSel+delta, 0, n-1)
		a.clampPanel(visible)
	case panelReferences:
		n := len(a.references)
		if n == 0 {
			return
		}
		a.panelSel = clampInt(a.panelSel+delta, 0, n-1)
		a.clampPanel(visible)
	case panelOutput:
		total := a.geom.panelOutputRows
		if total == 0 {
			total = len(a.outputLinesFor(a.panelChannelName()))
		}
		maxScroll := max(0, total-visible)
		next := clampInt(a.panelScroll+delta, 0, maxScroll)
		a.panelScroll = next
		a.panelFollow = next >= maxScroll
	}
}

// handlePanelMouse handles clicks and wheel events inside the panel.
func (a *App) handlePanelMouse(mx, my int, btn tcell.ButtonMask, mods tcell.ModMask) {
	if !a.panelVisible || !a.geom.panelRect.Contains(mx, my) {
		return
	}
	r := a.geom.panelRect
	if btn&tcell.WheelUp != 0 || btn&tcell.WheelDown != 0 {
		if a.panelTabKind() == panelTerminal {
			if a.activeTerm() != nil {
				a.focus = focusPanel
				delta := -3
				if btn&tcell.WheelDown != 0 {
					delta = 3
				}
				a.terminalScrollBy(delta)
			}
			return
		}
		delta := -1
		if btn&tcell.WheelDown != 0 {
			delta = 1
		}
		a.focus = focusPanel
		a.movePanelSelection(delta, a.panelVisibleRows())
		return
	}
	if btn&tcell.Button1 == 0 {
		return
	}
	// Panel tab strip (row r.Y).
	for i, tr := range a.geom.panelTabRects {
		if tr.Contains(mx, my) {
			a.focus = focusPanel
			a.selectPanelTab(i)
			return
		}
	}
	if my <= r.Y {
		return
	}
	a.focus = focusPanel
	kind := a.panelTabKind()
	if kind == panelTerminal {
		// Vertical terminal tab bar.
		for i, tr := range a.geom.termTabRects {
			if tr.Contains(mx, my) {
				if i != a.termActive {
					a.termActive = i
					a.termClearSelection()
				}
				return
			}
		}
		// Scrollbar track click jumps to that scroll position and starts a
		// drag that keeps following the pointer.
		if a.geom.termScrollRect.W > 0 && a.geom.termScrollRect.Contains(mx, my) {
			a.termScrollDrag = true
			a.scrollTerminalToBar(my)
			return
		}
		// Text area: focus and start a local selection. SGR mouse reporting
		// was already handled by handleTerminalMouse before panel dispatch.
		a.startTermSelection(mx, my)
		return
	}
	if kind == panelProblems || kind == panelReferences {
		for i, row := range a.geom.panelRowRects {
			if !row.Contains(mx, my) {
				continue
			}
			idx := a.panelScroll + i
			count := len(a.references)
			if kind == panelProblems {
				list := a.problemEntries()
				count = len(list)
				if i < len(a.geom.panelProblemItems) {
					idx = a.geom.panelProblemItems[i]
				}
			}
			if idx >= count {
				return
			}
			dbl := idx == a.panelSel && a.now().Sub(a.lastClick) < 450*time.Millisecond &&
				mx == a.lastClickX && my == a.lastClickY
			a.lastClick, a.lastClickX, a.lastClickY = a.now(), mx, my
			a.panelSel = idx
			if dbl {
				if kind == panelProblems {
					a.activateProblem(a.problemEntries()[idx])
				} else {
					a.activateReference(a.references[idx])
				}
			}
			return
		}
	}
}

// drawBottomPanel paints the docked panel (bottom or right): tab strip and
// the active tab's body (Problems, Output, References, Terminal or a plugin
// panel view).
func (a *App) drawBottomPanel(c *ui.Canvas, r Rect) {
	th := a.th
	a.geom.panelRect = r
	a.geom.panelTabRects = a.geom.panelTabRects[:0]
	a.geom.panelRowRects = a.geom.panelRowRects[:0]
	a.geom.panelProblemItems = a.geom.panelProblemItems[:0]
	a.geom.panelOutputRows = 0
	if r.W <= 0 || r.H <= 0 {
		return
	}
	bg := th.Mantle
	bgStyle := th.Default.Background(bg)
	c.Fill(r.X, r.Y, r.W, r.H, bgStyle)
	for dx := 0; dx < r.W; dx++ {
		c.Set(r.X+dx, r.Y, "─", th.TabSeparator.Background(bg))
	}
	problems := a.problemEntries()
	defs := a.panelTabDefs()
	curIdx, curDef := a.panelTabIndex()
	narrow := r.W < 60
	x := r.X + 2
	if narrow {
		x = r.X + 1
	}
	limit := r.X + r.W - 1
	if !narrow {
		limit = r.X + r.W - 12
	}
	for i, def := range defs {
		title := a.panelTabTitle(def, len(problems))
		if narrow && def.Kind == panelProblems {
			title = "Problems"
		}
		label := " " + title + " "
		w := ui.Width(label)
		if x+w > limit {
			break
		}
		st := th.SidebarMuted.Background(bg)
		if i == curIdx {
			st = th.TabActive
			if a.focus == focusPanel {
				st = st.Bold(true)
			}
		}
		c.Put(x, r.Y, w, label, st)
		a.geom.panelTabRects = append(a.geom.panelTabRects, Rect{X: x, Y: r.Y, W: w, H: 1})
		x += w + 1
	}
	if !narrow {
		c.PutRight(r.Y, r.X+r.W-2, " Ctrl+K B ", th.SidebarMuted.Background(bg))
	}
	if r.H < 2 {
		return
	}
	body := Rect{X: r.X, Y: r.Y + 1, W: r.W, H: r.H - 1}
	switch curDef.Kind {
	case panelProblems:
		a.drawProblemsPanel(c, body, problems)
	case panelOutput:
		a.drawOutputPanel(c, body)
	case panelReferences:
		a.drawReferencesPanel(c, body)
	case panelPlugin:
		a.drawPluginPanel(c, body, curDef)
	default:
		a.drawTerminalPanel(c, body)
	}
}

// problemWindowStart returns the first diagnostic index whose grouped display
// rows keep selected visible in height rows, starting from start.
func problemWindowStart(list []problemEntry, start, selected, height int) int {
	if height < 1 {
		height = 1
	}
	if start < 0 {
		start = 0
	}
	if selected < 0 || len(list) == 0 {
		return start
	}
	if selected < start {
		start = selected
	}
	if start > len(list)-1 {
		start = len(list) - 1
	}
	for {
		y := 0
		prev := ""
		drawn := false
		for idx := start; idx < len(list) && y < height; idx++ {
			key := problemGroupKey(list[idx])
			if key != prev {
				if y >= height {
					break
				}
				y++
				prev = key
			}
			if y >= height {
				break
			}
			if idx == selected {
				drawn = true
			}
			y++
		}
		if drawn || start == 0 {
			return start
		}
		start--
	}
}

func (a *App) drawProblemsPanel(c *ui.Canvas, r Rect, list []problemEntry) {
	th := a.th
	bg := th.Mantle
	if len(list) == 0 {
		c.Put(r.X+2, r.Y, r.W-4, "No problems detected.", th.SidebarMuted.Background(bg))
		return
	}
	start := problemWindowStart(list, a.panelScroll, a.panelSel, r.H)
	a.panelScroll = start
	y := r.Y
	prevKey := ""
	for idx := start; idx < len(list) && y < r.Y+r.H; idx++ {
		pe := list[idx]
		key := problemGroupKey(pe)
		if key != prevKey {
			errs, warns, infos, hints := problemGroupCounts(list, key)
			var parts []string
			if errs > 0 {
				parts = append(parts, itoa(errs)+" error"+pluralS(errs))
			}
			if warns > 0 {
				parts = append(parts, itoa(warns)+" warning"+pluralS(warns))
			}
			if infos > 0 {
				parts = append(parts, itoa(infos)+" info")
			}
			if hints > 0 {
				parts = append(parts, itoa(hints)+" hint")
			}
			header := "▾ " + pe.Path
			if len(parts) > 0 {
				header += "  (" + strings.Join(parts, ", ") + ")"
			}
			c.Put(r.X+2, y, r.W-4, ui.Fit(header, r.W-4), th.SidebarText.Bold(true).Background(bg))
			y++
			prevKey = key
			if y >= r.Y+r.H {
				break
			}
		}
		row := Rect{X: r.X, Y: y, W: r.W, H: 1}
		a.geom.panelRowRects = append(a.geom.panelRowRects, row)
		a.geom.panelProblemItems = append(a.geom.panelProblemItems, idx)
		selected := idx == a.panelSel
		rowStyle := th.SidebarText.Background(bg)
		muted := th.SidebarMuted.Background(bg)
		if selected {
			c.Fill(r.X, y, r.W, 1, th.SidebarSelected)
			rowBg := th.SidebarSelected.GetBackground()
			rowStyle = th.SidebarSelected.Background(rowBg)
			muted = th.SidebarSelectedMute
			if a.focus == focusPanel {
				c.Set(r.X, y, glyphTabAccent, th.TabAccent.Background(rowBg))
			}
		}
		sign, st := diagSign(pe.Diag.Severity, th)
		rowBg := rowStyle.GetBackground()
		cx := r.X + 4
		c.Set(cx, y, sign, st.Background(rowBg))
		cx += 2
		loc := pe.Path + ":" + itoa(pe.Diag.Line+1) + ":" + itoa(pe.Diag.Col+1)
		msg := strings.TrimSpace(pe.Diag.Message)
		line := loc + "  " + msg
		if pe.Tab == nil {
			// Workspace diagnostics for unopened files are tagged so the list
			// can be distinguished from open editors.
			line += "  (workspace)"
		}
		c.Put(cx, y, r.X+r.W-cx-1, ui.Fit(line, r.X+r.W-cx-1), rowStyle)
		_ = muted
		y++
	}
}

func pluralS(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// drawReferencesPanel paints the References tab: one row per result with
// location and source preview.
func (a *App) drawReferencesPanel(c *ui.Canvas, r Rect) {
	th := a.th
	bg := th.Mantle
	if len(a.references) == 0 {
		c.Put(r.X+2, r.Y, r.W-4, ui.Fit("No references yet — run Find All References (Ctrl+Shift+R).", r.W-4), th.SidebarMuted.Background(bg))
		return
	}
	visible := r.H
	a.clampPanel(visible)
	for i := 0; i < visible; i++ {
		idx := a.panelScroll + i
		if idx >= len(a.references) {
			break
		}
		y := r.Y + i
		a.geom.panelRowRects = append(a.geom.panelRowRects, Rect{X: r.X, Y: y, W: r.W, H: 1})
		ref := a.references[idx]
		selected := idx == a.panelSel
		rowStyle := th.SidebarText.Background(bg)
		muted := th.SidebarMuted.Background(bg)
		if selected {
			c.Fill(r.X, y, r.W, 1, th.SidebarSelected)
			rowBg := th.SidebarSelected.GetBackground()
			rowStyle = th.SidebarSelected.Background(rowBg)
			muted = th.SidebarSelectedMute
			if a.focus == focusPanel {
				c.Set(r.X, y, glyphTabAccent, th.TabAccent.Background(rowBg))
			}
		}
		loc := a.shortRefPath(ref.Path)
		if ref.Line >= 0 {
			loc += ":" + itoa(ref.Line+1)
			if ref.Col >= 0 {
				loc += ":" + itoa(ref.Col+1)
			}
		}
		cx := r.X + 2
		c.Set(cx, y, "\uf05a", th.DiagInfo.Background(rowStyle.GetBackground()))
		cx += 2
		text := loc
		if ref.Preview != "" {
			text += "  " + ref.Preview
		}
		c.Put(cx, y, r.X+r.W-cx-1, ui.Fit(text, r.X+r.W-cx-1), rowStyle)
		_ = muted
	}
}

// shortRefPath shows the workspace-relative path when possible, otherwise the
// base name.
func (a *App) shortRefPath(path string) string {
	if idx, rel, ok := a.rootForPath(path); ok && rel != "" && rel != "." {
		if len(a.workspaceRoots()) > 1 && idx >= 0 {
			return a.rootName(idx) + "/" + rel
		}
		return rel
	}
	if i := strings.LastIndexAny(path, "/\\"); i >= 0 && i+1 < len(path) {
		return path[i+1:]
	}
	return path
}

// drawOutputPanel paints the Output tab: channel header, wrapped log rows and
// auto-follow of the newest output.
func (a *App) drawOutputPanel(c *ui.Canvas, r Rect) {
	th := a.th
	bg := th.Mantle
	names := a.outputChannelNames()
	if len(names) == 0 || a.panelChannelName() == "" {
		c.Put(r.X+2, r.Y, r.W-4, ui.Fit("No output yet — plugin and language-server output appears here.", r.W-4), th.SidebarMuted.Background(bg))
		a.geom.panelOutputRows = 0
		return
	}
	channel := a.panelChannelName()
	// Row 0: channel label and switch hint.
	c.Fill(r.X, r.Y, r.W, 1, th.SidebarBg)
	header := " " + channel + " "
	c.Put(r.X+2, r.Y, ui.Width(header), header, th.SidebarSelectedMute.Background(th.SidebarBg.GetBackground()))
	hint := " [ / ] channel · c clear "
	if r.W >= ui.Width(header)+ui.Width(hint)+6 {
		if a.panelFollow {
			hint = " [ / ] channel · c clear · following "
		}
		c.PutRight(r.Y, r.X+r.W-2, hint, th.SidebarMuted.Background(th.SidebarBg.GetBackground()))
	}
	if r.H < 2 {
		return
	}
	body := Rect{X: r.X, Y: r.Y + 1, W: r.W, H: r.H - 1}
	textX := body.X + 4
	textW := max(4, body.X+body.W-1-textX)
	rows := a.outputRowsFor(channel, textW)
	a.geom.panelOutputRows = len(rows)
	if len(rows) == 0 {
		c.Put(body.X+2, body.Y, body.W-4, "(channel is empty)", th.SidebarMuted.Background(bg))
		return
	}
	visible := body.H
	a.clampPanel(visible)
	for i := 0; i < visible; i++ {
		idx := a.panelScroll + i
		if idx >= len(rows) {
			break
		}
		y := body.Y + i
		row := rows[idx]
		if !row.cont {
			glyph, color := outputLevelIcon(row.ln.Level)
			c.Set(body.X+2, y, glyph, a.iconStyle(color).Background(bg))
		} else {
			c.Set(body.X+2, y, " ", th.SidebarText.Background(bg))
		}
		st := th.SidebarText.Background(bg)
		startX := textX
		if row.cont {
			// Continuation rows get a subtle guide after the icon column.
			c.Set(body.X+3, y, "↪", th.SidebarMuted.Background(bg))
		}
		c.Put(startX, y, textW, ui.Fit(row.text, textW), st)
	}
}

// drawPluginPanel paints a plugin-contributed panel view (registered through
// contributes.views with location "panel").
func (a *App) drawPluginPanel(c *ui.Canvas, r Rect, def panelTabDef) {
	th := a.th
	bg := th.Mantle
	if r.H < 1 {
		return
	}
	title := def.Title
	if title == "" {
		title = def.ViewID
	}
	c.Put(r.X+2, r.Y, max(0, r.W-4), ui.Fit(title, max(0, r.W-4)), th.SidebarHeader.Background(bg))
	if r.H < 3 {
		return
	}
	owner := def.PluginID
	if owner == "" {
		owner = "unknown plugin"
	}
	c.Put(r.X+2, r.Y+1, max(0, r.W-4), ui.Fit("Plugin panel provided by "+owner+".", max(0, r.W-4)), th.SidebarMuted.Background(bg))
	if r.H >= 4 {
		c.Put(r.X+2, r.Y+2, max(0, r.W-4), ui.Fit("View id: "+def.ViewID+" — interact through the plugin's commands.", max(0, r.W-4)), th.SidebarMuted.Background(bg))
	}
}
