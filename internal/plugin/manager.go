package plugin

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Status is the lifecycle state of a discovered plugin.
type Status string

const (
	StatusDisabled        Status = "disabled"
	StatusPendingApproval Status = "pending-approval"
	StatusInactive        Status = "inactive" // registered, waiting for an activation event
	StatusActive          Status = "active"
	StatusError           Status = "error"
)

// ManagerStateFile is the plugin state file name under the config dir.
const ManagerStateFile = "plugins.json"

// ManagerOptions configures a Manager. Zero values pick safe defaults.
type ManagerOptions struct {
	ConfigDir      string
	Workspace      string
	SystemDir      string
	Builtin        fs.FS
	TrustWorkspace bool
	SafeMode       bool
	HostAPIVersion int
	HostVersion    string
	Budget         time.Duration
	MaxFailures    int
	// Notify receives user-facing notifications (level: info, warn, error).
	Notify func(level, message string)
	// ExecuteCommand lets Lua's oen.commands.execute reach host commands. When
	// nil, only commands in the plugin registry are executed.
	ExecuteCommand func(id string) (bool, error)
	// Output optionally shares an OutputStore with the host so plugin output
	// and host channels (lsp, search, formatter, ...) appear together in the
	// Output panel. Nil creates a private store.
	Output *OutputStore
}

// PermissionRequest is one requested permission shown in approval dialogs.
type PermissionRequest struct {
	Key         string
	Description string
	Scope       string // "all" or a comma separated scope list
}

// ApprovalRequest describes a plugin waiting for permission approval.
type ApprovalRequest struct {
	ID          string
	Name        string
	Version     string
	Permissions []PermissionRequest
}

// PluginInfo is a snapshot of one discovered plugin for UI and tests.
type PluginInfo struct {
	ID            string
	Name          string
	Version       string
	Description   string
	Author        string
	Source        Source
	Origin        string
	Status        Status
	Enabled       bool
	Approved      bool
	Registered    bool
	Activated     bool
	NeedsApproval bool
	Permissions   []PermissionRequest
	Warnings      []string
	Err           string
	Failures      int
}

// Entry is the manager's internal record of one plugin.
type Entry struct {
	Plugin     Discovered
	State      *PluginState
	Status     Status
	Registered bool
	Activated  bool
	Failures   int
	Err        string
	rt         *runtime
}

// ID returns the plugin id of the entry.
func (e *Entry) ID() string { return e.Plugin.Manifest.ID }

// Manager owns plugin discovery, approval, declarative contributions, lazy
// activation, command execution and failure isolation. It runs on the UI
// goroutine; Lua callbacks execute synchronously under an execution budget.
type Manager struct {
	opts      ManagerOptions
	registry  *Registry
	outputs   *OutputStore
	state     *State
	statePath string
	entries   map[string]*Entry
	order     []string
	pending   []string
	callDepth int
}

// NewManager creates a manager. Call Refresh to discover and load plugins.
func NewManager(opts ManagerOptions) *Manager {
	if opts.ConfigDir == "" {
		opts.ConfigDir = filepath.Join(os.TempDir(), "oen-plugins")
	}
	if opts.HostAPIVersion < 1 {
		opts.HostAPIVersion = APIVersion
	}
	if opts.HostVersion == "" {
		opts.HostVersion = HostVersion
	}
	outputs := opts.Output
	if outputs == nil {
		outputs = NewOutputStore(5000)
	}
	return &Manager{
		opts:      opts,
		registry:  NewRegistry(),
		outputs:   outputs,
		state:     NewState(),
		statePath: filepath.Join(opts.ConfigDir, ManagerStateFile),
		entries:   map[string]*Entry{},
	}
}

// Registry returns the declarative contributions of loaded plugins.
func (m *Manager) Registry() *Registry { return m.registry }

// Output returns the output channel store.
func (m *Manager) Output() *OutputStore { return m.outputs }

// StatePath returns the location of plugins.json.
func (m *Manager) StatePath() string { return m.statePath }

// Close releases every Lua runtime without touching persisted state. It is
// safe to call multiple times.
func (m *Manager) Close() {
	for _, id := range m.order {
		if e := m.entries[id]; e != nil && e.rt != nil {
			e.rt.close()
			e.rt = nil
			e.Activated = false
		}
	}
}

