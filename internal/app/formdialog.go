package app

import (
	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// formFieldKind selects the widget rendered for a form field.
type formFieldKind int

const (
	formText formFieldKind = iota
	formBool
	formEnum
)

// formField is one row of a form dialog.
type formField struct {
	Key         string
	Label       string
	Kind        formFieldKind
	Value       string // text value or selected enum option
	Options     []string
	Checked     bool
	Placeholder string
	Hint        string
	Required    bool
	cursor      int // rune index for text fields
}

// formDialog is a modal multi-field dialog (used by Add App and other
// settings flows). It owns its keyboard focus and reports validation errors
// returned by OnSubmit without closing.
type formDialog struct {
	Title       string
	Description string
	Fields      []formField
	Focus       int // 0..len(Fields)-1 fields, len(Fields) submit, len(Fields)+1 cancel
	Error       string
	SubmitLabel string
	CancelLabel string
	OnSubmit    func(values map[string]string) error
	OnCancel    func()

	X, Y, W, H int
	fieldRects []Rect
	submitRect Rect
	cancelRect Rect
	boxRect    Rect
}

// values returns the field values keyed by field.Key. Booleans are "true" or
// "false".
func (d *formDialog) values() map[string]string {
	out := make(map[string]string, len(d.Fields))
	for _, f := range d.Fields {
		switch f.Kind {
		case formBool:
			if f.Checked {
				out[f.Key] = "true"
			} else {
				out[f.Key] = "false"
			}
		case formEnum:
			out[f.Key] = f.Value
		default:
			out[f.Key] = f.Value
		}
	}
	return out
}

// openForm shows d as the modal form dialog and drops competing overlays.
func (a *App) openForm(d *formDialog) {
	if d == nil {
		return
	}
	if d.SubmitLabel == "" {
		d.SubmitLabel = "OK"
	}
	if d.CancelLabel == "" {
		d.CancelLabel = "Cancel"
	}
	for i := range d.Fields {
		f := &d.Fields[i]
		if f.Kind == formText {
			f.cursor = len([]rune(f.Value))
		}
		if f.Kind == formBool && !f.Checked && f.Value == "true" {
			f.Checked = true
		}
	}
	d.Focus = 0
	if len(d.Fields) == 0 {
		d.Focus = 0
	}
	d.Error = ""
	a.form = d
	a.menu = nil
	a.closePalette()
	a.input = nil
	a.whichKey = nil
	a.comp = nil
	a.hover = nil
	if a.findBar != nil {
		a.closeFindBar()
	}
}

func (d *formDialog) submit(a *App) {
	if d.OnSubmit == nil {
		a.form = nil
		return
	}
	if err := d.OnSubmit(d.values()); err != nil {
		d.Error = err.Error()
		return
	}
	a.form = nil
}

func (d *formDialog) cancel(a *App) {
	cb := d.OnCancel
	a.form = nil
	if cb != nil {
		cb()
	}
}

// formCycleEnum advances an enum field by delta with wraparound. An empty
// current value selects the first option.
func formCycleEnum(f *formField, delta int) {
	if len(f.Options) == 0 {
		return
	}
	idx := 0
	for i, opt := range f.Options {
		if opt == f.Value {
			idx = i
			break
		}
	}
	idx = (idx + delta%len(f.Options) + len(f.Options)) % len(f.Options)
	f.Value = f.Options[idx]
}

// formEditText applies simple single-line editing to a text field.
func formEditText(f *formField, ev *tcell.EventKey) {
	rs := []rune(f.Value)
	if f.cursor < 0 {
		f.cursor = 0
	}
	if f.cursor > len(rs) {
		f.cursor = len(rs)
	}
	switch ev.Key() {
	case tcell.KeyLeft:
		if f.cursor > 0 {
			f.cursor--
		}
	case tcell.KeyRight:
		if f.cursor < len(rs) {
			f.cursor++
		}
	case tcell.KeyHome, tcell.KeyCtrlA:
		f.cursor = 0
	case tcell.KeyEnd, tcell.KeyCtrlE:
		f.cursor = len(rs)
	case tcell.KeyCtrlU:
		f.Value = ""
		f.cursor = 0
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if f.cursor > 0 {
			rs = append(rs[:f.cursor-1], rs[f.cursor:]...)
			f.cursor--
			f.Value = string(rs)
		}
	case tcell.KeyDelete:
		if f.cursor < len(rs) {
			rs = append(rs[:f.cursor], rs[f.cursor+1:]...)
			f.Value = string(rs)
		}
	case tcell.KeyRune:
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return
		}
		ins := []rune(ev.Str())
		if len(ins) == 0 {
			return
		}
		out := make([]rune, 0, len(rs)+len(ins))
		out = append(out, rs[:f.cursor]...)
		out = append(out, ins...)
		out = append(out, rs[f.cursor:]...)
		f.Value = string(out)
		f.cursor += len(ins)
	case tcell.KeyTab:
		// Typing the rune from a terminal's Tab is handled by focus movement.
	}
}

