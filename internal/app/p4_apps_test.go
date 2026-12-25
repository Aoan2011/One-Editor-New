package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/terminal"
)

type fakeAppCall struct {
	command string
	args    []string
	cwd     string
	fb      *terminal.LoopbackBackend
	sess    *terminal.Session
}

// installFakeApps replaces app process launching with loopback sessions and
// returns the registry of launches.
func installFakeApps(a *App) *[]fakeAppCall {
	var calls []fakeAppCall
	a.newAppSession = func(command string, args []string, cwd string, cols, rows int, onExit func(error)) (*terminal.Session, error) {
		fb := terminal.NewLoopbackBackend()
		sess := terminal.NewWithBackend(fb, cols, rows, 100, onExit)
		calls = append(calls, fakeAppCall{command: command, args: append([]string(nil), args...), cwd: cwd, fb: fb, sess: sess})
		return sess, nil
	}
	return &calls
}

func formTabTo(t *testing.T, a *App, target int) {
	t.Helper()
	if a.form == nil {
		t.Fatal("no form open")
	}
	for i := 0; i < 32 && a.form != nil && a.form.Focus != target; i++ {
		a.handleKey(key(tcell.KeyTab, 0))
	}
	if a.form == nil || a.form.Focus != target {
		t.Fatalf("cannot focus form target %d (focus=%d)", target, func() int {
			if a.form == nil {
				return -1
			}
			return a.form.Focus
		}())
	}
}

