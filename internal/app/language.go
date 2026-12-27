package app

import (
	"sort"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/syntax"
)

// buildSyntaxRegistry builds the grammar registry from editor.grammars,
// resolving relative grammar paths against the workspace root. Missing or
// invalid grammar files are reported on the Output panel "syntax" channel.
func (a *App) buildSyntaxRegistry() *syntax.Registry {
	cfgGrammars := a.cfg.Editor.GrammarsForWorkspace(a.root)
	externals := make([]syntax.ExternalGrammar, 0, len(cfgGrammars))
	for _, g := range cfgGrammars {
		externals = append(externals, syntax.ExternalGrammar{
			Path:      g.Path,
			Language:  g.Language,
			Scope:     g.Scope,
			FileTypes: g.FileTypes,
			Aliases:   g.Aliases,
			Plugin:    g.Plugin,
		})
	}
	reg := syntax.NewRegistry(externals)
	for _, w := range reg.Warnings() {
		a.logOutput(outputChannelSyntax, "warn", w)
	}
	return reg
}

// syntaxRegistry returns the app's grammar registry, building it on demand.
func (a *App) syntaxRegistry() *syntax.Registry {
	if a.syntaxReg == nil {
		a.syntaxReg = a.buildSyntaxRegistry()
	}
	return a.syntaxReg
}

// resolveLanguage returns the language id and highlighter for path. override is
// the tab's manual language mode: "" auto-detects from the file name,
// "plaintext" disables highlighting, anything else selects that language id.
func (a *App) resolveLanguage(path, override string) (string, *syntax.Highlighter) {
	reg := a.syntaxRegistry()
	switch override {
	case "":
		if h := reg.ForPath(path); h != nil {
			return h.ID(), h
		}
		return reg.LanguageForPath(path), nil
	case "plaintext":
		return "text", nil
	}
	if h := reg.ForLanguage(override); h != nil {
		return h.ID(), h
	}
	return override, nil
}

// applyTabLanguage refreshes t.Lang and t.Syn from its path and manual
// language mode.
func (a *App) applyTabLanguage(t *Tab) {
	if t == nil || t.Buf == nil {
		return
	}
	lang, syn := a.resolveLanguage(t.Buf.Doc.Path, t.LangManual)
	t.Lang = lang
	t.Syn = syn
}

// refreshAllTabLanguages recomputes the language of every text tab after the
// grammar registry changed.
func (a *App) refreshAllTabLanguages() {
	seen := map[*Tab]bool{}
	apply := func(t *Tab) {
		if t == nil || seen[t] || t.Term != nil || t.Diff != nil || t.Merge != nil || t.Buf == nil {
			return
		}
		seen[t] = true
		oldLang := t.Lang
		a.applyTabLanguage(t)
		if t.Lang != oldLang {
			a.lspResetTabVersions(t)
		}
	}
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			apply(t)
		}
	}
	for _, t := range a.tabs {
		apply(t)
	}
}

