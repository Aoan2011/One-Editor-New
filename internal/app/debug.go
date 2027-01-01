package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/dap"
	"github.com/one-editor-new/one-editor-new/internal/langtools"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

const (
	debugStateStarting   = "starting"
	debugStateRunning    = "running"
	debugStateStopped    = "stopped"
	debugStateTerminated = "terminated"
)

// debugSession owns one DAP client connection and its session state.
type debugSession struct {
	target       dap.Target
	adapter      config.DebugAdapterConfig
	client       *dap.Client
	conn         io.ReadWriteCloser
	ctx          context.Context
	cancel       context.CancelFunc
	state        string
	stoppedState string
	threadID     int
	topFrame     *dap.StackFrame
	initCh       chan struct{}
	initOnce     sync.Once
	seq          int
}

// debugProcess is one entry of the pickProcess picker.
type debugProcess struct {
	PID  string
	Name string
}

// debugConfigToMap converts an adapter config to a generic map (used to build
// launch templates through dap.DefaultTargetsFromAdapter).
func debugConfigToMap(c config.DebugAdapterConfig) map[string]any {
	out := map[string]any{
		"command":   append([]string(nil), c.Command...),
		"transport": c.TransportOrDefault(),
	}
	if len(c.Configurations) > 0 {
		list := make([]any, 0, len(c.Configurations))
		for _, m := range c.Configurations {
			list = append(list, m)
		}
		out["configurations"] = list
	}
	if c.Provider != "" {
		out["provider"] = c.Provider
	}
	return out
}

func (a *App) debugAdapterEnabledKey(key string) bool {
	if len(a.cfg.Debug.Adapters) == 0 {
		return false
	}
	c, ok := a.cfg.Debug.Adapters[key]
	return ok && len(c.Command) > 0
}

func debugCatalogToolByID(id string) (langtools.Tool, bool) {
	for _, t := range langtools.DebugAdapters() {
		if t.ID == id || t.AdapterType == id {
			return t, true
		}
	}
	return langtools.Tool{}, false
}

// toggleDebugAdapter enables or disables a catalog debug adapter by writing
// or removing its debug.adapters entry.
func (a *App) toggleDebugAdapter(id string) bool {
	tool, ok := debugCatalogToolByID(id)
	if !ok {
		return false
	}
	key := tool.AdapterType
	if key == "" {
		key = tool.ID
	}
	enable := !a.debugAdapterEnabledKey(key)
	if enable {
		if a.cfg.Debug.Adapters == nil {
			a.cfg.Debug.Adapters = map[string]config.DebugAdapterConfig{}
		}
		a.cfg.Debug.Adapters[key] = tool.ToDebugConfig()
	} else {
		delete(a.cfg.Debug.Adapters, key)
		if len(a.cfg.Debug.Adapters) == 0 {
			a.cfg.Debug.Adapters = nil
		}
	}
	a.saveSettings()
	verb := "enabled"
	if !enable {
		verb = "disabled"
	}
	a.logDebugOutput("adapters", "info", "Language Tools: "+verb+" debug adapter "+key+" ("+tool.Name+")")
	a.toast(tool.Name+" "+verb, toastInfo)
	return true
}

// openDebugOutput opens the Output panel on the debug:<target> channel.
func (a *App) openDebugOutput(target string) {
	ch := outputDebugChannel(target)
	if target == "" {
		// Pick the first debug* channel when available.
		for _, name := range a.outputChannelNames() {
			if strings.HasPrefix(name, "debug") {
				ch = name
				break
			}
		}
	}
	names := a.outputChannelNames()
	for i, name := range names {
		if name == ch {
			a.panelChannel = i
			break
		}
	}
	a.panelScroll = 0
	a.panelFollow = true
	a.showPanelTab(panelOutput)
}

// refreshLaunchTargets reloads launch.json for the workspace root.
func (a *App) refreshLaunchTargets() {
	lf, err := dap.LoadLaunchFile(a.root)
	if errors.Is(err, dap.ErrNoLaunchFile) {
		a.debugTargets = nil
		a.debugLaunchPath = ""
		a.debugLaunchErr = ""
		return
	}
	if err != nil {
		a.debugTargets = nil
		a.debugLaunchPath = dap.FindLaunchFile(a.root)
		a.debugLaunchErr = err.Error()
		return
	}
	a.debugTargets = lf.Targets
	a.debugLaunchPath = lf.Path
	a.debugLaunchErr = ""
}

// debugConfigure opens the existing launch.json or shows the adapter picker
// used to create .oen/launch.json.
func (a *App) debugConfigure() {
	a.refreshLaunchTargets()
	if a.debugLaunchPath != "" && a.debugLaunchErr == "" {
		if err := a.OpenPath(a.debugLaunchPath); err != nil {
			a.toast("Cannot open launch.json: "+err.Error(), toastError)
			return
		}
		a.toast("Opened "+filepath.Base(a.debugLaunchPath), toastInfo)
		return
	}
	if a.debugLaunchPath != "" && a.debugLaunchErr != "" {
		if err := a.OpenPath(a.debugLaunchPath); err != nil {
			a.toast("Cannot open launch.json: "+err.Error(), toastError)
			return
		}
		a.toast("launch.json has errors — fix and press F5", toastWarn)
		return
	}
	a.openDebugAdapterPicker("Configure launch.json")
}

