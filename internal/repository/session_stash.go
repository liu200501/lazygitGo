package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/jesseduffield/lazygit/pkg/commands/models"
)

func (s *gitSession) StashChanges(ctx context.Context, message string, includeUntracked bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message = strings.TrimSpace(message)
	if message == "" {
		message = "Desktop stash"
	}
	return s.withWorkspaceMutation(ctx, OperationStashSave, "Stash "+message, false, func() (failed error) {
		remark, err := s.unmarkIntentToAdd()
		if err != nil {
			return err
		}
		defer func() { failed = errors.Join(failed, remark()) }()
		before := s.topStash()
		if includeUntracked {
			err = s.git.Stash.StashIncludeUntrackedChanges(message)
		} else {
			err = s.git.Stash.Push(message)
		}
		if err != nil {
			return fmt.Errorf("stash changes: %w", err)
		}
		return s.requireNewStash(before)
	}, s.changesCapture("Stash "+message, true))
}

func (s *gitSession) StashSelectedFiles(ctx context.Context, message string, files []File, includeUntracked bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("stash selected files: no files chosen")
	}
	message = strings.TrimSpace(message)
	if message == "" {
		message = "Desktop stash"
	}
	// A chosen file Git does not track yet can only be stashed with
	// --include-untracked, and choosing it already says so. The pathspec keeps
	// the flag from sweeping up any other untracked file.
	// A staged rename has no old path left in the index for git to match, so
	// the rename is first taken out of the index: the old name shows as
	// deleted and the new one as untracked, and both can then be stashed.
	var unstageFirst []string
	for _, file := range files {
		if !file.Tracked {
			includeUntracked = true
		}
		if file.PreviousPath != "" && file.Staged {
			unstageFirst = append(unstageFirst, file.PreviousPath, file.Path)
			includeUntracked = true
		}
		// A staged deletion is not in the index either: git saves the stash and
		// then fails to clear it, so it is taken back out first too.
		if file.PreviousPath == "" && file.Staged && strings.HasPrefix(file.Status, "D") {
			unstageFirst = append(unstageFirst, file.Path)
		}
	}
	args := []string{"git", "stash", "push", "-m", message}
	if includeUntracked {
		args = append(args, "--include-untracked")
	}
	args = append(args, "--")
	seen := map[string]bool{}
	for _, file := range files {
		for _, path := range []string{file.Path, file.PreviousPath} {
			if path == "" || seen[path] {
				continue
			}
			seen[path] = true
			args = append(args, ":(literal)"+path)
		}
	}
	return s.withWorkspaceMutation(ctx, OperationStashSave, "Stash "+message, false, func() (failed error) {
		remark, err := s.unmarkIntentToAdd()
		if err != nil {
			return err
		}
		defer func() { failed = errors.Join(failed, remark()) }()
		if len(unstageFirst) > 0 {
			reset := append([]string{"git", "--literal-pathspecs", "reset", "-q", "--"}, unstageFirst...)
			if output, err := s.cmd.New(reset).RunWithOutput(); err != nil {
				return fmt.Errorf("unstage the renamed files: %w: %s", err, strings.TrimSpace(output))
			}
		}
		return s.pushSelectedStash(args, seen)
	}, s.changesCapture("Stash "+message, true))
}

// StashPatch saves only the selected unstaged changes. The patches are relative
// to the index version of path and to the current working tree respectively.
// All index writes use a temporary index.
func (s *gitSession) StashPatch(ctx context.Context, message, path, patchText, removalPatch string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(patchText) == "" || strings.TrimSpace(removalPatch) == "" {
		return fmt.Errorf("stash selected lines: empty patch")
	}
	message = strings.TrimSpace(message)
	if message == "" {
		message = "Desktop selected-line stash"
	}
	return s.withWorkspaceMutation(ctx, OperationStashSave, "Stash "+message, false, func() error {
		return s.performStashPatch(ctx, message, path, patchText, removalPatch)
	}, s.changesCapture("Stash "+message, true))
}

