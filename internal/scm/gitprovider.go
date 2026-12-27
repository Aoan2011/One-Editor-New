package scm

import "github.com/one-editor-new/one-editor-new/internal/git"

// gitProvider adapts the git CLI helpers to the Provider interfaces.
type gitProvider struct{}

var gitSingleton Provider = gitProvider{}

// Git returns the git provider.
func Git() Provider { return gitSingleton }

func (gitProvider) Name() string { return "git" }

func (gitProvider) Branch(dir string) string { return git.Branch(dir) }

func (gitProvider) RepoRoot(dir string) string { return git.RepoRoot(dir) }

func (gitProvider) Blame(dir, rel string, line int) (git.BlameLine, bool) {
	return git.Blame(dir, rel, line)
}

func (gitProvider) Ignored(dir string) map[string]bool { return git.Ignored(dir) }

func (gitProvider) MetadataStamp(dir string) string { return git.MetadataStamp(dir) }

func (gitProvider) SupportsStaging() bool { return true }

func (gitProvider) Show(dir, rel string) ([]string, bool) { return git.Show(dir, rel) }

func (gitProvider) ShowIndex(dir, rel string) ([]string, bool) { return git.ShowIndex(dir, rel) }

func (gitProvider) ShowRef(dir, rev, rel string) ([]string, bool) { return git.ShowRef(dir, rev, rel) }

func (gitProvider) FileAt(dir, rev, rel string) ([]byte, bool) { return git.FileAt(dir, rev, rel) }

func (gitProvider) Changes(dir string) []git.Change { return git.Changes(dir) }

func (gitProvider) IsUnmergedPath(dir, rel string) bool { return git.IsUnmergedPath(dir, rel) }

func (gitProvider) Log(dir string, limit, skip int) []git.Commit { return git.Log(dir, limit, skip) }

func (gitProvider) CommitFiles(dir, sha string) []git.CommitFile { return git.CommitFiles(dir, sha) }

func (gitProvider) Head(dir string) string { return git.Head(dir) }

func (gitProvider) ShortHead(dir string) string { return git.ShortHead(dir) }

func (gitProvider) FirstParent(dir, sha string) string { return git.FirstParent(dir, sha) }

func (gitProvider) CommitDiff(dir, sha, rel string) ([]string, []string, bool) {
	return git.CommitDiff(dir, sha, rel)
}

func (gitProvider) Stage(dir string, paths ...string) error { return git.Stage(dir, paths...) }

func (gitProvider) Unstage(dir string, paths ...string) error { return git.Unstage(dir, paths...) }

func (gitProvider) StageAll(dir string) error { return git.StageAll(dir) }

func (gitProvider) UnstageAll(dir string) error { return git.UnstageAll(dir) }

func (gitProvider) CreateCommit(dir, message string) (string, error) {
	return git.CreateCommit(dir, message)
}

func (gitProvider) CreateBranch(dir, name string) error { return git.CreateBranch(dir, name) }

func (gitProvider) Pull(dir string) git.RemoteOpResult { return git.Pull(dir) }

func (gitProvider) Push(dir string) git.RemoteOpResult { return git.Push(dir) }

func (gitProvider) Fetch(dir string) git.RemoteOpResult { return git.Fetch(dir) }

func (gitProvider) RemoteURL(dir string) string { return git.RemoteURL(dir) }

func (gitProvider) DiscardPath(dir, rel string, untracked bool) error {
	return git.DiscardPath(dir, rel, untracked)
}

// Undo is not available for git (use git reset/revert manually); the app only
// exposes Undo for providers implementing Undoer.
var _ Provider = gitProvider{}
var _ Undoer = (*gitUndo)(nil)

// gitUndo is never returned by Git(); it documents that git has no operation
// undo. Keeping a concrete type out of the interface avoids accidental use.
type gitUndo struct{}

func (*gitUndo) Undo(string) error { return ErrNotSupported }