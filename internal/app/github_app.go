package app

import (
	"path/filepath"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/github"
	"github.com/one-editor-new/one-editor-new/internal/scm"
)

// githubClient returns the GitHub API client, creating the default client
// lazily. Tests inject a fixture client through a.ghClient.
func (a *App) githubClient() *github.Client {
	if a.ghClient == nil {
		a.ghClient = github.NewClient()
	}
	return a.ghClient
}

// activeFileSCM resolves the provider, workspace root and repository-relative
// path for the active editor tab.
func (a *App) activeFileSCM() (root string, rootIdx int, relRepo string, prov scm.Provider, ok bool) {
	t := a.ActiveTab()
	if t == nil || t.Term != nil || t.Buf == nil || t.Buf.Doc.Path == "" {
		a.toast("No active file", toastInfo)
		return "", 0, "", nil, false
	}
	idx, rel, found := a.rootForPath(t.Buf.Doc.Path)
	if !found {
		a.toast("File is not in the workspace", toastInfo)
		return "", 0, "", nil, false
	}
	roots := a.workspaceRoots()
	if idx < 0 || idx >= len(roots) {
		return "", 0, "", nil, false
	}
	root = roots[idx]
	st := a.rootGit(root)
	if st == nil || !st.isGit {
		a.toast("File is not in a source control repository", toastInfo)
		return "", 0, "", nil, false
	}
	prov = a.rootSCM(root)
	if prov == nil {
		prov = scm.Git()
	}
	relRepo = filepath.ToSlash(rel)
	if rp := prov.RepoRoot(root); rp != "" {
		if abs, err := filepath.Abs(t.Buf.Doc.Path); err == nil {
			if rr, err := filepath.Rel(rp, abs); err == nil && rr != "" && !strings.HasPrefix(rr, "..") {
				relRepo = filepath.ToSlash(rr)
			}
		}
	}
	return root, idx, relRepo, prov, true
}

// activePermalink builds the GitHub permalink for the active file and line
// range (or current line) at the provider's baseline commit.
func (a *App) activePermalink() (string, bool) {
	t := a.ActiveTab()
	if t == nil || t.Buf == nil {
		a.toast("No active file", toastInfo)
		return "", false
	}
	root, _, relRepo, prov, ok := a.activeFileSCM()
	if !ok {
		return "", false
	}
	sha := prov.Head(root)
	if sha == "" {
		a.toast("Cannot copy permalink: no commits yet", toastWarn)
		return "", false
	}
	if _, exists := prov.ShowRef(root, sha, relRepo); !exists {
		a.toast("Cannot copy permalink: "+relRepo+" is not committed yet", toastWarn)
		return "", false
	}
	remote := strings.TrimSpace(prov.RemoteURL(root))
	if remote == "" {
		a.toast("Cannot copy permalink: no origin remote configured", toastWarn)
		return "", false
	}
	start, end := t.Buf.Cursor.Line+1, t.Buf.Cursor.Line+1
	if s, e, hasSel := t.Buf.SelectionRange(); hasSel {
		start, end = s.Line+1, e.Line+1
		if end > start && e.Col == 0 {
			end--
		}
	}
	url, err := github.BuildPermalink(remote, sha, relRepo, start, end)
	if err != nil {
		a.toast(err.Error(), toastWarn)
		return "", false
	}
	return url, true
}

// githubCopyPermalink copies the GitHub permalink of the active file and
// selection (or current line) to the clipboard.
func (a *App) githubCopyPermalink() {
	url, ok := a.activePermalink()
	if !ok {
		return
	}
	a.setClipboard(url)
	a.toast("Copied permalink: "+url, toastInfo)
}

// githubOpenPermalink opens the GitHub permalink in the default browser.
func (a *App) githubOpenPermalink() {
	url, ok := a.activePermalink()
	if !ok {
		return
	}
	open := a.openURLFunc
	if open == nil {
		open = defaultOpenURL
	}
	if err := open(url); err != nil {
		a.toast("Cannot open browser: "+err.Error(), toastError)
		return
	}
	a.toast("Opened GitHub permalink in browser", toastInfo)
}

// githubOpenPRPrompt asks for a pull request URL and loads it.
func (a *App) githubOpenPRPrompt() {
	a.openInput("GitHub pull request URL", "", func(in string) {
		a.OpenPRURL(strings.TrimSpace(in))
	})
}