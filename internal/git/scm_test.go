package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestChangesStageUnstageDiscardAndCommit(t *testing.T) {
	if !Available() {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// Before the first commit staging and unstaging still work.
	if err := Stage(dir, "a.txt"); err != nil {
		t.Fatalf("Stage on unborn repo: %v", err)
	}
	if cs := Changes(dir); len(cs) != 1 || !cs[0].Staged || cs[0].Code != 'A' {
		t.Fatalf("after first stage: %+v", cs)
	}
	if err := Unstage(dir, "a.txt"); err != nil {
		t.Fatalf("Unstage unborn: %v", err)
	}
	if cs := Changes(dir); len(cs) != 1 || !cs[0].Untracked {
		t.Fatalf("after unstage unborn: %+v", cs)
	}
	if _, err := CreateCommit(dir, "nothing"); err == nil {
		// Nothing staged: git commit fails, nothing recorded.
		if HasHead(dir) {
			t.Fatal("commit should not create HEAD without staged files")
		}
	}
	if err := StageAll(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateCommit(dir, "init"); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if !HasHead(dir) || Branch(dir) != "main" {
		t.Fatalf("head/branch missing: %q %q", Head(dir), Branch(dir))
	}
	// Modify tracked and add untracked + stage one.
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\nTWO\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("x\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cs := Changes(dir)
	if len(cs) != 2 {
		t.Fatalf("changes = %+v", cs)
	}
	for _, c := range cs {
		if c.Path == "a.txt" && (!c.Unstaged || c.Untracked || c.Code != 'M') {
			t.Errorf("a.txt change = %+v", c)
		}
		if c.Path == "new.txt" && (!c.Untracked || c.Code != '?') {
			t.Errorf("new.txt change = %+v", c)
		}
	}
	if err := Stage(dir, "a.txt"); err != nil {
		t.Fatal(err)
	}
	cs = Changes(dir)
	for _, c := range cs {
		if c.Path == "a.txt" && (!c.Staged || c.Unstaged) {
			t.Errorf("staged a.txt = %+v", c)
		}
	}
	// Discard untracked deletes it; discard tracked restores the index version.
	if err := DiscardPath(dir, "new.txt", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); !os.IsNotExist(err) {
		t.Fatalf("untracked file still exists: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\nTHREE\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := DiscardPath(dir, "a.txt", false); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "a.txt"))
	if strings.ReplaceAll(string(got), "\r\n", "\n") != "one\nTWO\n" {
		t.Fatalf("discard tracked = %q, want staged TWO", got)
	}
	if _, err := CreateCommit(dir, ""); err == nil {
		t.Fatal("empty commit message should fail")
	}
	if _, err := CreateCommit(dir, "second"); err != nil {
		t.Fatal(err)
	}
	log := Log(dir, 10, 0)
	if len(log) != 2 || log[0].Subject != "second" || log[1].Subject != "init" || log[0].Author == "" {
		t.Fatalf("log = %+v", log)
	}
	if page := Log(dir, 1, 1); len(page) != 1 || page[0].Subject != "init" {
		t.Fatalf("paged log = %+v", page)
	}
	files := CommitFiles(dir, log[0].Hash)
	if len(files) != 1 || files[0].Path != "a.txt" || files[0].Status != 'M' {
		t.Fatalf("commit files = %+v", files)
	}
	old, cur, ok := CommitDiff(dir, log[0].Hash, "a.txt")
	if !ok || len(old) != 2 || old[1] != "two" || cur[1] != "TWO" {
		t.Fatalf("commit diff = %v / %v ok=%v", old, cur, ok)
	}
	// Index baseline and HEAD baseline reads.
	idx, ok := ShowIndex(dir, "a.txt")
	if !ok || len(idx) != 2 || idx[1] != "TWO" {
		t.Fatalf("ShowIndex = %v ok=%v", idx, ok)
	}
	head, ok := ShowRef(dir, "HEAD", "a.txt")
	if !ok || head[1] != "TWO" {
		t.Fatalf("ShowRef = %v ok=%v", head, ok)
	}
}

func TestCommittedIndexFileClearsStagingDiff(t *testing.T) {
	if !Available() {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(dir, "f.txt"), []byte("a\n"), 0644)
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-q", "-m", "init")
	os.WriteFile(filepath.Join(dir, "f.txt"), []byte("a\nb\n"), 0644)
	if err := Stage(dir, "f.txt"); err != nil {
		t.Fatal(err)
	}
	if cs := Changes(dir); len(cs) != 1 || !cs[0].Staged || cs[0].Unstaged {
		t.Fatalf("staged change = %+v", cs)
	}
	// The index now matches the worktree, so a worktree-vs-index diff is empty.
	idx, ok := ShowIndex(dir, "f.txt")
	if !ok || len(idx) != 2 || idx[1] != "b" {
		t.Fatalf("index = %v", idx)
	}
	// New branch.
	if err := CreateBranch(dir, "feature"); err != nil {
		t.Fatal(err)
	}
	if b := Branch(dir); b != "feature" {
		t.Fatalf("branch = %q, want feature", b)
	}
	if err := CreateBranch(dir, " "); err == nil {
		t.Fatal("empty branch name should fail")
	}
}

func TestBlameMetadataStampAndAuthDetection(t *testing.T) {
	if !Available() {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(dir, "blame.txt"), []byte("first\nsecond\n"), 0644)
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-q", "-m", "add blame file")
	b, ok := Blame(dir, "blame.txt", 2)
	if !ok {
		t.Fatal("blame failed")
	}
	if b.Author != "Test" || b.Email != "test@example.com" || b.Summary != "add blame file" || b.Time.IsZero() || b.Hash == "" {
		t.Fatalf("blame = %+v", b)
	}
	if b2, ok := Blame(dir, "blame.txt", 99); ok {
		t.Fatalf("out-of-range blame succeeded: %+v", b2)
	}
	stamp1 := MetadataStamp(dir)
	if stamp1 == "" {
		t.Fatal("empty metadata stamp")
	}
	os.WriteFile(filepath.Join(dir, "blame.txt"), []byte("first\nchanged\n"), 0644)
	gitCmd(t, dir, "add", "blame.txt")
	stamp2 := MetadataStamp(dir)
	if stamp1 == stamp2 {
		t.Fatal("metadata stamp did not change after staging")
	}
	if !IsAuthFailure("fatal: Authentication failed for 'https://github.com/x/y.git'") ||
		!IsAuthFailure("remote: Permission denied") || IsAuthFailure("CONFLICT (content): Merge conflict in a") {
		t.Fatal("auth classification mismatch")
	}
	if root := RepoRoot(dir); root == "" {
		t.Fatal("RepoRoot empty")
	}
}

func TestMetadataStampResolvesGitDirWithoutSpawningGit(t *testing.T) {
	if !Available() {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q", "-b", "main")
	sub := filepath.Join(dir, "nested", "dir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	rootStamp := MetadataStamp(dir)
	subStamp := MetadataStamp(sub)
	if rootStamp == "" || rootStamp != subStamp {
		t.Fatalf("stamps differ: root=%q sub=%q", rootStamp, subStamp)
	}
	// With no git on PATH the fast filesystem walk still resolves .git.
	t.Setenv("PATH", "")
	if got := MetadataStamp(dir); got != rootStamp {
		t.Fatalf("stamp without git on PATH = %q, want %q", got, rootStamp)
	}
}

func TestDiffTextCollapseSplitAndHunks(t *testing.T) {
	old := []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}
	cur := []string{"one", "two", "three", "FOUR", "five", "six", "seven", "eight", "nine", "ten", "eleven"}
	full := DiffText(old, cur)
	added, deleted := DiffStats(full)
	if added != 2 || deleted != 1 {
		t.Fatalf("stats = +%d -%d rows=%+v", added, deleted, full)
	}
	vis := CollapseDiff(full, 1)
	var gaps []DiffRow
	for _, r := range vis {
		if r.Kind == DiffGap {
			gaps = append(gaps, r)
		}
	}
	if len(gaps) == 0 {
		t.Fatalf("no gap rows in %+v", vis)
	}
	for _, g := range gaps {
		if g.Gap != g.FullEnd-g.FullStart || g.FullStart < 0 || g.FullEnd > len(full) {
			t.Fatalf("bad gap %+v", g)
		}
	}
	starts := HunkStarts(vis)
	if len(starts) != 2 || starts[0] != 2 || starts[1] != 7 {
		t.Fatalf("hunk starts = %v", starts)
	}
	split := SplitRows(full)
	left, right := 0, 0
	for _, sp := range split {
		if sp.Left != nil {
			left++
		}
		if sp.Right != nil {
			right++
		}
	}
	if left != len(old) || right != len(cur) {
		t.Fatalf("split sides = %d/%d, want %d/%d", left, right, len(old), len(cur))
	}
	// Deletion-only change and empty baseline.
	del := DiffText([]string{"a", "b"}, []string{"a"})
	if a, d := DiffStats(del); a != 0 || d != 1 {
		t.Fatalf("delete stats = +%d -%d", a, d)
	}
	all := DiffText(nil, []string{"x", "y"})
	if a, d := DiffStats(all); a != 2 || d != 0 {
		t.Fatalf("add stats = +%d -%d", a, d)
	}
	now := time.Now()
	if got := RelativeTime(now.Add(-48*time.Hour), now); !strings.Contains(got, "2 days ago") {
		t.Fatalf("RelativeTime = %q", got)
	}
	if got := RelativeTime(now.Add(-30*time.Second), now); got != "just now" {
		t.Fatalf("RelativeTime recent = %q", got)
	}
}
