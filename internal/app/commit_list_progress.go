package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const (
	loadingCommits   = "Loading commits"
	searchingCommits = "Searching commits"
)

// readingLabel names the query's read: a search only once the user has asked
// for something other than the history the page opens with.
func (q *commitQuery) readingLabel() string {
	if q.defaulted || !commitFilterNarrows(q.applied) {
		return loadingCommits
	}
	return searchingCommits
}

// commitListWithProgress is target's list, with a spinner over its top while a
// slow read is to replace the rows on screen. The rows stay in use meanwhile.
func (a *app) commitListWithProgress(target int, row func(repository.Commit, ui.ListRow)) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		a.commitListElement(row)
		reading := func() bool {
			query := a.commitQueryFor(target)
			return query.narrows() && query.loading && !query.paging
		}
		ui.Show(live(func() bool { return a.loadingVisible("commit-list-"+workspaceSectionIDs[target], reading()) }), func() {
			label := a.commitQueryFor(target).readingLabel()
			ui.Row().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(8), s.Justify(s.Center)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(5, 12), cornerRadius(14), s.Background(s.Palette.Surface),
					s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
					ui.Spinner().Label(tr(label))
					ui.Text(tr(label)+"…").Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true))
				})
			})
		})
	})
}
