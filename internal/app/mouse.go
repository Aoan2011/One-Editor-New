package app

import (
	"time"

	"github.com/gdamore/tcell/v3"
)

func (a *App) handleMouse(mev *tcell.EventMouse) {
	mx, my := mev.Position()
	btn := mev.Buttons()
	if btn != tcell.ButtonNone {
		a.mouseHover = nil
	} else {
		a.updateMouseHoverDismiss(mx, my)
	}
	if a.pendingApproval() != nil {
		return
	}
	if a.form != nil {
		a.handleFormMouse(mx, my, btn)
		return
	}
	if a.menu != nil {
		a.mouseMenu(mx, my, btn)
		return
	}
	if btn&tcell.Button1 != 0 && a.handleMenuBarMouse(mx, my, btn) {
		return
	}
	if a.palette != nil {
		a.mousePalette(mx, my, btn)
		return
	}
	if a.input != nil {
		return
	}
	if btn&tcell.Button1 != 0 {
		a.cancelTermForward()
	}
	// Terminal mouse reporting (SGR), link hover/click and pointer capture.
	if a.handleTerminalMouse(mx, my, btn, mev.Modifiers()) {
		return
	}
	if btn&tcell.Button1 != 0 && len(a.pendingKeys) > 0 {
		a.clearPending()
	}
	// In-progress drags are handled before chrome hit-testing so dragging across
	// the activity bar or status line keeps resizing/dropping instead of
	// triggering icons underneath.
	// Tab drag release: drop on the group under the pointer.
	if a.dragTab != nil && btn&tcell.Button1 == 0 {
		a.finishTabDrag(mx, my)
		a.dragging = false
		return
	}
	if a.dragTab != nil && btn&tcell.Button1 != 0 {
		if abs(mx-a.dragStartX) > 1 || abs(my-a.dragStartY) > 1 {
			a.dragMoved = true
		}
		return
	}
	// Sidebar resize drag continues while the button is held.
	if a.dragSidebar {
		if btn&tcell.Button1 != 0 {
			a.sidebarWidth = clampInt(mx-a.geom.sidebar.X+1, 16, 80)
			return
		}
		a.dragSidebar = false
		if a.sidebarWidth != a.cfg.ExplorerWidth {
			a.cfg.ExplorerWidth = a.sidebarWidth
			a.saveSettings()
		}
		return
	}
	// Terminal text selection drag continues while the button is held.
	if a.termSelecting {
		if btn&tcell.Button1 != 0 {
			a.updateTermSelection(mx, my)
		} else {
			a.termSelecting = false
		}
		return
	}
	// Terminal scrollbar drag continues while the button is held.
	if a.termScrollDrag {
		if btn&tcell.Button1 != 0 {
			sr := a.geom.termScrollRect
			if sr.H > 1 {
				a.scrollTerminalToBar(clampInt(my, sr.Y, sr.Y+sr.H-1))
			}
		} else {
			a.termScrollDrag = false
		}
		return
	}
	// Divider drag continues while the button is held.
	if a.dragSplit != nil {
		if btn&tcell.Button1 != 0 {
			a.dragDividerTo(a.dragSplit, mx, my)
			return
		}
		a.dragSplit = nil
	}
	// Activity bar clicks switch sidebar views (or toggle the secondary bar and
	// open settings for the bottom icons).
	if btn&tcell.Button1 != 0 {
		for i, r := range a.geom.activityRects {
			if r.Contains(mx, my) {
				a.mouseActivityClick(i)
				return
			}
		}
	}
	// The secondary side bar swallows pointer input while visible.
	if a.auxVisible && a.geom.auxRect.Contains(mx, my) {
		return
	}
	// Clicking the indentation status item opens the indent selector.
	if btn&tcell.Button1 != 0 && a.geom.statusIndentRect.Contains(mx, my) {
		a.openIndentPalette()
		return
	}
	if btn&tcell.Button1 != 0 && a.geom.statusEOLRect.W > 0 && a.geom.statusEOLRect.Contains(mx, my) {
		a.openLineEndingPalette()
		return
	}
	// Clicking the language item opens the language mode picker; clicking the
	// LSP indicator opens the Output panel on the LSP channel.
	if btn&tcell.Button1 != 0 && a.geom.statusLangRect.Contains(mx, my) {
		a.openLanguagePicker()
		return
	}
	if btn&tcell.Button1 != 0 && a.geom.statusLSPRect.Contains(mx, my) {
		a.openLSPOutput()
		return
	}
	if btn&tcell.Button1 != 0 && a.geom.statusDiagRect.Contains(mx, my) {
		a.showPanelTab(panelProblems)
		a.focus = focusPanel
		return
	}
	if a.findBar != nil {
		if btn&tcell.Button1 != 0 && !a.geom.findRect.Contains(mx, my) {
			a.closeFindBar()
		} else {
			if btn == tcell.ButtonNone {
				a.updateLinkHover(a.ActiveTab(), mx, my, mev.Modifiers())
				a.updateTabBarHover(mx, my)
			}
			return
		}
	}
	if len(a.tabs) == 0 {
		a.mouseDashboard(mx, my, btn)
		return
	}
	t := a.ActiveTab()

	// Editor drag selection continues while button 1 is held.
	if btn&tcell.Button1 != 0 && a.dragging && t != nil {
		a.focus = focusEditor
		if tabIsMarkdown(t) && t.Preview {
			a.previewMouseDrag(t, mx, my)
			return
		}
		a.setCursorFromMouse(t, mx, my, true)
		return
	}
	if btn == tcell.ButtonNone {
		a.dragging = false
		a.updateLinkHover(t, mx, my, mev.Modifiers())
		a.updateTabBarHover(mx, my)
		if mev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			a.mouseHover = nil
		} else {
			a.scheduleMouseHover(t, mx, my)
		}
		return
	}
	if btn&tcell.WheelUp != 0 || btn&tcell.WheelDown != 0 {
		if a.panelVisible && a.geom.panelRect.Contains(mx, my) {
			a.handlePanelMouse(mx, my, btn, mev.Modifiers())
			return
		}
		delta := -3
		if btn&tcell.WheelDown != 0 {
			delta = 3
		}
		if a.geom.sidebar.Contains(mx, my) && a.sidebarVisible {
			if a.sidebarView == sidebarExplorer {
				a.treeSel = clampInt(a.treeSel+delta/3, 0, max(0, len(a.tree)-1))
			} else if a.sidebarView == sidebarSearch {
				a.moveSearchSel(delta / 3)
			} else {
				a.sideSel = clampInt(a.sideSel+delta/3, 0, max(0, a.sideCount()-1))
			}
			return
		}
		if t != nil && t.Term != nil {
			a.focus = focusEditor
			a.terminalScrollBy(delta)
			return
		}
		if t != nil && t.Diff != nil {
			a.focus = focusEditor
			s := a.ensureDiff(t)
			s.top = clampInt(s.top+delta/3, 0, max(0, len(s.display)-1))
			return
		}
		if t != nil && t.Merge != nil {
			a.focus = focusEditor
			m := t.Merge
			if m.view == mergeViewText {
				m.textTop = max(0, m.textTop+delta/3)
			} else if m.focus == 2 {
				m.resultBuf.MoveVertical(delta/3, false)
				a.mergeCursorMoved(m)
			} else {
				m.srcTop = max(0, m.srcTop+delta/3)
			}
			return
		}
		if t != nil && tabIsMarkdown(t) && t.Preview {
			a.focus = focusEditor
			a.previewWheel(t, delta)
			return
		}
		if t != nil {
			a.scrollTab(t, delta)
		}
		return
	}
	// tcell v3 maps Button2 to the right/secondary mouse button and Button3
	// to the middle button; only the right button opens context menus.
	if btn&tcell.Button2 != 0 {
		a.handleRightClick(mx, my)
		return
	}
	if btn&tcell.Button1 == 0 {
		return
	}
	// Dragging the column on the sidebar's right edge resizes the sidebar
	// (VS Code-style sash); the width is persisted to settings on release.
	if a.sidebarVisible && a.geom.sidebar.W > 0 && mx == a.geom.sidebar.X+a.geom.sidebar.W-1 &&
		my >= a.geom.sidebar.Y && my < a.geom.sidebar.Y+a.geom.sidebar.H {
		a.dragSidebar = true
		a.dragging = false
		return
	}

	// Clicks on the navigation picker jump to that entry; outside clicks dismiss.
	if a.locPicker != nil {
		if a.geom.locRect.Contains(mx, my) {
			for i, r := range a.geom.locRowRects {
				if r.Contains(mx, my) {
					idx := a.locPicker.Scroll + i
					if idx < len(a.locPicker.Items) {
						a.acceptLocation(idx)
					}
					return
				}
			}
			return
		}
		a.locPicker = nil
	}

	// Clicking outside the completion popup dismisses it first.
	if a.comp != nil && !a.geom.compRect.Contains(mx, my) {
		a.comp = nil
	}
	// Completion popup clicks win over the editor underneath.
	if a.comp != nil && a.geom.compRect.Contains(mx, my) {
		for i, r := range a.geom.completionRowRects {
			if r.Contains(mx, my) {
				idx := a.comp.Scroll + i
				if idx < len(a.comp.Items) {
					a.acceptCompletion(idx)
				}
				return
			}
		}
		return
	}

	// Split divider drag takes precedence over editor and chrome clicks.
	if btn&tcell.Button1 != 0 {
		a.syncGroup()
		if len(a.groups) > 1 {
			if d := a.dividerAt(mx, my); d != nil {
				a.dragSplit = d.node
				return
			}
		}
	}
	// Bufferline of the focused group (single-group layout keeps it on the
	// top row; split layouts draw one strip per group at the group's top).
	if a.geom.tabMoreRect.Contains(mx, my) {
		a.openTabMoreMenu(mx, my)
		return
	}
	if my >= a.geom.tabY && my < a.geom.tabY+a.geom.tabH {
		for i, r := range a.geom.tabRects {
			if !r.Contains(mx, my) {
				continue
			}
			a.mouseTabClick(i, r, mx)
			return
		}
	}
	// Tab strips of the other editor groups.
	if len(a.groups) > 1 {
		for gi, g := range a.groups {
			if my < g.Y || my >= g.Y+a.geom.tabH || mx < g.X || mx >= g.X+g.W {
				continue
			}
			for i, r := range g.tabRects {
				if !r.Contains(mx, my) {
					continue
				}
				gidx := gi
				a.switchGroup(gidx)
				a.mouseTabClickIn(a.groups[a.activeGroup], i, r, mx)
				return
			}
			return
		}
	}

	// Bottom panel (tabs, Problems rows, Output scrolling).
	if a.panelVisible && a.geom.panelRect.Contains(mx, my) {
		a.handlePanelMouse(mx, my, btn, mev.Modifiers())
		return
	}
	// Sidebar views.
	if a.sidebarVisible && a.geom.sidebar.Contains(mx, my) {
		a.focus = focusExplorer
		// Title-bar action buttons.
		actions := a.sidebarActions()
		for i, ar := range a.geom.sidebarActionRects {
			if ar.W > 0 && ar.Contains(mx, my) {
				if i < len(actions) && actions[i].run != nil {
					actions[i].run()
				}
				return
			}
		}
		if my == a.geom.sidebar.Y {
			return
		}
		if a.sidebarView == sidebarApps {
			if a.geom.appsAddRect.W > 0 && a.geom.appsAddRect.Contains(mx, my) {
				a.openAddAppDialog()
				return
			}
			if a.geom.appsSearchRect.W > 0 && a.geom.appsSearchRect.Contains(mx, my) {
				a.appsFilterEditing = true
				return
			}
			for i, r := range a.geom.sideRowRects {
				if !r.Contains(mx, my) {
					continue
				}
				idx := a.sideScroll + i
				apps := a.filteredApps()
				if idx >= len(apps) {
					return
				}
				dbl := idx == a.sideSel && a.now().Sub(a.lastClick) < 450*time.Millisecond &&
					mx == a.lastClickX && my == a.lastClickY
				a.sideSel = idx
				a.lastClick, a.lastClickX, a.lastClickY = a.now(), mx, my
				if r.W >= 6 && mx >= r.X+r.W-2 {
					a.openAppsRowMenu(idx, mx, my)
					return
				}
				if dbl {
					a.runAppByIndex(idx)
				}
				return
			}
			return
		}
		if a.sidebarView == sidebarExplorer {
			for i, r := range a.geom.treeRowRects {
				if !r.Contains(mx, my) {
					continue
				}
				idx := a.treeScroll + i
				if idx >= len(a.tree) {
					return
				}
				dbl := idx == a.treeSel && a.now().Sub(a.lastClick) < 450*time.Millisecond &&
					mx == a.lastClickX && my == a.lastClickY
				a.treeSel = idx
				a.lastClick, a.lastClickX, a.lastClickY = a.now(), mx, my
				if a.tree[idx].Node.Dir {
					a.toggleTreeDir(idx)
				} else if dbl {
					a.activateTree(idx)
				}
				return
			}
			return
		}
		if a.sidebarView == sidebarSearch {
			a.handleSearchViewMouse(mx, my, btn, mev.Modifiers(), a.geom.sidebar)
			return
		}
		if a.sidebarView == sidebarChanges {
			a.handleChangesMouse(mx, my, btn)
			return
		}
		if a.sidebarView == sidebarOutline {
			for i, r := range a.geom.sideRowRects {
				if !r.Contains(mx, my) {
					continue
				}
				idx := a.sideScroll + i
				rows := a.outlineVisibleRows()
				if idx < 0 || idx >= len(rows) {
					return
				}
				a.sideSel = idx
				row := rows[idx]
				depth := row.Depth
				if depth > 6 {
					depth = 6
				}
				chevX := r.X + 2 + depth*2
				if row.HasChildren && mx >= chevX && mx < chevX+2 {
					a.toggleOutlineRow(idx)
				} else {
					a.activateOutlineRow(idx)
				}
				return
			}
			return
		}
		if a.sidebarView == sidebarRun {
			for i, r := range a.geom.sideRowRects {
				if !r.Contains(mx, my) {
					continue
				}
				idx := a.sideScroll + i
				if idx >= a.sideCount() {
					return
				}
				dbl := idx == a.sideSel && a.now().Sub(a.lastClick) < 450*time.Millisecond &&
					mx == a.lastClickX && my == a.lastClickY
				a.sideSel = idx
				a.lastClick, a.lastClickX, a.lastClickY = a.now(), mx, my
				if dbl {
					a.activateRunRow(idx)
				}
				return
			}
			return
		}
		if a.sidebarView == sidebarLanguageTools {
			modes := []string{langToolsModeLSP, langToolsModeFormatters, langToolsModeDebug}
			for i, tr := range a.geom.langToolsTabRects {
				if tr.Contains(mx, my) {
					if i < len(modes) {
						a.setLangToolsMode(modes[i])
					}
					return
				}
			}
			for i, r := range a.geom.sideRowRects {
				if !r.Contains(mx, my) {
					continue
				}
				idx := a.sideScroll + i
				if idx >= a.langToolsCount() {
					return
				}
				dbl := idx == a.sideSel && a.now().Sub(a.lastClick) < 450*time.Millisecond &&
					mx == a.lastClickX && my == a.lastClickY
				a.sideSel = idx
				a.lastClick, a.lastClickX, a.lastClickY = a.now(), mx, my
				if dbl {
					a.activateLangToolsRow(idx)
				}
				return
			}
			return
		}
		for i, r := range a.geom.sideRowRects {
			if !r.Contains(mx, my) {
				continue
			}
			idx := a.sideScroll + i
			if idx >= a.sideCount() {
				return
			}
			a.sideSel = idx
			switch a.sidebarView {
			case sidebarExtensions:
				a.activateExtensionRow(idx)
			default:
				a.activateSideRow(idx)
			}
			return
		}
		return
	}

	// Clicking inside another group's area focuses that group first.
	if len(a.groups) > 1 {
		a.syncGroup()
		if gi := a.groupIndexAt(mx, my); gi >= 0 {
			if gi != a.activeGroup {
				a.switchGroup(gi)
			}
			t = a.ActiveTab()
		}
	}
	// Editor-hosted terminal tab: local selection / scrollbar handling.
	if t != nil && t.Term != nil {
		body := Rect{X: a.geom.editorX, Y: a.geom.editorY, W: a.geom.editorW, H: a.geom.editorH}
		if body.Contains(mx, my) {
			a.focus = focusEditor
			if t.Term.scrollRect.W > 0 && t.Term.scrollRect.Contains(mx, my) {
				a.termScrollDrag = true
				a.scrollTerminalToBar(my)
				return
			}
			a.startTermSelectionFor(t.Term, mx, my)
			return
		}
		return
	}
	// Markdown preview handles wheel, selection, collapse toggles and links.
	if t != nil && tabIsMarkdown(t) && t.Preview {
		view := Rect{X: a.geom.editorX, Y: a.geom.editorY, W: a.geom.editorW, H: a.geom.editorH}
		if view.Contains(mx, my) {
			a.focus = focusEditor
			if a.previewMousePress(t, mx, my, mev.Modifiers()) {
				a.dragging = true
			}
			return
		}
	}
	// Editor scrollbar: clicking a git mark jumps to its line; clicking the
	// track scrolls to that fraction of the buffer.
	if t != nil && t.Term == nil && a.focus == focusEditor && a.geom.editorScrollRect.W > 0 &&
		a.geom.editorScrollRect.Contains(mx, my) && btn&tcell.Button1 != 0 {
		for _, m := range a.geom.editorScrollMarks {
			if m.Y == my {
				t.Buf.MoveTo(m.Line, 0, false)
				t.freeScroll = false
				a.ensureVisible(t, a.geom.editorH)
				return
			}
		}
		total := t.Buf.LineCount()
		if total > 1 {
			frac := float64(my-a.geom.editorScrollRect.Y) / float64(max(1, a.geom.editorScrollRect.H-1))
			t.Top = clampInt(int(frac*float64(total-1)), 0, total-1)
			t.freeScroll = true
		}
		return
	}
	// Merge editor handles its own panes, buttons and checkboxes.
	if t != nil && t.Merge != nil {
		view := Rect{X: a.geom.editorX, Y: a.geom.editorY, W: a.geom.editorW, H: a.geom.editorH}
		if view.Contains(mx, my) {
			a.focus = focusEditor
			a.handleMergeMouse(t, mx, my, btn)
			return
		}
	}
	// Diff views handle their own rows, panes, gaps and controls.
	if t != nil && t.Diff != nil {
		view := Rect{X: a.geom.editorX, Y: a.geom.editorY, W: a.geom.editorW, H: a.geom.editorH}
		if view.Contains(mx, my) {
			a.focus = focusEditor
			if a.handleDiffMouse(t, mx, my, btn) {
				return
			}
		}
	}
	// Editor text area.
	body := Rect{X: a.geom.editorX, Y: a.geom.bodyY, W: a.geom.editorW, H: a.geom.bodyH}
	if t != nil && body.Contains(mx, my) && mx >= a.geom.editorX+a.geom.gutterW {
		a.focus = focusEditor
		mods := mev.Modifiers()
		if mods&tcell.ModCtrl != 0 {
			// Ctrl+click follows the link under the pointer.
			if a.activateLinkAt(t, mx, my) {
				return
			}
		}
		extend := mods&tcell.ModShift != 0
		if mods&tcell.ModAlt != 0 {
			// Alt+Click adds a cursor at the clicked position.
			if p, ok := a.bufferPosAt(t, mx, my); ok {
				t.Buf.AddCursorAt(p)
			}
			return
		}
		if !extend {
			a.dragging = true
		}
		a.setCursorFromMouse(t, mx, my, extend)
	}
}

