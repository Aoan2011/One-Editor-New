package app

import (
	"regexp"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/git"
)

func (a *App) handleDiffKey(ev *tcell.EventKey, t *Tab) bool {
	s := a.ensureDiff(t)
	if s == nil {
		return false
	}
	if !s.editable {
		return a.handleDiffReadOnlyKey(ev, t, s)
	}
	if s.leftFocus {
		switch ev.Key() {
		case tcell.KeyEscape:
			s.leftFocus = false
			a.toast("Diff editing side focused", toastInfo)
		case tcell.KeyUp:
			a.diffMoveSplitLeft(t, s, -1)
		case tcell.KeyDown:
			a.diffMoveSplitLeft(t, s, 1)
		case tcell.KeyPgUp:
			a.diffMoveSplitLeft(t, s, -max(1, a.geom.editorH-1))
		case tcell.KeyPgDn:
			a.diffMoveSplitLeft(t, s, max(1, a.geom.editorH-1))
		case tcell.KeyHome:
			s.cursor = 0
			s.leftCursor = 0
		case tcell.KeyEnd:
			if len(s.display) > 0 {
				s.cursor = len(s.display) - 1
				s.leftCursor = s.cursor
			}
		case tcell.KeyRune, tcell.KeyEnter, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete:
			// The left (staged/baseline) pane is read-only.
			a.toast("Staged version is read-only — click the file side to edit", toastInfo)
		}
		return true
	}
	d := displayRow{}
	if s.cursor >= 0 && s.cursor < len(s.display) {
		d = s.display[s.cursor]
	}
	_, editableRow := s.diffRowNewLine(d)
	switch ev.Key() {
	case tcell.KeyUp:
		a.diffMoveBy(t, s, -1)
		return true
	case tcell.KeyDown:
		a.diffMoveBy(t, s, 1)
		return true
	case tcell.KeyPgUp:
		a.diffMoveBy(t, s, -max(1, a.geom.editorH-1))
		return true
	case tcell.KeyPgDn:
		a.diffMoveBy(t, s, max(1, a.geom.editorH-1))
		return true
	case tcell.KeyHome:
		if _, ok := s.diffRowNewLine(d); ok {
			line, _ := s.diffRowNewLine(d)
			t.Buf.MoveTo(line, 0, false)
			return true
		}
		return true
	case tcell.KeyEnd:
		if line, ok := s.diffRowNewLine(d); ok {
			t.Buf.MoveTo(line, t.Buf.RuneLen(line), false)
			return true
		}
		return true
	case tcell.KeyLeft, tcell.KeyRight:
		if editableRow {
			return false
		}
		return true
	case tcell.KeyRune:
		if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
			return false
		}
		if d.kind == 'G' {
			a.expandDiffGapAndFocus(t, s, s.cursor)
			return true
		}
		if !editableRow {
			a.toast("Removed lines cannot be edited", toastInfo)
			return true
		}
		return false
	case tcell.KeyEnter, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete, tcell.KeyTab:
		if d.kind == 'G' {
			a.expandDiffGapAndFocus(t, s, s.cursor)
			return true
		}
		if !editableRow {
			a.toast("Removed lines cannot be edited", toastInfo)
			return true
		}
		return false
	case tcell.KeyEscape:
		if len(s.findMatches) > 0 {
			s.findMatches = nil
			return true
		}
		return false
	}
	return false
}

func (a *App) diffMoveBy(t *Tab, s *diffState, delta int) {
	if len(s.display) == 0 {
		return
	}
	next := clampInt(s.cursor+delta, 0, len(s.display)-1)
	// Skip rows that carry no diff content when moving.
	for next != s.cursor && next >= 0 && next < len(s.display) {
		k := s.display[next].kind
		if k == 'D' || k == 'G' || k == 'F' || k == 'H' {
			break
		}
		if delta > 0 {
			next++
		} else {
			next--
		}
	}
	a.diffMoveCursor(t, clampInt(next, 0, len(s.display)-1))
}

