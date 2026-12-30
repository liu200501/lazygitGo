package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The discussions of a request in its diff, each under the line it is about,
// and the way from one open discussion to the next.

// requestThreadNote is the key of a discussion among the diff's annotations.
type requestThreadNote struct{ id string }

// fileThreads are the discussions on the present version of a file.
func fileThreads(detail *forge.Detail, file forge.ChangedFile) []forge.Discussion {
	if detail == nil {
		return nil
	}
	var threads []forge.Discussion
	for _, d := range detail.Discussions {
		if !d.System && !d.Outdated && d.Line > 0 && d.Path != "" &&
			(d.Path == file.Path || d.OldSide && file.PreviousPath != "" && d.Path == file.PreviousPath) {
			threads = append(threads, d)
		}
	}
	return threads
}

// openThread says a discussion still waits for an answer.
func openThread(d forge.Discussion) bool { return d.Resolvable && !d.Resolved }

// lineOf is where the viewer shows the line a discussion is about.
func (lines *requestDiffLines) lineOf(d forge.Discussion) (side editor.DiffSide, line int, ok bool) {
	side = editor.DiffNew
	if d.OldSide {
		side = editor.DiffOld
	}
	line = slices.IndexFunc(lines.sides[side], func(at diffLineNumbers) bool {
		if d.OldSide {
			return at.old == d.Line
		}
		return at.new == d.Line
	})
	return side, line, line >= 0
}

// threadHeight is the room a discussion takes, as measured when it was last
// drawn, or a guess for one that has not been.
func (a *app) threadHeight(d forge.Discussion) float32 {
	if height := a.changeRequests.threadHeights[d.ID]; height > 0 {
		return height
	}
	if d.Resolved {
		return 60
	}
	guess := func(text string) float32 { return float32(24 * (1 + strings.Count(text, "\n") + len(text)/90)) }
	height := 110 + guess(d.Body)
	for _, reply := range d.Replies {
		height += 40 + guess(reply.Body)
	}
	return min(height, 900)
}

// threadNotes are the discussions of file as annotations of its viewer.
func (a *app) threadNotes(lines *requestDiffLines, file forge.ChangedFile) []editor.DiffAnnotation {
	var notes []editor.DiffAnnotation
	for _, d := range fileThreads(a.changeRequests.detail, file) {
		if side, line, ok := lines.lineOf(d); ok {
			notes = append(notes, editor.DiffAnnotation{Side: side, Line: line, Height: a.threadHeight(d), Key: requestThreadNote{d.ID}})
		}
	}
	return notes
}

// lineThread draws a discussion under its line.
func (a *app) lineThread(id string) {
	find := func() (forge.Discussion, bool) {
		if detail := a.changeRequests.detail; detail != nil {
			if at := slices.IndexFunc(detail.Discussions, func(d forge.Discussion) bool { return d.ID == id }); at >= 0 {
				return detail.Discussions[at], true
			}
		}
		return forge.Discussion{}, false
	}
	a.diffNote(id, func() {
		type face struct {
			detail  *forge.Detail
			current bool
		}
		ui.DynamicOn(live(func() face { return face{a.changeRequests.detail, a.changeRequests.threadAt == id} }), func(now face) {
			d, ok := find()
			if !ok {
				return
			}
			border := s.Palette.Border
			if now.current {
				border = s.Palette.Accent
			}
			diffNoteCard(border, func() {
				muted := s.TextColor(s.Palette.TextMuted)
				a.personAvatar(d.Author, d.AuthorAvatar)
				ui.Text(d.Author).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true))
				ui.Text(relativeTime(d.CreatedAt)).Style(muted, s.SingleLine(true), s.MinWidth(0)).Tooltip(requestTime(d.CreatedAt))
				linesLabel(spanText(d.StartLine, d.Line))
				ui.Spacer()
				switch {
				case d.ID == pendingComment:
					postingMark()
					return
				case d.Resolved:
					ui.Text(resolvedLine(d)).Style(muted, smallText(1), s.SingleLine(true), s.MinWidth(0))
					ui.Icon(checkCircleIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Success), s.NoShrink(true))
				}
				a.ownCommentButtons(d)
				fold := compactIconButton(navButton("")).Label(live(func() string {
					if a.threadOpen(d) {
						return tr("Collapse discussion")
					}
					return tr("Expand discussion")
				}))
				fold.OnClick(handler(func() { a.flipThread(d.ID) }))
				fold.Children(func() {
					ui.DynamicOn(live(func() bool { return a.threadOpen(d) }), func(open bool) {
						icon := chevronRightIcon
						if open {
							icon = chevronDownIcon
						}
						ui.Icon(icon).Style(s.FontSize(13), muted)
					})
				})
			}, func() {
				ui.Show(liveBool(func() bool { return a.threadOpen(d) }), func() { a.threadMessages(d) })
			})
		})
	})
}

