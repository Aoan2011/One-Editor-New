package scm

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/git"
)

// jjRunner overrides the jj CLI in tests (SetJJRunnerForTest).
var (
	jjRunnerMu sync.RWMutex
	jjRunner   func(dir string, args ...string) (string, error)
)

// JJAvailable reports whether the jj CLI is on PATH (or a test runner is
// installed).
func JJAvailable() bool {
	jjRunnerMu.RLock()
	ov := jjRunner
	jjRunnerMu.RUnlock()
	if ov != nil {
		return true
	}
	_, err := exec.LookPath("jj")
	return err == nil
}

// SetJJRunnerForTest replaces the jj CLI runner and returns a function that
// restores the previous runner.
func SetJJRunnerForTest(fn func(dir string, args ...string) (string, error)) func() {
	jjRunnerMu.Lock()
	prev := jjRunner
	jjRunner = fn
	jjRunnerMu.Unlock()
	return func() {
		jjRunnerMu.Lock()
		jjRunner = prev
		jjRunnerMu.Unlock()
	}
}

func jjRun(dir string, args ...string) (string, error) {
	jjRunnerMu.RLock()
	ov := jjRunner
	jjRunnerMu.RUnlock()
	if ov != nil {
		return ov(dir, args...)
	}
	cmd := exec.Command("jj", append([]string{"--no-pager"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "JJ_TERMINAL_WIDTH=1000")
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return out.String(), errors.New(msg)
	}
	return out.String(), nil
}

func jjRunBytes(dir string, args ...string) ([]byte, bool) {
	jjRunnerMu.RLock()
	ov := jjRunner
	jjRunnerMu.RUnlock()
	if ov != nil {
		out, err := ov(dir, args...)
		if err != nil {
			return nil, false
		}
		return []byte(out), true
	}
	cmd := exec.Command("jj", append([]string{"--no-pager"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, false
	}
	return out.Bytes(), true
}

// --- templates ---

// jjLogTemplate renders ancestors of the working-copy parent. Fields are
// separated by 0x1f and records end with 0x1e so descriptions may contain
// arbitrary text.
const jjLogTemplate = `commit_id ++ "\x1f" ++ commit_id.short() ++ "\x1f" ++ author.name() ++ "\x1f" ++ author.email() ++ "\x1f" ++ author.timestamp() ++ "\x1f" ++ change_id.short() ++ "\x1f" ++ bookmarks.map(|b| b.name()).join(",") ++ "\x1f" ++ description.first_line() ++ "\x1f" ++ description ++ "\x1e"`

const jjAnnotateTemplate = `commit_id.short() ++ "\x1f" ++ author.name() ++ "\x1f" ++ author.email() ++ "\x1f" ++ author.timestamp() ++ "\x1f" ++ change_id.short() ++ "\x1f" ++ description.first_line() ++ "\x1f" ++ line_number ++ "\x1f" ++ content ++ "\n"`

const jjBranchTemplate = `bookmarks.map(|b| b.name()).join(",") ++ "\x1f" ++ change_id.short()`

const jjParentTemplate = `commit_id ++ "\x1f" ++ change_id`

// --- provider ---

type jjProvider struct{}

var jjSingleton Provider = jjProvider{}

// JJ returns the Jujutsu provider. It expects a colocated repository (both
// .jj and .git present).
func JJ() Provider { return jjSingleton }

func (jjProvider) Name() string { return "jj" }

func (jjProvider) SupportsStaging() bool { return false }

func (jjProvider) RepoRoot(dir string) string { return jjRepoRoot(dir) }

func jjRepoRoot(dir string) string {
	if strings.TrimSpace(dir) == "" {
		return ""
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	abs = filepath.Clean(abs)
	for cur := abs; ; {
		if isDir(filepath.Join(cur, ".jj")) {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return ""
}

func jjRev(rev string) string {
	switch rev {
	case "", "HEAD":
		return "@-"
	}
	return rev
}

// Branch returns the working-copy bookmark(s) and change id, e.g.
// "main @ xqzvkqop" (or "@ xqzvkqop" without bookmarks).
func (jjProvider) Branch(dir string) string {
	out, err := jjRun(dir, "log", "--no-graph", "-r", "@", "-T", jjBranchTemplate)
	if err != nil {
		return ""
	}
	parts := strings.SplitN(strings.TrimSpace(out), "\x1f", 2)
	bookmarks := parts[0]
	cid := ""
	if len(parts) > 1 {
		cid = parts[1]
	}
	if isJJRootChange(cid) {
		cid = ""
	}
	switch {
	case bookmarks != "" && cid != "":
		return bookmarks + " @ " + cid
	case cid != "":
		return "@ " + cid
	case bookmarks != "":
		return bookmarks
	}
	return ""
}

func isJJRootChange(id string) bool {
	id = strings.TrimSpace(id)
	return id == "" || strings.Trim(id, "z") == ""
}

func isZeroCommitID(id string) bool {
	id = strings.TrimSpace(id)
	return id == "" || strings.Trim(id, "0") == ""
}

// Head returns the commit id of the working-copy parent (@-), or "" when the
// parent is the virtual root commit.
func (jjProvider) Head(dir string) string {
	out, err := jjRun(dir, "log", "--no-graph", "-r", "@-", "-T", jjParentTemplate)
	if err != nil {
		return ""
	}
	parts := strings.SplitN(strings.TrimSpace(out), "\x1f", 2)
	if len(parts) < 2 || isZeroCommitID(parts[0]) || isJJRootChange(parts[1]) {
		return ""
	}
	return strings.TrimSpace(parts[0])
}

func (jjProvider) ShortHead(dir string) string {
	out, err := jjRun(dir, "log", "--no-graph", "-r", "@-", "-T", jjParentTemplate)
	if err != nil {
		return ""
	}
	parts := strings.SplitN(strings.TrimSpace(out), "\x1f", 2)
	if len(parts) < 2 || isZeroCommitID(parts[0]) || isJJRootChange(parts[1]) {
		return ""
	}
	id := strings.TrimSpace(parts[0])
	if len(id) > 8 {
		id = id[:8]
	}
	return id
}

func (jjProvider) FirstParent(dir, sha string) string {
	if sha == "" {
		return ""
	}
	out, err := jjRun(dir, "log", "--no-graph", "-r", sha+"-", "-T", jjParentTemplate)
	if err != nil {
		return ""
	}
	parts := strings.SplitN(strings.TrimSpace(out), "\x1f", 2)
	if len(parts) < 2 || isZeroCommitID(parts[0]) || isJJRootChange(parts[1]) {
		return ""
	}
	return strings.TrimSpace(parts[0])
}

func (jjProvider) Show(dir, rel string) ([]string, bool) {
	return jjFileShow(dir, "@-", rel)
}

// ShowIndex for jj returns the working-copy parent version: there is no
// staging area, so the baseline is always @-.
func (jjProvider) ShowIndex(dir, rel string) ([]string, bool) {
	return jjFileShow(dir, "@-", rel)
}

func (jjProvider) ShowRef(dir, rev, rel string) ([]string, bool) {
	return jjFileShow(dir, jjRev(rev), rel)
}

func jjFileShow(dir, rev, rel string) ([]string, bool) {
	if rel == "" {
		return nil, false
	}
	out, err := jjRun(dir, "file", "show", "-r", rev, "--", rel)
	if err != nil {
		return nil, false
	}
	return splitJJLines(out), true
}

func splitJJLines(out string) []string {
	out = strings.TrimSuffix(out, "\n")
	if out == "" {
		return []string{}
	}
	lines := strings.Split(out, "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines
}

func (jjProvider) FileAt(dir, rev, rel string) ([]byte, bool) {
	if rel == "" {
		return nil, false
	}
	return jjRunBytes(dir, "file", "show", "-r", jjRev(rev), "--", rel)
}

// Changes reports the working-copy changes against its parent (@-). Every
// entry is unstaged (single-section Changes).
func (jjProvider) Changes(dir string) []git.Change {
	out, err := jjRun(dir, "diff", "--summary", "-r", "@")
	if err != nil {
		return nil
	}
	return parseJJSummary(out)
}

// parseJJSummary parses `jj diff --summary` lines ("M path", "A path",
// "D path", "R old -> new" or brace-form renames).
func parseJJSummary(out string) []git.Change {
	var res []git.Change
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimRight(ln, "\r")
		if len(ln) < 3 {
			continue
		}
		code := ln[0]
		if code != 'A' && code != 'M' && code != 'D' && code != 'R' && code != 'C' && code != 'T' {
			continue
		}
		if ln[1] != ' ' && ln[1] != '\t' {
			continue
		}
		rest := strings.TrimSpace(ln[2:])
		if rest == "" {
			continue
		}
		path, orig := rest, ""
		if code == 'R' || code == 'C' {
			path, orig = parseJJRename(rest)
		}
		if path == "" {
			continue
		}
		c := git.Change{Path: path, OrigPath: orig, X: ' ', Unstaged: true}
		switch code {
		case 'A':
			c.Code, c.Y = 'A', 'A'
		case 'D':
			c.Code, c.Y = 'D', 'D'
		case 'R', 'C':
			c.Code, c.Y = 'R', 'R'
		case 'T':
			c.Code, c.Y = 'M', 'M'
		default:
			c.Code, c.Y = 'M', 'M'
		}
		res = append(res, c)
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Path < res[j].Path })
	return res
}

func parseJJRename(rest string) (path, orig string) {
	if i := strings.Index(rest, " -> "); i >= 0 {
		return strings.TrimSpace(rest[i+4:]), strings.TrimSpace(rest[:i])
	}
	// Git-style brace form: prefix{old => new}suffix (checked before the plain
	// " => " form because it contains the same separator).
	if l := strings.Index(rest, "{"); l >= 0 {
		if r := strings.Index(rest[l:], "}"); r > 0 {
			inner := rest[l+1 : l+r]
			if k := strings.Index(inner, " => "); k >= 0 {
				pre, suf := rest[:l], rest[l+r+1:]
				oldMid := inner[:k]
				newMid := inner[k+4:]
				orig = strings.TrimSpace(collapseJJPath(pre + oldMid + suf))
				path = strings.TrimSpace(collapseJJPath(pre + newMid + suf))
				return path, orig
			}
		}
	}
	if i := strings.Index(rest, " => "); i >= 0 {
		return strings.TrimSpace(rest[i+4:]), strings.TrimSpace(rest[:i])
	}
	return rest, ""
}

func collapseJJPath(p string) string {
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	return p
}

func (jjProvider) IsUnmergedPath(dir, rel string) bool {
	out, err := jjRun(dir, "resolve", "--list")
	if err != nil {
		return false
	}
	for _, ln := range strings.Split(out, "\n") {
		fields := strings.Fields(strings.TrimSpace(ln))
		if len(fields) > 0 && fields[0] == rel {
			return true
		}
	}
	return false
}

// Log returns ancestors of the working-copy parent (newest first), with
// change ids and bookmarks attached to each commit.
func (jjProvider) Log(dir string, limit, skip int) []git.Commit {
	if limit <= 0 {
		limit = 10
	}
	args := []string{"log", "--no-graph", "-r", "::@-", "--limit", strconv.Itoa(limit)}
	if skip > 0 {
		args = append(args, "--skip", strconv.Itoa(skip))
	}
	args = append(args, "-T", jjLogTemplate)
	out, err := jjRun(dir, args...)
	if err != nil || out == "" {
		return nil
	}
	return parseJJLog(out)
}

func parseJJLog(out string) []git.Commit {
	var res []git.Commit
	for _, rec := range strings.Split(out, "\x1e") {
		rec = strings.Trim(rec, "\r\n")
		if rec == "" {
			continue
		}
		parts := strings.Split(rec, "\x1f")
		if len(parts) < 9 {
			continue
		}
		c := git.Commit{
			Hash:      strings.TrimSpace(parts[0]),
			Short:     strings.TrimSpace(parts[1]),
			Author:    strings.TrimSpace(parts[2]),
			Email:     strings.TrimSpace(parts[3]),
			Date:      parseJJTimestamp(parts[4]),
			ChangeID:  strings.TrimSpace(parts[5]),
			Bookmarks: strings.TrimSpace(parts[6]),
		}
		full := strings.TrimRight(parts[8], "\r\n")
		if full == "" {
			full = strings.TrimSpace(parts[7])
		}
		if full != "" {
			lines := strings.SplitN(full, "\n", 2)
			c.Subject = strings.TrimSpace(lines[0])
			if len(lines) > 1 {
				c.Body = strings.TrimSpace(lines[1])
			}
		}
		if c.Subject == "" {
			c.Subject = strings.TrimSpace(parts[7])
		}
		res = append(res, c)
	}
	return res
}

var jjFracRe = regexp.MustCompile(`(\.\d{3})\d+`)

func parseJJTimestamp(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	s = jjFracRe.ReplaceAllString(s, "$1")
	candidates := []string{s}
	if normalized := strings.Replace(s, " ", "T", 1); normalized != s {
		candidates = append(candidates, normalized)
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999 -07:00",
		"2006-01-02 15:04:05.999999999 -0700",
		"2006-01-02 15:04:05 -07:00",
		"2006-01-02 15:04:05 -0700",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
	}
	for _, cand := range candidates {
		for _, layout := range layouts {
			if t, err := time.Parse(layout, cand); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

func (jjProvider) CommitFiles(dir, sha string) []git.CommitFile {
	if sha == "" {
		return nil
	}
	out, err := jjRun(dir, "diff", "--summary", "-r", sha)
	if err != nil {
		return nil
	}
	changes := parseJJSummary(out)
	files := make([]git.CommitFile, 0, len(changes))
	for _, c := range changes {
		files = append(files, git.CommitFile{Path: c.Path, OldPath: c.OrigPath, Status: c.Code})
	}
	return files
}

func (jjProvider) CommitDiff(dir, sha, rel string) ([]string, []string, bool) {
	if sha == "" || rel == "" {
		return nil, nil, false
	}
	newLines, ok := jjFileShow(dir, sha, rel)
	if !ok {
		return nil, nil, false
	}
	oldLines, _ := jjFileShow(dir, sha+"-", rel)
	return oldLines, newLines, true
}

func (jjProvider) CreateCommit(dir, message string) (string, error) {
	if strings.TrimSpace(message) == "" {
		return "", errors.New("empty commit message")
	}
	out, err := jjRun(dir, "commit", "-m", message)
	if err != nil {
		return out, err
	}
	return strings.TrimSpace(out), nil
}

func (jjProvider) Stage(dir string, paths ...string) error { return ErrNotSupported }

func (jjProvider) Unstage(dir string, paths ...string) error { return ErrNotSupported }

func (jjProvider) StageAll(dir string) error { return ErrNotSupported }

func (jjProvider) UnstageAll(dir string) error { return ErrNotSupported }

func (jjProvider) CreateBranch(dir, name string) error { return ErrNotSupported }

func (jjProvider) Pull(dir string) git.RemoteOpResult {
	return git.RemoteOpResult{OK: false, Err: "pull is a Git-only operation; use `jj git fetch` in a terminal"}
}

func (jjProvider) Push(dir string) git.RemoteOpResult {
	return git.RemoteOpResult{OK: false, Err: "push is a Git-only operation; use `jj git push` in a terminal"}
}

func (jjProvider) Fetch(dir string) git.RemoteOpResult {
	return git.RemoteOpResult{OK: false, Err: "fetch is a Git-only operation; use `jj git fetch` in a terminal"}
}

func (jjProvider) RemoteURL(dir string) string { return git.RemoteURL(dir) }

// DiscardPath restores the working-copy version of rel from its parent with
// `jj restore`. The operation can be reverted with `jj undo`.
func (jjProvider) DiscardPath(dir, rel string, untracked bool) error {
	if rel == "" {
		return errors.New("empty path")
	}
	if untracked {
		return os.RemoveAll(filepath.Join(dir, filepath.FromSlash(rel)))
	}
	_, err := jjRun(dir, "restore", "--", rel)
	return err
}

// Undo reverts the last jj operation (`jj undo`).
func (jjProvider) Undo(dir string) error {
	_, err := jjRun(dir, "undo")
	return err
}

// Blame annotates the file at the working copy (@).
func (jjProvider) Blame(dir, rel string, line int) (git.BlameLine, bool) {
	if rel == "" || line < 1 {
		return git.BlameLine{}, false
	}
	out, err := jjRun(dir, "file", "annotate", "-r", "@", "-T", jjAnnotateTemplate, "--", rel)
	if err == nil && out != "" {
		for _, ln := range strings.Split(out, "\n") {
			ln = strings.TrimSuffix(ln, "\r")
			if ln == "" {
				continue
			}
			parts := strings.Split(ln, "\x1f")
			if len(parts) < 8 {
				continue
			}
			n, aerr := strconv.Atoi(strings.TrimSpace(parts[6]))
			if aerr != nil || n != line {
				continue
			}
			return git.BlameLine{
				Hash:    parts[0],
				Short:   parts[0],
				Author:  parts[1],
				Email:   parts[2],
				Time:    parseJJTimestamp(parts[3]),
				Summary: parts[5],
				Line:    line,
			}, true
		}
		if out != "" {
			// Template output present but the requested line was not found;
			// fall through to the default annotate format.
		}
	}
	def, derr := jjRun(dir, "file", "annotate", "-r", "@", "--", rel)
	if derr != nil || def == "" {
		return git.BlameLine{}, false
	}
	return parseJJDefaultAnnotate(def, line)
}

var jjAnnotateRe = regexp.MustCompile(`^(\S+)\s+(.+?)\s+(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}(?:\.\d+)?(?: ?[+-]\d{2}:?\d{2})?)\s+(\d+):\s?(.*)$`)

func parseJJDefaultAnnotate(out string, line int) (git.BlameLine, bool) {
	for _, ln := range strings.Split(out, "\n") {
		ln = strings.TrimSuffix(ln, "\r")
		m := jjAnnotateRe.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[4])
		if err != nil || n != line {
			continue
		}
		return git.BlameLine{
			Hash:   m[1],
			Short:  m[1],
			Author: strings.TrimSpace(m[2]),
			Time:   parseJJTimestamp(m[3]),
			Line:   line,
		}, true
	}
	return git.BlameLine{}, false
}

// Ignored delegates to the colocated git repository's ignore rules.
func (jjProvider) Ignored(dir string) map[string]bool { return git.Ignored(dir) }

// MetadataStamp fingerprints the jj operation heads plus the colocated git
// metadata (excluding the object stores, which grow without bound).
func (jjProvider) MetadataStamp(dir string) string {
	root := jjRepoRoot(dir)
	if root == "" {
		root = dir
	}
	jjDir := filepath.Join(root, ".jj")
	var sb strings.Builder
	sb.WriteString("jj:")
	base := filepath.Clean(jjDir)
	skip := map[string]bool{"store": true, "op_store": true, "index": true}
	_ = filepath.Walk(jjDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		rel, rerr := filepath.Rel(base, path)
		if rerr != nil {
			return nil
		}
		depth := strings.Count(filepath.ToSlash(rel), "/")
		if info.IsDir() {
			if rel != "." && (skip[info.Name()] || depth > 3) {
				return filepath.SkipDir
			}
			return nil
		}
		if depth > 4 {
			return nil
		}
		sb.WriteString(rel)
		sb.WriteByte('|')
		sb.WriteString(strconv.FormatInt(info.Size(), 10))
		sb.WriteByte('|')
		sb.WriteString(strconv.FormatInt(info.ModTime().UnixNano(), 10))
		sb.WriteByte(';')
		return nil
	})
	sb.WriteString("|git:")
	sb.WriteString(git.MetadataStamp(dir))
	return sb.String()
}

var (
	_ Provider = jjProvider{}
	_ Undoer   = jjProvider{}
)