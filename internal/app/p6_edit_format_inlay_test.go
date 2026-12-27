package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/core"
)

// TestHelperAppFormatter is a tiny stdin/stdout formatter process used by the
// external formatter tests. It re-executes the test binary with
// OEN_APP_FORMATTER_HELPER=1.
func TestHelperAppFormatter(t *testing.T) {
	if os.Getenv("OEN_APP_FORMATTER_HELPER") != "1" {
		return
	}
	mode := os.Getenv("OEN_APP_FORMATTER_MODE")
	data, _ := io.ReadAll(os.Stdin)
	if marker := os.Getenv("OEN_APP_FORMATTER_MARKER"); marker != "" {
		args := os.Args[1:]
		for i, a := range args {
			if a == "--" {
				args = args[i+1:]
				break
			}
		}
		_ = os.WriteFile(marker, []byte(strings.Join(args, "|")+"\n"+string(data)), 0644)
	}
	switch mode {
	case "empty":
		fmt.Print("   \n\n")
	case "fail":
		fmt.Fprint(os.Stderr, "boom error\n")
		os.Exit(2)
	case "sleep":
		time.Sleep(2 * time.Second)
		fmt.Print("late")
	default:
		fmt.Print("EXT:" + strings.ToUpper(string(data)))
	}
	os.Exit(0)
}

func p6SingleServerConfig(t *testing.T, root, target string, extra ...string) config.Settings {
	t.Helper()
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	env := []string{
		"OEN_APP_LSP_HELPER=1",
		"OEN_APP_LSP_HELPER_NAME=p",
		"OEN_APP_LSP_HELPER_ROOT=" + root,
		"OEN_APP_LSP_HELPER_TARGET=" + target,
	}
	env = append(env, extra...)
	cfg.LSPServers = []config.LSPServerConfig{
		{
			ID:        "primary",
			Command:   os.Args[0] + " -test.run=^TestHelperAppLSPProcess$",
			Languages: []string{"go"},
			Order:     0,
			Primary:   true,
			Env:       env,
		},
	}
	return cfg
}

func p6WriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func p6OpenSingle(t *testing.T, cfg config.Settings, root, path string) (*App, *Tab) {
	t.Helper()
	a := New(nil, cfg, root)
	t.Cleanup(a.CloseLSP)
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	if !pump(a, 10*time.Second, func() bool {
		tab := a.ActiveTab()
		return tab != nil && len(a.clientsForTab(tab)) >= 1
	}) {
		t.Fatalf("language server did not start: %+v", a.lspMgr)
	}
	return a, a.ActiveTab()
}

func p6ReplaceInput(t *testing.T, a *App, text string) {
	t.Helper()
	if a.input == nil {
		t.Fatal("expected an open input prompt")
	}
	for len(a.input.Text) > 0 {
		a.handleKey(key(tcell.KeyBackspace, 0))
	}
	typeText(a, text)
}

func p6PickPaletteItem(t *testing.T, a *App, contains string) {
	t.Helper()
	if a.palette == nil {
		t.Fatal("expected an open palette")
	}
	for i, it := range a.palette.Items {
		if strings.Contains(it.Label, contains) {
			a.palette.Sel = i
			a.handleKey(key(tcell.KeyEnter, 0))
			return
		}
	}
	t.Fatalf("palette item containing %q not found in %+v", contains, a.palette.Items)
}

