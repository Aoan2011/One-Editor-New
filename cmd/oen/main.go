// Command oen is the one-editor-new terminal editor.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/one-editor-new/one-editor-new/internal/app"
	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/term"
)

func usage() {
	fmt.Fprintln(os.Stderr, "usage: oen [flags] [folder | file[:line[:col]] | <github-pr-url> | - ...]")
	fmt.Fprintln(os.Stderr, "flags:")
	fmt.Fprintln(os.Stderr, "  --workspace <file>   open a multi-root workspace file (.oen)")
	fmt.Fprintln(os.Stderr, "  --welcome            ignore the saved session and show the welcome page")
	fmt.Fprintln(os.Stderr, "  --safe-mode          start without loading plugins (--disable-plugins alias)")
	fmt.Fprintln(os.Stderr, "  -                    read standard input into an untitled buffer")
	fmt.Fprintln(os.Stderr, "  --version            print version and exit")
}

func main() {
	app.TraceStartup("main-enter")
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "oen:", err)
		os.Exit(1)
	}
	spec, err := parseLaunch(os.Args[1:], cwd, os.Lstat)
	if err != nil {
		fmt.Fprintln(os.Stderr, "oen:", err)
		usage()
		os.Exit(2)
	}
	if spec.Help {
		usage()
		return
	}
	if spec.Version {
		fmt.Println("one-editor-new", app.Version)
		return
	}

	cfg, settingsStatus := config.LoadWithStatus()
	// Workspace settings (.oen/settings.json) override user settings for the
	// keys they define. Multi-root workspaces scope them to the first folder.
	// Apply the overlay on top of the already parsed user settings instead of
	// reading settings.json a second time on the startup path.
	scopedRoot := cwd
	if len(spec.Folders) > 0 {
		scopedRoot = spec.Folders[0].Path
	} else if len(spec.Files) > 0 {
		scopedRoot = filepath.Dir(spec.Files[0].Path)
	}
	cfg, _ = config.LoadScopedFrom(cfg, scopedRoot)
	app.TraceStartup("config-loaded")
	notice := ""
	if settingsStatus.Corrupt {
		notice = "settings.json is invalid — backed up to " + filepath.Base(settingsStatus.Backup) + "; using defaults"
	}

	// Decide the primary workspace folder: explicit folders, workspace-file
	// folders, the first file's directory (single-file window) or cwd.
	root := cwd
	singleFileMode := len(spec.Folders) == 0 && len(spec.Files) > 0
	if len(spec.Folders) > 0 {
		root = spec.Folders[0].Path
	} else if singleFileMode {
		root = filepath.Dir(spec.Files[0].Path)
	}

	scr, err := term.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, "oen:", err)
		os.Exit(1)
	}
	defer scr.Close()
	app.TraceStartup("term-open")

	// Direct single-file opens skip the full-screen splash so the highlighted
	// editor is the very first thing painted. StartupProgress still tracks the
	// deferred background work and surfaces it as the status-bar progress pill.
	progressScreen := scr
	if singleFileMode {
		progressScreen = nil
	}
	progress := app.NewStartupProgress(progressScreen, cfg, root)
	app.TraceStartup("progress-init")
	a := app.NewWithOptions(scr, cfg, root, app.Options{SafeMode: spec.SafeMode, SettingsNotice: notice, FastStartup: true, Startup: progress})
	app.TraceStartup("app-constructed")
	progress.Start("workspace")
	if spec.WorkspaceFile != "" {
		if err := a.OpenWorkspaceFile(spec.WorkspaceFile); err != nil {
			fmt.Fprintln(os.Stderr, "oen:", err)
			os.Exit(1)
		}
	} else if len(spec.Folders) > 1 {
		paths := make([]string, len(spec.Folders))
		names := make([]string, len(spec.Folders))
		for i, f := range spec.Folders {
			paths[i], names[i] = f.Path, f.Name
		}
		a.SetWorkspaceFolders(paths, names)
	}
	if singleFileMode {
		paths := make([]string, len(spec.Files))
		for i, f := range spec.Files {
			paths[i] = f.Path
		}
		a.SetSingleFileFiles(paths)
	}
	// Restore the saved session unless explicit files or --welcome take
	// precedence (single-file mode has files, so it never restores).
	if cfg.RestoreTabs && len(spec.Files) == 0 && !spec.Welcome && !singleFileMode {
		a.RestoreSession()
	}
	for _, f := range spec.Files {
		if err := a.OpenFileAt(f.Path, f.Line, f.Col); err != nil {
			fmt.Fprintln(os.Stderr, "oen:", err)
		}
	}
	if spec.PRURL != "" {
		// Loads the pull request asynchronously into the Source Control view.
		a.OpenPRURL(spec.PRURL)
	}
	// Stdin: "-" or piped input with no positional arguments becomes an
	// unsaved untitled buffer.
	if shouldReadStdin(spec, stdinIsPipe(os.Stdin), spec.Positional) {
		if data, rerr := io.ReadAll(os.Stdin); rerr == nil {
			if spec.Stdin || len(data) > 0 {
				a.OpenUntitledText(string(data))
			}
		}
	}
	progress.Done("workspace")
	progress.ReleaseScreen()
	app.TraceStartup("workspace-ready")
	if err := a.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "oen:", err)
		os.Exit(1)
	}
}
