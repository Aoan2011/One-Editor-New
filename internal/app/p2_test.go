package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/keymap"
)

func newPresetApp(t *testing.T, preset string) (*App, string) {
	t.Helper()
	a, root := newTestApp(t)
	a.cfg.KeymapPreset = preset
	a.keyres = a.loadKeymap()
	return a, root
}

func altKey(k tcell.Key, mods tcell.ModMask) *tcell.EventKey { return tcell.NewEventKey(k, "", mods) }

func TestKeymapCtrlDMultiCursorEscapeAndUndo(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	tb.Buf.MoveTo(3, 6, false) // inside "greet"
	a.handleKey(key(tcell.KeyCtrlD, tcell.ModCtrl))
	if !tb.Buf.HasSelection() || tb.Buf.SelectedText() != "greet" {
		t.Fatalf("first Ctrl+D should select word, sel=%q", tb.Buf.SelectedText())
	}
	if tb.Buf.CursorCount() != 1 {
		t.Fatalf("first Ctrl+D added a cursor: %d", tb.Buf.CursorCount())
	}
	a.handleKey(key(tcell.KeyCtrlD, tcell.ModCtrl))
	if tb.Buf.CursorCount() != 2 {
		t.Fatalf("second Ctrl+D cursors = %d", tb.Buf.CursorCount())
	}
	rows := renderRows(a, 120, 30)
	if !strings.Contains(dump(rows), "2 cursors") {
		t.Fatalf("status missing cursor count\n%s", dump(rows))
	}
	a.handleKey(runeKey("X"))
	if !strings.Contains(tb.Buf.Line(3), "func X(name string)") {
		t.Fatalf("line 3 = %q", tb.Buf.Line(3))
	}
	if !strings.Contains(tb.Buf.Line(8), "X(\"world\")") {
		t.Fatalf("line 8 = %q", tb.Buf.Line(8))
	}
	// Escape collapses to a single cursor.
	a.handleKey(key(tcell.KeyEscape, 0))
	if tb.Buf.CursorCount() != 1 {
		t.Fatalf("Escape left %d cursors", tb.Buf.CursorCount())
	}
	// Undo reverts both cursors in one step.
	a.handleKey(key(tcell.KeyCtrlZ, tcell.ModCtrl))
	if !strings.Contains(tb.Buf.Line(3), "func greet(") || !strings.Contains(tb.Buf.Line(8), "greet(\"world\")") {
		t.Fatalf("after undo = %q / %q", tb.Buf.Line(3), tb.Buf.Line(8))
	}
}

func TestKeymapToggleCommentJoinAndSort(t *testing.T) {
	a, _ := newTestApp(t)
	a.NewScratch()
	tb := a.ActiveTab()
	tb.Buf.InsertText("c\nb\na\nb")
	a.handleKey(key(tcell.KeyHome, tcell.ModCtrl))
	// Toggle comment on current line (file has .txt language "text" -> //).
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "/", tcell.ModCtrl))
	if tb.Buf.Line(0) != "// c" {
		t.Fatalf("comment line 0 = %q", tb.Buf.Line(0))
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "/", tcell.ModCtrl))
	if tb.Buf.Line(0) != "c" {
		t.Fatalf("uncomment line 0 = %q", tb.Buf.Line(0))
	}
	// Ctrl+K O sorts the whole file ascending.
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("o"))
	if tb.Buf.Line(0) != "a" || tb.Buf.Line(1) != "b" || tb.Buf.Line(2) != "b" || tb.Buf.Line(3) != "c" {
		t.Fatalf("sort asc = %#v", tb.Buf.Doc.Lines)
	}
	// Select first two lines and join them with Ctrl+K J.
	tb.Buf.SelectRange(0, 0, 1, 1)
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("j"))
	if tb.Buf.Line(0) != "a b" || tb.Buf.LineCount() != 3 {
		t.Fatalf("join = %#v", tb.Buf.Doc.Lines)
	}
	// Ctrl+Z undoes the join.
	a.handleKey(key(tcell.KeyCtrlZ, tcell.ModCtrl))
	if tb.Buf.LineCount() != 4 {
		t.Fatalf("undo join = %#v", tb.Buf.Doc.Lines)
	}
}

