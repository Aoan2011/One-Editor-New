package app

import "github.com/gdamore/tcell/v3"

// diffState is expanded by the diff view; the placeholder keeps Tab.Diff and
// changesViewVisible compiling while the batch is built incrementally.
type diffState struct{}

// scrollMark is one git change mark drawn on the editor scrollbar.
type scrollMark struct {
	Y     int
	Line  int
	Style tcell.Style
}