func (s *gitSession) performStashPatch(ctx context.Context, message, path, patchText, removalPatch string) error {
	base, err := s.gitText("rev-parse", "--verify", "HEAD")
	if err != nil {
		return fmt.Errorf("stash selected lines: HEAD is required")
	}
	patchName, removePatch, err := s.temporaryFile("lazygitgo-stash-*.patch", []byte(patchText), 0o600)
	if err != nil {
		return err
	}
	defer removePatch()
	indexName, removeIndex, err := s.temporaryFile("lazygitgo-stash-index-", nil, 0o600)
	if err != nil {
		return err
	}
	defer removeIndex()
	// Git creates the temporary index itself.
	if err := s.fileService().Remove(indexName); err != nil && !os.IsNotExist(err) {
		return err
	}
	env := []string{"GIT_INDEX_FILE=" + indexName}
	if output, err := s.cmd.New([]string{"git", "read-tree", base}).AddEnvVars(env...).RunWithOutput(); err != nil {
		return fmt.Errorf("stash selected lines: prepare temporary index: %w: %s", err, strings.TrimSpace(output))
	}
	identity := []string{
		"GIT_AUTHOR_NAME=lazygitGo", "GIT_AUTHOR_EMAIL=recovery@localhost",
		"GIT_COMMITTER_NAME=lazygitGo", "GIT_COMMITTER_EMAIL=recovery@localhost",
	}
	base, baseTree, err := s.selectedLineStashBase(base, path, env, identity)
	if err != nil {
		return err
	}
	// A full untracked-file diff retains Git's new-file header. Store it in the
	// third parent so applying the stash restores it as untracked.
	untracked := strings.Contains(patchText, "\nnew file mode ")
	if untracked {
		if output, err := s.cmd.New([]string{"git", "read-tree", "--empty"}).AddEnvVars(env...).RunWithOutput(); err != nil {
			return fmt.Errorf("stash selected lines: prepare untracked tree: %w: %s", err, strings.TrimSpace(output))
		}
	}
	if output, err := s.cmd.New([]string{"git", "apply", "--cached", "--recount", "--whitespace=nowarn", patchName}).AddEnvVars(env...).RunWithOutput(); err != nil {
		return fmt.Errorf("stash selected lines: apply to temporary index: %w: %s", err, strings.TrimSpace(output))
	}
	tree, err := s.cmd.New([]string{"git", "write-tree"}).AddEnvVars(env...).RunWithOutput()
	if err != nil {
		return fmt.Errorf("stash selected lines: write tree: %w: %s", err, strings.TrimSpace(tree))
	}
	indexCommit, err := s.cmd.New([]string{"git", "commit-tree", baseTree, "-p", base, "-m", "lazygitGo selected-line stash index"}).AddEnvVars(identity...).RunWithOutput()
	if err != nil {
		return fmt.Errorf("stash selected lines: write index: %w: %s", err, strings.TrimSpace(indexCommit))
	}
	worktreeTree := strings.TrimSpace(tree)
	parents := []string{"-p", base, "-p", strings.TrimSpace(indexCommit)}
	if untracked {
		untrackedCommit, err := s.cmd.New([]string{"git", "commit-tree", worktreeTree, "-m", "lazygitGo selected-line stash untracked file"}).AddEnvVars(identity...).RunWithOutput()
		if err != nil {
			return fmt.Errorf("stash selected lines: write untracked commit: %w: %s", err, strings.TrimSpace(untrackedCommit))
		}
		worktreeTree = baseTree
		parents = append(parents, "-p", strings.TrimSpace(untrackedCommit))
	}
	args := append([]string{"git", "commit-tree", worktreeTree}, parents...)
	commit, err := s.cmd.New(append(args, "-m", message)).AddEnvVars(identity...).RunWithOutput()
	if err != nil {
		return fmt.Errorf("stash selected lines: write commit: %w: %s", err, strings.TrimSpace(commit))
	}
	if output, err := s.cmd.New([]string{"git", "stash", "store", "-m", message, strings.TrimSpace(commit)}).RunWithOutput(); err != nil {
		return fmt.Errorf("stash selected lines: store: %w: %s", err, strings.TrimSpace(output))
	}
	if err := s.applyWorkingTreePatch(ctx, removalPatch, true); err != nil {
		return fmt.Errorf("selected lines were saved, but could not be removed from the working tree: %w", err)
	}
	return nil
}

