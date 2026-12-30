package app

import (
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Home's list of recent repositories. At rest a row is no more than its name,
// branch, path and time: its buttons take the place of the time under the
// pointer and on the chosen row, and the order, the view and the check boxes
// are in the menu beside the filter. The compact view has a line per
// repository, under the time it was last opened.

const (
	recentPanelPadding   float32 = 14
	recentHeadingGap     float32 = 8
	recentGroupRowHeight float32 = 30
	// recentEndWidth is a row's end, which holds its time or its buttons.
	recentEndWidth float32 = 96
	recentMarkSize float32 = 32
)

// recentRowHeight is how tall a row is in the view the list is in.
func (a *app) recentRowHeight() float32 {
	if a.recentCompact {
		return recentCompactRowHeight
	}
	return recentComfortableRowHeight
}

// The compact view's groups, as keys among those of the rows.
const recentGroupPrefix = "\x00group:"

var recentGroupLabels = map[string]string{
	"pinned": "Pinned", "today": "Today", "week": "This week", "earlier": "Earlier",
}

// recentGroup is the group of the compact view that r is listed under.
func recentGroup(r recentRepository, now time.Time) string {
	if r.Pinned {
		return "pinned"
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch opened := time.Unix(r.LastOpened, 0); {
	case !opened.Before(midnight):
		return "today"
	case !opened.Before(midnight.AddDate(0, 0, -6)):
		return "week"
	}
	return "earlier"
}

// recentGroupOf is the group key stands for, "" for the key of a row.
func recentGroupOf(key recentHistoryKey) string {
	group, ok := strings.CutPrefix(key.path, recentGroupPrefix)
	if !ok {
		return ""
	}
	return group
}

func recentGroupView(group string) {
	ui.Row().Style(s.Width(s.Fill), s.Height(recentGroupRowHeight), s.NoShrink(true), s.Align(s.End), s.Padding(0, 10, 5)).Children(func() {
		ui.Text(tr(recentGroupLabels[group])).Style(smallText(1), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
	})
}

// recentHeadingHeight is the title and the filter, which goes under the title
// in a narrow window.
func recentHeadingHeight(narrow bool) float32 {
	if narrow {
		return 2*recentSearchHeight + 8
	}
	return recentSearchHeight
}

// recentPlace is where the list goes on Home. The list lies over its place
// rather than in it, so that the page is laid out by the height the list has at
// rest (recentRestingHeights) and nothing above it moves as it gets longer.
func (a *app) recentPlace(split, showTime bool, at ...s.Attr) {
	ui.Box().Style(at...).Style(s.MinWidth(0), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0)).Children(func() {
			a.recentSectionView(split, showTime)
		})
	})
}

