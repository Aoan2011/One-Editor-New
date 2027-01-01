package app

import (
	"fmt"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/core"
)

// docEOLName returns the status-bar line ending label for a document.
func docEOLName(d *core.Doc) string {
	if d != nil && d.EOL == "\r\n" {
		return "CRLF"
	}
	return "LF"
}

// ChangeLineEnding converts the active buffer's line ending between LF and
// CRLF. Conversion is serialization-only: lines, cursor, selections and undo
// history are untouched, and the BOM flag (encoding fidelity) is preserved. A
// document whose serialized bytes actually change is marked dirty.
func (a *App) changeLineEnding(t *Tab, eol string) bool {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil {
		return false
	}
	if eol != "\n" && eol != "\r\n" {
		return false
	}
	d := t.Buf.Doc
	old := d.EOL
	if old == "" {
		old = "\n"
	}
	if old == eol {
		a.toast("Line ending already "+eolLabel(eol), toastInfo)
		return false
	}
	oldText := strings.Join(d.Lines, old)
	newText := strings.Join(d.Lines, eol)
	d.EOL = eol
	if oldText != newText {
		d.Dirty = true
	}
	a.toast("Line ending: "+eolLabel(eol), toastInfo)
	return oldText != newText
}

func eolLabel(eol string) string {
	if eol == "\r\n" {
		return "CRLF (\\r\\n)"
	}
	return "LF (\\n)"
}

// openLineEndingPalette shows the LF / CRLF selector for the active buffer.
func (a *App) openLineEndingPalette() {
	t := a.ActiveTab()
	if t == nil || t.Term != nil || t.Diff != nil || t.Merge != nil || t.Buf == nil {
		a.toast("Open a text file to change line endings", toastInfo)
		return
	}
	items := []PaletteItem{
		{
			Label: "LF", Detail: "\\n", Icon: "\uf0c1", IconColor: "blue",
			Run: func() { a.applyLineEndingChoice("\n") },
		},
		{
			Label: "CRLF", Detail: "\\r\\n", Icon: "\uf0c1", IconColor: "green",
			Run: func() { a.applyLineEndingChoice("\r\n") },
		},
	}
	for i := range items {
		if items[i].Label == docEOLName(t.Buf.Doc) {
			items[i].Detail = "Current · " + items[i].Detail
		}
	}
	a.openPalette("Change Line Ending", "lineending", items)
}

func (a *App) applyLineEndingChoice(eol string) {
	t := a.ActiveTab()
	if t == nil || t.Buf == nil {
		return
	}
	changed := a.changeLineEnding(t, eol)
	if changed {
		a.scheduleGitDiff(t)
	}
}

// openLineEndingStatusMenu opens the right-click menu for the status bar EOL
// item.
func (a *App) openLineEndingStatusMenu(mx, my int) {
	t := a.ActiveTab()
	cur := "\n"
	if t != nil && t.Buf != nil && t.Buf.Doc != nil && t.Buf.Doc.EOL == "\r\n" {
		cur = "\r\n"
	}
	enc := "UTF-8"
	if t != nil && t.Buf != nil && t.Buf.Doc != nil && t.Buf.Doc.BOM {
		enc = "UTF-8 with BOM"
	}
	items := []menuItem{
		{Label: "LF", Radio: true, Checked: cur == "\n", Run: func() { a.applyLineEndingChoice("\n") }},
		{Label: "CRLF", Radio: true, Checked: cur == "\r\n", Run: func() { a.applyLineEndingChoice("\r\n") }},
		{Separator: true},
		{Label: "Encoding: " + enc, Disabled: true},
	}
	a.openContextMenu("Line Endings", items, mx, my)
}

// lineEndingSummary is used in tests and menus to describe the current EOL +
// encoding fidelity state.
func lineEndingSummary(t *Tab) string {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil {
		return ""
	}
	enc := "UTF-8"
	if t.Buf.Doc.BOM {
		enc = "UTF-8 BOM"
	}
	return fmt.Sprintf("%s · %s", docEOLName(t.Buf.Doc), enc)
}
