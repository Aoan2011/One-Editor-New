// Package term wraps the tcell screen with the small surface the editor uses.
package term

import "github.com/gdamore/tcell/v3"

// Screen is the terminal surface: a tcell screen opened in alternate-screen
// mode with mouse and bracketed paste enabled.
type Screen struct {
	scr tcell.Screen
}

// Open creates and initializes the terminal screen.
func Open() (*Screen, error) {
	scr, err := tcell.NewScreen()
	if err != nil {
		return nil, err
	}
	if err := scr.Init(); err != nil {
		return nil, err
	}
	scr.EnableMouse()
	scr.EnablePaste()
	scr.HideCursor()
	return &Screen{scr: scr}, nil
}

// Close restores the terminal.
func (s *Screen) Close() { s.scr.Fini() }

// Size reports the current terminal size in cells.
func (s *Screen) Size() (int, int) { return s.scr.Size() }

// Events is the input queue: keys, mouse, paste and resize events.
func (s *Screen) Events() <-chan tcell.Event { return s.scr.EventQ() }

// Put draws one grapheme at x, y.
func (s *Screen) Put(x, y int, ch string, st tcell.Style) { s.scr.Put(x, y, ch, st) }

// Show flushes buffered cell updates to the terminal.
func (s *Screen) Show() { s.scr.Show() }

// WriteRaw writes bytes directly to the terminal after Show, used for inline
// graphics protocol payloads that live outside the cell grid.
func (s *Screen) WriteRaw(b []byte) (int, error) {
	tty, ok := s.scr.Tty()
	if !ok || tty == nil {
		return 0, nil
	}
	return tty.Write(b)
}

// Sync repaints every cell after a resize.
func (s *Screen) Sync() { s.scr.Sync() }

// ShowCursor places the terminal cursor, or hides it when x or y is negative.
func (s *Screen) ShowCursor(x, y int) { s.scr.ShowCursor(x, y) }

// HideCursor hides the terminal cursor.
func (s *Screen) HideCursor() { s.scr.HideCursor() }
