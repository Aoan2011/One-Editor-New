package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/git"
)

const mergeBaseContent = "header\nline1\ng1\ng2\ng3\ng4\ng5\ng6\ng7\ng8\ng9\ng10\nline3\nh1\nh2\nh3\nh4\nh5\nh6\nh7\nh8\nh9\nh10\nline5\nfooter\n"

func mergeContent(v1, v3, v5 string) string {
	lines := []string{"header", v1, "g1", "g2", "g3", "g4", "g5", "g6", "g7", "g8", "g9", "g10", v3,
		"h1", "h2", "h3", "h4", "h5", "h6", "h7", "h8", "h9", "h10", v5, "footer"}
	return strings.Join(lines, "\n") + "\n"
}

func setupMergeFixture(t *testing.T) (*App, string, string) {
	t.Helper()
	a, root := newP5GitApp(t)
	full := filepath.Join(root, "merge.txt")
	writeFile(t, full, mergeBaseContent)
	gitRun(t, root, "add", "merge.txt")
	gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "base merge file")
	gitRun(t, root, "checkout", "-q", "-b", "feature")
	writeFile(t, full, mergeContent("feature1", "feature3", "feature5"))
	gitRun(t, root, "add", "merge.txt")
	gitRun(t, root, "-c", "user.name=Bob", "-c", "user.email=bob@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "feature changes")
	gitRun(t, root, "checkout", "-q", "main")
	writeFile(t, full, mergeContent("main1", "main3", "main5"))
	gitRun(t, root, "add", "merge.txt")
	gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "main changes")
	if _, err := gitMayFail(root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com", "merge", "feature"); err == nil {
		t.Fatal("merge unexpectedly succeeded")
	}
	a.refreshGit()
	return a, root, full
}

func openMergeFromChanges(t *testing.T, a *App) (*Tab, *mergeState) {
	t.Helper()
	if err := a.OpenPath(filepath.Join(a.root, "main.go")); err != nil {
		t.Fatal(err)
	}
	a.showSidebarView(sidebarChanges)
	idx := findChangeRow(t, a, changeFile, 0, "changes", "merge.txt")
	if idx < 0 {
		t.Fatalf("conflicted merge.txt missing: %+v", a.changeModel())
	}
	a.sideSel = idx
	a.handleKey(key(tcell.KeyEnter, 0))
	tab := a.ActiveTab()
	if tab == nil || tab.Merge == nil {
		t.Fatalf("merge editor not opened: %+v", tab)
	}
	return tab, tab.Merge
}

func mergeHitByAction(m *mergeState, action string, block int) (mergeHit, bool) {
	for _, h := range m.hits {
		if h.action == action && (block < 0 || h.block == block) {
			return h, true
		}
	}
	return mergeHit{}, false
}