// handleRightClick opens the context menu for a tab or the editor area.
func (a *App) handleRightClick(mx, my int) {
	// Status bar items keep their context menus even on the dashboard.
	if a.geom.statusLSPRect.W > 0 && a.geom.statusLSPRect.Contains(mx, my) {
		a.openLSPStatusMenu(mx, my)
		return
	}
	if a.geom.statusLangRect.W > 0 && a.geom.statusLangRect.Contains(mx, my) {
		a.openLanguageStatusMenu(mx, my)
		return
	}
	if a.geom.statusIndentRect.W > 0 && a.geom.statusIndentRect.Contains(mx, my) {
		a.openIndentStatusMenu(mx, my)
		return
	}
	if a.geom.statusEOLRect.W > 0 && a.geom.statusEOLRect.Contains(mx, my) {
		a.openLineEndingStatusMenu(mx, my)
		return
	}
	// Hover popup context menu (Copy Hover Text / Close Hover).
	if a.hover != nil && a.geom.hoverRect.W > 0 && a.geom.hoverRect.Contains(mx, my) {
		a.openHoverMenu(mx, my)
		return
	}
	// Run and Debug sidebar row/pane context menu.
	if a.sidebarVisible && a.geom.sidebar.Contains(mx, my) && a.sidebarView == sidebarRun {
		a.focus = focusExplorer
		rows := a.runRows()
		for i, r := range a.geom.sideRowRects {
			if !r.Contains(mx, my) {
				continue
			}
			idx := a.sideScroll + i
			if idx < 0 || idx >= len(rows) {
				break
			}
			a.sideSel = idx
			a.openRunRowMenu(rows[idx], mx, my)
			return
		}
		a.openRunPaneMenu(mx, my)
		return
	}
	if len(a.tabs) == 0 {
		return
	}
	// Panel tab context menu.
	if a.panelVisible && a.geom.panelRect.Contains(mx, my) {
		if i := a.panelTabAtPoint(mx, my); i >= 0 {
			a.openPanelTabContextMenu(i, mx, my)
			return
		}
	}
	// Source Control row context menu.
	if a.sidebarVisible && a.geom.sidebar.Contains(mx, my) && a.sidebarView == sidebarChanges {
		a.focus = focusExplorer
		rows := a.changeModel()
		for i, r := range a.geom.sideRowRects {
			if !r.Contains(mx, my) {
				continue
			}
			idx := a.sideScroll + i
			if idx < 0 || idx >= len(rows) {
				return
			}
			a.sideSel = idx
			a.openChangeRowMenu(rows[idx], mx, my)
			return
		}
		return
	}
	// Apps sidebar row context menu.
	if a.sidebarVisible && a.geom.sidebar.Contains(mx, my) && a.sidebarView == sidebarApps {
		a.focus = focusExplorer
		for i, r := range a.geom.sideRowRects {
			if !r.Contains(mx, my) {
				continue
			}
			idx := a.sideScroll + i
			if idx >= len(a.filteredApps()) {
				return
			}
			a.sideSel = idx
			a.openAppsRowMenu(idx, mx, my)
			return
		}
		return
	}
	// Outline sidebar row/pane context menu.
	if a.sidebarVisible && a.geom.sidebar.Contains(mx, my) && a.sidebarView == sidebarOutline {
		a.focus = focusExplorer
		rows := a.outlineVisibleRows()
		for i, r := range a.geom.sideRowRects {
			if !r.Contains(mx, my) {
				continue
			}
			idx := a.sideScroll + i
			if idx < 0 || idx >= len(rows) {
				break
			}
			a.sideSel = idx
			a.openOutlineRowMenu(rows[idx], mx, my)
			return
		}
		a.openOutlinePaneMenu(mx, my)
		return
	}
	// Language Tools sidebar row/pane context menu.
	if a.sidebarVisible && a.geom.sidebar.Contains(mx, my) && a.sidebarView == sidebarLanguageTools {
		a.focus = focusExplorer
		rows := a.langToolsRows()
		for i, r := range a.geom.sideRowRects {
			if !r.Contains(mx, my) {
				continue
			}
			idx := a.sideScroll + i
			if idx < 0 || idx >= len(rows) {
				break
			}
			a.sideSel = idx
			a.openLangToolsRowMenu(rows[idx], mx, my)
			return
		}
		a.openLangToolsPaneMenu(mx, my)
		return
	}
	// Explorer tree context menu.
	if a.sidebarVisible && a.geom.sidebar.Contains(mx, my) && a.sidebarView == sidebarExplorer {
		a.focus = focusExplorer
		for i, r := range a.geom.treeRowRects {
			if !r.Contains(mx, my) {
				continue
			}
			idx := a.treeScroll + i
			if idx >= len(a.tree) {
				return
			}
			a.treeSel = idx
			a.openExplorerContextMenu(a.tree[idx], mx, my)
			return
		}
		return
	}
	a.syncGroup()
	for gi, g := range a.groups {
		for i, r := range g.tabRects {
			if r.Contains(mx, my) {
				a.openTabContextMenu(g.Tabs[i], gi, mx, my)
				return
			}
		}
	}
	gi := a.groupIndexAt(mx, my)
	if gi < 0 {
		return
	}
	a.switchGroup(gi)
	if mx < a.geom.editorX+a.geom.gutterW || mx >= a.geom.editorX+a.geom.editorW ||
		my < a.geom.editorY || my >= a.geom.editorY+a.geom.editorH {
		return
	}
	a.focus = focusEditor
	t := a.ActiveTab()
	if !(tabIsMarkdown(t) && t.Preview) {
		a.moveCaretForContextMenu(t, mx, my)
	}
	a.openEditorContextMenu(t, mx, my)
}

