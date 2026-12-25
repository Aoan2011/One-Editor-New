package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestContextMenuSubmenuSeparatorChecksAndKeys(t *testing.T) {
	a, _ := newTestApp(t)
	renderRows(a, 120, 34)
	opened, picked := 0, 0
	items := []menuItem{
		{Label: "First", Run: func() { picked = 1 }},
		{Separator: true},
		{Label: "Disabled", Disabled: true, Run: func() { t.Error("disabled item ran") }},
		{Label: "Open with", Submenu: []menuItem{
			{Label: "Alpha", Checked: true, Run: func() { opened = 1 }},
			{Label: "Beta", Radio: false, Checked: false, Run: func() { opened = 2 }},
		}},
		{Label: "Show Hidden", Checked: false, Run: func() { picked = 2 }},
	}
	a.openContextMenu("Test", items, 4, 2)
	if a.menu == nil || a.menu.Sel != 0 {
		t.Fatalf("open menu sel = %+v", a.menu)
	}
	// Down skips the separator and the disabled entry straight to the submenu parent.
	a.handleKey(key(tcell.KeyDown, 0))
	if a.menu.Sel != 3 {
		t.Fatalf("Down from 0 = %d, want 3 (skip separator/disabled)", a.menu.Sel)
	}
	// Right opens the submenu; its first selectable entry is selected.
	a.handleKey(key(tcell.KeyRight, 0))
	if a.menu.Sub == nil || a.menu.Sub.Sel != 0 {
		t.Fatalf("submenu not opened: %+v", a.menu.Sub)
	}
	// Rendering includes the nested menu, check marks and separator glyphs.
	out := dump(renderRows(a, 120, 34))
	for _, want := range []string{"Open with", "Alpha", "Beta", "✓", "▸", "─"} {
		if !strings.Contains(out, want) {
			t.Errorf("menu render missing %q\n%s", want, out)
		}
	}
	// Down in the submenu, Left closes it back to the parent.
	a.handleKey(key(tcell.KeyDown, 0))
	if a.menu.Sub.Sel != 1 {
		t.Fatalf("submenu Down sel = %d, want 1", a.menu.Sub.Sel)
	}
	a.handleKey(key(tcell.KeyLeft, 0))
	if a.menu.Sub != nil {
		t.Fatal("Left should close the submenu")
	}
	// Escape closes only the active level; Enter runs leaf items and closes all.
	a.handleKey(key(tcell.KeyRight, 0))
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.menu != nil || opened != 1 {
		t.Fatalf("submenu Enter: menu=%v opened=%d", a.menu != nil, opened)
	}
	// Mouse: click the parent opens the submenu, then click the second child.
	a.openContextMenu("Test", items, 4, 2)
	renderRows(a, 120, 34)
	m := a.menu
	a.handleMouse(tcell.NewEventMouse(m.X+2, m.Y+1+3, tcell.Button1, tcell.ModNone))
	if a.menu == nil || a.menu.Sub == nil {
		t.Fatal("mouse click should open the submenu")
	}
	renderRows(a, 120, 34)
	sub := a.menu.Sub
	a.handleMouse(tcell.NewEventMouse(sub.X+2, sub.Y+1+1, tcell.Button1, tcell.ModNone))
	if a.menu != nil || opened != 2 {
		t.Fatalf("mouse submenu click: menu=%v opened=%d", a.menu != nil, opened)
	}
	// Escape at root closes everything.
	a.openContextMenu("Test", items, 4, 2)
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.menu != nil || picked != 1 {
		t.Fatalf("root Enter: menu=%v picked=%d", a.menu != nil, picked)
	}
}