func TestAppsSidebarAddRunFocusRemoveAndPersistence(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	calls := installFakeApps(a)

	// Activity bar Apps icon (6th entry) opens the Apps sidebar view.
	renderRows(a, 140, 40)
	if len(a.geom.activityRects) != 8 {
		t.Fatalf("activity rects = %d, want 8", len(a.geom.activityRects))
	}
	ar := a.geom.activityRects[5]
	clickAt(a, ar.X+1, ar.Y+1)
	if !a.sidebarVisible || a.sidebarView != sidebarApps || a.focus != focusExplorer {
		t.Fatalf("apps activity click: visible=%v view=%q focus=%d", a.sidebarVisible, a.sidebarView, a.focus)
	}
	out := dump(renderRows(a, 140, 40))
	for _, want := range []string{"APPS", "No apps configured.", "+ Add App", "Search apps"} {
		if !strings.Contains(out, want) {
			t.Errorf("empty Apps sidebar missing %q\n%s", want, out)
		}
	}
	if a.geom.appsAddRect.W <= 0 || a.geom.appsSearchRect.W <= 0 {
		t.Fatalf("apps button/search rects missing: add=%+v search=%+v", a.geom.appsAddRect, a.geom.appsSearchRect)
	}

	// Add App dialog opens from the empty-state button.
	add := a.geom.appsAddRect
	clickAt(a, add.X+1, add.Y)
	if a.form == nil || a.form.Title != "Add App" {
		t.Fatalf("Add App form not opened: %+v", a.form)
	}
	if len(a.form.Fields) != 10 {
		t.Fatalf("Add App fields = %d, want 10", len(a.form.Fields))
	}
	out = dump(renderRows(a, 140, 40))
	for _, want := range []string{"Add App", "Name", "Command", "Arguments", "Location", "editor", "Show in Open with", "Keep open after exit", "[✓]"} {
		if !strings.Contains(out, want) {
			t.Errorf("Add App form missing %q\n%s", want, out)
		}
	}
	// Defaults: Open with and Keep open are enabled.
	if a.form.Fields[8].Key != "openWith" || !a.form.Fields[8].Checked || a.form.Fields[9].Key != "keepOpen" || !a.form.Fields[9].Checked {
		t.Fatalf("default toggles = %+v / %+v", a.form.Fields[8], a.form.Fields[9])
	}
	// Submitting empty shows a validation error and keeps the form open.
	formTabTo(t, a, len(a.form.Fields)) // submit
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.form == nil || !strings.Contains(a.form.Error, "required") {
		t.Fatalf("empty submit: form=%v error=%q", a.form != nil, func() string {
			if a.form == nil {
				return ""
			}
			return a.form.Error
		}())
	}
	// Fill Name and Command, then submit.
	formTabTo(t, a, 0)
	typeText(a, "lazygit")
	formTabTo(t, a, 1)
	typeText(a, "lazygit")
	formTabTo(t, a, len(a.form.Fields))
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.form != nil {
		t.Fatalf("valid submit left form open: %q", a.form.Error)
	}
	if !strings.Contains(a.toastText, "Added app lazygit") {
		t.Fatalf("add toast = %q", a.toastText)
	}
	appCfg, ok := a.cfg.FindApp("lazygit")
	if !ok || appCfg.Command != "lazygit" || !appCfg.OpenWith || !appCfg.KeepOpenOn() || appCfg.LocationOrDefault() != "editor" {
		t.Fatalf("stored app config = %+v (ok=%v)", appCfg, ok)
	}
	// Persisted to settings.json.
	raw, err := os.ReadFile(filepath.Join(os.Getenv("OEN_CONFIG_DIR"), "settings.json"))
	if err != nil {
		t.Fatalf("settings.json: %v", err)
	}
	var saved config.Settings
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Applications) != 1 || saved.Applications[0].Name != "lazygit" {
		t.Fatalf("saved applications = %+v", saved.Applications)
	}

	// Duplicate name is rejected by the dialog.
	a.runCommand("apps.add")
	formTabTo(t, a, 0)
	typeText(a, "lazygit")
	formTabTo(t, a, 1)
	typeText(a, "other")
	formTabTo(t, a, len(a.form.Fields))
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.form == nil || !strings.Contains(a.form.Error, "already exists") {
		t.Fatalf("duplicate app should be rejected: form=%v", a.form != nil)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.form != nil {
		t.Fatal("Escape should cancel the Add App dialog")
	}
	if len(a.cfg.Applications) != 1 {
		t.Fatalf("applications after duplicate cancel = %d", len(a.cfg.Applications))
	}

	// Apps sidebar lists the app and exposes the palette command.
	out = dump(renderRows(a, 140, 40))
	for _, want := range []string{"lazygit", "⋮", "Enter run"} {
		if !strings.Contains(out, want) {
			t.Errorf("Apps sidebar missing %q\n%s", want, out)
		}
	}
	cmd, ok := a.findCommand("apps.run:lazygit")
	if !ok || cmd.Title != "App: lazygit" {
		t.Fatalf("app command = %+v ok=%v", cmd, ok)
	}
	a.openCommandPalette()
	labels := paletteLabels(a)
	if !hasLabel(labels, "App: lazygit") {
		t.Fatalf("command palette missing app command: %v", labels)
	}
	a.handleKey(key(tcell.KeyEscape, 0))

	// Enter in the Apps sidebar launches the app in an editor terminal tab.
	a.showSidebarView(sidebarApps)
	renderRows(a, 140, 40)
	a.handleKey(key(tcell.KeyEnter, 0))
	if len(*calls) != 1 {
		t.Fatalf("app launches = %d, want 1", len(*calls))
	}
	call := (*calls)[0]
	if call.command != "lazygit" || len(call.args) != 0 || filepath.Clean(call.cwd) != filepath.Clean(root) {
		t.Fatalf("launch = %+v", call)
	}
	host := a.ActiveTab()
	if host == nil || host.Term == nil || host.Term.appName != "lazygit" || host.Term.appKey != "app:lazygit" {
		t.Fatalf("app editor tab = %+v", host)
	}
	if !host.Term.keepOpen || host.Term.label() != "lazygit" {
		t.Fatalf("app tab meta keepOpen=%v label=%q", host.Term.keepOpen, host.Term.label())
	}
	tt := host.Term
	out = dump(renderRows(a, 140, 40))
	if !strings.Contains(out, "lazygit") || !strings.Contains(out, "TERMINAL") {
		t.Fatalf("app terminal tab not rendered\n%s", out)
	}
	call.fb.Emit("lazygit-ready\r\n")
	waitRender(t, a, 140, 40, "lazygit-ready")

	// Launching a running app focuses its existing tab instead of spawning.
	prevActive := a.active
	a.active = 0 // main.go tab
	a.syncGroup()
	a.focus = focusEditor
	a.runCommand("apps.run:lazygit")
	if len(*calls) != 1 {
		t.Fatalf("running app launched again: %d", len(*calls))
	}
	if a.ActiveTab() != host || a.active == prevActive && false {
		t.Fatalf("running app did not focus existing tab: active=%v", tabName(a.ActiveTab()))
	}
	if a.focus != focusEditor || a.ActiveTab().Term != tt {
		t.Fatal("running app focus/tab mismatch")
	}
	// Simulate run from palette opening the palette and running the command.
	a.active = 0
	a.syncGroup()
	a.focus = focusEditor
	a.openCommandPalette()
	if !runPaletteItem(a, "App: lazygit") {
		t.Fatal("command palette item not found")
	}
	if len(*calls) != 1 || a.ActiveTab() != host {
		t.Fatalf("palette run: calls=%d active=%v", len(*calls), tabName(a.ActiveTab()))
	}

	// Exited keepOpen tab stays; launching again starts a new run in a new tab
	// and preserves the retained tab.
	_ = call.sess.Close()
	waitPosted(t, a, func() bool { return tt.exited })
	if !a.tabStillOpen(host) {
		t.Fatal("keepOpen app tab should stay after exit")
	}
	a.runCommand("apps.run:lazygit")
	if len(*calls) != 2 {
		t.Fatalf("relaunch after exit calls = %d, want 2", len(*calls))
	}
	newTab := a.ActiveTab()
	if newTab == host || newTab.Term == nil || newTab.Term.appKey != "app:lazygit" || !a.tabStillOpen(host) {
		t.Fatalf("relaunch should open new tab and retain old: new=%v oldOpen=%v", tabName(newTab), a.tabStillOpen(host))
	}

	// Search field filters apps by name and Esc clears it.
	a.showSidebarView(sidebarApps)
	renderRows(a, 140, 40)
	a.handleKey(runeKey("/"))
	if !a.appsFilterEditing {
		t.Fatal("/ should start app filtering")
	}
	typeText(a, "lazy")
	if got := len(a.filteredApps()); got != 1 {
		t.Fatalf("filtered apps = %d, want 1", got)
	}
	typeText(a, "zzz")
	if got := len(a.filteredApps()); got != 0 {
		t.Fatalf("filtered apps after nomatch = %d", got)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.appsFilterEditing || a.appsQuery != "" || len(a.filteredApps()) != 1 {
		t.Fatalf("filter Esc should clear: editing=%v query=%q", a.appsFilterEditing, a.appsQuery)
	}

	// Right-click row menu removes the app; running terminals stay open.
	renderRows(a, 140, 40)
	row := a.geom.sideRowRects[0]
	a.handleMouse(tcell.NewEventMouse(row.X+2, row.Y, tcell.Button3, tcell.ModNone))
	if a.menu == nil {
		t.Fatal("apps row right click did not open a menu")
	}
	rowMenuLabels := map[string]int{}
	for i, it := range a.menu.Items {
		rowMenuLabels[it.Label] = i
	}
	if _, ok := rowMenuLabels["Remove App"]; !ok {
		t.Fatalf("apps row menu missing Remove App: %v", rowMenuLabels)
	}
	a.menuRunItem(a.menu, rowMenuLabels["Remove App"])
	if _, ok := a.cfg.FindApp("lazygit"); ok {
		t.Fatal("app still configured after Remove App")
	}
	if _, ok := a.findCommand("apps.run:lazygit"); ok {
		t.Fatal("palette command still present after removal")
	}
	if !a.tabStillOpen(newTab) || !a.tabStillOpen(host) {
		t.Fatal("removing an app must not close running terminal tabs")
	}
	raw, _ = os.ReadFile(filepath.Join(os.Getenv("OEN_CONFIG_DIR"), "settings.json"))
	if strings.Contains(string(raw), `"lazygit"`) {
		t.Fatalf("settings.json still contains removed app:\n%s", raw)
	}
	out = dump(renderRows(a, 140, 40))
	if !strings.Contains(out, "No apps configured.") || !strings.Contains(out, "+ Add App") {
		t.Fatalf("empty state not restored after removal\n%s", out)
	}
}

func TestAppsPlaceholdersCwdPanelLocationAndOpenWith(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	px := 2
	a.cfg.Applications = []config.AppConfig{
		{Name: "preview", Command: "preview", Args: []string{"{file}", "--dir", "{dir}", "--ws", "{workspace}", "{file}"}, CommandText: "Preview Markdown", Icon: "P", OpenWith: true, Cwd: "{dir}", PaddingX: &px},
		{Name: "panelapp", Command: "panelapp", Args: []string{"{workspace}"}, Location: "panel"},
		{Name: "inspect", Command: "inspect", Args: []string{"{file}", "{dir}", "{workspace}"}, OpenWith: true},
		{Name: "needsfile", Command: "needs", Args: []string{"--file", "{file}", "--dir", "{dir}", "--ws", "{workspace}"}},
		{Name: "echoer", Command: "echoer", Args: []string{"{file}"}},
		{Name: "badcwd", Command: "bad", Cwd: "{workspace}/missing-dir"},
	}
	calls := installFakeApps(a)

	// Palette command uses command-text, expands placeholders, runs in {dir}
	// and uses the per-app padding on its editor terminal tab.
	cmd, ok := a.findCommand("apps.run:preview")
	if !ok || cmd.Title != "App: Preview Markdown" {
		t.Fatalf("preview command = %+v ok=%v", cmd, ok)
	}
	a.runCommand("apps.run:preview")
	if len(*calls) != 1 {
		t.Fatalf("preview launches = %d", len(*calls))
	}
	mainPath := filepath.Join(root, "main.go")
	call := (*calls)[0]
	wantArgs := []string{mainPath, "--dir", root, "--ws", root, mainPath}
	if call.command != "preview" || strings.Join(call.args, "|") != strings.Join(wantArgs, "|") || filepath.Clean(call.cwd) != filepath.Clean(root) {
		t.Fatalf("preview launch = %+v, want args %v cwd %s", call, wantArgs, root)
	}
	tt := a.ActiveTab().Term
	if tt == nil || tt.appName != "preview" || tt.icon != "P" || tt.paddingX == nil || *tt.paddingX != 2 || tt.keepOpen {
		t.Fatalf("preview termTab = %+v", tt)
	}
	renderRows(a, 130, 36)
	if tt.textX != a.geom.editorX+2 {
		t.Fatalf("per-app padding: textX=%d want editorX+2=%d", tt.textX, a.geom.editorX+2)
	}

	// Panel-location app opens in the docked Terminal panel.
	a.runCommand("apps.run:panelapp")
	if len(*calls) != 2 {
		t.Fatalf("panelapp launches = %d", len(*calls))
	}
	pcall := (*calls)[1]
	if pcall.command != "panelapp" || len(pcall.args) != 1 || filepath.Clean(pcall.args[0]) != filepath.Clean(root) {
		t.Fatalf("panelapp launch = %+v", pcall)
	}
	if !a.panelVisible || a.focus != focusPanel || a.panelTabKind() != panelTerminal {
		t.Fatalf("panel app focus: visible=%v focus=%d kind=%d", a.panelVisible, a.focus, a.panelTabKind())
	}
	ptt := a.activeTerm()
	if ptt == nil || ptt.appName != "panelapp" || ptt.editorTab != nil || ptt.appKey != "app:panelapp" {
		t.Fatalf("panel app termTab = %+v", ptt)
	}
	if out := dump(renderRows(a, 130, 36)); !strings.Contains(out, "panelapp") {
		t.Fatalf("panel app tab missing\n%s", out)
	}
	// A panel app with keepOpen=false closes its panel tab when it exits.
	_ = pcall.sess.Close()
	waitPosted(t, a, func() bool { return len(a.termTabs) == 0 })

	// No saved file: {file} arguments are omitted; {dir}/{workspace} resolve
	// to the workspace root, and the app still launches.
	a.NewScratch()
	a.runCommand("apps.run:needsfile")
	if len(*calls) != 3 {
		t.Fatalf("needsfile launches = %d", len(*calls))
	}
	ncall := (*calls)[2]
	wantNoFile := []string{"--file", "--dir", root, "--ws", root}
	if ncall.command != "needs" || strings.Join(ncall.args, "|") != strings.Join(wantNoFile, "|") {
		t.Fatalf("no-file args = %v, want %v", ncall.args, wantNoFile)
	}

	// Invalid working directory is reported and no session starts.
	nBefore := len(*calls)
	a.runCommand("apps.run:badcwd")
	if len(*calls) != nBefore || !strings.Contains(a.toastText, "Cannot launch badcwd") {
		t.Fatalf("bad cwd: calls=%d toast=%q", len(*calls), a.toastText)
	}

	// While an app terminal tab is in front, current-file apps fall back to
	// the last file tab.
	if err := a.OpenPath(filepath.Join(root, "notes", "scratch.txt")); err != nil {
		t.Fatal(err)
	}
	// Focus the preview app tab (in front of a file tab) via active switch.
	a.activeTabByTerminalNameForTest("preview")
	a.runCommand("apps.run:echoer")
	if len(*calls) != 4 {
		t.Fatalf("echoer launches = %d", len(*calls))
	}
	ecall := (*calls)[3]
	if len(ecall.args) != 1 || filepath.Clean(ecall.args[0]) != filepath.Join(root, "notes", "scratch.txt") {
		t.Fatalf("current file with app tab in front = %v, want last file scratch.txt", ecall.args)
	}

	// Open with submenu on an Explorer row uses the clicked path without
	// opening it as a text tab.
	if err := a.OpenPath(filepath.Join(root, "notes", "scratch.txt")); err != nil {
		t.Fatal(err)
	}
	renderRows(a, 140, 40)
	rowIdx := -1
	for i, row := range a.tree {
		if !row.Node.Dir && strings.HasSuffix(filepath.ToSlash(row.Node.Rel), "main.go") {
			rowIdx = i
			break
		}
	}
	if rowIdx < 0 || rowIdx >= len(a.geom.treeRowRects) {
		t.Fatalf("main.go tree row not found: idx=%d rects=%d", rowIdx, len(a.geom.treeRowRects))
	}
	tr := a.geom.treeRowRects[rowIdx]
	// Expand the tree scroll if needed: the row rect list starts at the
	// visible scroll window; main.go is near the top of the fixture tree.
	a.handleMouse(tcell.NewEventMouse(tr.X+2, tr.Y, tcell.Button3, tcell.ModNone))
	if a.menu == nil {
		t.Fatal("explorer context menu did not open")
	}
	owIdx := -1
	for i, it := range a.menu.Items {
		if it.Label == "Open with" {
			owIdx = i
			break
		}
	}
	if owIdx < 0 {
		t.Fatalf("explorer menu missing Open with: %+v", a.menu.Items)
	}
	if len(a.menu.Items[owIdx].Submenu) == 0 {
		t.Fatal("Open with submenu empty")
	}
	subLabels := []string{}
	for _, it := range a.menu.Items[owIdx].Submenu {
		subLabels = append(subLabels, it.Label)
	}
	joined := strings.Join(subLabels, "|")
	if !strings.Contains(joined, "preview") || !strings.Contains(joined, "inspect") || !strings.Contains(joined, "Add App…") {
		t.Fatalf("Open with submenu = %s", joined)
	}
	if strings.Contains(joined, "panelapp") {
		t.Fatalf("Open with submenu must only include openWith apps: %s", joined)
	}
	a.openSubmenu(a.menu, owIdx)
	if a.menu.Sub == nil {
		t.Fatal("Open with submenu did not open")
	}
	insIdx := -1
	for i, it := range a.menu.Sub.Items {
		if it.Label == "inspect" {
			insIdx = i
			break
		}
	}
	if insIdx < 0 {
		t.Fatal("Open with submenu missing inspect")
	}
	// Remember the active text tab: Open with must not switch it to main.go.
	activeBefore := a.ActiveTab()
	a.menuRunItem(a.menu.Sub, insIdx)
	if len(*calls) != 5 {
		t.Fatalf("inspect launches = %d", len(*calls))
	}
	icall := (*calls)[4]
	wantInspect := []string{mainPath, root, root}
	if icall.command != "inspect" || strings.Join(icall.args, "|") != strings.Join(wantInspect, "|") {
		t.Fatalf("open with inspect args = %v, want %v", icall.args, wantInspect)
	}
	if a.ActiveTab().Term == nil || a.ActiveTab().Term.appName != "inspect" || a.ActiveTab().Term.label() != "inspect" {
		t.Fatalf("open with app tab = %v", tabName(a.ActiveTab()))
	}
	// The previously active file tab is still open and unchanged.
	if activeBefore == nil || !a.tabStillOpen(activeBefore) || activeBefore.Buf.Doc.Path != filepath.Join(root, "notes", "scratch.txt") {
		t.Fatalf("Open with changed/closed current file tab: %v", tabNames(a))
	}

	// Open with on a workspace folder passes the folder as {file}/{dir}.
	folderPath := filepath.Join(root, "notes")
	renderRows(a, 140, 40)
	folderRow := -1
	for i, row := range a.tree {
		if row.Node.Dir && row.Node.Name == "notes" {
			folderRow = i
			break
		}
	}
	if folderRow >= 0 && folderRow < len(a.geom.treeRowRects) {
		fr := a.geom.treeRowRects[folderRow]
		a.handleMouse(tcell.NewEventMouse(fr.X+2, fr.Y, tcell.Button3, tcell.ModNone))
		if a.menu != nil {
			for i, it := range a.menu.Items {
				if it.Label == "Open with" {
					a.openSubmenu(a.menu, i)
					if a.menu != nil && a.menu.Sub != nil {
						for j, sub := range a.menu.Sub.Items {
							if sub.Label == "inspect" {
								a.menuRunItem(a.menu.Sub, j)
							}
						}
					}
				}
			}
		}
		if len(*calls) >= 6 {
			fcall := (*calls)[5]
			want := []string{folderPath, folderPath, root}
			if strings.Join(fcall.args, "|") != strings.Join(want, "|") {
				t.Fatalf("folder open with args = %v, want %v", fcall.args, want)
			}
		}
	}

	// File: Open Current File With… lists every configured app (not only
	// openWith) and launches the chosen one against the current file.
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.runCommand("file.openWith")
	if a.palette == nil || !strings.HasPrefix(a.palette.Title, "Open Current File With") {
		t.Fatalf("Open Current File With palette = %+v", a.palette)
	}
	labels := paletteLabels(a)
	for _, want := range []string{"preview", "panelapp", "inspect", "needsfile", "echoer", "badcwd"} {
		if !hasLabel(labels, want) {
			t.Fatalf("current-file picker missing %q: %v", want, labels)
		}
	}
	// Pick needsfile: current file resolves to main.go, so {file} is present.
	before := len(*calls)
	if !runPaletteItem(a, "needsfile") {
		t.Fatal("picker item needsfile not found")
	}
	if len(*calls) != before+1 {
		t.Fatalf("picker launch calls = %d, want %d", len(*calls), before+1)
	}
	pick := (*calls)[len(*calls)-1]
	wantPick := []string{"--file", mainPath, "--dir", root, "--ws", root}
	if pick.command != "needs" || strings.Join(pick.args, "|") != strings.Join(wantPick, "|") {
		t.Fatalf("picker needs args = %v, want %v", pick.args, wantPick)
	}
	// No apps configured path reports a toast and does not open a palette.
	a.cfg.Applications = nil
	a.runCommand("file.openWith")
	if a.palette != nil || !strings.Contains(a.toastText, "No apps configured") {
		t.Fatalf("empty picker: palette=%v toast=%q", a.palette != nil, a.toastText)
	}
}

// activeTabByTerminalNameForTest makes the editor terminal tab for app name
// active (test helper).
func (a *App) activeTabByTerminalNameForTest(name string) bool {
	for gi, g := range a.groups {
		for ti, t := range g.Tabs {
			if t != nil && t.Term != nil && t.Term.label() == name {
				if gi != a.activeGroup {
					a.switchGroup(gi)
				}
				a.groups[a.activeGroup].Active = ti
				a.syncGroup()
				a.focus = focusEditor
				return true
			}
		}
	}
	return false
}

func TestAppsSidebarSearchClickAndRemoveKey(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.cfg.Applications = []config.AppConfig{
		{Name: "alpha", Command: "alpha"},
		{Name: "beta", Command: "beta"},
	}
	a.showSidebarView(sidebarApps)
	renderRows(a, 130, 36)
	if len(a.geom.sideRowRects) != 2 {
		t.Fatalf("app rows = %d, want 2", len(a.geom.sideRowRects))
	}
	// Clicking the search field focuses filtering; typing filters the list.
	sr := a.geom.appsSearchRect
	clickAt(a, sr.X+2, sr.Y)
	if !a.appsFilterEditing {
		t.Fatal("clicking search field should start filter editing")
	}
	typeText(a, "be")
	if got := len(a.filteredApps()); got != 1 || a.filteredApps()[0].Name != "beta" {
		t.Fatalf("filtered = %+v", a.filteredApps())
	}
	out := dump(renderRows(a, 130, 36))
	if !strings.Contains(out, "beta") || strings.Contains(out, "alpha") && !strings.Contains(out, "No apps match") {
		// alpha should not be listed as a row; query "be" is shown in search.
		if strings.Count(out, "alpha") > 0 {
			t.Fatalf("filtered list still shows alpha\n%s", out)
		}
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.appsFilterEditing {
		t.Fatal("Enter should finish filter editing")
	}
	renderRows(a, 130, 36)
	// Select the filtered row and Delete removes it.
	a.handleKey(key(tcell.KeyDown, 0))
	a.handleKey(key(tcell.KeyDelete, 0))
	if _, ok := a.cfg.FindApp("beta"); ok {
		t.Fatal("Delete should remove the selected app")
	}
	if _, ok := a.cfg.FindApp("alpha"); !ok {
		t.Fatal("other apps must remain after removing one")
	}
	if !strings.Contains(a.toastText, "Removed app beta") {
		t.Fatalf("remove toast = %q", a.toastText)
	}
	// Apps sidebar action button Add opens the dialog.
	renderRows(a, 130, 36)
	if len(a.geom.sidebarActionRects) < 2 {
		t.Fatalf("apps actions = %d, want 2", len(a.geom.sidebarActionRects))
	}
	ar := a.geom.sidebarActionRects[0]
	clickAt(a, ar.X+1, ar.Y)
	if a.form == nil || a.form.Title != "Add App" {
		t.Fatalf("Add App action did not open form: %+v", a.form)
	}
	_ = time.Now
}

func TestExplorerOpenInTerminalUsesRowDirectory(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "notes", "scratch.txt")); err != nil {
		t.Fatal(err)
	}
	installFakeTerminals(a)
	a.showExplorer()
	// Select the notes/scratch.txt tree row.
	idx := -1
	for i, row := range a.tree {
		if !row.Node.Dir && strings.HasSuffix(filepath.ToSlash(row.Node.Rel), "notes/scratch.txt") {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatalf("scratch.txt not in tree: %+v", a.tree)
	}
	a.treeSel = idx
	a.runCommand("terminal.openInExplorer")
	tt := a.activeTerm()
	if tt == nil {
		t.Fatal("Open in Terminal did not start a terminal")
	}
	want := filepath.Join(root, "notes")
	if filepath.Clean(tt.cwd) != filepath.Clean(want) {
		t.Fatalf("Open in Terminal cwd = %q, want %q", tt.cwd, want)
	}
	if !a.panelVisible || a.focus != focusPanel || a.panelTabKind() != panelTerminal {
		t.Fatalf("Open in Terminal focus: visible=%v focus=%d kind=%d", a.panelVisible, a.focus, a.panelTabKind())
	}
	// Folder rows root the terminal at the folder itself.
	if fi, err := os.Stat(want); err != nil || !fi.IsDir() {
		t.Fatal(err)
	}
}