func TestLSPRenameAcrossOpenAndUnopenedFilesAndSaveOnRename(t *testing.T) {
	t.Run("applies to open and unopened files", func(t *testing.T) {
		root := t.TempDir()
		mainPath := filepath.Join(root, "main.go")
		otherPath := filepath.Join(root, "other.go")
		orig := "package main\n\nvar foo = 1\n"
		p6WriteFile(t, mainPath, orig)
		p6WriteFile(t, otherPath, "package main\n\nvar foo = 2\n")
		cfg := p6SingleServerConfig(t, root, "main.go")
		a, tab := p6OpenSingle(t, cfg, root, mainPath)

		tab.Buf.MoveTo(2, 4, false)
		a.renameSymbol()
		if a.input == nil || !strings.Contains(a.input.Title, "Rename") {
			t.Fatalf("rename prompt = %+v", a.input)
		}
		if got := string(a.input.Text); got != "foo" {
			t.Fatalf("rename prompt initial = %q, want foo", got)
		}
		p6ReplaceInput(t, a, "bar")
		a.handleKey(key(tcell.KeyEnter, 0))

		if !pump(a, 8*time.Second, func() bool {
			other, err := os.ReadFile(otherPath)
			return err == nil && strings.TrimSpace(string(other)) == "bar other"
		}) {
			got, _ := os.ReadFile(otherPath)
			t.Fatalf("unopened file not updated: %q", got)
		}
		if !pump(a, 3*time.Second, func() bool {
			return strings.TrimSpace(tab.Buf.Doc.Text()) == "bar target"
		}) {
			t.Fatalf("open tab not updated: %q", tab.Buf.Doc.Text())
		}
		// Without lspSaveOnRename the open tab stays dirty and the original
		// file on disk is untouched.
		if !tab.Buf.Doc.Dirty {
			t.Fatal("open tab should be dirty without saveOnRename")
		}
		disk, _ := os.ReadFile(mainPath)
		if string(disk) != orig {
			t.Fatalf("main.go disk changed without saveOnRename: %q", disk)
		}
		if !strings.Contains(a.toastText, "Renamed to bar") {
			t.Fatalf("rename toast = %q", a.toastText)
		}
	})

	t.Run("saveOnRename saves open tabs", func(t *testing.T) {
		root := t.TempDir()
		mainPath := filepath.Join(root, "main.go")
		otherPath := filepath.Join(root, "other.go")
		p6WriteFile(t, mainPath, "package main\n\nvar foo = 1\n")
		p6WriteFile(t, otherPath, "package main\n\nvar foo = 2\n")
		cfg := p6SingleServerConfig(t, root, "main.go")
		on := true
		cfg.LSPSaveOnRename = &on
		a, tab := p6OpenSingle(t, cfg, root, mainPath)

		tab.Buf.MoveTo(2, 4, false)
		a.renameSymbol()
		p6ReplaceInput(t, a, "baz")
		a.handleKey(key(tcell.KeyEnter, 0))
		if !pump(a, 8*time.Second, func() bool {
			disk, err := os.ReadFile(mainPath)
			out, oerr := os.ReadFile(otherPath)
			return err == nil && oerr == nil &&
				strings.TrimSpace(string(disk)) == "baz target" &&
				strings.TrimSpace(string(out)) == "baz other"
		}) {
			disk, _ := os.ReadFile(mainPath)
			out, _ := os.ReadFile(otherPath)
			t.Fatalf("saveOnRename failed: main=%q other=%q tab=%q dirty=%v", disk, out, tab.Buf.Doc.Text(), tab.Buf.Doc.Dirty)
		}
		if tab.Buf.Doc.Dirty {
			t.Fatal("tab should be clean after saveOnRename")
		}
	})

	t.Run("unchanged and failed rename toasts", func(t *testing.T) {
		root := t.TempDir()
		mainPath := filepath.Join(root, "main.go")
		p6WriteFile(t, mainPath, "package main\n\nvar foo = 1\n")
		cfg := p6SingleServerConfig(t, root, "main.go", "OEN_APP_LSP_HELPER_FAIL_RENAME=1")
		a, tab := p6OpenSingle(t, cfg, root, mainPath)

		tab.Buf.MoveTo(2, 4, false)
		a.renameSymbol()
		a.handleKey(key(tcell.KeyEnter, 0)) // unchanged name
		if !strings.Contains(a.toastText, "name unchanged") {
			t.Fatalf("unchanged toast = %q", a.toastText)
		}

		a.renameSymbol()
		p6ReplaceInput(t, a, "boom")
		a.handleKey(key(tcell.KeyEnter, 0))
		if !pump(a, 5*time.Second, func() bool {
			return strings.Contains(a.toastText, "Rename failed")
		}) {
			t.Fatalf("failure toast = %q", a.toastText)
		}
		if strings.TrimSpace(tab.Buf.Doc.Text()) != strings.TrimSpace("package main\n\nvar foo = 1\n") {
			t.Fatalf("buffer changed on failed rename: %q", tab.Buf.Doc.Text())
		}
	})
}

