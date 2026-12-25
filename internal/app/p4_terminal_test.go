package app

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/keymap"
	"github.com/one-editor-new/one-editor-new/internal/terminal"
)

func pollTerm(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for terminal state")
}

func TestEditorTerminalTabLifecycleAndRendering(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	reg := installFakeTerminals(a)
	a.runCommand("terminal.newInEditor")
	if a.panelVisible {
		t.Fatal("editor terminal should not open the panel")
	}
	host := a.ActiveTab()
	if host == nil || host.Term == nil || len(*reg) != 1 {
		t.Fatalf("editor terminal tab: host=%v sessions=%d", host, len(*reg))
	}
	tt := host.Term
	ft := (*reg)[0]
	if tt.cwd != root || tt.label() != "Terminal 1" {
		t.Fatalf("termTab meta cwd=%q label=%q", tt.cwd, tt.label())
	}
	out := dump(renderRows(a, 120, 34))
	for _, want := range []string{"TERMINAL", "Terminal 1", "main.go"} {
		if !strings.Contains(out, want) {
			t.Errorf("editor terminal frame missing %q\n%s", want, out)
		}
	}
	if a.geom.termCols < 20 || a.geom.termRows <= 0 {
		t.Fatalf("editor terminal geometry cols=%d rows=%d", a.geom.termCols, a.geom.termRows)
	}
	if tt.textCols != a.geom.termCols || tt.textRows != a.geom.termRows || tt.textX != a.geom.termTextX {
		t.Fatalf("per-tab geometry differs from geom: tab=%d,%d,%d geom=%d,%d,%d", tt.textX, tt.textCols, tt.textRows, a.geom.termTextX, a.geom.termCols, a.geom.termRows)
	}
	// Output is parsed and rendered with theme ANSI colours.
	ft.fb.Emit("\x1b[32mhello-editor\x1b[0m plain\r\n")
	waitRender(t, a, 120, 34, "hello-editor plain")
	// Keys are forwarded to the terminal program.
	ft.fb.TakeInput()
	for _, ev := range []*tcell.EventKey{runeKey("l"), runeKey("s"), key(tcell.KeyEnter, 0), key(tcell.KeyUp, 0), key(tcell.KeyCtrlC, tcell.ModCtrl)} {
		a.handleKey(ev)
	}
	if got := ft.fb.Input(); got != "ls\r\x1b[A\x03" {
		t.Fatalf("editor terminal input = %q", got)
	}
	// Rename the editor terminal tab.
	a.runCommand("terminal.rename")
	if a.input == nil || !strings.Contains(a.input.Title, "Rename Terminal") {
		t.Fatalf("rename prompt = %+v", a.input)
	}
	typeText(a, "build")
	a.handleKey(key(tcell.KeyEnter, 0))
	if tt.label() != "build" || tabName(a.ActiveTab()) != "build" {
		t.Fatalf("renamed editor terminal = %q / %q", tt.label(), tabName(a.ActiveTab()))
	}
	if !strings.Contains(dump(renderRows(a, 120, 34)), "build") {
		t.Fatal("renamed editor terminal tab not rendered")
	}
	// Move the terminal tab to another split; the session keeps running.
	a.runCommand("split.moveToOtherGroup")
	if len(a.groups) != 2 || a.ActiveTab() == nil || a.ActiveTab().Term != tt {
		t.Fatalf("move to split: groups=%d activeTerm=%v", len(a.groups), a.ActiveTab().Term != nil)
	}
	renderRows(a, 120, 34)
	ft.fb.Emit("split-output\r\n")
	waitRender(t, a, 120, 34, "split-output")

	// Move to the Terminal panel: the editor tab disappears, the session and
	// custom name stay with the terminal in the vertical panel tab bar.
	a.runCommand("terminal.moveToPanel")
	if len(a.groups) != 1 || len(a.termTabs) != 1 || a.termTabs[0] != tt || tt.editorTab != nil {
		t.Fatalf("moveToPanel: groups=%d panelTabs=%d editorTab=%v", len(a.groups), len(a.termTabs), tt.editorTab != nil)
	}
	if !a.panelVisible || a.focus != focusPanel || a.panelTabKind() != panelTerminal {
		t.Fatalf("moveToPanel focus: visible=%v focus=%d kind=%d", a.panelVisible, a.focus, a.panelTabKind())
	}
	out = dump(renderRows(a, 120, 34))
	if !strings.Contains(out, "1 build") || !strings.Contains(out, "split-output") {
		t.Fatalf("panel after move missing name/output\n%s", out)
	}
	// Move back to the editor: the same session is hosted by a new editor tab.
	a.runCommand("terminal.moveToEditor")
	if len(a.termTabs) != 0 || a.ActiveTab() == nil || a.ActiveTab().Term != tt || tt.editorTab != a.ActiveTab() {
		t.Fatalf("moveToEditor: panelTabs=%d activeTerm=%v", len(a.termTabs), a.ActiveTab().Term)
	}
	if a.focus != focusEditor || a.panelTabKind() == panelTerminal && len(a.termTabs) > 0 {
		t.Fatalf("moveToEditor focus = %d", a.focus)
	}
	renderRows(a, 120, 34)
	ft.fb.TakeInput()
	a.handleKey(runeKey("x"))
	if got := ft.fb.Input(); got != "x" {
		t.Fatalf("input after move back = %q", got)
	}
	// Closing the editor terminal tab stops the program.
	a.runCommand("tab.close")
	if len(a.tabs) != 1 || a.ActiveTab().Term != nil {
		t.Fatalf("after close editor terminal: %v", tabNames(a))
	}
	if !ft.fb.Killed() || !tt.closed {
		t.Fatalf("closing editor terminal did not kill session: killed=%v closed=%v", ft.fb.Killed(), tt.closed)
	}

	// A normal editor terminal closes automatically when its program exits.
	a.runCommand("terminal.newInEditor")
	host2 := a.ActiveTab()
	if host2 == nil || host2.Term == nil {
		t.Fatal("second editor terminal missing")
	}
	ft2 := (*reg)[len(*reg)-1]
	_ = ft2.sess.Close()
	waitPosted(t, a, func() bool { return len(a.tabs) == 1 })
	if a.ActiveTab().Term != nil {
		t.Fatal("exited editor terminal tab should close automatically")
	}

	// keepOpen retains the tab and output after exit; Enter restarts it.
	tt3, keepTab := a.spawnTerminal(termTabSpec{editor: true, keepOpen: true, editorName: "Keeper"}, true)
	if tt3 == nil || keepTab == nil {
		t.Fatal("spawn keepOpen terminal failed")
	}
	ft3 := (*reg)[len(*reg)-1]
	ft3.fb.Emit("keep-output\r\n")
	waitRender(t, a, 120, 34, "keep-output")
	_ = ft3.sess.Close()
	waitPosted(t, a, func() bool { return tt3.exited })
	if a.ActiveTab() != keepTab || !a.tabStillOpen(keepTab) {
		t.Fatal("keepOpen=true must keep the tab after exit")
	}
	out = dump(renderRows(a, 120, 34))
	if !strings.Contains(out, "process exited") || !strings.Contains(out, "keep-output") {
		t.Fatalf("keepOpen exited view missing hint/output\n%s", out)
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if tt3.exited || len(*reg) != 4 {
		t.Fatalf("keepOpen restart: exited=%v sessions=%d", tt3.exited, len(*reg))
	}
	ft4 := (*reg)[3]
	ft4.fb.TakeInput()
	a.handleKey(runeKey("n"))
	if got := ft4.fb.Input(); got != "n" {
		t.Fatalf("input after keepOpen restart = %q", got)
	}
}

func TestTerminalShortcutForwardingRules(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	reg := installFakeTerminals(a)
	a.runCommand("terminal.newInEditor")
	tt := a.ActiveTab().Term
	if tt == nil {
		t.Fatal("editor terminal missing")
	}
	ft := (*reg)[0]

	// Global shortcuts keep priority while the terminal is focused.
	ft.fb.TakeInput()
	a.handleKey(key(tcell.KeyCtrlP, tcell.ModCtrl))
	if a.palette == nil || a.palette.Kind != "files" {
		t.Fatalf("Ctrl+P with terminal focus should open file quick open: %+v", a.palette)
	}
	if ft.fb.Input() != "" {
		t.Fatalf("global shortcut leaked to terminal: %q", ft.fb.Input())
	}
	a.handleKey(key(tcell.KeyEscape, 0))

	// Editor-scoped commands are excluded: their keys reach the terminal.
	for _, tc := range []struct {
		ev   *tcell.EventKey
		want string
	}{
		{key(tcell.KeyCtrlD, tcell.ModCtrl), "\x04"},
		{key(tcell.KeyCtrlZ, tcell.ModCtrl), "\x1a"},
		{key(tcell.KeyLeft, tcell.ModCtrl), "\x1b[1;5D"},
	} {
		ft.fb.TakeInput()
		a.handleKey(tc.ev)
		if got := ft.fb.Input(); got != tc.want {
			t.Fatalf("terminal key %v = %q, want %q", tc.ev.Key(), got, tc.want)
		}
	}

	// Ctrl+K arms Send Next Key; a plain key completes a global chord.
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	if !a.termForwardArmed {
		t.Fatal("Ctrl+K should arm terminal forwarding")
	}
	ft.fb.TakeInput()
	a.handleKey(runeKey("c"))
	if a.palette == nil || a.palette.Kind != "commands" {
		t.Fatalf("Ctrl+K c should open the command palette: %+v", a.palette)
	}
	if ft.fb.Input() != "" || a.termForwardArmed {
		t.Fatalf("chord completion leaked input %q armed=%v", ft.fb.Input(), a.termForwardArmed)
	}
	a.handleKey(key(tcell.KeyEscape, 0))

	// An editor-scoped chord continuation is sent to the terminal instead
	// (Ctrl+K K sends k, Ctrl+K L sends l).
	for _, tc := range []struct {
		key  string
		want string
	}{
		{"k", "k"},
		{"l", "l"},
	} {
		ft.fb.TakeInput()
		a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
		a.handleKey(runeKey(tc.key))
		if got := ft.fb.Input(); got != tc.want {
			t.Fatalf("Ctrl+K %s forwarded %q, want %q", tc.key, got, tc.want)
		}
		if a.termForwardArmed {
			t.Fatal("forwarding must disarm after one key")
		}
	}
	if tab := a.ActiveTab(); tab == nil || tab.Term != tt || tab.Buf.HasSelection() {
		t.Fatal("editor chord continuation must not affect the hidden buffer")
	}

	// Ctrl/Alt/Super combinations after the prefix are sent directly with
	// their normal terminal encoding, bypassing shortcuts and clipboard.
	for _, tc := range []struct {
		name string
		ev   *tcell.EventKey
		want string
	}{
		{"ctrl+p", key(tcell.KeyCtrlP, tcell.ModCtrl), "\x10"},
		{"ctrl+k", key(tcell.KeyCtrlK, tcell.ModCtrl), "\x0b"},
		{"alt+t", tcell.NewEventKey(tcell.KeyRune, "t", tcell.ModAlt), "\x1bt"},
		{"ctrl+v", key(tcell.KeyCtrlV, tcell.ModCtrl), "\x16"},
	} {
		ft.fb.TakeInput()
		a.setClipboard("must-not-paste")
		a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
		a.handleKey(tc.ev)
		if got := ft.fb.Input(); got != tc.want {
			t.Fatalf("%s after Ctrl+K = %q, want %q", tc.name, got, tc.want)
		}
		if a.palette != nil {
			t.Fatalf("%s after Ctrl+K opened an overlay", tc.name)
		}
	}

	// Clicking cancels an armed prefix.
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	if !a.termForwardArmed {
		t.Fatal("Ctrl+K did not arm")
	}
	clickAt(a, tt.textX+1, tt.textY+1)
	if a.termForwardArmed {
		t.Fatal("click must cancel armed forwarding")
	}
	a.handleKey(key(tcell.KeyCtrlP, tcell.ModCtrl))
	if a.palette == nil || a.palette.Kind != "files" {
		t.Fatalf("after cancel Ctrl+P should open quick open: %+v", a.palette)
	}
	a.handleKey(key(tcell.KeyEscape, 0))

	// terminal.forwardShortcuts forwards reserved shortcuts directly while
	// keeping terminal-local clipboard/scroll behavior.
	on := true
	a.cfg.Terminal.ForwardShortcuts = &on
	ft.fb.TakeInput()
	a.handleKey(key(tcell.KeyCtrlP, tcell.ModCtrl))
	a.handleKey(key(tcell.KeyCtrlT, tcell.ModCtrl))
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "t", tcell.ModAlt))
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	if got := ft.fb.Input(); got != "\x10\x14\x1bt\x0b" {
		t.Fatalf("forwarded shortcuts = %q", got)
	}
	if a.palette != nil || a.panelVisible || a.termForwardArmed {
		t.Fatalf("forwarded shortcuts triggered UI: palette=%v panel=%v armed=%v", a.palette != nil, a.panelVisible, a.termForwardArmed)
	}
	// Local Ctrl+V paste still works in forwarding mode.
	a.setClipboard("pasted-in-forward")
	ft.fb.TakeInput()
	a.handleKey(key(tcell.KeyCtrlV, tcell.ModCtrl))
	if got := ft.fb.Input(); got != "pasted-in-forward" {
		t.Fatalf("forwarding Ctrl+V paste = %q", got)
	}
	// Local Shift+PgUp scrolling still works in forwarding mode.
	var sb strings.Builder
	for i := 0; i < 60; i++ {
		sb.WriteString("scroll-line\r\n")
	}
	ft.fb.Emit(sb.String())
	pollTerm(t, func() bool { b := 0; tt.sess.View(func(v terminal.View) { b = v.YBase() }); return b > 5 })
	a.handleKey(tcell.NewEventKey(tcell.KeyPgUp, "", tcell.ModShift))
	if tt.sess.AtBottom() {
		t.Fatal("Shift+PgUp should still scroll in forwarding mode")
	}
	// Ctrl+F6 toggles forwarding for this session without changing the saved
	// default.
	a.handleKey(key(tcell.KeyF6, tcell.ModCtrl))
	if a.terminalForwardShortcutsOn() {
		t.Fatal("Ctrl+F6 should disable forwarding for the session")
	}
	if !a.cfg.Terminal.ForwardShortcutsOn() {
		t.Fatal("Ctrl+F6 must not change the saved default")
	}
	if !strings.Contains(a.toastText, "Shortcut priority restored") {
		t.Fatalf("toggle toast = %q", a.toastText)
	}
	// With forwarding back off, Ctrl+T reaches the global toggle (and no
	// longer sends ^T).
	ft.fb.TakeInput()
	a.handleKey(key(tcell.KeyCtrlT, tcell.ModCtrl))
	if ft.fb.Input() != "" || !a.panelVisible || a.focus != focusPanel {
		t.Fatalf("Ctrl+T after toggle: input=%q panel=%v focus=%d armed=%v", ft.fb.Input(), a.panelVisible, a.focus, a.termForwardArmed)
	}
}

