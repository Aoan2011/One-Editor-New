package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// recordedCall is one request or notification received by the fake server.
type recordedCall struct {
	Method string
	Params json.RawMessage
}

// fakePeer is an in-process LSP server side connected to a Client over pipes.
// Tests install method handlers and inspect recorded calls.
type fakePeer struct {
	t    *testing.T
	root string
	r    *bufio.Reader
	w    io.Writer

	writeMu sync.Mutex
	mu      sync.Mutex

	calls     []recordedCall
	handlers  map[string]func(id string, params json.RawMessage) (any, *ResponseError)
	blocked   map[string]bool
	responses map[string]Message

	closed    chan struct{}
	closeOnce sync.Once
	err       error
}

func (p *fakePeer) setErr(err error) {
	p.mu.Lock()
	if p.err == nil {
		p.err = err
	}
	p.mu.Unlock()
}

func (p *fakePeer) handle(method string, fn func(id string, params json.RawMessage) (any, *ResponseError)) {
	p.mu.Lock()
	p.handlers[method] = fn
	p.mu.Unlock()
}

func (p *fakePeer) block(method string) {
	p.mu.Lock()
	p.blocked[method] = true
	p.mu.Unlock()
}

func (p *fakePeer) unblock(method string) {
	p.mu.Lock()
	delete(p.blocked, method)
	p.mu.Unlock()
}

func (p *fakePeer) write(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	if _, err := fmt.Fprintf(p.w, "Content-Length: %d\r\n\r\n", len(data)); err != nil {
		return err
	}
	_, err = p.w.Write(data)
	return err
}

func (p *fakePeer) request(id int, method string, params any) error {
	msg := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		msg["params"] = params
	}
	return p.write(msg)
}

func (p *fakePeer) notify(method string, params any) error {
	msg := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		msg["params"] = params
	}
	return p.write(msg)
}

func (p *fakePeer) start() {
	p.closed = make(chan struct{})
	go p.loop()
}

func (p *fakePeer) loop() {
	defer p.closeOnce.Do(func() { close(p.closed) })
	for {
		msg, err := readFramedMessage(p.r)
		if err != nil {
			p.setErr(err)
			return
		}
		if msg.Method == "" {
			key := strings.Trim(string(msg.ID), `"`)
			p.mu.Lock()
			p.responses[key] = msg
			p.mu.Unlock()
			continue
		}
		p.mu.Lock()
		p.calls = append(p.calls, recordedCall{Method: msg.Method, Params: msg.Params})
		handler := p.handlers[msg.Method]
		blocked := p.blocked[msg.Method]
		p.mu.Unlock()
		if len(msg.ID) == 0 || blocked {
			continue
		}
		var result any
		var rerr *ResponseError
		if handler != nil {
			result, rerr = handler(strings.Trim(string(msg.ID), `"`), msg.Params)
		}
		if rerr != nil {
			_ = p.write(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "error": rerr})
			continue
		}
		if result == nil {
			result = json.RawMessage("null")
		}
		_ = p.write(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": result})
	}
}

func readFramedMessage(r *bufio.Reader) (Message, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return Message{}, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if len(line) > 15 && strings.EqualFold(line[:15], "content-length:") {
			var n int
			if _, err := fmt.Sscanf(strings.TrimSpace(line[15:]), "%d", &n); err == nil {
				length = n
			}
		}
	}
	if length < 0 {
		return Message{}, errors.New("missing Content-Length")
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return Message{}, err
	}
	var msg Message
	if err := json.Unmarshal(buf, &msg); err != nil {
		return Message{}, err
	}
	return msg, nil
}

func (p *fakePeer) callCount(method string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, c := range p.calls {
		if c.Method == method {
			n++
		}
	}
	return n
}

func (p *fakePeer) lastCall(t *testing.T, method string) recordedCall {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := len(p.calls) - 1; i >= 0; i-- {
		if p.calls[i].Method == method {
			return p.calls[i]
		}
	}
	t.Fatalf("fake server never received %s", method)
	return recordedCall{}
}

func (p *fakePeer) waitCalls(t *testing.T, method string, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for p.callCount(method) < want {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d call(s) to %s (got %d)", want, method, p.callCount(method))
		}
		time.Sleep(3 * time.Millisecond)
	}
}

func (p *fakePeer) waitCall(t *testing.T, method string) recordedCall {
	t.Helper()
	p.waitCalls(t, method, 1)
	return p.lastCall(t, method)
}

func (p *fakePeer) waitResponse(t *testing.T, id int) Message {
	t.Helper()
	key := fmt.Sprint(id)
	deadline := time.Now().Add(3 * time.Second)
	for {
		p.mu.Lock()
		m, ok := p.responses[key]
		p.mu.Unlock()
		if ok {
			return m
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for response id %d", id)
		}
		time.Sleep(3 * time.Millisecond)
	}
}

func newTestClient(t *testing.T, hooks Hooks) (*Client, *fakePeer) {
	t.Helper()
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	root := t.TempDir()
	peer := &fakePeer{
		t:         t,
		root:      root,
		r:         bufio.NewReader(c2sR),
		w:         s2cW,
		handlers:  map[string]func(string, json.RawMessage) (any, *ResponseError){},
		blocked:   map[string]bool{},
		responses: map[string]Message{},
	}
	conn := NewConn(s2cR, c2sW)
	c := newConnClient(conn, root, hooks)
	c.applyInitializeResult(json.RawMessage(`{"capabilities":{"hoverProvider":true},"serverInfo":{"name":"fake","version":"1.2"}}`))
	peer.start()
	conn.Start()
	t.Cleanup(func() {
		conn.Close()
		_ = s2cW.Close()
		_ = c2sW.Close()
		select {
		case <-peer.closed:
		case <-time.After(2 * time.Second):
		}
	})
	return c, peer
}

func decodeParams(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("bad params %s: %v", raw, err)
	}
	return m
}

func paramsAt(m map[string]any, path ...string) any {
	var cur any = m
	for _, key := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = obj[key]
	}
	return cur
}

func paramsString(m map[string]any, path ...string) string {
	s, _ := paramsAt(m, path...).(string)
	return s
}

func paramsNumber(m map[string]any, path ...string) float64 {
	n, _ := paramsAt(m, path...).(float64)
	return n
}

