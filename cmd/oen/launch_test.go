package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseLaunchMixedFoldersFilesAndLocations(t *testing.T) {
	base := t.TempDir()
	folder := filepath.Join(base, "proj")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(folder, "main.go")
	if err := os.WriteFile(file, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	spec, err := parseLaunch([]string{"proj", "proj/main.go:3:7", "proj/main.go:12", file}, base, os.Lstat)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Folders) != 1 || spec.Folders[0].Path != folder {
		t.Fatalf("folders = %+v", spec.Folders)
	}
	if len(spec.Files) != 3 {
		t.Fatalf("files = %+v", spec.Files)
	}
	if spec.Files[0].Path != file || spec.Files[0].Line != 3 || spec.Files[0].Col != 7 {
		t.Fatalf("file:line:col parsed = %+v", spec.Files[0])
	}
	if spec.Files[1].Path != file || spec.Files[1].Line != 12 || spec.Files[1].Col != 0 {
		t.Fatalf("file:line parsed = %+v", spec.Files[1])
	}
	if spec.Files[2].Path != file || spec.Files[2].Line != 0 {
		t.Fatalf("plain file parsed = %+v", spec.Files[2])
	}
}

func TestParseLaunchDuplicateFoldersIgnoredAndOnlyFiles(t *testing.T) {
	base := t.TempDir()
	a := filepath.Join(base, "a")
	b := filepath.Join(base, "b")
	for _, d := range []string{a, b} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	spec, err := parseLaunch([]string{"a", "a", "./b", "a"}, base, os.Lstat)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Folders) != 2 || spec.Folders[0].Path != a || spec.Folders[1].Path != b {
		t.Fatalf("folders = %+v", spec.Folders)
	}
	// File-only invocation: no folders, so the app enters single-file mode.
	spec, err = parseLaunch([]string{"a/x.txt:2:3"}, base, os.Lstat)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Folders) != 0 || len(spec.Files) != 1 || spec.Files[0].Path != filepath.Join(a, "x.txt") || spec.Files[0].Line != 2 || spec.Files[0].Col != 3 {
		t.Fatalf("file-only spec = %+v", spec)
	}
}

