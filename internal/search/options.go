package search

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/one-editor-new/one-editor-new/internal/finder"
)

// Options configures a workspace search.
type Options struct {
	Regex         bool     // treat query as a regular expression
	CaseSensitive bool     // force case-sensitive; false allows smart-case (an upper-case rune in the query forces case-sensitivity)
	WholeWord     bool     // match only whole words (word = letter/digit/underscore run)
	Include       []string // glob patterns; when non-empty only matching paths are searched
	Exclude       []string // glob patterns; matching paths are skipped
	Max           int      // line match cap; <=0 means DefaultMax
}

// GlobMatch reports whether slash-separated relative path rel matches the glob
// pattern. It supports *, ? and character classes via path.Match per segment,
// and ** crossing directories ("**/foo", "src/**", "src/**/*.go"). Patterns
// without '/' match the basename as well as the full relative path.
// Backslashes are normalized to '/'.
func GlobMatch(pattern, rel string) bool {
	pattern = strings.ReplaceAll(pattern, "\\", "/")
	rel = strings.ReplaceAll(rel, "\\", "/")
	pattern = strings.TrimPrefix(strings.TrimRight(pattern, "/"), "./")
	rel = strings.TrimPrefix(rel, "./")
	if pattern == "" || rel == "" {
		return false
	}
	patSegs := strings.Split(pattern, "/")
	relSegs := strings.Split(rel, "/")
	if matchSegments(patSegs, relSegs) {
		return true
	}
	// Patterns without '/' also match against the basename so "*.go" finds
	// nested files.
	if !strings.Contains(pattern, "/") && len(relSegs) > 0 {
		return matchSegments(patSegs, relSegs[len(relSegs)-1:])
	}
	return false
}

// matchSegments matches pattern segments against path segments, where a "**"
// segment consumes zero or more path segments.
func matchSegments(pat, name []string) bool {
	if len(pat) == 0 {
		return len(name) == 0
	}
	if pat[0] == "**" {
		rest := pat[1:]
		for len(rest) > 0 && rest[0] == "**" {
			rest = rest[1:]
		}
		for i := 0; i <= len(name); i++ {
			if matchSegments(rest, name[i:]) {
				return true
			}
		}
		return false
	}
	if len(name) == 0 {
		return false
	}
	ok, err := path.Match(pat[0], name[0])
	if err != nil || !ok {
		return false
	}
	return matchSegments(pat[1:], name[1:])
}

// pathIncluded applies the Include/Exclude glob filters to a slash-separated
// relative path.
func pathIncluded(rel string, include, exclude []string) bool {
	for _, p := range exclude {
		if GlobMatch(p, rel) {
			return false
		}
	}
	if len(include) > 0 {
		for _, p := range include {
			if GlobMatch(p, rel) {
				return true
			}
		}
		return false
	}
	return true
}

// caseSensitiveFor resolves smart-case plus the explicit override.
func caseSensitiveFor(query string, opts Options) bool {
	return opts.CaseSensitive || SmartCase(query)
}

// compileRegex compiles query for regex mode. When case sensitivity is not
// forced and the query has no upper-case rune, an inline (?i) flag is added so
// matching follows the same smart-case rule as literal mode. WholeWord wraps
// the pattern in word boundaries.
func compileRegex(query string, opts Options) (*regexp.Regexp, error) {
	pattern := query
	if !caseSensitiveFor(query, opts) {
		pattern = "(?i)" + pattern
	}
	if opts.WholeWord {
		pattern = `\b(?:` + pattern + `)\b`
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex: %w", err)
	}
	return re, nil
}

// isWordRune reports whether r is part of a word for WholeWord matching.
func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// occurrencesWholeWord returns the rune columns where query starts in line as
// whole words: the runes immediately before and after each occurrence must not
// be word runes.
func occurrencesWholeWord(line, query string, caseSensitive bool) []int {
	all := Occurrences(line, query, caseSensitive)
	if len(all) == 0 {
		return nil
	}
	lr := []rune(line)
	qn := len([]rune(query))
	var out []int
	for _, pos := range all {
		if pos > 0 && isWordRune(lr[pos-1]) {
			continue
		}
		if end := pos + qn; end < len(lr) && isWordRune(lr[end]) {
			continue
		}
		out = append(out, pos)
	}
	return out
}

// matchLineWhole is matchLine restricted to whole-word occurrences.
func matchLineWhole(path string, lineNo int, rawText, query string, caseSensitive bool) (Match, bool) {
	left := strings.TrimLeftFunc(rawText, unicode.IsSpace)
	lead := utf8.RuneCountInString(rawText) - utf8.RuneCountInString(left)
	text := strings.TrimRightFunc(left, unicode.IsSpace)
	positions := occurrencesWholeWord(text, query, caseSensitive)
	if len(positions) == 0 {
		return Match{}, false
	}
	return Match{
		Path:      path,
		Line:      lineNo,
		Col:       lead + positions[0] + 1,
		Text:      text,
		Positions: positions,
	}, true
}

