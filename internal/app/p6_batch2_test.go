package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/lsp"
)

func TestExpandSnippet(t *testing.T) {
	cases := []struct {
		src    string
		want   string
		offset int
	}{
		{"Name", "Name", 4},
		{"for ${1:i} := 0; ${1:i} < ${2:n}; ${1:i}++ {\n\t$0\n}", "for i := 0; i < n; i++ {\n\t\n}", 4},
		{"${1|one,two|} = $2", "one = ", 0},
		{"func ${1:name}(${2:arg}) ${3:string}", "func name(arg) string", 5},
		{"cost \\$5 \\}", "cost $5 }", 9},
		{"${1:x} ${0:end}", "x end", 0},
	}
	for _, tc := range cases {
		got, off := expandSnippet(tc.src)
		if got != tc.want || off != tc.offset {
			t.Errorf("expandSnippet(%q) = (%q, %d), want (%q, %d)", tc.src, got, off, tc.want, tc.offset)
		}
	}
}

func TestCompletionLiveFilteringAndAccept(t *testing.T) {
	a, root := newTestApp(t)
	path := filepath.Join(root, "comp.go")
	if err := os.WriteFile(path, []byte("package comp\n\nfunc main() {\n\tpri\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	tb.Buf.MoveTo(3, 6, false)
	items := []lsp.CompletionItem{
		{Label: "Println", InsertText: "Println"},
		{Label: "Printf", InsertText: "Printf"},
		{Label: "Sprintf", InsertText: "Sprintf"},
		{Label: "Alpha", InsertText: "Alpha"},
	}
	a.showCompletion(tb, nil, items)
	if a.comp == nil || len(a.comp.Items) != 4 {
		t.Fatalf("popup not shown: %+v", a.comp)
	}
	// Typing extends the identifier and filters live without closing the popup.
	typeText(a, "n")
	if a.comp == nil {
		t.Fatal("popup closed while typing identifier")
	}
	if got := tb.Buf.Line(3); got != "\tprin" {
		t.Fatalf("line = %q, want prinline prefix typed", got)
	}
	labels := compLabels(a)
	if len(labels) == 0 || labels[0] != "Println" {
		t.Fatalf("filtered labels = %v, want Println first", labels)
	}
	for _, l := range labels {
		if l == "Alpha" {
			t.Fatalf("Alpha should be filtered out: %v", labels)
		}
	}
	// A query with no matches hides all rows but keeps the popup so backspace
	// can bring candidates back.
	typeText(a, "z")
	if a.comp == nil {
		t.Fatal("popup should stay open with zero matches")
	}
	if len(a.comp.Items) != 0 {
		t.Fatalf("expected zero matches, got %v", compLabels(a))
	}
	a.handleKey(key(tcell.KeyBackspace2, 0))
	if a.comp == nil || len(a.comp.Items) == 0 || a.comp.Items[0].Label != "Println" {
		t.Fatalf("backspace did not restore candidates: %+v", a.comp)
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.comp != nil {
		t.Fatal("popup should close after accept")
	}
	if got := tb.Buf.Line(3); got != "\tPrintln" {
		t.Fatalf("after accept line = %q, want Println", got)
	}
	if !tb.Buf.Undo() || tb.Buf.Line(3) != "\tprin" {
		t.Fatalf("undo after accept = %q, want typed prefix restored", tb.Buf.Line(3))
	}
}

func compLabels(a *App) []string {
	if a.comp == nil {
		return nil
	}
	out := make([]string, 0, len(a.comp.Items))
	for _, it := range a.comp.Items {
		out = append(out, it.Label)
	}
	return out
}

func TestCompletionSnippetExpandsAndPlacesCursor(t *testing.T) {
	a, root := newTestApp(t)
	path := filepath.Join(root, "snip.go")
	if err := os.WriteFile(path, []byte("package snip\n\nfunc main() {\n\t\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	tb.Buf.MoveTo(3, 1, false)
	a.showCompletion(tb, nil, []lsp.CompletionItem{{
		Label:            "for",
		InsertText:       "for ${1:i} := 0; ${1:i} < ${2:n}; ${1:i}++ {\n\t$0\n}",
		InsertTextFormat: 2,
	}})
	a.handleKey(key(tcell.KeyTab, 0))
	if got := tb.Buf.Line(3); got != "\tfor i := 0; i < n; i++ {" {
		t.Fatalf("snippet line = %q", got)
	}
	if got := tb.Buf.Line(4); got != "\t" {
		t.Fatalf("snippet body line = %q", got)
	}
	if got := tb.Buf.Line(5); got != "}" {
		t.Fatalf("snippet close line = %q", got)
	}
	if tb.Buf.Cursor.Line != 3 || tb.Buf.Cursor.Col != 5 {
		t.Fatalf("cursor = %+v, want line 3 col 5 (first tabstop)", tb.Buf.Cursor)
	}
}

func TestPathCompletionListsFiltersAcceptsAndDisables(t *testing.T) {
	a, root := newTestApp(t)
	if err := os.WriteFile(filepath.Join(root, "alpha.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "beta.go"), []byte("package b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	doc := filepath.Join(root, "pathdoc.txt")
	if err := os.WriteFile(doc, []byte("x\n\n\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(doc); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	tb.Buf.MoveTo(1, 0, false)
	typeText(a, "./")
	if a.comp == nil || !a.comp.pathMode {
		t.Fatalf("path completion did not open: %+v", a.comp)
	}
	if len(a.comp.Items) == 0 || a.comp.Items[0].Label != "dir/" {
		t.Fatalf("dir should sort first: %v", compLabels(a))
	}
	typeText(a, "al")
	if a.comp == nil || len(a.comp.Items) != 1 || a.comp.Items[0].Label != "alpha.txt" {
		t.Fatalf("filtered path candidates = %v", compLabels(a))
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.comp != nil {
		t.Fatal("path popup should close after accept")
	}
	if got := tb.Buf.Line(1); got != "./alpha.txt" {
		t.Fatalf("accepted path line = %q", got)
	}

	// Directories accept with a trailing separator, then complete their children.
	tb.Buf.MoveTo(2, 0, false)
	if err := os.WriteFile(filepath.Join(root, "dir", "inner.txt"), []byte("i"), 0o644); err != nil {
		t.Fatal(err)
	}
	typeText(a, "./d")
	if a.comp == nil {
		t.Fatal("path popup for dir not opened")
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if got := tb.Buf.Line(2); got != "./dir/" {
		t.Fatalf("dir accept line = %q", got)
	}

	// The feature can be turned off through autocomplete.pathCompletion.
	off := false
	a.cfg.Autocomplete.PathCompletion = &off
	tb.Buf.MoveTo(3, 0, false)
	typeText(a, "./")
	if a.comp != nil {
		t.Fatalf("path completion opened while disabled: %v", compLabels(a))
	}
}

func TestSignatureHelpTriggerCyclesAndCloses(t *testing.T) {
	a, root := newTestApp(t)
	path := filepath.Join(root, "sig.go")
	if err := os.WriteFile(path, []byte("package sig\n\nfunc main() {\n\tfmt.Printf(\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	tb.Buf.MoveTo(3, len([]rune("\tfmt.Printf(")), false)
	var gotTrigger string
	a.signatureHelpFn = func(t *Tab, trigger string) (*lsp.SignatureHelp, error) {
		gotTrigger = trigger
		return &lsp.SignatureHelp{
			Signatures: []lsp.SignatureInformation{
				{Label: "Printf(format string, a ...any) (n int, err error)", Documentation: "Printf formats according to a format specifier.",
					Parameters: []lsp.ParameterInformation{{Label: "format string"}, {Label: "a ...any"}}},
				{Label: "Printf(format string) (n int, err error)",
					Parameters: []lsp.ParameterInformation{{Label: "format string"}}},
			},
			ActiveSignature: 0,
			ActiveParameter: 1,
		}, nil
	}
	_ = renderRows(a, 120, 32)
	// Typing "(" triggers signature help automatically through afterEdit.
	typeText(a, "(")
	if gotTrigger != "(" {
		t.Fatalf("trigger = %q", gotTrigger)
	}
	if a.sigHelp == nil || len(a.sigHelp.Signatures) != 2 || a.sigHelp.Active != 0 || a.sigHelp.ActiveParam != 1 {
		t.Fatalf("signature state = %+v", a.sigHelp)
	}
	out := dump(renderRows(a, 120, 32))
	if !strings.Contains(out, "Printf(format string") {
		t.Fatalf("signature popup not rendered:\n%s", out)
	}
	if !strings.Contains(out, "1/2") {
		t.Fatalf("overload indicator missing:\n%s", out)
	}
	// Alt+Down cycles overloads and clamps the active parameter.
	a.handleKey(key(tcell.KeyDown, tcell.ModAlt))
	if a.sigHelp == nil || a.sigHelp.Active != 1 || a.sigHelp.ActiveParam != 0 {
		t.Fatalf("after Alt+Down: %+v", a.sigHelp)
	}
	a.handleKey(key(tcell.KeyUp, tcell.ModAlt))
	if a.sigHelp == nil || a.sigHelp.Active != 0 {
		t.Fatalf("after Alt+Up: %+v", a.sigHelp)
	}
	// Escape closes it.
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.sigHelp != nil {
		t.Fatal("Escape should close signature help")
	}

	// A closing paren dismisses the popup after the edit.
	a.triggerSignatureHelp(tb, ",")
	if a.sigHelp == nil {
		t.Fatal("signature help did not reopen")
	}
	typeText(a, ")")
	if a.sigHelp != nil {
		t.Fatal("typing ) should close signature help")
	}

	// autocomplete.signatureHelp=false disables requests.
	off := false
	a.cfg.Autocomplete.SignatureHelp = &off
	a.triggerSignatureHelp(tb, "(")
	if a.sigHelp != nil {
		t.Fatal("signature help shown while disabled")
	}
}

func TestNavigationMultiResultPickerSingleJumpAndStaleDiscard(t *testing.T) {
	a, root := newTestApp(t)
	f1 := filepath.Join(root, "target1.go")
	f2 := filepath.Join(root, "target2.go")
	if err := os.WriteFile(f1, []byte("package t\n\nfunc One() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("package t\nfunc Two() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(root, "main.go")
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	var kindAsked string
	a.navigateFn = func(t *Tab, kind string) ([]lsp.Location, error) {
		kindAsked = kind
		return []lsp.Location{
			{Path: f1, Line: 2, Col: 1},
			{Path: f2, Line: 1, Col: 0},
		}, nil
	}
	a.runCommand("editor.goToDefinition")
	if kindAsked != navDefinition {
		t.Fatalf("kind = %q, want definition", kindAsked)
	}
	if a.locPicker == nil || len(a.locPicker.Items) != 2 || a.locPicker.Title != "Definitions" {
		t.Fatalf("picker = %+v", a.locPicker)
	}
	out := dump(renderRows(a, 130, 34))
	if !strings.Contains(out, "Definitions") || !strings.Contains(out, "target1.go:3:2") {
		t.Fatalf("picker not rendered:\n%s", out)
	}
	a.handleKey(key(tcell.KeyDown, 0))
	if a.locPicker == nil || a.locPicker.Sel != 1 {
		t.Fatalf("picker selection = %+v", a.locPicker)
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.locPicker != nil {
		t.Fatal("picker should close after Enter")
	}
	nt := a.ActiveTab()
	if nt == nil || filepath.Clean(nt.Buf.Doc.Path) != filepath.Clean(f2) {
		t.Fatalf("active path = %v, want target2.go", nt)
	}
	if nt.Buf.Cursor.Line != 1 || nt.Buf.Cursor.Col != 0 {
		t.Fatalf("cursor = %+v, want line 1 col 0", nt.Buf.Cursor)
	}

	// Single result jumps directly without opening the picker.
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	a.navigateFn = func(t *Tab, kind string) ([]lsp.Location, error) {
		return []lsp.Location{{Path: f1, Line: 2, Col: 1}}, nil
	}
	a.runCommand("editor.goToDefinition")
	if a.locPicker != nil {
		t.Fatal("single result should not open picker")
	}
	nt = a.ActiveTab()
	if nt == nil || filepath.Clean(nt.Buf.Doc.Path) != filepath.Clean(f1) || nt.Buf.Cursor.Line != 2 || nt.Buf.Cursor.Col != 1 {
		t.Fatalf("single jump landed on %v cursor=%+v", nt.Buf.Doc.Path, nt.Buf.Cursor)
	}

	// Implementation and type-definition commands dispatch their kind and title.
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	a.navigateFn = func(t *Tab, kind string) ([]lsp.Location, error) {
		kindAsked = kind
		return []lsp.Location{{Path: f1, Line: 2}, {Path: f2, Line: 1}}, nil
	}
	a.runCommand("editor.goToImplementation")
	if kindAsked != navImplementation || a.locPicker == nil || a.locPicker.Title != "Implementations" {
		t.Fatalf("implementation nav kind=%q picker=%+v", kindAsked, a.locPicker)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.locPicker != nil {
		t.Fatal("Escape should dismiss picker")
	}
	a.runCommand("editor.goToTypeDefinition")
	if kindAsked != navTypeDefinition || a.locPicker == nil || a.locPicker.Title != "Type Definitions" {
		t.Fatalf("type definition nav kind=%q picker=%+v", kindAsked, a.locPicker)
	}

	// Stale replies (older navSeq) are discarded.
	a.locPicker = nil
	tb := a.ActiveTab()
	oldSeq := a.navSeq
	a.navSeq++
	a.applyNavigation(oldSeq, tb, navDefinition, []lsp.Location{{Path: f1, Line: 2}}, nil)
	if a.locPicker != nil {
		t.Fatal("stale navigation reply opened a picker")
	}
	if filepath.Clean(a.ActiveTab().Buf.Doc.Path) != filepath.Clean(mainPath) {
		t.Fatal("stale navigation reply moved the active tab")
	}
}
