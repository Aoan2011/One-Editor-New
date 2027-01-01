package app

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/langtools"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

const (
	langToolsModeLSP        = "lsp"
	langToolsModeFormatters = "formatters"
	langToolsModeDebug      = "debug"
)

// langToolsRow is one visible entry in the Language Tools sidebar.
type langToolsRow struct {
	Mode        string
	ID          string
	Name        string
	Description string
	Command     string
	InstallURL  string
	Languages   []string
	Extensions  []string
	RootMarkers []string
	Enabled     bool
	Detected    bool
	AdapterType string
	DebugConfig config.DebugAdapterConfig
}

// langToolsMode normalizes the active Language Tools catalog mode.
func (a *App) langToolsMode() string {
	switch a.langToolsCatalogMode {
	case langToolsModeFormatters, langToolsModeDebug, langToolsModeLSP:
		return a.langToolsCatalogMode
	default:
		return langToolsModeLSP
	}
}

func commandExecutable(cmd string) string {
	parts := strings.Fields(strings.TrimSpace(cmd))
	if len(parts) == 0 {
		return ""
	}
	return parts[0]
}

func commandBase(cmd string) string {
	exe := commandExecutable(cmd)
	if exe == "" {
		return ""
	}
	return strings.ToLower(filepath.Base(exe))
}

// langToolDetected reports whether an executable exists on PATH, caching
// results until Language Tools is rescanned or Refresh is invoked.
func (a *App) langToolDetected(cmd string) bool {
	bin := commandExecutable(cmd)
	if bin == "" {
		return false
	}
	if a.langToolsDetected == nil {
		a.langToolsDetected = map[string]bool{}
	}
	if ok, found := a.langToolsDetected[bin]; found {
		return ok
	}
	look := a.langToolsLookPath
	if look == nil {
		look = exec.LookPath
	}
	_, err := look(bin)
	found := err == nil
	a.langToolsDetected[bin] = found
	return found
}

func (a *App) rescanLanguageTools() {
	a.langToolsDetected = map[string]bool{}
	a.toast("Language Tools: PATH rescanned", toastInfo)
}

// langToolsServerEnabled reports whether a catalog server is enabled either
// through an explicit lspServers entry (same id) or through a legacy lsp map
// entry with the same command for one of its languages.
func (a *App) langToolsServerEnabled(s langtools.Server) bool {
	for _, spec := range a.cfg.LSPServers {
		if spec.ID == s.ID {
			return true
		}
	}
	want := commandBase(s.Command)
	if want == "" {
		return false
	}
	for _, lang := range s.LanguageIDs() {
		if commandBase(a.cfg.LSP[lang]) == want {
			return true
		}
	}
	return false
}

// langToolsRows returns the catalog rows for the active mode with live
// enabled/detection state.
func (a *App) langToolsRows() []langToolsRow {
	switch a.langToolsMode() {
	case langToolsModeFormatters:
		tools := langtools.Formatters()
		out := make([]langToolsRow, 0, len(tools))
		for _, t := range tools {
			out = append(out, langToolsRow{
				Mode: langToolsModeFormatters, ID: t.ID, Name: t.Name, Description: t.Description,
				Command: t.Command, InstallURL: t.InstallURL,
				Languages: append([]string(nil), t.Languages...),
				Detected:  a.langToolDetected(t.Command),
			})
		}
		return out
	case langToolsModeDebug:
		tools := langtools.DebugAdapters()
		out := make([]langToolsRow, 0, len(tools))
		for _, t := range tools {
			cfg := t.ToDebugConfig()
			row := langToolsRow{
				Mode: langToolsModeDebug, ID: t.ID, Name: t.Name, Description: t.Description,
				Command: t.Command, InstallURL: t.InstallURL,
				Languages:   append([]string(nil), t.Languages...),
				Detected:    a.langToolDetected(t.Command),
				AdapterType: t.AdapterType, DebugConfig: cfg,
			}
			if row.AdapterType == "" {
				row.AdapterType = t.ID
			}
			row.Enabled = a.debugAdapterEnabledKey(row.AdapterType)
			out = append(out, row)
		}
		return out
	default:
		servers := langtools.Servers()
		out := make([]langToolsRow, 0, len(servers))
		for _, s := range servers {
			out = append(out, langToolsRow{
				Mode: langToolsModeLSP, ID: s.ID, Name: s.Name, Description: s.Description,
				Command: s.Command, InstallURL: s.InstallURL,
				Languages:   s.LanguageIDs(),
				Extensions:  s.Extensions(""),
				RootMarkers: append([]string(nil), s.RootMarkers...),
				Enabled:     a.langToolsServerEnabled(s),
				Detected:    a.langToolDetected(s.Command),
			})
		}
		return out
	}
}

