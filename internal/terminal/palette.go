// Package terminal implements the integrated terminal: a PTY-backed session
// wrapping a pure-Go VT emulator (xterm-go), with colour resolution, key
// encoding and paste helpers.
package terminal

import (
	"github.com/eugenioenko/xterm-go"
	"github.com/gdamore/tcell/v3"
)

// Palette maps terminal colours onto tcell colours. The sixteen ANSI colours
// come from the active theme; defaults are used for SGR default foreground /
// background and for the cursor and selection.
type Palette struct {
	Ansi        [16]tcell.Color
	Fg          tcell.Color
	Bg          tcell.Color
	Cursor      tcell.Color
	SelectionBg tcell.Color
	SelectionFg tcell.Color
}

// DefaultPalette returns a Catppuccin-Mocha-like fallback palette.
func DefaultPalette() Palette {
	return Palette{
		Ansi: [16]tcell.Color{
			tcell.GetColor("#45475a"), tcell.GetColor("#f38ba8"), tcell.GetColor("#a6e3a1"), tcell.GetColor("#f9e2af"),
			tcell.GetColor("#89b4fa"), tcell.GetColor("#cba6f7"), tcell.GetColor("#74c7ec"), tcell.GetColor("#bac2de"),
			tcell.GetColor("#585b70"), tcell.GetColor("#f38ba8"), tcell.GetColor("#a6e3a1"), tcell.GetColor("#f9e2af"),
			tcell.GetColor("#89b4fa"), tcell.GetColor("#f5c2e7"), tcell.GetColor("#89dceb"), tcell.GetColor("#cdd6f4"),
		},
		Fg:          tcell.GetColor("#cdd6f4"),
		Bg:          tcell.GetColor("#1e1e2e"),
		Cursor:      tcell.GetColor("#b4befe"),
		SelectionBg: tcell.GetColor("#45475a"),
		SelectionFg: tcell.GetColor("#cdd6f4"),
	}
}

// IndexedColor resolves an xterm 256-colour index: 0-15 are terminal palette
// entries, 16-231 a 6x6x6 RGB cube and 232-255 a grayscale ramp.
func IndexedColor(i int, pal Palette) tcell.Color {
	if i < 0 {
		return pal.Fg
	}
	if i < 16 {
		return pal.Ansi[i]
	}
	if i < 232 {
		v := i - 16
		levels := [6]int32{0, 95, 135, 175, 215, 255}
		r := levels[v/36]
		g := levels[(v/6)%6]
		b := levels[v%6]
		return tcell.NewRGBColor(r, g, b)
	}
	if i < 256 {
		gray := int32(8 + (i-232)*10)
		return tcell.NewRGBColor(gray, gray, gray)
	}
	return pal.Fg
}

// ResolveColor converts a packed xterm colour (mode + value) into a tcell
// colour, falling back to def for the default colour mode.
func (p Palette) ResolveColor(mode uint32, val int, def tcell.Color) tcell.Color {
	switch mode {
	case xterm.AttrCMDefault:
		return def
	case xterm.AttrCMP16, xterm.AttrCMP256:
		return IndexedColor(val, p)
	case xterm.AttrCMRGB:
		rgb := xterm.ToColorRGB(uint32(val))
		return tcell.NewRGBColor(int32(rgb[0]), int32(rgb[1]), int32(rgb[2]))
	default:
		return def
	}
}

// StyleFor converts a cell's attributes into a tcell style. Unspecified
// colours use pal.Fg / pal.Bg; inverse swaps them; bold, dim, italic,
// underline, strikethrough, blink and invisible are honoured.
func StyleFor(a xterm.AttributeData, pal Palette) tcell.Style {
	st := tcell.StyleDefault
	fg := pal.ResolveColor(a.GetFgColorMode(), a.GetFgColor(), pal.Fg)
	bg := pal.ResolveColor(a.GetBgColorMode(), a.GetBgColor(), pal.Bg)
	if a.IsInverse() != 0 {
		fg, bg = bg, fg
	}
	if a.IsInvisible() != 0 {
		fg = bg
	}
	st = st.Foreground(fg).Background(bg)
	if a.IsBold() != 0 {
		st = st.Bold(true)
	}
	if a.IsDim() != 0 {
		st = st.Dim(true)
	}
	if a.IsItalic() != 0 {
		st = st.Italic(true)
	}
	if a.IsUnderline() != 0 {
		st = st.Underline(true)
	}
	if a.IsStrikethrough() != 0 {
		st = st.StrikeThrough(true)
	}
	if a.IsBlink() != 0 {
		st = st.Blink(true)
	}
	return st
}
