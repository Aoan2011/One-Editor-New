package app

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/terminal"
)

// termTab is one terminal session shown in the Terminal panel tab.
type termTab struct {
	sess     *terminal.Session
	name     string // custom name; empty shows "Terminal N"
	number   int
	exited   bool
	exitErr  error
	lastCols int
	lastRows int
}

func (t *termTab) label() string {
	if t == nil {
		return ""
	}
	if t.name != "" {
		return t.name
	}
	return "Terminal " + itoa(t.number)
}

// termSelection is a linear selection in the active buffer (absolute line
// indices, inclusive start and end cells).
type termSelection struct {
	tab       *termTab
	startLine int
	startCol  int
	endLine   int
	endCol    int
	active    bool
}

// activeTerm returns the selected terminal tab, or nil.
func (a *App) activeTerm() *termTab {
	if a.termActive < 0 || a.termActive >= len(a.termTabs) {
		return nil
	}
	return a.termTabs[a.termActive]
}

// startTerminalSession creates a session using the injected factory (tests)
// or a real PTY-backed shell configured by the terminal.* settings.
func (a *App) startTerminalSession(cols, rows int, onExit func(error)) (*terminal.Session, error) {
	wrapped := func(err error) {
		a.Post(func() { onExit(err) })
	}
	if a.newTermSession != nil {
		return a.newTermSession(cols, rows, wrapped)
	}
	cwd := a.root
	if cwd == "" || !dirExists(cwd) {
		cwd, _ = os.Getwd()
	}
	return terminal.New(terminal.Options{
		Shell:            a.cfg.Terminal.Shell,
		Args:             a.cfg.Terminal.Args,
		Cwd:              cwd,
		Cols:             cols,
		Rows:             rows,
		Scrollback:       a.cfg.Terminal.Scrollback,
		ShellIntegration: a.cfg.Terminal.ShellIntegrationOn(),
		OnExit:           wrapped,
	})
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// newTerminalTab starts a new terminal session and selects it. When focus is
// true the Terminal panel tab is shown and focused.
func (a *App) newTerminalTab(focus bool) *termTab {
	tab := &termTab{number: a.termSeq + 1}
	sess, err := a.startTerminalSession(80, 24, func(err error) {
		a.onTerminalExit(tab, err)
	})
	if err != nil {
		a.toast("Cannot start terminal: "+err.Error(), toastError)
		return nil
	}
	tab.sess = sess
	a.termSeq++
	a.termTabs = append(a.termTabs, tab)
	a.termActive = len(a.termTabs) - 1
	a.termClearSelection()
	if focus {
		a.panelVisible = true
		a.panelTab = panelTerminal
		a.focus = focusPanel
		a.comp = nil
		a.hover = nil
	}
	return tab
}

// onTerminalExit marks a terminal tab exited (called on the UI goroutine).
func (a *App) onTerminalExit(tab *termTab, err error) {
	if tab == nil {
		return
	}
	found := false
	for _, t := range a.termTabs {
		if t == tab {
			found = true
			break
		}
	}
	if !found {
		return
	}
	tab.exited = true
	tab.exitErr = err
	if a.termSel != nil && a.termSel.tab == tab {
		a.termClearSelection()
	}
	a.toast(tab.label()+" exited", toastInfo)
}

// restartTerminalTab starts a fresh session in an exited terminal tab.
func (a *App) restartTerminalTab(tab *termTab) {
	if tab == nil {
		return
	}
	cols, rows := tab.lastCols, tab.lastRows
	if cols < 2 {
		cols = 80
	}
	if rows < 1 {
		rows = 24
	}
	newTabSess, err := a.startTerminalSession(cols, rows, func(err error) {
		a.onTerminalExit(tab, err)
	})
	if err != nil {
		a.toast("Cannot restart terminal: "+err.Error(), toastError)
		return
	}
	if tab.sess != nil {
		_ = tab.sess.Close()
	}
	tab.sess = newTabSess
	tab.exited = false
	tab.exitErr = nil
	a.termClearSelection()
}

// closeTerminalTab stops and removes the terminal tab at index.
func (a *App) closeTerminalTab(idx int) {
	if idx < 0 || idx >= len(a.termTabs) {
		return
	}
	tab := a.termTabs[idx]
	if a.termSel != nil && a.termSel.tab == tab {
		a.termClearSelection()
	}
	if tab.sess != nil {
		_ = tab.sess.Close()
	}
	a.termTabs = append(a.termTabs[:idx], a.termTabs[idx+1:]...)
	if a.termActive >= len(a.termTabs) {
		a.termActive = max(0, len(a.termTabs)-1)
	}
}

// closeAllTerminals stops every terminal session shown in the panel.
func (a *App) closeAllTerminals() {
	a.termClearSelection()
	for _, tab := range a.termTabs {
		if tab.sess != nil {
			_ = tab.sess.Close()
		}
	}
	a.termTabs = nil
	a.termActive = 0
	a.termSelecting = false
	a.toast("Closed all terminal sessions", toastInfo)
}

// ensureTerminal makes sure at least one terminal tab exists and returns it.
func (a *App) ensureTerminal() *termTab {
	if len(a.termTabs) == 0 {
		return a.newTerminalTab(false)
	}
	if t := a.activeTerm(); t != nil {
		return t
	}
	a.termActive = 0
	return a.termTabs[0]
}

// toggleTerminal implements Terminal: Toggle (Ctrl+T): show the terminal panel
// at half height and focus it, or hide it when it is already focused.
func (a *App) toggleTerminal() {
	if a.panelVisible && a.panelTab == panelTerminal && a.focus == focusPanel {
		a.panelVisible = false
		a.panelFullscreen = false
		a.focus = focusEditor
		return
	}
	if a.ensureTerminal() == nil {
		return
	}
	a.panelVisible = true
	a.panelTab = panelTerminal
	a.panelFullscreen = false
	a.focus = focusPanel
	a.comp = nil
	a.hover = nil
}

// toggleTerminalFullscreen implements Terminal: Toggle Fullscreen (Alt+T).
func (a *App) toggleTerminalFullscreen() {
	if a.panelVisible && a.panelTab == panelTerminal && a.focus == focusPanel && a.panelFullscreen {
		a.panelVisible = false
		a.panelFullscreen = false
		a.focus = focusEditor
		return
	}
	if a.ensureTerminal() == nil {
		return
	}
	a.panelVisible = true
	a.panelTab = panelTerminal
	a.panelFullscreen = true
	a.focus = focusPanel
	a.comp = nil
	a.hover = nil
}

// renameTerminalPrompt asks for a custom name for the active terminal tab.
func (a *App) renameTerminalPrompt() {
	tab := a.activeTerm()
	if tab == nil {
		a.toast("No terminal session to rename", toastInfo)
		return
	}
	a.openInput("Rename Terminal", tab.name, func(in string) {
		in = strings.TrimSpace(in)
		if in == "" {
			tab.name = ""
		} else {
			tab.name = in
		}
		a.toast("Terminal renamed to "+tab.label(), toastInfo)
	})
}

// panelHeightFor computes the panel height in rows for a body of bodyH rows.
func (a *App) panelHeightFor(bodyH int) int {
	if bodyH < 8 {
		return 0
	}
	if a.panelFullscreen {
		return bodyH
	}
	maxH := max(4, bodyH-2)
	if a.panelHeight > 0 {
		return clampInt(a.panelHeight, 4, maxH)
	}
	if a.panelTab == panelTerminal && len(a.termTabs) > 0 {
		// Terminal toggles at half screen height.
		return clampInt(max(bodyH/2, 8), 6, maxH)
	}
	return min(8, max(4, bodyH/3))
}

// adjustPanelHeight grows (positive) or shrinks the panel by delta rows when
// docked to the bottom, or by 2*delta columns when docked to the right.
func (a *App) adjustPanelHeight(delta int) {
	if !a.panelVisible {
		return
	}
	if a.panelDock == "right" {
		avail := a.geom.panelRect.W + a.geom.editorW
		if avail <= 0 {
			avail = a.w
		}
		cur := a.geom.panelRect.W
		if cur <= 0 {
			cur = a.panelWidthFor(max(48, avail))
		}
		maxW := max(24, avail-20)
		a.panelFullscreen = false
		a.panelWidth = clampInt(cur+delta*2, 24, maxW)
		a.saveState()
		return
	}
	bodyH := a.geom.fullBodyH
	if bodyH < 8 {
		bodyH = max(8, a.h-4)
	}
	cur := a.geom.panelRect.H
	if cur <= 0 {
		cur = a.panelHeightFor(bodyH)
	}
	maxH := max(4, bodyH-2)
	a.panelFullscreen = false
	if cur >= bodyH {
		cur = maxH
	}
	a.panelHeight = clampInt(cur+delta, 4, maxH)
	a.saveState()
}

// termPalette builds the terminal palette from the active theme.
func (a *App) termPalette() terminal.Palette {
	th := a.th
	p := terminal.Palette{
		Ansi:        th.TerminalAnsi,
		Fg:          th.TerminalFg,
		Bg:          th.TerminalBg,
		Cursor:      th.TerminalCursor,
		SelectionBg: th.TerminalSelectionBg,
		SelectionFg: th.TerminalSelectionFg,
	}
	// Guard against an unbuilt theme (zero colours) in tests.
	if p.Bg == 0 && p.Fg == 0 {
		return terminal.DefaultPalette()
	}
	return p
}

// handleTerminalKey forwards a key to the focused terminal session, handling
// terminal-local copy/paste and scrollback shortcuts first.
func (a *App) handleTerminalKey(ev *tcell.EventKey) {
	tab := a.activeTerm()
	if tab == nil || tab.sess == nil {
		return
	}
	mods := ev.Modifiers()
	shift := mods&tcell.ModShift != 0
	ctrl := mods&tcell.ModCtrl != 0
	if shift && ev.Key() == tcell.KeyPgUp {
		rows := tab.lastRows
		if rows < 2 {
			rows = 24
		}
		tab.sess.ScrollLines(-max(1, rows/2))
		return
	}
	if shift && ev.Key() == tcell.KeyPgDn {
		rows := tab.lastRows
		if rows < 2 {
			rows = 24
		}
		tab.sess.ScrollLines(max(1, rows/2))
		return
	}
	if tab.exited {
		if ev.Key() == tcell.KeyEnter {
			a.restartTerminalTab(tab)
		}
		return
	}
	r := ""
	if ev.Key() == tcell.KeyRune {
		r = strings.ToLower(ev.Str())
	}
	isV := ev.Key() == tcell.KeyCtrlV || (ev.Key() == tcell.KeyRune && ctrl && r == "v")
	isC := ev.Key() == tcell.KeyCtrlC || (ev.Key() == tcell.KeyRune && ctrl && r == "c")
	switch {
	case isV && shift:
		a.terminalPaste()
		return
	case isC && shift:
		if a.copyTermSelection() {
			a.termClearSelection()
			return
		}
		return
	case isC && a.termHasSelection():
		a.copyTermSelection()
		a.termClearSelection()
		return
	case isV && a.cfg.Terminal.CtrlVPastesOn():
		a.terminalPaste()
		return
	}
	// Any other key returns to the live view and clears the selection.
	if !tab.sess.AtBottom() {
		tab.sess.ScrollToBottom()
	}
	if a.termSel != nil && a.termSel.tab == tab {
		a.termClearSelection()
	}
	data := tab.sess.EncodeKey(ev)
	if len(data) > 0 {
		tab.sess.WriteInput(string(data))
	}
}

// terminalPaste pastes the clipboard into the active terminal.
func (a *App) terminalPaste() {
	tab := a.activeTerm()
	if tab == nil || tab.sess == nil || tab.exited {
		return
	}
	text := a.readClipboard()
	if text == "" {
		return
	}
	tab.sess.ScrollToBottom()
	tab.sess.Paste(text)
}

// termHasSelection reports whether an active terminal selection exists.
func (a *App) termHasSelection() bool {
	return a.termSel != nil && a.termSel.active && a.termSel.tab != nil
}

// termClearSelection drops the terminal selection.
func (a *App) termClearSelection() {
	a.termSel = nil
	a.termSelecting = false
}

// normalizedTermSelection returns sorted selection coordinates.
func (s *termSelection) normalized() (sL, sC, eL, eC int) {
	sL, sC, eL, eC = s.startLine, s.startCol, s.endLine, s.endCol
	if sL > eL || (sL == eL && sC > eC) {
		sL, sC, eL, eC = eL, eC, sL, sC
	}
	return
}

// termCellSelected reports whether the buffer cell (absLine, col+1) lies in
// the selection; colTest is the cell's left column and width extends it.
func termCellSelected(absLine, col, width int, sel *termSelection) bool {
	if sel == nil || !sel.active {
		return false
	}
	sL, sC, eL, eC := sel.normalized()
	if absLine < sL || absLine > eL {
		return false
	}
	start, end := 0, 1<<30
	if absLine == sL {
		start = sC
	}
	if absLine == eL {
		end = eC
	}
	return col+width-1 >= start && col <= end
}

// termSelectedText extracts the selected text from the active buffer.
func (a *App) termSelectedText() string {
	sel := a.termSel
	if sel == nil || !sel.active || sel.tab == nil || sel.tab.sess == nil {
		return ""
	}
	text := ""
	sel.tab.sess.View(func(v terminal.View) {
		sL, sC, eL, eC := sel.normalized()
		if v.LineCount() == 0 {
			return
		}
		sL = clampInt(sL, 0, v.LineCount()-1)
		eL = clampInt(eL, 0, v.LineCount()-1)
		var b strings.Builder
		for l := sL; l <= eL; l++ {
			line := v.LineAt(l)
			if line == nil {
				continue
			}
			c0, c1 := 0, v.Cols()-1
			if l == sL {
				c0 = clampInt(sC, 0, v.Cols()-1)
			}
			if l == eL {
				c1 = clampInt(eC, 0, v.Cols()-1)
			}
			if c1 < c0 {
				c1 = c0
			}
			b.WriteString(line.TranslateToString(true, c0, c1+1))
			if l < eL {
				if next := v.LineAt(l + 1); next != nil && next.IsWrapped {
					continue
				}
				b.WriteByte('\n')
			}
		}
		text = b.String()
	})
	return text
}

// copyTermSelection copies the selected terminal text to the clipboard. It
// reports whether anything was copied.
func (a *App) copyTermSelection() bool {
	text := a.termSelectedText()
	if text == "" {
		return false
	}
	a.setClipboard(text)
	a.toast("Copied "+itoa(len([]rune(text)))+" chars", toastInfo)
	return true
}

// terminalViewportCell maps a screen cell inside the terminal text area to a
// buffer position (absolute line, column). ok is false outside the area.
func (a *App) terminalViewportCell(mx, my int) (tab *termTab, absLine, col int, ok bool) {
	tab = a.activeTerm()
	if tab == nil || tab.sess == nil {
		return nil, 0, 0, false
	}
	if a.geom.termCols < 1 || a.geom.termRows < 1 {
		return nil, 0, 0, false
	}
	if mx < a.geom.termTextX || my < a.geom.termTextY {
		return nil, 0, 0, false
	}
	col = clampInt(mx-a.geom.termTextX, 0, a.geom.termCols-1)
	row := clampInt(my-a.geom.termTextY, 0, a.geom.termRows-1)
	disp := 0
	tab.sess.View(func(v terminal.View) {
		disp = v.YDisp()
		if disp+row >= v.LineCount() {
			row = max(0, v.LineCount()-1-disp)
		}
	})
	return tab, disp + row, col, true
}

// startTermSelection begins a terminal selection at the mouse position.
func (a *App) startTermSelection(mx, my int) bool {
	tab, line, col, ok := a.terminalViewportCell(mx, my)
	if !ok {
		return false
	}
	a.termSel = &termSelection{tab: tab, startLine: line, startCol: col, endLine: line, endCol: col, active: true}
	a.termSelecting = true
	return true
}

// updateTermSelection extends the active selection to the mouse position.
func (a *App) updateTermSelection(mx, my int) {
	if a.termSel == nil || !a.termSelecting {
		return
	}
	tab, line, col, ok := a.terminalViewportCell(mx, my)
	if !ok || tab != a.termSel.tab {
		return
	}
	a.termSel.endLine, a.termSel.endCol = line, col
}

// scrollTerminalToBar maps a click on the scrollbar track to a scroll
// position (0 = top of the track, 1 = bottom).
func (a *App) scrollTerminalToBar(my int) {
	tab := a.activeTerm()
	if tab == nil || tab.sess == nil {
		return
	}
	r := a.geom.termScrollRect
	if r.H < 2 || my < r.Y || my >= r.Y+r.H {
		return
	}
	frac := float64(my-r.Y) / float64(r.H-1)
	base := 0
	rows := tab.lastRows
	if rows < 1 {
		rows = 1
	}
	tab.sess.View(func(v terminal.View) {
		base = v.YBase()
		rows = v.Rows()
	})
	if base <= 0 {
		return
	}
	tab.sess.ScrollToLine(int(frac*float64(base) + 0.5))
	_ = rows
}

// terminalScrollBy scrolls the active terminal viewport by delta lines.
func (a *App) terminalScrollBy(delta int) {
	tab := a.activeTerm()
	if tab == nil || tab.sess == nil {
		return
	}
	tab.sess.ScrollLines(delta)
}

// closeTerminalCommand closes the active terminal tab (Terminal: Kill).
func (a *App) closeTerminalCommand() {
	if len(a.termTabs) == 0 {
		a.toast("No terminal session to close", toastInfo)
		return
	}
	a.closeTerminalTab(a.termActive)
}

var (
	_ = errors.Is
	_ = io.EOF
	_ = filepath.Base
)
