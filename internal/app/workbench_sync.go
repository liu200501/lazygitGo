package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/safego"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// workbenchSyncWorkers is how many repositories are fetched at once: more would
// mostly wait for the same network, and servers turn away many connections.
const workbenchSyncWorkers = 4

type wbSyncState uint8

const (
	wbSyncWaiting wbSyncState = iota
	wbSyncRunning
	wbSyncDone
	wbSyncFailed
	wbSyncStopped
)

// wbSyncItem is one repository of a batch.
type wbSyncItem struct {
	path, name string
	state      wbSyncState
	result     workbench.SyncResult
	problem    string
}

// workbenchSync is a fetch or a pull of several repositories, and afterwards
// its results. Only the UI thread touches it.
type workbenchSync struct {
	pull  bool
	open  bool
	items []*wbSyncItem
	// left counts the repositories still to finish; cancel stops them.
	left   int
	cancel context.CancelFunc
}

func (b *workbenchSync) running() bool { return b != nil && b.left > 0 }

// counts are the repositories that went well, were skipped, failed and were
// stopped.
func (b *workbenchSync) counts() (done, skipped, failed, stopped int) {
	for _, item := range b.items {
		switch item.state {
		case wbSyncDone:
			if item.result.Outcome.Skipped() {
				skipped++
			} else {
				done++
			}
		case wbSyncFailed:
			failed++
		case wbSyncStopped:
			stopped++
		}
	}
	return
}

// summary is one line on how the batch stands.
func (b *workbenchSync) summary() string {
	if b.running() {
		return trf("%d of %d repositories finished", len(b.items)-b.left, len(b.items))
	}
	done, skipped, failed, stopped := b.counts()
	var parts []string
	if b.pull {
		updated := 0
		for _, item := range b.items {
			if item.state == wbSyncDone && item.result.Outcome == workbench.SyncUpdated {
				updated++
			}
		}
		parts = append(parts, trf("Updated: %d", updated))
		if current := done - updated; current > 0 {
			parts = append(parts, trf("Already up to date: %d", current))
		}
	} else {
		parts = append(parts, trf("Fetched: %d", done))
	}
	if skipped > 0 {
		parts = append(parts, trf("Skipped: %d", skipped))
	}
	if failed > 0 {
		parts = append(parts, trf("Failed: %d", failed))
	}
	if stopped > 0 {
		parts = append(parts, trf("Stopped: %d", stopped))
	}
	return strings.Join(parts, "   ·   ")
}

func (b *workbenchSync) title() string {
	if b.pull {
		return tr("Pull repositories")
	}
	return tr("Fetch repositories")
}

// text says what became of the repository, and why it was skipped or failed.
func (item *wbSyncItem) text(pull bool) string {
	switch item.state {
	case wbSyncWaiting:
		return tr("Not started yet")
	case wbSyncRunning:
		if pull {
			return tr("Pulling…")
		}
		return tr("Fetching…")
	case wbSyncStopped:
		return tr("Stopped")
	case wbSyncFailed:
		return trf("Failed: %s", item.problem)
	}
	switch item.result.Outcome {
	case workbench.SyncFetched:
		return tr("Fetched")
	case workbench.SyncUpdated:
		return trf("Updated, new commits: %d", item.result.Commits)
	case workbench.SyncCurrent:
		return tr("Already up to date")
	case workbench.SyncNoRemote:
		return tr("Skipped: it has no remote")
	case workbench.SyncNoUpstream:
		return tr("Skipped: the branch has no upstream")
	case workbench.SyncUpstreamGone:
		return tr("Skipped: the upstream branch no longer exists")
	case workbench.SyncDetached:
		return tr("Skipped: no branch is checked out")
	case workbench.SyncChanged:
		return tr("Skipped: it has uncommitted changes")
	case workbench.SyncDiverged:
		return tr("Skipped: the branch and its upstream both have new commits")
	default:
		return tr("Skipped: a bare repository has no files to update")
	}
}

// syncWorkbenchRepos fetches or pulls repositories and shows how it goes. While
// a batch runs, it brings that one back instead of starting another.
func (a *app) syncWorkbenchRepos(w *workbenchState, repos []*workbench.Repo, pull bool) {
	if w.sync.running() {
		w.sync.open = true
		redraw()
		return
	}
	if len(repos) == 0 {
		return
	}
	batch := &workbenchSync{pull: pull, open: true}
	for _, r := range repos {
		batch.items = append(batch.items, &wbSyncItem{path: r.Path, name: r.DisplayName()})
	}
	w.sync = batch
	a.runWorkbenchSync(w, batch, batch.items)
}

// retryWorkbenchSync runs again only what failed.
func (a *app) retryWorkbenchSync(w *workbenchState, batch *workbenchSync) {
	if w.sync != batch || batch.running() {
		return
	}
	var failed []*wbSyncItem
	for _, item := range batch.items {
		if item.state == wbSyncFailed {
			item.state, item.problem = wbSyncWaiting, ""
			failed = append(failed, item)
		}
	}
	a.runWorkbenchSync(w, batch, failed)
}

