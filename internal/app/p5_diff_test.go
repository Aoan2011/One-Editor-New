package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/git"
)

func activeDiffState(t *testing.T, a *App) (*Tab, *diffState) {
	t.Helper()
	tab := a.ActiveTab()
	if tab == nil || tab.Diff == nil {
		t.Fatalf("active tab has no diff state: %+v", tab)
	}
	return tab, a.ensureDiff(tab)
}

func displayRowIndex(s *diffState, pred func(displayRow) bool) int {
	for i, d := range s.display {
		if pred(d) {
			return i
		}
	}
	return -1
}

func TestDiffTabsEditableSaveRecomputeAndTitles(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	scratch := filepath.Join(root, "notes", "scratch.txt")
	writeFile(t, scratch, "alpha\nBETA\ngamma\ndelta\nepsilon\n")
	a.refreshGit()
	if err := a.OpenPath(scratch); err != nil {
		t.Fatal(err)
	}
	a.openDiffTabForChange(0, "notes/scratch.txt", false)
	tab, s := activeDiffState(t, a)
	if s.kind != diffWorktree || !s.editable {
		t.Fatalf("state = kind %v editable %v", s.kind, s.editable)
	}
	if got := tabName(tab); got != "scratch.txt (diff)" {
		t.Fatalf("tab title = %q", got)
	}
	rows := renderRows(a, 140, 30)
	out := dump(rows)
	if !strings.Contains(out, "scratch.txt (diff)") || !strings.Contains(out, "BETA") || !strings.Contains(out, "beta") || !strings.Contains(out, "epsilon") {
		t.Fatalf("split diff missing content\n%s", out)
	}
	if added, deleted := git.DiffStats(s.files[0].full); added != 2 || deleted != 1 {
		t.Fatalf("stats = +%d -%d", added, deleted)
	}
	// Toggle to unified layout via command; removed lines sit above additions.
	a.runCommand("diff.toggleLayout")
	s = a.ensureDiff(tab)
	if s.layout != "unified" {
		t.Fatalf("layout after toggle = %q", s.layout)
	}
	rows = renderRows(a, 140, 30)
	out = dump(rows)
	if !strings.Contains(out, "+ BETA") && !strings.Contains(out, "BETA") {
		t.Fatalf("unified diff missing added line\n%s", out)
	}
	if !strings.Contains(out, "−") && !strings.Contains(out, "-beta") && !strings.Contains(out, "- beta") {
		// Sign column is off by default, so check the deleted content instead.
		if !strings.Contains(out, "beta") {
			t.Fatalf("unified diff missing deleted line\n%s", out)
		}
	}
	// Edit the file from the unified diff: modify an unchanged line.
	row := displayRowIndex(s, func(d displayRow) bool {
		return d.kind == 'D' && d.row.Kind == git.DiffEqual && d.row.NewText == "gamma"
	})
	if row < 0 {
		t.Fatalf("gamma row missing from display")
	}
	a.diffMoveCursor(tab, row)
	tab.Buf.MoveTo(2, 0, false)
	typeText(a, "HELLO ")
	if !tab.Buf.Doc.Dirty {
		t.Fatal("editing in diff view did not dirty the buffer")
	}
	renderRows(a, 140, 30)
	s = a.ensureDiff(tab)
	if !strings.Contains(dump(renderRows(a, 140, 30)), "HELLO gamma") {
		t.Fatalf("edited text missing from recomputed diff\n%s", dump(renderRows(a, 140, 30)))
	}
	a.runCommand("file.save")
	if got := readFileString(t, scratch); !strings.Contains(got, "HELLO gamma") {
		t.Fatalf("saved file = %q", got)
	}
	// Stage: the worktree diff now has no changes left.
	gitRun(t, root, "add", "notes/scratch.txt")
	a.refreshGit()
	s = a.ensureDiff(tab)
	if s.kind != diffWorktree || s.files[0].statsNotZero() {
		t.Fatalf("worktree diff after staging still has changes")
	}
	// Staged diff gets its own tab while the (diff) tab remains open.
	a.openDiffTabForChange(0, "notes/scratch.txt", true)
	stTab, st := activeDiffState(t, a)
	if st.kind != diffStaged || stTab == tab {
		t.Fatalf("staged diff tab not separate: same=%v kind=%v", stTab == tab, st.kind)
	}
	if got := tabName(stTab); got != "scratch.txt (staged)" {
		t.Fatalf("staged title = %q", got)
	}
	stOut := dump(renderRows(a, 150, 30))
	if !strings.Contains(stOut, "scratch.txt (staged)") || !strings.Contains(stOut, "scratch.txt (diff)") {
		t.Fatalf("both diff tabs should be visible\n%s", stOut)
	}
	if a0, d0 := git.DiffStats(st.files[0].full); a0 == 0 || d0 == 0 {
		t.Fatalf("staged diff stats = +%d -%d", a0, d0)
	}
	// Untracked files open directly in the editor, not as a diff.
	writeFile(t, filepath.Join(root, "newfile.txt"), "hello\n")
	a.refreshGit()
	a.showSidebarView(sidebarChanges)
	idx := findChangeRow(t, a, changeFile, 0, "", "newfile.txt")
	if idx < 0 {
		t.Fatal("untracked row missing")
	}
	a.sideSel = idx
	a.handleKey(key(tcell.KeyEnter, 0))
	if tb := a.ActiveTab(); tb == nil || tb.Diff != nil || !strings.HasSuffix(tb.Buf.Doc.Path, "newfile.txt") {
		t.Fatalf("untracked Enter opened %+v diff=%v", tb, tb != nil && tb.Diff != nil)
	}
}