func (a *App) diffMoveSplitLeft(t *Tab, s *diffState, delta int) {
	if len(s.display) == 0 {
		return
	}
	idx := s.cursor
	for i := 0; i < diffAbs(delta); i++ {
		for {
			idx += signInt(delta)
			if idx < 0 || idx >= len(s.display) {
				idx -= signInt(delta)
				break
			}
			d := s.display[idx]
			if d.kind == 'D' && d.left != nil {
				break
			}
		}
	}
	s.cursor = idx
	s.leftCursor = idx
}

func signInt(v int) int {
	if v > 0 {
		return 1
	}
	if v < 0 {
		return -1
	}
	return 0
}

func diffAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (a *App) handleDiffReadOnlyKey(ev *tcell.EventKey, t *Tab, s *diffState) bool {
	switch ev.Key() {
	case tcell.KeyTab:
		a.diffCycleControl(s, 1)
		return true
	case tcell.KeyBacktab:
		a.diffCycleControl(s, -1)
		return true
	case tcell.KeyUp:
		a.diffMoveCursor(t, s.cursor-1)
		return true
	case tcell.KeyDown:
		a.diffMoveCursor(t, s.cursor+1)
		return true
	case tcell.KeyPgUp:
		a.diffMoveCursor(t, s.cursor-max(1, a.geom.editorH-1))
		return true
	case tcell.KeyPgDn:
		a.diffMoveCursor(t, s.cursor+max(1, a.geom.editorH-1))
		return true
	case tcell.KeyHome:
		a.diffMoveCursor(t, 0)
		return true
	case tcell.KeyEnd:
		a.diffMoveCursor(t, len(s.display)-1)
		return true
	case tcell.KeyEnter, tcell.KeyRune:
		if ev.Key() == tcell.KeyRune {
			if ev.Modifiers()&(tcell.ModCtrl|tcell.ModAlt|tcell.ModMeta) != 0 {
				return true
			}
			switch ev.Str() {
			case " ":
				// Space activates the selected control, like Enter.
			case "j":
				a.diffMoveCursor(t, s.cursor+1)
				return true
			case "k":
				a.diffMoveCursor(t, s.cursor-1)
				return true
			case "h":
				a.diffStepFile(t, -1)
				return true
			case "l":
				a.diffStepFile(t, 1)
				return true
			default:
				return true
			}
		}
		if s.controlSel >= 0 && s.controlSel < len(s.controls) {
			a.activateDiffControl(t, s, s.controlSel)
			return true
		}
		if s.cursor >= 0 && s.cursor < len(s.display) {
			d := s.display[s.cursor]
			if d.controlIdx >= 0 && d.controlIdx < len(s.controls) {
				a.activateDiffControl(t, s, d.controlIdx)
			} else if d.kind == 'G' {
				a.expandDiffGapRow(t, s, s.cursor)
			}
		}
		return true
	case tcell.KeyEscape:
		s.controlSel = -1
		return true
	}
	return true
}

func (a *App) diffCycleControl(s *diffState, dir int) {
	if len(s.controls) == 0 {
		return
	}
	if s.controlSel < 0 {
		if dir > 0 {
			s.controlSel = 0
		} else {
			s.controlSel = len(s.controls) - 1
		}
	} else {
		s.controlSel = ((s.controlSel+dir)%len(s.controls) + len(s.controls)) % len(s.controls)
	}
	ctrl := s.controls[s.controlSel]
	if r := ctrl.rowIdx; r >= 0 {
		// Scroll the control row into view around the cursor.
		if r < s.top {
			s.top = r
		} else if a.geom.editorH > 0 && r >= s.top+a.geom.editorH {
			s.top = r - a.geom.editorH + 1
		}
	}
}

