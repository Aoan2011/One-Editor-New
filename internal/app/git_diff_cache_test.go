package app

import (
	"testing"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/git"
)

// TestTypingCachesGitBaselineAndDebouncesGutterDiff guards the typing fast
// path: edits must not spawn git per keystroke, and gutter marks refresh on
// the debounced tick instead of on every key.
func TestTypingCachesGitBaselineAndDebouncesGutterDiff(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	if err := a.OpenPath(root + "/main.go"); err != nil {
		t.Fatal(err)
	}
	tb := a.ActiveTab()
	if !tb.HasGit {
		t.Fatal("tracked file should have a git diff")
	}
	if !tb.gitBaselineOK || tb.gitBaselineKey == "" || len(tb.gitBaseline) == 0 {
		t.Fatalf("baseline not cached: ok=%v key=%q len=%d", tb.gitBaselineOK, tb.gitBaselineKey, len(tb.gitBaseline))
	}
	// Typing marks the tab pending but leaves the computed diff untouched until
	// the debounce window elapses.
	tb.Buf.MoveTo(8, 0, false)
	typeText(a, "// x")
	if len(a.gitDiffPending) == 0 {
		t.Fatal("edit did not schedule a debounced git diff refresh")
	}
	if tb.GitDiff.Marks[8] != git.MarkNone {
		t.Fatalf("gutter diff refreshed on keystroke: marks=%v", tb.GitDiff.Marks)
	}
	// Not due yet: nothing recomputed.
	a.flushPendingGitDiff(a.gitDiffDue.Add(-time.Millisecond))
	if len(a.gitDiffPending) == 0 {
		t.Fatal("diff flushed before debounce elapsed")
	}
	a.flushPendingGitDiff(a.gitDiffDue)
	if len(a.gitDiffPending) != 0 {
		t.Fatal("pending diff not cleared after flush")
	}
	if tb.GitDiff.Marks[8] != git.MarkModified {
		t.Fatalf("line 8 mark = %v, want modified (marks=%v)", tb.GitDiff.Marks[8], tb.GitDiff.Marks)
	}

	// Further edits reuse the cached baseline rather than re-reading git: if
	// the cached baseline is edited to match the buffer, no marks appear until
	// refreshGit invalidates the cache.
	for i := range tb.gitBaseline {
		if i == 8 {
			tb.gitBaseline[i] = tb.Buf.Line(8)
		}
	}
	for i, line := range tb.Buf.Doc.Lines {
		if i < len(tb.gitBaseline) && i != 8 {
			tb.gitBaseline[i] = line
		}
	}
	a.updateGitDiff(tb)
	found := false
	for _, m := range tb.GitDiff.Marks {
		if m != git.MarkNone {
			found = true
			break
		}
	}
	if found {
		t.Fatalf("updateGitDiff ignored cached baseline: marks=%v", tb.GitDiff.Marks)
	}
	// refreshGit drops cached baselines and reloads from the real index.
	a.refreshGit()
	if tb.GitDiff.Marks[8] != git.MarkModified {
		t.Fatalf("after refreshGit line 8 mark = %v, want modified", tb.GitDiff.Marks[8])
	}
}