func TestParseLaunchWorkspaceFileWelcomeStdinAndFlags(t *testing.T) {
	base := t.TempDir()
	f1 := filepath.Join(base, "one")
	f2 := filepath.Join(base, "two")
	for _, d := range []string{f1, f2} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	ws := filepath.Join(base, "demo.oen")
	content := `{"folders":[{"path":"one"},{"path":"two","name":"Second"}]}`
	if err := os.WriteFile(ws, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	spec, err := parseLaunch([]string{"--workspace", "demo.oen", "--welcome", "--safe-mode", "-", "one/readme.md"}, base, os.Lstat)
	if err != nil {
		t.Fatal(err)
	}
	if !spec.Welcome || !spec.SafeMode || !spec.Stdin {
		t.Fatalf("flags not parsed: %+v", spec)
	}
	if spec.WorkspaceFile != ws {
		t.Fatalf("workspace file = %q, want %q", spec.WorkspaceFile, ws)
	}
	if len(spec.Folders) != 2 || spec.Folders[0].Path != f1 || spec.Folders[1].Path != f2 || spec.Folders[1].Name != "Second" {
		t.Fatalf("workspace folders = %+v", spec.Folders)
	}
	// Positional folder already in the workspace file is ignored as duplicate;
	// the file argument still opens.
	if len(spec.Files) != 1 || spec.Files[0].Path != filepath.Join(f1, "readme.md") {
		t.Fatalf("files = %+v", spec.Files)
	}

	// Missing workspace file is an error.
	if _, err := parseLaunch([]string{"--workspace", "missing.oen"}, base, os.Lstat); err == nil {
		t.Fatal("expected error for missing workspace file")
	}
	// Unknown flag is an error.
	if _, err := parseLaunch([]string{"--nope"}, base, os.Lstat); err == nil {
		t.Fatal("expected error for unknown flag")
	}
	// --version and --help are reported without touching folders.
	if spec, err := parseLaunch([]string{"--version"}, base, os.Lstat); err != nil || !spec.Version {
		t.Fatalf("version spec = %+v err=%v", spec, err)
	}
	if spec, err := parseLaunch([]string{"-h"}, base, os.Lstat); err != nil || !spec.Help {
		t.Fatalf("help spec = %+v err=%v", spec, err)
	}
}

func TestParseLaunchPRURL(t *testing.T) {
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	spec, err := parseLaunch([]string{"proj", "https://github.com/o/r/pull/42/files"}, base, os.Lstat)
	if err != nil {
		t.Fatal(err)
	}
	if spec.PRURL != "https://github.com/o/r/pull/42/files" {
		t.Fatalf("PRURL = %q", spec.PRURL)
	}
	if len(spec.Files) != 0 {
		t.Fatalf("PR URL must not become a file argument: %+v", spec.Files)
	}
	if len(spec.Folders) != 1 || spec.Folders[0].Path != proj {
		t.Fatalf("folders = %+v", spec.Folders)
	}
	if spec.Positional != 2 {
		t.Fatalf("positional = %d, want 2", spec.Positional)
	}
	// A PR URL alone leaves the window in folder mode (cwd) rather than
	// single-file mode.
	spec, err = parseLaunch([]string{"github.com/o/r/pull/7"}, base, os.Lstat)
	if err != nil {
		t.Fatal(err)
	}
	if spec.PRURL != "github.com/o/r/pull/7" || len(spec.Files) != 0 || len(spec.Folders) != 0 {
		t.Fatalf("PR-only spec = %+v", spec)
	}
}

func TestSplitLocationWindowsDriveAndLiteralExisting(t *testing.T) {
	exists := func(p string) bool { return p == `C:\repo\main.go` || p == "weird:12" }
	path, line, col := splitLocation(`C:\repo\main.go:10:4`, exists)
	if path != `C:\repo\main.go` || line != 10 || col != 4 {
		t.Fatalf("drive path = %q %d %d", path, line, col)
	}
	if path, line, col = splitLocation(`C:\repo\main.go`, exists); path != `C:\repo\main.go` || line != 0 {
		t.Fatalf("plain drive path = %q %d %d", path, line, col)
	}
	// A file literally named "weird:12" wins over the location interpretation.
	if path, line, col = splitLocation("weird:12", exists); path != "weird:12" || line != 0 {
		t.Fatalf("literal colon file = %q %d %d", path, line, col)
	}
	// Nonexistent file:line still parses as a location.
	if path, line, col = splitLocation("newfile.go:5", func(string) bool { return false }); path != "newfile.go" || line != 5 || col != 0 {
		t.Fatalf("newfile = %q %d %d", path, line, col)
	}
	if path, line, col = splitLocation("newfile.go:5:2", func(string) bool { return false }); path != "newfile.go" || line != 5 || col != 2 {
		t.Fatalf("newfile line col = %q %d %d", path, line, col)
	}
}

func TestShouldReadStdin(t *testing.T) {
	if !shouldReadStdin(launchSpec{Stdin: true}, false, 1) {
		t.Fatal("explicit - must read stdin")
	}
	if !shouldReadStdin(launchSpec{}, true, 0) {
		t.Fatal("piped stdin with no positional args should be read")
	}
	if shouldReadStdin(launchSpec{}, true, 2) {
		t.Fatal("piped stdin with positional args should be ignored")
	}
	if shouldReadStdin(launchSpec{Welcome: true}, true, 0) {
		t.Fatal("--welcome should not consume piped stdin")
	}
	if shouldReadStdin(launchSpec{Folders: []folderArg{{Path: "x"}}}, true, 0) {
		t.Fatal("folder workspace should not consume piped stdin")
	}
	if shouldReadStdin(launchSpec{}, false, 0) {
		t.Fatal("terminal stdin should not be read")
	}
	if !strings.Contains("ok", "ok") {
		t.Fatal("unreachable")
	}
}