// runWorkbenchSync goes on while the page is hidden: the user asked for it.
func (a *app) runWorkbenchSync(w *workbenchState, batch *workbenchSync, items []*wbSyncItem) {
	if len(items) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	batch.left, batch.cancel = len(items), cancel
	git, pull := w.git, batch.pull
	queue := make(chan *wbSyncItem, len(items))
	for _, item := range items {
		queue <- item
	}
	close(queue)
	for range min(workbenchSyncWorkers, len(items)) {
		go func() {
			defer a.recoverBackground()
			for item := range queue {
				path := item.path // set once, before the batch starts
				if ctx.Err() == nil {
					a.update(func() { item.state = wbSyncRunning })
				}
				result, err := syncWorkbenchRepo(ctx, git, path, pull)
				a.update(func() { a.finishWorkbenchSync(w, batch, item, result, err) })
			}
		}()
	}
	redraw()
}

// syncWorkbenchRepo is one repository of a batch. A crash in it is that
// repository's failure, so the batch still ends.
func syncWorkbenchRepo(ctx context.Context, git workbench.Git, path string, pull bool) (result workbench.SyncResult, err error) {
	defer safego.Catch(&err)
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if pull {
		return git.Pull(ctx, path)
	}
	return git.Fetch(ctx, path)
}

func (a *app) finishWorkbenchSync(w *workbenchState, batch *workbenchSync, item *wbSyncItem, result workbench.SyncResult, err error) {
	item.result = result
	switch {
	case errors.Is(err, context.Canceled):
		item.state = wbSyncStopped
	case err != nil:
		item.state, item.problem = wbSyncFailed, workbenchErrorText(err)
	default:
		item.state = wbSyncDone
	}
	batch.left--
	if a.workbench != w {
		return
	}
	// A fetch that failed or was stopped may have read some remotes already.
	if w.visible {
		a.refreshWorkbenchRepo(w, item.path)
	} else {
		w.forgetRead(item.path)
	}
	if batch.left > 0 {
		return
	}
	batch.cancel()
	if batch.open {
		return
	}
	kind := "success"
	if _, _, failed, _ := batch.counts(); failed > 0 {
		kind = "error"
	}
	a.notifyToast(appToast{kind: kind, title: batch.title(), description: batch.summary(),
		timeout: 8 * time.Second, keepTimeout: true, action: "Show results", onAction: func() {
			if a.workbench == w && w.sync == batch {
				batch.open = true
				redraw()
			}
		}})
}

// forgetRead makes a repository be read again when the page is next shown.
func (w *workbenchState) forgetRead(path string) {
	i := w.repoIndexByPath(path)
	if i < 0 {
		return
	}
	outdate := func(stamp *workbench.Stamp) {
		if stamp.At > 0 {
			stamp.At -= workbenchTTL + 1
		}
	}
	outdate(&w.repos[i].Meta)
	for j := range w.repos[i].Worktrees {
		outdate(&w.repos[i].Worktrees[j].Status.Stamp)
	}
}

func (w *workbenchState) stopSync() {
	if w.sync.running() {
		w.sync.cancel()
	}
}

func (a *app) workbenchSyncDialog(w *workbenchState) {
	close := func() {
		if w.sync != nil {
			w.sync.open = false
		}
	}
	a.actionDialog(func() bool { return w.sync != nil && w.sync.open }, 760, "Results of the selected repositories", close, func(_, _ ui.Element) {
		batch := w.sync
		icon := fetchIcon
		if batch.pull {
			icon = pullIcon
		}
		a.dialogHeader(icon, batch.title(), func() string {
			if batch.pull {
				return tr("Only a branch that can move straight forward is updated. Nothing is merged or rebased.")
			}
			return tr("Reads the remotes. Your branches and files stay as they are.")
		}, "Close results", close)
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Show(live(func() bool { return batch.running() }), func() { ui.Spinner() })
			ui.Text(live(batch.summary)).Style(s.TextColor(s.Palette.TextMuted))
		})
		ui.List(live(func() []*wbSyncItem { return batch.items }), func(item *wbSyncItem) string { return item.path }, func(item *wbSyncItem, _ ui.ListRow) {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(6, 4)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Text(item.name).Style(s.SingleLine(true), s.NoShrink(true), s.MaxWidth(280))
					ui.Text(item.path).Style(s.SingleLine(true), s.MinWidth(0), smallText(1), s.TextColor(s.Palette.TextMuted)).TooltipTruncated()
				})
				ui.Text(live(func() string { return item.text(batch.pull) })).Selectable().Style(s.Width(s.Fill), smallText(1), s.Dynamic(live(func() s.Attr {
					switch {
					case item.state == wbSyncFailed:
						return s.TextColor(s.Palette.Danger)
					case item.state == wbSyncDone && item.result.Outcome.Skipped():
						return s.TextColor(s.Palette.Warning)
					}
					return s.TextColor(s.Palette.TextMuted)
				})))
			})
		}).Style(s.Height(float32(min(len(batch.items)*50+60, 470))), s.MinHeight(0))
		wbRule()
		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.NoShrink(true), s.Gap(10)).Children(func() {
			ui.Show(live(func() bool { return batch.running() }), func() {
				dialogSecondaryButton(tr("Stop")).Label(tr("Stop the remaining repositories")).OnClick(handler(w.stopSync))
			})
			ui.Show(live(func() bool { _, _, failed, _ := batch.counts(); return !batch.running() && failed > 0 }), func() {
				dialogSecondaryButton(tr("Retry failed")).OnClick(handler(func() { a.retryWorkbenchSync(w, batch) }))
			})
			navPrimaryButton(tr("Close")).Label(tr("Close the results")).OnClick(handler(close))
		})
	})
}