func TestLSPCodeActionsInteractiveResolveOwnershipAndSave(t *testing.T) {
	root, mainPath := writeMultiLSPFixture(t)
	command := os.Args[0] + " -test.run=^TestHelperAppLSPProcess$"
	cfg := multiLSPConfig(t, root, command, 150, false)
	a, tab := p6OpenSingle(t, cfg, root, mainPath)
	if !pump(a, 10*time.Second, func() bool { return len(a.clientsForTab(tab)) == 2 }) {
		t.Fatalf("servers = %+v", a.lspMgr)
	}
	if !pump(a, 8*time.Second, func() bool { return len(tab.Diags) == 2 }) {
		t.Fatalf("diagnostics missing: %+v", tab.Diags)
	}
	tab.Buf.MoveTo(0, 0, false)
	_ = renderCanvas(a, 120, 32)

	// Ctrl+. opens an interactive palette with per-server labels, preferred
	// actions first, and only each server's own diagnostics in context.
	a.showCodeActions()
	if !pump(a, 8*time.Second, func() bool { return a.palette != nil && a.palette.Kind == "codeactions" }) {
		t.Fatalf("code action palette did not open: %+v", a.palette)
	}
	labels := make([]string, 0, len(a.palette.Items))
	for _, it := range a.palette.Items {
		labels = append(labels, it.Label)
	}
	joined := strings.Join(labels, "\n")
	for _, want := range []string{
		"[go:primary] Quickfix",
		"[go:primary] Resolved Action",
		"[go:primary] Run Command",
		"[go:secondary] Secondary Edit",
		"[go:secondary] Shared Action",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("palette missing %q:\n%s", want, joined)
		}
	}
	if !strings.Contains(a.palette.Items[0].Label, "Quickfix") || !strings.Contains(a.palette.Items[0].Detail, "preferred") {
		t.Fatalf("preferred action not first: %+v", a.palette.Items[0])
	}
	p6PickPaletteItem(t, a, "Quickfix")
	if !pump(a, 5*time.Second, func() bool {
		return strings.HasPrefix(tab.Buf.Doc.Lines[0], "BAR")
	}) {
		t.Fatalf("quickfix edit not applied: %q", tab.Buf.Doc.Lines[0])
	}
	if !strings.Contains(a.toastText, "Applied: Quickfix") {
		t.Fatalf("quickfix toast = %q", a.toastText)
	}
	if data, err := os.ReadFile(filepath.Join(root, "codeaction-diags-p.txt")); err != nil || string(data) != "p" {
		t.Fatalf("primary code action context diagnostics = %q err=%v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "codeaction-diags-s.txt")); err != nil || string(data) != "s" {
		t.Fatalf("secondary code action context diagnostics = %q err=%v", data, err)
	}

	// codeAction/resolve fills in the edit lazily.
	_ = renderCanvas(a, 120, 32)
	tab.Buf.MoveTo(0, 0, false)
	a.showCodeActions()
	if !pump(a, 8*time.Second, func() bool { return a.palette != nil && a.palette.Kind == "codeactions" }) {
		t.Fatalf("code action palette did not reopen for resolve: cursor=%+v toast=%q", tab.Buf.Cursor, a.toastText)
	}
	p6PickPaletteItem(t, a, "Resolved Action")
	if !pump(a, 5*time.Second, func() bool {
		return strings.HasPrefix(tab.Buf.Doc.Lines[0], "RES")
	}) {
		t.Fatalf("resolved action edit not applied: %q", tab.Buf.Doc.Lines[0])
	}

	// Command actions execute workspace/executeCommand.
	_ = renderCanvas(a, 120, 32)
	tab.Buf.MoveTo(0, 0, false)
	a.showCodeActions()
	if !pump(a, 8*time.Second, func() bool { return a.palette != nil && a.palette.Kind == "codeactions" }) {
		t.Fatalf("code action palette did not open for command: toast=%q", a.toastText)
	}
	p6PickPaletteItem(t, a, "Run Command")
	cmdPath := filepath.Join(root, "helper-cmd.txt")
	if !pump(a, 5*time.Second, func() bool {
		_, err := os.Stat(cmdPath)
		return err == nil
	}) {
		t.Fatalf("executeCommand was not sent; toast=%q", a.toastText)
	}
	if !strings.Contains(a.toastText, "Applied: Run Command") {
		t.Fatalf("command toast = %q", a.toastText)
	}

	// A workspace edit from the non-primary server is rejected.
	before := tab.Buf.Doc.Lines[0]
	_ = renderCanvas(a, 120, 32)
	tab.Buf.MoveTo(0, 0, false)
	a.showCodeActions()
	if !pump(a, 8*time.Second, func() bool { return a.palette != nil && a.palette.Kind == "codeactions" }) {
		t.Fatalf("code action palette did not open for secondary edit: toast=%q", a.toastText)
	}
	p6PickPaletteItem(t, a, "Secondary Edit")
	if !pump(a, 3*time.Second, func() bool {
		return strings.Contains(a.toastText, "Ignored workspace edit from non-primary server")
	}) {
		t.Fatalf("secondary edit rejection toast = %q", a.toastText)
	}
	if tab.Buf.Doc.Lines[0] != before {
		t.Fatalf("secondary edit modified buffer: %q -> %q", before, tab.Buf.Doc.Lines[0])
	}

	// organizeImports / fixAll source actions apply primary edits only.
	tab.Buf.MoveTo(0, 0, false)
	a.organizeImports()
	if !pump(a, 5*time.Second, func() bool {
		return strings.TrimSpace(tab.Buf.Doc.Text()) == "p organized"
	}) {
		t.Fatalf("organizeImports result = %q toast=%q", tab.Buf.Doc.Text(), a.toastText)
	}
	_ = renderCanvas(a, 120, 32)
	tab.Buf.MoveTo(0, 0, false)
	a.fixAllActions()
	if !pump(a, 5*time.Second, func() bool {
		return strings.TrimSpace(tab.Buf.Doc.Text()) == "p fixed"
	}) {
		t.Fatalf("fixAll result = %q toast=%q", tab.Buf.Doc.Text(), a.toastText)
	}

	// lspCodeActionsOnSave runs source actions on save and saves their edits.
	a.cfg.LSPCodeActionsOnSave = []string{"source.organizeImports"}
	a.SaveActive()
	if !pump(a, 8*time.Second, func() bool {
		disk, err := os.ReadFile(mainPath)
		return err == nil && strings.TrimSpace(string(disk)) == "p organized"
	}) {
		disk, _ := os.ReadFile(mainPath)
		t.Fatalf("on-save code action not saved: disk=%q tab=%q toast=%q", disk, tab.Buf.Doc.Text(), a.toastText)
	}
}

