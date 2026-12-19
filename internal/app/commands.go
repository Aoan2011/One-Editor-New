package app

import (
	"path/filepath"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/fileicons"
)

// openFilePalette lists the workspace files in the fuzzy quick-open palette.
func (a *App) openFilePalette() {
	if !a.filesLoaded {
		a.refreshTree()
	}
	items := make([]PaletteItem, 0, len(a.files))
	for _, rel := range a.files {
		relCopy := rel
		base := filepath.Base(rel)
		dir := filepath.ToSlash(filepath.Dir(rel))
		if dir == "." {
			dir = ""
		}
		ic := fileicons.ForFile(rel)
		items = append(items, PaletteItem{
			Label:     base,
			Detail:    dir,
			Icon:      ic.Glyph,
			IconColor: ic.Color,
			Run: func() {
				path := filepath.Join(a.root, filepath.FromSlash(relCopy))
				if err := a.OpenPath(path); err != nil {
					a.toast("Cannot open "+relCopy+": "+err.Error(), toastError)
				}
			},
		})
	}
	a.openPalette("Find File", "files", items)
}

// openLocation opens a workspace-relative path and moves the caret to the
// 1-based line and rune column.
func (a *App) openLocation(rel string, line, col int) {
	path := filepath.Join(a.root, filepath.FromSlash(rel))
	if err := a.OpenPath(path); err != nil {
		a.toast("Cannot open "+rel+": "+err.Error(), toastError)
		return
	}
	if t := a.ActiveTab(); t != nil {
		t.Buf.MoveTo(max(0, line-1), max(0, col-1), false)
	}
}

// openBufferPalette lists open tabs.
func (a *App) openBufferPalette() {
	items := make([]PaletteItem, 0, len(a.tabs))
	for i, t := range a.tabs {
		idx := i
		tab := t
		ic := fileicons.ForFile(tab.Buf.Doc.Path)
		name := tabName(tab)
		if tab.Buf.Doc.Path == "" {
			ic = fileicons.File
		}
		items = append(items, PaletteItem{
			Label:     strings.TrimSuffix(name, "*"),
			Detail:    a.tabRel(tab),
			Icon:      ic.Glyph,
			IconColor: ic.Color,
			Run: func() {
				a.active = idx
				a.focus = focusEditor
				a.hover = nil
				a.comp = nil
			},
		})
	}
	a.openPalette("Buffers", "buffers", items)
}

// openCommandPalette lists runnable commands.
func (a *App) openCommandPalette() {
	type cmd struct {
		label, key, glyph, color string
		run                      func()
	}
	cmds := []cmd{
		{"Find File", "Ctrl+P", "\uf002", "blue", a.openFilePalette},
		{"Grep Workspace", "Ctrl+K /", "\uf002", "blue", a.openGrepPalette},
		{"New File", "Ctrl+N", "\uf15b", "green", func() { a.NewScratch() }},
		{"Save File", "Ctrl+S", "\uf0c7", "green", a.SaveActive},
		{"Close Buffer", "Ctrl+W", glyphClose, "red", a.closeActiveTab},
		{"Toggle Explorer", "Ctrl+B", fileicons.DirOpen.Glyph, "blue", a.toggleSidebar},
		{"Next Buffer", "", "\uf0c5", "mauve", func() { a.nextTab(1) }},
		{"Previous Buffer", "", "\uf0c5", "mauve", func() { a.nextTab(-1) }},
		{"Undo", "Ctrl+Z", "\uf2ea", "yellow", func() {
			if t := a.ActiveTab(); t != nil {
				t.Buf.Undo()
				a.afterEdit(t)
			}
		}},
		{"Redo", "Ctrl+Y", "\uf2f9", "yellow", func() {
			if t := a.ActiveTab(); t != nil {
				t.Buf.Redo()
				a.afterEdit(t)
			}
		}},
		{"Keymaps", "Ctrl+K ?", "\uf11c", "yellow", a.openKeymapPalette},
		{"Quit", "Ctrl+Q", "\uf011", "red", func() { a.requestQuit() }},
	}
	items := make([]PaletteItem, 0, len(cmds))
	seen := map[string]bool{}
	for _, c := range cmds {
		if seen[c.label] {
			continue
		}
		seen[c.label] = true
		items = append(items, PaletteItem{
			Label: c.label, Detail: c.key, Icon: c.glyph, IconColor: c.color, Run: c.run,
		})
	}
	items = append(items,
		PaletteItem{Label: "Plugins: Reload Plugins", Detail: "refresh", Icon: "\uf021", IconColor: "mauve", Run: a.reloadPlugins},
		PaletteItem{Label: "Plugins: Show Output", Detail: "channels", Icon: "\uf085", IconColor: "blue", Run: a.openOutputPalette},
	)
	items = append(items, a.pluginPaletteItems()...)
	a.openPalette("Commands", "commands", items)
}

// openKeymapPalette lists leader and global shortcuts.
func (a *App) openKeymapPalette() {
	items := make([]PaletteItem, 0, 24)
	for _, e := range a.leaderEntries() {
		e := e
		items = append(items, PaletteItem{
			Label: "Ctrl+K " + string(e.Key), Detail: e.Label, Icon: "\uf11c", IconColor: "blue",
			Run: e.Run,
		})
	}
	global := []struct{ key, label string }{
		{"Ctrl+P", "Find File"},
		{"Ctrl+N", "New File"},
		{"Ctrl+S", "Save File"},
		{"Ctrl+W", "Close Buffer"},
		{"Ctrl+B", "Toggle Explorer"},
		{"Ctrl+Z", "Undo"},
		{"Ctrl+Y", "Redo"},
		{"Ctrl+C", "Copy selection"},
		{"Ctrl+V", "Paste"},
		{"Ctrl+A", "Select all"},
		{"Ctrl+Space", "Trigger completion"},
		{"Shift+Arrows", "Extend selection"},
		{"Ctrl+Q", "Quit"},
		{"Esc", "Clear selection / close popup"},
	}
	for _, g := range global {
		items = append(items, PaletteItem{Label: g.key, Detail: g.label, Icon: "\uf11c", IconColor: "yellow"})
	}
	a.openPalette("Keymaps", "keymaps", items)
}