func (a *App) openDebugAdapterPicker(title string) {
	var items []PaletteItem
	seen := map[string]bool{}
	for _, key := range sortedDebugAdapterKeys(a.cfg.Debug.Adapters) {
		cfg := a.cfg.Debug.Adapters[key]
		label := key
		if tool, ok := debugToolByAdapterType(key); ok {
			label = tool.Name + " (" + key + ")"
		}
		seen[key] = true
		keyCopy := key
		items = append(items, PaletteItem{
			Label: label, Detail: strings.Join(cfg.Command, " "), Icon: "\uf04b", IconColor: "green",
			Run: func() { a.createLaunchForAdapterType(keyCopy) },
		})
	}
	for _, t := range langtools.DebugAdapters() {
		key := t.AdapterType
		if key == "" || seen[key] {
			continue
		}
		idCopy := t.ID
		items = append(items, PaletteItem{
			Label: t.Name + " (" + key + ")", Detail: t.Description, Icon: "\uf04b", IconColor: "blue",
			Run: func() { a.configureLaunchWithAdapterID(idCopy) },
		})
	}
	items = append(items, PaletteItem{
		Label: "Debug Adapters", Detail: "Open Language Tools → Debug", Icon: "\uf0ad", IconColor: "mauve",
		Run: func() { a.showLanguageTools(langToolsModeDebug) },
	})
	a.openPalette(title, "debugAdapters", items)
}

func sortedDebugAdapterKeys(m map[string]config.DebugAdapterConfig) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func debugToolByAdapterType(key string) (langtools.Tool, bool) {
	for _, t := range langtools.DebugAdapters() {
		if t.AdapterType == key {
			return t, true
		}
	}
	return langtools.Tool{}, false
}

// configureLaunchWithAdapterID enables the adapter if needed and creates
// .oen/launch.json from its configuration templates, then opens it.
func (a *App) configureLaunchWithAdapterID(id string) {
	tool, ok := debugCatalogToolByID(id)
	if !ok {
		a.createLaunchForAdapterType(id)
		return
	}
	key := tool.AdapterType
	if key == "" {
		key = tool.ID
	}
	if !a.debugAdapterEnabledKey(key) {
		if a.cfg.Debug.Adapters == nil {
			a.cfg.Debug.Adapters = map[string]config.DebugAdapterConfig{}
		}
		a.cfg.Debug.Adapters[key] = tool.ToDebugConfig()
		a.saveSettings()
	}
	a.createLaunchForAdapterType(key)
}

func (a *App) createLaunchForAdapterType(adapterType string) {
	a.refreshLaunchTargets()
	if a.debugLaunchPath != "" {
		if err := a.OpenPath(a.debugLaunchPath); err != nil {
			a.toast("Cannot open launch.json: "+err.Error(), toastError)
			return
		}
		return
	}
	cfg, ok := a.cfg.Debug.Adapters[adapterType]
	if !ok || len(cfg.Command) == 0 {
		a.toast("No debug adapter configured for "+adapterType, toastWarn)
		return
	}
	targets := dap.TargetsFromConfigurations(adapterType, cfg.Configurations)
	path, created, err := dap.CreateLaunchFile(a.root, targets)
	if err != nil {
		a.toast("Cannot create launch.json: "+err.Error(), toastError)
		return
	}
	a.refreshLaunchTargets()
	a.logDebugOutput("config", "info", fmt.Sprintf("launch.json %s: %s", map[bool]string{true: "created", false: "exists"}[created], path))
	if err := a.OpenPath(path); err != nil {
		a.toast("Created launch.json (open failed: "+err.Error()+")", toastWarn)
		return
	}
	a.toast("Created .oen/launch.json — edit it and press F5", toastInfo)
}

// debugStartOrContinue is the F5 command: continue a stopped session, or
// start the selected/first launch configuration.
func (a *App) debugStartOrContinue() {
	if s := a.debugSess; s != nil {
		switch s.state {
		case debugStateStopped:
			a.debugContinue()
			return
		case debugStateRunning, debugStateStarting:
			a.toast("Debug session is "+s.state, toastInfo)
			return
		}
	}
	a.refreshLaunchTargets()
	if a.debugLaunchErr != "" {
		a.showSidebarView(sidebarRun)
		a.toast("launch.json error: "+a.debugLaunchErr, toastError)
		return
	}
	if len(a.debugTargets) == 0 {
		a.showSidebarView(sidebarRun)
		a.toast("No launch configurations. Configure launch.json (P7) — press Ctrl+Shift+D", toastInfo)
		return
	}
	if len(a.debugTargets) == 1 {
		a.startDebugTarget(a.debugTargets[0])
		return
	}
	// Multiple targets: quick picker.
	items := make([]PaletteItem, 0, len(a.debugTargets))
	for i, t := range a.debugTargets {
		idx := i
		items = append(items, PaletteItem{
			Label: t.Name, Detail: t.Type + " · " + t.Request, Icon: "\uf04b", IconColor: "green",
			Run: func() { a.startDebugTarget(a.debugTargets[idx]) },
		})
	}
	a.openPalette("Select Debug Configuration", "debugTargets", items)
}

