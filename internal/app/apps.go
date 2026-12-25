package app

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/terminal"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

const glyphApps = "\uf0ae"

// appIconGlyph returns the configured glyph for an app or the default Apps
// icon.
func appIconGlyph(app config.AppConfig) string {
	if strings.TrimSpace(app.Icon) != "" {
		return app.Icon
	}
	return glyphApps
}

// appUsesFile reports whether the app resolves {file} in its arguments or
// working directory; such apps get one terminal per file.
func appUsesFile(app config.AppConfig) bool {
	if strings.Contains(app.Cwd, "{file}") || strings.Contains(app.Command, "{file}") {
		return true
	}
	for _, a := range app.Args {
		if strings.Contains(a, "{file}") {
			return true
		}
	}
	return false
}

// filteredApps returns the configured applications matching the Apps sidebar
// search query (case-insensitive name substring).
func (a *App) filteredApps() []config.AppConfig {
	q := strings.ToLower(strings.TrimSpace(a.appsQuery))
	if q == "" {
		return a.cfg.Applications
	}
	out := make([]config.AppConfig, 0, len(a.cfg.Applications))
	for _, app := range a.cfg.Applications {
		if strings.Contains(strings.ToLower(app.Name), q) {
			out = append(out, app)
		}
	}
	return out
}

func (a *App) clampAppsSel() {
	n := len(a.filteredApps())
	if n <= 0 {
		a.sideSel, a.sideScroll = 0, 0
		return
	}
	a.sideSel = clampInt(a.sideSel, 0, n-1)
	if a.sideSel < a.sideScroll {
		a.sideScroll = a.sideSel
	}
}

// currentAppFilePath resolves the file used by Apps palette commands and "Open
// Current File With…": the active saved file tab, or the last file tab when an
// app/terminal tab is in front. An untitled active document resolves to no
// file.
func (a *App) currentAppFilePath() (string, bool) {
	t := a.ActiveTab()
	if t != nil && t.Term == nil {
		if t.Buf != nil && t.Buf.Doc.Path != "" {
			return t.Buf.Doc.Path, true
		}
		return "", false
	}
	if a.lastFileTab != nil && a.tabStillOpen(a.lastFileTab) && a.lastFileTab.Buf != nil && a.lastFileTab.Buf.Doc.Path != "" {
		return a.lastFileTab.Buf.Doc.Path, true
	}
	for _, g := range a.groups {
		for _, cand := range g.Tabs {
			if cand != nil && cand.Term == nil && cand.Buf != nil && cand.Buf.Doc.Path != "" {
				return cand.Buf.Doc.Path, true
			}
		}
	}
	return "", false
}

// appLaunchPlan is a fully resolved app launch (placeholders expanded).
type appLaunchPlan struct {
	launch   terminalLaunch
	editor   bool
	key      string
	filePath string
}

