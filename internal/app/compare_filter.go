package app

import (
	"context"
	"slices"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The commit tabs of a comparison take the same filter dialog as the other
// commit lists. Git reads the matches, so a path or a commit past the first
// page is found; the search field above the list narrows what is listed.

type compareSearchSession interface {
	SearchCompareCommits(ctx context.Context, exclude, include string, filter repository.CommitFilter, skip int) ([]repository.Commit, bool, error)
}

// canFilterCompareCommits says a commit tab is showing, which is all the
// filter narrows.
func (a *app) canFilterCompareCommits() bool {
	_, ok := a.session.(compareSearchSession)
	return ok && a.compare.mode != compareModeConflicts && a.compareEffectiveTab() != compareTabFiles
}

// compareSideRange is the commits the chosen tab lists: those in include that
// exclude does not have.
func (a *app) compareSideRange() (exclude, include string) {
	if a.compare.tab == compareTabBehind {
		return a.compare.pinnedTo, a.compare.pinnedFrom
	}
	return a.compare.pinnedFrom, a.compare.pinnedTo
}

func (a *app) applyCompareFilter() {
	selected := ""
	if commit, ok := a.compareCommitsSelected(); ok {
		selected = commit.Hash
	}
	query := &a.compare.commitFilter
	query.applied = pageCommitFilter(query.draft, sectionCompare)
	query.draft = query.applied
	a.filterOpen = false
	a.dropCompareMatches()
	if query.narrows() {
		a.readCompareFilter(selected)
		return
	}
	a.chooseCompareCommit(selected)
}

// dropCompareMatches forgets what the filter found and the read in flight,
// keeping the filter.
func (a *app) dropCompareMatches() {
	query := &a.compare.commitFilter
	query.stop()
	query.token++
	query.matches, query.more, query.loading, query.err = nil, false, false, ""
}

// chooseCompareCommit chooses a commit where it is listed, else the first.
func (a *app) chooseCompareCommit(hash string) {
	a.compare.commits.selected = max(0, slices.IndexFunc(a.compareCommitsShown(), func(commit repository.Commit) bool {
		return commit.Hash == hash
	}))
}

// readCompareFilter reads the chosen tab's matches afresh.
func (a *app) readCompareFilter(selected string) {
	if a.compare.tab == compareTabFiles || !a.compare.commitFilter.narrows() {
		return
	}
	a.dropCompareMatches()
	a.compare.filterTab = a.compare.tab
	a.searchCompareCommits(selected)
}

func (a *app) loadMoreCompareMatches() {
	if query := &a.compare.commitFilter; !query.loading && a.compareCommitsMore() {
		a.searchCompareCommits("")
	}
}

// searchCompareCommits reads the page after the matches already listed.
func (a *app) searchCompareCommits(selected string) {
	reader, ok := a.session.(compareSearchSession)
	exclude, include := a.compareSideRange()
	if !ok || exclude == "" || include == "" {
		return
	}
	query := &a.compare.commitFilter
	filter, skip := query.applied, len(query.matches)
	generation, token := a.generation, query.token
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	query.cancel = cancel
	query.loading, query.err = true, ""
	go func() {
		defer a.recoverBackground()
		defer cancel()
		commits, more, err := reader.SearchCompareCommits(ctx, exclude, include, filter, skip)
		a.updateChanged(func() bool {
			query := &a.compare.commitFilter
			if generation != a.generation || token != query.token {
				return false
			}
			query.loading = false
			if err != nil {
				query.err = safeError(err)
				if skip > 0 {
					a.notifyError(err)
				}
				return true
			}
			query.more = more
			for _, commit := range commits {
				// A commit named by its hash leads the first page and comes
				// again in its own place.
				if skip == 0 || !slices.ContainsFunc(query.matches, func(old repository.Commit) bool { return old.Hash == commit.Hash }) {
					query.matches = append(query.matches, commit)
				}
			}
			if skip == 0 {
				a.chooseCompareCommit(selected)
			}
			return a.workspaceTab == sectionCompare
		})
	}()
}
