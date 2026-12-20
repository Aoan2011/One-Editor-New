package ui

import (
	"strings"
	"testing"
)

func TestDisplayWidth(t *testing.T) {
	tests := []struct {
		name     string
		line     string
		tabW     int
		startCol int
		want     int
	}{
		{"empty", "", 4, 0, 0},
		{"ascii", "abc", 4, 0, 3},
		{"wide cjk", "你好", 4, 0, 4},
		{"mixed", "a好b", 4, 0, 4},
		{"tab from zero", "\t", 4, 0, 4},
		{"tab from one", "\t", 4, 1, 3},
		{"tab from three", "\t", 4, 3, 1},
		{"tab from four", "\t", 4, 4, 4},
		{"tab advances to stop", "a\tb", 4, 0, 5},
		{"tab respects start column", "a\tb", 4, 3, 6},
		{"tab width two", "a\tb", 2, 0, 3},
		{"tab width default when zero", "a\tb", 0, 0, 5},
		{"tab width default when negative", "\t", -3, 0, 4},
		{"consecutive tabs", "a\t\tb", 4, 0, 9},
		{"wide before tab", "你\tb", 4, 0, 5},
		{"combining mark has zero width", "e\u0301x", 4, 0, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DisplayWidth(tt.line, tt.tabW, tt.startCol); got != tt.want {
				t.Fatalf("DisplayWidth(%q, %d, %d) = %d, want %d", tt.line, tt.tabW, tt.startCol, got, tt.want)
			}
		})
	}
}

func TestDisplayWidthMatchesWrapSegmentCol(t *testing.T) {
	line := "a\tb你c"
	segs := WrapLine(line, 3, 4, "word")
	rs := []rune(line)
	for _, seg := range segs {
		got := DisplayWidth(string(rs[seg.Start:seg.End]), 4, 0)
		if got != seg.Col {
			t.Fatalf("segment %+v Col=%d, DisplayWidth=%d", seg, seg.Col, got)
		}
	}
}

