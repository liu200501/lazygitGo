package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// worktreeCreateSession records the worktree creation options a test drives.
type worktreeCreateSession struct {
	fakeSession
	options chan repository.WorktreeCreateOptions
}

func (s *worktreeCreateSession) CreateWorktree(_ context.Context, options repository.WorktreeCreateOptions) error {
	s.options <- options
	return nil
}

type openResult struct {
	snapshot repository.Snapshot
	err      error
}

type fakeOpener struct {
	result         openResult
	release        <-chan struct{}
	calls          *callRecorder
	patch          string
	conflictStages repository.ConflictStages
	mediaPair      repository.MediaPair
	// initErr makes the picker's offer to initialize a folder fail, as a
	// folder the user may not write to does.
	initErr error
}

func (f fakeOpener) Init(_ context.Context, path string) error {
	f.calls.record("init:" + path)
	return f.initErr
}

func (f fakeOpener) Open(context.Context, string) (repository.Session, error) {
	if f.release != nil {
		<-f.release
	}
	if f.result.err != nil {
		return nil, f.result.err
	}
	return fakeSession{snapshot: f.result.snapshot, calls: f.calls, patch: f.patch, conflictStages: f.conflictStages, mediaPair: f.mediaPair}, nil
}

type fakeSession struct {
	snapshot       repository.Snapshot
	patch          string
	conflictStages repository.ConflictStages
	mediaPair      repository.MediaPair
	mediaErr       error
	reviewed       map[string]bool
	reviewErr      error
	// foreignAuthors is what UnpushedForeignAuthors answers.
	foreignAuthors []string
	// gitHooksVerifyErr is what VerifyGitHooks answers.
	gitHooksVerifyErr error
	// gitPlan is what the Git hook files run, as SetGitHooks left it.
	gitPlan *repository.GitHookPlan
	// calls records what the fake was asked to do, for tests that click an
	// action and assert it reached the session. Nil records nothing.
	calls *callRecorder
	// commandLog is what the command log modal reads, nil when a test does
	// not open it.
	commandLog *repository.CommandLog
}

// callRecorder is the calls a fakeSession recorded, safe to read from the
// test's goroutine while the app's actions write to it.
type callRecorder struct {
	mu    sync.Mutex
	calls []string
	// stamps answers StampFiles, nil for files nothing writes to.
	stamps func() repository.FileStamps
	// searches are the filters commit searches were asked for, kept apart from
	// calls so that tests comparing the call list are not disturbed.
	searches []repository.CommitFilter
}

func (r *callRecorder) recordSearch(filter repository.CommitFilter) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.searches = append(r.searches, filter)
}

func (r *callRecorder) record(call string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, call)
}

func (r *callRecorder) all() []string {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.calls...)
}

func (r *callRecorder) has(call string) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, got := range r.calls {
		if got == call {
			return true
		}
	}
	return false
}

func (f fakeSession) Snapshot(context.Context) (repository.Snapshot, error) {
	return f.snapshot, nil
}

func (f fakeSession) ReviewedFiles(context.Context, []repository.File) (map[string]bool, error) {
	if f.reviewErr != nil {
		return nil, f.reviewErr
	}
	reviewed := make(map[string]bool, len(f.reviewed))
	for path, marked := range f.reviewed {
		reviewed[path] = marked
	}
	return reviewed, nil
}

func (f fakeSession) SetFileReviewed(_ context.Context, file repository.File, reviewed bool) error {
	f.calls.record("review:" + file.Path + ":" + strconv.FormatBool(reviewed))
	return f.reviewErr
}

func (f fakeSession) ConflictStages(context.Context, repository.File) (repository.ConflictStages, error) {
	return f.conflictStages, nil
}

func (f fakeSession) Media(context.Context, repository.MediaRequest) (repository.MediaPair, error) {
	return f.mediaPair, f.mediaErr
}

func (f fakeSession) Diff(_ context.Context, file repository.File, options repository.DiffOptions) (repository.Diff, error) {
	side := "unstaged"
	if file.Staged && !file.Unstaged {
		side = "staged"
	}
	f.calls.record("diff:" + file.Path + ":" + side)
	if !file.Tracked {
		return repository.Diff{Patch: fakeNewFilePatch, Kind: "Untracked"}, nil
	}
	if f.patch != "" {
		kind := "Unstaged"
		if side == "staged" {
			kind = "Staged"
		}
		return repository.Diff{Patch: f.patch, Kind: kind}, nil
	}
	kind := "Unstaged"
	if side == "staged" {
		kind = "Staged"
	}
	return repository.Diff{Patch: fakeWorkingTreePatch, Kind: kind}, nil
}

// fakeWorkingTreePatch is the diff the fake session shows for a tracked file:
// two changes in one hunk, so a test can select one and leave the other.
const fakeWorkingTreePatch = `diff --git a/changed.txt b/changed.txt
index 1111111..2222222 100644
--- a/changed.txt
+++ b/changed.txt
@@ -1,4 +1,4 @@
 one
-two
+TWO
 three
-four
+FOUR
`

// fakeNewFilePatch is the diff git shows for a file it does not know: the
// patch that adds it, so a test can select one of its lines.
const fakeNewFilePatch = `diff --git a/new.txt b/new.txt
new file mode 100644
index 0000000..3333333
--- /dev/null
+++ b/new.txt
@@ -0,0 +1,2 @@
+first
+second
`

func (f fakeSession) Stage(_ context.Context, file repository.File) error {
	f.calls.record("stage:" + file.Path)
	return nil
}

func (f fakeSession) Unstage(_ context.Context, file repository.File) error {
	f.calls.record("unstage:" + file.Path)
	return nil
}

