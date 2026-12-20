package quickinput

// Input is a single-line prompt model matching the app's input box: Text is
// stored as runes and Cursor is a rune index in [0, len(Text)].
//
// Host key mapping (see app.handleInputKey): Left/Right/Home/End move the
// cursor, Backspace/Delete edit around it, Ctrl+U calls Clear, Ctrl+A calls
// Home, Ctrl+E calls End and rune keys call Insert.
type Input struct {
	Title  string
	Text   []rune
	Cursor int
}

// NewInput creates an input pre-filled with initial and the cursor at the end.
func NewInput(title, initial string) *Input {
	text := []rune(initial)
	return &Input{Title: title, Text: text, Cursor: len(text)}
}

// Insert inserts s at Cursor and advances Cursor past the inserted runes.
// Empty strings are ignored.
func (in *Input) Insert(s string) {
	r := []rune(s)
	if len(r) == 0 {
		return
	}
	in.clampCursor()
	out := make([]rune, 0, len(in.Text)+len(r))
	out = append(out, in.Text[:in.Cursor]...)
	out = append(out, r...)
	out = append(out, in.Text[in.Cursor:]...)
	in.Text = out
	in.Cursor += len(r)
}

// Backspace deletes the rune before Cursor and moves Cursor left. It reports
// false when Cursor is already at the start.
func (in *Input) Backspace() bool {
	in.clampCursor()
	if in.Cursor == 0 {
		return false
	}
	in.Text = append(in.Text[:in.Cursor-1], in.Text[in.Cursor:]...)
	in.Cursor--
	return true
}

// Delete removes the rune at Cursor. It reports false when Cursor is already
// at the end.
func (in *Input) Delete() bool {
	in.clampCursor()
	if in.Cursor >= len(in.Text) {
		return false
	}
	in.Text = append(in.Text[:in.Cursor], in.Text[in.Cursor+1:]...)
	return true
}

// Left moves Cursor one rune left. It reports false at the start.
func (in *Input) Left() bool {
	in.clampCursor()
	if in.Cursor == 0 {
		return false
	}
	in.Cursor--
	return true
}

// Right moves Cursor one rune right. It reports false at the end.
func (in *Input) Right() bool {
	in.clampCursor()
	if in.Cursor >= len(in.Text) {
		return false
	}
	in.Cursor++
	return true
}

// Home moves Cursor to the start (Home / Ctrl+A).
func (in *Input) Home() {
	in.Cursor = 0
}

// End moves Cursor past the last rune (End / Ctrl+E).
func (in *Input) End() {
	in.Cursor = len(in.Text)
}

// Clear wipes the text and resets Cursor (Ctrl+U).
func (in *Input) Clear() {
	in.Text = nil
	in.Cursor = 0
}

// String returns the current text.
func (in *Input) String() string {
	return string(in.Text)
}

// clampCursor keeps Cursor within [0, len(Text)] without touching the text.
func (in *Input) clampCursor() {
	if in.Cursor < 0 {
		in.Cursor = 0
	}
	if in.Cursor > len(in.Text) {
		in.Cursor = len(in.Text)
	}
}
