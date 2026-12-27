// Package github implements the small subset of the GitHub REST API used by
// the editor: pull request review metadata, PR file patches, raw file
// contents at a commit, authentication resolution and permalink building.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultBaseURL is the public GitHub REST API endpoint.
const DefaultBaseURL = "https://api.github.com"

// PR is the pull request metadata shown in the review header.
type PR struct {
	Owner        string
	Repo         string
	Number       int
	Title        string
	State        string
	Draft        bool
	Merged       bool
	Author       string
	Body         string
	HTMLURL      string
	HeadRef      string
	HeadSHA      string
	BaseRef      string
	BaseSHA      string
	Additions    int
	Deletions    int
	ChangedFiles int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// StatusLabel returns a compact status such as "open", "draft", "merged" or
// "closed".
func (p PR) StatusLabel() string {
	switch {
	case p.Merged:
		return "merged"
	case p.State == "closed":
		return "closed"
	case p.Draft:
		return "draft"
	case p.State != "":
		return p.State
	}
	return "unknown"
}

// PRFile is one file entry of a pull request.
type PRFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
	Status           string `json:"status"`
	Additions        int    `json:"additions"`
	Deletions        int    `json:"deletions"`
	Changes          int    `json:"changes"`
	Patch            string `json:"patch"`
	SHA              string `json:"sha"`
	RawURL           string `json:"raw_url"`
}

// ChangeCode maps the GitHub file status to the Changes-panel badge letter.
func (f PRFile) ChangeCode() byte {
	switch f.Status {
	case "added":
		return 'A'
	case "removed":
		return 'D'
	case "renamed", "copied":
		return 'R'
	default:
		return 'M'
	}
}

// APIError is a structured GitHub API failure. RateLimited and Unauthorized
// carry friendly messages for the status toast.
type APIError struct {
	StatusCode   int
	Message      string
	RateLimited  bool
	Reset        time.Time
	Unauthorized bool
	Forbidden    bool
	NotFound     bool
}

func (e *APIError) Error() string {
	switch {
	case e.RateLimited:
		if !e.Reset.IsZero() {
			return "GitHub API rate limit exceeded — resets at " + e.Reset.Local().Format("15:04")
		}
		return "GitHub API rate limit exceeded — try again later"
	case e.Unauthorized:
		return "GitHub authentication failed (401) — set GITHUB_TOKEN or run gh auth login"
	case e.NotFound:
		msg := "GitHub API: not found (404)"
		if e.Message != "" {
			msg += " — " + e.Message
		}
		return msg
	case e.Forbidden:
		msg := "GitHub API access forbidden (403)"
		if e.Message != "" {
			msg += " — " + e.Message
		}
		return msg + " (check token scopes)"
	default:
		msg := fmt.Sprintf("GitHub API error (%d)", e.StatusCode)
		if e.Message != "" {
			msg += ": " + e.Message
		}
		return msg
	}
}

// Client talks to the GitHub REST API. Zero values are usable: BaseURL
// defaults to DefaultBaseURL and Token falls back to environment / gh CLI
// resolution.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	// Token overrides token resolution when non-empty.
	Token string
}

// NewClient returns a client for the public GitHub API.
func NewClient() *Client { return &Client{} }

func (c *Client) baseURL() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return DefaultBaseURL
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

var (
	tokenMu      sync.Mutex
	tokenCached  string
	tokenFetched bool
)

// ResetTokenCache clears the cached token resolution (tests).
func ResetTokenCache() {
	tokenMu.Lock()
	tokenCached, tokenFetched = "", false
	tokenMu.Unlock()
}

// ResolveToken resolves a GitHub token: GITHUB_TOKEN, then GH_TOKEN, then
// `gh auth token`. It returns "" when no token is available. Results are
// cached for the process lifetime.
func ResolveToken() string {
	tokenMu.Lock()
	defer tokenMu.Unlock()
	if tokenFetched {
		return tokenCached
	}
	tokenCached = resolveTokenUncached()
	tokenFetched = true
	return tokenCached
}

func resolveTokenUncached() string {
	for _, key := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "gh", "auth", "token").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (c *Client) authToken() string {
	if c.Token != "" {
		return c.Token
	}
	return ResolveToken()
}

var prURLRe = regexp.MustCompile(`^(?:https?://)?(?:www\.)?github\.com/([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)/pull/(\d+)(?:[/?#].*)?$`)

// ParsePRURL parses a GitHub pull request URL such as
// https://github.com/owner/repo/pull/42 (extra path segments like /files or
// fragments are ignored).
func ParsePRURL(raw string) (owner, repo string, number int, ok bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", 0, false
	}
	m := prURLRe.FindStringSubmatch(s)
	if m == nil {
		return "", "", 0, false
	}
	n, err := strconv.Atoi(m[3])
	if err != nil || n <= 0 {
		return "", "", 0, false
	}
	return m[1], m[2], n, true
}

// IsPRURL reports whether raw looks like a GitHub pull request URL.
func IsPRURL(raw string) bool {
	_, _, _, ok := ParsePRURL(raw)
	return ok
}

func escapePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

