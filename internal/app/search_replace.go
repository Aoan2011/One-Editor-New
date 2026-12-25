package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/search"
)

// replaceJob tracks a running asynchronous replace across workspace folders.
type replaceJob struct {
	cancel    context.CancelFunc
	query     string
	canceling bool
}

// startReplaceInFiles runs replace across every workspace folder off the UI
// goroutine. Progress is shown in the Search view summary; Esc (or
// cancelReplace) cancels between files, keeping the files already rewritten.
func (a *App) startReplaceInFiles(query, replacement string) {
	if strings.TrimSpace(query) == "" {
		a.toast("Type a search term first", toastInfo)
		return
	}
	if a.replaceJob != nil {
		a.toast("A replace is already running — Esc cancels it", toastWarn)
		return
	}
	roots := a.workspaceRoots()
	if len(roots) == 0 {
		a.toast("No workspace folder to replace in", toastWarn)
		return
	}
	opts := a.searchViewOptions()
	opts.Max = 0
	ctx, cancel := context.WithCancel(context.Background())
	job := &replaceJob{cancel: cancel, query: query}
	a.replaceJob = job
	a.replaceProgress = "Replacing…"
	fn := a.replaceFn
	if fn == nil {
		fn = search.ReplaceWithOptionsContext
	}
	rootsCopy := append([]string(nil), roots...)
	go func() {
		changed := map[string]bool{}
		totalMatches, totalFiles, totalSkipped := 0, 0, 0
		canceled := false
		var firstErr error
		for i, root := range rootsCopy {
			if root == "" {
				continue
			}
			idx := i
			a.Post(func() {
				if a.replaceJob == job {
					a.replaceProgress = "Replacing in " + a.rootName(idx) + " (" + itoa(idx+1) + "/" + itoa(len(rootsCopy)) + ")…"
				}
			})
			res, err := fn(ctx, root, query, replacement, a.searchOptionsForRoot(opts, idx))
			totalMatches += res.Matches
			totalFiles += len(res.Files)
			totalSkipped += res.Skipped
			for _, f := range res.Files {
				changed[filepath.Clean(filepath.Join(root, filepath.FromSlash(f.Path)))] = true
			}
			if err != nil {
				if errors.Is(err, context.Canceled) {
					canceled = true
				} else {
					firstErr = err
				}
				break
			}
		}
		a.Post(func() {
			a.finishReplace(job, changed, totalMatches, totalFiles, totalSkipped, canceled, firstErr)
		})
	}()
}

// cancelReplace asks the running replace job to stop after the current file.
func (a *App) cancelReplace() {
	if a.replaceJob == nil || a.replaceJob.canceling {
		return
	}
	a.replaceJob.canceling = true
	a.replaceJob.cancel()
	a.replaceProgress = "Cancelling replace…"
}

// finishReplace applies the outcome of an asynchronous replace on the UI
// goroutine: reloads clean tabs, refreshes tree/git/search results and reports
// the summary.
func (a *App) finishReplace(job *replaceJob, changed map[string]bool, matches, files, skipped int, canceled bool, err error) {
	if a.replaceJob != job {
		return
	}
	a.replaceJob = nil
	a.replaceProgress = ""
	if err != nil {
		a.logSearchOutput("error", "replace: "+err.Error())
		a.toast("Replace failed: "+err.Error(), toastError)
		return
	}
	dirtySkipped := a.reloadTabsAfterReplace(changed)
	a.reloadTree()
	a.refreshGit()
	if a.sidebarView == sidebarSearch && strings.TrimSpace(a.searchView.Query) != "" {
		a.searchView.seq++
		a.runSidebarSearchNow()
	} else if a.searchView.Query != "" {
		a.scheduleSidebarSearch()
	}
	if matches == 0 {
		if canceled {
			a.logSearchOutput("info", "replace cancelled — no files changed")
			a.toast("Replace cancelled — no files changed", toastInfo)
		} else {
			a.logSearchOutput("info", "replace: no matches replaced")
			a.toast("No matches replaced", toastInfo)
		}
		return
	}
	msg := "Replaced " + itoa(matches) + " occurrence(s) in " + itoa(files) + " file(s)"
	if canceled {
		a.logSearchOutput("warn", "replace cancelled — "+msg)
		a.toast("Replace cancelled — "+msg, toastWarn)
		return
	}
	if dirtySkipped > 0 {
		msg += " — " + itoa(dirtySkipped) + " unsaved buffer(s) left untouched"
		a.logSearchOutput("warn", msg)
		a.toast(msg, toastWarn)
	} else if skipped > 0 {
		msg += " — " + itoa(skipped) + " file(s) skipped"
		a.logSearchOutput("info", msg)
		a.toast(msg, toastInfo)
	} else {
		a.logSearchOutput("info", msg)
		a.toast(msg, toastInfo)
	}
}

// reloadTabsAfterReplace reloads clean open tabs whose files changed on disk
// and marks dirty ones as changed on disk. It returns how many dirty buffers
// were left untouched.
func (a *App) reloadTabsAfterReplace(changed map[string]bool) int {
	dirtySkipped := 0
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			p := t.Buf.Doc.Path
			if p == "" || !changed[filepath.Clean(p)] {
				continue
			}
			if t.Buf.Doc.Dirty {
				t.diskChanged = true
				dirtySkipped++
				continue
			}
			a.reloadTabFromDisk(t)
		}
	}
	return dirtySkipped
}

// replaceCurrentSearchMatch replaces only the selected match row: Alt+Enter in
// the inline replace input or the Search: Replace Current Match command.
func (a *App) replaceCurrentSearchMatch() {
	st := &a.searchView
	if strings.TrimSpace(st.Query) == "" {
		a.toast("Type a search term first", toastInfo)
		return
	}
	rows := a.searchRows()
	if st.Sel < 0 || st.Sel >= len(rows) {
		a.toast("Select a match row to replace", toastInfo)
		return
	}
	row := rows[st.Sel]
	if row.IsRoot || row.IsFile {
		a.toast("Select a match row to replace (not a file header)", toastInfo)
		return
	}
	roots := a.workspaceRoots()
	if row.Root < 0 || row.Root >= len(roots) {
		return
	}
	root := roots[row.Root]
	opts := a.searchViewOptions()
	opts.Max = 0
	ok, err := search.ReplaceAt(root, row.Match.Path, st.Query, st.Replace, row.Match.Line, row.Match.Col, opts)
	if err != nil {
		a.logSearchOutput("error", "replace "+row.Match.Path+": "+err.Error())
		a.toast("Replace failed: "+err.Error(), toastError)
		return
	}
	if !ok {
		a.toast("No match at "+row.Match.Path+":"+itoa(row.Match.Line)+":"+itoa(row.Match.Col)+" (stale results?)", toastWarn)
		return
	}
	abs := filepath.Join(root, filepath.FromSlash(row.Match.Path))
	dirty := a.reloadTabsAfterReplace(map[string]bool{filepath.Clean(abs): true})
	a.reloadTree()
	a.refreshGit()
	if a.sidebarView == sidebarSearch {
		st.seq++
		a.runSidebarSearchNow()
	} else if st.Query != "" {
		a.scheduleSidebarSearch()
	}
	msg := "Replaced 1 occurrence in " + filepath.Base(abs)
	if dirty > 0 {
		a.toast(msg+" — unsaved buffer left untouched", toastWarn)
	} else {
		a.toast(msg, toastInfo)
	}
}
