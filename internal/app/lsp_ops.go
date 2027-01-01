package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/langtools"
)

const maxAutoLSPServerRestarts = 3

// catalogServerForSpec matches an lspServers entry to the built-in Language
// Tools catalog by id first, then by executable name (legacy lsp entries use
// the language id as their server id).
func catalogServerForSpec(spec config.LSPServerConfig) (langtools.Server, bool) {
	if s, ok := langtools.Find(spec.ID); ok {
		return s, true
	}
	parts := strings.Fields(spec.Command)
	if len(parts) == 0 {
		return langtools.Server{}, false
	}
	return langtools.LookupCommand(parts[0])
}

// effectiveLSPInitializationOptions merges catalog defaults and per-language
// overrides with the explicit initializationOptions from settings.
func (a *App) effectiveLSPInitializationOptions(spec config.LSPServerConfig, lang string) map[string]any {
	var out map[string]any
	if cat, ok := catalogServerForSpec(spec); ok {
		out = cat.InitializationOptionsFor(lang)
	}
	if len(spec.InitializationOptions) > 0 || out == nil {
		if out == nil {
			out = map[string]any{}
		}
		for k, v := range spec.InitializationOptions {
			out[k] = v
		}
	}
	return out
}

// effectiveLSPSettings returns explicit settings, falling back to the catalog
// entry's settings so legacy gopls/TypeScript entries still receive them.
func (a *App) effectiveLSPSettings(spec config.LSPServerConfig) any {
	if spec.Settings != nil {
		return spec.Settings
	}
	if cat, ok := catalogServerForSpec(spec); ok && len(cat.Settings) > 0 {
		return cat.Settings
	}
	return nil
}

// notifyMissingLSPServer logs a missing binary together with install hints and
// raises a one-time toast per server key.
func (a *App) notifyMissingLSPServer(lang string, spec config.LSPServerConfig, label, bin string, lookErr error) {
	a.lspMgr.ensure()
	key := lspServerKey(lang, spec.ID)
	msg := label + " " + bin + " not found: " + lookErr.Error()
	hint := langtools.InstallHintForCommand(bin)
	if hint != "" {
		msg += " (install: " + hint + ")"
	}
	if hintURL := langtools.InstallURLForCommand(bin); hintURL != "" {
		msg += " — " + hintURL
	}
	a.logOutput(outputChannelLSP, "warn", msg)
	if !a.lspMgr.notifiedMissing[key] {
		a.lspMgr.notifiedMissing[key] = true
		a.toast(label+": "+bin+" not found — open Language Tools for install instructions", toastWarn)
	}
}

// handleLSPServerExit runs on the UI goroutine when a registered server's
// connection drops unexpectedly. It retires the dead instance, logs the
// disconnect and schedules a bounded automatic restart.
func (a *App) handleLSPServerExit(lang, id, key, label string, exitErr error) {
	a.lspMgr.ensure()
	var cl interface{ Alive() bool }
	if byID := a.lspMgr.instances[lang]; byID != nil {
		cl = byID[id]
	}
	if cl == nil {
		return // already retired/replaced, or the start never completed
	}
	if cl.Alive() {
		return
	}
	a.retireServer(lang, id)
	a.lspMgr.crashes[key]++
	attempt := a.lspMgr.crashes[key]
	errText := "connection closed"
	if exitErr != nil {
		errText = exitErr.Error()
	}
	a.logOutput(outputChannelLSP, "warn", fmt.Sprintf("%s disconnected: %s", label, errText))
	if attempt >= maxAutoLSPServerRestarts {
		a.lspMgr.failedKeys[key] = true
		if a.primaryServerID(lang) == id {
			a.lspMgr.failed[lang] = true
		}
		a.logOutput(outputChannelLSP, "error", fmt.Sprintf("%s crashed %d times — automatic restart stopped; run \"LSP: Restart Server…\" to try again", label, attempt))
		a.toast(label+" crashed — auto-restart stopped; use LSP: Restart Server", toastError)
		a.refreshOutlineIfVisible()
		return
	}
	a.logOutput(outputChannelLSP, "info", fmt.Sprintf("%s restarting (attempt %d/%d)", label, attempt, maxAutoLSPServerRestarts))
	a.toast(label+" disconnected — restarting…", toastWarn)
	delay := a.lspRestartDelay
	if delay <= 0 {
		delay = 250 * time.Millisecond
	}
	time.AfterFunc(delay, func() {
		a.Post(func() {
			if !a.cfg.LSPEnabledOn() {
				return
			}
			a.lspOpenTabsForLang(lang)
		})
	})
}

