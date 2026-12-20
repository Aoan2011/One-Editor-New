package app

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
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

func TestSplitRightPlaceholderReplacedAndEdited(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.runCommand("split.right")
	if len(a.groups) != 2 || a.activeGroup != 1 {
		t.Fatalf("split right: groups=%d active=%d", len(a.groups), a.activeGroup)
	}
	g1 := a.groups[1]
	if len(a.tabs) != 1 || !a.tabs[0].placeholder || !strings.HasPrefix(tabName(a.tabs[0]), "untitled") {
		t.Fatalf("new group should hold a numbered placeholder: tabs=%d name=%q", len(a.tabs), tabName(a.ActiveTab()))
	}
	rows := renderRows(a, 140, 40)
	out := dump(rows)
	if len(a.geom.groupRects) != 2 || len(a.geom.dividerRects) != 1 {
		t.Fatalf("geometry: groups=%v dividers=%v", a.geom.groupRects, a.geom.dividerRects)
	}
	r0, r1 := a.geom.groupRects[0], a.geom.groupRects[1]
	if r1.X <= r0.X || r0.W <= 0 || r1.W <= 0 {
		t.Fatalf("rects not side by side: %+v %+v", r0, r1)
	}
	if !strings.Contains(dump(rows[r0.Y:r0.Y+3]), "main.go") || !strings.Contains(dump(rows[r1.Y:r1.Y+3]), tabName(g1.Tabs[0])) {
		t.Fatalf("each group should render its own tab strip:/n%s", out)
	}
	if !strings.Contains(out, "package main") {
		t.Fatalf("left group content missing:/n%s", out)
	}

	// Opening a file replaces the untouched placeholder.
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	if len(a.tabs) != 1 || a.tabs[0].placeholder || !strings.HasSuffix(a.tabs[0].Buf.Doc.Path, "README.md") {
		t.Fatalf("placeholder not replaced: %v", tabNamesForGroup(a.groups[1]))
	}
	out = dump(renderRows(a, 140, 40))
	if !strings.Contains(out, "# demo") {
		t.Fatalf("right group content missing:/n%s", out)
	}

	// An edited placeholder stays as its own tab when a file is opened.
	a.runCommand("split.down")
	if len(a.groups) != 3 || a.activeGroup != 2 {
		t.Fatalf("split down: groups=%d active=%d", len(a.groups), a.activeGroup)
	}
	ph := a.ActiveTab()
	if !ph.placeholder {
		t.Fatal("new split should start with a placeholder")
	}
	a.handleKey(runeKey("x"))
	if !ph.Buf.Doc.Dirty {
		t.Fatal("placeholder should become dirty after typing")
	}
	if err := a.OpenPath(filepath.Join(root, "notes/scratch.txt")); err != nil {
		t.Fatal(err)
	}
	if len(a.tabs) != 2 || a.tabs[0] != ph || !strings.HasSuffix(a.tabs[1].Buf.Doc.Path, "scratch.txt") {
		t.Fatalf("edited placeholder should stay: %v", tabNamesForGroup(a.groups[2]))
	}
	// Close Split merges the group's tabs into the neighbour.
	a.runCommand("split.close")
	if len(a.groups) != 2 {
		t.Fatalf("close split groups = %d", len(a.groups))
	}
	if a.activeGroup != 1 || len(a.tabs) != 3 {
		t.Fatalf("merged group: active=%d tabs=%v", a.activeGroup, tabNamesForGroup(a.groups[1]))
	}
	foundDirtyPh := false
	for _, tab := range a.tabs {
		if tab == ph {
			foundDirtyPh = true
		}
	}
	if !foundDirtyPh {
		t.Fatal("edited placeholder lost during Close Split")
	}
}

func tabNamesForGroup(g *Group) []string {
	out := make([]string, len(g.Tabs))
	for i, t := range g.Tabs {
		out[i] = tabName(t)
	}
	return out
}