func TestFormDialogEditingValidationAndSubmit(t *testing.T) {
	a, _ := newTestApp(t)
	renderRows(a, 120, 34)
	submitted := map[string]string{}
	attempts := 0
	d := &formDialog{
		Title:       "Add App",
		Description: "Launch a program from the Apps sidebar.",
		Fields: []formField{
			{Key: "name", Label: "Name", Kind: formText, Required: true},
			{Key: "command", Label: "Command", Kind: formText, Required: true},
			{Key: "location", Label: "Location", Kind: formEnum, Value: "editor", Options: []string{"editor", "panel"}},
			{Key: "openWith", Label: "Show in Open with", Kind: formBool, Checked: true},
		},
		SubmitLabel: "Add App",
		OnSubmit: func(v map[string]string) error {
			attempts++
			if strings.TrimSpace(v["name"]) == "" {
				return errors.New("Name is required")
			}
			submitted = v
			return nil
		},
	}
	a.openForm(d)
	out := dump(renderRows(a, 120, 34))
	for _, want := range []string{"Add App", "Name", "Command", "Location", "editor", "Show in Open with", "[✓]", "Add App"} {
		if !strings.Contains(out, want) {
			t.Errorf("form render missing %q\n%s", want, out)
		}
	}
	// Typing fills the focused name field.
	typeText(a, "edamame")
	// Tab moves to Command, edit with backspace/delete/home/end.
	a.handleKey(key(tcell.KeyTab, 0))
	typeText(a, "edamame")
	a.handleKey(key(tcell.KeyHome, 0))
	a.handleKey(key(tcell.KeyDelete, 0))
	if d.Fields[1].Value != "damame" {
		t.Fatalf("Delete at Home = %q, want damame", d.Fields[1].Value)
	}
	typeText(a, "e")
	a.handleKey(key(tcell.KeyEnd, 0))
	typeText(a, "!")
	a.handleKey(key(tcell.KeyBackspace2, 0))
	if d.Fields[1].Value != "edamame" {
		t.Fatalf("command editing = %q, want edamame", d.Fields[1].Value)
	}
	// Enum field cycles with Right/Left and wraps.
	a.handleKey(key(tcell.KeyTab, 0))
	a.handleKey(key(tcell.KeyRight, 0))
	if d.Fields[2].Value != "panel" {
		t.Fatalf("location Right = %q, want panel", d.Fields[2].Value)
	}
	a.handleKey(key(tcell.KeyLeft, 0))
	if d.Fields[2].Value != "editor" {
		t.Fatalf("location Left = %q, want editor", d.Fields[2].Value)
	}
	// Bool toggles with Enter/Space.
	a.handleKey(key(tcell.KeyTab, 0))
	a.handleKey(key(tcell.KeyEnter, 0))
	if d.Fields[3].Checked {
		t.Fatal("openWith should toggle off")
	}
	a.handleKey(runeKey(" "))
	if !d.Fields[3].Checked {
		t.Fatal("openWith should toggle back on")
	}
	// Enter on the last field submits. Validation failure keeps the dialog open.
	d.Fields[0].Value = ""
	a.form = d
	d.Focus = 0
	for i := 0; i < len(d.Fields); i++ {
		a.handleKey(key(tcell.KeyDown, 0))
	}
	// Focus is now on Submit.
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.form == nil || attempts != 1 || !strings.Contains(d.Error, "Name is required") {
		t.Fatalf("validation: form=%v attempts=%d error=%q", a.form != nil, attempts, d.Error)
	}
	if !strings.Contains(dump(renderRows(a, 120, 34)), "Name is required") {
		t.Fatal("validation error not rendered")
	}
	// Fill the name via Up navigation (submit -> openWith -> location -> command -> name) and submit.
	a.handleKey(key(tcell.KeyUp, 0)) // openWith
	a.handleKey(key(tcell.KeyUp, 0)) // location
	a.handleKey(key(tcell.KeyUp, 0)) // command
	a.handleKey(key(tcell.KeyUp, 0)) // name
	typeText(a, "edamame")
	a.handleKey(key(tcell.KeyTab, 0))
	a.handleKey(key(tcell.KeyTab, 0))
	a.handleKey(key(tcell.KeyTab, 0))
	a.handleKey(key(tcell.KeyTab, 0)) // submit
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.form != nil || attempts != 2 {
		t.Fatalf("submit: form=%v attempts=%d", a.form != nil, attempts)
	}
	want := map[string]string{"name": "edamame", "command": "edamame", "location": "editor", "openWith": "true"}
	if !formValuesEqual(submitted, want) {
		t.Fatalf("submitted values = %v, want %v", submitted, want)
	}
	// Escape cancels; mouse clicks toggle and activate buttons.
	cancelled := 0
	d2 := &formDialog{Title: "Test", Fields: []formField{
		{Key: "flag", Label: "Flag", Kind: formBool},
		{Key: "mode", Label: "Mode", Kind: formEnum, Value: "a", Options: []string{"a", "b"}},
	}, CancelLabel: "Close", OnCancel: func() { cancelled++ }}
	a.openForm(d2)
	renderRows(a, 120, 34)
	a.handleMouse(tcell.NewEventMouse(d2.fieldRects[0].X+1, d2.fieldRects[0].Y, tcell.Button1, tcell.ModNone))
	if !d2.Fields[0].Checked {
		t.Fatal("mouse click on bool field should toggle it")
	}
	a.handleMouse(tcell.NewEventMouse(d2.fieldRects[1].X+d2.W-3, d2.fieldRects[1].Y, tcell.Button1, tcell.ModNone))
	if d2.Fields[1].Value != "b" {
		t.Fatalf("mouse enum click = %q, want b", d2.Fields[1].Value)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.form != nil || cancelled != 1 {
		t.Fatalf("Escape cancel: form=%v cancelled=%d", a.form != nil, cancelled)
	}
}
