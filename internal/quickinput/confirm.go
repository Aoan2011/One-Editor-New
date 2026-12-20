package quickinput

import "strings"

// Confirm is a modal confirmation model: a title, a message, a list of
// option labels and the highlighted option index.
type Confirm struct {
	Title   string
	Message string
	Options []string
	Sel     int
	Danger  bool
}

// NewConfirm builds a confirmation with Sel at the first option. When no
// options are given it defaults to ["OK", "Cancel"].
func NewConfirm(title, message string, options ...string) *Confirm {
	opts := options
	if len(opts) == 0 {
		opts = []string{"OK", "Cancel"}
	}
	return &Confirm{
		Title:   title,
		Message: message,
		Options: append([]string(nil), opts...),
		Sel:     0,
	}
}

// Move shifts Sel by delta, clamped to Options bounds without wrapping.
func (c *Confirm) Move(delta int) {
	if len(c.Options) == 0 {
		c.Sel = 0
		return
	}
	c.Sel += delta
	if c.Sel < 0 {
		c.Sel = 0
	}
	if c.Sel >= len(c.Options) {
		c.Sel = len(c.Options) - 1
	}
}

// Selected returns the highlighted option label, or "" and false when the
// options are empty or Sel is out of range.
func (c *Confirm) Selected() (string, bool) {
	if c.Sel < 0 || c.Sel >= len(c.Options) {
		return "", false
	}
	return c.Options[c.Sel], true
}

// Choose finds the first option whose label matches label case-insensitively
// (for y/n shortcuts or mouse clicks). It does not change Sel.
func (c *Confirm) Choose(label string) (int, bool) {
	for i, opt := range c.Options {
		if strings.EqualFold(opt, label) {
			return i, true
		}
	}
	return 0, false
}

// OptionAt returns the option at row, reporting false when row is out of
// range.
func (c *Confirm) OptionAt(row int) (string, bool) {
	if row < 0 || row >= len(c.Options) {
		return "", false
	}
	return c.Options[row], true
}