func (f fakeSession) ApplyCachedPatch(_ context.Context, patchText string, reverse bool) error {
	f.calls.record("apply-patch:" + strconv.FormatBool(reverse) + ":" + patchText)
	return nil
}

func (f fakeSession) ApplyWorkingTreePatch(_ context.Context, patchText string, reverse bool) error {
	f.calls.record("apply-worktree:" + strconv.FormatBool(reverse) + ":" + patchText)
	return nil
}

func (f fakeSession) PreviewPatch(_ context.Context, path string) (repository.PatchPreview, error) {
	f.calls.record("preview-patch:" + path)
	return repository.PatchPreview{Path: path, Clean: true}, nil
}

func (f fakeSession) PreviewPatchRequest(_ context.Context, request repository.PatchRequest) (repository.PatchPreview, error) {
	return repository.PatchPreview{
		Text: request.Text, Target: request.Target, Reverse: request.Reverse,
		ThreeWay: request.ThreeWay, Clean: true,
	}, nil
}

func (f fakeSession) ApplyPatch(_ context.Context, preview repository.PatchPreview) error {
	switch preview.Target {
	case repository.PatchIndex:
		f.calls.record("apply-patch:" + strconv.FormatBool(preview.Reverse) + ":" + preview.Text)
	case repository.PatchWorktree:
		if preview.Reverse {
			f.calls.record("apply-worktree:true:" + preview.Text)
		} else {
			f.calls.record("apply-patch-file:" + preview.Path)
		}
	case repository.PatchBoth:
		f.calls.record("apply-both:" + strconv.FormatBool(preview.Reverse) + ":" + preview.Text)
	}
	return nil
}

func (f fakeSession) StageAll(context.Context) error {
	f.calls.record("stage-all")
	return nil
}

func (f fakeSession) UnstageAll(context.Context) error {
	f.calls.record("unstage-all")
	return nil
}

func (f fakeSession) StageFiles(_ context.Context, files []repository.File) error {
	f.calls.record("stage-files:" + filePaths(files))
	return nil
}

func (f fakeSession) UnstageFiles(_ context.Context, files []repository.File) error {
	f.calls.record("unstage-files:" + filePaths(files))
	return nil
}

func filePaths(files []repository.File) string {
	paths := make([]string, len(files))
	for i, file := range files {
		paths[i] = file.Path
	}
	return strings.Join(paths, ",")
}

func (f fakeSession) CommitWithoutHooks(_ context.Context, summary, _ string) error {
	f.calls.record("commit-no-hooks:" + summary)
	return nil
}

func (f fakeSession) Commit(_ context.Context, summary, _ string, amend bool) error {
	f.calls.record("commit:" + summary)
	if amend {
		f.calls.record("amend:" + summary)
	}
	return nil
}

func (f fakeSession) Undo(context.Context) error {
	f.calls.record("undo")
	return nil
}

func (f fakeSession) Redo(context.Context) error {
	f.calls.record("redo")
	return nil
}

func (f fakeSession) UndoExpected(ctx context.Context, _ string) error {
	return f.Undo(ctx)
}

func (f fakeSession) RedoExpected(ctx context.Context, _ string) error {
	return f.Redo(ctx)
}

func (f fakeSession) CommitMessage(_ context.Context, commit repository.Commit) (repository.CommitMessage, error) {
	return repository.CommitMessage{Summary: commit.Subject, Description: "Existing body"}, nil
}

func (f fakeSession) RewordCommit(_ context.Context, commit repository.Commit, summary, description string) error {
	f.calls.record("reword:" + commit.Hash + ":" + summary + ":" + description)
	return nil
}

func (f fakeSession) SetCommitAuthor(_ context.Context, commit repository.Commit, author string) error {
	f.calls.record("set-author:" + commit.Hash + ":" + author)
	return nil
}

func (f fakeSession) ResetCommitAuthor(_ context.Context, commit repository.Commit) error {
	f.calls.record("reset-author:" + commit.Hash)
	return nil
}

func (f fakeSession) AddCommitCoAuthor(_ context.Context, commit repository.Commit, coAuthor string) error {
	f.calls.record("co-author:" + commit.Hash + ":" + coAuthor)
	return nil
}

func (f fakeSession) DropCommit(_ context.Context, commit repository.Commit) error {
	f.calls.record("drop:" + commit.Hash)
	return nil
}

func (f fakeSession) MoveCommit(_ context.Context, commit repository.Commit, direction repository.CommitMove) error {
	f.calls.record("move:" + strconv.Itoa(int(direction)) + ":" + commit.Hash)
	return nil
}

func (f fakeSession) CombineCommit(_ context.Context, commit repository.Commit, mode repository.CombineMode) error {
	f.calls.record("combine:" + strconv.Itoa(int(mode)) + ":" + commit.Hash)
	return nil
}

func (f fakeSession) AmendCommit(_ context.Context, commit repository.Commit) error {
	f.calls.record("amend-to:" + commit.Hash)
	return nil
}

func (f fakeSession) CreateFixupCommit(_ context.Context, commit repository.Commit) error {
	f.calls.record("fixup-for:" + commit.Hash)
	return nil
}

func (f fakeSession) ApplyFixupCommits(_ context.Context, commit repository.Commit) error {
	f.calls.record("apply-fixups:" + commit.Hash)
	return nil
}

func (f fakeSession) CleanPreview(context.Context, bool) ([]string, error) { return nil, nil }

func (f fakeSession) CleanWorktree(context.Context, bool, []string) error { return nil }

