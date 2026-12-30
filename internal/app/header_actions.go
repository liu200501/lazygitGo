package app

import (
	"slices"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// headerAction is one button of a list's title row. A row too narrow for all of
// them puts some into its "⋯" menu, so none is ever out of reach.
type headerAction struct {
	// show, when set, reports whether the action exists at all.
	show func() bool
	// rank orders what stays as the row narrows: the lowest stays longest.
	rank int
	// keep holds an action on the row while it reports true: a mode that is on
	// keeps its way out in sight.
	keep func() bool
	// button draws the action on the row, and menu its entry in the "⋯" menu.
	button func()
	// menu adds the entry and returns it; icon is drawn beside it, the same
	// one the button has.
	menu func(*ui.Menu) *ui.MenuItem
	icon *ui.SVG
	// on, when set, reports whether a toggle is on. Its entry then shows a
	// check mark where its icon was: a checkable item would give the whole
	// menu a second empty column beside the icons.
	on func() bool
}

// headerActionsShown picks the actions that fit in room buttons. The others, and
// more's own entries, need one of those places for the "⋯" button.
func headerActionsShown(actions []headerAction, room int, more bool) (shown uint32, overflow bool) {
	var present []int
	for i, action := range actions {
		if action.show == nil || action.show() {
			present = append(present, i)
			shown |= 1 << i
		}
	}
	places := len(present)
	if more {
		places++
	}
	if room < 0 || places <= room {
		return shown, more
	}
	kept := func(i int) int {
		if actions[i].keep != nil && actions[i].keep() {
			return -1
		}
		return actions[i].rank
	}
	slices.SortStableFunc(present, func(x, y int) int { return kept(x) - kept(y) })
	shown = 0
	for _, i := range present[:max(0, min(len(present), room-1))] {
		shown |= 1 << i
	}
	return shown, true
}

// headerActions draws the buttons at the end of a title row, in the width the
// title leaves. more, when set, fills a "⋯" menu that the row always has, and
// last draws the button that is never put away, as the one that folds the pane.
func headerActions(actions []headerAction, more func(*ui.Menu), last func()) {
	// Basis 0: the row's width is what the title leaves, never what its own
	// buttons take, so measuring it cannot chase its own tail.
	row := ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center), s.Justify(s.End), s.Gap(iconButtonGap))
	if last != nil {
		row.Style(s.MinWidth(2*iconButtonWidth + iconButtonGap))
	}
	size := row.Size()
	type fit struct {
		shown    uint32
		overflow bool
	}
	fitted := func() fit {
		room := -1
		if width := size.Get().Width; width > 0 {
			room = int((width + iconButtonGap) / (iconButtonWidth + iconButtonGap))
			if last != nil {
				room--
			}
			room = max(0, room)
		}
		shown, overflow := headerActionsShown(actions, room, more != nil)
		return fit{shown, overflow}
	}
	row.Children(func() {
		for i, action := range actions {
			ui.Show(live(func() bool { return fitted().shown&(1<<i) != 0 }), action.button)
		}
		ui.Show(live(func() bool { return fitted().overflow }), func() {
			headerMoreButton(func(m *ui.Menu) {
				now, hidden := fitted(), false
				for i, action := range actions {
					if now.shown&(1<<i) == 0 && (action.show == nil || action.show()) && action.menu != nil {
						item := action.menu(m)
						if action.on != nil && action.on() {
							item.Icon(headerMenuIcon(menuCheckIcon))
						} else if action.icon != nil {
							item.Icon(headerMenuIcon(action.icon))
						}
						hidden = true
					}
				}
				if more != nil {
					if hidden {
						m.Separator()
					}
					more(m)
				}
			})
		})
		if last != nil {
			last()
		}
	})
}

func headerMoreButton(build func(*ui.Menu)) {
	more := navButtonBase().Label(tr("More actions")).Tooltip(tr("More actions")).
		Style(s.Padding(5), cockpitRadius(0), iconFrame(), classicBevel(true), iconButtonSize(), s.Hover(s.Background(s.Palette.SurfaceHover)))
	more.Children(func() { ui.Text("⋯").Style(s.FontSize(16), s.TextColor(s.Palette.Text)) })
	more.PopoverMenuButton(safeEvent(build))
	keepStopArrows(more)
}

