package app

import (
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/plugin"
)

// Output panel channel names shared by the host and plugins.
const (
	outputChannelLSP       = "lsp"
	outputChannelSearch    = "search"
	outputChannelFormatter = "formatter"
	outputChannelUpdate    = "update"
	outputChannelPlugins   = "plugins"
	outputChannelSyntax    = "syntax"
)

// outputDebugChannel returns the debug channel for a target (ttt uses
// "debug:<target>").
func outputDebugChannel(target string) string {
	target = strings.TrimSpace(target)
	if target == "" {
		return "debug"
	}
	return "debug:" + target
}

// outputStore returns the shared OutputStore when available.
func (a *App) outputStore() *plugin.OutputStore {
	if a.outputs != nil {
		return a.outputs
	}
	if a.plugins != nil {
		return a.plugins.Output()
	}
	return nil
}

// logOutput appends a line to one Output panel channel. Multi-line text is
// split into separate lines; trailing newlines are ignored and empty text is
// dropped.
func (a *App) logOutput(channel, level, text string) {
	store := a.outputStore()
	if store == nil || channel == "" {
		return
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return
	}
	for _, line := range strings.Split(text, "\n") {
		store.Add(plugin.OutputLine{Channel: channel, Level: level, Text: line})
	}
}

// logSearchOutput writes search / replace diagnostics to the "search" channel.
func (a *App) logSearchOutput(level, text string) { a.logOutput(outputChannelSearch, level, text) }

// logFormatterOutput writes formatter diagnostics to the "formatter" channel.
func (a *App) logFormatterOutput(level, text string) {
	a.logOutput(outputChannelFormatter, level, text)
}

// logUpdateOutput writes update notices to the "update" channel.
func (a *App) logUpdateOutput(level, text string) { a.logOutput(outputChannelUpdate, level, text) }

// logDebugOutput writes adapter output to the "debug:<target>" channel.
func (a *App) logDebugOutput(target, level, text string) {
	a.logOutput(outputDebugChannel(target), level, text)
}

// clearActiveOutputChannel clears the currently selected Output channel.
func (a *App) clearActiveOutputChannel() {
	store := a.outputStore()
	if store == nil {
		a.toast("No output yet", toastInfo)
		return
	}
	ch := a.panelChannelName()
	if ch == "" {
		return
	}
	store.ClearChannel(ch)
	a.panelScroll = 0
	a.panelFollow = true
	a.toast("Cleared output channel "+ch, toastInfo)
}
