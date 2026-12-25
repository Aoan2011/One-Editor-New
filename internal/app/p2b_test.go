package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/theme"
)

func boolPtr(v bool) *bool { return &v }

func newCfgApp(t *testing.T, mutate func(*config.Settings)) (*App, string) {
	t.Helper()
	a, root := newTestApp(t)
	if mutate != nil {
		mutate(&a.cfg)
		a.keyres = a.loadKeymap()
		a.menuVisible = a.cfg.MenuBarVisible()
		a.sidebarVisible = a.cfg.ShowExplorer
	}
	return a, root
}

func TestSoftWrapRenderingAndVisualNavigation(t *testing.T) {
	a, _ := newCfgApp(t, func(c *config.Settings) {
		c.WordWrap = true
		c.WordWrapBreak = "character"
		c.WordWrapColumn = 10
	})
	a.NewScratch()
	tb := a.ActiveTab()
	tb.Buf.InsertText("abcdefghijklmnopqrstuvwxyz")
	tb.Buf.MoveTo(0, 0, false)
	rows := renderRows(a, 100, 20)
	ey := a.geom.editorY
	if !strings.Contains(rows[ey], "abcdefghij") {
		t.Fatalf("first wrapped row missing: %q\n%s", rows[ey], dump(rows))
	}
	if strings.Contains(rows[ey], "klmnopqrst") {
		t.Fatalf("second wrapped row rendered on the first row: %q", rows[ey])
	}
	if !strings.Contains(rows[ey+1], "klmnopqrst") || !strings.Contains(rows[ey+1], "↪") {
		t.Fatalf("second row = %q", rows[ey+1])
	}
	if !strings.Contains(rows[ey+2], "uvwxyz") {
		t.Fatalf("third row = %q", rows[ey+2])
	}
	if strings.Contains(rows[ey+1], " 1 ") {
		t.Fatalf("wrapped continuation row repeated the line number: %q", rows[ey+1])
	}
	// Down moves by visual row and keeps the display column.
	a.handleKey(key(tcell.KeyDown, 0))
	if tb.Buf.Cursor != (core.Pos{Line: 0, Col: 10}) {
		t.Fatalf("down 1 = %+v", tb.Buf.Cursor)
	}
	a.handleKey(key(tcell.KeyDown, 0))
	if tb.Buf.Cursor != (core.Pos{Line: 0, Col: 20}) {
		t.Fatalf("down 2 = %+v", tb.Buf.Cursor)
	}
	// Goal column is kept across a shorter row and back up.
	a.handleKey(key(tcell.KeyUp, 0))
	if tb.Buf.Cursor.Col != 10 {
		t.Fatalf("up = %+v", tb.Buf.Cursor)
	}
	// Typing at a wrapped position edits the logical line.
	tb.Buf.MoveTo(0, 10, false)
	typeText(a, "X")
	if tb.Buf.Line(0) != "abcdefghijXklmnopqrstuvwxyz" {
		t.Fatalf("line after edit = %q", tb.Buf.Line(0))
	}
	// A mouse click on the second visual row maps to the logical column.
	tb.Buf.MoveTo(0, 0, false)
	renderRows(a, 100, 20)
	mx := a.geom.editorX + a.geom.gutterW + 2
	my := a.geom.editorY + 1
	a.handleMouse(tcell.NewEventMouse(mx, my, tcell.Button1, tcell.ModNone))
	if tb.Buf.Cursor != (core.Pos{Line: 0, Col: 12}) {
		t.Fatalf("click on second visual row = %+v", tb.Buf.Cursor)
	}
	// Selecting across wrapped rows reports the logical text.
	tb.Buf.SelectRange(0, 8, 0, 13)
	if tb.Buf.SelectedText() != "ijXkl" {
		t.Fatalf("selected across wrap = %q", tb.Buf.SelectedText())
	}
}

