package plugin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	lua "github.com/yuin/gopher-lua"

	"github.com/one-editor-new/one-editor-new/internal/finder"
)

// ErrBudget is returned when a plugin callback exceeds its execution budget.
var ErrBudget = errors.New("plugin execution budget exceeded")

const (
	defaultBudget    = 2 * time.Second
	maxScriptSize    = 256 << 10
	maxReadFileSize  = 2 << 20
	maxOutputMessage = 2000
)

// HostEnv is the set of host callbacks a plugin runtime may reach after the
// permission gateway allows an operation.
type HostEnv struct {
	WorkspaceRoot string
	Storage       Storage
	Notify        func(level, message string)
	Output        func(text string)
	OnDenied      func(permission, detail string)
	Execute       func(id string) (bool, error)
}

// runtime is one active Lua sandbox belonging to a single plugin.
type runtime struct {
	m        *Manifest
	perms    Permissions
	env      HostEnv
	L        *lua.LState
	handlers map[string]*lua.LFunction
	budget   time.Duration
	closed   bool
	depth    int // >0 while a Lua callback is running; nested calls reuse its deadline
}

// newRuntime creates a sandboxed Lua state exposed through the oen module.
func newRuntime(m *Manifest, perms Permissions, env HostEnv, budget time.Duration) *runtime {
	if budget <= 0 {
		budget = defaultBudget
	}
	r := &runtime{m: m, perms: perms, env: env, handlers: map[string]*lua.LFunction{}, budget: budget}
	L := lua.NewState(lua.Options{SkipOpenLibs: true, CallStackSize: 256, RegistrySize: 2048})
	for _, lib := range []struct {
		name string
		fn   lua.LGFunction
	}{
		{lua.BaseLibName, lua.OpenBase},
		{lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString},
		{lua.MathLibName, lua.OpenMath},
	} {
		if err := L.CallByParam(lua.P{Fn: L.NewFunction(lib.fn), NRet: 0, Protect: true}, lua.LString(lib.name)); err != nil {
			// Library opening only fails on catastrophic state corruption.
			panic(fmt.Sprintf("plugin runtime: open %s: %v", lib.name, err))
		}
	}
	// The sandbox has no file system, process, package or debug access.
	for _, name := range []string{"dofile", "loadfile", "load", "loadstring"} {
		L.SetGlobal(name, lua.LNil)
	}
	r.L = L
	L.SetGlobal("print", L.NewFunction(r.luaPrint))
	oenTable := r.buildAPI()
	L.SetGlobal("require", L.NewFunction(func(L *lua.LState) int {
		name := L.CheckString(1)
		if name == "oen" {
			L.Push(oenTable)
			return 1
		}
		L.RaiseError("module %q not found", name)
		return 0
	}))
	return r
}

// activate runs the plugin entry script under the execution budget.
func (r *runtime) activate(source, name string) error {
	if len(source) > maxScriptSize {
		return fmt.Errorf("script %s exceeds %d bytes", name, maxScriptSize)
	}
	fn, err := r.L.Load(strings.NewReader(source), "@"+name)
	if err != nil {
		return err
	}
	return r.call(fn)
}

// call invokes a Lua function with a fresh context deadline. Calls nested
// inside a host callback (for example commands.execute from Lua) reuse the
// outer deadline instead of swapping the LState context mid-call.
func (r *runtime) call(fn *lua.LFunction, args ...lua.LValue) error {
	if r.closed {
		return errors.New("plugin runtime is closed")
	}
	if r.depth > 0 {
		r.depth++
		defer func() { r.depth-- }()
		return r.L.CallByParam(lua.P{Fn: fn, NRet: 0, Protect: true}, args...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), r.budget)
	defer cancel()
	r.L.SetContext(ctx)
	defer r.L.RemoveContext()
	r.depth++
	defer func() { r.depth-- }()
	err := r.L.CallByParam(lua.P{Fn: fn, NRet: 0, Protect: true}, args...)
	if err != nil && ctx.Err() != nil {
		return fmt.Errorf("%w (%s)", ErrBudget, r.budget)
	}
	return err
}

// callCommand runs the Lua handler registered for a contributed command.
func (r *runtime) callCommand(id string) error {
	if r.closed {
		return errors.New("plugin runtime is closed")
	}
	fn, ok := r.handlers[id]
	if !ok {
		return fmt.Errorf("command %q has no handler (register one with oen.commands.register)", id)
	}
	return r.call(fn)
}

// close releases the Lua state.
func (r *runtime) close() {
	if r.closed {
		return
	}
	r.closed = true
	r.handlers = map[string]*lua.LFunction{}
	if r.L != nil {
		r.L.Close()
	}
}

// --- permission gateway ---

func (r *runtime) deny(L *lua.LState, key, detail string) {
	if r.env.OnDenied != nil {
		r.env.OnDenied(key, detail)
	}
	if detail != "" {
		L.RaiseError("permission denied: %s (%s)", key, detail)
	} else {
		L.RaiseError("permission denied: %s", key)
	}
}