// resolveAppLaunch expands {file}/{dir}/{workspace} placeholders for app,
// determines the working directory and dedupe key, and validates the launch.
func (a *App) resolveAppLaunch(app config.AppConfig, clickedPath string, fromOpenWith bool) (appLaunchPlan, error) {
	workspace := a.root
	filePath := strings.TrimSpace(clickedPath)
	if filePath != "" {
		if abs, err := filepath.Abs(filePath); err == nil {
			filePath = abs
		}
		if idx, _, ok := a.rootForPath(filePath); ok {
			if roots := a.workspaceRoots(); idx >= 0 && idx < len(roots) {
				workspace = roots[idx]
			}
		}
	} else if p, ok := a.currentAppFilePath(); ok && p != "" {
		filePath = p
	}
	if workspace == "" {
		workspace, _ = os.Getwd()
	}
	dir := workspace
	if filePath != "" {
		if fi, err := os.Stat(filePath); err == nil && fi.IsDir() {
			dir = filePath
		} else {
			dir = filepath.Dir(filePath)
		}
	}
	repl := func(s string) string {
		s = strings.ReplaceAll(s, "{file}", filePath)
		s = strings.ReplaceAll(s, "{dir}", dir)
		s = strings.ReplaceAll(s, "{workspace}", workspace)
		return s
	}
	args := make([]string, 0, len(app.Args))
	for _, arg := range app.Args {
		if strings.Contains(arg, "{file}") && filePath == "" {
			// Entries that need a file are omitted when none can be resolved;
			// static arguments keep their order.
			continue
		}
		args = append(args, repl(arg))
	}
	cwd := workspace
	if raw := strings.TrimSpace(app.Cwd); raw != "" {
		if strings.Contains(raw, "{file}") && filePath == "" {
			cwd = workspace
		} else {
			cwd = repl(raw)
		}
	}
	absCwd, err := filepath.Abs(cwd)
	if err != nil {
		return appLaunchPlan{}, err
	}
	if fi, err := os.Stat(absCwd); err != nil || !fi.IsDir() {
		return appLaunchPlan{}, errors.New("working directory not found: " + absCwd)
	}
	key := "app:" + app.Name
	if fromOpenWith || appUsesFile(app) {
		key += ":" + filePath
	}
	return appLaunchPlan{
		launch:   terminalLaunch{command: app.Command, args: args, cwd: absCwd},
		editor:   app.LocationOrDefault() == "editor",
		key:      key,
		filePath: filePath,
	}, nil
}

// findRunningAppTerminal returns a live terminal for key (panel or editor) so
// launching a running app focuses it instead of starting another copy.
func (a *App) findRunningAppTerminal(key string) *termTab {
	if key == "" {
		return nil
	}
	live := func(tt *termTab) bool {
		return tt != nil && tt.appKey == key && tt.sess != nil && !tt.exited && !tt.closed
	}
	for _, tt := range a.termTabs {
		if live(tt) {
			return tt
		}
	}
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			if t != nil && t.Term != nil && live(t.Term) {
				return t.Term
			}
		}
	}
	return nil
}

// focusTerminalTab reveals and focuses an existing terminal (editor tab or
// panel terminal).
func (a *App) focusTerminalTab(tt *termTab) {
	if tt == nil {
		return
	}
	if host := tt.editorTab; host != nil && a.tabStillOpen(host) {
		a.syncGroup()
		for gi, g := range a.groups {
			if idx := indexOfTab(g.Tabs, host); idx >= 0 {
				if gi != a.activeGroup {
					a.switchGroup(gi)
				}
				g = a.groups[a.activeGroup]
				g.Active = idx
				a.tabs = g.Tabs
				a.active = idx
				a.syncGroup()
				a.focus = focusEditor
				a.comp = nil
				a.hover = nil
				a.cancelTermForward()
				return
			}
		}
	}
	for i, t := range a.termTabs {
		if t == tt {
			a.termActive = i
			a.panelVisible = true
			if idx := a.panelIndexForKind(panelTerminal); idx >= 0 {
				a.selectPanelTab(idx)
			}
			a.focus = focusPanel
			a.comp = nil
			a.hover = nil
			a.cancelTermForward()
			return
		}
	}
}

func cloneAppPadding(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	if v < 0 {
		v = 0
	}
	return &v
}

// launchApp starts app (or focuses its running terminal). clickedPath is the
// Explorer / Open With target; empty means resolve the current file. It
// returns the termTab and its editor host tab (nil for panel launches).
func (a *App) launchApp(app config.AppConfig, clickedPath string, fromOpenWith bool) (*termTab, *Tab) {
	plan, err := a.resolveAppLaunch(app, clickedPath, fromOpenWith)
	if err != nil {
		a.toast("Cannot launch "+app.Name+": "+err.Error(), toastError)
		return nil, nil
	}
	if existing := a.findRunningAppTerminal(plan.key); existing != nil {
		a.focusTerminalTab(existing)
		return existing, existing.editorTab
	}
	tt, tab := a.spawnTerminal(termTabSpec{
		launch:     plan.launch,
		editor:     plan.editor,
		editorName: app.Name,
		icon:       appIconGlyph(app),
		paddingX:   cloneAppPadding(app.PaddingX),
		keepOpen:   app.KeepOpenOn(),
		appName:    app.Name,
		appKey:     plan.key,
	}, true)
	if tt != nil {
		a.toast("Launched "+app.Name, toastInfo)
	}
	return tt, tab
}

