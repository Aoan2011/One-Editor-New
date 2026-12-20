package editor

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func urlLinkIn(t *testing.T, line, text string) Link {
	t.Helper()
	start := strings.Index(line, text)
	if start < 0 {
		t.Fatalf("test setup: %q not in %q", text, line)
	}
	return Link{
		Start: start,
		End:   start + utf8.RuneCountInString(text),
		Text:  text,
		Kind:  LinkURL,
	}
}

func fileLinkIn(t *testing.T, line, text, path string, ln, col int) Link {
	t.Helper()
	start := strings.Index(line, text)
	if start < 0 {
		t.Fatalf("test setup: %q not in %q", text, line)
	}
	return Link{
		Start: start,
		End:   start + utf8.RuneCountInString(text),
		Text:  text,
		Kind:  LinkFile,
		Path:  path,
		Line:  ln,
		Col:   col,
	}
}

func checkLinks(t *testing.T, line string, want []Link) {
	t.Helper()
	got := DetectLinks(line)
	if len(got) != len(want) {
		t.Fatalf("DetectLinks(%q) = %+v, want %+v", line, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("DetectLinks(%q)[%d] = %+v, want %+v", line, i, got[i], want[i])
		}
	}
	// Verify ordering and non-overlap for every case.
	for i := range got {
		if got[i].Start >= got[i].End {
			t.Errorf("DetectLinks(%q)[%d] has empty range: %+v", line, i, got[i])
		}
		if i > 0 && got[i].Start < got[i-1].End {
			t.Errorf("DetectLinks(%q) overlaps at %d: %+v then %+v", line, i, got[i-1], got[i])
		}
	}
}

func TestDetectLinksFileReferences(t *testing.T) {
	line := "see src/main.go:12 for details"
	checkLinks(t, line, []Link{
		fileLinkIn(t, line, "src/main.go:12", "src/main.go", 12, 0),
	})

	line = "./a.go:5"
	checkLinks(t, line, []Link{
		{Start: 0, End: 8, Text: "./a.go:5", Kind: LinkFile, Path: "./a.go", Line: 5},
	})

	line = "../x/y.ts:8:9"
	checkLinks(t, line, []Link{
		{Start: 0, End: 13, Text: "../x/y.ts:8:9", Kind: LinkFile, Path: "../x/y.ts", Line: 8, Col: 9},
	})

	line = "main.go:12"
	checkLinks(t, line, []Link{
		{Start: 0, End: 10, Text: "main.go:12", Kind: LinkFile, Path: "main.go", Line: 12},
	})

	line = "internal/foo-bar_baz.go:1"
	checkLinks(t, line, []Link{
		{Start: 0, End: 25, Text: "internal/foo-bar_baz.go:1", Kind: LinkFile, Path: "internal/foo-bar_baz.go", Line: 1},
	})

	line = "open ~/notes/todo.txt:3"
	checkLinks(t, line, []Link{
		fileLinkIn(t, line, "~/notes/todo.txt:3", "~/notes/todo.txt", 3, 0),
	})
}

func TestDetectLinksAbsolutePaths(t *testing.T) {
	line := "at /usr/local/x.go:3."
	checkLinks(t, line, []Link{
		fileLinkIn(t, line, "/usr/local/x.go:3", "/usr/local/x.go", 3, 0),
	})

	line = `see C:\src\a.go:3 now`
	checkLinks(t, line, []Link{
		fileLinkIn(t, line, `C:\src\a.go:3`, `C:\src\a.go`, 3, 0),
	})

	line = "C:/src/a.go:3:7"
	checkLinks(t, line, []Link{
		{Start: 0, End: 15, Text: "C:/src/a.go:3:7", Kind: LinkFile, Path: "C:/src/a.go", Line: 3, Col: 7},
	})
}

func TestDetectLinksTrailingPunctuation(t *testing.T) {
	cases := []struct {
		line string
		text string
		path string
		ln   int
		col  int
	}{
		{"a.go:12.", "a.go:12", "a.go", 12, 0},
		{"a.go:12, then", "a.go:12", "a.go", 12, 0},
		{"(a.go:12)", "a.go:12", "a.go", 12, 0},
		{"a.go:12;", "a.go:12", "a.go", 12, 0},
		{"a.go:12:3!", "a.go:12:3", "a.go", 12, 3},
		{"[a.go:12]", "a.go:12", "a.go", 12, 0},
		{"a.go:12:", "a.go:12", "a.go", 12, 0},
	}
	for _, tc := range cases {
		checkLinks(t, tc.line, []Link{
			fileLinkIn(t, tc.line, tc.text, tc.path, tc.ln, tc.col),
		})
	}
}

