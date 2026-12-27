package app

import (
	"context"
	"fmt"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/github"
)

// prReview is one loaded (or loading) GitHub pull request review shown in the
// Changes panel and its aggregated PR diff tab.
type prReview struct {
	id      int
	owner   string
	repo    string
	number  int
	rootIdx int
	dir     string

	loading bool
	errText string
	pr      github.PR
	files   []github.PRFile

	// diffDone reports whether the asynchronous PR diff content fill finished;
	// diffErr holds the first GitHub API error encountered while fetching raw
	// file contents.
	diffDone bool
	diffErr  string
	loadGen  int
}

func (r *prReview) statusLabel() string {
	if r.loading {
		return "loading"
	}
	if r.errText != "" {
		return "failed"
	}
	p := r.pr
	if p.State == "" {
		return "loaded"
	}
	return p.StatusLabel()
}

// prWebURL returns the browser URL of the pull request.
func prWebURL(r *prReview) string {
	if r != nil && r.pr.HTMLURL != "" {
		return r.pr.HTMLURL
	}
	if r == nil {
		return ""
	}
	return fmt.Sprintf("https://github.com/%s/%s/pull/%d", r.owner, r.repo, r.number)
}

// OpenPRURL loads a GitHub pull request from a PR URL into the Changes panel.
// It returns false (with a toast) for an invalid URL.
func (a *App) OpenPRURL(raw string) bool {
	owner, repo, number, ok := github.ParsePRURL(raw)
	if !ok {
		a.toast("Invalid GitHub pull request URL", toastWarn)
		return false
	}
	rootIdx := 0
	if t := a.ActiveTab(); t != nil && t.Buf != nil && t.Buf.Doc.Path != "" {
		if idx, _, found := a.rootForPath(t.Buf.Doc.Path); found && idx >= 0 && idx < len(a.workspaceRoots()) {
			rootIdx = idx
		}
	}
	dir := ""
	if roots := a.workspaceRoots(); rootIdx < len(roots) {
		dir = roots[rootIdx]
	}
	var rev *prReview
	for _, r := range a.prReviews {
		if r.owner == owner && r.repo == repo && r.number == number && r.rootIdx == rootIdx {
			rev = r
			break
		}
	}
	if rev == nil {
		a.nextPRID++
		rev = &prReview{id: a.nextPRID, owner: owner, repo: repo, number: number, rootIdx: rootIdx, dir: dir}
		a.prReviews = append(a.prReviews, rev)
	}
	rev.loading = true
	rev.errText = ""
	client := a.githubClient()
	a.toast(fmt.Sprintf("Loading PR #%d…", number), toastInfo)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		pr, err := client.GetPR(ctx, owner, repo, number)
		var files []github.PRFile
		if err == nil {
			files, err = client.ListPRFiles(ctx, owner, repo, number)
		}
		a.Post(func() {
			rev.loading = false
			if err != nil {
				rev.errText = err.Error()
				a.toast(fmt.Sprintf("Pull request #%d: %s", number, err.Error()), toastError)
				return
			}
			rev.pr = pr
			rev.files = files
			a.toast(fmt.Sprintf("Loaded PR #%d: %s (%d files)", number, pr.Title, len(files)), toastInfo)
			a.updatePRDiffMeta(rev)
		})
	}()
	return true
}

// prDiffMeta formats the PR header line shown at the top of a PR diff tab.
func prDiffMeta(r *prReview) string {
	if r.loading {
		return fmt.Sprintf("PR #%d · loading pull request…", r.number)
	}
	if r.errText != "" {
		return fmt.Sprintf("PR #%d · %s", r.number, r.errText)
	}
	p := r.pr
	line := fmt.Sprintf("PR #%d  %s  [%s]", r.number, p.Title, p.StatusLabel())
	if p.Author != "" {
		line += "  by " + p.Author
	}
	if p.HeadRef != "" || p.BaseRef != "" {
		line += fmt.Sprintf("  ·  %s → %s", p.HeadRef, p.BaseRef)
	}
	line += fmt.Sprintf("  ·  +%d −%d", p.Additions, p.Deletions)
	line += fmt.Sprintf("  ·  %d files", len(r.files))
	return line
}

