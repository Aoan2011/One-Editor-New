package github

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// RemoteInfo is the parsed web location of a git remote.
type RemoteInfo struct {
	Host    string
	Owner   string
	Repo    string
	WebBase string // e.g. https://github.com
}

// ParseRemote parses common git remote URL forms (https, ssh scp-like,
// ssh://, git://) into owner/repo and the web base URL.
func ParseRemote(remote string) (RemoteInfo, bool) {
	s := strings.TrimSpace(remote)
	if s == "" {
		return RemoteInfo{}, false
	}
	var host, path string
	switch {
	case strings.Contains(s, "://"):
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			return RemoteInfo{}, false
		}
		host = u.Hostname()
		path = u.Path
	case strings.Contains(s, ":"):
		// scp-like: git@github.com:owner/repo.git
		i := strings.Index(s, ":")
		left := s[:i]
		if at := strings.LastIndex(left, "@"); at >= 0 {
			left = left[at+1:]
		}
		host = left
		path = s[i+1:]
	default:
		return RemoteInfo{}, false
	}
	host = strings.ToLower(strings.TrimSpace(host))
	path = strings.Trim(path, "/")
	path = strings.TrimSuffix(path, ".git")
	path = strings.TrimSuffix(path, "/")
	if host == "" || path == "" {
		return RemoteInfo{}, false
	}
	parts := strings.Split(path, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return RemoteInfo{}, false
	}
	owner := parts[0]
	repo := parts[1]
	return RemoteInfo{
		Host:    host,
		Owner:   owner,
		Repo:    repo,
		WebBase: "https://" + host,
	}, true
}

func escapeRelPath(p string) string {
	p = strings.TrimPrefix(p, "/")
	return escapePath(p)
}

// Permalink builds a GitHub-style blob URL for relPath at commit sha with an
// optional line range (1-based; 0 omits the fragment).
func (r RemoteInfo) Permalink(sha, relPath string, startLine, endLine int) string {
	u := fmt.Sprintf("%s/%s/%s/blob/%s/%s", r.WebBase, r.Owner, r.Repo, sha, escapeRelPath(relPath))
	if startLine > 0 {
		if endLine > startLine {
			u += fmt.Sprintf("#L%d-L%d", startLine, endLine)
		} else {
			u += fmt.Sprintf("#L%d", startLine)
		}
	}
	return u
}

// BuildPermalink parses remote and builds a permalink for relPath at sha.
func BuildPermalink(remote, sha, relPath string, startLine, endLine int) (string, error) {
	if strings.TrimSpace(sha) == "" {
		return "", errors.New("cannot build permalink: no commit hash")
	}
	relPath = strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "/")
	if relPath == "" || relPath == "." {
		return "", errors.New("cannot build permalink: no file path")
	}
	info, ok := ParseRemote(remote)
	if !ok || !strings.Contains(info.Host, "github") {
		return "", fmt.Errorf("cannot build GitHub permalink: unsupported remote URL %q", remote)
	}
	if startLine < 0 {
		startLine = 0
	}
	if endLine < startLine {
		endLine = startLine
	}
	return info.Permalink(sha, relPath, startLine, endLine), nil
}