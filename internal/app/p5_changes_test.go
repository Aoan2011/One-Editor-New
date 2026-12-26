package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/git"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

func newP5GitApp(t *testing.T) (*App, string) {
	t.Helper()
	a, root := newTestApp(t)
	gitRun(t, root, "init", "-q", "-b", "main")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com",
		"-c", "commit.gpgsign=false", "commit", "-q", "-m", "initial commit")
	a.refreshGit()
	return a, root
}

func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func gitMayFail(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func findChangeRow(t *testing.T, a *App, kind changeRowKind, root int, section, path string) int {
	t.Helper()
	for i, r := range a.changeModel() {
		if r.kind == kind && r.root == root && (section == "" || r.section == section) && (path == "" || r.path == path) {
			return i
		}
	}
	return -1
}

func TestChangesPanelStageUnstageFoldersAndCommit(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "main.go"), "package main\n\n// greet returns a greeting.\nfunc greet(name string) string {\n\treturn \"hi \" + name\n}\n\nfunc main() {\n\tgreet(\"world\")\n}\n// appended\n")
	writeFile(t, filepath.Join(root, "notes", "new.txt"), "fresh\n")
	if err := os.Remove(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	a.refreshGit()
	if t0 := a.ActiveTab(); t0 != nil {
		a.reloadTabFromDisk(t0)
		a.updateGitDiff(t0)
	}
	a.showSidebarView(sidebarChanges)
	out := dump(renderRows(a, 150, 36))
	for _, want := range []string{"Staged Changes (0)", "Changes (3)", "main.go", "notes/new.txt", "README.md"} {
		if !strings.Contains(out, want) {
			t.Fatalf("changes panel missing %q\n%s", want, out)
		}
	}
	model := a.changeModel()
	codeOf := func(path string) byte {
		for _, r := range model {
			if r.kind == changeFile && r.path == path {
				return r.code
			}
		}
		return 0
	}
	if codeOf("main.go") != 'M' || codeOf("notes/new.txt") != 'U' || codeOf("README.md") != 'D' {
		t.Fatalf("codes: main=%q new=%q readme=%q", codeOf("main.go"), codeOf("notes/new.txt"), codeOf("README.md"))
	}

	// The open buffer shows a gutter diff before staging...
	tm := a.tabs[0]
	a.updateGitDiff(tm)
	hasMark := false
	for _, m := range tm.GitDiff.Marks {
		if m != git.MarkNone {
			hasMark = true
		}
	}
	if !tm.HasGit || !hasMark {
		t.Fatalf("gutter before staging: hasGit=%v marks=%v", tm.HasGit, tm.GitDiff.Marks)
	}

	// Space stages the selected main.go; its gutter clears afterwards.
	idx := findChangeRow(t, a, changeFile, 0, "", "main.go")
	if idx < 0 {
		t.Fatal("main.go row missing")
	}
	a.sideSel = idx
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone))
	st := a.rootGit(root)
	codes := map[string]byte{}
	for _, c := range st.changes {
		codes[c.Path] = c.Code
	}
	if codes["main.go"] != 'M' {
		t.Fatalf("main.go status after stage: %+v", st.changes)
	}
	staged := false
	for _, c := range st.changes {
		if c.Path == "main.go" && c.Staged && !c.Unstaged {
			staged = true
		}
	}
	if !staged {
		t.Fatalf("main.go not staged: %+v", st.changes)
	}
	for _, m := range tm.GitDiff.Marks {
		if m != git.MarkNone {
			t.Fatalf("staged file still has gutter marks: %v", tm.GitDiff.Marks)
		}
	}
	model = a.changeModel()
	if i := findChangeRow(t, a, changeFile, 0, "staged", "main.go"); i < 0 {
		t.Fatalf("main.go not listed under Staged: %+v", model)
	}

	// a stages everything, u unstages everything.
	a.sideSel = findChangeRow(t, a, changeFile, 0, "staged", "main.go")
	a.handleKey(runeKey("a"))
	if got := gitOutput(t, root, "diff", "--cached", "--name-only"); !strings.Contains(got, "README.md") || !strings.Contains(got, "notes/new.txt") {
		t.Fatalf("stage all: %q", got)
	}
	a.handleKey(runeKey("u"))
	if got := gitOutput(t, root, "diff", "--cached", "--name-only"); got != "" {
		t.Fatalf("unstage all left staged: %q", got)
	}

	// Tree view: staging a folder stages every file under it.
	a.cfg.Git.FileView = "tree"
	rows := a.changeModel()
	folderIdx := -1
	for i, r := range rows {
		if r.kind == changeFolder && r.path == "notes" {
			folderIdx = i
			break
		}
	}
	if folderIdx < 0 {
		t.Fatalf("notes folder row missing: %+v", rows)
	}
	a.sideSel = folderIdx
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone))
	got := gitOutput(t, root, "diff", "--cached", "--name-only")
	if strings.TrimSpace(got) != "notes/new.txt" {
		t.Fatalf("folder stage staged %q", got)
	}
	a.cfg.Git.FileView = "list"

	// Stage all, focus the inline commit box with c, type a message and commit.
	a.sideSel = 0
	a.handleKey(runeKey("a"))
	a.handleKey(runeKey("c"))
	if a.commitEditRoot != 0 {
		t.Fatalf("commit box not focused: %d", a.commitEditRoot)
	}
	typeText(a, "add feature and tests")
	a.handleKey(key(tcell.KeyEnter, 0))
	if log := gitOutput(t, root, "log", "-1", "--format=%s"); log != "add feature and tests" {
		t.Fatalf("last commit = %q", log)
	}
	if a.commitMsgs[0] != "" {
		t.Fatalf("commit message not cleared: %q", a.commitMsgs[0])
	}
	if cs := a.rootGit(root).changes; len(cs) != 0 {
		t.Fatalf("changes after commit: %+v", cs)
	}
	out = dump(renderRows(a, 150, 36))
	if !strings.Contains(out, "add feature and tests") || !strings.Contains(out, "initial commit") {
		t.Fatalf("history rows missing after commit\n%s", out)
	}
	// Enter on an empty message keeps the box focused and warns.
	a.handleKey(key(tcell.KeyEnter, 0))
	if !strings.Contains(a.toastText, "Commit message required") {
		t.Fatalf("empty commit toast = %q", a.toastText)
	}
	if a.commitEditRoot != 0 {
		t.Fatalf("commit box lost focus after empty submit: %d", a.commitEditRoot)
	}
}

