package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDiffLinesMarksAddedModifiedDeleted(t *testing.T) {
	old := []string{"a", "b", "c", "d"}
	cur := []string{"a", "B", "c", "new", "d", "tail"}
	d := DiffLines(old, cur)
	want := []Mark{MarkNone, MarkModified, MarkNone, MarkAdded, MarkNone, MarkAdded}
	for i, w := range want {
		if d.Marks[i] != w {
			t.Errorf("mark[%d] = %v, want %v (all=%v)", i, d.Marks[i], w, d.Marks)
		}
	}
	// "x" was removed between "a" and "b".
	d2 := DiffLines([]string{"a", "x", "b"}, []string{"a", "b"})
	if len(d2.Marks) != 2 || d2.Marks[0] != MarkNone || d2.Marks[1] != MarkNone {
		t.Fatalf("marks = %v", d2.Marks)
	}
	if !d2.DeletedAfter[0] {
		t.Errorf("deletion after line 0 not recorded: %v", d2.DeletedAfter)
	}
}

func TestDiffLinesEmptyBaselineAllAdded(t *testing.T) {
	d := DiffLines(nil, []string{"one", "two"})
	if d.Marks[0] != MarkAdded || d.Marks[1] != MarkAdded {
		t.Fatalf("marks = %v", d.Marks)
	}
}

func gitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestBranchStatusAndShow(t *testing.T) {
	if !Available() {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("one\ntwo\n"), 0644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, dir, "add", ".")
	gitCmd(t, dir, "commit", "-q", "-m", "init")
	if got := Branch(dir); got != "main" {
		t.Fatalf("Branch = %q, want main", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("one\nTWO\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("hi\n"), 0644); err != nil {
		t.Fatal(err)
	}
	st := Status(dir)
	if st["tracked.txt"].Code != 'M' {
		t.Errorf("tracked code = %q, want M (%+v)", st["tracked.txt"].Code, st)
	}
	if st["new.txt"].Code != '?' {
		t.Errorf("untracked code = %q, want ? (%+v)", st["new.txt"].Code, st)
	}
	lines, ok := Show(dir, "tracked.txt")
	if !ok || len(lines) != 2 || lines[1] != "two" {
		t.Fatalf("Show = %v ok=%v", lines, ok)
	}
	if _, ok := Show(dir, "new.txt"); ok {
		t.Error("Show succeeded for an untracked file")
	}
	if b := Branch(t.TempDir()); b != "" {
		t.Errorf("Branch outside repo = %q", b)
	}
}

func TestIgnoredListsIgnoredFiles(t *testing.T) {
	if !Available() {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	gitCmd(t, dir, "init")
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("ignored.txt\nigdir/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ignored.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "igdir", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "igdir", "sub", "a.txt"), []byte("y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("z\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ign := Ignored(dir)
	if !ign["ignored.txt"] || !ign["igdir/sub/a.txt"] || ign["keep.txt"] {
		t.Fatalf("ignored = %v", ign)
	}
	// Outside a repository the result is empty; Clone rejects empty args.
	if got := Ignored(t.TempDir()); len(got) != 0 {
		t.Fatalf("non-repo ignored = %v", got)
	}
	if err := Clone("", dir); err == nil {
		t.Fatal("Clone with empty URL should fail")
	}
	if err := Clone("https://example.com/x.git", ""); err == nil {
		t.Fatal("Clone with empty dir should fail")
	}
}