func (a *App) langToolsCount() int { return len(a.langToolsRows()) }

// showLanguageTools opens the Language Tools sidebar in mode (lsp, formatters
// or debug adapters).
func (a *App) showLanguageTools(mode string) {
	switch mode {
	case langToolsModeFormatters, langToolsModeDebug, langToolsModeLSP:
		a.langToolsCatalogMode = mode
	default:
		a.langToolsCatalogMode = langToolsModeLSP
	}
	a.showSidebarView(sidebarLanguageTools)
	a.focus = focusExplorer
}

// resetLanguageServersForLang closes every running server for lang and clears
// its starting/failed/crash state, then reopens servers for live tabs using
// the current configuration.
func (a *App) resetLanguageServersForLang(lang string) {
	if lang == "" {
		return
	}
	a.lspMgr.ensure()
	prefix := lang + "\x00"
	var ids []string
	for id := range a.lspMgr.instances[lang] {
		ids = append(ids, id)
	}
	for _, id := range ids {
		a.retireServer(lang, id)
	}
	if cl := a.lspMgr.clients[lang]; cl != nil {
		cl.Close()
		delete(a.lspMgr.clients, lang)
	}
	for key := range a.lspMgr.startingKeys {
		if strings.HasPrefix(key, prefix) {
			delete(a.lspMgr.startingKeys, key)
		}
	}
	for key := range a.lspMgr.failedKeys {
		if strings.HasPrefix(key, prefix) {
			delete(a.lspMgr.failedKeys, key)
		}
	}
	for key := range a.lspMgr.crashes {
		if strings.HasPrefix(key, prefix) {
			delete(a.lspMgr.crashes, key)
		}
	}
	for key := range a.lspMgr.notifiedMissing {
		if strings.HasPrefix(key, prefix) {
			delete(a.lspMgr.notifiedMissing, key)
		}
	}
	delete(a.lspMgr.failed, lang)
	delete(a.lspMgr.starting, lang)
	a.lspOpenTabsForLang(lang)
}

// toggleLanguageToolServer enables or disables one catalog LSP server. Enabling
// writes an explicit lspServers entry (with languages, rootMarkers,
// initializationOptions, settings and inlayHints) and blanks matching legacy
// lsp entries so the server is not started twice. Disabling removes the
// explicit entry and blanks matching legacy entries. Settings are saved to
// settings.json and running servers for the affected languages are restarted.
func (a *App) toggleLanguageToolServer(id string) bool {
	s, ok := langtools.Find(id)
	if !ok {
		return false
	}
	enable := !a.langToolsServerEnabled(s)
	want := commandBase(s.Command)
	switch {
	case enable:
		filtered := a.cfg.LSPServers[:0]
		for _, spec := range a.cfg.LSPServers {
			if spec.ID != s.ID {
				filtered = append(filtered, spec)
			}
		}
		a.cfg.LSPServers = append(filtered, s.ToConfig())
		if a.cfg.LSP == nil {
			a.cfg.LSP = map[string]string{}
		}
		for _, lang := range s.LanguageIDs() {
			if cur, exists := a.cfg.LSP[lang]; exists && commandBase(cur) == want {
				a.cfg.LSP[lang] = ""
			}
		}
	default:
		filtered := a.cfg.LSPServers[:0]
		for _, spec := range a.cfg.LSPServers {
			if spec.ID != s.ID {
				filtered = append(filtered, spec)
			}
		}
		a.cfg.LSPServers = filtered
		if a.cfg.LSP == nil {
			a.cfg.LSP = map[string]string{}
		}
		for _, lang := range s.LanguageIDs() {
			if cur, exists := a.cfg.LSP[lang]; exists && commandBase(cur) == want {
				a.cfg.LSP[lang] = ""
			}
		}
	}
	if len(a.cfg.LSPServers) == 0 {
		a.cfg.LSPServers = nil
	}
	a.saveSettings()
	verb := "enabled"
	if !enable {
		verb = "disabled"
	}
	a.logOutput(outputChannelLSP, "info", "Language Tools: "+verb+" "+s.ID+" ("+s.Command+")")
	a.toast(s.Name+" "+verb, toastInfo)
	for _, lang := range s.LanguageIDs() {
		a.resetLanguageServersForLang(lang)
	}
	a.refreshOutlineIfVisible()
	return true
}

