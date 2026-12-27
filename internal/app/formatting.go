package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/lsp"
)

const defaultFormatterTimeout = 5 * time.Second

func (a *App) formatterTimeoutOr() time.Duration {
	if a.formatterTimeout > 0 {
		return a.formatterTimeout
	}
	return defaultFormatterTimeout
}

// formatDocument formats the whole active document (Ctrl+L E). External
// formatters run first when configured, falling back to the primary language
// server on failure (T7-15).
func (a *App) formatDocument() {
	t, ok := a.editableTab()
	if !ok {
		return
	}
	a.beginFormat(t, false, false, false)
}

// formatSelection formats the active selection through the primary language
// server (Ctrl+L S).
func (a *App) formatSelection() {
	t, ok := a.editableTab()
	if !ok {
		return
	}
	a.beginFormat(t, true, false, false)
}

// formatExternal runs only the configured external formatter (Ctrl+L F).
func (a *App) formatExternal() {
	t, ok := a.editableTab()
	if !ok {
		return
	}
	a.beginFormat(t, false, true, false)
}

// runOnSaveHooks runs lspCodeActionsOnSave followed by formatOnSave after a
// successful save.
func (a *App) runOnSaveHooks(t *Tab) {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil || t.Buf.Doc.Path == "" || t.Term != nil || t.Diff != nil || t.Merge != nil || t.ReadOnly {
		return
	}
	next := func() {
		if !a.tabOpen(t) || t.ReadOnly {
			return
		}
		if a.cfg.FormatOnSave {
			a.beginFormat(t, false, false, true)
			return
		}
		if serr := a.saveTabQuiet(t); serr != nil {
			a.logOutput(outputChannelFormatter, "error", "save after code actions failed: "+serr.Error())
			a.toast("Save failed: "+serr.Error(), toastError)
		}
	}
	if len(a.cfg.CodeActionsOnSaveKinds()) > 0 {
		a.runCodeActionsOnSave(t, next)
		return
	}
	next()
}

func (a *App) beginFormat(t *Tab, selection, externalOnly, onSave bool) {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil {
		return
	}
	path := t.Buf.Doc.Path
	lang := t.Lang
	var rng lsp.Range
	hasRange := false
	if selection {
		s, e, ok := t.Buf.SelectionRange()
		if !ok || s == e {
			a.toast("No selection to format", toastInfo)
			return
		}
		rng = tabRangeBetween(t, s, e)
		hasRange = true
	}
	fmtCfg, hasExternal := a.cfg.FormatterFor(lang, path)
	if externalOnly && !hasExternal {
		name := lang
		if name == "" {
			name = "this file"
		}
		a.toast("No external formatter configured for "+name, toastWarn)
		return
	}
	a.formatSeq++
	seq := a.formatSeq
	version := t.Buf.Doc.Version

	if hasExternal && !selection {
		text := t.Buf.Doc.Text()
		fc := fmtCfg
		go func() {
			newText, err := runExternalFormatter(a.root, path, text, fc, a.formatterTimeoutOr())
			a.Post(func() {
				if seq != a.formatSeq || !a.tabOpen(t) {
					return
				}
				a.handleExternalFormatResult(t, seq, version, fc, externalOnly, onSave, err, newText)
			})
		}()
		return
	}
	if externalOnly {
		return
	}
	a.requestLSPFormat(t, seq, version, rng, hasRange, onSave)
}

func (a *App) handleExternalFormatResult(t *Tab, seq, version int, fc config.FormatterConfig, externalOnly, onSave bool, err error, newText string) {
	label := strings.Fields(fc.Command)
	name := fc.Command
	if len(label) > 0 {
		name = label[0]
	}
	if err != nil {
		a.logOutput(outputChannelFormatter, "error", name+" failed: "+err.Error())
		if externalOnly {
			a.toast("Formatting failed: "+err.Error(), toastError)
			return
		}
		// Fall back to the primary language server when available.
		cl := a.primaryClientFor(t)
		supported := cl != nil && cl.Capabilities().Supports("formatting")
		if supported {
			a.logOutput(outputChannelLSP, "warn", "external formatter failed; falling back to LSP: "+err.Error())
			if !onSave {
				a.toast("External formatter failed; falling back to LSP", toastWarn)
			}
			a.requestLSPFormat(t, seq, version, lsp.Range{}, false, onSave)
			return
		}
		a.toast("Formatting failed: "+err.Error(), toastError)
		return
	}
	if !a.applyFormattedText(t, newText) {
		if !onSave {
			a.toast("Already formatted", toastInfo)
		}
		return
	}
	if onSave {
		if serr := a.saveTabQuiet(t); serr != nil {
			a.logOutput(outputChannelFormatter, "error", "save after format failed: "+serr.Error())
			a.toast("Save failed: "+serr.Error(), toastError)
		}
		return
	}
	a.toast("Formatted "+filepath.Base(t.Buf.Doc.Path)+" (external)", toastInfo)
}

