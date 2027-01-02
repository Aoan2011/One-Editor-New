// Package app wires the editor model to the screen: tabs, explorer, keymaps,
// overlays and the frame loop.
package app

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/clipboard"
	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/dap"
	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/fileicons"
	"github.com/one-editor-new/one-editor-new/internal/git"
	"github.com/one-editor-new/one-editor-new/internal/github"
	"github.com/one-editor-new/one-editor-new/internal/keymap"
	"github.com/one-editor-new/one-editor-new/internal/lsp"
	"github.com/one-editor-new/one-editor-new/internal/plugin"
	"github.com/one-editor-new/one-editor-new/internal/scm"
	"github.com/one-editor-new/one-editor-new/internal/search"
	"github.com/one-editor-new/one-editor-new/internal/syntax"
	"github.com/one-editor-new/one-editor-new/internal/term"
	"github.com/one-editor-new/one-editor-new/internal/terminal"
	"github.com/one-editor-new/one-editor-new/internal/theme"
	"github.com/one-editor-new/one-editor-new/internal/trash"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

// Version is shown on the dashboard and by --version.
var Version = "0.1.0-dev"

// Nerd Font glyphs used across the chrome.
const (
	glyphBranch     = "\ue0a0"
	glyphDirty      = "●"
	glyphClose      = "✕"
	glyphChevDown   = "▾"
	glyphChevRight  = "▸"
	glyphDiagError  = "\uf057"
	glyphDiagWarn   = "\uf071"
	glyphDiagInfo   = "\uf05a"
	glyphArrowUp    = "↑"
	glyphArrowDown  = "↓"
	glyphSep        = "│"
	glyphPrompt     = "❯"
	glyphTabAccent  = "▌"
	glyphGitBar     = "▎"
	glyphGitDeleted = "▏"
)

// Diagnostic mirrors one LSP diagnostic for display.
type Diagnostic struct {
	Line, Col       int
	EndLine, EndCol int
	Severity        int // 1 error, 2 warning, 3 info, 4 hint
	Message         string
	Source          string
}

// Tab is one open buffer with its view state.
type Tab struct {
	Buf  *editor.Buffer
	Syn  *syntax.Highlighter
	Lang string
	// LangManual is the language mode chosen through Change Language Mode:
	// "" auto-detects from the path, "plaintext" disables syntax for the tab,
	// any other value selects a language id. It survives Save As and rename.
	LangManual string
	Top        int
	Left       int
	Diags      []Diagnostic
	GitDiff    git.LineDiff
	HasGit     bool
	// gitBaseline caches the index/HEAD content the gutter diff compares
	// against so typing does not spawn git on every edit. gitBaselineKey holds
	// the root + relative path it was loaded for; gitBaselineOK also caches an
	// intentionally empty baseline (untracked files).
	gitBaseline    []string
	gitBaselineKey string
	gitBaselineOK  bool
	// Pinned tabs stay open in Close Others.
	Pinned bool
	// placeholder marks an untouched untitled document created by a split;
	// number is its workspace-wide untitled number (0 for plain scratches).
	placeholder bool
	number      int
	// ReadOnly marks files above the large-file read-only threshold.
	ReadOnly bool
	// freeScroll lets scroll-only commands move the viewport while the caret
	// stays put; normal navigation clears it.
	freeScroll bool
	// mtime is the last observed modification time of the file on disk;
	// diskChanged marks a file that changed but was not auto-reloaded.
	mtime       time.Time
	diskChanged bool

	// Soft-wrap cache and bracket colorization cache.
	wrap           *wrapLayout
	bracketVersion int
	bracketHits    [][]editor.BracketHit

	// Terminal tabs opened inside the editor area (P4): Term is non-nil and
	// Buf is an empty scratch buffer so buffer-oriented helpers stay safe.
	Term *termTab
	// Diff tabs (P5): non-nil for (diff)/(staged)/commit/Current Changes views.
	Diff *diffState
	// Merge editor (P5): non-nil while a conflicted file is open in a visual
	// merge view.
	Merge *mergeState

	lspVersion int
	// lspVersions tracks the last document version sent to each server
	// instance keyed by server key (lang + "\x00" + server id).
	lspVersions  map[string]int
	editSeq      int
	suppressAuto bool
	// Inlay hints (T7-16): sequence guards stale responses; entries carry the
	// originating client for inlayHint/resolve tooltips.
	inlayHintSeq int
	inlayHints   []inlayHintEntry

	// Markdown preview (T7-21): Preview switches this tab between source and
	// the rendered preview; previewTop/selection/collapse overrides are kept
	// separately from the source view state (Buf.Cursor, Top, selections and
	// undo history stay untouched while previewing).
	Preview          bool
	previewTop       int
	previewCollapsed map[int]bool
	previewSel       previewSelection
	previewCache     *mdPreviewCache
}

// Rect is a screen rectangle.
type Rect struct{ X, Y, W, H int }

// Contains reports whether (x, y) lies inside r.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H
}

// focus values.
const (
	focusEditor = iota
	focusExplorer
	focusPanel
)

