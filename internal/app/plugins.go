package app

import (
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/plugin"
	"github.com/one-editor-new/one-editor-new/internal/theme"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// initPlugins wires the plugin manager to the app. The manager loads plugins
// from the user config dir, the workspace (when trusted) and an optional
// builtin filesystem; pending permission approvals are surfaced as a modal.
func (a *App) initPlugins(opts Options) {
	a.plugins = a.newPluginManager(opts)
	a.plugins.Refresh()
}

// newPluginManager constructs the manager without discovery/loading; callers
// run Refresh on the UI goroutine during synchronous or deferred startup.
func (a *App) newPluginManager(opts Options) *plugin.Manager {
	if a.outputs == nil {
		a.outputs = plugin.NewOutputStore(5000)
	}
	return plugin.NewManager(plugin.ManagerOptions{
		ConfigDir:      theme.Dir(),
		Workspace:      a.root,
		SystemDir:      opts.SystemDir,
		Builtin:        opts.Builtin,
		TrustWorkspace: opts.TrustWorkspace,
		SafeMode:       opts.SafeMode,
		Notify:         a.pluginNotify,
		ExecuteCommand: a.executeCommandByID,
		Output:         a.outputs,
	})
}

// pluginNotify turns manager notifications into editor toasts.
func (a *App) pluginNotify(level, message string) {
	switch level {
	case "error":
		a.toast(message, toastError)
	case "warn":
		a.toast(message, toastWarn)
	default:
		a.toast(message, toastInfo)
	}
}

// executeCommandByID routes oen.commands.execute to plugin commands. Core
// command ids will be added as the workbench command registry lands (P2).
func (a *App) executeCommandByID(id string) (bool, error) {
	if a.plugins == nil {
		return false, nil
	}
	handled, err := a.plugins.ExecuteCommand(id)
	if handled {
		return true, err
	}
	return false, nil
}

// pendingApproval returns the plugin currently waiting for permission
// approval, or nil.
func (a *App) pendingApproval() *plugin.ApprovalRequest {
	if a.plugins == nil {
		return nil
	}
	return a.plugins.NextApproval()
}

// handleApprovalKey handles keys while the permission dialog is open.
func (a *App) handleApprovalKey(ev *tcell.EventKey) {
	req := a.pendingApproval()
	if req == nil || a.plugins == nil {
		return
	}
	allow, deny := false, false
	switch ev.Key() {
	case tcell.KeyEnter:
		allow = true
	case tcell.KeyEscape:
		deny = true
	case tcell.KeyRune:
		switch strings.ToLower(ev.Str()) {
		case "y":
			allow = true
		case "n":
			deny = true
		}
	}
	switch {
	case allow:
		if err := a.plugins.Approve(req.ID); err != nil {
			a.toast("Plugin "+req.Name+": "+err.Error(), toastError)
		} else {
			a.toast("Approved "+req.Name, toastInfo)
		}
	case deny:
		if err := a.plugins.Deny(req.ID); err != nil {
			a.toast(err.Error(), toastError)
		} else {
			a.toast("Denied "+req.Name, toastInfo)
		}
	}
}

// drawApproval paints the modal permission dialog for the first pending
// plugin. It is drawn last so it sits above every other overlay.
func (a *App) drawApproval(c *ui.Canvas) {
	req := a.pendingApproval()
	if req == nil {
		return
	}
	th := a.th
	boxW := min(74, c.W-4)
	if boxW < 24 {
		boxW = max(10, c.W-2)
	}
	boxH := min(len(req.Permissions)+4, c.H-2)
	if boxH < 5 {
		boxH = min(5, c.H)
	}
	x := max(0, (c.W-boxW)/2)
	y := max(0, (c.H-boxH)/2)
	drawPopupBox(c, x, y, boxW, boxH, "Allow plugin permissions?", th)

	row := y + 1
	last := y + boxH - 2 // hint row
	innerW := boxW - 4
	put := func(text string, st tcell.Style) bool {
		if row > last-1 {
			return false
		}
		c.Put(x+2, row, innerW, text, st)
		row++
		return true
	}
	put(" "+req.Name+" "+req.Version+"  ("+req.ID+")", th.PopupText)
	for _, p := range req.Permissions {
		line := "• " + p.Key
		if p.Scope != "" {
			line += " [" + p.Scope + "]"
		}
		line += " — " + p.Description
		if !put(line, th.PopupText) {
			break
		}
	}
	hint := "[Enter / y] Allow    [Esc / n] Deny"
	c.Put(x+2, last, innerW, hint, th.PopupMuted)
}

// runPluginCommand executes a command provided by a plugin. Errors are
// already logged to the plugin output channel and surfaced as a toast by the
// manager's notify callback.
func (a *App) runPluginCommand(id string) {
	if a.plugins == nil {
		return
	}
	if _, err := a.plugins.ExecuteCommand(id); err != nil {
		// The manager notifies on failures; keep the toast visible even when a
		// later auto-disable notice replaced it.
		a.toast("Plugin command failed: "+err.Error(), toastError)
	}
}

// reloadPlugins re-discovers plugin directories and reloads their state.
func (a *App) reloadPlugins() {
	if a.plugins == nil {
		return
	}
	a.plugins.Refresh()
	a.toast("Plugins reloaded", toastInfo)
}

// openOutputPalette shows the plugin output channels newest-first in the
// shared palette until the dedicated Output panel arrives in P3.
func (a *App) openOutputPalette() {
	store := a.outputStore()
	if store == nil {
		return
	}
	lines := store.Lines()
	if len(lines) == 0 {
		a.toast("No plugin output yet", toastInfo)
		return
	}
	items := make([]PaletteItem, 0, len(lines))
	for i := len(lines) - 1; i >= 0; i-- {
		l := lines[i]
		glyph, color := outputLevelIcon(l.Level)
		items = append(items, PaletteItem{
			Label:     l.Text,
			Detail:    l.Channel,
			Icon:      glyph,
			IconColor: color,
		})
	}
	a.openPalette("Plugin Output", "output", items)
}

func outputLevelIcon(level string) (string, string) {
	switch level {
	case "error":
		return glyphDiagError, "red"
	case "warn":
		return glyphDiagWarn, "yellow"
	default:
		return glyphDiagInfo, "blue"
	}
}

// pluginPaletteItems converts registered plugin commands into palette rows.
// It is evaluated every time the palette opens so disabled or reloaded
// plugins disappear immediately.
func (a *App) pluginPaletteItems() []PaletteItem {
	if a.plugins == nil {
		return nil
	}
	reg := a.plugins.Registry()
	cmds := reg.Commands()
	if len(cmds) == 0 {
		return nil
	}
	names := map[string]string{}
	for _, info := range a.plugins.Plugins() {
		names[info.ID] = info.Name
	}
	items := make([]PaletteItem, 0, len(cmds))
	for _, c := range cmds {
		id := c.ID
		label := c.Title
		if c.Category != "" {
			label = c.Category + ": " + c.Title
		}
		detail := names[c.PluginID]
		if detail == "" {
			detail = c.PluginID
		}
		items = append(items, PaletteItem{
			Label:     label,
			Detail:    detail,
			Icon:      "\uf0e7",
			IconColor: "yellow",
			Run:       func() { a.runPluginCommand(id) },
		})
	}
	return items
}
