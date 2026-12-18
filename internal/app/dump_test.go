package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v3"
)

// TestDumpFrames is a development helper: set OEN_DUMP=1 to print frames.
func TestDumpFrames(t *testing.T) {
	if os.Getenv("OEN_DUMP") == "" {
		t.Skip("set OEN_DUMP=1 to print frames")
	}
	a, root := newTestApp(t)
	fmt.Println("=== DASHBOARD 110x32 ===")
	fmt.Println(dump(renderRows(a, 110, 32)))

	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.ActiveTab().Buf.MoveTo(8, 1, false)
	fmt.Println("=== EDITOR 120x30 ===")
	fmt.Println(dump(renderRows(a, 120, 30)))

	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	fmt.Println("=== WHICHKEY 120x30 ===")
	fmt.Println(dump(renderRows(a, 120, 30)))
	a.handleKey(key(tcell.KeyEscape, 0))

	a.handleKey(key(tcell.KeyCtrlP, tcell.ModCtrl))
	for _, r := range "mai" {
		a.handleKey(runeKey(string(r)))
	}
	fmt.Println("=== QUICK OPEN 120x30 ===")
	fmt.Println(dump(renderRows(a, 120, 30)))
}

func TestDumpOverlays(t *testing.T) {
	if os.Getenv("OEN_DUMP") == "" {
		t.Skip("set OEN_DUMP=1 to print frames")
	}
	a, root := newTestApp(t)
	_ = a.OpenPath(filepath.Join(root, "main.go"))
	tab := a.ActiveTab()
	tab.Buf.MoveTo(4, 14, false)
	tab.Diags = []Diagnostic{{Line: 3, Col: 0, Severity: 2, Message: "unused"}, {Line: 8, Col: 1, Severity: 1, Message: "oops"}}
	a.branch = "main"
	a.isGit = true
	_ = renderCanvas(a, 120, 30)
	a.comp = &Completion{
		X: a.geom.editorX + a.geom.gutterW + 20, Y: 2,
		Items: []CompletionItem{
			{Label: "greet", KindGlyph: "\uea8c", KindColor: "blue", Detail: "func(name string) string", InsertText: "greet", Doc: "greet returns a greeting for the given name.\n\nParameters:/nname: the person to greet"},
			{Label: "greetAll", KindGlyph: "\uea8c", KindColor: "blue", Detail: "func(names ...string)", InsertText: "greetAll"},
			{Label: "grep", KindGlyph: "\uea8c", KindColor: "blue", InsertText: "grep"},
		},
	}
	fmt.Println("=== COMPLETION 120x30 ===")
	fmt.Println(dump(renderRows(a, 120, 30)))
	a.comp = nil
	tab.Buf.MoveTo(4, 6, false)
	_ = renderCanvas(a, 120, 30)
	a.hover = &Hover{Lines: []string{"func greet(name string) string", "", "greet returns a greeting for the given name."}, X: 40, Y: 12}
	fmt.Println("=== HOVER 120x30 ===")
	fmt.Println(dump(renderRows(a, 120, 30)))
}