// updatePRDiffMeta refreshes the meta line of an open PR diff tab after the
// PR metadata finished loading.
func (a *App) updatePRDiffMeta(rev *prReview) {
	for _, g := range a.groups {
		for _, tab := range g.Tabs {
			if tab != nil && tab.Diff != nil && tab.Diff.kind == diffPR && tab.Diff.prID == rev.id {
				tab.Diff.meta = prDiffMeta(rev)
				if !rev.loading && rev.errText == "" {
					tab.Diff.files = prPlaceholderFiles(rev)
					a.loadPRDiffContents(rev, tab)
				}
				tab.Diff.valid = false
			}
		}
	}
}

func prPlaceholderFiles(rev *prReview) []*diffFile {
	files := make([]*diffFile, 0, len(rev.files))
	for _, pf := range rev.files {
		oldPath := pf.PreviousFilename
		files = append(files, &diffFile{
			path:     pf.Filename,
			oldPath:  oldPath,
			status:   pf.ChangeCode(),
			expanded: map[int]bool{},
		})
	}
	return files
}

// openPRDiff opens (or reuses) the aggregated diff tab of a pull request. When
// focusPath is non-empty the cursor jumps to that file's header.
func (a *App) openPRDiff(rev *prReview, focusPath string) {
	if rev == nil {
		return
	}
	var target *Tab
	for _, g := range a.groups {
		for _, tab := range g.Tabs {
			if tab != nil && tab.Diff != nil && tab.Diff.kind == diffPR && tab.Diff.prID == rev.id {
				target = tab
				break
			}
		}
		if target != nil {
			break
		}
	}
	if target == nil {
		st := &diffState{
			kind:       diffPR,
			root:       rev.rootIdx,
			editable:   false,
			controlSel: -1,
			prID:       rev.id,
			prNumber:   rev.number,
			meta:       prDiffMeta(rev),
			files:      prPlaceholderFiles(rev),
		}
		target = a.newDiffScratchTab(st)
		a.addTab(target)
	}
	target.Diff.valid = false
	a.focusTabObject(target)
	s := a.ensureDiff(target)
	if focusPath != "" {
		for i, d := range s.display {
			if d.kind == 'F' && d.fileIdx < len(s.files) && s.files[d.fileIdx].path == focusPath {
				s.cursor = i
				break
			}
		}
	}
	if rev.loading {
		a.toast("Pull request is still loading…", toastInfo)
		return
	}
	if rev.errText != "" {
		a.toast("Pull request failed to load: "+rev.errText, toastError)
		return
	}
	a.loadPRDiffContents(rev, target)
}