// App is the running editor.
type App struct {
	scr *term.Screen
	th  *theme.Theme
	cfg config.Settings
	// syntaxReg resolves grammars from the bundled set plus editor.grammars.
	syntaxReg *syntax.Registry

	root string // primary workspace folder (roots[0])
	// Multi-root workspace folders, display names and optional workspace file.
	roots         []string
	rootNames     []string
	workspaceFile string
	w, h          int
	// Per-folder git state (multi-root); single-root mirrors keep using
	// branch/isGit/gitEntries.
	gitByRoot map[string]*rootGitState

	tabs   []*Tab
	active int

	// Sidebar / explorer.
	sidebarVisible bool
	sidebarWidth   int
	focus          int
	tree           []TreeRow
	treeSel        int
	treeScroll     int
	expanded       map[string]bool
	files          []string
	filesLoaded    bool
	// treeGen increments whenever the workspace roots or single-file set
	// changes, so a deferred tree snapshot computed for old roots is discarded.
	treeGen uint64
	// Multi-root Explorer extras: workspace-wide file list, per-root trees,
	// display toggles, inline filter and tree display options.
	workspaceFiles    []fileEntry
	rootsTree         []*TreeNode
	showHidden        bool
	compactFolders    bool
	hideGitIgnored    bool
	useTrash          bool
	ignoredByRoot     map[string]map[string]bool
	treeFilter        string
	treeFilterEditing bool
	// Apps sidebar filter state and the last active file tab (used to resolve
	// {file} for "Open Current File With…" while an app tab is in front).
	appsQuery         string
	appsFilterEditing bool
	lastFileTab       *Tab

	// Recent files shown by Find File (persisted in state.json).
	recentFiles []string
	// autoReveal follows the active tab in the Explorer; revealFunc opens the
	// platform file manager for "Reveal in File Manager".
	autoReveal      bool
	revealFunc      func(path string) error
	savedExpanded   map[string][]string
	favoriteFolders []string

	// Workbench shell: activity bar view selection, secondary (AI) sidebar
	// and per-view selection for non-explorer sidebar views.
	sidebarView       string
	sidebarTitleStyle string // "label", "label-icon" or "icon"
	auxVisible        bool
	auxWidth          int
	sideSel           int
	sideScroll        int
	gitListCache      []string
	pluginList        []plugin.PluginInfo
	pluginListSeq     int

	// Repository state.
	branch        string
	gitEntries    map[string]git.Entry
	isGit         bool
	gitRefreshAt  time.Time
	serverStarted map[string]bool

	// Source Control panel state (P5).
	commitMsgs      map[int]string
	commitCursors   map[int]int
	commitEditRoot  int // -1 when the inline commit box is not focused
	commitHistIdx   map[int]int
	commitHistOrig  map[int]string
	changeCollapsed map[string]bool
	changeTreeOpen  map[string]bool
	changeButtons   []changeButton
	gitStamps       map[string]string
	gitPollAt       time.Time
	// Debounced gutter diff refresh: edits mark tabs pending and one timer in
	// tick() recomputes them after a short pause instead of per keystroke.
	gitDiffPending map[*Tab]bool
	gitDiffDue     time.Time

	// Inline git blame for the status bar (current line, loaded async).
	blameKey        string
	blameText       string
	blameLoadingKey string
	blameSeq        int

	// GitHub integration (P5 T6-14/T6-15): API client (nil = default client),
	// loaded pull request reviews shown in the Changes panel.
	ghClient  *github.Client
	prReviews []*prReview
	nextPRID  int

	// Overlays.
	palette   *Palette
	whichKey  *WhichKey
	input     *InputBox
	form      *formDialog
	toastText string
	toastKind int
	toastTill time.Time

	// Completion / hover / signature help from LSP.
	comp       *Completion
	hover      *Hover
	hoverSeq   int
	mouseHover *mouseHoverState
	lspDiags   map[string]map[string][]Diagnostic // clean path -> server key -> diagnostics
	lspMgr     LSPManager
	// Previous workspace/diagnostic result ids per server key and clean path.
	lspWorkspacePrev map[string]map[string]string

	// Signature help (T7-09).
	sigHelp         *SignatureHelp
	sigSeq          int
	signatureHelpFn func(t *Tab, trigger string) (*lsp.SignatureHelp, error)

	// Outline sidebar (T7-20): merged document symbols of the active tab.
	outlineNodes          []*outlineNode
	outlineTab            *Tab
	outlinePath           string
	outlineLoading        bool
	outlineLoaded         bool
	outlineErr            string
	outlineSeq            int
	outlineRefreshSeq     int
	outlinePalettePending bool
	outlineCollapsed      map[string]bool
	outlineRefreshDelay   time.Duration // edit refresh debounce; zero uses 300ms
	outlineTimeout        time.Duration // documentSymbol request timeout; zero uses 3s

	// Language Tools sidebar (T7-19): catalog mode and PATH detection cache.
	langToolsCatalogMode string
	langToolsDetected    map[string]bool
	langToolsLookPath    func(string) (string, error)

	// Debugger (P7): launch.json targets, active DAP session and injectable
	// hooks for tests (adapter connection, process picker/list).
	debugTargets     []dap.Target
	debugLaunchPath  string
	debugLaunchErr   string
	debugSess        *debugSession
	debugStartConn   func(ctx context.Context, target dap.Target, adapter config.DebugAdapterConfig, stderr func(string)) (io.ReadWriteCloser, error)
	debugPickProcess func() (string, error)
	debugProcessList func() []debugProcess

	// Markdown preview (T7-21): remembered source/preview choice persisted in
	// state.json, terminal graphics capability override and per-frame queue.
	mdViewMode           string
	mdGraphicsProbe      func() string
	previewGraphics      []previewGraphicSpec
	previewGraphicsSig   string
	previewGraphicsShown bool
	previewGraphicsProto string

	// LSP edit tools (T7-13..T7-16): rename, code actions, formatting and
	// inlay hints.
	renameSeq        int
	codeActionSeq    int
	formatSeq        int
	formatterTimeout time.Duration // zero uses the 5s default
	lspRestartDelay  time.Duration // auto-restart backoff after crash; zero uses 250ms

	// Multi-result navigation picker (T7-11).
	locPicker  *LocationPicker
	navSeq     int
	navigateFn func(t *Tab, kind string) ([]lsp.Location, error)

	// Workspace live grep (Ctrl+K /).
	searchFn  func(root, query string, max int) []search.Match
	searchSeq int
	searching bool

	// Full sidebar Search view state (query, options, grouped results).
	searchView       searchViewState
	searchOptsFn     func(root, query string, opts search.Options) ([]search.Match, error)
	searchDebounceMs int // sidebar search debounce override in ms (0 = 150ms)
	// Asynchronous replace job (inline replace row Enter). replaceFn may be
	// injected by tests; nil uses search.ReplaceWithOptionsContext.
	replaceJob      *replaceJob
	replaceProgress string
	replaceFn       func(ctx context.Context, root, query, replacement string, opts search.Options) (search.ReplaceResult, error)

	// Plugin host (P1 plugin kernel) and the shared Output panel store.
	plugins *plugin.Manager

	// Startup pipeline: SyntaxProgress splash/HUD and deferred heavy boot
	// tasks (tree scan, SCM, plugins) used by FastStartup.
	startup           *StartupProgress
	fastStartup       bool
	deferredStarted   bool
	restoredPanelDone bool
	startupReadyToast bool
	firstFrameDrawn   bool
	firstFrameShown   bool
	outputs           *plugin.OutputStore

	// Editor groups (splits). tabs/active mirror groups[activeGroup].
	groups      []*Group
	activeGroup int
	layout      *splitNode
	dividers    []divider
	dragSplit   *splitNode
	nextGroupID int

	// Soft-wrap visual-row goal cell, Ctrl-hover link and context menu.
	wrapGoalX   int
	linkHover   *linkHover
	menu        *contextMenu
	tabBarHover bool
	openURLFunc func(string) error

	// Auto-hide tab strip state: the divider expands after the pointer rests
	// on its top edge (50ms) and collapses 100ms after the pointer leaves the
	// strip and its one-cell grace area. Menus and tab drags keep it open.
	tabAutoExpanded bool
	tabAutoWant     bool
	tabAutoPending  bool
	tabAutoAt       time.Time

	// Sidebar resize drag (boundary column between sidebar and editor).
	dragSidebar bool

	// Tab drag state (T2-03).
	dragTab    *Tab
	dragFrom   *Group
	dragStartX int
	dragStartY int
	dragMoved  bool

	// Session saving is paused after "Clear Saved Tabs" until next launch.
	sessionPaused bool

	// Keymap and pending chord state.
	keyres      *keymap.Resolver
	pendingKeys []keymap.Chord

	// Find/replace bar overlay and last-search state for F3.
	findBar             *FindBar
	lastFind            findState
	lastFindReplacement []rune
	lastSelEnd          *core.Pos

	// External file watching.
	lastWatch time.Time

	// Bottom / right panel and menu bar visibility.
	panelVisible    bool
	panelTab        int // index into panelTabDefs()
	panelSel        int
	panelScroll     int
	panelChannel    int
	panelFullscreen bool
	panelHeight     int    // custom panel height in rows for bottom dock (0 = automatic)
	panelWidth      int    // custom panel width in columns for right dock (0 = automatic)
	panelDock       string // "bottom" (default) or "right"
	panelOrder      []string
	panelFollow     bool // Output panel follows the newest lines
	restorePanelTab string
	menuVisible     bool

	// References panel entries (Find All References / injected tests).
	references       []referenceEntry
	referenceSeq     int
	findReferencesFn func(t *Tab) ([]referenceEntry, error)
	referenceTimeout time.Duration // zero uses the 10s default

	// Integrated terminal sessions shown in the Terminal panel tab.
	termTabs       []*termTab
	termActive     int
	termSeq        int
	termSelecting  bool
	termScrollDrag bool
	termSel        *termSelection
	newTermSession func(cols, rows int, onExit func(error)) (*terminal.Session, error)
	// App process launches use newAppSession when injected by tests.
	newAppSession func(command string, args []string, cwd string, cols, rows int, onExit func(error)) (*terminal.Session, error)
	// Terminal mouse reporting drag state (SGR pointer capture).
	termMouseDown bool
	termMouseTab  *termTab
	termMouseBtn  terminal.MouseButton
	// Terminal shortcut forwarding: Ctrl+K send-next-key armed state and the
	// per-session override set by Ctrl+F6 (resets when the saved default
	// changes or the app restarts).
	termForwardArmed bool
	forwardOverride  *bool
	// Hovered terminal link cells (Ctrl/Super hover underline).
	termLinkHover *terminalLinkHover

	// Diff views (P5): (diff)/(staged) tabs, commit details and Current
	// Changes. See diff*.go.
	diffTabs []*diffState

	// Recently closed file tabs (for Reopen Closed Tab).
	closedStack []closedTab
	// untitledSeq numbers placeholder untitled documents across splits.
	untitledSeq int

	clipboard string
	// clipRead/clipWrite default to the system clipboard; tests may inject
	// in-memory replacements. a.clipboard stays as the fallback buffer.
	clipRead  func() (string, error)
	clipWrite func(string) error

	// trashMove defaults to the OS trash; tests may inject a temporary sink.
	trashMove func(string) error

	// cloneFn overrides git clone in tests; nil uses internal/git.Clone.
	cloneFn func(url, dir string) error

	// Single-file window mode (CLI file arguments without a folder): quick open
	// and the Explorer only list these files and no session is stored.
	singleFileWindow bool
	singleFileFiles  []string

	// Command palette MRU history (persisted in state.json).
	cmdHistory []string

	// Confirmation windows.
	pendingClose *Tab
	pendingAt    time.Time
	pendingQuit  time.Time

	// Mouse state.
	dragging   bool
	lastClick  time.Time
	lastClickX int
	lastClickY int

	// Dashboard menu selection.
	dashSel int

	// Geometry recorded by the last Render for hit testing.
	geom geometry

	updates chan func()
	quit    bool
	now     func() time.Time
}