func (f fakeSession) StampFiles(context.Context, []repository.File) (repository.FileStamps, error) {
	if f.calls != nil && f.calls.stamps != nil {
		return f.calls.stamps(), nil
	}
	return nil, nil
}

func (f fakeSession) DiscardUnstaged(_ context.Context, files []repository.File) error {
	for _, file := range files {
		f.calls.record("discard-unstaged:" + file.Path)
	}
	return nil
}

func (f fakeSession) RestoreUnstaged(context.Context) error { return nil }

func (f fakeSession) DiscardFiles(ctx context.Context, files []repository.File) error {
	for _, file := range files {
		if err := f.Discard(ctx, file); err != nil {
			return err
		}
	}
	return nil
}

func (f fakeSession) WorkSnapshots(context.Context) ([]repository.WorkSnapshot, error) {
	return f.snapshot.WorkSnapshots, nil
}

func (f fakeSession) CreateCheckpoint(_ context.Context, name string) (repository.WorkSnapshot, error) {
	f.calls.record("checkpoint:" + name)
	return repository.WorkSnapshot{ID: "checkpoint", Kind: repository.CheckpointSnapshotKind, Name: name}, nil
}

func (f fakeSession) RestoreWorkSnapshot(_ context.Context, snapshot repository.WorkSnapshot) error {
	f.calls.record("restore-snapshot:" + snapshot.ID)
	return nil
}

func (f fakeSession) DeleteWorkSnapshot(_ context.Context, snapshot repository.WorkSnapshot) error {
	f.calls.record("delete-snapshot:" + snapshot.ID)
	return nil
}

func (f fakeSession) Operations(context.Context) ([]repository.OperationRecord, error) {
	return f.snapshot.Operations, nil
}

func (f fakeSession) DeleteOperation(_ context.Context, id string) error {
	f.calls.record("delete-operation:" + id)
	return nil
}

func (f fakeSession) UndoOperation(_ context.Context, id string) error {
	f.calls.record("undo-operation:" + id)
	return nil
}

func (f fakeSession) Discard(_ context.Context, file repository.File) error {
	f.calls.record("discard:" + file.Path)
	return nil
}

func (f fakeSession) IgnoreFile(_ context.Context, file repository.File) error {
	f.calls.record("ignore:" + file.Path)
	return nil
}

func (f fakeSession) ExcludeFile(_ context.Context, file repository.File) error {
	f.calls.record("exclude:" + file.Path)
	return nil
}

func (f fakeSession) CheckoutBranch(_ context.Context, name string) error {
	f.calls.record("checkout:" + name)
	return nil
}

func (f fakeSession) CheckoutCommit(_ context.Context, commit repository.Commit) error {
	f.calls.record("checkout-commit:" + commit.Hash)
	return nil
}

func (f fakeSession) ForceCheckoutCommit(_ context.Context, commit repository.Commit) error {
	f.calls.record("force-checkout-commit:" + commit.Hash)
	return nil
}

func (f fakeSession) CreateBranch(_ context.Context, name, base string) error {
	f.calls.record("branch:" + name + ":" + base)
	return nil
}

func (f fakeSession) DeleteBranch(_ context.Context, name string, force bool) error {
	f.calls.record("delete-branch:" + name + ":" + strconv.FormatBool(force))
	if strings.HasPrefix(name, "refuse-") {
		return errors.New("delete branch: branch " + name + " is checked out in a worktree")
	}
	if !force && strings.HasPrefix(name, "unmerged-") {
		return errors.New("branch " + name + " is not fully merged; use force deletion to discard its commits")
	}
	return nil
}

func (f fakeSession) RenameBranch(_ context.Context, name, next string) error {
	f.calls.record("rename:" + name + ">" + next)
	return nil
}

func (f fakeSession) MergeBranch(_ context.Context, name string) error {
	f.calls.record("merge:" + name)
	return nil
}

func (f fakeSession) MergeBranchWith(_ context.Context, name string, method repository.MergeMethod) error {
	if method == repository.MergeSquash {
		f.calls.record("merge-squash:" + name)
	}
	return nil
}

func (f fakeSession) TagDetails(_ context.Context, name string) (repository.TagDetails, error) {
	for _, commit := range f.snapshot.Commits {
		for _, tag := range commit.Tags() {
			if tag == name {
				head := f.snapshot.HeadHash
				if head == "" && f.snapshot.Branch != "" {
					head = commit.Hash
				}
				relation := repository.TagRelationContained
				if head == "" {
					relation = repository.TagRelationUnborn
				} else if head == commit.Hash {
					relation = repository.TagRelationSame
				}
				return repository.TagDetails{Name: name, ObjectHash: commit.Hash, Commit: commit,
					HeadHash: head, Relation: relation}, nil
			}
		}
	}
	if len(f.snapshot.Commits) > 0 {
		commit := f.snapshot.Commits[0]
		return repository.TagDetails{Name: name, ObjectHash: commit.Hash, Commit: commit,
			HeadHash: f.snapshot.HeadHash, Relation: repository.TagRelationSame}, nil
	}
	return repository.TagDetails{}, fmt.Errorf("tag %s has no target commit", name)
}

func (f fakeSession) MergeTag(_ context.Context, name, target, head string) error {
	f.calls.record("merge-tag:" + name + ":" + target + ":" + head)
	return nil
}

func (f fakeSession) Fetch(context.Context) error {
	f.calls.record("fetch")
	return nil
}

func (f fakeSession) FetchTags(context.Context) error {
	f.calls.record("fetch-tags")
	return nil
}

func (f fakeSession) FetchRemote(_ context.Context, name string) error {
	f.calls.record("fetch-remote:" + name)
	return nil
}

