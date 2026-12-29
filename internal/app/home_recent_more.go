package app

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Repositories the user would rather not have in sight go under More, a folded
// row at the end of Home's list. While it is folded nothing else names them:
// not the count, the filter, the command palette, the tray or the lists of
// recent repositories to add. It folds again as a repository opens, and starts
// folded.

// recentMoreKey stands for the More row among the keys of the list's rows.
var recentMoreKey = recentHistoryKey{path: "\x00more"}

// setRecentInMore moves the card for path to More, or back to the list, in
// memory alone, so that every page of the window has it before one stores the
// history. It reports whether anything changed.
func (a *app) setRecentInMore(path string, inMore bool) bool {
	want := cleanRecentPath(path)
	if a.recentMoreOverrides == nil {
		a.recentMoreOverrides = map[string]bool{}
	}
	a.recentMoreOverrides[want] = inMore
	return a.applyRecentMoreOverrides()
}

// applyRecentMoreOverrides gives the cards what was chosen for them, those read
// from a history older than the choice too.
func (a *app) applyRecentMoreOverrides() bool {
	changed := false
	for i := range a.recentRepositories {
		r := &a.recentRepositories[i]
		if inMore, ok := a.recentMoreOverrides[cleanRecentPath(r.Path)]; ok && r.InMore != inMore {
			r.InMore = inMore
			changed = true
		}
	}
	if changed {
		a.historyRevision++
	}
	return changed
}

// moveRecentToMore moves cards to More, or back to the list, on every page, and
// stores the history.
func (a *app) moveRecentToMore(paths []string, inMore bool) {
	changed := false
	for _, path := range paths {
		changed = a.setRecentInMore(path, inMore) || changed
		if a.onRecentInMore != nil {
			a.onRecentInMore(path, inMore)
		}
	}
	if changed {
		_ = saveRecentRepositories(a.dataDir(), a.recentRepositories)
	}
	redraw()
}

// shownRecent is the recent repositories that may be named outside More.
func shownRecent(repositories []recentRepository) []recentRepository {
	out := make([]recentRepository, 0, len(repositories))
	for _, r := range repositories {
		if !r.InMore {
			out = append(out, r)
		}
	}
	return out
}

// hasRecentMore says whether the list ends with the More row: while there is
// something under it, but, as the list is filtered, only for what an open More
// has to show.
func (a *app) hasRecentMore() bool {
	if a.recentFilter != "" {
		return a.recentMoreOpen && slices.ContainsFunc(a.visibleRecent, func(i int) bool { return a.recentRepositories[i].InMore })
	}
	return slices.ContainsFunc(a.recentRepositories, func(r recentRepository) bool { return r.InMore })
}

// recentMinRows is how many repositories the list has room for, however few
// there are.
const recentMinRows = 3

// mostRecentVisible is the most rows the setting can hold the list to.
const mostRecentVisible = 20

func normalizeRecentVisible(rows int) int { return min(max(rows, 0), mostRecentVisible) }

const (
	recentMoreHeight    float32 = 32
	recentPickBarHeight float32 = 34
)

// recentRowsHeight is how tall the rows of the list are, with rows of
// rowHeight, and no less than recentMinRows of them. Where the user chose how
// many repositories are in view, it ends after that many: with the titles over
// them, and with the More row when it is next.
func (a *app) recentRowsHeight(rowHeight float32) float32 {
	if a.recentPending() {
		stored := &app{recentRepositories: a.recentStored, recentCompact: a.recentCompact, recentSortByName: a.recentSortByName,
			recentSortReversed: a.recentSortReversed, recentMoreOpen: a.recentMoreOpen, settings: appSettings{RecentVisible: a.settings.RecentVisible}}
		return stored.recentRowsHeight(rowHeight)
	}
	height := 2 * recentListPadding
	keys := a.recentRowKeys()
	if len(keys) == 0 {
		// Room to say that nothing is found.
		return recentMinRowsHeight(rowHeight)
	}
	visible, repositories := normalizeRecentVisible(a.settings.RecentVisible), 0
	for i, key := range keys {
		if visible > 0 && repositories == visible && key != recentMoreKey {
			break
		}
		if i > 0 {
			height += recentRowGap
		}
		switch {
		case key == recentMoreKey:
			height += recentMoreHeight
		case recentGroupOf(key) != "":
			height += recentGroupRowHeight
		default:
			height += rowHeight
			repositories++
		}
	}
	return max(height, a.recentLeastRowsHeight(rowHeight))
}

