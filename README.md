# one-editor-new

A lightweight, LazyVim-inspired terminal editor written from scratch in Go.
Single static binary, no runtime dependencies, Catppuccin Mocha out of the box.

> **Product direction (2026-12): plugin-first.** The project is evolving from
> this v0.1 monolith into a plugin-first editor: the core keeps only basic text
> editing and a VS Code-like workbench (activity bar, sidebar, tabs, panel,
> status bar, command palette, settings, plugin host). Language packs and
> language support, AI, UI customization, themes and common extensions are
> delivered as plugins. Interaction follows VS Code, the visual language only
> borrows LazyVim, and the **feature set is aligned one-to-one with ttt**
> (editor, splits/sessions, multi-root workspaces, terminal, Git/diff/merge/PR/jj,
> full LSP toolchain, DAP debugger, themes/appearance, full plugin API and
> widgets). See [plan.md](plan.md) — §12 is the numbered ttt parity matrix and
> phases P2–P10 deliver it. The code below is the v0.1 prototype and the
> migration base.

```
$ make build && ./bin/oen .
```

> The `ttt/` folder is an unrelated reference checkout kept read-only; it is
> ignored by git and not part of this module.

## Highlights

- **Dashboard** — gradient block logo, centred action menu, workspace and
  branch footer. Opens when no file is open.
- **Fast startup** — syntax highlighting is prepared before the first frame;
  workspace tree indexing, SCM status, plugin loading and panel restoration are
  deferred until after the editor is on screen. Direct single-file opens paint
  the highlighted editor immediately (no splash flash), while workspace boot
  shows a staged progress splash (syntax-first / theme / state / workspace plus
  background explorer/SCM/plugins) and a status-bar progress pill. Cold start
  to the first editor frame is guarded by a **≤500ms** budget test; optional
  `OEN_STARTUP_TRACE=<file>` records startup milestones.
- **Accurate mouse buttons** — context menus open on the real right/secondary
  button (tcell v3 `Button2`); the middle button (`Button3`) is ignored for
  menus and forwarded correctly inside terminal mouse reporting.
- **Bufferline & splits** — one-row tab strip per editor group with Nerd Font
  file icons, dirty dots, pins, close buttons and a directory pill. Styles:
  `extended` (three rows: active tab box, label row, baseline), `hidden`
  (one-row divider giving the editor two extra rows, no tab mouse targets) and
  `auto-hide` (expands to extended after 50ms on the top edge, collapses 100ms
  after leaving the strip and its one-cell grace area; menus and tab drags keep
  it open). The focused strip has a `⋮` More button (Split Right / Split Down /
  Close Split). Up to 16 editor groups via *Split: Split Right / Split Down*
  (draggable dividers, equalize sizes, active-group border), shared document
  views (open to the side, move to other group), drag-and-drop tabs within and
  across groups and right-click tab menus.
- **Sessions** — with `"restoreTabs": true` the workspace layout, groups,
  tabs, cursor/view positions and pins are restored on start (`sessions/`,
  128 tabs / 32 sessions / 30-day cleanup; untitled and undo history are not
  saved; explicit CLI files skip restoration; `Session: Clear Saved Tabs`).