func (a *App) activateDiffControl(t *Tab, s *diffState, ci int) {
	if ci < 0 || ci >= len(s.controls) {
		return
	}
	ctrl := s.controls[ci]
	reselect := func(pred func(diffControl) bool) {
		for i, c := range s.controls {
			if pred(c) {
				s.controlSel = i
				return
			}
		}
		s.controlSel = -1
	}
	switch ctrl.kind {
	case ctrlCollapseAll:
		for _, f := range s.files {
			f.collapsed = true
		}
		s.valid = false
		s.controlSel = -1
		a.ensureDiff(t)
		reselect(func(c diffControl) bool { return c.kind == ctrlCollapseAll })
	case ctrlExpandAll:
		for _, f := range s.files {
			f.collapsed = false
		}
		s.valid = false
		s.controlSel = -1
		a.ensureDiff(t)
		reselect(func(c diffControl) bool { return c.kind == ctrlExpandAll })
	case ctrlFileHeader:
		fi := ctrl.fileIdx
		if fi < 0 || fi >= len(s.files) {
			return
		}
		s.files[fi].collapsed = !s.files[fi].collapsed
		s.valid = false
		s.controlSel = -1
		a.ensureDiff(t)
		reselect(func(c diffControl) bool { return c.kind == ctrlFileHeader && c.fileIdx == fi })
	case ctrlGap:
		fi := ctrl.fileIdx
		gs := ctrl.gapStart
		if fi < 0 || fi >= len(s.files) {
			return
		}
		s.files[fi].expanded[gs] = true
		oldCursor := s.cursor
		s.valid = false
		s.controlSel = -1
		a.ensureDiff(t)
		reselect(func(c diffControl) bool { return c.kind == ctrlFileHeader && c.fileIdx == fi })
		if oldCursor >= 0 && oldCursor < len(s.display) {
			s.cursor = oldCursor
		}
	}
}

func (a *App) expandDiffGapRow(t *Tab, s *diffState, rowIdx int) {
	if rowIdx < 0 || rowIdx >= len(s.display) {
		return
	}
	d := s.display[rowIdx]
	if d.kind != 'G' || d.fileIdx < 0 || d.fileIdx >= len(s.files) {
		return
	}
	s.files[d.fileIdx].expanded[d.row.FullStart] = true
	s.valid = false
	a.ensureDiff(t)
	if rowIdx >= len(s.display) {
		rowIdx = len(s.display) - 1
	}
	if rowIdx >= 0 {
		a.diffMoveCursor(t, rowIdx)
	}
}

func (a *App) expandDiffGapAndFocus(t *Tab, s *diffState, rowIdx int) {
	if rowIdx < 0 || rowIdx >= len(s.display) {
		return
	}
	d := s.display[rowIdx]
	if d.kind != 'G' {
		return
	}
	a.expandDiffGapRow(t, s, rowIdx)
	// The expanded first row replaces the gap at the same index.
	if s.cursor >= 0 && s.cursor < len(s.display) {
		a.diffMoveCursor(t, s.cursor)
	}
}

