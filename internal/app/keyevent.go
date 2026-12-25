package app

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/keymap"
)

// chordFromEvent converts a terminal key event into a keymap chord. It
// reports false for composed input and unbound control characters that the
// raw editor handler should process as text.
func chordFromEvent(ev *tcell.EventKey) (keymap.Chord, bool) {
	var mods keymap.Mods
	tm := ev.Modifiers()
	if tm&tcell.ModCtrl != 0 {
		mods |= keymap.ModCtrl
	}
	if tm&tcell.ModAlt != 0 {
		mods |= keymap.ModAlt
	}
	if tm&tcell.ModShift != 0 {
		mods |= keymap.ModShift
	}
	if tm&tcell.ModMeta != 0 {
		mods |= keymap.ModMeta
	}

	k := ev.Key()
	// Legacy control keys share the numeric range of 'A'..'Z'.
	if k >= tcell.KeyCtrlA && k <= tcell.KeyCtrlZ {
		letter := byte('a' + (int(k) - int(tcell.KeyCtrlA)))
		return keymap.Chord{Key: string(letter), Mods: mods | keymap.ModCtrl}, true
	}
	switch k {
	case tcell.KeyNUL:
		return keymap.Chord{Key: "space", Mods: mods | keymap.ModCtrl}, true
	case tcell.KeyEnter:
		return keymap.Chord{Key: "enter", Mods: mods}, true
	case tcell.KeyTab:
		return keymap.Chord{Key: "tab", Mods: mods}, true
	case tcell.KeyBacktab:
		return keymap.Chord{Key: "tab", Mods: mods | keymap.ModShift}, true
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		return keymap.Chord{Key: "backspace", Mods: mods}, true
	case tcell.KeyDelete:
		return keymap.Chord{Key: "delete", Mods: mods}, true
	case tcell.KeyInsert:
		return keymap.Chord{Key: "insert", Mods: mods}, true
	case tcell.KeyUp:
		return keymap.Chord{Key: "up", Mods: mods}, true
	case tcell.KeyDown:
		return keymap.Chord{Key: "down", Mods: mods}, true
	case tcell.KeyLeft:
		return keymap.Chord{Key: "left", Mods: mods}, true
	case tcell.KeyRight:
		return keymap.Chord{Key: "right", Mods: mods}, true
	case tcell.KeyHome:
		return keymap.Chord{Key: "home", Mods: mods}, true
	case tcell.KeyEnd:
		return keymap.Chord{Key: "end", Mods: mods}, true
	case tcell.KeyPgUp:
		return keymap.Chord{Key: "pgup", Mods: mods}, true
	case tcell.KeyPgDn:
		return keymap.Chord{Key: "pgdn", Mods: mods}, true
	case tcell.KeyEscape:
		return keymap.Chord{Key: "escape", Mods: mods}, true
	case tcell.KeyRune:
		s := ev.Str()
		runes := []rune(s)
		if len(runes) != 1 {
			return keymap.Chord{}, false
		}
		r := runes[0]
		if r < 0x20 || r == 0x7f {
			switch r {
			case 0x00:
				return keymap.Chord{Key: "space", Mods: mods | keymap.ModCtrl}, true
			case 0x1b:
				return keymap.Chord{Key: "escape", Mods: mods}, true
			case 0x08:
				return keymap.Chord{Key: "backspace", Mods: mods}, true
			case 0x09:
				return keymap.Chord{Key: "tab", Mods: mods}, true
			case 0x0a, 0x0d:
				return keymap.Chord{Key: "enter", Mods: mods}, true
			case 0x1f:
				return keymap.Chord{Key: "/", Mods: mods | keymap.ModCtrl}, true
			}
			return keymap.Chord{}, false
		}
		if unicode.IsLetter(r) {
			if unicode.IsUpper(r) {
				mods |= keymap.ModShift
			}
			return keymap.Chord{Key: strings.ToLower(string(r)), Mods: mods}, true
		}
		// Layout-dependent Shift on punctuation is already encoded in the
		// produced rune, so it is not part of the chord identity.
		mods &^= keymap.ModShift
		key, ok := keymap.CanonicalKey(string(r))
		if !ok {
			return keymap.Chord{}, false
		}
		return keymap.Chord{Key: key, Mods: mods}, true
	}
	if k >= tcell.KeyF1 && k <= tcell.KeyF12 {
		n := int(k-tcell.KeyF1) + 1
		return keymap.Chord{Key: fmt.Sprintf("f%d", n), Mods: mods}, true
	}
	return keymap.Chord{}, false
}

// modifierChord reports whether the chord carries a non-Shift modifier or is
// a function key; those never fall through to raw text editing.
func modifierChord(ch keymap.Chord) bool {
	if ch.Mods&(keymap.ModCtrl|keymap.ModAlt|keymap.ModMeta) != 0 {
		return true
	}
	return !ch.IsRune() || ch.Key == "escape"
}

// chordForEvent converts ev to a keymap chord applying keyboard.modifierKey:
// "control" maps physical Ctrl, "control+super" accepts Ctrl or Super/Cmd for
// Ctrl-bound shortcuts, and "super" maps Super/Cmd instead of Ctrl. Binding
// definitions stay unchanged.
func (a *App) chordForEvent(ev *tcell.EventKey) (keymap.Chord, bool) {
	ch, ok := chordFromEvent(ev)
	if !ok {
		return ch, false
	}
	mode := a.cfg.Keyboard.ModifierKey
	if mode == "" || mode == "control" {
		return ch, true
	}
	physCtrl := ch.Mods&keymap.ModCtrl != 0 || (ev.Key() >= tcell.KeyCtrlA && ev.Key() <= tcell.KeyCtrlZ) ||
		(ev.Key() == tcell.KeyRune && ev.Modifiers()&tcell.ModCtrl != 0)
	physSuper := ch.Mods&keymap.ModMeta != 0 || ev.Modifiers()&tcell.ModMeta != 0
	canonCtrl := false
	switch mode {
	case "control+super":
		canonCtrl = physCtrl || physSuper
	case "super":
		canonCtrl = physSuper
	}
	if canonCtrl {
		ch.Mods |= keymap.ModCtrl
	} else {
		ch.Mods &^= keymap.ModCtrl
	}
	if physSuper && canonCtrl {
		ch.Mods &^= keymap.ModMeta
	}
	return ch, true
}