// selectedLineStashBase puts the path's staged version in both stash parents
// when it differs from HEAD. Git then shows and reapplies only the selected
// delta, including when its context depends on staged lines.
func (s *gitSession) selectedLineStashBase(head, path string, indexEnv, identity []string) (string, string, error) {
	staged, stderr, err := s.readGit([]string{
		"git", "diff", "--cached", "--binary", "--no-renames", "--no-ext-diff", "--no-textconv", "--no-color",
		"--src-prefix=a/", "--dst-prefix=b/", head, "--", ":(literal)" + path,
	})
	if err != nil {
		return "", "", fmt.Errorf("stash selected lines: read staged version: %w: %s", err, strings.TrimSpace(stderr))
	}
	if staged == "" {
		tree, err := s.gitText("rev-parse", head+"^{tree}")
		return head, tree, err
	}
	name, cleanup, err := s.temporaryFile("lazygitgo-stash-base-*.patch", []byte(staged), 0o600)
	if err != nil {
		return "", "", err
	}
	defer cleanup()
	if output, err := s.cmd.New([]string{"git", "apply", "--cached", "--whitespace=nowarn", name}).AddEnvVars(indexEnv...).RunWithOutput(); err != nil {
		return "", "", fmt.Errorf("stash selected lines: prepare staged version: %w: %s", err, strings.TrimSpace(output))
	}
	tree, err := s.cmd.New([]string{"git", "write-tree"}).AddEnvVars(indexEnv...).RunWithOutput()
	if err != nil {
		return "", "", fmt.Errorf("stash selected lines: write base tree: %w: %s", err, strings.TrimSpace(tree))
	}
	tree = strings.TrimSpace(tree)
	base, err := s.cmd.New([]string{"git", "commit-tree", tree, "-p", head, "-m", "lazygitGo selected-line stash base"}).AddEnvVars(identity...).RunWithOutput()
	if err != nil {
		return "", "", fmt.Errorf("stash selected lines: write base commit: %w: %s", err, strings.TrimSpace(base))
	}
	return strings.TrimSpace(base), tree, nil
}

func (s *gitSession) StashStagedChanges(ctx context.Context, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message = strings.TrimSpace(message)
	if message == "" {
		message = "Desktop stash"
	}
	return s.withWorkspaceMutation(ctx, OperationStashSave, "Stash "+message, false, func() error {
		before, stateErr := s.changeState()
		top := s.topStash()
		if err := s.saveStagedChanges(message); err != nil {
			// Git saves the entry first and can then fail to take the changes out
			// of the files, when one was changed again after staging. Nothing
			// left the files, so the entry is only a confusing second copy.
			saved := s.topStash()
			after, afterErr := s.changeState()
			if stateErr == nil && afterErr == nil && after == before && saved != "" && saved != top {
				if dropErr := s.git.Stash.Drop(0); dropErr == nil {
					return errors.New("stash staged changes: a staged file was changed again after staging, so git cannot take only the staged part out of it. Nothing was changed")
				}
			}
			return fmt.Errorf("stash staged changes: %w", err)
		}
		return nil
	}, s.changesCapture("Stash "+message, true))
}

// changeState is everything an index or working tree change would show up in.
func (s *gitSession) changeState() (string, error) {
	var state strings.Builder
	for _, args := range [][]string{
		{"git", "status", "--porcelain=v1", "-z", "--untracked-files=all"},
		{"git", "diff", "--binary", "--no-ext-diff"},
		{"git", "diff", "--binary", "--no-ext-diff", "--cached"},
	} {
		output, err := s.cmd.New(args).RunWithOutput()
		if err != nil {
			return "", err
		}
		state.WriteString(output)
		state.WriteByte(0)
	}
	return state.String(), nil
}

func (s *gitSession) topStash() string {
	hash, err := s.gitText("rev-parse", "--verify", "--quiet", "refs/stash")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(hash)
}

// applyStashKeepingStaged applies or pops a stash so that what was staged
// comes back staged. A plain apply leaves only the merged file, so a staged
// version that differed from it is gone once popped; "git stash apply --index"
// gives up as soon as anything else is staged. So the stashed staged entries
// are put back one by one, into the index only, and only where the index
// still holds what the stash was taken from.
func (s *gitSession) applyStashKeepingStaged(index int, pop bool) error {
	// Read before applying: popping drops the name, and applying stages the
	// files the stash adds.
	staged, stagedErr := s.stashedStaging(fmt.Sprintf("refs/stash@{%d}", index))
	var err error
	if pop {
		err = s.git.Stash.Pop(index)
	} else {
		err = s.git.Stash.Apply(index)
	}
	if err != nil || stagedErr != nil {
		return err
	}
	if err := s.updateIndex(staged); err != nil {
		return fmt.Errorf("the changes are back in the files, but what was staged could not be staged again: %w", err)
	}
	return nil
}