// activateLangToolsRow activates row idx of the active catalog mode.
func (a *App) activateLangToolsRow(idx int) bool {
	rows := a.langToolsRows()
	if idx < 0 || idx >= len(rows) {
		return false
	}
	row := rows[idx]
	if row.Mode == langToolsModeLSP {
		return a.toggleLanguageToolServer(row.ID)
	}
	if row.Mode == langToolsModeDebug {
		return a.toggleDebugAdapter(row.ID)
	}
	if row.Command != "" {
		a.setClipboard(row.Command)
		a.toast(row.Name+": copied command", toastInfo)
	}
	return true
}

// copyLangToolsCommand copies the catalog command line.
func (a *App) copyLangToolsCommand(row langToolsRow) {
	if row.Command == "" {
		return
	}
	a.setClipboard(row.Command)
	a.toast("Copied: "+row.Command, toastInfo)
}

// copyLangToolsInstall copies the install command (or install URL when no
// shell install hint exists).
func (a *App) copyLangToolsInstall(row langToolsRow) {
	hint := langtools.InstallHintForCommand(commandExecutable(row.Command))
	if hint == "" {
		hint = row.InstallURL
	}
	if hint == "" {
		return
	}
	a.setClipboard(hint)
	a.toast("Copied install instructions", toastInfo)
}

// openLangToolsInstallPage opens the catalog install URL in the browser.
func (a *App) openLangToolsInstallPage(row langToolsRow) {
	if row.InstallURL == "" {
		a.toast("No install page for "+row.Name, toastInfo)
		return
	}
	open := a.openURLFunc
	if open == nil {
		open = defaultOpenURL
	}
	if err := open(row.InstallURL); err != nil {
		a.toast("Cannot open install page: "+err.Error(), toastError)
		return
	}
	a.toast("Opened install page for "+row.Name, toastInfo)
}

