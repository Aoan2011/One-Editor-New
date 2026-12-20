package app

import (
	"github.com/eugenioenko/xterm-go"
	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/terminal"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// drawTerminalPanel paints the Terminal panel body: a vertical tab bar on the
// left edge, the active terminal's viewport with theme-mapped ANSI colours,
// cursor block, selection highlight and a scrollbar column in the normal
// buffer.
func (a *App) drawTerminalPanel(c *ui.Canvas, r Rect) {
	th := a.th
	a.geom.termTabRects = a.geom.termTabRects[:0]
	a.geom.termScrollRect = Rect{}
	a.geom.termCols, a.geom.termRows = 0, 0
	a.geom.termTextX, a.geom.termTextY = 0, 0
	if r.W <= 0 || r.H <= 0 {
		return
	}
	bgStyle := th.Default.Background(th.Mantle)
	c.Fill(r.X, r.Y, r.W, r.H, bgStyle)
	if len(a.termTabs) == 0 {
		hint1 := "No terminal sessions."
		hint2 := "Press Ctrl+K T or Enter to start a terminal (Ctrl+T toggles the panel)."
		c.Put(r.X+2, r.Y, max(0, r.W-4), ui.Fit(hint1, r.W-4), th.SidebarText.Background(th.Mantle))
		if r.H > 1 {
			c.Put(r.X+2, r.Y+1, max(0, r.W-4), ui.Fit(hint2, r.W-4), th.SidebarMuted.Background(th.Mantle))
		}
		return
	}
	// Vertical tab bar on the left edge of the terminal body.
	tabBarW := clampInt(r.W/6, 10, 18)
	if r.W < 34 {
		tabBarW = min(10, max(6, r.W/4))
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		c.Set(r.X+tabBarW-1, y, "│", th.TabSeparator.Background(th.Mantle))
	}
	for i, tab := range a.termTabs {
		y := r.Y + i
		if y >= r.Y+r.H {
			break
		}
		a.geom.termTabRects = append(a.geom.termTabRects, Rect{X: r.X, Y: y, W: tabBarW, H: 1})
		selected := i == a.termActive
		label := itoa(i+1) + " " + tab.label()
		var st tcell.Style
		if selected {
			c.Fill(r.X, y, tabBarW, 1, th.SidebarSelected)
			rbg := th.SidebarSelected.GetBackground()
			st = th.SidebarSelected.Background(rbg)
			c.Set(r.X, y, glyphTabAccent, th.TabAccent.Background(rbg))
		} else {
			c.Set(r.X, y, " ", bgStyle)
			st = th.SidebarText.Background(th.Mantle)
		}
		if tab.exited {
			st = st.Dim(true)
		}
		c.Put(r.X+1, y, max(0, tabBarW-2), ui.Fit(label, tabBarW-2), st)
	}
	if r.H >= len(a.termTabs)+2 && tabBarW >= 8 {
		c.Put(r.X+1, r.Y+r.H-1, max(0, tabBarW-2), ui.Fit("^K T new", tabBarW-2), th.SidebarMuted.Background(th.Mantle))
	}
	view := Rect{X: r.X + tabBarW, Y: r.Y, W: r.W - tabBarW, H: r.H}
	tab := a.activeTerm()
	if tab == nil || tab.sess == nil {
		c.Put(view.X+2, view.Y, max(0, view.W-4), "No terminal selected", th.SidebarMuted.Background(th.Mantle))
		return
	}

	// Determine alternate-screen / scrollback state first so padding and the
	// scrollbar column can be sized correctly.
	alt := false
	disp := 0
	tab.sess.View(func(v terminal.View) {
		alt = v.AltScreen()
		disp = v.YDisp()
	})
	reserve := 0
	if !alt {
		reserve = 1
	}
	avail := view.W - reserve
	if avail < 2 {
		avail = view.W
	}
	pad := a.cfg.Terminal.PaddingX
	if pad < 0 {
		pad = 0
	}
	if 2*pad > avail-2 {
		pad = max(0, (avail-2)/2)
	}
	cols := max(2, avail-2*pad)
	rows := max(1, view.H)
	if tab.lastCols != cols || tab.lastRows != rows {
		_ = tab.sess.Resize(cols, rows)
		tab.lastCols, tab.lastRows = cols, rows
	}
	pal := a.termPalette()
	baseStyle := tcell.StyleDefault.Foreground(pal.Fg).Background(pal.Bg)
	fillW := view.W
	if !alt {
		fillW = view.W - 1
	}
	if fillW > 0 {
		c.Fill(view.X, view.Y, fillW, view.H, baseStyle)
	}
	textX := view.X + pad
	a.geom.termTextX, a.geom.termTextY = textX, view.Y
	a.geom.termCols, a.geom.termRows = cols, rows
	focused := a.focus == focusPanel
	sel := a.termSel
	if sel != nil && sel.tab != tab {
		sel = nil
	}
	invertSel := a.cfg.Terminal.SelectionStyle == "invert"
	thumbLines := 0
	tab.sess.View(func(v terminal.View) {
		scratch := xterm.NewCellData()
		cx, cy, cursorVisible := v.Cursor()
		for y := 0; y < rows && y < v.Rows(); y++ {
			line := v.Line(y)
			absLine := v.YDisp() + y
			x := textX
			for col := 0; col < cols && col < v.Cols(); col++ {
				line.LoadCell(col, scratch)
				w := scratch.GetWidth()
				if w <= 0 {
					continue // trailing half of a wide glyph
				}
				ch := scratch.GetChars()
				if ch == "" {
					ch = " "
				}
				st := terminal.StyleFor(scratch.AttributeData, pal)
				selected := termCellSelected(absLine, col, w, sel)
				if selected {
					if invertSel {
						st = st.Foreground(st.GetBackground()).Background(st.GetForeground())
					} else {
						st = st.Foreground(pal.SelectionFg).Background(pal.SelectionBg)
					}
				}
				if focused && cursorVisible && y == cy && col == cx {
					fg := pal.Bg
					if invertSel && selected {
						fg = pal.Fg
					}
					st = st.Foreground(fg).Background(pal.Cursor)
				}
				if w >= 2 && x+1 < textX+cols {
					c.Set(x, view.Y+y, ch, st)
					x += 2
				} else {
					c.Set(x, view.Y+y, ch, st)
					x++
				}
			}
		}
		if !alt {
			thumbLines = v.YBase()
		}
	})
	// Block cursor when the real terminal cursor is visible over the panel.
	if !alt && view.W > 0 {
		trackX := view.X + view.W - 1
		a.geom.termScrollRect = Rect{X: trackX, Y: view.Y, W: 1, H: rows}
		trackSt := th.SidebarMuted.Background(pal.Bg)
		for y := 0; y < rows; y++ {
			c.Set(trackX, view.Y+y, "│", trackSt)
		}
		if thumbLines > 0 && rows > 1 {
			thumbH := max(1, rows*rows/(thumbLines+rows))
			if thumbH > rows {
				thumbH = rows
			}
			thumbTop := int(float64(thumbLines-disp)*float64(rows-thumbH)/float64(thumbLines) + 0.5)
			if thumbTop < 0 {
				thumbTop = 0
			}
			if thumbTop > rows-thumbH {
				thumbTop = rows - thumbH
			}
			thumbSt := th.TabPillMuted.Background(pal.Bg)
			for k := 0; k < thumbH; k++ {
				c.Set(trackX, view.Y+thumbTop+k, "█", thumbSt)
			}
		}
	}
	if tab.exited {
		hint := " [process exited — press Enter to restart] "
		hst := th.ToastWarning.Background(pal.Bg)
		c.Put(textX, view.Y+rows-1, cols, ui.Fit(hint, cols), hst)
	}
}