func TestWrapLine(t *testing.T) {
	tests := []struct {
		name  string
		line  string
		width int
		tabW  int
		mode  string
		want  []WrapSegment
	}{
		{
			name:  "empty line word",
			line:  "",
			width: 10,
			mode:  "word",
			want:  []WrapSegment{{Start: 0, End: 0, Col: 0}},
		},
		{
			name:  "empty line character",
			line:  "",
			width: 10,
			mode:  "character",
			want:  []WrapSegment{{Start: 0, End: 0, Col: 0}},
		},
		{
			name:  "short line fits",
			line:  "hello",
			width: 10,
			mode:  "word",
			want:  []WrapSegment{{Start: 0, End: 5, Col: 5}},
		},
		{
			name:  "short line character",
			line:  "hello",
			width: 10,
			mode:  "character",
			want:  []WrapSegment{{Start: 0, End: 5, Col: 5}},
		},
		{
			name:  "character mode splits strictly",
			line:  "abcdef",
			width: 3,
			mode:  "character",
			want: []WrapSegment{
				{Start: 0, End: 3, Col: 3},
				{Start: 3, End: 6, Col: 3},
			},
		},
		{
			name:  "character mode may start row with space",
			line:  "ab cd",
			width: 2,
			mode:  "character",
			want: []WrapSegment{
				{Start: 0, End: 2, Col: 2},
				{Start: 2, End: 4, Col: 2},
				{Start: 4, End: 5, Col: 1},
			},
		},
		{
			name:  "word mode space fits at edge",
			line:  "hello world",
			width: 6,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 6, Col: 6},
				{Start: 6, End: 11, Col: 5},
			},
		},
		{
			name:  "word mode space stays on full row",
			line:  "hello world",
			width: 5,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 6, Col: 6},
				{Start: 6, End: 11, Col: 5},
			},
		},
		{
			name:  "word mode multiple spaces",
			line:  "foo bar baz",
			width: 8,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 8, Col: 8},
				{Start: 8, End: 11, Col: 3},
			},
		},
		{
			name:  "word mode default for empty mode",
			line:  "hello world",
			width: 6,
			mode:  "",
			want: []WrapSegment{
				{Start: 0, End: 6, Col: 6},
				{Start: 6, End: 11, Col: 5},
			},
		},
		{
			name:  "word mode default for unknown mode",
			line:  "abc def",
			width: 4,
			mode:  "whatever",
			want: []WrapSegment{
				{Start: 0, End: 4, Col: 4},
				{Start: 4, End: 7, Col: 3},
			},
		},
		{
			name:  "long token breaks at overflow",
			line:  "abcdefgh",
			width: 3,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 3, Col: 3},
				{Start: 3, End: 6, Col: 3},
				{Start: 6, End: 8, Col: 2},
			},
		},
		{
			name:  "long token after short word",
			line:  "a bcdefg",
			width: 4,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 2, Col: 2},
				{Start: 2, End: 6, Col: 4},
				{Start: 6, End: 8, Col: 2},
			},
		},
		{
			name:  "break after comma",
			line:  "foo,bar;baz",
			width: 4,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 4, Col: 4},
				{Start: 4, End: 8, Col: 4},
				{Start: 8, End: 11, Col: 3},
			},
		},
		{
			name:  "break after period",
			line:  "ab.cd",
			width: 3,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 3, Col: 3},
				{Start: 3, End: 5, Col: 2},
			},
		},
		{
			name:  "break before opening paren",
			line:  "abc(def",
			width: 5,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 3, Col: 3},
				{Start: 3, End: 7, Col: 4},
			},
		},
		{
			name:  "break before opening bracket",
			line:  "abc[def",
			width: 5,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 3, Col: 3},
				{Start: 3, End: 7, Col: 4},
			},
		},
		{
			name:  "break before opening brace",
			line:  "abc{def",
			width: 5,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 3, Col: 3},
				{Start: 3, End: 7, Col: 4},
			},
		},
		{
			name:  "break after closing paren",
			line:  "foo(bar)baz",
			width: 8,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 8, Col: 8},
				{Start: 8, End: 11, Col: 3},
			},
		},
		{
			name:  "break after slash",
			line:  "aa/bbb",
			width: 4,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 3, Col: 3},
				{Start: 3, End: 6, Col: 3},
			},
		},
		{
			name:  "break after pipe",
			line:  "aa|bbb",
			width: 4,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 3, Col: 3},
				{Start: 3, End: 6, Col: 3},
			},
		},
		{
			name:  "break after ampersand",
			line:  "aa&bbb",
			width: 4,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 3, Col: 3},
				{Start: 3, End: 6, Col: 3},
			},
		},
		{
			name:  "break after question mark",
			line:  "aa?bbb",
			width: 4,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 3, Col: 3},
				{Start: 3, End: 6, Col: 3},
			},
		},
		{
			name:  "break after closing square bracket",
			line:  "aa]bbb",
			width: 4,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 3, Col: 3},
				{Start: 3, End: 6, Col: 3},
			},
		},
		{
			name:  "break after closing brace",
			line:  "aa}bbb",
			width: 4,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 3, Col: 3},
				{Start: 3, End: 6, Col: 3},
			},
		},
		{
			name:  "wide cjk even width",
			line:  "你好世界",
			width: 4,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 2, Col: 4},
				{Start: 2, End: 4, Col: 4},
			},
		},
		{
			name:  "wide cjk odd width",
			line:  "你好世界",
			width: 3,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 1, Col: 2},
				{Start: 1, End: 2, Col: 2},
				{Start: 2, End: 3, Col: 2},
				{Start: 3, End: 4, Col: 2},
			},
		},
		{
			name:  "wide cjk character mode odd width",
			line:  "你好",
			width: 3,
			mode:  "character",
			want: []WrapSegment{
				{Start: 0, End: 1, Col: 2},
				{Start: 1, End: 2, Col: 2},
			},
		},
		{
			name:  "wide rune wider than width gets own row",
			line:  "你a",
			width: 1,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 1, Col: 2},
				{Start: 1, End: 2, Col: 1},
			},
		},
		{
			name:  "wide rune with ascii breaks beside wide rune",
			line:  "a中b",
			width: 2,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 1, Col: 1},
				{Start: 1, End: 2, Col: 2},
				{Start: 2, End: 3, Col: 1},
			},
		},
		{
			name:  "mixed wide and ascii prefers break beside wide rune",
			line:  "中文abc",
			width: 5,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 2, Col: 4},
				{Start: 2, End: 5, Col: 3},
			},
		},
		{
			name:  "tab fits on single row",
			line:  "a\tb",
			width: 8,
			tabW:  4,
			mode:  "word",
			want:  []WrapSegment{{Start: 0, End: 3, Col: 5}},
		},
		{
			name:  "tab at column zero",
			line:  "\tx",
			width: 4,
			tabW:  4,
			mode:  "character",
			want: []WrapSegment{
				{Start: 0, End: 1, Col: 4},
				{Start: 1, End: 2, Col: 1},
			},
		},
		{
			name:  "tab stops from column zero each row",
			line:  "ab\tcd",
			width: 5,
			tabW:  4,
			mode:  "character",
			want: []WrapSegment{
				{Start: 0, End: 4, Col: 5},
				{Start: 4, End: 5, Col: 1},
			},
		},
		{
			name:  "tab width zero defaults to four",
			line:  "\tx",
			width: 4,
			tabW:  0,
			mode:  "character",
			want: []WrapSegment{
				{Start: 0, End: 1, Col: 4},
				{Start: 1, End: 2, Col: 1},
			},
		},
		{
			name:  "tab width negative defaults to four",
			line:  "a\tb",
			width: 8,
			tabW:  -2,
			mode:  "word",
			want:  []WrapSegment{{Start: 0, End: 3, Col: 5}},
		},
		{
			name:  "zero width treated as one",
			line:  "abc",
			width: 0,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 1, Col: 1},
				{Start: 1, End: 2, Col: 1},
				{Start: 2, End: 3, Col: 1},
			},
		},
		{
			name:  "negative width treated as one",
			line:  "ab",
			width: -5,
			mode:  "character",
			want: []WrapSegment{
				{Start: 0, End: 1, Col: 1},
				{Start: 1, End: 2, Col: 1},
			},
		},
		{
			name:  "leading space is not a preferred break",
			line:  " ab",
			width: 2,
			mode:  "word",
			want: []WrapSegment{
				{Start: 0, End: 2, Col: 2},
				{Start: 2, End: 3, Col: 1},
			},
		},
		{
			name:  "single space",
			line:  " ",
			width: 1,
			mode:  "word",
			want:  []WrapSegment{{Start: 0, End: 1, Col: 1}},
		},
		{
			name:  "combining mark stays with row",
			line:  "e\u0301x",
			width: 1,
			mode:  "character",
			want: []WrapSegment{
				{Start: 0, End: 2, Col: 1},
				{Start: 2, End: 3, Col: 1},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := WrapLine(tt.line, tt.width, tt.tabW, tt.mode)
			if len(got) != len(tt.want) {
				t.Fatalf("WrapLine(%q, %d, %d, %q) = %+v, want %+v", tt.line, tt.width, tt.tabW, tt.mode, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("WrapLine(%q, %d, %d, %q) = %+v, want %+v", tt.line, tt.width, tt.tabW, tt.mode, got, tt.want)
				}
			}
		})
	}
}

