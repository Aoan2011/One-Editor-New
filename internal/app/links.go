package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/editor"
)

// linkHover is the link currently underlined under the Ctrl-hover pointer.
type linkHover struct {
	line, start, end int
}

// findLinkAt returns the link covering rune column col on line, if any. A
// position one past the link end also counts so Ctrl+click at the end works.
func findLinkAt(line string, col int) *editor.Link {
	links := editor.DetectLinks(line)
	for i := range links {
		l := &links[i]
		if col >= l.Start && col < l.End {
			return l
		}
	}
	for i := range links {
		l := &links[i]
		if col == l.End {
			return l
		}
	}
	return nil
}

// updateLinkHover refreshes the Ctrl-hover underline from a mouse move event.
func (a *App) updateLinkHover(t *Tab, mx, my int, mods tcell.ModMask) {
	if t == nil || mods&tcell.ModCtrl == 0 || a.focus != focusEditor || a.findBar != nil || a.palette != nil || a.menu != nil {
		a.linkHover = nil
		return
	}
	if mx < a.geom.editorX+a.geom.gutterW || mx >= a.geom.editorX+a.geom.editorW ||
		my < a.geom.editorY || my >= a.geom.editorY+a.geom.editorH {
		a.linkHover = nil
		return
	}
	pos, ok := a.bufferPosAt(t, mx, my)
	if !ok || pos.Line < 0 || pos.Line >= t.Buf.LineCount() {
		a.linkHover = nil
		return
	}
	link := findLinkAt(t.Buf.Line(pos.Line), pos.Col)
	if link == nil {
		a.linkHover = nil
		return
	}
	a.linkHover = &linkHover{line: pos.Line, start: link.Start, end: link.End}
}

// activateLinkAt opens the link under the pointer (Ctrl+click). It reports
// whether a link was hit.
func (a *App) activateLinkAt(t *Tab, mx, my int) bool {
	if t == nil {
		return false
	}
	pos, ok := a.bufferPosAt(t, mx, my)
	if !ok || pos.Line < 0 || pos.Line >= t.Buf.LineCount() {
		return false
	}
	link := findLinkAt(t.Buf.Line(pos.Line), pos.Col)
	if link == nil {
		return false
	}
	a.openLink(*link, t)
	return true
}

// openLink opens an HTTP(S) URL in the browser or a file reference in the
// editor at its line and column.
func (a *App) openLink(l editor.Link, from *Tab) {
	if l.Kind == editor.LinkURL {
		// In links.native mode the outer terminal owns web-link activation
		// (OSC 8); the editor must not launch a browser itself.
		if a.cfg.LinksNativeOn() {
			return
		}
		open := a.openURLFunc
		if open == nil {
			open = defaultOpenURL
		}
		if err := open(l.Text); err != nil {
			a.toast("Cannot open link: "+err.Error(), toastError)
		}
		return
	}
	base := a.root
	if from != nil && from.Buf.Doc.Path != "" {
		base = filepath.Dir(from.Buf.Doc.Path)
	}
	path, ok := editor.ResolveLinkPath(l, base)
	if !ok {
		return
	}
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		a.toast("Link target not found: "+l.Path, toastWarn)
		return
	}
	if err := a.OpenPath(path); err != nil {
		a.toast("Cannot open "+l.Path+": "+err.Error(), toastError)
		return
	}
	tb := a.ActiveTab()
	if tb == nil {
		return
	}
	if l.Line > 0 {
		line, _ := tb.Buf.GoToLine(l.Line)
		tb.Buf.UnfoldLine(line)
		if l.Col > 0 {
			tb.Buf.MoveTo(l.Line-1, l.Col-1, false)
		}
		tb.freeScroll = false
		a.wrapGoalX = -1
	}
}

// defaultOpenURL launches the platform URL opener without waiting for it.
func defaultOpenURL(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
