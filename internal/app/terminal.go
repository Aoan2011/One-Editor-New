package app

import (
	"os"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/terminal"
)

// termTab is one terminal session: shown in the Terminal panel tab strip or
// hosted by an editor tab (Tab.Term). Field geometry is updated whenever the
// session view is painted so mouse hit testing works per tab.
type termTab struct {
	sess     *terminal.Session
	name     string // custom name; falls back to editorName/appName/"Terminal N"
	number   int
	exited   bool
	exitErr  error
	lastCols int
	lastRows int

	// editor terminal / app metadata
	editorTab  *Tab // non-nil when hosted in an editor tab
	cwd        string
	editorName string
	icon       string
	paddingX   *int // per-app horizontal padding override (nil = terminal.padding_x)
	keepOpen   bool
	appName    string
	appKey     string
	launch     terminalLaunch
	closed     bool

	// Viewport geometry from the last paint (text area only).
	textX, textY, textCols, textRows int
	scrollRect                       Rect
}

// terminalLaunch describes how a terminal session is started. Direct
// commands (apps) are launched without a shell; shell launches use the
// terminal.* settings unless useShell overrides them.
type terminalLaunch struct {
	command   string
	args      []string
	cwd       string
	useShell  bool
	shell     string
	shellArgs []string
}

// termTabSpec is the spawn request shared by panel terminals, editor
// terminals and Apps.
type termTabSpec struct {
	launch     terminalLaunch
	editor     bool
	editorName string
	icon       string
	paddingX   *int
	keepOpen   bool
	appName    string
	appKey     string
	cols, rows int
}

