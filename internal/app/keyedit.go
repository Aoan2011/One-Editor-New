package app

import (
	"path/filepath"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/keymap"
	"github.com/one-editor-new/one-editor-new/internal/theme"
)

// keybindingsPath returns the user keybindings.json location.
func (a *App) keybindingsPath() string {
	return filepath.Join(theme.Dir(), "keybindings.json")
}

// commandTitle returns the palette title for a command id, falling back to id.
func (a *App) commandTitle(id string) string {
	if c, ok := a.findCommand(id); ok {
		return c.Title
	}
	if id == "-" {
		return "(unbind)"
	}
	return id
}

// loadUserKeybindings reads the user override file, reporting parse errors as
// a toast and returning an empty list.
func (a *App) loadUserKeybindings() ([]keymap.Binding, bool) {
	user, err := keymap.LoadUserFile(a.keybindingsPath())
	if err != nil {
		a.toast(err.Error(), toastWarn)
		return nil, false
	}
	return user, true
}

// saveUserKeybindings persists the overrides and rebuilds the resolver.
func (a *App) saveUserKeybindings(user []keymap.Binding) bool {
	if err := keymap.SaveUserFile(a.keybindingsPath(), user); err != nil {
		a.toast("Cannot save keybindings.json: "+err.Error(), toastError)
		return false
	}
	a.keyres = a.loadKeymap()
	return true
}

// editKeybinding prompts for a new shortcut for binding b. Accepts any chord
// sequence understood by the keymap (for example "ctrl+alt+p" or
// "ctrl+k ctrl+s"); empty input cancels.
func (a *App) editKeybinding(b keymap.Binding) {
	a.closePalette()
	title := "Shortcut for " + a.commandTitle(b.Command)
	if b.When != "" {
		title += "  (when " + b.When + ")"
	}
	a.openInput(title, b.Label(), func(input string) {
		if strings.TrimSpace(input) == "" {
			a.toast("Shortcut unchanged", toastInfo)
			a.openKeymapPalette()
			return
		}
		if err := a.applyKeybindingShortcut(b, input); err != nil {
			a.toast(err.Error(), toastWarn)
			a.openKeymapPalette()
			return
		}
		a.openKeymapPalette()
	})
}

// applyKeybindingShortcut writes a user binding for b with the new keys.
// Editing a default binding also unbinds its old default chord so the old and
// new shortcuts are not both active (VS Code-style replacement).
func (a *App) applyKeybindingShortcut(b keymap.Binding, input string) error {
	keys, err := keymap.ParseSequence(strings.TrimSpace(input))
	if err != nil {
		return err
	}
	newLabel := keymap.Label(keys)
	oldLabel := b.Label()
	user, ok := a.loadUserKeybindings()
	if !ok {
		return nil
	}
	if b.Source != "user" && newLabel != oldLabel {
		user, err = keymap.AddUnbind(user, oldLabel, b.When)
		if err != nil {
			return err
		}
	}
	user, err = keymap.UpsertUserBinding(user, newLabel, b.Command, b.When)
	if err != nil {
		return err
	}
	if !a.saveUserKeybindings(user) {
		return nil
	}
	// Warn when the new chord is also assigned to a different command.
	var conflicts []string
	for _, other := range a.keyres.Bindings() {
		if other.Command == b.Command || other.Source == "user" && other.Command == "-" {
			continue
		}
		if other.Label() != newLabel {
			continue
		}
		if b.When != "" && other.When != "" && b.When != other.When {
			continue
		}
		conflicts = append(conflicts, a.commandTitle(other.Command))
	}
	msg := "Shortcut for " + a.commandTitle(b.Command) + ": " + newLabel
	if len(conflicts) > 0 {
		// Deduplicate while keeping order.
		seen := map[string]bool{}
		var uniq []string
		for _, c := range conflicts {
			if !seen[c] {
				seen[c] = true
				uniq = append(uniq, c)
			}
		}
		a.toast(msg+" — also assigned to "+strings.Join(uniq, ", "), toastWarn)
	} else {
		a.toast(msg, toastInfo)
	}
	return nil
}

// removeKeybinding removes a shortcut from the keymap: a user entry is deleted
// from keybindings.json, a default binding is shadowed with a "-" entry so it
// can be restored later by resetting custom keybindings.
func (a *App) removeKeybinding(b keymap.Binding) {
	user, ok := a.loadUserKeybindings()
	if !ok {
		return
	}
	var err error
	if b.Source == "user" {
		user = keymap.RemoveUserBinding(user, b.Command, b.When, b.Label())
	} else {
		user, err = keymap.AddUnbind(user, b.Label(), b.When)
		if err != nil {
			a.toast(err.Error(), toastWarn)
			return
		}
	}
	if !a.saveUserKeybindings(user) {
		return
	}
	a.toast("Removed shortcut "+b.Label()+" for "+a.commandTitle(b.Command), toastInfo)
}

// resetUserKeybindingsPrompt asks for confirmation, then clears every user
// override from keybindings.json so the active preset applies unmodified.
func (a *App) resetUserKeybindingsPrompt() {
	a.closePalette()
	a.openInput("Reset all custom keybindings? Type yes to confirm", "", func(input string) {
		if !strings.EqualFold(strings.TrimSpace(input), "yes") {
			a.toast("Reset cancelled", toastInfo)
			return
		}
		if !a.saveUserKeybindings(nil) {
			return
		}
		a.toast("Custom keybindings reset", toastInfo)
	})
}
