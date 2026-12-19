package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// largeCommitState is what the info badge of a capped file list knows about its
// commit: how many files it changes, and whether they are being loaded.
type largeCommitState struct {
	// seen and skipped say, from the commit's list when it first appeared,
	// whether its lines were not counted.
	seen    bool
	skipped bool
	// opened is how many files had their lines counted by being opened, and
	// addedLines and deletedLines are their totals.
	opened       int
	addedLines   int
	deletedLines int
	total        int
	counting     bool
	counted      bool
	loading      bool
	err          string
	open         bool
	// blocked keeps the popover shut after it was dismissed until the pointer
	// has left the badge, so it does not open again under the pointer.
	blocked bool
	// hovered says pointing opened the popover and no click has taken it.
	hovered bool
}

const largeCommitCountTimeout = 8 * time.Second

func (a *app) largeCommitFor(hash string) *largeCommitState {
	if a.largeCommitsGeneration != a.generation || a.largeCommits == nil {
		a.largeCommits = map[string]*largeCommitState{}
		a.largeCommitsGeneration = a.generation
	}
	state := a.largeCommits[hash]
	if state == nil {
		state = &largeCommitState{}
		a.largeCommits[hash] = state
	}
	return state
}

// countLargeCommit reads how many files the commit changes, once, off the UI
// thread: the number decides whether a button to load them is offered at all.
func (a *app) countLargeCommit(commit repository.Commit, state *largeCommitState) {
	counter, ok := a.session.(repository.CommitFileCountSession)
	if !ok || state.counting || state.counted {
		return
	}
	state.counting = true
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		countCtx, cancel := context.WithTimeout(ctx, largeCommitCountTimeout)
		count, err := counter.CommitFileCount(countCtx, commit)
		cancel()
		if ctx.Err() != nil {
			return
		}
		a.updateChanged(func() bool {
			if generation != a.generation {
				return false
			}
			state.counting = false
			state.counted = true
			if err == nil {
				state.total = count
			}
			return a.commitDetailsVisible() || a.workspaceTab == sectionBranches
		})
	}()
}

// canLoadAllFiles says the commit has few enough files to be loaded whole. Past
// repository.LoadAllCommitFilesLimit no button is ever offered.
func (a *app) canLoadAllFiles(state *largeCommitState) bool {
	_, ok := a.session.(repository.AllCommitFilesSession)
	return ok && state.counted && state.total > 0 && state.total <= repository.LoadAllCommitFilesLimit
}

// loadAllCommitFiles lists every file of the commit with its lines, in place of
// the capped list, keeping the chosen file chosen.
func (a *app) loadAllCommitFiles(commit repository.Commit, state *largeCommitState, view commitDetailViewState) {
	all, ok := a.session.(repository.AllCommitFilesSession)
	if !ok || state.loading {
		return
	}
	state.loading = true
	state.err = ""
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		files, err := all.CommitFilesAll(ctx, commit)
		if ctx.Err() != nil {
			return
		}
		a.updateChanged(func() bool {
			if generation != a.generation {
				return false
			}
			state.loading = false
			if err != nil {
				state.err = safeError(err)
				return true
			}
			state.skipped = false
			if *view.filesHash != commit.Hash {
				return false
			}
			chosen := ""
			if index := *view.selectedFile; index >= 0 && index < len(*view.files) {
				chosen = (*view.files)[index].Path
			}
			*view.files = files
			for index, file := range files {
				if file.Path == chosen {
					*view.selectedFile = index
					break
				}
			}
			state.open = false
			return true
		})
	}()
}

