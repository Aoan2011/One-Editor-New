package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"sync"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/search"
)

// waitPosted drains background callbacks until cond holds.
func waitPosted(t *testing.T, a *App, cond func() bool) {
	t.Helper()
	if !pump(a, 5*time.Second, cond) {
		t.Fatal("timed out waiting for posted app update")
	}
}

func typeText(a *App, text string) {
	for _, r := range text {
		a.handleKey(runeKey(string(r)))
	}
}

func TestLeaderSlashLiveGrepJumpsToMatch(t *testing.T) {
	a, root := newTestApp(t)
	if err := a.OpenPath(filepath.Join(root, "README.md")); err != nil {
		t.Fatal(err)
	}
	a.handleKey(key(tcell.KeyCtrlK, tcell.ModCtrl))
	rows := renderRows(a, 120, 34)
	if !strings.Contains(dump(rows), "Grep Workspace") {
		t.Fatalf("which-key missing grep entry\n%s", dump(rows))
	}
	a.handleKey(runeKey("/"))
	if a.palette == nil || a.palette.Kind != "grep" {
		t.Fatalf("palette = %+v", a.palette)
	}
	rows = renderRows(a, 120, 34)
	out := dump(rows)
	for _, want := range []string{"Live Grep", "Type to search across the workspace"} {
		if !strings.Contains(out, want) {
			t.Fatalf("empty grep palette missing %q\n%s", want, out)
		}
	}

	typeText(a, "greet")
	waitPosted(t, a, func() bool { return !a.searching })
	if a.palette == nil || len(a.palette.Items) != 3 {
		t.Fatalf("results = %+v", a.palette)
	}
	rows = renderRows(a, 120, 34)
	out = dump(rows)
	for _, want := range []string{"Live Grep", "3 matches", "func greet(name string) string {", "main.go:4", "main.go:3", "main.go:9"} {
		if !strings.Contains(out, want) {
			t.Fatalf("grep frame missing %q\n%s", want, out)
		}
	}

	// Enter opens main.go and lands on the first hit (line 3, "greet" at col 3).
	a.handleKey(key(tcell.KeyEnter, 0))
	if a.palette != nil {
		t.Fatal("palette should close after jumping")
	}
	tab := a.ActiveTab()
	if tab == nil || filepath.Base(tab.Buf.Doc.Path) != "main.go" {
		t.Fatalf("active tab = %+v", tab)
	}
	if line, col := a.cursorPos(); line != 2 || col != 3 {
		t.Fatalf("cursor = %d,%d, want 2,3", line, col)
	}
	if len(a.tabs) != 2 {
		t.Errorf("tabs = %d, want 2", len(a.tabs))
	}

	// Second hit is the func declaration at 0-based line 3, col 5.
	a.openGrepPalette()
	typeText(a, "greet")
	waitPosted(t, a, func() bool { return !a.searching })
	a.handleKey(key(tcell.KeyDown, 0))
	a.handleKey(key(tcell.KeyEnter, 0))
	if line, col := a.cursorPos(); line != 3 || col != 5 {
		t.Fatalf("cursor after second hit = %d,%d, want 3,5", line, col)
	}
}

func TestLiveGrepNoMatchesAndBackspaceClosesOnEmpty(t *testing.T) {
	a, root := newTestApp(t)
	_ = a.OpenPath(filepath.Join(root, "main.go"))
	a.openGrepPalette()
	typeText(a, "zzzz")
	waitPosted(t, a, func() bool { return !a.searching })
	rows := renderRows(a, 120, 34)
	if !strings.Contains(dump(rows), `No matches for "zzzz"`) {
		t.Fatalf("missing empty state\n%s", dump(rows))
	}
	if !strings.Contains(dump(rows), "0 matches") {
		t.Errorf("missing zero count\n%s", dump(rows))
	}
	for i := 0; i < 4; i++ {
		a.handleKey(key(tcell.KeyBackspace2, 0))
	}
	if a.palette == nil {
		t.Fatal("palette closed before the query was empty")
	}
	rows = renderRows(a, 120, 34)
	if !strings.Contains(dump(rows), "Type to search across the workspace") {
		t.Fatalf("empty query should show the hint\n%s", dump(rows))
	}
	a.handleKey(key(tcell.KeyBackspace2, 0))
	if a.palette != nil {
		t.Fatal("backspace on an empty grep query should close the palette")
	}
}