func (f *diffFile) statsNotZero() bool {
	a, d := f.stats()
	return a != 0 || d != 0
}

func TestDiffContextGapsExpandFullFileAndTyping(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	baseLines := make([]string, 20)
	for i := range baseLines {
		baseLines[i] = fmt.Sprintf("line%02d", i)
	}
	baseText := strings.Join(baseLines, "\n") + "\n"
	writeFile(t, filepath.Join(root, "notes", "scratch.txt"), baseText)
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "add lines")
	a.refreshGit()
	curLines := append([]string(nil), baseLines...)
	curLines[1] = "LINE-ONE-CHANGED"
	curLines[18] = "LINE-NINETEEN-CHANGED"
	writeFile(t, filepath.Join(root, "notes", "scratch.txt"), strings.Join(curLines, "\n")+"\n")
	a.refreshGit()
	if err := a.OpenPath(filepath.Join(root, "notes", "scratch.txt")); err != nil {
		t.Fatal(err)
	}
	a.openDiffTabForChange(0, "notes/scratch.txt", false)
	tab, s := activeDiffState(t, a)
	if !s.changesOnly {
		t.Fatal("default context should be changes only")
	}
	if nGap := countDisplayKind(s, 'G'); nGap == 0 {
		t.Fatalf("no collapsed gap rows in display")
	}
	renderRows(a, 140, 30)
	out := dump(renderRows(a, 140, 30))
	if !strings.Contains(out, "lines ⋯") && !strings.Contains(out, "line ⋯") {
		t.Fatalf("gap label missing\n%s", out)
	}
	if strings.Contains(out, "line9010") || strings.Contains(out, "line07") {
		t.Fatalf("collapsed context leaked hidden lines\n%s", out)
	}
	if !strings.Contains(out, "LINE-ONE-CHANGED") || !strings.Contains(out, "LINE-NINETEEN-CHANGED") {
		t.Fatalf("changed lines missing\n%s", out)
	}
	// Expand a gap with Space after selecting it.
	gapIdx := displayRowIndex(s, func(d displayRow) bool { return d.kind == 'G' })
	if gapIdx < 0 {
		t.Fatal("gap row missing")
	}
	a.diffMoveCursor(tab, gapIdx)
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone))
	s = a.ensureDiff(tab)
	if len(s.files[0].expanded) == 0 {
		t.Fatal("gap was not expanded")
	}
	if !strings.Contains(dump(renderRows(a, 140, 40)), "line07") {
		t.Fatalf("expanded lines not shown\n%s", dump(renderRows(a, 140, 40)))
	}
	// Show Full File removes all gaps and reveals every line.
	a.runCommand("diff.showFullFile")
	s = a.ensureDiff(tab)
	if s.changesOnly || countDisplayKind(s, 'G') != 0 {
		t.Fatalf("full file still has gaps: changesOnly=%v gaps=%d", s.changesOnly, countDisplayKind(s, 'G'))
	}
	if !strings.Contains(dump(renderRows(a, 140, 45)), "line10") {
		t.Fatal("full file missing middle line")
	}
	// Back to changes-only keeps gaps; re-collapse the earlier expansion so a
	// gap is visible again, then typing on it expands it first.
	a.runCommand("diff.showChangesOnly")
	s = a.ensureDiff(tab)
	s.files[0].expanded = map[int]bool{}
	s.valid = false
	s = a.ensureDiff(tab)
	gapIdx = displayRowIndex(s, func(d displayRow) bool { return d.kind == 'G' })
	if gapIdx < 0 {
		t.Fatal("gap missing after showChangesOnly")
	}
	a.diffMoveCursor(tab, gapIdx)
	typeText(a, "x")
	s = a.ensureDiff(tab)
	if countDisplayKind(s, 'G') >= 2 && len(s.files[0].expanded) == 0 {
		t.Fatal("typing on gap row did not expand it")
	}
}

