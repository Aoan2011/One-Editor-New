package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

// Diagnostic is one problem reported for a file.
type Diagnostic struct {
	Line, Col       int
	EndLine, EndCol int
	Severity        int // 1 error, 2 warning, 3 information, 4 hint
	Message         string
	Source          string
}

// Hooks connects a Client to its owner. All callbacks may be nil.
type Hooks struct {
	OnDiagnostics func(path string, diags []Diagnostic)
	OnLog         func(line string)
	OnState       func(state string)
	// OnMessage receives window/showMessage notifications.
	OnMessage func(kind int, message string)
	// OnRefresh receives workspace/*/refresh requests from the server; kind is
	// "inlayHint", "semanticTokens", "codeLens" or "diagnostic".
	OnRefresh func(kind string)
	// OnApplyEdit applies a server-initiated workspace/applyEdit and reports
	// whether it was applied.
	OnApplyEdit func(edit *WorkspaceEdit) bool
	// OnConfiguration answers one item of a workspace/configuration request.
	OnConfiguration func(item ConfigurationItem) any
	// OnExit is invoked once when the server connection closes unexpectedly
	// (the process crashed or stdout/stderr reached EOF) while the client was
	// not closed by its owner. Intentional Close calls never fire it.
	OnExit func(err error)
}

// Client is one running language server process (or a connection-only client
// built on an existing Conn).
type Client struct {
	cmd    *exec.Cmd
	conn   *Conn
	root   string
	hooks  Hooks
	mu     sync.Mutex
	closed bool

	caps          ServerCapabilities
	serverInfo    ServerInfo
	initResultRaw json.RawMessage
	settings      any
}

// StartOptions configures StartWithOptions.
type StartOptions struct {
	Command               string
	Args                  []string
	Root                  string
	Hooks                 Hooks
	Env                   []string // extra environment entries appended to os.Environ()
	InitializationOptions any
	// Settings, when non-nil, is sent as workspace/didChangeConfiguration right
	// after the initialize handshake and also answers workspace/configuration
	// requests when no OnConfiguration hook is installed.
	Settings any
}

// Start launches command (with args) in root and performs the initialize
// handshake.
func Start(ctx context.Context, command string, args []string, root string, hooks Hooks) (*Client, error) {
	return StartWithOptions(ctx, StartOptions{Command: command, Args: args, Root: root, Hooks: hooks})
}

// StartWithOptions is Start with initialization options and extra environment.
func StartWithOptions(ctx context.Context, opts StartOptions) (*Client, error) {
	cmd := exec.Command(opts.Command, opts.Args...)
	cmd.Dir = opts.Root
	if len(opts.Env) > 0 {
		cmd.Env = append(os.Environ(), opts.Env...)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c := newConnClient(NewConn(stdout, stdin), opts.Root, opts.Hooks)
	c.cmd = cmd
	c.settings = opts.Settings
	go c.logStderr(stderr)
	c.conn.Start()
	go c.watchExit()

	initCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	params := initializeParams(opts.Root, opts.InitializationOptions)
	var initResult json.RawMessage
	if err := c.conn.Call(initCtx, "initialize", params, &initResult); err != nil {
		c.Close()
		return nil, fmt.Errorf("initialize %s: %w", opts.Command, err)
	}
	c.applyInitializeResult(initResult)
	if err := c.conn.Notify("initialized", map[string]any{}); err != nil {
		c.Close()
		return nil, err
	}
	if opts.Settings != nil {
		_ = c.conn.Notify("workspace/didChangeConfiguration", map[string]any{"settings": opts.Settings})
	}
	if c.hooks.OnState != nil {
		c.hooks.OnState("ready")
	}
	return c, nil
}

// watchExit invokes Hooks.OnExit when the connection drops without an explicit
// Close from the owner. The exit callback runs on a separate goroutine.
func (c *Client) watchExit() {
	<-c.conn.Done()
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed || c.hooks.OnExit == nil {
		return
	}
	err := c.conn.Err()
	if err == nil {
		err = fmt.Errorf("connection closed")
	}
	c.hooks.OnExit(err)
}

// newConnClient builds a Client over an existing Conn without spawning a
// process. The caller must call conn.Start().
func newConnClient(conn *Conn, root string, hooks Hooks) *Client {
	c := &Client{conn: conn, root: root, hooks: hooks}
	conn.SetHandlers(c.handleNotify, c.handleRequest)
	return c
}

// applyInitializeResult decodes and stores the initialize result.
func (c *Client) applyInitializeResult(raw json.RawMessage) {
	var res struct {
		Capabilities ServerCapabilities `json:"capabilities"`
		ServerInfo   ServerInfo         `json:"serverInfo"`
	}
	if len(raw) > 0 && string(raw) != "null" {
		_ = json.Unmarshal(raw, &res)
	}
	c.mu.Lock()
	c.caps = res.Capabilities
	c.serverInfo = res.ServerInfo
	c.initResultRaw = append(json.RawMessage(nil), raw...)
	c.mu.Unlock()
}

// Capabilities returns the capabilities advertised during initialize.
func (c *Client) Capabilities() ServerCapabilities {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.caps
}

// ServerInfo returns the server name and version from initialize.
func (c *Client) ServerInfo() ServerInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.serverInfo
}