// stashedStaging is the "update-index --index-info" input that stages again
// what a stash held staged, for the paths the index has not changed since.
func (s *gitSession) stashedStaging(ref string) (string, error) {
	output, err := s.cmd.New([]string{"git", "diff-tree", "-r", "-z", "--no-renames", ref + "^1", ref + "^2"}).RunWithOutput()
	if err != nil {
		return "", err
	}
	fields := strings.Split(strings.TrimSuffix(output, "\x00"), "\x00")
	if len(fields) < 2 {
		return "", nil
	}
	list := []string{"git", "--literal-pathspecs", "ls-files", "--stage", "-z", "--"}
	for i := 1; i < len(fields); i += 2 {
		list = append(list, fields[i])
	}
	listed, err := s.cmd.New(list).RunWithOutput()
	if err != nil {
		return "", err
	}
	current := map[string]string{}
	for _, record := range strings.Split(listed, "\x00") {
		if entry, name, ok := strings.Cut(record, "\t"); ok {
			current[name] = entry
		}
	}
	// Applying stages the files a stash adds as they are in the working tree,
	// so for those that is the other state the index may be in.
	tree := []string{"git", "--literal-pathspecs", "ls-tree", "-r", "-z", ref, "--"}
	tree = append(tree, list[len(list)-len(fields)/2:]...)
	saved, err := s.cmd.New(tree).RunWithOutput()
	if err != nil {
		return "", err
	}
	added := map[string]string{}
	for _, record := range strings.Split(saved, "\x00") {
		if entry, name, ok := strings.Cut(record, "\t"); ok {
			if parts := strings.Fields(entry); len(parts) == 3 {
				added[name] = parts[0] + " " + parts[2] + " 0"
			}
		}
	}
	var input strings.Builder
	for i := 0; i+1 < len(fields); i += 2 {
		change, name := strings.Fields(strings.TrimPrefix(fields[i], ":")), fields[i+1]
		if len(change) < 5 {
			continue
		}
		base := ""
		if change[0] != "000000" {
			base = change[0] + " " + change[2] + " 0"
		}
		if current[name] != base && (base != "" || current[name] != added[name]) {
			continue
		}
		mode := change[1]
		if mode == "000000" {
			mode = "0"
		}
		fmt.Fprintf(&input, "%s %s\t%s\x00", mode, change[3], name)
	}
	return input.String(), nil
}

func (s *gitSession) ApplyStash(ctx context.Context, index int, pop bool) error {
	action := "Apply"
	if pop {
		action = "Pop"
	}
	summary := fmt.Sprintf("%s stash@{%d}", action, index)
	return s.withWorkspaceMutation(ctx, OperationStashApply, summary, false, func() (failed error) {
		// Git refuses to apply a stash over an intent-to-add entry.
		remark, err := s.unmarkIntentToAdd()
		if err != nil {
			return err
		}
		defer func() { failed = errors.Join(failed, remark()) }()
		if err := s.applyStashKeepingStaged(index, pop); err != nil {
			return fmt.Errorf("apply stash: %w", err)
		}
		return nil
	})
}

func (s *gitSession) RenameStash(ctx context.Context, index int, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(message) == "" {
		return fmt.Errorf("stash name is required")
	}
	return s.withWorkspaceMutation(ctx, OperationStashRewrite, fmt.Sprintf("Rename stash@{%d}", index), false, func() error {
		if err := s.git.Stash.Rename(index, message); err != nil {
			return fmt.Errorf("rename stash: %w", err)
		}
		return nil
	})
}

func (s *gitSession) DropStash(ctx context.Context, index int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	unlock := s.lockWorktreeMutation()
	defer unlock()
	ref := fmt.Sprintf("refs/stash@{%d}", index)
	hash, err := s.gitText("rev-parse", "--verify", ref)
	if err != nil {
		return fmt.Errorf("drop stash: read its commit: %w", err)
	}
	message, _ := s.gitText("log", "-1", "--format=%s", ref)
	if !SafetyJournalEnabled() {
		return s.deleteStashEntry(ref, strings.TrimSpace(hash))
	}
	// Dropping a stash never touches the working tree, so ignored files are
	// not at risk and are not scanned: one whose name recovery cannot record
	// would otherwise make the drop fail.
	snapshot, err := s.captureWorkSnapshotWithIgnored(ctx, RecoverySnapshotKind, fmt.Sprintf("Before dropping stash@{%d}", index), nil, workspaceArchiveScope{AllIgnored: false})
	if err != nil {
		return err
	}
	record, err := s.beginOperation(OperationStashDrop, "Drop stash "+strings.TrimSpace(message), UndoRestoreWork, &snapshot)
	if err != nil {
		return err
	}
	record.ObjectID, record.Message = strings.TrimSpace(hash), strings.TrimSpace(message)
	if record, err = s.pinOperationBefore(record); err != nil {
		return err
	}
	current, err := s.gitText("rev-parse", "--verify", ref)
	if err != nil || strings.TrimSpace(current) != record.ObjectID {
		return s.failJournalOperation(record, fmt.Errorf("drop stash: the selected stash changed before it could be dropped"))
	}
	if err := s.deleteStashEntry(ref, record.ObjectID); err != nil {
		return s.failJournalOperation(record, err)
	}
	return s.completeJournalOperation(record, nil)
}

