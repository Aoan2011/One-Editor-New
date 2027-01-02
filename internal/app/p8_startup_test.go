package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

func TestRightClickUsesSecondaryButtonNotMiddle(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	renderRows(a, 120, 30)
	tab := a.ActiveTab()
	ex, ey := a.bufferScreenPos(tab, core.Pos{Line: 3, Col: 4})
	// tcell Button3 is the middle button: it must not open a context menu.
	a.handleMouse(tcell.NewEventMouse(ex, ey, tcell.Button3, tcell.ModNone))
	if a.menu != nil {
		t.Fatalf("middle button opened a menu: %+v", a.menu.Title)
	}
	// tcell Button2 is the right/secondary button: it opens the editor menu.
	a.handleMouse(tcell.NewEventMouse(ex, ey, tcell.Button2, tcell.ModNone))
	if a.menu == nil {
		t.Fatal("right button did not open the editor context menu")
	}
	a.menu = nil

	// Hover popup follows the same gating.
	a.hover = &Hover{Lines: []string{"docs"}, X: 4, Y: 4, Mouse: true}
	a.geom.hoverRect = Rect{X: 3, Y: 3, W: 10, H: 3}
	a.handleMouse(tcell.NewEventMouse(5, 4, tcell.Button3, tcell.ModNone))
	if a.menu != nil {
		t.Fatal("middle button opened the hover context menu")
	}
	a.handleMouse(tcell.NewEventMouse(5, 4, tcell.Button2, tcell.ModNone))
	if a.menu == nil {
		t.Fatal("right button did not open the hover context menu")
	}
}

func TestStartupProgressStagesRenderAndHUD(t *testing.T) {
	cfg := config.Default()
	p := NewStartupProgress(nil, cfg, "/tmp/demo")
	if got := p.index("syntax"); got != 0 || !p.stages[got].Priority {
		t.Fatalf("syntax stage should be first and priority: idx=%d stages=%+v", got, p.stages)
	}
	p.Start("theme")
	p.Done("theme")
	p.Start("syntax")
	p.Done("syntax")
	if p.stages[0].state != startupStageDone || p.stages[1].state != startupStageDone {
		t.Fatalf("stage states = %+v", p.stages)
	}
	p.Start("workspace")
	c := ui.NewCanvas(96, 32)
	p.Render(c)
	out := ""
	for y := 0; y < c.H; y++ {
		out += c.RowText(y) + "\n"
	}
	for _, want := range []string{"OEN", "LAUNCH SEQUENCE", "SYNTAX FIRST", "Syntax highlighting", "Theme & layout", "Workspace & session", "█"} {
		if !strings.Contains(out, want) {
			t.Errorf("startup splash missing %q\n%s", want, out)
		}
	}
	if !strings.Contains(out, "✓") {
		t.Errorf("completed stages should show check marks\n%s", out)
	}
	if !strings.Contains(out, "loading…") {
		t.Errorf("active stage should show loading hint\n%s", out)
	}
	// Compact rendering for small terminals still shows active stage + bar.
	small := ui.NewCanvas(30, 8)
	p.Render(small)
	smallOut := ""
	for y := 0; y < small.H; y++ {
		smallOut += small.RowText(y) + "\n"
	}
	if !strings.Contains(smallOut, "Workspace & session") || !strings.Contains(smallOut, "█") && !strings.Contains(smallOut, "░") {
		t.Fatalf("compact startup splash = %q", smallOut)
	}

	p.BeginBackground()
	p.BackgroundStart("explorer")
	if pend := p.BackgroundPending(); pend != 3 {
		t.Fatalf("background pending = %d, want 3", pend)
	}
	text, active, pending := p.HUD()
	if !pending || !strings.Contains(text, "Workspace explorer") || active != "Workspace explorer" {
		t.Fatalf("HUD = %q active=%q pending=%v", text, active, pending)
	}
	p.BackgroundDone("explorer")
	p.BackgroundStart("scm")
	p.BackgroundDone("scm")
	if p.BackgroundPending() != 1 {
		t.Fatalf("pending after two stages = %d", p.BackgroundPending())
	}
	p.BackgroundStart("plugins")
	p.BackgroundDone("plugins")
	if p.BackgroundPending() != 0 || !p.BackgroundComplete() {
		t.Fatalf("background should be complete: pending=%d complete=%v", p.BackgroundPending(), p.BackgroundComplete())
	}
	if _, _, pending := p.HUD(); pending {
		t.Fatal("HUD should hide after background completes")
	}
}