// drawLanguageToolsPane paints the Language Tools sidebar: catalog tabs
// (LSP / Formatters / Debug), rows with detection/enabled state, and a two-line
// detail footer for the selected entry (command or install link).
func (a *App) drawLanguageToolsPane(c *ui.Canvas, r Rect) {
	th := a.th
	bg := th.SidebarBg.GetBackground()
	if r.H < 1 {
		return
	}
	a.geom.langToolsTabRects = a.geom.langToolsTabRects[:0]
	tabs := []struct {
		mode  string
		label string
	}{
		{langToolsModeLSP, "LSP"},
		{langToolsModeFormatters, "Formatters"},
		{langToolsModeDebug, "Debug"},
	}
	cx := r.X + 1
	for _, tab := range tabs {
		label := " " + tab.label + " "
		w := ui.Width(label)
		st := th.SidebarMuted.Background(bg)
		if a.langToolsMode() == tab.mode {
			st = th.SidebarSelected
		}
		if cx+w > r.X+r.W {
			break
		}
		c.Put(cx, r.Y, w, label, st)
		a.geom.langToolsTabRects = append(a.geom.langToolsTabRects, Rect{X: cx, Y: r.Y, W: w, H: 1})
		cx += w + 1
	}
	if r.H < 2 {
		return
	}
	rows := a.langToolsRows()
	rowsTop := r.Y + 1
	detailLines := 0
	if r.H >= 6 {
		detailLines = 2
	}
	visible := r.H - 1 - detailLines
	if visible < 1 {
		visible = 1
	}
	if len(rows) == 0 {
		a.drawSidebarHint(c, r, rowsTop, "No catalog entries.")
		return
	}
	a.clampSideSel(visible)
	a.geom.sideRowRects = a.geom.sideRowRects[:0]
	for i := 0; i < visible; i++ {
		idx := a.sideScroll + i
		if idx >= len(rows) {
			break
		}
		y := rowsTop + i
		row := rows[idx]
		rect := Rect{X: r.X, Y: y, W: r.W, H: 1}
		a.geom.sideRowRects = append(a.geom.sideRowRects, rect)
		rowBg := bg
		textSt := th.SidebarText.Background(bg)
		muted := th.SidebarMuted.Background(bg)
		if idx == a.sideSel {
			c.Fill(r.X, y, r.W, 1, th.SidebarSelected)
			rowBg = th.SidebarSelected.GetBackground()
			textSt = th.SidebarSelected.Background(rowBg)
			muted = th.SidebarSelectedMute
			if a.focus == focusExplorer {
				c.Set(r.X, y, glyphTabAccent, th.TabAccent.Background(rowBg))
			}
		}
		dot, color := "○", "blue"
		status := "Off"
		switch row.Mode {
		case langToolsModeLSP:
			switch {
			case row.Enabled && row.Detected:
				dot, color, status = "●", "green", "On"
			case row.Enabled && !row.Detected:
				dot, color, status = "◌", "yellow", "On"
			case !row.Enabled && row.Detected:
				dot, color, status = "○", "blue", "Off"
			default:
				dot, color, status = "○", "red", "Off"
			}
		case langToolsModeDebug:
			switch {
			case row.Enabled && row.Detected:
				dot, color, status = "●", "green", "On"
			case row.Enabled && !row.Detected:
				dot, color, status = "◌", "yellow", "On"
			case !row.Enabled && row.Detected:
				dot, color, status = "○", "blue", "Off"
			default:
				dot, color, status = "○", "red", "Off"
			}
		default:
			if row.Detected {
				dot, color, status = "●", "green", "Found"
			} else {
				dot, color, status = "◌", "yellow", "Not found"
			}
		}
		c.Set(r.X+2, y, dot, a.iconStyle(color).Background(rowBg))
		statusW := ui.Width(status)
		c.PutRight(y, r.X+r.W-2, status, muted)
		nameX := r.X + 4
		nameW := max(0, r.X+r.W-2-statusW-1-nameX)
		if nameW > 0 {
			c.Put(nameX, y, nameW, ui.Fit(row.Name, nameW), textSt)
		}
	}
	if detailLines == 2 {
		selIdx := a.sideSel
		y1 := r.Y + r.H - 2
		y2 := r.Y + r.H - 1
		if selIdx >= 0 && selIdx < len(rows) {
			row := rows[selIdx]
			detail := row.Name
			if row.Detected {
				detail += " · detected"
			} else {
				detail += " · Not found"
			}
			if row.Mode == langToolsModeLSP || row.Mode == langToolsModeDebug {
				if row.Enabled {
					detail += " · enabled"
				} else {
					detail += " · disabled"
				}
			}
			c.Put(r.X+2, y1, r.W-3, ui.Fit(detail, r.W-3), th.SidebarMuted.Background(bg))
			second := row.Command
			if !row.Detected && row.InstallURL != "" {
				second = "Install: " + row.InstallURL
			}
			if len(row.Languages) > 0 && row.Detected {
				second = strings.Join(row.Languages, ",") + " · " + row.Command
			}
			c.Put(r.X+2, y2, r.W-3, ui.Fit(second, r.W-3), th.SidebarMuted.Background(bg))
		} else {
			c.PutRight(y2, r.X+r.W-2, " r rescan · Tab switch ", th.SidebarMuted.Background(bg))
		}
	}
}

