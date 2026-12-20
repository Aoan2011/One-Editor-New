package editor

import (
	"reflect"
	"testing"
)

func hit(col, depth int) BracketHit {
	return BracketHit{Col: col, Depth: depth}
}

func checkBracketLine(t *testing.T, lines []string, li int, want []BracketHit) {
	t.Helper()
	got := ColorizeBrackets(lines)
	if len(got) != len(lines) {
		t.Fatalf("ColorizeBrackets(%q) returned %d lines, want %d", lines, len(got), len(lines))
	}
	if !reflect.DeepEqual(got[li], want) {
		t.Errorf("ColorizeBrackets(%q)[%d] = %+v, want %+v", lines, li, got[li], want)
	}
}

func TestColorizeBracketsNested(t *testing.T) {
	lines := []string{"([{}])"}
	checkBracketLine(t, lines, 0, []BracketHit{
		hit(0, 0), hit(1, 1), hit(2, 2), hit(3, 2), hit(4, 1), hit(5, 0),
	})
}

func TestColorizeBracketsSequential(t *testing.T) {
	lines := []string{"()()"}
	checkBracketLine(t, lines, 0, []BracketHit{
		hit(0, 0), hit(1, 0), hit(2, 0), hit(3, 0),
	})

	lines = []string{"[]{}"}
	checkBracketLine(t, lines, 0, []BracketHit{
		hit(0, 0), hit(1, 0), hit(2, 0), hit(3, 0),
	})
}

func TestColorizeBracketsAcrossLines(t *testing.T) {
	lines := []string{
		"func f() {",
		"  if (x) {",
		"  }",
		"}",
	}
	got := ColorizeBrackets(lines)
	want := [][]BracketHit{
		{hit(6, 0), hit(7, 0), hit(9, 0)},
		{hit(5, 1), hit(7, 1), hit(9, 1)},
		{hit(2, 1)},
		{hit(0, 0)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ColorizeBrackets = %+v, want %+v", got, want)
	}
}

func TestColorizeBracketsMismatched(t *testing.T) {
	// "([)]": ')' skips '[' to match '(' (depth 0), discarding '['; the
	// following ']' has no opener left, so its depth is len(stack) = 0.
	lines := []string{"([)]"}
	checkBracketLine(t, lines, 0, []BracketHit{
		hit(0, 0), hit(1, 1), hit(2, 0), hit(3, 0),
	})

	// "{[(}]}": '}' skips '(' and '[' to match '{' (depth 0), discarding
	// both; the remaining ']' and '}' have no openers left.
	lines = []string{"{[(}]}"}
	checkBracketLine(t, lines, 0, []BracketHit{
		hit(0, 0), hit(1, 1), hit(2, 2), hit(3, 0), hit(4, 0), hit(5, 0),
	})
}

func TestColorizeBracketsUnbalanced(t *testing.T) {
	lines := []string{") a ("}
	checkBracketLine(t, lines, 0, []BracketHit{
		hit(0, 0), hit(4, 0),
	})

	// Unmatched openers keep the depth they had when pushed.
	lines = []string{"([{"}
	checkBracketLine(t, lines, 0, []BracketHit{
		hit(0, 0), hit(1, 1), hit(2, 2),
	})

	// Unmatched closer with a non-matching stack gets depth min(len(stack), 7).
	lines = []string{"((]"}
	checkBracketLine(t, lines, 0, []BracketHit{
		hit(0, 0), hit(1, 1), hit(2, 2),
	})
}

func TestColorizeBracketsDepthModuloEight(t *testing.T) {
	lines := []string{"((((((((()))))))))"}
	want := []BracketHit{
		hit(0, 0), hit(1, 1), hit(2, 2), hit(3, 3), hit(4, 4),
		hit(5, 5), hit(6, 6), hit(7, 7), hit(8, 0),
		hit(9, 0), hit(10, 7), hit(11, 6), hit(12, 5), hit(13, 4),
		hit(14, 3), hit(15, 2), hit(16, 1), hit(17, 0),
	}
	checkBracketLine(t, lines, 0, want)
}

func TestColorizeBracketsEmptyAndPlainLines(t *testing.T) {
	if got := ColorizeBrackets(nil); got != nil {
		t.Errorf("ColorizeBrackets(nil) = %+v, want nil", got)
	}
	if got := ColorizeBrackets([]string{}); len(got) != 0 {
		t.Errorf("ColorizeBrackets(empty) has len %d, want 0", len(got))
	}

	lines := []string{"plain text", "", "  "}
	got := ColorizeBrackets(lines)
	if len(got) != len(lines) {
		t.Fatalf("len = %d, want %d", len(got), len(lines))
	}
	for i := range got {
		if got[i] != nil {
			t.Errorf("line %d without brackets = %+v, want nil", i, got[i])
		}
	}
}

func TestColorizeBracketsRuneColumnsAndOrder(t *testing.T) {
	// CJK prefix: bracket columns are rune columns, sorted ascending.
	lines := []string{"中(]"}
	checkBracketLine(t, lines, 0, []BracketHit{
		hit(1, 0), hit(2, 1),
	})
}