// initializeParams builds the initialize request params.
func initializeParams(root string, initOptions any) map[string]any {
	params := map[string]any{
		"processId":        os.Getpid(),
		"clientInfo":       map[string]any{"name": "one-editor-new"},
		"rootUri":          PathToURI(root),
		"workspaceFolders": []map[string]any{{"uri": PathToURI(root), "name": filepath.Base(root)}},
		"capabilities":     clientCapabilities(),
	}
	if initOptions != nil {
		params["initializationOptions"] = initOptions
	} else {
		params["initializationOptions"] = map[string]any{}
	}
	return params
}

// clientCapabilities returns the ClientCapabilities advertised to servers.
func clientCapabilities() map[string]any {
	return map[string]any{
		"textDocument": map[string]any{
			"synchronization": map[string]any{
				"dynamicRegistration": false,
				"willSave":            false,
				"didSave":             true,
				"willSaveWaitUntil":   false,
			},
			"completion": map[string]any{
				"dynamicRegistration": false,
				"completionItem": map[string]any{
					"snippetSupport":      true,
					"documentationFormat": []string{"markdown", "plaintext"},
					"resolveSupport": map[string]any{
						"properties": []string{"documentation", "detail", "additionalTextEdits"},
					},
				},
				"completionItemKind": map[string]any{
					"valueSet": []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25},
				},
			},
			"hover": map[string]any{
				"contentFormat": []string{"markdown", "plaintext"},
			},
			"signatureHelp": map[string]any{
				"signatureInformation": map[string]any{
					"documentationFormat":    []string{"markdown", "plaintext"},
					"parameterInformation":   map[string]any{"labelOffsetSupport": true},
					"activeParameterSupport": true,
				},
			},
			"definition":     map[string]any{"linkSupport": true},
			"implementation": map[string]any{"linkSupport": true},
			"typeDefinition": map[string]any{"linkSupport": true},
			"references":     map[string]any{},
			"documentSymbol": map[string]any{
				"dynamicRegistration":               false,
				"hierarchicalDocumentSymbolSupport": true,
				"symbolKind":                        map[string]any{"valueSet": []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26}},
			},
			"rename":          map[string]any{"prepareSupport": false},
			"formatting":      map[string]any{"dynamicRegistration": false},
			"rangeFormatting": map[string]any{"dynamicRegistration": false},
			"codeAction": map[string]any{
				"dynamicRegistration": false,
				"codeActionLiteralSupport": map[string]any{
					"codeActionKind": map[string]any{
						"valueSet": []string{
							"quickfix", "refactor", "source", "source.organizeImports", "source.fixAll",
						},
					},
				},
				"isPreferredSupport": true,
				"dataSupport":        true,
			},
			"inlayHint": map[string]any{
				"dynamicRegistration": false,
				"resolveSupport":      map[string]any{"properties": []string{"tooltip", "textEdits", "label.location"}},
			},
			"diagnostic": map[string]any{
				"dynamicRegistration":    false,
				"relatedDocumentSupport": false,
			},
			"publishDiagnostics": map[string]any{"relatedInformation": false},
		},
		"workspace": map[string]any{
			"applyEdit":              true,
			"workspaceFolders":       true,
			"configuration":          true,
			"workspaceEdit":          map[string]any{"documentChanges": true},
			"didChangeConfiguration": map[string]any{"dynamicRegistration": false},
			"inlayHint":              map[string]any{"refreshSupport": true},
			"diagnostic":             map[string]any{"refreshSupport": true},
		},
		"window": map[string]any{
			"workDoneProgress": true,
			"showMessage":      map[string]any{},
		},
		"general": map[string]any{
			"positionEncodings": []string{"utf-16"},
		},
	}
}

