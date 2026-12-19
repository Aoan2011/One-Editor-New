package plugin

import (
	"fmt"
	"sort"
)

// RegisteredCommand is a command contribution together with its owner.
type RegisteredCommand struct {
	CommandContribution
	PluginID string
}

// RegisteredView is a view contribution together with its owner.
type RegisteredView struct {
	ViewContribution
	PluginID string
}

// RegisteredStatusItem is a status bar item together with its owner.
type RegisteredStatusItem struct {
	StatusBarItem
	PluginID string
}

// RegisteredTheme is a theme contribution together with its owner.
type RegisteredTheme struct {
	ThemeContribution
	PluginID string
}

// RegisteredLocale is a locale contribution together with its owner.
type RegisteredLocale struct {
	LocaleContribution
	PluginID string
}

// Registry holds the declarative contributions of all registered plugins. It
// is owned by the UI goroutine and never touched by plugin code directly.
type Registry struct {
	commands    map[string]RegisteredCommand
	views       map[string]RegisteredView
	statusItems map[string]RegisteredStatusItem
	themes      map[string]RegisteredTheme
	locales     map[string]RegisteredLocale
	plugins     map[string]bool
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{
		commands:    map[string]RegisteredCommand{},
		views:       map[string]RegisteredView{},
		statusItems: map[string]RegisteredStatusItem{},
		themes:      map[string]RegisteredTheme{},
		locales:     map[string]RegisteredLocale{},
		plugins:     map[string]bool{},
	}
}

// Register adds every contribution of pluginID atomically. On any conflict
// nothing is registered and an error is returned.
func (r *Registry) Register(pluginID string, c Contributions) error {
	if r.plugins[pluginID] {
		return fmt.Errorf("plugin %s is already registered", pluginID)
	}
	ids := map[string]string{}
	for id := range r.commands {
		ids[id] = r.commands[id].PluginID
	}
	for id := range r.views {
		ids[id] = r.views[id].PluginID
	}
	for id := range r.statusItems {
		ids[id] = r.statusItems[id].PluginID
	}
	claim := func(kind, id string) error {
		if prev, ok := ids[id]; ok {
			return fmt.Errorf("%s id %q is already provided by plugin %s", kind, id, prev)
		}
		ids[id] = pluginID
		return nil
	}
	for _, cmd := range c.Commands {
		if err := claim("command", cmd.ID); err != nil {
			return err
		}
	}
	for _, v := range c.Views {
		if err := claim("view", v.ID); err != nil {
			return err
		}
	}
	for _, s := range c.StatusBarItems {
		if err := claim("status bar item", s.ID); err != nil {
			return err
		}
	}
	for _, t := range c.Themes {
		if prev, ok := r.themes[t.Name]; ok {
			return fmt.Errorf("theme %q is already provided by plugin %s", t.Name, prev.PluginID)
		}
	}
	seenTheme := map[string]bool{}
	for _, t := range c.Themes {
		if seenTheme[t.Name] {
			return fmt.Errorf("theme %q is declared twice", t.Name)
		}
		seenTheme[t.Name] = true
	}
	for _, l := range c.Locales {
		if prev, ok := r.locales[l.Locale]; ok {
			return fmt.Errorf("locale %q is already provided by plugin %s", l.Locale, prev.PluginID)
		}
	}
	seenLocale := map[string]bool{}
	for _, l := range c.Locales {
		if seenLocale[l.Locale] {
			return fmt.Errorf("locale %q is declared twice", l.Locale)
		}
		seenLocale[l.Locale] = true
	}

	for _, cmd := range c.Commands {
		r.commands[cmd.ID] = RegisteredCommand{CommandContribution: cmd, PluginID: pluginID}
	}
	for _, v := range c.Views {
		r.views[v.ID] = RegisteredView{ViewContribution: v, PluginID: pluginID}
	}
	for _, s := range c.StatusBarItems {
		r.statusItems[s.ID] = RegisteredStatusItem{StatusBarItem: s, PluginID: pluginID}
	}
	for _, t := range c.Themes {
		r.themes[t.Name] = RegisteredTheme{ThemeContribution: t, PluginID: pluginID}
	}
	for _, l := range c.Locales {
		r.locales[l.Locale] = RegisteredLocale{LocaleContribution: l, PluginID: pluginID}
	}
	r.plugins[pluginID] = true
	return nil
}

// Unregister removes every contribution owned by pluginID.
func (r *Registry) Unregister(pluginID string) {
	for id, c := range r.commands {
		if c.PluginID == pluginID {
			delete(r.commands, id)
		}
	}
	for id, v := range r.views {
		if v.PluginID == pluginID {
			delete(r.views, id)
		}
	}
	for id, s := range r.statusItems {
		if s.PluginID == pluginID {
			delete(r.statusItems, id)
		}
	}
	for name, t := range r.themes {
		if t.PluginID == pluginID {
			delete(r.themes, name)
		}
	}
	for locale, l := range r.locales {
		if l.PluginID == pluginID {
			delete(r.locales, locale)
		}
	}
	delete(r.plugins, pluginID)
}

// HasPlugin reports whether pluginID currently has registered contributions.
func (r *Registry) HasPlugin(pluginID string) bool { return r.plugins[pluginID] }

// Command looks up a registered command by id.
func (r *Registry) Command(id string) (RegisteredCommand, bool) {
	c, ok := r.commands[id]
	return c, ok
}

// Commands returns all registered commands sorted by id.
func (r *Registry) Commands() []RegisteredCommand {
	out := make([]RegisteredCommand, 0, len(r.commands))
	for _, c := range r.commands {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Views returns all registered views sorted by id.
func (r *Registry) Views() []RegisteredView {
	out := make([]RegisteredView, 0, len(r.views))
	for _, v := range r.views {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// StatusItems returns all registered status bar items sorted by id.
func (r *Registry) StatusItems() []RegisteredStatusItem {
	out := make([]RegisteredStatusItem, 0, len(r.statusItems))
	for _, s := range r.statusItems {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Themes returns all registered themes sorted by name.
func (r *Registry) Themes() []RegisteredTheme {
	out := make([]RegisteredTheme, 0, len(r.themes))
	for _, t := range r.themes {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Locales returns all registered locales sorted by tag.
func (r *Registry) Locales() []RegisteredLocale {
	out := make([]RegisteredLocale, 0, len(r.locales))
	for _, l := range r.locales {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Locale < out[j].Locale })
	return out
}