// deleteStashEntry removes one stash reflog entry and, when it was the last,
// the empty ref it leaves behind.
func (s *gitSession) deleteStashEntry(ref, objectID string) error {
	output, err := s.cmd.New([]string{"git", "reflog", "delete", "--updateref", ref}).RunWithOutput()
	if err != nil {
		return fmt.Errorf("drop stash: %w: %s", err, strings.TrimSpace(output))
	}
	remaining, err := s.stashOperationState()
	if err != nil {
		return err
	}
	if remaining == "" {
		// Deleting the only reflog entry leaves a ref with an empty reflog.
		// Native stash drop removes it too, and doing so lets stash store create
		// the restored entry on Undo instead of treating the same tip as a no-op.
		output, err = s.cmd.New([]string{"git", "update-ref", "-d", "refs/stash", objectID}).RunWithOutput()
		if err != nil {
			return fmt.Errorf("drop empty stash ref: %w: %s", err, strings.TrimSpace(output))
		}
	}
	return nil
}

func (s *gitSession) StashFiles(ctx context.Context, index int) ([]CommitFile, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	output, err := s.cmd.New([]string{
		"git", "stash", "show", "--name-status", "-z", "-u",
		fmt.Sprintf("refs/stash@{%d}", index),
	}).RunWithOutput()
	if err != nil {
		return nil, fmt.Errorf("load stash files: %w", err)
	}
	files, err := parseNameStatus(output)
	if err != nil {
		return nil, fmt.Errorf("load stash files: %w", err)
	}
	counted, err := s.cmd.New([]string{
		"git", "stash", "show", "--numstat", "-z", "-u",
		fmt.Sprintf("refs/stash@{%d}", index),
	}).RunWithOutput()
	if err != nil {
		return nil, fmt.Errorf("load stash line counts: %w", err)
	}
	stats := parseCommitLineStats(counted)
	for i := range files {
		stat := stats[files[i].Path]
		files[i].LinesAdded, files[i].LinesDeleted = stat.added, stat.deleted
	}
	return files, nil
}

// parseNameStatus reads Git's NUL-separated name-status output. A rename or
// copy carries two paths, the old then the new.
func parseNameStatus(output string) ([]CommitFile, error) {
	fields := strings.Split(output, "\x00")
	files := make([]CommitFile, 0, len(fields)/2)
	for i := 0; i < len(fields); {
		status := strings.TrimSpace(fields[i])
		i++
		if status == "" {
			continue
		}
		if i >= len(fields) {
			return nil, fmt.Errorf("malformed name-status output")
		}
		file := CommitFile{Status: status, Path: fields[i]}
		i++
		if status[0] == 'R' || status[0] == 'C' {
			if i >= len(fields) {
				return nil, fmt.Errorf("malformed rename output")
			}
			file.PreviousPath = file.Path
			file.Path = fields[i]
			i++
		}
		files = append(files, file)
	}
	return files, nil
}

func (s *gitSession) StashFileDiff(ctx context.Context, index int, file CommitFile, options DiffOptions) (Diff, error) {
	if err := ctx.Err(); err != nil {
		return Diff{}, err
	}
	optionArgs, err := diffOptionArgs(options)
	if err != nil {
		return Diff{}, fmt.Errorf("load stash file diff: %w", err)
	}
	patch, err := s.stashFileText(index, file, optionArgs)
	if err != nil {
		return Diff{}, fmt.Errorf("load stash file diff: %w", err)
	}
	return Diff{Patch: patch, Kind: "Stash"}, nil
}