type geometry struct {
	tabY               int
	tabH               int
	tabMoreRect        Rect
	bodyY, bodyH       int
	activityRect       Rect
	activityRects      []Rect
	sidebar            Rect
	auxRect            Rect
	sideRowRects       []Rect
	appsAddRect        Rect
	appsSearchRect     Rect
	statusIndentRect   Rect
	statusLangRect     Rect
	statusEOLRect      Rect
	statusLSPRect      Rect
	statusDiagRect     Rect
	previewRect        Rect
	previewTextX       int
	previewTextW       int
	previewScrollRect  Rect
	editorScrollRect   Rect
	editorScrollMarks  []scrollMark
	editorX, editorY   int
	editorW, editorH   int
	gutterW            int
	tabRects           []Rect
	treeRowRects       []Rect
	dashItemRects      []Rect
	paletteRect        Rect
	whichRect          Rect
	compRect           Rect
	locRect            Rect
	locRowRects        []Rect
	hoverRect          Rect
	findRect           Rect
	panelRect          Rect
	panelTabRects      []Rect
	panelRowRects      []Rect
	panelProblemItems  []int
	panelOutputRows    int
	searchChipRects    []Rect
	searchInputRects   []Rect
	searchInputIDs     []int
	sidebarActionRects []Rect
	langToolsTabRects  []Rect
	groupRects         []Rect
	dividerRects       []Rect
	menuRect           Rect
	menuBarRects       []Rect
	completionRowRects []Rect
	fullBodyH          int
	termTabRects       []Rect
	termScrollRect     Rect
	termTextX          int
	termTextY          int
	termCols           int
	termRows           int
	inlayHints         []inlayHintHit
}

