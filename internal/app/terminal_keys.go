package app

import (
	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/keymap"
)

// terminalForwardPrefixChord returns the first single-chord binding for
// terminal.sendNextKey in the terminal context (default Ctrl+K, or the user's
// rebinding).
func (a *App) terminalForwardPrefixChord() (keymap.Chord, bool) {
	if a.keyres == nil {
		return keymap.Chord{}, false
	}
	ctx := a.keyContextForTerminal()
	bindings := a.keyres.Bindings()
	for i := len(bindings) - 1; i >= 0; i-- {
		b := bindings[i]
		if b.Command == "terminal.sendNextKey" && len(b.Keys) == 1 && keymap.EvalWhen(b.When, ctx) {
			return b.Keys[0], true
		}
	}
	return keymap.Chord{}, false
}

// resolveTerminalChords resolves seq in the terminal-focused context.
func (a *App) resolveTerminalChords(seq ...keymap.Chord) keymap.Match {
	if a.keyres == nil || len(seq) == 0 {
		return keymap.Match{}
	}
	return a.keyres.Resolve(seq, a.keyContextForTerminal())
}

// sendTerminalKeyRaw sends ev to tab bypassing reserved shortcuts and
// terminal-local clipboard handling (Send Next Key continuation), returning
// the view to live output and clearing any selection.
func (a *App) sendTerminalKeyRaw(tab *termTab, ev *tcell.EventKey) {
	if tab == nil || tab.sess == nil || tab.exited {
		return
	}
	if !tab.sess.AtBottom() {
		tab.sess.ScrollToBottom()
	}
	if a.termSel != nil && a.termSel.tab == tab {
		a.termClearSelection()
	}
	data := tab.sess.EncodeKey(ev)
	if len(data) > 0 {
		tab.sess.WriteInput(string(data))
	}
}

// armTerminalForward implements Terminal: Send Next Key — arm forwarding of
// the next modified key when a terminal is focused. Outside a terminal it
// does nothing.
func (a *App) armTerminalForward() {
	if !a.terminalFocused() {
		return
	}
	a.termForwardArmed = true
}

// handleTerminalFocusedKey routes keys while a terminal has keyboard focus:
//
//   - Ctrl+F6 (terminal.toggleShortcutForwarding) is always active.
//   - With forwarding armed (Ctrl+K / Send Next Key), Ctrl/Alt/Super combos are
//     encoded directly; plain and Shift-only keys complete global chords (with
//     the forwarding prefix) and otherwise send the continuation key.
//   - With terminal.forwardShortcuts enabled all keys (including reserved
//     shortcuts and Ctrl+K) go through normal terminal key handling, which
//     keeps terminal-local copy/paste and Shift+PgUp/PgDn scrolling.
//   - Otherwise global (whenless) shortcuts and global chords take priority;
//     editor-scoped ones are excluded so they never edit a hidden buffer; every
//     other key reaches the terminal.
func (a *App) handleTerminalFocusedKey(ev *tcell.EventKey) {
	tab := a.focusedTerm()
	if tab == nil {
		return
	}
	ch, hasChord := a.chordForEvent(ev)
	if hasChord {
		// Toggle shortcut forwarding stays available in both modes.
		if m := a.resolveTerminalChords(ch); m.Found && m.Command == "terminal.toggleShortcutForwarding" {
			a.clearPending()
			a.runCommand(m.Command)
			return
		}
	}
	if a.termForwardArmed {
		a.termForwardArmed = false
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			a.sendTerminalKeyRaw(tab, ev)
			return
		}
		if hasChord {
			if prefix, ok := a.terminalForwardPrefixChord(); ok {
				if m := a.resolveTerminalChords(prefix, ch); m.Found {
					a.clearPending()
					a.runCommand(m.Command)
					return
				}
			}
		}
		a.sendTerminalKeyRaw(tab, ev)
		return
	}
	if a.terminalForwardShortcutsOn() {
		a.handleTerminalKey(ev)
		return
	}
	if hasChord {
		if m := a.resolveTerminalChords(ch); m.Found {
			if m.Command == "terminal.sendNextKey" {
				a.clearPending()
				a.termForwardArmed = true
				return
			}
			a.clearPending()
			a.runCommand(m.Command)
			return
		}
	}
	a.handleTerminalKey(ev)
}