// StashFilePatch reads one saved file's change as a patch git apply accepts,
// as CommitFilePatch does for a commit's.
func (s *gitSession) StashFilePatch(ctx context.Context, index int, file CommitFile) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	patch, err := s.stashFileText(index, file, []string{
		"--no-textconv", "--binary", "--full-index", "--unified=3",
		fmt.Sprintf("--find-renames=%d%%", s.renameSimilarityThreshold),
	})
	if err != nil {
		return "", fmt.Errorf("load stash file patch: %w", err)
	}
	return patch, nil
}

func (s *gitSession) stashFileText(index int, file CommitFile, optionArgs []string) (string, error) {
	ref := fmt.Sprintf("refs/stash@{%d}", index)
	paths := stashFileNames(file)
	diffArgs := append([]string{"git", "diff", "--no-color", "--no-ext-diff"}, optionArgs...)
	diffArgs = append(diffArgs, ref+"^1", ref, "--")
	diffArgs = append(diffArgs, paths...)
	patch, err := s.cmd.New(diffArgs).RunWithOutput()
	if err != nil {
		return "", err
	}
	// Untracked files ride in the stash's third parent rather than in the
	// commit the stash points at, so the tree-to-tree diff above leaves them
	// empty. Check that parent exists before reading it: an ignored
	// whitespace-only tracked change can also produce an empty primary patch.
	if strings.TrimSpace(patch) == "" {
		untracked, revErr := s.gitText("rev-parse", "--verify", "--quiet", ref+"^3")
		if revErr == nil && untracked != "" {
			untrackedArgs := append([]string{"git", "diff", "--no-color", "--no-ext-diff"}, optionArgs...)
			untrackedArgs = append(untrackedArgs, models.EmptyTreeCommitHash, ref+"^3", "--")
			untrackedArgs = append(untrackedArgs, paths...)
			patch, err = s.cmd.New(untrackedArgs).RunWithOutput()
			if err != nil {
				return "", err
			}
		}
	}
	return patch, nil
}

// stashFileNames lists the paths a saved file touches: a rename carries its
// old name beside the new one.
func stashFileNames(file CommitFile) []string {
	names := []string{file.Path}
	if file.PreviousPath != "" && file.PreviousPath != file.Path {
		names = append(names, file.PreviousPath)
	}
	return names
}

// gitText runs a git subcommand and returns its output trimmed, for the
// plumbing the stash rewrite needs.
func (s *gitSession) gitText(args ...string) (string, error) {
	output, _, err := s.cmd.New(append([]string{"git"}, args...)).RunWithOutputs()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(output), nil
}

// treeEntry reads a path's mode and blob out of a tree, and whether the tree
// carries the path at all.
func (s *gitSession) treeEntry(tree, name string) (string, string, bool, error) {
	output, err := s.gitText("ls-tree", tree, "--", ":(literal)"+name)
	if err != nil {
		return "", "", false, err
	}
	if output == "" {
		return "", "", false, nil
	}
	fields := strings.Fields(output) // "<mode> <type> <sha>\t<name>"
	if len(fields) < 3 {
		return "", "", false, fmt.Errorf("malformed ls-tree output: %q", output)
	}
	return fields[0], fields[2], true, nil
}

// treeWithout writes a tree again without the saved change to the names
// given: each takes the base's version, or leaves when the base never had
// it. The index it works through is a scratch file, so the repository's own
// index never moves.
func (s *gitSession) treeWithout(names []string, tree, base string) (string, error) {
	index, removeIndex, err := s.temporaryFile("tan-git-stash-index-", nil, 0o600)
	if err != nil {
		return "", err
	}
	defer removeIndex()
	// Git insists on making the index itself.
	if err := s.fileService().Remove(index); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	env := []string{"GIT_INDEX_FILE=" + index}
	if err := s.cmd.New([]string{"git", "read-tree", tree}).AddEnvVars(env...).Run(); err != nil {
		return "", err
	}
	for _, name := range names {
		baseMode, baseBlob, inBase, err := s.treeEntry(base, name)
		if err != nil {
			return "", err
		}
		if inBase {
			// Without the saved change the name holds the base's version.
			err = s.cmd.New([]string{
				"git", "update-index", "--add",
				"--cacheinfo", baseMode + "," + baseBlob + "," + name,
			}).AddEnvVars(env...).Run()
			if err != nil {
				return "", err
			}
			continue
		}
		_, _, inTree, err := s.treeEntry(tree, name)
		if err != nil {
			return "", err
		}
		if inTree {
			// The saved change added the name; without it the name is gone.
			err = s.cmd.New([]string{
				"git", "update-index", "--force-remove", "--", name,
			}).AddEnvVars(env...).Run()
			if err != nil {
				return "", err
			}
		}
	}
	built, err := s.cmd.New([]string{"git", "write-tree"}).AddEnvVars(env...).RunWithOutput()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(built), nil
}