// recentLeastRowsHeight is recentMinRowsHeight, or less where the user chose
// fewer rows.
func (a *app) recentLeastRowsHeight(rowHeight float32) float32 {
	rows := recentMinRows
	if visible := normalizeRecentVisible(a.settings.RecentVisible); visible > 0 {
		rows = min(rows, visible)
	}
	return float32(rows)*rowHeight + float32(rows-1)*recentRowGap + 2*recentListPadding
}

func recentMinRowsHeight(rowHeight float32) float32 {
	return recentMinRows*rowHeight + (recentMinRows-1)*recentRowGap + 2*recentListPadding
}

// recentBoxHeight is how tall the framed list is with all of its rows in sight:
// it takes no more of the page than that, and scrolls where there is less.
func (a *app) recentBoxHeight(rowHeight float32, narrow bool) float32 {
	return a.recentRowsHeight(rowHeight) + a.recentBoxChrome(narrow)
}

// recentRestingHeights are the least height of the framed list and the one it
// has at rest: with More folded, nothing filtered and no check boxes. Home is
// centred by them, so that none of those moves the page.
func (a *app) recentRestingHeights(narrow bool) (least, rest float32) {
	repositories := a.recentRepositories
	if a.recentPending() {
		repositories = a.recentStored
	}
	resting := &app{recentRepositories: repositories, recentCompact: a.recentCompact, recentSortByName: a.recentSortByName,
		recentSortReversed: a.recentSortReversed, settings: appSettings{RecentVisible: a.settings.RecentVisible}}
	rowHeight := a.recentRowHeight()
	return a.recentLeastRowsHeight(rowHeight) + resting.recentBoxChrome(narrow), resting.recentBoxHeight(rowHeight, narrow)
}

// recentBoxChrome is what of the framed list is not its rows.
func (a *app) recentBoxChrome(narrow bool) float32 {
	// The room over the heading, the heading and the gap under it.
	height := recentPanelPadding + recentHeadingHeight(narrow) + recentHeadingGap
	if a.recentMulti {
		height += recentPickBarHeight + recentHeadingGap
	}
	return height
}

// recentGrouped says whether the list has titles over its rows: in the compact
// view, while it is in the order of time.
func (a *app) recentGrouped() bool { return a.recentCompact && !a.recentSortByName }

// recentRowKeys are the rows of the list, the More row before what is under
// it, and the titles of the compact view's groups.
func (a *app) recentRowKeys() []recentHistoryKey {
	a.syncRecent()
	keys := make([]recentHistoryKey, 0, len(a.visibleRecent)+1)
	more, grouped, group := a.hasRecentMore(), a.recentGrouped(), ""
	now := time.Unix(timeNow(), 0)
	for _, i := range a.visibleRecent {
		r := a.recentRepositories[i]
		if r.InMore && more {
			keys, more = append(keys, recentMoreKey), false
		}
		if grouped && !r.InMore {
			if next := recentGroup(r, now); next != group {
				keys, group = append(keys, recentHistoryKey{path: recentGroupPrefix + next}), next
			}
		}
		keys = append(keys, recentKey(r.Path, r.EditorOnly))
	}
	if more {
		keys = append(keys, recentMoreKey)
	}
	return keys
}

// toggleRecentMore unfolds More or folds it, dropping the check marks of rows
// that go out of sight.
func (a *app) toggleRecentMore() {
	a.recentMoreOpen = !a.recentMoreOpen
	if !a.recentMoreOpen {
		for _, r := range a.recentRepositories {
			if r.InMore {
				delete(a.recentPicked, recentKey(r.Path, r.EditorOnly))
			}
		}
	}
	redraw()
}

// recentMoreRow is the row that unfolds what is under More. It says no more
// than that, so that it draws no attention.
func (a *app) recentMoreRow() {
	open := liveBool(func() bool { return a.recentMoreOpen })
	row := navButtonBase().Label(tr("More")).Expanded(open).OnClick(handler(a.toggleRecentMore))
	row.Style(s.Width(s.Fill), s.Height(recentMoreHeight), s.NoShrink(true), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start),
		s.Gap(6), s.Padding(0, 10), s.BorderWidth(0), cornerRadius(8),
		restyled(func(t *ui.Theme) s.Attr {
			return s.Of(s.Background(s.Transparent), s.TextColor(t.TextMuted), s.Hover(s.Background(t.SurfaceHover)))
		}))
	row.Children(func() {
		ui.DynamicOn(open, func(on bool) {
			icon := chevronRightIcon
			if on {
				icon = chevronDownIcon
			}
			ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(tr("More")).Style(smallText(1), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
	})
}