func TestChangesPanelDiscardConfirmations(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "README.md"), "# changed\n")
	writeFile(t, filepath.Join(root, "gone.txt"), "delete me\n")
	writeFile(t, filepath.Join(root, "notes", "scratch.txt"), "changed\n")
	a.refreshGit()
	a.showSidebarView(sidebarChanges)

	selectPath := func(path string) {
		idx := findChangeRow(t, a, changeFile, 0, "", path)
		if idx < 0 {
			t.Fatalf("row %q missing: %+v", path, a.changeModel())
		}
		a.sideSel = idx
	}
	// d prompts; answering no keeps the file.
	selectPath("README.md")
	a.handleKey(runeKey("d"))
	if a.input == nil || !strings.Contains(a.input.Title, "Discard changes to README.md") {
		t.Fatalf("discard prompt = %+v", a.input)
	}
	typeText(a, "n")
	a.handleKey(key(tcell.KeyEnter, 0))
	if got := strings.TrimSpace(readFileString(t, filepath.Join(root, "README.md"))); got != "# changed" {
		t.Fatalf("README changed after declined discard: %q", got)
	}
	// Confirming restores tracked files from HEAD.
	selectPath("README.md")
	a.handleKey(runeKey("d"))
	typeText(a, "y")
	a.handleKey(key(tcell.KeyEnter, 0))
	if got := strings.ReplaceAll(readFileString(t, filepath.Join(root, "README.md")), "\r\n", "\n"); got != "# demo\n" {
		t.Fatalf("README after discard = %q", got)
	}
	// Confirming untracked discard deletes the file.
	selectPath("gone.txt")
	a.handleKey(runeKey("d"))
	typeText(a, "y")
	a.handleKey(key(tcell.KeyEnter, 0))
	if _, err := os.Stat(filepath.Join(root, "gone.txt")); !os.IsNotExist(err) {
		t.Fatalf("gone.txt still exists: %v", err)
	}
	// D confirms and discards every remaining unstaged change.
	a.sideSel = 0
	a.handleKey(runeKey("D"))
	if a.input == nil || !strings.Contains(a.input.Title, "Discard all") {
		t.Fatalf("discard all prompt = %+v", a.input)
	}
	typeText(a, "y")
	a.handleKey(key(tcell.KeyEnter, 0))
	if cs := a.rootGit(root).changes; len(cs) != 0 {
		t.Fatalf("changes after discard all: %+v", cs)
	}
	if got := strings.TrimSpace(readFileString(t, filepath.Join(root, "notes", "scratch.txt"))); got != "alpha\nbeta\ngamma\ndelta" && got != "alpha\r\nbeta\r\ngamma\r\ndelta" {
		t.Fatalf("scratch after discard = %q", got)
	}
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestChangesConflictConfirmationAndDiscardSkip(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	// Create diverging edits to notes/scratch.txt on two branches.
	gitRun(t, root, "checkout", "-q", "-b", "feature")
	writeFile(t, filepath.Join(root, "notes", "scratch.txt"), "feature line\n")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "feature edit")
	gitRun(t, root, "checkout", "-q", "main")
	writeFile(t, filepath.Join(root, "notes", "scratch.txt"), "main line\n")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "main edit")
	if _, err := gitMayFail(root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com", "merge", "feature"); err == nil {
		t.Fatal("merge unexpectedly succeeded")
	}
	a.refreshGit()
	a.showSidebarView(sidebarChanges)
	idx := findChangeRow(t, a, changeFile, 0, "changes", "notes/scratch.txt")
	if idx < 0 {
		t.Fatalf("conflicted file not listed under Changes: %+v", a.changeModel())
	}
	if r := a.changeModel()[idx]; r.code != '!' || !r.unmerged {
		t.Fatalf("conflict row = %+v", r)
	}
	// D skips unmerged files entirely.
	a.sideSel = idx
	a.handleKey(runeKey("D"))
	if a.input != nil {
		t.Fatal("discard all should not prompt when only conflicts remain")
	}
	if !strings.Contains(a.toastText, "Nothing to discard") {
		t.Fatalf("toast = %q", a.toastText)
	}
	// Staging a conflicted file with markers asks for confirmation first.
	a.sideSel = idx
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone))
	if a.input == nil || !strings.Contains(a.input.Title, "conflict markers") {
		t.Fatalf("conflict stage prompt = %+v", a.input)
	}
	typeText(a, "n")
	a.handleKey(key(tcell.KeyEnter, 0))
	if !git.IsUnmergedPath(root, "notes/scratch.txt") {
		t.Fatal("conflict resolved after declining confirmation")
	}
	// Confirm resolves/stages it.
	a.sideSel = idx
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone))
	typeText(a, "y")
	a.handleKey(key(tcell.KeyEnter, 0))
	if git.IsUnmergedPath(root, "notes/scratch.txt") {
		t.Fatalf("conflict still unmerged after confirming stage: %+v", a.rootGit(root).changes)
	}
	if !strings.Contains(gitOutput(t, root, "diff", "--cached", "--name-only"), "notes/scratch.txt") {
		t.Fatal("resolved conflict not staged")
	}
}

