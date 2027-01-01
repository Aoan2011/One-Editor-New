// Package theme holds the color palette and the semantic styles every view
// draws with. The default is a Catppuccin Mocha palette tuned for a LazyVim
// look; themes are small JSON files that override palette entries.
package theme

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	textmate "github.com/eugenioenko/textmate-go"
	"github.com/gdamore/tcell/v3"
)

//go:embed themes/*.json
var bundled embed.FS

// Palette is the named color set a theme is built from.
type Palette struct {
	Base, Mantle, Crust                 string
	Surface0, Surface1, Surface2        string
	Overlay0, Overlay1, Overlay2        string
	Subtext0, Subtext1, Text            string
	Lavender, Blue, Sapphire, Sky, Teal string
	Green, Yellow, Peach, Maroon, Red   string
	Mauve, Pink, Flamingo, Rosewater    string
}

// Mocha returns the Catppuccin Mocha palette.
func Mocha() Palette {
	return Palette{
		Base: "#1e1e2e", Mantle: "#181825", Crust: "#11111b",
		Surface0: "#313244", Surface1: "#45475a", Surface2: "#585b70",
		Overlay0: "#6c7086", Overlay1: "#7f849c", Overlay2: "#9399b2",
		Subtext0: "#a6adc8", Subtext1: "#bac2de", Text: "#cdd6f4",
		Lavender: "#b4befe", Blue: "#89b4fa", Sapphire: "#74c7ec", Sky: "#89dceb", Teal: "#94e2d5",
		Green: "#a6e3a1", Yellow: "#f9e2af", Peach: "#fab387", Maroon: "#eba0ac", Red: "#f38ba8",
		Mauve: "#cba6f7", Pink: "#f5c2e7", Flamingo: "#f2cdcd", Rosewater: "#f5e0dc",
	}
}