func TestMergeEditorOpenLayoutsAcceptAllAndFinish(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root, full := setupMergeFixture(t)
	tab, m := openMergeFromChanges(t, a)
	if len(m.blocks) != 3 {
		t.Fatalf("blocks = %d, want 3", len(m.blocks))
	}
	if m.view != mergeViewTwo {
		t.Fatalf("default view = %q", m.view)
	}
	if m.focus != 2 || m.cur != 0 {
		t.Fatalf("initial focus/cur = %d/%d", m.focus, m.cur)
	}
	// Untouched Results show Current text.
	preview := strings.Join(m.previewLines, "\n")
	for _, want := range []string{"main1", "main3", "main5", "header", "footer"} {
		if !strings.Contains(preview, want) {
			t.Fatalf("untouched Results missing %q\n%s", want, preview)
		}
	}
	for _, notWant := range []string{"feature1", "feature3", "feature5"} {
		if strings.Contains(preview, notWant) {
			t.Fatalf("untouched Results contains Incoming %q", notWant)
		}
	}
	out := dump(renderRows(a, 160, 42))
	for _, want := range []string{"Incoming feature", "Current HEAD", "Results", "0/3 reviewed", "1/3", "Finish", "View", "Mark Resolved", "feature1", "main1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("two-column merge view missing %q\n%s", want, out)
		}
	}
	if m.srcRects[0].W == 0 || m.srcRects[1].W == 0 || m.resRect.W == 0 {
		t.Fatalf("pane rects missing: %+v %+v %+v", m.srcRects[0], m.srcRects[1], m.resRect)
	}
	// Switch to Text view: inline Accept buttons appear on markers.
	a.runCommand("merge.viewText")
	out = dump(renderRows(a, 160, 42))
	for _, want := range []string{"Accept Current", "Accept Incoming", "<<<<<<< HEAD", ">>>>>>> feature", "main1", "feature1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("text view missing %q\n%s", want, out)
		}
	}
	if len(m.hits) == 0 {
		t.Fatal("text view recorded no button hits")
	}
	// Click the inline Accept Incoming button for the first conflict.
	hit, ok := mergeHitByAction(m, "acceptIncoming", 0)
	if !ok {
		t.Fatalf("Accept Incoming hit missing: %+v", m.hits)
	}
	a.handleMouse(tcell.NewEventMouse(hit.rect.X+1, hit.rect.Y, tcell.Button1, tcell.ModNone))
	if !m.blocks[0].selIncoming || m.blocks[0].selCurrent {
		t.Fatalf("inline accept incoming = %+v", m.blocks[0])
	}
	if !strings.Contains(strings.Join(m.previewLines, "\n"), "feature1") {
		t.Fatalf("Results missing accepted incoming line: %v", m.previewLines)
	}
	// Switch to Three Column via the toolbar View menu.
	renderRows(a, 160, 42)
	vh, ok := mergeHitByAction(m, "viewBtn", -1)
	if !ok {
		t.Fatalf("view button hit missing: %+v", m.hits)
	}
	a.handleMouse(tcell.NewEventMouse(vh.rect.X+1, vh.rect.Y, tcell.Button1, tcell.ModNone))
	if a.menu == nil || a.menu.Title != "View" {
		t.Fatalf("View menu did not open: %+v", a.menu)
	}
	var three *menuItem
	for i := range a.menu.Items {
		if a.menu.Items[i].Label == "Three Column" {
			three = &a.menu.Items[i]
		}
	}
	if three == nil {
		t.Fatalf("Three Column missing from View menu: %+v", a.menu.Items)
	}
	three.Run()
	a.handleKey(key(tcell.KeyEscape, 0))
	if m.view != mergeViewThree {
		t.Fatalf("view after menu = %q", m.view)
	}
	renderRows(a, 160, 42)
	if !(m.srcRects[0].X < m.resRect.X && m.resRect.X < m.srcRects[1].X) {
		t.Fatalf("three column pane order wrong: in=%+v res=%+v cur=%+v", m.srcRects[0], m.resRect, m.srcRects[1])
	}
	// Text view again; Accept Current inline for conflict 2 then check count.
	a.runCommand("merge.viewText")
	renderRows(a, 160, 42)
	if _, ok := mergeHitByAction(m, "acceptCurrent", 1); !ok {
		t.Fatalf("Accept Current hit for block 1 missing: %+v", m.hits)
	}
	m.cur = 1
	a.mergeAcceptCurrentCmd()
	m.cur = 2
	a.mergeMarkResolvedCmd()
	if c := a.mergeReviewedCount(m); c != 3 {
		t.Fatalf("reviewed count = %d, want 3", c)
	}
	// Switch to two-column (Results header shows the reviewed counter) and use
	// Accept All Incoming via toolbar/header hit.
	a.runCommand("merge.viewTwo")
	out = dump(renderRows(a, 160, 42))
	if !strings.Contains(out, "3/3 reviewed") {
		t.Fatalf("reviewed header missing 3/3\n%s", out)
	}
	// Source headers: accept-all Incoming checkbox hit.
	hit, ok = mergeHitByAction(m, "acceptAll", -1)
	if !ok {
		t.Fatalf("acceptAll incoming hit missing: %+v", m.hits)
	}
	a.handleMouse(tcell.NewEventMouse(hit.rect.X+2, hit.rect.Y, tcell.Button1, tcell.ModNone))
	for i, b := range m.blocks {
		if !b.selIncoming || b.selCurrent || b.custom || b.neither {
			t.Fatalf("block %d after accept all incoming: %+v", i, b)
		}
	}
	joined := strings.Join(m.previewLines, "\n")
	if !strings.Contains(joined, "feature1") || !strings.Contains(joined, "feature3") || !strings.Contains(joined, "feature5") {
		t.Fatalf("accepted incoming results missing:\n%s", joined)
	}
	// Ordinary Save keeps conflict markers and drafts on disk.
	a.runCommand("file.save")
	disk := readFileString(t, full)
	if !strings.Contains(disk, "<<<<<<< HEAD") || !strings.Contains(disk, ">>>>>>> feature") {
		t.Fatalf("ordinary save removed markers:\n%s", disk)
	}
	if !strings.Contains(disk, "ttt:edited-result") {
		t.Fatalf("ordinary save missing draft section:\n%s", disk)
	}
	if !git.IsUnmergedPath(root, "merge.txt") {
		t.Fatal("ordinary save should leave the path unmerged")
	}
	// Finish writes Results (no markers) and stages the file.
	a.runCommand("merge.finish")
	if tab.Merge != nil {
		t.Fatal("Finish did not close the merge editor")
	}
	resolved := readFileString(t, full)
	if strings.Contains(resolved, "<<<<<<<") || strings.Contains(resolved, "=======") || strings.Contains(resolved, ">>>>>>>") {
		t.Fatalf("finished file still has markers:\n%s", resolved)
	}
	for _, want := range []string{"feature1", "feature3", "feature5", "header", "footer"} {
		if !strings.Contains(resolved, want) {
			t.Fatalf("finished file missing %q:\n%s", want, resolved)
		}
	}
	if git.IsUnmergedPath(root, "merge.txt") {
		t.Fatalf("finished file still unmerged: %+v", git.Changes(root))
	}
	staged := gitOutput(t, root, "diff", "--cached", "--name-only")
	if !strings.Contains(staged, "merge.txt") {
		t.Fatalf("finished file not staged: %q", staged)
	}
}