// recentSectionView is the list of recent repositories, as tall as its rows, up
// to the room of its place.
func (a *app) recentSectionView(split, showTime bool) {
	services := currentServices()
	narrow := !split && !showTime
	rowHeight := a.recentRowHeight()
	minRowsHeight := recentMinRowsHeight(rowHeight)
	panel := recordGroup(ui.Column().Key("workspace-recent")).Style(s.MinWidth(0),
		s.Padding(recentPanelPadding, 0, 0), s.Gap(recentHeadingGap),
		a.homeFill(homeBackdrop), cornerRadius(12), s.Overflow(s.Clip))
	tall := live(func() float32 { return a.recentBoxHeight(rowHeight, narrow) })
	panel.Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.Dynamic(func() s.Attr { return s.MaxHeight(tall()) }))
	// menuRow is the row whose menu is open: it stays lit, with its buttons,
	// while the pointer is in the menu.
	menuRow := ui.NewSignal(recentHistoryKey{})
	ui.Watch(ui.Current().PopoverMenuOpen, safeEvent2(func(open, _ bool) {
		if !open {
			menuRow.Set(recentHistoryKey{})
		}
	}))
	// colorRow is the row whose tab color is being chosen.
	colorRow := ui.NewSignal(recentHistoryKey{})
	panel.Children(func() {
		a.recentHeading(narrow)
		a.recentPickBar()
		const (
			rows = iota
			nothing
			pending
		)
		ui.DynamicOn(live(func() int {
			a.syncRecent()
			switch {
			case a.recentPending():
				return pending
			case len(a.visibleRecent) == 0 && !a.hasRecentMore():
				return nothing
			}
			return rows
		}), func(shows int) {
			switch shows {
			case pending:
				a.recentPlaceholder(rowHeight, a.recentLeastRowsHeight(rowHeight))
				return
			case nothing:
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(minRowsHeight),
					s.Align(s.Center), s.Justify(s.Center), s.Gap(7), s.Padding(16)).Children(func() {
					ui.Icon(searchIcon).Style(s.FontSize(20), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("No folders match your search")).Style(s.FontWeight(s.Bold))
					ui.Text(tr("Try a different name or path.")).Style(s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			list := ui.ScrollView().Label(tr("Recent repositories")).KeepScrollbars(true).
				Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.Dynamic(func() s.Attr {
					trackUI()
					return s.MinHeight(a.recentLeastRowsHeight(rowHeight))
				}))
			// The chosen row is the list's one stop; for the arrows it
			// stands for the whole list (recentRowView).
			ui.AfterFrame(safeEvent0(func() { a.homeListRect = list.Bounds() }))
			list.Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(recentRowGap), s.Padding(recentListPadding)).Children(func() {
					ui.For(live(a.recentRowKeys), func(key recentHistoryKey) recentHistoryKey { return key }, func(key recentHistoryKey) {
						if key == recentMoreKey {
							a.recentMoreRow()
							return
						}
						if group := recentGroupOf(key); group != "" {
							recentGroupView(group)
							return
						}
						a.recentRowView(key, list, rowHeight, menuRow, colorRow, services)
					})
				})
			})
		})
	})
}

// recentSkeletonAfter is how long the list may take before its place shows that
// it is being read. A shorter wait needs no notice.
const recentSkeletonAfter = 300 * time.Millisecond

// recentSkeletonStart is the start that gives the shared placeholders, which
// have a delay of their own, recentSkeletonAfter instead.
func recentSkeletonStart(started time.Time) time.Time {
	return started.Add(recentSkeletonAfter - openingSkeletonDelay)
}

// recentPending says the list's saved cards are known and still being checked,
// with none to show yet: the list keeps its place, so nothing moves later.
func (a *app) recentPending() bool {
	return a.historyLoading && len(a.recentStored) > 0 && len(a.recentRepositories) == 0
}

// recentPlaceholder stands for the rows while the list is read.
func (a *app) recentPlaceholder(rowHeight, minHeight float32) {
	ui.Box().Label(tr("Loading…")).Style(s.Width(s.Fill), s.Grow(1), s.Basis(0), s.MinHeight(minHeight)).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
		c, ok := newSkeletonCanvas(p, r, recentSkeletonStart(a.historyStarted), 10+recentListPadding, recentListPadding)
		if !ok {
			return
		}
		mark := min(recentMarkSize, rowHeight-12)
		for i := 0; ; i++ {
			top := float32(i) * (rowHeight + recentRowGap)
			if top+rowHeight > c.h+1 {
				return
			}
			middle, name := top+rowHeight/2, 220*skeletonFractions[i%len(skeletonFractions)]
			c.fill(0, middle-mark/2, mark, mark, 8, c.muted.Alpha(.14))
			if rowHeight < recentComfortableRowHeight {
				c.block(mark+12, middle-5, name, 10)
				continue
			}
			c.block(mark+12, middle-14, name, 11)
			c.block(mark+12, middle+5, name*1.3, 9)
		}
	}))
}