// Theme is a resolved palette plus semantic styles.
type Theme struct {
	Name string
	P    Palette

	// Base surfaces.
	Default tcell.Style
	Muted   tcell.Style
	BaseBg  tcell.Color
	Mantle  tcell.Color
	Surface tcell.Color

	// Sidebar / explorer.
	SidebarBg           tcell.Style
	SidebarHeader       tcell.Style
	SidebarText         tcell.Style
	SidebarSelected     tcell.Style
	SidebarSelectedMute tcell.Style
	SidebarGuide        tcell.Style
	SidebarMuted        tcell.Style
	GitAdded            tcell.Style
	GitModified         tcell.Style
	GitDeleted          tcell.Style
	GitUntracked        tcell.Style
	GitRenamed          tcell.Style
	GitConflict         tcell.Style

	// Diff and merge conflict styles.
	DiffAddedBg         tcell.Color
	DiffRemovedBg       tcell.Color
	DiffAddedGutterBg   tcell.Color
	DiffRemovedGutterBg tcell.Color
	DiffAddedFg         tcell.Style
	DiffRemovedFg       tcell.Style
	DiffAddedGutterNo   tcell.Style
	DiffRemovedGutterNo tcell.Style
	DiffAddedSign       tcell.Style
	DiffRemovedSign     tcell.Style
	DiffGap             tcell.Style
	DiffGapEmph         tcell.Style
	DiffHunkHeader      tcell.Style
	DiffCurrentFg       tcell.Style
	DiffCurrentBg       tcell.Style
	DiffCurrentMarker   tcell.Style
	DiffIncomingFg      tcell.Style
	DiffIncomingBg      tcell.Style
	DiffIncomingMarker  tcell.Style
	Blame               tcell.Style
	BlameAuthor         tcell.Style

	// Bufferline tabs.
	TabBar       tcell.Style
	TabActive    tcell.Style
	TabAccent    tcell.Style
	TabInactive  tcell.Style
	TabDirty     tcell.Style
	TabClose     tcell.Style
	TabDirtyIdle tcell.Style
	TabCloseIdle tcell.Style
	TabPill      tcell.Style
	TabPillMuted tcell.Style
	TabSeparator tcell.Style

	// Editor.
	EditorBg          tcell.Style
	LineNumber        tcell.Style
	LineNumberActive  tcell.Style
	ActiveLineBg      tcell.Color
	ActiveLineStyle   tcell.Style
	Selection         tcell.Style
	IndentGuide       tcell.Style
	IndentGuideActive tcell.Style
	SearchMatch       tcell.Style

	// Markdown preview styles (T7-21).
	MDHeading1   tcell.Style
	MDHeading2   tcell.Style
	MDHeading3   tcell.Style
	MDCode       tcell.Style
	MDCodeBlock  tcell.Style
	MDLink       tcell.Style
	MDQuote      tcell.Style
	MDMarker     tcell.Style
	MDHr         tcell.Style
	MDImage      tcell.Style
	MDDetails    tcell.Style
	MDTableHead  tcell.Style
	MDStrike     tcell.Style
	MDCodeBorder tcell.Style

	// Diagnostics.
	DiagError tcell.Style
	DiagWarn  tcell.Style
	DiagInfo  tcell.Style
	DiagHint  tcell.Style

	// Statusline.
	StatusBar       tcell.Style
	ModeInsert      tcell.Style
	ModeVisual      tcell.Style
	ModeExplorer    tcell.Style
	ModeCommand     tcell.Style
	StatusBranch    tcell.Style
	StatusFile      tcell.Style
	StatusDiagError tcell.Style
	StatusDiagWarn  tcell.Style
	StatusInfo      tcell.Style
	StatusFiletype  tcell.Style

	// Popups: which-key, palette, completion, hover, toasts.
	PopupBg           tcell.Style
	PopupBorder       tcell.Style
	PopupTitle        tcell.Style
	PopupText         tcell.Style
	PopupMuted        tcell.Style
	PopupSelected     tcell.Style
	PopupSelectedMute tcell.Style
	PopupMatch        tcell.Style
	PopupMatchSel     tcell.Style
	PopupKey          tcell.Style
	PopupGroup        tcell.Style
	PopupDivider      tcell.Style
	Prompt            tcell.Style

	// Dashboard.
	Logo         []tcell.Style
	DashTitle    tcell.Style
	DashSubtitle tcell.Style
	DashItem     tcell.Style
	DashSelected tcell.Style
	DashKey      tcell.Style
	DashKeySel   tcell.Style
	DashFooter   tcell.Style

	// Toast.
	Toast        tcell.Style
	ToastError   tcell.Style
	ToastWarning tcell.Style

	// Terminal ANSI palette (16 colours) plus defaults, cursor and selection.
	TerminalAnsi        [16]tcell.Color
	TerminalFg          tcell.Color
	TerminalBg          tcell.Color
	TerminalCursor      tcell.Color
	TerminalSelectionBg tcell.Color
	TerminalSelectionFg tcell.Color

	// Syntax maps TextMate categories to styles.
	Syntax map[textmate.TokenCategory]tcell.Style
	// Icons maps icon color names (red, yellow, green, cyan, blue, magenta,
	// default) to foreground styles.
	Icons map[string]tcell.Style
}

func c(hex string) tcell.Color { return tcell.GetColor(hex) }

func fg(hex string) tcell.Style { return tcell.StyleDefault.Foreground(c(hex)) }

func fgbg(fgHex, bgHex string) tcell.Style {
	return tcell.StyleDefault.Foreground(c(fgHex)).Background(c(bgHex))
}

