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
- **Bufferline** — one-row tab strip with Nerd Font file icons, dirty dots,
  active accent bar, close buttons and a directory pill on the right.
- **Explorer** — full-height sidebar with folder chevrons, devicons, git status
  badges (`M A D R ?`), a selected-row pill and keyboard/mouse navigation.
- **Editor** — hybrid line numbers (absolute on the caret line, relative
  elsewhere), cursorline, indent guides, selection, smart bracket/quote pairing
  and horizontal scroll.
- **Syntax** — TextMate grammars via `textmate-go` (Go, Lua, TS/TSX, JS, Python,
  Markdown, JSON, YAML and more) mapped onto the theme's semantic palette.
- **LSP** — lazily launched per language (`gopls` by default for Go):
  auto-completion popup with kind icons and a documentation pane, hover
  popups, go-to-definition, and pushed diagnostics in the gutter and status line.
- **Git** — branch pill, per-file badges and added/modified/deleted gutter bars
  computed against `HEAD`.
- **Quick open & palettes** — fuzzy file finder, buffer switcher, command
  palette and keymap browser in one rounded floating palette.
- **Live grep** — `Ctrl+K /` streams workspace matches as you type (ripgrep
  when it is on `PATH`, a built-in Go walker otherwise), with smart-case and
  highlighted hits; `Enter` jumps to the file, line and column.
- **Which-key** — press the leader (`Ctrl+K`) to see every continuation, then
  press the shown key.
- **Themes** — palette-override JSON files; drop a file in
  `~/.config/one-editor-new/themes/<name>.json` and set `"theme": "<name>"`.
- **Mouse** — click tabs to switch/close, double-click files in the explorer,
  drag to select text, wheel to scroll.

## Keybindings

Leader = `Ctrl+K`. Everything below is also listed in the which-key popup and
the Keymaps palette (`Ctrl+K ?`).

| Key | Action |
| --- | --- |
| `Ctrl+K` then `f` | Find File (quick open) |
| `Ctrl+K` then `/` | Grep workspace (live search) |
| `Ctrl+K` then `e` | Focus / hide explorer |
| `Ctrl+K` then `k` | Hover documentation (LSP) |
| `Ctrl+K` then `d` | Go to definition (LSP) |
| `Ctrl+K` then `b` | Buffers palette |
| `Ctrl+K` then `c` | Commands palette |
| `Ctrl+K` then `w` | Save |
| `Ctrl+K` then `x` | Close buffer |
| `Ctrl+K` then `?` | Keymaps palette |
| `Ctrl+K` then `q` | Quit |
| `Ctrl+P` | Find File |
| `Ctrl+N` | New untitled buffer |
| `Ctrl+S` | Save (prompts for a path on untitled buffers) |
| `Ctrl+W` | Close buffer (press twice to discard unsaved changes) |
| `Ctrl+B` | Show / focus / hide explorer |
| `Ctrl+Q` | Quit (press twice when there are unsaved changes) |
| `Ctrl+Z` / `Ctrl+Y` | Undo / redo |
| `Ctrl+C` / `Ctrl+V` | Copy selection / paste |
| `Ctrl+A` | Select all |
| `Ctrl+Space` | Trigger completion |
| `Shift+Arrows`, `Shift+Home/End` | Extend selection |
| `Enter` / `Tab` | Accept completion while the popup is open |
| `Esc` | Close popup, clear selection, leave explorer |

Explorer focus: `↑/↓` or `j/k` move, `→/l` expand, `←/h` collapse or jump to
parent, `Enter`/`Space` open, `Esc` back to the editor.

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
  "lsp": {
    "go": "gopls",
    "typescript": "typescript-language-server --stdio",
    "tsx": "typescript-language-server --stdio",
    "python": "pyright-langserver --stdio"
  }
}
```

Set `OEN_CONFIG_DIR` to relocate the configuration directory. Language servers
are only started when a file of that language is opened and the binary is found
on `PATH`; missing servers are skipped silently.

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
internal/app     App shell: state, keymaps, leader/which-key, palettes, LSP wiring,
                 git refresh, mouse, frame rendering (render.go, overlays.go, ...)
internal/term    tcell screen wrapper
internal/ui      cell canvas, grapheme-aware Put/Text/Fit, rounded boxes
internal/theme   palette-override themes, semantic tcell styles
internal/core    document model (rune positions, CRLF/BOM-safe save), undo history
internal/editor  buffer: cursor, selection, goal column, smart pairs, undo/redo
internal/syntax  TextMate highlighter with per-line span cache
internal/lsp     JSON-RPC over stdio, LSP client (completion, hover, definition, diagnostics)
internal/git     branch, porcelain status, HEAD baseline line diffs
internal/finder  workspace walk and fuzzy matcher with match positions
internal/search  workspace text search (ripgrep when available, Go fallback)
internal/plugin  plugin kernel: manifest, discovery, permissions, Lua runtime, lifecycle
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
- **P2** VS Code-like workbench + core editing parity (T1, T2): five-region
  workbench, command/keymap/settings/quick input, multi-cursor, folding, word
  wrap, find/replace bar, splits up to 16 groups, sessions
- **P3** workspaces, explorer, navigation and search (T3, T4): multi-root,
  explorer CRUD/trash/filter, quick open, command history, sidebar ripgrep
  search and replace
- **P4** terminal, panels and apps (T5): full VT/PTY emulator, panel/editor
  terminals, shortcut forwarding, shell integration, bottom/right panel,
  Output panel, Apps and Open With
- **P5** source control, diff, merge and PR (T6): staging/commit/history/blame,
  editable unified/split/current-changes diffs, merge conflict editor, GitHub PR
  review, Jujutsu, SCM providers
- **P6** languages, LSP and toolchain (T7): 120+ grammars, full LSP method set
  and multi-server merge, Language Tools catalog, formatting, code actions,
  inlay hints, outline, Markdown preview
- **P7** DAP debugger (T8): launch/attach, breakpoints, stepping, call stack,
  variables/watch/evaluate, disassembly/registers
- **P8** themes, appearance, welcome/help/update (T9): 22 bundled ttt themes +
  `lazyvim`, 78-theme pack, full token schema, icon overrides, Options toggles,
  welcome page, in-app update
- **P9** plugin ecosystem parity (T10): full permission set, Lua API, 20+
  widgets, panels/drawers/editor tabs, language packs, TS→Lua SDK, plugin panel;
  AI extension points as an additive capability
- **P10** platform, release and parity acceptance (T11): full CLI, single
  instance, modifier keys, migration from ttt config, benchmarks, acceptance gate
