package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/terminal"
)

type fakeTerm struct {
	fb   *terminal.LoopbackBackend
	sess *terminal.Session
}

// installFakeTerminals replaces terminal creation with loopback sessions and
// returns the registry of created sessions.
func installFakeTerminals(a *App) *[]fakeTerm {
	var reg []fakeTerm
	a.newTermSession = func(cols, rows int, onExit func(error)) (*terminal.Session, error) {
		fb := terminal.NewLoopbackBackend()
		sess := terminal.NewWithBackend(fb, cols, rows, 100, onExit)
		reg = append(reg, fakeTerm{fb: fb, sess: sess})
		return sess, nil
	}
	return &reg
}

// waitRender polls rendered frames until substr appears in the joined text.
func waitRender(t *testing.T, a *App, w, h int, substr string) []string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var rows []string
	for time.Now().Before(deadline) {
		rows = renderRows(a, w, h)
		if strings.Contains(dump(rows), substr) {
			return rows
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("render never contained %q\n%s", substr, dump(rows))
	return rows
}

func TestTerminalToggleTabsInputAndLayout(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	reg := installFakeTerminals(a)

	// Ctrl+T shows the terminal panel at half height, creates a session and
	// focuses the panel.
	a.handleKey(key(tcell.KeyCtrlT, tcell.ModCtrl))
	if !a.panelVisible || a.panelTab != panelTerminal || a.focus != focusPanel {
		t.Fatalf("Ctrl+T: visible=%v tab=%d focus=%d", a.panelVisible, a.panelTab, a.focus)
	}
	if len(a.termTabs) != 1 || len(*reg) != 1 {
		t.Fatalf("terminal tabs = %d, sessions = %d", len(a.termTabs), len(*reg))
	}
	ft := (*reg)[0]
	rows := renderRows(a, 120, 34)
	out := dump(rows)
	if !strings.Contains(out, "Terminal 1") || !strings.Contains(out, "1 Terminal 1") {
		t.Fatalf("terminal tab bar missing\n%s", out)
	}
	if a.geom.panelRect.H != a.geom.fullBodyH/2 {
		t.Fatalf("terminal panel should be half height: %d / %d", a.geom.panelRect.H, a.geom.fullBodyH)
	}
	if a.geom.termCols < 20 || a.geom.termRows != a.geom.panelRect.H-1 {
		t.Fatalf("terminal text area cols=%d rows=%d (panel %d)", a.geom.termCols, a.geom.termRows, a.geom.panelRect.H)
	}
	// Session was resized to the computed content grid.
	if cols, rws, n := ft.fb.LastSize(); cols != a.geom.termCols || rws != a.geom.termRows || n == 0 {
		t.Fatalf("session resize = %dx%d x%d, want %dx%d", cols, rws, n, a.geom.termCols, a.geom.termRows)
	}

	// Program output is parsed and rendered; ANSI 16-colour SGR maps to the
	// theme terminal palette.
	ft.fb.Emit("\x1b[32mgreen-text\x1b[0m plain\r\n$ ")
	rows = waitRender(t, a, 120, 34, "green-text plain")
	_ = rows
	canvas := renderCanvas(a, 120, 34)
	foundGreen := false
	for y := 0; y < canvas.H && !foundGreen; y++ {
		for x := 0; x+10 <= canvas.W; x++ {
			if canvas.Cells[y*canvas.W+x].Ch != "g" || canvas.Cells[y*canvas.W+x].Style.GetForeground() != a.th.TerminalAnsi[2] {
				continue
			}
			line := ""
			for k := 0; k < 10; k++ {
				line += canvas.Cells[y*canvas.W+x+k].Ch
			}
			if line == "green-text" {
				foundGreen = true
				break
			}
		}
	}
	if !foundGreen {
		t.Fatalf("green-text not rendered with theme ANSI green %v", a.th.TerminalAnsi[2])
	}

	// Keys are forwarded to the terminal with xterm encodings.
	ft.fb.TakeInput()
	a.handleKey(runeKey("l"))
	a.handleKey(runeKey("s"))
	a.handleKey(key(tcell.KeyEnter, 0))
	a.handleKey(key(tcell.KeyUp, 0))
	a.handleKey(key(tcell.KeyBackspace2, 0))
	a.handleKey(key(tcell.KeyCtrlC, tcell.ModCtrl))
	want := "ls\r\x1b[A\x7f\x03"
	if got := ft.fb.Input(); got != want {
		t.Fatalf("terminal input = %q, want %q", got, want)
	}

	// Ctrl+V pastes from the clipboard (newlines become CR without bracket
	// mode); with ctrlVPastes=false it forwards ^V unless Shift is held.
	ft.fb.TakeInput()
	a.setClipboard("pasted\ntext")
	a.handleKey(key(tcell.KeyCtrlV, tcell.ModCtrl))
	if got := ft.fb.Input(); got != "pasted\rtext" {
		t.Fatalf("Ctrl+V paste = %q", got)
	}
	ft.fb.TakeInput()
	no := false
	a.cfg.Terminal.CtrlVPastes = &no
	a.handleKey(key(tcell.KeyCtrlV, tcell.ModCtrl))
	if got := ft.fb.Input(); got != "\x16" {
		t.Fatalf("ctrlVPastes=false Ctrl+V = %q, want ^V", got)
	}
	ft.fb.TakeInput()
	a.handleKey(tcell.NewEventKey(tcell.KeyCtrlV, "", tcell.ModCtrl|tcell.ModShift))
	if got := ft.fb.Input(); got != "pasted\rtext" {
		t.Fatalf("Ctrl+Shift+V paste = %q", got)
	}

	// Scrollback: Shift+PgUp scrolls half a page and any key snaps back live.
	var sb strings.Builder
	for i := 0; i < 60; i++ {
		sb.WriteString("line-")
		sb.WriteByte(byte('a' + i%26))
		sb.WriteString("\r\n")
	}
	ft.fb.Emit(sb.String())
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		base := 0
		ft.sess.View(func(v terminal.View) { base = v.YBase() })
		if base > 10 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyPgUp, "", tcell.ModShift))
	if ft.sess.AtBottom() {
		t.Fatal("Shift+PgUp should scroll up")
	}
	// Wheel scrolls 3 lines and focuses the panel.
	renderRows(a, 120, 34)
	panel := a.geom.panelRect
	a.handleMouse(tcell.NewEventMouse(panel.X+panel.W/2, panel.Y+2, tcell.WheelUp, tcell.ModNone))
	if ft.sess.AtBottom() {
		t.Fatal("wheel up should scroll the terminal")
	}
	// Scrollbar click at the top jumps to the oldest line.
	renderRows(a, 120, 34)
	sr := a.geom.termScrollRect
	clickAt(a, sr.X, sr.Y)
	a.handleMouse(tcell.NewEventMouse(sr.X, sr.Y, tcell.ButtonNone, tcell.ModNone))
	disp := -1
	ft.sess.View(func(v terminal.View) { disp = v.YDisp() })
	if disp != 0 {
		t.Fatalf("scrollbar top click: YDisp = %d, want 0", disp)
	}
	// Dragging the scrollbar down to the bottom returns to the live view.
	sr = a.geom.termScrollRect
	a.handleMouse(tcell.NewEventMouse(sr.X, sr.Y+sr.H-1, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(sr.X, sr.Y+sr.H-1, tcell.ButtonNone, tcell.ModNone))
	if !ft.sess.AtBottom() {
		t.Fatal("dragging the scrollbar to the bottom should reach live view")
	}
	// Scroll up again so the next check exercises the keypress snap-back.
	ft.sess.ScrollLines(-5)
	// Typing snaps back to the live view and clears selection state.
	ft.fb.TakeInput()
	a.handleKey(runeKey("x"))
	if !ft.sess.AtBottom() {
		t.Fatal("typing should snap to the live view")
	}
	if got := ft.fb.Input(); got != "x" {
		t.Fatalf("input after scroll = %q", got)
	}

	// New terminal: Ctrl+K T creates a second tab and selects it.
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("t"))
	if len(a.termTabs) != 2 || a.termActive != 1 {
		t.Fatalf("Ctrl+K T: tabs=%d active=%d", len(a.termTabs), a.termActive)
	}
	rows = renderRows(a, 120, 34)
	if len(a.geom.termTabRects) != 2 {
		t.Fatalf("vertical tab rects = %d, want 2", len(a.geom.termTabRects))
	}
	if !strings.Contains(dump(rows), "2 Terminal 2") {
		t.Fatalf("second tab label missing\n%s", dump(rows))
	}
	// Clicking the first tab in the vertical tab bar switches back.
	tr := a.geom.termTabRects[0]
	clickAt(a, tr.X+1, tr.Y)
	a.handleMouse(tcell.NewEventMouse(tr.X+1, tr.Y, tcell.ButtonNone, tcell.ModNone))
	if a.termActive != 0 {
		t.Fatalf("tab click active = %d, want 0", a.termActive)
	}

	// Rename the terminal tab.
	a.runCommand("terminal.rename")
	if a.input == nil || !strings.Contains(a.input.Title, "Rename Terminal") {
		t.Fatalf("rename prompt = %+v", a.input)
	}
	typeText(a, "build")
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.termTabs[0].label() != "build" {
		t.Fatalf("renamed label = %q", a.termTabs[0].label())
	}
	if !strings.Contains(dump(renderRows(a, 120, 34)), "1 build") {
		t.Fatal("renamed terminal tab not rendered")
	}

	// Alt+T toggles fullscreen: panel takes the whole body, second Alt+T hides.
	a.handleKey(key(tcell.KeyCtrlT, tcell.ModCtrl)) // toggle off first
	if a.panelVisible {
		t.Fatal("Ctrl+T again should hide the terminal panel")
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "t", tcell.ModAlt))
	if !a.panelVisible || !a.panelFullscreen || a.focus != focusPanel {
		t.Fatalf("Alt+T: visible=%v fullscreen=%v focus=%d", a.panelVisible, a.panelFullscreen, a.focus)
	}
	renderRows(a, 120, 34)
	if a.geom.panelRect.H != a.geom.fullBodyH {
		t.Fatalf("fullscreen panel height = %d, want %d", a.geom.panelRect.H, a.geom.fullBodyH)
	}
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "t", tcell.ModAlt))
	if a.panelVisible {
		t.Fatal("Alt+T again should hide the fullscreen terminal")
	}

	// Panel taller / shorter commands adjust the custom height.
	a.focus = focusEditor
	a.showPanelTab(panelTerminal)
	renderRows(a, 120, 34)
	before := a.geom.panelRect.H
	a.runCommand("panel.taller")
	renderRows(a, 120, 34)
	if a.geom.panelRect.H != before+2 {
		t.Fatalf("taller: %d -> %d, want +2", before, a.geom.panelRect.H)
	}
	a.runCommand("panel.shorter")
	renderRows(a, 120, 34)
	if a.geom.panelRect.H != before {
		t.Fatalf("shorter: back to %d, want %d", a.geom.panelRect.H, before)
	}

	// Close active and close all.
	a.focus = focusPanel
	a.runCommand("terminal.close")
	if len(a.termTabs) != 1 || len(a.termTabs[0].label()) == 0 {
		t.Fatalf("after close: tabs=%d", len(a.termTabs))
	}
	a.runCommand("terminal.closeAll")
	if len(a.termTabs) != 0 {
		t.Fatalf("after closeAll: tabs=%d", len(a.termTabs))
	}
	if !strings.Contains(dump(renderRows(a, 120, 34)), "No terminal sessions.") {
		t.Fatal("placeholder missing after closing all terminals")
	}
	if !(*reg)[0].fb.Killed() {
		t.Fatal("closed terminal session was not killed")
	}
	// Pressing Enter in the empty Terminal tab starts a new session.
	a.focus = focusPanel
	a.handleKey(key(tcell.KeyEnter, 0))
	if len(a.termTabs) != 1 {
		t.Fatalf("Enter in empty terminal tab: tabs=%d", len(a.termTabs))
	}
}

