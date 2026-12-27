package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/one-editor-new/one-editor-new/internal/core"
	"github.com/one-editor-new/one-editor-new/internal/editor"
	"github.com/one-editor-new/one-editor-new/internal/scm"
)

const (
	mergeViewText  = "text"
	mergeViewTwo   = "two-column"
	mergeViewThree = "three-column"
)

// mergeBlock is one conflict block parsed from Git markers. Results are
// projected from the selected sides or a custom drafted result.
type mergeBlock struct {
	width   int
	startLn string // raw "<<<<<<<" line
	baseLn  string // raw "|||||||" line (when present)
	sepLn   string // raw "=======" line
	endLn   string // raw ">>>>>>>" line

	current  []string
	incoming []string
	base     []string
	hasBase  bool
	baseTail string // suffix after the marker width on the base marker line

	selCurrent    bool
	selIncoming   bool
	neither       bool
	incomingFirst bool
	hasDraft      bool
	custom        bool
	manualEdited  bool
	reviewed      bool
	result        []string
}

func (b *mergeBlock) incomingLabel() string {
	return strings.TrimSpace(strings.TrimLeft(b.endLn, ">"))
}

func (b *mergeBlock) currentLabel() string {
	return strings.TrimSpace(strings.TrimLeft(b.startLn, "<"))
}

// mergeState is attached to a file tab while its merge editor is open.
type mergeState struct {
	root int
	rel  string
	view string

	blocks    []*mergeBlock
	plainSegs [][]string // len(blocks)+1 plain text between conflict blocks

	previewLines []string
	ranges       [][2]int // result line range per block in previewLines

	resultBuf *editor.Buffer
	cur       int // selected conflict
	focus     int // 0 incoming pane, 1 current pane, 2 results

	srcTop  int
	resTop  int
	textTop int

	undo    []*mergeSnapshot
	initial *mergeSnapshot

	// Geometry and hit targets recorded by the last draw.
	hits          []mergeHit
	srcLines      [2][]string
	srcOwners     [2][]int
	srcBlockStart [2][]int
	srcRects      [2]Rect
	resRect       Rect
	textRect      Rect
	srcLineTop    int
	resLineTop    int
	srcGutterW    int
	resGutterW    int
	contentRect   Rect
	cursorX       int
	cursorY       int
	cursorValid   bool
}

type mergeSnapshot struct {
	blocks    []*mergeBlock
	plainSegs [][]string
	preview   []string
	ranges    [][2]int
	cur       int
	focus     int
	srcTop    int
	resTop    int
	textTop   int
}

type mergeHit struct {
	rect   Rect
	action string
	block  int
	side   int // 0 incoming, 1 current
	label  string
}

func cloneBlock(b *mergeBlock) *mergeBlock {
	if b == nil {
		return nil
	}
	cp := *b
	cp.current = append([]string(nil), b.current...)
	cp.incoming = append([]string(nil), b.incoming...)
	cp.base = append([]string(nil), b.base...)
	cp.result = append([]string(nil), b.result...)
	return &cp
}

func cloneBlocks(blocks []*mergeBlock) []*mergeBlock {
	out := make([]*mergeBlock, len(blocks))
	for i, b := range blocks {
		out[i] = cloneBlock(b)
	}
	return out
}

func cloneSegs(segs [][]string) [][]string {
	out := make([][]string, len(segs))
	for i, s := range segs {
		out[i] = append([]string(nil), s...)
	}
	return out
}

func (m *mergeState) snapshot() *mergeSnapshot {
	return &mergeSnapshot{
		blocks:    cloneBlocks(m.blocks),
		plainSegs: cloneSegs(m.plainSegs),
		preview:   append([]string(nil), m.previewLines...),
		ranges:    append([][2]int(nil), m.ranges...),
		cur:       m.cur,
		focus:     m.focus,
		srcTop:    m.srcTop,
		resTop:    m.resTop,
		textTop:   m.textTop,
	}
}

func (m *mergeState) pushUndo() *mergeSnapshot {
	snap := m.snapshot()
	m.undo = append(m.undo, snap)
	if len(m.undo) > 200 {
		m.undo = m.undo[len(m.undo)-200:]
	}
	return snap
}

func (m *mergeState) blockAtResultLine(line int) int {
	for i, rg := range m.ranges {
		if line >= rg[0] && line < rg[1] {
			return i
		}
	}
	// Empty result ranges: match when line is at the range start.
	for i, rg := range m.ranges {
		if rg[0] == rg[1] && line == rg[0] {
			return i
		}
	}
	return -1
}