func TestLSPFormattingSelectionAndFormatOnSave(t *testing.T) {
	root := t.TempDir()
	mainPath := filepath.Join(root, "main.go")
	p6WriteFile(t, mainPath, "package main\n\nfunc main() {}\n")
	cfg := p6SingleServerConfig(t, root, "main.go")
	a, tab := p6OpenSingle(t, cfg, root, mainPath)

	a.formatDocument()
	if !pump(a, 5*time.Second, func() bool {
		return strings.TrimSpace(tab.Buf.Doc.Text()) == "p formatted"
	}) {
		t.Fatalf("formatDocument result = %q toast=%q", tab.Buf.Doc.Text(), a.toastText)
	}
	if !strings.Contains(a.toastText, "Formatted main.go") {
		t.Fatalf("format toast = %q", a.toastText)
	}

	// Format Selection goes through textDocument/rangeFormatting.
	tab.Buf.SelectRange(0, 0, 0, 11)
	a.formatSelection()
	if !pump(a, 5*time.Second, func() bool {
		return strings.HasPrefix(strings.TrimSpace(tab.Buf.Doc.Text()), "p range")
	}) {
		t.Fatalf("formatSelection result = %q", tab.Buf.Doc.Text())
	}

	// formatOnSave formats and re-saves after SaveActive.
	a.cfg.FormatOnSave = true
	a.SaveActive()
	if !pump(a, 8*time.Second, func() bool {
		disk, err := os.ReadFile(mainPath)
		return err == nil && strings.TrimSpace(string(disk)) == "p formatted" &&
			strings.TrimSpace(tab.Buf.Doc.Text()) == "p formatted"
	}) {
		disk, _ := os.ReadFile(mainPath)
		t.Fatalf("formatOnSave failed: disk=%q tab=%q", disk, tab.Buf.Doc.Text())
	}
	if tab.Buf.Doc.Dirty {
		t.Fatal("tab should be clean after formatOnSave")
	}
}

