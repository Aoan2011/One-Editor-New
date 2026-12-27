package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/one-editor-new/one-editor-new/internal/github"
	"github.com/one-editor-new/one-editor-new/internal/git"
)

func newGitHubApp(t *testing.T) (*App, string) {
	t.Helper()
	a, root := newTestApp(t)
	gitRun(t, root, "init", "-q", "-b", "main")
	gitRun(t, root, "add", "-A")
	gitRun(t, root, "-c", "user.name=Alice", "-c", "user.email=alice@example.com",
		"-c", "commit.gpgsign=false", "commit", "-q", "-m", "initial commit")
	gitRun(t, root, "remote", "add", "origin", "https://github.com/o/r.git")
	a.refreshGit()
	if err := a.OpenPath(filepath.Join(root, "notes", "scratch.txt")); err != nil {
		t.Fatal(err)
	}
	return a, root
}

func TestCopyOpenPermalinkAndErrors(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, root := newGitHubApp(t)
	head := gitOutput(t, root, "rev-parse", "HEAD")

	a.githubCopyPermalink()
	got, _ := a.clipRead()
	want := "https://github.com/o/r/blob/" + head + "/notes/scratch.txt#L1"
	if got != want {
		t.Fatalf("clipboard = %q, want %q", got, want)
	}
	if !strings.Contains(a.toastText, "Copied permalink: "+want) {
		t.Fatalf("copy toast = %q", a.toastText)
	}

	var opened string
	a.openURLFunc = func(u string) error { opened = u; return nil }
	a.githubOpenPermalink()
	if opened != want {
		t.Fatalf("opened = %q, want %q", opened, want)
	}

	// Selection spanning two lines produces a #Lx-Ly range.
	a.ActiveTab().Buf.SelectRange(0, 0, 1, 2)
	a.githubCopyPermalink()
	got, _ = a.clipRead()
	if !strings.HasSuffix(got, "#L1-L2") {
		t.Fatalf("selection clipboard = %q", got)
	}

	// An uncommitted file cannot have a permalink.
	writeFile(t, filepath.Join(root, "notes", "fresh.txt"), "new\n")
	if err := a.OpenPath(filepath.Join(root, "notes", "fresh.txt")); err != nil {
		t.Fatal(err)
	}
	a.githubCopyPermalink()
	if !strings.Contains(a.toastText, "is not committed yet") {
		t.Fatalf("uncommitted toast = %q", a.toastText)
	}

	// No origin remote.
	if err := a.OpenPath(filepath.Join(root, "notes", "scratch.txt")); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "remote", "remove", "origin")
	a.githubCopyPermalink()
	if !strings.Contains(a.toastText, "no origin remote configured") {
		t.Fatalf("no remote toast = %q", a.toastText)
	}
}