// mergeBlockResult derives a block's result from its side selections.
func mergeBlockResult(b *mergeBlock, result []string) []string {
	if b.custom {
		return append([]string(nil), result...)
	}
	if b.neither {
		return nil
	}
	switch {
	case b.selCurrent && b.selIncoming:
		if b.incomingFirst {
			out := append([]string(nil), b.incoming...)
			return append(out, b.current...)
		}
		out := append([]string(nil), b.current...)
		return append(out, b.incoming...)
	case b.selIncoming:
		return append([]string(nil), b.incoming...)
	case b.selCurrent:
		return append([]string(nil), b.current...)
	default:
		// Untouched blocks display the Current text in Results.
		return append([]string(nil), b.current...)
	}
}

// parseMergeLines parses conflict markers out of file lines.
func parseMergeLines(lines []string) (blocks []*mergeBlock, plainSegs [][]string, ok bool) {
	var seg []string
	var out []*mergeBlock
	i := 0
	for i < len(lines) {
		if !strings.HasPrefix(lines[i], "<<<<<<<") {
			seg = append(seg, lines[i])
			i++
			continue
		}
		start := i
		width := 0
		for width < len(lines[start]) && lines[start][width] == '<' {
			width++
		}
		if width < 7 {
			width = 7
		}
		sep := -1
		base := -1
		end := -1
		for j := start + 1; j < len(lines); j++ {
			ln := lines[j]
			if base < 0 && sep < 0 && strings.HasPrefix(ln, strings.Repeat("|", width)) {
				base = j
				continue
			}
			if sep < 0 && strings.HasPrefix(ln, strings.Repeat("=", width)) {
				sep = j
				continue
			}
			if sep >= 0 && strings.HasPrefix(ln, strings.Repeat(">", width)) {
				end = j
				break
			}
		}
		if sep < 0 || end < 0 {
			return nil, nil, false
		}
		b := &mergeBlock{
			width:         width,
			startLn:       lines[start],
			sepLn:         lines[sep],
			endLn:         lines[end],
			incomingFirst: true,
		}
		curEnd := sep
		if base >= 0 {
			curEnd = base
			b.baseLn = lines[base]
			label := strings.TrimSpace(lines[base][width:])
			b.baseTail = lines[base][width:]
			if strings.HasPrefix(label, "ttt:edited-result") {
				rest := strings.TrimSpace(strings.TrimPrefix(label, "ttt:edited-result"))
				b.hasDraft = true
				if strings.HasPrefix(rest, "base-lines=") {
					n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(rest, "base-lines=")))
					if err == nil && n >= 0 && sep-n-1 > base && sep-n-1 < sep {
						at := sep - n - 1
						if strings.HasPrefix(lines[at], strings.Repeat("%", width)) {
							b.hasBase = true
							b.base = append([]string(nil), lines[sep-n:sep]...)
							b.baseTail = lines[at][width:]
							// Reconstruct a normal "|||||||" marker for future rewrites.
							b.baseLn = strings.Repeat("|", width) + b.baseTail
							b.baseTail = lines[at][width:]
						}
					}
				}
				// Draft occupies the base section up to the relocated original base or separator.
				draftEnd := sep
				if b.hasBase {
					draftEnd = sep - len(b.base) - 1
				}
				if draftEnd < base+1 {
					draftEnd = base + 1
				}
				b.custom = true
				b.manualEdited = true
				b.reviewed = true
				b.result = append([]string(nil), lines[base+1:draftEnd]...)
			} else {
				b.hasBase = true
				b.base = append([]string(nil), lines[base+1:sep]...)
			}
		}
		b.current = append([]string(nil), lines[start+1:curEnd]...)
		b.incoming = append([]string(nil), lines[sep+1:end]...)
		if !b.custom {
			b.result = append([]string(nil), b.current...)
		}
		out = append(out, b)
		plainSegs = append(plainSegs, seg)
		seg = nil
		i = end + 1
	}
	plainSegs = append(plainSegs, seg)
	if len(out) == 0 {
		return nil, nil, false
	}
	return out, plainSegs, true
}