func p6FormatterConfig(mode, marker string) config.FormatterConfig {
	env := []string{
		"OEN_APP_FORMATTER_HELPER=1",
		"OEN_APP_FORMATTER_MODE=" + mode,
	}
	if marker != "" {
		env = append(env, "OEN_APP_FORMATTER_MARKER="+marker)
	}
	return config.FormatterConfig{
		Extensions: []string{"go"},
		Command:    os.Args[0],
		Args: []string{
			"-test.run=^TestHelperAppFormatter$",
			"--",
			"--file={file}",
			"--dir={dir}",
			"--ws={workspace}",
		},
		Env: env,
	}
}

func p6NoLSPFormatterConfig(mode, marker string) config.Settings {
	cfg := config.Default()
	cfg.LSP = map[string]string{}
	cfg.LSPServers = nil
	cfg.Formatters = []config.FormatterConfig{p6FormatterConfig(mode, marker)}
	return cfg
}

func TestExternalFormatterSuccessArgsEmptyFailureAndTimeout(t *testing.T) {
	t.Run("success expands placeholders and returns stdin to stdout", func(t *testing.T) {
		root := t.TempDir()
		mainPath := filepath.Join(root, "main.go")
		orig := "package main\n\nfunc main() {}\n"
		p6WriteFile(t, mainPath, orig)
		marker := filepath.Join(root, "formatter-marker.txt")
		cfg := p6NoLSPFormatterConfig("upper", marker)
		a := New(nil, cfg, root)
		t.Cleanup(a.CloseLSP)
		if err := a.OpenPath(mainPath); err != nil {
			t.Fatal(err)
		}
		tab := a.ActiveTab()
		a.formatDocument()
		if !pump(a, 5*time.Second, func() bool {
			return strings.Contains(tab.Buf.Doc.Text(), "EXT:PACKAGE MAIN")
		}) {
			t.Fatalf("external format result = %q toast=%q", tab.Buf.Doc.Text(), a.toastText)
		}
		if !strings.Contains(a.toastText, "Formatted main.go (external)") {
			t.Fatalf("toast = %q", a.toastText)
		}
		data, err := os.ReadFile(marker)
		if err != nil {
			t.Fatalf("formatter marker missing: %v", err)
		}
		text := string(data)
		for _, want := range []string{
			"--file=" + filepath.Clean(mainPath),
			"--dir=" + filepath.Clean(root),
			"--ws=" + filepath.Clean(root),
			"EXT:",
		} {
			if want == "EXT:" {
				continue
			}
			if !strings.Contains(text, want) {
				t.Fatalf("marker missing %q: %q", want, text)
			}
		}
		if !strings.Contains(text, orig) {
			t.Fatalf("formatter did not receive stdin text: %q", text)
		}
		if !tab.Buf.Doc.Dirty {
			t.Fatal("external format should leave tab dirty")
		}
		disk, _ := os.ReadFile(mainPath)
		if string(disk) != orig {
			t.Fatalf("external format should not auto-save a manual format: %q", disk)
		}
	})

	t.Run("empty output is rejected", func(t *testing.T) {
		root := t.TempDir()
		mainPath := filepath.Join(root, "main.go")
		orig := "package main\n"
		p6WriteFile(t, mainPath, orig)
		a := New(nil, p6NoLSPFormatterConfig("empty", ""), root)
		t.Cleanup(a.CloseLSP)
		if err := a.OpenPath(mainPath); err != nil {
			t.Fatal(err)
		}
		tab := a.ActiveTab()
		a.formatExternal()
		if !pump(a, 5*time.Second, func() bool {
			return strings.Contains(a.toastText, "empty output")
		}) {
			t.Fatalf("empty output toast = %q", a.toastText)
		}
		if tab.Buf.Doc.Text() != orig {
			t.Fatalf("buffer changed on empty formatter output: %q", tab.Buf.Doc.Text())
		}
	})

	t.Run("external-only failure reports error without LSP fallback", func(t *testing.T) {
		root := t.TempDir()
		mainPath := filepath.Join(root, "main.go")
		orig := "package main\n"
		p6WriteFile(t, mainPath, orig)
		a := New(nil, p6NoLSPFormatterConfig("fail", ""), root)
		t.Cleanup(a.CloseLSP)
		if err := a.OpenPath(mainPath); err != nil {
			t.Fatal(err)
		}
		tab := a.ActiveTab()
		a.formatExternal()
		if !pump(a, 5*time.Second, func() bool {
			return strings.Contains(a.toastText, "Formatting failed") && strings.Contains(a.toastText, "boom error")
		}) {
			t.Fatalf("failure toast = %q", a.toastText)
		}
		if tab.Buf.Doc.Text() != orig {
			t.Fatalf("buffer changed on failed formatter: %q", tab.Buf.Doc.Text())
		}
	})

	t.Run("timeout kills the formatter and reports duration", func(t *testing.T) {
		root := t.TempDir()
		mainPath := filepath.Join(root, "main.go")
		orig := "package main\n"
		p6WriteFile(t, mainPath, orig)
		a := New(nil, p6NoLSPFormatterConfig("sleep", ""), root)
		t.Cleanup(a.CloseLSP)
		if err := a.OpenPath(mainPath); err != nil {
			t.Fatal(err)
		}
		a.formatterTimeout = 150 * time.Millisecond
		tab := a.ActiveTab()
		a.formatExternal()
		if !pump(a, 5*time.Second, func() bool {
			return strings.Contains(a.toastText, "timed out after 150ms")
		}) {
			t.Fatalf("timeout toast = %q", a.toastText)
		}
		if tab.Buf.Doc.Text() != orig {
			t.Fatalf("buffer changed on formatter timeout: %q", tab.Buf.Doc.Text())
		}
	})

	t.Run("failure without external-only falls back to LSP", func(t *testing.T) {
		root := t.TempDir()
		mainPath := filepath.Join(root, "main.go")
		p6WriteFile(t, mainPath, "package main\n\nfunc main() {}\n")
		cfg := p6SingleServerConfig(t, root, "main.go")
		cfg.Formatters = []config.FormatterConfig{p6FormatterConfig("fail", "")}
		a, tab := p6OpenSingle(t, cfg, root, mainPath)
		a.formatDocument()
		if !pump(a, 5*time.Second, func() bool {
			return strings.Contains(a.toastText, "falling back to LSP") ||
				strings.Contains(a.toastText, "Formatted main.go")
		}) {
			t.Fatalf("fallback toast never appeared: %q", a.toastText)
		}
		if !pump(a, 5*time.Second, func() bool {
			return strings.TrimSpace(tab.Buf.Doc.Text()) == "p formatted"
		}) {
			t.Fatalf("LSP fallback result = %q toast=%q", tab.Buf.Doc.Text(), a.toastText)
		}
	})
}

