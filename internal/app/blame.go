package app

import (
	"os"
	"path/filepath"

	"github.com/one-editor-new/one-editor-new/internal/git"
)

const maxBlameBytes = 2 << 20

// blameFor returns the cached inline blame text for the active line and kicks
// off an asynchronous `git blame` lookup when the cursor moves. Large files
// are skipped to keep the status bar responsive.
func (a *App) blameFor(t *Tab) string {
	if t == nil || t.Term != nil || t.Buf == nil || t.Buf.Doc.Path == "" {
		return ""
	}
	idx, rel, ok := a.rootForPath(t.Buf.Doc.Path)
	if !ok || rel == "" || rel == "." {
		return ""
	}
	roots := a.workspaceRoots()
	if idx < 0 || idx >= len(roots) {
		return ""
	}
	root := roots[idx]
	st := a.rootGit(root)
	if st == nil || !st.isGit {
		return ""
	}
	if fi, err := os.Stat(t.Buf.Doc.Path); err != nil || fi.Size() > maxBlameBytes {
		return ""
	}
	line := t.Buf.Cursor.Line + 1
	if line < 1 || line > t.Buf.LineCount() {
		return ""
	}
	relSlash := filepath.ToSlash(rel)
	key := root + "\x00" + relSlash + "\x00" + itoa(line)
	if a.blameKey == key {
		return a.blameText
	}
	// Resolve the provider on the UI goroutine (st.provider is set by
	// loadRootGitState); the worker only calls the stateless provider.
	prov := a.rootSCM(root)
	if prov == nil {
		return ""
	}
	a.blameKey = key
	a.blameText = ""
	a.blameLoadingKey = key
	a.blameSeq++
	seq := a.blameSeq
	go func() {
		b, ok := prov.Blame(root, relSlash, line)
		a.Post(func() {
			if seq != a.blameSeq || a.blameKey != key {
				return
			}
			a.blameLoadingKey = ""
			if !ok {
				return
			}
			text := b.Author
			if age := git.RelativeTime(b.Time, a.now()); age != "" {
				text += ", " + age
			}
			if b.Summary != "" {
				text += " · " + b.Summary
			}
			a.blameText = text
		})
	}()
	return ""
}
