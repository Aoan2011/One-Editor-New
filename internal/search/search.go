// Package search finds literal text across a workspace tree. It shells out to
// ripgrep when the binary is on PATH and falls back to a pure Go walker so the
// editor never depends on external tools.
package search

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/one-editor-new/one-editor-new/internal/finder"
)

// Match is one line containing at least one occurrence of the query.
type Match struct {
	// Root indexes the workspace folder when results from several folders are
	// merged; single-folder searches leave it zero.
	Root      int
	Path      string // slash-separated path relative to the workspace root
	Line      int    // 1-based line number
	Col       int    // 1-based rune column of the first occurrence on the line
	Text      string // line text with leading and trailing whitespace trimmed
	Positions []int  // rune indices in Text of every occurrence on the line
}

// DefaultMax caps how many line matches a single search returns.
const DefaultMax = 500

// maxFileSize bounds the files the Go fallback reads into memory.
const maxFileSize = 2 << 20

// SmartCase reports whether query should be matched case-sensitively: any
// upper-case letter turns it on, mirroring ripgrep's --smart-case.
func SmartCase(query string) bool {
	for _, r := range query {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// Occurrences returns the rune columns where query starts in line. Matching is
// literal, left to right and non-overlapping; an all-lower-case query ignores
// case unless caseSensitive is set.
func Occurrences(line, query string, caseSensitive bool) []int {
	if query == "" || line == "" {
		return nil
	}
	lr := []rune(line)
	qr := []rune(query)
	if len(qr) > len(lr) {
		return nil
	}
	if !caseSensitive {
		for i := range qr {
			qr[i] = unicode.ToLower(qr[i])
		}
	}
	var out []int
	for i := 0; i+len(qr) <= len(lr); {
		hit := true
		for j := range qr {
			r := lr[i+j]
			if !caseSensitive {
				r = unicode.ToLower(r)
			}
			if r != qr[j] {
				hit = false
				break
			}
		}
		if hit {
			out = append(out, i)
			i += len(qr)
		} else {
			i++
		}
	}
	return out
}

// Find searches root for literal occurrences of query and returns at most max
// line matches. It prefers ripgrep when it is available and falls back to the
// Go walker when rg is missing or fails.
func Find(root, query string, max int) []Match {
	if query == "" || root == "" {
		return nil
	}
	if max <= 0 {
		max = DefaultMax
	}
	caseSensitive := SmartCase(query)
	if bin, err := exec.LookPath("rg"); err == nil {
		if matches, ok := findWithRG(bin, root, query, caseSensitive, false, max); ok {
			return matches
		}
	}
	return findGo(root, query, caseSensitive, max)
}

// rgArgs builds the ripgrep invocation for a literal smart-case search rooted
// at the current directory.
func rgArgs(query string, caseSensitive, wholeWord bool) []string {
	args := []string{
		"--line-number", "--column", "--no-heading", "--color=never",
		"--with-filename", "--no-messages", "--fixed-strings",
	}
	if wholeWord {
		args = append(args, "--word-regexp")
	}
	if caseSensitive {
		args = append(args, "--case-sensitive")
	} else {
		args = append(args, "--ignore-case")
	}
	args = append(args, "-e", query, "--", ".")
	return args
}

// findWithRG runs ripgrep under root. ok is false when rg could not produce a
// trustworthy result, which tells the caller to use the Go fallback.
func findWithRG(bin, root, query string, caseSensitive, wholeWord bool, max int) ([]Match, bool) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, rgArgs(query, caseSensitive, wholeWord)...)
	cmd.Dir = root
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, false
	}
	matches := make([]Match, 0, 64)
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	capped := false
	for sc.Scan() {
		if m, ok := parseRGLine(sc.Text(), query, caseSensitive); ok {
			// rg does not know finder's skip list, so drop matches under
			// dependency/build folders to agree with the Go fallback.
			if walkSkippedPath(m.Path) {
				continue
			}
			matches = append(matches, m)
			if len(matches) >= max {
				capped = true
				cancel()
				break
			}
		}
	}
	scanErr := sc.Err()
	waitErr := cmd.Wait()
	if capped {
		return matches, true
	}
	if scanErr != nil {
		return nil, false
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) && exitErr.ExitCode() == 1 {
			// Exit status 1 simply means "no matches".
			return nil, true
		}
		return nil, false
	}
	if len(matches) == 0 {
		// Real ripgrep exits with status 1 when nothing matches, so a clean
		// exit with no output means the rg binary was wrapped or misbehaved
		// (some sandbox shims do this); let the Go walker decide instead of
		// trusting an empty result.
		return nil, false
	}
	return matches, true
}

// walkSkippedPath reports whether any directory segment of the slash-separated
// relative path is skipped by the finder walker.
func walkSkippedPath(rel string) bool {
	parts := strings.Split(rel, "/")
	for _, seg := range parts[:len(parts)-1] {
		if finder.SkipDir(seg) {
			return true
		}
	}
	return false
}

// parseRGLine parses one ripgrep output line (path:line:col:text) into a
// Match. Column and text are recomputed from the text so rune columns and
// positions stay consistent with the Go fallback.
func parseRGLine(raw, query string, caseSensitive bool) (Match, bool) {
	i := strings.IndexByte(raw, ':')
	if i <= 0 {
		return Match{}, false
	}
	path := filepath.ToSlash(strings.TrimPrefix(raw[:i], "./"))
	rest := raw[i+1:]
	j := strings.IndexByte(rest, ':')
	if j <= 0 {
		return Match{}, false
	}
	lineNo, err := strconv.Atoi(rest[:j])
	if err != nil || lineNo < 1 {
		return Match{}, false
	}
	rest = rest[j+1:]
	k := strings.IndexByte(rest, ':')
	if k <= 0 {
		return Match{}, false
	}
	if col, err := strconv.Atoi(rest[:k]); err != nil || col < 1 {
		return Match{}, false
	}
	text := rest[k+1:]
	m, ok := matchLine(path, lineNo, text, query, caseSensitive)
	return m, ok
}

// matchLine trims rawText and measures every occurrence of query on it.
func matchLine(path string, lineNo int, rawText, query string, caseSensitive bool) (Match, bool) {
	left := strings.TrimLeftFunc(rawText, unicode.IsSpace)
	lead := utf8.RuneCountInString(rawText) - utf8.RuneCountInString(left)
	text := strings.TrimRightFunc(left, unicode.IsSpace)
	positions := Occurrences(text, query, caseSensitive)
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

// findGo is the pure Go fallback: it walks the workspace once, skipping the
// same directories as the quick-open finder, binary files and large files.
func findGo(root, query string, caseSensitive bool, max int) []Match {
	var out []Match
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if len(out) >= max {
			return filepath.SkipAll
		}
		if d.IsDir() {
			if path != root && finder.SkipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil || info.Size() == 0 || info.Size() > maxFileSize {
			return nil
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil || bytes.IndexByte(data, 0) >= 0 {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		for i, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
			if m, ok := matchLine(rel, i+1, line, query, caseSensitive); ok {
				out = append(out, m)
				if len(out) >= max {
					return filepath.SkipAll
				}
			}
		}
		return nil
	})
	return out
}
