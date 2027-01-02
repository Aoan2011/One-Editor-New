package app

import (
	"fmt"
	"time"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/config"
	"github.com/one-editor-new/one-editor-new/internal/term"
	"github.com/one-editor-new/one-editor-new/internal/theme"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

const (
	startupStagePending = iota
	startupStageActive
	startupStageDone
)

var startupSpinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// StartupStage describes one visible phase of the startup dashboard.
type StartupStage struct {
	ID         string
	Label      string
	Detail     string
	Priority   bool
	Background bool
}

type startupStageState struct {
	StartupStage
	state   int
	started time.Time
	dur     time.Duration
}

// StartupProgress paints a fast, branded launch screen while the editor opens,
// then leaves a compact progress pill in the status bar for background work.
// It is nil-safe: methods may be called on a nil receiver.
type StartupProgress struct {
	scr *term.Screen
	th  *theme.Theme
	now func() time.Time

	root  string
	start time.Time

	stages []startupStageState
	active string
	frame  int

	splashReleased bool
	bgStarted      bool
	completedAt    time.Time
	lastDraw       time.Time
}

// DefaultStartupStages returns the ordered launch stages. Visual work
// (syntax highlighting and theme) comes first; workspace indexing, source
// control and plugins run after the first editor frame.
func DefaultStartupStages() []StartupStage {
	return []StartupStage{
		{ID: "syntax", Label: "Syntax highlighting", Detail: "TextMate grammars · priority", Priority: true},
		{ID: "theme", Label: "Theme & layout", Detail: "palette · icons · chrome"},
		{ID: "state", Label: "Keymap & state", Detail: "shortcuts · recent files"},
		{ID: "workspace", Label: "Workspace & session", Detail: "restore tabs · open files"},
		{ID: "explorer", Label: "Workspace explorer", Detail: "file tree", Background: true},
		{ID: "scm", Label: "Source control", Detail: "branch · changes", Background: true},
		{ID: "plugins", Label: "Plugins", Detail: "discover · activate", Background: true},
	}
}

// NewStartupProgress builds the launch screen and paints its first frame
// immediately. scr may be nil in headless tests.
func NewStartupProgress(scr *term.Screen, cfg config.Settings, root string) *StartupProgress {
	p := &StartupProgress{
		scr:   scr,
		th:    theme.Load(cfg.Theme),
		now:   time.Now,
		root:  root,
		start: time.Now(),
	}
	for _, st := range DefaultStartupStages() {
		p.stages = append(p.stages, startupStageState{StartupStage: st})
	}
	p.draw()
	return p
}

func (p *StartupProgress) index(id string) int {
	if p == nil {
		return -1
	}
	for i := range p.stages {
		if p.stages[i].ID == id {
			return i
		}
	}
	return -1
}

// Start marks stage id as the active phase and repaints the splash.
func (p *StartupProgress) Start(id string) {
	if p == nil {
		return
	}
	i := p.index(id)
	if i < 0 || p.stages[i].state == startupStageDone {
		return
	}
	p.stages[i].state = startupStageActive
	p.stages[i].started = p.now()
	p.active = id
	p.frame++
	p.draw()
}

// Done marks stage id finished and repaints.
func (p *StartupProgress) Done(id string) {
	if p == nil {
		return
	}
	i := p.index(id)
	if i < 0 {
		return
	}
	st := &p.stages[i]
	if st.state == startupStageDone {
		return
	}
	if !st.started.IsZero() {
		st.dur = p.now().Sub(st.started)
		if st.dur < 0 {
			st.dur = 0
		}
	}
	st.state = startupStageDone
	if p.active == id {
		p.active = ""
	}
	p.frame++
	p.draw()
}

// Step runs fn between Start(id) and Done(id).
func (p *StartupProgress) Step(id string, fn func()) {
	p.Start(id)
	fn()
	p.Done(id)
}

// ReleaseScreen hides the full-screen splash before the editor takes over.
// Background progress remains available for the status-bar pill.
func (p *StartupProgress) ReleaseScreen() {
	if p == nil {
		return
	}
	p.splashReleased = true
	p.scr = nil
}

// BeginBackground switches progress tracking to the deferred boot tasks.
func (p *StartupProgress) BeginBackground() {
	if p == nil || p.bgStarted {
		return
	}
	p.bgStarted = true
}

func (p *StartupProgress) countBackground(doneOnly bool) (done, total int) {
	for i := range p.stages {
		if !p.stages[i].Background {
			continue
		}
		total++
		if p.stages[i].state == startupStageDone && doneOnly {
			done++
		}
	}
	return
}

// BackgroundPending reports how many deferred boot tasks are still running.
func (p *StartupProgress) BackgroundPending() int {
	if p == nil || !p.bgStarted {
		return 0
	}
	done, total := p.countBackground(true)
	return max(0, total-done)
}

// BackgroundStart marks a deferred background stage active.
func (p *StartupProgress) BackgroundStart(id string) {
	if p == nil {
		return
	}
	i := p.index(id)
	if i < 0 || p.stages[i].state == startupStageDone {
		return
	}
	p.stages[i].state = startupStageActive
	p.stages[i].started = p.now()
	p.active = id
}

// BackgroundDone marks a deferred background stage complete.
func (p *StartupProgress) BackgroundDone(id string) {
	if p == nil {
		return
	}
	i := p.index(id)
	if i < 0 {
		return
	}
	st := &p.stages[i]
	if !st.started.IsZero() {
		st.dur = p.now().Sub(st.started)
		if st.dur < 0 {
			st.dur = 0
		}
	}
	st.state = startupStageDone
	if p.active == id {
		p.active = ""
	}
	done, total := p.countBackground(true)
	if done >= total && total > 0 && p.completedAt.IsZero() {
		p.completedAt = p.now()
	}
}

// BackgroundComplete reports whether every deferred boot task finished.
func (p *StartupProgress) BackgroundComplete() bool {
	if p == nil || !p.bgStarted {
		return false
	}
	done, total := p.countBackground(true)
	return total > 0 && done >= total
}

// Elapsed is the wall time since the startup screen was created.
func (p *StartupProgress) Elapsed() time.Duration {
	if p == nil {
		return 0
	}
	return p.now().Sub(p.start)
}

// ActiveLabel returns the label of the active stage ("" when idle).
func (p *StartupProgress) ActiveLabel() string {
	if p == nil {
		return ""
	}
	if i := p.index(p.active); i >= 0 {
		return p.stages[i].Label
	}
	for i := range p.stages {
		if p.stages[i].state == startupStageActive {
			return p.stages[i].Label
		}
	}
	return ""
}

// HUD returns the compact status-bar pill text (without the spinner), the
// active stage label and whether background work is still pending.
func (p *StartupProgress) HUD() (text, active string, pending bool) {
	if p == nil || p.BackgroundPending() == 0 {
		return "", "", false
	}
	done, total := p.countBackground(true)
	active = p.ActiveLabel()
	if active == "" {
		active = "Finishing"
	}
	return fmt.Sprintf("%s %d/%d", active, done, total), active, true
}

// Spin returns the next braille spinner frame and advances animation.
func (p *StartupProgress) Spin() string {
	if p == nil {
		return ""
	}
	f := startupSpinnerFrames[p.frame%len(startupSpinnerFrames)]
	return f
}

// Tick advances the spinner without changing stage state.
func (p *StartupProgress) Tick() {
	if p == nil {
		return
	}
	p.frame++
}

func (p *StartupProgress) activeState() (int, *startupStageState) {
	if i := p.index(p.active); i >= 0 {
		return i, &p.stages[i]
	}
	for i := range p.stages {
		if p.stages[i].state == startupStageActive {
			return i, &p.stages[i]
		}
	}
	return -1, nil
}

// progressFraction reports weighted completion across visible stages.
func (p *StartupProgress) progressFraction() float64 {
	total := 0
	done := 0.0
	for i := range p.stages {
		st := &p.stages[i]
		if st.Background && !p.bgStarted {
			if st.state == startupStageDone {
				// Background work finished early; still count it.
			} else {
				continue
			}
		}
		total++
		switch st.state {
		case startupStageDone:
			done++
		case startupStageActive:
			done += 0.5
		}
	}
	if total == 0 {
		return 1
	}
	return done / float64(total)
}

func (p *StartupProgress) draw() {
	if p == nil || p.scr == nil || p.splashReleased {
		return
	}
	// Rapid foreground stages (theme/syntax/state) complete within a few
	// milliseconds; repaint at most every 25ms so the splash never competes
	// with the first editor frame for terminal bandwidth.
	if !p.lastDraw.IsZero() && p.now().Sub(p.lastDraw) < 25*time.Millisecond {
		return
	}
	w, h := p.scr.Size()
	if w <= 0 || h <= 0 {
		return
	}
	c := ui.NewCanvas(w, h)
	p.Render(c)
	c.Flush(p.scr)
	p.scr.Show()
	p.lastDraw = p.now()
}

// Render paints the launch screen into c.
func (p *StartupProgress) Render(c *ui.Canvas) {
	if p == nil || c == nil {
		return
	}
	th := p.th
	if th == nil {
		th = theme.Load("")
	}
	baseBg := th.Default.GetBackground()
	bg := th.Default.Background(baseBg)
	c.Fill(0, 0, c.W, c.H, bg)

	// Top brand strip and thin gradient rule.
	top := " ◆ OEN "
	c.Put(1, 0, max(0, c.W-2), top, th.Logo[0].Background(baseBg).Bold(true))
	ver := "one-editor-new " + Version + "  "
	if c.W > ui.Width(top)+ui.Width(ver)+2 {
		c.PutRight(0, c.W-1, ver, th.DashFooter.Background(baseBg))
	}
	ruleY := 1
	for x := 0; x < c.W; x++ {
		st := th.Logo[(x/3)%len(th.Logo)].Background(baseBg)
		c.Set(x, ruleY, "─", st)
	}

	if c.W < 40 || c.H < 13 {
		p.renderCompact(c, th, baseBg)
		return
	}

	// Centered logo with per-line theme gradient.
	logoW := 0
	for _, l := range logoLines {
		logoW = max(logoW, ui.Width(l))
	}
	lx := max(0, (c.W-logoW)/2)
	ly := 2
	if c.H >= 30 {
		ly = 3
	}
	for i, l := range logoLines {
		if i >= len(th.Logo) {
			break
		}
		st := th.Logo[i].Background(baseBg).Bold(true)
		c.Put(lx, ly+i, logoW, l, st)
	}
	sub := "fast · fluid · terminal-native"
	subY := ly + len(logoLines)
	if subY < c.H {
		c.Put((c.W-ui.Width(sub))/2, subY, ui.Width(sub), sub, th.DashSubtitle.Background(baseBg))
	}

	// Stage card.
	cardW := min(76, c.W-6)
	if cardW < 32 {
		cardW = max(20, c.W-4)
	}
	stageRows := len(p.stages)
	cardH := stageRows + 6
	cardX := max(0, (c.W-cardW)/2)
	cardY := subY + 2
	if cardY+cardH > c.H-1 {
		cardY = max(ruleY+2, c.H-cardH-1)
	}
	if cardY+cardH > c.H {
		cardH = c.H - cardY
	}
	cardBg := th.PopupBg.GetBackground()
	c.Fill(cardX, cardY, cardW, cardH, th.PopupBg.Background(cardBg))
	c.Box(cardX, cardY, cardW, cardH, th.PopupBorder.Background(cardBg))
	title := " LAUNCH SEQUENCE "
	c.Put(cardX+2, cardY, max(0, cardW-4), title, th.PopupTitle.Background(cardBg).Bold(true))
	if cardW > 34 {
		tag := " SYNTAX FIRST "
		c.PutRight(cardY, cardX+cardW-2, tag, th.PopupKey.Background(cardBg).Bold(true))
	}

	innerX := cardX + 2
	innerW := cardW - 4
	y := cardY + 1
	for i := range p.stages {
		st := &p.stages[i]
		if y >= cardY+cardH-4 {
			break
		}
		icon := "○"
		iconSt := th.PopupMuted.Background(cardBg)
		labelSt := th.PopupMuted.Background(cardBg)
		switch st.state {
		case startupStageDone:
			icon = "✓"
			iconSt = th.Icons["green"].Background(cardBg).Bold(true)
			labelSt = th.PopupTitle.Background(cardBg)
		case startupStageActive:
			icon = p.Spin()
			iconSt = th.PopupKey.Background(cardBg).Bold(true)
			labelSt = th.PopupText.Background(cardBg).Bold(true)
		}
		if st.Background && !p.bgStarted && st.state == startupStagePending {
			icon = "·"
		}
		c.Set(innerX, y, icon, iconSt)
		label := st.Label
		if st.Priority {
			label += "  ◆"
		}
		c.Put(innerX+2, y, max(0, innerW-10), label, labelSt)
		if st.state == startupStageDone && st.dur > 0 {
			c.PutRight(y, cardX+cardW-2, fmt.Sprintf("%d ms ", st.dur.Milliseconds()), th.PopupMuted.Background(cardBg))
		} else if st.state == startupStageActive {
			c.PutRight(y, cardX+cardW-2, "loading… ", th.PopupKey.Background(cardBg))
		} else if st.Background {
			c.PutRight(y, cardX+cardW-2, "queued ", th.PopupMuted.Background(cardBg))
		}
		y++
	}

	// Progress bar + footer detail.
	barY := y + 1
	if barY < cardY+cardH-1 {
		p.drawBar(c, innerX, barY, innerW, cardBg, th)
	}
	footY := barY + 1
	if footY < cardY+cardH-1 {
		detail := "Warming visual layer"
		if _, st := p.activeState(); st != nil {
			detail = st.Detail
		}
		pct := int(p.progressFraction() * 100)
		if pct > 100 {
			pct = 100
		}
		left := fmt.Sprintf("%s  ·  %d%%  ·  %d ms", detail, pct, p.Elapsed().Milliseconds())
		c.Put(innerX, footY, max(0, innerW-ui.Width("ready when you are")-2), ui.Fit(left, max(0, innerW-ui.Width("ready when you are")-2)), th.PopupMuted.Background(cardBg))
		if innerW > ui.Width(left)+ui.Width("workspace indexes in background")+2 {
			c.PutRight(footY, cardX+cardW-2, "workspace indexes in background ", th.PopupMuted.Background(cardBg))
		}
	}

	// Bottom hint line.
	if c.H >= 4 {
		hint := "syntax first  ·  background index  ·  Ctrl+K c commands"
		if ui.Width(hint) <= c.W-2 {
			c.Put((c.W-ui.Width(hint))/2, c.H-1, ui.Width(hint), hint, th.DashFooter.Background(baseBg))
		}
	}
}

func (p *StartupProgress) renderCompact(c *ui.Canvas, th *theme.Theme, baseBg tcell.Color) {
	y := 3
	if y >= c.H {
		y = max(0, c.H-1)
	}
	icon := "◌"
	if _, st := p.activeState(); st != nil {
		icon = p.Spin()
	}
	label := p.ActiveLabel()
	if label == "" {
		label = "Preparing workspace"
	}
	line := " " + icon + " " + label + " "
	c.Put(1, y, max(0, c.W-2), ui.Fit(line, max(0, c.W-2)), th.PopupText.Background(baseBg).Bold(true))
	if y+1 < c.H {
		p.drawBar(c, 1, y+1, max(1, c.W-2), baseBg, th)
	}
	if y+2 < c.H {
		foot := fmt.Sprintf("%d%%  ·  %d ms", int(p.progressFraction()*100), p.Elapsed().Milliseconds())
		c.Put(1, y+2, max(0, c.W-2), foot, th.PopupMuted.Background(baseBg))
	}
}

func (p *StartupProgress) drawBar(c *ui.Canvas, x, y, w int, bg tcell.Color, th *theme.Theme) {
	if w <= 0 {
		return
	}
	frac := p.progressFraction()
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	fill := int(frac * float64(w))
	if fill == 0 && frac > 0 && w > 0 {
		fill = 1
	}
	for i := 0; i < w; i++ {
		if i < fill {
			st := th.Logo[(i/2)%len(th.Logo)].Background(bg)
			c.Set(x+i, y, "█", st)
		} else {
			c.Set(x+i, y, "░", th.PopupMuted.Background(bg))
		}
	}
}