// regexPositions returns the rune offsets in text where every non-overlapping
// regexp match starts. Zero-width matches are reported at their position; the
// regexp engine advances past them so matching always terminates.
func regexPositions(text string, re *regexp.Regexp) []int {
	locs := re.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		return nil
	}
	out := make([]int, 0, len(locs))
	lastByte, lastRune := 0, 0
	for _, loc := range locs {
		if loc[0] > lastByte {
			lastRune += utf8.RuneCountInString(text[lastByte:loc[0]])
			lastByte = loc[0]
		}
		out = append(out, lastRune)
	}
	return out
}

// matchLineRegex mirrors matchLine for regex mode: the trimmed line text is
// searched and every match position is reported as a rune index into Text.
func matchLineRegex(path string, lineNo int, rawText string, re *regexp.Regexp) (Match, bool) {
	left := strings.TrimLeftFunc(rawText, unicode.IsSpace)
	lead := utf8.RuneCountInString(rawText) - utf8.RuneCountInString(left)
	text := strings.TrimRightFunc(left, unicode.IsSpace)
	positions := regexPositions(text, re)
	if len(positions) == 0 {
		return Match{}, false
	}
	return Match{
		Path:      path,
		Line:      lineNo,
		Col:       lead + positions[0] + 1,
		Text:      text,
		Positions: positions,
	}, true
}

// findGoWithOptions is the pure Go implementation of FindWithOptions. It walks
// the workspace through finder.Walk (which skips VCS/dependency/dot folders),
// applies Include/Exclude globs, skips binary and oversized files, and returns
// matches sorted by path, then line.
func findGoWithOptions(root, query string, opts Options) []Match {
	if query == "" || root == "" {
		return nil
	}
	max := opts.Max
	if max <= 0 {
		max = DefaultMax
	}
	var re *regexp.Regexp
	if opts.Regex {
		compiled, err := compileRegex(query, opts)
		if err != nil {
			return nil
		}
		re = compiled
	}
	caseSensitive := caseSensitiveFor(query, opts)
	var out []Match
	for _, rel := range finder.Walk(root, 20000) {
		if len(out) >= max {
			break
		}
		if !pathIncluded(rel, opts.Include, opts.Exclude) {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Stat(full)
		if err != nil || info.Size() == 0 || info.Size() > maxFileSize {
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		lines := strings.Split(text, "\n")
		if len(lines) > 1 && lines[len(lines)-1] == "" {
			// A trailing newline terminates the last line; it does not start
			// a new empty one (which matters for zero-width regex matches).
			lines = lines[:len(lines)-1]
		}
		for i, line := range lines {
			var (
				m  Match
				ok bool
			)
			if re != nil {
				m, ok = matchLineRegex(rel, i+1, line, re)
			} else if opts.WholeWord {
				m, ok = matchLineWhole(rel, i+1, line, query, caseSensitive)
			} else {
				m, ok = matchLine(rel, i+1, line, query, caseSensitive)
			}
			if !ok {
				continue
			}
			out = append(out, m)
			if len(out) >= max {
				return out
			}
		}
	}
	return out
}

// FindWithOptions searches root under opts. Literal mode matches query as a
// fixed string (smart-case unless CaseSensitive); Regex mode compiles query
// with regexp.Compile (case-insensitive inline flag when not CaseSensitive and
// no upper-case letter forces smart-case). Invalid regex returns nil.
func FindWithOptions(root, query string, opts Options) []Match {
	matches, _ := FindChecked(root, query, opts)
	return matches
}

// FindChecked is FindWithOptions with a validation error for an invalid regex.
func FindChecked(root, query string, opts Options) (matches []Match, err error) {
	if query == "" || root == "" {
		return nil, nil
	}
	if opts.Regex {
		if _, cerr := compileRegex(query, opts); cerr != nil {
			return nil, cerr
		}
		return findGoWithOptions(root, query, opts), nil
	}
	// Literal searches without glob filters may use ripgrep; anything with
	// globs or regex goes through the Go walker so semantics stay identical
	// regardless of whether rg is installed.
	if len(opts.Include) == 0 && len(opts.Exclude) == 0 {
		max := opts.Max
		if max <= 0 {
			max = DefaultMax
		}
		caseSensitive := caseSensitiveFor(query, opts)
		if bin, lerr := exec.LookPath("rg"); lerr == nil {
			if matches, ok := findWithRG(bin, root, query, caseSensitive, opts.WholeWord, max); ok {
				return matches, nil
			}
		}
	}
	return findGoWithOptions(root, query, opts), nil
}