// startDebugTarget resolves pickProcess placeholders (via picker when needed)
// and starts a DAP session.
func (a *App) startDebugTarget(target dap.Target) {
	adapter, ok := a.cfg.DebugAdapter(target.Type)
	if !ok {
		if tool, found := debugToolByAdapterType(target.Type); found {
			key := tool.AdapterType
			if key == "" {
				key = tool.ID
			}
			if a.cfg.Debug.Adapters == nil {
				a.cfg.Debug.Adapters = map[string]config.DebugAdapterConfig{}
			}
			a.cfg.Debug.Adapters[key] = tool.ToDebugConfig()
			a.saveSettings()
			adapter, ok = a.cfg.DebugAdapter(target.Type)
		}
	}
	if !ok || len(adapter.Command) == 0 {
		a.toast("No debug adapter configured for type "+target.Type+" — enable one in Language Tools → Debug", toastWarn)
		a.showLanguageTools(langToolsModeDebug)
		return
	}
	if debugNeedsPickProcess(target.Arguments) && a.debugPickProcess == nil {
		procs := a.debugListProcesses()
		if len(procs) == 0 {
			a.toast("No processes available for pickProcess", toastWarn)
			return
		}
		items := make([]PaletteItem, 0, len(procs))
		for _, p := range procs {
			proc := p
			items = append(items, PaletteItem{
				Label: proc.Name, Detail: proc.PID, Icon: "\uf013", IconColor: "blue",
				Run: func() {
					a.finishStartDebugging(target, adapter, func() (string, error) { return proc.PID, nil })
				},
			})
		}
		a.openPalette("Select Process to Attach", "debugProcesses", items)
		return
	}
	a.finishStartDebugging(target, adapter, a.debugPickProcess)
}

func debugNeedsPickProcess(v any) bool {
	switch x := v.(type) {
	case string:
		return strings.Contains(x, "${command:pickProcess}")
	case map[string]any:
		for _, vv := range x {
			if debugNeedsPickProcess(vv) {
				return true
			}
		}
	case []any:
		for _, vv := range x {
			if debugNeedsPickProcess(vv) {
				return true
			}
		}
	}
	return false
}

func (a *App) finishStartDebugging(target dap.Target, adapter config.DebugAdapterConfig, pick func() (string, error)) {
	vars := dap.Variables{WorkspaceFolder: target.Folder, PickProcess: pick}
	if t := a.ActiveTab(); t != nil && t.Buf != nil && t.Buf.Doc.Path != "" {
		vars.File = t.Buf.Doc.Path
	}
	expanded, err := target.Expand(vars)
	if err != nil {
		a.logDebugOutput(target.Name, "error", "Launch configuration error: "+err.Error())
		a.toast("Launch configuration error: "+err.Error(), toastError)
		return
	}
	if s := a.debugSess; s != nil && s.state != debugStateTerminated {
		a.stopDebugSession(s, "restart")
	}
	ctx, cancel := context.WithCancel(context.Background())
	sess := &debugSession{
		target: expanded, adapter: adapter, ctx: ctx, cancel: cancel,
		state: debugStateStarting, initCh: make(chan struct{}),
	}
	a.debugSess = sess
	a.logDebugOutput(expanded.Name, "info", "Starting debug session: "+expanded.Name+" ("+expanded.Type+")")
	a.debugConnectAsync(sess)
}

func (a *App) debugStarter() func(ctx context.Context, target dap.Target, adapter config.DebugAdapterConfig, stderr func(string)) (io.ReadWriteCloser, error) {
	if a.debugStartConn != nil {
		return a.debugStartConn
	}
	return defaultDebugStartConn
}

func (a *App) debugConnectAsync(sess *debugSession) {
	starter := a.debugStarter()
	go func() {
		conn, err := starter(sess.ctx, sess.target, sess.adapter, func(line string) {
			a.Post(func() { a.logDebugOutput(sess.target.Name, "info", line) })
		})
		if err != nil {
			a.Post(func() {
				if a.debugSess != sess {
					return
				}
				sess.state = debugStateTerminated
				sess.cancel()
				a.logDebugOutput(sess.target.Name, "error", "Failed to start debug adapter: "+err.Error())
				a.toast("Debug adapter failed: "+err.Error(), toastError)
			})
			return
		}
		a.Post(func() {
			if a.debugSess != sess || sess.ctx.Err() != nil {
				_ = conn.Close()
				return
			}
			sess.conn = conn
			sess.client = dap.NewClient(conn, func(ev dap.Event) {
				a.Post(func() { a.handleDebugEvent(sess, ev) })
			})
			sess.client.SetReverseHandler(func(command string, arguments json.RawMessage) (any, string) {
				return nil, "reverse request " + command + " is not supported yet"
			})
			go a.runDebugHandshake(sess)
		})
	}()
}

