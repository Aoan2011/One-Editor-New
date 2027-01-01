package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/dap"
)

type fakeDAPServer struct {
	t        *testing.T
	conn     net.Conn
	mu       sync.Mutex
	writeMu  sync.Mutex
	commands []string
	launch   map[string]any
}

func fakeReadFrame(r *bufio.Reader) ([]byte, error) {
	length := -1
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if strings.HasPrefix(line, "Content-Length:") {
			fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(line, "Content-Length:")), "%d", &length)
		}
	}
	if length < 0 {
		return nil, io.ErrUnexpectedEOF
	}
	buf := make([]byte, length)
	_, err := io.ReadFull(r, buf)
	return buf, err
}

func (s *fakeDAPServer) writeJSON(v any) {
	b, _ := json.Marshal(v)
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, _ = fmt.Fprintf(s.conn, "Content-Length: %d\r\n\r\n", len(b))
	_, _ = s.conn.Write(b)
}

func (s *fakeDAPServer) respond(seq int, command string, body any) {
	resp := map[string]any{"seq": seq, "type": "response", "requestSeq": seq, "success": true, "command": command}
	if body != nil {
		resp["body"] = body
	}
	s.writeJSON(resp)
}

func (s *fakeDAPServer) event(name string, body any) {
	ev := map[string]any{"seq": 900, "type": "event", "event": name}
	if body != nil {
		ev["body"] = body
	}
	s.writeJSON(ev)
}

func (s *fakeDAPServer) record(cmd string) {
	s.mu.Lock()
	s.commands = append(s.commands, cmd)
	s.mu.Unlock()
}

func (s *fakeDAPServer) hasCommand(cmd string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.commands {
		if c == cmd {
			return true
		}
	}
	return false
}