func TestTTTKeymapPresetBehaviour(t *testing.T) {
	a, root := newPresetApp(t, keymap.PresetTTT)
	if err := a.OpenPath(filepath.Join(root, "notes/scratch.txt")); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	// ttt Ctrl+P opens the command palette.
	a.handleKey(key(tcell.KeyCtrlP, tcell.ModCtrl))
	if a.palette == nil || a.palette.Kind != "commands" {
		t.Fatalf("ttt ctrl+p should open command palette, got %+v", a.palette)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	// ttt Ctrl+K P opens quick open.
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("p"))
	if a.palette == nil || a.palette.Kind != "files" {
		t.Fatalf("ttt ctrl+k p should open file palette, got %+v", a.palette)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	// ttt Ctrl+K K deletes the current line (line 1 = "beta").
	tb.Buf.MoveTo(1, 0, false)
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("k"))
	if tb.Buf.LineCount() != 4 || tb.Buf.Line(1) != "gamma" {
		t.Fatalf("ttt ctrl+k k delete line = %#v", tb.Buf.Doc.Lines)
	}
	// ttt Ctrl+R opens the replace bar.
	a.handleKey(key(tcell.KeyCtrlR, tcell.ModCtrl))
	if a.findBar == nil || !a.findBar.Replace {
		t.Fatalf("ttt ctrl+r should open replace bar: %+v", a.findBar)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.findBar != nil {
		t.Fatal("Escape should close the replace bar")
	}
	// ttt Ctrl+U triggers completion fallback (not undo cursor); it should not
	// crash without an LSP and should not change the buffer.
	a.handleKey(key(tcell.KeyCtrlU, tcell.ModCtrl))
	if tb.Buf.LineCount() != 4 {
		t.Fatalf("ctrl+u changed lines: %#v", tb.Buf.Doc.Lines)
	}
	// The P7 debug command is wired and reports the missing launch
	// configuration; unknown commands still show a warning toast rather than
	// crashing.
	a.runCommand("debug.startOrContinue")
	if !strings.Contains(a.toastText, "No launch configurations") {
		t.Fatalf("expected no-launch-configurations notice, got %q", a.toastText)
	}
	a.runCommand("debug.unknownCommand")
	if !strings.Contains(a.toastText, "not available") {
		t.Fatalf("expected unavailable notice, got %q", a.toastText)
	}
}

func TestUserKeybindingsFileOverridesAndRemoves(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("OEN_CONFIG_DIR", cfgDir)
	if err := os.WriteFile(filepath.Join(cfgDir, "keybindings.json"), []byte(`[
		{ "key": "ctrl+shift+o", "command": "file.quickOpen" },
		{ "key": "ctrl+p", "command": "-" },
		{ "key": "ctrl+alt+d", "command": "editor.duplicateLine" }
	]`), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	if err := a.OpenPath(filepath.Join(root, "a.txt")); err != nil {
		t.Fatal(err)
	}
	a.handleKey(key(tcell.KeyCtrlP, tcell.ModCtrl))
	if a.palette != nil {
		t.Fatalf("ctrl+p should be removed by keybindings.json, got %+v", a.palette.Kind)
	}
	a.handleKey(key(tcell.KeyCtrlO, tcell.ModCtrl|tcell.ModShift))
	if a.palette == nil || a.palette.Kind != "files" {
		t.Fatalf("remapped ctrl+shift+o should open quick open, got %+v", a.palette)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	a.handleKey(key(tcell.KeyD, tcell.ModCtrl|tcell.ModAlt))
	if a.ActiveTab().Buf.LineCount() != 2 {
		t.Fatalf("custom duplicate binding failed: %#v", a.ActiveTab().Buf.Doc.Lines)
	}
}

func TestCommandPaletteUsesRegistryAndTransformRuns(t *testing.T) {
	a, _ := newTestApp(t)
	a.NewScratch()
	tb := a.ActiveTab()
	tb.Buf.InsertText("hello there")
	tb.Buf.SelectAll()
	a.handleKey(key(tcell.KeyF1, 0))
	if a.palette == nil || a.palette.Kind != "commands" {
		t.Fatalf("F1 should open command palette")
	}
	labels := strings.Join(paletteLabels(a), "\n")
	for _, want := range []string{"Transform to Uppercase", "Split Selection into Lines", "Toggle Fold", "Go to Matching Bracket", "Find and Replace", "Save File", "Plugins: Show Output"} {
		if !strings.Contains(labels, want) {
			t.Errorf("palette missing %q", want)
		}
	}
	typeText(a, "Uppercase")
	if len(a.palette.Items) == 0 || a.palette.Items[0].Label != "Transform to Uppercase" {
		t.Fatalf("filtered palette = %v", paletteLabels(a))
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if tb.Buf.Line(0) != "HELLO THERE" {
		t.Fatalf("transform = %q", tb.Buf.Line(0))
	}
	// Ctrl+Shift+P (VS Code default) also opens the command palette, Ctrl+P
	// opens quick open.
	a.handleKey(key(tcell.KeyCtrlP, tcell.ModCtrl|tcell.ModShift))
	if a.palette == nil || a.palette.Kind != "commands" {
		t.Fatalf("ctrl+shift+p should open command palette")
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	a.handleKey(key(tcell.KeyCtrlP, tcell.ModCtrl))
	if a.palette == nil || a.palette.Kind != "files" {
		t.Fatalf("ctrl+p should open file palette")
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	// Keymap viewer lists the active preset bindings with shortcuts.
	a.runCommand("view.keybindings")
	if a.palette == nil || a.palette.Kind != "keymaps" {
		t.Fatalf("keymap palette did not open")
	}
	kmLabels := strings.Join(paletteLabels(a), "\n")
	for _, want := range []string{"Ctrl+Shift+P", "Ctrl+K", "tab.pin"} {
		_ = want
	}
	if !strings.Contains(kmLabels, "Ctrl+Shift+P") || !strings.Contains(kmLabels, "Ctrl+K Ctrl+S") {
		t.Fatalf("keymap palette missing bindings:\n%s", kmLabels)
	}
}

func TestFindBarSearchCaseRegexReplaceAndUndo(t *testing.T) {
	a, _ := newTestApp(t)
	a.NewScratch()
	tb := a.ActiveTab()
	tb.Buf.InsertText("foo Foo FOO\nsecond foo line")
	tb.Buf.MoveTo(0, 0, false)
	a.handleKey(key(tcell.KeyCtrlF, tcell.ModCtrl))
	bar := a.findBar
	if bar == nil || bar.Replace {
		t.Fatalf("Ctrl+F should open the find bar")
	}
	typeText(a, "foo")
	if len(bar.Matches) != 4 {
		t.Fatalf("smart-case matches = %d (%+v)", len(bar.Matches), bar.Matches)
	}
	if bar.Index < 0 {
		t.Fatal("no current match selected")
	}
	if got := tb.Buf.SelectedText(); got == "" {
		t.Fatal("current match should be selected")
	}
	rows := renderRows(a, 120, 30)
	out := dump(rows)
	if !strings.Contains(out, "Find") || !strings.Contains(out, "1/4") {
		t.Fatalf("find bar missing from frame\n%s", out)
	}
	// F3 advances, Shift+F3 goes back.
	first := bar.Index
	a.handleKey(key(tcell.KeyF3, 0))
	if bar.Index == first {
		t.Fatal("F3 did not advance")
	}
	a.handleKey(key(tcell.KeyF3, tcell.ModShift))
	if bar.Index != first {
		t.Fatalf("Shift+F3 should return to %d, got %d", first, bar.Index)
	}
	// Alt+C toggles case sensitivity: "foo" now matches only the exact case.
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModAlt))
	if !bar.CaseSensitive || len(bar.Matches) != 2 || bar.Matches[0].Line != 0 || bar.Matches[0].Start != 0 || bar.Matches[1].Line != 1 {
		t.Fatalf("case-sensitive matches = %+v", bar.Matches)
	}
	// Alt+R toggles regex on the same query.
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "r", tcell.ModAlt))
	if !bar.Regex || len(bar.Matches) != 2 {
		t.Fatalf("regex matches = %d regex=%v", len(bar.Matches), bar.Regex)
	}
	// An invalid regex reports an error instead of clearing silently.
	typeText(a, "[")
	if bar.Err == "" || len(bar.Matches) != 0 {
		t.Fatalf("invalid regex: err=%q matches=%d", bar.Err, len(bar.Matches))
	}
	if !strings.Contains(dump(renderRows(a, 120, 30)), "invalid") {
		t.Fatalf("frame should show invalid regex")
	}
	a.handleKey(key(tcell.KeyBackspace, 0))
	bar.CaseSensitive = false
	a.startFindScan(bar, true)
	if len(bar.Matches) != 4 {
		t.Fatalf("regex case-insensitive matches = %d", len(bar.Matches))
	}

	// Replace row: Ctrl+R keeps the existing query.
	a.handleKey(key(tcell.KeyCtrlR, tcell.ModCtrl))
	if !bar.Replace || len(bar.Query) != 3 {
		t.Fatalf("Ctrl+R should expand replace and keep query: replace=%v q=%q", bar.Replace, string(bar.Query))
	}
	a.handleKey(key(tcell.KeyTab, 0))
	if bar.Focus != 1 {
		t.Fatalf("Tab should focus replacement field, focus=%d", bar.Focus)
	}
	typeText(a, "bar")
	if string(bar.Replacement) != "bar" {
		t.Fatalf("replacement = %q", string(bar.Replacement))
	}
	// Replace current (Ctrl+Enter) on the first match.
	a.jumpToFindMatch(bar, 0)
	if bar.Index != 0 {
		t.Fatalf("index = %d", bar.Index)
	}
	a.handleKey(key(tcell.KeyEnter, tcell.ModCtrl))
	if tb.Buf.Line(0) != "bar Foo FOO" {
		t.Fatalf("replace current = %q", tb.Buf.Line(0))
	}
	if len(bar.Matches) != 3 {
		t.Fatalf("matches after replace = %d", len(bar.Matches))
	}
	// Replace all (Ctrl+Alt+Enter) replaces the remaining two in one step.
	a.handleKey(key(tcell.KeyEnter, tcell.ModCtrl|tcell.ModAlt))
	if tb.Buf.Line(0) != "bar bar bar" || tb.Buf.Line(1) != "second bar line" {
		t.Fatalf("replace all = %q / %q", tb.Buf.Line(0), tb.Buf.Line(1))
	}
	if len(bar.Matches) != 0 {
		t.Fatalf("matches after replace all = %d", len(bar.Matches))
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.findBar != nil {
		t.Fatal("Escape should close find bar")
	}
	// Undo once restores the replace-all step only.
	a.handleKey(key(tcell.KeyCtrlZ, tcell.ModCtrl))
	if tb.Buf.Line(0) != "bar Foo FOO" || tb.Buf.Line(1) != "second foo line" {
		t.Fatalf("undo replace all = %q / %q", tb.Buf.Line(0), tb.Buf.Line(1))
	}
	a.handleKey(key(tcell.KeyCtrlZ, tcell.ModCtrl))
	if tb.Buf.Line(0) != "foo Foo FOO" {
		t.Fatalf("undo replace current = %q", tb.Buf.Line(0))
	}
	// F3 after closing the bar reuses the last search.
	a.handleKey(key(tcell.KeyF3, 0))
	if !tb.Buf.HasSelection() || !strings.EqualFold(tb.Buf.SelectedText(), "foo") {
		t.Fatalf("F3 after close selection = %q", tb.Buf.SelectedText())
	}
}

func TestFindBarPrefillFromSelectionAndAsyncScan(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	tb.Buf.SelectRange(2, 3, 2, 8) // "greet"
	a.handleKey(key(tcell.KeyCtrlF, tcell.ModCtrl))
	bar := a.findBar
	if bar == nil || string(bar.Query) != "greet" {
		t.Fatalf("prefill query = %q", string(bar.Query))
	}
	if len(bar.Matches) != 4 {
		t.Fatalf("matches for greet = %d", len(bar.Matches))
	}
	a.handleKey(key(tcell.KeyEscape, 0))

	// Large file: scanning streams in the background and can be cancelled.
	var sb strings.Builder
	for i := 0; i < 3000; i++ {
		if i%3 == 0 {
			sb.WriteString("line needle here\n")
		} else {
			sb.WriteString("filler text\n")
		}
	}
	big := filepath.Join(root, "big.txt")
	if err := os.WriteFile(big, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(big); err != nil {
		t.Fatal(err)
	}
	tb = a.ActiveTab()
	tb.Buf.MoveTo(0, 0, false)
	a.lastFind = findState{}
	a.handleKey(key(tcell.KeyCtrlF, tcell.ModCtrl))
	bar = a.findBar
	if bar == nil {
		t.Fatal("find bar did not open on large file")
	}
	typeText(a, "needle")
	waitPosted(t, a, func() bool {
		return a.findBar != nil && !a.findBar.Scanning && len(a.findBar.Matches) == 1000
	})
	if bar.Index < 0 || !tb.Buf.HasSelection() || tb.Buf.SelectedText() != "needle" {
		t.Fatalf("large scan selection = %q index=%d", tb.Buf.SelectedText(), bar.Index)
	}
	rows := renderRows(a, 120, 30)
	if !strings.Contains(dump(rows), "/1000") {
		t.Fatalf("counter missing 1000 matches\n%s", dump(rows))
	}
	// Closing the bar cancels the in-flight scan; stale posts must not panic
	// or populate a new bar.
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.findBar != nil {
		t.Fatal("bar should be closed")
	}
	a.handleKey(key(tcell.KeyCtrlF, tcell.ModCtrl))
	if a.findBar == nil || len(a.findBar.Matches) != 0 {
		t.Fatalf("reopened bar should be empty or rescanning, got %+v", a.findBar)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
}

func TestGoToLineCommand(t *testing.T) {
	a, _ := newTestApp(t)
	a.NewScratch()
	tb := a.ActiveTab()
	tb.Buf.InsertText("1\n2\n3\n4\n5")
	a.handleKey(key(tcell.KeyCtrlG, tcell.ModCtrl))
	if a.input == nil {
		t.Fatal("Ctrl+G should open the input prompt")
	}
	typeText(a, ":3")
	a.handleKey(key(tcell.KeyEnter, 0))
	if tb.Buf.Cursor != (core.Pos{Line: 2, Col: 0}) {
		t.Fatalf("cursor after :3 = %+v", tb.Buf.Cursor)
	}
	a.handleKey(key(tcell.KeyCtrlG, tcell.ModCtrl))
	typeText(a, "99")
	a.handleKey(key(tcell.KeyEnter, 0))
	if tb.Buf.Cursor.Line != 4 {
		t.Fatalf("clamped line = %d", tb.Buf.Cursor.Line)
	}
	if !strings.Contains(dump(renderRows(a, 120, 30)), "out of range") {
		t.Fatalf("expected out-of-range toast")
	}
	a.handleKey(key(tcell.KeyCtrlG, tcell.ModCtrl))
	typeText(a, "abc")
	a.handleKey(key(tcell.KeyEnter, 0))
	if tb.Buf.Cursor.Line != 4 {
		t.Fatalf("invalid input moved cursor to %d", tb.Buf.Cursor.Line)
	}
	if !strings.Contains(dump(renderRows(a, 120, 30)), "Invalid line number") {
		t.Fatalf("expected invalid line toast")
	}
}

func TestFoldKeysAndRendering(t *testing.T) {
	a, root := newTestApp(t)
	flow := filepath.Join(root, "flow.go")
	body := "func main() {\n    if x {\n        inner()\n    }\n    after()\n}\ntail\n"
	if err := os.WriteFile(flow, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(flow); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	tb.Buf.MoveTo(0, 0, false) // fold the outer block (lines 1..4 hidden)
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("["))
	if !tb.Buf.IsHidden(1) || !tb.Buf.IsHidden(4) {
		t.Fatal("Ctrl+K [ should fold the block at line 0")
	}
	out := dump(renderRows(a, 120, 30))
	if strings.Contains(out, "inner()") {
		t.Fatalf("folded line still rendered\n%s", out)
	}
	if !strings.Contains(out, "4 lines") {
		t.Fatalf("fold summary missing\n%s", out)
	}
	// Fold all, then unfold all.
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("0"))
	if !tb.Buf.IsHidden(4) || !tb.Buf.IsHidden(2) {
		t.Fatalf("fold all hidden state failed")
	}
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("9"))
	if tb.Buf.FoldedCount() != 0 {
		t.Fatalf("unfold all left %d folds", tb.Buf.FoldedCount())
	}
	if !strings.Contains(dump(renderRows(a, 120, 30)), "inner()") {
		t.Fatal("unfolded line should render again")
	}
}

func TestScrollCommandsKeepCursorOrMoveTogether(t *testing.T) {
	a, root := newTestApp(t)
	var sb strings.Builder
	for i := 0; i < 60; i++ {
		sb.WriteString("line " + itoa(i) + "\n")
	}
	path := filepath.Join(root, "long.txt")
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	renderRows(a, 100, 16)
	h := a.geom.editorH
	if h < 5 {
		t.Fatalf("editor height = %d", h)
	}
	// Ctrl+Down scrolls the viewport one line; cursor stays at line 0.
	a.handleKey(key(tcell.KeyDown, tcell.ModCtrl))
	a.handleKey(key(tcell.KeyDown, tcell.ModCtrl))
	if tb.Top != 2 {
		t.Fatalf("top after scrollLineDown = %d", tb.Top)
	}
	if tb.Buf.Cursor.Line != 0 {
		t.Fatalf("scrollLineDown moved cursor to %d", tb.Buf.Cursor.Line)
	}
	rows := renderRows(a, 100, 16)
	if strings.Contains(rows[a.geom.editorY], "line 0") {
		t.Fatalf("viewport did not stay scrolled:\n%s", dump(rows))
	}
	// Ctrl+Up scrolls back one line.
	a.handleKey(key(tcell.KeyUp, tcell.ModCtrl))
	if tb.Top != 1 {
		t.Fatalf("top after scrollLineUp = %d", tb.Top)
	}
	// Ctrl+K PgDn scrolls down half a screen and moves the caret with it.
	top0 := tb.Top
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(key(tcell.KeyPgDn, 0))
	step := max(1, h/2)
	if tb.Top != top0+step {
		t.Fatalf("top after scrollDown = %d, want %d", tb.Top, top0+step)
	}
	if tb.Buf.Cursor.Line != top0+step {
		t.Fatalf("cursor after scrollDown = %d", tb.Buf.Cursor.Line)
	}
	// Normal movement resumes caret following (freeScroll cleared).
	a.handleKey(key(tcell.KeyDown, 0))
	renderRows(a, 100, 16)
	cur := tb.Buf.Cursor.Line
	if cur < tb.Top || cur >= tb.Top+h {
		t.Fatalf("cursor %d not visible in [%d,%d)", cur, tb.Top, tb.Top+h)
	}
}

func TestTabPinCloseOthersReopenAndMove(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	// Pin README.
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(key(tcell.KeyEnter, 0))
	readme := a.ActiveTab()
	if readme == nil || !readme.Pinned {
		t.Fatal("Ctrl+K Enter should pin the tab")
	}
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	mainTab := a.ActiveTab()
	if err := a.OpenPath(filepath.Join(root, "notes/scratch.txt")); err != nil {
		t.Fatal(err)
	}
	scratch := a.ActiveTab()
	if len(a.tabs) != 3 {
		t.Fatalf("tabs = %d", len(a.tabs))
	}
	// Close the scratch tab with Ctrl+W, then reopen it.
	a.handleKey(key(tcell.KeyCtrlW, tcell.ModCtrl))
	if len(a.tabs) != 2 || a.ActiveTab() != mainTab {
		t.Fatalf("after close: tabs=%d active=%v", len(a.tabs), tabName(a.ActiveTab()))
	}
	a.runCommand("tab.reopenClosed")
	if len(a.tabs) != 3 || a.ActiveTab().Buf.Doc.Path != scratch.Buf.Doc.Path {
		t.Fatalf("reopen failed: tabs=%d active=%q", len(a.tabs), tabRelOf(a, a.ActiveTab()))
	}
	reopened := a.ActiveTab()
	// Move the active tab left.
	a.runCommand("tab.moveLeft")
	if a.ActiveTab() != reopened || a.tabs[1] != reopened {
		t.Fatalf("move left failed: order=%v", tabNames(a))
	}
	// Close Others keeps the pinned README and the active tab.
	a.runCommand("tab.closeOthers")
	if len(a.tabs) != 2 || a.ActiveTab() != reopened {
		t.Fatalf("closeOthers kept %v", tabNames(a))
	}
	foundPinned := false
	for _, tab := range a.tabs {
		if tab == readme && tab.Pinned {
			foundPinned = true
		}
	}
	if !foundPinned {
		t.Fatal("Close Others closed the pinned tab")
	}
	// Close All Saved closes the clean scratch tab too.
	a.runCommand("tab.closeAllSaved")
	if len(a.tabs) != 1 || a.tabs[0] != readme {
		t.Fatalf("closeAllSaved left %v", tabNames(a))
	}
}

func tabNames(a *App) []string {
	out := make([]string, len(a.tabs))
	for i, t := range a.tabs {
		out[i] = tabName(t)
	}
	return out
}

func tabRelOf(a *App, t *Tab) string {
	if t == nil {
		return ""
	}
	return a.tabRel(t)
}

func TestTabCloseOthersSkipsDirty(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	dirty := a.ActiveTab()
	dirty.Buf.InsertRune('x')
	if err := a.OpenPath(filepath.Join(root, "notes/scratch.txt")); err != nil {
		t.Fatal(err)
	}
	a.runCommand("tab.closeOthers")
	if len(a.tabs) != 2 {
		t.Fatalf("dirty tab should be kept, tabs=%v", tabNames(a))
	}
	found := false
	for _, tab := range a.tabs {
		if tab == dirty {
			found = true
		}
	}
	if !found {
		t.Fatal("dirty tab was closed")
	}
	if !strings.Contains(dump(renderRows(a, 120, 30)), "unsaved") {
		t.Fatal("expected unsaved notice")
	}
}

func TestEditorConfigIndentDetectionAndStatus(t *testing.T) {
	a, root := newTestApp(t)
	ec := "root = true\n\n[*.go]\nindent_style = space\nindent_size = 2\n\n[Makefile]\nindent_style = tab\nindent_size = tab\ntab_width = 8\n"
	if err := os.WriteFile(filepath.Join(root, ".editorconfig"), []byte(ec), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "indent.go")
	if err := os.WriteFile(path, []byte("func a() {\n    one()\n    if b {\n        two()\n    }\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	if tb.Buf.TabSize != 2 || tb.Buf.UseTabs {
		t.Fatalf("editorconfig indent = size %d tabs=%v", tb.Buf.TabSize, tb.Buf.UseTabs)
	}
	rows := renderRows(a, 120, 30)
	if !strings.Contains(rows[len(rows)-1], "Spaces: 2") {
		t.Fatalf("status missing indent info: %q", rows[len(rows)-1])
	}
	mk := filepath.Join(root, "Makefile")
	if err := os.WriteFile(mk, []byte("all:\n\techo hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(mk); err != nil {
		t.Fatal(err)
	}
	if tb := a.ActiveTab(); tb.Buf.TabSize != 8 || !tb.Buf.UseTabs {
		t.Fatalf("makefile indent = size %d tabs=%v", tb.Buf.TabSize, tb.Buf.UseTabs)
	}
	if !strings.Contains(renderRows(a, 120, 30)[29], "Tabs: 8") {
		t.Fatalf("status missing Tabs: 8: %q", renderRows(a, 120, 30)[29])
	}
	// No editorconfig: content detection picks 2 spaces.
	py := filepath.Join(root, "two.py")
	if err := os.WriteFile(py, []byte("def f():\n  a = 1\n  if a:\n    b = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(py); err != nil {
		t.Fatal(err)
	}
	if tb := a.ActiveTab(); tb.Buf.TabSize != 2 || tb.Buf.UseTabs {
		t.Fatalf("detected indent = size %d tabs=%v", tb.Buf.TabSize, tb.Buf.UseTabs)
	}
}

func TestAutoIndentSettingOff(t *testing.T) {
	t.Setenv("OEN_CONFIG_DIR", t.TempDir())
	root := t.TempDir()
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	off := false
	cfg.AutoIndent = &off
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	a.NewScratch()
	tb := a.ActiveTab()
	tb.Buf.InsertText("if x {")
	a.handleKey(key(tcell.KeyEnter, 0))
	if tb.Buf.Line(1) != "" {
		t.Fatalf("auto indent off produced %q", tb.Buf.Line(1))
	}
}

func TestSettingsPaletteTogglesPersistAndKeymapPreset(t *testing.T) {
	a, _ := newTestApp(t)
	a.NewScratch()
	a.runCommand("settings.openUI")
	if a.palette == nil || a.palette.Kind != "settings" {
		t.Fatalf("settings palette did not open")
	}
	if !a.cfg.AutoIndentOn() {
		t.Fatal("auto indent default should be on")
	}
	// Activate "Editor: Auto Indent".
	pick := func(label string) {
		for i, it := range a.palette.Items {
			if it.Label == label {
				a.palette.Sel = i
				break
			}
		}
		a.handleKey(key(tcell.KeyEnter, 0))
	}
	pick("Editor: Auto Indent")
	if a.cfg.AutoIndentOn() {
		t.Fatal("auto indent should be off after toggle")
	}
	if a.ActiveTab().Buf.AutoIndent {
		t.Fatal("open buffer not updated")
	}
	data, err := os.ReadFile(filepath.Join(os.Getenv("OEN_CONFIG_DIR"), "settings.json"))
	if err != nil {
		t.Fatalf("settings.json not written: %v", err)
	}
	if !strings.Contains(string(data), `"autoIndent": false`) {
		t.Fatalf("settings.json = %s", data)
	}
	// Toggle back on.
	a.runCommand("settings.openUI")
	pick("Editor: Auto Indent")
	if !a.cfg.AutoIndentOn() {
		t.Fatal("auto indent should be on again")
	}
	// Switch the keymap preset to ttt and confirm Ctrl+P resolves to the
	// command palette now.
	a.runCommand("settings.openUI")
	pick("Keymap: Preset")
	if a.cfg.KeymapPreset != "ttt" {
		t.Fatalf("preset = %q", a.cfg.KeymapPreset)
	}
	chord, _ := keymap.ParseChord("ctrl+p")
	m := a.keyres.Resolve([]keymap.Chord{chord}, keymap.Context{})
	// ctrl+p is global in the ttt preset.
	if !m.Found || m.Command != "command.palette" {
		t.Fatalf("ttt preset resolve ctrl+p = %+v", m)
	}
}

func TestPanelToggleAndMenuBarRendering(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(dump(renderRows(a, 100, 30)), "No problems detected.") {
		t.Fatal("panel should be hidden by default")
	}
	a.runCommand("panel.toggle")
	out := dump(renderRows(a, 100, 30))
	for _, want := range []string{"Problems", "Output", "Terminal", "No problems detected."} {
		if !strings.Contains(out, want) {
			t.Fatalf("panel missing %q\n%s", want, out)
		}
	}
	a.runCommand("panel.toggle")
	if strings.Contains(dump(renderRows(a, 100, 30)), "No problems detected.") {
		t.Fatal("panel did not hide")
	}
	a.runCommand("menubar.toggle")
	rows := renderRows(a, 100, 30)
	if !strings.Contains(rows[0], "File") || !strings.Contains(rows[0], "Help") {
		t.Fatalf("menu bar row = %q", rows[0])
	}
	if !strings.Contains(dump(rows[1:4]), "main.go") {
		t.Fatalf("bufferline should move below the menu bar: %q", dump(rows[1:4]))
	}
	a.runCommand("menubar.toggle")
	if strings.Contains(renderRows(a, 100, 30)[0], "Help") {
		t.Fatal("menu bar did not hide")
	}
}

func TestExternalFileChangeAutoReloadAndDirtyConflict(t *testing.T) {
	a, root := newTestApp(t)
	path := filepath.Join(root, "notes/scratch.txt")
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	tb.mtime = time.Now().Add(-time.Hour)
	if err := os.WriteFile(path, []byte("changed\non disk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.watchFiles()
	if tb.Buf.Line(0) != "changed" || tb.Buf.Line(1) != "on disk" || tb.Buf.Doc.Dirty {
		t.Fatalf("auto reload failed: %#v dirty=%v", tb.Buf.Doc.Lines, tb.Buf.Doc.Dirty)
	}
	if !strings.Contains(dump(renderRows(a, 120, 30)), "changed on disk") {
		t.Fatal("expected reload toast")
	}
	// Dirty buffer is never overwritten; it shows the Reload indicator.
	tb.Buf.MoveTo(0, 0, false)
	tb.Buf.InsertRune('X')
	tb.mtime = time.Now().Add(-time.Hour)
	if err := os.WriteFile(path, []byte("third version\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.watchFiles()
	if !strings.HasPrefix(tb.Buf.Line(0), "Xchanged") {
		t.Fatalf("dirty buffer overwritten: %q", tb.Buf.Line(0))
	}
	if !tb.diskChanged {
		t.Fatal("dirty buffer should be marked diskChanged")
	}
	if !strings.Contains(dump(renderRows(a, 120, 30)), "↻ Reload") {
		t.Fatalf("status missing Reload indicator")
	}
	a.runCommand("file.reloadFromDisk")
	if tb.Buf.Line(0) != "third version" || tb.Buf.Doc.Dirty || tb.diskChanged {
		t.Fatalf("reload command = %#v dirty=%v changed=%v", tb.Buf.Doc.Lines, tb.Buf.Doc.Dirty, tb.diskChanged)
	}
	// With auto reload disabled the file is only marked, not reloaded.
	off := false
	a.cfg.AutoReload = &off
	tb.mtime = time.Now().Add(-time.Hour)
	if err := os.WriteFile(path, []byte("fourth version\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.watchFiles()
	if tb.Buf.Line(0) != "third version" || !tb.diskChanged {
		t.Fatalf("autoReload off should not reload: %q changed=%v", tb.Buf.Line(0), tb.diskChanged)
	}
}

func TestMouseAltClickAddsCursor(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	renderRows(a, 120, 30)
	tb.Buf.MoveTo(0, 0, false)
	x := a.geom.editorX + a.geom.gutterW + 2
	y := a.geom.editorY + 2
	a.handleMouse(tcell.NewEventMouse(x, y, tcell.Button1, tcell.ModAlt))
	if tb.Buf.CursorCount() != 2 {
		t.Fatalf("Alt+Click cursors = %d", tb.Buf.CursorCount())
	}
	extras := tb.Buf.ExtraCursors()
	if len(extras) != 1 || extras[0].Line != 2 {
		t.Fatalf("Alt+Click cursor = %+v", extras)
	}
}

func TestWordAndClipboardShortcuts(t *testing.T) {
	a, _ := newTestApp(t)
	a.NewScratch()
	tb := a.ActiveTab()
	a.handleKey(key(tcell.KeyCtrlA, tcell.ModCtrl))
	a.handleKey(key(tcell.KeyBackspace, 0))
	typeText(a, "foo bar")
	// Cursor at end (col 7). Ctrl+Left moves to the start of "bar".
	a.handleKey(key(tcell.KeyLeft, tcell.ModCtrl))
	if tb.Buf.Cursor.Col != 4 {
		t.Fatalf("Ctrl+Left col = %d", tb.Buf.Cursor.Col)
	}
	// Ctrl+Shift+Right selects "bar".
	a.handleKey(key(tcell.KeyRight, tcell.ModCtrl|tcell.ModShift))
	if tb.Buf.SelectedText() != "bar" {
		t.Fatalf("Ctrl+Shift+Right selected %q", tb.Buf.SelectedText())
	}
	// Ctrl+C copies and keeps the selection.
	a.handleKey(key(tcell.KeyCtrlC, tcell.ModCtrl))
	if a.clipboard != "bar" || tb.Buf.SelectedText() != "bar" {
		t.Fatalf("copy = %q sel=%q", a.clipboard, tb.Buf.SelectedText())
	}
	// Ctrl+X cuts the selection.
	a.handleKey(key(tcell.KeyCtrlX, tcell.ModCtrl))
	if tb.Buf.Line(0) != "foo " || tb.Buf.HasSelection() {
		t.Fatalf("cut = %q", tb.Buf.Line(0))
	}
	// Ctrl+V pastes it back.
	a.handleKey(key(tcell.KeyCtrlV, tcell.ModCtrl))
	if tb.Buf.Line(0) != "foo bar" {
		t.Fatalf("paste = %q", tb.Buf.Line(0))
	}
	// Alt+Backspace deletes the word left of the cursor (cursor at col 4 = start of "bar").
	a.handleKey(key(tcell.KeyLeft, tcell.ModCtrl))
	a.handleKey(key(tcell.KeyBackspace, tcell.ModAlt))
	if tb.Buf.Line(0) != "bar" || tb.Buf.Cursor.Col != 0 {
		t.Fatalf("Alt+Backspace = %q cursor=%+v", tb.Buf.Line(0), tb.Buf.Cursor)
	}
}

func TestMultiCursorAltShiftKeysAndSelectAllOccurrences(t *testing.T) {
	a, _ := newTestApp(t)
	a.NewScratch()
	tb := a.ActiveTab()
	tb.Buf.InsertText("one\ntwo\nthree")
	tb.Buf.MoveTo(0, 0, false)
	// Alt+Shift+Down twice adds two cursors.
	a.handleKey(key(tcell.KeyDown, tcell.ModAlt|tcell.ModShift))
	a.handleKey(key(tcell.KeyDown, tcell.ModAlt|tcell.ModShift))
	if tb.Buf.CursorCount() != 3 {
		t.Fatalf("Alt+Shift+Down cursors = %d", tb.Buf.CursorCount())
	}
	// Alt+Shift+Right selects one character at each cursor.
	a.handleKey(key(tcell.KeyRight, tcell.ModAlt|tcell.ModShift))
	a.handleKey(runeKey("X"))
	if tb.Buf.Line(0) != "Xne" || tb.Buf.Line(1) != "Xwo" || tb.Buf.Line(2) != "Xhree" {
		t.Fatalf("lines = %q / %q / %q", tb.Buf.Line(0), tb.Buf.Line(1), tb.Buf.Line(2))
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	if tb.Buf.CursorCount() != 1 {
		t.Fatalf("Escape left %d cursors", tb.Buf.CursorCount())
	}
	// Ctrl+K L selects all occurrences of the word under the cursor at once.
	a.NewScratch()
	nb := a.ActiveTab()
	nb.Buf.InsertText("ab ab\nab")
	nb.Buf.MoveTo(0, 1, false)
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("l"))
	if nb.Buf.CursorCount() != 3 {
		t.Fatalf("Ctrl+K L cursors = %d", nb.Buf.CursorCount())
	}
	a.handleKey(runeKey("X"))
	if nb.Buf.Line(0) != "X X" || nb.Buf.Line(1) != "X" {
		t.Fatalf("select all occurrences typing = %q / %q", nb.Buf.Line(0), nb.Buf.Line(1))
	}
}

func TestLargeFileReadOnlyGuard(t *testing.T) {
	t.Setenv("OEN_CONFIG_DIR", t.TempDir())
	root := t.TempDir()
	// A tiny threshold makes a small fixture count as "large".
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	cfg.LargeFileReadOnlyMB = 1
	cfg.LargeFileHighlightMB = 0
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	path := filepath.Join(root, "big.txt")
	big := strings.Repeat("0123456789\n", 120000) // ~1.3 MB
	if err := os.WriteFile(path, []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	if !tb.ReadOnly {
		t.Fatalf("file of %d bytes should be read-only", len(big))
	}
	tb.Buf.MoveTo(5, 0, false)
	a.handleKey(runeKey("Z"))
	if tb.Buf.Line(5) != "0123456789" || tb.Buf.Doc.Dirty {
		t.Fatalf("read-only file was edited: %q", tb.Buf.Line(5))
	}
	if !strings.Contains(dump(renderRows(a, 120, 30)), "READ ONLY") {
		t.Fatal("status missing READ ONLY")
	}
}
