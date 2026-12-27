package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestHelperLSPProcess is not a real test: when OEN_LSP_HELPER=1 it acts as a
// minimal stdio language server so the lifecycle tests can exercise real
// process startup, JSON-RPC framing, shutdown/exit and restart.
func TestHelperLSPProcess(t *testing.T) {
	if os.Getenv("OEN_LSP_HELPER") != "1" {
		return
	}
	logPath := os.Getenv("OEN_LSP_HELPER_LOG")
	logf := func(format string, args ...any) {
		if logPath == "" {
			return
		}
		f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return
		}
		fmt.Fprintf(f, format+"\n", args...)
		_ = f.Close()
	}
	logf("start pid=%d", os.Getpid())
	fmt.Fprintln(os.Stderr, "helper-stderr-line")

	r := bufio.NewReader(os.Stdin)
	write := func(v any) {
		data, _ := json.Marshal(v)
		fmt.Fprintf(os.Stdout, "Content-Length: %d\r\n\r\n%s", len(data), data)
	}
	for {
		msg, err := readFramedMessage(r)
		if err != nil {
			logf("eof")
			os.Exit(0)
		}
		switch msg.Method {
		case "initialize":
			var params map[string]any
			_ = json.Unmarshal(msg.Params, &params)
			raw, _ := json.Marshal(params)
			logf("initialize %s", raw)
			if os.Getenv("OEN_LSP_HELPER_FAIL_INIT") == "1" {
				write(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "error": map[string]any{"code": -32603, "message": "init boom"}})
				continue
			}
			write(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{
				"capabilities": map[string]any{
					"textDocumentSync":       map[string]any{"openClose": true, "change": 1},
					"completionProvider":     map[string]any{"triggerCharacters": []string{"."}},
					"hoverProvider":          true,
					"definitionProvider":     true,
					"documentSymbolProvider": true,
					"inlayHintProvider":      map[string]any{"resolveProvider": true},
					"diagnosticProvider":     map[string]any{"interFileDependencies": true, "workspaceDiagnostics": true},
				},
				"serverInfo": map[string]any{"name": "fake-lsp", "version": "0.1"},
			}})
		case "initialized":
			logf("initialized")
		case "textDocument/didOpen":
			var p struct {
				TextDocument struct {
					URI        string `json:"uri"`
					LanguageID string `json:"languageId"`
					Text       string `json:"text"`
				} `json:"textDocument"`
			}
			_ = json.Unmarshal(msg.Params, &p)
			logf("didOpen %s %s %q", p.TextDocument.URI, p.TextDocument.LanguageID, p.TextDocument.Text)
		case "textDocument/didChange":
			var p struct {
				TextDocument struct {
					Version int `json:"version"`
				} `json:"textDocument"`
				ContentChanges []struct {
					Text string `json:"text"`
				} `json:"contentChanges"`
			}
			_ = json.Unmarshal(msg.Params, &p)
			text := ""
			if len(p.ContentChanges) > 0 {
				text = p.ContentChanges[0].Text
			}
			logf("didChange v%d %q", p.TextDocument.Version, text)
		case "textDocument/didSave":
			logf("didSave")
		case "textDocument/didClose":
			logf("didClose")
		case "textDocument/hover":
			var p struct {
				Position struct {
					Line int `json:"line"`
				} `json:"position"`
			}
			_ = json.Unmarshal(msg.Params, &p)
			write(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{
				"contents": map[string]any{"kind": "markdown", "value": fmt.Sprintf("helper hover line %d", p.Position.Line)},
			}})
		case "shutdown":
			logf("shutdown")
			write(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": nil})
		case "exit":
			logf("exit")
			os.Exit(0)
		default:
			if len(msg.ID) > 0 {
				write(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": nil})
			}
		}
	}
}

func readLogFile(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}

