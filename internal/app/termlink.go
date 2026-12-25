package app

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/eugenioenko/xterm-go"
	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/terminal"
)

// terminalLinkHover describes the terminal link currently under a Ctrl (or
// Super when enabled) hover; cells are keyed by absolute buffer line and
// column, underline controls whether the renderer draws an underline.
type terminalLinkHover struct {
	tab       *termTab
	cells     map[[2]int]bool
	underline bool
}

type termLinkKind int

const (
	termLinkOSC8 termLinkKind = iota
	termLinkURL
	termLinkFile
)

// termLinkSpan is one clickable terminal link. cells holds every buffer cell
// (absolute line, column) covered by the link, including wrapped rows.
type termLinkSpan struct {
	kind  termLinkKind
	uri   string // URL for OSC8/plain URL links
	path  string // resolved absolute path for file links
	line  int    // 1-based line for file links (0 = none)
	col   int    // 1-based column for file links (0 = none)
	cells map[[2]int]bool
}

// validOsc8URI reports whether uri is a safe hyperlink target that can be
// forwarded as OSC 8 or opened for the user: http(s) with a host, file, or
// mailto. javascript:, relative targets, control characters and malformed
// escapes are rejected.
func validOsc8URI(uri string) bool {
	if uri == "" || strings.ContainsAny(uri, "\x00\x1b\r\n") {
		return false
	}
	if strings.Contains(uri, "%00") {
		return false
	}
	u, err := url.Parse(uri)
	if err != nil || u.Scheme == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "file":
		return u.Path != "" || u.Opaque != ""
	case "mailto":
		return strings.Contains(u.Opaque, "@") || strings.Contains(u.Path, "@")
	default:
		return false
	}
}

// isWebURI reports whether uri is an http(s) target.
func isWebURI(uri string) bool {
	low := strings.ToLower(strings.TrimSpace(uri))
	return strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://")
}

var termURLRe = regexp.MustCompile(`https?://[^\s<>"'\x1b]+`)

// termViewCell is one cell sampled from a terminal viewport row.
type termViewCell struct {
	absLine int
	col     int
	ch      string
	uri     string
}

// rowByteRefs expands row cells into a string plus a per-byte cell mapping.
func rowByteRefs(cells []termViewCell, uriByCell map[[2]int]string) (string, [][2]int) {
	var b strings.Builder
	var refs [][2]int
	for _, c := range cells {
		for _, r := range c.ch {
			start := b.Len()
			b.WriteRune(r)
			key := [2]int{c.absLine, c.col}
			for k := start; k < b.Len(); k++ {
				refs = append(refs, key)
			}
		}
	}
	_ = uriByCell
	return b.String(), refs
}

// trimTermURL drops trailing sentence punctuation and unbalanced closing
// brackets from a matched URL.
func trimTermURL(text string, s, e int) (int, int) {
	for e > s {
		c := text[e-1]
		switch c {
		case '.', ',', ';', ':', '!', '?', '\'', '"', '`':
			e--
		case ')':
			if strings.Count(text[s:e], ")") > strings.Count(text[s:e], "(") {
				e--
			} else {
				return s, e
			}
		case ']':
			if strings.Count(text[s:e], "]") > strings.Count(text[s:e], "[") {
				e--
			} else {
				return s, e
			}
		case '}':
			if strings.Count(text[s:e], "}") > strings.Count(text[s:e], "{") {
				e--
			} else {
				return s, e
			}
		default:
			return s, e
		}
	}
	return s, e
}

