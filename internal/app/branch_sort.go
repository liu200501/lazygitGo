package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
)

// The order the Branches lists show their rows in. Git's own order stays the
// default; the others are choices the settings remember.
const (
	branchSortGit    = ""
	branchSortName   = "name"
	branchSortRecent = "recent"
)

type branchSortChoice struct {
	key, label, tooltip string
}

var branchSortChoices = []branchSortChoice{
	{branchSortGit, "Default order", "The order Git lists the branches in"},
	{branchSortName, "Name (A–Z)", "Sort the branches by name"},
	{branchSortRecent, "Last commit (newest first)", "Sort the branches by when their tip was committed"},
}

// branchSortKey is the order in effect; an unknown value in the settings reads
// as the default.
func (a *app) branchSortKey() string {
	switch key := a.settings.BranchSort; key {
	case branchSortName, branchSortRecent:
		return key
	}
	return branchSortGit
}

func (a *app) setBranchSort(key string) {
	if a.settings.BranchSort == key {
		return
	}
	a.settings.BranchSort = key
	a.saveSettings()
	// The lists are cached by this version, so they are ordered again once,
	// not on every frame.
	a.branchRowsVersion++
	if key == branchSortRecent {
		a.requestBranchTips(false)
	}
	a.syncBranchRow()
	a.resetBranchCommits()
}

// sortBranchGroups orders the cached lists. It runs only when the cache is
// built: the names are lowered once each rather than in every comparison, and
// the sort is stable so branches that tie keep Git's order.
func (a *app) sortBranchGroups(cache *branchGroups) {
	switch a.branchSortKey() {
	case branchSortName:
		sortByKey(cache.locals, func(source int) string { return strings.ToLower(a.snapshot.Branches[source].Name) })
		sortByKey(cache.remotes, func(entry remoteBranchEntry) string { return strings.ToLower(entry.ref()) })
	case branchSortRecent:
		// Tips arrive in the background; until they do the order stays Git's.
		if a.branchTips == nil {
			return
		}
		sortByNumberDescending(cache.locals, func(source int) int64 { return a.branchTips[a.snapshot.Branches[source].Name].Unix })
		sortByNumberDescending(cache.remotes, func(entry remoteBranchEntry) int64 { return a.branchTips[entry.ref()].Unix })
	}
}

func sortByKey[T any](rows []T, key func(T) string) {
	if len(rows) < 2 {
		return
	}
	decorated := make([]struct {
		row T
		key string
	}, len(rows))
	for i, row := range rows {
		decorated[i].row, decorated[i].key = row, key(row)
	}
	slices.SortStableFunc(decorated, func(a, b struct {
		row T
		key string
	}) int {
		return strings.Compare(a.key, b.key)
	})
	for i := range decorated {
		rows[i] = decorated[i].row
	}
}

func sortByNumberDescending[T any](rows []T, key func(T) int64) {
	if len(rows) < 2 {
		return
	}
	decorated := make([]struct {
		row T
		key int64
	}, len(rows))
	for i, row := range rows {
		decorated[i].row, decorated[i].key = row, key(row)
	}
	slices.SortStableFunc(decorated, func(a, b struct {
		row T
		key int64
	}) int {
		switch {
		case a.key > b.key:
			return -1
		case a.key < b.key:
			return 1
		}
		return 0
	})
	for i := range decorated {
		rows[i] = decorated[i].row
	}
}

// branchSortButton is the icon beside the branch filter that picks the order.
func (a *app) branchSortButton() {
	active := func() bool { return a.branchSortKey() != branchSortGit }
	button := navButtonBase().Label(tr("Sort branches")).Tooltip(tr("Choose the order the branches are listed in")).Checked(liveBool(active))
	button.Style(iconButtonSize(), iconFrame(), classicBevel(true), themed(func(t *ui.Theme) s.Attr {
		return s.Of(s.Radius(t.Radius), s.Hover(s.Background(t.SurfaceHover)))
	}))
	button.Children(func() {
		ui.Icon(sortAscendingIcon).Style(s.FontSize(14), restyled(func(t *ui.Theme) s.Attr {
			if active() {
				return s.TextColor(t.Accent)
			}
			return s.TextColor(t.Text)
		}))
	})
	button.PopoverMenuButton(safeEvent(a.branchSortMenu))
	keepStopArrows(button)
}

func (a *app) branchSortMenu(m *ui.Menu) {
	for _, choice := range branchSortChoices {
		m.Item(tr(choice.label)).Tooltip(tr(choice.tooltip)).Checked(a.branchSortKey() == choice.key).
			OnClick(handler(func() { a.setBranchSort(choice.key) }))
	}
}
