package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/config"
)

func appendServerEnv(cfg *config.Settings, id string, kv ...string) {
	for i := range cfg.LSPServers {
		if cfg.LSPServers[i].ID == id {
			cfg.LSPServers[i].Env = append(cfg.LSPServers[i].Env, kv...)
		}
	}
}

func replaceServerEnv(cfg *config.Settings, id, key, value string) {
	for i := range cfg.LSPServers {
		if cfg.LSPServers[i].ID != id {
			continue
		}
		env := cfg.LSPServers[i].Env[:0]
		for _, kv := range cfg.LSPServers[i].Env {
			if strings.HasPrefix(kv, key+"=") {
				continue
			}
			env = append(env, kv)
		}
		cfg.LSPServers[i].Env = append(env, key+"="+value)
	}
}

func TestDiagnosticsSquiggleProblemsHoverWorkspaceAndCloseCleanup(t *testing.T) {
	root, mainPath := writeMultiLSPFixture(t)
	orphanPath := filepath.Join(root, "orphan.go")
	if err := os.WriteFile(orphanPath, []byte("package main\n"), 0644); err != nil {
		t.Fatal(err)
	}
	command := os.Args[0] + " -test.run=^TestHelperAppLSPProcess$"
	cfg := multiLSPConfig(t, root, command, 120, false)
	appendServerEnv(&cfg, "primary", "OEN_APP_LSP_HELPER_WS=1")
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	if !pump(a, 10*time.Second, func() bool { return len(a.clientsForTab(a.ActiveTab())) == 2 }) {
		t.Fatalf("servers did not start: %+v", a.lspMgr)
	}
	tab := a.ActiveTab()
	if !pump(a, 8*time.Second, func() bool { return len(tab.Diags) == 2 }) {
		t.Fatalf("diagnostics did not merge: %+v", tab.Diags)
	}
	// Workspace diagnostics report an unopened file into the Problems list.
	if !pump(a, 8*time.Second, func() bool {
		for _, pe := range a.problemEntries() {
			if pe.AbsPath == orphanPath && strings.Contains(pe.Diag.Message, "workspace issue") {
				return true
			}
		}
		return false
	}) {
		t.Fatalf("workspace diagnostic for unopened file missing: %+v", a.problemEntries())
	}

	// Inline diagnostic range styling: the first rune is an underlined warning.
	canvas := renderCanvas(a, 120, 32)
	x := a.geom.editorX + a.geom.gutterW
	y := a.geom.editorY
	cell := canvas.Cells[y*canvas.W+x]
	if !cell.Style.HasUnderline() || cell.Style.GetForeground() != a.th.DiagWarn.GetForeground() {
		t.Fatalf("inline diagnostic style missing: ch=%q style=%v", cell.Ch, cell.Style)
	}
	// A rune past the end of the range is not marked.
	cell2 := canvas.Cells[y*canvas.W+x+1]
	if cell2.Style.HasUnderline() && cell2.Style.GetForeground() == a.th.DiagWarn.GetForeground() {
		t.Fatalf("diagnostic range over-marked column 1: style=%v", cell2.Style)
	}

	// Hover at the diagnostic position shows diagnostics *before* LSP docs in
	// provider order.
	tab.Buf.MoveTo(0, 0, false)
	_ = renderCanvas(a, 120, 32)
	a.requestHover()
	if !pump(a, 5*time.Second, func() bool { return a.hover != nil }) {
		t.Fatal("hover did not open")
	}
	hoverText := strings.Join(a.hover.Lines, "\n")
	diagP := strings.Index(hoverText, "warning [p]: p diagnostic")
	diagS := strings.Index(hoverText, "warning [s]: s diagnostic")
	docP := strings.Index(hoverText, "p hover")
	docS := strings.Index(hoverText, "s hover")
	if diagP < 0 || diagS < 0 || docP < 0 || docS < 0 {
		t.Fatalf("hover missing diagnostics or server docs: %q", hoverText)
	}
	if !(diagP < diagS && diagS < docP && docP < docS) {
		t.Fatalf("hover priority/order wrong: %q", hoverText)
	}

	// Problems panel groups by file with per-severity counts and tags
	// workspace-only entries.
	a.showPanelTab(panelProblems)
	a.focus = focusPanel
	rows := renderRows(a, 120, 32)
	dumped := dump(rows)
	for _, want := range []string{"▾ main.go", "2 warnings", "▾ orphan.go", "1 error", "(workspace)"} {
		if !strings.Contains(dumped, want) {
			t.Fatalf("Problems panel missing %q:\n%s", want, dumped)
		}
	}
	if len(a.geom.panelRowRects) != 3 {
		t.Fatalf("problem row rects = %d, want 3 (headers excluded)\n%s", len(a.geom.panelRowRects), dumped)
	}

	// Clicking the status-bar diagnostic counts opens the Problems panel.
	a.panelVisible = false
	a.focus = focusEditor
	_ = renderRows(a, 120, 32)
	if a.geom.statusDiagRect.W <= 0 {
		t.Fatal("status diagnostic rect missing")
	}
	clickAt(a, a.geom.statusDiagRect.X+1, a.geom.statusDiagRect.Y)
	if !a.panelVisible || a.panelTabKind() != panelProblems || a.focus != focusPanel {
		t.Fatalf("status diagnostic click: visible=%v kind=%d focus=%d", a.panelVisible, a.panelTabKind(), a.focus)
	}

	// Closing the open file clears its per-server diagnostics; workspace
	// diagnostics for other unopened files remain available.
	a.focus = focusEditor
	a.closeActiveTab()
	if len(tab.Diags) != 0 {
		t.Fatalf("closed tab still has diagnostics: %+v", tab.Diags)
	}
	if _, ok := a.lspDiags[filepath.Clean(mainPath)]; ok {
		t.Fatalf("closed path diagnostics not cleared: %+v", a.lspDiags)
	}
	var orphanEntry problemEntry
	foundOrphan := false
	for _, pe := range a.problemEntries() {
		if pe.AbsPath == orphanPath {
			orphanEntry = pe
			foundOrphan = true
		}
		if pe.AbsPath == filepath.Clean(mainPath) {
			t.Fatalf("closed file still in Problems: %+v", pe)
		}
	}
	if !foundOrphan {
		t.Fatal("workspace diagnostic disappeared after closing another file")
	}
	a.activateProblem(orphanEntry)
	if ct := a.ActiveTab(); ct == nil || ct.Buf == nil || filepath.Clean(ct.Buf.Doc.Path) != orphanPath {
		t.Fatalf("activating workspace problem did not open orphan.go: %+v", a.ActiveTab())
	}
}