func (t *termTab) label() string {
	if t == nil {
		return ""
	}
	if t.name != "" {
		return t.name
	}
	if t.editorName != "" {
		return t.editorName
	}
	if t.appName != "" {
		return t.appName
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

// activeTerm returns the selected panel terminal tab, or nil.
func (a *App) activeTerm() *termTab {
	if a.termActive < 0 || a.termActive >= len(a.termTabs) {
		return nil
	}
	return a.termTabs[a.termActive]
}

// focusedTerm returns the terminal receiving keyboard input: the active panel
// terminal when the panel is focused, or the active editor tab's terminal.
func (a *App) focusedTerm() *termTab {
	switch a.focus {
	case focusPanel:
		return a.activeTerm()
	case focusEditor:
		if t := a.ActiveTab(); t != nil && t.Term != nil {
			return t.Term
		}
	}
	return nil
}

// terminalFocused reports whether keyboard input belongs to a terminal.
func (a *App) terminalFocused() bool {
	if a.focus == focusPanel {
		return a.panelTabKind() == panelTerminal && a.activeTerm() != nil
	}
	if a.focus == focusEditor {
		t := a.ActiveTab()
		return t != nil && t.Term != nil
	}
	return false
}

// termPaddingFor resolves the horizontal padding for one terminal tab.
func (a *App) termPaddingFor(tt *termTab) int {
	pad := a.cfg.Terminal.PaddingX
	if tt != nil && tt.paddingX != nil {
		pad = *tt.paddingX
	}
	if pad < 0 {
		pad = 0
	}
	return pad
}

func dirExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// defaultTerminalCwd returns the workspace root when usable, else the process
// working directory.
func (a *App) defaultTerminalCwd() string {
	if a.root != "" && dirExists(a.root) {
		return a.root
	}
	cwd, _ := os.Getwd()
	return cwd
}

// startTerminalLaunch creates a session for launch using the injected test
// factories or a real PTY-backed process.
func (a *App) startTerminalLaunch(launch terminalLaunch, cols, rows int, onExit func(error)) (*terminal.Session, error) {
	wrapped := func(err error) {
		a.Post(func() { onExit(err) })
	}
	if launch.command != "" {
		cwd := launch.cwd
		if cwd == "" {
			cwd = a.defaultTerminalCwd()
		}
		args := append([]string(nil), launch.args...)
		if a.newAppSession != nil {
			return a.newAppSession(launch.command, args, cwd, cols, rows, wrapped)
		}
		return terminal.New(terminal.Options{
			Command:    launch.command,
			Args:       args,
			Cwd:        cwd,
			Cols:       cols,
			Rows:       rows,
			Scrollback: a.cfg.Terminal.Scrollback,
			OnExit:     wrapped,
		})
	}
	if a.newTermSession != nil {
		return a.newTermSession(cols, rows, wrapped)
	}
	cwd := launch.cwd
	if cwd == "" || !dirExists(cwd) {
		cwd = a.defaultTerminalCwd()
	}
	shell := a.cfg.Terminal.Shell
	args := append([]string(nil), a.cfg.Terminal.Args...)
	integration := a.cfg.Terminal.ShellIntegrationOn()
	if launch.useShell {
		shell = launch.shell
		args = append([]string(nil), launch.shellArgs...)
		integration = false
	}
	return terminal.New(terminal.Options{
		Shell:            shell,
		Args:             args,
		Cwd:              cwd,
		Cols:             cols,
		Rows:             rows,
		Scrollback:       a.cfg.Terminal.Scrollback,
		ShellIntegration: integration,
		OnExit:           wrapped,
	})
}

// startTerminalSession keeps the historical panel-terminal signature.
func (a *App) startTerminalSession(cols, rows int, onExit func(error)) (*terminal.Session, error) {
	return a.startTerminalLaunch(terminalLaunch{cwd: a.defaultTerminalCwd()}, cols, rows, onExit)
}

// spawnTerminal starts one terminal from spec and either appends it to the
// Terminal panel or opens it as an editor terminal tab. It returns the
// termTab and, for editor launches, the hosting Tab.
func (a *App) spawnTerminal(spec termTabSpec, focus bool) (*termTab, *Tab) {
	cols, rows := spec.cols, spec.rows
	if cols < 2 {
		cols = 80
	}
	if rows < 1 {
		rows = 24
	}
	launch := spec.launch
	if launch.cwd == "" {
		launch.cwd = a.defaultTerminalCwd()
	}
	tt := &termTab{
		number:     a.termSeq + 1,
		cwd:        launch.cwd,
		editorName: spec.editorName,
		icon:       spec.icon,
		paddingX:   spec.paddingX,
		keepOpen:   spec.keepOpen,
		appName:    spec.appName,
		appKey:     spec.appKey,
		launch:     launch,
	}
	sess, err := a.startTerminalLaunch(launch, cols, rows, func(err error) {
		a.onTerminalExit(tt, err)
	})
	if err != nil {
		a.toast("Cannot start terminal: "+err.Error(), toastError)
		return nil, nil
	}
	tt.sess = sess
	a.termSeq++
	if spec.editor {
		buf := editor.Scratch()
		tab := &Tab{Buf: buf, Lang: "terminal", Term: tt, lspVersion: -1}
		tt.editorTab = tab
		a.addTab(tab)
		if focus {
			a.focus = focusEditor
		}
		return tt, tab
	}
	a.termTabs = append(a.termTabs, tt)
	a.termActive = len(a.termTabs) - 1
	a.termClearSelection()
	if focus {
		a.panelVisible = true
		if idx := a.panelIndexForKind(panelTerminal); idx >= 0 {
			a.selectPanelTab(idx)
		}
		a.focus = focusPanel
		a.comp = nil
		a.hover = nil
	}
	return tt, nil
}

// newTerminalTab starts a new terminal session in the Terminal panel and
// selects it. When focus is true the Terminal panel tab is shown and focused.
func (a *App) newTerminalTab(focus bool) *termTab {
	tt, _ := a.spawnTerminal(termTabSpec{launch: terminalLaunch{cwd: a.defaultTerminalCwd()}}, focus)
	return tt
}

// newEditorTerminalTab starts "New Terminal in Editor": a normal shell in an
// editor tab. Closing the tab stops the program; when the shell exits the tab
// closes automatically.
func (a *App) newEditorTerminalTab(_ any) *Tab {
	_, tab := a.spawnTerminal(termTabSpec{
		launch: terminalLaunch{cwd: a.defaultTerminalCwd()},
		editor: true,
	}, true)
	return tab
}

// tabStillOpen reports whether tab is in any editor group.
func (a *App) tabStillOpen(tab *Tab) bool {
	if tab == nil {
		return false
	}
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			if t == tab {
				return true
			}
		}
	}
	return false
}

