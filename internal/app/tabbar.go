package app

import "time"

const (
	tabBarAutoShowDelay = 50 * time.Millisecond
	tabBarAutoHideDelay = 100 * time.Millisecond
)

// tabBarHeight returns the number of rows occupied by each tab strip in the
// current style: 3 for extended (and expanded auto-hide), 1 for hidden and
// collapsed auto-hide. Very short terminals fall back to a single row so the
// editor keeps usable space.
func (a *App) tabBarHeight() int {
	if a.h > 0 && a.h < 9 {
		return 1
	}
	switch a.cfg.TabBarStyle {
	case "hidden", "bufferline":
		return 1
	case "auto-hide":
		if a.tabAutoExpanded {
			return 3
		}
		return 1
	default:
		return 3
	}
}

// tabBarEffectiveStyle returns the style actually drawn this frame.
func (a *App) tabBarEffectiveStyle() string {
	if a.cfg.TabBarStyle == "auto-hide" {
		if a.tabAutoExpanded {
			return "extended"
		}
		return "hidden"
	}
	return a.cfg.TabBarStyle
}

// resetTabBarAuto returns auto-hide state to collapsed; called when the style
// setting changes.
func (a *App) resetTabBarAuto() {
	a.tabAutoExpanded = false
	a.tabAutoWant = false
	a.tabAutoPending = false
	a.tabAutoAt = time.Time{}
}

// autoHideBlocked reports whether menus or a tab drag currently keep the strip
// expanded (auto-hide never collapses while these are active).
func (a *App) autoHideBlocked() bool {
	return a.menu != nil || a.dragTab != nil
}

// tabBarStripAt reports whether (mx, my) lies on any tab strip, including the
// one-cell grace area around an expanded auto-hide strip.
func (a *App) tabBarStripAt(mx, my int) bool {
	if len(a.tabs) == 0 {
		return false
	}
	h := a.geom.tabH
	if h < 1 {
		h = 1
	}
	hits := func(r Rect) bool {
		if a.tabAutoExpanded {
			r = Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}
		}
		return r.Contains(mx, my)
	}
	if len(a.groups) > 1 {
		for _, g := range a.groups {
			if hits(Rect{X: g.X, Y: g.Y, W: g.W, H: h}) {
				return true
			}
		}
		return false
	}
	if a.geom.tabY == 0 && my < 0 {
		return false
	}
	return hits(Rect{X: 0, Y: a.geom.tabY, W: a.w, H: h})
}

// updateTabBarHover updates the auto-hide tab strip state from the pointer
// position. It records the desired state and schedules the transition in
// tickTabAutoHide (50ms to expand, 100ms to collapse).
func (a *App) updateTabBarHover(mx, my int) {
	a.tabBarHover = a.tabBarStripAt(mx, my)
	if a.cfg.TabBarStyle != "auto-hide" {
		return
	}
	want := a.tabBarHover
	if want == a.tabAutoExpanded {
		a.tabAutoPending = false
		return
	}
	if a.tabAutoPending && want == a.tabAutoWant {
		return
	}
	delay := tabBarAutoHideDelay
	if want {
		delay = tabBarAutoShowDelay
	}
	a.tabAutoWant = want
	a.tabAutoPending = true
	a.tabAutoAt = a.now().Add(delay)
}

// tickTabAutoHide applies a due auto-hide transition. While a menu or tab
// drag is active the strip stays expanded.
func (a *App) tickTabAutoHide(now time.Time) {
	if a.cfg.TabBarStyle != "auto-hide" || !a.tabAutoPending {
		return
	}
	if now.Before(a.tabAutoAt) {
		return
	}
	if !a.tabAutoWant && a.autoHideBlocked() {
		// Re-check once the blocking overlay closes.
		return
	}
	a.tabAutoExpanded = a.tabAutoWant
	a.tabAutoPending = false
}

// openTabMoreMenu opens the tab strip's ⋮ menu (Split Right, Split Down,
// Close Split).
func (a *App) openTabMoreMenu(mx, my int) {
	items := []menuItem{
		{Label: "Split Right", Hint: "Ctrl+\\", Run: func() { a.splitActive(splitRight) }},
		{Label: "Split Down", Run: func() { a.splitActive(splitDown) }},
		{Label: "Close Split", Run: func() { a.closeSplit() }},
	}
	a.openContextMenu("Tab Actions", items, mx, my)
}