func TestDetectLinksRejectsNonReferences(t *testing.T) {
	for _, line := range []string{
		"",
		"hello world",
		"12:30",
		"1.2.3:4",
		"a.go:",
		"a.go",
		"a.go:0",
		"a.go:0:5",
		"a.go:12abc",
		"a.go:12:3x",
		":12",
		"foo bar",
	} {
		if got := DetectLinks(line); got != nil {
			t.Errorf("DetectLinks(%q) = %+v, want nil", line, got)
		}
	}
}

func TestDetectLinksWordBoundaries(t *testing.T) {
	// The full maximal token is matched instead of a partial "src/a.go:1".
	line := "xsrc/a.go:1"
	checkLinks(t, line, []Link{
		{Start: 0, End: 11, Text: "xsrc/a.go:1", Kind: LinkFile, Path: "xsrc/a.go", Line: 1},
	})

	// Rune columns: two CJK runes plus a space precede the path.
	line = "中文 a.go:3"
	checkLinks(t, line, []Link{
		{Start: 3, End: 9, Text: "a.go:3", Kind: LinkFile, Path: "a.go", Line: 3},
	})

	// A link directly after a path separator or word rune is not split out.
	line = "foo/bar.go:2 baz.go:3"
	checkLinks(t, line, []Link{
		fileLinkIn(t, line, "foo/bar.go:2", "foo/bar.go", 2, 0),
		fileLinkIn(t, line, "baz.go:3", "baz.go", 3, 0),
	})
}

func TestDetectLinksURLs(t *testing.T) {
	line := "http://example.com"
	checkLinks(t, line, []Link{
		{Start: 0, End: 18, Text: "http://example.com", Kind: LinkURL},
	})

	line = "https://example.com:8080/a/b?q=1#frag"
	checkLinks(t, line, []Link{
		{Start: 0, End: len(line), Text: line, Kind: LinkURL},
	})

	line = "visit https://example.com/x."
	checkLinks(t, line, []Link{
		urlLinkIn(t, line, "https://example.com/x"),
	})
}

func TestDetectLinksURLPunctuation(t *testing.T) {
	cases := []struct {
		line string
		text string
	}{
		{"visit https://example.com/x.", "https://example.com/x"},
		{"(https://example.com/a)", "https://example.com/a"},
		{"https://example.com/a,b", "https://example.com/a,b"},
		{`"https://example.com/a"`, "https://example.com/a"},
		{"<https://example.com/a>", "https://example.com/a"},
		{"https://example.com/a;", "https://example.com/a"},
		{"https://example.com/a!", "https://example.com/a"},
		{"https://example.com/a?", "https://example.com/a"},
		{"https://en.wikipedia.org/wiki/Foo_(bar)", "https://en.wikipedia.org/wiki/Foo_(bar)"},
		{"(https://en.wikipedia.org/wiki/Foo_(bar))", "https://en.wikipedia.org/wiki/Foo_(bar)"},
		{"https://example.com/a).", "https://example.com/a"},
	}
	for _, tc := range cases {
		checkLinks(t, tc.line, []Link{
			urlLinkIn(t, tc.line, tc.text),
		})
	}
}

func TestDetectLinksURLOnlyNotFile(t *testing.T) {
	// "http://x" must yield a URL link and no file link.
	line := "http://x"
	got := DetectLinks(line)
	if len(got) != 1 || got[0].Kind != LinkURL || got[0].Text != "http://x" {
		t.Fatalf("DetectLinks(%q) = %+v, want single URL link", line, got)
	}
	// A URL containing a path with :line remains a single URL.
	line = "https://example.com/a.go:1"
	checkLinks(t, line, []Link{
		{Start: 0, End: len(line), Text: line, Kind: LinkURL},
	})
}

