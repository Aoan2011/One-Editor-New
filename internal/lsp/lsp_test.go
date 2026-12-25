package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConnCallNotifyAndServerRequest(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	conn := NewConn(s2cR, c2sW)
	conn.SetHandlers(func(method string, params json.RawMessage) {
		// notifications ignored in this test
	}, func(method string, params json.RawMessage) any {
		if method == "workspace/configuration" {
			return []any{nil}
		}
		return nil
	})
	conn.Start()
	defer conn.Close()

	serverDone := make(chan error, 1)
	go func() {
		r := bufio.NewReader(c2sR)
		readMsg := func() (Message, error) {
			length := 0
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					return Message{}, err
				}
				line = strings.TrimRight(line, "\r\n")
				if line == "" {
					break
				}
				if strings.HasPrefix(line, "Content-Length:") {
					fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(line, "Content-Length:")), "%d", &length)
				}
			}
			buf := make([]byte, length)
			_, err := io.ReadFull(r, buf)
			if err != nil {
				return Message{}, err
			}
			var m Message
			return m, json.Unmarshal(buf, &m)
		}
		writeMsg := func(v any) error {
			data, _ := json.Marshal(v)
			_, err := fmt.Fprintf(s2cW, "Content-Length: %d\r\n\r\n%s", len(data), data)
			return err
		}
		// 1. request from client -> respond
		m, err := readMsg()
		if err != nil {
			serverDone <- err
			return
		}
		if m.Method != "initialize" {
			serverDone <- fmt.Errorf("first method = %q", m.Method)
			return
		}
		_ = writeMsg(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": map[string]any{"ok": true}})
		// 2. notification from client
		m, err = readMsg()
		if err != nil || m.Method != "initialized" {
			serverDone <- fmt.Errorf("expected initialized, got %q (%v)", m.Method, err)
			return
		}
		// 3. server -> client request
		_ = writeMsg(map[string]any{"jsonrpc": "2.0", "id": 77, "method": "workspace/configuration", "params": map[string]any{"items": []any{map[string]any{"section": "gopls"}}}})
		resp, err := readMsg()
		if err != nil {
			serverDone <- err
			return
		}
		if resp.Method != "" || string(resp.ID) != "77" {
			serverDone <- fmt.Errorf("configuration response = %+v", resp)
			return
		}
		// 4. server notification
		_ = writeMsg(map[string]any{"jsonrpc": "2.0", "method": "textDocument/publishDiagnostics", "params": map[string]any{"uri": "file:///x.go", "diagnostics": []any{}}})
		serverDone <- nil
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var res struct {
		OK bool `json:"ok"`
	}
	if err := conn.Call(ctx, "initialize", map[string]any{"x": 1}, &res); err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatal("result not decoded")
	}
	if err := conn.Notify("initialized", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if err := <-serverDone; err != nil {
		t.Fatal(err)
	}
}

func TestURIRoundTripAndUTF16(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a b", "main.go")
	uri := PathToURI(path)
	if !strings.HasPrefix(uri, "file://") {
		t.Fatalf("uri = %q", uri)
	}
	got := URIToPath(uri)
	if filepath.Clean(got) != filepath.Clean(path) {
		t.Fatalf("round trip = %q, want %q", got, path)
	}
	if UTF16Col("a😀b", 2) != 3 {
		t.Errorf("UTF16Col emoji = %d, want 3", UTF16Col("a😀b", 2))
	}
	if UTF16Col("abc", 2) != 2 {
		t.Errorf("UTF16Col ascii = %d, want 2", UTF16Col("abc", 2))
	}
}