// commitTree writes a commit over a tree with the parents and message given,
// wearing the original author's identity (name, email and date): the rewrite
// changes the saved work, not whose work it is.
func (s *gitSession) commitTree(tree string, parents []string, message string, author []string) (string, error) {
	args := []string{"git", "commit-tree", tree}
	for _, parent := range parents {
		args = append(args, "-p", parent)
	}
	args = append(args, "-m", strings.TrimSpace(message))
	output, err := s.cmd.New(args).AddEnvVars(
		"GIT_AUTHOR_NAME="+author[0],
		"GIT_AUTHOR_EMAIL="+author[1],
		"GIT_AUTHOR_DATE="+author[2],
	).RunWithOutput()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(output), nil
}

// RestoreCommitFile writes one historical file version to the working tree.
// A path absent from that commit is removed. Like ApplyStashFile, this never
// stages the result: the index stays exactly as the user left it.
func (s *gitSession) RestoreCommitFile(ctx context.Context, commit Commit, file CommitFile) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(commit.Hash) == "" {
		return fmt.Errorf("restore commit file: no commit chosen")
	}
	return s.withWorkspaceMutation(ctx, OperationFileRestore, "Restore file "+file.Path, false, func() error {
		for _, name := range stashFileNames(file) {
			_, _, present, err := s.treeEntry(commit.Hash+"^{tree}", name)
			if err != nil {
				return fmt.Errorf("restore commit file: %w", err)
			}
			if present {
				if err := s.cmd.New([]string{
					"git", "restore", "--source", commit.Hash, "--worktree", "--", name,
				}).Run(); err != nil {
					return fmt.Errorf("restore commit file: %w", err)
				}
				continue
			}
			if err := s.dropWorktreeFile(name); err != nil {
				return fmt.Errorf("restore commit file: %w", err)
			}
		}
		return nil
	})
}

// ApplyStashFile writes one saved file's version into the working tree and
// leaves the saved work saved: the stash still lists the file afterwards.
func (s *gitSession) ApplyStashFile(ctx context.Context, index int, file CommitFile) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.withWorkspaceMutation(ctx, OperationStashApply, fmt.Sprintf("Apply file from stash@{%d}", index), false, func() error {
		return s.performStashFileApply(index, file)
	})
}

func (s *gitSession) performStashFileApply(index int, file CommitFile) error {
	ref := fmt.Sprintf("refs/stash@{%d}", index)
	// A saved version sits in the work commit's tree; a file that was
	// untracked when saved rides in a small commit beside it, so look
	// there too before calling the name a saved deletion.
	sources := []string{ref}
	if untracked, err := s.gitText("rev-parse", "--verify", "--quiet", ref+"^3"); err == nil && untracked != "" {
		sources = append(sources, untracked)
	}
	for _, name := range stashFileNames(file) {
		source := ""
		for _, candidate := range sources {
			_, _, saved, err := s.treeEntry(candidate+"^{tree}", name)
			if err != nil {
				return fmt.Errorf("apply stash file: %w", err)
			}
			if saved {
				source = candidate
				break
			}
		}
		if source != "" {
			// The saved version lands in the working tree alone. A plain
			// `git checkout <ref> -- <path>` would stage it as well.
			if err := s.cmd.New([]string{
				"git", "restore", "--source", source, "--worktree", "--", name,
			}).Run(); err != nil {
				return fmt.Errorf("apply stash file: %w", err)
			}
			continue
		}
		// The stash saved a deletion, or a rename's old name: taking it
		// takes the file out of the working tree.
		if err := s.dropWorktreeFile(name); err != nil {
			return fmt.Errorf("apply stash file: %w", err)
		}
	}
	return nil
}

