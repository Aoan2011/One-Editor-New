package app

import (
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/one-editor-new/one-editor-new/internal/fileicons"
	"github.com/one-editor-new/one-editor-new/internal/ui"
)

func changeBadgeStyle(a *App, code byte) tcell.Style {
	switch code {
	case 'U', 'A':
		return a.th.GitAdded
	case 'D':
		return a.th.GitDeleted
	case 'R':
		return a.th.GitRenamed
	case '!':
		return a.th.GitConflict
	case 'M':
		return a.th.GitModified
	default:
		return a.th.GitModified
	}
}

// changesRowAt returns the model row for a rendered sideRowRects index.
func (a *App) changesRowAt(screenIdx int) (changeRow, int, bool) {
	rows := a.changeModel()
	idx := a.sideScroll + screenIdx
	if idx < 0 || idx >= len(rows) {
		return changeRow{}, idx, false
	}
	return rows[idx], idx, true
}

// changeRowIndexForScreen maps a visible body row to a model index.
func (a *App) drawChangesPane(c *ui.Canvas, r Rect) {
	th := a.th
	bg := th.SidebarBg.GetBackground()
	muted := th.SidebarMuted.Background(bg)
	a.geom.sideRowRects = a.geom.sideRowRects[:0]
	a.changeButtons = a.changeButtons[:0]
	if r.H < 1 {
		return
	}
	roots := a.workspaceRoots()
	hasRepo := false
	for _, root := range roots {
		if st := a.rootGit(root); st != nil && st.isGit {
			hasRepo = true
			break
		}
	}
	if !hasRepo {
		a.drawSidebarHint(c, r, r.Y, "No Git repository in this workspace.")
		a.drawSidebarHint(c, r, r.Y+2, "Use Git: Clone Repository or open a folder inside a repo.")
		return
	}
	rows := a.changeModel()
	if len(rows) == 0 {
		a.drawSidebarHint(c, r, r.Y, "No changes in the workspace.")
		return
	}
	a.sideSel = clampInt(a.sideSel, 0, len(rows)-1)
	visible := max(1, r.H-1)
	if a.sideSel < a.sideScroll {
		a.sideScroll = a.sideSel
	}
	if a.sideSel >= a.sideScroll+visible {
		a.sideScroll = a.sideSel - visible + 1
	}
	a.sideScroll = clampInt(a.sideScroll, 0, max(0, len(rows)-visible))

	for i := 0; i < visible; i++ {
		idx := a.sideScroll + i
		if idx >= len(rows) {
			break
		}
		y := r.Y + i
		row := rows[idx]
		rect := Rect{X: r.X, Y: y, W: r.W, H: 1}
		a.geom.sideRowRects = append(a.geom.sideRowRects, rect)
		selected := idx == a.sideSel
		rowBg := bg
		textSt := th.SidebarText.Background(bg)
		rowMuted := muted
		if selected {
			c.Fill(r.X, y, r.W, 1, th.SidebarSelected)
			rowBg = th.SidebarSelected.GetBackground()
			textSt = th.SidebarSelected.Background(rowBg)
			rowMuted = th.SidebarSelectedMute
			if a.focus == focusExplorer {
				c.Set(r.X, y, glyphTabAccent, th.TabAccent.Background(rowBg))
			}
		}
		addButton := func(x, w int, glyph string, action string, staged bool) {
			if x < r.X || x+w > r.X+r.W {
				return
			}
			c.Put(x, y, w, ui.Fit(glyph, w), rowMuted)
			a.changeButtons = append(a.changeButtons, changeButton{
				rect:    Rect{X: x, Y: y, W: w, H: 1},
				row:     idx,
				action:  action,
				root:    row.root,
				section: row.section,
				path:    row.path,
				staged:  staged,
			})
		}

		switch row.kind {
		case changeRepo:
			chev := glyphChevDown
			if a.changeCollapsed[changeRepoCollapsedKey(row.root)] {
				chev = glyphChevRight
			}
			cx := r.X + 2
			c.Set(cx, y, chev, rowMuted)
			cx += 2
			cx += drawStyledGlyph(c, cx, y, glyphBranch, a.iconStyle("green").Background(rowBg))
			label := row.label
			if label == "" {
				label = "(no branch)"
			}
			labelW := max(0, r.X+r.W-4-cx)
			c.Put(cx, y, labelW, ui.Fit(label, labelW), textSt.Bold(true))
			addButton(r.X+r.W-3, 2, "⋮", "repoMenu", false)

		case changeCommitBox:
			cx := r.X + 2
			focused := a.commitEditRoot == row.root
			boxSt := muted
			if focused {
				boxSt = th.SidebarSelected
				c.Set(r.X, y, glyphTabAccent, th.TabAccent.Background(rowBg))
			}
			c.Set(cx, y, "❯", boxSt)
			cx += 2
			msg := a.commitMsgs[row.root]
			maxW := max(0, r.X+r.W-cx-1)
			placeholder := "Message (Enter to commit)"
			if a.providerIsJj(rootsAt(a, row.root)) {
				placeholder = "Message (Enter to jj commit)"
			}
			if msg == "" && !focused {
				c.Put(cx, y, maxW, ui.Fit(placeholder, maxW), rowMuted)
			} else {
				shown := msg
				if focused {
					shown += "▏"
				}
				// Keep the tail visible when the cursor is past the edge.
				if ui.Width(shown) > maxW && maxW > 1 {
					rs := []rune(shown)
					for len(rs) > 0 && ui.Width(string(rs)) > maxW {
						rs = rs[1:]
					}
					shown = string(rs)
				}
				c.Put(cx, y, maxW, ui.Fit(shown, maxW), boxSt)
			}

		case changeSection:
			chev := glyphChevDown
			if a.changeCollapsed[changeSectionCollapsedKey(row.root, row.section)] {
				chev = glyphChevRight
			}
			cx := r.X + 2
			c.Set(cx, y, chev, rowMuted)
			cx += 2
			label := "Changes"
			if row.section == "staged" {
				label = "Staged Changes"
			}
			label += " (" + itoa(row.count) + ")"
			btnX := r.X + r.W - 3
			if row.section == "changes" {
				if a.providerIsJj(rootsAt(a, row.root)) {
					// Jujutsu has no staging area: only Restore All is offered.
					addButton(r.X+r.W-3, 2, "✕", "sectionDiscard", false)
					btnX = r.X + r.W - 4
				} else {
					addButton(r.X+r.W-3, 2, "+", "sectionStage", false)
					addButton(r.X+r.W-5, 2, "✕", "sectionDiscard", false)
					btnX = r.X + r.W - 6
				}
			} else {
				addButton(r.X+r.W-3, 2, "−", "sectionUnstage", true)
			}
			c.Put(cx, y, max(0, btnX-cx), ui.Fit(label, max(0, btnX-cx)), textSt.Bold(true))

		case changeFolder:
			open, ok := a.changeTreeOpen[row.key]
			if !ok {
				open = true
			}
			chev := glyphChevRight
			if open {
				chev = glyphChevDown
			}
			cx := r.X + 2 + row.depth*2
			c.Set(cx, y, chev, rowMuted)
			cx += 2
			dirGlyph := fileicons.DirClosed
			if open {
				dirGlyph = fileicons.DirOpen
			}
			cx += drawStyledGlyph(c, cx, y, dirGlyph.Glyph, a.iconStyle(dirGlyph.Color).Background(rowBg))
			isJj := a.providerIsJj(rootsAt(a, row.root))
			if !isJj {
				glyph := "+"
				action := "folderStage"
				if row.staged {
					glyph, action = "−", "folderUnstage"
				}
				addButton(r.X+r.W-3, 2, glyph, action, row.staged)
			}
			cnt := " " + itoa(row.count)
			btnX := r.X + r.W - 4
			if isJj {
				btnX = r.X + r.W - 3
			}
			c.PutRight(y, btnX, cnt, rowMuted)
			labelW := max(0, btnX-ui.Width(cnt)-cx)
			c.Put(cx, y, labelW, ui.Fit(row.label, labelW), textSt)

		case changeFile:
			cx := r.X + 2 + row.depth*2
			ic := fileicons.ForFile(row.path)
			cx += drawStyledGlyph(c, cx, y, ic.Glyph, a.iconStyle(ic.Color).Background(rowBg))
			cx++
			// Right side: action button (git only) and status badge.
			if !a.providerIsJj(rootsAt(a, row.root)) {
				glyph := "+"
				action := "fileStage"
				if row.staged {
					glyph, action = "−", "fileUnstage"
				}
				addButton(r.X+r.W-3, 2, glyph, action, row.staged)
			}
			c.Set(r.X+r.W-4, y, string(row.code), changeBadgeStyle(a, row.code).Background(rowBg).Bold(true))
			label := row.path
			if a.cfg.Git.FileView == "tree" {
				if i := strings.LastIndexByte(row.path, '/'); i >= 0 {
					label = row.path[i+1:]
				} else {
					label = row.path
				}
			}
			maxW := max(0, r.X+r.W-6-cx)
			c.Put(cx, y, maxW, ui.Fit(label, maxW), textSt)

		case changeHistoryHeader:
			label := "Commits (" + itoa(row.count) + ")"
			c.Put(r.X+2, y, max(0, r.W-4), label, textSt.Bold(true))

		case changeCommit:
			cx := r.X + 2
			hash := row.commit.Short
			if row.commit.ChangeID != "" {
				hash = row.commit.ChangeID
			}
			if len(hash) > 7 {
				hash = hash[:7]
			}
			c.Put(cx, y, len(hash), hash, a.th.GitRenamed.Background(rowBg))
			cx += len(hash) + 1
			subject := row.commit.Subject
			if row.commit.Bookmarks != "" {
				subject = row.commit.Bookmarks + " · " + subject
			}
			maxW := max(0, r.X+r.W-2-cx)
			c.Put(cx, y, maxW, ui.Fit(subject, maxW), textSt)

		case changeLoadOlder:
			c.Put(r.X+2, y, max(0, r.W-4), ui.Fit("Load older commits…", max(0, r.W-4)), rowMuted)

		case changeNoChanges:
			c.Put(r.X+2, y, max(0, r.W-4), "No changes", rowMuted)

		case changePRHeader:
			cx := r.X + 2
			c.Set(cx, y, "◈", a.th.GitRenamed.Background(rowBg))
			cx += 2
			maxW := max(0, r.X+r.W-5-cx)
			c.Put(cx, y, maxW, ui.Fit(row.label, maxW), textSt.Bold(true))
			addButton(r.X+r.W-3, 2, "✕", "prClose", false)

		case changePRMeta:
			maxW := max(0, r.W-6)
			c.Put(r.X+4, y, maxW, ui.Fit(row.label, maxW), rowMuted)

		case changePRFile:
			cx := r.X + 4
			ic := fileicons.ForFile(row.path)
			cx += drawStyledGlyph(c, cx, y, ic.Glyph, a.iconStyle(ic.Color).Background(rowBg))
			cx++
			c.Set(r.X+r.W-4, y, string(row.code), changeBadgeStyle(a, row.code).Background(rowBg).Bold(true))
			label := row.path
			if i := strings.LastIndexByte(label, '/'); i >= 0 && ui.Width(label) > max(0, r.X+r.W-6-cx) {
				label = label[i+1:]
			}
			maxW := max(0, r.X+r.W-6-cx)
			c.Put(cx, y, maxW, ui.Fit(label, maxW), textSt)
		}
	}
	// Footer hint.
	if r.H >= 2 {
		hint := " Space stage · c commit · ? help "
		if a.anyJjRoot() {
			hint = " c commit · d restore · z undo · ? help "
		}
		c.PutRight(r.Y+r.H-1, r.X+r.W-2, hint, muted)
	}
}
