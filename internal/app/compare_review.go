package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const equivalentCommitTooltip = "The other side has a commit with the same change, as a cherry-pick leaves it"

// comparedReviewSession is optional: a session that keeps no marks for
// compared files offers none.
type comparedReviewSession interface {
	ComparedReviewed(ctx context.Context, from, to string) (map[string]bool, error)
	SetComparedReviewed(ctx context.Context, from, to, path string, reviewed bool) error
}

// canReviewCompared says the marks of the shown files are known. The files of
// a conflict check are work to resolve, not to review.
func (a *app) canReviewCompared() bool {
	return a.compare.mode != compareModeConflicts && a.compare.reviewed != nil
}

// requestCompareReviewed reads which files of the applied comparison are marked.
func (a *app) requestCompareReviewed() {
	reviewer, ok := a.session.(comparedReviewSession)
	if !ok || len(a.compare.files) == 0 {
		return
	}
	from, to := a.compareFilesFrom(), a.compareFilesTo()
	generation, token := a.generation, a.compare.token
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		reviewed, err := reviewer.ComparedReviewed(ctx, from, to)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.compare.token || ctx.Err() != nil {
				return false
			}
			if err != nil {
				a.notifyError(err)
				return true
			}
			a.compare.reviewed = reviewed
			return a.workspaceTab == sectionCompare
		})
	}()
}

// setComparedReviewed marks a compared file's change as reviewed or not.
func (a *app) setComparedReviewed(path string, reviewed bool) {
	reviewer, ok := a.session.(comparedReviewSession)
	if !ok || !a.canReviewCompared() || a.compare.reviewBusy {
		return
	}
	from, to := a.compareFilesFrom(), a.compareFilesTo()
	generation, token := a.generation, a.compare.token
	ctx := a.repositoryWork.Context()
	a.compare.reviewBusy = true
	go func() {
		defer a.recoverBackground()
		err := reviewer.SetComparedReviewed(ctx, from, to, path, reviewed)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.compare.token {
				return false
			}
			a.compare.reviewBusy = false
			if err != nil {
				a.notifyError(err)
				return true
			}
			if reviewed {
				a.compare.reviewed[path] = true
			} else {
				delete(a.compare.reviewed, path)
			}
			return a.workspaceTab == sectionCompare
		})
	}()
}

func (a *app) compareReviewedCount() int {
	count := 0
	for _, file := range a.compare.files {
		if a.compare.reviewed[file.Path] {
			count++
		}
	}
	return count
}

// nextUnreviewedCompareRow is the row of the next listed file not marked yet,
// going round from the chosen one, or -1.
func (a *app) nextUnreviewedCompareRow() int {
	rows := a.compare.fileRows
	for step := 1; step <= len(rows); step++ {
		row := (max(a.compare.selectedRow, -1) + step) % len(rows)
		if source := rows[row].source; !rows[row].isDirectory() && source < len(a.compare.files) &&
			!a.compare.reviewed[a.compare.files[source].Path] {
			return row
		}
	}
	return -1
}

func (a *app) selectNextUnreviewedCompared() {
	if row := a.nextUnreviewedCompareRow(); row >= 0 {
		a.selectCompareFileRow(row)
		a.compare.list.ScrollIntoView(row)
	}
}

// compareReviewProgress counts the marked files and leads to the next one.
func (a *app) compareReviewProgress() {
	ui.Show(live(a.canReviewCompared), func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(live(func() string { return trf("%d/%d reviewed", a.compareReviewedCount(), len(a.compare.files)) })).
				Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true)).Tooltip(tr(reviewLocalStatusMessage))
			flatIconButton("Next unreviewed", "Next unreviewed", chevronDownIcon, 14, 4,
				live(func() bool { return a.nextUnreviewedCompareRow() < 0 }), a.selectNextUnreviewedCompared)
		})
	})
}

// compareReviewControl is the mark of a file's row: a button on the chosen
// one, an icon on the others that have it.
func (a *app) compareReviewControl(row ui.ListRow, path string) {
	type review struct{ can, reviewed, selected bool }
	ui.DynamicOn(live(func() review {
		return review{a.canReviewCompared(), a.compare.reviewed[path], row.Selected()}
	}), func(state review) {
		switch {
		case !state.can:
		case state.selected:
			label, tooltip, icon := trf("Mark reviewed %s", path), "Mark reviewed", markReviewedIcon
			if state.reviewed {
				label, tooltip, icon = trf("Mark unreviewed %s", path), "Mark unreviewed", markUnreviewedIcon
			}
			listRowButton(label, tr(tooltip), icon, row.Selected, false, func() {
				a.setComparedReviewed(path, !a.compare.reviewed[path])
			})
		case state.reviewed:
			ui.Row().Style(s.NoShrink(true), s.TextColor(s.Palette.Success)).Tooltip(tr("Reviewed")).Children(func() {
				ui.Icon(markReviewedIcon).Style(s.FontSize(13))
			})
		}
	})
}

// equivalentCommitsSession is optional: it finds the commits both sides have
// under different hashes.
type equivalentCommitsSession interface {
	EquivalentCommits(ctx context.Context, from, to string) (map[string]bool, error)
}