func TestLiveGrepSmartCaseAndStaleResultsDropped(t *testing.T) {
	a, root := newTestApp(t)
	_ = a.OpenPath(filepath.Join(root, "main.go"))
	a.openGrepPalette()
	// Type a broad query and narrow it before any posted update is drained.
	typeText(a, "g")
	typeText(a, "reet")
	waitPosted(t, a, func() bool { return !a.searching })
	if a.palette == nil || len(a.palette.Items) != 3 {
		t.Fatalf("results = %+v", a.palette)
	}
	for _, it := range a.palette.Items {
		if !strings.Contains(strings.ToLower(it.Label), "greet") {
			t.Errorf("stale result leaked into narrowed query: %q", it.Label)
		}
		if !strings.HasPrefix(it.Detail, "main.go:") {
			t.Errorf("detail = %q", it.Detail)
		}
	}

	// Clearing and typing an upper-case query switches to case-sensitive.
	for i := 0; i < 5; i++ {
		a.handleKey(key(tcell.KeyBackspace2, 0))
	}
	typeText(a, "Greet")
	waitPosted(t, a, func() bool { return !a.searching })
	if a.palette == nil || len(a.palette.Items) != 0 {
		t.Fatalf("case-sensitive query should have no hits: %+v", a.palette)
	}
	rows := renderRows(a, 120, 34)
	if !strings.Contains(dump(rows), `No matches for "Greet"`) {
		t.Fatalf("missing no-match state for smart-case query\n%s", dump(rows))
	}
}

func TestLiveGrepUsesInjectedSearchAndJumps(t *testing.T) {
	a, root := newTestApp(t)
	_ = a.OpenPath(filepath.Join(root, "README.md"))
	var mu sync.Mutex
	type call struct {
		root, query string
		max         int
	}
	var calls []call
	a.searchFn = func(r, q string, max int) []search.Match {
		mu.Lock()
		calls = append(calls, call{r, q, max})
		mu.Unlock()
		return []search.Match{
			{Path: "internal/util.go", Line: 3, Col: 6, Text: "type Point struct {", Positions: []int{5}},
		}
	}
	a.openGrepPalette()
	typeText(a, "Point")
	waitPosted(t, a, func() bool { return !a.searching })
	mu.Lock()
	defer mu.Unlock()
	found := false
	for _, c := range calls {
		if c.root != a.root || c.max != grepLimit {
			t.Fatalf("searchFn called with (%q, %d), want root %q and limit %d", c.root, c.max, a.root, grepLimit)
		}
		if c.query == "Point" {
			found = true
		}
	}
	if !found {
		t.Fatalf("final query never reached searchFn: %+v", calls)
	}
	if len(a.palette.Items) != 1 {
		t.Fatalf("items = %+v", a.palette.Items)
	}
	it := a.palette.Items[0]
	if it.Detail != "internal/util.go:3" || it.Label != "type Point struct {" || len(it.Positions) != 1 || it.Positions[0] != 5 {
		t.Fatalf("item = %+v", it)
	}
	rows := renderRows(a, 120, 34)
	for _, want := range []string{"type Point struct {", "internal/util.go:3", "1 matches"} {
		if !strings.Contains(dump(rows), want) {
			t.Fatalf("frame missing %q\n%s", want, dump(rows))
		}
	}
	a.handleKey(key(tcell.KeyEnter, 0))
	tab := a.ActiveTab()
	if tab == nil || !strings.HasSuffix(tab.Buf.Doc.Path, "util.go") {
		t.Fatalf("active tab = %+v", tab)
	}
	if line, col := a.cursorPos(); line != 2 || col != 5 {
		t.Fatalf("cursor = %d,%d, want 2,5", line, col)
	}
}

func TestGrepPaletteEscapeInvalidatesInFlightSearch(t *testing.T) {
	a, root := newTestApp(t)
	_ = a.OpenPath(filepath.Join(root, "main.go"))
	release := make(chan struct{})
	started := make(chan struct{})
	var once sync.Once
	a.searchFn = func(r, q string, max int) []search.Match {
		once.Do(func() { close(started) })
		<-release
		return []search.Match{{Path: "main.go", Line: 1, Col: 1, Text: "late result"}}
	}
	a.openGrepPalette()
	typeText(a, "late")
	<-started
	a.handleKey(key(tcell.KeyEscape, 0))
	if a.palette != nil {
		t.Fatal("Escape should close the palette")
	}
	close(release)
	a.openGrepPalette() // fresh palette with a new generation
	// Drain any stale callbacks: they must not populate the new palette.
	deadline := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(deadline) {
		select {
		case fn := <-a.updates:
			fn()
		case <-time.After(5 * time.Millisecond):
		}
	}
	if len(a.palette.Items) != 0 {
		t.Fatalf("stale result populated the new palette: %+v", a.palette.Items)
	}
	if a.searching {
		t.Error("new palette should not be marked searching before typing")
	}
}