// handleDiffMouse handles clicks inside a diff view.
func (a *App) handleDiffMouse(t *Tab, mx, my int, btn tcell.ButtonMask) bool {
	s := a.ensureDiff(t)
	if s == nil || btn&tcell.Button1 == 0 {
		if s != nil && s.scrollRect.W > 0 && s.scrollRect.Contains(mx, my) && btn&tcell.Button1 != 0 {
			a.diffScrollbarClick(t, s, my)
			return true
		}
		return false
	}
	// Scrollbar clicks.
	if s.scrollRect.W > 0 && s.scrollRect.Contains(mx, my) {
		a.diffScrollbarClick(t, s, my)
		return true
	}
	// Toolbar/file-header/gap controls.
	for _, hit := range s.hitControls {
		if !hit.rect.Contains(mx, my) {
			continue
		}
		if hit.control >= 0 && hit.control < len(s.controls) {
			s.controlSel = hit.control
			a.activateDiffControl(t, s, hit.control)
			return true
		}
		if hit.rowIdx >= 0 && hit.rowIdx < len(s.display) {
			d := s.display[hit.rowIdx]
			if d.kind == 'G' {
				a.expandDiffGapRow(t, s, hit.rowIdx)
				return true
			}
			if d.kind == 'F' && d.controlIdx >= 0 {
				a.activateDiffControl(t, s, d.controlIdx)
				return true
			}
		}
	}
	// Map the click to a display row.
	for _, rr := range s.rowRects {
		if my < rr.y || my >= rr.y+rr.h {
			continue
		}
		idx := rr.rowIdx
		if idx < 0 || idx >= len(s.display) {
			return false
		}
		d := s.display[idx]
		if d.kind == 'G' {
			a.expandDiffGapRow(t, s, idx)
			return true
		}
		if d.kind == 'F' {
			if d.controlIdx >= 0 {
				a.activateDiffControl(t, s, d.controlIdx)
			}
			return true
		}
		if d.kind != 'D' {
			s.cursor = idx
			return true
		}
		if s.layout == "split" && mx < s.splitX {
			s.leftFocus = true
			s.cursor = idx
			s.leftCursor = idx
			s.controlSel = -1
			return true
		}
		s.leftFocus = false
		s.controlSel = -1
		a.diffMoveCursor(t, idx)
		return true
	}
	return false
}

func (a *App) diffScrollbarClick(t *Tab, s *diffState, my int) {
	for _, m := range s.scrollMarks {
		if m.Y == my {
			if s.kind == diffCommit || s.kind == diffCurrentChanges {
				a.diffMoveCursor(t, clampInt(m.Line, 0, max(0, len(s.display)-1)))
			} else {
				a.diffMoveCursor(t, clampInt(m.Line, 0, max(0, len(s.display)-1)))
			}
			return
		}
	}
	if s.scrollRect.H > 1 && len(s.display) > 0 {
		frac := float64(my-s.scrollRect.Y) / float64(s.scrollRect.H-1)
		s.top = clampInt(int(frac*float64(len(s.display)-1)), 0, max(0, len(s.display)-1))
	}
}

// --- diff-aware find ---

func runeOffsets(line string, byteStart, byteEnd int) (int, int) {
	start, end := 0, 0
	byteIdx := 0
	for i, r := range line {
		_ = r
		if i < byteStart {
			start++
		}
		if i < byteEnd {
			end++
		}
		byteIdx = i
	}
	_ = byteIdx
	return start, end
}

func findAllInLine(line, query string, opts editor.FindOptions) [][2]int {
	if query == "" {
		return nil
	}
	var res [][2]int
	if opts.Regex {
		pat := query
		if !opts.CaseSensitive && !strings.HasPrefix(pat, "(?") {
			pat = "(?i)" + pat
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			return nil
		}
		for _, loc := range re.FindAllStringIndex(line, -1) {
			if loc[0] == loc[1] {
				continue
			}
			s, e := runeOffsets(line, loc[0], loc[1])
			res = append(res, [2]int{s, e})
		}
		return res
	}
	hay := line
	needle := query
	if !opts.CaseSensitive {
		hay = strings.ToLower(hay)
		needle = strings.ToLower(needle)
	}
	if needle == "" {
		return nil
	}
	off := 0
	for {
		i := strings.Index(hay[off:], needle)
		if i < 0 {
			break
		}
		byteStart := off + i
		byteEnd := byteStart + len(needle)
		s, e := runeOffsets(line, byteStart, byteEnd)
		res = append(res, [2]int{s, e})
		off = byteEnd
		if off >= len(hay) {
			break
		}
	}
	return res
}