type moreCompareCommitsSession interface {
	MoreCompareCommits(ctx context.Context, exclude, include string, skip int) ([]repository.Commit, bool, error)
}

// requestEquivalentCommits marks the commits the other side also has. Git
// compares patches for it, which takes a while on long histories, so the lists
// are shown first. Only when both sides have commits can there be any.
func (a *app) requestEquivalentCommits() {
	finder, ok := a.session.(equivalentCommitsSession)
	found := a.compare.commits.comparison
	if !ok || len(found.Ahead) == 0 || len(found.Behind) == 0 || found.MergeBase == "" {
		return
	}
	from, to := a.compare.pinnedFrom, a.compare.pinnedTo
	generation, token := a.generation, a.compare.token
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		equivalent, err := finder.EquivalentCommits(ctx, from, to)
		if err != nil || len(equivalent) == 0 {
			// The marks only add to a comparison that is complete without them.
			return
		}
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.compare.token {
				return false
			}
			a.compare.commits.equivalent = equivalent
			return a.workspaceTab == sectionCompare
		})
	}()
}

func (a *app) equivalentCount(commits []repository.Commit) int {
	count := 0
	if len(a.compare.commits.equivalent) > 0 {
		for _, commit := range commits {
			if a.compare.commits.equivalent[commit.Hash] {
				count++
			}
		}
	}
	return count
}

func (a *app) compareEquivalentToggle() {
	ui.Show(live(func() bool { return a.equivalentCount(a.compareCommitsSide()) > 0 }), func() {
		recordedInput(ui.Checkbox(bind(&a.compare.commits.hideEquivalent), tr("Hide picked")).Tooltip(tr(equivalentCommitTooltip)))
	})
}

// loadMoreCompareCommits reads the next commits of the chosen side, between
// the same two commits as those already listed.
func (a *app) loadMoreCompareCommits() {
	if a.compare.commitFilter.narrows() {
		a.loadMoreCompareMatches()
		return
	}
	reader, ok := a.session.(moreCompareCommitsSession)
	state := &a.compare.commits
	if !ok || state.moreLoading || !a.compareCommitsMore() {
		return
	}
	behind := a.compare.tab == compareTabBehind
	exclude, include, skip := a.compare.pinnedFrom, a.compare.pinnedTo, len(a.compareCommitsSide())
	if behind {
		exclude, include = include, exclude
	}
	generation, token := a.generation, a.compare.token
	ctx := a.repositoryWork.Context()
	state.moreLoading = true
	go func() {
		defer a.recoverBackground()
		commits, more, err := reader.MoreCompareCommits(ctx, exclude, include, skip)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.compare.token {
				return false
			}
			state := &a.compare.commits
			state.moreLoading = false
			if err != nil {
				a.notifyError(err)
				return true
			}
			found := &state.comparison
			if behind {
				found.Behind, found.BehindMore = append(found.Behind, commits...), more
			} else {
				found.Ahead, found.AheadMore = append(found.Ahead, commits...), more
			}
			return a.workspaceTab == sectionCompare
		})
	}()
}

// compareShownCommits remembers the filtered list of a commit tab: every row
// asks for it.
type compareShownCommits struct {
	key     compareShownKey
	commits []repository.Commit
}

type compareShownKey struct {
	tab, read, equivalent int
	query                 string
	hide                  bool
	// filter is the read of the filter dialog's matches, 0 without a filter.
	filter uint64
}

// compareCommitsShown is the commits of the chosen tab that match the search.
// The chosen commit stays chosen while it is listed.
func (a *app) compareCommitsShown() []repository.Commit {
	state := &a.compare.commits
	side := a.compareCommitsSide()
	key := compareShownKey{a.compare.tab, len(side), len(state.equivalent), strings.ToLower(strings.TrimSpace(a.compare.commitSearch)),
		state.hideEquivalent && len(state.equivalent) > 0, 0}
	if a.compare.commitFilter.narrows() {
		key.filter = a.compare.commitFilter.token
	}
	if key.query == "" && !key.hide && state.shown.key.query == "" && !state.shown.key.hide {
		state.shown = compareShownCommits{key, side}
		return side
	}
	if state.shown.commits != nil && state.shown.key == key {
		return state.shown.commits
	}
	chosen := ""
	if old := state.shown; old.key.tab == key.tab && state.selected >= 0 && state.selected < len(old.commits) {
		chosen = old.commits[state.selected].Hash
	}
	shown := make([]repository.Commit, 0, len(side))
	at := 0
	for _, commit := range side {
		if key.hide && state.equivalent[commit.Hash] || key.query != "" &&
			!strings.Contains(strings.ToLower(commit.Subject), key.query) &&
			!strings.Contains(strings.ToLower(commit.AuthorName), key.query) &&
			!strings.HasPrefix(commit.Hash, key.query) {
			continue
		}
		if commit.Hash == chosen {
			at = len(shown)
		}
		shown = append(shown, commit)
	}
	state.selected = at
	state.shown = compareShownCommits{key, shown}
	return shown
}
