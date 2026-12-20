// Package keymap holds keyboard chords, when-clause evaluation and the
// binding resolver that maps key sequences to command ids. It is independent
// of the terminal so it can be unit-tested and reused by the keybindings UI.
package keymap

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Mods is a bit set of modifier keys.
type Mods uint8

const (
	ModCtrl Mods = 1 << iota
	ModAlt
	ModShift
	ModMeta
)

func (m Mods) String() string {
	var parts []string
	if m&ModCtrl != 0 {
		parts = append(parts, "ctrl")
	}
	if m&ModAlt != 0 {
		parts = append(parts, "alt")
	}
	if m&ModShift != 0 {
		parts = append(parts, "shift")
	}
	if m&ModMeta != 0 {
		parts = append(parts, "meta")
	}
	return strings.Join(parts, "+")
}

// Chord is one key press: a canonical key name plus modifiers. Key names are
// lower-case: printable runes ("a", "/", ".") or "enter", "escape", "up",
// "pgup", "f3", "space", ...
type Chord struct {
	Key  string
	Mods Mods
}

var namedKeys = map[string]string{
	"enter": "enter", "return": "enter", "cr": "enter",
	"escape": "escape", "esc": "escape",
	"tab": "tab", "backtab": "tab",
	"backspace": "backspace", "bs": "backspace",
	"delete": "delete", "del": "delete",
	"insert": "insert", "ins": "insert",
	"up": "up", "arrowup": "up",
	"down": "down", "arrowdown": "down",
	"left": "left", "arrowleft": "left",
	"right": "right", "arrowright": "right",
	"home": "home", "end": "end",
	"pgup": "pgup", "pageup": "pgup",
	"pgdn": "pgdn", "pagedown": "pgdn", "pgdown": "pgdn",
	"space": "space", "spacebar": "space",
	"comma": ",", "period": ".", "dot": ".",
	"slash": "/", "backslash": "\\",
	"semicolon": ";", "quote": "'", "backtick": "`", "grave": "`",
	"minus": "-", "equal": "=", "plus": "+",
	"leftbracket": "[", "rightbracket": "]", "bracketleft": "[", "bracketright": "]",
	"backquote": "`",
}

func isFKey(s string) bool {
	if len(s) < 2 || s[0] != 'f' {
		return false
	}
	n := 0
	for _, r := range s[1:] {
		if r < '0' || r > '9' {
			return false
		}
		n = n*10 + int(r-'0')
	}
	return n >= 1 && n <= 24
}

// CanonicalKey normalizes a key name, reporting false when it is unknown.
func CanonicalKey(s string) (string, bool) {
	if s == " " {
		return "space", true
	}
	lower := strings.ToLower(s)
	if k, ok := namedKeys[lower]; ok {
		return k, true
	}
	if isFKey(lower) {
		return lower, true
	}
	if r, size := utf8.DecodeRuneInString(s); size == len(s) && r != utf8.RuneError {
		if unicode.IsUpper(r) {
			r = unicode.ToLower(r)
		}
		return string(r), true
	}
	return "", false
}

// ParseChord parses strings like "ctrl+k", "Alt+Shift+Up", "ctrl+/", "F3" or
// "ctrl+enter".
func ParseChord(s string) (Chord, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Chord{}, fmt.Errorf("empty key chord")
	}
	// A trailing "+" means the plus key itself: "ctrl++" / "+".
	var parts []string
	if strings.HasSuffix(s, "++") || s == "+" {
		base := strings.TrimSuffix(s, "+")
		base = strings.TrimSuffix(base, "+")
		if base != "" {
			parts = append(parts, strings.Split(base, "+")...)
		}
		parts = append(parts, "+")
	} else {
		parts = strings.Split(s, "+")
	}
	var mods Mods
	keyPart := ""
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if i == len(parts)-1 {
			keyPart = p
			break
		}
		switch strings.ToLower(p) {
		case "ctrl", "control":
			mods |= ModCtrl
		case "alt", "opt", "option", "meta-alt":
			mods |= ModAlt
		case "shift":
			mods |= ModShift
		case "meta", "cmd", "command", "super", "win":
			mods |= ModMeta
		default:
			return Chord{}, fmt.Errorf("unknown modifier %q in %q", p, s)
		}
	}
	if keyPart == "" {
		return Chord{}, fmt.Errorf("missing key in %q", s)
	}
	key, ok := CanonicalKey(keyPart)
	if !ok {
		return Chord{}, fmt.Errorf("unknown key %q in %q", keyPart, s)
	}
	return Chord{Key: key, Mods: mods}, nil
}