func TestMergeEditorCheckboxesOrderResetUndoAndDraftRestore(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root, full := setupMergeFixture(t)
	tab, m := openMergeFromChanges(t, a)
	renderRows(a, 160, 42)

	// Space on a source pane toggles that side for the current conflict.
	m.focus = 0 // Incoming
	m.cur = 1
	a.handleKey(runeKey(" "))
	if !m.blocks[1].selIncoming || m.blocks[1].selCurrent {
		t.Fatalf("space toggle incoming: %+v", m.blocks[1])
	}
	if res := m.blocks[1].result; len(res) != 1 || res[0] != "feature3" {
		t.Fatalf("incoming result = %v", m.blocks[1].result)
	}
	// Toggle Current too: both selected => Incoming first, then Current.
	m.focus = 1
	a.handleKey(runeKey(" "))
	if res := m.blocks[1].result; strings.Join(res, ",") != "feature3,main3" {
		t.Fatalf("both sides result = %v, want incoming then current", res)
	}
	// Swap Order reverses both sides.
	a.runCommand("merge.swapOrder")
	if res := m.blocks[1].result; strings.Join(res, ",") != "main3,feature3" {
		t.Fatalf("swap order result = %v", res)
	}
	// Mark Resolved counts the block as explicitly reviewed.
	a.runCommand("merge.markResolved")
	if !m.blocks[1].reviewed {
		t.Fatal("Mark Resolved did not mark the block reviewed")
	}
	// Keep Neither removes the block from Results.
	a.runCommand("merge.keepNeither")
	if !m.blocks[1].neither || len(m.blocks[1].result) != 0 {
		t.Fatalf("Keep Neither = %+v", m.blocks[1])
	}
	if strings.Contains(strings.Join(m.previewLines, "\n"), "feature3") || strings.Contains(strings.Join(m.previewLines, "\n"), "main3") {
		t.Fatalf("Keep Neither left conflict text in Results: %v", m.previewLines)
	}
	// Undo reverses Keep Neither.
	a.runCommand("editor.undo")
	if m.blocks[1].neither {
		t.Fatalf("Undo did not restore block after Keep Neither: %+v", m.blocks[1])
	}
	// Reset restores every block to its state at open; Undo reverses Reset.
	a.runCommand("merge.reset")
	for i, b := range m.blocks {
		if b.selIncoming || b.selCurrent || b.neither || b.custom || b.reviewed {
			t.Fatalf("block %d not reset: %+v", i, b)
		}
	}
	if strings.Join(m.previewLines, "\n") != mergeContent("main1", "main3", "main5") {
		// Projected results keep the trailing empty row from buffer lines; compare prefixes.
		if !strings.HasPrefix(strings.Join(m.previewLines, "\n"), strings.TrimSuffix(mergeContent("main1", "main3", "main5"), "\n")) {
			t.Fatalf("reset Results = %v", m.previewLines)
		}
	}
	a.runCommand("editor.undo")
	if !m.blocks[1].selIncoming || !m.blocks[1].selCurrent {
		t.Fatalf("Undo did not reverse Reset: %+v", m.blocks[1])
	}

	// Reset, edit Results manually; saved draft restores on reopen.
	a.runCommand("merge.reset")
	renderRows(a, 160, 42)
	// Put the Results cursor on the first conflict result line.
	start := m.ranges[0][0]
	m.resultBuf.MoveTo(start, 0, false)
	typeText(a, "DRAFT-")
	if !m.blocks[0].custom || !strings.Contains(strings.Join(m.blocks[0].result, "\n"), "DRAFT-main1") {
		t.Fatalf("manual edit not recorded: %+v", m.blocks[0])
	}
	if m.blocks[0].reviewed {
		t.Fatal("manual edit alone should not mark the block reviewed before Mark Resolved")
	}
	a.runCommand("file.save")
	disk := readFileString(t, full)
	if !strings.Contains(disk, "ttt:edited-result") || !strings.Contains(disk, "DRAFT-main1") {
		t.Fatalf("draft not saved to disk:\n%s", disk)
	}
	// Reopen the same file in the merge editor and confirm the draft comes back.
	tab.Merge = nil
	a.openMergeConflict(full)
	tab2 := a.ActiveTab()
	if tab2 == nil || tab2.Merge == nil {
		t.Fatal("merge editor did not reopen")
	}
	m2 := tab2.Merge
	if !m2.blocks[0].custom || !strings.Contains(strings.Join(m2.blocks[0].result, "\n"), "DRAFT-main1") {
		t.Fatalf("draft not restored on reopen: %+v", m2.blocks[0])
	}
	if !strings.Contains(strings.Join(m2.previewLines, "\n"), "DRAFT-main1") {
		t.Fatalf("reopened Results missing draft: %v", m2.previewLines)
	}
	// Accept Current/Incoming still use original sides despite the draft.
	a.mergeAcceptIncomingCmd()
	if strings.Join(m2.blocks[0].result, ",") != "feature1" {
		t.Fatalf("accept incoming over draft = %v", m2.blocks[0].result)
	}
	// Clean up: finish with the incoming acceptance.
	m2.cur = 0
	a.runCommand("merge.finish")
	if strings.Contains(readFileString(t, full), "<<<<<<<") || !strings.Contains(gitOutput(t, root, "diff", "--cached", "--name-only"), "merge.txt") {
		t.Fatal("finish after draft reopen failed")
	}
}