// Options configures optional startup behaviour of the app.
type Options struct {
	// SafeMode starts without loading any plugin code or data.
	SafeMode bool
	// Builtin is the embedded first-party plugin filesystem, when available.
	Builtin fs.FS
	// SystemDir is an optional shared plugin directory.
	SystemDir string
	// TrustWorkspace allows plugins under <root>/.oen/plugins to load.
	TrustWorkspace bool
	// SettingsNotice is shown as a warning toast on startup (for example when
	// settings.json was corrupt and got backed up).
	SettingsNotice string
	// Startup receives startup-stage progress updates for the splash screen.
	Startup *StartupProgress
	// FastStartup defers workspace scanning, SCM commands, plugin discovery
	// and panel restoration until after the first editor frame, so the
	// syntax-highlighted buffer paints immediately.
	FastStartup bool
}

// New builds an App for root (absolute path). The screen may be nil for
// headless rendering in tests.
func New(scr *term.Screen, cfg config.Settings, root string) *App {
	return NewWithOptions(scr, cfg, root, Options{})
}

// NewWithOptions builds an App with plugin host options.
func NewWithOptions(scr *term.Screen, cfg config.Settings, root string, opts Options) *App {
	if root == "" {
		root, _ = os.Getwd()
	}
	root, _ = filepath.Abs(root)
	a := &App{
		scr:             scr,
		cfg:             cfg,
		root:            root,
		roots:           []string{root},
		rootNames:       []string{filepath.Base(root)},
		gitByRoot:       map[string]*rootGitState{},
		th:              theme.Load(cfg.Theme),
		sidebarVisible:  cfg.ShowExplorer,
		sidebarWidth:    cfg.ExplorerWidth,
		expanded:        map[string]bool{"": true},
		gitEntries:      map[string]git.Entry{},
		searchFn:        search.Find,
		updates:         make(chan func(), 64),
		now:             time.Now,
		commitEditRoot:  -1,
		commitMsgs:      map[int]string{},
		commitCursors:   map[int]int{},
		commitHistIdx:   map[int]int{},
		commitHistOrig:  map[int]string{},
		changeCollapsed: map[string]bool{},
		changeTreeOpen:  map[string]bool{},
		gitStamps:       map[string]string{},
		menuVisible:     cfg.MenuBarVisible(),
		wrapGoalX:       -1,
		sidebarView:     sidebarExplorer,
		compactFolders:  true,
		autoReveal:      true,
		useTrash:        true,
		revealFunc:      defaultReveal,
		auxWidth:        34,
		outputs:         plugin.NewOutputStore(5000),
		panelDock:       cfg.Panel.Position,
		panelFollow:     true,
		clipRead:        clipboard.ReadText,
		clipWrite:       clipboard.WriteText,
		trashMove:       trash.Move,
	}
	if a.panelDock != "right" {
		a.panelDock = "bottom"
	}
	fast := opts.FastStartup || opts.Startup != nil
	a.startup = opts.Startup
	a.fastStartup = fast
	if a.startup != nil {
		a.startup.Start("theme")
		a.startup.Done("theme")
	}
	// Visual priority: build the grammar registry first so the very first
	// editor frame already renders syntax-highlighted text.
	if a.startup != nil {
		a.startup.Start("syntax")
	}
	a.syntaxReg = a.buildSyntaxRegistry()
	if a.startup != nil {
		a.startup.Done("syntax")
		a.startup.Start("state")
	}
	a.loadState()
	a.keyres = a.loadKeymap()
	if a.startup != nil {
		a.startup.Done("state")
	}
	if opts.SettingsNotice != "" {
		a.toastAsync(opts.SettingsNotice)
	}
	if fast {
		// Create the manager object (cheap) but defer Refresh, tree walk and
		// git history to the deferred startup phase after the first frame.
		a.plugins = a.newPluginManager(opts)
	} else {
		a.initPlugins(opts)
		a.applyRestoredPanel()
		a.reloadTree()
		a.refreshGit()
	}
	return a
}

// toastAsync stores a toast during construction before the screen loop starts.
func (a *App) toastAsync(text string) {
	a.toastText = text
	a.toastKind = toastWarn
	a.toastTill = a.now().Add(6 * time.Second)
}

// ClosePlugins releases every plugin Lua runtime.
func (a *App) ClosePlugins() {
	if a.plugins != nil {
		a.plugins.Close()
	}
}

// Run starts the frame loop until the user quits.
func (a *App) Run() error {
	events := a.scr.Events()
	var tick <-chan time.Time
	if a.root != "" {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		tick = ticker.C
	}
	defer a.CloseLSP()
	defer a.ClosePlugins()
	defer a.closeAllTerminalSessions()
	defer a.saveSession()
	a.deferredStarted = false
	for !a.quit {
		a.draw()
		if a.fastStartup && !a.deferredStarted {
			a.startDeferredStartup()
		}
		var timer <-chan time.Time
		if a.needsTimer() {
			timer = time.After(120 * time.Millisecond)
		}
		select {
		case ev := <-events:
			a.HandleEvent(ev)
		case fn := <-a.updates:
			fn()
		case <-timer:
			a.tick()
		case <-tick:
			a.gitTick()
			a.watchFiles()
		}
	}
	return nil
}

func (a *App) needsTimer() bool {
	return a.toastText != "" || a.comp != nil || a.hover != nil || a.mouseHover != nil || a.sigHelp != nil || a.locPicker != nil || a.palette != nil || a.findBar != nil || a.tabAutoPending || a.searchView.debouncePending || len(a.gitDiffPending) > 0 || (a.startup != nil && a.startup.BackgroundPending() > 0)
}

// tick expires transient state and asks the LSP layer for pending work.
func (a *App) tick() {
	now := a.now()
	if now.Sub(a.lastWatch) > 500*time.Millisecond {
		a.watchFiles()
	}
	if a.toastText != "" && now.After(a.toastTill) {
		a.toastText = ""
	}
	if a.pendingClose != nil && now.Sub(a.pendingAt) > 2*time.Second {
		a.pendingClose = nil
	}
	if now.After(a.pendingQuit) && !a.pendingQuit.IsZero() {
		a.pendingQuit = time.Time{}
	}
	a.tickTabAutoHide(now)
	a.tickSidebarSearch(now)
	a.flushPendingGitDiff(now)
	a.tickMouseHover(now)
	a.tickHoverExpiry(now)
	if a.startup != nil && a.startup.BackgroundPending() > 0 {
		a.startup.Tick()
	}
}

