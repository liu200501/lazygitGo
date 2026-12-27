package app

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The panes of a terminal tab: each has a header with its name, a handle to
// drag it elsewhere, and its own actions, which show under the pointer. The
// design follows herdr (https://github.com/herdrdev/herdr).

// terminalGroupDrag is a tab being dragged along the strip.
type terminalGroupDrag struct{ group uint64 }

// paneDrop is what a drop on a pane does.
type paneDrop uint8

const (
	dropNone paneDrop = iota
	dropSwap
	dropLeft
	dropRight
	dropAbove
	dropBelow
)

// paneDropEdge is how much of a pane, from each edge, makes room beside it. In
// the middle the two change places.
const paneDropEdge = 0.28

func paneDropAt(at ui.Point, pane ui.Rect) paneDrop {
	if pane.W <= 0 || pane.H <= 0 {
		return dropSwap
	}
	x, y := (at.X-pane.X)/pane.W, (at.Y-pane.Y)/pane.H
	drop, nearest := dropSwap, float32(paneDropEdge)
	for _, edge := range [...]struct {
		drop paneDrop
		away float32
	}{{dropLeft, x}, {dropRight, 1 - x}, {dropAbove, y}, {dropBelow, 1 - y}} {
		if edge.away < nearest {
			drop, nearest = edge.drop, edge.away
		}
	}
	return drop
}

// place puts a shell at a side of another's leaf.
func (n *terminalLayoutNode) place(id, target uint64, drop paneDrop) bool {
	if n == nil {
		return false
	}
	if n.sessionID == 0 {
		return n.first.place(id, target, drop) || n.second.place(id, target, drop)
	}
	if !n.split(target, id, drop == dropAbove || drop == dropBelow) {
		return false
	}
	if drop == dropLeft || drop == dropAbove {
		n.first, n.second = n.second, n.first
	}
	return true
}

// arrangeTerminalSessions puts the shells in the order of the tabs given, and
// of the panes in each.
func (a *app) arrangeTerminalSessions(groups []uint64) {
	active := uint64(0)
	if session := a.activeTerminal(); session != nil {
		active = session.id
	}
	left := slices.Clone(a.term.sessions)
	sorted := make([]terminalSessionState, 0, len(left))
	take := func(match func(terminalSessionState) bool) {
		left = slices.DeleteFunc(left, func(session terminalSessionState) bool {
			if match(session) {
				sorted = append(sorted, session)
				return true
			}
			return false
		})
	}
	for _, group := range groups {
		for _, pane := range a.term.layouts[group].rects(0, 0, 1, 1) {
			take(func(session terminalSessionState) bool { return session.id == pane.leaf.sessionID })
		}
		take(func(session terminalSessionState) bool { return session.groupID == group })
	}
	a.term.sessions = append(sorted, left...)
	if index, _ := a.terminalSessionByID(active); index >= 0 {
		a.term.active = index
	}
}

// movedTerminal ends a move: the shell is in front, with the keyboard.
func (a *app) movedTerminal(id, group uint64) {
	a.term.active, _ = a.terminalSessionByID(id)
	a.term.layout = a.term.layouts[group]
	a.term.zoomed = 0
	a.storeTerminalLayout()
	a.saveKeptTerminals()
	a.focusPane(fmt.Sprintf("terminal-%d", id))
}

// moveTerminalPane puts a shell beside another one, which may be in another
// tab, or changes their places. The shells themselves run on.
func (a *app) moveTerminalPane(id, target uint64, drop paneDrop) {
	_, moved := a.terminalSessionByID(id)
	_, other := a.terminalSessionByID(target)
	if moved == nil || other == nil || id == target || drop == dropNone {
		return
	}
	a.storeTerminalLayout()
	from, to, groups := moved.groupID, other.groupID, a.terminalGroups()
	layout := a.term.layouts[to]
	if layout == nil {
		layout = &terminalLayoutNode{sessionID: target}
	}
	if drop == dropSwap {
		if from != to {
			return
		}
		var first, second *terminalLayoutNode
		for _, pane := range layout.rects(0, 0, 1, 1) {
			switch pane.leaf.sessionID {
			case id:
				first = pane.leaf
			case target:
				second = pane.leaf
			}
		}
		if first == nil || second == nil {
			return
		}
		first.sessionID, second.sessionID = target, id
	} else {
		if from == to {
			layout = removeTerminalLayout(layout, id)
		}
		if !layout.place(id, target, drop) {
			return
		}
		if from != to {
			a.leaveTerminalGroup(id, from)
			moved.groupID = to
		}
	}
	a.term.layouts[to] = layout
	a.arrangeTerminalSessions(groups)
	a.movedTerminal(id, to)
}