func githubPRFixture(t *testing.T, hits *int) *httptest.Server {
	t.Helper()
	prJSON := map[string]any{
		"number":        7,
		"title":         "Add feature",
		"state":         "open",
		"draft":         false,
		"merged":        false,
		"body":          "body",
		"html_url":      "https://github.com/o/r/pull/7",
		"user":          map[string]any{"login": "octo"},
		"head":          map[string]any{"ref": "feature", "sha": "headsha"},
		"base":          map[string]any{"ref": "main", "sha": "basesha"},
		"additions":     3,
		"deletions":     1,
		"changed_files": 1,
		"created_at":    "2026-12-01T10:00:00Z",
		"updated_at":    "2026-12-02T10:00:00Z",
	}
	filesJSON := []map[string]any{
		{"filename": "notes/scratch.txt", "status": "modified", "additions": 2, "deletions": 1, "changes": 3, "patch": "@@ -1,2 +1,3 @@"},
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		switch r.URL.Path {
		case "/repos/o/r/pulls/7":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(prJSON)
		case "/repos/o/r/pulls/7/files":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(filesJSON)
		case "/repos/o/r/contents/notes/scratch.txt":
			w.Header().Set("Content-Type", "text/plain")
			if r.URL.Query().Get("ref") == "basesha" {
				_, _ = w.Write([]byte("alpha\nbeta\n"))
			} else {
				_, _ = w.Write([]byte("alpha\nBETA\nbeta\n"))
			}
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestOpenPRURLReviewPanelAndDiff(t *testing.T) {
	if !git.Available() {
		t.Skip("git not available")
	}
	a, _ := newGitHubApp(t)
	hits := 0
	srv := githubPRFixture(t, &hits)
	defer srv.Close()
	a.ghClient = &github.Client{BaseURL: srv.URL, HTTP: srv.Client(), Token: "test-token"}

	// Invalid URL is rejected.
	if a.OpenPRURL("https://example.com/nope") {
		t.Fatal("invalid PR URL accepted")
	}
	if !strings.Contains(a.toastText, "Invalid GitHub pull request URL") {
		t.Fatalf("invalid URL toast = %q", a.toastText)
	}

	if !a.OpenPRURL("https://github.com/o/r/pull/7/files") {
		t.Fatal("valid PR URL rejected")
	}
	if !strings.Contains(a.toastText, "Loading PR #7") {
		t.Fatalf("loading toast = %q", a.toastText)
	}
	waitPosted(t, a, func() bool {
		return len(a.prReviews) == 1 && !a.prReviews[0].loading && a.prReviews[0].pr.Title == "Add feature"
	})
	if !strings.Contains(a.toastText, "Loaded PR #7: Add feature (1 files)") {
		t.Fatalf("loaded toast = %q", a.toastText)
	}

	// A second open of the same PR reuses the existing review entry.
	if !a.OpenPRURL("https://github.com/o/r/pull/7") {
		t.Fatal("re-open rejected")
	}
	waitPosted(t, a, func() bool {
		return len(a.prReviews) == 1 && !a.prReviews[0].loading
	})
	if len(a.prReviews) != 1 {
		t.Fatalf("prReviews = %d, want 1", len(a.prReviews))
	}

	// The Changes panel lists PR header, meta and files.
	a.showSidebarView(sidebarChanges)
	a.sidebarWidth = 52
	a.focus = focusExplorer
	rows := a.changeModel()
	hdr, meta, file := -1, -1, -1
	for i, r := range rows {
		switch r.kind {
		case changePRHeader:
			hdr = i
		case changePRMeta:
			meta = i
		case changePRFile:
			file = i
		}
	}
	if hdr < 0 || meta < 0 || file < 0 {
		t.Fatalf("PR rows missing: header=%d meta=%d file=%d rows=%+v", hdr, meta, file, rows)
	}
	out := dump(renderRows(a, 160, 40))
	for _, want := range []string{"PR #7 · Add feature", "open · octo · feature → main · +3 −1 · 1 files", "notes/scratch.txt"} {
		if !strings.Contains(out, want) {
			t.Fatalf("changes panel missing %q\n%s", want, out)
		}
	}

	// Activating the PR file header opens the aggregated PR diff tab.
	a.activateChangeRow(rows[file])
	found := false
	for _, g := range a.groups {
		for _, tab := range g.Tabs {
			if tab.Diff != nil && tab.Diff.kind == diffPR && tab.Diff.prNumber == 7 {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("PR diff tab not opened")
	}
	waitPosted(t, a, func() bool {
		return len(a.prReviews) == 1 && a.prReviews[0].diffDone
	})
	tab := a.ActiveTab()
	if tab == nil || tab.Diff == nil || tab.Diff.kind != diffPR {
		t.Fatalf("active tab is not PR diff: %+v", tab)
	}
	s := a.ensureDiff(tab)
	if len(s.files) != 1 || s.files[0].path != "notes/scratch.txt" || s.files[0].status != 'M' {
		t.Fatalf("PR diff files = %+v", s.files)
	}
	if s.meta == "" || !strings.Contains(s.meta, "PR #7") || !strings.Contains(s.meta, "Add feature") {
		t.Fatalf("PR diff meta = %q", s.meta)
	}
	if !strings.Contains(diffTabTitle(tab), "PR #7") {
		t.Fatalf("PR diff tab title = %q", diffTabTitle(tab))
	}
	body := ""
	for _, d := range s.display {
		if d.kind == ' ' || d.kind == '+' || d.kind == '-' {
			body += d.text + "\n"
		}
	}
	out = dump(renderRows(a, 160, 36))
	if !strings.Contains(out, "BETA") || !strings.Contains(out, "PR #7") {
		t.Fatalf("rendered PR diff missing content\n%s", out)
	}

	// Closing the review removes the tab and the panel rows.
	a.githubClosePR()
	if len(a.prReviews) != 0 {
		t.Fatalf("prReviews after close = %d", len(a.prReviews))
	}
	if !strings.Contains(a.toastText, "Closed PR #7 review") {
		t.Fatalf("close toast = %q", a.toastText)
	}
	hasPRTab := false
	for _, g := range a.groups {
		for _, tab := range g.Tabs {
			if tab.Diff != nil && tab.Diff.kind == diffPR {
				hasPRTab = true
			}
		}
	}
	if hasPRTab {
		t.Fatal("PR diff tab still open after close")
	}
	for _, r := range a.changeModel() {
		if r.kind == changePRHeader || r.kind == changePRMeta || r.kind == changePRFile {
			t.Fatalf("PR row still in model after close: %+v", r)
		}
	}

	// Without a loaded PR the open-diff command explains what to do.
	a.githubOpenPRDiff()
	if !strings.Contains(a.toastText, "No pull request loaded") {
		t.Fatalf("no-PR toast = %q", a.toastText)
	}
}