// Refresh (re)discovers and loads plugins from scratch, keeping the output
// history and persisted approvals. It returns startup warnings.
func (m *Manager) Refresh() []string {
	for _, id := range m.order {
		if e := m.entries[id]; e != nil {
			m.teardown(e)
		}
	}
	m.registry = NewRegistry()
	m.entries = map[string]*Entry{}
	m.order = nil
	m.pending = nil
	m.callDepth = 0

	var warnings []string
	if m.opts.SafeMode {
		m.outputs.Add(OutputLine{Channel: "plugins", Level: "info", Text: "safe mode: plugins are disabled"})
		return warnings
	}

	dirty := false
	st, err := LoadState(m.statePath)
	if err != nil {
		backup := BackupsPath(m.statePath)
		if rerr := os.Rename(m.statePath, backup); rerr != nil {
			warnings = append(warnings, fmt.Sprintf("plugins.json is unreadable (%v)", err))
		} else {
			warnings = append(warnings, fmt.Sprintf("plugins.json is unreadable (%v); old file kept at %s", err, backup))
		}
		st = NewState()
		dirty = true
	}
	m.state = st

	disc := Discover(DiscoverOptions{
		ConfigDir:      m.opts.ConfigDir,
		Workspace:      m.opts.Workspace,
		SystemDir:      m.opts.SystemDir,
		Builtin:        m.opts.Builtin,
		HostAPIVersion: m.opts.HostAPIVersion,
		HostVersion:    m.opts.HostVersion,
		TrustWorkspace: m.opts.TrustWorkspace,
	})
	warnings = append(warnings, disc.Warnings...)

	for _, p := range disc.Plugins {
		id := p.Manifest.ID
		ps, created := m.state.Ensure(id)
		changed := created
		if ps.Source != p.Source {
			ps.Source = p.Source
			changed = true
		}
		if ps.Version != p.Manifest.Version {
			ps.Version = p.Manifest.Version
			changed = true
		}
		// Built-in plugins are approved on first sight with their declared
		// permissions; users can still disable them or revoke permissions.
		if created && p.Source == SourceBuiltin && !p.Manifest.Permissions.Empty() {
			ps.Approved = true
			ps.Granted = clonePermissions(p.Manifest.Permissions)
		}
		if changed {
			dirty = true
		}
		e := &Entry{Plugin: p, State: ps, Status: StatusInactive}
		m.entries[id] = e
		m.order = append(m.order, id)
		for _, w := range p.Warnings {
			m.outputs.Add(OutputLine{Channel: "plugins", PluginID: id, Level: "warn", Text: id + ": " + w})
		}
	}
	if dirty {
		m.saveState()
	}
	for _, id := range m.order {
		m.reconcile(m.entries[id])
	}
	for _, w := range warnings {
		m.outputs.Add(OutputLine{Channel: "plugins", Level: "warn", Text: w})
	}
	return warnings
}

// reconcile moves an entry to the state implied by its persisted flags.
func (m *Manager) reconcile(e *Entry) {
	m.removePending(e.ID())
	e.Err = ""
	switch {
	case !e.State.Enabled:
		e.Status = StatusDisabled
	case NeedsApproval(e.Plugin.Manifest, e.State):
		e.Status = StatusPendingApproval
		m.addPending(e.ID())
	default:
		_ = m.registerAndMaybeActivate(e)
	}
}

// registerAndMaybeActivate registers declarative contributions and activates
// onStartup plugins. Lazy plugins stay registered but inactive.
func (m *Manager) registerAndMaybeActivate(e *Entry) error {
	if err := m.registry.Register(e.ID(), e.Plugin.Manifest.Contributes); err != nil {
		e.Status = StatusError
		e.Err = err.Error()
		text := fmt.Sprintf("%s: register contributions failed: %v", e.ID(), err)
		m.outputs.Add(OutputLine{Channel: "plugins", PluginID: e.ID(), Level: "error", Text: text})
		if m.opts.Notify != nil {
			m.opts.Notify("error", e.Plugin.Manifest.DisplayName()+": "+err.Error())
		}
		return err
	}
	e.Registered = true
	e.Status = StatusInactive
	if e.Plugin.Manifest.Main == "" {
		e.Status = StatusActive
		return nil
	}
	if wantsStartup(e.Plugin.Manifest) {
		return m.activateEntry(e)
	}
	return nil
}