// handleFormKey handles keyboard navigation and editing for the modal form.
func (a *App) handleFormKey(ev *tcell.EventKey) {
	d := a.form
	if d == nil {
		return
	}
	n := len(d.Fields)
	total := n + 2
	submitIdx, cancelIdx := n, n+1
	inField := d.Focus >= 0 && d.Focus < n
	switch ev.Key() {
	case tcell.KeyEscape:
		d.cancel(a)
	case tcell.KeyTab:
		d.Focus = (d.Focus + 1) % total
		d.Error = ""
	case tcell.KeyBacktab:
		d.Focus = (d.Focus - 1 + total) % total
		d.Error = ""
	case tcell.KeyUp:
		d.Focus = (d.Focus - 1 + total) % total
		d.Error = ""
	case tcell.KeyDown:
		d.Focus = (d.Focus + 1) % total
		d.Error = ""
	case tcell.KeyEnter:
		switch {
		case inField:
			f := &d.Fields[d.Focus]
			switch f.Kind {
			case formBool:
				f.Checked = !f.Checked
				if f.Checked {
					f.Value = "true"
				} else {
					f.Value = "false"
				}
			case formEnum:
				formCycleEnum(f, 1)
			default:
				if d.Focus == n-1 {
					d.submit(a)
				} else {
					d.Focus++
				}
			}
		case d.Focus == submitIdx:
			d.submit(a)
		case d.Focus == cancelIdx:
			d.cancel(a)
		}
	case tcell.KeyLeft, tcell.KeyRight:
		delta := 1
		if ev.Key() == tcell.KeyLeft {
			delta = -1
		}
		switch {
		case inField:
			f := &d.Fields[d.Focus]
			switch f.Kind {
			case formEnum:
				formCycleEnum(f, delta)
			case formBool:
				f.Checked = delta > 0
				if f.Checked {
					f.Value = "true"
				} else {
					f.Value = "false"
				}
			default:
				formEditText(f, ev)
			}
		case d.Focus == submitIdx || d.Focus == cancelIdx:
			if d.Focus == submitIdx {
				d.Focus = cancelIdx
			} else {
				d.Focus = submitIdx
			}
		}
	default:
		if inField {
			f := &d.Fields[d.Focus]
			switch f.Kind {
			case formText:
				formEditText(f, ev)
			case formBool:
				if ev.Key() == tcell.KeyRune && (ev.Str() == " " || ev.Str() == "x") {
					f.Checked = !f.Checked
				}
			}
		} else if d.Focus == submitIdx && (ev.Key() == tcell.KeyRune && ev.Str() == " ") {
			d.submit(a)
		} else if d.Focus == cancelIdx && (ev.Key() == tcell.KeyRune && ev.Str() == " ") {
			d.cancel(a)
		}
	}
}

// handleFormMouse handles clicks on form fields and buttons.
func (a *App) handleFormMouse(mx, my int, btn tcell.ButtonMask) {
	d := a.form
	if d == nil || btn&tcell.Button1 == 0 {
		return
	}
	if !d.boxRect.Contains(mx, my) {
		return
	}
	if d.submitRect.W > 0 && d.submitRect.Contains(mx, my) {
		d.Focus = len(d.Fields)
		d.Error = ""
		d.submit(a)
		return
	}
	if d.cancelRect.W > 0 && d.cancelRect.Contains(mx, my) {
		d.cancel(a)
		return
	}
	for i, r := range d.fieldRects {
		if r.W <= 0 || !r.Contains(mx, my) {
			continue
		}
		d.Focus = i
		f := &d.Fields[i]
		switch f.Kind {
		case formBool:
			f.Checked = !f.Checked
			if f.Checked {
				f.Value = "true"
			} else {
				f.Value = "false"
			}
		case formEnum:
			// The right side advances, the left side steps back.
			if mx >= r.X+r.W/2 {
				formCycleEnum(f, 1)
			} else {
				formCycleEnum(f, -1)
			}
		default:
			// Place the text cursor at the clicked column (best effort).
			labelW := d.labelWidth()
			col := mx - (r.X + 2 + labelW)
			if col < 0 {
				col = 0
			}
			rs := []rune(f.Value)
			if col > len(rs) {
				col = len(rs)
			}
			f.cursor = col
		}
		return
	}
}

func (d *formDialog) labelWidth() int {
	w := 0
	for _, f := range d.Fields {
		if fw := ui.Width(f.Label); fw > w {
			w = fw
		}
	}
	if w > 22 {
		w = 22
	}
	return w + 2 // colon and gap
}