// mergeBlockMarkers renders a block back into file lines, embedding a
// "ttt:edited-result" draft section when decisions must survive a save.
func mergeBlockMarkers(b *mergeBlock) []string {
	width := b.width
	if width < 7 {
		width = 7
	}
	startLn := b.startLn
	if !strings.HasPrefix(startLn, strings.Repeat("<", width)) {
		startLn = strings.Repeat("<", width) + strings.TrimLeft(startLn, "<")
	}
	sepLn := strings.Repeat("=", width) + b.sepLn[min(len(b.sepLn), width):]
	endLn := strings.Repeat(">", width) + b.endLn[min(len(b.endLn), width):]
	res := mergeBlockResult(b, b.result)
	needsDraft := b.custom || b.reviewed || b.selIncoming || b.neither || b.hasDraft || !slices.Equal(res, b.current)
	if !needsDraft {
		out := []string{startLn}
		out = append(out, b.current...)
		if b.hasBase {
			out = append(out, b.baseLn)
			out = append(out, b.base...)
		}
		out = append(out, sepLn)
		out = append(out, b.incoming...)
		out = append(out, endLn)
		return out
	}
	out := []string{startLn}
	out = append(out, b.current...)
	header := strings.Repeat("|", width) + " ttt:edited-result"
	if b.hasBase {
		header += " base-lines=" + strconv.Itoa(len(b.base))
	}
	out = append(out, header)
	if b.custom {
		out = append(out, b.result...)
	} else {
		out = append(out, res...)
	}
	if b.hasBase {
		out = append(out, strings.Repeat("%", width)+b.baseTail)
		out = append(out, b.base...)
	}
	out = append(out, sepLn)
	out = append(out, b.incoming...)
	out = append(out, endLn)
	return out
}

func (m *mergeState) serializeLines() []string {
	var out []string
	for i, b := range m.blocks {
		if i < len(m.plainSegs) {
			out = append(out, m.plainSegs[i]...)
		}
		out = append(out, mergeBlockMarkers(b)...)
	}
	if len(m.plainSegs) > len(m.blocks) {
		out = append(out, m.plainSegs[len(m.blocks)]...)
	}
	return out
}

// buildMergePreview recomputes projected Results lines and block ranges.
func (m *mergeState) buildPreview() {
	var out []string
	ranges := make([][2]int, len(m.blocks))
	for i, b := range m.blocks {
		if i < len(m.plainSegs) {
			out = append(out, m.plainSegs[i]...)
		}
		start := len(out)
		b.result = mergeBlockResult(b, b.result)
		out = append(out, b.result...)
		ranges[i] = [2]int{start, len(out)}
	}
	if len(m.plainSegs) > len(m.blocks) {
		out = append(out, m.plainSegs[len(m.blocks)]...)
	}
	if len(out) == 0 {
		out = []string{""}
		if len(ranges) > 0 {
			ranges[len(ranges)-1][1] = 1
		}
	}
	m.previewLines = out
	m.ranges = ranges
}

// writeMergeBuffer serializes the merge state back into the real file buffer
// (markers plus drafts stay on disk until Finish).
func (a *App) writeMergeBuffer(t *Tab, m *mergeState) {
	if t == nil || t.Buf == nil || m == nil {
		return
	}
	lines := m.serializeLines()
	t.Buf.Doc.Lines = lines
	t.Buf.Doc.Version++
	t.Buf.Doc.Dirty = true
	t.Buf.ClearFolds()
	if t.Buf.Doc.Version == 0 {
		t.Buf.Doc.Version = 1
	}
}

// syncMergeResultBuf refreshes the editable Results buffer content.
func (a *App) syncMergeResultBuf(t *Tab, m *mergeState, keepCursor bool) {
	if m == nil || m.resultBuf == nil {
		return
	}
	lines := append([]string(nil), m.previewLines...)
	if len(lines) == 0 {
		lines = []string{""}
	}
	m.resultBuf.Doc.Lines = lines
	m.resultBuf.Doc.Version++
	if keepCursor {
		line := 0
		if m.cur >= 0 && m.cur < len(m.ranges) {
			line = m.ranges[m.cur][0]
		}
		line = clampInt(line, 0, len(lines)-1)
		m.resultBuf.MoveTo(line, 0, false)
	} else {
		cur := m.resultBuf.Cursor
		m.resultBuf.MoveTo(clampInt(cur.Line, 0, len(lines)-1), clampInt(cur.Col, 0, len([]rune(lines[clampInt(cur.Line, 0, len(lines)-1)]))), false)
	}
}