func TestFastStartupPrioritizesSyntaxAndLoadsHeavyWorkOffFrame(t *testing.T) {
	t.Setenv("OEN_CONFIG_DIR", t.TempDir())
	root := t.TempDir()
	writeTestFile(t, root, "main.go", "package main\n\nfunc main() { println(\"hi\") }\n")
	writeTestFile(t, root, "pkg/util.go", "package pkg\n\nfunc Add(a, b int) int { return a + b }\n")
	writeTestFile(t, root, "README.md", "# demo\n")
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	p := NewStartupProgress(nil, cfg, root)
	a := NewWithOptions(nil, cfg, root, Options{FastStartup: true, Startup: p})
	defer a.CloseLSP()
	a.now = time.Now

	// Syntax registry is ready synchronously, before plugins/tree/SCM.
	if a.syntaxReg == nil || a.syntaxReg.ForPath("main.go") == nil {
		t.Fatal("syntax registry/highlighter not ready after fast constructor")
	}
	if p.stages[p.index("syntax")].state != startupStageDone || p.stages[p.index("state")].state != startupStageDone {
		t.Fatalf("foreground startup stages not done: %+v", p.stages)
	}
	// Heavy work is deferred: tree is not scanned yet and plugins not refreshed.
	if a.filesLoaded || len(a.tree) != 0 {
		t.Fatalf("expected deferred tree, filesLoaded=%v rows=%d", a.filesLoaded, len(a.tree))
	}
	if a.plugins == nil {
		t.Fatal("plugin manager object should exist during fast startup")
	}

	// Opening a file paints highlighted content immediately on the first frame.
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	tab := a.ActiveTab()
	if tab == nil || tab.Syn == nil || tab.Lang != "go" {
		t.Fatalf("opened tab should have syntax highlighter: %+v", tab)
	}
	rows := renderRows(a, 120, 30)
	out := dump(rows)
	if !strings.Contains(out, "package main") || !strings.Contains(out, "func main") {
		t.Fatalf("first frame missing highlighted source:\n%s", out)
	}
	// Opening/revealing a file during fast startup must not kick off a
	// synchronous workspace walk; the tree stays empty until the deferred
	// snapshot arrives.
	if a.filesLoaded || len(a.tree) != 0 || len(a.rootsTree) != 0 {
		t.Fatalf("OpenPath walked the workspace synchronously: loaded=%v rows=%d roots=%d", a.filesLoaded, len(a.tree), len(a.rootsTree))
	}
	if !a.expanded[""] {
		t.Fatalf("fast reveal should pre-expand the workspace root for the snapshot: %v", a.expanded)
	}
	// Splash is released before Run; background phases still count as pending.
	p.Start("workspace")
	p.Done("workspace")
	p.ReleaseScreen()
	a.startDeferredStartup()
	if !pump(a, 10*time.Second, func() bool {
		return p.BackgroundComplete() && len(a.tree) > 0 && a.restoredPanelDone
	}) {
		t.Fatalf("deferred startup did not finish: pending=%d tree=%d restored=%v", p.BackgroundPending(), len(a.tree), a.restoredPanelDone)
	}
	foundMain, foundUtil := false, false
	for _, f := range a.files {
		if f == "main.go" {
			foundMain = true
		}
		if f == "pkg/util.go" {
			foundUtil = true
		}
	}
	if !foundMain || !foundUtil {
		t.Fatalf("deferred tree missing files: main=%v util=%v files=%v", foundMain, foundUtil, a.files)
	}
	if len(a.tree) == 0 || a.tree[a.treeSel].Node.Rel != "main.go" {
		t.Fatalf("snapshot should honour expanded ancestors and select active file: sel=%d rows=%d", a.treeSel, len(a.tree))
	}
	if p.BackgroundPending() != 0 {
		t.Fatalf("background stages still pending: %d", p.BackgroundPending())
	}
	// Status bar no longer shows the startup pill after completion.
	rows = renderRows(a, 120, 30)
	if status := rows[len(rows)-1]; strings.Contains(status, "Finishing") || strings.Contains(status, "Workspace explorer") {
		t.Fatalf("status still shows startup HUD: %q", status)
	}
}