// headerMenuIcons keeps each icon's menu image, made once.
var headerMenuIcons sync.Map // *ui.SVG to ui.MenuIcon

func headerMenuIcon(icon *ui.SVG) ui.MenuIcon {
	if made, ok := headerMenuIcons.Load(icon); ok {
		return made.(ui.MenuIcon)
	}
	made, err := mygo.NewMenuIconSVG(icon, true)
	if err != nil {
		return nil
	}
	headerMenuIcons.Store(icon, made)
	return made
}

// menuAction is the "⋯" entry of a button that does one thing.
func menuAction(label string, disabled func() bool, run func()) func(*ui.Menu) *ui.MenuItem {
	return func(m *ui.Menu) *ui.MenuItem {
		item := m.Item(tr(label)).Disabled(disabled != nil && disabled()).OnClick(handler(run))
		return item
	}
}

// menuToggle is the "⋯" entry of a button that stays pressed.
func menuToggle(label string, toggle func()) func(*ui.Menu) *ui.MenuItem {
	return func(m *ui.Menu) *ui.MenuItem {
		item := m.Item(tr(label)).OnClick(handler(toggle))
		return item
	}
}

// refreshAction is a list's refresh button.
func refreshAction(r listRefresh, rank int) headerAction {
	return headerAction{
		rank: rank, show: func() bool { return r.run != nil },
		button: func() { listRefreshButton(r) },
		menu:   menuAction(r.label, r.busy, r.run),
		icon:   refreshIcon,
	}
}

// buttonAction is a header button that does one thing.
func buttonAction(label, tooltip string, icon *ui.SVG, size, pad float32, rank int, disabled func() bool, run func()) headerAction {
	return headerAction{
		rank:   rank,
		button: func() { flatIconButton(label, tooltip, icon, size, pad, disabled, run) },
		menu:   menuAction(label, disabled, run),
		icon:   icon,
	}
}

// filterAction is a list's filter button, the last to leave its row.
func filterAction(tooltip string, active func() bool, open func()) headerAction {
	return headerAction{
		button: func() { commitFilterButton(tooltip, active, open) },
		menu:   menuToggle("Filter commits", open),
		icon:   filterIcon,
		on:     active,
	}
}

func (a *app) listFilterAction(state *listFilterState, spec listFilterSpec) headerAction {
	action := filterAction(spec.tooltip, func() bool { return state.applied.active() }, nil)
	action.button = func() { a.listFilterButton(state, spec) }
	action.menu = menuToggle("Filter commits", func() {
		state.draft = state.applied.clone()
		state.open = true
	})
	return action
}

// selectionAction turns a list's checkboxes on and off. While they are shown
// the button stays on the row.
func selectionAction(label string, rank int, on, busy func() bool, button func(), toggle func()) headerAction {
	return headerAction{
		rank: rank, keep: on, button: button,
		menu: func(m *ui.Menu) *ui.MenuItem {
			item := m.Item(tr(label)).Disabled(busy()).OnClick(handler(toggle))
			return item
		},
		icon: selectCommitsIcon,
		on:   on,
	}
}

func (a *app) commitSelectionAction(rank int) headerAction {
	return selectionAction("Select multiple commits", rank, a.commitSelecting,
		func() bool { return a.actionBusy }, a.commitSelectionModeButton, a.toggleCommitSelectionMode)
}

// paneHeader is the title row of a list pane: its icon and name, its actions,
// and the button that folds the pane, which last draws.
func paneHeader(icon *ui.SVG, title string, actions []headerAction, last func()) {
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.Icon(icon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
		ui.Text(tr(title)).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0))
		headerActions(actions, nil, last)
	})
}

func rowStyleAction(rank int, compact func() bool, toggle func()) headerAction {
	return headerAction{
		rank:   rank,
		button: func() { rowStyleButton(compact, toggle) },
		menu:   menuToggle("Compact rows", toggle),
		icon:   diffUnifiedIcon,
		on:     compact,
	}
}
