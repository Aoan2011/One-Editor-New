package search

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, ".git/config", "[core]\n\tgreet = true\n")
	writeFile(t, root, ".github/workflows/ci.yml", "greet: build\n")
	writeFile(t, root, "Unicode.txt", "你好 greet 世界\n")
	writeFile(t, root, "binary.dat", "greet\x00tail\n")
	writeFile(t, root, "main.go", "package main\n\nfunc greet(name string) string {\n\treturn \"hi \" + name\n}\n")
	writeFile(t, root, "node_modules/pkg/index.js", "export function greet() {}\n")
	writeFile(t, root, "notes.txt", "Greet once\nfoo bar foo\n\tgreet(x) and greet(y)\n")
	writeFile(t, root, "sub/util.go", "// helper\npackage sub\n")
	return root
}

func TestSmartCase(t *testing.T) {
	cases := map[string]bool{
		"greet":   false,
		"Greet":   true,
		"GREET":   true,
		"你好":      false,
		"foo bar": false,
		"Foo":     true,
	}
	for q, want := range cases {
		if got := SmartCase(q); got != want {
			t.Errorf("SmartCase(%q) = %v, want %v", q, got, want)
		}
	}
}

func TestOccurrences(t *testing.T) {
	cases := []struct {
		line, query string
		cs          bool
		want        []int
	}{
		{"func greet(name string) string {", "greet", false, []int{5}},
		{"Greet once", "greet", false, []int{0}},
		{"Greet once", "greet", true, nil},
		{"aaaa", "aa", false, []int{0, 2}},
		{"你好 greet 世界", "greet", false, []int{3}},
		{"greet greet", "", false, nil},
		{"short", "longer", false, nil},
	}
	for _, tc := range cases {
		got := Occurrences(tc.line, tc.query, tc.cs)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Occurrences(%q, %q, %v) = %v, want %v", tc.line, tc.query, tc.cs, got, tc.want)
		}
	}
}

