package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParsePRURL(t *testing.T) {
	cases := []struct {
		in          string
		owner, repo string
		num         int
		ok          bool
	}{
		{"https://github.com/Aoan2011/One-Editor-New/pull/42", "Aoan2011", "One-Editor-New", 42, true},
		{"https://github.com/owner/repo/pull/7/files", "owner", "repo", 7, true},
		{"https://github.com/owner/repo/pull/9?w=1", "owner", "repo", 9, true},
		{"https://www.github.com/owner/repo/pull/12#discussion_r1", "owner", "repo", 12, true},
		{"github.com/owner/repo/pull/3", "owner", "repo", 3, true},
		{"https://gitlab.com/owner/repo/pull/1", "", "", 0, false},
		{"https://github.com/owner/repo/issues/1", "", "", 0, false},
		{"https://github.com/owner/repo/pull/", "", "", 0, false},
		{"main.go", "", "", 0, false},
	}
	for _, c := range cases {
		owner, repo, num, ok := ParsePRURL(c.in)
		if ok != c.ok || owner != c.owner || repo != c.repo || num != c.num {
			t.Errorf("ParsePRURL(%q) = %q,%q,%d,%v want %q,%q,%d,%v", c.in, owner, repo, num, ok, c.owner, c.repo, c.num, c.ok)
		}
	}
	if !IsPRURL("https://github.com/o/r/pull/1") || IsPRURL("https://github.com/o/r") {
		t.Error("IsPRURL mismatch")
	}
}

func TestParseRemoteAndPermalink(t *testing.T) {
	cases := []struct {
		remote      string
		host, owner string
		repo        string
		ok          bool
	}{
		{"https://github.com/Aoan2011/One-Editor-New.git", "github.com", "Aoan2011", "One-Editor-New", true},
		{"https://github.com/owner/repo", "github.com", "owner", "repo", true},
		{"https://github.com/owner/repo/", "github.com", "owner", "repo", true},
		{"git@github.com:owner/repo.git", "github.com", "owner", "repo", true},
		{"ssh://git@github.com/owner/repo.git", "github.com", "owner", "repo", true},
		{"git://github.com/owner/repo.git", "github.com", "owner", "repo", true},
		{"https://user@github.com/owner/repo.git", "github.com", "owner", "repo", true},
		{"", "", "", "", false},
		{"/local/path/repo", "", "", "", false},
		{"https://github.com/onlyowner", "", "", "", false},
	}
	for _, c := range cases {
		info, ok := ParseRemote(c.remote)
		if ok != c.ok || info.Host != c.host || info.Owner != c.owner || info.Repo != c.repo {
			t.Errorf("ParseRemote(%q) = %+v,%v want %s/%s/%s,%v", c.remote, info, ok, c.host, c.owner, c.repo, c.ok)
		}
	}

	got, err := BuildPermalink("git@github.com:Aoan2011/One-Editor-New.git", "abc123", "src/my file.go", 10, 12)
	if err != nil {
		t.Fatal(err)
	}
	want := "https://github.com/Aoan2011/One-Editor-New/blob/abc123/src/my%20file.go#L10-L12"
	if got != want {
		t.Errorf("permalink = %q want %q", got, want)
	}
	single, err := BuildPermalink("https://github.com/o/r.git", "abc", "README.md", 5, 5)
	if err != nil || single != "https://github.com/o/r/blob/abc/README.md#L5" {
		t.Errorf("single line permalink = %q, %v", single, err)
	}
	nolines, err := BuildPermalink("https://github.com/o/r.git", "abc", "README.md", 0, 0)
	if err != nil || nolines != "https://github.com/o/r/blob/abc/README.md" {
		t.Errorf("no-line permalink = %q, %v", nolines, err)
	}
	if _, err := BuildPermalink("https://gitlab.com/o/r.git", "abc", "a.go", 1, 1); err == nil {
		t.Error("gitlab remote should fail (only web path differs by host but owner/repo parses); check expectation")
	}
	if _, err := BuildPermalink("https://github.com/o/r.git", "", "a.go", 1, 1); err == nil {
		t.Error("missing sha should error")
	}
	if _, err := BuildPermalink("https://github.com/o/r.git", "abc", "", 1, 1); err == nil {
		t.Error("missing path should error")
	}
	if _, err := BuildPermalink("/not/a/url", "abc", "a.go", 1, 1); err == nil {
		t.Error("bad remote should error")
	}
}

func newFixtureClient(t *testing.T, h http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return &Client{BaseURL: ts.URL, Token: "test-token", HTTP: ts.Client()}, ts
}