// leaveTerminalGroup takes a shell out of its tab, which goes with its last.
func (a *app) leaveTerminalGroup(id, group uint64) {
	layout := removeTerminalLayout(a.term.layouts[group], id)
	if a.term.activeSessions[group] == id {
		delete(a.term.activeSessions, group)
	}
	if layout == nil {
		delete(a.term.layouts, group)
		delete(a.term.activeSessions, group)
		delete(a.term.groupNames, group)
		return
	}
	a.term.layouts[group] = layout
}

// moveTerminalToTab puts a shell at the right of the one in front of a tab.
func (a *app) moveTerminalToTab(id, group uint64) {
	if session := a.terminalGroupSession(group); session != nil {
		if _, moved := a.terminalSessionByID(id); moved != nil && moved.groupID != group {
			a.moveTerminalPane(id, session.id, dropRight)
		}
	}
}

// moveTerminalToNewTab gives a pane of a split a tab of its own, at the end.
func (a *app) moveTerminalToNewTab(id uint64) {
	_, moved := a.terminalSessionByID(id)
	if moved == nil || a.terminalGroupSize(moved.groupID) < 2 {
		return
	}
	a.storeTerminalLayout()
	a.term.nextGroupID++
	group := a.term.nextGroupID
	groups := append(a.terminalGroups(), group)
	a.leaveTerminalGroup(id, moved.groupID)
	moved.groupID = group
	a.term.layouts[group] = &terminalLayoutNode{sessionID: id}
	a.arrangeTerminalSessions(groups)
	a.movedTerminal(id, group)
}

// moveTerminalGroup drags a tab to the place of another.
func (a *app) moveTerminalGroup(group, target uint64) {
	groups := a.terminalGroups()
	from, to := slices.Index(groups, group), slices.Index(groups, target)
	if from < 0 || to < 0 || from == to {
		return
	}
	a.storeTerminalLayout()
	groups = slices.Insert(slices.Delete(groups, from, from+1), to, group)
	a.arrangeTerminalSessions(groups)
	a.storeTerminalLayout()
	a.saveKeptTerminals()
}

// splitTerminalPane opens another shell beside or below this one.
func (a *app) splitTerminalPane(id uint64, below bool) {
	if index, _ := a.terminalSessionByID(id); index >= 0 {
		a.term.active = index
		a.splitTerminal(below)
	}
}

// zoomedTerminal is the pane that has its whole tab for now, 0 for none. Only
// the shell in front can.
func (a *app) zoomedTerminal() uint64 {
	active := a.activeTerminal()
	if active == nil || active.id == 0 || active.id != a.term.zoomed || a.terminalGroupSize(active.groupID) < 2 {
		return 0
	}
	return active.id
}

func (a *app) toggleTerminalZoom(id uint64) {
	index, _ := a.terminalSessionByID(id)
	if index < 0 {
		return
	}
	zoomed := a.zoomedTerminal() == id
	a.term.active = index
	a.term.zoomed = id
	if zoomed {
		a.term.zoomed = 0
	}
	a.focusPane(fmt.Sprintf("terminal-%d", id))
}

// terminalPaneDetail is what a pane's header says after the name: the title a
// program set, the folder, and the branch checked out there.
func (a *app) terminalPaneDetail(session *terminalSessionState) string {
	var parts []string
	folder := terminalFolder(session)
	title := terminalReportedTitle(session)
	if a.terminalKind(session).ID != "" {
		title = agentTitle(title)
	}
	title = titleWithoutFolder(title, folder)
	if title != "" && title != a.terminalPaneName(session) {
		parts = append(parts, title)
	}
	if folder != "" {
		parts = append(parts, folder)
	}
	if !a.term.free && !session.remote && folder == terminalDisplayDirectory(a.snapshot.Root) {
		if branch := a.currentBranchName(); branch != "" {
			parts = append(parts, branch)
		}
	}
	return strings.Join(parts, " · ")
}

// runOnDoubleClick runs fn on a double click, which the element's own click does
// not keep from it.
func runOnDoubleClick(el ui.Element, fn func()) {
	el.ObserveInput(safeEvent(func(event ui.InputEvent) {
		if event.Kind == ui.InputPointerDown && event.Button == 0 && event.Clicks == 2 {
			fn()
			redraw()
		}
	}))
}