// runConfiguredApp launches the app configured under name, resolving the
// current file (palette / "App: …" command entry point).
func (a *App) runConfiguredApp(name, clickedPath string) {
	app, ok := a.cfg.FindApp(name)
	if !ok {
		a.toast("App is no longer configured: "+name, toastWarn)
		return
	}
	a.launchApp(app, clickedPath, clickedPath != "")
}

// appCommands returns the dynamic command palette entries for every
// configured app ("App: <command-text>", id apps.run:<name>).
func (a *App) appCommands() []appCommand {
	out := make([]appCommand, 0, len(a.cfg.Applications))
	for _, app := range a.cfg.Applications {
		app := app
		out = append(out, appCommand{
			ID:    "apps.run:" + app.Name,
			Title: app.PaletteLabel(),
			Glyph: appIconGlyph(app),
			Color: "green",
			Run:   func() { a.runConfiguredApp(app.Name, "") },
		})
	}
	return out
}

// --- Apps sidebar ---

func (a *App) runAppByIndex(idx int) {
	apps := a.filteredApps()
	if idx < 0 || idx >= len(apps) {
		return
	}
	a.sideSel = idx
	a.launchApp(apps[idx], "", false)
}

func (a *App) runSelectedApp() {
	apps := a.filteredApps()
	if len(apps) == 0 {
		return
	}
	idx := clampInt(a.sideSel, 0, len(apps)-1)
	a.launchApp(apps[idx], "", false)
}

func (a *App) removeSelectedApp() {
	apps := a.filteredApps()
	if len(apps) == 0 {
		return
	}
	idx := clampInt(a.sideSel, 0, len(apps)-1)
	name := apps[idx].Name
	if err := a.removeAppByName(name); err != nil {
		a.toast("Cannot remove "+name+": "+err.Error(), toastError)
	}
}