func TestSplitDownLayoutAndMaxGroups(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.runCommand("split.down")
	renderRows(a, 140, 50)
	if g := a.groups[0]; g.W != a.groups[1].W || a.groups[1].Y <= g.Y {
		t.Fatalf("split down layout: g0=%+v g1=%+v", g, a.groups[1])
	}
	// Fill up to 16 groups.
	for i := 0; i < 30; i++ {
		a.runCommand("split.right")
	}
	if len(a.groups) != 16 {
		t.Fatalf("groups = %d, want cap 16", len(a.groups))
	}
	if !strings.Contains(dump(renderRows(a, 240, 60)), "Maximum of 16") {
		t.Fatal("expected max-groups toast")
	}
	// Closing splits merges until one group remains.
	for i := 0; i < 20; i++ {
		a.runCommand("split.close")
	}
	if len(a.groups) != 1 {
		t.Fatalf("after closing splits groups = %d", len(a.groups))
	}
	if len(a.tabs) != 1 || !strings.HasSuffix(a.tabs[0].Buf.Doc.Path, "main.go") {
		t.Fatalf("merged tabs = %v", tabNames(a))
	}
	if a.activeGroup != 0 {
		t.Fatalf("activeGroup = %d", a.activeGroup)
	}
}

func TestClosingLastTabRemovesGroup(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.runCommand("split.right")
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	if len(a.groups) != 2 || a.activeGroup != 1 {
		t.Fatalf("setup: groups=%d active=%d", len(a.groups), a.activeGroup)
	}
	a.handleKey(key(tcell.KeyCtrlW, tcell.ModCtrl))
	if len(a.groups) != 1 || a.activeGroup != 0 {
		t.Fatalf("after closing last tab: groups=%d active=%d", len(a.groups), a.activeGroup)
	}
	if len(a.tabs) != 1 || !strings.HasSuffix(a.ActiveTab().Buf.Doc.Path, "main.go") {
		t.Fatalf("remaining tabs = %v", tabNames(a))
	}
}

func TestSharedDocumentViewsShareTextHistoryAndSaveState(t *testing.T) {
	a, root := newTestApp(t)
	mainPath := filepath.Join(root, "main.go")
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	a.runCommand("split.openToSide")
	if len(a.groups) != 2 || a.activeGroup != 1 {
		t.Fatalf("openToSide: groups=%d active=%d", len(a.groups), a.activeGroup)
	}
	leftTab := a.groups[0].Tabs[0]
	rightTab := a.groups[1].Tabs[0]
	if leftTab == rightTab {
		t.Fatal("expected two distinct view tabs")
	}
	if leftTab.Buf.Doc != rightTab.Buf.Doc || leftTab.Buf.Hist != rightTab.Buf.Hist {
		t.Fatal("views must share Doc and Hist")
	}
	if rightTab.Buf.Doc.Path != mainPath {
		t.Fatalf("right view path = %q", rightTab.Buf.Doc.Path)
	}
	// Edit in the right view: the left view sees the same text, keeps its own
	// cursor, and shares dirty/save state.
	rightTab.Buf.MoveTo(0, 0, false)
	a.handleKey(runeKey("X"))
	if !strings.HasPrefix(rightTab.Buf.Line(0), "Xpackage main") {
		t.Fatalf("right line = %q", rightTab.Buf.Line(0))
	}
	if !strings.HasPrefix(leftTab.Buf.Line(0), "Xpackage main") {
		t.Fatalf("left view did not see shared text: %q", leftTab.Buf.Line(0))
	}
	if leftTab.Buf.Cursor != (core.Pos{Line: 0, Col: 0}) || rightTab.Buf.Cursor.Col != 1 {
		t.Fatalf("cursors not independent: left=%+v right=%+v", leftTab.Buf.Cursor, rightTab.Buf.Cursor)
	}
	if !leftTab.Buf.Doc.Dirty {
		t.Fatal("save state should be shared")
	}
	// Undo in the left view reverts the edit for both views (shared history).
	a.switchGroup(0)
	a.handleKey(key(tcell.KeyCtrlZ, tcell.ModCtrl))
	if leftTab.Buf.Line(0) != "package main" || rightTab.Buf.Line(0) != "package main" {
		t.Fatalf("undo not shared: left=%q right=%q", leftTab.Buf.Line(0), rightTab.Buf.Line(0))
	}
}