// ParseSequence parses a whitespace- or comma-separated chord sequence such as
// "ctrl+k ctrl+s" or "ctrl+k, s".
func ParseSequence(s string) ([]Chord, error) {
	var out []Chord
	for _, f := range strings.Fields(s) {
		// A trailing comma separates chords ("ctrl+k, s") unless the chord
		// itself is the comma key (",", "ctrl+," or "ctrl+k ,").
		for len(f) > 1 && strings.HasSuffix(f, ",") && !strings.HasSuffix(f, "+,") {
			f = strings.TrimSuffix(f, ",")
		}
		if f == "" {
			continue
		}
		c, err := ParseChord(f)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty key sequence")
	}
	return out, nil
}

// IsRune reports whether the chord is a printable single-rune key.
func (c Chord) IsRune() bool {
	r, size := utf8.DecodeRuneInString(c.Key)
	return r != utf8.RuneError && size == len(c.Key) && !strings.ContainsAny(c.Key, "\t\n") && isPrintable(r)
}

func isPrintable(r rune) bool {
	return !(r < 0x20 || r == 0x7f) && !(r >= 0x80 && !unicode.IsPrint(r))
}

var keyDisplay = map[string]string{
	"enter": "Enter", "escape": "Esc", "tab": "Tab", "backspace": "Backspace",
	"delete": "Delete", "insert": "Insert", "up": "Up", "down": "Down",
	"left": "Left", "right": "Right", "home": "Home", "end": "End",
	"pgup": "PgUp", "pgdn": "PgDn", "space": "Space",
}

// String renders the chord in VS Code style: "Ctrl+Shift+P", "Alt+Up".
func (c Chord) String() string {
	var parts []string
	if c.Mods&ModCtrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if c.Mods&ModAlt != 0 {
		parts = append(parts, "Alt")
	}
	if c.Mods&ModShift != 0 {
		parts = append(parts, "Shift")
	}
	if c.Mods&ModMeta != 0 {
		parts = append(parts, "Super")
	}
	key := c.Key
	if d, ok := keyDisplay[key]; ok {
		key = d
	} else if c.IsRune() {
		key = strings.ToUpper(key)
		if c.Mods&ModShift != 0 && c.Mods&(ModCtrl|ModAlt|ModMeta) == 0 {
			// Shift is already implied for letters; keep it visible for clarity.
			key = strings.ToUpper(key)
		}
	} else {
		key = strings.ToUpper(key[:1]) + key[1:]
	}
	parts = append(parts, key)
	return strings.Join(parts, "+")
}

// Label renders a sequence for compact UI chips: "Ctrl+K f" or "Ctrl+K Ctrl+S".
func Label(seq []Chord) string {
	parts := make([]string, len(seq))
	for i, c := range seq {
		parts[i] = c.String()
	}
	return strings.Join(parts, " ")
}

// Binding maps a chord sequence to a command.
type Binding struct {
	Keys    []Chord  `json:"-"`
	Key     string   `json:"key"`
	Command string   `json:"command"`
	When    string   `json:"when,omitempty"`
	Args    []string `json:"args,omitempty"`
	// Source records where the binding came from: "default" or "user".
	Source string `json:"-"`
}

// NewBinding builds a binding from a sequence string.
func NewBinding(seq, command, when string) (Binding, error) {
	keys, err := ParseSequence(seq)
	if err != nil {
		return Binding{}, err
	}
	return Binding{Keys: keys, Key: Label(keys), Command: command, When: when, Source: "default"}, nil
}

// MustBind is NewBinding that panics; used only for built-in tables.
func MustBind(seq, command, when string) Binding {
	b, err := NewBinding(seq, command, when)
	if err != nil {
		panic(err)
	}
	return b
}

// Label returns the normalized sequence label.
func (b Binding) Label() string {
	if len(b.Keys) > 0 {
		return Label(b.Keys)
	}
	return b.Key
}

// UserBindings are entries of keybindings.json.
type UserBindings []Binding

// ParseUserBindings decodes a JSON array of {key, command, when, args}. A
// command of "-" removes matching default bindings.
func ParseUserBindings(data []byte) ([]Binding, error) {
	data = []byte(stripJSONC(data))
	var raw []Binding
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("keybindings.json: %w", err)
	}
	out := make([]Binding, 0, len(raw))
	for i, b := range raw {
		if strings.TrimSpace(b.Key) == "" {
			return nil, fmt.Errorf("keybindings.json[%d]: missing key", i)
		}
		if strings.TrimSpace(b.Command) == "" {
			return nil, fmt.Errorf("keybindings.json[%d]: missing command", i)
		}
		keys, err := ParseSequence(b.Key)
		if err != nil {
			return nil, fmt.Errorf("keybindings.json[%d]: %w", i, err)
		}
		if b.When != "" {
			if err := ValidateWhen(b.When); err != nil {
				return nil, fmt.Errorf("keybindings.json[%d]: %w", i, err)
			}
		}
		b.Keys = keys
		b.Source = "user"
		out = append(out, b)
	}
	return out, nil
}