// recentHeading is the title, how many repositories are listed, the filter and
// the list's options.
func (a *app) recentHeading(narrow bool) {
	heading := ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Gap(8), s.Padding(0, recentPanelPadding, 0, 16))
	if narrow {
		heading.Style(s.Direction(s.Vertical), s.Align(s.Stretch))
	}
	heading.Children(func() {
		name := ui.Row().Style(s.Align(s.Center), s.Gap(8), s.MinWidth(0), s.Height(recentSearchHeight))
		if !narrow {
			name.Style(s.Grow(1))
		}
		name.Children(func() {
			ui.Text(tr("Recent repositories")).Style(s.FontSize(17), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0))
			count := func() int { a.syncRecent(); return len(a.visibleRecent) }
			ui.Text(live(func() string {
				if a.recentPending() {
					return ""
				}
				return strconv.Itoa(count())
			})).Style(smallText(1), s.NoShrink(true), s.TextColor(s.Palette.TextMuted)).
				Label(live(func() string {
					if n := count(); n != 1 {
						return trf("%d folders", n)
					}
					return trf("%d folder", 1)
				}))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
			filter := searchField(bind(&a.recentFilter))
			filter.Label(tr("Search recent folders"))
			filter.Placeholder(tr("Filter by name or path"))
			filter.OnSubmit(handler(func() {
				a.syncRecent()
				if a.selectedRecent >= 0 {
					a.openRecent(a.recentRepositories[a.selectedRecent].Path)
				}
			}))
			// The frame, radius and sunken edge follow the theme, like the folder path field.
			filter.Style(s.Width(180), s.Height(recentSearchHeight),
				themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize - 1) }), cornerRadius(8), s.Background(s.Transparent),
				s.BorderWidth(1), themed(func(t *ui.Theme) s.Attr { return s.BorderColor(t.Border) }), classicBevel(false))
			if narrow {
				filter.Style(s.Grow(1), s.MinWidth(0))
			}
			// Down chooses among the matching repositories, as it always
			// has; Up leaves the filter for the header's buttons.
			field := recordedInput(filter.Element)
			a.onElementShortcut(field, 0, ui.KeyUp, shortcut("home/filter-up", "Up", tr("Move up out of the filter")), func() {
				a.moveFromStop(field, 0, -1)
			})
			options := navButtonBase().Label(tr("List options")).Tooltip(tr("Change the view, the order, or select multiple folders"))
			options.Style(s.Width(iconButtonWidth), s.Height(iconButtonHeight), s.NoShrink(true), s.Padding(0), s.Align(s.Center), s.Justify(s.Center),
				s.BorderWidth(0), cornerRadius(6), s.Background(s.Transparent),
				themed(func(t *ui.Theme) s.Attr { return s.Hover(s.Background(t.SurfaceHover)) }))
			options.Children(func() { ui.Icon(moreIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted)) })
			options.PopoverMenuButton(safeEvent(a.recentOptionsMenu), ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}})
			keepStopArrows(options)
		})
	})
}

// recentOptionsMenu is how the list looks, its order and its check boxes.
func (a *app) recentOptionsMenu(m *ui.Menu) {
	choice := func(label string, on bool, run func()) {
		m.Item(tr(label)).Checked(on).OnClick(handler(func() { run(); redraw() }))
	}
	choice("Comfortable view", !a.recentCompact, func() { a.recentCompact = false })
	choice("Compact view", a.recentCompact, func() { a.recentCompact = true })
	m.Separator()
	choice("Sort by last opened", !a.recentSortByName, func() { a.setRecentSort(false) })
	choice("Sort by name", a.recentSortByName, func() { a.setRecentSort(true) })
	choice("Reverse order", a.recentSortReversed, func() { a.recentSortReversed = !a.recentSortReversed })
	m.Separator()
	choice("Select multiple folders", a.recentMulti, a.toggleRecentMulti)
}

// setRecentSort orders the list by name, from A to Z, or by time, with the
// newest first.
func (a *app) setRecentSort(byName bool) {
	if a.recentSortByName != byName {
		a.recentSortByName, a.recentSortReversed = byName, false
	}
}

// toggleRecentMulti shows the check boxes or puts them away, with none checked.
func (a *app) toggleRecentMulti() {
	a.recentMulti = !a.recentMulti
	a.recentPicked = nil
}

