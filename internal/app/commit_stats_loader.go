package app

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitLineStatBatch is how many commits one read asks for. A page of rows on
// screen is far fewer, and one read for the lot is cheaper than one each.
const commitLineStatBatch = 50

// commitCountsLimit bounds the counts kept, so that they are there when a row
// scrolls back without growing with all that was ever scrolled past.
const commitCountsLimit = 2000

// commitCountSettle is how long the rows on screen must stay before they are
// counted, so that dragging through thousands of commits starts no reads.
var commitCountSettle = 150 * time.Millisecond

type commitLineCount struct {
	added, deleted int
	// skipped is a commit with too many files to count.
	skipped bool
}

// commitLineCounts is the added and deleted lines of a commit as its row shows
// them. Commits read with their counts answer at once. A commit read without
// them (the session defers the read, which is slow on a large repository) is
// queued here when a row asks, and answers false until the batch it belongs to
// comes back; that read repaints the rows. Only commits whose row is still
// there when scrolling settles are counted (see wantCommitLineCounts).
func (a *app) commitLineCounts(commit repository.Commit) (added, deleted int, ready bool) {
	if !commit.StatsPending {
		return commit.LinesAdded, commit.LinesDeleted, true
	}
	a.resetStaleCommitCounts()
	if count, ok := a.commitCounts[commit.Hash]; ok {
		return count.added, count.deleted, true
	}
	same := func(other repository.Commit) bool { return other.Hash == commit.Hash }
	if !slices.ContainsFunc(a.commitCountQueue, same) && !slices.ContainsFunc(a.commitCountBatch, same) {
		a.commitCountQueue = append(a.commitCountQueue, commit)
		a.settleCommitLineCounts()
	}
	return 0, 0, false
}

// wantCommitLineCounts says the row being made shows the commit's counts, until
// it goes. A list makes only the rows on screen, so this is what to count.
func (a *app) wantCommitLineCounts(commit repository.Commit) {
	if !commit.StatsPending {
		return
	}
	if a.commitCountRows == nil {
		a.commitCountRows = make(map[string]int)
	}
	hash := commit.Hash
	a.commitCountRows[hash]++
	ui.OnCleanup(safeEvent0(func() {
		if a.commitCountRows[hash]--; a.commitCountRows[hash] <= 0 {
			delete(a.commitCountRows, hash)
			a.settleCommitLineCounts()
		}
	}))
}

// resetStaleCommitCounts forgets the counts of a repository no longer shown.
// The rows on screen are not its to forget: each goes when its list does.
func (a *app) resetStaleCommitCounts() {
	if a.commitCountsGeneration == a.generation && a.commitCounts != nil {
		return
	}
	if a.commitCountCancel != nil {
		a.commitCountCancel()
		a.commitCountCancel = nil
	}
	a.commitCounts = make(map[string]commitLineCount)
	a.commitCountOrder = nil
	a.commitCountQueue = nil
	a.commitCountBatch = nil
	a.commitCountsBusy = false
	a.commitCountsGeneration = a.generation
}

// commitStatsSkipped says the commit has too many files for its lines to be
// counted, so a row shows no figure for it rather than zeros.
func (a *app) commitStatsSkipped(commit repository.Commit) bool {
	if !commit.StatsPending {
		return commit.StatsSkipped
	}
	return a.commitCounts[commit.Hash].skipped
}

// settleCommitLineCounts (re)starts the wait for the rows to stop changing.
func (a *app) settleCommitLineCounts() {
	a.commitCountsSettling = true
	if a.commitCountTimer != nil {
		a.commitCountTimer.Reset(commitCountSettle)
		return
	}
	a.commitCountTimer = time.AfterFunc(commitCountSettle, func() {
		a.updateChanged(func() bool {
			a.commitCountsSettling = false
			a.startCommitLineCounts()
			return false
		})
	})
}

// startCommitLineCounts reads, off the UI goroutine and one batch at a time,
// the queued commits that still have a row, and publishes them by hash. The
// rest are dropped, and a read under way for none of the rows left is stopped.
func (a *app) startCommitLineCounts() {
	reader, ok := a.session.(interface {
		CommitLineStats(context.Context, []repository.Commit) ([]repository.Commit, error)
	})
	if !ok || a.commitCounts == nil || a.commitCountsGeneration != a.generation {
		return
	}
	unwanted := func(commit repository.Commit) bool { return a.commitCountRows[commit.Hash] == 0 }
	a.commitCountQueue = slices.DeleteFunc(a.commitCountQueue, unwanted)
	if a.commitCountsBusy {
		if a.commitCountCancel != nil && !slices.ContainsFunc(a.commitCountBatch, func(c repository.Commit) bool { return !unwanted(c) }) {
			a.commitCountCancel()
		}
		return
	}
	if len(a.commitCountQueue) == 0 {
		return
	}
	size := min(len(a.commitCountQueue), commitLineStatBatch)
	batch := slices.Clone(a.commitCountQueue[:size])
	a.commitCountQueue = slices.Clone(a.commitCountQueue[size:])
	a.commitCountBatch = batch
	a.commitCountsBusy = true
	generation := a.generation
	parent := a.repositoryWork.Context()
	ctx, cancel := context.WithCancel(parent)
	a.commitCountCancel = cancel
	go func() {
		defer a.recoverBackground()
		defer cancel()
		filled, err := reader.CommitLineStats(ctx, batch)
		if parent.Err() != nil {
			return
		}
		stopped := ctx.Err() != nil
		a.updateChanged(func() bool {
			if generation != a.generation {
				return false
			}
			a.commitCountsBusy = false
			a.commitCountBatch = nil
			a.commitCountCancel = nil
			if stopped {
				// A row may have come back while the read was stopping.
				for _, commit := range batch {
					if a.commitCountRows[commit.Hash] > 0 {
						a.commitCountQueue = append(a.commitCountQueue, commit)
					}
				}
			} else {
				for i, commit := range batch {
					count := commitLineCount{}
					// A failed read still ends the animation: the counts are only
					// decoration, and a row that waits forever says less than none.
					if err == nil && i < len(filled) {
						count = commitLineCount{added: filled[i].LinesAdded, deleted: filled[i].LinesDeleted, skipped: filled[i].StatsSkipped}
					}
					a.keepCommitLineCount(commit.Hash, count)
				}
			}
			// While the rows are still changing, the timer starts the next one.
			if !a.commitCountsSettling {
				a.startCommitLineCounts()
			}
			return !stopped
		})
	}()
}

// keepCommitLineCount caches a count, dropping the oldest without a row beyond
// commitCountsLimit.
func (a *app) keepCommitLineCount(hash string, count commitLineCount) {
	if _, ok := a.commitCounts[hash]; !ok {
		a.commitCountOrder = append(a.commitCountOrder, hash)
	}
	a.commitCounts[hash] = count
	for tried := len(a.commitCountOrder); len(a.commitCounts) > commitCountsLimit && tried > 0; tried-- {
		oldest := a.commitCountOrder[0]
		a.commitCountOrder = a.commitCountOrder[1:]
		if a.commitCountRows[oldest] > 0 {
			a.commitCountOrder = append(a.commitCountOrder, oldest)
			continue
		}
		delete(a.commitCounts, oldest)
	}
}
