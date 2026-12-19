package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/keymap"
)

// openGotoLine asks for a 1-based line (accepting an optional leading colon)
// and clamps to the document (Ctrl+G).
func (a *App) openGotoLine() {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	a.openInput("Go to Line (:line)", "", func(input string) {
		s := strings.TrimSpace(input)
		s = strings.TrimPrefix(s, ":")
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			a.toast("Invalid line number: "+input, toastWarn)
			return
		}
		line, ok := t.Buf.GoToLine(n)
		t.freeScroll = false
		if !ok {
			a.toast("Line "+itoa(n)+" is out of range — jumped to line "+itoa(line+1), toastWarn)
		}
	})
}

// togglePanel shows or hides the bottom panel.
func (a *App) togglePanel() {
	a.panelVisible = !a.panelVisible
	if a.panelVisible {
		a.panelTab = 0
	}
}

// toggleMenuBar shows or hides the top menu strip.
func (a *App) toggleMenuBar() {
	a.menuVisible = !a.menuVisible
	a.cfg.ShowMenuBar = &a.menuVisible
	a.saveSettings()
}

// saveSettings persists the user settings and reports failures.
func (a *App) saveSettings() {
	if err := config.Save(a.cfg); err != nil {
		a.toast("Cannot save settings: "+err.Error(), toastError)
	}
}

// toggleBool flips an optional boolean setting whose default is def.
func toggleBool(p **bool, def bool) bool {
	cur := def
	if *p != nil {
		cur = **p
	}
	nv := !cur
	*p = &nv
	return nv
}

// applyAutoFlags copies auto-editing settings onto every open buffer.
func (a *App) applyAutoFlags() {
	for _, t := range a.tabs {
		t.Buf.AutoIndent = a.cfg.AutoIndentOn()
		t.Buf.AutoDedent = a.cfg.AutoDedentOn()
		t.Buf.AutoClose = a.cfg.AutoCloseOn()
	}
}

// openSettingsPalette shows the minimal settings editor: each entry toggles
// its value immediately and writes settings.json.
func (a *App) openSettingsPalette() {
	boolLabel := func(v bool) string {
		if v {
			return "On"
		}
		return "Off"
	}
	toggleItem := func(label string, cur bool, apply func() bool) PaletteItem {
		return PaletteItem{
			Label:     label,
			Detail:    boolLabel(cur),
			Icon:      "\uf013",
			IconColor: "blue",
			Run: func() {
				nv := apply()
				a.saveSettings()
				a.toast(label+": "+boolLabel(nv), toastInfo)
			},
		}
	}
	items := []PaletteItem{
		toggleItem("Editor: Word Wrap", a.cfg.WordWrap, func() bool {
			a.cfg.WordWrap = !a.cfg.WordWrap
			return a.cfg.WordWrap
		}),
		toggleItem("Editor: Auto Indent", a.cfg.AutoIndentOn(), func() bool {
			nv := toggleBool(&a.cfg.AutoIndent, true)
			a.applyAutoFlags()
			return nv
		}),
		toggleItem("Editor: Auto Dedent", a.cfg.AutoDedentOn(), func() bool {
			nv := toggleBool(&a.cfg.AutoDedent, true)
			a.applyAutoFlags()
			return nv
		}),
		toggleItem("Editor: Auto Closing Brackets", a.cfg.AutoCloseOn(), func() bool {
			nv := toggleBool(&a.cfg.AutoClose, true)
			a.applyAutoFlags()
			return nv
		}),
		toggleItem("Editor: Bracket Pair Colorization", a.cfg.BracketPairColorization, func() bool {
			a.cfg.BracketPairColorization = !a.cfg.BracketPairColorization
			return a.cfg.BracketPairColorization
		}),
		toggleItem("Editor: Full Line Selection", a.cfg.FullLineSelection, func() bool {
			a.cfg.FullLineSelection = !a.cfg.FullLineSelection
			return a.cfg.FullLineSelection
		}),
		toggleItem("Editor: Show Line Numbers", a.cfg.ShowLineNumbers, func() bool {
			a.cfg.ShowLineNumbers = !a.cfg.ShowLineNumbers
			return a.cfg.ShowLineNumbers
		}),
		toggleItem("Editor: Show Indent Guides", a.cfg.ShowIndentGuides, func() bool {
			a.cfg.ShowIndentGuides = !a.cfg.ShowIndentGuides
			return a.cfg.ShowIndentGuides
		}),
		toggleItem("Editor: Restore Workspace Tabs", a.cfg.RestoreTabs, func() bool {
			a.cfg.RestoreTabs = !a.cfg.RestoreTabs
			return a.cfg.RestoreTabs
		}),
		toggleItem("Files: Auto Reload Changed Files", a.cfg.AutoReloadOn(), func() bool {
			nv := toggleBool(&a.cfg.AutoReload, true)
			return nv
		}),
		toggleItem("Appearance: Menu Bar", a.menuVisible, func() bool {
			a.toggleMenuBar()
			return a.menuVisible
		}),
		{Label: "Keymap: Preset", Detail: a.cfg.KeymapPreset, Icon: "\uf11c", IconColor: "yellow", Run: func() {
			if a.cfg.KeymapPreset == keymap.PresetTTT {
				a.cfg.KeymapPreset = keymap.PresetVSCode
			} else {
				a.cfg.KeymapPreset = keymap.PresetTTT
			}
			a.keyres = a.loadKeymap()
			a.saveSettings()
			a.toast("Keymap preset: "+a.cfg.KeymapPreset, toastInfo)
		}},
		{Label: "Appearance: Tab Bar Style", Detail: a.cfg.TabBarStyle, Icon: "\uf013", IconColor: "blue", Run: func() {
			switch a.cfg.TabBarStyle {
			case "extended":
				a.cfg.TabBarStyle = "hidden"
			case "hidden":
				a.cfg.TabBarStyle = "auto-hide"
			default:
				a.cfg.TabBarStyle = "extended"
			}
			a.saveSettings()
			a.toast("Tab bar style: "+a.cfg.TabBarStyle, toastInfo)
		}},
	}
	a.openPalette("Settings", "settings", items)
}

// watchFiles checks open file tabs for external modifications (T1-16).
// Clean files reload automatically up to editor.largeFiles.autoReloadMaxMB;
// dirty files and oversized files are marked with the ↻ Reload indicator.
func (a *App) watchFiles() {
	a.lastWatch = a.now()
	for _, t := range a.tabs {
		path := t.Buf.Doc.Path
		if path == "" {
			continue
		}
		fi, err := os.Stat(path)
		if err != nil {
			continue
		}
		mt := fi.ModTime()
		if t.mtime.IsZero() {
			t.mtime = mt
			continue
		}
		if !mt.After(t.mtime) {
			continue
		}
		t.mtime = mt
		mb := fi.Size() / (1024 * 1024)
		limit := int64(a.cfg.AutoReloadMaxMB)
		if (limit > 0 && mb >= limit) || t.Buf.Doc.Dirty || !a.cfg.AutoReloadOn() {
			t.diskChanged = true
			continue
		}
		if a.reloadTabFromDisk(t) {
			t.diskChanged = false
			a.toast("Reloaded "+filepath.Base(path)+" (changed on disk)", toastInfo)
		}
	}
}

var _ = time.Second