func (a *App) runDebugHandshake(sess *debugSession) {
	client := sess.client
	ctx := sess.ctx
	caps, err := client.Initialize(ctx, dap.InitializeArguments{
		AdapterID: sess.target.Type, SupportsEvaluateForHovers: true,
		SupportsVariableType: true, SupportsVariablePaging: true,
		SupportsProgressReporting: true, SupportsInvalidatedEvent: true,
	})
	if err != nil {
		a.Post(func() { a.failDebugSession(sess, "initialize", err) })
		return
	}
	// The launch/attach request may not respond until configurationDone is sent,
	// so issue it concurrently and wait for the adapter's initialized event.
	launchDone := make(chan error, 1)
	go func() {
		var lerr error
		if sess.target.Request == "attach" {
			lerr = client.Attach(ctx, sess.target.Arguments)
		} else {
			lerr = client.Launch(ctx, sess.target.Arguments)
		}
		launchDone <- lerr
	}()
	select {
	case <-sess.initCh:
	case <-time.After(3 * time.Second):
		// Some adapters skip initialized; proceed once configurationDone is
		// supported. Otherwise the launch response timeout below reports it.
	case <-ctx.Done():
		return
	}
	if caps.SupportsConfigurationDoneRequest {
		if cerr := client.ConfigurationDone(ctx); cerr != nil {
			a.Post(func() { a.failDebugSession(sess, "configurationDone", cerr) })
			return
		}
	}
	select {
	case lerr := <-launchDone:
		if lerr != nil {
			a.Post(func() { a.failDebugSession(sess, sess.target.Request, lerr) })
			return
		}
	case <-ctx.Done():
		return
	case <-time.After(10 * time.Second):
		// Some adapters (attach listeners) keep the request open; treat the
		// session as started once configuration is done.
	}
	a.Post(func() {
		if a.debugSess != sess || sess.state == debugStateTerminated {
			return
		}
		sess.state = debugStateRunning
		a.logDebugOutput(sess.target.Name, "info", "Debug session started: "+sess.target.Name)
		a.toast("Debug session started: "+sess.target.Name, toastInfo)
	})
}

func (a *App) failDebugSession(sess *debugSession, phase string, err error) {
	if a.debugSess == sess {
		sess.state = debugStateTerminated
	}
	sess.cancel()
	if sess.client != nil {
		_ = sess.client.Close()
	}
	a.logDebugOutput(sess.target.Name, "error", fmt.Sprintf("Debug %s failed: %v", phase, err))
	a.toast(fmt.Sprintf("Debug %s failed: %v", phase, err), toastError)
}

func (a *App) handleDebugEvent(sess *debugSession, ev dap.Event) {
	if a.debugSess != sess {
		return
	}
	switch ev.Event {
	case "initialized":
		sess.initOnce.Do(func() { close(sess.initCh) })
	case "stopped":
		body, _ := dap.DecodeEventBody[dap.StoppedEventBody](ev)
		sess.state = debugStateStopped
		sess.stoppedState = body.Reason
		if body.ThreadID != 0 {
			sess.threadID = body.ThreadID
		}
		if sess.stoppedState == "" {
			sess.stoppedState = "paused"
		}
		a.logDebugOutput(sess.target.Name, "info", "Stopped: "+sess.stoppedState)
		a.toast("Paused: "+sess.stoppedState, toastInfo)
		a.requestDebugStack(sess)
	case "continued":
		sess.state = debugStateRunning
		sess.topFrame = nil
		a.logDebugOutput(sess.target.Name, "info", "Continued")
	case "output":
		body, ok := dap.DecodeEventBody[dap.OutputEventBody](ev)
		if !ok {
			return
		}
		level := "info"
		if body.Category == "stderr" || body.Category == "important" {
			level = "warn"
		}
		a.logDebugOutput(sess.target.Name, level, body.Output)
	case "terminated":
		a.logDebugOutput(sess.target.Name, "info", "Debug session terminated")
		if sess.state != debugStateTerminated {
			sess.state = debugStateTerminated
			a.toast("Debug session ended", toastInfo)
		}
		if sess.client != nil {
			_ = sess.client.Close()
		}
	case "exited":
		body, _ := dap.DecodeEventBody[struct {
			ExitCode int `json:"exitCode"`
		}](ev)
		a.logDebugOutput(sess.target.Name, "info", fmt.Sprintf("Debuggee exited with code %d", body.ExitCode))
	}
}

func (a *App) requestDebugStack(sess *debugSession) {
	if sess == nil || sess.client == nil {
		return
	}
	threadID := sess.threadID
	client := sess.client
	go func() {
		ctx, cancel := context.WithTimeout(sess.ctx, 3*time.Second)
		defer cancel()
		if threadID == 0 {
			if threads, err := client.Threads(ctx); err == nil && len(threads) > 0 {
				threadID = threads[0].ID
			}
		}
		if threadID == 0 {
			return
		}
		st, err := client.StackTrace(ctx, threadID, 0, 20)
		a.Post(func() {
			if a.debugSess != sess || err != nil {
				return
			}
			sess.threadID = threadID
			if len(st.StackFrames) > 0 {
				f := st.StackFrames[0]
				sess.topFrame = &f
			}
		})
	}()
}

func (a *App) debugContinue() {
	sess := a.debugSess
	if sess == nil || sess.state != debugStateStopped || sess.client == nil {
		a.toast("No stopped debug session", toastInfo)
		return
	}
	sess.state = debugStateRunning
	thread := sess.threadID
	client := sess.client
	go func() {
		ctx, cancel := context.WithTimeout(sess.ctx, 5*time.Second)
		defer cancel()
		_, err := client.Continue(ctx, thread)
		if err != nil {
			a.Post(func() { a.debugRequestFailed(sess, "continue", err) })
		}
	}()
}

