package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
)

// recentRequestSearches bounds the searches kept per repository; pinned ones
// are kept besides these until the user removes them.
const recentRequestSearches = 50

// savedRequestSearch is a search of the pull request page that can be run
// again: the text of the box and the Filter dialog's values.
type savedRequestSearch struct {
	Search  string                    `json:"search,omitempty"`
	Filters changeRequestFilterValues `json:"filters"`
	Pinned  bool                      `json:"pinned,omitempty"`
}

func (s savedRequestSearch) empty() bool { return s.Search == "" && s.Filters.active() == 0 }

func (s savedRequestSearch) same(other savedRequestSearch) bool {
	return s.Search == other.Search && s.Filters == other.Filters
}

func (s savedRequestSearch) label() string {
	var parts []string
	if s.Search != "" {
		parts = append(parts, s.Search)
	}
	f := s.Filters
	for _, field := range [][2]string{
		{"Author", f.Author}, {"Assignee", f.Assignee}, {"Reviewer", f.Reviewer}, {"Source branch", f.Source},
		{"Target branch", f.Target}, {"Label", f.Label}, {"Updated after", f.After}, {"Updated before", f.Before},
	} {
		if value := strings.TrimSpace(field[1]); value != "" {
			parts = append(parts, tr(field[0])+": "+value)
		}
	}
	switch f.Draft {
	case 1:
		parts = append(parts, tr("Only drafts"))
	case 2:
		parts = append(parts, tr("Exclude drafts"))
	}
	if order := f.order(); order != "" {
		parts = append(parts, order)
	}
	return middleEllipsis(strings.Join(parts, " · "), 60)
}

func (a *app) requestSearches() []savedRequestSearch {
	return a.settings.RequestSearches[hostingBindingKey(a.remoteWebRepositoryKey())]
}

func (a *app) setRequestSearches(searches []savedRequestSearch) {
	key := hostingBindingKey(a.remoteWebRepositoryKey())
	if key == "" {
		return
	}
	if len(searches) == 0 {
		delete(a.settings.RequestSearches, key)
	} else {
		if a.settings.RequestSearches == nil {
			a.settings.RequestSearches = map[string][]savedRequestSearch{}
		}
		a.settings.RequestSearches[key] = searches
	}
	a.saveSettings()
}

// currentRequestSearch is the search the page is showing.
func (a *app) currentRequestSearch() savedRequestSearch {
	return savedRequestSearch{Search: a.changeRequests.searchApplied, Filters: a.changeRequests.filters}
}

// searchChangeRequests runs the search the user just asked for and keeps it in
// the history.
func (a *app) searchChangeRequests() {
	a.recordRequestSearch(savedRequestSearch{Search: strings.TrimSpace(a.changeRequests.search), Filters: a.changeRequests.filters})
	a.chooseChangeRequestFilter()
}

// recordRequestSearch puts a search at the head of the history. A pinned one
// stays where it is, so its badge does not move.
func (a *app) recordRequestSearch(search savedRequestSearch) {
	if search.empty() {
		return
	}
	old := a.requestSearches()
	if slices.ContainsFunc(old, func(s savedRequestSearch) bool { return s.Pinned && s.same(search) }) {
		return
	}
	searches := []savedRequestSearch{search}
	recent := 1
	for _, entry := range old {
		if entry.same(search) {
			continue
		}
		if !entry.Pinned {
			if recent == recentRequestSearches {
				continue
			}
			recent++
		}
		searches = append(searches, entry)
	}
	a.setRequestSearches(searches)
}

func (a *app) applyRequestSearch(search savedRequestSearch) {
	a.changeRequests.search, a.changeRequests.filters = search.Search, search.Filters
	a.changeRequests.filterDraft = search.Filters
	a.searchChangeRequests()
}

func (a *app) pinRequestSearch(search savedRequestSearch, pinned bool) {
	if search.empty() {
		return
	}
	searches := slices.Clone(a.requestSearches())
	index := slices.IndexFunc(searches, search.same)
	if index < 0 {
		searches = append([]savedRequestSearch{search}, searches...)
		index = 0
	}
	searches[index].Pinned = pinned
	a.setRequestSearches(searches)
}

func (a *app) removeRequestSearch(search savedRequestSearch) {
	a.setRequestSearches(slices.DeleteFunc(slices.Clone(a.requestSearches()), search.same))
}

func (a *app) clearRequestSearchHistory() {
	a.setRequestSearches(slices.DeleteFunc(slices.Clone(a.requestSearches()), func(s savedRequestSearch) bool { return !s.Pinned }))
}

