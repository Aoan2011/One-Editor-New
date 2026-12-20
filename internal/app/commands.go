package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/fileicons"
	"github.com/one-editor-new/one-editor-new/internal/keymap"
)

// openFilePalette lists the workspace files in the fuzzy quick-open palette.
func (a *App) openFilePalette() {
	if !a.filesLoaded {
		a.refreshTree()
	}
	roots := a.workspaceRoots()
	multi := len(roots) > 1
	if a.singleFileWindow {
		items := make([]PaletteItem, 0, len(a.singleFileFiles))
		for _, f := range a.singleFileFiles {
			path := f
			ic := fileicons.ForFile(path)
			items = append(items, PaletteItem{
				Label:     filepath.Base(path),
				Detail:    filepath.ToSlash(filepath.Dir(path)),
				Icon:      ic.Glyph,
				IconColor: ic.Color,
				Run: func() {
					if err := a.OpenPath(path); err != nil {
						a.toast("Cannot open "+filepath.Base(path)+": "+err.Error(), toastError)
					}
				},
			})
		}
		a.openPalette("Find File", "files", items)
		return
	}
	items := make([]PaletteItem, 0, len(a.workspaceFiles)+len(a.recentFiles))
	// Recent files come first on an empty query so pressing Ctrl+P and Enter
	// reopens the last file; they are skipped from the workspace list below so
	// filtering never shows duplicates.
	inWorkspace := map[string]bool{}
	for _, entry := range a.workspaceFiles {
		if entry.Root < 0 || entry.Root >= len(roots) {
			continue
		}
		inWorkspace[filepath.Clean(filepath.Join(roots[entry.Root], filepath.FromSlash(entry.Rel)))] = true
	}
	seenRecent := map[string]bool{}
	for _, rp := range a.recentFiles {
		p := filepath.Clean(rp)
		if seenRecent[p] || rp == "" {
			continue
		}
		if fi, err := os.Stat(p); err != nil || fi.IsDir() {
			continue
		}
		seenRecent[p] = true
		path := p
		ic := fileicons.ForFile(path)
		detail := filepath.ToSlash(filepath.Dir(path))
		if idx, rel, ok := a.rootForPath(path); ok {
			dir := slashDir(rel)
			if multi {
				detail = a.rootName(idx)
				if dir != "" {
					detail += "/" + dir
				}
			} else {
				detail = dir
			}
		}
		items = append(items, PaletteItem{
			Label:     filepath.Base(path),
			Detail:    detail,
			Icon:      ic.Glyph,
			IconColor: ic.Color,
			Run: func() {
				if err := a.OpenPath(path); err != nil {
					a.toast("Cannot open "+filepath.Base(path)+": "+err.Error(), toastError)
				}
			},
		})
	}
	for _, entry := range a.workspaceFiles {
		entry := entry
		if entry.Root < 0 || entry.Root >= len(roots) {
			continue
		}
		full := filepath.Clean(filepath.Join(roots[entry.Root], filepath.FromSlash(entry.Rel)))
		if seenRecent[full] {
			continue
		}
		base := filepath.Base(entry.Rel)
		dir := filepath.ToSlash(filepath.Dir(entry.Rel))
		if dir == "." {
			dir = ""
		}
		detail := dir
		if multi {
			detail = a.rootName(entry.Root)
			if dir != "" {
				detail += "/" + dir
			}
		}
		ic := fileicons.ForFile(entry.Rel)
		items = append(items, PaletteItem{
			Label:     base,
			Detail:    detail,
			Icon:      ic.Glyph,
			IconColor: ic.Color,
			Run: func() {
				if entry.Root < 0 || entry.Root >= len(roots) {
					return
				}
				path := filepath.Join(roots[entry.Root], filepath.FromSlash(entry.Rel))
				if err := a.OpenPath(path); err != nil {
					a.toast("Cannot open "+entry.Rel+": "+err.Error(), toastError)
				}
			},
		})
	}
	a.openPalette("Find File", "files", items)
}

// openLocation opens a path relative to the primary workspace folder and
// moves the caret to the 1-based line and rune column.
func (a *App) openLocation(rel string, line, col int) {
	a.openLocationInRoot(0, rel, line, col)
}

// openLocationInRoot opens rel under workspace folder root at line/col.
func (a *App) openLocationInRoot(root int, rel string, line, col int) {
	roots := a.workspaceRoots()
	if root < 0 || root >= len(roots) {
		root = 0
	}
	if len(roots) == 0 {
		return
	}
	path := filepath.Join(roots[root], filepath.FromSlash(rel))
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
				a.applyActiveGit()
				a.autoRevealActive()
			},
		})
	}
	a.openPalette("Buffers", "buffers", items)
}