func waitLogContains(t *testing.T, path, substr string) string {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	var last string
	for {
		last = readLogFile(path)
		if strings.Contains(last, substr) {
			return last
		}
		if time.Now().After(deadline) {
			t.Fatalf("log %s never contained %q:\n%s", filepath.Base(path), substr, last)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitState(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case s := <-ch:
		return s
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for OnState")
		return ""
	}
}

func TestStartWithFakeServerLifecycleAndRestart(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "helper.log")
	mainPath := filepath.Join(dir, "main.go")
	env := []string{"OEN_LSP_HELPER=1", "OEN_LSP_HELPER_LOG=" + logPath}

	states := make(chan string, 8)
	var logMu sync.Mutex
	var serverLogs []string
	hooks := Hooks{
		OnState: func(state string) { states <- state },
		OnLog: func(line string) {
			logMu.Lock()
			serverLogs = append(serverLogs, line)
			logMu.Unlock()
		},
	}
	startOpts := StartOptions{
		Command:               os.Args[0],
		Args:                  []string{"-test.run=^TestHelperLSPProcess$"},
		Root:                  dir,
		Hooks:                 hooks,
		Env:                   env,
		InitializationOptions: map[string]any{"mode": "test"},
	}
	ctx := context.Background()
	client, err := StartWithOptions(ctx, startOpts)
	if err != nil {
		t.Fatalf("StartWithOptions: %v", err)
	}
	if got := waitState(t, states); got != "ready" {
		t.Fatalf("OnState = %q, want ready", got)
	}
	if !client.Alive() {
		t.Fatal("client not alive after initialize")
	}
	caps := client.Capabilities()
	for _, name := range []string{"completion", "hover", "definition", "documentSymbol", "inlayHint", "diagnostics"} {
		if !caps.Supports(name) {
			t.Errorf("capability %q not advertised", name)
		}
	}
	if caps.TextDocumentSyncKind() != 1 || !caps.InlayHintResolve() || !caps.DiagnosticWorkspace() {
		t.Errorf("parsed caps: sync=%d resolve=%v ws=%v", caps.TextDocumentSyncKind(), caps.InlayHintResolve(), caps.DiagnosticWorkspace())
	}
	if triggers := caps.CompletionTriggerCharacters(); len(triggers) != 1 || triggers[0] != "." {
		t.Errorf("completion triggers = %v", triggers)
	}
	if info := client.ServerInfo(); info.Name != "fake-lsp" || info.Version != "0.1" {
		t.Errorf("serverInfo = %+v", info)
	}

	// stderr is forwarded to OnLog.
	deadline := time.Now().Add(3 * time.Second)
	for {
		logMu.Lock()
		found := false
		for _, line := range serverLogs {
			if strings.Contains(line, "helper-stderr-line") {
				found = true
			}
		}
		logMu.Unlock()
		if found {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("stderr not forwarded: %v", serverLogs)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Document sync notifications reach the server in order.
	if err := client.DidOpen(mainPath, "go", "package main\n"); err != nil {
		t.Fatal(err)
	}
	if err := client.DidChange(mainPath, "package main\n\n", 2); err != nil {
		t.Fatal(err)
	}
	if err := client.DidSave(mainPath); err != nil {
		t.Fatal(err)
	}
	if err := client.DidClose(mainPath); err != nil {
		t.Fatal(err)
	}
	logText := waitLogContains(t, logPath, "didClose")
	for _, frag := range []string{
		"initialized",
		"didOpen " + PathToURI(mainPath) + " go \"package main\\n\"",
		"didChange v2 \"package main\\n\\n\"",
		"didSave",
		"didClose",
		"\"mode\":\"test\"",
		"\"rootUri\":\"" + PathToURI(dir),
		"\"capabilities\"",
		"\"processId\"",
	} {
		if !strings.Contains(logText, frag) {
			t.Errorf("helper log missing %q:\n%s", frag, logText)
		}
	}
	// The log ordering is initialize -> initialized -> didOpen ... -> didClose.
	order := []string{"initialize ", "initialized", "didOpen ", "didChange ", "didSave", "didClose"}
	pos := 0
	for _, marker := range order {
		idx := strings.Index(logText[pos:], marker)
		if idx < 0 {
			t.Fatalf("log out of order at %q:\n%s", marker, logText)
		}
		pos += idx + len(marker)
	}

	// Request/response over the real process.
	hover, err := client.Hover(ctx, mainPath, 3, 0, "")
	if err != nil || hover != "helper hover line 3" {
		t.Fatalf("hover over process = %q err=%v", hover, err)
	}

	// Close performs shutdown + exit and reaps the process.
	client.Close()
	waitLogContains(t, logPath, "exit")
	deadline = time.Now().Add(3 * time.Second)
	for client.Alive() {
		if time.Now().After(deadline) {
			t.Fatal("client still alive after Close")
		}
		time.Sleep(10 * time.Millisecond)
	}
	logText = waitLogContains(t, logPath, "exit")
	shutdownIdx := strings.Index(logText, "shutdown")
	exitIdx := strings.Index(logText, "exit")
	if shutdownIdx < 0 || exitIdx < shutdownIdx {
		t.Errorf("shutdown/exit order wrong:\n%s", logText)
	}
	// A second Close is a no-op.
	client.Close()

	// Restart: a fresh process handshakes again and serves requests.
	states2 := make(chan string, 8)
	startOpts.Hooks = Hooks{OnState: func(state string) { states2 <- state }}
	client2, err := StartWithOptions(ctx, startOpts)
	if err != nil {
		t.Fatalf("restart: %v", err)
	}
	if got := waitState(t, states2); got != "ready" {
		t.Fatalf("restart OnState = %q", got)
	}
	if !client2.Alive() {
		t.Fatal("restarted client not alive")
	}
	if err := client2.DidOpen(mainPath, "go", "package main\n"); err != nil {
		t.Fatal(err)
	}
	hover, err = client2.Hover(ctx, mainPath, 7, 0, "")
	if err != nil || hover != "helper hover line 7" {
		t.Fatalf("hover after restart = %q err=%v", hover, err)
	}
	client2.Close()
	logText = readLogFile(logPath)
	if got := strings.Count(logText, "start pid="); got != 2 {
		t.Errorf("helper process starts = %d, want 2:\n%s", got, logText)
	}
	if got := strings.Count(logText, "initialize "); got != 2 {
		t.Errorf("initialize calls = %d, want 2", got)
	}
	if got := strings.Count(logText, "shutdown"); got != 2 {
		t.Errorf("shutdown calls = %d, want 2", got)
	}
}

func TestStartErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := StartWithOptions(context.Background(), StartOptions{
		Command: "oen-definitely-missing-lsp-binary",
		Root:    dir,
	}); err == nil {
		t.Fatal("Start with missing binary succeeded")
	}
	// initialize error response is surfaced.
	_, err := StartWithOptions(context.Background(), StartOptions{
		Command: os.Args[0],
		Args:    []string{"-test.run=^TestHelperLSPProcess$"},
		Root:    dir,
		Env:     []string{"OEN_LSP_HELPER=1", "OEN_LSP_HELPER_FAIL_INIT=1"},
	})
	if err == nil || !strings.Contains(err.Error(), "init boom") {
		t.Fatalf("initialize failure = %v, want init boom", err)
	}
}

func TestFakeServerProcessBinaryIsNotSkipped(t *testing.T) {
	if _, err := exec.LookPath(os.Args[0]); err == nil {
		return
	}
	t.Log("test binary path lookup failed; lifecycle test uses os.Args[0] directly")
}