// terminalLinks samples the terminal viewport and finds OSC 8 hyperlinks,
// plain HTTP(S) URLs (including ones wrapped across rows) and plain file
// references with optional :line(:col) suffixes.
func (a *App) terminalLinks(tt *termTab) []termLinkSpan {
	if tt == nil || tt.sess == nil || tt.textCols < 1 || tt.textRows < 1 {
		return nil
	}
	cols, rows := tt.textCols, tt.textRows
	cwd := tt.cwd
	if cwd == "" {
		cwd = a.defaultTerminalCwd()
	}
	var links []termLinkSpan
	tt.sess.View(func(v terminal.View) {
		rowCells := make([][]termViewCell, rows)
		rowText := make([]string, rows)
		rowRefs := make([][][2]int, rows)
		wrapped := make([]bool, rows)
		uriByCell := map[[2]int]string{}
		scratch := xterm.NewCellData()
		for y := 0; y < rows; y++ {
			line := v.Line(y)
			if line == nil {
				continue
			}
			abs := v.YDisp() + y
			wrapped[y] = line.IsWrapped
			var cells []termViewCell
			for col := 0; col < cols && col < v.Cols(); col++ {
				line.LoadCell(col, scratch)
				w := scratch.GetWidth()
				if w <= 0 {
					continue
				}
				ch := scratch.GetChars()
				if ch == "" {
					ch = " "
				}
				uri := ""
				if scratch.Extended != nil {
					if id := scratch.Extended.URLID(); id != 0 {
						if ld := v.LinkData(id); ld != nil && validOsc8URI(ld.URI) {
							uri = ld.URI
						}
					}
				}
				c := termViewCell{absLine: abs, col: col, ch: ch, uri: uri}
				cells = append(cells, c)
				if uri != "" {
					uriByCell[[2]int{abs, col}] = uri
				}
			}
			rowCells[y] = cells
			rowText[y], rowRefs[y] = rowByteRefs(cells, uriByCell)
		}
		// Explicit OSC 8 hyperlinks: contiguous cells sharing a URI.
		for y := 0; y < rows; y++ {
			cells := rowCells[y]
			for i := 0; i < len(cells); {
				if cells[i].uri == "" {
					i++
					continue
				}
				j := i
				cellsMap := map[[2]int]bool{}
				for j < len(cells) && cells[j].uri == cells[i].uri {
					cellsMap[[2]int{cells[j].absLine, cells[j].col}] = true
					j++
				}
				links = append(links, termLinkSpan{kind: termLinkOSC8, uri: cells[i].uri, cells: cellsMap})
				i = j
			}
		}
		// Plain HTTP(S) URLs across wrapped visual rows.
		for y := 0; y < rows; {
			if len(rowCells[y]) == 0 {
				y++
				continue
			}
			gEnd := y + 1
			for gEnd < rows && wrapped[gEnd] && len(rowCells[gEnd]) > 0 {
				gEnd++
			}
			var b strings.Builder
			var byteCells [][2]int
			for yy := y; yy < gEnd; yy++ {
				start := b.Len()
				b.WriteString(rowText[yy])
				extra := b.Len() - start
				for k := 0; k < extra; k++ {
					// rowText byte k may not align with rowRefs if multiple
					// bytes per rune; rowRefs is indexed per byte too.
					byteCells = append(byteCells, rowRefs[yy][k])
				}
			}
			text := b.String()
			for _, loc := range termURLRe.FindAllStringIndex(text, -1) {
				s, e := trimTermURL(text, loc[0], loc[1])
				if e <= s || e > len(byteCells) {
					continue
				}
				spanCells := map[[2]int]bool{}
				overlapOSC := false
				for k := s; k < e; k++ {
					cell := byteCells[k]
					if uriByCell[cell] != "" {
						overlapOSC = true
						break
					}
					spanCells[cell] = true
				}
				if overlapOSC || len(spanCells) == 0 {
					continue
				}
				links = append(links, termLinkSpan{kind: termLinkURL, uri: text[s:e], cells: spanCells})
			}
			y = gEnd
		}
		// Plain file references (with optional :line(:col)) per visual row.
		for y := 0; y < rows; y++ {
			text := rowText[y]
			refs := rowRefs[y]
			if text == "" {
				continue
			}
			for i := 0; i < len(text); {
				r, size := utf8.DecodeRuneInString(text[i:])
				if unicode.IsSpace(r) {
					i += size
					continue
				}
				start := i
				for i < len(text) {
					r, size = utf8.DecodeRuneInString(text[i:])
					if unicode.IsSpace(r) {
						break
					}
					i += size
				}
				tok := text[start:i]
				pathPart, line, col, trimStart, trimEnd, ok := parseTerminalPathRef(tok)
				if !ok || trimEnd <= trimStart {
					continue
				}
				absStart, absEnd := start+trimStart, start+trimEnd
				if absEnd > len(refs) {
					absEnd = len(refs)
				}
				spanCells := map[[2]int]bool{}
				overlapOSC := false
				for k := absStart; k < absEnd; k++ {
					cell := refs[k]
					if uriByCell[cell] != "" {
						overlapOSC = true
						break
					}
					spanCells[cell] = true
				}
				if overlapOSC || len(spanCells) == 0 {
					continue
				}
				full := pathPart
				if !filepath.IsAbs(full) {
					full = filepath.Join(cwd, filepath.FromSlash(full))
				}
				abs, err := filepath.Abs(full)
				if err != nil {
					continue
				}
				fi, err := os.Stat(abs)
				if err != nil || fi.IsDir() {
					continue
				}
				links = append(links, termLinkSpan{kind: termLinkFile, path: abs, line: line, col: col, cells: spanCells})
			}
		}
	})
	return links
}

