# one-editor-new

A lightweight, LazyVim-inspired terminal editor written from scratch in Go.

- Single static binary (`oen`), no runtime dependencies.
- Catppuccin Mocha palette, rounded floating surfaces, Nerd Font icons.
- Bufferline tabs, full-height explorer, hybrid line numbers, pill status line,
  leader-key which-key hints, fuzzy finder and a LazyVim-style dashboard.

> The `ttt/` folder is an unrelated reference checkout kept read-only; it is
> ignored by git and not part of this module.

## Build

```sh
make build      # produces bin/oen
make run
make test
```