func TestGitGutterIndexBaselineScrollbarMarksAndBlame(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	// Long file for the scrollbar.
	var sb strings.Builder
	for i := 0; i < 60; i++ {
		sb.WriteString("line ")
		sb.WriteByte(byte('a' + i%26))
		sb.WriteByte('\n')
	}
	writeFile(t, filepath.Join(root, "long.txt"), sb.String())
	gitRun(t, root, "add", "long.txt")
	gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "add long")
	a.refreshGit()

	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	// Edit line 9 in the buffer; the gutter compares against the index.
	tm := a.ActiveTab()
	tm.Buf.MoveTo(8, 0, false)
	tm.Buf.SelectRange(8, 0, 8, 0)
	tm.Buf.InsertText("// edited ")
	a.updateGitDiff(tm)
	if tm.GitDiff.Marks[8] != git.MarkModified {
		t.Fatalf("edited line mark = %v, marks=%v", tm.GitDiff.Marks[8], tm.GitDiff.Marks)
	}
	// Staging clears the gutter marks for the open buffer.
	writeFile(t, filepath.Join(root, "main.go"), "package main\n\n// greet returns a greeting.\nfunc greet(name string) string {\n\treturn \"hi \" + name\n}\n\nfunc main() {\n// edited \tgreet(\"world\")\n}\n")
	gitRun(t, root, "add", "main.go")
	a.refreshGit()
	hasMark := false
	for _, m := range tm.GitDiff.Marks {
		if m != git.MarkNone {
			hasMark = true
		}
	}
	if hasMark {
		t.Fatalf("staged change left gutter marks: %v", tm.GitDiff.Marks)
	}
	// Untracked files mark every line as added.
	if err := a.OpenPath(filepath.Join(root, "newfile.txt")); err == nil {
		t.Fatal("expected open error for missing file")
	}
	writeFile(t, filepath.Join(root, "fresh.txt"), "one\ntwo\nthree\n")
	a.refreshGit()
	if err := a.OpenPath(filepath.Join(root, "fresh.txt")); err != nil {
		t.Fatal(err)
	}
	tf := a.ActiveTab()
	if !tf.HasGit || len(tf.GitDiff.Marks) != 3 || tf.GitDiff.Marks[0] != git.MarkAdded || tf.GitDiff.Marks[2] != git.MarkAdded {
		t.Fatalf("untracked gutter = %+v", tf.GitDiff)
	}

	// Scrollbar marks and click navigation on the long committed file.
	writeFile(t, filepath.Join(root, "long.txt"), strings.Replace(sb.String(), "line a\n", "line A\n", 1)+"extra\n")
	a.refreshGit()
	if err := a.OpenPath(filepath.Join(root, "long.txt")); err != nil {
		t.Fatal(err)
	}
	tl := a.ActiveTab()
	if !tl.HasGit {
		t.Fatal("long file has no git state")
	}
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	// Return to long.txt and render; scrollbar marks are recorded.
	for _, tab := range a.tabs {
		if strings.HasSuffix(tab.Buf.Doc.Path, "long.txt") {
			a.active = indexOfTab(a.tabs, tab)
			a.syncGroup()
		}
	}
	renderRows(a, 100, 20)
	if a.geom.editorScrollRect.W == 0 || len(a.geom.editorScrollMarks) == 0 {
		t.Fatalf("scrollbar marks = %+v rect=%+v", a.geom.editorScrollMarks, a.geom.editorScrollRect)
	}
	mark := a.geom.editorScrollMarks[0]
	a.handleMouse(tcell.NewEventMouse(a.geom.editorScrollRect.X, mark.Y, tcell.Button1, tcell.ModNone))
	tl = a.ActiveTab()
	if tl.Buf.Cursor.Line != mark.Line {
		t.Fatalf("scrollbar mark click cursor line = %d, want %d", tl.Buf.Cursor.Line, mark.Line)
	}
	// Toggles hide gutter and scrollbar marks without discarding the diff.
	a.cfg.Editor.ScrollbarGitMarks = boolPtrP5(false)
	renderRows(a, 100, 20)
	if len(a.geom.editorScrollMarks) != 0 {
		t.Fatalf("scrollbarGitMarks=false still produced marks: %+v", a.geom.editorScrollMarks)
	}
	a.cfg.Editor.ScrollbarGitMarks = boolPtrP5(true)

	// Blame status bar: async lookup for the current line, refreshed when the
	// cursor moves to a line committed by another author.
	writeFile(t, filepath.Join(root, "notes", "scratch.txt"), "alpha\nbeta\ngamma\ndelta\nbob line\n")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "-c", "user.name=Bob", "-c", "user.email=bob@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "bob edit")
	a.refreshGit()
	if err := a.OpenPath(filepath.Join(root, "notes", "scratch.txt")); err != nil {
		t.Fatal(err)
	}
	renderRows(a, 170, 30)
	waitPosted(t, a, func() bool { return a.blameText != "" && strings.Contains(a.blameText, "Alice") })
	out := dump(renderRows(a, 170, 30))
	if !strings.Contains(out, "Alice") || !strings.Contains(out, "initial commit") {
		t.Fatalf("status line missing blame %q\n%s", a.blameText, out)
	}
	// Cursor movement refreshes blame for the new line (Bob's appended line).
	if tm := a.ActiveTab(); tm != nil {
		tm.Buf.MoveTo(4, 0, false)
	}
	renderRows(a, 170, 30)
	waitPosted(t, a, func() bool {
		return strings.HasSuffix(a.blameKey, "\x005") && strings.Contains(a.blameText, "Bob")
	})
	out = dump(renderRows(a, 170, 30))
	if !strings.Contains(out, "Bob") || !strings.Contains(out, "bob edit") {
		t.Fatalf("status line missing updated blame %q", a.blameText)
	}
}