// need checks a boolean permission and raises a Lua error when missing.
func (r *runtime) need(L *lua.LState, key string) {
	pv, ok := r.perms.Values[key]
	if !ok || !pv.Set || !pv.All {
		r.deny(L, key, "")
	}
}

// allowPath checks a scoped path permission, raising when the path is not
// covered by the granted scope.
func (r *runtime) allowPath(L *lua.LState, key, rel string) {
	if !r.perms.AllowsPath(key, rel) {
		r.deny(L, key, rel)
	}
}

// --- Lua API ---

func (r *runtime) buildAPI() *lua.LTable {
	L := r.L
	oen := L.NewTable()
	oen.RawSetString("commands", r.commandsTable())
	oen.RawSetString("ui", r.uiTable())
	oen.RawSetString("workspace", r.workspaceTable())
	oen.RawSetString("storage", r.storageTable())
	oen.RawSetString("log", L.NewFunction(r.luaLog))
	return oen
}

func (r *runtime) commandsTable() *lua.LTable {
	t := r.L.NewTable()
	t.RawSetString("register", r.L.NewFunction(func(L *lua.LState) int {
		id := L.CheckString(1)
		fnVal := L.Get(2)
		fn, ok := fnVal.(*lua.LFunction)
		if !ok {
			L.ArgError(2, "handler must be a function")
			return 0
		}
		declared := false
		for _, c := range r.m.Contributes.Commands {
			if c.ID == id {
				declared = true
				break
			}
		}
		if !declared {
			L.RaiseError("command %q is not declared in contributes.commands", id)
			return 0
		}
		if _, exists := r.handlers[id]; exists {
			L.RaiseError("command %q already has a handler", id)
			return 0
		}
		r.handlers[id] = fn
		return 0
	}))
	t.RawSetString("execute", r.L.NewFunction(func(L *lua.LState) int {
		id := L.CheckString(1)
		if r.env.Execute == nil {
			L.RaiseError("commands.execute is not available")
			return 0
		}
		handled, err := r.env.Execute(id)
		if err != nil {
			L.RaiseError("command %q failed: %v", id, err)
			return 0
		}
		if !handled {
			L.RaiseError("unknown command %q", id)
			return 0
		}
		L.Push(lua.LTrue)
		return 1
	}))
	return t
}

func (r *runtime) uiTable() *lua.LTable {
	t := r.L.NewTable()
	t.RawSetString("notify", r.L.NewFunction(func(L *lua.LState) int {
		level, msg := "info", ""
		switch L.GetTop() {
		case 1:
			msg = L.CheckString(1)
		case 2:
			level = strings.ToLower(strings.TrimSpace(L.CheckString(1)))
			msg = L.CheckString(2)
		default:
			L.RaiseError("ui.notify expects (message) or (level, message)")
			return 0
		}
		switch level {
		case "warning":
			level = "warn"
		case "info", "warn", "error":
		default:
			L.RaiseError("ui.notify level must be info, warn or error")
			return 0
		}
		msg = truncateRunes(strings.TrimSpace(msg), 500)
		if msg != "" && r.env.Notify != nil {
			r.env.Notify(level, msg)
		}
		return 0
	}))
	return t
}

func (r *runtime) workspaceTable() *lua.LTable {
	t := r.L.NewTable()
	t.RawSetString("root", r.L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LString(r.env.WorkspaceRoot))
		return 1
	}))
	t.RawSetString("readFile", r.L.NewFunction(func(L *lua.LState) int {
		rel, ok := cleanRelPath(L.CheckString(1))
		if !ok {
			L.RaiseError("workspace.readFile: invalid path")
			return 0
		}
		r.allowPath(L, "workspace.read", rel)
		if r.env.WorkspaceRoot == "" {
			L.Push(lua.LNil)
			L.Push(lua.LString("no workspace folder"))
			return 2
		}
		target, err := safeReadPath(r.env.WorkspaceRoot, rel)
		if err != nil {
			L.RaiseError("workspace.readFile: %v", err)
			return 0
		}
		info, err := os.Stat(target)
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		if info.IsDir() {
			L.Push(lua.LNil)
			L.Push(lua.LString("path is a directory"))
			return 2
		}
		if info.Size() > maxReadFileSize {
			L.Push(lua.LNil)
			L.Push(lua.LString("file is too large"))
			return 2
		}
		data, err := os.ReadFile(target)
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(lua.LString(string(data)))
		L.Push(lua.LNil)
		return 2
	}))
	t.RawSetString("writeFile", r.L.NewFunction(func(L *lua.LState) int {
		rel, ok := cleanRelPath(L.CheckString(1))
		if !ok {
			L.RaiseError("workspace.writeFile: invalid path")
			return 0
		}
		content := L.CheckString(2)
		r.allowPath(L, "workspace.write", rel)
		if r.env.WorkspaceRoot == "" {
			L.Push(lua.LNil)
			L.Push(lua.LString("no workspace folder"))
			return 2
		}
		target, err := safeWritePath(r.env.WorkspaceRoot, rel)
		if err != nil {
			L.RaiseError("workspace.writeFile: %v", err)
			return 0
		}
		if len(content) > maxReadFileSize {
			L.Push(lua.LNil)
			L.Push(lua.LString("content is too large"))
			return 2
		}
		if err := atomicWriteFile(target, []byte(content)); err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(lua.LTrue)
		L.Push(lua.LNil)
		return 2
	}))
	t.RawSetString("list", r.L.NewFunction(func(L *lua.LState) int {
		if pv, ok := r.perms.Values["workspace.read"]; !ok || !pv.Set {
			r.deny(L, "workspace.read", "")
		}
		result := L.NewTable()
		if r.env.WorkspaceRoot == "" {
			return 1
		}
		i := 1
		for _, rel := range finder.Walk(r.env.WorkspaceRoot, 5000) {
			if !r.perms.AllowsPath("workspace.read", rel) {
				continue
			}
			result.RawSetInt(i, lua.LString(rel))
			i++
		}
		L.Push(result)
		return 1
	}))
	return t
}

