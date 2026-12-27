// Package scm defines the source-control provider abstraction used by the
// workbench. Git and Jujutsu (jj) adapters implement the same capability
// interfaces so the Changes panel, diff views and editor gutter work with
// either backend.
package scm

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/git"
)

// BaselineReader reads file versions at the provider's baselines. For git the
// baseline is HEAD and the index; for jj the working-copy parent (@-), because
// jj has no staging area.
type BaselineReader interface {
	// Show returns rel as committed at the baseline revision (HEAD for git,
	// the working-copy parent for jj).
	Show(dir, rel string) ([]string, bool)
	// ShowIndex returns the staged version of rel (git index; for jj the
	// working-copy parent).
	ShowIndex(dir, rel string) ([]string, bool)
	// ShowRef returns rel at revision rev.
	ShowRef(dir, rev, rel string) ([]string, bool)
	// FileAt returns the raw bytes of rel at revision rev.
	FileAt(dir, rev, rel string) ([]byte, bool)
}

// ChangeReader lists working-tree changes and conflict state.
type ChangeReader interface {
	Changes(dir string) []git.Change
	IsUnmergedPath(dir, rel string) bool
}

// HistoryReader reads commit history and per-commit file lists.
type HistoryReader interface {
	Log(dir string, limit, skip int) []git.Commit
	CommitFiles(dir, sha string) []git.CommitFile
}

// RevisionReader reads revisions, parents and per-file commit diffs.
type RevisionReader interface {
	Head(dir string) string
	ShortHead(dir string) string
	FirstParent(dir, sha string) string
	CommitDiff(dir, sha, rel string) ([]string, []string, bool)
}

// Committer performs mutations that record changes (staging, commits, remote
// operations). Providers without a staging area return ErrNotSupported.
type Committer interface {
	Stage(dir string, paths ...string) error
	Unstage(dir string, paths ...string) error
	StageAll(dir string) error
	UnstageAll(dir string) error
	CreateCommit(dir, message string) (string, error)
	CreateBranch(dir, name string) error
	Pull(dir string) git.RemoteOpResult
	Push(dir string) git.RemoteOpResult
	Fetch(dir string) git.RemoteOpResult
	RemoteURL(dir string) string
}

// Discarder reverts working-tree changes for a path.
type Discarder interface {
	DiscardPath(dir, rel string, untracked bool) error
}

// Provider is one source-control backend (git or jj).
type Provider interface {
	// Name is the provider id ("git" or "jj").
	Name() string
	// Branch returns the status-bar label: the branch name for git, the
	// bookmark and change id for jj.
	Branch(dir string) string
	// RepoRoot returns the repository top-level directory containing dir.
	RepoRoot(dir string) string
	// Blame returns the author information of one 1-based line.
	Blame(dir, rel string, line int) (git.BlameLine, bool)
	// Ignored returns repository-relative paths ignored by ignore rules.
	Ignored(dir string) map[string]bool
	// MetadataStamp fingerprints repository metadata for external-change
	// detection.
	MetadataStamp(dir string) string
	// SupportsStaging reports whether the provider has a staging area
	// (Staged / Changes sections).
	SupportsStaging() bool

	BaselineReader
	ChangeReader
	HistoryReader
	RevisionReader
	Committer
	Discarder
}

// Undoer is implemented by providers with an operation-level undo (jj undo).
type Undoer interface {
	Undo(dir string) error
}

// ErrNotSupported is returned by operations a provider does not offer (for
// example staging in Jujutsu).
var ErrNotSupported = errNotSupported{}

type errNotSupported struct{}

func (errNotSupported) Error() string {
	return "operation is not supported by this source control provider"
}

// IsNotSupported reports whether err is ErrNotSupported.
func IsNotSupported(err error) bool {
	if err == nil {
		return false
	}
	_, ok := err.(errNotSupported)
	return ok
}

// MatchProvider reports whether provider name is allowed by the configured
// scm.providers list. An empty list or one containing "auto" enables every
// provider.
func MatchProvider(enabled []string, name string) bool {
	if len(enabled) == 0 {
		return true
	}
	for _, p := range enabled {
		if p == name || p == "auto" {
			return true
		}
	}
	return false
}

// Detect resolves the provider for dir using the scm.providers setting.
//
// Detection walks up from dir to the nearest directory carrying .jj or .git:
//   - a Jujutsu repository is only used when it is colocated with Git (both
//     .jj and .git present); non-colocated jj repositories are ignored;
//   - colocated repositories prefer the jj provider when jj is enabled,
//     available and the setting allows it, otherwise fall back to git;
//   - plain git repositories use the git provider.
//
// The returned provider is nil when dir is not inside a repository of an
// enabled provider.
func Detect(dir string, enabled []string) Provider {
	root, kind := findRepo(dir)
	switch kind {
	case "jj":
		if !hasGitDir(root) {
			// A non-colocated jj repository is ignored.
			return nil
		}
		if MatchProvider(enabled, "jj") && JJAvailable() {
			return JJ()
		}
		if MatchProvider(enabled, "git") && git.Available() {
			return Git()
		}
		return nil
	case "git":
		if MatchProvider(enabled, "git") && git.Available() {
			return Git()
		}
		return nil
	}
	return nil
}

// findRepo walks up from dir looking for the nearest .jj or .git marker.
func findRepo(dir string) (root, kind string) {
	if strings.TrimSpace(dir) == "" {
		return "", ""
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", ""
	}
	abs = filepath.Clean(abs)
	for cur := abs; ; {
		if isDir(filepath.Join(cur, ".jj")) {
			return cur, "jj"
		}
		if pathExists(filepath.Join(cur, ".git")) {
			return cur, "git"
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return "", ""
}

// FindRepoRoot walks up from dir to the nearest directory carrying a .jj or
// .git entry. It returns "" when none exists.
func FindRepoRoot(dir string) string {
	root, _ := findRepo(dir)
	return root
}

func isDir(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func hasGitDir(root string) bool {
	return pathExists(filepath.Join(root, ".git"))
}

// Available reports whether the named provider's CLI is installed.
func Available(name string) bool {
	switch name {
	case "git":
		return git.Available()
	case "jj":
		return JJAvailable()
	}
	return false
}

// AnyAvailable reports whether at least one provider allowed by enabled is
// installed.
func AnyAvailable(enabled []string) bool {
	for _, name := range []string{"git", "jj"} {
		if MatchProvider(enabled, name) && Available(name) {
			return true
		}
	}
	return false
}