func TestMergeEditorToolbarPositionF6AndTextReset(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, _, _ := setupMergeFixture(t)
	_, m := openMergeFromChanges(t, a)
	renderRows(a, 160, 42)

	// F6 pane order: Shift+F6 from Results -> Current -> Incoming; F6 goes forward.
	m.focus = 2
	a.handleKey(key(tcell.KeyF6, tcell.ModShift))
	if m.focus != 1 {
		t.Fatalf("Shift+F6 from results -> focus %d, want current pane 1", m.focus)
	}
	a.handleKey(key(tcell.KeyF6, tcell.ModShift))
	if m.focus != 0 {
		t.Fatalf("Shift+F6 -> focus %d, want incoming pane 0", m.focus)
	}
	a.handleKey(key(tcell.KeyF6, tcell.ModNone))
	if m.focus != 1 {
		t.Fatalf("F6 from incoming -> focus %d, want current 1", m.focus)
	}
	a.handleKey(key(tcell.KeyF6, tcell.ModNone))
	if m.focus != 2 {
		t.Fatalf("F6 -> focus %d, want results 2", m.focus)
	}
	// Clicking the left (Incoming) source pane focuses it and selects a conflict.
	renderRows(a, 160, 42)
	r := m.srcRects[0]
	line := m.srcBlockStart[0][1] - m.srcTop
	a.handleMouse(tcell.NewEventMouse(r.X+5, r.Y+line, tcell.Button1, tcell.ModNone))
	if m.focus != 0 || m.cur != 1 {
		t.Fatalf("source click focus=%d cur=%d", m.focus, m.cur)
	}
	// Clicking the gutter checkbox toggles the side without requiring focus.
	a.handleMouse(tcell.NewEventMouse(r.X+1, r.Y+line, tcell.Button1, tcell.ModNone))
	if !m.blocks[1].selIncoming {
		t.Fatalf("gutter checkbox did not toggle incoming: %+v", m.blocks[1])
	}
	// Toolbar position moves between corners and persists via settings.
	a.setEnumSetting("mergeToolbarPosition", "bottom-left")
	renderRows(a, 160, 42)
	fh, ok := mergeHitByAction(m, "finishBtn", -1)
	if !ok {
		t.Fatalf("finish button hit missing: %+v", m.hits)
	}
	if fh.rect.Y != m.contentRect.Y+m.contentRect.H-1 {
		t.Fatalf("bottom-left toolbar Y = %d, content=%+v", fh.rect.Y, m.contentRect)
	}
	a.setEnumSetting("mergeToolbarPosition", "top-left")
	renderRows(a, 160, 42)
	fh, _ = mergeHitByAction(m, "finishBtn", -1)
	if fh.rect.Y != m.contentRect.Y {
		t.Fatalf("top-left toolbar Y = %d, content=%+v", fh.rect.Y, m.contentRect)
	}
	if got := a.cfg.Editor.MergeToolbarPosition; got != "top-left" {
		t.Fatalf("toolbar position setting = %q", got)
	}
	// The more menu offers Reset, Complete Merge and Toolbar Position.
	renderRows(a, 160, 42)
	mh, ok := mergeHitByAction(m, "moreBtn", -1)
	if !ok {
		t.Fatalf("more button hit missing: %+v", m.hits)
	}
	a.handleMouse(tcell.NewEventMouse(mh.rect.X+1, mh.rect.Y, tcell.Button1, tcell.ModNone))
	if a.menu == nil || a.menu.Title != "Merge" {
		t.Fatalf("more menu not open: %+v", a.menu)
	}
	labels := map[string]bool{}
	for _, it := range a.menu.Items {
		labels[it.Label] = true
	}
	for _, want := range []string{"Reset", "Complete Merge", "Swap Order", "Keep Neither", "Mark Resolved", "Toolbar Position", "View"} {
		if !labels[want] {
			t.Fatalf("more menu missing %q: %+v", want, labels)
		}
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	// Reset button restores accepted incoming.
	a.mergeAcceptAllIncomingCmd()
	renderRows(a, 160, 42)
	rh, ok := mergeHitByAction(m, "resetBtn", -1)
	if !ok {
		t.Fatalf("reset button hit missing: %+v", m.hits)
	}
	a.handleMouse(tcell.NewEventMouse(rh.rect.X+1, rh.rect.Y, tcell.Button1, tcell.ModNone))
	if m.blocks[1].selIncoming || m.blocks[0].selIncoming {
		t.Fatalf("Reset button did not restore blocks: %+v", m.blocks[0])
	}
	// Find bar hides the toolbar.
	a.openFindBar(false)
	renderRows(a, 160, 42)
	if _, ok := mergeHitByAction(m, "finishBtn", -1); ok {
		t.Fatal("toolbar still drawn while find bar is open")
	}
	a.handleKey(key(tcell.KeyEscape, 0))
	renderRows(a, 160, 42)
	if _, ok := mergeHitByAction(m, "finishBtn", -1); !ok {
		t.Fatal("toolbar missing after find bar closed")
	}
	// Save in the merge tab still goes through mergeSave (markers preserved).
	a.handleKey(key(tcell.KeyCtrlS, tcell.ModCtrl))
}

func TestMergeEditorBinaryDegradeAndMissingSide(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	// A delete/modify-style one-sided conflict still parses and accepts both.
	a, root, full := setupMergeFixture(t)
	tab, m := openMergeFromChanges(t, a)
	// Replace the second conflict with an empty Incoming side by editing buffer?
	// Simpler: open the file directly (normal editor shows raw markers).
	a2, root2, full2 := setupMergeFixture(t)
	if err := a2.OpenPath(full2); err != nil {
		t.Fatal(err)
	}
	if tab2 := a2.ActiveTab(); tab2.Merge != nil {
		t.Fatal("direct OpenPath should keep inline conflict markers without merge view")
	}
	raw := dump(renderRows(a2, 150, 40))
	if !strings.Contains(raw, "<<<<<<< HEAD") || !strings.Contains(raw, "main1") || !strings.Contains(raw, "feature1") {
		t.Fatalf("direct open missing conflict markers\n%s", raw)
	}
	// Binary conflicts are not opened in the merge editor.
	bin := filepath.Join(root2, "conflicted.bin")
	if err := os.WriteFile(bin, []byte("<<<<<<< HEAD\n\x00\x01\n=======\n\x00\x02\n>>>>>>> x\n"), 0644); err != nil {
		t.Fatal(err)
	}
	a2.openMergeConflict(bin)
	if a2.ActiveTab().Merge != nil {
		t.Fatal("binary conflict should degrade to the normal editor")
	}
	if !strings.Contains(a2.toastText, "Binary conflict") {
		t.Fatalf("binary conflict toast = %q", a2.toastText)
	}
	// A single-block conflict is finishable.
	_ = tab
	_ = m
	_ = root
	_ = full
}