func (a *app) recentRowView(key recentHistoryKey, list ui.Element, height float32, menuRow, colorRow *ui.Signal[recentHistoryKey], services uiServices) {
	window := ui.Current()
	repository := func() recentRepository {
		if i := a.recentIndex(key); i >= 0 {
			return a.recentRepositories[i]
		}
		return recentRepository{Path: key.path, EditorOnly: key.editorOnly}
	}
	selected := func() bool {
		a.syncRecent()
		return a.selectedRecent >= 0 && a.selectedRecent == a.recentIndex(key)
	}
	// The list always has a chosen row, which stays unmarked until the keyboard
	// or the filter, whose Enter opens it, has a use for it.
	marked := func() bool { return (a.recentMarked || a.recentFilter != "") && selected() }
	active := func() bool {
		trees := &a.homeWorktrees
		return marked() || menuRow.Get() == key || colorRow.Get() == key || trees.dropdown && trees.menuOpen && trees.source == key.path
	}
	row := ui.Row().Group().Focusable().Role(ui.RoleButton).Label(trf("Open %s", key.path)).FocusRing(true).
		AccessSelected(live(selected))
	row.Style(s.Width(s.Fill), s.Height(height), s.NoShrink(true), s.Align(s.Center), s.Padding(0, 10), s.Gap(12),
		s.BorderWidth(0), cornerRadius(8), s.Overflow(s.Clip),
		restyled(func(t *ui.Theme) s.Attr {
			// Washes, so that they show as well where the panel is clear.
			if active() {
				if spaceTheme(t) {
					return s.Background(a.homeMarkedRow(t, spaceSelection(t)))
				}
				return s.Background(t.Accent.Alpha(0.2))
			}
			lit := s.Background(t.Text.Alpha(0.08))
			return s.Of(s.Background(s.Transparent), s.Hover(lit), s.FocusWithin(lit))
		}))
	// The list is one stop: the chosen repository. Up and Down choose
	// another; Right goes on to its actions, Left back to the page's left side.
	recordedInput(row)
	skipStop(row, func() bool { return !selected() })
	stopArea(row, list)
	var first ui.Element
	own := func() bool { return selected() && row.Focused() }
	a.onKeyShortcut(row, 0, ui.KeyUp, shortcut("home/recent-up", "Up", tr("Choose the repository above")), own,
		func() { a.moveRecentSelectionFrom(-1, true) })
	a.onKeyShortcut(row, 0, ui.KeyDown, shortcut("home/recent-down", "Down", tr("Choose the repository below")), own,
		func() { a.moveRecentSelectionFrom(1, true) })
	a.onKeyShortcut(row, 0, ui.KeyRight, shortcut("home/recent-actions", "Right", tr("Move to the repository's actions")), own,
		func() { a.focusStop(first) })
	a.onKeyShortcut(row, 0, ui.KeyLeft, shortcut("home/recent-left", "Left", tr("Move to the left side of the page")), own,
		func() { a.moveFromStop(row, -1, 0) })
	ui.Watch(live(selected), func(chosen, _ bool) {
		if chosen {
			a.homeRowStop = row
		}
	})
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if !a.revealRecent || !selected() {
			return
		}
		a.revealRecent = false
		row.ScrollIntoView(ui.ScrollIntoViewOptions{})
		if !window.FocusTakesText() {
			row.Focus()
		}
	})
	row.OnClick(handler(func() {
		if i := a.recentIndex(key); i >= 0 {
			a.selectedRecent = i
		}
		// Choosing folders to remove, a click checks the row instead of opening it.
		if a.recentMulti {
			a.toggleRecentPicked(key)
			return
		}
		a.openRecent(key.path)
	}))
	menu := func(m *ui.Menu) {
		menuRow.Set(key)
		a.recentRowMenu(m, repository(), func() { colorRow.Set(key) }, services)
	}
	row.PopoverMenu(safeEvent(menu))
	// The palette hangs from the row, whose content is made again as its color
	// changes under the custom one's picker.
	coloring := bindFunc(func() bool { return colorRow.Get() == key }, func(on bool) {
		if !on && colorRow.Peek() == key {
			colorRow.Set(recentHistoryKey{})
		}
	})
	ui.Popover(row, coloring, func(panel ui.Element) {
		panel.Children(func() {
			tabColorPalette(repository().TabColor, func(hex string) { a.rememberTabColor(key.path, hex) },
				func() { a.forgetTabColor(key.path) }, func() { colorRow.Set(recentHistoryKey{}) })
		})
	}, ui.Placement{Align: s.End})
	row.Children(func() {
		ui.DynamicOn(live(repository), func(repo recentRepository) {
			ui.Show(live(func() bool { return a.recentMulti }), func() {
				// As wide as the mark it stands in for, so that the names stay put.
				box := ui.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center))
				if !a.recentCompact {
					box.Style(s.Width(recentMarkSize))
				}
				box.Children(func() {
					ui.Checkbox(bindFunc(func() bool { return a.recentPicked[key] }, func(on bool) {
						if a.recentPicked[key] != on {
							a.toggleRecentPicked(key)
						}
					}), "").Label(trf("Select %s", key.path))
				})
			}, func() { a.recentMark(repo) })
			a.recentRowIdentity(repo)
			ui.Box().Style(s.Width(recentEndWidth), s.Height(30), s.NoShrink(true), s.Position(s.Relative)).Children(func() {
				ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.End),
					recentShownAtRest(active)).Children(func() {
					ui.Text(live(func() string { return relTime(repo.LastOpened) })).Style(s.SingleLine(true), smallText(1), s.TextColor(s.Palette.TextMuted))
				})
				ui.Row().Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Bottom(0), s.Align(s.Center),
					recentShownInUse(active)).Children(func() {
					first = a.recentRowActions(repo, row, selected, menu)
				})
			})
		})
	})
}

