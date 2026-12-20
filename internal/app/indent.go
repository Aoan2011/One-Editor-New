package app

// openIndentPalette shows the indentation selector: choosing an entry converts
// the active buffer's leading whitespace and updates its per-buffer indent
// settings (status bar item "Spaces: N" / "Tabs: N").
func (a *App) openIndentPalette() {
	t := a.ActiveTab()
	if t == nil {
		a.toast("Open a file to change indentation", toastInfo)
		return
	}
	type choice struct {
		useTabs bool
		size    int
		label   string
	}
	choices := []choice{
		{false, 2, "Indent Using Spaces: 2"},
		{false, 4, "Indent Using Spaces: 4"},
		{false, 3, "Indent Using Spaces: 3"},
		{false, 8, "Indent Using Spaces: 8"},
		{true, 2, "Indent Using Tabs: 2"},
		{true, 4, "Indent Using Tabs: 4"},
		{true, 8, "Indent Using Tabs: 8"},
	}
	items := make([]PaletteItem, 0, len(choices))
	for _, c := range choices {
		ch := c
		detail := "Spaces"
		if ch.useTabs {
			detail = "Tabs"
		}
		if t.Buf.UseTabs == ch.useTabs && t.Buf.TabSize == ch.size {
			detail = "Current"
		}
		items = append(items, PaletteItem{
			Label:     ch.label,
			Detail:    detail,
			Icon:      "\uf03c",
			IconColor: "green",
			Run:       func() { a.applyIndent(ch.useTabs, ch.size) },
		})
	}
	a.openPalette("Select Indentation", "indent", items)
}

// applyIndent converts the active buffer to the chosen indentation and records
// it as the buffer's indent settings.
func (a *App) applyIndent(useTabs bool, size int) {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	if t.ReadOnly {
		a.toast("File is read-only (large-file protection)", toastWarn)
		return
	}
	if size < 1 || size > 16 {
		size = 4
	}
	// Reindent must run before SetIndent so it uses the old tab width as the
	// source unit.
	changed := t.Buf.Reindent(useTabs, size)
	t.Buf.SetIndent(useTabs, size)
	t.wrap = nil
	a.afterEdit(t)
	mode := "Spaces"
	if useTabs {
		mode = "Tabs"
	}
	if changed > 0 {
		a.toast("Converted indentation of "+itoa(changed)+" line(s) to "+mode+": "+itoa(size), toastInfo)
	} else {
		a.toast("Indentation set to "+mode+": "+itoa(size), toastInfo)
	}
}

// toggleSyntaxHighlight flips the syntaxHighlight setting, saves it and
// refreshes the active view immediately.
func (a *App) toggleSyntaxHighlight() {
	on := !a.cfg.SyntaxHighlightOn()
	a.cfg.SyntaxHighlight = &on
	a.saveSettings()
	if on {
		a.toast("Syntax highlighting: On", toastInfo)
	} else {
		a.toast("Syntax highlighting: Off", toastInfo)
	}
}
