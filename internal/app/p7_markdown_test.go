package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
)

func TestMarkdownPreviewToggleRenderAndSelection(t *testing.T) {
	a, root := newTestApp(t)
	path := filepath.Join(root, "guide.md")
	src := strings.Join([]string{
		"# Guide Title",
		"",
		"Some **bold** and *italic* text with `code` and [link](https://example.com).",
		"",
		"> quoted line",
		"",
		"- item one",
		"- item two",
		"",
		"```go",
		"fmt.Println(\"hi\")",
		"```",
		"",
		"---",
		"",
		"| Name | Value |",
		"| --- | --- |",
		"| Alpha | 42 |",
		"",
		"<details open>",
		"<summary>More info</summary>",
		"Hidden paragraph",
		"</details>",
		"",
		"![logo](missing.png)",
		"",
	}, "\n")
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	if tb.Preview {
		t.Fatal("markdown should open in source view by default")
	}
	rows := renderRows(a, 120, 34)
	out := dump(rows)
	for _, want := range []string{"# Guide Title", "**bold**", "```go"} {
		if !strings.Contains(out, want) {
			t.Fatalf("source view missing %q\n%s", want, out)
		}
	}

	a.runCommand("markdown.togglePreview")
	if !tb.Preview {
		t.Fatal("markdown.togglePreview did not enable preview")
	}
	if strings.Join(tb.Buf.Doc.Lines, "\n") != src {
		t.Fatalf("preview modified source buffer: %q", strings.Join(tb.Buf.Doc.Lines, "\n"))
	}
	rows = renderRows(a, 120, 34)
	out = dump(rows)
	for _, want := range []string{"Guide Title", "bold", "italic", "code", "link", "quoted line", "item one", "fmt.Println", "Alpha", "▾ More info", "Hidden paragraph", "[image: logo]", "missing.png"} {
		if !strings.Contains(out, want) {
			t.Errorf("preview missing %q\n%s", want, out)
		}
	}
	for _, unwanted := range []string{"# Guide Title", "**bold**", "```go", "| --- |"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("preview leaked markdown syntax %q\n%s", unwanted, out)
		}
	}
	if !strings.Contains(dump(rows[a.geom.editorY:a.geom.editorY+a.geom.editorH]), "────") {
		t.Errorf("horizontal rule not drawn in preview viewport")
	}
	if a.geom.previewRect.W <= 0 || a.geom.previewTextX <= a.geom.previewRect.X {
		t.Errorf("preview geometry = %+v textX=%d", a.geom.previewRect, a.geom.previewTextX)
	}

	// Collapse the details block through its summary line.
	lay := a.previewLayoutFor(tb)
	sumLine, sumID := -1, -1
	for i, ln := range lay.lines {
		if ln.summaryID >= 0 {
			sumLine, sumID = i, ln.summaryID
			break
		}
	}
	if sumLine < 0 || sumID < 0 {
		t.Fatalf("details summary not found in preview layout: %+v", lay.lines)
	}
	a.togglePreviewDetail(tb, sumID)
	out = dump(renderRows(a, 120, 34))
	if strings.Contains(out, "Hidden paragraph") {
		t.Fatalf("collapsed details still shows body\n%s", out)
	}
	if !strings.Contains(out, "▸ More info") {
		t.Fatalf("collapsed summary marker missing\n%s", out)
	}
	a.togglePreviewDetail(tb, sumID)
	if !strings.Contains(dump(renderRows(a, 120, 34)), "Hidden paragraph") {
		t.Fatal("expanded details did not restore body")
	}

	// Selecting and copying in preview uses rendered text and never mutates the
	// source buffer.
	var clip string
	a.clipWrite = func(s string) error { clip = s; return nil }
	a.clipRead = func() (string, error) { return clip, nil }
	a.selectAllActive()
	a.copySelection()
	if !strings.Contains(clip, "Guide Title") || strings.Contains(clip, "**bold**") {
		t.Fatalf("preview copy = %q", clip)
	}
	before := strings.Join(tb.Buf.Doc.Lines, "\n")
	clip = "pasted"
	a.pasteClipboard()
	a.cutSelection()
	if got := strings.Join(tb.Buf.Doc.Lines, "\n"); got != before {
		t.Fatalf("preview paste/cut modified source:\n%s", got)
	}

	// Source state is preserved across toggles.
	tb.Buf.MoveTo(1, 2, false)
	cursorLine, cursorCol := tb.Buf.Cursor.Line, tb.Buf.Cursor.Col
	a.runCommand("markdown.togglePreview")
	if tb.Preview {
		t.Fatal("second toggle should return to source")
	}
	if tb.Buf.Cursor.Line != cursorLine || tb.Buf.Cursor.Col != cursorCol {
		t.Fatalf("cursor after toggling back = %d,%d want %d,%d", tb.Buf.Cursor.Line, tb.Buf.Cursor.Col, cursorLine, cursorCol)
	}

	// Unsaved edits are reflected when re-entering preview.
	tb.Buf.MoveTo(tb.Buf.LineCount()-1, 0, false)
	tb.Buf.InsertText("Fresh unsaved line")
	a.runCommand("markdown.togglePreview")
	if !strings.Contains(dump(renderRows(a, 120, 34)), "Fresh unsaved line") {
		t.Fatal("unsaved buffer edit not rendered in preview")
	}
}