func (a *App) debugRequestFailed(sess *debugSession, op string, err error) {
	a.logDebugOutput(sess.target.Name, "error", op+" failed: "+err.Error())
	a.toast(op+" failed: "+err.Error(), toastError)
}

func (a *App) debugStep(op string) {
	sess := a.debugSess
	if sess == nil || sess.state != debugStateStopped || sess.client == nil {
		a.toast("No stopped debug session — start debugging and stop at a breakpoint first", toastInfo)
		return
	}
	sess.state = debugStateRunning
	thread := sess.threadID
	client := sess.client
	go func() {
		ctx, cancel := context.WithTimeout(sess.ctx, 5*time.Second)
		defer cancel()
		var err error
		switch op {
		case "next":
			err = client.Next(ctx, thread)
		case "stepIn":
			err = client.StepIn(ctx, thread)
		case "stepOut":
			err = client.StepOut(ctx, thread)
		}
		if err != nil {
			a.Post(func() { a.debugRequestFailed(sess, op, err) })
		}
	}()
}

func (a *App) debugPause() {
	sess := a.debugSess
	if sess == nil || sess.state != debugStateRunning || sess.client == nil {
		a.toast("No running debug session to pause", toastInfo)
		return
	}
	thread := sess.threadID
	client := sess.client
	go func() {
		ctx, cancel := context.WithTimeout(sess.ctx, 5*time.Second)
		defer cancel()
		if err := client.Pause(ctx, thread); err != nil {
			a.Post(func() { a.debugRequestFailed(sess, "pause", err) })
		}
	}()
}

// debugRestart stops the active session and starts the same target again.
func (a *App) debugRestart() {
	sess := a.debugSess
	if sess == nil {
		a.debugStartOrContinue()
		return
	}
	target := sess.target
	a.stopDebugSession(sess, "restarting")
	a.startDebugTarget(target)
}

func (a *App) debugStop() {
	sess := a.debugSess
	if sess == nil {
		a.toast("No active debug session", toastInfo)
		return
	}
	a.stopDebugSession(sess, "stopped")
}

func (a *App) stopDebugSession(sess *debugSession, reason string) {
	if sess == nil {
		return
	}
	if sess.state == debugStateTerminated && a.debugSess != sess {
		return
	}
	sess.state = debugStateTerminated
	if a.debugSess == sess {
		a.debugSess = nil
	}
	sess.cancel()
	client := sess.client
	name := sess.target.Name
	a.logDebugOutput(name, "info", "Debug session "+reason)
	if client != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = client.Disconnect(ctx, true)
			_ = client.Close()
		}()
	} else if sess.conn != nil {
		_ = sess.conn.Close()
	}
	a.toast("Debugging stopped", toastInfo)
}

// CloseDebug terminates any active debug session; called on shutdown/tests.
func (a *App) CloseDebug() {
	if s := a.debugSess; s != nil {
		a.stopDebugSession(s, "shutdown")
	}
}

// --- Run sidebar model and UI ---

// runRow is one selectable row in the Run and Debug sidebar.
type runRow struct {
	Kind        string // "session", "action", "target", "error"
	Label       string
	Detail      string
	Action      string
	TargetIndex int
	Icon        string
	Color       string
}

func (a *App) runRows() []runRow {
	var rows []runRow
	if s := a.debugSess; s != nil {
		icon, color := "◌", "yellow"
		switch s.state {
		case debugStateRunning:
			icon, color = "▶", "green"
		case debugStateStopped:
			icon, color = "●", "yellow"
		case debugStateTerminated:
			icon, color = "■", "red"
		}
		detail := s.target.Type
		if s.state == debugStateStopped && s.topFrame != nil && s.topFrame.Source != nil && s.topFrame.Source.Path != "" {
			detail = fmt.Sprintf("%s:%d", filepath.Base(s.topFrame.Source.Path), s.topFrame.Line)
		} else if s.state == debugStateStopped && s.stoppedState != "" {
			detail = s.stoppedState
		}
		rows = append(rows, runRow{Kind: "session", Label: s.target.Name, Detail: detail, Action: "output", Icon: icon, Color: color})
		switch s.state {
		case debugStateStopped:
			rows = append(rows,
				runRow{Kind: "action", Label: "Continue", Detail: "F5", Action: "continue", Icon: "\uf04b", Color: "green"},
				runRow{Kind: "action", Label: "Step Over", Detail: "F10", Action: "next", Icon: "\uf051", Color: "blue"},
				runRow{Kind: "action", Label: "Step Into", Detail: "F11", Action: "stepIn", Icon: "\uf063", Color: "blue"},
				runRow{Kind: "action", Label: "Step Out", Detail: "Shift+F11", Action: "stepOut", Icon: "\uf062", Color: "blue"},
				runRow{Kind: "action", Label: "Stop", Detail: "Shift+F5", Action: "stop", Icon: "■", Color: "red"},
			)
		case debugStateRunning:
			rows = append(rows,
				runRow{Kind: "action", Label: "Pause", Detail: "Pause", Action: "pause", Icon: "❚❚", Color: "yellow"},
				runRow{Kind: "action", Label: "Stop", Detail: "Shift+F5", Action: "stop", Icon: "■", Color: "red"},
			)
		case debugStateStarting:
			rows = append(rows, runRow{Kind: "action", Label: "Stop", Detail: "Shift+F5", Action: "stop", Icon: "■", Color: "red"})
		}
	}
	rows = append(rows, runRow{Kind: "action", Label: "Start Debugging", Detail: "F5", Action: "start", Icon: "\uf04b", Color: "green"})
	if len(a.debugTargets) > 0 {
		rows = append(rows, runRow{Kind: "header", Label: "LAUNCH CONFIGURATIONS"})
		for i, t := range a.debugTargets {
			rows = append(rows, runRow{
				Kind: "target", Label: t.Name, Detail: t.Type + " · " + t.Request,
				Action: "target", TargetIndex: i, Icon: "\uf04b", Color: "green",
			})
		}
	}
	rows = append(rows,
		runRow{Kind: "action", Label: "Configure launch.json…", Detail: "Configure", Action: "configure", Icon: "\uf013", Color: "yellow"},
		runRow{Kind: "action", Label: "Debug Adapters", Detail: "Language Tools", Action: "adapters", Icon: "\uf0ad", Color: "mauve"},
	)
	return rows
}