// moveCaretForContextMenu moves the caret to the right-clicked cell so menu
// actions target the clicked symbol. A click inside an existing selection keeps
// that selection intact (Copy / Format Selection keep working).
func (a *App) moveCaretForContextMenu(t *Tab, mx, my int) {
	if t == nil || t.Buf == nil || t.Term != nil || t.Diff != nil || t.Merge != nil {
		return
	}
	p, ok := a.bufferPosAt(t, mx, my)
	if !ok {
		return
	}
	for _, s := range t.Buf.Selections() {
		afterStart := p.Line > s.Start.Line || (p.Line == s.Start.Line && p.Col >= s.Start.Col)
		beforeEnd := p.Line < s.End.Line || (p.Line == s.End.Line && p.Col <= s.End.Col)
		if afterStart && beforeEnd {
			return
		}
	}
	a.wrapGoalX = -1
	t.Buf.MoveTo(p.Line, p.Col, false)
}

// mouseTabClick handles a press on a tab of the focused group.
func (a *App) mouseTabClick(i int, r Rect, mx int) {
	g := a.groups[a.activeGroup]
	a.mouseTabClickIn(g, i, r, mx)
}

// mouseTabClickIn handles a press on tab i of group g: the close cell closes
// the tab; anywhere else activates it and prepares a possible drag.
func (a *App) mouseTabClickIn(g *Group, i int, r Rect, mx int) {
	if g == nil || i < 0 || i >= len(g.Tabs) {
		return
	}
	active := i == g.Active
	if active && mx >= r.X+r.W-3 {
		a.closeActiveTab()
		a.dragTab = nil
		return
	}
	g.Active = i
	if g == a.groups[a.activeGroup] {
		a.active = i
		a.tabs = g.Tabs
		a.noteActiveFileTab()
	}
	a.focus = focusEditor
	a.hover = nil
	a.comp = nil
	a.clearPending()
	a.dragTab = g.Tabs[i]
	a.dragFrom = g
	a.dragStartX, a.dragStartY = mx, r.Y
	a.dragMoved = false
	a.autoRevealActive()
}