// drawForm paints the modal form dialog and records mouse hit rectangles.
func (a *App) drawForm(c *ui.Canvas) {
	d := a.form
	if d == nil {
		return
	}
	th := a.th
	descRows := 0
	if d.Description != "" {
		descRows = 1
	}
	boxW := min(72, c.W-4)
	if boxW < 30 {
		boxW = max(16, c.W-2)
	}
	boxH := len(d.Fields) + descRows + 4
	if boxH > c.H-2 {
		boxH = c.H - 2
	}
	x := (c.W - boxW) / 2
	y := max(1, (c.H-boxH)/2)
	d.X, d.Y, d.W, d.H = x, y, boxW, boxH
	d.boxRect = Rect{X: x, Y: y, W: boxW, H: boxH}
	drawPopupBox(c, x, y, boxW, boxH, d.Title, th)
	row := y + 1
	if descRows > 0 {
		c.Put(x+2, row, boxW-4, ui.Fit(d.Description, boxW-4), th.PopupMuted)
		row++
	}
	labelW := d.labelWidth()
	valueX := x + 2 + labelW
	valueW := max(4, x+boxW-2-valueX)
	d.fieldRects = d.fieldRects[:0]
	for i := range d.Fields {
		f := &d.Fields[i]
		rect := Rect{X: x + 1, Y: row, W: boxW - 2, H: 1}
		d.fieldRects = append(d.fieldRects, rect)
		focused := d.Focus == i
		base := th.PopupText
		muted := th.PopupMuted
		label := th.PopupMuted
		if focused {
			c.Fill(rect.X, row, rect.W, 1, th.PopupSelected)
			base, muted, label = th.PopupSelected, th.PopupSelectedMute, th.PopupSelected
		}
		// Label (padded to the shared label column).
		lbl := ui.Fit(f.Label, labelW-2)
		c.Put(x+2, row, labelW-2, lbl, label)
		c.Set(x+2+labelW-2, row, ":", label)
		switch f.Kind {
		case formBool:
			box := "[ ]"
			if f.Checked {
				box = "[✓]"
			}
			c.Put(valueX, row, valueW, box, base)
			if f.Hint != "" && ui.Width(box)+2 < valueW {
				c.Put(valueX+4, row, valueW-4, ui.Fit(f.Hint, valueW-4), muted)
			}
		case formEnum:
			text := "‹ " + f.Value + " ›"
			c.Put(valueX, row, valueW, ui.Fit(text, valueW), base)
			if f.Hint != "" && ui.Width(text)+2 < valueW {
				c.Put(valueX+ui.Width(text)+2, row, valueW-ui.Width(text)-2, ui.Fit(f.Hint, valueW-ui.Width(text)-2), muted)
			}
		default:
			rs := []rune(f.Value)
			if len(rs) == 0 && f.Placeholder != "" && !focused {
				c.Put(valueX, row, valueW, ui.Fit(f.Placeholder, valueW), muted)
				break
			}
			if len(rs) == 0 && f.Placeholder != "" && focused {
				c.Put(valueX, row, valueW, " "+ui.Fit(f.Placeholder, valueW-1), muted)
				// Cursor sits in the placeholder's first cell.
				c.Fill(valueX, row, 1, 1, th.PopupMatch)
				break
			}
			// Horizontal scroll of the text so the cursor stays visible.
			cur := clampInt(f.cursor, 0, len(rs))
			start := 0
			if cur >= valueW {
				start = cur - valueW + 1
			}
			vis := rs[start:]
			if len(vis) > valueW {
				vis = vis[:valueW]
			}
			c.Put(valueX, row, valueW, string(vis), base)
			if focused {
				cx := valueX + cur - start
				if cx >= valueX+valueW {
					cx = valueX + valueW - 1
				}
				if cx >= valueX {
					ch := " "
					if cur-start < len(rs) && cur-start >= 0 {
						ch = string(rs[cur-start])
					}
					c.Set(cx, row, ch, th.PopupMatch)
				}
			}
		}
		row++
	}
	// Buttons row.
	by := row
	d.submitRect, d.cancelRect = Rect{}, Rect{}
	cx := x + 2
	submitLabel := " " + d.SubmitLabel + " "
	submitStyle := th.PopupKey
	if d.Focus == len(d.Fields) {
		submitStyle = th.TabActive
	}
	c.Put(cx, by, ui.Width(submitLabel), submitLabel, submitStyle)
	d.submitRect = Rect{X: cx, Y: by, W: ui.Width(submitLabel), H: 1}
	cx += ui.Width(submitLabel) + 2
	cancelLabel := " " + d.CancelLabel + " "
	cancelStyle := th.PopupText
	if d.Focus == len(d.Fields)+1 {
		cancelStyle = th.TabActive
	}
	c.Put(cx, by, ui.Width(cancelLabel), cancelLabel, cancelStyle)
	d.cancelRect = Rect{X: cx, Y: by, W: ui.Width(cancelLabel), H: 1}
	if d.Error != "" && by+1 < y+boxH-1 {
		c.Put(x+2, by+1, boxW-4, ui.Fit(d.Error, boxW-4), th.DiagError)
	} else if by+1 < y+boxH-1 {
		c.Put(x+2, by+1, boxW-4, ui.Fit("Tab move · Space/Enter toggle · ←/→ change · Esc cancel", boxW-4), th.PopupMuted)
	}
}

// formValuesEqual is a tiny helper kept for tests that compare form states.
func formValuesEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