func TestWrapLineInvariants(t *testing.T) {
	lines := []string{
		"",
		" ",
		"a",
		"hello world",
		"hello  world",
		"abcdefghij",
		"foo,bar;baz/qux|quux&corge?grault",
		"abc(def)[ghi]{jkl}",
		"你好世界",
		"a中b文c",
		"中文abcdef",
		"a\tb\tc",
		"\t\tx",
		"  leading and trailing  ",
		"mixed 中\ttext, with (stuff) 和 more.",
	}
	modes := []string{"word", "character", ""}
	widths := []int{-1, 1, 2, 3, 4, 5, 7, 10, 80}
	tabWs := []int{-1, 0, 2, 4, 8}

	for _, line := range lines {
		rs := []rune(line)
		for _, mode := range modes {
			for _, width := range widths {
				for _, tabW := range tabWs {
					segs := WrapLine(line, width, tabW, mode)
					if len(segs) == 0 {
						t.Fatalf("WrapLine(%q, %d, %d, %q) returned no segments", line, width, tabW, mode)
					}
					if len(rs) == 0 {
						if len(segs) != 1 || segs[0] != (WrapSegment{0, 0, 0}) {
							t.Fatalf("WrapLine empty line = %+v, want single zero segment", segs)
						}
						continue
					}
					if segs[0].Start != 0 {
						t.Fatalf("WrapLine(%q) first Start=%d, want 0", line, segs[0].Start)
					}
					if segs[len(segs)-1].End != len(rs) {
						t.Fatalf("WrapLine(%q) last End=%d, want %d", line, segs[len(segs)-1].End, len(rs))
					}
					for i, seg := range segs {
						if seg.Start >= seg.End {
							t.Fatalf("WrapLine(%q, %d, %d, %q) segment %d is empty or inverted: %+v", line, width, tabW, mode, i, seg)
						}
						if i > 0 && seg.Start != segs[i-1].End {
							t.Fatalf("WrapLine(%q) gap/overlap between %+v and %+v", line, segs[i-1], seg)
						}
						wantCol := DisplayWidth(string(rs[seg.Start:seg.End]), tabW, 0)
						if seg.Col != wantCol {
							t.Fatalf("WrapLine(%q, %d, %d, %q) segment %d Col=%d, want %d", line, width, tabW, mode, i, seg.Col, wantCol)
						}
					}
					// Tabs restart on every row, so DisplayWidth segment equality above
					// also checks that Col was measured from column 0.
				}
			}
		}
	}
}

