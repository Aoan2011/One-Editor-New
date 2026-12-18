// Package ui holds the cell canvas the editor paints into before a frame is
// flushed to the terminal.
package ui

import (
	"strings"

	"github.com/clipperhouse/displaywidth"
	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/term"
)

// Cell is one screen cell. Cont marks the trailing half of a wide grapheme.
type Cell struct {
	Ch    string
	Style tcell.Style
	Cont  bool
}

// Canvas is an in-memory grid of cells. Views draw into it; Flush copies the
// result to the terminal. Tests inspect the canvas directly.
type Canvas struct {
	W, H  int
	Cells []Cell
}

// NewCanvas allocates a canvas of width w and height h.
func NewCanvas(w, h int) *Canvas {
	c := &Canvas{}
	c.Resize(w, h)
	return c
}

// Resize reshapes the canvas, keeping nothing from the previous frame.
func (c *Canvas) Resize(w, h int) {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	c.W, c.H = w, h
	c.Cells = make([]Cell, w*h)
}

// Fill paints a rectangle with spaces in style st.
func (c *Canvas) Fill(x, y, w, h int, st tcell.Style) {
	c.fillRect(x, y, w, h, " ", st)
}

func (c *Canvas) fillRect(x, y, w, h int, ch string, st tcell.Style) {
	x0, y0 := max(x, 0), max(y, 0)
	x1, y1 := min(x+w, c.W), min(y+h, c.H)
	for yy := y0; yy < y1; yy++ {
		row := yy * c.W
		for xx := x0; xx < x1; xx++ {
			c.Cells[row+xx] = Cell{Ch: ch, Style: st}
		}
	}
}

// Set places one grapheme at x, y, marking the trailing cell when it is wide.
func (c *Canvas) Set(x, y int, g string, st tcell.Style) {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return
	}
	if g == "" {
		g = " "
	}
	w := displaywidth.String(g)
	if w < 1 {
		w = 1
	}
	i := y*c.W + x
	c.Cells[i] = Cell{Ch: g, Style: st}
	if w == 2 && x+1 < c.W {
		c.Cells[i+1] = Cell{Ch: " ", Style: st, Cont: true}
	}
}

// Put draws text starting at x, y and stops before x+maxW. It returns the
// column after the last grapheme drawn. Newlines and tabs render as spaces.
func (c *Canvas) Put(x, y, maxW int, text string, st tcell.Style) int {
	if maxW <= 0 || y < 0 || y >= c.H {
		return x
	}
	end := x + maxW
	cur := x
	it := displaywidth.StringGraphemes(text)
	for it.Next() {
		g := it.Value()
		w := it.Width()
		if w == 0 {
			continue
		}
		if strings.ContainsAny(g, "\n\r\t") {
			g, w = " ", 1
		}
		if cur+w > end {
			break
		}
		if cur >= 0 && cur+w <= c.W {
			if cur+w > end {
				break
			}
			c.Set(cur, y, g, st)
		}
		cur += w
	}
	return cur
}

// Text is Put for callers that do not need the returned column, truncated to
// maxW with an ellipsis when it does not fit.
func (c *Canvas) Text(x, y, maxW int, text string, st tcell.Style) int {
	if maxW <= 0 {
		return 0
	}
	if displaywidth.String(text) > maxW {
		text = Fit(text, maxW)
	}
	c.Put(x, y, maxW, text, st)
	return displaywidth.String(text)
}

// PutRight draws text so that it ends at column right (exclusive) and returns
// the column where it starts.
func (c *Canvas) PutRight(y, right int, text string, st tcell.Style) int {
	w := displaywidth.String(text)
	x := right - w
	if x < 0 {
		return 0
	}
	c.Put(x, y, w, text, st)
	return x
}

// FillCh paints a rectangle repeating a single glyph.
func (c *Canvas) FillCh(x, y, w, h int, ch string, st tcell.Style) {
	c.fillRect(x, y, w, h, ch, st)
}

// Box draws a rounded border around the rectangle.
func (c *Canvas) Box(x, y, w, h int, st tcell.Style) {
	if w < 2 || h < 2 {
		return
	}
	for xx := x + 1; xx < x+w-1; xx++ {
		c.Set(xx, y, "─", st)
		c.Set(xx, y+h-1, "─", st)
	}
	for yy := y + 1; yy < y+h-1; yy++ {
		c.Set(x, yy, "│", st)
		c.Set(x+w-1, yy, "│", st)
	}
	c.Set(x, y, "╭", st)
	c.Set(x+w-1, y, "╮", st)
	c.Set(x, y+h-1, "╰", st)
	c.Set(x+w-1, y+h-1, "╯", st)
}

// Flush copies the canvas into the terminal screen.
func (c *Canvas) Flush(s *term.Screen) {
	for y := 0; y < c.H; y++ {
		row := y * c.W
		for x := 0; x < c.W; x++ {
			cell := c.Cells[row+x]
			if cell.Cont {
				continue
			}
			ch := cell.Ch
			if ch == "" {
				ch = " "
			}
			s.Put(x, y, ch, cell.Style)
		}
	}
}

// RowText returns the plain text of one canvas row, for tests and debugging.
func (c *Canvas) RowText(y int) string {
	if y < 0 || y >= c.H {
		return ""
	}
	var b strings.Builder
	row := y * c.W
	for x := 0; x < c.W; x++ {
		cell := c.Cells[row+x]
		if cell.Cont {
			continue
		}
		if cell.Ch == "" {
			b.WriteByte(' ')
		} else {
			b.WriteString(cell.Ch)
		}
	}
	return b.String()
}

// Fit truncates text to width cells, appending an ellipsis when cut.
func Fit(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if displaywidth.String(text) <= width {
		return text
	}
	if width == 1 {
		return "…"
	}
	var b strings.Builder
	used := 0
	it := displaywidth.StringGraphemes(text)
	for it.Next() {
		g := it.Value()
		w := it.Width()
		if used+w > width-1 {
			break
		}
		b.WriteString(g)
		used += w
	}
	b.WriteString("…")
	return b.String()
}

// Width is the display width of text in terminal cells.
func Width(text string) int { return displaywidth.String(text) }
