package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

func newTestApp(t *testing.T) (*App, string) {
	t.Helper()
	t.Setenv("OEN_CONFIG_DIR", t.TempDir())
	root := t.TempDir()
	files := map[string]string{
		"main.go":            "package main\n\n// greet returns a greeting.\nfunc greet(name string) string {\n\treturn \"hi \" + name\n}\n\nfunc main() {\n\tgreet(\"world\")\n}\n",
		"internal/util.go":   "package internal\n\ntype Point struct {\n\tX int\n\tY int\n}\n",
		"README.md":          "# demo\n",
		"lua/init.lua":       "local M = {}\nreturn M\n",
		"notes/scratch.txt":  "alpha\nbeta\ngamma\ndelta\n",
		"notes/deep/todo.md": "- one\n- two\n",
	}
	for rel, body := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Default()
	cfg.LSP = map[string]string{} // keep language servers out of the UI fixture tests
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	var sysClip string
	a.clipRead = func() (string, error) { return sysClip, nil }
	a.clipWrite = func(s string) error { sysClip = s; return nil }
	now := time.Unix(1700000000, 0)
	a.now = func() time.Time {
		now = now.Add(10 * time.Millisecond)
		return now
	}
	return a, root
}

func renderRows(a *App, w, h int) []string {
	c := ui.NewCanvas(w, h)
	a.Render(c)
	rows := make([]string, h)
	for y := 0; y < h; y++ {
		rows[y] = c.RowText(y)
	}
	return rows
}

func renderCanvas(a *App, w, h int) *ui.Canvas {
	c := ui.NewCanvas(w, h)
	a.Render(c)
	return c
}

func dump(rows []string) string { return strings.Join(rows, "\n") }

func key(k tcell.Key, mod tcell.ModMask) *tcell.EventKey { return tcell.NewEventKey(k, "", mod) }

func runeKey(s string) *tcell.EventKey { return tcell.NewEventKey(tcell.KeyRune, s, tcell.ModNone) }

func TestDashboardRendersMenuAndLogo(t *testing.T) {
	a, _ := newTestApp(t)
	rows := renderRows(a, 110, 34)
	out := dump(rows)
	for _, want := range []string{"██████╗", "one-editor-new", "Find File", "Ctrl+P", "Command Palette", "Quit", "Ctrl+Q"} {
		if !strings.Contains(out, want) {
			t.Errorf("dashboard missing %q\n%s", want, out)
		}
	}
	if len(a.geom.dashItemRects) != 6 {
		t.Errorf("dash items = %d, want 6", len(a.geom.dashItemRects))
	}
}

func TestOpenFileShowsBufferlineEditorAndStatusline(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	rows := renderRows(a, 120, 30)
	out := dump(rows)
	for _, want := range []string{"main.go", "package main", "func greet", "INSERT", "Ln 1, Col 1", "go", "100%"} {
		if !strings.Contains(out, want) {
			t.Errorf("editor frame missing %q\n%s", want, out)
		}
	}
	// Hybrid numbering: cursor line 1 shows "1", the next line relative "1".
	if !strings.Contains(rows[a.geom.editorY], " 1 ") {
		t.Errorf("cursor line number missing: %q", rows[a.geom.editorY])
	}
	if !strings.Contains(rows[a.geom.editorY+2], " 2 ") {
		t.Errorf("relative line number missing on +2 row: %q", rows[a.geom.editorY+2])
	}
	// Sidebar shows workspace root and files.
	if !strings.Contains(out, "internal") || !strings.Contains(out, "README.md") {
		t.Errorf("sidebar tree missing entries\n%s", out)
	}
}

func TestTypingSavesAndMarksDirty(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "notes/scratch.txt")); err != nil {
		t.Fatal(err)
	}
	a.handleKey(key(tcell.KeyEnd, 0))
	a.handleKey(key(tcell.KeyDown, 0))
	a.handleKey(key(tcell.KeyEnd, 0))
	for _, r := range "!" {
		a.handleKey(runeKey(string(r)))
	}
	tb := a.ActiveTab()
	if got := tb.Buf.Line(1); got != "beta!" {
		t.Fatalf("line = %q", got)
	}
	rows := renderRows(a, 120, 24)
	if !strings.Contains(dump(rows[:3]), "●") {
		t.Errorf("dirty dot missing in bufferline: %q", dump(rows[:3]))
	}
	a.handleKey(key(tcell.KeyCtrlS, tcell.ModCtrl))
	if tb.Buf.Doc.Dirty {
		t.Error("buffer still dirty after save")
	}
	data, _ := os.ReadFile(filepath.Join(root, "notes", "scratch.txt"))
	if !strings.Contains(string(data), "beta!") {
		t.Errorf("saved file = %q", data)
	}
}