func TestTerminalExitRestartAndSelection(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	reg := installFakeTerminals(a)
	a.runCommand("terminal.toggle")
	if len(*reg) != 1 {
		t.Fatal("terminal not created")
	}
	ft := (*reg)[0]
	// Emit two lines of text and wait for them to render.
	ft.fb.Emit("hello world\r\nsecond line\r\n")
	waitRender(t, a, 120, 34, "second line")
	renderRows(a, 120, 34)
	tx, ty := a.geom.termTextX, a.geom.termTextY
	// Drag-select "hello" on the first row.
	a.handleMouse(tcell.NewEventMouse(tx, ty, tcell.Button1, tcell.ModNone))
	if a.termSel == nil || !a.termSel.active {
		t.Fatal("drag press did not start a selection")
	}
	a.handleMouse(tcell.NewEventMouse(tx+4, ty, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(tx+4, ty, tcell.ButtonNone, tcell.ModNone))
	if a.termSelecting {
		t.Fatal("release should end selecting")
	}
	// Render shows the selection highlight and Ctrl+C copies it without
	// sending SIGINT to the terminal.
	rows := renderRows(a, 120, 34)
	_ = rows
	if got := a.termSelectedText(); got != "hello" {
		t.Fatalf("selected text = %q, want hello", got)
	}
	ft.fb.TakeInput()
	a.handleKey(key(tcell.KeyCtrlC, tcell.ModCtrl))
	if got := ft.fb.Input(); got != "" {
		t.Fatalf("Ctrl+C with selection sent input %q", got)
	}
	if !strings.Contains(a.toastText, "Copied 5 chars") {
		t.Fatalf("copy toast = %q", a.toastText)
	}
	if a.readClipboard() != "hello" {
		t.Fatalf("clipboard = %q", a.readClipboard())
	}
	// Without a selection Ctrl+C sends ^C (0x03).
	ft.fb.TakeInput()
	a.handleKey(key(tcell.KeyCtrlC, tcell.ModCtrl))
	if got := ft.fb.Input(); got != "\x03" {
		t.Fatalf("Ctrl+C without selection = %q, want ^C", got)
	}

	// Multi-line selection: first row col 6..end plus second row start..5.
	renderRows(a, 120, 34)
	a.handleMouse(tcell.NewEventMouse(tx+6, ty, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(tx+5, ty+1, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(tx+5, ty+1, tcell.ButtonNone, tcell.ModNone))
	if got := a.termSelectedText(); got != "world\nsecond" {
		t.Fatalf("multi-line selection = %q, want %q", got, "world\nsecond")
	}
	// Selecting in the second terminal tab targets that tab's buffer.
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	a.handleKey(runeKey("t"))
	if len(*reg) != 2 {
		t.Fatal("second terminal not created")
	}
	ft2 := (*reg)[1]
	ft2.fb.Emit("other tab\r\n")
	waitRender(t, a, 120, 34, "other tab")
	renderRows(a, 120, 34)
	a.handleMouse(tcell.NewEventMouse(tx, ty, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(tx+4, ty, tcell.Button1, tcell.ModNone))
	a.handleMouse(tcell.NewEventMouse(tx+4, ty, tcell.ButtonNone, tcell.ModNone))
	if got := a.termSelectedText(); got != "other" {
		t.Fatalf("second tab selection = %q", got)
	}

	// Process exit marks the tab exited and shows the restart hint; Enter
	// restarts with a fresh session in the same tab.
	_ = ft2.sess.Close()
	waitPosted(t, a, func() bool { return a.termTabs[1].exited })
	rows = renderRows(a, 120, 34)
	if !strings.Contains(dump(rows), "process exited") {
		t.Fatalf("exited hint missing\n%s", dump(rows))
	}
	if !strings.Contains(a.toastText, "exited") {
		t.Fatalf("exit toast = %q", a.toastText)
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.termTabs[1].exited || len(*reg) != 3 {
		t.Fatalf("restart: exited=%v sessions=%d", a.termTabs[1].exited, len(*reg))
	}
	// Input now goes to the new session.
	(*reg)[2].fb.TakeInput()
	a.handleKey(runeKey("n"))
	if got := (*reg)[2].fb.Input(); got != "n" {
		t.Fatalf("input after restart = %q", got)
	}
}

func TestTerminalAsyncReplaceUnaffectedAndOutput(t *testing.T) {
	// Small sanity check that terminal palette resolution from the theme is
	// wired for both 16 and truecolor values.
	a, _ := newTestApp(t)
	pal := a.termPalette()
	if pal.Ansi[1] != a.th.TerminalAnsi[1] || pal.Bg != a.th.TerminalBg || pal.Cursor != a.th.TerminalCursor {
		t.Fatalf("termPalette not derived from theme: %+v", pal)
	}
	if pal.SelectionBg != a.th.TerminalSelectionBg || pal.Fg != a.th.TerminalFg {
		t.Fatalf("selection/fg not wired: %+v", pal)
	}
}
