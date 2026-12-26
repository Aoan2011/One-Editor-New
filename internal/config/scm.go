package config

// EditorOptions mirrors the diff/git/merge portions of the ttt "editor" block
// (plus the existing flat editor keys, which stay unchanged for compatibility).
type EditorOptions struct {
	DiffMode                   string `json:"diffMode"`
	DiffContext                string `json:"diffContext"`
	DiffWordWrap               bool   `json:"diffWordWrap"`
	DiffHighContrast           bool   `json:"diffHighContrast"`
	DiffEmphasizeCollapsedRows bool   `json:"diffEmphasizeCollapsedRows"`
	DiffSigns                  bool   `json:"diffSigns"`
	DiffSignsColor             *bool  `json:"diffSignsColor,omitempty"`
	DiffGutterHighlight        *bool  `json:"diffGutterHighlight,omitempty"`
	DiffColorGutterNumbers     bool   `json:"diffColorGutterNumbers"`
	DiffScrollbarGitMarks      bool   `json:"diffScrollbarGitMarks"`
	GitGutter                  *bool  `json:"gitGutter,omitempty"`
	ScrollbarGitMarks          *bool  `json:"scrollbarGitMarks,omitempty"`
	MergeConflictView          string `json:"mergeConflictView"`
	MergeToolbarPosition       string `json:"mergeToolbarPosition"`
}

// DefaultEditorOptions returns the built-in diff/merge defaults.
func DefaultEditorOptions() EditorOptions {
	t := true
	return EditorOptions{
		DiffMode:             "split",
		DiffContext:          "changes",
		DiffSignsColor:       &t,
		DiffGutterHighlight:  &t,
		GitGutter:            &t,
		ScrollbarGitMarks:    &t,
		MergeConflictView:    "two-column",
		MergeToolbarPosition: "top-right",
	}
}

// DiffSignsColorOn reports whether diff gutter signs use added/removed colors
// (default true).
func (o EditorOptions) DiffSignsColorOn() bool { return o.DiffSignsColor == nil || *o.DiffSignsColor }

// DiffGutterHighlightOn reports whether changed-line gutters are tinted
// (default true).
func (o EditorOptions) DiffGutterHighlightOn() bool {
	return o.DiffGutterHighlight == nil || *o.DiffGutterHighlight
}

// GitGutterOn reports whether the editor shows git change indicators (default
// true).
func (o EditorOptions) GitGutterOn() bool { return o.GitGutter == nil || *o.GitGutter }

// ScrollbarGitMarksOn reports whether git changes are marked on the editor
// scrollbar (default true).
func (o EditorOptions) ScrollbarGitMarksOn() bool {
	return o.ScrollbarGitMarks == nil || *o.ScrollbarGitMarks
}

// ExplorerSettings mirrors the explorer.* git color options.
type ExplorerSettings struct {
	GitStatusColors    *bool `json:"gitStatusColors,omitempty"`
	DimStagedGitColors bool  `json:"dimStagedGitColors"`
	ShowHidden         *bool `json:"showHidden,omitempty"`
	ShowGitIgnored     *bool `json:"showGitIgnored,omitempty"`
	AutoReveal         *bool `json:"autoReveal,omitempty"`
	CompactFolders     *bool `json:"compactFolders,omitempty"`
	UseTrash           *bool `json:"useTrash,omitempty"`
}

// DefaultExplorerSettings returns the explorer defaults.
func DefaultExplorerSettings() ExplorerSettings {
	t := true
	return ExplorerSettings{
		GitStatusColors: &t,
		ShowHidden:      &t,
		ShowGitIgnored:  &t,
		AutoReveal:      &t,
		CompactFolders:  &t,
		UseTrash:        &t,
	}
}

// GitStatusColorsOn reports whether explorer rows are colored by git status
// (default true).
func (e ExplorerSettings) GitStatusColorsOn() bool {
	return e.GitStatusColors == nil || *e.GitStatusColors
}

// GitSettings mirrors the git.* block.
type GitSettings struct {
	FileView     string `json:"fileView"`
	PollInterval int    `json:"pollInterval"`
}

// DefaultGitSettings returns the git defaults.
func DefaultGitSettings() GitSettings {
	return GitSettings{FileView: "list", PollInterval: 5}
}

// SCMSettings configures source-control providers ("git", "jj" or "auto").
type SCMSettings struct {
	Providers []string `json:"providers,omitempty"`
}

// ProviderEnabled reports whether the named provider may be used. An empty
// Providers list enables every provider (auto detection).
func (s SCMSettings) ProviderEnabled(name string) bool {
	if len(s.Providers) == 0 {
		return true
	}
	for _, p := range s.Providers {
		if p == name || p == "auto" {
			return true
		}
	}
	return false
}

// DefaultSettingsBlocks normalizes the structured blocks and returns them
// initialized on s. Called from Default and normalize.
func defaultSCMBlocks(s *Settings) {
	if s.Editor.DiffMode != "unified" {
		s.Editor.DiffMode = "split"
	}
	if s.Editor.DiffContext == "full" {
		s.Editor.DiffContext = "full"
	} else {
		s.Editor.DiffContext = "changes"
	}
	switch s.Editor.MergeConflictView {
	case "two-column", "three-column", "text":
	default:
		s.Editor.MergeConflictView = "two-column"
	}
	switch s.Editor.MergeToolbarPosition {
	case "top-left", "top-right", "bottom-left", "bottom-right":
	default:
		s.Editor.MergeToolbarPosition = "top-right"
	}
	if s.Git.FileView != "tree" {
		s.Git.FileView = "list"
	}
	if s.Git.PollInterval <= 0 {
		s.Git.PollInterval = 5
	}
	if s.SCM.Providers != nil {
		out := s.SCM.Providers[:0]
		for _, p := range s.SCM.Providers {
			if p == "git" || p == "jj" || p == "auto" {
				out = append(out, p)
			}
		}
		s.SCM.Providers = out
	}
}