// finishTabDrag drops the dragged tab at (mx, my): reordering within a group,
// moving to another group (dropping between tab titles chooses the position;
// dropping over the editor appends), or cancelling outside any group.
func (a *App) finishTabDrag(mx, my int) {
	tab, from := a.dragTab, a.dragFrom
	moved := a.dragMoved
	a.dragTab, a.dragFrom, a.dragMoved = nil, nil, false
	if tab == nil || from == nil || !moved {
		return
	}
	a.syncGroup()
	gi := a.groupIndexAt(mx, my)
	if gi < 0 && len(a.groups) == 1 && my >= a.geom.tabY && my < a.geom.tabY+a.geom.tabH {
		// Single-group layout draws its tab strip on the top row, above the
		// group rectangle.
		gi = a.activeGroup
	}
	if gi < 0 {
		return
	}
	dst := a.groups[gi]
	if dst == from {
		// Intra-group reorder based on tab centers.
		cur := indexOfTab(from.Tabs, tab)
		if cur < 0 {
			return
		}
		idx := len(from.Tabs) - 1
		for i, r := range from.tabRects {
			if mx < r.X+r.W/2 {
				idx = i
				break
			}
		}
		from.Tabs = append(from.Tabs[:cur], from.Tabs[cur+1:]...)
		if idx > cur {
			idx--
		}
		idx = min(max(idx, 0), len(from.Tabs))
		from.Tabs = append(from.Tabs, nil)
		copy(from.Tabs[idx+1:], from.Tabs[idx:])
		from.Tabs[idx] = tab
		from.Active = idx
		if dst == a.groups[a.activeGroup] {
			a.tabs = from.Tabs
			a.active = idx
		}
		return
	}
	// Cross-group drop: compute the insertion index from the destination
	// tab strip when the pointer is on the tab row, otherwise append.
	insertAt := len(dst.Tabs)
	if len(dst.tabRects) > 0 && my >= dst.Y && my < dst.Y+a.geom.tabH {
		insertAt = len(dst.Tabs)
		for i, r := range dst.tabRects {
			if mx < r.X+r.W/2 {
				insertAt = i
				break
			}
		}
	}
	// Moving a document already open in the destination keeps one view.
	if tab.Buf.Doc.Path != "" && !tab.placeholder {
		for i, dt := range dst.Tabs {
			if dt != tab && dt.Buf.Doc.Path == tab.Buf.Doc.Path {
				a.removeTabFromGroup(from, tab)
				dst.Active = i
				a.focusGroupAfterMove(dst)
				return
			}
		}
	}
	// Remove the tab from its source group.
	srcIdx := indexOfTab(from.Tabs, tab)
	if srcIdx < 0 {
		return
	}
	a.removeTabFromGroup(from, tab)
	if from != a.groups[a.activeGroup] {
		from.Active = min(from.Active, max(0, len(from.Tabs)-1))
	}
	// Replace an untouched destination placeholder when dropping at/after its
	// position; otherwise insert at insertAt.
	replaced := false
	if dst.Active >= 0 && dst.Active < len(dst.Tabs) {
		ph := dst.Tabs[dst.Active]
		if ph.placeholder && !ph.Buf.Doc.Dirty && insertAt >= dst.Active && insertAt <= len(dst.Tabs) {
			a.lspCloseTab(ph)
			dst.Tabs[dst.Active] = tab
			insertAt = dst.Active
			replaced = true
		}
	}
	if !replaced {
		insertAt = min(max(insertAt, 0), len(dst.Tabs))
		dst.Tabs = append(dst.Tabs, nil)
		copy(dst.Tabs[insertAt+1:], dst.Tabs[insertAt:])
		dst.Tabs[insertAt] = tab
		dst.Active = insertAt
	}
	// Drop an emptied source group and focus the destination.
	if len(from.Tabs) == 0 && len(a.groups) > 1 {
		for i, g := range a.groups {
			if g == from {
				a.groups = append(a.groups[:i], a.groups[i+1:]...)
				a.layout = a.removeLeaf(a.layout, from)
				break
			}
		}
	}
	a.focusGroupAfterMove(dst)
}

