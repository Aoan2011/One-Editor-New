package git

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// outputErr runs a git command and returns combined output plus a short error
// containing the first useful lines of output.
func outputErr(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	text := out.String()
	if err != nil {
		return text, errors.New(gitErrText(text, err))
	}
	return text, nil
}

func gitErrText(text string, err error) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		if err != nil {
			return err.Error()
		}
		return "git failed"
	}
	lines := strings.Split(trimmed, "\n")
	// Prefer lines that carry the actual error over hints ("hint: ...").
	var useful []string
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "hint:") {
			continue
		}
		useful = append(useful, t)
	}
	if len(useful) == 0 {
		useful = lines
	}
	if len(useful) > 4 {
		useful = useful[len(useful)-4:]
	}
	return strings.Join(useful, "; ")
}

// RepoRoot returns the git top-level working tree containing dir, or "".
func RepoRoot(dir string) string {
	if dir == "" {
		return ""
	}
	out, err := run(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	root := strings.TrimSpace(out)
	if root == "" {
		return ""
	}
	if abs, err := filepath.Abs(root); err == nil {
		return abs
	}
	return root
}

// HasHead reports whether the repository has at least one commit.
func HasHead(dir string) bool {
	if dir == "" {
		return false
	}
	_, err := run(dir, "rev-parse", "--verify", "-q", "HEAD")
	return err == nil
}

// Head returns the full SHA of HEAD, or "" when unavailable.
func Head(dir string) string {
	if dir == "" {
		return ""
	}
	out, err := run(dir, "rev-parse", "--verify", "-q", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// ShortHead returns the abbreviated HEAD SHA.
func ShortHead(dir string) string {
	if dir == "" {
		return ""
	}
	out, err := run(dir, "rev-parse", "--short", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Change is one path reported by `git status --porcelain=v1`.
type Change struct {
	Path      string
	OrigPath  string
	X, Y      byte
	Code      byte // display badge: M A D R U !
	Staged    bool // index differs from HEAD
	Unstaged  bool // working tree differs from index
	Untracked bool
	Unmerged  bool
}

// Changes returns the detailed status entries sorted by path.
func Changes(dir string) []Change {
	if dir == "" {
		return nil
	}
	out, err := run(dir, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil || out == "" {
		return nil
	}
	fields := strings.Split(out, "\x00")
	var res []Change
	for i := 0; i < len(fields); i++ {
		rec := fields[i]
		if len(rec) < 4 {
			continue
		}
		x, y := rec[0], rec[1]
		path := rec[3:]
		orig := ""
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			if i+1 < len(fields) {
				i++
				orig = fields[i]
			}
		}
		c := Change{Path: path, OrigPath: orig, X: x, Y: y, Code: displayCode(x, y)}
		switch {
		case x == '?' && y == '?':
			c.Untracked, c.Unstaged = true, true
		case isUnmergedXY(x, y):
			c.Unmerged = true
		default:
			c.Staged = x != ' ' && x != '?' && x != '!'
			c.Unstaged = y != ' ' && y != '?'
		}
		res = append(res, c)
	}
	sort.Slice(res, func(a, b int) bool { return res[a].Path < res[b].Path })
	return res
}

func isUnmergedXY(x, y byte) bool {
	switch string([]byte{x, y}) {
	case "DD", "AU", "UD", "UA", "DU", "AA", "UU":
		return true
	}
	return false
}

// IsUnmergedPath reports whether rel is currently in a conflicted state.
func IsUnmergedPath(dir, rel string) bool {
	for _, c := range Changes(dir) {
		if c.Path == rel {
			return c.Unmerged
		}
	}
	return false
}

// Stage adds the given repository-relative paths (files or directories) to
// the index, including untracked files and deletions.
func Stage(dir string, paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := outputErr(dir, append([]string{"add", "-A", "--"}, paths...)...)
	return err
}

// Unstage removes the given paths from the index (back to HEAD, or to
// untracked when there is no HEAD yet).
func Unstage(dir string, paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	if HasHead(dir) {
		_, err := outputErr(dir, append([]string{"reset", "-q", "HEAD", "--"}, paths...)...)
		return err
	}
	_, err := outputErr(dir, append([]string{"rm", "--cached", "-r", "-q", "--ignore-unmatch", "--"}, paths...)...)
	return err
}

// StageAll stages every change in the working tree.
func StageAll(dir string) error {
	_, err := outputErr(dir, "add", "-A")
	return err
}

// UnstageAll unstages everything (works before the first commit too).
func UnstageAll(dir string) error {
	if HasHead(dir) {
		_, err := outputErr(dir, "reset", "-q", "HEAD")
		return err
	}
	_, err := outputErr(dir, "rm", "--cached", "-r", "-q", "--ignore-unmatch", ".")
	return err
}

// DiscardPath reverts working-tree changes for one path. Untracked files are
// removed; tracked files are restored from the index. Unmerged paths are
// skipped (callers handle conflict resolution separately).
func DiscardPath(dir, rel string, untracked bool) error {
	if untracked {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		return os.RemoveAll(full)
	}
	_, err := outputErr(dir, "checkout", "--", rel)
	if err != nil {
		// Fall back to restore for older git or deleted-from-index files.
		_, err2 := outputErr(dir, "restore", "--worktree", "--", rel)
		if err2 == nil {
			return nil
		}
		return err
	}
	return nil
}

// CreateCommit records the staged changes with message.
func CreateCommit(dir, message string) (string, error) {
	if strings.TrimSpace(message) == "" {
		return "", errors.New("empty commit message")
	}
	out, err := outputErr(dir, "commit", "-m", message)
	if err != nil {
		return out, err
	}
	return strings.TrimSpace(out), nil
}

// Commit describes one entry of `git log`. ChangeID and Bookmarks are only
// populated by the Jujutsu provider (change id and working copy bookmarks).
type Commit struct {
	Hash      string
	Short     string
	Author    string
	Email     string
	Date      time.Time
	Subject   string
	Body      string
	ChangeID  string
	Bookmarks string
}

// Log returns up to limit commits starting at skip (newest first).
func Log(dir string, limit, skip int) []Commit {
	if dir == "" || !HasHead(dir) {
		return nil
	}
	if limit <= 0 {
		limit = 10
	}
	const sep, recSep = "\x1f", "\x1e"
	format := "%H" + sep + "%h" + sep + "%an" + sep + "%ae" + sep + "%aI" + sep + "%s" + sep + "%b" + recSep
	args := []string{"log", "-n", strconv.Itoa(limit), "--format=" + format}
	if skip > 0 {
		args = append(args, "--skip", strconv.Itoa(skip))
	}
	out, err := run(dir, args...)
	if err != nil || out == "" {
		return nil
	}
	var res []Commit
	for _, rec := range strings.Split(out, recSep) {
		rec = strings.TrimLeft(rec, "\n\r")
		if rec == "" {
			continue
		}
		parts := strings.Split(rec, sep)
		if len(parts) < 6 {
			continue
		}
		c := Commit{Hash: parts[0], Short: parts[1], Author: parts[2], Email: parts[3], Subject: parts[5]}
		if t, err := time.Parse(time.RFC3339, parts[4]); err == nil {
			c.Date = t
		}
		if len(parts) > 6 {
			c.Body = strings.TrimRight(parts[6], "\n")
		}
		res = append(res, c)
	}
	return res
}

// CommitFile is one file changed by a commit.
type CommitFile struct {
	Path    string
	OldPath string
	Status  byte // A M D R C T
	Binary  bool
}

// CommitFiles lists files changed by sha (relative to its first parent).
func CommitFiles(dir, sha string) []CommitFile {
	if dir == "" || sha == "" {
		return nil
	}
	out, err := run(dir, "diff-tree", "--no-commit-id", "--root", "-r", "-z", "--name-status", "-M", sha)
	if err != nil || out == "" {
		return nil
	}
	toks := strings.Split(out, "\x00")
	var res []CommitFile
	for i := 0; i < len(toks); i++ {
		status := toks[i]
		if status == "" {
			continue
		}
		code := status[0]
		getPath := func() string {
			if i+1 < len(toks) {
				i++
				return toks[i]
			}
			return ""
		}
		switch code {
		case 'R', 'C':
			old := getPath()
			newp := getPath()
			res = append(res, CommitFile{Path: newp, OldPath: old, Status: code})
		default:
			p := getPath()
			res = append(res, CommitFile{Path: p, Status: code})
		}
	}
	return res
}

// CommitDiff loads old and new versions of rel in commit sha (first parent
// compared).
func CommitDiff(dir, sha, rel string) ([]string, []string, bool) {
	if dir == "" || sha == "" || rel == "" {
		return nil, nil, false
	}
	var newLines []string
	if data, ok := FileAt(dir, sha, rel); ok {
		newLines = splitLines(data)
	} else {
		return nil, nil, false
	}
	var oldLines []string
	parent := FirstParent(dir, sha)
	if parent != "" {
		if data, ok := FileAt(dir, parent, rel); ok {
			oldLines = splitLines(data)
		}
	}
	return oldLines, newLines, true
}

// FirstParent returns the first parent sha of a commit, or "" for root.
func FirstParent(dir, sha string) string {
	if dir == "" || sha == "" {
		return ""
	}
	out, err := run(dir, "rev-parse", "--verify", "-q", sha+"^")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// ShowIndex returns the lines of rel from the index (staged version).
func ShowIndex(dir, rel string) ([]string, bool) {
	if dir == "" || rel == "" {
		return nil, false
	}
	out, err := run(dir, "show", ":"+rel)
	if err != nil {
		return nil, false
	}
	return splitTextLines(out), true
}

// ShowRef returns the lines of rel at revision rev.
func ShowRef(dir, rev, rel string) ([]string, bool) {
	if dir == "" || rev == "" || rel == "" {
		return nil, false
	}
	out, err := run(dir, "show", rev+":"+rel)
	if err != nil {
		return nil, false
	}
	return splitTextLines(out), true
}

// FileAt returns the raw bytes of rel at revision rev.
func FileAt(dir, rev, rel string) ([]byte, bool) {
	if dir == "" || rev == "" || rel == "" {
		return nil, false
	}
	cmd := exec.Command("git", "-C", dir, "show", rev+":"+rel)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, false
	}
	return out.Bytes(), true
}

func splitTextLines(out string) []string {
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

func splitLines(data []byte) []string {
	return splitTextLines(string(data))
}

// CreateBranch creates and switches to a new branch.
func CreateBranch(dir, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("empty branch name")
	}
	if _, err := outputErr(dir, "switch", "-c", name); err != nil {
		_, err2 := outputErr(dir, "checkout", "-b", name)
		return err2
	}
	return nil
}

// RemoteOpResult carries the combined output of a network git operation.
type RemoteOpResult struct {
	OK     bool
	Output string
	Err    string
	Auth   bool
}

func classifyNet(op string, dir string) RemoteOpResult {
	text, err := outputErr(dir, op)
	if err == nil {
		return RemoteOpResult{OK: true, Output: strings.TrimSpace(text)}
	}
	msg := err.Error()
	if strings.Contains(text, msg) && strings.TrimSpace(text) != "" {
		msg = gitErrText(text, err)
	}
	auth := IsAuthFailure(msg + " " + text)
	return RemoteOpResult{OK: false, Err: msg, Output: strings.TrimSpace(text), Auth: auth}
}

// IsAuthFailure reports whether git output indicates a credential or
// permission failure rather than a network or merge problem.
func IsAuthFailure(text string) bool {
	low := strings.ToLower(text)
	return strings.Contains(low, "authentication failed") ||
		strings.Contains(low, "could not read username") ||
		strings.Contains(low, "could not read password") ||
		strings.Contains(low, "permission denied") ||
		strings.Contains(low, "terminal prompts disabled") ||
		strings.Contains(low, "access denied") ||
		strings.Contains(low, "invalid username or password") ||
		strings.Contains(low, "401 unauthorized") ||
		strings.Contains(low, "403 forbidden") ||
		strings.Contains(low, "repository not found") ||
		strings.Contains(low, "remote: not found")
}

// Pull runs `git pull` and classifies failures.
func Pull(dir string) RemoteOpResult { return classifyNet("pull", dir) }

// Push runs `git push` and classifies failures.
func Push(dir string) RemoteOpResult { return classifyNet("push", dir) }

// Fetch runs `git fetch` and classifies failures.
func Fetch(dir string) RemoteOpResult { return classifyNet("fetch", dir) }

// RemoteURL returns origin's URL, or "".
func RemoteURL(dir string) string {
	if dir == "" {
		return ""
	}
	out, err := run(dir, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// BlameLine is one line of `git blame --porcelain` output.
type BlameLine struct {
	Hash    string
	Short   string
	Author  string
	Email   string
	Time    time.Time
	Summary string
	Line    int // final line number (1-based)
}

// Blame returns blame information for rel at the given 1-based line.
func Blame(dir, rel string, line int) (BlameLine, bool) {
	if dir == "" || rel == "" || line < 1 {
		return BlameLine{}, false
	}
	out, err := run(dir, "blame", "--porcelain", "-L", fmt.Sprintf("%d,%d", line, line), "--", rel)
	if err != nil || out == "" {
		return BlameLine{}, false
	}
	var b BlameLine
	b.Line = line
	for _, ln := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(ln, "author "):
			b.Author = strings.TrimPrefix(ln, "author ")
		case strings.HasPrefix(ln, "author-mail "):
			b.Email = strings.Trim(strings.TrimPrefix(ln, "author-mail "), "<>")
		case strings.HasPrefix(ln, "author-time "):
			if sec, err := strconv.ParseInt(strings.TrimPrefix(ln, "author-time "), 10, 64); err == nil {
				b.Time = time.Unix(sec, 0)
			}
		case strings.HasPrefix(ln, "summary "):
			b.Summary = strings.TrimPrefix(ln, "summary ")
		case strings.HasPrefix(ln, "\t"):
			// Content line ends the header block.
			if b.Hash == "" {
				fields := strings.Fields(ln)
				if len(fields) > 0 {
					b.Hash = fields[0]
					if len(fields[0]) > 8 {
						b.Short = fields[0][:8]
					} else {
						b.Short = fields[0]
					}
				}
			}
			if b.Hash != "" {
				return b, true
			}
		default:
			fields := strings.Fields(ln)
			if b.Hash == "" && len(fields) >= 1 && isHex(fields[0]) && len(fields[0]) >= 8 {
				b.Hash = fields[0]
				if len(b.Hash) > 8 {
					b.Short = b.Hash[:8]
				} else {
					b.Short = b.Hash
				}
			}
		}
	}
	if b.Hash == "" {
		return BlameLine{}, false
	}
	return b, true
}

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

// RelativeTime renders t as a short relative age ("3 days ago").
func RelativeTime(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	if d < 0 {
		d = -d
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		n := int(d.Minutes())
		if n == 1 {
			return "1 minute ago"
		}
		return fmt.Sprintf("%d minutes ago", n)
	case d < 24*time.Hour:
		n := int(d.Hours())
		if n == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", n)
	case d < 30*24*time.Hour:
		n := int(d.Hours() / 24)
		if n == 1 {
			return "1 day ago"
		}
		return fmt.Sprintf("%d days ago", n)
	case d < 365*24*time.Hour:
		n := int(d.Hours() / (24 * 30))
		if n <= 1 {
			return "1 month ago"
		}
		return fmt.Sprintf("%d months ago", n)
	default:
		n := int(d.Hours() / (24 * 365))
		if n <= 1 {
			return "1 year ago"
		}
		return fmt.Sprintf("%d years ago", n)
	}
}

// MetadataStamp summarizes the repository metadata files that change on
// index/HEAD/ref updates. It is used by the polling fallback watcher, which
// runs on the UI loop every second, so the git directory is resolved by
// walking the filesystem instead of spawning git.
func MetadataStamp(dir string) string {
	if dir == "" {
		return ""
	}
	gitDir := resolveGitDir(dir)
	if gitDir == "" {
		return ""
	}
	var sb strings.Builder
	add := func(path string) {
		fi, err := os.Stat(path)
		if err != nil {
			return
		}
		fmt.Fprintf(&sb, "%s|%d|%d;", filepath.Base(path), fi.Size(), fi.ModTime().UnixNano())
	}
	add(filepath.Join(gitDir, "index"))
	add(filepath.Join(gitDir, "HEAD"))
	add(filepath.Join(gitDir, "FETCH_HEAD"))
	add(filepath.Join(gitDir, "packed-refs"))
	add(filepath.Join(gitDir, "logs", "HEAD"))
	// Walk loose refs and reflogs (small trees in normal repositories).
	for _, sub := range []string{"refs", "logs"} {
		base := filepath.Join(gitDir, sub)
		_ = filepath.Walk(base, func(path string, info os.FileInfo, err error) error {
			if err != nil || info == nil || info.IsDir() {
				return nil
			}
			fmt.Fprintf(&sb, "%s|%d|%d;", path, info.Size(), info.ModTime().UnixNano())
			return nil
		})
	}
	return sb.String()
}

// resolveGitDir finds the .git directory for dir without running git: it walks
// up looking for a .git directory or a worktree/submodule .git file. Only
// unusual layouts (for example GIT_DIR pointing elsewhere) fall back to git.
func resolveGitDir(dir string) string {
	cur, err := filepath.Abs(dir)
	if err != nil {
		cur = dir
	}
	for {
		dotGit := filepath.Join(cur, ".git")
		if fi, err := os.Stat(dotGit); err == nil {
			if fi.IsDir() {
				return dotGit
			}
			if data, err := os.ReadFile(dotGit); err == nil {
				line := strings.TrimSpace(string(data))
				if strings.HasPrefix(line, "gitdir:") {
					p := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
					if p != "" {
						if !filepath.IsAbs(p) {
							p = filepath.Join(cur, p)
						}
						return filepath.Clean(p)
					}
				}
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	if out, err := run(dir, "rev-parse", "--absolute-git-dir"); err == nil {
		return strings.TrimSpace(out)
	}
	return ""
}