// recentShownAtRest and recentShownInUse trade a row's time for its buttons
// while the pointer or the focus is on the row, or it is active.
func recentShownAtRest(active func() bool) s.Attr { return recentSwap(active, 1, 0) }
func recentShownInUse(active func() bool) s.Attr  { return recentSwap(active, 0, 1) }

func recentSwap(active func() bool, rest, use float32) s.Attr {
	on := liveBool(active)
	return s.Dynamic(func() s.Attr {
		if on() {
			return s.Opacity(use)
		}
		return s.Of(s.Opacity(rest), s.GroupHover(s.Opacity(use)), s.GroupFocusWithin(s.Opacity(use)))
	})
}

// recentMarkColors are a mark's face and its letter: the color of the
// repository's tab, or for all without one the theme's accent, as a tint. A
// folder that is gone or has no repository is gray.
func recentMarkColors(t *ui.Theme, tabColor string, gray bool) (face, ink s.Color) {
	if gray {
		return t.TextMuted.Alpha(0.2), t.TextMuted
	}
	chosen, ok := parseCustomAccent(tabColor)
	if !ok {
		return t.Accent.Alpha(0.18), t.Accent
	}
	// White reads on all but the lightest colors.
	if colorBrightness(chosen) > 0.32 {
		return chosen, s.Hex("#1b1f24")
	}
	return chosen, s.Hex("#ffffff")
}

// recentMark is the first letter of a repository on its color, or a dot of it
// in the compact view.
func (a *app) recentMark(repo recentRepository) {
	_, remote := canonicalRemoteReference(repo.Path)
	gray := func() bool { return repo.EditorOnly || !remote && a.recentFolderGone(repo.Path) }
	if a.recentCompact {
		ui.Box().Style(s.Width(8), s.Height(8), s.NoShrink(true), cornerRadius(4), restyled(func(t *ui.Theme) s.Attr {
			face, ink := recentMarkColors(t, repo.TabColor, gray())
			if face.A < 255 {
				face = ink // a tint is too faint for a dot
			}
			return s.Background(face)
		}))
		return
	}
	letter, _ := utf8.DecodeRuneInString(strings.TrimLeft(repo.displayName(), "._-~ "))
	if letter == utf8.RuneError {
		letter = '•'
	}
	ui.Row().Style(s.Width(recentMarkSize), s.Height(recentMarkSize), s.NoShrink(true), cornerRadius(8), s.Align(s.Center), s.Justify(s.Center),
		restyled(func(t *ui.Theme) s.Attr {
			face, ink := recentMarkColors(t, repo.TabColor, gray())
			return s.Of(s.Background(face), s.TextColor(ink))
		})).Children(func() {
		ui.Text(string(unicode.ToUpper(letter))).Style(s.FontSize(14), s.FontWeight(s.Bold))
	})
}