func TestInlayHintsOffByDefaultRenderMappingTooltipRefreshAndClose(t *testing.T) {
	root := t.TempDir()
	mainPath := filepath.Join(root, "main.go")
	p6WriteFile(t, mainPath, "package main\n\nfunc main() {\n}\n")
	cfg := p6SingleServerConfig(t, root, "main.go", "OEN_APP_LSP_HELPER_REFRESH_ON_SAVE=1")
	a, tab := p6OpenSingle(t, cfg, root, mainPath)

	// Default is off: no hints are requested or stored.
	pump(a, 300*time.Millisecond, func() bool { return false })
	if len(tab.inlayHints) != 0 {
		t.Fatalf("inlay hints enabled by default: %+v", tab.inlayHints)
	}
	tab.Buf.MoveTo(1, 0, false)
	_ = renderCanvas(a, 120, 32)
	if len(a.geom.inlayHints) != 0 || strings.Contains(dump(renderRows(a, 120, 32)), "p : int") {
		t.Fatalf("inlay hint rendered while disabled")
	}

	// Enabling requests hints and resolves their tooltip.
	a.cfg.InlayHints = true
	a.requestInlayHints(tab)
	if !pump(a, 6*time.Second, func() bool {
		return len(tab.inlayHints) == 1 &&
			strings.Contains(tab.inlayHints[0].Hint.Label, "p : int") &&
			strings.Contains(tab.inlayHints[0].Hint.Tooltip, "p hint tooltip")
	}) {
		t.Fatalf("inlay hints not resolved: %+v", tab.inlayHints)
	}

	// Render with the cursor away from the hint position.
	_ = renderCanvas(a, 120, 32)
	if len(a.geom.inlayHints) == 0 {
		t.Fatal("inlay hint hit rect missing after render")
	}
	if out := dump(renderRows(a, 120, 32)); !strings.Contains(out, "p : int") {
		t.Fatalf("inlay hint not drawn:\n%s", out)
	}
	hit := a.geom.inlayHints[0]
	x0, y0 := a.bufferScreenPos(tab, core.Pos{Line: 0, Col: 0})
	x1, _ := a.bufferScreenPos(tab, core.Pos{Line: 0, Col: 1})
	if got, want := x1-x0, 1+len("p : int "); got != want {
		t.Fatalf("bufferScreenPos width delta = %d, want %d (hint should reserve %d cells)", got, want, len("p : int "))
	}
	if pos, ok := a.bufferPosAt(tab, x1, y0); !ok || pos.Line != 0 || pos.Col != 1 {
		t.Fatalf("bufferPosAt after hint = %+v ok=%v, want 0:1", pos, ok)
	}
	if pos, ok := a.bufferPosAt(tab, x0+2, y0); !ok || pos.Line != 0 || pos.Col != 0 {
		t.Fatalf("bufferPosAt inside hint = %+v ok=%v, want 0:0", pos, ok)
	}

	// Hovering the rendered hint shows its resolved tooltip.
	a.requestHoverAt(tab, 0, 0, hit.Rect.X+1, hit.Rect.Y)
	if !pump(a, 3*time.Second, func() bool { return a.hover != nil }) {
		t.Fatal("inlay hint hover tooltip did not open")
	}
	if text := strings.Join(a.hover.Lines, "\n"); !strings.Contains(text, "p hint tooltip") {
		t.Fatalf("inlay hover = %q", text)
	}

	// Cursor avoidance: a hint at the caret position is hidden and occupies no
	// cells.
	a.hover = nil
	tab.Buf.MoveTo(0, 0, false)
	_ = renderCanvas(a, 120, 32)
	if len(a.geom.inlayHints) != 0 {
		t.Fatalf("hint at caret should be hidden: %+v", a.geom.inlayHints)
	}
	if out := dump(renderRows(a, 120, 32)); strings.Contains(out, "p : int") {
		t.Fatalf("hidden hint still drawn:\n%s", out)
	}
	xa, _ := a.bufferScreenPos(tab, core.Pos{Line: 0, Col: 0})
	xb, _ := a.bufferScreenPos(tab, core.Pos{Line: 0, Col: 1})
	if xb-xa != 1 {
		t.Fatalf("hidden hint still reserves cells: delta=%d", xb-xa)
	}

	// workspace/inlayHint/refresh on save re-requests hints.
	tab.Buf.MoveTo(1, 0, false)
	a.SaveActive()
	if !pump(a, 8*time.Second, func() bool {
		return len(tab.inlayHints) == 1 && strings.Contains(tab.inlayHints[0].Hint.Label, "refreshed")
	}) {
		t.Fatalf("inlay refresh did not update hints: %+v", tab.inlayHints)
	}

	// Closing the tab clears hints and rendered hit rects.
	a.closeActiveTab()
	if len(tab.inlayHints) != 0 {
		t.Fatalf("closed tab kept inlay hints: %+v", tab.inlayHints)
	}
	_ = renderCanvas(a, 120, 32)
	if len(a.geom.inlayHints) != 0 {
		t.Fatalf("closed tab left stale inlay hint geometry: %+v", a.geom.inlayHints)
	}
}