// lspOpenTabsForLang opens/announces every live text tab of lang across all
// editor groups.
func (a *App) lspOpenTabsForLang(lang string) {
	seen := map[*Tab]bool{}
	var open func(t *Tab)
	open = func(t *Tab) {
		if t == nil || seen[t] || t.Buf == nil || t.Buf.Doc.Path == "" || t.Lang != lang {
			return
		}
		seen[t] = true
		a.lspOpen(t)
	}
	for _, t := range a.tabs {
		open(t)
	}
	for _, g := range a.groups {
		if g == nil {
			continue
		}
		for _, t := range g.Tabs {
			open(t)
		}
	}
}

// restartLSPServer manually restarts one configured server for lang,
// resetting its crash counter and reopening language features for open tabs.
func (a *App) restartLSPServer(lang, id string) bool {
	if lang == "" || id == "" {
		return false
	}
	found := false
	for _, spec := range a.cfg.ServersForLanguage(lang) {
		if spec.ID == id {
			found = true
			break
		}
	}
	if !found {
		a.toast("Language server "+id+" is not configured for "+lang, toastWarn)
		return false
	}
	a.lspMgr.ensure()
	key := lspServerKey(lang, id)
	delete(a.lspMgr.crashes, key)
	delete(a.lspMgr.notifiedMissing, key)
	a.retireServer(lang, id)
	label := lspServerLabel(lang, id)
	a.logOutput(outputChannelLSP, "info", "restarting "+label)
	a.toast("Restarting "+label+"…", toastInfo)
	a.lspOpenTabsForLang(lang)
	a.refreshOutlineIfVisible()
	return true
}

func (a *App) lspServerInstanceState(lang, id string) string {
	a.lspMgr.ensure()
	key := lspServerKey(lang, id)
	if byID := a.lspMgr.instances[lang]; byID != nil {
		if cl := byID[id]; cl != nil && cl.Alive() {
			return "running"
		}
	}
	if a.lspMgr.startingKeys[key] || (id == a.primaryServerID(lang) && a.lspMgr.starting[lang]) {
		return "starting"
	}
	if a.lspMgr.failedKeys[key] || (id == a.primaryServerID(lang) && a.lspMgr.failed[lang]) {
		return "failed"
	}
	return "stopped"
}

type lspRestartChoice struct {
	lang  string
	id    string
	label string
	bin   string
	state string
}

func configuredLSPChoices(specs []config.LSPServerConfig, lang string, a *App) []lspRestartChoice {
	out := make([]lspRestartChoice, 0, len(specs))
	for _, spec := range specs {
		parts := strings.Fields(spec.Command)
		bin := spec.Command
		if len(parts) > 0 {
			bin = parts[0]
		}
		out = append(out, lspRestartChoice{
			lang: lang, id: spec.ID, label: lspServerLabel(lang, spec.ID), bin: bin,
			state: a.lspServerInstanceState(lang, spec.ID),
		})
	}
	return out
}

