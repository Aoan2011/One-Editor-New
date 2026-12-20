package search

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/one-editor-new/one-editor-new/internal/finder"
)

// FileReplace describes the replacements made in one file.
type FileReplace struct {
	Path  string // slash-separated path relative to root
	Count int    // number of replacements made
}

// ReplaceResult summarizes a cross-file replace.
type ReplaceResult struct {
	Files   []FileReplace
	Matches int // total replacements
	Skipped int // files skipped because they could not be processed (binary, too large, write error)
	Errors  []string
}

// ReplaceWithOptions replaces every match of query in matching workspace files
// with replacement, honoring opts (Regex, CaseSensitive, Include, Exclude).
// In literal mode replacement is inserted verbatim. In Regex mode replacement
// supports $1 / ${name} capture expansion via regexp.ReplaceAllString.
// Files are rewritten atomically (temp file in the same dir + rename) with mode
// preserved; files with zero matches are untouched. Glob/include filtering
// applies; opts.Max is ignored for replace (all matches are replaced).
// Invalid regex returns an empty result and an error.
func ReplaceWithOptions(root, query, replacement string, opts Options) (ReplaceResult, error) {
	return ReplaceWithOptionsContext(context.Background(), root, query, replacement, opts)
}

// ReplaceWithOptionsContext is ReplaceWithOptions with a cancellation context.
// The context is checked before each file; on cancellation the files already
// rewritten stay modified and the partial result is returned together with
// ctx.Err().
func ReplaceWithOptionsContext(ctx context.Context, root, query, replacement string, opts Options) (ReplaceResult, error) {
	var res ReplaceResult
	if query == "" || root == "" {
		return res, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var re *regexp.Regexp
	if opts.Regex {
		compiled, err := compileRegex(query, opts)
		if err != nil {
			return ReplaceResult{}, err
		}
		re = compiled
	}
	caseSensitive := caseSensitiveFor(query, opts)
	for _, rel := range finder.Walk(root, 20000) {
		select {
		case <-ctx.Done():
			sort.Slice(res.Files, func(i, j int) bool { return res.Files[i].Path < res.Files[j].Path })
			return res, ctx.Err()
		default:
		}
		if !pathIncluded(rel, opts.Include, opts.Exclude) {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Stat(full)
		if err != nil {
			res.Skipped++
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		if info.Size() == 0 {
			continue
		}
		if info.Size() > maxFileSize {
			res.Skipped++
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil {
			res.Skipped++
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		if bytes.IndexByte(data, 0) >= 0 {
			res.Skipped++
			continue
		}

		// Split on "\n" only so CRLF and a missing trailing newline survive
		// the round trip unchanged.
		lines := strings.Split(string(data), "\n")
		limit := len(lines)
		if limit > 1 && lines[limit-1] == "" {
			// The empty element after a trailing newline is not a real line;
			// leave it alone so zero-width regexes cannot append text to it.
			limit--
		}
		total := 0
		for i := 0; i < limit; i++ {
			raw := lines[i]
			body, suffix := raw, ""
			if strings.HasSuffix(body, "\r") {
				body = body[:len(body)-1]
				suffix = "\r"
			}
			if re != nil {
				n := len(re.FindAllStringIndex(body, -1))
				if n > 0 {
					lines[i] = re.ReplaceAllString(body, replacement) + suffix
					total += n
				}
				continue
			}
			positions := Occurrences(body, query, caseSensitive)
			if opts.WholeWord {
				positions = occurrencesWholeWord(body, query, caseSensitive)
			}
			if len(positions) > 0 {
				lines[i] = replaceLiteral(body, query, replacement, positions) + suffix
				total += len(positions)
			}
		}
		if total == 0 {
			continue
		}
		newData := []byte(strings.Join(lines, "\n"))
		if err := writeFileAtomic(full, newData, info.Mode().Perm()); err != nil {
			res.Skipped++
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		res.Files = append(res.Files, FileReplace{Path: rel, Count: total})
		res.Matches += total
	}
	sort.Slice(res.Files, func(i, j int) bool { return res.Files[i].Path < res.Files[j].Path })
	return res, nil
}

// ReplaceAt replaces the single match of query that starts at the 1-based
// line and rune column col in rel (a slash-separated path relative to root)
// and rewrites the file atomically. It mirrors the matching rules of
// ReplaceWithOptions (Regex, CaseSensitive smart-case, WholeWord). ok is false
// when no match starts at that position. Invalid regex returns an error.
func ReplaceAt(root, rel, query, replacement string, line, col int, opts Options) (ok bool, err error) {
	if root == "" || rel == "" || query == "" || line < 1 || col < 1 {
		return false, nil
	}
	var re *regexp.Regexp
	if opts.Regex {
		compiled, cerr := compileRegex(query, opts)
		if cerr != nil {
			return false, cerr
		}
		re = compiled
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	info, serr := os.Stat(full)
	if serr != nil {
		return false, serr
	}
	if info.Size() > maxFileSize {
		return false, nil
	}
	data, rerr := os.ReadFile(full)
	if rerr != nil {
		return false, rerr
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return false, nil
	}
	lines := strings.Split(string(data), "\n")
	limit := len(lines)
	if limit > 1 && lines[limit-1] == "" {
		limit--
	}
	if line > limit {
		return false, nil
	}
	raw := lines[line-1]
	body, suffix := raw, ""
	if strings.HasSuffix(body, "\r") {
		body = body[:len(body)-1]
		suffix = "\r"
	}
	wantRune := col - 1
	if re != nil {
		locs := re.FindAllStringSubmatchIndex(body, -1)
		for _, loc := range locs {
			if utf8.RuneCountInString(body[:loc[0]]) != wantRune {
				continue
			}
			rep := re.ExpandString(nil, replacement, body, loc)
			lines[line-1] = body[:loc[0]] + string(rep) + body[loc[1]:] + suffix
			if werr := writeFileAtomic(full, []byte(strings.Join(lines, "\n")), info.Mode().Perm()); werr != nil {
				return false, werr
			}
			return true, nil
		}
		return false, nil
	}
	caseSensitive := caseSensitiveFor(query, opts)
	var positions []int
	if opts.WholeWord {
		positions = occurrencesWholeWord(body, query, caseSensitive)
	} else {
		positions = Occurrences(body, query, caseSensitive)
	}
	for _, p := range positions {
		if p != wantRune {
			continue
		}
		lines[line-1] = replaceLiteral(body, query, replacement, []int{p}) + suffix
		if werr := writeFileAtomic(full, []byte(strings.Join(lines, "\n")), info.Mode().Perm()); werr != nil {
			return false, werr
		}
		return true, nil
	}
	return false, nil
}

// replaceLiteral splices replacement into line at the given non-overlapping
// rune positions of query.
func replaceLiteral(line, query, replacement string, positions []int) string {
	lr := []rune(line)
	qn := len([]rune(query))
	var b strings.Builder
	prev := 0
	for _, pos := range positions {
		if pos < prev || pos+qn > len(lr) {
			continue
		}
		b.WriteString(string(lr[prev:pos]))
		b.WriteString(replacement)
		prev = pos + qn
	}
	b.WriteString(string(lr[prev:]))
	return b.String()
}

// writeFileAtomic writes data to a temp file next to path, applies perm, then
// renames it over path so readers never observe a partial file.
func writeFileAtomic(path string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".one-editor-replace-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