// openLanguagePicker shows the Change Language Mode selector for the active
// tab: Auto Detect, Plain Text, and every bundled or external grammar.
func (a *App) openLanguagePicker() {
	t := a.ActiveTab()
	if t == nil || t.Term != nil || t.Diff != nil || t.Merge != nil || t.Buf == nil {
		a.toast("Open a text file to change language mode", toastInfo)
		return
	}
	if !a.cfg.SyntaxHighlightOn() {
		a.toast("Syntax highlighting is off", toastWarn)
		return
	}
	reg := a.syntaxRegistry()
	items := make([]PaletteItem, 0, 8)
	autoDetail := "Auto Detect"
	if t.Buf.Doc.Path != "" {
		if g, ok := reg.GrammarForPath(t.Buf.Doc.Path); ok {
			autoDetail = "Auto Detect · " + g.Name
		}
	}
	items = append(items,
		PaletteItem{
			Label:     "Auto Detect",
			Detail:    autoDetail,
			Icon:      "\uf0c1",
			IconColor: "blue",
			Run:       func() { a.setTabLanguageMode(t, "") },
		},
		PaletteItem{
			Label:     "Plain Text",
			Detail:    "text",
			Icon:      "\uf15c",
			IconColor: "default",
			Run:       func() { a.setTabLanguageMode(t, "plaintext") },
		},
	)
	langs := reg.Languages()
	sort.SliceStable(langs, func(i, j int) bool {
		return strings.ToLower(langs[i].Name) < strings.ToLower(langs[j].Name)
	})
	for _, g := range langs {
		lang := g
		detail := lang.ID
		if lang.External {
			if lang.Plugin != "" {
				detail = lang.ID + " · plugin " + lang.Plugin
			} else {
				detail = lang.ID + " · external"
			}
		}
		items = append(items, PaletteItem{
			Label:     lang.Name,
			Detail:    detail,
			Icon:      "\uf1c9",
			IconColor: "yellow",
			Run:       func() { a.setTabLanguageMode(t, lang.ID) },
		})
	}
	a.openPalette("Change Language Mode", "language", items)
}

// setTabLanguageMode applies a per-tab language mode: "" restores auto
// detection, "plaintext" turns syntax off for the tab, any other value selects
// a language id. The choice is remembered on the tab (and in the session), is
// kept across Save As / rename, and never edits settings, LSP or wrap
// overrides.
func (a *App) setTabLanguageMode(t *Tab, lang string) {
	if t == nil || t.Buf == nil {
		return
	}
	if lang == "text" {
		lang = "plaintext"
	}
	if lang != "" && lang != "plaintext" {
		if g, ok := a.syntaxRegistry().GrammarForLanguage(lang); ok {
			lang = g.ID
		}
	}
	oldLang := t.Lang
	t.LangManual = lang
	a.applyTabLanguage(t)
	// Move the document from the old language servers to the new ones.
	if t.Lang != oldLang && t.Buf.Doc.Path != "" {
		a.lspCloseLanguage(t, oldLang)
		a.lspResetTabVersions(t)
		a.lspOpen(t)
	}
	name := "Plain Text"
	switch {
	case lang == "":
		name = "Auto Detect"
		if t.Syn != nil {
			name += " · " + t.Syn.Name()
		}
	case t.Syn != nil:
		name = t.Syn.Name()
	}
	a.toast("Language mode: "+name, toastInfo)
}

// lspIndicatorState reports the status bar LSP state for lang: "" when no
// server is configured, otherwise "ready", "starting" or "failed".
func (a *App) lspIndicatorState(lang string) string {
	a.lspMgr.ensure()
	specs := a.cfg.ServersForLanguage(lang)
	if len(specs) == 0 {
		// Legacy direct-map state (used by tests and older code paths).
		if cl := a.lspMgr.clients[lang]; cl != nil && cl.Alive() {
			return "ready"
		}
		if a.lspMgr.starting[lang] {
			return "starting"
		}
		if a.lspMgr.failed[lang] {
			return "failed"
		}
		return ""
	}
	alive := false
	starting := false
	failed := 0
	for _, spec := range specs {
		key := lspServerKey(lang, spec.ID)
		if byID := a.lspMgr.instances[lang]; byID != nil {
			if cl := byID[spec.ID]; cl != nil && cl.Alive() {
				alive = true
			}
		}
		if a.lspMgr.startingKeys[key] {
			starting = true
		}
		if a.lspMgr.failedKeys[key] {
			failed++
		}
	}
	if alive {
		return "ready"
	}
	if starting {
		return "starting"
	}
	if a.lspMgr.failed[lang] || failed >= len(specs) {
		return "failed"
	}
	return "starting"
}

// openLSPOutput opens the Output panel on the "lsp" channel.
func (a *App) openLSPOutput() {
	for i, name := range a.outputChannelNames() {
		if name == outputChannelLSP {
			a.panelChannel = i
			break
		}
	}
	a.panelScroll = 0
	a.panelFollow = true
	a.showPanelTab(panelOutput)
}
