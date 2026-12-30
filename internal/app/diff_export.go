package app

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// chooseSavePath asks the desktop where to save a file, with the folder, the
// name and the ask before overwriting a file the desktop's own. It is a seam
// so a test can name a path without opening a dialog.
var chooseSavePath = func(opts mygo.SaveDialogOptions) (string, error) {
	return mygo.Dialog.Save(opts)
}

// patchDialogDefaultPath is always local. A remote POSIX repository root must
// never be handed to the desktop's native file chooser.
func (a *app) patchDialogDefaultPath(name string) string {
	if a.location.IsRemote() {
		return name
	}
	if name == "" {
		return a.snapshot.Root
	}
	return filepath.Join(a.snapshot.Root, name)
}

// exportDiffButton saves the diff on screen to a file: the patch as Git
// printed it, so it can be kept, sent, or applied elsewhere. It is disabled
// while the pane shows no diff.
func (a *app) exportDiffButton() {
	iconButton("Save diff", "Save this diff to a file", exportIcon, func() bool {
		shown, ok := a.activeDiff()
		return !ok || shown.patch == ""
	}, a.exportDiff)
}

// exportDiff asks where to save the diff the active pane shows and writes it
// there. The dialog is the desktop's own, so the folder, the name, and the
// overwrite are its business; a cancel leaves everything as it was.
func (a *app) exportDiff() {
	shown, ok := a.activeDiff()
	if !ok || shown.patch == "" {
		return
	}
	if a.downloadChosenWork() {
		return
	}
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Save diff"),
		DefaultPath: a.patchDialogDefaultPath(diffFileName(shown)),
		ButtonLabel: tr("Save"),
		Filters: []mygo.FileFilter{
			{Name: tr("Patch files"), Extensions: []string{"patch", "diff"}},
		},
	}
	go func() {
		defer a.recoverBackground()
		a.writePatch(opts, shown.patch)
	}()
}

// saveCommitFileDiff saves one file's change in commit, whatever file the
// pane shows and however it shows it.
func (a *app) saveCommitFileDiff(commit repository.Commit, file repository.CommitFile) {
	session := a.session
	if session == nil {
		return
	}
	a.saveFileDiff(file.Path, func(ctx context.Context) (string, error) {
		return requireHistorySession(session).CommitFilePatch(ctx, commit, file)
	})
}

type stashFilePatchSession interface {
	StashFilePatch(context.Context, int, repository.CommitFile) (string, error)
}

// saveStashFileDiff is saveCommitFileDiff for a file of saved work.
func (a *app) saveStashFileDiff(stash repository.Stash, file repository.CommitFile) {
	patcher, ok := a.session.(stashFilePatchSession)
	if !ok {
		return
	}
	a.saveFileDiff(file.Path, func(ctx context.Context) (string, error) {
		index, err := stashIndexNow(ctx, a.session, stash)
		if err != nil {
			return "", err
		}
		return patcher.StashFilePatch(ctx, index, file)
	})
}

// saveFileDiff reads a file's patch and then asks where to save it.
func (a *app) saveFileDiff(path string, read func(context.Context) (string, error)) {
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Save diff"),
		DefaultPath: a.patchDialogDefaultPath(diffFileName(shownDiff{path: path})),
		ButtonLabel: tr("Save"),
		Filters: []mygo.FileFilter{
			{Name: tr("Patch files"), Extensions: []string{"patch", "diff"}},
		},
	}
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		patch, err := read(ctx)
		if err != nil {
			a.update(func() { a.notify("error", "Could not save the diff", safeError(err)) })
			return
		}
		a.writePatch(opts, patch)
	}()
}

// exportCompareDiffButton downloads Git's complete comparison, not a patch
// assembled from the file viewer. It stays independent of the selected file.
func (a *app) exportCompareDiffButton() {
	iconButton("Save comparison diff", "Download every change between these refs as a patch", exportIcon, func() bool {
		return a.compare.appliedFrom == "" || len(a.compare.files) == 0 ||
			a.compare.filesLoading || a.compare.wholeDiffLoading
	}, a.exportCompareDiff)
}