// handleLangToolsSideKey routes keys while the Language Tools sidebar is
// focused.
func (a *App) handleLangToolsSideKey(ev *tcell.EventKey) bool {
	switch ev.Key() {
	case tcell.KeyEscape:
		a.focus = focusEditor
		return true
	case tcell.KeyUp:
		a.sideSel = max(0, a.sideSel-1)
		return true
	case tcell.KeyDown:
		a.sideSel = min(max(0, a.sideCount()-1), a.sideSel+1)
		return true
	case tcell.KeyPgUp:
		a.sideSel = max(0, a.sideSel-8)
		return true
	case tcell.KeyPgDn:
		a.sideSel = min(max(0, a.sideCount()-1), a.sideSel+8)
		return true
	case tcell.KeyTab:
		a.cycleLangToolsMode(1)
		return true
	case tcell.KeyBacktab:
		a.cycleLangToolsMode(-1)
		return true
	case tcell.KeyEnter:
		a.activateLangToolsRow(a.sideSel)
		return true
	case tcell.KeyRune:
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return false
		}
		switch ev.Str() {
		case "k":
			a.sideSel = max(0, a.sideSel-1)
		case "j":
			a.sideSel = min(max(0, a.sideCount()-1), a.sideSel+1)
		case "r":
			a.rescanLanguageTools()
		case "o", " ":
			a.activateLangToolsRow(a.sideSel)
		case "1":
			a.setLangToolsMode(langToolsModeLSP)
		case "2":
			a.setLangToolsMode(langToolsModeFormatters)
		case "3":
			a.setLangToolsMode(langToolsModeDebug)
		default:
			return false
		}
		return true
	}
	return false
}

func (a *App) setLangToolsMode(mode string) {
	if a.langToolsMode() == mode {
		return
	}
	a.langToolsCatalogMode = mode
	a.sideSel, a.sideScroll = 0, 0
}

func (a *App) cycleLangToolsMode(delta int) {
	order := []string{langToolsModeLSP, langToolsModeFormatters, langToolsModeDebug}
	cur := a.langToolsMode()
	idx := 0
	for i, m := range order {
		if m == cur {
			idx = i
			break
		}
	}
	idx = ((idx+delta)%len(order) + len(order)) % len(order)
	a.setLangToolsMode(order[idx])
}

// openLangToolsRowMenu opens the right-click menu for a Language Tools row.
func (a *App) openLangToolsRowMenu(row langToolsRow, mx, my int) {
	var items []menuItem
	if row.Mode == langToolsModeLSP {
		toggle := "Enable Server"
		if row.Enabled {
			toggle = "Disable Server"
		}
		items = append(items, menuItem{Label: toggle, Run: func() { a.toggleLanguageToolServer(row.ID) }})
		items = append(items, menuItem{Separator: true})
	} else if row.Mode == langToolsModeDebug {
		toggle := "Enable Adapter"
		if row.Enabled {
			toggle = "Disable Adapter"
		}
		items = append(items,
			menuItem{Label: toggle, Run: func() { a.toggleDebugAdapter(row.ID) }},
			menuItem{Label: "Configure launch.json for " + row.AdapterType + "…", Run: func() { a.configureLaunchWithAdapterID(row.ID) }},
			menuItem{Separator: true},
		)
	}
	items = append(items,
		menuItem{Label: "Copy Command", Run: func() { a.copyLangToolsCommand(row) }},
		menuItem{Label: "Copy Install Instructions", Run: func() { a.copyLangToolsInstall(row) }},
		menuItem{Label: "Open Install Page", Run: func() { a.openLangToolsInstallPage(row) }},
		menuItem{Separator: true},
		menuItem{Label: "Rescan PATH", Run: func() { a.rescanLanguageTools() }},
	)
	a.openContextMenu("Language Tools — "+row.Name, items, mx, my)
}