func TestGetPRAndListFiles(t *testing.T) {
	var gotAuth, gotAccept string
	c, _ := newFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAccept = r.Header.Get("Accept")
		switch {
		case r.URL.Path == "/repos/o/r/pulls/7":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"number": 7, "title": "Add feature", "state": "open", "draft": false, "merged": false,
				"body": "desc", "html_url": "https://github.com/o/r/pull/7",
				"user": map[string]any{"login": "alice"},
				"head": map[string]any{"ref": "feature", "sha": "headsha"},
				"base": map[string]any{"ref": "main", "sha": "basesha"},
				"additions": 12, "deletions": 3, "changed_files": 2,
				"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-02T00:00:00Z",
			})
		case r.URL.Path == "/repos/o/r/pulls/7/files" && r.URL.Query().Get("per_page") == "100":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"filename": "a.go", "status": "modified", "additions": 5, "deletions": 1, "changes": 6, "patch": "@@ -1 +1 @@"},
				{"filename": "new.txt", "status": "added", "additions": 7, "deletions": 0, "changes": 7},
			})
		default:
			http.NotFound(w, r)
		}
	})
	pr, err := c.GetPR(context.Background(), "o", "r", 7)
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer test-token" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if !strings.Contains(gotAccept, "application/vnd.github") {
		t.Errorf("Accept = %q", gotAccept)
	}
	if pr.Title != "Add feature" || pr.Author != "alice" || pr.HeadRef != "feature" || pr.HeadSHA != "headsha" ||
		pr.BaseRef != "main" || pr.BaseSHA != "basesha" || pr.Additions != 12 || pr.ChangedFiles != 2 ||
		pr.StatusLabel() != "open" || pr.CreatedAt.Year() != 2026 {
		t.Errorf("PR = %+v", pr)
	}
	pr.Draft = true
	if pr.StatusLabel() != "draft" {
		t.Errorf("draft label = %q", pr.StatusLabel())
	}
	pr.Merged = true
	if pr.StatusLabel() != "merged" {
		t.Errorf("merged label = %q", pr.StatusLabel())
	}

	files, err := c.ListPRFiles(context.Background(), "o", "r", 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Filename != "a.go" || files[0].ChangeCode() != 'M' || files[1].ChangeCode() != 'A' {
		t.Errorf("files = %+v", files)
	}
	if (&PRFile{Status: "removed"}).ChangeCode() != 'D' || (&PRFile{Status: "renamed"}).ChangeCode() != 'R' {
		t.Error("ChangeCode mapping wrong")
	}
}

func TestFileContentAndErrors(t *testing.T) {
	c, _ := newFixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case "/repos/o/r/contents/dir/my%20file.go":
			if r.URL.Query().Get("ref") != "abc123" {
				t.Errorf("ref = %q", r.URL.Query().Get("ref"))
			}
			if !strings.Contains(r.Header.Get("Accept"), "vnd.github.raw") {
				t.Errorf("accept = %q", r.Header.Get("Accept"))
			}
			_, _ = w.Write([]byte("package x\n"))
		case "/repos/o/r/contents/missing.txt":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
		case "/repos/o/r/contents/boom.txt":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Bad credentials"}`))
		case "/repos/o/r/contents/limited.txt":
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", fmt.Sprintf("%d", time.Date(2026, 3, 4, 15, 4, 0, 0, time.Local).Unix()))
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
		case "/repos/o/r/contents/forbidden.txt":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"Resource not accessible"}`))
		default:
			http.NotFound(w, r)
		}
	})
	data, found, err := c.FileContent(context.Background(), "o", "r", "abc123", "dir/my file.go")
	if err != nil || !found || string(data) != "package x\n" {
		t.Fatalf("FileContent = %q,%v,%v", data, found, err)
	}
	if _, found, err := c.FileContent(context.Background(), "o", "r", "abc", "missing.txt"); err != nil || found {
		t.Fatalf("missing file = %v,%v", found, err)
	}
	if _, _, err := c.FileContent(context.Background(), "o", "r", "abc", "boom.txt"); err == nil || !strings.Contains(err.Error(), "authentication failed") || !strings.Contains(err.Error(), "GITHUB_TOKEN") {
		t.Fatalf("401 err = %v", err)
	}
	if _, _, err := c.FileContent(context.Background(), "o", "r", "abc", "limited.txt"); err == nil || !strings.Contains(err.Error(), "rate limit exceeded") || !strings.Contains(err.Error(), "resets at 15:04") {
		t.Fatalf("rate limit err = %v", err)
	}
	if _, _, err := c.FileContent(context.Background(), "o", "r", "abc", "forbidden.txt"); err == nil || !strings.Contains(err.Error(), "forbidden (403)") {
		t.Fatalf("403 err = %v", err)
	}
	if _, err := c.GetPR(context.Background(), "o", "r", 99); err == nil || !strings.Contains(err.Error(), "not found (404)") {
		t.Fatalf("404 err = %v", err)
	}
}

func TestResolveTokenEnv(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "env-token-1")
	t.Setenv("GH_TOKEN", "env-token-2")
	ResetTokenCache()
	if got := ResolveToken(); got != "env-token-1" {
		t.Errorf("ResolveToken = %q, want GITHUB_TOKEN", got)
	}
	ResetTokenCache()
	t.Setenv("GITHUB_TOKEN", "")
	if got := ResolveToken(); got != "env-token-2" {
		t.Errorf("ResolveToken = %q, want GH_TOKEN", got)
	}
	ResetTokenCache()
}