func TestTerminalForwardingToggleSessionAndSettingsReload(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	installFakeTerminals(a)
	a.runCommand("terminal.newInEditor")
	// Default off; toggle on for the session only.
	if a.terminalForwardShortcutsOn() {
		t.Fatal("forwarding should default off")
	}
	a.handleKey(key(tcell.KeyF6, tcell.ModCtrl))
	if !a.terminalForwardShortcutsOn() || a.cfg.Terminal.ForwardShortcutsOn() {
		t.Fatal("toggle should enable session forwarding without saving")
	}
	// Unrelated setting change keeps the session override.
	a.cfg.WordWrap = true
	if !a.terminalForwardShortcutsOn() {
		t.Fatal("unrelated settings must keep the session override")
	}
	dir := os.Getenv("OEN_CONFIG_DIR")
	// Changing the saved default applies immediately and clears the override.
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"terminal":{"forwardShortcuts":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	a.reloadSettings()
	if a.forwardOverride != nil || !a.terminalForwardShortcutsOn() {
		t.Fatalf("changed default true: override=%v on=%v", a.forwardOverride, a.terminalForwardShortcutsOn())
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"terminal":{"forwardShortcuts":false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	a.reloadSettings()
	if a.forwardOverride != nil || a.terminalForwardShortcutsOn() {
		t.Fatalf("changed default false: override=%v on=%v", a.forwardOverride, a.terminalForwardShortcutsOn())
	}
}

func TestTerminalModifierKeySuperPasteCopyAndChords(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	reg := installFakeTerminals(a)
	a.runCommand("terminal.newInEditor")
	tt := a.ActiveTab().Term
	ft := (*reg)[0]
	// Super paste/copy only when keyboard.modifierKey enables Super.
	a.cfg.Keyboard.ModifierKey = "control+super"
	a.setClipboard("super-paste")
	ft.fb.TakeInput()
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "v", tcell.ModMeta))
	if got := ft.fb.Input(); got != "super-paste" {
		t.Fatalf("Super+V paste = %q", got)
	}
	// Super+C with no selection does nothing (no interrupt).
	ft.fb.TakeInput()
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModMeta))
	if got := ft.fb.Input(); got != "" {
		t.Fatalf("Super+C without selection sent %q", got)
	}
	// With a selection, Super+C copies it.
	ft.fb.Emit("copy-source\r\n")
	waitRender(t, a, 120, 34, "copy-source")
	renderRows(a, 120, 34)
	a.handleMouse(tcell.NewEventMouse(tt.textX, tt.textY, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(tt.textX+10, tt.textY, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(tt.textX+10, tt.textY, tcell.ButtonNone, tcell.ModNone))
	if a.termSelectedText() != "copy-source" {
		t.Fatalf("selected = %q", a.termSelectedText())
	}
	a.setClipboard("unchanged")
	ft.fb.TakeInput()
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModMeta))
	if a.readClipboard() != "copy-source" || a.termHasSelection() {
		t.Fatalf("Super+C copy clipboard=%q selection=%v", a.readClipboard(), a.termHasSelection())
	}
	if ft.fb.Input() != "" {
		t.Fatalf("Super+C copy sent input %q", ft.fb.Input())
	}
	// Ctrl+C without selection still interrupts.
	a.handleKey(key(tcell.KeyCtrlC, tcell.ModCtrl))
	if ft.fb.Input() != "\x03" {
		t.Fatalf("Ctrl+C without selection = %q", ft.fb.Input())
	}

	// Super+V pastes even when terminal.ctrlVPastes is false; Ctrl+V sends ^V.
	no := false
	a.cfg.Terminal.CtrlVPastes = &no
	a.setClipboard("super-even-off")
	ft.fb.TakeInput()
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "v", tcell.ModMeta))
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "V", tcell.ModMeta|tcell.ModShift))
	a.handleKey(key(tcell.KeyCtrlV, tcell.ModCtrl))
	if got := ft.fb.Input(); got != "super-even-off"+"super-even-off"+"\x16" {
		t.Fatalf("super paste with ctrlVPastes=false = %q", got)
	}

	// modifierKey=super uses Super for Ctrl-bound shortcuts and passes
	// physical Ctrl through to the terminal.
	a.cfg.Keyboard.ModifierKey = "super"
	ft.fb.TakeInput()
	a.handleKey(key(tcell.KeyCtrlT, tcell.ModCtrl))
	if ft.fb.Input() != "\x14" || a.panelVisible {
		t.Fatalf("modifierKey=super physical Ctrl+T: input=%q panel=%v", ft.fb.Input(), a.panelVisible)
	}
	if !a.terminalFocused() {
		t.Fatal("terminal should still be focused")
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "t", tcell.ModMeta))
	if !a.panelVisible {
		t.Fatal("modifierKey=super Super+T should run terminal.toggle")
	}
}