func (r *runtime) storageTable() *lua.LTable {
	t := r.L.NewTable()
	t.RawSetString("get", r.L.NewFunction(func(L *lua.LState) int {
		key := L.CheckString(1)
		if key == "" || len(key) > 128 {
			L.RaiseError("storage.get: key must be 1..128 bytes")
			return 0
		}
		if r.env.Storage == nil {
			L.Push(lua.LNil)
			return 1
		}
		if v, ok := r.env.Storage.Get(key); ok {
			L.Push(lua.LString(v))
		} else {
			L.Push(lua.LNil)
		}
		return 1
	}))
	t.RawSetString("set", r.L.NewFunction(func(L *lua.LState) int {
		key := L.CheckString(1)
		value := L.CheckString(2)
		if key == "" || len(key) > 128 {
			L.RaiseError("storage.set: key must be 1..128 bytes")
			return 0
		}
		if r.env.Storage == nil {
			L.RaiseError("storage.set: storage is unavailable")
			return 0
		}
		if err := r.env.Storage.Set(key, value); err != nil {
			L.RaiseError("storage.set: %v", err)
			return 0
		}
		return 0
	}))
	return t
}

func (r *runtime) luaLog(L *lua.LState) int {
	r.emit(luaArgsJoined(L, " "))
	return 0
}

func (r *runtime) luaPrint(L *lua.LState) int {
	r.emit(luaArgsJoined(L, "\t"))
	return 0
}

func (r *runtime) emit(text string) {
	if r.env.Output == nil {
		return
	}
	text = truncateRunes(strings.TrimRight(text, "\n"), maxOutputMessage)
	if text != "" {
		r.env.Output(text)
	}
}

// --- path helpers ---

// cleanRelPath validates a workspace-relative slash path and returns its
// cleaned form, rejecting absolute paths and any escape above the workspace.
func cleanRelPath(rel string) (string, bool) {
	if rel == "" || strings.ContainsRune(rel, 0) {
		return "", false
	}
	sl := strings.ReplaceAll(rel, "\\", "/")
	if strings.HasPrefix(sl, "/") || filepath.IsAbs(rel) {
		return "", false
	}
	if len(sl) >= 2 && sl[1] == ':' {
		return "", false
	}
	clean := path.Clean(sl)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", false
	}
	return clean, true
}

func resolveRoot(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}

func withinRoot(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || filepath.IsAbs(rel) {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// safeReadPath resolves symlinks on an existing target and rejects anything
// that would land outside the workspace.
func safeReadPath(root, clean string) (string, error) {
	rootReal := resolveRoot(root)
	target := filepath.Join(rootReal, filepath.FromSlash(clean))
	real, err := filepath.EvalSymlinks(target)
	if err != nil {
		// Missing files are reported by the caller's os.Stat/ReadFile.
		return target, nil
	}
	if !withinRoot(rootReal, real) {
		return "", errors.New("path escapes the workspace")
	}
	return real, nil
}

// safeWritePath checks the deepest existing ancestor of the target so a
// symlinked directory cannot redirect writes outside the workspace.
func safeWritePath(root, clean string) (string, error) {
	rootReal := resolveRoot(root)
	target := filepath.Join(rootReal, filepath.FromSlash(clean))
	cur := filepath.Dir(target)
	for {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			if !withinRoot(rootReal, real) {
				return "", errors.New("path escapes the workspace")
			}
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return target, nil
}

func luaArgsJoined(L *lua.LState, sep string) string {
	n := L.GetTop()
	parts := make([]string, 0, n)
	for i := 1; i <= n; i++ {
		parts = append(parts, lua.LVAsString(L.Get(i)))
	}
	return strings.Join(parts, sep)
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max]) + "…"
}