func TestFindGoWalksSkipsAndMeasures(t *testing.T) {
	root := fixture(t)
	got := findGo(root, "greet", false, DefaultMax)
	want := []Match{
		{Path: ".github/workflows/ci.yml", Line: 1, Col: 1, Text: "greet: build", Positions: []int{0}},
		{Path: "Unicode.txt", Line: 1, Col: 4, Text: "你好 greet 世界", Positions: []int{3}},
		{Path: "main.go", Line: 3, Col: 6, Text: "func greet(name string) string {", Positions: []int{5}},
		{Path: "notes.txt", Line: 1, Col: 1, Text: "Greet once", Positions: []int{0}},
		{Path: "notes.txt", Line: 3, Col: 2, Text: "greet(x) and greet(y)", Positions: []int{0, 13}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("findGo = %#v\nwant %#v", got, want)
	}

	// Smart case: an upper-case query only matches exact case.
	got = findGo(root, "Greet", true, DefaultMax)
	if len(got) != 1 || got[0].Path != "notes.txt" || got[0].Line != 1 {
		t.Fatalf("case-sensitive findGo = %#v", got)
	}

	// Regex metacharacters are literal.
	got = findGo(root, "string {", false, DefaultMax)
	if len(got) != 1 || got[0].Path != "main.go" || got[0].Line != 3 || got[0].Col != 25 {
		t.Fatalf("literal findGo = %#v", got)
	}

	// Every occurrence on a line is reported.
	got = findGo(root, "foo", false, DefaultMax)
	if len(got) != 1 || !reflect.DeepEqual(got[0].Positions, []int{0, 8}) {
		t.Fatalf("foo positions = %#v", got)
	}
}

func TestFindGoHonoursLimit(t *testing.T) {
	root := fixture(t)
	got := findGo(root, "greet", false, 2)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2 (%#v)", len(got), got)
	}
	if got[0].Path != ".github/workflows/ci.yml" || got[1].Path != "Unicode.txt" {
		t.Fatalf("unexpected prefix order: %#v", got)
	}
}

func TestFindGoIgnoresEmptyQueryAndSkipsLargeFiles(t *testing.T) {
	root := fixture(t)
	if got := findGo(root, "", false, DefaultMax); got != nil {
		t.Fatalf("empty query = %#v", got)
	}
	big := strings.Repeat("x", maxFileSize+1) + "\ngreet\n"
	writeFile(t, root, "big.txt", big)
	for _, m := range findGo(root, "greet", false, DefaultMax) {
		if m.Path == "big.txt" {
			t.Fatalf("large file should be skipped: %#v", m)
		}
	}
}

func TestParseRGLine(t *testing.T) {
	m, ok := parseRGLine("./internal/app/app.go:4:6:func greet(name string) string {", "greet", false)
	if !ok {
		t.Fatal("expected a match")
	}
	want := Match{Path: "internal/app/app.go", Line: 4, Col: 6, Text: "func greet(name string) string {", Positions: []int{5}}
	if !reflect.DeepEqual(m, want) {
		t.Fatalf("parse = %#v, want %#v", m, want)
	}

	m, ok = parseRGLine(`pkg/a.go:2:3:	greet(x) greet`+"\r", "greet", false)
	if !ok {
		t.Fatal("expected a tab-indented match")
	}
	if m.Col != 2 || m.Text != "greet(x) greet" || !reflect.DeepEqual(m.Positions, []int{0, 9}) {
		t.Fatalf("indented parse = %#v", m)
	}

	for _, raw := range []string{
		"",
		"no colon here",
		":1:2:text",
		"a.go:x:1:text",
		"a.go:0:1:text",
		"a.go:1:0:text",
		"a.go:1:1:",
		"a.go:1:1:no hit",
	} {
		if m, ok := parseRGLine(raw, "greet", true); ok {
			t.Errorf("parseRGLine(%q) unexpectedly matched %#v", raw, m)
		}
	}
	m, ok = parseRGLine("a.go:1:7:other greet", "greet", true)
	if !ok || m.Col != 7 || !reflect.DeepEqual(m.Positions, []int{6}) {
		t.Fatalf("second occurrence parse = %#v, ok=%v", m, ok)
	}
}

func TestFindReturnsWorkspaceMatches(t *testing.T) {
	root := fixture(t)
	got := Find(root, "greet", DefaultMax)
	byPath := map[string]int{}
	for _, m := range got {
		byPath[m.Path]++
		if strings.Contains(m.Text, "\x00") {
			t.Fatalf("binary content leaked: %#v", m)
		}
	}
	for _, want := range []string{"main.go", "notes.txt", "Unicode.txt"} {
		if byPath[want] == 0 {
			t.Errorf("missing match in %s: %#v", want, byPath)
		}
	}
	if byPath["node_modules/pkg/index.js"] != 0 || byPath[".git/config"] != 0 || byPath["binary.dat"] != 0 {
		t.Errorf("skipped paths should not match: %#v", byPath)
	}

	// Smart case travels through Find.
	got = Find(root, "Greet", DefaultMax)
	if len(got) != 1 || got[0].Path != "notes.txt" || got[0].Line != 1 {
		t.Fatalf("Find(Greet) = %#v", got)
	}
	if got := Find(root, "greet", 1); len(got) != 1 {
		t.Fatalf("Find with max 1 returned %d matches", len(got))
	}
}

func TestFindWithRipgrepWhenInstalled(t *testing.T) {
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("ripgrep is not installed")
	}
	root := fixture(t)
	got := Find(root, "greet", DefaultMax)
	foundMain := false
	for _, m := range got {
		if m.Path == "node_modules/pkg/index.js" || m.Path == ".git/config" || m.Path == "binary.dat" {
			t.Errorf("rg result includes skipped path: %#v", m)
		}
		if m.Path == "main.go" && m.Line == 3 && m.Col == 6 && m.Text == "func greet(name string) string {" {
			foundMain = true
		}
	}
	if !foundMain {
		t.Fatalf("rg results missing main.go:3: %#v", got)
	}
	if cs := Find(root, "Greet", DefaultMax); len(cs) != 1 || cs[0].Path != "notes.txt" {
		t.Fatalf("rg smart-case result = %#v", cs)
	}
}

