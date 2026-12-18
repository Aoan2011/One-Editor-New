package app

// LSPManager owns language server clients by language id. It is populated by
// lsp_wire.go once the client package is available; the fields here keep the
// editor functional without any server running.
type LSPManager struct {
	servers map[string]bool
}

// lspOpen notifies the language server layer that t became active.
func (a *App) lspOpen(t *Tab) {}

// lspClose drops server-side state for a closed tab.
func (a *App) lspClose(t *Tab) {}

// lspDidSave notifies the server that t was saved.
func (a *App) lspDidSave(t *Tab) {}

// lspDidChange debounces a document change to the server.
func (a *App) lspDidChange(t *Tab) {}

// triggerCompletion asks the server for completion candidates at the caret.
func (a *App) triggerCompletion() {}