// openCommandPalette lists every registered command with its current
// shortcut. Plugin commands and plugin management entries follow the core
// commands.
func (a *App) openCommandPalette() {
	ctx := a.keyContext()
	cmds := a.commandTable()
	items := make([]PaletteItem, 0, len(cmds)+12)
	seen := map[string]bool{}
	byID := make(map[string]appCommand, len(cmds))
	for _, c := range cmds {
		byID[c.ID] = c
	}
	addCommand := func(c appCommand) {
		if seen[c.Title] {
			return
		}
		seen[c.Title] = true
		id := c.ID
		items = append(items, PaletteItem{
			Label:     c.Title,
			Detail:    a.keyres.ShortcutFor(id, ctx),
			Icon:      c.Glyph,
			IconColor: c.Color,
			Run:       func() { a.runCommand(id) },
		})
	}
	// Most recently used commands come first (persisted in state.json), so
	// pressing the palette shortcut and Enter repeats the last command.
	for _, id := range a.cmdHistory {
		if c, ok := byID[id]; ok {
			addCommand(c)
		}
	}
	for _, c := range cmds {
		addCommand(c)
	}
	items = append(items,
		PaletteItem{Label: "Plugins: Reload Plugins", Detail: "refresh", Icon: "\uf021", IconColor: "mauve", Run: a.reloadPlugins},
		PaletteItem{Label: "Plugins: Show Output", Detail: "channels", Icon: "\uf085", IconColor: "blue", Run: a.openOutputPalette},
	)
	items = append(items, a.pluginPaletteItems()...)
	a.openPalette("Commands", "commands", items)
}

// openKeymapPalette lists every binding of the active preset (and user
// overrides) in a searchable, editable palette: Enter edits the selected
// shortcut, Delete removes it. User overrides are saved to keybindings.json.
func (a *App) openKeymapPalette() {
	ctx := a.keyContext()
	bindings := a.keyres.Bindings()
	items := make([]PaletteItem, 0, len(bindings)+4)
	seen := map[string]bool{}
	for i := len(bindings) - 1; i >= 0; i-- {
		b := bindings[i]
		if len(b.Keys) == 0 {
			continue
		}
		label := a.commandTitle(b.Command)
		if _, ok := a.findCommand(b.Command); !ok {
			label += " (not available)"
		}
		detail := b.Label()
		if b.When != "" {
			detail += "  when " + b.When
		}
		key := detail + "|" + label
		if seen[key] {
			continue
		}
		seen[key] = true
		color := "yellow"
		if b.Source == "user" {
			color = "mauve"
		}
		if !keymap.EvalWhen(b.When, ctx) {
			color = "blue"
		}
		bb := b
		items = append(items, PaletteItem{
			Label:     detail,
			Detail:    label,
			Icon:      "\uf11c",
			IconColor: color,
			Binding:   &bb,
			Run:       func() { a.editKeybinding(bb) },
		})
	}
	items = append(items,
		PaletteItem{Label: "Open keybindings.json", Detail: "edit file", Icon: "\uf15c", IconColor: "yellow", Run: func() {
			a.closePalette()
			a.openKeybindingsJSON()
		}},
		PaletteItem{Label: "Reset All Custom Keybindings…", Detail: "restore preset", Icon: "\uf01e", IconColor: "red", Run: func() {
			a.closePalette()
			a.resetUserKeybindingsPrompt()
		}},
	)
	a.openPalette("Keymaps ("+a.cfg.KeymapPreset+" preset) — Enter edit · Del remove", "keymaps", items)
}

// openOutlinePalette lists document symbols for the active tab. Symbol data
// comes from language servers (P6); until then it explains the placeholder so
// the Outline entry point is discoverable.
func (a *App) openOutlinePalette() {
	t := a.ActiveTab()
	var items []PaletteItem
	if t == nil {
		items = []PaletteItem{{Label: "No active file", Detail: "open a file to see its outline", Icon: "\uf121", IconColor: "blue"}}
	} else {
		name := tabName(t)
		items = []PaletteItem{{Label: "No symbols available", Detail: name + " — Outline is populated by language servers (P6)", Icon: "\uf121", IconColor: "blue", Run: func() {
			a.toast("Outline: symbol data arrives with language servers (P6)", toastInfo)
		}}}
	}
	a.openPalette("Outline", "outline", items)
}