// focusGroupAfterMove makes dst the active group after a tab move.
func (a *App) focusGroupAfterMove(dst *Group) {
	for i, g := range a.groups {
		if g == dst {
			a.activeGroup = i
			break
		}
	}
	if a.activeGroup < 0 || a.activeGroup >= len(a.groups) {
		a.activeGroup = 0
	}
	g := a.groups[a.activeGroup]
	a.tabs = g.Tabs
	a.active = min(max(g.Active, 0), max(0, len(a.tabs)-1))
	a.focus = focusEditor
	a.comp = nil
	a.hover = nil
	if a.findBar != nil {
		a.closeFindBar()
	}
	a.autoRevealActive()
}

// editorLineAt maps a screen row offset inside the editor to the logical
// buffer line, skipping lines hidden by folds.
func (a *App) editorLineAt(t *Tab, rowOff int) int {
	if t == nil {
		return 0
	}
	if rowOff < 0 {
		rowOff = 0
	}
	vis := 0
	for li := t.Top; li < t.Buf.LineCount(); li++ {
		if t.Buf.IsHidden(li) {
			continue
		}
		if vis == rowOff {
			return li
		}
		vis++
	}
	return max(0, t.Buf.LineCount()-1)
}

func (a *App) scrollTab(t *Tab, delta int) {
	t.freeScroll = false
	if w := t.wrap; w != nil && w.totalRows > 0 {
		h := a.geom.editorH
		if h < 1 {
			h = 20
		}
		curRow, curX := w.posOf(t.Buf.Cursor.Line, t.Buf.Cursor.Col, w.tabW, t.Buf.Doc.Lines)
		maxTop := max(0, w.totalRows-h)
		top := clampInt(t.Top+delta, 0, maxTop)
		t.Top = top
		if curRow < top {
			line, col := w.colAt(top, curX, t.Buf.Doc.Lines)
			t.Buf.MoveTo(line, col, false)
		} else if curRow >= top+h {
			line, col := w.colAt(min(top+h-1, w.totalRows-1), curX, t.Buf.Doc.Lines)
			t.Buf.MoveTo(line, col, false)
		}
		return
	}
	a.ensureVisible(t, a.geom.editorH)
	top := t.Top + delta
	maxTop := max(0, t.Buf.LineCount()-1)
	if top > maxTop {
		top = maxTop
	}
	if top < 0 {
		top = 0
	}
	t.Top = top
	cur := t.Buf.Cursor
	if cur.Line < top {
		t.Buf.MoveTo(top, cur.Col, false)
	} else if cur.Line >= top+a.geom.editorH {
		t.Buf.MoveTo(top+a.geom.editorH-1, cur.Col, false)
	}
}