func (f fakeSession) Pull(context.Context) error {
	return nil
}

func (f fakeSession) PullWithStrategy(context.Context, repository.PullStrategy) error {
	return nil
}

func (f fakeSession) Push(context.Context) error {
	return nil
}

func (f fakeSession) PullBranch(_ context.Context, name string) error {
	f.calls.record("pull-branch:" + name)
	return nil
}

func (f fakeSession) FastForwardBranch(_ context.Context, name string) error {
	f.calls.record("fast-forward:" + name)
	return nil
}

func (f fakeSession) RebaseOntoBranch(_ context.Context, name string) error {
	f.calls.record("rebase-onto:" + name)
	return nil
}

func (f fakeSession) ForceCheckoutBranch(_ context.Context, name string) error {
	f.calls.record("force-checkout:" + name)
	return nil
}

func (f fakeSession) SetUpstream(_ context.Context, remote, remoteBranch, localBranch string) error {
	f.calls.record("set-upstream:" + remote + ":" + remoteBranch + ":" + localBranch)
	return nil
}

func (f fakeSession) UnsetUpstream(_ context.Context, localBranch string) error {
	f.calls.record("unset-upstream:" + localBranch)
	return nil
}

func (f fakeSession) CommandLog() *repository.CommandLog {
	return f.commandLog
}

func (f fakeSession) AddRemote(context.Context, string, string) error {
	return nil
}

func (f fakeSession) UpdateRemote(_ context.Context, oldName, newName, url string) error {
	f.calls.record("update-remote:" + oldName + ":" + newName + ":" + url)
	return nil
}

func (f fakeSession) RemoveRemote(context.Context, string) error {
	return nil
}

func (f fakeSession) CheckoutRemoteBranch(context.Context, string, string, string) error {
	return nil
}

func (f fakeSession) DeleteRemoteBranch(_ context.Context, remote, branch string) error {
	f.calls.record("delete-remote-branch:" + remote + ":" + branch)
	return nil
}

func (f fakeSession) StashSelectedFiles(_ context.Context, message string, files []repository.File, includeUntracked bool) error {
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	f.calls.record("stash-files:" + message + ":" + strings.Join(paths, ",") + ":" + strconv.FormatBool(includeUntracked))
	return nil
}

func (f fakeSession) StashPatch(_ context.Context, message, _, patchText, _ string) error {
	f.calls.record("stash-patch:" + message + ":" + patchText)
	return nil
}

func (f fakeSession) StashChanges(_ context.Context, message string, includeUntracked bool) error {
	f.calls.record("stash:" + message)
	if includeUntracked {
		f.calls.record("stash-untracked")
	}
	return nil
}

func (f fakeSession) StashKeepingIndex(_ context.Context, message string) error {
	f.calls.record("stash-keep-index:" + message)
	return nil
}

func (f fakeSession) StashFilesKeepingIndex(_ context.Context, message string, files []repository.File) error {
	f.calls.record(fmt.Sprintf("stash-files-keep-index:%d:%s", len(files), message))
	return nil
}

func (f fakeSession) SaveFilesToStash(_ context.Context, message string, files []repository.File) error {
	f.calls.record(fmt.Sprintf("save-to-stash:%d:%s", len(files), message))
	return nil
}

func (f fakeSession) StashUnstagedChanges(_ context.Context, message string) error {
	f.calls.record("stash-unstaged:" + message)
	return nil
}

func (f fakeSession) StashStagedChanges(_ context.Context, message string) error {
	f.calls.record("stash-staged:" + message)
	return nil
}

func (f fakeSession) ApplyStash(_ context.Context, index int, pop bool) error {
	f.calls.record("stash-apply:" + strconv.Itoa(index) + ":" + strconv.FormatBool(pop))
	return nil
}

func (f fakeSession) RenameStash(context.Context, int, string) error {
	return nil
}

func (f fakeSession) DropStash(_ context.Context, index int) error {
	f.calls.record("stash-drop:" + strconv.Itoa(index))
	return nil
}

func (f fakeSession) ApplyStashFile(_ context.Context, index int, file repository.CommitFile) error {
	f.calls.record("stash-apply-file:" + strconv.Itoa(index) + ":" + file.Path)
	return nil
}

func (f fakeSession) DiscardStashFile(_ context.Context, index int, file repository.CommitFile, name string) error {
	f.calls.record("stash-discard-file:" + strconv.Itoa(index) + ":" + file.Path + ":" + name)
	return nil
}

func (f fakeSession) StashFiles(_ context.Context, index int) ([]repository.CommitFile, error) {
	f.calls.record("stash-files:" + strconv.Itoa(index))
	return []repository.CommitFile{
		{Path: "one.txt", Status: "M"},
		{Path: "two.txt", Status: "A"},
	}, nil
}

func (f fakeSession) StashFileDiff(_ context.Context, index int, file repository.CommitFile, options repository.DiffOptions) (repository.Diff, error) {
	f.calls.record("stash-file-diff:" + strconv.Itoa(index) + ":" + file.Path)
	return repository.Diff{Patch: "diff --git a/" + file.Path + " b/" + file.Path +
		"\n--- a/" + file.Path + "\n+++ b/" + file.Path + "\n@@ -1 +1 @@\n-old\n+new\n",
		Kind: "Stash"}, nil
}

func (f fakeSession) CreateTag(_ context.Context, name, ref, _ string, _ bool) error {
	f.calls.record("tag:" + name + ":" + ref)
	return nil
}

func (f fakeSession) DeleteTag(context.Context, string) error {
	return nil
}

func (f fakeSession) PushTag(context.Context, string, string) error {
	return nil
}