func (a *App) requestLSPFormat(t *Tab, seq, version int, rng lsp.Range, hasRange, onSave bool) {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil {
		return
	}
	path := t.Buf.Doc.Path
	if path == "" {
		if !onSave {
			a.toast("Save the file first", toastInfo)
		}
		return
	}
	clients := a.clientsForTab(t)
	cl := a.primaryClientFor(t)
	if cl == nil {
		if !onSave {
			if len(clients) == 0 {
				a.toast("No formatter or language server for "+t.Lang, toastInfo)
			} else {
				a.toast("Primary language server for "+t.Lang+" is not running", toastWarn)
			}
		}
		return
	}
	capability := "formatting"
	if hasRange {
		capability = "rangeFormatting"
	}
	if !cl.Capabilities().Supports(capability) {
		if !onSave {
			if hasRange {
				a.toast("Format selection not supported by "+a.clientLabel(cl), toastWarn)
			} else {
				a.toast("Formatting not supported by "+a.clientLabel(cl), toastWarn)
			}
		}
		return
	}
	tabSize := t.Buf.TabSize
	if tabSize <= 0 {
		tabSize = a.cfg.TabSize
	}
	if tabSize <= 0 {
		tabSize = 4
	}
	opts := lsp.FormattingOptions{TabSize: tabSize, InsertSpaces: !t.Buf.UseTabs}
	timeout := a.formatterTimeoutOr()
	label := a.clientLabel(cl)
	isRange := hasRange
	r := rng
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		var edits []lsp.TextEdit
		var err error
		if isRange {
			edits, err = cl.RangeFormatting(ctx, path, r, opts)
		} else {
			edits, err = cl.Formatting(ctx, path, opts)
		}
		a.Post(func() {
			if seq != a.formatSeq || !a.tabOpen(t) || t.Buf.Doc.Version != version {
				return
			}
			if err != nil {
				a.logOutput(outputChannelLSP, "warn", label+" format failed: "+err.Error())
				if !onSave {
					a.toast("Formatting failed: "+err.Error(), toastError)
				}
				return
			}
			if len(edits) == 0 {
				if !onSave {
					a.toast("Already formatted", toastInfo)
				}
				return
			}
			if !a.applyTextEditsToTab(t, edits) {
				if !onSave {
					a.toast("Already formatted", toastInfo)
				}
				return
			}
			if onSave {
				if serr := a.saveTabQuiet(t); serr != nil {
					a.logOutput(outputChannelLSP, "error", "save after format failed: "+serr.Error())
					a.toast("Save failed: "+serr.Error(), toastError)
				}
				return
			}
			a.toast("Formatted "+filepath.Base(path), toastInfo)
		})
	}()
}

// applyFormattedText replaces the whole buffer with text as one undo step.
// CRLF/CR are normalized to LF and the document's own EOL/BOM settings are
// preserved. It returns false when the text is unchanged.
func (a *App) applyFormattedText(t *Tab, text string) bool {
	if t == nil || t.Buf == nil || t.Buf.Doc == nil {
		return false
	}
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	if strings.Join(t.Buf.Doc.Lines, "\n") == text {
		return false
	}
	last := len(t.Buf.Doc.Lines) - 1
	lastText := t.Buf.Line(last)
	edit := editor.Edit{
		Start: core.Pos{Line: 0, Col: 0},
		End:   core.Pos{Line: last, Col: len([]rune(lastText))},
		Text:  text,
	}
	if !t.Buf.ApplyEdits([]editor.Edit{edit}) {
		return false
	}
	a.afterEdit(t)
	return true
}

func expandFormatterArgs(args []string, file, dir, workspace string) []string {
	out := make([]string, 0, len(args))
	for _, arg := range args {
		a := strings.ReplaceAll(arg, "{file}", file)
		a = strings.ReplaceAll(a, "{dir}", dir)
		a = strings.ReplaceAll(a, "{workspace}", workspace)
		out = append(out, a)
	}
	return out
}

func runExternalFormatter(workspace, path, text string, fc config.FormatterConfig, timeout time.Duration) (string, error) {
	parts := strings.Fields(fc.Command)
	if len(parts) == 0 {
		return "", errors.New("empty formatter command")
	}
	absPath := strings.TrimSpace(path)
	if absPath != "" {
		if !filepath.IsAbs(absPath) && workspace != "" {
			absPath = filepath.Join(workspace, absPath)
		}
		if abs, err := filepath.Abs(absPath); err == nil {
			absPath = abs
		}
	}
	dir := workspace
	if absPath != "" {
		dir = filepath.Dir(absPath)
	}
	if dir == "" {
		dir, _ = os.Getwd()
	}
	args := append([]string(nil), parts[1:]...)
	args = append(args, expandFormatterArgs(fc.Args, absPath, dir, workspace)...)

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, parts[0], args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), fc.Env...)
	cmd.Stdin = strings.NewReader(text)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("timed out after %s", timeout)
	}
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if r := []rune(detail); len(r) > 300 {
			detail = string(r[:300]) + "…"
		}
		if detail != "" {
			return "", fmt.Errorf("%v: %s", err, detail)
		}
		return "", err
	}
	out := stdout.String()
	if strings.TrimSpace(out) == "" {
		return "", errors.New("formatter produced empty output")
	}
	return out, nil
}
