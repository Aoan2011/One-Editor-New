package editor

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// EditorConfig holds the resolved .editorconfig properties relevant to
// editing. Zero values mean "not set".
type EditorConfig struct {
	Root                   bool
	IndentStyle            string // "space" or "tab"
	IndentSize             int    // 0 unset, -1 means "tab" (use TabWidth)
	TabWidth               int
	EndOfLine              string // "lf", "crlf", "cr"
	TrimTrailingWhitespace *bool
	InsertFinalNewline     *bool
	MaxLineLength          int
	Charset                string
}

type ecSection struct {
	glob  string
	props map[string]string
}

type ecFile struct {
	dir      string
	root     bool
	props    map[string]string
	sections []ecSection
}

// ParseEditorConfig parses the contents of an .editorconfig file.
func ParseEditorConfig(data string) (ecFile, error) {
	f := ecFile{props: map[string]string{}}
	sc := bufio.NewScanner(strings.NewReader(data))
	var cur *ecSection
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			glob := strings.TrimSpace(line[1 : len(line)-1])
			f.sections = append(f.sections, ecSection{glob: glob, props: map[string]string{}})
			cur = &f.sections[len(f.sections)-1]
			continue
		}
		eq := strings.IndexAny(line, "=:")
		if eq < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		val := strings.TrimSpace(line[eq+1:])
		if cur == nil {
			if key == "root" {
				f.root = strings.EqualFold(val, "true")
			}
			continue
		}
		cur.props[key] = val
	}
	return f, nil
}

// matchEditorGlob matches a path against an editorconfig glob. rel is slash
// separated and relative to the .editorconfig directory.
func matchEditorGlob(glob, rel string) bool {
	glob = filepath.ToSlash(glob)
	if !strings.Contains(glob, "/") {
		// Match against the basename.
		if i := strings.LastIndex(rel, "/"); i >= 0 {
			rel = rel[i+1:]
		}
	} else {
		glob = strings.TrimPrefix(glob, "/")
	}
	// Expand simple {a,b} alternations.
	for _, alt := range expandBraces(glob, 0) {
		if globMatch(alt, rel) {
			return true
		}
	}
	return false
}

// expandBraces expands {a,b,c} groups; nested groups are expanded recursively.
func expandBraces(pat string, depth int) []string {
	if depth > 8 {
		return []string{pat}
	}
	open := strings.IndexByte(pat, '{')
	if open < 0 {
		return []string{pat}
	}
	closeIdx := strings.IndexByte(pat[open:], '}')
	if closeIdx < 0 {
		return []string{pat}
	}
	closeIdx += open
	body := pat[open+1 : closeIdx]
	// Split alternatives at top-level commas (no nested braces).
	var alts []string
	depthBrace := 0
	start := 0
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '{':
			depthBrace++
		case '}':
			depthBrace--
		case ',':
			if depthBrace == 0 {
				alts = append(alts, body[start:i])
				start = i + 1
			}
		}
	}
	alts = append(alts, body[start:])
	var out []string
	for _, a := range alts {
		sub := pat[:open] + a + pat[closeIdx+1:]
		out = append(out, expandBraces(sub, depth+1)...)
	}
	return out
}

// globMatch matches path (slash separated) against a glob with *, **, ?, and
// [...] character classes. It uses backtracking and is only intended for
// short configuration globs.
func globMatch(glob, path string) bool {
	gi, pi := 0, 0
	starG, starP := -1, -1
	dstarG, dstarP := -1, -1
	for pi < len(path) {
		if gi < len(glob) {
			switch glob[gi] {
			case '*':
				if gi+1 < len(glob) && glob[gi+1] == '*' {
					// "**" matches across separators.
					dstarG, dstarP = gi+2, pi
					gi += 2
					if gi < len(glob) && glob[gi] == '/' {
						gi++
						// "**/foo" also matches "foo" at the root.
						if globMatch(glob[gi:], path[pi:]) {
							return true
						}
						continue
					}
					continue
				}
				starG, starP = gi, pi
				gi++
				continue
			case '?':
				if path[pi] != '/' {
					gi++
					pi++
					continue
				}
			case '[':
				if path[pi] != '/' {
					if end, ok := matchClass(glob[gi:], path[pi]); ok {
						gi += end
						pi++
						continue
					}
				}
			default:
				if glob[gi] == path[pi] {
					gi++
					pi++
					continue
				}
			}
		}
		if starG >= 0 && path[pi] != '/' {
			starP++
			pi = starP
			gi = starG + 1
			continue
		}
		if dstarG >= 0 {
			dstarP++
			pi = dstarP
			gi = dstarG
			continue
		}
		return false
	}
	for gi < len(glob) && glob[gi] == '*' {
		gi++
	}
	return gi == len(glob)
}