// recentRowIdentity is a row's name and branch, over its path but in the
// compact view, where the name's tooltip has it.
func (a *app) recentRowIdentity(repo recentRepository) {
	_, remote := canonicalRemoteReference(repo.Path)
	gone := liveBool(func() bool { return !remote && a.recentFolderGone(repo.Path) })
	ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(1)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(10), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
				ui.Text(repo.displayName()).Style(s.FontSize(14), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0),
					restyled(func(t *ui.Theme) s.Attr {
						if gone() {
							return s.TextColor(t.TextMuted)
						}
						return s.TextColor(t.Text)
					})).Tooltip(repo.Path)
				// The compact view lists the pinned ones under their own title,
				// but for an order without titles.
				if repo.Pinned {
					ui.Show(liveBool(func() bool { return !a.recentGrouped() || repo.InMore }), func() {
						ui.Icon(pinIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.NoShrink(true)).
							Label(tr("Pinned")).Tooltip(tr("Pinned to the top"))
					})
				}
			})
			ui.Show(gone, func() {
				ui.Text(tr("Folder not found")).Style(smallText(1), s.SingleLine(true), s.NoShrink(true), s.TextColor(s.Palette.Danger)).
					Tooltip(tr("This folder no longer exists on disk"))
			}, func() { recentBranch(repo, remote) })
		})
		if !a.recentCompact {
			ui.Text(repo.Path).Style(smallText(1), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Tooltip(repo.Path)
		}
	})
}

// recentBranch is the branch a repository is on, in small gray type. Its icon
// tells a remote one and a linked worktree apart, and its tooltip says which
// repository a worktree is of.
func recentBranch(repo recentRepository, remote bool) {
	note := func(icon *ui.SVG, text, label, tooltip string) {
		row := ui.Row().Style(s.Align(s.Center), s.Gap(4), s.MinWidth(0), s.MaxWidth(300)).Label(label).Tooltip(tooltip)
		row.Children(func() {
			ui.Icon(icon).Style(s.FontSize(12), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
			ui.Text(text).Style(smallText(1), s.SingleLine(true), s.MinWidth(0), s.TextColor(s.Palette.TextMuted))
		})
	}
	branch := strings.TrimSpace(repo.Branch)
	if branch == "(no branch)" || repo.EditorOnly {
		branch = ""
	}
	switch {
	case repo.Worktree && !repo.EditorOnly:
		if branch == "" {
			branch = strings.TrimSpace(repo.WorktreeName)
		}
		label := tr("Worktree")
		if branch == "" {
			branch = label
		} else {
			label += " · " + branch
		}
		tooltip := label
		if remote {
			tooltip = tr("Remote") + " · " + tooltip
		}
		if owner := strings.TrimSpace(repo.RepositoryPath); owner != "" {
			tooltip += "\n" + tr("Main worktree") + ": " + owner
		}
		note(worktreesIcon, branch, label, tooltip)
	case remote && branch == "":
		note(remotesIcon, tr("Remote"), tr("Remote"), repo.Path)
	case remote:
		note(remotesIcon, branch, tr("Remote")+" · "+branch, tr("Remote")+" · "+branch)
	case repo.EditorOnly:
		note(diskIcon, tr("Local"), tr("Local"), tr("Not a Git repository. Open it and use the Git button to initialize one."))
	case branch != "":
		note(branchIcon, branch, branch, branch)
	}
}