func TestInlayHintsByLanguageAndServerOverride(t *testing.T) {
	t.Run("per-language enable turns hints on automatically", func(t *testing.T) {
		root := t.TempDir()
		mainPath := filepath.Join(root, "main.go")
		p6WriteFile(t, mainPath, "package main\n\nfunc main() {\n}\n")
		cfg := p6SingleServerConfig(t, root, "main.go")
		cfg.InlayHints = false
		cfg.InlayHintsByLanguage = map[string]bool{"go": true}
		a, tab := p6OpenSingle(t, cfg, root, mainPath)
		if !pump(a, 5*time.Second, func() bool { return len(tab.inlayHints) == 1 }) {
			t.Fatalf("per-language inlay hints not requested: %+v", tab.inlayHints)
		}
	})

	t.Run("per-server disable beats global enable", func(t *testing.T) {
		root := t.TempDir()
		mainPath := filepath.Join(root, "main.go")
		p6WriteFile(t, mainPath, "package main\n\nfunc main() {\n}\n")
		cfg := p6SingleServerConfig(t, root, "main.go")
		cfg.InlayHints = true
		off := false
		cfg.LSPServers[0].InlayHints = &off
		a, tab := p6OpenSingle(t, cfg, root, mainPath)
		pump(a, 300*time.Millisecond, func() bool { return false })
		if len(tab.inlayHints) != 0 {
			t.Fatalf("per-server disabled inlay hints were requested: %+v", tab.inlayHints)
		}
	})
}