func TestMouseHoverDelayAndDisable(t *testing.T) {
	root, mainPath := writeMultiLSPFixture(t)
	command := os.Args[0] + " -test.run=^TestHelperAppLSPProcess$"
	cfg := multiLSPConfig(t, root, command, 120, false)
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	if err := a.OpenPath(mainPath); err != nil {
		t.Fatal(err)
	}
	if !pump(a, 10*time.Second, func() bool { return len(a.clientsForTab(a.ActiveTab())) == 2 }) {
		t.Fatal("servers did not start")
	}
	tab := a.ActiveTab()
	_ = renderCanvas(a, 120, 32)
	now := time.Now()
	a.now = func() time.Time { return now }
	a.cfg.LSPHoverDelay = 80
	a.cfg.LSPHover = nil
	x := a.geom.editorX + a.geom.gutterW
	y := a.geom.editorY
	a.scheduleMouseHover(tab, x, y)
	if a.mouseHover == nil {
		t.Fatal("mouse hover was not scheduled")
	}
	a.tickMouseHover(now.Add(40 * time.Millisecond))
	if a.hover != nil {
		t.Fatal("mouse hover fired before delay elapsed")
	}
	a.tickMouseHover(now.Add(90 * time.Millisecond))
	if !pump(a, 5*time.Second, func() bool { return a.hover != nil }) {
		t.Fatal("mouse hover did not open after delay")
	}
	if h := strings.Join(a.hover.Lines, "\n"); !strings.Contains(h, "p hover") || !strings.Contains(h, "s hover") {
		t.Fatalf("mouse hover content = %q", h)
	}

	// Disabling lspHover suppresses pointer hovers and explicit hover requests.
	off := false
	a.cfg.LSPHover = &off
	a.hover = nil
	a.scheduleMouseHover(tab, x, y)
	if a.mouseHover != nil {
		t.Fatal("disabled hover should not schedule mouse hover")
	}
	a.requestHover()
	if a.hover != nil {
		t.Fatalf("disabled hover should not request hover: %+v", a.hover)
	}
}