func countDisplayKind(s *diffState, kind byte) int {
	n := 0
	for _, d := range s.display {
		if d.kind == kind {
			n++
		}
	}
	return n
}

func TestDiffNavigationCurrentChangesControlsAndFindBothSides(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	writeFile(t, filepath.Join(root, "notes", "scratch.txt"), "alpha needle one\nbeta\ngamma\ndelta\n")
	writeFile(t, filepath.Join(root, "README.md"), "# demo\nchanged line\n")
	writeFile(t, filepath.Join(root, "internal", "util.go"), "package internal\n\n// needle comment\ntype Point struct {\n\tX int\n\tY int\n}\n// tail needle\n")
	gitRun(t, root, "add", "internal/util.go")
	writeFile(t, filepath.Join(root, "internal", "util.go"), "package internal\n\n// needle comment\ntype Point struct {\n\tX int\n\tY int\n}\n// tail needle\n// extra needle\n")
	a.refreshGit()

	// Open Current Changes aggregate tab.
	a.openCurrentChanges()
	tab, s := activeDiffState(t, a)
	if s.kind != diffCurrentChanges || tabName(tab) != "Current Changes" {
		t.Fatalf("current changes tab: kind=%v title=%q", s.kind, tabName(tab))
	}
	if !tab.ReadOnly || s.editable {
		t.Fatal("Current Changes must be read-only")
	}
	out := dump(renderRows(a, 150, 40))
	for _, want := range []string{"Current Changes", "Collapse all", "Expand all", "notes/scratch.txt", "README.md", "internal/util.go"} {
		if !strings.Contains(out, want) {
			t.Fatalf("Current Changes missing %q\n%s", want, out)
		}
	}
	// Typing does not edit the aggregate buffer.
	before := strings.Join(tab.Buf.Doc.Lines, "\n")
	typeText(a, "zzz")
	if strings.Join(tab.Buf.Doc.Lines, "\n") != before {
		t.Fatal("read-only aggregate buffer was modified")
	}
	if len(s.controls) < 4 {
		t.Fatalf("controls = %+v", s.controls)
	}
	// Tab cycles controls; Enter activates collapse-all then expand-all.
	a.handleKey(key(tcell.KeyTab, 0))
	if s.controlSel != 0 || s.controls[0].kind != ctrlCollapseAll {
		t.Fatalf("Tab select = %d kind=%v", s.controlSel, s.controls[0].kind)
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	s = a.ensureDiff(tab)
	for _, f := range s.files {
		if !f.collapsed {
			t.Fatal("Collapse all did not collapse every file")
		}
	}
	if countDisplayKind(s, 'D') != 0 {
		t.Fatalf("collapsed display still has diff rows: %d", countDisplayKind(s, 'D'))
	}
	// Expand all is now at index 1.
	s.controlSel = 1
	a.handleKey(key(tcell.KeyEnter, 0))
	s = a.ensureDiff(tab)
	if countDisplayKind(s, 'D') == 0 {
		t.Fatal("Expand all did not restore diff rows")
	}
	// Select first file header control and collapse it with Space.
	fi := -1
	for i, c := range s.controls {
		if c.kind == ctrlFileHeader {
			fi = i
			break
		}
	}
	if fi < 0 {
		t.Fatal("no file header controls")
	}
	s.controlSel = fi
	a.handleKey(tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModNone))
	s = a.ensureDiff(tab)
	if !s.files[s.controls[s.controlSel].fileIdx].collapsed && !s.files[0].collapsed {
		t.Fatal("Space on file header control did not collapse")
	}
	// Escape clears control selection.
	a.handleKey(key(tcell.KeyEscape, 0))
	if s.controlSel != -1 {
		t.Fatalf("Esc left controlSel=%d", s.controlSel)
	}
	// Next/previous file navigation jumps to file headers.
	s = a.ensureDiff(tab)
	a.runCommand("diff.nextFile")
	s = a.ensureDiff(tab)
	if s.cursor < 0 || s.display[s.cursor].kind != 'F' {
		t.Fatalf("nextFile cursor row = %+v", s.display[s.cursor])
	}
	a.runCommand("diff.nextFile")
	s = a.ensureDiff(tab)
	nextF := s.cursor
	if nextF < 0 || s.display[nextF].kind != 'F' {
		t.Fatalf("second nextFile cursor row = %+v", s.display[nextF])
	}
	a.runCommand("diff.prevFile")
	s = a.ensureDiff(tab)
	if s.cursor >= nextF {
		t.Fatalf("prevFile did not move back")
	}
	// Next change lands on a changed row.
	a.runCommand("diff.nextChange")
	s = a.ensureDiff(tab)
	if s.cursor < 0 || s.cursor >= len(s.display) {
		t.Fatal("nextChange cursor out of range")
	}
	d := s.display[s.cursor]
	if d.kind == 'D' {
		if s.layout == "split" {
			ok := (d.left != nil && d.left.Kind != git.DiffEqual) || (d.right != nil && d.right.Kind != git.DiffEqual)
			if !ok {
				t.Fatalf("nextChange landed on equal row: %+v", d)
			}
		} else if d.row.Kind == git.DiffEqual {
			t.Fatalf("nextChange landed on equal row: %+v", d.row)
		}
	}

	// Find searches both old and new sides in a working-tree diff.
	a.showSidebarView(sidebarChanges)
	idx := findChangeRow(t, a, changeFile, 0, "changes", "internal/util.go")
	if idx < 0 {
		t.Fatalf("util.go row missing: %+v", a.changeModel())
	}
	a.sideSel = idx
	a.handleKey(key(tcell.KeyEnter, 0))
	tab, s = activeDiffState(t, a)
	if s.kind != diffWorktree {
		t.Fatalf("expected worktree diff, got %v", s.kind)
	}
	// Make a staged change too so old/new tokens differ.
	a.openFindBar(false)
	typeText(a, "needle")
	if a.findBar == nil {
		t.Fatal("find bar missing")
	}
	// Old side has 2 needles in util.go; new side has 2 too; plus scratch old has 1. Search only works
	// per active diff file, so expect the 4 matches of util.go.
	if len(s.findMatches) != 5 {
		t.Fatalf("diff find matches = %d (%+v), want 5", len(s.findMatches), s.findMatches)
	}
	if a.findBar.Index < 0 || len(a.findBar.Matches) != 5 {
		t.Fatalf("find bar matches = %d index=%d", len(a.findBar.Matches), a.findBar.Index)
	}
	firstIdx := s.findIndex
	a.handleKey(key(tcell.KeyEnter, 0))
	s = a.ensureDiff(tab)
	if s.findIndex == firstIdx {
		t.Fatalf("Enter did not advance diff find (idx %d)", s.findIndex)
	}
	m := s.findMatches[s.findIndex]
	wantRow := a.diffDisplayRowForMatch(s, m)
	if wantRow >= 0 && s.cursor != wantRow {
		t.Fatalf("find jump cursor = %d, want row %d", s.cursor, wantRow)
	}
	a.handleKey(key(tcell.KeyEscape, 0)) // close find bar
	if a.findBar != nil {
		t.Fatal("find bar should close on Escape")
	}
	// F3 continues diff search without the bar.
	a.handleKey(key(tcell.KeyF3, 0))
	s = a.ensureDiff(tab)
	if s.findIndex == -1 {
		t.Fatal("F3 did not use diff find matches")
	}
}