func (f fakeSession) CherryPickCommit(_ context.Context, commit repository.Commit) error {
	f.calls.record("cherry-pick:" + commit.Hash)
	return nil
}

func (f fakeSession) RevertCommit(_ context.Context, commit repository.Commit) error {
	f.calls.record("revert:" + commit.Hash)
	return nil
}

func (f fakeSession) UndoLatestCommit(ctx context.Context, branch string, commit repository.Commit, mode repository.ResetMode) error {
	f.calls.record("undo-latest-branch:" + branch)
	return f.ResetToCommit(ctx, repository.Commit{Hash: commit.Parents[0]}, mode)
}

func (f fakeSession) ResetToCommit(ctx context.Context, commit repository.Commit, mode repository.ResetMode) error {
	f.calls.record("reset-" + string(mode) + ":" + commit.Hash)
	return nil
}

func (f fakeSession) ResolveConflict(_ context.Context, file repository.File, current bool) error {
	side := "incoming"
	if current {
		side = "current"
	}
	f.calls.record("resolve:" + file.Path + ":" + side)
	return nil
}

func (f fakeSession) ContinueOperation(context.Context) error {
	f.calls.record("continue")
	return nil
}

func (f fakeSession) AbortOperation(context.Context) error {
	return nil
}

func (f fakeSession) CreateWorktree(context.Context, repository.WorktreeCreateOptions) error {
	return nil
}

func (f fakeSession) ResolveCommit(_ context.Context, ref string) (string, error) {
	f.calls.record("resolve-commit:" + ref)
	return f.snapshot.HeadHash, nil
}

func (f fakeSession) DeleteWorktree(_ context.Context, path string, force bool) error {
	f.calls.record("delete-worktree:" + path + ":" + strconv.FormatBool(force))
	return nil
}

func (f fakeSession) MoveWorktree(_ context.Context, oldPath, newPath string, force bool) error {
	f.calls.record("move-worktree:" + oldPath + ":" + newPath + ":" + strconv.FormatBool(force))
	return nil
}

func (f fakeSession) FetchWorktree(_ context.Context, path string) error {
	f.calls.record("fetch-worktree:" + path)
	return nil
}

func (f fakeSession) PullWorktree(_ context.Context, path string) error {
	f.calls.record("pull-worktree:" + path)
	return nil
}

func (f fakeSession) LockWorktree(_ context.Context, path string, reason string) error {
	f.calls.record("lock-worktree:" + path + ":" + reason)
	return nil
}

func (f fakeSession) UnlockWorktree(_ context.Context, path string) error {
	f.calls.record("unlock-worktree:" + path)
	return nil
}

func (f fakeSession) SparseCheckoutPaths(context.Context, string) ([]string, error) {
	return []string{"src/server"}, nil
}

func (f fakeSession) SetSparseCheckout(_ context.Context, path string, paths []string) error {
	f.calls.record("sparse:" + path + ":" + strings.Join(paths, ","))
	return nil
}

func (f fakeSession) PreviewPruneWorktrees(context.Context, string) ([]string, error) {
	return []string{"Removing stale worktree record"}, nil
}

func (f fakeSession) PruneWorktrees(context.Context, string) error {
	f.calls.record("prune-worktrees")
	return nil
}

func (f fakeSession) CopyIgnoredFiles(context.Context, string, []string) (repository.WorktreeCopyResult, error) {
	return repository.WorktreeCopyResult{}, nil
}

func (f fakeSession) TransferChanges(context.Context, string, bool) error {
	f.calls.record("transfer-changes")
	return nil
}

func (f fakeSession) BranchUnmergedCommits(context.Context, string) (int, error) { return 0, nil }

func (f fakeSession) RepairWorktrees(context.Context, []string) error {
	f.calls.record("repair-worktrees")
	return nil
}

func (f fakeSession) AddSubmodule(_ context.Context, name, path, url string) error {
	f.calls.record("add-submodule:" + name + ":" + path + ":" + url)
	return nil
}

func (f fakeSession) UpdateSubmodule(context.Context, string) error {
	return nil
}

func (f fakeSession) DeleteSubmodule(context.Context, string) error {
	return nil
}

func (f fakeSession) BlameFile(_ context.Context, file repository.File) ([]repository.BlameLine, error) {
	f.calls.record("blame-file:" + file.Path)
	return []repository.BlameLine{{Hash: "a1b2c3d4e5f60718", Author: "Ada", Date: "2026-01-01", Text: "changed"}}, nil
}

func (f fakeSession) BlameWorkingTreeFile(_ context.Context, path string) ([]repository.BlameLine, error) {
	f.calls.record("blame-working-tree:" + path)
	return []repository.BlameLine{{Hash: "a1b2c3d4e5f60718", Author: "Ada", Date: "2026-01-01", Text: "changed"}}, nil
}

func (f fakeSession) BlameFileRevision(_ context.Context, revision, path string) (repository.RevisionBlame, error) {
	f.calls.record("blame-revision:" + revision + ":" + path)
	return repository.RevisionBlame{}, nil
}

func (f fakeSession) CommitFiles(_ context.Context, commit repository.Commit) ([]repository.CommitFile, error) {
	f.calls.record("commit-files:" + commit.Hash)
	// Two files, so a test can choose the second and see the diff move.
	return []repository.CommitFile{
		{Path: "one.txt", Status: "M", LinesAdded: 8, LinesDeleted: 2},
		{Path: "two.txt", Status: "M", LinesAdded: 1, LinesDeleted: 9},
	}, nil
}

