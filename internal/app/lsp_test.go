package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
)

func pump(a *App, timeout time.Duration, cond func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		for {
			select {
			case fn := <-a.updates:
				fn()
				continue
			default:
			}
			break
		}
		if cond() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestGoLSPCompletionDiagnosticsHoverAndDefinition(t *testing.T) {
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skip("gopls not installed")
	}
	t.Setenv("OEN_CONFIG_DIR", t.TempDir())
	root := t.TempDir()
	src := `package main

import "fmt"

type Greeter struct{ Name string }

func (g Greeter) Hello() string { return "hi " + g.Name }

func main() {
	g := Greeter{Name: "a"}
	fmt.Println("start")
	var bad int = "oops"
	_ = bad
	_ = g.N
}
`
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/demo\n\ngo 1.23\n"), 0644); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(root, "main.go")
	if err := os.WriteFile(mainPath, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	a := New(nil, config.Default(), root)
	t.Cleanup(a.CloseLSP)
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	if !pump(a, 25*time.Second, func() bool { return a.lspMgr.clients["go"] != nil }) {
		t.Fatal("gopls client did not start")
	}

	// Wait for diagnostics to arrive for the type error.
	if !pump(a, 20*time.Second, func() bool {
		tab := a.ActiveTab()
		if tab == nil {
			return false
		}
		for _, d := range tab.Diags {
			if d.Severity == 1 && d.Source != "syntax" {
				return true
			}
		}
		return false
	}) {
		t.Fatalf("no type-error diagnostics arrived: %+v", a.ActiveTab().Diags)
	}

	lines := strings.Split(src, "\n")
	gLine := -1
	for i, l := range lines {
		if l == "\t_ = g.N" {
			gLine = i
		}
	}
	if gLine < 0 {
		t.Fatal("fixture line not found")
	}

	tab := a.ActiveTab()
	tab.Buf.MoveTo(gLine, len([]rune("\t_ = g.N")), false)
	_ = renderCanvas(a, 130, 34) // record geometry for popup anchoring
	a.handleKey(runeKey("a"))

	if !pump(a, 15*time.Second, func() bool { return a.comp != nil && len(a.comp.Items) > 0 }) {
		t.Fatalf("completion popup did not open (cursor=%+v)", tab.Buf.Cursor)
	}
	hasName := false
	for _, it := range tab2comp(a) {
		if it.Label == "Name" {
			hasName = true
		}
	}
	if !hasName {
		t.Fatalf("completion missing field Name: %+v", tab2comp(a))
	}
	rows := renderRows(a, 130, 34)
	out := dump(rows)
	if !strings.Contains(out, "Name") {
		t.Fatalf("completion popup not drawn\n%s", out)
	}
	if !strings.Contains(out, glyphDiagError+" 1") && !strings.Contains(rows[len(rows)-1], "1") {
		t.Errorf("status line missing diagnostic count: %q", rows[len(rows)-1])
	}

	// Accept the Name completion.
	for i, it := range a.comp.Items {
		if it.Label == "Name" {
			a.comp.Sel = i
		}
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.comp != nil {
		t.Error("popup should close after accepting")
	}
	if got := tab.Buf.Line(gLine); got != "\t_ = g.Name" {
		t.Errorf("line after accept = %q, want %q", got, "\t_ = g.Name")
	}
	// Accepting must not immediately reopen the popup.
	pump(a, 500*time.Millisecond, func() bool { return a.comp != nil })
	if a.comp != nil {
		t.Errorf("completion reopened right after accepting: %+v", a.comp.Items[:min(2, len(a.comp.Items))])
	}
	// The whole completion is one undo step: undo restores the typed prefix.
	if !tab.Buf.Undo() || tab.Buf.Line(gLine) != "\t_ = g.Na" {
		t.Errorf("undo did not restore typed prefix: %q", tab.Buf.Line(gLine))
	}
	if !tab.Buf.Undo() || tab.Buf.Line(gLine) != "\t_ = g.N" {
		t.Errorf("second undo = %q, want original line", tab.Buf.Line(gLine))
	}
	tab.Buf.Redo()
	tab.Buf.Redo()
	if tab.Buf.Line(gLine) != "\t_ = g.Name" {
		t.Errorf("redo = %q", tab.Buf.Line(gLine))
	}

	// Hover over fmt.Println.
	printLine := -1
	for i, l := range lines {
		if strings.Contains(l, "fmt.Println") {
			printLine = i
		}
	}
	tab.Buf.MoveTo(printLine, len([]rune("\tfmt.")), false)
	_ = renderCanvas(a, 130, 34)
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("k"))
	if !pump(a, 15*time.Second, func() bool { return a.hover != nil && len(a.hover.Lines) > 0 }) {
		t.Fatal("hover popup did not open")
	}
	hoverText := strings.Join(a.hover.Lines, " ")
	if !strings.Contains(hoverText, "Println") && !strings.Contains(hoverText, "Print") {
		t.Errorf("hover text = %q, expected Println docs", hoverText)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.hover != nil {
		t.Error("Escape should close hover")
	}

	// Go to definition from fmt.Println.
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("d"))
	if !pump(a, 15*time.Second, func() bool {
		return a.ActiveTab() != nil && a.ActiveTab() != tab
	}) {
		t.Fatal("definition did not open a target tab")
	}
}

func tab2comp(a *App) []CompletionItem {
	if a.comp == nil {
		return nil
	}
	return a.comp.Items
}