func TestMarkdownPreviewKeyBindingAndRememberedState(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, "v", tcell.ModCtrl|tcell.ModShift))
	if !tb.Preview {
		t.Fatal("Ctrl+Shift+V did not toggle Markdown preview")
	}
	if a.mdViewMode != "preview" {
		t.Fatalf("mdViewMode = %q, want preview", a.mdViewMode)
	}
	// State file persisted.
	dir := os.Getenv("OEN_CONFIG_DIR")
	data, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"markdownView": "preview"`) {
		t.Fatalf("state.json missing markdownView: %s", data)
	}

	// A fresh App sharing the config directory opens Markdown in preview.
	cfg := a.cfg
	cfg.LSP = map[string]string{}
	a2 := New(nil, cfg, root)
	t.Cleanup(a2.CloseLSP)
	if err := a2.OpenPath(filepath.Join(root, "notes", "deep", "todo.md")); err != nil {
		t.Fatal(err)
	}
	if t2 := a2.ActiveTab(); t2 == nil || !t2.Preview {
		t.Fatal("new app did not restore markdown preview preference")
	}

	// Disabling markdown.rememberViewState keeps new Markdown tabs in source.
	off := false
	a.cfg.Markdown.RememberViewState = &off
	if err := a.OpenPath(filepath.Join(root, "notes", "deep", "todo.md")); err != nil {
		t.Fatal(err)
	}
	if a.ActiveTab().Preview {
		t.Fatal("rememberViewState=false should open new Markdown tabs in source")
	}

	// Search/location jumps force source without clearing the remembered
	// preference.
	a.mdViewMode = "preview"
	on := true
	a.cfg.Markdown.RememberViewState = &on
	a.openLocation("README.md", 1, 1)
	if t3 := a.ActiveTab(); t3.Preview {
		t.Fatal("location jump should reveal source view")
	}
	if a.mdViewMode != "preview" {
		t.Fatalf("location jump changed remembered mode to %q", a.mdViewMode)
	}

	// markdown.wrapWidth limits the preview column width (centered in the pane).
	longPath := filepath.Join(root, "long.md")
	if err := os.WriteFile(longPath, []byte("word word word word word word word word word word word word word word\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(longPath); err != nil {
		t.Fatal(err)
	}
	a.cfg.Markdown.WrapWidth = 24
	lt := a.ActiveTab()
	lay := a.buildPreviewLayout(lt, 80)
	if lay == nil || lay.wrapCol != 24 {
		t.Fatalf("wrapWidth layout = %+v, want wrapCol 24", lay)
	}
	if lay.offsetX < 2 {
		t.Fatalf("narrow wrap should be centered with left offset, got %d", lay.offsetX)
	}
	for _, ln := range lay.lines {
		if n := len([]rune(ln.plain)); n > 24 {
			t.Fatalf("wrapped preview line exceeds wrapWidth: %d %q", n, ln.plain)
		}
	}
}

func TestMarkdownPreviewMouseContextAndWheel(t *testing.T) {
	a, root := newTestApp(t)
	path := filepath.Join(root, "mouse.md")
	var lines []string
	lines = append(lines, "# Heading One")
	lines = append(lines, "")
	lines = append(lines, "plain text for selection here")
	lines = append(lines, "")
	lines = append(lines, "[site](https://example.com)")
	lines = append(lines, "")
	for i := 0; i < 60; i++ {
		lines = append(lines, "filler line", "")
	}
	lines = append(lines, "<details>", "<summary>Toggle me</summary>", "Inside detail", "</details>")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	a.runCommand("markdown.togglePreview")
	renderRows(a, 100, 24)
	lay := a.previewLayoutFor(tb)
	if lay == nil || len(lay.lines) < 4 {
		t.Fatalf("preview layout = %+v", lay)
	}
	r := a.geom.previewRect

	// Wheel scrolls previewTop without moving source cursor or Top.
	tb.Buf.MoveTo(2, 0, false)
	srcTop := tb.Top
	startTop := tb.previewTop
	a.handleMouse(tcell.NewEventMouse(r.X+2, r.Y+1, tcell.WheelDown, tcell.ModNone))
	if tb.previewTop <= startTop {
		t.Fatalf("wheel down did not scroll preview: %d -> %d", startTop, tb.previewTop)
	}
	if tb.Top != srcTop || tb.Buf.Cursor.Line != 2 {
		t.Fatalf("wheel changed source state: top %d->%d cursor line %d", srcTop, tb.Top, tb.Buf.Cursor.Line)
	}
	a.handleMouse(tcell.NewEventMouse(r.X+2, r.Y+1, tcell.WheelUp, tcell.ModNone))
	if tb.previewTop != startTop {
		t.Fatalf("wheel up previewTop = %d, want %d", tb.previewTop, startTop)
	}

	// Mouse drag selects rendered preview text and copies it.
	x := a.geom.previewTextX
	y := r.Y + 2 // "plain text..." line
	a.handleMouse(tcell.NewEventMouse(x, y, tcell.Button1, tcell.ModNone))
	if !a.dragging {
		t.Fatal("preview press did not start drag selection")
	}
	a.handleMouse(tcell.NewEventMouse(x+11, y, tcell.Button1, tcell.ModNone))
	var clip string
	a.clipWrite = func(s string) error { clip = s; return nil }
	a.clipRead = func() (string, error) { return clip, nil }
	a.handleMouse(tcell.NewEventMouse(x+11, y, tcell.ButtonNone, tcell.ModNone))
	a.copySelection()
	if !strings.Contains(clip, "plain text") {
		t.Fatalf("copied preview drag selection = %q", clip)
	}

	// Ctrl+click opens a link from preview.
	opened := ""
	a.openURLFunc = func(u string) error { opened = u; return nil }
	linkLine := -1
	for i, ln := range lay.lines {
		if strings.Contains(ln.plain, "site") {
			linkLine = i
			break
		}
	}
	if linkLine < 0 {
		t.Fatal("link line not in layout")
	}
	relY := linkLine - tb.previewTop
	a.handleMouse(tcell.NewEventMouse(a.geom.previewTextX+1, r.Y+relY, tcell.Button1, tcell.ModCtrl))
	if opened != "https://example.com" {
		t.Fatalf("ctrl+click opened %q, want example.com", opened)
	}

	// Right-click inside preview opens preview entries and does not move the
	// source caret.
	tb.Buf.MoveTo(2, 3, false)
	srcLine, srcCol := tb.Buf.Cursor.Line, tb.Buf.Cursor.Col
	a.handleMouse(tcell.NewEventMouse(r.X+6, r.Y+2, tcell.Button2, tcell.ModNone))
	if a.menu == nil {
		t.Fatal("right click did not open context menu")
	}
	labels := map[string]bool{}
	for _, it := range a.menu.Items {
		labels[it.Label] = true
	}
	for _, want := range []string{"Return to Markdown Source", "Copy Preview Selection", "Select All in Preview"} {
		if !labels[want] {
			t.Errorf("preview context menu missing %q: %+v", want, labels)
		}
	}
	if tb.Buf.Cursor.Line != srcLine || tb.Buf.Cursor.Col != srcCol {
		t.Fatalf("right-click in preview moved source caret from %d,%d to %d,%d", srcLine, srcCol, tb.Buf.Cursor.Line, tb.Buf.Cursor.Col)
	}
	// Invoke the "Return to Markdown Source" entry.
	for _, it := range a.menu.Items {
		if it.Label == "Return to Markdown Source" {
			it.Run()
			break
		}
	}
	if tb.Preview {
		t.Fatal("context menu return-to-source did not disable preview")
	}

	// View menu contains the preview and line-ending commands.
	a.openMenu("menu.view")
	foundPreview, foundEOL := false, false
	if a.menu != nil {
		for _, it := range a.menu.Items {
			if it.Label == "Markdown: Toggle Preview" {
				foundPreview = true
			}
			if it.Label == "Change Line Ending…" {
				foundEOL = true
			}
		}
	}
	if !foundPreview || !foundEOL {
		t.Fatalf("View menu missing entries: preview=%v eol=%v", foundPreview, foundEOL)
	}
}

func TestStatusBarLineEndingPaletteMenuAndSave(t *testing.T) {
	a, root := newTestApp(t)
	path := filepath.Join(root, "eol.md")
	orig := append([]byte{0xEF, 0xBB, 0xBF}, []byte("line one\nline two\n")...)
	if err := os.WriteFile(path, orig, 0644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(path); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	if !tb.Buf.Doc.BOM || tb.Buf.Doc.EOL != "\n" {
		t.Fatalf("opened doc BOM=%v EOL=%q", tb.Buf.Doc.BOM, tb.Buf.Doc.EOL)
	}
	rows := renderRows(a, 120, 30)
	if a.geom.statusEOLRect.W <= 0 {
		t.Fatalf("statusEOLRect not recorded: %+v\n%s", a.geom.statusEOLRect, dump(rows))
	}
	if !strings.Contains(rows[a.geom.statusEOLRect.Y], " LF ") {
		t.Fatalf("status line missing LF pill: %q", rows[a.geom.statusEOLRect.Y])
	}

	// Right-click status EOL opens the line-ending menu with radio choices.
	er := a.geom.statusEOLRect
	a.handleMouse(tcell.NewEventMouse(er.X+1, er.Y, tcell.Button2, tcell.ModNone))
	if a.menu == nil || a.menu.Title != "Line Endings" {
		t.Fatalf("EOL right-click menu = %+v", a.menu)
	}
	var sawLF, sawCRLF, sawEncoding bool
	for _, it := range a.menu.Items {
		switch {
		case it.Label == "LF" && it.Checked:
			sawLF = true
		case it.Label == "CRLF":
			sawCRLF = true
		case strings.HasPrefix(it.Label, "Encoding: UTF-8 with BOM"):
			sawEncoding = true
		}
	}
	if !sawLF || !sawCRLF || !sawEncoding {
		t.Fatalf("EOL menu items incomplete: LF=%v CRLF=%v enc=%v", sawLF, sawCRLF, sawEncoding)
	}
	a.menu = nil

	// Left-click status EOL opens the palette.
	renderRows(a, 120, 30)
	er = a.geom.statusEOLRect
	a.handleMouse(tcell.NewEventMouse(er.X+1, er.Y, tcell.Button1, tcell.ModNone))
	if a.palette == nil || a.palette.Kind != "lineending" {
		t.Fatalf("EOL click palette = %+v", a.palette)
	}
	if len(a.palette.Items) != 2 || a.palette.Items[0].Label != "LF" || a.palette.Items[1].Label != "CRLF" {
		t.Fatalf("EOL palette items = %+v", a.palette.Items)
	}
	if !strings.Contains(a.palette.Items[0].Detail, "Current") {
		t.Fatalf("current EOL not marked: %+v", a.palette.Items[0])
	}
	// Choose CRLF.
	a.palette.Items[1].Run()
	a.closePalette()
	if tb.Buf.Doc.EOL != "\r\n" {
		t.Fatalf("EOL after choosing CRLF = %q", tb.Buf.Doc.EOL)
	}
	if !tb.Buf.Doc.Dirty {
		t.Fatal("changing line endings should mark the document dirty")
	}
	if !tb.Buf.Doc.BOM {
		t.Fatal("changing line endings dropped BOM")
	}
	rows = renderRows(a, 120, 30)
	if !strings.Contains(dump(rows), " CRLF ") {
		t.Fatalf("status line missing CRLF pill\n%s", dump(rows))
	}
	if err := tb.Buf.Doc.Save(); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := append([]byte{0xEF, 0xBB, 0xBF}, []byte("line one\r\nline two\r\n")...); string(saved) != string(want) {
		t.Fatalf("saved bytes = %q, want CRLF with BOM %q", saved, want)
	}

	// Switching back to LF via the command palette entry restores LF bytes.
	a.runCommand("editor.changeLineEnding")
	if a.palette == nil || a.palette.Kind != "lineending" {
		t.Fatal("editor.changeLineEnding did not open the EOL palette")
	}
	for _, it := range a.palette.Items {
		if it.Label == "LF" {
			it.Run()
			break
		}
	}
	a.closePalette()
	if tb.Buf.Doc.EOL != "\n" {
		t.Fatalf("EOL after choosing LF = %q", tb.Buf.Doc.EOL)
	}
	if err := tb.Buf.Doc.Save(); err != nil {
		t.Fatal(err)
	}
	saved, _ = os.ReadFile(path)
	if want := append([]byte{0xEF, 0xBB, 0xBF}, []byte("line one\nline two\n")...); string(saved) != string(want) {
		t.Fatalf("saved LF bytes = %q want %q", saved, want)
	}

	// Language / indentation status menu entries open the same palette.
	renderRows(a, 120, 30)
	lr := a.geom.statusLangRect
	a.handleMouse(tcell.NewEventMouse(lr.X+1, lr.Y, tcell.Button2, tcell.ModNone))
	if a.menu == nil || a.menu.Title != "Language" {
		t.Fatalf("language menu = %+v", a.menu)
	}
	found := false
	for _, it := range a.menu.Items {
		if it.Label == "Change Line Ending…" {
			found = true
		}
	}
	if !found {
		t.Fatal("language status menu missing Change Line Ending…")
	}
}

func TestPreviewGraphicsProtocolsAndSequence(t *testing.T) {
	if got := GraphicsProtocolFromEnv(func(k string) string {
		if k == "KITTY_WINDOW_ID" {
			return "1"
		}
		return ""
	}); got != "kitty" {
		t.Fatalf("kitty env protocol = %q", got)
	}
	if got := GraphicsProtocolFromEnv(func(k string) string {
		if k == "TERM_PROGRAM" {
			return "WezTerm"
		}
		return ""
	}); got != "iterm2" {
		t.Fatalf("wezterm env protocol = %q", got)
	}
	if got := GraphicsProtocolFromEnv(func(string) string { return "" }); got != "" {
		t.Fatalf("plain env protocol = %q, want empty", got)
	}

	a, root := newTestApp(t)
	// Write a tiny 4x2 PNG.
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	f, err := os.Create(filepath.Join(root, "dot.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	mdPath := filepath.Join(root, "pic.md")
	if err := os.WriteFile(mdPath, []byte("![dot](dot.png)\n\n![remote](https://example.com/a.png)\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := a.OpenPath(mdPath); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	a.runCommand("markdown.togglePreview")

	// No graphics protocol: fallback placeholder + src path.
	a.mdGraphicsProbe = func() string { return "" }
	lay := a.buildPreviewLayout(tb, 80)
	if lay == nil || len(lay.lines) == 0 {
		t.Fatal("nil layout")
	}
	out := dump(renderRows(a, 100, 30))
	if !strings.Contains(out, "[image: dot]") || !strings.Contains(out, "dot.png") {
		t.Fatalf("image fallback missing\n%s", out)
	}
	if !strings.Contains(out, "[image: remote]") || !strings.Contains(out, "https://example.com/a.png") {
		t.Fatalf("remote image fallback missing\n%s", out)
	}

	// Kitty protocol: local image gets a graphic plan and a valid transmit
	// sequence; remote URL stays in fallback form.
	a.mdGraphicsProbe = func() string { return "kitty" }
	tb.previewCache = nil
	lay = a.buildPreviewLayout(tb, 80)
	var spec *previewGraphicSpec
	for _, ln := range lay.lines {
		if ln.graphic != nil {
			spec = ln.graphic
			break
		}
	}
	if spec == nil {
		t.Fatalf("kitty protocol did not produce a graphic spec: %+v", lay.lines)
	}
	if spec.Cols < 4 || spec.Rows < 1 || spec.Protocol != "kitty" {
		t.Fatalf("graphic spec = %+v", spec)
	}
	seq, err := buildPreviewGraphicSequence(*spec)
	if err != nil {
		t.Fatal(err)
	}
	s := string(seq)
	if !strings.Contains(s, "\x1b_Ga=T,f=100") || !strings.Contains(s, "C=1") {
		t.Fatalf("kitty transmit sequence malformed: %q", s)
	}
	// Verify embedded PNG payload decodes.
	start := strings.Index(s, "m=0;")
	start += len("m=0")
	end := strings.Index(s[start+1:], "\x1b\\")
	if start < 0 || end < 0 {
		t.Fatalf("kitty payload not delimited: %q", s)
	}
	payload := s[start+1 : start+1+end]
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		t.Fatalf("kitty base64 payload: %v", err)
	}
	if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
		t.Fatalf("kitty embedded PNG: %v", err)
	}
	out = dump(renderRows(a, 100, 30))
	if !strings.Contains(out, "[image: remote]") {
		t.Fatalf("remote image should stay fallback\n%s", out)
	}
}