// openLangToolsPaneMenu opens the context menu for the Language Tools pane
// background/tabs.
func (a *App) openLangToolsPaneMenu(mx, my int) {
	items := []menuItem{
		{Label: "Language Servers (LSP)", Radio: true, Checked: a.langToolsMode() == langToolsModeLSP, Run: func() { a.setLangToolsMode(langToolsModeLSP) }},
		{Label: "Formatters", Radio: true, Checked: a.langToolsMode() == langToolsModeFormatters, Run: func() { a.setLangToolsMode(langToolsModeFormatters) }},
		{Label: "Debug Adapters", Radio: true, Checked: a.langToolsMode() == langToolsModeDebug, Run: func() { a.setLangToolsMode(langToolsModeDebug) }},
		{Separator: true},
		{Label: "Rescan PATH", Run: func() { a.rescanLanguageTools() }},
		{Label: "Restart Language Server…", Run: func() { a.runCommand("lsp.restartServer") }},
		{Label: "Show Language Server Log", Run: func() { a.openLSPOutput() }},
	}
	a.openContextMenu("Language Tools", items, mx, my)
}

// openOutlineRowMenu opens the right-click menu for an Outline symbol row.
func (a *App) openOutlineRowMenu(row outlineRow, mx, my int) {
	if row.Node == nil {
		a.openOutlinePaneMenu(mx, my)
		return
	}
	node := row.Node
	label := node.Name
	if len(label) > 24 {
		label = label[:24] + "…"
	}
	var items []menuItem
	items = append(items, menuItem{Label: "Go to Symbol", Run: func() { a.jumpToOutlineNode(node) }})
	if row.HasChildren {
		fold := "Collapse Children"
		if row.Collapsed {
			fold = "Expand Children"
		}
		items = append(items, menuItem{Label: fold, Run: func() {
			rows := a.outlineVisibleRows()
			if a.sideSel >= 0 && a.sideSel < len(rows) && rows[a.sideSel].Key == row.Key {
				a.toggleOutlineRow(a.sideSel)
			}
		}})
	}
	items = append(items,
		menuItem{Label: "Copy Symbol Name", Run: func() {
			a.setClipboard(node.Name)
			a.toast("Copied symbol name: "+node.Name, toastInfo)
		}},
		menuItem{Separator: true},
		menuItem{Label: "Go to Symbol…", Run: func() { a.openOutlinePalette() }},
		menuItem{Label: "Refresh Outline", Run: func() { a.requestOutline(a.ActiveTab(), true) }},
	)
	a.openContextMenu("Outline — "+label, items, mx, my)
}

// openOutlinePaneMenu opens the Outline sidebar background/title context menu.
func (a *App) openOutlinePaneMenu(mx, my int) {
	items := []menuItem{
		{Label: "Go to Symbol…", Run: func() { a.openOutlinePalette() }},
		{Label: "Refresh Outline", Run: func() { a.requestOutline(a.ActiveTab(), true) }},
		{Separator: true},
		{Label: "Collapse All", Run: func() { a.collapseOutlineAll() }},
		{Label: "Expand All", Run: func() { a.expandOutlineAll() }},
	}
	a.openContextMenu("Outline", items, mx, my)
}

// langToolsStatusSummary returns a short status string for terminals and
// tests, e.g. "lsp 30 (4 enabled, 2 detected)".
func (a *App) langToolsStatusSummary() string {
	rows := a.langToolsRows()
	enabled, detected := 0, 0
	for _, r := range rows {
		if r.Enabled {
			enabled++
		}
		if r.Detected {
			detected++
		}
	}
	return fmt.Sprintf("%s %d (%d enabled, %d detected)", a.langToolsMode(), len(rows), enabled, detected)
}
