package app

import (
	"regexp"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/keymap"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

const (
	// findScanChunk is the number of lines scanned per background batch.
	findScanChunk = 2000
	// findSyncLines is the document size scanned synchronously on the UI
	// goroutine (small files feel instant and keep tests deterministic).
	findSyncLines = 800
	// findMatchCap bounds how many matches are tracked; the counter shows a
	// trailing "+" once the cap is reached.
	findMatchCap = 999999
)

// FindBar is the in-buffer find/replace bar (T1-13).
type FindBar struct {
	Replace       bool
	Query         []rune
	Replacement   []rune
	Focus         int // 0 query, 1 replacement
	CaseSensitive bool
	Regex         bool

	Matches []editor.Match
	Total   int
	Index   int // selected match, -1 when none
	// Origin is the buffer position where matching starts when the query
	// changes, so typing does not drift the selection from match to match.
	Origin    core.Pos
	Truncated bool
	Scanning  bool
	Err       string

	seq int
}

// findState remembers the last search so F3 works after the bar is closed.
type findState struct {
	query string
	opts  editor.FindOptions
}

func (bar *FindBar) options() editor.FindOptions {
	return editor.FindOptions{CaseSensitive: bar.CaseSensitive, Regex: bar.Regex}
}

// openFindBar opens the find bar (Ctrl+F) or the replace bar (Ctrl+R). When
// the bar is already open its fields and replace-row state are preserved.
func (a *App) openFindBar(replace bool) {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	a.comp = nil
	a.hover = nil
	a.clearPending()
	if a.palette != nil {
		a.closePalette()
	}
	if bar := a.findBar; bar != nil {
		if replace {
			bar.Replace = true
		}
		bar.Focus = 0
		return
	}
	bar := &FindBar{Replace: replace, Index: -1, Origin: t.Buf.Cursor}
	if replace {
		bar.Replacement = append([]rune(nil), a.lastFindReplacement...)
	}
	if s, e, ok := t.Buf.SelectionRange(); ok && s.Line == e.Line {
		if text := t.Buf.SelectedText(); text != "" && !strings.Contains(text, "\n") {
			bar.Query = []rune(text)
			bar.Origin = s
		}
	}
	if len(bar.Query) == 0 && a.lastFind.query != "" {
		bar.Query = []rune(a.lastFind.query)
		bar.CaseSensitive = a.lastFind.opts.CaseSensitive
		bar.Regex = a.lastFind.opts.Regex
	}
	a.findBar = bar
	if len(bar.Query) > 0 {
		a.startFindScan(bar, true)
	}
}

// closeFindBar hides the bar and remembers the query for F3 / Shift+F3.
func (a *App) closeFindBar() {
	bar := a.findBar
	if bar == nil {
		return
	}
	bar.seq++
	if len(bar.Query) > 0 {
		a.lastFind = findState{query: string(bar.Query), opts: bar.options()}
	}
	a.lastFindReplacement = append([]rune(nil), bar.Replacement...)
	a.findBar = nil
}

// startFindScan rescans the active buffer for the bar's query. Small buffers
// are scanned synchronously; large buffers stream matches in background
// chunks that can be cancelled by changing the query or closing the bar.
func (a *App) startFindScan(bar *FindBar, jump bool) {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	if t.Diff != nil {
		bar.seq++
		bar.Err = ""
		a.startDiffFindScan(bar, jump)
		return
	}
	bar.seq++
	seq := bar.seq
	bar.Scanning = false
	bar.Err = ""
	bar.Truncated = false
	q := string(bar.Query)
	if q == "" {
		bar.Matches = nil
		bar.Total = 0
		bar.Index = -1
		return
	}
	opts := bar.options()
	if opts.Regex {
		pat := q
		if !opts.CaseSensitive && !strings.HasPrefix(pat, "(?") {
			pat = "(?i)" + pat
		}
		if _, err := regexp.Compile(pat); err != nil {
			bar.Matches = nil
			bar.Total = 0
			bar.Index = -1
			bar.Err = "Invalid regular expression"
			return
		}
	}
	lines := t.Buf.Doc.Lines
	if len(lines) <= findSyncLines {
		matches := editor.FindInLines(lines, q, opts)
		if len(matches) > findMatchCap {
			matches = matches[:findMatchCap]
		}
		a.applyFindMatches(bar, matches, len(matches) >= findMatchCap, true, jump)
		return
	}
	// Snapshot the lines so the worker never races the document.
	snapshot := append([]string(nil), lines...)
	bar.Scanning = true
	bar.Matches = nil
	bar.Total = 0
	bar.Index = -1
	go func() {
		collected := make([]editor.Match, 0, 256)
		truncated := false
		for start := 0; start < len(snapshot); start += findScanChunk {
			end := min(start+findScanChunk, len(snapshot))
			part := editor.FindRangeInLines(snapshot, q, opts, start, end)
			if len(part) > 0 {
				collected = append(collected, part...)
				if len(collected) >= findMatchCap {
					collected = collected[:findMatchCap]
					truncated = true
				}
			}
			done := end >= len(snapshot) || truncated
			partial := append([]editor.Match(nil), collected...)
			doJump := jump
			jump = false
			a.Post(func() {
				if a.findBar != bar || bar.seq != seq {
					return
				}
				a.applyFindMatches(bar, partial, truncated, done, doJump)
			})
			if done {
				return
			}
		}
	}()
}

// applyFindMatches installs a (possibly partial) result set on the bar.
func (a *App) applyFindMatches(bar *FindBar, matches []editor.Match, truncated, done, jump bool) {
	bar.Matches = matches
	bar.Total = len(matches)
	bar.Truncated = truncated
	bar.Scanning = !done
	if len(matches) == 0 {
		bar.Index = -1
		return
	}
	if jump {
		cur := bar.Origin
		idx := -1
		for i, m := range matches {
			if m.Line > cur.Line || (m.Line == cur.Line && m.Start >= cur.Col) {
				idx = i
				break
			}
		}
		if idx < 0 {
			idx = 0
		}
		bar.Index = idx
		a.jumpToFindMatch(bar, idx)
		return
	}
	if bar.Index >= len(matches) {
		bar.Index = len(matches) - 1
	}
	if bar.Index < 0 {
		bar.Index = 0
	}
}

// jumpToFindMatch selects match idx in the active tab and reveals it.
func (a *App) jumpToFindMatch(bar *FindBar, idx int) {
	t := a.ActiveTab()
	if t == nil || bar == nil || idx < 0 || idx >= len(bar.Matches) {
		return
	}
	if t.Diff != nil {
		bar.Index = idx
		a.jumpDiffFindMatch(t, t.Diff, idx)
		return
	}
	m := bar.Matches[idx]
	bar.Index = idx
	t.Buf.UnfoldLine(m.Line)
	t.Buf.SelectRange(m.Line, m.Start, m.Line, m.End)
	t.freeScroll = false
	a.hover = nil
	a.comp = nil
}

// handleFindKey processes keys while the find bar is open.
func (a *App) handleFindKey(ev *tcell.EventKey) {
	bar := a.findBar
	if bar == nil {
		return
	}
	key := ev.Key()
	mods := ev.Modifiers()
	// Ctrl+F / Ctrl+R / Ctrl+H switch focus or expand the replace row while
	// preserving the query, options and replacement text.
	if ch, ok := a.chordForEvent(ev); ok && ch.Mods == keymap.ModCtrl {
		switch ch.Key {
		case "f":
			bar.Focus = 0
			return
		case "r", "h":
			bar.Replace = true
			bar.Focus = 0
			return
		}
	}
	switch key {
	case tcell.KeyEscape:
		a.closeFindBar()
		return
	case tcell.KeyF3:
		if mods&tcell.ModShift != 0 {
			a.stepFind(-1)
		} else {
			a.stepFind(1)
		}
		return
	case tcell.KeyEnter:
		if mods&tcell.ModCtrl != 0 && mods&tcell.ModAlt != 0 {
			a.replaceAllMatches(bar)
			return
		}
		if mods&tcell.ModCtrl != 0 {
			a.replaceCurrentMatch(bar)
			return
		}
		if mods&tcell.ModShift != 0 {
			a.stepFind(-1)
		} else {
			a.stepFind(1)
		}
		return
	case tcell.KeyTab:
		if bar.Replace {
			bar.Focus = (bar.Focus + 1) % 2
		}
		return
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		a.editFindField(bar, "")
		return
	case tcell.KeyCtrlV:
		if a.clipboard != "" {
			a.editFindField(bar, a.clipboard)
		}
		return
	case tcell.KeyRune:
		if mods&tcell.ModAlt != 0 {
			switch strings.ToLower(ev.Str()) {
			case "c":
				bar.CaseSensitive = !bar.CaseSensitive
				a.startFindScan(bar, true)
			case "r", "x":
				bar.Regex = !bar.Regex
				a.startFindScan(bar, true)
			}
			return
		}
		if mods&(tcell.ModCtrl|tcell.ModMeta) != 0 {
			return
		}
		a.editFindField(bar, ev.Str())
		return
	}
}

// editFindField appends or deletes text in the focused field and rescans when
// the query changed.
func (a *App) editFindField(bar *FindBar, insert string) {
	field := &bar.Query
	if bar.Replace && bar.Focus == 1 {
		field = &bar.Replacement
	}
	if insert == "" {
		if len(*field) == 0 {
			return
		}
		runes := *field
		*field = runes[:len(runes)-1]
	} else {
		*field = append(*field, []rune(insert)...)
	}
	if field == &bar.Query {
		a.startFindScan(bar, true)
	}
}

// stepFind moves to the next (dir=+1) or previous (dir=-1) match. It works
// both with the bar open and from F3 after the bar was closed.
func (a *App) stepFind(dir int) {
	bar := a.findBar
	t := a.ActiveTab()
	if bar != nil {
		if string(bar.Query) == "" {
			return
		}
		if len(bar.Matches) == 0 {
			if !bar.Scanning {
				a.startFindScan(bar, true)
			}
			return
		}
		n := len(bar.Matches)
		idx := bar.Index
		if idx < 0 {
			idx = 0
			if dir < 0 {
				idx = n - 1
			}
		} else {
			idx = ((idx+dir)%n + n) % n
		}
		a.jumpToFindMatch(bar, idx)
		return
	}
	if t != nil && t.Diff != nil {
		if a.lastFind.query == "" {
			a.openFindBar(false)
			return
		}
		s := a.ensureDiff(t)
		if len(s.findMatches) == 0 {
			s.findMatches = diffSearchFiles(s, a.lastFind.query, a.lastFind.opts)
			s.findIndex = -1
		}
		if len(s.findMatches) == 0 {
			a.toast("No matches for \""+a.lastFind.query+"\"", toastInfo)
			return
		}
		a.diffFindStep(dir)
		return
	}
	if t == nil || a.lastFind.query == "" {
		if t != nil {
			a.openFindBar(false)
		}
		return
	}
	opts := a.lastFind.opts
	q := a.lastFind.query
	cur := t.Buf.Cursor
	if a.lastSelEnd != nil {
		cur = *a.lastSelEnd
	}
	var m editor.Match
	var ok bool
	if dir > 0 {
		m, ok = t.Buf.FindNext(q, opts, cur, true)
	} else {
		m, ok = t.Buf.FindPrev(q, opts, cur, true)
	}
	if !ok {
		a.toast("No matches for \""+q+"\"", toastInfo)
		return
	}
	t.Buf.UnfoldLine(m.Line)
	t.Buf.SelectRange(m.Line, m.Start, m.Line, m.End)
	t.freeScroll = false
	a.hover = nil
	a.comp = nil
	end := t.Buf.Cursor
	a.lastSelEnd = &end
}

func (a *App) findNext() { a.stepFind(1) }
func (a *App) findPrev() { a.stepFind(-1) }

// replaceCurrentMatch replaces the selected match and advances to the next.
func (a *App) replaceCurrentMatch(bar *FindBar) {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	if t.Diff != nil {
		a.toast("Replace is not available in diff views", toastInfo)
		return
	}
	q := string(bar.Query)
	if q == "" || bar.Index < 0 || bar.Index >= len(bar.Matches) {
		if len(bar.Matches) == 0 {
			return
		}
		return
	}
	m := bar.Matches[bar.Index]
	if !t.Buf.ReplaceMatchWith(m, q, string(bar.Replacement), bar.options()) {
		return
	}
	a.afterEdit(t)
	a.lastFind = findState{query: q, opts: bar.options()}
	bar.Origin = t.Buf.Cursor
	a.startFindScan(bar, true)
	if len(bar.Matches) == 0 {
		t.Buf.ClearSelection()
	}
}

// replaceAllMatches replaces every match as one undo step.
func (a *App) replaceAllMatches(bar *FindBar) {
	t := a.ActiveTab()
	if t == nil {
		return
	}
	if t.Diff != nil {
		a.toast("Replace is not available in diff views", toastInfo)
		return
	}
	q := string(bar.Query)
	if q == "" {
		return
	}
	n := t.Buf.ReplaceAllWith(q, string(bar.Replacement), bar.options())
	a.lastFind = findState{query: q, opts: bar.options()}
	if n == 0 {
		a.toast("No matches for \""+q+"\"", toastInfo)
		return
	}
	a.afterEdit(t)
	a.toast("Replaced "+itoa(n)+" occurrence"+(map[bool]string{true: "", false: "s"})[n == 1], toastInfo)
	bar.Origin = core.Pos{}
	a.startFindScan(bar, false)
	t.Buf.ClearSelection()
}

// findCountLabel formats the "current/total" counter shown in the bar.
func (a *App) findCountLabel(bar *FindBar) string {
	switch {
	case bar.Err != "":
		return "invalid"
	case string(bar.Query) == "":
		return ""
	case bar.Scanning && len(bar.Matches) == 0:
		return "searching…"
	case len(bar.Matches) == 0:
		return "No results"
	}
	cur := bar.Index + 1
	if cur < 1 {
		cur = 1
	}
	total := itoa(len(bar.Matches))
	if bar.Truncated {
		total += "+"
	}
	return itoa(cur) + "/" + total
}

// drawFindBar paints the floating find/replace bar in the top-right corner.
func (a *App) drawFindBar(c *ui.Canvas) {
	bar := a.findBar
	if bar == nil {
		return
	}
	th := a.th
	boxW := min(72, c.W-4)
	if boxW < 30 {
		boxW = max(16, c.W-2)
	}
	boxH := 3
	if bar.Replace {
		boxH = 5
	}
	x := c.W - boxW - 2
	if x < 1 {
		x = 1
	}
	y := 1
	if len(a.tabs) == 0 {
		y = 1
	}
	a.geom.findRect = Rect{X: x, Y: y, W: boxW, H: boxH}
	title := "Find"
	if bar.Replace {
		title = "Replace"
	}
	drawPopupBox(c, x, y, boxW, boxH, title, th)

	// Options chips on the right of the query row.
	count := ui.Fit(a.findCountLabel(bar), max(8, boxW/4))
	countW := ui.Width(count)
	if count != "" {
		c.PutRight(y+1, x+boxW-2, count, th.PopupMuted)
	}
	optRegex := " .* "
	optCase := " Aa "
	right := x + boxW - 2 - countW - 1
	styleFor := func(on bool) tcell.Style {
		if on {
			return th.ModeVisual
		}
		return th.PopupMuted
	}
	right -= ui.Width(optRegex)
	if right > x+8 {
		c.Put(right, y+1, ui.Width(optRegex), optRegex, styleFor(bar.Regex))
	}
	right -= ui.Width(optCase)
	if right > x+8 {
		c.Put(right, y+1, ui.Width(optCase), optCase, styleFor(bar.CaseSensitive))
	}
	fieldW := max(4, right-(x+2)-1)

	queryText := string(bar.Query)
	placeholder := "Find…"
	if bar.Replace {
		placeholder = "Find"
	}
	qx := x + 2
	c.Put(qx, y+1, 2, glyphPrompt+" ", th.Prompt)
	qx++
	if queryText == "" {
		c.Put(qx, y+1, fieldW, ui.Fit(placeholder, fieldW), th.PopupMuted)
	} else {
		c.Put(qx, y+1, fieldW, ui.Fit(queryText, fieldW), th.PopupText)
	}
	if bar.Focus == 0 {
		c.Set(min(qx+ui.Width(queryText), x+boxW-2), y+1, "▏", th.Prompt)
	}

	if bar.Replace {
		ry := y + 2
		for dx := 1; dx < boxW-1; dx++ {
			c.Set(x+dx, ry, "─", th.PopupMuted)
		}
		rx := x + 2
		c.Put(rx, y+3, 2, "⇄ ", th.Prompt)
		rx++
		repl := string(bar.Replacement)
		if repl == "" {
			c.Put(rx, y+3, fieldW, ui.Fit("Replace", fieldW), th.PopupMuted)
		} else {
			c.Put(rx, y+3, fieldW, ui.Fit(repl, fieldW), th.PopupText)
		}
		if bar.Focus == 1 {
			c.Set(min(rx+ui.Width(repl), x+boxW-2), y+3, "▏", th.Prompt)
		}
		hint := "Alt+C Aa  Alt+R .*  Enter next  Ctrl+Enter replace  Ctrl+Alt+Enter all  Tab field"
		c.Put(x+2, y+4, boxW-4, ui.Fit(hint, boxW-4), th.PopupMuted)
	}
}