func (a *App) draw() {
	if !a.firstFrameDrawn {
		a.firstFrameDrawn = true
		TraceStartup("first-frame-draw-start")
	}
	w, h := a.scr.Size()
	if a.w != w || a.h != h {
		a.w, a.h = w, h
	}
	c := ui.NewCanvas(w, h)
	a.Render(c)
	c.Flush(a.scr)
	a.positionCursor()
	a.scr.Show()
	a.flushPreviewGraphics()
	if a.firstFrameDrawn && !a.firstFrameShown {
		a.firstFrameShown = true
		TraceStartup("first-frame-shown")
	}
}

// positionCursor shows the terminal cursor on the editor caret, or hides it
// while an overlay owns the keyboard.
func (a *App) positionCursor() {
	if a.palette != nil || a.input != nil || a.form != nil || a.findBar != nil || a.menu != nil || a.pendingApproval() != nil || len(a.tabs) == 0 || a.active >= len(a.tabs) || a.focus != focusEditor {
		a.scr.ShowCursor(-1, -1)
		return
	}
	t := a.tabs[a.active]
	if t == nil || t.Term != nil {
		a.scr.ShowCursor(-1, -1)
		return
	}
	if t != nil && tabIsMarkdown(t) && t.Preview {
		a.scr.ShowCursor(-1, -1)
		return
	}
	if t.Diff != nil {
		if t.Diff.cursorValid {
			a.scr.ShowCursor(t.Diff.cursorX, t.Diff.cursorY)
		} else {
			a.scr.ShowCursor(-1, -1)
		}
		return
	}
	if t.Merge != nil {
		if t.Merge.cursorValid {
			a.scr.ShowCursor(t.Merge.cursorX, t.Merge.cursorY)
		} else {
			a.scr.ShowCursor(-1, -1)
		}
		return
	}
	x, y := a.bufferScreenPos(t, t.Buf.Cursor)
	if x < a.geom.editorX+a.geom.gutterW || x >= a.geom.editorX+a.geom.editorW || y < a.geom.editorY || y >= a.geom.editorY+a.geom.editorH {
		a.scr.ShowCursor(-1, -1)
		return
	}
	a.scr.ShowCursor(x, y)
}

// Post queues a function to run on the UI goroutine.
func (a *App) Post(fn func()) {
	select {
	case a.updates <- fn:
	default:
	}
}

// Quit asks the loop to exit.
func (a *App) Quit() { a.quit = true }

// --- tabs ---

// ActiveTab returns the focused tab, or nil on the dashboard.
func (a *App) ActiveTab() *Tab {
	if a.active < 0 || a.active >= len(a.tabs) {
		return nil
	}
	return a.tabs[a.active]
}

// loadBuffer loads a file honouring the editor.showTrailingNewline setting:
// when off, a trailing newline does not create an extra empty last line, and a
// later save writes the buffer as-is (without the final newline).
func (a *App) loadBuffer(path string) (*editor.Buffer, error) {
	return editor.LoadWithTrailingNewline(path, a.cfg.ShowTrailingNewline)
}

func (a *App) newTab(buf *editor.Buffer) *Tab {
	buf.TabSize = a.cfg.TabSize
	buf.UseTabs = a.cfg.UseTabs
	buf.AutoIndent = a.cfg.AutoIndentOn()
	buf.AutoDedent = a.cfg.AutoDedentOn()
	buf.AutoClose = a.cfg.AutoCloseOn()
	path := buf.Doc.Path
	lang, syn := a.resolveLanguage(path, "")
	t := &Tab{Buf: buf, Syn: syn, Lang: lang, lspVersion: -1}
	if a.mdViewMode == "" {
		a.mdViewMode = "source"
	}
	if a.cfg.Markdown.RememberViewStateOn() && a.mdViewMode == "preview" && tabIsMarkdown(t) {
		t.Preview = true
	}
	a.configureTab(t)
	a.updateGitDiff(t)
	return t
}

func (a *App) addTab(t *Tab) {
	a.ensureGroup()
	a.syncGroup()
	g := a.groups[a.activeGroup]
	a.addTabToGroup(g, t)
	a.tabs = g.Tabs
	a.active = g.Active
	a.noteActiveFileTab()
	a.focus = focusEditor
	a.closePalette()
	a.clearPending()
	a.hover = nil
	a.comp = nil
	if a.findBar != nil {
		a.closeFindBar()
	}
	a.lspOpen(t)
}

// OpenPath opens path in the active group, switching to it when already open
// there. When another group already shows the document, the active group gets
// a new view sharing text, undo history and save state.
func (a *App) OpenPath(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	a.ensureGroup()
	a.syncGroup()
	if err := a.openPathInGroup(abs, a.activeGroup); err != nil {
		return err
	}
	a.revealInTree(abs)
	a.applyActiveGit()
	a.recordRecentFile(abs)
	a.autoRevealActive()
	return nil
}

// OpenFileAt opens path and moves the caret to the 1-based line and rune
// column (0 leaves the position alone). It backs CLI file:line:col and
// file:line arguments.
func (a *App) OpenFileAt(path string, line, col int) error {
	if err := a.OpenNewFile(path); err != nil {
		return err
	}
	if line > 0 {
		if t := a.ActiveTab(); t != nil {
			if col < 1 {
				col = 1
			}
			t.Buf.MoveTo(line-1, col-1, false)
		}
	}
	return nil
}

// OpenUntitledText opens an unsaved buffer holding text (used for stdin / "-").
func (a *App) OpenUntitledText(text string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := []string{""}
	if text != "" {
		lines = strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	}
	doc := core.NewDoc("", lines)
	buf := editor.NewBuffer(doc)
	buf.Doc.Dirty = text != ""
	t := a.newTab(buf)
	a.addTab(t)
}

// NewScratch opens an empty untitled tab.
func (a *App) NewScratch() {
	buf := editor.Scratch()
	a.addTab(a.newTab(buf))
}