func TestGlobMatch(t *testing.T) {
	cases := []struct {
		pattern, rel string
		want         bool
	}{
		{"*.go", "a.go", true},
		{"*.go", "dir/a.go", true},
		{"*.go", "a.txt", false},
		{"src/**/*.go", "src/a.go", true},
		{"src/**/*.go", "src/x/y/a.go", true},
		{"src/**/*.go", "src/a.txt", false},
		{"src/**/*.go", "other/a.go", false},
		{"**/foo", "foo", true},
		{"**/foo", "a/b/foo", true},
		{"**/foo", "a/foo.go", false},
		{"internal/*.go", "internal/a.go", true},
		{"internal/*.go", "internal/x/a.go", false},
		{"src/**", "src/a.go", true},
		{"src/**", "src/x/y/a.go", true},
		{"src/**", "other/a.go", false},
		{"**", "any/deep/path.txt", true},
		{"[a-c].txt", "b.txt", true},
		{"[a-c].txt", "d.txt", false},
		{"[^a-c].txt", "d.txt", true},
		{"src/[ab]/*.go", "src/a/main.go", true},
		{"src/[ab]/*.go", "src/c/main.go", false},
		{`src\**\*.go`, "src/x/a.go", true},
		{"src/**/*.go", `src\x\a.go`, true},
		{"*.go", "", false},
		{"", "a.go", false},
	}
	for _, tc := range cases {
		if got := GlobMatch(tc.pattern, tc.rel); got != tc.want {
			t.Errorf("GlobMatch(%q, %q) = %v, want %v", tc.pattern, tc.rel, got, tc.want)
		}
	}
}

func TestFindGoWithOptionsLiteral(t *testing.T) {
	root := fixture(t)

	// With default options the Go path agrees with the legacy findGo walk.
	got := findGoWithOptions(root, "greet", Options{})
	want := findGo(root, "greet", false, DefaultMax)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("findGoWithOptions = %#v\nwant %#v", got, want)
	}

	// Include only *.go files.
	got = findGoWithOptions(root, "greet", Options{Include: []string{"*.go"}})
	want = []Match{{Path: "main.go", Line: 3, Col: 6, Text: "func greet(name string) string {", Positions: []int{5}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("include *.go = %#v, want %#v", got, want)
	}

	// Exclude *.txt and *.go: only the workflow yml still matches.
	got = findGoWithOptions(root, "greet", Options{Exclude: []string{"*.txt", "*.go"}})
	if len(got) != 1 || got[0].Path != ".github/workflows/ci.yml" {
		t.Fatalf("exclude = %#v", got)
	}

	// CaseSensitive false (default) matches "Greet"; true does not.
	got = findGoWithOptions(root, "greet", Options{Include: []string{"notes.txt"}})
	if len(got) != 2 || got[0].Line != 1 || got[1].Line != 3 {
		t.Fatalf("case-insensitive = %#v", got)
	}
	got = findGoWithOptions(root, "greet", Options{CaseSensitive: true, Include: []string{"notes.txt"}})
	if len(got) != 1 || got[0].Path != "notes.txt" || got[0].Line != 3 {
		t.Fatalf("case-sensitive = %#v", got)
	}
	// An upper-case rune in the query forces smart-case.
	got = findGoWithOptions(root, "Greet", Options{Include: []string{"notes.txt"}})
	if len(got) != 1 || got[0].Path != "notes.txt" || got[0].Line != 1 {
		t.Fatalf("smart-case = %#v", got)
	}

	// Max caps the number of line matches.
	if got := findGoWithOptions(root, "greet", Options{Max: 2}); len(got) != 2 {
		t.Fatalf("Max=2 returned %d matches: %#v", len(got), got)
	}
}

