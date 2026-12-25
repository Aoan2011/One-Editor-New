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

// CompletionItem is a flattened completion candidate.
type CompletionItem struct {
	Label         string
	Kind          int
	Detail        string
	Documentation string
	InsertText    string
}

// Hooks connects a Client to its owner.
type Hooks struct {
	OnDiagnostics func(path string, diags []Diagnostic)
	OnLog         func(line string)
	OnState       func(state string)
}

// Client is one running language server process.
type Client struct {
	cmd    *exec.Cmd
	conn   *Conn
	root   string
	hooks  Hooks
	mu     sync.Mutex
	closed bool
}

// Start launches command (with args) in root and performs the initialize
// handshake.
func Start(ctx context.Context, command string, args []string, root string, hooks Hooks) (*Client, error) {
	cmd := exec.Command(command, args...)
	cmd.Dir = root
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
	c := &Client{cmd: cmd, root: root, hooks: hooks}
	c.conn = NewConn(stdout, stdin)
	c.conn.SetHandlers(c.handleNotify, c.handleRequest)
	go c.logStderr(stderr)
	c.conn.Start()

	initCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	params := map[string]any{
		"processId": os.Getpid(),
		"rootUri":   PathToURI(root),
		"workspaceFolders": []map[string]any{
			{"uri": PathToURI(root), "name": filepath.Base(root)},
		},
		"capabilities": map[string]any{
			"textDocument": map[string]any{
				"synchronization": map[string]any{"didSave": true},
				"completion": map[string]any{
					"completionItem": map[string]any{
						"snippetSupport":      false,
						"documentationFormat": []string{"plaintext", "markdown"},
					},
				},
				"hover":              map[string]any{"contentFormat": []string{"plaintext", "markdown"}},
				"definition":         map[string]any{},
				"references":         map[string]any{},
				"publishDiagnostics": map[string]any{},
			},
			"workspace": map[string]any{"configuration": true, "workspaceFolders": true},
			"window":    map[string]any{"workDoneProgress": true},
		},
		"initializationOptions": map[string]any{},
	}
	var initResult json.RawMessage
	if err := c.conn.Call(initCtx, "initialize", params, &initResult); err != nil {
		c.Close()
		return nil, fmt.Errorf("initialize %s: %w", command, err)
	}
	if err := c.conn.Notify("initialized", map[string]any{}); err != nil {
		c.Close()
		return nil, err
	}
	if hooks.OnState != nil {
		hooks.OnState("ready")
	}
	return c, nil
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
			Items []json.RawMessage `json:"items"`
		}
		_ = json.Unmarshal(params, &p)
		out := make([]any, len(p.Items))
		return out
	case "workspace/applyEdit":
		return map[string]any{"applied": false}
	default:
		return nil
	}
}

