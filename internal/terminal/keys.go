package terminal

import (
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v3"
)

// ctrlByte maps a rune typed with Ctrl held to its C0 control byte.
func ctrlByte(r rune) (byte, bool) {
	switch {
	case r >= 'a' && r <= 'z':
		return byte(r-'a') + 1, true
	case r >= 'A' && r <= 'Z':
		return byte(r-'A') + 1, true
	case r == '@' || r == ' ' || r == '2':
		return 0, true
	case r == '[' || r == '3':
		return 27, true
	case r == '\\' || r == '4':
		return 28, true
	case r == ']' || r == '5':
		return 29, true
	case r == '^' || r == '6':
		return 30, true
	case r == '_' || r == '7' || r == '/':
		return 31, true
	case r == '?' || r == '8':
		return 127, true
	}
	return 0, false
}

// xtermMod returns the xterm modifier parameter: 1 + Shift(1) + Alt(2) + Ctrl(4).
func xtermMod(mods tcell.ModMask) int {
	m := 1
	if mods&tcell.ModShift != 0 {
		m += 1
	}
	if mods&(tcell.ModAlt|tcell.ModMeta) != 0 {
		m += 2
	}
	if mods&tcell.ModCtrl != 0 {
		m += 4
	}
	return m
}

// cursorSeq encodes cursor-style keys (arrows, Home, End) as CSI or SS3
// (application cursor mode) sequences, with xterm modifier parameters.
func cursorSeq(final string, mods tcell.ModMask, appCursor bool) string {
	if mods&(tcell.ModShift|tcell.ModAlt|tcell.ModMeta|tcell.ModCtrl) == 0 {
		if appCursor {
			return "\x1bO" + final
		}
		return "\x1b[" + final
	}
	// Alt-only arrows are commonly sent as ESC + plain sequence.
	if mods&(tcell.ModAlt|tcell.ModMeta) != 0 && mods&(tcell.ModShift|tcell.ModCtrl) == 0 {
		if appCursor {
			return "\x1b\x1bO" + final
		}
		return "\x1b\x1b[" + final
	}
	return "\x1b[1;" + strconv.Itoa(xtermMod(mods)) + final
}

// tildeSeq encodes a numeric CSI ~ key such as Insert (2~) or PgUp (5~).
func tildeSeq(num int, mods tcell.ModMask) string {
	if mods&(tcell.ModShift|tcell.ModAlt|tcell.ModMeta|tcell.ModCtrl) == 0 {
		return "\x1b[" + strconv.Itoa(num) + "~"
	}
	if mods&(tcell.ModAlt|tcell.ModMeta) != 0 && mods&(tcell.ModShift|tcell.ModCtrl) == 0 {
		return "\x1b\x1b[" + strconv.Itoa(num) + "~"
	}
	return "\x1b[" + strconv.Itoa(num) + ";" + strconv.Itoa(xtermMod(mods)) + "~"
}

// functionKeySeq returns the sequence for F1..F12 with modifiers. ok is false
// for other keys.
func functionKeySeq(key tcell.Key, mods tcell.ModMask) (string, bool) {
	type fk struct {
		ss3  string // single-letter SS3 final for F1-F4
		num  int    // numeric parameter for F5-F12
		tile bool
	}
	table := map[tcell.Key]fk{
		tcell.KeyF1: {ss3: "P"}, tcell.KeyF2: {ss3: "Q"}, tcell.KeyF3: {ss3: "R"}, tcell.KeyF4: {ss3: "S"},
		tcell.KeyF5: {num: 15}, tcell.KeyF6: {num: 17}, tcell.KeyF7: {num: 18}, tcell.KeyF8: {num: 19},
		tcell.KeyF9: {num: 20}, tcell.KeyF10: {num: 21}, tcell.KeyF11: {num: 23}, tcell.KeyF12: {num: 24},
	}
	e, ok := table[key]
	if !ok {
		return "", false
	}
	hasMod := mods&(tcell.ModShift|tcell.ModAlt|tcell.ModMeta|tcell.ModCtrl) != 0
	if e.ss3 != "" {
		if !hasMod {
			return "\x1bO" + e.ss3, true
		}
		return "\x1b[1;" + strconv.Itoa(xtermMod(mods)) + e.ss3, true
	}
	if !hasMod {
		return "\x1b[" + strconv.Itoa(e.num) + "~", true
	}
	return "\x1b[" + strconv.Itoa(e.num) + ";" + strconv.Itoa(xtermMod(mods)) + "~", true
}