func TestFindWithOptionsRegex(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "code.go", "package code\n\n    func  greet(name string) {\n\tGreet(x) and greet(y)\n}\n")
	writeFile(t, root, "plain.txt", "nothing to see\n")

	// Lower-case regex is case-insensitive (smart-case); leading whitespace
	// offsets Col.
	got := findGoWithOptions(root, `func\s+\w+\(`, Options{Regex: true})
	want := []Match{{Path: "code.go", Line: 3, Col: 5, Text: "func  greet(name string) {", Positions: []int{0}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("regex = %#v\nwant %#v", got, want)
	}

	// Multiple case-insensitive occurrences, including a tab-indented line.
	got = findGoWithOptions(root, `greet\(`, Options{Regex: true})
	want = []Match{
		{Path: "code.go", Line: 3, Col: 11, Text: "func  greet(name string) {", Positions: []int{6}},
		{Path: "code.go", Line: 4, Col: 2, Text: "Greet(x) and greet(y)", Positions: []int{0, 13}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("regex positions = %#v\nwant %#v", got, want)
	}

	// An upper-case rune in the pattern forces case-sensitivity.
	got = findGoWithOptions(root, `Greet\(`, Options{Regex: true})
	want = []Match{{Path: "code.go", Line: 4, Col: 2, Text: "Greet(x) and greet(y)", Positions: []int{0}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("smart-case regex = %#v\nwant %#v", got, want)
	}

	// Explicit CaseSensitive forces exact case for a lower-case pattern.
	got = findGoWithOptions(root, `greet\(`, Options{Regex: true, CaseSensitive: true})
	want = []Match{
		{Path: "code.go", Line: 3, Col: 11, Text: "func  greet(name string) {", Positions: []int{6}},
		{Path: "code.go", Line: 4, Col: 15, Text: "Greet(x) and greet(y)", Positions: []int{13}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("case-sensitive regex = %#v\nwant %#v", got, want)
	}

	// Invalid regex: FindChecked reports an error, FindWithOptions is nil.
	if m, err := FindChecked(root, "func(", Options{Regex: true}); err == nil || m != nil {
		t.Fatalf("FindChecked invalid regex = (%#v, %v), want (nil, error)", m, err)
	} else if !strings.Contains(err.Error(), "invalid regex") {
		t.Fatalf("error = %v, want it to mention invalid regex", err)
	}
	if got := FindWithOptions(root, "func(", Options{Regex: true}); got != nil {
		t.Fatalf("FindWithOptions invalid regex = %#v, want nil", got)
	}

	// Max caps regex matches as well.
	if got := findGoWithOptions(root, `greet\(`, Options{Regex: true, Max: 1}); len(got) != 1 {
		t.Fatalf("regex Max=1 returned %d matches", len(got))
	}

	// Zero-width matches must terminate and stay within rune bounds.
	zw := t.TempDir()
	writeFile(t, zw, "z.txt", "abc\n")
	got = findGoWithOptions(zw, "x*", Options{Regex: true})
	wantZW := []Match{{Path: "z.txt", Line: 1, Col: 1, Text: "abc", Positions: []int{0, 1, 2, 3}}}
	if !reflect.DeepEqual(got, wantZW) {
		t.Fatalf("zero-width regex = %#v, want %#v", got, wantZW)
	}
}

func TestFindWithOptionsWorkspace(t *testing.T) {
	root := fixture(t)
	got := FindWithOptions(root, "greet", Options{})
	byPath := map[string][]Match{}
	for _, m := range got {
		byPath[m.Path] = append(byPath[m.Path], m)
	}
	for _, want := range []string{"main.go", "notes.txt", "Unicode.txt"} {
		if len(byPath[want]) == 0 {
			t.Errorf("missing match in %s: %#v", want, byPath)
		}
	}
	for _, skip := range []string{"node_modules/pkg/index.js", ".git/config", "binary.dat"} {
		if len(byPath[skip]) != 0 {
			t.Errorf("skipped path matched: %s", skip)
		}
	}
	wantMain := Match{Path: "main.go", Line: 3, Col: 6, Text: "func greet(name string) string {", Positions: []int{5}}
	if len(byPath["main.go"]) != 1 || !reflect.DeepEqual(byPath["main.go"][0], wantMain) {
		t.Fatalf("main.go matches = %#v, want %#v", byPath["main.go"], wantMain)
	}

	// Smart-case travels through FindWithOptions.
	got = FindWithOptions(root, "Greet", Options{})
	if len(got) != 1 || got[0].Path != "notes.txt" || got[0].Line != 1 {
		t.Fatalf("FindWithOptions(Greet) = %#v", got)
	}
	// Max cap.
	if got := FindWithOptions(root, "greet", Options{Max: 1}); len(got) != 1 {
		t.Fatalf("FindWithOptions Max=1 returned %d matches", len(got))
	}
	// Include/Exclude filtering.
	got = FindWithOptions(root, "greet", Options{Include: []string{"*.go"}, Exclude: []string{"sub/**"}})
	if len(got) != 1 || got[0].Path != "main.go" {
		t.Fatalf("FindWithOptions include/exclude = %#v", got)
	}
	// Regex mode.
	got = FindWithOptions(root, `greet\(`, Options{Regex: true})
	rePaths := map[string]int{}
	for _, m := range got {
		rePaths[m.Path]++
	}
	if rePaths["main.go"] != 1 || rePaths["notes.txt"] != 1 || rePaths["binary.dat"] != 0 {
		t.Fatalf("FindWithOptions regex = %#v", got)
	}
	// Invalid regex is nil through the convenience wrapper.
	if got := FindWithOptions(root, "func(", Options{Regex: true}); got != nil {
		t.Fatalf("FindWithOptions invalid regex = %#v", got)
	}
}

func TestReplaceWithOptionsLiteral(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a.txt", "foo bar\nfoo foo\n")
	writeFile(t, root, "sub/b.txt", "FOO once\nnope\n")
	writeFile(t, root, "clean.txt", "nothing here\n")

	aFull := filepath.Join(root, "a.txt")
	if err := os.Chmod(aFull, 0600); err != nil {
		t.Fatal(err)
	}
	beforeInfo, err := os.Stat(aFull)
	if err != nil {
		t.Fatal(err)
	}
	cleanFull := filepath.Join(root, "clean.txt")
	oldTime := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	if err := os.Chtimes(cleanFull, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	res, err := ReplaceWithOptions(root, "foo", "baz", Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantFiles := []FileReplace{{Path: "a.txt", Count: 3}, {Path: "sub/b.txt", Count: 1}}
	if !reflect.DeepEqual(res.Files, wantFiles) {
		t.Fatalf("Files = %#v, want %#v", res.Files, wantFiles)
	}
	if res.Matches != 4 || res.Skipped != 0 || len(res.Errors) != 0 {
		t.Fatalf("result = %#v", res)
	}
	for rel, want := range map[string]string{
		"a.txt":     "baz bar\nbaz baz\n",
		"sub/b.txt": "baz once\nnope\n",
		"clean.txt": "nothing here\n",
	} {
		data, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatal(rerr)
		}
		if string(data) != want {
			t.Errorf("%s = %q, want %q", rel, string(data), want)
		}
	}

	afterInfo, err := os.Stat(aFull)
	if err != nil {
		t.Fatal(err)
	}
	if afterInfo.Mode().Perm() != beforeInfo.Mode().Perm() {
		t.Errorf("mode = %v, want %v", afterInfo.Mode().Perm(), beforeInfo.Mode().Perm())
	}
	cleanInfo, err := os.Stat(cleanFull)
	if err != nil {
		t.Fatal(err)
	}
	if !cleanInfo.ModTime().Equal(oldTime) {
		t.Errorf("no-match file mtime changed: %v -> %v", oldTime, cleanInfo.ModTime())
	}

	// No temporary files may be left behind.
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".one-editor-replace-") {
			t.Errorf("leftover temp file: %s", e.Name())
		}
	}
}

func TestReplaceWithOptionsCaseSensitivity(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a.txt", "foo Foo FOO\n")
	writeFile(t, root, "b.txt", "foo\n")

	// Upper-case query forces smart-case (case-sensitive).
	res, err := ReplaceWithOptions(root, "Foo", "X", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Files, []FileReplace{{Path: "a.txt", Count: 1}}) || res.Matches != 1 {
		t.Fatalf("smart-case replace = %#v", res)
	}
	// CaseSensitive=true with a lower-case query.
	res, err = ReplaceWithOptions(root, "foo", "Y", Options{CaseSensitive: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []FileReplace{{Path: "a.txt", Count: 1}, {Path: "b.txt", Count: 1}}
	if !reflect.DeepEqual(res.Files, want) || res.Matches != 2 {
		t.Fatalf("case-sensitive replace = %#v", res)
	}
	// Default lower-case query is case-insensitive.
	res, err = ReplaceWithOptions(root, "foo", "Z", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Files, []FileReplace{{Path: "a.txt", Count: 1}}) || res.Matches != 1 {
		t.Fatalf("case-insensitive replace = %#v", res)
	}
	for rel, wantBody := range map[string]string{"a.txt": "Y X Z\n", "b.txt": "Y\n"} {
		data, rerr := os.ReadFile(filepath.Join(root, rel))
		if rerr != nil {
			t.Fatal(rerr)
		}
		if string(data) != wantBody {
			t.Errorf("%s = %q, want %q", rel, string(data), wantBody)
		}
	}
}

func TestReplaceWithOptionsIncludeExclude(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a.txt", "foo\n")
	writeFile(t, root, "sub/b.txt", "foo\n")
	writeFile(t, root, "c.go", "foo\n")

	res, err := ReplaceWithOptions(root, "foo", "bar", Options{Include: []string{"*.txt"}, Exclude: []string{"sub/**"}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Files, []FileReplace{{Path: "a.txt", Count: 1}}) || res.Matches != 1 {
		t.Fatalf("filtered replace = %#v", res)
	}
	for rel, wantBody := range map[string]string{"a.txt": "bar\n", "sub/b.txt": "foo\n", "c.go": "foo\n"} {
		data, rerr := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if rerr != nil {
			t.Fatal(rerr)
		}
		if string(data) != wantBody {
			t.Errorf("%s = %q, want %q", rel, string(data), wantBody)
		}
	}
}

func TestReplaceWithOptionsRegex(t *testing.T) {
	t.Run("captures", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "x.go", "func greet(name string) string {\n\treturn name\n}\n")
		res, err := ReplaceWithOptions(root, `func (\w+)\(`, "func renamed_$1(", Options{Regex: true})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(res.Files, []FileReplace{{Path: "x.go", Count: 1}}) || res.Matches != 1 {
			t.Fatalf("capture replace = %#v", res)
		}
		data, err := os.ReadFile(filepath.Join(root, "x.go"))
		if err != nil {
			t.Fatal(err)
		}
		want := "func renamed_greet(name string) string {\n\treturn name\n}\n"
		if string(data) != want {
			t.Fatalf("x.go = %q, want %q", string(data), want)
		}

		// Named capture with ${name} expansion.
		res, err = ReplaceWithOptions(root, `func (?P<fn>\w+)\(`, "func wrapped_${fn}(", Options{Regex: true})
		if err != nil {
			t.Fatal(err)
		}
		if res.Matches != 1 {
			t.Fatalf("named capture replace = %#v", res)
		}
		data, err = os.ReadFile(filepath.Join(root, "x.go"))
		if err != nil {
			t.Fatal(err)
		}
		want = "func wrapped_renamed_greet(name string) string {\n\treturn name\n}\n"
		if string(data) != want {
			t.Fatalf("x.go = %q, want %q", string(data), want)
		}
	})

	t.Run("case-insensitive", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "y.txt", "\tGreet(x) and greet(y)\n")
		res, err := ReplaceWithOptions(root, `greet\(`, "hi(", Options{Regex: true})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(res.Files, []FileReplace{{Path: "y.txt", Count: 2}}) || res.Matches != 2 {
			t.Fatalf("case-insensitive regex replace = %#v", res)
		}
		data, err := os.ReadFile(filepath.Join(root, "y.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "\thi(x) and hi(y)\n" {
			t.Fatalf("y.txt = %q", string(data))
		}
	})

	t.Run("smart-case", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, root, "z.txt", "Greet(x) greet(y)\n")
		res, err := ReplaceWithOptions(root, `Greet\(`, "X(", Options{Regex: true})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(res.Files, []FileReplace{{Path: "z.txt", Count: 1}}) || res.Matches != 1 {
			t.Fatalf("smart-case regex replace = %#v", res)
		}
		data, err := os.ReadFile(filepath.Join(root, "z.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "X(x) greet(y)\n" {
			t.Fatalf("z.txt = %q", string(data))
		}
	})
}

func TestReplaceWithOptionsInvalidRegex(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "a.txt", "func(x)\n")
	res, err := ReplaceWithOptions(root, "func(", "x", Options{Regex: true})
	if err == nil {
		t.Fatal("expected an error for an invalid regex")
	}
	if !strings.Contains(err.Error(), "invalid regex") {
		t.Fatalf("error = %v, want it to mention invalid regex", err)
	}
	if len(res.Files) != 0 || res.Matches != 0 || res.Skipped != 0 {
		t.Fatalf("result = %#v, want empty", res)
	}
	data, rerr := os.ReadFile(filepath.Join(root, "a.txt"))
	if rerr != nil {
		t.Fatal(rerr)
	}
	if string(data) != "func(x)\n" {
		t.Fatalf("file changed on invalid regex: %q", string(data))
	}
}

