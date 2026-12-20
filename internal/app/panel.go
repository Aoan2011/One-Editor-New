package app

import (
	"sort"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/plugin"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// Panel tabs.
const (
	panelProblems = iota
	panelOutput
	panelTerminal
)

var panelTabTitles = []string{"Problems", "Output", "Terminal"}

// problemEntry is one diagnostic aggregated across open tabs.
type problemEntry struct {
	Tab    *Tab
	Path   string
	Diag   Diagnostic
	Order  int
	LineNo int
}

// problemEntries collects diagnostics from every open tab, ordered by file
// path then line and column. The active tab's diagnostics come first on ties.
func (a *App) problemEntries() []problemEntry {
	var out []problemEntry
	active := a.ActiveTab()
	seen := map[*Tab]bool{}
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			if seen[t] {
				continue
			}
			seen[t] = true
			rel := a.tabRel(t)
			if rel == "" {
				rel = tabName(t)
			}
			for _, d := range t.Diags {
				order := 1
				if t == active {
					order = 0
				}
				out = append(out, problemEntry{Tab: t, Path: rel, Diag: d, Order: order, LineNo: d.Line})
			}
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

// clampPanel keeps the panel selection/scroll within the active tab's data.
func (a *App) clampPanel(visible int) {
	if visible < 1 {
		visible = 1
	}
	switch a.panelTab {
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
	case panelOutput:
		n := len(a.outputLinesFor(a.panelChannelName()))
		maxScroll := max(0, n-visible)
		a.panelScroll = clampInt(a.panelScroll, 0, maxScroll)
	}
}

// outputChannelNames returns the sorted output channels available to the
// Output panel. When plugins have not logged anything yet the list is empty.
func (a *App) outputChannelNames() []string {
	if a.plugins == nil {
		return nil
	}
	return a.plugins.Output().Channels()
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
	if a.plugins == nil || channel == "" {
		return nil
	}
	return a.plugins.Output().Channel(channel)
}

// cyclePanelChannel switches the Output channel by delta.
func (a *App) cyclePanelChannel(delta int) {
	names := a.outputChannelNames()
	if len(names) == 0 {
		return
	}
	a.panelChannel = (clampInt(a.panelChannel, 0, len(names)-1) + delta + len(names)) % len(names)
	a.panelScroll = 0
}

// selectPanelTab switches the visible panel tab and resets its selection.
func (a *App) selectPanelTab(tab int) {
	if tab < 0 || tab > panelTerminal {
		return
	}
	if a.panelTab != tab {
		a.panelTab = tab
		a.panelSel = 0
		a.panelScroll = 0
	}
}

// showPanelTab shows the bottom panel on a given tab without stealing focus.
func (a *App) showPanelTab(tab int) {
	a.panelVisible = true
	a.selectPanelTab(tab)
}

// activateProblem opens the file/position of a Problems entry and focuses the
// editor.
func (a *App) activateProblem(e problemEntry) {
	t := e.Tab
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

// handlePanelKey handles keys while the bottom panel has focus. When the
// Terminal tab has an active session, keys are forwarded to it (global
// keymap shortcuts were already resolved by handleKey).
func (a *App) handlePanelKey(ev *tcell.EventKey) {
	if a.panelTab == panelTerminal && a.activeTerm() != nil {
		a.handleTerminalKey(ev)
		return
	}
	visible := max(1, a.geom.panelRect.H-1)
	switch ev.Key() {
	case tcell.KeyEscape:
		a.focus = focusEditor
	case tcell.KeyTab, tcell.KeyBacktab:
		delta := 1
		if ev.Key() == tcell.KeyBacktab || ev.Modifiers()&tcell.ModShift != 0 {
			delta = -1
		}
		a.selectPanelTab((a.panelTab + delta + len(panelTabTitles)) % len(panelTabTitles))
	case tcell.KeyUp:
		a.movePanelSelection(-1, visible)
	case tcell.KeyDown:
		a.movePanelSelection(1, visible)
	case tcell.KeyPgUp:
		a.movePanelSelection(-max(1, visible-1), visible)
	case tcell.KeyPgDn:
		a.movePanelSelection(max(1, visible-1), visible)
	case tcell.KeyLeft:
		if a.panelTab == panelOutput {
			a.cyclePanelChannel(-1)
		}
	case tcell.KeyRight:
		if a.panelTab == panelOutput {
			a.cyclePanelChannel(1)
		}
	case tcell.KeyEnter:
		switch a.panelTab {
		case panelProblems:
			list := a.problemEntries()
			if a.panelSel >= 0 && a.panelSel < len(list) {
				a.activateProblem(list[a.panelSel])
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
			a.selectPanelTab(panelProblems)
		case "o":
			a.selectPanelTab(panelOutput)
		case "t":
			a.selectPanelTab(panelTerminal)
		case "[":
			if a.panelTab == panelOutput {
				a.cyclePanelChannel(-1)
			}
		case "]":
			if a.panelTab == panelOutput {
				a.cyclePanelChannel(1)
			}
		case "c":
			if a.panelTab == panelOutput && a.plugins != nil {
				if ch := a.panelChannelName(); ch != "" {
					a.plugins.Output().ClearChannel(ch)
					a.panelScroll = 0
					a.toast("Cleared output channel "+ch, toastInfo)
				}
			}
		}
	}
}

// movePanelSelection moves the Problems selection, or scrolls the Output
// viewport, by delta rows.
func (a *App) movePanelSelection(delta, visible int) {
	switch a.panelTab {
	case panelProblems:
		n := len(a.problemEntries())
		if n == 0 {
			return
		}
		a.panelSel = clampInt(a.panelSel+delta, 0, n-1)
		a.clampPanel(visible)
	case panelOutput:
		n := len(a.outputLinesFor(a.panelChannelName()))
		a.panelScroll = clampInt(a.panelScroll+delta, 0, max(0, n-visible))
	}
}

// handlePanelMouse handles clicks and wheel events inside the bottom panel.
func (a *App) handlePanelMouse(mx, my int, btn tcell.ButtonMask, mods tcell.ModMask) {
	if !a.panelVisible || !a.geom.panelRect.Contains(mx, my) {
		return
	}
	r := a.geom.panelRect
	if btn&tcell.WheelUp != 0 || btn&tcell.WheelDown != 0 {
		if a.panelTab == panelTerminal {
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
		a.movePanelSelection(delta, max(1, r.H-1))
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
	if a.panelTab == panelTerminal {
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
		// Text area: focus and start a selection.
		a.startTermSelection(mx, my)
		return
	}
	if a.panelTab == panelProblems {
		for i, row := range a.geom.panelRowRects {
			if !row.Contains(mx, my) {
				continue
			}
			idx := a.panelScroll + i
			list := a.problemEntries()
			if idx >= len(list) {
				return
			}
			dbl := idx == a.panelSel && a.now().Sub(a.lastClick) < 450*time.Millisecond &&
				mx == a.lastClickX && my == a.lastClickY
			a.lastClick, a.lastClickX, a.lastClickY = a.now(), mx, my
			a.panelSel = idx
			if dbl {
				a.activateProblem(list[idx])
			}
			return
		}
	}
}

// drawBottomPanel paints the docked bottom panel: Problems (aggregated
// diagnostics), Output (per-channel log lines) and the Terminal placeholder.
func (a *App) drawBottomPanel(c *ui.Canvas, r Rect) {
	th := a.th
	a.geom.panelRect = r
	a.geom.panelTabRects = a.geom.panelTabRects[:0]
	a.geom.panelRowRects = a.geom.panelRowRects[:0]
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
	titles := []string{
		"Problems (" + itoa(len(problems)) + ")",
		"Output",
		"Terminal",
	}
	x := r.X + 2
	for i, title := range titles {
		label := " " + title + " "
		w := ui.Width(label)
		if x+w >= r.X+r.W-12 {
			break
		}
		st := th.SidebarMuted.Background(bg)
		if i == a.panelTab {
			st = th.TabActive
			if a.focus == focusPanel {
				st = st.Bold(true)
			}
		}
		c.Put(x, r.Y, w, label, st)
		a.geom.panelTabRects = append(a.geom.panelTabRects, Rect{X: x, Y: r.Y, W: w, H: 1})
		x += w + 1
	}
	c.PutRight(r.Y, r.X+r.W-2, " Ctrl+K B ", th.SidebarMuted.Background(bg))
	if r.H < 2 {
		return
	}
	body := Rect{X: r.X, Y: r.Y + 1, W: r.W, H: r.H - 1}
	switch a.panelTab {
	case panelProblems:
		a.drawProblemsPanel(c, body, problems)
	case panelOutput:
		a.drawOutputPanel(c, body)
	default:
		a.drawTerminalPanel(c, body)
	}
}

func (a *App) drawProblemsPanel(c *ui.Canvas, r Rect, list []problemEntry) {
	th := a.th
	bg := th.Mantle
	if len(list) == 0 {
		c.Put(r.X+2, r.Y, r.W-4, "No problems detected.", th.SidebarMuted.Background(bg))
		return
	}
	visible := r.H
	a.clampPanel(visible)
	for i := 0; i < visible; i++ {
		idx := a.panelScroll + i
		if idx >= len(list) {
			break
		}
		y := r.Y + i
		row := Rect{X: r.X, Y: y, W: r.W, H: 1}
		a.geom.panelRowRects = append(a.geom.panelRowRects, row)
		pe := list[idx]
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
		cx := r.X + 2
		c.Set(cx, y, sign, st.Background(rowBg))
		cx += 2
		loc := pe.Path + ":" + itoa(pe.Diag.Line+1) + ":" + itoa(pe.Diag.Col+1)
		msg := strings.TrimSpace(pe.Diag.Message)
		if src := strings.TrimSpace(pe.Diag.Source); src != "" && !strings.Contains(msg, src) {
			// Source is shown as a muted suffix when room allows it below.
			_ = src
		}
		line := loc + "  " + msg
		c.Put(cx, y, r.X+r.W-cx-1, ui.Fit(line, r.X+r.W-cx-1), rowStyle)
		if w := ui.Width(loc); w+2 < cx-r.X-3 {
			// Location is also right-aligned on very wide rows is unnecessary;
			// the combined line keeps path and message together.
			_ = muted
		}
	}
}

func (a *App) drawOutputPanel(c *ui.Canvas, r Rect) {
	th := a.th
	bg := th.Mantle
	names := a.outputChannelNames()
	if len(names) == 0 || a.panelChannelName() == "" {
		c.Put(r.X+2, r.Y, r.W-4, ui.Fit("No output yet — plugin and language-server output appears here.", r.W-4), th.SidebarMuted.Background(bg))
		return
	}
	channel := a.panelChannelName()
	lines := a.outputLinesFor(channel)
	// Row 0: channel label and switch hint.
	c.Fill(r.X, r.Y, r.W, 1, th.SidebarBg)
	header := " " + channel + " "
	hx := c.Put(r.X+2, r.Y, ui.Width(header), header, th.SidebarSelectedMute.Background(th.SidebarBg.GetBackground()))
	_ = hx
	c.PutRight(r.Y, r.X+r.W-2, " [ / ] channel · c clear ", th.SidebarMuted.Background(th.SidebarBg.GetBackground()))
	if r.H < 2 {
		return
	}
	body := Rect{X: r.X, Y: r.Y + 1, W: r.W, H: r.H - 1}
	if len(lines) == 0 {
		c.Put(body.X+2, body.Y, body.W-4, "(channel is empty)", th.SidebarMuted.Background(bg))
		return
	}
	visible := body.H
	a.panelScroll = clampInt(a.panelScroll, 0, max(0, len(lines)-visible))
	for i := 0; i < visible; i++ {
		idx := a.panelScroll + i
		if idx >= len(lines) {
			break
		}
		y := body.Y + i
		ln := lines[idx]
		glyph, color := outputLevelIcon(ln.Level)
		rowBg := bg
		cx := body.X + 2
		c.Set(cx, y, glyph, a.iconStyle(color).Background(rowBg))
		cx += 2
		text := ln.Text
		c.Put(cx, y, body.X+body.W-cx-1, ui.Fit(text, body.X+body.W-cx-1), th.SidebarText.Background(rowBg))
	}
}