// parseTerminalPathRef trims surrounding punctuation from a token and parses
// an optional trailing :line or :line:col reference. trimStart/trimEnd are
// byte offsets into tok covering the full reference token.
func parseTerminalPathRef(tok string) (pathPart string, line, col, trimStart, trimEnd int, ok bool) {
	t := tok
	for len(t) > 0 {
		r, size := utf8.DecodeRuneInString(t)
		if strings.ContainsRune(`"'([{<`, r) {
			t = t[size:]
			continue
		}
		break
	}
	for len(t) > 0 {
		r, size := utf8.DecodeLastRuneInString(t)
		if strings.ContainsRune(`"')]}>;,.!?`, r) {
			t = t[:len(t)-size]
			continue
		}
		break
	}
	if t == "" || strings.Contains(t, "://") {
		return "", 0, 0, 0, 0, false
	}
	trimStart = len(tok) - len(strings.TrimLeftFunc(tok, func(r rune) bool { return strings.ContainsRune(`"'([{<`, r) }))
	// Recompute trimEnd based on the trimmed token length.
	trimEnd = trimStart + len(t)
	// Find t's start in tok (trimStart was computed by rune trimming; the
	// token may have multibyte leading quotes only for ASCII quotes).
	if idx := strings.Index(tok, t); idx >= 0 {
		trimStart = idx
		trimEnd = idx + len(t)
	}
	p := t
	line, col = 0, 0
	if idx := strings.LastIndexByte(p, ':'); idx > 0 && isDigitString(p[idx+1:]) {
		n2, _ := strconv.Atoi(p[idx+1:])
		rest := p[:idx]
		if j := strings.LastIndexByte(rest, ':'); j > 1 && isDigitString(rest[j+1:]) {
			n1, _ := strconv.Atoi(rest[j+1:])
			line, col = n1, n2
			p = rest[:j]
		} else {
			line = n2
			p = rest
		}
	}
	if p == "" || p == "." || p == ".." {
		return "", 0, 0, 0, 0, false
	}
	return p, line, col, trimStart, trimEnd, true
}