func TestReplaceWithOptionsSkipsBinaryAndLarge(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "bin.dat", "foo\x00foo\n")
	bigBody := strings.Repeat("a", maxFileSize+10) + "\nfoo\n"
	writeFile(t, root, "big.txt", bigBody)
	writeFile(t, root, "ok.txt", "foo\n")

	res, err := ReplaceWithOptions(root, "foo", "bar", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Files, []FileReplace{{Path: "ok.txt", Count: 1}}) || res.Matches != 1 {
		t.Fatalf("replace = %#v", res)
	}
	if res.Skipped != 2 {
		t.Fatalf("Skipped = %d, want 2 (%#v)", res.Skipped, res)
	}
	for rel, want := range map[string]string{"bin.dat": "foo\x00foo\n", "big.txt": bigBody, "ok.txt": "bar\n"} {
		data, rerr := os.ReadFile(filepath.Join(root, rel))
		if rerr != nil {
			t.Fatal(rerr)
		}
		if string(data) != want {
			t.Errorf("%s was modified", rel)
		}
	}
}

func TestReplaceWithOptionsPreservesLineEndings(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "crlf.txt", "foo\r\nbar foo\r\n")
	writeFile(t, root, "noeol.txt", "foo")
	writeFile(t, root, "trail.txt", "foo\n")

	res, err := ReplaceWithOptions(root, "foo", "baz", Options{Include: []string{"*.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []FileReplace{
		{Path: "crlf.txt", Count: 2},
		{Path: "noeol.txt", Count: 1},
		{Path: "trail.txt", Count: 1},
	}
	if !reflect.DeepEqual(res.Files, want) || res.Matches != 4 {
		t.Fatalf("replace = %#v, want %#v", res.Files, want)
	}
	for rel, wantBody := range map[string]string{
		"crlf.txt":  "baz\r\nbar baz\r\n",
		"noeol.txt": "baz",
		"trail.txt": "baz\n",
	} {
		data, rerr := os.ReadFile(filepath.Join(root, rel))
		if rerr != nil {
			t.Fatal(rerr)
		}
		if string(data) != wantBody {
			t.Errorf("%s = %q, want %q", rel, string(data), wantBody)
		}
	}
}