// matchClass matches glob[0] == '[' against ch and returns how many glob bytes
// the class consumed.
func matchClass(glob string, ch byte) (int, bool) {
	if len(glob) < 2 || glob[0] != '[' {
		return 0, false
	}
	neg := false
	i := 1
	if i < len(glob) && (glob[i] == '!' || glob[i] == '^') {
		neg = true
		i++
	}
	matched := false
	first := true
	for i < len(glob) {
		if glob[i] == ']' && !first {
			if neg {
				return i + 1, !matched
			}
			return i + 1, matched
		}
		first = false
		if i+2 < len(glob) && glob[i+1] == '-' && glob[i+2] != ']' {
			if ch >= glob[i] && ch <= glob[i+2] {
				matched = true
			}
			i += 3
			continue
		}
		if glob[i] == ch {
			matched = true
		}
		i++
	}
	return 0, false
}

// applyEC merges raw key/value properties into cfg.
func (c *EditorConfig) applyEC(props map[string]string) {
	for k, v := range props {
		lv := strings.ToLower(strings.TrimSpace(v))
		switch k {
		case "indent_style":
			switch lv {
			case "space", "tab":
				c.IndentStyle = lv
			}
		case "indent_size":
			if lv == "tab" {
				c.IndentSize = -1
			} else if n, err := strconv.Atoi(lv); err == nil && n > 0 {
				c.IndentSize = n
			}
		case "tab_width":
			if n, err := strconv.Atoi(lv); err == nil && n > 0 {
				c.TabWidth = n
			}
		case "end_of_line":
			switch lv {
			case "lf", "crlf", "cr":
				c.EndOfLine = lv
			}
		case "trim_trailing_whitespace":
			b := lv == "true"
			c.TrimTrailingWhitespace = &b
		case "insert_final_newline":
			b := lv == "true"
			c.InsertFinalNewline = &b
		case "max_line_length":
			if n, err := strconv.Atoi(lv); err == nil && n >= 0 {
				c.MaxLineLength = n
			}
		case "charset":
			c.Charset = lv
		}
	}
}

// ResolvedIndent returns the effective indent size and tab mode after
// resolving editorconfig rules against detected/fallback values.
func (c EditorConfig) ResolvedIndent(fallbackSize int, fallbackTabs bool) (size int, useTabs bool) {
	size, useTabs = fallbackSize, fallbackTabs
	if c.IndentStyle == "tab" {
		useTabs = true
	} else if c.IndentStyle == "space" {
		useTabs = false
	}
	switch {
	case c.IndentSize > 0:
		size = c.IndentSize
	case c.IndentSize == -1 && c.TabWidth > 0:
		size = c.TabWidth
	case c.TabWidth > 0 && c.IndentSize == 0:
		size = c.TabWidth
	}
	if size < 1 || size > 16 {
		size = 4
	}
	return size, useTabs
}

// LoadEditorConfig resolves .editorconfig files for filePath, walking from
// the file's directory up to the filesystem root and stopping after a file
// with root=true. Closer files override outer ones.
func LoadEditorConfig(filePath string) (EditorConfig, bool) {
	var cfg EditorConfig
	abs, err := filepath.Abs(filePath)
	if err != nil {
		return cfg, false
	}
	dir := filepath.Dir(abs)
	var files []ecFile
	for {
		p := filepath.Join(dir, ".editorconfig")
		if data, err := os.ReadFile(p); err == nil {
			f, _ := ParseEditorConfig(string(data))
			// Re-run parsing with directory context for section matching.
			f.dir = dir
			files = append(files, f)
			if f.root {
				break
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if len(files) == 0 {
		return cfg, false
	}
	// Apply outermost first.
	for i := len(files) - 1; i >= 0; i-- {
		f := files[i]
		rel, err := filepath.Rel(f.dir, abs)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		cfg.applyEC(f.props)
		for _, s := range f.sections {
			if matchEditorGlob(s.glob, rel) {
				cfg.applyEC(s.props)
			}
		}
	}
	return cfg, true
}