func (f fakeSession) CommitFilesWithoutStats(ctx context.Context, commit repository.Commit) ([]repository.CommitFile, error) {
	return f.CommitFiles(ctx, commit)
}

func (f fakeSession) CommitFileDiff(_ context.Context, commit repository.Commit, file repository.CommitFile, options repository.DiffOptions) (repository.Diff, error) {
	f.calls.record("commit-file-diff:" + commit.Hash + ":" + file.Path)
	return repository.Diff{NewText: "changed\n", Kind: "Commit"}, nil
}

func (f fakeSession) CommitFilePatch(_ context.Context, commit repository.Commit, file repository.CommitFile) (string, error) {
	f.calls.record("commit-file-patch:" + commit.Hash + ":" + file.Path)
	return fakeWorkingTreePatch, nil
}

func (f fakeSession) WorkingTreeFilePatch(_ context.Context, file repository.File) (string, error) {
	f.calls.record("working-tree-file-patch:" + file.Path)
	return fakeWorkingTreePatch, nil
}

func (f fakeSession) PreviewPatchText(context.Context, string) (repository.PatchPreview, error) {
	return repository.PatchPreview{}, errors.New("in-memory patch preview is not configured")
}

func (f fakeSession) RestoreCommitFile(_ context.Context, commit repository.Commit, file repository.CommitFile) error {
	f.calls.record("restore:" + commit.Hash + ":" + file.Path)
	return nil
}

func (f fakeSession) CompareFiles(_ context.Context, from, to string, options repository.DiffOptions) ([]repository.CommitFile, error) {
	f.calls.record("compare-files:" + from + ":" + to + ":" +
		strconv.FormatBool(options.IgnoreWhitespace) + ":" + strconv.Itoa(options.ContextLines))
	return []repository.CommitFile{
		{Path: "compare-one.txt", Status: "M", LinesAdded: 2, LinesDeleted: 1},
		{Path: "compare-two.txt", Status: "M", LinesAdded: 1, LinesDeleted: 2},
	}, nil
}

func (f fakeSession) CompareDiff(_ context.Context, from, to string, options repository.DiffOptions) (repository.Diff, error) {
	f.calls.record("compare-diff:" + from + ":" + to + ":" +
		strconv.FormatBool(options.IgnoreWhitespace) + ":" + strconv.Itoa(options.ContextLines))
	return repository.Diff{Patch: fakeWorkingTreePatch, Kind: "Compare"}, nil
}

func (f fakeSession) CompareFileDiff(_ context.Context, from, to string, file repository.CommitFile, options repository.DiffOptions) (repository.Diff, error) {
	f.calls.record("compare-file-diff:" + from + ":" + to + ":" + file.Path + ":" +
		strconv.FormatBool(options.IgnoreWhitespace) + ":" + strconv.Itoa(options.ContextLines))
	return repository.Diff{Patch: fakeWorkingTreePatch, Kind: "Compare"}, nil
}

// BranchCommits answers with the snapshot's commits: a test fixture describes
// the branch it browses, not a second history.
func (f fakeSession) BranchCommits(context.Context, string, int) ([]repository.Commit, error) {
	return f.snapshot.Commits, nil
}

// SearchCommits narrows the snapshot's commits as a repository would, so a
// test can drive the filter modal without a second fixture.
func (f fakeSession) SearchCommits(_ context.Context, filter repository.CommitFilter) ([]repository.Commit, error) {
	f.calls.record("search-commits")
	f.calls.recordSearch(filter)
	query := strings.ToLower(strings.TrimSpace(filter.Query))
	author := strings.ToLower(strings.TrimSpace(filter.Author))
	commits := make([]repository.Commit, 0, len(f.snapshot.Commits))
	for _, commit := range f.snapshot.Commits {
		if query != "" &&
			!strings.Contains(strings.ToLower(commit.Subject), query) &&
			!strings.Contains(strings.ToLower(commit.Hash), query) &&
			!strings.Contains(strings.ToLower(commit.ShortHash), query) {
			continue
		}
		if author != "" &&
			!strings.Contains(strings.ToLower(commit.AuthorName), author) &&
			!strings.Contains(strings.ToLower(commit.AuthorEmail), author) {
			continue
		}
		commits = append(commits, commit)
		if filter.Limit > 0 && len(commits) == filter.Limit {
			break
		}
	}
	return commits, nil
}

// Authors lists the snapshot's distinct author names, sorted as Git's log
// supplies them to the filter.
func (f fakeSession) Authors(context.Context) ([]string, error) {
	seen := make(map[string]struct{})
	authors := make([]string, 0, 4)
	for _, commit := range f.snapshot.Commits {
		if commit.AuthorName == "" {
			continue
		}
		if _, ok := seen[commit.AuthorName]; ok {
			continue
		}
		seen[commit.AuthorName] = struct{}{}
		authors = append(authors, commit.AuthorName)
	}
	sort.Strings(authors)
	return authors, nil
}

// FileCommits answers with the snapshot's commits, as BranchCommits does: a
// fixture does not describe a file's own history. It honors the page asked
// for, as a repository does.
func (f fakeSession) FileCommits(_ context.Context, path string, limit, skip int) ([]repository.Commit, error) {
	f.calls.record("file-commits:" + path)
	commits := f.snapshot.Commits
	if skip >= len(commits) {
		return nil, nil
	}
	commits = commits[skip:]
	if limit > 0 && limit < len(commits) {
		commits = commits[:limit]
	}
	return commits, nil
}

func (f fakeSession) FileCommitsIncluding(ctx context.Context, path, _ string, limit, skip int) ([]repository.Commit, error) {
	return f.FileCommits(ctx, path, limit, skip)
}

