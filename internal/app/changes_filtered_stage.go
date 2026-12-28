package app

import (
	"context"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// shownSectionFiles are the files of the staged or the changes section that
// the list is showing, and whether a search or a filter leaves some out. The
// header actions and the "a" key act on these: Stage All with "file2" in the
// search box must not stage the files the box hides.
func (a *app) shownSectionFiles(staged bool) (files []repository.File, narrowed bool) {
	query := strings.TrimSpace(a.fileSearch)
	if query == "" && !a.changesFileFiltersActive() {
		return nil, false
	}
	return a.sectionFiles(staged), true
}

// sectionFiles are the files the staged or the changes section lists. A file
// staged in part is in both.
func (a *app) sectionFiles(staged bool) (files []repository.File) {
	query := strings.TrimSpace(a.fileSearch)
	for _, file := range a.visibleReviewFiles(a.snapshot.Files) {
		if file.HasMergeConflicts || file.JJConflict {
			continue
		}
		if !pathMatches(query, file.Path) && !pathMatches(query, file.PreviousPath) {
			continue
		}
		if staged {
			if !file.Staged {
				continue
			}
		} else if !file.Unstaged || (a.ignoreUntracked && !file.Tracked) {
			continue
		}
		files = append(files, file)
	}
	return files
}

// stageAllShown stages every change, or only the files the list shows while a
// search or a filter narrows it.
func (a *app) stageAllShown() {
	files, narrowed := a.shownSectionFiles(false)
	taken := files
	if !narrowed {
		taken = a.snapshot.Files
	}
	a.beforeStaging(taken, func() { a.stageShown(files, narrowed) })
}

func (a *app) stageShown(files []repository.File, narrowed bool) {
	if !narrowed {
		all := a.snapshot.Files
		a.actionPlan = tr("Staging all changes")
		a.beginRepositoryAction("", func(ctx context.Context, s repository.Session) error {
			return requireChangesSession(s).StageAll(ctx)
		}, func() {
			a.notifyStaged(all, func() { a.notifyUndoable(tr("Staged all changes")) })
		})
		return
	}
	if len(files) == 0 {
		return
	}
	count := len(files)
	a.actionPlan = trf("Staging %d files", count)
	a.beginRepositoryAction("", func(ctx context.Context, s repository.Session) error {
		return requireChangesSession(s).StageFiles(ctx, files)
	}, func() {
		a.notifyStaged(files, func() { a.notifyUndoable(trf("Staged %d matching file%s", count, pluralS(count))) })
	})
}

// notifyStaged reports a stage that Git accepted, after the status was read
// again. git add can succeed and still leave a file unstaged: two names that
// differ only in letter case share one file on a case-insensitive disk, and a
// submodule's own changes are not the parent's to stage. done, the success
// notice, is only for when nothing was left behind.
func (a *app) notifyStaged(files []repository.File, done func()) {
	asked := make(map[string]bool, len(files))
	for _, file := range files {
		if file.Unstaged && !file.HasMergeConflicts {
			asked[file.Path] = true
		}
	}
	left := 0
	listed := make(map[string]bool, len(a.snapshot.Files))
	for _, file := range a.snapshot.Files {
		listed[file.Path] = true
		if file.PreviousPath != "" {
			listed[file.PreviousPath] = true
		}
		if asked[file.Path] && file.Unstaged && !file.HasMergeConflicts {
			left++
		}
	}
	if left == 0 {
		// Git lists a file whose line endings alone differ, and finds nothing to
		// stage once it has converted them: the file leaves the list. Say so, or
		// it looks as if the stage had skipped it.
		same := 0
		for _, file := range files {
			if asked[file.Path] && !file.Staged && !listed[file.Path] {
				same++
			}
		}
		if same > 0 {
			title := trf("Staged %d files; %d had nothing to stage", len(asked)-same, same)
			a.noteLatestChange(title)
			toast := appToast{kind: "info", title: title, timeout: 12 * time.Second,
				description: tr("Git listed them as changed, but they match the last commit once their line endings are converted.")}
			if same < len(asked) {
				toast = a.undoableToast(toast)
			}
			a.pendingToasts = append(a.pendingToasts, toast)
			return
		}
		done()
		return
	}
	toast := appToast{
		kind:        "error",
		title:       trf("Not staged: %d files", left),
		description: tr("Git left them unstaged. This happens when names differ only in letter case on this disk, or a submodule has changes of its own."),
		timeout:     12 * time.Second,
	}
	if left < len(asked) {
		toast = a.undoableToast(toast)
	}
	a.pendingToasts = append(a.pendingToasts, toast)
}

// skippedFilesNamed is how many of the files left out a notice names.
const skippedFilesNamed = 5

// notifySkippedFiles reports the files Git could not read while it staged the
// others, which Undo takes back.
func (a *app) notifySkippedFiles(files []string) {
	named := strings.Join(files[:min(len(files), skippedFilesNamed)], "\n")
	if len(files) > skippedFilesNamed {
		named += "\n…"
	}
	a.pendingToasts = append(a.pendingToasts, a.undoableToast(appToast{
		kind:        "error",
		title:       trf("Not staged: %d files", len(files)),
		description: tr("Git could not read these, and staged the others. Change their owner or permissions, then stage again.") + "\n" + named,
		moreActions: []appToastAction{{label: "View log", onAction: a.openGitCommandLog}},
		timeout:     20 * time.Second,
	}))
}

// unstageAllShown is stageAllShown for the staged section.
func (a *app) unstageAllShown() {
	files, narrowed := a.shownSectionFiles(true)
	if !narrowed {
		a.actionPlan = tr("Unstaging all changes")
		a.beginRepositoryAction("", func(ctx context.Context, s repository.Session) error {
			return requireChangesSession(s).UnstageAll(ctx)
		}, func() { a.notifyUndoable(tr("Unstaged all changes")) })
		return
	}
	if len(files) == 0 {
		return
	}
	count := len(files)
	a.actionPlan = trf("Unstaging %d files", count)
	a.beginRepositoryAction("", func(ctx context.Context, s repository.Session) error {
		return requireChangesSession(s).UnstageFiles(ctx, files)
	}, func() { a.notifyUndoable(trf("Unstaged %d matching file%s", count, pluralS(count))) })
}

// toggleStageAllShown is the "a" key: it unstages what is staged, and stages
// everything when nothing is. With a search or a filter it looks only at the
// files the list shows, so pressing it never reaches the ones that are hidden.
func (a *app) toggleStageAllShown() {
	if shown, narrowed := a.shownSectionFiles(true); narrowed {
		if len(shown) > 0 {
			a.askUnstageAll(shown)
			return
		}
		a.stageAllShown()
		return
	}
	if hasStagedFiles(a.snapshot.Files) {
		a.askUnstageAll(a.snapshot.Files)
		return
	}
	a.stageAllShown()
}

// askUnstageAll unstages at once, unless a file has only a part of it staged:
// that choice of lines is work, and one key must not mix it up again.
func (a *app) askUnstageAll(files []repository.File) {
	parts := partlyStaged(files, "Only a part of these files is staged, and that choice is lost:")
	if parts == "" {
		a.unstageAllShown()
		return
	}
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title: "Unstage all", message: "Unstage all changes?", detail: strings.TrimSpace(parts),
		confirmLabel: "Unstage all", run: a.unstageAllShown,
	})
}