// Alive reports whether the server process is still connected.
func (c *Client) Alive() bool {
	select {
	case <-c.conn.Done():
		return false
	default:
		return true
	}
}

// Close asks the server to shut down and kills the process if needed.
func (c *Client) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	_ = c.conn.Call(ctx, "shutdown", nil, nil)
	cancel()
	_ = c.conn.Notify("exit", nil)
	if c.cmd != nil && c.cmd.Process != nil {
		done := make(chan struct{})
		go func() {
			_ = c.cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(400 * time.Millisecond):
			_ = c.cmd.Process.Kill()
			<-done
		}
	}
	c.conn.Close()
}

func (c *Client) logStderr(rc io.Reader) {
	sc := bufio.NewScanner(rc)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		if c.hooks.OnLog != nil {
			c.hooks.OnLog(sc.Text())
		}
	}
}

func (c *Client) handleRequest(method string, params json.RawMessage) any {
	switch method {
	case "workspace/configuration":
		var p struct {
			Items []ConfigurationItem `json:"items"`
		}
		_ = json.Unmarshal(params, &p)
		out := make([]any, len(p.Items))
		for i, it := range p.Items {
			if c.hooks.OnConfiguration != nil {
				out[i] = c.hooks.OnConfiguration(it)
			} else if c.settings != nil {
				out[i] = settingsSection(c.settings, it.Section)
			}
		}
		return out
	case "workspace/applyEdit":
		var p struct {
			Edit json.RawMessage `json:"edit"`
		}
		_ = json.Unmarshal(params, &p)
		applied := false
		if c.hooks.OnApplyEdit != nil {
			if we, err := parseWorkspaceEdit(p.Edit); err == nil && we != nil {
				applied = c.hooks.OnApplyEdit(we)
			}
		}
		return map[string]any{"applied": applied}
	case "workspace/inlayHint/refresh":
		c.fireRefresh("inlayHint")
		return nil
	case "workspace/semanticTokens/refresh":
		c.fireRefresh("semanticTokens")
		return nil
	case "workspace/codeLens/refresh":
		c.fireRefresh("codeLens")
		return nil
	case "workspace/diagnostic/refresh":
		c.fireRefresh("diagnostic")
		return nil
	case "workspace/workspaceFolders":
		if c.root == "" {
			return []any{}
		}
		return []map[string]any{{"uri": PathToURI(c.root), "name": filepath.Base(c.root)}}
	case "window/workDoneProgress/create", "client/registerCapability", "client/unregisterCapability":
		return nil
	case "window/showMessageRequest":
		return nil
	default:
		return nil
	}
}

// settingsSection resolves a dotted LSP configuration section against a
// settings object. An empty section returns the whole object; a missing path
// returns nil.
func settingsSection(settings any, section string) any {
	if section == "" {
		return settings
	}
	data, err := json.Marshal(settings)
	if err != nil {
		return nil
	}
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil
	}
	var cur any = obj
	for _, part := range strings.Split(section, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		v, ok := m[part]
		if !ok {
			return nil
		}
		cur = v
	}
	return cur
}