// stripJSONC removes // and /* */ comments and trailing commas.
func stripJSONC(data []byte) []byte {
	var out []byte
	inString := false
	escaped := false
	for i := 0; i < len(data); i++ {
		ch := data[i]
		if inString {
			out = append(out, ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			out = append(out, ch)
			continue
		}
		if ch == '/' && i+1 < len(data) && data[i+1] == '/' {
			for i < len(data) && data[i] != '\n' {
				i++
			}
			out = append(out, '\n')
			continue
		}
		if ch == '/' && i+1 < len(data) && data[i+1] == '*' {
			i += 2
			for i+1 < len(data) && !(data[i] == '*' && data[i+1] == '/') {
				i++
			}
			i++
			continue
		}
		out = append(out, ch)
	}
	var cleaned []byte
	for i := 0; i < len(out); i++ {
		if out[i] == ',' {
			j := i + 1
			for j < len(out) && strings.ContainsRune(" \t\n\r", rune(out[j])) {
				j++
			}
			if j < len(out) && (out[j] == '}' || out[j] == ']') {
				continue
			}
		}
		cleaned = append(cleaned, out[i])
	}
	return cleaned
}

// Hint is one possible continuation of a pending chord prefix.
type Hint struct {
	Chord    Chord
	Binding  Binding
	Next     string // display key for the next chord
	Terminal bool   // true when this chord completes the command
}

// Match is the result of resolving a chord sequence.
type Match struct {
	Command string
	Args    []string
	Binding Binding
	Found   bool
	// Prefix is true when no command matched but longer bindings start with
	// the sequence, so the caller should keep waiting for another chord.
	Prefix bool
	Hints  []Hint
}

// Resolver evaluates bindings for the current context.
type Resolver struct {
	bindings []Binding
}

// NewResolver overlays user bindings on defaults. A user entry whose command is
// "-" removes matching default bindings (same key sequence and when clause; an
// empty when removes every default on that sequence).
func NewResolver(defaults, user []Binding) *Resolver {
	list := make([]Binding, len(defaults))
	copy(list, defaults)
	for _, u := range user {
		if u.Command == "-" {
			kept := list[:0]
			for _, d := range list {
				if sameKeys(d.Keys, u.Keys) && (u.When == "" || d.When == u.When) {
					continue
				}
				kept = append(kept, d)
			}
			list = kept
			continue
		}
		list = append(list, u)
	}
	return &Resolver{bindings: list}
}

func sameKeys(a, b []Chord) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Bindings returns a copy of the effective binding table.
func (r *Resolver) Bindings() []Binding {
	out := make([]Binding, len(r.bindings))
	copy(out, r.bindings)
	return out
}

// Resolve looks up seq in ctx. Later bindings win, so user overrides beat
// built-ins and more specific presets can be layered last.
func (r *Resolver) Resolve(seq []Chord, ctx Context) Match {
	if len(seq) == 0 {
		return Match{}
	}
	var hints []Hint
	seenHint := map[Chord]bool{}
	for i := len(r.bindings) - 1; i >= 0; i-- {
		b := r.bindings[i]
		if len(b.Keys) < len(seq) || !sameKeys(b.Keys[:len(seq)], seq) {
			continue
		}
		if !EvalWhen(b.When, ctx) {
			continue
		}
		if len(b.Keys) == len(seq) {
			return Match{Command: b.Command, Args: b.Args, Binding: b, Found: true}
		}
		next := b.Keys[len(seq)]
		if !seenHint[next] {
			seenHint[next] = true
			hints = append(hints, Hint{
				Chord:    next,
				Binding:  b,
				Next:     next.String(),
				Terminal: len(b.Keys) == len(seq)+1,
			})
		}
	}
	if len(hints) > 0 {
		return Match{Prefix: true, Hints: hints}
	}
	return Match{}
}

// BindingsFor returns bindings that could start with chord when the context
// currently has no pending prefix (used by the keybindings help view).
func (r *Resolver) ShortcutFor(command string, ctx Context) string {
	for i := len(r.bindings) - 1; i >= 0; i-- {
		b := r.bindings[i]
		if b.Command == command && EvalWhen(b.When, ctx) {
			return b.Label()
		}
	}
	return ""
}