func (a *app) exportCompareDiff() {
	if a.session == nil || a.compare.appliedFrom == "" || len(a.compare.files) == 0 ||
		a.compare.filesLoading || a.compare.wholeDiffLoading {
		return
	}
	a.compare.wholeDiffLoading = true
	session := a.session
	from, to, options := a.compareFilesFrom(), a.compareFilesTo(), a.compare.appliedOptions
	generation, token := a.generation, a.compare.token
	opts := mygo.SaveDialogOptions{
		Parent:      a.window,
		Title:       tr("Save comparison diff"),
		DefaultPath: a.patchDialogDefaultPath("comparison.patch"),
		ButtonLabel: tr("Save"),
		Filters: []mygo.FileFilter{
			{Name: tr("Patch files"), Extensions: []string{"patch", "diff"}},
		},
	}
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		// The place is asked for first, so the dialog opens at once however
		// large the comparison is, and the patch is then written as Git makes it.
		target, err := chooseSavePath(opts)
		if err == nil && target != "" {
			err = writeFileWhole(target, func(out io.Writer) error {
				if writer, ok := session.(comparePatchWriter); ok {
					return writer.WriteComparePatch(ctx, from, to, out)
				}
				diff, err := requireHistorySession(session).CompareDiff(ctx, from, to, options)
				if err == nil {
					_, err = io.WriteString(out, diff.Patch)
				}
				return err
			})
		}
		a.update(func() {
			if generation == a.generation && token == a.compare.token {
				a.compare.wholeDiffLoading = false
			}
			switch {
			case err != nil:
				a.notify("error", "Could not save the diff", safeError(err))
			case target != "":
				a.notifySaved("Saved the diff", target)
			}
		})
	}()
}

type comparePatchWriter interface {
	WriteComparePatch(context.Context, string, string, io.Writer) error
}

// writePatch runs off the UI goroutine: both the desktop dialog and file write
// may block. Canceling the dialog leaves no file and raises no notification.
func (a *app) writePatch(opts mygo.SaveDialogOptions, patch string) {
	a.writePatchBytes(opts, []byte(patch))
}

func (a *app) writePatchBytes(opts mygo.SaveDialogOptions, patch []byte) {
	defer a.recoverBackground()
	path, err := chooseSavePath(opts)
	if err != nil {
		a.update(func() {
			a.notify("error", "Could not save the diff", safeError(err))
		})
		return
	}
	if path == "" {
		return
	}
	if err := os.WriteFile(path, patch, 0o644); err != nil {
		a.update(func() {
			a.notify("error", "Could not save the diff", safeError(err))
		})
		return
	}
	a.update(func() {
		a.notifySaved("Saved the diff", path)
	})
}

// diffFileName names the file a saved diff starts as: the changed file's own
// name with a .patch extension, so a folder can hold several of them without
// one silently replacing another.
func diffFileName(shown shownDiff) string {
	name := filepath.Base(shown.path)
	if name == "." || name == string(filepath.Separator) || name == "" {
		name = "diff"
	}
	return name + ".patch"
}

// downloadChosenWork saves the whole of what a stash or commit detail shows,
// not just the file chosen in it, named after the stash or the commit's title.
// It reports false where the pane shows neither, and the chosen file's own diff
// is saved as before.
func (a *app) downloadChosenWork() bool {
	if a.fileHistoryOpen || a.session == nil {
		return false
	}
	var commit repository.Commit
	switch a.workspaceTab {
	case sectionStash:
		if a.selectedStash < 0 || a.selectedStash >= len(a.snapshot.Stashes) {
			return false
		}
		a.downloadStashPatch(a.snapshot.Stashes[a.selectedStash])
		return true
	case sectionHistory, sectionGraph:
		commits := a.visibleCommits()
		if a.selectedCommit < 0 || a.selectedCommit >= len(commits) {
			return false
		}
		commit = commits[a.selectedCommit]
	case sectionTags:
		commit = a.tagDetails.detail.Commit
	case sectionReflog:
		if a.selectedReflog < 0 || a.selectedReflog >= len(a.snapshot.Reflog) {
			return false
		}
		commit = a.snapshot.Reflog[a.selectedReflog]
	case sectionBranches:
		if a.selectedBranchCommit < 0 || a.selectedBranchCommit >= len(a.branchCommits) {
			return false
		}
		commit = a.branchCommits[a.selectedBranchCommit]
	default:
		return false
	}
	patcher, ok := a.session.(overviewPatchSession)
	if !ok || commit.Hash == "" {
		return false
	}
	a.downloadWholePatch(commit.Subject, func(ctx context.Context) (string, error) {
		return patcher.CommitPatch(ctx, commit)
	})
	return true
}