// loadPRDiffContents fetches both sides of every PR file from the GitHub API
// off the UI goroutine and fills the PR diff tab.
func (a *App) loadPRDiffContents(rev *prReview, tab *Tab) {
	if tab == nil || tab.Diff == nil || tab.Diff.kind != diffPR || tab.Diff.prID != rev.id {
		return
	}
	if rev.loading || rev.errText != "" {
		return
	}
	client := a.githubClient()
	pr := rev.pr
	files := append([]github.PRFile(nil), rev.files...)
	rev.loadGen++
	gen := rev.loadGen
	rev.diffDone = false
	rev.diffErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		type fetched struct {
			data  []byte
			found bool
			err   error
		}
		base := make([]fetched, len(files))
		head := make([]fetched, len(files))
		var firstErr error
		for i, pf := range files {
			basePath := pf.Filename
			if pf.PreviousFilename != "" {
				basePath = pf.PreviousFilename
			}
			if pf.Status != "added" && pr.BaseSHA != "" {
				d, f, err := client.FileContent(ctx, pr.Owner, pr.Repo, pr.BaseSHA, basePath)
				base[i] = fetched{d, f, err}
				if err != nil && firstErr == nil {
					firstErr = err
				}
			}
			if pf.Status != "removed" && pr.HeadSHA != "" {
				d, f, err := client.FileContent(ctx, pr.Owner, pr.Repo, pr.HeadSHA, pf.Filename)
				head[i] = fetched{d, f, err}
				if err != nil && firstErr == nil {
					firstErr = err
				}
			}
		}
		a.Post(func() {
			if rev.loadGen != gen {
				return
			}
			if tab.Diff == nil || tab.Diff.kind != diffPR || tab.Diff.prID != rev.id {
				return
			}
			out := make([]*diffFile, 0, len(files))
			for i, pf := range files {
				f := &diffFile{
					path:     pf.Filename,
					oldPath:  pf.PreviousFilename,
					status:   pf.ChangeCode(),
					expanded: map[int]bool{},
				}
				if containsNUL(base[i].data) || containsNUL(head[i].data) {
					f.binary = true
				} else {
					f.base = splitDiffData(base[i].data)
					f.cur = splitDiffData(head[i].data)
				}
				rebuildDiffFile(f)
				out = append(out, f)
			}
			tab.Diff.files = out
			tab.Diff.meta = prDiffMeta(rev)
			tab.Diff.valid = false
			rev.diffDone = true
			if firstErr != nil {
				rev.diffErr = firstErr.Error()
				a.toast("PR diff: "+firstErr.Error(), toastError)
			}
		})
	}()
}

// prReviewForRow returns the PR review referenced by a sidebar row.
func (a *App) prReviewForRow(r changeRow) *prReview {
	if r.prIndex >= 0 && r.prIndex < len(a.prReviews) {
		return a.prReviews[r.prIndex]
	}
	return nil
}

// selectedPRReview returns the PR review of the selected Changes row, or the
// most recently loaded review.
func (a *App) selectedPRReview() *prReview {
	if len(a.prReviews) == 0 {
		return nil
	}
	rows := a.changeModel()
	if a.sideSel >= 0 && a.sideSel < len(rows) {
		r := rows[a.sideSel]
		if r.kind == changePRHeader || r.kind == changePRMeta || r.kind == changePRFile {
			if rev := a.prReviewForRow(r); rev != nil {
				return rev
			}
		}
	}
	return a.prReviews[len(a.prReviews)-1]
}

// closePRReview closes the open PR diff tabs of rev and removes it from the
// Changes panel.
func (a *App) closePRReview(rev *prReview) {
	if rev == nil {
		return
	}
	for _, g := range a.groups {
		var toClose []*Tab
		for _, tab := range g.Tabs {
			if tab != nil && tab.Diff != nil && tab.Diff.kind == diffPR && tab.Diff.prID == rev.id {
				toClose = append(toClose, tab)
			}
		}
		for _, tab := range toClose {
			a.removeTabObject(tab, false, true)
		}
	}
	for i, r := range a.prReviews {
		if r == rev {
			a.prReviews = append(a.prReviews[:i], a.prReviews[i+1:]...)
			break
		}
	}
	rows := a.changeModel()
	if len(rows) == 0 {
		a.sideSel = 0
	} else {
		a.sideSel = clampInt(a.sideSel, 0, len(rows)-1)
	}
	a.toast(fmt.Sprintf("Closed PR #%d review", rev.number), toastInfo)
}

// githubOpenPRDiff opens the PR diff of the selected (or latest) review.
func (a *App) githubOpenPRDiff() {
	rev := a.selectedPRReview()
	if rev == nil {
		a.toast("No pull request loaded — use GitHub: Open Pull Request…", toastInfo)
		return
	}
	a.openPRDiff(rev, "")
}

// githubClosePR closes the selected (or latest) pull request review.
func (a *App) githubClosePR() {
	rev := a.selectedPRReview()
	if rev == nil {
		a.toast("No pull request review to close", toastInfo)
		return
	}
	a.closePRReview(rev)
}