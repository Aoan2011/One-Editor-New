// Command oen is the one-editor-new terminal editor.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/one-editor-new/one-editor-new/internal/app"
	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/term"
)

func main() {
	fs := flag.NewFlagSet("oen", flag.ExitOnError)
	showVersion := fs.Bool("version", false, "print version and exit")
	safeMode := fs.Bool("safe-mode", false, "start without loading plugins")
	disablePlugins := fs.Bool("disable-plugins", false, "alias for --safe-mode")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: oen [flags] [folder | file ...]")
		fs.PrintDefaults()
	}
	_ = fs.Parse(os.Args[1:])
	if *showVersion {
		fmt.Println("one-editor-new", app.Version)
		return
	}

	cfg, settingsStatus := config.LoadWithStatus()
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "oen:", err)
		os.Exit(1)
	}
	root := cwd
	var files []string
	for _, arg := range fs.Args() {
		abs, aerr := filepath.Abs(arg)
		if aerr != nil {
			continue
		}
		if info, serr := os.Stat(abs); serr == nil && info.IsDir() {
			root = abs
			continue
		}
		files = append(files, abs)
	}

	// Workspace settings (.oen/settings.json) override user settings for the
	// keys they define.
	cfg = config.LoadScoped(root)
	notice := ""
	if settingsStatus.Corrupt {
		notice = "settings.json is invalid — backed up to " + filepath.Base(settingsStatus.Backup) + "; using defaults"
	}

	scr, err := term.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, "oen:", err)
		os.Exit(1)
	}
	defer scr.Close()

	a := app.NewWithOptions(scr, cfg, root, app.Options{SafeMode: *safeMode || *disablePlugins, SettingsNotice: notice})
	// Explicit file arguments take precedence over session restoration.
	if cfg.RestoreTabs && len(files) == 0 {
		a.RestoreSession()
	}
	for _, f := range files {
		if err := a.OpenNewFile(f); err != nil {
			fmt.Fprintln(os.Stderr, "oen:", err)
		}
	}
	if err := a.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "oen:", err)
		os.Exit(1)
	}
}