// blendHex linearly mixes two #rrggbb colours (t=0 returns a, t=1 returns b).
func blendHex(a, b string, t float64) string {
	parse := func(h string) (int, int, int) {
		h = strings.TrimPrefix(h, "#")
		if len(h) != 6 {
			return 0, 0, 0
		}
		v := func(i int) int {
			n := 0
			for _, r := range h[i : i+2] {
				n *= 16
				switch {
				case r >= '0' && r <= '9':
					n += int(r - '0')
				case r >= 'a' && r <= 'f':
					n += int(r-'a') + 10
				case r >= 'A' && r <= 'F':
					n += int(r-'A') + 10
				}
			}
			return n
		}
		return v(0), v(2), v(4)
	}
	r1, g1, b1 := parse(a)
	r2, g2, b2 := parse(b)
	mix := func(x, y int) int {
		return int(float64(x)*(1-t) + float64(y)*t + 0.5)
	}
	return fmt.Sprintf("#%02x%02x%02x", mix(r1, r2), mix(g1, g2), mix(b1, b2))
}

// Build derives every style from a palette.
func Build(name string, p Palette) *Theme {
	t := &Theme{Name: name, P: p}
	t.BaseBg, t.Mantle, t.Surface = c(p.Base), c(p.Mantle), c(p.Surface0)

	t.Default = fgbg(p.Text, p.Base)
	t.Muted = fgbg(p.Overlay1, p.Base)

	t.SidebarBg = fgbg(p.Subtext1, p.Mantle)
	t.SidebarHeader = fgbg(p.Blue, p.Mantle).Bold(true)
	t.SidebarText = fgbg(p.Subtext1, p.Mantle)
	t.SidebarSelected = fgbg(p.Text, p.Surface0).Bold(true)
	t.SidebarSelectedMute = fgbg(p.Subtext0, p.Surface0)
	t.SidebarGuide = fgbg(p.Surface1, p.Mantle)
	t.SidebarMuted = fgbg(p.Overlay0, p.Mantle)
	t.GitAdded = fg(p.Green)
	t.GitModified = fg(p.Yellow)
	t.GitDeleted = fg(p.Red)
	t.GitUntracked = fg(p.Blue)
	t.GitRenamed = fg(p.Sapphire)
	t.GitConflict = fg(p.Peach)

	addBg := blendHex(p.Base, p.Green, 0.18)
	remBg := blendHex(p.Base, p.Red, 0.18)
	addGut := blendHex(p.Base, p.Green, 0.30)
	remGut := blendHex(p.Base, p.Red, 0.30)
	curBg := blendHex(p.Base, p.Green, 0.15)
	incBg := blendHex(p.Base, p.Blue, 0.15)
	t.DiffAddedBg, t.DiffRemovedBg = c(addBg), c(remBg)
	t.DiffAddedGutterBg, t.DiffRemovedGutterBg = c(addGut), c(remGut)
	t.DiffAddedFg = fgbg(p.Green, addBg)
	t.DiffRemovedFg = fgbg(p.Red, remBg)
	t.DiffAddedGutterNo = fgbg(p.Green, addGut)
	t.DiffRemovedGutterNo = fgbg(p.Red, remGut)
	t.DiffAddedSign = fgbg(p.Green, addGut)
	t.DiffRemovedSign = fgbg(p.Red, remGut)
	t.DiffGap = fgbg(p.Overlay0, p.Mantle)
	t.DiffGapEmph = fgbg(p.Yellow, p.Mantle)
	t.DiffHunkHeader = fgbg(p.Blue, blendHex(p.Mantle, p.Blue, 0.12))
	t.DiffCurrentBg = fgbg(p.Green, curBg)
	t.DiffCurrentFg = fg(p.Green)
	t.DiffCurrentMarker = fgbg(p.Green, blendHex(p.Base, p.Green, 0.30))
	t.DiffIncomingBg = fgbg(p.Blue, incBg)
	t.DiffIncomingFg = fg(p.Blue)
	t.DiffIncomingMarker = fgbg(p.Blue, blendHex(p.Base, p.Blue, 0.30))
	t.Blame = fgbg(p.Overlay1, p.Mantle)
	t.BlameAuthor = fgbg(p.Subtext0, p.Mantle)

	t.TabBar = fgbg(p.Overlay1, p.Mantle)
	t.TabActive = fgbg(p.Lavender, p.Base).Bold(true)
	t.TabAccent = fgbg(p.Lavender, p.Base)
	t.TabInactive = fgbg(p.Overlay1, p.Mantle)
	t.TabDirty = fgbg(p.Yellow, p.Base)
	t.TabClose = fgbg(p.Overlay1, p.Base)
	t.TabDirtyIdle = fgbg(p.Yellow, p.Mantle)
	t.TabCloseIdle = fgbg(p.Overlay0, p.Mantle)
	t.TabPill = fgbg(p.Subtext0, p.Surface0)
	t.TabPillMuted = fgbg(p.Overlay2, p.Surface0)
	t.TabSeparator = fgbg(p.Surface1, p.Mantle)

	t.EditorBg = fgbg(p.Text, p.Base)
	t.LineNumber = fgbg(p.Surface2, p.Base)
	t.ActiveLineBg = c("#262838")
	t.ActiveLineStyle = fg(p.Text).Background(t.ActiveLineBg)
	t.LineNumberActive = fg(p.Lavender).Background(t.ActiveLineBg).Bold(true)
	t.Selection = fgbg(p.Text, p.Surface1)
	t.IndentGuide = fgbg(p.Surface0, p.Base)
	t.IndentGuideActive = fgbg(p.Surface2, p.Base)
	t.SearchMatch = fgbg(p.Base, p.Yellow).Bold(true)

	codeBg := blendHex(p.Base, p.Surface0, 0.65)
	t.MDHeading1 = fgbg(p.Blue, p.Base).Bold(true).Underline(true)
	t.MDHeading2 = fgbg(p.Sapphire, p.Base).Bold(true)
	t.MDHeading3 = fgbg(p.Lavender, p.Base).Bold(true)
	t.MDCode = fgbg(p.Peach, p.Surface0)
	t.MDCodeBlock = fgbg(p.Text, codeBg)
	t.MDLink = fgbg(p.Blue, p.Base).Underline(true)
	t.MDQuote = fgbg(p.Teal, p.Base).Italic(true)
	t.MDMarker = fgbg(p.Overlay1, p.Base)
	t.MDHr = fg(p.Surface2)
	t.MDImage = fgbg(p.Mauve, p.Base).Bold(true)
	t.MDDetails = fgbg(p.Yellow, p.Base).Bold(true)
	t.MDTableHead = fgbg(p.Lavender, p.Base).Bold(true)
	t.MDStrike = fg(p.Overlay0)
	t.MDCodeBorder = fgbg(p.Surface2, codeBg)

	t.DiagError = fg(p.Red)
	t.DiagWarn = fg(p.Yellow)
	t.DiagInfo = fg(p.Blue)
	t.DiagHint = fg(p.Overlay0)

	t.StatusBar = fgbg(p.Subtext0, p.Mantle)
	t.ModeInsert = fgbg(p.Crust, p.Green).Bold(true)
	t.ModeVisual = fgbg(p.Crust, p.Mauve).Bold(true)
	t.ModeExplorer = fgbg(p.Crust, p.Blue).Bold(true)
	t.ModeCommand = fgbg(p.Crust, p.Peach).Bold(true)
	t.StatusBranch = fgbg(p.Blue, p.Surface0)
	t.StatusFile = fgbg(p.Text, p.Mantle).Bold(true)
	t.StatusDiagError = fgbg(p.Red, p.Mantle)
	t.StatusDiagWarn = fgbg(p.Yellow, p.Mantle)
	t.StatusInfo = fgbg(p.Subtext0, p.Mantle)
	t.StatusFiletype = fgbg(p.Lavender, p.Surface0).Bold(true)

	t.PopupBg = fgbg(p.Text, p.Base)
	t.PopupBorder = fgbg(p.Surface2, p.Base)
	t.PopupTitle = fgbg(p.Overlay1, p.Base)
	t.PopupText = fgbg(p.Text, p.Base)
	t.PopupMuted = fgbg(p.Overlay0, p.Base)
	t.PopupSelected = fgbg(p.Text, p.Surface0).Bold(true)
	t.PopupSelectedMute = fgbg(p.Subtext0, p.Surface0)
	t.PopupMatch = fgbg(p.Blue, p.Base).Bold(true)
	t.PopupMatchSel = fgbg(p.Blue, p.Surface0).Bold(true)
	t.PopupKey = fgbg(p.Blue, p.Base).Bold(true)
	t.PopupGroup = fgbg(p.Yellow, p.Base).Bold(true)
	t.PopupDivider = fgbg(p.Surface1, p.Base)
	t.Prompt = fgbg(p.Blue, p.Base).Bold(true)

	// Terminal ANSI colours derive from the theme palette so theme switches
	// apply live to running terminals.
	t.TerminalAnsi = [16]tcell.Color{
		c(p.Surface1), c(p.Red), c(p.Green), c(p.Yellow),
		c(p.Blue), c(p.Mauve), c(p.Sapphire), c(p.Subtext1),
		c(p.Overlay0), c(p.Red), c(p.Green), c(p.Yellow),
		c(p.Blue), c(p.Pink), c(p.Sky), c(p.Text),
	}
	t.TerminalFg = c(p.Text)
	t.TerminalBg = c(p.Base)
	t.TerminalCursor = c(p.Lavender)
	t.TerminalSelectionBg = c(p.Surface1)
	t.TerminalSelectionFg = c(p.Text)

	t.Logo = []tcell.Style{
		fg(p.Blue).Bold(true),
		fg(p.Sapphire).Bold(true),
		fg(p.Lavender).Bold(true),
		fg(p.Mauve).Bold(true),
		fg(p.Pink).Bold(true),
		fg(p.Peach).Bold(true),
	}
	t.DashTitle = fgbg(p.Text, p.Base).Bold(true)
	t.DashSubtitle = fgbg(p.Overlay1, p.Base)
	t.DashItem = fgbg(p.Subtext0, p.Base)
	t.DashSelected = fgbg(p.Text, p.Surface0).Bold(true)
	t.DashKey = fgbg(p.Overlay1, p.Base)
	t.DashKeySel = fgbg(p.Subtext0, p.Surface0)
	t.DashFooter = fgbg(p.Overlay0, p.Base)

	t.Toast = fgbg(p.Text, p.Surface0)
	t.ToastError = fgbg(p.Crust, p.Red).Bold(true)
	t.ToastWarning = fgbg(p.Crust, p.Yellow).Bold(true)

	t.Syntax = map[textmate.TokenCategory]tcell.Style{
		textmate.TokenCategoryPlain:       fg(p.Text),
		textmate.TokenCategoryComment:     fg(p.Overlay0).Italic(true),
		textmate.TokenCategoryString:      fg(p.Green),
		textmate.TokenCategoryRegexp:      fg(p.Pink),
		textmate.TokenCategoryNumber:      fg(p.Peach),
		textmate.TokenCategoryKeyword:     fg(p.Mauve),
		textmate.TokenCategoryOperator:    fg(p.Sky),
		textmate.TokenCategoryFunction:    fg(p.Blue),
		textmate.TokenCategoryTag:         fg(p.Mauve),
		textmate.TokenCategoryAttribute:   fg(p.Yellow),
		textmate.TokenCategoryType:        fg(p.Yellow),
		textmate.TokenCategoryBuiltin:     fg(p.Teal),
		textmate.TokenCategoryVariable:    fg(p.Text),
		textmate.TokenCategoryHeading:     fg(p.Blue).Bold(true),
		textmate.TokenCategoryBold:        fg(p.Peach).Bold(true),
		textmate.TokenCategoryItalic:      fg(p.Pink).Italic(true),
		textmate.TokenCategoryQuote:       fg(p.Teal).Italic(true),
		textmate.TokenCategoryInserted:    fg(p.Green),
		textmate.TokenCategoryDeleted:     fg(p.Red),
		textmate.TokenCategoryPunctuation: fg(p.Overlay2),
		textmate.TokenCategoryInvalid:     fg(p.Red).Italic(true),
	}

	t.Icons = map[string]tcell.Style{
		"red":     fg(p.Red),
		"yellow":  fg(p.Yellow),
		"green":   fg(p.Green),
		"cyan":    fg(p.Teal),
		"blue":    fg(p.Blue),
		"magenta": fg(p.Mauve),
		"default": fg(p.Subtext1),
	}
	return t
}