func (a *App) activateRunRow(idx int) {
	rows := a.runRows()
	if idx < 0 || idx >= len(rows) {
		return
	}
	r := rows[idx]
	if r.Kind == "header" {
		return
	}
	switch r.Action {
	case "target":
		if r.TargetIndex >= 0 && r.TargetIndex < len(a.debugTargets) {
			a.startDebugTarget(a.debugTargets[r.TargetIndex])
		}
	case "start":
		a.debugStartOrContinue()
	case "continue":
		a.debugContinue()
	case "pause":
		a.debugPause()
	case "next", "stepIn", "stepOut":
		a.debugStep(r.Action)
	case "stop":
		a.debugStop()
	case "configure":
		a.debugConfigure()
	case "adapters":
		a.showLanguageTools(langToolsModeDebug)
	case "output":
		if a.debugSess != nil {
			a.openDebugOutput(a.debugSess.target.Name)
		} else {
			a.openDebugOutput("")
		}
	}
}

func (a *App) handleRunSideKey(ev *tcell.EventKey) bool {
	switch ev.Key() {
	case tcell.KeyEscape:
		a.focus = focusEditor
		return true
	case tcell.KeyUp:
		a.sideSel = max(0, a.sideSel-1)
		return true
	case tcell.KeyDown:
		a.sideSel = min(max(0, a.sideCount()-1), a.sideSel+1)
		return true
	case tcell.KeyPgUp:
		a.sideSel = max(0, a.sideSel-8)
		return true
	case tcell.KeyPgDn:
		a.sideSel = min(max(0, a.sideCount()-1), a.sideSel+8)
		return true
	case tcell.KeyEnter:
		a.activateRunRow(a.sideSel)
		return true
	case tcell.KeyRune:
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return false
		}
		switch ev.Str() {
		case "k":
			a.sideSel = max(0, a.sideSel-1)
		case "j":
			a.sideSel = min(max(0, a.sideCount()-1), a.sideSel+1)
		case "r":
			a.refreshLaunchTargets()
			a.toast("Launch configurations reloaded", toastInfo)
		case "o", " ":
			a.activateRunRow(a.sideSel)
		case "c":
			a.debugConfigure()
		default:
			return false
		}
		return true
	}
	return false
}