// activateEntry loads the Lua entry script and marks the plugin active.
func (m *Manager) activateEntry(e *Entry) error {
	if e.rt != nil && e.Activated {
		e.Status = StatusActive
		return nil
	}
	if !e.Registered || !e.State.Enabled {
		return fmt.Errorf("plugin %s is not enabled", e.ID())
	}
	mf := e.Plugin.Manifest
	if mf.Main == "" {
		return fmt.Errorf("plugin %s has no main script", e.ID())
	}
	src, err := fs.ReadFile(e.Plugin.FS, mf.Main)
	if err != nil {
		return m.fail(e, "activation", err)
	}
	if len(src) > maxScriptSize {
		return m.fail(e, "activation", fmt.Errorf("script %s exceeds %d bytes", mf.Main, maxScriptSize))
	}
	env := HostEnv{
		WorkspaceRoot: m.opts.Workspace,
		Storage:       NewFileStorage(m.storagePath(e.ID())),
		Notify: func(level, msg string) {
			m.outputs.Add(OutputLine{Channel: e.ID(), PluginID: e.ID(), Level: level, Text: msg})
			if m.opts.Notify != nil {
				m.opts.Notify(level, mf.DisplayName()+": "+msg)
			}
		},
		Output: func(text string) {
			m.outputs.Add(OutputLine{Channel: e.ID(), PluginID: e.ID(), Level: "info", Text: text})
		},
		OnDenied: func(perm, detail string) {
			text := "permission denied: " + perm
			if detail != "" {
				text += " (" + detail + ")"
			}
			m.outputs.Add(OutputLine{Channel: e.ID(), PluginID: e.ID(), Level: "error", Text: text})
		},
		Execute: m.hostExecute,
	}
	rt := newRuntime(mf, clonePermissions(mf.Permissions), env, m.opts.Budget)
	if err := rt.activate(string(src), mf.Main); err != nil {
		rt.close()
		return m.fail(e, "activation", err)
	}
	e.rt = rt
	e.Activated = true
	e.Status = StatusActive
	e.Err = ""
	e.Failures = 0
	return nil
}

// hostExecute backs oen.commands.execute.
func (m *Manager) hostExecute(id string) (bool, error) {
	if m.opts.ExecuteCommand != nil {
		return m.opts.ExecuteCommand(id)
	}
	return m.ExecuteCommand(id)
}

// ExecuteCommand runs the command registered by a plugin. handled is false
// when no plugin provides the command. Lazy plugins activate on first use.
func (m *Manager) ExecuteCommand(id string) (handled bool, err error) {
	cmd, ok := m.registry.Command(id)
	if !ok {
		return false, nil
	}
	e := m.entries[cmd.PluginID]
	if e == nil {
		return false, fmt.Errorf("plugin %s is not loaded", cmd.PluginID)
	}
	if !e.State.Enabled {
		return false, fmt.Errorf("plugin %s is disabled", cmd.PluginID)
	}
	if e.rt == nil {
		if err := m.activateEntry(e); err != nil {
			return true, err
		}
	}
	if e.rt == nil || !e.Activated {
		return false, fmt.Errorf("command %q is not executable", id)
	}
	if m.callDepth >= 8 {
		return true, errors.New("command recursion limit reached")
	}
	m.callDepth++
	err = e.rt.callCommand(id)
	m.callDepth--
	if err != nil {
		m.fail(e, "command "+id, err)
		return true, err
	}
	e.Failures = 0
	e.Err = ""
	return true, nil
}

// fail records a plugin error, notifies the user and disables the plugin when
// the execution budget was exceeded or failures repeat.
func (m *Manager) fail(e *Entry, phase string, err error) error {
	e.Failures++
	e.Err = err.Error()
	text := fmt.Sprintf("%s: %s failed: %v", e.ID(), phase, err)
	m.outputs.Add(OutputLine{Channel: e.ID(), PluginID: e.ID(), Level: "error", Text: text})
	if m.opts.Notify != nil {
		m.opts.Notify("error", e.Plugin.Manifest.DisplayName()+": "+err.Error())
	}
	limit := m.opts.MaxFailures
	if limit <= 0 {
		limit = 3
	}
	if errors.Is(err, ErrBudget) {
		m.disableAfterFailure(e, fmt.Sprintf("disabled after exceeding the execution budget during %s", phase))
		return err
	}
	if e.Failures >= limit {
		m.disableAfterFailure(e, fmt.Sprintf("disabled after %d consecutive failures", e.Failures))
		return err
	}
	if phase == "activation" {
		if e.rt != nil {
			e.rt.close()
			e.rt = nil
		}
		e.Activated = false
		if e.State.Enabled {
			e.Status = StatusError
		}
	}
	return err
}