func diffSearchFiles(s *diffState, query string, opts editor.FindOptions) []diffFind {
	var res []diffFind
	if query == "" {
		return nil
	}
	for fi, f := range s.files {
		scan := func(side byte, lines []string) {
			for li, line := range lines {
				for _, sp := range findAllInLine(line, query, opts) {
					res = append(res, diffFind{fileIdx: fi, side: side, line: li + 1, start: sp[0], end: sp[1]})
				}
			}
		}
		if f.kindCheck() {
			continue
		}
		scan('n', f.cur)
		scan('o', f.base)
	}
	return res
}

func (f *diffFile) kindCheck() bool { return f.binary }

func (a *App) diffDisplayRowForMatch(s *diffState, m diffFind) int {
	for i, d := range s.display {
		if s.layout == "split" {
			if m.side == 'o' && d.left != nil && d.left.OldNo == m.line && d.left.Kind != git.DiffGap {
				return i
			}
			if m.side == 'n' && d.right != nil && d.right.NewNo == m.line && d.right.Kind != git.DiffGap {
				return i
			}
		} else {
			if m.side == 'o' && d.row.OldNo == m.line && (d.row.Kind == git.DiffDelete || d.row.Kind == git.DiffEqual) {
				return i
			}
			if m.side == 'n' && d.row.NewNo == m.line && (d.row.Kind == git.DiffAdd || d.row.Kind == git.DiffEqual) {
				return i
			}
		}
	}
	return -1
}

func (a *App) jumpDiffFindMatch(t *Tab, s *diffState, idx int) {
	if t == nil || s == nil || idx < 0 || idx >= len(s.findMatches) {
		return
	}
	s.findIndex = idx
	m := s.findMatches[idx]
	row := a.diffDisplayRowForMatch(s, m)
	if row >= 0 {
		s.cursor = row
		if row < s.top {
			s.top = row
		}
	}
	if s.editable && m.side == 'n' && m.fileIdx < len(s.files) && s.files[m.fileIdx].path == s.path {
		line := m.line - 1
		if line >= 0 && line < t.Buf.LineCount() {
			t.Buf.SelectRange(line, m.start, line, m.end)
			t.freeScroll = false
		}
	}
}

func (a *App) startDiffFindScan(bar *FindBar, jump bool) {
	t := a.ActiveTab()
	if t == nil || t.Diff == nil {
		return
	}
	s := a.ensureDiff(t)
	q := string(bar.Query)
	bar.Matches = nil
	bar.Total = 0
	bar.Scanning = false
	bar.Truncated = false
	bar.Index = -1
	s.findMatches = nil
	s.findIndex = -1
	if q == "" {
		return
	}
	matches := diffSearchFiles(s, q, bar.options())
	s.findMatches = matches
	// Synthetic matches keep the existing find-bar counter/step plumbing.
	bar.Matches = make([]editor.Match, len(matches))
	for i, m := range matches {
		bar.Matches[i] = editor.Match{Line: m.line - 1, Start: m.start, End: m.end}
	}
	bar.Total = len(matches)
	if len(matches) == 0 {
		return
	}
	if jump {
		idx := 0
		// Start from the first match after the current top row.
		for i, m := range matches {
			if a.diffDisplayRowForMatch(s, m) >= s.top {
				idx = i
				break
			}
		}
		bar.Index = idx
		a.jumpDiffFindMatch(t, s, idx)
	} else {
		bar.Index = 0
	}
}

func (a *App) diffFindStep(dir int) bool {
	t := a.ActiveTab()
	if t == nil || t.Diff == nil {
		return false
	}
	s := a.ensureDiff(t)
	if len(s.findMatches) == 0 {
		return false
	}
	n := len(s.findMatches)
	idx := s.findIndex
	if idx < 0 {
		idx = 0
		if dir < 0 {
			idx = n - 1
		}
	} else {
		idx = ((idx+dir)%n + n) % n
	}
	s.findIndex = idx
	a.jumpDiffFindMatch(t, s, idx)
	return true
}