// drawRunPane paints the Run and Debug sidebar view: optional no-config hint,
// session status/actions, launch targets and configure/adapters entries.
func (a *App) drawRunPane(c *ui.Canvas, r Rect) {
	th := a.th
	bg := th.SidebarBg.GetBackground()
	if r.H < 1 {
		return
	}
	a.geom.sideRowRects = a.geom.sideRowRects[:0]
	top := r.Y
	rows := a.runRows()
	if len(a.debugTargets) == 0 {
		msg := "No launch configurations."
		if a.debugLaunchErr != "" {
			msg = "launch.json: invalid"
		}
		if top < r.Y+r.H {
			c.Put(r.X+2, top, r.W-3, ui.Fit(msg, r.W-3), th.SidebarMuted.Background(bg))
			if a.debugLaunchErr != "" && top+1 < r.Y+r.H {
				c.Put(r.X+2, top+1, r.W-3, ui.Fit(a.debugLaunchErr, r.W-3), th.SidebarMuted.Background(bg))
				top++
			}
			top++
		}
	}
	reserve := 2
	if r.H < 8 {
		reserve = 0
	}
	rowsTop := top
	visible := r.Y + r.H - reserve - rowsTop
	if visible < 1 {
		visible = max(1, r.Y+r.H-rowsTop)
	}
	// Keep headers visible; clamp selection against selectable rows.
	a.clampSideSel(visible)
	start := 0
	if a.sideScroll > 0 {
		start = min(a.sideScroll, max(0, len(rows)-1))
	}
	end := min(len(rows), start+visible)
	// Prefer showing the selected row when scrolled.
	if a.sideSel >= end && a.sideSel >= 0 {
		start = max(0, a.sideSel-visible+1)
		end = min(len(rows), start+visible)
	}
	for i := start; i < end; i++ {
		row := rows[i]
		y := rowsTop + (i - start)
		if y >= r.Y+r.H-reserve {
			break
		}
		if row.Kind == "header" {
			c.Put(r.X+2, y, r.W-3, ui.Fit(row.Label, r.W-3), th.SidebarMuted.Background(bg).Bold(true))
			continue
		}
		rect := Rect{X: r.X, Y: y, W: r.W, H: 1}
		a.geom.sideRowRects = append(a.geom.sideRowRects, rect)
		rowBg := bg
		textSt := th.SidebarText.Background(bg)
		muted := th.SidebarMuted.Background(bg)
		if i == a.sideSel {
			c.Fill(r.X, y, r.W, 1, th.SidebarSelected)
			rowBg = th.SidebarSelected.GetBackground()
			textSt = th.SidebarSelected.Background(rowBg)
			muted = th.SidebarSelectedMute
			if a.focus == focusExplorer {
				c.Set(r.X, y, glyphTabAccent, th.TabAccent.Background(rowBg))
			}
		}
		icon := row.Icon
		if icon == "" {
			icon = "▸"
		}
		color := row.Color
		if color == "" {
			color = "blue"
		}
		c.Set(r.X+2, y, icon, a.iconStyle(color).Background(rowBg))
		detail := row.Detail
		maxDetailW := max(0, r.W-12)
		if maxDetailW > 0 && ui.Width(detail) > maxDetailW {
			detail = ui.Fit(detail, maxDetailW)
		}
		detailW := ui.Width(detail)
		if detailW > 0 && detailW <= maxDetailW {
			c.PutRight(y, r.X+r.W-2, detail, muted)
			detailW++
		} else {
			detailW = 0
		}
		nameX := r.X + 4
		nameW := max(0, r.X+r.W-2-detailW-nameX)
		if nameW > 0 {
			c.Put(nameX, y, nameW, ui.Fit(row.Label, nameW), textSt)
		}
	}
	if reserve == 2 {
		hint := " F5 start/continue · F10/F11/⇧F11 step "
		if a.debugSess != nil && a.debugSess.state == debugStateStopped {
			hint = " F5 continue · F10 step · ⇧F5 stop "
		}
		c.PutRight(r.Y+r.H-1, r.X+r.W-2, hint, th.SidebarMuted.Background(bg))
	}
}

func (a *App) openRunRowMenu(row runRow, mx, my int) {
	var items []menuItem
	switch row.Kind {
	case "target":
		items = append(items, menuItem{Label: "Start Debugging", Run: func() {
			if row.TargetIndex >= 0 && row.TargetIndex < len(a.debugTargets) {
				a.startDebugTarget(a.debugTargets[row.TargetIndex])
			}
		}})
		items = append(items, menuItem{Label: "Copy Name", Run: func() {
			a.setClipboard(row.Label)
			a.toast("Copied: "+row.Label, toastInfo)
		}})
		items = append(items, menuItem{Separator: true})
	case "session":
		items = append(items, menuItem{Label: "Show Debug Output", Run: func() { a.openDebugOutput(a.debugSessTargetName()) }})
		items = append(items, menuItem{Label: "Stop Debugging", Run: a.debugStop})
		items = append(items, menuItem{Separator: true})
	case "action":
		switch row.Action {
		case "continue":
			items = append(items, menuItem{Label: "Continue", Run: a.debugContinue})
		case "next", "stepIn", "stepOut":
			label := map[string]string{"next": "Step Over", "stepIn": "Step Into", "stepOut": "Step Out"}[row.Action]
			op := row.Action
			items = append(items, menuItem{Label: label, Run: func() { a.debugStep(op) }})
		case "pause":
			items = append(items, menuItem{Label: "Pause", Run: a.debugPause})
		case "stop":
			items = append(items, menuItem{Label: "Stop Debugging", Run: a.debugStop})
		case "configure":
			items = append(items, menuItem{Label: "Configure launch.json…", Run: a.debugConfigure})
		case "adapters":
			items = append(items, menuItem{Label: "Show Debug Adapters", Run: func() { a.showLanguageTools(langToolsModeDebug) }})
		case "start":
			items = append(items, menuItem{Label: "Start Debugging", Run: a.debugStartOrContinue})
		}
		if len(items) > 0 {
			items = append(items, menuItem{Separator: true})
		}
	}
	items = append(items, a.openRunPaneMenuItems()...)
	a.openContextMenu("Run and Debug — "+row.Label, items, mx, my)
}

func (a *App) debugSessTargetName() string {
	if a.debugSess != nil {
		return a.debugSess.target.Name
	}
	return ""
}

func (a *App) openRunPaneMenuItems() []menuItem {
	items := []menuItem{
		{Label: "Start Debugging", Hint: "F5", Run: a.debugStartOrContinue},
		{Label: "Stop Debugging", Hint: "Shift+F5", Run: a.debugStop, Disabled: a.debugSess == nil || a.debugSess.state == debugStateTerminated},
		{Label: "Configure launch.json…", Run: a.debugConfigure},
		{Label: "Reload Launch Configurations", Run: func() { a.refreshLaunchTargets(); a.toast("Launch configurations reloaded", toastInfo) }},
		{Separator: true},
		{Label: "Show Debug Output", Run: func() { a.openDebugOutput(a.debugSessTargetName()) }},
		{Label: "Debug Adapters", Run: func() { a.showLanguageTools(langToolsModeDebug) }},
	}
	return items
}