// disableAfterFailure tears the plugin down and persists Enabled=false.
func (m *Manager) disableAfterFailure(e *Entry, reason string) {
	m.teardown(e)
	e.State.Enabled = false
	e.Status = StatusDisabled
	e.Err = reason
	m.removePending(e.ID())
	m.saveState()
	text := e.ID() + ": " + reason
	m.outputs.Add(OutputLine{Channel: "plugins", PluginID: e.ID(), Level: "warn", Text: text})
	if m.opts.Notify != nil {
		m.opts.Notify("warn", e.Plugin.Manifest.DisplayName()+": "+reason)
	}
}

// teardown closes the runtime and removes the plugin's contributions.
func (m *Manager) teardown(e *Entry) {
	if e.rt != nil {
		e.rt.close()
		e.rt = nil
	}
	e.Activated = false
	if e.Registered || m.registry.HasPlugin(e.ID()) {
		m.registry.Unregister(e.ID())
		e.Registered = false
	}
}

// NextApproval returns the first plugin waiting for permission approval.
func (m *Manager) NextApproval() *ApprovalRequest {
	for _, id := range m.pending {
		e := m.entries[id]
		if e == nil || e.Status != StatusPendingApproval || !NeedsApproval(e.Plugin.Manifest, e.State) {
			continue
		}
		return &ApprovalRequest{
			ID:          id,
			Name:        e.Plugin.Manifest.DisplayName(),
			Version:     e.Plugin.Manifest.Version,
			Permissions: permissionRequests(e.Plugin.Manifest.Permissions),
		}
	}
	return nil
}

// Approve grants every requested permission to a pending plugin and loads it.
func (m *Manager) Approve(id string) error {
	e := m.entries[id]
	if e == nil {
		return fmt.Errorf("unknown plugin %q", id)
	}
	e.State.Approved = true
	e.State.Granted = clonePermissions(e.Plugin.Manifest.Permissions)
	e.State.Enabled = true
	e.Failures = 0
	e.Err = ""
	m.removePending(id)
	m.saveState()
	m.teardown(e)
	return m.registerAndMaybeActivate(e)
}

// Deny rejects a pending plugin and marks it disabled.
func (m *Manager) Deny(id string) error {
	e := m.entries[id]
	if e == nil {
		return fmt.Errorf("unknown plugin %q", id)
	}
	m.teardown(e)
	e.State.Enabled = false
	e.State.Approved = false
	e.State.Granted = NewPermissions(nil)
	e.Status = StatusDisabled
	e.Err = ""
	m.removePending(id)
	m.saveState()
	m.outputs.Add(OutputLine{Channel: "plugins", PluginID: id, Level: "warn", Text: id + ": permissions denied; plugin disabled"})
	return nil
}

// SetEnabled enables or disables a plugin. Enabling a plugin whose permissions
// are not granted yet queues it for approval again.
func (m *Manager) SetEnabled(id string, enabled bool) error {
	e := m.entries[id]
	if e == nil {
		return fmt.Errorf("unknown plugin %q", id)
	}
	if !enabled {
		if !e.State.Enabled && !e.Registered && e.Status == StatusDisabled {
			return nil
		}
		m.teardown(e)
		e.State.Enabled = false
		e.Status = StatusDisabled
		e.Err = ""
		m.removePending(id)
		m.saveState()
		m.outputs.Add(OutputLine{Channel: "plugins", PluginID: id, Level: "info", Text: id + ": disabled"})
		return nil
	}
	if e.State.Enabled && e.Registered {
		return nil
	}
	e.State.Enabled = true
	e.Failures = 0
	e.Err = ""
	m.saveState()
	if NeedsApproval(e.Plugin.Manifest, e.State) {
		m.removePending(id)
		e.Status = StatusPendingApproval
		m.addPending(id)
		return nil
	}
	m.teardown(e)
	return m.registerAndMaybeActivate(e)
}

// Enable enables a plugin.
func (m *Manager) Enable(id string) error { return m.SetEnabled(id, true) }

// Disable disables a plugin and removes its contributions immediately.
func (m *Manager) Disable(id string) error { return m.SetEnabled(id, false) }

// Trigger activates every enabled lazy plugin listening for event. Command
// activation is implicit and handled by ExecuteCommand.
func (m *Manager) Trigger(event string) {
	for _, id := range m.order {
		e := m.entries[id]
		if e == nil || !e.Registered || !e.State.Enabled || e.rt != nil || e.Plugin.Manifest.Main == "" {
			continue
		}
		if hasActivationEvent(e.Plugin.Manifest, event) {
			_ = m.activateEntry(e)
		}
	}
}