// diffNote draws something under a line of the diff. The viewer gives it a
// fixed room, so it says how much it needs once it has been laid out.
func (a *app) diffNote(id string, draw func()) {
	window := ui.Current()
	content := ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Padding(6, 14, 8, 10), s.MaxWidth(hostingColumnWidth))
	content.Draw(safeDraw(func(_ *ui.Painter, r ui.Rect) {
		cr := &a.changeRequests
		if before := cr.threadHeights[id]; r.H <= 0 || before-r.H < 0.75 && r.H-before < 0.75 {
			return
		}
		if cr.threadHeights == nil {
			cr.threadHeights = map[string]float32{}
		}
		cr.threadHeights[id] = r.H
		window.After(0, safeEvent0(a.placeLineCommentBox))
	}))
	content.Children(draw)
}

// diffNoteCard is the frame of what is drawn under a line.
func diffNoteCard(border s.Color, head, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(border), s.Overflow(s.Clip), s.Background(s.Palette.Background),
		hostingRadius()).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center), s.Padding(5, 8, 5, 10), s.MinHeight(34), s.Background(s.Palette.Surface)).Children(head)
		body()
	})
}

func (a *app) flipThread(id string) {
	if a.changeRequests.threadFlip == nil {
		a.changeRequests.threadFlip = map[string]bool{}
	}
	a.changeRequests.threadFlip[id] = !a.changeRequests.threadFlip[id]
}

// waitingThreads are the open discussions of the request's diff, in the order
// of its files and their lines.
func waitingThreads(detail *forge.Detail) []forge.Discussion {
	if detail == nil {
		return nil
	}
	var waiting []forge.Discussion
	for _, file := range detail.Files {
		threads := slices.DeleteFunc(fileThreads(detail, file), func(d forge.Discussion) bool { return !openThread(d) })
		slices.SortStableFunc(threads, func(x, y forge.Discussion) int { return x.Line - y.Line })
		waiting = append(waiting, threads...)
	}
	return waiting
}

// stepThread goes to the next open discussion, or the one before, in whichever
// file it is.
func (a *app) stepThread(step int) {
	cr := &a.changeRequests
	waiting := waitingThreads(cr.detail)
	if len(waiting) == 0 {
		return
	}
	at := slices.IndexFunc(waiting, func(d forge.Discussion) bool { return d.ID == cr.threadAt })
	if at >= 0 {
		at = (at + step + len(waiting)) % len(waiting)
	} else {
		// From the file on screen onwards.
		_, chosen := a.requestChosenFile(*cr.detail)
		order := map[string]int{}
		for i, file := range cr.detail.Files {
			order[file.Path] = i
			if file.PreviousPath != "" {
				order[file.PreviousPath] = i
			}
		}
		at = max(slices.IndexFunc(waiting, func(d forge.Discussion) bool { return order[d.Path] >= chosen }), 0)
		if step < 0 {
			at = (at - 1 + len(waiting)) % len(waiting)
		}
	}
	next := waiting[at]
	cr.threadAt, cr.threadReveal = next.ID, next.ID
	if !a.threadOpen(next) {
		a.flipThread(next.ID)
	}
	for _, file := range cr.detail.Files {
		if file.Path == next.Path || next.OldSide && file.PreviousPath == next.Path {
			cr.expandedFile = file.Path
			break
		}
	}
	a.placeLineCommentBox()
}