func (c *Client) fireRefresh(kind string) {
	if c.hooks.OnRefresh != nil {
		c.hooks.OnRefresh(kind)
	}
}

func (c *Client) handleNotify(method string, params json.RawMessage) {
	switch method {
	case "textDocument/publishDiagnostics":
		var p struct {
			URI         string           `json:"uri"`
			Diagnostics []wireDiagnostic `json:"diagnostics"`
		}
		if err := json.Unmarshal(params, &p); err != nil || c.hooks.OnDiagnostics == nil {
			return
		}
		path := URIToPath(p.URI)
		c.hooks.OnDiagnostics(path, diagnosticsFromWire(p.Diagnostics))
	case "window/showMessage":
		var p struct {
			Type    int    `json:"type"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(params, &p)
		if c.hooks.OnMessage != nil {
			c.hooks.OnMessage(p.Type, p.Message)
		}
		if c.hooks.OnState != nil && p.Message != "" {
			c.hooks.OnState(p.Message)
		}
	case "window/logMessage":
		var p struct {
			Type    int    `json:"type"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(params, &p)
		if c.hooks.OnLog != nil && p.Message != "" {
			c.hooks.OnLog("server: " + p.Message)
		}
	}
}

// PathToURI converts an absolute file path to a file:// URI.
func PathToURI(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// URIToPath converts a file:// URI back to a local path.
func URIToPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return ""
	}
	p := u.Path
	if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:] // Windows drive path: /C:/x -> C:/x
	}
	return filepath.FromSlash(p)
}

// UTF16Col converts a rune column on line to an LSP UTF-16 column.
func UTF16Col(line string, runeCol int) int {
	runes := []rune(line)
	if runeCol > len(runes) {
		runeCol = len(runes)
	}
	if runeCol < 0 {
		return 0
	}
	u := 0
	for _, r := range runes[:runeCol] {
		u += utf16.RuneLen(r)
		if utf16.RuneLen(r) < 0 {
			u++
		}
	}
	return u
}

// RuneCol converts an LSP UTF-16 column on line back to a rune column,
// clamping positions past the end of the line.
func RuneCol(line string, col int) int {
	if col <= 0 {
		return 0
	}
	units := 0
	runes := 0
	for _, r := range line {
		if units >= col {
			break
		}
		units += utf16.RuneLen(r)
		if utf16.RuneLen(r) < 0 {
			units++
		}
		runes++
	}
	return runes
}

// DidOpen announces a newly opened document.
func (c *Client) DidOpen(path, languageID, text string) error {
	return c.conn.Notify("textDocument/didOpen", map[string]any{
		"textDocument": map[string]any{
			"uri":        PathToURI(path),
			"languageId": languageID,
			"version":    1,
			"text":       text,
		},
	})
}

// DidChange sends a full-document change.
func (c *Client) DidChange(path, text string, version int) error {
	return c.conn.Notify("textDocument/didChange", map[string]any{
		"textDocument":   map[string]any{"uri": PathToURI(path), "version": version},
		"contentChanges": []map[string]any{{"text": text}},
	})
}

// DidSave announces a save.
func (c *Client) DidSave(path string) error {
	return c.conn.Notify("textDocument/didSave", map[string]any{
		"textDocument": map[string]any{"uri": PathToURI(path)},
	})
}

// DidClose announces a closed document.
func (c *Client) DidClose(path string) error {
	return c.conn.Notify("textDocument/didClose", map[string]any{
		"textDocument": map[string]any{"uri": PathToURI(path)},
	})
}

func (c *Client) positionParams(path string, line, runeCol int, lineText string) map[string]any {
	return map[string]any{
		"textDocument": map[string]any{"uri": PathToURI(path)},
		"position":     map[string]any{"line": line, "character": UTF16Col(lineText, runeCol)},
	}
}

func documentationText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var mc struct {
		Kind  string `json:"kind"`
		Value string `json:"value"`
	}
	if err := json.Unmarshal(raw, &mc); err == nil {
		return mc.Value
	}
	return ""
}