func (a *App) mousePalette(mx, my int, btn tcell.ButtonMask) {
	p := a.palette
	if btn&tcell.WheelUp != 0 {
		p.move(-1)
		return
	}
	if btn&tcell.WheelDown != 0 {
		p.move(1)
		return
	}
	if btn&tcell.Button1 == 0 {
		return
	}
	r := a.geom.paletteRect
	if !r.Contains(mx, my) {
		a.closePalette()
		return
	}
	row := my - (r.Y + 3)
	if row < 0 || my >= r.Y+r.H-1 {
		return
	}
	idx := p.Scroll + row
	if idx < 0 || idx >= len(p.Items) {
		return
	}
	p.Sel = idx
	run := p.Items[idx].Run
	a.closePalette()
	if run != nil {
		run()
	}
}

func (a *App) mouseDashboard(mx, my int, btn tcell.ButtonMask) {
	if btn&tcell.Button1 == 0 {
		return
	}
	for i, r := range a.geom.dashItemRects {
		if !r.Contains(mx, my) {
			continue
		}
		dbl := i == a.dashSel && a.now().Sub(a.lastClick) < 450*time.Millisecond &&
			mx == a.lastClickX && my == a.lastClickY
		a.dashSel = i
		first := a.lastClickX != mx || a.lastClickY != my
		a.lastClick, a.lastClickX, a.lastClickY = a.now(), mx, my
		if !first || dbl {
			items := a.dashItems()
			if i < len(items) && items[i].run != nil {
				items[i].run()
			}
		}
		return
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