func TestTerminalLinksFileURLOSC8AndNative(t *testing.T) {
	mainFile := func(root string) string { return filepath.Join(root, "main.go") }

	t.Run("file reference in editor terminal and hover", func(t *testing.T) {
		a, root := newTestApp(t)
		if err := a.OpenPath(mainFile(root)); err != nil {
			t.Fatal(err)
		}
		// Put the cursor elsewhere so the jump is observable.
		tab0 := a.ActiveTab()
		tab0.Buf.MoveTo(8, 0, false)
		reg := installFakeTerminals(a)
		a.runCommand("terminal.newInEditor")
		tt := a.ActiveTab().Term
		ft := (*reg)[0]
		// A missing file is not a link: Ctrl+click leaves the buffer alone.
		ft.fb.Emit("missing-terminal-file.go:2:1\r\n")
		waitRender(t, a, 120, 34, "missing-terminal-file.go")
		renderRows(a, 120, 34)
		a.handleMouse(tcell.NewEventMouse(tt.textX+1, tt.textY, tcell.Button1, tcell.ModCtrl))
		a.handleMouse(tcell.NewEventMouse(tt.textX+1, tt.textY, tcell.ButtonNone, tcell.ModCtrl))
		if cur := tab0.Buf.Cursor; cur.Line != 8 || cur.Col != 0 {
			t.Fatalf("unresolved file reference moved cursor: %+v", cur)
		}
		// Existing file reference on the next row.
		ft.fb.Emit("error: main.go:4:2 here\r\n")
		waitRender(t, a, 120, 34, "error: main.go:4:2")
		renderRows(a, 120, 34)
		mx, my := tt.textX+7, tt.textY+1 // 'm' of main.go on row 1
		// Ctrl hover underlines the file reference cells.
		a.handleMouse(tcell.NewEventMouse(mx, my, tcell.ButtonNone, tcell.ModCtrl))
		if a.termLinkHover == nil || !a.termLinkHover.underline || a.termLinkHover.tab != tt {
			t.Fatalf("file link hover = %+v", a.termLinkHover)
		}
		renderRows(a, 120, 34)
		canvas := renderCanvas(a, 120, 34)
		cell := canvas.Cells[my*canvas.W+mx+1]
		if !cell.Style.HasUnderline() {
			t.Fatalf("hovered file reference cell not underlined: %+v", cell)
		}
		// Releasing the modifier clears the hover underline.
		a.handleMouse(tcell.NewEventMouse(mx, my, tcell.ButtonNone, tcell.ModNone))
		if a.termLinkHover != nil {
			t.Fatalf("hover not cleared without modifier: %+v", a.termLinkHover)
		}
		// Ctrl+click opens the file at line 4, column 2 and focuses the editor.
		a.handleMouse(tcell.NewEventMouse(mx, my, tcell.Button1, tcell.ModCtrl))
		a.handleMouse(tcell.NewEventMouse(mx, my, tcell.ButtonNone, tcell.ModCtrl))
		tab := a.ActiveTab()
		if tab == nil || tab.Buf.Doc.Path != mainFile(root) || a.focus != focusEditor {
			t.Fatalf("file link open: tab=%v focus=%d", tabName(tab), a.focus)
		}
		if tab.Buf.Cursor.Line != 3 || tab.Buf.Cursor.Col != 1 {
			t.Fatalf("file link cursor = %+v, want line 3 col 1", tab.Buf.Cursor)
		}
	})

	t.Run("plain URL wrapped across rows", func(t *testing.T) {
		a, root := newTestApp(t)
		if err := a.OpenPath(mainFile(root)); err != nil {
			t.Fatal(err)
		}
		reg := installFakeTerminals(a)
		a.runCommand("terminal.new")
		tt := a.activeTerm()
		ft := (*reg)[0]
		renderRows(a, 120, 34)
		cols := tt.textCols
		longURL := "https://example.com/" + strings.Repeat("a", cols) + "-tail"
		opened := ""
		a.openURLFunc = func(u string) error { opened = u; return nil }
		ft.fb.Emit(longURL + " done\r\n")
		waitRender(t, a, 120, 34, "done")
		renderRows(a, 120, 34)
		// The URL starts on the first terminal row and wraps onto the next.
		a.handleMouse(tcell.NewEventMouse(tt.textX+9, tt.textY, tcell.Button1, tcell.ModCtrl))
		if opened != longURL {
			t.Fatalf("wrapped URL opened %q, want %q", opened, longURL)
		}
		// Hover underlines the wrapped link cells on both rows.
		a.handleMouse(tcell.NewEventMouse(tt.textX+9, tt.textY, tcell.ButtonNone, tcell.ModCtrl))
		if a.termLinkHover == nil || !a.termLinkHover.underline || len(a.termLinkHover.cells) < 2 {
			t.Fatalf("wrapped URL hover = %+v", a.termLinkHover)
		}
	})

	t.Run("OSC8 precedence and file target", func(t *testing.T) {
		a, root := newTestApp(t)
		if err := a.OpenPath(mainFile(root)); err != nil {
			t.Fatal(err)
		}
		reg := installFakeTerminals(a)
		a.runCommand("terminal.new")
		ft := (*reg)[0]
		opened := ""
		a.openURLFunc = func(u string) error { opened = u; return nil }
		ft.fb.Emit("\x1b]8;id=x;https://target.example\x07https://label.example\x1b]8;;\x07 plain\r\n")
		waitRender(t, a, 120, 34, "https://label.example plain")
		renderRows(a, 120, 34)
		tt := a.activeTerm()
		// Click on the label opens the explicit target, not the URL-looking text.
		a.handleMouse(tcell.NewEventMouse(tt.textX+10, tt.textY, tcell.Button1, tcell.ModCtrl))
		if opened != "https://target.example" {
			t.Fatalf("OSC8 label opened %q, want target", opened)
		}
		// Clicking the plain text after the OSC8 sequence opens that URL.
		opened = ""
		ft.fb.Emit("tail https://plain.example/path.\r\n")
		waitRender(t, a, 120, 34, "tail https://plain.example/path")
		renderRows(a, 120, 34)
		a.handleMouse(tcell.NewEventMouse(tt.textX+7, tt.textY+1, tcell.Button1, tcell.ModCtrl))
		if opened != "https://plain.example/path" {
			t.Fatalf("plain URL opened %q", opened)
		}
		// javascript: OSC8 targets are ignored.
		opened = ""
		ft.fb.Emit("\x1b]8;;javascript:alert(1)\x07bad\x1b]8;;\x07\r\n")
		waitRender(t, a, 120, 34, "bad")
		renderRows(a, 120, 34)
		a.handleMouse(tcell.NewEventMouse(tt.textX, tt.textY+2, tcell.Button1, tcell.ModCtrl))
		if opened != "" {
			t.Fatalf("javascript OSC8 opened %q", opened)
		}
		// Explicit local file:// OSC8 target opens in the editor.
		target := filepath.Join(root, "notes", "scratch.txt")
		slash := filepath.ToSlash(target)
		if !strings.HasPrefix(slash, "/") {
			slash = "/" + slash
		}
		uri := "file://" + slash
		if parsed, err := url.Parse(uri); err != nil || parsed.Scheme != "file" {
			t.Fatalf("bad test file URI %q: %v", uri, err)
		}
		ft.fb.Emit("\x1b]8;;" + uri + "\x07FLINK\x1b]8;;\x07\r\n")
		waitRender(t, a, 120, 34, "FLINK")
		renderRows(a, 120, 34)
		a.handleMouse(tcell.NewEventMouse(tt.textX+1, tt.textY+3, tcell.Button1, tcell.ModCtrl))
		if tab := a.ActiveTab(); tab == nil || filepath.Clean(tab.Buf.Doc.Path) != filepath.Clean(target) {
			t.Fatalf("OSC8 file link active tab = %v, want notes/scratch.txt", tabNames(a))
		}
	})

	t.Run("links native forwards OSC8 and suppresses local open", func(t *testing.T) {
		a, root := newTestApp(t)
		if err := a.OpenPath(mainFile(root)); err != nil {
			t.Fatal(err)
		}
		on := true
		a.cfg.LinksNative = &on
		reg := installFakeTerminals(a)
		a.runCommand("terminal.new")
		ft := (*reg)[0]
		opened := ""
		a.openURLFunc = func(u string) error { opened = u; return nil }
		ft.fb.Emit("\x1b]8;id=n;https://outer.example\x07\x1b[4mOSC-link\x1b[0m\x1b]8;;\x07 plain https://plain-native.example/x\r\n")
		waitRender(t, a, 120, 34, "OSC-link plain")
		renderRows(a, 120, 34)
		tt := a.activeTerm()
		canvas := renderCanvas(a, 120, 34)
		oscCell := canvas.Cells[tt.textY*canvas.W+tt.textX]
		if _, u := oscCell.Style.GetUrl(); u != "https://outer.example" {
			t.Fatalf("native OSC8 cell url = %q", u)
		}
		if !oscCell.Style.HasUnderline() {
			t.Fatal("native mode must preserve program underline")
		}
		plainCell := canvas.Cells[tt.textY*canvas.W+tt.textX+17]
		if _, u := plainCell.Style.GetUrl(); u != "https://plain-native.example/x" {
			t.Fatalf("native plain URL cell url = %q", u)
		}
		// Ctrl+click must not launch locally in native mode.
		a.handleMouse(tcell.NewEventMouse(tt.textX+2, tt.textY, tcell.Button1, tcell.ModCtrl))
		a.handleMouse(tcell.NewEventMouse(tt.textX+17, tt.textY, tcell.Button1, tcell.ModCtrl))
		if opened != "" {
			t.Fatalf("native mode opened %q locally", opened)
		}
		// Plain file references still open inside the editor in either mode.
		ft.fb.Emit("see main.go:4:2\r\n")
		waitRender(t, a, 120, 34, "see main.go:4:2")
		renderRows(a, 120, 34)
		a.handleMouse(tcell.NewEventMouse(tt.textX+5, tt.textY+1, tcell.Button1, tcell.ModCtrl))
		if tab := a.ActiveTab(); tab == nil || tab.Buf.Doc.Path != mainFile(root) || tab.Buf.Cursor.Line != 3 {
			t.Fatalf("native mode file link did not open at line 4: tab=%v cursor=%+v", tabName(tab), tab.Buf.Cursor)
		}
	})
}

