package app

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/lsp"
)

// TestHelperAppLSPProcess is a tiny stdio JSON-RPC language server used by the
// multi-server aggregation tests. The test binary re-executes itself with
// OEN_APP_LSP_HELPER=1 and the -test.run flag pointing here.
func TestHelperAppLSPProcess(t *testing.T) {
	if os.Getenv("OEN_APP_LSP_HELPER") != "1" {
		return
	}
	name := os.Getenv("OEN_APP_LSP_HELPER_NAME")
	root := os.Getenv("OEN_APP_LSP_HELPER_ROOT")
	target := os.Getenv("OEN_APP_LSP_HELPER_TARGET")
	delayMs, _ := strconv.Atoi(os.Getenv("OEN_APP_LSP_HELPER_DELAY_MS"))
	delay := time.Duration(delayMs) * time.Millisecond
	wsDiagnostics := os.Getenv("OEN_APP_LSP_HELPER_WS") == "1"
	failRefs := os.Getenv("OEN_APP_LSP_HELPER_FAIL_REFS") == "1"
	r := bufio.NewReader(os.Stdin)
	write := func(v any) {
		data, err := json.Marshal(v)
		if err != nil {
			return
		}
		fmt.Fprintf(os.Stdout, "Content-Length: %d\r\n\r\n%s", len(data), data)
	}
	respond := func(id json.RawMessage, result any) {
		write(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	}
	readMsg := func() (map[string]json.RawMessage, error) {
		length := 0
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
		buf := make([]byte, length)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(buf, &m); err != nil {
			return nil, err
		}
		return m, nil
	}
	targetPath := filepath.Join(root, target)
	for {
		m, err := readMsg()
		if err != nil {
			os.Exit(0)
		}
		var method string
		_ = json.Unmarshal(m["method"], &method)
		id := m["id"]
		if method == "exit" {
			os.Exit(0)
		}
		switch method {
		case "initialize":
			caps := map[string]any{
				"textDocumentSync":       1,
				"completionProvider":     map[string]any{"triggerCharacters": []string{"."}},
				"hoverProvider":          true,
				"definitionProvider":     true,
				"implementationProvider": true,
				"typeDefinitionProvider": true,
				"referencesProvider":     true,
				"signatureHelpProvider":  map[string]any{"triggerCharacters": []string{"(", ","}},
			}
			if wsDiagnostics {
				caps["diagnosticProvider"] = map[string]any{"workspaceDiagnostics": true, "interFileDependencies": false}
			}
			respond(id, map[string]any{
				"capabilities": caps,
				"serverInfo":   map[string]any{"name": name},
			})
		case "initialized", "$/cancelRequest":
			// notifications
		case "shutdown":
			respond(id, nil)
		case "textDocument/didOpen":
			var p struct {
				TextDocument struct {
					URI string `json:"uri"`
				} `json:"textDocument"`
			}
			_ = json.Unmarshal(m["params"], &p)
			write(map[string]any{
				"jsonrpc": "2.0",
				"method":  "textDocument/publishDiagnostics",
				"params": map[string]any{
					"uri": p.TextDocument.URI,
					"diagnostics": []any{
						map[string]any{
							"range": map[string]any{
								"start": map[string]any{"line": 0, "character": 0},
								"end":   map[string]any{"line": 0, "character": 1},
							},
							"severity": 2,
							"source":   name,
							"message":  name + " diagnostic",
						},
					},
				},
			})
		case "textDocument/didChange", "textDocument/didSave", "textDocument/didClose":
			// accepted silently
		case "textDocument/completion":
			if delay > 0 {
				time.Sleep(delay)
			}
			var items []map[string]any
			if name == "p" {
				items = []map[string]any{
					{"label": "Shared", "kind": 3, "detail": "from primary"},
					{"label": "Alpha", "kind": 6, "detail": "from primary"},
				}
			} else {
				items = []map[string]any{
					{"label": "Shared", "kind": 3, "detail": "from secondary"},
					{"label": "Beta", "kind": 3, "detail": "from secondary"},
				}
			}
			respond(id, map[string]any{"isIncomplete": false, "items": items})
		case "textDocument/hover":
			if delay > 0 {
				time.Sleep(delay)
			}
			respond(id, map[string]any{
				"contents": map[string]any{"kind": "markdown", "value": name + " hover"},
			})
		case "textDocument/definition", "textDocument/implementation", "textDocument/typeDefinition":
			if delay > 0 {
				time.Sleep(delay)
			}
			respond(id, []any{map[string]any{
				"uri": lsp.PathToURI(targetPath),
				"range": map[string]any{
					"start": map[string]any{"line": 2, "character": 1},
					"end":   map[string]any{"line": 2, "character": 5},
				},
			}})
		case "textDocument/references":
			if delay > 0 {
				time.Sleep(delay)
			}
			if failRefs {
				write(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": -32603, "message": "helper refs failed"}})
				break
			}
			respond(id, []any{map[string]any{
				"uri": lsp.PathToURI(targetPath),
				"range": map[string]any{
					"start": map[string]any{"line": 2, "character": 1},
					"end":   map[string]any{"line": 2, "character": 5},
				},
			}})
		case "workspace/diagnostic":
			if !wsDiagnostics {
				respond(id, map[string]any{"items": []any{}})
				break
			}
			respond(id, map[string]any{"items": []any{map[string]any{
				"uri":      lsp.PathToURI(filepath.Join(root, "orphan.go")),
				"kind":     "full",
				"resultId": "ws-1",
				"items": []any{map[string]any{
					"range": map[string]any{
						"start": map[string]any{"line": 0, "character": 0},
						"end":   map[string]any{"line": 0, "character": 4},
					},
					"severity": 1,
					"source":   name,
					"message":  "workspace issue",
				}},
			}}})
		case "textDocument/diagnostic":
			respond(id, map[string]any{"kind": "full", "resultId": "d1", "items": []any{}})
		case "textDocument/signatureHelp":
			if delay > 0 {
				time.Sleep(delay)
			}
			respond(id, map[string]any{
				"signatures": []any{map[string]any{
					"label":         name + "(value int)",
					"documentation": name + " signature",
					"parameters": []any{map[string]any{
						"label":         "value int",
						"documentation": "the value",
					}},
				}},
				"activeSignature": 0,
				"activeParameter": 0,
			})
		default:
			if len(id) > 0 {
				respond(id, nil)
			}
		}
	}
}

func multiLSPConfig(t *testing.T, root, command string, grace int, delayPrimary bool) config.Settings {
	t.Helper()
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	cfg.LSPProviderGracePeriod = grace
	mk := func(id string, order int, primary bool, name, target string, delay int) config.LSPServerConfig {
		env := []string{
			"OEN_APP_LSP_HELPER=1",
			"OEN_APP_LSP_HELPER_NAME=" + name,
			"OEN_APP_LSP_HELPER_ROOT=" + root,
			"OEN_APP_LSP_HELPER_TARGET=" + target,
		}
		if delay > 0 {
			env = append(env, "OEN_APP_LSP_HELPER_DELAY_MS="+strconv.Itoa(delay))
		}
		return config.LSPServerConfig{
			ID:        id,
			Command:   command,
			Languages: []string{"go"},
			Order:     order,
			Primary:   primary,
			Env:       env,
		}
	}
	primaryDelay := 0
	if delayPrimary {
		primaryDelay = 600
	}
	cfg.LSPServers = []config.LSPServerConfig{
		mk("primary", 0, true, "p", "targetA.go", primaryDelay),
		mk("secondary", 1, false, "s", "targetB.go", 0),
	}
	return cfg
}

func writeMultiLSPFixture(t *testing.T) (root, mainPath string) {
	t.Helper()
	root = t.TempDir()
	for _, name := range []string{"targetA.go", "targetB.go"} {
		body := "package main\n\nvar Target = 1\nvar Extra = 2\nvar Last = 3\n"
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	mainPath = filepath.Join(root, "main.go")
	src := "package main\n\nfunc main() {\n}\n"
	if err := os.WriteFile(mainPath, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	return root, mainPath
}

func TestMultiServerAggregationAndDiagnostics(t *testing.T) {
	root, mainPath := writeMultiLSPFixture(t)
	command := os.Args[0] + " -test.run=^TestHelperAppLSPProcess$"
	cfg := multiLSPConfig(t, root, command, 120, false)
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	if !pump(a, 10*time.Second, func() bool { return len(a.clientsForTab(a.ActiveTab())) == 2 }) {
		t.Fatalf("two servers did not start: %+v", a.lspMgr)
	}
	tab := a.ActiveTab()
	if got := a.lspIndicatorState("go"); got != "ready" {
		t.Fatalf("indicator = %q, want ready", got)
	}
	primary := a.lspMgr.instances["go"]["primary"]
	secondary := a.lspMgr.instances["go"]["secondary"]
	if primary == nil || secondary == nil {
		t.Fatalf("instances = %+v", a.lspMgr.instances)
	}

	// Per-server diagnostics merge in provider order.
	if !pump(a, 8*time.Second, func() bool {
		sources := map[string]bool{}
		for _, d := range tab.Diags {
			sources[d.Source] = true
		}
		return sources["p"] && sources["s"]
	}) {
		t.Fatalf("merged diagnostics missing: %+v", tab.Diags)
	}
	if len(tab.Diags) != 2 || tab.Diags[0].Source != "p" || tab.Diags[1].Source != "s" {
		t.Fatalf("diagnostic order = %+v", tab.Diags)
	}

	// Hover merges both servers' text.
	_ = renderCanvas(a, 120, 32)
	a.requestHover()
	if !pump(a, 5*time.Second, func() bool { return a.hover != nil }) {
		t.Fatal("merged hover did not arrive")
	}
	hoverText := strings.Join(a.hover.Lines, "\n")
	if !strings.Contains(hoverText, "p hover") || !strings.Contains(hoverText, "s hover") {
		t.Fatalf("hover not merged: %q", hoverText)
	}

	// Completion merges both servers, dedupes by label+kind and keeps each
	// item's origin client.
	a.triggerCompletion()
	if !pump(a, 5*time.Second, func() bool { return a.comp != nil && len(a.comp.Items) > 0 }) {
		t.Fatal("merged completion did not open")
	}
	labels := map[string]int{}
	for _, it := range a.comp.Items {
		labels[it.Label]++
	}
	if labels["Shared"] != 1 || labels["Alpha"] != 1 || labels["Beta"] != 1 {
		t.Fatalf("merged completion labels = %v (%+v)", labels, a.comp.Items)
	}
	if len(a.comp.lspClients) != len(a.comp.Items) {
		t.Fatalf("origin clients = %d items = %d", len(a.comp.lspClients), len(a.comp.Items))
	}
	if a.comp.lspClients[0] != primary {
		t.Fatalf("first completion item should originate from primary")
	}
	foundBetaFromSecondary := false
	for i, it := range a.comp.Items {
		if it.Label == "Beta" && a.comp.lspClients[i] == secondary {
			foundBetaFromSecondary = true
		}
	}
	if !foundBetaFromSecondary {
		t.Fatalf("Beta not attributed to secondary: %+v clients=%v", a.comp.Items, a.comp.lspClients)
	}
	a.handleKey(key(tcell.KeyEscape, tcell.ModNone))

	// Signature help tries servers in order; primary's non-empty result wins.
	_ = renderCanvas(a, 120, 32)
	a.triggerSignatureHelp(tab, "(")
	if !pump(a, 5*time.Second, func() bool { return a.sigHelp != nil && len(a.sigHelp.Signatures) > 0 }) {
		t.Fatal("signature help did not arrive")
	}
	if len(a.sigHelp.Signatures) != 1 || a.sigHelp.Signatures[0].Label != "p(value int)" {
		t.Fatalf("signature help = %+v", a.sigHelp.Signatures)
	}
	a.handleKey(key(tcell.KeyEscape, tcell.ModNone))

	// Navigation merges both servers' definitions into the picker.
	_ = renderCanvas(a, 120, 32)
	a.gotoDefinition()
	if !pump(a, 5*time.Second, func() bool { return a.locPicker != nil }) {
		t.Fatal("multi-result definition picker did not open")
	}
	if a.locPicker.Title != "Definitions" || len(a.locPicker.Items) != 2 {
		t.Fatalf("picker = %+v", a.locPicker)
	}
	if filepath.Base(a.locPicker.Items[0].Path) != "targetA.go" || filepath.Base(a.locPicker.Items[1].Path) != "targetB.go" {
		t.Fatalf("picker order = %+v", a.locPicker.Items)
	}
	rows := renderRows(a, 120, 32)
	if !strings.Contains(dump(rows), "Definitions") || !strings.Contains(dump(rows), "targetA.go") {
		t.Fatalf("picker not rendered:\n%s", dump(rows))
	}
	a.handleKey(key(tcell.KeyDown, tcell.ModNone))
	a.handleKey(key(tcell.KeyEnter, tcell.ModNone))
	if !pump(a, 3*time.Second, func() bool {
		ct := a.ActiveTab()
		return ct != nil && ct.Buf != nil && filepath.Base(ct.Buf.Doc.Path) == "targetB.go"
	}) {
		t.Fatalf("picker did not jump to targetB: %+v", a.ActiveTab())
	}

	// Edit ownership: only the primary server owns edits.
	if !a.serverOwnsEdits("go", "primary") || a.serverOwnsEdits("go", "secondary") {
		t.Fatal("serverOwnsEdits mismatch")
	}
	if !a.clientOwnsEdits(primary) || a.clientOwnsEdits(secondary) {
		t.Fatal("clientOwnsEdits mismatch")
	}
	if a.handleServerApplyEdit("go", "secondary", &lsp.WorkspaceEdit{}) {
		t.Fatal("non-primary applyEdit should be rejected")
	}

	// Retiring one server clears only its diagnostics.
	a.retireServer("go", "secondary")
	if len(tab.Diags) != 1 || tab.Diags[0].Source != "p" {
		t.Fatalf("diagnostics after retiring secondary = %+v", tab.Diags)
	}
	if got := a.lspIndicatorState("go"); got != "ready" {
		t.Fatalf("indicator after retiring secondary = %q, want ready", got)
	}

	// Reopening the tab restarts the retired server and republishes its
	// diagnostics without disturbing the primary's.
	a.lspOpen(tab)
	if !pump(a, 8*time.Second, func() bool {
		return len(a.lspMgr.instances["go"]) == 2 && len(tab.Diags) == 2
	}) {
		t.Fatalf("secondary restart failed: instances=%+v diags=%+v", a.lspMgr.instances["go"], tab.Diags)
	}
}

func TestMultiServerGracePeriodFallsBackAndDropsLatePrimary(t *testing.T) {
	root, mainPath := writeMultiLSPFixture(t)
	command := os.Args[0] + " -test.run=^TestHelperAppLSPProcess$"
	cfg := multiLSPConfig(t, root, command, 80, true)
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	if !pump(a, 10*time.Second, func() bool { return len(a.clientsForTab(a.ActiveTab())) == 2 }) {
		t.Fatal("two servers did not start")
	}
	tab := a.ActiveTab()
	_ = renderCanvas(a, 120, 32)

	// Primary is delayed 600ms; after the 80ms grace period the secondary's
	// single definition should win and jump directly.
	start := time.Now()
	a.gotoDefinition()
	if !pump(a, 2*time.Second, func() bool {
		ct := a.ActiveTab()
		return ct != nil && ct.Buf != nil && filepath.Base(ct.Buf.Doc.Path) == "targetB.go"
	}) {
		t.Fatalf("grace fallback did not jump to secondary definition")
	}
	if elapsed := time.Since(start); elapsed > 450*time.Millisecond {
		t.Fatalf("fallback took %v, expected well under primary delay", elapsed)
	}
	// Wait past the primary delay and make sure the late reply was dropped.
	time.Sleep(750 * time.Millisecond)
	pump(a, 100*time.Millisecond, func() bool { return false })
	if a.locPicker != nil {
		t.Fatalf("late primary reply opened picker: %+v", a.locPicker)
	}
	if ct := a.ActiveTab(); ct == nil || filepath.Base(ct.Buf.Doc.Path) != "targetB.go" {
		t.Fatalf("late primary reply changed active tab: %+v", a.ActiveTab())
	}

	// Signature help uses the secondary when the primary misses grace.
	tab = a.ActiveTab()
	_ = renderCanvas(a, 120, 32)
	start = time.Now()
	a.triggerSignatureHelp(tab, "(")
	if !pump(a, 2*time.Second, func() bool { return a.sigHelp != nil }) {
		t.Fatal("signature fallback did not show")
	}
	if elapsed := time.Since(start); elapsed > 450*time.Millisecond {
		t.Fatalf("signature fallback took %v", elapsed)
	}
	if a.sigHelp.Signatures[0].Label != "s(value int)" {
		t.Fatalf("signature fallback = %+v", a.sigHelp.Signatures)
	}
	a.handleKey(key(tcell.KeyEscape, tcell.ModNone))
	time.Sleep(750 * time.Millisecond)
	pump(a, 100*time.Millisecond, func() bool { return false })
	if a.sigHelp != nil {
		t.Fatalf("late primary signature help overwrote popup: %+v", a.sigHelp)
	}
}

func TestMultiServerAdditionalServerNotConfigured(t *testing.T) {
	// A dead/missing secondary must not block the primary, and the indicator
	// stays ready while any server is alive.
	root, mainPath := writeMultiLSPFixture(t)
	command := os.Args[0] + " -test.run=^TestHelperAppLSPProcess$"
	cfg := multiLSPConfig(t, root, command, 120, false)
	cfg.LSPServers = append(cfg.LSPServers, config.LSPServerConfig{
		ID:        "missing",
		Command:   "definitely-not-a-real-lsp-binary",
		Languages: []string{"go"},
		Order:     3,
		Env:       []string{"OEN_APP_LSP_HELPER=1"},
	})
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	if !pump(a, 10*time.Second, func() bool { return len(a.clientsForTab(a.ActiveTab())) == 2 }) {
		t.Fatalf("servers = %+v", a.lspMgr)
	}
	if got := a.lspIndicatorState("go"); got != "ready" {
		t.Fatalf("indicator = %q", got)
	}
}