// Default returns the built-in lazyvim theme.
func Default() *Theme { return Build("lazyvim", Mocha()) }

type themeFile struct {
	Name    string            `json:"name"`
	Palette map[string]string `json:"palette"`
}

func (p *Palette) apply(overrides map[string]string) {
	fields := map[string]*string{
		"base": &p.Base, "mantle": &p.Mantle, "crust": &p.Crust,
		"surface0": &p.Surface0, "surface1": &p.Surface1, "surface2": &p.Surface2,
		"overlay0": &p.Overlay0, "overlay1": &p.Overlay1, "overlay2": &p.Overlay2,
		"subtext0": &p.Subtext0, "subtext1": &p.Subtext1, "text": &p.Text,
		"lavender": &p.Lavender, "blue": &p.Blue, "sapphire": &p.Sapphire, "sky": &p.Sky, "teal": &p.Teal,
		"green": &p.Green, "yellow": &p.Yellow, "peach": &p.Peach, "maroon": &p.Maroon, "red": &p.Red,
		"mauve": &p.Mauve, "pink": &p.Pink, "flamingo": &p.Flamingo, "rosewater": &p.Rosewater,
	}
	for k, v := range overrides {
		if dst, ok := fields[strings.ToLower(k)]; ok && validHex(v) {
			*dst = v
		}
	}
}