// openLSPRestartPalette lists the active tab's configured language servers
// (or every explicit lspServers entry when no file is active) and restarts the
// chosen one.
func (a *App) openLSPRestartPalette() {
	var choices []lspRestartChoice
	if t := a.ActiveTab(); t != nil && t.Lang != "" {
		choices = configuredLSPChoices(a.cfg.ServersForLanguage(t.Lang), t.Lang, a)
	}
	if len(choices) == 0 {
		for _, spec := range a.cfg.LSPServers {
			langs := spec.Languages
			if len(langs) == 0 {
				langs = []string{spec.ID}
			}
			for _, lang := range langs {
				choices = append(choices, lspRestartChoice{
					lang: lang, id: spec.ID, label: lspServerLabel(lang, spec.ID), bin: spec.Command,
					state: a.lspServerInstanceState(lang, spec.ID),
				})
			}
		}
	}
	if len(choices) == 0 {
		a.toast("No language servers configured — open Language Tools to enable one", toastInfo)
		return
	}
	items := make([]PaletteItem, 0, len(choices))
	for _, ch := range choices {
		ch := ch
		items = append(items, PaletteItem{
			Label:     ch.label,
			Detail:    ch.bin + "  [" + ch.state + "]",
			Icon:      "\uf021",
			IconColor: "blue",
			Run: func() {
				a.closePalette()
				a.restartLSPServer(ch.lang, ch.id)
			},
		})
	}
	a.openPalette("Restart Language Server", "lsp-restart", items)
}

// openLSPStatusMenu opens the right-click menu for the status bar LSP item.
func (a *App) openLSPStatusMenu(mx, my int) {
	hoverOn := a.cfg.LSPHoverOn()
	items := []menuItem{
		{Label: "Show Language Server Log", Run: func() { a.openLSPOutput() }},
		{Label: "Restart Language Server…", Run: func() { a.runCommand("lsp.restartServer") }},
		{Separator: true},
		{Label: "Outline", Run: func() { a.runCommand("view.outline") }},
		{Label: "Go to Symbol…", Run: func() { a.runCommand("outline.gotoSymbol") }},
		{Label: "Language Tools", Run: func() { a.runCommand("sidebar.languageTools") }},
		{Separator: true},
		{Label: "Hover Hints", Checked: hoverOn, Run: func() {
			v := !hoverOn
			a.cfg.LSPHover = &v
			a.saveSettings()
			a.toast(fmt.Sprintf("LSP hover hints %s", onOff(v)), toastInfo)
		}},
	}
	a.openContextMenu("LSP", items, mx, my)
}

func onOff(v bool) string {
	if v {
		return "on"
	}
	return "off"
}

// openLanguageStatusMenu opens the right-click menu for the status bar
// language mode item.
func (a *App) openLanguageStatusMenu(mx, my int) {
	items := []menuItem{
		{Label: "Change Language Mode…", Run: func() { a.runCommand("editor.changeLanguageMode") }},
		{Label: "Change Indentation…", Run: func() { a.runCommand("editor.changeIndentation") }},
		{Label: "Change Line Ending…", Run: func() { a.runCommand("editor.changeLineEnding") }},
		{Separator: true},
		{Label: "Outline", Run: func() { a.runCommand("view.outline") }},
		{Label: "Go to Symbol…", Run: func() { a.runCommand("outline.gotoSymbol") }},
		{Label: "Language Tools", Run: func() { a.runCommand("sidebar.languageTools") }},
		{Label: "Show Language Server Log", Run: func() { a.openLSPOutput() }},
	}
	a.openContextMenu("Language", items, mx, my)
}

// openIndentStatusMenu opens the right-click menu for the indentation item.
func (a *App) openIndentStatusMenu(mx, my int) {
	items := []menuItem{
		{Label: "Change Indentation…", Run: func() { a.runCommand("editor.changeIndentation") }},
		{Label: "Change Language Mode…", Run: func() { a.runCommand("editor.changeLanguageMode") }},
		{Label: "Change Line Ending…", Run: func() { a.runCommand("editor.changeLineEnding") }},
	}
	a.openContextMenu("Indentation", items, mx, my)
}