func TestDetectLinksMixed(t *testing.T) {
	line := "open https://example.com/a then internal/foo.go:12:3, done"
	checkLinks(t, line, []Link{
		urlLinkIn(t, line, "https://example.com/a"),
		fileLinkIn(t, line, "internal/foo.go:12:3", "internal/foo.go", 12, 3),
	})

	line = "https://a.com/x b.go:2 https://b.com/y c.go:3:4"
	checkLinks(t, line, []Link{
		urlLinkIn(t, line, "https://a.com/x"),
		fileLinkIn(t, line, "b.go:2", "b.go", 2, 0),
		urlLinkIn(t, line, "https://b.com/y"),
		fileLinkIn(t, line, "c.go:3:4", "c.go", 3, 4),
	})
}

func TestDetectLinksRuneColumns(t *testing.T) {
	line := "见 https://example.com 结束"
	checkLinks(t, line, []Link{
		{Start: 2, End: 21, Text: "https://example.com", Kind: LinkURL},
	})
}

func TestResolveLinkPath(t *testing.T) {
	if p, ok := ResolveLinkPath(Link{Kind: LinkURL, Text: "https://example.com"}, "/base"); ok || p != "" {
		t.Errorf("ResolveLinkPath(URL) = (%q, %v), want (\"\", false)", p, ok)
	}
	if p, ok := ResolveLinkPath(Link{Kind: LinkFile, Path: ""}, "/base"); ok || p != "" {
		t.Errorf("ResolveLinkPath(empty path) = (%q, %v), want (\"\", false)", p, ok)
	}

	rel := Link{Kind: LinkFile, Path: "src/main.go", Line: 12}
	want := filepath.Join("/base", filepath.FromSlash("src/main.go"))
	if p, ok := ResolveLinkPath(rel, "/base"); !ok || p != want {
		t.Errorf("ResolveLinkPath(relative) = (%q, %v), want (%q, true)", p, ok, want)
	}

	dot := Link{Kind: LinkFile, Path: "./a.go", Line: 5}
	want = filepath.Join("/base", filepath.FromSlash("./a.go"))
	if p, ok := ResolveLinkPath(dot, "/base"); !ok || p != want {
		t.Errorf("ResolveLinkPath(./) = (%q, %v), want (%q, true)", p, ok, want)
	}

	up := Link{Kind: LinkFile, Path: "../x/y.ts", Line: 8, Col: 9}
	want = filepath.Join("a/b", filepath.FromSlash("../x/y.ts"))
	if p, ok := ResolveLinkPath(up, "a/b"); !ok || p != want {
		t.Errorf("ResolveLinkPath(../) = (%q, %v), want (%q, true)", p, ok, want)
	}

	// Empty baseDir keeps the relative path.
	if p, ok := ResolveLinkPath(Link{Kind: LinkFile, Path: "a.go"}, ""); !ok || p != "a.go" {
		t.Errorf("ResolveLinkPath(empty base) = (%q, %v), want (\"a.go\", true)", p, ok)
	}

	// Absolute Unix path.
	absUnix := "/usr/local/../usr/x.go"
	want = filepath.Clean(filepath.FromSlash(absUnix))
	if p, ok := ResolveLinkPath(Link{Kind: LinkFile, Path: absUnix}, "ignored"); !ok || p != want {
		t.Errorf("ResolveLinkPath(unix abs) = (%q, %v), want (%q, true)", p, ok, want)
	}

	// Windows drive paths, both slash directions.
	for _, path := range []string{`C:\src\a.go`, "C:/src/a.go"} {
		want = filepath.Clean(filepath.FromSlash(path))
		if p, ok := ResolveLinkPath(Link{Kind: LinkFile, Path: path}, `D:\other`); !ok || p != want {
			t.Errorf("ResolveLinkPath(%q) = (%q, %v), want (%q, true)", path, p, ok, want)
		}
	}

	// UNC-style path is absolute.
	unc := `\\server\share\a.go`
	want = filepath.Clean(filepath.FromSlash(unc))
	if p, ok := ResolveLinkPath(Link{Kind: LinkFile, Path: unc}, `C:\base`); !ok || p != want {
		t.Errorf("ResolveLinkPath(unc) = (%q, %v), want (%q, true)", p, ok, want)
	}
}

func TestDetectLinksResultIsDeterministic(t *testing.T) {
	line := "a.go:1 b.go:2 c.go:3"
	first := DetectLinks(line)
	second := DetectLinks(line)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("DetectLinks not deterministic: %+v vs %+v", first, second)
	}
	if len(first) != 3 {
		t.Fatalf("DetectLinks(%q) returned %d links, want 3", line, len(first))
	}
}
