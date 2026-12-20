// Package git shells out to the git CLI for the small set of repository facts
// the editor shows: branch name, working tree status and HEAD baselines.
package git

import (
	"bytes"
	"os/exec"
	"strings"
)

func run(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	return out.String(), err
}

// Available reports whether git is on PATH.
func Available() bool {
	_, err := exec.LookPath("git")
	return err == nil
}

// Clone runs "git clone <url> <dir>". The error includes combined git output
// (trimmed) when the clone fails.
func Clone(url, dir string) error {
	if strings.TrimSpace(url) == "" {
		return &cloneError{msg: "empty repository URL"}
	}
	if strings.TrimSpace(dir) == "" {
		return &cloneError{msg: "empty target directory"}
	}
	cmd := exec.Command("git", "clone", "--", url, dir)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(out.String())
		if msg == "" {
			msg = err.Error()
		}
		// Keep only the last lines so toasts stay readable.
		lines := strings.Split(msg, "\n")
		if len(lines) > 3 {
			lines = lines[len(lines)-3:]
		}
		return &cloneError{msg: strings.Join(lines, "; ")}
	}
	return nil
}

type cloneError struct{ msg string }

func (e *cloneError) Error() string { return e.msg }

// Branch returns the current branch, a short commit on a detached HEAD, or ""
// when dir is not inside a repository.
func Branch(dir string) string {
	if dir == "" {
		return ""
	}
	out, err := run(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return ""
	}
	b := strings.TrimSpace(out)
	if b == "HEAD" {
		sha, serr := run(dir, "rev-parse", "--short", "HEAD")
		if serr != nil {
			return ""
		}
		b = strings.TrimSpace(sha)
	}
	return b
}

// Entry is the working tree state of one path.
type Entry struct {
	X, Y byte
	// Code is the single-letter badge shown next to files: '?', 'A', 'M',
	// 'D', 'R' or '!' for conflicts.
	Code byte
}

// Status returns changed paths keyed by slash-separated repository-relative
// path. Untracked files are listed individually.
func Status(dir string) map[string]Entry {
	entries := map[string]Entry{}
	if dir == "" {
		return entries
	}
	out, err := run(dir, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil || out == "" {
		return entries
	}
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		rec := fields[i]
		if len(rec) < 4 {
			continue
		}
		x, y := rec[0], rec[1]
		path := rec[3:]
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			i++ // the next record holds the original path
		}
		entries[path] = Entry{X: x, Y: y, Code: displayCode(x, y)}
	}
	return entries
}

func displayCode(x, y byte) byte {
	if x == '?' && y == '?' {
		return '?'
	}
	if x == 'U' || y == 'U' || (x == 'A' && y == 'A') || (x == 'D' && y == 'D') {
		return '!'
	}
	if x == 'D' || y == 'D' {
		return 'D'
	}
	if x == 'R' || y == 'R' || x == 'C' || y == 'C' {
		return 'R'
	}
	if x == 'A' || y == 'A' {
		return 'A'
	}
	return 'M'
}

// Ignored returns the repository-relative slash paths of files ignored by
// .gitignore (and other exclude rules). It returns an empty map outside a
// repository or when git fails.
func Ignored(dir string) map[string]bool {
	out := map[string]bool{}
	if dir == "" {
		return out
	}
	res, err := run(dir, "ls-files", "-z", "--others", "--ignored", "--exclude-standard")
	if err != nil || res == "" {
		return out
	}
	for _, rec := range strings.Split(res, "\x00") {
		if rec != "" {
			out[rec] = true
		}
	}
	return out
}