func (c *Client) handleNotify(method string, params json.RawMessage) {
	switch method {
	case "textDocument/publishDiagnostics":
		var p struct {
			URI         string `json:"uri"`
			Diagnostics []struct {
				Range struct {
					Start struct {
						Line      int `json:"line"`
						Character int `json:"character"`
					} `json:"start"`
					End struct {
						Line      int `json:"line"`
						Character int `json:"character"`
					} `json:"end"`
				} `json:"range"`
				Severity int    `json:"severity"`
				Source   string `json:"source"`
				Message  string `json:"message"`
			} `json:"diagnostics"`
		}
		if err := json.Unmarshal(params, &p); err != nil || c.hooks.OnDiagnostics == nil {
			return
		}
		path := URIToPath(p.URI)
		diags := make([]Diagnostic, 0, len(p.Diagnostics))
		for _, d := range p.Diagnostics {
			sev := d.Severity
			if sev == 0 {
				sev = 1
			}
			diags = append(diags, Diagnostic{
				Line:     d.Range.Start.Line,
				Col:      d.Range.Start.Character,
				EndLine:  d.Range.End.Line,
				EndCol:   d.Range.End.Character,
				Severity: sev,
				Message:  d.Message,
				Source:   d.Source,
			})
		}
		c.hooks.OnDiagnostics(path, diags)
	case "window/showMessage":
		var p struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(params, &p)
		if c.hooks.OnState != nil && p.Message != "" {
			c.hooks.OnState(p.Message)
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

// Completion requests candidates at the caret.
func (c *Client) Completion(ctx context.Context, path string, line, runeCol int, lineText string) ([]CompletionItem, error) {
	params := c.positionParams(path, line, runeCol, lineText)
	params["context"] = map[string]any{"triggerKind": 1}
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/completion", params, &raw); err != nil {
		return nil, err
	}
	type wireItem struct {
		Label         string          `json:"label"`
		Kind          int             `json:"kind"`
		Detail        string          `json:"detail"`
		Documentation json.RawMessage `json:"documentation"`
		InsertText    string          `json:"insertText"`
		TextEdit      *struct {
			NewText string `json:"newText"`
		} `json:"textEdit"`
	}
	var items []wireItem
	if len(raw) > 0 {
		if raw[0] == '[' {
			_ = json.Unmarshal(raw, &items)
		} else {
			var list struct {
				Items []wireItem `json:"items"`
			}
			_ = json.Unmarshal(raw, &list)
			items = list.Items
		}
	}
	out := make([]CompletionItem, 0, len(items))
	for _, it := range items {
		ins := it.InsertText
		if it.TextEdit != nil && it.TextEdit.NewText != "" {
			ins = it.TextEdit.NewText
		}
		out = append(out, CompletionItem{
			Label:         it.Label,
			Kind:          it.Kind,
			Detail:        it.Detail,
			Documentation: documentationText(it.Documentation),
			InsertText:    ins,
		})
	}
	return out, nil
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

// Hover returns documentation text at the caret.
func (c *Client) Hover(ctx context.Context, path string, line, runeCol int, lineText string) (string, error) {
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/hover", c.positionParams(path, line, runeCol, lineText), &raw); err != nil {
		return "", err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var res struct {
		Contents json.RawMessage `json:"contents"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", nil
	}
	return hoverContents(res.Contents), nil
}

func hoverContents(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var mc struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(raw, &mc); err == nil && mc.Value != "" {
		return mc.Value
	}
	var many []json.RawMessage
	if err := json.Unmarshal(raw, &many); err == nil {
		parts := make([]string, 0, len(many))
		for _, m := range many {
			if t := hoverContents(m); t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, "\n\n")
	}
	return ""
}

// Location is one source location returned by references queries.
type Location struct {
	Path string
	Line int // 0-based line
	Col  int // 0-based UTF-16 column as reported by the server
}

// References asks the server for every reference to the symbol at the caret.
func (c *Client) References(ctx context.Context, path string, line, runeCol int, lineText string) ([]Location, error) {
	var raw []struct {
		URI   string `json:"uri"`
		Range struct {
			Start struct {
				Line      int `json:"line"`
				Character int `json:"character"`
			} `json:"start"`
		} `json:"range"`
	}
	params := c.positionParams(path, line, runeCol, lineText)
	params["context"] = map[string]any{"includeDeclaration": true}
	if err := c.conn.Call(ctx, "textDocument/references", params, &raw); err != nil {
		return nil, err
	}
	out := make([]Location, 0, len(raw))
	for _, loc := range raw {
		p := URIToPath(loc.URI)
		if p == "" {
			continue
		}
		out = append(out, Location{Path: p, Line: loc.Range.Start.Line, Col: loc.Range.Start.Character})
	}
	return out, nil
}

// Definition resolves the definition location of the symbol at the caret.
func (c *Client) Definition(ctx context.Context, path string, line, runeCol int, lineText string) (string, int, bool) {
	var raw json.RawMessage
	if err := c.conn.Call(ctx, "textDocument/definition", c.positionParams(path, line, runeCol, lineText), &raw); err != nil {
		return "", 0, false
	}
	type loc struct {
		URI   string `json:"uri"`
		Range struct {
			Start struct {
				Line int `json:"line"`
			} `json:"start"`
		} `json:"range"`
	}
	var one loc
	if err := json.Unmarshal(raw, &one); err == nil && one.URI != "" {
		return URIToPath(one.URI), one.Range.Start.Line, true
	}
	var many []loc
	if err := json.Unmarshal(raw, &many); err == nil && len(many) > 0 {
		return URIToPath(many[0].URI), many[0].Range.Start.Line, true
	}
	return "", 0, false
}
