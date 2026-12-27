package scm

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/git"
)

func TestParseJJSummary(t *testing.T) {
	out := "M src/main.go\nA docs/new.md\nD old.txt\nR old/name.txt -> new/name.txt\nR pkg/{a.go => b.go}\n"
	got := parseJJSummary(out)
	want := []git.Change{
		{Path: "docs/new.md", X: ' ', Y: 'A', Code: 'A', Unstaged: true},
		{Path: "new/name.txt", OrigPath: "old/name.txt", X: ' ', Y: 'R', Code: 'R', Unstaged: true},
		{Path: "old.txt", X: ' ', Y: 'D', Code: 'D', Unstaged: true},
		{Path: "pkg/b.go", OrigPath: "pkg/a.go", X: ' ', Y: 'R', Code: 'R', Unstaged: true},
		{Path: "src/main.go", X: ' ', Y: 'M', Code: 'M', Unstaged: true},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d changes, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("change %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if parseJJSummary("Resolving conflicts...\n") != nil {
		t.Fatalf("unexpected parse of status noise")
	}
}

func TestParseJJLog(t *testing.T) {
	rec1 := strings.Join([]string{
		"1111aaaa", "1111aaaa", "Alice", "alice@example.com", "2026-01-02 03:04:05 +0800",
		"chg1111", "main,dev", "first subject", "first subject\n\nbody line",
	}, "\x1f")
	rec2 := strings.Join([]string{
		"2222bbbb", "2222bbbb", "Bob", "bob@example.com", "2026-01-01 00:00:00.123456789 +08:00",
		"chg2222", "", "second", "second",
	}, "\x1f")
	out := rec1 + "\x1e" + rec2 + "\x1e"
	commits := parseJJLog(out)
	if len(commits) != 2 {
		t.Fatalf("got %d commits", len(commits))
	}
	c := commits[0]
	if c.Hash != "1111aaaa" || c.Short != "1111aaaa" || c.Author != "Alice" || c.ChangeID != "chg1111" ||
		c.Bookmarks != "main,dev" || c.Subject != "first subject" || c.Body != "body line" {
		t.Errorf("commit[0] = %+v", c)
	}
	if c.Date.Year() != 2026 || c.Date.Month() != time.January || c.Date.Day() != 2 {
		t.Errorf("date = %v", c.Date)
	}
	c2 := commits[1]
	if c2.ChangeID != "chg2222" || c2.Bookmarks != "" || c2.Subject != "second" || c2.Body != "" {
		t.Errorf("commit[1] = %+v", c2)
	}
}

func TestParseJJDefaultAnnotate(t *testing.T) {
	out := "abc12345 Alice 2026-01-02 03:04:05 +0800 1: first line\n" +
		"def67890 Bob Smith 2026-01-03 04:05:06 +0800 2: second line\n"
	b, ok := parseJJDefaultAnnotate(out, 2)
	if !ok {
		t.Fatal("parse failed")
	}
	if b.Hash != "def67890" || b.Author != "Bob Smith" || b.Time.Day() != 3 {
		t.Errorf("blame = %+v", b)
	}
}

func setupColocated(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".jj"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestDetectRules(t *testing.T) {
	restore := SetJJRunnerForTest(func(dir string, args ...string) (string, error) {
		return "", nil
	})
	defer restore()
	if !JJAvailable() {
		t.Fatal("expected JJAvailable with test runner")
	}

	colocated := setupColocated(t)
	if p := Detect(colocated, nil); p == nil || p.Name() != "jj" {
		t.Fatalf("colocated auto = %v", p)
	}
	if p := Detect(colocated, []string{"auto"}); p == nil || p.Name() != "jj" {
		t.Fatalf("colocated auto list = %v", p)
	}
	if p := Detect(colocated, []string{"git"}); p == nil || p.Name() != "git" {
		t.Fatalf("colocated git-only = %v", p)
	}
	sub := filepath.Join(colocated, "nested", "dir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if p := Detect(sub, nil); p == nil || p.Name() != "jj" {
		t.Fatalf("nested colocated = %v", p)
	}

	nonColocated := t.TempDir()
	if err := os.MkdirAll(filepath.Join(nonColocated, ".jj"), 0o755); err != nil {
		t.Fatal(err)
	}
	if p := Detect(nonColocated, nil); p != nil {
		t.Fatalf("non-colocated jj must be ignored, got %v", p)
	}
	if p := Detect(nonColocated, []string{"jj"}); p != nil {
		t.Fatalf("non-colocated jj with jj-only setting must be ignored, got %v", p)
	}

	plain := t.TempDir()
	if p := Detect(plain, nil); p != nil {
		t.Fatalf("plain dir = %v", p)
	}
}

func TestDetectGitRepoAndConfig(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	cmd := exec.Command("git", "init", "-q", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("git init failed: %v %s", err, out)
	}
	if p := Detect(dir, nil); p == nil || p.Name() != "git" {
		t.Fatalf("git repo detect = %v", p)
	}
	if p := Detect(dir, []string{"jj"}); p != nil {
		t.Fatalf("git repo with jj-only setting = %v", p)
	}
}

func TestJJProviderFakeRunner(t *testing.T) {
	dir := setupColocated(t)
	var calls []string
	restore := SetJJRunnerForTest(func(d string, args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		joined := strings.Join(args, " ")
		switch {
		case args[0] == "log" && strings.Contains(joined, "bookmarks.map") && strings.Contains(joined, "-r @ "):
			return "main\x1fxqzvkqop", nil
		case args[0] == "log" && joined == "log --no-graph -r @- -T "+jjParentTemplate:
			return "abc123def456\x1fparentchg", nil
		case args[0] == "log" && strings.Contains(joined, "::@-"):
			rec := strings.Join([]string{
				"abc123def456", "abc123de", "Alice", "alice@example.com", "2026-01-02 03:04:05 +0800",
				"kxqzvkqo", "main", "Add feature", "Add feature\n\nDetails",
			}, "\x1f")
			return rec + "\x1e", nil
		case args[0] == "diff" && strings.Contains(joined, "--summary") && strings.Contains(joined, "-r @"):
			return "M notes.txt\nA added.txt\n", nil
		case args[0] == "diff" && strings.Contains(joined, "--summary"):
			return "M notes.txt\n", nil
		case args[0] == "file" && args[1] == "show":
			rev := ""
			rel := ""
			for i := 0; i < len(args); i++ {
				if args[i] == "-r" && i+1 < len(args) {
					rev = args[i+1]
				}
				if args[i] == "--" && i+1 < len(args) {
					rel = args[i+1]
				}
			}
			if rev == "@-" && rel == "notes.txt" {
				return "base line\n", nil
			}
			if rev == "abc123def456-" && rel == "notes.txt" {
				return "old\n", nil
			}
			if rev == "abc123def456" && rel == "notes.txt" {
				return "new\n", nil
			}
			return "", os.ErrNotExist
		case args[0] == "commit":
			return "Working copy now at: newchange\n", nil
		case args[0] == "restore":
			return "", nil
		case args[0] == "undo":
			return "", nil
		}
		return "", nil
	})
	defer restore()

	p := JJ()
	if p.Name() != "jj" || p.SupportsStaging() {
		t.Fatalf("provider metadata wrong")
	}
	if got := p.Branch(dir); got != "main @ xqzvkqop" {
		t.Errorf("Branch = %q", got)
	}
	if got := p.Head(dir); got != "abc123def456" {
		t.Errorf("Head = %q", got)
	}
	if got := p.ShortHead(dir); got != "abc123de" {
		t.Errorf("ShortHead = %q", got)
	}
	changes := p.Changes(dir)
	if len(changes) != 2 || changes[1].Path != "notes.txt" || changes[1].Code != 'M' || !changes[1].Unstaged || changes[1].Staged {
		t.Errorf("Changes = %+v", changes)
	}
	commits := p.Log(dir, 5, 0)
	if len(commits) != 1 || commits[0].ChangeID != "kxqzvkqo" || commits[0].Bookmarks != "main" || commits[0].Body != "Details" {
		t.Errorf("Log = %+v", commits)
	}
	if lines, ok := p.Show(dir, "notes.txt"); !ok || len(lines) != 1 || lines[0] != "base line" {
		t.Errorf("Show = %v %v", lines, ok)
	}
	if lines, ok := p.ShowRef(dir, "HEAD", "notes.txt"); !ok || lines[0] != "base line" {
		t.Errorf("ShowRef HEAD = %v %v", lines, ok)
	}
	old, cur, ok := p.CommitDiff(dir, "abc123def456", "notes.txt")
	if !ok || len(old) != 1 || old[0] != "old" || len(cur) != 1 || cur[0] != "new" {
		t.Errorf("CommitDiff = %v %v %v", old, cur, ok)
	}
	files := p.CommitFiles(dir, "abc123def456")
	if len(files) != 1 || files[0].Path != "notes.txt" || files[0].Status != 'M' {
		t.Errorf("CommitFiles = %+v", files)
	}
	if err := p.Stage(dir, "notes.txt"); !IsNotSupported(err) {
		t.Errorf("Stage err = %v", err)
	}
	if err := p.CreateBranch(dir, "x"); !IsNotSupported(err) {
		t.Errorf("CreateBranch err = %v", err)
	}
	if err := p.DiscardPath(dir, "notes.txt", false); err != nil {
		t.Errorf("DiscardPath: %v", err)
	}
	u, ok := p.(Undoer)
	if !ok {
		t.Fatal("jj provider must implement Undoer")
	}
	if err := u.Undo(dir); err != nil {
		t.Errorf("Undo: %v", err)
	}
	if _, err := p.CreateCommit(dir, "msg"); err != nil {
		t.Errorf("CreateCommit: %v", err)
	}
	foundRestore, foundUndo, foundCommit := false, false, false
	for _, c := range calls {
		if c == "restore -- notes.txt" {
			foundRestore = true
		}
		if c == "undo" {
			foundUndo = true
		}
		if c == "commit -m msg" {
			foundCommit = true
		}
	}
	if !foundRestore || !foundUndo || !foundCommit {
		t.Errorf("calls = %v", calls)
	}
}

func TestJJRootHandling(t *testing.T) {
	dir := setupColocated(t)
	restore := SetJJRunnerForTest(func(d string, args ...string) (string, error) {
		joined := strings.Join(args, " ")
		if args[0] == "log" && strings.Contains(joined, "-r @-") {
			return "0000000000000000000000000000000000000000\x1fzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", nil
		}
		if args[0] == "log" && strings.Contains(joined, "-r @ ") {
			return "\x1fzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", nil
		}
		return "", nil
	})
	defer restore()
	p := JJ()
	if h := p.Head(dir); h != "" {
		t.Errorf("root Head = %q, want empty", h)
	}
	if sh := p.ShortHead(dir); sh != "" {
		t.Errorf("root ShortHead = %q, want empty", sh)
	}
	if b := p.Branch(dir); b != "" {
		t.Errorf("root Branch = %q, want empty", b)
	}
}

func TestJJCreateCommitRejectsEmptyMessage(t *testing.T) {
	dir := setupColocated(t)
	restore := SetJJRunnerForTest(func(string, ...string) (string, error) { return "", nil })
	defer restore()
	if _, err := JJ().CreateCommit(dir, "   "); err == nil {
		t.Fatal("expected error for empty message")
	}
}