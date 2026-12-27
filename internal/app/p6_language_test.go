package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	textmate "github.com/eugenioenko/textmate-go"
	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
)

// pickLanguage filters the open language palette and accepts the item with the
// exact label.
func pickLanguage(t *testing.T, a *App, filter, label string) {
	t.Helper()
	if a.palette == nil {
		t.Fatal("no palette open")
	}
	if filter != "" {
		typeText(a, filter)
	}
	idx := -1
	for i, it := range a.palette.Items {
		if it.Label == label {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatalf("language %q not in filtered palette: %v", label, paletteLabels(a))
	}
	a.palette.Sel = idx
	a.handleKey(key(tcell.KeyEnter, 0))
}

func TestLanguageModePickerFromStatusBarAndOverridePersistence(t *testing.T) {
	a, root := newTestApp(t)
	notes := filepath.Join(root, "notes")
	p := filepath.Join(notes, "data.zzq")
	if err := os.WriteFile(p, []byte("# note\nbuild:\n  echo \"hi\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(p); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	if tb.Lang != "zzq" || tb.Syn != nil || tb.LangManual != "" {
		t.Fatalf("initial language = %q syn=%v manual=%q", tb.Lang, tb.Syn, tb.LangManual)
	}
	rows := renderRows(a, 120, 30)
	if !strings.Contains(rows[len(rows)-1], " zzq ") {
		t.Fatalf("status line missing language: %q", rows[len(rows)-1])
	}
	r := a.geom.statusLangRect
	if r.W == 0 || !r.Contains(r.X+r.W/2, r.Y) {
		t.Fatalf("status language rect = %+v", r)
	}
	wrapBefore, colBefore, brkBefore := a.cfg.WordWrapFor("unknownoverridelang")
	lspBefore := len(a.cfg.LSP)

	// Clicking the language item opens the language picker.
	clickAt(a, r.X+r.W/2, r.Y)
	if a.palette == nil || a.palette.Kind != "language" {
		t.Fatalf("status click did not open language picker: %+v", a.palette)
	}
	out := dump(renderRows(a, 120, 30))
	if !strings.Contains(strings.ToLower(out), "change language mode") {
		t.Fatalf("language picker not rendered\n%s", out)
	}
	if len(a.palette.Items) < 120 {
		t.Fatalf("language picker items = %d, want 120+", len(a.palette.Items))
	}
	if a.palette.Items[0].Label != "Auto Detect" || a.palette.Items[1].Label != "Plain Text" {
		t.Fatalf("first items = %q, %q", a.palette.Items[0].Label, a.palette.Items[1].Label)
	}
	pickLanguage(t, a, "just", "Just")
	if a.palette != nil {
		t.Fatalf("palette stayed open: %+v", a.palette)
	}
	if tb.LangManual != "just" || tb.Lang != "just" || tb.Syn == nil || tb.Syn.Scope() != "source.just" {
		t.Fatalf("after pick: manual=%q lang=%q syn=%v", tb.LangManual, tb.Lang, tb.Syn)
	}
	if !strings.Contains(a.toastText, "Language mode: Just") {
		t.Fatalf("toast = %q", a.toastText)
	}
	tb.Syn.Sync(tb.Buf.Doc.Lines, tb.Buf.Doc.Version)
	if spans := tb.Syn.Spans(0, "# note"); len(spans) == 0 || spans[0].Cat != textmate.TokenCategoryComment {
		t.Fatalf("just highlight spans = %+v", spans)
	}
	rows = renderRows(a, 120, 30)
	if !strings.Contains(rows[len(rows)-1], " just ") {
		t.Fatalf("status line did not update language: %q", rows[len(rows)-1])
	}
	// Choosing a language mode never edits LSP/wrap overrides or settings.
	if on, col, brk := a.cfg.WordWrapFor("unknownoverridelang"); on != wrapBefore || col != colBefore || brk != brkBefore {
		t.Errorf("wrap settings changed by language picker")
	}
	if len(a.cfg.LSP) != lspBefore {
		t.Errorf("LSP settings changed by language picker")
	}
	if len(a.cfg.Editor.Grammars) != 0 {
		t.Errorf("editor.grammars changed by language picker")
	}

	// Session round-trip persists the tab-level language mode.
	a.cfg.RestoreTabs = true
	a.saveSession()
	sf, ok := loadSessionFile(a.workspaceSessionKey())
	if !ok || len(sf.Groups) == 0 {
		t.Fatal("session not saved")
	}
	found := false
	for _, st := range sf.Groups[0].Tabs {
		if filepath.Clean(st.Path) == filepath.Clean(p) {
			found = true
			if st.Lang != "just" {
				t.Fatalf("session tab lang = %q, want just", st.Lang)
			}
		}
	}
	if !found {
		t.Fatalf("session missing tab %q: %+v", p, sf.Groups[0].Tabs)
	}
	cfg2 := config.Default()
	cfg2.LSP = map[string]string{}
	cfg2.RestoreTabs = true
	b := New(nil, cfg2, root)
	t.Cleanup(b.CloseLSP)
	if !b.RestoreSession() {
		t.Fatal("RestoreSession failed")
	}
	bt := b.ActiveTab()
	if bt == nil || filepath.Clean(bt.Buf.Doc.Path) != filepath.Clean(p) {
		t.Fatalf("restored tab = %+v", bt)
	}
	if bt.LangManual != "just" || bt.Lang != "just" || bt.Syn == nil || bt.Syn.Scope() != "source.just" {
		t.Fatalf("restored language = manual %q lang %q syn %v", bt.LangManual, bt.Lang, bt.Syn)
	}

	// Save As keeps the manual language even when the new extension differs.
	goPath := filepath.Join(root, "saved.go")
	if err := tb.Buf.Doc.SaveAs(goPath); err != nil {
		t.Fatal(err)
	}
	a.applyTabLanguage(tb)
	a.configureTab(tb)
	a.afterSave(tb)
	if tb.Lang != "just" || tb.LangManual != "just" || tb.Syn == nil {
		t.Fatalf("save-as lost manual language: lang=%q manual=%q syn=%v", tb.Lang, tb.LangManual, tb.Syn)
	}
	// Rename keeps the manual override as well.
	renamed := filepath.Join(root, "moved.lua")
	a.retargetTabs(goPath, renamed)
	if tb.Buf.Doc.Path != renamed || tb.Lang != "just" || tb.LangManual != "just" {
		t.Fatalf("rename lost manual language: path=%q lang=%q manual=%q", tb.Buf.Doc.Path, tb.Lang, tb.LangManual)
	}

	// An auto-detected tab follows the new name instead.
	p2 := filepath.Join(notes, "auto.zzq")
	if err := os.WriteFile(p2, []byte("x = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(p2); err != nil {
		t.Fatal(err)
	}
	t2 := a.ActiveTab()
	if t2.Lang != "zzq" || t2.Syn != nil {
		t.Fatalf("auto tab initial = %q", t2.Lang)
	}
	a.retargetTabs(p2, filepath.Join(notes, "auto.go"))
	if t2.Lang != "go" || t2.Syn == nil || t2.Syn.Scope() != "source.go" || t2.LangManual != "" {
		t.Fatalf("auto tab after rename = lang %q manual %q syn %v", t2.Lang, t2.LangManual, t2.Syn)
	}
}

func TestChangeLanguageModePlainTextAutoAndSyntaxOff(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	if tb.Lang != "go" || tb.Syn == nil {
		t.Fatalf("initial = lang %q syn %v", tb.Lang, tb.Syn)
	}
	// The command palette exposes editor.changeLanguageMode.
	var cmd *appCommand
	for _, c := range a.commandTable() {
		if c.ID == "editor.changeLanguageMode" {
			cp := c
			cmd = &cp
		}
	}
	if cmd == nil || cmd.Run == nil {
		t.Fatal("editor.changeLanguageMode command missing")
	}
	cmd.Run()
	if a.palette == nil || a.palette.Kind != "language" {
		t.Fatalf("command did not open language picker: %+v", a.palette)
	}
	pickLanguage(t, a, "Plain", "Plain Text")
	if tb.LangManual != "plaintext" || tb.Lang != "text" || tb.Syn != nil {
		t.Fatalf("plain text = manual %q lang %q syn %v", tb.LangManual, tb.Lang, tb.Syn)
	}
	if !a.cfg.SyntaxHighlightOn() {
		t.Fatal("picker changed the syntaxHighlight setting")
	}
	rows := renderRows(a, 120, 30)
	if !strings.Contains(rows[len(rows)-1], " text ") {
		t.Fatalf("status line after plain text: %q", rows[len(rows)-1])
	}

	// Auto Detect restores grammar detection from the file name.
	a.openLanguagePicker()
	pickLanguage(t, a, "Auto", "Auto Detect")
	if tb.LangManual != "" || tb.Lang != "go" || tb.Syn == nil || tb.Syn.Scope() != "source.go" {
		t.Fatalf("auto detect = manual %q lang %q syn %v", tb.LangManual, tb.Lang, tb.Syn)
	}

	// Picking a different grammar changes the highlighter for this tab only.
	a.openLanguagePicker()
	pickLanguage(t, a, "lua", "Lua")
	if tb.Lang != "lua" || tb.Syn == nil || tb.Syn.Scope() != "source.lua" {
		t.Fatalf("lua mode = lang %q syn %v", tb.Lang, tb.Syn)
	}

	// Syntax highlighting off disables the picker.
	off := false
	a.cfg.SyntaxHighlight = &off
	a.openLanguagePicker()
	if a.palette != nil {
		t.Fatal("language picker opened while syntax highlighting is off")
	}
	if !strings.Contains(a.toastText, "Syntax highlighting is off") {
		t.Fatalf("toast = %q", a.toastText)
	}
	on := true
	a.cfg.SyntaxHighlight = &on

	// No active tab: the picker declines politely.
	b, _ := newTestApp(t)
	b.openLanguagePicker()
	if b.palette != nil {
		t.Fatal("language picker opened without a tab")
	}
	if !strings.Contains(b.toastText, "Open a text file") {
		t.Fatalf("toast = %q", b.toastText)
	}
}

func TestExternalGrammarsFromWorkspaceSettings(t *testing.T) {
	a, root := newTestApp(t)
	gdir := filepath.Join(root, "grammars")
	if err := os.MkdirAll(gdir, 0o755); err != nil {
		t.Fatal(err)
	}
	demo := `{
  "name": "Demo",
  "scopeName": "source.demo",
  "fileTypes": ["demox"],
  "patterns": [{"name": "keyword.control.demo", "match": "\\bwidget\\b"}]
}`
	if err := os.WriteFile(filepath.Join(gdir, "demo.tmLanguage.json"), []byte(demo), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gdir, "bad.tmLanguage.json"), []byte(`{"bad": `), 0o644); err != nil {
		t.Fatal(err)
	}
	ws := `{
  "editor": {
    "grammars": [
      {"path": "grammars/demo.tmLanguage.json", "language": "demo"},
      {"path": "grammars/bad.tmLanguage.json", "language": "bad"},
      {"path": "grammars/missing.tmLanguage.json", "language": "missing"}
    ]
  }
}`
	if err := os.MkdirAll(filepath.Join(root, ".oen"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".oen", "settings.json"), []byte(ws), 0o644); err != nil {
		t.Fatal(err)
	}
	a.reloadSettings()
	// Missing/invalid grammars are reported on the Output "syntax" channel.
	lines := a.outputStore().Channel(outputChannelSyntax)
	if len(lines) < 2 {
		t.Fatalf("syntax output lines = %+v", lines)
	}
	joined := ""
	for _, ln := range lines {
		joined += ln.Text + "\n"
	}
	for _, frag := range []string{"bad.tmLanguage.json", "missing.tmLanguage.json", "invalid grammar", "cannot read file"} {
		if !strings.Contains(joined, frag) {
			t.Errorf("syntax channel missing %q:\n%s", frag, joined)
		}
	}

	// The external grammar is detected from its fileTypes and highlights.
	p := filepath.Join(root, "note.demox")
	if err := os.WriteFile(p, []byte("widget value\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(p); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	if tb.Lang != "demo" || tb.Syn == nil || tb.Syn.Scope() != "source.demo" {
		t.Fatalf("demo tab = lang %q syn %v", tb.Lang, tb.Syn)
	}
	tb.Syn.Sync(tb.Buf.Doc.Lines, tb.Buf.Doc.Version)
	if spans := tb.Syn.Spans(0, "widget value"); len(spans) == 0 || spans[0].Cat != textmate.TokenCategoryKeyword {
		t.Fatalf("demo spans = %+v", spans)
	}

	// The picker lists the external grammar with an "external" hint.
	a.openLanguagePicker()
	foundExt := false
	for _, it := range a.palette.Items {
		if it.Label == "Demo" && strings.Contains(it.Detail, "external") {
			foundExt = true
		}
	}
	a.closePalette()
	if !foundExt {
		t.Fatalf("external grammar missing from picker: %v", paletteLabels(a))
	}

	// Reloading settings after removing grammars falls back to auto detection;
	// a manual override on the tab survives the registry rebuild.
	tb.LangManual = "lua"
	a.applyTabLanguage(tb)
	if err := os.Remove(filepath.Join(root, ".oen", "settings.json")); err != nil {
		t.Fatal(err)
	}
	a.reloadSettings()
	if tb.Lang != "lua" || tb.Syn == nil || tb.Syn.Scope() != "source.lua" {
		t.Fatalf("manual override lost on reload: lang %q syn %v", tb.Lang, tb.Syn)
	}
	tb.LangManual = ""
	a.refreshAllTabLanguages()
	// Without the external grammar the extension is unknown: the language id
	// falls back to the extension and no highlighter is attached.
	if tb.Lang != "demox" || tb.Syn != nil {
		t.Fatalf("fallback = lang %q syn %v, want demox with no grammar", tb.Lang, tb.Syn)
	}
}

func TestStatusBarLSPIndicatorOpensOutput(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "notes", "scratch.txt")); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	if tb.Lang != "txt" {
		t.Fatalf("scratch lang = %q", tb.Lang)
	}
	// Without a configured server there is no indicator.
	renderRows(a, 120, 30)
	if a.geom.statusLSPRect.W != 0 || a.lspIndicatorState("txt") != "" {
		t.Fatalf("unexpected LSP indicator without server: %+v state=%q", a.geom.statusLSPRect, a.lspIndicatorState("txt"))
	}

	// A configured server that has not answered yet renders the "starting"
	// indicator; clicking it opens Output on the lsp channel.
	a.cfg.LSP["txt"] = "fake-language-server"
	a.lspMgr.ensure()
	a.logOutput(outputChannelSyntax, "info", "syntax line")
	a.logOutput(outputChannelLSP, "warn", "[txt] waiting")
	rows := renderRows(a, 120, 30)
	status := rows[len(rows)-1]
	if !strings.Contains(status, "LSP\u2026") {
		t.Fatalf("status missing starting LSP indicator: %q", status)
	}
	r := a.geom.statusLSPRect
	if r.W == 0 || !r.Contains(r.X+r.W/2, r.Y) {
		t.Fatalf("statusLSPRect = %+v", r)
	}
	clickAt(a, r.X+r.W/2, r.Y)
	if !a.panelVisible || a.panelTab != a.panelIndexForKind(panelOutput) {
		t.Fatalf("click did not open Output panel: visible=%v tab=%d", a.panelVisible, a.panelTab)
	}
	if got := a.panelChannelName(); got != outputChannelLSP {
		t.Fatalf("selected output channel = %q, want lsp", got)
	}

	// Failed servers render the warning indicator.
	a.lspMgr.failed["txt"] = true
	rows = renderRows(a, 120, 30)
	status = rows[len(rows)-1]
	if !strings.Contains(status, "LSP !") {
		t.Fatalf("status missing failed LSP indicator: %q", status)
	}
	if st := a.lspIndicatorState("txt"); st != "failed" {
		t.Fatalf("indicator state = %q, want failed", st)
	}
}