// OpenNewFile opens path, creating an empty buffer when it does not exist yet.
func (a *App) OpenNewFile(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(abs); statErr == nil {
		return a.OpenPath(abs)
	}
	buf := editor.NewBuffer(core.NewDoc(abs, []string{""}))
	a.addTab(a.newTab(buf))
	return nil
}

func (a *App) closeActiveTab() {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	if t.Term != nil {
		a.cancelTermForward()
		a.removeTabObject(t, true, true)
		return
	}
	if t.Buf.Doc.Dirty && a.pendingClose != t {
		a.pendingClose = t
		a.pendingAt = a.now()
		a.toast("Unsaved changes — press Ctrl+W again to discard", toastWarn)
		return
	}
	a.pendingClose = nil
	a.lspClose(t)
	a.rememberClosed(t)
	idx := a.active
	a.tabs = append(a.tabs[:idx], a.tabs[idx+1:]...)
	if a.active >= len(a.tabs) {
		a.active = len(a.tabs) - 1
	}
	if a.active < 0 {
		a.active = 0
	}
	a.comp = nil
	a.hover = nil
	if a.findBar != nil {
		a.closeFindBar()
	}
	if len(a.tabs) == 0 {
		a.closeEmptyGroup()
		a.saveSession()
	} else if a.activeGroup < len(a.groups) {
		a.syncGroup()
	}
}

// SaveActive writes the active tab, opening a path prompt for untitled ones.
func (a *App) SaveActive() {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	if t.Merge != nil {
		a.mergeSave(t)
		return
	}
	if t.Buf.Doc.Path == "" {
		a.openInput("Save as", filepath.Join(a.root, "untitled.txt"), func(path string) {
			if path == "" {
				return
			}
			if !filepath.IsAbs(path) {
				path = filepath.Join(a.root, path)
			}
			path, _ = filepath.Abs(path)
			t.Buf.Doc.Path = path
			if err := t.Buf.Doc.Save(); err != nil {
				a.toast("Save failed: "+err.Error(), toastError)
				t.Buf.Doc.Path = ""
				return
			}
			a.afterSave(t)
		})
		return
	}
	if err := t.Buf.Doc.Save(); err != nil {
		a.toast("Save failed: "+err.Error(), toastError)
		return
	}
	a.afterSave(t)
}

func (a *App) afterSave(t *Tab) {
	if t.Buf.Doc.Path != "" {
		if fi, err := os.Stat(t.Buf.Doc.Path); err == nil {
			t.mtime = fi.ModTime()
		}
	}
	t.diskChanged = false
	a.applyTabLanguage(t)
	a.toast("Saved "+filepath.Base(t.Buf.Doc.Path), toastInfo)
	a.lspDidSave(t)
	a.refreshGit()
	a.refreshTree()
	a.runOnSaveHooks(t)
}

// nextTab switches tabs cyclically.
func (a *App) nextTab(delta int) {
	if len(a.tabs) < 2 {
		return
	}
	a.cancelTermForward()
	n := len(a.tabs)
	a.active = ((a.active+delta)%n + n) % n
	a.noteActiveFileTab()
	a.comp = nil
	a.hover = nil
	a.applyActiveGit()
	a.autoRevealActive()
}

// noteActiveFileTab remembers the active tab when it is a saved file tab so
// "Open Current File With…" can reuse it while an app/terminal tab is in front.
func (a *App) noteActiveFileTab() {
	if t := a.ActiveTab(); t != nil && t.Term == nil && t.Buf != nil && t.Buf.Doc.Path != "" {
		a.lastFileTab = t
	}
	a.refreshOutlineIfVisible()
}

// closeAllTabs is used by tests; it stops any terminal sessions hosted by
// the tabs first.
func (a *App) closeAllTabs() {
	for _, t := range a.tabs {
		a.detachTabTerminal(t)
	}
	a.tabs = nil
	a.active = 0
}

// tabName is the label shown in the bufferline and status line.
func tabName(t *Tab) string {
	if t == nil {
		return ""
	}
	if t.Term != nil {
		return t.Term.label()
	}
	if t.Diff != nil {
		return diffTabTitle(t)
	}
	if t.Buf.Doc.Path == "" {
		base := "untitled"
		if t.number > 0 {
			base = "untitled-" + itoa(t.number)
		}
		if t.Buf.Doc.Dirty {
			return base + "*"
		}
		return base
	}
	return filepath.Base(t.Buf.Doc.Path)
}

// tabRel is the slash path relative to the workspace, or the base name.
func (a *App) tabRel(t *Tab) string {
	if t == nil {
		return ""
	}
	if t.Diff != nil {
		return diffTabTitle(t)
	}
	if t.Buf.Doc.Path == "" {
		return "untitled"
	}
	if idx, rel, ok := a.rootForPath(t.Buf.Doc.Path); ok {
		if len(a.workspaceRoots()) > 1 {
			if rel == "." || rel == "" {
				return a.rootName(idx)
			}
			return a.rootName(idx) + "/" + rel
		}
		if rel != "." && rel != "" {
			return rel
		}
	}
	return filepath.Base(t.Buf.Doc.Path)
}

// cursorPos describes the caret for tests.
func (a *App) cursorPos() (int, int) {
	if t := a.ActiveTab(); t != nil {
		return t.Buf.Cursor.Line, t.Buf.Cursor.Col
	}
	return 0, 0
}

// scrollPercent is the top-line percentage shown in the status line.
func (a *App) scrollPercent(t *Tab) int {
	if t == nil {
		return 100
	}
	if tabIsMarkdown(t) && t.Preview {
		if lay := a.previewLayoutFor(t); lay != nil {
			total := len(lay.lines)
			h := a.geom.editorH
			if total <= 1 || (h > 0 && total <= h) {
				return 100
			}
			p := t.previewTop * 100 / max(1, total-h)
			return min(max(p, 0), 100)
		}
	}
	if w := t.wrap; w != nil {
		if w.totalRows <= 1 || (a.geom.editorH > 0 && w.totalRows <= a.geom.editorH) {
			return 100
		}
		p := t.Top * 100 / max(1, w.totalRows-1)
		return min(max(p, 0), 100)
	}
	total := t.Buf.LineCount()
	if total <= 1 || (a.geom.editorH > 0 && total <= a.geom.editorH) {
		return 100
	}
	last := total - 1
	p := t.Top * 100 / last
	if p > 100 {
		p = 100
	}
	if p < 0 {
		p = 0
	}
	return p
}

