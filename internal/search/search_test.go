package search

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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