func TestOpenExplorerFileToSide(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.reloadTree()
	idx := -1
	for i, row := range a.tree {
		if row.Node.Rel == "README.md" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("README row not found in %d rows", len(a.tree))
	}
	a.treeSel = idx
	a.focus = focusExplorer
	a.runCommand("split.openExplorerToSide")
	if len(a.groups) != 2 || a.activeGroup != 1 {
		t.Fatalf("explorer to side: groups=%d active=%d", len(a.groups), a.activeGroup)
	}
	if len(a.tabs) != 1 || !strings.HasSuffix(a.tabs[0].Buf.Doc.Path, "README.md") {
		t.Fatalf("side tab = %v", tabNames(a))
	}
	if len(a.groups[0].Tabs) != 1 || !strings.HasSuffix(a.groups[0].Tabs[0].Buf.Doc.Path, "main.go") {
		t.Fatalf("left group tabs = %v", tabNamesForGroup(a.groups[0]))
	}
}

func TestSplitFocusDirectionsAndF6Cycle(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.runCommand("split.right")
	_ = a.OpenPath(filepath.Join(root, "README.md"))
	a.runCommand("split.right")
	_ = a.OpenPath(filepath.Join(root, "notes/scratch.txt"))
	if len(a.groups) != 3 || a.activeGroup != 2 {
		t.Fatalf("setup: groups=%d active=%d", len(a.groups), a.activeGroup)
	}
	renderRows(a, 160, 50)
	if r0, r1, r2 := a.geom.groupRects[0], a.geom.groupRects[1], a.geom.groupRects[2]; !(r0.X < r1.X && r1.X < r2.X) {
		t.Fatalf("rects not ordered: %+v %+v %+v", r0, r1, r2)
	}
	a.runCommand("focus.editorLeft")
	if a.activeGroup != 1 {
		t.Fatalf("focus left from group 2 = %d, want 1", a.activeGroup)
	}
	a.runCommand("focus.editorLeft")
	if a.activeGroup != 0 {
		t.Fatalf("focus left from group 1 = %d, want 0", a.activeGroup)
	}
	a.runCommand("focus.editorRight")
	if a.activeGroup != 1 {
		t.Fatalf("focus right from group 0 = %d, want 1", a.activeGroup)
	}
	// F6 cycles editor groups, sidebar and panel.
	a.switchGroup(0)
	a.focus = focusEditor
	a.handleKey(key(tcell.KeyF6, 0))
	if a.activeGroup != 1 || a.focus != focusEditor {
		t.Fatalf("F6 #1: group=%d focus=%d", a.activeGroup, a.focus)
	}
	a.handleKey(key(tcell.KeyF6, 0))
	if a.activeGroup != 2 {
		t.Fatalf("F6 #2: group=%d", a.activeGroup)
	}
	a.handleKey(key(tcell.KeyF6, 0))
	if a.focus != focusExplorer {
		t.Fatalf("F6 #3 should focus sidebar, focus=%d", a.focus)
	}
	a.handleKey(key(tcell.KeyF6, 0))
	if a.activeGroup != 0 || a.focus != focusEditor {
		t.Fatalf("F6 #4 should wrap to first group: group=%d focus=%d", a.activeGroup, a.focus)
	}
	a.handleKey(key(tcell.KeyF6, tcell.ModShift))
	if a.focus != focusExplorer {
		t.Fatalf("Shift+F6 from first group should focus sidebar, got focus=%d", a.focus)
	}
	// With the panel visible, it joins the cycle after the sidebar.
	a.panelVisible = true
	a.focus = focusEditor
	a.switchGroup(2)
	a.handleKey(key(tcell.KeyF6, 0))
	if a.focus != focusExplorer {
		t.Fatalf("expected sidebar, focus=%d", a.focus)
	}
	a.handleKey(key(tcell.KeyF6, 0))
	if a.focus != focusPanel {
		t.Fatalf("expected panel, focus=%d", a.focus)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.focus != focusEditor {
		t.Fatalf("Escape should leave panel focus, focus=%d", a.focus)
	}
}

func TestDividerDragEqualizeAndContentColumnClicks(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.runCommand("split.right")
	renderRows(a, 140, 40)
	g0, g1 := a.groups[0], a.groups[1]
	w0Before, w1Before := g0.W, g1.W
	if g0.W != g1.W+1 && g1.W != g0.W+1 && g0.W != g1.W {
		t.Fatalf("unexpected initial widths %d/%d", g0.W, g1.W)
	}
	divX := a.geom.dividerRects[0].X
	midY := g0.Y + g0.H/2
	// Press on the divider, drag 20 cells right, then release.
	a.handleMouse(tcell.NewEventMouse(divX, midY, tcell.Button1, tcell.ModNone))
	if a.dragSplit == nil {
		t.Fatal("press on divider should start a resize drag")
	}
	a.handleMouse(tcell.NewEventMouse(divX+20, midY, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(divX+20, midY, tcell.ButtonNone, tcell.ModNone))
	if a.dragSplit != nil {
		t.Fatal("release should end the resize drag")
	}
	renderRows(a, 140, 40)
	if g0.W <= w0Before+10 || g1.W >= w1Before-10 {
		t.Fatalf("divider drag widths: left %d->%d right %d->%d", w0Before, g0.W, w1Before, g1.W)
	}
	// Equalize restores balanced widths.
	a.runCommand("split.equalize")
	renderRows(a, 140, 40)
	if abs(g0.W-g1.W) > 1 {
		t.Fatalf("equalize widths = %d / %d", g0.W, g1.W)
	}
	// Clicking the first content column beside the divider focuses the group
	// on the right (not the divider).
	renderRows(a, 140, 40)
	x := a.geom.dividerRects[0].X + 1
	y := g1.Y + 3
	if a.geom.dividerRects[0].Contains(x, y) {
		t.Fatal("content column overlaps divider")
	}
	a.switchGroup(0)
	a.handleMouse(tcell.NewEventMouse(x, y, tcell.Button1, tcell.ModNone))
	if a.activeGroup != 1 {
		t.Fatalf("click beside divider focused group %d, want 1", a.activeGroup)
	}
}

func TestTabDragReorderCrossGroupAndEscapeCancel(t *testing.T) {
	a, root := newTestApp(t)
	for _, rel := range []string{"main.go", "README.md", "notes/scratch.txt"} {
		if err := a.OpenPath(filepath.Join(root, rel)); err != nil {
			t.Fatal(err)
		}
	}
	renderRows(a, 140, 40)
	if len(a.geom.tabRects) != 3 {
		t.Fatalf("tab rects = %d", len(a.geom.tabRects))
	}
	// Drag README (index 1) to the left of main (index 0).
	r1, r0 := a.geom.tabRects[1], a.geom.tabRects[0]
	a.handleMouse(tcell.NewEventMouse(r1.X+r1.W/2, r1.Y, tcell.Button1, tcell.ModNone))
	if a.dragTab == nil {
		t.Fatal("press on tab should arm a drag")
	}
	a.handleMouse(tcell.NewEventMouse(r0.X+1, r1.Y, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(r0.X+1, r1.Y, tcell.ButtonNone, tcell.ModNone))
	if a.dragTab != nil {
		t.Fatal("drag should finish on release")
	}
	if got := strings.Join(tabNames(a), ","); got != "README.md,main.go,scratch.txt" {
		t.Fatalf("reordered tabs = %s", got)
	}
	if a.active != 0 {
		t.Fatalf("active after reorder = %d, want 0", a.active)
	}

	// Escape cancels a drag in progress.
	renderRows(a, 140, 40)
	rr := a.geom.tabRects[2]
	a.handleMouse(tcell.NewEventMouse(rr.X+rr.W/2, rr.Y, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(1, rr.Y, tcell.Button1, tcell.ModNone))
	if !a.dragMoved {
		t.Fatal("drag should be marked moved")
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.dragTab != nil {
		t.Fatal("Escape should cancel the tab drag")
	}
	a.handleMouse(tcell.NewEventMouse(1, rr.Y, tcell.ButtonNone, tcell.ModNone))
	if got := strings.Join(tabNames(a), ","); got != "README.md,main.go,scratch.txt" {
		t.Fatalf("cancelled drag changed order: %s", got)
	}

	// Cross-group drag: pin and dirty README, then drop it into the group on
	// the right. Pins, unsaved edits and the view move with the tab.
	readme := a.tabs[0]
	readme.Pinned = true
	a.active = 0
	a.focus = focusEditor
	readme.Buf.MoveTo(0, 0, false)
	a.handleKey(runeKey("Z"))
	if !readme.Buf.Doc.Dirty {
		t.Fatal("README should be dirty")
	}
	a.syncGroup()
	a.runCommand("split.right")
	if err := a.OpenPath(filepath.Join(root, "internal/util.go")); err != nil {
		t.Fatal(err)
	}
	renderRows(a, 160, 44)
	left, right := a.groups[0], a.groups[1]
	lr := left.tabRects[0]
	a.handleMouse(tcell.NewEventMouse(lr.X+lr.W/2, lr.Y, tcell.Button1, tcell.ModNone))
	if a.dragTab != readme {
		t.Fatalf("drag tab = %v, want README", a.dragTab)
	}
	// Drop over the right group's editor area (append).
	dropX, dropY := right.X+right.W/2, right.Y+3
	a.handleMouse(tcell.NewEventMouse(dropX, dropY, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(dropX, dropY, tcell.ButtonNone, tcell.ModNone))
	if len(left.Tabs) != 2 {
		t.Fatalf("left group should keep 2 tabs: %v", tabNamesForGroup(left))
	}
	if len(right.Tabs) != 2 || right.Tabs[1] != readme {
		t.Fatalf("right group tabs = %v", tabNamesForGroup(right))
	}
	if !readme.Pinned || !readme.Buf.Doc.Dirty {
		t.Fatal("pin and unsaved state must move with the tab")
	}
	if a.activeGroup != 1 || a.ActiveTab() != readme {
		t.Fatalf("active after cross-group drag: group=%d tab=%q", a.activeGroup, tabName(a.ActiveTab()))
	}
	out := dump(renderRows(a, 160, 44))
	if !strings.Contains(out, "Z# demo") && !strings.Contains(out, "# demoZ") {
		t.Fatalf("moved dirty content not rendered:/n%s", out)
	}
}

func TestDragLastTabRemovesEmptySourceGroup(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.runCommand("split.right")
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	renderRows(a, 160, 44)
	left, right := a.groups[0], a.groups[1]
	lr := left.tabRects[0]
	a.handleMouse(tcell.NewEventMouse(lr.X+lr.W/2, lr.Y, tcell.Button1, tcell.ModNone))
	dx, dy := right.X+right.W/2, right.Y+3
	a.handleMouse(tcell.NewEventMouse(dx, dy, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(dx, dy, tcell.ButtonNone, tcell.ModNone))
	if len(a.groups) != 1 {
		t.Fatalf("empty source group should be removed, groups=%d", len(a.groups))
	}
	if len(a.tabs) != 2 || !strings.HasSuffix(a.tabs[0].Buf.Doc.Path, "README.md") || !strings.HasSuffix(a.tabs[1].Buf.Doc.Path, "main.go") {
		t.Fatalf("tabs after move = %v", tabNames(a))
	}
	if a.ActiveTab() != a.tabs[1] {
		t.Fatalf("dropped tab should be active, active=%d", a.active)
	}
}

func TestMoveTabToOtherGroupCommand(t *testing.T) {
	a, root := newTestApp(t)
	for _, rel := range []string{"main.go", "README.md"} {
		if err := a.OpenPath(filepath.Join(root, rel)); err != nil {
			t.Fatal(err)
		}
	}
	a.active = 0
	a.runCommand("split.moveToOtherGroup")
	if len(a.groups) != 2 {
		t.Fatalf("groups = %d", len(a.groups))
	}
	// The active tab (main.go) moves to the other group; README.md stays.
	if len(a.groups[0].Tabs) != 1 || !strings.HasSuffix(a.groups[0].Tabs[0].Buf.Doc.Path, "README.md") {
		t.Fatalf("source group = %v", tabNamesForGroup(a.groups[0]))
	}
	if len(a.groups[1].Tabs) != 1 || !strings.HasSuffix(a.groups[1].Tabs[0].Buf.Doc.Path, "main.go") {
		t.Fatalf("destination group = %v", tabNamesForGroup(a.groups[1]))
	}
}

// --- session restore (T2-06) ---

func newSessionApp(t *testing.T, root string, restore bool) *App {
	t.Helper()
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	cfg.RestoreTabs = restore
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	return a
}

func TestSessionSaveRestoreLayoutTabsAndClear(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", cfgDir)
	root := t.TempDir()
	files := map[string]string{
		"main.go":       "package main\n\nfunc main() {\n\tprintln(1)\n}\n",
		"README.md":     "# demo\n",
		"extra/util.go": "package extra\n\nfunc Util() {}\n",
	}
	for rel, body := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := newSessionApp(t, root, true)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	// Pin README, move the main tab cursor and scroll position, add an unsaved
	// change that must NOT persist and a dirty untitled tab that is skipped.
	mainTab := a.groups[0].Tabs[0]
	readmeTab := a.groups[0].Tabs[1]
	readmeTab.Pinned = true
	mainTab.Buf.MoveTo(0, 0, false)
	mainTab.Buf.InsertRune('Z') // unsaved edit
	mainTab.Buf.MoveTo(2, 1, false)
	mainTab.Top = 1
	a.NewScratch()
	a.ActiveTab().Buf.InsertRune('u')
	// Split right and open util.go into the new group.
	a.switchGroup(0)
	a.active = 0
	a.runCommand("split.right")
	if err := a.OpenPath(filepath.Join(root, "extra/util.go")); err != nil {
		t.Fatal(err)
	}
	if len(a.groups) != 2 || a.activeGroup != 1 {
		t.Fatalf("setup groups=%d active=%d", len(a.groups), a.activeGroup)
	}
	a.saveSession()
	data, err := os.ReadFile(filepath.Join(theme.Dir(), "sessions", sessionName(root)))
	if err != nil {
		t.Fatalf("session file not written: %v", err)
	}
	var sf sessionFile
	if err := json.Unmarshal(data, &sf); err != nil {
		t.Fatal(err)
	}
	if len(sf.Groups) != 2 || sf.ActiveGroup != 1 || sf.Layout == nil || sf.Layout.Dir != splitRight {
		t.Fatalf("session file = %+v", sf)
	}
	for _, g := range sf.Groups {
		for _, tab := range g.Tabs {
			if tab.Path == "" {
				t.Fatalf("untitled tab saved: %+v", tab)
			}
		}
	}

	// Restore in a fresh app: layout, groups, pins and view positions return;
	// unsaved changes are reloaded from disk and untitled tabs are gone.
	b := newSessionApp(t, root, true)
	if !b.RestoreSession() {
		t.Fatal("RestoreSession returned false")
	}
	if len(b.groups) != 2 || b.activeGroup != 1 {
		t.Fatalf("restored groups=%d active=%d", len(b.groups), b.activeGroup)
	}
	if len(b.groups[0].Tabs) != 2 || len(b.groups[1].Tabs) != 1 {
		t.Fatalf("restored tabs: %v / %v", tabNamesForGroup(b.groups[0]), tabNamesForGroup(b.groups[1]))
	}
	rm := b.groups[0].Tabs[1]
	if !rm.Pinned || rm.Buf.Doc.Path != filepath.Join(root, "README.md") {
		t.Fatalf("restored README tab = %+v pinned=%v", rm, rm.Pinned)
	}
	mt := b.groups[0].Tabs[0]
	if mt.Buf.Line(0) != "package main" || mt.Buf.Doc.Dirty {
		t.Fatalf("unsaved edit leaked into restore: %q dirty=%v", mt.Buf.Line(0), mt.Buf.Doc.Dirty)
	}
	if mt.Buf.Cursor != (core.Pos{Line: 2, Col: 1}) || mt.Top != 1 {
		t.Fatalf("main view state cursor=%+v top=%d", mt.Buf.Cursor, mt.Top)
	}
	if b.groups[1].Tabs[0].Buf.Doc.Path != filepath.Join(root, "extra/util.go") {
		t.Fatalf("second group tab = %q", b.groups[1].Tabs[0].Buf.Doc.Path)
	}
	renderRows(b, 140, 40)
	if len(b.geom.groupRects) != 2 || len(b.geom.dividerRects) != 1 {
		t.Fatalf("restored layout did not render splits: %v", b.geom.groupRects)
	}

	// Closing all saved tabs clears the record. Pinned tabs are kept by
	// Close All Saved (ttt semantics), so unpin first.
	rm.Pinned = false
	b.switchGroup(0)
	b.runCommand("tab.closeAllSaved")
	b.runCommand("tab.closeAllSaved")
	b.saveSession()
	if _, err := os.Stat(filepath.Join(theme.Dir(), "sessions", sessionName(root))); !os.IsNotExist(err) {
		t.Fatalf("session file should be cleared after closing all tabs, err=%v", err)
	}
	c := newSessionApp(t, root, true)
	if c.RestoreSession() {
		t.Fatal("nothing should be restored after closing all tabs")
	}

	// Session: Clear Saved Tabs removes the record and pauses saving.
	d := newSessionApp(t, root, true)
	if err := d.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	d.saveSession()
	d.runCommand("session.clear")
	if _, err := os.Stat(filepath.Join(theme.Dir(), "sessions", sessionName(root))); !os.IsNotExist(err) {
		t.Fatalf("clear should remove the session file")
	}
	d.saveSession()
	if _, err := os.Stat(filepath.Join(theme.Dir(), "sessions", sessionName(root))); !os.IsNotExist(err) {
		t.Fatal("saving should be paused after clear")
	}
}

func TestSessionDisabledAndValidation(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", cfgDir)
	root := t.TempDir()
	path := filepath.Join(root, "a.txt")
	if err := os.WriteFile(path, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// restoreTabs off: nothing saved, nothing restored.
	a := newSessionApp(t, root, false)
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	a.saveSession()
	if _, err := os.Stat(filepath.Join(theme.Dir(), "sessions", sessionName(root))); !os.IsNotExist(err) {
		t.Fatal("session should not be written when restoreTabs is off")
	}
	if a.RestoreSession() {
		t.Fatal("RestoreSession should be a no-op when restoreTabs is off")
	}

	// Missing files are skipped; corrupt files are ignored.
	on := newSessionApp(t, root, true)
	missing := filepath.Join(root, "gone.txt")
	sf := sessionFile{Root: root, SavedAt: time.Now(), ActiveGroup: 0, Groups: []sessionGroup{{
		Tabs:   []sessionTab{{Path: missing}, {Path: path, Line: 0, Col: 0}},
		Active: 1,
	}}}
	writeSessionFile(t, root, sf)
	if !on.RestoreSession() {
		t.Fatal("restore should succeed with one valid tab")
	}
	if len(on.tabs) != 1 || on.tabs[0].Buf.Doc.Path != path {
		t.Fatalf("restored tabs = %v", tabNames(on))
	}
	if err := os.WriteFile(filepath.Join(theme.Dir(), "sessions", sessionName(root)), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fresh := newSessionApp(t, root, true); fresh.RestoreSession() {
		t.Fatal("corrupt session should be ignored")
	}
}

func TestSessionCapsAndPruning(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", cfgDir)
	root := t.TempDir()
	// 130 tiny files: restore caps at 128 tabs.
	var tabs []sessionTab
	for i := 0; i < 130; i++ {
		p := filepath.Join(root, "f"+itoa(i)+".txt")
		if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		tabs = append(tabs, sessionTab{Path: p})
	}
	writeSessionFile(t, root, sessionFile{Root: root, SavedAt: time.Now(), Groups: []sessionGroup{{Tabs: tabs}}})
	a := newSessionApp(t, root, true)
	if !a.RestoreSession() {
		t.Fatal("restore failed")
	}
	if len(a.tabs) != sessionMaxTabs {
		t.Fatalf("restored %d tabs, want cap %d", len(a.tabs), sessionMaxTabs)
	}

	// Pruning: old sessions (>30 days) are removed and at most 32 files stay.
	dir := filepath.Join(theme.Dir(), "sessions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-(sessionMaxAgeDays + 2) * 24 * time.Hour)
	oldPath := filepath.Join(dir, "old.json")
	if err := os.WriteFile(oldPath, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(oldPath, old, old); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 40; i++ {
		p := filepath.Join(dir, "s"+itoa(i)+".json")
		if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		mt := time.Now().Add(time.Duration(i) * time.Second)
		_ = os.Chtimes(p, mt, mt)
	}
	pruneSessionFiles()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) > sessionMaxFiles {
		t.Fatalf("kept %d session files, want <= %d", len(entries), sessionMaxFiles)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatal("old session file should be pruned")
	}
}

func sessionName(root string) string {
	sum := sha1.Sum([]byte(root))
	return hex.EncodeToString(sum[:])[:16] + ".json"
}

func writeSessionFile(t *testing.T, root string, sf sessionFile) {
	t.Helper()
	dir := filepath.Join(theme.Dir(), "sessions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(sf)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, sessionName(root)), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

var _ = tcell.KeyF6