// keyedTooltip is a tooltip with the keys that do the same.
func (a *app) keyedTooltip(text, id string) func() string {
	return func() string {
		trackUI()
		if len(a.keysOf(id)) == 0 {
			return tr(text)
		}
		return tr(text) + " (" + a.keyText(id, "") + ")"
	}
}

// terminalSessionHeader names one pane, and moves, splits, enlarges and closes
// it. Its handle and buttons show only while the pointer is on it, not on the
// shell below. roomy says that all of its buttons fit; its menu has them too.
func (a *app) terminalSessionHeader(id uint64, roomy func() bool) {
	hovered := ui.NewSignal(false)
	radius := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	closeSession := func() { a.requestCloseTerminalByID(id) }
	numbered := func(label string) string { return fmt.Sprintf("%s %d", tr(label), id) }
	text := func(of func(*terminalSessionState) string) func() string {
		return live(func() string {
			if _, session := a.terminalSessionByID(id); session != nil {
				return of(session)
			}
			return ""
		})
	}
	split := liveBool(func() bool {
		_, session := a.terminalSessionByID(id)
		return session != nil && a.terminalGroupSize(session.groupID) > 1
	})
	header := ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true), s.Width(s.Fill), s.Padding(0, 3)).
		Label(numbered("Select terminal")).Drag(terminalTabDrag{id: id}).
		OnHover(safeEvent(func(in bool) { hovered.Set(in) }))
	header.Children(func() {
		// The two sides share the room, which keeps the handle in the middle.
		name := navButtonBase().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Padding(2, 4), radius).
			Label(numbered("Focus terminal")).
			OnClick(handler(func() {
				index, _ := a.terminalSessionByID(id)
				if index < 0 {
					return
				}
				a.term.active = index
				// Put the keyboard back in this shell, not on the button, so
				// the app's shortcuts stay out of the way.
				if handle := a.keyboardHandles[fmt.Sprintf("terminal-%d", id)]; handle != nil {
					handle.Focus()
				}
			}))
		name.PopoverMenu(safeEvent(func(m *ui.Menu) { a.terminalSessionMenu(m, id) }))
		// The button takes the pointer for its middle click, so a press on it
		// would not reach the header's drag: it is a source itself.
		name.Drag(terminalTabDrag{id: id})
		runOnDoubleClick(name, func() { a.openTerminalRename(id) })
		name.Children(func() {
			a.terminalKindIcon(func() *terminalSessionState { _, session := a.terminalSessionByID(id); return session })
			ui.Text(text(a.terminalPaneName)).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Show(liveBool(func() bool { return a.zoomedTerminal() == id }), func() { a.terminalZoomBadge(id) })
			ui.Text(text(a.terminalPaneDetail)).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
		})
		handle := ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Width(30), s.Height(18), s.NoShrink(true), radius,
			s.Cursor(s.CursorGrab), s.Hover(s.Background(s.Palette.SurfaceHover)), s.Dynamic(func() s.Attr {
				if hovered.Get() {
					return s.Attr{}
				}
				return s.Opacity(0)
			})).Label(numbered("Move terminal")).Tooltip(tr("Drag to move this terminal")).Drag(terminalTabDrag{id: id})
		handle.Children(func() { ui.Icon(gripIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted)) })

		closers := []ui.Element{header, name}
		ui.Row().Style(s.Grow(1), s.Basis(0), s.Align(s.Center), s.Justify(s.End), s.Gap(2), s.Dynamic(func() s.Attr {
			if hovered.Get() {
				return s.Attr{}
			}
			return s.Opacity(0)
		})).Children(func() {
			noShell := func() bool {
				_, session := a.terminalSessionByID(id)
				return session == nil || session.pane == nil
			}
			ui.Show(roomy, func() {
				search := tabIconButton(numbered("Search terminal"), "Search terminal scrollback", searchIcon, 13, noShell, func() { a.openTerminalSearchByID(id) }).
					Tooltip(func() string { return tr("Search terminal scrollback") + " (" + terminalSearchChord() + ")" })
				right := tabIconButton(numbered("Split terminal right"), "", splitIcon, 14, noShell, func() { a.splitTerminalPane(id, false) }).
					Tooltip(a.keyedTooltip("Open another independent terminal to the right", "global/terminal-split-right"))
				below := tabIconButton(numbered("Split terminal below"), "", splitBelowIcon, 14, noShell, func() { a.splitTerminalPane(id, true) }).
					Tooltip(a.keyedTooltip("Open another independent terminal below", "global/terminal-split-below"))
				ui.Show(split, func() {
					ui.DynamicOn(live(func() bool { return a.zoomedTerminal() == id }), func(zoomed bool) {
						label, icon := "Maximize terminal", expandIcon
						if zoomed {
							label, icon = "Restore terminal size", shrinkIcon
						}
						tabIconButton(numbered(label), label, icon, 13, nil, func() { a.toggleTerminalZoom(id) })
					})
				})
				onMiddleClick(nil, closeSession, search, right, below)
			})
			closer := tabIconButton(numbered("Close terminal"), "Close terminal", closeIcon, 13, nil, closeSession)
			closers = append(closers, closer)
		})
		// At the end, where the tabs have it too.
		ui.Row().Style(s.Align(s.Center), s.NoShrink(true), s.Padding(0, 4, 0, 2)).Children(func() {
			agentDot(func() agentMark {
				return a.terminalMark(func(session *terminalSessionState) bool { return session.id == id })
			})
		})
		onMiddleClick(nil, closeSession, closers...)
	})
}