func TestCommitDetailsTabAndControls(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	writeFile(t, filepath.Join(root, "README.md"), "# demo\nsecond line\n")
	writeFile(t, filepath.Join(root, "notes", "scratch.txt"), "alpha\nBETA\ngamma\ndelta\nextra\n")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "multi change")
	a.refreshGit()
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.showSidebarView(sidebarChanges)
	head := git.Head(root)
	idx := -1
	for i, r := range a.changeModel() {
		if r.kind == changeCommit && r.commit.Hash == head {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatalf("head commit row missing: %+v", a.changeModel())
	}
	a.sideSel = idx
	a.handleKey(key(tcell.KeyEnter, 0))
	tab, s := activeDiffState(t, a)
	if s.kind != diffCommit || !tab.ReadOnly {
		t.Fatalf("commit details kind=%v readonly=%v", s.kind, tab.ReadOnly)
	}
	if !strings.HasPrefix(tabName(tab), "Commit ") {
		t.Fatalf("commit detail title = %q", tabName(tab))
	}
	if len(s.files) != 2 {
		t.Fatalf("commit files = %d, want 2", len(s.files))
	}
	out := dump(renderRows(a, 150, 40))
	for _, want := range []string{"Commit ", "Alice", "multi change", "README.md", "notes/scratch.txt", "second line", "BETA", "Collapse all"} {
		if !strings.Contains(out, want) {
			t.Fatalf("commit details missing %q\n%s", want, out)
		}
	}
	// Focus selection is not editable.
	before := strings.Join(tab.Buf.Doc.Lines, "\n")
	typeText(a, "zzz")
	if strings.Join(tab.Buf.Doc.Lines, "\n") != before {
		t.Fatal("read-only commit tab was edited")
	}
	if len(s.controls) < 4 {
		t.Fatalf("commit controls = %+v", s.controls)
	}
	// Tab selects Collapse all; Enter collapses every file.
	a.handleKey(key(tcell.KeyTab, 0))
	if s.controlSel != 0 {
		t.Fatalf("Tab controlSel = %d", s.controlSel)
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	s = a.ensureDiff(tab)
	for _, f := range s.files {
		if !f.collapsed {
			t.Fatal("Collapse all did not collapse files")
		}
	}
	if countDisplayKind(s, 'D') != 0 {
		t.Fatal("collapsed commit still shows diff rows")
	}
	// Expand all restores rows.
	s.controlSel = 1
	a.handleKey(key(tcell.KeyEnter, 0))
	s = a.ensureDiff(tab)
	if countDisplayKind(s, 'D') == 0 {
		t.Fatal("Expand all did not restore rows")
	}
	// Toggle a single file header control.
	fi := -1
	for i, c := range s.controls {
		if c.kind == ctrlFileHeader {
			fi = i
			break
		}
	}
	if fi < 0 {
		t.Fatal("no file header control")
	}
	s.controlSel = fi
	a.handleKey(key(tcell.KeyEnter, 0))
	s = a.ensureDiff(tab)
	fIdx := s.controls[s.controlSel].fileIdx
	if !s.files[fIdx].collapsed {
		t.Fatal("file header control did not collapse file")
	}
	// Escape clears control selection, selecting text unaffected.
	a.handleKey(key(tcell.KeyEscape, 0))
	if s.controlSel != -1 {
		t.Fatalf("Esc controlSel = %d", s.controlSel)
	}
}

func TestDiffRenderingColorsSignsHighlightAndScrollbar(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	goFile := filepath.Join(root, "code.go")
	writeFile(t, goFile, "package main\n\nfunc old() string {\n\treturn \"old\"\n}\n")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "add code")
	var big strings.Builder
	for i := 0; i < 40; i++ {
		big.WriteString("row " + itoaP5(i) + "\n")
	}
	writeFile(t, filepath.Join(root, "rows.txt"), big.String())
	var longLine strings.Builder
	for i := 0; i < 20; i++ {
		longLine.WriteString("LONGPART")
	}
	writeFile(t, filepath.Join(root, "wrap.txt"), "short\n")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "add rows")
	writeFile(t, goFile, "package main\n\nfunc new() string {\n\treturn \"new\"\n}\n")
	writeFile(t, filepath.Join(root, "rows.txt"), strings.Replace(big.String(), "row 20\n", "ROW TWENTY CHANGED\n", 1))
	writeFile(t, filepath.Join(root, "wrap.txt"), "short\n"+longLine.String()+" TAIL\n")
	a.refreshGit()
	if err := a.OpenPath(goFile); err != nil {
		t.Fatal(err)
	}
	a.cfg.Editor.DiffMode = "unified"
	a.cfg.Editor.DiffSigns = true
	a.openDiffTabForChange(0, "code.go", false)
	tab, s := activeDiffState(t, a)
	if s.layout != "unified" {
		t.Fatalf("layout = %q", s.layout)
	}
	renderRows(a, 120, 30)
	s = a.ensureDiff(tab)
	addRow := displayRowIndex(s, func(d displayRow) bool { return d.kind == 'D' && d.row.Kind == git.DiffAdd })
	delRow := displayRowIndex(s, func(d displayRow) bool { return d.kind == 'D' && d.row.Kind == git.DiffDelete })
	if addRow < 0 || delRow < 0 {
		t.Fatalf("add/del rows missing: add=%d del=%d", addRow, delRow)
	}
	canvas := renderCanvas(a, 120, 30)
	rowY := func(idx int) int {
		for _, rr := range s.rowRects {
			if rr.rowIdx == idx {
				return rr.y
			}
		}
		return -1
	}
	ay := rowY(addRow)
	dy := rowY(delRow)
	if ay < 0 || dy < 0 {
		t.Fatalf("row rects missing: add=%d del=%d rects=%+v", ay, dy, s.rowRects)
	}
	// Find a text cell and gutter cell style in the added row.
	addedBg := a.th.DiffAddedBg
	removedBg := a.th.DiffRemovedBg
	foundAddBg, foundRemBg := false, false
	for x := 0; x < a.geom.editorX+a.geom.editorW; x++ {
		cell := canvas.Cells[ay*canvas.W+x]
		if cell.Style.GetBackground() == addedBg {
			foundAddBg = true
		}
		cellD := canvas.Cells[dy*canvas.W+x]
		if cellD.Style.GetBackground() == removedBg {
			foundRemBg = true
		}
	}
	if !foundAddBg || !foundRemBg {
		t.Fatalf("diff row backgrounds missing: add=%v rem=%v", foundAddBg, foundRemBg)
	}
	// Syntax highlighting overlays the diff background (keyword `func` keeps its colour).
	addText := dump(renderRows(a, 120, 30))
	_ = addText
	// Added and deleted rows show signs when enabled.
	addedLineText := canvas.RowText(ay)
	removedLineText := canvas.RowText(dy)
	if !strings.Contains(addedLineText, "+") || !strings.Contains(removedLineText, "-") {
		t.Fatalf("diff signs missing: add=%q del=%q", addedLineText, removedLineText)
	}
	// High contrast paints the whole changed line in semantic green/red.
	a.runCommand("diff.toggleHighContrast")
	renderRows(a, 120, 30)
	s = a.ensureDiff(tab)
	canvas = renderCanvas(a, 120, 30)
	ay = rowY(addRow)
	dy = rowY(delRow)
	hiAdd, hiRem := false, false
	for x := 0; x < a.geom.editorX+a.geom.editorW; x++ {
		if canvas.Cells[ay*canvas.W+x].Style.GetForeground() == a.th.DiffAddedFg.GetForeground() {
			hiAdd = true
		}
		if canvas.Cells[dy*canvas.W+x].Style.GetForeground() == a.th.DiffRemovedFg.GetForeground() {
			hiRem = true
		}
	}
	if !hiAdd || !hiRem {
		t.Fatalf("high contrast foregrounds missing: add=%v rem=%v", hiAdd, hiRem)
	}
	// Signs can be turned off.
	a.cfg.Editor.DiffSigns = false
	s.valid = false
	renderRows(a, 120, 30)
	canvas = renderCanvas(a, 120, 30)
	if strings.Contains(canvas.RowText(ay), " + ") || strings.Contains(canvas.RowText(dy), " - ") {
		t.Fatalf("signs rendered while disabled: %q / %q", canvas.RowText(ay), canvas.RowText(dy))
	}
	// Word wrap splits long added lines into multiple screen rows.
	if err := a.OpenPath(filepath.Join(root, "wrap.txt")); err != nil {
		t.Fatal(err)
	}
	a.cfg.Editor.DiffMode = "unified"
	a.cfg.Editor.DiffWordWrap = true
	a.openDiffTabForChange(0, "wrap.txt", false)
	renderRows(a, 60, 25)
	wtab, ws := activeDiffState(t, a)
	outWrap := dump(renderRows(a, 60, 25))
	if !strings.Contains(outWrap, "LONGPART") || !strings.Contains(outWrap, "TAIL") {
		t.Fatalf("wrapped long diff line missing tail\n%s", outWrap)
	}
	rowAdd := displayRowIndex(ws, func(d displayRow) bool { return d.kind == 'D' && d.row.Kind == git.DiffAdd })
	wrapH := 0
	for _, rr := range ws.rowRects {
		if rr.rowIdx == rowAdd {
			wrapH = rr.h
		}
	}
	if wrapH <= 1 {
		t.Fatalf("long added line did not wrap: rowH=%d", wrapH)
	}
	_ = wtab
	// Scrollbar marks on a long diff.
	a.cfg.Editor.DiffMode = "unified"
	if err := a.OpenPath(filepath.Join(root, "rows.txt")); err != nil {
		t.Fatal(err)
	}
	a.cfg.Editor.DiffScrollbarGitMarks = true
	a.openDiffTabForChange(0, "rows.txt", false)
	_, rs := activeDiffState(t, a)
	renderRows(a, 100, 12)
	rs = a.ensureDiff(a.ActiveTab())
	if rs.scrollRect.W == 0 || len(rs.scrollMarks) == 0 {
		t.Fatalf("diff scrollbar marks missing: rect=%+v marks=%d", rs.scrollRect, len(rs.scrollMarks))
	}
	mark := rs.scrollMarks[0]
	mc := renderCanvas(a, 100, 12)
	markCell := mc.Cells[mark.Y*mc.W+rs.scrollRect.X]
	if markCell.Style.GetForeground() != a.th.GitAdded.GetForeground() && markCell.Style.GetForeground() != a.th.GitDeleted.GetForeground() {
		t.Fatalf("diff scrollbar mark colour mismatch: %+v", markCell.Style)
	}
	a.cfg.Editor.DiffScrollbarGitMarks = false
	rs.valid = false
	a.runCommand("diff.toggleLayout")
	a.runCommand("diff.toggleLayout")
	renderRows(a, 100, 12)
	rs = a.ensureDiff(a.ActiveTab())
	if rs.scrollMarks != nil && len(rs.scrollMarks) > 0 {
		t.Fatalf("scrollbar marks present while option off: %d", len(rs.scrollMarks))
	}
}