// removeAppByName removes the app definition from settings.json (palette
// entry and Explorer Open with submenu disappear immediately). Running
// terminals stay open; on save failure the definition remains available.
func (a *App) removeAppByName(name string) error {
	old := a.cfg.Applications
	idx := -1
	for i, app := range old {
		if app.Name == name {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	next := make([]config.AppConfig, 0, len(old)-1)
	next = append(next, old[:idx]...)
	next = append(next, old[idx+1:]...)
	a.cfg.Applications = next
	if err := config.Save(a.cfg); err != nil {
		a.cfg.Applications = old
		return err
	}
	a.clampAppsSel()
	a.toast("Removed app "+name, toastInfo)
	return nil
}

// promptRemoveApp lets the palette remove any configured app.
func (a *App) promptRemoveApp() {
	if len(a.cfg.Applications) == 0 {
		a.toast("No apps configured", toastInfo)
		return
	}
	items := make([]PaletteItem, 0, len(a.cfg.Applications))
	for _, app := range a.cfg.Applications {
		name := app.Name
		detail := app.Command
		if len(app.Args) > 0 {
			detail += " " + strings.Join(app.Args, " ")
		}
		items = append(items, PaletteItem{
			Label:     name,
			Detail:    detail,
			Icon:      appIconGlyph(app),
			IconColor: "green",
			Run: func() {
				if err := a.removeAppByName(name); err != nil {
					a.toast("Cannot remove "+name+": "+err.Error(), toastError)
				}
			},
		})
	}
	a.openPalette("Remove App", "apps-remove", items)
}

// openAppsRowMenu shows the per-row menu (Run App / Remove App).
func (a *App) openAppsRowMenu(idx, mx, my int) {
	apps := a.filteredApps()
	if idx < 0 || idx >= len(apps) {
		return
	}
	app := apps[idx]
	a.openContextMenu(app.Name, []menuItem{
		{Label: "Run App", Run: func() { a.launchApp(app, "", false) }},
		{Label: "Open Current File With…", Run: a.openCurrentFileWithPicker},
		{Separator: true},
		{Label: "Remove App", Run: func() {
			if err := a.removeAppByName(app.Name); err != nil {
				a.toast("Cannot remove "+app.Name+": "+err.Error(), toastError)
			}
		}},
		{Label: "Add App…", Run: a.openAddAppDialog},
	}, mx, my)
}

// handleAppsSideKey handles keyboard input in the Apps sidebar view, including
// inline search editing.
func (a *App) handleAppsSideKey(ev *tcell.EventKey) {
	if a.appsFilterEditing {
		switch ev.Key() {
		case tcell.KeyEscape:
			a.appsFilterEditing = false
			a.appsQuery = ""
			a.sideSel, a.sideScroll = 0, 0
		case tcell.KeyEnter:
			a.appsFilterEditing = false
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			if rs := []rune(a.appsQuery); len(rs) > 0 {
				a.appsQuery = string(rs[:len(rs)-1])
			}
			a.clampAppsSel()
		case tcell.KeyCtrlU:
			a.appsQuery = ""
			a.clampAppsSel()
		case tcell.KeyRune:
			if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
				return
			}
			a.appsQuery += ev.Str()
			a.clampAppsSel()
		}
		return
	}
	apps := a.filteredApps()
	n := len(apps)
	switch ev.Key() {
	case tcell.KeyEscape:
		a.focus = focusEditor
	case tcell.KeyUp:
		a.sideSel = max(0, a.sideSel-1)
	case tcell.KeyDown:
		a.sideSel = min(max(0, n-1), a.sideSel+1)
	case tcell.KeyPgUp:
		a.sideSel = max(0, a.sideSel-8)
	case tcell.KeyPgDn:
		a.sideSel = min(max(0, n-1), a.sideSel+8)
	case tcell.KeyEnter:
		a.runSelectedApp()
	case tcell.KeyDelete, tcell.KeyBackspace, tcell.KeyBackspace2:
		a.removeSelectedApp()
	case tcell.KeyRune:
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return
		}
		switch ev.Str() {
		case "k":
			a.sideSel = max(0, a.sideSel-1)
		case "j":
			a.sideSel = min(max(0, n-1), a.sideSel+1)
		case "o", " ":
			a.runSelectedApp()
		case "/":
			a.appsFilterEditing = true
		case "a":
			a.openAddAppDialog()
		}
	}
}