func (c *Client) do(ctx context.Context, method, path string, accept string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL()+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "one-editor")
	if tok := c.authToken(); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("GitHub request failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("GitHub response read failed: %w", err)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return body, nil
	}
	return nil, apiErrorFromResponse(resp, body)
}

func apiErrorFromResponse(resp *http.Response, body []byte) *APIError {
	ae := &APIError{StatusCode: resp.StatusCode}
	var payload struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &payload) == nil {
		ae.Message = payload.Message
	}
	if ae.Message == "" {
		ae.Message = strings.TrimSpace(string(body))
		if len(ae.Message) > 200 {
			ae.Message = ae.Message[:200]
		}
	}
	remaining := resp.Header.Get("X-RateLimit-Remaining")
	retryAfter := resp.Header.Get("Retry-After")
	rateHit := resp.StatusCode == http.StatusTooManyRequests ||
		(resp.StatusCode == http.StatusForbidden && (remaining == "0" || retryAfter != "" || strings.Contains(strings.ToLower(ae.Message), "rate limit")))
	if rateHit {
		ae.RateLimited = true
		if v := resp.Header.Get("X-RateLimit-Reset"); v != "" {
			if secs, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && secs > 0 {
				ae.Reset = time.Unix(secs, 0)
			}
		}
		if ae.Reset.IsZero() && retryAfter != "" {
			if secs, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && secs > 0 {
				ae.Reset = time.Now().Add(time.Duration(secs) * time.Second)
			}
		}
		return ae
	}
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		ae.Unauthorized = true
	case http.StatusForbidden:
		ae.Forbidden = true
	case http.StatusNotFound:
		ae.NotFound = true
	}
	return ae
}

type apiPR struct {
	Number     int    `json:"number"`
	Title      string `json:"title"`
	State      string `json:"state"`
	Draft      bool   `json:"draft"`
	Merged     bool   `json:"merged"`
	Body       string `json:"body"`
	HTMLURL    string `json:"html_url"`
	User       struct {
		Login string `json:"login"`
	} `json:"user"`
	Head struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref  string `json:"ref"`
		SHA  string `json:"sha"`
		Repo struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	} `json:"base"`
	Additions    int       `json:"additions"`
	Deletions    int       `json:"deletions"`
	ChangedFiles int       `json:"changed_files"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// GetPR fetches pull request metadata.
func (c *Client) GetPR(ctx context.Context, owner, repo string, number int) (PR, error) {
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d", url.PathEscape(owner), url.PathEscape(repo), number)
	body, err := c.do(ctx, http.MethodGet, path, "application/vnd.github+json")
	if err != nil {
		return PR{}, err
	}
	var ap apiPR
	if err := json.Unmarshal(body, &ap); err != nil {
		return PR{}, fmt.Errorf("GitHub PR response decode failed: %w", err)
	}
	p := PR{
		Owner:        owner,
		Repo:         repo,
		Number:       ap.Number,
		Title:        ap.Title,
		State:        ap.State,
		Draft:        ap.Draft,
		Merged:       ap.Merged,
		Author:       ap.User.Login,
		Body:         ap.Body,
		HTMLURL:      ap.HTMLURL,
		HeadRef:      ap.Head.Ref,
		HeadSHA:      ap.Head.SHA,
		BaseRef:      ap.Base.Ref,
		BaseSHA:      ap.Base.SHA,
		Additions:    ap.Additions,
		Deletions:    ap.Deletions,
		ChangedFiles: ap.ChangedFiles,
		CreatedAt:    ap.CreatedAt,
		UpdatedAt:    ap.UpdatedAt,
	}
	if p.Number == 0 {
		p.Number = number
	}
	return p, nil
}

// ListPRFiles fetches all files of a pull request (paginated, 100 per page).
func (c *Client) ListPRFiles(ctx context.Context, owner, repo string, number int) ([]PRFile, error) {
	var all []PRFile
	const perPage = 100
	for page := 1; page <= 30; page++ {
		path := fmt.Sprintf("/repos/%s/%s/pulls/%d/files?per_page=%d&page=%d",
			url.PathEscape(owner), url.PathEscape(repo), number, perPage, page)
		body, err := c.do(ctx, http.MethodGet, path, "application/vnd.github+json")
		if err != nil {
			return nil, err
		}
		var batch []PRFile
		if err := json.Unmarshal(body, &batch); err != nil {
			return nil, fmt.Errorf("GitHub PR files decode failed: %w", err)
		}
		all = append(all, batch...)
		if len(batch) < perPage {
			break
		}
	}
	return all, nil
}

// FileContent fetches the raw contents of path at ref (commit SHA or branch).
// A missing file returns (nil, false, nil).
func (c *Client) FileContent(ctx context.Context, owner, repo, ref, path string) ([]byte, bool, error) {
	p := fmt.Sprintf("/repos/%s/%s/contents/%s?ref=%s",
		url.PathEscape(owner), url.PathEscape(repo), escapePath(path), url.QueryEscape(ref))
	body, err := c.do(ctx, http.MethodGet, p, "application/vnd.github.raw")
	if err != nil {
		var ae *APIError
		if errors.As(err, &ae) && ae.NotFound {
			return nil, false, nil
		}
		return nil, false, err
	}
	return body, true, nil
}