// dropWorktreeFile removes one file from the working tree alone. The index
// keeps the file, so the deletion shows as an unstaged change rather than
// being staged behind the user's back.
func (s *gitSession) dropWorktreeFile(name string) error {
	root, err := s.gitText("rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	// The name comes from git's own listing; the join keeps it within the
	// working tree all the same.
	target, err := s.worktreeFilePath(root, name)
	if err != nil {
		return err
	}
	if err := s.fileService().Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// DiscardStashFile rewrites the saved work without one file's change: the
// rest stays saved, as if the file had never been stashed, and the entry
// keeps its name. The rewritten entry is stored before the old one drops, so
// an interrupted rewrite leaves the saved work twice rather than not at all.
func (s *gitSession) DiscardStashFile(ctx context.Context, index int, file CommitFile, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	summary := fmt.Sprintf("Discard file %s from stash@{%d}", name, index)
	return s.withWorkspaceMutation(ctx, OperationStashRewrite, summary, false, func() error {
		return s.performDiscardStashFile(index, file, name)
	})
}

func (s *gitSession) performDiscardStashFile(index int, file CommitFile, name string) error {
	ref := fmt.Sprintf("refs/stash@{%d}", index)
	names := stashFileNames(file)

	// A stash is two or three commits around the saved work: the work
	// itself, the index kept beside it, and untracked files when there
	// were any. Each needs the file's change undone, against the commit
	// the work was taken from.
	parents, err := s.gitText("rev-list", "--parents", "-n", "1", ref)
	if err != nil {
		return fmt.Errorf("discard stash file: %w", err)
	}
	parts := strings.Fields(parents)
	if len(parts) < 2 {
		return fmt.Errorf("discard stash file: %s holds no saved work", ref)
	}
	work, base := parts[0], parts[1]

	authorText, err := s.gitText("log", "-1", "--format=%an%x00%ae%x00%aI", work)
	if err != nil {
		return fmt.Errorf("discard stash file: %w", err)
	}
	author := strings.Split(authorText, "\x00")
	if len(author) != 3 {
		return fmt.Errorf("discard stash file: %s has no author to keep", ref)
	}

	workTree, err := s.treeWithout(names, work+"^{tree}", base+"^{tree}")
	if err != nil {
		return fmt.Errorf("discard stash file: %w", err)
	}
	keep := []string{base}
	if len(parts) >= 3 {
		kept := parts[2]
		before, err := s.gitText("rev-parse", kept+"^{tree}")
		if err != nil {
			return fmt.Errorf("discard stash file: %w", err)
		}
		indexTree, err := s.treeWithout(names, before, base+"^{tree}")
		if err != nil {
			return fmt.Errorf("discard stash file: %w", err)
		}
		if indexTree != before {
			message, err := s.gitText("log", "-1", "--format=%B", kept)
			if err != nil {
				return fmt.Errorf("discard stash file: %w", err)
			}
			kept, err = s.commitTree(indexTree, []string{base}, message, author)
			if err != nil {
				return fmt.Errorf("discard stash file: %w", err)
			}
		}
		keep = append(keep, kept)
	}
	if len(parts) >= 4 {
		// Untracked files ride in the third parent — a root commit holding
		// only them against the empty tree: without the saved change the
		// file simply leaves it.
		kept := parts[3]
		before, err := s.gitText("rev-parse", kept+"^{tree}")
		if err != nil {
			return fmt.Errorf("discard stash file: %w", err)
		}
		untrackedTree, err := s.treeWithout(names, before, models.EmptyTreeCommitHash)
		if err != nil {
			return fmt.Errorf("discard stash file: %w", err)
		}
		if untrackedTree != before {
			message, err := s.gitText("log", "-1", "--format=%B", kept)
			if err != nil {
				return fmt.Errorf("discard stash file: %w", err)
			}
			kept, err = s.commitTree(untrackedTree, nil, message, author)
			if err != nil {
				return fmt.Errorf("discard stash file: %w", err)
			}
		}
		keep = append(keep, kept)
	}

	message, err := s.gitText("log", "-1", "--format=%B", work)
	if err != nil {
		return fmt.Errorf("discard stash file: %w", err)
	}
	rewritten, err := s.commitTree(workTree, keep, message, author)
	if err != nil {
		return fmt.Errorf("discard stash file: %w", err)
	}

	// The store puts the rewritten entry on the top: the old one, now held
	// one entry deeper, drops after it.
	if err := s.git.Stash.Store(rewritten, name); err != nil {
		return fmt.Errorf("discard stash file: %w", err)
	}
	if err := s.git.Stash.Drop(index + 1); err != nil {
		return fmt.Errorf("discard stash file: %w", err)
	}
	return nil
}
