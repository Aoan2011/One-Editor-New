package keymap

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// userCommandUnbind is the command that removes matching default bindings.
const userCommandUnbind = "-"

// userBindingSource marks bindings loaded from keybindings.json.
const userBindingSource = "user"

// LoadUserFile reads keybindings.json. A missing file returns an empty list
// and nil error. Malformed JSON is reported as an error.
func LoadUserFile(path string) ([]Binding, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Binding{}, nil
		}
		return nil, fmt.Errorf("load keybindings: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return []Binding{}, nil
	}
	if len(bytes.TrimSpace([]byte(stripJSONC(data)))) == 0 {
		return []Binding{}, nil
	}
	out, err := ParseUserBindings(data)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Binding{}
	}
	return out, nil
}

// SaveUserFile writes the user bindings to path atomically (temp file in the
// same directory + rename), creating parent directories. Writes a JSON array
// with two-space indent and a trailing newline; each entry uses the normalized
// Label() for key instead of the original raw text.
func SaveUserFile(path string, user []Binding) error {
	entries := make([]Binding, 0, len(user))
	for _, b := range user {
		e := b
		e.Key = b.Label()
		entries = append(entries, e)
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("keybindings.json: %w", err)
	}
	data = append(data, '\n')
	if err := writeFileAtomic(path, data, 0o644); err != nil {
		return fmt.Errorf("save keybindings: %w", err)
	}
	return nil
}

// writeFileAtomic writes data to a temp file next to path and renames it into
// place. The temp file is removed on any failure.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".keybindings-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_ = os.Chmod(tmpName, perm)
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// UpsertUserBinding adds a user binding for keys/command/when. If the user
// already has an entry with the same command and when clause, its key is
// replaced in place (this is how "edit shortcut" works: one user override per
// command+when). Otherwise the entry is appended. keys is normalized through
// ParseSequence and returned in the new slice; Labels/casing follow
// Binding.Label().
func UpsertUserBinding(user []Binding, keys, command, when string) ([]Binding, error) {
	seq, err := ParseSequence(keys)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(command) == "" {
		return nil, fmt.Errorf("empty command")
	}
	if command == userCommandUnbind {
		return nil, fmt.Errorf("command %q is reserved for unbinding; use AddUnbind", command)
	}
	if when != "" {
		if err := ValidateWhen(when); err != nil {
			return nil, err
		}
	}
	entry := Binding{
		Keys:    seq,
		Key:     Label(seq),
		Command: command,
		When:    when,
		Source:  userBindingSource,
	}
	if idx, ok := HasUserOverride(user, command, when); ok {
		out := append([]Binding(nil), user...)
		out[idx] = entry
		return out, nil
	}
	out := make([]Binding, 0, len(user)+1)
	out = append(out, user...)
	out = append(out, entry)
	return out, nil
}

// RemoveUserBinding deletes user entries matching command and when clause
// (keys == "" removes every entry for that command+when; otherwise only the
// entry with the same key sequence is removed). Default bindings are untouched.
func RemoveUserBinding(user []Binding, command, when, keys string) []Binding {
	var want []Chord
	if keys != "" {
		seq, err := ParseSequence(keys)
		if err != nil {
			return append([]Binding{}, user...)
		}
		want = seq
	}
	out := make([]Binding, 0, len(user))
	for _, b := range user {
		if b.Command == command && b.When == when {
			if keys == "" || bindingHasKeys(b, want) {
				continue
			}
		}
		out = append(out, b)
	}
	return out
}

// AddUnbind appends (or replaces) a "-" entry that removes default bindings
// for keys. When keeps the original when clause. If an identical unbind entry
// already exists it is not duplicated. keys is parsed/validated.
func AddUnbind(user []Binding, keys, when string) ([]Binding, error) {
	seq, err := ParseSequence(keys)
	if err != nil {
		return nil, err
	}
	if when != "" {
		if err := ValidateWhen(when); err != nil {
			return nil, err
		}
	}
	entry := Binding{
		Keys:    seq,
		Key:     Label(seq),
		Command: userCommandUnbind,
		When:    when,
		Source:  userBindingSource,
	}
	for i, b := range user {
		if b.Command == userCommandUnbind && b.When == when && bindingHasKeys(b, seq) {
			out := append([]Binding(nil), user...)
			out[i] = entry
			return out, nil
		}
	}
	out := make([]Binding, 0, len(user)+1)
	out = append(out, user...)
	out = append(out, entry)
	return out, nil
}

// RemoveUnbind deletes "-" entries matching keys and when (when == "" removes
// every unbind entry for those keys). Used by "Reset / restore default".
func RemoveUnbind(user []Binding, keys, when string) []Binding {
	seq, err := ParseSequence(keys)
	if err != nil {
		return append([]Binding{}, user...)
	}
	out := make([]Binding, 0, len(user))
	for _, b := range user {
		if b.Command == userCommandUnbind && bindingHasKeys(b, seq) && (when == "" || b.When == when) {
			continue
		}
		out = append(out, b)
	}
	return out
}

// HasUserOverride reports whether user already controls command+when (either a
// normal entry or a remove/unbind entry is NOT counted for this; only a normal
// entry with matching command and when). Also return the index or -1.
func HasUserOverride(user []Binding, command, when string) (int, bool) {
	if command == "" || command == userCommandUnbind {
		return -1, false
	}
	for i, b := range user {
		if b.Command == "" || b.Command == userCommandUnbind {
			continue
		}
		if b.Command == command && b.When == when {
			return i, true
		}
	}
	return -1, false
}

// bindingHasKeys reports whether b is bound to the same sequence as want. It
// falls back to parsing b.Key when b.Keys has not been populated (for example
// hand-built entries).
func bindingHasKeys(b Binding, want []Chord) bool {
	if len(b.Keys) > 0 {
		return sameKeys(b.Keys, want)
	}
	if strings.TrimSpace(b.Key) == "" {
		return false
	}
	seq, err := ParseSequence(b.Key)
	if err != nil {
		return false
	}
	return sameKeys(seq, want)
}