func TestWordWrapModeColumnAndLanguageOverride(t *testing.T) {
	a, root := newCfgApp(t, func(c *config.Settings) {
		c.WordWrap = true
		c.WordWrapColumn = 10
		c.WordWrapBreak = "word"
	})
	a.NewScratch()
	tb := a.ActiveTab()
	tb.Buf.InsertText("one two three four")
	tb.Buf.MoveTo(0, 0, false)
	rows := renderRows(a, 100, 20)
	ey := a.geom.editorY
	if !strings.Contains(rows[ey], "one two") || strings.Contains(rows[ey], "three") {
		t.Fatalf("word wrap row 0 = %q", rows[ey])
	}
	if !strings.Contains(rows[ey+1], "three") {
		t.Fatalf("word wrap row 1 = %q", rows[ey+1])
	}
	// Per-language override: markdown wraps by default even with global wrap off.
	b, root2 := newCfgApp(t, nil)
	long := strings.Repeat("markdown", 10) // one long token, wraps at pane width
	md := filepath.Join(root2, "doc.md")
	if err := os.WriteFile(md, []byte(long+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := b.OpenPath(md); err != nil {
		t.Fatal(err)
	}
	rows = renderRows(b, 80, 20)
	if !strings.Contains(dump(rows[b.geom.editorY:b.geom.editorY+2]), "markdown") || !strings.Contains(rows[b.geom.editorY+1], "markdown") {
		t.Fatalf("markdown should wrap by default:\n%s", dump(rows))
	}
	// Explicit override disables wrapping for markdown again.
	b.cfg.LanguageOverrides = map[string]config.WrapOverride{"markdown": {WordWrap: boolPtr(false)}}
	rows = renderRows(b, 80, 20)
	if strings.Contains(rows[b.geom.editorY+1], "markdown") {
		t.Fatalf("markdown override off should not wrap:\n%s", dump(rows))
	}
	_ = root
}

func TestSoftWrapScrollCommands(t *testing.T) {
	a, _ := newCfgApp(t, func(c *config.Settings) {
		c.WordWrap = true
		c.WordWrapBreak = "character"
		c.WordWrapColumn = 10
	})
	a.NewScratch()
	tb := a.ActiveTab()
	var lines []string
	for i := 0; i < 30; i++ {
		lines = append(lines, "abcdefghijklmnopqrst")
	}
	tb.Buf.InsertText(strings.Join(lines, "\n"))
	tb.Buf.MoveTo(0, 0, false)
	renderRows(a, 100, 16)
	h := a.geom.editorH
	if tb.wrap == nil || tb.wrap.totalRows != 60 {
		t.Fatalf("wrap layout rows = %+v", tb.wrap)
	}
	// Ctrl+Down scrolls one visual row keeping the caret.
	a.handleKey(key(tcell.KeyDown, tcell.ModCtrl))
	if tb.Top != 1 || tb.Buf.Cursor.Line != 0 {
		t.Fatalf("wrapped scrollLineDown: top=%d cursor=%+v", tb.Top, tb.Buf.Cursor)
	}
	rows := renderRows(a, 100, 16)
	if strings.Contains(rows[a.geom.editorY], "abcdefghij") {
		t.Fatalf("viewport should start at visual row 1:\n%s", dump(rows))
	}
	// Ctrl+K PgDn scrolls half a page with the caret following.
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(key(tcell.KeyPgDn, 0))
	step := max(1, h/2)
	if tb.Top != 1+step {
		t.Fatalf("wrapped scrollDown top=%d want %d", tb.Top, 1+step)
	}
	if tb.Buf.Cursor.Line == 0 && tb.Buf.Cursor.Col == 0 {
		t.Fatal("scrollDown should move the caret with the viewport")
	}
}

func TestBracketColorizationAndLinkHoverClick(t *testing.T) {
	a, root := newCfgApp(t, nil)
	linksPath := filepath.Join(root, "notes/links.txt")
	body := "open ../main.go:3:6 now\nvisit https://example.com/docs. done\n"
	if err := os.WriteFile(linksPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(linksPath); err != nil {
		t.Fatal(err)
	}
	a.cfg.BracketPairColorization = true
	rows := renderRows(a, 120, 30)
	_ = rows
	tb := a.ActiveTab()
	if tb.bracketHits == nil {
		t.Fatal("bracket hits were not cached")
	}
	renderRows(a, 120, 30)
	if tb.bracketHits == nil {
		t.Fatal("bracket hits missing")
	}
	c := renderCanvas(a, 120, 30)
	_ = c

	// Ctrl+hover underlines the file link; moving without Ctrl clears it.
	x := a.geom.editorX + a.geom.gutterW + 8 // inside "../main.go:3:6" (cols 5..19)
	y := a.geom.editorY
	a.handleMouse(tcell.NewEventMouse(x, y, tcell.ButtonNone, tcell.ModCtrl))
	if a.linkHover == nil || a.linkHover.line != 0 || a.linkHover.start != 5 {
		t.Fatalf("link hover = %+v", a.linkHover)
	}
	a.handleMouse(tcell.NewEventMouse(x, y, tcell.ButtonNone, tcell.ModNone))
	if a.linkHover != nil {
		t.Fatalf("hover without Ctrl should clear, got %+v", a.linkHover)
	}
	// Ctrl+click opens the referenced file at line 3, column 6.
	a.handleMouse(tcell.NewEventMouse(x, y, tcell.Button1, tcell.ModCtrl))
	if got := a.ActiveTab(); got == nil || !strings.HasSuffix(got.Buf.Doc.Path, "main.go") {
		t.Fatalf("ctrl+click active tab = %+v", got)
	}
	if a.ActiveTab().Buf.Cursor != (core.Pos{Line: 2, Col: 5}) {
		t.Fatalf("ctrl+click cursor = %+v", a.ActiveTab().Buf.Cursor)
	}
	// Back to the links file; Ctrl+click the URL calls the opener with the
	// trailing period trimmed.
	if err := a.OpenPath(linksPath); err != nil {
		t.Fatal(err)
	}
	renderRows(a, 120, 30)
	var opened string
	a.openURLFunc = func(u string) error {
		opened = u
		return nil
	}
	ux := a.geom.editorX + a.geom.gutterW + 10 // inside URL on line 1
	uy := a.geom.editorY + 1
	a.handleMouse(tcell.NewEventMouse(ux, uy, tcell.ButtonNone, tcell.ModCtrl))
	if a.linkHover == nil || a.linkHover.line != 1 {
		t.Fatalf("URL hover = %+v", a.linkHover)
	}
	a.handleMouse(tcell.NewEventMouse(ux, uy, tcell.Button1, tcell.ModCtrl))
	if opened != "https://example.com/docs" {
		t.Fatalf("opened URL = %q", opened)
	}
	// Opener errors are reported as a toast.
	a.openURLFunc = func(u string) error { return errors.New("no browser") }
	a.handleMouse(tcell.NewEventMouse(ux, uy, tcell.Button1, tcell.ModCtrl))
	if !strings.Contains(dump(renderRows(a, 120, 30)), "no browser") {
		t.Fatal("expected error toast for failed URL open")
	}
}

func TestContextMenusTabAndEditor(t *testing.T) {
	a, root := newTestApp(t)
	for _, rel := range []string{"main.go", "README.md"} {
		if err := a.OpenPath(filepath.Join(root, rel)); err != nil {
			t.Fatal(err)
		}
	}
	renderRows(a, 120, 34)
	if len(a.geom.tabRects) != 2 {
		t.Fatalf("tab rects = %d", len(a.geom.tabRects))
	}
	r := a.geom.tabRects[0]
	a.handleMouse(tcell.NewEventMouse(r.X+r.W/2, r.Y, tcell.Button3, tcell.ModNone))
	if a.menu == nil {
		t.Fatal("right click on tab should open the context menu")
	}
	labels := make([]string, len(a.menu.Items))
	for i, it := range a.menu.Items {
		labels[i] = it.Label
	}
	joined := strings.Join(labels, "|")
	for _, want := range []string{"Split Right", "Split Down", "Close Split", "Open to the Side", "Move to Other Group", "Pin Tab", "Close Tab", "Close Others", "Close All Saved", "Copy Path"} {
		if !strings.Contains(joined, want) {
			t.Errorf("tab menu missing %q: %s", want, joined)
		}
	}
	out := dump(renderRows(a, 120, 34))
	if !strings.Contains(out, "Open to the Side") || !strings.Contains(out, "Close Tab") {
		t.Fatalf("context menu not rendered\n%s", out)
	}
	// Keyboard: navigate to "Pin Tab" and press Enter.
	pinIdx := -1
	for i, l := range labels {
		if l == "Pin Tab" {
			pinIdx = i
		}
	}
	downs := 0
	for i := 0; i < pinIdx; i++ {
		if a.menu.Items[i].selectable() {
			downs++
		}
	}
	for i := 0; i < downs; i++ {
		a.handleKey(key(tcell.KeyDown, 0))
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.menu != nil {
		t.Fatal("Enter should close the menu")
	}
	if !a.ActiveTab().Pinned {
		t.Fatalf("Pin Tab did not pin %q", tabName(a.ActiveTab()))
	}
	// Mouse click on a menu row runs that item (Close Tab).
	renderRows(a, 120, 34)
	r = a.geom.tabRects[1]
	a.handleMouse(tcell.NewEventMouse(r.X+r.W/2, r.Y, tcell.Button3, tcell.ModNone))
	if a.menu == nil {
		t.Fatal("menu did not reopen")
	}
	closeIdx := -1
	for i, it := range a.menu.Items {
		if it.Label == "Close Tab" {
			closeIdx = i
		}
	}
	renderRows(a, 120, 34)
	m := a.menu
	a.handleMouse(tcell.NewEventMouse(m.X+2, m.Y+1+closeIdx, tcell.Button1, tcell.ModNone))
	if a.menu != nil {
		t.Fatal("click should close the menu")
	}
	if len(a.tabs) != 1 {
		t.Fatalf("Close Tab from menu left %v", tabNames(a))
	}
	// Editor right-click menu.
	renderRows(a, 120, 34)
	ex := a.geom.editorX + a.geom.gutterW + 3
	ey := a.geom.editorY + 1
	a.handleMouse(tcell.NewEventMouse(ex, ey, tcell.Button3, tcell.ModNone))
	if a.menu == nil {
		t.Fatal("editor context menu did not open")
	}
	ej := ""
	for _, it := range a.menu.Items {
		ej += it.Label + "|"
	}
	for _, want := range []string{"Cut", "Copy", "Paste", "Find and Replace…", "Toggle Line Comment", "Go to Definition", "Command Palette"} {
		if !strings.Contains(ej, want) {
			t.Errorf("editor menu missing %q: %s", want, ej)
		}
	}
	if !strings.Contains(dump(renderRows(a, 120, 34)), "Toggle Line Comment") {
		t.Fatal("editor menu not rendered")
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.menu != nil {
		t.Fatal("Escape should dismiss the menu")
	}
	// Clicking outside dismisses it too.
	a.handleMouse(tcell.NewEventMouse(ex, ey, tcell.Button3, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(1, a.h-1, tcell.Button1, tcell.ModNone))
	if a.menu != nil {
		t.Fatal("outside click should dismiss the menu")
	}
}

func TestTabBarStylesHiddenAndAutoHide(t *testing.T) {
	a, root := newTestApp(t)
	for _, rel := range []string{"main.go", "README.md"} {
		if err := a.OpenPath(filepath.Join(root, rel)); err != nil {
			t.Fatal(err)
		}
	}
	rows := renderRows(a, 120, 30)
	if a.geom.tabH != 3 {
		t.Fatalf("extended tab bar height = %d, want 3", a.geom.tabH)
	}
	if !strings.Contains(dump(rows[:3]), "README.md") || !strings.Contains(dump(rows[:3]), "main.go") {
		t.Fatalf("extended tab bar missing tabs: %q", dump(rows[:3]))
	}
	if !strings.Contains(rows[1], "README.md") || rows[0] == rows[1] {
		t.Fatalf("extended label row = %q top row = %q", rows[1], rows[0])
	}
	a.cfg.TabBarStyle = "hidden"
	rows = renderRows(a, 120, 30)
	if strings.Contains(rows[0], "README.md") || strings.Contains(rows[0], "main.go") {
		t.Fatalf("hidden tab bar still shows tabs: %q", rows[0])
	}
	if !strings.Contains(rows[0], "─") {
		t.Fatalf("hidden tab bar should draw a divider: %q", rows[0])
	}
	if len(a.geom.tabRects) != 0 {
		t.Fatalf("hidden tab bar should have no mouse targets, got %d", len(a.geom.tabRects))
	}
	if !strings.Contains(dump(rows), "# demo") {
		t.Fatal("active editor content missing with hidden tab bar")
	}
	// Mouse clicks on the hidden strip do nothing; keyboard tab actions work.
	a.active = 1
	a.handleMouse(tcell.NewEventMouse(2, 0, tcell.Button1, tcell.ModNone))
	if a.active != 1 {
		t.Fatalf("click on hidden strip changed active tab to %d", a.active)
	}
	a.handleKey(key(tcell.KeyCtrlW, tcell.ModCtrl))
	if len(a.tabs) != 1 {
		t.Fatalf("Ctrl+W with hidden bar left %v", tabNames(a))
	}
	if !strings.Contains(dump(renderRows(a, 120, 30)), "package main") {
		t.Fatal("remaining tab content missing after Ctrl+W with hidden bar")
	}

	// Auto-hide: collapsed until the pointer rests on the top edge for 50ms,
	// then collapses again 100ms after the pointer leaves strip + grace area.
	now := time.Unix(1700000000, 0)
	a.now = func() time.Time { return now }
	a.cfg.TabBarStyle = "auto-hide"
	rows = renderRows(a, 120, 30)
	if a.geom.tabH != 1 || strings.Contains(rows[0], "main.go") {
		t.Fatalf("auto-hide should start collapsed: %q", rows[0])
	}
	a.handleMouse(tcell.NewEventMouse(10, 0, tcell.ButtonNone, tcell.ModNone))
	if !a.tabBarHover || !a.tabAutoPending || a.tabAutoExpanded {
		t.Fatalf("hover should schedule expansion: hover=%v pending=%v expanded=%v", a.tabBarHover, a.tabAutoPending, a.tabAutoExpanded)
	}
	now = now.Add(30 * time.Millisecond)
	a.tick()
	if a.tabAutoExpanded {
		t.Fatal("auto-hide expanded before the 50ms show delay")
	}
	now = now.Add(25 * time.Millisecond)
	a.tick()
	if !a.tabAutoExpanded {
		t.Fatal("auto-hide did not expand after the 50ms delay")
	}
	rows = renderRows(a, 120, 30)
	if a.geom.tabH != 3 || !strings.Contains(rows[1], "main.go") {
		t.Fatalf("auto-hide should expand to the 3-row strip: %q", dump(rows[:3]))
	}
	a.handleMouse(tcell.NewEventMouse(10, 12, tcell.ButtonNone, tcell.ModNone))
	if a.tabBarHover || !a.tabAutoPending {
		t.Fatalf("leaving the strip should schedule collapse: hover=%v pending=%v", a.tabBarHover, a.tabAutoPending)
	}
	now = now.Add(60 * time.Millisecond)
	a.tick()
	if !a.tabAutoExpanded {
		t.Fatal("auto-hide collapsed before the 100ms hide delay")
	}
	now = now.Add(50 * time.Millisecond)
	a.tick()
	if a.tabAutoExpanded {
		t.Fatal("auto-hide did not collapse after the 100ms delay")
	}
	rows = renderRows(a, 120, 30)
	if a.geom.tabH != 1 || strings.Contains(rows[0], "main.go") {
		t.Fatalf("auto-hide should collapse again: %q", rows[0])
	}
	// Settings palette cycles the tab bar style entry.
	a.cfg.TabBarStyle = "extended"
	a.runCommand("settings.openUI")
	a.pickSetting("tabBarStyle")
	if a.cfg.TabBarStyle != "hidden" {
		t.Fatalf("settings cycle tabBarStyle = %q", a.cfg.TabBarStyle)
	}
}

func TestAutoSurroundTypedThroughApp(t *testing.T) {
	a, _ := newTestApp(t)
	a.NewScratch()
	tb := a.ActiveTab()
	tb.Buf.InsertText("hello world")
	tb.Buf.SelectRange(0, 0, 0, 5)
	a.handleKey(runeKey(`"`))
	if tb.Buf.Line(0) != `"hello" world` {
		t.Fatalf("typed quote surround = %q", tb.Buf.Line(0))
	}
	if tb.Buf.SelectedText() != "hello" {
		t.Fatalf("inner selection = %q", tb.Buf.SelectedText())
	}
	a.handleKey(key(tcell.KeyCtrlZ, tcell.ModCtrl))
	if tb.Buf.Line(0) != "hello world" {
		t.Fatalf("undo = %q", tb.Buf.Line(0))
	}
	tb.Buf.SelectRange(0, 6, 0, 11)
	a.handleKey(runeKey("("))
	if tb.Buf.Line(0) != "hello (world)" {
		t.Fatalf("typed paren surround = %q", tb.Buf.Line(0))
	}
}

func TestWorkspaceSettingsCorruptBackupAndJSONCommands(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", cfgDir)
	root := t.TempDir()
	userSettings := `{"theme": "lazyvim", "tabSize": 2}`
	if err := os.WriteFile(filepath.Join(cfgDir, "settings.json"), []byte(userSettings), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".oen"), 0o755); err != nil {
		t.Fatal(err)
	}
	ws := `{"tabSize": 6, "wordWrap": true, "keymapPreset": "ttt"}`
	if err := os.WriteFile(config.WorkspacePath(root), []byte(ws), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.LoadScoped(root)
	if cfg.TabSize != 6 || !cfg.WordWrap || cfg.KeymapPreset != "ttt" || cfg.Theme != "lazyvim" {
		t.Fatalf("scoped settings = %+v", cfg)
	}
	// Workspace file only stores overrides: saving scoped changes keeps
	// unchanged keys out.
	cfg.Theme = "nord"
	if err := config.SaveScoped(root, cfg); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(config.WorkspacePath(root))
	if strings.Contains(string(data), "lazyvim") {
		t.Fatalf("workspace settings should not duplicate inherited values: %s", data)
	}

	// Corrupt user settings: status reports it and a backup is written.
	if err := os.WriteFile(filepath.Join(cfgDir, "settings.json"), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, st := config.LoadWithStatus()
	if !st.Corrupt || st.Backup == "" {
		t.Fatalf("corrupt status = %+v", st)
	}
	if got.TabSize != 4 {
		t.Fatalf("corrupt fallback tabSize = %d", got.TabSize)
	}
	backup, err := os.ReadFile(st.Backup)
	if err != nil || string(backup) != "{broken" {
		t.Fatalf("backup contents = %q err=%v", backup, err)
	}
	// App shows the notice as a toast.
	noticeApp := NewWithOptions(nil, config.Default(), root, Options{SettingsNotice: "settings.json is invalid — backed up; using defaults"})
	t.Cleanup(noticeApp.CloseLSP)
	if !strings.Contains(noticeApp.toastText, "invalid") {
		t.Fatalf("startup notice not queued: %q", noticeApp.toastText)
	}

	// App-level scoped loading and JSON file commands.
	if err := os.WriteFile(filepath.Join(cfgDir, "settings.json"), []byte(userSettings), 0o644); err != nil {
		t.Fatal(err)
	}
	a := New(nil, config.LoadScoped(root), root)
	t.Cleanup(a.CloseLSP)
	a.cfg.LSP = map[string]string{}
	a.runCommand("settings.openWorkspaceJSON")
	if tab := a.ActiveTab(); tab == nil || tab.Buf.Doc.Path != config.WorkspacePath(root) {
		t.Fatalf("workspace settings JSON command opened %+v", tab)
	}
	a.runCommand("keymap.openJSON")
	kbPath := filepath.Join(theme.Dir(), "keybindings.json")
	if tab := a.ActiveTab(); tab == nil || tab.Buf.Doc.Path != kbPath {
		t.Fatalf("keybindings JSON command opened %+v", tab)
	}
	if _, err := os.Stat(kbPath); err != nil {
		t.Fatalf("keybindings.json was not created: %v", err)
	}
	a.runCommand("settings.openJSON")
	if tab := a.ActiveTab(); tab == nil || tab.Buf.Doc.Path != config.Path() {
		t.Fatalf("settings JSON command opened %+v", tab)
	}
	// Reload Settings re-reads disk.
	if err := os.WriteFile(filepath.Join(cfgDir, "settings.json"), []byte(`{"tabSize": 3}`), 0o644); err != nil {
		t.Fatal(err)
	}
	a.runCommand("settings.reload")
	if a.cfg.TabSize != 6 {
		// workspace override tabSize 6 still wins over user 3
		t.Fatalf("reload settings tabSize = %d, want workspace override 6", a.cfg.TabSize)
	}
	if err := os.Remove(config.WorkspacePath(root)); err != nil {
		t.Fatal(err)
	}
	a.runCommand("settings.reload")
	if a.cfg.TabSize != 3 {
		t.Fatalf("reload after workspace removal tabSize = %d, want 3", a.cfg.TabSize)
	}
}

func (a *App) pickSetting(settingKey string) {
	sc, ok := config.FindSchema(settingKey)
	if !ok {
		return
	}
	label := settingPaletteLabel(sc)
	idx := -1
	for i, it := range a.palette.Items {
		if it.Label == label {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	a.palette.Sel = idx
	a.handleKey(key(tcell.KeyEnter, 0))
}

func TestSettingsPaletteSchemaDrivenTogglesAndInts(t *testing.T) {
	a, _ := newTestApp(t)
	a.NewScratch()
	a.runCommand("settings.openUI")
	if a.palette == nil || a.palette.Kind != "settings" {
		t.Fatal("settings palette did not open")
	}
	labels := ""
	for _, it := range a.palette.Items {
		labels += it.Label + "|"
	}
	for _, e := range config.Schema() {
		lbl := settingPaletteLabel(e)
		if !strings.Contains(labels, lbl) {
			t.Errorf("settings palette missing schema entry %q", lbl)
		}
	}
	for _, want := range []string{"Editor: Auto Indent", "Keymap: Preset", "Appearance: Tab Bar Style"} {
		if !strings.Contains(labels, want) {
			t.Errorf("settings palette missing %q", want)
		}
	}
	// Bool toggle.
	a.pickSetting("wordWrap")
	if !a.cfg.WordWrap {
		t.Fatal("wordWrap did not toggle on")
	}
	data, err := os.ReadFile(config.Path())
	if err != nil || !strings.Contains(string(data), `"wordWrap": true`) {
		t.Fatalf("settings.json after toggle = %s err=%v", data, err)
	}
	// Int prompt: Word Wrap Column.
	a.runCommand("settings.openUI")
	a.pickSetting("wordWrapColumn")
	if a.input == nil {
		t.Fatal("int setting should open the input prompt")
	}
	for i := 0; i < len(a.input.Text); i++ {
		a.handleKey(key(tcell.KeyBackspace, 0))
	}
	a.handleKey(key(tcell.KeyBackspace, 0))
	typeText(a, "40")
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.cfg.WordWrapColumn != 40 {
		t.Fatalf("wordWrapColumn = %d", a.cfg.WordWrapColumn)
	}
	// Out-of-range and invalid numbers are rejected.
	a.runCommand("settings.openUI")
	a.pickSetting("tabSize")
	if a.input == nil {
		t.Fatal("tabSize prompt missing")
	}
	for range a.input.Text {
		a.handleKey(key(tcell.KeyBackspace, 0))
	}
	typeText(a, "99")
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.cfg.TabSize != 4 {
		t.Fatalf("out-of-range tabSize accepted: %d", a.cfg.TabSize)
	}
	if !strings.Contains(dump(renderRows(a, 120, 30)), "out of range") {
		t.Fatal("expected range warning toast")
	}
}