func (s *fakeDAPServer) run() {
	defer s.conn.Close()
	br := bufio.NewReader(s.conn)
	for {
		payload, err := fakeReadFrame(br)
		if err != nil {
			return
		}
		var env struct {
			Seq       int             `json:"seq"`
			Type      string          `json:"type"`
			Command   string          `json:"command"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(payload, &env); err != nil {
			return
		}
		if env.Type == "response" {
			continue
		}
		s.record(env.Command)
		switch env.Command {
		case "initialize":
			s.respond(env.Seq, env.Command, map[string]any{"supportsConfigurationDoneRequest": true})
		case "launch":
			var args map[string]any
			_ = json.Unmarshal(env.Arguments, &args)
			s.mu.Lock()
			s.launch = args
			s.mu.Unlock()
			s.respond(env.Seq, env.Command, map[string]any{})
			s.event("initialized", map[string]any{})
		case "configurationDone":
			s.respond(env.Seq, env.Command, nil)
		case "threads":
			s.respond(env.Seq, env.Command, map[string]any{"threads": []map[string]any{{"id": 1, "name": "main"}}})
		case "stackTrace":
			frame := map[string]any{"id": 7, "name": "main.main", "source": map[string]any{"path": filepath.Join(os.TempDir(), "main.go")}, "line": 12, "column": 2}
			s.respond(env.Seq, env.Command, map[string]any{"stackFrames": []map[string]any{frame}, "totalFrames": 1})
		case "continue":
			s.respond(env.Seq, env.Command, map[string]any{"allThreadsContinued": true})
		case "disconnect":
			s.respond(env.Seq, env.Command, nil)
			return
		default:
			s.respond(env.Seq, env.Command, nil)
		}
	}
}

func newFakeDebugPipe(t *testing.T) (net.Conn, *fakeDAPServer) {
	t.Helper()
	client, server := net.Pipe()
	srv := &fakeDAPServer{t: t, conn: server}
	go srv.run()
	return client, srv
}

func TestRunSidebarConfigureLaunchJSON(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	a.showSidebarView(sidebarRun)
	if got := dump(renderRows(a, 120, 32)); !strings.Contains(got, "No launch configurations.") {
		t.Fatalf("run sidebar without configs = %q", got)
	}
	// Configure with the Delve catalog entry: enables debug.adapters.go and
	// creates .oen/launch.json, then opens it.
	a.configureLaunchWithAdapterID("delve")
	if !a.debugAdapterEnabledKey("go") {
		t.Fatalf("expected go adapter enabled: %+v", a.cfg.Debug.Adapters)
	}
	path := filepath.Join(root, ".oen", "launch.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("launch.json not created: %v", err)
	}
	if len(a.debugTargets) == 0 {
		t.Fatalf("launch targets not loaded: err=%q path=%q", a.debugLaunchErr, a.debugLaunchPath)
	}
	if tab := a.ActiveTab(); tab == nil || tab.Buf == nil || tab.Buf.Doc.Path != path {
		t.Fatalf("launch.json should be opened, active=%v", tab)
	}
	// Calling configure again opens the existing file without overwriting edits.
	data, _ := os.ReadFile(path)
	edited := strings.Replace(string(data), ": 0", ": 1", 1)
	if edited == string(data) {
		edited = string(data) + "\n"
	}
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	a.configureLaunchWithAdapterID("delve")
	after, _ := os.ReadFile(path)
	if string(after) != edited {
		t.Fatal("existing launch.json was overwritten")
	}
	// Run sidebar lists the loaded target after reload.
	a.showSidebarView(sidebarRun)
	if got := dump(renderRows(a, 120, 32)); !strings.Contains(got, "Launch") && !strings.Contains(got, "Delve") {
		t.Fatalf("run sidebar with configs = %q", got)
	}
}

func TestDebugSessionLifecycleOverDAP(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".oen"), 0o755); err != nil {
		t.Fatal(err)
	}
	launch := `{
  "version": "0.2.0",
  "configurations": [
    {"name": "Launch main", "type": "go", "request": "launch", "program": "${workspaceFolder}/main.go", "cwd": "${workspaceFolder}"}
  ]
}`
	if err := os.WriteFile(filepath.Join(root, ".oen", "launch.json"), []byte(launch), 0o644); err != nil {
		t.Fatal(err)
	}
	a.cfg.Debug.Adapters = map[string]config.DebugAdapterConfig{
		"go": {Command: []string{"fake-dap"}, Transport: "stdio", Provider: "delve"},
	}
	client, srv := newFakeDebugPipe(t)
	a.debugStartConn = func(ctx context.Context, target dap.Target, adapter config.DebugAdapterConfig, stderr func(string)) (io.ReadWriteCloser, error) {
		return client, nil
	}

	a.showSidebarView(sidebarRun)
	a.debugStartOrContinue()
	if !pump(a, 5*time.Second, func() bool {
		return a.debugSess != nil && a.debugSess.state == debugStateRunning
	}) {
		t.Fatalf("session did not start: sess=%+v toast=%q", a.debugSess, a.toastText)
	}
	if srv == nil || !srv.hasCommand("initialize") || !srv.hasCommand("launch") || !srv.hasCommand("configurationDone") {
		t.Fatalf("handshake commands missing: %+v", srv)
	}
	srv.mu.Lock()
	program, _ := srv.launch["program"].(string)
	srv.mu.Unlock()
	if filepath.Clean(program) != filepath.Join(root, "main.go") {
		t.Fatalf("launch program not expanded: %q", program)
	}
	if got := dump(renderRows(a, 120, 35)); !strings.Contains(got, "Launch main") || !strings.Contains(got, "Pause") {
		t.Fatalf("running rows = %q", got)
	}

	// Adapter reports a stop event; app requests threads + stackTrace.
	srv.event("stopped", map[string]any{"reason": "breakpoint", "threadId": 1})
	if !pump(a, 5*time.Second, func() bool {
		return a.debugSess != nil && a.debugSess.state == debugStateStopped && a.debugSess.topFrame != nil
	}) {
		t.Fatalf("stopped state not applied: %+v", a.debugSess)
	}
	if got := dump(renderRows(a, 120, 35)); !strings.Contains(got, "Continue") || !strings.Contains(got, "Step Over") || !strings.Contains(got, "main.go:12") {
		t.Fatalf("stopped rows = %q", got)
	}
	if got := outputText(a, "debug:Launch main"); !strings.Contains(got, "Stopped: breakpoint") {
		t.Fatalf("debug output = %q", got)
	}

	// Step over transitions to running then waits for the next stop event.
	a.debugStep("next")
	if a.debugSess.state != debugStateRunning {
		t.Fatalf("state after step = %q", a.debugSess.state)
	}
	if !pump(a, 5*time.Second, func() bool { return srv.hasCommand("next") }) {
		t.Fatal("adapter did not receive next")
	}
	srv.event("stopped", map[string]any{"reason": "step", "threadId": 1})
	if !pump(a, 5*time.Second, func() bool { return a.debugSess != nil && a.debugSess.state == debugStateStopped }) {
		t.Fatal("second stop not applied")
	}
	a.debugContinue()
	if !pump(a, 5*time.Second, func() bool { return srv.hasCommand("continue") }) {
		t.Fatal("adapter did not receive continue")
	}
	if !pump(a, 5*time.Second, func() bool { return a.debugSess != nil && a.debugSess.state == debugStateRunning }) {
		t.Fatal("continue did not set running")
	}
	a.debugStop()
	if !pump(a, 5*time.Second, func() bool { return a.debugSess == nil }) {
		t.Fatal("debugStop did not clear session")
	}
	if !strings.Contains(a.toastText, "stopped") {
		t.Fatalf("stop toast = %q", a.toastText)
	}
}

func TestDebugRunMenuAndEditorDebugSubmenu(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	renderRows(a, 100, 30)
	tab := a.ActiveTab()
	a.openEditorContextMenu(tab, 5, 5)
	if a.menu == nil {
		t.Fatal("editor menu did not open")
	}
	found := false
	for _, it := range a.menu.Items {
		if it.Label == "Debug" && len(it.Submenu) > 0 {
			found = true
			labels := make([]string, 0, len(it.Submenu))
			for _, sub := range it.Submenu {
				labels = append(labels, sub.Label)
			}
			joined := strings.Join(labels, "|")
			for _, want := range []string{"Start Debugging", "Stop Debugging", "Step Over", "Step Into", "Step Out", "Configure launch.json"} {
				if !strings.Contains(joined, want) {
					t.Fatalf("Debug submenu missing %q: %s", want, joined)
				}
			}
		}
	}
	if !found {
		t.Fatal("editor context menu has no Debug submenu")
	}
	a.menu = nil

	// Run pane and row menus.
	a.showSidebarView(sidebarRun)
	a.openRunPaneMenu(10, 5)
	if a.menu == nil {
		t.Fatal("run pane menu did not open")
	}
	var labels []string
	for _, it := range a.menu.Items {
		labels = append(labels, it.Label)
	}
	joined := strings.Join(labels, "|")
	for _, want := range []string{"Start Debugging", "Stop Debugging", "Configure launch.json", "Debug Adapters", "Show Debug Output"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("run pane menu missing %q: %s", want, joined)
		}
	}
	a.menu = nil
}

func TestHoverPointerAutoDismissAndContextMenu(t *testing.T) {
	a, _ := newTestApp(t)
	now := time.Now()
	a.hover = &Hover{Lines: []string{"func f()", "docs"}, X: 10, Y: 5, Mouse: true, HideAt: now.Add(20 * time.Second)}
	a.geom.hoverRect = Rect{X: 9, Y: 4, W: 15, H: 4}
	// Pointer over the popup keeps it open.
	a.updateMouseHoverDismiss(12, 5)
	if a.hover == nil {
		t.Fatal("hover dismissed while pointer over popup")
	}
	// Pointer on anchor keeps it open.
	a.updateMouseHoverDismiss(10, 5)
	if a.hover == nil {
		t.Fatal("hover dismissed while pointer on anchor")
	}
	// Moving away dismisses.
	a.updateMouseHoverDismiss(40, 20)
	if a.hover != nil {
		t.Fatal("hover not dismissed after pointer moved away")
	}

	// Fallback expiry for terminals with no pointer-move events.
	a.hover = &Hover{Lines: []string{"doc"}, X: 3, Y: 2, Mouse: true, HideAt: now.Add(20 * time.Second)}
	a.tickHoverExpiry(now.Add(19 * time.Second))
	if a.hover == nil {
		t.Fatal("hover expired before deadline")
	}
	a.tickHoverExpiry(now.Add(21 * time.Second))
	if a.hover != nil {
		t.Fatal("hover did not expire at deadline")
	}

	// Keyboard hovers (Mouse=false) are not auto-dismissed.
	a.hover = &Hover{Lines: []string{"kbd"}, X: 3, Y: 2}
	a.updateMouseHoverDismiss(50, 20)
	a.tickHoverExpiry(now.Add(2 * time.Hour))
	if a.hover == nil {
		t.Fatal("keyboard hover should stay until dismissed")
	}

	// Hover context menu: Copy Hover Text and Close Hover.
	a.geom.hoverRect = Rect{X: 3, Y: 2, W: 8, H: 2}
	a.openHoverMenu(4, 3)
	if a.menu == nil {
		t.Fatal("hover menu did not open")
	}
	var closeItem *menuItem
	var copyItem *menuItem
	for i := range a.menu.Items {
		switch a.menu.Items[i].Label {
		case "Close Hover":
			closeItem = &a.menu.Items[i]
		case "Copy Hover Text":
			copyItem = &a.menu.Items[i]
		}
	}
	if closeItem == nil || copyItem == nil {
		t.Fatalf("hover menu items = %+v", a.menu.Items)
	}
	copyItem.Run()
	if !strings.Contains(a.clipboard, "kbd") {
		t.Fatalf("clipboard = %q", a.clipboard)
	}
	closeItem.Run()
	if a.hover != nil {
		t.Fatal("Close Hover did not clear hover")
	}
}

func TestToggleDebugAdapterFromCatalog(t *testing.T) {
	a, _ := newTestApp(t)
	a.showLanguageTools(langToolsModeDebug)
	if a.debugAdapterEnabledKey("go") {
		t.Fatal("go adapter should start disabled")
	}
	if !a.toggleDebugAdapter("delve") {
		t.Fatal("toggleDebugAdapter(delve) failed")
	}
	if !a.debugAdapterEnabledKey("go") {
		t.Fatal("go adapter not enabled in config")
	}
	rows := a.langToolsRows()
	found := false
	for _, r := range rows {
		if r.Mode == langToolsModeDebug && r.AdapterType == "go" && r.Enabled {
			found = true
		}
	}
	if !found {
		t.Fatal("debug adapter row not shown as enabled")
	}
	if !a.toggleDebugAdapter("delve") || a.debugAdapterEnabledKey("go") {
		t.Fatal("disabling go adapter failed")
	}
}