func boolPtrP5(v bool) *bool { return &v }

func TestGitHistoryPagingAndCommitBoxCycling(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	for i := 2; i <= 12; i++ {
		gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false",
			"commit", "--allow-empty", "-q", "-m", "commit "+itoaP5(i))
	}
	a.refreshGit()
	a.showSidebarView(sidebarChanges)
	if got := len(a.rootGit(root).commits); got != 10 {
		t.Fatalf("initial history page = %d, want 10", got)
	}
	commitRows := 0
	loadIdx := -1
	for i, r := range a.changeModel() {
		if r.kind == changeCommit {
			commitRows++
		}
		if r.kind == changeLoadOlder {
			loadIdx = i
		}
	}
	if commitRows != 10 || loadIdx < 0 {
		t.Fatalf("history model: commitRows=%d loadIdx=%d", commitRows, loadIdx)
	}
	a.sideSel = loadIdx
	a.handleKey(key(tcell.KeyEnter, 0))
	if got := len(a.rootGit(root).commits); got != 12 {
		t.Fatalf("after Load older = %d, want 12", got)
	}
	for _, r := range a.changeModel() {
		if r.kind == changeLoadOlder {
			t.Fatal("Load older row still present after last page")
		}
	}
	// Commit box history cycling with paging through older messages.
	a.handleKey(runeKey("c"))
	if a.commitEditRoot != 0 {
		t.Fatalf("commit box focus = %d", a.commitEditRoot)
	}
	typeText(a, "draft")
	a.handleKey(key(tcell.KeyUp, 0))
	if got := a.commitMsgs[0]; got != "commit 12" {
		t.Fatalf("Up 1 = %q", got)
	}
	a.handleKey(key(tcell.KeyUp, 0))
	if got := a.commitMsgs[0]; got != "commit 11" {
		t.Fatalf("Up 2 = %q", got)
	}
	a.handleKey(key(tcell.KeyDown, 0))
	if got := a.commitMsgs[0]; got != "commit 12" {
		t.Fatalf("Down = %q", got)
	}
	a.handleKey(key(tcell.KeyDown, 0))
	if got := a.commitMsgs[0]; got != "draft" {
		t.Fatalf("Down past newest = %q, want original draft", got)
	}
	// Editing a recalled message stops the cycle.
	a.handleKey(key(tcell.KeyUp, 0))
	typeText(a, "x")
	if got := a.commitMsgs[0]; got != "commit 12x" {
		t.Fatalf("edited recall = %q", got)
	}
	a.handleKey(key(tcell.KeyDown, 0))
	if got := a.commitMsgs[0]; got != "commit 12x" {
		t.Fatalf("cycle should stay stopped after edit: %q", got)
	}
	// Cycling from the oldest loaded page appends older commits and continues.
	a.commitMsgs[0] = ""
	a.commitHistIdx[0] = -1
	a.commitCursors[0] = 0
	for i := 0; i < 10; i++ {
		a.handleKey(key(tcell.KeyUp, 0))
	}
	if got := a.commitMsgs[0]; got != "commit 3" {
		t.Fatalf("10th Up = %q, want commit 3", got)
	}
	a.handleKey(key(tcell.KeyUp, 0))
	if got := a.commitMsgs[0]; got != "commit 2" {
		t.Fatalf("11th Up = %q, want commit 2 (older page)", got)
	}
	a.handleKey(key(tcell.KeyUp, 0))
	if got := a.commitMsgs[0]; got != "initial commit" {
		t.Fatalf("12th Up = %q, want initial commit", got)
	}
	a.handleKey(key(tcell.KeyUp, 0))
	if got := a.commitMsgs[0]; got != "initial commit" {
		t.Fatalf("oldest boundary = %q", got)
	}
}