// RecentCommits pages the snapshot's commits the way a repository does, so a
// test can describe a history longer than the first page.
func (f fakeSession) RecentCommits(_ context.Context, limit, skip int) ([]repository.Commit, error) {
	f.calls.record("recent-commits")
	commits := f.snapshot.Commits
	if skip >= len(commits) {
		return nil, nil
	}
	commits = commits[skip:]
	if limit > 0 && limit < len(commits) {
		commits = commits[:limit]
	}
	return commits, nil
}

// updates collects the updates an app asks for, for the test to run on its
// own goroutine: MyGo's Window.Update runs them on the UI loop, and running
// them where they come from races with the frame building the view.
type updates struct {
	mu   sync.Mutex
	fns  []func()
	done chan struct{}
}

func newUpdates() *updates {
	return &updates{done: make(chan struct{}, 8)}
}

func (u *updates) update(fn func()) {
	u.mu.Lock()
	u.fns = append(u.fns, fn)
	// Updates coalesce a redraw wakeup in the real UI loop. Keep every
	// function above, but never let repeated background reads block one
	// another merely because the test has not returned to its frame loop.
	select {
	case u.done <- struct{}{}:
	default:
	}
	u.mu.Unlock()
}

// waitForUpdate waits for one update and runs it, as the UI loop would, before
// the next frame.
// waitForHistory runs updates until the page has read its recent history. An
// update that ran meanwhile may not be the read's, so one flush is not enough.
func (u *updates) waitForHistory(t *testing.T, a *app) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for u.flushPending(); a.historyLoading; u.flushPending() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the recent history")
		}
		time.Sleep(time.Millisecond)
	}
}

func (u *updates) waitForUpdate(t *testing.T) {
	t.Helper()
	u.waitForUpdateWithin(t, 10*time.Second)
}

// awaitUpdate runs the next updates if any come within limit.
func (u *updates) awaitUpdate(limit time.Duration) {
	if u.flushPending() {
		return
	}
	select {
	case <-u.done:
		u.runPending()
	case <-time.After(limit):
	}
}

func (u *updates) waitForUpdateWithin(t *testing.T, limit time.Duration) {
	t.Helper()
	if u.flushPending() {
		return
	}
	// Real Git/index writes and race-instrumented UI work can briefly exceed
	// two seconds on a busy CI runner. Keep a hard bound without turning
	// scheduling delays into false assertion failures.
	select {
	case <-u.done:
	case <-time.After(limit):
		t.Fatal("timed out waiting for an update")
	}
	u.runPending()
}

// waitForPending waits for a known publication batch without assuming that
// every callback has a distinct redraw wake. It is for tests that must prove
// all stale callbacks were delivered before they inspect guarded state.
func (u *updates) waitForPending(t *testing.T, count int) {
	t.Helper()
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	for {
		u.mu.Lock()
		pending := len(u.fns)
		u.mu.Unlock()
		if pending >= count {
			u.flushPending()
			return
		}
		select {
		case <-u.done:
		case <-timer.C:
			t.Fatalf("timed out waiting for %d pending updates (have %d)", count, pending)
		}
	}
}

// flushPending runs callbacks whose coalesced notification may already have
// been consumed by an earlier wait. It returns false when no callback is due.
func (u *updates) flushPending() bool {
	u.mu.Lock()
	for {
		select {
		case <-u.done:
			continue
		default:
		}
		break
	}
	fns := u.fns
	u.fns = nil
	u.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
	return len(fns) != 0
}