func TestTerminalMouseReportingSGRAndLocalFallback(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	reg := installFakeTerminals(a)
	a.runCommand("terminal.new")
	tt := a.activeTerm()
	ft := (*reg)[0]
	if ft.sess != tt.sess {
		t.Fatal("session mismatch")
	}
	ft.fb.Emit("\x1b[?1006h\x1b[?1000h")
	pollTerm(t, func() bool {
		active, _, enc := tt.sess.MouseTracking()
		return active && enc == "SGR"
	})
	renderRows(a, 120, 34)
	mx, my := tt.textX+2, tt.textY+1 // 1-based col 3, row 2
	ft.fb.TakeInput()
	a.handleMouse(tcell.NewEventMouse(mx, my, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(mx, my, tcell.ButtonNone, tcell.ModNone))
	if got, want := ft.fb.Input(), "\x1b[<0;3;2M\x1b[<0;3;2m"; got != want {
		t.Fatalf("SGR click = %q, want %q", got, want)
	}
	if a.termSel != nil {
		t.Fatal("forwarded click must not start a local selection")
	}
	// Drag events are reported when 1002 drag tracking is enabled.
	ft.fb.Emit("\x1b[?1002h")
	pollTerm(t, func() bool { _, mode, _ := tt.sess.MouseTracking(); return mode == "DRAG" })
	renderRows(a, 120, 34)
	ft.fb.TakeInput()
	a.handleMouse(tcell.NewEventMouse(mx, my, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(mx+1, my+1, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(mx+1, my+1, tcell.ButtonNone, tcell.ModNone))
	if got, want := ft.fb.Input(), "\x1b[<0;3;2M\x1b[<32;4;3M\x1b[<0;4;3m"; got != want {
		t.Fatalf("SGR drag = %q, want %q", got, want)
	}
	// Wheel events are reported (with modifiers) instead of scrolling.
	ft.fb.TakeInput()
	a.handleMouse(tcell.NewEventMouse(mx, my, tcell.WheelUp, tcell.ModCtrl|tcell.ModAlt))
	a.handleMouse(tcell.NewEventMouse(mx, my, tcell.WheelDown, tcell.ModNone))
	if got, want := ft.fb.Input(), "\x1b[<88;3;2M\x1b[<65;3;2M"; got != want {
		t.Fatalf("SGR wheel = %q, want %q", got, want)
	}
	// Shift/Alt modifiers and release keep SGR encoding.
	ft.fb.TakeInput()
	a.handleMouse(tcell.NewEventMouse(mx, my, tcell.Button1, tcell.ModShift|tcell.ModAlt))
	a.handleMouse(tcell.NewEventMouse(mx, my, tcell.ButtonNone, tcell.ModShift))
	if got, want := ft.fb.Input(), "\x1b[<12;3;2M\x1b[<4;3;2m"; got != want {
		t.Fatalf("SGR modifiers = %q, want %q", got, want)
	}
	// Ctrl+click without a link stays local even while mouse reporting is on.
	ft.fb.TakeInput()
	a.handleMouse(tcell.NewEventMouse(mx, my, tcell.Button1, tcell.ModCtrl))
	if ft.fb.Input() != "" {
		t.Fatalf("Ctrl+click with tracking forwarded %q", ft.fb.Input())
	}
	if a.termSel == nil || !a.termSel.active {
		t.Fatal("Ctrl+click without link should start a local selection")
	}
	a.handleMouse(tcell.NewEventMouse(mx+3, my, tcell.Button1, tcell.ModCtrl))
	a.handleMouse(tcell.NewEventMouse(mx+3, my, tcell.ButtonNone, tcell.ModCtrl))
	if a.termSelecting || a.termSel == nil {
		t.Fatal("local selection drag should end cleanly")
	}

	// Tracking without SGR stays local: no bytes are sent and selection works.
	b, root2 := newTestApp(t)
	if err := b.OpenPath(filepath.Join(root2, "main.go")); err != nil {
		t.Fatal(err)
	}
	reg2 := installFakeTerminals(b)
	b.runCommand("terminal.new")
	tt2 := b.activeTerm()
	ft2 := (*reg2)[0]
	ft2.fb.Emit("\x1b[?1000h")
	pollTerm(t, func() bool {
		active, _, enc := tt2.sess.MouseTracking()
		return active && enc != "SGR"
	})
	renderRows(b, 120, 34)
	ft2.fb.TakeInput()
	b.handleMouse(tcell.NewEventMouse(tt2.textX+1, tt2.textY, tcell.Button1, tcell.ModNone))
	b.handleMouse(tcell.NewEventMouse(tt2.textX+3, tt2.textY, tcell.Button1, tcell.ModNone))
	b.handleMouse(tcell.NewEventMouse(tt2.textX+3, tt2.textY, tcell.ButtonNone, tcell.ModNone))
	if ft2.fb.Input() != "" {
		t.Fatalf("non-SGR tracking forwarded %q", ft2.fb.Input())
	}
	if b.termSel == nil || !b.termSel.active {
		t.Fatal("non-SGR tracking should stay local for selection")
	}
}

func TestTTTKeymapTerminalSendNextKeyBinding(t *testing.T) {
	a, root := newPresetApp(t, keymap.PresetTTT)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	reg := installFakeTerminals(a)
	a.runCommand("terminal.newInEditor")
	ft := (*reg)[0]
	// In the ttt preset Ctrl+K P is a global chord (quick open).
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("p"))
	if a.palette == nil || a.palette.Kind != "files" {
		t.Fatalf("ttt Ctrl+K P did not open quick open: %+v", a.palette)
	}
	if ft.fb.Input() != "" {
		t.Fatalf("ttt Ctrl+K P leaked %q", ft.fb.Input())
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	// Ctrl+K Ctrl+P sends ^P directly.
	ft.fb.TakeInput()
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(key(tcell.KeyCtrlP, tcell.ModCtrl))
	if got := ft.fb.Input(); got != "\x10" {
		t.Fatalf("ttt Ctrl+K Ctrl+P = %q", got)
	}
}