// Plugins returns a snapshot of every discovered plugin sorted by id.
func (m *Manager) Plugins() []PluginInfo {
	out := make([]PluginInfo, 0, len(m.order))
	for _, id := range m.order {
		if e := m.entries[id]; e != nil {
			out = append(out, m.info(e))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Plugin returns the snapshot for one plugin id.
func (m *Manager) Plugin(id string) (PluginInfo, bool) {
	e := m.entries[id]
	if e == nil {
		return PluginInfo{}, false
	}
	return m.info(e), true
}

func (m *Manager) info(e *Entry) PluginInfo {
	mf := e.Plugin.Manifest
	return PluginInfo{
		ID:            mf.ID,
		Name:          mf.DisplayName(),
		Version:       mf.Version,
		Description:   mf.Description,
		Author:        mf.Author,
		Source:        e.Plugin.Source,
		Origin:        e.Plugin.Origin,
		Status:        e.Status,
		Enabled:       e.State.Enabled,
		Approved:      e.State.Approved,
		Registered:    e.Registered,
		Activated:     e.Activated,
		NeedsApproval: NeedsApproval(mf, e.State),
		Permissions:   permissionRequests(mf.Permissions),
		Warnings:      append([]string(nil), e.Plugin.Warnings...),
		Err:           e.Err,
		Failures:      e.Failures,
	}
}

func (m *Manager) addPending(id string) {
	for _, existing := range m.pending {
		if existing == id {
			return
		}
	}
	m.pending = append(m.pending, id)
	sort.Strings(m.pending)
}

func (m *Manager) removePending(id string) {
	out := m.pending[:0]
	for _, existing := range m.pending {
		if existing != id {
			out = append(out, existing)
		}
	}
	m.pending = out
}

func (m *Manager) saveState() {
	if m.state == nil {
		return
	}
	if err := SaveState(m.statePath, m.state); err != nil {
		text := "cannot save plugins.json: " + err.Error()
		m.outputs.Add(OutputLine{Channel: "plugins", Level: "error", Text: text})
		if m.opts.Notify != nil {
			m.opts.Notify("error", text)
		}
	}
}

func (m *Manager) storagePath(id string) string {
	return filepath.Join(m.opts.ConfigDir, "plugin-data", id, "storage.json")
}

// --- pure helpers ---

func permissionRequests(p Permissions) []PermissionRequest {
	out := make([]PermissionRequest, 0, len(p.Values))
	for _, key := range p.Required() {
		out = append(out, PermissionRequest{
			Key:         key,
			Description: PermissionDescription(key),
			Scope:       p.Values[key].Summary(),
		})
	}
	return out
}

func clonePermissions(p Permissions) Permissions {
	out := Permissions{Values: make(map[string]PermissionValue, len(p.Values))}
	for k, v := range p.Values {
		if !v.Set {
			continue
		}
		c := v
		c.List = append([]string(nil), v.List...)
		out.Values[k] = c
	}
	return out
}

// activationEvents returns explicit events plus implicit command/view events.
func activationEvents(mf *Manifest) []string {
	out := append([]string(nil), mf.ActivationEvents...)
	for _, c := range mf.Contributes.Commands {
		out = append(out, "onCommand:"+c.ID)
	}
	for _, v := range mf.Contributes.Views {
		out = append(out, "onView:"+v.ID)
	}
	return out
}

// wantsStartup reports whether a plugin with a main script runs on startup.
// A script with no declared events or contributions defaults to onStartup.
func wantsStartup(mf *Manifest) bool {
	if mf.Main == "" {
		return false
	}
	if len(mf.ActivationEvents) == 0 && len(mf.Contributes.Commands) == 0 && len(mf.Contributes.Views) == 0 {
		return true
	}
	for _, ev := range mf.ActivationEvents {
		if ev == "onStartup" {
			return true
		}
	}
	return false
}

func hasActivationEvent(mf *Manifest, event string) bool {
	if event == "onStartup" {
		return wantsStartup(mf)
	}
	for _, ev := range activationEvents(mf) {
		if ev == event || (strings.HasSuffix(ev, ":*") && strings.HasPrefix(event, strings.TrimSuffix(ev, "*"))) {
			return true
		}
	}
	return false
}
