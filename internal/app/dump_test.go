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