// largeCommitBadge is the info mark beside a file list's count when the commit
// was too big to count the lines of. Pointing at it says why and, for a commit
// of up to repository.LoadAllCommitFilesLimit files, offers to load them all.
func (a *app) largeCommitBadge(commit repository.Commit, files []repository.CommitFile, view commitDetailViewState) {
	if len(files) == 0 {
		return
	}
	state := a.largeCommitFor(commit.Hash)
	if !state.seen {
		state.seen, state.skipped = true, files[0].LinesSkipped
	}
	if !state.skipped {
		return
	}
	ui.Watch(uiRevision().Get, func(_, _ int) { a.countLargeCommit(commit, state) })
	badge := navButtonBase().Label(tr("Lines not counted")).HasPopup(ui.PopupDialog).
		Expanded(liveBool(func() bool { return state.open }))
	badge.Style(s.Padding(2), themed(func(t *ui.Theme) s.Attr { return s.Of(s.Radius(t.Radius), s.Hover(s.Background(t.SurfaceHover))) }))
	badge.Children(func() { ui.Icon(infoIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Warning)) })
	// What the files opened so far added and deleted, in total.
	ui.Show(live(func() bool { return state.opened > 0 }), func() {
		ui.Row().Style(s.Gap(5), s.Align(s.Center), s.NoShrink(true)).
			Tooltip(live(func() string { return trf("Lines of the %d files opened so far", state.opened) })).
			Children(func() {
				ui.Text(live(func() string { return fmt.Sprintf("+%d", state.addedLines) })).Style(s.TextColor(s.Palette.Success), smallText(1))
				ui.Text(live(func() string { return fmt.Sprintf("−%d", state.deletedLines) })).Style(s.TextColor(s.Palette.Danger), smallText(1))
			})
	})
	badge.OnHover(safeEvent(func(in bool) {
		switch {
		case !in:
			state.blocked = false
		case !state.blocked && !state.open:
			state.open, state.hovered = true, true
			redraw()
		}
	}))
	// A click keeps what pointing opened; the next one closes it.
	badge.OnClick(handler(func() {
		keep := !state.open || state.hovered
		state.open, state.hovered, state.blocked = keep, false, !keep
	}))
	ui.Popover(badge, bind(&state.open), func(panel ui.Element) {
		panel.Role(ui.RoleDialog).Label(tr("Lines not counted")).Style(s.Width(340), s.Gap(8), s.Padding(12))
		muted := s.TextColor(s.Palette.TextMuted)
		ui.Text(tr("Lines not counted")).Style(s.FontWeight(s.Bold), smallText(-1))
		type counted struct {
			total, opened, added, deleted   int
			counting, loading, canLoad, all bool
			err                             string
		}
		ui.DynamicOn(live(func() counted {
			return counted{state.total, state.opened, state.addedLines, state.deletedLines,
				state.counting, state.loading, a.canLoadAllFiles(state), state.counted, state.err}
		}), func(now counted) {
			switch {
			case now.total > 0:
				ui.Text(trf("This commit changes %d files. The diff is too big to calculate, so their lines are not shown.", now.total)).Style(muted)
			case now.counting:
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner().Label(tr("Counting files"))
					ui.Text(tr("Counting files…")).Style(muted)
				})
			default:
				ui.Text(trf("This commit changes %d files. The diff is too big to calculate, so their lines are not shown.", len(files))).Style(muted)
			}
			ui.Text(tr("Open a file to see its lines: they are counted as you go.")).Style(muted, smallText(1))
			if now.opened > 0 {
				ui.Text(trf("%d files opened so far: +%d −%d", now.opened, now.added, now.deleted)).Style(s.FontWeight(s.Bold), smallText(1))
			}
			switch {
			case now.canLoad && now.loading:
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner().Label(tr("Loading changed files"))
					ui.Text(tr("Loading changed files…")).Style(muted)
				})
			case now.canLoad:
				navPrimaryButton(trf("Count the lines of all %d files", now.total)).
					OnClick(handler(func() { a.loadAllCommitFiles(commit, state, view) }))
			case now.all && now.total > repository.LoadAllCommitFilesLimit:
				ui.Text(trf("Lines are never counted for a commit of more than %d files.", repository.LoadAllCommitFilesLimit)).Style(muted, smallText(1))
			}
			if now.err != "" {
				ui.Text(now.err).Style(s.TextColor(s.Palette.Danger))
			}
		})
	})
}

// countPatchLines is the lines a file's patch adds and deletes.
func countPatchLines(patch string) (added, deleted int) {
	inHunk := false
	for len(patch) > 0 {
		line := patch
		if end := strings.IndexByte(patch, '\n'); end >= 0 {
			line, patch = patch[:end], patch[end+1:]
		} else {
			patch = ""
		}
		switch {
		case strings.HasPrefix(line, "@@"):
			inHunk = true
		case !inHunk:
		case strings.HasPrefix(line, "+"):
			added++
		case strings.HasPrefix(line, "-"):
			deleted++
		}
	}
	return added, deleted
}

// noteFileLines is called with the patch of a file just opened. A commit too big
// to count the lines of still has them for the files looked at: they are read
// anyway, so the file's row shows them from then on, and the commit keeps a total
// of the files opened so far.
func (a *app) noteFileLines(hash string, files *[]repository.CommitFile, path, patch string) {
	for i := range *files {
		file := &(*files)[i]
		if file.Path != path {
			continue
		}
		if !file.LinesSkipped {
			return
		}
		added, deleted := countPatchLines(patch)
		file.LinesAdded, file.LinesDeleted, file.LinesSkipped = added, deleted, false
		state := a.largeCommitFor(hash)
		state.opened++
		state.addedLines += added
		state.deletedLines += deleted
		return
	}
}