func TestFastStartupMissingLSPServerLookupIsAsync(t *testing.T) {
	t.Setenv("OEN_CONFIG_DIR", t.TempDir())
	root := t.TempDir()
	writeTestFile(t, root, "main.go", "package main\n\nfunc main() {}\n")
	cfg := config.Default()
	cfg.LSPServers = nil
	// Use an absolute nonexistent path so LookPath fails immediately instead of
	// scanning every PATH entry (which is slow and machine-dependent on Windows).
	cfg.LSP = map[string]string{"go": filepath.Join(t.TempDir(), "no-such-oen-lsp.exe")}
	a := NewWithOptions(nil, cfg, root, Options{FastStartup: true})
	defer a.CloseLSP()
	start := time.Now()
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	// Missing-binary PATH scanning is hundreds of milliseconds on Windows;
	// open must return without waiting for it.
	if elapsed > 500*time.Millisecond {
		t.Fatalf("OpenPath blocked on LSP LookPath: %v", elapsed)
	}
	if !pump(a, 10*time.Second, func() bool {
		return a.lspIndicatorState("go") == "failed" && strings.Contains(a.toastText, "not found")
	}) {
		t.Fatalf("missing server was not reported asynchronously: toast=%q state=%q", a.toastText, a.lspIndicatorState("go"))
	}
}

func TestColdStartupSingleFileFirstFrameBudget(t *testing.T) {
	t.Setenv("OEN_CONFIG_DIR", t.TempDir())
	root := t.TempDir()
	var src strings.Builder
	src.WriteString("package main\n\nimport \"fmt\"\n\n")
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&src, "func f%d(x int) int { return x + %d }\n", i, i)
	}
	src.WriteString("\nfunc main() { fmt.Println(f1(2)) }\n")
	writeTestFile(t, root, "main.go", src.String())
	for i := 0; i < 120; i++ {
		writeTestFile(t, root, fmt.Sprintf("pkg/f%03d.go", i), "package pkg\n")
	}
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	start := time.Now()
	progress := NewStartupProgress(nil, cfg, root)
	a := NewWithOptions(nil, cfg, root, Options{FastStartup: true, Startup: progress})
	defer a.CloseLSP()
	defer a.ClosePlugins()
	progress.Start("workspace")
	a.SetSingleFileFiles([]string{filepath.Join(root, "main.go")})
	if err := a.OpenFileAt(filepath.Join(root, "main.go"), 0, 0); err != nil {
		t.Fatal(err)
	}
	progress.Done("workspace")
	progress.ReleaseScreen()
	c := ui.NewCanvas(120, 36)
	a.Render(c)
	elapsed := time.Since(start)
	if elapsed > 500*time.Millisecond {
		t.Fatalf("cold startup to first frame took %v, budget is 500ms", elapsed)
	}
	if a.filesLoaded || len(a.rootsTree) != 0 {
		t.Fatalf("single-file startup scanned workspace synchronously: loaded=%v roots=%d", a.filesLoaded, len(a.rootsTree))
	}
	tab := a.ActiveTab()
	if tab == nil || tab.Lang != "go" || tab.Syn == nil {
		t.Fatalf("syntax layer not ready for first frame: %+v", tab)
	}
}

func writeTestFile(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