// EncodeKey converts a tcell key event into the bytes a terminal program
// expects. appCursor selects SS3 cursor encoding (DECCKM application mode).
func EncodeKey(ev *tcell.EventKey, appCursor bool) []byte {
	if ev == nil {
		return nil
	}
	mods := ev.Modifiers()
	alt := mods&(tcell.ModAlt|tcell.ModMeta) != 0
	ctrl := mods&tcell.ModCtrl != 0
	shift := mods&tcell.ModShift != 0
	key := ev.Key()
	// tcell v3 reports Ctrl+A..Ctrl+Z as dedicated key constants.
	if key >= tcell.KeyCtrlA && key <= tcell.KeyCtrlZ {
		b := byte(key - tcell.KeyCtrlA + 1)
		if alt {
			return []byte{0x1b, b}
		}
		return []byte{b}
	}
	if key == tcell.KeyRune {
		s := ev.Str()
		if s == "" {
			return nil
		}
		if ctrl {
			if b, ok := ctrlByte([]rune(s)[0]); ok {
				if alt {
					return []byte{0x1b, b}
				}
				return []byte{b}
			}
		}
		if alt {
			return append([]byte{0x1b}, []byte(s)...)
		}
		return []byte(s)
	}
	if seq, ok := functionKeySeq(key, mods); ok {
		return []byte(seq)
	}
	switch key {
	case tcell.KeyUp:
		return []byte(cursorSeq("A", mods, appCursor))
	case tcell.KeyDown:
		return []byte(cursorSeq("B", mods, appCursor))
	case tcell.KeyRight:
		return []byte(cursorSeq("C", mods, appCursor))
	case tcell.KeyLeft:
		return []byte(cursorSeq("D", mods, appCursor))
	case tcell.KeyHome:
		return []byte(cursorSeq("H", mods, appCursor))
	case tcell.KeyEnd:
		return []byte(cursorSeq("F", mods, appCursor))
	case tcell.KeyInsert:
		return []byte(tildeSeq(2, mods))
	case tcell.KeyDelete:
		return []byte(tildeSeq(3, mods))
	case tcell.KeyPgUp:
		return []byte(tildeSeq(5, mods))
	case tcell.KeyPgDn:
		return []byte(tildeSeq(6, mods))
	case tcell.KeyTab:
		if shift {
			return []byte("\x1b[Z")
		}
		if alt {
			return []byte("\x1b\t")
		}
		return []byte("\t")
	case tcell.KeyBacktab:
		return []byte("\x1b[Z")
	case tcell.KeyEnter:
		if alt {
			return []byte("\x1b\r")
		}
		return []byte("\r")
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		b := byte(0x7f)
		if ctrl {
			b = 0x08
		}
		if alt {
			return []byte{0x1b, b}
		}
		return []byte{b}
	case tcell.KeyEscape:
		return []byte{0x1b}
	}
	return nil
}

// BracketedPaste wraps text for terminals that enabled bracketed paste mode.
func BracketedPaste(text string) string {
	// Strip the end marker so pasted content cannot terminate the paste early.
	text = strings.ReplaceAll(text, "\x1b[201~", "")
	return "\x1b[200~" + text + "\x1b[201~"
}

// NormalizePaste converts clipboard text for a raw terminal (non-bracketed
// paste): CRLF and LF become CR, tabs are preserved.
func NormalizePaste(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\r")
	text = strings.ReplaceAll(text, "\n", "\r")
	return strings.ToValidUTF8(text, "")
}
