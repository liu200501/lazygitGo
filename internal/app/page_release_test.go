package app

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A hidden tab keeps none of the diffs and pictures its pages read, and names
// none as read, so that the pages read them again when they are shown.
func TestHiddenTabGivesUpWhatItsPagesRead(t *testing.T) {
	a := newApp(fakeOpener{})
	diff := &editor.DiffState{}
	a.diffKey, a.diffPatch, a.diffState = "file", "patch", diff
	a.commitDiffHash, a.commitDiffPatch, a.commitDiffState = "c", "patch", diff
	a.branchCommitDiffHash, a.branchCommitDiffState = "b", diff
	a.stashDiffHash, a.stashDiffState = "s", diff
	a.worktreeChanges.diffHash, a.worktreeChanges.diffState = "w", diff
	a.compare.diffKey, a.compare.diffState = "k", diff
	a.compare.commits.diffHash, a.compare.commits.diffState = "k", diff
	a.commentPictures.add("picture", make([]byte, 1000))
	a.selectedCommit, a.selectedStash = 3, 2

	a.releaseHidden()

	for name, held := range map[string]*editor.DiffState{
		"file": a.diffState, "last file": a.diffStale, "commit": a.commitDiffState, "branch": a.branchCommitDiffState,
		"stash": a.stashDiffState, "worktree": a.worktreeChanges.diffState, "compare": a.compare.diffState,
		"compared commit": a.compare.commits.diffState,
	} {
		if held != nil {
			t.Errorf("the %s diff is still held", name)
		}
	}
	if read := a.diffKey + a.commitDiffHash + a.branchCommitDiffHash + a.stashDiffHash + a.worktreeChanges.diffHash +
		a.compare.diffKey + a.compare.commits.diffHash; read != "" {
		t.Errorf("%q still counts as read", read)
	}
	if _, ok := a.commentPictures.get("picture"); ok || a.commentPictures.size != 0 {
		t.Error("the pictures of comments are still held")
	}
	if a.selectedCommit != 3 || a.selectedStash != 2 {
		t.Errorf("the choices went too: commit %d, stash %d", a.selectedCommit, a.selectedStash)
	}
}

// What is being worked on is not dropped with the rest.
func TestHiddenTabKeepsADiffAtWork(t *testing.T) {
	for name, begin := range map[string]func(a *app){
		"lines picked": func(a *app) { a.lineSelectMode = true },
		"file editor":  func(a *app) { a.fileEditing = true },
		"diff editor":  func(a *app) { a.diffEdit.diff = a.diffState },
		"an action":    func(a *app) { a.actionBusy = true },
		"unsaved text": func(a *app) {
			a.snapshot.Files = []repository.File{{Path: "f", Unstaged: true}}
			a.changeRows, a.selectedFile = a.changeRowsFrom(a.snapshot.Files), 0
			for i, row := range a.changeRows {
				if row.file.Path == "f" {
					a.selectedFile = i
				}
			}
			a.diffEdit.on = map[string]bool{"f": true}
		},
	} {
		a := newApp(fakeOpener{})
		a.diffKey, a.diffState = "f", &editor.DiffState{}
		begin(a)
		a.releaseHidden()
		if a.diffState == nil || a.diffKey == "" {
			t.Errorf("%s: the diff was dropped", name)
		}
	}
}