func TestReferencesPartialFailureDedupeAndTimeout(t *testing.T) {
	root, mainPath := writeMultiLSPFixture(t)
	command := os.Args[0] + " -test.run=^TestHelperAppLSPProcess$"

	t.Run("partial failure keeps successful server results", func(t *testing.T) {
		cfg := multiLSPConfig(t, root, command, 120, false)
		appendServerEnv(&cfg, "primary", "OEN_APP_LSP_HELPER_FAIL_REFS=1")
		a := New(nil, cfg, root)
		t.Cleanup(a.CloseLSP)
		if err := a.OpenPath(mainPath); err != nil {
			t.Fatal(err)
		}
		if !pump(a, 10*time.Second, func() bool { return len(a.clientsForTab(a.ActiveTab())) == 2 }) {
			t.Fatal("servers did not start")
		}
		_ = renderCanvas(a, 120, 32)
		a.requestReferences()
		if !pump(a, 5*time.Second, func() bool { return len(a.references) == 1 }) {
			t.Fatalf("secondary references not kept: %+v toast=%q", a.references, a.toastText)
		}
		if filepath.Base(a.references[0].Path) != "targetB.go" {
			t.Fatalf("reference path = %q", a.references[0].Path)
		}
		if !strings.Contains(a.toastText, "Found 1 reference") {
			t.Fatalf("toast = %q", a.toastText)
		}
	})

	t.Run("duplicate locations deduplicated across servers", func(t *testing.T) {
		cfg := multiLSPConfig(t, root, command, 120, false)
		replaceServerEnv(&cfg, "secondary", "OEN_APP_LSP_HELPER_TARGET", "targetA.go")
		a := New(nil, cfg, root)
		t.Cleanup(a.CloseLSP)
		if err := a.OpenPath(mainPath); err != nil {
			t.Fatal(err)
		}
		if !pump(a, 10*time.Second, func() bool { return len(a.clientsForTab(a.ActiveTab())) == 2 }) {
			t.Fatal("servers did not start")
		}
		_ = renderCanvas(a, 120, 32)
		a.requestReferences()
		if !pump(a, 5*time.Second, func() bool { return len(a.references) > 0 }) {
			t.Fatalf("references empty: toast=%q", a.toastText)
		}
		pump(a, 150*time.Millisecond, func() bool { return false })
		if len(a.references) != 1 || filepath.Base(a.references[0].Path) != "targetA.go" {
			t.Fatalf("dedupe failed: %+v", a.references)
		}
	})

	t.Run("shared timeout fails cleanly", func(t *testing.T) {
		cfg := multiLSPConfig(t, root, command, 120, true)
		appendServerEnv(&cfg, "secondary", "OEN_APP_LSP_HELPER_DELAY_MS=600")
		a := New(nil, cfg, root)
		t.Cleanup(a.CloseLSP)
		a.referenceTimeout = 100 * time.Millisecond
		if err := a.OpenPath(mainPath); err != nil {
			t.Fatal(err)
		}
		if !pump(a, 10*time.Second, func() bool { return len(a.clientsForTab(a.ActiveTab())) == 2 }) {
			t.Fatal("servers did not start")
		}
		_ = renderCanvas(a, 120, 32)
		start := time.Now()
		a.requestReferences()
		if !pump(a, 2*time.Second, func() bool { return strings.Contains(a.toastText, "Find references failed") }) {
			t.Fatalf("timeout toast missing: %q", a.toastText)
		}
		if elapsed := time.Since(start); elapsed > 800*time.Millisecond {
			t.Fatalf("references timeout took %v, expected shared 100ms timeout", elapsed)
		}
		if !strings.Contains(a.toastText, "deadline exceeded") {
			t.Fatalf("timeout toast = %q", a.toastText)
		}
	})
}