// drawAppsPane paints the Apps sidebar view: search field, list of configured
// apps with icons and commands, Add App button in the empty state and a help
// footer.
func (a *App) drawAppsPane(c *ui.Canvas, r Rect) {
	th := a.th
	bg := th.SidebarBg.GetBackground()
	a.geom.appsAddRect = Rect{}
	a.geom.appsSearchRect = Rect{}
	a.geom.sideRowRects = a.geom.sideRowRects[:0]
	if r.H < 1 || r.W < 4 {
		return
	}
	// Search field.
	searchSt := th.SidebarMuted.Background(bg)
	label := " Search apps…"
	if a.appsQuery != "" || a.appsFilterEditing {
		label = " " + a.appsQuery
		if a.appsFilterEditing {
			label += "▏"
		}
		searchSt = th.SidebarText.Background(bg)
	}
	if a.appsFilterEditing {
		c.Fill(r.X+1, r.Y, max(0, r.W-2), 1, th.SidebarSelected)
		searchSt = th.SidebarSelected.Background(th.SidebarSelected.GetBackground())
	}
	c.Put(r.X+2, r.Y, max(0, r.W-4), ui.Fit(label, max(0, r.W-4)), searchSt)
	a.geom.appsSearchRect = Rect{X: r.X + 1, Y: r.Y, W: max(0, r.W-2), H: 1}
	if r.H < 3 {
		return
	}
	if len(a.cfg.Applications) == 0 {
		a.drawSidebarHint(c, r, r.Y+2, "No apps configured.")
		btn := " + Add App "
		bw := ui.Width(btn)
		if bw > r.W-2 {
			btn = ui.Fit("+ Add App", r.W-2)
			bw = ui.Width(btn)
		}
		bx, by := r.X+2, r.Y+4
		if by < r.Y+r.H {
			c.Put(bx, by, bw, btn, th.TabActive)
			a.geom.appsAddRect = Rect{X: bx, Y: by, W: bw, H: 1}
		}
		if r.H > 6 {
			a.drawSidebarHint(c, r, r.Y+6, "Apps open programs in a terminal tab or panel.")
			a.drawSidebarHint(c, r, r.Y+7, "Placeholders: {file} {dir} {workspace}.")
		}
		return
	}
	apps := a.filteredApps()
	rowsTop := r.Y + 2
	visible := max(1, r.H-3)
	a.clampSideSel(visible)
	if len(apps) == 0 {
		a.drawSidebarHint(c, r, rowsTop, `No apps match "`+a.appsQuery+`".`)
		return
	}
	for i := 0; i < visible; i++ {
		idx := a.sideScroll + i
		if idx >= len(apps) {
			break
		}
		y := rowsTop + i
		app := apps[idx]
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
		cx := r.X + 2
		c.Set(cx, y, appIconGlyph(app), a.iconStyle("green").Background(rowBg))
		cx += 2
		// Per-row menu affordance.
		if r.W >= 6 {
			c.Set(r.X+r.W-2, y, "⋮", muted)
		}
		right := r.X + r.W - 3
		if right <= cx {
			continue
		}
		name := app.Name
		c.Put(cx, y, right-cx, ui.Fit(name, right-cx), textSt)
		used := cx + ui.Width(name) + 2
		if used < right {
			detail := app.Command
			if len(app.Args) > 0 {
				detail += " " + strings.Join(app.Args, " ")
			}
			loc := ""
			if app.LocationOrDefault() == "panel" {
				loc = "⇥ "
			}
			c.Put(used, y, right-used, ui.Fit(loc+"· "+detail, right-used), muted)
		}
	}
	if r.H >= 2 {
		c.PutRight(r.Y+r.H-1, r.X+r.W-2, ui.Fit(" Enter run · / filter · Del remove ", r.W-2), th.SidebarMuted.Background(bg))
	}
}

// --- Add App dialog ---