func isDigitString(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// findTermLink returns the link covering cell (absLine, col). Explicit OSC 8
// spans take precedence over plain URL/file spans.
func findTermLink(links []termLinkSpan, absLine, col int) (termLinkSpan, bool) {
	key := [2]int{absLine, col}
	var plain *termLinkSpan
	for i := range links {
		if !links[i].cells[key] {
			continue
		}
		if links[i].kind == termLinkOSC8 {
			return links[i], true
		}
		if plain == nil {
			plain = &links[i]
		}
	}
	if plain != nil {
		return *plain, true
	}
	return termLinkSpan{}, false
}

// updateTerminalLinkHover tracks the link under a Ctrl/Super hover in a
// terminal and decides whether it should be underlined.
func (a *App) updateTerminalLinkHover(tt *termTab, mx, my int, mods tcell.ModMask) {
	if !a.terminalLinkModifier(mods) {
		a.termLinkHover = nil
		return
	}
	absLine, col, ok := terminalCellFor(tt, mx, my)
	if !ok {
		a.termLinkHover = nil
		return
	}
	link, ok := findTermLink(a.terminalLinks(tt), absLine, col)
	if !ok {
		a.termLinkHover = nil
		return
	}
	underline := true
	if a.cfg.LinksNativeOn() {
		// Native mode lets the outer terminal style web links (plain URLs and
		// OSC 8 web targets); local file references keep the local underline.
		if link.kind == termLinkURL {
			underline = false
		}
		if link.kind == termLinkOSC8 && (isWebURI(link.uri) || strings.HasPrefix(strings.ToLower(link.uri), "file:")) {
			underline = false
		}
	}
	if a.termLinkHover != nil && a.termLinkHover.tab == tt && a.termLinkHover.underline == underline && sameLinkCells(a.termLinkHover.cells, link.cells) {
		return
	}
	a.termLinkHover = &terminalLinkHover{tab: tt, cells: link.cells, underline: underline}
}

func sameLinkCells(a, b map[[2]int]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

// activateTerminalLinkAt activates a terminal link under (mx,my). It reports
// whether a link (or a native-mode OSC 8 target owned by the outer terminal)
// was hit.
func (a *App) activateTerminalLinkAt(tt *termTab, mx, my int) bool {
	absLine, col, ok := terminalCellFor(tt, mx, my)
	if !ok {
		return false
	}
	link, ok := findTermLink(a.terminalLinks(tt), absLine, col)
	if !ok {
		return false
	}
	return a.activateTermLink(tt, link)
}

// activateTermLink opens a terminal link locally or defers explicit OSC 8
// links to the outer terminal in links.native mode.
func (a *App) activateTermLink(tt *termTab, link termLinkSpan) bool {
	native := a.cfg.LinksNativeOn()
	switch link.kind {
	case termLinkOSC8:
		if native {
			return true
		}
		if isWebURI(link.uri) {
			a.openTerminalURL(link.uri)
			return true
		}
		if p, line, col, ok := parseLocalFileURI(link.uri); ok {
			a.openTerminalFile(p, line, col)
			return true
		}
		return true
	case termLinkURL:
		if native {
			return true
		}
		a.openTerminalURL(link.uri)
		return true
	case termLinkFile:
		a.openTerminalFile(link.path, link.line, link.col)
		return true
	}
	return false
}

// parseLocalFileURI converts a local file:// target to a path. Remote hosts
// and other schemes are not handled.
func parseLocalFileURI(uri string) (path string, line, col int, ok bool) {
	u, err := url.Parse(uri)
	if err != nil || !strings.EqualFold(u.Scheme, "file") {
		return "", 0, 0, false
	}
	if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
		return "", 0, 0, false
	}
	p := u.Path
	if p == "" {
		p = u.Opaque
	}
	if p == "" {
		return "", 0, 0, false
	}
	if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p), 0, 0, true
}

// openTerminalURL opens a web URL with the injected opener (tests) or the
// platform default browser.
func (a *App) openTerminalURL(uri string) {
	if !validOsc8URI(uri) || !isWebURI(uri) {
		return
	}
	open := a.openURLFunc
	if open == nil {
		open = defaultOpenURL
	}
	if err := open(uri); err != nil {
		a.toast("Cannot open link: "+err.Error(), toastError)
	}
}

// openTerminalFile opens a validated existing file reference at its 1-based
// line and column in the editor.
func (a *App) openTerminalFile(path string, line, col int) {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		a.toast("Link target not found: "+path, toastWarn)
		return
	}
	if err := a.OpenFileAt(path, line, col); err != nil {
		a.toast("Cannot open "+path+": "+err.Error(), toastError)
		return
	}
	a.focus = focusEditor
	a.cancelTermForward()
}