func TestGoplsCompletionHoverAndDiagnostics(t *testing.T) {
	if _, err := exec.LookPath("gopls"); err != nil {
		t.Skip("gopls not installed")
	}
	dir := t.TempDir()
	src := `package main

import "fmt"

type Greeter struct{ Name string }

func (g Greeter) Hello() string { return "hi " + g.Name }

func main() {
	g := Greeter{Name: "a"}
	fmt.Println(g.Hello())
	_ = g.Name
}
`
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/demo\n\ngo 1.23\n"), 0644); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(dir, "main.go")
	if err := os.WriteFile(mainPath, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	diagCh := make(chan []Diagnostic, 8)
	client, err := Start(context.Background(), "gopls", nil, dir, Hooks{
		OnDiagnostics: func(path string, diags []Diagnostic) {
			if filepath.Clean(path) == filepath.Clean(mainPath) {
				select {
				case diagCh <- diags:
				default:
				}
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	if err := client.DidOpen(mainPath, "go", src); err != nil {
		t.Fatal(err)
	}

	// Completion after "g." on line 11 (0-based): "\t_ = g.Name".
	lines := strings.Split(src, "\n")
	lineIdx := 11
	prefix := "\t_ = g."
	if !strings.HasPrefix(lines[lineIdx], prefix) {
		t.Fatalf("unexpected test fixture line: %q", lines[lineIdx])
	}
	col := len([]rune(prefix))

	var items []CompletionItem
	deadline := time.Now().Add(20 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		got, cerr := client.Completion(ctx, mainPath, lineIdx, col, lines[lineIdx])
		cancel()
		if cerr == nil && len(got) > 0 {
			items = got
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no completion results: err=%v items=%d", cerr, len(got))
		}
		time.Sleep(300 * time.Millisecond)
	}
	foundName := false
	for _, it := range items {
		if it.Label == "Name" {
			foundName = true
			if it.Detail == "" {
				t.Errorf("Name completion missing detail")
			}
		}
	}
	if !foundName {
		t.Errorf("completion missing struct field Name: %+v", items[:min(len(items), 8)])
	}

	// Hover over "Hello" on line 10.
	hoverLine := 10
	hoverPrefix := "\tfmt.Println(g."
	if !strings.HasPrefix(lines[hoverLine], hoverPrefix) {
		t.Fatalf("unexpected hover line: %q", lines[hoverLine])
	}
	hoverCol := len([]rune(hoverPrefix))
	var hover string
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		h, herr := client.Hover(ctx, mainPath, hoverLine, hoverCol, lines[hoverLine])
		cancel()
		if herr == nil && strings.Contains(h, "Hello") {
			hover = h
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("hover did not resolve: err=%v text=%q", herr, h)
		}
		time.Sleep(300 * time.Millisecond)
	}
	if !strings.Contains(hover, "Hello") {
		t.Errorf("hover = %q, want Hello docs", hover)
	}

	// Definition of Hello jumps into Greeter.Hello on line 6.
	defPath, defLine, ok := client.Definition(context.Background(), mainPath, hoverLine, hoverCol, lines[hoverLine])
	if !ok || filepath.Clean(defPath) != filepath.Clean(mainPath) || defLine != 6 {
		t.Errorf("definition = %q:%d ok=%v, want main.go:6", defPath, defLine, ok)
	}

	// References on Hello include the declaration and call sites in main.go.
	refs, rerr := client.References(context.Background(), mainPath, hoverLine, hoverCol, lines[hoverLine])
	if rerr != nil || len(refs) < 2 {
		t.Errorf("references = %+v err=%v, want at least declaration and call", refs, rerr)
	}
	for _, loc := range refs {
		if filepath.Clean(loc.Path) != filepath.Clean(mainPath) {
			t.Errorf("reference path = %q, want %q", loc.Path, mainPath)
		}
	}

	// Introduce a type error and expect diagnostics.
	broken := strings.Replace(src, "_ = g.Name", "var bad int = \"oops\"\n\t_ = g.Name", 1)
	if err := client.DidChange(mainPath, broken, 2); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(20 * time.Second)
	for {
		select {
		case diags := <-diagCh:
			if len(diags) > 0 && diags[0].Severity == 1 {
				return
			}
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("no error diagnostics received after introducing a type error")
		}
		time.Sleep(200 * time.Millisecond)
	}
}