// Show returns the lines of rel as committed in HEAD. ok is false for new
// files or when HEAD cannot be read.
func Show(dir, rel string) ([]string, bool) {
	if dir == "" || rel == "" {
		return nil, false
	}
	out, err := run(dir, "show", "HEAD:"+rel)
	if err != nil {
		return nil, false
	}
	out = strings.TrimSuffix(out, "\n")
	if out == "" {
		return []string{}, true
	}
	lines := strings.Split(out, "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines, true
}

// LineDiff describes how the new buffer differs from a baseline.
type LineDiff struct {
	// Marks has one entry per new line: MarkNone, MarkAdded or MarkModified.
	Marks []Mark
	// DeletedAfter marks new line indexes followed by removed baseline lines;
	// -1 means lines were removed before the first line.
	DeletedAfter map[int]bool
}

// Mark classifies one line against a baseline.
type Mark uint8

const (
	MarkNone Mark = iota
	MarkAdded
	MarkModified
)

const maxDiffCells = 4_000_000

// DiffLines compares baseline and current lines and returns gutter marks.
// Very large inputs fall back to a single trimmed hunk instead of a full LCS
// table so typing never stalls.
func DiffLines(old, current []string) LineDiff {
	d := LineDiff{Marks: make([]Mark, len(current)), DeletedAfter: map[int]bool{}}
	if len(old) == len(current) {
		same := true
		for i := range old {
			if old[i] != current[i] {
				same = false
				break
			}
		}
		if same {
			return d
		}
	}
	if len(old) == 0 {
		for i := range current {
			d.Marks[i] = MarkAdded
		}
		return d
	}
	if len(old)*len(current) > maxDiffCells {
		return diffTrimmed(old, current)
	}
	// Classic LCS table; ok for the thousands of lines a file view sees.
	i, j := 0, 0
	n, m := len(old), len(current)
	lcs := make([]int32, (n+1)*(m+1))
	at := func(i, j int) int { return i*(m+1) + j }
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if old[i] == current[j] {
				lcs[at(i, j)] = lcs[at(i+1, j+1)] + 1
			} else if lcs[at(i+1, j)] >= lcs[at(i, j+1)] {
				lcs[at(i, j)] = lcs[at(i+1, j)]
			} else {
				lcs[at(i, j)] = lcs[at(i, j+1)]
			}
		}
	}
	// Walk hunks between matched anchors.
	type hunk struct{ oi, oj int }
	applyHunk := func(oi, oj, ni, nj int) {
		paired := min(nj-oj, ni-oi)
		for k := 0; k < paired; k++ {
			cur := oj + k
			if old[oi+k] != current[cur] {
				d.Marks[cur] = MarkModified
			}
		}
		for k := paired; k < nj-oj; k++ {
			d.Marks[oj+k] = MarkAdded
		}
		if (ni - oi) > (nj - oj) {
			key := nj - 1
			if key < 0 {
				d.DeletedAfter[-1] = true
			} else {
				d.DeletedAfter[key] = true
			}
		}
	}
	oi, oj := 0, 0
	for i < n && j < m {
		if old[i] == current[j] {
			applyHunk(oi, oj, i, j)
			i++
			j++
			oi, oj = i, j
			continue
		}
		if lcs[at(i+1, j)] >= lcs[at(i, j+1)] {
			i++
		} else {
			j++
		}
	}
	applyHunk(oi, oj, n, m)
	return d
}

func diffTrimmed(old, current []string) LineDiff {
	d := LineDiff{Marks: make([]Mark, len(current)), DeletedAfter: map[int]bool{}}
	prefix := 0
	for prefix < len(old) && prefix < len(current) && old[prefix] == current[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(old)-prefix && suffix < len(current)-prefix &&
		old[len(old)-1-suffix] == current[len(current)-1-suffix] {
		suffix++
	}
	oldMid := old[prefix : len(old)-suffix]
	curMid := current[prefix : len(current)-suffix]
	paired := min(len(oldMid), len(curMid))
	for k := 0; k < len(curMid); k++ {
		if k < paired {
			if curMid[k] != oldMid[k] {
				d.Marks[prefix+k] = MarkModified
			}
		} else {
			d.Marks[prefix+k] = MarkAdded
		}
	}
	if len(oldMid) > len(curMid) {
		key := prefix + len(curMid) - 1
		if key < 0 {
			d.DeletedAfter[-1] = true
		} else {
			d.DeletedAfter[key] = true
		}
	}
	return d
}