func itoaP5(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func TestGitPollingDetectsExternalChangesAndHistory(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.showSidebarView(sidebarChanges)
	a.cfg.Git.PollInterval = 1
	// Working-tree-only change: picked up by the interval fallback.
	writeFile(t, filepath.Join(root, "notes", "scratch.txt"), "poll changed\n")
	a.gitPollAt = a.now().Add(-2 * time.Second)
	a.gitTick()
	waitPosted(t, a, func() bool {
		for _, c := range a.rootGit(root).changes {
			if c.Path == "notes/scratch.txt" && c.Unstaged {
				return true
			}
		}
		return false
	})
	// External staging updates the index stamp: picked up without waiting.
	gitRun(t, root, "add", "notes/scratch.txt")
	a.gitTick()
	waitPosted(t, a, func() bool {
		for _, c := range a.rootGit(root).changes {
			if c.Path == "notes/scratch.txt" && c.Staged && !c.Unstaged {
				return true
			}
		}
		return false
	})
	// External commit changes HEAD and reloads history.
	oldHead := a.rootGit(root).head
	gitRun(t, root, "-c", "user.name=Bob", "-c", "user.email=bob@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "external commit")
	a.gitTick()
	waitPosted(t, a, func() bool {
		st := a.rootGit(root)
		return st.head != oldHead && len(st.commits) > 0 && st.commits[0].Subject == "external commit"
	})
	out := dump(renderRows(a, 150, 36))
	if !strings.Contains(out, "external commit") {
		t.Fatalf("history did not refresh after HEAD change\n%s", out)
	}
}

func TestGitRemoteOpsBranchAndAuthErrors(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	originDir := t.TempDir()
	gitRun(t, originDir, "init", "--bare", "-q")
	gitRun(t, originDir, "symbolic-ref", "HEAD", "refs/heads/main")
	gitRun(t, root, "remote", "add", "origin", originDir)
	gitRun(t, root, "push", "-q", "-u", "origin", "main")
	// Another clone pushes a new commit to origin.
	other := filepath.Join(t.TempDir(), "other")
	cmd := exec.Command("git", "clone", "-q", originDir, other)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	writeFile(t, filepath.Join(other, "remote.txt"), "from remote\n")
	gitRun(t, other, "add", "-A")
	gitRun(t, other, "-c", "user.name=Bob", "-c", "user.email=bob@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "remote addition")
	gitRun(t, other, "push", "-q", "origin", "HEAD:main")

	a.showSidebarView(sidebarChanges)
	a.gitPull()
	waitPosted(t, a, func() bool {
		_, err := os.Stat(filepath.Join(root, "remote.txt"))
		return err == nil && a.rootGit(root) != nil && len(a.rootGit(root).commits) > 0 && a.rootGit(root).commits[0].Subject == "remote addition"
	})
	if got := gitOutput(t, originDir, "log", "--format=%s", "-1", "main"); got != "remote addition" {
		t.Fatalf("origin head = %q", got)
	}
	// Local commit then push through Sync.
	writeFile(t, filepath.Join(root, "local.txt"), "local\n")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "local addition")
	localHead := gitOutput(t, root, "rev-parse", "HEAD")
	a.gitSync()
	waitPosted(t, a, func() bool {
		return gitOutput(t, originDir, "rev-parse", "main") == localHead
	})
	if got := gitOutput(t, originDir, "log", "--format=%s", "-1", "main"); got != "local addition" {
		t.Fatalf("origin after sync = %q", got)
	}
	// New Branch prompt.
	a.runCommand("git.newBranch")
	if a.input == nil {
		t.Fatal("new branch prompt missing")
	}
	typeText(a, "feature/x")
	a.handleKey(key(tcell.KeyEnter, 0))
	if b := gitOutput(t, root, "rev-parse", "--abbrev-ref", "HEAD"); b != "feature/x" {
		t.Fatalf("branch after prompt = %q", b)
	}
	// Failing push shows a notification without crashing.
	gitRun(t, root, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "missing.git"))
	a.gitPush()
	waitPosted(t, a, func() bool {
		return strings.Contains(a.toastText, "failed") || strings.Contains(a.toastText, "Authentication")
	})
	if !strings.Contains(a.toastText, "failed") {
		t.Fatalf("failing push toast = %q", a.toastText)
	}
}

func TestExplorerGitStatusColorsAndDimStaged(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	writeFile(t, filepath.Join(root, "main.go"), "package main\n// modified\n")
	writeFile(t, filepath.Join(root, "notes", "new.txt"), "untracked\n")
	if err := os.Remove(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	a.refreshGit()
	a.refreshTree()
	a.setExpanded(0, "notes", true)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.showExplorer()
	canvas := renderCanvas(a, 140, 36)

	findCellStyle := func(row TreeRow, firstB byte) (tcell.Style, bool) {
		for i := a.treeScroll; i < len(a.tree); i++ {
			r := a.tree[i]
			if r.Node == nil || r.Node.Rel != row.Node.Rel || r.Depth != row.Depth {
				continue
			}
			ri := i - a.treeScroll
			if ri < 0 || ri >= len(a.geom.treeRowRects) {
				continue
			}
			rect := a.geom.treeRowRects[ri]
			for x := rect.X; x < rect.X+rect.W; x++ {
				cell := canvas.Cells[rect.Y*canvas.W+x]
				if len(cell.Ch) > 0 && cell.Ch[0] == firstB {
					return cell.Style, true
				}
			}
		}
		return tcell.StyleDefault, false
	}
	findRow := func(rel string) TreeRow {
		for _, r := range a.tree {
			if r.Node != nil && r.Node.Rel == rel {
				return r
			}
		}
		t.Fatalf("tree row %q missing: %+v", rel, a.tree)
		return TreeRow{}
	}
	st, ok := findCellStyle(findRow("main.go"), 'm')
	if !ok {
		t.Fatal("main.go label cell not found")
	}
	if st.GetForeground() != a.th.GitModified.GetForeground() {
		t.Fatalf("modified file color mismatch")
	}
	st, ok = findCellStyle(findRow("notes/new.txt"), 'n')
	if !ok {
		t.Fatal("new.txt label cell not found")
	}
	if st.GetForeground() != a.th.GitAdded.GetForeground() {
		t.Fatalf("untracked file color mismatch")
	}
	// Root folder carries the deletion colour even though README.md has no row.
	rootFirst := []byte(a.rootName(0))[0]
	st, ok = findCellStyle(a.tree[0], rootFirst)
	if !ok {
		t.Fatal("root folder label cell not found")
	}
	if st.GetForeground() != a.th.GitDeleted.GetForeground() {
		t.Fatalf("root folder color should reflect deleted README.md")
	}
	// Staged change: dimmed only when explorer.dimStagedGitColors is enabled.
	gitRun(t, root, "add", "main.go")
	a.refreshGit()
	canvas = renderCanvas(a, 140, 36)
	st, ok = findCellStyle(findRow("main.go"), 'm')
	if !ok {
		t.Fatal("staged main.go cell not found")
	}
	if st.HasDim() {
		t.Fatal("staged file dimmed while DimStagedGitColors is off")
	}
	a.cfg.Explorer.DimStagedGitColors = true
	canvas = renderCanvas(a, 140, 36)
	st, ok = findCellStyle(findRow("main.go"), 'm')
	if !ok || !st.HasDim() {
		t.Fatal("staged file not dimmed with DimStagedGitColors on")
	}
	// Disabling status colors restores the normal sidebar text color.
	a.cfg.Explorer.GitStatusColors = boolPtrP5(false)
	canvas = renderCanvas(a, 140, 36)
	st, ok = findCellStyle(findRow("main.go"), 'm')
	if !ok {
		t.Fatal("main.go cell missing with colors off")
	}
	if st.GetForeground() == a.th.GitModified.GetForeground() {
		t.Fatal("status colors still applied when explorerGitStatusColors is off")
	}
}

var _ = ui.NewCanvas