func (a *app) openRequestSearches()  { a.changeRequests.historyOpen = true }
func (a *app) closeRequestSearches() { a.changeRequests.historyOpen = false }

// requestSearchModal lists the recent searches, pinned first. Choosing one
// fills the search box and runs it.
func (a *app) requestSearchModal() {
	modalOverlay(func() bool { return a.changeRequests.historyOpen }, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(a.closeRequestSearches))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr("Recent searches"))
			panel.Style(s.Width(520), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(80)), s.Padding(22), s.Gap(10),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 8)) }))
			panel.OnPressOutside(handler(a.closeRequestSearches))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Icon(historyIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					ui.Text(tr("Recent searches")).Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
					iconButton("Close", "Escape", closeIcon, nil, a.closeRequestSearches)
				})
				ui.Show(live(func() bool { return len(a.requestSearches()) == 0 }), func() {
					ui.Text(tr("No recent searches")).Style(s.TextColor(s.Palette.TextMuted), s.Padding(12, 0))
				}, a.requestSearchList)
			})
		})
	})
}

// requestSearchRowKey tells apart the rows of the recent searches, which are
// made again when a search is pinned or unpinned.
func requestSearchRowKey(search savedRequestSearch) string {
	return fmt.Sprintf("%s\x00%s\x00%t", search.Search, search.label(), search.Pinned)
}

func (a *app) requestSearchList() {
	sorted := func() []savedRequestSearch {
		trackUI()
		searches := slices.Clone(a.requestSearches())
		slices.SortStableFunc(searches, func(x, y savedRequestSearch) int {
			switch {
			case x.Pinned == y.Pinned:
				return 0
			case x.Pinned:
				return -1
			}
			return 1
		})
		return searches
	}
	ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.For(sorted, requestSearchRowKey, func(search savedRequestSearch) {
				label := search.label()
				current := live(func() bool { return search.same(a.currentRequestSearch()) })
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					entry := navButtonBase().Label(label).Checked(current).OnClick(handler(func() {
						a.closeRequestSearches()
						a.applyRequestSearch(search)
					}))
					entry.Style(s.Grow(1), s.MinWidth(0), s.Padding(8, 10), s.Checked(s.Background(s.Palette.Surface)),
						s.Hover(s.Background(s.Palette.SurfaceHover)), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
					entry.Children(func() {
						text := label
						if search.Pinned {
							text = "★ " + label
						}
						ui.Text(text).Style(s.MaxLines(1), s.Grow(1))
					})
					pin := "Pin"
					if search.Pinned {
						pin = "Unpin"
					}
					iconButton(pin, pin, pinIcon, nil, func() { a.pinRequestSearch(search, !search.Pinned) })
					iconButton("Remove search", "Remove search", closeIcon, nil, func() { a.removeRequestSearch(search) })
				})
			})
		})
	})
	ui.Row().Style(s.Justify(s.End)).Children(func() {
		dialogSecondaryButton(tr("Clear search history")).Disabled(live(func() bool {
			return !slices.ContainsFunc(a.requestSearches(), func(s savedRequestSearch) bool { return !s.Pinned })
		})).OnClick(handler(a.clearRequestSearchHistory))
	})
}

// requestSearchBadges shows the pinned searches, each run with one click.
func (a *app) requestSearchBadges() {
	pinned := func() []savedRequestSearch {
		trackUI()
		var pinned []savedRequestSearch
		for _, search := range a.requestSearches() {
			if search.Pinned {
				pinned = append(pinned, search)
			}
		}
		return pinned
	}
	ui.Show(func() bool { return len(pinned()) > 0 }, func() {
		ui.Row().Style(s.Gap(5), s.Wrap(true)).Children(func() {
			ui.For(pinned, requestSearchRowKey, func(search savedRequestSearch) {
				label := search.label()
				badge := navButton(label).Tooltip(label).
					Checked(live(func() bool { return search.same(a.currentRequestSearch()) })).
					OnClick(handler(func() { a.applyRequestSearch(search) }))
				badge.Style(s.Padding(2, 8), cornerRadius(10), smallText(1),
					s.Checked(s.BorderWidth(1), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.Accent)))
				badge.PopoverMenu(safeEvent(func(m *ui.Menu) {
					m.Item(tr("Unpin")).OnClick(handler(func() { a.pinRequestSearch(search, false) }))
					m.Item(tr("Remove")).OnClick(handler(func() { a.removeRequestSearch(search) }))
				}))
			})
		})
	})
}