// rebuildMergeAfterAction refreshes preview, Results buffer and marker buffer.
func (a *App) rebuildMergeAfterAction(t *Tab, m *mergeState, cursorToConflict bool) {
	m.buildPreview()
	a.syncMergeResultBuf(t, m, cursorToConflict)
	a.writeMergeBuffer(t, m)
}

// flushMergeResultEdits maps edits made in the Results buffer back onto the
// conflict blocks and plain text, then rewrites the marker buffer.
func (a *App) flushMergeResultEdits(t *Tab, m *mergeState) bool {
	if m == nil || m.resultBuf == nil {
		return false
	}
	old := m.previewLines
	cur := m.resultBuf.Doc.Lines
	// Ignore a trailing synthetic empty row mismatch: compare exact.
	if len(old) == len(cur) && slices.Equal(old, cur) {
		return false
	}
	prefix := 0
	for prefix < len(old) && prefix < len(cur) && old[prefix] == cur[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(old)-prefix && suffix < len(cur)-prefix && old[len(old)-1-suffix] == cur[len(cur)-1-suffix] {
		suffix++
	}
	os, oe := prefix, len(old)-suffix
	ns, ne := prefix, len(cur)-suffix
	delta := (ne - ns) - (oe - os)
	mapPos := func(p int) int {
		switch {
		case p <= os:
			return p
		case p >= oe:
			return p + delta
		default:
			return ns
		}
	}
	newRanges := make([][2]int, len(m.ranges))
	changedAny := false
	for i, b := range m.blocks {
		bs, be := m.ranges[i][0], m.ranges[i][1]
		nbs, nbe := mapPos(bs), mapPos(be)
		if nbe < nbs {
			nbe = nbs
		}
		if nbs > len(cur) {
			nbs = len(cur)
		}
		if nbe > len(cur) {
			nbe = len(cur)
		}
		touched := nbs != bs || nbe != be
		if os < be && oe > bs {
			touched = true
		}
		// Pure insertion exactly at a block boundary extends that block.
		if os == oe && os >= bs && os <= be && (os != bs || i == 0 || os != m.ranges[i-1][1]) {
			touched = true
		}
		if touched && !slices.Equal(cur[nbs:nbe], b.result) {
			b.result = append([]string(nil), cur[nbs:nbe]...)
			b.custom = true
			b.manualEdited = true
			b.reviewed = false
			changedAny = true
		} else if touched && b.custom {
			// Keep the range in sync even if text happens to match the old result.
			changedAny = true
		}
		newRanges[i] = [2]int{nbs, nbe}
	}
	_ = changedAny
	// Rebuild plain segments around the updated block ranges.
	segs := make([][]string, len(m.blocks)+1)
	pos := 0
	for i, rg := range newRanges {
		if rg[0] < pos {
			rg[0] = pos
		}
		if rg[1] < rg[0] {
			rg[1] = rg[0]
		}
		if rg[0] > len(cur) {
			rg[0] = len(cur)
		}
		if rg[1] > len(cur) {
			rg[1] = len(cur)
		}
		segs[i] = append([]string(nil), cur[pos:rg[0]]...)
		pos = rg[1]
		newRanges[i] = rg
	}
	segs[len(m.blocks)] = append([]string(nil), cur[pos:]...)
	m.plainSegs = segs
	m.ranges = newRanges
	m.previewLines = append([]string(nil), cur...)
	// Update the current conflict from the cursor position.
	if bi := m.blockAtResultLine(m.resultBuf.Cursor.Line); bi >= 0 {
		m.cur = bi
	}
	a.writeMergeBuffer(t, m)
	return true
}

// openMergeConflict opens a conflicted file in the visual merge editor.
func (a *App) openMergeConflict(full string) {
	if !scm.AnyAvailable(a.cfg.SCM.Providers) {
		a.toast("Source control is not available", toastWarn)
		return
	}
	abs, err := filepath.Abs(full)
	if err != nil {
		a.toast("Cannot open "+full+": "+err.Error(), toastError)
		return
	}
	idx, rel, ok := a.rootForPath(abs)
	if !ok {
		a.toast("Conflict file is outside the workspace", toastInfo)
		return
	}
	roots := a.workspaceRoots()
	if idx < 0 || idx >= len(roots) {
		return
	}
	relSlash := filepath.ToSlash(rel)
	data, err := os.ReadFile(abs)
	if err != nil {
		a.toast("Cannot read conflict file: "+err.Error(), toastError)
		return
	}
	if containsNUL(data) {
		a.toast("Binary conflicts cannot be resolved in the merge editor", toastWarn)
		return
	}
	if err := a.OpenPath(abs); err != nil {
		a.toast("Cannot open "+full+": "+err.Error(), toastError)
		return
	}
	tab := a.ActiveTab()
	if tab == nil || tab.Term != nil {
		return
	}
	blocks, segs, okParse := parseMergeLines(tab.Buf.Doc.Lines)
	if !okParse {
		a.toast("No conflict markers found — resolving with markers may already be complete", toastInfo)
		return
	}
	view := a.cfg.Editor.MergeConflictView
	if view != mergeViewText && view != mergeViewThree {
		view = mergeViewTwo
	}
	m := &mergeState{root: idx, rel: relSlash, view: view, blocks: blocks, plainSegs: segs, focus: 2, cur: 0}
	m.buildPreview()
	m.resultBuf = editor.NewBuffer(core.NewDoc("", append([]string(nil), m.previewLines...)))
	m.initial = m.snapshot()
	a.syncMergeResultBuf(tab, m, true)
	tab.Merge = m
	tab.Diff = nil
	a.focus = focusEditor
	a.toast(fmt.Sprintf("Merge editor: %d conflict(s) in %s — %s at %s", len(blocks), filepath.Base(abs), view, a.cfg.Editor.MergeToolbarPosition), toastInfo)
}

// --- actions ---

func (a *App) mergePush(t *Tab, m *mergeState) { m.pushUndo() }

func (a *App) mergeSetCur(m *mergeState, idx int) {
	if len(m.blocks) == 0 {
		return
	}
	m.cur = clampInt(idx, 0, len(m.blocks)-1)
	m.buildPreview() // refresh ranges based on current results (no data changes)
	a.syncMergeResultBuf(nil, m, true)
}

func (a *App) mergeNextConflict(t *Tab) {
	m := t.Merge
	if m == nil || len(m.blocks) == 0 {
		return
	}
	m.cur = (m.cur + 1) % len(m.blocks)
	a.syncMergeResultBuf(t, m, true)
}

func (a *App) mergePrevConflict(t *Tab) {
	m := t.Merge
	if m == nil || len(m.blocks) == 0 {
		return
	}
	m.cur = (m.cur - 1 + len(m.blocks)) % len(m.blocks)
	a.syncMergeResultBuf(t, m, true)
}

func (a *App) mergeSetView(t *Tab, m *mergeState, view string) {
	if m == nil {
		return
	}
	if view != mergeViewText && view != mergeViewTwo && view != mergeViewThree {
		return
	}
	m.view = view
}

func (a *App) mergeToggleSide(t *Tab, m *mergeState, idx, side int) {
	if m == nil || idx < 0 || idx >= len(m.blocks) {
		return
	}
	a.mergePush(t, m)
	b := m.blocks[idx]
	if side == 0 {
		b.selIncoming = !b.selIncoming
	} else {
		b.selCurrent = !b.selCurrent
	}
	b.neither = false
	if !b.selCurrent && !b.selIncoming {
		// An explicit toggle that leaves neither side selected removes the block.
		b.neither = true
	}
	b.custom = false
	b.manualEdited = false
	b.reviewed = true
	b.result = mergeBlockResult(b, b.result)
	a.rebuildMergeAfterAction(t, m, false)
}

func (a *App) mergeAcceptSide(t *Tab, m *mergeState, idx, side int) {
	if m == nil || idx < 0 || idx >= len(m.blocks) {
		return
	}
	a.mergePush(t, m)
	b := m.blocks[idx]
	b.selIncoming = side == 0
	b.selCurrent = side == 1
	b.neither = false
	b.custom = false
	b.manualEdited = false
	b.reviewed = true
	b.result = mergeBlockResult(b, b.result)
	a.rebuildMergeAfterAction(t, m, false)
}

func (a *App) mergeAcceptAll(t *Tab, m *mergeState, side int) {
	if m == nil || len(m.blocks) == 0 {
		return
	}
	allSide := true
	for _, b := range m.blocks {
		if side == 0 {
			if !(b.selIncoming && !b.selCurrent) || b.custom || b.neither {
				allSide = false
			}
		} else {
			if !(b.selCurrent && !b.selIncoming) || b.custom || b.neither {
				allSide = false
			}
		}
	}
	a.mergePush(t, m)
	for _, b := range m.blocks {
		if allSide {
			b.selCurrent, b.selIncoming = false, false
			b.neither = true
			b.reviewed = true
		} else if side == 0 {
			b.selIncoming, b.selCurrent = true, false
			b.neither = false
			b.reviewed = true
		} else {
			b.selCurrent, b.selIncoming = true, false
			b.neither = false
			b.reviewed = true
		}
		b.custom = false
		b.manualEdited = false
		b.result = mergeBlockResult(b, b.result)
	}
	a.rebuildMergeAfterAction(t, m, false)
}

func (a *App) mergeSwapOrder(t *Tab, m *mergeState) {
	if m == nil || m.cur < 0 || m.cur >= len(m.blocks) {
		return
	}
	a.mergePush(t, m)
	b := m.blocks[m.cur]
	b.incomingFirst = !b.incomingFirst
	if !b.selCurrent && !b.selIncoming {
		b.selCurrent, b.selIncoming = true, true
		b.neither = false
		b.reviewed = true
	}
	if b.custom {
		b.custom = false
	}
	b.result = mergeBlockResult(b, b.result)
	a.rebuildMergeAfterAction(t, m, false)
}

func (a *App) mergeKeepNeither(t *Tab, m *mergeState) {
	if m == nil || m.cur < 0 || m.cur >= len(m.blocks) {
		return
	}
	a.mergePush(t, m)
	b := m.blocks[m.cur]
	b.selCurrent, b.selIncoming = false, false
	b.neither = true
	b.custom = false
	b.manualEdited = false
	b.reviewed = true
	b.result = nil
	a.rebuildMergeAfterAction(t, m, false)
}

func (a *App) mergeMarkResolved(t *Tab, m *mergeState) {
	if m == nil || m.cur < 0 || m.cur >= len(m.blocks) {
		return
	}
	a.mergePush(t, m)
	m.blocks[m.cur].reviewed = true
	a.rebuildMergeAfterAction(t, m, false)
}

func (a *App) mergeReviewedCount(m *mergeState) int {
	n := 0
	for _, b := range m.blocks {
		if b.reviewed {
			n++
		}
	}
	return n
}

func (a *App) mergeReset(t *Tab) {
	m := t.Merge
	if m == nil || m.initial == nil {
		return
	}
	a.mergePush(t, m)
	snap := m.initial
	m.blocks = cloneBlocks(snap.blocks)
	m.plainSegs = cloneSegs(snap.plainSegs)
	m.previewLines = append([]string(nil), snap.preview...)
	m.ranges = append([][2]int(nil), snap.ranges...)
	m.cur = snap.cur
	m.focus = snap.focus
	m.srcTop = snap.srcTop
	m.resTop = snap.resTop
	m.textTop = snap.textTop
	a.syncMergeResultBuf(t, m, true)
	a.writeMergeBuffer(t, m)
}

func (a *App) mergeUndoAction(t *Tab) bool {
	m := t.Merge
	if m == nil || len(m.undo) == 0 {
		return false
	}
	snap := m.undo[len(m.undo)-1]
	m.undo = m.undo[:len(m.undo)-1]
	m.blocks = cloneBlocks(snap.blocks)
	m.plainSegs = cloneSegs(snap.plainSegs)
	m.previewLines = append([]string(nil), snap.preview...)
	m.ranges = append([][2]int(nil), snap.ranges...)
	m.cur = snap.cur
	m.focus = snap.focus
	m.srcTop = snap.srcTop
	m.resTop = snap.resTop
	m.textTop = snap.textTop
	a.syncMergeResultBuf(t, m, true)
	a.writeMergeBuffer(t, m)
	return true
}

// mergeSave implements ordinary Save in a merge tab: markers and drafts stay
// on disk for pending blocks.
func (a *App) mergeSave(t *Tab) {
	m := t.Merge
	if m == nil {
		return
	}
	a.flushMergeResultEdits(t, m)
	if t.Buf.Doc.Path == "" {
		a.SaveActive()
		return
	}
	if err := t.Buf.Doc.Save(); err != nil {
		a.toast("Save failed: "+err.Error(), toastError)
		return
	}
	t.Buf.Doc.Dirty = false
	a.toast("Saved "+filepath.Base(t.Buf.Doc.Path), toastInfo)
	a.refreshGitWith(false)
}

// mergeFinish writes the projected Results (without conflict markers) to
// disk and stages the file.
func (a *App) mergeFinish(t *Tab) {
	m := t.Merge
	if m == nil {
		return
	}
	a.flushMergeResultEdits(t, m)
	roots := a.workspaceRoots()
	if m.root < 0 || m.root >= len(roots) {
		return
	}
	if t.Buf.Doc.Path == "" {
		a.toast("Cannot finish merge for an unsaved file", toastError)
		return
	}
	lines := append([]string(nil), m.previewLines...)
	if len(lines) == 0 {
		lines = []string{""}
	}
	t.Buf.Doc.Lines = lines
	t.Buf.Doc.Version++
	t.Buf.Doc.Dirty = true
	t.Buf.ClearFolds()
	if err := t.Buf.Doc.Save(); err != nil {
		a.toast("Finish failed: "+err.Error(), toastError)
		return
	}
	t.Buf.Doc.Dirty = false
	prov := a.rootSCM(roots[m.root])
	if prov == nil {
		prov = scm.Git()
	}
	if !prov.SupportsStaging() {
		t.Merge = nil
		a.refreshGitWith(true)
		a.toast("Merge finished — result saved", toastInfo)
		return
	}
	stageErr := prov.Stage(roots[m.root], m.rel)
	t.Merge = nil
	a.refreshGitWith(true)
	if stageErr != nil {
		a.toast("Result saved, but staging failed: "+stageErr.Error(), toastError)
		return
	}
	a.toast("Merge finished — resolved file staged", toastInfo)
}

// mergeCommandRoot returns the merge tab for commands when the editor has a
// merge view active.
func (a *App) mergeActive() (*Tab, *mergeState) {
	t := a.ActiveTab()
	if t == nil || t.Merge == nil {
		return nil, nil
	}
	return t, t.Merge
}

func (a *App) mergeAcceptCurrentCmd() {
	if t, m := a.mergeActive(); m != nil {
		a.mergeAcceptSide(t, m, m.cur, 1)
	}
}

func (a *App) mergeAcceptIncomingCmd() {
	if t, m := a.mergeActive(); m != nil {
		a.mergeAcceptSide(t, m, m.cur, 0)
	}
}

func (a *App) mergeAcceptBothCmd() {
	if t, m := a.mergeActive(); m != nil {
		a.mergePush(t, m)
		b := m.blocks[m.cur]
		b.selCurrent, b.selIncoming = true, true
		b.neither, b.custom = false, false
		b.reviewed = true
		b.result = mergeBlockResult(b, b.result)
		a.rebuildMergeAfterAction(t, m, false)
	}
}

func (a *App) mergeAcceptAllCurrentCmd() {
	if t, m := a.mergeActive(); m != nil {
		a.mergeAcceptAll(t, m, 1)
	}
}

func (a *App) mergeAcceptAllIncomingCmd() {
	if t, m := a.mergeActive(); m != nil {
		a.mergeAcceptAll(t, m, 0)
	}
}

func (a *App) mergeSwapOrderCmd() {
	if t, m := a.mergeActive(); m != nil {
		a.mergeSwapOrder(t, m)
	}
}
func (a *App) mergeKeepNeitherCmd() {
	if t, m := a.mergeActive(); m != nil {
		a.mergeKeepNeither(t, m)
	}
}
func (a *App) mergeMarkResolvedCmd() {
	if t, m := a.mergeActive(); m != nil {
		a.mergeMarkResolved(t, m)
	}
}
func (a *App) mergeResetCmd() {
	if t := a.ActiveTab(); t != nil && t.Merge != nil {
		a.mergeReset(t)
	}
}
func (a *App) mergeFinishCmd() {
	if t := a.ActiveTab(); t != nil && t.Merge != nil {
		a.mergeFinish(t)
	}
}
func (a *App) mergeNextCmd() {
	if t := a.ActiveTab(); t != nil && t.Merge != nil {
		a.mergeNextConflict(t)
	}
}
func (a *App) mergePrevCmd() {
	if t := a.ActiveTab(); t != nil && t.Merge != nil {
		a.mergePrevConflict(t)
	}
}
func (a *App) mergeSetViewCmd(view string) {
	if t, m := a.mergeActive(); m != nil {
		a.mergeSetView(t, m, view)
	}
}

var _ = core.NewDoc