func (a *App) openRunPaneMenu(mx, my int) {
	a.openContextMenu("Run and Debug", a.openRunPaneMenuItems(), mx, my)
}

func (a *App) openDebugRunMenu(mx, my int) {
	a.openContextMenu("Run and Debug", a.openRunPaneMenuItems(), mx, my)
}

// --- adapter launching ---

func defaultDebugStartConn(ctx context.Context, target dap.Target, adapter config.DebugAdapterConfig, stderr func(string)) (io.ReadWriteCloser, error) {
	argv := slices.Clone(adapter.Command)
	transport := adapter.TransportOrDefault()
	vars := dap.Variables{WorkspaceFolder: target.Folder}
	expandStr := func(s string) string {
		out, err := dap.ExpandArguments(map[string]any{"v": s}, vars)
		if err != nil {
			return s
		}
		v, _ := out["v"].(string)
		return v
	}
	cwd := target.Folder
	if adapter.Cwd != "" {
		cwd = expandStr(adapter.Cwd)
	}
	env := map[string]string{}
	for k, v := range adapter.Env {
		env[k] = expandStr(v)
	}
	switch transport {
	case "tcp":
		addr := expandStr(adapter.Address)
		if addr == "" {
			return nil, fmt.Errorf("debug adapter transport tcp requires address")
		}
		return dap.ConnectNetwork(ctx, "tcp", addr)
	case "server":
		port := freeLocalPort()
		if port == 0 {
			return nil, fmt.Errorf("cannot allocate local debug port")
		}
		for i := range argv {
			argv[i] = strings.ReplaceAll(argv[i], "${port}", strconv.Itoa(port))
		}
		proc, err := dap.StartProcess(ctx, argv, cwd, env, stderr)
		if err != nil {
			return nil, err
		}
		dialCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		conn, err := dap.ConnectNetwork(dialCtx, "tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			_ = proc.Close()
			return nil, err
		}
		return &multiCloser{rw: conn, extra: proc}, nil
	case "listen":
		var re *regexp.Regexp
		if adapter.AddressPattern != "" {
			compiled, err := regexp.Compile(adapter.AddressPattern)
			if err != nil {
				return nil, fmt.Errorf("invalid addressPattern: %w", err)
			}
			re = compiled
		}
		addrCh := make(chan string, 1)
		wrap := func(line string) {
			if stderr != nil {
				stderr(line)
			}
			if re != nil && len(addrCh) == 0 {
				if m := re.FindStringSubmatch(line); len(m) > 1 {
					select {
					case addrCh <- strings.TrimSpace(m[1]):
					default:
					}
				}
			}
		}
		proc, err := dap.StartProcess(ctx, argv, cwd, env, wrap)
		if err != nil {
			return nil, err
		}
		var addr string
		select {
		case addr = <-addrCh:
		case <-time.After(8 * time.Second):
			_ = proc.Close()
			return nil, fmt.Errorf("timed out waiting for adapter listen address")
		case <-ctx.Done():
			_ = proc.Close()
			return nil, ctx.Err()
		}
		network := "tcp"
		if rest, ok := strings.CutPrefix(addr, "unix:"); ok {
			network, addr = "unix", rest
		}
		conn, err := dap.ConnectNetwork(ctx, network, addr)
		if err != nil {
			_ = proc.Close()
			return nil, err
		}
		return &multiCloser{rw: conn, extra: proc}, nil
	default: // stdio
		return dap.StartProcess(ctx, argv, cwd, env, stderr)
	}
}

type multiCloser struct {
	rw    io.ReadWriteCloser
	extra io.Closer
}

func (m *multiCloser) Read(p []byte) (int, error)  { return m.rw.Read(p) }
func (m *multiCloser) Write(p []byte) (int, error) { return m.rw.Write(p) }
func (m *multiCloser) Close() error {
	err := m.rw.Close()
	if m.extra != nil {
		_ = m.extra.Close()
	}
	return err
}

func freeLocalPort() int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0
	}
	defer ln.Close()
	_, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		return 0
	}
	port, _ := strconv.Atoi(portStr)
	return port
}

// debugListProcesses lists processes for pickProcess; tests may override.
func (a *App) debugListProcesses() []debugProcess {
	if a.debugProcessList != nil {
		return a.debugProcessList()
	}
	return listDebugProcessesOS()
}

func listDebugProcessesOS() []debugProcess {
	var out []debugProcess
	if strings.EqualFold(os.Getenv("GOOS"), "windows") || filepath.Separator == '\\' {
		raw, err := exec.Command("tasklist", "/FO", "CSV", "/NH").Output()
		if err != nil {
			return nil
		}
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "\"") {
				continue
			}
			parts := strings.Split(line, "\",\"")
			if len(parts) < 2 {
				continue
			}
			name := strings.Trim(parts[0], "\"")
			pid := strings.Trim(parts[1], "\"")
			if name != "" && pid != "" {
				out = append(out, debugProcess{PID: pid, Name: name})
			}
		}
		return out
	}
	raw, err := exec.Command("ps", "-eo", "pid=,comm=").Output()
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			out = append(out, debugProcess{PID: fields[0], Name: strings.Join(fields[1:], " ")})
		}
	}
	return out
}