func boolText(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// openAddAppDialog opens the modal Add App form. Open with and Keep open are
// enabled by default; saving appends to settings.json applications[].
func (a *App) openAddAppDialog() {
	d := &formDialog{
		Title:       "Add App",
		Description: "Launch a program from the Apps sidebar, palette (App: …) and Explorer Open with.",
		SubmitLabel: "Add App",
		Fields: []formField{
			{Key: "name", Label: "Name", Kind: formText, Required: true, Placeholder: "lazygit"},
			{Key: "command", Label: "Command", Kind: formText, Required: true, Placeholder: "program name or path"},
			{Key: "args", Label: "Arguments", Kind: formText, Placeholder: "{file} {dir} {workspace}"},
			{Key: "commandText", Label: "Command text", Kind: formText, Placeholder: "palette label (optional)"},
			{Key: "icon", Label: "Icon", Kind: formText, Placeholder: "glyph (optional)"},
			{Key: "cwd", Label: "Directory", Kind: formText, Placeholder: "{workspace}"},
			{Key: "location", Label: "Location", Kind: formEnum, Value: "editor", Options: []string{"editor", "panel"}},
			{Key: "paddingX", Label: "Padding X", Kind: formText, Placeholder: "inherit terminal.padding_x"},
			{Key: "openWith", Label: "Show in Open with", Kind: formBool, Checked: true, Value: "true"},
			{Key: "keepOpen", Label: "Keep open after exit", Kind: formBool, Checked: true, Value: "true"},
		},
	}
	d.OnSubmit = func(v map[string]string) error {
		name := strings.TrimSpace(v["name"])
		command := strings.TrimSpace(v["command"])
		if name == "" || command == "" {
			return errors.New("Name and Command are required")
		}
		if _, exists := a.cfg.FindApp(name); exists {
			return errors.New(`An app named "` + name + `" already exists`)
		}
		var args []string
		if s := strings.TrimSpace(v["args"]); s != "" {
			args = terminal.SplitCommandLine(s)
		}
		app := config.AppConfig{
			Name:        name,
			Command:     command,
			Args:        args,
			CommandText: strings.TrimSpace(v["commandText"]),
			Icon:        strings.TrimSpace(v["icon"]),
			OpenWith:    v["openWith"] == "true",
			Cwd:         strings.TrimSpace(v["cwd"]),
			Location:    v["location"],
			KeepOpen:    appBoolPtr(v["keepOpen"] == "true"),
		}
		if app.Location != "panel" {
			app.Location = "editor"
		}
		if s := strings.TrimSpace(v["paddingX"]); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n < 0 {
				return errors.New("Padding X must be a non-negative integer")
			}
			app.PaddingX = &n
		}
		old := a.cfg.Applications
		next := make([]config.AppConfig, 0, len(old)+1)
		next = append(next, old...)
		next = append(next, app)
		if err := config.Save(configSettingsWithApps(a.cfg, next)); err != nil {
			return errors.New("Cannot save settings: " + err.Error())
		}
		a.cfg.Applications = next
		a.appsFilterEditing = false
		a.appsQuery = ""
		for i, candidate := range a.filteredApps() {
			if candidate.Name == name {
				a.sideSel = i
				break
			}
		}
		a.toast("Added app "+name, toastInfo)
		return nil
	}
	a.openForm(d)
}

// configSettingsWithApps returns a copy of s with Applications replaced (used
// to validate persistence before mutating the live settings).
func configSettingsWithApps(s config.Settings, apps []config.AppConfig) config.Settings {
	out := s
	out.Applications = apps
	return out
}

func appBoolPtr(v bool) *bool { return &v }

// openCurrentFileWithPicker implements File: Open Current File With…: the
// palette lists every configured app by name and launches it against the
// current saved file (or omits {file} arguments when no file is available).
func (a *App) openCurrentFileWithPicker() {
	if len(a.cfg.Applications) == 0 {
		a.toast("No apps configured — add one from the Apps sidebar", toastInfo)
		return
	}
	items := make([]PaletteItem, 0, len(a.cfg.Applications))
	for _, app := range a.cfg.Applications {
		app := app
		detail := app.Command
		if len(app.Args) > 0 {
			detail += " " + strings.Join(app.Args, " ")
		}
		items = append(items, PaletteItem{
			Label:     app.Name,
			Detail:    detail,
			Icon:      appIconGlyph(app),
			IconColor: "green",
			Run:       func() { a.launchApp(app, "", false) },
		})
	}
	title := "Open Current File With"
	if p, ok := a.currentAppFilePath(); ok && p != "" {
		title += " — " + filepath.Base(p)
	}
	a.openPalette(title, "openWith", items)
}

// appOpenWithMenuItems builds the Explorer "Open with" submenu: apps with
// openWith enabled followed by Add App….
func (a *App) appOpenWithMenuItems(clickedPath string) []menuItem {
	var sub []menuItem
	for _, app := range a.cfg.Applications {
		if !app.OpenWith {
			continue
		}
		app := app
		sub = append(sub, menuItem{Label: app.Name, Run: func() { a.launchApp(app, clickedPath, true) }})
	}
	if len(sub) > 0 {
		sub = append(sub, menuItem{Separator: true})
	}
	sub = append(sub, menuItem{Label: "Add App…", Run: a.openAddAppDialog})
	return sub
}
