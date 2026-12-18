// Package fileicons maps file and directory names to Nerd Font glyphs.
//
// Glyph shapes follow nvim-web-devicons (MIT), so terminals configured for
// Neovim render the same icons.
package fileicons

import (
	"path/filepath"
	"strings"
)

// Icon is a glyph plus a theme icon color name.
type Icon struct {
	Glyph string
	Color string
}

var (
	DirClosed = Icon{"\uf07b", "blue"}
	DirOpen   = Icon{"\uf07c", "blue"}
	File      = Icon{"\uf15b", "default"}
)

var byName = map[string]Icon{
	"makefile":       {"\ue673", "red"},
	"dockerfile":     {"\uf308", "blue"},
	"license":        {"\ue60a", "yellow"},
	"go.mod":         {"\ue627", "cyan"},
	"go.sum":         {"\ue627", "cyan"},
	"package.json":   {"\ue60b", "green"},
	"tsconfig.json":  {"\ue60b", "blue"},
	".gitignore":     {"\ue702", "red"},
	".gitattributes": {"\ue702", "red"},
	".editorconfig":  {"\ue652", "red"},
	".env":           {"\uf462", "yellow"},
	"readme.md":      {"\uf48a", "blue"},
	"init.lua":       {"\ue620", "blue"},
}

var byExt = map[string]Icon{
	"go":         {"\ue627", "cyan"},
	"lua":        {"\ue620", "blue"},
	"js":         {"\ue60c", "yellow"},
	"mjs":        {"\ue60c", "yellow"},
	"cjs":        {"\ue60c", "yellow"},
	"jsx":        {"\ue7ba", "blue"},
	"ts":         {"\ue628", "blue"},
	"tsx":        {"\ue7ba", "blue"},
	"json":       {"\ue60b", "yellow"},
	"jsonc":      {"\ue60b", "yellow"},
	"md":         {"\uf48a", "blue"},
	"markdown":   {"\uf48a", "blue"},
	"py":         {"\ue606", "yellow"},
	"rs":         {"\ue68b", "yellow"},
	"rb":         {"\ue739", "red"},
	"c":          {"\ue61e", "blue"},
	"h":          {"\uf0fd", "magenta"},
	"cpp":        {"\ue61d", "blue"},
	"cc":         {"\ue61d", "blue"},
	"hpp":        {"\uf0fd", "magenta"},
	"java":       {"\ue738", "red"},
	"kt":         {"\ue634", "magenta"},
	"html":       {"\ue736", "red"},
	"htm":        {"\ue736", "red"},
	"css":        {"\ue6b8", "magenta"},
	"scss":       {"\ue6b8", "magenta"},
	"sh":         {"\ue795", "green"},
	"bash":       {"\ue795", "green"},
	"zsh":        {"\ue795", "green"},
	"fish":       {"\ue795", "green"},
	"ps1":        {"\ue795", "blue"},
	"toml":       {"\ue6b2", "red"},
	"yaml":       {"\ue8eb", "red"},
	"yml":        {"\ue8eb", "red"},
	"xml":        {"\uf05c", "yellow"},
	"sql":        {"\ue706", "yellow"},
	"txt":        {"\uf15c", "default"},
	"png":        {"\uf1c5", "magenta"},
	"jpg":        {"\uf1c5", "magenta"},
	"jpeg":       {"\uf1c5", "magenta"},
	"svg":        {"\uf1c5", "yellow"},
	"webp":       {"\uf1c5", "magenta"},
	"gif":        {"\uf1c5", "magenta"},
	"pdf":        {"\uf1c1", "red"},
	"zip":        {"\uf1c6", "yellow"},
	"lock":       {"\uf023", "yellow"},
	"mod":        {"\ue627", "cyan"},
	"vue":        {"\ue6a0", "green"},
	"svelte":     {"\ue697", "red"},
	"gitignore":  {"\ue702", "red"},
	"editorconf": {"\ue652", "red"},
}

// ForFile returns the icon for a file name or path.
func ForFile(path string) Icon {
	base := strings.ToLower(filepath.Base(path))
	if ic, ok := byName[base]; ok {
		return ic
	}
	ext := strings.TrimPrefix(filepath.Ext(base), ".")
	if ic, ok := byExt[ext]; ok {
		return ic
	}
	if base == "dockerfile" || strings.HasPrefix(base, "dockerfile.") {
		return Icon{"\uf308", "blue"}
	}
	if strings.HasPrefix(base, "makefile") {
		return Icon{"\ue673", "red"}
	}
	return File
}

// ForDir returns the folder icon for the expanded state.
func ForDir(expanded bool) Icon {
	if expanded {
		return DirOpen
	}
	return DirClosed
}