func TestWrapLineWidthBound(t *testing.T) {
	lines := []string{
		"hello world this is a test",
		"abcdefghijklmnop",
		"foo,bar;baz/qux|quux&corge?grault",
		"abc(def)[ghi]{jkl}",
		"你好世界",
		"a中b文c",
	}
	effWidth := func(w int) int {
		if w <= 0 {
			return 1
		}
		return w
	}
	for _, line := range lines {
		rs := []rune(line)
		for _, width := range []int{1, 2, 3, 4, 5, 6, 8} {
			for _, mode := range []string{"word", "character"} {
				segs := WrapLine(line, width, 4, mode)
				w := effWidth(width)
				for i, seg := range segs {
					if mode == "character" {
						// Character mode is strict except for a single rune wider
						// than the whole row (wide rune with width 1).
						if seg.End-seg.Start > 1 && seg.Col > w {
							t.Fatalf("character WrapLine(%q, %d) segment %+v exceeds width", line, width, seg)
						}
						continue
					}
					if seg.Col <= w {
						continue
					}
					// Word mode may exceed only for a single wide rune or a
					// trailing space kept at the row edge.
					s := string(rs[seg.Start:seg.End])
					last := []rune(s)[len([]rune(s))-1]
					if len([]rune(s)) == 1 && isWideRune(last) {
						continue
					}
					if strings.HasSuffix(s, " ") && seg.Col <= w+1 {
						continue
					}
					t.Fatalf("word WrapLine(%q, %d) segment %d %q (Col=%d) exceeds width", line, width, i, s, seg.Col)
				}
			}
		}
	}
}

func TestWrapRowOf(t *testing.T) {
	three := []WrapSegment{
		{Start: 0, End: 3, Col: 3},
		{Start: 3, End: 6, Col: 3},
		{Start: 6, End: 9, Col: 3},
	}
	wrapped := WrapLine("hello world", 5, 4, "word") // "hello " / "world"
	if len(wrapped) != 2 || wrapped[0] != (WrapSegment{0, 6, 6}) || wrapped[1] != (WrapSegment{6, 11, 5}) {
		t.Fatalf("unexpected segments for hello world: %+v", wrapped)
	}
	empty := WrapLine("", 10, 4, "word")

	tests := []struct {
		name string
		segs []WrapSegment
		col  int
		want int
	}{
		{"nil segments", nil, 5, 0},
		{"empty slice", []WrapSegment{}, 0, 0},
		{"empty line col zero", empty, 0, 0},
		{"empty line beyond", empty, 7, 0},
		{"negative col clamps to zero", three, -3, 0},
		{"three row zero", three, 0, 0},
		{"three row first interior", three, 1, 0},
		{"three boundary 3 belongs to first", three, 3, 0},
		{"three second interior", three, 4, 1},
		{"three boundary 6 belongs to second", three, 6, 1},
		{"three third interior", three, 8, 2},
		{"three end belongs to last", three, 9, 2},
		{"three beyond end clamps to last", three, 10, 2},
		{"three far beyond clamps to last", three, 100, 2},
		{"wrapped zero", wrapped, 0, 0},
		{"wrapped inside first", wrapped, 5, 0},
		{"wrapped boundary after first non-empty", wrapped, 6, 0},
		{"wrapped first col of second", wrapped, 7, 1},
		{"wrapped last col", wrapped, 10, 1},
		{"wrapped end belongs to last", wrapped, 11, 1},
		{"wrapped beyond clamps to last", wrapped, 20, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WrapRowOf(tt.segs, tt.col); got != tt.want {
				t.Fatalf("WrapRowOf(%+v, %d) = %d, want %d", tt.segs, tt.col, got, tt.want)
			}
		})
	}
}

func TestWrapRowOfCoversEveryRune(t *testing.T) {
	lines := []string{
		"",
		"a",
		"hello world",
		"hello  world",
		"abcdefghij",
		"foo,bar;baz",
		"abc(def)",
		"你好世界",
		"a中b文c",
		"a\tb\tc",
	}
	for _, line := range lines {
		rs := []rune(line)
		for _, mode := range []string{"word", "character"} {
			for _, width := range []int{1, 2, 3, 4, 5, 8} {
				segs := WrapLine(line, width, 4, mode)
				for col := 0; col < len(rs); col++ {
					row := WrapRowOf(segs, col)
					if row < 0 || row >= len(segs) {
						t.Fatalf("WrapRowOf(%q, %d, %s) col %d returned %d", line, width, mode, col, row)
					}
					seg := segs[row]
					// A boundary col belongs to the previous non-empty segment.
					inSegment := col >= seg.Start && col < seg.End
					atSegmentEnd := col == seg.End && seg.End > seg.Start
					if !inSegment && !atSegmentEnd {
						t.Fatalf("row %d (%+v) does not own col %d for %q width %d mode %s", row, seg, col, line, width, mode)
					}
				}
				if len(segs) > 0 && len(rs) > 0 {
					last := len(segs) - 1
					if got := WrapRowOf(segs, len(rs)); got != last {
						t.Fatalf("end col of %q width %d mode %s -> row %d, want %d", line, width, mode, got, last)
					}
				}
			}
		}
	}
}