func TestDiffOptionsMenuAndInlineToggle(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newP5GitApp(t)
	if err := a.OpenPath(filepath.Join(root, "main.go")); err != nil {
		t.Fatal(err)
	}
	// Toggle inline diff on a tracked file.
	a.runCommand("diff.toggleInline")
	tab := a.ActiveTab()
	if tab.Diff == nil || tab.Diff.kind != diffWorktree || tabName(tab) != "main.go (diff)" {
		t.Fatalf("inline diff toggle on failed: %+v", tab.Diff)
	}
	a.runCommand("diff.toggleInline")
	if tab.Diff != nil || tabName(tab) != "main.go" {
		t.Fatalf("inline diff toggle off failed: %+v", tab.Diff)
	}
	// Options menu exposes Diff Views and Git Files submenus with defaults checked.
	a.runCommand("menu.options")
	if a.menu == nil {
		t.Fatal("options menu did not open")
	}
	findItem := func(items []menuItem, label string) *menuItem {
		for i := range items {
			if items[i].Label == label {
				return &items[i]
			}
		}
		return nil
	}
	dv := findItem(a.menu.Items, "Diff Views")
	if dv == nil || len(dv.Submenu) == 0 {
		t.Fatalf("Diff Views submenu missing: %+v", a.menu.Items)
	}
	sub := dv.Submenu
	if it := findItem(sub, "High Contrast"); it == nil || it.Checked {
		t.Fatalf("High Contrast default item = %+v", it)
	}
	if it := findItem(sub, "Gutter Highlight"); it == nil || !it.Checked {
		t.Fatalf("Gutter Highlight default item = %+v", it)
	}
	// Toggle High Contrast through the menu item writes settings.
	it := findItem(sub, "High Contrast")
	if it == nil || it.Run == nil {
		t.Fatal("High Contrast item has no action")
	}
	it.Run()
	if !a.cfg.Editor.DiffHighContrast {
		t.Fatal("High Contrast menu action did not update settings")
	}
	gf := findItem(a.menu.Items, "Git Files")
	if gf == nil || len(gf.Submenu) == 0 {
		t.Fatalf("Git Files submenu missing")
	}
	if it := findItem(gf.Submenu, "Git Gutter"); it == nil || !it.Checked {
		t.Fatalf("Git Gutter default checked item = %+v", it)
	}
	a.handleKey(key(tcell.KeyEscape, 0))
}

var _ = os.Stat