// showRequestChanges turns to the changes of the chosen request, at a file.
func (a *app) showRequestChanges(path string) {
	cr := &a.changeRequests
	if !a.requestPartVisible(requestPartChanges) {
		a.setRequestPartVisible(requestPartChanges, true)
	}
	cr.tab = 1
	if a.requestPartVisible(requestPartCommits) {
		cr.tab = 2
	}
	cr.expandedFile = path
}

// showThreadInChanges goes from a discussion to the line it is about.
func (a *app) showThreadInChanges(d forge.Discussion) {
	cr := &a.changeRequests
	if cr.detail == nil {
		return
	}
	for _, file := range cr.detail.Files {
		if file.Path == d.Path || file.PreviousPath == d.Path {
			a.showRequestChanges(file.Path)
			cr.threadAt, cr.threadReveal = d.ID, d.ID
			a.placeLineCommentBox()
			return
		}
	}
}

// requestPlace is a line of a file in the request's diff.
type requestPlace struct {
	side editor.DiffSide
	at   diffLineNumbers
}

// revealThread scrolls the viewer to the discussion or the line asked for.
func (a *app) revealThread(state *editor.DiffState, element ui.Element) {
	cr := &a.changeRequests
	if cr.detail == nil || cr.diffLines.state != state || state.ViewportHeight() <= 0 {
		return
	}
	scroll := func(side editor.DiffSide, line int) {
		leaveDiffScrolled(state)
		state.SetScrollY(max(state.LineTop(side, line)-state.ViewportHeight()/3, 0))
		element.Repaint()
	}
	if place := cr.lineReveal; place != nil {
		if line := slices.Index(cr.diffLines.sides[place.side], place.at); line >= 0 {
			cr.lineReveal = nil
			scroll(place.side, line)
		}
		return
	}
	if cr.threadReveal == "" {
		return
	}
	id := cr.threadReveal
	at := slices.IndexFunc(cr.detail.Discussions, func(d forge.Discussion) bool { return d.ID == id })
	if at < 0 {
		cr.threadReveal = ""
		return
	}
	side, line, ok := cr.diffLines.lineOf(cr.detail.Discussions[at])
	if !ok {
		// Its file is still to come, or its line is not shown.
		return
	}
	cr.threadReveal = ""
	scroll(side, line)
}

// threadStepper says how many discussions are open, with the way to each.
func (a *app) threadStepper() {
	ui.DynamicOn(live(func() int { return len(waitingThreads(a.changeRequests.detail)) }), func(waiting int) {
		if waiting == 0 {
			return
		}
		ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Icon(issueCommentIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Warning))
			at := func() (int, int) {
				threads := waitingThreads(a.changeRequests.detail)
				return slices.IndexFunc(threads, func(d forge.Discussion) bool { return d.ID == a.changeRequests.threadAt }), len(threads)
			}
			ui.Text(live(func() string {
				if at, count := at(); at >= 0 {
					return fmt.Sprintf("%d/%d", at+1, count)
				}
				return fmt.Sprint(waiting)
			})).Style(smallText(1), s.SingleLine(true), s.Padding(0, 4)).Tooltip(live(func() string {
				if at, count := at(); at >= 0 {
					return trf("%d of %d unresolved", at+1, count)
				}
				return trf("%d unresolved", waiting)
			}))
			iconButton("Previous unresolved discussion", "Previous unresolved discussion", chevronUpIcon, nil, func() { a.stepThread(-1) })
			iconButton("Next unresolved discussion", "Next unresolved discussion", chevronDownIcon, nil, func() { a.stepThread(1) })
		})
	})
}