// diagCounts counts errors and warnings on the active tab.
func (a *App) diagCounts(t *Tab) (errs, warns int) {
	if t == nil {
		return 0, 0
	}
	for _, d := range t.Diags {
		switch d.Severity {
		case 1:
			errs++
		case 2:
			warns++
		}
	}
	return errs, warns
}

// refreshGit reloads branch, status and commit history synchronously for
// every workspace folder and mirrors the active folder's state on
// branch/isGit/gitEntries.
func (a *App) refreshGit() {
	a.refreshGitWith(true)
}

func (a *App) refreshGitWith(resetHistory bool) {
	roots := a.workspaceRoots()
	if len(roots) == 0 || a.root == "" || !scm.AnyAvailable(a.cfg.SCM.Providers) {
		return
	}
	if a.gitByRoot == nil {
		a.gitByRoot = map[string]*rootGitState{}
	}
	if a.gitStamps == nil {
		a.gitStamps = map[string]string{}
	}
	for _, root := range roots {
		st := a.loadRootGitState(root, a.detectSCM(root), a.gitByRoot[root], resetHistory)
		a.gitByRoot[root] = st
		a.gitStamps[root] = st.stamp
	}
	a.applyActiveGitState()
	now := a.now()
	a.gitRefreshAt = now
	a.gitPollAt = now
	a.invalidateGitBaselines()
	for _, t := range a.tabs {
		a.updateGitDiff(t)
	}
}

// invalidateGitBaselines drops every tab's cached index/HEAD baseline so the
// next updateGitDiff reloads it from the provider. Call it after any git state
// refresh (staging, commits, external metadata changes, remote operations).
func (a *App) invalidateGitBaselines() {
	seen := map[*Tab]bool{}
	drop := func(t *Tab) {
		if t == nil || seen[t] {
			return
		}
		seen[t] = true
		t.gitBaseline = nil
		t.gitBaselineKey = ""
		t.gitBaselineOK = false
	}
	for _, g := range a.groups {
		for _, t := range g.Tabs {
			drop(t)
		}
	}
	for _, t := range a.tabs {
		drop(t)
	}
}

// scheduleGitDiff marks t for a debounced gutter diff refresh. Typing calls
// this instead of updateGitDiff so no git work runs on the keystroke path.
func (a *App) scheduleGitDiff(t *Tab) {
	if t == nil || t.Buf == nil || t.Term != nil {
		return
	}
	// Invalidate editable diff caches immediately; the gutter diff itself is
	// recomputed after the debounce window.
	if t.Diff != nil {
		t.Diff.valid = false
	}
	if a.gitDiffPending == nil {
		a.gitDiffPending = map[*Tab]bool{}
	}
	a.gitDiffPending[t] = true
	a.gitDiffDue = a.now().Add(120 * time.Millisecond)
}

// flushPendingGitDiff recomputes the gutter diffs of tabs edited since the last
// pause once the debounce window has elapsed.
func (a *App) flushPendingGitDiff(now time.Time) {
	if len(a.gitDiffPending) == 0 {
		return
	}
	if now.Before(a.gitDiffDue) {
		return
	}
	pending := a.gitDiffPending
	a.gitDiffPending = nil
	a.gitDiffDue = time.Time{}
	for t := range pending {
		a.updateGitDiff(t)
	}
}

// applyActiveGit mirrors the active tab's folder git state on the status-bar
// fields. In single-root workspaces it is a no-op so tests and callers that
// set branch/gitEntries directly keep working.
func (a *App) applyActiveGit() {
	if len(a.roots) <= 1 {
		return
	}
	a.applyActiveGitState()
}

// applyActiveGitState recomputes branch/isGit/gitEntries from gitByRoot.
func (a *App) applyActiveGitState() {
	roots := a.workspaceRoots()
	if len(roots) == 0 {
		return
	}
	root := roots[0]
	if len(roots) > 1 {
		if t := a.ActiveTab(); t != nil && t.Buf != nil && t.Buf.Doc.Path != "" {
			if idx, _, ok := a.rootForPath(t.Buf.Doc.Path); ok && idx < len(roots) {
				root = roots[idx]
			}
		}
	}
	st := a.gitByRoot[root]
	if st == nil {
		a.branch, a.isGit = "", false
		a.gitEntries = map[string]git.Entry{}
		return
	}
	a.branch, a.isGit = st.branch, st.isGit
	if st.entries == nil {
		a.gitEntries = map[string]git.Entry{}
	} else {
		a.gitEntries = st.entries
	}
}

// rootGit returns the cached git state for a workspace folder.
func (a *App) rootGit(root string) *rootGitState {
	if a.gitByRoot == nil {
		return nil
	}
	return a.gitByRoot[root]
}

// refreshGitAsync runs the git commands off the UI goroutine.
func (a *App) refreshGitAsync() {
	a.refreshGitAsyncDone(nil)
}

func (a *App) refreshGitAsyncDone(done func()) {
	roots := a.workspaceRoots()
	if len(roots) == 0 || a.root == "" || !scm.AnyAvailable(a.cfg.SCM.Providers) {
		if done != nil {
			done()
		}
		return
	}
	prevs := make(map[string]*rootGitState, len(roots))
	provs := make(map[string]scm.Provider, len(roots))
	for _, root := range roots {
		prevs[root] = a.gitByRoot[root]
		provs[root] = a.detectSCM(root)
	}
	go func() {
		states := make(map[string]*rootGitState, len(roots))
		for _, root := range roots {
			states[root] = a.loadRootGitState(root, provs[root], prevs[root], false)
		}
		a.Post(func() {
			if a.gitByRoot == nil {
				a.gitByRoot = map[string]*rootGitState{}
			}
			if a.gitStamps == nil {
				a.gitStamps = map[string]string{}
			}
			changed := false
			for root, st := range states {
				prev := a.gitByRoot[root]
				if prev == nil || prev.isGit != st.isGit || prev.providerName != st.providerName || prev.branch != st.branch || prev.head != st.head ||
					!sameChanges(prev.changes, st.changes) || len(prev.commits) != len(st.commits) {
					changed = true
				}
				if prev != nil && prev.branch == st.branch && prev.head == st.head && len(prev.commits) > len(st.commits) {
					st.commits = prev.commits
					st.historyLoaded = prev.historyLoaded
					st.historyDone = prev.historyDone
				}
				a.gitByRoot[root] = st
				a.gitStamps[root] = st.stamp
			}
			a.gitRefreshAt = a.now()
			a.applyActiveGitState()
			if changed {
				a.invalidateGitBaselines()
				for _, t := range a.tabs {
					a.updateGitDiff(t)
				}
			}
			if done != nil {
				done()
			}
		})
	}()
}

