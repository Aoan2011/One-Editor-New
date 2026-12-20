package editor

import (
	"path/filepath"
	"unicode"
)

// LinkKind identifies what a Link points to.
type LinkKind int

const (
	// LinkURL is an http:// or https:// URL.
	LinkURL LinkKind = iota
	// LinkFile is a file reference, optionally followed by :line or :line:col.
	LinkFile
)

// Link is one detected link on a single line. Start/End are rune columns, End
// exclusive.
type Link struct {
	Start, End int
	Text       string
	Kind       LinkKind

	// File links only:
	Path string // path exactly as written (no line/col suffix)
	Line int    // 1-based line number, 0 when absent
	Col  int    // 1-based column, 0 when absent
}

// DetectLinks finds non-overlapping links in line in ascending Start order:
//   - http:// and https:// URLs, stopping at whitespace, quotes and angle
//     brackets, with trailing punctuation (.,;:!?) and unbalanced ')' trimmed.
//   - file references with a line suffix: path:line or path:line:col, where
//     the path consists of letters, digits, '_', '-', '.', '/', '\\' and '~'
//     and contains at least one letter. Line and optional col are positive
//     integers.
func DetectLinks(line string) []Link {
	if line == "" {
		return nil
	}
	runes := []rune(line)
	var links []Link
	for i := 0; i < len(runes); {
		if end := scanURL(runes, i); end > i {
			links = append(links, Link{
				Start: i,
				End:   end,
				Text:  string(runes[i:end]),
				Kind:  LinkURL,
			})
			i = end
			continue
		}
		if isPathRune(runes[i]) && (i == 0 || !isLinkBoundaryRune(runes[i-1])) {
			j := i
			if hasDrivePrefix(runes, i) {
				j = i + 2
			}
			for j < len(runes) && isPathRune(runes[j]) {
				j++
			}
			if l, ok := parseFileLink(runes, i, j); ok {
				links = append(links, l)
				i = l.End
				continue
			}
			// Skip the whole maximal token so a link can never start in
			// the middle of a word or path.
			i = j
			continue
		}
		i++
	}
	return links
}

// ResolveLinkPath resolves a file link's Path relative to baseDir (directory of
// the active file; workspace root for untitled buffers). Absolute paths are
// cleaned and returned as-is. Relative paths use
// filepath.Join(baseDir, filepath.FromSlash(Path)). Returns ("", false) for URL
// links or empty path.
func ResolveLinkPath(l Link, baseDir string) (string, bool) {
	if l.Kind != LinkFile || l.Path == "" {
		return "", false
	}
	if isAbsLinkPath(l.Path) {
		return filepath.Clean(filepath.FromSlash(l.Path)), true
	}
	return filepath.Join(baseDir, filepath.FromSlash(l.Path)), true
}

// isAbsLinkPath reports whether p is an absolute Unix-style path, a Windows
// drive path (C:\ or C:/), or a UNC-style path (\\server\share).
func isAbsLinkPath(p string) bool {
	if p == "" {
		return false
	}
	if p[0] == '/' || p[0] == '\\' {
		return true
	}
	if len(p) >= 3 && isASCIILetter(rune(p[0])) && p[1] == ':' && (p[2] == '/' || p[2] == '\\') {
		return true
	}
	return false
}

func isASCIILetter(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

func isASCIIDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

// isPathRune reports whether r may appear in the path part of a file link.
func isPathRune(r rune) bool {
	return isASCIILetter(r) || isASCIIDigit(r) ||
		r == '_' || r == '-' || r == '.' || r == '/' || r == '\\' || r == '~'
}

// isLinkBoundaryRune reports whether r directly preceding a candidate file link
// means the candidate is actually the tail of a longer word, path, or drive
// prefix.
func isLinkBoundaryRune(r rune) bool {
	return isPathRune(r) || unicode.IsLetter(r) || unicode.IsDigit(r) || r == ':'
}

// hasDrivePrefix reports whether a Windows drive prefix such as "C:\" or "C:/"
// starts at runes[i].
func hasDrivePrefix(runes []rune, i int) bool {
	return i+2 < len(runes) &&
		isASCIILetter(runes[i]) && runes[i+1] == ':' &&
		(runes[i+2] == '\\' || runes[i+2] == '/')
}

// parseFileLink tries to parse ":line[:col]" directly after the path token
// runes[start:tokEnd].
func parseFileLink(runes []rune, start, tokEnd int) (Link, bool) {
	path := string(runes[start:tokEnd])
	if path == "" {
		return Link{}, false
	}
	hasLetter := false
	for _, r := range path {
		if isASCIILetter(r) {
			hasLetter = true
			break
		}
	}
	if !hasLetter {
		return Link{}, false
	}
	lineNum, next, ok := parsePositiveInt(runes, tokEnd)
	if !ok {
		return Link{}, false
	}
	colNum := 0
	end := next
	if next < len(runes) && runes[next] == ':' {
		if col, next2, ok2 := parsePositiveInt(runes, next); ok2 {
			colNum = col
			end = next2
		}
	}
	// Reject suffixes that run straight into another word character, e.g.
	// "a.go:12abc" or "a.go:12_3".
	if end < len(runes) && (isASCIILetter(runes[end]) || isASCIIDigit(runes[end]) || runes[end] == '_') {
		return Link{}, false
	}
	return Link{
		Start: start,
		End:   end,
		Text:  string(runes[start:end]),
		Kind:  LinkFile,
		Path:  path,
		Line:  lineNum,
		Col:   colNum,
	}, true
}

// parsePositiveInt parses ":<digits>" at runes[pos] and returns the value and
// the index just past the digits. The value must be positive and fit in an int.
func parsePositiveInt(runes []rune, pos int) (int, int, bool) {
	if pos >= len(runes) || runes[pos] != ':' {
		return 0, pos, false
	}
	i := pos + 1
	start := i
	value := 0
	const maxInt = int(^uint(0) >> 1)
	for i < len(runes) && isASCIIDigit(runes[i]) {
		d := int(runes[i] - '0')
		if value > (maxInt-d)/10 {
			return 0, pos, false
		}
		value = value*10 + d
		i++
	}
	if i == start || value <= 0 {
		return 0, pos, false
	}
	return value, i, true
}

// scanURL returns the rune end index of the URL starting at runes[start], or
// start when no http:// or https:// URL begins there.
func scanURL(runes []rune, start int) int {
	var scheme string
	switch {
	case hasRunePrefix(runes, start, "https://"):
		scheme = "https://"
	case hasRunePrefix(runes, start, "http://"):
		scheme = "http://"
	default:
		return start
	}
	minEnd := start + len(scheme) // schemes are ASCII
	end := minEnd
	for end < len(runes) {
		r := runes[end]
		if unicode.IsSpace(r) || r == '"' || r == '\'' || r == '<' || r == '>' {
			break
		}
		end++
	}
	for end > minEnd {
		last := runes[end-1]
		if last == '.' || last == ';' || last == ':' || last == '!' || last == '?' {
			end--
			continue
		}
		if last == ')' {
			opens, closes := 0, 0
			for _, r := range runes[start:end] {
				switch r {
				case '(':
					opens++
				case ')':
					closes++
				}
			}
			if closes > opens {
				end--
				continue
			}
		}
		break
	}
	return end
}

func hasRunePrefix(runes []rune, start int, prefix string) bool {
	p := []rune(prefix)
	if start+len(p) > len(runes) {
		return false
	}
	for i, r := range p {
		if runes[start+i] != r {
			return false
		}
	}
	return true
}
