package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

func TestEditorContextMenuLSPActionsCaretPlacementAndSubmenus(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	tab := a.ActiveTab()
	if tab == nil || tab.Buf == nil {
		t.Fatal("main.go tab not open")
	}
	_ = renderCanvas(a, 120, 34)

	// Right-click on line 3, column 4 places the caret there before opening.
	x, y := a.bufferScreenPos(tab, core.Pos{Line: 3, Col: 4})
	a.handleMouse(tcell.NewEventMouse(x, y, tcell.Button3, tcell.ModNone))
	if a.menu == nil {
		t.Fatal("editor context menu did not open")
	}
	if got := tab.Buf.Cursor; got.Line != 3 || got.Col != 4 {
		t.Fatalf("caret after right-click = %+v, want 3:4", got)
	}
	if a.menu.H > 24 {
		t.Fatalf("editor context menu height %d would overflow a 24-row terminal", a.menu.H)
	}
	labels := make([]string, 0, len(a.menu.Items))
	byLabel := map[string]menuItem{}
	for _, it := range a.menu.Items {
		if it.Separator {
			continue
		}
		labels = append(labels, it.Label)
		byLabel[it.Label] = it
	}
	joined := strings.Join(labels, "|")
	for _, want := range []string{
		"Cut", "Copy", "Paste", "Select All",
		"Go to Definition", "Find All References", "Rename Symbol…",
		"Show Code Actions…", "Organize Imports", "Fix All",
		"Format", "Toggle Line Comment", "Transform",
		"Find…", "Find and Replace…", "Go to Line…", "Command Palette",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("editor context menu missing %q: %s", want, joined)
		}
	}
	format, ok := byLabel["Format"]
	if !ok || len(format.Submenu) != 3 {
		t.Fatalf("Format submenu = %+v", format.Submenu)
	}
	subLabels := ""
	for _, it := range format.Submenu {
		subLabels += it.Label + "|"
	}
	for _, want := range []string{"Format Document", "Format Selection", "Format with External Formatter"} {
		if !strings.Contains(subLabels, want) {
			t.Errorf("Format submenu missing %q: %s", want, subLabels)
		}
	}
	transform, ok := byLabel["Transform"]
	if !ok || len(transform.Submenu) < 2 {
		t.Fatalf("Transform submenu = %+v", transform.Submenu)
	}
	transformLabels := ""
	for _, it := range transform.Submenu {
		transformLabels += it.Label + "|"
	}
	for _, want := range []string{"Transform to Uppercase", "Transform to Lowercase", "Sort Lines Ascending", "Trim Trailing Whitespace"} {
		if !strings.Contains(transformLabels, want) {
			t.Errorf("Transform submenu missing %q: %s", want, transformLabels)
		}
	}

	// Submenus open through the same hit-testing/submenu machinery as other menus.
	for i, it := range a.menu.Items {
		if it.Label == "Format" {
			if !a.openSubmenu(a.menu, i) || a.menu.Sub == nil || len(a.menu.Sub.Items) == 0 {
				t.Fatal("Format submenu did not open")
			}
			rows := renderRows(a, 120, 34)
			if !strings.Contains(dump(rows), "Format with External Formatter") {
				t.Fatalf("submenu not rendered:\n%s", dump(rows))
			}
			break
		}
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.menu == nil || a.menu.Sub != nil {
		t.Fatalf("Escape should close only the submenu: menu=%v sub=%v", a.menu != nil, a.menu != nil && a.menu.Sub != nil)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.menu != nil {
		t.Fatal("second Escape should dismiss the menu")
	}

	// Selecting a menu entry runs the mapped command.
	if it, ok := byLabel["Find…"]; ok && it.Run != nil {
		it.Run()
		if a.findBar == nil {
			t.Fatal("Find… menu item did not open the find bar")
		}
		a.closeFindBar()
	} else {
		t.Fatal("Find… menu item missing")
	}

	// Right-clicking inside an existing selection keeps it for Copy / Format
	// Selection; right-clicking outside collapses it and moves the caret.
	tab.Buf.MoveTo(3, 2, false)
	tab.Buf.MoveTo(3, 8, true)
	if !tab.Buf.HasSelection() {
		t.Fatal("selection setup failed")
	}
	_ = renderCanvas(a, 120, 34)
	sx, sy := a.bufferScreenPos(tab, core.Pos{Line: 3, Col: 5})
	a.handleMouse(tcell.NewEventMouse(sx, sy, tcell.Button3, tcell.ModNone))
	if !tab.Buf.HasSelection() {
		t.Fatal("right-click inside selection collapsed it")
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	_ = renderCanvas(a, 120, 34)
	ox, oy := a.bufferScreenPos(tab, core.Pos{Line: 0, Col: 0})
	a.handleMouse(tcell.NewEventMouse(ox, oy, tcell.Button3, tcell.ModNone))
	if tab.Buf.HasSelection() {
		t.Fatal("right-click outside selection should collapse it")
	}
	if got := tab.Buf.Cursor; got.Line != 0 || got.Col != 0 {
		t.Fatalf("caret after outside click = %+v, want 0:0", got)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
}