func TestExternalFormatterMissingAndLSPDisabled(t *testing.T) {
	t.Run("formatExternal without formatter toasts", func(t *testing.T) {
		root := t.TempDir()
		mainPath := filepath.Join(root, "main.go")
		p6WriteFile(t, mainPath, "package main\n")
		cfg := config.Default()
		cfg.LSP = map[string]string{}
		cfg.LSPServers = nil
		a := New(nil, cfg, root)
		t.Cleanup(a.CloseLSP)
		if err := a.OpenPath(mainPath); err != nil {
			t.Fatal(err)
		}
		a.formatExternal()
		if !strings.Contains(a.toastText, "No external formatter configured") {
			t.Fatalf("missing formatter toast = %q", a.toastText)
		}
	})

	t.Run("lspEnabled false skips starting servers", func(t *testing.T) {
		root := t.TempDir()
		mainPath := filepath.Join(root, "main.go")
		p6WriteFile(t, mainPath, "package main\n")
		cfg := p6SingleServerConfig(t, root, "main.go")
		off := false
		cfg.LSPEnabled = &off
		a := New(nil, cfg, root)
		t.Cleanup(a.CloseLSP)
		if err := a.OpenPath(mainPath); err != nil {
			t.Fatal(err)
		}
		pump(a, 400*time.Millisecond, func() bool { return false })
		if len(a.lspMgr.clients) != 0 || len(a.lspMgr.instances) != 0 {
			t.Fatalf("servers started while lspEnabled=false: %+v", a.lspMgr)
		}
	})
}