// terminalZoomBadge says that a pane hides the others of its tab, and brings
// them back.
func (a *app) terminalZoomBadge(id uint64) {
	label := live(func() string {
		if _, session := a.terminalSessionByID(id); session != nil {
			return trf("Zoomed · %d panes", a.terminalGroupSize(session.groupID))
		}
		return ""
	})
	navButtonBase().Style(s.Align(s.Center), s.Gap(5), s.Padding(2, 7), s.NoShrink(true), s.TextColor(s.Palette.Accent),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Background(s.Palette.Accent.Alpha(0.14)),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.26)))).
		Tooltip(a.keyedTooltip("Restore terminal size", "global/terminal-zoom")).
		OnClick(handler(func() { a.toggleTerminalZoom(id) })).Children(func() {
		ui.Icon(shrinkIcon).Style(s.FontSize(12))
		ui.Text(label).Style(smallText(1), s.SingleLine(true))
	})
}

// takeTerminalDrops makes a pane's card take other panes, and shows the part of
// it that the dragged one would have.
func (a *app) takeTerminalDrops(card ui.Element, id uint64) (shown func() paneDrop) {
	drop := ui.NewSignal(dropNone)
	card.OnDragMove(safeEvent2(func(dragged terminalTabDrag, at ui.Point) {
		if dragged.id != id {
			drop.Set(paneDropAt(at, card.Bounds()))
		}
	}))
	card.OnDragOver(safeEvent2(func(_ terminalTabDrag, over bool) {
		if !over {
			drop.Set(dropNone)
		}
	}))
	card.OnDrop(safeEvent2(func(dragged terminalTabDrag, at ui.Point) {
		drop.Set(dropNone)
		a.moveTerminalPane(dragged.id, id, paneDropAt(at, card.Bounds()))
		redraw()
	}))
	return drop.Get
}

// paneRoomyWidth is how wide a pane is that has room for all of its buttons.
const paneRoomyWidth = 260

func terminalDropView(shown func() paneDrop) {
	ui.Show(func() bool { return shown() != dropNone }, func() {
		half, whole := s.Percent(50), s.Percent(100)
		ui.Column().PassThrough(true).Label(tr("Move terminal here")).Style(s.Position(s.Absolute), s.ZIndex(3),
			s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent.Alpha(0.18)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }), s.Dynamic(func() s.Attr {
				switch shown() {
				case dropLeft:
					return s.Of(s.Left(0), s.Top(0), s.Width(half), s.Height(whole))
				case dropRight:
					return s.Of(s.Left(half), s.Top(0), s.Width(half), s.Height(whole))
				case dropAbove:
					return s.Of(s.Left(0), s.Top(0), s.Width(whole), s.Height(half))
				case dropBelow:
					return s.Of(s.Left(0), s.Top(half), s.Width(whole), s.Height(half))
				}
				return s.Of(s.Left(0), s.Top(0), s.Width(whole), s.Height(whole))
			})).Children(func() {
			ui.Text(tr("Move terminal here")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
		})
	})
}

// terminalGroupZoomed says the zoomed pane is in this tab.
func (a *app) terminalGroupZoomed(group uint64) bool {
	_, session := a.terminalSessionByID(a.term.zoomed)
	return a.term.zoomed != 0 && session != nil && session.groupID == group
}
