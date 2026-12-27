package app

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/scm"
)

// fakeJJ simulates a colocated jj repository behind the scm test runner hook.
type fakeJJ struct {
	mu         sync.Mutex
	bookmarks  string
	workingChg string
	parentHash string
	parentChg  string
	changes    string
	calls      []string
}

func (f *fakeJJ) setChanges(s string) {
	f.mu.Lock()
	f.changes = s
	f.mu.Unlock()
}

func (f *fakeJJ) hasCall(prefix string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func (f *fakeJJ) run(dir string, args ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	joined := strings.Join(args, " ")
	f.calls = append(f.calls, joined)
	if len(args) == 0 {
		return "", nil
	}
	switch {
	case args[0] == "log" && strings.Contains(joined, "bookmarks.map") && strings.Contains(joined, "-r @ "):
		return f.bookmarks + "\x1f" + f.workingChg, nil
	case args[0] == "log" && strings.Contains(joined, "-r @- "):
		return f.parentHash + "\x1f" + f.parentChg, nil
	case args[0] == "log" && strings.Contains(joined, "-r "+f.parentHash+"- "):
		return "0000000000000000000000000000000000000000\x1fzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", nil
	case args[0] == "log" && strings.Contains(joined, "::@-"):
		rec := strings.Join([]string{
			f.parentHash, f.parentHash[:8], "Alice", "alice@example.com", "2026-01-02 03:04:05 +0800",
			f.parentChg, f.bookmarks, "jj initial", "jj initial\n\nbody",
		}, "\x1f")
		return rec + "\x1e", nil
	case args[0] == "diff" && strings.Contains(joined, "--summary") && strings.HasSuffix(joined, "-r @"):
		return f.changes, nil
	case args[0] == "diff" && strings.Contains(joined, "--summary"):
		return "M notes/scratch.txt\n", nil
	case args[0] == "file" && len(args) > 1 && args[1] == "show":
		rev, rel := "", ""
		for i := 0; i < len(args); i++ {
			if args[i] == "-r" && i+1 < len(args) {
				rev = args[i+1]
			}
			if args[i] == "--" && i+1 < len(args) {
				rel = args[i+1]
			}
		}
		if rel == "notes/scratch.txt" && rev == "@-" {
			return "alpha\nbeta\ngamma\ndelta\n", nil
		}
		if rel == "notes/scratch.txt" && rev == f.parentHash {
			return "alpha\nbeta\n", nil
		}
		if rel == "notes/scratch.txt" && rev == f.parentHash+"-" {
			return "alpha\n", nil
		}
		return "", os.ErrNotExist
	case args[0] == "commit":
		f.parentHash = "beef1234cafebabecafebabecafebabecafebabe"
		f.parentChg = "prevchg1"
		f.workingChg = "newchg99"
		f.changes = ""
		return "Working copy now at: newchg99\n", nil
	case args[0] == "restore":
		f.changes = ""
		return "", nil
	case args[0] == "undo":
		return "", nil
	}
	return "", nil
}

func newJJTestApp(t *testing.T) (*App, string, *fakeJJ) {
	t.Helper()
	a, root := newTestApp(t)
	if err := os.MkdirAll(filepath.Join(root, ".jj"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	fj := &fakeJJ{
		bookmarks:  "main",
		workingChg: "wchg1234",
		parentHash: "aaaa1111bbbb2222cccc3333dddd4444eeee5555",
		parentChg:  "pchg1234",
		changes:    "M notes/scratch.txt\nA notes/new.txt\n",
	}
	restore := scm.SetJJRunnerForTest(fj.run)
	t.Cleanup(restore)
	a.refreshGit()
	if err := a.OpenPath(filepath.Join(root, "notes", "scratch.txt")); err != nil {
		t.Fatal(err)
	}
	return a, root, fj
}

func TestJjProviderChangesPanelIsSingleSectionAndDisablesGitOps(t *testing.T) {
	a, root, fj := newJJTestApp(t)
	st := a.rootGit(root)
	if st == nil || !st.isGit || st.providerName != "jj" {
		t.Fatalf("state = %+v", st)
	}
	if st.branch != "main @ wchg1234" {
		t.Fatalf("branch = %q", st.branch)
	}
	if len(st.commits) != 1 || st.commits[0].ChangeID != "pchg1234" || st.commits[0].Bookmarks != "main" {
		t.Fatalf("commits = %+v", st.commits)
	}
	a.showSidebarView(sidebarChanges)
	a.sidebarWidth = 48
	a.focus = focusExplorer
	out := dump(renderRows(a, 150, 36))
	for _, want := range []string{"jj · main @ wchg1234", "Changes (2)", "notes/scratch.txt", "pchg123", "jj initial", "Enter to jj commit"} {
		if !strings.Contains(out, want) {
			t.Fatalf("changes panel missing %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "Staged Changes") {
		t.Fatalf("jj panel must not show a Staged Changes section\n%s", out)
	}
	sections := 0
	for _, r := range a.changeModel() {
		if r.kind == changeSection {
			sections++
			if r.section != "changes" {
				t.Errorf("unexpected section %q", r.section)
			}
		}
	}
	if sections != 1 {
		t.Fatalf("sections = %d, want 1", sections)
	}
	for _, b := range a.changeButtons {
		switch b.action {
		case "fileStage", "fileUnstage", "folderStage", "folderUnstage", "sectionStage", "sectionUnstage":
			t.Errorf("jj Changes panel must not draw stage buttons, got %q", b.action)
		}
	}
	// Status bar shows the bookmark and change id.
	status := dump(renderRows(a, 170, 30))
	if !strings.Contains(status, "main @ wchg1234") {
		t.Fatalf("status bar missing jj branch/change id\n%s", status)
	}

	// Space does not stage; jj has no staging area.
	idx := findChangeRow(t, a, changeFile, 0, "changes", "notes/scratch.txt")
	if idx < 0 {
		t.Fatal("notes/scratch.txt row missing")
	}
	a.sideSel = idx
	a.handleKey(runeKey(" "))
	if !strings.Contains(a.toastText, "no staging area") {
		t.Fatalf("toast after space = %q", a.toastText)
	}
	a.handleKey(runeKey("a"))
	if !strings.Contains(a.toastText, "not available with Jujutsu") {
		t.Fatalf("toast after a = %q", a.toastText)
	}
	a.handleKey(runeKey("p"))
	if !strings.Contains(a.toastText, "Pull is not available with Jujutsu") {
		t.Fatalf("toast after p = %q", a.toastText)
	}
	a.handleKey(runeKey("u"))
	if !strings.Contains(a.toastText, "nothing to unstage") {
		t.Fatalf("toast after u = %q", a.toastText)
	}
	if fj.hasCall("stage") {
		t.Fatalf("unexpected git calls: %+v", fj.calls)
	}

	// Staged diff view is refused for jj.
	a.openDiffTabForChange(0, "notes/scratch.txt", true)
	if !strings.Contains(a.toastText, "no staging area") {
		t.Fatalf("staged diff toast = %q", a.toastText)
	}
	// The commit details view shows the change id and bookmark.
	a.openCommitDetailsView(0, st.commits[0])
	out = dump(renderRows(a, 150, 30))
	if !strings.Contains(out, "pchg1234") || !strings.Contains(out, "main") {
		t.Fatalf("commit details missing change id/bookmark\n%s", out)
	}
}

func TestJjCommitRestoreAndUndo(t *testing.T) {
	a, root, fj := newJJTestApp(t)
	a.showSidebarView(sidebarChanges)
	a.focus = focusExplorer

	// Commit requires a message, then calls `jj commit -m ...` without staging.
	a.commitChanges(0)
	if !strings.Contains(a.toastText, "Commit message required") {
		t.Fatalf("empty commit toast = %q", a.toastText)
	}
	a.commitMsgs[0] = "jj work"
	a.commitChanges(0)
	if !fj.hasCall("commit -m jj work") {
		t.Fatalf("jj commit not invoked: %+v", fj.calls)
	}
	if !strings.Contains(a.toastText, "Committed beef1234 jj work") {
		t.Fatalf("commit toast = %q", a.toastText)
	}
	st := a.rootGit(root)
	if st.head != "beef1234cafebabecafebabecafebabecafebabe" || len(st.changes) != 0 {
		t.Fatalf("state after jj commit = %+v", st)
	}

	// Restore (d) maps to `jj restore` and mentions jj undo in the prompt.
	fj.setChanges("M notes/scratch.txt\n")
	a.refreshGit()
	idx := findChangeRow(t, a, changeFile, 0, "changes", "notes/scratch.txt")
	if idx < 0 {
		t.Fatal("row missing after refresh")
	}
	a.showSidebarView(sidebarChanges)
	a.focus = focusExplorer
	a.sideSel = idx
	a.handleKey(runeKey("d"))
	if a.input == nil || !strings.Contains(a.input.Title, "Restore notes/scratch.txt") || !strings.Contains(a.input.Title, "jj undo") {
		t.Fatalf("restore prompt = %+v", a.input)
	}
	typeText(a, "y")
	a.handleKey(key(tcell.KeyEnter, 0))
	if !fj.hasCall("restore -- notes/scratch.txt") {
		t.Fatalf("jj restore not invoked: %+v", fj.calls)
	}
	if !strings.Contains(a.toastText, "Restored 1 file(s)") || !strings.Contains(a.toastText, "jj undo") {
		t.Fatalf("restore toast = %q", a.toastText)
	}

	// z runs `jj undo`.
	a.handleKey(runeKey("z"))
	if !fj.hasCall("undo") {
		t.Fatalf("jj undo not invoked: %+v", fj.calls)
	}
	if !strings.Contains(a.toastText, "Undid last jj operation") {
		t.Fatalf("undo toast = %q", a.toastText)
	}

	// The repository menu hides git-only entries for jj.
	a.openRepoMenu(0, 10, 10)
	if a.menu == nil {
		t.Fatal("repo menu missing")
	}
	var labels []string
	for _, it := range a.menu.Items {
		labels = append(labels, it.Label)
	}
	joined := strings.Join(labels, "|")
	for _, it := range a.menu.Items {
		switch it.Label {
		case "Pull", "Push", "Sync", "New Branch…":
			t.Fatalf("jj repo menu exposes git-only item %q: %s", it.Label, joined)
		}
	}
	if !strings.Contains(joined, "Undo Last Operation (jj undo)") {
		t.Fatalf("jj repo menu missing Undo: %s", joined)
	}
	if !strings.Contains(joined, "Open Pull Request…") || !strings.Contains(joined, "Copy Permalink") {
		t.Fatalf("jj repo menu missing GitHub entries: %s", joined)
	}
}

func TestJjNonColocatedRepoIsIgnored(t *testing.T) {
	a, root := newTestApp(t)
	if err := os.MkdirAll(filepath.Join(root, ".jj"), 0o755); err != nil {
		t.Fatal(err)
	}
	fj := &fakeJJ{bookmarks: "main", workingChg: "wchg1234", parentHash: "aaaa1111bbbb2222cccc3333dddd4444eeee5555", parentChg: "pchg1234"}
	restore := scm.SetJJRunnerForTest(fj.run)
	t.Cleanup(restore)
	a.refreshGit()
	st := a.rootGit(root)
	if st != nil && st.isGit {
		t.Fatalf("non-colocated jj repo must be ignored: %+v", st)
	}
}

func TestSCMProvidersSettingForcesGitInColocatedRepo(t *testing.T) {
	a, root := newTestApp(t)
	gitRun(t, root, "init", "-q", "-b", "main")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com",
		"-c", "commit.gpgsign=false", "commit", "-q", "-m", "initial commit")
	if err := os.MkdirAll(filepath.Join(root, ".jj"), 0o755); err != nil {
		t.Fatal(err)
	}
	fj := &fakeJJ{bookmarks: "main", workingChg: "wchg1234", parentHash: "aaaa1111bbbb2222cccc3333dddd4444eeee5555", parentChg: "pchg1234"}
	restore := scm.SetJJRunnerForTest(fj.run)
	t.Cleanup(restore)
	a.cfg.SCM.Providers = []string{"git"}
	a.refreshGit()
	st := a.rootGit(root)
	if st == nil || !st.isGit || st.providerName != "git" || st.branch != "main" {
		t.Fatalf("scm.providers=[git] state = %+v", st)
	}
}