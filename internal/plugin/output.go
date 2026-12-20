package plugin

import (
	"sort"
	"sync"
	"time"
)

// OutputLine is one line written to the plugin output channels.
type OutputLine struct {
	Channel  string    `json:"channel"`
	PluginID string    `json:"pluginId,omitempty"`
	Level    string    `json:"level"` // info, warn or error
	Text     string    `json:"text"`
	At       time.Time `json:"at"`
}

// OutputStore is a bounded, thread-safe ring of output lines grouped by
// channel. Channel "plugins" carries host diagnostics; each plugin logs to a
// channel named after its id.
type OutputStore struct {
	mu    sync.Mutex
	lines []OutputLine
	max   int
}

// NewOutputStore returns a store that keeps the most recent max lines.
func NewOutputStore(max int) *OutputStore {
	if max <= 0 {
		max = 5000
	}
	return &OutputStore{max: max}
}

// Add appends a line, stamping the time when it is zero.
func (o *OutputStore) Add(line OutputLine) {
	if line.Level == "" {
		line.Level = "info"
	}
	if line.At.IsZero() {
		line.At = time.Now()
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.lines = append(o.lines, line)
	if len(o.lines) > o.max {
		o.lines = append([]OutputLine(nil), o.lines[len(o.lines)-o.max:]...)
	}
}

// Lines returns a copy of every stored line in arrival order.
func (o *OutputStore) Lines() []OutputLine {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]OutputLine(nil), o.lines...)
}

// Channel returns the lines of one channel in arrival order.
func (o *OutputStore) Channel(name string) []OutputLine {
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []OutputLine
	for _, l := range o.lines {
		if l.Channel == name {
			out = append(out, l)
		}
	}
	return out
}

// Channels lists channel names in sorted order.
func (o *OutputStore) Channels() []string {
	o.mu.Lock()
	seen := map[string]bool{}
	for _, l := range o.lines {
		seen[l.Channel] = true
	}
	o.mu.Unlock()
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// ClearChannel removes every line of one channel.
func (o *OutputStore) ClearChannel(name string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	kept := o.lines[:0]
	for _, l := range o.lines {
		if l.Channel != name {
			kept = append(kept, l)
		}
	}
	o.lines = kept
}

// Clear removes every stored line.
func (o *OutputStore) Clear() {
	o.mu.Lock()
	o.lines = nil
	o.mu.Unlock()
}