func sameEntries(a, b map[string]git.Entry) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// updateGitDiff recomputes the gutter diff of t against the index (staged
// version), the baseline ttt uses. Untracked files mark every line added;
// unmerged files fall back to HEAD. Staging a file clears its gutter marks.
func (a *App) updateGitDiff(t *Tab) {
	if t != nil && t.Diff != nil {
		t.Diff.valid = false
	}
	t.HasGit = false
	t.GitDiff = git.LineDiff{}
	if t.Buf.Doc.Path == "" {
		t.gitBaseline = nil
		t.gitBaselineKey = ""
		t.gitBaselineOK = false
		return
	}
	idx, rel, ok := a.rootForPath(t.Buf.Doc.Path)
	if !ok || rel == "." || rel == "" {
		t.gitBaseline = nil
		t.gitBaselineKey = ""
		t.gitBaselineOK = false
		return
	}
	roots := a.workspaceRoots()
	if idx >= len(roots) {
		return
	}
	root := roots[idx]
	st := a.rootGit(root)
	isGit := st != nil && st.isGit
	if !isGit && len(roots) <= 1 && a.isGit {
		isGit = true
	}
	if !isGit {
		t.gitBaseline = nil
		t.gitBaselineKey = ""
		t.gitBaselineOK = false
		return
	}
	relSlash := filepath.ToSlash(rel)
	lines := t.Buf.Doc.Lines
	if n := len(lines); n > 1 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	var baseline []string
	baselineKey := root + "\x00" + relSlash
	if t.gitBaselineOK && t.gitBaselineKey == baselineKey {
		baseline = t.gitBaseline
	} else {
		prov := a.rootSCM(root)
		if prov == nil {
			prov = scm.Git()
		}
		var entry *git.Change
		if st != nil {
			for i := range st.changes {
				if st.changes[i].Path == relSlash {
					entry = &st.changes[i]
					break
				}
			}
		}
		switch {
		case entry != nil && entry.Untracked:
			// New untracked file: every line is an addition.
			baseline = nil
		case entry != nil && entry.Unmerged:
			baseline, _ = prov.Show(root, relSlash)
		default:
			if b, ok := prov.ShowIndex(root, relSlash); ok {
				baseline = b
			} else if b, ok := prov.Show(root, relSlash); ok {
				baseline = b
			} else {
				baseline = nil
			}
		}
		t.gitBaseline = baseline
		t.gitBaselineKey = baselineKey
		t.gitBaselineOK = true
	}
	t.GitDiff = git.DiffLines(baseline, lines)
	t.HasGit = true
}

// gitPollInterval returns the configured fallback poll interval.
func (a *App) gitPollInterval() time.Duration {
	n := a.cfg.Git.PollInterval
	if n <= 0 {
		n = 5
	}
	return time.Duration(n) * time.Second
}

// gitTick is the polling fallback watcher: metadata stamps detect external
// index/HEAD/ref changes immediately, while working-tree changes are polled
// at git.pollInterval while Changes or a Current Changes view is visible.
func (a *App) gitTick() {
	roots := a.workspaceRoots()
	if len(roots) == 0 || a.root == "" || !scm.AnyAvailable(a.cfg.SCM.Providers) {
		return
	}
	metaChanged := false
	for _, root := range roots {
		prov := a.rootSCM(root)
		if prov == nil {
			continue
		}
		stamp := prov.MetadataStamp(root)
		if a.gitStamps[root] != stamp {
			metaChanged = true
			break
		}
	}
	now := a.now()
	pollDue := now.Sub(a.gitPollAt) >= a.gitPollInterval()
	if metaChanged || (pollDue && a.changesViewVisible()) {
		a.gitPollAt = now
		a.refreshGitAsync()
	}
}

// changesViewVisible reports whether a source-control view is on screen
// (Changes sidebar or a diff/Current Changes tab).
func (a *App) changesViewVisible() bool {
	if a.sidebarVisible && a.sidebarView == sidebarChanges {
		return true
	}
	for _, t := range a.tabs {
		if t != nil && t.Diff != nil {
			return true
		}
	}
	return false
}

func (a *App) workspaceName() string {
	if len(a.roots) > 1 {
		return a.workspaceMultiName()
	}
	if a.root == "" {
		return "workspace"
	}
	return filepath.Base(a.root)
}

// fileIcon resolves the icon glyph and color for a path.
func (a *App) fileIcon(path string) (string, string) {
	ic := fileicons.ForFile(path)
	return ic.Glyph, ic.Color
}

// iconStyle returns the foreground style for an icon color name.
func (a *App) iconStyle(color string) tcell.Style {
	if s, ok := a.th.Icons[color]; ok {
		return s
	}
	return a.th.Icons["default"]
}

// ensureVisible scrolls the active tab so the cursor stays on screen.
func (a *App) ensureVisible(t *Tab, h int) {
	if h < 1 {
		return
	}
	if t.freeScroll {
		if t.Top > max(0, t.Buf.LineCount()-1) {
			t.Top = max(0, t.Buf.LineCount()-1)
		}
		if t.Top < 0 {
			t.Top = 0
		}
		return
	}
	cur := t.Buf.Cursor
	if cur.Line < t.Top {
		t.Top = cur.Line
	}
	if cur.Line >= t.Top+h {
		t.Top = cur.Line - h + 1
	}
	maxTop := max(0, t.Buf.LineCount()-1)
	if t.Top > maxTop {
		t.Top = maxTop
	}
	if t.Top < 0 {
		t.Top = 0
	}
}

// setCursorFromMouse maps a text-area cell to a buffer position using the
// wrap/fold aware mapping.
func (a *App) setCursorFromMouse(t *Tab, mx, my int, extend bool) {
	p, ok := a.bufferPosAt(t, mx, my)
	if !ok {
		return
	}
	a.wrapGoalX = -1
	t.Buf.MoveTo(p.Line, p.Col, extend)
}
