// Package finder walks a workspace for files and ranks them against a fuzzy
// query for the quick-open palette.
package finder

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true,
	".next": true, ".nuxt": true, ".idea": true, ".vscode": true, "__pycache__": true,
	"target": true, ".venv": true, "venv": true, ".cache": true, "coverage": true,
	".workbuddy": true, "bin": true,
}

// SkipDir reports whether a directory with the given base name should be
// ignored by workspace walkers: VCS metadata, dependencies, build output and
// hidden tool folders, except .github and .env which users search on purpose.
func SkipDir(name string) bool {
	return skipDirs[name] || (strings.HasPrefix(name, ".") && name != ".github" && name != ".env")
}

// Walk lists files under root as slash-separated relative paths, skipping VCS
// metadata, dependency and build folders. The result is capped at max entries.
func Walk(root string, max int) []string {
	return WalkOpts(root, max, false)
}

// WalkOpts is Walk with an option to include hidden (dot-prefixed) folders
// and files. .git is always skipped; dependency and build folders stay
// skipped.
func WalkOpts(root string, max int, includeHidden bool) []string {
	if max <= 0 {
		max = 20000
	}
	var out []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if len(out) >= max {
			return filepath.SkipAll
		}
		if d.IsDir() {
			if path != root && skipForExplorer(d.Name(), includeHidden) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return nil
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(out)
	return out
}

// skipForExplorer decides whether a directory is hidden from the Explorer
// walk. With includeHidden, dot-folders other than .git become visible.
func skipForExplorer(name string, includeHidden bool) bool {
	if name == ".git" {
		return true
	}
	if includeHidden && strings.HasPrefix(name, ".") {
		return false
	}
	return SkipDir(name)
}

// WalkDirs lists directories under root as slash-separated relative paths
// under the same skip rules as Walk, including empty directories. The root
// itself is not included.
func WalkDirs(root string, max int) []string {
	return WalkDirsOpts(root, max, false)
}

// WalkDirsOpts is WalkDirs with an option to include hidden folders.
func WalkDirsOpts(root string, max int, includeHidden bool) []string {
	if max <= 0 {
		max = 5000
	}
	var out []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root && skipForExplorer(d.Name(), includeHidden) {
				return filepath.SkipDir
			}
			if path == root {
				return nil
			}
			if len(out) >= max {
				return filepath.SkipAll
			}
			rel, rerr := filepath.Rel(root, path)
			if rerr == nil {
				out = append(out, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// Match is one ranked hit; Positions are rune indices in Item that matched,
// and Index is the item's position in the input slice.
type Match struct {
	Index     int
	Item      string
	Score     int
	Positions []int
}

func isBoundary(r rune) bool {
	return r == '/' || r == '\\' || r == '_' || r == '-' || r == '.' || r == ' '
}

// Fuzzy ranks items containing the query as a subsequence, preferring word
// boundaries, consecutive runs and matches in the file name.
func Fuzzy(query string, items []string, max int) []Match {
	q := []rune(strings.ToLower(strings.TrimSpace(query)))
	matches := make([]Match, 0, 64)
	for i, item := range items {
		if len(q) == 0 {
			matches = append(matches, Match{Index: i, Item: item})
			continue
		}
		if m, ok := fuzzyOne(q, item); ok {
			m.Index = i
			matches = append(matches, m)
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Score != matches[j].Score {
			return matches[i].Score > matches[j].Score
		}
		if len(matches[i].Item) != len(matches[j].Item) {
			return len(matches[i].Item) < len(matches[j].Item)
		}
		return matches[i].Item < matches[j].Item
	})
	if max > 0 && len(matches) > max {
		matches = matches[:max]
	}
	return matches
}

func fuzzyOne(q []rune, item string) (Match, bool) {
	runes := []rune(item)
	lower := make([]rune, len(runes))
	for i, r := range runes {
		lower[i] = r
		if r >= 'A' && r <= 'Z' {
			lower[i] = r + ('a' - 'A')
		}
	}
	baseStart := 0
	for i, r := range lower {
		if r == '/' {
			baseStart = i + 1
		}
	}
	positions := make([]int, 0, len(q))
	score := 0
	pos := 0
	prev := -2
	for qi, qr := range q {
		found := -1
		for i := pos; i < len(lower); i++ {
			if lower[i] != qr {
				continue
			}
			// Prefer a boundary match later in the same window only when the
			// earliest hit sits mid-word and a boundary hit exists right after.
			found = i
			break
		}
		if found < 0 {
			return Match{}, false
		}
		bonus := 1
		if found == prev+1 {
			bonus += 6
		}
		if found == 0 || isBoundary(runes[found-1]) {
			bonus += 10
		}
		if found == baseStart {
			bonus += 8
		}
		if runes[found] == q[qi] {
			bonus += 1
		}
		score += bonus
		positions = append(positions, found)
		prev = found
		pos = found + 1
	}
	// Same-length matches score higher when the item is short.
	score -= len(runes) / 8
	if len(positions) == len(runes) {
		score += 20
	}
	return Match{Item: item, Score: score, Positions: positions}, true
}
