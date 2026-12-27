package app

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/fileicons"
)

func isPathCompletionRune(ev *tcell.EventKey) bool {
	if ev.Key() != tcell.KeyRune || ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt) != 0 {
		return false
	}
	s := ev.Str()
	if s == "" {
		return false
	}
	for _, r := range s {
		if !isPathRune(r) {
			return false
		}
	}
	return true
}

func isPathRune(r rune) bool {
	switch r {
	case '/', '\\', '.', '~', ':', '-', '_', '@', '+':
		return true
	}
	return isIdentRune(r)
}

// pathTokenStart returns the rune column where the path-like token ending at
// col begins.
func pathTokenStart(line []rune, col int) int {
	if col > len(line) {
		col = len(line)
	}
	start := col
	for start > 0 && isPathRune(line[start-1]) {
		start--
	}
	return start
}

// pathTokenAt returns the token text immediately before col.
func pathTokenAt(line []rune, col int) string {
	start := pathTokenStart(line, col)
	if start >= len(line) && start > 0 {
		// col may be past the end of line; clamp.
		line = line[:start]
	}
	if col > len(line) {
		col = len(line)
	}
	if start < 0 || col < start {
		return ""
	}
	return string(line[start:col])
}

// isPathLikeToken reports whether tok looks like a filesystem path prefix
// (./ ../ ~/ absolute or drive-rooted) rather than arbitrary code.
func isPathLikeToken(tok string) bool {
	if !strings.ContainsAny(tok, "/\\") {
		return false
	}
	if strings.HasPrefix(tok, "./") || strings.HasPrefix(tok, "../") ||
		strings.HasPrefix(tok, "/") || strings.HasPrefix(tok, "~/") || strings.HasPrefix(tok, `~\`) {
		return true
	}
	if len(tok) >= 3 && tok[1] == ':' {
		c := tok[0]
		return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	}
	return false
}

// maybePathCompletion opens the completion popup with directory entries when
// the user is typing a filesystem path. It returns true when it opened one.
func (a *App) maybePathCompletion(t *Tab) bool {
	if t == nil || t.Buf == nil || t.Term != nil || t.suppressAuto {
		return false
	}
	if a.ActiveTab() != t || a.focus != focusEditor || a.palette != nil || a.input != nil ||
		a.whichKey != nil || a.findBar != nil || a.menu != nil {
		return false
	}
	if !a.cfg.Autocomplete.PathCompletionOn() {
		return false
	}
	cur := t.Buf.Cursor
	line := []rune(t.Buf.Line(cur.Line))
	tok := pathTokenAt(line, cur.Col)
	if !isPathLikeToken(tok) {
		return false
	}
	items, ok := a.pathCandidates(t, tok)
	if !ok || len(items) == 0 {
		return false
	}
	comp := &Completion{
		Items:     items,
		all:       items,
		pathMode:  true,
		pathToken: tok,
		tab:       t,
	}
	comp.updateAnchor(t, a)
	a.comp = comp
	a.hover = nil
	return true
}

// pathCandidates lists entries under the directory portion of tok. Each item's
// InsertText is the full token replacement.
func (a *App) pathCandidates(t *Tab, tok string) ([]CompletionItem, bool) {
	idx := strings.LastIndexAny(tok, "/\\")
	if idx < 0 {
		return nil, false
	}
	prefix := tok[:idx+1]
	base := tok[idx+1:]
	dir := resolveCompletionDir(t, a.root, prefix)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, false
	}
	sep := "/"
	if strings.Contains(prefix, `\`) {
		sep = `\`
	}
	baseLower := strings.ToLower(base)
	type candidate struct {
		name  string
		isDir bool
	}
	var dirs, files []candidate
	for _, e := range entries {
		name := e.Name()
		if base != "" && !strings.HasPrefix(strings.ToLower(name), baseLower) {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			if info, err := os.Stat(filepath.Join(dir, name)); err == nil {
				isDir = info.IsDir()
			}
		}
		if isDir {
			dirs = append(dirs, candidate{name: name, isDir: true})
		} else {
			files = append(files, candidate{name: name})
		}
	}
	byName := func(list []candidate) {
		sort.Slice(list, func(i, j int) bool { return strings.ToLower(list[i].name) < strings.ToLower(list[j].name) })
	}
	byName(dirs)
	byName(files)
	ordered := append(dirs, files...)
	if len(ordered) > 40 {
		ordered = ordered[:40]
	}
	out := make([]CompletionItem, 0, len(ordered))
	for i, c := range ordered {
		label := c.name
		ins := prefix + c.name
		detail := "File"
		var icon fileicons.Icon
		if c.isDir {
			label += sep
			ins += sep
			detail = "Directory"
			icon = fileicons.ForDir(false)
		} else {
			icon = fileicons.ForFile(c.name)
		}
		out = append(out, CompletionItem{
			Label:      label,
			FilterText: c.name,
			KindGlyph:  icon.Glyph,
			KindColor:  icon.Color,
			Detail:     detail,
			InsertText: ins,
			origin:     i,
			pathMode:   true,
		})
	}
	return out, true
}

func resolveCompletionDir(t *Tab, root, prefix string) string {
	p := strings.ReplaceAll(prefix, `\`, "/")
	if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, filepath.FromSlash(p[2:]))
		}
	}
	if filepath.IsAbs(filepath.FromSlash(p)) || strings.HasPrefix(p, "/") {
		return filepath.Clean(filepath.FromSlash(p))
	}
	base := ""
	if t != nil && t.Buf != nil && t.Buf.Doc.Path != "" {
		base = filepath.Dir(t.Buf.Doc.Path)
	} else if root != "" {
		base = root
	}
	if base == "" {
		base, _ = os.Getwd()
	}
	return filepath.Join(base, filepath.FromSlash(p))
}