// onTerminalExit marks a terminal tab exited (called on the UI goroutine).
// Editor terminal tabs close automatically when the program exits unless
// keepOpen is set (Apps).
func (a *App) onTerminalExit(tab *termTab, err error) {
	if tab == nil || tab.closed {
		return
	}
	if tab.editorTab != nil {
		if !a.tabStillOpen(tab.editorTab) {
			tab.editorTab = nil
			return
		}
		tab.exited = true
		tab.exitErr = err
		if a.termSel != nil && a.termSel.tab == tab {
			a.termClearSelection()
		}
		if !tab.keepOpen {
			host := tab.editorTab
			// The process is already gone; remove the tab without closing the
			// session again and mark the termTab closed.
			tab.editorTab = nil
			tab.closed = true
			host.Term = nil
			a.removeTabObject(host, false, true)
			a.cancelTermForward()
			return
		}
		a.toast(tab.label()+" exited", toastInfo)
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
	// Panel-location Apps close their terminal tab on exit unless keepOpen is
	// enabled (panel terminals opened directly stay with the exited hint).
	if tab.appName != "" && !tab.keepOpen {
		for i, t := range a.termTabs {
			if t == tab {
				a.termTabs = append(a.termTabs[:i], a.termTabs[i+1:]...)
				if a.termActive >= len(a.termTabs) {
					a.termActive = max(0, len(a.termTabs)-1)
				}
				break
			}
		}
		tab.closed = true
		a.cancelTermForward()
		return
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
	newSess, err := a.startTerminalLaunch(tab.launch, cols, rows, func(err error) {
		a.onTerminalExit(tab, err)
	})
	if err != nil {
		a.toast("Cannot restart terminal: "+err.Error(), toastError)
		return
	}
	if tab.sess != nil {
		old := tab.sess
		tab.sess = nil
		_ = old.Close()
	}
	tab.sess = newSess
	tab.exited = false
	tab.exitErr = nil
	tab.closed = false
	if tab.editorTab != nil {
		tab.editorTab.Term = tab
	}
	// Re-register in the panel list if it was a panel tab.
	if tab.editorTab == nil {
		found := false
		for _, t := range a.termTabs {
			if t == tab {
				found = true
				break
			}
		}
		if !found {
			a.termTabs = append(a.termTabs, tab)
			a.termActive = len(a.termTabs) - 1
		}
	}
	a.termClearSelection()
}

// closeTermTabSession marks tt closed and stops its process. It is idempotent.
func (a *App) closeTermTabSession(tt *termTab) {
	if tt == nil || tt.closed {
		return
	}
	tt.closed = true
	if a.termSel != nil && a.termSel.tab == tt {
		a.termClearSelection()
	}
	if a.termMouseTab == tt {
		a.termMouseDown = false
		a.termMouseTab = nil
	}
	if tt.sess != nil {
		_ = tt.sess.Close()
	}
}

// closeTerminalTab stops and removes the panel terminal tab at index.
func (a *App) closeTerminalTab(idx int) {
	if idx < 0 || idx >= len(a.termTabs) {
		return
	}
	tab := a.termTabs[idx]
	a.cancelTermForward()
	a.closeTermTabSession(tab)
	a.termTabs = append(a.termTabs[:idx], a.termTabs[idx+1:]...)
	if a.termActive >= len(a.termTabs) {
		a.termActive = max(0, len(a.termTabs)-1)
	}
}

// closeAllTerminals stops every panel terminal session. Editor terminal tabs
// are not affected (Terminal: Close All closes panel terminals only).
func (a *App) closeAllTerminals() {
	a.termClearSelection()
	a.cancelTermForward()
	for _, tab := range a.termTabs {
		a.closeTermTabSession(tab)
	}
	a.termTabs = nil
	a.termActive = 0
	a.termSelecting = false
	a.toast("Closed all terminal sessions", toastInfo)
}

// ensureTerminal makes sure at least one panel terminal tab exists and
// returns it.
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
	if a.panelVisible && a.panelTabKind() == panelTerminal && a.focus == focusPanel {
		a.panelVisible = false
		a.panelFullscreen = false
		a.focus = focusEditor
		a.cancelTermForward()
		return
	}
	if a.ensureTerminal() == nil {
		return
	}
	a.panelVisible = true
	if idx := a.panelIndexForKind(panelTerminal); idx >= 0 {
		a.selectPanelTab(idx)
	}
	a.panelFullscreen = false
	a.focus = focusPanel
	a.comp = nil
	a.hover = nil
}

// toggleTerminalFullscreen implements Terminal: Toggle Fullscreen (Alt+T).
func (a *App) toggleTerminalFullscreen() {
	if a.panelVisible && a.panelTabKind() == panelTerminal && a.focus == focusPanel && a.panelFullscreen {
		a.panelVisible = false
		a.panelFullscreen = false
		a.focus = focusEditor
		a.cancelTermForward()
		return
	}
	if a.ensureTerminal() == nil {
		return
	}
	a.panelVisible = true
	if idx := a.panelIndexForKind(panelTerminal); idx >= 0 {
		a.selectPanelTab(idx)
	}
	a.panelFullscreen = true
	a.focus = focusPanel
	a.comp = nil
	a.hover = nil
}

// renameTerminalPrompt asks for a custom name for the focused terminal tab
// (editor terminal tab first, otherwise the panel's active terminal).
func (a *App) renameTerminalPrompt() {
	tab := a.focusedTerm()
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
	if a.panelTabKind() == panelTerminal && (len(a.termTabs) > 0 || a.hasEditorTerminal()) {
		// Terminal toggles at half screen height.
		return clampInt(max(bodyH/2, 8), 6, maxH)
	}
	return min(8, max(4, bodyH/3))
}

// hasEditorTerminal reports whether any open tab hosts a terminal.
func (a *App) hasEditorTerminal() bool {
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			if t != nil && t.Term != nil {
				return true
			}
		}
	}
	return false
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
	tab := a.focusedTerm()
	if tab == nil || tab.sess == nil {
		return
	}
	mods := ev.Modifiers()
	shift := mods&tcell.ModShift != 0
	ctrl := mods&tcell.ModCtrl != 0
	meta := mods&tcell.ModMeta != 0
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
	keyCtrlV := ev.Key() == tcell.KeyCtrlV || (ev.Key() == tcell.KeyRune && ctrl && r == "v")
	keyCtrlC := ev.Key() == tcell.KeyCtrlC || (ev.Key() == tcell.KeyRune && ctrl && r == "c")
	superLocal := a.cfg.ModifierSuper()
	keySuperV := superLocal && ev.Key() == tcell.KeyRune && meta && r == "v"
	keySuperC := superLocal && ev.Key() == tcell.KeyRune && meta && r == "c"
	isV := keyCtrlV || keySuperV
	isC := keyCtrlC || keySuperC
	switch {
	case isV && shift:
		a.termClearSelection()
		a.terminalPaste()
		return
	case isV && (keySuperV || a.cfg.Terminal.CtrlVPastesOn()):
		a.termClearSelection()
		a.terminalPaste()
		return
	case isC && shift:
		if a.copyTermSelection() {
			a.termClearSelection()
		}
		return
	case isC && (keySuperC || a.termHasSelection()):
		// Ctrl+C with a selection copies; Super+C without a selection does
		// nothing (it never sends an interrupt).
		if a.termHasSelection() {
			a.copyTermSelection()
			a.termClearSelection()
		}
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

// terminalPaste pastes the clipboard into the focused terminal.
func (a *App) terminalPaste() {
	tab := a.focusedTerm()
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

// termHasSelection reports whether a terminal selection exists.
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

// termSelectedText extracts the selected text from the selected buffer.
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

// terminalCellFor maps a screen cell inside tab's text area to a buffer
// position (absolute line, column). ok is false outside the area.
func terminalCellFor(tab *termTab, mx, my int) (absLine, col int, ok bool) {
	if tab == nil || tab.sess == nil || tab.textCols < 1 || tab.textRows < 1 {
		return 0, 0, false
	}
	if mx < tab.textX || my < tab.textY || mx >= tab.textX+tab.textCols || my >= tab.textY+tab.textRows {
		return 0, 0, false
	}
	col = mx - tab.textX
	row := my - tab.textY
	disp := 0
	tab.sess.View(func(v terminal.View) {
		disp = v.YDisp()
		if disp+row >= v.LineCount() {
			row = max(0, v.LineCount()-1-disp)
		}
	})
	return disp + row, col, true
}

// terminalViewportCell maps a screen cell inside the focused terminal text
// area to a buffer position (absolute line, column). ok is false outside.
func (a *App) terminalViewportCell(mx, my int) (tab *termTab, absLine, col int, ok bool) {
	tab = a.focusedTerm()
	if tab == nil {
		return nil, 0, 0, false
	}
	absLine, col, ok = terminalCellFor(tab, mx, my)
	if !ok {
		return nil, 0, 0, false
	}
	return tab, absLine, col, true
}

// startTermSelection begins a terminal selection at the mouse position.
func (a *App) startTermSelection(mx, my int) bool {
	return a.startTermSelectionFor(a.focusedTerm(), mx, my)
}

// startTermSelectionFor begins a terminal selection in a specific tab.
func (a *App) startTermSelectionFor(tab *termTab, mx, my int) bool {
	line, col, ok := terminalCellFor(tab, mx, my)
	if !ok {
		return false
	}
	a.termSel = &termSelection{tab: tab, startLine: line, startCol: col, endLine: line, endCol: col, active: true}
	a.termSelecting = true
	return true
}

// updateTermSelection extends the active selection to the mouse position.
func (a *App) updateTermSelection(mx, my int) {
	if a.termSel == nil || !a.termSelecting || a.termSel.tab == nil {
		return
	}
	line, col, ok := terminalCellFor(a.termSel.tab, mx, my)
	if !ok {
		return
	}
	a.termSel.endLine, a.termSel.endCol = line, col
}

// scrollTerminalToBar maps a click on the scrollbar track to a scroll position
// (0 = top of the track, 1 = bottom).
func (a *App) scrollTerminalToBar(my int) {
	tab := a.focusedTerm()
	if tab == nil || tab.sess == nil {
		return
	}
	r := tab.scrollRect
	if r.H < 2 {
		r = a.geom.termScrollRect
	}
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

// terminalScrollBy scrolls the focused terminal viewport by delta lines.
func (a *App) terminalScrollBy(delta int) {
	tab := a.focusedTerm()
	if tab == nil || tab.sess == nil {
		return
	}
	tab.sess.ScrollLines(delta)
}

// closeTerminalCommand closes the focused terminal tab (Terminal: Kill).
func (a *App) closeTerminalCommand() {
	if a.focus == focusEditor {
		if t := a.ActiveTab(); t != nil && t.Term != nil {
			a.cancelTermForward()
			a.removeTabObject(t, true, true)
			return
		}
	}
	if len(a.termTabs) == 0 {
		a.toast("No terminal session to close", toastInfo)
		return
	}
	a.closeTerminalTab(a.termActive)
}