// compactMergeStatus is the merge card in a few words.
func (a *app) compactMergeStatus(item forge.ChangeRequest) {
	if item.State != forge.StateOpen || !a.requestCardShown(item) {
		return
	}
	if a.requestCardReading() {
		ui.Spinner().Style(s.TextColor(s.Palette.Accent)).Label(tr("Working"))
		return
	}
	blockers, checking := a.mergeBlockers(item)
	_, canMerge := a.requestOffer(forge.ActionMerge)
	switch {
	case len(blockers) > 0:
		reasons := make([]string, len(blockers))
		for i, blocker := range blockers {
			reasons[i] = blocker.text
		}
		ui.Row().Style(s.NoShrink(true)).Tooltip(strings.Join(reasons, "\n")).Children(func() {
			pill(tr("Merge blocked"), s.Palette.Danger, nil)
		})
	case checking:
		ui.Spinner().Style(s.TextColor(s.Palette.Accent)).Label(tr(forge.BlockedChecking)).Tooltip(tr(forge.BlockedChecking))
	case canMerge:
		pill(tr("Ready to merge"), s.Palette.Success, nil)
		navPrimaryButton(tr("Merge…")).Style(s.Height(iconButtonHeight), s.Padding(0, 10), smallText(1)).
			Disabled(liveBool(func() bool { return a.changeRequests.mutationBusy })).
			OnClick(handler(func() { a.confirmMergeRequest(item) }))
	}
}

// nameThenFolder writes a path with its name first and the folder, which is
// what is cut where there is no room, after it.
func nameThenFolder(path string, look s.Attr) ui.Element {
	folder, name := "", path
	if slash := strings.LastIndexByte(path, '/'); slash >= 0 {
		folder, name = path[:slash], path[slash+1:]
	}
	return ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
		ui.Text(name).Style(look, s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
		if folder != "" {
			ui.Text(folder).Style(s.SingleLine(true), s.Ellipsis("…"), s.Width(0), s.Grow(1), smallText(2), s.TextColor(s.Palette.TextMuted))
		}
	})
}

// requestFileRow is one row of the changed files: a folder, or a file with its
// open discussions and what changed in it.
func (a *app) requestFileRow(detail forge.Detail, item forge.ChangeRequest, tree fileTreeRow, guides treeGuideSource, row ui.ListRow, services uiServices) {
	cr := &a.changeRequests
	if tree.isDirectory() {
		directory := a.fileTreeDirectoryRow(fileTreeRequestScope, tree, false, foldOnly)
		noContextMenu(directory)
		guides.decorate(directory, tree, row)
		return
	}
	entry := detail.Files[tree.source]
	button := navButtonBase().Label(entry.Path).Tooltip(entry.Path).Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center),
		s.Padding(6, 8, 6, float32(8+treeIndentStep*tree.depth)),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }),
		restyled(func(*ui.Theme) s.Attr {
			if _, chosen := a.requestChosenFile(detail); chosen == tree.source {
				return s.Background(s.Palette.Accent.Alpha(0.16))
			}
			return s.Attr{}
		}))
	guides.decorate(button, tree, row)
	button.OnClick(handler(func() { cr.expandedFile = entry.Path }))
	button.PopoverMenu(safeEvent(func(m *ui.Menu) { a.requestFileMenu(m, services, item, entry) }))
	button.Children(func() {
		fileTypeMark(entry.Path, 13, nil)
		nameThenFolder(tree.name, s.Of())
		ui.DynamicOn(live(func() [2]int {
			threads := fileThreads(cr.detail, entry)
			waiting := 0
			for _, d := range threads {
				if openThread(d) {
					waiting++
				}
			}
			return [2]int{len(threads), waiting}
		}), func(count [2]int) {
			if count[0] == 0 {
				return
			}
			color := s.Palette.TextMuted
			if count[1] > 0 {
				color = s.Palette.Warning
			}
			ui.Row().Style(s.Gap(3), s.Align(s.Center), s.NoShrink(true)).Tooltip(trf("%d discussions, %d unresolved", count[0], count[1])).Children(func() {
				ui.Icon(issueCommentIcon).Style(s.FontSize(12), s.TextColor(color))
				ui.Text(fmt.Sprint(count[0])).Style(smallText(2), s.TextColor(color))
			})
		})
		if entry.Additions > 0 {
			ui.Text(fmt.Sprintf("+%d", entry.Additions)).Style(s.TextColor(s.Palette.Success), smallText(2), s.NoShrink(true))
		}
		if entry.Deletions > 0 {
			ui.Text(fmt.Sprintf("−%d", entry.Deletions)).Style(s.TextColor(s.Palette.Danger), smallText(2), s.NoShrink(true))
		}
		statusSlot(fileStatusInitial(entry.Status), s.TextColor(requestFileStatusColor(entry.Status)))
	})
}