func validHex(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}

// Dir returns the user configuration directory, honouring OEN_CONFIG_DIR.
func Dir() string {
	if dir := os.Getenv("OEN_CONFIG_DIR"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".oen"
	}
	return filepath.Join(home, ".config", "one-editor-new")
}

// Load resolves a theme by name. An empty or "lazyvim" name returns the
// built-in palette; other names are looked up in the user theme directory and
// then the bundled set. Unknown names fall back to the default.
func Load(name string) *Theme {
	name = strings.TrimSpace(name)
	if name == "" || name == "lazyvim" {
		return Default()
	}
	for _, path := range []string{filepath.Join(Dir(), "themes", name+".json"), ""} {
		var data []byte
		var err error
		if path != "" {
			data, err = os.ReadFile(path)
		} else {
			data, err = bundled.ReadFile("themes/" + name + ".json")
		}
		if err != nil {
			continue
		}
		f, derr := parseThemeFile(data)
		if derr != nil {
			continue
		}
		p := Mocha()
		p.apply(f.Palette)
		display := f.Name
		if display == "" {
			display = name
		}
		return Build(display, p)
	}
	return Default()
}

func parseThemeFile(data []byte) (themeFile, error) {
	var f themeFile
	if err := json.Unmarshal(data, &f); err != nil {
		return f, fmt.Errorf("theme file: %w", err)
	}
	if len(f.Palette) == 0 && f.Name == "" {
		return f, errors.New("theme file: empty")
	}
	return f, nil
}

// List returns the names of bundled and user-installed themes.
func List() []string {
	seen := map[string]bool{"lazyvim": true}
	names := []string{"lazyvim"}
	if entries, err := bundled.ReadDir("themes"); err == nil {
		for _, e := range entries {
			n := strings.TrimSuffix(e.Name(), ".json")
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	if entries, err := os.ReadDir(filepath.Join(Dir(), "themes")); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			n := strings.TrimSuffix(e.Name(), ".json")
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	return names
}