func TestLeaderOpensWhichKeyThenQuickOpen(t *testing.T) {
	a, root := newTestApp(t)
	_ = a.OpenPath(filepath.Join(root, "main.go"))
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	rows := renderRows(a, 120, 30)
	out := dump(rows)
	for _, want := range []string{"Ctrl+K leader", "Find File", "Explorer", "Save"} {
		if !strings.Contains(out, want) {
			t.Fatalf("which-key missing %q\n%s", want, out)
		}
	}
	a.handleKey(runeKey("f"))
	if a.palette == nil || a.palette.Kind != "files" {
		t.Fatalf("palette = %+v", a.palette)
	}
	for _, r := range "util" {
		a.handleKey(runeKey(string(r)))
	}
	rows = renderRows(a, 120, 30)
	out = dump(rows)
	if !strings.Contains(out, "util.go") || !strings.Contains(out, "Find File") {
		t.Fatalf("quick open missing filtered result\n%s", out)
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.palette != nil {
		t.Error("palette should close after selection")
	}
	tab := a.ActiveTab()
	if tab == nil || !strings.HasSuffix(tab.Buf.Doc.Path, "util.go") {
		t.Fatalf("active tab = %+v", tab)
	}
	if len(a.tabs) != 2 {
		t.Errorf("tabs = %d, want 2", len(a.tabs))
	}
}

func TestExplorerNavigateAndOpenWithKeyboard(t *testing.T) {
	a, _ := newTestApp(t)
	_ = a.OpenPath(filepath.Join(a.root, "main.go"))
	a.handleKey(key(tcell.KeyCtrlB, tcell.ModCtrl))
	if a.focus != focusExplorer {
		t.Fatal("Ctrl+B should focus the explorer")
	}
	// Move down to the first entry and open something via the tree.
	a.handleKey(key(tcell.KeyDown, 0))
	rows := renderRows(a, 120, 30)
	if !strings.Contains(dump(rows), "EXPLORER") {
		t.Errorf("mode badge should read EXPLORER\n%s", dump(rows))
	}
}

func TestCtrlNNewScratchAndCloseReturnsToDashboard(t *testing.T) {
	a, _ := newTestApp(t)
	a.handleKey(key(tcell.KeyCtrlN, tcell.ModCtrl))
	if len(a.tabs) != 1 || !strings.Contains(tabName(a.ActiveTab()), "untitled") {
		t.Fatalf("tabs = %+v", a.tabs)
	}
	a.handleKey(key(tcell.KeyCtrlW, tcell.ModCtrl))
	if len(a.tabs) != 0 {
		t.Fatalf("closing clean scratch left %d tabs", len(a.tabs))
	}
	rows := renderRows(a, 100, 30)
	if !strings.Contains(dump(rows), "Find File") {
		t.Errorf("expected dashboard after closing last tab\n%s", dump(rows))
	}
}

func TestGitRepoShowsBranchPillBadgesAndGutterMarks(t *testing.T) {
	t.Setenv("OEN_CONFIG_DIR", t.TempDir())
	root := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		full := append([]string{"-C", root, "-c", "user.name=Test", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
		cmd := exec.Command("git", full...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(root, "app.go"), []byte("package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "new.txt"), []byte("x\n"), 0644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "app.go")
	runGit("commit", "-q", "-m", "init")

	// Modify app.go: replace line 3 and append a line.
	edited := "package main\n\nfunc main() {\n\tprintln(\"hello\")\n\tprintln(\"again\")\n}\n"
	if err := os.WriteFile(filepath.Join(root, "app.go"), []byte(edited), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.LSP = map[string]string{} // keep gopls out of this git-fixture test
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	if err := a.OpenPath(filepath.Join(root, "app.go")); err != nil {
		t.Fatal(err)
	}
	rows := renderRows(a, 120, 28)
	out := dump(rows)
	if !strings.Contains(rows[27], glyphBranch+" main") {
		t.Errorf("status line missing branch pill: %q", rows[27])
	}
	// Sidebar badges: M for modified app.go, ? for untracked new.txt inside sub dir.
	sidebar := ""
	for y := 1; y < 26; y++ {
		runes := []rune(rows[y])
		sx, sw := a.geom.sidebar.X, a.geom.sidebar.W
		if sx+sw > len(runes) {
			sw = len(runes) - sx
		}
		if sw > 0 {
			sidebar += string(runes[sx:sx+sw]) + "\n"
		}
	}
	if !strings.Contains(sidebar, "M") {
		t.Errorf("sidebar missing modified badge\n%s", sidebar)
	}
	// Gutter marks: added/modified line shows the bar glyph somewhere left of text.
	found := false
	for y := 1; y < 26; y++ {
		runes := []rune(rows[y])
		gx := a.geom.editorX
		if len(runes) > gx+4 && strings.Contains(string(runes[gx:gx+4]), glyphGitBar) {
			found = true
		}
	}
	if !found {
		t.Errorf("gutter missing git change bar\n%s", out)
	}
}