func TestClientCapabilitiesAndServerCapabilities(t *testing.T) {
	caps := clientCapabilities()
	td, ok := caps["textDocument"].(map[string]any)
	if !ok {
		t.Fatalf("client capabilities missing textDocument: %+v", caps)
	}
	for _, key := range []string{"synchronization", "completion", "hover", "signatureHelp", "definition", "implementation", "typeDefinition", "references", "rename", "formatting", "rangeFormatting", "codeAction", "inlayHint", "diagnostic", "publishDiagnostics"} {
		if td[key] == nil {
			t.Errorf("client capabilities missing textDocument.%s", key)
		}
	}
	if got := strSlice(paramsAt(td, "hover", "contentFormat")); len(got) < 2 || got[0] != "markdown" {
		t.Errorf("hover contentFormat = %v", got)
	}
	if got := paramsAt(td, "completion", "completionItem", "snippetSupport"); got != false {
		t.Errorf("snippetSupport = %v, want false before snippet expansion lands", got)
	}
	if got := paramsAt(td, "signatureHelp", "signatureInformation", "parameterInformation", "labelOffsetSupport"); got != true {
		t.Errorf("parameter labelOffsetSupport = %v", got)
	}
	ws := caps["workspace"].(map[string]any)
	if ws["applyEdit"] != true || ws["configuration"] != true || ws["workspaceFolders"] != true {
		t.Errorf("workspace capabilities = %+v", ws)
	}
	if paramsAt(ws, "inlayHint", "refreshSupport") != true || paramsAt(ws, "diagnostic", "refreshSupport") != true {
		t.Errorf("refresh support missing: %+v", ws)
	}

	params := initializeParams("/tmp/proj", map[string]any{"setting": 1})
	if paramsString(params, "rootUri") == "" || params["processId"] == nil {
		t.Errorf("initialize params = %+v", params)
	}
	if folders, ok := params["workspaceFolders"].([]map[string]any); !ok || len(folders) != 1 {
		t.Errorf("workspaceFolders = %+v", params["workspaceFolders"])
	}
	if init, ok := params["initializationOptions"].(map[string]any); !ok || init["setting"] != 1 {
		t.Errorf("initializationOptions = %+v", params["initializationOptions"])
	}

	var sc ServerCapabilities
	raw := `{
		"textDocumentSync": {"openClose": true, "change": 1},
		"completionProvider": {"triggerCharacters": [".", ":"]},
		"hoverProvider": true,
		"signatureHelpProvider": {"triggerCharacters": ["(", ","]},
		"definitionProvider": true,
		"implementationProvider": true,
		"typeDefinitionProvider": true,
		"referencesProvider": true,
		"documentSymbolProvider": true,
		"renameProvider": {"prepareProvider": true},
		"documentFormattingProvider": true,
		"documentRangeFormattingProvider": true,
		"codeActionProvider": {"codeActionKinds": ["quickfix", "source.fixAll"]},
		"inlayHintProvider": {"resolveProvider": true},
		"diagnosticProvider": {"interFileDependencies": true, "workspaceDiagnostics": true}
	}`
	if err := json.Unmarshal([]byte(raw), &sc); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"completion", "hover", "signatureHelp", "definition", "implementation", "typeDefinition", "references", "documentSymbol", "rename", "formatting", "rangeFormatting", "codeAction", "inlayHint", "diagnostics"} {
		if !sc.Supports(name) {
			t.Errorf("Supports(%q) = false", name)
		}
	}
	if sc.Supports("semanticTokens") {
		t.Errorf("Supports(unknown) = true")
	}
	if got := sc.TextDocumentSyncKind(); got != 1 {
		t.Errorf("sync kind = %d, want 1", got)
	}
	if got := sc.CompletionTriggerCharacters(); len(got) != 2 || got[0] != "." || got[1] != ":" {
		t.Errorf("completion triggers = %v", got)
	}
	if got := sc.SignatureTriggerCharacters(); len(got) != 2 || got[0] != "(" || got[1] != "," {
		t.Errorf("signature triggers = %v", got)
	}
	if !sc.InlayHintResolve() || !sc.DiagnosticWorkspace() {
		t.Errorf("inlay resolve=%v diag workspace=%v", sc.InlayHintResolve(), sc.DiagnosticWorkspace())
	}
	if got := sc.CodeActionKinds(); len(got) != 2 || got[1] != "source.fixAll" {
		t.Errorf("code action kinds = %v", got)
	}

	var empty ServerCapabilities
	if empty.Supports("hover") || empty.TextDocumentSyncKind() != 0 || empty.InlayHintResolve() {
		t.Errorf("zero capabilities report support")
	}
	var sc2 ServerCapabilities
	_ = json.Unmarshal([]byte(`{"textDocumentSync": 1, "hoverProvider": false}`), &sc2)
	if sc2.TextDocumentSyncKind() != 1 || sc2.Supports("hover") {
		t.Errorf("sync numeric = %d hover = %v", sc2.TextDocumentSyncKind(), sc2.Supports("hover"))
	}
	var sc3 ServerCapabilities
	_ = json.Unmarshal([]byte(`{"textDocumentSync": {"change": 2}}`), &sc3)
	if sc3.TextDocumentSyncKind() != 2 {
		t.Errorf("sync incremental = %d", sc3.TextDocumentSyncKind())
	}
}

func strSlice(v any) []string {
	switch s := v.(type) {
	case []string:
		return s
	case []any:
		out := make([]string, 0, len(s))
		for _, item := range s {
			if str, ok := item.(string); ok {
				out = append(out, str)
			}
		}
		return out
	}
	return nil
}

