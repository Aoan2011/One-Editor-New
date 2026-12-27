package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/github"
)

// folderArg is one workspace folder given on the command line.
type folderArg struct {
	Path string
	Name string
}

// fileArg is one file argument with an optional 1-based line/column.
type fileArg struct {
	Path string
	Line int
	Col  int
}

// launchSpec is the parsed command line: workspace folders, files to open,
// workspace file, welcome mode and stdin handling.
type launchSpec struct {
	Folders       []folderArg
	Files         []fileArg
	WorkspaceFile string
	PRURL         string // GitHub pull request URL to review (T6-14)
	Welcome       bool
	Stdin         bool
	Version       bool
	SafeMode      bool
	Help          bool
	Positional    int
}

// splitLocation parses "path:line" and "path:line:col" suffixes. The literal
// argument is preferred when such a file exists; otherwise trailing numeric
// segments are treated as 1-based line/column. Windows drive letters are left
// intact because only numeric suffixes are considered.
func splitLocation(arg string, exists func(string) bool) (path string, line, col int) {
	if exists(arg) {
		return arg, 0, 0
	}
	// path:line:col
	if i := strings.LastIndexByte(arg, ':'); i > 0 {
		if c, err := strconv.Atoi(arg[i+1:]); err == nil && c >= 1 {
			head := arg[:i]
			if j := strings.LastIndexByte(head, ':'); j > 0 {
				if l, err2 := strconv.Atoi(head[j+1:]); err2 == nil && l >= 1 {
					prefix := head[:j]
					if prefix != "" && (exists(prefix) || !exists(head)) {
						return prefix, l, c
					}
				}
			}
		}
	}
	// path:line
	if i := strings.LastIndexByte(arg, ':'); i > 0 {
		if l, err := strconv.Atoi(arg[i+1:]); err == nil && l >= 1 {
			prefix := arg[:i]
			if prefix != "" && prefix != "-" {
				return prefix, l, 0
			}
		}
	}
	return arg, 0, 0
}

// parseLaunch parses argv (without program name). cwd is the base for relative
// paths; stat reports whether a path exists (nil uses os.Lstat). Workspace
// files are loaded eagerly so Folders already holds their resolved folders.
func parseLaunch(args []string, cwd string, stat func(string) (os.FileInfo, error)) (launchSpec, error) {
	var spec launchSpec
	if stat == nil {
		stat = os.Lstat
	}
	fs := flag.NewFlagSet("oen", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	showVersion := fs.Bool("version", false, "print version and exit")
	safeMode := fs.Bool("safe-mode", false, "start without loading plugins")
	disablePlugins := fs.Bool("disable-plugins", false, "alias for --safe-mode")
	wsFile := fs.String("workspace", "", "open a multi-root workspace file (.oen)")
	welcome := fs.Bool("welcome", false, "ignore the saved session and show the welcome page")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			spec.Help = true
			return spec, nil
		}
		return spec, err
	}
	spec.Version = *showVersion
	spec.SafeMode = *safeMode || *disablePlugins
	spec.Welcome = *welcome
	spec.Positional = len(fs.Args())
	existsAbs := func(p string) bool {
		abs := p
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(cwd, abs)
		}
		_, err := stat(abs)
		return err == nil
	}
	if strings.TrimSpace(*wsFile) != "" {
		ws := *wsFile
		if !filepath.IsAbs(ws) {
			ws = filepath.Join(cwd, ws)
		}
		abs, err := filepath.Abs(ws)
		if err != nil {
			return spec, err
		}
		folders, err := config.LoadWorkspaceFile(abs)
		if err != nil {
			return spec, fmt.Errorf("workspace %s: %w", *wsFile, err)
		}
		spec.WorkspaceFile = abs
		for _, f := range folders {
			spec.Folders = append(spec.Folders, folderArg{Path: f.Path, Name: f.Name})
		}
	}
	seenFolder := map[string]bool{}
	for _, f := range spec.Folders {
		seenFolder[normKey(f.Path)] = true
	}
	for _, arg := range fs.Args() {
		if arg == "-" {
			spec.Stdin = true
			continue
		}
		if github.IsPRURL(arg) {
			spec.PRURL = arg
			continue
		}
		raw, line, col := splitLocation(arg, existsAbs)
		abs, err := filepath.Abs(joinIfRel(cwd, raw))
		if err != nil {
			return spec, err
		}
		abs = filepath.Clean(abs)
		if info, serr := stat(abs); serr == nil && info != nil && info.IsDir() {
			key := normKey(abs)
			if !seenFolder[key] {
				seenFolder[key] = true
				spec.Folders = append(spec.Folders, folderArg{Path: abs, Name: filepath.Base(abs)})
			}
			continue
		}
		spec.Files = append(spec.Files, fileArg{Path: abs, Line: line, Col: col})
	}
	return spec, nil
}

// joinIfRel joins p onto base when p is relative.
func joinIfRel(base, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(base, p)
}

// normKey normalizes a path for duplicate folder comparison.
func normKey(p string) string {
	p = filepath.Clean(p)
	if os.PathSeparator == '\\' {
		return strings.ToLower(p)
	}
	return p
}

// shouldReadStdin decides whether stdin should be read into an untitled
// buffer: either "-" was passed, or stdin is a pipe with no positional
// arguments at all (and not --welcome).
func shouldReadStdin(spec launchSpec, stdinIsPipe bool, positionalCount int) bool {
	if spec.Stdin {
		return true
	}
	return stdinIsPipe && positionalCount == 0 && !spec.Welcome && len(spec.Folders) == 0 && spec.WorkspaceFile == ""
}

// stdinIsPipe reports whether r is a pipe/file rather than a terminal.
func stdinIsPipe(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice == 0
}