func (u *updates) runPending() {
	u.mu.Lock()
	fns := u.fns
	u.fns = nil
	u.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

func (f fakeSession) ForcePushWithLease(context.Context) error {
	f.calls.record("force-push-with-lease")
	return nil
}

func (f fakeSession) CherryPickCommits(_ context.Context, commits []repository.Commit) error {
	for _, c := range commits {
		f.calls.record("batch-cherry-pick:" + c.Hash)
	}
	return nil
}

func (f fakeSession) EditCommitRange(_ context.Context, commits []repository.Commit, action repository.CommitRangeAction) error {
	f.calls.record("batch-edit:" + string(action))
	return nil
}

// These stubs keep the shared test session current with the expanded
// repository Session interface. Individual feature tests assert the recorded
// calls; most UI tests only need the shared snapshot.
func (f fakeSession) PushFollowTags(context.Context) error {
	f.calls.record("push-follow-tags")
	return nil
}

func (f fakeSession) PushAllTags(context.Context) error {
	f.calls.record("push-all-tags")
	return nil
}

func (f fakeSession) UnpushedForeignAuthors(context.Context) ([]string, error) {
	return f.foreignAuthors, nil
}

func (f fakeSession) StackedBranches(context.Context) ([]string, error) {
	return nil, nil
}

func (f fakeSession) PushStack(_ context.Context, branches []string) error {
	f.calls.record("push-stack:" + strings.Join(branches, ","))
	return nil
}

func (f fakeSession) FetchPrune(context.Context) error {
	f.calls.record("fetch-prune")
	return nil
}

func (f fakeSession) DeleteRemoteTag(_ context.Context, remote, name string) error {
	f.calls.record("delete-remote-tag:" + remote + ":" + name)
	return nil
}

func (f fakeSession) UpdateSubmodules(_ context.Context, paths []string, recursive, remote bool) error {
	f.calls.record("update-submodules:" + strings.Join(paths, ",") +
		":recursive=" + strconv.FormatBool(recursive) + ":remote=" + strconv.FormatBool(remote))
	return nil
}

func (f fakeSession) SyncSubmodules(_ context.Context, paths []string) error {
	f.calls.record("sync-submodules:" + strings.Join(paths, ","))
	return nil
}

func (f fakeSession) AmendCommitRange(_ context.Context, commits []repository.Commit, attribute repository.CommitAttribute, value string) error {
	hashes := make([]string, 0, len(commits))
	for _, commit := range commits {
		hashes = append(hashes, commit.Hash)
	}
	f.calls.record("amend-range:" + string(attribute) + ":" + strings.Join(hashes, ",") + ":" + value)
	return nil
}

func (f fakeSession) PreviewCommitDates(_ context.Context, commits []repository.Commit, change repository.CommitDateChange) (repository.CommitDatePreview, error) {
	preview := repository.CommitDatePreview{Rewritten: len(commits)}
	for _, commit := range commits {
		preview.Lines = append(preview.Lines, repository.CommitDateLine{Hash: commit.Hash, ShortHash: commit.ShortHash, Subject: commit.Subject,
			AuthorBefore: time.Unix(commit.UnixTimestamp, 0), AuthorAfter: time.Unix(commit.UnixTimestamp, 0).Add(change.Shift),
			CommitterBefore: time.Unix(commit.UnixTimestamp, 0), CommitterAfter: time.Unix(commit.UnixTimestamp, 0).Add(change.Shift)})
	}
	preview.RemoteBranches = []string{"origin/main"}
	return preview, nil
}

func (f fakeSession) SetCommitDates(_ context.Context, commits []repository.Commit, change repository.CommitDateChange) error {
	hashes := make([]string, 0, len(commits))
	for _, commit := range commits {
		hashes = append(hashes, commit.Hash)
	}
	f.calls.record("set-dates:" + string(change.Mode) + ":" + string(change.Fields) + ":" + change.Shift.String() + ":" + strings.Join(hashes, ","))
	return nil
}

func (f fakeSession) RevertCommits(_ context.Context, commits []repository.Commit) error {
	hashes := make([]string, 0, len(commits))
	for _, commit := range commits {
		hashes = append(hashes, commit.Hash)
	}
	f.calls.record("revert-commits:" + strings.Join(hashes, ","))
	return nil
}

func (f fakeSession) SetSubmoduleURL(_ context.Context, path, url string) error {
	f.calls.record("submodule-url:" + path + ":" + url)
	return nil
}

func (f fakeSession) DeinitSubmodules(_ context.Context, paths []string) error {
	f.calls.record("submodule-deinit:" + strings.Join(paths, ","))
	return nil
}

func (f fakeSession) BisectStart(_ context.Context, badRef, goodRef string) error {
	f.calls.record("bisect-start:" + badRef + ":" + goodRef)
	return nil
}

func (f fakeSession) BisectMark(_ context.Context, term, ref string) (string, error) {
	f.calls.record("bisect-mark:" + term + ":" + ref)
	return "", nil
}

func (f fakeSession) BisectReset(context.Context) error {
	f.calls.record("bisect-reset")
	return nil
}

func (f fakeSession) MoveUnpushedCommits(_ context.Context, name string) (int, error) {
	f.calls.record("move-unpushed:" + name)
	return 0, nil
}

func (f fakeSession) EditCommit(_ context.Context, commit repository.Commit) error {
	f.calls.record("edit-commit:" + commit.Hash)
	return nil
}

func (f fakeSession) ExportPatches(_ context.Context, commits []repository.Commit, directory string) ([]string, error) {
	f.calls.record("export-patches:" + directory)
	return nil, nil
}

func (f fakeSession) AmPatch(_ context.Context, name string, content []byte) error {
	f.calls.record("am-patch:" + name)
	return nil
}

func (f fakeSession) PullRequestTool(context.Context) (string, error) {
	return "gh", nil
}

func (f fakeSession) OpenPullRequest(_ context.Context, branch string) (string, error) {
	f.calls.record("open-pr:" + branch)
	return "https://example.com/pull/42", nil
}

func (f fakeSession) CheckPullRequestReady(context.Context) error {
	return nil
}

// pump draws frames and runs the updates that arrive, as the UI loop would,
// until the condition holds. A test that clicked something whose work runs in
// the background cannot know how many updates it takes: on a machine with few
// cores the work gets its turn late, and one flush before the check is a guess.
func (u *updates) pump(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		u.flushPending()
		redraw()
		tt.Frame()
		finishFrames(tt)
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		select {
		case <-u.done:
			u.runPending()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func (f fakeSession) GitHooksStatus(context.Context, string) (repository.GitHooksStatus, error) {
	st := repository.GitHooksStatus{Dir: "/repo/.git/hooks"}
	for _, name := range repository.GitHookNames {
		file := repository.GitHookFile{Name: name, Path: "/repo/.git/hooks/" + name, State: repository.GitHookMissing}
		if f.gitPlan != nil && len((*f.gitPlan)[name]) > 0 {
			file.State, file.Hooks = repository.GitHookOurs, append([]string(nil), (*f.gitPlan)[name]...)
		}
		st.Files = append(st.Files, file)
	}
	return st, nil
}

func (f fakeSession) SetGitHooks(_ context.Context, binary string, plan repository.GitHookPlan) error {
	var parts []string
	for _, name := range repository.GitHookNames {
		parts = append(parts, name+"="+strings.Join(plan[name], "+"))
	}
	f.calls.record("git-hooks-set:" + binary + ":" + strings.Join(parts, ","))
	if f.gitPlan != nil {
		*f.gitPlan = plan
	}
	return nil
}

func (f fakeSession) VerifyGitHooks(context.Context) error {
	f.calls.record("git-hooks-verify")
	return f.gitHooksVerifyErr
}