func TestConnClientCompletionAndResolve(t *testing.T) {
	c, peer := newTestClient(t, Hooks{})
	caps := c.Capabilities()
	if !caps.Supports("hover") || c.ServerInfo().Name != "fake" || c.ServerInfo().Version != "1.2" {
		t.Fatalf("initialize result not stored: %+v %+v", caps, c.ServerInfo())
	}

	importEdit := map[string]any{
		"range": map[string]any{
			"start": map[string]any{"line": 0, "character": 0},
			"end":   map[string]any{"line": 0, "character": 0},
		},
		"newText": "import \"fmt\"\n",
	}
	peer.handle("textDocument/completion", func(id string, params json.RawMessage) (any, *ResponseError) {
		return map[string]any{
			"isIncomplete": true,
			"items": []any{
				map[string]any{
					"label":               "Println",
					"kind":                3,
					"detail":              "func(a ...any) (n int, err error)",
					"documentation":       map[string]any{"kind": "markdown", "value": "**Println** prints"},
					"insertText":          "Println",
					"insertTextFormat":    2,
					"sortText":            "0001",
					"additionalTextEdits": []any{importEdit},
					"data":                map[string]any{"sym": "fmt.Println"},
				},
				map[string]any{
					"label": "Print",
					"textEdit": map[string]any{
						"range": map[string]any{
							"start": map[string]any{"line": 1, "character": 2},
							"end":   map[string]any{"line": 1, "character": 5},
						},
						"newText": "Printf",
					},
				},
			},
		}, nil
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	line := "a😀bb"
	items, err := c.CompletionTrigger(ctx, "/proj/main.go", 3, 4, line, ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	it := items[0]
	if it.Label != "Println" || it.Kind != 3 || it.Detail == "" || !strings.Contains(it.Documentation, "**Println**") {
		t.Errorf("item[0] = %+v", it)
	}
	if it.InsertText != "Println" || it.InsertTextFormat != 2 || it.SortText != "0001" {
		t.Errorf("item[0] insert fields = %+v", it)
	}
	if len(it.AdditionalTextEdits) != 1 || it.AdditionalTextEdits[0].NewText != "import \"fmt\"\n" {
		t.Errorf("additionalTextEdits = %+v", it.AdditionalTextEdits)
	}
	if string(it.Data) == "" || !strings.Contains(string(it.Data), "fmt.Println") {
		t.Errorf("data = %s", it.Data)
	}
	it2 := items[1]
	if it2.InsertText != "Printf" || it2.TextEdit == nil || it2.TextEdit.Range.Start.Line != 1 || it2.TextEdit.Range.End.Character != 5 {
		t.Errorf("item[1] = %+v textEdit=%+v", it2, it2.TextEdit)
	}
	call := peer.waitCall(t, "textDocument/completion")
	params := decodeParams(t, call.Params)
	if got := paramsNumber(params, "position", "line"); got != 3 {
		t.Errorf("position.line = %v", got)
	}
	if got := paramsNumber(params, "position", "character"); got != 5 {
		t.Errorf("position.character = %v, want 5 (UTF-16)", got)
	}
	if got := paramsString(params, "context", "triggerCharacter"); got != "." {
		t.Errorf("triggerCharacter = %q", got)
	}
	if got := paramsNumber(params, "context", "triggerKind"); got != 2 {
		t.Errorf("triggerKind = %v", got)
	}
	if got := paramsString(params, "textDocument", "uri"); !strings.HasPrefix(got, "file://") {
		t.Errorf("uri = %q", got)
	}

	// Plain array responses are accepted too, and Completion uses triggerKind 1.
	peer.handle("textDocument/completion", func(id string, params json.RawMessage) (any, *ResponseError) {
		return []any{map[string]any{"label": "Alpha"}}, nil
	})
	items, err = c.Completion(ctx, "/proj/main.go", 0, 0, "")
	if err != nil || len(items) != 1 || items[0].Label != "Alpha" {
		t.Fatalf("array completion = %+v err=%v", items, err)
	}
	params = decodeParams(t, peer.lastCall(t, "textDocument/completion").Params)
	if got := paramsNumber(params, "context", "triggerKind"); got != 1 {
		t.Errorf("Completion triggerKind = %v, want 1", got)
	}
	if _, has := paramsAt(params, "context", "triggerCharacter").(string); has {
		t.Errorf("untagged completion sent triggerCharacter")
	}

	// completionItem/resolve fills documentation and additionalTextEdits.
	peer.handle("completionItem/resolve", func(id string, params json.RawMessage) (any, *ResponseError) {
		p := decodeParams(t, params)
		if p["label"] != "Println" {
			t.Errorf("resolve label = %v", p["label"])
		}
		if paramsString(p, "data", "sym") != "fmt.Println" {
			t.Errorf("resolve data = %s", params)
		}
		return map[string]any{
			"label":         "Println",
			"kind":          3,
			"detail":        "func(a ...any) (n int, err error)",
			"documentation": map[string]any{"kind": "markdown", "value": "Full docs for Println"},
			"additionalTextEdits": []any{map[string]any{
				"range":   importEdit["range"],
				"newText": "import \"fmt\"\n",
			}},
		}, nil
	})
	resolved, err := c.ResolveCompletion(ctx, it)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Label != "Println" || resolved.InsertText != "Println" || resolved.Documentation != "Full docs for Println" {
		t.Errorf("resolved = %+v", resolved)
	}
	if len(resolved.AdditionalTextEdits) != 1 || resolved.AdditionalTextEdits[0].NewText != "import \"fmt\"\n" {
		t.Errorf("resolved additionalTextEdits = %+v", resolved.AdditionalTextEdits)
	}
	if string(resolved.Data) == "" {
		t.Errorf("resolved lost data")
	}
	// A null resolve result keeps the original item.
	peer.handle("completionItem/resolve", func(id string, params json.RawMessage) (any, *ResponseError) {
		return nil, nil
	})
	unchanged, err := c.ResolveCompletion(ctx, it)
	if err != nil || unchanged.Label != "Println" || unchanged.Documentation != it.Documentation {
		t.Errorf("null resolve = %+v err=%v", unchanged, err)
	}
}

func TestConnClientSignatureHelpHoverNavigationReferences(t *testing.T) {
	c, peer := newTestClient(t, Hooks{})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	mainPath := filepath.Join(peer.root, "main.go")
	otherPath := filepath.Join(peer.root, "other.go")

	// Hover keeps working with markup contents arrays.
	peer.handle("textDocument/hover", func(id string, params json.RawMessage) (any, *ResponseError) {
		return map[string]any{"contents": []any{
			map[string]any{"language": "go", "value": "func Println(a ...any)"},
			"prints to stdout",
		}}, nil
	})
	text, err := c.Hover(ctx, mainPath, 2, 1, "x")
	if err != nil || !strings.Contains(text, "func Println") || !strings.Contains(text, "prints to stdout") {
		t.Fatalf("hover = %q err=%v", text, err)
	}

	// Signature help: literal and offset parameter labels, docs and active indexes.
	peer.handle("textDocument/signatureHelp", func(id string, params json.RawMessage) (any, *ResponseError) {
		sigLabel := "fn add(a int, b int) -> int"
		return map[string]any{
			"signatures": []any{
				map[string]any{
					"label":         sigLabel,
					"documentation": "Adds two ints.",
					"parameters": []any{
						map[string]any{"label": "a int", "documentation": map[string]any{"kind": "markdown", "value": "left"}},
						map[string]any{"label": []any{14, 19}},
					},
				},
				map[string]any{
					"label":         "fn add(a float, b float) -> float",
					"documentation": "Adds two floats.",
					"parameters": []any{
						map[string]any{"label": "a float"},
						map[string]any{"label": "b float"},
					},
				},
			},
			"activeSignature": 1,
			"activeParameter": 1,
		}, nil
	})
	sh, err := c.SignatureHelp(ctx, mainPath, 5, 4, "x := add(", "(")
	if err != nil || sh == nil {
		t.Fatalf("signatureHelp = %+v err=%v", sh, err)
	}
	if len(sh.Signatures) != 2 || sh.ActiveSignature != 1 || sh.ActiveParameter != 1 {
		t.Errorf("signatureHelp header = %+v", sh)
	}
	sig0 := sh.Signatures[0]
	if sig0.Label != "fn add(a int, b int) -> int" || sig0.Documentation != "Adds two ints." {
		t.Errorf("signature[0] = %+v", sig0)
	}
	if len(sig0.Parameters) != 2 || sig0.Parameters[0].Label != "a int" || sig0.Parameters[0].Documentation != "left" {
		t.Errorf("signature[0] params = %+v", sig0.Parameters)
	}
	if sig0.Parameters[1].Label != "b int" {
		t.Errorf("offset parameter label = %q, want %q", sig0.Parameters[1].Label, "b int")
	}
	params := decodeParams(t, peer.lastCall(t, "textDocument/signatureHelp").Params)
	if paramsNumber(params, "context", "triggerKind") != 2 || paramsString(params, "context", "triggerCharacter") != "(" {
		t.Errorf("signatureHelp context = %+v", params["context"])
	}
	if paramsNumber(params, "position", "character") != 4 {
		t.Errorf("signatureHelp position = %+v", params["position"])
	}
	// A null signature help response returns nil.
	peer.handle("textDocument/signatureHelp", func(id string, params json.RawMessage) (any, *ResponseError) {
		return nil, nil
	})
	if sh, err := c.SignatureHelp(ctx, mainPath, 0, 0, "", ""); err != nil || sh != nil {
		t.Errorf("null signatureHelp = %+v err=%v", sh, err)
	}

	// Definition returns multiple locations with full ranges.
	peer.handle("textDocument/definition", func(id string, params json.RawMessage) (any, *ResponseError) {
		return []any{
			map[string]any{"uri": PathToURI(mainPath), "range": map[string]any{
				"start": map[string]any{"line": 10, "character": 6},
				"end":   map[string]any{"line": 10, "character": 11},
			}},
			map[string]any{"uri": PathToURI(otherPath), "range": map[string]any{
				"start": map[string]any{"line": 4, "character": 0},
				"end":   map[string]any{"line": 4, "character": 3},
			}},
		}, nil
	})
	locs, err := c.DefinitionLocations(ctx, mainPath, 1, 2, "ab")
	if err != nil || len(locs) != 2 {
		t.Fatalf("definition locations = %+v err=%v", locs, err)
	}
	if filepath.Clean(locs[0].Path) != filepath.Clean(mainPath) || locs[0].Line != 10 || locs[0].Col != 6 || locs[0].EndLine != 10 || locs[0].EndCol != 11 {
		t.Errorf("loc[0] = %+v", locs[0])
	}
	if filepath.Clean(locs[1].Path) != filepath.Clean(otherPath) || locs[1].Line != 4 {
		t.Errorf("loc[1] = %+v", locs[1])
	}
	if p, line, ok := c.Definition(ctx, mainPath, 1, 2, "ab"); !ok || filepath.Clean(p) != filepath.Clean(mainPath) || line != 10 {
		t.Errorf("Definition = %q:%d ok=%v", p, line, ok)
	}

	// Implementation returns a single Location object.
	peer.handle("textDocument/implementation", func(id string, params json.RawMessage) (any, *ResponseError) {
		return map[string]any{"uri": PathToURI(otherPath), "range": map[string]any{
			"start": map[string]any{"line": 7, "character": 1},
			"end":   map[string]any{"line": 7, "character": 9},
		}}, nil
	})
	impls, err := c.Implementation(ctx, mainPath, 0, 0, "")
	if err != nil || len(impls) != 1 || impls[0].Line != 7 || impls[0].EndCol != 9 {
		t.Errorf("implementations = %+v err=%v", impls, err)
	}

	// TypeDefinition returns a LocationLink; targetSelectionRange wins.
	peer.handle("textDocument/typeDefinition", func(id string, params json.RawMessage) (any, *ResponseError) {
		return map[string]any{
			"targetUri": PathToURI(otherPath),
			"targetRange": map[string]any{
				"start": map[string]any{"line": 20, "character": 0},
				"end":   map[string]any{"line": 30, "character": 0},
			},
			"targetSelectionRange": map[string]any{
				"start": map[string]any{"line": 22, "character": 5},
				"end":   map[string]any{"line": 22, "character": 9},
			},
			"originSelectionRange": map[string]any{
				"start": map[string]any{"line": 1, "character": 0},
				"end":   map[string]any{"line": 1, "character": 4},
			},
		}, nil
	})
	types, err := c.TypeDefinition(ctx, mainPath, 1, 0, "")
	if err != nil || len(types) != 1 || types[0].Line != 22 || types[0].Col != 5 || filepath.Clean(types[0].Path) != filepath.Clean(otherPath) {
		t.Errorf("type definitions = %+v err=%v", types, err)
	}

	// Definition null response means not found.
	peer.handle("textDocument/definition", func(id string, params json.RawMessage) (any, *ResponseError) {
		return nil, nil
	})
	if _, _, ok := c.Definition(ctx, mainPath, 0, 0, ""); ok {
		t.Errorf("null definition reported ok")
	}

	// References sends includeDeclaration and decodes all locations.
	peer.handle("textDocument/references", func(id string, params json.RawMessage) (any, *ResponseError) {
		return []any{
			map[string]any{"uri": PathToURI(mainPath), "range": map[string]any{
				"start": map[string]any{"line": 1, "character": 2},
				"end":   map[string]any{"line": 1, "character": 5},
			}},
		}, nil
	})
	refs, err := c.References(ctx, mainPath, 1, 2, "ab")
	if err != nil || len(refs) != 1 || refs[0].Line != 1 || refs[0].EndCol != 5 {
		t.Fatalf("references = %+v err=%v", refs, err)
	}
	params = decodeParams(t, peer.lastCall(t, "textDocument/references").Params)
	if paramsAt(params, "context", "includeDeclaration") != true {
		t.Errorf("references context = %+v", params["context"])
	}
}

func TestConnClientRenameAndFormatting(t *testing.T) {
	c, peer := newTestClient(t, Hooks{})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	mainPath := filepath.Join(peer.root, "main.go")
	otherPath := filepath.Join(peer.root, "other.go")
	createdPath := filepath.Join(peer.root, "new.go")
	rangeJSON := map[string]any{
		"start": map[string]any{"line": 1, "character": 4},
		"end":   map[string]any{"line": 1, "character": 7},
	}
	peer.handle("textDocument/rename", func(id string, params json.RawMessage) (any, *ResponseError) {
		p := decodeParams(t, params)
		if p["newName"] != "renamed" {
			t.Errorf("newName = %v", p["newName"])
		}
		return map[string]any{
			"changes": map[string]any{
				PathToURI(mainPath): []any{map[string]any{"range": rangeJSON, "newText": "renamed"}},
			},
			"documentChanges": []any{
				map[string]any{
					"textDocument": map[string]any{"uri": PathToURI(otherPath), "version": 3},
					"edits":        []any{map[string]any{"range": rangeJSON, "newText": "renamed"}},
				},
				map[string]any{"kind": "create", "uri": PathToURI(createdPath)},
			},
		}, nil
	})
	edit, err := c.Rename(ctx, mainPath, 1, 4, "abcd", "renamed")
	if err != nil || edit == nil {
		t.Fatalf("rename edit = %+v err=%v", edit, err)
	}
	if len(edit.Changes) != 1 || len(edit.Changes[filepath.Clean(mainPath)]) != 1 {
		t.Fatalf("rename changes not keyed by path: %+v", edit.Changes)
	}
	if edit.Changes[filepath.Clean(mainPath)][0].NewText != "renamed" || edit.Changes[filepath.Clean(mainPath)][0].Range.Start.Character != 4 {
		t.Errorf("rename edit details = %+v", edit.Changes[filepath.Clean(mainPath)][0])
	}
	if len(edit.DocumentChanges) != 2 {
		t.Fatalf("documentChanges = %+v", edit.DocumentChanges)
	}
	if filepath.Clean(edit.DocumentChanges[0].Path) != filepath.Clean(otherPath) || len(edit.DocumentChanges[0].Edits) != 1 || edit.DocumentChanges[0].Kind != "" {
		t.Errorf("text document change = %+v", edit.DocumentChanges[0])
	}
	if edit.DocumentChanges[1].Kind != "create" || filepath.Clean(edit.DocumentChanges[1].Path) != filepath.Clean(createdPath) {
		t.Errorf("resource change = %+v", edit.DocumentChanges[1])
	}
	if edit.Empty() {
		t.Errorf("non-empty edit reported Empty")
	}
	paths := edit.Paths()
	sort.Strings(paths)
	if len(paths) != 3 {
		t.Errorf("Paths = %v", paths)
	}
	// Null rename result.
	peer.handle("textDocument/rename", func(id string, params json.RawMessage) (any, *ResponseError) {
		return nil, nil
	})
	if we, err := c.Rename(ctx, mainPath, 0, 0, "", "x"); err != nil || we != nil {
		t.Errorf("null rename = %+v err=%v", we, err)
	}
	if !(*WorkspaceEdit)(nil).Empty() {
		t.Errorf("nil edit should be empty")
	}

	// Formatting passes options and decodes edits.
	peer.handle("textDocument/formatting", func(id string, params json.RawMessage) (any, *ResponseError) {
		return []any{map[string]any{"range": map[string]any{
			"start": map[string]any{"line": 0, "character": 0},
			"end":   map[string]any{"line": 9, "character": 0},
		}, "newText": "formatted\n"}}, nil
	})
	edits, err := c.Formatting(ctx, mainPath, FormattingOptions{TabSize: 2, InsertSpaces: false})
	if err != nil || len(edits) != 1 || edits[0].NewText != "formatted\n" || edits[0].Range.End.Line != 9 {
		t.Fatalf("formatting edits = %+v err=%v", edits, err)
	}
	p := decodeParams(t, peer.lastCall(t, "textDocument/formatting").Params)
	if paramsNumber(p, "options", "tabSize") != 2 || paramsAt(p, "options", "insertSpaces") != false {
		t.Errorf("formatting options = %+v", p["options"])
	}
	if paramsString(p, "textDocument", "uri") != PathToURI(mainPath) {
		t.Errorf("formatting uri = %v", paramsAt(p, "textDocument", "uri"))
	}
	// Default tab size when unset is 4.
	edits, err = c.Formatting(ctx, mainPath, FormattingOptions{})
	if err != nil {
		t.Fatal(err)
	}
	p = decodeParams(t, peer.lastCall(t, "textDocument/formatting").Params)
	if paramsNumber(p, "options", "tabSize") != 4 || paramsAt(p, "options", "insertSpaces") != false {
		t.Errorf("default options = %+v", p["options"])
	}
	// Null formatting result is nil edits.
	peer.handle("textDocument/formatting", func(id string, params json.RawMessage) (any, *ResponseError) {
		return nil, nil
	})
	if edits, err := c.Formatting(ctx, mainPath, FormattingOptions{TabSize: 4, InsertSpaces: true}); err != nil || edits != nil {
		t.Errorf("null formatting = %+v err=%v", edits, err)
	}

	// Range formatting passes the range.
	peer.handle("textDocument/rangeFormatting", func(id string, params json.RawMessage) (any, *ResponseError) {
		p := decodeParams(t, params)
		if paramsNumber(p, "range", "start", "line") != 2 || paramsNumber(p, "range", "end", "character") != 5 {
			t.Errorf("rangeFormatting range = %+v", p["range"])
		}
		return []any{map[string]any{"range": rangeJSON, "newText": "x"}}, nil
	})
	rng := Range{Start: Position{Line: 2, Character: 0}, End: Position{Line: 2, Character: 5}}
	edits, err = c.RangeFormatting(ctx, mainPath, rng, FormattingOptions{TabSize: 8, InsertSpaces: true})
	if err != nil || len(edits) != 1 || edits[0].NewText != "x" {
		t.Fatalf("rangeFormatting = %+v err=%v", edits, err)
	}
}

func TestConnClientCodeActionAndInlayHints(t *testing.T) {
	c, peer := newTestClient(t, Hooks{})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	mainPath := filepath.Join(peer.root, "main.go")
	editedPath := filepath.Join(peer.root, "edited.go")

	peer.handle("textDocument/codeAction", func(id string, params json.RawMessage) (any, *ResponseError) {
		p := decodeParams(t, params)
		diags, _ := paramsAt(p, "context", "diagnostics").([]any)
		if len(diags) != 1 {
			t.Errorf("codeAction diagnostics = %v", paramsAt(p, "context", "diagnostics"))
		} else {
			d := diags[0].(map[string]any)
			if d["message"] != "bad thing" || paramsNumber(d, "range", "start", "line") != 1 || paramsNumber(d, "range", "start", "character") != 2 || paramsNumber(d, "range", "end", "character") != 5 {
				t.Errorf("sent diagnostic = %+v", d)
			}
			if paramsString(d, "source") != "fake" || paramsNumber(d, "severity") != 1 {
				t.Errorf("sent diagnostic metadata = %+v", d)
			}
		}
		if only, _ := paramsAt(p, "context", "only").([]any); len(only) != 1 || only[0] != "quickfix" {
			t.Errorf("only = %v", paramsAt(p, "context", "only"))
		}
		if paramsNumber(p, "context", "triggerKind") != 1 {
			t.Errorf("triggerKind = %v", paramsAt(p, "context", "triggerKind"))
		}
		if paramsNumber(p, "range", "start", "line") != 1 || paramsNumber(p, "range", "end", "character") != 5 {
			t.Errorf("range = %+v", p["range"])
		}
		return []any{
			map[string]any{"title": "Run test", "command": "oen.runTest", "arguments": []any{"pkg"}},
			map[string]any{
				"title":       "Fix it",
				"kind":        "quickfix",
				"isPreferred": true,
				"edit": map[string]any{"changes": map[string]any{
					PathToURI(editedPath): []any{map[string]any{"range": map[string]any{
						"start": map[string]any{"line": 0, "character": 0},
						"end":   map[string]any{"line": 0, "character": 1},
					}, "newText": "fixed"}},
				}},
				"command": map[string]any{"title": "Apply fix", "command": "oen.apply"},
				"data":    map[string]any{"id": 5},
			},
			map[string]any{"title": "Refactor later", "kind": "refactor"},
		}, nil
	})
	diags := []Diagnostic{{Line: 1, Col: 2, EndLine: 1, EndCol: 5, Severity: 1, Message: "bad thing", Source: "fake"}}
	rng := Range{Start: Position{Line: 1, Character: 0}, End: Position{Line: 1, Character: 5}}
	actions, err := c.CodeAction(ctx, mainPath, rng, diags, []string{"quickfix"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 3 {
		t.Fatalf("actions = %+v", actions)
	}
	if actions[0].Title != "Run test" || actions[0].Command == nil || actions[0].Command.Command != "oen.runTest" || len(actions[0].Command.Arguments) != 1 {
		t.Errorf("command literal action = %+v cmd=%+v", actions[0], actions[0].Command)
	}
	a1 := actions[1]
	if a1.Title != "Fix it" || a1.Kind != "quickfix" || !a1.IsPreferred || a1.Edit == nil || a1.Command == nil {
		t.Errorf("code action = %+v", a1)
	}
	if a1.Edit != nil && (len(a1.Edit.Changes) != 1 || len(a1.Edit.Changes[filepath.Clean(editedPath)]) != 1 || a1.Edit.Changes[filepath.Clean(editedPath)][0].NewText != "fixed") {
		t.Errorf("code action edit = %+v", a1.Edit)
	}
	if a1.Command != nil && a1.Command.Command != "oen.apply" {
		t.Errorf("code action command = %+v", a1.Command)
	}
	if actions[2].Title != "Refactor later" || actions[2].Kind != "refactor" || actions[2].Edit != nil || actions[2].Command != nil {
		t.Errorf("plain action = %+v", actions[2])
	}
	// Empty results and missing only/triggerKind.
	peer.handle("textDocument/codeAction", func(id string, params json.RawMessage) (any, *ResponseError) {
		p := decodeParams(t, params)
		if _, has := paramsAt(p, "context", "only").([]any); has {
			t.Errorf("empty only should be omitted")
		}
		if _, has := p["context"].(map[string]any)["triggerKind"]; has {
			t.Errorf("zero triggerKind should be omitted")
		}
		return nil, nil
	})
	if actions, err := c.CodeAction(ctx, mainPath, rng, nil, nil, 0); err != nil || actions != nil {
		t.Errorf("null codeAction = %+v err=%v", actions, err)
	}

	// Inlay hints: string label and label parts.
	peer.handle("textDocument/inlayHint", func(id string, params json.RawMessage) (any, *ResponseError) {
		p := decodeParams(t, params)
		if paramsNumber(p, "range", "start", "line") != 0 || paramsNumber(p, "range", "end", "line") != 20 {
			t.Errorf("inlay range = %+v", p["range"])
		}
		return []any{
			map[string]any{
				"position":     map[string]any{"line": 1, "character": 4},
				"label":        ": int",
				"kind":         1,
				"paddingLeft":  true,
				"paddingRight": false,
				"data":         map[string]any{"hint": 7},
			},
			map[string]any{
				"position": map[string]any{"line": 2, "character": 0},
				"label": []any{
					map[string]any{"value": "x", "tooltip": map[string]any{"kind": "markdown", "value": "param **x**"}},
					map[string]any{"value": ", "},
					map[string]any{"value": "y"},
				},
				"kind":    2,
				"tooltip": "types of x, y",
			},
		}, nil
	})
	hints, err := c.InlayHints(ctx, mainPath, Range{Start: Position{Line: 0}, End: Position{Line: 20}})
	if err != nil || len(hints) != 2 {
		t.Fatalf("inlay hints = %+v err=%v", hints, err)
	}
	h0 := hints[0]
	if h0.Label != ": int" || h0.Kind != 1 || !h0.PaddingLeft || h0.PaddingRight || h0.Position.Line != 1 || h0.Position.Character != 4 {
		t.Errorf("hint[0] = %+v", h0)
	}
	if string(h0.Data) == "" || !strings.Contains(string(h0.Data), "hint") {
		t.Errorf("hint[0] data = %s", h0.Data)
	}
	h1 := hints[1]
	if h1.Label != "x, y" || h1.Kind != 2 || h1.Tooltip != "types of x, y" {
		t.Errorf("hint[1] = %+v", h1)
	}
	// Parts tooltips are used when the hint has no tooltip.
	peer.handle("textDocument/inlayHint", func(id string, params json.RawMessage) (any, *ResponseError) {
		return []any{map[string]any{
			"position": map[string]any{"line": 3, "character": 1},
			"label": []any{
				map[string]any{"value": "p", "tooltip": "first part"},
				map[string]any{"value": "q", "tooltip": map[string]any{"kind": "markdown", "value": "second part"}},
			},
		}}, nil
	})
	partHints, err := c.InlayHints(ctx, mainPath, Range{})
	if err != nil || len(partHints) != 1 || partHints[0].Label != "pq" || !strings.Contains(partHints[0].Tooltip, "first part") || !strings.Contains(partHints[0].Tooltip, "second part") {
		t.Errorf("part tooltips hint = %+v err=%v", partHints, err)
	}

	// inlayHint/resolve fills the tooltip and edits.
	peer.handle("inlayHint/resolve", func(id string, params json.RawMessage) (any, *ResponseError) {
		p := decodeParams(t, params)
		if p["label"] != ": int" || paramsNumber(p, "position", "line") != 1 {
			t.Errorf("resolve params = %s", params)
		}
		if n := paramsNumber(p, "data", "hint"); n != 7 {
			t.Errorf("resolve data.hint = %v", paramsAt(p, "data", "hint"))
		}
		return map[string]any{
			"position": map[string]any{"line": 1, "character": 4},
			"label":    ": int",
			"kind":     1,
			"tooltip":  map[string]any{"kind": "markdown", "value": "resolved **tip**"},
			"textEdits": []any{map[string]any{
				"range": map[string]any{
					"start": map[string]any{"line": 1, "character": 4},
					"end":   map[string]any{"line": 1, "character": 4},
				},
				"newText": "int",
			}},
		}, nil
	})
	resolved, err := c.ResolveInlayHint(ctx, h0)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Tooltip != "resolved **tip**" || len(resolved.TextEdits) != 1 || resolved.TextEdits[0].NewText != "int" {
		t.Errorf("resolved hint = %+v", resolved)
	}
	if resolved.Label != ": int" || !resolved.PaddingLeft || resolved.Position.Line != 1 {
		t.Errorf("resolve lost fields: %+v", resolved)
	}
	// Null resolve keeps the hint.
	peer.handle("inlayHint/resolve", func(id string, params json.RawMessage) (any, *ResponseError) {
		return nil, nil
	})
	if same, err := c.ResolveInlayHint(ctx, h0); err != nil || same.Label != h0.Label || same.Tooltip != h0.Tooltip {
		t.Errorf("null resolve = %+v err=%v", same, err)
	}
}

func TestConnClientPullDiagnostics(t *testing.T) {
	c, peer := newTestClient(t, Hooks{})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	mainPath := filepath.Join(peer.root, "main.go")
	otherPath := filepath.Join(peer.root, "other.go")

	fullReport := map[string]any{
		"kind":     "full",
		"resultId": "r1",
		"items": []any{
			map[string]any{
				"range": map[string]any{
					"start": map[string]any{"line": 3, "character": 2},
					"end":   map[string]any{"line": 3, "character": 7},
				},
				"severity": 2,
				"source":   "fake",
				"message":  "unused variable",
			},
			map[string]any{
				"range": map[string]any{
					"start": map[string]any{"line": 4, "character": 0},
					"end":   map[string]any{"line": 4, "character": 1},
				},
				"message": "default severity is error",
			},
		},
	}
	peer.handle("textDocument/diagnostic", func(id string, params json.RawMessage) (any, *ResponseError) {
		p := decodeParams(t, params)
		if prev, ok := p["previousResultId"]; ok && prev != "r1" {
			t.Errorf("previousResultId = %v", prev)
		}
		if paramsString(p, "textDocument", "uri") != PathToURI(mainPath) {
			t.Errorf("diagnostic uri = %v", paramsAt(p, "textDocument", "uri"))
		}
		if _, has := p["previousResultId"]; has {
			return map[string]any{"kind": "unchanged", "resultId": "r1"}, nil
		}
		return fullReport, nil
	})
	report, err := c.DocumentDiagnostic(ctx, mainPath, "")
	if err != nil || report == nil {
		t.Fatalf("documentDiagnostic = %+v err=%v", report, err)
	}
	if report.Kind != "full" || report.ResultID != "r1" || len(report.Items) != 2 {
		t.Fatalf("full report = %+v", report)
	}
	if d := report.Items[0]; d.Line != 3 || d.Col != 2 || d.EndLine != 3 || d.EndCol != 7 || d.Severity != 2 || d.Message != "unused variable" || d.Source != "fake" {
		t.Errorf("item[0] = %+v", d)
	}
	if d := report.Items[1]; d.Severity != 1 || d.Message != "default severity is error" {
		t.Errorf("item[1] = %+v", d)
	}
	if _, has := decodeParams(t, peer.lastCall(t, "textDocument/diagnostic").Params)["previousResultId"]; has {
		t.Errorf("first request sent previousResultId")
	}
	unchanged, err := c.DocumentDiagnostic(ctx, mainPath, "r1")
	if err != nil || unchanged == nil || unchanged.Kind != "unchanged" || unchanged.ResultID != "r1" || unchanged.Items != nil {
		t.Fatalf("unchanged report = %+v err=%v", unchanged, err)
	}
	params := decodeParams(t, peer.lastCall(t, "textDocument/diagnostic").Params)
	if paramsString(params, "previousResultId") != "r1" {
		t.Errorf("previousResultId not sent: %s", params)
	}
	// Null report.
	peer.handle("textDocument/diagnostic", func(id string, params json.RawMessage) (any, *ResponseError) {
		return nil, nil
	})
	if report, err := c.DocumentDiagnostic(ctx, mainPath, ""); err != nil || report != nil {
		t.Errorf("null diagnostic = %+v err=%v", report, err)
	}

	// Workspace diagnostics.
	peer.handle("workspace/diagnostic", func(id string, params json.RawMessage) (any, *ResponseError) {
		p := decodeParams(t, params)
		prev, _ := p["previousResultIds"].([]any)
		if len(prev) != 1 {
			t.Errorf("previousResultIds = %v", p["previousResultIds"])
		} else {
			entry := prev[0].(map[string]any)
			if URIToPath(entry["uri"].(string)) != mainPath || entry["value"] != "r1" {
				t.Errorf("previous entry = %+v", entry)
			}
		}
		return map[string]any{"items": []any{
			map[string]any{
				"uri":      PathToURI(mainPath),
				"kind":     "full",
				"resultId": "w1",
				"items": []any{map[string]any{
					"range": map[string]any{
						"start": map[string]any{"line": 1, "character": 0},
						"end":   map[string]any{"line": 1, "character": 2},
					},
					"severity": 1,
					"message":  "workspace error",
				}},
			},
			map[string]any{"uri": PathToURI(otherPath), "kind": "unchanged", "resultId": "w2"},
		}}, nil
	})
	ws, err := c.WorkspaceDiagnostic(ctx, map[string]string{mainPath: "r1"})
	if err != nil || ws == nil || len(ws.Items) != 2 {
		t.Fatalf("workspaceDiagnostic = %+v err=%v", ws, err)
	}
	if ws.Items[0].Path != mainPath || ws.Items[0].Kind != "full" || ws.Items[0].ResultID != "w1" || len(ws.Items[0].Items) != 1 || ws.Items[0].Items[0].Message != "workspace error" {
		t.Errorf("workspace item[0] = %+v", ws.Items[0])
	}
	if ws.Items[1].Path != otherPath || ws.Items[1].Kind != "unchanged" || ws.Items[1].Items != nil {
		t.Errorf("workspace item[1] = %+v", ws.Items[1])
	}
}

func TestConnClientServerInitiatedTraffic(t *testing.T) {
	mainPath := ""
	var mu sync.Mutex
	var logs []string
	var refreshes []string
	var messages []string
	var diagCh = make(chan []Diagnostic, 1)
	var diagPath string
	var configItems []ConfigurationItem
	var applied *WorkspaceEdit
	hooks := Hooks{
		OnDiagnostics: func(path string, diags []Diagnostic) {
			diagPath = path
			select {
			case diagCh <- diags:
			default:
			}
		},
		OnLog: func(line string) {
			mu.Lock()
			logs = append(logs, line)
			mu.Unlock()
		},
		OnState: func(state string) {
			mu.Lock()
			messages = append(messages, "state:"+state)
			mu.Unlock()
		},
		OnMessage: func(kind int, message string) {
			mu.Lock()
			messages = append(messages, fmt.Sprintf("msg:%d:%s", kind, message))
			mu.Unlock()
		},
		OnRefresh: func(kind string) {
			mu.Lock()
			refreshes = append(refreshes, kind)
			mu.Unlock()
		},
		OnApplyEdit: func(edit *WorkspaceEdit) bool {
			applied = edit
			return true
		},
		OnConfiguration: func(item ConfigurationItem) any {
			configItems = append(configItems, item)
			if item.Section == "gopls" {
				return map[string]any{"staticcheck": true}
			}
			return nil
		},
	}
	_, peer := newTestClient(t, hooks)
	mainPath = filepath.Join(peer.root, "main.go")

	// Pushed diagnostics.
	if err := peer.notify("textDocument/publishDiagnostics", map[string]any{
		"uri": PathToURI(mainPath),
		"diagnostics": []any{map[string]any{
			"range": map[string]any{
				"start": map[string]any{"line": 2, "character": 1},
				"end":   map[string]any{"line": 2, "character": 4},
			},
			"severity": 2,
			"source":   "fake",
			"message":  "pushed warning",
		}},
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case diags := <-diagCh:
		if diagPath != mainPath || len(diags) != 1 || diags[0].Severity != 2 || diags[0].Message != "pushed warning" || diags[0].Line != 2 || diags[0].EndCol != 4 {
			t.Errorf("pushed diagnostics = path %q %+v", diagPath, diags)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("publishDiagnostics not delivered")
	}

	// window/logMessage and window/showMessage notifications.
	_ = peer.notify("window/logMessage", map[string]any{"type": 3, "message": "indexing done"})
	_ = peer.notify("window/showMessage", map[string]any{"type": 2, "message": "hello from server"})
	deadline := time.Now().Add(3 * time.Second)
	for {
		mu.Lock()
		gotLog := len(logs) > 0 && strings.Contains(logs[len(logs)-1], "indexing done")
		gotMsg := len(messages) >= 2
		mu.Unlock()
		if gotLog && gotMsg {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("notifications not delivered: logs=%v messages=%v", logs, messages)
		}
		time.Sleep(5 * time.Millisecond)
	}
	mu.Lock()
	if len(messages) < 2 || messages[0] != "msg:2:hello from server" || messages[1] != "state:hello from server" {
		t.Errorf("showMessage hooks = %v", messages)
	}
	mu.Unlock()

	// workspace/*/refresh requests from the server.
	refreshCases := []struct {
		id       int
		method   string
		expected string
	}{
		{101, "workspace/inlayHint/refresh", "inlayHint"},
		{102, "workspace/diagnostic/refresh", "diagnostic"},
		{103, "workspace/semanticTokens/refresh", "semanticTokens"},
		{104, "workspace/codeLens/refresh", "codeLens"},
	}
	for _, rc := range refreshCases {
		if err := peer.request(rc.id, rc.method, nil); err != nil {
			t.Fatal(err)
		}
		resp := peer.waitResponse(t, rc.id)
		if resp.Error != nil || strings.TrimSpace(string(resp.Result)) != "null" {
			t.Errorf("%s response = %+v err=%v", rc.method, resp, resp.Error)
		}
		mu.Lock()
		n := len(refreshes)
		mu.Unlock()
		if n == 0 || refreshes[n-1] != rc.expected {
			t.Errorf("refresh hook for %s = %v", rc.method, refreshes)
		}
	}
	if err := peer.request(105, "client/registerCapability", map[string]any{"registrations": []any{}}); err != nil {
		t.Fatal(err)
	}
	if resp := peer.waitResponse(t, 105); resp.Error != nil || strings.TrimSpace(string(resp.Result)) != "null" {
		t.Errorf("registerCapability response = %+v", resp)
	}
	if err := peer.request(106, "window/workDoneProgress/create", map[string]any{"token": "t1"}); err != nil {
		t.Fatal(err)
	}
	if resp := peer.waitResponse(t, 106); resp.Error != nil {
		t.Errorf("workDoneProgress/create response = %+v", resp)
	}
	if err := peer.request(107, "custom/unknownRequest", nil); err != nil {
		t.Fatal(err)
	}
	if resp := peer.waitResponse(t, 107); resp.Error != nil || strings.TrimSpace(string(resp.Result)) != "null" {
		t.Errorf("unknown request response = %+v", resp)
	}

	// workspace/applyEdit delivers a normalized WorkspaceEdit to OnApplyEdit.
	if err := peer.request(110, "workspace/applyEdit", map[string]any{"edit": map[string]any{
		"changes": map[string]any{
			PathToURI(mainPath): []any{map[string]any{
				"range": map[string]any{
					"start": map[string]any{"line": 0, "character": 0},
					"end":   map[string]any{"line": 0, "character": 3},
				},
				"newText": "fmt",
			}},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	resp := peer.waitResponse(t, 110)
	if resp.Error != nil {
		t.Fatalf("applyEdit failed: %+v", resp.Error)
	}
	var applyResult struct {
		Applied bool `json:"applied"`
	}
	if err := json.Unmarshal(resp.Result, &applyResult); err != nil || !applyResult.Applied {
		t.Errorf("applyEdit result = %s err=%v", resp.Result, err)
	}
	if applied == nil || len(applied.Changes) != 1 || len(applied.Changes[mainPath]) != 1 || applied.Changes[mainPath][0].NewText != "fmt" {
		t.Errorf("OnApplyEdit edit = %+v", applied)
	}

	// workspace/configuration asks OnConfiguration per item.
	if err := peer.request(111, "workspace/configuration", map[string]any{"items": []any{
		map[string]any{"scopeUri": PathToURI(peer.root), "section": "gopls"},
		map[string]any{"section": "other"},
	}}); err != nil {
		t.Fatal(err)
	}
	resp = peer.waitResponse(t, 111)
	if resp.Error != nil {
		t.Fatalf("configuration failed: %+v", resp.Error)
	}
	var cfgResult []any
	if err := json.Unmarshal(resp.Result, &cfgResult); err != nil || len(cfgResult) != 2 {
		t.Fatalf("configuration result = %s err=%v", resp.Result, err)
	}
	first, _ := cfgResult[0].(map[string]any)
	if first["staticcheck"] != true || cfgResult[1] != nil {
		t.Errorf("configuration result = %+v", cfgResult)
	}
	if len(configItems) != 2 || configItems[0].Section != "gopls" || configItems[0].ScopeURI != PathToURI(peer.root) {
		t.Errorf("configuration items = %+v", configItems)
	}

	// workspace/workspaceFolders replies with the root folder.
	if err := peer.request(112, "workspace/workspaceFolders", nil); err != nil {
		t.Fatal(err)
	}
	resp = peer.waitResponse(t, 112)
	var folders []struct {
		URI  string `json:"uri"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(resp.Result, &folders); err != nil || len(folders) != 1 {
		t.Fatalf("workspaceFolders result = %s err=%v", resp.Result, err)
	}
	if filepath.Clean(URIToPath(folders[0].URI)) != filepath.Clean(peer.root) || folders[0].Name != filepath.Base(peer.root) {
		t.Errorf("workspaceFolders = %+v", folders)
	}

	// Without OnApplyEdit/OnConfiguration hooks the defaults stay safe.
	c2, peer2 := newTestClient(t, Hooks{})
	_ = c2
	if err := peer2.request(120, "workspace/applyEdit", map[string]any{"edit": map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	resp = peer2.waitResponse(t, 120)
	if err := json.Unmarshal(resp.Result, &applyResult); err != nil || applyResult.Applied {
		t.Errorf("default applyEdit result = %s", resp.Result)
	}
	if err := peer2.request(121, "workspace/configuration", map[string]any{"items": []any{map[string]any{"section": "x"}}}); err != nil {
		t.Fatal(err)
	}
	resp = peer2.waitResponse(t, 121)
	if err := json.Unmarshal(resp.Result, &cfgResult); err != nil || len(cfgResult) != 1 || cfgResult[0] != nil {
		t.Errorf("default configuration result = %s", resp.Result)
	}
}

func TestConnClientErrorsAndTimeouts(t *testing.T) {
	c, peer := newTestClient(t, Hooks{})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	peer.handle("textDocument/formatting", func(id string, params json.RawMessage) (any, *ResponseError) {
		return nil, &ResponseError{Code: -32601, Message: "method not found"}
	})
	_, err := c.Formatting(ctx, "/x/a.go", FormattingOptions{})
	var rerr *ResponseError
	if err == nil || !errors.As(err, &rerr) || rerr.Code != -32601 || !strings.Contains(rerr.Error(), "method not found") {
		t.Fatalf("error response = %v", err)
	}

	// Server notifications still work after an error response.
	peer.block("textDocument/hover")
	tctx, tcancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer tcancel()
	if _, err := c.Hover(tctx, "/x/a.go", 0, 0, ""); err == nil {
		t.Fatalf("blocked hover did not time out")
	}
	// The connection remains usable for later calls.
	peer.unblock("textDocument/hover")
	peer.handle("textDocument/hover", func(id string, params json.RawMessage) (any, *ResponseError) {
		return map[string]any{"contents": "ok"}, nil
	})
	if text, err := c.Hover(ctx, "/x/a.go", 0, 0, ""); err != nil || text != "ok" {
		t.Errorf("hover after timeout = %q err=%v", text, err)
	}
}