- **Workbench shell** — a left activity bar (Explorer, Search, Source Control,
  Run and Debug, Extensions; AI secondary-side-bar toggle and Settings at the
  bottom), a unified sidebar with view header, drag-to-resize sidebar width
  persisted to `explorerWidth`, and a secondary AI side bar slot (`Ctrl+Alt+B`)
  that plugins will fill (P9). Sidebar titles support three styles —
  `label`, `label-icon` and `icon` (*View: Cycle Sidebar Title Style*,
  persisted in `state.json`) — and each view header carries clickable action
  buttons on the right (Explorer: new file, new folder, refresh, collapse all
  folders, filter; Search: clear, collapse all, expand all, help; Source
  Control: refresh; Extensions: reload plugins). Sidebar views:
  - **Explorer** — folder chevrons, devicons (empty folders included), git
    status badges (`M A D R ?`), selected-row pill, keyboard/mouse navigation,
    right-click file operations: **New File** (`a`, nested `dir/file` allowed),
    **New Folder** (`A`), **Rename** (`F2`, retargets open tabs), **Duplicate**
    (`d`, `name copy.ext`, `name copy 2.ext`), **Delete (Trash)** (`Delete`,
    typed confirmation, moves to OS trash; dirty buffers are protected),
    **Copy Path** (`y`), **Reveal in File Manager**, **Refresh** (`r`).
    Multi-root workspaces show one collapsible group per folder (with that
    folder's own git badges); nested roots stay independent (files under a
    nested root belong to that root only and are skipped by the parent
    folder's tree, search, replace and live grep). Duplicate copies preserve
    symbolic links as links; Delete moves to the OS trash by default and
    *Toggles → Delete to Trash / Permanently* switches to permanent deletion
    with a typed `yes` confirmation (persisted in `state.json`). Single-child
    directory chains are compacted by default (`chain/one/two` on one row) and
    can be toggled off. `/` opens an inline tree filter across all roots with
    parent context rows, `Up`/`Down`, `Enter` to open, `Esc` to clear.
    Right-click a folder header for *Add/Remove Folder from Workspace*,
    *Add/Remove Favorite*, *Show/Hide Hidden Files*, *Hide/Show Git-Ignored
    Files* and *Compact Folders*; Follow Active File (`autoReveal`) keeps the
    active tab selected without stealing focus. Display toggles, expanded
    folders per workspace, favorites and the active sidebar view persist in
    `state.json`.
  - **Search** — full inline search view (`Ctrl+Shift+F`): type to query with a
    150ms debounce (configurable via *Search: Set Debounce Delay*), results
    grouped by workspace folder (multi-root) then file with counts and
    matched-rune highlights, expand/collapse groups and folder headers
    (`←`/`→` or chevron click), jump with `Enter`, selection prefill, and
    option chips `Aa` (Alt+C case), `.*` (Alt+R regex), `ab` (Alt+W whole
    word), `inc`/`exc` (Ctrl+I/E comma-separated globs) and `✕` clear.
    `Ctrl+H`, `Ctrl+I` and `Ctrl+E` (or clicking `inc`/`exc`) open inline
    replace / include-glob / exclude-glob rows directly in the sidebar; typing
    edits the focused input, `Tab`/`Shift+Tab` cycle through the visible
    inputs, `Enter` in the replace row runs replace-all asynchronously
    (progress in the summary line, `Esc` cancels between files and reports
    partial results), `Alt+Enter` replaces only the selected match row, and
    `Esc` closes all secondary inputs before leaving the sidebar. *Replace in
    Files* keeps a prompt flow when the view is not focused and replaces
    across every workspace folder (literal, regex with `$1`, smart-case,
    whole word, include/exclude), reloading clean open tabs and leaving dirty
    buffers untouched with a warning. Commands: `search.clear`,
    `search.collapseAll`, `search.expandAll`, `search.help`,
    `search.configureDebounce`.
  - **Source Control** — per-repository groups (Staged/Changes, list or tree
    view), commit box with history recall, history paging and commit details,
    stage/unstage/discard/commit, Pull/Push/Sync/New Branch, conflict editor
    entry, GitHub pull request reviews (PR header/meta/file rows and an
    aggregated PR diff tab), GitHub permalinks, and Jujutsu repositories
    (single Changes section, `jj commit`/`jj restore`/`jj undo`, change IDs
    and bookmarks in history). `Enter` or click opens the file or diff; `r`
    refreshes (`Ctrl+Shift+G`). In multi-root workspaces each repository is
    listed under its own folder header and the status-bar branch follows the
    active tab's repository.
  - **Run and Debug** — launch targets from `.oen/launch.json` (falling back
    to `.vscode/launch.json`), session state with Continue / Step Over / Step
    Into / Step Out / Pause / Stop actions, *Start Debugging*
    (`F5`), *Configure launch.json…* (creates a template when missing) and
    *Debug Adapters*; keyboard/click rows plus row and pane right-click menus.
    When no configuration exists it shows `No launch configurations.`
    (`Ctrl+Shift+D`).
  - **Extensions** — installed plugins with state dots and versions; `Enter`
    or click enables/disables; `r` reloads; `Ctrl+Shift+X`.
- **Editor** — hybrid line numbers, cursorline, indent guides, selection,
  multi-cursor (`Ctrl+D`, `Ctrl+K L`, `Alt+Click`, `Alt+Shift` arrows, …),
  line operations, text transforms, comment toggle, bracket matching,
  indent folding (`Ctrl+K [ / 0 / 9`), smart auto-indent / dedent / bracket
  pairing, auto surround (typing a bracket/quote with a selection wraps it),
  optional bracket-pair colorization, soft wrapping per language (`word` /
  `character`, column cap, visual-row navigation and scrolling), gutter styles
  `minimal` / `compact` / `extended` (the extended gutter adds fold chevrons),
  `syntaxHighlight` toggle, `fullLineSelection` semantics, `.editorconfig` and
  indent detection, status-bar indentation selector (click *Spaces: N* to
  convert indentation as one undo step), horizontal scroll.
- **Links & context menus** — Ctrl+hover underlines HTTP(S) URLs and
  `path:line[:col]` file references; Ctrl+click opens the browser or the file
  at that line/column. With `"linksNative": true` web URLs are emitted as
  OSC 8 terminal hyperlinks (the outer terminal handles hover/click while file
  references still open in the editor). Right-clicking a tab, the editor area,
  a panel tab or an Explorer/Source Control row opens a context menu. The
  editor menu exposes Cut/Copy/Paste/Select All, Go to Definition, Find All
  References, Rename Symbol…, Show Code Actions…, Organize Imports, Fix All,
  **Format** and **Transform** submenus, Find/Replace, Go to Line and Command
  Palette; right-click first moves the caret to the clicked cell (and keeps an
  existing selection when clicking inside it). Tabs can be dragged within and
  across groups.
- **Bottom/right panel** — `Ctrl+K B` toggles the docked panel with
  **Problems** (diagnostics aggregated across open tabs with severity icons,
  location and message; `Enter` or double-click jumps to the file position),
  **Output** (shared multi-channel log: LSP server logs, plugin channels,
  search/replace summaries, formatter, `debug:<target>` and update notices;
  wrapped long lines, auto-follow of new output, `[`/`]` or arrows switch
  channels, `c` clears the selected channel, `f` toggles follow), **References**
  (results of *Find All References* / `Ctrl+Shift+R` with source previews and
  keyboard/mouse jumps) and **Terminal** (integrated terminal, see below), plus
  panel views contributed by plugins (`contributes.views` location `panel`).
  *Panel: Dock Right / Dock Bottom* (`panel.dockRight`/`dockBottom`/
  `toggleDock`) moves the panel beside the editor; `panel.taller`/`shorter`
  resize height (or width when docked right). Tab order is persisted in
  `state.json` (*Panel: Move Tab Left/Right* or right-click a panel tab with
  Dock radio items), the panel state saves its active tab/dock/size, and
  `panel.position` / `panel.restoreVisibility` control the initial dock and
  whether the panel reopens at startup (a restored Terminal tab starts a shell
  without stealing editor focus). Click tabs, scroll rows, or focus the panel
  with `F6`; `Tab`/`Shift+Tab` or `p`/`o`/`t`/`r` switch tabs when the terminal
  has no session, `j`/`k` and `Enter` navigate rows, `Esc` returns to the
  editor.
- **Integrated terminal** — real PTY-backed shells (pure-Go VT/xterm emulator
  via `xterm-go`, `go-pty` for Unix PTY / Windows ConPTY): `Ctrl+T` toggles
  the terminal panel at half height, `Alt+T` toggles fullscreen, `Ctrl+K T`
  starts a new terminal tab (vertical tab bar on the left edge of the panel,
  click to switch, *Terminal: Rename*), *Terminal: Kill Active Terminal* /
  *Close All*, and an exited shell shows a restart hint (`Enter` restarts).
  Programs also run in **editor terminal tabs** (*Terminal: New Terminal in
  Editor*): rename, move across splits or to the panel and back, close/kill
  on tab close, auto-close when the program exits, and keep output with
  `Enter` to restart (`keepOpen` for apps). Rendering maps the 16 ANSI colours
  from the active theme (live on theme switch) plus 256-colour and 24-bit
  RGB, bold / dim / italic / underline / strikethrough / blink / inverse,
  wide characters, alternate screen, block cursor when focused and
  `padding_x` horizontal padding; the normal buffer keeps a scrollbar column
  with a draggable thumb. Scrollback is configurable (`terminal.scrollback`,
  default 1000); mouse wheel scrolls 3 lines, `Shift+PgUp`/`Shift+PgDn` half
  a page, and any key snap-back returns to live output. Drag to select text,
  `Ctrl+C` / `Ctrl+Shift+C` copies the selection (otherwise `Ctrl+C` sends
  `^C`), `Ctrl+V` / `Ctrl+Shift+V` pastes (`terminal.ctrlVPastes` can turn
  Ctrl+V into a literal `^V`), `terminal.selectionStyle` chooses background
  or inverted selection, and with `keyboard.modifierKey` enabling Super/Cmd,
  `Super+V` pastes and `Super+C` copies selected text (no interrupt without a
  selection). `terminal.shell` and `terminal.args` customise the shell;
  `terminal.shellIntegration` starts bash with an `--rcfile` that keeps
  `~/.bashrc`, aliases and `PROMPT_COMMAND` and adds OSC 133 prompt marks
  (fish does this natively; custom `args` skip the rcfile), and resizing
  clears the old prompt before the shell redraws it.
  **Mouse & links**: SGR mouse reporting is forwarded to programs that enable
  mouse tracking (`1000`/`1002`/`1003` + `1006`), including wheel and drags;
  legacy tracking stays local. Ctrl+click (also Super+click when enabled)
  opens file paths with `:line:col` resolved against the terminal's working
  directory, HTTP(S) URLs wrapped across rows, and explicit OSC 8 links
  (target takes precedence over the label; local `file://` links open in the
  editor). Ctrl-hover underlines links. With `"links": { "native": true }`
  (or legacy `linksNative: true`) web targets and detected plain URLs are
  forwarded as OSC 8 cell metadata for the outer terminal and are not opened
  locally; plain file paths still open inside the editor.
  **Shortcut forwarding**: while a terminal is focused, global shortcuts and
  chords take priority and editor-scoped ones are passed to the shell
  (`Ctrl+D`, `Ctrl+L` prefixes, …). `Ctrl+K` (rebindable *Terminal: Send Next
  Key to Terminal*, `terminal.sendNextKey`) arms the next key: Ctrl/Alt/Super
  combos are encoded straight to the program (`Ctrl+K Ctrl+P` sends `^P`),
  while plain/Shift keys complete global chords (`Ctrl+K C` opens the command
  palette) or send the continuation key. Enable
  `terminal.forwardShortcuts` to pass reserved shortcuts and the first
  `Ctrl+K` directly to the terminal (local clipboard and scrolling still
  work); `Ctrl+F6` toggles forwarding for the current session without changing
  the saved default, and `keyboard.modifierKey` (`control`, `control+super`,
  `super`) chooses which physical modifier drives Ctrl-bound shortcuts and
  Super clipboard actions.
  **Process cleanup**: closing a tab/terminal sends SIGHUP to the session's
  process group and SIGKILL after a short grace period on Unix (Windows uses
  `taskkill /T /F`), and quitting closes every panel and editor terminal.
- **Apps sidebar** — configured through `applications[]` in `settings.json`
  (name, command-text, command, args, icon, openWith, cwd, location
  `editor`|`panel`, padding_x, keepOpen) with `{file}`, `{dir}` and
  `{workspace}` placeholders. The Apps view lists apps with icons and a
  search field (`/` or click), runs the selected app with `Enter`/double
  click, focuses an already-running instance instead of starting another,
  and keeps retained output tabs after exit. The row `⋮` menu or right-click
  offers Run App / Remove App / Add App…; the empty view and palette exposed
  *Apps: Add App…* modal dialog (Name, Command, Arguments, Command text, Icon,
  Directory, Location, Padding X, Show in Open with, Keep open — the last two
  enabled by default) validates input and saves to `settings.json`; removing
  an app leaves running terminals open. Every app contributes a palette
  command `App: <command-text>` (`apps.run:<name>`) that can be bound in
  keybindings. Explorer's right-click **Open with** submenu lists `openWith`
  apps for files, folders and workspace roots plus *Add App…*, launching
  against the clicked path without switching the current file tab; *File:
  Open Current File With…* lists all configured apps and resolves the current
  saved file (or the last file tab while an app tab is in front; file-
  dependent arguments are omitted when no saved file exists). `Explorer: Open
  in Terminal` opens a panel terminal in the selected folder.
- **Menu bar** — optional top strip (`Alt+Shift+M` or *Toggle Menu Bar*) with
  working drop-down menus for File, Edit, Selection, View, Go, Run, Terminal
  and Help; click a title or use `menu.*` commands (ttt preset: `Alt+F/E/S/V/O/H`).
  The Options menu opens settings filtered by section (Editor, Appearance,
  Files, Keymap, General) and quick toggles (word wrap, tab bar style, gutter
  style, full-line selection, trailing newline, syntax highlighting, native
  links, menu bar, indentation).
- **Find & replace bar** — `Ctrl+F` / `Ctrl+R` with regex (`Alt+R`), case
  (`Alt+C`), `F3` / `Shift+F3`, capture-group replacement, single-undo
  replace-current/all, streamed background scanning for large files with
  cancellation, counter with `+` overflow, and `Ctrl+G` go-to-line.
- **Syntax** — a grammar registry backed by `textmate-go` with **126 bundled
  TextMate grammars** (plus an embedded Just grammar for `justfile`s) mapped
  onto the theme's semantic palette, per-line span caching and filename/suffix
  detection. `editor.grammars` loads external `.tmLanguage.json` grammars
  (relative paths resolve against the workspace root; workspace settings
  replace the user list); external entries override bundled grammars, support
  cross-grammar `include` and `*.ext` globs, and missing/invalid grammars are
  reported on the Output `syntax` channel. **Change Language Mode…** (status
  bar language item, command palette or `editor.changeLanguageMode`) offers
  Auto Detect, Plain Text and every bundled/external grammar per tab; the
  choice is remembered across Save As, rename and restarts (`lang` in the
  session), without touching LSP or wrap overrides, and is refused while
  `syntaxHighlight` is off.
- **LSP** — lazily launched per language (`gopls` by default for Go):
  auto-completion popup with kind icons, live filtering while you type or
  backspace, a documentation pane with 500ms `completionItem/resolve`
  fallback, snippet expansion (`${1:…}`, `$1`, choices, escapes) that lands
  the cursor on the first tabstop in a single undo step, and file path
  completion for `./`, `../`, absolute, drive-letter and `~/` paths;
  multi-server aggregation (`lspServers` entries with `order`, `primary`,
  `env`, `initializationOptions`; legacy `lsp[lang]` remains supported)
  merges completions (deduped, each item resolves against its origin server),
  hover text, navigation locations and references, and keeps per-server
  diagnostics merged in provider order; signature help tries servers in order
  and falls back after `lspProviderGracePeriod` (default 500ms), dropping late
  replies from a slow primary; only the primary server owns edits and its
  `workspace/applyEdit` requests are accepted. Hover popups; signature help
  triggered on `(`/`,` (or server trigger characters) showing the active
  overload/parameter, cycled with `Alt+Up`/`Alt+Down`;
  go-to-definition/implementation/type-definition with a keyboard and mouse
  location picker when a request returns several targets; and diagnostics with
  inline range underlines, gutter signs, clickable error/warning counts in the
  status bar, and a Problems panel grouped by file with per-severity totals.
  Workspace diagnostics (`workspace/diagnostic`, result ids and refresh) list
  findings for unopened files; closing a file clears its diagnostics. Hover
  shows diagnostics before multi-server documentation (markdown cleaned to
  wrapped text); pointer hover runs after `lspHoverDelay` (default 300ms) and
  can be disabled with `lspHover: false`. Pointer hovers dismiss automatically
  as soon as the pointer moves off the anchor cell and the popup (moving onto
  the popup keeps it readable; a 20s fallback deadline covers terminals without
  pointer-leave events; keyboard hovers stay until `Esc`), and the hover popup
  itself has a right-click menu (Copy Hover Text / Close Hover). Find All
  References merges servers,
  dedupes locations, uses a shared 10s timeout and keeps successful results
  when another server fails. Completion debounce (150ms),
  auto-suggest, signature help and path completion are controlled by the
  `autocomplete` settings block (workspace-overridable). The status bar shows
  an LSP indicator (`LSP ` ready, `LSP… ` starting, `LSP ! ` failed; ready
  when any configured server is alive); clicking it opens Output on the `lsp`
  channel. The client library (`internal/lsp`) covers the full protocol method
  set — completion (trigger characters, `completionItem/resolve` with
  additional text edits, snippet support), signature help, hover,
  definition/implementation/type definition (locations and location links),
  references, rename with normalized `WorkspaceEdit`s, formatting/range
  formatting, code actions, inlay hints with resolve, pushed diagnostics and
  pull document/workspace diagnostics — plus server-initiated
  `workspace/applyEdit`, `workspace/configuration`, `workspace/workspaceFolders`
  and `workspace/*/refresh` requests. The editing toolchain is wired too:
  `F2` rename (defaults to the identifier under the caret, applies multi-file
  workspace edits to open tabs in one undo step and to unopened files,
  optionally saves with `lspSaveOnRename`, and reports failures); `Ctrl+.` code
  actions palette (multi-server `[lang:id]` prefixes, preferred actions first,
  only the server's own diagnostics sent as context, `codeAction/resolve`,
  `workspace/executeCommand`, primary-only workspace edits), Organize Imports
  / Fix All source actions and `lspCodeActionsOnSave`; Format Document /
  Format Selection through LSP or external `formatters` (language/extension
  match, stdin to stdout, `{file}`/`{dir}`/`{workspace}` argument expansion,
  5s timeout, empty-output rejection, external-first with LSP fallback) plus
  `formatOnSave`; and inlay hints (off by default; `inlayHints`,
  `inlayHintsByLanguage` and per-server `inlayHints`; `inlayHint/resolve`
  tooltips, `workspace/inlayHint/refresh`, inline rendering with caret/copy/
  mouse mapping avoidance and hover tooltips). `lspEnabled: false` skips
  starting servers. Server operations are wired: *LSP: Restart Server…* lists
  the active language's configured servers and restarts the chosen one,
  *LSP: Show Server Log* opens Output on the `lsp` channel, a missing binary
  raises a one-time toast/log entry with install guidance and marks the
  indicator `LSP ! `, and an unexpected server exit is logged, retired and
  auto-restarted up to three times (the crash counter resets on manual
  restart; when exhausted the server stays failed with a hint to restart
  manually). `settings` on an `lspServers` entry is delivered through
  `workspace/didChangeConfiguration` after initialization and also answers
  `workspace/configuration` requests, while catalog defaults for
  `initializationOptions`/`settings` (plus per-language overrides) merge
  beneath explicit configuration. The **Language Tools** sidebar lists the
  full bundled language-tool catalog: 30 LSP servers (Go, TypeScript/TSX,
  Python, C/C++, Rust, Java, C#, Lua, Ruby, PHP, Bash, YAML, JSON, CSS, HTML,
  Markdown, Tailwind CSS, LaTeX, Terraform, Dockerfile, SQL, Elixir, Gleam,
  Zig, Dart, Vue, Svelte, Astro, Kotlin, Swift) with languages/extensions,
  root markers, initialization options, settings, inlay-hint defaults and
  install links, plus Formatters (8) and Debug adapters (9) tabs. Rows show
  PATH detection (`Found`/`Not found`) with a cached rescan (`r` or Rescan
  PATH); *Enter* toggles an LSP server, writing a full `lspServers` entry to
  `settings.json` (or removing it / blanking a matching legacy `lsp[lang]`
  entry) and restarting servers for that language. Row and pane right-click
  menus offer Enable/Disable, Copy Command, Copy Install Instructions, Open
  Install Page and Rescan PATH. The **Outline** sidebar shows a live symbol
  tree for the active file: hierarchical `DocumentSymbol` and legacy flat
  `SymbolInformation` responses from every server for the tab are merged,
  deduplicated by selection position/name, nested by parent and sorted by
  source position. Clicking a row or pressing Enter jumps to the symbol
  (UTF-16 columns converted to runes), arrows fold/expand children, `r`
  rescans, and the sidebar title offers Refresh / Go to Symbol / Collapse
  All. *Go to Symbol…* (`outline.gotoSymbol`) opens a palette over all
  symbols (fetching symbols asynchronously when not cached); the outline also
  refreshes on edits with a 300ms debounce. Outline rows and background have
  right-click menus (Go to Symbol, Collapse/Expand Children, Copy Symbol Name,
  Refresh Outline, Collapse/Expand All). Status bar LSP, language and
  indentation items now have their own right-click menus (show/restart server,
  hover-hints toggle, Outline/symbol entries, language mode, indentation and
  line-ending entries), and the View/Go menus expose Outline, Language Tools,
  Formatters, Debug Adapters, Restart Language Server…, Show Language Server
  Log, Go to Symbol in Editor…, Markdown: Toggle Preview and Change Line
  Ending…; the editor right-click menu also carries the Markdown preview
  actions. **Markdown preview** (`markdown.togglePreview`, `Ctrl+Shift+V`)
  renders the active Markdown tab in place without touching the source buffer
  (cursor, scroll, selections and undo history are preserved), including live
  unsaved edits, headings, emphasis, strikethrough, inline code, fenced code,
  blockquotes, nested/task lists, tables, horizontal rules, links and
  collapsible `<details open>/<summary>` blocks (click the marker or press
  Enter/Space). Preview supports keyboard and mouse selection/copy (cut and
  paste are blocked with a read-only notice), wheel/key scrolling, link
  activation via Enter/`o`/Ctrl+click (external URLs, relative files and
  `#anchors`), wheel scrolling independent of the source view, a centered
  column limited by `markdownWrapWidth`, and `markdownRememberViewState`
  (default on) which persists the last source/preview choice in `state.json`
  so new windows open Markdown in the remembered view; search/outline/location
  jumps force the source view without changing that memory. Images in local
  Markdown files are drawn with the kitty or iTerm2 graphics protocol when the
  environment advertises one, and fall back to an `[image: alt]` plus source
  path block otherwise (remote URLs always use the text fallback). The status
  bar shows the active line ending (`LF`/`CRLF`): click it (or run *Change Line
  Ending…*) to pick LF/CRLF, and right-click for a radio menu plus the current
  encoding fidelity (`UTF-8` / `UTF-8 with BOM`). Changing line endings only
  changes serialization, preserves the BOM and text, marks the document dirty,
  and writes the chosen line ending on save.
- **Debugger (P7, first batch)** — DAP client with stdio / TCP / named-pipe
  transports, initialize capability negotiation, launch/attach,
  configurationDone, breakpoints, continue/step/pause, threads, stack frames,
  scopes, variables, evaluate and disconnect; `debug.adapters` settings with
  nine catalog debug adapters (Delve, debugpy, CodeLLDB, lldb-dap, GDB,
  NetCoreDbg, PHP, Bash, js-debug) enriched with launch templates and
  enable/disable write-back in Language Tools → Debug; `.oen/launch.json`
  parsing (JSONC, `${workspaceFolder}`/`${file}`/`${env:…}` variables and
  `${command:pickProcess}` process picker), template creation and atomic
  writes; Run & Debug sidebar driving sessions over a fake-DAP-tested client,
  streaming adapter output to the `debug:<target>` Output channel. Editor
  right-click menus gain a **Debug** submenu; Run menu entries and
  F5/Shift+F5/F10/F11/Shift+F11 commands are wired. Breakpoints, Watch,
  Variables/Call Stack UI, disassembly and integrated terminal consoles
  remain for later P7 batches.
- **Git** — branch pill (follows the active tab's folder in multi-root
  workspaces), per-file badges and added/modified/deleted gutter bars computed
  against `HEAD`, *Git: Clone Repository…*, GitHub permalinks (*GitHub: Copy
  Permalink* / *Open Permalink in Browser*, selection line range included),
  pull request review from the command palette or `oen <PR URL> [dir]`, and
  Jujutsu (`jj`) repositories via the SCM provider layer (`scm.providers`).
- **Command registry & palettes** — every action goes through one command
  registry; fuzzy file finder, buffer switcher, command palette (with live
  shortcut hints, plugin commands merged), editable keymap palette and settings
  toggles.
- **Keybinding editor** — *Open Keyboard Shortcuts* lists every active binding:
  `Enter` prompts for a new chord sequence (pre-filled; e.g. `ctrl+k ctrl+s`,
  `ctrl+alt+p`), replacing the old default chord with an unbind entry so it no
  longer fires, and warns when the new chord conflicts with another command.
  `Delete` removes a shortcut, *Reset All Custom Keybindings…* clears every user
  override after confirmation. All edits are saved to `keybindings.json`.
- **Clipboard** — copy/cut/paste use the system clipboard (Win32 API, macOS
  `pbcopy`/`pbpaste`, Linux `wl-clipboard`/`xclip`/`xsel`) with an in-process
  fallback when no backend is available; pasted CRLF is normalized to LF.
- **Keymap engine** — `when` contexts, multi-chord sequences, user overrides
  in `~/.config/one-editor-new/keybindings.json`, a VS Code-habit default
  preset and a `ttt` preset (`"keymapPreset": "ttt"`) mirroring ttt's default
  shortcuts. Which-key hints appear while a chord prefix is pending.
- **Live grep** — `Ctrl+K /` streams workspace matches as you type (ripgrep
  when it is on `PATH`, a built-in Go walker otherwise), with smart-case and
  highlighted hits; `Enter` jumps to the file, line and column.
- **Quick open help & history** — typing `?` in Find File (`Ctrl+P`) or the
  command palette switches to searchable Help Topics (shortcuts, commands,
  multi-cursor, search, settings, multi-root workspaces, clone, Explorer
  actions, …). Find File lists recently opened files first on an empty query
  (persisted in `state.json`, across workspaces) and searches every workspace
  folder with root-prefixed paths. The command palette lists recently used
  commands first (MRU, persisted in `state.json`), so the palette shortcut
  followed by `Enter` repeats the last command. *Outline: Show Symbols* is the
  entry point for the P6 symbol outline; *Git: Clone Repository…* prompts for a
  URL and target directory, clones asynchronously and adds the clone to the
  workspace.
- **Multi-root workspaces & CLI** — `Workspace: Add Folder to Workspace…`,
  `Remove Folder from Workspace…` (duplicates are ignored, the last folder
  cannot be removed), `Workspace: Save Workspace As…` writes a JSON workspace
  file with `folders` stored relative to the file (`{"folders":[{"path":
  "app","name":"App"}]}`), and `--workspace <file>` / *Open Workspace from
  File…* restore it. The CLI accepts any mix of folders and files; files may
  carry `:line` / `:line:col` locations, `--welcome` skips session restore,
  `-` or piped stdin opens an unsaved untitled buffer, and a file-only
  invocation switches to a single-file window (only those files in the
  Explorer/quick open, no session written).
- **External file changes** — clean files reload automatically when changed
  on disk (up to `autoReloadMaxMB`); dirty/oversized files show `↻ Reload`
  in the status bar and can be reloaded via *Reload File from Disk*.
- **Large-file protection** — configurable highlight cutoff and read-only
  threshold (`largeFileHighlightMB`, `largeFileReadOnlyMB`).
- **Workbench scaffold** — bottom panel placeholder (Problems / Output /
  Terminal), optional top menu strip (`Alt+Shift+M`), tab bar styles
  `extended` / `hidden` / `auto-hide`, notifications, status items (cursor
  count, indentation, READ ONLY, ↻ Reload).
- **Settings & keybindings** — schema-driven settings palette (`Ctrl+,`):
  booleans toggle, enums cycle, numbers/strings prompt and validate; every
  change is written to `settings.json`. Workspace overrides in
  `.oen/settings.json` merge on top of user settings; a corrupt
  `settings.json` is backed up to `settings.json.bak` with a startup notice.
  JSON commands open settings/workspace settings/keybindings for direct
  editing, and *Reload Settings* re-reads them without restarting. Terminal
  settings live under `"terminal": { "shell", "args", "padding_x",
  "scrollback", "ctrlVPastes", "forwardShortcuts", "selectionStyle",
  "shellIntegration" }`; structured blocks mirror ttt JSON:
  `"keyboard": { "modifierKey": "control"|"control+super"|"super" }`,
  `"panel": { "position": "bottom"|"right", "restoreVisibility": false }`,
  `"links": { "native": false }` (legacy `linksNative` is still honoured)
  and `"applications": [ … ]` (workspace overlays merge all blocks field by
  field; see the Apps sidebar section). External grammars use the `editor`
  block: `"editor": { "grammars": [ { "path": "grammars/just.tmLanguage.json",
  "language": "just", "scope": "source.just", "fileTypes": ["justfile"],
  "aliases": ["just"], "plugin": "lang-just" } ] }` — `path` is relative to
  the workspace root, `language` is normalized to lower case, and
  `scope`/`fileTypes`/`aliases` default to the values in the grammar file.
- **Themes** — palette-override JSON files; drop a file in
  `~/.config/one-editor-new/themes/<name>.json` and set `"theme": "<name>"`.
- **Mouse** — click tabs to switch/close, drag tabs within and across groups,
  drag dividers, click/drag to select, `Alt+Click` to add a cursor, wheel to
  scroll.

## Keybindings

Defaults follow VS Code habits (`"keymapPreset": "vscode"`). Set
`"keymapPreset": "ttt"` to use the ttt reference preset (`Ctrl+P` command
palette, `Ctrl+K P` quick open, `Ctrl+T` terminal, …). Both presets are
regular binding tables; override, add or remove bindings in
`~/.config/one-editor-new/keybindings.json`:

```jsonc
[
  { "key": "ctrl+shift+o", "command": "file.quickOpen" },
  { "key": "ctrl+p", "command": "-" },                          // unbind
  { "key": "ctrl+alt+d", "command": "editor.duplicateLine", "when": "editorTextFocus" }
]
```

*Preferences: Open Keyboard Shortcuts (JSON)* creates/opens the file; *Open
Keyboard Shortcuts* (`Ctrl+K ?`) shows the resolved binding table.

| Shortcut | Command |
| --- | --- |
| `Ctrl+Shift+P` / `F1` | Command palette (VS Code preset) |
| `Ctrl+P` | Find File (quick open) |
| `Ctrl+K` then `f` / `/` / `e` / `c` / `?` | Legacy aliases: quick open / grep / explorer / commands / keymaps |
| `Ctrl+Shift+E` / `Ctrl+Shift+F` / `Ctrl+Shift+G` | Sidebar views: Explorer / Search / Source Control |
| `Ctrl+Shift+D` / `Ctrl+Shift+X` | Sidebar views: Run and Debug / Extensions |
| `Ctrl+Alt+B` | Toggle the secondary (AI) side bar |
| `Ctrl+G` | Go to line (`:line`) |
| `Ctrl+N` / `Ctrl+S` / `Ctrl+K S` | New file / Save / Save as |
| `Ctrl+W` | Close buffer (press twice to discard unsaved changes) |
| `Ctrl+B` / `Ctrl+0` | Toggle explorer / focus sidebar |
| `Ctrl+\` | Split editor right (`Split: Split Down`, `Close Split`, `Equalize Sizes` in the palette) |
| Click *Spaces: N* / *Tabs: N* in the status bar | Indentation selector (converts the buffer; one undo step) |
| Click the language item in the status bar / *Change Language Mode…* | Per-tab language mode (Auto Detect, Plain Text, any grammar) |
| Click the `LF` / `CRLF` status item / *Change Line Ending…* | Pick LF or CRLF for the active buffer (BOM/content preserved, dirty flagged) |
| `Ctrl+Shift+V` (editor focus) | Toggle Markdown Preview for the active Markdown tab (source state preserved) |
| Click the LSP indicator in the status bar | Open Output on the `lsp` channel |
| Right-click the LSP / language / indentation / EOL status items | Server log/restart, hover hints, outline/symbol, language mode, indentation, line ending (LF/CRLF + encoding) menus |
| *Outline* sidebar / *Go to Symbol…* | Live symbol tree (Enter/click jump, arrows fold, `r` refresh); fuzzy symbol palette over all servers |
| `Ctrl+K Ctrl+S` / `Ctrl+K ?` | Keybinding editor (Enter edit · Delete remove) |
| `Ctrl+Shift+K` (VS Code) / `Ctrl+K K` (ttt) | Delete line |
| `Alt+Up` / `Alt+Down` | Move line or selected lines |
| `Ctrl+K J` / `Ctrl+K O` / `Ctrl+K M` | Join lines / sort ascending / go to matching bracket |
| `Ctrl+/` | Toggle line comment |
| `Ctrl+Enter` | Insert line below (`Insert Line Above` in the palette) |
| `Ctrl+D` / `Ctrl+K L` / `Ctrl+K U` | Add next occurrence / select all occurrences / undo cursor |
| `Alt+Click` / `Alt+Shift+↑/↓` / `Alt+Shift+I` | Add cursor / add cursor above-below / split selection into lines |
| `Ctrl+K [` / `Ctrl+K 0` / `Ctrl+K 9` | Toggle fold / fold all / unfold all |
| Right-click tab / editor / sidebar rows | Tab/editor menus (LSP actions, Debug submenu, Markdown preview, Format/Transform submenus, caret placement), Explorer, Source Control, Outline, Language Tools and Run and Debug row/pane menus, hover popup (Copy/Close) |
| `F5` / `Shift+F5` | Start or continue debugging / stop debugging |
| `F10` / `F11` / `Shift+F11` | Debug Step Over / Step Into / Step Out (while paused) |
| `Ctrl+hover` / `Ctrl+click` | Underline and open URLs and `path:line:col` references |
| `Ctrl+F` / `Ctrl+R` / `Ctrl+H` | Find / replace (bar), `F3` / `Shift+F3` next-previous |
| `Alt+C` / `Alt+R` / `Alt+X` (in find bar) | Toggle case-sensitive / regex |
| `Ctrl+Enter` / `Ctrl+Alt+Enter` (in find bar) | Replace current / replace all (single undo step) |
| `Ctrl+Up` / `Ctrl+Down` | Scroll viewport one line keeping the caret |
| `Ctrl+K PgUp` / `Ctrl+K PgDn` | Scroll half a page with the caret |
| `Ctrl+Z` / `Ctrl+Y` | Undo / redo |
| `Ctrl+C` / `Ctrl+X` / `Ctrl+V` / `Ctrl+A` | Copy / cut / paste / select all |
| `Ctrl+←/→`, `Ctrl+Shift+←/→`, `Alt+Backspace`, `Alt+Delete`, `Ctrl+Delete` | Word navigation and deletion |
| `Ctrl+Home/End`, `Ctrl+Shift+Home/End` | File start/end |
| `Home` | Smart home (first non-blank, then column 0) |
| `Alt+.` / `Alt+,` | Next / previous tab |
| `Ctrl+K Enter` | Pin / unpin tab |
| `Ctrl+K ←/→/↑/↓` | Focus editor group in that direction |
| `F6` / `Shift+F6` | Cycle editor groups → sidebar → panel |
| `Ctrl+Q` | Quit (press twice when there are unsaved changes) |
| `Ctrl+Space` / `Ctrl+U` (ttt) | Trigger completion |
| `F12` / `Shift+F12` / `Ctrl+Shift+F12` | Go to Definition / Implementation / Type Definition |
| `Ctrl+L I` / `Ctrl+L T` (ttt) | Go to Implementation / Type Definition |
| While completion popup is open: `↑/↓`/`PgUp/PgDn`, `Enter`/`Tab`, `Esc` | Navigate / accept / dismiss completion |
| While signature help is open: `Alt+Up`/`Alt+Down`, `Esc` | Cycle overloads / dismiss signature help |
| `Alt+Shift+M` | Toggle the menu strip |
| `Ctrl+K B` | Toggle bottom panel |
| `Esc` | Close popup/find bar, collapse cursors, clear selection, cancel tab drag |
| `Enter` / `Tab` | Accept completion while the popup is open |

The keymap viewer (`Ctrl+K ?`, or *Open Keyboard Shortcuts* in the palette)
lists every active binding with its `when` clause.

## Settings

`~/.config/one-editor-new/settings.json` (JSONC: comments and trailing commas
are accepted). Every key is optional.

```jsonc
{
  "theme": "lazyvim",       // bundled theme or a file in ~/.config/one-editor-new/themes/
  "tabSize": 4,
  "useTabs": false,
  "showExplorer": true,
  "explorerWidth": 28,
  "keymapPreset": "vscode", // or "ttt"
  "wordWrap": false,
  "wordWrapColumn": 0,     // 0 = pane width
  "wordWrapBreak": "word", // or "character"
  "languageOverrides": { "markdown": { "wordWrapColumn": 65 } },
  "autoIndent": true, "autoDedent": true, "autoClose": true,
  "restoreTabs": true,     // restore layout/groups/tabs on start
  "autoReload": true, "autoReloadMaxMB": 64,
  "largeFileHighlightMB": 2, "largeFileReadOnlyMB": 10,
  "showLineNumbers": true, "showIndentGuides": true,
  "showTrailingNewline": true, // false drops the extra last line on load/save
  "gutterStyle": "compact", // minimal | compact | extended
  "syntaxHighlight": true,
  "linksNative": false,     // emit OSC 8 web links for the outer terminal
  "fullLineSelection": false,
  "highlightActiveSplit": true,
  "lsp": {
    "go": "gopls",
    "typescript": "typescript-language-server --stdio",
    "tsx": "typescript-language-server --stdio",
    "python": "pyright-langserver --stdio"
  },
  // Optional additional/override servers. Explicit ids reserve that server
  // id; higher priority is Primary, then lower "order", then config order.
  "lspServers": [
    {
      "id": "go-extra",
      "command": "my-go-lsp --stdio",
      "languages": ["go"],
      "order": 2,
      "primary": false,
      "rootMarkers": [".git", "go.mod"],
      "initializationOptions": {"usePlaceholders": true},
      "settings": {"gopls": {"staticcheck": true}},
      "inlayHints": true,
      "env": ["MY_LSP_MODE=strict"]
    }
  ],
  "lspProviderGracePeriod": 500, // ms to wait for primary before falling back
  "lspEnabled": true,            // false skips starting language servers
  "lspHover": true,             // pointer/keyboard hover popups (default on)
  "lspHoverDelay": 300,         // ms pointer must rest before hover (0..5000)
  "lspSaveOnRename": false,     // save modified open tabs after an LSP rename
  "lspCodeActionsOnSave": [],   // e.g. ["source.organizeImports", "source.fixAll"]
  "formatOnSave": false,        // format through external formatter or LSP on save
  "formatters": [               // external formatters matched by language/extensions
    {"language": "go", "extensions": ["go"], "command": "gofmt", "args": []}
  ],
  "inlayHints": false,          // global default off
  "inlayHintsByLanguage": {"go": true}, // per-language override
  "markdown": {
    "rememberViewState": true, // reopen Markdown in last source/preview view
    "wrapWidth": 0             // preview max column width, 0 = fit pane (0..500)
  },
  "autocomplete": {
    "autoSuggest": true,     // pop completion automatically after identifiers
    "signatureHelp": true,   // show signature help on "(" / ","
    "pathCompletion": true,  // complete ./ ../ / ~/ and drive-letter paths
    "debounce": 150          // ms, clamped to 10..2000
  }
}
```

Settings can also be toggled from the settings palette (*Open Settings*, also
`Ctrl+,`); each change is written back to `settings.json`.

Set `OEN_CONFIG_DIR` to relocate the configuration directory. Language servers
are only started when a file of that language is opened and the binary is found
on `PATH`; missing servers are logged to Output on the `lsp` channel and do not
block other configured servers for the same language.

## Plugins (P1 kernel)

The P1 plugin kernel is in place. Plugins are directories under
`~/.config/one-editor-new/plugins/<id>/` (set `OEN_CONFIG_DIR` to relocate the
config root) containing `plugin.json` and an optional Lua entry script. The
manifest declares `id`, `version`, `apiVersion`, `engines.oen`, `main`,
`activationEvents`, `contributes` and `permissions`; unknown fields and
unsupported contribution points are reported as warnings instead of failing
the plugin.

Supported contributions in P1: `commands`, `views`, `statusBarItems`,
`themes`, `locales` and `configuration`. Activation events: `onStartup`,
`onCommand:<id>`, `onView:<id>` (commands and views also activate lazily
automatically).

```jsonc
// ~/.config/one-editor-new/plugins/my-plugin/plugin.json
{
  "id": "my-plugin",
  "name": "My Plugin",
  "version": "0.1.0",
  "apiVersion": 1,
  "engines": { "oen": ">=0.2.0" },
  "main": "main.lua",
  "contributes": {
    "commands": [{ "id": "my-plugin.hello", "title": "Hello", "category": "Demo" }]
  },
  "permissions": { "workspace.read": ["src"] } // omit for no permissions
}
```

```lua
-- main.lua
local oen = require("oen")
oen.commands.register("my-plugin.hello", function()
  local files = oen.workspace.list()   -- permission-gated
  oen.log("found " .. tostring(#files) .. " files")
  oen.ui.notify("info", "Hello!")
end)
```

- **Lua API** (`require("oen")`): `commands.register(id, fn)` (declared
  commands only), `commands.execute(id)`, `ui.notify([level,] msg)`,
  `workspace.root()`, `workspace.readFile(rel)`, `workspace.writeFile(rel, text)`,
  `workspace.list()`, `storage.get(key)`, `storage.set(key, value)`, `log(...)`.
  The sandbox has no io/os/package/debug access and every callback gets a 2s
  execution budget.
- **Permissions**: `workspace.read`, `workspace.write`, `editor.read`,
  `editor.write`, `process.exec`, `network.http`, `terminal.control`,
  `terminal.read`, `clipboard.read`, `clipboard.write`, `settings.write`,
  `events.editor`, `events.workspace` (`true`, `false` or a scope list; storage
  is always available per plugin). First load of a plugin that requests
  permissions shows a modal approval dialog (`Enter`/`y` allow, `Esc`/`n` deny).
  Approvals and enabled state persist in `plugins.json`; new permissions trigger
  a new prompt.
- **Commands**: `Ctrl+K c` (or `F1`) opens the command palette and lists plugin
  commands plus `Plugins: Reload Plugins` and `Plugins: Show Output`. Reload
  picks up newly copied plugin directories without restarting.
- **Safe mode**: `oen --safe-mode` (alias `--disable-plugins`) skips all plugin
  discovery and execution.
- **Fixtures**: working example plugins live in
  `internal/plugin/testdata/plugins/` (declarative theme and locale, sidebar
  view/status item command, lazy activation, scoped workspace access, denial
  and crash cases).

The Extensions sidebar view, plugin view rendering, settings UI, Output panel
and embedded first-party plugins (`plugins/` + `go:embed`) arrive with P2–P9 in
[plan.md](plan.md).

## Run on Windows

```powershell
# PowerShell (note the .\ prefix)
cd F:\one-editor-new
.\bin\oen.exe .                    # open the folder in the explorer + editor
.\bin\oen.exe internal\app\app.go  # open a file directly
.\oen.cmd                          # same as bin\oen.exe . (double-click friendly)
```

- Use **Windows Terminal** (recommended): it supports 24-bit color and Nerd
  Font glyphs. Set the profile font to a Nerd Font (e.g. JetBrainsMono Nerd
  Font) if icons show up as boxes.
- Inside the editor: `Ctrl+Q` quits, `Ctrl+P` finds files, `Ctrl+K` shows the
  leader menu.
- To run `oen` from any folder, add `F:\one-editor-new\bin` to `PATH` and use
  `oen.exe .` there.
- `bin\oen.exe --version` prints the version without starting the TUI.
- Build with `make build` (or the `-ldflags="-s -w"` command below) for the
  fast release binary; an unstripped debug binary is larger and can be slower
  to launch on Windows due to on-access scanning.

## Build and test

```sh
make build      # bin/oen
make run        # build and start in the current folder
make test       # go test ./...
make lint       # gofmt check + go vet

# without make:
go build -ldflags="-s -w -X github.com/one-editor-new/one-editor-new/internal/app.Version=0.1.0" -o bin/oen.exe ./cmd/oen
go test ./...
```

Requires Go 1.26+. A Nerd Font is assumed for icons.

## Architecture

```
cmd/oen          CLI entry: flags, workspace root, open files, run loop
internal/app     App shell: activity bar/sidebar views, editor groups/splits, sessions,
                 keymap dispatch + keybinding editor, command registry, find bar,
                 palettes/inputs, LSP wiring, git refresh, mouse, frame rendering
                 (render.go, overlays.go, workbench_shell.go, splits.go, ...)
internal/clipboard  system clipboard (Win32, pbcopy/pbpaste, wl-clipboard/xclip/xsel)
internal/keymap  chords, when-clause evaluator, key presets (vscode/ttt), resolver
internal/term    tcell screen wrapper
internal/ui      cell canvas, grapheme-aware Put/Text/Fit, rounded boxes
internal/theme   palette-override themes, semantic tcell styles
internal/core    document model (rune positions, CRLF/BOM-safe save), undo history
internal/editor  buffer: multi-cursor, selection, smart auto-indent/pairs, line ops,
                 transforms, comments, brackets, folds, find/replace, .editorconfig
internal/syntax  TextMate grammar registry (126 bundled grammars + embedded Just),
                 external grammars, highlighter with per-line span cache
internal/lsp     JSON-RPC framing over stdio, LSP lifecycle and capabilities, full
                 method set (completion/resolve, signature help, navigation, references,
                 rename, formatting, code actions, inlay hints, document symbols, pull
                 diagnostics)
internal/markdown Markdown block/inline parser for preview: headings, emphasis,
                 strikethrough, code spans/blocks, quotes, nested/task lists, tables,
                 rules, links/images and nested <details [open]>/<summary> folding
internal/langtools bundled language-tool catalog (30 LSP servers with languages,
                 root markers, init options, settings, inlay hints and install links,
                 8 formatters, 9 debug adapters, validation)
internal/git     branch, porcelain status, HEAD baseline line diffs, staging/commit/
                 history/remote/blame, metadata stamps, line diff model
internal/scm     SCM provider abstraction: git and Jujutsu (jj) adapters, detection,
                 repository root discovery, provider filtering (scm.providers)
internal/github  GitHub REST client (PR metadata, PR files, raw contents), token
                 resolution (env or gh CLI), PR URL parsing, remote/permalink builders
internal/finder  workspace walk and fuzzy matcher with match positions
internal/search  workspace text search (regex/case/globs, replace in files; rg + Go fallback)
internal/trash   move files/dirs to the OS trash (Win32 SHFileOperation, Finder, XDG Trash)
internal/plugin  plugin kernel: manifest, discovery, permissions, Lua runtime, lifecycle
internal/quickinput generic fuzzy list, single-line input and confirm models
internal/fileicons devicon glyph table
internal/config  JSONC settings
```

## Roadmap

The v0.1 prototype above is being refactored into a plugin-first architecture
with **one-to-one feature parity with ttt**; [plan.md](plan.md) is the source of
truth (the numbered parity matrix lives in §12). Phases:

- **P0** prototype assets — done (core editor, syntax, LSP/git/search prototypes)
- **P1** plugin kernel MVP — **done (2026-12-19)**: manifest/validator,
  contribution registry, Lua sandbox with permission-gated `oen` API, approval
  dialog, plugin state, lazy activation, failure isolation, output channels and
  safe mode
- **P2** VS Code-like workbench + core editing parity (T1, T2) — **done
  (2026-12-20)**: keymap engine with `when`/chords/VS Code+ttt presets and
  user overrides, command registry, multi-cursor, line ops, transforms,
  comments, brackets, folding, find/replace bar (regex/case/streaming scan),
  go-to-line, scroll commands, external reload, `.editorconfig`/indent
  detection, large-file guards, tabs (pin/reopen/close variants), up to 16
  split groups with shared views, dividers, tab drag, focus cycling, session
  restore/clear, panel placeholder, menu strip and settings toggles.
  Remaining for P2: soft-wrap rendering, bracket colorization, auto surround,
  link interaction, tab-bar style rendering, context menus, activity bar/aux
  sidebar, workspace settings scope + schema editor, keybinding editing UI,
  Second batch landed soft-wrap rendering with visual-row navigation, bracket
  colorization, auto surround, Ctrl-hover/click links, tab/editor context
  menus, workspace-scoped settings, schema-driven settings palette and
  corrupt-settings backup. Third batch: activity bar + sidebar views, AI
  secondary side bar slot, drag-resizable sidebar, editable keymap palette,
  indentation selector + reindent, gutter styles, syntax toggle, full-line
  selection, links.native (OSC 8) and system clipboard. Fourth batch (P2
  wrap-up): `internal/quickinput` package embedded by palettes and inputs,
  workspace overlay deletion semantics (`lsp` `""` and `languageOverrides`
  `null`), `showTrailingNewline` load/save semantics, real Problems/Output
  panels with keyboard/mouse navigation, working menu-bar drop-downs and
  Options quick toggles, three-row extended / one-row hidden / timed auto-hide
  tab strips with the ⋮ More menu. Later-phase carryovers: full nested Options
  submenus (P8), AI side-bar configuration (P9), Terminal panel (P4)
- **P3** workspaces, explorer, navigation and search (T3, T4) — in progress.
  First batch: Explorer CRUD (New File/Folder, Rename with tab retargeting,
  Duplicate with `copy`/`copy N` naming, Delete to OS trash across three
  platforms), Copy Path/Refresh, Explorer context menu, empty folders, `?`
  Help Topics, command MRU history persisted in `state.json`, sidebar Search
  view with debounce, option chips (`Aa`/`.*`/`inc`/`exc`), grouped result
  tree, cross-file replace, and an extended `internal/search` (glob filters,
  regex, `ReplaceWithOptions`) plus `internal/trash`. Second batch: multi-root
  workspaces (per-folder Explorer/Search/Source Control groups, independent
  nested roots, active-folder branch in the status bar, per-root git gutter),
  `.oen` workspace files (`folders` relative JSON, Save As / Open / load),
  full CLI parsing (`--workspace`, `--welcome`, `file:line:col`, mixed
  folders/files, stdin/`-`, single-file window), Explorer compact folders,
  hidden/git-ignored toggles, `/` inline filter, Reveal in File Manager,
  Follow Active File, favorites, persisted layout/expanded folders, sidebar
  Search whole-word (`Alt+W`), inline replace row (`Ctrl+H`), multi-root
  grouping, collapse/expand/clear/help commands and configurable debounce,
  recent files, Git Clone and Outline entry. Third batch: sidebar title styles
  (`label`/`label-icon`/`icon`) with clickable view-title action buttons and
  Collapse All Folders, nested-root independence across tree/quick open/
  search/replace/grep, inline include/exclude rows with Tab/Shift+Tab cycling
  and click-to-focus, replace-current (`Alt+Enter`) and asynchronous
  replace-all with progress and `Esc` cancellation, `useTrash` permanent
  delete toggle with typed confirmation, symlink-preserving directory
  duplication, and the T3/T4 matrix sign-off in plan.md. Remaining P3 items
  are later-phase carryovers or polish: Explorer icon toggle and staged dim,
  quick-open preview tabs, sidebar panel order customization, replace
  preview/undo across files, welcome favorites (P8), real Outline symbols
  (P6), reuseWindow (P10), breakpoints/Watch (P7)
- **P4** terminal, panels and apps (T5) — completed. Pure-Go VT/xterm
  emulator + PTY sessions with theme ANSI palette, OSC 133 shell integration
  (bash `--rcfile`), 256/24-bit colour, alternate screen, scrollback,
  selection/clipboard, padding, SGR mouse reporting, terminal links (file
  refs, wrapped URLs, OSC 8 and `links.native`), editor terminal tabs, and
  ttt-compatible shortcut forwarding (`Ctrl+K` Send Next Key, `forwardShortcuts`,
  `Ctrl+F6`, `keyboard.modifierKey`). Panel framework with dock bottom/right,
  persisted tab order/size/visibility (`panel.position`/`restoreVisibility`),
  Problems, References (LSP `textDocument/references`), multi-channel Output
  (shared plugin/host store with wrapping and auto-follow) and plugin panel
  views. Apps sidebar with `applications[]` model, Add/Remove App modal form,
  search, placeholders, panel/editor location, keepOpen, Open with submenu,
  File: Open Current File With…, bindable `App:` palette commands, Open in
  Terminal, running-instance focus and process-group cleanup. T5-01..T5-13
  signed off in plan.md (T5-08 border tokens follow the P8 theme tokens).
- **P5** source control, diff, merge and PR (T6) — **done (2026-12-27)**:
  1) SCM core, Changes panel, gutter and Blame (staging/commit/history/blame,
  multi-root groups, diff view family, merge conflict editor);
  2) GitHub PR review (asynchronous PR load, Changes panel PR rows, aggregated
  PR diff with raw base/head contents, close/reopen, CLI PR URL);
  3) GitHub permalinks built from the origin remote at the baseline commit,
  GitHub API client with `GITHUB_TOKEN`/`GH_TOKEN`/`gh auth token` resolution
  and rate-limit/auth error messages; 4) Jujutsu support (auto-detection,
  colocated preference, single Changes section, `jj commit`/`jj restore`/
  `jj undo`, change IDs/bookmarks, git-only operations disabled, non-colocated
  `.jj` ignored) built on the `internal/scm` provider abstraction (`Detect`,
  `MatchProvider`, `scm.providers`, git and jj adapters). T6-01..T6-17 signed
  off in plan.md.
- **P6** languages, LSP and toolchain (T7) — **in progress**. First batch
  landed: grammar registry (126 bundled TextMate grammars + embedded Just),
  external grammars via `editor.grammars` with Output warnings, the per-tab
  *Change Language Mode…* picker and session persistence, clickable status-bar
  language / LSP indicators, and the full LSP protocol layer (lifecycle and
  capabilities, completion/resolve, signature help, hover,
  definition/implementation/typeDefinition, references, rename workspace
  edits, formatting/range formatting, code actions, inlay hints + resolve,
  pull document/workspace diagnostics, server refresh/applyEdit/configuration
  requests) with fake-server tests. Second batch landed: the `autocomplete`
  settings block (workspace overlay + save diffing), live-filtered completion
  with 500ms resolve fallback and snippet expansion, path completion, signature
  help overlay with overload cycling, a multi-result definition/implementation/
  type-definition location picker, and a typing-latency fix (cached Git
  baselines, 120ms debounced gutter diff, filesystem `.git` discovery for
  `MetadataStamp`). Third batch landed multi-server aggregation (`lspServers`
  order/primary/env/init options, `lspProviderGracePeriod`, per-server
  document versions, merged completion/hover/navigation/references, ordered
  signature fallback, per-server diagnostics with restart cleanup, edit
  ownership checks) with dual fake-server tests. Fourth batch added diagnostic
  UX (inline range underlines, Problems file grouping with severity counts,
  hover diagnostics, workspace diagnostics for unopened files, clickable
  status counts, close cleanup), hover consolidation (`lspHover`/`lspHoverDelay`,
  diagnostics before provider-ordered server docs, markdown cleanup) and
  References hardening (merge dedupe, shared 10s timeout, partial-failure
  tolerance). Fifth batch completed the LSP editing toolchain: rename across
  open/unopened files with `lspSaveOnRename`, the `Ctrl+.` code actions palette
  (multi-server prefixes, own-diagnostics context, resolve/executeCommand,
  organize imports/fix all, `lspCodeActionsOnSave`), Format Document/Selection
  and external `formatters` with `formatOnSave`, inlay hints (opt-in via
  `inlayHints`/`inlayHintsByLanguage`/per-server, resolve, refresh, inline
  rendering and mapping avoidance), `lspEnabled`, and an expanded editor
  right-click menu with caret placement. Sixth batch completed server
  operations (restart palette, Show Server Log, one-time missing-server
  notices, crash/disconnect auto-restart up to three attempts,
  `workspace/didChangeConfiguration` settings delivery and
  `documentSymbol` support), the Language Tools sidebar with a validated
  30-server/8-formatter/9-debug-adapter catalog, PATH detection and
  `lspServers` settings write-back, and the multi-server Outline sidebar with
  merged/deduped symbol trees, folding, click/keyboard jumps, Go to Symbol
  palette and row/pane context menus, plus status-bar LSP/language/indent
  menus. T7-07/T7-08 completed; T7-09/T7-11/T7-10/T7-12/T7-17 complete;
  T7-13..T7-16 complete; T7-18 complete; T7-19/T7-20 complete;
  T7-01..T7-06 signed off; seventh batch completed Markdown preview (in-tab
  source/preview toggle with `Ctrl+Shift+V`, cached wrapped render layout,
  live unsaved edits, keyboard/mouse selection and copy, read-only cut/paste
  guard, collapsible details, link/anchor opening, `markdown.rememberViewState`
  persistence, `markdown.wrapWidth`, source-view state preservation, forced
  source on search/outline jumps, and kitty/iTerm2 image drawing with text
  fallback) and line-ending support (status-bar `LF`/`CRLF` pill,
  `Change Line Ending…` palette/command/context menu, BOM-preserving saves)
  — all P6 items T7-01..T7-22 are now complete (T7-02 plugin
  install/uninstall cleanup follows with the plugin-system batch)
- **P7** DAP debugger (T8): first batch landed — DAP client/launch.json
  parsing and variable expansion, `debug.adapters` settings and catalog
  metadata, Run & Debug sidebar with start/stop/step/pause and stack-frame
  fetch, fake-DAP session tests, debug output channel and Debug context menus;
  startup latency work (syntax-first first frame, deferred workspace tree/SCM/
  plugins/panels, staged `StartupProgress` splash + status-bar HUD, off-UI LSP
  binary lookup, ≤500ms single-file first-frame budget test) and true
  right-button context menus (secondary `Button2`, middle `Button3` ignored);
  remaining batches: breakpoints, call stack/variables/watch/evaluate UI,
  disassembly/registers, floating toolbar, integrated terminal console and
  persistence
- **P8** themes, appearance, welcome/help/update (T9): 22 bundled ttt themes +
  `lazyvim`, 78-theme pack, full token schema, icon overrides, Options toggles,
  welcome page, in-app update; **glass / backdrop-blur UI scheduled for the
  first P8 batch** — platform capability probe and safe fallback (Windows
  Acrylic/Mica, macOS vibrancy, Linux compositor blur), translucent frosted
  surface tokens for sidebar/panel/overlays/menus/palette/toast, and
  `appearance.glassBlur` / intensity / opacity settings
- **P9** plugin ecosystem parity (T10): full permission set, Lua API, 20+
  widgets, panels/drawers/editor tabs, language packs, TS→Lua SDK, plugin panel;
  AI extension points as an additive capability
- **P10** platform, release and parity acceptance (T11): full CLI, single
  instance, modifier keys, migration from ttt config, benchmarks, acceptance gate
