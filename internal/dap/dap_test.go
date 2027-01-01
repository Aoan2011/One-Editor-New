package dap

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func writeFrame(w io.Writer, payload []byte) error {
	if _, err := fmt.Fprintf(w, "Content-Length: %d\r\n\r\n", len(payload)); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

type testAdapter struct {
	t        *testing.T
	conn     net.Conn
	received chan string
	mu       sync.Mutex
	args     map[string]any
}

func (s *testAdapter) respond(seq int, command string, body any) {
	resp := map[string]any{"seq": seq, "type": "response", "requestSeq": seq, "success": true, "command": command}
	if body != nil {
		resp["body"] = body
	}
	b, _ := json.Marshal(resp)
	_ = writeFrame(s.conn, b)
}

func (s *testAdapter) fail(seq int, command, msg string) {
	resp := map[string]any{"seq": seq, "type": "response", "requestSeq": seq, "success": false, "command": command, "message": msg}
	b, _ := json.Marshal(resp)
	_ = writeFrame(s.conn, b)
}

func (s *testAdapter) sendEvent(seq int, name string, body any) {
	ev := map[string]any{"seq": seq, "type": "event", "event": name}
	if body != nil {
		ev["body"] = body
	}
	b, _ := json.Marshal(ev)
	_ = writeFrame(s.conn, b)
}

func (s *testAdapter) run() {
	defer s.conn.Close()
	br := bufio.NewReader(s.conn)
	for {
		payload, err := readFrame(br)
		if err != nil {
			return
		}
		var env envelope
		if err := json.Unmarshal(payload, &env); err != nil {
			return
		}
		s.received <- env.Type + ":" + env.Command
		if env.Type == "response" {
			// Response to reverse request from client.
			var body any
			if len(env.Body) > 0 {
				_ = json.Unmarshal(env.Body, &body)
			}
			s.mu.Lock()
			if s.args == nil {
				s.args = map[string]any{}
			}
			s.args["reverseBody"] = body
			s.mu.Unlock()
			continue
		}
		seq := env.Seq
		cmd := env.Command
		switch cmd {
		case "initialize":
			s.respond(seq, cmd, map[string]any{
				"supportsConfigurationDoneRequest": true,
				"supportsEvaluateForHovers":        true,
				"supportsConditionalBreakpoints":   true,
				"exceptionBreakpointFilters": []map[string]any{
					{"filter": "all", "label": "All Exceptions", "default": false},
				},
			})
		case "launch":
			var args map[string]any
			_ = json.Unmarshal(env.Arguments, &args)
			s.mu.Lock()
			if s.args == nil {
				s.args = map[string]any{}
			}
			for k, v := range args {
				s.args[k] = v
			}
			s.mu.Unlock()
			s.respond(seq, cmd, map[string]any{})
			s.sendEvent(100, "initialized", map[string]any{})
		case "attach":
			s.respond(seq, cmd, map[string]any{})
		case "setBreakpoints":
			var args SetBreakpointsArguments
			_ = json.Unmarshal(env.Arguments, &args)
			var bps []map[string]any
			for i, bp := range args.Breakpoints {
				bps = append(bps, map[string]any{"id": i + 1, "verified": true, "line": bp.Line + 1})
			}
			s.respond(seq, cmd, map[string]any{"breakpoints": bps})
		case "setExceptionBreakpoints":
			s.respond(seq, cmd, nil)
		case "configurationDone":
			s.respond(seq, cmd, nil)
		case "continue":
			s.respond(seq, cmd, map[string]any{"allThreadsContinued": true})
		case "threads":
			s.respond(seq, cmd, map[string]any{"threads": []map[string]any{{"id": 1, "name": "main"}}})
		case "stackTrace":
			s.respond(seq, cmd, map[string]any{"stackFrames": []map[string]any{{"id": 7, "name": "main.main", "source": map[string]any{"path": "/tmp/main.go"}, "line": 12, "column": 2}}, "totalFrames": 1})
		case "scopes":
			s.respond(seq, cmd, map[string]any{"scopes": []map[string]any{{"name": "Locals", "variablesReference": 11, "namedVariables": 1, "expensive": false}}})
		case "variables":
			s.respond(seq, cmd, map[string]any{"variables": []map[string]any{{"name": "x", "value": "42", "type": "int", "variablesReference": 0}}})
		case "evaluate":
			var args map[string]any
			_ = json.Unmarshal(env.Arguments, &args)
			if args["expression"] == "boom" {
				s.fail(seq, cmd, "cannot evaluate boom")
				continue
			}
			s.respond(seq, cmd, map[string]any{"result": "42", "type": "int", "variablesReference": 0})
		case "disconnect":
			s.respond(seq, cmd, nil)
			return
		default:
			s.respond(seq, cmd, nil)
		}
	}
}

func TestClientHandshakeEventsReverseAndTypedRequests(t *testing.T) {
	c1, c2 := net.Pipe()
	adapter := &testAdapter{t: t, conn: c2, received: make(chan string, 64)}
	go adapter.run()
	events := make(chan Event, 8)
	client := NewClient(c1, func(ev Event) { events <- ev })
	defer client.Close()
	client.SetReverseHandler(func(command string, arguments json.RawMessage) (any, string) {
		if command == "runInTerminal" {
			return map[string]any{"processId": 123}, ""
		}
		return nil, "nope"
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	caps, err := client.Initialize(ctx, InitializeArguments{AdapterID: "go"})
	if err != nil {
		t.Fatal(err)
	}
	if !caps.SupportsConfigurationDoneRequest || !caps.SupportsEvaluateForHovers || !caps.SupportsConditionalBreakpoints {
		t.Fatalf("capabilities = %+v", caps)
	}
	if len(caps.ExceptionBreakpointFilters) != 1 || caps.ExceptionBreakpointFilters[0].Filter != "all" {
		t.Fatalf("filters = %+v", caps.ExceptionBreakpointFilters)
	}
	if got := client.Capabilities(); !got.SupportsConditionalBreakpoints {
		t.Fatal("cached capabilities not set")
	}
	if err := client.Launch(ctx, map[string]any{"program": "/tmp/app"}); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-events:
		if ev.Event != "initialized" {
			t.Fatalf("first event = %+v", ev)
		}
	case <-ctx.Done():
		t.Fatal("no initialized event")
	}
	bps, err := client.SetBreakpoints(ctx, filepath.Join("dir", "main.go"), []SourceBreakpoint{{Line: 9, Condition: "x > 1"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(bps) != 1 || bps[0].Line != 10 || !bps[0].Verified {
		t.Fatalf("breakpoints = %+v", bps)
	}
	if _, err := client.SetBreakpoints(ctx, "empty.go", nil); err != nil {
		t.Fatal(err)
	}
	if err := client.SetExceptionBreakpoints(ctx, []string{"all"}); err != nil {
		t.Fatal(err)
	}
	if err := client.ConfigurationDone(ctx); err != nil {
		t.Fatal(err)
	}
	cont, err := client.Continue(ctx, 1)
	if err != nil || !cont.AllThreadsContinued {
		t.Fatalf("continue = %+v, %v", cont, err)
	}
	threads, err := client.Threads(ctx)
	if err != nil || len(threads) != 1 || threads[0].Name != "main" {
		t.Fatalf("threads = %+v, %v", threads, err)
	}
	stack, err := client.StackTrace(ctx, 1, 0, 20)
	if err != nil || len(stack.StackFrames) != 1 || stack.StackFrames[0].Line != 12 {
		t.Fatalf("stack = %+v, %v", stack, err)
	}
	scopes, err := client.Scopes(ctx, 7)
	if err != nil || len(scopes) != 1 || scopes[0].VariablesReference != 11 {
		t.Fatalf("scopes = %+v, %v", scopes, err)
	}
	vars, err := client.Variables(ctx, 11)
	if err != nil || len(vars) != 1 || vars[0].Value != "42" {
		t.Fatalf("vars = %+v, %v", vars, err)
	}
	ev, err := client.Evaluate(ctx, "x+1", 7, "watch")
	if err != nil || ev.Result != "42" {
		t.Fatalf("evaluate = %+v, %v", ev, err)
	}
	if _, err := client.Evaluate(ctx, "boom", 7, "repl"); err == nil {
		t.Fatal("failed evaluate should return error")
	} else {
		var re *RequestError
		if !errors.As(err, &re) || re.Command != "evaluate" || !strings.Contains(re.Message, "cannot evaluate") {
			t.Fatalf("RequestError = %#v", err)
		}
	}

	// Reverse request from adapter -> client handler writes a response.
	reverse := map[string]any{"seq": 900, "type": "request", "command": "runInTerminal", "arguments": map[string]any{"args": []string{"echo"}}}
	rb, _ := json.Marshal(reverse)
	if err := writeFrame(c2, rb); err != nil {
		t.Fatal(err)
	}
	// Wait until adapter records the response via another request round-trip.
	deadline := time.Now().Add(2 * time.Second)
	for {
		adapter.mu.Lock()
		_, ok := adapter.args["reverseBody"]
		adapter.mu.Unlock()
		if ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("reverse response not received")
		}
		time.Sleep(10 * time.Millisecond)
	}
	adapter.mu.Lock()
	body := adapter.args["reverseBody"]
	adapter.mu.Unlock()
	m, _ := body.(map[string]any)
	if m == nil || m["processId"] != float64(123) {
		t.Fatalf("reverse response body = %#v", body)
	}

	if err := client.Disconnect(ctx, true); err != nil {
		t.Fatal(err)
	}
	select {
	case <-client.Done():
	case <-time.After(time.Second):
		t.Fatal("client should close after adapter disconnect")
	}
}

func TestClientCloseFailsPending(t *testing.T) {
	c1, c2 := net.Pipe()
	client := NewClient(c1, nil)
	defer c2.Close()
	done := make(chan error, 1)
	go func() {
		_, err := client.Request(context.Background(), "threads", nil)
		done <- err
	}()
	time.Sleep(30 * time.Millisecond)
	_ = client.Close()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("pending request should fail after Close")
		}
	case <-time.After(time.Second):
		t.Fatal("pending request did not return")
	}
	if _, err := client.Request(context.Background(), "threads", nil); err == nil {
		t.Fatal("request after close should fail")
	}
}

func TestLaunchFileLoadExpandErrorsAndWrite(t *testing.T) {
	root := t.TempDir()
	if _, err := LoadLaunchFile(root); !errors.Is(err, ErrNoLaunchFile) {
		t.Fatalf("missing launch = %v, want ErrNoLaunchFile", err)
	}
	// .oen takes precedence over .vscode.
	vc := filepath.Join(root, ".vscode")
	if err := os.MkdirAll(vc, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vc, "launch.json"), []byte(`{"version":"0.2.0","configurations":[{"name":"vc","type":"go","request":"launch"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	lf, err := LoadLaunchFile(root)
	if err != nil || len(lf.Targets) != 1 || lf.Targets[0].Name != "vc" {
		t.Fatalf("vscode fallback = %+v, %v", lf, err)
	}
	oen := filepath.Join(root, ".oen", "launch.json")
	jsonc := `{
  // comment with "quotes" and URLs
  "version": "0.2.0",
  "configurations": [
    {
      "name": "Launch Go",
      "type": "go",
      "request": "launch",
      "program": "${workspaceFolder}/cmd/app",
      "args": ["--dir=${workspaceFolder}", "${env:OEN_TEST_ENV}", "${fileDirname}/${fileBasename}"],
      "cwd": "${workspaceFolder}",
      "extra": {"keep": true,},
    },
  ],
}`
	if err := WriteLaunchFile(oen, nil); err != nil {
		t.Fatal(err) // helper mkdir
	}
	if err := os.WriteFile(oen, []byte(jsonc), 0o644); err != nil {
		t.Fatal(err)
	}
	lf, err = LoadLaunchFile(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(lf.Targets) != 1 || lf.Targets[0].Type != "go" || lf.Targets[0].Request != "launch" {
		t.Fatalf("targets = %+v", lf.Targets)
	}
	tgt := lf.Targets[0]
	file := filepath.Join(root, "pkg", "main.go")
	expanded, err := tgt.Expand(Variables{
		WorkspaceFolder: root,
		File:            file,
		Getenv:          func(k string) string { return "envval" },
	})
	if err != nil {
		t.Fatal(err)
	}
	prog, _ := expanded.Arguments["program"].(string)
	if prog != root+"/cmd/app" {
		t.Fatalf("program = %q", prog)
	}
	rawArgs, _ := expanded.Arguments["args"].([]any)
	if len(rawArgs) != 3 || rawArgs[0] != "--dir="+root || rawArgs[1] != "envval" || rawArgs[2] != filepath.Dir(file)+"/main.go" {
		t.Fatalf("args = %#v", rawArgs)
	}
	if _, ok := expanded.Arguments["extra"].(map[string]any); !ok {
		t.Fatalf("unknown keys were not preserved: %#v", expanded.Arguments)
	}
	if raw, _ := tgt.Arguments["program"].(string); raw != "${workspaceFolder}/cmd/app" {
		t.Fatalf("Expand mutated original target: %q", raw)
	}

	// Missing open file is an explicit error.
	if _, err := tgt.Expand(Variables{WorkspaceFolder: root}); err == nil || !strings.Contains(err.Error(), "open file") {
		t.Fatalf("expected open-file error, got %v", err)
	}
	// ${input:} and preLaunchTask are rejected.
	if _, err := ExpandArguments(map[string]any{"arg": "${input:foo}"}, Variables{WorkspaceFolder: root}); err == nil || !strings.Contains(err.Error(), "input") {
		t.Fatalf("input error = %v", err)
	}
	if _, err := ExpandArguments(map[string]any{"preLaunchTask": "build"}, Variables{WorkspaceFolder: root}); err == nil || !strings.Contains(err.Error(), "preLaunchTask") {
		t.Fatalf("preLaunchTask error = %v", err)
	}
	if _, err := ExpandArguments(map[string]any{"x": "${workspaceFolder:other}"}, Variables{WorkspaceFolder: root}); err == nil {
		t.Fatal("named workspaceFolder should error")
	}
	picked, err := ExpandArguments(map[string]any{"pid": "${command:pickProcess}", "cmd": "${command:other}", "port": "${port}"}, Variables{
		WorkspaceFolder: root,
		PickProcess:     func() (string, error) { return "4321", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if picked["pid"] != "4321" || picked["cmd"] != "${command:other}" || picked["port"] != "${port}" {
		t.Fatalf("pickProcess/placeholders = %#v", picked)
	}

	// Invalid files report explicit errors.
	for name, data := range map[string]string{
		"badjson":  `{"configurations": [}`,
		"missing":  `{"version":"0.2.0"}`,
		"empty":    `{"configurations":[]}`,
		"badentry": `{"configurations":[{"name":"x","type":"go"}]}`,
		"badreq":   `{"configurations":[{"name":"x","type":"go","request":"run"}]}`,
	} {
		if _, err := ParseLaunchFile(root, oen, []byte(data)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	// CreateLaunchFile does not overwrite existing .vscode-only workspace? It writes .oen.
	root2 := t.TempDir()
	path, created, err := CreateLaunchFile(root2, DefaultTargetsFromAdapter("go", map[string]any{
		"configurations": []any{map[string]any{"name": "Launch package", "request": "launch", "program": "${workspaceFolder}"}},
	}))
	if err != nil || !created || path != LaunchFilePath(root2) {
		t.Fatalf("CreateLaunchFile = %q %v %v", path, created, err)
	}
	_, created, err = CreateLaunchFile(root2, nil)
	if err != nil || created {
		t.Fatalf("second CreateLaunchFile created=%v err=%v", created, err)
	}
	lf2, err := LoadLaunchFile(root2)
	if err != nil || len(lf2.Targets) != 1 || lf2.Targets[0].Type != "go" || lf2.Targets[0].Name != "Launch package" {
		t.Fatalf("created launch = %+v, %v", lf2, err)
	}
}

func TestBuildLaunchConfigurationPreservesExtrasAndValidates(t *testing.T) {
	existing := map[string]any{
		"name": "Old", "type": "go", "request": "launch",
		"program": "/old", "stopOnEntry": true, "custom": map[string]any{"nested": []any{"a"}},
		"args": []any{"--old"},
	}
	out, err := BuildLaunchConfiguration(existing, map[string]string{
		"name": "New", "type": "go", "request": "launch",
		"program": "  ${workspaceFolder}/cmd  ", "args": `--flag "hello world" 'x y'`,
		"cwd": "/tmp", "env": "A=1\nB=two=2", "console": "integratedTerminal",
		"stopOnEntry": "false",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["name"] != "New" || out["program"] != "${workspaceFolder}/cmd" || out["cwd"] != "/tmp" || out["console"] != "integratedTerminal" {
		t.Fatalf("form output = %#v", out)
	}
	if out["stopOnEntry"] != false {
		t.Fatalf("stopOnEntry = %#v", out["stopOnEntry"])
	}
	args, _ := out["args"].([]string)
	if len(args) != 3 || args[0] != "--flag" || args[1] != "hello world" || args[2] != "x y" {
		t.Fatalf("args = %#v", args)
	}
	env, _ := out["env"].(map[string]string)
	if env["A"] != "1" || env["B"] != "two=2" {
		t.Fatalf("env = %#v", env)
	}
	if _, ok := out["custom"]; !ok {
		t.Fatal("custom key not preserved")
	}
	// Existing map untouched.
	if existing["name"] != "Old" {
		t.Fatal("existing config mutated")
	}
	// Attach form with pid + empty optional clears fields.
	attach, err := BuildLaunchConfiguration(existing, map[string]string{
		"name": "Attach", "type": "go", "request": "attach", "processId": "4321", "program": "", "args": "", "env": "", "stopOnEntry": "",
	})
	if err != nil {
		t.Fatal(err)
	}
	if attach["processId"] != 4321 || attach["hostname"] != nil {
		t.Fatalf("attach = %#v", attach)
	}
	if _, ok := attach["program"]; ok {
		t.Fatalf("blank program should clear key: %#v", attach)
	}
	if _, ok := attach["custom"]; !ok {
		t.Fatal("attach lost custom key")
	}
	if _, err := BuildLaunchConfiguration(nil, map[string]string{"name": "", "type": "go", "request": "launch"}); err == nil {
		t.Fatal("missing name should error")
	}
	if _, err := BuildLaunchConfiguration(nil, map[string]string{"name": "x", "type": "go", "request": "run"}); err == nil {
		t.Fatal("bad request should error")
	}
	if _, err := BuildLaunchConfiguration(nil, map[string]string{"name": "x", "type": "go", "request": "launch", "processId": "abc"}); err == nil {
		t.Fatal("bad processId should error")
	}
	if _, err := BuildLaunchConfiguration(nil, map[string]string{"name": "x", "type": "go", "request": "launch", "env": "NOEQUALS"}); err == nil {
		t.Fatal("bad env should error")
	}
	if _, err := BuildLaunchConfiguration(nil, map[string]string{"name": "x", "type": "go", "request": "launch", "stopOnEntry": "maybe"}); err == nil {
		t.Fatal("bad bool should error")
	}
}

func TestConnectNetworkRetriesUntilAdapterListens(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("listen unavailable: %v", err)
	}
	addr := ln.Addr().String()
	go func() {
		time.Sleep(120 * time.Millisecond)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		br := bufio.NewReader(conn)
		payload, err := readFrame(br)
		if err != nil {
			return
		}
		var env envelope
		_ = json.Unmarshal(payload, &env)
		b, _ := json.Marshal(map[string]any{"seq": 1, "type": "response", "requestSeq": env.Seq, "success": true, "command": "threads", "body": map[string]any{"threads": []map[string]any{}}})
		_ = writeFrame(conn, b)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := ConnectNetwork(ctx, "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	client := NewClient(conn, nil)
	defer client.Close()
	threads, err := client.Threads(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(threads) != 0 {
		t.Fatalf("threads = %+v", threads)
	}
	_ = ln.Close()
}
